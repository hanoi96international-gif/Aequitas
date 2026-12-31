package keeper

import (
	"context"
	"encoding/json"
	"math"
	"reflect"
	"strings"
	"testing"
)

// Token fuer Zahlungen (quanten_s_zahlung.go) gegen die echten Regeln, mit
// annehmendem und nachspielendem Knoten im Gleichschritt.

func zahlungAb(t *testing.T, ab int64) {
	alt := quantenSZahlungAbOverride.Swap(ab)
	t.Cleanup(func() { quantenSZahlungAbOverride.Store(alt) })
}

// zahlungWelt: ab beiden Stichtagen; der Ausgeber hat den Nullifier pfNBert.
func zahlungWelt(t *testing.T) *qsWelt {
	t.Helper()
	zahlungAb(t, 1)
	w := ablaufWelt(t)
	w.p.neuesK(quantenSZahlungK(w.praeger, zahlKZufall))
	return w
}

var zahlKZufall = strings.Repeat("6c", 32)

// neuesK: dieselben Werte und Anteile unter einem anderen K.
func (p *qwPraegung) neuesK(K string) {
	p.K = K
	for i, je := range p.anteile {
		var a []quantenWAnteil
		for x := 1; x <= p.t; x++ {
			a = append(a, quantenWAnteil{X: x, Y: je[x-1]})
		}
		p.blaetter[i] = quantenWPruefsumme(K, i, quantenWZusammensetzen(a))
	}
	p.wurzel = quantenWMerkleWurzel(p.blaetter)
}

// zahlungTx: die Ausgabe eines Tokens fuer Zahlungen, von allen unterschrieben.
// aendern greift vor den Unterschriften ein.
func (w *qsWelt) zahlungTx(aendern func(q *QuantenWAngaben)) Transaction {
	w.t.Helper()
	return w.zahlungTxUm(qwT0, aendern)
}

func (w *qsWelt) zahlungTxUm(zeit int64, aendern func(q *QuantenWAngaben)) Transaction {
	w.t.Helper()
	tx := w.ausgebenTx(zeit, 10_000_000)
	q := tx.QuantenW
	q.ProbeArt, q.Proben, q.Annahme, q.Inhaber, q.KZufall = quantenSProbeKeine, nil, nil, w.praeger, zahlKZufall
	if aendern != nil {
		aendern(q)
	}
	wurzel, ok := quantenWHex32(q.Wurzel)
	if !ok {
		w.t.Fatal("Wurzel")
	}
	for x := range q.Validatoren {
		q.Bestaetigungen[x] = personalSign(w.t, w.valKeys[x], quantenWSBestaetigungNachrichtArt(q.K, wurzel, q.N, q.T, q.Validatoren, x+1, [2][32]byte{}, zeit, q.Tol, q.ProbeArt, w.praeger))
	}
	q.WalletSig = personalSign(w.t, w.keys[w.praeger], quantenWSAusgabeNachrichtArt(w.praeger, q.K, q.N, q.T, q.Wurzel, q.Validatoren, q.Proben, q.Annahme, q.Inhaber, q.Deckung, zeit, q.Tol, q.ProbeArt))
	return tx
}

