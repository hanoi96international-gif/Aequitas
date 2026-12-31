package keeper

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"sync/atomic"
)

// QK1: WURZEL JE EINTRAG (forschung/quantengeld/UMSTELLUNG.md, 3.3 Punkt 1)
//
// Bis zum Stichtag ist der Teil der StateRoot ein Hash ueber das GANZE
// Register (quantenWRegisterForm.kodiert): Jede Transaktion kodiert und hasht
// alles neu. Das ist der Grund fuer hoechstens 16 lebende Noten und Token.
//
// Ab dem Stichtag wird je Eintrag gehasht:
//
//	Blatt  = SHA-256(Domaene | Art | "|" | K | "|" | Daten)
//	Fach i = SHA-256(Domaene | i | Blaetter von Fach i, nach (Art, K))
//	Wurzel = SHA-256(Domaene | Fach 0 | ... | Fach 255)
//
// Daten ist die Form des Eintrags als JSON, dieselben Bytes wie in der Tabelle
// (quanten_w_tabelle.go). Das Fach ist das erste Byte von K; ein leeres Fach
// steht als 32 Nullbytes. Eine Transaktion kodiert nur die Eintraege neu, die
// sie aendert, und hasht nur deren Faecher.
//
// WANN SIE GILT: Die erste Transaktion von W oder S mit einer Buchzeit ab dem
// Stichtag stellt um. Das Register merkt es sich (JeEintrag); eine spaetere
// Transaktion mit frueherer Buchzeit stellt nicht zurueck. Der Zustand
// entscheidet, nicht die Uhr des Knotens: Jeder Knoten wechselt an derselben
// Stelle der Kette. Ein leeres Register traegt keine Marke und keine Wurzel.
//
// DIE TABELLE hat dann eine Zeile mehr (quantenWArtStand): das Format und die
// Wurzel. Beim Laden muss sie zu den uebrigen Zeilen passen, und das Format zu
// dem, das in chain_config steht (quantenWFormatSchluessel): Fehlt nur diese
// eine Zeile oder die ganze Tabelle, faellt auch das auf. Geschrieben wird
// streng: Eine neue Zeile darf es noch nicht geben, eine geaenderte oder
// geloeschte muss die Daten haben, die der Speicher kennt. Beim Umstellen und
// beim Leeren wird vorher jede Zeile verglichen (quantenWTabelleIst). Auch
// dass das Register nach dem Umstellen leer wurde, steht in chain_config
// (quantenWFormatLeer): Dann darf die Tabelle keine Zeile haben. Eine Zeile
// ohne Gegenstueck im Speicher faellt so sofort oder beim naechsten Start auf
// und nicht erst als abweichende StateRoot (OFFEN Nr. 121 und 207). Im alten
// Format gilt das nicht: Dort laedt der Start, was in der Tabelle steht.

// quantenWJeEintragAbUnix: Stichtag, math.MaxInt64 = schlafend. Er gilt auch
// fuer die Wallet je Nullifier in der StateRoot (nullifier_inhaber.go) und die
// Laufzeit (quanten_w_laufzeit.go). Wer eine dieser Regeln noch aendert, nachdem
// ein Datum gesetzt ist, aendert auch das Datum: Daran erkennt
// deploy/validator/stichtag-pruefen.sh einen veralteten Stand.
const quantenWJeEintragAbUnix int64 = math.MaxInt64

const (
	quantenWFaecher       = 256
	quantenWFormatEintrag = 1       // quantenWRegisterForm.Format ab dem Stichtag
	quantenWArtStand      = "stand" // Art und K der Zeile mit Format und Wurzel
	quantenWDomBlatt      = "aequitas-quanten-w-blatt-v1|chain:1926|"
	quantenWDomFach       = "aequitas-quanten-w-fach-v1|chain:1926|"
	quantenWDomJeEintrag  = "aequitas-quanten-w-register-v2|chain:1926|"
	quantenWWurzelTeilNeu = "|quantenw2:"

	// quantenWFormatSchluessel (chain_config): das Format der Tabelle. Nicht
	// da oder "" heisst: altes Format, mit Zeilen oder ohne (noch nie eine,
	// oder nach dem Leeren im alten Format neu begonnen und wieder leer).
	// Nur fuer diesen Knoten, steht in keinem Snapshot.
	quantenWFormatSchluessel = "quanten_w_format"
	quantenWFormatText       = "1"    // mit Wurzel je Eintrag (quantenWFormatEintrag als Text)
	quantenWFormatLeer       = "leer" // umgestellt und danach geleert: keine Zeile
)

