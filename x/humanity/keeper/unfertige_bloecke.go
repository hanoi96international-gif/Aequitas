package keeper

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/lib/pq"
)

// Unfertige Bloecke (OFFEN Nr. 171 und 173): Ihr Kopf steht mit
// replayed = false in chain_blocks. Meist hat ein Absturz das Nachspielen
// abgebrochen; auch ein Geschwister, das unter bootHeight ankam und darum
// uebersprungen wurde, bleibt so stehen (OFFEN Nr. 174). Der Start laedt die aus
// seinem Fenster in dag.blocks, damit ihre Kinder sie finden; aeltere liest
// unfertigeUnterFenster. Fuer Hoehe, bootHeight und Spitzen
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

// langeFrist gilt statt der 5 s von statement_timeout fuer LoadBlocksFromDB
// (haelt den Start auf) und LoadUnreplayedBlocksFromDB. Solange die Abfrage
// laeuft, wartet ein Resync ohne Snapshot-Hoehe (TRUNCATE chain_blocks) auf sie.
const langeFrist = 2 * time.Minute

// unfertigePause: Abstand zwischen zwei Versuchen in unfertigeUnterFenster. In
// Tests kuerzer.
var unfertigePause = time.Minute

// langeAbfrage ruft lesen mit einer eigenen Verbindung, deren Abfragen bis zu
// frist dauern duerfen. Danach gilt fuer die Verbindung wieder die Vorgabe; nach
// Ablauf von frist verwirft lib/pq sie.
func (cs *ChainState) langeAbfrage(frist time.Duration, lesen func(context.Context, *sql.Conn) error) error {
	ctx, abbrechen := context.WithTimeout(context.Background(), frist)
	defer abbrechen()
	conn, err := cs.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, fmt.Sprintf(`SET statement_timeout = %d`, frist.Milliseconds())); err != nil {
		return err
	}
	defer conn.ExecContext(ctx, `RESET statement_timeout`) //nolint:errcheck
	return lesen(ctx, conn)
}

// unfertigeUnterFenster liest die unfertigen Bloecke unter dem Fenster, das der
// Start geladen hat. Ohne sie fehlte ihre Wirkung ohne Meldung; darum versucht
// es das, bis es gelingt, und solange wartet die ganze Reparatur. Der Knoten
// laeuft daneben weiter; eine Panik beim Lesen beendet nur den einen Versuch
// (SafeCall). Reicht langeFrist fuer die ganze Tabelle nicht, gelingt es, sobald
// idx_chain_blocks_unfertig gebaut ist (lower_indizes.go).
func (dag *BlockDAG) unfertigeUnterFenster() []*Block {
	if dag.unfertigeUnter <= 0 {
		return nil
	}
	var blocks []*Block
	gelesen := false
	for !gelesen {
		SafeCall("unfertige-lesen", func() {
			b, err := dag.state.LoadUnreplayedBlocksFromDB(dag.unfertigeUnter)
			if err != nil {
				fmt.Printf("[REPAIR] ✗ Could not read which blocks below #%d are not replayed yet: %v — next try in %s\n", dag.unfertigeUnter, err, unfertigePause)
				return
			}
			blocks, gelesen = b, true
		})
		if !gelesen {
			time.Sleep(unfertigePause)
		}
	}
	return blocks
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
