package keeper

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Die Grenzen des Dienstes ab dem Stichtag (quanten_w_dienst_grenzen.go).

// dienstGrenzen: die Grenzen, die fuer d gerade gelten.
func dienstGrenzen(d *quantenWDienst) quantenWDienstGrenzen {
	return quantenWDienstGrenzenFuer(d.cs.quantenWJetzt().neuesFormat(d.jetzt()))
}

// Der Dienst ist nirgends enger als die Kette und haelt je Praeger nicht mehr.
func TestQuantenWDienstGrenzen_PassenZurKette(t *testing.T) {
	if g := quantenWDienstGrenzenFuer(false); g != (quantenWDienstGrenzen{tresor: 64, offen: 32, jePraeger: 4, grossJePraeger: 4, offenJePraeger: 4, nachweise: 64}) {
		t.Fatalf("vor dem Stichtag aendert sich nichts: %+v", g)
	}
	g, k := quantenWDienstGrenzenFuer(true), quantenWGrenzenFuer(true)
	if g != (quantenWDienstGrenzen{tresor: 2608, offen: 512, jePraeger: 32, grossJePraeger: 4, offenJePraeger: 4, nachweise: 2080}) {
		t.Fatalf("ab dem Stichtag: %+v", g)
	}
	if g.tresor < quantenWNotenHoechstens+k.token+g.offen || g.offen < k.best {
		t.Fatalf("der Tresor fasst nicht, was die Kette fasst: %+v, Kette %+v", g, k)
	}
	if g.jePraeger != quantenWJeMenschHoechstens || g.grossJePraeger != quantenWGrosseJeMensch {
		t.Fatalf("je Praeger andere Zahlen als je Mensch auf der Kette: %+v", g)
	}
	if quantenWSichtHoechstens < 4*g.tresor {
		t.Fatalf("Sichtungen %d fuer %d Eintraege", quantenWSichtHoechstens, g.tresor)
	}
}

// grenzenDienst: ein Dienst, dessen Tresor und Register der Test selbst fuellt.
type grenzenDienst struct {
	t   *testing.T
	d   *quantenWDienst
	reg *quantenWRegister
	nr  int
}

func neuerGrenzenDienst(t *testing.T) *grenzenDienst {
	wurzelJeEintragAb(t, 1)
	d := neueQwDienste(t, 200).d[0]
	return &grenzenDienst{t: t, d: d, reg: neuesQuantenWRegister()}
}

const (
	gdOffen = iota
	gdLebt
	gdBeendet
)

// dazu: zahl Eintraege von wem in diesem Zustand.
func (g *grenzenDienst) dazu(zahl int, wem, art string, n, zustand int) []string {
	var ks []string
	for i := 0; i < zahl; i++ {
		g.nr++
		k := fmt.Sprintf("%064x", g.nr)
		g.d.eintraege[k] = &quantenWTresorKopf{K: k, N: n, Praeger: wem, Art: art}
		switch {
		case zustand == gdBeendet:
			g.reg.Tote.setze(k, quantenWTot{Zeit: 1})
		case zustand == gdLebt && art == "s":
			g.reg.Token.setze(k, &quantenWSEintrag{})
		case zustand == gdLebt:
			g.reg.Noten.setze(k, &quantenWEintrag{})
		}
		ks = append(ks, k)
	}
	return ks
}

// platz: Nimmt der Dienst noch einen Eintrag an? fehler = Teil der Absage, "" = ja.
func (g *grenzenDienst) platz(was, wem, art string, n int, fehler string) {
	g.t.Helper()
	err := g.d.platzLocked(g.reg, wem, "m-"+wem, art, n)
	if fehler == "" && err != nil {
		g.t.Fatalf("%s: abgewiesen: %v", was, err)
	}
	if fehler != "" && (err == nil || !strings.Contains(err.Error(), fehler)) {
		g.t.Fatalf("%s: %v, erwartet %q", was, err, fehler)
	}
}

const gdVoll = "zu viele Plaetze dieses Praegers"

