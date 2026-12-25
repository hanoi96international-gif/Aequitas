package keeper

import (
	"fmt"
	"maps"
	"math/rand"
	"sync"
	"testing"
)

func karteK(i int) string { return fmt.Sprintf("%02x%062x", i%7*36, i) } // sieben Faecher

// Viele zufaellige Schritte auf vielen Kopien, auch auf dem Original nach dem
// Kopieren: Jede Karte bleibt gleich einer gewoehnlichen Karte, und anders
// uebersieht keinen Unterschied.
func TestQuantenWKarte_WieEineKarte(t *testing.T) {
	r := rand.New(rand.NewSource(5))
	type paar struct {
		neu *quantenWKarte[int]
		alt map[string]int
	}
	alle := []paar{{&quantenWKarte[int]{}, map[string]int{}}}
	for schritt := range 20_000 {
		p := alle[r.Intn(len(alle))]
		k := karteK(r.Intn(60))
		switch r.Intn(10) {
		case 0:
			n := &quantenWKarte[int]{}
			p.neu.kopieIn(n)
			q := paar{n, maps.Clone(p.alt)}
			if len(alle) < 12 {
				alle = append(alle, q)
			} else {
				alle[r.Intn(len(alle))] = q
			}
		case 1, 2, 3, 4:
			p.neu.loesche(k)
			delete(p.alt, k)
		default:
			p.neu.setze(k, schritt)
			p.alt[k] = schritt
		}
		if schritt%50 != 0 {
			continue
		}
		for i, q := range alle {
			if got := maps.Collect(q.neu.alle()); !maps.Equal(got, q.alt) || q.neu.zahl() != len(q.alt) {
				t.Fatalf("Schritt %d, Karte %d: %d Eintraege (zahl %d), erwartet %d", schritt, i, len(got), q.neu.zahl(), len(q.alt))
			}
		}
		x, y := alle[r.Intn(len(alle))], alle[r.Intn(len(alle))]
		gemeldet := map[string]bool{}
		for k := range x.neu.anders(y.neu) {
			if gemeldet[k] {
				t.Fatalf("Schritt %d: %s doppelt gemeldet", schritt, k)
			}
			gemeldet[k] = true
		}
		for i := range 60 {
			a, da := x.alt[karteK(i)]
			b, db := y.alt[karteK(i)]
			if (a != b || da != db) && !gemeldet[karteK(i)] {
				t.Fatalf("Schritt %d: Unterschied bei %s uebersehen", schritt, karteK(i))
			}
		}
	}
}

// Loeschen waehrend des Durchlaufs, wie beim Aufraeumen der Toten: jeder
// Eintrag kommt genau einmal, das Original bleibt.
func TestQuantenWKarte_LoeschenImDurchlauf(t *testing.T) {
	var a, b quantenWKarte[int]
	for i := range 500 {
		a.setze(karteK(i), i)
	}
	a.kopieIn(&b)
	b.setze(karteK(0), 0) // ein Fach gehoert b schon, die anderen teilt es
	gesehen := map[string]bool{}
	for k, v := range b.alle() {
		if gesehen[k] {
			t.Fatalf("%s zweimal", k)
		}
		gesehen[k] = true
		if v%2 == 0 {
			b.loesche(k)
		}
	}
	if len(gesehen) != 500 || b.zahl() != 250 || a.zahl() != 500 || len(maps.Collect(a.alle())) != 500 {
		t.Fatalf("gesehen %d, b %d, a %d", len(gesehen), b.zahl(), a.zahl())
	}
	for range b.alle() {
		return // ein abgebrochener Durchlauf endet
	}
}

// Was kein Hash ist, liegt in einem gemeinsamen Fach und geht nicht verloren.
func TestQuantenWKarte_FremdeSchluessel(t *testing.T) {
	var a quantenWKarte[int]
	for i, k := range []string{"", "a", "0x", karteK(3), "zz" + karteK(3)[2:]} {
		a.setze(k, i+1)
		if a.hole(k) != i+1 || a.zahl() != i+1 {
			t.Errorf("%q verloren", k)
		}
	}
	if v, da := a.lies("b"); da || v != 0 {
		t.Error("Eintrag, den es nicht gibt")
	}
	a.loesche("b")
	if a.loesche("a"); a.zahl() != 4 {
		t.Errorf("%d Eintraege nach dem Loeschen", a.zahl())
	}
}

