package keeper

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// Ansichten (oeffentliche Abfragen: /api/wirtschaft/konto und die Ansichten
// von Quanten-W) setzen kein Konto in cs.accounts ein. Ein kaltes Konto --
// eine Zeile in chain_accounts, aber nicht im Speicher -- lesen sie vor ihrer
// Sperre mit kontostandVorLesen, ohne cs.mu, und nehmen den Stand unter
// cs.mu.RLock mit kontostandAnsichtLocked. Eingesetzt wird nur unter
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

// standImSpeicher setzt den Stand eines Kontos im Speicher, ohne die Zeile.
func standImSpeicher(t *testing.T, cs *ChainState, addr string, stand float64) {
	t.Helper()
	cs.mu.Lock()
	defer cs.mu.Unlock()
	acc, ok := cs.accounts.Get(addr)
	if !ok {
		t.Fatalf("%s steht nicht im Speicher", addr)
	}
	acc.Balance = NewDecimal(stand)
}

// wirtschaftKontoFragen ruft die Ansicht fuer addr: Status (-1, wenn eine
// Antwort mit 200 kein JSON ist) und die angezeigte Abgabe.
func wirtschaftKontoFragen(cs *ChainState, ctx context.Context, addr string) (int, float64) {
	rec := httptest.NewRecorder()
	(&APIServer{state: cs}).handleWirtschaftKonto(rec, httptest.NewRequest(http.MethodGet, "/api/wirtschaft/konto?adresse="+addr, nil).WithContext(ctx))
	var antwort map[string]interface{}
	if rec.Code == http.StatusOK && json.Unmarshal(rec.Body.Bytes(), &antwort) != nil {
		return -1, 0
	}
	abgabe, _ := antwort["abgabe_pro_monat_bei_diesem_stand"].(float64)
	return rec.Code, abgabe
}

// abgabeMit: die Abgabe von firma ueber den gesperrten Weg; gruender gibt
// den Stand der Gruenderin.
func abgabeMit(cs *ChainState, firma string, gruender func(string) float64) float64 {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	acc, _ := cs.accounts.Get(firma)
	jetzt := time.Now().Unix()
	return cs.umlaufBetragMit(firma, artUnternehmen, cs.umlaufStandLocked(acc, jetzt), jetzt, sekundenJeMonat, gruender)
}

// kalteGruenderin: mit Datenbank ein Unternehmen (20.000) in der
// Gruendungsphase, dessen Gruenderin (3000) ein kaltes Konto hat.
func kalteGruenderin(t *testing.T, n int) (cs *ChainState, firma, gruenderin string) {
	t.Helper()
	cs = newConcurrentTransferTestState(t)
	wirtschaftAn(t)
	schnellpfadLeeren(t, cs) // beim Start Geladenes verwerfen
	t.Cleanup(func() { schnellpfadLeeren(t, cs) })
	firma, gruenderin = distTestAddr(n), distTestAddr(n+1)
	seedConcurrentTestAccount(t, cs, gruenderin, 3000, time.Now().Unix())
	eroeffne(t, cs, context.Background(), firma, gruenderin)
	seedNichtMensch(t, cs, firma, 20_000)
	kaltMachen(t, cs, gruenderin)
	return cs, firma, gruenderin
}

