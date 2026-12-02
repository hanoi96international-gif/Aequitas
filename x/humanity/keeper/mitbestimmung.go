package keeper

// MITBESTIMMUNG STUFE 1: MEINUNGSBILD (docs/MITBESTIMMUNG_STUFE1.md)
//
// Eine Stimme je Mensch, noch NICHT bindend. Drei Arten, jede vom Menschen
// selbst unterschrieben (EIP-191), jeder Knoten prueft alles beim
// Nachspielen selbst:
//
//   - frage_stellen: Titel, Text, Art (Ja/Nein oder Zahl in einer Spanne),
//     Dauer. Die Stellerin zaehlt als erste Unterstuetzerin.
//   - frage_unterstuetzen: ab schwelle(Menschen) Unterstuetzern beginnt die
//     Abstimmung mit diesem Block. Ohne genug Unterstuetzung verfaellt die
//     Frage nach frageVorschlagTage.
//   - stimme: ja/nein/enthaltung bzw. eine ganze Zahl in der Spanne. Bis zum
//     Ende aenderbar (hoechstens stimmAenderungenMax mal), es zaehlt die
//     letzte; eine Stimme mit aelterer Unterschrift ersetzt keine neuere.
//
// Das Team hat keine Sonderrechte. Stimmen sind OEFFENTLICH (Stufe 1); die
// geheime Wahl kommt mit Stufe 2.
//
// BEZUGSZEIT (Sicherheitspruefung 01.12.2026): Der Leiter nimmt eine
// Transaktion mit SEINER Uhr an und wendet sie sofort an; die anderen Knoten
// spielen sie spaeter mit der Blockzeit nach. Haengt der Zustand an der Zeit
// (gestellt am, Beginn, Verfall, Ende der Abstimmung), muessen beide dieselbe
// Zeit benutzen -- sonst weicht die StateRoot ab, und eine Stimme kurz vor
// dem Ende waere beim Leiter gueltig und beim Nachspielen nicht (der ganze
// Block fiele). Deshalb traegt jede Transaktion ihre Bezugszeit in
// DistributionAt (vom Leiter bei der Annahme gesetzt, wie bei der
// Grundeinkommens-Runde), und JEDE zeitabhaengige Entscheidung rechnet mit
// ihr. Die Blockzeit prueft nur, dass die Bezugszeit nah am Block liegt
// (block_tauglich.go: hoechstens 5 min nach, eine Stunde vor dem Block).
//
// ZUSTAND: ein Register als EIN Wert in chain_config (wie umzug.go), in
// kanonischer Schreibweise; StateRoot nur, wenn es nicht leer ist (dann
// bleibt jede bisherige Wurzel byte-gleich), Snapshot, Checkpoint und
// Rueckroll wie beim Umzugs-Register. Weil das Register je Aenderung ganz
// geschrieben wird, ist es hart begrenzt (stimmenGesamtHoechstens); mehr
// braucht eine eigene Tabelle wie quanten_w_tabelle.go (#563).
//
// Schlafend bis mitbestimmungAbUnix (15.12.2026 09:00 UTC): vorher sind die Arten
// unbekannt (bekannteTxArt), die Endpunkte antworten 409, kein Block traegt
// sie, und das leere Register aendert keine Wurzel. Vor dem Freischalten
// muessen alle Knoten ausgerollt sein und der Diff hat seine eigene
// Sicherheitspruefung (AGENTS.md).

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

const (
	frageStellenTxArt       = "frage_stellen"
	frageUnterstuetzenTxArt = "frage_unterstuetzen"
	stimmeTxArt             = "stimme"

	mitbestimmungKonfigSchluessel = "mitbestimmung"
	// mitbestimmungAbUnix: Stichtag 15.12.2026 09:00 UTC (math.MaxInt64 = schlafend).
	// Vorher muessen alle Knoten den Code haben; der Deploy-Waechter
	// .github/neustart/mitbestimmung-nicht-verpasst.sh haelt jeden Deploy an,
	// bei dem er nicht mindestens 30 min in der Zukunft liegt oder rueckwirkend
	// waere. Ein Stichtag, der schon gilt, wird nie mehr verschoben.
	mitbestimmungAbUnix int64 = 1797325200

	frageTitelMax            = 120
	frageTextMax             = 1000
	fragenHoechstens         = 20 // vorgeschlagen + laufend, im ganzen Netz
	fragenJeMenschJahr       = 3
	unterstuetzungenJeMensch = 10 // vorgeschlagene Fragen, die ein Mensch zugleich unterstuetzt
	stimmAenderungenMax      = 10
	frageDauerMinTage        = 7
	frageDauerMaxTage        = 30
	frageVorschlagTage       = 30
	frageAufbewahrungTage    = 400
	frageSchwelleMin         = 10
	frageSchwelleProzent     = 2
	frageZahlMax             = 1_000_000
	// Alle gespeicherten Stimmen zusammen. Voll = keine neue Stimme
	// (fail-closed), Aenderungen bestehender Stimmen gehen weiter.
	stimmenGesamtHoechstens       = 50_000
	unterstuetzerGesamtHoechstens = 50_000
	// Fragen im Register (offen + beendet in der Aufbewahrung). Aus den
	// Grenzen oben folgen hoechstens 20 x (407/7 + 1) = 1.180: je einer der
	// 20 offenen Plaetze 58 beendete Fragen zu je >= 7 Tagen in den letzten
	// 400 + 7 Tagen plus eine gerade gestellte. Die Grenze wird zusaetzlich
	// beim Einfuegen erzwungen, damit das Register beim Lesen NIE an ihr
	// scheitert (sonst hielte der Knoten beim Start an,
	// Sicherheitspruefung 01.12.2026).
	fragenRegisterHoechstens = fragenHoechstens * ((frageAufbewahrungTage+frageDauerMinTage)/frageDauerMinTage + 1)
	gestelltHoechstens       = 100_000
	// Unterschrift hoechstens 5 min nach und eine Stunde vor dem Block.
	mitbestimmungVoraus int64 = 300
	mitbestimmungAlt    int64 = 3600

	mitbestimmungKoerperMax       = 8 << 10
	burstMitbestimmungJeIP        = 20
	mitbestimmungSeiteMax         = 100
	frageArtJaNein                = "janein"
	frageArtZahl                  = "zahl"
	stimmeJa                      = "ja"
	stimmeNein                    = "nein"
	stimmeEnthaltung              = "enthaltung"
	tagSek                  int64 = 86400
)

