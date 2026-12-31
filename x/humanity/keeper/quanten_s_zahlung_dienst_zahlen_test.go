package keeper

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

// Zahlen ueber den Dienst der Validatoren (quanten_s_zahlung_dienst.go): Stand,
// Offenlegung, Anteile und Einreichen gegen die echten Regeln der Kette.

const zahlBetrag = 2_500_000

// zahlVorgelegt: ausgegeben, und die Vorlage ueber zahlBetrag an laden steht seit
// a.qsDienste.zeit auf der Kette. x: die Ergebnisse, die sie bindet.
func zahlVorgelegt(t *testing.T, x func(gemessen string) string) (a *qsaWelt, laden string, q QuantenSOffenlegungAnfrage) {
	t.Helper()
	a, laden = zahlDienste(t, 140), zahlLaden(t)
	a.zahlAusgeben(t)
	y, xs := a.s.gemessen()
	if x != nil {
		xs = x(xs)
	}
	a.qsDienste.zeit = a.zeit + 100
	a.w.annehmen(a.s.vorlegenTx(laden, zahlBetrag, a.qsDienste.zeit, y, xs), a.qsDienste.zeit)
	return a, laden, QuantenSOffenlegungAnfrage{K: a.K, Y: y, X: xs, Salz: zahlSalz}
}

func (a *qsaWelt) token() *quantenWSEintrag { return a.w.cs.quantenWJetzt().Token.hole(a.K) }

// zustaendig: der Dienst mit dem Rang r fuer dieses K.
func (a *qsaWelt) zustaendig(t *testing.T, r int64) *quantenWDienst {
	for _, d := range a.d {
		if rang, ok := quantenWRang(a.K, d.eintrag(a.K), 0); ok && rang == r {
			return d
		}
	}
	t.Fatalf("kein Dienst mit Rang %d", r)
	return nil
}

func (a *qsaWelt) gezaehlt(was string) (n int64) {
	for _, d := range a.d {
		n += d.Zaehlerstand()[was]
	}
	return n
}

// Gutfall: Nichts vor der Endgueltigkeit der Vorlage. Danach gibt die Inhaberin
// einem Validator ihre Messung, und er zahlt: Betrag an den Laden, Rest zurueck.
func TestQuantenSZahlungDienst_Zahlen(t *testing.T) {
	a := zahlDienste(t, 140)
	a.zahlAusgeben(t)
	w, laden, d := a.w, zahlLaden(t), a.d[0]
	if _, err := d.zahlungStand(a.K); err == nil || !strings.Contains(err.Error(), "keine Vorlage") {
		t.Errorf("Stand ohne Vorlage: %v", err)
	}
	if _, err := d.anteile(a.K, 0, 0); err == nil {
		t.Error("Anteile ohne Vorlage")
	}
	a.hoehe.Store(10)
	a.final.Store(9)
	y, x := a.s.gemessen()
	a.qsDienste.zeit = a.zeit + 100
	w.annehmen(a.s.vorlegenTx(laden, zahlBetrag, a.qsDienste.zeit, y, x), a.qsDienste.zeit)
	q := QuantenSOffenlegungAnfrage{K: a.K, Y: y, X: x, Salz: zahlSalz}
	soll := QuantenSZahlungStand{K: a.K, Validator: d.adresse, Vorlage: a.token().token.Vorlage.Bindung}
	if st, err := d.zahlungStand(a.K); err != nil || st != soll {
		t.Errorf("Stand vor der Endgueltigkeit: %+v, %v", st, err)
	}
	if _, err := d.offenlegungAnnehmen(q); err == nil || !strings.Contains(err.Error(), "endgueltig") {
		t.Errorf("Offenlegung vor der Endgueltigkeit: %v", err)
	}
	for i, d := range a.d {
		if _, err := d.anteile(a.K, 0, 0); err == nil || !strings.Contains(err.Error(), "endgueltige") {
			t.Errorf("Validator %d: Anteile vor der Endgueltigkeit: %v", i+1, err)
		}
	}
	a.takt()
	a.final.Store(10)
	a.takt() // endgueltig, aber niemand hat die Messung
	if a.token() == nil || a.gezaehlt("eingereicht")+a.gezaehlt("abgewiesen")+a.gezaehlt("nachbar_abfragen") != 0 {
		t.Fatal("ohne Offenlegung eingereicht")
	}

	a.hoehe.Store(20)
	soll.Endgueltig, soll.Offengelegt = true, true
	for range 2 { // noch einmal schicken aendert nichts
		if st, err := d.offenlegungAnnehmen(q); err != nil || st != soll {
			t.Fatalf("Offenlegung: %+v, %v", st, err)
		}
	}
	vorher := w.stand(w.cs, w.praeger)
	a.qsDienste.zeit += 100 // auch als Letzter der Reihe
	a.takt()
	a.qsDienste.zeit += 100
	a.takt()
	if a.token() != nil || w.stand(w.cs, laden) != zahlBetrag || w.stand(w.cs, w.praeger) != vorher+zahlWert-zahlBetrag || w.stand(w.cs, quantenWTopfAddr) != 0 {
		t.Fatalf("nicht bezahlt: Laden %d, Rest %d", w.stand(w.cs, laden), w.stand(w.cs, w.praeger)-vorher)
	}
	if n := a.gezaehlt("eingereicht"); n != 1 {
		t.Errorf("%d Mal eingereicht", n)
	}
	// Bis die Zahlung endgueltig ist, haelt jeder Tresor seine Anteile.
	for i, d := range a.d {
		if d.eintrag(a.K) == nil {
			t.Errorf("Validator %d vergass den Eintrag vor der Endgueltigkeit", i+1)
		}
	}
	a.final.Store(20)
	a.takt()
	for i, d := range a.d {
		if d.eintrag(a.K) != nil || len(d.zahlungen) != 0 {
			t.Errorf("Validator %d haelt noch etwas", i+1)
		}
	}
}

