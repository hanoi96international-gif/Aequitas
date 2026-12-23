package keeper

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lib/pq"
)

// AEQ is created in exactly one place: registration grants 1,000 to a new
// human. Every other operation moves it. That is the protocol's central claim —
// "money exists because people exist" — and /api/status publishes it as
// total_supply, computed as humans x 1000 rather than measured.
//
// Measured against both live validators on 2026-08-15, from their own
// databases and byte-identically on each:
//
//	total AEQ in existence   15,305.278004   (all account balances + pool reserve)
//	humans x 1000            15,000
//	difference                  +305.278004  (2.04%)
//
// TotalSupply's own comment attributes such a gap to "floating-point drift from
// swap fees and demurrage". Float64 drift across 15 accounts is on the order of
// 1e-10, so that explanation is off by nine orders of magnitude and something
// genuinely mints AEQ.
//
// These tests hold every operation to the invariant directly, so the path that
// creates money names itself instead of having to be guessed at.

// totalAEQ is the whole of the currency: every account's balance plus whatever
// the AMM holds. LP shares are claims on the pool reserve, not separate money,
// so counting the reserve once is correct.
func totalAEQ(cs *ChainState) float64 {
	total := 0.0
	cs.accounts.Range(func(_ string, a *AccountState) bool {
		total += a.Balance.Float()
		return true
	})
	if cs.pool != nil {
		total += cs.pool.ReserveAEQ.Float()
	}
	return total
}

// assertConserved runs fn and requires that it did not change the total. The
// tolerance is one micro-AEQ: balances are stored as micro-integers (see
// Decimal), so anything a correct implementation does is exact at that scale
// and a real leak is orders of magnitude larger.
func assertConserved(t *testing.T, cs *ChainState, what string, fn func()) {
	t.Helper()
	before := totalAEQ(cs)
	fn()
	after := totalAEQ(cs)
	// 1e-9, not 1e-6. The old bound tolerated a full micro-AEQ, which is
	// exactly the size of the drift these rounds actually produce — so this
	// helper could never have caught the minting the daily distributions were
	// doing (see floor6's comment). At 1e-9 it catches a single micro-AEQ while
	// staying far above float64 noise on the magnitudes involved here.
	if math.Abs(after-before) > 1e-9 {
		t.Errorf("%s changed the total AEQ supply by %+.6f (before %.6f, after %.6f)\n"+
			"  only registration may create AEQ; every other operation must move it",
			what, after-before, before, after)
	}
}

func TestSupplyConservation_Transfer(t *testing.T) {
	cs := newTestState()
	cs.accounts.Set("0xa", &AccountState{Address: "0xa", Balance: NewDecimal(1000), IsHuman: true})
	cs.accounts.Set("0xb", &AccountState{Address: "0xb", Balance: NewDecimal(1000), IsHuman: true})
	cs.humanCount = 2

	assertConserved(t, cs, "transfer", func() {
		cs.mu.Lock()
		defer cs.mu.Unlock()
		if err := cs.applyTransferDeltaLocked(t.Context(), "0xa", "0xb", 250, 0, 0, 0); err != nil {
			t.Fatalf("transfer: %v", err)
		}
	})
}

func TestSupplyConservation_Registration_CreatesExactlyOneGrant(t *testing.T) {
	cs := newTestState()
	before := totalAEQ(cs)
	cs.mu.Lock()
	err := cs.registerHumanLocked(t.Context(), "0xnewhuman", 0)
	cs.mu.Unlock()
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	got := totalAEQ(cs) - before
	if math.Abs(got-1000) > 1e-6 {
		t.Errorf("registration created %.6f AEQ, want exactly 1000", got)
	}
}

// A swap moves AEQ between a wallet and the pool reserve, and takes a fee that
// is credited to the four tokenomics pool ACCOUNTS. Every one of those parts is
// a movement; none of them may add to the whole.
func TestSupplyConservation_Swap(t *testing.T) {
	cs := newTestState()
	cs.accounts.Set("0xtrader", &AccountState{Address: "0xtrader", Balance: NewDecimal(1000), TUsdBalance: NewDecimal(1000), IsHuman: true})
	cs.humanCount = 1
	cs.pool = &PoolState{
		ReserveAEQ:    NewDecimal(5000),
		ReserveTUSD:   NewDecimal(5000),
		TotalLPShares: NewDecimal(5000),
	}

	assertConserved(t, cs, "swap AEQ->tUSD", func() {
		cs.mu.Lock()
		defer cs.mu.Unlock()
		if _, _, err := cs.swapLocked(t.Context(), "0xtrader", 100, true, 0); err != nil {
			t.Fatalf("swap aeq->tusd: %v", err)
		}
	})

	assertConserved(t, cs, "swap tUSD->AEQ", func() {
		cs.mu.Lock()
		defer cs.mu.Unlock()
		if _, _, err := cs.swapLocked(t.Context(), "0xtrader", 100, false, 0); err != nil {
			t.Fatalf("swap tusd->aeq: %v", err)
		}
	})
}

func TestSupplyConservation_Liquidity(t *testing.T) {
	cs := newTestState()
	cs.accounts.Set("0xlp", &AccountState{Address: "0xlp", Balance: NewDecimal(1000), TUsdBalance: NewDecimal(1000), IsHuman: true})
	cs.humanCount = 1
	cs.pool = &PoolState{}

	assertConserved(t, cs, "add liquidity", func() {
		cs.mu.Lock()
		defer cs.mu.Unlock()
		if _, err := cs.addLiquidityLocked(t.Context(), "0xlp", 400, 400); err != nil {
			t.Fatalf("add liquidity: %v", err)
		}
	})

	acc, _ := cs.accounts.Get("0xlp")
	shares := acc.LPShares.Float()
	if shares <= 0 {
		t.Fatalf("expected LP shares to be minted, got %v", shares)
	}

	assertConserved(t, cs, "remove liquidity", func() {
		cs.mu.Lock()
		defer cs.mu.Unlock()
		if _, _, _, err := cs.removeLiquidityLocked(t.Context(), "0xlp", shares/2); err != nil {
			t.Fatalf("remove liquidity: %v", err)
		}
	})
}

