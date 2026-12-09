package keeper

import (
	"fmt"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// transferConcurrent und transferConcurrentWALGesperrt (ueber
// transferConcurrentWAL) halten cs.mu nur zum Lesen und die Shard-Sperren
// ihrer Adressen. Sie aendern kein Konto, das in cs.accounts steht: Sie setzen
// eine geaenderte Kopie mit SetLocked ein (siehe das Feld accounts in
// state.go). Ein Leser unter cs.mu.RLock ohne Shard-Sperre
// (readAccount, GetBalance) liest neben ihnen deshalb immer ein ganzes Konto,
// das alte oder das neue.
//
// Die Tests "...LaesstAltesKontoStehen" pruefen das ohne -race: Nach dem
// Schnellpfad hat das Konto, das vorher in cs.accounts stand, noch seinen
// alten Inhalt, und cs.accounts fuehrt ein anderes mit dem neuen Stand. Die
// Tests "...LeserNeben..." lassen Leser neben den Schnellpfaden laufen. Unter
// `go test -race` mit Datenbank zeigen sie einen Datenwettlauf, wenn ein
// Schnellpfad ein Konto an Ort und Stelle aendert (CI: Job race, Schritt mit
// Datenbank).

// kontoStand: ein Zeiger aus cs.accounts und eine Kopie seines Inhalts.
type kontoStand struct {
	zeiger *AccountState
	inhalt AccountState
}

// kontoStandVon liest das Konto von addr unter cs.mu.RLock und seiner
// Shard-Sperre.
func kontoStandVon(t *testing.T, cs *ChainState, addr string) kontoStand {
	t.Helper()
	cs.mu.RLock()
	defer cs.mu.RUnlock()
	unlock := cs.accounts.LockAddrs(addr)
	defer unlock()
	acc, ok := cs.accounts.GetLocked(addr)
	if !ok {
		t.Fatalf("Konto %s steht nicht in cs.accounts", addr)
	}
	return kontoStand{zeiger: acc, inhalt: *acc}
}

// altesKontoUnveraendert prueft, dass das Konto, das vorher fuer addr in
// cs.accounts stand, seinen Inhalt behalten hat und dass cs.accounts jetzt
// ein anderes fuehrt. Gibt den Inhalt des neuen zurueck.
func altesKontoUnveraendert(t *testing.T, cs *ChainState, addr string, vorher kontoStand) AccountState {
	t.Helper()
	jetzt := kontoStandVon(t, cs, addr)
	if *vorher.zeiger != vorher.inhalt {
		t.Errorf("%s: das Konto, das vorher in cs.accounts stand, wurde an Ort und Stelle geaendert:\nvorher  %+v\nnachher %+v", addr, vorher.inhalt, *vorher.zeiger)
	}
	if jetzt.zeiger == vorher.zeiger {
		t.Errorf("%s: cs.accounts fuehrt nach dem Schnellpfad dasselbe Konto wie vorher", addr)
	}
	return jetzt.inhalt
}

func TestKontoVeroeffentlichung_UeberweisungLaesstAltesKontoStehen_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	from, to := distTestAddr(0x4301), distTestAddr(0x4302)
	seedConcurrentTestAccount(t, cs, from, 100, time.Now().Unix())
	seedConcurrentTestAccount(t, cs, to, 0, time.Now().Unix())
	vorFrom, vorTo := kontoStandVon(t, cs, from), kontoStandVon(t, cs, to)

	_, _, applied, err := cs.transferConcurrent(from, to, 30, Transaction{Type: "transfer", Wallet: from, To: to, Amount: 30, TxHash: "0xveroeff4301"})
	if !applied || err != nil {
		t.Fatalf("Vorbedingung: der Schnellpfad lief nicht (applied=%v, err=%v)", applied, err)
	}
	neuFrom := altesKontoUnveraendert(t, cs, from, vorFrom)
	neuTo := altesKontoUnveraendert(t, cs, to, vorTo)
	if neuFrom.Balance.Float() != nachGebuehr(100, 30) || neuTo.Balance.Float() != 30 {
		t.Errorf("neue Kontostaende %v und %v, erwartet %v und 30", neuFrom.Balance.Float(), neuTo.Balance.Float(), nachGebuehr(100, 30))
	}
	summenWieNeuBerechnet(t, cs)
}

