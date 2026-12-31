package keeper

import (
	"context"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// Zahlen mit einem Token (quanten_s_zahlung_buchen.go) gegen die echten Regeln.
// Annehmender und nachspielender Knoten laufen im Gleichschritt.

const zahlWert = 10_000_000 // der Token aus zahlungWelt

var zahlSalz = strings.Repeat("5a", 32)

// zahlWelt: ein Token ist ausgegeben; die Inhaberin hat ihn gemessen.
func zahlWelt(t *testing.T) *qsWelt {
	t.Helper()
	w := zahlungWelt(t)
	w.annehmen(w.zahlungTx(nil), qwT0+1)
	return w
}

// zahlWerte: alle Werte des Tokens, wie sie die Validatoren zusammensetzen.
func (w *qsWelt) zahlWerte() string {
	var sb strings.Builder
	for i := range w.p.n {
		var a []quantenWAnteil
		for x := 1; x <= w.p.t; x++ {
			a = append(a, quantenWAnteil{X: x, Y: w.p.anteile[i][x-1]})
		}
		fmt.Fprintf(&sb, "%032x", quantenWZusammensetzen(a))
	}
	return sb.String()
}

// vorlegenTx: die Vorlage der Inhaberin ueber y und x, von ihr unterschrieben.
func (w *qsWelt) vorlegenTx(an string, betrag, beginn int64, y, x string) Transaction {
	w.t.Helper()
	v := &quantenSVorlage{An: an, Betrag: betrag, Wechsel: w.praeger, Beginn: beginn}
	v.Bindung = quantenSBindung(w.p.K, v, y, x, zahlSalz)
	return w.vorlageTx(v, w.praeger)
}

func (w *qsWelt) vorlageTx(v *quantenSVorlage, von string) Transaction {
	return Transaction{Type: quantenSVorlegenTxArt, DistributionAt: v.Beginn, QuantenW: &QuantenWAngaben{K: w.p.K, An: v.An, Betrag: v.Betrag,
		Wechsel: v.Wechsel, Bindung: v.Bindung, WalletSig: personalSign(w.t, w.keys[von], quantenSVorlageNachricht(w.p.K, v))}}
}

func (w *qsWelt) bezahlenTx(y, x string) Transaction {
	return Transaction{Type: quantenSBezahlenTxArt, QuantenW: &QuantenWAngaben{K: w.p.K, Werte: w.zahlWerte(), Y: y, X: x, Salz: zahlSalz}}
}

func (w *qsWelt) gemessen() (y, x string) { return qsBits(w.messbasen), qsBits(w.x) }

// umkehren dreht das Bit an der Stelle i.
func umkehren(bits string, i int) string {
	return bits[:i] + string('0'+'1'-bits[i]) + bits[i+1:]
}

func zahlLaden(t *testing.T) string {
	_, a := neuerSchluessel(t)
	return a
}

// Knoten und Spezifikation rechnen gleich: Wurzel, Bindung, Nachricht, Treffer und
// Fehler ueber alle Stellen (s_zahlung.py --vektor).
func TestQuantenSZahlen_Vektor(t *testing.T) {
	roh, err := os.ReadFile("testdata/quanten_s_zahlung_vektor.json")
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Tol    int
		Faelle []struct {
			Wallet, Zufall, K, Wurzel, An, Wechsel, Salz, Bindung, Nachricht, Werte, Y, X string
			N, Treffer, Fehler                                                            int
			Betrag, Beginn                                                                int64
			Besteht                                                                       bool
		}
	}
	if err := json.Unmarshal(roh, &v); err != nil || len(v.Faelle) != 2 || !v.Faelle[0].Besteht || v.Faelle[1].Besteht {
		t.Fatalf("Vektor: %v", err)
	}
	for i, f := range v.Faelle {
		if K := quantenSZahlungK(f.Wallet, f.Zufall); K != f.K {
			t.Errorf("%d: K %s", i, K)
		}
		vo := &quantenSVorlage{An: f.An, Betrag: f.Betrag, Wechsel: f.Wechsel, Beginn: f.Beginn, Bindung: f.Bindung, Zeit: f.Beginn}
		if b := quantenSBindung(f.K, vo, f.Y, f.X, f.Salz); b != f.Bindung {
			t.Errorf("%d: Bindung %s", i, b)
		}
		if n := quantenSVorlageNachricht(f.K, vo); n != f.Nachricht || !vo.gueltig() {
			t.Errorf("%d: Nachricht %s", i, n)
		}
		wurzel, _ := quantenWHex32(f.Wurzel)
		tok := &quantenSToken{N: f.N, Tol: v.Tol, Wurzel: wurzel, Vorlage: vo}
		u := tok.messungPruefen(&QuantenWAngaben{K: f.K, Werte: f.Werte, Y: f.Y, X: f.X, Salz: f.Salz})
		if f.Besteht != (u.regel == "") || !f.Besteht && u.text != fmt.Sprintf("%d von %d Treffern falsch", f.Fehler, f.Treffer) {
			t.Errorf("%d: %s: %s", i, u.regel, u.text)
		}
	}
}

// Das Urteil rechnet mit der Toleranz des Tokens, nicht mit einer festen.
func TestQuantenSZahlen_Toleranz(t *testing.T) {
	w := zahlWelt(t)
	tok := *w.cs.quantenWJetzt().Token.hole(w.p.K).token
	y, x := w.gemessen()
	treffer, falsch := 0, 0
	for i := range w.p.n {
		if w.messbasen[i] == w.p.basen[i] {
			if treffer++; treffer <= 5 {
				x, falsch = umkehren(x, i), falsch+1
			}
		}
	}
	v := &quantenSVorlage{An: w.anna, Betrag: 1, Wechsel: w.praeger, Beginn: qwT0}
	v.Bindung = quantenSBindung(w.p.K, v, y, x, zahlSalz)
	tok.Vorlage = v
	besteht := map[bool]int{}
	for tok.Tol = 0; tok.Tol <= 100; tok.Tol++ {
		u := tok.messungPruefen(w.bezahlenTx(y, x).QuantenW)
		if soll := falsch*100 <= tok.Tol*treffer; soll != (u.regel == "") {
			t.Fatalf("%d %% bei %d von %d falsch: %q", tok.Tol, falsch, treffer, u.regel)
		}
		besteht[u.regel == ""]++
	}
	if besteht[true] == 0 || besteht[false] < 3 {
		t.Fatalf("Testaufbau: %v", besteht)
	}
}