// Gutfall: Die Ausgabe legt den Wert in den Topf; das Register liest beide Knoten
// gleich zurueck. Nach der Laufzeit geht der Wert an den Menschen, der ausgab.
func TestQuantenSZahlung_AusgabeUndAblauf(t *testing.T) {
	w := zahlungWelt(t)
	vorher := w.stand(w.cs, w.praeger)
	tx := w.annehmen(w.zahlungTx(nil), qwT0+1)
	if tx.QuantenW.Anteile != 10_000_000 || w.stand(w.cs, quantenWTopfAddr) != 10_000_000 || w.stand(w.cs, w.praeger) != vorher-10_000_000 {
		t.Fatalf("Ausgabe: %+v", tx.QuantenW.gerechnet())
	}
	reg := w.cs.quantenWJetzt()
	e := reg.Token.hole(w.p.K)
	if e == nil || !e.token.zahlung() || e.Mensch != pfNBert || e.Stellen != [2]string{} || e.token.D != "" || e.token.C != -1 {
		t.Fatalf("Token im Register: %+v", e)
	}
	kodiert := reg.kodiert()
	if !strings.Contains(kodiert, `"proben":["",""]`) || !strings.Contains(kodiert, `"stellen":["",""]`) || !strings.Contains(kodiert, `"probe_art":3`) {
		t.Errorf("Register: %s", kodiert)
	}
	r, err := quantenWRegisterLesen(kodiert)
	if err != nil || r.kodiert() != kodiert || !reflect.DeepEqual(r.Token.hole(w.p.K), e) {
		t.Fatalf("Register nicht gleich zurueckgelesen: %v", err)
	}
	if w.nach.quantenWWurzel() != w.cs.quantenWWurzel() {
		t.Fatal("Knoten uneins")
	}

	v := w.ansicht()
	for _, feld := range []string{"stellen", "gebunden", "gewaehlt", "fehl", "pfand_bindung", "proben"} {
		if _, da := v[feld]; da {
			t.Errorf("Ansicht nennt %q: %v", feld, v[feld])
		}
	}
	ende := qwT0 + quantenWLaufzeit
	if v["probe_art"] != 3 || v["inhaber"] != w.praeger || v["n"] != w.p.n || v["laeuft_ab"] != ende || v["wert_mikro"] != int64(10_000_000) {
		t.Errorf("Ansicht: %v", v)
	}
	if r := w.regel(w.zahlungTx(nil), qwT0+2); r != "quanten_w_doppelt" {
		t.Errorf("dasselbe K noch einmal: %q", r)
	}

	if r := w.regel(ablaufTx(w.p.K), ende); r != "quanten_w_frist" {
		t.Errorf("am letzten Tag: %q", r)
	}
	if g := w.annehmen(ablaufTx(w.p.K), ende+1).QuantenW; g.WertAn != w.praeger || g.Wert != 10_000_000 {
		t.Errorf("Ablauf: %+v", g)
	}
	if w.stand(w.cs, w.praeger) != vorher || w.stand(w.cs, quantenWTopfAddr) != 0 || w.cs.quantenWJetzt().Token.zahl() != 0 {
		t.Error("der Wert ist nicht ganz zurueck")
	}
}

