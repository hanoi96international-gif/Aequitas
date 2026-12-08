package keeper

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// snapshotNullifierFrist begrenzt, wie lange ExportSnapshot auf die Tabelle
// nullifiers wartet: auf den Platz (snapshotNullifierPlatz), die Verbindung,
// den Rundgang unter cs.mu und das Lesen danach. Laeuft sie ab, gibt es keinen
// Snapshot. Eine Variable nur fuer Tests.
var snapshotNullifierFrist = 30 * time.Second

// snapshotNullifierPlatz: Hoechstens ein ExportSnapshot zur Zeit haelt eine
// Verbindung fuer die Nullifier, von vor cs.mu bis nach dem Lesen. Viele
// zugleich (der oeffentliche /api/snapshot erlaubt je Adresse eine Anfrage in
// 30 s) banden sonst Verbindungen des Pools, die Blockerzeugung und API
// brauchen, auch waehrend sie auf cs.mu warten. Wer keinen Platz bekommt,
// wartet ohne Verbindung, hoechstens bis zur Frist.
var snapshotNullifierPlatz = make(chan struct{}, 1)

// snapshotNachDerSperre laeuft in ExportSnapshot direkt nach dem Freigeben
// von cs.mu. Im Betrieb tut sie nichts; ein Test schreibt dort einen
// Nullifier, der nicht mehr in den Snapshot gehoert.
var snapshotNachDerSperre = func() {}

// snapshotNullifierPlatzhalter steht im oeffentlichen Snapshot
// (includeSensitive false) statt der Wallet eines Nullifiers.
const snapshotNullifierPlatzhalter = "0x0000000000000000000000000000000000000001"

// snapshotNullifierWallet: die Wallet eines Nullifiers im Snapshot. Ohne
// includeSensitive steht dort ein Platzhalter ungleich null (FIX P0-02): Der
// Import schreibt ihn in die Tabelle, und die EVM-Migration macht daraus
// einen Wert ungleich null, an dem V7 den Nullifier als benutzt erkennt. Eine
// leere Wallet wurde dort zur Null-Adresse, die V7 als frei liest (doppelte
// Registrierung). Fuer nullifierBenutzt zaehlt nur, dass die Zeile da ist.
func snapshotNullifierWallet(wallet string, includeSensitive bool) string {
	if includeSensitive {
		return wallet
	}
	return snapshotNullifierPlatzhalter
}

// nullifierStand: der Stand der Tabelle nullifiers fuer ExportSnapshot, mit
// Datenbank. Die Tabelle ist dann die Quelle der Nullifier, nicht der
// Zwischenspeicher cs.nullifiers. Der ist nur ein Ausschnitt: Ueber
// maxInMemNullifiers kommt kein Eintrag mehr hinein, und der Umzug nimmt
// einen Nullifier nur dort heraus, die Zeile bleibt. Aus der Tabelle rechnet
// rebuildStateAccumulators die nullifierSetXOR, auch beim Empfaenger eines
// Snapshots.
//
// Ablauf: nullifierStandOeffnen vor cs.mu, festlegen unter cs.mu, danach
// lesen und schliessen.
type nullifierStand struct {
	tx      *sql.Tx
	ctx     context.Context
	abbruch context.CancelFunc
	zu      bool
}

// nullifierStandOeffnen nimmt den Platz und beginnt die Transaktion
// (REPEATABLE READ, nur lesend). Aufgerufen vor cs.mu, wie Begin in
// ImportSnapshotFromURL: Unter der Sperre wartet dann niemand auf eine freie
// Verbindung des Pools, die vielleicht einer haelt, der selbst auf cs.mu
// wartet.
func (cs *ChainState) nullifierStandOeffnen() (*nullifierStand, error) {
	ctx, abbruch := context.WithTimeout(context.Background(), snapshotNullifierFrist)
	select {
	case snapshotNullifierPlatz <- struct{}{}:
	case <-ctx.Done():
		abbruch()
		return nil, fmt.Errorf("ein anderer Export liest die Nullifier: %w", ctx.Err())
	}
	tx, err := cs.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		<-snapshotNullifierPlatz
		abbruch()
		return nil, err
	}
	return &nullifierStand{tx: tx, ctx: ctx, abbruch: abbruch}, nil
}

// festlegen laeuft unter cs.mu. In einer Transaktion mit REPEATABLE READ legt
// die erste Anweisung den Stand fest, den sie sieht; jede spaetere Abfrage
// darin sieht genau diesen. Jeder Schreiber der Tabelle haelt cs.mu bis nach
// seinem Commit (die Schnellpfade cs.mu.RLock), also passt der Stand zu den
// Konten, die ExportSnapshot unter derselben Sperre kopiert. Unter der Sperre
// kostet das einen Rundgang zur Datenbank, nicht das Lesen der Tabelle.
func (n *nullifierStand) festlegen() error {
	var eins int
	return n.tx.QueryRowContext(n.ctx, `SELECT 1`).Scan(&eins)
}

// lesen gibt jeden Nullifier des festgelegten Stands mit seiner Wallet
// zurueck (ohne includeSensitive mit dem Platzhalter); ohne cs.mu. Bei einem
// Fehler, auch in einer einzelnen Zeile, gibt es nichts zurueck.
func (n *nullifierStand) lesen(includeSensitive bool) (map[string]string, error) {
	rows, err := n.tx.QueryContext(n.ctx, `SELECT nullifier, wallet_address FROM nullifiers`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]string)
	for rows.Next() {
		var nullifier, wallet string
		if err := rows.Scan(&nullifier, &wallet); err != nil {
			return nil, err
		}
		out[nullifier] = snapshotNullifierWallet(wallet, includeSensitive)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// schliessen beendet die Transaktion, die nur gelesen hat, und gibt Platz und
// Frist frei. Ein zweiter Aufruf tut nichts (ExportSnapshot schliesst nach dem
// Lesen und noch einmal per defer, fuer jeden frueheren Ausgang).
func (n *nullifierStand) schliessen() {
	if n.zu {
		return
	}
	n.zu = true
	_ = n.tx.Rollback()
	<-snapshotNullifierPlatz
	n.abbruch()
}
