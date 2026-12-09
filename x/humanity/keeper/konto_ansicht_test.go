package keeper

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// Ansichten (oeffentliche Abfragen unter cs.mu.RLock) setzen kein Konto in
// cs.accounts ein. Ein kaltes Konto -- eine Zeile in chain_accounts, aber
// nicht im Speicher -- lesen sie mit kontostandAnsichtLocked: Eingesetzt wird
// nur unter cs.mu.Lock() (ensureAccountLoadedCtx). Setzte eine Ansicht unter
// RLock eine aeltere Zeile ein, waehrend ein Block dasselbe Konto laedt und
// aendert, stuende danach der alte Stand im Speicher (OFFEN.md, die Eintraege
// zu handleWirtschaftKonto und zu den Ansichten von Quanten-W).

// kaltMachen nimmt addr aus dem Speicher; die Zeile bleibt (wie ein Konto
// jenseits von maxInMemAccounts).
func kaltMachen(t *testing.T, cs *ChainState, addr string) {
	t.Helper()
	cs.mu.Lock()
	defer cs.mu.Unlock()
	cs.accounts.Delete(addr)
}

// imSpeicher: steht addr in cs.accounts?
func imSpeicher(cs *ChainState, addr string) bool {
	cs.mu.RLock()
	defer cs.mu.RUnlock()
	_, ok := cs.accounts.Get(addr)
	return ok
}

func abgebrochen() context.Context {
	ctx, abbrechen := context.WithCancel(context.Background())
	abbrechen()
	return ctx
}

func TestKontostandAnsicht_KaltesKontoNurGelesen_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	warm, kalt, ohne := distTestAddr(0x5101), distTestAddr(0x5102), distTestAddr(0x5103)
	seedNichtMensch(t, cs, warm, 70)
	seedNichtMensch(t, cs, kalt, 123.45)
	kaltMachen(t, cs, kalt)

	lies := func(ctx context.Context, addr string) (Decimal, error) {
		cs.mu.RLock()
		defer cs.mu.RUnlock()
		return cs.kontostandAnsichtLocked(ctx, addr)
	}
	for _, f := range []struct {
		addr string
		will float64
	}{{warm, 70}, {kalt, 123.45}, {ohne, 0}} {
		stand, err := lies(context.Background(), f.addr)
		if err != nil || stand != NewDecimal(f.will) {
			t.Errorf("%s: Stand %v (%v), erwartet %v", f.addr, stand.Float(), err, f.will)
		}
	}
	if imSpeicher(cs, kalt) || imSpeicher(cs, ohne) {
		t.Fatal("die Ansicht hat ein Konto in cs.accounts eingesetzt")
	}

	// Lesefehler: kommt zurueck, setzt nichts ein und merkt nichts vor.
	if _, err := lies(abgebrochen(), kalt); err == nil {
		t.Fatal("Lesefehler nicht gemeldet")
	}
	if imSpeicher(cs, kalt) || cs.kontoUnlesbar(kalt) {
		t.Fatal("ein Lesefehler der Ansicht hat den Zustand geaendert")
	}
}

