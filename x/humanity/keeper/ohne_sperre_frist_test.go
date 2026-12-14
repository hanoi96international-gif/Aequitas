package keeper

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"
)

// OFFEN Nr. 105, Teil 2: Wege ohne cs.mu gehen nur ueber den Pool und mit
// Frist, nie ueber dbExecCtx: DeleteBlockFromDB (AddPeerBlock nach einem
// gescheiterten Nachspielen), LebensnachweiseOffenGrund (Vorpruefung vor der
// Grundeinkommensrunde), die Vorpruefung in VorbehaltAusfuehren und
// offeneVorbehaltKonten (Leitungsschleife). Bei vollem Pool kommt jeder
// davon nach seiner Frist mit einem Fehler zurueck und haelt dabei cs.mu
// nicht (beiVollemPoolMitFrist). activeTxCtx gibt die offene Transaktion nur
// der Goroutine, der sie gehoert; jede andere bekommt errFremdeTransaktion,
// und savePoolToDBCtx schreibt dann nichts.

// Ohne Datenbank: Die Besitzerin bekommt ihre Transaktion, eine fremde
// Goroutine nie, auch nicht bei Besitzer -1 oder 0. Eine Transaktion im ctx
// geht vor, fuer jede Goroutine.
func TestActiveTxCtx_NurDieBesitzerin(t *testing.T) {
	cs := &ChainState{}
	if tx, err := cs.activeTxCtx(context.Background()); tx != nil || err != nil {
		t.Fatalf("ohne offene Transaktion: %v, %v", tx, err)
	}

	tx := new(sql.Tx)
	cs.setActiveTx(tx)
	defer cs.setActiveTx(nil)
	if got, err := cs.activeTxCtx(context.Background()); got != tx || err != nil {
		t.Fatalf("Besitzerin bekommt %v, %v; erwartet ihre Transaktion", got, err)
	}

	type ergebnis struct {
		tx  *sql.Tx
		err error
	}
	fremd := func(ctx context.Context) ergebnis {
		ch := make(chan ergebnis, 1)
		go func() {
			got, err := cs.activeTxCtx(ctx)
			ch <- ergebnis{got, err}
		}()
		return <-ch
	}
	if e := fremd(context.Background()); e.tx != nil || !errors.Is(e.err, errFremdeTransaktion) {
		t.Fatalf("fremde Goroutine bekommt %v, %v; erwartet nil und errFremdeTransaktion", e.tx, e.err)
	}
	eigene := new(sql.Tx)
	if e := fremd(withTx(context.Background(), eigene)); e.tx != eigene || e.err != nil {
		t.Fatalf("Transaktion im ctx: %v, %v; erwartet die aus dem ctx", e.tx, e.err)
	}

	for _, besitzer := range []int64{-1, 0} {
		cs.activeTx.Store(&aktiveTransaktion{tx: tx, besitzer: besitzer})
		if got, err := cs.activeTxCtx(context.Background()); got != nil || !errors.Is(err, errFremdeTransaktion) {
			t.Errorf("Besitzer %d: %v, %v; erwartet nil und errFremdeTransaktion", besitzer, got, err)
		}
	}
}

// Missbrauch: Eine Goroutine haelt eine offene Transaktion in cs.activeTx,
// eine andere ruft savePoolToDBCtx ohne Transaktion im ctx. Sie bekommt
// errFremdeTransaktion und schreibt nichts: weder in die fremde Transaktion
// (zwei Goroutinen auf einer Verbindung) noch in eine eigene daneben.
func TestSavePoolToDBCtx_FremdeGoroutineSchreibtNicht_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	cs.mu.Lock()
	cs.pool = &PoolState{ReserveAEQ: NewDecimal(1000), ReserveTUSD: NewDecimal(2000), TotalLPShares: NewDecimal(10)}
	err := cs.savePoolToDBCtx(context.Background())
	cs.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}

	tx, err := cs.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	cs.setActiveTx(tx)
	beenden := func() { cs.setActiveTx(nil); _ = tx.Rollback() }
	defer beenden()

	cs.pool.ReserveAEQ = NewDecimal(777)
	fehler := make(chan error, 1)
	go func() { fehler <- cs.savePoolToDBCtx(context.Background()) }()
	select {
	case err = <-fehler:
	case <-time.After(10 * time.Second):
		beenden()
		<-fehler
		t.Fatal("savePoolToDBCtx einer fremden Goroutine wartet")
	}
	if !errors.Is(err, errFremdeTransaktion) {
		t.Fatalf("fremde Goroutine: %v; erwartet errFremdeTransaktion", err)
	}
	beenden()

	var aeq float64
	if err := cs.db.QueryRow(`SELECT reserve_aeq FROM liquidity_pool WHERE id = 1`).Scan(&aeq); err != nil {
		t.Fatal(err)
	}
	if aeq != 1000 {
		t.Fatalf("reserve_aeq %v statt 1000: die fremde Goroutine hat geschrieben", aeq)
	}
}

func blockKopfDa(t *testing.T, cs *ChainState, hash string) bool {
	t.Helper()
	var n int
	if err := cs.db.QueryRow(`SELECT count(*) FROM chain_blocks WHERE hash = $1`, hash).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n > 0
}