// Missbrauch: Ein Ausgeber fuellt den Tresor, mit lebenden kleinen Token, mit
// grossen Eintraegen oder mit Auftraegen, die er nie ausgibt.
func TestQuantenWDienstGrenzen_JePraeger(t *testing.T) {
	const klein, gross = quantenSStellenHoechstens, quantenSStellenHoechstens + 1

	g := neuerGrenzenDienst(t)
	ks := g.dazu(31, "anna", "s", klein, gdLebt)
	g.platz("der 32. Platz", "anna", "s", klein, "")
	ks = append(ks, g.dazu(1, "anna", "s", klein, gdLebt)...)
	g.platz("der 33. Platz", "anna", "s", klein, gdVoll)
	g.platz("ein anderer Ausgeber", "bert", "s", klein, "")
	g.reg.Token.loesche(ks[0])
	g.reg.Tote.setze(ks[0], quantenWTot{Zeit: 1})
	g.platz("nach dem Ende eines Tokens", "anna", "s", klein, "")

	// Noch nicht ausgegeben: hoechstens vier zugleich, auch wenn sonst Platz ist.
	g = neuerGrenzenDienst(t)
	g.dazu(3, "anna", "s", klein, gdOffen)
	g.dazu(20, "anna", "s", klein, gdLebt)
	g.dazu(5, "anna", "s", klein, gdBeendet)
	g.platz("der vierte offene", "anna", "s", klein, "")
	g.dazu(1, "anna", "s", klein, gdOffen)
	g.platz("der fuenfte offene", "anna", "s", klein, gdVoll)

	// Grosse: vier zugleich, W-Noten zaehlen dazu; kleine gehen weiter.
	g = neuerGrenzenDienst(t)
	g.dazu(2, "anna", "", 200, gdLebt)
	g.dazu(1, "anna", "s", gross, gdLebt)
	g.platz("die dritte Note", "anna", "", 200, "")
	g.dazu(1, "anna", "", 200, gdOffen)
	g.platz("der fuenfte grosse: Note", "anna", "", 200, gdVoll)
	g.platz("der fuenfte grosse: Token", "anna", "s", gross, gdVoll)
	g.platz("ein kleiner daneben", "anna", "s", klein, "")
	g.platz("eine Note eines anderen", "bert", "", 200, "")
}

// Missbrauch: Ein Mensch fuellt die offenen Plaetze ueber mehrere Adressen, die
// eigene Wallet, eine Signieradresse und die Wallet vor dem Umzug.
func TestQuantenWDienstGrenzen_JeMensch(t *testing.T) {
	const n = quantenSStellenHoechstens
	fuellen := func(t *testing.T, menschen ...string) *grenzenDienst {
		g := neuerGrenzenDienst(t)
		for i, wem := range []string{"wallet", "signier", "alte wallet", "wallet"} {
			for _, k := range g.dazu(1, wem, "s", n, gdOffen) {
				g.d.eintraege[k].Mensch = menschen[i%len(menschen)]
			}
		}
		return g
	}
	platz := func(g *grenzenDienst, was, wem, mensch string, frei bool) {
		t.Helper()
		if err := g.d.platzLocked(g.reg, wem, mensch, "s", n); (err == nil) != frei {
			t.Fatalf("%s: %v", was, err)
		}
	}
	g := fuellen(t, "anna")
	platz(g, "vier offene ueber drei Adressen", "neue wallet", "anna", false)
	platz(g, "ein anderer Mensch", "bert", "bert", true)
	platz(g, "ohne Namen", "bert", "", false)
	platz(g, "ein anderer Mensch an Annas frueherer Adresse", "alte wallet", "bert", true)
	voll := neuerGrenzenDienst(t)
	for _, k := range voll.dazu(4, "alte wallet", "s", n, gdOffen) {
		voll.d.eintraege[k].Mensch = "anna"
	}
	platz(voll, "Anna an einer neuen Adresse", "neue wallet", "anna", false)
	platz(voll, "ein anderer Mensch an einer Adresse, die Anna gefuellt hat", "alte wallet", "bert", true)
	g.reg.Token.setze(fmt.Sprintf("%064x", 1), &quantenWSEintrag{})
	platz(g, "einer ist ausgegeben", "neue wallet", "anna", true)

	// Eintraege von frueher nennen keinen Menschen: Sie zaehlen fuer ihre Adresse.
	g = fuellen(t, "")
	platz(g, "zwei von frueher", "wallet", "anna", true)
	g.dazu(2, "wallet", "s", n, gdOffen)
	platz(g, "vier von frueher", "wallet", "anna", false)
	platz(g, "andere Adresse", "neue wallet", "anna", true)

	// Vor dem Stichtag zaehlt jede Adresse fuer sich, wie bisher.
	g = fuellen(t, "anna")
	wurzelJeEintragAb(t, math.MaxInt64)
	platz(g, "vor dem Stichtag", "neue wallet", "anna", true)
	platz(g, "vor dem Stichtag, zwei an derselben Adresse", "wallet", "anna", true)
	g.dazu(2, "wallet", "s", n, gdOffen)
	platz(g, "vor dem Stichtag, vier an derselben Adresse", "wallet", "anna", false)
}

