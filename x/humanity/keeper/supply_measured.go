package keeper

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/lib/pq"
)

// MeasuredTotalAEQ sums what the ledger actually holds: every account's balance
// plus the AMM's AEQ reserve.
//
// WHY THIS EXISTS (audit 2026-08-15). TotalSupply() does not measure anything —
// it returns humanCount x 1000, the protocol's rule, and its own comment
// dismissed any divergence from the ledger as "floating-point drift from swap
// fees and demurrage calculations". Measured from both validators' own
// databases, byte-identically on each:
//
//	total AEQ in existence   15,305.278004
//	humans x 1000            15,000
//	difference                  +305.278004   (2.04%)
//
// Float64 drift across fifteen accounts is on the order of 1e-10. Being wrong
// by nine orders of magnitude is what let a real 2% gap sit behind a
// plausible-sounding explanation, and /api/status kept publishing the rule as
// though it were the count.
//
// The gap is not growing: re-measured twenty minutes and ~1,200 blocks later,
// to the last micro-AEQ. Every money-moving path is held to conservation by
// TestSupplyConservation_* (transfer, the V7 fee path, swaps both directions,
// add/remove liquidity, demurrage settlement, the wealth cap, and the validator
// and LP rounds), and they pass — so this is a scar from an earlier incident
// rather than a live leak. This project has had several candidates, the
// clearest being the 2026-07-25 WAL-plus-resync corruption that re-applied
// history and drove 74 accounts negative.
//
// Publishing the measurement next to the rule turns an invisible 2% into a
// number someone can watch. If it ever starts moving, that is a live mint and
// the conservation tests above are the place to look.
//
// Cached briefly: this is one SUM over chain_accounts, which is cheap at
// today's size and a sequential scan at a million. The health endpoint it feeds
// is polled, not hammered, and a minute-stale figure answers the question it
// exists to answer just as well.
const measuredSupplyTTL = 60 * time.Second

// FIX (2026-08-15, same day, my own regression): the mutex used to live INSIDE
// this struct, and the code below refreshed the cache by assigning a whole new
// struct value — which overwrote the held, locked mutex with a fresh, unlocked
// one. The deferred Unlock then released a mutex that was no longer locked, and
// Go answers that with `fatal error: sync: unlock of unlocked mutex`, which is
// NOT recoverable: it terminates the process. Every single call to
// /api/health/combined therefore killed the node, and the deploy verification
// step added earlier today polls exactly that endpoint.
//
// The lock is a separate variable now, so the whole-struct assignment that
// caused this cannot reach it. Guarding a value with a mutex stored beside the
// value it guards is only safe if the value is never replaced wholesale — and
// the safe arrangement is the one where the unsafe version does not compile
// into something plausible.
var (
	measuredSupplyMu    sync.Mutex
	measuredSupplyCache struct {
		value   float64
		ok      bool
		err     string
		fetched time.Time
	}
	// measuredSupplyLaeuft: die laufende Messung, hoechstens eine; nil, wenn
	// keine laeuft. Geschuetzt von measuredSupplyMu.
	measuredSupplyLaeuft *supplyMessung
)

// supplyMessung: eine Messung und ihr Ergebnis, lesbar, sobald fertig
// geschlossen ist.
type supplyMessung struct {
	fertig chan struct{}
	total  float64
	ok     bool
	reason string
}

// supplyMessFrist: so lange darf eine Messung dauern, auch das Warten auf eine
// Verbindung. Jede ihrer beiden Abfragen begrenzt statement_timeout (5 s).
// Laenger dauert sie nur auf einer Verbindung, auf der die Datenbank gar nicht
// mehr antwortet: lib/pq liest dann weiter, bis die Verbindung endet. So lange
// ist die Geldmenge nicht messbar, und das Log nennt keinen Grund.
const supplyMessFrist = 10 * time.Second

// supplyNichtMessbar steht in der oeffentlichen Antwort, wenn die Summe nicht
// zu lesen war. Der Fehler der Datenbank steht nur im Log.
const supplyNichtMessbar = "could not sum chain_accounts and the pool reserve — see the [SUPPLY] lines in the node log"