var mitbestimmungAbOverride atomic.Int64 // nur fuer Tests (0 = Konstante gilt)

func mitbestimmungAb() int64 {
	if o := mitbestimmungAbOverride.Load(); o != 0 {
		return o
	}
	return mitbestimmungAbUnix
}

func mitbestimmungAktiv(t int64) bool { return t >= mitbestimmungAb() }

func istMitbestimmungTxArt(t string) bool {
	return t == frageStellenTxArt || t == frageUnterstuetzenTxArt || t == stimmeTxArt
}

// FrageAngaben: was ein Mensch unterschrieben hat. omitempty: aeltere Bloecke
// behalten ihren Hash.
type FrageAngaben struct {
	ID    string `json:"id,omitempty"`
	Titel string `json:"titel,omitempty"`
	Text  string `json:"text,omitempty"`
	Art   string `json:"art,omitempty"`
	Min   int64  `json:"min,omitempty"`
	Max   int64  `json:"max,omitempty"`
	Tage  int64  `json:"tage,omitempty"`
	Wahl  string `json:"wahl,omitempty"`
	Zeit  int64  `json:"zeit"`
	Sig   string `json:"sig"`
}

// ------------------------------------------------------------ Nachrichten

func textHash(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

func frageStellenNachricht(von, titel, text, art string, min, max, tage, zeit int64) string {
	return fmt.Sprintf("Aequitas: Frage stellen\nVon: %s\nTitel: %s\nText-Hash: %s\nArt: %s\nSpanne: %d-%d\nTage: %d\nZeit: %d",
		von, titel, textHash(text), art, min, max, tage, zeit)
}

func frageUnterstuetzenNachricht(id, mensch string, zeit int64) string {
	return fmt.Sprintf("Aequitas: Frage unterstuetzen\nFrage: %s\nMensch: %s\nZeit: %d", id, mensch, zeit)
}

func stimmeNachricht(id, mensch, wahl string, zeit int64) string {
	return fmt.Sprintf("Aequitas: Stimme (oeffentlich)\nFrage: %s\nMensch: %s\nWahl: %s\nZeit: %d", id, mensch, wahl, zeit)
}

// frageID: aus den unterschriebenen Angaben, fuer jeden Knoten gleich.
func frageID(von, titel, text, art string, min, max, tage, zeit int64) string {
	return textHash(frageStellenNachricht(von, titel, text, art, min, max, tage, zeit))[:32]
}

// ------------------------------------------------------------ Register

type stimmEintrag struct {
	M string `json:"m"` // Mensch
	W string `json:"w"` // Wahl
	Z int64  `json:"z"` // unterschriebene Zeit
	N int    `json:"n,omitempty"`
}

type frageEintrag struct {
	ID            string         `json:"id"`
	Von           string         `json:"von"`
	Titel         string         `json:"titel"`
	Text          string         `json:"text"`
	Art           string         `json:"art"`
	Min           int64          `json:"min,omitempty"`
	Max           int64          `json:"max,omitempty"`
	Tage          int64          `json:"tage"`
	Gestellt      int64          `json:"gestellt"`
	Unterstuetzer []string       `json:"unterstuetzer"`
	Beginn        int64          `json:"beginn,omitempty"`
	Ende          int64          `json:"ende,omitempty"`
	Stimmen       []stimmEintrag `json:"stimmen,omitempty"`
}

type frageGestellt struct {
	Von string `json:"von"`
	Am  int64  `json:"am"`
}

type mitbestimmungRegister struct {
	Fragen   []frageEintrag  `json:"fragen,omitempty"`   // nach ID
	Gestellt []frageGestellt `json:"gestellt,omitempty"` // nach (Am, Von), die letzten 365 Tage

	roh  string
	hash string
}

const (
	frageVorgeschlagen = "vorgeschlagen"
	frageVerfallen     = "verfallen"
	frageLaufend       = "laufend"
	frageBeendet       = "beendet"
)

func (f *frageEintrag) status(t int64) string {
	switch {
	case f.Beginn == 0 && t < f.Gestellt+frageVorschlagTage*tagSek:
		return frageVorgeschlagen
	case f.Beginn == 0:
		return frageVerfallen
	case t < f.Ende:
		return frageLaufend
	}
	return frageBeendet
}

func (r *mitbestimmungRegister) leer() bool {
	return r == nil || (len(r.Fragen) == 0 && len(r.Gestellt) == 0)
}

func (r *mitbestimmungRegister) fertig() *mitbestimmungRegister {
	if r.leer() {
		r.roh, r.hash = "", ""
		return r
	}
	b, _ := json.Marshal(r)
	r.roh = string(b)
	r.hash = textHash(r.roh)
	return r
}

func (r *mitbestimmungRegister) kodiert() string {
	if r == nil {
		return ""
	}
	return r.roh
}

func (r *mitbestimmungRegister) kopie() *mitbestimmungRegister {
	n := &mitbestimmungRegister{Fragen: make([]frageEintrag, len(r.Fragen)), Gestellt: append([]frageGestellt(nil), r.Gestellt...)}
	for i, f := range r.Fragen {
		f.Unterstuetzer = append([]string(nil), f.Unterstuetzer...)
		f.Stimmen = append([]stimmEintrag(nil), f.Stimmen...)
		n.Fragen[i] = f
	}
	return n
}

func (r *mitbestimmungRegister) frage(id string) (int, bool) {
	i := sort.Search(len(r.Fragen), func(i int) bool { return r.Fragen[i].ID >= id })
	return i, i < len(r.Fragen) && r.Fragen[i].ID == id
}

func (r *mitbestimmungRegister) summen() (stimmen, unterstuetzer int) {
	for _, f := range r.Fragen {
		stimmen += len(f.Stimmen)
		unterstuetzer += len(f.Unterstuetzer)
	}
	return
}

// aufraeumen: Verfallenes und lange Beendetes weg, Zaehlung der gestellten
// Fragen nur ueber 365 Tage. Nur aus der Blockzeit -- fuer jeden Knoten gleich.
func (r *mitbestimmungRegister) aufraeumen(t int64) {
	fr := r.Fragen[:0]
	for _, f := range r.Fragen {
		s := f.status(t)
		if s == frageVerfallen || (s == frageBeendet && t >= f.Ende+frageAufbewahrungTage*tagSek) {
			continue
		}
		fr = append(fr, f)
	}
	r.Fragen = fr
	g := r.Gestellt[:0]
	for _, e := range r.Gestellt {
		if t-e.Am < 365*tagSek {
			g = append(g, e)
		}
	}
	r.Gestellt = g
}

func normFrageText(s string, max int) string { return normText(s, max) }

func wahlGueltig(art, wahl string, min, max int64) bool {
	if wahl == stimmeEnthaltung {
		return true
	}
	switch art {
	case frageArtJaNein:
		return wahl == stimmeJa || wahl == stimmeNein
	case frageArtZahl:
		z, err := strconv.ParseInt(wahl, 10, 64)
		return err == nil && strconv.FormatInt(z, 10) == wahl && z >= min && z <= max
	}
	return false
}

func frageFormGueltig(art string, min, max, tage int64) bool {
	if tage < frageDauerMinTage || tage > frageDauerMaxTage {
		return false
	}
	switch art {
	case frageArtJaNein:
		return min == 0 && max == 0
	case frageArtZahl:
		return min >= 0 && min < max && max <= frageZahlMax
	}
	return false
}

func mitbestimmungRegisterLesen(s string) (*mitbestimmungRegister, error) {
	r := &mitbestimmungRegister{}
	if s == "" {
		return r.fertig(), nil
	}
	if len(s) > 32<<20 {
		return nil, errors.New("Mitbestimmungs-Register zu gross")
	}
	dec := json.NewDecoder(strings.NewReader(s))
	dec.DisallowUnknownFields()
	if err := dec.Decode(r); err != nil {
		return nil, fmt.Errorf("Mitbestimmungs-Register nicht lesbar: %w", err)
	}
	if len(r.Fragen) > fragenRegisterHoechstens || len(r.Gestellt) > gestelltHoechstens {
		return nil, errors.New("Mitbestimmungs-Register ueber seinen Grenzen")
	}
	for i, f := range r.Fragen {
		if (i > 0 && f.ID <= r.Fragen[i-1].ID) || len(f.ID) != 32 || !kleinHex(f.ID) || !kanonischeAdresse(f.Von) ||
			f.Titel != normFrageText(f.Titel, frageTitelMax) || f.Titel == "" || f.Text != normFrageText(f.Text, frageTextMax) ||
			!frageFormGueltig(f.Art, f.Min, f.Max, f.Tage) || f.Gestellt <= 0 || len(f.Unterstuetzer) == 0 ||
			(f.Beginn == 0) != (f.Ende == 0) || (f.Beginn != 0 && f.Ende != f.Beginn+f.Tage*tagSek) ||
			(f.Beginn == 0 && len(f.Stimmen) > 0) {
			return nil, fmt.Errorf("Mitbestimmungs-Register: Frage %d ungueltig", i)
		}
		for j, u := range f.Unterstuetzer {
			if !kanonischeAdresse(u) || (j > 0 && u <= f.Unterstuetzer[j-1]) {
				return nil, fmt.Errorf("Mitbestimmungs-Register: Frage %d, Unterstuetzer %d ungueltig", i, j)
			}
		}
		for j, st := range f.Stimmen {
			if !kanonischeAdresse(st.M) || (j > 0 && st.M <= f.Stimmen[j-1].M) || !wahlGueltig(f.Art, st.W, f.Min, f.Max) ||
				st.Z <= 0 || st.N < 0 || st.N > stimmAenderungenMax {
				return nil, fmt.Errorf("Mitbestimmungs-Register: Frage %d, Stimme %d ungueltig", i, j)
			}
		}
	}
	for i, g := range r.Gestellt {
		if !kanonischeAdresse(g.Von) || g.Am <= 0 || (i > 0 && (g.Am < r.Gestellt[i-1].Am || (g.Am == r.Gestellt[i-1].Am && g.Von <= r.Gestellt[i-1].Von))) {
			return nil, fmt.Errorf("Mitbestimmungs-Register: Eintrag %d ungueltig", i)
		}
	}
	st, un := r.summen()
	if st > stimmenGesamtHoechstens || un > unterstuetzerGesamtHoechstens {
		return nil, errors.New("Mitbestimmungs-Register ueber seinen Grenzen")
	}
	r.fertig()
	if r.kodiert() != s {
		return nil, errors.New("Mitbestimmungs-Register nicht in kanonischer Schreibweise")
	}
	return r, nil
}

func (cs *ChainState) mitbestimmungJetzt() *mitbestimmungRegister {
	if r := cs.mitbestimmungReg.Load(); r != nil {
		return r
	}
	return (&mitbestimmungRegister{}).fertig()
}

// mitbestimmungLaden: beim Start und nach einem Snapshot-Import. Unlesbar =
// der Knoten haelt an.
func (cs *ChainState) mitbestimmungLaden(ctx context.Context) error {
	if cs.db == nil {
		return nil
	}
	r, err := mitbestimmungRegisterLesen(cs.getConfigValueCtx(ctx, mitbestimmungKonfigSchluessel))
	if err != nil {
		return err
	}
	cs.mitbestimmungReg.Store(r)
	return nil
}

// mitbestimmungSetzenLocked: in derselben Datenbank-Transaktion wie der Block;
// der Zeiger geht mit blockRollbackSnapshot zurueck.
func (cs *ChainState) mitbestimmungSetzenLocked(ctx context.Context, r *mitbestimmungRegister) error {
	r.fertig()
	if cs.db != nil {
		if err := cs.setConfigValueCtx(ctx, mitbestimmungKonfigSchluessel, r.kodiert()); err != nil {
			return fmt.Errorf("Mitbestimmungs-Register speichern: %w", err)
		}
	}
	cs.mitbestimmungReg.Store(r)
	return nil
}

// mitbestimmungWurzel: Teil der StateRoot, nur wenn nicht leer.
func (cs *ChainState) mitbestimmungWurzel() string {
	r := cs.mitbestimmungJetzt()
	if r.leer() {
		return ""
	}
	return "|mitbestimmung:" + r.hash
}

// schwelle: Unterstuetzer, ab denen eine Frage zur Abstimmung kommt --
// mindestens frageSchwelleProzent aller Menschen und frageSchwelleMin; gibt
// es weniger Menschen als frageSchwelleMin, alle.
func schwelle(menschen int64) int {
	m := int64(frageSchwelleMin)
	if menschen < m {
		m = menschen
	}
	p := (menschen*frageSchwelleProzent + 99) / 100
	if p > m {
		m = p
	}
	if m < 1 {
		m = 1
	}
	return int(m)
}

// ------------------------------------------------------------ Urteil

type mbBefund struct{ regel, text string }

func mbAbw(regel, format string, args ...interface{}) mbBefund {
	return mbBefund{regel: regel, text: fmt.Sprintf(format, args...)}
}

func einfuegenSortiert(l []string, s string) []string {
	i := sort.SearchStrings(l, s)
	l = append(l, "")
	copy(l[i+1:], l[i:])
	l[i] = s
	return l
}

// mitbestimmungUrteilLocked: dieselbe Pruefung bei Annahme und Nachspielen.
// Ergebnis: das neue Register oder ein Befund. Fehler nur, wenn der eigene
// Zustand nicht lesbar ist.
func (cs *ChainState) mitbestimmungUrteilLocked(ctx context.Context, tx *Transaction, blockZeit int64) (*mitbestimmungRegister, mbBefund) {
	if !mitbestimmungAktiv(blockZeit) {
		return nil, mbAbw("mitbestimmung_form", "Mitbestimmung vor dem Stichtag")
	}
	f := tx.Frage
	w := tx.Wallet
	if f == nil || !kanonischeAdresse(w) || !kanonischeSignatur(f.Sig) || tx.To != "" || tx.Amount != 0 || tx.Nullifier != "" ||
		tx.Umzug != nil || tx.Nachweis != nil {
		return nil, mbAbw("mitbestimmung_form", "%s nicht in gueltiger Form", tx.Type)
	}
	// t: Bezugszeit (oben). Jede Entscheidung unten rechnet mit t, nie mit
	// blockZeit -- Annahme und Nachspielen kommen so zum selben Register.
	t := tx.DistributionAt
	if !mitbestimmungZeitGueltig(tx, blockZeit) {
		return nil, mbAbw("mitbestimmung_zeit", "%s: unterschrieben %d, Bezugszeit %d, Block %d", kurzAdresse(w), f.Zeit, t, blockZeit)
	}
	if !mitbestimmungAktiv(t) {
		return nil, mbAbw("mitbestimmung_form", "Mitbestimmung vor dem Stichtag (Bezugszeit %d)", t)
	}
	z := f.Zeit
	cs.ensureAccountLoadedCtx(ctx, w)
	if a, ok := cs.accounts.Get(w); !ok || !a.IsHuman {
		return nil, mbAbw("mitbestimmung_kein_mensch", "%s ist kein Mensch", kurzAdresse(w))
	}
	reg := cs.mitbestimmungJetzt().kopie()
	reg.aufraeumen(t)
	switch tx.Type {
	case frageStellenTxArt:
		if f.ID != "" || f.Wahl != "" || f.Titel == "" || f.Titel != normFrageText(f.Titel, frageTitelMax) ||
			f.Text != normFrageText(f.Text, frageTextMax) || !frageFormGueltig(f.Art, f.Min, f.Max, f.Tage) {
			return nil, mbAbw("mitbestimmung_form", "Frage nicht in gueltiger Form")
		}
		if err := pruefePersonalSignGemerkt(frageStellenNachricht(w, f.Titel, f.Text, f.Art, f.Min, f.Max, f.Tage, z), f.Sig, w); err != nil {
			return nil, mbAbw("mitbestimmung_unterschrift", "Frage nicht von %s unterschrieben", kurzAdresse(w))
		}
		offen, eigene, jahr := 0, 0, 0
		for i := range reg.Fragen {
			if s := reg.Fragen[i].status(t); s == frageVorgeschlagen || s == frageLaufend {
				offen++
				if reg.Fragen[i].Von == w {
					eigene++
				}
			}
		}
		for _, g := range reg.Gestellt {
			if g.Von == w {
				jahr++
			}
		}
		switch {
		case offen >= fragenHoechstens:
			return nil, mbAbw("mitbestimmung_voll", "schon %d offene Fragen", fragenHoechstens)
		case eigene > 0:
			return nil, mbAbw("mitbestimmung_grenze", "%s hat schon eine offene Frage", kurzAdresse(w))
		case jahr >= fragenJeMenschJahr:
			return nil, mbAbw("mitbestimmung_grenze", "%s hat in 365 Tagen schon %d Fragen gestellt", kurzAdresse(w), fragenJeMenschJahr)
		}
		_, un := reg.summen()
		if un >= unterstuetzerGesamtHoechstens || len(reg.Fragen) >= fragenRegisterHoechstens || len(reg.Gestellt) >= gestelltHoechstens {
			return nil, mbAbw("mitbestimmung_voll", "Register voll")
		}
		id := frageID(w, f.Titel, f.Text, f.Art, f.Min, f.Max, f.Tage, z)
		i, da := reg.frage(id)
		if da {
			return nil, mbAbw("mitbestimmung_doppelt", "Frage %s gibt es schon", id)
		}
		neu := frageEintrag{ID: id, Von: w, Titel: f.Titel, Text: f.Text, Art: f.Art, Min: f.Min, Max: f.Max, Tage: f.Tage,
			Gestellt: t, Unterstuetzer: []string{w}}
		reg.Fragen = append(reg.Fragen, frageEintrag{})
		copy(reg.Fragen[i+1:], reg.Fragen[i:])
		reg.Fragen[i] = neu
		g := frageGestellt{Von: w, Am: t}
		j := sort.Search(len(reg.Gestellt), func(j int) bool {
			e := reg.Gestellt[j]
			return e.Am > g.Am || (e.Am == g.Am && e.Von >= g.Von)
		})
		reg.Gestellt = append(reg.Gestellt, frageGestellt{})
		copy(reg.Gestellt[j+1:], reg.Gestellt[j:])
		reg.Gestellt[j] = g
		cs.mitbestimmungStarteWennSchwelleLocked(reg, i, t)
		return reg, mbBefund{}
	case frageUnterstuetzenTxArt:
		if f.Titel != "" || f.Text != "" || f.Art != "" || f.Min != 0 || f.Max != 0 || f.Tage != 0 || f.Wahl != "" {
			return nil, mbAbw("mitbestimmung_form", "Unterstuetzung nicht in gueltiger Form")
		}
		i, da := reg.frage(f.ID)
		if !da {
			return nil, mbAbw("mitbestimmung_unbekannt", "keine Frage %q", f.ID)
		}
		if err := pruefePersonalSignGemerkt(frageUnterstuetzenNachricht(f.ID, w, z), f.Sig, w); err != nil {
			return nil, mbAbw("mitbestimmung_unterschrift", "Unterstuetzung nicht von %s unterschrieben", kurzAdresse(w))
		}
		fe := &reg.Fragen[i]
		if fe.status(t) != frageVorgeschlagen {
			return nil, mbAbw("mitbestimmung_status", "Frage %s ist %s", f.ID, fe.status(t))
		}
		if k := sort.SearchStrings(fe.Unterstuetzer, w); k < len(fe.Unterstuetzer) && fe.Unterstuetzer[k] == w {
			return nil, mbAbw("mitbestimmung_doppelt", "%s unterstuetzt %s schon", kurzAdresse(w), f.ID)
		}
		n := 0
		for k := range reg.Fragen {
			if reg.Fragen[k].status(t) == frageVorgeschlagen {
				if p := sort.SearchStrings(reg.Fragen[k].Unterstuetzer, w); p < len(reg.Fragen[k].Unterstuetzer) && reg.Fragen[k].Unterstuetzer[p] == w {
					n++
				}
			}
		}
		if n >= unterstuetzungenJeMensch {
			return nil, mbAbw("mitbestimmung_grenze", "%s unterstuetzt schon %d Fragen", kurzAdresse(w), unterstuetzungenJeMensch)
		}
		if _, un := reg.summen(); un >= unterstuetzerGesamtHoechstens {
			return nil, mbAbw("mitbestimmung_voll", "Register voll")
		}
		fe.Unterstuetzer = einfuegenSortiert(fe.Unterstuetzer, w)
		cs.mitbestimmungStarteWennSchwelleLocked(reg, i, t)
		return reg, mbBefund{}
	case stimmeTxArt:
		if f.Titel != "" || f.Text != "" || f.Art != "" || f.Min != 0 || f.Max != 0 || f.Tage != 0 {
			return nil, mbAbw("mitbestimmung_form", "Stimme nicht in gueltiger Form")
		}
		i, da := reg.frage(f.ID)
		if !da {
			return nil, mbAbw("mitbestimmung_unbekannt", "keine Frage %q", f.ID)
		}
		fe := &reg.Fragen[i]
		if !wahlGueltig(fe.Art, f.Wahl, fe.Min, fe.Max) {
			return nil, mbAbw("mitbestimmung_form", "Wahl %q passt nicht zur Frage", f.Wahl)
		}
		if err := pruefePersonalSignGemerkt(stimmeNachricht(f.ID, w, f.Wahl, z), f.Sig, w); err != nil {
			return nil, mbAbw("mitbestimmung_unterschrift", "Stimme nicht von %s unterschrieben", kurzAdresse(w))
		}
		if fe.status(t) != frageLaufend {
			return nil, mbAbw("mitbestimmung_status", "Frage %s ist %s", f.ID, fe.status(t))
		}
		k := sort.Search(len(fe.Stimmen), func(k int) bool { return fe.Stimmen[k].M >= w })
		if k < len(fe.Stimmen) && fe.Stimmen[k].M == w {
			alt := fe.Stimmen[k]
			if z <= alt.Z {
				return nil, mbAbw("mitbestimmung_alt", "%s: gespeicherte Stimme ist neuer", kurzAdresse(w))
			}
			if alt.N >= stimmAenderungenMax {
				return nil, mbAbw("mitbestimmung_grenze", "%s: schon %d Aenderungen", kurzAdresse(w), stimmAenderungenMax)
			}
			fe.Stimmen[k] = stimmEintrag{M: w, W: f.Wahl, Z: z, N: alt.N + 1}
			return reg, mbBefund{}
		}
		if st, _ := reg.summen(); st >= stimmenGesamtHoechstens {
			return nil, mbAbw("mitbestimmung_voll", "Register voll")
		}
		fe.Stimmen = append(fe.Stimmen, stimmEintrag{})
		copy(fe.Stimmen[k+1:], fe.Stimmen[k:])
		fe.Stimmen[k] = stimmEintrag{M: w, W: f.Wahl, Z: z}
		return reg, mbBefund{}
	}
	return nil, mbAbw("mitbestimmung_form", "keine Mitbestimmungs-Art: %q", tx.Type)
}

// mitbestimmungStarteWennSchwelleLocked: genug Unterstuetzer -> die
// Abstimmung beginnt zur Bezugszeit t dieser Transaktion.
func (cs *ChainState) mitbestimmungStarteWennSchwelleLocked(reg *mitbestimmungRegister, i int, t int64) {
	fe := &reg.Fragen[i]
	if fe.Beginn == 0 && len(fe.Unterstuetzer) >= schwelle(cs.humanCountLocked()) {
		fe.Beginn = t
		fe.Ende = t + fe.Tage*tagSek
	}
}

// mitbestimmungZeitGueltig: Bezugszeit nah am Block, Unterschrift nah an der
// Bezugszeit. Dieselbe Pruefung in blockTauglich, im Urteil und (als
// Fenster) bei der Wahl der Blockzeit -- fuer jeden Knoten gleich.
func mitbestimmungZeitGueltig(tx *Transaction, blockZeit int64) bool {
	if tx.Frage == nil {
		return false
	}
	t, z := tx.DistributionAt, tx.Frage.Zeit
	return t > 0 && z > 0 &&
		t <= sattAdd(blockZeit, mitbestimmungVoraus) && blockZeit-t <= mitbestimmungAlt &&
		z <= sattAdd(t, mitbestimmungVoraus) && t-z <= mitbestimmungAlt
}

// applyMitbestimmungLocked: Nachspielen. Befund = nie angewandt, gezaehlt,
// im strengen Modus Fehler (der Block wird abgelehnt).
func (cs *ChainState) applyMitbestimmungLocked(ctx context.Context, tx *Transaction, blockZeit int64) error {
	reg, b := cs.mitbestimmungUrteilLocked(ctx, tx, blockZeit)
	if b.regel != "" {
		return nachrechnenAbweichung(b.regel, blockZeit, "%s", b.text)
	}
	return cs.mitbestimmungSetzenLocked(ctx, reg)
}

// ------------------------------------------------------------ Ergebnis

type frageErgebnis struct {
	Ja         int    `json:"ja"`
	Nein       int    `json:"nein"`
	Enthaltung int    `json:"enthaltung"`
	Median     *int64 `json:"median,omitempty"`
	Stimmen    int    `json:"stimmen"`
}

// ergebnis: Ja/Nein/Enthaltung, bei Zahlen der (untere) Median -- ein
// Ausreisser verschiebt ihn nicht.
func (f *frageEintrag) ergebnis() frageErgebnis {
	e := frageErgebnis{Stimmen: len(f.Stimmen)}
	var zahlen []int64
	for _, s := range f.Stimmen {
		switch s.W {
		case stimmeJa:
			e.Ja++
		case stimmeNein:
			e.Nein++
		case stimmeEnthaltung:
			e.Enthaltung++
		default:
			if z, err := strconv.ParseInt(s.W, 10, 64); err == nil {
				zahlen = append(zahlen, z)
			}
		}
	}
	if len(zahlen) > 0 {
		sort.Slice(zahlen, func(a, b int) bool { return zahlen[a] < zahlen[b] })
		m := zahlen[(len(zahlen)-1)/2]
		e.Median = &m
	}
	return e
}

// ------------------------------------------------------------ API

type mitbestimmungAbgelehnt struct{ text string }

func (e *mitbestimmungAbgelehnt) Error() string { return e.text }

func (a *APIServer) mitbestimmungVorpruefung(w http.ResponseWriter, r *http.Request, ziel interface{}) bool {
	writeJSONCORS(w)
	if r.Method != http.MethodPost {
		jsonError(w, "POST only", http.StatusMethodNotAllowed)
		return false
	}
	if !mitbestimmungAktiv(time.Now().Unix()) {
		jsonError(w, "Mitbestimmung not active yet", http.StatusConflict)
		return false
	}
	if !burstErlaubt("mitbestimmung:"+erneuerungsAbsender(r), burstMitbestimmungJeIP, burstFenster) {
		jsonError(w, "too many requests from this address", http.StatusTooManyRequests)
		return false
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, mitbestimmungKoerperMax))
	dec.DisallowUnknownFields()
	if err := dec.Decode(ziel); err != nil {
		jsonError(w, "invalid JSON", http.StatusBadRequest)
		return false
	}
	return true
}

