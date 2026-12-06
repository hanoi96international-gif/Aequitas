package keeper

import "testing"

// replayedMu (Uebergabe, Schritt 2): Jede Stelle gibt die Sperre mit defer
// frei. Vorher stand an zehn Stellen Lock und Unlock ohne defer; eine Panik
// dazwischen liess replayedMu liegen, und jede weitere Annahme eines fremden
// Blocks blieb an ihr haengen.

// replayedFrei: replayedMu ist frei.
func replayedFrei(t *testing.T, dag *BlockDAG) {
	t.Helper()
	if !dag.replayedMu.TryLock() {
		t.Fatal("replayedMu bleibt gesperrt")
	}
	dag.replayedMu.Unlock()
}

// MISSBRAUCH: Paniert ein Zugriff unter replayedMu (hier an einer Map, die
// fehlt, oder an einem Eintrag in dag.blocks mit nil-Block), ist replayedMu
// danach frei, und die Panik geht weiter nach oben. Vorher blieb die Sperre
// liegen.
func TestReplayedMu_PanikGibtFrei(t *testing.T) {
	for _, fall := range []struct {
		name    string
		aufbau  func(*BlockDAG)
		zugriff func(*BlockDAG)
	}{
		{"nachgespieltMerken", func(d *BlockDAG) { d.replayedBlocks = nil }, func(d *BlockDAG) { d.nachgespieltMerken("h") }},
		{"nachspielErfolgMerken", func(d *BlockDAG) { d.replayedBlocks = nil }, func(d *BlockDAG) { d.nachspielErfolgMerken("h") }},
		{"nachspielAusgangMerken", func(d *BlockDAG) { d.replayFailures = nil }, func(d *BlockDAG) { d.nachspielAusgangMerken("h", false) }},
		{"collectUnreplayedAncestors", func(d *BlockDAG) {
			d.blocks["eltern"] = nil
		}, func(d *BlockDAG) {
			d.mu.RLock()
			defer d.mu.RUnlock()
			d.collectUnreplayedAncestors(&Block{Hash: "kind", ParentHashes: []string{"eltern"}})
		}},
	} {
		t.Run(fall.name, func(t *testing.T) {
			dag, _ := peerBlockDAG(t)
			dag.replayFailures = make(map[string]replayFailureState)
			fall.aufbau(dag)
			if r := panikAuffangen(func() { fall.zugriff(dag) }); r == nil {
				t.Fatal("Testaufbau: keine Panik unter replayedMu")
			}
			replayedFrei(t, dag)
		})
	}
}

// Gutfall: die Zugriffe unter replayedMu tun, was sie sollen.
func TestReplayedMu_Zugriffe(t *testing.T) {
	dag, _ := peerBlockDAG(t)
	dag.replayFailures = make(map[string]replayFailureState)
	if dag.nachgespieltImSpeicher("a") {
		t.Fatal("a ist vor dem Merken nachgespielt")
	}
	dag.nachgespieltMerken("a")
	dag.nachspielErfolgMerken("b")
	if !dag.nachgespieltImSpeicher("a") || !dag.nachgespieltImSpeicher("b") {
		t.Fatal("gemerkter Block nicht nachgespielt")
	}
	dag.nachgespieltLeeren()
	if dag.nachgespieltImSpeicher("a") || dag.nachgespieltImSpeicher("b") {
		t.Fatal("nach dem Leeren noch nachgespielt")
	}
	// Ein Fehlschlag stellt zurueck (replayBackoffFor(1) = 5 s), ein Erfolg
	// hebt das auf.
	dag.nachspielAusgangMerken("c", false)
	if !dag.nachspielZurueckgestellt("c") {
		t.Fatal("nach einem Fehlschlag nicht zurueckgestellt")
	}
	if f := dag.replayFailures["c"]; f.count != 1 {
		t.Fatalf("Fehlschlaege %d, erwartet 1", f.count)
	}
	dag.nachspielAusgangMerken("c", true)
	if dag.nachspielZurueckgestellt("c") {
		t.Fatal("nach einem Erfolg noch zurueckgestellt")
	}
	if dag.nachspielZurueckgestellt("nie-versucht") {
		t.Fatal("ohne Versuch zurueckgestellt")
	}
	replayedFrei(t, dag)
}

// MISSBRAUCH: Die Reparatur nach dem Start (repairUnreplayedBlocks,
// force=true) wird nie zurückgestellt. Ein Fehlschlag liegt erst eine
// Sekunde zurück (Wartezeit bei einem Fehlschlag: 5 s), trotzdem macht
// replayTransactions mit force einen echten Versuch: Der leere Block spielt
// sauber nach, und der Eintrag in replayFailures verschwindet. Ohne force
// bleibt er im selben Fenster unberührt (TestReplayBackoff_SkipDoesNotResetClock).
func TestReplayedMu_ReparaturWirdNieZurueckgestellt(t *testing.T) {
	dag, _ := newDeterminismTestDAG()
	block := &Block{Hash: "0xreparatur", Height: 44}
	dag.nachspielAusgangMerken(block.Hash, false)
	if !dag.nachspielZurueckgestellt(block.Hash) {
		t.Fatal("Testaufbau: der Fehlschlag liegt nicht im Wartefenster")
	}
	if !dag.replayTransactions(block, true) {
		t.Fatal("die Reparatur (force) wurde zurückgestellt oder ist gescheitert -- sie muss im Wartefenster einen echten Versuch machen")
	}
	dag.replayedMu.Lock()
	_, bleibt := dag.replayFailures[block.Hash]
	dag.replayedMu.Unlock()
	if bleibt {
		t.Fatal("nach dem Versuch der Reparatur steht der Fehlschlag noch in replayFailures -- der Versuch fand nicht statt")
	}
	replayedFrei(t, dag)
}