// quantenWJeEintragAbOverride: nur fuer Tests (0 = Konstante gilt).
var quantenWJeEintragAbOverride atomic.Int64

func quantenWJeEintragAb() int64 {
	if v := quantenWJeEintragAbOverride.Load(); v != 0 {
		return v
	}
	return quantenWJeEintragAbUnix
}

func quantenWJeEintragAktiv(t int64) bool { return t >= quantenWJeEintragAb() }

func quantenWJeEintragStatus(m map[string]interface{}) {
	if ab := quantenWJeEintragAb(); ab != math.MaxInt64 {
		m["je_eintrag_ab"] = ab
	}
}

// marke setzt JeEintrag am neuen Register einer Transaktion mit der
// Buchzeit zeit.
func (r *quantenWRegister) marke(zeit int64) {
	r.JeEintrag = !r.leer() && r.neuesFormat(zeit)
}

// quantenWSetzenProbe: nur fuer Tests (sonst nil). Sie sieht jeden Wechsel des
// Registers und prueft, dass quantenWUnterschied keine Aenderung uebersieht.
var quantenWSetzenProbe func(alt, neu *quantenWRegister)

// ------------------------------------------------------------ Baum

type quantenWBlattEintrag struct {
	zeile quantenWZeile
	daten string
	hash  [32]byte
}

// quantenWFach: die Eintraege eines Fachs nach (Art, K). Unveraenderlich.
type quantenWFach struct {
	blaetter []quantenWBlattEintrag
	hash     [32]byte
}

// quantenWBaum: alle Eintraege mit ihren Hashes. Unveraenderlich: mit() gibt
// einen neuen zurueck, der die unveraenderten Faecher teilt.
type quantenWBaum struct {
	faecher [quantenWFaecher]*quantenWFach // nil = leer
	wurzel  string                         // ueber alle Faecher, einmal gerechnet (mit)
}

func (a quantenWZeile) vergleiche(b quantenWZeile) int {
	if c := strings.Compare(a.art, b.art); c != 0 {
		return c
	}
	return strings.Compare(a.k, b.k)
}

// quantenWFachVon: das erste Byte von K. K ist geprueft (istHash64).
func quantenWFachVon(k string) (int, error) {
	if !istHash64(k) {
		return 0, fmt.Errorf("quanten_w: K %q ist kein Hash", kurzHash(k))
	}
	b, err := hex.DecodeString(k[:2])
	if err != nil {
		return 0, err
	}
	return int(b[0]), nil
}

func neuesQuantenWFach(nr int, blaetter []quantenWBlattEintrag) *quantenWFach {
	if len(blaetter) == 0 {
		return nil
	}
	h := sha256.New()
	h.Write([]byte(quantenWDomFach))
	h.Write([]byte{byte(nr)})
	for i := range blaetter {
		h.Write(blaetter[i].hash[:])
	}
	f := &quantenWFach{blaetter: blaetter}
	h.Sum(f.hash[:0])
	return f
}

// quantenWAenderung: eine Zeile vorher und nachher ("" = gibt es nicht).
type quantenWAenderung struct {
	zeile    quantenWZeile
	alt, neu string
}

