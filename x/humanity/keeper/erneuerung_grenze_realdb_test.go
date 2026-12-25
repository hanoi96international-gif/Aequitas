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
	"sync"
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

// kontenUnlesbar macht jede Zeile von chain_accounts unlesbar (es fehlt eine
// Spalte), bis zum Aufruf der Rueckgabe, spaetestens bis zum Ende des Tests.
func kontenUnlesbar(t *testing.T, cs *ChainState) (lesbar func()) {
	t.Helper()
	if _, err := cs.db.Exec(`ALTER TABLE chain_accounts RENAME COLUMN faucet_claimed TO faucet_claimed_weg`); err != nil {
		t.Fatal(err)
	}
	lesbar = sync.OnceFunc(func() {
		if _, err := cs.db.Exec(`ALTER TABLE chain_accounts RENAME COLUMN faucet_claimed_weg TO faucet_claimed`); err != nil {
			t.Error(err)
		}
	})
	t.Cleanup(lesbar)
	return lesbar
}

// vorAtomaremTeil ruft annahme und fuehrt dazwischen aus, wenn sie ihre
// Vorpruefung hinter sich hat und auf cs.mu.Lock() wartet.
func vorAtomaremTeil(t *testing.T, cs *ChainState, annahme func() (int, string), dazwischen func()) (int, string) {
	t.Helper()
	type antwort struct {
		code int
		text string
	}
	cs.mu.RLock()
	loslassen := sync.OnceFunc(cs.mu.RUnlock)
	defer loslassen()
	fertig := make(chan antwort, 1)
	go func() {
		code, text := annahme()
		fertig <- antwort{code, text}
	}()
	// Wartet ein Schreiber, gelingt kein TryRLock mehr.
	for ende := time.Now().Add(10 * time.Second); cs.mu.TryRLock(); time.Sleep(5 * time.Millisecond) {
		cs.mu.RUnlock()
		select {
		case a := <-fertig:
			t.Fatalf("die Annahme kam nicht bis zum atomaren Teil: %d %s", a.code, a.text)
		default:
		}
		if time.Now().After(ende) {
			t.Fatal("die Annahme wartet nicht auf cs.mu.Lock()")
		}
	}
	dazwischen()
	loslassen()
	a := <-fertig
	return a.code, a.text
}

// wiederholen503: die Antwort raet zu wiederholen und nennt keine Einzelheiten
// der Datenbank.
func wiederholen503(code int, text string) bool {
	return code == http.StatusServiceUnavailable && strings.Contains(text, "retry") &&
		!strings.Contains(text, "faucet") && !strings.Contains(text, "chain_accounts")
}

// erneuern reicht eine gueltige, neue Bescheinigung fuer wallet ein.
func (f *erneuerungsFall) erneuern(ctx context.Context, wallet string) (int, string) {
	issued := nowUnix()
	body, _ := json.Marshal(map[string]interface{}{"wallet": wallet, "issued_at": issued,
		"public_key": hex.EncodeToString(f.pub), "signature": f.unterschreibe(f.priv, wallet, issued)})
	w := httptest.NewRecorder()
	(&APIServer{state: f.cs}).handleLivenessRenewal(w,
		httptest.NewRequest(http.MethodPost, "/api/liveness-renewal", bytes.NewReader(body)).WithContext(ctx))
	return w.Code, w.Body.String()
}

// zeile setzt eine Spalte der Zeile von wallet, am Speicher vorbei.
func (f *erneuerungsFall) zeile(wallet, spalte string, wert interface{}) {
	f.t.Helper()
	if _, err := f.cs.db.Exec(`UPDATE chain_accounts SET `+spalte+` = $2 WHERE lower(address) = $1`, wallet, wert); err != nil {
		f.t.Fatal(err)
	}
}

func (f *erneuerungsFall) erneuertInDB() (am int64, imAusgang int) {
	f.t.Helper()
	if err := f.cs.db.QueryRow(`SELECT liveness_renewed_at FROM chain_accounts WHERE lower(address) = $1`, f.wallet).Scan(&am); err != nil {
		f.t.Fatal(err)
	}
	if err := f.cs.db.QueryRow(`SELECT COUNT(*) FROM pending_txs WHERE included_at = 0 AND tx_json LIKE '%liveness_renewal%'`).Scan(&imAusgang); err != nil {
		f.t.Fatal(err)
	}
	return am, imAusgang
}