// MeasuredTotalAEQ returns the summed ledger total, whether it could be
// measured at all, and — when it could not — why. It never fabricates a number
// on failure: a caller that cannot tell "0 AEQ" from "the query failed" is the
// exact defect this whole audit kept finding. The reason is a fixed text,
// because /api/status and /api/health/combined publish it; the database's own
// error goes to the node log only.
//
// Es wartet nur so lange wie ctx. Die Messung selbst haengt nicht an ctx: Sie
// laeuft weiter, zur Zeit hoechstens eine, und die naechste Anfrage bekommt ihr
// Ergebnis. Sonst waere eine Summe, die laenger dauert als eine Anfrage wartet,
// nie messbar, und jede Anfrage begaenne sie von vorn.
func (cs *ChainState) MeasuredTotalAEQ(ctx context.Context) (total float64, ok bool, reason string) {
	if cs.db == nil {
		return 0, false, "no database configured"
	}
	m, laeuft := cs.supplyMessungHolen()
	if !laeuft {
		return m.total, m.ok, m.reason
	}
	select {
	case <-m.fertig:
		return m.total, m.ok, m.reason
	case <-ctx.Done():
		return 0, false, supplyNichtMessbar
	}
}

// supplyMessungHolen: die gemerkte Messung, wenn sie juenger als
// measuredSupplyTTL ist; sonst die laufende (laeuft), und laeuft keine, eine neue.
func (cs *ChainState) supplyMessungHolen() (m *supplyMessung, laeuft bool) {
	measuredSupplyMu.Lock()
	defer measuredSupplyMu.Unlock()
	if c := &measuredSupplyCache; !c.fetched.IsZero() && time.Since(c.fetched) < measuredSupplyTTL {
		return &supplyMessung{total: c.value, ok: c.ok, reason: c.err}, false
	}
	if measuredSupplyLaeuft == nil {
		m := &supplyMessung{fertig: make(chan struct{}), reason: supplyNichtMessbar}
		measuredSupplyLaeuft = m
		SafeGoroutine("supply-messung", func() { cs.supplyMessen(m) })
	}
	return measuredSupplyLaeuft, true
}

// supplyMessen misst fuer alle, die auf m warten, und merkt das Ergebnis, auch
// einen Fehler der Datenbank: Sonst fragte sie jede Anfrage neu. Lief nur
// supplyMessFrist ab, merkt es nichts; dann war der Pool voll, und die naechste
// Anfrage misst neu. Die Wartenden kommen auch nach einer Panik frei.
func (cs *ChainState) supplyMessen(m *supplyMessung) {
	ctx, abbruch := context.WithTimeout(context.Background(), supplyMessFrist)
	defer abbruch()
	merken := false
	defer func() {
		measuredSupplyMu.Lock()
		defer measuredSupplyMu.Unlock()
		if merken {
			// Field-wise, never a whole-struct assignment — see the var block above.
			measuredSupplyCache.value = m.total
			measuredSupplyCache.ok = m.ok
			measuredSupplyCache.err = m.reason
			measuredSupplyCache.fetched = time.Now()
		}
		measuredSupplyLaeuft = nil
		close(m.fertig)
	}()
	total, err := cs.aeqSummieren(ctx)
	if err != nil {
		lesefehlerMelden(ctx, "[SUPPLY] could not measure the total", err)
		merken = ctx.Err() == nil
		return
	}
	m.total, m.ok, m.reason, merken = total, true, "", true
}

// lesefehlerAbstand: hoechstens so oft steht dieselbe Stelle im Log.
const lesefehlerAbstand = time.Minute

var (
	lesefehlerMu sync.Mutex
	// lesefehlerZuletzt: Stelle -> letzte Meldung. Die Stellen sind feste Texte
	// im Code, die Karte waechst also nicht.
	lesefehlerZuletzt = map[string]time.Time{}
)

// lesefehlerMelden schreibt den Lesefehler einer oeffentlichen Auskunft ins Log,
// je Stelle (was, ein fester Text) hoechstens einmal in lesefehlerAbstand: Die
// Anfragen kommen von Fremden, und die Zeilen gleichen sich. Hat der
// Aufrufer selbst abgebrochen (ctx), ist das kein Fehler der Datenbank, und es
// steht nichts im Log.
func lesefehlerMelden(ctx context.Context, was string, err error) {
	if errors.Is(ctx.Err(), context.Canceled) {
		return
	}
	lesefehlerMu.Lock()
	defer lesefehlerMu.Unlock()
	if letzte, ok := lesefehlerZuletzt[was]; ok && time.Since(letzte) < lesefehlerAbstand {
		return
	}
	lesefehlerZuletzt[was] = time.Now()
	fmt.Printf("%s: %v\n", was, err)
}

