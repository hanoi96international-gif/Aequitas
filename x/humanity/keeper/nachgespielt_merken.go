package keeper

import "time"

// Zugriffe auf dag.replayedBlocks und dag.replayFailures, beide unter
// dag.replayedMu, nach dem Start: NewBlockchain fuellt replayedBlocks vorher
// ohne Sperre, solange noch keine andere Goroutine laeuft. Jede Funktion
// hier nimmt die Sperre und gibt sie mit defer
// frei: Paniert etwas darunter, bleibt sie nicht liegen. Darunter steht nur
// Arbeit an diesen zwei Maps und die Mauer-Zaehlung (replay_mauer.go), kein
// Zustand der Kette. Ob eine Panik einen Neustart braucht, entscheidet die
// aeussere Sperre des Aufrufers (etwa state.mu in replayTransactions).

// nachgespieltImSpeicher: hash steht in replayedBlocks.
func (dag *BlockDAG) nachgespieltImSpeicher(hash string) bool {
	dag.replayedMu.Lock()
	defer dag.replayedMu.Unlock()
	return dag.replayedBlocks[hash]
}

// nachgespieltMerken: hash in replayedBlocks eintragen.
func (dag *BlockDAG) nachgespieltMerken(hash string) {
	dag.replayedMu.Lock()
	defer dag.replayedMu.Unlock()
	dag.replayedBlocks[hash] = true
}

// nachgespieltLeeren: replayedBlocks leeren.
func (dag *BlockDAG) nachgespieltLeeren() {
	dag.replayedMu.Lock()
	defer dag.replayedMu.Unlock()
	dag.replayedBlocks = make(map[string]bool)
}

// nachspielErfolgMerken: Der Block hash ist nachgespielt und gespeichert.
// Die Mauer-Zaehlung beginnt von vorn, hash kommt in replayedBlocks.
func (dag *BlockDAG) nachspielErfolgMerken(hash string) {
	dag.replayedMu.Lock()
	defer dag.replayedMu.Unlock()
	// FIX 1: Cap the cache to prevent unbounded growth (memory leak).
	// dag.blocks is the authoritative deduplication store; this is a fast-path cache.
	if len(dag.replayedBlocks) > 50000 {
		dag.replayedBlocks = make(map[string]bool, 1000)
	}
	// Der Knoten kommt voran -- die Mauer-Zaehlung zuruecksetzen.
	dag.replayMauer.merkeBlockErfolg()
	dag.replayedBlocks[hash] = true
}

// nachspielZurueckgestellt: Der Block hash ist zuletzt gescheitert, und
// seine Wartezeit (replayBackoffFor) laeuft noch.
func (dag *BlockDAG) nachspielZurueckgestellt(hash string) bool {
	dag.replayedMu.Lock()
	defer dag.replayedMu.Unlock()
	fail, exists := dag.replayFailures[hash]
	if !exists {
		return false
	}
	wait := replayBackoffFor(fail.count)
	return time.Since(fail.lastTriedAt) < wait
}

// nachspielAusgangMerken: der Ausgang eines echten Versuchs in
// replayTransactions (kein Zurueckstellen) fuer die Wartezeit. Ein Erfolg
// loescht den Eintrag; ein Fehlschlag zaehlt hoch und merkt die Zeit.
func (dag *BlockDAG) nachspielAusgangMerken(hash string, ok bool) {
	dag.replayedMu.Lock()
	defer dag.replayedMu.Unlock()
	if ok {
		delete(dag.replayFailures, hash)
		return
	}
	f := dag.replayFailures[hash]
	f.count++
	f.lastTriedAt = time.Now()
	dag.replayFailures[hash] = f
	// Same unbounded-growth guard replayedBlocks already applies
	// (nachspielErfolgMerken) — this map can only grow from genuinely
	// failing blocks, which should be rare, but "rare, over a process
	// lifetime of weeks" is still worth bounding.
	if len(dag.replayFailures) > 50000 {
		dag.replayFailures = make(map[string]replayFailureState, 1000)
	}
}