func TestKontostandAnsicht_KaltesKontoNurGelesen_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	warm, kalt, ohne := distTestAddr(0x5101), distTestAddr(0x5102), distTestAddr(0x5103)
	seedNichtMensch(t, cs, warm, 70)
	seedNichtMensch(t, cs, kalt, 123.45)
	kaltMachen(t, cs, kalt)
	// Fuer ein Konto im Speicher gilt dessen Stand, auch wenn die Zeile
	// (noch) anders lautet, etwa vor dem Abgleich des WAL.
	standImSpeicher(t, cs, warm, 71)

	unterSperre := func(addr string, v kontostandVorab) (Decimal, error) {
		cs.mu.RLock()
		defer cs.mu.RUnlock()
		return cs.kontostandAnsichtLocked(addr, v)
	}
	vorab := func(ctx context.Context, addr string) kontostandVorab {
		v, err := cs.kontostandVorLesen(ctx, addr)
		if err != nil {
			t.Fatalf("%s: %v", addr, err)
		}
		return v
	}
	for _, f := range []struct {
		addr string
		will float64
	}{{warm, 71}, {kalt, 123.45}, {ohne, 0}} {
		if stand, err := unterSperre(f.addr, vorab(context.Background(), f.addr)); err != nil || stand != NewDecimal(f.will) {
			t.Errorf("%s: Stand %v (%v), erwartet %v", f.addr, stand.Float(), err, f.will)
		}
	}
	if imSpeicher(cs, kalt) || imSpeicher(cs, ohne) {
		t.Fatal("die Ansicht hat ein Konto in cs.accounts eingesetzt")
	}

	// Lesefehler: kommt zurueck, setzt nichts ein und merkt nichts vor.
	if _, err := cs.kontostandVorLesen(abgebrochen(), kalt); err == nil {
		t.Fatal("Lesefehler nicht gemeldet")
	}
	if imSpeicher(cs, kalt) || cs.kontoUnlesbar(kalt) {
		t.Fatal("ein Lesefehler der Ansicht hat den Zustand geaendert")
	}

	// Unter der Sperre gilt das Konto im Speicher, auch wenn vorher seine
	// Zeile gelesen wurde: Ein Block hat es inzwischen geladen und geaendert.
	v := vorab(context.Background(), kalt)
	func() {
		cs.mu.Lock()
		defer cs.mu.Unlock()
		cs.ensureAccountLoadedCtx(context.Background(), kalt)
	}()
	standImSpeicher(t, cs, kalt, 200)
	if stand, err := unterSperre(kalt, v); err != nil || stand != NewDecimal(200) {
		t.Fatalf("Stand %v (%v), erwartet 200 aus dem Speicher", stand.Float(), err)
	}

	// Ohne passenden vorher gelesenen Stand gibt es keinen: Das Konto stand
	// beim Vorlesen im Speicher und ist es unter der Sperre nicht mehr, oder
	// der Stand gilt einer anderen Adresse.
	v = vorab(context.Background(), warm)
	kaltMachen(t, cs, warm)
	for _, v := range []kontostandVorab{v, vorab(context.Background(), ohne)} {
		if stand, err := unterSperre(warm, v); !errors.Is(err, errKontoNichtVorGelesen) {
			t.Fatalf("vorher gelesen %+v: Stand %v (%v), erwartet errKontoNichtVorGelesen", v, stand.Float(), err)
		}
	}
}

// Die Ansicht /api/wirtschaft/konto rechnet die Abgabe eines Unternehmens in
// der Gruendungsphase mit dem Stand der Gruenderin. Ist ihr Konto kalt, liest
// sie es nur und kommt zum selben Betrag wie der gesperrte Weg.
func TestWirtschaftKonto_KalteGruenderinNurGelesen_RealDB(t *testing.T) {
	cs, firma, gruenderin := kalteGruenderin(t, 0x5111)
	code, angezeigt := wirtschaftKontoFragen(cs, context.Background(), firma)
	if code != http.StatusOK || imSpeicher(cs, gruenderin) {
		t.Fatalf("Antwort %d, Konto der Gruenderin eingesetzt: %v", code, imSpeicher(cs, gruenderin))
	}

	// Lesefehler: 503 statt eines Betrags, der Zustand bleibt.
	if code, _ := wirtschaftKontoFragen(cs, abgebrochen(), firma); code != http.StatusServiceUnavailable {
		t.Fatalf("Lesefehler: Antwort %d, erwartet 503", code)
	}
	if imSpeicher(cs, gruenderin) || cs.kontoUnlesbar(gruenderin) {
		t.Fatal("ein Lesefehler der Ansicht hat den Zustand geaendert")
	}

	// Derselbe Betrag ueber den gesperrten Weg (gruenderStand laedt das
	// Konto), und er haengt wirklich am Stand der Gruenderin.
	gesperrt := abgabeMit(cs, firma, cs.gruenderStand)
	if ohne := abgabeMit(cs, firma, func(string) float64 { return 0 }); angezeigt != gesperrt || gesperrt == ohne {
		t.Fatalf("Ansicht %v, gesperrter Weg %v, ohne Gruenderin %v", angezeigt, gesperrt, ohne)
	}
}

