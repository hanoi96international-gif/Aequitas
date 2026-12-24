package keeper

// Aequitas fuer Unternehmen (docs/UNTERNEHMEN_KONZEPT.md, Entscheidung 25.09.2026).
//
// DREI KONTOARTEN. Mensch (verifiziert), Unternehmen (von 1-10 Menschen
// eroeffnet, Register unten) und freie Adresse (alles andere ausser den
// Protokoll-Toepfen). Unternehmen haben keine 25.000-Grenze, zahlen aber
// Liegegeld auf Geld, das bei ihnen liegen bleibt. Freie Adressen duerfen
// hoechstens 250 AEQ halten und zahlen 1 %/Monat. Menschen zahlen auf
// Erspartes erst ueber 5.000 AEQ etwas.
//
// WAS KONSENS IST UND WAS BUCHFUEHRUNG. Konsens ist nur das Register der
// Unternehmen: es entscheidet, ob die Vermoegensgrenze greift
// (enforceWealthCapLockedCtx), und wird deshalb auf jedem Knoten aus den
// Transaktionen unternehmen_* gleich aufgebaut. Alles andere -- das Alter
// des Geldes, die Monatszaehler fuer die Freibetraege -- ist Buchfuehrung
// des erzeugenden Knotens. Die BETRAEGE, die daraus folgen (Gebuehr,
// Ausstiegsabgabe, Liegegeld), stehen in den Transaktionen, und jeder
// nachspielende Knoten wendet genau sie an. Dasselbe Modell wie die
// Demurrage (FromDemurrageLost): der Erzeuger rechnet, die Kette traegt das
// Ergebnis. Die Buchfuehrung wird auch beim Nachspielen mitgefuehrt, damit
// ein anderer Knoten, der die Erzeugung uebernimmt, dieselben Zahlen hat.
//
// FREIBETRAG NACH UMSATZ (Konzept Abschnitt 4.2 und 4.3, beschlossen 25.09.2026).
// Unternehmen halten bis zu 1,5 Monatsumsaetze frei (mindestens den Sockel),
// bis 3 Monatsumsaetze kostet der Teil darueber 0,5 %/Monat, alles darueber
// 1 %/Monat (bis 26.09.2026: 2 %). Frueher trug jedes AEQ ein Alter und wurde in fester Reihenfolge
// ausgegeben -- gruendlich gegen Umgehung, aber fuer echte Unternehmen zu
// teuer (12-36 %/Jahr auf ganz normale Reserven) und fuer Buchhaltung und
// Kassen nicht abbildbar. Ein AEQ ist jetzt wieder wie das andere.
//
// Der Monatsumsatz ist der Durchschnitt der anrechenbaren Eingaenge der
// letzten 90 Tage. Damit niemand ihn aufblaeht, gelten drei Schutzregeln:
//   - Einkaeufe von Menschen zaehlen je Mensch hoechstens 9 x fairer Anteil
//     pro Unternehmen und Quartal (Zaehler beim Menschen: Gezaehlt). Pro
//     Quartal statt pro Monat, damit ein grosser Einkauf (Moebel, Reparatur)
//     voll zaehlt, ohne dass das Aufblaehen leichter wird.
//   - Zwischen Unternehmen zaehlt nur der Ueberschuss: alle Eingaenge von
//     Unternehmen minus alle Zahlungen an Unternehmen. Ein Dreieck, in dem
//     drei Firmen sich Geld im Kreis schicken, gewinnt so nichts. Firmen mit
//     gemeinsamen Verantwortlichen zaehlen fuereinander gar nicht.
//   - Zahlt ein Unternehmen einem Menschen Geld, hebt das dessen gezaehlte
//     Einkaeufe dort auf (rueckzahlungLocked): einkaufen und das Geld
//     zurueckbekommen bringt nichts.
//   - Loehne, Entnahmen, Zahlungen der eigenen Verantwortlichen, Eingaenge
//     von freien Adressen und der Einstieg aus tUSD zaehlen nicht.
//
// FEHLENDE BUCHFUEHRUNG GEHT ZUGUNSTEN DER KONTOINHABER AUS. Hat DIESER
// KNOTEN weniger als 30 Tage Daten (kurz nach der Aktivierung, oder frisch aus
// einem Snapshot: buchSeit), berechnet er kein Liegegeld -- sonst wuerde ein
// Knoten ohne Daten jedes Unternehmen als umsatzlos behandeln. Ein NEUES
// UNTERNEHMEN bekommt dagegen keine Schonfrist: sonst liesse sich Geld Monat
// fuer Monat in eine frisch eroeffnete Firma schieben und nie Liegegeld
// zahlen. Sein Umsatz wird ueber mindestens 30 Tage gemittelt, damit wenige
// Tage nicht hochgerechnet werden.
//
// DIE BUCHFUEHRUNG IST ABSTURZSICHER. Sie wird in derselben
// Datenbank-Transaktion geschrieben wie die Kontostaende (speichereBuchCtx)
// und bei einem Abbruch mit ihnen zurueckgenommen (blockRollbackSnapshot).
// Jeder Knoten, der dieselben Bloecke angewandt hat, hat damit dieselben
// Zahlen -- darauf baut die Pruefung beim Nachspielen (liegegeld_pruefung.go).
//
// AKTIVIERUNG. Nichts davon wirkt vor wirtschaftAktivAbUnix. Danach laufen
// Ueberweisungen mit Unternehmen ueber transferMutateLocked; Menschen und
// freie Adressen untereinander nimmt auch der WAL-Schnellpfad
// (wirtschaft_schnellpfad.go) nach denselben Regeln.

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	// 2026-09-26T15:00:00Z (17:00 deutscher Zeit). Urspruenglich
	// 2026-10-01T00:00:00Z; vom Betreiber am 26.09.2026 ausdruecklich
	// vorgezogen. Der Zeitpunkt liegt bewusst NACH dem Ausrollen auf beide
	// Knoten (deploy-c1.yml): eine Konsensregel, die auf C1 schon
	// gilt und auf C2 noch nicht, liesse die Kette auseinanderlaufen.
	wirtschaftAktivAbUnix int64 = 1790434800

	// Alle Betraege sind Vielfache des fairen Anteils (registrationGrant),
	// nicht feste Summen und nicht an den Dollar gekoppelt. Die Geldmenge ist
	// Menschen x fairer Anteil, der Durchschnittsmensch haelt also immer genau
	// einen fairen Anteil. Eine Grenze von 5x bleibt "fuenfmal so viel wie der
	// Durchschnitt", egal ob AEQ steigt oder faellt. Eine Kopplung an den
	// Dollar braeuchte eine Kursquelle, die jemand verschieben koennte, und
	// wuerde die Grenzen bei steigendem Kurs still verschaerfen.
	// (Konzept Abschnitt 9; der Monatsfreibetrag soll nach der Pilotstadt
	// dem Median der echten Monatsausgaben folgen, nie unter 1x.)

	// Menschen (Fairness-Garantie, Konzept Abschnitt 3)
	menschFreiAusgabenMonat = 1 * registrationGrant // gebuehrenfreie Ausgaben je Monat
	menschTauschFreiMonat   = 3 * registrationGrant // Umtausch ohne Abgabe je Monat, egal woher
	menschSparFreibetrag    = 5 * registrationGrant // darunter keine Umlaufsicherung
	menschUmlaufMonat       = 0.005                 // 0,5 %/Monat auf den Teil darueber

	// Freie Adressen. Grenze 0,25x (26.09.2026, vorher 1x): eine Adresse ohne
	// Nachweis soll nicht so viel halten koennen wie der Durchschnittsmensch.
	// Fuer Besucher, Trinkgeldkassen und die Zeit vor der Registrierung reicht
	// ein Viertel des fairen Anteils; gemessen am Geld, das Menschen im
	// Durchschnitt halten, sind das mehrere Monatsausgaben. Horten ueber viele
	// Adressen verhindert keine Grenze je Adresse, sondern die 1 %/Monat.
	freiGrenze      = 0.25 * registrationGrant
	freiUmlaufMonat = 0.01

	// Unternehmen
	unternehmenSockel        = 2 * registrationGrant
	umsatzFreiFaktor         = 1.5                   // bis 1,5 Monatsumsaetze frei
	umsatzStufe2Faktor       = 3.0                   // ab 3 Monatsumsaetzen die hohe Stufe
	liegeRate1Monat          = 0.005                 // 0,5 %/Monat zwischen 1,5 und 3 Monatsumsaetzen
	liegeRate2Monat          = 0.01                  // 1 %/Monat darueber (26.09.2026, vorher 2 %: lag ueber der einmaligen Ausstiegsabgabe von 2 %, Halten war teurer als Aussteigen)
	umsatzFensterTage        = 90                    // Durchschnitt ueber so viele Tage
	umsatzJahrTage           = 365                   // ... oder ueber das Jahr, wenn das mehr ist (Saison)
	gruendungTage            = 182                   // erstes halbes Jahr: wie ein Mensch behandelt
	gruendungAbstandTage     = 365                   // hoechstens einmal je Mensch in dieser Zeit
	umsatzMindestTage        = 30                    // darunter kein Liegegeld (zu wenig Daten)
	menschZaehltJeUntQuartal = 9 * registrationGrant // je Mensch und Unternehmen und Quartal
	maxUnternehmenJeMensch   = 3
	maxVerantwortlicheJeUnt  = 10

	// Ausstieg AEQ -> Stable
	ausstiegsAbgabeBps = 200 // 2 %

	sekundenJeMonat = 30 * 86400
)

var unternehmenKategorien = map[string]bool{
	"lebensmittel": true, "gastronomie": true, "handel": true, "handwerk": true,
	"dienstleistung": true, "gesundheit": true, "bildung": true, "kultur": true,
	"verein": true, "landwirtschaft": true, "technik": true, "sonstiges": true,
}

// wirtschaftAktivOverride: nur fuer Tests (0 = Konstante gilt).
var wirtschaftAktivOverride atomic.Int64

func wirtschaftAktiv(unix int64) bool {
	a := wirtschaftAktivAbUnix
	if o := wirtschaftAktivOverride.Load(); o != 0 {
		a = o
	}
	return unix >= a
}

type kontoart int

const (
	artFrei kontoart = iota
	artMensch
	artUnternehmen
	artSystem
)

func (k kontoart) String() string {
	switch k {
	case artMensch:
		return "mensch"
	case artUnternehmen:
		return "unternehmen"
	case artSystem:
		return "system"
	}
	return "frei"
}

