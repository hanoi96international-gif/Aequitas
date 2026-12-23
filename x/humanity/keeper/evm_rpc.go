package keeper

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"os"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/rlp"
)

// evmRPCVerboseLog gates the per-call [RPC] diagnostic lines below (eth_call
// dispatch, balanceOf intercept result) that used to fire unconditionally
// on EVERY call including read-only polls — with rpcRateLimit's own comment
// already noting a legitimate dashboard/wallet fires several RPC calls per
// page load, that drowned out genuinely important warnings (e.g. a slot
// mismatch) in routine traffic (Performance audit 2026-07-06). Off by
// default; set EVM_RPC_VERBOSE_LOG=true to restore the old per-call trace
// for local debugging.
func evmRPCVerboseLog() bool {
	return os.Getenv("EVM_RPC_VERBOSE_LOG") == "true"
}

// rpcRateLimit bounds /rpc requests per IP. FIX (P1, beta-launch audit
// 2026-07-05): unlike every other mutating/expensive endpoint in this
// codebase, /rpc had no rate limiting at all — only a per-batch size cap
// (maxBatchSize) and a 1 MB body limit. Every single request, including a
// read-only eth_call, triggers EVMEngine.newStateDB() to reload account
// balances (bounded to the handful a call actually touches since the G5 fix
// — see that function's own comment) and every contract's entire storage
// from Postgres — with no rate limit, an unauthenticated caller could fire
// requests as fast as the network allows, each one forcing that reload. A
// sliding-window counter (not the single-
// cooldown-timestamp pattern used elsewhere in this codebase) since a
// legitimate wallet/dashboard needs to make several RPC calls per page
// load, not just one every few seconds.
// rpcRateLimit: ip -> *rpcRateLimitEntry, hoechstens
// grenzenSchluesselHoechstens Absender (begrenzte_karte.go).
var rpcRateLimit = neueBegrenzteKarte("rpc", grenzenSchluesselHoechstens, nil)

type rpcRateLimitEntry struct {
	mu          sync.Mutex
	windowStart time.Time
	count       int
}

const rpcRateLimitWindow = 10 * time.Second

// rpcUhr: die Uhr der Ratenbegrenzung. Nur Tests stellen sie um.
var rpcUhr = time.Now

// rpcRateLimitMax is the per-IP request ceiling within rpcRateLimitWindow.
// 200 (i.e. 20 requests/s) is generous headroom for a busy dashboard polling
// several endpoints, while still bounding worst-case newStateDB() reload spam
// per IP. That default is UNCHANGED and applies to every node that does not
// explicitly opt out.
//
// Made overridable via AEQUITAS_RPC_RATE_LIMIT_MAX (2026-07-24) because it —
// not the chain — became the binding constraint on throughput measurement.
// KORREKTUR (2026-08-29): dieser Absatz stand hier ein Jahr lang falsch und
// hat eine ganze Messreihe verdorben. Er sagte, der Begrenzer werde EINMAL JE
// HTTP-ANFRAGE geprueft, ein Buendel aus 100 Ueberweisungen koste also einen
// Tick, und eine einzelne Quelle komme damit auf 20 x 100 = 2.000
// Ueberweisungen/s.
//
// Das gilt seit dem P1-Fix vom 2026-07-21 (nach main portiert am 2026-08-14)
// nicht mehr. Abgebucht wird JE POSTEN -- siehe die Schleife
// `overBudget[i] = rpcRateLimited(ip)` in handleRPC, mitsamt ihrer eigenen
// Begruendung: genau dieses Schlupfloch (rpcRateLimitMax x maxBatchSize =
// 20.000 statt der dokumentierten 200) sollte sie schliessen.
//
// Die richtige Rechnung lautet also:
//
//	200 Posten je 10-s-Fenster  =  20 Ueberweisungen/s je IP
//
// nicht 2.000. Faktor 100 -- und in dieser Groessenordnung irrt sich niemand
// zu seinem Vorteil: wer aus dem alten Absatz den Wert fuer einen Lastlauf
// ableitet, setzt ihn hundertfach zu niedrig, misst ein Hundertstel und haelt
// den Knoten fuer langsam. Am 29.08.2026 hat genau das eine Messreihe auf
// 13-15 TPS gedeckelt, waehrend die Ursache im Begrenzer sass und nicht in
// der Kette.
//
// FUER EINEN LASTLAUF heisst das: die Zielrate in Ueberweisungen/s mal 10
// (Fensterlaenge) ist der Mindestwert, plus Reserve. 10.000 TPS brauchen also
// >= 100.000, nicht 10.000.
//
// Fuer echte Nutzung sind die 200 weiterhin reichlich: eine Wallet sendet
// einzelne Ueberweisungen, kein Buendel aus hundert.
//
// This is deliberately an ENV OVERRIDE rather than a raised default: the
// limiter is real protection for a publicly-reachable /rpc endpoint, and
// every operator who has not set the variable keeps exactly the behaviour
// they have today. Raising it is the same class of explicit, per-box operator
// decision as BLOCK_TIME or AEQUITAS_WAL_ENABLED — appropriate on a
// load-test box, not something to inherit silently.
//
// Invalid or non-positive values fall back to the default rather than
// disabling the limiter: a typo in an env var must never turn protection off.
var rpcRateLimitMax = rpcRateLimitMaxFromEnv()

const rpcRateLimitMaxDefault = 200

func rpcRateLimitMaxFromEnv() int {
	raw := strings.TrimSpace(os.Getenv("AEQUITAS_RPC_RATE_LIMIT_MAX"))
	if raw == "" {
		return rpcRateLimitMaxDefault
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		fmt.Printf("[RPC] ⚠ AEQUITAS_RPC_RATE_LIMIT_MAX=%q is not a positive integer — keeping the default of %d requests per %s per IP\n",
			raw, rpcRateLimitMaxDefault, rpcRateLimitWindow)
		return rpcRateLimitMaxDefault
	}
	if n != rpcRateLimitMaxDefault {
		fmt.Printf("[RPC] ⚠ Per-IP RPC rate limit raised to %d requests per %s (default %d) via AEQUITAS_RPC_RATE_LIMIT_MAX — this weakens a protection on a publicly reachable endpoint and is intended for a load-test box only\n",
			n, rpcRateLimitWindow, rpcRateLimitMaxDefault)
	}
	return n
}

// rpcRateLimited reports whether ip has exceeded rpcRateLimitMax requests
// within the current rpcRateLimitWindow, incrementing its counter either way.
func rpcRateLimited(ip string) bool {
	v, ok := rpcRateLimit.LoadOrStore(ip, &rpcRateLimitEntry{windowStart: rpcUhr()})
	if !ok {
		return true // voll, auch je Netz: ein neuer Absender wird begrenzt (begrenzte_karte.go)
	}
	entry := v.(*rpcRateLimitEntry)
	entry.mu.Lock()
	defer entry.mu.Unlock()
	if jetzt := rpcUhr(); jetzt.Sub(entry.windowStart) > rpcRateLimitWindow {
		entry.windowStart = jetzt
		entry.count = 0
	}
	entry.count++
	return entry.count > rpcRateLimitMax
}

// rpcRateLimitErreicht: Lehnt rpcRateLimited die naechste Anfrage von ip ab?
// Zaehlt nichts. Fuer Arbeit, die vor dem Zaehlen teuer waere (rpcKonten).
func rpcRateLimitErreicht(ip string) bool {
	v, ok := rpcRateLimit.Load(ip)
	if !ok {
		return false
	}
	entry := v.(*rpcRateLimitEntry)
	entry.mu.Lock()
	defer entry.mu.Unlock()
	return rpcUhr().Sub(entry.windowStart) <= rpcRateLimitWindow && entry.count >= rpcRateLimitMax
}

// rpcRateLimitAufraeumen: Eintraege, deren Fenster seit zwei Fenstern vorbei
// ist, loeschen -- auch die je Netz (begrenzte_karte.go, Range).
func rpcRateLimitAufraeumen(now time.Time) {
	rpcRateLimit.Range(func(k, v interface{}) bool {
		entry := v.(*rpcRateLimitEntry)
		entry.mu.Lock()
		stale := now.Sub(entry.windowStart) > 2*rpcRateLimitWindow
		entry.mu.Unlock()
		if stale {
			rpcRateLimit.Delete(k)
		}
		return true
	})
}

func init() {
	// Periodically clean up expired rate-limit entries to prevent unbounded
	// growth — mirrors registerRateLimit's own cleanup goroutine
	// (register.go). Safe to delete an entry a concurrent request is mid-way
	// through reading: the counter's only job is "count within window", so
	// an orphaned entry simply gets garbage collected once released; unlike
	// registerWalletLocks' mutex (see lockWallet's comment), there's no
	// exclusion property that a stale reference could silently break.
	SafeGoroutine("rpcRateLimit-cleanup", func() {
		for {
			time.Sleep(60 * time.Second)
			// FIX (P0-3, beta-launch audit 2026-07-05): recover per-iteration —
			// see safeCall's comment. A panicked cleanup pass must not
			// permanently end this loop; the map would just grow unbounded from
			// that point on with nothing to notice.
			SafeCall("rpcRateLimit-cleanup-tick", func() {
				rpcRateLimitAufraeumen(time.Now())
			})
		}
	})
}

// EVMRPCServer handles Ethereum JSON-RPC requests
type EVMRPCServer struct {
	dag   *BlockDAG
	state *ChainState
	evm   *EVMEngine
	// The six txHash-keyed caches moved into shards; see txMetaShard below for
	// why, and what it replaced.
	txMeta [txMetaShardCount]txMetaShard
	// nonceShards shards the nonce critical section by sender address.
	//
	// FIX (2026-07-26, measured): sendRawTransaction used to hold the single mu
	// across the whole load-check-reserve sequence -- INCLUDING two synchronous
	// Postgres calls, LoadNonce and ReserveNonce. Every transaction on the node
	// therefore waited for the previous one's database round trip, which caps
	// throughput at roughly one DB write at a time. Goroutine dumps under load
	// on Contabo2 showed 142 of ~147 in-flight requests blocked on that mutex,
	// and measured throughput sat at 428-466 TPS across every configuration
	// tried -- WAL, disk, GC, signature verification and the rate limiter were
	// all ruled out as the cause before this was found.
	//
	// The race the original comment guards against is between two requests from
	// the SAME sender both reserving the same nonce. Sharding by sender keeps
	// that mutual exclusion exactly as strict as before -- same address, same
	// lock, same ordering -- while letting different accounts proceed in
	// parallel, which they can always do safely because a nonce is per-account
	// by definition.
	//
	// Fixed-size array rather than a map: no allocation, no eviction, and no
	// lock needed to find a lock.
	nonceShards [nonceShardCount]nonceShard
}

// nonceShard is one slice of the nonce cache: a mutex and the map it alone
// guards.
//
// FIX (2026-07-26): the map MUST be sharded together with the mutex. The first
// version of this sharding kept a single `nonces map[string]uint64` on the
// server and only split the lock, so two senders landing in different shards
// held different mutexes while writing the same Go map. A Go map is unsafe for
// concurrent writes regardless of whether the keys differ, and the runtime
// aborts the whole process with "fatal error: concurrent map writes" when it
// notices -- an unrecoverable crash, not a recoverable panic, which is exactly
// the failure mode to expect from a node under multi-sender load. Giving each
// shard its own map restores the invariant the sharding was supposed to
// preserve: every access to a map happens under the one mutex beside it.
type nonceShard struct {
	mu     sync.Mutex
	nonces map[string]uint64
}

// nonceShardCount is a power of two so the shard index is a mask rather than a
// division.
//
// Was 256, chosen against the core count. That reasoning was wrong: what
// collides here is concurrent SENDERS, not cores. Measured on Contabo2 with a
// load generator driving 597 concurrent senders, that is 2.3 senders per shard
// and 22 goroutines were waiting in sync.Mutex.Lock inside sendRawTransaction.
// 2048 puts it back under one sender per shard at that concurrency, and the
// array costs 8 bytes of mutex plus a map header per shard - kilobytes, against
// a node already holding hundreds of megabytes under load.
const nonceShardCount = 2048

// nonceShardFor returns the shard owning addr's nonce -- both the lock and the
// map that lock guards. Callers must use this for EVERY nonce access; reaching
// a nonce map through any other shard would leave it guarded by two different
// mutexes, which is no guard at all.
func (s *EVMRPCServer) nonceShardFor(addr string) *nonceShard {
	h := uint32(2166136261)
	for i := 0; i < len(addr); i++ {
		h = (h ^ uint32(addr[i])) * 16777619
	}
	return &s.nonceShards[h&(nonceShardCount-1)]
}

// txMetaShard owns one slice of the six txHash-keyed caches, together with the
// lock that guards them.
//
// WHY THIS IS SHARDED (measured, 2026-07-26). These six maps used to live under
// the single EVMRPCServer.mu, taken at ten separate points in this file and
// several times per transaction. Goroutine dumps under confirmed load on
// Contabo2 showed 44-68 of ~215 goroutines blocked on exactly that mutex, at
// the txSenders/txTos write in sendRawTransaction -- the largest lock wait in
// the process, and the remaining ceiling after the nonce path was sharded out.
//
// Sharding works cleanly here because EVERY one of those ten critical sections
// touches exactly one transaction hash: the one it is currently handling. Two
// transactions with different hashes share no state at all, so they have no
// reason to wait for each other, and after this they no longer do. That is a
// stronger property than the nonce sharding above, where two senders can still
// collide on a shard -- here a collision costs only what the old global lock
// cost every pair anyway.
//
// deployedContracts is sharded along with the rest despite looking unrelated:
// it too is keyed by txHash (txHash -> contract address), and the receipt path
// reads it in the same critical section as txStatus.
type txMetaShard struct {
	mu        sync.Mutex
	status    map[string]bool   // txHash -> true if execution succeeded
	errMsg    map[string]string // txHash -> error message if failed
	senders   map[string]string // txHash -> sender address (lowercase)
	tos       map[string]string // txHash -> to address (lowercase, "" for contract creation)
	deployed  map[string]string // txHash -> deployed contract address (lowercase)
	nonces    map[string]uint64 // txHash -> die ECHTE Nonce des Absenders
	values    map[string]string // txHash -> uebertragener Betrag als Hex-Wei
	gasLimits map[string]uint64 // txHash -> angefordertes Gaslimit
	types     map[string]uint8  // txHash -> echter Typ (0 alt, 2 EIP-1559)
	inputs    map[string]string // txHash -> Aufrufdaten als Hex, "" wenn zu gross

	// Insertion order, for bounded eviction — a ring buffer, not a slice that
	// gets re-created. Allocated once at its final size and then only written
	// through; see note() for the measurement that forced this shape.
	order     []string
	orderHead int // index of the oldest entry once full, next free slot while filling
	orderLen  int // entries currently held, never above txMetaMaxPerShard
}

// txMetaShardCount is a power of two so the index is a mask. 64 is well above
// the core count of any node this runs on, so lock collisions between two
// unrelated transactions are rare.
const txMetaShardCount = 64

