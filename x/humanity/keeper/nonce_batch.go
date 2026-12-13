package keeper

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// Batched nonce reservation.
//
// WHY. A CPU profile taken under load on Contabo2 attributed 23.9% of all
// samples to ReserveNonce — one synchronous Postgres round trip per
// transaction, in its own autocommit transaction, before the transfer's own
// transaction even begins. Postgres reported 29,293,162 committed transactions
// against 3,096,743 chain transactions: roughly 9.5 database transactions for
// every transfer. Meanwhile the node ran at 198% of 600% available CPU with a
// 99.88% buffer-cache hit rate, so the cost was never the query or the disk —
// it was the sheer number of round trips.
//
// WHAT THIS DOES NOT CHANGE. The reservation is still an exact
// compare-and-swap per address: a row moves from `expected` to `next` only if
// it still holds `expected`, and RETURNING reports which ones actually did.
// Folding many of those into one statement changes how they travel to
// Postgres, not what they mean. That matters because this is the replay guard
// on the payment path — a weaker check here would mean a transaction could be
// accepted twice.
//
// WHY TWO ENTRIES FOR ONE ADDRESS DO NOT COLLIDE IN A BATCH. ReserveNonce is
// called while holding that sender's nonce shard lock (see sendRawTransaction),
// so a second request for the same address cannot reach this code until the
// first has returned. The first returns early only when its deadline
// (nonceDBFrist) has passed; it then marks its request as abandoned
// (aufgegeben), and the collector leaves abandoned requests out of the
// statement. If the mark comes too late, nonceBuendelOrdnen still keeps only
// the first request per address and answers every further one with an error.
// The statement therefore always holds distinct addresses, which is what
// makes a single multi-row UPDATE equivalent to N separate ones.
//
// A caller that gave up can still have its compare-and-swap committed (its
// request was already in a running statement). evm_nonces is then ahead of
// the shard: the next compare-and-swap of that sender fails, the per-item
// path reads the stored value again and answers "nonce already reserved"
// with the new value. A nonce is skipped, none is used twice.
//
// FIRST-EVER TRANSACTIONS ARE NOT BATCHED. expected == 0 means the account has
// no row yet and needs an INSERT ... ON CONFLICT DO NOTHING, which does not
// combine cleanly with the UPDATE above. That path happens once per address in
// its lifetime, so it keeps its own round trip rather than complicating the
// hot one.

// nonceBatchMaxSize bounds one statement. Well above the concurrency any
// single node has been observed to sustain, so the batch is limited by how
// many requests actually arrive rather than by this number.
const nonceBatchMaxSize = 512

// nonceBatchMaxWait is how long the collector waits for more reservations
// before sending what it has. Same tradeoff as transferBatchMaxWait, and the
// same value: every caller blocks until its batch returns, so a longer wait
// adds latency to each one and slows the arrival of the next.
const nonceBatchMaxWait = 1 * time.Millisecond

type nonceReserveRequest struct {
	address  string
	expected uint64
	next     uint64
	result   chan nonceReserveResult
	// aufgegeben: the caller stopped waiting (its deadline passed). The
	// collector no longer puts the request into a statement.
	aufgegeben atomic.Bool
}

// errNonceDoppeltImBuendel answers a second request for the same address in
// one batch (nonceBuendelOrdnen).
var errNonceDoppeltImBuendel = errors.New("batched nonce reservation: address already in this batch")

type nonceReserveResult struct {
	reserved bool
	err      error
}

// ensureNonceBatcherStarted brings the collector up on first use, so a
// ChainState that never reserves a nonce never starts a goroutine.
func (cs *ChainState) ensureNonceBatcherStarted() {
	cs.nonceBatchOnce.Do(func() {
		cs.nonceBatchCh = make(chan *nonceReserveRequest, nonceBatchMaxSize*4)
		go cs.runNonceBatcher()
	})
}

// runNonceBatcher collects reservations and executes each batch as one
// statement. Mirrors runTransferBatcher's shape deliberately: same collect
// loop, same bounded wait, so the two behave alike under load.
func (cs *ChainState) runNonceBatcher() {
	defer func() {
		if r := recover(); r != nil {
			fmt.Printf("[PANIC RECOVERED] nonce batcher: %v\n", r)
		}
	}()
	for first := range cs.nonceBatchCh {
		batch := []*nonceReserveRequest{first}
		timer := time.NewTimer(nonceBatchMaxWait)
	collect:
		for len(batch) < nonceBatchMaxSize {
			select {
			case req := <-cs.nonceBatchCh:
				batch = append(batch, req)
			case <-timer.C:
				break collect
			}
		}
		timer.Stop()
		cs.processNonceBatch(batch)
	}
}

