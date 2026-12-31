package keeper

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Der Takt bei vielen offenen Offenlegungen (OFFEN Nr. 231): die aelteste
// zuerst, keine Abfrage ohne freie Einreichung, begrenzte Dauer.

// qsTaktWelt: mehrere S-Token auf denselben fuenf Diensten. ks sind die K in
// der Folge ihrer Anmeldung, je qsTaktAbstand auseinander: das groesste K
// zuerst. Validator 1 ist fuer alle an der Reihe (faellig, alle Wartezeiten
// der Staffel um).
type qsTaktWelt struct {
	*qsDienste
	ks []string
	d1 *quantenWDienst
	// gesendet: welche K Validator 1 eingereicht hat, der Reihe nach.
	gesendet []string
	// anmelden: meldet den Token K jetzt an. fremd: Irgendwer legt die naechste
	// Stelle von K offen (die Anteile sind nach der Finalitaet oeffentlich).
	anmelden, fremd func(K string)
}

// qsTaktAbstand: mehr, als der Rang eine Offenlegung nach hinten schiebt.
const qsTaktAbstand = 5 * quantenWStaffelWarten

func neueQsTaktWelt(t *testing.T, token int) *qsTaktWelt {
	t.Helper()
	return neueQsTaktWeltMit(t, slices.Repeat([]int64{qsTaktAbstand}, token)...)
}

// neueQsTaktWeltMit: ein Token je Abstand, angemeldet so viele Sekunden nach dem
// davor.
func neueQsTaktWeltMit(t *testing.T, abstaende ...int64) *qsTaktWelt {
	t.Helper()
	token := len(abstaende)
	q := neueQsDienste(t, 128, 80) // 80 Stellen: zwei Teile
	addHuman(q.w.cs, q.w.praeger, 1000)
	addHuman(q.w.nach, q.w.praeger, 1000)
	wellen := map[string]*qsWelt{}
	ps := map[string]*qwPraegung{}
	w := &qsTaktWelt{qsDienste: q, d1: q.d[0]}
	for i := 0; i < token; i++ {
		if i > 0 {
			q.w.p = qwPraegen(128, 3, 5, int64(1000+i))
			q.s = &qsWelt{qwWelt: q.w}
			q.s.vorbereiten(80)
		}
		K := q.w.p.K
		wellen[K], ps[K] = q.s, q.w.p
		w.ks = append(w.ks, K)
		q.ausgeben(t)
	}
	slices.Sort(w.ks)
	slices.Reverse(w.ks)
	q.zeit += 10
	w.anmelden = func(K string) {
		s := wellen[K]
		q.w.p, q.s = ps[K], s
		q.w.annehmen(s.anmeldenTx(s.stelle[0], 0, s.probe[0], s.vorlage(0, q.w.keys[q.w.anna])), q.zeit)
	}
	w.fremd = func(K string) {
		s, ab := wellen[K], w.offen(K)
		q.w.p, q.s = ps[K], s
		q.w.annehmen(s.offenTx(ab, s.probe[0][ab:ab+1]), q.zeit)
	}
	for i, K := range w.ks {
		q.zeit += abstaende[i]
		w.anmelden(K)
	}
	echt := w.d1.einreichen
	w.d1.einreichen = func(art string, a QuantenWAngaben) error {
		w.gesendet = append(w.gesendet, a.K)
		return echt(art, a)
	}
	// Der erste Takt merkt nur, seit wann die Teile offen sind; Validator 1
	// reicht darin nichts ein.
	w.d1.jeFenster, w.d1.gebucht = 1, []time.Time{time.Now()}
	w.d1.takt(context.Background())
	if len(w.gesendet) != 0 {
		t.Fatal("eingereicht, obwohl das Fenster voll ist")
	}
	w.d1.jeFenster, w.d1.gebucht = 0, nil
	q.zeit += int64(len(q.d)) * quantenWStaffelWarten
	return w
}

func (w *qsTaktWelt) offen(K string) int {
	tok := w.w.cs.quantenWJetzt().Token.hole(K)
	if tok == nil || tok.token.Anmeldung == nil {
		return -1
	}
	return tok.token.Anmeldung.Offen
}

// Ein Ausgeber mit kleinem K kommt nicht vor denen, die frueher angemeldet haben.
func TestQuantenWDienst_Takt_AeltesteZuerst(t *testing.T) {
	w := neueQsTaktWelt(t, 3)
	w.d1.jeFenster = 1
	w.d1.takt(context.Background())
	if !slices.Equal(w.gesendet, w.ks[:1]) {
		t.Fatalf("mit einer freien Einreichung ging nicht die aelteste Anmeldung vor: %v", w.gesendet)
	}
	w.d1.jeFenster = 0
	w.gesendet = nil
	w.d1.takt(context.Background())
	if got := slices.Compact(slices.Clone(w.gesendet)); !slices.Equal(got, w.ks) {
		t.Fatalf("nicht in der Folge der Anmeldung: %v, erwartet %v", got, w.ks)
	}
	for _, K := range w.ks {
		if w.offen(K) != -1 {
			t.Fatalf("%s nicht fertig offengelegt", K[:12])
		}
	}
}

// Gleich alte Anmeldungen: Jeder Validator beginnt mit denen, fuer die er
// zuerst zustaendig ist; aelter als die Staffel geht trotzdem vor.
func TestQuantenWDienst_Takt_EigeneZuerst(t *testing.T) {
	w := neueQsTaktWelt(t, 3)
	reg := w.w.cs.quantenWJetzt()
	for i, K := range w.ks {
		reg.Token.hole(K).token.Anmeldung.Zeit = w.zeit - int64(i) // das letzte ist das aelteste
	}
	for x, d := range w.d {
		vor := int64(-1)
		for _, K := range d.reihenfolge(reg, w.zeit) {
			rang, ok := quantenWRang(K, d.eintrag(K), 0)
			if !ok || rang < vor {
				t.Fatalf("Validator %d: Rang %d nach %d", x+1, rang, vor)
			}
			vor = rang
		}
	}
	reg.Token.hole(w.ks[1]).token.Anmeldung.Zeit -= qsTaktAbstand
	for x, d := range w.d {
		if got := d.reihenfolge(reg, w.zeit); got[0] != w.ks[1] {
			t.Fatalf("Validator %d: die deutlich aeltere Anmeldung kommt nicht zuerst", x+1)
		}
	}
}

