package keeper

import (
	"context"
	"math"
	"reflect"
	"sort"
)

// QK2: LAUFZEIT DER NOTEN UND TOKEN (forschung/quantengeld/UMSTELLUNG.md, 3.3
// Punkt 5; OFFEN Nr. 65)
//
// Eine Note oder ein Token lebte bis zur Einloesung. Wer sein Geraet verlor,
// verlor den Wert, und der Platz im Register blieb fuer immer belegt. Jetzt
// laeuft jeder Eintrag quantenWLaufzeit nach der Ausgabe ab: Der Wert geht an die
// Wallet des Menschen, der ihn ausgegeben hat, und der Platz wird frei.
//
// WANN SIE GILT: fuer jeden Eintrag, der seinen Menschen kennt
// (quanten_w_mensch.go), also fuer alles, was ab dem Stichtag der Wurzel je
// Eintrag ausgegeben wird; zurueckdatieren laesst sich eine Ausgabe ueber ihn
// hinweg nur in den ersten Minuten (quanten_s_pfaender_grenze.go). Einen eigenen Stichtag braucht die
// Laufzeit nicht. Das Register speichert nichts dazu: Das Ende folgt aus der
// Ausgabezeit. Aeltere Eintraege kennen keinen Menschen und laufen nicht ab.
//
// NACH DEM ENDE DER LAUFZEIT beginnt nichts Neues mehr: keine Anfrage, Bindung,
// Wahl, Anmeldung oder Vorlage einer Zahlung (abgelaufenBefund). Eine Einloesung
// oder Zahlung, die vorher begonnen hat, laeuft zu Ende, mit ihren eigenen
// Fristen (Grenze: ZEIT). Nur die Anfrage an eine Note,
// zu der die Validatoren den Zufall nicht liefern, hat keine: Sie haelt das
// Ablaufen hoechstens quantenWAblaufNachlauf auf, und wer angefragt hat, bekommt
// dann sein Pfand zurueck. Danach darf jeder das Ablaufen
// ausloesen (quanten_w_ablauf, nur K, ohne Unterschrift). Der Dienst jedes
// Validators tut es von selbst (ablaufEinreichen). Das Geld kann dabei nur an
// den Menschen gehen, der ausgegeben hat: Den Empfaenger rechnet jeder Knoten
// aus seinem Zustand. Der Nullifier zeigt auch nach einem Umzug auf die richtige
// Wallet. Hat der Mensch gerade keine, bleibt der Eintrag stehen, bis er wieder
// eine hat.
//
// WER EINEN TOKEN ANNIMMT, muss ihn vor dem Ende der Laufzeit anmelden; danach
// hat der Ausgeber sein Geld zurueck. Die Ansicht nennt das Ende (laeuft_ab).
// Bezahlt ist erst, wer eingeloest hat: Halten so viele Validatoren ihre Anteile
// bis zum Ende zurueck, dass keine Einloesung gelingt, bekommt der Ausgeber den
// Wert (docs/QUANTENGELD_PRUEFAUFTRAG.md).
//
// DAS PFAND DER INHABERIN wird frei wie nach jedem Ende (quantenSIPfandEnde).
// Einen Nachweis einer Faelschung gibt es zu einem abgelaufenen Token nicht: Er
// setzt eine Einloesung voraus.
//
// ZEIT: "fruehestens nach dem Ende". Eine zurueckdatierte Buchzeit macht das
// Ablaufen nur spaeter moeglich. Wer Bloecke erzeugt, kann mit ihr eine Anmeldung
// noch bis zu quantenWBuchSpiel nach dem Ende aufnehmen, solange der Eintrag steht;
// doppelt gezahlt wird dadurch nichts. Er kann aber auch eine Anmeldung kurz vor dem
// Ende so weit zurueckdatieren, dass ihre Frist (quantenWFristOffen) sofort vorbei
// ist: Neu anmelden geht nach dem Ende nicht mehr, und der Wert geht an den Ausgeber
// statt an die Stelle (OFFEN Nr. 64). Die Buchzeit darf auch 60 s nach dem Block
// liegen: Um so viel frueher kann die Frist einer Anmeldung enden und das Ablaufen
// beginnen.

const (
	quantenWAblaufTxArt = "quanten_w_ablauf"

	// quantenWLaufzeit: so lange gilt eine Note oder ein Token ab der Ausgabe.
	// Deutlich mehr als 30 Tage: Vorher glaubt die App kein Ende durch die Laufzeit
	// (LAUFZEIT_MIN in lib/quantenSZahlung.ts der App).
	quantenWLaufzeit int64 = 90 * 86400

	// So lange wartet das Ablaufen auf den Zufall zu einer Anfrage.
	quantenWAblaufNachlauf int64 = 86400

	// Der Dienst versucht denselben Schritt erst danach wieder.
	quantenWAblaufNochmal int64 = 3600
)

