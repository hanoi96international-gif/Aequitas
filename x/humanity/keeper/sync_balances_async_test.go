package keeper

import (
	"testing"
)

// Regression guard for the 2026-07-25 profiling finding: SyncBalancesToEVM must
// not write to Postgres on the request path.
//
// It used to loop over its addresses and call SaveStorageSlot synchronously for
// each one. sendRawTransaction calls it with two addresses per transfer, so
// every transfer paid two extra DB round trips plus two cs.mu.RLock
// acquisitions before it could answer. Its sibling syncBalanceLocked was moved
// to the deferred path in SCALING_ARCHITECTURE.md Phase 6 for precisely this
// reason; this one was missed.
//
// These tests pin the ROUTING, not the SQL: the deferred path's own write
// (doSyncBalanceLocked) is unchanged, so the only thing that can silently
// regress is this function going back to writing inline.

// newMirrorRoutingTestState builds the minimal ChainState these tests need.
//
// db must be non-nil to get past SyncBalancesToEVM's own guard. Marking the
// mirror dirty is in-memory; only TestMirrorRoutingTestState_TaktImTest runs
// a flush step (see below).
//
// Der Flush-Arbeiter, den markEVMMirrorDirtyLocked beim ersten Aufruf
// startet, hat seinen ersten Takt erst nach evmMirrorFlushInterval. Meist ist
// der Test lange vorher fertig, unter starker Last aber nicht sicher. Kommt
// der Takt noch waehrend des Tests, sucht der Spiegel die offenen Adressen in
// der leeren Kontenmenge, ueberspringt sie als kalte Konten und schreibt
// nichts. Die Datenbank ist ein Anschluss, der nie verbindet (nieVerbindenDB):
// Erreicht der Takt sie doch, scheitert er mit einem Fehler, und versuche
// zaehlt den Zugriff. Vorher (sql.DB{}, keine Konten) panierte ein solcher
// Takt an cs.accounts (nil), und SafeCall schrieb die Panik ins Log
// (Pruefhinweis H6 zu #740). Siehe TestMirrorRoutingTestState_TaktImTest.
//
// Die Aufraeumfunktion haelt zuerst den Arbeiter an. Sonst lief er nach dem
// Test weiter, alle evmMirrorFlushInterval ein Durchgang (beim Sichten der
// Testbefunde vom 06.12.2026 gefunden, gleiches Muster wie sql.DB{} in den
// pruneTxReceipts-Tests). Danach leert sie die Menge der offenen Adressen.
// Den Anschluss schliesst die Aufraeumfunktion von nieVerbindenDB, die als
// erste eingetragen ist und darum zuletzt laeuft.
func newMirrorRoutingTestState(t *testing.T) (*ChainState, *nieVerbinden) {
	t.Helper()
	db, nie := nieVerbindenDB(t)
	cs := &ChainState{db: db, accounts: newShardedAccounts()}
	t.Cleanup(func() {
		cs.stopEVMMirrorFlushWorkerForTest()
		cs.evmMirrorDirtyMu.Lock()
		cs.evmMirrorDirty = nil
		cs.evmMirrorDirtyMu.Unlock()
	})
	return cs, nie
}

// Ein Takt des Flush-Arbeiters waehrend des Tests: Fuer die offenen Adressen
// laeuft dann flushEVMMirrorChunk (im Arbeiter je Teil unter SafeCall). Hier
// direkt und ohne SafeCall, damit eine Panik den Test rot macht. Der Zustand
// aus newMirrorRoutingTestState darf dabei weder panieren noch die Datenbank
// erreichen.
func TestMirrorRoutingTestState_TaktImTest(t *testing.T) {
	cs, nie := newMirrorRoutingTestState(t)
	cs.SyncBalancesToEVM("0xCONTRACT", "0xAAA", "0xBBB")
	func() {
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("ein Takt waehrend des Tests paniert: %v", r)
			}
		}()
		cs.flushEVMMirrorChunk("0xcontract", []string{"0xaaa", "0xbbb"})
	}()
	if n := nie.versuche.Load(); n != 0 {
		t.Fatalf("ein Takt waehrend des Tests erreicht die Datenbank: %d Verbindungsversuche", n)
	}
}

// Die Aufraeumfunktion von newMirrorRoutingTestState haelt den Arbeiter an,
// den SyncBalancesToEVM startet: Nach dem Ende des Teiltests ist
// evmMirrorWorkerDone geschlossen. Ohne den Stopp liefe er weiter, ein
// Durchgang je evmMirrorFlushInterval, solange der Prozess lebt.
func TestMirrorRoutingTestState_ArbeiterEndetMitDemTest(t *testing.T) {
	var cs *ChainState
	t.Run("routing", func(t *testing.T) {
		cs, _ = newMirrorRoutingTestState(t)
		cs.SyncBalancesToEVM("0xCONTRACT", "0xAAA")
	})
	if cs == nil || cs.evmMirrorWorkerDone == nil {
		t.Fatal("Vorbedingung: SyncBalancesToEVM hat den Flush-Arbeiter nicht gestartet")
	}
	select {
	case <-cs.evmMirrorWorkerDone:
	default:
		t.Fatal("der Flush-Arbeiter laeuft nach dem Ende des Tests weiter")
	}
}

// The addresses must land in the dirty set — that is what proves the work was
// handed to the flush worker rather than performed inline.
func TestSyncBalancesToEVM_DefersInsteadOfWriting(t *testing.T) {
	cs, _ := newMirrorRoutingTestState(t)

	cs.SyncBalancesToEVM("0xCONTRACT", "0xAAA", "0xBBB")

	cs.evmMirrorDirtyMu.Lock()
	defer cs.evmMirrorDirtyMu.Unlock()
	if len(cs.evmMirrorDirty) != 2 {
		t.Fatalf("expected both addresses queued for the deferred flush, got %d entries", len(cs.evmMirrorDirty))
	}
	for _, want := range []evmMirrorDirtyKey{
		{addr: "0xaaa", contractAddr: "0xcontract"},
		{addr: "0xbbb", contractAddr: "0xcontract"},
	} {
		if _, ok := cs.evmMirrorDirty[want]; !ok {
			t.Fatalf("missing dirty entry %+v — that address was not queued", want)
		}
	}
}

// Mixed case must collapse onto one key rather than queueing the same account
// twice, since flushEVMMirrorDirty groups by this key.
func TestSyncBalancesToEVM_NormalisesCase(t *testing.T) {
	cs, _ := newMirrorRoutingTestState(t)

	cs.SyncBalancesToEVM("0xCoNtRaCt", "0xAbC", "0xaBc")

	cs.evmMirrorDirtyMu.Lock()
	defer cs.evmMirrorDirtyMu.Unlock()
	if len(cs.evmMirrorDirty) != 1 {
		t.Fatalf("the same address in two cases must produce one dirty entry, got %d", len(cs.evmMirrorDirty))
	}
}

// A nil db must remain a no-op. Nodes and tests run without one, and queueing
// work for a flush worker that can never write it would grow the set forever.
func TestSyncBalancesToEVM_NilDBQueuesNothing(t *testing.T) {
	cs := &ChainState{}

	cs.SyncBalancesToEVM("0xCONTRACT", "0xAAA")

	cs.evmMirrorDirtyMu.Lock()
	defer cs.evmMirrorDirtyMu.Unlock()
	if len(cs.evmMirrorDirty) != 0 {
		t.Fatalf("a nil db must queue nothing, got %d entries", len(cs.evmMirrorDirty))
	}
}