// Ein Token, zu dem die Nachbarn nichts liefern, steht den anderen nicht im
// Weg: Es rueckt nach hinten und kommt trotzdem wieder an die Reihe.
func TestQuantenWDienst_Takt_HaengerNachHinten(t *testing.T) {
	w := neueQsTaktWelt(t, 2)
	alt, jung := w.ks[0], w.ks[1]
	// Erst antworten die Nachbarn zu keinem Token, dann nur zum alten nicht.
	var alle atomic.Bool
	alle.Store(true)
	var peers []string
	for _, ziel := range w.srv[1:] {
		srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
			if alle.Load() || r.URL.Query().Get("k") == alt {
				<-r.Context().Done()
				return
			}
			ziel.Config.Handler.ServeHTTP(rw, r)
		}))
		t.Cleanup(srv.Close)
		peers = append(peers, srv.URL)
	}
	echte := w.d1.peers
	w.d1.peers = peers
	// Die Zeit reicht fuer eine Abfrage, die zweite bricht der Takt ab.
	w.d1.peerZeit, w.d1.taktZeit = time.Second, 1500*time.Millisecond
	w.d1.takt(context.Background())
	if len(w.d1.gescheitert) != 1 || w.d1.gescheitert[alt] != (quantenWScheitern{zeit: w.zeit, nr: 1}) {
		t.Fatalf("als Haenger gemerkt: %v, erwartet nur %s", w.d1.gescheitert, alt[:12])
	}
	if got := w.d1.reihenfolge(w.w.cs.quantenWJetzt(), w.zeit); !slices.Equal(got, []string{jung, alt}) {
		t.Fatalf("Folge nach dem Haenger: %v", got)
	}
	// Kaeme der alte zuerst, braeuchte er diesen Takt ganz auf.
	alle.Store(false)
	w.d1.taktZeit = 900 * time.Millisecond
	w.zeit++
	w.d1.takt(context.Background())
	if w.offen(jung) != -1 || w.offen(alt) != 0 {
		t.Fatalf("offen: jung %d, alt %d", w.offen(jung), w.offen(alt))
	}
	// Antworten die Nachbarn wieder, geht auch der alte durch, und der Dienst
	// vergisst, dass er hing.
	w.d1.peers, w.d1.taktZeit = echte, quantenWTaktZeit
	w.zeit++
	w.d1.takt(context.Background())
	if w.offen(alt) != -1 {
		t.Fatalf("der alte Token kommt nicht mehr an die Reihe (offen %d)", w.offen(alt))
	}
	w.d1.takt(context.Background())
	if len(w.d1.gescheitert) != 0 {
		t.Fatalf("nach dem Ende noch gemerkt: %v", w.d1.gescheitert)
	}
}

// Ist das Fenster voll, fragt der Dienst die Nachbarn nicht und reicht nichts
// ein; Einspringen und Folge bleiben, wie sie sind. Wird ein Platz frei, geht
// es weiter.
func TestQuantenWDienst_Takt_FensterVoll(t *testing.T) {
	w := neueQsTaktWelt(t, 2)
	w.d1.jeFenster = 1
	w.d1.takt(context.Background())
	vorher := w.d1.Zaehlerstand()
	if len(w.gesendet) != 1 || vorher["eingereicht"] != 1 || w.offen(w.ks[0]) != quantenWOffenTeil {
		t.Fatalf("gesendet %d, Zaehler %v, offen %d", len(w.gesendet), vorher, w.offen(w.ks[0]))
	}
	eingesprungen := len(w.d1.eingesprungen)
	if eingesprungen == 0 {
		t.Fatal("Gegenprobe: Validator 1 ist nirgends eingesprungen")
	}
	for i := 0; i < 3; i++ {
		w.zeit += quantenWStaffelWarten
		w.d1.takt(context.Background())
	}
	if nach := w.d1.Zaehlerstand(); len(w.gesendet) != 1 || nach["nachbar_abfragen"] != vorher["nachbar_abfragen"] || nach["abgewiesen"] != 0 {
		t.Fatalf("mit vollem Fenster gearbeitet: gesendet %d, vorher %v, nachher %v", len(w.gesendet), vorher, nach)
	}
	if len(w.d1.eingesprungen) < eingesprungen || len(w.d1.gescheitert) != 0 {
		t.Fatalf("Einspringen vergessen (%d von %d) oder als Haenger gemerkt (%v)", len(w.d1.eingesprungen), eingesprungen, w.d1.gescheitert)
	}
	// Auch andere Einreichungen halten sich daran.
	if err := w.d1.senden(context.Background(), quantenWSFristTxArt, QuantenWAngaben{K: w.ks[0]}); err != errQuantenWSpaeter || len(w.gesendet) != 1 {
		t.Fatalf("trotz vollem Fenster eingereicht: %v", err)
	}
	w.d1.gebucht[0] = time.Now().Add(-burstFenster)
	w.d1.takt(context.Background())
	if len(w.gesendet) != 2 || len(w.d1.gebucht) != 1 {
		t.Fatalf("nach dem Fenster: gesendet %d, gebucht %d", len(w.gesendet), len(w.d1.gebucht))
	}
}

// Haengende Nachbarn halten den Takt nicht laenger auf als taktZeit; gesichtet
// ist danach trotzdem jede Anmeldung.
func TestQuantenWDienst_Takt_DauerBegrenzt(t *testing.T) {
	w := neueQsTaktWelt(t, 3)
	haengt := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	t.Cleanup(haengt.Close)
	w.d1.peers = []string{haengt.URL}
	w.d1.taktZeit = 300 * time.Millisecond
	w.d1.sicht = map[string]int64{}
	start := time.Now()
	w.d1.takt(context.Background())
	if dauer := time.Since(start); dauer > quantenWPeerZeit-time.Second {
		t.Fatalf("ein Takt dauerte %v", dauer)
	}
	if len(w.gesendet) != 0 || len(w.d1.gescheitert) != 0 {
		t.Fatalf("gesendet %v, gescheitert %v", w.gesendet, w.d1.gescheitert)
	}
	if len(w.d1.sicht) < 3 || len(w.d1.eingesprungen)+len(w.d1.faellig) < 2 {
		t.Fatalf("nicht alle Anmeldungen gesichtet: %v, %v, %v", w.d1.sicht, w.d1.eingesprungen, w.d1.faellig)
	}
}