// Jeder Eintrag merkt sich den Menschen, wie ihn der Dienst selbst findet; ein
// Auftrag kann ihn nicht nennen. Die Tagesgrenze der Vormerkungen zaehlt ab dem
// Stichtag nach ihm. Ohne eindeutigen Menschen gibt es dann nichts mehr.
func TestQuantenWDienstGrenzen_MerktDenMenschen(t *testing.T) {
	alt := quantenWPraegerTauglich
	defer func() { quantenWPraegerTauglich = alt }()
	mensch, ab := "anna", int64(0)
	quantenWPraegerTauglich = func(_ *ChainState, _ string, neu bool) (string, error) {
		if neu != (ab == 1) {
			t.Errorf("gefragt mit neu = %v, Stichtag %d", neu, ab)
		}
		return mensch, nil
	}
	for _, ab = range []int64{math.MaxInt64, 1} {
		t.Run(fmt.Sprint("ab ", ab), func(t *testing.T) {
			a, mv := qsvWelt(t)
			wurzelJeEintragAb(t, ab)
			neu := ab == 1
			mensch = "anna"
			q := a.auftragAbschnitt(1)
			q.mensch = "vom Auftrag"
			if b, err := json.Marshal(q); err != nil || strings.Contains(string(b), "vom Auftrag") {
				t.Fatalf("der Auftrag nennt einen Menschen: %v", err)
			}
			if _, err := a.d[0].abschnittPraeparieren(q); err != nil {
				t.Fatal(err)
			}
			e, kopf, err := a.d[0].laden(a.K)
			if err != nil || e.Mensch != "anna" || kopf.Mensch != "anna" {
				t.Fatalf("gemerkt: %+v, %v", kopf, err)
			}
			if _, err := a.d[1].vormerken(a.vormerkung(2, a.basenVon(2))); err != nil {
				t.Fatal(err)
			}
			wer := a.w.praeger
			if neu {
				wer = "anna"
			}
			if len(mv.vormerkJe) != 1 || mv.vormerkJe[wer] != 1 {
				t.Fatalf("gezaehlt fuer %v, erwartet %q", mv.vormerkJe, wer)
			}
			// Missbrauch: Der Auftrag kam vor dem Stichtag an, noch ohne Namen, und
			// steht erst danach an der Grenze: Er zaehlte sonst fuer niemanden.
			mensch = ""
			if _, err := a.d[2].abschnittPraeparieren(a.auftragAbschnitt(3)); (err != nil) != neu || (neu && !errors.Is(err, errQuantenWStichtag)) {
				t.Fatalf("Abschnitt ohne Namen: %v", err)
			}
			if a.mess[2].aufruf.Load() != 0 && neu {
				t.Fatal("trotzdem gemessen")
			}
			if _, err := a.d[1].vormerken(a.vormerkung(2, a.basenVon(2))); (err != nil) != neu || (neu && !errors.Is(err, errQuantenWStichtag)) {
				t.Fatalf("Vormerkung ohne Namen: %v", err)
			}
			if _, da := mv.vormerkJe[""]; da {
				t.Fatal("fuer niemanden gezaehlt")
			}
		})
	}
}

