package keeper

// Tests zu docs/OFFEN.md, Zeile 106 (Teil 1): Ein Lesefehler bei chain_config
// ist kein fehlender Schluessel. Vorher sicherten runAtomicWithOutbox,
// runAtomicDistributionWithOutbox und das Nachspielen nach einem Lesefehler
// "Schluessel fehlt", und der Ruecklauf eines gescheiterten Vorgangs loeschte
// last_ubi_at, obwohl es den Schluessel gab.

import (
	"context"
	"errors"
	"sync"
	"testing"
)

// configDB liest key mit getConfigValueExistsDB; ein Lesefehler beendet den
// Test.
func configDB(t *testing.T, cs *ChainState, key string) (string, bool) {
	t.Helper()
	v, ok, err := cs.getConfigValueExistsDB(key)
	if err != nil {
		t.Fatalf("chain_config %q nicht lesbar: %v", key, err)
	}
	return v, ok
}

// schnappschuss ist snapshotForRollback; ein Fehler beendet den Test.
func schnappschuss(t *testing.T, cs *ChainState, addrs []string, full bool) *blockRollbackSnapshot {
	t.Helper()
	snap, err := cs.snapshotForRollback(addrs, full)
	if err != nil {
		t.Fatalf("snapshotForRollback: %v", err)
	}
	return snap
}

// bestandteile ist StateRootComponentBreakdown; ein Fehler beendet den Test.
func bestandteile(t *testing.T, cs *ChainState) StateRootComponents {
	t.Helper()
	b, err := cs.StateRootComponentBreakdown()
	if err != nil {
		t.Fatalf("StateRootComponentBreakdown: %v", err)
	}
	return b
}

// chainConfigWeg benennt chain_config um. Jedes Lesen der Tabelle scheitert
// dann mit einem Fehler, der kein sql.ErrNoRows ist. zurueck benennt sie
// zurueck (einmal; der Test tut es auch am Ende). Die Sperrfrist laesst den
// Test scheitern statt haengen, falls eine offene Transaktion die Tabelle
// haelt.
func chainConfigWeg(t *testing.T, cs *ChainState) (zurueck func()) {
	t.Helper()
	umbenennen := func(von, nach string) error {
		tx, err := cs.db.Begin()
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if _, err := tx.Exec(`SET LOCAL lock_timeout = '5s'`); err != nil {
			return err
		}
		if _, err := tx.Exec(`ALTER TABLE ` + von + ` RENAME TO ` + nach); err != nil {
			return err
		}
		return tx.Commit()
	}
	if err := umbenennen("chain_config", "chain_config_weg"); err != nil {
		t.Fatalf("Testaufbau: chain_config umbenennen: %v", err)
	}
	var einmal sync.Once
	zurueck = func() {
		einmal.Do(func() {
			if err := umbenennen("chain_config_weg", "chain_config"); err != nil {
				t.Errorf("chain_config zurueckbenennen: %v", err)
			}
		})
	}
	t.Cleanup(zurueck)
	return zurueck
}

// Ein Lesefehler kommt als Fehler zurueck, nie als "Schluessel fehlt": bei
// getConfigValueExistsDB, getConfigValueExists, snapshotForRollback und
// speicherKorbMarkeLesen. Eine fehlende Zeile bleibt "fehlt", ohne Fehler.
func TestConfigLesen_LesefehlerIstKeinFehlenderSchluessel_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	if err := cs.setConfigValueDB("last_ubi_at", "1234"); err != nil {
		t.Fatal(err)
	}
	if err := cs.setConfigValueDB(speicherKorbMarke, "7"); err != nil {
		t.Fatal(err)
	}
	zurueck := chainConfigWeg(t, cs)

	if v, ok, err := cs.getConfigValueExistsDB("last_ubi_at"); err == nil {
		t.Errorf("getConfigValueExistsDB ohne Fehler: %q, vorhanden %v", v, ok)
	}
	cs.mu.Lock()
	v, ok, err := cs.getConfigValueExists("last_ubi_at")
	cs.mu.Unlock()
	if err == nil {
		t.Errorf("getConfigValueExists ohne Fehler: %q, vorhanden %v", v, ok)
	}
	if snap, err := cs.snapshotForRollback(nil, false); err == nil || snap != nil {
		t.Errorf("snapshotForRollback: Schnappschuss %v, Fehler %v; erwartet keinen Schnappschuss und einen Fehler", snap != nil, err)
	}
	if n, da, err := cs.speicherKorbMarkeLesen(); err == nil {
		t.Errorf("speicherKorbMarkeLesen ohne Fehler: %d, vorhanden %v", n, da)
	}

	zurueck()
	if v, ok := configDB(t, cs, "last_ubi_at"); !ok || v != "1234" {
		t.Errorf("last_ubi_at: %q, vorhanden %v", v, ok)
	}
	if v, ok := configDB(t, cs, "gibt-es-nicht"); ok || v != "" {
		t.Errorf("fehlender Schluessel: %q, vorhanden %v", v, ok)
	}
	if n, da, err := cs.speicherKorbMarkeLesen(); err != nil || !da || n != 7 {
		t.Errorf("speicherKorbMarkeLesen: %d, vorhanden %v, Fehler %v", n, da, err)
	}
}

