package keeper

import "fmt"

// QK1b: GRENZEN DES REGISTERS (forschung/quantengeld/UMSTELLUNG.md, 3.3 Punkt 4)
//
// Bis zum Stichtag der Wurzel je Eintrag kodiert jede Transaktion das ganze
// Register; darum fasst es hoechstens 16 lebende Token. Ab dem Stichtag
// (quanten_w_wurzel.go) kostet eine Transaktion nur, was sie aendert. Dann
// begrenzt der Snapshot: Ein Knoten nimmt hoechstens 50 MB an, und ein volles
// Register braucht davon auch im schlimmsten Fall hoechstens drei Viertel.
//
// EINEN PLATZ belegt ein Token von der Ausgabe bis zu seinem Ende und danach,
// solange es einen Nachweis zu ihm geben kann: Der Nachweis traegt dieselben
// Daten. Eine offene Bestellung haelt ihren Platz frei, ebenso eine Vormerkung
// ueber eine Leitung. Bestellen und Vormerken nehmen ein Pfand; darum weisen sie
// ab, wenn die Ausgabe jetzt nicht ginge, und fuer das Bestellte und Vorgemerkte
// haelt danach auch ein volles Fenster der beendeten Eintraege die Ausgabe nicht
// auf (fensterFrei).
//
//   - KLEIN ist ein Token mit hoechstens quantenSStellenHoechstens Stellen, mit
//     einer Anmeldung bis etwa 8 KB.
//   - GROSS ist ein Token ueber eine Leitung oder einer mit mehr Stellen von
//     vor dem Stichtag, bis etwa 60 KB. W-Noten haben ihre eigene Zahl
//     (quantenWNotenHoechstens) und zaehlen je Mensch zu den grossen.
//
// Eintraege von vor dem Stichtag belegen Plaetze wie neue. Grosse kann es davon
// mehr geben als quantenWPlaetzeGross (plaetzeGueltig). Mit ihnen allen passte
// ein sonst volles Register nicht mehr in den Snapshot; ihre Zahl gehoert darum
// geprueft, bevor der Stichtag gesetzt wird.
const (
	quantenWPlaetzeKlein = 2048
	quantenWPlaetzeGross = 32
	// Beendete Noten und Token im Fenster (quantenWBehaltenFuer); sind es so
	// viele, gibt es keine neue Ausgabe ausser fuer Bestelltes und Vorgemerktes.
	quantenWToteJeEintrag    = 4096
	quantenSBestellJeEintrag = 512
)

// quantenWGrenzen: wie viele Eintraege je Art das Register fasst.
type quantenWGrenzen struct {
	token int // lebend
	tote  int // bis dahin gibt es neue; die lebenden enden danach noch
	best  int
	// danach: So viele Bestellte und Vorgemerkte koennen noch dazukommen, wenn
	// tote erreicht ist (fensterFrei). Vor dem Stichtag keine.
	danach int
}

func quantenWGrenzenFuer(jeEintrag bool) quantenWGrenzen {
	if jeEintrag {
		return quantenWGrenzen{token: quantenWPlaetzeKlein + quantenWPlaetzeGross, tote: quantenWToteJeEintrag, best: quantenSBestellJeEintrag,
			danach: quantenSBestellJeEintrag + quantenS3VormerkungenHoechstens}
	}
	return quantenWGrenzen{token: quantenWTokenHoechstens, tote: quantenWToteHoechstens, best: quantenSBestellHoechstens}
}

// toteMax: Tote bis zur Grenze plus die, die danach noch enden.
func (g quantenWGrenzen) toteMax() int { return g.tote + quantenWNotenHoechstens + g.token + g.danach }

// ipfand: Pfaender der Inhaberinnen, so viele wie Token leben und tot gemerkt
// sein koennen. Geprueft bei der Bindung. Wer die Grenze fuellen will, fuellt
// damit auch die Toten, und das haelt die Ausgabe ohnehin an
// (quantenWToteAufraeumen). Faellige Pfaender kann jeder zurueckgeben, bevor
// der tote Eintrag aufgeraeumt wird. Eine kleine Grenze (frueher 256) liesse
// sich mit 256 Token zu je 1 AEQ in 7 Tagen fuellen und sperrte jede Bindung
// (Sicherheitspruefung #672). Nachweise gibt es nur mit Pfand, also hoechstens
// ebenso viele.
func (g quantenWGrenzen) ipfand() int { return g.token + g.toteMax() }

// lose: je lebendem Token und je totem K eines, dazu je Nachweis eines. Denn
// ein Los bleibt ohne toten Eintrag stehen, solange ein Nachweis dazu besteht.
// Die Ausgabe zaehlt die Lose nicht; geprueft wird nur beim Lesen.
func (g quantenWGrenzen) lose() int { return g.token + g.toteMax() + g.ipfand() }

// zeilen: so viele Zeilen kann die Tabelle haben, mit der des Stands
// (quanten_w_wurzel.go) und der vergessenen Zeiten (quanten_w_vergessen.go).
func (g quantenWGrenzen) zeilen() int {
	return quantenWNotenHoechstens + g.token + g.toteMax() + quantenSPraepHoechstens + g.best + g.lose() +
		g.ipfand() + g.ipfand() + // Nachweise wie Pfaender
		quantenS3VormerkungenHoechstens + 2
}

// grenzen: die des Registers, wie es steht.
func (r *quantenWRegister) grenzen() quantenWGrenzen { return quantenWGrenzenFuer(r.JeEintrag) }

