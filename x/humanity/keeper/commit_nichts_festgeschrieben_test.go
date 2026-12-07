package keeper

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/lib/pq"
)

// Pruefung von #753, Hinweis H1: War in der Transaktion vorher eine
// Anweisung gescheitert, schickt lib/pq beim Commit kein COMMIT, rollt
// zurueck und meldet pq.ErrInFailedTransaction. Dann ist sicher nichts
// festgeschrieben. commitOderNeustart startet in diesem Fall nicht neu,
// sondern gibt errNichtFestgeschrieben zurueck, und runAtomicWithOutbox,
// runAtomicDistributionWithOutbox und replayTransactions rollen zurueck und
// weisen ab wie bei einem Fehler vor dem Commit. Jeder andere Fehler des
// Commits startet weiter neu.

// commitBeobachten ersetzt txCommit durch den echten Commit, zaehlt die
// Aufrufe und merkt sich den Fehler, den lib/pq meldet. Mit vorher != nil
// laeuft vorher(tx) unmittelbar vor dem Commit.
func commitBeobachten(t *testing.T, vorher func(*sql.Tx)) (*int, *error) {
	t.Helper()
	n := 0
	var gemeldet error
	alt := txCommit
	txCommit = func(tx *sql.Tx) error {
		n++
		if vorher != nil {
			vorher(tx)
		}
		gemeldet = alt(tx)
		return gemeldet
	}
	t.Cleanup(func() { txCommit = alt })
	return &n, &gemeldet
}

// anweisungScheitertUebergangen: eine Anweisung in tx scheitert, und ihr
// Fehler wird uebergangen, wie in uebersprungeneSichern oder
// MarkBlockReplayed. Postgres verwirft damit die Transaktion.
func anweisungScheitertUebergangen(t *testing.T, ex sqlExecutor) {
	t.Helper()
	if _, err := ex.Exec(`SELECT 1/0`); err == nil {
		t.Error("Testaufbau: die Anweisung scheiterte nicht")
	}
}

// kontoNichtInDB: addr hat keine Zeile in chain_accounts.
func kontoNichtInDB(t *testing.T, cs *ChainState, addr string) {
	t.Helper()
	var n int
	if err := cs.db.QueryRow(`SELECT count(*) FROM chain_accounts WHERE lower(address) = $1`, addr).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("Konto %s steht in der Datenbank, obwohl nichts festgeschrieben wurde", addr)
	}
}

// nachCommitOhneWirkung: gemeinsame Pruefung nach einem Commit, den lib/pq
// mit ErrInFailedTransaction beantwortet hat. Ein Commit, kein Neustart, die
// Sperre frei, activeTx leer, last_ubi_at wie vorher, keine Zeile im Ausgang.
func nachCommitOhneWirkung(t *testing.T, cs *ChainState, code *int, commits *int, gemeldet *error, ubiVorher string, ubiVorhanden bool, txHash string) {
	t.Helper()
	if *commits != 1 {
		t.Fatalf("Testaufbau: %d Commits, erwartet einer", *commits)
	}
	if !errors.Is(*gemeldet, pq.ErrInFailedTransaction) {
		t.Fatalf("Testaufbau: der Commit meldete %v, erwartet pq.ErrInFailedTransaction", *gemeldet)
	}
	if *code != -1 {
		t.Fatalf("Neustart (Code %d), obwohl sicher nichts festgeschrieben ist", *code)
	}
	if !cs.mu.TryLock() {
		t.Fatal("cs.mu bleibt gesperrt")
	}
	offen := cs.activeTx
	cs.mu.Unlock()
	if offen != nil {
		t.Fatal("activeTx bleibt gesetzt")
	}
	if v, ok := cs.getConfigValueExistsDB("last_ubi_at"); v != ubiVorher || ok != ubiVorhanden {
		t.Fatalf("chain_config last_ubi_at = %q (vorhanden %v), vorher %q (vorhanden %v)", v, ok, ubiVorher, ubiVorhanden)
	}
	if txHash != "" {
		var n int
		if err := cs.db.QueryRow(`SELECT count(*) FROM pending_txs WHERE tx_json LIKE '%' || $1 || '%'`, txHash).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 0 {
			t.Fatalf("%d Zeilen im Ausgang fuer %s, obwohl nichts festgeschrieben wurde", n, txHash)
		}
	}
}

