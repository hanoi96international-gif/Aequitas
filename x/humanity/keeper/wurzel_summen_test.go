package keeper

import (
	"context"
	"encoding/hex"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// OFFEN.md Zeile 36: Die Schnellpfade schreiben accountSetXOR und
// nullifierSetXOR unter cs.mu.RLock mit accountSetXORMu bzw. nullifiersMu.
// Wer die Wurzel unter cs.mu.RLock bildet (StateRoot, stateRootMitCheckpoint,
// StateRootComponentBreakdown), liest beide ueber wurzelSummenLocked unter
// denselben Sperren. Ohne sie meldet `go test -race` in diesen Tests einen
// Datenwettlauf.

// summeAusHex liest eine Summe aus StateRootComponents zurueck.
func summeAusHex(s string) ([32]byte, error) {
	var x [32]byte
	b, err := hex.DecodeString(s)
	if err != nil {
		return x, err
	}
	if len(b) != len(x) {
		return x, fmt.Errorf("%d statt %d Bytes", len(b), len(x))
	}
	copy(x[:], b)
	return x, nil
}

// wurzelLesen liest die Wurzel auf allen drei Wegen unter cs.mu.RLock, bis
// stop geschlossen ist, und zaehlt die Runden. Jede Aufschluesselung muss zu
// ihrer eigenen Wurzel passen: aus ihren Summen entsteht genau die Wurzel,
// die sie meldet. Die uebrigen Bestandteile aendert in diesen Tests niemand.
func wurzelLesen(t *testing.T, cs *ChainState, stop <-chan struct{}) (runden int) {
	for {
		select {
		case <-stop:
			return runden
		default:
		}
		_ = cs.StateRoot()
		_ = cs.stateRootMitCheckpoint("")
		b := cs.StateRootComponentBreakdown()
		konten, err1 := summeAusHex(b.AccountSetXOR)
		nullifier, err2 := summeAusHex(b.NullifierSetXOR)
		if err1 != nil || err2 != nil {
			t.Errorf("Aufschluesselung nicht lesbar: %v, %v", err1, err2)
			return runden
		}
		cs.mu.RLock()
		ausTeilen := cs.stateRootAusSummenLocked(konten, nullifier, b.LastUBIAt, b.LetzterCheckpoint)
		cs.mu.RUnlock()
		if ausTeilen != b.StateRoot {
			t.Errorf("Aufschluesselung passt nicht zu ihrer Wurzel: aus den Bestandteilen %s, gemeldet %s", ausTeilen, b.StateRoot)
			return runden
		}
		runden++
	}
}

// summenWieNeuBerechnet: nach allen Schreibern stimmen beide Summen mit einer
// vollen Neuberechnung ueberein (sonst ging ein Schreiben verloren).
func summenWieNeuBerechnet(t *testing.T, cs *ChainState) {
	t.Helper()
	cs.mu.RLock()
	defer cs.mu.RUnlock()
	if cs.accountSetXOR != referenceAccountXOR(cs) {
		t.Error("accountSetXOR weicht von der vollen Neuberechnung ab")
	}
	if cs.nullifierSetXOR != referenceNullifierXOR(cs) {
		t.Error("nullifierSetXOR weicht von der vollen Neuberechnung ab")
	}
}

// TestWurzel_SummenUnterIhrerSperre_OhneDB: Schreiber unter cs.mu.RLock wie
// die Schnellpfade (updateAccountLeafLocked fuer Ueberweisungen und
// Registrierungen, SaveNullifier fuer Registrierungen) und gleichzeitig ein
// Leser der Wurzel. Ein zweiter Leser nimmt Schnappschuesse mit
// snapshotForRollback, das ebenfalls nur cs.mu.RLock haelt. Ohne Datenbank,
// laeuft also auch im Race-Job der CI.
func TestWurzel_SummenUnterIhrerSperre_OhneDB(t *testing.T) {
	cs := newAccumTestState()
	const runden = 2000
	konten := make([]*AccountState, 2)
	for k := range konten {
		konten[k] = &AccountState{Address: distTestAddr(0x3600 + k), IsHuman: true}
		cs.accounts.Set(konten[k].Address, konten[k])
	}

	stop := make(chan struct{})
	var leser sync.WaitGroup
	var gelesen int
	leser.Add(1)
	go func() {
		defer leser.Done()
		gelesen = wurzelLesen(t, cs, stop)
	}()
	var schnappschuesse int
	leser.Add(1)
	go func() {
		defer leser.Done()
		for {
			select {
			case <-stop:
				return
			default:
			}
			_ = cs.snapshotForRollback(nil, false)
			schnappschuesse++
		}
	}()

	var schreiber sync.WaitGroup
	for _, acc := range konten {
		schreiber.Add(1)
		go func(acc *AccountState) {
			defer schreiber.Done()
			for i := 0; i < runden; i++ {
				cs.mu.RLock()
				acc.Balance = NewDecimal(float64(i + 1))
				cs.updateAccountLeafLocked(acc)
				cs.mu.RUnlock()
			}
		}(acc)
	}
	schreiber.Add(1)
	go func() {
		defer schreiber.Done()
		for i := 0; i < runden; i++ {
			cs.mu.RLock()
			err := cs.SaveNullifier(context.Background(), fmt.Sprintf("0x%064x", 0x36000000+i), distTestAddr(0x360000+i))
			cs.mu.RUnlock()
			if err != nil {
				t.Errorf("SaveNullifier %d: %v", i, err)
				return
			}
		}
	}()
	schreiber.Wait()
	close(stop)
	leser.Wait()

	if gelesen == 0 || schnappschuesse == 0 {
		t.Fatalf("Testaufbau: ein Leser kam nicht zum Zug (Wurzel %d, Schnappschuesse %d)", gelesen, schnappschuesse)
	}
	summenWieNeuBerechnet(t, cs)
}

// TestWurzel_ParallelZuSchnellpfaden_RealDB: die Wurzel parallel zu echten
// Ueberweisungen (transferConcurrent) und Registrierungen
// (registerHumanConcurrent), die beide nur cs.mu.RLock halten. Unter
// `go test -race` mit Datenbank zeigt der Test einen Datenwettlauf, wenn die
// Wurzel die Summen ohne ihre Sperre liest; ohne -race prueft er die
// Aufschluesselung und den Endstand.
func TestWurzel_ParallelZuSchnellpfaden_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	const n = 20
	const betrag = 25
	addrs := make([]string, n)
	for i := range addrs {
		addrs[i] = distTestAddr(0x3700 + i)
		seedConcurrentTestAccount(t, cs, addrs[i], 1000, time.Now().Unix())
	}

	stop := make(chan struct{})
	var leser sync.WaitGroup
	var gelesen int
	leser.Add(1)
	go func() {
		defer leser.Done()
		gelesen = wurzelLesen(t, cs, stop)
	}()

	var wg sync.WaitGroup
	var ueberwiesen, registriert atomic.Int32
	for i := 0; i < n; i++ {
		wg.Add(2)
		go func(i int) {
			defer wg.Done()
			from, to := addrs[i], addrs[(i+1)%n]
			_, _, ok, err := cs.transferConcurrent(from, to, betrag, Transaction{
				Type: "transfer", Wallet: from, To: to, Amount: betrag, TxHash: fmt.Sprintf("0xwurzelring%03d", i),
			})
			if err != nil {
				t.Errorf("Ueberweisung %d: %v", i, err)
				return
			}
			if ok {
				ueberwiesen.Add(1)
			}
		}(i)
		go func(i int) {
			defer wg.Done()
			w := distTestAddr(0x3800 + i)
			ok, err := cs.registerHumanConcurrent(w, Transaction{
				Type: "register_human", Wallet: w, Nullifier: fmt.Sprintf("0x%064x", 0x37000000+i), TxHash: fmt.Sprintf("0xwurzelreg%03d", i),
			})
			if err != nil {
				t.Errorf("Registrierung %d: %v", i, err)
				return
			}
			if ok {
				registriert.Add(1)
			}
		}(i)
	}
	wg.Wait()
	close(stop)
	leser.Wait()

	if gelesen == 0 {
		t.Fatal("Testaufbau: der Leser kam nicht zum Zug")
	}
	if ueberwiesen.Load() == 0 || registriert.Load() == 0 {
		t.Fatalf("Testaufbau: kein Schnellpfad lief (Ueberweisungen %d, Registrierungen %d)", ueberwiesen.Load(), registriert.Load())
	}
	summenWieNeuBerechnet(t, cs)
}
