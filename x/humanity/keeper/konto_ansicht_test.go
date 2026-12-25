package keeper

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lib/pq"
)

// Ansichten (oeffentliche Abfragen: /api/wirtschaft/konto, /api/unternehmen,
// /api/balance und die Ansichten von Quanten-W) setzen kein Konto in
// cs.accounts ein. Ein kaltes Konto -- eine Zeile in chain_accounts, aber
// nicht im Speicher -- lesen sie vor ihrer Sperre mit kontostandVorLesen (das abgefragte Konto von /api/wirtschaft/konto
// ganz, mit kontoVorLesen), ohne cs.mu, und nehmen es unter cs.mu.RLock mit
// kontostandAnsichtLocked (ansichtsKontoLocked). Eingesetzt wird nur unter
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

	// Lesefehler: kommt mit leerem Ergebnis zurueck (nicht gelesen), setzt
	// nichts ein und merkt nichts vor. Mit dem leeren Ergebnis gibt es unter
	// der Sperre fuer das kalte Konto errKontoNichtVorGelesen, keinen Stand 0.
	fehlVorab, err := cs.kontostandVorLesen(abgebrochen(), kalt)
	if err == nil || fehlVorab != (kontostandVorab{}) {
		t.Fatalf("Lesefehler: %+v (%v), erwartet den Fehler und ein leeres Ergebnis", fehlVorab, err)
	}
	if _, err := unterSperre(kalt, fehlVorab); !errors.Is(err, errKontoNichtVorGelesen) {
		t.Fatalf("mit dem Ergebnis des Lesefehlers: %v, erwartet errKontoNichtVorGelesen", err)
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
	ansichtBeiVollemPool(t, cs, func() int {
		code, _ := wirtschaftKontoFragen(cs, context.Background(), firma)
		return code
	})
	if imSpeicher(cs, gruenderin) || cs.kontoUnlesbar(gruenderin) {
		t.Fatal("ein Lesefehler der Ansicht hat den Zustand geaendert")
	}
}