// txMetaMax bounds the caches across ALL shards. They are short-lived caches,
// not the record of truth: SaveTxReceipt persists the same status durably, and
// chain_tx_block_index records which block a transaction landed in. They only
// need to cover the window where a wallet polls straight after getting its hash
// back, and 100,000 entries is several seconds of history even at the 50k TPS
// this chain is tuned for.
//
// Before this bound existed the maps grew for the whole process lifetime --
// every transaction added roughly four permanent entries. That was a leak, and
// it also made the lock progressively more expensive, because Go rehashes a
// growing map while the caller holds it.
// txInputMaxBytes begrenzt, wie grosse Aufrufdaten mitgehalten werden. Die
// Karten sind auf txMetaMax Eintraege gedeckelt, aber ein Eintrag mit
// unbegrenzter Groesse macht diesen Deckel wertlos: 100.000 Aufrufe zu je
// einem Megabyte waeren 100 GB. Vier Kilobyte decken jeden Aufruf ab, den
// diese Kette kennt (Swaps liegen bei rund hundert Byte).
// gasProTx ist der Verbrauch einer einfachen Ueberweisung. Er ist nicht
// gemessen (die EVM gibt keinen zurueck), aber fuer den Normalfall exakt --
// und er steht an EINER Stelle, damit gasUsed und cumulativeGasUsed nicht
// wieder auseinanderlaufen koennen.
const gasProTx uint64 = 21000

// chainIDHex: die Chain-ID der V8-Genesis (eingefroreneChainID), fest --
// checkpointChainID haengt daran. Was eth_chainId JETZT meldet, sagt
// chainIDHexFuer(nowUnix()) (chain_id_wechsel.go).
const chainIDHex = "0x786" // 1926

// mussJSON verpackt einen String als JSON-Rohwert. Nur fuer den
// fullTx-Zweig von blockToMap, der getTransactionByHash mit demselben
// Parameterformat aufruft, das die Schnittstelle ohnehin liefert.
func mussJSON(v string) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

const txInputMaxBytes = 4096

const txMetaMax = 100000

// txMetaMaxPerShard divides that budget evenly. Hashes distribute uniformly, so
// no shard reaches its share meaningfully before the others.
const txMetaMaxPerShard = txMetaMax / txMetaShardCount

// txMetaShardFor returns the shard owning txHash. Callers must use this for
// EVERY access to these six maps; reaching one through a different shard would
// leave it guarded by two mutexes, which is no guard at all.
func (s *EVMRPCServer) txMetaShardFor(txHash string) *txMetaShard {
	h := uint32(2166136261)
	for i := 0; i < len(txHash); i++ {
		h = (h ^ uint32(txHash[i])) * 16777619
	}
	return &s.txMeta[h&(txMetaShardCount-1)]
}

// note records that txHash was just written into this shard and drops the
// oldest entries once the shard is over its share of the budget. The caller
// must already hold sh.mu, exactly as for the map writes themselves.
// A ring buffer, because the previous shape allocated on every single call
// once the cache was full.
//
// It appended, found itself one over the cap, deleted the one oldest entry,
// then allocated a FRESH []string of txMetaMaxPerShard entries and copied the
// whole thing across — per transaction, forever, in steady state. An
// allocation profile taken under 597-sender load on Contabo2 put 3.29GB, i.e.
// 36.05% of every byte the node allocated, in this one function: about 25KB
// per transfer, roughly 148MB/s of garbage at the 5,930 TPS measured
// alongside it. Allocation and GC together accounted for 18.3% of the node's
// CPU, and this was the largest single contributor to it.
//
// The eviction policy is unchanged — the cache still holds exactly the last
// txMetaMaxPerShard hashes and drops the oldest to make room. Only the
// bookkeeping changed: overwriting one slot costs nothing and retains nothing,
// where re-creating the backing array cost a full copy. The old comment about
// re-slicing to avoid retaining evicted strings was addressing a real hazard
// in that shape; a ring has no such hazard, since the evicted string is
// overwritten in place by its replacement.
func (sh *txMetaShard) note(txHash string) {
	if sh.order == nil {
		// Allocated once per shard, at full size, and never grown or replaced.
		sh.order = make([]string, txMetaMaxPerShard)
	}
	if sh.orderLen == txMetaMaxPerShard {
		// Full: the slot about to be written holds the oldest hash, so drop its
		// map entries before overwriting it.
		old := sh.order[sh.orderHead]
		delete(sh.status, old)
		delete(sh.errMsg, old)
		delete(sh.senders, old)
		delete(sh.tos, old)
		delete(sh.deployed, old)
		delete(sh.nonces, old)
		delete(sh.values, old)
		delete(sh.gasLimits, old)
		delete(sh.types, old)
		delete(sh.inputs, old)
	} else {
		sh.orderLen++
	}
	sh.order[sh.orderHead] = txHash
	sh.orderHead++
	if sh.orderHead == txMetaMaxPerShard {
		sh.orderHead = 0
	}
}

func NewEVMRPCServer(dag *BlockDAG, state *ChainState) *EVMRPCServer {
	engine, err := NewEVMEngine(state)
	if err != nil {
		fmt.Printf("[EVM] Warning: could not init EVM engine: %v\n", err)
	}
	// Share the EVMEngine with the DAG so replayTransactions can call
	// BioVerifier directly when verifying ZK proofs in register_human TXs.
	if engine != nil {
		dag.evm = engine
		// Must run AFTER dag.evm is set (verifyZKProof needs it) and can only
		// start here — dag.evm is nil for the whole of NewBlockchain. See
		// repairUnreplayedBlocks' own comment.
		//
		// FIX (P0 availability, 2026-07-25 night — Primary served 502 for ~35
		// minutes): this used to run SYNCHRONOUSLY, blocking the rest of boot
		// (including the HTTP listener) until every unreplayed block was
		// repaired. The unbounded finder (70e5b27, same day) surfaced a
		// multi-thousand-block backlog including 50k-transfer loadtest blocks
		// — each taking minutes — so the whole node was unreachable for the
		// duration while the rest of the network kept running. The repair is
		// pure background catch-up of HISTORICAL effects (live replay
		// serializes against it per-block via replayMu, and production is
		// separately gated by hasCaughtUpWithAllPeers) — nothing in serving
		// HTTP requires it to have finished. Run it in the background so the
		// node is reachable immediately.
		SafeGoroutine("repairUnreplayedBlocks", dag.repairUnreplayedBlocks)
	}
	s := &EVMRPCServer{
		dag:   dag,
		state: state,
		evm:   engine,
	}
	s.initNonceShards()
	s.initTxMetaShards()
	return s
}

// initTxMetaShards gives every shard its own maps up front, for the same
// reason initNonceShards does: no lazy initialisation on a hot path, and no
// way for a nil map write to reach a live node.
func (s *EVMRPCServer) initTxMetaShards() {
	for i := range s.txMeta {
		sh := &s.txMeta[i]
		sh.status = make(map[string]bool)
		sh.errMsg = make(map[string]string)
		sh.senders = make(map[string]string)
		sh.tos = make(map[string]string)
		sh.deployed = make(map[string]string)
		sh.nonces = make(map[string]uint64)
		sh.values = make(map[string]string)
		sh.gasLimits = make(map[string]uint64)
		sh.types = make(map[string]uint8)
		sh.inputs = make(map[string]string)
	}
}

// initNonceShards gives every shard its own map up front, so no code path has
// to lazily initialise one and no nil map write can reach a live node. Split
// out so the tests build the shards exactly the way production does.
func (s *EVMRPCServer) initNonceShards() {
	for i := range s.nonceShards {
		s.nonceShards[i].nonces = make(map[string]uint64)
	}
}

// ─── HTTP HANDLER ─────────────────────────────────────────────────────────────

func (s *EVMRPCServer) handleRPC(w http.ResponseWriter, r *http.Request) {
	// Timed from the first line of the handler to the encoded response, so the
	// figure is directly comparable with TransferAtomic's own average. The
	// subtraction between the two is the whole point -- see rpc_phase_stats.go
	// for the arithmetic that made this necessary.
	handlerStart := time.Now()
	handlerItems := 0
	defer func() { noteRPCHandler(time.Since(handlerStart), handlerItems) }()

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")

	if r.Method == "OPTIONS" {
		w.WriteHeader(200)
		return
	}

	ip := clientIP(r)
	// Freigestellt nur nach TCP-Adresse, siehe rpc_frei.go.
	frei := rpcRateLimitFrei(r)

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20) // 1 MB limit — prevents memory exhaustion via /rpc
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, -32700, "Parse error", nil)
		return
	}

	// ROTIERENDER LEITER: was annimmt, gehoert zum Leiter (leitung.go).
	// Die Ratenbegrenzung gilt HIER, vor der Weiterleitung -- der Leiter
	// stellt die Validatoren frei (sie leiten fuer viele Menschen weiter),
	// und ohne diese Pruefung waere jeder Folger ein Umweg um jede Grenze.
	// Ist sie schon erreicht oder das Buendel zu gross, geht es unten weiter:
	// Dort lehnt dieser Knoten ab, ohne eine Signatur wiederherzustellen. War
	// die Grenze hier erreicht (ueberGrenze), gilt das unten auch dann, wenn
	// das Fenster inzwischen ablief; sonst antwortete er aus seinem eigenen,
	// womoeglich aelteren Stand.
	posten, ueberGrenze := 0, false
	if s.state != nil && rpcSchreibt(body) && s.state.weiterleitungDenkbar(r) {
		if ueberGrenze = !frei && rpcRateLimitErreicht(ip); !ueberGrenze {
			posten = rpcPostenZahl(body)
		}
	}
	if posten > 0 && posten <= rpcMaxBuendel {
		// Voll? Dann abweisen, BEVOR rpcKonten jede Signatur wiederherstellt.
		// Gemessen am 01.10.2026 (C1-Pruefstand, 4.000 Konten, CPU-Profil):
		// rpcKonten kostete 46 % der CPU, davon die Wiederherstellung 25 % --
		// auch fuer die 74 % der Posten, die gleich danach mit "too much work
		// in flight" abgewiesen wurden. Dieselbe Begruendung wie bei der
		// Schranke im Buendelpfad unten: Ablehnung kostet einen Zaehler,
		// keine secp256k1-Rechnung. Nur fuer Ueberweisungen; eine reine
		// Nonce-Abfrage stellt nichts wieder her.
		if bytes.Contains(body, []byte(`"eth_sendRawTransaction"`)) && inflightVoll(int64(posten)) {
			handlerItems = posten
			schreibeBesetzt(w, body, posten)
			return
		}
		if ziel := s.state.weiterleitungsZiel(r, rpcKonten(body)...); ziel != "" {
			if !frei {
				for i := 0; i < posten; i++ {
					if rpcRateLimited(ip) {
						writeError(w, -32005, "rate limited: too many requests, try again shortly", anfrageID(body))
						return
					}
				}
			}
			switch leiteWeiter(w, r, ziel, body) {
			case weiterBeantwortet:
				handlerItems = 1
				return
			case weiterUnklar:
				// Abfragen buchen nichts: die beantwortet dieser Knoten selbst.
				if rpcKannUeberweisen(body) {
					handlerItems = posten
					schreibeWeiterleitungUnklar(w, body)
					return
				}
			}
		}
	}

	// Handle batch requests
	if len(body) > 0 && body[0] == '[' {
		// Ueberweisungsbuendel in der ueblichen Form ohne Reflexion lesen
		// (rpc_buendel_lesen.go); alles andere wie bisher.
		batch, schnell, ok := buendelSchnellLesen(body)
		if !ok {
			schnell = nil
			batch = nil
			if err := json.Unmarshal(body, &batch); err != nil {
				writeError(w, -32700, "Parse error", nil)
				return
			}
		}
		// P2-AUDIT: Limit batch size to prevent DoS via 1 MB batch of expensive calls.
		// 100 requests per batch is generous for any legitimate client use case.
		const maxBatchSize = rpcMaxBuendel
		if len(batch) > maxBatchSize {
			writeError(w, -32600, fmt.Sprintf("batch too large: max %d requests, got %d", maxBatchSize, len(batch)), nil)
			return
		}
		// Warteschlange beschraenken -- BEVOR die teure Signaturpruefung laeuft.
		// Abgelehnte Arbeit soll einen Zaehler kosten, nicht eine secp256k1-
		// Wiederherstellung je Posten; das ist dieselbe Begruendung, mit der
		// der Ratenbegrenzer oben vor dem Dekodieren geprueft wird.
		//
		// Ohne diese Schranke nimmt der Knoten unbegrenzt an und liefert nach
		// der Zeitgrenze des Clients aus: am 29.08.2026 ergaben 576
		// gleichzeitige Sender 0 Erfolge und 138.000 Zeitueberschreitungen,
		// waehrend der Knoten durchgehend fehlerfrei arbeitete. Siehe
		// inflight_grenze.go.
		if !inflightEintritt(int64(len(batch))) {
			handlerItems = len(batch)
			encodeStart := time.Now()
			schreibeBesetztBuendel(w, len(batch), "server busy: too much work in flight, try again shortly")
			noteRPCEncode(time.Since(encodeStart))
			return
		}
		defer inflightAustritt(int64(len(batch)))
		// FIX (2026-07-25, 50k-TPS deep-dive): decode + ecrecover every
		// eth_sendRawTransaction item in the batch up front, in parallel,
		// before the serial dispatch loop below. types.Sender (secp256k1
		// recovery) is the single most CPU-expensive step per tx (profiled at
		// evm_storage.go:2230 — 17.54% of a benchmark run) and is a pure,
		// side-effect-free function: decoding one tx's signature can never
		// depend on or interfere with another's, so this is a safe, purely
		// mechanical parallelization, unlike batching the signatures
		// algebraically (not viable for standard ECDSA — see
		// SCALING_ARCHITECTURE.md's 2026-07-25 deep-dive, finding D) or
		// parallelizing the actual state mutation below (which stays fully
		// serial — nonce reservation and dispatch order must not change).
		// FIX (P1, security audit 2026-07-21, ported to main 2026-08-14):
		// rpcRateLimited used to be checked exactly ONCE per HTTP request,
		// before the body was even parsed — so a single request carrying a
		// maxBatchSize batch consumed one unit of the per-IP budget no matter
		// how many calls it dispatched. That let a caller reach
		// rpcRateLimitMax * maxBatchSize (200 * 100 = 20,000) dispatches per
		// window instead of the documented rpcRateLimitMax.
		//
		// Charged per batch ITEM here, and deliberately BEFORE the parallel
		// decode below rather than in the dispatch loop: decodeAndRecoverSender
		// is secp256k1 recovery, the single most CPU-expensive step per
		// transaction (~17.5% of a profiled run). Rejecting over-budget items
		// first means a flood costs the node a map lookup each, not a signature
		// recovery each — which is the whole point of a rate limit on this
		// endpoint.
		overBudget := make([]bool, len(batch))
		for i := range batch {
			overBudget[i] = !frei && (rpcRateLimited(ip) || ueberGrenze)
		}

		// Weist die Annahme gerade ohnehin ab (admissionRefusalReason:
		// WAL-Druck, Rueckstau, Stillstand), keine Signatur vorab
		// wiederherstellen. sendRawTransaction prueft denselben Grund als
		// Erstes und antwortet -32005, bevor es selbst dekodiert. Gemessen am
		// 01.10.2026 (C1-Pruefstand): ohne diese Abkuerzung gingen 50 % der
		// CPU in Wiederherstellungen fuer Posten, die danach abgewiesen
		// wurden -- und der Knoten bremste sich damit selbst aus.
		annahmeZu := s.state != nil && admissionRefusalReason() != ""

		precomputed := make([]*precomputedSendTx, len(batch))
		var pending []int
		for i, raw := range batch {
			if overBudget[i] || annahmeZu {
				continue
			}
			var p buendelPosten
			if schnell != nil {
				p = schnell[i]
			} else {
				p = postenLesen(raw)
			}
			if !p.ok {
				continue
			}
			pending = append(pending, i)
			// Umschlag und Parameter sind hier schon gelesen -- handleSingle
			// und sendRawTransaction lesen sie nicht noch einmal (je Posten
			// zwei JSON-Durchlaeufe weniger; Pruefstand 01.10.2026: JSON-
			// Dekodieren 13 % der Knoten-CPU unter Last).
			precomputed[i] = &precomputedSendTx{rawHex: p.rawHex, geparst: true, id: p.id, method: p.method, params: p.params}
		}
		if len(pending) > 0 {
			decodeStart := time.Now()
			workers := runtime.NumCPU()
			if workers > len(pending) {
				workers = len(pending)
			}
			var wg sync.WaitGroup
			jobs := make(chan int)
			for w := 0; w < workers; w++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					for i := range jobs {
						p := precomputed[i]
						p.tx, p.sender, p.senderErr, p.err = decodeAndRecoverSender(p.rawHex)
					}
				}()
			}
			for _, i := range pending {
				jobs <- i
			}
			close(jobs)
			wg.Wait()
			noteRPCDecode(time.Since(decodeStart))

			// Every sender and nonce is known now, so a batch's consecutive run
			// can be reserved in ONE database round trip instead of one per
			// transaction. Deliberately after the decode -- it needs tx.Nonce().
			s.preReserveBatchNonces(precomputed, pending)
		}
		// DIE POSTEN EINES BUENDELS NEBENLAEUFIG, NICHT NACHEINANDER.
		//
		// Bis zum 12.09.2026 lief diese Schleife seriell: 100 Posten, jeder
		// mit seiner eigenen Wartezeit auf den WAL-Gruppen-Commit, rund drei
		// Sekunden je Buendel -- und der Generator zu 99 Prozent im Warten.
		// Der WAL-Schreiber war dabei nur zu 74 Prozent ausgelastet, mit
		// Buendeln von 17 Datensaetzen: es kam nicht mehr an, weil alles
		// hintereinander stand.
		//
		// Nebenlaeufig ist es erst seit wal.AppendAsync sicher UND wirksam:
		// die Shard-Sperre haelt keinen fsync mehr, Posten desselben
		// Absenders teilen sich den Gruppen-Commit. Die Nonces eines
		// Absender-Laufs sind vorab reserviert (nonceReserved), darum
		// streiten sie sich nicht. Was sich aendert: laeuft einem Absender
		// mitten im Buendel das Guthaben aus, ist nicht mehr garantiert, dass
		// genau die hinteren Posten scheitern -- ueber mehrere Anfragen hinweg
		// war das ohnehin nie garantiert.
		//
		// Die Ergebnisse stehen an ihrer Position; das Buendel antwortet in
		// der Reihenfolge der Anfrage, wie es JSON-RPC verlangt.
		results := make([]interface{}, len(batch))
		// Stufe 1.0: Posten DESSELBEN Absenders nacheinander, in
		// Nonce-Reihenfolge -- die Annahme verlangt je Absender steigende
		// Nonces (sonst stuenden sie falsch herum im Block). Nebenlaeufig
		// liefe Nonce 6 womoeglich vor 5, und 5 waere danach "zu niedrig":
		// Generalprobe 26.09.2026, 440.169 von 605.430 Posten so abgelehnt.
		// Verschiedene Absender bleiben nebenlaeufig.
		gruppen := buendelGruppen(len(batch), precomputed, signierteUeberweisungenAufnehmen(nowUnix()))
		parallel := rpcBatchParallel()
		if parallel > len(gruppen) {
			parallel = len(gruppen)
		}
		if parallel < 1 {
			parallel = 1
		}
		var bwg sync.WaitGroup
		bjobs := make(chan []int)
		for w := 0; w < parallel; w++ {
			bwg.Add(1)
			go func() {
				defer bwg.Done()
				for gruppe := range bjobs {
					for _, i := range gruppe {
						if overBudget[i] {
							// Fail closed, exactly like the single-request path below:
							// the item is answered, but never dispatched.
							results[i] = errorResponse(anfrageID(batch[i]), -32005, "rate limited: too many requests, try again shortly")
							continue
						}
						results[i] = s.handleSingle(batch[i], precomputed[i])
					}
				}
			}()
		}
		for _, g := range gruppen {
			bjobs <- g
		}
		close(bjobs)
		bwg.Wait()
		handlerItems = len(batch)
		encodeStart := time.Now()
		json.NewEncoder(w).Encode(results)
		noteRPCEncode(time.Since(encodeStart))
		return
	}

	if !frei && (rpcRateLimited(ip) || ueberGrenze) {
		writeError(w, -32005, "rate limited: too many requests, try again shortly", anfrageID(body))
		return
	}
	// Auch der Einzelpfad zaehlt mit: eine Flut einzelner Anfragen fuellt
	// dieselbe Warteschlange wie ein Buendel.
	if !inflightEintritt(1) {
		writeError(w, -32005, "server busy: too much work in flight, try again shortly", anfrageID(body))
		return
	}
	defer inflightAustritt(1)
	result := s.handleSingle(body, nil)
	handlerItems = 1
	encodeStart := time.Now()
	json.NewEncoder(w).Encode(result)
	noteRPCEncode(time.Since(encodeStart))
}

