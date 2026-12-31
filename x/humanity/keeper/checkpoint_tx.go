package keeper

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// ZERTIFIKAT IN DIE KETTE, "LETZTER CHECKPOINT" IM ZUSTAND (OFFEN 10, Stufe C,
// Baustein 6; docs/CHECKPOINT_FAHRPLAN.md).
//
// SCHLAFEND bis checkpointTxAb (heute: nie). Davor ist die Transaktionsart
// unbekannt (bekannteTxArt) -- ein Block mit ihr wird abgewiesen, und die
// StateRoot bleibt byte-gleich.
//
// Transaktion "checkpoint_zertifikat": nur Type, TxHash (= checkpointTxHash
// des Zertifikats) und Checkpoint -- jedes andere Feld leer. Hoechstens eine
// je Block.
//
// Beim Nachspielen prueft JEDER Knoten selbst (checkpointImTragendenBlock,
// Baustein 3): Komitee zur Checkpoint-Zeit, mehr als 2/3 kanonische
// Unterschriften, der Checkpoint-Block liegt in der Vergangenheit des
// tragenden Blocks, Zeiten relativ zum tragenden Block. Dazu: der bisherige
// letzte Checkpoint liegt in der Vergangenheit des neuen.
//
//   - Verstoss gegen Form oder Zertifikat: Block ungueltig.
//   - Nicht juenger als der letzte, oder nicht dessen Nachfolger: haengt an
//     der Nachspiel-Reihenfolge (zwei parallele Bloecke mit Zertifikaten) --
//     die Transaktion wird uebersprungen (ErrZustandLehntAb), der Block
//     bleibt gueltig.
//   - Zu alt fuer den tragenden Block (mehr als checkpointHoechstensAlt):
//     uebersprungen -- ein Erzeuger, der sie schon angenommen hat, bliebe
//     sonst mit ihr stehen.
//   - Nicht pruefbar (Luecke, Lesefehler): Block zurueckgestellt (der
//     bestehende Weg ueber die Wiederholung, softRetry), nie angenommen.
//
// STICHTAG ERST SETZEN, WENN DIESE SPERREN GELOEST SIND (Pruefung von
// Baustein 6; docs/CHECKPOINT_FAHRPLAN.md):
//   1. (GELOEST, mit Restrisiko) Komitee konsensfest: das Komitee zur Zeit t
//      haengt nur an Bindungen, die mindestens erzeugerFrist vor t liegen und
//      hoechstens 1 h nach ihrem Zeitpunkt in einem Block stehen -- der
//      aktuelle Stand, zur Zeit t ausgewertet, ist der Stand des tragenden
//      Blocks. Die Liste muss festgeschrieben sein (validator_liste.go):
//      ohne Hash gilt eine Checkpoint-Transaktion als nicht pruefbar, und
//      ab dem Stichtag startet ein Knoten mit Liste ohne Hash nicht.
//      RESTRISIKO (wie bei der Erzeugerpruefung selbst): ein Block mit
//      Bindung genau an der 30-Minuten-Grenze (spaet_eingehaengt.go).
//   2. (GELOEST) Zeitfrist: beim Nachspielen nur die festen Zaehlgrenzen
//      der Suche (deterministisch), keine Gesamtfrist; eine Abfrage, die in
//      ihre Zeitgrenze laeuft, ist ein voruebergehender Fehler und wird
//      wiederholt.
//   3. (GELOEST) Erzeuger wendet an: der Leiter setzt den Wert nicht mehr
//      beim Einreichen, sondern mit dem eigenen Block (gleiche DB-Transaktion) nach
//      der Regel des Nachspielens (checkpointVorschau, checkpointMitSpeichern).
//   4. (OFFEN, docs/OFFEN.md Nr. 242) Die StateRoot fasst Konten, Treuhand und
//      Validator-Register als XOR-Summen zusammen. Die lassen sich mit einigen
//      hundert frei gewaehlten Eintraegen faelschen: Ein Zertifikat ueber eine
//      solche StateRoot beweist einen fremden Snapshot nicht.
//
// Der letzte Checkpoint steht in chain_config (letzterCheckpointSchluessel)
// und geht -- nur wenn gesetzt -- in die StateRoot ein (stateRootLocked);
// Rueckrollen, Snapshot und Resync tragen ihn mit.

