package keeper

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// Was nach den Regeln in das Register kommt, muss ein Knoten nach dem naechsten
// Start wieder lesen koennen. Hier geht es um die Buchzeiten: Jede liegt nahe an
// ihrem Block (quantenWBuchZeit), aber eine spaetere Transaktion darf die
// fruehere Buchzeit tragen. Dass jeder andere Test dieses Pakets nur lesbare
// Register setzt, prueft die Probe in quanten_w_wurzel_test.go.

// qwRueckwaertsGebucht: Anfrage, Zufall und Antwort tragen je eine fruehere
// Buchzeit als die Transaktion davor, die Bloecke gehen vorwaerts. Beide Knoten
// nehmen das an. nach laeuft nach jeder Transaktion mit rueckwaerts gebuchter
// Zeit.
func qwRueckwaertsGebucht(t *testing.T, nach func(wann string, w *qwWelt)) *qwWelt {
	t.Helper()
	w := neueQwWelt(t, 200)
	z := qwT0
	block := z + 100
	w.annehmenIm(w.praegenTx(z, 10_000_000), z+40, block)
	w.annehmenIm(w.anfrageTx(w.anna, 0, 16, "", z+10), z+30, block+6)
	w.annehmenIm(w.zufallTx(0, 0, 1, 2, 3, 4), z+20, block+12)
	a := w.anfrage(w.cs)
	if a.Basen == nil || a.Gezogen >= a.Zeit {
		t.Fatalf("Vorbedingung: Zufall %d nicht vor der Anfrage %d", a.Gezogen, a.Zeit)
	}
	nach("Zufall vor der Anfrage gebucht", w)
	w.annehmenIm(w.antwortTx(w.anna, 0, w.p.ehrlich(a.Stellen, a.Basen)), z+11, block+18)
	if b := w.anfrage(w.cs); b.Antwort == nil || b.AntwortZeit >= b.Gezogen {
		t.Fatalf("Vorbedingung: Antwort %d nicht vor dem Zufall %d", b.AntwortZeit, b.Gezogen)
	}
	nach("Antwort vor dem Zufall gebucht", w)
	return w
}

func TestQuantenWLesbar_BuchzeitenRueckwaerts(t *testing.T) {
	w := qwRueckwaertsGebucht(t, func(wann string, w *qwWelt) {
		for _, cs := range []*ChainState{w.cs, w.nach} {
			if err := quantenWLesbar(cs.quantenWJetzt()); err != nil {
				t.Fatalf("%s: %v", wann, err)
			}
		}
	})
	// Ein Knoten rechnet mit dem gelesenen Stand weiter wie der andere mit dem
	// geschriebenen: Die Pruefung laeuft auf beiden gleich zu Ende.
	g, err := quantenWRegisterLesen(w.nach.quantenWJetzt().kodiert())
	if err != nil {
		t.Fatal(err)
	}
	if err := qwtSetzen(t, w.nach, context.Background(), g); err != nil {
		t.Fatal(err)
	}
	w.annehmenIm(w.offenTx(0, w.anfrage(w.cs).Stellen), qwT0+12, qwT0+130)
	if w.anfrage(w.cs) != nil || w.anfrage(w.nach) != nil {
		t.Fatal("Pruefung nicht abgeschlossen")
	}
}

// Dasselbe mit echter Datenbank: Der Knoten startet mit diesem Stand neu.
func TestQuantenWLesbar_Neustart_RealDB(t *testing.T) {
	reg := qwRueckwaertsGebucht(t, func(string, *qwWelt) {}).cs.quantenWJetzt()
	truncateDistTestTables(t)
	cs := testKnoten(t, "unused-quanten-w-lesbar-realdb-test.json")
	if !cs.useDB {
		t.Fatal("erwartet eine echte PostgreSQL-Verbindung")
	}
	if err := qwtSetzen(t, cs, context.Background(), reg); err != nil {
		t.Fatal(err)
	}
	neu := testKnoten(t, "unused-quanten-w-lesbar-realdb-test-2.json")
	if !neu.useDB || neu.quantenWJetzt().kodiert() != reg.kodiert() || neu.quantenWWurzel() != cs.quantenWWurzel() {
		t.Fatal("nach dem Neustart ein anderer Stand")
	}
}

