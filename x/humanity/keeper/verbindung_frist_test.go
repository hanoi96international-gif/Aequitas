package keeper

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

// OFFEN Nr. 105, Teil 3: Der WAL-Flush, seine Teile und der Stapel von
// Ueberweisungen begannen ihre Transaktion unter cs.mu.RLock mit
// cs.db.Begin(), also ohne Grenze fuer das Warten auf eine Verbindung. Bei
// vollem Pool hielten sie die Lesesperre ohne Ende, und ein wartender
// Schreiber (cs.mu.Lock) hielt dann auch jeden neuen Leser auf.

// fertigInnerhalb: fn muss in hoechstens max zurueckkommen, sonst ist der
// Test rot (statt den ganzen Lauf haengen zu lassen).
func fertigInnerhalb(t *testing.T, name string, max time.Duration, fn func()) {
	t.Helper()
	fertig := make(chan struct{})
	go func() {
		defer close(fertig)
		fn()
	}()
	select {
	case <-fertig:
	case <-time.After(max):
		t.Fatalf("%s: nach %v nicht zurueck -- wartet es ohne Grenze auf eine Verbindung?", name, max)
	}
}

// verbindungFrei: Der Pool gibt innerhalb von fuenf Sekunden eine Verbindung
// heraus. Nach vollerPool hat er bis zum Ende des Tests hoechstens eine; gab
// fertig sie nicht zurueck, ist der Test hier rot, statt beim naechsten
// Zugriff ohne Frist auf sie zu warten.
func verbindungFrei(t *testing.T, cs *ChainState, wo string) {
	t.Helper()
	ctx, abbruch := context.WithTimeout(context.Background(), 5*time.Second)
	defer abbruch()
	conn, err := cs.db.Conn(ctx)
	if err != nil {
		t.Fatalf("%s: keine Verbindung frei -- fertig gab sie nicht zurueck: %v", wo, err)
	}
	conn.Close()
}

// MISSBRAUCH (voller Pool): transaktionMitVerbindungsfrist gibt nach der
// Frist einen Fehler zurueck. fertig rollt eine noch offene Transaktion
// zurueck und gibt die Verbindung zurueck, ohne zu haengen; nach einem Commit
// laesst es das Geschriebene stehen.
func TestTransaktionMitVerbindungsfrist_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	a := distTestAddr(1601)
	seedConcurrentTestAccount(t, cs, a, 100, time.Now().Unix())

	freigeben := vollerPool(t, cs)
	start := time.Now()
	var err error
	fertigInnerhalb(t, "bei vollem Pool", 10*time.Second, func() {
		_, _, err = cs.transaktionMitVerbindungsfrist(500 * time.Millisecond)
	})
	if err == nil {
		t.Fatal("bei vollem Pool eine Transaktion bekommen")
	}
	if d := time.Since(start); d < 400*time.Millisecond {
		t.Fatalf("nach %v aufgegeben, vor der Frist", d)
	}
	freigeben()

	// Offen gelassen: fertig rollt zurueck.
	tx, fertig, err := cs.transaktionMitVerbindungsfrist(time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`UPDATE chain_accounts SET balance = 7 WHERE lower(address) = $1`, a); err != nil {
		t.Fatal(err)
	}
	fertigInnerhalb(t, "fertig bei offener Transaktion", 10*time.Second, fertig)
	verbindungFrei(t, cs, "nach fertig bei offener Transaktion")
	kontoInDB(t, cs, a, 100)

	// Festgeschrieben: fertig laesst es stehen.
	tx, fertig, err = cs.transaktionMitVerbindungsfrist(time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`UPDATE chain_accounts SET balance = 8 WHERE lower(address) = $1`, a); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	fertigInnerhalb(t, "fertig nach Commit", 10*time.Second, fertig)
	verbindungFrei(t, cs, "nach fertig nach Commit")
	kontoInDB(t, cs, a, 8)

	// Die Verbindungen sind zurueck im Pool: Mit einer einzigen Verbindung
	// gelingt die naechste Transaktion.
	cs.db.SetMaxOpenConns(1)
	_, fertig, err = cs.transaktionMitVerbindungsfrist(time.Second)
	if err != nil {
		t.Fatalf("Verbindung nicht zurueckgegeben: %v", err)
	}
	fertig()
}

