package keeper

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// snapshotNullifierFrist: die Frist eines ExportSnapshot fuer die Tabelle
// nullifiers, ab nullifierStandOeffnen. Sicher begrenzt sie das Warten auf den
// Platz (snapshotNullifierPlatz) und auf eine freie Verbindung des Pools. Bei
// den Anweisungen an die Datenbank (BEGIN vor cs.mu, das Lesen danach)
// schickt lib/pq bei Ablauf nur eine CancelRequest und wartet weiter auf den
// Server; antwortet er gar nicht, warten sie laenger, halten dabei aber keine
// Sperre, nur den Platz. Unter cs.mu wartet der Export hoechstens
// snapshotFestlegenFrist (festlegen). Eine Variable nur fuer Tests.
var snapshotNullifierFrist = 30 * time.Second

// snapshotFestlegenFrist: so lange wartet ExportSnapshot unter cs.mu
// hoechstens auf die Antwort der Datenbank (festlegen), auch wenn sie gar
// nicht antwortet. Danach gibt es keinen Snapshot, und die Sperre wird frei.
// Eine Variable nur fuer Tests.
var snapshotFestlegenFrist = 5 * time.Second

// snapshotFestlegenAbfrage: die Anweisung, mit der festlegen den Stand der
// Transaktion festlegt. Eine Variable nur fuer Tests (eine Datenbank, die
// nicht antwortet).
var snapshotFestlegenAbfrage = func(ctx context.Context, tx *sql.Tx) error {
	var eins int
	return tx.QueryRowContext(ctx, `SELECT 1`).Scan(&eins)
}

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

// snapshotNullifierPlatzhalter steht im Snapshot statt der Wallet eines
// Nullifiers, wenn die Quelle sie selbst nicht kennt. Der oeffentliche Snapshot
// frueherer Fassungen nannte nur Platzhalter; ein Stand daraus kann noch in der
// Tabelle stehen.
const snapshotNullifierPlatzhalter = "0x0000000000000000000000000000000000000001"

// snapshotNullifierWallet: die Wallet eines Nullifiers im Snapshot. Eine
// fehlende (leere) wird zum Platzhalter ungleich null (FIX P0-02): Der Import
// schreibt ihn in die Tabelle, und die EVM-Migration macht daraus einen Wert
// ungleich null, an dem V7 den Nullifier als benutzt erkennt. Eine leere Wallet
// wurde dort zur Null-Adresse, die V7 als frei liest (doppelte Registrierung).
// Fuer nullifierBenutzt zaehlt nur, dass die Zeile da ist. Wer die Wallet selbst
// braucht, bekommt beim Platzhalter errNullifierOhneWallet.
func snapshotNullifierWallet(wallet string) string {
	if wallet == "" {
		return snapshotNullifierPlatzhalter
	}
	return wallet
}

// errNullifierOhneWallet: Hier fehlt zu mindestens einem Nullifier die Wallet
// (Platzhalter, oder leer aus einem sehr alten Snapshot), der Stand kam also aus
// einem Snapshot ohne diese Zuordnung. Was von dieser Wallet abhaengt (Umzug,
// Pfand, der Mensch hinter einer Ausgabe), kann der Knoten nicht rechnen: Der
// Zustand ist nicht lesbar, nie „kein Nullifier“ oder „gehoert einem anderen“.
// Sonst kaeme er still zu einem anderen Ergebnis als das Netz. Ein Resync
// behebt es, wenn die Quelle die Wallets kennt und nennt.
var errNullifierOhneWallet = errors.New("nullifiers: zu einem Nullifier fehlt hier die Wallet (Stand aus einem Snapshot ohne diese Zuordnung); ein Resync von einem Knoten, der sie kennt und nennt, behebt es")

// nullifierInhaber: die Wallet aus einer vorhandenen Zeile der Tabelle (oder
// der Map), klein geschrieben. Der Platzhalter und eine leere Wallet sind ein
// Fehler. Ob es die Zeile gibt, klaert der Aufrufer vorher.
func nullifierInhaber(wallet string) (string, error) {
	wallet = strings.ToLower(wallet)
	if wallet == "" || wallet == snapshotNullifierPlatzhalter {
		return "", errNullifierOhneWallet
	}
	return wallet, nil
}