// aeqSummieren: alle Guthaben samt Staffelrest und die AEQ-Reserve des Pools.
func (cs *ChainState) aeqSummieren(ctx context.Context) (float64, error) {
	var accounts float64
	// WP 2: der noch nicht freigegebene Staffelrest ist geschoepftes Geld ohne
	// Guthaben (grant_staffel.go) -- er zaehlt zur Geldmenge, sonst saehe eine
	// gestaffelte Registrierung wie eine Luecke aus.
	if err := cs.db.QueryRowContext(ctx, `SELECT COALESCE(sum(balance), 0) + COALESCE(sum(grant_staged_rest), 0) FROM chain_accounts`).Scan(&accounts); err != nil {
		return 0, fmt.Errorf("chain_accounts: %w", err)
	}
	reserve, err := cs.aeqReserveLesen(ctx)
	if err != nil {
		return 0, err
	}
	return accounts + reserve, nil
}

// aeqReserveLesen: die AEQ-Reserve des Pools. The pool row is absent on a node
// that has never had liquidity; that is a zero reserve, not a failure. Jeder
// andere Fehler kommt als Fehler zurueck: Eine Reserve von 0 saehe sonst aus
// wie fehlendes Geld.
func (cs *ChainState) aeqReserveLesen(ctx context.Context) (reserve float64, err error) {
	err = cs.db.QueryRowContext(ctx, `SELECT COALESCE(reserve_aeq, 0) FROM liquidity_pool WHERE id = 1`).Scan(&reserve)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("liquidity_pool: %w", err)
	}
	return reserve, nil
}

// SupplyReconciliation reports the rule, the measurement and the gap between
// them in one place, for /api/health/combined. Es wartet nur so lange wie ctx.
func (cs *ChainState) SupplyReconciliation(ctx context.Context) map[string]interface{} {
	claimed := cs.TotalSupply()
	out := map[string]interface{}{
		"claimed_humans_x_1000": fmt.Sprintf("%.6f", claimed),
	}
	measured, ok, reason := cs.MeasuredTotalAEQ(ctx)
	if !ok {
		out["measured"] = nil
		out["measured_error"] = reason
		return out
	}
	out["measured"] = fmt.Sprintf("%.6f", measured)
	difference := measured - claimed
	out["difference"] = fmt.Sprintf("%+.6f", difference)
	// Anything past a micro-AEQ is structural, not arithmetic: balances are
	// stored as micro-integers, so a correct implementation is exact.
	out["reconciled"] = difference < 1e-6 && -difference < 1e-6

	// Tell the KNOWN gap apart from a NEW one.
	//
	// Without this the field above reads "+305.278" for as long as the old
	// excess sits in the AMM reserve, and it would go on reading roughly that
	// if a fresh bug minted another five AEQ tomorrow. A number that is always
	// wrong stops being read -- and this is the one number that says whether
	// the currency's central promise still holds.
	//
	// Seit dem 26.08.2026 ist die Baseline 0: der Ueberschuss von damals wurde
	// abgetragen (pool_correction.go), und beide Knoten melden seither
	// reconciled=true. Jede Abweichung nach oben ist ab jetzt frisch
	// geschoepftes Geld -- es gibt nichts mehr, an dem sie sich verstecken
	// koennte.
	baseline := knownSupplyGapAEQ()
	beyond := difference - baseline
	out["known_gap_baseline"] = fmt.Sprintf("%.6f", baseline)
	out["beyond_known_gap"] = fmt.Sprintf("%+.6f", beyond)
	alarm, reason := supplyAlarm(difference, baseline)
	out["supply_alarm"] = alarm
	if alarm {
		out["supply_alarm_reason"] = reason
	}

	// The breakdown that tells the two explanations apart.
	//
	// A positive difference means either AEQ was created, or fewer humans are
	// counted than were granted 1,000. Those need opposite responses, and the
	// numbers below separate them without anyone needing shell access to the
	// database — which is what has kept the live +305.278 unexplained since
	// 2026-08-15.
	//
	//   humans ~= claimed        the humans hold what they were granted, so a
	//                            gap lives somewhere else
	//   non_humans ~= difference the AEQ sits in accounts no longer counted as
	//                            people: deregistered, or never marked human
	//   pools carry it           it is fee revenue in the tokenomics pools,
	//                            which is granted money that merely moved
	//   none of the above        something created it
	if parts, err := cs.supplyBreakdown(ctx); err == nil {
		out["breakdown"] = parts
	} else {
		lesefehlerMelden(ctx, "[SUPPLY] breakdown failed", err)
		out["breakdown_error"] = "could not read the breakdown — see the [SUPPLY] lines in the node log"
	}
	return out
}