// Demurrage takes decayed AEQ off a wallet and hands it to the pools. It is the
// clearest movement in the protocol and must not change the whole.
//
// The balance is deliberately well ABOVE one fair share. Demurrage only decays
// the excess over fairShare (see demurrage_fairshare_test.go and
// effectiveBalance's own comment), so a fixture holding exactly the 1,000 AEQ
// grant — which this used to hold — decays by nothing and would let this test
// pass while exercising no movement at all.
func TestSupplyConservation_Demurrage(t *testing.T) {
	cs := newTestState()
	old := nowUnix() - 400*24*3600 // well past any grace period
	cs.accounts.Set("0xidle", &AccountState{Address: "0xidle", Balance: NewDecimal(9000), IsHuman: true, LastActivityAt: old})
	cs.humanCount = 1
	cs.pool = &PoolState{}

	assertConserved(t, cs, "demurrage settlement", func() {
		cs.mu.Lock()
		defer cs.mu.Unlock()
		acc, _ := cs.accounts.Get("0xidle")
		if _, err := cs.settleDemurrageLockedCtx(t.Context(), acc); err != nil {
			t.Fatalf("settle demurrage: %v", err)
		}
	})
}

// The wealth cap trims a balance above avg x multiplier and redistributes the
// excess to the pools — again a movement, not a burn and not a mint.
func TestSupplyConservation_WealthCap(t *testing.T) {
	cs := newTestState()
	for i := 0; i < 30; i++ {
		addr := fmt.Sprintf("0xh%02d", i)
		cs.accounts.Set(addr, &AccountState{Address: addr, Balance: NewDecimal(1000), IsHuman: true})
		cs.humanCount++
	}
	cs.accounts.Set("0xwhale", &AccountState{Address: "0xwhale", Balance: NewDecimal(90000), IsHuman: true})
	cs.humanCount++
	cs.pool = &PoolState{}

	assertConserved(t, cs, "wealth cap enforcement", func() {
		cs.mu.Lock()
		defer cs.mu.Unlock()
		acc, _ := cs.accounts.Get("0xwhale")
		if err := cs.enforceWealthCapLockedCtx(t.Context(), acc); err != nil {
			t.Fatalf("enforce wealth cap: %v", err)
		}
	})
}

// The daily round is the remaining place large amounts move at once: the UBI,
// validator and LP pools are emptied into humans' balances. Emptying a pool
// account and crediting the same total to recipients is a movement. Crediting a
// per-head amount and then zeroing the pool independently is not — any gap
// between "what was credited" and "what was removed" is created or destroyed
// money, and it would show up on the chain exactly as the +305 AEQ measured on
// both live validators.
func TestSupplyConservation_UBIDistribution(t *testing.T) {
	cs := newTestState()
	const humans = 7
	for i := 0; i < humans; i++ {
		addr := fmt.Sprintf("0xh%02d", i)
		cs.accounts.Set(addr, &AccountState{Address: addr, Balance: NewDecimal(1000), IsHuman: true})
		cs.humanCount++
	}
	// A pool balance that does NOT divide evenly by the human count, which is
	// the ordinary case and the one where a rounding remainder appears.
	cs.accounts.Set(ubiPoolAddr, &AccountState{Address: ubiPoolAddr, Balance: NewDecimal(100.000001)})
	cs.pool = &PoolState{}

	before := totalAEQ(cs)
	cs.mu.Lock()
	shares, err := cs.distributeUBIPoolLocked(t.Context(), 0)
	cs.mu.Unlock()
	if err != nil {
		t.Fatalf("distribute UBI: %v", err)
	}
	after := totalAEQ(cs)
	credited := 0.0
	for _, s := range shares {
		credited += s.Amount
	}
	t.Logf("pool 100.000001 over %d humans: credited %.6f to %d recipient(s), total %+.6f",
		humans, credited, len(shares), after-before)

	// CORRECTION (Audit 2026-08-18): this block used to pin "it can only ever
	// BURN, never mint" as measured behaviour, and that was false. The comment
	// said the per-head amount was "rounded down"; the code used round6 and
	// NewDecimal, both math.Round, i.e. half away from zero. With a remainder
	// at or above half a micro-AEQ every share rounded UP, the credits summed
	// to more than the pool, and the pool was zeroed anyway — a mint. Measured:
	// a 0.000007 AEQ pool over two humans created one micro-AEQ, and the LP
	// round did it on every value probed. This fixture (100.000001 over 7)
	// happens to land on the rounding-down side, which is why it never showed.
	//
	// The distributions floor now (see floor6), so the claim below is finally
	// the truth rather than an assumption: the shares can never sum above the
	// pool, and the finalize that zeroes it can only destroy the remainder.
	// The burn bound is unchanged at 1e-6 x recipients.
	//
	// The old block's CONCLUSION still holds — at n=15 this drift would need
	// ~43 million rounds to reach the +305 AEQ measured live, so this path
	// never explained that gap. Only its reasoning was wrong.
	delta := after - before
	if delta > 1e-9 {
		t.Errorf("the UBI round CREATED %+.6f AEQ — a distribution may only move money", delta)
	}
	if maxBurn := 1e-6 * float64(len(shares)); -delta > maxBurn {
		t.Errorf("the UBI round destroyed %.9f AEQ, more than the %.9f rounding bound "+
			"(1 micro-AEQ per recipient) — that is no longer rounding", -delta, maxBurn)
	}
}