// snapshotVollstaendig: ein Fehler, wenn der Snapshot nicht der volle ist oder
// zu einem Nullifier keine Wallet nennt. Verlangt nur ein Knoten mit
// SNAPSHOT_TOKEN: Er will den vollen Stand. Passt der Token nicht zu dem der
// Quelle, liefert sie mit Status 200 den oeffentlichen. Uebernaehme er den,
// verloere ein voller Knoten beim Resync unbemerkt seine bio_registrations, bei
// einer aelteren Quelle auch die Wallets. Ohne einen einzigen Nullifier fehlt
// nichts. Dieselbe Variable schuetzt auch die eigenen Betreiber-Endpunkte des
// Knotens: Wer sie nur dafuer setzt, braucht denselben Wert wie die Quelle, oder
// keinen; der Text nennt beides.
func snapshotVollstaendig(snap *StateSnapshot) error {
	fehlt := snap.NullifiersRedacted && len(snap.Nullifiers) > 0
	for _, wallet := range snap.Nullifiers {
		if _, err := nullifierInhaber(wallet); err != nil {
			fehlt = true
			break
		}
	}
	if fehlt {
		return errors.New("SNAPSHOT_TOKEN is set, but this is not the full snapshot: either the token does not match the source's, or the source itself does not know the wallet of every nullifier -- nothing imported; set the source's token, or unset SNAPSHOT_TOKEN (it also guards this node's operator endpoints) to accept the public snapshot")
	}
	return nil
}

// snapshotWalletsPruefen: ein Fehler, wenn der Snapshot hinter einem Nullifier
// eine Wallet nennt, die es dort nicht geben kann: keine Adresse, leer, die
// Null-Adresse (V7 laese den Nullifier als frei) oder eine Wallet bei zwei
// Nullifiern (sie gehoert zu hoechstens einem Menschen). Der Platzhalter ist
// erlaubt, auch mehrfach: Er sagt, dass die Quelle die Wallet nicht kennt. Der
// Empfaenger uebernimmt bei einem Fehler nichts, auch nicht den Rest des
// Snapshots. Die Quelle prueft dasselbe vor dem Unterschreiben und gibt dann
// keinen heraus: So steht der Grund in ihrem Protokoll, nicht nur bei jedem
// neuen Knoten.
//
// GRENZE: Zwei vertauschte Wallets findet das nicht. Ab dem Stichtag "Wurzel je
// Eintrag" weicht dann die StateRoot ab (nullifier_inhaber.go); bis dahin steht
// allein die Unterschrift der Quelle dafuer ein.
//
// Die Meldung nennt weder Nullifier noch Wallet.
func snapshotWalletsPruefen(nullifiers map[string]string) error {
	gesehen := make(map[string]bool, len(nullifiers))
	for _, wallet := range nullifiers {
		wallet = strings.ToLower(wallet)
		if wallet == snapshotNullifierPlatzhalter {
			continue
		}
		if !isValidWalletAddr(wallet) || strings.Trim(wallet[2:], "0") == "" {
			return errors.New("snapshot names an invalid wallet for a nullifier")
		}
		if gesehen[wallet] {
			return errors.New("snapshot names one wallet for two nullifiers")
		}
		gesehen[wallet] = true
	}
	return nil
}

// nullifierStatistik fuehrt nach Import und Resync die Statistik der Tabelle
// nullifiers nach. Ohne sie liest Postgres bis zum naechsten Autovacuum die ganze
// Tabelle statt des Index, wo eine Abfrage nach der Wallet sucht, auch im Block
// unter cs.mu. Ein Fehler kostet nur diese Zeit. Ohne cs.mu aufrufen.
func (cs *ChainState) nullifierStatistik() {
	if cs.db == nil {
		return
	}
	ctx, abbruch := context.WithTimeout(context.Background(), snapshotNullifierFrist)
	defer abbruch()
	if _, err := cs.db.ExecContext(ctx, `ANALYZE nullifiers`); err != nil {
		fmt.Printf("[SNAPSHOT] ⚠ ANALYZE nullifiers: %v\n", err)
	}
}

