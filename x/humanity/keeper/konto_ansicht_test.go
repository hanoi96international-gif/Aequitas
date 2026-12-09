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

// Ansichten (oeffentliche Abfragen: /api/wirtschaft/konto und die Ansichten
// von Quanten-W) setzen kein Konto in cs.accounts ein. Ein kaltes Konto --
// eine Zeile in chain_accounts, aber nicht im Speicher -- lesen sie unter
// cs.mu.RLock mit kontostandAnsichtLocked: Eingesetzt wird nur unter
// cs.mu.Lock() (ensureAccountLoadedCtx). Setzte eine Ansicht ohne diese
// Sperre eine aeltere Zeile ein, waehrend ein Block dasselbe Konto laedt und
// aendert, stuende danach der alte Stand im Speicher (OFFEN.md, Eintraege zu
// handleWirtschaftKonto und zu den Ansichten von Quanten-W).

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
	// Fuer ein Konto im Speicher gilt dessen Stand, auch wenn die Zeile
	// (noch) anders lautet, etwa vor dem Abgleich des WAL.
	func() {
		cs.mu.Lock()
		defer cs.mu.Unlock()
		acc, _ := cs.accounts.Get(warm)
		acc.Balance = NewDecimal(71)
	}()

	lies := func(ctx context.Context, addr string) (Decimal, error) {
		cs.mu.RLock()
		defer cs.mu.RUnlock()
		return cs.kontostandAnsichtLocked(ctx, addr)
	}
	for _, f := range []struct {
		addr string
		will float64
	}{{warm, 71}, {kalt, 123.45}, {ohne, 0}} {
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

// Unter -race: Die Ansicht /api/wirtschaft/konto liest cs.satzPlan (im
// Gleichgewicht) und den Stand der Gruenderin (Gruendungsphase) nur unter
// cs.mu. Schreiber unter cs.mu.Lock() aendern beide daneben. Ohne Datenbank,
// laeuft also im ersten Schritt des Race-Jobs der CI.
func TestWirtschaftKonto_RechnetUnterSperre_OhneDB(t *testing.T) {
	ansichtNebenSchreiber := func(t *testing.T, cs *ChainState, adresse string, schreibe func(i int64)) {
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

	t.Run("Satz des Gleichgewichts", func(t *testing.T) {
		gleichgewichtAn(t)
		cs := newTestState()
		addHuman(cs, wMensch1, 30_000)
		ansichtNebenSchreiber(t, cs, wMensch1, func(i int64) {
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
		ansichtNebenSchreiber(t, cs, wFirmaA, func(i int64) {
			gruenderin.Balance = NewDecimal(3000 + float64(i%2))
		})
	})
}