// Falsche Anteile von Nachbarn erkennt der Dienst selbst: Sie kosten keine
// Einreichung. Reichen die richtigen nicht, reicht er nichts ein.
func TestQuantenWDienst_Takt_FalscheAnteileKostenNichts(t *testing.T) {
	w := neueQsTaktWelt(t, 1)
	w.falsch[2], w.falsch[3], w.falsch[4] = true, true, true
	w.d1.takt(context.Background())
	if z := w.d1.Zaehlerstand(); len(w.gesendet) != 0 || z["abgewiesen"] != 0 || z["nachbar_abfragen"] != 1 || w.offen(w.ks[0]) != 0 {
		t.Fatalf("mit zu wenigen richtigen Anteilen eingereicht: %d, Zaehler %v", len(w.gesendet), z)
	}
	w.falsch[4] = false // 1, 4 und 5 sind richtig: genau genug
	w.zeit++
	w.d1.takt(context.Background())
	if z := w.d1.Zaehlerstand(); len(w.gesendet) != 2 || z["eingereicht"] != 2 || z["abgewiesen"] != 0 || w.offen(w.ks[0]) != -1 {
		t.Fatalf("zwei Teile, %d Einreichungen, Zaehler %v, offen %d", len(w.gesendet), z, w.offen(w.ks[0]))
	}
}

// War ein anderer schneller, reicht der Eingesprungene den Teil nicht noch
// einmal ein und tritt zurueck; bleibt der Versuch danach wieder liegen,
// springt er erneut ein.
func TestQuantenWDienst_Takt_TrittZurueck(t *testing.T) {
	w := neueQsTaktWelt(t, 1)
	K := w.ks[0]
	rang1 := w.d[quantenWZustaendig(K, 0, len(w.d))%len(w.d)]
	rang1.faellig = map[string]quantenWMarke{} // die Staffel beginnt hier (rang1 kann Validator 1 sein)
	rang1.takt(context.Background())
	w.zeit += quantenWStaffelWarten
	echt, versuche := rang1.einreichen, 0
	rang1.einreichen = func(art string, a QuantenWAngaben) error {
		versuche++
		if err := echt(art, a); err != nil { // der Zustaendige, einen Augenblick frueher
			t.Fatal(err)
		}
		return errors.New("Status 409")
	}
	rang1.takt(context.Background())
	if versuche != 1 || w.offen(K) != quantenWOffenTeil {
		t.Fatalf("%d Einreichungen fuer einen Teil, offen %d", versuche, w.offen(K))
	}
	versuche = 0
	rang1.einreichen = func(art string, a QuantenWAngaben) error { versuche++; return echt(art, a) }
	w.zeit++
	rang1.takt(context.Background())
	w.zeit += quantenWStaffelWarten - 1
	rang1.takt(context.Background())
	if versuche != 0 || len(rang1.gescheitert) != 0 {
		t.Fatalf("macht neben dem Schnelleren weiter (%d) oder gilt als Haenger: %v", versuche, rang1.gescheitert)
	}
	w.zeit++
	rang1.takt(context.Background())
	if versuche != 1 || w.offen(K) != -1 || rang1.Zaehlerstand()["eingesprungen"] != 2 {
		t.Fatalf("springt nicht wieder ein: %d Einreichungen, offen %d, %v", versuche, w.offen(K), rang1.Zaehlerstand())
	}
	rang1.takt(context.Background())
	if len(rang1.eingesprungen)+len(rang1.gescheitert) != 0 {
		t.Fatalf("nach dem Ende noch gemerkt: %v %v", rang1.eingesprungen, rang1.gescheitert)
	}
}

// Weist die Kette einen gemerkten Rest ab, holt der Dienst den Teil das
// naechste Mal neu, statt denselben immer wieder einzureichen.
func TestQuantenWDienst_Takt_AbgewiesenerRest(t *testing.T) {
	w := neueQsTaktWelt(t, 1)
	K, d := w.ks[0], w.d1
	eigen, err := d.anteile(K, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	var teil []QuantenWOffen
	versuch := func() int64 {
		vorher := d.Zaehlerstand()["nachbar_abfragen"]
		if d.teilOffenlegen(context.Background(), K, d.eintrag(K), 0, 0, func() bool { return false }, func(offen []QuantenWOffen) error { teil = offen; return errors.New("Status 409") }) == nil {
			t.Fatal("abgewiesen, aber als eingereicht gezaehlt")
		}
		return d.Zaehlerstand()["nachbar_abfragen"] - vorher
	}
	versuch()
	d.restMerken(K, 0, 0, eigen.Stellen, teil)
	if ausRest, danach := versuch(), versuch(); ausRest != 0 || danach != 1 {
		t.Fatalf("Nachbarn gefragt: %d mit Rest, %d nach der Abweisung", ausRest, danach)
	}
}

// Ein gemerkter Rest gilt nur fuer seinen Versuch, seine Stellen und ab der
// naechsten offenen Stelle; passt er nicht, ist er vergessen.
func TestQuantenWDienst_Rest(t *testing.T) {
	stellen := []int{7, 3, 9, 1}
	offen := make([]QuantenWOffen, len(stellen))
	for i := range offen {
		offen[i].Pfad = []string{fmt.Sprint(i)}
	}
	for _, fall := range []struct {
		name      string
		index, ab int
		eigen     []int
		erste     string // der Pfad der ersten Stelle; leer: der Rest gilt nicht
	}{
		{"unveraendert", 2, 10, stellen, "0"},
		{"ein anderer kam zwei Stellen weiter", 2, 12, stellen[2:], "2"},
		{"anderer Versuch, zufaellig dieselben Stellen", 3, 10, stellen, ""},
		{"andere Stellen", 2, 10, []int{7, 4, 9, 1}, ""},
		{"der Stand liegt davor", 2, 9, stellen, ""},
		{"der Stand liegt genau dahinter", 2, 14, []int{5}, ""},
		{"der Stand liegt weit dahinter", 2, 20, []int{5}, ""},
	} {
		d := &quantenWDienst{eintraege: map[string]*quantenWTresorKopf{"k": {}}}
		d.restMerken("k", 2, 10, stellen, offen)
		r, ok := d.restNehmen("k", fall.index, fall.ab, fall.eigen)
		if ok != (fall.erste != "") || (ok && (r.offen[0].Pfad[0] != fall.erste || !slices.Equal(r.stellen, fall.eigen) || len(r.offen) != len(fall.eigen))) {
			t.Fatalf("%s: %v, %+v", fall.name, ok, r)
		}
		if _, da := d.rest["k"]; da != ok {
			t.Fatalf("%s: gemerkt %v", fall.name, da)
		}
	}
}

// nachbarn: ersetzt die Nachbarn von Validator 1 durch solche, die zuerst
// antworten fragen (true: beantwortet, sonst antwortet der echte).
func (w *qsTaktWelt) nachbarn(t *testing.T, antworten func(x int, rw http.ResponseWriter, r *http.Request) bool) {
	t.Helper()
	w.d1.peers = nil
	for i, ziel := range w.srv[1:] {
		srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
			if !antworten(i+2, rw, r) {
				ziel.Config.Handler.ServeHTTP(rw, r)
			}
		}))
		t.Cleanup(srv.Close)
		w.d1.peers = append(w.d1.peers, srv.URL)
	}
}