// Ohne Datenbank: pq.ErrInFailedTransaction heisst sicher nichts
// festgeschrieben, also kein Neustart und errNichtFestgeschrieben zurueck.
// Missbrauch der Ausnahme: Ein anderer Fehler mit demselben Text startet neu.
func TestCommitOderNeustart_GescheiterteTransaktionOhneNeustart(t *testing.T) {
	cs := newTestState()
	code, _ := neustartMerken(t, cs)
	alt := txCommit
	t.Cleanup(func() { txCommit = alt })

	txCommit = func(*sql.Tx) error { return pq.ErrInFailedTransaction }
	cs.mu.Lock()
	err := commitOderNeustart(nil, "test")
	cs.mu.Unlock()
	if !errors.Is(err, errNichtFestgeschrieben) || !errors.Is(err, pq.ErrInFailedTransaction) {
		t.Fatalf("Fehler %v, erwartet errNichtFestgeschrieben mit pq.ErrInFailedTransaction", err)
	}
	if *code != -1 {
		t.Fatalf("Neustart (Code %d), obwohl sicher nichts festgeschrieben ist", *code)
	}

	txCommit = func(*sql.Tx) error { return errors.New(pq.ErrInFailedTransaction.Error()) }
	cs.mu.Lock()
	err = commitOderNeustart(nil, "test")
	cs.mu.Unlock()
	if errors.Is(err, errNichtFestgeschrieben) {
		t.Fatal("ein Fehler mit dem Text von pq.ErrInFailedTransaction gilt als sicher nicht festgeschrieben")
	}
	if *code != 9 {
		t.Fatalf("anderer Fehler des Commits: Neustart-Code %d, erwartet 9", *code)
	}
}

// Missbrauch (Auftrag ueber runAtomicWithOutbox): Der Auftrag zieht A ab,
// legt ein neues Konto an und setzt last_ubi_at. Unmittelbar vor dem Commit
// scheitert eine Anweisung, und ihr Fehler wird uebergangen. Danach steht
// alles wie vorher, im Speicher und in der Datenbank, ohne Neustart.
func TestAtomic_CommitOhneWirkungRolltZurueck_RealDB(t *testing.T) {
	cs := zustandFuerAtomicPanik(t)
	const frisch = "0x00000000000000000000000000000000000c0b01"
	const txHash = "0xcommitohnewirkung01"
	ubiVorher, ubiVorhanden := cs.getConfigValueExistsDB("last_ubi_at")
	code, _ := neustartMerken(t, cs)
	commits, gemeldet := commitBeobachten(t, func(tx *sql.Tx) { anweisungScheitertUebergangen(t, tx) })

	err := cs.runAtomicWithOutbox([]string{atomicA, frisch}, false, func(ctx context.Context) (Transaction, error) {
		a, _ := cs.accounts.Get(atomicA)
		a.Balance = NewDecimal(990)
		if err := cs.saveAccountToDBCtx(ctx, a); err != nil {
			return Transaction{}, err
		}
		f := &AccountState{Address: frisch, Balance: NewDecimal(10)}
		cs.accounts.Set(frisch, f)
		if err := cs.saveAccountToDBCtx(ctx, f); err != nil {
			return Transaction{}, err
		}
		if err := cs.setConfigValueCtx(ctx, "last_ubi_at", "1800000201"); err != nil {
			return Transaction{}, err
		}
		return Transaction{Type: "noop", TxHash: txHash}, nil
	})
	if !errors.Is(err, errNichtFestgeschrieben) {
		t.Fatalf("runAtomicWithOutbox meldet %v, erwartet errNichtFestgeschrieben", err)
	}
	nachCommitOhneWirkung(t, cs, code, commits, gemeldet, ubiVorher, ubiVorhanden, txHash)
	if a := acct(cs, atomicA); a == nil || a.Balance.Float() != 1000 {
		t.Fatal("Speicher nicht zurueckgerollt (A)")
	}
	if acct(cs, frisch) != nil {
		t.Fatal("Speicher nicht zurueckgerollt (neues Konto)")
	}
	kontoInDB(t, cs, atomicA, 1000)
	kontoNichtInDB(t, cs, frisch)
}

// Missbrauch (Verteilung ueber runAtomicDistributionWithOutbox), ohne
// Eingriff in den Commit: Die Runde schreibt B und last_ubi_at, uebergeht
// danach den Fehler einer Anweisung und liefert keine Transaktion, also
// schreibt auch der Ausgang nichts mehr vor dem Commit. lib/pq meldet beim
// Commit ErrInFailedTransaction. Danach steht alles wie vorher, ohne
// Neustart.
func TestVerteilung_CommitOhneWirkungRolltZurueck_RealDB(t *testing.T) {
	cs := zustandFuerAtomicPanik(t)
	ubiVorher, ubiVorhanden := cs.getConfigValueExistsDB("last_ubi_at")
	code, _ := neustartMerken(t, cs)
	commits, gemeldet := commitBeobachten(t, nil)

	err := cs.runAtomicDistributionWithOutbox(func(ctx context.Context) ([]Transaction, error) {
		b, _ := cs.accounts.Get(atomicB)
		b.Balance = NewDecimal(5)
		if err := cs.saveAccountToDBCtx(ctx, b); err != nil {
			return nil, err
		}
		if err := cs.setConfigValueCtx(ctx, "last_ubi_at", "1800000202"); err != nil {
			return nil, err
		}
		anweisungScheitertUebergangen(t, cs.dbExecCtx(ctx))
		return nil, nil
	})
	if !errors.Is(err, errNichtFestgeschrieben) {
		t.Fatalf("runAtomicDistributionWithOutbox meldet %v, erwartet errNichtFestgeschrieben", err)
	}
	nachCommitOhneWirkung(t, cs, code, commits, gemeldet, ubiVorher, ubiVorhanden, "")
	if b := acct(cs, atomicB); b == nil || b.Balance.Float() != 0 {
		t.Fatal("Speicher nicht zurueckgerollt (B)")
	}
	kontoInDB(t, cs, atomicB, 0)
}