// Missbrauch: Vier offene Auftraege von einer anderen Adresse desselben Menschen,
// und an jedem Eingang des Dienstes kommt keiner dazu, auch keine Messung.
func TestQuantenWDienstGrenzen_JeMenschAnJedemEingang(t *testing.T) {
	alt := quantenWPraegerTauglich
	defer func() { quantenWPraegerTauglich = alt }()
	quantenWPraegerTauglich = func(*ChainState, string, bool) (string, error) { return "anna", nil }
	wurzelJeEintragAb(t, 1)
	fuellen := func(d *quantenWDienst, zahl int) {
		for i := 0; i < zahl; i++ {
			k := fmt.Sprintf("%064x", 9000+i)
			d.eintraege[k] = &quantenWTresorKopf{K: k, N: 200, Art: "s", Praeger: "andere adresse", Mensch: "anna"}
		}
	}

	a := neueQsaWelt(t, 140)
	d := a.d[0]
	fuellen(d, 4)
	vorher := a.mess[0].aufruf.Load()
	if _, err := d.abschnittPraeparieren(a.auftragAbschnitt(1)); err == nil || !strings.Contains(err.Error(), gdVoll) {
		t.Fatalf("Abschnitt: %v", err)
	}
	if a.mess[0].aufruf.Load() != vorher {
		t.Fatal("trotzdem gemessen")
	}
	e := &quantenWTresorEintrag{K: a.K, N: a.n, Praeger: a.w.praeger, Mensch: "anna", Art: "s", Wartend: true}
	if err := d.abschnittAblegen(e, []byte("x")); err == nil || !strings.Contains(err.Error(), gdVoll) {
		t.Fatalf("Ablegen: %v", err)
	}

	q := neueQwDienste(t, 200)
	d = q.d[0]
	fuellen(d, 3)
	r := q.anfrageBestaetigen(1)
	if _, _, err := d.bestaetigen(q.auftrag(r, q.w.praeger)); err != nil {
		t.Fatalf("der vierte: %v", err)
	}
	if m := d.eintraege[r.K].Mensch; m != "anna" {
		t.Fatalf("gemerkt: %q", m)
	}
	r.K = fmt.Sprintf("%064x", 8000)
	if _, _, err := d.bestaetigen(q.auftrag(r, q.w.anna)); err == nil || !strings.Contains(err.Error(), gdVoll) {
		t.Fatalf("der fuenfte: %v", err)
	}
}

// Kann der Dienst Konto, Register oder Nullifier gerade nicht lesen, sagt er 503
// (noch einmal), nicht 409 (nein), an allen drei Eingaengen. Angenommen, gemessen
// oder abgelegt wird in beiden Faellen nichts.
func TestQuantenWDienst_StandUnlesbar_HTTP(t *testing.T) {
	alt := quantenWPraegerTauglich
	defer func() { quantenWPraegerTauglich = alt }()
	var stand error
	quantenWPraegerTauglich = func(cs *ChainState, wallet string, neu bool) (string, error) {
		if stand != nil {
			return "", stand
		}
		return alt(cs, wallet, neu)
	}
	a, mv := qsvWelt(t)
	b := neueQwDienste(t, 200)
	r := b.anfrageBestaetigen(1)
	fragen := tresorHTTP(t, a.w.cs, a.d[0], a.K, map[string]any{"abschnitt": a.auftragAbschnitt(1)})
	vormerkung, err := json.Marshal(a.vormerkung(2, a.basenVon(2)))
	if err != nil {
		t.Fatal(err)
	}
	fragen["vormerken"] = func(context.Context) *httptest.ResponseRecorder {
		defer a.w.cs.quantenWDienstZeiger.Store(a.w.cs.quantenWDienstZeiger.Swap(a.d[1]))
		rec := httptest.NewRecorder()
		(&APIServer{state: a.w.cs}).handleQuantenSVormerken(rec, httptest.NewRequest(http.MethodPost, "/x", strings.NewReader(string(vormerkung))))
		return rec
	}
	fragen["bestaetigen"] = tresorHTTP(t, b.w.cs, b.d[0], r.K, map[string]any{"bestaetigen": b.auftrag(r, b.w.praeger)})["bestaetigen"]
	for _, name := range []string{"abschnitt", "vormerken", "bestaetigen"} {
		for _, f := range []struct {
			stand error
			code  int
		}{{errQuantenWStand, http.StatusServiceUnavailable}, {errQuantenWStichtag, http.StatusServiceUnavailable}, {quantenWFehler("kein Mensch"), http.StatusConflict}, {nil, http.StatusOK}} {
			stand = f.stand
			vorher := a.mess[0].aufruf.Load()
			rec := fragen[name](context.Background())
			if rec.Code != f.code {
				t.Fatalf("%s bei %v: %d %s, erwartet %d", name, f.stand, rec.Code, rec.Body, f.code)
			}
			if f.stand == nil {
				continue
			}
			basen, sonst := qsvVormerkungen(t, mv)
			if name == "vormerken" && len(basen)+len(sonst) != 0 {
				t.Fatalf("vorgemerkt bei %v: %v %v", f.stand, basen, sonst)
			}
			if a.mess[0].aufruf.Load() != vorher || (name == "abschnitt" && len(a.d[0].eintraege) != 0) || (name == "bestaetigen" && len(b.d[0].eintraege) != 0) {
				t.Fatalf("%s bei %v: trotzdem gemessen oder abgelegt", name, f.stand)
			}
		}
	}
}