// Nehmen die Nachbarn nur wenige Anfragen an, verbrauchen Token ohne passende
// Anteile sie nicht fuer immer: Der ehrliche Token kommt bald dran, auch wenn er
// als letzter an der Reihe war.
func TestQuantenWDienst_Takt_NachbarnAmLimit(t *testing.T) {
	w := neueQsTaktWeltMit(t, qsTaktAbstand, 0, 0, 0)
	ehrlich := w.d1.reihenfolge(w.w.cs.quantenWJetzt(), w.zeit)[3]
	var frei [6]atomic.Int64
	w.nachbarn(t, func(x int, rw http.ResponseWriter, r *http.Request) bool {
		if frei[x].Add(-1) < 0 {
			http.Error(rw, "zu viele Anfragen", http.StatusTooManyRequests)
			return true
		}
		if r.URL.Query().Get("k") != ehrlich {
			http.Error(rw, "keine Anteile", http.StatusConflict)
			return true
		}
		return false
	})
	takte := 0
	for ; takte < 3 && w.offen(ehrlich) != -1; takte++ {
		for x := range frei {
			frei[x].Store(3) // so viele wie die Token ohne Anteile
		}
		w.zeit++
		w.d1.takt(context.Background())
		if _, da := w.d1.gescheitert[ehrlich]; da {
			t.Fatal("die Grenze der Nachbarn zaehlt als Scheitern des ehrlichen Tokens")
		}
	}
	if w.offen(ehrlich) != -1 {
		t.Fatalf("nach %d Takten noch bei Stelle %d", takte, w.offen(ehrlich))
	}
}

// Ein Fremder legt zu Token ohne passende Anteile je Takt eine Stelle offen. Sie
// stehen damit nicht wieder vorn, und ein Nachbar, der immer 429 antwortet,
// beendet den Takt nicht fuer alle: Der juengere ehrliche Token kommt durch.
func TestQuantenWDienst_Takt_FremderHaeltHaengerNichtVorn(t *testing.T) {
	for _, fall := range []struct {
		name          string
		haenger, frei int
		immerVoll     bool
		takte         int // so viele braucht der ehrliche Token
	}{
		{"ein Nachbar antwortet immer 429", 1, 100, true, 1},
		{"dazu drei Haenger", 3, 100, true, 1},
		{"drei Anfragen je Takt", 3, 3, false, 2},
	} {
		t.Run(fall.name, func(t *testing.T) {
			w := neueQsTaktWelt(t, fall.haenger+1)
			ehrlich, haenger := w.ks[fall.haenger], w.ks[:fall.haenger]
			var frei [6]atomic.Int64
			var geheilt atomic.Bool
			w.nachbarn(t, func(x int, rw http.ResponseWriter, r *http.Request) bool {
				if frei[x].Add(-1) < 0 {
					http.Error(rw, "zu viele Anfragen", http.StatusTooManyRequests)
					return true
				}
				if !geheilt.Load() && r.URL.Query().Get("k") != ehrlich {
					http.Error(rw, "keine Anteile", http.StatusConflict)
					return true
				}
				return false
			})
			var vollGefragt atomic.Int64
			if fall.immerVoll {
				srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
					vollGefragt.Add(1)
					rw.WriteHeader(http.StatusTooManyRequests)
				}))
				t.Cleanup(srv.Close)
				w.d1.peers = append([]string{srv.URL}, w.d1.peers...)
			}
			takt := func() {
				for x := range frei {
					frei[x].Store(int64(fall.frei))
				}
				w.zeit++
				w.d1.takt(context.Background())
			}
			takte := 0
			for ; takte < 5 && w.offen(ehrlich) != -1; takte++ {
				for _, K := range haenger {
					w.fremd(K)
				}
				takt()
				if _, da := w.d1.gescheitert[ehrlich]; da || len(w.d1.gescheitert) != len(haenger) {
					t.Fatalf("Takt %d, gescheitert: %v", takte+1, w.d1.gescheitert)
				}
			}
			if w.offen(ehrlich) != -1 || takte != fall.takte {
				t.Fatalf("nach %d Takten bei Stelle %d, erwartet fertig nach %d", takte, w.offen(ehrlich), fall.takte)
			}
			if n := vollGefragt.Load(); n > int64(takte) {
				t.Fatalf("den Nachbarn mit 429 in %d Takten %d-mal gefragt", takte, n)
			}
			// Kommt der Dienst selbst wieder durch, zaehlt wieder der Beginn.
			geheilt.Store(true)
			w.d1.jeFenster, w.d1.gebucht = 1, nil
			folge := w.d1.reihenfolge(w.w.cs.quantenWJetzt(), w.zeit)
			vorn := folge[slices.IndexFunc(folge, func(K string) bool { return K != ehrlich })]
			takt()
			if _, da := w.d1.gescheitert[vorn]; da || len(w.d1.gescheitert) != len(haenger)-1 || w.offen(vorn) < quantenWOffenTeil {
				t.Fatalf("nach dem Erfolg bei Stelle %d, gescheitert %v", w.offen(vorn), w.d1.gescheitert)
			}
		})
	}
}