// ansichtBeiVollemPool: Der Test haelt die einzige Verbindung des Pools, und
// frage ruft eine Ansicht, die eine Zeile vorlesen muss. Waehrend sie wartet,
// bekommt ein Block cs.mu.Lock() binnen 1 s; nach kontoAnsichtFrist gibt sie
// mit 503 auf, statt unbegrenzt zu warten.
func ansichtBeiVollemPool(t *testing.T, cs *ChainState, frage func() int) {
	t.Helper()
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
	go func() { fertig <- frage() }()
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

// wirtschaftAnsichtNebenSchreiber fragt /api/wirtschaft/konto fuer adresse
// 200-mal ab, waehrend ein Schreiber unter cs.mu.Lock() schreibe aufruft.
// Unter -race faellt so jedes Lesen dessen auf, was schreibe aendert, das
// die Ansicht ohne cs.mu liest.
func wirtschaftAnsichtNebenSchreiber(t *testing.T, cs *ChainState, adresse string, schreibe func(i int64)) {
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

// kontoVorLesen und ansichtsKontoLocked wie kontostandVorLesen und
// kontostandAnsichtLocked, mit der ganzen Zeile: Steht das Konto im
// Speicher, liest kontoVorLesen nichts vor. Unter der Sperre gilt das Konto
// im Speicher, sonst die vorher gelesene Zeile derselben Adresse, ohne Zeile
// nil. Ein Lesefehler kommt zurueck; nichts wird eingesetzt oder vorgemerkt.
func TestKontoAnsicht_KaltesKontoNurGelesen_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	warm, kalt, ohne := distTestAddr(0x5131), distTestAddr(0x5132), distTestAddr(0x5133)
	seedNichtMensch(t, cs, warm, 70)
	seedConcurrentTestAccount(t, cs, kalt, 123.45, time.Now().Unix())
	kaltMachen(t, cs, kalt)
	standImSpeicher(t, cs, warm, 71) // im Speicher gilt 71, die Zeile sagt 70

	unterSperre := func(addr string, v kontoVorab) (*AccountState, error) {
		cs.mu.RLock()
		defer cs.mu.RUnlock()
		return cs.ansichtsKontoLocked(addr, v)
	}
	vorab := func(ctx context.Context, addr string) kontoVorab {
		v, err := cs.kontoVorLesen(ctx, addr)
		if err != nil {
			t.Fatalf("%s: %v", addr, err)
		}
		return v
	}
	if acc, err := unterSperre(warm, vorab(context.Background(), warm)); err != nil || acc == nil || acc.Balance != NewDecimal(71) {
		t.Fatalf("im Speicher: %+v (%v), erwartet Stand 71", acc, err)
	}
	// Im Speicher liest kontoVorLesen nichts vor, auch nicht mit einem
	// Kontext, an dem jede Abfrage scheitern wuerde.
	if v, err := cs.kontoVorLesen(abgebrochen(), warm); err != nil || v.gelesen || v.acc != nil {
		t.Fatalf("im Speicher: %+v (%v), erwartet nichts vorgelesen", v, err)
	}
	v := vorab(context.Background(), kalt)
	if acc, err := unterSperre(kalt, v); err != nil || acc == nil || acc.Balance != NewDecimal(123.45) || !acc.IsHuman {
		t.Fatalf("kalt: %+v (%v), erwartet die Zeile (123,45, Mensch)", acc, err)
	}
	if acc, err := unterSperre(ohne, vorab(context.Background(), ohne)); err != nil || acc != nil {
		t.Fatalf("ohne Zeile: %+v (%v), erwartet nil ohne Fehler", acc, err)
	}
	if imSpeicher(cs, kalt) || imSpeicher(cs, ohne) {
		t.Fatal("die Ansicht hat ein Konto in cs.accounts eingesetzt")
	}

	// Lesefehler: kommt mit leerem Ergebnis zurueck (nicht gelesen), setzt
	// nichts ein und merkt nichts vor. Mit dem leeren Ergebnis gibt es unter
	// der Sperre fuer das kalte Konto errKontoNichtVorGelesen, nicht nil wie
	// fuer eine Adresse ohne Zeile.
	fehlVorab, err := cs.kontoVorLesen(abgebrochen(), kalt)
	if err == nil || fehlVorab != (kontoVorab{}) {
		t.Fatalf("Lesefehler: %+v (%v), erwartet den Fehler und ein leeres Ergebnis", fehlVorab, err)
	}
	if acc, err := unterSperre(kalt, fehlVorab); !errors.Is(err, errKontoNichtVorGelesen) || acc != nil {
		t.Fatalf("mit dem Ergebnis des Lesefehlers: %+v (%v), erwartet errKontoNichtVorGelesen", acc, err)
	}
	if imSpeicher(cs, kalt) || cs.kontoUnlesbar(kalt) {
		t.Fatal("ein Lesefehler der Ansicht hat den Zustand geaendert")
	}

	// Ein Block laedt und aendert das Konto zwischen Vorlesen und Sperre:
	// Es gilt das Konto im Speicher; die vorher gelesene Zeile ist eine
	// eigene Kopie und bleibt, wie sie war.
	func() {
		cs.mu.Lock()
		defer cs.mu.Unlock()
		cs.ensureAccountLoadedCtx(context.Background(), kalt)
	}()
	standImSpeicher(t, cs, kalt, 200)
	if acc, err := unterSperre(kalt, v); err != nil || acc == nil || acc.Balance != NewDecimal(200) || v.acc.Balance != NewDecimal(123.45) {
		t.Fatalf("%+v (%v), vorher gelesen %+v: erwartet 200 aus dem Speicher", acc, err, v.acc)
	}

	// Stand das Konto beim Vorlesen im Speicher und unter der Sperre nicht
	// mehr, oder gilt die gelesene Zeile einer anderen Adresse, gibt es kein
	// Konto.
	v = vorab(context.Background(), warm)
	kaltMachen(t, cs, warm)
	for _, v := range []kontoVorab{v, vorab(context.Background(), ohne)} {
		if acc, err := unterSperre(warm, v); !errors.Is(err, errKontoNichtVorGelesen) || acc != nil {
			t.Fatalf("vorher gelesen %+v: %+v (%v), erwartet errKontoNichtVorGelesen", v, acc, err)
		}
	}
}

// Die Ansicht /api/wirtschaft/konto zeigt ein kaltes abgefragtes Konto wie
// eines im Speicher: Art, Guthaben, LP-Wert und Abgabe stimmen ueberein, und
// das Konto steht danach nicht in cs.accounts. Ist die Zeile nicht zu lesen,
// antwortet sie mit 503 statt mit Stand 0 und Art "frei". Steht das Konto im
// Speicher, liest sie nichts vor.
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
			t.Fatalf("%s im Speicher: Antwort %d %v", f.addr, code, warm)
		}
		// Im Speicher liest die Ansicht nichts vor: Auch mit einem Kontext,
		// an dem jede Abfrage scheitern wuerde, antwortet sie wie eben.
		if code, mitAbbruch := frage(abgebrochen(), f.addr); code != http.StatusOK || mitAbbruch["guthaben"] != f.guthaben {
			t.Fatalf("%s im Speicher mit abgebrochenem Kontext: Antwort %d %v", f.addr, code, mitAbbruch)
		}
		kaltMachen(t, cs, f.addr)
		code, kalt := frage(context.Background(), f.addr)
		if code != http.StatusOK {
			t.Fatalf("%s kalt: Antwort %d", f.addr, code)
		}
		for _, k := range felder {
			if kalt[k] != warm[k] {
				t.Errorf("%s: %s kalt %v, im Speicher %v", f.addr, k, kalt[k], warm[k])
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

// Missbrauch mit vollem Pool fuer ein kaltes abgefragtes Konto: wie bei der
// Gruenderin (ansichtBeiVollemPool).
func TestWirtschaftKonto_KaltesKontoVollerPoolSperrtKeinenBlock_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	kalt := distTestAddr(0x5125)
	seedNichtMensch(t, cs, kalt, 5)
	kaltMachen(t, cs, kalt)
	ansichtBeiVollemPool(t, cs, func() int {
		code, _ := wirtschaftKontoFragen(cs, context.Background(), kalt)
		return code
	})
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

// Das Register /api/unternehmen zeigt das Guthaben eines kalten Unternehmens
// aus seiner Zeile, ohne Zeile 0, und setzt kein Konto ein. Ist die Zeile
// nicht zu lesen, steht dort null, nicht 0; die uebrigen bleiben richtig, und
// die Liste kommt trotzdem.
func TestUnternehmenListe_KalteKontenNurGelesen_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	wirtschaftAn(t)
	schnellpfadLeeren(t, cs) // beim Start Geladenes verwerfen
	t.Cleanup(func() { schnellpfadLeeren(t, cs) })
	gruenderin := distTestAddr(0x5140)
	warm, kaltA, kaltB := distTestAddr(0xab41), distTestAddr(0xab42), distTestAddr(0xab43) // mit Buchstaben, s. u.
	seedConcurrentTestAccount(t, cs, gruenderin, 3000, time.Now().Unix())
	for i, firma := range []string{warm, kaltA, kaltB} {
		eroeffne(t, cs, context.Background(), firma, gruenderin)
		seedNichtMensch(t, cs, firma, 100*float64(i+1))
	}
	kaltMachen(t, cs, kaltA)
	kaltMachen(t, cs, kaltB)
	standImSpeicher(t, cs, warm, 101) // im Speicher gilt 101, die Zeile sagt 100

	a := &APIServer{state: cs}
	lies := func(ctx context.Context) (map[string]interface{}, string) {
		rec := httptest.NewRecorder()
		a.handleUnternehmenListe(rec, httptest.NewRequest(http.MethodGet, "/api/unternehmen", nil).WithContext(ctx))
		var antwort struct {
			Anzahl      int
			Unternehmen []map[string]interface{}
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &antwort); rec.Code != http.StatusOK || err != nil || antwort.Anzahl != 3 {
			return nil, fmt.Sprintf("Antwort %d (%v): %s", rec.Code, err, rec.Body.String())
		}
		out := map[string]interface{}{}
		for _, u := range antwort.Unternehmen {
			out[u["adresse"].(string)] = u["guthaben"]
		}
		return out, ""
	}
	guthaben := func(ctx context.Context) map[string]interface{} {
		t.Helper()
		out, fehler := lies(ctx)
		if fehler != "" {
			t.Fatal(fehler)
		}
		if imSpeicher(cs, kaltA) || imSpeicher(cs, kaltB) || cs.kontoUnlesbar(kaltA) || cs.kontoUnlesbar(kaltB) {
			t.Fatal("die Liste hat den Zustand geaendert")
		}
		return out
	}
	soll := map[string]interface{}{warm: 101.0, kaltA: 200.0, kaltB: 300.0}
	if g := guthaben(context.Background()); !reflect.DeepEqual(g, soll) {
		t.Fatalf("Guthaben %v, erwartet %v", g, soll)
	}
	// Eine Adresse mit Grossbuchstaben in der Zeile ist dasselbe Konto.
	if _, err := cs.db.Exec(`UPDATE chain_accounts SET address = '0x' || upper(substr(address, 3)) WHERE lower(address) = $1`, kaltB); err != nil {
		t.Fatal(err)
	}
	if g := guthaben(context.Background()); !reflect.DeepEqual(g, soll) {
		t.Fatalf("Zeile mit Grossbuchstaben: Guthaben %v, erwartet %v", g, soll)
	}
	soll[kaltA], soll[kaltB] = nil, nil
	if g := guthaben(abgebrochen()); !reflect.DeepEqual(g, soll) {
		t.Fatalf("mit Lesefehler: Guthaben %v, erwartet %v", g, soll)
	}
	// Das Lesen bricht nach der ersten Zeile ab (hier: Division durch 0 in der
	// zweiten): Keine der beiden steht dann mit 0 da.
	func() {
		sicht := []string{`ALTER TABLE chain_accounts RENAME TO chain_accounts_echt`,
			`CREATE VIEW chain_accounts AS SELECT address, balance / (CASE WHEN lower(address) = '` + kaltB + `' THEN 0 ELSE 1 END) AS balance FROM chain_accounts_echt`}
		zurueck := []string{`DROP VIEW IF EXISTS chain_accounts`, `ALTER TABLE chain_accounts_echt RENAME TO chain_accounts`}
		for _, q := range sicht {
			if _, err := cs.db.Exec(q); err != nil {
				t.Fatal(err)
			}
		}
		defer func() {
			for _, q := range zurueck {
				if _, err := cs.db.Exec(q); err != nil {
					t.Error(err)
				}
			}
		}()
		rows, err := cs.db.Query(`SELECT lower(address), balance FROM chain_accounts WHERE lower(address) = ANY($1)`, pq.Array([]string{kaltA, kaltB}))
		if err != nil {
			t.Fatalf("die Abfrage scheitert schon vor der ersten Zeile: %v", err)
		}
		n := 0
		for rows.Next() {
			n++
		}
		if err := rows.Err(); n != 1 || err == nil {
			t.Fatalf("Vorbedingung: %d Zeilen (%v), erwartet eine und dann ein Fehler", n, err)
		}
		rows.Close()
		if g := guthaben(context.Background()); !reflect.DeepEqual(g, soll) {
			t.Fatalf("Lesen bricht mittendrin ab: Guthaben %v, erwartet %v", g, soll)
		}
	}()
	t.Run("voller Pool", func(t *testing.T) {
		ansichtBeiVollemPool(t, cs, func() int {
			if g, _ := lies(context.Background()); reflect.DeepEqual(g, soll) {
				return http.StatusServiceUnavailable // die Liste kam, alles Kalte ist null
			}
			return http.StatusOK
		})
	})
	if _, err := cs.db.Exec(`DELETE FROM chain_accounts WHERE lower(address) = $1`, kaltA); err != nil {
		t.Fatal(err)
	}
	soll[kaltA], soll[kaltB] = 0.0, 300.0
	if g := guthaben(context.Background()); !reflect.DeepEqual(g, soll) {
		t.Fatalf("ohne Zeile: Guthaben %v, erwartet %v", g, soll)
	}

	// Die Grenze zaehlt nur kalte Konten; was darueber liegt, ist nicht
	// gelesen, nicht 0.
	v, err := cs.kontostaendeVorLesen(context.Background(), []string{warm, kaltB, kaltA}, 1)
	if err != nil || !reflect.DeepEqual(v, map[string]kontostandVorab{kaltB: {addr: kaltB, stand: NewDecimal(300), gelesen: true}}) {
		t.Fatalf("mit Grenze 1: %+v (%v), erwartet nur %s", v, err, kaltB)
	}
	// Alle im Speicher: keine Abfrage.
	if v, err := cs.kontostaendeVorLesen(abgebrochen(), []string{warm, gruenderin}, 5); err != nil || len(v) != 0 {
		t.Fatalf("alle im Speicher: %+v (%v)", v, err)
	}
}

// Mehr kalte Unternehmen als unternehmenKaltHoechstens: Die Liste nennt alle,
// liest aber nur so viele Guthaben; die uebrigen sind null, nicht 0.
func TestUnternehmenListe_HoechstensSoVieleKalte_OhneDB(t *testing.T) {
	cs := newTestState()
	const mehr = 3
	w := cs.wirt()
	w.mu.Lock()
	if w.unternehmen == nil {
		w.unternehmen = map[string]*unternehmenEintrag{}
	}
	for i := 0; i < unternehmenKaltHoechstens+mehr; i++ {
		adr := fmt.Sprintf("0x%040x", i+1)
		w.unternehmen[adr] = &unternehmenEintrag{Adresse: adr, Name: "Cafe", Kategorie: "gastronomie", EroeffnetAm: 1}
	}
	w.mu.Unlock()
	rec := httptest.NewRecorder()
	(&APIServer{state: cs}).handleUnternehmenListe(rec, httptest.NewRequest(http.MethodGet, "/api/unternehmen", nil))
	var antwort struct {
		Anzahl      int
		Unternehmen []struct{ Guthaben *float64 }
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &antwort); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("Antwort %d (%v)", rec.Code, err)
	}
	ohne := 0
	for _, u := range antwort.Unternehmen {
		if u.Guthaben == nil {
			ohne++
		}
	}
	if antwort.Anzahl != unternehmenKaltHoechstens+mehr || ohne != mehr {
		t.Fatalf("%d Unternehmen, %d ohne Guthaben, erwartet %d und %d", antwort.Anzahl, ohne, unternehmenKaltHoechstens+mehr, mehr)
	}
}