// Missbrauch: Viele Ausgeber zusammen fuellen den Tresor oder die offenen Plaetze.
func TestQuantenWDienstGrenzen_Gesamt(t *testing.T) {
	g := neuerGrenzenDienst(t)
	for i := 0; i < 511; i++ {
		g.dazu(1, fmt.Sprintf("p%d", i), "s", 1104, gdOffen)
	}
	g.dazu(1000, "viele", "s", 1104, gdLebt)
	g.platz("der letzte offene", "anna", "s", 1104, "")
	ks := g.dazu(1, "noch einer", "s", 1104, gdOffen)
	g.platz("alle offenen Plaetze belegt", "anna", "s", 1104, "zu viele offene Auftraege")
	g.reg.Token.setze(ks[0], &quantenWSEintrag{}) // ausgegeben: kein offener mehr
	g.platz("nach einer Ausgabe", "anna", "s", 1104, "")

	g = neuerGrenzenDienst(t)
	g.dazu(2607, "viele", "s", 1104, gdLebt)
	g.platz("der letzte im Tresor", "anna", "s", 1104, "")
	g.dazu(1, "viele", "s", 1104, gdLebt)
	g.platz("Tresor voll", "anna", "s", 1104, "Tresor voll")
}

// Ab dem Stichtag gibt die Kette keinen Token mit mehr als 4.096 Stellen aus. Der
// Dienst weist ihn ab, bevor er misst, vormerkt oder bestaetigt.
func TestQuantenWDienstGrenzen_ZuVieleStellen(t *testing.T) {
	const zuViele = "hoechstens 4096"
	abgewiesen := func(err error) bool { return err != nil && strings.Contains(err.Error(), zuViele) }
	for _, f := range []struct {
		ab  int64
		n   int
		weg bool
	}{{math.MaxInt64, 4098, false}, {1, 4096, false}, {1, 4098, true}} {
		t.Run(fmt.Sprintf("ab %d, n %d", f.ab, f.n), func(t *testing.T) {
			a, mv := qsvWelt(t)
			wurzelJeEintragAb(t, f.ab)
			a.n = f.n
			for len(a.y) < f.n {
				a.y = append(a.y, len(a.y)&1)
			}
			vorher := a.mess[0].aufruf.Load()
			_, err := a.d[0].abschnittPraeparieren(a.auftragAbschnitt(1))
			if abgewiesen(err) != f.weg || (!f.weg && err != nil) {
				t.Fatalf("Auftrag fuer einen Abschnitt: %v", err)
			}
			if gemessen := a.mess[0].aufruf.Load() != vorher; gemessen == f.weg {
				t.Fatalf("gemessen: %v", gemessen)
			}
			_, err = a.d[1].vormerken(a.vormerkung(2, a.basenVon(2)))
			if abgewiesen(err) != f.weg || (!f.weg && err != nil) {
				t.Fatalf("Vormerkung: %v", err)
			}
			if da, _ := qsvVormerkungen(t, mv); (len(da) == 0) != f.weg {
				t.Fatalf("Vormerkungen: %v", da)
			}
			// Bestaetigen: Ohne Unterschrift endet jeder Auftrag, die Stellen
			// zaehlen vorher.
			_, _, err = a.d[2].bestaetigen(QuantenWBestaetigenAnfrage{Art: "s", K: strings.Repeat("a", 64), N: f.n, T: 3, Tol: qsTol, X: 3, Validatoren: a.w.val,
				Proben: []string{strings.Repeat("b", 64), strings.Repeat("c", 64)}, Zeit: a.zeit, Praeger: a.w.praeger})
			if abgewiesen(err) != f.weg || err == nil {
				t.Fatalf("Bestaetigen: %v", err)
			}
			// Einen Abschnitt, der schon vor dem Stichtag praepariert war, ebenso.
			_, _, err = a.d[2].bestaetigen(QuantenWBestaetigenAnfrage{Art: "s", K: strings.Repeat("a", 64), N: f.n, Buendel: []string{""}})
			if abgewiesen(err) != f.weg || err == nil {
				t.Fatalf("Abschnitt bestaetigen: %v", err)
			}
		})
	}
}