func (s *EVMRPCServer) handleSingle(body []byte, pre *precomputedSendTx) interface{} {
	var req struct {
		JSONRPC string            `json:"jsonrpc"`
		ID      interface{}       `json:"id"`
		Method  string            `json:"method"`
		Params  []json.RawMessage `json:"params"`
	}

	if pre != nil && pre.geparst {
		req.ID, req.Method, req.Params = pre.id, pre.method, pre.params
	} else if err := json.Unmarshal(body, &req); err != nil {
		return errorResponse(nil, -32700, "Parse error")
	}

	result, rpcErr := s.dispatch(req.Method, req.Params, pre)
	if rpcErr != nil {
		return errorResponse(req.ID, rpcErr.Code, rpcErr.Message)
	}
	return erfolgResponse(req.ID, result)
}

// ─── DISPATCH ─────────────────────────────────────────────────────────────────

func (s *EVMRPCServer) dispatch(method string, params []json.RawMessage, pre *precomputedSendTx) (interface{}, *RPCError) {
	switch method {

	case "eth_chainId":
		// Vor dem Stichtag 0x786 (1926), ab ihm 0x125e602 (chain_id_wechsel.go).
		return chainIDHexFuer(nowUnix()), nil

	case "net_version":
		return strconv.FormatInt(chainIDJetzt(), 10), nil

	case "eth_blockNumber":
		block := s.dag.LatestBlock()
		if block == nil {
			return "0x0", nil
		}
		return fmt.Sprintf("0x%x", block.Height), nil

	case "eth_gasPrice":
		return "0x0", nil

	case "eth_maxPriorityFeePerGas":
		return "0x0", nil

	case "eth_feeHistory":
		return s.feeHistory(params)

	case "eth_estimateGas":
		return s.estimateGas(params)

	case "eth_getTransactionCount":
		return s.getTransactionCount(params)

	case "eth_getBalance":
		return s.getBalance(params)

	case "eth_getCode":
		return s.getCode(params)

	case "eth_call":
		return s.ethCall(params)

	case "eth_sendRawTransaction":
		return s.sendRawTransaction(params, pre)

	case "eth_getTransactionReceipt":
		return s.getTransactionReceipt(params)

	case "eth_getTransactionByHash":
		return s.getTransactionByHash(params)

	case "eth_getBlockByNumber":
		return s.getBlockByNumber(params)

	case "eth_getBlockByHash":
		return s.getBlockByHash(params)

	case "eth_getLogs":
		return []interface{}{}, nil

	case "eth_accounts":
		return []string{}, nil

	case "web3_clientVersion":
		return "AequitasChain/v0.3.0/go", nil

	case "eth_syncing":
		return s.syncing(), nil

	case "eth_mining":
		return false, nil

	case "eth_coinbase":
		// Die Signieradresse dieses Knotens. Sie ist oeffentlich -- sie steht
		// im Validator-Register und unter jedem Block, den er erzeugt. Die
		// Nulladresse, die hier stand, verschweigt nichts, sie stimmt nur nicht.
		if s.dag != nil {
			if a := s.dag.SelfSigningAddress(); a != "" {
				return a, nil
			}
		}
		return "0x0000000000000000000000000000000000000000", nil

	case "net_listening":
		return true, nil

	case "net_peerCount":
		return "0x1", nil

	default:
		// Audit B13: Methode kommt vom Aufrufer -- gekuerzt und maskiert loggen
		// (keine Zeilenumbrueche/Steuerzeichen ins Log, keine Riesenzeilen).
		fmt.Printf("[RPC] Unknown method: %q\n", logKurz(method, 64))
		return nil, &RPCError{Code: -32601, Message: "Method not found"}
	}
}

// ─── HANDLERS ─────────────────────────────────────────────────────────────────

func (s *EVMRPCServer) getTransactionCount(params []json.RawMessage) (interface{}, *RPCError) {
	if len(params) == 0 {
		return "0x0", nil
	}
	var addr string
	if err := json.Unmarshal(params[0], &addr); err != nil {
		return nil, &RPCError{Code: -32602, Message: "invalid params"}
	}
	addr = strings.ToLower(addr)

	shard := s.nonceShardFor(addr)
	// Kennt die Nonce-Shard dieses Knotens die Adresse schon, ist sie nie
	// kleiner als evm_nonces: in die Tabelle schreiben nur ReserveNonce (das
	// die Shard unter derselben Sperre fortschreibt) und der Nachtrag (mit
	// Werten aus genau diesen Reservierungen). Die Datenbank wird dann nicht
	// gefragt. Gemessen am 01.10.2026 (C1-Pruefstand, Goroutine-
	// Schnappschuss): 943 Goroutinen warteten hier auf eine
	// Datenbankverbindung -- fuer eine Zahl, die schon im Speicher stand.
	shard.mu.Lock()
	bekannt := shard.nonces[addr]
	shard.mu.Unlock()
	var dbNonce uint64
	if bekannt == 0 {
		// Read DB outside the lock (avoids blocking other goroutines on a DB
		// call), at most nonceDBFrist. Ist evm_nonces nicht zu lesen, ist die
		// Nonce unbekannt: Die Kette allein kann hinter den Reservierungen
		// dieses Knotens liegen.
		nonceDBAbfragen.Add(1)
		n, err := s.state.LoadNonce(addr)
		if err != nil {
			return nil, &RPCError{Code: -32603, Message: nonceUnbekannt}
		}
		dbNonce = n
	}
	// Stufe 1: die Kette fuehrt NaechsteNonce je Konto. evm_nonces fuehrt nur
	// der Knoten, der annimmt -- ein nur lesender Knoten (C2) kennt dort die
	// Nonces nicht, die C1 angenommen hat, und schickte einer Wallet, die ihn
	// ueber ihre Ausweichliste fragt, eine verbrauchte Nonce ("nonce too
	// low" bei C1). Deshalb der hoehere der beiden Werte. Ist die Zeile des
	// Kontos nicht zu lesen, ist die Untergrenze unbekannt: keine Antwort, die
	// zu klein sein kann, und nichts in die Shard (gespeicherteNonce). Das
	// gilt auch, wenn die Shard die Adresse schon kennt (bekannt > 0): Auf
	// einem Knoten, der fuer die Adresse nicht annimmt (etwa einem nur
	// lesenden), fuellt nur diese Abfrage die Shard, und ihr Wert kann hinter
	// der Kette liegen.
	k, err := s.state.naechsteNonceVonGelesen(addr)
	if err != nil {
		return nil, &RPCError{Code: -32603, Message: nonceUnbekannt}
	}
	if k > dbNonce {
		dbNonce = k
	}
	// Lock only for the map read/write — brief critical section. Must be the
	// SAME shard sendRawTransaction uses for this address, or the nonce would
	// be guarded by two different mutexes.
	shard.mu.Lock()
	if dbNonce > shard.nonces[addr] {
		shard.nonces[addr] = dbNonce
	}
	result := shard.nonces[addr]
	shard.mu.Unlock()
	return fmt.Sprintf("0x%x", result), nil
}

func (s *EVMRPCServer) getBalance(params []json.RawMessage) (interface{}, *RPCError) {
	if len(params) == 0 {
		return "0x0", nil
	}
	var addr string
	if err := json.Unmarshal(params[0], &addr); err != nil {
		return nil, &RPCError{Code: -32602, Message: "invalid params"}
	}
	addr = strings.ToLower(addr)

	balance := s.state.GetBalance(addr)
	// Convert AEQ float to wei (× 10^18)
	wei := new(big.Float).Mul(
		big.NewFloat(balance),
		new(big.Float).SetInt(weiPerAEQ),
	)
	weiInt, _ := wei.Int(nil)
	// Audit B13: kein Log je Kontostandsabfrage (Flut, Kontostaende im Log).
	return "0x" + weiInt.Text(16), nil
}

func (s *EVMRPCServer) getCode(params []json.RawMessage) (interface{}, *RPCError) {
	if len(params) == 0 {
		return "0x", nil
	}
	var addr string
	if err := json.Unmarshal(params[0], &addr); err != nil {
		return nil, &RPCError{Code: -32602, Message: "invalid params"}
	}
	addrLow := strings.ToLower(addr)

	// Try EVM StateDB first
	if s.evm != nil {
		code := s.evm.GetCode(common.HexToAddress(addr))
		if len(code) > 0 {
			return "0x" + hex.EncodeToString(code), nil
		}
	}

	// Fallback: load from PostgreSQL
	bytecode, err := s.state.LoadContract(addrLow)
	if err == nil && len(bytecode) > 0 {
		return "0x" + hex.EncodeToString(bytecode), nil
	}

	return "0x", nil
}