// mitbestimmungAnnehmen: unter der Sperre genau die Pruefung jedes
// Nachspielenden, dann atomar mit dem Ausgang.
func (a *APIServer) mitbestimmungAnnehmen(w http.ResponseWriter, tx Transaction) {
	now := time.Now().Unix()
	// Bezugszeit: die Uhr des Leiters bei der Annahme. Sie reist in der
	// Transaktion mit, damit jeder Nachspielende mit ihr rechnet.
	tx.DistributionAt = now
	if err := a.state.annahmeBeginnen(tx.Wallet); err != nil {
		jsonError(w, err.Error(), http.StatusServiceUnavailable)
		return
	}
	defer a.state.annahmeEnde()
	var id string
	err := a.state.runAtomicWithOutbox([]string{tx.Wallet}, false, func(ctx context.Context) (Transaction, error) {
		reg, b := a.state.mitbestimmungUrteilLocked(ctx, &tx, now)
		if b.regel != "" {
			return Transaction{}, &mitbestimmungAbgelehnt{text: b.regel + ": " + b.text}
		}
		if err := a.state.mitbestimmungSetzenLocked(ctx, reg); err != nil {
			return Transaction{}, err
		}
		id = tx.Frage.ID
		if tx.Type == frageStellenTxArt {
			f := tx.Frage
			id = frageID(tx.Wallet, f.Titel, f.Text, f.Art, f.Min, f.Max, f.Tage, f.Zeit)
		}
		return tx, nil
	})
	if err != nil {
		var ab *mitbestimmungAbgelehnt
		if errors.As(err, &ab) {
			jsonError(w, "rejected: "+ab.text, http.StatusConflict)
			return
		}
		fmt.Printf("[API] %s failed for %s: %v\n", tx.Type, kurzAdresse(tx.Wallet), err)
		jsonError(w, "internal error, please retry shortly", http.StatusInternalServerError)
		return
	}
	json.NewEncoder(w).Encode(map[string]interface{}{"ok": true, "art": tx.Type, "id": id})
}

