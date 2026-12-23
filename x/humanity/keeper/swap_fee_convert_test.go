package keeper

import (
	"context"
	"testing"
)

var feePoolAddrs = []string{validatorsPoolAddr, lpPoolAddr, ubiPoolAddr, treasuryPoolAddr}

// TestSwapFee_TUsdConvertedToAEQ verifies a tUSD-denominated swap fee is
// converted to AEQ through the pool before crediting the four tokenomics pools,
// so the pools hold the AEQ they actually distribute (not stranded tUSD).
func TestSwapFee_TUsdConvertedToAEQ(t *testing.T) {
	cs := newTestState()
	cs.pool = &PoolState{ReserveAEQ: NewDecimal(1000), ReserveTUSD: NewDecimal(1000), TotalLPShares: NewDecimal(0)}

	if err := cs.distributeSwapFeeCtx(context.Background(), 10, false); err != nil { // 10 tUSD fee (a tUSD->AEQ buy)
		t.Fatalf("distributeSwapFeeCtx: %v", err)
	}

	var totalAEQ float64
	for _, addr := range feePoolAddrs {
		acc, ok := cs.accounts.Get(addr)
		if !ok {
			t.Fatalf("pool %s was not credited at all", addr)
		}
		if acc.TUsdBalance.Float() != 0 {
			t.Errorf("pool %s got tUSD %v — the fee should have been converted to AEQ", addr, acc.TUsdBalance.Float())
		}
		totalAEQ += acc.Balance.Float()
	}
	if totalAEQ <= 0 {
		t.Fatalf("pools received no AEQ — conversion did not happen")
	}
	// The fee's tUSD entered the pool's tUSD reserve; the AEQ it bought left the
	// AEQ reserve.
	if got := cs.pool.ReserveTUSD.Float(); got != 1010 {
		t.Errorf("reserveTUSD: want 1010 (1000 + 10 fee), got %v", got)
	}
	if cs.pool.ReserveAEQ.Float() >= 1000 {
		t.Errorf("reserveAEQ must shrink as AEQ leaves for the pools, got %v", cs.pool.ReserveAEQ.Float())
	}
	// Conservation: AEQ credited to the pools equals AEQ removed from the reserve
	// (within split-rounding dust).
	aeqRemoved := 1000 - cs.pool.ReserveAEQ.Float()
	if diff := totalAEQ - aeqRemoved; diff < -0.0001 || diff > 0.0001 {
		t.Errorf("distributed AEQ (%v) must equal AEQ removed from reserve (%v)", totalAEQ, aeqRemoved)
	}
	// 40/30/30/0 split seit dem 24.09.2026 (approximate — each share is rounded to 6 decimals).
	checkShare := func(addr string, frac float64) {
		got := acct(cs, addr).Balance.Float()
		want := totalAEQ * frac
		if diff := got - want; diff < -0.001 || diff > 0.001 {
			t.Errorf("pool %s: want ~%v (%.0f%%), got %v", addr, want, frac*100, got)
		}
	}
	checkShare(validatorsPoolAddr, 0.40)
	checkShare(lpPoolAddr, 0.30)
	checkShare(ubiPoolAddr, 0.30)
	checkShare(treasuryPoolAddr, 0)
}

// TestSwapFee_ConversionDeterministic proves the conversion reaches bit-
// identical state from identical inputs — the property that keeps the primary
// (swapLocked) and a replaying secondary (applySwapDeltaLocked) in consensus,
// since both call distributeSwapFeeCtx with the pool reserves in the same state.
func TestSwapFee_ConversionDeterministic(t *testing.T) {
	mk := func() *ChainState {
		cs := newTestState()
		cs.pool = &PoolState{ReserveAEQ: NewDecimal(1234), ReserveTUSD: NewDecimal(5678), TotalLPShares: NewDecimal(0)}
		return cs
	}
	a, b := mk(), mk()
	if err := a.distributeSwapFeeCtx(context.Background(), 7, false); err != nil {
		t.Fatalf("a: %v", err)
	}
	if err := b.distributeSwapFeeCtx(context.Background(), 7, false); err != nil {
		t.Fatalf("b: %v", err)
	}
	if a.pool.ReserveAEQ != b.pool.ReserveAEQ || a.pool.ReserveTUSD != b.pool.ReserveTUSD {
		t.Fatalf("reserves diverged: a=(%v,%v) b=(%v,%v)",
			a.pool.ReserveAEQ.Float(), a.pool.ReserveTUSD.Float(), b.pool.ReserveAEQ.Float(), b.pool.ReserveTUSD.Float())
	}
	for _, addr := range feePoolAddrs {
		if acct(a, addr).Balance != acct(b, addr).Balance {
			t.Errorf("pool %s balance diverged: a=%v b=%v", addr, acct(a, addr).Balance.Float(), acct(b, addr).Balance.Float())
		}
	}
}