func (s *EVMRPCServer) ethCall(params []json.RawMessage) (interface{}, *RPCError) {
	if len(params) == 0 || s.evm == nil {
		return "0x", nil
	}

	var callObj map[string]string
	if err := json.Unmarshal(params[0], &callObj); err != nil {
		return "0x", nil
	}

	from := common.HexToAddress(callObj["from"])
	to := common.HexToAddress(callObj["to"])
	toStr := adresseKlein(to)
	data, _ := hex.DecodeString(strings.TrimPrefix(callObj["data"], "0x"))

	if evmRPCVerboseLog() {
		fmt.Printf("[RPC] eth_call to=%s data=%x\n", toStr, data[:min4(len(data), 4)])
	}

	// Intercept isHuman(address) calls (selector 0xf72c436f — keccak256(
	// "isHuman(address)")[:4]) to V7. Read from Go state directly instead of
	// going through the EVM, for the same reason as the balanceOf intercept
	// below: it's the authoritative source and avoids a full EVM invocation
	// for a simple lookup.
	//
	// FIX (2026-07-06): this used to check for 0x2f543389, which is not the
	// selector for isHuman(address) at all (verified against keccak256) —
	// that typo meant this intercept never actually matched a real
	// isHuman(address) call, silently falling through to the EVM path below
	// for every one of them. Investigated as part of the G5 lazy-loading
	// verification after a live eth_call for isHuman appeared to revert;
	// the EVM path itself turned out to be correct for well-formed calldata
	// (verified directly and via TestReproMappingReadOnNeverCommittedTrie —
	// reading a never-written mapping key does not revert), so this was
	// dead defensive code, not the cause of that revert (a separate,
	// malformed-calldata request) — but worth fixing since a correct
	// intercept here is faster and one less path through the EVM per call.
	if len(data) >= 4 && hex.EncodeToString(data[:4]) == "f72c436f" &&
		toStr == strings.ToLower(V7_CONTRACT_ADDR) {
		if len(data) >= 36 {
			addrHex := "0x" + hex.EncodeToString(data[16:36])
			isHuman := s.state.IsHuman(addrHex)
			result := make([]byte, 32) // ABI-encode bool: 32 bytes, 0 or 1
			if isHuman {
				result[31] = 1
			}
			return "0x" + hex.EncodeToString(result), nil
		}
	}

	// Intercept balanceOf(address) calls (selector 0x70a08231) to the V7
	// contract — MetaMask Mobile uses this ERC-20 call to display token
	// balances, but AEQ is now a native currency so the contract returns 0.
	// We redirect these to the real native balance so Mobile shows the
	// correct amount, matching what eth_getBalance returns.
	if len(data) >= 4 && hex.EncodeToString(data[:4]) == "70a08231" &&
		toStr == strings.ToLower(V7_CONTRACT_ADDR) {
		// ABI-decode the address argument (bytes 4..36, left-padded to 32 bytes)
		if len(data) >= 36 {
			addrBytes := data[16:36] // last 20 bytes of the 32-byte padded argument
			addrHex := "0x" + hex.EncodeToString(addrBytes)
			balance := s.state.GetBalance(addrHex)
			wei := new(big.Float).Mul(
				big.NewFloat(balance),
				new(big.Float).SetInt(weiPerAEQ),
			)
			weiInt, _ := wei.Int(nil)
			// ABI-encode as uint256 (32 bytes, big-endian)
			result := make([]byte, 32)
			weiBytes := weiInt.Bytes()
			copy(result[32-len(weiBytes):], weiBytes)
			if evmRPCVerboseLog() {
				fmt.Printf("[RPC] balanceOf(%s) → native balance %.4f AEQ\n", addrHex, balance)
			}
			return "0x" + hex.EncodeToString(result), nil
		}
	}

	// totalSupply() (0x18160ddd) aus Go beantworten, wie balanceOf oben.
	// Slot 0 des Registervertrags schreibt Go nur bei einer Migration; im
	// Betrieb waere eth_call totalSupply() sonst veraltet (V7 wie V8,
	// docs/V8_ENTWURF.md Abschnitt 2). Die Zahl ist dieselbe wie
	// /api/status total_supply.
	if len(data) >= 4 && hex.EncodeToString(data[:4]) == "18160ddd" &&
		toStr == strings.ToLower(V7_CONTRACT_ADDR) {
		wei, _ := new(big.Float).Mul(big.NewFloat(s.state.TotalSupply()), new(big.Float).SetInt(weiPerAEQ)).Int(nil)
		result := make([]byte, 32)
		b := wei.Bytes()
		copy(result[32-len(b):], b)
		return "0x" + hex.EncodeToString(result), nil
	}

	// Always reload contract from DB before call to ensure fresh state
	bytecode, err := s.state.LoadContract(toStr)
	if err == nil && len(bytecode) > 0 {
		s.evm.SetCode(to, bytecode)
		s.evm.LoadContractStorage(to)
	}

	result, callErr := s.evm.CallContract(from, to, data, big.NewInt(0), false)
	if callErr != nil {
		fmt.Printf("[RPC] eth_call error: %v\n", callErr)
		return nil, &RPCError{Code: -32603, Message: "execution reverted: " + callErr.Error()}
	}

	return "0x" + hex.EncodeToString(result), nil
}

// buendelGruppen teilt die Posten eines Buendels in Gruppen, die nacheinander
// laufen. Ohne Nonce-Reihenfolge (nachAbsender=false) ist jeder Posten seine
// eigene Gruppe -- alles nebenlaeufig, wie bisher. Mit Stufe 1.0 bilden alle
// dekodierten Ueberweisungen eines Absenders eine Gruppe, nach Nonce sortiert
// (stabil: gleiche Nonces behalten die Reihenfolge der Anfrage).
func buendelGruppen(n int, pre []*precomputedSendTx, nachAbsender bool) [][]int {
	gruppen := make([][]int, 0, n)
	jeAbsender := map[string]int{}
	for i := 0; i < n; i++ {
		p := pre[i]
		if !nachAbsender || p == nil || p.err != nil || p.tx == nil || p.sender == "" {
			gruppen = append(gruppen, []int{i})
			continue
		}
		if g, ok := jeAbsender[p.sender]; ok {
			gruppen[g] = append(gruppen[g], i)
			continue
		}
		jeAbsender[p.sender] = len(gruppen)
		gruppen = append(gruppen, []int{i})
	}
	for _, g := range gruppen {
		if len(g) > 1 {
			sort.SliceStable(g, func(a, b int) bool { return pre[g[a]].tx.Nonce() < pre[g[b]].tx.Nonce() })
		}
	}
	return gruppen
}

// precomputedSendTx carries an eth_sendRawTransaction batch item's decode +
// sender-recovery result, computed ahead of time (in parallel, across the
// whole batch — see handleRPC's batch branch) so sendRawTransaction's serial
// dispatch loop doesn't redo the most CPU-expensive step per tx. rawHex is
// set by the pre-pass before the worker pool fills in the rest; a nil
// *precomputedSendTx (the non-batch, single-request path) means "not
// precomputed, decode inline" — sendRawTransaction handles both.
type precomputedSendTx struct {
	rawHex    string
	tx        *types.Transaction
	sender    string
	senderErr bool // true if err came from sender recovery (-32603), not decode (-32602)
	err       error

	// nonceReserved is set by handleRPC's batch pre-pass when this
	// transaction's nonce was already reserved as part of a consecutive run
	// (see nonce_batch_reserve.go). sendRawTransaction then skips its own
	// reservation, which is 26% of a transfer's time.
	nonceReserved bool

	// untergrenzeUnbekannt setzt derselbe Vorlauf, wenn er die Untergrenze
	// der Nonce dieses Absenders nicht lesen konnte (gespeicherteNonce, siehe
	// nonceUnbekannt). sendRawTransaction antwortet dann an der Stelle der
	// Reservierung wiederholbar, ohne selbst noch einmal zu lesen.
	untergrenzeUnbekannt bool

	// geparst: Umschlag (id, method, params) und rawHex stammen aus dem
	// Vorab-Durchlauf und entsprechen genau dem, was handleSingle bzw.
	// sendRawTransaction selbst aus demselben Text lesen wuerden.
	geparst bool
	id      interface{}
	method  string
	params  []json.RawMessage
}

// nonceUnbekannt: die Antwort, wenn die Untergrenze der Nonce (evm_nonces und
// NaechsteNonce der Kette) nicht zu lesen ist (gespeicherteNonce). Die
// Nonce-Shard behaelt dann keinen Wert; die naechste Anfrage liest neu.
const nonceUnbekannt = "nonce unknown: account state not readable, retry later"

// untergrenzeVorLesen: Kennt die Shard addr noch nicht (Wert 0), die
// Untergrenze lesen (gespeicherteNonce) -- OHNE die Sperre der Shard. Die
// Sperre teilt sich addr mit allen Absendern derselben Shard; las die
// Reservierung unter ihr, wartete bei vollem Pool jeder von ihnen mit (OFFEN
// Nr. 104). Der Aufrufer nimmt danach die Sperre und hebt den Wert der Shard
// mit uebernimmUntergrenze an, nie ab: Reservierte inzwischen eine andere
// Anfrage, steht dort schon mehr. Kennt die Shard addr, wird nichts gelesen
// (n = 0). ok = false: nicht zu lesen.
func (s *EVMRPCServer) untergrenzeVorLesen(shard *nonceShard, addr string) (n uint64, ok bool) {
	shard.mu.Lock()
	bekannt := shard.nonces[addr] != 0
	shard.mu.Unlock()
	if bekannt {
		return 0, true
	}
	n, err := s.state.gespeicherteNonce(addr)
	if err != nil {
		return 0, false
	}
	return n, true
}

// uebernimmUntergrenze hebt den Wert der Shard fuer addr auf n an, wenn er
// kleiner ist. shard.mu gehalten.
func uebernimmUntergrenze(shard *nonceShard, addr string, n uint64) {
	if n > shard.nonces[addr] {
		shard.nonces[addr] = n
	}
}

// reserveNoncePerItem is the original one-transaction-at-a-time nonce check
// and reservation, unchanged in behaviour and still the path for anything the
// batch pre-pass did not cover: single-transaction requests, non-consecutive
// nonces, a second sender's remainder, or a range reservation that failed.
//
// The shard lock is held across the comparison and the swap.
// P0-AUDIT: an earlier two-lock version had a TOCTOU race where two goroutines
// for the same sender could both read nonce=0, both load 0 from the database
// outside the lock, and both reserve it. Die Untergrenze beim ersten Kontakt
// liest die Reservierung heute auch ausserhalb der Sperre
// (untergrenzeVorLesen, OFFEN Nr. 104), verglichen und reserviert wird aber
// unter der Sperre gegen den Wert der Shard, nachdem das Gelesene ihn nur
// angehoben hat. Lasen zwei Anfragen beide 0, reserviert nur die erste die 0;
// die zweite findet unter der Sperre schon 1 und antwortet "nonce too low".
func (s *EVMRPCServer) reserveNoncePerItem(tx *types.Transaction, senderAddr string) *RPCError {
	nonceStart := time.Now()
	defer func() { noteRPCNonce(time.Since(nonceStart)) }()
	nonceLock := s.nonceShardFor(senderAddr)

	// Populate from DB on first sight to recover correct nonce after restart.
	// Die Kette ist die Untergrenze: ging ein Nachtrag (nonce_nachtrag.go)
	// bei einem Absturz verloren, kennt NaechsteNonce den richtigen Wert. Ist
	// sie nicht zu lesen, bleibt die Shard leer, und die Anfrage scheitert
	// wiederholbar (nonceUnbekannt).
	gelesen, ok := s.untergrenzeVorLesen(nonceLock, senderAddr)
	if !ok {
		return &RPCError{Code: -32603, Message: nonceUnbekannt}
	}
	nonceLock.mu.Lock()
	uebernimmUntergrenze(nonceLock, senderAddr, gelesen)
	storedNonce := nonceLock.nonces[senderAddr]
	txNonce := tx.Nonce()
	if txNonce < storedNonce {
		nonceLock.mu.Unlock()
		return &RPCError{Code: -32603, Message: fmt.Sprintf("nonce too low: tx=%d expected=%d", txNonce, storedNonce)}
	}
	if txNonce > storedNonce {
		nonceLock.mu.Unlock()
		return &RPCError{Code: -32603, Message: fmt.Sprintf("nonce too high: tx=%d expected=%d", txNonce, storedNonce)}
	}
	// Reserve nonce immediately — prevents replay even if two identical
	// requests arrive concurrently.
	nextNonce := storedNonce + 1
	// Einfache signierte Ueberweisung unter Stufe 1: reserviert ist sie mit
	// dem Wert im Speicher (unter dieser Sperre), evm_nonces zieht im
	// Hintergrund nach. Den Schutz gegen Wiederholung traegt die Kette --
	// siehe nonce_nachtrag.go.
	einfach := tx.To() != nil && len(tx.Data()) == 0 && tx.Value().Sign() > 0
	if nonceOhneUmlauf(einfach, nowUnix()) {
		s.state.merkeNonceNachtrag(senderAddr, nextNonce)
		nonceSchnellReserviert.Add(1)
		nonceLock.nonces[senderAddr] = nextNonce
		nonceLock.mu.Unlock()
		return nil
	}
	// Unter der Sperre, hoechstens nonceDBFrist (ReserveNonce).
	reserved, err := s.state.ReserveNonce(senderAddr, storedNonce, nextNonce)
	if err != nil {
		nonceLock.mu.Unlock()
		return &RPCError{Code: -32603, Message: "nonce reservation failed: " + err.Error()}
	}
	if !reserved {
		// Der Wert der Shard galt nicht. Neu lesen, ohne die Sperre; danach
		// gilt das Gelesene nur, wenn die Shard noch den alten Wert haelt --
		// hat inzwischen eine andere Anfrage reserviert, ist ihr Wert neuer.
		nonceLock.mu.Unlock()
		dbNonce, err := s.state.gespeicherteNonce(senderAddr)
		nonceLock.mu.Lock()
		unveraendert := nonceLock.nonces[senderAddr] == storedNonce
		if err != nil {
			// Der richtige Wert ist unbekannt: vergessen, die naechste
			// Anfrage liest neu.
			if unveraendert {
				delete(nonceLock.nonces, senderAddr)
			}
			nonceLock.mu.Unlock()
			return &RPCError{Code: -32603, Message: nonceUnbekannt}
		}
		if unveraendert {
			nonceLock.nonces[senderAddr] = dbNonce
		}
		nonceLock.mu.Unlock()
		return &RPCError{Code: -32603, Message: fmt.Sprintf("nonce already reserved: tx=%d expected=%d", txNonce, dbNonce)}
	}
	nonceLock.nonces[senderAddr] = nextNonce
	nonceLock.mu.Unlock()
	return nil
}

// decodeAndRecoverSender does the pure, side-effect-free half of
// eth_sendRawTransaction: hex-decode, RLP/binary-unmarshal, and ecrecover
// the sender. No shared state, no locks — safe to run concurrently for
// distinct transactions, which is exactly what handleRPC's batch pre-pass
// does. Kept identical in behavior to the inline code this replaced.
func decodeAndRecoverSender(rawHex string) (tx *types.Transaction, senderAddr string, senderErr bool, err error) {
	t, err := decodeRohTransaktion(rawHex)
	if err != nil {
		return nil, "", false, err
	}

	// Stufe 1.2 (absender_cache.go): dieselbe Rohform nur einmal wiederherstellen.
	h := t.Hash()
	if a, ok := absenderSpeicher.holen(h); ok {
		return t, a, false, nil
	}

	// Recover sender
	// Begrenzt gleichzeitig (signatur_plaetze.go): secp256k1 laeuft ueber
	// cgo, GOMAXPROCS haelt es nicht auf.
	var sender common.Address
	var sErr error
	// Dieselben Regeln wie types.Sender(LatestSignerForChainID(1926)), mit
	// Rueckfall auf EIP155Signer -- nur mit schnellerer Kurvenrechnung
	// (absender_schnell.go). Eine mit der neuen ID signierte Transaktion
	// laeuft gegen deren Signer; ob sie gilt, entscheidet der Aufrufer
	// (chain_id_wechsel.go).
	mitSignaturPlatz(func() {
		sender, sErr = absenderWiederherstellen(t)
	})
	if sErr != nil {
		return nil, "", true, fmt.Errorf("Cannot recover sender: %v", sErr)
	}

	absender := adresseKlein(sender)
	absenderSpeicher.merken(h, absender)
	return t, absender, false, nil
}