// POST /api/mitbestimmung/frage {wallet, titel, text, art, min, max, tage, zeit, sig}
func (a *APIServer) handleFrageStellen(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Wallet string `json:"wallet"`
		Titel  string `json:"titel"`
		Text   string `json:"text"`
		Art    string `json:"art"`
		Min    int64  `json:"min"`
		Max    int64  `json:"max"`
		Tage   int64  `json:"tage"`
		Zeit   int64  `json:"zeit"`
		Sig    string `json:"sig"`
	}
	if !a.mitbestimmungVorpruefung(w, r, &req) {
		return
	}
	wallet := strings.ToLower(strings.TrimSpace(req.Wallet))
	// Keine stille Normalisierung: unterschrieben wird genau, was gespeichert wird.
	if !kanonischeAdresse(wallet) || req.Titel == "" || req.Titel != normFrageText(req.Titel, frageTitelMax) ||
		req.Text != normFrageText(req.Text, frageTextMax) || !frageFormGueltig(req.Art, req.Min, req.Max, req.Tage) {
		jsonError(w, "wallet, titel (<=120, one line), text (<=1000, one line), art (janein|zahl), min/max, tage (7-30) required", http.StatusBadRequest)
		return
	}
	if err := verifyPersonalSign(frageStellenNachricht(wallet, req.Titel, req.Text, req.Art, req.Min, req.Max, req.Tage, req.Zeit), req.Sig, wallet); err != nil {
		jsonError(w, "signature does not match wallet", http.StatusForbidden)
		return
	}
	a.mitbestimmungAnnehmen(w, Transaction{Type: frageStellenTxArt, Wallet: wallet,
		Frage: &FrageAngaben{Titel: req.Titel, Text: req.Text, Art: req.Art, Min: req.Min, Max: req.Max, Tage: req.Tage, Zeit: req.Zeit, Sig: req.Sig}})
}

