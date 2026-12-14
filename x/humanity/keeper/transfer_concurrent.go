package keeper

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// transferConcurrent is SCALING_ARCHITECTURE.md Phase 5's real concurrency
// win: a transfer that only touches its sender and recipient can run under
// cs.mu.RLock() plus two per-shard account locks (see
// shardedAccounts.TryLockAddrs) instead of cs.mu.Lock()'s full exclusivity —
// letting many transfers execute genuinely in parallel across CPU cores
// and DB connections, as long as their touched addresses don't collide.
//
// MEASURED (local Postgres, 100 concurrent senders, 10k transfers,
// TestSimulateMaxTPS_Ingestion / TestSimulateMaxTPS_IngestionDisjointRecipients):
//   - disjoint sender/recipient pairs (P2P-style, no shard collisions):
//     ~2,150 TPS with this path wired in vs. ~946 TPS on the batcher
//     alone — roughly +2.3x.
//   - many senders paying one shared recipient (faucet/pool/exchange/
//     merchant-style, every transfer wants the SAME shard): ~960 TPS
//     either way — no regression, because TryLockAddrs bails instantly
//     instead of queuing (see its own comment for why an earlier,
//     blocking-lock version of this path measured roughly HALF the
//     batcher-alone throughput on exactly this workload).
//
// These two numbers bound the real range: this path never makes things
// worse than the batcher alone, and helps a lot specifically when
// concurrent transfers don't contend for the same account.
//
// Deliberately narrow in scope. A transfer needs the four tokenomics pool
// addresses too (see transferLocked/runAtomicWithOutbox's touched-address
// list) whenever settling demurrage or enforcing the wealth cap actually
// credits them — and those four addresses are FIXED, shared by every
// single transfer, so locking them defensively on every call would
// serialize almost every pair of concurrent transfers against each other
// on the same four shards, defeating the entire point of sharding. Instead
// this function checks, twice (once optimistically before any lock, once
// authoritatively after acquiring the sender/recipient shard locks),
// whether THIS specific transfer would actually need to touch a pool
// address; if either check says yes, it returns applied=false and the
// caller falls back to the existing, proven cs.mu.Lock()-based
// transferLocked path (via runTransferBatcher) instead of trying to
// extend this fast path to lock pool shards too.
//
// Returns (fromLost, toLost, applied, err):
//   - applied=false: this path was not eligible (cold account, would touch
//     a pool address, no DB, no connection within schnellpfadVerbindungFrist
//     or no transaction on it, etc.) — the caller MUST fall back to the slow
//     path. err is always nil in this case; nothing was changed.
//   - applied=true, err!=nil: the fast path genuinely ran and genuinely
//     failed (insufficient balance, a real DB error before the commit) — a
//     real error for the caller to surface, not a "try the slow path"
//     signal. If the commit itself reports an error, the node restarts
//     instead (commitOderNeustart); that error comes back only in tests.
//     A commit that surely wrote nothing (errNichtFestgeschrieben) is the
//     exception: it is undone like an error before the commit, and its
//     error comes back.
//   - applied=true, err==nil: success.
//
// WIRED IN as of this commit: TransferAtomic tries this first, ahead of the
// batcher (see its own comment). This is still new code with no production
// traffic history — behavior-preserving in the sense that every eligible
// transfer produces byte-identical account/StateRoot effects to the slow
// path (proven by the balance-conservation property tests alongside it),
// but the CONCURRENCY itself has NOT been validated under the
// staging/chaos campaign SCALING_ARCHITECTURE.md's own Teststrategie
// section calls non-negotiable before a production deploy. It ships here,
// on this branch, race-detector-clean under every test in this package —
// not yet proven under real production load or a dedicated chaos campaign
// (forced commit failures, forced partial-batch failures under sustained
// concurrent load) — do not treat this as a substitute for that staging
// validation before this branch is considered for a production deploy.
func (cs *ChainState) transferConcurrent(from, to string, amount float64, pendingTxTemplate Transaction) (fromLost, toLost float64, applied bool, err error) {
	// Ab der Aktivierung der Unternehmensregeln (wirtschaft.go) laeuft jede
	// Ueberweisung ueber transferMutateLocked -- die Regeln stehen dort und
	// nur dort.
	if wirtschaftAktiv(nowUnix()) {
		return 0, 0, false, nil
	}
	if from == to {
		return 0, 0, true, fmt.Errorf("self-transfer not allowed")
	}
	if err := pruefeUeberweisungsBetrag(amount); err != nil {
		return 0, 0, true, err
	}
	if cs.db == nil {
		return 0, 0, false, nil // no DB to make atomic with — let the slow (no-DB) path handle it
	}

	// cs.mu.RLock(), not Lock(): lets this run alongside other concurrent
	// transferConcurrent calls, while still fully excluding replay/swap/
	// distribution/snapshot/the slow transfer path (all cs.mu.Lock()) —
	// Go's sync.RWMutex guarantees no Lock() holder and no RLock() holder
	// ever run at the same time, in either direction.
	cs.mu.RLock()
	defer cs.mu.RUnlock()

	// Pre-check phase: existence only, via plain Get() (self-locking per
	// call, released immediately -- no shard lock held once it returns).
	// Deliberately does NOT read anything through the returned
	// *AccountState pointer, only the comma-ok bool. Kein Schnellpfad
	// aendert ein Konto, das in cs.accounts steht; jeder setzt beim
	// Veroeffentlichen eine Kopie ein (SetLocked, siehe das Feld accounts in
	// state.go). Ein Feld hier ohne die Shard-Sperre zu lesen, koennte also
	// ein Konto lesen, das gleich danach ersetzt wird. Jedes Feld wird
	// deshalb erst nach TryLockAddrs ueber GetLocked gelesen: Dann ist es
	// das aktuelle Konto, und bis unlock() aendert oder ersetzt es niemand.
	//
	// wealthCapAmountLocked kann ueber jeden Shard laufen: Ohne cs.useDB
	// zaehlt humanCountLocked die Menschen mit Range, mit cs.useDB liest es
	// nur den Zaehler cs.humanCount. Es und alles andere, das Range ruft,
	// MUSS deshalb vor TryLockAddrs unten laufen, nie danach: Range sperrt
	// jeden Shard der Reihe nach, auch die, die TryLockAddrs dann haelt, und
	// sync.Mutex ist nicht reentrant. Es liest nur globale Werte, nie die
	// Konten von from und to.
	if _, ok := cs.accounts.Get(from); !ok {
		return 0, 0, false, nil // cold sender -- slow path warms it via ensureAccountLoadedCtx
	}
	if _, ok := cs.accounts.Get(to); !ok {
		return 0, 0, false, nil // cold recipient
	}
	capAmt, hasCapAmt := cs.wealthCapAmountLocked()

	// TryLockAddrs, not LockAddrs: this fast path holds whatever it
	// acquires across a real DB round trip below (Begin/save/Commit), so
	// blocking here would mean every OTHER transfer contending for the
	// same shard (e.g. many senders paying one popular recipient) queues
	// behind that whole round trip -- measured directly to be roughly 2x
	// SLOWER than just letting the batcher handle that traffic, since the
	// batcher amortizes commits across many transfers and this path
	// can't while blocked on one shard. Bailing to applied=false instead
	// sends contended traffic straight to the batcher, where it belongs;
	// only genuinely uncontended (typically disjoint) transfers pay for
	// and benefit from this path at all.
	// HIER BEWUSST NICHT wiederholen, anders als im WAL-Schnellpfad
	// (shard_wiederholung.go). Der Unterschied steht direkt darueber: DIESER
	// Pfad haelt seine Shards ueber einen echten DB-Umlauf, der Blockierer ist
	// also selbst langsam und unbeschraenkt -- Warten wurde hier direkt
	// gemessen und war rund 2x schlechter als der Buendler. Im WAL-Pfad haelt
	// der Blockierer dagegen einen bekannten, beschraenkten Halt
	// (flushWALBatch, 47 ms), und dort lohnt das Warten.
	unlock, ok := cs.accounts.TryLockAddrs(from, to)
	if !ok {
		return 0, 0, false, nil // one or both shards contended -- let the batcher have it
	}
	defer unlock()

	fromAcc, ok := cs.accounts.GetLocked(from)
	if !ok {
		return 0, 0, false, nil
	}
	toAcc, ok := cs.accounts.GetLocked(to)
	if !ok {
		return 0, 0, false, nil
	}
	// First (and only) point where either account's fields are actually
	// read: both shard locks are held here, and every OTHER concurrent
	// call touching either address blocks on its own LockAddrs call until
	// this one's unlock() runs -- so these reads are synchronized against
	// every possible concurrent writer, not just this call's own earlier
	// existence pre-check.
	if effectiveBalance(fromAcc) != fromAcc.Balance || effectiveBalance(toAcc) != toAcc.Balance {
		return 0, 0, false, nil // demurrage would settle -> touches a pool address
	}
	// Ueberweisungsgebuehr obendrauf (ueberweisungsgebuehr.go). Sie beruehrt
	// keinen Topf: gutgeschrieben wird sie, wenn die Ueberweisung im Block steht.
	gebuehr := ueberweisungsGebuehrFuer(amount, fromAcc.Balance.Float())
	if fromAcc.Balance.Float() < amount+gebuehr {
		return 0, 0, true, fmt.Errorf("insufficient balance")
	}
	if cs.wuerdeKappenLocked(to, toAcc, toAcc.Balance.Float()+amount, capAmt, hasCapAmt) {
		return 0, 0, false, nil // would overflow the wealth cap -> touches a pool address
	}

	// Unter cs.mu.RLock und beiden Shard-Sperren: hoechstens
	// schnellpfadVerbindungFrist auf eine Verbindung warten (OFFEN Nr. 105,
	// Teil 3). Ohne Verbindung oder ohne Transaktion auf ihr nimmt der Weg
	// nicht teil, wie bei einem besetzten Shard: Geaendert ist bis hier
	// nichts, und der Buendler uebernimmt die Ueberweisung.
	tx, fertig, err := cs.transaktionMitVerbindungsfrist(schnellpfadVerbindungFrist)
	if err != nil {
		return 0, 0, false, nil
	}
	defer fertig()
	// Nach unlock() und fertig() angemeldet, laeuft es vor beiden: Paniert es
	// vom Beginn der Transaktion an, bis der Speicher wieder zur Datenbank
	// passt, startet der Knoten unter beiden Shard-Sperren neu
	// (schnellpfadFenster), vor dem Zurueckrollen in fertig.
	w := &schnellpfadFenster{wo: "transferConcurrent"}
	defer w.neustartBeiAbbruch()
	w.oeffnen(tx)
	ctx := withTx(context.Background(), tx)

	// Mutate scratch COPIES, never the live fromAcc/toAcc pointers; only
	// after every DB write and the commit itself have succeeded do the copies
	// replace them in cs.accounts (publish below) — so most failure paths
	// need no revert at all, since the live accounts were never touched.
	// The one thing a scratch copy does NOT protect is
	// updateAccountLeafLocked's mutation of cs.accountSetXOR (a global
	// field, folded in the moment a save succeeds, independent of which
	// struct pointer was passed to it) — revertAccountSetXOR below undoes
	// exactly that, for exactly the account(s) whose scratch save already
	// succeeded, whenever this function bails out after that point and
	// before the commit, or after a commit that surely wrote nothing
	// (errNichtFestgeschrieben). After any other commit error nothing is
	// undone: the node restarts (commitOderNeustart).
	fromScratch := *fromAcc
	toScratch := *toAcc
	fromLeafBefore := fromAcc.leafHash
	toLeafBefore := toAcc.leafHash
	fromSaved := false
	toSaved := false

	revertAccountSetXOR := func(leafAfter, leafBefore [32]byte) {
		cs.accountSetXORMu.Lock()
		xorInto(&cs.accountSetXOR, leafAfter)
		xorInto(&cs.accountSetXOR, leafBefore)
		cs.accountSetXORMu.Unlock()
	}
	abortWithRollback := func() {
		tx.Rollback()
		if fromSaved {
			revertAccountSetXOR(fromScratch.leafHash, fromLeafBefore)
		}
		if toSaved {
			revertAccountSetXOR(toScratch.leafHash, toLeafBefore)
		}
		w.schliessen()
	}

	fromScratch.Balance = fromScratch.Balance.Sub(NewDecimal(amount)).Sub(NewDecimal(gebuehr))
	touchActivity(&fromScratch)
	if err := cs.saveAccountToDBCtx(ctx, &fromScratch); err != nil {
		abortWithRollback()
		return 0, 0, true, fmt.Errorf("could not save sender account: %w", err)
	}
	fromSaved = true

	toScratch.Balance = toScratch.Balance.Add(NewDecimal(amount))
	// Empfangen startet die Uhr, es setzt sie nie zurueck -- dieselbe Regel,
	// die transferMutateLocked (der Pfad, auf den dieser hier zurueckfaellt)
	// mit startClockIfUnset befolgt. Hier stand touchActivity: welcher
	// Schnellpfad zustaendig war, entschied ueber die Demurrage-Uhr des
	// Empfaengers, und der nachspielende Knoten kam auf eine andere.
	// Siehe annahme_gegen_nachspielen_test.go.
	startClockIfUnset(&toScratch)
	if err := cs.saveAccountToDBCtx(ctx, &toScratch); err != nil {
		abortWithRollback()
		return 0, 0, true, fmt.Errorf("could not save recipient account: %w", err)
	}
	toSaved = true

	pendingTxTemplate.FromDemurrageLost = 0
	pendingTxTemplate.ToDemurrageLost = 0
	pendingTxTemplate.Amount = amount
	pendingTxTemplate.Gebuehr = gebuehr
	if err := savePendingTxExec(tx, pendingTxTemplate); err != nil {
		abortWithRollback()
		return 0, 0, true, fmt.Errorf("could not queue outbox tx: %w", err)
	}

	// Meldet der Commit einen Fehler, ist sein Ausgang in der Regel
	// unbekannt: commitOderNeustart startet den Knoten unter beiden
	// Shard-Sperren neu, ohne accountSetXOR oder die Datenbank anzufassen; der
	// Zweig danach laeuft nur, wenn atomicNeustart im Test ersetzt ist. Mit
	// errNichtFestgeschrieben ist sicher nichts festgeschrieben: zuruecknehmen
	// wie vor dem Commit.
	if err := commitOderNeustart(tx, "transferConcurrent"); err != nil {
		if errors.Is(err, errNichtFestgeschrieben) {
			abortWithRollback()
			return 0, 0, true, fmt.Errorf("commit failed, nothing committed (state mutation rolled back): %w", err)
		}
		w.schliessen()
		return 0, 0, true, fmt.Errorf("commit failed, outcome unknown (not rolled back): %w", err)
	}

	// Commit succeeded — publish: die Kopien ersetzen fromAcc und toAcc in
	// cs.accounts (SetLocked), die alten Konten bleiben, wie sie sind. Noch
	// unter beiden Shard-Sperren (unlock() steht oben im defer): Wer die
	// Shard-Sperren beider Konten nimmt, sieht beide alten oder beide neuen.
	// Ein Leser unter cs.mu.RLock ohne Shard-Sperre (readAccount) liest das
	// alte oder das neue Konto, jedes vollstaendig: Dieser Pfad schreibt in
	// keines, das er halten kann (siehe das Feld accounts in state.go).
	cs.accounts.SetLocked(from, &fromScratch)
	cs.accounts.SetLocked(to, &toScratch)

	cs.markEVMMirrorDirtyForAddrsLocked(from, to)
	w.schliessen()
	return 0, 0, true, nil
}

