package keeper

import (
	"context"
	"encoding/hex"
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Leser unter cs.mu.RLock neben den Schnellpfaden. Die Schnellpfade fuer
// Ueberweisungen und Registrierungen halten nur cs.mu.RLock und schreiben
// accountSetXOR unter accountSetXORMu, nullifierSetXOR und die Map
// cs.nullifiers unter nullifiersMu. Jeder andere Leser unter cs.mu.RLock
// nimmt dieselbe Sperre:
//   - die Wurzel (StateRoot, stateRootMitCheckpoint,
//     StateRootComponentBreakdown) ueber wurzelSummenLocked (OFFEN.md
//     Zeile 36);
//   - GetWalletByNullifier und GetNullifierByWallet fuer die Map. Ohne die
//     Sperre kann Go den Prozess beenden (concurrent map read and map
//     write).
// Ohne die Sperren meldet `go test -race` in diesen Tests einen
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
// Ist ruhig geschlossen (der Test raeumt nach einem Fehler auf und hat den
// Pool geschlossen), endet es bei einem Fehler, ohne ihn zu melden: Der
// eigentliche Grund ist dann schon gemeldet. ruhig == nil: jeder Fehler wird
// gemeldet.
func wurzelLesen(t *testing.T, cs *ChainState, stop, ruhig <-chan struct{}) (runden int) {
	melden := func(format string, args ...any) {
		if !geschlossen(ruhig) {
			t.Errorf(format, args...)
		}
	}
	for {
		select {
		case <-stop:
			return runden
		default:
		}
		_ = cs.StateRoot()
		_ = cs.stateRootMitCheckpoint("")
		b, err := cs.StateRootComponentBreakdown()
		if err != nil {
			melden("Aufschluesselung: %v", err)
			return runden
		}
		konten, err1 := summeAusHex(b.AccountSetXOR)
		nullifier, err2 := summeAusHex(b.NullifierSetXOR)
		inhaber, err3 := summeAusHex(b.NullifierInhaber)
		if err1 != nil || err2 != nil || err3 != nil {
			melden("Aufschluesselung nicht lesbar: %v, %v, %v", err1, err2, err3)
			return runden
		}
		cs.mu.RLock()
		ausTeilen := cs.stateRootAusSummenLocked(konten, nullifier, inhaber, b.LastUBIAt, b.LetzterCheckpoint)
		cs.mu.RUnlock()
		if ausTeilen != b.StateRoot {
			melden("Aufschluesselung passt nicht zu ihrer Wurzel: aus den Bestandteilen %s, gemeldet %s", ausTeilen, b.StateRoot)
			return runden
		}
		runden++
	}
}

// geschlossen meldet, ob c geschlossen ist, ohne zu warten; nil ist nie
// geschlossen.
func geschlossen(c <-chan struct{}) bool {
	select {
	case <-c:
		return true
	default:
		return false
	}
}

// TestGeschlossen_OhneDB: nil und ein offener Kanal sind nicht geschlossen,
// ein geschlossener schon. Wuerde geschlossen immer true melden, schwiegen
// wurzelLesen und die Schnellpfade auch im Gutfall.
func TestGeschlossen_OhneDB(t *testing.T) {
	offen := make(chan struct{})
	if geschlossen(nil) || geschlossen(offen) {
		t.Fatal("nil oder ein offener Kanal gilt als geschlossen")
	}
	close(offen)
	if !geschlossen(offen) {
		t.Fatal("ein geschlossener Kanal gilt als offen")
	}
}

// summenWieNeuBerechnet: nach allen Schreibern stimmen die Summen mit einer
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
	inhaberWieNeuBerechnet(t, cs)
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
		gelesen = wurzelLesen(t, cs, stop, nil)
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
			if _, err := cs.snapshotForRollback(nil, false); err != nil {
				t.Errorf("snapshotForRollback: %v", err)
				return
			}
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

// TestNullifierAbfragen_UnterNullifiersMu_OhneDB: SaveNullifier unter
// cs.mu.RLock schreibt cs.nullifiers wie der Schnellpfad der Registrierung;
// gleichzeitig fragen GetWalletByNullifier und GetNullifierByWallet ab. Ohne
// Datenbank, laeuft also auch im Race-Job der CI.
//
// Der Schreiber beginnt erst, wenn jeder Leser eine Abfrage gemacht hat, und
// schreibt mindestens runden Eintraege, dann weiter, bis jeder Leser seit dem
// Beginn des Schreibens mindestens mindestAbfragen Abfragen gemacht hat. Nach
// je 100 Eintraegen gibt er den Prozessor ab (runtime.Gosched, ausserhalb der
// Sperren): So kommen die Leser auch mit einem einzigen Prozessor (-cpu 1)
// zwischen den Eintraegen zum Zug. Kommen sie bis hoechstRunden Eintraege
// nicht dazu, scheitert der Test am Testaufbau.
func TestNullifierAbfragen_UnterNullifiersMu_OhneDB(t *testing.T) {
	cs := newAccumTestState()
	const (
		runden          = 2000
		mindestAbfragen = 50
		hoechstRunden   = 100_000
	)
	// Dezimal: die kanonische Form (nullifier_canonical.go), unter der
	// SaveNullifier speichert und GetWalletByNullifier nachschlaegt.
	nullifierNr := func(i int) string { return fmt.Sprintf("%d", 0x36100000+i) }
	walletNr := func(i int) string { return distTestAddr(0x361000 + i) }

	stop := make(chan struct{})
	var leser, bereit sync.WaitGroup
	var abfragen [2]atomic.Int64
	for k := range abfragen {
		leser.Add(1)
		bereit.Add(1)
		go func(k int) {
			defer leser.Done()
			for i := 0; ; i++ {
				select {
				case <-stop:
					return
				default:
				}
				if k == 0 {
					_, _ = cs.GetWalletByNullifier(nullifierNr(i % runden))
				} else {
					_, _ = cs.GetNullifierByWallet(walletNr(i % runden))
				}
				if abfragen[k].Add(1) == 1 {
					bereit.Done()
				}
			}
		}(k)
	}
	bereit.Wait()
	var vorher [2]int64
	for k := range abfragen {
		vorher[k] = abfragen[k].Load()
	}
	alleLeserZugleich := func() bool {
		for k := range abfragen {
			if abfragen[k].Load()-vorher[k] < mindestAbfragen {
				return false
			}
		}
		return true
	}
	var fehler error
	geschrieben := 0
	for ; fehler == nil && geschrieben < hoechstRunden && (geschrieben < runden || !alleLeserZugleich()); geschrieben++ {
		cs.mu.RLock()
		fehler = cs.SaveNullifier(context.Background(), nullifierNr(geschrieben), walletNr(geschrieben))
		cs.mu.RUnlock()
		if geschrieben%100 == 99 {
			runtime.Gosched()
		}
	}
	zugleich := alleLeserZugleich()
	close(stop)
	leser.Wait()

	if fehler != nil {
		t.Fatalf("SaveNullifier: %v", fehler)
	}
	if !zugleich {
		t.Fatalf("Testaufbau: die Leser kamen waehrend %d Eintraegen nicht je %d Mal zum Zug (%d und %d Abfragen)",
			geschrieben, mindestAbfragen, abfragen[0].Load()-vorher[0], abfragen[1].Load()-vorher[1])
	}
	for _, i := range []int{0, runden / 2, runden - 1} {
		if got, err := cs.GetWalletByNullifier(nullifierNr(i)); err != nil || got != walletNr(i) {
			t.Errorf("GetWalletByNullifier(%s) = %q, erwartet %q", nullifierNr(i), got, walletNr(i))
		}
		if got, err := cs.GetNullifierByWallet(walletNr(i)); err != nil || got != nullifierNr(i) {
			t.Errorf("GetNullifierByWallet(%s) = %q, erwartet %q", walletNr(i), got, nullifierNr(i))
		}
	}
}

// TestWurzel_ParallelZuSchnellpfaden_RealDB: die Wurzel und die
// Nullifier-Abfragen parallel zu echten Ueberweisungen (transferConcurrent)
// und Registrierungen (registerHumanConcurrent), die beide nur cs.mu.RLock
// halten. Unter `go test -race` mit Datenbank zeigt der Test einen
// Datenwettlauf, wenn ein Leser ohne die Sperre liest; ohne -race prueft er
// die Aufschluesselung und den Endstand.
//
// Jedes Warten hat eine Frist. Die Leser fragen den Pool ohne Frist
// (QueryRow ohne Kontext): Gab ein Schnellpfad seine Verbindung nicht
// zurueck und ist der Pool dadurch voll, warteten sie ohne Ende, und der Test
// hing bis zum Timeout von go test (H1 der Pruefung von #828). Jetzt ist er
// dann nach Sekunden rot, und nach dem Ende aller Arbeiter muss jede
// Verbindung des Pools frei sein.
func TestWurzel_ParallelZuSchnellpfaden_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	const n = 20
	const betrag = 25
	addrs := make([]string, n)
	for i := range addrs {
		addrs[i] = distTestAddr(0x3700 + i)
		seedConcurrentTestAccount(t, cs, addrs[i], 1000, time.Now().Unix())
	}

	wallet := func(i int) string { return distTestAddr(0x3800 + i) }
	// Die kanonische (dezimale) Form, unter der der Schnellpfad speichert.
	nullifier := func(i int) string { return fmt.Sprintf("%d", 0x37000000+i) }

	stop := make(chan struct{})
	var stopEinmal sync.Once
	anhalten := func() { stopEinmal.Do(func() { close(stop) }) }
	// ruhig ist zu, sobald der Test aufraeumt: Fehler, die erst durch das
	// Schliessen des Pools entstehen (sql: database is closed), melden Leser
	// und Schnellpfade dann nicht mehr. Der eigentliche Grund ist schon
	// gemeldet. ruhig geht nur im Aufraeumen unten zu: Ginge es frueher zu,
	// verschwiege der Test auch Fehler im Gutfall, und das fiele hoechstens
	// ueber "ein Leser kam nicht zum Zug" auf.
	ruhig := make(chan struct{})
	melden := func(format string, args ...any) {
		if !geschlossen(ruhig) {
			t.Errorf(format, args...)
		}
	}
	var leser, wg sync.WaitGroup
	// Bricht der Test an einer Frist ab, enden Leser und Schnellpfade noch
	// vor seinem Ende: stop ist zu, und das Schliessen des Pools weckt jeden,
	// der auf eine Verbindung wartet (sql: database is closed). Sonst
	// meldete einer spaeter an einen beendeten Test. Im Gutfall sind dann
	// alle schon zurueck.
	defer func() {
		anhalten()
		close(ruhig)
		cs.db.Close()
		zurueck := make(chan struct{})
		go func() {
			wg.Wait()
			leser.Wait()
			close(zurueck)
		}()
		select {
		case <-zurueck:
		case <-time.After(30 * time.Second):
			t.Errorf("Aufraeumen: Leser oder Schnellpfade nach 30s nicht zurueck, auch bei geschlossenem Pool " +
				"(sie haengen an etwas anderem als dem Pool; ihre spaeteren Meldungen schweigen, weil ruhig zu ist)")
		}
	}()
	var gelesen int
	leser.Add(1)
	go func() {
		defer leser.Done()
		gelesen = wurzelLesen(t, cs, stop, ruhig)
	}()
	var abfragen atomic.Int64
	leser.Add(1)
	go func() {
		defer leser.Done()
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			default:
			}
			_, _ = cs.GetWalletByNullifier(nullifier(i % n))
			_, _ = cs.GetNullifierByWallet(wallet(i % n))
			abfragen.Add(1)
		}
	}()

	var ueberwiesen, registriert atomic.Int32
	var registriertNr [n]atomic.Bool
	for i := 0; i < n; i++ {
		wg.Add(2)
		go func(i int) {
			defer wg.Done()
			from, to := addrs[i], addrs[(i+1)%n]
			_, _, ok, err := cs.transferConcurrent(from, to, betrag, Transaction{
				Type: "transfer", Wallet: from, To: to, Amount: betrag, TxHash: fmt.Sprintf("0xwurzelring%03d", i),
			})
			if err != nil {
				melden("Ueberweisung %d: %v", i, err)
				return
			}
			if ok {
				ueberwiesen.Add(1)
			}
		}(i)
		go func(i int) {
			defer wg.Done()
			w := wallet(i)
			ok, err := cs.registerHumanConcurrent(w, Transaction{
				Type: "register_human", Wallet: w, Nullifier: fmt.Sprintf("0x%064x", 0x37000000+i), TxHash: fmt.Sprintf("0xwurzelreg%03d", i),
			})
			if err != nil {
				melden("Registrierung %d: %v", i, err)
				return
			}
			if ok {
				registriert.Add(1)
				registriertNr[i].Store(true)
			}
		}(i)
	}
	fertigInnerhalb(t, "Ueberweisungen und Registrierungen", time.Minute, wg.Wait)
	// Die Leser laufen noch und nehmen je hoechstens eine Verbindung. Ist der
	// Pool trotzdem voll, hielt ein Schnellpfad seine fest; ohne diese
	// Pruefung warteten die Leser unten ohne Ende auf eine.
	verbindungFrei(t, cs, "nach den Schnellpfaden")
	anhalten()
	fertigInnerhalb(t, "Leser", 30*time.Second, leser.Wait)
	alleVerbindungenFrei(t, cs, "nach Schnellpfaden und Lesern")

	if gelesen == 0 || abfragen.Load() == 0 {
		t.Fatalf("Testaufbau: ein Leser kam nicht zum Zug (Wurzel %d, Nullifier-Abfragen %d)", gelesen, abfragen.Load())
	}
	if ueberwiesen.Load() == 0 || registriert.Load() == 0 {
		t.Fatalf("Testaufbau: kein Schnellpfad lief (Ueberweisungen %d, Registrierungen %d)", ueberwiesen.Load(), registriert.Load())
	}
	summenWieNeuBerechnet(t, cs)
	for i := 0; i < n; i++ {
		if !registriertNr[i].Load() {
			continue
		}
		if got, err := cs.GetWalletByNullifier(nullifier(i)); err != nil || got != wallet(i) {
			t.Errorf("GetWalletByNullifier(%s) = %q, erwartet %q", nullifier(i), got, wallet(i))
		}
		if got, err := cs.GetNullifierByWallet(wallet(i)); err != nil || got != nullifier(i) {
			t.Errorf("GetNullifierByWallet(%s) = %q, erwartet %q", wallet(i), got, nullifier(i))
		}
	}
}