func istSystemAdresse(addr string) bool {
	addr = strings.ToLower(addr)
	return isTokenomicsPoolAddress(addr) || addr == strings.ToLower(V7_CONTRACT_ADDR) ||
		strings.HasPrefix(addr, "0x00000000000000000000000000000000000000")
}

// ------------------------------------------------------------ Zustand

type unternehmenEintrag struct {
	Adresse         string   `json:"adresse"`
	Name            string   `json:"name"`
	Kategorie       string   `json:"kategorie"`
	Verantwortliche []string `json:"verantwortliche"`
	EroeffnetAm     int64    `json:"eroeffnet_am"`
	GeschlossenAm   int64    `json:"geschlossen_am,omitempty"`
	// Verzeichnis und Bürgschaften (unternehmen_verzeichnis.go): selbst
	// angegeben bzw. von Menschen bestätigt, ohne Wirkung auf Geld.
	Ort             string          `json:"ort,omitempty"`
	Annahme         string          `json:"annahme,omitempty"`
	Webseite        string          `json:"webseite,omitempty"`
	VerzeichnisZeit int64           `json:"verzeichnis_zeit,omitempty"`
	Buergen         []buergeEintrag `json:"buergen,omitempty"`
	BuergenAnzahl   int             `json:"buergen_anzahl,omitempty"`
	// Austritte: unterschriebene Zeit des letzten Austritts je Person, nur
	// solange eine Unterschrift noch gelten kann (unternehmen_verzeichnis.go).
	Austritte map[string]int64 `json:"austritte,omitempty"`
}

func (e *unternehmenEintrag) offen() bool { return e != nil && e.GeschlossenAm == 0 }

func (e *unternehmenEintrag) istVerantwortlich(mensch string) bool {
	if e == nil {
		return false
	}
	for _, v := range e.Verantwortliche {
		if v == mensch {
			return true
		}
	}
	return false
}

// tagesUmsatz: anrechenbare Eingaenge eines Unternehmens an einem Tag.
type tagesUmsatz struct {
	Tag    int64   `json:"t"`            // Unix-Tag (unix / 86400)
	Mensch float64 `json:"m,omitempty"`  // von Menschen, je Mensch gedeckelt
	BEin   float64 `json:"be,omitempty"` // von anderen Unternehmen
	BAus   float64 `json:"ba,omitempty"` // an andere Unternehmen
	// Ab der zweiten Stufe (wirtschaft2.go, B): von anderen Unternehmen, je
	// zahlendem Unternehmen und Quartal gedeckelt wie bei Menschen.
	Firmen float64 `json:"fi,omitempty"`
}

type buchKonto struct {
	Monat int `json:"m,omitempty"` // JJJJMM der Zaehler
	// Menschen
	Ausgegeben float64 `json:"aus,omitempty"`
	Getauscht  float64 `json:"tau,omitempty"`
	Lohn       float64 `json:"lohn,omitempty"`
	// je Unternehmen schon als Umsatz gezaehlt in diesem Monat
	Gezaehlt  map[string]float64 `json:"gz,omitempty"`
	GzQuartal int                `json:"gq,omitempty"` // JJJJQ, Zeitraum von Gezaehlt
	// Gezaehlt des Vorquartals: eine Rueckzahlung kurz nach dem Wechsel
	// hebt den Einkauf von kurz davor noch auf (siehe rueckzahlungLocked).
	GezaehltVorher map[string]float64 `json:"gzv,omitempty"`
	// Unternehmen: Umsatz der letzten 90 Tage, je Tag
	Tage []tagesUmsatz `json:"td,omitempty"`
	// Unternehmen (oeffentliche Monatssummen)
	Einnahmen   float64 `json:"ein,omitempty"`
	LohnGezahlt float64 `json:"lgz,omitempty"`
	Entnahmen   float64 `json:"ent,omitempty"`
	// alle Kontoarten: selbst von Stable in AEQ getauscht und noch nicht
	// zurueckgetauscht -- geht ohne Ausstiegsabgabe zurueck (nicht monatlich)
	Eingezahlt float64 `json:"ez,omitempty"`
	// WS: WAL-Folgenummer der letzten Ueberweisung, die dieses Buchkonto
	// enthaelt (wirtschaft_schnellpfad.go). Nur fuer die Absturz-Erholung des
	// annehmenden Knotens; nachspielende Knoten fuehren es nicht.
	WS uint64 `json:"ws,omitempty"`
}

type wirtschaft struct {
	mu          sync.Mutex
	unternehmen map[string]*unternehmenEintrag
	buch        map[string]*buchKonto
	// letzter Umlauf-Durchlauf (Blockzeit), fuer die Laenge des Zeitraums
	letzterUmlauf int64
	// seit wann dieser Knoten vollstaendig Buch fuehrt (0 = seit Beginn).
	// Nach einem Snapshot-Import neu gesetzt: die Buchfuehrung davor fehlt.
	buchSeit int64
	// der laufende Tagesdurchlauf beim Nachspielen: sein at und das
	// letzterUmlauf davor -- die Laenge des Zeitraums fuer die Pruefung.
	laufAt, laufVorher int64
}

func neueWirtschaft() *wirtschaft {
	return &wirtschaft{
		unternehmen: map[string]*unternehmenEintrag{},
		buch:        map[string]*buchKonto{},
	}
}

func (cs *ChainState) wirt() *wirtschaft {
	if w := cs.wirtschaftP.Load(); w != nil {
		return w
	}
	cs.wirtschaftP.CompareAndSwap(nil, neueWirtschaft())
	return cs.wirtschaftP.Load()
}

func monatVon(unix int64) int {
	t := time.Unix(unix, 0).UTC()
	return t.Year()*100 + int(t.Month())
}

// kontoLocked: Buchkonto, Zaehler auf den laufenden Monat gebracht. w.mu gehalten.
func (w *wirtschaft) kontoLocked(addr string, jetzt int64) *buchKonto {
	k := w.buch[addr]
	if k == nil {
		k = &buchKonto{}
		w.buch[addr] = k
	}
	if m := monatVon(jetzt); k.Monat != m {
		k.Monat = m
		k.Ausgegeben, k.Getauscht, k.Lohn = 0, 0, 0
		k.Einnahmen, k.LohnGezahlt, k.Entnahmen = 0, 0, 0
	}
	return k
}

// kontoAnsichtLocked: Buchkonto NUR LESEN -- fuer oeffentliche Abfragen
// (/api/wirtschaft/konto). Legt nie einen Eintrag in w.buch an und aendert
// keinen Zaehler: ein unbekanntes Konto ergibt ein leeres, ein Konto aus
// einem Vormonat die Monatszaehler auf null, wie kontoLocked sie stellen
// wuerde. Sonst koennte jeder mit beliebigen Adressen die Buchfuehrung des
// Knotens ohne Grenze wachsen lassen (Audit B16). w.mu gehalten.
func (w *wirtschaft) kontoAnsichtLocked(addr string, jetzt int64) *buchKonto {
	k := w.buch[addr]
	if k == nil {
		return &buchKonto{Monat: monatVon(jetzt)}
	}
	if m := monatVon(jetzt); k.Monat != m {
		// flache Kopie reicht: die Maps/Tage werden hier nur gelesen
		kopie := *k
		kopie.Monat = m
		kopie.Ausgegeben, kopie.Getauscht, kopie.Lohn = 0, 0, 0
		kopie.Einnahmen, kopie.LohnGezahlt, kopie.Entnahmen = 0, 0, 0
		return &kopie
	}
	return k
}

// umsatzAnsichtLocked: wie umsatzLocked, aber ueber kontoAnsichtLocked --
// legt nichts an. w.mu gehalten.
func (w *wirtschaft) umsatzAnsichtLocked(addr string, jetzt int64) float64 {
	e := w.unternehmen[addr]
	k := w.kontoAnsichtLocked(addr, jetzt)
	u90 := w.monatsUmsatzLocked(k, w.mittelTageLocked(e, jetzt, umsatzFensterTage), jetzt)
	uJahr := w.monatsUmsatzLocked(k, w.mittelTageLocked(e, jetzt, umsatzJahrTage), jetzt)
	return math.Max(u90, uJahr)
}

func quartalVon(unix int64) int {
	t := time.Unix(unix, 0).UTC()
	return t.Year()*10 + (int(t.Month())-1)/3 + 1
}

func (w *wirtschaft) offenesUnternehmenLocked(addr string) *unternehmenEintrag {
	if e := w.unternehmen[addr]; e.offen() {
		return e
	}
	return nil
}

// istUnternehmen: offenes Unternehmenskonto? (Konsens: nur aus dem Register.)
// mitSperre: fn unter w.mu, freigegeben mit defer. Das Zuruecksetzen nach
// einer Panik im atomaren Pfad (buchZurueck) wartet auf w.mu -- eine
// liegengebliebene Sperre hielte dort den ganzen Knoten fest (Pruefung #339).
func (w *wirtschaft) mitSperre(fn func()) {
	w.mu.Lock()
	defer w.mu.Unlock()
	fn()
}

func (w *wirtschaft) istUnternehmen(addr string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.offenesUnternehmenLocked(strings.ToLower(addr)) != nil
}

func (w *wirtschaft) unternehmenVon(mensch string) []string {
	var r []string
	for a, e := range w.unternehmen {
		if e.offen() && e.istVerantwortlich(mensch) {
			r = append(r, a)
		}
	}
	sort.Strings(r)
	return r
}

// umlaufArt: die Kontoart fuer die Umlaufabgabe. Wie kontoartVon -- nur der
// Quantengeld-Topf zahlt sie wie ein freies Konto (Entscheidung des
// Betreibers vom 15.11.2026: "Demurrage auch im Topf"). Sonst waere eine
// Note ein Weg, Geld ohne Umlaufabgabe zu halten. Jede Note haelt Anteile am
// Topf (quanten_geld.go); sinkt der Topf um die Abgabe, sinkt jede Note
// anteilig, und die Abgabe geht wie jede andere ins Grundeinkommen. Kein
// Sparfreibetrag: eine Note gehoert keinem bekannten Menschen.
func (cs *ChainState) umlaufArt(addr string, istMensch bool) kontoart {
	if istNotenTopf(addr) {
		return artFrei
	}
	return cs.kontoartVon(addr, istMensch)
}

// umlaufZahlt: steht die Adresse in der Umlaufrunde? Keine Systemadresse --
// ausser dem Quantengeld-Topf (umlaufArt).
func umlaufZahlt(addr string) bool {
	return !istSystemAdresse(addr) || istNotenTopf(addr)
}

