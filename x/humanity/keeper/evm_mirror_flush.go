package keeper

import (
	"strings"
	"time"
)

// evmMirrorFlushInterval is how often the background worker drains
// evmMirrorDirty and performs the deferred EVM-mirror writes — see
// SCALING_ARCHITECTURE.md Phase 6. Same value and same reasoning as
// poolFlushInterval (pool_flush.go): short enough that the display lag
// stays unnoticeable, long enough that a burst of transfers collapses into
// one round trip instead of one per transfer.
const evmMirrorFlushInterval = 2 * time.Second

// evmMirrorFlushChunk is how many addresses one read hold of cs.mu and one
// Postgres statement cover (measured 2026-08-22: ~371 addresses per flush
// under load, so about six statements).
const evmMirrorFlushChunk = 64

// evmMirrorDirtyKey identifies one (address, contract) pair awaiting an
// async EVM-mirror-sync flush.
type evmMirrorDirtyKey struct {
	addr, contractAddr string
}

// markEVMMirrorDirtyLocked records addrs as needing an EVM-mirror refresh
// for contractAddr and lazily starts the flush worker. Cheap and lock-free
// with respect to cs.mu (uses its own small mutex) so this can run inline
// on every transfer without adding contention on the lock every other
// operation already needs. Safe to call whether or not the caller currently
// holds cs.mu (today's callers all do, via syncBalanceLocked, but nothing
// here depends on that).
func (cs *ChainState) markEVMMirrorDirtyLocked(contractAddr string, addrs ...string) {
	contractAddr = strings.ToLower(contractAddr)
	cs.evmMirrorDirtyMu.Lock()
	if cs.evmMirrorDirty == nil {
		cs.evmMirrorDirty = make(map[evmMirrorDirtyKey]struct{})
	}
	for _, addr := range addrs {
		cs.evmMirrorDirty[evmMirrorDirtyKey{strings.ToLower(addr), contractAddr}] = struct{}{}
	}
	cs.evmMirrorDirtyMu.Unlock()
	cs.ensureEVMMirrorFlushWorkerStarted()
}

// ensureEVMMirrorFlushWorkerStarted lazily starts the one background
// goroutine that periodically flushes pending EVM-mirror syncs — lazy (not
// started in NewChainState), exactly like ensureTransferBatcherStarted and
// ensurePoolFlushWorkerStarted, so a node (or test) that never triggers a
// balance-affecting operation never pays for an idle goroutine.
func (cs *ChainState) ensureEVMMirrorFlushWorkerStarted() {
	cs.evmMirrorFlushOnce.Do(func() {
		stop, fertig := make(chan struct{}), make(chan struct{})
		cs.evmMirrorStopCh, cs.evmMirrorWorkerDone = stop, fertig
		SafeGoroutine("evmMirrorFlushWorker", func() {
			defer close(fertig)
			cs.runEVMMirrorFlushWorker(stop)
		})
	})
}

// stopEVMMirrorFlushWorkerForTest haelt den Arbeiter an und wartet auf sein
// Ende -- wie stopWALFlushWorkerForTest. Sonst lief er nach dem Test weiter
// und las Paketwerte, die ein spaeterer Test umsetzt (-race: shardIndexFor
// gegen TestShardZahl_WasSieKostet, numAccountShards). Geht selbst durch
// evmMirrorFlushOnce: lief der Arbeiter noch nicht, startet er danach nie,
// und die Kanaele sind vor dem Lesen sicher veroeffentlicht.
func (cs *ChainState) stopEVMMirrorFlushWorkerForTest() {
	cs.evmMirrorFlushOnce.Do(func() {})
	cs.evmMirrorStopOnce.Do(func() {
		if cs.evmMirrorStopCh != nil {
			close(cs.evmMirrorStopCh)
		}
	})
	if cs.evmMirrorWorkerDone != nil {
		<-cs.evmMirrorWorkerDone
	}
}

// runEVMMirrorFlushWorker ticks every evmMirrorFlushInterval and flushes
// whatever addresses have accumulated since the previous tick. Runs for the
// lifetime of the process once started, matching every other ticker-based
// background worker in this codebase.
func (cs *ChainState) runEVMMirrorFlushWorker(stop <-chan struct{}) {
	ticker := time.NewTicker(evmMirrorFlushInterval)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			// Je Takt eigene Absicherung: eine Panik endete sonst den
			// Arbeiter fuer immer, und der Spiegel bliebe still stehen.
			SafeCall("evmMirrorFlush", cs.flushEVMMirrorDirty)
		}
	}
}