// Eine Inhaberin mit quantensicherem Schluessel (ML-DSA) zahlt genauso.
func TestQuantenSZahlen_MLDSA(t *testing.T) {
	umzugPQAktivFuerTest(t)
	w := zahlWelt(t)
	y, x := w.gemessen()
	laden, p, fremd := zahlLaden(t), neuerPQKontoSchluessel(t, 0x71), neuerPQKontoSchluessel(t, 0x72)
	w.fwSetzen(func(r *quantenWRegister) {
		e := r.Token.hole(w.p.K).tiefeKopie()
		e.token.Inhaber = p.addr
		r.Token.setze(w.p.K, e)
	})
	bau := func(k pqKontoSchluessel, betrag int64) Transaction {
		tx := w.vorlegenTx(laden, 2_500_000, qwT0+100, y, x) // dazu die alte Unterschrift
		v := &quantenSVorlage{An: laden, Betrag: betrag, Wechsel: w.praeger, Beginn: qwT0 + 100, Bindung: tx.QuantenW.Bindung}
		tx.QuantenW.PQ = pqKonto(t, k, quantenSVorlageNachricht(w.p.K, v))
		return tx
	}
	ohneAlte := func(tx Transaction) Transaction { tx.QuantenW.WalletSig = ""; return tx }
	for name, tx := range map[string]Transaction{
		"beide Unterschriften": bau(p, 2_500_000), "fremder Schluessel": ohneAlte(bau(fremd, 2_500_000)),
		"anderer Betrag": ohneAlte(bau(p, 2_400_000)), "nur EIP-191": w.vorlegenTx(laden, 2_500_000, qwT0+100, y, x),
	} {
		if r := w.regel(tx, qwT0+110); r != "quanten_w_unterschrift" {
			t.Errorf("%s: %q", name, r)
		}
	}
	w.annehmen(ohneAlte(bau(p, 2_500_000)), qwT0+110)
	if g := w.annehmen(w.bezahlenTx(y, x), qwT0+120).QuantenW; g.Wert != 2_500_000 || g.WertAn != laden || w.stand(w.nach, laden) != 2_500_000 {
		t.Fatalf("Bezahlen: %+v", g.gerechnet())
	}
}

// Mit Datenbank: Die Vorlage und das Ergebnis ueberstehen je einen Neustart,
// puenktlich wie verspaetet.
func TestQuantenSZahlen_Neustart_RealDB(t *testing.T) {
	for _, spaet := range []bool{false, true} {
		t.Run(fmt.Sprintf("spaet=%v", spaet), func(t *testing.T) {
			truncateDistTestTables(t)
			w := zahlWelt(t)
			quantenWAbOverride.Store(1)
			quantenSPfaenderAbOverride.Store(1)
			K, laden := w.p.K, zahlLaden(t)
			y, x := w.gemessen()
			vor := nowUnix() - 5
			if spaet {
				vor -= quantenWFristOffen
			}
			w.fwSetzen(func(r *quantenWRegister) {
				e := r.Token.hole(K).tiefeKopie()
				e.Zeit = vor - 100
				r.Token.setze(K, e)
			})
			knoten := func(n int) *ChainState {
				cs := testKnoten(t, fmt.Sprintf("unused-quanten-s-zahlen-realdb-test-%d.json", n))
				if !cs.useDB {
					t.Fatal("erwartet eine echte PostgreSQL-Verbindung")
				}
				return cs
			}
			cs := knoten(1)
			neu := distTestAddr(0x5a13) // nach einem Umzug
			praegerZeile(t, cs, neu, 5, true)
			praegerZeile(t, cs, quantenWTopfAddr, 10, false)
			t.Cleanup(func() { cs.db.Exec(`DELETE FROM nullifiers WHERE nullifier = $1`, pfNBert) })
			if _, err := cs.db.Exec(`INSERT INTO nullifiers (nullifier, wallet_address) VALUES ($1, $2)`, pfNBert, neu); err != nil {
				t.Fatal(err)
			}
			vorlage := w.vorlegenTx(laden, 2_500_000, vor, y, x)
			if spaet { // die Kette hat sie vor gut einer halben Stunde gebucht
				w.annehmen(vorlage, vor)
			}
			if err := qwtSetzen(t, cs, context.Background(), w.cs.quantenWJetzt().kopie()); err != nil {
				t.Fatal(err)
			}
			if !spaet {
				if _, err := cs.quantenWAnnehmen(vorlage); err != nil {
					t.Fatalf("Vorlage: %v", err)
				}
			}

			wieder := knoten(2)
			e := wieder.quantenWJetzt().Token.hole(K)
			if e == nil || e.token.Vorlage == nil || !reflect.DeepEqual(e, cs.quantenWJetzt().Token.hole(K)) || wieder.quantenWWurzel() != cs.quantenWWurzel() {
				t.Fatalf("Vorlage nach dem Neustart: %+v", e)
			}
			if _, err := wieder.quantenWAnnehmen(w.vorlegenTx(neu, 1, nowUnix(), y, x)); err == nil {
				t.Error("zweite Vorlage nach dem Neustart angenommen")
			}
			fertig, err := wieder.quantenWAnnehmen(w.bezahlenTx(y, x))
			if err != nil {
				t.Fatalf("Bezahlen: %v", err)
			}
			soll := map[string]int64{laden: 2_500_000, w.praeger: 7_500_000, neu: 5_000_000, quantenWTopfAddr: 0}
			urteil := quantenWUrteilEingeloest
			if spaet {
				soll = map[string]int64{laden: 0, w.praeger: 0, neu: 15_000_000, quantenWTopfAddr: 0}
				urteil = quantenWUrteilZurueck
			}
			if fertig.QuantenW.Urteil != urteil {
				t.Errorf("Urteil: %+v", fertig.QuantenW.gerechnet())
			}

			danach := knoten(3)
			tot, da := danach.quantenWJetzt().Tote.lies(K)
			if !da || tot.Urteil != urteil || tot.Mensch != pfNBert || danach.quantenWJetzt().Token.hole(K) != nil || danach.quantenWWurzel() != wieder.quantenWWurzel() {
				t.Errorf("nach dem zweiten Neustart: %v %+v", da, tot)
			}
			for a, mikro := range soll {
				konto, err := danach.kontostandVorLesen(context.Background(), a)
				if err != nil {
					t.Fatal(err)
				}
				danach.mu.RLock()
				stand, err := danach.quantenWMikroAnsichtLocked(a, konto)
				danach.mu.RUnlock()
				if err != nil || stand != mikro {
					t.Errorf("%s: %d statt %d, %v", kurzAdresse(a), stand, mikro, err)
				}
			}
			if _, err := danach.quantenWAnnehmen(w.bezahlenTx(y, x)); err == nil {
				t.Error("nach dem Neustart noch einmal bezahlt")
			}
		})
	}
}

