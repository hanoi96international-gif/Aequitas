package keeper

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// OFFEN Nr. 167: Nach einem Resync ohne Checkpoint-Block steht max_block_height
// auf 0, die alten Bloecke liegen aber noch in chain_blocks. Der naechste Start
// las dann alle in den Speicher statt nur der letzten startupLoadWindow.

// ladefensterBloecke legt je Hoehe einen Block in chain_blocks ab.
func ladefensterBloecke(t *testing.T, cs *ChainState, hoehen ...int64) {
	t.Helper()
	t.Cleanup(func() {
		if _, err := cs.db.Exec(`DELETE FROM chain_blocks WHERE hash LIKE 'ladefenster-%'`); err != nil {
			t.Error(err)
		}
	})
	for _, h := range hoehen {
		b := &Block{Hash: fmt.Sprintf("ladefenster-%d", h), Height: h, ParentHashes: []string{fmt.Sprintf("ladefenster-%d", h-1)}, Proposer: "0xtest", Timestamp: time.Now().Unix()}
		if err := cs.SaveBlockToDB(b, true); err != nil {
			t.Fatal(err)
		}
	}
}

// Das echte NewBlockchain in einem eigenen Prozess.
func TestNewBlockchain_LadefensterNachResync_RealDB(t *testing.T) {
	const kind = "LADEFENSTER_KIND"
	if os.Getenv(kind) == "1" {
		dag := NewBlockchain("ladefenster-kind", NewChainState("unused-ladefenster-kind.json"))
		fmt.Printf("KIND Hoehe %d\n", dag.Height())
		os.Stdout.Sync()
		os.Exit(0)
	}
	const oben = int64(900_005_000)
	unten := oben - startupLoadWindow
	cs, _ := finalitaetTestAufbau(t, "", "", "")
	ladefensterBloecke(t, cs, 5, 900_000_000, unten-1, unten, oben)
	for _, f := range []struct {
		hoehe    string
		erwartet int
	}{
		{"0", 2},
		{"", 2},
		// Der Knoten laeuft die Kette nach dem Resync gerade von unten ab.
		{"900000001", 2},
		{fmt.Sprint(oben), 2},
		{fmt.Sprint(oben + 1), 1},
	} {
		if f.hoehe != "" {
			if err := cs.setConfigValueDB("max_block_height", f.hoehe); err != nil {
				t.Fatal(err)
			}
		} else if _, err := cs.db.Exec(`DELETE FROM chain_config WHERE key = 'max_block_height'`); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(os.Args[0], "-test.run=^TestNewBlockchain_LadefensterNachResync_RealDB$")
		cmd.Env = append(os.Environ(), kind+"=1")
		aus, err := cmd.CombinedOutput()
		if err != nil || !strings.Contains(string(aus), "KIND Hoehe 90000500") ||
			!strings.Contains(string(aus), fmt.Sprintf("Restored %d durable block(s)", f.erwartet)) {
			t.Errorf("max_block_height %q: %v, erwartet %d geladene Bloecke\n%s", f.hoehe, err, f.erwartet, aus)
		}
	}
}

// Ist eine der beiden Hoehen nicht zu lesen, ist das ein Fehler, nie die andere
// Hoehe allein, und zwar begrenzt.
func TestLadefensterHoehe_NichtLesbar_RealDB(t *testing.T) {
	cs, _ := finalitaetTestAufbau(t, "5000", "", "")
	if err := cs.setConfigValueDB("max_block_height", "kaputt"); err != nil {
		t.Fatal(err)
	}
	if h, err := cs.ladefensterHoehe(context.Background()); err == nil {
		t.Errorf("max_block_height unlesbar: Hoehe %d ohne Fehler", h)
	}
	if err := cs.setConfigValueDB("max_block_height", "5000"); err != nil {
		t.Fatal(err)
	}
	// Beide Tabellen sind gesperrt, chain_config nur die ersten drei Sekunden:
	// Die Frist gilt fuer beide Abfragen zusammen, nicht fuer jede neu.
	sperren := map[string]*sql.Tx{"chain_config": nil, "chain_blocks": nil}
	for tabelle := range sperren {
		tx, err := cs.db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		if _, err := tx.Exec(`LOCK TABLE ` + tabelle + ` IN ACCESS EXCLUSIVE MODE`); err != nil {
			t.Fatal(err)
		}
		sperren[tabelle] = tx
	}
	gesperrt := innerhalb(t, "chain_blocks gesperrt", kontoAnsichtFrist-time.Second, kontoAnsichtFrist+2*time.Second, func() {
		if h, err := cs.ladefensterHoehe(context.Background()); err == nil {
			t.Errorf("chain_blocks gesperrt: Hoehe %d ohne Fehler", h)
		}
	})
	time.Sleep(3 * time.Second)
	if err := sperren["chain_config"].Rollback(); err != nil {
		t.Fatal(err)
	}
	<-gesperrt
	if err := sperren["chain_blocks"].Rollback(); err != nil {
		t.Fatal(err)
	}
	if _, err := cs.db.Exec(`ALTER TABLE chain_blocks RENAME TO chain_blocks_weg`); err != nil {
		t.Fatal(err)
	}
	h, err := cs.ladefensterHoehe(context.Background())
	if _, zurueck := cs.db.Exec(`ALTER TABLE chain_blocks_weg RENAME TO chain_blocks`); zurueck != nil {
		t.Fatal(zurueck)
	}
	if err == nil || !strings.Contains(err.Error(), "chain_blocks") {
		t.Errorf("chain_blocks unlesbar: Hoehe %d, Fehler %v", h, err)
	}
	freigeben := vollerPool(t, cs)
	<-innerhalb(t, "voller Pool", kontoAnsichtFrist-time.Second, kontoAnsichtFrist+3*time.Second, func() {
		if h, err := cs.ladefensterHoehe(context.Background()); err == nil {
			t.Errorf("voller Pool: Hoehe %d ohne Fehler", h)
		}
	})
	freigeben()
}
