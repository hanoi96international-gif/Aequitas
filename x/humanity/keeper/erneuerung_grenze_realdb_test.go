package keeper

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Missbrauch (Pruefung #314, LOW-3, und von #319): die Registerabfrage der
// Erneuerung wartet hoechstens 5 s auf eine Verbindung -- eine ausgeschoepfte
// Datenbank haelt keine oeffentliche Anfrage unbegrenzt fest. Fail-closed:
// ohne Antwort keine Bindung.
func TestCoordinatorBindungLokal_Zeitgrenze_RealDB(t *testing.T) {
	f := neuerErneuerungsFall(t, 10)
	pubHex := hex.EncodeToString(f.pub)
	if _, ok := f.cs.CoordinatorBindungLokal(pubHex); !ok {
		t.Fatal("Vorbedingung: der Schluessel ist eingetragen")
	}
	vorher := f.cs.db.Stats().MaxOpenConnections
	f.cs.db.SetMaxOpenConns(1)
	t.Cleanup(func() { f.cs.db.SetMaxOpenConns(vorher) })
	belegt, err := f.cs.db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer belegt.Close()
	fertig := make(chan bool, 1)
	go func() {
		_, ok := f.cs.CoordinatorBindungLokal(pubHex)
		fertig <- ok
	}()
	select {
	case ok := <-fertig:
		if ok {
			t.Fatal("Bindung gelesen, obwohl keine Verbindung frei war")
		}
	case <-time.After(15 * time.Second):
		t.Fatal("die Registerabfrage wartet ohne Zeitgrenze auf eine Verbindung")
	}
}

// Die Registerabfrage bricht mit der Anfrage ab, nicht erst nach ihrer
// eigenen Zeitgrenze (5 s). Und ein Fehler beim Lesen ist kein "nicht
// eingetragen": der Handler lehnt ab (fail-closed), sagt aber "wiederholen"
// (503) statt "neu eintragen" (403) -- Pruefung von #319, INFO-8 und LOW-9.
func TestErneuerung_RegisterNichtLesbar_RealDB(t *testing.T) {
	f := neuerErneuerungsFall(t, 10)
	pubHex := hex.EncodeToString(f.pub)
	if _, ok, err := f.cs.coordinatorBindungLesen(context.Background(), pubHex); !ok || err != nil {
		t.Fatalf("Vorbedingung: der Schluessel ist eingetragen (%v)", err)
	}
	// Ein echter, gueltiger, aber nicht eingetragener Schluessel: nicht
	// eingetragen, kein Fehler -- und der Handler sagt 403 "neu eintragen",
	// nicht 503 (Pruefung von #319, LOW-13/M13).
	fremdPub, fremdPriv, _ := ed25519.GenerateKey(rand.Reader)
	if _, ok, err := f.cs.coordinatorBindungLesen(context.Background(), hex.EncodeToString(fremdPub)); ok || err != nil {
		t.Fatalf("unbekannter Schluessel: ok=%v err=%v, erwartet nicht eingetragen ohne Fehler", ok, err)
	}
	{
		issued := nowUnix()
		body, _ := json.Marshal(map[string]interface{}{"wallet": f.wallet, "issued_at": issued,
			"public_key": hex.EncodeToString(fremdPub), "signature": f.unterschreibe(fremdPriv, f.wallet, issued)})
		w := httptest.NewRecorder()
		(&APIServer{state: f.cs}).handleLivenessRenewal(w, httptest.NewRequest(http.MethodPost, "/api/liveness-renewal", bytes.NewReader(body)))
		if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "registered coordinator") {
			t.Fatalf("unbekannter Schluessel: %d %s, erwartet 403", w.Code, w.Body.String())
		}
	}
	vorher := f.cs.db.Stats().MaxOpenConnections
	f.cs.db.SetMaxOpenConns(1)
	t.Cleanup(func() { f.cs.db.SetMaxOpenConns(vorher) })
	belegt, err := f.cs.db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer belegt.Close()

	ctx, abbruch := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer abbruch()
	start := time.Now()
	_, ok, err := f.cs.coordinatorBindungLesen(ctx, pubHex)
	if ok || err == nil {
		t.Fatalf("ohne freie Verbindung: ok=%v err=%v, erwartet einen Fehler", ok, err)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("die Abfrage wartete %s -- sie bricht nicht mit der Anfrage ab", d)
	}

	imAusgang := func() int {
		var n int
		if err := belegt.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM pending_txs WHERE included_at = 0 AND tx_json LIKE '%liveness_renewal%'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	vorAusgang := imAusgang()
	issued := nowUnix()
	body, _ := json.Marshal(map[string]interface{}{"wallet": f.wallet, "issued_at": issued,
		"public_key": pubHex, "signature": f.unterschreibe(f.priv, f.wallet, issued)})
	ctx2, abbruch2 := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer abbruch2()
	w := httptest.NewRecorder()
	(&APIServer{state: f.cs}).handleLivenessRenewal(w,
		httptest.NewRequest(http.MethodPost, "/api/liveness-renewal", bytes.NewReader(body)).WithContext(ctx2))
	if w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), "retry") ||
		strings.Contains(w.Body.String(), "register the coordinator key again") {
		t.Fatalf("Register nicht lesbar: %d %s, erwartet 503 mit \"retry\"", w.Code, w.Body.String())
	}
	if n := imAusgang(); n != vorAusgang {
		t.Fatalf("%d Erneuerungen im Ausgang (vorher %d), obwohl das Register nicht lesbar war", n, vorAusgang)
	}
}