// MISSBRAUCH: was bei der Ausgabe abgewiesen wird, obwohl alle unterschrieben haben.
func TestQuantenSZahlung_AusgabeMissbrauch(t *testing.T) {
	w := zahlungWelt(t)
	fremd := strings.Repeat("ab", 32)
	for name, f := range map[string]struct {
		aendern func(q *QuantenWAngaben)
		regel   string
	}{
		"mit Annahmestellen": {func(q *QuantenWAngaben) { q.Annahme = []string{w.stelle[0], w.stelle[1]} }, "quanten_w_form"},
		"mit Stichproben":    {func(q *QuantenWAngaben) { q.Proben = []string{fremd, fremd} }, "quanten_w_form"},
		"zu wenige Stellen":  {func(q *QuantenWAngaben) { q.N = 63 }, "quanten_w_form"},
		"zu viele Stellen":   {func(q *QuantenWAngaben) { q.N = quantenSZahlungStellen + 1 }, "quanten_w_form"},
		"fremde Toleranz":    {func(q *QuantenWAngaben) { q.Tol = 7 }, "quanten_w_form"},
		"zu wenige Validatoren": {func(q *QuantenWAngaben) {
			q.Validatoren, q.Bestaetigungen = q.Validatoren[:2], q.Bestaetigungen[:2]
		}, "quanten_w_form"},
		"keine Validatoren":     {func(q *QuantenWAngaben) { q.Validatoren, q.Bestaetigungen = nil, nil }, "quanten_w_form"},
		"Inhaberin ist Topf":    {func(q *QuantenWAngaben) { q.Inhaber = quantenWTopfAddr }, "quanten_w_form"},
		"fuer jemand anderen":   {func(q *QuantenWAngaben) { q.Inhaber = w.anna }, "quanten_w_form"},
		"zu wenig Deckung":      {func(q *QuantenWAngaben) { q.Deckung = quantenMindestDeckungMik - 1 }, "quanten_w_deckung"},
		"mehr als das Guthaben": {func(q *QuantenWAngaben) { q.Deckung = 1_000_000_000 }, "quanten_w_deckung"},
		"Art 4":                 {func(q *QuantenWAngaben) { q.ProbeArt = 4 }, "quanten_w_form"},
		// Ein bisheriger Token braucht weiter Stichproben und Stellen, auch wenn alle ohne unterschrieben haben.
		"Art 0 ohne beides":        {func(q *QuantenWAngaben) { q.ProbeArt = 0 }, "quanten_w_form"},
		"Art 0 ohne Stichproben":   {func(q *QuantenWAngaben) { q.ProbeArt, q.Annahme = 0, []string{w.stelle[0], w.stelle[1]} }, "quanten_w_form"},
		"Art 2 ohne Stichproben":   {func(q *QuantenWAngaben) { q.ProbeArt, q.Annahme = 2, []string{w.stelle[0], w.stelle[1]} }, "quanten_w_form"},
		"Art 0 ohne Annahmestelle": {func(q *QuantenWAngaben) { q.ProbeArt, q.Proben = 0, []string{fremd, fremd} }, "quanten_w_form"},
		// Mit beidem scheitert Art 0 erst an den Bestaetigungen, die Stichproben aus Nullen nennen.
		"Art 0 mit beidem": {func(q *QuantenWAngaben) {
			q.K, q.KZufall, q.ProbeArt = fremd, "", 0
			q.Proben, q.Annahme = []string{fremd, fremd}, []string{w.stelle[0], w.stelle[1]}
		}, "quanten_w_bestaetigung"},
		"Art 4 mit beidem": {func(q *QuantenWAngaben) {
			q.ProbeArt, q.Proben, q.Annahme = 4, []string{fremd, fremd}, []string{w.stelle[0], w.stelle[1]}
		}, "quanten_w_form"},
		"ohne Aenderung":         {func(q *QuantenWAngaben) {}, ""},
		"genau die Pruefgroesse": {func(q *QuantenWAngaben) { q.N = 64 }, ""},
		"genau die Obergrenze":   {func(q *QuantenWAngaben) { q.N = quantenSZahlungStellen }, ""},
	} {
		if r := w.regel(w.zahlungTx(f.aendern), qwT0+1); r != f.regel {
			t.Errorf("%s: %q, erwartet %q", name, r, f.regel)
		}
	}
	// Mit der echten Tabelle: 3 aus 5 geht bei 2 % ab 1.408 Stellen; bei 4 %
	// braeuchte es mehr, als in eine Transaktion passen.
	quantenWKNoteOverride.Store(0)
	for _, f := range []struct {
		tol, t, n int
		regel     string
	}{{2, 3, 1407, "quanten_w_form"}, {2, 3, 1408, ""}, {2, 3, 1760, ""}, {2, 3, 1761, "quanten_w_form"},
		{4, 3, 1760, "quanten_w_form"}, {4, 3, 3472, "quanten_w_form"},
		{2, 5, 1760, "quanten_w_form"}} { // 5 aus 5: keine Groesse waere sicher
		if r := w.regel(w.zahlungTx(func(q *QuantenWAngaben) { q.Tol, q.T, q.N = f.tol, f.t, f.n }), qwT0+1); r != f.regel {
			t.Errorf("%d %%, %d aus 5, %d Stellen: %q, erwartet %q", f.tol, f.t, f.n, r, f.regel)
		}
	}
}