// Viele Token enden kurz nacheinander: Ab dem Stichtag bleiben mehr Nachweise,
// solange sie zusammen nicht zu viele Werte haben. 64 bleiben immer.
func TestQuantenWDienstGrenzen_Nachweise(t *testing.T) {
	const alle, max = 2080, 1 << 19
	for _, f := range []struct {
		was                 string
		ab                  int64
		zahl, werte, bleibt int
	}{
		{"vor dem Stichtag", math.MaxInt64, 100, 1, 64},
		{"viele kleine", 1, alle + 20, 1, alle},
		{"die Werte genau an der Grenze", 1, 128, max / 128, 128},
		{"einer mehr", 1, 129, max / 128, 128},
		{"64 bleiben, wie gross sie auch sind", 1, 70, max, 64},
	} {
		t.Run(f.was, func(t *testing.T) {
			wurzelJeEintragAb(t, f.ab)
			d := neueQwDienste(t, 200).d[0]
			for i := 0; i < f.zahl; i++ {
				for range 2 { // derselbe noch einmal: zaehlt nicht doppelt
					d.nachweisMerken(&QuantenSNachweis{K: fmt.Sprint(i), Werte: make([]string, f.werte)})
				}
			}
			if len(d.nachweise) != f.bleibt || len(d.nachweisReihe) != f.bleibt || d.nachweisWerte != f.bleibt*f.werte {
				t.Fatalf("%d Nachweise, %d in der Reihe, %d Werte; erwartet %d", len(d.nachweise), len(d.nachweisReihe), d.nachweisWerte, f.bleibt)
			}
			for i := f.zahl - f.bleibt; i < f.zahl; i++ {
				if d.nachweise[fmt.Sprint(i)] == nil {
					t.Fatalf("der neuere Nachweis %d fehlt", i)
				}
			}
		})
	}
}

// token_max: Die App vergleicht damit, ob noch ein Platz frei ist.
func TestQuantenWStand_TokenMax(t *testing.T) {
	w := neueQsWelt(t, 128, 80)
	jetzt := time.Now().Unix()
	for _, f := range []struct {
		ab  int64
		max int
	}{{math.MaxInt64, 16}, {jetzt + 1, 16}, {jetzt, 2048}} {
		wurzelJeEintragAb(t, f.ab)
		if a := standRechnen(t, w.cs, time.Unix(jetzt, 0)); a.TokenMax != f.max {
			t.Fatalf("ab %d: token_max %d, erwartet %d", f.ab, a.TokenMax, f.max)
		}
	}
	rec := httptest.NewRecorder()
	(&APIServer{state: w.cs}).handleQuantenWStand(rec, httptest.NewRequest(http.MethodGet, "/api/quanten-w/stand", nil))
	if !strings.Contains(rec.Body.String(), `"token_max":2048`) {
		t.Fatalf("Antwort ohne token_max: %s", rec.Body.String())
	}
}
