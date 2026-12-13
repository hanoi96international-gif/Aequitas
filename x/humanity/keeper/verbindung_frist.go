package keeper

import (
	"context"
	"database/sql"
	"time"
)

// transaktionMitVerbindungsfrist beginnt eine Transaktion auf einer eigenen
// Verbindung des Pools und wartet hoechstens frist auf diese Verbindung
// (OFFEN Nr. 105, Teil 3). Wer unter cs.mu.RLock eine Transaktion beginnt,
// darf bei vollem Pool nicht ohne Grenze warten: Ein wartender Schreiber
// (cs.mu.Lock, etwa das Nachspielen eines Blocks) haelt dann auch jeden neuen
// Leser auf.
//
// Die Frist gilt nur dem Warten auf die Verbindung. Die Transaktion selbst
// laeuft mit context.Background(): Mit einer Frist ueber die ganze
// Transaktion (cs.db.BeginTx mit Frist) meldete tx.Commit nach ihrem Ablauf
// einen Fehler, ohne COMMIT zu senden (siehe registerHumanConcurrent).
//
// fertig rollt die Transaktion zurueck, falls sie noch offen ist (nach Commit
// oder Rollback ist das ohne Wirkung), und gibt die Verbindung an den Pool
// zurueck. Der Aufrufer ruft es genau einmal, nachdem er mit der Transaktion
// fertig ist, auch auf jedem Fehlerweg. Eine offene Transaktion haelt
// conn.Close sonst fest.
func (cs *ChainState) transaktionMitVerbindungsfrist(frist time.Duration) (tx *sql.Tx, fertig func(), err error) {
	vctx, abbruch := context.WithTimeout(context.Background(), frist)
	conn, err := cs.db.Conn(vctx)
	abbruch()
	if err != nil {
		return nil, nil, err
	}
	tx, err = conn.BeginTx(context.Background(), nil)
	if err != nil {
		_ = conn.Close()
		return nil, nil, err
	}
	return tx, func() {
		_ = tx.Rollback()
		_ = conn.Close()
	}, nil
}

// walFlushVerbindungFrist begrenzt das Warten des WAL-Flush auf eine
// Verbindung, unter cs.mu.RLock. Ein Flush, der keine bekommt, scheitert und
// geht zurueck an den Anfang der Warteschlange
// (flushWALBatchUndAbschliessen); der naechste Takt versucht es wieder.
const walFlushVerbindungFrist = time.Second