// flushEVMMirrorDirty drains evmMirrorDirty and performs the deferred
// writes, grouped by contract address (one statement writes for one
// contract). Adressen, die ein Teil weder schreiben noch in die Warteschlange
// eintragen konnte, merkt es wieder vor, zusammen mit allen, die in diesem
// Takt noch folgen, und der Takt endet: Bei vollem Pool wartet er so
// hoechstens zweimal spiegelSchreibFrist, gleich wie viele Adressen anstehen.
// evmMirrorFlushMu laesst nur einen Lauf zur Zeit zu, sonst koennte beim
// Beenden (FlushEVMMirrorNow neben dem Arbeiter) ein aelterer Wert den neueren
// ueberschreiben. Split out from runEVMMirrorFlushWorker so FlushEVMMirrorNow
// and tests can trigger it directly without waiting on the ticker.
func (cs *ChainState) flushEVMMirrorDirty() {
	if cs.db == nil {
		return
	}
	cs.evmMirrorFlushMu.Lock()
	defer cs.evmMirrorFlushMu.Unlock()
	cs.evmMirrorDirtyMu.Lock()
	if len(cs.evmMirrorDirty) == 0 {
		cs.evmMirrorDirtyMu.Unlock()
		return
	}
	byContract := make(map[string][]string)
	for k := range cs.evmMirrorDirty {
		byContract[k.contractAddr] = append(byContract[k.contractAddr], k.addr)
	}
	cs.evmMirrorDirty = nil
	cs.evmMirrorDirtyMu.Unlock()

	// MEASURED 2026-08-22, and it is the reason this is chunked.
	//
	// Instrumenting this call site (exclusive_lock_stats covered two of the
	// package's 85 exclusive sites) moved exclusive_busy_pct from 0.21% to
	// 50.26% on Contabo1, with a single hold of 8,221 ms. Half the wall clock,
	// the node could not run a transfer or replay a block at all.
	//
	// It ran as ONE cs.mu.Lock() over every dirty address, with the Postgres
	// write inside. Go's RWMutex blocks every new reader the moment a writer
	// waits, so transfers measured 45.88 ms of an 87.80 ms transfer just
	// acquiring cs.mu.RLock(). Seit OFFEN Nr. 105 Teil 3b haelt ein Teil
	// cs.mu nur noch zum Lesen und nur, solange er Werte aus dem Speicher
	// abschreibt; die Datenbank fragt er danach ohne cs.mu.
	//
	// WHY CHUNKING IS SAFE HERE, where it would not be everywhere: the flush is
	// already eventually consistent by construction. It reads cs.accounts fresh
	// at flush time, after whatever marked an address dirty has committed or
	// rolled back, and anything modified later is re-marked and picked up next
	// cycle -- see syncBalanceLocked's own comment. So splitting the work
	// changes when the mirror catches up, never what it converges to. The mirror
	// is display-only: it backs eth_call and MetaMask and feeds no StateRoot.
	unerreichbar := false
	for contractAddr, addrs := range byContract {
		for start := 0; start < len(addrs); start += evmMirrorFlushChunk {
			if unerreichbar {
				cs.markEVMMirrorDirtyLocked(contractAddr, addrs[start:]...)
				break
			}
			stop := min(start+evmMirrorFlushChunk, len(addrs))
			teil := addrs[start:stop]
			// Ein Teil, der paniert, kostet nicht die uebrigen Adressen
			// dieses Takts (die Menge ist oben schon geleert).
			SafeCall("evmMirrorFlushChunk", func() {
				if offen := cs.flushEVMMirrorChunk(contractAddr, teil); len(offen) > 0 {
					cs.markEVMMirrorDirtyLocked(contractAddr, offen...)
					unerreichbar = true
				}
			})
		}
	}
}

// flushEVMMirrorChunk schreibt den Spiegel fuer addrs: erst die Werte unter
// cs.mu.RLock aus dem Speicher (spiegelWerte), danach ohne cs.mu nach
// Postgres. Zurueck kommen die Adressen, die wieder vorgemerkt gehoeren
// (spiegelSchreiben).
func (cs *ChainState) flushEVMMirrorChunk(contractAddr string, addrs []string) (offen []string) {
	warm, slots, werte := cs.spiegelWerte(addrs)
	return cs.spiegelSchreiben(contractAddr, warm, slots, werte)
}

// FlushEVMMirrorNow forces an immediate flush of any pending EVM-mirror
// syncs, bypassing the ticker. Used on graceful shutdown (see main.go,
// alongside FlushPoolAccountsNow) so a routine restart never depends on
// evmMirrorFlushInterval's normal display-lag window. Safe to call even if
// the flush worker was never started.
func (cs *ChainState) FlushEVMMirrorNow() {
	cs.flushEVMMirrorDirty()
}
