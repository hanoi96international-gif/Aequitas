package keeper

import (
	"math/big"
	"slices"
	"strings"
	"testing"
)

// Token fuer Zahlungen im Dienst der Validatoren: Abschnitte und Bestaetigung
// (quanten_s_abschnitt_dienst.go) gegen die echten Regeln der Kette.

// zahlDienste: fuenf Validatoren mit eigener Messquelle, ab beiden Stichtagen;
// der Ausgeber hat den Nullifier pfNBert.
func zahlDienste(t *testing.T, n int) *qsaWelt {
	t.Helper()
	zahlungAb(t, 1)
	wurzelJeEintragAb(t, 1)
	a := neueQsaWelt(t, n)
	a.s.nullifier(pfNBert, a.w.praeger)
	a.K = quantenSZahlungK(a.w.praeger, zahlKZufall)
	a.w.p.K = a.K
	return a
}

// zahlAuftrag: der Auftrag an Validator x fuer einen Token, der dem Ausgeber gehoert.
func (a *qsaWelt) zahlAuftrag(x int, aendern func(q *QuantenSAbschnittAnfrage)) QuantenSAbschnittAnfrage {
	w := a.w
	q := a.auftragAbschnitt(x)
	q.ProbeArt, q.Stellen, q.StellenSchluessel, q.KZufall = quantenSProbeKeine, nil, nil, zahlKZufall
	q.Inhaberin, q.InhaberinSchluessel = w.praeger, pubHex(w.keys[w.praeger])
	if aendern != nil {
		aendern(&q)
	}
	q.PraegerSig = personalSign(w.t, w.keys[w.praeger], quantenSAbschnittAuftragNachricht(q))
	return q
}

// zahlPraeparieren: alle Validatoren praeparieren; der Ausgeber liest x und baut
// die Wurzel.
func (a *qsaWelt) zahlPraeparieren(t *testing.T) {
	t.Helper()
	w := a.w
	a.antw, a.x, a.blatt = nil, make([]int, a.n), make([][32]byte, a.n)
	for x := 1; x <= len(w.val); x++ {
		ans, err := a.d[x-1].abschnittPraeparieren(a.zahlAuftrag(x, nil))
		if err != nil {
			t.Fatalf("Validator %d praepariert nicht: %v", x, err)
		}
		if ans.Teile != nil || len(ans.Zaehlung) != 1 {
			t.Errorf("Validator %d nennt eine Stichprobe oder keine Zaehlung: %v %v", x, ans.Teile, ans.Zaehlung)
		}
		xs, err := quantenSFuerInhaberinOeffnen(w.keys[w.praeger], ans.FuerInhaberin, a.K, ans.Von, ans.Bis)
		if err != nil {
			t.Fatal(err)
		}
		copy(a.x[ans.Von:], xs)
		for i, h := range ans.Blaetter {
			a.blatt[ans.Von+i], _ = quantenWHex32(h)
		}
		a.antw = append(a.antw, ans)
	}
	a.wurzel = quantenWMerkleWurzel(a.blatt)
	w.p.n, w.p.t, w.p.wurzel, w.p.blaetter = a.n, 3, a.wurzel, a.blatt
	a.s.messbasen, a.s.x = a.y, a.x
}

func (a *qsaWelt) zahlBestaetigen(x int, proben []string) QuantenWBestaetigenAnfrage {
	r := a.bestaetigenAnfrage(x)
	r.Proben = proben
	r.PraegerSig = personalSign(a.w.t, a.w.keys[a.w.praeger], quantenWDienstAuftrag(r))
	return r
}

// zahlAusgeben: bis zum ausgegebenen Token, mit den Bestaetigungen aus dem Dienst.
func (a *qsaWelt) zahlAusgeben(t *testing.T) {
	t.Helper()
	a.zahlPraeparieren(t)
	tx := a.s.zahlungTx(nil)
	for x := range a.w.val {
		anker, sig, err := a.d[x].bestaetigen(a.zahlBestaetigen(x+1, nil))
		if err != nil || anker != "" {
			t.Fatalf("Validator %d bestaetigt nicht: %v", x+1, err)
		}
		tx.QuantenW.Bestaetigungen[x] = sig
	}
	a.w.annehmen(tx, a.zeit+1)
}