// Gutfall: Der Betrag geht an den Empfaenger, der Rest an die Adresse des
// Wechselgelds. Die Vorlage steht im Register und in der Ansicht.
func TestQuantenSZahlen_Gutfall(t *testing.T) {
	w := zahlWelt(t)
	y, x := w.gemessen()
	laden, praeger := zahlLaden(t), w.stand(w.cs, w.praeger)
	tx := w.annehmen(w.vorlegenTx(laden, 2_500_000, qwT0+100, y, x), qwT0+110)
	if !reflect.DeepEqual(tx.QuantenW.gerechnet(), QuantenWAngaben{}) || w.stand(w.cs, quantenWTopfAddr) != zahlWert {
		t.Fatalf("eine Vorlage bewegt kein Geld: %+v", tx.QuantenW.gerechnet())
	}
	reg := w.cs.quantenWJetzt()
	e := reg.Token.hole(w.p.K)
	if v := e.token.Vorlage; v == nil || v.An != laden || v.Betrag != 2_500_000 || v.Wechsel != w.praeger || v.Beginn != qwT0+100 || v.Zeit != qwT0+110 {
		t.Fatalf("Vorlage: %+v", e.token.Vorlage)
	}
	r, err := quantenWRegisterLesen(reg.kodiert())
	if err != nil || r.kodiert() != reg.kodiert() || !reflect.DeepEqual(r.Token.hole(w.p.K), e) {
		t.Fatalf("Register nicht gleich zurueckgelesen: %v", err)
	}
	if v := w.ansicht(); v["vorlage"] != *e.token.Vorlage || v["vorlage_frist"] != qwT0+110+quantenWFristOffen {
		t.Errorf("Ansicht: %v", v)
	}
	g := w.annehmen(w.bezahlenTx(y, x), qwT0+120).QuantenW
	if g.Wert != 2_500_000 || g.WertAn != laden || g.Pfand != 7_500_000 || g.PfandAn != w.praeger || g.Urteil != quantenWUrteilEingeloest {
		t.Fatalf("gerechnet %+v", g.gerechnet())
	}
	if w.stand(w.cs, laden) != 2_500_000 || w.stand(w.cs, w.praeger) != praeger+7_500_000 || w.stand(w.cs, quantenWTopfAddr) != 0 || w.stand(w.nach, laden) != 2_500_000 {
		t.Error("Betrag oder Wechselgeld falsch gebucht")
	}
	if tot, _ := w.cs.quantenWJetzt().Tote.lies(w.p.K); tot != (quantenWTot{Zeit: qwT0, Ende: qwT0 + 120, Urteil: quantenWUrteilEingeloest, Mensch: pfNBert}) {
		t.Errorf("gemerkt %+v", tot)
	}
	for name, tx := range map[string]Transaction{"noch einmal bezahlen": w.bezahlenTx(y, x), "noch einmal vorlegen": w.vorlegenTx(laden, 1, qwT0+100, y, x), "Ablaufen": ablaufTx(w.p.K)} {
		if r := w.regel(tx, qwT0+130); r != "quanten_w_unbekannt" {
			t.Errorf("%s: %q", name, r)
		}
	}
	if r := w.regel(w.zahlungTx(nil), qwT0+130); r != "quanten_w_doppelt" {
		t.Errorf("dasselbe K noch einmal: %q", r)
	}
}

// Der ganze Wert ohne Wechselgeld; und wenn die Umlaufabgabe den Wert seit der
// Vorlage gesenkt hat, bekommt der Empfaenger alles, was noch da ist.
func TestQuantenSZahlen_OhneWechselgeld(t *testing.T) {
	for _, f := range []struct{ topf, betrag, an, rest int64 }{
		{zahlWert, zahlWert, zahlWert, 0}, {zahlWert - 7, zahlWert, zahlWert - 7, 0}, {zahlWert - 7, zahlWert - 8, zahlWert - 8, 1},
	} {
		w := zahlWelt(t)
		y, x := w.gemessen()
		laden := zahlLaden(t)
		w.annehmen(w.vorlegenTx(laden, f.betrag, qwT0+100, y, x), qwT0+110)
		w.fwGuthaben(quantenWTopfAddr, f.topf)
		g := w.annehmen(w.bezahlenTx(y, x), qwT0+120).QuantenW
		if g.Wert != f.an || g.Pfand != f.rest || (g.PfandAn != "") != (f.rest > 0) || w.stand(w.cs, laden) != f.an || w.stand(w.cs, quantenWTopfAddr) != 0 {
			t.Errorf("Topf %d, Betrag %d: %+v", f.topf, f.betrag, g.gerechnet())
		}
	}
}