// istNotenTopf: die Toepfe, deren Stand Noten deckt -- Quantengeld und
// Variante W (quanten_w_kette.go; der Pfand-Topf zahlt keine Abgabe, sein
// Stand ist die Summe der offenen Pfaender).
func istNotenTopf(addr string) bool {
	a := strings.TrimSpace(addr)
	return strings.EqualFold(a, quantenTopfAddr) || strings.EqualFold(a, quantenWTopfAddr)
}

func (cs *ChainState) kontoartVon(addr string, istMensch bool) kontoart {
	addr = strings.ToLower(addr)
	switch {
	case istSystemAdresse(addr):
		return artSystem
	case istMensch:
		return artMensch
	case cs.wirt().istUnternehmen(addr):
		return artUnternehmen
	}
	return artFrei
}

// ------------------------------------------------------------ Umsatz

func unixTag(unix int64) int64 { return unix / 86400 }

// tagLocked: der Umsatz-Eintrag fuer heute; alte Tage fallen heraus. w.mu gehalten.
func (k *buchKonto) tagLocked(jetzt int64) *tagesUmsatz {
	heute := unixTag(jetzt)
	grenze := heute - umsatzJahrTage
	behalten := k.Tage[:0]
	for _, t := range k.Tage {
		if t.Tag > grenze {
			behalten = append(behalten, t)
		}
	}
	k.Tage = behalten
	if n := len(k.Tage); n > 0 && k.Tage[n-1].Tag == heute {
		return &k.Tage[n-1]
	}
	k.Tage = append(k.Tage, tagesUmsatz{Tag: heute})
	return &k.Tage[len(k.Tage)-1]
}

func gemeinsameVerantwortliche(a, b *unternehmenEintrag) bool {
	if a == nil || b == nil {
		return false
	}
	for _, v := range a.Verantwortliche {
		if b.istVerantwortlich(v) {
			return true
		}
	}
	return false
}

func aktivAb() int64 {
	if o := wirtschaftAktivOverride.Load(); o != 0 {
		return o
	}
	return wirtschaftAktivAbUnix
}

// knotenTageLocked: seit wie vielen Tagen DIESER KNOTEN vollstaendig Buch
// fuehrt (ab Aktivierung bzw. buchSeit). w.mu gehalten.
func (w *wirtschaft) knotenTageLocked(jetzt int64) int64 {
	ab := aktivAb()
	if w.buchSeit > ab {
		ab = w.buchSeit
	}
	if t := (jetzt - ab) / 86400; t > 0 {
		return t
	}
	return 0
}

// mittelTageLocked: ueber wie viele Tage der Umsatz eines Unternehmens
// gemittelt wird -- die bekannten Tage, mindestens 30 (ein neues Unternehmen
// wird nicht aus wenigen Tagen hochgerechnet), hoechstens fenster.
// w.mu gehalten.
func (w *wirtschaft) mittelTageLocked(e *unternehmenEintrag, jetzt, fenster int64) int64 {
	ab := aktivAb()
	if e != nil && e.EroeffnetAm > ab {
		ab = e.EroeffnetAm
	}
	if w.buchSeit > ab {
		ab = w.buchSeit
	}
	// Kalendertage einschliesslich des ersten und des heutigen: sonst fiele
	// der Umsatz des Eroeffnungstags aus dem Fenster (monatsUmsatzLocked).
	tage := unixTag(jetzt) - unixTag(ab) + 1
	if tage < umsatzMindestTage {
		tage = umsatzMindestTage
	}
	if tage > fenster {
		tage = fenster
	}
	return tage
}

// umsatzLocked: der Monatsumsatz, der zaehlt -- der hoehere aus dem
// 90-Tage-Durchschnitt und dem Jahresdurchschnitt. Ein Saisonbetrieb
// (Skiverleih, Hofladen, Weihnachtsgeschaeft) verdient in wenigen Monaten
// und braucht danach seine Ruecklage; der 90-Tage-Durchschnitt allein
// wuerde sie nach der Saison als Horten behandeln. Gemessen wird in beiden
// Faellen echter Umsatz, niemand bekommt einen Vorteil. w.mu gehalten.
func (w *wirtschaft) umsatzLocked(addr string, jetzt int64) float64 {
	e := w.unternehmen[addr]
	k := w.kontoLocked(addr, jetzt)
	u90 := w.monatsUmsatzLocked(k, w.mittelTageLocked(e, jetzt, umsatzFensterTage), jetzt)
	uJahr := w.monatsUmsatzLocked(k, w.mittelTageLocked(e, jetzt, umsatzJahrTage), jetzt)
	return math.Max(u90, uJahr)
}

// inGruendungLocked: ist das Unternehmen in seinem ersten halben Jahr, und
// hat die Person, die es eroeffnet hat, in den zwoelf Monaten davor kein
// anderes eroeffnet? Folgt allein aus dem Register (Konsens). w.mu gehalten.
func (w *wirtschaft) inGruendungLocked(e *unternehmenEintrag, jetzt int64) bool {
	if e == nil || len(e.Verantwortliche) == 0 || jetzt-e.EroeffnetAm >= gruendungTage*86400 {
		return false
	}
	gruender := e.Verantwortliche[0]
	for _, x := range w.unternehmen {
		if x == e || len(x.Verantwortliche) == 0 || x.Verantwortliche[0] != gruender {
			continue
		}
		if x.EroeffnetAm < e.EroeffnetAm && e.EroeffnetAm-x.EroeffnetAm < gruendungAbstandTage*86400 {
			return false
		}
		// gleiche Sekunde: das mit der kleineren Adresse gilt als erstes
		if x.EroeffnetAm == e.EroeffnetAm && x.Adresse < e.Adresse {
			return false
		}
	}
	return true
}

// erstesOffenesLocked: ist e das aelteste noch offene Unternehmen der Person,
// die es eroeffnet hat (Verantwortliche[0])? Bei gleicher Sekunde gilt die
// kleinere Adresse als erstes. Folgt allein aus dem Register (Konsens).
// Je Gruenderin ist so immer hoechstens EIN Unternehmen "wie ein Mensch"
// gestellt; ihr Freibetrag wird mit ihrem eigenen Guthaben geteilt
// (liegegeldLocked), also nie verdoppelt.
//
// Aufwand: ein Durchlauf ueber das Register, wie inGruendungLocked. Im
// Tageslauf also quadratisch in der Zahl der Unternehmen; bei 10.000
// Unternehmen 10^8 einfache Vergleiche am Tag. Vor einer Groessenordnung
// darueber gehoert ein Index her. w.mu gehalten.
func (w *wirtschaft) erstesOffenesLocked(e *unternehmenEintrag) bool {
	if !e.offen() || len(e.Verantwortliche) == 0 {
		return false
	}
	gruender := e.Verantwortliche[0]
	for _, x := range w.unternehmen {
		if x == e || !x.offen() || len(x.Verantwortliche) == 0 || x.Verantwortliche[0] != gruender {
			continue
		}
		if x.EroeffnetAm < e.EroeffnetAm || (x.EroeffnetAm == e.EroeffnetAm && x.Adresse < e.Adresse) {
			return false
		}
	}
	return true
}

// menschUmlaufFuer: was ein Mensch mit diesem Guthaben im Monat zahlt --
// bis zur Vermoegensgrenze, die fuer Menschen gilt.
func menschUmlaufFuer(stand float64) float64 {
	return float64(math.Max(0, stand-menschSparFreibetrag) * menschUmlaufMonat)
}

// liegegeldLocked: Liegegeld pro Monat fuer ein Unternehmen bei diesem Stand.
// Weniger als 30 Tage Daten auf diesem Knoten: 0 (siehe Kopf).
//
// GRUENDUNG. Im ersten halben Jahr werden Gruenderin und Firma zusammen nie
// besser gestellt als ein Mensch: Das Geld in der Firma kostet genau so viel,
// wie es zusaetzlich kosten wuerde, laege es noch bei der Gruenderin
// (gruenderStand). Beide teilen sich den Sparfreibetrag und die Grenze fuer
// Menschen (25.000 AEQ); was darueber liegt, zahlt nach den Regeln fuer
// Unternehmen. Kein Vorrecht und keine Luecke (eine Scheinfirma verdoppelt
// die Grenze nicht), aber auch kein Nachteil: Startkapital kostet in der
// Firma nicht mehr als in der eigenen Tasche. Einmal je Mensch in zwoelf
// Monaten (inGruendungLocked). w.mu gehalten.
func (w *wirtschaft) liegegeldLocked(addr string, stand, gruenderStand float64, jetzt int64) float64 {
	if w.knotenTageLocked(jetzt) < umsatzMindestTage {
		return 0
	}
	umsatz := w.umsatzLocked(addr, jetzt)
	normal := liegegeldFuerStand(stand, umsatz)
	e := w.unternehmen[addr]
	// Ab der zweiten Stufe (wirtschaft2.go, A) gilt die Rechnung "wie ein
	// Mensch" dauerhaft fuer das erste offene Unternehmen jeder Gruenderin,
	// nicht nur im ersten halben Jahr: ein kleiner Laden zahlt nie mehr als ein
	// Mensch mit demselben Guthaben.
	if !w.inGruendungLocked(e, jetzt) && !(wirtschaft2Aktiv(jetzt) && w.erstesOffenesLocked(e)) {
		return normal
	}
	g := math.Max(0, gruenderStand)
	platz := math.Max(0, registrationGrant*wealthCapMultiplier-g)
	unten := math.Min(stand, platz)
	wieMensch := menschUmlaufFuer(g+unten) - menschUmlaufFuer(g) +
		liegegeldFuerStand(stand, umsatz) - liegegeldFuerStand(unten, umsatz)
	return math.Min(normal, wieMensch)
}

// monatsUmsatzLocked: anrechenbarer Umsatz pro Monat (30 Tage) im Durchschnitt
// der bekannten Tage. Menschen gedeckelt, Unternehmen nur Ueberschuss. w.mu gehalten.
func (w *wirtschaft) monatsUmsatzLocked(k *buchKonto, tage, jetzt int64) float64 {
	if tage <= 0 {
		return 0
	}
	grenze := unixTag(jetzt) - tage
	var mensch, ein, aus, firmen float64
	for _, t := range k.Tage {
		if t.Tag > grenze {
			mensch += t.Mensch
			ein += t.BEin
			aus += t.BAus
			firmen += t.Firmen
		}
	}
	// mensch (und firmen) kann durch Rueckzahlungen (rueckzahlungLocked)
	// unter null fallen, wenn der Einkauf schon aus dem Fenster ist.
	//
	// Zwischen Unternehmen zaehlt der hoehere Wert aus dem Ueberschuss
	// (Eingaenge minus Zahlungen an Unternehmen) und der gedeckelten Summe der
	// Eingaenge (wirtschaft2.go, B). Firmen ist vor der zweiten Stufe immer 0,
	// dann ist das genau die alte Rechnung.
	unternehmen := math.Max(math.Max(0, ein-aus), math.Max(0, firmen))
	return (math.Max(0, mensch) + unternehmen) * 30 / float64(tage)
}

