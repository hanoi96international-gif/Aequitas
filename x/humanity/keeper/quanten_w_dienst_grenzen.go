package keeper

import "fmt"

// QK1c: WIE VIEL DER DIENST EINES VALIDATORS ANNIMMT
//
// Der Dienst haelt zu jeder Note und jedem Token, die er mitpraepariert, einen
// Eintrag im Tresor. Hat das Register Platz fuer 2.048 Token (quanten_w_grenzen.go,
// ab dem Stichtag der Wurzel je Eintrag), muss der Tresor sie alle fassen koennen,
// sonst waere er die engere Grenze.
//
// Je Praeger bzw. Ausgeber gelten dieselben Zahlen wie auf der Kette je Mensch.
// Ab dem Stichtag ist das ein Mensch mit allen seinen Adressen, zugleich oder
// nacheinander (gehoertZu), davor jede Adresse fuer sich. Der Dienst zaehlt nur,
// was er selbst bestaetigt hat. Was noch nicht ausgegeben ist, kostet niemanden
// etwas, darum gilt dafuer die engere Grenze offenJePraeger: Den Platz fuer offene
// Auftraege fuellen so nur mindestens 128 Menschen zusammen.
//
// PLATTE: Im Speicher bleibt je Eintrag etwa 1 KB (quanten_w_tresor.go), in der
// Ablage bei 1.104 Stellen etwa 0,3 MB, bei 4.096 knapp 1 MB, bei einer W-Note mit
// 16.384 Stellen 1,7 MB. Ein voller Tresor braucht so auf der Platte 0,7 bis 3 GB.
//
// NACHWEISE (quanten_s_nachweis.go) bleiben nach dem Ende im Speicher: mindestens
// so viele wie vor dem Stichtag, mehr nur, solange sie zusammen hoechstens
// quantenSNachweisWerteMax Werte haben. Bei 1.104 Stellen und drei Validatoren sind
// das gut 1.400. Enden mehr kurz nacheinander, fallen die aeltesten heraus, und ihr
// Abschnitt laesst sich bei diesem Validator nicht mehr nachrechnen.
type quantenWDienstGrenzen struct {
	tresor         int // Eintraege, auch beendete, bis der Takt sie vergisst
	offen          int // davon noch nicht ausgegeben (oder schon beendet)
	jePraeger      int // offen oder lebend, je Praeger bzw. ab dem Stichtag je Mensch
	grossJePraeger int // davon W-Noten und Token mit vielen Stellen
	offenJePraeger int // davon noch nicht ausgegeben
	nachweise      int // Nachweise zu beendeten Token
}

func quantenWDienstGrenzenFuer(jeEintrag bool) quantenWDienstGrenzen {
	if !jeEintrag {
		return quantenWDienstGrenzen{tresor: quantenWTresorHoechstens, offen: quantenWOffeneHoechstens, jePraeger: quantenWJePraegerHoechstens,
			grossJePraeger: quantenWJePraegerHoechstens, offenJePraeger: quantenWJePraegerHoechstens, nachweise: quantenSNachweiseMindestens}
	}
	g := quantenWGrenzenFuer(true)
	return quantenWDienstGrenzen{tresor: quantenWNotenHoechstens + g.token + g.best, offen: g.best, jePraeger: quantenWJeMenschHoechstens,
		grossJePraeger: quantenWGrosseJeMensch, offenJePraeger: quantenWJePraegerHoechstens, nachweise: g.token}
}

// quantenWDienstBelegt: was im Tresor steht. offen = Eintraege, deren Note bzw.
// Token nicht lebt; dazu zaehlen auch beendete, bis der Takt sie vergisst. Die
// anderen drei zaehlen nur den einen Praeger und keinen beendeten Eintrag: Er
// belegt im Register keinen Platz eines lebenden mehr.
type quantenWDienstBelegt struct {
	offen, jePraeger, grossJePraeger, offenJePraeger int
}

// gehoertZu: Zaehlt der Eintrag fuer den Menschen hinter dem Praeger? Es zaehlt die
// Adresse, solange nicht beide Menschen bekannt sind: vor dem Stichtag (mensch leer)
// und bei Eintraegen, die ihren noch nicht nennen.
func (k *quantenWTresorKopf) gehoertZu(praeger, mensch string) bool {
	if mensch == "" || k.Mensch == "" {
		return k.Praeger == praeger
	}
	return k.Mensch == mensch
}

func (d *quantenWDienst) belegtLocked(reg *quantenWRegister, praeger, mensch string) (b quantenWDienstBelegt) {
	for k, x := range d.eintraege {
		lebt := reg.Noten.hole(k) != nil || reg.Token.hole(k) != nil
		if !lebt {
			b.offen++
		}
		if !x.gehoertZu(praeger, mensch) {
			continue
		}
		if _, tot := reg.Tote.lies(k); tot && !lebt {
			continue
		}
		b.jePraeger++
		if !lebt {
			b.offenJePraeger++
		}
		if quantenWDienstGross(x.Art, x.N) {
			b.grossJePraeger++
		}
	}
	return b
}

// quantenWDienstGross: Note oder Token mit mehr Stellen, als ein neuer Token ab
// dem Stichtag haben darf. Token ueber eine Leitung bestaetigt dieser Dienst nicht.
func quantenWDienstGross(art string, n int) bool {
	return art != "s" || quantenSZuVieleStellen(n, false)
}

// errQuantenWStichtag: Der Auftrag kam vor dem Stichtag an, als noch niemand einen
// eindeutigen Namen brauchte, und steht erst danach an der Grenze. Ohne Namen
// zaehlte er dort fuer niemanden. Aussen 503: Beim naechsten Versuch prueft der
// Dienst nach der neuen Regel.
var errQuantenWStichtag = fmt.Errorf("%w: ab dem Stichtag nur mit eindeutigem Menschen, bitte noch einmal", errQuantenWStand)

// platzLocked: Hat der Tresor Platz fuer einen neuen Eintrag dieses Praegers?
// Caller haelt d.mu.
func (d *quantenWDienst) platzLocked(reg *quantenWRegister, praeger, mensch, art string, n int) error {
	neu := reg.neuesFormat(d.jetzt())
	g := quantenWDienstGrenzenFuer(neu)
	switch {
	case !neu:
		mensch = ""
	case mensch == "":
		return errQuantenWStichtag
	}
	if len(d.eintraege) >= g.tresor {
		return quantenWFehler("Tresor voll")
	}
	b := d.belegtLocked(reg, praeger, mensch)
	if b.offen >= g.offen {
		return quantenWFehler("zu viele offene Auftraege (noch nicht gepraegte oder ausgegebene)")
	}
	if b.jePraeger >= g.jePraeger || b.offenJePraeger >= g.offenJePraeger || (quantenWDienstGross(art, n) && b.grossJePraeger >= g.grossJePraeger) {
		return quantenWFehler("zu viele Plaetze dieses Praegers bzw. Ausgebers (offene Auftraege, lebende Noten, lebende Token)")
	}
	return nil
}

// stellenErlaubt: Die Kette gibt ab dem Stichtag keinen Token mit mehr Stellen
// aus. Der Dienst misst und bestaetigt ihn dann gar nicht erst.
func (d *quantenWDienst) stellenErlaubt(n int) error {
	if d.cs.quantenWJetzt().neuesFormat(d.jetzt()) && quantenSZuVieleStellen(n, false) {
		return quantenWFehler("%d Stellen, hoechstens %d", n, quantenSStellenHoechstens)
	}
	return nil
}