// The fixture above lands on the rounding-DOWN side by luck, which is how a
// minting bug sat behind a test asserting the opposite for weeks. These are the
// pool/recipient combinations where total_micro / n has a fractional part at or
// above one half — the ones that rounded UP and created money. Each is checked
// for exact non-creation, not merely for a small delta.
func TestSupplyConservation_UBIDistribution_RemaindersThatUsedToMint(t *testing.T) {
	for _, tc := range []struct {
		poolAEQ float64
		humans  int
	}{
		{0.000005, 2}, // 5 micro / 2 = 2.5 -> rounded to 3 each -> 6 > 5
		{0.000007, 2}, // 3.5 -> 4 each -> 8 > 7
		{0.000011, 2}, // 5.5 -> 6 each -> 12 > 11
		{0.000003, 2}, // 1.5 -> 2 each -> 4 > 3
		{0.000025, 10},
		{1.0000005, 2},
	} {
		cs := newTestState()
		for i := 0; i < tc.humans; i++ {
			addr := fmt.Sprintf("0xr%02d", i)
			cs.accounts.Set(addr, &AccountState{Address: addr, Balance: NewDecimal(1000), IsHuman: true})
			cs.humanCount++
		}
		cs.accounts.Set(ubiPoolAddr, &AccountState{Address: ubiPoolAddr, Balance: NewDecimal(tc.poolAEQ)})
		cs.pool = &PoolState{}

		before := totalAEQ(cs)
		cs.mu.Lock()
		_, err := cs.distributeUBIPoolLocked(t.Context(), 0)
		cs.mu.Unlock()
		if err != nil {
			t.Fatalf("pool %.6f over %d: %v", tc.poolAEQ, tc.humans, err)
		}
		if delta := totalAEQ(cs) - before; delta > 1e-9 {
			t.Errorf("pool %.6f AEQ over %d humans CREATED %+.9f AEQ — the shares summed "+
				"above the pool and the pool was zeroed anyway", tc.poolAEQ, tc.humans, delta)
		}
	}
}

// Same shape for the LP round, which minted on every value probed before the
// distributions were changed to floor.
func TestSupplyConservation_LPDistribution_RemaindersThatUsedToMint(t *testing.T) {
	for _, poolAEQ := range []float64{0.000003, 0.000005, 0.000007, 0.000011} {
		cs := newTestState()
		for i := 0; i < 2; i++ {
			addr := fmt.Sprintf("0xl%02d", i)
			acc := &AccountState{Address: addr, Balance: NewDecimal(1000), IsHuman: true, LPShares: NewDecimal(100)}
			cs.accounts.Set(addr, acc)
			cs.humanCount++
		}
		cs.accounts.Set(lpPoolAddr, &AccountState{Address: lpPoolAddr, Balance: NewDecimal(poolAEQ)})
		cs.pool = &PoolState{TotalLPShares: NewDecimal(200)}

		before := totalAEQ(cs)
		cs.mu.Lock()
		_, err := cs.distributeLPPoolLocked(t.Context(), 0)
		cs.mu.Unlock()
		if err != nil {
			t.Fatalf("LP pool %.6f: %v", poolAEQ, err)
		}
		if delta := totalAEQ(cs) - before; delta > 1e-9 {
			t.Errorf("LP pool %.6f AEQ over 2 holders CREATED %+.9f AEQ", poolAEQ, delta)
		}
	}
}

func TestSupplyConservation_ValidatorAndLPDistribution(t *testing.T) {
	cs := newTestState()
	for i := 0; i < 3; i++ {
		addr := fmt.Sprintf("0xv%02d", i)
		cs.accounts.Set(addr, &AccountState{Address: addr, Balance: NewDecimal(1000), IsHuman: true})
		cs.humanCount++
	}
	cs.accounts.Set(validatorsPoolAddr, &AccountState{Address: validatorsPoolAddr, Balance: NewDecimal(33.333333)})
	cs.accounts.Set(lpPoolAddr, &AccountState{Address: lpPoolAddr, Balance: NewDecimal(33.333333)})
	// One LP holder so the LP round has somewhere to send its share.
	lp, _ := cs.accounts.Get("0xv00")
	lp.LPShares = NewDecimal(100)
	cs.pool = &PoolState{ReserveAEQ: NewDecimal(0), ReserveTUSD: NewDecimal(0), TotalLPShares: NewDecimal(100)}

	assertConserved(t, cs, "validator pool distribution", func() {
		cs.mu.Lock()
		defer cs.mu.Unlock()
		if _, err := cs.distributeValidatorsPoolLocked(t.Context(), 0); err != nil {
			t.Fatalf("distribute validators: %v", err)
		}
	})
	assertConserved(t, cs, "LP pool distribution", func() {
		cs.mu.Lock()
		defer cs.mu.Unlock()
		if _, err := cs.distributeLPPoolLocked(t.Context(), 0); err != nil {
			t.Fatalf("distribute LP: %v", err)
		}
	})
}

