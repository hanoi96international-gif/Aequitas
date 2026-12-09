package keeper

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// registerHumanConcurrent is SCALING_ARCHITECTURE.md Phase 8's first slice:
// the same shard-locked, non-blocking-lock treatment transferConcurrent
// (Phase 5) gave the transfer path, applied to registration. Runs under
// cs.mu.RLock() plus one per-shard account lock (see
// shardedAccounts.TryLockAddrs) instead of cs.mu.Lock()'s full exclusivity,
// so registrations can happen genuinely in parallel with each other and
// with concurrent transfers, as long as their touched addresses don't
// collide.
//
// Registration is structurally DIFFERENT from Transfer in one important
// way Transfer never had to deal with: every eligible registration touches
// two pieces of truly global state unconditionally, not as an edge case --
// cs.humanCount (every registration increments it) and, when the caller
// supplies a nullifier, cs.nullifierSetXOR/cs.nullifiers (every proof-based
// registration writes one). Unlike the four tokenomics pool addresses
// (which most transfers never touch, so excluding those cases still left
// the fast path useful for the common case), these can't be excluded --
// they're the rule, not the exception. Both are protected by their own
// small dedicated mutexes (humanCountMu, nullifiersMu -- see their own
// field comments in state.go), the same accountSetXORMu pattern Phase 5
// already established, so acquiring them here is cheap and uncontended
// relative to every existing cs.mu.Lock()-based caller.
//
// Unlike Transfer, registration can also target an address with no account
// in memory (the common case: a brand-new user's very first chain
// interaction) -- excluding those the way transferConcurrent does would make
// this path nearly useless in practice, so this function does its own
// lightweight Postgres existence check for such an address instead of
// unconditionally bailing. It takes part only if the address has no row:
// this path creates a new account and never loads one, so for a cold address
// that already has a row (more accounts than the node loads at startup,
// maxInMemAccounts) it bails, and the slow path loads the row. That check is
// a plain read (no cs.accounts shard lock touched), safe to run at any point
// under cs.mu.RLock() without the Range-before-TryLockAddrs ordering
// constraint that transferConcurrent's comment on its wealthCapAmountLocked
// call describes.
//
// Returns (applied, err):
//   - applied=false: this path was not eligible (would touch a pool address
//     via the wealth cap, a cold address that already has a row, a real DB
//     error while checking cold-address state) -- the caller MUST fall back
//     to the slow, cs.mu.Lock()-based RegisterHumanAtomic path. err is
//     always nil in this case; nothing was attempted.
//   - applied=true, err!=nil: the fast path genuinely ran and genuinely
//     failed (already registered, nullifier reused by a different wallet,
//     a real DB error before the commit) -- a real error for the caller to
//     surface. "Already registered" is always errSchonRegistriert, as on
//     the slow path; callers tell it apart with errors.Is, never by its
//     text. If the commit itself reports an error, the node restarts
//     instead (commitOderNeustart); that error comes back only in tests.
//     A commit that surely wrote nothing (errNichtFestgeschrieben) is the
//     exception: it is undone like an error before the commit, and its
//     error comes back.
//   - applied=true, err==nil: success.
//
// NOT staging-validated, same status as every other Phase 5/7 fast path
// this session built -- see transfer_concurrent.go's own doc comment for
// what that means and why.
func (cs *ChainState) registerHumanConcurrent(address string, pendingTx Transaction) (applied bool, err error) {
	if cs.db == nil {
		return false, nil
	}
	address = strings.ToLower(address)

	cs.mu.RLock()
	defer cs.mu.RUnlock()

	// Pre-check: already registered? Fast, lock-free reject either from a
	// warm account or (for a cold one) a direct, read-only Postgres check --
	// exactly the fact ensureAccountLoadedCtx would establish for the slow
	// path, but without that function's cs.accounts.Set (which needs the
	// shard lock, acquired further down instead).
	warmAcc, warm := cs.accounts.Get(address)
	if warm {
		if warmAcc.IsHuman {
			return true, errSchonRegistriert
		}
	} else {
		var isHuman bool
		err := cs.db.QueryRow(`SELECT is_human FROM chain_accounts WHERE lower(address) = $1`, address).Scan(&isHuman)
		if err != nil && err != sql.ErrNoRows {
			return false, nil // DB hiccup -- bail to the slow, proven path rather than guess
		}
		if err == nil && isHuman {
			return true, errSchonRegistriert
		}
		if err == nil {
			// Kalt mit Zeile: Dieser Weg legt unten nur ein neues Konto an.
			// Ueber die Zeile gespeichert, gingen ihr Stand, ihre Nonces und
			// Uhren verloren, und ihr Blatt bliebe in accountSetXOR. Der
			// gesperrte Weg laedt die Zeile (ensureAccountLoadedCtx).
			return false, nil
		}
	}

	// Wealth-cap pre-check: Ohne cs.useDB laeuft es mit Range ueber jeden
	// Shard (humanCountLocked), darum vor TryLockAddrs unten, nie danach --
	// dieselbe Ueberlegung wie beim Aufruf von wealthCapAmountLocked in
	// transferConcurrent.
	capAmt, hasCapAmt := cs.wealthCapAmountLocked()
	if hasCapAmt && 1000 > capAmt {
		return false, nil // the flat 1,000 AEQ grant alone exceeds the cap -> touches a pool address
	}

	unlock, ok := cs.accounts.TryLockAddrs(address)
	if !ok {
		return false, nil
	}
	defer unlock()
	// Nach unlock() angemeldet, laeuft es davor: Paniert es vom Beginn der
	// Transaktion an, bis der Speicher wieder zur Datenbank passt, startet der
	// Knoten unter der Shard-Sperre neu (schnellpfadFenster).
	w := &schnellpfadFenster{wo: "registerHumanConcurrent"}
	defer w.neustartBeiAbbruch()

	acc, existed := cs.accounts.GetLocked(address)
	if existed {
		if acc.IsHuman {
			return true, errSchonRegistriert
		}
	} else {
		acc = &AccountState{Address: address}
	}

	// Mutate a scratch COPY, never the live acc pointer; only after the whole
	// DB transaction has committed does the copy replace acc in cs.accounts
	// (publish below) -- same "scratch copy, publish only on success"
	// pattern transferConcurrent uses, for the same reason: unlike
	// transferConcurrentWAL (whose durability point, a WAL append, comes
	// BEFORE any mutation), this path's durability point is the Postgres
	// commit below, which can still fail after real work is done. Before
	// the commit, and after a commit that surely wrote nothing
	// (errNichtFestgeschrieben), abortWithRollback undoes accountSetXOR and a
	// nullifier this call added; if the commit reports any other error, the
	// node restarts (commitOderNeustart).
	scratch := *acc
	scratch.IsHuman = true
	scratch.Balance = scratch.Balance.Add(NewDecimal(1000))
	touchActivity(&scratch)
	// Ab dem Stichtag ist die Registrierung der erste Lebensnachweis
	// (lebensnachweis.go) -- nach RegAt, wie im gesperrten Pfad und beim
	// Nachspielen.
	if z := lebensnachweisRegZeit(pendingTx.RegAt, nowUnix()); z > scratch.LebensnachweisAm {
		scratch.LebensnachweisAm = z
	}

	// Re-validate the cap authoritatively under lock: the pre-check above
	// ran without holding the shard lock, so this address's balance (if it
	// already existed, e.g. received a transfer before ever registering)
	// could have changed in the gap.
	if cs.wuerdeKappenLocked(scratch.Address, &scratch, scratch.Balance.Float(), capAmt, hasCapAmt) {
		return false, nil
	}

	tx, err := cs.db.Begin()
	if err != nil {
		return true, fmt.Errorf("could not begin concurrent registration transaction: %w", err)
	}
	w.oeffnen(tx)
	ctx := withTx(context.Background(), tx)

	leafBefore := acc.leafHash // zero value for a genuinely new account -- accountLeaf's own contract
	saved := false
	nullifierNeu := "" // kanonisch; nur gesetzt, wenn dieser Aufruf ihn neu eintrug
	abortWithRollback := func() {
		// Den neuen Nullifier vor dem Rollback aus nullifierSetXOR und
		// cs.nullifiers nehmen: Solange die Transaktion offen ist, haelt ihre
		// Zeile jede andere Registrierung mit demselben Nullifier in der
		// Datenbank auf, und niemand sonst aendert ihn im Speicher. Nach einem
		// Commit, der sicher nichts festschrieb (errNichtFestgeschrieben), ist
		// die Transaktion schon verworfen, und eine andere Registrierung kann
		// den Nullifier inzwischen eingetragen haben. nullifierSetXOR stimmt
		// dann trotzdem: Jedes Eintragen und jedes Herausnehmen rechnet ihn
		// einmal ein. Der geloeschte Eintrag in cs.nullifiers fuehrt nur dazu,
		// dass die naechste Abfrage die Tabelle liest.
		if nullifierNeu != "" {
			cs.nullifiersMu.Lock()
			xorInto(&cs.nullifierSetXOR, nullifierLeaf(nullifierNeu))
			delete(cs.nullifiers, nullifierNeu)
			cs.nullifiersMu.Unlock()
		}
		tx.Rollback()
		if saved {
			cs.accountSetXORMu.Lock()
			xorInto(&cs.accountSetXOR, scratch.leafHash)
			xorInto(&cs.accountSetXOR, leafBefore)
			cs.accountSetXORMu.Unlock()
		}
		w.schliessen()
	}

	if err := cs.saveAccountToDBCtx(ctx, &scratch); err != nil {
		abortWithRollback()
		return true, fmt.Errorf("could not save account: %w", err)
	}
	saved = true

	if pendingTx.Nullifier != "" {
		kanon, neu, err := cs.saveNullifierNeu(ctx, pendingTx.Nullifier, address)
		if err != nil {
			abortWithRollback()
			return true, err
		}
		if neu {
			nullifierNeu = kanon
		}
	}

	pendingTx.Wallet = address
	if err := savePendingTxExec(cs.dbExecCtx(ctx), pendingTx); err != nil {
		abortWithRollback()
		return true, fmt.Errorf("could not queue outbox tx: %w", err)
	}

	// Meldet der Commit einen Fehler, ist sein Ausgang in der Regel
	// unbekannt: commitOderNeustart startet den Knoten unter der Shard-Sperre
	// neu, ohne accountSetXOR, den Nullifier oder die Datenbank anzufassen;
	// der Zweig danach laeuft nur, wenn atomicNeustart im Test ersetzt ist.
	// Mit errNichtFestgeschrieben ist sicher nichts festgeschrieben:
	// zuruecknehmen wie vor dem Commit.
	if err := commitOderNeustart(tx, "registerHumanConcurrent"); err != nil {
		if errors.Is(err, errNichtFestgeschrieben) {
			abortWithRollback()
			return true, fmt.Errorf("commit failed, nothing committed (state mutation rolled back): %w", err)
		}
		w.schliessen()
		return true, fmt.Errorf("commit failed, outcome unknown (not rolled back): %w", err)
	}

	// Commit succeeded -- publish: die Kopie ersetzt das Konto in
	// cs.accounts (SetLocked), ein altes bleibt, wie es ist. Noch unter der
	// Shard-Sperre (unlock() steht oben im defer). Ein Leser unter
	// cs.mu.RLock ohne Shard-Sperre (readAccount) liest das alte oder das
	// neue Konto, jedes vollstaendig; geschrieben wird keines, das er halten
	// kann (siehe das Feld accounts in state.go).
	cs.accounts.SetLocked(address, &scratch)

	// humanCountMu/nullifiersMu: see their own field comments in state.go --
	// this is the concurrent path those mutexes exist for.
	cs.humanCountMu.Lock()
	cs.humanCount++
	cs.humanCountMu.Unlock()

	cs.markEVMMirrorDirtyLocked(v7ContractAddrLower, address)
	w.schliessen()

	fmt.Printf("[STATE] ✓ Human registered (concurrent path): %s | Balance: %.2f AEQ\n", address, scratch.Balance.Float())
	return true, nil
}
