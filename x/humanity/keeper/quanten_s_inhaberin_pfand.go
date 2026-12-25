package keeper

// PFAND DER INHABERIN (P3, Plan Pfaender in forschung/quantengeld/DEZENTRAL.md;
// Spezifikation forschung/quantengeld/s_pfaender.py, Regel R-P4)
//
// Ab dem Stichtag der Pfaender (quantenSPfaenderAbUnix, wie P4):
//
//   - Die Bindung eines S-Tokens (quanten_w_s_binden) nimmt die Deckung D
//     plus 10 % als Pfand in den Pfandtopf (quantenSIPfandFuer; Entscheidung
//     des Betreibers: D ist der Schaden der zweiten Stelle, die in gutem
//     Glauben angenommen hat, der Aufschlag macht eine Faelschung sicher
//     teuer). Es zahlt die Inhaberin oder ein Pfandgeber, der fuer diesen
//     Token unterschrieben hat (quantenSIPfandBindenLocked). Ohne dieses
//     Guthaben: keine Bindung. Der Eintrag merkt sich Konto und Nullifier
//     dessen, der zahlt (wie P2).
//   - Endet der Token (eingeloest oder tot), haelt der Eintrag die Zeit des
//     Endes fest. Er bleibt, bis das Pfand zurueck ist -- auch nachdem der
//     tote Eintrag aufgeraeumt ist.
//   - Zurueck (neue Art quanten_w_s_ipfand_zurueck, ausloesen darf jeder,
//     ohne Unterschrift): erst NACH Ende + quantenSNachweisFrist, an die
//     Wallet, der der Nullifier dann gehoert (ohne Nullifier an das Konto).
//     Ein Nachweis (P4) nimmt das Pfand vorher an die andere Stelle.
//
// GRENZE: hoechstens quantenSIPfandHoechstens Eintraege (lebende plus tote
// Token); ist das Register voll, wird keine Bindung angenommen (fail-closed).
// Jeder Eintrag bindet sein Pfand (D plus 10 %, D mindestens
// quantenMindestDeckungMik) und braucht einen ausgegebenen Token, und jeder
// darf ein faelliges Pfand zurueckgeben.
//
// ZEIT: "fruehestens nach der Frist" -- eine zurueckdatierte Buchzeit der
// Rueckgabe macht sie nur spaeter moeglich. Das Ende selbst ist aber die
// Buchzeit der letzten Offenlegung (quanten_w_s_offenlegen) und darf
// quantenWBuchSpiel vor dem Block liegen: ein Blockerzeuger kann die Sperre
// damit verkuerzen oder aufheben (Befund B1 in docs/OFFEN.md).

import (
	"context"
	"fmt"
	"reflect"
	"sort"
	"strings"
)

const (
	quantenSIPfandZurueckTxArt = "quanten_w_s_ipfand_zurueck"

	// Zeile in quantenWTabelle (quanten_w_tabelle.go).
	quantenWArtIPfand = "ipfand"

	// So viele Pfaender der Inhaberinnen hoechstens: so viele, wie Token
	// leben und tot gemerkt sein koennen. Geprueft bei der Bindung. Wer die
	// Grenze fuellen will, fuellt damit auch die Toten -- und das haelt die
	// Ausgabe ohnehin an (quantenWToteAufraeumen). Faellige Pfaender kann
	// jeder zurueckgeben, bevor der tote Eintrag aufgeraeumt wird. Eine
	// kleine Grenze (frueher 256) liesse sich mit 256 Token zu je 1 AEQ in
	// 7 Tagen fuellen und sperrte jede Bindung (Sicherheitspruefung #672).
	quantenSIPfandHoechstens = quantenWTokenHoechstens + quantenWToteHoechstens + quantenWNotenHoechstens + quantenWTokenHoechstens
)

// quantenSIPfand: das Pfand der Inhaberin (P3) zu einem Token K. Gezahlt hat
// es die Inhaberin oder ein Pfandgeber (quantenSIPfandBindenLocked).
type quantenSIPfand struct {
	Betrag int64
	Konto  string // wer das Pfand gezahlt hat (Inhaberin oder Pfandgeber)
	N      string // dessen Nullifier ("" = keiner)
	Ende   int64  // 0 = Token laeuft
}