// TransferWithV7Fee is the path a real MetaMask "send AEQ" goes through (see
// its own comment): the RPC layer intercepts the ERC-20 transfer() selector and
// routes it here, where a fee is taken and credited to the four pools. A fee is
// a movement — the sender must lose exactly what the recipient and the pools
// together gain.
func TestSupplyConservation_V7FeeTransfer(t *testing.T) {
	cs := newTestState()
	cs.accounts.Set("0xsender", &AccountState{Address: "0xsender", Balance: NewDecimal(5000), IsHuman: true})
	cs.accounts.Set("0xrecipient", &AccountState{Address: "0xrecipient", Balance: NewDecimal(1000), IsHuman: true})
	cs.humanCount = 2
	cs.pool = &PoolState{}

	// Die Gebuehr zahlt der Absender sofort; dem Grundeinkommen gutgeschrieben
	// wird sie, wenn die Ueberweisung im Block steht (ueberweisungsgebuehr.go)
	// -- erst beides zusammen ist eine Bewegung.
	assertConserved(t, cs, "V7-fee transfer + Block", func() {
		cs.mu.Lock()
		netto, _, _, gebuehr, err := cs.transferWithV7GebuehrLocked(t.Context(), "0xsender", "0xrecipient", 1000)
		cs.mu.Unlock()
		if err != nil {
			t.Fatalf("v7 fee transfer: %v", err)
		}
		if netto != 1000 || gebuehr <= 0 {
			t.Fatalf("netto %v, Gebuehr %v -- erwartet: der Empfaenger bekommt 1000, der Absender zahlt obendrauf", netto, gebuehr)
		}
		cs.gebuehrenInsGrundeinkommen(gebuehr)
	})
	if got := acct(cs, "0xrecipient").Balance.Float(); got != 2000 {
		t.Errorf("Empfaenger %v, erwartet 2000", got)
	}
}