// MISSBRAUCH: Unterschriften, die fuer einen anderen Token gelten, gelten hier nicht,
// und umgekehrt: Ausgeber und jeder Validator nennen die Art.
func TestQuantenSZahlung_UnterschriftNenntDieArt(t *testing.T) {
	w := zahlungWelt(t)
	for _, art := range []int{0, 2} {
		tx := w.zahlungTx(nil)
		for x := range w.val {
			tx.QuantenW.Bestaetigungen[x] = personalSign(t, w.valKeys[x], quantenWSBestaetigungNachrichtArt(w.p.K, w.p.wurzel, w.p.n, w.p.t, w.val, x+1, [2][32]byte{}, qwT0, qsTol, art, w.praeger))
		}
		if r := w.regel(tx, qwT0+1); r != "quanten_w_bestaetigung" {
			t.Errorf("Bestaetigungen fuer Art %d: %q", art, r)
		}
		tx = w.zahlungTx(nil)
		q := tx.QuantenW
		q.WalletSig = personalSign(t, w.keys[w.praeger], quantenWSAusgabeNachrichtArt(w.praeger, q.K, q.N, q.T, q.Wurzel, q.Validatoren, nil, nil, q.Inhaber, q.Deckung, qwT0, q.Tol, art))
		if r := w.regel(tx, qwT0+1); r != "quanten_w_unterschrift" {
			t.Errorf("Unterschrift des Ausgebers fuer Art %d: %q", art, r)
		}
	}
	// Die Bestaetigung eines Tokens fuer Zahlungen traegt keinen mit zwei Stellen,
	// auch nicht mit Stichproben aus Nullen.
	w.p.neuesK(strings.Repeat("ab", 32))
	tx := w.ausgebenTx(qwT0, 10_000_000)
	q := tx.QuantenW
	null := strings.Repeat("00", 32)
	q.Proben = []string{null, null}
	q.Bestaetigungen = w.zahlungTx(nil).QuantenW.Bestaetigungen
	q.WalletSig = personalSign(t, w.keys[w.praeger], quantenWSAusgabeNachricht(w.praeger, q.K, q.N, q.T, q.Wurzel, q.Validatoren, q.Proben, q.Annahme, q.Inhaber, q.Deckung, qwT0, q.Tol))
	if r := w.regel(tx, qwT0+1); r != "quanten_w_bestaetigung" {
		t.Errorf("umgekehrt: %q", r)
	}
	// Die bisherigen Nachrichten bleiben, wie sie sind.
	var p [2][32]byte
	bisher := quantenWSBestaetigungNachricht(w.p.K, w.p.wurzel, w.p.n, w.p.t, w.val, 1, p, qwT0, qsTol)
	for art, zusatz := range map[int]string{0: "", 2: "", 3: "|probe:3|" + w.praeger} {
		if m := quantenWSBestaetigungNachrichtArt(w.p.K, w.p.wurzel, w.p.n, w.p.t, w.val, 1, p, qwT0, qsTol, art, w.praeger); m != bisher+zusatz {
			t.Errorf("Bestaetigung fuer Art %d: %q", art, m)
		}
	}
}

// Mit Datenbank: Nach einem Neustart steht der Token unveraendert da, und sein Wert
// geht am Ende der Laufzeit an die Wallet, in die der Mensch umgezogen ist.
func TestQuantenSZahlung_NeustartUndUmzug_RealDB(t *testing.T) {
	truncateDistTestTables(t)
	w := zahlungWelt(t)
	quantenWAbOverride.Store(1)
	w.annehmen(w.zahlungTx(nil), qwT0+1)
	K := w.p.K
	w.fwSetzen(func(r *quantenWRegister) {
		e := r.Token.hole(K).tiefeKopie()
		e.Zeit = nowUnix() - quantenWLaufzeit - 10
		r.Token.setze(K, e)
	})
	cs := testKnoten(t, "unused-quanten-s-zahlung-realdb-test.json")
	if !cs.useDB {
		t.Fatal("erwartet eine echte PostgreSQL-Verbindung")
	}
	neu := distTestAddr(0x5a12) // nach dem Umzug, steht nicht im Token
	praegerZeile(t, cs, neu, 5, true)
	praegerZeile(t, cs, quantenWTopfAddr, 10, false)
	t.Cleanup(func() { cs.db.Exec(`DELETE FROM nullifiers WHERE nullifier = $1`, pfNBert) })
	if _, err := cs.db.Exec(`INSERT INTO nullifiers (nullifier, wallet_address) VALUES ($1, $2)`, pfNBert, neu); err != nil {
		t.Fatal(err)
	}
	if err := qwtSetzen(t, cs, context.Background(), w.cs.quantenWJetzt().kopie()); err != nil {
		t.Fatal(err)
	}

	wieder := testKnoten(t, "unused-quanten-s-zahlung-realdb-test-2.json")
	if e := wieder.quantenWJetzt().Token.hole(K); e == nil || !e.token.zahlung() || !reflect.DeepEqual(e, w.cs.quantenWJetzt().Token.hole(K)) || wieder.quantenWWurzel() != cs.quantenWWurzel() {
		t.Fatalf("nach dem Neustart: %+v", e)
	}
	fertig, err := wieder.quantenWAnnehmen(ablaufTx(K))
	if err != nil || fertig.QuantenW.WertAn != neu || fertig.QuantenW.Wert != 10_000_000 {
		t.Fatalf("Ablauf: %v %+v", err, fertig.QuantenW)
	}
}