type quantenSIPfandForm struct {
	K      string `json:"k"`
	Betrag int64  `json:"betrag"`
	Konto  string `json:"konto"`
	N      string `json:"n,omitempty"`
	Ende   int64  `json:"ende,omitempty"`
}

func istQuantenSIPfandTxArt(t string) bool { return t == quantenSIPfandZurueckTxArt }

// quantenSIPfandAufschlagProzent: das Pfand der Inhaberin ist die Deckung D
// plus dieser Aufschlag (Betreiber, 26.11.2026: "D + 10 %"). Bei genau D ging
// eine Faelschung fuer die Faelscher plus/minus null aus (Gewinn D, Verlust
// D); so kostet sie sicher 10 % -- es bleibt nichts, um Geloste zu bestechen.
const quantenSIPfandAufschlagProzent = 10

// quantenSIPfandFuer: D + ceil(D * 10 %), gesaettigt.
func quantenSIPfandFuer(deckung int64) int64 {
	a := deckung / 100 * quantenSIPfandAufschlagProzent
	if r := deckung % 100 * quantenSIPfandAufschlagProzent; r > 0 {
		a += (r + 99) / 100
	}
	return sattAdd(deckung, a)
}

// quantenSIPfandNurEigeneFelder: die Rueckgabe traegt nur K (des Tokens).
func quantenSIPfandNurEigeneFelder(tx *Transaction, q QuantenWAngaben) bool {
	q.Pfand, q.PfandAn = 0, ""
	return reflect.DeepEqual(q, QuantenWAngaben{}) && tx.QuantenW.Index == 0 && tx.Wallet == "" && tx.DistributionAt == 0
}

func quantenSIPfandFormen(m map[string]quantenSIPfand) []quantenSIPfandForm {
	if len(m) == 0 {
		return nil
	}
	out := make([]quantenSIPfandForm, 0, len(m))
	for k, p := range m {
		out = append(out, quantenSIPfandForm{K: k, Betrag: p.Betrag, Konto: p.Konto, N: p.N, Ende: p.Ende})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].K < out[j].K })
	return out
}

// quantenSIPfandLesen: fail-closed. r traegt schon Token und Tote. Ein
// laufendes Pfand (Ende 0) gehoert zu einem gebundenen Token, mit Betrag =
// quantenSIPfandFuer(Deckung). Sein Konto ist gedacht als das dessen, der
// gezahlt hat (Inhaberin oder Pfandgeber); geprueft wird nur, dass es
// kanonisch ist und keine Systemadresse. Ein beendetes Pfand gehoert zu
// keinem lebenden Token.
func quantenSIPfandLesen(fs []quantenSIPfandForm, r *quantenWRegister) (map[string]quantenSIPfand, error) {
	if len(fs) > quantenSIPfandHoechstens {
		return nil, fmt.Errorf("quanten_w: %d Pfaender der Inhaberinnen, hoechstens %d", len(fs), quantenSIPfandHoechstens)
	}
	out := make(map[string]quantenSIPfand, len(fs))
	for i, f := range fs {
		if !istHash64(f.K) || (i > 0 && f.K <= fs[i-1].K) || f.Betrag <= 0 || !kanonischeAdresse(f.Konto) || istSystemAdresse(f.Konto) ||
			(f.N != "" && !umzugNullifierKanonisch(f.N)) || f.Ende < 0 {
			return nil, fmt.Errorf("quanten_w: Pfand der Inhaberin %d: Form", i)
		}
		e := r.Token.hole(f.K)
		if f.Ende == 0 {
			// Konto: oben nur auf die Form geprueft (kanonisch, keine Systemadresse).
			if e == nil || e.token.D == "" || quantenSIPfandFuer(e.token.Deckung) != f.Betrag {
				return nil, fmt.Errorf("quanten_w: Pfand der Inhaberin %s: kein gebundener Token dazu", f.K[:12])
			}
		} else if e != nil {
			return nil, fmt.Errorf("quanten_w: Pfand der Inhaberin %s: beendet, aber Token lebt", f.K[:12])
		}
		out[f.K] = quantenSIPfand{Betrag: f.Betrag, Konto: f.Konto, N: f.N, Ende: f.Ende}
	}
	return out, nil
}