// Vor dem Gleichgewicht und bei einem Stand ueber 0 fragt die Abgabe eines
// Unternehmens nach seiner Gruenderin (umlaufBetragRohMit), sonst nicht. Dann
// liest die Ansicht auch ihre Zeile nicht vor: Selbst bei einem Lesefehler
// antwortet sie mit 200 und dem Betrag des gesperrten Wegs, nicht mit 503.
func TestWirtschaftKonto_GruenderinNurWennGebraucht_RealDB(t *testing.T) {
	cs, firma, gruenderin := kalteGruenderin(t, 0x5115)
	nieGefragt := func(string) float64 {
		t.Error("die Abgabe fragt nach der Gruenderin")
		return 0
	}
	fragen := func(fall string) {
		t.Helper()
		code, angezeigt := wirtschaftKontoFragen(cs, abgebrochen(), firma)
		if gesperrt := abgabeMit(cs, firma, nieGefragt); code != http.StatusOK || angezeigt != gesperrt {
			t.Fatalf("%s: Antwort %d, Ansicht %v, gesperrter Weg %v", fall, code, angezeigt, gesperrt)
		}
		if imSpeicher(cs, gruenderin) || cs.kontoUnlesbar(gruenderin) {
			t.Fatalf("%s: die Ansicht hat den Zustand geaendert", fall)
		}
	}
	standImSpeicher(t, cs, firma, 0)
	fragen("Stand 0")
	standImSpeicher(t, cs, firma, 20_000)
	gleichgewichtAn(t)
	fragen("Gleichgewicht")
}

// Missbrauch mit vollem Pool: Die Ansicht wartet auf eine Verbindung fuer die
// Zeile der kalten Gruenderin, ohne dabei cs.mu zu halten; ein Block bekommt
// cs.mu.Lock() sofort. Nach kontoAnsichtFrist gibt sie mit 503 auf, statt
// unbegrenzt zu warten.
func TestWirtschaftKonto_VollerPoolSperrtKeinenBlock_RealDB(t *testing.T) {
	cs, firma, gruenderin := kalteGruenderin(t, 0x5113)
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
	fertig := make(chan int, 1)
	go func() {
		code, _ := wirtschaftKontoFragen(cs, context.Background(), firma)
		fertig <- code
	}()
	// Nach einer Sekunde wartet die Ansicht laengst auf eine Verbindung.
	time.Sleep(time.Second)
	gesperrt := make(chan struct{})
	go func() { cs.mu.Lock(); cs.mu.Unlock(); close(gesperrt) }()
	select {
	case <-gesperrt:
	case <-time.After(time.Second):
		freigeben()
		t.Fatal("cs.mu.Lock() wartet auf die Ansicht, die auf eine Verbindung wartet")
	}
	select {
	case code := <-fertig:
		if d := time.Since(start); code != http.StatusServiceUnavailable || d < kontoAnsichtFrist {
			t.Fatalf("bei vollem Pool: Antwort %d nach %v, erwartet 503 nach der Frist %v", code, d, kontoAnsichtFrist)
		}
	case <-time.After(kontoAnsichtFrist + 5*time.Second):
		freigeben()
		<-fertig
		t.Fatalf("die Ansicht wartete laenger als %v auf eine Verbindung", kontoAnsichtFrist+5*time.Second)
	}
	if imSpeicher(cs, gruenderin) || cs.kontoUnlesbar(gruenderin) {
		t.Fatal("ein Lesefehler der Ansicht hat den Zustand geaendert")
	}
}