// Eine Ansicht haelt cs.mu.RLock, waehrend sie liest; ein Block wartet so
// lange. Ist der Pool voll, gibt sie nach kontoAnsichtFrist auf, statt
// unbegrenzt auf eine Verbindung zu warten.
func TestKontostandAnsicht_WartetHoechstensDieFrist_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	kalt := distTestAddr(0x5104)
	seedNichtMensch(t, cs, kalt, 5)
	kaltMachen(t, cs, kalt)

	// Den Pool erschoepfen: hoechstens eine Verbindung, und die haelt der Test.
	vorher := cs.db.Stats().MaxOpenConnections
	cs.db.SetMaxOpenConns(1)
	t.Cleanup(func() { cs.db.SetMaxOpenConns(vorher) })
	conn, err := cs.db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	freigeben := sync.OnceFunc(func() { conn.Close() })
	t.Cleanup(freigeben)

	start := time.Now()
	fertig := make(chan error, 1)
	go func() {
		cs.mu.RLock()
		defer cs.mu.RUnlock()
		_, err := cs.kontostandAnsichtLocked(context.Background(), kalt)
		fertig <- err
	}()
	select {
	case err := <-fertig:
		if err == nil {
			t.Fatal("bei vollem Pool ohne Fehler gelesen")
		}
		if d := time.Since(start); d < kontoAnsichtFrist {
			t.Fatalf("nach %v aufgegeben, vor der Frist %v: %v", d, kontoAnsichtFrist, err)
		}
	case <-time.After(kontoAnsichtFrist + 5*time.Second):
		freigeben()
		<-fertig
		t.Fatalf("die Ansicht wartete laenger als %v auf eine Verbindung", kontoAnsichtFrist+5*time.Second)
	}
	if imSpeicher(cs, kalt) || cs.kontoUnlesbar(kalt) {
		t.Fatal("ein Lesefehler der Ansicht hat den Zustand geaendert")
	}
}

// Die Ansicht /api/wirtschaft/konto rechnet die Abgabe eines Unternehmens in
// der Gruendungsphase mit dem Stand der Gruenderin. Ist ihr Konto kalt, liest
// sie es nur und kommt zum selben Betrag wie der gesperrte Weg.
func TestWirtschaftKonto_KalteGruenderinNurGelesen_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	wirtschaftAn(t)
	schnellpfadLeeren(t, cs) // beim Start Geladenes verwerfen
	t.Cleanup(func() { schnellpfadLeeren(t, cs) })
	firma, gruenderin := distTestAddr(0x5111), distTestAddr(0x5112)
	seedConcurrentTestAccount(t, cs, gruenderin, 3000, time.Now().Unix())
	eroeffne(t, cs, context.Background(), firma, gruenderin)
	seedNichtMensch(t, cs, firma, 20_000)
	kaltMachen(t, cs, gruenderin)

	a := &APIServer{state: cs}
	frage := func(ctx context.Context) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		a.handleWirtschaftKonto(rec, httptest.NewRequest(http.MethodGet, "/api/wirtschaft/konto?adresse="+firma, nil).WithContext(ctx))
		return rec
	}
	rec := frage(context.Background())
	var antwort map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &antwort); rec.Code != http.StatusOK || err != nil {
		t.Fatalf("Antwort %d: %s (%v)", rec.Code, rec.Body.String(), err)
	}
	if imSpeicher(cs, gruenderin) {
		t.Fatal("die Ansicht hat das kalte Konto der Gruenderin in cs.accounts eingesetzt")
	}
	angezeigt, _ := antwort["abgabe_pro_monat_bei_diesem_stand"].(float64)

	// Lesefehler: 503 statt eines Betrags, der Zustand bleibt.
	if rec := frage(abgebrochen()); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("Lesefehler: Antwort %d, erwartet 503: %s", rec.Code, rec.Body.String())
	}
	if imSpeicher(cs, gruenderin) || cs.kontoUnlesbar(gruenderin) {
		t.Fatal("ein Lesefehler der Ansicht hat den Zustand geaendert")
	}

	// Derselbe Betrag ueber den gesperrten Weg (der das Konto laedt), und er
	// haengt wirklich am Stand der Gruenderin.
	cs.mu.Lock()
	defer cs.mu.Unlock()
	acc, _ := cs.accounts.Get(firma)
	jetzt := time.Now().Unix()
	grundlage := cs.umlaufStandLocked(acc, jetzt)
	gesperrt := cs.umlaufBetrag(firma, artUnternehmen, grundlage, jetzt, sekundenJeMonat)
	ohneGruenderin := cs.umlaufBetragMit(firma, artUnternehmen, grundlage, jetzt, sekundenJeMonat, func(string) float64 { return 0 })
	if angezeigt != gesperrt || gesperrt == ohneGruenderin {
		t.Fatalf("Ansicht %v, gesperrter Weg %v, ohne Gruenderin %v", angezeigt, gesperrt, ohneGruenderin)
	}
}

