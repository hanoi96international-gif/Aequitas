package keeper

// QK3c: ZAHLEN MIT EINEM TOKEN (schlafend, Stichtag in quanten_s_zahlung.go)
//
// Spezifikation: forschung/quantengeld/s_zahlung.py (Pruefvektor
// testdata/quanten_s_zahlung_vektor.json); Einordnung:
// forschung/quantengeld/UMSTELLUNG.md, 3.4.
//
//   - quanten_w_s_vorlegen: Die Inhaberin nennt Empfaenger, Betrag, Adresse des
//     Wechselgelds, Beginn (DistributionAt) und eine Bindung: den Hash ueber all
//     das, ein Salz, ihre Basen y und Ergebnisse x. y und x nennt sie nicht. Es
//     zaehlt nur ihre Unterschrift, einreichen darf jeder. Bewegt kein Geld.
//     Je Token gibt es genau eine Vorlage, fuer immer.
//   - quanten_w_s_bezahlen: alle Werte der Validatoren, dazu y, x und das Salz,
//     in einer Transaktion und ohne Unterschrift. Die Kette rechnet die Bindung
//     und die Wurzel der Ausgabe neu und zaehlt alle Stellen.
//
// WAS DANN GESCHIEHT
//   - Bestanden, bis quantenWFristOffen nach der Vorlage: der Betrag an den
//     Empfaenger, der Rest an die Adresse des Wechselgelds.
//   - Bestanden, aber spaeter: der ganze Wert zurueck an die Wallet, die der
//     Mensch hinter dem Ausgeber jetzt hat.
//     Wer Bloecke erzeugt, kann die Zeit je Block um bis zu zwei Minuten
//     zurueckstellen und die Buchzeit bis eine Minute nach vorn (quantenWBuchZeit,
//     zeitstempelRueckdatiert): Es gilt das Urteil der Kette, nicht die Uhr. App
//     und Dienst legen darum frueh offen.
//   - Nicht bestanden: Die Transaktion ist abgewiesen, nichts geschieht. Der
//     Token bleibt liegen, und sein Wert geht am Ende der Laufzeit zurueck
//     (quanten_w_laufzeit.go).
//
// WARUM EIN FEHLSCHLAG NICHTS ZURUECKZAHLT: Die Rueckgabe geht in die Wallet, und
// die oeffnet derselbe Schluessel. Wer ihn gestohlen hat, legte sonst Nullen vor
// und haette den Wert als Guthaben. So kommt vor dem Ende der Laufzeit nur
// etwas heraus, wenn die Messung besteht.
//
// WARUM DIE BINDUNG AUCH DIE ZAHLUNG NENNT: Sonst kopierte der Dieb sie in eine
// eigene Vorlage und wartete, bis die Inhaberin y und x offenlegt.
//
// GRENZE: y, x und die Werte duerfen erst bekannt werden, wenn die Vorlage
// endgueltig ist. Das kann die Kette nicht pruefen; darauf achten der Dienst der
// Validatoren und die App (QK3d).

import (
	"context"
	"encoding/hex"
	"fmt"
	"math/big"
	"reflect"
)

const (
	quantenSVorlegenTxArt = "quanten_w_s_vorlegen"
	quantenSBezahlenTxArt = "quanten_w_s_bezahlen"

	quantenSDomZahlung = "aequitas-quanten-s-zahlung-v1"

	// quantenSVorlageGilt: so lange nach ihrem Beginn nimmt die Kette eine Vorlage
	// an. Davor hoechstens quantenWVoraus.
	quantenSVorlageGilt int64 = 3600

	// quantenSWertZeichen: ein Wert der Validatoren in quanten_w_s_bezahlen, Hex.
	quantenSWertZeichen = 32
)

func istQuantenSZahlungTxArt(t string) bool {
	return t == quantenSVorlegenTxArt || t == quantenSBezahlenTxArt
}

// quantenSVorlage: die Vorlage eines Tokens fuer Zahlungen, wie sie auch im
// Register steht. Wird nie geaendert, nur einmal gesetzt.
type quantenSVorlage struct {
	An      string `json:"an"`
	Betrag  int64  `json:"betrag"`
	Wechsel string `json:"wechsel"`
	Beginn  int64  `json:"beginn"`
	Bindung string `json:"bindung"`
	Zeit    int64  `json:"zeit"` // Buchzeit; ab ihr laeuft die Frist
}

// quantenSVorlageZeitOk: Nimmt die Kette eine Vorlage mit diesem Beginn um zeit an?
func quantenSVorlageZeitOk(beginn, zeit int64) bool {
	return beginn > 0 && beginn <= sattAdd(zeit, quantenWVoraus) && zeit <= sattAdd(beginn, quantenSVorlageGilt)
}