// Gutfall: Die Validatoren messen je einen Abschnitt und bestaetigen; mit ihren
// Unterschriften nimmt die Kette den Token an. Jeder Tresor haelt danach die
// Anteile aller Stellen.
func TestQuantenSZahlungDienst_Ausgabe(t *testing.T) {
	a := zahlDienste(t, 140)
	a.zahlAusgeben(t)
	if e := a.w.cs.quantenWJetzt().Token.hole(a.K); e == nil || !e.token.zahlung() || e.Mensch != pfNBert {
		t.Fatalf("Token im Register: %+v", e)
	}
	for x, d := range a.d {
		e := tresorGanz(t, d, a.K)
		if e == nil || e.Wartend || len(e.Anteile) != a.n || e.Abschnitt.ProbeArt != quantenSProbeKeine || d.eintrag(a.K).ProbeArt != quantenSProbeKeine || e.AnteilOeffnung != nil {
			t.Fatalf("Validator %d: Tresor %+v", x+1, e)
		}
		if n := a.mess[x].aufruf.Load(); n != 1 {
			t.Errorf("Messquelle %d: %d Aufrufe", x+1, n)
		}
		// Es gibt keine Annahmestelle, die etwas oeffnen oder laden koennte.
		for b := range 2 {
			if _, err := d.oeffnungFuerStelle(a.K, b); err == nil {
				t.Errorf("Validator %d oeffnet eine Stichprobe %d", x+1, b)
			}
		}
		if _, err := d.abschnittFuerInhaberin(a.K); err == nil {
			t.Errorf("Validator %d gibt ein Paket fuer Annahmestellen heraus", x+1)
		}
	}
	a.takt() // ein ausgegebener Token ohne Vorlage: nichts zu tun, nichts vergessen
	if a.d[0].eintrag(a.K) == nil || a.w.cs.quantenWJetzt().Token.hole(a.K) == nil {
		t.Error("der Takt hat den Token vergessen")
	}
}

// Der Ausgeber erfaehrt vor der Ausgabe, wie gut gemessen ist: Die Zaehlungen aller
// Validatoren ergeben genau das Urteil, das die Kette spaeter faellt, auch bei
// einer schlechten Messung.
func TestQuantenSZahlungDienst_Zaehlung(t *testing.T) {
	for _, verrauscht := range []int{0, 30} {
		a := zahlDienste(t, 140)
		for _, m := range a.mess {
			m.verrauscht = verrauscht
		}
		a.zahlPraeparieren(t)
		var gemeldet, echt [2]int
		for x, ans := range a.antw {
			gemeldet[0], gemeldet[1] = gemeldet[0]+ans.Zaehlung[0][0], gemeldet[1]+ans.Zaehlung[0][1]
			// Was in den Werten steht, sieht spaeter die Kette.
			for i, koeff := range tresorGanz(t, a.d[x], a.K).Abschnitt.Koeff {
				w, _ := new(big.Int).SetString(koeff[0], 16)
				if basis, bit := quantenWZerlegen(w); basis == a.y[ans.Von+i] {
					echt[0]++
					if bit != a.x[ans.Von+i] {
						echt[1]++
					}
				}
			}
			// Der Validator unterschreibt sie mit.
			gut := verifyPersonalSign(quantenSAbschnittAntwortNachricht(ans), ans.Sig, a.w.val[x]) == nil
			ans.Zaehlung = [][2]int{{ans.Zaehlung[0][0] + 1, ans.Zaehlung[0][1]}}
			if !gut || verifyPersonalSign(quantenSAbschnittAntwortNachricht(ans), ans.Sig, a.w.val[x]) == nil {
				t.Errorf("Validator %d: die Unterschrift deckt die Zaehlung nicht", x+1)
			}
		}
		if gemeldet != echt || echt[0] == 0 {
			t.Errorf("%d %% Fehler: gemeldet %v, in den Werten %v", verrauscht, gemeldet, echt)
		}
		if besteht := quantenWUrteil(gemeldet[0], gemeldet[1], qsTol) == quantenWEcht; besteht != (verrauscht == 0) {
			t.Errorf("%d %% Fehler: besteht = %v (%v)", verrauscht, besteht, gemeldet)
		}
	}
	// Eine Messquelle mit falschen Laengen gibt keine Zaehlung.
	gut := []int{0, 1}
	for i := range 3 {
		l := [][]int{gut, gut, gut}
		l[i] = gut[:1]
		if _, err := quantenSZaehlung(gut, l[0], l[1], l[2]); err == nil {
			t.Errorf("Laenge %d falsch: gezaehlt", i)
		}
	}
}