// Die Ansichten von Quanten-W (Note, Token, Stand) rechnen mit dem Stand des
// Topfs. Ist er kalt, lesen sie ihn nur. Ist er nicht zu lesen, gibt es keine
// Ansicht (503) und keinen zwischengespeicherten falschen Stand.
func TestQuantenWAnsichten_KalterTopfNurGelesen_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	seedNichtMensch(t, cs, quantenWTopfAddr, 77)
	kaltMachen(t, cs, quantenWTopfAddr)
	kNote, kToken := strings.Repeat("a1", 32), strings.Repeat("b2", 32)
	cs.quantenWReg.Store(neuerQuantenWStand(&quantenWRegister{
		Noten: map[string]*quantenWEintrag{kNote: {note: &quantenWNote{}, Anteile: 1}},
		Token: map[string]*quantenWSEintrag{kToken: {token: &quantenSToken{}, Anteile: 1}},
	}, ""))
	a := &APIServer{state: cs}

	// Zuerst die Handler mit einem Lesefehler (noch nichts zwischengespeichert).
	rec := httptest.NewRecorder()
	a.handleQuantenWStand(rec, httptest.NewRequest(http.MethodGet, "/api/quanten-w/stand", nil).WithContext(abgebrochen()))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("Stand mit Lesefehler: %d, erwartet 503: %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	a.handleQuantenWNote(rec, httptest.NewRequest(http.MethodGet, "/api/quanten-w/note?k="+kNote, nil).WithContext(abgebrochen()))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("Note mit Lesefehler: %d, erwartet 503: %s", rec.Code, rec.Body.String())
	}
	for _, k := range []string{kNote, kToken} {
		if v, err := cs.quantenWNoteAnsicht(abgebrochen(), k); err == nil {
			t.Fatalf("%s: Lesefehler nicht gemeldet (%v)", k, v)
		}
	}
	if imSpeicher(cs, quantenWTopfAddr) || cs.kontoUnlesbar(quantenWTopfAddr) {
		t.Fatal("ein Lesefehler der Ansicht hat den Zustand geaendert")
	}

	const halb = 38_500_000 // ein Anteil von zweien an 77 AEQ, in Mikro-AEQ
	for _, k := range []string{kNote, kToken} {
		v, err := cs.quantenWNoteAnsicht(context.Background(), k)
		if err != nil || v == nil || v["wert_mikro"] != int64(halb) {
			t.Fatalf("%s: Ansicht %v (%v), erwartet wert_mikro %d", k, v, err, halb)
		}
	}
	t0 := time.Unix(1_900_000_000, 0)
	if s := cs.quantenWStand(context.Background(), t0); s == nil || s.TopfMikro != 2*halb {
		t.Fatalf("Stand: %+v, erwartet TopfMikro %d", s, 2*halb)
	}
	if imSpeicher(cs, quantenWTopfAddr) {
		t.Fatal("eine Ansicht hat den kalten Topf in cs.accounts eingesetzt")
	}

	// Nach Ablauf: Ein Lesefehler liefert nichts; die naechste Anfrage rechnet
	// mit dem neuen Stand.
	if _, err := cs.db.Exec(`UPDATE chain_accounts SET balance = 99 WHERE lower(address) = $1`, quantenWTopfAddr); err != nil {
		t.Fatal(err)
	}
	if s := cs.quantenWStand(abgebrochen(), t0.Add(quantenWStandFrische)); s != nil {
		t.Fatalf("Stand mit Lesefehler: %+v, erwartet nil", s)
	}
	if s := cs.quantenWStand(context.Background(), t0.Add(quantenWStandFrische+time.Second)); s == nil || s.TopfMikro != 99_000_000 {
		t.Fatalf("Stand nach dem Lesefehler: %+v, erwartet TopfMikro 99000000", s)
	}
}