const (
	checkpointTxArt             = "checkpoint_zertifikat"
	letzterCheckpointSchluessel = "letzter_checkpoint"
)

// checkpointTxAbUnix: Stichtag. math.MaxInt64 = aus.
const checkpointTxAbUnix int64 = math.MaxInt64

// checkpointTxOverride: nur Tests.
var checkpointTxOverride atomic.Int64

func checkpointTxAb() int64 {
	if v := checkpointTxOverride.Load(); v != 0 {
		return v
	}
	return checkpointTxAbUnix
}

func checkpointTxAktiv(t int64) bool { return t >= checkpointTxAb() }

// checkpointTxHash: der TxHash einer Checkpoint-Transaktion -- aus dem
// Inhalt, damit derselbe Checkpoint nicht unter zwei Hashes kommt.
func checkpointTxHash(z CheckpointZertifikat) string {
	b, _ := json.Marshal(z)
	h := sha256.Sum256(append([]byte("aequitas-checkpoint-tx|"), b...))
	return "0x" + hex.EncodeToString(h[:])
}

func neueCheckpointTx(z CheckpointZertifikat) Transaction {
	k := zertifikatKopie(&z)
	return Transaction{Type: checkpointTxArt, TxHash: checkpointTxHash(*k), Checkpoint: k}
}

var leereTxJSON, _ = json.Marshal(Transaction{})

// checkpointTxForm: Type, TxHash und Checkpoint gesetzt, alles andere leer.
func checkpointTxForm(tx *Transaction) error {
	if tx.Type != checkpointTxArt || tx.Checkpoint == nil {
		return fmt.Errorf("checkpoint_zertifikat: ohne Zertifikat")
	}
	if tx.TxHash != checkpointTxHash(*tx.Checkpoint) {
		return fmt.Errorf("checkpoint_zertifikat: TxHash passt nicht zum Inhalt")
	}
	rest := *tx
	rest.Type, rest.TxHash, rest.Checkpoint = "", "", nil
	b, err := json.Marshal(rest)
	if err != nil || string(b) != string(leereTxJSON) {
		return fmt.Errorf("checkpoint_zertifikat: weitere Felder gesetzt")
	}
	return nil
}

// letzterCheckpointWert/letzterCheckpointLesen: "zeit:hoehe:hash" in
// chain_config. "" = noch keiner.
func letzterCheckpointWert(c KettenCheckpoint) string {
	return fmt.Sprintf("%d:%d:%s", c.Zeit, c.Hoehe, c.Hash)
}

func letzterCheckpointLesen(wert string) (*KettenCheckpoint, error) {
	if wert == "" {
		return nil, nil
	}
	teile := strings.Split(wert, ":")
	if len(teile) != 3 {
		return nil, fmt.Errorf("letzter Checkpoint %q unlesbar", wert)
	}
	zeit, err1 := strconv.ParseInt(teile[0], 10, 64)
	hoehe, err2 := strconv.ParseInt(teile[1], 10, 64)
	if err1 != nil || err2 != nil || zeit <= 0 || hoehe <= 0 || !istKleinHex(teile[2], 64) {
		return nil, fmt.Errorf("letzter Checkpoint %q unlesbar", wert)
	}
	if letzterCheckpointWert(KettenCheckpoint{Zeit: zeit, Hoehe: hoehe, Hash: teile[2]}) != wert {
		return nil, fmt.Errorf("letzter Checkpoint %q nicht kanonisch", wert)
	}
	return &KettenCheckpoint{Zeit: zeit, Hoehe: hoehe, Hash: teile[2]}, nil
}