// quartalLocked: Gezaehlt auf das laufende Quartal bringen; das eben
// abgelaufene bleibt als GezaehltVorher. w.mu gehalten.
func (k *buchKonto) quartalLocked(jetzt int64) {
	q := quartalVon(jetzt)
	if k.GzQuartal == q {
		return
	}
	k.GezaehltVorher = nil
	if naechstesQuartal(k.GzQuartal) == q {
		k.GezaehltVorher = k.Gezaehlt
	}
	k.GzQuartal, k.Gezaehlt = q, nil
}

func naechstesQuartal(q int) int {
	if q%10 == 4 {
		return (q/10+1)*10 + 1
	}
	return q + 1
}

// rueckzahlungLocked: zahlt ein Unternehmen einem Menschen Geld, hebt das
// auf, was dessen Einkaeufe dort als Umsatz gezaehlt haben (dieses und
// voriges Quartal). Geld, das an denselben Menschen zurueckgeht, war kein
// Umsatz: sonst kaufen Freunde ein, bekommen das Geld als "Lohn" zurueck,
// und der Freibetrag waechst ohne einen echten Verkauf. Rueckerstattungen
// fuer zurueckgegebene Ware fallen genauso heraus -- richtig so. Kauft eine
// Angestellte bei ihrem Arbeitgeber ein, zaehlt ihr Einkauf dort nicht;
// das kostet das Unternehmen wenig. w.mu gehalten.
func rueckzahlungLocked(fk, mensch *buchKonto, firma string, amount float64, jetzt int64) {
	mensch.quartalLocked(jetzt)
	rest := amount
	for _, m := range []map[string]float64{mensch.Gezaehlt, mensch.GezaehltVorher} {
		if rest <= 0 || m == nil || m[firma] <= 0 {
			continue
		}
		n := math.Min(rest, m[firma])
		m[firma] -= n
		rest -= n
		fk.tagLocked(jetzt).Mensch -= n
	}
}

// zahlungZwischenFirmenLocked (wirtschaft2.go, B): Unternehmen from zahlt
// Unternehmen to.
//
//  1. Rueckzahlung: Hat to vorher bei from eingekauft (fk ist dabei Verkaeufer
//     gewesen), hebt diese Zahlung das auf, was davon bei from als Umsatz
//     gezaehlt hat -- wie bei Menschen (rueckzahlungLocked). Hin und zurueck
//     zwischen zwei Firmen bringt so nur einer Seite etwas.
//  2. Zaehlen: Bei to zaehlt die Zahlung als Umsatz, je zahlendem Unternehmen
//     hoechstens menschZaehltJeUntQuartal im Kalenderquartal (Zaehler beim
//     Zahler: Gezaehlt[to]).
//
// w.mu gehalten.
func zahlungZwischenFirmenLocked(fk, tk *buchKonto, from, to string, amount float64, jetzt int64) {
	tk.quartalLocked(jetzt)
	rest := amount
	for _, m := range []map[string]float64{tk.Gezaehlt, tk.GezaehltVorher} {
		if rest <= 0 || m == nil || m[from] <= 0 {
			continue
		}
		n := math.Min(rest, m[from])
		m[from] -= n
		rest -= n
		fk.tagLocked(jetzt).Firmen -= n
	}

	fk.quartalLocked(jetzt)
	bisher := 0.0
	if fk.Gezaehlt != nil {
		bisher = fk.Gezaehlt[to]
	}
	if n := math.Min(amount, math.Max(0, menschZaehltJeUntQuartal-bisher)); n > 0 {
		if fk.Gezaehlt == nil {
			fk.Gezaehlt = map[string]float64{}
		}
		fk.Gezaehlt[to] = bisher + n
		tk.tagLocked(jetzt).Firmen += n
	}
}

// liegegeldFuerStand: Liegegeld pro Monat bei diesem Guthaben und Monatsumsatz.
func liegegeldFuerStand(stand, umsatz float64) float64 {
	frei := math.Max(unternehmenSockel, umsatzFreiFaktor*umsatz)
	stufe2 := math.Max(unternehmenSockel, umsatzStufe2Faktor*umsatz)
	mittel := math.Max(0, math.Min(stand, stufe2)-frei)
	hoch := math.Max(0, stand-stufe2)
	return float64(mittel*liegeRate1Monat) + float64(hoch*liegeRate2Monat)
}

// ------------------------------------------------------------ Gebuehren

// gebuehrMitWirtschaft ersetzt ueberweisungsGebuehrFuer ab der Aktivierung:
//   - Mensch: die ersten 1.000 AEQ Ausgaben im Monat gebuehrenfrei, danach
//     0,1 % ohne Aufschlagstufen (Konzept Abschnitt 3).
//   - Unternehmen -> Mensch: 0 (Lohn, Entnahme, Erstattung).
//   - Unternehmen -> sonst und freie Adresse: 0,1 %.
//
// Vor der Aktivierung gilt die bisherige Gebuehr mit Aufschlag unveraendert --
// sonst aendert sich das Nachspielen bestehender Bloecke.
//
// Die Buchfuehrung wird nur gelesen (kontoAnsichtLocked): Eine Ueberweisung,
// die danach abgelehnt wird, hinterlaesst dort nichts.
func (cs *ChainState) gebuehrMitWirtschaft(from, to string, fromArt, toArt kontoart, amount, guthaben float64, jetzt int64) float64 {
	if !wirtschaftAktiv(jetzt) {
		return ueberweisungsGebuehrFuer(amount, guthaben)
	}
	if gleichgewichtAktiv(jetzt) {
		return 0 // wirtschaft3.go, e: keine Ueberweisungsgebuehr
	}
	switch fromArt {
	case artMensch:
		w := cs.wirt()
		var frei float64
		w.mitSperre(func() { frei = math.Max(0, menschFreiAusgabenMonat-w.kontoAnsichtLocked(from, jetzt).Ausgegeben) })
		return grundGebuehr(math.Max(0, amount-frei))
	case artUnternehmen:
		if toArt == artMensch {
			return 0
		}
	}
	return grundGebuehr(amount)
}

// grundGebuehr: 0,1 % ohne Aufschlag, auf Mikro-AEQ gerundet.
func grundGebuehr(betrag float64) float64 {
	if betrag <= 0 || math.IsNaN(betrag) || math.IsInf(betrag, 0) {
		return 0
	}
	return round6(betrag * float64(ueberweisungsGebuehrBps) / 10_000)
}

// pruefeEmpfaengerWirtschaft: eine freie Adresse haelt hoechstens 250 AEQ (freiGrenze).
// Nur bei der Annahme -- das Nachspielen bestehender Bloecke aendert sich nicht.
func pruefeEmpfaengerWirtschaft(toArt kontoart, standVorher, zufluss float64, jetzt int64) error {
	if !wirtschaftAktiv(jetzt) || toArt != artFrei {
		return nil
	}
	if standVorher+zufluss > freiGrenze+1e-9 {
		return fmt.Errorf("recipient is a free address and may hold at most %.0f AEQ (Empfaenger ist eine freie Adresse: hoechstens %.0f AEQ; fuer mehr ein Unternehmenskonto eroeffnen)", freiGrenze, freiGrenze)
	}
	return nil
}

// nachUeberweisung fuehrt Monatszaehler und Umsatz nach einer Ueberweisung.
// Buchfuehrung, kein Konsens (siehe Kopf); gespeichert in der Transaktion aus ctx.
// buchfuehrungNoetig: zwischen zwei freien Adressen bucht nachUeberweisung
// nichts -- keiner der Faelle unten trifft, und Monatszaehler fuehren nur
// Menschen und Unternehmen. Bis 29.09.2026 legte die Funktion trotzdem fuer
// beide Adressen ein Buchkonto an und schrieb es in die Datenbank: beim
// Nachspielen auf C2 drei Viertel der Zeit des Buendelpfads (buendel_teile:
// buch 13,2 + buch_schreiben 12,4 von 34 ms je 1.000 Ueberweisungen), unter
// der globalen Sperre. Gelesen wird ein solches Buchkonto nur ueber
// kontoLocked, das es bei Bedarf gleich angelegt haette (Monat aktuell,
// Zaehler null); Eingezahlt fuehrt nachEinzahlung unabhaengig davon. Kein
// Buchkonto ist Teil des StateRoot.
func buchfuehrungNoetig(fromArt, toArt kontoart) bool {
	return fromArt != artFrei || toArt != artFrei
}

func (cs *ChainState) nachUeberweisung(ctx context.Context, from, to string, fromArt, toArt kontoart, amount, gebuehr, fromNach, toNach float64, jetzt int64) error {
	if !wirtschaftAktiv(jetzt) || fromArt == artSystem || toArt == artSystem || amount <= 0 {
		return nil
	}
	if !buchfuehrungNoetig(fromArt, toArt) {
		return nil
	}
	w := cs.wirt()
	w.mitSperre(func() { cs.buchUeberweisungLocked(w, from, to, fromArt, toArt, amount, jetzt) })
	return cs.speichereBuchCtx(ctx, from, to)
}

// buchUeberweisungLocked: der Buchungsteil von nachUeberweisung, unter w.mu.
func (cs *ChainState) buchUeberweisungLocked(w *wirtschaft, from, to string, fromArt, toArt kontoart, amount float64, jetzt int64) {
	fk := w.kontoLocked(from, jetzt)
	tk := w.kontoLocked(to, jetzt)
	fromU, toU := w.offenesUnternehmenLocked(from), w.offenesUnternehmenLocked(to)

	switch {
	case fromArt == artMensch:
		fk.Ausgegeben += amount
		if toArt == artUnternehmen && !toU.istVerantwortlich(from) {
			fk.quartalLocked(jetzt)
			bisher := 0.0
			if fk.Gezaehlt != nil {
				bisher = fk.Gezaehlt[to]
			}
			if n := math.Min(amount, math.Max(0, menschZaehltJeUntQuartal-bisher)); n > 0 {
				if fk.Gezaehlt == nil {
					fk.Gezaehlt = map[string]float64{}
				}
				fk.Gezaehlt[to] = bisher + n
				tk.tagLocked(jetzt).Mensch += n
			}
		}
	case fromArt == artUnternehmen && toArt == artMensch:
		if fromU.istVerantwortlich(to) {
			fk.Entnahmen += amount
		} else {
			fk.LohnGezahlt += amount
			tk.Lohn += amount
			rueckzahlungLocked(fk, tk, from, amount, jetzt)
		}
	case fromArt == artUnternehmen && toArt == artUnternehmen:
		if !gemeinsameVerantwortliche(fromU, toU) {
			fk.tagLocked(jetzt).BAus += amount
			tk.tagLocked(jetzt).BEin += amount
			if wirtschaft2Aktiv(jetzt) {
				zahlungZwischenFirmenLocked(fk, tk, from, to, amount, jetzt)
			}
		}
	}
	if toArt == artUnternehmen {
		tk.Einnahmen += amount
	}
}