// Drei aeltere Token, die nie genug Anteile bekommen, und Nachbarn, die 429 oder
// falsche Anteile liefern, halten einen ehrlichen Token nicht auf Dauer auf. Als
// gescheitert gilt, wer nichts verpasst hat, was der erste im Takt noch bekam.
func TestQuantenWDienst_Takt_VolleNachbarnEntschuldigenNicht(t *testing.T) {
	const immer = 1000
	for _, fall := range []struct {
		name   string
		falsch []int    // diese Validatoren liefern fuer alle falsche Anteile, echt unterschrieben
		grenze [4]int64 // so viele Anfragen je Takt beantworten die Validatoren 2 bis 5
		fremd  int64    // ... und zwei fremde Nachbarn, die nie Anteile haben
		// gescheitert: so viele der drei aelteren nach jedem Takt. stelle: so weit
		// ist der ehrliche am Ende (-1: fertig).
		gescheitert []int
		stelle      int
	}{
		{"fremde immer voll", nil, [4]int64{1, 2, 3, 3}, 0, []int{2, 3}, -1},
		{"fremde nach der ersten Anfrage voll: langsamer, aber endlich", nil, [4]int64{2, 2, 2, 2}, 1, []int{1, 2, 3}, quantenWOffenTeil},
		{"zwei Validatoren mit falschen Anteilen", []int{2, 3}, [4]int64{immer, immer, 3, 3}, immer, []int{3, 3}, -1},
	} {
		t.Run(fall.name, func(t *testing.T) {
			w := neueQsTaktWelt(t, 4)
			ehrlich := w.ks[3]
			for _, x := range fall.falsch {
				w.falsch[x] = true
			}
			var frei [8]atomic.Int64 // 6 und 7: die fremden
			voll := func(x int, rw http.ResponseWriter) bool {
				if frei[x].Add(-1) >= 0 {
					return false
				}
				rw.WriteHeader(http.StatusTooManyRequests)
				return true
			}
			w.nachbarn(t, func(x int, rw http.ResponseWriter, r *http.Request) bool {
				if voll(x, rw) {
					return true
				}
				if r.URL.Query().Get("k") == ehrlich || w.falsch[x] {
					return false
				}
				http.Error(rw, "keine Anteile", http.StatusConflict)
				return true
			})
			for x := 6; x <= 7; x++ {
				srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
					if !voll(x, rw) {
						http.Error(rw, "keine Anteile", http.StatusConflict)
					}
				}))
				t.Cleanup(srv.Close)
				w.d1.peers = append(w.d1.peers, srv.URL)
			}
			for takt, gescheitert := range fall.gescheitert {
				for i, n := range append(fall.grenze[:], fall.fremd, fall.fremd) {
					frei[i+2].Store(n)
				}
				w.zeit++
				w.d1.takt(context.Background())
				for i, K := range w.ks {
					if _, da := w.d1.gescheitert[K]; da != (i < gescheitert) {
						t.Fatalf("Takt %d, gescheitert: %v", takt+1, w.d1.gescheitert)
					}
				}
			}
			if n := w.offen(ehrlich); n != fall.stelle {
				t.Fatalf("der ehrliche Token steht nach %d Takten bei %d, erwartet %d", len(fall.gescheitert), n, fall.stelle)
			}
		})
	}
}

// Nehmen die Nachbarn gar nichts mehr an, fragt der Dienst je Takt fuer einen
// Token, jedes Mal fuer einen anderen.
func TestQuantenWDienst_Takt_NachbarnNehmenNichts(t *testing.T) {
	w := neueQsTaktWeltMit(t, qsTaktAbstand, 0, 0)
	var gefragt []string
	var mu sync.Mutex
	zu := true
	w.nachbarn(t, func(x int, rw http.ResponseWriter, r *http.Request) bool {
		mu.Lock()
		defer mu.Unlock()
		if x == 2 {
			gefragt = append(gefragt, r.URL.Query().Get("k"))
		}
		if zu {
			rw.WriteHeader(http.StatusTooManyRequests)
		}
		return zu
	})
	for range w.ks {
		w.zeit++
		w.d1.takt(context.Background())
	}
	mu.Lock()
	n, verschieden := len(gefragt), map[string]bool{}
	for _, K := range gefragt {
		verschieden[K] = true
	}
	zu = false
	mu.Unlock()
	if n != 3 || len(verschieden) != 3 || len(w.gesendet) != 0 {
		t.Fatalf("%d Abfragen fuer %d Token in drei Takten, gesendet %d", n, len(verschieden), len(w.gesendet))
	}
	w.zeit++
	w.d1.takt(context.Background())
	for _, K := range w.ks {
		if w.offen(K) != -1 {
			t.Fatalf("danach nicht fertig: %s bei %d", K[:12], w.offen(K))
		}
	}
}

// Scheitern alle im selben Takt, bleibt ihre Folge. Das K, das der Ausgeber
// waehlt, entscheidet auch dann nicht.
func TestQuantenWDienst_Takt_GleichstandNachVersuchen(t *testing.T) {
	w := neueQsTaktWelt(t, 3)
	w.nachbarn(t, func(x int, rw http.ResponseWriter, r *http.Request) bool {
		http.Error(rw, "keine Anteile", http.StatusConflict)
		return true
	})
	w.d1.takt(context.Background())
	if got := w.d1.reihenfolge(w.w.cs.quantenWJetzt(), w.zeit); len(w.d1.gescheitert) != 3 || !slices.Equal(got, w.ks) {
		t.Fatalf("Folge %v, erwartet %v; gescheitert %v", got, w.ks, w.d1.gescheitert)
	}
	// Sind die Fristen vorbei, vergisst der Dienst das Scheitern.
	if w.d1.reihenfolge(w.w.cs.quantenWJetzt(), w.zeit+quantenWFristOffen+1); len(w.d1.gescheitert) != 0 {
		t.Fatalf("nach dem Ende noch gemerkt: %v", w.d1.gescheitert)
	}
	// Ein Scheitern vor dem Beginn (frueherer Versuch) holt den juengsten nicht vor.
	w.d1.gescheitert[w.ks[2]] = quantenWScheitern{zeit: 1, nr: 9}
	if got := w.d1.reihenfolge(w.w.cs.quantenWJetzt(), w.zeit); !slices.Equal(got, w.ks) {
		t.Fatalf("Folge mit einem alten Scheitern: %v, erwartet %v", got, w.ks)
	}
}

