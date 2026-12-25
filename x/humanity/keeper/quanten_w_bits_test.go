package keeper

import (
	"math/rand"
	"reflect"
	"strings"
	"testing"
	"unsafe"
)

// Gepackte Bits: jede Stelle, jeder Ausschnitt und die Form im Register wie
// bei der Liste, aus der sie stammen; Laengen um die Bytegrenzen.
func TestQuantenWBits_WieDieListe(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	for _, n := range []int{1, 7, 8, 9, 15, 16, 17, 2288} {
		liste := make([]int, n)
		for i := range liste {
			liste[i] = r.Intn(2)
		}
		b := quantenWBitsPacken(liste)
		if len(b) != (n+7)/8 {
			t.Fatalf("n=%d: %d Bytes", n, len(b))
		}
		for i, v := range liste {
			if b.an(i) != v {
				t.Fatalf("n=%d: Stelle %d", n, i)
			}
		}
		for _, aus := range [][2]int{{0, n}, {n / 3, n}, {0, n / 2}, {n / 2, n / 2}} {
			if b.text(aus[0], aus[1]) != qsBitsText(liste[aus[0]:aus[1]]) {
				t.Fatalf("n=%d: Ausschnitt %v", n, aus)
			}
		}
		if zurueck, ok := quantenWBitsAusHex(b.hex(), n); !ok || zurueck != b {
			t.Fatalf("n=%d: Form nicht gelesen", n)
		}
	}
}

// Eine zweite Schreibweise derselben Bits oder eine andere Laenge: abgewiesen.
func TestQuantenWBits_NurEineForm(t *testing.T) {
	for name, f := range map[string]struct {
		s string
		n int
	}{
		"leer":                  {"", 8},
		"n null":                {"", 0},
		"zu kurz":               {"ff", 9},
		"zu lang":               {"ff00", 8},
		"Bit hinter dem Ende":   {"ff08", 11},
		"letztes Bit am Ende":   {"ff80", 15},
		"Grossbuchstaben":       {"FF", 8},
		"kein Hex":              {"zz", 8},
		"halbes Byte":           {"f", 4},
		"negative Laenge":       {"ff", -1},
		"Laenge ohne die Bytes": {"ff", 1 << 20},
	} {
		if b, ok := quantenWBitsAusHex(f.s, f.n); ok || b != "" {
			t.Errorf("%s: angenommen", name)
		}
	}
	if b, ok := quantenWBitsAusHex("ff07", 11); !ok || b.text(0, 11) != strings.Repeat("1", 11) {
		t.Fatal("elf Bits abgewiesen")
	}
}

// Speicher eines Tokens: gebunden und angemeldet, hoechste Stellenzahl.
func TestQuantenWBits_SpeicherJeToken(t *testing.T) {
	bits := make([]int, quantenWNMax)
	tok := quantenSToken{N: quantenWNMax, D: quantenWBitsPacken(bits)}
	if belegt := len(tok.D); belegt != quantenWNMax/8 {
		t.Fatalf("Bindung: %d Bytes bei %d Stellen", belegt, quantenWNMax)
	}
	// Kein Feld des Tokens waechst mit einem Wort je Stelle.
	for i := 0; i < reflect.TypeOf(tok).NumField(); i++ {
		if f := reflect.TypeOf(tok).Field(i); f.Type.Kind() == reflect.Slice {
			t.Errorf("Feld %s: Liste, haelt %d Byte je Stelle", f.Name, unsafe.Sizeof(int(0)))
		}
	}
}
