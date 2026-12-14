package keeper

import (
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Die Schnellpfade transferConcurrent, transferConcurrentWALGesperrt (ueber
// transferConcurrentWAL), processTransferBatchConcurrent und
// registerHumanConcurrent halten cs.mu nur zum Lesen und die Shard-Sperren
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

// seedNichtMensch legt ein Konto ohne IsHuman an, wie
// TestRegisterHumanConcurrent_EligibleWarmRegistrationSucceeds (warm, schon
// mit Guthaben, noch nicht registriert).
func seedNichtMensch(t *testing.T, cs *ChainState, addr string, balance float64) {
	t.Helper()
	cs.mu.Lock()
	defer cs.mu.Unlock()
	acc := &AccountState{Address: addr, Balance: NewDecimal(balance)}
	if err := cs.saveAccountToDB(acc); err != nil {
		t.Fatalf("seed %s: %v", addr, err)
	}
	cs.accounts.Set(addr, acc)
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

func TestKontoVeroeffentlichung_StapelLaesstAltesKontoStehen_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	const n = 3
	vorher := make(map[string]kontoStand, 2*n)
	batch := make([]*transferBatchRequest, n)
	for i := 0; i < n; i++ {
		from, to := distTestAddr(0x4310+2*i), distTestAddr(0x4311+2*i)
		seedConcurrentTestAccount(t, cs, from, 100, time.Now().Unix())
		seedConcurrentTestAccount(t, cs, to, 0, time.Now().Unix())
		vorher[from], vorher[to] = kontoStandVon(t, cs, from), kontoStandVon(t, cs, to)
		batch[i] = newBatchRequest(from, to, 30, fmt.Sprintf("0xveroeffstapel%d", i))
	}

	if !cs.processTransferBatchConcurrent(batch) {
		t.Fatal("Vorbedingung: der Schnellpfad lief nicht (handled=false)")
	}
	for i, req := range batch {
		if res := <-req.result; res.err != nil {
			t.Fatalf("Stapelglied %d: %v", i, res.err)
		}
	}
	for _, req := range batch {
		neuFrom := altesKontoUnveraendert(t, cs, req.from, vorher[req.from])
		neuTo := altesKontoUnveraendert(t, cs, req.to, vorher[req.to])
		if neuFrom.Balance.Float() != nachGebuehr(100, 30) || neuTo.Balance.Float() != 30 {
			t.Errorf("%s -> %s: neue Kontostaende %v und %v, erwartet %v und 30", req.from, req.to, neuFrom.Balance.Float(), neuTo.Balance.Float(), nachGebuehr(100, 30))
		}
	}
	summenWieNeuBerechnet(t, cs)
}

func TestKontoVeroeffentlichung_RegistrierungLaesstAltesKontoStehen_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	addr := distTestAddr(0x4320)
	seedNichtMensch(t, cs, addr, 50)
	vor := kontoStandVon(t, cs, addr)

	applied, err := cs.registerHumanConcurrent(addr, Transaction{Type: "register_human", Wallet: addr, TxHash: "0xveroeffreg4320"})
	if !applied || err != nil {
		t.Fatalf("Vorbedingung: der Schnellpfad lief nicht (applied=%v, err=%v)", applied, err)
	}
	neu := altesKontoUnveraendert(t, cs, addr, vor)
	if !neu.IsHuman || neu.Balance.Float() != 1050 {
		t.Errorf("neues Konto: IsHuman=%v, Kontostand %v; erwartet true und 1050", neu.IsHuman, neu.Balance.Float())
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

func TestKontoVeroeffentlichung_LeserNebenStapeln_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	const n = 8
	von, an := make([]string, n), make([]string, n)
	var alle []string
	for i := 0; i < n; i++ {
		von[i], an[i] = distTestAddr(0x4350+2*i), distTestAddr(0x4351+2*i)
		seedConcurrentTestAccount(t, cs, von[i], 1000, time.Now().Unix())
		seedConcurrentTestAccount(t, cs, an[i], 0, time.Now().Unix())
		alle = append(alle, von[i], an[i])
	}
	// Ein Stapel, der einen gerade belegten Shard trifft, geht ganz an den
	// langsamen Weg zurueck (TryLockAddrs) und aendert nichts; die Leser
	// belegen ihre Shards ohne Pause. Darum versucht der Test, bis
	// stapelZiel Stapel ueber den schnellen Weg liefen, hoechstens
	// stapelVersuche Mal. Laeuft keiner, nennt er, was den schnellen Weg
	// ausser einem belegten Shard ausschliessen kann (stapelHindernisse).
	const stapelZiel, stapelVersuche = 6, 600
	var gestapelt, versuche int
	leserNeben(t, cs, alle, func() {
		for ; gestapelt < stapelZiel && versuche < stapelVersuche; versuche++ {
			batch := make([]*transferBatchRequest, n)
			for i := range batch {
				batch[i] = newBatchRequest(von[i], an[i], 10, fmt.Sprintf("0xveroeffstapel%d_%02d", versuche, i))
			}
			if !cs.processTransferBatchConcurrent(batch) {
				continue
			}
			for i, req := range batch {
				if res := <-req.result; res.err != nil {
					t.Fatalf("Stapel %d, Glied %d: %v", versuche, i, res.err)
				}
			}
			gestapelt++
		}
	})
	if gestapelt == 0 {
		t.Fatalf("Testaufbau: kein Stapel lief ueber processTransferBatchConcurrent (%d Versuche; %s)",
			versuche, stapelHindernisse(cs, von, an, 10))
	}
	t.Logf("%d Stapel liefen neben den Lesern, in %d Versuchen", gestapelt, versuche)
	summenWieNeuBerechnet(t, cs)
}

// stapelHindernisse nennt, was processTransferBatchConcurrent fuer die Stapel
// dieses Tests (von[i] an an[i] ueber betrag, unsigniert, auf einem Knoten mit
// Datenbank) ausser einem belegten Shard ausschliessen kann: die
// Wirtschaftsregeln, ein fehlendes Konto, eine anstehende Abrechnung
// (Demurrage) oder die Obergrenze des Vermoegens beim Empfaenger. Steht nichts
// davon an, sagt sie das: vermutlich waren es belegte Shards, sonst ein Grund
// in processTransferBatchConcurrent, den sie nicht kennt. Die Gruende zaehlt
// sie von Hand nach; der Kommentar von processTransferBatchConcurrent verweist
// deshalb hierher.
func stapelHindernisse(cs *ChainState, von, an []string, betrag float64) string {
	cs.mu.RLock()
	defer cs.mu.RUnlock()
	var gruende []string
	if wirtschaftAktiv(nowUnix()) {
		gruende = append(gruende, "Wirtschaftsregeln aktiv")
	}
	capAmt, hasCap := cs.wealthCapAmountLocked()
	for i := range von {
		for _, a := range []string{von[i], an[i]} {
			acc, ok := cs.accounts.Get(a)
			if !ok {
				gruende = append(gruende, a+": fehlt")
				continue
			}
			if effectiveBalance(acc) != acc.Balance {
				gruende = append(gruende, a+": Demurrage steht an")
			}
		}
		if acc, ok := cs.accounts.Get(an[i]); ok && cs.wuerdeKappenLocked(an[i], acc, acc.Balance.Float()+betrag, capAmt, hasCap) {
			gruende = append(gruende, an[i]+": Obergrenze")
		}
	}
	if len(gruende) == 0 {
		return "keiner der bekannten Gruende (vermutlich belegte Shards, sonst ein neuer Grund in processTransferBatchConcurrent)"
	}
	return strings.Join(gruende, ", ")
}

func TestKontoVeroeffentlichung_LeserNebenRegistrierungen_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	menschen := make([]string, 16)
	for i := range menschen {
		menschen[i] = distTestAddr(0x4370 + i)
		seedNichtMensch(t, cs, menschen[i], 5)
	}
	var registriert int
	leserNeben(t, cs, menschen, func() {
		for i, w := range menschen {
			ok, err := cs.registerHumanConcurrent(w, Transaction{Type: "register_human", Wallet: w, TxHash: fmt.Sprintf("0xveroeffreg%02d", i)})
			if err != nil {
				t.Fatalf("Registrierung %d: %v", i, err)
			}
			if ok {
				registriert++
			}
		}
	})
	if registriert == 0 {
		t.Fatal("Testaufbau: keine Registrierung lief ueber registerHumanConcurrent")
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