// nullifierOhneWalletDa: ob in der Tabelle nullifiers mindestens eine Wallet
// fehlt. Fuer die Zustandsanzeige; auf einem vollen Knoten ein Blick in den
// Index, sobald die Tabelle eine Statistik hat (nullifierStatistik).
func (cs *ChainState) nullifierOhneWalletDa(ctx context.Context) (da bool, err error) {
	if cs.db == nil {
		return false, nil
	}
	err = cs.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM nullifiers WHERE lower(wallet_address) IN ('', $1))`,
		snapshotNullifierPlatzhalter).Scan(&da)
	return da, err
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
	// zu und abgegeben liest und schreibt nur der Export selbst. abgegeben:
	// festlegen hat Transaktion und Platz an seine Goroutine abgegeben, die sie
	// freigibt; schliessen tut dann nichts.
	zu        bool
	abgegeben bool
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
//
// Die Anweisung laeuft in einer eigenen Goroutine: lib/pq bricht eine
// laufende Anfrage bei Ablauf ihres Kontexts nicht ab, es schickt nur eine
// CancelRequest und wartet weiter auf den Server. festlegen wartet hoechstens
// snapshotFestlegenFrist und nie ueber die Frist des Exports hinaus. Kommt bis
// dahin keine Antwort, bricht es den Kontext ab, gibt Transaktion und Platz an
// die Goroutine ab und meldet einen Fehler: ExportSnapshot gibt keinen
// Snapshot, cs.mu wird frei. Die Goroutine gibt beides frei (freigeben),
// sobald die Anweisung zurueckkehrt. Bis dahin wartet jeder weitere Export
// ohne Verbindung auf den Platz; mehr als eine haengende Anweisung gibt es so
// nicht.
func (n *nullifierStand) festlegen() error {
	antwort := make(chan error)
	aufgegeben := make(chan struct{})
	go func() {
		err := snapshotFestlegenAbfrage(n.ctx, n.tx)
		select {
		case antwort <- err:
		case <-aufgegeben:
			n.freigeben()
		}
	}()
	warten := time.NewTimer(snapshotFestlegenFrist)
	defer warten.Stop()
	select {
	case err := <-antwort:
		return err
	case <-warten.C:
	case <-n.ctx.Done():
	}
	n.abgegeben = true
	n.abbruch()
	close(aufgegeben)
	return fmt.Errorf("Stand der Nullifier nicht festgelegt: keine Antwort der Datenbank binnen %v unter cs.mu", snapshotFestlegenFrist)
}

// lesen gibt jeden Nullifier des festgelegten Stands mit seiner Wallet
// zurueck (fehlt sie, mit dem Platzhalter); ohne cs.mu. Bei einem
// Fehler, auch in einer einzelnen Zeile, gibt es nichts zurueck.
func (n *nullifierStand) lesen() (map[string]string, error) {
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
		out[nullifier] = snapshotNullifierWallet(wallet)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// schliessen beendet die Transaktion, die nur gelesen hat, und gibt Platz und
// Frist frei. Ein zweiter Aufruf tut nichts (ExportSnapshot schliesst nach dem
// Lesen und noch einmal per defer, fuer jeden frueheren Ausgang). Hat
// festlegen beides an seine Goroutine abgegeben, tut es ebenfalls nichts.
func (n *nullifierStand) schliessen() {
	if n.zu || n.abgegeben {
		return
	}
	n.zu = true
	n.freigeben()
}

// freigeben: Rollback der Transaktion, Platz und Frist frei. Genau einmal je
// Stand: von schliessen oder, nach dem Abgeben, von der Goroutine in
// festlegen.
func (n *nullifierStand) freigeben() {
	_ = n.tx.Rollback()
	<-snapshotNullifierPlatz
	n.abbruch()
}