// MISSBRAUCH (voller Pool): flushWALBatch gibt nach walFlushVerbindungFrist
// einen Fehler zurueck und gibt cs.mu.RLock frei; ein Schreiber kommt danach
// sofort an die Sperre. Mit freiem Pool schreibt derselbe Stapel.
func TestFlushWALBatch_VollerPoolMitFrist_RealDB(t *testing.T) {
	langerFlushTakt(t)
	truncateDistTestTables(t)
	a := newWALTestState(t, filepath.Join(t.TempDir(), "frist.wal"))
	untergrenzeZuruecksetzen(t, a)
	s, r := distTestAddr(1611), distTestAddr(1612)
	seedConcurrentTestAccount(t, a, s, 100, time.Now().Unix())
	seedConcurrentTestAccount(t, a, r, 0, time.Now().Unix())
	walUeberweisen(t, a, s, r, 10, "0xvfrist1")
	a.stopWALFlushWorkerForTest()
	a.walFlushMu.Lock()
	stapel := append([]walFlushItem(nil), a.walFlushQueue...)
	a.walFlushMu.Unlock()
	if len(stapel) != 1 {
		t.Fatalf("Vorbedingung: ein Eintrag in der Schlange, %d", len(stapel))
	}

	freigeben := vollerPool(t, a)
	start := time.Now()
	var err error
	fertigInnerhalb(t, "flushWALBatch bei vollem Pool", walFlushVerbindungFrist+10*time.Second, func() {
		err = a.flushWALBatch(stapel)
	})
	if err == nil {
		t.Fatal("Flush bei vollem Pool ohne Fehler")
	}
	if d := time.Since(start); d < walFlushVerbindungFrist-200*time.Millisecond {
		t.Fatalf("nach %v aufgegeben, vor der Frist", d)
	}
	fertigInnerhalb(t, "cs.mu.Lock nach dem Flush", time.Second, func() {
		a.mu.Lock()
		a.mu.Unlock()
	})
	freigeben()

	if err := a.flushWALBatch(stapel); err != nil {
		t.Fatalf("mit freiem Pool: %v", err)
	}
	kontoInDB(t, a, r, 10)
}

// MISSBRAUCH (voller Pool): ein Teil des aufgeteilten Flush gibt nach
// walFlushVerbindungFrist einen Fehler zurueck.
func TestFlushWALKontenTeil_VollerPoolMitFrist_RealDB(t *testing.T) {
	langerFlushTakt(t)
	truncateDistTestTables(t)
	a := newWALTestState(t, filepath.Join(t.TempDir(), "teil.wal"))
	untergrenzeZuruecksetzen(t, a)
	s := distTestAddr(1621)
	seedConcurrentTestAccount(t, a, s, 100, time.Now().Unix())
	a.stopWALFlushWorkerForTest()

	vollerPool(t, a)
	var err error
	fertigInnerhalb(t, "flushWALKontenTeil bei vollem Pool", walFlushVerbindungFrist+10*time.Second, func() {
		a.mu.RLock()
		defer a.mu.RUnlock()
		err = a.flushWALKontenTeil([]string{s})
	})
	if err == nil {
		t.Fatal("Teil des Flush bei vollem Pool ohne Fehler")
	}
}