// mit: der Baum nach den Aenderungen. Jede muss zu diesem Baum passen (alt ist
// der Stand darin), sonst Fehler.
func (b *quantenWBaum) mit(aend []quantenWAenderung) (*quantenWBaum, error) {
	out := *b
	jeFach := map[int][]quantenWAenderung{}
	for _, a := range aend {
		nr, err := quantenWFachVon(a.zeile.k)
		if err != nil {
			return nil, err
		}
		jeFach[nr] = append(jeFach[nr], a)
	}
	for nr, liste := range jeFach {
		var blaetter []quantenWBlattEintrag
		if f := b.faecher[nr]; f != nil {
			blaetter = slices.Clone(f.blaetter)
		}
		for _, a := range liste {
			i, da := slices.BinarySearchFunc(blaetter, a.zeile, func(e quantenWBlattEintrag, z quantenWZeile) int { return e.zeile.vergleiche(z) })
			if da != (a.alt != "") || (da && blaetter[i].daten != a.alt) {
				return nil, fmt.Errorf("quanten_w: Eintrag %s %s passt nicht zum Stand", a.zeile.art, kurzHash(a.zeile.k))
			}
			switch {
			case a.neu == "" && da:
				blaetter = slices.Delete(blaetter, i, i+1)
			case a.neu != "":
				e := quantenWBlattEintrag{zeile: a.zeile, daten: a.neu,
					hash: quantenWHash([]byte(quantenWDomBlatt), []byte(a.zeile.art), []byte("|"), []byte(a.zeile.k), []byte("|"), []byte(a.neu))}
				if da {
					blaetter[i] = e
				} else {
					blaetter = slices.Insert(blaetter, i, e)
				}
			}
		}
		out.faecher[nr] = neuesQuantenWFach(nr, blaetter)
	}
	out.wurzel = out.wurzelRechnen()
	return &out, nil
}

func quantenWBaumAus(zeilen map[quantenWZeile]string) (*quantenWBaum, error) {
	aend := make([]quantenWAenderung, 0, len(zeilen))
	for z, d := range zeilen {
		aend = append(aend, quantenWAenderung{zeile: z, neu: d})
	}
	return (&quantenWBaum{}).mit(aend)
}