// Missbrauch (Lesefehler, danach ein Vorgang, der zurueckrollt): Die Sicherung
// vor dem Vorgang scheitert. Vorher lief der Vorgang trotzdem, mit "fehlt"
// gesichert; hier wird die Tabelle in fn wieder lesbar, fn scheitert, und der
// Ruecklauf loeschte last_ubi_at ueber den Pool. Jetzt beginnt der Vorgang
// nicht, und last_ubi_at bleibt.
func TestRunAtomic_LesefehlerLoeschtKeinenSchluessel_RealDB(t *testing.T) {
	faelle := []struct {
		name string
		lauf func(cs *ChainState, fn func()) error
	}{
		{"runAtomicWithOutbox", func(cs *ChainState, fn func()) error {
			return cs.runAtomicWithOutbox(nil, false, func(context.Context) (Transaction, error) {
				fn()
				return Transaction{}, errors.New("Vorgang scheitert absichtlich")
			})
		}},
		{"runAtomicDistributionWithOutbox", func(cs *ChainState, fn func()) error {
			return cs.runAtomicDistributionWithOutbox(func(context.Context) ([]Transaction, error) {
				fn()
				return nil, errors.New("Verteilung scheitert absichtlich")
			})
		}},
	}
	for _, f := range faelle {
		t.Run(f.name, func(t *testing.T) {
			cs := newConcurrentTransferTestState(t)
			if err := cs.setConfigValueDB("last_ubi_at", "1234"); err != nil {
				t.Fatal(err)
			}
			code, _ := neustartMerken(t, cs)
			zurueck := chainConfigWeg(t, cs)
			aufgerufen := false
			err := f.lauf(cs, func() {
				aufgerufen = true
				zurueck() // wieder lesbar, bevor der Vorgang zurueckrollt
			})
			zurueck()
			if err == nil {
				t.Error("kein Fehler, obwohl die Sicherung scheiterte")
			}
			if aufgerufen {
				t.Error("der Vorgang lief, obwohl die Sicherung scheiterte")
			}
			if v, ok := configDB(t, cs, "last_ubi_at"); !ok || v != "1234" {
				t.Errorf("last_ubi_at danach: %q, vorhanden %v; erwartet \"1234\"", v, ok)
			}
			if *code != -1 {
				t.Errorf("Neustart mit Code %d", *code)
			}
		})
	}
}

// Missbrauch (Nachspielen eines Peer-Blocks): Die Sicherung der Schluessel
// scheitert. Der Block gilt als abgewiesen, wie bei einem gescheiterten
// Begin, ohne Neustart; Speicher, Konten und last_ubi_at stehen wie vorher.
func TestNachspielen_LesefehlerWeistBlockAb_RealDB(t *testing.T) {
	truncateDistTestTables(t)
	cs := testKnoten(t, "unused-config-lesefehler-test.json")
	if !cs.useDB {
		t.Fatal("expected a live PostgreSQL connection (cs.useDB == false) -- check DATABASE_URL")
	}
	sender, empfaenger := distTestAddr(331), distTestAddr(332)
	cs.mu.Lock()
	if err := cs.saveAccountToDB(&AccountState{Address: sender, Balance: NewDecimal(100)}); err != nil {
		cs.mu.Unlock()
		t.Fatal(err)
	}
	cs.mu.Unlock()
	if err := cs.setConfigValueDB("last_ubi_at", "1234"); err != nil {
		t.Fatal(err)
	}
	dag := nachspielDAG(cs)
	block := &Block{Height: 1, Hash: "config-lesefehler-1",
		Transactions: []Transaction{{Type: "transfer", Wallet: sender, To: empfaenger, Amount: 10}}}
	code, _ := neustartMerken(t, cs)
	zurueck := chainConfigWeg(t, cs)

	nachgespielt := dag.replayTransactions(block, false)
	zurueck()
	if nachgespielt {
		t.Error("Block nachgespielt, obwohl die Sicherung der StateRoot-Schluessel scheiterte")
	}
	if *code != -1 {
		t.Errorf("Neustart mit Code %d", *code)
	}
	sperreFrei(t, cs)
	if e := acct(cs, empfaenger); e != nil {
		t.Errorf("Empfaenger im Speicher (%v)", e.Balance.Float())
	}
	if s := acct(cs, sender); s != nil && s.Balance.Float() != 100 {
		t.Errorf("Sender im Speicher mit %v", s.Balance.Float())
	}
	kontoInDB(t, cs, sender, 100)
	kontoNichtInDB(t, cs, empfaenger)
	if v, ok := configDB(t, cs, "last_ubi_at"); !ok || v != "1234" {
		t.Errorf("last_ubi_at danach: %q, vorhanden %v; erwartet \"1234\"", v, ok)
	}
}