const quantenSDomIPfand = "aequitas-quanten-s-ipfand-v1"

// quantenSIPfandNachricht: was der Pfandgeber unterschreibt -- fuer genau
// diesen Token (K), diese Inhaberin und diesen Betrag
// (quantenSIPfandFuer(Deckung)). Eine
// Bindung gibt es je K nur einmal; die Unterschrift passt auf nichts anderes.
func quantenSIPfandNachricht(pfandVon, K, inhaber string, betrag int64) string {
	return fmt.Sprintf("%s|chain:%d|%s|%s|%s|%d", quantenSDomIPfand, eingefroreneChainID, strings.ToLower(pfandVon), K, strings.ToLower(inhaber), betrag)
}

// quantenSIPfandBindenLocked: R-P4 bei der Bindung (ab dem Stichtag). u traegt
// schon das neue Register; das Pfand kommt dazu -- oder ein Befund.
//
// PFANDGEBER: Statt der Inhaberin darf ein anderes Konto das Pfand geben
// (q.PfandVon), mit eigener Unterschrift ueber K, Inhaberin und Betrag
// (q.PfandSig). Gedacht ist das fuer die Menschen-Wallet der Inhaberin, wenn
// ihr Schluessel fuer diesen Token kein Guthaben hat. Geprueft wird nur: Das
// Konto ist kanonisch, keine Systemadresse und nicht die Inhaberin selbst,
// und die Unterschrift passt. Dann gehoert das Pfand ihm: Konto und Nullifier
// sind die des Pfandgebers, die Rueckgabe geht an die Wallet seines
// Nullifiers, ohne Nullifier an sein Konto (quantenSEmpfaengerLocked).
func (cs *ChainState) quantenSIPfandBindenLocked(ctx context.Context, u *quantenWBescheid, q *QuantenWAngaben, wallet string, deckung int64) (quantenWBescheid, error) {
	K := q.K
	betrag := quantenSIPfandFuer(deckung)
	if len(u.reg.IPfand) >= quantenSIPfandHoechstens {
		return quantenWBefund("quanten_w_voll", "zu viele Pfaender von Inhaberinnen (%d)", len(u.reg.IPfand)), nil
	}
	if q.PfandVon != "" || q.PfandSig != "" {
		von := q.PfandVon
		if !kanonischeAdresse(von) || istSystemAdresse(von) || von == wallet {
			return quantenWBefund("quanten_w_form", "Pfandgeber nicht kanonisch, Systemadresse oder die Inhaberin selbst"), nil
		}
		if !kanonischeSignatur(q.PfandSig) || pruefePersonalSignGemerkt(quantenSIPfandNachricht(von, K, wallet, betrag), q.PfandSig, von) != nil {
			return quantenWBefund("quanten_w_unterschrift", "Pfandgeber %s hat nicht fuer diesen Token unterschrieben", kurzAdresse(von)), nil
		}
		wallet = von
	}
	n, mehrere, err := cs.quantenSNullifierVonLocked(ctx, wallet)
	if err != nil {
		return quantenWBescheid{}, err
	}
	if mehrere || (n != "" && !umzugNullifierKanonisch(n)) {
		return quantenWBefund("quanten_s_pfand_mensch", "%s: Nullifier nicht eindeutig", kurzAdresse(wallet)), nil
	}
	if cs.quantenWMikroLocked(ctx, wallet) < betrag {
		return quantenWBefund("quanten_w_deckung", "%s hat keine %d Mikro-AEQ fuer das Pfand der Bindung (Deckung + %d %%)", kurzAdresse(wallet), betrag, quantenSIPfandAufschlagProzent), nil
	}
	u.reg.IPfand[K] = quantenSIPfand{Betrag: betrag, Konto: wallet, N: n}
	u.wege = append(u.wege, quantenWWeg{wallet, quantenWPfandAddr, betrag})
	u.felder.Pfand = betrag
	return *u, nil
}