// MISSBRAUCH: Nur eine Vorlage mit gueltiger Unterschrift der Inhaberin ueber genau
// diese Werte gilt. Eine abgewiesene aendert nichts.
func TestQuantenSZahlen_VorlageMissbrauch(t *testing.T) {
	w := zahlWelt(t)
	y, x := w.gemessen()
	laden, dieb := zahlLaden(t), w.anna
	z := qwT0 + 5000
	gut := func() *quantenSVorlage {
		v := &quantenSVorlage{An: laden, Betrag: 2_500_000, Wechsel: w.praeger, Beginn: z}
		v.Bindung = quantenSBindung(w.p.K, v, y, x, zahlSalz)
		return v
	}
	for beginn, soll := range map[int64]bool{-1: false, 0: false, 1: true} {
		if quantenSVorlageZeitOk(beginn, 1) != soll {
			t.Fatalf("Beginn %d zur Zeit 1: %v", beginn, !soll)
		}
	}
	vorher := w.cs.quantenWJetzt().kodiert()
	// Von der Inhaberin unterschrieben, aber keine Vorlage, die zaehlt.
	for name, f := range map[string]struct {
		aendern func(v *quantenSVorlage)
		regel   string
	}{
		"ohne Betrag":              {func(v *quantenSVorlage) { v.Betrag = 0 }, "quanten_w_form"},
		"negativer Betrag":         {func(v *quantenSVorlage) { v.Betrag = -1 }, "quanten_w_form"},
		"mehr als der Wert":        {func(v *quantenSVorlage) { v.Betrag = zahlWert + 1 }, "quanten_w_form"},
		"ohne Empfaenger":          {func(v *quantenSVorlage) { v.An = "" }, "quanten_w_form"},
		"an den Topf":              {func(v *quantenSVorlage) { v.An = quantenWTopfAddr }, "quanten_w_form"},
		"an das Grundeinkommen":    {func(v *quantenSVorlage) { v.An = ubiPoolAddr }, "quanten_w_form"},
		"Empfaenger gross":         {func(v *quantenSVorlage) { v.An = "0x" + strings.ToUpper(laden[2:]) }, "quanten_w_form"},
		"ohne Wechseladresse":      {func(v *quantenSVorlage) { v.Wechsel = "" }, "quanten_w_form"},
		"Wechselgeld an den Topf":  {func(v *quantenSVorlage) { v.Wechsel = quantenWPfandAddr }, "quanten_w_form"},
		"Bindung zu kurz":          {func(v *quantenSVorlage) { v.Bindung = v.Bindung[1:] }, "quanten_w_form"},
		"Bindung gross":            {func(v *quantenSVorlage) { v.Bindung = strings.Repeat("AB", 32) }, "quanten_w_form"},
		"ohne Beginn":              {func(v *quantenSVorlage) { v.Beginn = 0 }, "quanten_w_zeit"},
		"Beginn zu weit voraus":    {func(v *quantenSVorlage) { v.Beginn = z + quantenWVoraus + 1 }, "quanten_w_zeit"},
		"Beginn zu lange her":      {func(v *quantenSVorlage) { v.Beginn = z - quantenSVorlageGilt - 1 }, "quanten_w_zeit"},
		"Beginn gerade noch":       {func(v *quantenSVorlage) { v.Beginn = z - quantenSVorlageGilt }, ""},
		"Beginn weit genug voraus": {func(v *quantenSVorlage) { v.Beginn = z + quantenWVoraus }, ""},
		"der ganze Wert":           {func(v *quantenSVorlage) { v.Betrag = zahlWert }, ""},
		"ohne Aenderung":           {func(v *quantenSVorlage) {}, ""},
	} {
		v := gut()
		f.aendern(v)
		if r := w.regel(w.vorlageTx(v, w.praeger), z); r != f.regel {
			t.Errorf("%s: %q, erwartet %q", name, r, f.regel)
		}
	}
	// Nach dem Unterschreiben geaendert oder von jemand anderem unterschrieben.
	for name, aendern := range map[string]func(tx *Transaction){
		"anderer Empfaenger":  func(tx *Transaction) { tx.QuantenW.An = dieb },
		"anderer Betrag":      func(tx *Transaction) { tx.QuantenW.Betrag++ },
		"anderes Wechselgeld": func(tx *Transaction) { tx.QuantenW.Wechsel = dieb },
		"anderer Beginn":      func(tx *Transaction) { tx.DistributionAt++ },
		"andere Bindung":      func(tx *Transaction) { tx.QuantenW.Bindung = strings.Repeat("ab", 32) },
		"von jemand anderem":  func(tx *Transaction) { *tx = w.vorlageTx(gut(), dieb) },
		"ohne Unterschrift":   func(tx *Transaction) { tx.QuantenW.WalletSig = "" },
		"Unterschrift fuer K2": func(tx *Transaction) {
			tx.QuantenW.WalletSig = personalSign(t, w.keys[w.praeger], quantenSVorlageNachricht(strings.Repeat("ab", 32), gut()))
		},
	} {
		tx := w.vorlageTx(gut(), w.praeger)
		aendern(&tx)
		if r := w.regel(tx, z); r != "quanten_w_unterschrift" {
			t.Errorf("%s: %q", name, r)
		}
	}
	for name, aendern := range map[string]func(tx *Transaction){
		"mit Wallet": func(tx *Transaction) { tx.Wallet = w.praeger },
		"mit Index":  func(tx *Transaction) { tx.QuantenW.Index = 1 },
		"mit y":      func(tx *Transaction) { tx.QuantenW.Y = "1" },
		"mit Werten": func(tx *Transaction) { tx.QuantenW.Werte = "00" },
	} {
		tx := w.vorlageTx(gut(), w.praeger)
		aendern(&tx)
		if r := w.regel(tx, z); r != "quanten_w_form" {
			t.Errorf("%s: %q", name, r)
		}
	}
	if w.cs.quantenWJetzt().kodiert() != vorher {
		t.Fatal("eine abgewiesene Vorlage hat das Register geaendert")
	}
	// Je Token genau eine, auch nicht dieselbe noch einmal.
	w.annehmen(w.vorlageTx(gut(), w.praeger), z)
	for name, tx := range map[string]Transaction{"dieselbe": w.vorlageTx(gut(), w.praeger), "eine andere": w.vorlegenTx(w.bert, 1, z, y, x)} {
		for _, zeit := range []int64{z + 1, z + quantenWFristOffen + 1} {
			tx.DistributionAt = zeit
			if r := w.regel(tx, zeit); r != "quanten_s_vorlage" {
				t.Errorf("%s nach %d s: %q", name, zeit-z, r)
			}
		}
	}
	// Ein bisheriger Token und ein unbekanntes K haben keine Vorlage.
	w.annehmen(w.menschToken(1), qwT0+1)
	for name, tx := range map[string]Transaction{"Vorlage": w.vorlegenTx(laden, 1, z, y, x), "Bezahlen": w.bezahlenTx(y, x)} {
		if r := w.regel(tx, z); r != "quanten_s_zahlung" {
			t.Errorf("%s zu einem bisherigen Token: %q", name, r)
		}
		tx.QuantenW.K = strings.Repeat("cd", 32)
		if r := w.regel(tx, z); r != "quanten_w_unbekannt" {
			t.Errorf("%s zu einem unbekannten K: %q", name, r)
		}
	}
}