// nonceBuendelOrdnen splits a collected batch: abandoned requests are dropped,
// of several requests for the same address only the first stays in the
// statement, the others are returned as doppelt.
func nonceBuendelOrdnen(batch []*nonceReserveRequest) (gueltig, doppelt []*nonceReserveRequest) {
	gueltig = make([]*nonceReserveRequest, 0, len(batch))
	gesehen := make(map[string]bool, len(batch))
	for _, req := range batch {
		if req.aufgegeben.Load() {
			continue
		}
		if gesehen[req.address] {
			doppelt = append(doppelt, req)
			continue
		}
		gesehen[req.address] = true
		gueltig = append(gueltig, req)
	}
	return gueltig, doppelt
}

// processNonceBatch runs one multi-row compare-and-swap and answers every
// caller that still waits.
//
// A caller waits at most nonceDBFrist (reserveNonceBatched) and then reports
// an error. Every path here still replies to every request it keeps —
// including the error paths — and the statement itself has the same deadline,
// so a full connection pool holds up the collector for at most nonceDBFrist
// per batch.
func (cs *ChainState) processNonceBatch(batch []*nonceReserveRequest) {
	reply := func(req *nonceReserveRequest, reserved bool, err error) {
		select {
		case req.result <- nonceReserveResult{reserved: reserved, err: err}:
		default: // caller gave up; never block the batcher on it
		}
	}
	batch, doppelt := nonceBuendelOrdnen(batch)
	for _, req := range doppelt {
		reply(req, false, errNonceDoppeltImBuendel)
	}
	if len(batch) == 0 {
		return
	}
	if cs.db == nil {
		for _, req := range batch {
			reply(req, true, nil)
		}
		return
	}

	// VALUES (...),(...) with the parameters flattened in the same order.
	var sb strings.Builder
	args := make([]interface{}, 0, len(batch)*3)
	sb.WriteString(`UPDATE evm_nonces AS n SET nonce = v.next FROM (VALUES `)
	for i, req := range batch {
		if i > 0 {
			sb.WriteByte(',')
		}
		base := i * 3
		sb.WriteString(`($` + strconv.Itoa(base+1) + `::text,$` + strconv.Itoa(base+2) + `::bigint,$` + strconv.Itoa(base+3) + `::bigint)`)
		args = append(args, req.address, int64(req.expected), int64(req.next))
	}
	// The WHERE is the compare-and-swap, unchanged from the single-row version:
	// a row moves only if it still holds exactly the nonce the caller expected.
	sb.WriteString(`) AS v(address, expected, next) WHERE n.address = v.address AND n.nonce = v.expected RETURNING n.address`)

	ctx, abbruch := context.WithTimeout(context.Background(), nonceDBFrist)
	defer abbruch()
	rows, err := cs.db.QueryContext(ctx, sb.String(), args...)
	if err != nil {
		// Report the failure rather than guessing: claiming a reservation
		// succeeded when the database never saw it would let the same nonce be
		// used twice.
		for _, req := range batch {
			reply(req, false, fmt.Errorf("batched nonce reservation: %w", err))
		}
		return
	}
	won := make(map[string]bool, len(batch))
	for rows.Next() {
		var addr string
		if scanErr := rows.Scan(&addr); scanErr == nil {
			won[strings.ToLower(addr)] = true
		}
	}
	rowsErr := rows.Err()
	rows.Close()
	if rowsErr != nil {
		for _, req := range batch {
			reply(req, false, fmt.Errorf("batched nonce reservation: %w", rowsErr))
		}
		return
	}
	// Anyone not in RETURNING lost the compare-and-swap — exactly what a
	// single-row UPDATE reporting zero affected rows means.
	for _, req := range batch {
		reply(req, won[req.address], nil)
	}
}

// reserveNonceBatched queues one reservation and waits for its answer, both
// at most until ctx ends (ReserveNonce: nonceDBFrist). After that the request
// is marked abandoned and an error comes back; the caller leaves its shard
// unchanged. An answer that is already there wins over the deadline.
func (cs *ChainState) reserveNonceBatched(ctx context.Context, address string, expected, next uint64) (bool, error) {
	cs.ensureNonceBatcherStarted()
	req := &nonceReserveRequest{
		address:  address,
		expected: expected,
		next:     next,
		// Buffered so processNonceBatch never blocks writing the answer.
		result: make(chan nonceReserveResult, 1),
	}
	select {
	case cs.nonceBatchCh <- req:
	case <-ctx.Done():
		return false, fmt.Errorf("batched nonce reservation: queue: %w", ctx.Err())
	}
	select {
	case res := <-req.result:
		return res.reserved, res.err
	case <-ctx.Done():
		req.aufgegeben.Store(true)
		select {
		case res := <-req.result:
			return res.reserved, res.err
		default:
		}
		return false, fmt.Errorf("batched nonce reservation: %w", ctx.Err())
	}
}