// wirtschaftAnsichtNebenSchreiber fragt /api/wirtschaft/konto fuer adresse
// 200-mal ab, waehrend ein Schreiber unter cs.mu.Lock() schreibe aufruft.
// Unter -race faellt so jedes Lesen dessen auf, was schreibe aendert, das
// die Ansicht ohne cs.mu liest.
func wirtschaftAnsichtNebenSchreiber(t *testing.T, cs *ChainState, adresse string, schreibe func(i int64)) {
	t.Helper()
	a := &APIServer{state: cs}
	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := int64(1); ; i++ {
			select {
			case <-stop:
				return
			default:
			}
			cs.mu.Lock()
			schreibe(i)
			cs.mu.Unlock()
		}
	}()
	defer func() { close(stop); wg.Wait() }()
	for i := 0; i < 200; i++ {
		rec := httptest.NewRecorder()
		a.handleWirtschaftKonto(rec, httptest.NewRequest(http.MethodGet, "/api/wirtschaft/konto?adresse="+adresse, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("Antwort %d: %s", rec.Code, rec.Body.String())
		}
	}
}

// Unter -race: Die Ansicht /api/wirtschaft/konto liest cs.satzPlan (im
// Gleichgewicht) und den Stand der Gruenderin (Gruendungsphase) nur unter
// cs.mu. Schreiber unter cs.mu.Lock() aendern beide daneben. Ohne Datenbank,
// laeuft also im ersten Schritt des Race-Jobs der CI.
func TestWirtschaftKonto_RechnetUnterSperre_OhneDB(t *testing.T) {
	t.Run("Satz des Gleichgewichts", func(t *testing.T) {
		gleichgewichtAn(t)
		cs := newTestState()
		addHuman(cs, wMensch1, 30_000)
		wirtschaftAnsichtNebenSchreiber(t, cs, wMensch1, func(i int64) {
			cs.satzPlan = satzPlan{Stufen: []satzStufe{{Ab: 1, Bp: satzVorgabeBp}}, Zuletzt: i}
		})
	})
	t.Run("Stand der Gruenderin", func(t *testing.T) {
		wirtschaftAn(t)
		cs := newTestState()
		addHuman(cs, wMensch1, 3000)
		eroeffne(t, cs, context.Background(), wFirmaA, wMensch1)
		geben(cs, wFirmaA, 20_000)
		gruenderin, _ := cs.accounts.Get(wMensch1)
		wirtschaftAnsichtNebenSchreiber(t, cs, wFirmaA, func(i int64) {
			gruenderin.Balance = NewDecimal(3000 + float64(i%2))
		})
	})
}