// Die Liste liest bei kalten Konten aus der Datenbank: Sie hat dieselbe
// Grenze je Absender wie die anderen Ansichten (lesenBegrenzt).
func TestUnternehmenListe_GrenzeJeAbsender(t *testing.T) {
	const absender = "192.0.2.59"
	schluessel := "lesen:/api/unternehmen:" + absender
	ipBurst.Delete(schluessel)
	t.Cleanup(func() { ipBurst.Delete(schluessel) })
	for i := 0; i < lesenJeAbsender; i++ {
		if !burstErlaubt(schluessel, lesenJeAbsender, burstFenster) {
			t.Fatalf("Anfrage %d abgelehnt", i)
		}
	}
	mux := (&APIServer{state: newTestState(), blockchain: &BlockDAG{}}).buildMux()
	req := httptest.NewRequest(http.MethodGet, "/api/unternehmen", nil)
	req.RemoteAddr = absender + ":1234"
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("Antwort %d, erwartet 429", rec.Code)
	}
}

// /api/balance nennt fuer ein kaltes Konto dieselben Werte wie fuer eines im
// Speicher und setzt es nicht ein. Ohne Zeile: Guthaben 0, kein Mensch. War
// die Zeile nicht zu lesen, kommt 503 statt dieser Nullen, und nach einer
// einzigen Frist: Das Konto wird einmal gelesen, nicht je Feld.
func TestBalance_KaltesKontoEinmalGelesen_RealDB(t *testing.T) {
	f := neuerErneuerungsFall(t, 10)
	a := &APIServer{state: f.cs}
	frage := func(ctx context.Context, wallet string) (int, map[string]interface{}, string) {
		rec := httptest.NewRecorder()
		a.handleBalance(rec, httptest.NewRequest(http.MethodGet, "/api/balance?wallet="+url.QueryEscape(wallet), nil).WithContext(ctx))
		var m map[string]interface{}
		if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
			t.Fatalf("%d %s: %v", rec.Code, rec.Body.String(), err)
		}
		return rec.Code, m, rec.Body.String()
	}
	f.cs.mu.Lock()
	acc, _ := f.cs.accounts.Get(f.wallet)
	acc.TUsdBalance, acc.LPShares, acc.LastActivityAt = NewDecimal(7), NewDecimal(25), f.jetzt-80*86400
	err := f.cs.saveAccountToDB(acc)
	vorher := f.cs.pool
	f.cs.pool = &PoolState{ReserveAEQ: NewDecimal(400), ReserveTUSD: NewDecimal(80), TotalLPShares: NewDecimal(100)}
	f.cs.mu.Unlock()
	t.Cleanup(func() { f.cs.mu.Lock(); f.cs.pool = vorher; f.cs.mu.Unlock() })
	if err != nil {
		t.Fatal(err)
	}
	code, warm, _ := frage(context.Background(), f.wallet)
	if code != http.StatusOK || warm["balance"] != 200.0 || warm["tusd_balance"] != 7.0 || warm["is_human"] != true ||
		warm["lp_shares"] != 25.0 || warm["lp_value_aeq"] != 100.0 || warm["lp_value_tusd"] != 20.0 || warm["total_value_aeq"] != 300.0 ||
		warm["staffel"] == nil || warm["lebensnachweis"] == nil || warm["demurrage_active"] != false || warm["show_14_day_notice"] != true {
		t.Fatalf("im Speicher: %d %v", code, warm)
	}
	kaltMachen(t, f.cs, f.wallet)
	if code, m, _ := frage(context.Background(), f.wallet[2:]); code != http.StatusBadRequest {
		t.Fatalf("keine Adresse: %d %v, erwartet 400", code, m)
	}
	code, kalt, _ := frage(context.Background(), " 0x"+strings.ToUpper(f.wallet[2:])+" ")
	// Die Tage laufen mit der Uhr weiter, und der 14-Tage-Hinweis erscheint
	// nur einmal (oben); der Rest ist gleich.
	tageWarm, tageKalt := warm["demurrage_days_until_start"].(float64), kalt["demurrage_days_until_start"].(float64)
	for _, feld := range []string{"demurrage_days_until_start", "show_14_day_notice"} {
		delete(warm, feld)
		delete(kalt, feld)
	}
	if code != http.StatusOK || !reflect.DeepEqual(kalt, warm) || tageKalt > tageWarm || tageWarm-tageKalt > 0.01 {
		t.Fatalf("kalt %d %v (%v Tage)\nim Speicher %v (%v Tage)", code, kalt, tageKalt, warm, tageWarm)
	}
	ohne := distTestAddr(1901)
	if code, m, _ := frage(context.Background(), ohne); code != http.StatusOK || m["balance"] != 0.0 || m["is_human"] != false ||
		m["staffel"] != nil || m["lebensnachweis"] != nil || m["demurrage_days_until_start"] != 90.0 {
		t.Fatalf("ohne Zeile: %d %v", code, m)
	}

	lesbar := kontenUnlesbar(t, f.cs)
	code, _, text := frage(context.Background(), f.wallet)
	lesbar()
	if !wiederholen503(code, text) {
		t.Fatalf("Zeile nicht lesbar: %d %s, erwartet 503 ohne Einzelheiten", code, text)
	}
	if code, _, text := frage(abgebrochen(), f.wallet); !wiederholen503(code, text) {
		t.Fatalf("Anfrage abgebrochen: %d %s, erwartet 503", code, text)
	}
	t.Run("voller Pool", func(t *testing.T) {
		ansichtBeiVollemPool(t, f.cs, func() int {
			code, _, _ := frage(context.Background(), f.wallet)
			return code
		})
	})
	if imSpeicher(f.cs, f.wallet) || imSpeicher(f.cs, ohne) || f.cs.kontoUnlesbar(f.wallet) {
		t.Fatal("die Ansicht hat den Zustand geaendert")
	}
}