// applyCheckpointTxLocked: Nachspielen einer Checkpoint-Transaktion im
// Block mit den Eltern tragenderEltern und der Zeit tragenderZeit. lies:
// Koepfe aus derselben Transaktionssicht wie das Nachspielen.
func (dag *BlockDAG) applyCheckpointTxLocked(ctx context.Context, tx *Transaction, tragenderEltern []string, tragenderZeit int64, lies kopfLeser) error {
	if !checkpointTxAktiv(tragenderZeit) {
		return fmt.Errorf("checkpoint_zertifikat vor dem Stichtag (Block %d, ab %d)", tragenderZeit, checkpointTxAb())
	}
	if err := checkpointTxForm(tx); err != nil {
		return err
	}
	cs := dag.state
	if cs == nil || cs.db == nil {
		return fmt.Errorf("%w: keine Datenbank", errCheckpointNichtPruefbar)
	}
	// Das Komitee haengt an der Liste: nur festgeschrieben ist sie auf
	// jedem Knoten gleich (Stichtag-Sperre 1).
	if len(dag.produzentenFest) > 0 && !validatorListeFestgeschrieben.Load() {
		return fmt.Errorf("%w: Validatorenliste nicht festgeschrieben (%s)", errCheckpointNichtPruefbar, validatorListeHashEnv)
	}
	roh, err := letzterCheckpointRoh(ctx, cs)
	if err != nil {
		return fmt.Errorf("%w: %v", errCheckpointNichtPruefbar, err)
	}
	letzter, err := letzterCheckpointLesen(roh)
	if err != nil {
		return fmt.Errorf("%w: %v", errCheckpointNichtPruefbar, err)
	}
	z := *tx.Checkpoint
	// Zu alt fuer diesen Block: ueberspringen, nicht ablehnen -- sonst
	// blieb ein Erzeuger, der die Transaktion schon angenommen hat, mit ihr
	// stehen (blockZeitPraefix: weglassen liesse ihn abweichen, einbinden
	// liesse jeden anderen den Block abweisen).
	if tragenderZeit-z.Zeit > checkpointHoechstensAlt {
		return checkpointZustand("Checkpoint %d s vor dem tragenden Block (hoechstens %d)", tragenderZeit-z.Zeit, checkpointHoechstensAlt)
	}
	// Von der Reihenfolge abhaengig: ueberspringen, nicht ablehnen.
	if letzter != nil && z.Zeit <= letzter.Zeit {
		return checkpointZustand("Checkpoint (Zeit %d) nicht nach dem letzten (Zeit %d)", z.Zeit, letzter.Zeit)
	}
	if err := dag.checkpointImTragendenBlock(z, nil, tragenderEltern, tragenderZeit, lies); err != nil {
		return err
	}
	if letzter != nil {
		_, gefunden, vollstaendig, err := vorfahrSuchen(lies, []string{z.Hash}, letzter.Hash, letzter.Zeit)
		switch {
		case errors.Is(err, errVorfahrZuGross):
			// Der letzte liegt zu weit zurueck (etwa nach langem Ausfall der
			// Leitung): die Zeit-Monotonie oben genuegt -- sonst rueckte der
			// Wert nie mehr vor, jeder spaetere Abstand waere noch groesser
			// (Pruefung von Baustein 6, F4).
		case err != nil:
			return fmt.Errorf("%w: Vorfahren nicht lesbar: %v", errCheckpointNichtPruefbar, err)
		case err == nil && !gefunden && !vollstaendig:
			return fmt.Errorf("%w: Vergangenheit unvollstaendig", errCheckpointNichtPruefbar)
		case !gefunden:
			return checkpointZustand("letzter Checkpoint %s nicht in der Vergangenheit von %s", kurzAdresse(letzter.Hash), kurzAdresse(z.Hash))
		}
	}
	return cs.setConfigValueCtx(ctx, letzterCheckpointSchluessel, letzterCheckpointWert(z.KettenCheckpoint))
}

// checkpointTxEinreichen: der Leiter traegt ein angenommenes Zertifikat als
// Transaktion ein (wie eine Bindung: im Zustand gesetzt und in pending_txs,
// in einer Datenbank-Transaktion). Vor dem Stichtag nichts.
func (dag *BlockDAG) checkpointTxEinreichen(z CheckpointZertifikat, jetzt int64) error {
	if !checkpointTxAktiv(jetzt) {
		return nil
	}
	cs := dag.state
	if cs == nil || cs.db == nil {
		return errors.New("keine Datenbank")
	}
	tx := neueCheckpointTx(z)
	if err := cs.annahmeBeginnenLeiter(); err != nil {
		return err
	}
	defer cs.annahmeEnde()
	return cs.runAtomicWithOutbox(nil, false, func(ctx context.Context) (Transaction, error) {
		roh, err := letzterCheckpointRoh(ctx, cs)
		if err != nil {
			return Transaction{}, err
		}
		letzter, err := letzterCheckpointLesen(roh)
		if err != nil {
			return Transaction{}, err
		}
		if letzter != nil && z.Zeit <= letzter.Zeit {
			return Transaction{}, checkpointZustand("Checkpoint (Zeit %d) nicht nach dem letzten (Zeit %d)", z.Zeit, letzter.Zeit)
		}
		// KEIN Setzen hier (Stichtag-Sperre 3): der Zustand aendert sich erst
		// mit dem eigenen Block (checkpointMitSpeichern), nach
		// derselben Regel wie beim Nachspielen.
		return tx, nil
	})
}