// decodeRohTransaktion liest eine signierte Rohtransaktion, ohne den
// Absender wiederherzustellen (billig: nur Hex und RLP).
func decodeRohTransaktion(rawHex string) (*types.Transaction, error) {
	rawHex = strings.TrimPrefix(rawHex, "0x")

	rawBytes, hexErr := hex.DecodeString(rawHex)
	if hexErr != nil {
		return nil, fmt.Errorf("Invalid hex")
	}

	t := new(types.Transaction)
	// UnmarshalBinary handles all tx types: legacy (RLP), EIP-2930 (type 1), EIP-1559 (type 2)
	if binErr := t.UnmarshalBinary(rawBytes); binErr != nil {
		// Fallback to RLP for legacy transactions
		if err2 := rlp.DecodeBytes(rawBytes, t); err2 != nil {
			return nil, fmt.Errorf("Invalid transaction: %v", binErr)
		}
	}
	// Byte-gleich zu v1.13 (annahme_typ.go): was v1.13 nicht lesen konnte,
	// ist auch hier unlesbar -- bei der Annahme UND beim Nachspielen.
	if err := rohSidecarAlsV113(t); err != nil {
		return nil, fmt.Errorf("Invalid transaction: %v", err)
	}
	return t, nil
}

func (s *EVMRPCServer) sendRawTransaction(params []json.RawMessage, pre *precomputedSendTx) (interface{}, *RPCError) {
	sendStart := time.Now()
	defer func() { noteRPCSend(time.Since(sendStart)) }()

	// Refuse before doing any work if this node cannot currently turn
	// transactions into blocks. Accepting them anyway is what turns a node
	// that is briefly behind into one that is permanently stuck: every
	// accepted transfer grows the backlog that keeps the production gate
	// shut, which stops the backlog draining. See admission_control.go.
	//
	// -32005 is the same retryable code the rate limiter uses, so existing
	// clients already back off and retry on it.
	if reason := admissionRefusalReason(); reason != "" {
		return nil, &RPCError{Code: -32005, Message: reason}
	}
	// annahme_pause.go: VOR der Nonce-Reservierung -- sonst verbrauchte die
	// Ueberweisung ihre Nonce und scheiterte danach in TransferAtomic
	// (Sicherheitspruefung #297, zweiter Durchgang).
	if s.state != nil {
		if err := s.state.annahmePauseGrund(); err != nil {
			return nil, &RPCError{Code: -32005, Message: err.Error()}
		}
	}
	// Platz im naechsten Block belegen -- oder "gleich nochmal". Nach der
	// Pruefung oben, damit eine aus anderem Grund abgelehnte Anfrage keinen
	// Platz belegt (rueckstau_grenze.go).
	if reason := rueckstauPlatzNehmen(); reason != "" {
		return nil, &RPCError{Code: -32005, Message: reason}
	}
	// NIMMT DIESER KNOTEN UEBERHAUPT AN? Siehe annahme_tor.go.
	//
	// HIER und nicht erst in TransferAtomic. Dazwischen liegt ReserveNonce,
	// und das schreibt die naechste Nonce DAUERHAFT in die evm_nonces dieses
	// Knotens. Eine Wallet, die an den nur lesenden Knoten geraet, haette
	// dort also eine Nonce verbrannt -- und weil derselbe Knoten weiter
	// eth_getTransactionCount beantwortet, bekaeme sie fortan eine Nonce
	// zurueck, die der annehmende Knoten als "nonce too high" abweist.
	// Dauerhaft, denn ein ReleaseNonce gibt es nicht.
	//
	// Eine Sperre, die den Menschen schlechter stellt als gar keine Sperre,
	// waere die schlechteste Art von Fix.
	//
	// -32005 wie oben: derselbe wiederholbare Code, auf den bestehende
	// Klienten ohnehin zurueckfallen.
	//
	// Stufe 2 (leitung_verteilt.go): ob dieser Knoten annimmt, haengt am
	// Absender -- die Pruefung folgt deshalb unten, sobald er bekannt ist, und
	// immer noch VOR jeder Nonce-Reservierung. Hier nur, wenn dieser Knoten
	// fuer gar nichts annimmt (nur_lesend).
	if s.state != nil && s.state.nurLesend.Load() {
		if err := s.state.pruefeAnnahmeTor(); err != nil {
			return nil, &RPCError{Code: -32005, Message: err.Error()}
		}
	}
	if len(params) == 0 {
		return nil, &RPCError{Code: -32602, Message: "Missing params"}
	}

	var rawHex string
	if pre != nil && pre.geparst {
		rawHex = pre.rawHex
	} else if err := json.Unmarshal(params[0], &rawHex); err != nil {
		return nil, &RPCError{Code: -32602, Message: "invalid params"}
	}

	var tx *types.Transaction
	var senderAddr string
	if pre != nil {
		// Precomputed by handleRPC's batch pre-pass (see precomputedSendTx's
		// own comment) — reuse it instead of decoding+recovering again.
		if pre.err != nil {
			if pre.senderErr {
				return nil, &RPCError{Code: -32603, Message: pre.err.Error()}
			}
			return nil, &RPCError{Code: -32602, Message: pre.err.Error()}
		}
		tx = pre.tx
		senderAddr = pre.sender
	} else {
		t, sender, senderErr, err := decodeAndRecoverSender(rawHex)
		if err != nil {
			if senderErr {
				return nil, &RPCError{Code: -32603, Message: err.Error()}
			}
			return nil, &RPCError{Code: -32602, Message: err.Error()}
		}
		tx = t
		senderAddr = sender
	}
	// Nur Typ 0, 1 und 2 (annahme_typ.go) -- vor jeder Nonce-Reservierung.
	if !annahmeTypErlaubt(tx) {
		return nil, &RPCError{Code: -32000, Message: types.ErrTxTypeNotSupported.Error()}
	}
	// Aus einem Protokoll-Topf sendet niemand -- auch nicht ueber einen
	// Vertragsaufruf (annahme_tor.go, pruefeAbsenderKeinTopf).
	if err := pruefeAbsenderKeinTopf(senderAddr); err != nil {
		return nil, &RPCError{Code: -32003, Message: err.Error()}
	}
	if s.state != nil {
		if err := s.state.pruefeAnnahmeTorFuer(senderAddr); err != nil {
			return nil, &RPCError{Code: -32005, Message: err.Error()}
		}
	}
	// Stufe 1.0 (signierte_ueberweisung.go): ab dem Vorlauf der Aktivierung
	// traegt jede Ueberweisung ihre signierte Rohform in den Block, und ihre
	// Nonce muss gegen den GEMEINSAMEN Zustand gueltig sein -- sonst wuerde
	// jeder andere Validator den naechsten Block dieses Knotens verwerfen.
	// Vor der Reservierung, damit eine abgelehnte Nonce nichts verbraucht.
	annahmeJetzt := nowUnix()
	// Chain-ID-Wechsel (chain_id_wechsel.go): eine geschuetzte Transaktion
	// nur mit der ID, die jetzt gilt -- Ueberweisungen mit 1926 nur bis zur
	// Pause vor dem Stichtag, mit der neuen ID erst ab ihm, dazwischen
	// wiederholbar abgelehnt. absenderWiederherstellen stellt beide IDs
	// wieder her; gueltig macht sie erst diese Pruefung (und beim
	// Nachspielen pruefeUeberweisungsRoh gegen die Blockzeit).
	if tx.Protected() {
		_, _, istUeberweisung := ueberweisungAusRoh(tx)
		if err := chainIDAnnahmePruefen(tx.ChainId(), istUeberweisung, annahmeJetzt); err != nil {
			if errors.Is(err, ErrAnnahmePausiert) {
				return nil, &RPCError{Code: -32005, Message: err.Error()}
			}
			return nil, &RPCError{Code: -32000, Message: strings.TrimPrefix(err.Error(), ErrChainIDFalsch.Error()+": ")}
		}
	}
	mitRoh := s.state != nil && signierteUeberweisungenAufnehmen(annahmeJetzt)
	if mitRoh {
		// Nur geschuetzte Transaktionen (EIP-155). LatestSignerForChainID
		// stellt auch den Absender alter, ungeschuetzter Transaktionen (vor
		// EIP-155) wieder her -- die Blockpruefung verlangt aber die
		// Chain-ID der Blockzeit (pruefeUeberweisungsRoh). Angenommen, haette
		// jeder andere Validator den naechsten Block dieses Knotens verworfen.
		if !tx.Protected() {
			return nil, &RPCError{Code: -32000, Message: fmt.Sprintf("transaction must be replay-protected with chain id %d (EIP-155)", chainIDWertFuer(annahmeJetzt))}
		}
		if err := s.state.pruefeAnnahmeNonce(senderAddr, tx.Nonce()); err != nil {
			return nil, &RPCError{Code: -32000, Message: err.Error()}
		}
	}
	// common.Address form, needed below for DeployContract/CallContract —
	// round-tripping through the lowercased hex is exact (common.HexToAddress
	// is case-insensitive), same value types.Sender originally returned.
	sender := common.HexToAddress(senderAddr)

	txHash := tx.Hash().Hex() // already has 0x prefix

	// Gated: two unbuffered Printf per transaction is 100,000 log lines/s at
	// the 50,000 TPS target. See rpcQuietTx (evm_rpc_throughput.go) — default
	// is unchanged, and applied throughput is reported once per second either
	// way.
	if !rpcQuietTx {
		fmt.Printf("[RPC] eth_sendRawTransaction hash=%s from=%s to=%v data=%d bytes\n",
			txHash, senderAddr, tx.To(), len(tx.Data()))
	}

	// ── NONCE CHECK + RESERVATION ─────────────────────────────────────────────
	// Check tx.Nonce() against the stored per-account nonce and atomically
	// reserve it before executing. Without this, the same signed transaction
	// can be replayed repeatedly until the account balance is exhausted.
	//
	// P0-AUDIT: The previous two-lock pattern had a TOCTOU race: two goroutines
	// for the same sender could both read nonce=0 from the map (first lock),
	// both load nonce=0 from DB (DB read outside lock), and then both pass the
	// second lock's check — both reserving nonce 0 and executing the same tx.
	// Fix: hold the mutex for the entire DB-load + check + reserve sequence.
	// Derived outside the nonce section because it is needed either way, and
	// the whole section is skipped when the batch pre-pass already reserved
	// this transaction's nonce.
	toAddrForReceipt := ""
	if tx.To() != nil {
		toAddrForReceipt = adresseKlein(*tx.To())
	}

	if pre != nil && pre.nonceReserved {
		// Reserved as part of a consecutive run under the same shard lock and
		// against the same stored value this block would have checked -- see
		// nonce_batch_reserve.go. Repeating it here would be a second round
		// trip that could only fail.
		noteRPCNonce(0)
	} else if pre != nil && pre.untergrenzeUnbekannt {
		// Der Vorlauf des Buendels konnte die Untergrenze dieses Absenders
		// nicht lesen (nonce_batch_reserve.go). Wie reserveNoncePerItem bei
		// unlesbarer Kette: nichts reserviert, wiederholbar -- aber ohne je
		// Posten noch einmal bis zu kontoAnsichtFrist unter der Shard-Sperre
		// zu lesen.
		return nil, &RPCError{Code: -32603, Message: nonceUnbekannt}
	} else {
		noteBatchNonceFallback()
		if rpcErr := s.reserveNoncePerItem(tx, senderAddr); rpcErr != nil {
			return nil, rpcErr
		}
	}

	// Receipt metadata is keyed by txHash and shared across senders, so it
	// belongs under its txHash shard's lock (sh.mu) rather than a per-sender
	// lock. Taken separately and
	// briefly, after the nonce lock is released, so the two never nest.
	// Phasenuhr fuer die Metadaten-Shards -- siehe rpc_phase_stats.go:
	// unaccounted_in_send_ms stand am 06.09.2026 bei 55,55 ms, also 30 % der
	// Zeit in dieser Funktion, und keiner der benannten Posten erklaerte sie
	// (Nonce 0,016 ms, Dekodieren 0,8 ms je Ueberweisung, Signaturpruefung
	// vorberechnet). Diese Sperrabschnitte und die Quittung sind die einzigen
	// Kandidaten, die unter 1.600 gleichzeitigen Goroutinen so teuer werden
	// koennen, ohne dass sich am Code etwas aendert.
	merkeRPCVorlauf(time.Since(sendStart))
	phMetaStart := time.Now()
	sh := s.txMetaShardFor(txHash)
	sh.mu.Lock()
	sh.senders[txHash] = senderAddr
	sh.tos[txHash] = toAddrForReceipt
	// Nonce und Betrag mitschreiben. Beide lagen hier immer vor und wurden nie
	// festgehalten -- siehe den Kommentar an der Ausgabestelle.
	sh.nonces[txHash] = tx.Nonce()
	sh.values[txHash] = "0x" + tx.Value().Text(16)
	sh.gasLimits[txHash] = tx.Gas()
	sh.types[txHash] = tx.Type()
	// Aufrufdaten nur bis zu einer Grenze. Gekuerzt aufzubewahren waere
	// schlimmer als gar nicht: abgeschnittene Aufrufdaten decodieren zu einem
	// ANDEREN Aufruf, und eine Wallet zeigte dann etwas an, das nie passiert
	// ist. Ueber der Grenze bleibt es bei "0x", also bei "unbekannt".
	if d := tx.Data(); len(d) > 0 && len(d) <= txInputMaxBytes {
		sh.inputs[txHash] = "0x" + hex.EncodeToString(d)
	}
	sh.mu.Unlock()
	merkeRPCMeta(time.Since(phMetaStart))

	// ── SIMPLE AEQ TRANSFER (native value transfer, no calldata) ─────────────
	if tx.To() != nil && len(tx.Data()) == 0 && tx.Value().Sign() > 0 {
		phBetragStart := time.Now()
		toAddr := adresseKlein(*tx.To())
		decimals := new(big.Float).SetInt(weiPerAEQ)
		valueFloat, _ := new(big.Float).Quo(new(big.Float).SetInt(tx.Value()), decimals).Float64()
		merkeRPCBetrag(time.Since(phBetragStart))

		// FIX P0-RACE: Set txStatus=true and persist receipt BEFORE calling
		// Transfer(). MetaMask polls getTransactionReceipt immediately after
		// receiving txHash. Without this, the window while Transfer() executes
		// (DB write, ~10-100ms) returned null receipts → MetaMask showed
		// "Senden fehlgeschlagen" even for successful transfers.
		// Der zweite Sperrabschnitt auf demselben Shard -- und der letzte
		// unvermessene Posten dieser Funktion.
		//
		// Nach Vorlauf (6,5 ms), META (0,05), Quittung (0,17) und Spiegel
		// (0,28) blieben 46,1 von 192,7 ms unerklaert. Uebrig ist genau
		// dieser Block: ein zweites Lock auf dem Metadaten-Shard plus
		// sh.note(), das bei vollem Ring zehn Map-Eintraege loescht -- alles
		// unter der Sperre, und unter 1.600 gleichzeitigen Goroutinen ist
		// gerade das die Groesse, die kippen kann.
		phStatusStart := time.Now()
		sh := s.txMetaShardFor(txHash)
		sh.mu.Lock()
		sh.status[txHash] = true
		sh.note(txHash)
		sh.mu.Unlock()
		merkeRPCStatus(time.Since(phStatusStart))
		// Keine persistente Erfolgs-Quittung mehr fuer eine einfache
		// Ueberweisung: sie steht gleich im Block, und quittungAusBlock
		// liest sie nach einem Neustart von dort (siehe dort). Das spart
		// zwei Postgres-Zeilenoperationen je Ueberweisung -- die Tabelle,
		// die am 14.09.2026 mit 13 Millionen Zeilen den Knoten lahmlegte.
		phQuittungStart := time.Now()
		merkeRPCQuittung(time.Since(phQuittungStart))

		// FIX (atomic outbox): TransferAtomic commits the state mutation and
		// the pending_tx outbox insert as a single DB transaction — either
		// both happen or neither does (see runAtomicWithOutbox), instead of
		// the old Transfer()-then-SavePendingTx() sequence where the outbox
		// write could fail independently after the transfer had already
		// committed, permanently hiding it from every other node.
		pendingTxTemplate := Transaction{Type: "transfer", Wallet: senderAddr, To: toAddr, Amount: valueFloat, TxHash: txHash}
		if mitRoh {
			pendingTxTemplate.Roh = rawHex
		}
		_, _, err := s.state.TransferAtomic(senderAddr, toAddr, valueFloat, pendingTxTemplate)
		if err != nil {
			// Transfer failed — mark receipt as failed so MetaMask shows correct status.
			sh := s.txMetaShardFor(txHash)
			sh.mu.Lock()
			sh.status[txHash] = false
			sh.note(txHash)
			sh.mu.Unlock()
			s.state.SaveTxReceipt(txHash, senderAddr, toAddr, "0x0", "")
			if istWiederholbareAnnahmeAblehnung(err) {
				return nil, &RPCError{Code: -32005, Message: err.Error()}
			}
			return nil, &RPCError{Code: -32603, Message: failedTransferText(senderAddr, err)}
		}
		// Letzter unvermessener Aufruf dieser Funktion. Er gilt als billig
		// ("markiert nur den Spiegel, ein Arbeiter leert ihn"), und genau
		// diese Annahme hat rpc_phase_stats.go von Anfang an ungeprueft
		// uebernommen. Nach META (0,05 ms) und Quittung (0,29 ms) blieben
		// 59 ms unerklaert -- liegen sie nicht hier, liegen sie ausserhalb
		// dieser Funktion, und auch das waere eine Antwort.
		phSpiegelStart := time.Now()
		s.state.SyncBalancesToEVM(V7_CONTRACT_ADDR, senderAddr, toAddr)
		merkeRPCSpiegel(time.Since(phSpiegelStart))
		// Counted before it is (optionally) printed: the count is what the
		// throughput report is built from, and it must stay accurate whether
		// or not the per-transaction line is suppressed.
		recordAppliedTransfer()
		if !rpcQuietTx {
			fmt.Printf("[RPC] ✓ Transfer %.4f AEQ: %s → %s\n", valueFloat, senderAddr, toAddr)
		}
		return txHash, nil
	}

	// ── EVM TOKEN TRANSFER INTERCEPTION (AEQ V7, selector a9059cbb) ──────────
	// Route transfer(address,uint256) calls to the V7 contract through Go state
	// so both ledgers stay in sync (Go state is authoritative for balances).
	if tx.To() != nil && len(tx.Data()) >= 68 &&
		adresseKlein(*tx.To()) == strings.ToLower(V7_CONTRACT_ADDR) &&
		hex.EncodeToString(tx.Data()[:4]) == "a9059cbb" {
		toBytes := tx.Data()[16:36]
		toAddr := adresseKlein(common.BytesToAddress(toBytes))
		amountBig := new(big.Int).SetBytes(tx.Data()[36:68])
		decimals := new(big.Float).SetInt(weiPerAEQ)
		amountFloat, _ := new(big.Float).Quo(new(big.Float).SetInt(amountBig), decimals).Float64()

		// FIX P0-RACE: Set txStatus=true and persist receipt BEFORE calling
		// TransferWithV7Fee. Same race window as the native transfer path — MetaMask
		// polls getTransactionReceipt immediately after receiving txHash; without this
		// the window while TransferWithV7Fee executes returned null receipts.
		sh := s.txMetaShardFor(txHash)
		sh.mu.Lock()
		sh.status[txHash] = true
		sh.note(txHash)
		sh.mu.Unlock()
		// Wie oben: die Erfolgs-Quittung kommt aus dem Block.

		// E2-FIX: TransferWithV7Fee returns the exact net amount credited to the
		// recipient (computed inside the lock), eliminating the TOCTOU race where
		// preRecipientBalance/postRecipientBalance were read outside the lock and
		// concurrent transfers to the same recipient could produce wrong netAmt.
		// FIX (atomic outbox): TransferWithV7FeeAtomic commits the state
		// mutation and the pending_tx outbox insert as a single DB
		// transaction — see TransferAtomic's comment.
		pendingTxV7Template := Transaction{Type: "transfer", Wallet: senderAddr, To: toAddr, TxHash: txHash}
		if mitRoh {
			pendingTxV7Template.Roh = rawHex
		}
		_, _, _, err := s.state.TransferWithV7FeeAtomic(senderAddr, toAddr, amountFloat, pendingTxV7Template)
		if err != nil {
			// Mark as failed
			sh := s.txMetaShardFor(txHash)
			sh.mu.Lock()
			sh.status[txHash] = false
			sh.note(txHash)
			sh.mu.Unlock()
			s.state.SaveTxReceipt(txHash, senderAddr, toAddr, "0x0", "")
			if istWiederholbareAnnahmeAblehnung(err) {
				return nil, &RPCError{Code: -32005, Message: err.Error()}
			}
			return nil, &RPCError{Code: -32603, Message: failedTransferText(senderAddr, err)}
		}
		s.state.SyncBalancesToEVM(V7_CONTRACT_ADDR, senderAddr, toAddr)
		fmt.Printf("[RPC] ✓ Token transfer %.4f AEQ (with V7 fee): %s → %s\n", amountFloat, senderAddr, toAddr)
		return txHash, nil
	}

	// ── CONTRACT DEPLOYMENT ──────────────────────────────────────────────────
	// Restricted to RELAYER_ADDRESS or the node's own signing key address.
	// Open deployment allows arbitrary bytecode execution and DB writes with
	// no balance check — a trivial CPU/DB DoS vector.
	if tx.To() == nil && len(tx.Data()) > 0 && s.evm != nil {
		allowedDeployer := relayerAddressFromEnv()
		if senderAddr != allowedDeployer {
			fmt.Printf("[RPC] ✗ Deploy rejected from %s (only %s may deploy)\n", senderAddr, allowedDeployer)
			// FIX (audit 2026-06-29, Brutal-Audit P2-04): nonce already
			// reserved above — without a receipt, txHash stays "pending"
			// forever from the wallet's point of view. See the matching fix
			// a little further down in this function (the !isV7 branch) for
			// the full explanation; same pattern here.
			s.state.SaveTxReceipt(txHash, senderAddr, toAddrForReceipt, "0x0", "")
			return nil, &RPCError{Code: -32603, Message: "contract deployment restricted to authorized address"}
		}

		fmt.Printf("[EVM] Deploying contract from %s, bytecode=%d bytes\n", senderAddr, len(tx.Data()))

		contractAddr, _, deployErr := s.evm.DeployContract(sender, tx.Data(), tx.Value())
		if deployErr != nil {
			fmt.Printf("[RPC] ✗ Deploy failed: %v\n", deployErr)
			// FIX (audit 2026-06-29, Brutal-Audit P2-04): same receipt gap.
			s.state.SaveTxReceipt(txHash, senderAddr, toAddrForReceipt, "0x0", "")
			return nil, &RPCError{Code: -32603, Message: "Deploy failed: " + deployErr.Error()}
		}

		contractAddrStr := adresseKlein(contractAddr)
		sh := s.txMetaShardFor(txHash)
		sh.mu.Lock()
		sh.deployed[txHash] = contractAddrStr
		sh.status[txHash] = true
		sh.note(txHash)
		sh.mu.Unlock()
		// FIX 7: Persist receipt so post-restart MetaMask gets correct status for deployment.
		// FIX: contractAddrStr is now persisted too (see SaveTxReceipt) — it used
		// to be dropped here, so getTransactionReceipt's DB fallback after a
		// restart returned contractAddress: null for every old deployment TX.
		s.state.SaveTxReceipt(txHash, senderAddr, toAddrForReceipt, "0x1", contractAddrStr)
		fmt.Printf("[RPC] ✓ Contract deployed: %s tx=%s\n", contractAddrStr, txHash)
		return txHash, nil
	}

	// ── CONTRACT CALL ────────────────────────────────────────────────────────
	// Only allow calls to known, Go-state-integrated selectors to prevent
	// Go/EVM ledger divergence. Unknown selectors could change EVM state
	// without updating Go-state (PostgreSQL), creating permanent inconsistency.
	// FIX (G9, beta-launch audit 2026-07-05): this check now lives in
	// checkPersistedCallAllowed (evm_engine.go), shared with CallContract's
	// own defense-in-depth copy of the same check — see that function's
	// comment for why. Preserves this function's own receipt-writing
	// behavior (SaveTxReceipt on every reject path) around the shared
	// decision.
	if tx.To() != nil && len(tx.Data()) >= 4 {
		if err := checkPersistedCallAllowed(*tx.To(), tx.Data(), senderAddr); err != nil {
			// FIX (audit 2026-06-29, Brutal-Audit P2-04): the nonce was already
			// reserved above before this gate runs. Returning bare without ever
			// calling SaveTxReceipt left txHash permanently receipt-less even
			// though its nonce slot was consumed — getTransactionReceipt(txHash)
			// returns null forever, which MetaMask renders as "still pending"
			// rather than failed, instead of resolving one way or the other.
			// Persist a failed (0x0) receipt so the wallet gets a definitive answer.
			s.state.SaveTxReceipt(txHash, senderAddr, toAddrForReceipt, "0x0", "")
			return nil, &RPCError{Code: -32603, Message: err.Error()}
		}
	}
	if tx.To() != nil && len(tx.Data()) > 0 && s.evm != nil {
		toAddr := *tx.To()
		toStr := adresseKlein(toAddr)

		// Reload contract from DB
		bytecode, dbErr := s.state.LoadContract(toStr)
		if dbErr == nil && len(bytecode) > 0 {
			s.evm.SetCode(toAddr, bytecode)
			s.evm.LoadContractStorage(toAddr)
		}

		// Erfolgsquittung erst NACH der Ausfuehrung (Audit 2026-10-21).
		// Vorher stand hier eine vorweggenommene "0x1"-Quittung (BRUTAL-P2-05)
		// -- fuer MetaMask, damit es nach dem txHash sofort eine Quittung
		// findet. Den txHash bekommt die Wallet aber erst, wenn diese Funktion
		// zurueckkehrt, also nach der Ausfuehrung: die fruehe Quittung half
		// niemandem. Sie schadete nur: stuerzte der Knoten dazwischen ab, stand
		// dauerhaft "erfolgreich" in der Datenbank fuer einen Aufruf, der nie
		// lief, und eine gleichzeitige Abfrage sah den Erfolg, bevor es ihn
		// gab. Jetzt: ein Absturz dazwischen hinterlaesst keine Quittung
		// (ehrlich: unbekannt), nie eine falsche. Der Fehlerfall schreibt
		// weiter dauerhaft "0x0".

		// persist=true: this is the actual execution of a real, signed
		// transaction submitted via sendRawTransaction — the one place where a
		// state change should genuinely be written to PostgreSQL.
		result, callErr := s.evm.CallContract(sender, toAddr, tx.Data(), tx.Value(), true)
		// Nonce was already reserved atomically at the top of eth_sendRawTransaction.
		// Do NOT increment here — that would double-count, skipping every other nonce.

		if callErr != nil {
			fmt.Printf("[RPC] ✗ Contract call failed: %v\n", callErr)
			sh := s.txMetaShardFor(txHash)
			sh.mu.Lock()
			sh.status[txHash] = false
			sh.note(txHash)
			sh.errMsg[txHash] = callErr.Error()
			sh.mu.Unlock()
			s.state.SaveTxReceipt(txHash, senderAddr, toAddrForReceipt, "0x0", "")
			return nil, &RPCError{Code: -32603, Message: "execution reverted: " + callErr.Error()}
		}

		fmt.Printf("[RPC] ✓ Contract call result: %x\n", result)
		s.evm.PersistContractStorage(toAddr)
		sh := s.txMetaShardFor(txHash)
		sh.mu.Lock()
		sh.status[txHash] = true
		sh.note(txHash)
		sh.mu.Unlock()
		s.state.SaveTxReceipt(txHash, senderAddr, toAddrForReceipt, "0x1", "")
		return txHash, nil
	}

	// FIX (audit 2026-06-29, Brutal-Audit P2-04): reachable for a legitimate
	// but unusual raw tx shape — zero value, empty data, to != nil (a pure
	// nonce-advancing no-op), or to == nil with empty data — that none of
	// the transfer/deploy/call branches above match. The nonce was already
	// reserved at the top of this function; without this, txHash would have
	// no receipt at all despite consuming a nonce slot, same "stuck
	// pending forever" gap as the other reject paths fixed above. Trivially
	// succeeds since there's nothing to execute.
	s.state.SaveTxReceipt(txHash, senderAddr, toAddrForReceipt, "0x1", "")
	return txHash, nil
}