// Kommt das Konto in den Speicher, waehrend die Ansicht seine Zeile liest,
// gilt fuer alle Felder der Speicher, auch fuer das Liegegeld.
func TestBalance_KontoKommtDazwischen_RealDB(t *testing.T) {
	f := neuerErneuerungsFall(t, 10)
	kaltMachen(t, f.cs, f.wallet)
	// Die Ansicht wartet auf die einzige Verbindung des Pools.
	vorher := f.cs.db.Stats()
	f.cs.db.SetMaxOpenConns(1)
	t.Cleanup(func() { f.cs.db.SetMaxOpenConns(vorher.MaxOpenConnections) })
	conn, err := f.cs.db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	freigeben := sync.OnceFunc(func() { conn.Close() })
	t.Cleanup(freigeben)
	wartend := f.cs.db.Stats().WaitCount
	type ergebnis struct {
		an  balanceAnsicht
		err error
	}
	fertig := make(chan ergebnis, 1)
	go func() {
		an, err := f.cs.balanceAnsicht(context.Background(), f.wallet)
		fertig <- ergebnis{an, err}
	}()
	for bis := time.Now().Add(3 * time.Second); f.cs.db.Stats().WaitCount == wartend; time.Sleep(time.Millisecond) {
		if time.Now().After(bis) {
			t.Fatal("die Ansicht liest die Zeile nicht")
		}
	}
	func() {
		f.cs.mu.Lock()
		defer f.cs.mu.Unlock()
		f.cs.accounts.Set(f.wallet, &AccountState{Address: f.wallet, IsHuman: true, Balance: NewDecimal(777), LastActivityAt: nowUnix() - 85*86400})
	}()
	freigeben()
	e := <-fertig
	if tage := e.an.liegegeld.DaysUntilStart; e.err != nil || e.an.guthaben != 777 || !e.an.mensch || tage < 4.9 || tage > 5 || !e.an.liegegeld.ShowSevenDayNotice {
		t.Fatalf("%+v (%v), erwartet 777 und 5 Tage aus dem Speicher", e.an, e.err)
	}
}

