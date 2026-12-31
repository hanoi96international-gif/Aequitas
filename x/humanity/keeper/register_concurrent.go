package keeper

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/lib/pq"
)

// schnellpfadVerbindungFrist: so lange wartet registerHumanConcurrent unter
// cs.mu.RLock auf eine Verbindung aus dem Pool, und so lange wartet ein Block
// vor cs.mu.Lock() hoechstens auf dieses Holen. Die Transaktion danach hat
// keine Frist ueber das Ganze (siehe registerHumanConcurrent); jede ihrer
// Anweisungen wartet hoechstens schnellpfadSperrFrist auf eine Sperre.
// Solange sie laeuft, haelt der Weg cs.mu.RLock, und ein Block wartet auch
// darauf. Ist der Pool voll, nimmt
// der Weg danach nicht teil, ohne etwas geaendert zu haben; der gesperrte Weg
// (RegisterHumanAtomic) holt seine Verbindung vor cs.mu.Lock(), nach einem
// Platz mit Frist (atomar_plaetze.go). Eine Sekunde ist ein Takt der
// Blockproduktion (BLOCK_TIME_VORGABE); eine freie Verbindung kommt sofort,
// eine neue zur eigenen Datenbank in Millisekunden.
const schnellpfadVerbindungFrist = time.Second

// schnellpfadSperrFrist: so lange wartet jede Anweisung der Transaktion von
// registerHumanConcurrent hoechstens auf eine Sperre der Datenbank (SET LOCAL
// lock_timeout), etwa auf die Zeile einer Adresse oder eines Nullifiers, die
// eine fremde, offene Transaktion haelt. Sonst begrenzte nur statement_timeout
// (fuenf Sekunden je Anweisung, NewChainState) dieses Warten unter
// cs.mu.RLock, je Anweisung neu. Zwei Sekunden wie die anderen Fristen fuer
// Sperren (checkpointMitSpeichern) und laenger als schnellpfadVerbindungFrist.
// Der COMMIT wartet auf keine Zeilensperre; die Frist trifft ihn nicht.
const schnellpfadSperrFrist = 2 * time.Second

// sperreAbgelaufen: err meldet, dass eine Anweisung laenger als lock_timeout
// auf eine Sperre wartete (SQLSTATE 55P03, lock_not_available).
func sperreAbgelaufen(err error) bool {
	var pqErr *pq.Error
	return errors.As(err, &pqErr) && pqErr.Code == "55P03"
}