// ausstiegsAbgabe: 2 % auf AEQ -> Stable. Abgabefrei ist, was das Konto
// selbst von Stable in AEQ getauscht hat (Eingezahlt): wer Geld einzahlt und
// wieder abhebt, gewinnt nichts und nimmt niemandem etwas. Menschen tauschen
// darueber hinaus 3.000 AEQ im Monat ohne Abgabe, egal woher (Konzept Abschnitt 3).
func (cs *ChainState) ausstiegsAbgabe(addr string, art kontoart, amountIn float64, jetzt int64) float64 {
	if !wirtschaftAktiv(jetzt) || amountIn <= 0 || art == artSystem {
		return 0
	}
	w := cs.wirt()
	var rest, frei float64
	w.mitSperre(func() {
		k := w.kontoLocked(addr, jetzt)
		rest = amountIn - math.Min(amountIn, math.Max(0, k.Eingezahlt))
		if art == artMensch {
			frei = math.Max(0, menschTauschFreiMonat-k.Getauscht)
		}
	})
	return round6(math.Max(0, rest-frei) * ausstiegsAbgabeBps / 10_000)
}

// nachTausch: AEQ -> Stable verbucht. Zuerst wird die eigene Einlage
// aufgebraucht, der Rest zaehlt gegen den Monatsfreibetrag.
func (cs *ChainState) nachTausch(ctx context.Context, addr string, amountIn float64, jetzt int64) error {
	if !wirtschaftAktiv(jetzt) {
		return nil
	}
	w := cs.wirt()
	w.mitSperre(func() {
		k := w.kontoLocked(addr, jetzt)
		aus := math.Min(amountIn, math.Max(0, k.Eingezahlt))
		k.Eingezahlt = round6(k.Eingezahlt - aus)
		k.Getauscht += amountIn - aus
	})
	return cs.speichereBuchCtx(ctx, addr)
}

// nachEinzahlung: Stable -> AEQ verbucht (aeqErhalten).
func (cs *ChainState) nachEinzahlung(ctx context.Context, addr string, aeqErhalten float64, jetzt int64) error {
	if !wirtschaftAktiv(jetzt) || aeqErhalten <= 0 {
		return nil
	}
	w := cs.wirt()
	w.mitSperre(func() {
		k := w.kontoLocked(addr, jetzt)
		k.Eingezahlt = round6(k.Eingezahlt + aeqErhalten)
	})
	return cs.speichereBuchCtx(ctx, addr)
}

// ------------------------------------------------------------ Umlauf (taeglich)

// gruenderVon: die Person, die das Unternehmen eroeffnet hat ("" = keine).
func (cs *ChainState) gruenderVon(unternehmen string) string {
	w := cs.wirt()
	gruender := ""
	w.mitSperre(func() {
		if e := w.unternehmen[unternehmen]; e != nil && len(e.Verantwortliche) > 0 {
			gruender = e.Verantwortliche[0]
		}
	})
	return gruender
}

// gruenderStand: Guthaben der Person, die das Unternehmen eroeffnet hat
// (fuer die Gruendungsphase, liegegeldLocked). Im Tagesdurchlauf in derselben
// Reihenfolge gelesen wie beim Nachspielen -- deterministisch. Laedt ein
// kaltes Konto (ensureAccountLoadedCtx): Der Aufrufer haelt cs.mu.Lock().
// Ansichten nehmen gruenderStandAnsichtLocked.
func (cs *ChainState) gruenderStand(unternehmen string) float64 {
	gruender := cs.gruenderVon(unternehmen)
	if gruender == "" {
		return 0
	}
	cs.ensureAccountLoadedCtx(context.Background(), gruender)
	if acc, ok := cs.accounts.Get(gruender); ok {
		return acc.Balance.Float()
	}
	return 0
}

// gruenderStandAnsichtLocked ist gruenderStand fuer Ansichten: der Stand der
// Person, die das Unternehmen eroeffnet hat, aus cs.accounts oder aus v
// (kontostandAnsichtLocked). Es setzt kein Konto ein und fragt die
// Datenbank nicht; v liest der Aufrufer vor seiner Sperre mit
// kontostandVorLesen fuer gruenderVon(unternehmen). Der Aufrufer haelt cs.mu,
// zum Lesen genuegt.
func (cs *ChainState) gruenderStandAnsichtLocked(unternehmen string, v kontostandVorab) (float64, error) {
	gruender := cs.gruenderVon(unternehmen)
	if gruender == "" {
		return 0, nil
	}
	stand, err := cs.kontostandAnsichtLocked(gruender, v)
	if err != nil {
		return 0, err
	}
	return stand.Float(), nil
}

// umlaufMindestBetrag: kleinere Betraege je Konto und Durchlauf werden nicht
// eingezogen, zugunsten des Kontoinhabers. Ohne diese Schwelle erzeugten
// Tausende Kleinstkonten (meist unter 1 AEQ) jeden Tag je eine Buchung ueber
// Millionstel-AEQ -- Bloecke und Explorer voll, fuer das Grundeinkommen nichts.
const umlaufMindestBetrag = 0.001

// umlaufBetrag: was ein Konto fuer den Zeitraum sekunden schuldet. Der
// Aufrufer haelt cs.mu.Lock() (gruenderStand laedt ein kaltes Konto).
func (cs *ChainState) umlaufBetrag(addr string, art kontoart, stand float64, jetzt, sekunden int64) float64 {
	return cs.umlaufBetragMit(addr, art, stand, jetzt, sekunden, cs.gruenderStand)
}

// umlaufBetragMit ist umlaufBetrag; gruender liefert das Guthaben der Person,
// die ein Unternehmen eroeffnet hat. umlaufBetrag gibt gruenderStand mit,
// die Ansicht handleWirtschaftKonto eine Fassung, die kein Konto einsetzt.
// Der Aufrufer haelt cs.mu (cs.satzPlan, Konten).
func (cs *ChainState) umlaufBetragMit(addr string, art kontoart, stand float64, jetzt, sekunden int64, gruender func(string) float64) float64 {
	b := cs.umlaufBetragRohMit(addr, art, stand, jetzt, sekunden, gruender)
	if b < umlaufMindestBetrag {
		return 0
	}
	return b
}

// umlaufBetragRoh: umlaufBetrag ohne die Schwelle umlaufMindestBetrag. Der
// Aufrufer haelt cs.mu.Lock() (gruenderStand laedt ein kaltes Konto).
func (cs *ChainState) umlaufBetragRoh(addr string, art kontoart, stand float64, jetzt, sekunden int64) float64 {
	return cs.umlaufBetragRohMit(addr, art, stand, jetzt, sekunden, cs.gruenderStand)
}

// umlaufBetragRohMit ist umlaufBetragRoh; gruender wie bei umlaufBetragMit.
// Der Aufrufer haelt cs.mu (cs.satzPlan, Konten).
func (cs *ChainState) umlaufBetragRohMit(addr string, art kontoart, stand float64, jetzt, sekunden int64, gruender func(string) float64) float64 {
	if stand <= 0 || sekunden <= 0 {
		return 0
	}
	anteil := float64(sekunden) / sekundenJeMonat
	if gleichgewichtAktiv(jetzt) {
		return gleichgewichtUmlauf(art, stand, anteil, cs.gleichgewichtSatzZuLocked(jetzt)) // wirtschaft3.go, satz_plan.go
	}
	switch art {
	case artMensch:
		return round6(math.Max(0, stand-menschSparFreibetrag) * menschUmlaufMonat * anteil)
	case artFrei:
		return round6(stand * freiUmlaufMonat * anteil)
	case artUnternehmen:
		g := gruender(addr)
		w := cs.wirt()
		w.mu.Lock()
		defer w.mu.Unlock()
		return round6(w.liegegeldLocked(addr, stand, g, jetzt) * anteil)
	}
	return 0
}

// umlaufLocked berechnet die Umlauf-Transaktionen eines Tagesdurchlaufs und
// wendet sie an. Reihenfolge nach Adresse, damit jeder Knoten dieselbe
// Folge sieht. Vor der Aktivierung leer. Caller haelt cs.mu.
//
// Schreibt alle Konten am Ende in einem Vorgang. Die Tagesrunde nimmt
// umlaufSammelndLocked und schreibt erst nach dem Grundeinkommen -- dann
// geht jedes Konto, das beides beruehrt, nur einmal in die Datenbank.
func (cs *ChainState) umlaufLocked(ctx context.Context, at int64) ([]Transaction, error) {
	sammler := neuerKontenSammler()
	txs, err := cs.umlaufSammelndLocked(ctx, at, sammler)
	if err != nil {
		return nil, err
	}
	if err := cs.saveAccountsToDBBatchCtx(ctx, sammler.konten); err != nil {
		return nil, fmt.Errorf("umlauf: Konten schreiben: %w", err)
	}
	return txs, nil
}