// MISSBRAUCH: Wer den Schluessel hat, aber nicht gemessen hat, bekommt vor dem Ende
// der Laufzeit nichts, weder an seine Adresse noch in die Wallet, die er auch
// oeffnen kann. Der Token bleibt liegen, bis ihn das Ablaufen an die Wallet gibt,
// die der Mensch dann hat.
func TestQuantenSZahlen_NurDerSchluessel(t *testing.T) {
	for _, f := range []struct {
		name string
		y, x func(w *qsWelt) string
	}{
		{"Nullen", func(w *qsWelt) string { return strings.Repeat("0", w.p.n) }, func(w *qsWelt) string { return strings.Repeat("0", w.p.n) }},
		{"y stimmt, x geraten", func(w *qsWelt) string { return qsBits(w.p.basen) }, func(w *qsWelt) string { return strings.Repeat("01", w.p.n/2) }},
	} {
		t.Run(f.name, func(t *testing.T) {
			w := zahlWelt(t)
			dieb, praeger := zahlLaden(t), w.stand(w.cs, w.praeger)
			w.annehmen(w.vorlegenTx(dieb, zahlWert, qwT0+100, f.y(w), f.x(w)), qwT0+100)
			vorher := w.cs.quantenWJetzt().kodiert()
			ende := qwT0 + quantenWLaufzeit
			for _, zeit := range []int64{qwT0 + 101, qwT0 + 101 + quantenWFristOffen, ende} {
				if r := w.regel(w.bezahlenTx(f.y(w), f.x(w)), zeit); r != "quanten_s_nicht_bestanden" {
					t.Errorf("um %d: %q", zeit, r)
				}
				if r := w.regel(ablaufTx(w.p.K), zeit); r != "quanten_w_frist" {
					t.Errorf("Ablaufen um %d: %q", zeit, r)
				}
			}
			if w.cs.quantenWJetzt().kodiert() != vorher || w.stand(w.cs, w.praeger) != praeger || w.stand(w.cs, dieb) != 0 {
				t.Fatal("ein Fehlschlag hat etwas bewegt")
			}
			neu := w.alsPraeger(true) // die Inhaberin ist umgezogen
			w.nullifier(pfNBert, neu)
			vor := w.stand(w.cs, neu)
			if g := w.annehmen(ablaufTx(w.p.K), ende+1).QuantenW; g.WertAn != neu || w.stand(w.cs, neu) != vor+zahlWert {
				t.Errorf("Ablaufen: %+v", g.gerechnet())
			}
		})
	}
}

// Zu wenige Treffer beweisen nichts, auch wenn keiner falsch ist.
func TestQuantenSZahlen_ZuWenigeTreffer(t *testing.T) {
	for _, treffer := range []int{0, quantenWMinTreffer - 1, quantenWMinTreffer} {
		w := zahlWelt(t)
		y, x := make([]int, w.p.n), slices.Clone(w.p.bits)
		for i := range y {
			y[i] = 1 - w.p.basen[i]
			if i < treffer {
				y[i] = w.p.basen[i]
			}
		}
		w.annehmen(w.vorlegenTx(zahlLaden(t), 1, qwT0+100, qsBits(y), qsBits(x)), qwT0+100)
		soll := "quanten_s_nicht_bestanden"
		if treffer == quantenWMinTreffer {
			soll = ""
		}
		if r := w.regel(w.bezahlenTx(qsBits(y), qsBits(x)), qwT0+101); r != soll {
			t.Errorf("%d Treffer: %q, erwartet %q", treffer, r, soll)
		}
	}
}