// wealthCapAmountLocked returns (avg*multiplier, true) if a wealth cap is
// currently in effect, or (0, false) if not (no humans registered yet —
// see getAverageBalanceLocked's own comment). Split out of
// enforceWealthCapLockedCtx purely so transferConcurrent's pre-check and
// its post-lock re-validation can reuse the exact same computation the
// slow path already does, without needing an account to check it against
// yet. Caller must hold cs.mu (read or write lock — this only reads).
func (cs *ChainState) wealthCapAmountLocked() (amt float64, ok bool) {
	avg := cs.getAverageBalanceLocked()
	if avg <= 0 {
		return 0, false
	}
	return float64(avg * cs.bootstrapMultiplierLocked()), true
}

// wuerdeKappenLocked sagt, ob enforceWealthCapLockedCtx ein Konto mit dem
// Kontostand stand kappen wuerde -- die EINE Vorpruefung, die alle
// Schnellpfade (Annahme und paralleles Nachspielen) vor dem langsamen Pfad
// ziehen. Lehnt sie ab, uebernimmt der langsame Pfad, der kappt.
//
// FIX (26.09.2026): die Schnellpfade verglichen nur den Kontostand mit der
// Grenze. enforceWealthCapLockedCtx zaehlt seit dem 20.08.2026 auch den Wert
// der LP-Anteile (lpValueLockedAEQ) -- ein Empfaenger mit 24.000 AEQ auf dem
// Konto und 2.000 AEQ im Pool wurde vom langsamen Pfad gekappt, von jedem
// Schnellpfad nicht. Das ist eine Spaltung: der annehmende Knoten (oder
// ein Knoten, der den Lauf parallel nachspielt) und ein seriell
// nachspielender Knoten kommen zu verschiedenen Kontostaenden und
// StateRoots. Belegt von TestSchnellpfade_KappenWieSeriellMitLPAnteilen.
//
// Die Ausnahme fuer Unternehmen (kein fester Deckel) bleibt hier bewusst
// unberuecksichtigt: eine Ablehnung zu viel kostet nur Tempo, nie Gleichheit.
// Caller must hold cs.mu (read or write).
func (cs *ChainState) wuerdeKappenLocked(addr string, acc *AccountState, stand, capAmt float64, hasCap bool) bool {
	if !hasCap || isTokenomicsPoolAddress(strings.ToLower(addr)) {
		return false
	}
	// Stufe 2: Gutschriften kappen nicht mehr (kappung_verteilt.go) -- kein
	// Grund fuer den langsamen Pfad.
	if cs.kappungVerschobenLocked() {
		return false
	}
	return stand+cs.lpValueLockedAEQ(acc) > capAmt
}

// markEVMMirrorDirtyForAddrsLocked is transferConcurrent's counterpart to
// transferLocked's cs.syncBalanceLocked(V7_CONTRACT_ADDR, from, to,
// validatorsPoolAddr, lpPoolAddr, ubiPoolAddr, treasuryPoolAddr) call —
// narrowed to just the two addresses this fast path actually touched (the
// four pool addresses are untouched by definition whenever this path was
// eligible at all). markEVMMirrorDirtyLocked is documented safe to call
// under any locking (or none) — see its own comment — so this needs no
// special treatment for running under cs.mu.RLock() instead of Lock().
func (cs *ChainState) markEVMMirrorDirtyForAddrsLocked(from, to string) {
	if cs.db == nil {
		return
	}
	cs.markEVMMirrorDirtyLocked(v7ContractAddrLower, from, to)
}