// Wer sich abmeldet, traegt vielleicht eine fruehere Buchzeit als bei der
// Meldung: angenommen, also auch lesbar.
func TestQuantenWLesbar_AbmeldungFrueherGebucht(t *testing.T) {
	w := neuePraepWelt(t)
	z := qwT0
	w.annehmenIm(praepTx(t, quantenSPraepMeldenTxArt, w.anna, w.keys[w.anna], z), z+30, z+60)
	w.annehmenIm(praepTx(t, quantenSPraepAbmeldenTxArt, w.anna, w.keys[w.anna], z+5), z+10, z+66)
	if e := w.praep(w.anna); e.Abgemeldet == 0 || e.Abgemeldet >= e.Gemeldet {
		t.Fatalf("Vorbedingung: abgemeldet %d, gemeldet %d", e.Abgemeldet, e.Gemeldet)
	}
	if err := quantenWLesbar(w.nach.quantenWJetzt()); err != nil {
		t.Fatal(err)
	}
}

// Was nie entstehen kann, bleibt abgewiesen: gezogen oder beantwortet ohne
// Zeit, oder eine Zeit ohne Antwort.
func TestQuantenWLesbar_ZeitenUngueltig(t *testing.T) {
	w := neueQwWelt(t, 200)
	z := qwT0
	w.annehmen(w.praegenTx(z, 10_000_000), z+1)
	w.annehmen(w.anfrageTx(w.anna, 0, 16, "", z+10), z+11)
	offen := w.cs.quantenWJetzt().kodiert()
	w.annehmen(w.zufallTx(0, 0, 1, 2, 3, 4), z+20)
	gezogen := w.cs.quantenWJetzt().kodiert()
	a := w.anfrage(w.cs)
	w.annehmen(w.antwortTx(w.anna, 0, w.p.ehrlich(a.Stellen, a.Basen)), z+30)
	beantwortet := w.cs.quantenWJetzt().kodiert()

	r, err := quantenWRegisterLesen(beantwortet)
	if err != nil {
		t.Fatal(err)
	}
	mit := func(aendern func(a *quantenWAnfrage)) string {
		g, err := quantenWRegisterLesen(beantwortet)
		if err != nil {
			t.Fatal(err)
		}
		aendern(g.Noten.hole(w.p.K).note.Anfrage)
		return g.kodiert()
	}
	if mit(func(*quantenWAnfrage) {}) != r.kodiert() {
		t.Fatal("Vorbedingung: unveraendert anders kodiert")
	}
	for name, roh := range map[string]string{
		"ohne Zeit gezogen":        mit(func(a *quantenWAnfrage) { a.Gezogen = 0 }),
		"negativ gezogen":          mit(func(a *quantenWAnfrage) { a.Gezogen = -1 }),
		"ohne Zeit beantwortet":    mit(func(a *quantenWAnfrage) { a.AntwortZeit = 0 }),
		"negativ beantwortet":      mit(func(a *quantenWAnfrage) { a.AntwortZeit = -1 }),
		"ohne Zeit angefragt":      mit(func(a *quantenWAnfrage) { a.Zeit = 0 }),
		"Antwortzeit ohne Antwort": mit(func(a *quantenWAnfrage) { a.Antwort, a.Offen = nil, 0 }),
		"Antwort ohne Zufall":      mit(func(a *quantenWAnfrage) { a.Stellen, a.Basen, a.Gezogen = nil, nil, 0 }),
	} {
		if roh == beantwortet || roh == gezogen || roh == offen {
			t.Fatalf("%s: nichts geaendert", name)
		}
		if _, err := quantenWRegisterLesen(roh); err == nil || !strings.Contains(err.Error(), "offene Anfrage") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// Ein Los bleibt ohne toten Eintrag stehen, solange ein Nachweis dazu besteht
// (quantenWToteAufraeumen), und die Ausgabe zaehlt die Lose nicht. Sind alle
// Plaetze der Pfaender mit solchen Nachweisen belegt, geht eine Ausgabe nach
// den Regeln durch -- ihr Los kommt dazu, und das Register bleibt lesbar.
func TestQuantenWLesbar_LoseNebenNachweisen(t *testing.T) {
	v, _ := neueFwWelt(t, true)
	muster := v.cs.quantenWJetzt()
	n, pfand, los := muster.Nachweis.hole(v.p.K), muster.IPfand.hole(v.p.K), muster.Lose.hole(v.p.K)
	if n == nil || pfand.Ende == 0 || len(los) == 0 {
		t.Fatalf("Vorbedingung: Nachweis %v, Pfand %+v, Los %v", n, pfand, los)
	}
	w := neueBWelt(t)
	voll := quantenWGrenzenFuer(false).ipfand()
	w.fwSetzen(func(r *quantenWRegister) {
		for i := 0; i < voll; i++ {
			k := fmt.Sprintf("%064x", i+1)
			form := n.Token
			form.K, form.Mensch = k, ""
			r.Nachweis.setze(k, &quantenSNachweis{Token: form, An: n.An, Ende: n.Ende})
			r.IPfand.setze(k, pfand)
			r.Lose.setze(k, los)
		}
	})
	gelost := slices.Clone(w.bestelltUndGelost())
	w.annehmen(w.ausgabeMit(gelost, w.z+900), w.z+900)
	for _, cs := range []*ChainState{w.cs, w.nach} {
		reg := cs.quantenWJetzt()
		if reg.Lose.zahl() != voll+1 || !slices.Equal(reg.Lose.hole(w.p.K), gelost) {
			t.Fatalf("%d Lose", reg.Lose.zahl())
		}
		if err := quantenWLesbar(reg); err != nil {
			t.Fatal(err)
		}
	}
}

// Jede Grenze zugleich voll: lebende Token, tote Eintraege und Nachweise ohne
// toten Eintrag, jeder mit Los. So viele Lose muss das Lesen zulassen. Mit
// Wurzel je Eintrag teilen sich Token und Nachweise die Plaetze.
func TestQuantenWLesbar_LoseHoechstens(t *testing.T) {
	wurzelJeEintragAb(t, 1)
	v, _ := neueFwWelt(t, true)
	muster := v.cs.quantenWJetzt()
	n, pfand := muster.Nachweis.hole(v.p.K), muster.IPfand.hole(v.p.K)
	n.Token.Mensch = "" // sonst gehoerten alle einem Menschen (quanten_w_mensch.go)
	leb, err := quantenWSTokenLesen(n.Token)
	if err != nil {
		t.Fatal(err)
	}
	for _, jeEintrag := range []bool{false, true} {
		reg := neuesQuantenWRegister()
		reg.JeEintrag = jeEintrag
		g := reg.grenzen()
		token, nachweise := g.token, g.ipfand()
		if jeEintrag {
			token, nachweise = quantenWPlaetzeKlein/2, quantenWPlaetzeKlein/2
		}
		nr := 0
		k := func() string { nr++; return fmt.Sprintf("%02x%062x", nr%256, nr) }
		for i := 0; i < token; i++ {
			x := k()
			reg.Token.setze(x, leb)
			reg.Lose.setze(x, muster.Lose.hole(v.p.K))
		}
		for i := 0; i < g.toteMax(); i++ {
			x := k()
			reg.Tote.setze(x, quantenWTot{Zeit: qwT0})
			reg.Lose.setze(x, muster.Lose.hole(v.p.K))
		}
		for i := 0; i < nachweise; i++ {
			x := k()
			form := n.Token
			form.K = x
			reg.Nachweis.setze(x, &quantenSNachweis{Token: form, An: n.An, Ende: n.Ende})
			reg.IPfand.setze(x, pfand)
			reg.Lose.setze(x, muster.Lose.hole(v.p.K))
		}
		// Kettenregel: Die Grenze der Pfaender gilt bei der Bindung. Sie waechst
		// nicht mit, wenn das Lesen mehr Lose zulaesst.
		if !jeEintrag && (g.ipfand() != 1072 || reg.Lose.zahl() != g.lose()) {
			t.Fatalf("Grenze der Pfaender %d, %d Lose, Grenze %d", g.ipfand(), reg.Lose.zahl(), g.lose())
		}
		if reg.Lose.zahl() > g.lose() {
			t.Fatalf("%d Lose, Grenze %d", reg.Lose.zahl(), g.lose())
		}
		if err := quantenWLesbar(reg); err != nil {
			t.Fatalf("Wurzel je Eintrag %v: %v", jeEintrag, err)
		}
	}
}