// quantenWLaeuftAb: das Ende der Laufzeit; math.MaxInt64 = laeuft nicht ab.
func quantenWLaeuftAb(mensch string, zeit int64) int64 {
	if mensch == "" {
		return math.MaxInt64
	}
	return sattAdd(zeit, quantenWLaufzeit)
}

// quantenWLebend: was das Ablaufen von einer Note oder einem Token braucht.
type quantenWLebend struct {
	anteile, zeit int64
	mensch        string
	laeuft        bool   // eine Einloesung oder Pruefung ist offen
	pfand         int64  // Pfand einer Anfrage, die mit dem Ablaufen endet
	pfandAn       string // und wem es gehoert
}

func (e quantenWLebend) ende() int64 { return quantenWLaeuftAb(e.mensch, e.zeit) }

// lebend: der Eintrag K zur Zeit zeit. Eine Anmeldung oder Vorlage, deren Frist
// vorbei ist, zaehlt nicht mehr: Die Frist der einen bucht nichts, und die andere
// zahlt dann nur noch an denselben Menschen wie das Ablaufen.
func (r *quantenWRegister) lebend(K string, zeit int64) (quantenWLebend, bool) {
	if e := r.Token.hole(K); e != nil {
		a, v := e.token.Anmeldung, e.token.Vorlage
		laeuft := a != nil && zeit <= sattAdd(a.Zeit, quantenWFristOffen) || v != nil && zeit <= v.frist()
		return quantenWLebend{anteile: e.Anteile, zeit: e.Zeit, mensch: e.Mensch, laeuft: laeuft}, true
	}
	e := r.Noten.hole(K)
	if e == nil {
		return quantenWLebend{}, false
	}
	l := quantenWLebend{anteile: e.Anteile, zeit: e.Zeit, mensch: e.Mensch}
	if a := e.note.Anfrage; a != nil {
		if a.Basen == nil && zeit > sattAdd(l.ende(), quantenWAblaufNachlauf) {
			l.pfand, l.pfandAn = a.Pfand, a.Von
		} else {
			l.laeuft = true
		}
	}
	return l, true
}

// abgelaufenBefund: nach dem Ende der Laufzeit beginnt nichts Neues mehr.
func (r *quantenWRegister) abgelaufenBefund(art, K string, zeit int64) quantenWBescheid {
	switch art {
	case quantenWAnfrageTxArt, quantenWSBindenTxArt, quantenWSWaehlenTxArt, quantenWSAnmeldenTxArt, quantenSVorlegenTxArt:
		if e, da := r.lebend(K, zeit); da && zeit > e.ende() {
			return quantenWBefund("quanten_w_abgelaufen", "%s ist am %d abgelaufen", K[:12], e.ende())
		}
	}
	return quantenWBescheid{}
}

// quantenWAblaufAnsicht: das Ende der Laufzeit in der oeffentlichen Ansicht.
func quantenWAblaufAnsicht(mensch string, zeit int64, v map[string]interface{}) {
	if ab := quantenWLaeuftAb(mensch, zeit); ab != math.MaxInt64 {
		v["laeuft_ab"] = ab
	}
}

// quantenWAblaufNurEigeneFelder: das Ablaufen traegt nur K.
func quantenWAblaufNurEigeneFelder(tx *Transaction, q QuantenWAngaben) bool {
	q.Pfand, q.PfandAn, q.Wert, q.WertAn, q.Urteil = 0, "", 0, "", ""
	return reflect.DeepEqual(q, QuantenWAngaben{}) && tx.QuantenW.Index == 0 && tx.Wallet == "" && tx.DistributionAt == 0
}

// quantenWMenschKonto: ein gemerkter Mensch als Konto und Nullifier
// (quantenWMenschZu).
func quantenWMenschKonto(mensch string) (konto, n string) {
	if umzugNullifierKanonisch(mensch) {
		return "", mensch
	}
	return mensch, ""
}