// Abgelaufene Fristen zu melden rettet niemandem eine Frist: Es kommt nach den
// laufenden Offenlegungen, aber nicht nie.
func TestQuantenWDienst_Takt_FristenZuletzt(t *testing.T) {
	w := neueQsTaktWeltMit(t, qsTaktAbstand, 1, quantenWFristOffen)
	laeuft := w.ks[2]
	w.d1.jeFenster = 2
	w.d1.takt(context.Background())
	if !slices.Equal(w.gesendet, []string{laeuft, laeuft}) || w.offen(laeuft) != -1 {
		t.Fatalf("abgelaufene Fristen gingen vor: %v", w.gesendet)
	}
	w.d1.gebucht = nil
	w.d1.takt(context.Background())
	if w.offen(w.ks[0]) != -1 || w.offen(w.ks[1]) != -1 {
		t.Fatal("die Fristen sind nicht gemeldet")
	}
	for spaeter, vorn := range map[int64]int{2*quantenWFristOffen - qsTaktAbstand: 1, 2*quantenWFristOffen + 1: 0} {
		w := neueQsTaktWeltMit(t, qsTaktAbstand, spaeter)
		if got := w.d1.reihenfolge(w.w.cs.quantenWJetzt(), w.zeit); got[0] != w.ks[vorn] {
			t.Fatalf("Anmeldung %d s nach der abgelaufenen: die falsche vorn", spaeter)
		}
	}
}

// Dasselbe fuer Noten (W): zuerst der Zufall, dann die Offenlegungen nach ihrer
// Antwort, zuletzt, wer nicht geantwortet hat.
func TestQuantenWDienst_Takt_FolgeW(t *testing.T) {
	q := neueQwDienste(t, 200)
	w := q.w
	noten := map[string]*qwPraegung{}
	var ks []string
	for i := 0; i < 4; i++ {
		if i > 0 {
			w.p = qwPraegen(200, 3, 5, int64(2000+i))
		}
		q.praegen(t)
		noten[w.p.K] = w.p
		ks = append(ks, w.p.K)
	}
	slices.Sort(ks)
	stumm, neu, alt, zufall := ks[0], ks[1], ks[2], ks[3] // gegen die Folge der K
	fragen := func(K string, wer string, antworten bool) {
		w.p = noten[K]
		w.annehmen(w.anfrageTx(wer, 0, 16, "", q.zeit), q.zeit+1)
		q.zeit += 2
		if K == zufall {
			return
		}
		q.takt()
		if antworten {
			a := w.anfrage(w.cs)
			w.annehmen(w.antwortTx(wer, 0, w.p.ehrlich(a.Stellen, a.Basen)), q.zeit+1)
		}
		q.zeit += 5 * quantenWStaffelWarten
	}
	q.zeit += 10
	fragen(stumm, w.anna, false)
	for _, d := range q.d { // ab hier legt niemand offen und meldet niemand
		echt := d.einreichen
		d.einreichen = func(art string, a QuantenWAngaben) error {
			if art != quantenWZufallTxArt {
				return errQuantenWSpaeter
			}
			return echt(art, a)
		}
	}
	q.zeit += quantenWFristAntwort
	for _, K := range []string{alt, neu, zufall} {
		for _, d := range q.d {
			d.pauseBis = time.Time{}
		}
		fragen(K, w.bert, true)
	}
	for x, d := range q.d {
		if got := d.reihenfolge(w.cs.quantenWJetzt(), q.zeit); !slices.Equal(got, []string{zufall, alt, neu, stumm}) {
			t.Fatalf("Validator %d: Folge %v, erwartet Zufall, alt, neu, stumm aus %v", x+1, got, ks)
		}
	}
}

// senden bucht, was der Knoten gezaehlt hat, auch wenn er es abwies. Nahm er
// nichts an, zaehlt es nicht, und der Dienst wartet kurz. Ist der Takt zu Ende,
// reicht er nichts mehr ein.
func TestQuantenWDienst_Senden(t *testing.T) {
	var antwort error
	versuche := 0
	d := &quantenWDienst{jeFenster: 3, stumm: map[string]int{}, einreichen: func(string, QuantenWAngaben) error { versuche++; return antwort }}
	senden := func(ctx context.Context) error { return d.senden(ctx, quantenWFristTxArt, QuantenWAngaben{}) }
	zuEnde, halt := context.WithCancel(context.Background())
	halt()
	if err := senden(zuEnde); err != errQuantenWSpaeter || versuche != 0 || len(d.gebucht) != 0 {
		t.Fatalf("nach dem Ende des Takts eingereicht: %v, %d Versuche", err, versuche)
	}
	for i, fall := range []struct {
		antwort error
		gebucht int
		pause   bool
	}{
		{nil, 1, false},
		{errors.New("Status 409"), 2, false},
		{errQuantenWSpaeter, 2, true},
		{fmt.Errorf("%w: weg", errQuantenWNichtAngekommen), 2, true},
		{nil, 3, false},
	} {
		antwort = fall.antwort
		if err := senden(context.Background()); err != fall.antwort || versuche != i+1 || len(d.gebucht) != fall.gebucht {
			t.Fatalf("Fall %d: %v, %d Versuche, %d gebucht", i, err, versuche, len(d.gebucht))
		}
		if fall.pause {
			if err := senden(context.Background()); err != errQuantenWSpaeter || versuche != i+1 {
				t.Fatalf("Fall %d: ohne Pause weiter eingereicht: %v", i, err)
			}
			if rest := time.Until(d.pauseBis); rest <= 0 || rest > quantenWSendePause {
				t.Fatalf("Fall %d: Pause %v", i, rest)
			}
			d.pauseBis = time.Now()
		}
	}
	if err := senden(context.Background()); err != errQuantenWSpaeter || versuche != 5 {
		t.Fatalf("ueber das Fenster hinaus eingereicht: %v", err)
	}
}