// gueltig: Form und Adressen. Den Betrag nach oben begrenzt erst der Wert des
// Tokens. Ob die Vorlage vor der Ausgabe des Tokens gebucht ist, prueft niemand;
// ihre Frist endet dann nur frueher.
func (v *quantenSVorlage) gueltig() bool {
	for _, a := range []string{v.An, v.Wechsel} {
		if !kanonischeAdresse(a) || istSystemAdresse(a) {
			return false
		}
	}
	return v.Betrag > 0 && istHash64(v.Bindung) && quantenSVorlageZeitOk(v.Beginn, v.Zeit)
}

// frist: Bis dahin zahlt die Vorlage an den Empfaenger.
func (v *quantenSVorlage) frist() int64 { return sattAdd(v.Zeit, quantenWFristOffen) }

// quantenSVorlageNachricht: was die Inhaberin unterschreibt.
func quantenSVorlageNachricht(K string, v *quantenSVorlage) string {
	return fmt.Sprintf("%s|chain:%d|%s|%s|%d|%s|%d|%s", quantenSDomZahlung, eingefroreneChainID, K, v.An, v.Betrag, v.Wechsel, v.Beginn, v.Bindung)
}

// quantenSBindung: legt y und x fuer genau diese Zahlung fest (Hex).
func quantenSBindung(K string, v *quantenSVorlage, y, x, salz string) string {
	return quantenWSHash(fmt.Sprintf("%s-bindung|chain:%d|%s|%s|%d|%s|%d|%s|%s|%s", quantenSDomZahlung, eingefroreneChainID, K, v.An, v.Betrag, v.Wechsel, v.Beginn, salz, y, x))
}

func quantenSZahlungNurEigeneFelder(tx *Transaction, q QuantenWAngaben) bool {
	if tx.Type == quantenSVorlegenTxArt {
		q.An, q.Betrag, q.Wechsel, q.Bindung, q.WalletSig, q.PQ = "", 0, "", "", "", nil
	} else {
		q.Werte, q.Y, q.X, q.Salz = "", "", "", ""
		q.Wert, q.WertAn, q.Pfand, q.PfandAn, q.Urteil = 0, "", 0, "", "" // gerechnet; Pfand: das Wechselgeld
	}
	return reflect.DeepEqual(q, QuantenWAngaben{}) && tx.QuantenW.Index == 0 && tx.Wallet == ""
}

// quantenSZahlWerteLesen: genau n Werte zu quantenSWertZeichen Zeichen, ohne Trenner.
func quantenSZahlWerteLesen(s string, n int) ([]*big.Int, bool) {
	if len(s) != n*quantenSWertZeichen || !kleinHex(s) {
		return nil, false
	}
	roh, err := hex.DecodeString(s)
	if err != nil {
		return nil, false
	}
	je := quantenSWertZeichen / 2
	out := make([]*big.Int, n)
	for i := range out {
		if out[i] = new(big.Int).SetBytes(roh[i*je : (i+1)*je]); out[i].BitLen() > quantenWSalzBits+2 {
			return nil, false
		}
	}
	return out, true
}

// offenlegungPruefen: Oeffnen y, x und das Salz die Bindung der Vorlage?
func (e *quantenSToken) offenlegungPruefen(q *QuantenWAngaben) (y, x []int, u quantenWBescheid) {
	y, ok1 := quantenWSBitsLesen(q.Y, e.N)
	x, ok2 := quantenWSBitsLesen(q.X, e.N)
	if !ok1 || !ok2 || !istHash64(q.Salz) {
		return nil, nil, quantenWBefund("quanten_w_form", "Bezahlen: y, x (je %d Bits) oder Salz", e.N)
	}
	if quantenSBindung(q.K, e.Vorlage, q.Y, q.X, q.Salz) != e.Vorlage.Bindung {
		return nil, nil, quantenWBefund("quanten_s_bindung", "y, x und Salz oeffnen die Bindung der Vorlage nicht")
	}
	return y, x, quantenWBescheid{}
}

// messungPruefen: Passt die Offenlegung, ergeben die Werte die Wurzel der Ausgabe,
// und passt x an genug Stellen? Leer = bestanden.
func (e *quantenSToken) messungPruefen(q *QuantenWAngaben) quantenWBescheid {
	y, x, u := e.offenlegungPruefen(q)
	if u.regel != "" {
		return u
	}
	werte, ok := quantenSZahlWerteLesen(q.Werte, e.N)
	if !ok {
		return quantenWBefund("quanten_w_form", "Bezahlen: genau %d Werte zu %d Zeichen", e.N, quantenSWertZeichen)
	}
	blaetter := make([][32]byte, e.N)
	treffer, fehler := 0, 0
	for i, w := range werte {
		blaetter[i] = quantenWPruefsumme(q.K, i, w)
		if basis, bit := quantenWZerlegen(w); basis == y[i] {
			treffer++
			if bit != x[i] {
				fehler++
			}
		}
	}
	if quantenWMerkleWurzel(blaetter) != e.Wurzel {
		return quantenWBefund("quanten_s_wurzel", "die Werte ergeben die Wurzel der Ausgabe nicht")
	}
	if quantenWUrteil(treffer, fehler, e.Tol) != quantenWEcht {
		return quantenWBefund("quanten_s_nicht_bestanden", "%d von %d Treffern falsch", fehler, treffer)
	}
	return quantenWBescheid{}
}

