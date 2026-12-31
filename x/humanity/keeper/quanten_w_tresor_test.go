package keeper

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Der Tresor haelt im Speicher nur Koepfe (quanten_w_tresor.go).

// tresorGanz: der ganze Eintrag zu K, nil = keiner.
func tresorGanz(t *testing.T, d *quantenWDienst, K string) *quantenWTresorEintrag {
	t.Helper()
	e, _, err := d.laden(K)
	if err != nil {
		t.Fatalf("Tresor-Eintrag %s: %v", K[:min(12, len(K))], err)
	}
	return e
}

// tresorAendern: der Eintrag zu K, mit f veraendert, neu versiegelt und
// abgelegt, als haette ihn der Dienst selbst so geschrieben. Ohne Eintrag
// geschieht nichts.
func tresorAendern(d *quantenWDienst, K string, f func(e *quantenWTresorEintrag)) {
	e, _, err := d.laden(K)
	if err != nil {
		panic(err)
	}
	if e == nil {
		return
	}
	f(e)
	roh, err := d.versiegeln(e)
	if err != nil {
		panic(err)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.ablage.setzen(K, roh); err != nil {
		panic(err)
	}
	d.eintraege[K] = quantenWKopfVon(e, roh)
}

// tresorZeilen: eine Kopie aller abgelegten Zeilen.
func tresorZeilen(a quantenWAblage) map[string][]byte {
	out := map[string][]byte{}
	if err := a.jede(func(k string, b []byte) error { out[k] = b; return nil }); err != nil {
		panic(err)
	}
	return out
}

// tresorStoerung: eine Ablage, deren Lesen lese ersetzt (nil = echt).
type tresorStoerung struct {
	quantenWAblage
	mu     sync.Mutex
	lese   func(k string) ([]byte, error)
	gezahl int
}

func (s *tresorStoerung) lesen(k string) ([]byte, error) {
	s.mu.Lock()
	f := s.lese
	s.gezahl++
	s.mu.Unlock()
	if f != nil {
		return f(k)
	}
	return s.quantenWAblage.lesen(k)
}

func (s *tresorStoerung) stoeren(f func(k string) ([]byte, error)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lese = f
}

const tresorGeheimerFehler = "verbindung zu 10.9.8.7 als aequitas gescheitert"

func tresorKaputt(string) ([]byte, error) { return nil, errors.New(tresorGeheimerFehler) }

// tresorHTTP: Anfragen an alle Endpunkte des Dienstes d, die mit ganzen
// Eintraegen arbeiten.
func tresorHTTP(t *testing.T, cs *ChainState, d *quantenWDienst, K string, koerper map[string]any) map[string]func(ctx context.Context) *httptest.ResponseRecorder {
	t.Helper()
	alt, altAb := cs.quantenWDienstZeiger.Swap(d), quantenWAbOverride.Load()
	quantenWAbOverride.Store(1) // die Endpunkte pruefen gegen die Uhr
	t.Cleanup(func() { cs.quantenWDienstZeiger.Store(alt); quantenWAbOverride.Store(altAb) })
	api := &APIServer{state: cs}
	var absender atomic.Int64
	ruf := func(h http.HandlerFunc, methode, frage string, body any) func(ctx context.Context) *httptest.ResponseRecorder {
		return func(ctx context.Context) *httptest.ResponseRecorder {
			var b []byte
			if body != nil {
				b, _ = json.Marshal(body)
			}
			r := httptest.NewRequest(methode, "/x?k="+K+frage, bytes.NewReader(b)).WithContext(ctx)
			n := absender.Add(1)
			r.RemoteAddr = fmt.Sprintf("198.18.%d.%d:1", n/250, n%250)
			rec := httptest.NewRecorder()
			h(rec, r)
			return rec
		}
	}
	out := map[string]func(ctx context.Context) *httptest.ResponseRecorder{
		"anteile":        ruf(api.handleQuantenWAnteile, http.MethodGet, "&index=0&ab=0", nil),
		"oeffnung":       ruf(api.handleQuantenSOeffnung, http.MethodGet, "&b=0", nil),
		"paket":          ruf(api.handleQuantenSAnteilOeffnung, http.MethodGet, "&x=2&b=0", nil),
		"blaetter":       ruf(api.handleQuantenSBlaetter, http.MethodGet, "", nil),
		"fuer-inhaberin": ruf(api.handleQuantenSFuerInhaberin, http.MethodGet, "", nil),
	}
	if b, da := koerper["bestaetigen"]; da {
		out["bestaetigen"] = ruf(api.handleQuantenWBestaetigen, http.MethodPost, "", b)
	}
	if b, da := koerper["abschnitt"]; da {
		out["abschnitt"] = ruf(api.handleQuantenSAbschnitt, http.MethodPost, "", b)
	}
	return out
}

// Im Speicher bleibt nur der Kopf; nach dem Neustart ist er derselbe. Der ganze
// Eintrag kommt aus der Ablage.
func TestQuantenWTresor_NurKoepfe(t *testing.T) {
	a := neueQsaWelt(t, 140)
	a.ausgebenAbschnitte(t)
	d := a.d[0]
	k := d.eintrag(a.K)
	e := tresorGanz(t, d, a.K)
	von, bis, _ := quantenSAbschnitt(a.n, len(a.w.val), 1)
	if k == nil || k.K != a.K || k.N != a.n || k.T != 3 || k.X != 1 || !k.Abschnitt || k.Von != von || k.Bis != bis || k.Wartend ||
		k.Art != "s" || k.Praeger != a.w.praeger || k.Zeit != a.zeit || len(k.Validatoren) != len(a.w.val) || k.Geheim != e.Geheim {
		t.Fatalf("Kopf: %+v", k)
	}
	if e.K != a.K || len(e.Anteile) != a.n || len(e.Blaetter) != a.n || e.Abschnitt == nil {
		t.Fatal("ganzer Eintrag unvollstaendig")
	}
	d2, err := neuerQuantenWDienst(a.w.cs, a.w.valKeys[0], d.ablage, nil, a.einreichen)
	if err != nil {
		t.Fatal(err)
	}
	k2 := d2.eintrag(a.K)
	if fmt.Sprintf("%+v", *k) != fmt.Sprintf("%+v", *k2) {
		t.Fatalf("Kopf nach dem Neustart:\n%+v\n%+v", *k, *k2)
	}
	if len(tresorGanz(t, d2, a.K).Anteile) != a.n {
		t.Fatal("nach dem Neustart unvollstaendig")
	}
	// Eine Ablage, die sich nicht ganz lesen laesst: kein Start.
	if _, err := neuerQuantenWDienst(a.w.cs, a.w.valKeys[0], tresorHalbLesbar{d.ablage}, nil, a.einreichen); err == nil {
		t.Fatal("Start mit nicht lesbarer Ablage")
	}
}

type tresorHalbLesbar struct{ quantenWAblage }

func (h tresorHalbLesbar) jede(f func(string, []byte) error) error {
	if err := h.quantenWAblage.jede(f); err != nil {
		return err
	}
	return errors.New("abgebrochen")
}

// Missbrauch: Wer die Ablage schreiben kann, spielt keine andere Zeile unter --
// auch keine, die der Dienst selbst frueher versiegelt hat (der wartende
// Abschnitt von vor der Bestaetigung), und keine fremde. Heraus geht nichts.
func TestQuantenWTresor_AlteZeileZurueckgespielt(t *testing.T) {
	a := neueQsaWelt(t, 140)
	a.praeparieren(t)
	d := a.d[0]
	alt := tresorZeilen(d.ablage)[a.K]
	a.ausgebenAbschnitte(t)
	echt := tresorZeilen(d.ablage)[a.K]
	if bytes.Equal(alt, echt) {
		t.Fatal("Vorbedingung: die Zeile hat sich nicht geaendert")
	}
	if e, err := d.oeffnen(a.K, alt); err != nil || !e.Wartend {
		t.Fatalf("Vorbedingung: die alte Zeile laesst sich oeffnen und wartet: %v", err)
	}
	fragen := tresorHTTP(t, a.w.cs, d, a.K, nil)
	for name, zeile := range map[string][]byte{"alte": alt, "fremde": tresorZeilen(a.d[1].ablage)[a.K], "keine": nil, "gekuerzte": echt[:len(echt)-1]} {
		if zeile == nil {
			if err := d.ablage.loeschen(a.K); err != nil {
				t.Fatal(err)
			}
		} else if err := d.ablage.setzen(a.K, zeile); err != nil {
			t.Fatal(err)
		}
		if e, _, err := d.laden(a.K); e != nil || !errors.Is(err, errQuantenWTresor) {
			t.Fatalf("%s Zeile: %v, %v", name, e != nil, err)
		}
		if rec := fragen["blaetter"](context.Background()); rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("%s Zeile: Blaetter %d %s", name, rec.Code, rec.Body)
		}
	}
	if err := d.ablage.setzen(a.K, echt); err != nil {
		t.Fatal(err)
	}
	if rec := fragen["blaetter"](context.Background()); rec.Code != http.StatusOK {
		t.Fatalf("echte Zeile: %d %s", rec.Code, rec.Body)
	}
}