// The three ingestion fast paths bypass transferMutateLocked entirely. Each one
// reimplements the arithmetic, so each one can drift from it independently.
//
// BIS ZUM 23.09.2026 LIEF HIER NICHTS. Der Vorgaenger baute seinen Zustand mit
// newTestState() -- der hat nie eine Datenbank --, rief transferConcurrent auf,
// bekam applied=false und meldete t.Skip("needs a DB"). In JEDER Umgebung,
// auch mit DATABASE_URL. Der Pfad, ueber den in Produktion die meisten
// Ueberweisungen laufen, hatte damit keinen einzigen Erhaltungstest, und die
// beiden anderen schnellen Pfade, die der Kommentar oben nennt, hatten nie
// einen bekommen.
//
// Jetzt: echte Datenbank, alle drei Pfade, viele gleichzeitige Ueberweisungen
// im Kreis. Die Gesamtmenge muss im Speicher UND in Postgres auf das
// Mikro-AEQ gleich bleiben. Lehnt ein Pfad trotz Datenbank ab, ist das ein
// Befund -- kein Skip. Ein Skip an dieser Stelle hat den Test ja genau so
// unsichtbar gemacht.
func TestSupplyConservation_FastPaths_RealDB(t *testing.T) {
	const n = 16       // Konten im Kreis
	const runden = 25  // Ueberweisungen je Konto
	const betrag = 1.5 // AEQ je Ueberweisung
	start := 1000.0

	sumDB := func(t *testing.T, cs *ChainState, adressen []string) float64 {
		t.Helper()
		var s float64
		if err := cs.db.QueryRow(`SELECT COALESCE(SUM(balance),0) FROM chain_accounts WHERE lower(address) = ANY($1)`,
			pq.Array(adressen)).Scan(&s); err != nil {
			t.Fatalf("Summe aus Postgres: %v", err)
		}
		return s
	}
	ring := func(t *testing.T, cs *ChainState, basis int) []string {
		t.Helper()
		adr := make([]string, n)
		for i := range adr {
			adr[i] = distTestAddr(basis + i)
			seedConcurrentTestAccount(t, cs, adr[i], start, time.Now().Unix())
		}
		return adr
	}
	pruefen := func(t *testing.T, cs *ChainState, adr []string, vorher float64, mitDB bool) {
		t.Helper()
		// Die Ueberweisungsgebuehren (ueberweisungsgebuehr.go) sind unterwegs:
		// die Absender sind belastet, gutgeschrieben wird, wenn die
		// Ueberweisungen im Block stehen. Das hier ist der Block: alle
		// ausstehenden Zeilen des Ausgangskorbs (der WAL-Pfad erst nach seinem
		// Nachschreiben dorthin) -- genau was ProduceBlock gutschreibt.
		if cs.wal != nil {
			cs.FlushWALNow()
		}
		var unterwegs float64
		if err := cs.db.QueryRow(`SELECT COALESCE(SUM((tx_json::json->>'gebuehr')::numeric),0) FROM pending_txs`).Scan(&unterwegs); err != nil {
			t.Fatalf("Gebuehren im Ausgangskorb: %v", err)
		}
		if unterwegs <= 0 {
			t.Errorf("keine Gebuehr im Ausgangskorb -- die Ueberweisungen zahlten keine")
		}
		cs.gebuehrenInsGrundeinkommen(unterwegs)
		nachher := totalAEQ(cs)
		if math.Abs(nachher-vorher) > 1e-9 {
			t.Errorf("Speicher: Gesamtmenge %+.6f (vorher %.6f, nachher %.6f)", nachher-vorher, vorher, nachher)
			// Wo liegt die Abweichung? Ohne diese Liste bleibt ein seltener
			// Befund (CI 853, 23.09.2026: +0.015994 in genau einem Lauf) eine
			// Zahl ohne Ort.
			imRing := make(map[string]bool, len(adr))
			for _, a := range adr {
				imRing[strings.ToLower(a)] = true
			}
			cs.accounts.Range(func(a string, acc *AccountState) bool {
				var db float64
				dbErr := cs.db.QueryRow(`SELECT balance FROM chain_accounts WHERE lower(address) = lower($1)`, a).Scan(&db)
				switch {
				case !imRing[strings.ToLower(a)] && acc.Balance.Float() != 0:
					t.Logf("  ausserhalb des Rings: %s Speicher %.6f, Postgres %.6f (%v)", a, acc.Balance.Float(), db, dbErr)
				case imRing[strings.ToLower(a)] && (dbErr != nil || math.Abs(db-acc.Balance.Float()) > 1e-9):
					t.Logf("  Ring, Speicher != Postgres: %s Speicher %.6f, Postgres %.6f (%v)", a, acc.Balance.Float(), db, dbErr)
				}
				return true
			})
			if cs.pool != nil {
				t.Logf("  Pool ReserveAEQ %.6f", cs.pool.ReserveAEQ.Float())
			}
		}
		if mitDB {
			// Die Gebuehren haben den Ring verlassen -- ins Grundeinkommen.
			if db := sumDB(t, cs, adr); math.Abs(db-(float64(n)*start-unterwegs)) > 1e-6 {
				t.Errorf("Postgres: Summe der Ringkonten %.6f, erwartet %.6f - Gebuehren %.6f", db, float64(n)*start, unterwegs)
			}
		}
	}
	// Jede Goroutine ueberweist von Konto i an Konto i+1. Alle gleichzeitig:
	// jedes Konto ist zugleich Absender und Empfaenger, also genau die Lage,
	// in der Schreibsperren und Arithmetik gegeneinander laufen.
	//
	// Lehnt der schnelle Pfad ab (applied=false), ist das bei umkaempften
	// Konten GEWOLLT -- TryLockAddrs gibt an den Buendler ab, statt zu
	// warten (transfer_concurrent.go). Der Test macht dann, was die
	// Produktion macht: TransferAtomic. So prueft er beides -- den schnellen
	// Pfad allein und die Mischung mit dem Rueckfall.
	//
	// DASS der schnelle Pfad genommen wird, prueft eine Runde OHNE Konkurrenz
	// vorweg: dort gibt es keinen Sperrkonflikt, also MUSS jede Ueberweisung
	// ueber ihn gehen -- auf jeder Maschine. Eine Quote unter Konkurrenz
	// ("mindestens die Haelfte") haette das nicht leisten koennen: sie haengt
	// an der Kernzahl. Auf dem 2-Kern-Runner von GitHub nahm der WAL-Pfad 133
	// von 400 (CI 849, 23.09.2026) -- die Schwelle hat dort Hardware gemessen,
	// nicht den Pfad.
	kreis := func(t *testing.T, cs *ChainState, name string, ueberweise func(from, to string, k int) (bool, error)) {
		t.Helper()
		// "Ohne Konkurrenz" heisst: ohne Konkurrenz DURCH DEN TEST. Die
		// Hintergrundarbeit des Knotens (EVM-Spiegel, WAL-Schreiber) greift
		// dieselben Kontosperren kurz selbst -- unter CPU-Last lehnte der
		// WAL-Pfad deshalb 4 von 60 Laeufen beim ersten Versuch ab
		// (applied=false, kein Fehler: genau das gewollte Ausweichen).
		// Verlangt wird darum, dass er binnen weniger Versuche greift; ein
		// Pfad, der nie greift, faellt weiterhin.
		for i := 0; i < n; i++ {
			var ok bool
			var err error
			for versuch := 0; versuch < 50 && err == nil && !ok; versuch++ {
				if versuch > 0 {
					time.Sleep(2 * time.Millisecond)
				}
				ok, err = ueberweise(adrAktuell[i], adrAktuell[(i+1)%n], -1-i-100*versuch)
			}
			if err != nil || !ok {
				t.Fatalf("%s: ohne Konkurrenz durch den Test muss der schnelle Pfad greifen -- Konto %d: applied=%v, err=%v", name, i, ok, err)
			}
		}
		var wg sync.WaitGroup
		var mu sync.Mutex
		var schnell, rueckfall, fehler int
		var ersterFehler error
		for i := 0; i < n; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				for k := 0; k < runden; k++ {
					from, to := adrAktuell[i], adrAktuell[(i+1)%n]
					ok, err := ueberweise(from, to, k)
					if err == nil && !ok {
						_, _, err = cs.TransferAtomic(from, to, betrag,
							Transaction{Type: "transfer", Wallet: from, To: to, Amount: betrag, TxHash: fmt.Sprintf("0xsc-rf-%s-%s-%d", name[:3], from[len(from)-4:], k)})
					}
					mu.Lock()
					switch {
					case err != nil:
						fehler++
						if ersterFehler == nil {
							ersterFehler = err
						}
					case ok:
						schnell++
					default:
						rueckfall++
					}
					mu.Unlock()
				}
			}(i)
		}
		wg.Wait()
		t.Logf("%s: %d schnell, %d ueber den Rueckfall, %d Fehler (von %d)", name, schnell, rueckfall, fehler, n*runden)
		if fehler > 0 {
			t.Fatalf("%s: %d Fehler, erster: %v", name, fehler, ersterFehler)
		}
		if schnell == 0 {
			t.Fatalf("%s: unter Konkurrenz lief keine einzige Ueberweisung ueber den schnellen Pfad", name)
		}
	}

	t.Run("transferConcurrent", func(t *testing.T) {
		eigeneDatenbank(t)
		cs := newConcurrentTransferTestState(t)
		adrAktuell = ring(t, cs, 9100)
		vorher := totalAEQ(cs)
		kreis(t, cs, "transferConcurrent", func(from, to string, k int) (bool, error) {
			_, _, ok, err := cs.transferConcurrent(from, to, betrag,
				Transaction{Type: "transfer", Wallet: from, To: to, Amount: betrag, TxHash: fmt.Sprintf("0xsc-tc-%s-%d", from[len(from)-4:], k)})
			return ok, err
		})
		pruefen(t, cs, adrAktuell, vorher, true)
	})

	t.Run("processTransferBatchConcurrent", func(t *testing.T) {
		eigeneDatenbank(t)
		cs := newConcurrentTransferTestState(t)
		adrAktuell = ring(t, cs, 9200)
		vorher := totalAEQ(cs)
		kreis(t, cs, "processTransferBatchConcurrent", func(from, to string, k int) (bool, error) {
			req := newBatchRequest(from, to, betrag, fmt.Sprintf("0xsc-pb-%s-%d", from[len(from)-4:], k))
			if !cs.processTransferBatchConcurrent([]*transferBatchRequest{req}) {
				return false, nil
			}
			res := <-req.result
			return true, res.err
		})
		pruefen(t, cs, adrAktuell, vorher, true)
	})

	t.Run("transferConcurrentWAL", func(t *testing.T) {
		eigeneDatenbank(t)
		cs := newWALTestState(t, filepath.Join(t.TempDir(), "sc.wal"))
		adrAktuell = ring(t, cs, 9300)
		vorher := totalAEQ(cs)
		kreis(t, cs, "transferConcurrentWAL", func(from, to string, k int) (bool, error) {
			_, _, ok, err := cs.transferConcurrentWAL(from, to, betrag,
				Transaction{Type: "transfer", Wallet: from, To: to, Amount: betrag, TxHash: fmt.Sprintf("0xsc-wal-%s-%d", from[len(from)-4:], k)})
			return ok, err
		})
		// Der WAL-Pfad schreibt Postgres asynchron nach -- hier zaehlt der
		// Speicher; die Haltbarkeit pruefen die Absturztests in transfer_wal_test.go.
		pruefen(t, cs, adrAktuell, vorher, false)
	})
}

