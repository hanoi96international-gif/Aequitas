package keeper

import (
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
	err := g.d.platzLocked(g.reg, wem, art, n)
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
