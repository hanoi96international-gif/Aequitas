package keeper

import (
	"iter"
	"maps"
	"slices"
	"sync/atomic"
)

// QK1b: KARTE MIT GETEILTEN FAECHERN (forschung/quantengeld/UMSTELLUNG.md, 3.3)
//
// Jede Transaktion aendert eine Kopie des Registers, damit Leser das bisherige
// ohne Sperre weiter nutzen und ein Fehler nichts hinterlaesst. Als ganze Karte
// kostete jede Kopie Zeit fuer alle Eintraege. Hier teilt sich die Kopie die
// Faecher mit dem Original und kopiert ein Fach erst, wenn sie darin schreibt.
//
// Ein Fach je erstem Byte von K, wie im Baum der Wurzel (quantenWFachVon).

type quantenWKarteFach[V any] struct {
	m map[string]V
	// eigner: nur die Karte mit demselben Zeichen darf dieses Fach aendern.
	eigner *quantenWKarteEigner
	// auszug: was auszuege ueber m gerechnet hat; nil = noch nicht.
	auszug atomic.Pointer[quantenWFachAuszug]
}

// quantenWFachAuszug: was eine Transaktion ueber alle Eintraege wissen muss,
// je Fach gemerkt. So rechnet sie nur die Faecher neu, die sich seit der
// letzten geaendert haben.
type quantenWFachAuszug struct {
	anteile   int64          // Summe
	namen     map[string]int // Name -> Zahl der Eintraege (Noten, Token, Tote: Mensch; Lose: Konto)
	gross     int            // Token, Nachweise: wie viele einen grossen Platz belegen
	grosse    map[string]int // und davon je Mensch
	aeltestes int64          // Tote: das frueheste max(Zeit, Ende)
}

// quantenWKarteEigner ist nicht leer: Zeiger auf leere Werte koennen gleich sein.
type quantenWKarteEigner struct{ _ byte }

// quantenWKarte: K -> Eintrag. Der Nullwert ist leer und benutzbar. Schreiben
// darf nur eine Goroutine, und nur solange niemand sonst die Karte liest;
// lesen und kopieren duerfen beliebig viele zugleich. Schriebe jemand in eine
// Karte, die gerade gelesen wird, bliebe im Fach womoeglich ein falscher Auszug
// stehen, bis dort wieder geschrieben wird. Was der Auszug aus einem Eintrag
// liest, aendert man nur mit setze: Er merkt es sonst nicht.
type quantenWKarte[V any] struct {
	faecher []*quantenWKarteFach[V] // nil oder quantenWFaecher; nil darin = leer
	anzahl  int
	eigner  *quantenWKarteEigner
	// geteilt: Seit dem letzten eigenen Zeichen wurde kopiert. Dann gehoert
	// dieser Karte kein Fach mehr allein.
	geteilt atomic.Bool
}

// quantenWKarteFachVon: K im Register ist ein Hash; alles andere liegt in Fach 0.
func quantenWKarteFachVon(k string) int {
	nr, err := quantenWFachVon(k)
	if err != nil {
		return 0
	}
	return nr
}

func (c *quantenWKarte[V]) zahl() int { return c.anzahl }

func (c *quantenWKarte[V]) lies(k string) (v V, da bool) {
	if c.faecher == nil {
		return v, false
	}
	if f := c.faecher[quantenWKarteFachVon(k)]; f != nil {
		v, da = f.m[k]
	}
	return v, da
}

// hole: der Eintrag, sonst der Nullwert.
func (c *quantenWKarte[V]) hole(k string) V {
	v, _ := c.lies(k)
	return v
}

// alle: jeder Eintrag einmal, in keiner festen Reihenfolge. Der Aufrufer darf
// dabei Eintraege loeschen.
func (c *quantenWKarte[V]) alle() iter.Seq2[string, V] {
	return func(weiter func(string, V) bool) {
		for _, f := range c.faecher {
			if f == nil {
				continue
			}
			for k, v := range f.m {
				if !weiter(k, v) {
					return
				}
			}
		}
	}
}

// auszuege: jedes Fach mit Eintraegen und sein Auszug. rechne muss fuer eine
// Karte und ihre Kopien immer dieselbe Funktion sein und haengt nur von m ab.
// Eintraege des Fachs darf der Aufrufer dabei loeschen.
func (c *quantenWKarte[V]) auszuege(rechne func(m map[string]V) *quantenWFachAuszug) iter.Seq2[map[string]V, *quantenWFachAuszug] {
	return func(weiter func(map[string]V, *quantenWFachAuszug) bool) {
		for _, f := range c.faecher {
			if f == nil {
				continue
			}
			a := f.auszug.Load()
			if a == nil {
				a = rechne(f.m)
				f.auszug.Store(a)
			}
			if !weiter(f.m, a) {
				return
			}
		}
	}
}

// eigenesFach: das Fach nr zum Schreiben, wenn noetig eine Kopie davon.
func (c *quantenWKarte[V]) eigenesFach(nr int) *quantenWKarteFach[V] {
	if c.eigner == nil || c.geteilt.Load() {
		c.eigner = new(quantenWKarteEigner)
		c.geteilt.Store(false)
	}
	if c.faecher == nil {
		c.faecher = make([]*quantenWKarteFach[V], quantenWFaecher)
	}
	f := c.faecher[nr]
	switch {
	case f == nil:
		f = &quantenWKarteFach[V]{m: map[string]V{}, eigner: c.eigner}
	case f.eigner != c.eigner:
		f = &quantenWKarteFach[V]{m: maps.Clone(f.m), eigner: c.eigner}
	default:
		f.auszug.Store(nil)
	}
	c.faecher[nr] = f
	return f
}

func (c *quantenWKarte[V]) setze(k string, v V) {
	f := c.eigenesFach(quantenWKarteFachVon(k))
	if _, da := f.m[k]; !da {
		c.anzahl++
	}
	f.m[k] = v
}

func (c *quantenWKarte[V]) loesche(k string) {
	if _, da := c.lies(k); !da {
		return
	}
	nr := quantenWKarteFachVon(k)
	f := c.eigenesFach(nr)
	delete(f.m, k)
	c.anzahl--
	if len(f.m) == 0 {
		c.faecher[nr] = nil
	}
}

// kopieIn macht n zu einer Kopie. Danach sind beide unabhaengig.
func (c *quantenWKarte[V]) kopieIn(n *quantenWKarte[V]) {
	if !c.geteilt.Load() {
		c.geteilt.Store(true)
	}
	n.faecher, n.anzahl, n.eigner = slices.Clone(c.faecher), c.anzahl, nil
}

// anders: die Schluessel, deren Eintrag sich zwischen c und neu unterscheiden
// kann, jeden einmal. Geteilte Faecher sind gleich und bleiben aussen vor.
func (c *quantenWKarte[V]) anders(neu *quantenWKarte[V]) iter.Seq[string] {
	return func(weiter func(string) bool) {
		for nr := range quantenWFaecher {
			var a, n map[string]V
			var fa, fn *quantenWKarteFach[V]
			if c.faecher != nil {
				fa = c.faecher[nr]
			}
			if neu.faecher != nil {
				fn = neu.faecher[nr]
			}
			if fa == fn {
				continue
			}
			if fa != nil {
				a = fa.m
			}
			if fn != nil {
				n = fn.m
			}
			for k := range a {
				if !weiter(k) {
					return
				}
			}
			for k := range n {
				if _, da := a[k]; !da && !weiter(k) {
					return
				}
			}
		}
	}
}