// Wie der Dienst die Antwort des eigenen Knotens versteht.
func TestQuantenWDienst_Einreicher(t *testing.T) {
	status := http.StatusOK
	var pfad string
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) { pfad = r.URL.Path; rw.WriteHeader(status) }))
	defer srv.Close()
	einreichen := quantenWEinreicher(srv.Client(), srv.URL+"/")
	if err := einreichen(quantenWSFristTxArt, QuantenWAngaben{K: "ab"}); err != nil || pfad != "/api/quanten-w/s_frist" {
		t.Fatalf("%v, Pfad %q", err, pfad)
	}
	for _, status = range []int{http.StatusConflict, http.StatusServiceUnavailable} {
		if err := einreichen(quantenWSFristTxArt, QuantenWAngaben{}); err == nil || errors.Is(err, errQuantenWSpaeter) || errors.Is(err, errQuantenWNichtAngekommen) {
			t.Fatalf("Status %d: %v", status, err)
		}
	}
	status = http.StatusTooManyRequests
	if err := einreichen(quantenWSFristTxArt, QuantenWAngaben{}); !errors.Is(err, errQuantenWSpaeter) {
		t.Fatalf("Status 429: %v", err)
	}
	weg := quantenWEinreicher(srv.Client(), "http://127.0.0.1:1") // dort lauscht nie jemand
	if err := weg(quantenWSFristTxArt, QuantenWAngaben{}); !errors.Is(err, errQuantenWNichtAngekommen) {
		t.Fatalf("Knoten weg: %v", err)
	}
}

// Nimmt der eigene Knoten gerade nichts an oder antwortet er nicht, gelten die
// geprueften Anteile weiter: Der naechste Versuch fragt die Nachbarn nicht noch
// einmal, und der Token gilt nicht als gescheitert. Kam keine Antwort, kommt nach
// der Pause einmal zuerst der andere dran.
func TestQuantenWDienst_Takt_KnotenNimmtNichts(t *testing.T) {
	weg := fmt.Errorf("%w: weg", errQuantenWNichtAngekommen)
	for _, fall := range []struct {
		name    string
		antwort error
		kommtAn bool // trotzdem
	}{{"Status 429", errQuantenWSpaeter, false}, {"keine Antwort", weg, false}, {"keine Antwort, aber angekommen", weg, true}} {
		t.Run(fall.name, func(t *testing.T) {
			w := neueQsTaktWelt(t, 2)
			alt := w.ks[0]
			echt, voll := w.d1.einreichen, true
			w.d1.einreichen = func(art string, a QuantenWAngaben) error {
				if voll && !fall.kommtAn {
					return fall.antwort
				}
				if err := echt(art, a); err != nil || !voll {
					return err
				}
				return fall.antwort
			}
			w.d1.takt(context.Background())
			z, gesendet, stelle := w.d1.Zaehlerstand(), 0, 0
			if fall.kommtAn {
				gesendet, stelle = 1, quantenWOffenTeil
			}
			if len(w.gesendet) != gesendet || w.offen(alt) != stelle || z["nachbar_abfragen"] != 1 || z["abgewiesen"] != 0 || len(w.d1.gescheitert) != 0 || len(w.d1.eingesprungen) == 0 {
				t.Fatalf("gesendet %d, Stelle %d, Zaehler %v, gescheitert %v, eingesprungen %v", len(w.gesendet), w.offen(alt), z, w.d1.gescheitert, w.d1.eingesprungen)
			}
			voll, w.d1.pauseBis, w.d1.jeFenster = false, time.Time{}, 1
			abfragen, stelle := int64(1), quantenWOffenTeil
			if fall.antwort == weg {
				w.gesendet, w.d1.gebucht = nil, nil
				w.d1.takt(context.Background())
				if !slices.Equal(w.gesendet, w.ks[1:]) {
					t.Fatalf("nach der Pause eingereicht %v, erwartet %v", w.gesendet, w.ks[1:])
				}
				abfragen++
			}
			w.gesendet, w.d1.gebucht = nil, nil
			w.d1.takt(context.Background())
			if fall.kommtAn { // der zweite Teil, dafuer neu gefragt
				abfragen, stelle = abfragen+1, -1
			}
			if z := w.d1.Zaehlerstand(); !slices.Equal(w.gesendet, w.ks[:1]) || w.offen(alt) != stelle || z["nachbar_abfragen"] != abfragen || z["abgewiesen"] != 0 {
				t.Fatalf("eingereicht %v, Stelle %d, Zaehler %v", w.gesendet, w.offen(alt), z)
			}
		})
	}
}