// Die Ansicht /api/wirtschaft/konto zeigt ein kaltes abgefragtes Konto wie
// ein warmes: Art, Guthaben, LP-Wert und Abgabe stimmen ueberein, und das
// Konto steht danach nicht in cs.accounts. Ist die Zeile nicht zu lesen,
// antwortet sie mit 503 statt mit Stand 0 und Art "frei".
func TestWirtschaftKonto_KaltesKontoNurGelesen_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	wirtschaftAn(t)
	schnellpfadLeeren(t, cs) // beim Start Geladenes verwerfen
	t.Cleanup(func() { schnellpfadLeeren(t, cs) })
	firma, gruenderin, mensch, ohne := distTestAddr(0x5121), distTestAddr(0x5122), distTestAddr(0x5123), distTestAddr(0x5124)
	seedConcurrentTestAccount(t, cs, gruenderin, 3000, time.Now().Unix())
	eroeffne(t, cs, context.Background(), firma, gruenderin)
	seedNichtMensch(t, cs, firma, 20_000)
	seedConcurrentTestAccount(t, cs, mensch, 4321, time.Now().Unix())
	func() {
		// LP-Anteile der Firma, damit auch lp_wert aus der Zeile kommt.
		cs.mu.Lock()
		defer cs.mu.Unlock()
		cs.pool.ReserveAEQ, cs.pool.TotalLPShares = NewDecimal(1000), NewDecimal(100)
		acc, _ := cs.accounts.Get(firma)
		acc.LPShares = NewDecimal(10)
		if err := cs.saveAccountToDB(acc); err != nil {
			t.Fatal(err)
		}
	}()

	a := &APIServer{state: cs}
	frage := func(ctx context.Context, addr string) (int, map[string]interface{}) {
		rec := httptest.NewRecorder()
		a.handleWirtschaftKonto(rec, httptest.NewRequest(http.MethodGet, "/api/wirtschaft/konto?adresse="+addr, nil).WithContext(ctx))
		var antwort map[string]interface{}
		if rec.Code == http.StatusOK {
			if err := json.Unmarshal(rec.Body.Bytes(), &antwort); err != nil {
				t.Fatalf("%s: %v", addr, err)
			}
		}
		return rec.Code, antwort
	}
	felder := []string{"art", "guthaben", "lp_wert", "abgabe_grundlage", "abgabe_pro_monat_bei_diesem_stand"}
	for _, f := range []struct {
		addr, art string
		guthaben  float64
	}{{firma, "unternehmen", 20_000}, {mensch, "mensch", 4321}} {
		code, warm := frage(context.Background(), f.addr)
		if code != http.StatusOK || warm["art"] != f.art || warm["guthaben"] != f.guthaben {
			t.Fatalf("%s warm: Antwort %d %v", f.addr, code, warm)
		}
		kaltMachen(t, cs, f.addr)
		code, kalt := frage(context.Background(), f.addr)
		if code != http.StatusOK {
			t.Fatalf("%s kalt: Antwort %d", f.addr, code)
		}
		for _, k := range felder {
			if kalt[k] != warm[k] {
				t.Errorf("%s: %s kalt %v, warm %v", f.addr, k, kalt[k], warm[k])
			}
		}
		if imSpeicher(cs, f.addr) {
			t.Fatalf("%s: die Ansicht hat das kalte Konto in cs.accounts eingesetzt", f.addr)
		}

		// Lesefehler: 503, der Zustand bleibt.
		if code, antwort := frage(abgebrochen(), f.addr); code != http.StatusServiceUnavailable {
			t.Fatalf("%s mit Lesefehler: Antwort %d %v, erwartet 503", f.addr, code, antwort)
		}
		if imSpeicher(cs, f.addr) || cs.kontoUnlesbar(f.addr) {
			t.Fatalf("%s: ein Lesefehler der Ansicht hat den Zustand geaendert", f.addr)
		}
	}
	// Die Firma haelt 10 von 100 Anteilen an 1000 AEQ: lp_wert 100, auch kalt.
	if _, kalt := frage(context.Background(), firma); kalt["lp_wert"] != 100.0 {
		t.Fatalf("lp_wert der kalten Firma %v, erwartet 100", kalt["lp_wert"])
	}

	// Ohne Zeile: Art "frei", Stand 0, nichts eingesetzt.
	code, leer := frage(context.Background(), ohne)
	if code != http.StatusOK || leer["art"] != "frei" || leer["guthaben"] != 0.0 || imSpeicher(cs, ohne) {
		t.Fatalf("ohne Zeile: Antwort %d %v", code, leer)
	}
}