// POST /api/mitbestimmung/unterstuetzen {wallet, id, zeit, sig}
func (a *APIServer) handleFrageUnterstuetzen(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Wallet string `json:"wallet"`
		ID     string `json:"id"`
		Zeit   int64  `json:"zeit"`
		Sig    string `json:"sig"`
	}
	if !a.mitbestimmungVorpruefung(w, r, &req) {
		return
	}
	wallet := strings.ToLower(strings.TrimSpace(req.Wallet))
	if !kanonischeAdresse(wallet) || len(req.ID) != 32 || !kleinHex(req.ID) {
		jsonError(w, "wallet and id (32 hex) required", http.StatusBadRequest)
		return
	}
	if err := verifyPersonalSign(frageUnterstuetzenNachricht(req.ID, wallet, req.Zeit), req.Sig, wallet); err != nil {
		jsonError(w, "signature does not match wallet", http.StatusForbidden)
		return
	}
	a.mitbestimmungAnnehmen(w, Transaction{Type: frageUnterstuetzenTxArt, Wallet: wallet, Frage: &FrageAngaben{ID: req.ID, Zeit: req.Zeit, Sig: req.Sig}})
}

// POST /api/mitbestimmung/stimme {wallet, id, wahl, zeit, sig}
func (a *APIServer) handleStimme(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Wallet string `json:"wallet"`
		ID     string `json:"id"`
		Wahl   string `json:"wahl"`
		Zeit   int64  `json:"zeit"`
		Sig    string `json:"sig"`
	}
	if !a.mitbestimmungVorpruefung(w, r, &req) {
		return
	}
	wallet := strings.ToLower(strings.TrimSpace(req.Wallet))
	if !kanonischeAdresse(wallet) || len(req.ID) != 32 || !kleinHex(req.ID) || req.Wahl == "" || len(req.Wahl) > 20 {
		jsonError(w, "wallet, id (32 hex) and wahl required", http.StatusBadRequest)
		return
	}
	if err := verifyPersonalSign(stimmeNachricht(req.ID, wallet, req.Wahl, req.Zeit), req.Sig, wallet); err != nil {
		jsonError(w, "signature does not match wallet", http.StatusForbidden)
		return
	}
	a.mitbestimmungAnnehmen(w, Transaction{Type: stimmeTxArt, Wallet: wallet, Frage: &FrageAngaben{ID: req.ID, Wahl: req.Wahl, Zeit: req.Zeit, Sig: req.Sig}})
}