// quantenSIPfandEnde: der Token K endet (Register r, schon die Kopie).
func quantenSIPfandEnde(r *quantenWRegister, K string, zeit int64) {
	if p, ok := r.IPfand[K]; ok {
		p.Ende = zeit
		r.IPfand[K] = p
	}
}

// quantenSEmpfaengerLocked: an wen ein Pfand zurueckgeht -- die Wallet des
// Nullifiers, ohne Nullifier das Konto. "" = niemand (Befund beim Aufrufer).
func (cs *ChainState) quantenSEmpfaengerLocked(ctx context.Context, konto, n string) (string, error) {
	an := konto
	if n != "" {
		inhaber, err := cs.umzugNullifierInhaberLocked(ctx, n)
		if err != nil {
			return "", err
		}
		an = inhaber
	}
	if !kanonischeAdresse(an) || istSystemAdresse(an) {
		return "", nil
	}
	return an, nil
}

// quantenSIPfandZurueckBescheidLocked: R-P4, Rueckgabe. Caller haelt cs.mu.
func (cs *ChainState) quantenSIPfandZurueckBescheidLocked(ctx context.Context, tx *Transaction, reg *quantenWRegister, zeit int64) (quantenWBescheid, error) {
	if !quantenSPfaenderAktiv(zeit) {
		return quantenWBefund("quanten_s_pfand_inaktiv", "Pfaender sind noch nicht aktiv"), nil
	}
	q := tx.QuantenW
	p, da := reg.IPfand[q.K]
	if !da {
		return quantenWBefund("quanten_s_pfand_unbekannt", "kein Pfand der Inhaberin zu %s", q.K[:12]), nil
	}
	if p.Ende == 0 {
		return quantenWBefund("quanten_s_pfand_gebunden", "Token %s laeuft", q.K[:12]), nil
	}
	if zeit <= sattAdd(p.Ende, quantenSNachweisFrist) {
		return quantenWBefund("quanten_s_pfand_frist", "Pfand zu %s zurueck nach %d", q.K[:12], sattAdd(p.Ende, quantenSNachweisFrist)), nil
	}
	// P4: solange ein Nachweis angemeldet ist und nicht verfallen, bleibt das Pfand.
	if n := reg.Nachweis[q.K]; n != nil && quantenSNachweisOffen(n, zeit) {
		return quantenWBefund("quanten_s_pfand_gebunden", "zu %s laeuft ein Nachweis", q.K[:12]), nil
	}
	an, err := cs.quantenSEmpfaengerLocked(ctx, p.Konto, p.N)
	if err != nil {
		return quantenWBescheid{}, err
	}
	if an == "" {
		return quantenWBefund("quanten_s_pfand_empfaenger", "der Mensch hinter %s hat keine Wallet", kurzAdresse(p.Konto)), nil
	}
	neu := reg.kopie()
	delete(neu.IPfand, q.K)
	quantenSNachweisWeg(neu, q.K) // P4: ohne Pfand kein Nachweis mehr
	return quantenWBescheid{reg: neu, wege: []quantenWWeg{{quantenWPfandAddr, an, p.Betrag}}, felder: QuantenWAngaben{Pfand: p.Betrag, PfandAn: an}}, nil
}

// quantenSIPfandAnsicht: Pfand der Inhaberin in der Ansicht des Tokens.
func quantenSIPfandAnsicht(reg *quantenWRegister, k string, v map[string]interface{}) {
	if p, ok := reg.IPfand[k]; ok {
		v["pfand_inhaberin"] = p.Betrag
		if p.Ende != 0 {
			v["pfand_inhaberin_zurueck_nach"] = sattAdd(p.Ende, quantenSNachweisFrist)
		}
	}
}