// Ablage nicht lesbar: 503 an jedem Endpunkt, ohne Einzelheiten. Kein
// Validator bestaetigt oder praepariert dann, auch nicht aus Versehen neu.
func TestQuantenWTresor_AblageNichtLesbar(t *testing.T) {
	defer qsv2Vorbereiten(t)()
	w := neueQsrWelt(t)
	p := w.ausgeben(t)
	w.annehmen(t, p)
	w.einloesen(t, 1) // Bindung und Wahl stehen, der Token lebt noch
	d := w.q.d[0]
	st := &tresorStoerung{quantenWAblage: d.ablage}
	d.ablage = st
	fragen := tresorHTTP(t, w.q.w.cs, d, p.K, nil)
	for _, name := range []string{"oeffnung", "paket", "blaetter", "fuer-inhaberin"} {
		if rec := fragen[name](context.Background()); rec.Code != http.StatusOK {
			t.Fatalf("Vorbedingung %s: %d %s", name, rec.Code, rec.Body)
		}
	}
	st.stoeren(tresorKaputt)
	for _, name := range []string{"oeffnung", "paket", "blaetter", "fuer-inhaberin"} {
		rec := fragen[name](context.Background())
		if rec.Code != http.StatusServiceUnavailable || strings.Contains(rec.Body.String(), "10.9.8.7") {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
	// Ohne Eintrag wird die Ablage gar nicht erst gefragt.
	vorher := st.gezahl
	if e, k, err := d.laden(strings.Repeat("9", 64)); e != nil || k != nil || err != nil || st.gezahl != vorher {
		t.Errorf("unbekanntes K: %v %v %v", e, k, err)
	}
}

func TestQuantenWTresor_NichtLesbarBestaetigtNicht(t *testing.T) {
	a := neueQsaWelt(t, 140)
	d := a.d[0]
	st := &tresorStoerung{quantenWAblage: d.ablage}
	d.ablage = st
	a.praeparieren(t)
	zeilen, gemessen := tresorZeilen(st), a.mess[0].aufruf.Load()
	fragen := tresorHTTP(t, a.w.cs, d, a.K, map[string]any{"bestaetigen": a.bestaetigenAnfrage(1), "abschnitt": a.auftragAbschnitt(1)})
	st.stoeren(tresorKaputt)
	for _, name := range []string{"bestaetigen", "abschnitt"} {
		rec := fragen[name](context.Background())
		if rec.Code != http.StatusServiceUnavailable || strings.Contains(rec.Body.String(), "10.9.8.7") {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
	if !bytes.Equal(zeilen[a.K], tresorZeilen(st)[a.K]) || a.mess[0].aufruf.Load() != gemessen {
		t.Error("Eintrag veraendert oder neu gemessen")
	}
	st.stoeren(nil)
	for _, name := range []string{"abschnitt", "bestaetigen"} {
		if rec := fragen[name](context.Background()); rec.Code != http.StatusOK {
			t.Errorf("%s danach: %d %s", name, rec.Code, rec.Body)
		}
	}
	if a.mess[0].aufruf.Load() != gemessen {
		t.Error("derselbe Auftrag hat noch einmal gemessen")
	}
}

// Der Takt vergisst einen beendeten Token nicht, solange er dessen Nachweis nur
// gerade nicht lesen kann; quantenWToteBehalten nach dem Ende schon.
func TestQuantenWTresor_TaktWartetAufDieAblage(t *testing.T) {
	defer qsv2Vorbereiten(t)()
	w, p, _ := qsnBeenden(t)
	d := w.q.d[0]
	st := &tresorStoerung{quantenWAblage: d.ablage}
	d.ablage = st
	st.stoeren(tresorKaputt)
	w.q.takt()
	if _, err := d.nachweis(p.K); err == nil || d.eintrag(p.K) == nil {
		t.Fatal("Eintrag ohne Nachweis vergessen")
	}
	st.stoeren(nil)
	w.q.takt()
	if _, err := d.nachweis(p.K); err != nil || d.eintrag(p.K) != nil {
		t.Fatalf("Nachweis im naechsten Takt: %v", err)
	}
	w, p, _ = qsnBeenden(t)
	d = w.q.d[0]
	st = &tresorStoerung{quantenWAblage: d.ablage}
	d.ablage = st
	st.stoeren(tresorKaputt)
	spaet := w.q.w.cs.quantenWJetzt().Tote.hole(p.K).Ende + quantenWToteBehalten + 1
	d.jetzt = func() int64 { return spaet }
	d.blockZeit = d.jetzt
	d.takt(context.Background())
	if d.eintrag(p.K) != nil {
		t.Fatal("unlesbarer Eintrag bleibt fuer immer")
	}
}

// Missbrauch: alle Plaetze belegt -- weitere Anfragen warten kurz und bekommen
// 503; wer auflegt, wartet nicht weiter. Der Takt braucht keinen Platz.
func TestQuantenWTresor_Plaetze(t *testing.T) {
	defer qsv2Vorbereiten(t)()
	w := neueQsrWelt(t)
	p := w.ausgeben(t)
	d := w.q.d[0]
	fragen := tresorHTTP(t, w.q.w.cs, d, p.K, map[string]any{"bestaetigen": QuantenWBestaetigenAnfrage{K: p.K}, "abschnitt": QuantenSAbschnittAnfrage{K: p.K}})
	var frei []func()
	for i := 0; i < quantenWGanzeZugleich; i++ {
		f, err := d.platzNehmen(context.Background())
		if err != nil {
			t.Fatalf("Platz %d: %v", i, err)
		}
		frei = append(frei, f)
	}
	var wg sync.WaitGroup
	start := time.Now()
	for name, frage := range fragen {
		wg.Go(func() {
			if rec := frage(context.Background()); rec.Code != http.StatusServiceUnavailable {
				t.Errorf("%s ohne Platz: %d %s", name, rec.Code, rec.Body)
			}
		})
	}
	wg.Wait()
	if d := time.Since(start); d < quantenWPlatzWarten || d > quantenWPlatzWarten+20*time.Second {
		t.Errorf("gewartet: %v", d)
	}
	weg, auflegen := context.WithCancel(context.Background())
	auflegen()
	start = time.Now()
	if _, err := d.platzNehmen(weg); !errors.Is(err, errQuantenWTresor) || time.Since(start) > quantenWPlatzWarten/2 {
		t.Errorf("aufgelegt: %v nach %v", err, time.Since(start))
	}
	d.takt(context.Background())
	for _, f := range frei {
		f()
	}
	if len(d.plaetze) != 0 {
		t.Fatalf("%d Plaetze bleiben belegt", len(d.plaetze))
	}
	if rec := fragen["blaetter"](context.Background()); rec.Code != http.StatusOK || len(d.plaetze) != 0 {
		t.Fatalf("danach: %d %s, %d Plaetze belegt", rec.Code, rec.Body, len(d.plaetze))
	}
}

// Missbrauch: Eine Gegenstelle, die ihre Antwort nicht liest, haelt keinen
// Platz; auch ein Absturz in der Arbeit gibt ihn frei.
func TestQuantenWTresor_LangsamerLeser(t *testing.T) {
	defer qsv2Vorbereiten(t)()
	w := neueQsrWelt(t)
	p := w.ausgeben(t)
	d := w.q.d[0]
	tresorHTTP(t, w.q.w.cs, d, p.K, nil)
	api := &APIServer{state: w.q.w.cs}
	for name, h := range map[string]http.HandlerFunc{"blaetter": api.handleQuantenSBlaetter, "fuer-inhaberin": api.handleQuantenSFuerInhaberin} {
		r := httptest.NewRequest(http.MethodGet, "/x?k="+p.K, nil)
		r.RemoteAddr = "198.19.0.1:1"
		s := &tresorLangsam{ResponseRecorder: httptest.NewRecorder(), beimSchreiben: func() int { return len(d.plaetze) }}
		h(s, r)
		if s.Code != http.StatusOK || s.schreiben == 0 || s.belegt != 0 {
			t.Errorf("%s: %d, %d-mal geschrieben, dabei %d Plaetze belegt", name, s.Code, s.schreiben, s.belegt)
		}
	}
	func() {
		defer func() { _ = recover() }()
		d.mitPlatz(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/x", nil), "Probe", func() error { panic("x") })
	}()
	if len(d.plaetze) != 0 {
		t.Error("Platz nach einem Absturz belegt")
	}
}

type tresorLangsam struct {
	*httptest.ResponseRecorder
	beimSchreiben     func() int
	schreiben, belegt int
}

func (l *tresorLangsam) Write(b []byte) (int, error) {
	l.schreiben++
	l.belegt = max(l.belegt, l.beimSchreiben())
	return l.ResponseRecorder.Write(b)
}

// Laden, Ersetzen und Vergessen zugleich: laden liefert immer einen ganzen,
// zum Kopf passenden Eintrag, "gerade nicht" oder keinen; nie eine falsche
// Zeile. Unter -race zu pruefen.
func TestQuantenWTresor_LadenUndErsetzenZugleich(t *testing.T) {
	a := neueQsaWelt(t, 140)
	a.praeparieren(t)
	d := a.d[0]
	kopf := d.eintrag(a.K)
	e := tresorGanz(t, d, a.K)
	var wg sync.WaitGroup
	fertig := make(chan struct{})
	for range 4 {
		wg.Go(func() {
			for {
				select {
				case <-fertig:
					return
				default:
				}
				g, k, err := d.laden(a.K)
				if err != nil && !errors.Is(err, errQuantenWTresor) {
					t.Error(err)
					return
				}
				if g != nil && (k == nil || g.Zeit != k.Zeit || g.Wartend != k.Wartend || len(g.Abschnitt.Koeff) != kopf.Bis-kopf.Von) {
					t.Errorf("Eintrag passt nicht zum Kopf")
					return
				}
			}
		})
	}
	for i := range 300 {
		neu := *e
		neu.Zeit, neu.Wartend = e.Zeit+int64(i), i%2 == 0
		roh, err := d.versiegeln(&neu)
		if err != nil {
			t.Fatal(err)
		}
		if err := d.abschnittVollenden(d.eintrag(a.K), &neu, roh); err != nil {
			t.Fatal(err)
		}
	}
	// Ein Kopf von frueher ersetzt nichts mehr.
	roh, _ := d.versiegeln(e)
	if err := d.abschnittVollenden(kopf, e, roh); err == nil {
		t.Error("mit einem alten Kopf ersetzt")
	}
	d.vergessen(a.K)
	close(fertig)
	wg.Wait()
	if g, k, err := d.laden(a.K); g != nil || k != nil || err != nil {
		t.Errorf("nach dem Vergessen: %v %v %v", g, k, err)
	}
}

// Wird der Eintrag genau zwischen Kopf und Lesen ersetzt, kommt der neue; wird er
// vergessen, keiner. Beides ist kein Fehler. Aendert er sich bei jedem Lesen, gibt
// laden nach drei Versuchen auf.
func TestQuantenWTresor_BeimLesenErsetzt(t *testing.T) {
	a := neueQsaWelt(t, 140)
	a.praeparieren(t)
	d := a.d[0]
	e := tresorGanz(t, d, a.K)
	st := &tresorStoerung{quantenWAblage: d.ablage}
	d.ablage = st
	// ersetzen: bei den ersten mal Lesungen steht vorher schon der naechste Eintrag da.
	ersetzen := func(mal int) *int {
		zahl := new(int)
		st.stoeren(func(k string) ([]byte, error) {
			if *zahl++; *zahl <= mal {
				neu := *e
				neu.Zeit = e.Zeit + int64(*zahl)
				roh, err := d.versiegeln(&neu)
				if err != nil {
					return nil, err
				}
				if err := d.abschnittVollenden(d.eintrag(k), &neu, roh); err != nil {
					return nil, err
				}
			}
			return st.quantenWAblage.lesen(k)
		})
		return zahl
	}
	for _, mal := range []int{1, 2} {
		zahl := ersetzen(mal)
		g, k, err := d.laden(a.K)
		if err != nil || g == nil || g.Zeit != e.Zeit+int64(mal) || k != d.eintrag(a.K) || *zahl != mal+1 {
			t.Fatalf("%d mal ersetzt: %v nach %d Lesungen", mal, err, *zahl)
		}
	}
	zahl := ersetzen(1000)
	if g, k, err := d.laden(a.K); g != nil || k != nil || !errors.Is(err, errQuantenWTresor) || *zahl != 3 {
		t.Fatalf("immer ersetzt: %v nach %d Lesungen", err, *zahl)
	}
	st.stoeren(func(k string) ([]byte, error) { d.vergessen(k); return st.quantenWAblage.lesen(k) })
	if g, k, err := d.laden(a.K); g != nil || k != nil || err != nil {
		t.Fatalf("beim Lesen vergessen: %v %v %v", g != nil, k, err)
	}
}

// Ein innerer Fehler ist 500 und nennt keine Einzelheiten der Ablage.
func TestQuantenWTresor_AblageNichtSchreibbar(t *testing.T) {
	a := neueQsaWelt(t, 140)
	d := a.d[0]
	d.ablage = tresorNurLesen{d.ablage}
	fragen := tresorHTTP(t, a.w.cs, d, a.K, map[string]any{"abschnitt": a.auftragAbschnitt(1)})
	rec := fragen["abschnitt"](context.Background())
	if rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "10.9.8.7") {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if d.eintrag(a.K) != nil {
		t.Fatal("Kopf ohne abgelegte Zeile")
	}
}

type tresorNurLesen struct{ quantenWAblage }

func (tresorNurLesen) setzen(string, []byte) error { return errors.New(tresorGeheimerFehler) }
func (tresorNurLesen) ersetzen(string, [32]byte, []byte) error {
	return errors.New(tresorGeheimerFehler)
}

// Missbrauch: Wird der Eintrag nach der Pruefung an der Kette ersetzt, gilt die
// Pruefung nicht fuer den neuen. Ein wartender Eintrag gibt weder Paket noch Blaetter
// heraus, auch wenn sie darin stehen.
func TestQuantenWTresor_PruefungGiltDemGeladenen(t *testing.T) {
	defer qsv2Vorbereiten(t)()
	w := neueQsrWelt(t)
	p := w.ausgeben(t)
	d := w.q.d[0]
	echt := tresorGanz(t, d, p.K)
	st := &tresorStoerung{quantenWAblage: d.ablage}
	d.ablage = st
	// Vor Bindung und Wahl: v2 wird abgewiesen, ein Eintrag der Art 1 nicht.
	if c, err := d.oeffnungFuerStelle(p.K, 0); c != "" || !errors.Is(err, errQuantenW) {
		t.Fatalf("Vorbedingung v2: %v", err)
	}
	tresorAendern(d, p.K, func(e *quantenWTresorEintrag) { s := *e.Abschnitt; s.ProbeArt = 0; e.Abschnitt = &s })
	if c, err := d.oeffnungFuerStelle(p.K, 0); c == "" || err != nil {
		t.Fatalf("Vorbedingung v1: %v", err)
	}
	st.stoeren(func(k string) ([]byte, error) {
		st.stoeren(nil)
		roh, err := d.versiegeln(echt)
		if err == nil {
			err = d.abschnittVollenden(d.eintrag(k), echt, roh)
		}
		if err != nil {
			return nil, err
		}
		return st.quantenWAblage.lesen(k)
	})
	if c, err := d.oeffnungFuerStelle(p.K, 0); c != "" || !errors.Is(err, errQuantenW) || d.eintrag(p.K).ProbeArt != 2 {
		t.Fatalf("beim Lesen durch v2 ersetzt: %q %v", c, err)
	}

	w.annehmen(t, p)
	w.einloesen(t, 1)
	if c, _, err := d.anteilOeffnungFuerStelle(p.K, 2, 0); c == "" || err != nil {
		t.Fatalf("Vorbedingung Paket: %v", err)
	}
	// Ein Abschnitt, der nicht in den Token passt, merkt sich nichts vom Ende.
	tok, gut := w.q.w.cs.quantenWJetzt().Token.hole(p.K).token, *d.eintrag(p.K)
	for _, f := range [][2]int{{-1, 8}, {0, tok.N + 1}, {8, 8}, {9, 8}, {gut.Von, gut.Bis}} {
		d.mu.Lock()
		delete(d.ende, p.K)
		d.mu.Unlock()
		k := gut
		k.Von, k.Bis = f[0], f[1]
		d.endeMerken(p.K, &k, tok)
		if _, da := d.endeVon(p.K); da != (f == [2]int{gut.Von, gut.Bis}) {
			t.Fatalf("Abschnitt %v: gemerkt %v", f, da)
		}
	}
	tresorAendern(d, p.K, func(e *quantenWTresorEintrag) { e.Wartend = true })
	if c, _, err := d.anteilOeffnungFuerStelle(p.K, 2, 0); c != "" || !errors.Is(err, errQuantenW) {
		t.Fatalf("Paket eines wartenden Eintrags: %q %v", c, err)
	}
	if bl, err := d.alleBlaetter(p.K); bl != nil || !errors.Is(err, errQuantenW) {
		t.Fatalf("Blaetter eines wartenden Eintrags: %d %v", len(bl), err)
	}
	tresorAendern(d, p.K, func(e *quantenWTresorEintrag) { e.Wartend = false })
	if bl, err := d.alleBlaetter(p.K); len(bl) != echt.N || err != nil {
		t.Fatalf("Vorbedingung Blaetter: %d %v", len(bl), err)
	}
	tresorAendern(d, p.K, func(e *quantenWTresorEintrag) { e.Blaetter = e.Blaetter[:len(e.Blaetter)-1] })
	if bl, err := d.alleBlaetter(p.K); bl != nil || !errors.Is(err, errQuantenW) {
		t.Fatalf("zu wenige Blaetter: %d %v", len(bl), err)
	}
}

// tresorUnklar: eine Ablage, die ersetzen und loeschen meldet, als waeren sie
// gescheitert, solange unklar gilt. ausgefuehrt: sie tut es trotzdem, wie eine
// Datenbank, deren Verbindung erst nach dem Schreiben reisst. Sonst tut es erst
// spaet, wie eine, die den Befehl noch hatte.
type tresorUnklar struct {
	quantenWAblage
	unklar, ausgefuehrt bool
	spaet               func() error
}

func (s *tresorUnklar) tun(f func() error) error {
	if !s.unklar {
		return f()
	}
	if s.ausgefuehrt {
		if err := f(); err != nil {
			return err
		}
	} else {
		s.spaet = f
	}
	return errors.New(tresorGeheimerFehler)
}

func (s *tresorUnklar) ersetzen(k string, alt [32]byte, b []byte) error {
	return s.tun(func() error { return s.quantenWAblage.ersetzen(k, alt, b) })
}

func (s *tresorUnklar) loeschen(k string) error {
	return s.tun(func() error { return s.quantenWAblage.loeschen(k) })
}

// Meldet die Ablage beim Bestaetigen einen Fehler, gilt danach die Zeile, die
// dasteht: Die Wiederholung gelingt ohne Neustart. Bestaetigt wird dabei nie zweimal
// verschieden, und die andere Zeile gilt danach nicht mehr.
func TestQuantenWTresor_SchreibenUnklar(t *testing.T) {
	for _, ausgefuehrt := range []bool{true, false} {
		a := neueQsaWelt(t, 140)
		a.praeparieren(t)
		d := a.d[0]
		st := &tresorUnklar{quantenWAblage: d.ablage, unklar: true, ausgefuehrt: ausgefuehrt}
		d.ablage = st
		alt := tresorZeilen(st)[a.K]
		q := a.bestaetigenAnfrage(1)
		if _, sig, err := d.bestaetigen(q); err == nil || sig != "" {
			t.Fatalf("ausgefuehrt %v: bestaetigt trotz Fehler der Ablage", ausgefuehrt)
		}
		// Die zweite Anfrage findet die geschriebene Zeile oder scheitert wieder.
		if _, _, err := d.bestaetigen(q); (err == nil) != ausgefuehrt {
			t.Fatalf("ausgefuehrt %v: zweite Anfrage: %v", ausgefuehrt, err)
		}
		st.unklar = false
		anker, sig, err := d.bestaetigen(q)
		if err != nil || sig == "" {
			t.Fatalf("ausgefuehrt %v: Wiederholung: %v", ausgefuehrt, err)
		}
		if anker2, sig2, err := d.bestaetigen(q); err != nil || anker2 != anker || sig2 != sig {
			t.Fatalf("ausgefuehrt %v: zweite Wiederholung anders: %v", ausgefuehrt, err)
		}
		// Kommt der erste Befehl jetzt noch an, bleibt die bestaetigte Zeile stehen.
		if !ausgefuehrt {
			if err := st.spaet(); !errors.Is(err, errQuantenWTresor) {
				t.Fatalf("spaeter Befehl: %v", err)
			}
			if anker2, sig2, err := d.bestaetigen(q); err != nil || anker2 != anker || sig2 != sig {
				t.Fatalf("nach dem spaeten Befehl: %v", err)
			}
		}
		if k := d.eintrag(a.K); k.vielleicht != nil || k.Wartend {
			t.Fatalf("ausgefuehrt %v: Kopf %+v", ausgefuehrt, *k)
		}
		if err := st.setzen(a.K, alt); err != nil {
			t.Fatal(err)
		}
		if _, _, err := d.bestaetigen(q); !errors.Is(err, errQuantenWTresor) {
			t.Fatalf("ausgefuehrt %v: alte Zeile zurueckgespielt: %v", ausgefuehrt, err)
		}
	}
}

// Meldet die Ablage beim Loeschen einen Fehler, raeumt der naechste Takt auf, auch
// wenn die Zeile schon weg ist. Der Nachweis bleibt derselbe.
func TestQuantenWTresor_LoeschenUnklar(t *testing.T) {
	defer qsv2Vorbereiten(t)()
	for _, ausgefuehrt := range []bool{true, false} {
		w, p, _ := qsnBeenden(t)
		d := w.q.d[0]
		st := &tresorUnklar{quantenWAblage: d.ablage, unklar: true, ausgefuehrt: ausgefuehrt}
		d.ablage = st
		w.q.takt()
		n, err := d.nachweis(p.K)
		if err != nil || d.eintrag(p.K) == nil {
			t.Fatalf("Vorbedingung (%v): %v", ausgefuehrt, err)
		}
		st.unklar = false
		w.q.takt()
		if n2, err := d.nachweis(p.K); err != nil || n2.Sig != n.Sig || d.eintrag(p.K) != nil || len(tresorZeilen(st)) != 0 {
			t.Fatalf("ausgefuehrt %v: nicht aufgeraeumt: %v", ausgefuehrt, err)
		}
	}
}

// Auch bei einer W-Note: Ist die Ablage nicht lesbar, wird nichts bestaetigt und
// nichts veraendert. Danach kommt derselbe Anker.
func TestQuantenWTresor_NoteNichtLesbar(t *testing.T) {
	q := neueQwDienste(t, 200)
	d := q.d[0]
	st := &tresorStoerung{quantenWAblage: d.ablage}
	d.ablage = st
	anfrage := q.anfrageBestaetigen(1)
	anker, _, err := d.bestaetigen(anfrage)
	if err != nil {
		t.Fatal(err)
	}
	vorher := tresorZeilen(st)[anfrage.K]
	fragen := tresorHTTP(t, q.w.cs, d, anfrage.K, map[string]any{"bestaetigen": anfrage})
	st.stoeren(tresorKaputt)
	if rec := fragen["bestaetigen"](context.Background()); rec.Code != http.StatusServiceUnavailable || strings.Contains(rec.Body.String(), "10.9.8.7") {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	st.stoeren(nil)
	if !bytes.Equal(vorher, tresorZeilen(st)[anfrage.K]) {
		t.Fatal("Eintrag veraendert")
	}
	if anker2, _, err := d.bestaetigen(anfrage); err != nil || anker2 != anker {
		t.Fatalf("danach ein anderer Anker: %v", err)
	}
}

// Ein bestaetigter Eintrag, den noch niemand ausgegeben hat, bleibt das ganze
// Fenster lang. Danach geht er.
func TestQuantenWTresor_NieAusgegeben(t *testing.T) {
	q := neueQwDienste(t, 200)
	d := q.d[0]
	anfrage := q.anfrageBestaetigen(1)
	if _, _, err := d.bestaetigen(anfrage); err != nil {
		t.Fatal(err)
	}
	zeit := d.eintrag(anfrage.K).Zeit
	for _, f := range []struct {
		zeit int64
		da   bool
	}{{zeit, true}, {zeit + quantenWToteBehalten, true}, {zeit + quantenWToteBehalten + 1, false}} {
		q.zeit = f.zeit
		d.takt(context.Background())
		if da := d.eintrag(anfrage.K) != nil; da != f.da {
			t.Fatalf("%d s nach dem Auftrag: Eintrag da = %v", f.zeit-zeit, da)
		}
	}
}

// Wer den Kopf nach einem unklaren Fehler richtigstellt, ueberschreibt dabei
// keinen neueren und holt keinen vergessenen zurueck.
func TestQuantenWTresor_KopfErsetzenNurDenAlten(t *testing.T) {
	alt, neu, neuer := &quantenWTresorKopf{K: "k"}, &quantenWTresorKopf{K: "k"}, &quantenWTresorKopf{K: "k"}
	d := &quantenWDienst{eintraege: map[string]*quantenWTresorKopf{"k": alt}}
	d.kopfErsetzen(alt, neu)
	if d.eintrag("k") != neu {
		t.Fatal("nicht ersetzt")
	}
	d.eintraege["k"] = neuer
	d.kopfErsetzen(alt, neu)
	if d.eintrag("k") != neuer {
		t.Fatal("neueren Eintrag ueberschrieben")
	}
	delete(d.eintraege, "k")
	d.kopfErsetzen(alt, neu)
	if d.eintrag("k") != nil {
		t.Fatal("vergessenen Eintrag zurueckgeholt")
	}
}

// Missbrauch: Nach einem unklaren Fehler liest eine Anfrage die geschriebene Zeile.
// Bis sie den Kopf richtigstellt, hat ein anderer Auftrag zu demselben K schon
// seine Bestaetigung. Dann gilt nur dieser: Der erste bekommt keine.
func TestQuantenWTresor_UeberholteZeileGiltNicht(t *testing.T) {
	a := neueQsaWelt(t, 140)
	a.praeparieren(t)
	d := a.d[0]
	unklar := &tresorUnklar{quantenWAblage: d.ablage, unklar: true, ausgefuehrt: true}
	d.ablage = unklar
	q := a.bestaetigenAnfrage(1)
	if _, _, err := d.bestaetigen(q); err == nil || d.eintrag(a.K).vielleicht == nil {
		t.Fatalf("Vorbedingung: %v", err)
	}
	unklar.unklar = false
	anderer := *tresorEintragAus(t, d, a.K)
	anderer.Wurzel = strings.Repeat("ab", 32)
	st := &tresorStoerung{quantenWAblage: d.ablage}
	d.ablage = st
	mal := 0
	st.stoeren(func(k string) ([]byte, error) {
		gelesen, err := st.quantenWAblage.lesen(k)
		if mal++; mal == 1 {
			roh, err := d.versiegeln(&anderer)
			if err != nil {
				return nil, err
			}
			if err := st.quantenWAblage.setzen(k, roh); err != nil {
				return nil, err
			}
			d.mu.Lock()
			d.eintraege[k] = quantenWKopfVon(&anderer, roh)
			d.mu.Unlock()
		}
		return gelesen, err
	})
	if _, sig, err := d.bestaetigen(q); !errors.Is(err, errQuantenW) || sig != "" {
		t.Fatalf("zwei Bestaetigungen zu einem K moeglich: %v", err)
	}
	if e, kopf, err := d.laden(a.K); err != nil || e.Wurzel != anderer.Wurzel || kopf != d.eintrag(a.K) {
		t.Fatalf("danach: %v", err)
	}
}

// tresorEintragAus: der Eintrag, wie er in der Ablage steht, ohne den Kopf zu fragen.
func tresorEintragAus(t *testing.T, d *quantenWDienst, K string) *quantenWTresorEintrag {
	t.Helper()
	roh, err := d.ablage.lesen(K)
	if err != nil {
		t.Fatal(err)
	}
	e, err := d.oeffnen(K, roh)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// Kommt ein unklarer Befehl genau waehrend der Wiederholung doch noch an, scheitert
// die Wiederholung, und die naechste findet seine Zeile. Es braucht keinen Neustart.
func TestQuantenWTresor_SpaeterBefehlWaehrendDerWiederholung(t *testing.T) {
	a := neueQsaWelt(t, 140)
	a.praeparieren(t)
	d := a.d[0]
	st := &tresorUnklar{quantenWAblage: d.ablage, unklar: true}
	d.ablage = st
	q := a.bestaetigenAnfrage(1)
	if _, _, err := d.bestaetigen(q); err == nil {
		t.Fatal("Vorbedingung")
	}
	st.unklar = false
	alt, kopf, err := d.laden(a.K)
	if err != nil || !alt.Wartend {
		t.Fatalf("Vorbedingung: %v", err)
	}
	if err := st.spaet(); err != nil {
		t.Fatal(err)
	}
	neu := *alt
	neu.Wartend = false
	roh, err := d.versiegeln(&neu)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.abschnittVollenden(kopf, &neu, roh); !errors.Is(err, errQuantenWTresor) {
		t.Fatalf("Zeile des spaeten Befehls ersetzt: %v", err)
	}
	if _, sig, err := d.bestaetigen(q); err != nil || sig == "" {
		t.Fatalf("danach: %v", err)
	}
}

// Vollendet wird nur der Eintrag, den der Aufrufer geladen hat: Gilt inzwischen ein
// anderer Kopf oder keiner, bleibt alles, auch wenn dieselbe Zeile noch dasteht.
func TestQuantenWTresor_VollendenNurDenGeladenen(t *testing.T) {
	a := neueQsaWelt(t, 140)
	a.praeparieren(t)
	d := a.d[0]
	e, kopf, err := d.laden(a.K)
	if err != nil {
		t.Fatal(err)
	}
	vorher := tresorZeilen(d.ablage)[a.K]
	neu := *e
	neu.Wartend = false
	roh, err := d.versiegeln(&neu)
	if err != nil {
		t.Fatal(err)
	}
	anderer := *kopf
	for _, jetzt := range []*quantenWTresorKopf{&anderer, nil} {
		if delete(d.eintraege, a.K); jetzt != nil {
			d.eintraege[a.K] = jetzt
		}
		if err := d.abschnittVollenden(kopf, &neu, roh); !errors.Is(err, errQuantenW) {
			t.Fatalf("Kopf %v: %v", jetzt != nil, err)
		}
		if d.eintrag(a.K) != jetzt || !bytes.Equal(tresorZeilen(d.ablage)[a.K], vorher) {
			t.Fatalf("Kopf %v: Eintrag veraendert", jetzt != nil)
		}
	}
}