// Antwortet der Knoten auf einzelne Eintraege nie, kommen die anderen trotzdem
// durch, und die stummen sind reihum dran. Ein Takt in der Pause aendert daran
// nichts. Antwortet der Knoten wieder, gilt nach einem Takt die alte Folge.
func TestQuantenWDienst_Takt_KnotenAntwortetNicht(t *testing.T) {
	for _, fall := range []struct {
		name       string
		stumme     int   // auf so viele der aeltesten antwortet der Knoten nie
		versuche   []int // die Eintraege, auf die er in vier Takten nicht antwortet
		folge      []int // danach
		gemerkt    int
		nichtsGeht bool // danach kommt der Takt zu keiner Einreichung
	}{
		{"auf einen", 1, []int{0, 0, 0, 0}, []int{0}, 1, false},
		{"auf zwei", 2, []int{0, 1, 0, 1}, []int{0, 1}, 2, false},
		{"auf keinen", 3, []int{0, 1, 2, 0}, []int{1, 2, 0}, 3, false},
		{"auf keinen, dann fehlen die Anteile", 3, []int{0, 1, 2, 0}, []int{1, 2, 0}, 3, true},
	} {
		t.Run(fall.name, func(t *testing.T) {
			w := neueQsTaktWelt(t, 3)
			var stumm []int
			echt, geheilt := w.d1.einreichen, false
			w.d1.einreichen = func(art string, a QuantenWAngaben) error {
				if i := slices.Index(w.ks, a.K); !geheilt && i < fall.stumme {
					stumm = append(stumm, i)
					return fmt.Errorf("%w: weg", errQuantenWNichtAngekommen)
				}
				return echt(art, a)
			}
			for range 4 {
				w.d1.takt(context.Background())
				w.d1.takt(context.Background()) // in der Pause
				w.d1.pauseBis = time.Time{}
			}
			if !slices.Equal(stumm, fall.versuche) || len(w.d1.gescheitert) != 0 || len(w.d1.stumm) != fall.gemerkt {
				t.Fatalf("ohne Antwort: %v, erwartet %v; gescheitert %v, stumm %v", stumm, fall.versuche, w.d1.gescheitert, w.d1.stumm)
			}
			var folge []int
			for _, K := range w.d1.reihenfolge(w.w.cs.quantenWJetzt(), w.zeit) {
				if w.offen(K) != -1 {
					folge = append(folge, slices.Index(w.ks, K))
				}
			}
			if !slices.Equal(folge, fall.folge) { // die anderen sind fertig
				t.Fatalf("Folge %v, erwartet %v", folge, fall.folge)
			}
			w.d1.stumm["nicht mehr im Tresor"] = 1
			if w.d1.reihenfolge(w.w.cs.quantenWJetzt(), w.zeit); len(w.d1.stumm) != fall.gemerkt {
				t.Fatalf("merkt sich, was der Tresor nicht mehr haelt: %v", w.d1.stumm)
			}
			geheilt = true
			if fall.nichtsGeht {
				w.d1.peers, w.d1.rest = nil, nil
			}
			w.zeit++
			w.d1.takt(context.Background())
			if len(w.d1.stumm) != 0 || (w.offen(w.ks[0]) == -1) == fall.nichtsGeht {
				t.Fatalf("danach: stumm %v, der aelteste bei %d", w.d1.stumm, w.offen(w.ks[0]))
			}
		})
	}
}

// Waehrend ein Takt am ersten Eintrag arbeitet, laeuft beim zweiten die Frist ab,
// und ein neuer Versuch beginnt. Der Dienst reicht in diesem Takt nichts mehr
// dafuer ein, und der neue gilt nicht als gescheitert.
func TestQuantenWDienst_Takt_VersuchZuEnde(t *testing.T) {
	pruefen := func(t *testing.T, d *quantenWDienst, erster string, fertig func() bool, neu func()) {
		t.Helper()
		echt, versuche := d.einreichen, map[string]int{}
		d.einreichen = func(art string, a QuantenWAngaben) error {
			versuche[a.K]++
			err := echt(art, a)
			if fertig() {
				neu()
			}
			return err
		}
		d.takt(context.Background())
		if versuche[erster] != 2 || len(versuche) != 1 || len(d.gescheitert) != 0 {
			t.Fatalf("Einreichungen %v, erwartet zwei fuer %s; gescheitert %v", versuche, erster[:12], d.gescheitert)
		}
	}
	t.Run("S", func(t *testing.T) {
		w := neueQsTaktWelt(t, 2)
		K := w.ks[1]
		pruefen(t, w.d1, w.ks[0], func() bool { return w.offen(w.ks[0]) == -1 }, func() {
			w.zeit += quantenWFristOffen + 1
			if err := w.einreichen(quantenWSFristTxArt, QuantenWAngaben{K: K}); err != nil {
				t.Fatal(err)
			}
			w.anmelden(K)
		})
		if tok := w.w.cs.quantenWJetzt().Token.hole(K); tok.token.Fehl != 0 || w.offen(K) != 0 {
			t.Fatalf("Gegenprobe: Versuch %d bei %d, erwartet dieselbe Nummer von vorn", tok.token.Fehl, w.offen(K))
		}
	})
	t.Run("W", func(t *testing.T) {
		q := neueQwDienste(t, 400)
		w, v := q.w, len(q.d)
		erste := w.p
		q.praegen(t)
		for i := int64(3000); w.p == erste || quantenWZustaendig(w.p.K, 0, v) != quantenWZustaendig(erste.K, 0, v); i++ {
			w.p = qwPraegen(400, 3, 5, i)
		}
		zweite := w.p
		q.praegen(t)
		fragen := func(p *qwPraegung, index int) {
			w.p = p
			q.zeit += 10
			w.annehmen(w.anfrageTx(w.anna, index, 100, "", q.zeit), q.zeit+1)
			zufall := &QuantenWAngaben{K: p.K, Index: index}
			for _, d := range q.d {
				e := d.eintrag(p.K)
				g, _ := hex.DecodeString(e.Geheim)
				z := quantenWKetteVor([32]byte(g), quantenWZufallL-1-index)
				zufall.Zufall = append(zufall.Zufall, QuantenWZufall{V: e.X, Z: hex.EncodeToString(z[:])})
			}
			w.annehmen(Transaction{Type: quantenWZufallTxArt, QuantenW: zufall}, q.zeit+1)
			a := w.anfrage(w.cs)
			w.annehmen(w.antwortTx(w.anna, index, p.ehrlich(a.Stellen, a.Basen)), q.zeit+2)
			q.zeit += 3
		}
		fragen(erste, 0)
		fragen(zweite, 0)
		fertig := func() bool { return w.cs.quantenWJetzt().Noten.hole(erste.K).note.Anfrage == nil }
		pruefen(t, q.d[quantenWZustaendig(erste.K, 0, v)-1], erste.K, fertig, func() {
			q.zeit += quantenWFristOffen + 1
			if err := q.einreichen(quantenWFristTxArt, QuantenWAngaben{K: zweite.K}); err != nil {
				t.Fatal(err)
			}
			fragen(zweite, 1)
		})
		if a := w.anfrage(w.cs); a == nil || a.Index != 1 || a.Offen != 0 {
			t.Fatalf("Gegenprobe: kein neuer Versuch offen: %+v", a)
		}
	})
}