func (s *EVMRPCServer) getTransactionReceipt(params []json.RawMessage) (interface{}, *RPCError) {
	if len(params) == 0 {
		return nil, nil
	}
	var txHash string
	if err := json.Unmarshal(params[0], &txHash); err != nil {
		return nil, &RPCError{Code: -32602, Message: "invalid params"}
	}
	txHash = strings.ToLower(txHash)

	sh := s.txMetaShardFor(txHash)
	sh.mu.Lock()
	_, knownStatus := sh.status[txHash]
	_, knownDeploy := sh.deployed[txHash]
	inMemory := knownStatus || knownDeploy
	var contractAddr interface{} = nil
	if addr, ok := sh.deployed[txHash]; ok {
		contractAddr = addr
	}
	status := "0x1"
	if succeeded, ok := sh.status[txHash]; ok && !succeeded {
		status = "0x0"
	}
	fromAddr := sh.senders[txHash]
	toAddrMem := sh.tos[txHash]
	typRoh, typBekannt := sh.types[txHash]
	sh.mu.Unlock()

	// If not in memory (node restarted), fall back to DB-persisted receipt.
	// This prevents MetaMask from showing successful transactions as "failed"
	// after a node restart clears the in-memory maps.
	if !inMemory {
		if dbFrom, dbTo, dbStatus, dbContract, found := s.state.GetTxReceipt(txHash); found {
			fromAddr = dbFrom
			toAddrMem = dbTo
			status = dbStatus
			if dbContract != "" {
				contractAddr = dbContract
			}
			inMemory = true // treat DB hit same as memory hit
		}
	}
	if !inMemory {
		if bFrom, bTo, ok := s.quittungAusBlock(txHash); ok {
			fromAddr, toAddrMem, status, inMemory = bFrom, bTo, "0x1", true
		}
	}
	if !inMemory {
		return nil, nil
	}
	if fromAddr == "" {
		fromAddr = "0x0000000000000000000000000000000000000000"
	}
	toField := interface{}(nil)
	if toAddrMem != "" && contractAddr == nil {
		toField = toAddrMem
	}
	// Fehlt der Eintrag (Neustart, Verdraengung), bleibt es beim alten
	// Platzhalter -- dieselbe Linie wie bei nonce: ein alter Wert ist
	// schlecht, ein erfundener waere schlechter.
	typField := "0x2"
	if typBekannt {
		typField = fmt.Sprintf("0x%x", typRoh)
	}

	// The block this transaction was ACTUALLY included in.
	//
	// FIX (2026-07-26, reported from a live wallet): this used to report
	// dag.LatestBlock() — the current chain head — as the transaction's
	// block, so the answer changed on every call (measured 0x1d5102, then
	// 0x1d511a seconds later). A wallet computes confirmations as
	// head - receipt.blockNumber, which under that behaviour is permanently
	// zero, so MetaMask eventually gave up and showed a 150 AEQ transfer that
	// had landed correctly in block #1918326 as "Senden fehlgeschlagen".
	// See tx_block_index.go.
	txHeight, txBlockHash, txIndex, indexed := s.state.LookupTxBlock(txHash)
	height := uint64(0)
	blockHash := "0x" + strings.Repeat("0", 63) + "1"
	logIndex := 0
	if indexed {
		height = uint64(txHeight)
		// Der nach aussen sichtbare Block dieser Hoehe, nicht zwingend der
		// enthaltende Geschwisterblock -- siehe evm_rpc_hoehe.go.
		blockHash = "0x" + s.kanonischerBlockHash(txHeight, txBlockHash)
		logIndex = txIndex
	} else if block := s.dag.LatestBlock(); block != nil {
		// Not indexed (a transaction from before this index existed): fall
		// back to the old behaviour rather than returning nothing, so historic
		// transactions still produce a receipt.
		height = uint64(block.Height)
		blockHash = "0x" + block.Hash
	}

	return map[string]interface{}{
		"transactionHash":  txHash,
		"transactionIndex": fmt.Sprintf("0x%x", logIndex),
		"blockHash":        blockHash,
		"blockNumber":      fmt.Sprintf("0x%x", height),
		"from":             fromAddr,
		"to":               toField,
		// cumulativeGasUsed ist per Definition die laufende Summe im Block,
		// fuer die erste Transaktion also gleich gasUsed. Vorher stand hier
		// fest 0x5B8D80 (6.000.000) neben einem gasUsed von 21.000 -- zwei
		// Angaben desselben Objekts, die sich widersprachen.
		"cumulativeGasUsed": fmt.Sprintf("0x%x", uint64(logIndex+1)*gasProTx),
		// gasUsed ist NICHT gemessen: die EVM gibt kein verbrauchtes Gas
		// zurueck. Fuer eine einfache Ueberweisung sind 21.000 exakt richtig,
		// fuer einen Vertragsaufruf zu wenig. Da die Kette gebuehrenfrei ist,
		// bleibt das Produkt aus Gas und Preis in jedem Fall null, es wird
		// also niemandem ein falscher Betrag angezeigt.
		"gasUsed":         fmt.Sprintf("0x%x", gasProTx),
		"contractAddress": contractAddr,
		// Die EVM sammelt keine Events ein, eth_getLogs gibt ebenfalls immer
		// leer zurueck. Eine konsistente Luecke, keine Falschangabe.
		"logs":      []interface{}{},
		"logsBloom": "0x" + strings.Repeat("0", 512),
		"status":    status,
		// effectiveGasPrice FEHLTE, obwohl type 0x2 behauptet wurde. Eine
		// Wallet rechnet die Gebuehr als gasUsed * effectiveGasPrice; ohne den
		// Faktor steht dort undefined statt "0". Null ist hier die Wahrheit.
		"effectiveGasPrice": "0x0",
		"type":              typField,
	}, nil
}