// Ein kalter Mensch (Zeile in der Datenbank, nicht im Speicher) mit offenem
// Rest kann seine Lebendigkeit erneuern. Die Pruefungen bleiben dieselben:
// vor Tag 7, ohne Rest, ohne Zeile und kein Mensch werden abgewiesen. Ist die
// Zeile nicht zu lesen, heisst es "wiederholen" (503), nicht "kein Rest".
func TestErneuerung_KaltesKonto_RealDB(t *testing.T) {
	f := neuerErneuerungsFall(t, 10)
	reiche := func(wallet string) (int, string) { return f.erneuern(context.Background(), wallet) }
	bis := f.jetzt - 10*86400 + grantStaffelTage*86400
	kaltMachen(t, f.cs, f.wallet)

	lesbar := kontenUnlesbar(t, f.cs)
	code, antwort := reiche(f.wallet)
	lesbar()
	if !wiederholen503(code, antwort) {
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
		f.zeile(f.wallet, fall.spalte, fall.falsch)
		if code, antwort := reiche(f.wallet); code != http.StatusConflict || !strings.Contains(antwort, fall.text) {
			t.Errorf("%s: %d %s, erwartet 409 %q", fall.name, code, antwort, fall.text)
		}
		f.zeile(f.wallet, fall.spalte, fall.gut)
		if imSpeicher(f.cs, f.wallet) {
			t.Fatalf("%s: eine abgelehnte Erneuerung hat das Konto eingesetzt", fall.name)
		}
		// Dasselbe, wenn es erst nach der Vorpruefung so ist: Der atomare Teil
		// prueft noch einmal.
		code, antwort := vorAtomaremTeil(t, f.cs, func() (int, string) { return reiche(f.wallet) },
			func() { f.zeile(f.wallet, fall.spalte, fall.falsch) })
		if code != http.StatusConflict || !strings.Contains(antwort, fall.text) {
			t.Errorf("%s, erst nach der Vorpruefung: %d %s, erwartet 409 %q", fall.name, code, antwort, fall.text)
		}
		f.zeile(f.wallet, fall.spalte, fall.gut)
		kaltMachen(t, f.cs, f.wallet)
	}
	if code, antwort := reiche(distTestAddr(1901)); code != http.StatusConflict || !strings.Contains(antwort, "no staged grant") {
		t.Errorf("ohne Zeile: %d %s, erwartet 409", code, antwort)
	}
	if imSpeicher(f.cs, distTestAddr(1901)) || f.cs.kontoUnlesbar(f.wallet) {
		t.Fatal("eine abgelehnte Erneuerung hat den Zustand geaendert")
	}

	// Erst im atomaren Teil nicht mehr lesbar: ebenso "wiederholen", nicht
	// "kein Mensch", und angewandt ist nichts.
	code, antwort = vorAtomaremTeil(t, f.cs, func() (int, string) { return reiche(f.wallet) }, func() { lesbar = kontenUnlesbar(t, f.cs) })
	lesbar()
	if !wiederholen503(code, antwort) {
		t.Fatalf("Zeile im atomaren Teil nicht lesbar: %d %s, erwartet 503 ohne Einzelheiten", code, antwort)
	}
	if am, n := f.erneuertInDB(); am != 0 || n != 0 {
		t.Fatalf("abgelehnt, aber erneuert am %d, %d im Ausgang", am, n)
	}

	if code, antwort := reiche(f.wallet); code != http.StatusOK {
		t.Fatalf("kalter Mensch mit offenem Rest: %d %s, erwartet 200", code, antwort)
	}
	if am, n := f.erneuertInDB(); am == 0 || n != 1 {
		t.Fatalf("erneuert am %d, %d im Ausgang, erwartet genau eine", am, n)
	}
}