// MISSBRAUCH: Offenlegen gilt nur mit genau dem, was die Vorlage bindet, und mit den
// Werten der Ausgabe. Nichts davon aendert etwas; danach geht es richtig.
func TestQuantenSZahlen_OffenlegenMissbrauch(t *testing.T) {
	w := zahlWelt(t)
	y, x := w.gemessen()
	if r := w.regel(w.bezahlenTx(y, x), qwT0+100); r != "quanten_s_vorlage" {
		t.Errorf("ohne Vorlage: %q", r)
	}
	laden := zahlLaden(t)
	w.annehmen(w.vorlegenTx(laden, 2_500_000, qwT0+100, y, x), qwT0+100)
	vorher := w.cs.quantenWJetzt().kodiert()
	werte := w.zahlWerte()
	je := quantenSWertZeichen
	zuGross := fmt.Sprintf("%032x", new(big.Int).Lsh(big.NewInt(1), quantenWSalzBits+2))
	for name, f := range map[string]struct {
		aendern func(q *QuantenWAngaben)
		regel   string
	}{
		"ein Bit von y anders":   {func(q *QuantenWAngaben) { q.Y = umkehren(y, 5) }, "quanten_s_bindung"},
		"ein Bit von x anders":   {func(q *QuantenWAngaben) { q.X = umkehren(x, 5) }, "quanten_s_bindung"},
		"y und x vertauscht":     {func(q *QuantenWAngaben) { q.Y, q.X = x, y }, "quanten_s_bindung"},
		"anderes Salz":           {func(q *QuantenWAngaben) { q.Salz = strings.Repeat("5b", 32) }, "quanten_s_bindung"},
		"Salz zu kurz":           {func(q *QuantenWAngaben) { q.Salz = "5a" }, "quanten_w_form"},
		"ohne Salz":              {func(q *QuantenWAngaben) { q.Salz = "" }, "quanten_w_form"},
		"y zu kurz":              {func(q *QuantenWAngaben) { q.Y = y[1:] }, "quanten_w_form"},
		"x zu lang":              {func(q *QuantenWAngaben) { q.X = x + "0" }, "quanten_w_form"},
		"y ohne Bits":            {func(q *QuantenWAngaben) { q.Y = strings.Repeat("2", w.p.n) }, "quanten_w_form"},
		"ein Wert weniger":       {func(q *QuantenWAngaben) { q.Werte = werte[je:] }, "quanten_w_form"},
		"ein Wert mehr":          {func(q *QuantenWAngaben) { q.Werte = werte + werte[:je] }, "quanten_w_form"},
		"ein Zeichen weniger":    {func(q *QuantenWAngaben) { q.Werte = werte[1:] }, "quanten_w_form"},
		"Werte gross":            {func(q *QuantenWAngaben) { q.Werte = strings.ToUpper(werte) }, "quanten_w_form"},
		"ohne Werte":             {func(q *QuantenWAngaben) { q.Werte = "" }, "quanten_w_form"},
		"ein Wert zu gross":      {func(q *QuantenWAngaben) { q.Werte = zuGross + werte[je:] }, "quanten_w_form"},
		"ein Wert anders":        {func(q *QuantenWAngaben) { q.Werte = werte[je:2*je] + werte[je:] }, "quanten_s_wurzel"},
		"zwei Werte vertauscht":  {func(q *QuantenWAngaben) { q.Werte = werte[je:2*je] + werte[:je] + werte[2*je:] }, "quanten_s_wurzel"},
		"mit Unterschrift":       {func(q *QuantenWAngaben) { q.WalletSig = "0x" }, "quanten_w_form"},
		"mit Empfaenger":         {func(q *QuantenWAngaben) { q.An = laden }, "quanten_w_form"},
		"ohne Aenderung":         {func(q *QuantenWAngaben) {}, ""},
		"einzelner Wert in Form": {func(q *QuantenWAngaben) { q.Werte = strings.Repeat("0", len(werte)) }, "quanten_s_wurzel"},
	} {
		tx := w.bezahlenTx(y, x)
		f.aendern(tx.QuantenW)
		if r := w.regel(tx, qwT0+110); r != f.regel {
			t.Errorf("%s: %q, erwartet %q", name, r, f.regel)
		}
	}
	for name, aendern := range map[string]func(tx *Transaction){
		"mit Wallet": func(tx *Transaction) { tx.Wallet = laden },
		"mit Zeit":   func(tx *Transaction) { tx.DistributionAt = qwT0 + 110 },
	} {
		tx := w.bezahlenTx(y, x)
		aendern(&tx)
		if r := w.regel(tx, qwT0+110); r != "quanten_w_form" && r != "quanten_w_zeit" {
			t.Errorf("%s: %q", name, r)
		}
	}
	if w.cs.quantenWJetzt().kodiert() != vorher {
		t.Error("ein Fehlversuch hat das Register geaendert")
	}
	w.annehmen(w.bezahlenTx(y, x), qwT0+110)
}

// MISSBRAUCH: Der Dieb liest die Bindung einer noch nicht gebuchten Vorlage mit und
// setzt sie unter seine eigene. Legt die Inhaberin offen, oeffnet das seine Vorlage
// nicht: Die Bindung nennt auch Empfaenger, Betrag, Wechselgeld und Beginn.
func TestQuantenSZahlen_KopierteBindung(t *testing.T) {
	for name, aendern := range map[string]func(v *quantenSVorlage, dieb string){
		"Empfaenger":  func(v *quantenSVorlage, dieb string) { v.An = dieb },
		"Betrag":      func(v *quantenSVorlage, dieb string) { v.Betrag = 1 },
		"Wechselgeld": func(v *quantenSVorlage, dieb string) { v.Wechsel = dieb },
		"Beginn":      func(v *quantenSVorlage, dieb string) { v.Beginn++ },
	} {
		w := zahlWelt(t)
		y, x := w.gemessen()
		v := &quantenSVorlage{An: zahlLaden(t), Betrag: 2_500_000, Wechsel: w.praeger, Beginn: qwT0 + 100}
		v.Bindung = quantenSBindung(w.p.K, v, y, x, zahlSalz)
		aendern(v, w.anna)
		w.annehmen(w.vorlageTx(v, w.praeger), qwT0+100) // der Dieb hat den Schluessel
		if r := w.regel(w.bezahlenTx(y, x), qwT0+110); r != "quanten_s_bindung" {
			t.Errorf("%s: %q", name, r)
		}
	}
	w := zahlWelt(t)
	v := &quantenSVorlage{An: w.anna, Betrag: 1, Wechsel: w.bert, Beginn: 1}
	if quantenSBindung(w.p.K, v, "0", "1", zahlSalz) == quantenSBindung(strings.Repeat("ab", 32), v, "0", "1", zahlSalz) {
		t.Error("die Bindung nennt den Token nicht")
	}
}

