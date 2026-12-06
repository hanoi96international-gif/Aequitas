package keeper

import (
	"fmt"
	"math"
	"testing"
	"time"
)

// baueKette legt eine Kette aus n unabgespielten Bloecken an und gibt den
// juengsten zurueck.
func baueKette(n int) (*BlockDAG, *Block) {
	dag := &BlockDAG{
		blocks:         map[string]*Block{},
		tips:           map[string]bool{},
		replayedBlocks: map[string]bool{},
	}
	var vorher *Block
	for i := 0; i < n; i++ {
		b := &Block{Height: int64(i), Hash: fmt.Sprintf("h%06d", i), BlueScore: int64(i)}
		if vorher != nil {
			b.ParentHashes = []string{vorher.Hash}
		}
		dag.blocks[b.Hash] = b
		vorher = b
	}
	return dag, vorher
}

// Das Verhalten darf sich durch das Herausziehen der Sperre nicht aendern:
// alle unabgespielten Vorfahren, nach Hoehe sortiert, abgespielte ausgelassen.
func TestAhnenlauf_FindetAlleUndSortiert(t *testing.T) {
	dag, juengster := baueKette(50)
	got := dag.collectUnreplayedAncestors(juengster)
	if len(got) != 49 { // alle ausser dem Ziel selbst
		t.Fatalf("%d Vorfahren, erwartet 49", len(got))
	}
	for i := 1; i < len(got); i++ {
		if got[i-1].Height > got[i].Height {
			t.Fatalf("nicht nach Hoehe sortiert: %d vor %d", got[i-1].Height, got[i].Height)
		}
	}
	// Bereits abgespielte muessen ausgelassen werden -- und mit ihnen der
	// ganze Zweig dahinter.
	dag.replayedBlocks["h000025"] = true
	got2 := dag.collectUnreplayedAncestors(juengster)
	if len(got2) != 23 {
		t.Fatalf("%d Vorfahren nach dem Markieren von h000025, erwartet 23 "+
			"(h000026..h000048 -- die Suche muss bei h000025 abbrechen)", len(got2))
	}
}

// Die Kosten duerfen nicht davonlaufen.
//
// GEMESSEN, und die Zahl relativiert den Nutzen der Aenderung ehrlich: 200
// Bloecke kosten 26 us, 2.000 kosten 565 us. Das ist leicht ueberlinear
// (Faktor 21,7 bei 10-facher Laenge, wegen der Sortierung), aber in
// ABSOLUTEN Zahlen winzig -- bei rund 19 ankommenden Bloecken je Sekunde ist
// ein halber Millisekundenaufwand etwa ein Prozent der Zeit.
//
// Diese Funktion ist also NICHT die Ursache der minutenlangen Stillstaende,
// die am 02.09.2026 sechsmal zu sehen waren. Das Herausziehen der Sperre aus
// der Schleife bleibt trotzdem richtig: es spart 2N Sperrerwerbe unter
// dag.mu.RLock(), und unter Gedraenge kostet jeder davon ein Vielfaches
// seines unbestrittenen Preises. Es ist eine Verbesserung, keine Loesung --
// und dieser Test haelt fest, dass die Kosten nicht davonlaufen, falls
// jemand die Sortierung oder den Lauf spaeter anfasst.
//
// Messweise (Testbefund vom 06.12.2026): Je Laenge zaehlt der schnellste von
// sieben Durchgaengen. Last auf der Maschine verlaengert einzelne
// Durchgaenge, den schnellsten kaum. Verglichen werden 200 und 20.000
// Bloecke (hundertfache Laenge). Die Grenze ist ein Exponent: Waechst die
// Zeit staerker als mit Laenge hoch 1,5 (bei hundertfacher Laenge das
// Tausendfache), ist der Lauf deutlich ueberlinear. Bisher galt Faktor 40 bei
// zehnfacher Laenge (Exponent 1,6) auf dem Mittel aus 20 Durchgaengen: Unter
// Last wurde der Test rot (Faktor 65), und einen quadratischen Lauf mit
// billigem Schritt (Zeigervergleich) erkannte er nur in einem von acht
// Laeufen.
func TestAhnenlauf_BleibtLinear(t *testing.T) {
	if testing.Short() {
		t.Skip("misst Zeit")
	}
	const klein, gross = 200, 20000
	messe := func(n int) time.Duration {
		dag, juengster := baueKette(n)
		var schnellster time.Duration
		for i := 0; i < 7; i++ {
			start := time.Now()
			dag.collectUnreplayedAncestors(juengster)
			if d := time.Since(start); i == 0 || d < schnellster {
				schnellster = d
			}
		}
		return schnellster
	}
	tKlein, tGross := messe(klein), messe(gross)
	t.Logf("%d Bloecke: %s   %d Bloecke: %s", klein, tKlein, gross, tGross)
	if tKlein <= 0 {
		t.Skip("Zeitgeber zu grob")
	}
	exponent := math.Log(float64(tGross)/float64(tKlein)) / math.Log(float64(gross)/float64(klein))
	t.Logf("Exponent: %.2f (1 waere linear, 2 quadratisch)", exponent)
	if exponent > 1.5 {
		t.Errorf("die Zeit waechst mit Kettenlaenge hoch %.2f -- das ist deutlich "+
			"ueberlinear. Ein zurueckfallender Knoten wird dann mit jedem Block "+
			"teurer und kommt nie wieder heran", exponent)
	}
}
