package keeper

import (
	"context"
	"fmt"

	"github.com/lib/pq"
)

// Unfertige Bloecke (OFFEN Nr. 171 und 173): Ihr Kopf steht mit
// replayed = false in chain_blocks. Meist hat ein Absturz das Nachspielen
// abgebrochen; auch ein Geschwister, das unter bootHeight ankam und darum
// uebersprungen wurde, bleibt so stehen (OFFEN Nr. 174). Der Start laedt sie in
// dag.blocks, damit ihre Kinder sie finden. Fuer Hoehe, bootHeight und Spitzen
// zaehlen sie erst, wenn ihr Zustand festgeschrieben ist: ueber
// repairUnreplayedBlocks oder als Vorfahr eines neuen Blocks
// (replayInCanonicalOrder). Scheitert einer bei jedem Versuch, bleiben er und
// seine Nachfahren liegen, und der Knoten bleibt vor ihm stehen, statt ohne
// seine Wirkung weiterzurechnen.

// UnfertigeBloeckeNachholen startet repairUnreplayedBlocks im Hintergrund:
// Einzelne Bloecke koennen Minuten dauern, und der Knoten soll solange
// erreichbar sein (am 25.07.2026 antwortete er 35 Minuten lang mit 502). main
// ruft es einmal, nach NewAPIServer (setzt dag.evm) und nach Import, Resync und
// RefreshBootHeightAfterSnapshotImport: Vorher traefe die Reparatur einen
// Zustand und eine Hoehe, die gleich ersetzt werden.
func (dag *BlockDAG) UnfertigeBloeckeNachholen() {
	if dag.evm != nil {
		SafeGoroutine("repairUnreplayedBlocks", dag.repairUnreplayedBlocks)
	}
}

// zustandEnthaelt sagt, ob der geladene Zustand die Wirkung von block schon
// enthaelt, so dass er nicht nachgespielt wird:
//
//   - bis snapshot_import_height: Der Snapshot enthaelt ihn, auch wenn seine
//     Zeile noch replayed = false traegt. Das gilt auch fuer die Reparatur
//     (force). Die Zeile wird berichtigt, damit der naechste Start ihn nicht
//     wieder fuer unfertig haelt.
//   - bis bootHeight: Er gilt als vor dem Start angewandt, ausser er ist als
//     unfertig geladen (NichtNachgespielt) oder die Reparatur ruft (force).
//
// Ist die Hoehe des Snapshots nicht zu lesen, weiss der Knoten es nicht; dann
// ein Fehler, und der Aufrufer wendet den Block nicht an. Nur ueber cs.db, ohne
// cs.mu.
func (dag *BlockDAG) zustandEnthaelt(block *Block, force bool) (bool, error) {
	ctx, abbrechen := context.WithTimeout(context.Background(), kontoAnsichtFrist)
	defer abbrechen()
	snapshot, err := dag.state.configZahlDB(ctx, "snapshot_import_height")
	if err != nil {
		return false, err
	}
	if snapshot > 0 && block.Height <= snapshot {
		if _, err := dag.state.kopfAlsNachgespieltMarkieren(ctx, block.Hash); err != nil {
			fmt.Printf("[REPLAY] Warning: block #%d is part of the snapshot but could not be marked replayed: %v — the next start tries again\n", block.Height, err)
		}
		return true, nil
	}
	return !force && !block.NichtNachgespielt && dag.bootHeight > 0 && block.Height <= dag.bootHeight, nil
}

// unfertigenEinhaengen nimmt einen Block, der als unfertig in dag.blocks stand
// und jetzt nachgespielt ist, in Spitzen und Hoehe auf, wie AddPeerBlock einen
// neuen. Steht er nicht in dag.blocks (weit unter dem Ladefenster, oder ein
// Resync hat den Speicher-DAG inzwischen ersetzt), tut es nichts. Der Aufrufer
// haelt replayMu und nicht dag.mu: ProduceBlock sieht so nie den Zustand des
// Blocks ohne den Block selbst.
func (dag *BlockDAG) unfertigenEinhaengen(block *Block) {
	einhaengen := &dagSperre{dag: dag, wo: fmt.Sprintf("Einhaengen des unfertigen Blocks #%d", block.Height), neustart: true}
	dag.mu.Lock()
	defer einhaengen.beiPanikDag()
	if _, da := dag.blocks[block.Hash]; da {
		dag.spitzeEinhaengenLocked(block, true)
		if block.Height > dag.height {
			dag.setHeight(block.Height)
			dag.state.setConfigValueDB("max_block_height", fmt.Sprintf("%d", block.Height))
		}
	}
	einhaengen.entsperren()
}

// elternteilUnfertig: Steht ein Elternblock noch unfertig in chain_blocks? Bis
// zur Hoehe des Snapshots zaehlt er nicht, der Zustand enthaelt ihn. Nicht lesbar
// heisst ja: Dann wartet der Block auf den naechsten Start.
func (dag *BlockDAG) elternteilUnfertig(block *Block) bool {
	if len(block.ParentHashes) == 0 || dag.state.db == nil {
		return false
	}
	ctx, abbrechen := context.WithTimeout(context.Background(), kontoAnsichtFrist)
	defer abbrechen()
	snapshot, err := dag.state.configZahlDB(ctx, "snapshot_import_height")
	unfertig := true
	if err == nil {
		err = dag.state.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM chain_blocks WHERE hash = ANY($1) AND NOT replayed AND height > $2)`,
			pq.Array(block.ParentHashes), snapshot).Scan(&unfertig)
	}
	if err != nil {
		fmt.Printf("[REPAIR] Elternbloecke von Block #%d nicht lesbar: %v\n", block.Height, err)
		return true
	}
	return unfertig
}