// MISSBRAUCH (voller Pool): Der Stapel von Ueberweisungen scheitert nach
// schnellpfadVerbindungFrist mit einem Fehler fuer jedes Mitglied, statt
// unter cs.mu.RLock und den Shard-Sperren zu warten. Kein Konto aendert sich,
// weder im Speicher noch in der Datenbank. Mit freiem Pool gelingt er.
func TestProcessTransferBatchConcurrent_VollerPoolMitFrist_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	von, an := distTestAddr(1631), distTestAddr(1632)
	seedConcurrentTestAccount(t, cs, von, 100, time.Now().Unix())
	seedConcurrentTestAccount(t, cs, an, 0, time.Now().Unix())

	freigeben := vollerPool(t, cs)
	stapel := []*transferBatchRequest{newBatchRequest(von, an, 30, "0xvfrist-stapel-1")}
	var genommen bool
	fertigInnerhalb(t, "processTransferBatchConcurrent bei vollem Pool", schnellpfadVerbindungFrist+10*time.Second, func() {
		genommen = cs.processTransferBatchConcurrent(stapel)
	})
	if !genommen {
		t.Fatal("Testaufbau: Schnellpfad nicht genommen")
	}
	if res := <-stapel[0].result; res.err == nil {
		t.Fatal("Stapel bei vollem Pool ohne Fehler")
	}
	if b := speicherStand(t, cs, von).Float(); b != 100 {
		t.Fatalf("Absender im Speicher %v statt 100", b)
	}
	freigeben()
	kontoInDB(t, cs, von, 100)

	stapel = []*transferBatchRequest{newBatchRequest(von, an, 30, "0xvfrist-stapel-2")}
	if !cs.processTransferBatchConcurrent(stapel) {
		t.Fatal("mit freiem Pool: Schnellpfad nicht genommen")
	}
	if res := <-stapel[0].result; res.err != nil {
		t.Fatalf("mit freiem Pool: %v", res.err)
	}
	kontoInDB(t, cs, an, 30)
}

// MISSBRAUCH (voller Pool): Die einzelne Ueberweisung wartet hoechstens
// schnellpfadVerbindungFrist auf eine Verbindung, statt unter cs.mu.RLock und
// beiden Shard-Sperren zu warten, und nimmt dann nicht teil (der Buendler
// uebernimmt). Kein Konto aendert sich, und die Sperren sind danach frei. Mit
// freiem Pool gelingt sie.
func TestTransferConcurrent_VollerPoolMitFrist_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	von, an := distTestAddr(1641), distTestAddr(1642)
	seedConcurrentTestAccount(t, cs, von, 100, time.Now().Unix())
	seedConcurrentTestAccount(t, cs, an, 0, time.Now().Unix())

	freigeben := vollerPool(t, cs)
	start := time.Now()
	var genommen bool
	var err error
	fertigInnerhalb(t, "transferConcurrent bei vollem Pool", schnellpfadVerbindungFrist+10*time.Second, func() {
		_, _, genommen, err = cs.transferConcurrent(von, an, 30, Transaction{Type: "transfer", Wallet: von, To: an, Amount: 30, TxHash: "0xvfrist-einzeln-1"})
	})
	if genommen || err != nil {
		t.Fatalf("bei vollem Pool: genommen %v, Fehler %v -- erwartet: nicht genommen, ohne Fehler", genommen, err)
	}
	if d := time.Since(start); d < schnellpfadVerbindungFrist-200*time.Millisecond {
		t.Fatalf("nach %v aufgegeben, vor der Frist", d)
	}
	schnellSperrenFrei(t, cs, von, an)
	if b := speicherStand(t, cs, von).Float(); b != 100 {
		t.Fatalf("Absender im Speicher %v statt 100", b)
	}
	freigeben()
	kontoInDB(t, cs, von, 100)

	_, _, genommen, err = cs.transferConcurrent(von, an, 30, Transaction{Type: "transfer", Wallet: von, To: an, Amount: 30, TxHash: "0xvfrist-einzeln-2"})
	if !genommen || err != nil {
		t.Fatalf("mit freiem Pool: genommen %v, Fehler %v", genommen, err)
	}
	kontoInDB(t, cs, an, 30)
}
