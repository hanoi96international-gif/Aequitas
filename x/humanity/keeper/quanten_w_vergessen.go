package keeper

import (
	"fmt"
	"strings"
)

// EIN VERGESSENES K KOMMT NICHT WIEDER (ab dem Stichtag der Wurzel je Eintrag)
//
// Beendete Eintraege vergisst das Register nach einer Weile
// (quantenWToteAufraeumen). Danach haelt nur das Alter der unterschriebenen Zeit
// jemanden davon ab, dieselbe Ausgabe noch einmal einzureichen und so ein zweites
// Mal Deckung aus der Wallet zu nehmen. Dieses Alter misst die Kette an der
// Blockzeit. Ein Block darf aber zwei Minuten vor seinem juengsten Elternblock
// liegen (zeitstempelRueckdatiert): Wer viele Bloecke hintereinander erzeugt,
// stellt die Zeit damit beliebig weit zurueck.
//
// Darum merkt sich das Register die juengste unterschriebene Zeit, die es
// vergessen hat. Was nicht juenger ist, belegt kein K mehr, welche Zeit der Block
// auch nennt. Token fuer Zahlungen haben eine eigene, denn sie gehen viel frueher
// (quantenWBehaltenFuer).
//
// Gemerkt wird nur, was wirklich ausgegeben war und beendet ist. Eine Bestellung
// oder Vormerkung, die ohne Ausgabe verfaellt, geht ohne diese Spur weg: Wer die
// Blockzeit so zurueckstellt, reicht sie noch einmal ein (OFFEN Nr. 122).
//
// Einer ehrlichen Ausgabe steht das nie im Weg: Vergessen wird erst, was aelter
// ist, als eine Ausgabe derselben Art sein darf.
type quantenWVergessen struct {
	Sonst   int64
	Zahlung int64
}

func (v *quantenWVergessen) merken(K string, zeit int64) {
	if quantenSZahlungKKurz(K, zeit) {
		v.Zahlung = max(v.Zahlung, zeit)
	} else {
		v.Sonst = max(v.Sonst, zeit)
	}
}

// zuAlt: Belegt tx ein K mit einer Zeit, die schon vergessen sein kann?
func (v quantenWVergessen) zuAlt(tx *Transaction) bool {
	if !quantenWBelegtK(tx.Type) {
		return false
	}
	if istQuantenSZahlungAusgabe(tx) {
		return tx.DistributionAt <= v.Zahlung
	}
	return tx.DistributionAt <= v.Sonst
}

// quantenWBelegtK: Arten, nach denen ein K vergeben ist.
func quantenWBelegtK(art string) bool {
	return art == quantenWPraegenTxArt || art == quantenWSAusgebenTxArt || art == quantenSBestellenTxArt || art == quantenS3VormerkenTxArt
}

// Im Register steht hoechstens eine Zeile davon, unter einem festen K.
const quantenWArtVergessen = "vergessen"

var quantenWVergessenK = strings.Repeat("0", 64)

type quantenWVergessenForm struct {
	K       string `json:"k"`
	Sonst   int64  `json:"sonst"`
	Zahlung int64  `json:"zahlung"`
}

func (v quantenWVergessen) form() []quantenWVergessenForm {
	if v == (quantenWVergessen{}) {
		return nil
	}
	return []quantenWVergessenForm{{quantenWVergessenK, v.Sonst, v.Zahlung}}
}

func quantenWVergessenLesen(f []quantenWVergessenForm, jeEintrag bool) (quantenWVergessen, error) {
	if len(f) == 0 {
		return quantenWVergessen{}, nil
	}
	v := quantenWVergessen{Sonst: f[0].Sonst, Zahlung: f[0].Zahlung}
	if len(f) != 1 || f[0].K != quantenWVergessenK || !jeEintrag || v.Sonst < 0 || v.Zahlung < 0 || v == (quantenWVergessen{}) {
		return quantenWVergessen{}, fmt.Errorf("quanten_w: vergessene Zeiten: Form")
	}
	return v, nil
}