func (b *quantenWBaum) wurzelRechnen() string {
	h := sha256.New()
	h.Write([]byte(quantenWDomJeEintrag))
	var leer [32]byte
	for _, f := range b.faecher {
		if f == nil {
			h.Write(leer[:])
		} else {
			h.Write(f.hash[:])
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

// tabelle: alle Zeilen, wie sie in der Tabelle stehen, mit der des Stands.
func (b *quantenWBaum) tabelle() map[quantenWZeile]string {
	out := map[quantenWZeile]string{}
	for _, f := range b.faecher {
		if f != nil {
			for _, e := range f.blaetter {
				out[e.zeile] = e.daten
			}
		}
	}
	out[quantenWStandZeile] = quantenWStandDaten(b.wurzel)
	return out
}

var quantenWStandZeile = quantenWZeile{quantenWArtStand, quantenWArtStand}

// quantenWStandForm: die Daten der Zeile des Stands.
type quantenWStandForm struct {
	Format int    `json:"format"`
	Wurzel string `json:"wurzel"`
}

func quantenWStandDaten(wurzel string) string {
	roh, err := json.Marshal(quantenWStandForm{Format: quantenWFormatEintrag, Wurzel: wurzel})
	if err != nil {
		panic(err) // nur Zahl und Text
	}
	return string(roh)
}

// ------------------------------------------------------------ Aenderungen

// quantenWNurAnders legt die Eintraege, die sich zwischen alt und neu
// unterscheiden, in altAus und neuAus.
func quantenWNurAnders[V any](alt, neu, altAus, neuAus map[string]V, gleich func(a, b V) bool) {
	for k, a := range alt {
		n, da := neu[k]
		if da && gleich(a, n) {
			continue
		}
		altAus[k] = a
		if da {
			neuAus[k] = n
		}
	}
	for k, n := range neu {
		if _, da := alt[k]; !da {
			neuAus[k] = n
		}
	}
}

// quantenWNurAndersKarte: dasselbe fuer Karten mit geteilten Faechern.
func quantenWNurAndersKarte[V any](alt, neu, altAus, neuAus *quantenWKarte[V], gleich func(a, b V) bool) {
	for k := range alt.anders(neu) {
		a, vorher := alt.lies(k)
		n, nachher := neu.lies(k)
		if vorher && nachher && gleich(a, n) {
			continue
		}
		if vorher {
			altAus.setze(k, a)
		}
		if nachher {
			neuAus.setze(k, n)
		}
	}
}

// quantenWUnterschied: die Zeilen, die sich von alt zu neu aendern, nach
// (Art, K). Beide haben dasselbe Format; wechselt es, aendert sich jede Zeile
// (quantenWSetzenJeEintragLocked). Ein Eintrag wird im Register nie geaendert,
// nur ersetzt; darum genuegt je Eintrag der Vergleich von Zeiger oder Wert, und
// nur die geaenderten werden kodiert.
func quantenWUnterschied(alt, neu *quantenWRegister) []quantenWAenderung {
	a, n := neuesQuantenWRegister(), neuesQuantenWRegister()
	a.JeEintrag, n.JeEintrag = alt.JeEintrag, neu.JeEintrag // form kodiert danach
	quantenWNurAndersKarte(&alt.Noten, &neu.Noten, &a.Noten, &n.Noten, func(x, y *quantenWEintrag) bool { return x == y })
	quantenWNurAndersKarte(&alt.Token, &neu.Token, &a.Token, &n.Token, func(x, y *quantenWSEintrag) bool { return x == y })
	quantenWNurAndersKarte(&alt.Tote, &neu.Tote, &a.Tote, &n.Tote, func(x, y quantenWTot) bool { return x == y })
	quantenWNurAnders(alt.Praep, neu.Praep, a.Praep, n.Praep, func(x, y quantenSPraep) bool { return x == y })
	quantenWNurAnders(alt.Best, neu.Best, a.Best, n.Best, func(x, y *quantenSBestellung) bool { return x == y })
	quantenWNurAndersKarte(&alt.Lose, &neu.Lose, &a.Lose, &n.Lose, slices.Equal[[]string])
	quantenWNurAndersKarte(&alt.IPfand, &neu.IPfand, &a.IPfand, &n.IPfand, func(x, y quantenSIPfand) bool { return x == y })
	quantenWNurAndersKarte(&alt.Nachweis, &neu.Nachweis, &a.Nachweis, &n.Nachweis, func(x, y *quantenSNachweis) bool { return x == y })
	quantenWNurAnders(alt.S3, neu.S3, a.S3, n.S3, func(x, y *quantenS3Vormerkung) bool { return x == y })
	a.Vergessen, n.Vergessen = alt.Vergessen, neu.Vergessen
	vorher, nachher := a.form().zeilen(), n.form().zeilen()
	var out []quantenWAenderung
	for z, d := range vorher {
		if nachher[z] != d {
			out = append(out, quantenWAenderung{zeile: z, alt: d, neu: nachher[z]})
		}
	}
	for z, d := range nachher {
		if _, da := vorher[z]; !da {
			out = append(out, quantenWAenderung{zeile: z, neu: d})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].zeile.vergleiche(out[j].zeile) < 0 })
	return out
}

// quantenWAenderungenSchreiben: jede Anweisung trifft genau eine Zeile mit den
// Daten, die der Speicher kennt. Sonst sind Speicher und Tabelle auseinander:
// Fehler, die Transaktion geht zurueck.
func quantenWAenderungenSchreiben(db sqlExecutor, aend []quantenWAenderung) error {
	for _, a := range aend {
		q, was := `UPDATE `+quantenWTabelle+` SET daten = $4 WHERE art = $1 AND k = $2 AND daten = $3`, "aendern"
		args := []interface{}{a.zeile.art, a.zeile.k, a.alt, a.neu}
		switch {
		case a.neu == "":
			q, was = `DELETE FROM `+quantenWTabelle+` WHERE art = $1 AND k = $2 AND daten = $3`, "loeschen"
			args = args[:3]
		case a.alt == "":
			q, was = `INSERT INTO `+quantenWTabelle+` (art, k, daten) VALUES ($1, $2, $3)`, "anlegen"
			args = []interface{}{a.zeile.art, a.zeile.k, a.neu}
		}
		res, err := db.Exec(q, args...)
		if err != nil {
			return fmt.Errorf("quanten_w: Zeile %s %s %s: %w", a.zeile.art, kurzHash(a.zeile.k), was, err)
		}
		if n, err := res.RowsAffected(); err != nil || n != 1 {
			return fmt.Errorf("quanten_w: Zeile %s %s %s: %d getroffen (%v), erwartet 1 -- Tabelle und Speicher auseinander",
				a.zeile.art, kurzHash(a.zeile.k), was, n, err)
		}
	}
	return nil
}

// ------------------------------------------------------------ Stand

func quantenWStandMitBaum(r *quantenWRegister, b *quantenWBaum) *quantenWStand {
	return &quantenWStand{reg: r, baum: b, wurzel: quantenWWurzelTeilNeu + b.wurzel}
}

// alsWert: das ganze Register als ein Wert (Snapshot).
func (st *quantenWStand) alsWert() string {
	if st.baum != nil {
		return st.reg.kodiert()
	}
	return st.kodiert
}

// tabellenZeilen: der Stand der Tabelle.
func (st *quantenWStand) tabellenZeilen() map[quantenWZeile]string {
	if st.baum != nil {
		return st.baum.tabelle()
	}
	return st.zeilen
}

// quantenWSetzenJeEintragLocked: wie quantenWSetzenLocked fuer ein Register
// mit Marke. Beim Umstellen einmal alle Eintraege, danach nur die geaenderten.
func (cs *ChainState) quantenWSetzenJeEintragLocked(ctx context.Context, r *quantenWRegister) error {
	alt := cs.quantenWStandJetzt()
	if alt.baum == nil {
		b, err := quantenWBaumAus(r.form().zeilen())
		if err != nil {
			return err
		}
		if err := cs.quantenWFormatWechselnLocked(ctx, alt.zeilen, b.tabelle(), quantenWFormatText); err != nil {
			return err
		}
		cs.quantenWReg.Store(quantenWStandMitBaum(r, b))
		return nil
	}
	aend := quantenWUnterschied(alt.reg, r)
	b, err := alt.baum.mit(aend)
	if err != nil {
		return err
	}
	st := quantenWStandMitBaum(r, b)
	if cs.db != nil {
		if st.wurzel != alt.wurzel {
			aend = append(aend, quantenWAenderung{zeile: quantenWStandZeile, alt: quantenWStandDaten(alt.baum.wurzel), neu: quantenWStandDaten(b.wurzel)})
		}
		if err := quantenWAenderungenSchreiben(cs.dbExecCtx(ctx), aend); err != nil {
			return fmt.Errorf("quanten_w: Register speichern: %w", err)
		}
	}
	cs.quantenWReg.Store(st)
	return nil
}

// quantenWFormatWechselnLocked: Umstellen (format quantenWFormatText), Leeren
// (quantenWFormatLeer) oder danach im alten Format neu beginnen (""). Vorher
// muss die Tabelle Zeile fuer Zeile dem Speicher gleichen; danach steht darin
// genau neu.
func (cs *ChainState) quantenWFormatWechselnLocked(ctx context.Context, alt, neu map[quantenWZeile]string, format string) error {
	if cs.db == nil {
		return nil
	}
	db := cs.dbExecCtx(ctx)
	if err := quantenWTabelleIst(db, alt); err != nil {
		return err
	}
	if err := quantenWZeilenSchreiben(db, alt, neu); err != nil {
		return fmt.Errorf("quanten_w: Format wechseln: %w", err)
	}
	if err := cs.setConfigValueCtx(ctx, quantenWFormatSchluessel, format); err != nil {
		return fmt.Errorf("quanten_w: Format merken: %w", err)
	}
	return nil
}