// demurrageStatusVon sagt fuer ein kaltes Konto dasselbe wie GetDemurrageStatus
// fuer dasselbe Konto im Speicher, auch ohne letzte Aktivitaet und ohne Konto.
func TestDemurrageStatusVon_WieImSpeicher(t *testing.T) {
	cs, jetzt := newTestState(), nowUnix()
	tag := int64(86400)
	for name, acc := range map[string]*AccountState{
		"ohne Konto":              nil,
		"ohne letzte Aktivitaet":  {},
		"gerade aktiv":            {LastActivityAt: jetzt},
		"14-Tage-Hinweis":         {LastActivityAt: jetzt - 80*tag},
		"14-Tage-Hinweis gezeigt": {LastActivityAt: jetzt - 80*tag, Demurrage14DayWarningShown: true},
		"7-Tage-Hinweis":          {LastActivityAt: jetzt - 85*tag},
		"laeuft":                  {LastActivityAt: jetzt - 91*tag},
	} {
		kalt := demurrageStatusVon(acc, jetzt)
		addr := distTestAddr(1980)
		cs.accounts.Delete(addr)
		if acc != nil {
			acc.Address, acc.Balance = addr, NewDecimal(1)
			cs.accounts.Set(addr, acc)
		}
		warm := cs.GetDemurrageStatus(addr)
		if d := kalt.DaysUntilStart - warm.DaysUntilStart; d < 0 || d > 0.001 {
			t.Errorf("%s: %v und %v Tage", name, kalt.DaysUntilStart, warm.DaysUntilStart)
		}
		kalt.DaysUntilStart, warm.DaysUntilStart = 0, 0
		if kalt != warm {
			t.Errorf("%s: kalt %+v, im Speicher %+v", name, kalt, warm)
		}
	}
	if tage := demurrageStatusVon(&AccountState{}, jetzt).DaysUntilStart; tage != 90 {
		t.Errorf("ohne letzte Aktivitaet: %v Tage, erwartet 90", tage)
	}
}