// fremdeSperre: err kommt daher, dass eine andere Transaktion etwas haelt. Die
// Frist lief ab (sperreAbgelaufen), oder beide warteten aufeinander und Postgres
// brach diese ab (SQLSTATE 40P01, deadlock_detected). In beiden Faellen ist
// sicher nichts festgeschrieben, und ein neuer Versuch kann gelingen.
func fremdeSperre(err error) bool {
	var pqErr *pq.Error
	return sperreAbgelaufen(err) || errors.As(err, &pqErr) && pqErr.Code == "40P01"
}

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
// Unlike Transfer, registration can also target a genuinely COLD address
// (the common case: a brand-new user's very first chain interaction) --
// excluding cold addresses the way transferConcurrent does would make this
// path nearly useless in practice. Steht die Adresse nicht im Speicher,
// liest der Weg deshalb in seiner eigenen Transaktion, unter der
// Shard-Sperre, ob es ihre Zeile in chain_accounts gibt und ob sie ein Mensch
// ist. Nur ohne Zeile legt er ein neues Konto an; vorher beansprucht er die
// Adresse mit INSERT ... ON CONFLICT DO NOTHING. Eine Zeile ohne Mensch
// (Version 0 ueberschriebe sie beim Speichern, saveAccountToDBCtx) laedt der
// gesperrte Weg (ensureAccountLoadedCtx unter cs.mu.Lock()). Die Verbindung
// fuer die Transaktion holt der Weg unter cs.mu.RLock hoechstens
// schnellpfadVerbindungFrist lang; eine andere Abfrage ueber den Pool macht
// er nicht.
//
// Returns (applied, err):
//   - applied=false: this path was not eligible (would touch a pool address
//     via the wealth cap, no connection from the pool within
//     schnellpfadVerbindungFrist, a cold address that has a row and is not
//     human, a cold address whose row another writer committed after the
//     check, a real DB error while checking cold-address state) -- the
//     caller MUST fall back to the slow, cs.mu.Lock()-based
//     RegisterHumanAtomic path. err is always nil in this case; nothing was
//     changed.
//   - applied=true, err!=nil: the fast path genuinely ran and genuinely
//     failed (already registered, nullifier reused by a different wallet,
//     a real DB error before the commit, a lock it waited on longer than
//     schnellpfadSperrFrist) -- a real error for the caller to surface.
//     Nothing was changed. Nach einer abgelaufenen Sperre nimmt auch der
//     gesperrte Weg nicht teil: Er wartete sonst unter cs.mu.Lock() noch
//     einmal auf dieselbe Sperre. "Already registered" is always errSchonRegistriert, as on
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

	// Vorpruefung: Ein Konto im Speicher, das schon Mensch ist, weist der Weg
	// sofort ab, ohne Shard-Sperre und ohne Datenbank. Fuer ein kaltes Konto
	// fragt er erst in seiner Transaktion (unten).
	if warmAcc, warm := cs.accounts.Get(address); warm && warmAcc.IsHuman {
		return true, errSchonRegistriert
	}

	// Wealth-cap pre-check: Ohne cs.useDB laeuft es mit Range ueber jeden
	// Shard (humanCountLocked), darum vor TryLockAddrs unten, nie danach --
	// dieselbe Ueberlegung wie beim Aufruf von wealthCapAmountLocked in
	// transferConcurrent.
	capAmt, hasCapAmt := cs.wealthCapAmountLocked()
	if hasCapAmt && 1000 > capAmt {
		return false, nil // the flat 1,000 AEQ grant alone exceeds the cap -> touches a pool address
	}

	// Die Verbindung fuer die Transaktion, hoechstens
	// schnellpfadVerbindungFrist lang. Die Frist gilt nur dem Warten auf sie:
	// Die Transaktion beginnt unten mit context.Background(). Mit einer Frist
	// ueber die ganze Transaktion (cs.db.BeginTx mit Frist) meldete tx.Commit
	// nach ihrem Ablauf einen Fehler, ohne COMMIT zu senden, und
	// commitOderNeustart startete den Knoten neu. conn.Close ist vor der
	// Shard-Sperre und schnellpfadFenster angemeldet und laeuft deshalb nach
	// ihnen, wenn die Transaktion beendet ist: Solange sie offen ist, wartete
	// Close auf sie.
	vctx, vabbruch := context.WithTimeout(context.Background(), schnellpfadVerbindungFrist)
	conn, err := cs.db.Conn(vctx)
	vabbruch()
	if err != nil {
		return false, nil
	}
	defer conn.Close()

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

	tx, err := conn.BeginTx(context.Background(), nil)
	if err != nil {
		return true, fmt.Errorf("could not begin concurrent registration transaction: %w", err)
	}
	w.oeffnen(tx)
	ctx := withTx(context.Background(), tx)

	leafBefore := acc.leafHash // zero value for a genuinely new account -- accountLeaf's own contract
	saved := false
	nullifierNeu := "" // kanonisch; nur gesetzt, wenn dieser Aufruf ihn neu eintrug
	abortWithRollback := func() {
		// Den neuen Nullifier vor dem Rollback aus den Summen der StateRoot
		// (nullifierAusrechnen) und cs.nullifiers nehmen: Solange die
		// Transaktion offen ist, haelt ihre Zeile jede andere Registrierung mit demselben Nullifier in der
		// Datenbank auf, und niemand sonst aendert ihn im Speicher. Nach einem
		// Commit, der sicher nichts festschrieb (errNichtFestgeschrieben), ist
		// die Transaktion schon verworfen, und eine andere Registrierung kann
		// den Nullifier inzwischen eingetragen haben. Die Summen stimmen
		// dann trotzdem: Jedes Eintragen und jedes Herausnehmen rechnet ihn
		// einmal ein. Der geloeschte Eintrag in cs.nullifiers fuehrt nur dazu,
		// dass die naechste Abfrage die Tabelle liest.
		if nullifierNeu != "" {
			cs.nullifiersMu.Lock()
			cs.nullifierAusrechnen(nullifierNeu, address)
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

	// Jede Anweisung danach wartet hoechstens schnellpfadSperrFrist auf eine
	// Sperre; laeuft die Frist ab, meldet sie einen Fehler, und der Weg nimmt
	// alles zurueck (abortWithRollback). SET LOCAL gilt nur in dieser
	// Transaktion; die Verbindung geht ohne die Frist in den Pool zurueck.
	if _, err := tx.Exec(fmt.Sprintf(`SET LOCAL lock_timeout = '%dms'`, schnellpfadSperrFrist.Milliseconds())); err != nil {
		abortWithRollback()
		return true, fmt.Errorf("could not bound lock waits of concurrent registration: %w", err)
	}

	// Kaltes Konto: Gibt es seine Zeile? Gelesen in der Transaktion, auf
	// ihrer Verbindung, unter cs.mu.RLock und der Shard-Sperre: Kein Block
	// und kein anderer Schnellpfad aendert die Zeile bis zum Commit. Ein
	// Mensch ist schon registriert. Eine Zeile ohne Mensch (oder ein
	// Lesefehler) geht an den gesperrten Weg: Das neue Konto mit Version 0
	// ueberschriebe die Zeile (UPSERT in saveAccountToDBCtx) samt Kontostand,
	// Nonces und Uhren, und das Blatt der alten Zeile bliebe in accountSetXOR.
	//
	// Ohne Zeile beansprucht der Weg die Adresse, bevor er schreibt: Das
	// INSERT ... ON CONFLICT DO NOTHING legt eine Zeile mit den Vorgaben der
	// Spalten an, die saveAccountToDBCtx danach fuellt (Version 1). Hat ein
	// Schreiber ohne diese Sperren (etwa ein anderer Prozess an derselben
	// Datenbank) die Zeile seit dem SELECT festgeschrieben, legt es nichts an,
	// und der gesperrte Weg uebernimmt. Ist dessen Zeile noch nicht
	// festgeschrieben, wartet das INSERT auf das Ende seiner Transaktion,
	// hoechstens schnellpfadSperrFrist lang; danach ist es ein Fehler, und der
	// gesperrte Weg uebernimmt nicht.
	if !existed {
		var mensch bool
		err := tx.QueryRow(`SELECT is_human FROM chain_accounts WHERE lower(address) = $1`, address).Scan(&mensch)
		switch {
		case errors.Is(err, sql.ErrNoRows):
		case err == nil && mensch:
			abortWithRollback()
			return true, errSchonRegistriert
		default:
			abortWithRollback()
			return false, nil
		}
		res, err := tx.Exec(`INSERT INTO chain_accounts (address) VALUES ($1) ON CONFLICT (address) DO NOTHING`, address)
		var angelegt int64
		if err == nil {
			angelegt, err = res.RowsAffected()
		}
		if sperreAbgelaufen(err) {
			abortWithRollback()
			return true, fmt.Errorf("address is locked by another transaction: %w", err)
		}
		if err != nil || angelegt != 1 {
			abortWithRollback()
			return false, nil
		}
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