// Bei vollem Pool scheitert DeleteBlockFromDB nach blockLoeschenFrist, ohne
// cs.mu zu halten, und der Kopf bleibt. Mit freiem Pool loescht es ihn.
func TestDeleteBlockFromDB_VollerPool_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	b := &Block{
		Hash:      fmt.Sprintf("0xloeschfrist%d", time.Now().UnixNano()),
		Height:    1000,
		Proposer:  "0x000000000000000000000000000000000000beef",
		Timestamp: time.Now().Unix(),
	}
	if err := cs.SaveBlockToDB(b, false); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.DeleteBlockFromDB(b.Hash) })

	var err error
	beiVollemPoolMitFrist(t, cs, blockLoeschenFrist, func() { err = cs.DeleteBlockFromDB(b.Hash) })
	if err == nil {
		t.Fatal("bei vollem Pool ohne Fehler zurueck")
	}
	if !blockKopfDa(t, cs, b.Hash) {
		t.Fatal("Kopf trotz Fehler geloescht")
	}
	if err := cs.DeleteBlockFromDB(b.Hash); err != nil {
		t.Fatal(err)
	}
	if blockKopfDa(t, cs, b.Hash) {
		t.Fatal("mit freiem Pool nicht geloescht")
	}
}

// Bei vollem Pool ist der Stand des Ausgangs nach lebensnachweiseOffenFrist
// nicht lesbar: Die Runde startet nicht, und ein Lesefehler gilt nicht als
// offener Lebensnachweis (kein Halt der Annahme). Mit freiem Pool und leerem
// Ausgang darf sie starten.
func TestLebensnachweiseOffenGrund_VollerPool_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	lnAktiv(t, 1_000, 1_000)

	var grund string
	var nachweiseOffen bool
	beiVollemPoolMitFrist(t, cs, lebensnachweiseOffenFrist, func() { grund, nachweiseOffen = cs.LebensnachweiseOffenGrund(2_000) })
	if grund == "" {
		t.Fatal("Ausgang nicht lesbar, und die Runde darf trotzdem starten")
	}
	if nachweiseOffen {
		t.Fatal("ein Lesefehler gilt als offener Lebensnachweis")
	}
	if g, _ := cs.LebensnachweiseOffenGrund(2_000); g != "" {
		t.Fatalf("mit freiem Pool und leerem Ausgang: %q", g)
	}
}

// Bei vollem Pool scheitern die Vorpruefung von VorbehaltAusfuehren und
// offeneVorbehaltKonten (VorbehalteAbarbeiten) je nach vorbehaltLeseFrist;
// nichts wird ausgefuehrt, der Vorbehalt bleibt offen. Mit freiem Pool wird
// er ausgefuehrt.
func TestVorbehalt_VollerPool_RealDB(t *testing.T) {
	if os.Getenv("AEQUITAS_TPS_BENCH") != "1" {
		t.Skip("opt-in only: set AEQUITAS_TPS_BENCH=1 and DATABASE_URL (a disposable local Postgres) to run")
	}
	truncateDistTestTables(t)
	cs := testKnoten(t, "unused-vorbehalt-frist-test.json")
	if !cs.useDB {
		t.Fatal("keine Datenbank -- DATABASE_URL pruefen")
	}
	if _, err := cs.db.Exec(`DELETE FROM vorbehalte_offen`); err != nil {
		t.Fatal(err)
	}
	x := distTestAddr(1510)
	cs.mu.Lock()
	cs.pool = &PoolState{ReserveAEQ: NewDecimal(100_000), ReserveTUSD: NewDecimal(100_000), TotalLPShares: NewDecimal(1000)}
	acc := &AccountState{Address: x, Balance: NewDecimal(2_000), LastActivityAt: nowUnix()}
	cs.accounts.Set(x, acc)
	err := cs.saveAccountToDB(acc)
	if err == nil {
		err = cs.savePoolToDBCtx(context.Background())
	}
	cs.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	id, err := cs.VorbehaltAtomic(Transaction{Type: "swap_aeq_tusd", Wallet: x, Amount: 100, TxHash: "0xvbfrist1"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	v := vorbehaltsKonto(id)
	offen := func() int {
		t.Helper()
		var n int
		if err := cs.db.QueryRow(`SELECT count(*) FROM vorbehalte_offen WHERE konto = $1`, v).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	poolGroesse := cs.db.Stats().MaxOpenConnections
	var ausfuehren error
	beiVollemPoolMitFrist(t, cs, vorbehaltLeseFrist, func() { ausfuehren = cs.VorbehaltAusfuehren(v) })
	if ausfuehren == nil {
		t.Fatal("VorbehaltAusfuehren bei vollem Pool ohne Fehler")
	}
	var n int
	beiVollemPoolMitFrist(t, cs, vorbehaltLeseFrist, func() { n = cs.VorbehalteAbarbeiten() })
	if n != 0 {
		t.Fatalf("bei vollem Pool %d ausgefuehrt", n)
	}
	if offen() != 1 {
		t.Fatal("der Vorbehalt ist nach den gescheiterten Versuchen nicht mehr offen")
	}

	// beiVollemPoolMitFrist laesst den Pool bis zum Ende des Tests bei einer
	// Verbindung. Die Ausfuehrung kommt trotzdem durch: swapLockedMitAbgabe
	// liest den Pool ueber die Transaktion des Vorgangs, die diese eine
	// Verbindung haelt (reloadPoolFromDBCtx, OFFEN Nr. 143). Frueher las es
	// ueber cs.db und wartete unter cs.mu ohne Grenze auf eine zweite.
	ausgefuehrt := make(chan int, 1)
	go func() { ausgefuehrt <- cs.VorbehalteAbarbeiten() }()
	select {
	case got := <-ausgefuehrt:
		if got != 1 {
			t.Fatalf("mit einer freien Verbindung %d ausgefuehrt statt 1", got)
		}
	case <-time.After(30 * time.Second):
		cs.db.SetMaxOpenConns(poolGroesse)
		t.Fatal("die Ausfuehrung wartet mit einer Verbindung: liest sie den Pool neben ihrer Transaktion?")
	}
	if offen() != 0 {
		t.Fatal("nach der Ausfuehrung noch offen")
	}
}