// supplyBreakdown splits the measured total by where the AEQ actually sits.
func (cs *ChainState) supplyBreakdown(ctx context.Context) (map[string]string, error) {
	if cs.db == nil {
		return nil, fmt.Errorf("no database configured")
	}
	var humans, nonHumans, pools float64
	var nonHumanAccounts, humanAccounts int

	// The human COUNT straight from the ledger, next to the counter the rule is
	// computed from.
	//
	// TotalSupply is humanCountLocked x 1,000, and that counter is seeded by a
	// full scan once and then maintained incrementally. An incremental counter
	// that drifts low makes the claimed supply too small, and the gap looks
	// exactly like minted money while nothing was minted at all. Comparing it
	// against COUNT(*) is one query and rules that out — or finds it.
	if err := cs.db.QueryRowContext(ctx,
		`SELECT COALESCE(sum(balance),0) + COALESCE(sum(grant_staged_rest),0), count(*) FROM chain_accounts WHERE is_human = true`,
	).Scan(&humans, &humanAccounts); err != nil {
		return nil, err
	}
	if err := cs.db.QueryRowContext(ctx,
		`SELECT COALESCE(sum(balance),0), count(*) FROM chain_accounts
		 WHERE is_human = false AND balance > 0`).Scan(&nonHumans, &nonHumanAccounts); err != nil {
		return nil, err
	}
	if err := cs.db.QueryRowContext(ctx,
		`SELECT COALESCE(sum(balance),0) FROM chain_accounts WHERE lower(address) = ANY($1)`,
		pq.Array([]string{ubiPoolAddr, lpPoolAddr, validatorsPoolAddr, treasuryPoolAddr}),
	).Scan(&pools); err != nil {
		return nil, err
	}
	reserve, err := cs.aeqReserveLesen(ctx)
	if err != nil {
		return nil, err
	}

	// What the rule would claim if it counted the ledger instead of the
	// incremental counter. If this differs from claimed_humans_x_1000, the
	// counter has drifted and the "excess" is arithmetic, not creation.
	claimedFromLedger := float64(humanAccounts) * 1000

	return map[string]string{
		"human_accounts":     fmt.Sprintf("%d", humanAccounts),
		"claimed_if_counted": fmt.Sprintf("%.6f", claimedFromLedger),
		"humans":             fmt.Sprintf("%.6f", humans),
		"non_humans":         fmt.Sprintf("%.6f", nonHumans),
		"non_human_accounts": fmt.Sprintf("%d", nonHumanAccounts),
		"tokenomics_pools":   fmt.Sprintf("%.6f", pools),
		"amm_reserve":        fmt.Sprintf("%.6f", reserve),
	}, nil
}

// knownSupplyGapAEQ is the gap that is NOT treated as new creation, in AEQ.
//
// It is 0, and that is the whole point.
//
// From 2026-08-15 the chain held 305.277988 AEQ more than the rule allows.
// The cause was fixed on 2026-08-20 (five paths persisted the credit before
// the debit), but the excess itself sat in the AMM reserve until 2026-08-26,
// when a replicated pool_correction transaction removed it along with the
// proportional tUSD, leaving the price untouched. Both nodes reported
// reconciled=true with measured=17000.000000 immediately afterwards.
//
// While the excess still sat there, this figure was that number, so that a
// NEW gap stayed visible next to the old one instead of hiding inside it. It
// is 0 now because there is nothing left to look past: every AEQ the ledger
// holds is explained by a registered human.
//
// It is NOT a tolerance, and it should never be raised. Raising it is the one
// change that would make this alarm quietly stop reporting the thing it
// exists to report. SUPPLY_GAP_BASELINE_AEQ can override it, but only for the
// same reason it was non-zero before: a known excess that is waiting to be
// removed, never one that is being accepted.
func knownSupplyGapAEQ() float64 {
	if raw := strings.TrimSpace(os.Getenv("SUPPLY_GAP_BASELINE_AEQ")); raw != "" {
		if v, err := strconv.ParseFloat(raw, 64); err == nil && v >= 0 {
			return v
		}
		// A malformed override must not silently widen the alarm's blind spot.
		fmt.Printf("[SUPPLY] SUPPLY_GAP_BASELINE_AEQ=%q is not a number, using the built-in baseline\n", raw)
	}
	return 0
}

// supplyAlarm decides whether the gap grew past what was already known.
//
// One-sided on purpose. A gap that SHRANK is the old excess being cleaned up,
// which is the outcome we want and not something to wake anyone for. Only
// growth means money appeared that no human's registration accounts for.
func supplyAlarm(difference, baseline float64) (bool, string) {
	beyond := difference - baseline
	if beyond <= 1e-6 {
		return false, ""
	}
	return true, fmt.Sprintf(
		"%.6f AEQ beyond the gap known on 2026-08-20 -- this is newly created "+
			"money, not the old excess", beyond)
}
