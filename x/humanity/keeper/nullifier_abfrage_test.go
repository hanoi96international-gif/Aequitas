package keeper

import (
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// abfrageNullifier: ein Nullifier dieser Tests, kanonisch (dezimal) und als
// Hex mit 0x.
func abfrageNullifier(i int) (dezimal, hex string) {
	n := big.NewInt(int64(0x44000000 + i))
	return n.String(), "0x" + n.Text(16)
}

// checkNullifier: GET /api/check-nullifier?n=...; der Status und, bei 200,
// "used".
func checkNullifier(t *testing.T, a *APIServer, n string) (int, bool) {
	t.Helper()
	w := httptest.NewRecorder()
	a.handleCheckNullifier(w, httptest.NewRequest(http.MethodGet, "/api/check-nullifier?n="+url.QueryEscape(n), nil))
	if w.Code != http.StatusOK {
		return w.Code, false
	}
	var antwort struct {
		Used *bool `json:"used"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &antwort); err != nil || antwort.Used == nil {
		t.Fatalf("Antwort %q: %v", w.Body.String(), err)
	}
	return w.Code, *antwort.Used
}

// /api/check-nullifier fragt wie die Registrierung: kanonische Form,
// Zwischenspeicher, Tabelle (OFFEN Zeile 45). Missbrauch: Eine nicht lesbare
// Eingabe ist weder "belegt" noch "frei", sondern 400; eine zu lange auch,
// bevor sie in die Rechnung mit math/big geht (eine Million Ziffern kosten
// dort gemessen etwa zwei Sekunden).
func TestCheckNullifier_KanonischUndBegrenzt(t *testing.T) {
	cs := newAccumTestState()
	a := &APIServer{state: cs}
	dez, hex := abfrageNullifier(1)
	inhaber := distTestAddr(0x440001)
	if ok, err := cs.TryClaimNullifier(dez, inhaber); err != nil || !ok {
		t.Fatalf("TryClaimNullifier: %v, %v", ok, err)
	}
	freiDez, freiHex := abfrageNullifier(2)

	for _, f := range []struct {
		n      string
		status int
		used   bool
	}{
		{dez, http.StatusOK, true},
		{hex, http.StatusOK, true},
		{"0X" + strings.ToUpper(hex[2:]), http.StatusOK, true},
		{"00" + dez, http.StatusOK, true},
		{freiDez, http.StatusOK, false},
		{freiHex, http.StatusOK, false},
		{strings.Repeat("7", 78), http.StatusOK, false},
		{"", http.StatusBadRequest, false},
		{"zz", http.StatusBadRequest, false},
		{"0", http.StatusBadRequest, false},
		{"0x", http.StatusBadRequest, false},
		{"-5", http.StatusBadRequest, false},
		{strings.Repeat("7", checkNullifierLaenge+1), http.StatusBadRequest, false},
		{"1" + strings.Repeat("7", 100000), http.StatusBadRequest, false},
	} {
		status, used := checkNullifier(t, a, f.n)
		if status != f.status || used != f.used {
			t.Errorf("n=%.40q (Laenge %d): Status %d, used %v; erwartet %d, %v", f.n, len(f.n), status, used, f.status, f.used)
		}
	}

	for n, erwartet := range map[string]string{hex: inhaber, "00" + dez: inhaber, freiHex: "", "zz": ""} {
		if got, err := cs.GetWalletByNullifier(n); got != erwartet || errors.Is(err, errNullifierUnlesbar) != (n == "zz") {
			t.Errorf("GetWalletByNullifier(%q) = %q %v, erwartet %q", n, got, err, erwartet)
		}
	}
	if benutzt, err := cs.nullifierBenutzt("zz"); !errors.Is(err, errNullifierUnlesbar) {
		t.Errorf("nullifierBenutzt(zz) = %v, %v; erwartet errNullifierUnlesbar", benutzt, err)
	}

	if err := a.nullifierFuerRegistrierungFrei(hex); err == nil || !strings.Contains(err.Error(), inhaber) {
		t.Errorf("Registrierung mit belegtem Nullifier in Hex-Form: %v", err)
	}
	if err := a.nullifierFuerRegistrierungFrei(freiHex); err != nil {
		t.Errorf("Registrierung mit freiem Nullifier: %v", err)
	}
	if err := a.nullifierFuerRegistrierungFrei("zz"); !errors.Is(err, errNullifierUnlesbar) {
		t.Errorf("Registrierung mit nicht lesbarem Nullifier: %v", err)
	}
}

// Mit Datenbank: Eine Zeile nur in der Tabelle zaehlt, auch ohne Wallet (aus
// einem alten oeffentlichen Snapshot), in jeder Schreibweise. Missbrauch:
// Laesst sich die Tabelle nicht abfragen, sagt keine Antwort "frei" --
// /api/check-nullifier 503, nullifierBenutzt einen Fehler, die Registrierung
// scheitert mit diesem Grund.
func TestCheckNullifier_TabelleUndFehler_RealDB(t *testing.T) {
	cs := exportKnoten(t)
	a := &APIServer{state: cs}
	ohneDez, ohneHex := abfrageNullifier(3)
	mitDez, mitHex := abfrageNullifier(4)
	inhaber := distTestAddr(0x440004)
	if _, err := cs.db.Exec(`INSERT INTO nullifiers (nullifier, wallet_address) VALUES ($1, ''), ($2, $3)`, ohneDez, mitDez, inhaber); err != nil {
		t.Fatal(err)
	}
	freiDez, _ := abfrageNullifier(5)

	for _, f := range []struct {
		n    string
		used bool
	}{{ohneDez, true}, {ohneHex, true}, {mitHex, true}, {freiDez, false}} {
		if status, used := checkNullifier(t, a, f.n); status != http.StatusOK || used != f.used {
			t.Errorf("n=%s: Status %d, used %v; erwartet 200, %v", f.n, status, used, f.used)
		}
	}
	if got, err := cs.GetWalletByNullifier(mitHex); err != nil || got != inhaber {
		t.Errorf("GetWalletByNullifier(Hex) = %q %v, erwartet %q", got, err, inhaber)
	}
	if err := a.nullifierFuerRegistrierungFrei(ohneHex); err == nil || !strings.Contains(err.Error(), "identity already registered") {
		t.Errorf("Registrierung mit belegtem Nullifier ohne Wallet: %v", err)
	}
	if err := a.nullifierFuerRegistrierungFrei(mitHex); err == nil || !strings.Contains(err.Error(), inhaber) {
		t.Errorf("Registrierung mit belegtem Nullifier, Inhaber nicht genannt: %v", err)
	}

	if _, err := cs.db.Exec(`ALTER TABLE nullifiers RENAME TO nullifiers_abfrage_test`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = cs.db.Exec(`ALTER TABLE nullifiers_abfrage_test RENAME TO nullifiers`) })

	if status, used := checkNullifier(t, a, freiDez); status != http.StatusServiceUnavailable {
		t.Errorf("Tabelle nicht abfragbar: Status %d, used %v; erwartet 503", status, used)
	}
	if benutzt, err := cs.nullifierBenutzt(freiDez); err == nil || errors.Is(err, errNullifierUnlesbar) {
		t.Errorf("Tabelle nicht abfragbar: nullifierBenutzt = %v, %v; erwartet einen Abfragefehler", benutzt, err)
	}
	err := a.nullifierFuerRegistrierungFrei(freiDez)
	if err == nil || errors.Is(err, errNullifierUnlesbar) || !strings.Contains(err.Error(), "nullifier check failed") {
		t.Errorf("Tabelle nicht abfragbar: Registrierung %v", err)
	}
}