// umlaufSammelndLocked: umlaufLocked ohne den Schreibvorgang -- die Konten
// stehen danach in sammler, ihre Blaetter der StateRoot sind fortgeschrieben.
// Der Aufrufer MUSS sammler in derselben Transaktion schreiben, bevor etwas
// diese Konten aus der Datenbank liest.
func (cs *ChainState) umlaufSammelndLocked(ctx context.Context, at int64, sammler *kontenSammler) ([]Transaction, error) {
	if !wirtschaftAktiv(at) {
		return nil, nil
	}
	w := cs.wirt()
	sekunden := int64(86400)
	w.mitSperre(func() {
		if w.letzterUmlauf > 0 {
			sekunden = at - w.letzterUmlauf
		}
	})
	if sekunden <= 0 {
		return nil, nil
	}
	if sekunden > 7*86400 {
		sekunden = 7 * 86400
	}

	// Wer schulden koennte (wirtschaft3.go): bis zum Gleichgewicht wie
	// bisher, danach jedes Konto mit Guthaben oder LP-Anteilen.
	adressen, err := cs.umlaufKandidatenLocked(cs.dbExecCtx(ctx), at)
	if err != nil {
		return nil, fmt.Errorf("umlauf: %w", err)
	}

	// Alle Konten der Runde gesammelt (replay_konten_sammler.go) statt zwei
	// Schreibvorgaengen je Konto (Konto und Topf): gemessen mit 20.000 Konten
	// (BenchmarkTagesrundeDB) stand der Knoten sonst fast eine Minute.
	// Dieselbe Datenbanktransaktion, dieselben Endstaende; das Blatt der
	// StateRoot schreibt applyUmlaufDeltaLocked je Konto fort.
	var txs []Transaction
	for _, a := range adressen {
		cs.ensureAccountLoadedCtx(ctx, a)
		acc, ok := cs.accounts.Get(a)
		if !ok {
			continue
		}
		art := cs.umlaufArt(a, acc.IsHuman)
		betrag := cs.umlaufBetrag(a, art, cs.umlaufStandLocked(acc, at), at, sekunden)
		if betrag <= 0 {
			continue
		}
		if err := cs.applyUmlaufDeltaLocked(ctx, a, betrag, at, sammler); err != nil {
			return nil, err
		}
		txs = append(txs, Transaction{Type: "umlauf", Wallet: a, Amount: betrag, DistributionAt: at})
	}
	w.mitSperre(func() { w.letzterUmlauf = at })
	cs.speichereLetztenUmlauf(ctx, at)
	return txs, nil
}

// applyUmlaufDeltaLocked: Betrag vom Konto ins Grundeinkommen. Auf das
// Guthaben gedeckelt -- ein Block nimmt nie mehr, als da ist. Caller haelt cs.mu.
//
// sammler != nil: Konto und Topf werden nicht sofort geschrieben, sondern
// gesammelt (Erzeuger: am Ende der Runde, Nachspielen: am Ende des Blocks,
// replay_konten_sammler.go). Das Blatt der StateRoot wird trotzdem sofort
// fortgeschrieben. nil: wie bisher je Konto.
func (cs *ChainState) applyUmlaufDeltaLocked(ctx context.Context, wallet string, amount float64, at int64, sammler *kontenSammler) error {
	wallet = strings.ToLower(strings.TrimSpace(wallet))
	if amount <= 0 || math.IsNaN(amount) || math.IsInf(amount, 0) {
		return fmt.Errorf("umlauf %s: Betrag %v: %w", wallet, amount, ErrZustandLehntAb)
	}
	if !umlaufZahlt(wallet) {
		return fmt.Errorf("umlauf %s: Systemadresse: %w", wallet, ErrZustandLehntAb)
	}
	cs.ensureAccountLoadedCtx(ctx, wallet)
	acc, ok := cs.accounts.Get(wallet)
	if !ok {
		return nil
	}
	b := NewDecimal(amount)
	// Ab umlaufMitLPAbUnix: fehlt Guthaben, wird der Rest aus den LP-Anteilen
	// geloest -- dieselbe Funktion wie bei der Vermoegensgrenze, auf jedem
	// Knoten mit demselben Pool-Stand, also dasselbe Ergebnis.
	aufgeloest := false
	if at >= umlaufMitLPAbUnix && b > acc.Balance && acc.LPShares > 0 {
		frei, err := cs.releaseLPForAEQ(ctx, acc, b.Sub(acc.Balance).Float())
		if err != nil {
			return fmt.Errorf("umlauf %s: LP aufloesen: %w", wallet, err)
		}
		aufgeloest = frei > 0
	}
	if b > acc.Balance {
		b = acc.Balance
	}
	speichern := func(a *AccountState) error {
		if sammler != nil {
			cs.updateAccountLeafLocked(a)
			sammler.hinzufuegen(a)
			return nil
		}
		return cs.saveAccountToDBCtx(ctx, a)
	}
	if b <= 0 {
		if aufgeloest {
			if err := speichern(acc); err != nil {
				return fmt.Errorf("umlauf %s: %w", wallet, err)
			}
		}
		return nil
	}
	acc.Balance = acc.Balance.Sub(b)
	if err := speichern(acc); err != nil {
		return fmt.Errorf("umlauf %s: %w", wallet, err)
	}
	cs.ensureAccountLoadedCtx(ctx, ubiPoolAddr)
	ubiAcc, ok := cs.accounts.Get(ubiPoolAddr)
	if !ok {
		ubiAcc = &AccountState{Address: ubiPoolAddr}
		cs.accounts.Set(ubiPoolAddr, ubiAcc)
	}
	ubiAcc.Balance = ubiAcc.Balance.Add(b)
	if err := speichern(ubiAcc); err != nil {
		return fmt.Errorf("umlauf: Grundeinkommen: %w", err)
	}
	w := cs.wirt()
	w.mitSperre(func() { w.umlaufZeitLocked(at) })
	return nil
}

// rundenZeitStrengAbUnix: ab Bloecken mit dieser Zeit (07.10.2026 00:00 UTC)
// lehnt das Nachspielen eine Tagesrunde ab, deren Zeitpunkt nach dem Block
// liegt. Der Erzeuger waehlt ubiAt, bevor er den Block baut -- die Rundenzeit
// liegt also nie spaeter als der Block. Vorher nur beobachtet (nachrechnen.go,
// "rundenmarke"); aeltere Bloecke spielen unveraendert nach.
const rundenZeitStrengAbUnix int64 = 1791331200

// rundenZeitNachBlock: true, wenn eine Rundenzeit (umlauf,
// distribution_round_marker) mehr als eine Minute Uhrenspiel nach dem Block
// liegt und der Block unter die strenge Regel faellt.
func rundenZeitNachBlock(at, blockZeit int64) bool {
	return blockZeit >= rundenZeitStrengAbUnix && at > blockZeit+60
}

// umlaufZeitFortschreibenLocked: die Tagesrunde zu at ist gelaufen -- auch
// wenn niemand etwas zahlen musste. Aufgerufen ueber die Rundenmarke
// (applyDistributionRoundMarkerDeltaLocked), auf dem Erzeuger wie beim
// Nachspielen, und gespeichert.
//
// Wirtschaftspruefung 29.09.2026, C3: Der Erzeuger setzte letzterUmlauf in
// jeder Runde (umlaufLocked), nachspielende Knoten nur in Runden mit einer
// Umlauf-Transaktion und ohne es zu speichern. Uebernahm ein solcher Knoten
// die Erzeugung nach einer Runde ohne Umlauf, rechnete er den Zeitraum
// doppelt ab (Deckel erst bei 7 Tagen), und die Liegegeld-Pruefung meldete
// falsche Abweichungen. Caller haelt cs.mu.
func (cs *ChainState) umlaufZeitFortschreibenLocked(ctx context.Context, at int64) {
	if !wirtschaftAktiv(at) {
		return
	}
	w := cs.wirt()
	w.mitSperre(func() { w.umlaufZeitLocked(at) })
	cs.speichereLetztenUmlauf(ctx, at)
}

// umlaufZeitLocked: die Umlaufzeit fortschreiben, unter w.mu.
func (w *wirtschaft) umlaufZeitLocked(at int64) {
	if at > w.letzterUmlauf {
		w.laufAt, w.laufVorher = at, w.letzterUmlauf
		w.letzterUmlauf = at
	}
}

// ------------------------------------------------------------ Register (Konsens)

func normAdresse(a string) (string, bool) {
	a = strings.ToLower(strings.TrimSpace(a))
	if len(a) != 42 || !strings.HasPrefix(a, "0x") {
		return "", false
	}
	for _, c := range a[2:] {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return "", false
		}
	}
	return a, true
}

func normName(n string) string {
	n = strings.TrimSpace(n)
	n = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == '\t' || r == '|' {
			return ' '
		}
		return r
	}, n)
	if r := []rune(n); len(r) > 60 {
		n = string(r[:60])
	}
	return n
}

// pruefeMenschLocked: registrierter Mensch? Caller haelt cs.mu.
func (cs *ChainState) pruefeMenschLocked(ctx context.Context, addr string) error {
	cs.ensureAccountLoadedCtx(ctx, addr)
	acc, ok := cs.accounts.Get(addr)
	if !ok || !acc.IsHuman {
		return fmt.Errorf("%s ist kein registrierter Mensch: %w", addr, ErrZustandLehntAb)
	}
	return nil
}

// applyUnternehmenEroeffnenLocked traegt ein Unternehmenskonto ein.
// Deterministisch aus dem Zustand -- Erzeuger und Nachspielen pruefen gleich.
func (cs *ChainState) applyUnternehmenEroeffnenLocked(ctx context.Context, unternehmen, mensch, name, kategorie string, at int64) error {
	if !wirtschaftAktiv(at) {
		return fmt.Errorf("unternehmen_eroeffnen vor der Aktivierung: %w", ErrZustandLehntAb)
	}
	u, ok1 := normAdresse(unternehmen)
	m, ok2 := normAdresse(mensch)
	if !ok1 || !ok2 || u == m {
		return fmt.Errorf("unternehmen_eroeffnen: ungueltige Adressen: %w", ErrZustandLehntAb)
	}
	kategorie = strings.ToLower(strings.TrimSpace(kategorie))
	if !unternehmenKategorien[kategorie] {
		return fmt.Errorf("unternehmen_eroeffnen: unbekannte Kategorie %q: %w", kategorie, ErrZustandLehntAb)
	}
	if istSystemAdresse(u) {
		return fmt.Errorf("unternehmen_eroeffnen: Systemadresse: %w", ErrZustandLehntAb)
	}
	if err := cs.pruefeMenschLocked(ctx, m); err != nil {
		return err
	}
	cs.ensureAccountLoadedCtx(ctx, u)
	if acc, ok := cs.accounts.Get(u); ok && acc.IsHuman {
		return fmt.Errorf("unternehmen_eroeffnen: %s ist ein Mensch: %w", u, ErrZustandLehntAb)
	}
	w := cs.wirt()
	var e *unternehmenEintrag
	var err error
	w.mitSperre(func() {
		if w.offenesUnternehmenLocked(u) != nil {
			err = fmt.Errorf("unternehmen_eroeffnen: %s ist schon ein Unternehmen: %w", u, ErrZustandLehntAb)
			return
		}
		if len(w.unternehmenVon(m)) >= maxUnternehmenJeMensch {
			err = fmt.Errorf("unternehmen_eroeffnen: %s ist schon fuer %d Unternehmen verantwortlich: %w", m, maxUnternehmenJeMensch, ErrZustandLehntAb)
			return
		}
		e = &unternehmenEintrag{Adresse: u, Name: normName(name), Kategorie: kategorie, Verantwortliche: []string{m}, EroeffnetAm: at}
		w.unternehmen[u] = e
	})
	if err != nil {
		return err
	}
	return cs.speichereUnternehmen(ctx, e)
}