// Ein kalter Mensch (Zeile in der Datenbank, nicht im Speicher) mit offenem
// Rest kann seine Lebendigkeit erneuern. Die Pruefungen bleiben dieselben:
// vor Tag 7, ohne Rest, ohne Zeile und kein Mensch werden abgewiesen. Ist die
// Zeile nicht zu lesen, heisst es "wiederholen" (503), nicht "kein Rest".
func TestErneuerung_KaltesKonto_RealDB(t *testing.T) {
	f := neuerErneuerungsFall(t, 10)
	reiche := func(wallet string) (int, string) {
		issued := nowUnix()
		body, _ := json.Marshal(map[string]interface{}{"wallet": wallet, "issued_at": issued,
			"public_key": hex.EncodeToString(f.pub), "signature": f.unterschreibe(f.priv, wallet, issued)})
		w := httptest.NewRecorder()
		(&APIServer{state: f.cs}).handleLivenessRenewal(w, httptest.NewRequest(http.MethodPost, "/api/liveness-renewal", bytes.NewReader(body)))
		return w.Code, w.Body.String()
	}
	zeile := func(wallet string, spalte string, wert interface{}) {
		if _, err := f.cs.db.Exec(`UPDATE chain_accounts SET `+spalte+` = $2 WHERE lower(address) = $1`, wallet, wert); err != nil {
			t.Fatal(err)
		}
	}
	bis := f.jetzt - 10*86400 + grantStaffelTage*86400
	kaltMachen(t, f.cs, f.wallet)

	if _, err := f.cs.db.Exec(`ALTER TABLE chain_accounts RENAME COLUMN faucet_claimed TO faucet_claimed_weg`); err != nil {
		t.Fatal(err)
	}
	code, antwort := reiche(f.wallet)
	if _, err := f.cs.db.Exec(`ALTER TABLE chain_accounts RENAME COLUMN faucet_claimed_weg TO faucet_claimed`); err != nil {
		t.Fatal(err)
	}
	if code != http.StatusServiceUnavailable || !strings.Contains(antwort, "retry") || strings.Contains(antwort, "faucet") {
		t.Fatalf("Zeile nicht lesbar: %d %s, erwartet 503 ohne Einzelheiten", code, antwort)
	}

	for _, fall := range []struct {
		name, spalte string
		falsch, gut  interface{}
		text         string
	}{
		{"vor Tag 7", "grant_staged_until", bis + 4*86400, bis, "day 7"},
		{"ohne Rest", "grant_staged_rest", 0.0, 800.0, "no staged grant"},
		{"kein Mensch", "is_human", false, true, "no staged grant"},
	} {
		zeile(f.wallet, fall.spalte, fall.falsch)
		if code, antwort := reiche(f.wallet); code != http.StatusConflict || !strings.Contains(antwort, fall.text) {
			t.Errorf("%s: %d %s, erwartet 409 %q", fall.name, code, antwort, fall.text)
		}
		zeile(f.wallet, fall.spalte, fall.gut)
	}
	if code, antwort := reiche(distTestAddr(1901)); code != http.StatusConflict || !strings.Contains(antwort, "no staged grant") {
		t.Errorf("ohne Zeile: %d %s, erwartet 409", code, antwort)
	}
	if imSpeicher(f.cs, f.wallet) || imSpeicher(f.cs, distTestAddr(1901)) || f.cs.kontoUnlesbar(f.wallet) {
		t.Fatal("eine abgelehnte Erneuerung hat den Zustand geaendert")
	}

	if code, antwort := reiche(f.wallet); code != http.StatusOK {
		t.Fatalf("kalter Mensch mit offenem Rest: %d %s, erwartet 200", code, antwort)
	}
	var erneuert int64
	if err := f.cs.db.QueryRow(`SELECT liveness_renewed_at FROM chain_accounts WHERE lower(address) = $1`, f.wallet).Scan(&erneuert); err != nil || erneuert == 0 {
		t.Fatalf("liveness_renewed_at %d (%v), erwartet gesetzt", erneuert, err)
	}
}