// Missbrauch (Nachspielen eines Peer-Blocks), ohne Eingriff in den Commit:
// MarkBlockReplayed scheitert (ein Trigger verweigert jedes UPDATE auf
// chain_blocks), und replayTransactions uebergeht den Fehler mit einer
// Warnung. lib/pq meldet beim Commit ErrInFailedTransaction. Der Block gilt
// als abgewiesen und zaehlt in der Replay-Mauer, Speicher und Datenbank
// stehen wie vorher, ohne Neustart.
func TestNachspielen_CommitOhneWirkungRolltZurueck_RealDB(t *testing.T) {
	truncateDistTestTables(t)
	cs := testKnoten(t, "unused-commit-ohne-wirkung-test.json")
	if !cs.useDB {
		t.Fatal("expected a live PostgreSQL connection (cs.useDB == false) -- check DATABASE_URL")
	}
	sender, empfaenger := distTestAddr(321), distTestAddr(322)
	cs.mu.Lock()
	if err := cs.saveAccountToDB(&AccountState{Address: sender, Balance: NewDecimal(100)}); err != nil {
		cs.mu.Unlock()
		t.Fatal(err)
	}
	cs.mu.Unlock()
	for _, q := range []string{
		`CREATE OR REPLACE FUNCTION test_chain_blocks_gesperrt() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'chain_blocks gesperrt (Test)'; END $$`,
		`DROP TRIGGER IF EXISTS test_chain_blocks_gesperrt ON chain_blocks`,
		`CREATE TRIGGER test_chain_blocks_gesperrt BEFORE UPDATE ON chain_blocks FOR EACH STATEMENT EXECUTE FUNCTION test_chain_blocks_gesperrt()`,
	} {
		if _, err := cs.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		cs.db.Exec(`DROP TRIGGER IF EXISTS test_chain_blocks_gesperrt ON chain_blocks`)
		cs.db.Exec(`DROP FUNCTION IF EXISTS test_chain_blocks_gesperrt()`)
	})
	dag := newOrphanTestDAG()
	dag.state = cs
	dag.bootHeight = 0
	dag.replayedBlocks = make(map[string]bool)
	dag.replayFailures = make(map[string]replayFailureState)
	dag.stateRootMismatches = map[string]int{}
	dag.stateRootMismatchLastAt = map[string]int64{}
	block := &Block{Height: 1, Hash: "commit-ohne-wirkung-1",
		Transactions: []Transaction{{Type: "transfer", Wallet: sender, To: empfaenger, Amount: 10}}}
	code, _ := neustartMerken(t, cs)
	commits, gemeldet := commitBeobachten(t, nil)

	if dag.replayTransactions(block, false) {
		t.Fatal("Block als nachgespielt gemeldet, obwohl sein Commit nichts festschrieb")
	}
	if *commits != 1 {
		t.Fatalf("Testaufbau: %d Commits, erwartet einer -- scheiterte der Block schon vor dem Commit?", *commits)
	}
	if !errors.Is(*gemeldet, pq.ErrInFailedTransaction) {
		t.Fatalf("Testaufbau: der Commit meldete %v, erwartet pq.ErrInFailedTransaction", *gemeldet)
	}
	if *code != -1 {
		t.Fatalf("Neustart (Code %d), obwohl sicher nichts festgeschrieben ist", *code)
	}
	sperreFrei(t, cs)
	if n := dag.replayMauer.abweisungen.Load(); n != 1 {
		t.Fatalf("Replay-Mauer zaehlt %d Abweisungen, erwartet eine wie nach einem hardFailure", n)
	}
	if e := acct(cs, empfaenger); e != nil {
		t.Fatalf("Speicher nicht zurueckgerollt (Empfaenger mit %v)", e.Balance.Float())
	}
	if s := acct(cs, sender); s != nil && s.Balance.Float() != 100 {
		t.Fatalf("Speicher nicht zurueckgerollt (Sender mit %v)", s.Balance.Float())
	}
	kontoInDB(t, cs, sender, 100)
	kontoNichtInDB(t, cs, empfaenger)
}
