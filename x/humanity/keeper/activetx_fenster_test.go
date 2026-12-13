package keeper

import (
	"context"
	"database/sql"
	"sync"
	"sync/atomic"
	"testing"
)

// OFFEN Nr. 105: cs.activeTx gehoert der Goroutine, die setActiveTx gerufen
// hat. dbExecCtx gibt die Transaktion nur ihr; jede andere Goroutine bekommt
// den Pool. Frueher standen Transaktion und Besitzer in zwei Feldern, und
// setActiveTx(nil) setzte erst den Besitzer auf 0 (galt fuer jede Goroutine),
// dann die Transaktion auf nil: In diesem Fenster bekam eine fremde Goroutine
// die Transaktion des Blocks, und sie las das Feld ohne Synchronisation. Die
// Tests laufen ohne Datenbank; die Transaktion ist ein Zeiger, den
// dbExecCtx nur weitergibt.

// Gutfall: Der Besitzer bekommt seine Transaktion, eine fremde Goroutine nie.
func TestDbExecCtx_NurDerBesitzerBekommtDieTransaktion(t *testing.T) {
	cs := &ChainState{}
	tx := new(sql.Tx)
	cs.setActiveTx(tx)
	defer cs.setActiveTx(nil)

	// Mit AEQUITAS_ACTIVETX_STRICT=1 bekommt auch der Besitzer den Pool.
	if got := cs.dbExecCtx(context.Background()); got != sqlExecutor(tx) && !activeTxStrikt() {
		t.Fatalf("Besitzer bekommt %T, erwartet seine Transaktion", got)
	}
	fremd := make(chan sqlExecutor, 1)
	go func() { fremd <- cs.dbExecCtx(context.Background()) }()
	if got := <-fremd; got == sqlExecutor(tx) {
		t.Fatal("eine fremde Goroutine bekommt die Transaktion des Besitzers")
	}
	cs.setActiveTx(nil)
	if got := cs.dbExecCtx(context.Background()); got == sqlExecutor(tx) {
		t.Fatal("nach setActiveTx(nil) gibt dbExecCtx die Transaktion noch")
	}
}

// Missbrauch: Fremde Goroutinen lesen ueber dbExecCtx, waehrend der Besitzer
// die Transaktion immer wieder setzt und loescht (wie runAtomicWithOutbox
// Block fuer Block). Keine bekommt sie, auch nicht im Moment des Loeschens.
// Unter -race (CI, Job race: alle Tests von x/humanity) meldet sich kein
// Wettlauf auf cs.activeTx; mit dem frueheren Feld ohne Synchronisation
// meldete er sich hier.
func TestDbExecCtx_FremdeLeserNebenSetActiveTx(t *testing.T) {
	cs := &ChainState{}
	tx := new(sql.Tx)
	const runden, leser = 20000, 4

	var halt atomic.Bool
	var bekommen atomic.Int64
	var wg sync.WaitGroup
	for i := 0; i < leser; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for !halt.Load() {
				if cs.dbExecCtx(context.Background()) == sqlExecutor(tx) {
					bekommen.Add(1)
				}
			}
		}()
	}
	for i := 0; i < runden; i++ {
		cs.setActiveTx(tx)
		cs.setActiveTx(nil)
	}
	halt.Store(true)
	wg.Wait()
	if n := bekommen.Load(); n != 0 {
		t.Fatalf("fremde Goroutinen bekamen die Transaktion %d Mal", n)
	}
}

// Ein nicht lesbarer Goroutinen-Name (curGoroutineID -1) passt zu keinem
// Besitzer, auch nicht zu einem Besitzer -1; Besitzer 0 (der fruehere
// Wert fuer "jede Goroutine") passt zu keiner.
func TestAktiveTransaktion_UnlesbarerNamePasstNie(t *testing.T) {
	for _, f := range []struct{ besitzer, gid int64 }{{-1, -1}, {0, 0}, {-1, 7}, {0, 7}, {7, -1}, {7, 0}, {7, 8}} {
		if (&aktiveTransaktion{besitzer: f.besitzer}).gehoert(f.gid) {
			t.Errorf("Besitzer %d, Goroutine %d: gehoert", f.besitzer, f.gid)
		}
	}
	if !(&aktiveTransaktion{besitzer: 7}).gehoert(7) {
		t.Error("Besitzer 7, Goroutine 7: gehoert nicht")
	}
}

// Steht ein Besitzer -1 oder 0 in cs.activeTx, gibt dbExecCtx die
// Transaktion keiner Goroutine.
func TestDbExecCtx_UnlesbarerBesitzerPasstNie(t *testing.T) {
	cs := &ChainState{}
	tx := new(sql.Tx)
	for _, besitzer := range []int64{-1, 0} {
		cs.activeTx.Store(&aktiveTransaktion{tx: tx, besitzer: besitzer})
		if got := cs.dbExecCtx(context.Background()); got == sqlExecutor(tx) {
			t.Errorf("Besitzer %d: dbExecCtx gibt die Transaktion", besitzer)
		}
	}
	cs.activeTx.Store(nil)
}