// TestSwapFee_EmptyPoolFallsBackToTUsd verifies that if the pool can't price the
// fee (no liquidity), the fee is still credited — as tUSD — rather than lost.
// This branch is also deterministic (reserves are identical on all nodes).
func TestSwapFee_EmptyPoolFallsBackToTUsd(t *testing.T) {
	cs := newTestState()
	cs.pool = &PoolState{} // zero reserves — cannot price a swap

	if err := cs.distributeSwapFeeCtx(context.Background(), 10, false); err != nil {
		t.Fatalf("distributeSwapFeeCtx: %v", err)
	}
	var totalTUsd, totalAEQ float64
	for _, addr := range feePoolAddrs {
		totalTUsd += acct(cs, addr).TUsdBalance.Float()
		totalAEQ += acct(cs, addr).Balance.Float()
	}
	if totalTUsd <= 0 {
		t.Fatalf("fee was lost when the pool is empty; it must fall back to a tUSD credit")
	}
	if totalAEQ != 0 {
		t.Errorf("no AEQ should be credited when the pool can't price the fee, got %v", totalAEQ)
	}
	if cs.pool.ReserveAEQ.Float() != 0 || cs.pool.ReserveTUSD.Float() != 0 {
		t.Errorf("empty pool reserves must be untouched, got AEQ=%v tUSD=%v", cs.pool.ReserveAEQ.Float(), cs.pool.ReserveTUSD.Float())
	}
}

// TestSwapFee_AEQFeeCreditedDirectly verifies an AEQ-denominated fee (an
// AEQ->tUSD sell, or a demurrage/wealth-cap credit) is still credited directly
// as AEQ with no conversion and no reserve change.
func TestSwapFee_AEQFeeCreditedDirectly(t *testing.T) {
	cs := newTestState()
	cs.pool = &PoolState{ReserveAEQ: NewDecimal(1000), ReserveTUSD: NewDecimal(1000), TotalLPShares: NewDecimal(0)}

	if err := cs.distributeSwapFeeCtx(context.Background(), 10, true); err != nil { // AEQ fee
		t.Fatalf("distributeSwapFeeCtx: %v", err)
	}
	if cs.pool.ReserveAEQ.Float() != 1000 || cs.pool.ReserveTUSD.Float() != 1000 {
		t.Errorf("an AEQ fee must not touch reserves, got AEQ=%v tUSD=%v", cs.pool.ReserveAEQ.Float(), cs.pool.ReserveTUSD.Float())
	}
	if got := acct(cs, ubiPoolAddr).Balance.Float(); got != 3 { // 30% of 10
		t.Errorf("ubi pool: want 3 AEQ (30%% of 10), got %v", got)
	}
	if got := acct(cs, ubiPoolAddr).TUsdBalance.Float(); got != 0 {
		t.Errorf("ubi pool must hold no tUSD for an AEQ fee, got %v", got)
	}
}

// TestSaveAccountsToDBBatch_MatchesSequentialSaveAccountToDB is the direct
// regression guard for distributeSwapFeeCtx's batching (performance audit
// 2026-07-06): saveAccountsToDBBatch must produce EXACTLY the same
// accountSetXOR and per-account Version as calling saveAccountToDB once per
// account sequentially — accountSetXOR feeds the state root, so any
// divergence here would be the same class of bug behind both incidents
// earlier today. Uses 4 pre-existing accounts (matching distributeSwapFeeCtx's
// real usage) with distinct balances so the leaf-hash XOR-out/XOR-in step
// actually has a real prior leaf to cancel, not just XOR-in against zero.
func TestSaveAccountsToDBBatch_MatchesSequentialSaveAccountToDB(t *testing.T) {
	mkAccounts := func(cs *ChainState) []*AccountState {
		accs := make([]*AccountState, 4)
		for i, addr := range feePoolAddrs {
			acc := &AccountState{Address: addr, Balance: NewDecimal(float64(100 * (i + 1)))}
			acc.leafHash = accountLeaf(acc)
			xorInto(&cs.accountSetXOR, acc.leafHash) // seed the accumulator as if this account was already saved once
			cs.accounts.Set(addr, acc)
			accs[i] = acc
		}
		return accs
	}

	sequential := newTestState()
	seqAccs := mkAccounts(sequential)
	for i, acc := range seqAccs {
		acc.Balance = acc.Balance.Add(NewDecimal(float64(i + 1)))
		if err := sequential.saveAccountToDB(acc); err != nil {
			t.Fatalf("sequential save %s: %v", acc.Address, err)
		}
	}

	batched := newTestState()
	batchAccs := mkAccounts(batched)
	for i, acc := range batchAccs {
		acc.Balance = acc.Balance.Add(NewDecimal(float64(i + 1)))
	}
	if err := batched.saveAccountsToDBBatch(batchAccs); err != nil {
		t.Fatalf("batch save: %v", err)
	}

	if sequential.accountSetXOR != batched.accountSetXOR {
		t.Fatalf("accountSetXOR diverged: sequential=%x batched=%x", sequential.accountSetXOR, batched.accountSetXOR)
	}
	for i, addr := range feePoolAddrs {
		if seqAccs[i].Version != batchAccs[i].Version {
			t.Errorf("%s: Version diverged: sequential=%d batched=%d", addr, seqAccs[i].Version, batchAccs[i].Version)
		}
		if seqAccs[i].Balance != batchAccs[i].Balance {
			t.Errorf("%s: Balance diverged: sequential=%v batched=%v", addr, seqAccs[i].Balance.Float(), batchAccs[i].Balance.Float())
		}
		if seqAccs[i].leafHash != batchAccs[i].leafHash {
			t.Errorf("%s: leafHash diverged", addr)
		}
	}
}

// TestSaveAccountsToDBBatch_EmptyIsNoOp guards the len(accs)==0 fast path.
func TestSaveAccountsToDBBatch_EmptyIsNoOp(t *testing.T) {
	cs := newTestState()
	before := cs.accountSetXOR
	if err := cs.saveAccountsToDBBatch(nil); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cs.accountSetXOR != before {
		t.Fatal("an empty batch must not touch accountSetXOR")
	}
}