// Dieselben Auftraege noch einmal, weil eine Antwort verloren ging: dieselben
// Blaetter, dieselbe Zaehlung und dieselbe Bestaetigung, ohne neue Messung.
func TestQuantenSZahlungDienst_Wiederholung(t *testing.T) {
	a := zahlDienste(t, 140)
	a.zahlPraeparieren(t)
	noch, err := a.d[1].abschnittPraeparieren(a.zahlAuftrag(2, nil))
	if err != nil || !slices.Equal(noch.Blaetter, a.antw[1].Blaetter) || !slices.Equal(noch.Zaehlung, a.antw[1].Zaehlung) || a.mess[1].aufruf.Load() != 1 {
		t.Fatalf("derselbe Auftrag noch einmal: %v, %d Messungen", err, a.mess[1].aufruf.Load())
	}
	_, eins, err1 := a.d[1].bestaetigen(a.zahlBestaetigen(2, nil))
	_, zwei, err2 := a.d[1].bestaetigen(a.zahlBestaetigen(2, nil))
	if err1 != nil || err2 != nil || eins != zwei {
		t.Fatalf("Bestaetigung noch einmal: %v, %v", err1, err2)
	}
}

// MISSBRAUCH: Auftraege, die der Ausgeber unterschrieben hat und die doch keine
// Messung bekommen, denn die Kette naehme die Ausgabe nicht an.
func TestQuantenSZahlungDienst_AuftragMissbrauch(t *testing.T) {
	a := zahlDienste(t, 140)
	w := a.w
	n := func(q *QuantenSAbschnittAnfrage, n int) {
		von, bis, _ := quantenSAbschnitt(n, len(w.val), q.X)
		q.N, q.Basen = n, strings.Repeat("01", n)[:bis-von]
	}
	stellen := []string{a.s.stelle[0], a.s.stelle[1]}
	schluessel := []string{pubHex(w.keys[a.s.stelle[0]]), pubHex(w.keys[a.s.stelle[1]])}
	for name, f := range map[string]func(q *QuantenSAbschnittAnfrage){
		"mit Annahmestellen": func(q *QuantenSAbschnittAnfrage) {
			q.Stellen, q.StellenSchluessel = stellen, schluessel
		},
		"nur Annahmestellen":                func(q *QuantenSAbschnittAnfrage) { q.Stellen = stellen },
		"nur Schluessel von Annahmestellen": func(q *QuantenSAbschnittAnfrage) { q.StellenSchluessel = schluessel },
		"fuer jemand anderen": func(q *QuantenSAbschnittAnfrage) {
			q.Inhaberin, q.InhaberinSchluessel = w.anna, pubHex(w.keys[w.anna])
		},
		"zu wenige Stellen": func(q *QuantenSAbschnittAnfrage) { n(q, 63) },
		"zu viele Stellen":  func(q *QuantenSAbschnittAnfrage) { n(q, quantenSZahlungStellen+1) },
		"Art 4":             func(q *QuantenSAbschnittAnfrage) { q.ProbeArt = 4 },
		"Art 4 mit Annahmestellen": func(q *QuantenSAbschnittAnfrage) {
			q.ProbeArt, q.Stellen, q.StellenSchluessel = 4, stellen, schluessel
		},
		// Die bisherigen Arten brauchen weiter Annahmestellen.
		"bisherige Art ohne Annahmestellen": func(q *QuantenSAbschnittAnfrage) { q.ProbeArt = 0 },
		"Stichprobe v2 ohne Annahmestellen": func(q *QuantenSAbschnittAnfrage) { q.ProbeArt = 2 },
		"bisherige Art mit einer Annahmestelle": func(q *QuantenSAbschnittAnfrage) {
			q.ProbeArt, q.Stellen, q.StellenSchluessel = 0, []string{a.s.stelle[0]}, []string{pubHex(w.keys[a.s.stelle[0]])}
		},
	} {
		if _, err := a.d[1].abschnittPraeparieren(a.zahlAuftrag(2, f)); err == nil {
			t.Errorf("%s: angenommen", name)
		}
	}
	// Mit der kleinsten und der groessten erlaubten Zahl geht es.
	for _, z := range []int{64, quantenSZahlungStellen} {
		q := a.zahlAuftrag(2, func(q *QuantenSAbschnittAnfrage) { n(q, z) })
		if _, _, _, err := a.d[1].quantenSAbschnittPruefen(&q); err != nil {
			t.Errorf("%d Stellen: %v", z, err)
		}
	}
	// Ein bestelltes oder vorgemerktes K gehoert zu Weg B. Liegt zu K noch das
	// Pfand einer frueheren Inhaberin, gibt die Kette es nicht noch einmal aus.
	vorher := w.cs.quantenWReg.Load()
	mitBest, mitS3, mitPfand := w.cs.quantenWJetzt().kopie(), w.cs.quantenWJetzt().kopie(), w.cs.quantenWJetzt().kopie()
	mitBest.Best[a.K], mitS3.S3[a.K] = &quantenSBestellung{}, &quantenS3Vormerkung{}
	mitPfand.IPfand.setze(a.K, quantenSIPfand{Ende: a.zeit + 60})
	for name, r := range map[string]*quantenWRegister{"bestellt": mitBest, "vorgemerkt": mitS3, "Pfand": mitPfand} {
		w.cs.quantenWReg.Store(neuerQuantenWStand(r, ""))
		if _, err := a.d[1].abschnittPraeparieren(a.zahlAuftrag(2, nil)); err == nil {
			t.Errorf("%s: angenommen", name)
		}
	}
	w.cs.quantenWReg.Store(vorher)
	// Vor dem Stichtag gibt es solche Token nicht.
	quantenSZahlungAbOverride.Store(a.zeit + 1)
	if _, err := a.d[1].abschnittPraeparieren(a.zahlAuftrag(2, nil)); err == nil || !strings.Contains(err.Error(), "noch nicht aktiv") {
		t.Errorf("vor dem Stichtag: %v", err)
	}
	quantenSZahlungAbOverride.Store(a.zeit)
	if a.mess[1].aufruf.Load() != 0 {
		t.Fatal("ein abgewiesener Auftrag hat die Messquelle benutzt")
	}
	if _, err := a.d[1].abschnittPraeparieren(a.zahlAuftrag(2, nil)); err != nil {
		t.Errorf("am Stichtag: %v", err)
	}
}