func TestKontoVeroeffentlichung_WALUeberweisungLaesstAltesKontoStehen_RealDB(t *testing.T) {
	dir := t.TempDir()
	truncateDistTestTables(t)
	cs := walArbeiterAngehalten(t, func() *ChainState { return newWALTestState(t, filepath.Join(dir, "test.wal")) })
	from, to := distTestAddr(0x4330), distTestAddr(0x4331)
	seedConcurrentTestAccount(t, cs, from, 100, time.Now().Unix())
	seedConcurrentTestAccount(t, cs, to, 0, time.Now().Unix())
	vorFrom, vorTo := kontoStandVon(t, cs, from), kontoStandVon(t, cs, to)

	_, _, applied, err := cs.transferConcurrentWAL(from, to, 30, Transaction{Type: "transfer", Wallet: from, To: to, Amount: 30, TxHash: "0xveroeffwal4330"})
	if !applied || err != nil {
		t.Fatalf("Vorbedingung: der Schnellpfad lief nicht (applied=%v, err=%v)", applied, err)
	}
	neuFrom := altesKontoUnveraendert(t, cs, from, vorFrom)
	neuTo := altesKontoUnveraendert(t, cs, to, vorTo)
	if neuFrom.Balance.Float() != nachGebuehr(100, 30) || neuTo.Balance.Float() != 30 {
		t.Errorf("neue Kontostaende %v und %v, erwartet %v und 30", neuFrom.Balance.Float(), neuTo.Balance.Float(), nachGebuehr(100, 30))
	}
	if neuFrom.WALSeq == 0 || neuFrom.WALSeq != neuTo.WALSeq {
		t.Errorf("WALSeq der neuen Konten %d und %d, erwartet dieselbe Seq groesser 0", neuFrom.WALSeq, neuTo.WALSeq)
	}
	summenWieNeuBerechnet(t, cs)
	cs.FlushWALNow()
	if got := walPostgresSaldo(t, cs, from); got != nachGebuehr(100, 30) {
		t.Errorf("Postgres fuehrt %s nach dem Abgleich mit %v, erwartet %v", from, got, nachGebuehr(100, 30))
	}
}

// kontenLesen liest die Konten von addrs wie die Abfragen unter cs.mu.RLock
// ohne Shard-Sperre, bis stop geschlossen ist: readAccount mit einer Kopie
// des ganzen Kontos (jedes Feld wird gelesen) und GetBalance. Nach der ersten
// Runde wird bereit aufgerufen. Gibt die Zahl der Runden zurueck.
func kontenLesen(t *testing.T, cs *ChainState, addrs []string, stop <-chan struct{}, bereit func()) (runden int) {
	for {
		select {
		case <-stop:
			return runden
		default:
		}
		for _, addr := range addrs {
			cs.readAccount(addr, func(acc *AccountState) {
				kopie := *acc
				if kopie.Address != addr {
					t.Errorf("readAccount(%s) las das Konto %s", addr, kopie.Address)
				}
			})
			_ = cs.GetBalance(addr)
		}
		runden++
		if runden == 1 {
			bereit()
		}
	}
}

// leserStarten startet zwei Leser ueber addrs und wartet, bis jeder eine
// Runde gelesen hat. Die Rueckgabe beendet die Leser und meldet, wie viele
// Runden jeder las; am Ende des Tests beendet t.Cleanup sie in jedem Fall.
func leserStarten(t *testing.T, cs *ChainState, addrs []string) (beenden func() [2]int) {
	t.Helper()
	stop := make(chan struct{})
	var bereit, fertig sync.WaitGroup
	var runden [2]int
	for i := range runden {
		bereit.Add(1)
		fertig.Add(1)
		go func(i int) {
			defer fertig.Done()
			runden[i] = kontenLesen(t, cs, addrs, stop, bereit.Done)
		}(i)
	}
	var einmal sync.Once
	beenden = func() [2]int {
		einmal.Do(func() {
			close(stop)
			fertig.Wait()
		})
		return runden
	}
	t.Cleanup(func() { beenden() })
	bereit.Wait()
	return beenden
}

