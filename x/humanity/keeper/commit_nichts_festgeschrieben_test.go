package keeper

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math/big"
	"os"
	"strings"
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
// kopfAlsNachgespieltMarkieren. Postgres verwirft damit die Transaktion.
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
	offen := cs.aktiveTxRoh()
	cs.mu.Unlock()
	if offen != nil {
		t.Fatal("activeTx bleibt gesetzt")
	}
	if v, ok := configDB(t, cs, "last_ubi_at"); v != ubiVorher || ok != ubiVorhanden {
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
	ubiVorher, ubiVorhanden := configDB(t, cs, "last_ubi_at")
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
	ubiVorher, ubiVorhanden := configDB(t, cs, "last_ubi_at")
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

// chainBlocksSperren: ein Trigger verweigert jedes UPDATE auf chain_blocks.
// kopfAlsNachgespieltMarkieren scheitert damit in der Transaktion des Blocks,
// und replayTransactions uebergeht den Fehler mit einer Warnung.
func chainBlocksSperren(t *testing.T, cs *ChainState) {
	t.Helper()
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
}

// nachspielDAG: ein DAG, der Bloecke auf cs nachspielt.
func nachspielDAG(cs *ChainState) *BlockDAG {
	dag := newOrphanTestDAG()
	dag.state = cs
	dag.bootHeight = 0
	dag.replayedBlocks = make(map[string]bool)
	dag.replayFailures = make(map[string]replayFailureState)
	dag.stateRootMismatches = map[string]int{}
	dag.stateRootMismatchLastAt = map[string]int64{}
	return dag
}

// Missbrauch (Nachspielen eines Peer-Blocks), ohne Eingriff in den Commit:
// kopfAlsNachgespieltMarkieren scheitert (ein Trigger verweigert jedes
// UPDATE auf chain_blocks), und replayTransactions uebergeht den Fehler mit
// einer Warnung. lib/pq meldet beim Commit ErrInFailedTransaction. Der Block gilt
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
	chainBlocksSperren(t, cs)
	dag := nachspielDAG(cs)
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

// bioBeweisFuerTx: der gute Beweis aus testdata/bioverifier_v4_beweise.json
// (bioverifier_beweis_test.go) in den Feldern von tx, dezimal wie in
// verifyZKProof. Liefert den Nullifier, an den der Beweis gebunden ist
// (pubSignals[1]).
func bioBeweisFuerTx(t *testing.T, tx *Transaction) string {
	t.Helper()
	roh, err := os.ReadFile("testdata/bioverifier_v4_beweise.json")
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Gut bioBeweis `json:"gut"`
	}
	if err := json.Unmarshal(roh, &f); err != nil {
		t.Fatal(err)
	}
	var pA, pC, pub [2]string
	var pB [2][2]string
	for i, ziel := range []any{&pA, &pB, &pC, &pub} {
		if err := json.Unmarshal(f.Gut[i], ziel); err != nil {
			t.Fatalf("Fixtur Teil %d: %v", i, err)
		}
	}
	dez := func(s string) string {
		n, ok := new(big.Int).SetString(s, 0)
		if !ok {
			t.Fatalf("keine Zahl: %q", s)
		}
		return n.String()
	}
	tx.ProofA = []string{dez(pA[0]), dez(pA[1])}
	tx.ProofB = [][]string{{dez(pB[0][0]), dez(pB[0][1])}, {dez(pB[1][0]), dez(pB[1][1])}}
	tx.ProofC = []string{dez(pC[0]), dez(pC[1])}
	tx.PubSignals = []string{dez(pub[0]), dez(pub[1])}
	return tx.PubSignals[1]
}