// quantenWAblaufBescheidLocked: der Eintrag K laeuft ab. Caller haelt cs.mu.
func (cs *ChainState) quantenWAblaufBescheidLocked(ctx context.Context, K string, reg *quantenWRegister, zeit int64) (quantenWBescheid, error) {
	e, da := reg.lebend(K, zeit)
	if !da {
		return quantenWBefund("quanten_w_unbekannt", "%s ist nicht (mehr) da", K[:12]), nil
	}
	if e.mensch == "" {
		return quantenWBefund("quanten_w_ohne_ablauf", "%s ist von vor dem Stichtag und laeuft nicht ab", K[:12]), nil
	}
	if zeit <= e.ende() {
		return quantenWBefund("quanten_w_frist", "%s laeuft erst am %d ab", K[:12], e.ende()), nil
	}
	if e.laeuft {
		return quantenWBefund("quanten_w_gebunden", "zu %s laeuft noch eine Einloesung", K[:12]), nil
	}
	konto, n := quantenWMenschKonto(e.mensch)
	an, err := cs.quantenSEmpfaengerLocked(ctx, konto, n)
	if err != nil {
		return quantenWBescheid{}, err
	}
	if an == "" {
		return quantenWBefund("quanten_w_empfaenger", "der Ausgeber von %s hat keine Wallet", K[:12]), nil
	}
	wert := quantenWert(e.anteile, cs.quantenWMikroLocked(ctx, quantenWTopfAddr), reg.summeAnteile())
	neu := reg.kopie()
	neu.Noten.loesche(K)
	neu.Token.loesche(K)
	neu.toteMerken(K, e.mensch, e.zeit, zeit, quantenWUrteilAbgelaufen)
	quantenSIPfandEnde(neu, K, zeit)
	u := quantenWBescheid{reg: neu, wege: []quantenWWeg{{quantenWTopfAddr, an, wert}},
		felder: QuantenWAngaben{Wert: wert, WertAn: an, Urteil: quantenWUrteilAbgelaufen}}
	if e.pfand > 0 {
		u.wege = append(u.wege, quantenWWeg{quantenWPfandAddr, e.pfandAn, e.pfand})
		u.felder.Pfand, u.felder.PfandAn = e.pfand, e.pfandAn
	}
	return u, nil
}

// quantenWAblaufSchritt: was der Dienst zu einem abgelaufenen Eintrag einreicht.
type quantenWAblaufSchritt struct {
	art string
	q   QuantenWAngaben
}

func (s quantenWAblaufSchritt) name() string { return s.art + "|" + s.q.K }

// abgelaufene: die naechsten Schritte zu allen Eintraegen, deren Laufzeit zur
// Zeit jetzt vorbei ist; die aeltesten zuerst. Was noch laeuft, fehlt.
func (r *quantenWRegister) abgelaufene(jetzt int64) []quantenWAblaufSchritt {
	var out []quantenWAblaufSchritt
	seit := map[string]int64{}
	merke := func(K string) {
		e, _ := r.lebend(K, jetzt)
		if jetzt <= e.ende() {
			return
		}
		s := quantenWAblaufSchritt{quantenWAblaufTxArt, QuantenWAngaben{K: K}}
		if e.laeuft { // bei einer Note bucht die Frist das Pfand: erst quanten_w_frist
			n := r.Noten.hole(K)
			if n == nil {
				return
			}
			s.art, s.q.Index = quantenWFristTxArt, n.note.Anfrage.Index
			if vorbei, _ := n.tiefeKopie().note.frist(jetzt); !vorbei {
				return
			}
		}
		seit[K], out = e.zeit, append(out, s)
	}
	for K := range r.Noten.alle() {
		merke(K)
	}
	for K := range r.Token.alle() {
		merke(K)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i].q.K, out[j].q.K
		return seit[a] < seit[b] || (seit[a] == seit[b] && a < b)
	})
	return out
}

// ablaufEinreichen: Der Dienst loest das Ablaufen aus, auch fuer Eintraege, die
// nicht in seinem Tresor liegen: einen Schritt je Takt, und nur solange das
// Sendefenster nicht halb voll ist. Die andere Haelfte bleibt den
// Einloesungen, auch wenn viele Eintraege auf einmal ablaufen. Sind mehrere
// Validatoren gleich schnell, bucht die Kette einen und weist die uebrigen ab.
// Denselben Schritt versucht er erst nach quantenWAblaufNochmal wieder, und zuerst
// kommt, was er noch nie oder am laengsten nicht versucht hat: Was nicht geht (der
// Ausgeber hat keine Wallet), haelt so die anderen nicht auf, auch wenn es viele
// sind. Gemerkt ist nur, was noch im Register steht.
func (d *quantenWDienst) ablaufEinreichen(ctx context.Context, reg *quantenWRegister, jetzt int64) {
	if ctx.Err() != nil || !d.halbFrei() {
		return
	}
	versucht := map[string]int64{}
	var dran quantenWAblaufSchritt
	var zuletzt int64
	for _, s := range reg.abgelaufene(jetzt) {
		t, da := d.ablaufVersucht[s.name()]
		if da {
			versucht[s.name()] = t
		} else {
			t = math.MinInt64
		}
		if (!da || jetzt >= sattAdd(t, quantenWAblaufNochmal)) && (dran.art == "" || t < zuletzt) {
			dran, zuletzt = s, t
		}
	}
	d.ablaufVersucht = versucht
	if dran.art != "" {
		versucht[dran.name()] = jetzt
		_ = d.senden(ctx, dran.art, dran.q)
	}
}

// halbFrei: Es darf gesendet werden, und das Fenster ist noch nicht halb voll.
func (d *quantenWDienst) halbFrei() bool {
	if !d.nochFrei() {
		return false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.jeFenster <= 0 || 2*len(d.gebucht) < d.jeFenster
}
