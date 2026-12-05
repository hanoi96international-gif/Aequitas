package keeper

import (
	"testing"
)

// Schreibsperren, Teil 2 (OFFEN 7b): Paniert etwas unter einer dieser
// Schreibsperren, startet der Knoten neu, waehrend er die Sperre haelt, und
// gibt sie danach frei. Vorher blieb die Sperre liegen (der Knoten stand)
// oder ein blosses defer gab einen halben Zustand frei.

// panikAuffangen ruft fn und gibt den Wert einer Panik zurueck (sonst nil).
func panikAuffangen(fn func()) (r interface{}) {
	defer func() { r = recover() }()
	fn()
	return nil
}

// sperreFrei: cs.mu ist frei (und bleibt es).
func sperreFrei(t *testing.T, cs *ChainState) {
	t.Helper()
	if !cs.mu.TryLock() {
		t.Fatal("cs.mu bleibt nach der Panik gesperrt -- der Knoten stuende")
	}
	cs.mu.Unlock()
}

func TestNeustartSperre_PanikStartetNeuUnterSperre(t *testing.T) {
	cs := newTestState()
	code, unterSperre := neustartMerken(t, cs)
	r := panikAuffangen(func() {
		s := &neustartSperre{cs: cs, wo: "test"}
		cs.mu.Lock()
		defer s.beiPanik()
		panic("halb ersetzt")
	})
	if r == nil {
		t.Fatal("Die Panik ging verloren -- der Aufrufer muss sie sehen")
	}
	if *code != 9 {
		t.Fatalf("Panik unter der Sperre, aber kein Neustart (Code %d)", *code)
	}
	if !*unterSperre {
		t.Fatal("Neustart ohne gehaltene Sperre -- eine andere Goroutine koennte den Zwischenstand speichern")
	}
	sperreFrei(t, cs)
}

func TestNeustartSperre_RegulaererAusgangOhneNeustart(t *testing.T) {
	cs := newTestState()
	code, _ := neustartMerken(t, cs)
	func() {
		s := &neustartSperre{cs: cs, wo: "test"}
		cs.mu.Lock()
		defer s.beiPanik()
		s.entsperren()
	}()
	if *code != -1 {
		t.Fatalf("Neustart (Code %d) nach regulaerer Freigabe", *code)
	}
	sperreFrei(t, cs)
}

// Ein Pool-Konto ohne Inhalt (nil) laesst saveAccountsToDBBatch unter cs.mu
// paniken. Vorher gab ein blosses defer die Sperre frei, mit der Version der
// Konten womoeglich hinter der Datenbank.
func TestPoolFlush_PanikStartetNeuUnterSperre(t *testing.T) {
	cs := newTestState()
	cs.accounts.Set(ubiPoolAddr, nil)
	cs.poolFlushDirty.Store(true)
	code, unterSperre := neustartMerken(t, cs)
	if r := panikAuffangen(cs.flushPoolAccountsIfDirty); r == nil {
		t.Fatal("Testaufbau: keine Panik im Pool-Flush")
	}
	if *code != 9 || !*unterSperre {
		t.Fatalf("Panik im Pool-Flush: Neustart-Code %d, unter der Sperre %v -- erwartet 9, true", *code, *unterSperre)
	}
	sperreFrei(t, cs)
}

func TestDistributeUBIPool_PanikStartetNeuUnterSperre(t *testing.T) {
	cs := newTestState()
	cs.accounts.Set(ubiPoolAddr, nil)
	code, unterSperre := neustartMerken(t, cs)
	if r := panikAuffangen(func() { cs.DistributeUBIPool() }); r == nil {
		t.Fatal("Testaufbau: keine Panik in DistributeUBIPool")
	}
	if *code != 9 || !*unterSperre {
		t.Fatalf("Panik in DistributeUBIPool: Neustart-Code %d, unter der Sperre %v -- erwartet 9, true", *code, *unterSperre)
	}
	sperreFrei(t, cs)
}

// Ein Konto ohne Inhalt (nil), das der Block beruehrt, laesst das
// Nachspielen unter cs.mu paniken. Vorher gab ein blosses defer die Sperre
// frei: Speicher halb nachgespielt, activeTx womoeglich gesetzt.
func TestReplay_PanikStartetNeuUnterSperre(t *testing.T) {
	produktionsStichtage(t)
	uhr(t, entzugUhr)
	dag, cs := entzugWelt()
	cs.accounts.Set(entzugOpfer, nil)
	code, unterSperre := neustartMerken(t, cs)
	tx := Transaction{Type: "transfer", Wallet: entzugAngreifr, To: entzugOpfer, Amount: 1}
	r := panikAuffangen(func() {
		dag.replayTransactions(&Block{Height: 1, Hash: "panik-unter-sperre", Timestamp: nowUnix(), Transactions: []Transaction{tx}}, true)
	})
	if r == nil {
		t.Fatal("Testaufbau: keine Panik beim Nachspielen")
	}
	if *code != 9 || !*unterSperre {
		t.Fatalf("Panik beim Nachspielen: Neustart-Code %d, unter der Sperre %v -- erwartet 9, true", *code, *unterSperre)
	}
	sperreFrei(t, cs)
}