// Ohne Datenbank hat eine Gruenderin ohne Konto den Stand 0: Die Ansicht
// antwortet mit 200 und der Abgabe wie bei Stand 0, nicht mit 503.
func TestWirtschaftKonto_GruenderinOhneKonto_OhneDB(t *testing.T) {
	wirtschaftAn(t)
	cs := newTestState()
	addHuman(cs, wMensch1, 3000)
	eroeffne(t, cs, context.Background(), wFirmaA, wMensch1)
	geben(cs, wFirmaA, 20_000)
	kaltMachen(t, cs, wMensch1) // ohne Datenbank: kein Konto mehr
	code, angezeigt := wirtschaftKontoFragen(cs, context.Background(), wFirmaA)
	beiNull := abgabeMit(cs, wFirmaA, func(string) float64 { return 0 })
	if beiStand := abgabeMit(cs, wFirmaA, func(string) float64 { return 3000 }); code != http.StatusOK || angezeigt != beiNull || beiNull == beiStand {
		t.Fatalf("Antwort %d, Ansicht %v, bei Stand 0 %v, bei Stand 3000 %v", code, angezeigt, beiNull, beiStand)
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
	// Frisch zwischengespeichert: Die Antwort kommt ohne Vorlesen, auch bei
	// einem Lesefehler.
	if s := cs.quantenWStand(abgebrochen(), t0.Add(time.Second)); s == nil || s.TopfMikro != 2*halb {
		t.Fatalf("frischer Stand mit Lesefehler: %+v, erwartet den zwischengespeicherten", s)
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
	// Der Lesefehler hat den Zwischenspeicher nicht ersetzt: Fuer eine Anfrage,
	// deren Zeit noch in seine Frische faellt, gilt er weiter.
	if s := cs.quantenWStand(abgebrochen(), t0.Add(2*time.Second)); s == nil || s.TopfMikro != 2*halb {
		t.Fatalf("Stand nach dem Lesefehler, Zeit im Zwischenspeicher: %+v, erwartet TopfMikro %d", s, 2*halb)
	}
	if s := cs.quantenWStand(context.Background(), t0.Add(quantenWStandFrische+time.Second)); s == nil || s.TopfMikro != 99_000_000 {
		t.Fatalf("Stand nach dem Lesefehler: %+v, erwartet TopfMikro 99000000", s)
	}

	// Ohne Note und Token braucht die Ansicht den Topf nicht und liest nichts
	// vor: Auch mit einem Lesefehler gibt es 404 (unbekannt) und 200 (S3,
	// beendet).
	kTot, kS3 := strings.Repeat("c3", 32), strings.Repeat("e5", 32)
	cs.quantenWReg.Store(neuerQuantenWStand(&quantenWRegister{
		Tote: map[string]int64{kTot: 1},
		S3:   map[string]*quantenS3Vormerkung{kS3: {}},
	}, ""))
	for k, will := range map[string]int{strings.Repeat("d4", 32): http.StatusNotFound, kTot: http.StatusOK, kS3: http.StatusOK} {
		rec = httptest.NewRecorder()
		a.handleQuantenWNote(rec, httptest.NewRequest(http.MethodGet, "/api/quanten-w/note?k="+k, nil).WithContext(abgebrochen()))
		if rec.Code != will {
			t.Fatalf("%s mit Lesefehler: %d, erwartet %d: %s", k, rec.Code, will, rec.Body.String())
		}
	}
}

// Missbrauch mit vollem Pool: Note und Stand warten auf eine Verbindung fuer
// den kalten Topf, ohne cs.mu oder die Sperre des Zwischenspeichers zu
// halten. Nach kontoAnsichtFrist geben beide auf.
func TestQuantenWAnsichten_VollerPoolSperrtNichts_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	seedNichtMensch(t, cs, quantenWTopfAddr, 77)
	kaltMachen(t, cs, quantenWTopfAddr)
	kNote := strings.Repeat("a1", 32)
	cs.quantenWReg.Store(neuerQuantenWStand(&quantenWRegister{
		Noten: map[string]*quantenWEintrag{kNote: {note: &quantenWNote{}, Anteile: 1}},
	}, ""))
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
	fertig := make(chan string, 2)
	go func() {
		if v, err := cs.quantenWNoteAnsicht(context.Background(), kNote); v != nil || err == nil {
			fertig <- "Note ohne Fehler"
			return
		}
		fertig <- ""
	}()
	go func() {
		if s := cs.quantenWStand(context.Background(), time.Unix(1_950_000_000, 0)); s != nil {
			fertig <- "Stand ohne Fehler"
			return
		}
		fertig <- ""
	}()
	// Nach einer Sekunde warten beide laengst auf eine Verbindung.
	time.Sleep(time.Second)
	frei := make(chan struct{})
	go func() {
		cs.mu.Lock()
		cs.mu.Unlock()
		quantenWStandZwischen.Lock()
		quantenWStandZwischen.Unlock()
		close(frei)
	}()
	select {
	case <-frei:
	case <-time.After(time.Second):
		freigeben()
		t.Fatal("cs.mu oder der Zwischenspeicher wartet auf eine Ansicht, die auf eine Verbindung wartet")
	}
	for i := 0; i < 2; i++ {
		select {
		case fehler := <-fertig:
			if d := time.Since(start); fehler != "" || d < kontoAnsichtFrist {
				t.Fatalf("bei vollem Pool: %q nach %v, erwartet ein Fehler nach der Frist %v", fehler, d, kontoAnsichtFrist)
			}
		case <-time.After(kontoAnsichtFrist + 5*time.Second):
			freigeben()
			t.Fatalf("eine Ansicht wartete laenger als %v auf eine Verbindung", kontoAnsichtFrist+5*time.Second)
		}
	}
	if imSpeicher(cs, quantenWTopfAddr) || cs.kontoUnlesbar(quantenWTopfAddr) {
		t.Fatal("ein Lesefehler der Ansicht hat den Zustand geaendert")
	}
}

// quantenWMikroAnsichtLocked rechnet wie quantenWMikroLocked im Block: 0,
// wenn der Stand nicht positiv ist, sonst Mikro-AEQ; gleich, ob der Stand im
// Speicher steht oder vorher gelesen wurde. Fehlt beides, gibt es keinen
// Stand, sondern errKontoNichtVorGelesen.
func TestQuantenWMikroAnsicht_WieImBlock_OhneDB(t *testing.T) {
	cs := newTestState()
	addr := distTestAddr(0x5121)
	for _, stand := range []float64{-5, 0, 77.5} {
		func() {
			cs.mu.Lock()
			defer cs.mu.Unlock()
			cs.accounts.Set(addr, &AccountState{Address: addr, Balance: NewDecimal(stand)})
			block := cs.quantenWMikroLocked(context.Background(), addr)
			ausSpeicher, err1 := cs.quantenWMikroAnsichtLocked(addr, kontostandVorab{})
			cs.accounts.Delete(addr)
			vorher, err2 := cs.quantenWMikroAnsichtLocked(addr, kontostandVorab{addr: addr, stand: NewDecimal(stand), gelesen: true})
			if err1 != nil || err2 != nil || ausSpeicher != block || vorher != block || (stand > 0) != (block > 0) {
				t.Errorf("Stand %v: Block %d, Ansicht %d (%v), vorher gelesen %d (%v)", stand, block, ausSpeicher, err1, vorher, err2)
			}
			if ohne, err := cs.quantenWMikroAnsichtLocked(addr, kontostandVorab{}); !errors.Is(err, errKontoNichtVorGelesen) {
				t.Errorf("Stand %v, weder im Speicher noch vorher gelesen: %d (%v), erwartet errKontoNichtVorGelesen", stand, ohne, err)
			}
		}()
	}
}

// Ohne Datenbank: Steht der Topf unter der Sperre nicht im Speicher und
// wurde er nicht vorgelesen, geben Note und Token den Fehler, statt mit Topf 0
// zu rechnen; mit vorgelesenem Stand rechnen beide mit ihm. S3, beendete und
// unbekannte k brauchen den Topf nicht und geben keinen Fehler.
func TestQuantenWMikroAnsicht_NoteUndTokenOhneTopf_OhneDB(t *testing.T) {
	cs := newTestState()
	if imSpeicher(cs, quantenWTopfAddr) {
		t.Fatal("Voraussetzung: Der Topf steht nicht im Speicher")
	}
	kNote, kToken, kS3, kTot := strings.Repeat("a1", 32), strings.Repeat("b2", 32), strings.Repeat("e5", 32), strings.Repeat("c3", 32)
	cs.quantenWReg.Store(neuerQuantenWStand(&quantenWRegister{
		Noten: map[string]*quantenWEintrag{kNote: {note: &quantenWNote{}, Anteile: 1}},
		Token: map[string]*quantenWSEintrag{kToken: {token: &quantenSToken{}, Anteile: 1}},
		S3:    map[string]*quantenS3Vormerkung{kS3: {}},
		Tote:  map[string]int64{kTot: 1},
	}, ""))
	ansicht := func(k string, v kontostandVorab) (map[string]interface{}, error) {
		cs.mu.RLock()
		defer cs.mu.RUnlock()
		return cs.quantenWNoteAnsichtLocked(k, v)
	}
	vorher := kontostandVorab{addr: quantenWTopfAddr, stand: NewDecimal(77), gelesen: true}
	for _, k := range []string{kNote, kToken} {
		if v, err := ansicht(k, kontostandVorab{}); !errors.Is(err, errKontoNichtVorGelesen) || v != nil {
			t.Errorf("%s ohne Topf: %v (%v), erwartet errKontoNichtVorGelesen", k, v, err)
		}
		// Ein Anteil von zweien an 77 AEQ, in Mikro-AEQ.
		if v, err := ansicht(k, vorher); err != nil || v["wert_mikro"] != int64(38_500_000) {
			t.Errorf("%s mit vorgelesenem Topf: %v (%v), erwartet wert_mikro 38500000", k, v, err)
		}
	}
	for _, k := range []string{kS3, kTot} {
		if v, err := ansicht(k, kontostandVorab{}); err != nil || v == nil {
			t.Errorf("%s ohne Topf: %v (%v), erwartet eine Ansicht", k, v, err)
		}
	}
	if v, err := ansicht(strings.Repeat("d4", 32), kontostandVorab{}); err != nil || v != nil {
		t.Errorf("unbekannt: %v (%v), erwartet nil ohne Fehler", v, err)
	}
}

// Ohne Datenbank: Fehlt unter der Sperre der Stand des Topfs, gibt
// quantenWStandRechnen nil statt einer Antwort mit Topf 0, und
// quantenWStandMitVorab speichert nichts: Fuer eine Anfrage, deren Zeit in
// die Frische der letzten Antwort faellt, gilt diese weiter.
func TestQuantenWStand_OhneTopfNichtsZwischengespeichert_OhneDB(t *testing.T) {
	cs := newTestState()
	if imSpeicher(cs, quantenWTopfAddr) {
		t.Fatal("Voraussetzung: Der Topf steht nicht im Speicher")
	}
	t0 := time.Unix(1_900_000_000, 0)
	a0 := cs.quantenWStandMitVorab(t0, kontostandVorab{addr: quantenWTopfAddr, stand: NewDecimal(77), gelesen: true})
	if a0 == nil || a0.TopfMikro != 77_000_000 {
		t.Fatalf("mit vorgelesenem Topf: %+v, erwartet TopfMikro 77000000", a0)
	}
	if a := cs.quantenWStandRechnen(t0, kontostandVorab{}); a != nil {
		t.Fatalf("ohne Topf: %+v, erwartet nil", a)
	}
	if a := cs.quantenWStandMitVorab(t0.Add(quantenWStandFrische), kontostandVorab{}); a != nil {
		t.Fatalf("ohne Topf nach der Frische: %+v, erwartet nil", a)
	}
	if a := quantenWStandFrisch(cs, t0.Add(time.Second)); a != a0 {
		t.Fatalf("Zwischenspeicher: %+v, erwartet die letzte Antwort %+v", a, a0)
	}
}

// Unter -race: Die Ansicht /api/wirtschaft/konto liest cs.satzPlan (im
// Gleichgewicht) und den Stand der Gruenderin (Gruendungsphase) nur unter
// cs.mu. Schreiber unter cs.mu.Lock() aendern beide daneben. Ohne Datenbank,
// laeuft also im ersten Schritt des Race-Jobs der CI.
func TestWirtschaftKonto_RechnetUnterSperre_OhneDB(t *testing.T) {
	ansichtNebenSchreiber := func(t *testing.T, cs *ChainState, adresse string, schreibe func(i int64)) {
		t.Helper()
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
			if code, _ := wirtschaftKontoFragen(cs, context.Background(), adresse); code != http.StatusOK {
				t.Fatalf("Antwort %d", code)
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
