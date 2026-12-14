package main

import "testing"

// H6 der Nachpruefung von #823: Ein Neustart setzt pool_lesen in
// /api/health/combined auf 0. main liest den Pool darum einmal
// (PoolLesenBeimStart), als Anweisung der obersten Ebene und nach der
// einmaligen Umbuchung (MigrateStrandedPoolTUsdFeesV1), die den Pool beim
// Start sonst als einzige liest, solange ihr Merkzeichen fehlt.
func TestStart_LiestPoolEinmal(t *testing.T) {
	liste := mainAnweisungen(t)
	umbuchen := direkterAufruf(liste, "chainState", "MigrateStrandedPoolTUsdFeesV1")
	lesen := direkterAufruf(liste, "chainState", "PoolLesenBeimStart")
	if umbuchen < 0 || lesen < 0 || lesen < umbuchen {
		t.Fatalf("PoolLesenBeimStart an Stelle %d, MigrateStrandedPoolTUsdFeesV1 an Stelle %d: erwartet beide direkt in main, das Lesen danach", lesen, umbuchen)
	}
}