// estimateGas beantwortet, was eine Ueberweisung wirklich kostet.
//
// Vorher stand hier die Konstante 0x5B8D80 (6.000.000) -- fuer jede Anfrage,
// auch fuer eine einfache Ueberweisung. Deren Verbrauch ist exakt gasProTx und
// muss gar nicht geschaetzt werden. Eine Wallet uebernimmt die Antwort als
// Gaslimit; 6 Millionen fuer 21.000 ist das 286-fache.
//
// Fuer einen Vertragsaufruf bleibt es beim alten Wert. Die EVM gibt kein
// verbrauchtes Gas zurueck (DeployContract und CallContract liefern nur
// (ret, err)), eine echte Schaetzung ist ohne sie nicht moeglich -- und eine
// erfundene waere schlechter als eine grosszuegige: zu niedrig geschaetzt
// scheitert der Aufruf mitten in der Ausfuehrung.
func (s *EVMRPCServer) estimateGas(params []json.RawMessage) (interface{}, *RPCError) {
	const grosszuegig = "0x5B8D80" // 6.000.000, der alte Wert
	if len(params) == 0 {
		return grosszuegig, nil
	}
	var aufruf struct {
		To    string `json:"to"`
		Data  string `json:"data"`
		Input string `json:"input"`
	}
	if err := json.Unmarshal(params[0], &aufruf); err != nil {
		return grosszuegig, nil
	}
	daten := aufruf.Data
	if daten == "" {
		daten = aufruf.Input
	}
	daten = strings.TrimPrefix(strings.TrimSpace(daten), "0x")
	// Ohne Aufrufdaten und mit einem Empfaenger ist es eine reine
	// Ueberweisung, und deren Verbrauch ist keine Schaetzung, sondern eine
	// Festgroesse.
	if daten == "" && strings.TrimSpace(aufruf.To) != "" {
		return fmt.Sprintf("0x%x", gasProTx), nil
	}
	return grosszuegig, nil
}

// feeHistory nennt den Bereich, auf den sich die Zahlen beziehen.
//
// oldestBlock stand fest auf "0x0" -- egal welcher Bereich angefragt wurde.
// Wer daraus eine Gebuehrenkurve baut, bezieht sie auf Block 0 statt auf die
// Gegenwart. Die Gebuehren selbst bleiben null: diese Kette erhebt keine, das
// ist keine Platzhalterangabe. Aber die Blocknummer ist eine Tatsache, und
// eine falsche Tatsache neben richtigen Nullen faellt niemandem auf.
func (s *EVMRPCServer) feeHistory(params []json.RawMessage) (interface{}, *RPCError) {
	anzahl := uint64(1)
	if len(params) > 0 {
		var roh string
		if err := json.Unmarshal(params[0], &roh); err == nil {
			// Ohne hexutil: die Zahl kommt als "0x..." oder als blanke
			// Dezimalzahl, beides kommt in freier Wildbahn vor.
			if n, err := strconv.ParseUint(strings.TrimPrefix(roh, "0x"), 16, 64); err == nil && n > 0 {
				anzahl = n
			}
		} else {
			var n uint64
			if err := json.Unmarshal(params[0], &n); err == nil && n > 0 {
				anzahl = n
			}
		}
	}
	if anzahl > 1024 {
		anzahl = 1024 // dieselbe Obergrenze, die go-ethereum zieht
	}

	hoechste := uint64(0)
	if s.dag != nil {
		if b := s.dag.LatestBlock(); b != nil && b.Height > 0 {
			hoechste = uint64(b.Height)
		}
	}
	aeltester := uint64(0)
	if hoechste+1 > anzahl {
		aeltester = hoechste + 1 - anzahl
	}
	// baseFeePerGas traegt laut Spezifikation EINEN Eintrag mehr als die
	// anderen Reihen: den Wert fuer den naechsten, noch nicht erzeugten Block.
	basis := make([]string, 0, anzahl+1)
	for i := uint64(0); i <= anzahl; i++ {
		basis = append(basis, "0x0")
	}
	anteil := make([]float64, 0, anzahl)
	lohn := make([][]string, 0, anzahl)
	for i := uint64(0); i < anzahl; i++ {
		anteil = append(anteil, 0)
		lohn = append(lohn, []string{"0x0"})
	}
	return map[string]interface{}{
		"oldestBlock":   fmt.Sprintf("0x%x", aeltester),
		"baseFeePerGas": basis,
		"gasUsedRatio":  anteil,
		"reward":        lohn,
	}, nil
}

func (s *EVMRPCServer) getTransactionByHash(params []json.RawMessage) (interface{}, *RPCError) {
	if len(params) == 0 {
		return nil, nil
	}
	var txHash string
	if err := json.Unmarshal(params[0], &txHash); err != nil {
		return nil, &RPCError{Code: -32602, Message: "invalid params"}
	}
	txHash = strings.ToLower(txHash)

	// P2-AUDIT: Return the real sender and destination stored at submission time
	// instead of always returning the zero address. MetaMask and block explorers
	// use this to display the correct from/to fields for a transaction.
	sh := s.txMetaShardFor(txHash)
	sh.mu.Lock()
	fromAddr, known := sh.senders[txHash]
	toAddr := sh.tos[txHash]
	// Unter DERSELBEN Sperre lesen wie Absender und Empfaenger. Weiter unten
	// waere die Sperre laengst freigegeben -- und ein Nebenlaeufer, der genau
	// dann verdraengt, liesse den Zugriff auf eine veraenderte Karte treffen.
	nonceRoh, nonceBekannt := sh.nonces[txHash]
	valueRoh := sh.values[txHash]
	gasRoh, gasBekannt := sh.gasLimits[txHash]
	typRoh, typBekannt := sh.types[txHash]
	inputRoh := sh.inputs[txHash]
	sh.mu.Unlock()
	// FIX: unlike getTransactionReceipt, this never fell back to the DB-persisted
	// receipt when the in-memory txSenders map didn't have the hash (i.e. after
	// a node restart) — so MetaMask/explorers would get a receipt (status
	// known via getTransactionReceipt's DB fallback) but getTransactionByHash
	// for the same hash returned null, an inconsistent pair of RPC responses
	// for one transaction.
	if !known {
		if dbFrom, dbTo, _, _, found := s.state.GetTxReceipt(txHash); found {
			fromAddr = dbFrom
			toAddr = dbTo
			known = true
		}
	}
	if !known {
		if bFrom, bTo, ok := s.quittungAusBlock(txHash); ok {
			fromAddr, toAddr, known = bFrom, bTo, true
		}
	}
	if !known {
		// Unknown txHash — return null per Ethereum spec (not a synthetic object)
		return nil, nil
	}
	var toField interface{} = nil
	if toAddr != "" {
		toField = toAddr
	}

	// FIX (Monster Audit 2026-07-12, P3): nonce/value/input below are
	// hardcoded placeholders, not "the real value happens to be zero" —
	// flagging honestly rather than leaving it unexplained. This chain has no
	// single per-account EVM-style nonce counter spanning every tx type
	// (transfers, registrations, swaps, liquidity ops each have their own
	// replay-protection scheme, e.g. ConsumeSwapNonce for swaps only); txSenders/
	// txTos/GetTxReceipt (this function's only data sources) don't track a
	// per-tx amount either. Populating these correctly needs a real
	// per-account nonce counter and persisted tx value, threaded through
	// every transaction-recording path — a genuine feature, not a one-line
	// fix, so left as an honest placeholder rather than a fabricated number.
	// FIX (2026-07-26): blockHash/blockNumber are no longer placeholders.
	// The comment above was right that this needed a real transaction-
	// recording path rather than a fabricated number — chain_tx_block_index
	// (tx_block_index.go) is that path, written by every node when it accepts
	// a block. Claiming block 1 for a transaction that landed in #1918326 is
	// what left a wallet unable to follow it, so it declared a successful
	// 150 AEQ transfer failed.
	//
	// A transaction that is known but not yet in a block reports null for
	// both fields, which is exactly what the Ethereum spec prescribes for a
	// pending transaction — and what tells a wallet to keep waiting instead
	// of concluding anything.
	var blockHashField, blockNumberField, txIndexField interface{} = nil, nil, nil
	// Chain-ID der Transaktion: die ihres Blocks (Chain-ID-Wechsel, die ID
	// haengt an der Blockzeit). Ohne Block (ausstehend) die von jetzt.
	chainIDZeit := nowUnix()
	if h, bh, idx, ok := s.state.LookupTxBlock(txHash); ok {
		// Wie in der Quittung: der sichtbare Block der Hoehe (evm_rpc_hoehe.go).
		blockHashField = "0x" + s.kanonischerBlockHash(h, bh)
		blockNumberField = fmt.Sprintf("0x%x", uint64(h))
		txIndexField = fmt.Sprintf("0x%x", idx)
		if s.dag != nil {
			if b := s.dag.GetBlockByHeight(h); b != nil {
				chainIDZeit = b.Timestamp
			}
		}
	}

	// FIX (2026-08-28): nonce und value waren fest auf "0x0" verdrahtet.
	//
	// Vier Transfers derselben Wallet, in vier verschiedenen Bloecken, meldeten
	// damit alle Nonce 0 -- waehrend eth_getTransactionCount korrekt 0x4
	// zurueckgab. Eine Wallet schliesst daraus, dass drei davon ersetzt wurden,
	// und zeigt sie als FEHLGESCHLAGEN, obwohl die Kette alle vier ausgefuehrt
	// hat. Genau dieselbe Wirkung wie die oben beschriebene Blocknummer, nur
	// ueber ein anderes Feld -- und deshalb nach deren Fix stehen geblieben.
	//
	// Fehlt der Eintrag (Neustart, Verdraengung), bleibt es beim alten
	// Platzhalter: eine falsche Nonce ist schlecht, eine erfundene waere
	// schlechter.
	nonceField := "0x0"
	valueField := "0x0"
	if nonceBekannt {
		nonceField = fmt.Sprintf("0x%x", nonceRoh)
	}
	if valueRoh != "" {
		valueField = valueRoh
	}
	gasField := "0x5B8D80"
	if gasBekannt {
		gasField = fmt.Sprintf("0x%x", gasRoh)
	}
	inputField := "0x"
	if inputRoh != "" {
		inputField = inputRoh
	}

	// Das Objekt hatte gar kein type-Feld, waehrend die Quittung 0x2
	// behauptete -- zwei Auskuenfte ueber dieselbe Transaktion, die sich
	// widersprachen. Wer type 0x2 sagt, schuldet auch maxFeePerGas und
	// maxPriorityFeePerGas; auf einer gebuehrenfreien Kette sind beide
	// ehrlich null.
	typFeld := "0x2"
	if typBekannt {
		typFeld = fmt.Sprintf("0x%x", typRoh)
	}
	ergebnis := map[string]interface{}{
		"hash":             txHash,
		"nonce":            nonceField,
		"blockHash":        blockHashField,
		"blockNumber":      blockNumberField,
		"transactionIndex": txIndexField,
		"from":             fromAddr,
		"to":               toField,
		"value":            valueField,
		"gas":              gasField,
		// gasPrice bleibt 0: diese Kette erhebt keine Gebuehren, das ist keine
		// Platzhalterangabe, sondern die Wahrheit.
		"gasPrice": "0x0",
		"input":    inputField,
		"type":     typFeld,
		"chainId":  chainIDHexFuer(chainIDZeit),
	}
	if typFeld == "0x2" {
		ergebnis["maxFeePerGas"] = "0x0"
		ergebnis["maxPriorityFeePerGas"] = "0x0"
	}
	return ergebnis, nil
}