func (cs *ChainState) applyUnternehmenMitinhaberLocked(ctx context.Context, unternehmen, mensch string, at int64) error {
	if !wirtschaftAktiv(at) {
		return fmt.Errorf("unternehmen_mitinhaber vor der Aktivierung: %w", ErrZustandLehntAb)
	}
	u, ok1 := normAdresse(unternehmen)
	m, ok2 := normAdresse(mensch)
	if !ok1 || !ok2 {
		return fmt.Errorf("unternehmen_mitinhaber: ungueltige Adressen: %w", ErrZustandLehntAb)
	}
	if err := cs.pruefeMenschLocked(ctx, m); err != nil {
		return err
	}
	w := cs.wirt()
	var cp unternehmenEintrag
	var err error
	w.mitSperre(func() {
		e := w.offenesUnternehmenLocked(u)
		switch {
		case e == nil:
			err = fmt.Errorf("unternehmen_mitinhaber: %s ist kein offenes Unternehmen: %w", u, ErrZustandLehntAb)
			return
		case e.istVerantwortlich(m):
			err = fmt.Errorf("unternehmen_mitinhaber: %s ist schon verantwortlich: %w", m, ErrZustandLehntAb)
			return
		case len(e.Verantwortliche) >= maxVerantwortlicheJeUnt:
			err = fmt.Errorf("unternehmen_mitinhaber: hoechstens %d Verantwortliche: %w", maxVerantwortlicheJeUnt, ErrZustandLehntAb)
			return
		case len(w.unternehmenVon(m)) >= maxUnternehmenJeMensch:
			err = fmt.Errorf("unternehmen_mitinhaber: %s ist schon fuer %d Unternehmen verantwortlich: %w", m, maxUnternehmenJeMensch, ErrZustandLehntAb)
			return
		}
		// Anhaengen, nicht sortieren: Verantwortliche[0] ist die Person, die
		// eroeffnet hat (inGruendungLocked, gruenderStand). Bis 02.10.2026 stand
		// hier sort.Strings -- ein Mitinhaber mit kleinerer Adresse wurde damit
		// zum "Gruender", und eine zweite Firma der echten Gruenderin bekam
		// innerhalb von zwoelf Monaten noch einmal die Gruendungsphase. Die
		// Reihenfolge ist trotzdem deterministisch: Blockreihenfolge.
		e.Verantwortliche = append(e.Verantwortliche, m)
		cp = *e
	})
	if err != nil {
		return err
	}
	return cs.speichereUnternehmen(ctx, &cp)
}

// applyUnternehmenSchliessenLocked: nur mit leerem Konto. Danach ist die
// Adresse wieder eine freie Adresse.
func (cs *ChainState) applyUnternehmenSchliessenLocked(ctx context.Context, unternehmen string, at int64) error {
	u, ok := normAdresse(unternehmen)
	if !ok {
		return fmt.Errorf("unternehmen_schliessen: ungueltige Adresse: %w", ErrZustandLehntAb)
	}
	cs.ensureAccountLoadedCtx(ctx, u)
	if acc, ok := cs.accounts.Get(u); ok && acc.Balance.Float() > 0.000001 {
		return fmt.Errorf("unternehmen_schliessen: Konto haelt noch %.6f AEQ -- erst auszahlen: %w", acc.Balance.Float(), ErrZustandLehntAb)
	}
	w := cs.wirt()
	var cp unternehmenEintrag
	var err error
	w.mitSperre(func() {
		e := w.offenesUnternehmenLocked(u)
		if e == nil {
			err = fmt.Errorf("unternehmen_schliessen: %s ist kein offenes Unternehmen: %w", u, ErrZustandLehntAb)
			return
		}
		e.GeschlossenAm = at
		cp = *e
	})
	if err != nil {
		return err
	}
	return cs.speichereUnternehmen(ctx, &cp)
}

// ------------------------------------------------------------ Speicher

func (cs *ChainState) wirtschaftInitDB() {
	if cs.db == nil {
		return
	}
	for _, q := range []string{
		`CREATE TABLE IF NOT EXISTS wirtschaft_unternehmen (
			address TEXT PRIMARY KEY, name TEXT NOT NULL DEFAULT '', kategorie TEXT NOT NULL DEFAULT '',
			verantwortliche TEXT NOT NULL DEFAULT '', eroeffnet_at BIGINT NOT NULL DEFAULT 0, geschlossen_at BIGINT NOT NULL DEFAULT 0)`,
		`CREATE TABLE IF NOT EXISTS wirtschaft_buch (address TEXT PRIMARY KEY, daten TEXT NOT NULL DEFAULT '{}')`,
		`CREATE TABLE IF NOT EXISTS wirtschaft_meta (schluessel TEXT PRIMARY KEY, wert BIGINT NOT NULL DEFAULT 0)`,
	} {
		if _, err := cs.db.Exec(q); err != nil {
			fmt.Printf("[WIRTSCHAFT] Tabelle: %v\n", err)
		}
	}
	cs.spalteOderWarnung("wirtschaft_unternehmen", "verzeichnis", `TEXT NOT NULL DEFAULT ''`)
}

func (cs *ChainState) speichereUnternehmen(ctx context.Context, e *unternehmenEintrag) error {
	if cs.db == nil {
		return nil
	}
	_, err := cs.dbExecCtx(ctx).Exec(`INSERT INTO wirtschaft_unternehmen (address, name, kategorie, verantwortliche, eroeffnet_at, geschlossen_at, verzeichnis)
		VALUES ($1,$2,$3,$4,$5,$6,$7)
		ON CONFLICT (address) DO UPDATE SET name=$2, kategorie=$3, verantwortliche=$4, eroeffnet_at=$5, geschlossen_at=$6, verzeichnis=$7`,
		e.Adresse, e.Name, e.Kategorie, strings.Join(e.Verantwortliche, ","), e.EroeffnetAm, e.GeschlossenAm, verzeichnisJSON(e))
	if err != nil {
		return fmt.Errorf("unternehmen speichern: %w", err)
	}
	return nil
}

// setzeBuchSeit schreibt in die Transaktion aus ctx, wenn sie eine traegt.
func (cs *ChainState) setzeBuchSeit(ctx context.Context, at int64) error {
	w := cs.wirt()
	w.mitSperre(func() { w.buchSeit = at })
	if cs.db == nil {
		return nil
	}
	if _, err := cs.dbExecCtx(ctx).Exec(`INSERT INTO wirtschaft_meta (schluessel, wert) VALUES ('buch_seit', $1)
		ON CONFLICT (schluessel) DO UPDATE SET wert = $1`, at); err != nil {
		return fmt.Errorf("buch_seit speichern: %w", err)
	}
	return nil
}

func (cs *ChainState) speichereLetztenUmlauf(ctx context.Context, at int64) {
	if cs.db == nil {
		return
	}
	cs.dbExecCtx(ctx).Exec(`INSERT INTO wirtschaft_meta (schluessel, wert) VALUES ('letzter_umlauf', $1)
		ON CONFLICT (schluessel) DO UPDATE SET wert = GREATEST(wirtschaft_meta.wert, $1)`, at)
}

// wirtschaftLaden: beim Start, nach den Konten.
func (cs *ChainState) wirtschaftLaden() {
	if cs.db == nil {
		return
	}
	w := cs.wirt()
	w.mu.Lock()
	defer w.mu.Unlock()
	if rows, err := cs.db.Query(`SELECT address, name, kategorie, verantwortliche, eroeffnet_at, geschlossen_at, verzeichnis FROM wirtschaft_unternehmen`); err == nil {
		for rows.Next() {
			var e unternehmenEintrag
			var v, vz string
			if rows.Scan(&e.Adresse, &e.Name, &e.Kategorie, &v, &e.EroeffnetAm, &e.GeschlossenAm, &vz) == nil {
				if v != "" {
					e.Verantwortliche = strings.Split(v, ",")
				}
				verzeichnisAusJSON(&e, vz)
				w.unternehmen[e.Adresse] = &e
			}
		}
		rows.Close()
	}
	if rows, err := cs.db.Query(`SELECT address, daten FROM wirtschaft_buch`); err == nil {
		for rows.Next() {
			var a, d string
			if rows.Scan(&a, &d) == nil {
				var k buchKonto
				if json.Unmarshal([]byte(d), &k) == nil {
					w.buch[a] = &k
				}
			}
		}
		rows.Close()
	}
	var at sql.NullInt64
	if cs.db.QueryRow(`SELECT wert FROM wirtschaft_meta WHERE schluessel = 'letzter_umlauf'`).Scan(&at) == nil && at.Valid {
		w.letzterUmlauf = at.Int64
	}
	var seit sql.NullInt64
	if cs.db.QueryRow(`SELECT wert FROM wirtschaft_meta WHERE schluessel = 'buch_seit'`).Scan(&seit) == nil && seit.Valid {
		w.buchSeit = seit.Int64
	}
	fmt.Printf("✓ Wirtschaft: %d Unternehmen, %d Buchkonten\n", len(w.unternehmen), len(w.buch))
}

// speichereBuchCtx schreibt Buchkonten in die Transaktion aus ctx -- dieselbe
// wie die Kontostaende. Frueher alle 10 Sekunden im Hintergrund: ein Absturz
// verlor die letzten Sekunden, und zwei Knoten mit denselben Bloecken konnten
// verschiedene Zahlen haben. Traegt ctx einen buchSammler (Stapel-Pfad),
// werden die Adressen nur vorgemerkt und am Ende des Stapels in einer
// Anweisung geschrieben -- wie die Konten dort auch.
func (cs *ChainState) speichereBuchCtx(ctx context.Context, adressen ...string) error {
	if cs.db == nil {
		return nil
	}
	if s, _ := ctx.Value(buchSammlerKey{}).(*buchSammler); s != nil {
		for _, a := range adressen {
			s.adressen[a] = true
		}
		return nil
	}
	w := cs.wirt()
	adressen = append([]string(nil), adressen...)
	sort.Strings(adressen)
	var werte []interface{}
	var platz []string
	vorige := ""
	var fehler error
	w.mitSperre(func() {
		for _, a := range adressen {
			if a == vorige {
				continue
			}
			vorige = a
			if k := w.buch[a]; k != nil {
				b, err := json.Marshal(k)
				if err != nil {
					fehler = fmt.Errorf("buch %s: %w", a, err)
					return
				}
				platz = append(platz, fmt.Sprintf("($%d,$%d)", len(werte)+1, len(werte)+2))
				werte = append(werte, a, string(b))
			}
		}
	})
	if fehler != nil {
		return fehler
	}
	if len(platz) == 0 {
		return nil
	}
	if _, err := cs.dbExecCtx(ctx).Exec(`INSERT INTO wirtschaft_buch (address, daten) VALUES `+strings.Join(platz, ",")+`
		ON CONFLICT (address) DO UPDATE SET daten = EXCLUDED.daten`, werte...); err != nil {
		return fmt.Errorf("buch speichern (%d Konten): %w", len(platz), err)
	}
	return nil
}