// TestGetNullifierByWallet_MitDBNurDieTabelle_RealDB: Mit Datenbank liest
// GetNullifierByWallet nur die Tabelle nullifiers, nicht den
// Zwischenspeicher. Ein Eintrag, der nur im Zwischenspeicher steht (etwa nach
// einer gescheiterten Registrierung, OFFEN.md Zeile 37), wird nicht gemeldet;
// eine Zeile der Tabelle schon.
func TestGetNullifierByWallet_MitDBNurDieTabelle_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	nurImSpeicher, inTabelle := distTestAddr(0x3900), distTestAddr(0x3901)
	cs.mu.Lock()
	cs.nullifiersMu.Lock()
	cs.nullifiers["3900"] = nurImSpeicher
	cs.nullifiersMu.Unlock()
	cs.mu.Unlock()
	if _, err := cs.db.Exec(`INSERT INTO nullifiers (nullifier, wallet_address) VALUES ($1, $2)`, "3901", inTabelle); err != nil {
		t.Fatalf("Testaufbau: %v", err)
	}
	if got, err := cs.GetNullifierByWallet(nurImSpeicher); err != nil || got != "" {
		t.Errorf("GetNullifierByWallet meldet %q aus dem Zwischenspeicher, erwartet \"\" (nur die Tabelle zaehlt)", got)
	}
	if got, err := cs.GetNullifierByWallet(inTabelle); err != nil || got != "3901" {
		t.Errorf("GetNullifierByWallet = %q, erwartet \"3901\" aus der Tabelle", got)
	}
}
