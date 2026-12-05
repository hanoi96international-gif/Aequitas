package keeper

import (
	"database/sql"
	"database/sql/driver"
	"sync"
	"testing"
	"time"
)

// Missbrauchstest zu penaltyMu (Pruefung von #733, Hinweis 3): Paniert das
// Laden des Sperren-Zwischenspeichers, wird penaltyMu trotzdem frei. Vorher
// blieb die Sperre liegen, und der naechste IsValidatorSuspended -- beim
// Pruefen eines Peer-Blocks unter dag.mu -- wartete fuer immer auf sie.

// panikTreiber: ein database/sql-Treiber, dessen Abfragen panieren.
type panikTreiber struct{}
type panikVerbindung struct{}

func (panikTreiber) Open(string) (driver.Conn, error) { return panikVerbindung{}, nil }
func (panikVerbindung) Prepare(string) (driver.Stmt, error) {
	panic("panikTreiber: Abfrage paniert")
}
func (panikVerbindung) Close() error              { return nil }
func (panikVerbindung) Begin() (driver.Tx, error) { panic("panikTreiber: Begin paniert") }

var panikTreiberEinmal sync.Once

func panikDB(t *testing.T) *sql.DB {
	t.Helper()
	panikTreiberEinmal.Do(func() { sql.Register("aeq_panik_treiber", panikTreiber{}) })
	db, err := sql.Open("aeq_panik_treiber", "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestIsValidatorSuspended_PanikBeimLadenGibtSperreFrei(t *testing.T) {
	cs := &ChainState{db: panikDB(t)}

	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("das Laden hat nicht paniert -- der Test prueft dann nichts")
			}
		}()
		cs.IsValidatorSuspended("0xabc", 0)
	}()

	if !cs.penaltyMu.TryLock() {
		t.Fatal("penaltyMu ist nach der Panik noch gehalten")
	}
	cs.penaltyMu.Unlock()

	// Der naechste Aufruf kehrt zurueck. Der Zwischenspeicher gilt als
	// geladen (wie nach einem Abfragefehler), also ohne neue Abfrage.
	fertig := make(chan bool, 1)
	go func() {
		gesperrt, _ := cs.IsValidatorSuspended("0xabc", 0)
		fertig <- gesperrt
	}()
	select {
	case gesperrt := <-fertig:
		if gesperrt {
			t.Fatal("ohne Eintrag gesperrt")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("IsValidatorSuspended haengt nach einer Panik beim Laden")
	}
}
