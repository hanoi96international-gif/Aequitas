package keeper

import (
	"context"
	"strings"
	"testing"
	"time"
)

// Missbrauch (OFFEN Nr. 108, Ende zu Ende gegen Postgres): Derselbe Block,
// den das Netz fuehrt (vom Seed), scheitert dreimal hintereinander am
// Schreiben der gesammelten Konten, weil die Anweisung abgebrochen wird
// (57014, wie bei statement_timeout). Das ist eine Stoerung der eigenen
// Datenbank, nicht des Blocks: Er zaehlt nicht in die Replay-Mauer, und der
// Knoten heilt sich nicht. Vorher fuehrte der dritte Abbruch zur endgueltigen
// Heilung (Zustand aus dem Snapshot, Neustart).
func TestNachspielen_EigeneStoerungDreimalKeineHeilung_RealDB(t *testing.T) {
	truncateDistTestTables(t)
	cs := testKnoten(t, "unused-replay-mauer-eigene-test.json")
	if !cs.useDB {
		t.Fatal("expected a live PostgreSQL connection (cs.useDB == false) -- check DATABASE_URL")
	}
	geheilt := heilungMerken(t)
	sender, empfaenger := distTestAddr(361), distTestAddr(362)
	cs.mu.Lock()
	for adresse, stand := range map[string]float64{sender: 100, empfaenger: 5} {
		if err := cs.saveAccountToDB(&AccountState{Address: adresse, Balance: NewDecimal(stand)}); err != nil {
			cs.mu.Unlock()
			t.Fatal(err)
		}
	}
	cs.mu.Unlock()
	if err := cs.setConfigValueDB("last_ubi_at", "1234"); err != nil {
		t.Fatal(err)
	}
	dag := nachspielDAG(cs)
	block := &Block{Height: 1, Hash: "replay-mauer-eigene-1", Proposer: distTestAddr(363), StateRoot: "behauptet", FromSync: true,
		Transactions: []Transaction{{Type: "transfer", Wallet: sender, To: empfaenger, Amount: 10}}}
	if belegt, _ := dag.mauerBelegt(block); !belegt {
		t.Fatal("Testaufbau: der Block gilt nicht als belegt -- dann prueft der Test die Heilung nicht")
	}
	code, _ := neustartMerken(t, cs)

	for versuch := 1; versuch <= replayMauerSchwelle; versuch++ {
		// Nach einem Fehlschlag stellt das Nachspielen den Block eine Weile
		// zurueck (nachspielZurueckgestellt). Der Test laesst diese Wartezeit
		// verstreichen, indem er den Eintrag loescht.
		dag.replayedMu.Lock()
		delete(dag.replayFailures, block.Hash)
		dag.replayedMu.Unlock()
		ctx, abbrechen := context.WithTimeout(context.Background(), 30*time.Second)
		fremd, err := cs.db.BeginTx(ctx, nil)
		if err != nil {
			abbrechen()
			t.Fatal(err)
		}
		if _, err := fremd.Exec(`SELECT 1 FROM chain_accounts WHERE address = $1 FOR UPDATE`, empfaenger); err != nil {
			fremd.Rollback()
			abbrechen()
			t.Fatal(err)
		}
		var fremdPID int
		if err := fremd.QueryRow(`SELECT pg_backend_pid()`).Scan(&fremdPID); err != nil {
			fremd.Rollback()
			abbrechen()
			t.Fatal(err)
		}
		ergebnis := make(chan bool, 1)
		go func() { ergebnis <- dag.replayTransactions(block, false) }()
		wartend := blockiertVon(t, cs, fremdPID)
		var anweisung string
		if err := cs.db.QueryRow(`SELECT query FROM pg_stat_activity WHERE pid = $1`, wartend).Scan(&anweisung); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(anweisung, "chain_accounts") {
			t.Fatalf("Testaufbau (Versuch %d): das Nachspielen wartet bei %q, nicht beim Schreiben der Konten", versuch, anweisung)
		}
		anweisungAbbrechen(t, cs, wartend)
		if err := fremd.Rollback(); err != nil {
			t.Fatal(err)
		}
		var nachgespielt bool
		select {
		case nachgespielt = <-ergebnis:
		case <-time.After(30 * time.Second):
			t.Fatalf("Nachspielen (Versuch %d) nach 30 s nicht fertig", versuch)
		}
		abbrechen()
		if nachgespielt {
			t.Fatalf("Versuch %d: Block nachgespielt, obwohl das Schreiben abgebrochen wurde", versuch)
		}
		if *code != -1 {
			t.Fatalf("Versuch %d: Neustart (Code %d), obwohl das Zurueckrollen gelingen kann", versuch, *code)
		}
		sperreFrei(t, cs)
	}

	select {
	case g := <-geheilt:
		t.Fatalf("Heilung nach %d Stoerungen der eigenen Datenbank: %s", replayMauerSchwelle, g)
	case <-time.After(500 * time.Millisecond):
	}
	dag.replayMauer.mu.Lock()
	folgen := dag.replayMauer.folgen[block.Hash]
	dag.replayMauer.mu.Unlock()
	if folgen != 0 {
		t.Errorf("folgen = %d, erwartet 0: die Stoerungen zaehlten in die Mauer", folgen)
	}
	if e := dag.replayMauer.eigeneStoerungen.Load(); e != int64(replayMauerSchwelle) {
		t.Errorf("eigeneStoerungen = %d, erwartet %d", e, replayMauerSchwelle)
	}
	kontoInDB(t, cs, sender, 100)
	kontoInDB(t, cs, empfaenger, 5)
}