// MISSBRAUCH: Ein bestelltes oder vorgemerktes K gehoert denen, die gelost sind oder
// dafuer gebucht haben; niemand macht daraus einen Token fuer Zahlungen.
func TestQuantenSZahlung_KeinBestelltesK(t *testing.T) {
	w := zahlungWelt(t)
	reg := w.cs.quantenWJetzt().kopie()
	tx := w.zahlungTx(nil)
	if u := quantenSZahlungAusgabe(tx.QuantenW, w.praeger, reg, qwT0+1); u.regel != "" {
		t.Fatalf("freies K: %s", u.regel)
	}
	reg.Best = map[string]*quantenSBestellung{w.p.K: {}}
	if u := quantenSZahlungAusgabe(tx.QuantenW, w.praeger, reg, qwT0+1); u.regel != "quanten_w_form" {
		t.Errorf("bestelltes K: %q", u.regel)
	}
	reg.Best, reg.S3 = nil, map[string]*quantenS3Vormerkung{w.p.K: {}}
	if u := quantenSZahlungAusgabe(tx.QuantenW, w.praeger, reg, qwT0+1); u.regel != "quanten_w_form" {
		t.Errorf("vorgemerktes K: %q", u.regel)
	}
}

// MISSBRAUCH: Keine der bisherigen Arten greift an einem solchen Token, auch nicht
// nach seinem Ende, und ein Fehlversuch aendert nichts am Register.
func TestQuantenSZahlung_AndereArtenAbgewiesen(t *testing.T) {
	w := zahlungWelt(t)
	w.annehmen(w.zahlungTx(nil), qwT0+1)
	vorher := w.cs.quantenWJetzt().kodiert()
	frist := Transaction{Type: quantenWSFristTxArt, QuantenW: &QuantenWAngaben{K: w.p.K}}
	for name, tx := range map[string]Transaction{
		"binden":     w.bindenTx(w.anna),
		"waehlen":    w.waehlenTx(w.anna, "1"),
		"anmelden":   w.anmeldenTx(w.stelle[0], 0, w.probe[0], w.vorlage(0, w.keys[w.anna])),
		"offenlegen": w.offenTx(0, w.probe[0][:quantenWOffenTeil]),
		"Frist":      frist,
	} {
		if r := w.regel(tx, qwT0+2); r != "quanten_s_zahlung" {
			t.Errorf("%s: %q", name, r)
		}
		if r := w.regel(tx, qwT0+quantenWLaufzeit+5); r != "quanten_s_zahlung" && r != "quanten_w_abgelaufen" {
			t.Errorf("%s nach dem Ende: %q", name, r)
		}
	}
	if w.cs.quantenWJetzt().kodiert() != vorher {
		t.Error("Register veraendert")
	}
}