type buchZeitKey struct{}

// mitBuchZeit: unter ctx bucht die Buchfuehrung zu at (Transaction.BuchAt).
func mitBuchZeit(ctx context.Context, at int64) context.Context {
	return context.WithValue(ctx, buchZeitKey{}, at)
}

// buchZeit: der Buchungsaugenblick aus ctx, sonst sonst.
func buchZeit(ctx context.Context, sonst int64) int64 {
	if at, ok := ctx.Value(buchZeitKey{}).(int64); ok && at > 0 {
		return at
	}
	return sonst
}

// buchStempel: was in Transaction.BuchAt kommt -- vor der Aktivierung
// nichts, damit sich alte Transaktionen nicht aendern.
func buchStempel(at int64) int64 {
	if wirtschaftAktiv(at) {
		return at
	}
	return 0
}

// buchZeitBeimNachspielen: BuchAt des Erzeugers, wenn plausibel -- nicht
// nach dem Block (eine Minute Uhrenspiel) und nicht mehr als eine Woche
// davor. Sonst die Blockzeit wie bisher.
func buchZeitBeimNachspielen(buchAt, blockZeit int64) int64 {
	if buchAt > 0 && wirtschaftAktiv(buchAt) && buchAt <= blockZeit+60 && buchAt >= blockZeit-7*86400 {
		return buchAt
	}
	return blockZeit
}

type buchSammlerKey struct{}

type buchSammler struct{ adressen map[string]bool }

// mitBuchSammler: speichereBuchCtx merkt unter dem zurueckgegebenen ctx nur
// vor; schreiben() schreibt alles Vorgemerkte in die Transaktion aus basis.
func mitBuchSammler(basis context.Context) (context.Context, *buchSammler) {
	s := &buchSammler{adressen: map[string]bool{}}
	return context.WithValue(basis, buchSammlerKey{}, s), s
}

func (s *buchSammler) schreiben(cs *ChainState, basis context.Context) error {
	adressen := make([]string, 0, len(s.adressen))
	for a := range s.adressen {
		adressen = append(adressen, a)
	}
	return cs.speichereBuchCtx(basis, adressen...)
}

// buchStand: Kopie von Buchfuehrung, Register und Umlauf-Stand fuer
// blockRollbackSnapshot -- ein abgelehnter Block darf nichts davon aendern.
type buchStand struct {
	voll                              bool
	konten                            map[string]*buchKonto          // nil-Wert: gab es nicht
	register                          map[string]*unternehmenEintrag // dito
	letzterUmlauf, laufAt, laufVorher int64
}

func (e *unternehmenEintrag) kopie() *unternehmenEintrag {
	cp := *e
	cp.Verantwortliche = append([]string(nil), e.Verantwortliche...)
	if e.Buergen != nil {
		cp.Buergen = append([]buergeEintrag(nil), e.Buergen...)
	}
	if e.Austritte != nil {
		cp.Austritte = make(map[string]int64, len(e.Austritte))
		for m, z := range e.Austritte {
			cp.Austritte[m] = z
		}
	}
	return &cp
}

func (k *buchKonto) kopie() *buchKonto {
	cp := *k
	if k.Gezaehlt != nil {
		cp.Gezaehlt = make(map[string]float64, len(k.Gezaehlt))
		for a, v := range k.Gezaehlt {
			cp.Gezaehlt[a] = v
		}
	}
	if k.GezaehltVorher != nil {
		cp.GezaehltVorher = make(map[string]float64, len(k.GezaehltVorher))
		for a, v := range k.GezaehltVorher {
			cp.GezaehltVorher[a] = v
		}
	}
	cp.Tage = append([]tagesUmsatz(nil), k.Tage...)
	return &cp
}

func (cs *ChainState) buchSichern(addrs []string, voll bool) *buchStand {
	w := cs.wirt()
	w.mu.Lock()
	defer w.mu.Unlock()
	st := &buchStand{voll: voll, letzterUmlauf: w.letzterUmlauf, laufAt: w.laufAt, laufVorher: w.laufVorher}
	if voll {
		st.konten = make(map[string]*buchKonto, len(w.buch))
		for a, k := range w.buch {
			st.konten[a] = k.kopie()
		}
		st.register = make(map[string]*unternehmenEintrag, len(w.unternehmen))
		for a, e := range w.unternehmen {
			st.register[a] = e.kopie()
		}
		return st
	}
	st.konten = make(map[string]*buchKonto, len(addrs))
	st.register = make(map[string]*unternehmenEintrag, len(addrs))
	for _, a := range addrs {
		st.konten[a] = nil
		if k := w.buch[a]; k != nil {
			st.konten[a] = k.kopie()
		}
		st.register[a] = nil
		if e := w.unternehmen[a]; e != nil {
			st.register[a] = e.kopie()
		}
	}
	return st
}

// buchNachtragen: eine Adresse nachtraeglich in die Sicherung aufnehmen
// (kontoNachtragenLocked), wenn sie noch nicht drin ist. Die volle Sicherung
// hat ohnehin alles.
func (cs *ChainState) buchNachtragen(st *buchStand, a string) {
	if st == nil || st.voll {
		return
	}
	w := cs.wirt()
	w.mu.Lock()
	defer w.mu.Unlock()
	if _, ok := st.konten[a]; !ok {
		st.konten[a] = nil
		if k := w.buch[a]; k != nil {
			st.konten[a] = k.kopie()
		}
	}
	if _, ok := st.register[a]; !ok {
		st.register[a] = nil
		if e := w.unternehmen[a]; e != nil {
			st.register[a] = e.kopie()
		}
	}
}

// buchZurueck: nur der Speicher -- die Zeilen in der Datenbank lagen in der
// zurueckgerollten Transaktion.
func (cs *ChainState) buchZurueck(st *buchStand) {
	if st == nil {
		return
	}
	w := cs.wirt()
	w.mu.Lock()
	defer w.mu.Unlock()
	if st.voll {
		w.buch = make(map[string]*buchKonto, len(st.konten))
		w.unternehmen = make(map[string]*unternehmenEintrag, len(st.register))
	}
	for a, k := range st.konten {
		if k == nil {
			delete(w.buch, a)
		} else {
			w.buch[a] = k
		}
	}
	for a, e := range st.register {
		if e == nil {
			delete(w.unternehmen, a)
		} else {
			w.unternehmen[a] = e
		}
	}
	w.letzterUmlauf, w.laufAt, w.laufVorher = st.letzterUmlauf, st.laufAt, st.laufVorher
}

// ------------------------------------------------------------ Snapshot

func (cs *ChainState) unternehmenFuerSnapshot() []*unternehmenEintrag {
	w := cs.wirt()
	w.mu.Lock()
	defer w.mu.Unlock()
	out := make([]*unternehmenEintrag, 0, len(w.unternehmen))
	for _, e := range w.unternehmen {
		out = append(out, e.kopie())
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Adresse < out[j].Adresse })
	return out
}

// unternehmenAusSnapshot uebernimmt die Unternehmen eines Snapshots in den
// Speicher und in die Transaktion aus ctx, dieselbe wie die Konten: Scheitert
// der Import, steht keines davon in der Datenbank. Mit ersetzen (Resync) gelten
// danach nur sie: Ein Unternehmen, das nur dieser Knoten kennt, rechnete die
// Umlaufabgabe sonst weiter anders als das Netz. Nach einem Fehler nimmt der
// Aufrufer den Speicher zurueck (snapshotSicherung).
func (cs *ChainState) unternehmenAusSnapshot(ctx context.Context, liste []*unternehmenEintrag, ersetzen bool) error {
	// Nach einem Snapshot fehlt diesem Knoten die Buchfuehrung davor: der
	// Umsatz zaehlt ab jetzt, und bis 30 Tage Daten da sind, berechnet er
	// kein Liegegeld (zugunsten der Unternehmen, siehe Kopf).
	if err := cs.setzeBuchSeit(ctx, nowUnix()); err != nil {
		return err
	}
	w := cs.wirt()
	w.mitSperre(func() {
		if ersetzen {
			w.unternehmen = map[string]*unternehmenEintrag{}
		}
		for _, e := range liste {
			if e == nil {
				continue
			}
			cp := *e
			w.unternehmen[cp.Adresse] = &cp
		}
	})
	if ersetzen && cs.db != nil {
		if _, err := cs.dbExecCtx(ctx).Exec(`DELETE FROM wirtschaft_unternehmen`); err != nil {
			return fmt.Errorf("unternehmen ersetzen: %w", err)
		}
	}
	for _, e := range liste {
		if e != nil {
			if err := cs.speichereUnternehmen(ctx, e); err != nil {
				return err
			}
		}
	}
	return nil
}

// abgabeInsGrundeinkommen schreibt eine Abgabe dem UBI-Topf gut (Aufrufer
// hat sie dem Konto schon abgezogen). Caller haelt cs.mu.
func (cs *ChainState) abgabeInsGrundeinkommen(ctx context.Context, betrag float64) error {
	if betrag <= 0 {
		return nil
	}
	cs.ensureAccountLoadedCtx(ctx, ubiPoolAddr)
	ubiAcc, ok := cs.accounts.Get(ubiPoolAddr)
	if !ok {
		ubiAcc = &AccountState{Address: ubiPoolAddr}
		cs.accounts.Set(ubiPoolAddr, ubiAcc)
	}
	ubiAcc.Balance = ubiAcc.Balance.Add(NewDecimal(betrag))
	if err := cs.saveAccountToDBCtx(ctx, ubiAcc); err != nil {
		return fmt.Errorf("Abgabe ans Grundeinkommen: %w", err)
	}
	return nil
}