// Bis genau 30 Minuten nach der Vorlage zahlt der Token. Danach geht der ganze Wert
// an die Wallet, die der Mensch jetzt hat, auch nach dem Ende der Laufzeit. Eine
// Vorlage am letzten Tag behaelt ihre Frist; das Ablaufen wartet so lange.
func TestQuantenSZahlen_Frist(t *testing.T) {
	ende := qwT0 + quantenWLaufzeit
	for _, f := range []struct {
		name            string
		vorlage, zeigen int64
		urteil          string
	}{
		{"letzte Sekunde", qwT0 + 100, qwT0 + 100 + quantenWFristOffen, quantenWUrteilEingeloest},
		{"eine Sekunde zu spaet", qwT0 + 100, qwT0 + 101 + quantenWFristOffen, quantenWUrteilZurueck},
		{"am letzten Tag", ende, ende + quantenWFristOffen, quantenWUrteilEingeloest},
		{"nach allem", ende, ende + 1 + quantenWFristOffen, quantenWUrteilZurueck},
	} {
		t.Run(f.name, func(t *testing.T) {
			w := zahlWelt(t)
			y, x := w.gemessen()
			laden, alt := zahlLaden(t), w.praeger
			w.annehmen(w.vorlegenTx(laden, 2_500_000, f.vorlage, y, x), f.vorlage)
			neu := w.alsPraeger(true)
			w.nullifier(pfNBert, neu)
			altVorher, neuVorher := w.stand(w.cs, alt), w.stand(w.cs, neu)
			if f.vorlage == ende {
				if r := w.regel(ablaufTx(w.p.K), ende+quantenWFristOffen); r != "quanten_w_gebunden" {
					t.Errorf("Ablaufen in der Frist: %q", r)
				}
				if r := w.regel(ablaufTx(w.p.K), ende+quantenWFristOffen+1); r != "" {
					t.Errorf("Ablaufen nach der Frist: %q", r)
				}
			}
			g := w.annehmen(w.bezahlenTx(y, x), f.zeigen).QuantenW
			if g.Urteil != f.urteil {
				t.Fatalf("gerechnet %+v", g.gerechnet())
			}
			if f.urteil == quantenWUrteilEingeloest {
				if w.stand(w.cs, laden) != 2_500_000 || w.stand(w.cs, alt) != altVorher+7_500_000 {
					t.Error("nicht bezahlt")
				}
				return
			}
			if g.Wert != zahlWert || g.WertAn != neu || g.Pfand != 0 || w.stand(w.cs, laden) != 0 || w.stand(w.cs, alt) != altVorher || w.stand(w.cs, neu) != neuVorher+zahlWert {
				t.Errorf("zurueck: %+v", g.gerechnet())
			}
			kodiert := w.cs.quantenWJetzt().kodiert()
			if r, err := quantenWRegisterLesen(kodiert); err != nil || r.kodiert() != kodiert || !strings.Contains(kodiert, `"urteil":"zurueck"`) {
				t.Errorf("Register: %v", err)
			}
			if s := w.cs.quantenWStand(context.Background(), time.Unix(f.zeigen+30, 0)); s == nil || s.Zurueck != 1 || s.UrteilOffen != 0 || s.Eingeloest != 0 || len(s.Zuletzt) != 1 {
				t.Errorf("oeffentlicher Stand: %+v", s)
			}
			if _, err := quantenWRegisterLesen(strings.Replace(kodiert, `,"mensch":"`+pfNBert+`"`, "", 1)); err == nil {
				t.Error("„zurueck“ ohne Mensch angenommen")
			}
		})
	}
	w := zahlWelt(t)
	y, x := w.gemessen()
	if r := w.regel(w.vorlegenTx(w.bert, 1, ende+1, y, x), ende+1); r != "quanten_w_abgelaufen" {
		t.Errorf("Vorlage nach dem Ende: %q", r)
	}
	w.annehmen(w.vorlegenTx(w.bert, 1, qwT0+100, y, x), qwT0+100)
	w.nullifier(pfNBert, "")
	if r := w.regel(w.bezahlenTx(y, x), qwT0+101+quantenWFristOffen); r != "quanten_w_empfaenger" {
		t.Errorf("zurueck ohne Wallet: %q", r)
	}
}

// MISSBRAUCH: Was gebucht wird, rechnet jeder Knoten selbst; ein Block, der etwas
// anderes nennt, ist falsch. Zurueckdatieren holt eine verspaetete Offenlegung
// nicht in die Frist.
func TestQuantenSZahlen_FalscherBlock(t *testing.T) {
	w := zahlWelt(t)
	y, x := w.gemessen()
	laden := zahlLaden(t)
	z := qwT0 + 100
	w.annehmen(w.vorlegenTx(laden, 2_500_000, z, y, x), z)
	echt := func() Transaction {
		tx := w.bezahlenTx(y, x)
		q := tx.QuantenW
		q.Wert, q.WertAn, q.Pfand, q.PfandAn, q.Urteil = 2_500_000, laden, 7_500_000, w.praeger, quantenWUrteilEingeloest
		tx.BuchAt = z + quantenWFristOffen
		return tx
	}
	for name, aendern := range map[string]func(tx *Transaction){
		"anderer Empfaenger":  func(tx *Transaction) { tx.QuantenW.WertAn = w.anna },
		"mehr Wert":           func(tx *Transaction) { tx.QuantenW.Wert++ },
		"weniger Wechselgeld": func(tx *Transaction) { tx.QuantenW.Pfand-- },
		"anderes Wechselgeld": func(tx *Transaction) { tx.QuantenW.PfandAn = w.anna },
		"anderes Urteil":      func(tx *Transaction) { tx.QuantenW.Urteil = quantenWUrteilZurueck },
		"spaeter gebucht":     func(tx *Transaction) { tx.BuchAt++ },
	} {
		tx := echt()
		aendern(&tx)
		if err := w.nachspielen(tx, tx.BuchAt+7); err == nil {
			t.Errorf("%s: angenommen", name)
		}
	}
	for _, tx := range []Transaction{echt(), w.vorlegenTx(laden, 1, z, y, x)} {
		if tx.BuchAt == 0 {
			tx.BuchAt = z
		}
		if _, ok := quantenWBuchZeit(tx.Type, tx.BuchAt, tx.BuchAt+quantenSBestellBuchSpiel); !ok {
			t.Errorf("%s: zwei Minuten vor dem Block nicht erlaubt", tx.Type)
		}
		if err := w.nachspielen(tx, tx.BuchAt+quantenSBestellBuchSpiel+1); err == nil || !strings.Contains(err.Error(), "gebucht um") {
			t.Errorf("%s: weiter zurueckdatiert: %v", tx.Type, err)
		}
	}
	if err := w.nachspielen(echt(), z+quantenWFristOffen+quantenSBestellBuchSpiel); err != nil {
		t.Errorf("der richtige Block wird abgewiesen: %v", err)
	}
}