// Ist der Pool voll, gibt die Ansicht eines kalten Kontos nach
// kontoAnsichtFrist mit 503 auf, statt unbegrenzt auf eine Verbindung zu
// warten.
func TestWirtschaftKonto_KaltesKontoWartetHoechstensDieFrist_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	kalt := distTestAddr(0x5125)
	seedNichtMensch(t, cs, kalt, 5)
	kaltMachen(t, cs, kalt)

	vorher := cs.db.Stats().MaxOpenConnections
	cs.db.SetMaxOpenConns(1)
	t.Cleanup(func() { cs.db.SetMaxOpenConns(vorher) })
	conn, err := cs.db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	freigeben := sync.OnceFunc(func() { conn.Close() })
	t.Cleanup(freigeben)

	a := &APIServer{state: cs}
	start := time.Now()
	fertig := make(chan int, 1)
	go func() {
		rec := httptest.NewRecorder()
		a.handleWirtschaftKonto(rec, httptest.NewRequest(http.MethodGet, "/api/wirtschaft/konto?adresse="+kalt, nil))
		fertig <- rec.Code
	}()
	select {
	case code := <-fertig:
		if code != http.StatusServiceUnavailable {
			t.Fatalf("bei vollem Pool: Antwort %d, erwartet 503", code)
		}
		if d := time.Since(start); d < kontoAnsichtFrist {
			t.Fatalf("nach %v aufgegeben, vor der Frist %v", d, kontoAnsichtFrist)
		}
	case <-time.After(kontoAnsichtFrist + 5*time.Second):
		freigeben()
		<-fertig
		t.Fatalf("die Ansicht wartete laenger als %v auf eine Verbindung", kontoAnsichtFrist+5*time.Second)
	}
	if imSpeicher(cs, kalt) || cs.kontoUnlesbar(kalt) {
		t.Fatal("ein Lesefehler der Ansicht hat den Zustand geaendert")
	}
}

// Unter -race: Auch fuer ein kaltes Konto rechnet die Ansicht unter
// cs.mu.RLock; ein Schreiber unter cs.mu.Lock() aendert daneben den Pool, aus
// dem lp_wert kommt. Braucht die Datenbank, laeuft also im zweiten Schritt
// des Race-Jobs der CI.
func TestWirtschaftKonto_KaltRechnetUnterSperre_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	kalt := distTestAddr(0x5126)
	seedNichtMensch(t, cs, kalt, 500)
	kaltMachen(t, cs, kalt)
	wirtschaftAnsichtNebenSchreiber(t, cs, kalt, func(i int64) {
		cs.pool.TotalLPShares = NewDecimal(float64(100 + i%2))
	})
	if imSpeicher(cs, kalt) {
		t.Fatal("die Ansicht hat das kalte Konto in cs.accounts eingesetzt")
	}
}

// kontoNurLesenCtx trennt "keine Zeile" (nil, nil) von einem Lesefehler
// (nil, err). kontoNurLesen (readAccount, GetDemurrageStatus) meldet wie
// vorher ok nur mit gelesener Zeile. Keiner von beiden setzt ein Konto ein
// oder merkt einen Fehler vor.
func TestKontoNurLesen_OkNurMitZeile_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	da, ohne := distTestAddr(0x5127), distTestAddr(0x5128)
	seedNichtMensch(t, cs, da, 42)
	kaltMachen(t, cs, da)

	if acc, err := cs.kontoNurLesenCtx(context.Background(), da); err != nil || acc == nil || acc.Balance != NewDecimal(42) {
		t.Fatalf("mit Zeile: %+v (%v)", acc, err)
	}
	if acc, err := cs.kontoNurLesenCtx(context.Background(), ohne); err != nil || acc != nil {
		t.Fatalf("ohne Zeile: %+v (%v), erwartet nil ohne Fehler", acc, err)
	}
	if acc, err := cs.kontoNurLesenCtx(abgebrochen(), da); err == nil || acc != nil {
		t.Fatalf("Lesefehler: %+v (%v), erwartet nil mit Fehler", acc, err)
	}
	if acc, ok := cs.kontoNurLesen(da); !ok || acc.Balance != NewDecimal(42) {
		t.Fatalf("kontoNurLesen mit Zeile: %+v %v", acc, ok)
	}
	if acc, ok := cs.kontoNurLesen(ohne); ok || acc != nil {
		t.Fatalf("kontoNurLesen ohne Zeile: %+v %v", acc, ok)
	}
	if imSpeicher(cs, da) || imSpeicher(cs, ohne) || cs.kontoUnlesbar(da) {
		t.Fatal("ein Lesen hat den Zustand geaendert")
	}
}