// eigeneDatenbank gibt dem laufenden (Unter-)Test eine frische, nur ihm
// gehoerende Postgres-Datenbank und zeigt DATABASE_URL fuer seine Dauer darauf.
//
// WARUM. Viele _RealDB-Tests bauen einen Knoten mit NewChainState und
// schliessen seine Verbindung nie. Deren Hintergrundarbeiter laufen weiter --
// der Pool-Flush schreibt seine ausstehenden Gutschriften alle paar Sekunden
// erneut, auch NACH dem TRUNCATE des naechsten Tests. Belegt am 23.09.2026:
// in der CI-Gruppe fiel dieser Test in 8 von 12 Laeufen mit genau +0.015994,
// verteilt auf drei Pool-Konten im Verhaeltnis 50 / 37,5 / 12,5; im Log
// davor und danach "[POOL-FLUSH] ... version conflict" eines FREMDEN
// Zustands, waehrend der eigene "Loaded 0 accounts" meldete. Allein lief er
// 160-mal gruen. Der Knoten schoepfte nichts -- der Test las fremde Zeilen.
//
// Eine eigene Datenbank ist fuer fremde Arbeiter unerreichbar: sie halten
// Verbindungen zu der alten. Das Schema legt initDB an, wie im Betrieb.
func eigeneDatenbank(t *testing.T) {
	t.Helper()
	basis := os.Getenv("DATABASE_URL")
	if os.Getenv("AEQUITAS_TPS_BENCH") != "1" || basis == "" {
		t.Skip("opt-in only: set AEQUITAS_TPS_BENCH=1 and DATABASE_URL (a disposable local Postgres) to run")
	}
	u, err := url.Parse(basis)
	if err != nil {
		t.Fatalf("DATABASE_URL: %v", err)
	}
	admin, err := sql.Open("postgres", basis)
	if err != nil {
		t.Fatalf("Postgres: %v", err)
	}
	name := fmt.Sprintf("aeq_sc_%d_%d", os.Getpid(), time.Now().UnixNano())
	if _, err := admin.Exec("CREATE DATABASE " + name); err != nil {
		admin.Close()
		t.Fatalf("CREATE DATABASE %s: %v (der Test braucht dafuer das Recht CREATEDB)", name, err)
	}
	u.Path = "/" + name
	neu, err := sql.Open("postgres", u.String())
	if err != nil {
		t.Fatalf("Postgres %s: %v", name, err)
	}
	(&ChainState{db: neu, useDB: true}).initDB()
	neu.Close()
	t.Setenv("DATABASE_URL", u.String())
	// Registriert VOR dem Zustand des Tests, laeuft also NACH dessen Cleanup
	// (LIFO): erst schliesst der Test seine Verbindungen, dann faellt die
	// Datenbank. WITH (FORCE) raeumt, was ein Hintergrundarbeiter noch haelt.
	t.Cleanup(func() {
		admin.Exec("DROP DATABASE IF EXISTS " + name + " WITH (FORCE)")
		admin.Close()
	})
}

// adrAktuell traegt den Ring des gerade laufenden Untertests in die
// Goroutinen von kreis(). Die Untertests laufen nacheinander (kein t.Parallel).
var adrAktuell []string

// The paths a survey on 2026-08-19 found had no conservation test of their own.
//
// The existing tests cover transfer, registration, swap, liquidity, demurrage,
// the wealth cap and the three daily distributions. Mapping every site in
// state.go that increases an AEQ balance turned up four more that no test held
// to the invariant: the two escrow helpers, the swap-fee distribution, and the
// one-time stranded-fee migration. A path with no test is exactly where the
// last two minting bugs were found.

