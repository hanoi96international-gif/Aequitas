package keeper

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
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
}

// qsTaktAbstand: mehr, als der Rang eine Offenlegung nach hinten schiebt.
const qsTaktAbstand = 5 * quantenWStaffelWarten

func neueQsTaktWelt(t *testing.T, token int) *qsTaktWelt {
	t.Helper()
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
	for _, K := range w.ks {
		s := wellen[K]
		q.w.p, q.s = ps[K], s
		q.zeit += qsTaktAbstand
		q.w.annehmen(s.anmeldenTx(s.stelle[0], 0, s.probe[0], s.vorlage(0, q.w.keys[q.w.anna])), q.zeit)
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
	if len(w.d1.gescheitert) != 1 || w.d1.gescheitert[alt] != (quantenWMarke{ab: 0, zeit: w.zeit, nr: 1}) {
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
		if d.teilOffenlegen(context.Background(), K, d.eintrag(K), 0, 0, func() (int, bool) { return 0, true }, func(offen []QuantenWOffen) error { teil = offen; return errors.New("Status 409") }) == nil {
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