// syncing beantwortet eth_syncing wahrheitsgemaess.
//
// Vorher stand hier fest "false" -- also "vollstaendig synchron", auch wenn
// der Knoten hunderte Bloecke zurueckliegt. Genau das war C2 heute nachmittag,
// nachdem ein Lasttest C1 schneller Bloecke erzeugen liess, als C2 sie
// nachspielen konnte.
//
// eth_syncing ist die Frage, die ein Werkzeug stellt, BEVOR es einer Antwort
// traut. Mit "false" beantwortet, waehrend der Knoten hinterherhinkt, laesst
// sie jeden Guthabenstand und jede Nonce als aktuell erscheinen, die es nicht
// sind.
//
// Rueckgabe nach der Ethereum-Schnittstelle: false, wenn synchron -- sonst ein
// Objekt mit den drei Hoehen.
func (s *EVMRPCServer) syncing() interface{} {
	if s.dag == nil || !s.dag.isCatchingUp() {
		return false
	}
	aktuell := uint64(s.dag.Height())
	ziel := uint64(s.dag.syncTargetHeight.Load())
	if ziel < aktuell {
		// Das Tor kennt sein Ziel nicht immer (siehe armInitialSyncGate).
		// Dann ist die eigene Hoehe die ehrlichste obere Schranke -- eine
		// erfundene Zielhoehe waere schlechter als eine vorsichtige.
		ziel = aktuell
	}
	return map[string]interface{}{
		"startingBlock": "0x0",
		"currentBlock":  fmt.Sprintf("0x%x", aktuell),
		"highestBlock":  fmt.Sprintf("0x%x", ziel),
	}
}

func (s *EVMRPCServer) getBlockByNumber(params []json.RawMessage) (interface{}, *RPCError) {
	// Der ZWEITE Parameter der Methode entscheidet, ob die Transaktionen als
	// Hashes oder vollstaendig zurueckkommen. Er wurde bisher gar nicht
	// gelesen -- die Liste war ohnehin immer leer.
	volleTx := false
	if len(params) > 1 {
		json.Unmarshal(params[1], &volleTx) //nolint:errcheck -- fehlt/ungueltig => Hashes
	}
	// FIX (audit 2026-06-29): this used to ignore params entirely and always
	// return the latest block, even when a caller asked for a specific
	// historical height — silently wrong for any client that fetches a
	// block by number to verify something about that exact height (a block
	// explorer, a confirmation-count check). dag.GetBlockByHeight already
	// existed for this (used elsewhere for the real /api/blocks lookups)
	// but wasn't wired up here. "latest"/"pending"/"earliest" and any
	// unparseable value keep the old always-return-latest behavior, which
	// is the correct interpretation for those tags anyway.
	var tag string
	if len(params) > 0 {
		json.Unmarshal(params[0], &tag) //nolint:errcheck — fall through to latest on bad input
	}
	if tag != "" && tag != "latest" && tag != "pending" && tag != "earliest" {
		var height int64
		if _, err := fmt.Sscanf(strings.TrimPrefix(tag, "0x"), "%x", &height); err == nil {
			if block := s.dag.GetBlockByHeight(height); block != nil {
				return s.blockToMap(block, volleTx), nil
			}
			return nil, nil
		}
	}
	block := s.dag.LatestBlock()
	if block == nil {
		return nil, nil
	}
	return s.blockToMap(block, volleTx), nil
}

func (s *EVMRPCServer) getBlockByHash(params []json.RawMessage) (interface{}, *RPCError) {
	volleTx := false
	if len(params) > 1 {
		json.Unmarshal(params[1], &volleTx) //nolint:errcheck -- fehlt/ungueltig => Hashes
	}
	// FIX (audit 2026-06-29): same gap as getBlockByNumber above — a
	// specific requested hash was always ignored in favor of the latest
	// block. dag.GetBlockByHash already existed; wire it up.
	var hash string
	if len(params) > 0 {
		json.Unmarshal(params[0], &hash) //nolint:errcheck — fall through to latest on bad input
	}
	hash = strings.TrimPrefix(strings.ToLower(hash), "0x")
	if hash != "" {
		if block := s.dag.GetBlockByHash(hash); block != nil {
			return s.blockToMap(block, volleTx), nil
		}
		return nil, nil
	}
	block := s.dag.LatestBlock()
	if block == nil {
		return nil, nil
	}
	return s.blockToMap(block, volleTx), nil
}

// blockToMap baut die Antwort fuer eth_getBlockByNumber/ByHash.
//
// volleTx entspricht dem zweiten Parameter der Methode: false liefert die
// Hashes der Transaktionen, true die vollstaendigen Objekte. Vorher lieferte
// beides eine leere Liste.
func (s *EVMRPCServer) blockToMap(block *Block, volleTx bool) map[string]interface{} {
	// Die Transaktionen liegen am Block. Sie NICHT auszugeben hiess, jedem
	// Block-Explorer und jeder Wallet zu sagen, dieser Block sei leer -- auch
	// bei 269 Stueck darin.
	// "Block H" nach aussen traegt die Transaktionen ALLER Bloecke seiner
	// Hoehe (evm_rpc_hoehe.go) -- sonst zeigt eine Quittung auf einen Block,
	// der die Transaktion "nach Nummer" nicht enthaelt.
	liste := block.Transactions
	if s.istKanonischAnSeinerHoehe(block) {
		liste = s.transaktionenDerHoehe(block)
	}
	txs := make([]interface{}, 0, len(liste))
	for i := range liste {
		h := liste[i].TxHash
		if h == "" {
			continue
		}
		if !strings.HasPrefix(h, "0x") {
			h = "0x" + h
		}
		if !volleTx {
			txs = append(txs, h)
			continue
		}
		// Nur nachschlagen, wenn es etwas zum Nachschlagen gibt.
		// getTransactionByHash liest den Blockindex ueber s.state; ohne den
		// ist der Hash die vollstaendigste ehrliche Antwort. Vorher fuehrte
		// blockToMap diesen Weg nie, also gab es die Absicherung auch nicht.
		if s.state != nil {
			if voll, _ := s.getTransactionByHash([]json.RawMessage{mussJSON(h)}); voll != nil {
				txs = append(txs, voll)
				continue
			}
		}
		txs = append(txs, h)
	}

	// Der Block traegt seine Eltern. 64 Nullen hiessen "kein Vorgaenger" --
	// wer die Kette rueckwaerts laeuft, war sofort am Ende. Dies ist ein DAG,
	// ein Block kann mehrere Eltern haben; das Feld der Ethereum-Schnittstelle
	// kennt nur einen, also steht dort der erste. Alle stehen in
	// /api/block?hash=.
	elternHash := "0x" + strings.Repeat("0", 64)
	if len(block.ParentHashes) > 0 && block.ParentHashes[0] != "" {
		elternHash = "0x" + strings.TrimPrefix(block.ParentHashes[0], "0x")
	}

	// Die Kette fuehrt einen echten StateRoot und prueft damit beim
	// Nachspielen ihren Konsens (siehe block.go). Hier stand stattdessen der
	// Blockhash -- also eine Zahl, die zufaellig existiert, statt der, die
	// etwas bezeugt.
	stateRoot := "0x" + strings.TrimPrefix(block.Hash, "0x")
	if block.StateRoot != "" {
		stateRoot = "0x" + strings.TrimPrefix(block.StateRoot, "0x")
	}

	// transactionsRoot: die echte Festlegung dieser Kette ist block.TxRoot,
	// sha256 ueber die Liste -- kein Ethereum-Trie. Wer ihn auf Ethereum-Art
	// nachrechnet, scheitert. Das ist trotzdem besser als die
	// Leerbaum-Konstante, die fuer einen vollen Block aktiv behauptet, er sei
	// leer.
	const leererTrie = "0x56e81f171bcc55a6ff8345e692c0f86e5b48e01b996cadc001622fb5e363b421"
	txRoot := leererTrie
	if block.TxRoot != "" {
		txRoot = "0x" + strings.TrimPrefix(block.TxRoot, "0x")
	}

	roh, _ := json.Marshal(block)

	return map[string]interface{}{
		"number":       fmt.Sprintf("0x%x", block.Height),
		"hash":         "0x" + block.Hash,
		"parentHash":   elternHash,
		"timestamp":    fmt.Sprintf("0x%x", block.Timestamp),
		"transactions": txs,
		"gasLimit":     "0x1000000",
		// Stimmt mit den Quittungen desselben Blocks ueberein -- vorher stand
		// hier 0, auch fuer volle Bloecke.
		"gasUsed":         fmt.Sprintf("0x%x", uint64(len(txs))*gasProTx),
		"difficulty":      "0x0",
		"totalDifficulty": "0x0",
		"miner":           "0x0000000000000000000000000000000000000000",
		"extraData":       "0x",
		"logsBloom":       "0x" + strings.Repeat("0", 512),
		"sha3Uncles":      "0x1dcc4de8dec75d7aab85b567b6ccd41ad312451b948a7413f0a142fd40d49347",
		"stateRoot":       stateRoot,
		// Diese Kette fuehrt keinen Quittungsbaum. Der Wert bleibt die
		// Leerbaum-Konstante und bezeugt nichts -- das ist die ehrlichste
		// verfuegbare Angabe, solange es nichts zu bezeugen gibt.
		"receiptsRoot":     leererTrie,
		"transactionsRoot": txRoot,
		// Die tatsaechliche Groesse der Blockdarstellung. "0x1" hiess ein Byte.
		"size":          fmt.Sprintf("0x%x", len(roh)),
		"uncles":        []interface{}{},
		"nonce":         "0x0000000000000000",
		"baseFeePerGas": "0x0",
	}
}

// ─── HELPERS ─────────────────────────────────────────────────────────────────

type RPCError struct {
	Code    int
	Message string
}

func (e *RPCError) Error() string {
	return e.Message
}

// nonceDBAbfragen zaehlt, wie oft eth_getTransactionCount die Datenbank fragt.
var nonceDBAbfragen atomic.Int64

// rpcMaxBuendel: hoechstens so viele Posten je Buendel (handleRPC, rpcKonten).
const rpcMaxBuendel = 100

// rpcPostenZahl: wie viele Posten ein RPC-Koerper hat. Zaehlt die Kommas der
// aeussersten Liste, ohne etwas zu dekodieren, und hoert ueber rpcMaxBuendel
// auf. Fuer gueltiges JSON ist das die Zahl, die encoding/json liest, gleich
// wie die Schluessel geschrieben sind (FuzzRpcPostenZahl); ungueltiges lehnt
// jeder Knoten als Ganzes ab, ebenso eine Liste mit Leerraum davor. Eine
// einzelne Anfrage und [] zaehlen als einer.
func rpcPostenZahl(body []byte) int {
	if len(body) == 0 || body[0] != '[' {
		return 1
	}
	n, tiefe, imText := 1, 0, false
	for i := 0; i < len(body) && n <= rpcMaxBuendel; i++ {
		c := body[i]
		switch {
		case imText && c == '\\':
			i++ // das naechste Zeichen gehoert zum Escape, auch ein "
		case c == '"':
			imText = !imText
		case imText:
		case c == '[' || c == '{':
			tiefe++
		case c == ']' || c == '}':
			tiefe--
		case c == ',' && tiefe == 1:
			n++
		}
	}
	return n
}

// schreibeBesetzt: -32005 fuer jeden Posten einer Anfrage (einzeln oder
// Buendel), ohne die Ueberweisungen zu dekodieren.
func schreibeBesetzt(w http.ResponseWriter, body []byte, posten int) {
	const text = "server busy: too much work in flight, try again shortly"
	if len(body) > 0 && body[0] == '[' {
		schreibeBesetztBuendel(w, posten, text)
		return
	}
	writeError(w, -32005, text, anfrageID(body))
}

// schreibeWeiterleitungUnklar: WeiterleitungUnklarText fuer jeden Posten einer
// Anfrage, die beim Ziel angekommen sein kann. -32603 (innerer Fehler), nicht
// -32005: das hiesse "erneut versuchen".
func schreibeWeiterleitungUnklar(w http.ResponseWriter, body []byte) {
	if len(body) > 0 && body[0] == '[' {
		var batch []json.RawMessage
		if json.Unmarshal(body, &batch) != nil || len(batch) > rpcMaxBuendel {
			writeError(w, -32603, WeiterleitungUnklarText, nil)
			return
		}
		antworten := make([]rpcFehler, len(batch))
		for i, p := range batch {
			antworten[i] = errorResponse(anfrageID(p), -32603, WeiterleitungUnklarText)
		}
		json.NewEncoder(w).Encode(antworten)
		return
	}
	writeError(w, -32603, WeiterleitungUnklarText, anfrageID(body))
}

func min4(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// rpcBatchParallel liefert, wie viele Posten eines Buendels gleichzeitig
// bearbeitet werden. 1 ist das alte, serielle Verhalten -- der Rueckweg ohne
// Deploy. Ein unbrauchbarer Wert ergibt die Vorgabe.
//
//	AEQUITAS_RPC_BATCH_PARALLEL   Posten je Buendel gleichzeitig (Vorgabe 32)
func rpcBatchParallel() int {
	if roh := os.Getenv("AEQUITAS_RPC_BATCH_PARALLEL"); roh != "" {
		if n, err := strconv.Atoi(roh); err == nil && n >= 1 && n <= 1000 {
			return n
		}
	}
	return 32
}

// quittungAusBlock: Absender und Empfaenger einer verblockten Ueberweisung
// aus Index (chain_tx_block_index) und Block -- der Weg fuer jede Quittung,
// die nach einem Neustart nicht mehr im Speicher liegt.
//
// SEIT 15.09.2026 wird die Erfolgs-Quittung einer einfachen Ueberweisung
// nicht mehr in evm_tx_receipts geschrieben: sie steht ohnehin im Block, und
// die Tabelle kostete je Ueberweisung zwei Zeilenoperationen (einfuegen,
// spaeter loeschen) -- bei 7.000/s ein Sechstel der Postgres-Last, und am
// 14.09. mit 13 Millionen Zeilen der Livelock von C2. Der Index reicht
// weiter (2-GB-Budget, Millionen Eintraege) als die Quittungstabelle je
// reichte (10.000 Zeilen). Fehlgeschlagene Ueberweisungen kommen nie in
// einen Block; deren Quittung bleibt persistent.
func (s *EVMRPCServer) quittungAusBlock(txHash string) (from, to string, ok bool) {
	if s.state == nil || s.dag == nil || txHash == "" {
		return "", "", false
	}
	_, blockHash, _, found := s.state.LookupTxBlock(txHash)
	if !found || blockHash == "" {
		return "", "", false
	}
	b := s.dag.GetBlockByHash(blockHash)
	if b == nil {
		return "", "", false
	}
	for i := range b.Transactions {
		if strings.EqualFold(b.Transactions[i].TxHash, txHash) {
			return strings.ToLower(b.Transactions[i].Wallet), strings.ToLower(b.Transactions[i].To), true
		}
	}
	return "", "", false
}