// MISSBRAUCH: Ein Peer liefert ein Register mit einer Vorlage, die die Kette nie
// schreibt.
func TestQuantenSZahlen_RegisterLesen(t *testing.T) {
	w := zahlWelt(t)
	y, x := w.gemessen()
	w.annehmen(w.vorlegenTx(w.bert, 2_500_000, qwT0+100, y, x), qwT0+100)
	gut := w.cs.quantenWJetzt().Token.hole(w.p.K).form(w.p.K)
	lesen := func(f quantenWSTokenForm, aendern func(v *quantenSVorlage)) error {
		v := *gut.Vorlage
		aendern(&v)
		f.Vorlage = &v
		_, err := quantenWSTokenLesen(f)
		return err
	}
	if err := lesen(gut, func(*quantenSVorlage) {}); err != nil {
		t.Fatal(err)
	}
	for name, aendern := range map[string]func(v *quantenSVorlage){
		"an den Topf":           func(v *quantenSVorlage) { v.An = quantenWTopfAddr },
		"ohne Wechselgeld":      func(v *quantenSVorlage) { v.Wechsel = "" },
		"ohne Betrag":           func(v *quantenSVorlage) { v.Betrag = 0 },
		"ohne Bindung":          func(v *quantenSVorlage) { v.Bindung = "" },
		"ohne Zeit":             func(v *quantenSVorlage) { v.Zeit = 0 },
		"ohne Beginn":           func(v *quantenSVorlage) { v.Beginn = 0 },
		"Zeit weit nach Beginn": func(v *quantenSVorlage) { v.Zeit = v.Beginn + quantenSVorlageGilt + 1 },
		"Zeit weit vor Beginn":  func(v *quantenSVorlage) { v.Zeit = v.Beginn - quantenWVoraus - 1 },
		"nach dem Ende":         func(v *quantenSVorlage) { v.Zeit = qwT0 + quantenWLaufzeit + 1; v.Beginn = v.Zeit },
		"im Endlosen":           func(v *quantenSVorlage) { v.Zeit = 1<<63 - 1; v.Beginn = v.Zeit },
	} {
		if err := lesen(gut, aendern); err == nil {
			t.Errorf("%s: angenommen", name)
		}
	}
	w.annehmen(w.menschToken(1), qwT0+2)
	if err := lesen(w.cs.quantenWJetzt().Token.hole(w.p.K).form(w.p.K), func(*quantenSVorlage) {}); err == nil {
		t.Error("ein bisheriger Token mit Vorlage angenommen")
	}
}

// Ueber die echte Annahme und den Endpunkt: Empfaenger, Wechselgeld und die Wallet
// des Menschen sind vorher gesperrt, der zweite Knoten spielt nach. Vor dem
// Stichtag gibt es beide Arten nicht.
func TestQuantenSZahlen_AnnahmeUndStichtag(t *testing.T) {
	w := zahlungWelt(t)
	quantenWAbOverride.Store(1)
	quantenSPfaenderAbOverride.Store(1)
	w.annehmen(w.zahlungTx(nil), qwT0+1)
	w.fwSetzen(func(r *quantenWRegister) { // quantenWAnnehmen rechnet mit der echten Zeit
		e := r.Token.hole(w.p.K).tiefeKopie()
		e.Zeit = nowUnix() - 100
		r.Token.setze(w.p.K, e)
	})
	y, x := w.gemessen()
	laden := zahlLaden(t)
	fertig, err := w.cs.quantenWAnnehmen(w.vorlegenTx(laden, 2_500_000, nowUnix(), y, x))
	if err != nil {
		t.Fatalf("Vorlage: %v", err)
	}
	if err := w.nachspielen(fertig, fertig.BuchAt+3); err != nil {
		t.Fatalf("Vorlage nachspielen: %v", err)
	}
	neu := zahlLaden(t)
	alt := w.praeger
	w.nullifier(pfNBert, neu)
	tx := w.bezahlenTx(y, x)
	if k := w.cs.quantenWVorabKonten(&tx); !slices.Contains(k, laden) || !slices.Contains(k, alt) || !slices.Contains(k, neu) {
		t.Errorf("vorher gesperrt: %v", k)
	}
	if fertig, err = w.cs.quantenWAnnehmen(tx); err != nil || fertig.QuantenW.WertAn != laden || w.stand(w.cs, laden) != 2_500_000 {
		t.Fatalf("Bezahlen: %v %+v", err, fertig.QuantenW.gerechnet())
	}
	if k := quantenWKonten(&fertig); !slices.Contains(k, laden) || !slices.Contains(k, alt) {
		t.Errorf("beim Nachspielen gesichert: %v", k)
	}
	if err := w.nachspielen(fertig, fertig.BuchAt+3); err != nil || w.stand(w.nach, laden) != 2_500_000 {
		t.Fatalf("Bezahlen nachspielen: %v", err)
	}
	rufen := func(art string) (int, string) {
		rec := httptest.NewRecorder()
		(&APIServer{state: w.cs}).handleQuantenW(art)(rec, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"quanten_w":{"k":"`+w.p.K+`"}}`)))
		return rec.Code, rec.Body.String()
	}
	for _, art := range []string{quantenSVorlegenTxArt, quantenSBezahlenTxArt} {
		if code, text := rufen(art); code == http.StatusOK || strings.Contains(text, "not active") {
			t.Errorf("%s ohne Angaben: %d %s", art, code, text)
		}
		if bekannteTxArt(art, 0) || !bekannteTxArt(art, qwT0) {
			t.Errorf("%s gilt nicht ab dem Stichtag", art)
		}
		quantenSZahlungAbOverride.Store(0)
		if code, text := rufen(art); code != http.StatusConflict || !strings.Contains(text, "payment tokens not active") || bekannteTxArt(art, qwT0) {
			t.Errorf("%s schlafend: %d %s", art, code, text)
		}
		quantenSZahlungAbOverride.Store(1)
	}
}

// Die groesste erlaubte Offenlegung passt durch die Weiterleitung an den Leiter
// und durch die Grenze des Endpunkts.
func TestQuantenSZahlen_Groesse(t *testing.T) {
	bits := strings.Repeat("1", quantenSZahlungStellen)
	hash := strings.Repeat("ab", 32)
	roh, err := json.Marshal(map[string]interface{}{"wallet": "", "zeit": 0, "quanten_w": QuantenWAngaben{K: hash, Werte: strings.Repeat("0", quantenSZahlungStellen*quantenSWertZeichen), Y: bits, X: bits, Salz: hash}})
	if err != nil || len(roh) > 64<<10 || len(roh) > quantenWKoerperMax {
		t.Fatalf("%d Byte, %v", len(roh), err)
	}
}