// Der Swap-Tab zeigt nach einem Wechsel der Wallet nichts von der vorigen,
// auch wenn das Lesen scheitert oder ihre Antwort erst danach kommt.
func TestExplorer_WalletwechselVergisstGuthaben(t *testing.T) {
	src, err := os.ReadFile("assets/explorer.js")
	if err != nil {
		t.Fatal(err)
	}
	js := string(src)
	for _, f := range []struct{ fn, holen string }{
		{"async function refreshSwapBalances() {", "const bd = await kontostandHolen(wallet);"},
		{"async function loadLPPosition() {", "const d = await (await fetch('/api/lp-position?wallet=' + wallet)).json();"},
	} {
		soll := f.fn + "\n  const wallet = swapWaddr;\n  if (!wallet) return;\n  forgetPreviousWallet(wallet);\n  try {\n    " +
			f.holen + "\n    if (wallet !== swapWaddr) return;"
		if !strings.Contains(js, soll) {
			t.Errorf("%s vergisst die vorige Wallet nicht vor dem Lesen oder nimmt eine spaete Antwort", f.fn)
		}
	}
}

// Die Website fragt /api/balance nur ueber kontostandHolen (assets/explorer.js):
// Dort ist eine Antwort ausser 2xx ein Fehler, kein Guthaben 0.
func TestExplorer_BalanceNurMitStatus(t *testing.T) {
	src, err := os.ReadFile("assets/explorer.js")
	if err != nil {
		t.Fatal(err)
	}
	js := string(src)
	const holen = "fetch('/api/balance?wallet=' + wallet);\n  if (!r.ok) throw new Error('HTTP ' + r.status);"
	if n := strings.Count(js, "/api/balance?"); n != 1 || !strings.Contains(js, holen) {
		t.Fatalf("%d Abfragen von /api/balance, erwartet eine in kontostandHolen, mit Pruefung des Status", n)
	}
}

// StaffelStandVon (/api/staffel/einspruch) zeigt fuer ein kaltes Konto
// denselben Staffelstand wie fuer eines im Speicher und setzt es nicht ein;
// ohne Zeile nil.
func TestStaffelStandVon_KaltesKontoNurGelesen_RealDB(t *testing.T) {
	f := neuerErneuerungsFall(t, 10)
	warm := f.cs.StaffelStandVon(f.wallet)
	if warm == nil || warm["rest_aeq"] != 800.0 {
		t.Fatalf("im Speicher: %v, erwartet 800 AEQ Rest", warm)
	}
	kaltMachen(t, f.cs, f.wallet)
	if kalt := f.cs.StaffelStandVon(" " + strings.ToUpper(f.wallet) + " "); !reflect.DeepEqual(kalt, warm) {
		t.Fatalf("kalt %v, im Speicher %v", kalt, warm)
	}
	if st := f.cs.StaffelStandVon(distTestAddr(1901)); st != nil {
		t.Fatalf("ohne Zeile: %v", st)
	}
	if imSpeicher(f.cs, f.wallet) || imSpeicher(f.cs, distTestAddr(1901)) {
		t.Fatal("die Ansicht hat ein Konto in cs.accounts eingesetzt")
	}
}
