package keeper

import (
	"database/sql"
	"database/sql/driver"
	"errors"
	"sync"
	"testing"
	"time"
)

// OFFEN Nr. 105, Teil 3: fertig (transaktionMitVerbindungsfrist) laeuft als
// defer, auch wenn der Aufrufer paniert, unter cs.mu.RLock und seinen
// Shard-Sperren. Paniert der Treiber mitten im Commit, schliesst database/sql
// die Transaktion nie ab, und conn.Close kaeme nie zurueck.

// commitPanikTreiber: ein Treiber fuer database/sql ohne Datenbank, dessen
// Commit paniert.
type commitPanikTreiber struct{}
type commitPanikVerbindung struct{}
type commitPanikTx struct{}

func (commitPanikTreiber) Open(string) (driver.Conn, error) { return commitPanikVerbindung{}, nil }
func (commitPanikVerbindung) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("commitPanikTreiber: keine Anweisungen")
}
func (commitPanikVerbindung) Close() error              { return nil }
func (commitPanikVerbindung) Begin() (driver.Tx, error) { return commitPanikTx{}, nil }
func (commitPanikTx) Commit() error                     { panic("Panik im Commit des Treibers (Test)") }
func (commitPanikTx) Rollback() error                   { return nil }

var commitPanikTreiberEinmal sync.Once

// MISSBRAUCH (Panik im Treiber beim Commit): fertig kehrt nach hoechstens
// verbindungZurueckFrist zurueck, statt fuer immer auf conn.Close zu warten.
// Gegenprobe: Bei einer offenen Transaktion rollt fertig zurueck und gibt die
// Verbindung sofort zurueck.
func TestTransaktionMitVerbindungsfrist_PanikImCommitHaengtNicht(t *testing.T) {
	commitPanikTreiberEinmal.Do(func() { sql.Register("aequitas-test-commit-panik", commitPanikTreiber{}) })
	db, err := sql.Open("aequitas-test-commit-panik", "")
	if err != nil {
		t.Fatal(err)
	}
	cs := &ChainState{db: db}

	_, fertig, err := cs.transaktionMitVerbindungsfrist(time.Second)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	fertig()
	if d := time.Since(start); d >= verbindungZurueckFrist/2 {
		t.Fatalf("fertig bei offener Transaktion erst nach %v zurueck", d)
	}

	tx, fertig, err := cs.transaktionMitVerbindungsfrist(time.Second)
	if err != nil {
		t.Fatal(err)
	}
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("Testaufbau: der Commit panierte nicht")
			}
		}()
		_ = tx.Commit()
	}()
	fertigInnerhalb(t, "fertig nach einer Panik im Commit", verbindungZurueckFrist+5*time.Second, fertig)
}