// checkpointMitSpeichern: der Erzeuger spielt seinen eigenen Block nicht
// nach -- traegt der Block ein Zertifikat, schreibt er den Wert, den die
// Vorschau (checkpointVorschau) fuer genau diesen Block ermittelt hat und
// mit dem seine StateRoot gerechnet ist, in DERSELBEN Transaktion wie den
// Block. Keine zweite Suche, die anders ausgehen koennte, und kein Zustand,
// in dem der Block gespeichert, der Wert aber verloren ist (auch nicht nach
// einem Neustart): scheitert das, gibt es weder Block noch Wert, und die
// Auftraege bleiben in der Schlange (Nachpruefung der Stichtag-Sperren).
// ProduceBlock haelt replayMu von der Vorschau bis hier; dag.mu gibt es nur
// fuer die Suche frei und prueft danach, dass sich nichts geaendert hat, worauf
// Vorschau und Block bauen (checkpointVorschauOhneDAGSperre).
func checkpointMitSpeichern(tx *sql.Tx, block *Block) error {
	if block.letzterCheckpointNeu == "" {
		return nil
	}
	if _, err := tx.Exec(`SET LOCAL lock_timeout = '2s'`); err != nil {
		return fmt.Errorf("letzter Checkpoint: %w", err)
	}
	if _, err := tx.Exec(`INSERT INTO chain_config (key, value) VALUES ($1, $2)
ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`, letzterCheckpointSchluessel, block.letzterCheckpointNeu); err != nil {
		return fmt.Errorf("letzter Checkpoint: %w", err)
	}
	return nil
}

// snapshotKonfigListe: diese Schluessel aus chain_config stehen in einem
// Snapshot, dazu quantenWKonfigSchluessel (aus dem Speicher).
var snapshotKonfigListe = []string{"last_ubi_at", "last_validators_at", "last_lp_at", "last_treasury_at",
	letzterCheckpointSchluessel, satzKonfigSchluessel, verifierKonfigSchluessel, umzugKonfigSchluessel,
	mitbestimmungKonfigSchluessel, quantenGeldKonfigSchluessel, offlineKonfigSchluessel}

// snapshotKonfigUebernehmen: ein Import uebernimmt nur, was ein Export schreibt.
// Alles andere in chain_config gehoert dem Knoten selbst, etwa seine Hoehe und
// sein Checkpoint der Finalitaet: Mit einem unlesbaren Wert dort startete er
// nicht mehr (finalitaetBeimStart). Vor dem Stichtag wird auch ein letzter
// Checkpoint nicht uebernommen (Pruefung von Baustein 6, F8).
func snapshotKonfigUebernehmen(key string, jetzt int64) bool {
	if key != quantenWKonfigSchluessel && !slices.Contains(snapshotKonfigListe, key) {
		return false
	}
	return key != letzterCheckpointSchluessel || checkpointTxAktiv(jetzt)
}

// snapshotKonfigFremdeMelden schreibt ins Log, wie viele Schluessel aus
// chain_config des Snapshots Import oder Resync nicht uebernehmen, etwa weil sie
// aus einer neueren Version stammen oder ihr Stichtag noch nicht erreicht ist.
// Nur die Zahl: Die Namen kommen vom Peer.
func snapshotKonfigFremdeMelden(konfig map[string]string, jetzt int64) {
	n := 0
	for key := range konfig {
		if !snapshotKonfigUebernehmen(key, jetzt) {
			n++
		}
	}
	if n > 0 {
		fmt.Printf("[SNAPSHOT] ⚠ %d chain_config-Schluessel des Snapshots nicht uebernommen: hier nicht vorgesehen oder noch nicht aktiv\n", n)
	}
}

