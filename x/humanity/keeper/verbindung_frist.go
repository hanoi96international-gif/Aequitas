package keeper

import (
	"context"
	"database/sql"
	"fmt"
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
//
// Auf conn.Close wartet fertig hoechstens verbindungZurueckFrist. Paniert der
// Treiber mitten in Commit oder Rollback, schliesst database/sql die
// Transaktion nie ab und gibt die Verbindung nicht frei; conn.Close kaeme dann
// nie zurueck. fertig laeuft als defer auch auf diesem Weg, unter cs.mu.RLock
// und den Shard-Sperren des Aufrufers, und darf dort nicht haengen. Die
// Verbindung bleibt dann verloren (dem Pool fehlt sie bis zum Neustart), und
// eine Goroutine wartet weiter auf conn.Close.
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
		zurueck := make(chan struct{})
		go func() {
			_ = conn.Close()
			close(zurueck)
		}()
		wecker := time.NewTimer(verbindungZurueckFrist)
		defer wecker.Stop()
		select {
		case <-zurueck:
		case <-wecker.C:
			fmt.Printf("[DB] ⚠ Verbindung nach %v nicht an den Pool zurueck: die Transaktion endete ohne Abschluss (etwa eine Panik im Treiber); sie bleibt verloren\n", verbindungZurueckFrist)
		}
	}, nil
}

// verbindungZurueckFrist: so lange wartet fertig (transaktionMitVerbindungsfrist)
// hoechstens darauf, dass conn.Close die Verbindung an den Pool zurueckgibt.
// Nach Commit oder Rollback kommt Close sofort zurueck.
const verbindungZurueckFrist = time.Second

// walFlushVerbindungFrist begrenzt das Warten des WAL-Flush auf eine
// Verbindung, unter cs.mu.RLock. Ein Flush, der keine bekommt, scheitert und
// geht zurueck an den Anfang der Warteschlange
// (flushWALBatchUndAbschliessen); der naechste Takt versucht es wieder.
const walFlushVerbindungFrist = time.Second