// Schlafend: Ohne beide Stichtage gibt es keinen solchen Token, und das Register
// eines Peers mit einem darin ist ungueltig. Der Status nennt nur ein Datum.
func TestQuantenSZahlung_Stichtag(t *testing.T) {
	if quantenSZahlungAbUnix != math.MaxInt64 {
		t.Fatal("der Stichtag ist gesetzt: Er braucht einen eigenen Waechter beim Deploy (UMSTELLUNG.md, 3.4)")
	}
	w := zahlungWelt(t)
	tx := w.zahlungTx(nil)
	quantenSZahlungAbOverride.Store(qwT0)
	if a, b := w.regel(tx, qwT0-1), w.regel(tx, qwT0); a != "quanten_s_zahlung_inaktiv" || b != "" {
		t.Errorf("vor dem Stichtag %q, am Stichtag %q", a, b)
	}
	if s := quantenWStatus()["zahlung_ab"]; s != qwT0 {
		t.Errorf("Status: %v", s)
	}
	// MISSBRAUCH: vor dem Stichtag unterschrieben, danach eingereicht. Vergessen merkte
	// sich die Kette so eine Zeit bei den bisherigen Arten, und mit weit
	// zurueckgestellter Blockzeit galte dieselbe Ausgabe noch einmal.
	quantenSZahlungAbOverride.Store(qwT0 + 1)
	if r := w.regel(tx, qwT0+5); r != "quanten_s_zahlung_inaktiv" {
		t.Errorf("vor dem Stichtag unterschrieben: %q", r)
	}
	quantenSZahlungAbOverride.Store(qwT0)
	wurzelJeEintragAb(t, math.MaxInt64)
	if r := w.regel(tx, qwT0+5); r != "quanten_s_zahlung_inaktiv" {
		t.Errorf("ohne Wurzel je Eintrag: %q", r)
	}
	wurzelJeEintragAb(t, 1)

	w.annehmen(tx, qwT0+6)
	kodiert := w.cs.quantenWJetzt().kodiert()
	if _, err := quantenWRegisterLesen(kodiert); err != nil {
		t.Errorf("Register: %v", err)
	}
	quantenSZahlungAbOverride.Store(qwT0 + 1)
	if _, err := quantenWRegisterLesen(kodiert); err == nil {
		t.Error("Register mit einer Ausgabe vor dem Stichtag angenommen")
	}
	quantenSZahlungAbOverride.Store(0)
	if _, err := quantenWRegisterLesen(kodiert); err == nil {
		t.Error("schlafend: Register mit einem solchen Token angenommen")
	}
	if _, da := quantenWStatus()["zahlung_ab"]; da {
		t.Error("schlafend: Status nennt ein Datum")
	}
}

// MISSBRAUCH: Ein Peer liefert ein Register mit einem Token fuer Zahlungen in einem
// Stand, den die Kette nie schreibt.
func TestQuantenSZahlung_RegisterLesen(t *testing.T) {
	w := zahlungWelt(t)
	w.annehmen(w.zahlungTx(nil), qwT0+1)
	gut := w.cs.quantenWJetzt().Token.hole(w.p.K).form(w.p.K)
	lesen := func(f quantenWSTokenForm) error {
		_, err := quantenWSTokenLesen(f)
		return err
	}
	if err := lesen(gut); err != nil {
		t.Fatal(err)
	}
	bits := strings.Repeat("ff", w.p.n/8)
	null := strings.Repeat("00", 32)
	pulse := make([]int, w.p.n)
	for i := range pulse {
		pulse[i] = i
	}
	leitung, err := quantenS3Kodieren(pulse)
	if err != nil {
		t.Fatal(err)
	}
	for name, aendern := range map[string]func(f *quantenWSTokenForm){
		"ohne Kennung in K":     func(f *quantenWSTokenForm) { f.K = strings.Repeat("ab", 32) },
		"ohne Mensch":           func(f *quantenWSTokenForm) { f.Mensch = "" },
		"mit Stichprobe":        func(f *quantenWSTokenForm) { f.Proben[1] = null },
		"mit Stelle":            func(f *quantenWSTokenForm) { f.Stellen[0] = w.stelle[0] },
		"mit zwei Stellen":      func(f *quantenWSTokenForm) { f.Stellen = w.stelle },
		"gebunden":              func(f *quantenWSTokenForm) { f.D = bits },
		"gebunden und gewaehlt": func(f *quantenWSTokenForm) { f.D, f.C = bits, 1 },
		"gewaehlt":              func(f *quantenWSTokenForm) { f.C = 0 },
		"mit Fehlversuch":       func(f *quantenWSTokenForm) { f.Fehl = 1 },
		"angemeldet": func(f *quantenWSTokenForm) {
			f.Anmeldung = &quantenWSAnmeldungForm{X: bits, Probe: []int{1}, Zeit: qwT0}
		},
		"ueber eine Leitung": func(f *quantenWSTokenForm) { f.Pulse, f.NPuls, f.KMin = leitung, f.N, 1 },
		"mit NPuls":          func(f *quantenWSTokenForm) { f.NPuls = 1 },
		"mit Pulsen":         func(f *quantenWSTokenForm) { f.Pulse = "x" },
		"mit KMin":           func(f *quantenWSTokenForm) { f.KMin = 1 },
		"zu wenige Stellen":  func(f *quantenWSTokenForm) { f.N = 63 },
		"zu viele Stellen":   func(f *quantenWSTokenForm) { f.N = quantenSZahlungStellen + 1 },
		"ohne Anteile":       func(f *quantenWSTokenForm) { f.Anteile = 0 },
		"ohne Zeit":          func(f *quantenWSTokenForm) { f.Zeit = 0 },
		"ohne Wurzel":        func(f *quantenWSTokenForm) { f.Wurzel = "" },
		"Art 0":              func(f *quantenWSTokenForm) { f.ProbeArt = 0 },
		"Art 2":              func(f *quantenWSTokenForm) { f.ProbeArt = 2 },
		"Art 4":              func(f *quantenWSTokenForm) { f.ProbeArt = 4 },
	} {
		f := gut
		aendern(&f)
		if err := lesen(f); err == nil {
			t.Errorf("%s: angenommen", name)
		}
	}
	// Ein bisheriger Token braucht weiter Stichproben und Stellen.
	w.annehmen(w.menschToken(1), qwT0+2)
	bisher := w.cs.quantenWJetzt().Token.hole(w.p.K).form(w.p.K)
	for name, aendern := range map[string]func(f *quantenWSTokenForm){
		"bisher ohne Stichproben": func(f *quantenWSTokenForm) { f.Proben = [2]string{} },
		"bisher ohne Stellen":     func(f *quantenWSTokenForm) { f.Stellen = [2]string{} },
		"bisher mit Art 4":        func(f *quantenWSTokenForm) { f.ProbeArt = 4 },
	} {
		f := bisher
		aendern(&f)
		if err := lesen(f); err == nil {
			t.Errorf("%s: angenommen", name)
		}
	}
}