// quantenSGross: Braucht der Token einen grossen Platz?
func quantenSGross(n int, pulse string) bool {
	return pulse != "" || n > quantenSStellenHoechstens
}

// belegt: die Plaetze, die Token belegen, lebend oder mit Nachweis.
func (r *quantenWRegister) belegt() (klein, gross int) {
	for _, a := range r.Token.auszuege(quantenWTokenAuszug) {
		gross += a.gross
	}
	for _, a := range r.Nachweis.auszuege(quantenSNachweisAuszug) {
		gross += a.gross
	}
	return r.Token.zahl() + r.Nachweis.zahl() - gross, gross
}

// quantenWPlatz: was eine Ausgabe braucht.
type quantenWPlatz int

const (
	quantenWPlatzNote  quantenWPlatz = iota // W-Note
	quantenWPlatzKlein                      // Token
	quantenWPlatzGross                      // Token ueber eine Leitung
)

// kleineBelegt: die kleinen Plaetze, die belegt oder fuer die Bestellung eines
// anderen als K frei zu halten sind.
func (r *quantenWRegister) kleineBelegt(K string, zeit int64) int {
	voll, _ := r.belegt()
	for k, b := range r.Best {
		if k != K && !quantenSBestellungVerfallen(b, zeit) {
			voll++
		}
	}
	return voll
}

// tokenMax: die Zahl zum Vergleich mit den lebenden Token in der Auskunft zum
// Stand. Ab dem Stichtag sind es genau dann weniger, wenn ein neuer kleiner Token
// ohne Bestellung zur Buchzeit zeit einen Platz bekaeme (fensterFrei, platzFrei).
// Eine feste Zahl taugt dafuer nicht: Auch Nachweise und Bestellungen belegen
// kleine Plaetze.
func (r *quantenWRegister) tokenMax(zeit int64) int {
	if !r.neuesFormat(zeit) {
		return quantenWGrenzenFuer(false).token
	}
	leben := r.Token.zahl()
	r = r.kopie()
	quantenWToteAufraeumen(r, zeit) // wie vor jeder Ausgabe
	if r.fensterFrei("", zeit).regel != "" {
		return leben
	}
	return leben + max(0, quantenWPlaetzeKlein-r.kleineBelegt("", zeit))
}

// platzFrei: Ist noch ein Platz fuer K frei, neben den Bestellungen und
// Vormerkungen der anderen? Fuer eine Note zaehlt quantenWNotenHoechstens.
func (r *quantenWRegister) platzFrei(platz quantenWPlatz, K string, zeit int64) quantenWBescheid {
	if platz == quantenWPlatzNote {
		return quantenWBescheid{}
	}
	voll, grenze := r.kleineBelegt(K, zeit), quantenWPlaetzeKlein
	if platz == quantenWPlatzGross {
		_, voll = r.belegt()
		grenze = quantenWPlaetzeGross
		for k, v := range r.S3 {
			if k != K && !quantenS3Verfallen(v, zeit) {
				voll++
			}
		}
	}
	if voll >= grenze {
		return quantenWBefund("quanten_w_voll", "Register voll (%d Plaetze belegt, bestellt oder vorgemerkt)", voll)
	}
	return quantenWBescheid{}
}

// fensterFrei: Haelt die Zahl der beendeten Eintraege eine Ausgabe von K auf?
// Gilt ab dem Stichtag, nach quantenWToteAufraeumen. Fuer ein bestelltes oder
// vorgemerktes K liegt schon ein Pfand: Es darf auch ueber die Grenze, solange
// alles, was lebt, danach noch als beendet Platz hat (toteMax). So bleibt das
// Register lesbar, wie auch immer die Buchzeiten der Bestellungen liegen.
func (r *quantenWRegister) fensterFrei(K string, zeit int64) quantenWBescheid {
	g, tote := quantenWGrenzenFuer(true), r.Tote.zahl()
	b, v := r.Best[K], r.S3[K]
	gebunden := (b != nil && !quantenSBestellungVerfallen(b, zeit)) || (v != nil && !quantenS3Verfallen(v, zeit))
	if tote < g.tote || (gebunden && tote+r.Noten.zahl()+r.Token.zahl() < g.toteMax()) {
		return quantenWBescheid{}
	}
	return quantenWBefund("quanten_w_voll", "zu viele tote Noten und Token im Ausgabefenster (%d)", tote)
}

// plaetzeGueltig: die Plaetze eines gelesenen Registers mit Wurzel je Eintrag
// (fail-closed). Von vor dem Stichtag kommen hoechstens so viele grosse, wie es
// damals Token und Nachweise geben konnte; sie kennen keinen Menschen. Danach
// kommt ein grosser nur dazu, wenn mit ihm nicht mehr als quantenWPlaetzeGross
// da sind.
func (r *quantenWRegister) plaetzeGueltig() error {
	if !r.JeEintrag {
		return nil
	}
	klein, gross := r.belegt()
	alt := 0
	for _, a := range r.Token.auszuege(quantenWTokenAuszug) {
		alt += a.grosse[""]
	}
	for _, a := range r.Nachweis.auszuege(quantenSNachweisAuszug) {
		alt += a.grosse[""]
	}
	vorher := quantenWGrenzenFuer(false)
	if klein > quantenWPlaetzeKlein || (gross > alt && gross > quantenWPlaetzeGross) || alt > vorher.token+vorher.ipfand() {
		return fmt.Errorf("quanten_w: %d kleine und %d grosse Token, hoechstens %d und %d", klein, gross, quantenWPlaetzeKlein, quantenWPlaetzeGross)
	}
	return nil
}
