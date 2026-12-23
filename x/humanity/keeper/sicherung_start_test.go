package keeper

import (
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/lib/pq"
)

// Eine Sicherung (pg_dump) haelt alle Tabellen mit ACCESS SHARE, bis sie fertig
// ist. Der Start des Knotens darf auf sie nicht warten: Jede Anweisung, die die
// staerkste Sperre braucht, wartete sonst bis zur Frist von fuenf Sekunden und
// hielt solange alle anderen Abfragen auf die Tabelle auf.
func TestStart_WaehrendEinerSicherung_RealDB(t *testing.T) {
	const kind, fertig = "SICHERUNG_KIND", "KIND GESTARTET"
	if os.Getenv(kind) == "1" {
		dag := NewBlockchain("sicherung-kind", NewChainState("unused-sicherung-kind.json"))
		fmt.Printf("%s Hoehe %d\n", fertig, dag.Height())
		os.Stdout.Sync()
		os.Exit(0)
	}
	cs, _ := finalitaetTestAufbau(t, "5000", "", "")
	starte := func(name string) {
		cmd := exec.Command(os.Args[0], "-test.run=^TestStart_WaehrendEinerSicherung_RealDB$")
		cmd.Env = append(os.Environ(), kind+"=1")
		if aus, err := cmd.CombinedOutput(); err != nil || !strings.Contains(string(aus), fertig+" Hoehe 5000") {
			t.Errorf("Start %s: %v\n%s", name, err, aus)
		}
	}
	// Der erste Start legt an, was in dieser Datenbank noch fehlt.
	starte("ohne Sicherung")

	sicherung, err := cs.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer sicherung.Rollback()
	var tabellen []string
	if err := sicherung.QueryRow(`SELECT array_agg(tablename) FROM pg_tables WHERE schemaname = current_schema()`).Scan(pq.Array(&tabellen)); err != nil || len(tabellen) < 30 {
		t.Fatalf("%d Tabellen: %v", len(tabellen), err)
	}
	for _, name := range tabellen {
		if _, err := sicherung.Exec(`LOCK TABLE ` + pq.QuoteIdentifier(name) + ` IN ACCESS SHARE MODE`); err != nil {
			t.Fatal(err)
		}
	}
	// Wer auf die staerkste Sperre wartet, steht in pg_locks, bis er sie hat
	// oder nach fuenf Sekunden aufgibt.
	ende, wartend := make(chan struct{}), make(chan []string)
	go func() {
		gesehen := map[string]bool{}
		for {
			var q []string
			if err := cs.db.QueryRow(`SELECT COALESCE(array_agg(a.query), '{}') FROM pg_locks l JOIN pg_stat_activity a USING (pid)
				WHERE NOT l.granted AND l.mode = 'AccessExclusiveLock' AND a.datname = current_database()`).Scan(pq.Array(&q)); err != nil {
				q = []string{err.Error()}
			}
			for _, s := range q {
				gesehen[s] = true
			}
			select {
			case <-ende:
				var alle []string
				for s := range gesehen {
					alle = append(alle, s)
				}
				sort.Strings(alle)
				wartend <- alle
				return
			case <-time.After(20 * time.Millisecond):
			}
		}
	}()
	starte("waehrend der Sicherung")
	close(ende)
	if alle := <-wartend; len(alle) > 0 {
		t.Errorf("%d Anweisungen warten beim Start auf die Sicherung:\n%s", len(alle), strings.Join(alle, "\n"))
	}
}