// pruefeSnapshotKonfig: ein Wert aus dem Snapshot, den die StateRoot liest,
// muss lesbar sein -- sonst verwirft der Import den Snapshot.
func pruefeSnapshotKonfig(key, wert string) error {
	if key == letzterCheckpointSchluessel {
		if _, err := letzterCheckpointLesen(wert); err != nil {
			return err
		}
	}
	if key == satzKonfigSchluessel {
		if _, err := satzPlanLesen(wert); err != nil {
			return err
		}
	}
	if key == verifierKonfigSchluessel {
		if _, err := verifierRegisterLesen(wert); err != nil {
			return err
		}
	}
	if key == umzugKonfigSchluessel {
		if _, err := umzugRegisterLesen(wert); err != nil {
			return err
		}
	}
	if key == mitbestimmungKonfigSchluessel {
		if _, err := mitbestimmungRegisterLesen(wert); err != nil {
			return err
		}
	}
	if key == quantenGeldKonfigSchluessel {
		r, err := quantenGeldRegisterLesen(wert)
		if err != nil {
			return err
		}
		// Seit QG3 stehen Noten nur in quanten_noten (StateSnapshot.QuantenNoten).
		if len(r.Noten) != 0 {
			return fmt.Errorf("quantum notes in chain_config (format before QG3)")
		}
	}
	if key == offlineKonfigSchluessel {
		if _, err := offlineRegisterLesen(wert); err != nil {
			return err
		}
	}
	if key == quantenWKonfigSchluessel {
		if _, err := quantenWRegisterLesen(wert); err != nil {
			return err
		}
	}
	return nil
}

// checkpointZustand: haengt an der Nachspiel-Reihenfolge -- die
// Transaktion wird uebersprungen, der Block bleibt gueltig.
func checkpointZustand(format string, args ...interface{}) error {
	return fmt.Errorf("checkpoint_zertifikat: "+format+": %w", append(args, ErrZustandLehntAb)...)
}

// checkpointReplayLeser: Koepfe fuer das Nachspielen, aus der Transaktion
// des Nachspielens. Tests ersetzen ihn.
var checkpointReplayLeser = func(q sqlExecutor) kopfLeser { return kopfLeserDB(q) }