// GET /api/mitbestimmung[?id=<id>&seite=<n>] -- Fragen mit Stand und
// Ergebnis; mit id auch die (oeffentlichen) Stimmen, seitenweise.
func (a *APIServer) handleMitbestimmungStand(w http.ResponseWriter, r *http.Request) {
	writeJSONCORS(w)
	if r.Method != http.MethodGet {
		jsonError(w, "GET only", http.StatusMethodNotAllowed)
		return
	}
	if !burstErlaubt("mitbestimmung-stand:"+erneuerungsAbsender(r), burstNullifierPasstJeIP, burstFenster) {
		jsonError(w, "too many requests from this address", http.StatusTooManyRequests)
		return
	}
	now := time.Now().Unix()
	reg := a.state.mitbestimmungJetzt()
	ansicht := func(f *frageEintrag) map[string]interface{} {
		return map[string]interface{}{"id": f.ID, "von": f.Von, "titel": f.Titel, "text": f.Text, "art": f.Art, "min": f.Min, "max": f.Max,
			"tage": f.Tage, "gestellt": f.Gestellt, "unterstuetzer": len(f.Unterstuetzer), "beginn": f.Beginn, "ende": f.Ende,
			"status": f.status(now), "ergebnis": f.ergebnis()}
	}
	antwort := map[string]interface{}{"aktiv_ab": mitbestimmungAb(), "schwelle": schwelle(int64(a.state.TotalHumans())), "oeffentlich": true}
	if id := strings.TrimSpace(r.URL.Query().Get("id")); id != "" {
		i, da := reg.frage(id)
		if !da {
			jsonError(w, "unknown id", http.StatusNotFound)
			return
		}
		f := &reg.Fragen[i]
		seite, _ := strconv.Atoi(r.URL.Query().Get("seite"))
		if seite < 0 || seite > len(f.Stimmen) {
			seite = len(f.Stimmen) // auch gegen Ueberlauf bei riesigen Seitenzahlen
		}
		von := seite * mitbestimmungSeiteMax
		if von > len(f.Stimmen) {
			von = len(f.Stimmen)
		}
		bis := von + mitbestimmungSeiteMax
		if bis > len(f.Stimmen) {
			bis = len(f.Stimmen)
		}
		v := ansicht(f)
		v["stimmen"] = f.Stimmen[von:bis]
		v["seite"] = seite
		antwort["frage"] = v
		json.NewEncoder(w).Encode(antwort)
		return
	}
	// Liste seitenweise (hoechstens mitbestimmungSeiteMax je Antwort):
	// laufende zuerst, dann vorgeschlagene, dann beendete; je die neuesten
	// zuerst.
	rang := map[string]int{frageLaufend: 0, frageVorgeschlagen: 1, frageBeendet: 2}
	sichtbar := make([]*frageEintrag, 0, len(reg.Fragen))
	for i := range reg.Fragen {
		if reg.Fragen[i].status(now) != frageVerfallen {
			sichtbar = append(sichtbar, &reg.Fragen[i])
		}
	}
	sort.SliceStable(sichtbar, func(a, b int) bool {
		ra, rb := rang[sichtbar[a].status(now)], rang[sichtbar[b].status(now)]
		if ra != rb {
			return ra < rb
		}
		if sichtbar[a].Gestellt != sichtbar[b].Gestellt {
			return sichtbar[a].Gestellt > sichtbar[b].Gestellt
		}
		return sichtbar[a].ID < sichtbar[b].ID
	})
	seite, _ := strconv.Atoi(r.URL.Query().Get("seite"))
	if seite < 0 || seite > len(sichtbar) {
		seite = len(sichtbar) // kein Ueberlauf bei riesigen Seitenzahlen
	}
	von := seite * mitbestimmungSeiteMax
	if von > len(sichtbar) {
		von = len(sichtbar)
	}
	bis := von + mitbestimmungSeiteMax
	if bis > len(sichtbar) {
		bis = len(sichtbar)
	}
	liste := make([]map[string]interface{}, 0, bis-von)
	for _, f := range sichtbar[von:bis] {
		liste = append(liste, ansicht(f))
	}
	antwort["fragen"] = liste
	antwort["seite"] = seite
	antwort["gesamt"] = len(sichtbar)
	json.NewEncoder(w).Encode(antwort)
}