// MISSBRAUCH: was ein Fremder oder ein Dieb als Offenlegung schickt.
func TestQuantenSZahlungDienst_OffenlegungMissbrauch(t *testing.T) {
	a, _, gut := zahlVorgelegt(t, nil)
	d := a.d[0]
	for name, f := range map[string]func(q *QuantenSOffenlegungAnfrage){
		"unbekanntes K":  func(q *QuantenSOffenlegungAnfrage) { q.K = strings.Repeat("12", 32) },
		"anderes y":      func(q *QuantenSOffenlegungAnfrage) { q.Y = umkehren(q.Y, 3) },
		"anderes x":      func(q *QuantenSOffenlegungAnfrage) { q.X = umkehren(q.X, 3) },
		"anderes Salz":   func(q *QuantenSOffenlegungAnfrage) { q.Salz = strings.Repeat("5b", 32) },
		"y zu kurz":      func(q *QuantenSOffenlegungAnfrage) { q.Y = q.Y[1:] },
		"x keine Bits":   func(q *QuantenSOffenlegungAnfrage) { q.X = "2" + q.X[1:] },
		"ohne Salz":      func(q *QuantenSOffenlegungAnfrage) { q.Salz = "" },
		"y und x vertau": func(q *QuantenSOffenlegungAnfrage) { q.X, q.Y = q.Y, q.X },
	} {
		q := gut
		f(&q)
		if _, err := d.offenlegungAnnehmen(q); !errors.Is(err, errQuantenW) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if len(d.zahlungen) != 0 {
		t.Fatal("eine abgewiesene Offenlegung ist gemerkt")
	}
	// Anteile gibt es nur im Ganzen.
	for _, f := range [][2]int{{1, 0}, {0, 1}, {0, 64}, {-1, 0}} {
		if _, err := d.anteile(a.K, f[0], f[1]); err == nil {
			t.Errorf("Anteile zu index %d, ab %d", f[0], f[1])
		}
	}
	// Ohne Eintrag im Tresor weiss dieser Dienst nichts, auch wenn der Token lebt.
	fremd, tok := a.d[1], *a.token().token
	if _, err := fremd.anteileZahlung(a.K, &tok, 0, 0); err != nil {
		t.Fatal(err)
	}
	laenger := tok
	laenger.N++
	if _, err := fremd.anteileZahlung(a.K, &laenger, 0, 0); err == nil {
		t.Error("Anteile, obwohl nicht zu jeder Stelle einer da ist")
	}
	fremd.vergessen(a.K)
	if _, err := fremd.anteileZahlung(a.K, &tok, 0, 0); !errors.Is(err, errQuantenW) {
		t.Errorf("Anteile ohne Eintrag: %v", err)
	}
	if _, err := fremd.offenlegungAnnehmen(gut); err == nil {
		t.Error("Offenlegung ohne Eintrag")
	}
	fremd.offenlegungMerken(a.token().token.Vorlage, gut) // vergessen, waehrend er sie annahm
	if len(fremd.zahlungen) != 0 {
		t.Error("eine Offenlegung ohne Eintrag ist gemerkt")
	}
	// Die bisherigen Token haben keine Vorlage und keine Zahlung.
	b := neueQsDienste(t, 128, 8)
	b.ausgeben(t)
	if _, err := b.d[0].zahlungStand(b.w.p.K); err == nil || !strings.Contains(err.Error(), "kein Token fuer Zahlungen") {
		t.Errorf("Stand zu einem bisherigen Token: %v", err)
	}
	if _, err := b.d[0].offenlegungAnnehmen(QuantenSOffenlegungAnfrage{K: b.w.p.K}); err == nil {
		t.Error("Offenlegung zu einem bisherigen Token")
	}
}

// MISSBRAUCH: Ein Validator liefert falsche Anteile. Zwei andere mit dem eigenen
// genuegen; luegen zu viele, wird nichts eingereicht, und spaeter geht es doch.
func TestQuantenSZahlungDienst_FalscheAnteile(t *testing.T) {
	a, laden, q := zahlVorgelegt(t, nil)
	d := a.zustaendig(t, 0)
	if _, err := d.offenlegungAnnehmen(q); err != nil {
		t.Fatal(err)
	}
	for x := 1; x <= len(a.w.val); x++ {
		a.falsch[x] = a.d[x-1] != d // alle anderen
	}
	a.takt()
	if a.token() == nil || a.gezaehlt("eingereicht")+a.gezaehlt("abgewiesen") != 0 || a.gezaehlt("nachbar_abfragen") != 1 {
		t.Fatal("mit falschen Anteilen eingereicht")
	}
	if o := d.offengelegt(a.K, a.token().token.Vorlage); o == nil || o.durchgefallen {
		t.Fatalf("falsche Anteile zaehlen als durchgefallen: %+v", o)
	}
	a.takt() // gleich danach fragt er nicht noch einmal
	if a.gezaehlt("nachbar_abfragen") != 1 {
		t.Error("ohne Pause noch einmal gefragt")
	}
	ehrlich := 0
	for x := 1; x <= len(a.w.val); x++ {
		if a.falsch[x] && ehrlich < 2 {
			a.falsch[x] = false
			ehrlich++
		}
	}
	a.qsDienste.zeit += quantenWStaffelWarten
	a.takt()
	if a.token() != nil || a.w.stand(a.w.cs, laden) != zahlBetrag {
		t.Fatal("mit genug ehrlichen Anteilen nicht bezahlt")
	}
}

// MISSBRAUCH: Anteile in falscher Form, die ein Validator schickt.
func TestQuantenSZahlungDienst_FormDerAnteile(t *testing.T) {
	a, _, _ := zahlVorgelegt(t, nil)
	tok := a.token().token
	var aus []QuantenWAnteilAusgabe
	for _, d := range a.d[:tok.T] {
		eins, err := d.anteile(a.K, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		aus = append(aus, eins)
	}
	wahl := []int{0, 1, 2}
	if werte, ok := quantenSZahlWerteSammeln(a.K, tok, aus, wahl); !ok || len(werte) != a.n*quantenSWertZeichen {
		t.Fatalf("richtige Anteile: %v", ok)
	}
	if _, ok := quantenSZahlWerteSammeln(a.K, tok, aus, wahl[:2]); ok {
		t.Error("weniger als die Schwelle: angenommen")
	}
	gut := aus[1].Y
	mit := func(h string) []string { y := slices.Clone(gut); y[3] = h; return y }
	for name, y := range map[string][]string{
		"keine":             nil,
		"einer zu wenig":    gut[1:],
		"einer zu viel":     append(slices.Clone(gut), "1"),
		"leer":              mit(""),
		"kein Hex":          mit("xy"),
		"grosse Buchstaben": mit("AB"),
		"Vorzeichen":        mit("-1"),
		"zu lang":           mit(strings.Repeat("1", quantenSWertZeichen+1)),
		"falsch":            mit("1"),
	} {
		aus[1].Y = y
		if _, ok := quantenSZahlWerteSammeln(a.K, tok, aus, wahl); ok {
			t.Errorf("%s: angenommen", name)
		}
	}
}

// Faellt die Messung durch, reicht der Dienst nichts ein, und die App erfaehrt es.
// So geht es auch einem Dieb, der ohne Messung vorlegt.
func TestQuantenSZahlungDienst_Durchgefallen(t *testing.T) {
	a, _, q := zahlVorgelegt(t, func(x string) string { return strings.Repeat("0", len(x)) })
	d := a.zustaendig(t, 0)
	if _, err := d.offenlegungAnnehmen(q); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		a.takt()
		a.qsDienste.zeit += quantenWStaffelWarten
	}
	st, err := d.offenlegungAnnehmen(q)
	if err != nil || !st.Offengelegt || !st.Durchgefallen {
		t.Errorf("Stand: %+v, %v", st, err)
	}
	if a.token() == nil || a.gezaehlt("eingereicht")+a.gezaehlt("abgewiesen") != 0 || a.gezaehlt("nachbar_abfragen") != 1 {
		t.Errorf("eingereicht %d, abgewiesen %d, gefragt %d", a.gezaehlt("eingereicht"), a.gezaehlt("abgewiesen"), a.gezaehlt("nachbar_abfragen"))
	}
}

// Haben mehrere die Offenlegung, reicht der erste der Reihe ein. Hat sie nur ein
// spaeterer, wartet er seine Zeit ab und reicht dann ein.
func TestQuantenSZahlungDienst_Reihe(t *testing.T) {
	a, laden, q := zahlVorgelegt(t, nil)
	d := a.zustaendig(t, 2)
	if _, err := d.offenlegungAnnehmen(q); err != nil {
		t.Fatal(err)
	}
	start := a.qsDienste.zeit
	for a.token() != nil && a.qsDienste.zeit < start+300 {
		a.takt()
		a.qsDienste.zeit += 5
	}
	if gewartet := a.qsDienste.zeit - 5 - start; a.w.stand(a.w.cs, laden) != zahlBetrag || gewartet != 2*quantenWStaffelWarten || d.Zaehlerstand()["eingereicht"] != 1 {
		t.Errorf("gewartet %d s, eingereicht %d", gewartet, d.Zaehlerstand()["eingereicht"])
	}

	b, laden, q := zahlVorgelegt(t, nil)
	for _, d := range b.d {
		if _, err := d.offenlegungAnnehmen(q); err != nil {
			t.Fatal(err)
		}
	}
	b.takt()
	if b.w.stand(b.w.cs, laden) != zahlBetrag || b.gezaehlt("eingereicht") != 1 || b.zustaendig(t, 0).Zaehlerstand()["eingereicht"] != 1 {
		t.Errorf("nicht der Zustaendige: %d eingereicht", b.gezaehlt("eingereicht"))
	}
}

// Kommt die Offenlegung nach der Frist, reicht der Dienst sie trotzdem ein: Der
// ganze Wert geht zurueck.
func TestQuantenSZahlungDienst_NachDerFrist(t *testing.T) {
	a, laden, q := zahlVorgelegt(t, nil)
	a.qsDienste.zeit += quantenWFristOffen + 1
	if _, err := a.zustaendig(t, 0).offenlegungAnnehmen(q); err != nil {
		t.Fatal(err)
	}
	vorher := a.w.stand(a.w.cs, a.w.praeger)
	a.takt()
	if a.token() != nil || a.w.stand(a.w.cs, laden) != 0 || a.w.stand(a.w.cs, a.w.praeger) != vorher+zahlWert {
		t.Errorf("Laden %d, zurueck %d", a.w.stand(a.w.cs, laden), a.w.stand(a.w.cs, a.w.praeger)-vorher)
	}
}

// Fallen Bloecke aus der Kette: Faellt die Zahlung heraus, reicht der Dienst sie
// noch einmal ein. Steht statt der Vorlage eine andere da, gibt er zu ihr nichts
// heraus, bis auch sie endgueltig ist, und legt fuer sie nichts Altes offen.
func TestQuantenSZahlungDienst_BlockFaelltHeraus(t *testing.T) {
	a, laden, q := zahlVorgelegt(t, nil)
	a.hoehe.Store(10)
	a.final.Store(10)
	d := a.zustaendig(t, 0)
	if _, err := d.offenlegungAnnehmen(q); err != nil {
		t.Fatal(err)
	}
	vorher := a.w.cs.quantenWReg.Load()
	var arten []string
	d.einreichen = func(art string, _ QuantenWAngaben) error { arten = append(arten, art); return nil }
	if a.takt(); !slices.Equal(arten, []string{quantenSBezahlenTxArt}) {
		t.Fatalf("eingereicht: %v", arten)
	}
	// Bezahlt, aber noch nicht endgueltig; dann ist die Zahlung wieder weg.
	a.hoehe.Store(20)
	bezahlt := a.w.cs.quantenWJetzt().kopie()
	bezahlt.toteMerken(a.K, pfNBert, a.zeit, a.qsDienste.zeit, quantenWUrteilEingeloest)
	bezahlt.Token.loesche(a.K)
	a.w.cs.quantenWReg.Store(neuerQuantenWStand(bezahlt, ""))
	a.takt()
	a.w.cs.quantenWReg.Store(vorher)
	a.qsDienste.zeit += quantenWStaffelWarten
	a.takt() // die Vorlage muss wieder endgueltig werden
	if len(arten) != 1 {
		t.Fatalf("zu frueh noch einmal: %v", arten)
	}
	a.final.Store(20)
	if a.takt(); len(arten) != 2 {
		t.Fatalf("nicht noch einmal eingereicht: %v", arten)
	}

	// Dieselbe Vorlage in einem anderen Block muss von vorn endgueltig werden:
	// Ihre Frist ist eine andere.
	reg := a.w.cs.quantenWJetzt().kopie()
	e := reg.Token.hole(a.K).tiefeKopie()
	v := *e.token.Vorlage
	v.Zeit++
	if quantenSVorlageSicht(a.K, &v) == quantenSVorlageSicht(a.K, e.token.Vorlage) {
		t.Error("die Sicht unterscheidet die Blockzeit nicht")
	}
	// Eine andere Vorlage desselben Schluessels.
	v.Zeit--
	v.An, v.Betrag = laden, v.Betrag+1
	v.Bindung = quantenSBindung(a.K, &v, q.Y, q.X, q.Salz)
	e.token.Vorlage = &v
	reg.Token.setze(a.K, e)
	a.w.cs.quantenWReg.Store(neuerQuantenWStand(reg, ""))
	a.hoehe.Store(30)
	if _, err := d.anteile(a.K, 0, 0); err == nil {
		t.Error("Anteile zu einer Vorlage, die noch nicht endgueltig ist")
	}
	if st, err := d.zahlungStand(a.K); err != nil || st.Endgueltig || st.Offengelegt || st.Vorlage != v.Bindung {
		t.Errorf("Stand der neuen Vorlage: %+v, %v", st, err)
	}
	a.qsDienste.zeit += quantenWStaffelWarten
	a.takt()
	a.final.Store(30)
	a.takt()
	if len(arten) != 2 {
		t.Errorf("mit der alten Offenlegung eingereicht: %v", arten)
	}
	if st, err := d.offenlegungAnnehmen(q); err != nil || !st.Offengelegt {
		t.Errorf("Offenlegung zur neuen Vorlage: %+v, %v", st, err)
	}
	if a.takt(); len(arten) != 3 {
		t.Errorf("die neue Offenlegung nicht eingereicht: %v", arten)
	}
}

// Die Folge im Takt: erst, was nichts offenzulegen hat, dann die aelteste Vorlage.
func TestQuantenSZahlungDienst_Folge(t *testing.T) {
	a, _, _ := zahlVorgelegt(t, nil)
	d := a.d[0]
	reg := a.w.cs.quantenWJetzt().kopie()
	muster := reg.Token.hole(a.K)
	kopf := *d.eintrag(a.K)
	kopf.Validatoren, kopf.X = kopf.Validatoren[:1], 1 // jeder Rang 0
	var ks []string
	d.zahlungen = map[string]*quantenSOffenlegung{}
	for i, alter := range []int64{10, 30, 20, 40} {
		K := strings.Repeat(string("abcd"[i]), 64)
		e := muster.tiefeKopie()
		v := *e.token.Vorlage
		v.Zeit = a.qsDienste.zeit - alter
		e.token.Vorlage = &v
		reg.Token.setze(K, e)
		d.eintraege[K] = &kopf
		if i < 3 { // zur letzten fehlt die Offenlegung
			d.zahlungen[K] = &quantenSOffenlegung{bindung: v.Bindung}
		}
		ks = append(ks, K)
	}
	delete(d.eintraege, a.K)
	if folge := d.reihenfolge(reg, a.qsDienste.zeit); !slices.Equal(folge, []string{ks[3], ks[1], ks[2], ks[0]}) {
		t.Errorf("Folge: %v", folge)
	}
}

// Der Endpunkt: schlafend 409, sonst Stand und Offenlegung, mit festen Grenzen.
func TestQuantenSZahlungDienst_Endpunkt(t *testing.T) {
	a, _, q := zahlVorgelegt(t, nil)
	d := a.d[0]
	a.w.cs.quantenWDienstZeiger.Store(d)
	api := &APIServer{state: a.w.cs}
	ruf := func(methode, pfad, koerper string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(methode, pfad, strings.NewReader(koerper))
		r.RemoteAddr = "198.51.100.78:4711" // eigener Absender: unten ist seine Grenze erreicht
		rec := httptest.NewRecorder()
		api.handleQuantenSZahlung(rec, r)
		return rec
	}
	gut := `{"k":"` + q.K + `","y":"` + q.Y + `","x":"` + q.X + `","salz":"` + q.Salz + `"}`
	pfad := "/api/quanten-w/validator/zahlung"
	for name, f := range map[string]struct {
		methode, pfad, koerper string
		code                   int
		darin                  string
	}{
		"Stand":             {http.MethodGet, pfad + "?k=" + a.K, "", 200, `"endgueltig":true,"offengelegt":false`},
		"ohne K":            {http.MethodGet, pfad, "", 400, ""},
		"unbekanntes K":     {http.MethodGet, pfad + "?k=" + strings.Repeat("12", 32), "", 409, ""},
		"kein JSON":         {http.MethodPost, pfad, "x", 400, ""},
		"fremdes Feld":      {http.MethodPost, pfad, strings.Replace(gut, `{`, `{"mehr":1,`, 1), 400, ""},
		"K nur im Pfad":     {http.MethodPost, pfad + "?k=" + a.K, `{"y":"1"}`, 400, ""},
		"zu gross":          {http.MethodPost, pfad, strings.Repeat(" ", quantenSOffenlegungKoerperMax) + gut, 400, ""},
		"falsches Salz":     {http.MethodPost, pfad, strings.Replace(gut, zahlSalz, strings.Repeat("5b", 32), 1), 409, "Bindung"},
		"andere Methode":    {http.MethodDelete, pfad + "?k=" + a.K, "", 405, ""},
		"Stand Grossbuchst": {http.MethodGet, pfad + "?k=" + strings.ToUpper(a.K), "", 400, ""},
	} {
		if rec := ruf(f.methode, f.pfad, f.koerper); rec.Code != f.code || !strings.Contains(rec.Body.String(), f.darin) {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
	if rec := ruf(http.MethodPost, pfad, gut); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"offengelegt":true`) {
		t.Errorf("Offenlegung: %d %s", rec.Code, rec.Body)
	}
	// Der groesste Token passt durch die Grenze.
	if n := len(gut) + 2*(quantenSZahlungStellen-a.n); n > quantenSOffenlegungKoerperMax {
		t.Errorf("Offenlegung mit %d Zeichen", n)
	}
	voll := 0
	for range burstQuantenWDienstJeIP + 1 {
		if ruf(http.MethodGet, pfad+"?k="+a.K, "").Code == http.StatusTooManyRequests {
			voll++
		}
	}
	if voll == 0 {
		t.Error("keine Grenze je Absender")
	}
	quantenSZahlungAbOverride.Store(0)
	if rec := ruf(http.MethodGet, pfad+"?k="+a.K, ""); rec.Code != 409 || !strings.Contains(rec.Body.String(), "not active") {
		t.Errorf("schlafend: %d %s", rec.Code, rec.Body)
	}
}