// TestSupplyConservation_TUsdFeeConversion covers the conversion the stranded-
// fee migration and every ongoing swap fee run through.
//
// Written while chasing a suspected rounding asymmetry: the function debits the
// reserve by aeqOut and returns round6(aeqOut), which looks like it could
// credit more than the pool gave up. It cannot. aeqOut comes from AMMSwapOut,
// which returns a Decimal — an int64 of micro-units — so the value is always
// exactly on the micro-grid and round6 is a no-op there.
//
// Kept anyway, because the reasoning only holds while that stays true. If
// anyone ever makes AMMSwapOut return a raw float, or routes an off-grid amount
// through here, the two sides stop matching and this test says so.
func TestSupplyConservation_TUsdFeeConversion(t *testing.T) {
	// Values chosen so the AMM output lands off a micro-AEQ boundary, which is
	// where the asymmetry showed.
	for _, fee := range []float64{0.1, 0.333333, 1.0, 0.000007, 2.5} {
		cs := newTestState()
		cs.pool = &PoolState{
			ReserveAEQ:  NewDecimal(10000),
			ReserveTUSD: NewDecimal(3000),
		}
		acc := &AccountState{Address: "0xfee", Balance: NewDecimal(0)}
		cs.accounts.Set(acc.Address, acc)

		before := totalAEQ(cs)
		cs.mu.Lock()
		out, ok := cs.convertTUsdFeeToAEQLocked(fee)
		cs.mu.Unlock()
		if !ok {
			continue
		}
		acc.Balance = acc.Balance.Add(NewDecimal(out))

		if delta := totalAEQ(cs) - before; math.Abs(delta) > 1e-9 {
			t.Errorf("converting %.6f tUSD moved the AEQ supply by %+.9f — the pool must give up "+
				"exactly what the account is credited", fee, delta)
		}
	}
}

// TestSupplyConservation_EscrowLiquidation: the inactivity sweep burns LP
// shares into a balance. It moves value out of the pool, so it must not create
// any on the way.
func TestSupplyConservation_EscrowLiquidation(t *testing.T) {
	cs := newTestState()
	cs.pool = &PoolState{
		ReserveAEQ:    NewDecimal(5000),
		ReserveTUSD:   NewDecimal(5000),
		TotalLPShares: NewDecimal(1000),
	}
	acc := &AccountState{
		Address:  "0xescrow",
		Balance:  NewDecimal(100),
		IsHuman:  true,
		LPShares: NewDecimal(400),
	}
	cs.accounts.Set(acc.Address, acc)
	cs.humanCount++

	assertConserved(t, cs, "escrow LP liquidation", func() {
		cs.mu.Lock()
		defer cs.mu.Unlock()
		if _, _, _, err := cs.liquidateLPSharesForEscrowLocked(t.Context(), acc, 400); err != nil {
			t.Fatalf("liquidate: %v", err)
		}
	})
}

// TestSupplyConservation_SwapFeeDistribution: the fee is split four ways. Every
// share must come out of the fee, not out of nowhere — the daily distributions
// got exactly this wrong by rounding each share up and zeroing the pool anyway.
func TestSupplyConservation_SwapFeeDistribution(t *testing.T) {
	for _, fee := range []float64{0.000003, 0.000007, 0.1, 1.0} {
		cs := newTestState()
		cs.pool = &PoolState{ReserveAEQ: NewDecimal(10000), ReserveTUSD: NewDecimal(10000)}

		payer := &AccountState{Address: "0xpayer", Balance: NewDecimal(1000), IsHuman: true}
		cs.accounts.Set(payer.Address, payer)
		cs.humanCount++

		before := totalAEQ(cs)
		// The fee has already been taken from the payer by the caller; model
		// that, then distribute it.
		payer.Balance = payer.Balance.Sub(NewDecimal(fee))
		cs.mu.Lock()
		err := cs.distributeSwapFeeCtx(t.Context(), fee, true)
		cs.mu.Unlock()
		if err != nil {
			t.Fatalf("fee %.6f: %v", fee, err)
		}
		if delta := totalAEQ(cs) - before; delta > 1e-9 {
			t.Errorf("distributing a %.6f AEQ fee CREATED %+.9f AEQ — the four shares summed "+
				"above the fee", fee, delta)
		}
	}
}

// TestSupplyBreakdownIsRefusedWithoutADatabase: the breakdown reads the ledger,
// so with no database it must say so rather than report zeros.
//
// Zeros would be actively misleading here — "non_humans: 0.000000" reads like a
// measurement that rules out an explanation, when nothing was measured at all.
func TestSupplyBreakdownIsRefusedWithoutADatabase(t *testing.T) {
	cs := &ChainState{}
	if _, err := cs.supplyBreakdown(context.Background()); err == nil {
		t.Error("a breakdown was produced with no database — zeros would read as evidence")
	}

	out := cs.SupplyReconciliation(context.Background())
	if _, hasBreakdown := out["breakdown"]; hasBreakdown {
		t.Error("SupplyReconciliation published a breakdown it could not measure")
	}
}

// Who may hold AEQ — see docs/WHO_MAY_HOLD_AEQ.md.
//
// The rule is a property, not a quota: anyone may hold AEQ, and every holding
// decays and is capped whether or not a registered human is behind it. That is
// what makes the NUMBER of non-human accounts uninteresting, and it is only
// true while nobody adds an IsHuman check to either mechanism.
//
// Both of these pass today. They exist so that adding such a check fails a test
// instead of quietly turning non-human wallets into an escape hatch.