// MISSBRAUCH: Eine Bestaetigung gilt nur fuer die Art, die der Validator gemessen
// hat. Der Ausgeber kann sie nicht ueber die Anfrage umdeuten.
func TestQuantenSZahlungDienst_BestaetigenMissbrauch(t *testing.T) {
	a := zahlDienste(t, 140)
	a.zahlPraeparieren(t)
	h := strings.Repeat("ab", 32)
	for name, proben := range map[string][]string{"zwei Stichproben": {h, h}, "eine": {h}, "leere": {"", ""}} {
		if _, _, err := a.d[1].bestaetigen(a.zahlBestaetigen(2, proben)); err == nil {
			t.Errorf("Token fuer Zahlungen mit Stichproben (%s) bestaetigt", name)
		}
	}
	_, sig, err := a.d[1].bestaetigen(a.zahlBestaetigen(2, nil))
	if err != nil {
		t.Fatal(err)
	}
	gilt := func(art int, ausgeber string) bool {
		return verifyPersonalSign(quantenWSBestaetigungNachrichtArt(a.K, a.wurzel, a.n, 3, a.w.val, 2, [2][32]byte{}, a.zeit, qsTol, art, ausgeber), sig, a.w.val[1]) == nil
	}
	if !gilt(quantenSProbeKeine, a.w.praeger) || gilt(0, a.w.praeger) || gilt(2, a.w.praeger) || gilt(quantenSProbeKeine, a.w.anna) {
		t.Error("die Bestaetigung gilt nicht genau fuer diese Art und diesen Ausgeber")
	}
	// Ist er bestaetigt, gilt nur noch derselbe Auftrag.
	if _, _, err := a.d[1].bestaetigen(a.zahlBestaetigen(2, []string{h, h})); err == nil {
		t.Error("nach der Bestaetigung mit Stichproben bestaetigt")
	}

	// Umgekehrt: Ein bisheriger Token ohne Stichproben wird nicht bestaetigt.
	b := neueQsaWelt(t, 140)
	b.s.nullifier(pfNBert, b.w.praeger)
	b.praeparieren(t)
	if _, _, err := b.d[1].bestaetigen(b.zahlBestaetigen(2, nil)); err == nil {
		t.Error("bisheriger Token ohne Stichproben bestaetigt")
	}
	if _, _, err := b.d[1].bestaetigen(b.zahlBestaetigen(2, []string{h})); err == nil {
		t.Error("bisheriger Token mit einer Stichprobe bestaetigt")
	}

	// Kennt der Ausgeber alle Werte selbst, ist nichts gemessen: Den Weg mit einem
	// Auftrag gibt es fuer diese Token nicht.
	c := neueQsDienste(t, 128, 8)
	c.s.nullifier(pfNBert, c.w.praeger)
	r := c.anfrageS(1)
	r.Proben = nil
	r.PraegerSig = personalSign(t, c.w.keys[c.w.praeger], quantenWDienstAuftrag(r))
	if _, _, err := c.d[0].bestaetigen(r); err == nil {
		t.Error("ohne Abschnitte bestaetigt")
	}
}