// Mit quantenWGrenzen.tote beendeten Eintraegen ist das Register voll; ein
// Eintrag, dessen Frist genau endet, bleibt noch, einer davor macht Platz.
func TestQuantenWToteAufraeumen_Grenze(t *testing.T) {
	r, jetzt := neuesQuantenWRegister(), int64(1_800_000_000)
	grenze := quantenWGrenzenFuer(r.neuesFormat(jetzt)).tote
	for i := range grenze - 1 {
		r.Tote.setze(karteK(i), quantenWTot{Zeit: jetzt - quantenWToteBehalten})
	}
	if !quantenWToteAufraeumen(r, jetzt) || r.Tote.zahl() != grenze-1 {
		t.Fatalf("%d Eintraege: voll oder zu frueh geloescht", r.Tote.zahl())
	}
	voll := karteK(grenze)
	r.Tote.setze(voll, quantenWTot{Zeit: jetzt})
	if quantenWToteAufraeumen(r, jetzt) {
		t.Fatalf("%d Eintraege: noch Platz", r.Tote.zahl())
	}
	if !quantenWToteAufraeumen(r, jetzt+1) || r.Tote.zahl() != 1 || r.Tote.hole(voll).Zeit != jetzt {
		t.Fatalf("nach der Frist: %d Eintraege", r.Tote.zahl())
	}
}

// Viele Leser kopieren und lesen dieselbe Karte zugleich, jeder aendert nur
// seine Kopie (unter -race).
func TestQuantenWKarte_LeserZugleich(t *testing.T) {
	var a quantenWKarte[int]
	for i := range 300 {
		a.setze(karteK(i), i)
	}
	var wg sync.WaitGroup
	for g := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range 200 {
				var n quantenWKarte[int]
				a.kopieIn(&n)
				n.setze(karteK(i), -g-1)
				n.loesche(karteK(i + 1))
				if a.hole(karteK(i)) != i || n.zahl() != 299 {
					t.Errorf("Leser %d: Original veraendert", g)
					return
				}
			}
		}()
	}
	wg.Wait()
}

// Eine Kopie mit einer Aenderung kopiert ein Fach, nicht die ganze Karte, und
// nur beim ersten Mal. anders sieht nur dieses Fach an, ein leeres geht weg.
func TestQuantenWKarte_KopieTeiltFaecher(t *testing.T) {
	var a, b quantenWKarte[int]
	for i := range 2000 {
		a.setze(karteK(i), i)
	}
	a.kopieIn(&b)
	b.setze(karteK(1), -1)
	anders := 0
	for nr := range a.faecher {
		if a.faecher[nr] != b.faecher[nr] {
			anders++
		}
	}
	if anders != 1 {
		t.Errorf("%d Faecher kopiert, erwartet 1", anders)
	}
	nr := quantenWKarteFachVon(karteK(1))
	for name, c := range map[string]*quantenWKarte[int]{"Kopie": &b, "Original": &a} {
		c.setze(karteK(1), -2)
		eigenes := c.faecher[nr]
		c.setze(karteK(8), -2)
		if c.loesche(karteK(15)); c.faecher[nr] != eigenes {
			t.Errorf("%s: ein eigenes Fach noch einmal kopiert", name)
		}
	}
	gemeldet := 0
	for range a.anders(&b) {
		gemeldet++
	}
	if gemeldet != 285 { // 2000 Schluessel in sieben Faechern, einer geloescht
		t.Errorf("anders meldet %d Schluessel, erwartet die 285 eines Fachs", gemeldet)
	}
	for i := range 2000 {
		if quantenWKarteFachVon(karteK(i)) == nr {
			b.loesche(karteK(i))
		}
	}
	if b.faecher[nr] != nil {
		t.Error("ein leeres Fach bleibt stehen")
	}
}

func BenchmarkQuantenWKarte_KopieUndEineAenderung(b *testing.B) {
	for _, n := range []int{100, 10_000, 100_000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			var a quantenWKarte[int]
			for i := range n {
				a.setze(quantenWHashHex(i), i)
			}
			b.ResetTimer()
			for i := range b.N {
				var k quantenWKarte[int]
				a.kopieIn(&k)
				k.setze(quantenWHashHex(i%n), -1)
			}
		})
	}
}

func quantenWHashHex(i int) string {
	return fmt.Sprintf("%x", quantenWHash([]byte(fmt.Sprint(i))))
}