// MISSBRAUCH: Zu einem Token fuer Zahlungen gibt es kein Pfand der Inhaberin und
// keinen Nachweis einer Faelschung; ein Register mit einem ist ungueltig.
func TestQuantenSZahlung_KeinPfandKeinNachweis(t *testing.T) {
	w := zahlungWelt(t)
	w.annehmen(w.zahlungTx(nil), qwT0+1)
	var f quantenWRegisterForm
	if err := json.Unmarshal([]byte(w.cs.quantenWJetzt().kodiert()), &f); err != nil {
		t.Fatal(err)
	}
	lesen := func(f quantenWRegisterForm) error {
		_, err := quantenWRegisterLesen(f.kodiert())
		return err
	}
	if err := lesen(f); err != nil {
		t.Fatal(err)
	}
	mit := f
	mit.IPfand = []quantenSIPfandForm{{K: w.p.K, Konto: w.anna, Betrag: quantenSIPfandFuer(10_000_000)}}
	if err := lesen(mit); err == nil {
		t.Error("Pfand der Inhaberin angenommen")
	}
	mit = f
	mit.Token = nil
	mit.IPfand = []quantenSIPfandForm{{K: w.p.K, Konto: w.anna, Betrag: quantenSIPfandFuer(10_000_000), Ende: qwT0 + 9}}
	mit.Tote = []quantenWTotForm{{K: w.p.K, Zeit: qwT0, Ende: qwT0 + 9, Urteil: quantenWUrteilEingeloest, Mensch: pfNBert}}
	if err := lesen(mit); err != nil {
		t.Fatalf("beendetes Pfand ohne Nachweis: %v", err)
	}
	gebunden := f.Token[0]
	gebunden.D, gebunden.C = strings.Repeat("ff", w.p.n/8), 1
	for i, tok := range []quantenWSTokenForm{f.Token[0], gebunden} {
		mit.Nachweis = []quantenSNachweisForm{{K: w.p.K, Ende: qwT0 + 9, Token: tok}}
		if err := lesen(mit); err == nil || !strings.Contains(err.Error(), "Nachweis") {
			t.Errorf("Nachweis %d: %v", i, err)
		}
	}
}