func TestNonHumanAccountsAreNotAnEscapeHatch(t *testing.T) {
	t.Run("demurrage applies to a non-human balance", func(t *testing.T) {
		cs := newTestState()
		cs.pool = &PoolState{}
		idle := nowUnix() - 400*24*3600

		human := &AccountState{Address: "0xperson", Balance: NewDecimal(9000), IsHuman: true, LastActivityAt: idle}
		other := &AccountState{Address: "0xwallet", Balance: NewDecimal(9000), IsHuman: false, LastActivityAt: idle}
		cs.accounts.Set(human.Address, human)
		cs.accounts.Set(other.Address, other)
		cs.humanCount = 1

		cs.mu.Lock()
		humanLost, err1 := cs.settleDemurrageLockedCtx(t.Context(), human)
		otherLost, err2 := cs.settleDemurrageLockedCtx(t.Context(), other)
		cs.mu.Unlock()
		if err1 != nil || err2 != nil {
			t.Fatalf("settle: %v / %v", err1, err2)
		}

		if otherLost <= 0 {
			t.Error("a non-human balance did not decay. Demurrage would then be avoidable by " +
				"holding AEQ in an unregistered wallet, and the count of such wallets would " +
				"suddenly matter very much")
		}
		if humanLost != otherLost {
			t.Errorf("identical idle balances decayed differently: human %v, non-human %v — "+
				"whichever decays less is the address everyone would use", humanLost, otherLost)
		}
	})

	t.Run("the wealth cap applies to a non-human balance", func(t *testing.T) {
		cs := newTestState()
		cs.pool = &PoolState{}
		// Several humans, so an average exists for the cap to be a multiple of.
		for i := 0; i < 4; i++ {
			addr := fmt.Sprintf("0xh%d", i)
			cs.accounts.Set(addr, &AccountState{Address: addr, Balance: NewDecimal(1000), IsHuman: true})
			cs.humanCount++
		}
		rich := &AccountState{Address: "0xhoard", Balance: NewDecimal(500000), IsHuman: false}
		cs.accounts.Set(rich.Address, rich)

		before := rich.Balance.Float()
		cs.mu.Lock()
		err := cs.enforceWealthCapLockedCtx(t.Context(), rich)
		cs.mu.Unlock()
		if err != nil {
			t.Fatal(err)
		}
		if rich.Balance.Float() >= before {
			t.Errorf("a non-human account kept %.2f AEQ, far above any cap on a %d-human "+
				"average. The cap would be evaded by moving funds to an unregistered address",
				rich.Balance.Float(), cs.humanCount)
		}
	})
}

// TestLiquidityIsNoLongerAShelter is the closed version of a gap this file
// used to record.
//
// Demurrage was levied on acc.Balance, and the wealth cap read acc.Balance.
// LP shares are not balance and the AMM reserve is not an account, so AEQ
// parked as liquidity escaped both: deposit, wait, withdraw, and the decay for
// that period was simply avoided. Measured 2026-08-20 the reserve held 3.9% of
// the entire supply that way.
//
// It was not defensible on the argument that pooled liquidity "is not idle".
// Providers are already paid for that service out of swap fees
// (distributeLPPoolLocked); the exemption was a second, unvoted payment that
// scaled with wealth — and it bound only the people who did not know the trick.
func TestLiquidityIsNoLongerAShelter(t *testing.T) {
	t.Run("demurrage reaches AEQ held as LP shares", func(t *testing.T) {
		cs := newTestState()
		cs.pool = &PoolState{
			ReserveAEQ:    NewDecimal(5000),
			ReserveTUSD:   NewDecimal(5000),
			TotalLPShares: NewDecimal(1000),
		}
		idle := nowUnix() - 400*24*3600
		lp := &AccountState{
			Address: "0xlp", Balance: NewDecimal(0), IsHuman: true,
			LPShares: NewDecimal(1000), LastActivityAt: idle,
		}
		cs.accounts.Set(lp.Address, lp)
		cs.humanCount = 1

		cs.mu.Lock()
		lost, err := cs.settleDemurrageLockedCtx(t.Context(), lp)
		cs.mu.Unlock()
		if err != nil {
			t.Fatal(err)
		}
		if lost.Float() <= 0 {
			t.Fatal("an idle holding of 5,000 AEQ worth of LP shares did not decay at all — " +
				"liquidity is a shelter again, and the rule binds only those who do not use it")
		}
		t.Logf("decayed %.6f AEQ of LP-held wealth", lost.Float())
	})

	t.Run("the wealth cap counts LP shares", func(t *testing.T) {
		cs := newTestState()
		for i := 0; i < 4; i++ {
			addr := fmt.Sprintf("0xh%d", i)
			cs.accounts.Set(addr, &AccountState{Address: addr, Balance: NewDecimal(1000), IsHuman: true})
			cs.humanCount++
		}
		cs.pool = &PoolState{
			ReserveAEQ:    NewDecimal(400000),
			ReserveTUSD:   NewDecimal(400000),
			TotalLPShares: NewDecimal(1000),
		}
		// Balance well under any cap, wealth far above it — the exact shape the
		// old implementation waved through.
		hoard := &AccountState{
			Address: "0xhoard", Balance: NewDecimal(10), IsHuman: true,
			LPShares: NewDecimal(1000),
		}
		cs.accounts.Set(hoard.Address, hoard)
		cs.humanCount++

		cs.mu.Lock()
		before := cs.lpValueLockedAEQ(hoard) + hoard.Balance.Float()
		err := cs.enforceWealthCapLockedCtx(t.Context(), hoard)
		after := cs.lpValueLockedAEQ(hoard) + hoard.Balance.Float()
		cs.mu.Unlock()
		if err != nil {
			t.Fatal(err)
		}
		if after >= before {
			t.Fatalf("wealth of %.2f AEQ held almost entirely as LP shares was not capped "+
				"(still %.2f). The cap would be evaded in one click by anyone who knew to "+
				"deposit into the pool", before, after)
		}
		t.Logf("capped total wealth from %.2f to %.2f AEQ", before, after)
	})
}