// Das Vorlesen des Kontos bricht mit der Anfrage ab, nicht erst nach
// kontoAnsichtFrist. Langsam ist nur die Zeile dieser Wallet, nicht die
// Pruefung des Coordinators davor.
func TestErneuerung_VorlesenBrichtMitAnfrageAb_RealDB(t *testing.T) {
	f := neuerErneuerungsFall(t, 10)
	kaltMachen(t, f.cs, f.wallet)
	statt := func(sql ...string) {
		for _, q := range sql {
			if _, err := f.cs.db.Exec(q); err != nil {
				t.Error(err)
			}
		}
	}
	statt(`ALTER TABLE chain_accounts RENAME COLUMN faucet_claimed TO faucet_claimed_weg`,
		`ALTER TABLE chain_accounts RENAME TO chain_accounts_echt`,
		`CREATE VIEW chain_accounts AS SELECT *, CASE WHEN lower(address) = '`+f.wallet+`'
			THEN (SELECT faucet_claimed_weg FROM pg_sleep(20)) ELSE faucet_claimed_weg END AS faucet_claimed FROM chain_accounts_echt`)
	defer statt(`DROP VIEW IF EXISTS chain_accounts`,
		`ALTER TABLE chain_accounts_echt RENAME TO chain_accounts`,
		`ALTER TABLE chain_accounts RENAME COLUMN faucet_claimed_weg TO faucet_claimed`)

	ctx, abbruch := context.WithCancel(context.Background())
	defer abbruch()
	type antwort struct {
		code int
		text string
	}
	fertig := make(chan antwort, 1)
	go func() {
		code, text := f.erneuern(ctx, f.wallet)
		fertig <- antwort{code, text}
	}()
	// Abbrechen, sobald die Abfrage in der Zeile haengt.
	for ende := time.Now().Add(kontoAnsichtFrist); ; time.Sleep(10 * time.Millisecond) {
		var n int
		if err := f.cs.db.QueryRow(`SELECT COUNT(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event = 'PgSleep'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n > 0 {
			break
		}
		if time.Now().After(ende) {
			t.Fatal("die Erneuerung liest die Zeile der Wallet nicht")
		}
	}
	abbruch()
	start := time.Now()
	a := <-fertig
	if d := time.Since(start); !wiederholen503(a.code, a.text) || !strings.Contains(a.text, "account data") || d > kontoAnsichtFrist/2 {
		t.Fatalf("%d %s, %v nach dem Abbruch, erwartet sofort 503", a.code, a.text, d)
	}
}

// Ist das Konto des Coordinators kalt und nicht zu lesen, ist unbekannt, ob er
// ein Mensch ist: 503 mit dem Rat zu wiederholen, bei Erneuerung,
// Lebensnachweis und Eintragung seines Schluessels, nicht "kein registrierter
// Mensch". Ohne Zeile bleibt es bei der Ablehnung.
func TestCoordinatorKonto_NichtLesbar_RealDB(t *testing.T) {
	f := neuerErneuerungsFall(t, 10)
	mensch := f.bindung.Mensch
	eintragen := func() (int, string) {
		ipBurst.Range(func(k, _ interface{}) bool { ipBurst.Delete(k); return true })
		body, _ := json.Marshal(map[string]interface{}{"public_key": hex.EncodeToString(f.pub), "human_wallet": mensch,
			"human_signature": f.bindung.MenschSig, "key_signature": f.bindung.SchluesselSig})
		w := httptest.NewRecorder()
		(&APIServer{state: f.cs}).handleRegisterCoordinatorKey(w, httptest.NewRequest(http.MethodPost, "/api/register-coordinator-key", bytes.NewReader(body)))
		return w.Code, w.Body.String()
	}
	erneuern := func() (int, string) { return f.erneuern(context.Background(), f.wallet) }
	for name, frage := range map[string]func() (int, string){"Erneuerung": erneuern, "Eintragung": eintragen} {
		kaltMachen(t, f.cs, mensch)
		lesbar := kontenUnlesbar(t, f.cs)
		code, antwort := frage()
		lesbar()
		if !wiederholen503(code, antwort) {
			t.Errorf("%s, Coordinator nicht lesbar: %d %s, erwartet 503", name, code, antwort)
		}
		f.zeile(mensch, "is_human", false)
		if code, antwort := frage(); code < 400 || code >= 500 || !strings.Contains(antwort, "ein registrierter Mensch") && !strings.Contains(antwort, "not a registered human") {
			t.Errorf("%s, Coordinator kein Mensch: %d %s, erwartet eine Ablehnung", name, code, antwort)
		}
		f.zeile(mensch, "is_human", true)
	}
	if am, n := f.erneuertInDB(); am != 0 || n != 0 {
		t.Fatalf("abgelehnt, aber erneuert am %d, %d im Ausgang", am, n)
	}
	if code, antwort := eintragen(); code != http.StatusOK {
		t.Errorf("Eintragung mit lesbarem kaltem Konto: %d %s", code, antwort)
	}
	if code, antwort := erneuern(); code != http.StatusOK {
		t.Errorf("Erneuerung mit lesbarem kaltem Coordinator: %d %s", code, antwort)
	}
}

// Der Einspruch gegen eine Staffel laedt seine Konten erst im atomaren Teil.
// Ist das der Wallet oder eines Coordinators nicht zu lesen, heisst es
// "wiederholen", nicht "keine offene Staffel" oder "kein Mensch".
func TestStaffelEinspruch_KontoNichtLesbar_RealDB(t *testing.T) {
	f := neuerErneuerungsFall(t, 10)
	const grund = "Doppelregistrierung vermutet"
	var betreiber []seBetreiber
	for i := 0; i < staffelEinspruchQuorum; i++ {
		pub, priv, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		mk, mensch := neuerSchluessel(t)
		pubHex := hex.EncodeToString(pub)
		registerKonto(t, f.cs, mensch, true)
		b := seBetreiber{priv: priv, pubHex: pubHex, bindung: CoordinatorBindung{Mensch: mensch,
			MenschSig:     personalSign(t, mk, coordinatorFreigabeNachricht(pubHex)),
			SchluesselSig: hex.EncodeToString(ed25519.Sign(priv, []byte(coordinatorBesitzNachricht(mensch))))}}
		if err := f.cs.RegisterCoordinatorKey(pubHex, mensch, "", b.bindung.MenschSig, b.bindung.SchluesselSig, true); err != nil {
			t.Fatal(err)
		}
		verlaufEintrag(t, f.cs, mensch, distTestAddr(1970+i), f.jetzt-30*86400)
		betreiber = append(betreiber, b)
	}
	einspruch := func() (int, string) {
		issued := nowUnix()
		var bs []map[string]string
		for _, b := range betreiber {
			bs = append(bs, map[string]string{"public_key": b.pubHex, "signature": b.unterschreibe(grund, f.wallet, issued).Signature})
		}
		body, _ := json.Marshal(map[string]interface{}{"wallet": f.wallet, "issued_at": issued, "grund": grund, "bescheinigungen": bs})
		w := httptest.NewRecorder()
		(&APIServer{state: f.cs}).handleStaffelEinspruch(w, httptest.NewRequest(http.MethodPost, "/api/staffel/einspruch", bytes.NewReader(body)))
		return w.Code, w.Body.String()
	}
	alle := []string{f.wallet}
	for _, b := range betreiber {
		alle = append(alle, b.bindung.Mensch)
	}
	for name, addr := range map[string]string{"Wallet": f.wallet, "Coordinator": betreiber[staffelEinspruchQuorum-1].bindung.Mensch} {
		// Kalt ist nur dieses eine Konto.
		func() {
			f.cs.mu.Lock()
			defer f.cs.mu.Unlock()
			if err := f.cs.kontenLadenLocked(context.Background(), alle...); err != nil {
				t.Fatal(err)
			}
		}()
		kaltMachen(t, f.cs, addr)
		lesbar := kontenUnlesbar(t, f.cs)
		code, antwort := einspruch()
		lesbar()
		if !wiederholen503(code, antwort) {
			t.Errorf("%s nicht lesbar: %d %s, erwartet 503", name, code, antwort)
		}
	}
	for _, addr := range alle {
		kaltMachen(t, f.cs, addr)
	}
	if code, antwort := einspruch(); code != http.StatusOK || !strings.Contains(antwort, `"einspruch_am"`) {
		t.Fatalf("mit lesbaren kalten Konten: %d %s", code, antwort)
	}
}