// quantenSZahlungBescheidLocked: Vorlegen und Bezahlen. Caller haelt cs.mu.
func (cs *ChainState) quantenSZahlungBescheidLocked(ctx context.Context, tx *Transaction, reg *quantenWRegister, zeit int64) (quantenWBescheid, error) {
	q := tx.QuantenW
	alt := reg.Token.hole(q.K)
	if alt == nil {
		return quantenWBefund("quanten_w_unbekannt", "Token %s ist nicht (mehr) da", q.K[:12]), nil
	}
	if !alt.token.zahlung() {
		return quantenWBefund("quanten_s_zahlung", "%s: nur bei einem Token fuer Zahlungen", tx.Type), nil
	}
	wert := quantenWert(alt.Anteile, cs.quantenWMikroLocked(ctx, quantenWTopfAddr), reg.summeAnteile())
	if tx.Type == quantenSVorlegenTxArt {
		v := &quantenSVorlage{An: q.An, Betrag: q.Betrag, Wechsel: q.Wechsel, Beginn: tx.DistributionAt, Bindung: q.Bindung, Zeit: zeit}
		return alt.vorlegen(q, v, reg, wert, zeit), nil
	}
	return cs.quantenSBezahlenLocked(ctx, q, alt, reg, wert, zeit)
}

func (e *quantenWSEintrag) vorlegen(q *QuantenWAngaben, v *quantenSVorlage, reg *quantenWRegister, wert, zeit int64) quantenWBescheid {
	if e.token.Vorlage != nil {
		return quantenWBefund("quanten_s_vorlage", "Token %s hat schon eine Vorlage", q.K[:12])
	}
	if !v.gueltig() || v.Betrag > wert {
		return quantenWBefund("quanten_w_form", "Vorlage: Empfaenger, Wechselgeld, Bindung oder Betrag (1 bis %d)", wert)
	}
	if err := quantenWUnterschrift(q, quantenSVorlageNachricht(q.K, v), e.token.Inhaber, zeit); err != nil {
		return quantenWBefund("quanten_w_unterschrift", "%s: %v", kurzAdresse(e.token.Inhaber), err)
	}
	neu := e.tiefeKopie()
	neu.token.Vorlage = v
	u := quantenWBescheid{reg: reg.kopie()}
	u.reg.Token.setze(q.K, neu)
	return u
}

func (cs *ChainState) quantenSBezahlenLocked(ctx context.Context, q *QuantenWAngaben, e *quantenWSEintrag, reg *quantenWRegister, wert, zeit int64) (quantenWBescheid, error) {
	v := e.token.Vorlage
	if v == nil {
		return quantenWBefund("quanten_s_vorlage", "Token %s hat keine Vorlage", q.K[:12]), nil
	}
	if u := e.token.messungPruefen(q); u.regel != "" {
		return u, nil
	}
	u := quantenWBescheid{reg: reg.kopie()}
	if zeit > v.frist() {
		konto, n := quantenWMenschKonto(e.Mensch)
		an, err := cs.quantenSEmpfaengerLocked(ctx, konto, n)
		if err != nil {
			return quantenWBescheid{}, err
		}
		if an == "" {
			return quantenWBefund("quanten_w_empfaenger", "der Ausgeber von %s hat keine Wallet", q.K[:12]), nil
		}
		u.felder = QuantenWAngaben{Wert: wert, WertAn: an, Urteil: quantenWUrteilZurueck}
	} else {
		// Die Umlaufabgabe kann den Wert seit der Vorlage gesenkt haben.
		betrag := min(v.Betrag, wert)
		u.felder = QuantenWAngaben{Wert: betrag, WertAn: v.An, Urteil: quantenWUrteilEingeloest}
		if rest := wert - betrag; rest > 0 {
			u.felder.Pfand, u.felder.PfandAn = rest, v.Wechsel
			u.wege = append(u.wege, quantenWWeg{quantenWTopfAddr, v.Wechsel, rest})
		}
	}
	u.wege = append(u.wege, quantenWWeg{quantenWTopfAddr, u.felder.WertAn, u.felder.Wert})
	u.reg.Token.loesche(q.K)
	u.reg.toteMerken(q.K, e.Mensch, e.Zeit, zeit, u.felder.Urteil)
	return u, nil
}