// Missbrauch wie im Test davor, mit einer Registrierung im Block (Pruefung
// von #753, H6): Der Block beansprucht einen Nullifier, mit einem echten
// Beweis, den der BioVerifier der Kette prueft. Dann scheitert
// kopfAlsNachgespieltMarkieren, und der Commit schreibt sicher nichts fest.
// Der Zweig errNichtFestgeschrieben gibt den Nullifier frei. Danach ist er weder im
// Speicher noch in der Tabelle belegt, die Summe nullifierSetXOR steht wie
// vorher, und die Wallet ist kein Mensch. Ohne die Freigabe bliebe er im
// Speicher belegt, und eine Registrierung mit ihm gaelte als schon vergeben.
func TestNachspielen_CommitOhneWirkungGibtNullifierFrei_RealDB(t *testing.T) {
	// V7: Unter V8 verlangte das Nachspielen zusaetzlich die Unterschrift der
	// Wallet (pruefeRegistrierungV8); um die geht es hier nicht.
	zurueck := _setVertragForTest(&vertragKonfig{version: vertragVersionV7})
	defer zurueck()
	truncateDistTestTables(t)
	cs := testKnoten(t, "unused-commit-ohne-wirkung-nullifier-test.json")
	if !cs.useDB {
		t.Fatal("expected a live PostgreSQL connection (cs.useDB == false) -- check DATABASE_URL")
	}
	evm, err := NewEVMEngine(cs)
	if err != nil {
		t.Fatal(err)
	}
	EnsureContractsDeployed(evm, cs, "0x00000000000000000000000000000000000d0e01")
	chainBlocksSperren(t, cs)
	dag := nachspielDAG(cs)
	dag.evm = evm

	wallet := distTestAddr(323)
	tx := Transaction{Type: "register_human", Wallet: wallet}
	nullifier := bioBeweisFuerTx(t, &tx)
	tx.Nullifier = nullifier
	if nullifierBelegt(t, cs, nullifier) {
		t.Fatal("Testaufbau: der Nullifier ist schon vor dem Block belegt")
	}
	cs.mu.RLock()
	summeVorher := cs.nullifierSetXOR
	cs.mu.RUnlock()
	block := &Block{Height: 1, Hash: "commit-ohne-wirkung-2", Transactions: []Transaction{tx}}
	code, _ := neustartMerken(t, cs)
	// Unmittelbar vor dem Commit (cs.mu haelt replayTransactions): Der Block
	// hat den Nullifier beansprucht. Sonst prueft dieser Test die Freigabe
	// nicht.
	beansprucht := false
	commits, gemeldet := commitBeobachten(t, func(*sql.Tx) {
		cs.nullifiersMu.Lock()
		_, beansprucht = cs.nullifiers[nullifier]
		cs.nullifiersMu.Unlock()
	})

	if dag.replayTransactions(block, false) {
		t.Fatal("Block als nachgespielt gemeldet, obwohl sein Commit nichts festschrieb")
	}
	if *commits != 1 {
		t.Fatalf("Testaufbau: %d Commits, erwartet einer -- scheiterte der Block schon vor dem Commit?", *commits)
	}
	if !beansprucht {
		t.Fatal("Testaufbau: der Block hat den Nullifier vor dem Commit nicht beansprucht")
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
	if nullifierBelegt(t, cs, nullifier) {
		t.Fatal("Nullifier nach dem abgewiesenen Block belegt: eine Registrierung damit gaelte als schon vergeben")
	}
	cs.nullifiersMu.Lock()
	_, imSpeicher := cs.nullifiers[nullifier]
	cs.nullifiersMu.Unlock()
	if imSpeicher {
		t.Fatal("Nullifier steht nach dem abgewiesenen Block im Zwischenspeicher")
	}
	var zeilen int
	if err := cs.db.QueryRow(`SELECT count(*) FROM nullifiers WHERE nullifier = $1`, nullifier).Scan(&zeilen); err != nil {
		t.Fatal(err)
	}
	if zeilen != 0 {
		t.Fatalf("%d Zeilen in nullifiers, obwohl nichts festgeschrieben wurde", zeilen)
	}
	cs.mu.RLock()
	summeNachher := cs.nullifierSetXOR
	cs.mu.RUnlock()
	if summeNachher != summeVorher {
		t.Fatal("nullifierSetXOR steht nach dem abgewiesenen Block anders als vorher")
	}
	inhaberWieNeuBerechnet(t, cs)
	if cs.IsHuman(wallet) {
		t.Fatal("Wallet ist ein Mensch, obwohl der Block abgewiesen ist")
	}
}

// Missbrauch der Replay-Mauer durch eine Stoerung: Kann der Knoten beim
// Nachspielen einer Registrierung den Vertrag nicht lesen, der den Beweis
// prueft, sagt das nichts ueber den Block. Er gilt nicht (keine Pruefung
// entfaellt), zaehlt aber nur als Stoerung der eigenen Datenbank und wird
// angenommen, sobald der Vertrag wieder lesbar ist. Ein falscher Beweis und
// ein kaputter Vertragscode zaehlen sofort.
func TestNachspielen_VertragNichtLesbarIstKeinUrteil_RealDB(t *testing.T) {
	zurueck := _setVertragForTest(&vertragKonfig{version: vertragVersionV7})
	defer zurueck()
	v8DBLeeren(t)
	cs := testKnoten(t, "unused-vertrag-nicht-lesbar-test.json")
	evm, err := NewEVMEngine(cs)
	if err != nil {
		t.Fatal(err)
	}
	EnsureContractsDeployed(evm, cs, "0x00000000000000000000000000000000000d0e01")
	sql := func(t *testing.T, befehl string, args ...any) {
		t.Helper()
		if _, err := cs.db.Exec(befehl, args...); err != nil {
			t.Fatal(err)
		}
	}
	bio := strings.ToLower(BIO_VERIFIER_ADDR)
	wallet := distTestAddr(324)
	tx := Transaction{Type: "register_human", Wallet: wallet}
	tx.Nullifier = bioBeweisFuerTx(t, &tx)
	falsch := tx
	falsch.ProofA = []string{tx.ProofA[0], tx.ProofA[0]}

	for _, fall := range []struct {
		name     string
		tx       Transaction
		stoeren  func(t *testing.T) func()
		stoerung int64 // zaehlt als Stoerung der eigenen Datenbank
	}{
		{"Tabelle nicht lesbar", tx, func(t *testing.T) func() {
			sql(t, `ALTER TABLE evm_contracts RENAME TO evm_contracts_weg`)
			return func() { sql(t, `ALTER TABLE evm_contracts_weg RENAME TO evm_contracts`) }
		}, 1},
		{"Speicher nicht lesbar", tx, func(t *testing.T) func() {
			sql(t, `ALTER TABLE evm_storage RENAME TO evm_storage_weg`)
			return func() { sql(t, `ALTER TABLE evm_storage_weg RENAME TO evm_storage`) }
		}, 1},
		{"Frist abgelaufen", tx, func(t *testing.T) func() {
			sperre, err := cs.db.Begin()
			if err != nil {
				t.Fatal(err)
			}
			if _, err := sperre.Exec(`LOCK TABLE evm_contracts IN ACCESS EXCLUSIVE MODE`); err != nil {
				t.Fatal(err)
			}
			return func() { sperre.Rollback() }
		}, 1},
		{"Vertragscode kaputt", tx, func(t *testing.T) func() {
			var code string
			if err := cs.db.QueryRow(`SELECT bytecode FROM evm_contracts WHERE lower(address) = $1`, bio).Scan(&code); err != nil {
				t.Fatal(err)
			}
			sql(t, `UPDATE evm_contracts SET bytecode = 'kaputt' WHERE lower(address) = $1`, bio)
			return func() { sql(t, `UPDATE evm_contracts SET bytecode = $2 WHERE lower(address) = $1`, bio, code) }
		}, 0},
		{"Beweis falsch", falsch, func(*testing.T) func() { return func() {} }, 0},
	} {
		t.Run(fall.name, func(t *testing.T) {
			dag := nachspielDAG(cs)
			dag.evm = evm
			block := &Block{Height: 1, Hash: "vertrag-nicht-lesbar", Transactions: []Transaction{fall.tx}}
			beheben := fall.stoeren(t)
			ok := dag.replayTransactions(block, false)
			beheben()
			if ok || cs.IsHuman(wallet) || nullifierBelegt(t, cs, tx.Nullifier) {
				t.Fatal("Registrierung ohne gepruefte Beweise nachgespielt")
			}
			sperreFrei(t, cs)
			dag.replayMauer.mu.Lock()
			folgen := dag.replayMauer.folgen[block.Hash]
			dag.replayMauer.mu.Unlock()
			if eigene := dag.replayMauer.eigeneStoerungen.Load(); eigene != fall.stoerung || folgen != int(1-fall.stoerung) {
				t.Fatalf("Mauer zaehlt %d eigene Stoerungen und %d Abweisungen gegen den Block, erwartet %d und %d",
					eigene, folgen, fall.stoerung, 1-fall.stoerung)
			}
		})
	}

	dag := nachspielDAG(cs)
	dag.evm = evm
	if !dag.replayTransactions(&Block{Height: 1, Hash: "vertrag-lesbar", Transactions: []Transaction{tx}}, false) || !cs.IsHuman(wallet) {
		t.Fatal("derselbe Block gilt nicht, obwohl der Vertrag wieder lesbar ist")
	}
}

// Ein Block mit einer gueltigen und einer falschen Registrierung gilt nicht.
// Die gueltige hat ihren Nullifier da schon beansprucht; er ist danach wieder
// frei, im Speicher wie in der Datenbank. Sonst wiese dieser Knoten jeden
// spaeteren Block mit derselben Registrierung ab, den die anderen annehmen.
func TestNachspielen_AbgewiesenerBlockGibtDenNullifierFrei_RealDB(t *testing.T) {
	zurueck := _setVertragForTest(&vertragKonfig{version: vertragVersionV7})
	defer zurueck()
	v8DBLeeren(t)
	cs := testKnoten(t, "unused-nullifier-frei-test.json")
	evm, err := NewEVMEngine(cs)
	if err != nil {
		t.Fatal(err)
	}
	EnsureContractsDeployed(evm, cs, "0x00000000000000000000000000000000000d0e01")
	gut := Transaction{Type: "register_human", Wallet: distTestAddr(325)}
	gut.Nullifier = bioBeweisFuerTx(t, &gut)
	falsch := Transaction{Type: "register_human", Wallet: distTestAddr(326)}
	bioBeweisFuerTx(t, &falsch)
	falsch.Nullifier = "4711" // ein anderer als im Beweis: Er passt nicht mehr
	falsch.PubSignals[1] = falsch.Nullifier

	dag := nachspielDAG(cs)
	dag.evm = evm
	if dag.replayTransactions(&Block{Height: 1, Hash: "gut-und-falsch", Transactions: []Transaction{gut, falsch}}, false) {
		t.Fatal("Block mit falschem Beweis angenommen")
	}
	for _, tx := range []Transaction{gut, falsch} {
		if cs.IsHuman(tx.Wallet) || nullifierBelegt(t, cs, tx.Nullifier) {
			t.Fatalf("nach dem abgewiesenen Block bleibt etwas von %s stehen", tx.Wallet)
		}
	}
	sperreFrei(t, cs)
	if !dag.replayTransactions(&Block{Height: 1, Hash: "nur-gut", Transactions: []Transaction{gut}}, false) || !cs.IsHuman(gut.Wallet) {
		t.Fatal("die gueltige Registrierung gilt in einem spaeteren Block nicht mehr")
	}
	if !nullifierBelegt(t, cs, gut.Nullifier) {
		t.Fatal("der Nullifier ist nach der Registrierung frei")
	}
}