// leserNeben laesst zwei Leser ueber addrs laufen, waehrend schreiben laeuft,
// und prueft danach, dass jeder Leser gelesen hat.
func leserNeben(t *testing.T, cs *ChainState, addrs []string, schreiben func()) {
	t.Helper()
	beenden := leserStarten(t, cs, addrs)
	schreiben()
	if gelesen := beenden(); gelesen[0] == 0 || gelesen[1] == 0 {
		t.Fatalf("Testaufbau: ein Leser kam nicht zum Zug (Runden %v)", gelesen)
	}
}

// ringUeberweisen ueberweist runden-mal im Ring ueber addrs, jede Ueberweisung
// in einer eigenen Goroutine, mit ueberweisen (einem Schnellpfad). Gibt die
// Zahl der Ueberweisungen zurueck, die der Schnellpfad annahm.
func ringUeberweisen(t *testing.T, addrs []string, runden int, praefix string,
	ueberweisen func(from, to string, tx Transaction) (bool, error)) int32 {
	t.Helper()
	const betrag = 10
	var wg sync.WaitGroup
	var angenommen atomic.Int32
	for r := 0; r < runden; r++ {
		for i := range addrs {
			wg.Add(1)
			go func(r, i int) {
				defer wg.Done()
				from, to := addrs[i], addrs[(i+1)%len(addrs)]
				ok, err := ueberweisen(from, to, Transaction{
					Type: "transfer", Wallet: from, To: to, Amount: betrag, TxHash: fmt.Sprintf("0x%s%d_%02d", praefix, r, i),
				})
				if err != nil {
					t.Errorf("Ueberweisung %d/%d: %v", r, i, err)
				} else if ok {
					angenommen.Add(1)
				}
			}(r, i)
		}
	}
	wg.Wait()
	return angenommen.Load()
}

// Die Tests "...LeserNeben..." unten: zwei Leser lesen die Konten eines
// Schnellpfads, waehrend er laeuft. Jeder Schnellpfad hat seinen eigenen
// Test, damit ein Datenwettlauf unter -race genau einem Pfad zugeordnet ist.

func TestKontoVeroeffentlichung_LeserNebenUeberweisungen_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	ring := make([]string, 8)
	for i := range ring {
		ring[i] = distTestAddr(0x4340 + i)
		seedConcurrentTestAccount(t, cs, ring[i], 1000, time.Now().Unix())
	}
	var angenommen int32
	leserNeben(t, cs, ring, func() {
		angenommen = ringUeberweisen(t, ring, 3, "veroeffring", func(from, to string, tx Transaction) (bool, error) {
			_, _, ok, err := cs.transferConcurrent(from, to, tx.Amount, tx)
			return ok, err
		})
	})
	if angenommen == 0 {
		t.Fatal("Testaufbau: keine Ueberweisung lief ueber transferConcurrent")
	}
	summenWieNeuBerechnet(t, cs)
}

func TestKontoVeroeffentlichung_LeserNebenWALSchnellpfad_RealDB(t *testing.T) {
	dir := t.TempDir()
	truncateDistTestTables(t)
	cs := newWALTestState(t, filepath.Join(dir, "test.wal"))
	ring := make([]string, 8)
	for i := range ring {
		ring[i] = distTestAddr(0x4390 + i)
		seedConcurrentTestAccount(t, cs, ring[i], 1000, time.Now().Unix())
	}
	var angenommen int32
	leserNeben(t, cs, ring, func() {
		angenommen = ringUeberweisen(t, ring, 3, "veroeffwalring", func(from, to string, tx Transaction) (bool, error) {
			_, _, ok, err := cs.transferConcurrentWAL(from, to, tx.Amount, tx)
			return ok, err
		})
	})
	if angenommen == 0 {
		t.Fatal("Testaufbau: keine Ueberweisung lief ueber den WAL-Schnellpfad")
	}
	summenWieNeuBerechnet(t, cs)
	cs.FlushWALNow()
}