// letzterCheckpointRoh: der Wert aus chain_config in der Sicht von ctx --
// mit Fehler (getConfigValueCtx verschluckt ihn; dann fehlte die Pruefung
// der Reihenfolge, Pruefung von Baustein 6, F7). "" = noch keiner.
func letzterCheckpointRoh(ctx context.Context, cs *ChainState) (string, error) {
	var v string
	err := cs.dbExecCtx(ctx).QueryRow(`SELECT value FROM chain_config WHERE key = $1`, letzterCheckpointSchluessel).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

// checkpointFeldErlaubt: das Feld Checkpoint nur an checkpoint_zertifikat.
func checkpointFeldErlaubt(tx *Transaction) error {
	if tx.Checkpoint != nil && tx.Type != checkpointTxArt {
		return fmt.Errorf("%s traegt ein Checkpoint-Zertifikat", tx.Type)
	}
	return nil
}

// checkpointTxGrenze: wie viele Transaktionen vom Anfang ein Block tragen
// kann, ohne ein zweites checkpoint_zertifikat.
func checkpointTxGrenze(txs []Transaction) int {
	n := 0
	for i := range txs {
		if txs[i].Type == checkpointTxArt {
			n++
			if n > 1 {
				return i
			}
		}
	}
	return len(txs)
}

// checkpointInDBTx: fn in einer eigenen Datenbank-Transaktion; die Zeile des
// letzten Checkpoints mit Zeitgrenze gesperrt (gegen ein gleichzeitiges
// Nachspielen). behalten: Commit, sonst Rollback (Probelauf).
func (cs *ChainState) checkpointInDBTx(fn func(ctx context.Context, dbTx *sql.Tx) error, behalten bool) error {
	dbTx, err := cs.db.Begin()
	if err != nil {
		return err
	}
	defer dbTx.Rollback()
	if _, err := dbTx.Exec(`SET LOCAL lock_timeout = '2s'`); err != nil {
		return err
	}
	if _, err := dbTx.Exec(`SELECT 1 FROM chain_config WHERE key = $1 FOR UPDATE`, letzterCheckpointSchluessel); err != nil {
		return err
	}
	if err := fn(withTx(context.Background(), dbTx), dbTx); err != nil {
		return err
	}
	if !behalten {
		return nil
	}
	return dbTx.Commit()
}

// checkpointVorschauFrist: so lange darf die Vorschau suchen (ohne dag.mu,
// aber unter replayMu -- so lange wartet das Nachspielen fremder Bloecke).
// Laenger: die Transaktion kommt nicht in den Block -- nicht
// konsensrelevant, der Leiter schlaegt den naechsten vor.
var checkpointVorschauFrist = 3 * time.Second

// checkpointVorschauErgebnis: index -1 = keine Checkpoint-Transaktion.
// geaendert: neu ist der letzte Checkpoint nach dem Block. unklar: hier
// gerade nicht pruefbar (kein Zustandsurteil) -- die Transaktion muss aus
// dem Block, sonst wendeten andere an, was dieser Knoten nicht weiss.
// basis: der letzte Checkpoint, von dem die Vorschau ausging.
type checkpointVorschauErgebnis struct {
	index     int
	neu       string
	basis     string
	geaendert bool
	unklar    bool
}

// checkpointVorschauOhneDAGSperre: checkpointVorschau fuer ProduceBlock, ohne
// dag.mu waehrend der Suche (bis checkpointVorschauFrist; vorher hielt sie
// die Schreibsperre so lange, und jeder API-Leser und AddPeerBlock stand).
//
// Der Aufrufer haelt replayMu und die Schreibsperre dag.mu; beides haelt er
// auch bei der Rueckkehr wieder (auch nach einer Panik in der Suche). Ohne
// Checkpoint-Transaktion wird dag.mu nicht freigegeben -- jeder andere Block
// entsteht genau wie bisher.
//
// Das Ergebnis haengt nur an den uebergebenen Eltern und der Blockzeit (die
// der Block traegt), am letzten Checkpoint (basis) und an Kopfzeilen, die
// ihr Hash festlegt. Waehrend dag.mu frei ist, laeuft kein Nachspielen
// (replayMu). Danach wird unter dag.mu geprueft, was sich trotzdem
// geaendert haben kann; schlaegt eine Pruefung fehl -- oder ist sie selbst
// nicht moeglich --, ist abbruch gesetzt: kein Block in diesem Takt
// (fail-closed). Abgebrochen, nicht nur die Transaktion entfernt, weil die
// Aenderung auch die schon gerechnete StateRoot oder die Eltern betrifft:
//   - eine Neusynchronisation lief oder laeuft (resyncInProgress; sie ersetzt
//     dag.blocks -- die Eltern waeren weg),
//   - der Knoten ist degradiert,
//   - WithBlockProductionPaused lief (Verteilung: Zustand ohne die
//     Transaktionen dieses Blocks geaendert),
//   - ein Elternteil fehlt in dag.blocks oder wurde ersetzt,
//   - der letzte Checkpoint in der Datenbank ist nicht mehr basis (oder
//     nicht lesbar).
//
// Keine Goroutine, keine Map; die Kopie der Eltern ist durch maxParents
// begrenzt.
func (dag *BlockDAG) checkpointVorschauOhneDAGSperre(txs []Transaction, eltern []string, zeit int64) (v checkpointVorschauErgebnis, abbruch string) {
	cs := dag.state
	if cs == nil || cs.db == nil || !hatCheckpointTx(txs) {
		// Wie bisher: ohne Datenbank oder Zertifikat keine Suche.
		return dag.checkpointVorschau(txs, eltern, zeit), ""
	}
	pauseGen := dag.produktionsPauseGen.Load()
	elternVorher := make([]*Block, len(eltern))
	for i, h := range eltern {
		elternVorher[i] = dag.blocks[h]
	}
	func() {
		dag.mu.Unlock()
		defer dag.mu.Lock()
		v = dag.checkpointVorschau(txs, eltern, zeit)
	}()
	switch {
	case dag.resyncInProgress.Load():
		return v, "Neusynchronisation"
	case dag.degradedGrund() != "":
		return v, "Knoten degradiert"
	case dag.produktionsPauseGen.Load() != pauseGen:
		return v, "Produktionspause (Verteilung)"
	}
	for i, h := range eltern {
		if b := dag.blocks[h]; b == nil || b != elternVorher[i] {
			return v, "Elternteil " + kurzAdresse(h) + " ersetzt oder fehlt"
		}
	}
	if v.unklar || v.index < 0 {
		// unklar: die Transaktion geht ohnehin aus dem Block.
		return v, ""
	}
	jetzt, err := letzterCheckpointJetzt(cs)
	if err != nil {
		return v, "letzter Checkpoint nicht lesbar"
	}
	if jetzt != v.basis {
		return v, "letzter Checkpoint geaendert"
	}
	return v, ""
}

func (dag *BlockDAG) degradedGrund() string {
	dag.degradedMu.Lock()
	defer dag.degradedMu.Unlock()
	return dag.degradedReason
}

func hatCheckpointTx(txs []Transaction) bool {
	for i := range txs {
		if txs[i].Type == checkpointTxArt {
			return true
		}
	}
	return false
}

// letzterCheckpointJetzt: der letzte Checkpoint, wie er gespeichert ist --
// mit Zeitgrenze (laeuft unter dag.mu).
func letzterCheckpointJetzt(cs *ChainState) (string, error) {
	ctx, abbrechen := context.WithTimeout(context.Background(), 2*time.Second)
	defer abbrechen()
	var v string
	err := cs.db.QueryRowContext(ctx, `SELECT value FROM chain_config WHERE key = $1`, letzterCheckpointSchluessel).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

// checkpointVorschau: traegt txs eine Checkpoint-Transaktion, der letzte
// Checkpoint, den jeder Nachspielende nach einem Block mit diesen Eltern und
// dieser Zeit hat (Probelauf, nichts gespeichert). Die Suche ist durch
// checkpointVorschauFrist begrenzt.
func (dag *BlockDAG) checkpointVorschau(txs []Transaction, eltern []string, zeit int64) checkpointVorschauErgebnis {
	v := checkpointVorschauErgebnis{index: -1}
	cs := dag.state
	if cs == nil || cs.db == nil {
		return v
	}
	for i := range txs {
		if txs[i].Type != checkpointTxArt {
			continue
		}
		v.index = i
		tx := txs[i]
		ende := time.Now().Add(checkpointVorschauFrist)
		err := cs.checkpointInDBTx(func(ctx context.Context, dbTx *sql.Tx) error {
			var e error
			if v.basis, e = letzterCheckpointRoh(ctx, cs); e != nil {
				return e
			}
			innen := checkpointReplayLeser(dbTx)
			lies := func(hashes []string) (map[string]blockKopf, error) {
				if time.Now().After(ende) {
					return nil, errors.New("Vorschau-Frist abgelaufen")
				}
				return innen(hashes)
			}
			if err := dag.applyCheckpointTxLocked(ctx, &tx, eltern, zeit, lies); err != nil {
				return err
			}
			v.neu, e = letzterCheckpointRoh(ctx, cs)
			return e
		}, false)
		switch {
		case err == nil:
			v.geaendert = true
		case istZustandsAblehnung(err):
			// Jeder Nachspielende ueberspringt sie ebenso: im Block lassen.
			v.neu = ""
		default:
			v.neu = ""
			v.unklar = true
		}
		return v
	}
	return v
}

// stateRootMitCheckpoint: die StateRoot mit diesem letzten Checkpoint. Wie
// StateRoot gibt es "" zurueck, wenn es last_ubi_at nicht lesen kann (anders
// als ein fehlender Schluessel), nie eine Wurzel aus einem geratenen Wert.
func (cs *ChainState) stateRootMitCheckpoint(letzterCP string) string {
	lastUBIAt, _, err := cs.getConfigValueExistsDB("last_ubi_at")
	if err != nil {
		fmt.Printf("[STATEROOT] ✗ %v -- keine StateRoot\n", err)
		return ""
	}
	cs.mu.RLock()
	defer cs.mu.RUnlock()
	return cs.stateRootLocked(lastUBIAt, letzterCP)
}
