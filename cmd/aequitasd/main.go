package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"runtime/debug"
	"strconv"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata" // embed IANA timezone DB so Europe/Berlin works on Alpine without system tzdata

	"github.com/hanoi96international-gif/aequitas-chain/x/humanity/keeper"
)

// ── ENVIRONMENT VARIABLES ──────────────────────────────────────────────────
// Setup-simplification audit: this node reads ~30 env vars total, but the
// overwhelming majority are advanced/recovery-only and must never be touched
// by someone just standing up a validator node on their own server (a VPS or
// root server; Railway is gone since 2026-08-14). Tiered here once as the
// single source of truth; the operator guide is docs/VALIDATOR_EINRICHTEN.md,
// the explorer's Network tab and the PDFs from build/node_guide.py.
//
// REQUIRED (3 vars -- a fresh VPS, a fresh Postgres, nothing else):
//   DATABASE_URL        Postgres connection string for this node's own DB.
//   SELF_URL             This node's own public URL (e.g. https://1.2.3.4:8080
//                         or a domain you point at the VPS). Needed so peers
//                         can be told where to reach you.
//   NODE_OPERATOR_WALLET Your own wallet address -- MUST belong to a
//                         verified human (completed biometric registration
//                         first). This is what enforces one human = one
//                         validator: rewards are tied to a verified person,
//                         not to however many servers someone can rent.
//                         Recommended: also set RELAYER_PRIVATE_KEY to this
//                         same wallet's private key (the simple single-key
//                         setup) -- see RELAYER_PRIVATE_KEY below.
//
// AUTO-GENERATED ON FIRST RUN IF UNSET -- save the printed value, then set
// it explicitly so your node's identity survives a restart:
//   NODE_KEY              P2P network identity.
//   RELAYER_PRIVATE_KEY   Block-signing key (0x... hex). If this is also
//                          your NODE_OPERATOR_WALLET's own private key,
//                          rewards and block-signing use the same identity
//                          with no extra configuration (recommended). A
//                          freshly generated key still produces valid
//                          signed blocks with zero setup -- just bind
//                          NODE_OPERATOR_WALLET to it afterward if you want
//                          this same node to earn validator rewards.
//
// AUTO-DEFAULTED -- only set these to override the default:
//   PRIMARY_NODE_URL / PRIMARY_NODE_URLS   Defaults to the public Aequitas
//                          network. Only set if running a private/test
//                          deployment that must not reach the public chain.
//   RELAYER_ADDRESS       Derived automatically from RELAYER_PRIVATE_KEY.
//                          Only set if your block-signing key and your
//                          contract-deploy-authorized key intentionally
//                          differ (advanced).
//   PEER_NODES             Legacy static comma-separated peer list. Not
//                          needed -- peer discovery is automatic.
//
// ADVANCED / SINGLE-OPERATOR-ONLY -- a normal validator node never sets these:
//   DISTRIBUTION_ENABLED   Set to "false" to opt this node out of running
//                          daily pool distributions. All nodes are eligible
//                          by default; cross-node dedup (last_ubi_at replay +
//                          pre-pass in replayTransactions) prevents double-
//                          credit even when multiple nodes fire simultaneously.
//   BOOTSTRAP_SNAPSHOT_URL, BOOTSTRAP_SIGNER   For fast state bootstrap from
//                          a snapshot instead of full historical replay.
//   SNAPSHOT_TOKEN, SNAPSHOT_MAX_AGE_SECONDS, SNAPSHOT_RESTRICT_TO_PRIVATE_NETWORK
//                          Snapshot serving/verification tuning.
//                          SNAPSHOT_TOKEN has two uses: it guards this node's
//                          own operator endpoints, and it is sent to the
//                          snapshot source. If set, it must match the source's
//                          token: the public snapshot (without
//                          bio_registrations) is then refused.
//   PEER_SECRET, ALLOW_PEER_SECRET_BYPASS, ALLOW_SIGN_VALIDATOR_CHALLENGE
//                          Legacy/manual peer-auth fallbacks; the automatic
//                          signature-based flow covers normal operation.
//   AUTHORIZED_VALIDATORS  Auto-synced from peers; manual config not needed.
//   PROOF_SERVER_URL, CHAIN_SERVICE_TOKEN   Only relevant if integrating
//                          with the mobile-app registration backend.
//   RESET_DB_STATE, RESET_STATE, CLEAR_REGISTRATIONS,
//   CLEAR_REGISTRATIONS_CONFIRM, RESYNC_FROM_SNAPSHOT,
//   ALLOW_DESTRUCTIVE_MAINTENANCE, ALLOW_RUNTIME_ORPHAN_BRIDGE
//                          Destructive recovery operations. Each requires an
//                          explicit, separate opt-in flag and is refused by
//                          default -- never set these for routine operation.
//   LOG_LEVEL              FIX (P3-8, beta-launch audit 2026-07-05): this
//                          used to read like a general verbosity control
//                          for all node output. It only gates logger.go's
//                          slog-based Log — most log lines in this codebase
//                          are unconditional fmt.Printf, unaffected by this
//                          var at all, and Log itself currently only has
//                          Log.Error() call sites (no Debug/Warn/Info
//                          calls exist yet), so debug/warn/error all
//                          produce identical output to the default (info)
//                          today. Setting this to anything currently has
//                          no observable effect; left here as a hook for
//                          when more Log.* call sites are added, not a
//                          working verbosity switch yet.

const (
	VERSION = "v0.3.0"
	// NOTE: the actually-active contract addresses (V6, V7, bio verifier) live
	// in x/humanity/keeper/evm_v6mirror.go (V6_CONTRACT_ADDR, V7_CONTRACT_ADDR,
	// BIO_VERIFIER_ADDR) — that is the single source of truth. Do not redeclare
	// addresses here; a previous version of this file had a stale CONTRACT_V6
	// and BIO_VERIFIER value that didn't match what was actually deployed and
	// was never even referenced anywhere in this file.
	INITIAL_GRANT = 1000
	CHAIN_ID      = "aequitas-1"
	// BLOCK_TIME (2026-07-04): raised 1s -> 2s -> 6s earlier tonight while the
	// real convergence bugs were still unfixed (see git history on this
	// constant for that incident). Since then the actual root causes were
	// found and fixed: GHOSTDAG merge-set ancestor lookups now batch-fetch
	// instead of one DB round trip per hash (was the primary reason
	// ProduceBlock regularly exceeded BLOCK_TIME), and checkpoint resyncs now
	// seed GHOSTDAG sibling blocks, not just the canonical one, so peers no
	// longer permanently orphan on a missing merge parent. With the actual
	// bottlenecks gone, and several real fixes landed along the way: a DB
	// index for the serving-node query cost, TuneProposerBreakerForBlockTime
	// scaling the circuit breaker's fail threshold with BLOCK_TIME, and
	// hasAwaitingOrphan closing a real mechanism behind repeated
	// re-divergence (a SelfFetched ancestor fetch still in flight when a
	// resync cleared the orphan queue got force-processed anyway, flooding
	// real-time catch-up with stale work). 1s still fails immediately even
	// with all of that in place — investigating the remaining root cause
	// (see block.go/sync_blocks.go for the active investigation) rather than
	// settling for 2s. Explicit operator decision to keep pushing at 1s.
	BLOCK_TIME_VORGABE = 1 * time.Second
	// API_PORT is the default HTTP API port. apiPort() below reads an
	// optional API_PORT env var override — exists for the same reason
	// keeper's P2P_LISTEN_PORT does (see that constant's own comment): running
	// more than one node on the SAME host (a local multi-node simulation)
	// needs each instance on its own port. Almost every real deployment
	// should leave the env var unset and get this default.
	API_PORT = 8080
)

// apiPort returns the API_PORT env var if set to a valid port number,
// otherwise the API_PORT constant above.
func apiPort() int {
	if v := os.Getenv("API_PORT"); v != "" {
		if port, err := strconv.Atoi(v); err == nil && port > 0 && port < 65536 {
			return port
		}
		fmt.Printf("⚠ API_PORT=%q is not a valid port — using default %d\n", v, API_PORT)
	}
	return API_PORT
}

// BLOCK_TIME ist der Takt der Blockproduktion. Eine Variable, keine
// Konstante mehr -- siehe blockZeit() direkt darunter.
var BLOCK_TIME = BLOCK_TIME_VORGABE

// blockZeit liest BLOCK_TIME aus der Umgebung.
//
// WARUM UEBERHAUPT. Der Takt war seit dem 04.07.2026 eine Konstante, und das
// war damals richtig: er wurde in einer Nacht 1s -> 2s -> 6s gedreht, waehrend
// die echten Konvergenzfehler noch offen waren. Die sind laengst gefunden.
// Inzwischen ist der Takt die letzte unerprobte Software-Schraube am Durchsatz:
// ein Block wird in rund 20 ms gebaut, der Takt wartet danach 1000 ms. Ob ein
// kuerzerer Takt mehr traegt oder die Zusammenfuehrung ueberlastet, laesst sich
// nur messen -- und messen kann man es nur, wenn es sich einstellen laesst,
// ohne jedesmal ein neues Abbild zu bauen.
//
// DIE GRENZEN SIND NICHT KOSMETISCH. Nach unten 200 ms: darunter liegt der
// Takt in der Groessenordnung der Laufzeit zwischen den Boxen, und dann
// entstehen Bloecke schneller, als der jeweils andere sie sehen kann -- das
// Ergebnis waeren Waisen, keine Transaktionen. Nach oben 30 s, weil die
// Ueberwachung (Totmannschalter, Annahmekontrolle) laengere Luecken als Ausfall
// liest.
//
// ALLE KNOTEN GLEICH EINSTELLEN. Der Takt geht in die Ausrichtung auf die
// Wanduhr ein (time.Truncate weiter unten) und skaliert ueber
// TuneProposerBreakerForBlockTime und TuneFinalitySlackForBlockTime auch
// Schutzschalter und Finalitaetsspielraum. Zwei Boxen mit verschiedenen Werten
// haetten verschiedene Schwellen fuer dieselben Vorgaenge.
func blockZeit() time.Duration {
	roh := os.Getenv("BLOCK_TIME_MS")
	if roh == "" {
		return BLOCK_TIME_VORGABE
	}
	ms, err := strconv.Atoi(roh)
	if err != nil {
		fmt.Printf("⚠ BLOCK_TIME_MS=%q ist keine Zahl — bleibe bei %s\n", roh, BLOCK_TIME_VORGABE)
		return BLOCK_TIME_VORGABE
	}
	if ms < 200 || ms > 30000 {
		fmt.Printf("⚠ BLOCK_TIME_MS=%d liegt ausserhalb von 200..30000 — bleibe bei %s\n", ms, BLOCK_TIME_VORGABE)
		return BLOCK_TIME_VORGABE
	}
	d := time.Duration(ms) * time.Millisecond
	if d != BLOCK_TIME_VORGABE {
		fmt.Printf("[TAKT] BLOCK_TIME=%s (Vorgabe %s). ALLE Validatoren muessen denselben Wert haben.\n",
			d, BLOCK_TIME_VORGABE)
	}
	return d
}

// distributionHealthRetryInterval is how soon the daily-distribution
// goroutine re-checks after skipping a round for a local health reason
// (distributionSyncHealthIssue) rather than waiting for tomorrow's scheduled
// 20:00 slot. See its use in the distribution goroutine for why the previous
// behavior silently turned a transient hiccup into a full missed day.
const distributionHealthRetryInterval = 15 * time.Minute

// nextDaily20 returns the next 20:00 in berlin at or after `after`. Uses
// AddDate (not Add(24h)) to land on exactly 20:00 the next calendar day
// regardless of DST transitions -- Add(24h) would be 1h off on the two
// DST changeover nights per year.
func nextDaily20(after time.Time, berlin *time.Location) time.Time {
	t := after.In(berlin)
	candidate := time.Date(t.Year(), t.Month(), t.Day(), 20, 0, 0, 0, berlin)
	if !after.Before(candidate) {
		candidate = time.Date(t.Year(), t.Month(), t.Day()+1, 20, 0, 0, 0, berlin)
	}
	return candidate
}

// computeFirstUBITarget picks when the distribution goroutine should first
// fire on startup, given lastAt (chainState.LetzteVerteilungsrunde(), 0 if
// never run or not readable).
// Extracted as a pure function (no goroutine, no chainState) specifically so
// the startup-time-of-day edge cases are directly unit testable — see
// main_ubi_schedule_test.go.
//
// FIX (2026-07-05 -- closes a gap in the 2026-07-03 "catch up after 24h"
// fix): that fix only catches up once a FULL 24h has passed since the last
// distribution. A restart landing just short of that (e.g. last
// distribution was 23h50m ago) fell into the `default` branch below, which
// always resolves to TOMORROW once `now` is already past today's 20:00 --
// silently skipping today's round exactly the same way the 24h fix was
// meant to prevent, just with a narrower trigger window. Concretely:
// today's 20:00 slot was due, this process wasn't alive for it (e.g. a
// redeploy), and the last real distribution predates that slot -- catch up
// now instead of waiting another day. TryLockDistribution's cross-node CAS
// still prevents a double-run if another node's replayed TX beat us to it.
func computeFirstUBITarget(lastAt int64, now time.Time, berlin *time.Location) time.Time {
	switch {
	case lastAt == 0 || now.Sub(time.Unix(lastAt, 0)) < time.Hour:
		// FIX 10: 1-hour guard for fresh DBs so distribution doesn't fire
		// immediately on a brand-new node startup.
		return nextDaily20(now.Add(time.Hour), berlin)
	case now.Sub(time.Unix(lastAt, 0)) >= 24*time.Hour:
		// FIX (durable fix, 2026-07-03): a round is already overdue once a
		// full day has passed since the last success -- catch up almost
		// immediately instead of waiting for the next calendar slot.
		return now.Add(time.Minute)
	default:
		todayTarget := time.Date(now.In(berlin).Year(), now.In(berlin).Month(), now.In(berlin).Day(), 20, 0, 0, 0, berlin)
		if !now.Before(todayTarget) && time.Unix(lastAt, 0).Before(todayTarget) {
			return now.Add(time.Minute)
		}
		return nextDaily20(now, berlin)
	}
}

type Genesis struct {
	ChainID     string      `json:"chain_id"`
	GenesisTime string      `json:"genesis_time"`
	AppState    interface{} `json:"app_state"`
}

func loadGenesis() (*Genesis, error) {
	data, err := os.ReadFile("genesis.json")
	if err != nil {
		return nil, err
	}
	var genesis Genesis
	err = json.Unmarshal(data, &genesis)
	return &genesis, err
}

// detectMemoryLimitBytes reports how much memory this process should consider
// available, or 0 if it cannot tell. See the GOMEMLIMIT block in main() for
// why this exists.
//
// Order matters and is not arbitrary. A cgroup limit, when one is set, is the
// real ceiling for this process and is usually SMALLER than the host's total,
// so it must win. Reading the host total first would hand back a number this
// process can never actually reach inside a memory-capped container, and the
// soft limit derived from it would never bind -- which is precisely the
// failure being fixed here.
//
// Everything is best-effort: on any platform or filesystem layout where these
// files are absent (notably Windows, where the whole /proc and /sys tree does
// not exist), this returns 0 and the caller simply runs without a soft limit,
// exactly as the process did before.
func detectMemoryLimitBytes() int64 {
	// cgroup v2. "max" means no limit is set at this level, which is the
	// common case for a container started without --memory; fall through.
	if b, err := os.ReadFile("/sys/fs/cgroup/memory.max"); err == nil {
		if v := strings.TrimSpace(string(b)); v != "max" {
			if n, err := strconv.ParseInt(v, 10, 64); err == nil && n > 0 {
				return n
			}
		}
	}
	// cgroup v1. An unset limit here is not a word but a sentinel close to
	// int64 max, so reject implausibly large values rather than trusting them.
	if b, err := os.ReadFile("/sys/fs/cgroup/memory/memory.limit_in_bytes"); err == nil {
		if n, err := strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64); err == nil && n > 0 && n < (1<<62) {
			return n
		}
	}
	// Host total, from /proc/meminfo's "MemTotal: <n> kB" line.
	if b, err := os.ReadFile("/proc/meminfo"); err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			if !strings.HasPrefix(line, "MemTotal:") {
				continue
			}
			f := strings.Fields(line)
			if len(f) >= 2 {
				if kb, err := strconv.ParseInt(f[1], 10, 64); err == nil && kb > 0 {
					return kb * 1024
				}
			}
			break
		}
	}
	return 0
}

func main() {
	// `aequitasd schluessel`: feste Schluessel fuer einen neuen Knoten auf
	// die Standardausgabe, nichts sonst (schluessel_erzeugen.go) -- vor dem
	// Banner, das sonst mit in die .env liefe.
	if len(os.Args) > 1 && os.Args[1] == "schluessel" {
		if err := keeper.SchluesselAusgeben(os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	// `aequitasd quanten-s-ausgabe`: die erste echte S-Ausgabe
	// (keeper/quanten_s_ausgabe.go), aufgerufen von
	// deploy/quanten-s-ausgabe.sh im laufenden Knoten-Container.
	if len(os.Args) > 1 && os.Args[1] == "quanten-s-ausgabe" {
		os.Exit(quantenSAusgabeBefehl(os.Args[2:]))
	}
	// Getrennte Rollen (keeper/quanten_s_rollen.go): die Inhaberin und die
	// Annahmestelle mit eigenen Schluesseln.
	if len(os.Args) > 1 && os.Args[1] == "quanten-s-inhaberin" {
		os.Exit(quantenSInhaberinBefehl(os.Args[2:]))
	}
	if len(os.Args) > 1 && os.Args[1] == "quanten-s-annahme" {
		os.Exit(quantenSAnnahmeBefehl(os.Args[2:]))
	}
	// Versiegelte Messung (keeper/quanten_s_versiegeln.go): nur der Knoten des
	// Validators oeffnet sie, deploy/quanten-s-ausgabe-abschnitt.sh legt sie ab.
	if len(os.Args) > 1 && os.Args[1] == "quanten-s-messung-oeffnen" {
		os.Exit(quantenSMessungOeffnenBefehl(os.Args[2:]))
	}
	// Nachweis nach dem Ende (keeper/quanten_s_nachweis.go): ohne Schluessel.
	if len(os.Args) > 1 && os.Args[1] == "quanten-s-nachweis" {
		os.Exit(quantenSNachweisBefehl(os.Args[2:]))
	}
	// Root-Rechte ablegen, bevor irgendetwas geoeffnet wird oder lauscht
	// (rechte.go). Scheitert es, startet der Knoten nicht.
	if err := rechteAblegen(echteRechteUmgebung()); err != nil {
		fmt.Printf("✗ %v\n  Abhilfe: Datenverzeichnis auf dem Host dem Benutzer %d geben (chown -R %d:%d <Verzeichnis>) oder, nur als Notbehelf, AEQUITAS_ALS_ROOT=ja.\n", err, knotenUID, knotenUID, knotenGID)
		os.Exit(1)
	}
	// Vor dem Banner, damit die ausgegebene Blockzeit die tatsaechliche ist
	// und nicht die Vorgabe -- und vor TuneProposerBreakerForBlockTime und
	// TuneFinalitySlackForBlockTime weiter unten, die daraus ihre Schwellen
	// ableiten.
	BLOCK_TIME = blockZeit()

	fmt.Println("╔════════════════════════════════════════╗")
	fmt.Println("║         AEQUITAS CHAIN NODE            ║")
	fmt.Println("║      Proof of Humanity Consensus       ║")
	fmt.Println("╚════════════════════════════════════════╝")
	fmt.Println()
	fmt.Printf("Version:       %s\n", VERSION)
	fmt.Printf("Chain ID:      %s\n", CHAIN_ID)
	fmt.Printf("Block Time:    %s\n", BLOCK_TIME)
	fmt.Println()

	// THROUGHPUT (2026-07-23, TPS-benchmark investigation): the group-commit
	// transfer batcher (x/humanity/keeper/state.go, processTransferBatch)
	// allocates heavily under sustained load -- building per-transfer request
	// structs, batched SQL args, JSON-marshaled outbox rows, etc. -- and Go's
	// default GOGC=100 (a new GC cycle once live heap doubles) means the
	// garbage collector competes directly with that same batcher for CPU on
	// every cycle. Measured on the shared-recipient TPS benchmark at 2000
	// concurrent senders (3 runs each, same system load): GOGC=100 (default)
	// averaged ~15.0k TPS, GOGC=200 ~17.1k (+14%), GOGC=400 ~19.1k (+27%).
	// Chose 200 over chasing the full 400 gain: it's a real memory-for-CPU
	// trade (the heap is allowed to grow to ~3x live size instead of ~2x
	// before a collection triggers), and this process's live heap grows with
	// registered-human/account count over the node's real operational
	// lifetime in a way this benchmark's small, synthetic account set can't
	// characterize -- 200 captures most of the throughput gain with a less
	// aggressive memory ceiling than 400. Skipped entirely if the operator
	// has already set GOGC themselves (standard Go env var, not
	// Aequitas-specific -- see this file's own "ENVIRONMENT VARIABLES"
	// section for why new operator-facing knobs are added sparingly here):
	// their explicit choice wins over this default in every case.
	if os.Getenv("GOGC") == "" {
		debug.SetGCPercent(200)
	}

	// FIX (audit 2026-08-16): the GOGC=200 decision above raised the ceiling on
	// how much garbage may accumulate before a collection, and deliberately noted
	// that this process's live heap "grows with registered-human/account count
	// over the node's real operational lifetime in a way this benchmark's small,
	// synthetic account set can't characterize". What was missing was the other
	// half: a ceiling. There was none, so the only thing that ever stopped the
	// heap growing was the kernel.
	//
	// Observed on Contabo2 (194.163.188.71), 12 GB box, from its kernel ring
	// buffer:
	//
	//	Out of memory: Killed process (aequitasd) anon-rss:11353476kB
	//	Out of memory: Killed process (aequitasd) anon-rss:11387540kB
	//
	// RestartCount was 9. Docker reported ExitCode=0 and OOMKilled=false for all
	// of them, because this is a GLOBAL kernel OOM (constraint=CONSTRAINT_NONE),
	// not a cgroup-limit kill -- Docker only sets OOMKilled for the latter. So
	// every one of these read as a clean, voluntary exit, and the node looked
	// like it was restarting itself for no reason. The same OOM event also took
	// postgres down with it, which is how a memory problem in this process turns
	// into a database outage on the same box.
	//
	// GOMEMLIMIT is the documented remedy: a SOFT limit that makes the collector
	// work progressively harder as the heap approaches it, rather than letting it
	// run into the kernel's hard wall. Soft matters here -- if the live heap
	// genuinely needs more, Go exceeds the limit and keeps running (slowly)
	// instead of deadlocking or aborting. A slow node is recoverable; an
	// OOM-killed one takes the database with it.
	//
	// Default is 75% of detected memory, leaving room for postgres and the OS on
	// a shared box. An operator who sets GOMEMLIMIT themselves wins outright: the
	// Go runtime already honours that variable, so this does nothing at all.
	if os.Getenv("GOMEMLIMIT") == "" {
		if limit := detectMemoryLimitBytes(); limit > 0 {
			soft := limit / 100 * 75
			debug.SetMemoryLimit(soft)
			fmt.Printf("[MEM] soft heap limit %d MiB (75%% of %d MiB detected) — set GOMEMLIMIT to override\n",
				soft>>20, limit>>20)
		} else {
			fmt.Println("[MEM] could not detect a memory limit; running without a soft heap limit (set GOMEMLIMIT to impose one)")
		}
	}

	// FIX (2026-07-04): several circuit-breaker constants in the keeper
	// package (x/humanity/keeper/block.go) were tuned assuming a 2s
	// BLOCK_TIME baseline — see TuneProposerBreakerForBlockTime's own
	// comment. Must run before any sync/production goroutines start, so
	// right at the top of main(), before anything else touches the DAG.
	keeper.TuneProposerBreakerForBlockTime(BLOCK_TIME)
	// FIX (2026-07-09/10): finalityHeightSlack/finalityBlueScoreDepth were the
	// one constant pair the 2026-07-04 scaling pass missed — see
	// TuneFinalitySlackForBlockTime's own comment for the live incident this
	// closes (permanent, unrecoverable rejection of every foreign validator's
	// block once real propagation exceeded the unscaled 50s window).
	keeper.TuneFinalitySlackForBlockTime(BLOCK_TIME)

	fmt.Println("── Loading Genesis Block ────────────────")
	genesis, err := loadGenesis()
	if err != nil {
		fmt.Printf("✗ Genesis error: %v\n", err)
	} else {
		fmt.Printf("✓ Chain ID: %s\n", genesis.ChainID)
		fmt.Printf("✓ Genesis Time: %s\n", genesis.GenesisTime)
	}
	// Registervertrag (V7 oder V8) aus der Genesis. Eine unlesbare oder
	// widerspruechliche Angabe haelt den Knoten an: er wuerde Registrierungen
	// sonst nach dem falschen Vertrag pruefen und nachspielen.
	if err := keeper.PruefeVertragGenesis(); err != nil {
		fmt.Printf("✗ Registervertrag in genesis.json: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("✓ Registervertrag: %s\n", keeper.VertragVersion())
	// Ohne Produzentenliste glaubte der Knoten jedem registrierten Menschen
	// Bloecke (Audit 2026-10-21, H1) -- vor dem Start, nicht als Warnung.
	// Bescheinigung im Konsens (Audit 2026-10-21, K1): eine unlesbare
	// Schluesselliste haelt an, statt still schlafend zu laufen.
	if err := keeper.PruefeBescheinigungGenesis(); err != nil {
		fmt.Printf("✗ bescheinigung in genesis.json: %v\n", err)
		os.Exit(1)
	}
	// PQ-Stempel (Stufe 5): eine unlesbare Konfiguration haelt an.
	if err := keeper.PruefePQStempelGenesis(); err != nil {
		fmt.Printf("✗ pq_stempel in genesis.json: %v\n", err)
		os.Exit(1)
	}
	if err := keeper.PruefeProduzentenliste(); err != nil {
		fmt.Printf("✗ %v\n", err)
		os.Exit(1)
	}
	if keeper.BeobachterModus() {
		fmt.Println("✓ Beobachter (AEQUITAS_BEOBACHTER): spielt nur nach, erzeugt keine Bloecke")
	}
	fmt.Println()

	fmt.Println()

	fmt.Println("── Initializing Blockchain ──────────────")
	p2pNode, err := keeper.NewP2PNode()
	if err != nil {
		fmt.Printf("✗ P2P Error: %v\n", err)
		return
	}

	chainState := keeper.NewChainState("/tmp/aequitas_state.json")
	// Kein Start mit einem WAL-Rest, den dieser Prozess nicht eingespielt hat
	// (Beobachter, WAL aus, Wiederanlauf gescheitert): der Stand liefe ohne
	// diese Ueberweisungen weiter, und ein spaeterer Wiederanlauf wendete sie
	// auf den weitergelaufenen Stand an (wal_rest.go). Vor Blockchain, P2P
	// und Sync.
	if err := chainState.PruefeWALRest(); err != nil {
		fmt.Printf("✗ %v\n", err)
		os.Exit(1)
	}
	bc := keeper.NewBlockchain(p2pNode.GetNodeID(), chainState)
	// Load individually-registered validator keys from DB into the DAG's
	// authorized set so they survive node restarts without re-registration.
	chainState.LoadValidatorKeysIntoDAG(bc)
	// Wer laut Validator-Register erzeugen darf -- ab erzeugerSchnittAb Teil
	// der Erzeugerpruefung (validator_register_leser.go). Vor P2P und
	// HTTP-Sync: sonst wiese der Knoten nach dem Stichtag die ersten Bloecke
	// ab, weil noch kein Stand gelesen ist.
	bc.StarteErzeugerRegister()
	// Geldstrafen zweiter Vergehen ab registerLeserAb: der Leiter legt die
	// faelligen als slash_abrechnung in den Ausgang (strafe_abrechnung.go).
	chainState.StarteStrafAbrechnung()
	fmt.Println()

	p2pNode.SetDAG(bc)

	// FIX: NewAPIServer must be constructed (and therefore NewEVMRPCServer,
	// which sets dag.evm) BEFORE bc.StartHTTPBlockSync below. StartHTTPBlockSync
	// launches goroutines that immediately start pulling and replaying peer
	// blocks; replayTransactions calls verifyZKProof, which checks dag.evm and
	// permanently rejects the proof ("EVM not initialized, rejecting ZK proof
	// for block safety") if it's still nil — and a block, once processed, is
	// marked in replayedBlocks and never retried even after the EVM becomes
	// ready moments later. This used to construct the API server (and thus the
	// EVM engine) AFTER StartHTTPBlockSync, which raced exactly this window:
	// confirmed in production where a register_human TX in an early synced
	// block was permanently skipped on a freshly-started secondary because the
	// EVM engine hadn't been wired up yet when that block was replayed.
	fmt.Println("── Starting API Server ──────────────────")
	// Die Annahme-Pause misst ab hier, nicht erst ab dem ersten
	// Erzeugungsversuch nach Bootstrap und Resync (annahme_pause.go): sonst
	// naehmen die HTTP-Wege waehrend des Aufholens ohne Pause an.
	chainState.AnnahmeMessungBeginnen()
	api := keeper.NewAPIServer(bc, p2pNode, chainState)
	keeper.SafeGoroutine("api.Start", func() { api.Start(apiPort()) })
	fmt.Println()

	// Bootstrap from a peer snapshot if this is a fresh node (no humans in DB),
	// OR perform an authoritative resync if RESYNC_FROM_SNAPSHOT=true is set
	// explicitly (audit recheck2, P1 #9 — see ResyncFromSnapshotURL's own
	// comment for why a divergent node needs REPLACE semantics, not merge).
	// Set BOOTSTRAP_SNAPSHOT_URL to the primary node's /api/snapshot endpoint.
	// Set SNAPSHOT_TOKEN to match the primary node's SNAPSHOT_TOKEN env var.
	// Set BOOTSTRAP_SIGNER to the primary node's signing address (0x...) to
	// verify the snapshot's ECDSA signature before importing — mandatory for
	// resync mode regardless of this var's own emptiness check below.
	// After startup, ongoing state sync happens via block TX replay in AddPeerBlock.
	// A prior run's divergence auto-heal monitor may have flagged this node for
	// an authoritative resync (see StartDivergenceAutoHeal) — honour that flag
	// exactly like an explicit RESYNC_FROM_SNAPSHOT=true, so the safe boot-time
	// resync path runs and the node rejoins its peers on its own.
	resyncMode := os.Getenv("RESYNC_FROM_SNAPSHOT") == "true" || chainState.AutoResyncRequested()
	// FIX (2026-06-28, production incident): TotalHumans()==0 alone used to
	// trigger the "fresh node" bootstrap import — indistinguishable from a
	// node whose chain_accounts load failed at startup (see loadFromDB's
	// comment). A node WITH real history that hit a transient DB hiccup
	// looked exactly like a brand-new one and got bootstrap-imported on
	// every restart that hit the hiccup, repeatedly knocking its visible
	// height back toward genesis. AccountsLoadFailed() being true means
	// "we don't actually know if this node is fresh" — refuse to guess.
	// resyncMode is an explicit, deliberate operator action (not a guess
	// based on TotalHumans()), so it is NOT gated by this check.
	freshNodeBootstrap := chainState.TotalHumans() == 0 && !chainState.AccountsLoadFailed()
	if chainState.AccountsLoadFailed() && !resyncMode {
		fmt.Println("[BOOTSTRAP] ⚠ chain_accounts failed to load at startup — skipping fresh-node bootstrap check this run (this node's real history, if any, is presumed intact; a future successful restart will re-evaluate)")
	}
	stateImportSucceeded := false
	resyncFertig := func() {} // oeffnet nach einem Resync wieder fuer Bloecke
	// EIN FRISCHER KNOTEN MUSS OHNE HANDARBEIT HOCHKOMMEN.
	//
	// Bis hierher brauchte ein neuer Validator zwei von Hand gesetzte
	// Variablen (BOOTSTRAP_SNAPSHOT_URL und BOOTSTRAP_SIGNER), sonst versuchte
	// er den vollstaendigen historischen Replay -- bei ueber sechs Millionen
	// Bloecken aussichtslos. Er startet dann bei Hoehe 0, jeder ankommende
	// Block liegt jenseits der far-ahead-Grenze und wird abgelehnt, und der
	// Knoten steht fuer immer. Von aussen sieht das aus wie ein laufender
	// Knoten, der nichts tut -- am 09.09.2026 genau so beobachtet.
	//
	// Fuer eine Beta, die Laien ansprechen soll, ist das die entscheidende
	// Huerde: wer PRIMARY_NODE_URL setzt, hat alles Noetige bereits gesagt.
	// Die Snapshot-Adresse folgt daraus, und die Signieradresse steht in der
	// Antwort desselben Knotens.
	//
	// ZUR VERTRAUENSFRAGE: beides vom selben Peer zu holen klingt danach, die
	// Signaturpruefung zu entwerten -- sie prueft dann ja gegen eine Adresse,
	// die derselbe Peer genannt hat. Das ist hier vertretbar, weil dieser
	// Knoten ohnehin JEDEN Block von genau diesem Peer bezieht: wer ihm einen
	// falschen Snapshot unterschieben kann, kann ihm auch falsche Bloecke
	// schicken. Die Ableitung schafft keine neue Angriffsflaeche, sie macht
	// nur sichtbar, worauf das Vertrauen ohnehin beruht. Wer es enger will,
	// setzt BOOTSTRAP_SIGNER weiterhin selbst -- ein gesetzter Wert wird
	// niemals ueberschrieben.
	if os.Getenv("BOOTSTRAP_SNAPSHOT_URL") == "" && freshNodeBootstrap && !resyncMode {
		if abgeleitet := schnappschussAdresseAusPeer(); abgeleitet != "" {
			os.Setenv("BOOTSTRAP_SNAPSHOT_URL", abgeleitet)
			fmt.Printf("[BOOTSTRAP] Kein BOOTSTRAP_SNAPSHOT_URL gesetzt und dieser Knoten ist leer — abgeleitet aus dem konfigurierten Peer: %s\n", abgeleitet)
			if os.Getenv("BOOTSTRAP_SIGNER") == "" {
				if signer := signieradresseVomPeer(); signer != "" {
					os.Setenv("BOOTSTRAP_SIGNER", signer)
					fmt.Printf("[BOOTSTRAP] BOOTSTRAP_SIGNER ebenfalls von dort bezogen: %s (dieser Knoten bezieht von diesem Peer ohnehin jeden Block)\n", signer)
				} else {
					fmt.Println("[BOOTSTRAP] ⚠ Signieradresse liess sich beim Peer nicht abfragen — BOOTSTRAP_SIGNER bitte von Hand setzen")
				}
			}
		}
	}
	if bootstrapURL := os.Getenv("BOOTSTRAP_SNAPSHOT_URL"); bootstrapURL != "" && (freshNodeBootstrap || resyncMode) {
		// FIX 15: Validate URL scheme and host before fetching to prevent SSRF.
		parsedBootstrap, urlErr := url.Parse(bootstrapURL)
		if urlErr != nil || (parsedBootstrap.Scheme != "https" && parsedBootstrap.Scheme != "http") {
			fmt.Printf("[BOOTSTRAP] ✗ Refused: BOOTSTRAP_SNAPSHOT_URL must be an http or https URL (got %q)\n", bootstrapURL)
		} else if host := parsedBootstrap.Hostname(); isRFC1918OrLoopback(host) {
			fmt.Printf("[BOOTSTRAP] ✗ Refused: BOOTSTRAP_SNAPSHOT_URL must not point to a private/loopback address (got %q)\n", host)
		} else {
			expectedSigner := os.Getenv("BOOTSTRAP_SIGNER")
			if expectedSigner == "" {
				fmt.Println("[BOOTSTRAP] ✗ Refused: BOOTSTRAP_SIGNER must be set to the primary node's signing address (0x...)")
			} else if resyncMode {
				fmt.Printf("[RESYNC] RESYNC_FROM_SNAPSHOT=true — replacing local state from %s\n", bootstrapURL)
				if fertig, err := bc.ResyncFromSnapshotURL(bootstrapURL, expectedSigner); err != nil {
					fmt.Printf("[RESYNC] ✗ Resync failed: %v\n", err)
					// FIX (audit 2026-06-28 recheck 5, P1-3): surface this via
					// /api/health/combined instead of only a startup log line —
					// an operator checking health after the fact would otherwise
					// have no way to know the EVM mirror might be stale.
					chainState.SetBootstrapDegraded("resync failed — see the [RESYNC] lines in the node log")
				} else {
					resyncFertig = fertig
					stateImportSucceeded = true
					// Heal succeeded — clear any auto-heal flag so we don't resync
					// again on the next restart (the cooldown stamp set when the
					// flag was raised still guards against immediate re-triggering).
					chainState.ClearAutoResyncRequest()
					// FIX (P0, merge-reliability audit 2026-07-03): see
					// ClearProposerCircuitBreakers' own comment — stale
					// pre-resync breaker state otherwise keeps rejecting the
					// exact peer(s) this resync just re-established trust
					// with, recreating the deadlock the resync was meant to
					// resolve.
					bc.ClearProposerCircuitBreakers()
					// FIX (durable fix, 2026-07-03): fetch, verify, and persist
					// the real block at the snapshot's own height from the
					// primary as a trusted checkpoint (see SeedTrustedCheckpoint's
					// own comment) so RefreshBootHeightAfterSnapshotImport below
					// can resume from there instead of walking the entire chain
					// from genesis. PRIMARY_NODE_URL, not bootstrapURL
					// (BOOTSTRAP_SNAPSHOT_URL points at /api/snapshot, not a base
					// URL /api/block can be appended to). Best-effort: on any
					// failure this just falls back to the existing genesis walk,
					// never blocks or fails the resync itself.
					bc.SeedTrustedCheckpoint(os.Getenv("PRIMARY_NODE_URL"))
				}
			} else {
				fmt.Printf("[BOOTSTRAP] Fresh node — importing state from %s\n", bootstrapURL)
				if err := chainState.ImportSnapshotFromURL(bootstrapURL, expectedSigner); err != nil {
					fmt.Printf("[BOOTSTRAP] ✗ Import failed: %v\n", err)
					chainState.SetBootstrapDegraded("snapshot import failed — see the [BOOTSTRAP] lines in the node log")
				} else {
					// FIX (durable fix, 2026-07-04 — permanent fix for new-node
					// onboarding, explicit user requirement: this must work
					// reliably for non-technical operators too): a brand-new
					// node used to get ONLY the account-state benefit of this
					// checkpoint mechanism (the resync branch above calls
					// SeedTrustedCheckpoint; this one never did) — leaving it
					// to either walk the ENTIRE chain history from genesis via
					// doSyncOnce (potentially hundreds of thousands of blocks,
					// one HTTP page at a time) or fall back to
					// BridgeHistoricalGap's synthetic-checkpoint-stub trust
					// mode below, neither of which is the fast, verified path
					// a resyncing node already gets. There is no reason a
					// FIRST-TIME join should be worse than a resync: both
					// start from zero local block history and both have the
					// exact same primary snapshot available to seed from.
					// stateImportSucceeded=true below makes
					// RefreshBootHeightAfterSnapshotImport treat this exactly
					// like a successful resync (seed dag.blocks/tips from the
					// checkpoint instead of genesis-only) — a fresh node's
					// dag.blocks/tips are genesis-only anyway at this point,
					// so this is strictly an upgrade, never a behavior change
					// for anything already working.
					stateImportSucceeded = true
					bc.SeedTrustedCheckpoint(os.Getenv("PRIMARY_NODE_URL"))
				}
			}
		}
	} else if resyncMode {
		fmt.Println("[RESYNC] ✗ Resync requested, but BOOTSTRAP_SNAPSHOT_URL is not set — keeping the local state")
		chainState.SetBootstrapDegraded("resync requested, but no snapshot source is set")
	}
	// FIX (2026-06-28, root cause of Contabo VPS's permanent post-resync
	// catch-up failure): bc was constructed above (before this whole
	// bootstrap/resync block ran) from whatever max_block_height existed in
	// the DB at that time — 0, on a freshly wiped DB. ImportSnapshotFromURL/
	// ResyncFromSnapshotURL just wrote the real height into the DB, but the
	// already-constructed bc never re-reads it on its own. Without this
	// call, bc.StartHTTPBlockSync below starts paging from height 0 and
	// walks the ENTIRE historical block backlog one HTTP page at a time —
	// see RefreshBootHeightAfterSnapshotImport's own comment for why that's
	// what caused the orphan-buffer abandonment storm during a large catch-up.
	if err := bc.RefreshBootHeightAfterSnapshotImport(stateImportSucceeded); err != nil {
		fmt.Printf("✗ FATAL: could not read the block height from chain_config: %v — exiting so the process supervisor restarts cleanly; what to do: docs/KNOTEN_EINRICHTEN.md\n", err)
		os.Exit(1)
	}

	// Bridge permanent historical gaps unconditionally on every startup.
	// A node may be stuck below bootHeight not only after a fresh RESYNC
	// but also after any restart where the gap pre-dates this run (e.g. a
	// secondary node stuck at dag.height=395, bootHeight=45361 because a
	// previous primary RESYNC wiped blocks 396-44367 from the network).
	// BridgeHistoricalGap returns immediately if bootHeight is within 100
	// blocks of dag.height, so calling it unconditionally is cheap.
	if pURL := strings.TrimRight(keeper.NormalizeNodeURL(os.Getenv("PRIMARY_NODE_URL")), "/"); pURL != "" {
		bc.BridgeHistoricalGap([]string{pURL})
	}
	resyncFertig()
	bc.UnfertigeBloeckeNachholen()

	// One-time cleanup: convert any tUSD stranded in the fee-distribution
	// pool addresses (from swaps predating distributeSwapFeeCtx's tUSD->AEQ
	// conversion step) into AEQ. See MigrateStrandedPoolTUsdFeesV1's own
	// comment. Self-gating (chain_config flag + per-pool balance check), so
	// safe to call unconditionally on every startup.
	chainState.MigrateStrandedPoolTUsdFeesV1()

	// pool_lesen in /api/health/combined: Ein Neustart setzt die Zahlen auf 0.
	// Einmal lesen (hoechstens poolLeseFrist lang), damit eine rote Wache nicht
	// allein durch den Neustart gruen wird (H6 der Nachpruefung von #823).
	chainState.PoolLesenBeimStart()

	// Save price snapshots every 30 seconds so the chart interval buttons
	// (1m/5m/30m/1h/4h) show meaningful historical data even without swaps.
	keeper.SafeGoroutine("SavePriceSnapshot-ticker", func() {
		ticker := time.NewTicker(30 * time.Second)
		for range ticker.C {
			// FIX (P0-3, beta-launch audit 2026-07-05): recover per-tick — see keeper.SafeCall's comment.
			keeper.SafeCall("SavePriceSnapshot-tick", chainState.SavePriceSnapshot)
		}
	})

	// HTTP Block Sync between nodes.
	// SELF_URL must be set to this node's own public URL so the sync loop
	// can exclude it from the peer list — without this, a node would try to
	// sync from itself and generate spurious hash-mismatch rejections.
	selfURL := os.Getenv("SELF_URL")
	if selfURL == "" {
		// P2-09 (audit): defaulting to "https://aequitas.digital" when SELF_URL
		// is unset caused secondary nodes that forgot the env var to register as
		// the primary domain — overwriting the primary's peer record and making
		// the real primary invisible to the network.  Now: if SELF_URL is not
		// set, run in isolated mode (no peer registration, no sync goroutine
		// started).  The node can still accept inbound connections and produce
		// blocks; it just won't actively register with any primary.
		fmt.Println("[WARN] SELF_URL not set — running in isolated mode (no peer registration). Set SELF_URL to this node's public URL to participate in peer discovery.")
	}
	// FIX: Railway's RAILWAY_PUBLIC_DOMAIN variable (commonly used to set
	// SELF_URL, e.g. SELF_URL=${{RAILWAY_PUBLIC_DOMAIN}}) never includes a
	// scheme — it's just "myservice.up.railway.app". A scheme-less SELF_URL
	// fails isAllowedPeerURL's "must be public HTTPS" check, so the primary
	// rejects this node's peer registration entirely (silently — the node
	// itself prints nothing wrong, only the PRIMARY's logs show "URL
	// rejected"). Confirmed in production: a secondary's SELF_URL kept
	// reverting to the bare hostname even after manually adding "https://"
	// in Railway's UI. Normalize here instead of fighting that — any
	// SELF_URL without an http(s) scheme gets "https://" prepended.
	selfURL = keeper.NormalizeNodeURL(selfURL)
	// Leave evidence in the log BEFORE a memory-related restart, not after.
	// The primary has restarted under load repeatedly and the cause was never
	// established: the node reported nothing about its own heap, and reading
	// Railway's container logs needs an API token this repository does not
	// have. A process that is OOM-killed writes nothing on its way out by
	// definition, so the only evidence that can ever exist is what it logged
	// while still running. See StartHeapWatcher (runtime_health.go); a full
	// snapshot is also exposed on /api/health/combined.
	keeper.StartHeapWatcher()
	bc.StartHTTPBlockSync(selfURL)
	// Rotierender Leiter (leitung.go): nur mit AEQUITAS_LEITUNG=an, sonst
	// bleibt das Annahme-Tor wie bisher bei ANNAHME_ROLLE.
	keeper.StarteLeitung(bc, chainState, selfURL)
	// Die echte Hoehe jedes Peers regelmaessig fragen. Hier und nicht in
	// StartDivergenceAutoHeal: die Bremse arbeitet auch auf einem Knoten ohne
	// eingeschaltete Selbstheilung, und ohne diese Abfrage rechnet sie mit
	// einer Zahl aus dem Sync-Zyklus, die keine Peer-Hoehe ist. Siehe
	// peer_hoehe_echt.go.
	bc.StartePeerHoehenAbfrage()
	// Ruempfe alter Bloecke aus dem Speicher-DAG nehmen -- siehe
	// dag_ausduennen.go. Ohne das stand der Heap bei 7.000er-Bloecken am
	// GOMEMLIMIT, und der Garbage Collector bremste beide Knoten.
	bc.StarteAusduennen()
	bc.StarteDivergenzWaechter()
	// Annahme an die Blockleistung koppeln -- siehe rueckstau_grenze.go.
	bc.StarteRueckstauMesser()
	// Recover automatically from sustained divergence (opt-in, secondary-only)
	// — see StartDivergenceAutoHeal. Started after sync so a healthy node has a
	// chance to converge first and never trips the monitor.
	// PrimarySeedURL (not the raw PRIMARY_NODE_URL env var): a zero-config
	// node has no PRIMARY_NODE_URL set by design (see seedURLs' comment), but
	// still needs a real peer to compare against for the isolated-fork
	// self-check below — this resolves the same PRIMARY_NODE_URL /
	// PRIMARY_NODE_URLS / public-default fallback peer discovery uses,
	// instead of silently disabling the check for exactly the newcomer setup
	// the project is designed around.
	bc.StartDivergenceAutoHeal(os.Getenv("BOOTSTRAP_SNAPSHOT_URL"), os.Getenv("BOOTSTRAP_SIGNER"),
		keeper.PrimarySeedURL(selfURL))
	// Re-offer our own tips to peers while we cannot produce. After a restart
	// this node's last block was never broadcast (the process died before it
	// could be), so no peer knows it exists and none can merge it -- and
	// merging it ourselves needs a block we are not allowed to produce. See
	// tip_reannounce.go. Started next to the auto-heal for the same reason:
	// both only matter once a node is already in trouble.
	bc.StartTipReannouncer()
	p2pNode.Start()
	bc.ReconstructState(chainState)

	// Humans register natively via the V7 contract (see register.go) and are
	// reconstructed from blockchain transactions above via ReconstructState.
	// An old Sepolia-polling sync (humanKeeper.StartSync(), in the now-removed
	// sync.go) used to inject placeholder "sepolia_human_N" entries into the
	// keeper on every tick — exactly the fake registrations that were
	// deliberately removed earlier in this project. That code path is gone
	// now, not just disabled, so it can't be accidentally re-enabled.

	multiaddr := p2pNode.GetMultiaddr()
	fmt.Println("── Share this address to join network ───")
	fmt.Printf("%s\n", multiaddr)
	fmt.Println()

	// REVERTED: block production was temporarily gated to the primary only
	// (PRIMARY_NODE_URL check) as a workaround for secondaries' self-produced
	// blocks going nowhere and permanently forking their local chain. The
	// actual root cause was a stale hardcoded P2P bootstrap address (see
	// BootstrapNode in p2p.go) — every node's P2P bootstrap dial timed out
	// forever, so BroadcastBlock had no connected peers to send to. Gating
	// production defeats the entire point of a BlockDAG, which is meant to
	// scale via MULTIPLE validators producing in parallel and merging — not
	// funnel everything through one proposer like a plain linear chain. With
	// the bootstrap address fixed, every node produces its own blocks again;
	// genuine multi-parent merges in the DAG are the expected, healthy
	// outcome of concurrent production, not a bug to engineer away.
	fmt.Println("── Starting Block Production ────────────")
	keeper.SafeGoroutine("block-production-ticker", func() {
		// Align to the nearest BLOCK_TIME boundary on the wall clock so that
		// every validator node fires its ticker within NTP accuracy (~10–50ms)
		// of all other nodes. Without alignment, two independent tickers started
		// at random times are offset by up to BLOCK_TIME/2 on average and almost
		// never fire simultaneously — blocks arrive sequentially and the DAG
		// degenerates to a linear chain with 1-parent blocks only. With wall-clock
		// alignment, both validators produce within <50ms of each other on every
		// tick: the propagation delay (~100ms) means each node's block arrives at
		// its peer just AFTER the peer already committed to producing its own block
		// for that tick — creating two concurrent tips at the same height, which
		// the next tick's ProduceBlock merges into a 2-parent block. This turns
		// GHOSTDAG concurrent production from a probabilistic ~10% event into the
		// default steady-state behavior.
		alignDelay := time.Until(time.Now().Truncate(BLOCK_TIME).Add(BLOCK_TIME))
		time.Sleep(alignDelay)
		// FIX (SCALING_ARCHITECTURE.md Phase 9 cadence follow-up, NOT
		// staging-validated — see keeper.ProduceBlocksForTick's own doc
		// comment): default OFF, same explicit-operator-decision class as
		// BLOCK_TIME itself. When enabled, a validator whose mempool is
		// genuinely backlogged (its block came back completely full) produces
		// a few MORE blocks immediately within the same tick instead of
		// waiting for the next one — a per-validator decision, not a
		// network-wide coordinated change the way shortening BLOCK_TIME would
		// be (every other node, including ones that never set this, just
		// receives and merges however many blocks arrive, exactly as GHOSTDAG
		// already does today).
		multiBlockTick := os.Getenv("ENABLE_MULTI_BLOCK_TICK") == "1"
		if multiBlockTick {
			fmt.Println("⚠ ENABLE_MULTI_BLOCK_TICK=1 — up to", keeper.MaxExtraBlocksPerTick(), "extra block(s)/tick when backlogged. NOT staging-validated (multi-node consensus-timing change).")
		}
		// Verteilung neben dem Blockbau statt im Takt -- siehe
		// keeper/block_verteiler.go (29.09.2026: der Takt verbrachte den
		// Grossteil seiner Zeit mit JSON und gzip, und verpasste Ticks fielen
		// weg).
		verteiler := keeper.NeuerBlockVerteiler(func(block *keeper.Block) {
			p2pNode.BroadcastBlock(block)
			bc.HTTPBroadcastBlock(block) // HTTP push for peers where port 4001 is firewalled
			fmt.Printf("[Block #%d] Hash: %s... | Humans: %d | Time: %s\n",
				block.Height,
				block.Hash[:16],
				block.Humans,
				time.Unix(block.Timestamp, 0).Format("15:04:05"),
			)
		})
		keeper.SetzeBlockVerteiler(verteiler)
		ticker := time.NewTicker(BLOCK_TIME)
		for range ticker.C {
			// FIX (P0-3, beta-launch audit 2026-07-05): recover per-tick — see
			// keeper.SafeCall's comment. This is the block-production heartbeat: a
			// panic here without per-tick recovery would crash the entire node
			// (Go: any unrecovered panic in any goroutine kills the whole process),
			// stopping ALL block production, not just degrading this one tick.
			keeper.SafeCall("block-production-tick", func() {
				tickStart := time.Now() // ongoing health check — feeds the slow-tick warning below
				var blocks []*keeper.Block
				if multiBlockTick {
					blocks = bc.ProduceBlocksForTick()
				} else if block := bc.ProduceBlock(); block != nil {
					blocks = []*keeper.Block{block}
				}
				if len(blocks) == 0 {
					return // catch-up gate — skip this tick
				}
				bauDauer := time.Since(tickStart)
				verteiler.Verteile(blocks)
				if len(blocks) > 1 {
					fmt.Printf("[BLOCK] produced %d blocks this tick (backlog-driven, ENABLE_MULTI_BLOCK_TICK)\n", len(blocks))
				}
				if tickDur := time.Since(tickStart); tickDur > 500*time.Millisecond {
					fmt.Printf("[BLOCK] ⏱ Full tick (ProduceBlock+broadcast) took %s for %d block(s), last #%d (bauen %s, einreihen %s)\n",
						tickDur, len(blocks), blocks[len(blocks)-1].Height, bauDauer, tickDur-bauDauer)
				}
			})
		}
	})

	fmt.Println("── Starting Daily Pool Distributions ───")
	// FIX (P0, independent audit recheck 2026-06-27): the comment this replaced
	// claimed TryLockDistribution's PostgreSQL CAS lock "ensures only ONE node
	// actually executes" — that's false. Each node has its OWN, separate
	// Postgres database (by design — see CLAUDE.md/AGENTS.md architecture
	// notes), so the CAS lock only ever prevents the SAME node re-running
	// within 24h. It provides ZERO cross-node coordination. Every node was
	// independently winning its own local lock and running the full
	// distribution (UBI + validator pool + LP pool + escrow) on its own
	// state, then ALSO replaying the one TX that existed (ubi_distribution)
	// on top — multiplying distribution by however many nodes are running.
	// FIX 11: Create a cancellable context for the distribution goroutine so
	// it can be cleanly stopped on node shutdown.
	distCtx, distCancel := context.WithCancel(context.Background())
	_ = distCancel // called in shutdown handler below
	// Quantengeld Variante W, Dienst der Validatoren (quanten_w_validator.go):
	// nur mit Signierschluessel; schlafend bis zum Stichtag von W.
	if err := chainState.StarteQuantenWDienst(distCtx, bc.GetSigningKey(), fmt.Sprintf("http://127.0.0.1:%d", apiPort()), bc.Height, bc.QuantenWBlockZeit, bc.QuantenWNachbarn); err != nil {
		fmt.Printf("⚠ Quantengeld-W-Dienst nicht gestartet: %v\n", err)
	}
	// FIX 6: distDone is closed when the goroutine exits so the shutdown handler
	// can wait for any in-progress distribution to finish before the process exits.
	distDone := make(chan struct{})
	keeper.SafeGoroutine("daily-distribution", func() {
		ctx := distCtx
		defer close(distDone)
		berlin, err := time.LoadLocation("Europe/Berlin")
		if err != nil {
			berlin = time.FixedZone("CET", 2*60*60) // CEST fallback (summer, UTC+2)
		}

		// Die letzte AUSGEFUEHRTE Runde, nicht last_ubi_at: das rueckt nur bei
		// einer Auszahlung vor, und mit leeren Toepfen galt sonst jede Runde
		// nach jedem Neustart als ueberfaellig (verteilung_zeitplan.go).
		// Laesst sie sich nicht lesen (Fehler der eigenen Datenbank), plant
		// der Planer wie ein neuer Knoten: der naechste 20:00-Termin, der
		// mindestens eine Stunde hin ist, nie "ueberfaellig, sofort".
		lastAt, lesefehler := chainState.LetzteVerteilungsrunde()
		if lesefehler != nil {
			fmt.Printf("[POOLS] Letzte Runde nicht lesbar, plane den naechsten Termin: %v\n", lesefehler)
			lastAt = 0
		}
		firstTarget := computeFirstUBITarget(lastAt, time.Now(), berlin)

		firstDelay := time.Until(firstTarget)
		chainState.SetNextUBIAt(firstTarget.Unix())
		fmt.Printf("[POOLS] Next distribution at %s Berlin time (in %s)\n",
			firstTarget.In(berlin).Format("02.01. 15:04:05"), firstDelay.Round(time.Minute))

		for {
			// FIX 11: Use a select so the goroutine unblocks on shutdown.
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Until(firstTarget)):
			}
			// Decentralized distribution: every node is eligible to trigger the
			// daily round. Three dedup layers prevent double-credit:
			//  1. TryLockDistribution: cross-node guard reads last_ubi_at (set by
			//     TX replay) — if another node already ran this round and its block
			//     propagated, this node returns false immediately. Intra-node CAS
			//     on distribution_lock_at prevents the goroutine firing twice.
			//  2. distributionSyncHealthIssue: nodes with incomplete history skip
			//     rather than distribute with wrong validator reward weights.
			//  3. replayTransactions pre-pass: when replaying a block from a
			//     competing node, skips all distribution TXs if last_ubi_at is
			//     within 24h of the block's DistributionAt (same-round window).
			//
			// Set DISTRIBUTION_ENABLED=false to opt a specific node out.
			//
			// FIX (P0-3, beta-launch audit 2026-07-05): wrapped in keeper.SafeCall — a
			// panic partway through a distribution round must not silently end every
			// future round of UBI/validator/LP distribution for the rest of this
			// node's uptime (worse than a crash: nothing else would notice).
			keeper.SafeCall("daily-distribution-round", func() {
				retrySoon := false
				// ubiAt ist die DistributionAt der Runde. Gesetzt erst unter
				// der Produktionspause, nach dem Warten auf dag.mu: so liegt
				// sie nahe an der Blockzeit, und RunDailyDistributionAtomic
				// prueft genau diesen Wert unter cs.mu noch einmal gegen den
				// Mindestabstand (verteilung_zeitplan.go). Die Pruefung hier
				// davor ist nur die Vorauswahl fuer den Zeitplan.
				var ubiAt int64
				var abstandZiel time.Time
				// lnZiel: die Runde wartet auf offene Lebensnachweise und die
				// Annahme ist kurz angehalten (#412, Befund 4) -- dann gleich
				// wieder versuchen, innerhalb des Halts.
				var lnZiel time.Time
				if os.Getenv("DISTRIBUTION_ENABLED") == "false" {
					fmt.Println("[POOLS] Distribution disabled on this node (DISTRIBUTION_ENABLED=false)")
					keeper.RecordDistributionOutcome("skipped", "DISTRIBUTION_ENABLED=false on this node")
				} else if keeper.BeobachterModus() {
					// Ein Beobachter verteilt nie selbst, er spielt die Runde
					// des Erzeugers nach -- sonst ueberspraenge er dessen Runde
					// und rechnete seine eigene nach (Pruefung von #322,
					// LOW-4). Auch vor TryLockDistribution: nichts sperren.
					keeper.RecordDistributionOutcome("skipped", "observer (AEQUITAS_BEOBACHTER)")
				} else if syncIssue := distributionSyncHealthIssue(bc); syncIssue != "" {
					// FIX (scale audit, SPOF): DistributeValidatorsPool weights every
					// validator's reward by registered_nodes.blocks_produced read from
					// THIS node's own local Postgres database (state.go) — there is no
					// cross-node reconciliation. If this node's own view of the chain is
					// known to be incomplete (active synthetic-checkpoint stubs means it
					// is trusting a placeholder instead of real history for at least one
					// span of blocks; degraded means a prior persistence failure left
					// memory ahead of what's durably saved), distributing now would
					// silently under-credit -- or in the synthetic-checkpoint case,
					// possibly never even SEE -- whatever validator produced blocks in
					// the gap this node doesn't actually have. Skip this round rather
					// than confidently distribute wrong amounts; the next scheduled
					// round re-checks.
					//
					// FIX (durable fix, 2026-07-03): "the next scheduled round re-checks"
					// used to be a false promise -- the unconditional
					// nextDaily20(time.Now()) below always resolves to TOMORROW at this
					// point in the cycle (now is right at today's slot), so a single
					// transient health hiccup exactly at 20:00 cost a full day's delay
					// with no same-day retry, contradicting this comment's own claim.
					// retrySoon makes the promise true: re-check in
					// distributionHealthRetryInterval instead of waiting for tomorrow.
					// Does NOT consume TryLockDistribution's 24h window (the check runs
					// before attempting the lock either way), so a node that heals
					// mid-day distributes that same day instead of missing it entirely.
					fmt.Printf("[POOLS] ✗ Skipping distribution this round: %s — will re-check in %s\n", syncIssue, distributionHealthRetryInterval)
					keeper.RecordDistributionOutcome("skipped", syncIssue)
					retrySoon = true
				} else if grund := chainState.SystemauftraegeHier(); grund != "" {
					// Stufe 2 (zustaendigkeit.go): die Verteilung belastet die
					// Toepfe, und die gehoeren im verteilten Term dem Leiter.
					// Ein anderer Knoten, der gleichzeitig verteilte, zahlte
					// doppelt aus denselben Toepfen. Bald erneut pruefen: der
					// Leiter wechselt.
					fmt.Printf("[POOLS] Verteilung nicht hier: %s — erneute Pruefung in %s\n", grund, distributionHealthRetryInterval)
					keeper.RecordDistributionOutcome("skipped", grund)
					retrySoon = true
				} else if grund, pruefbar := func() (string, bool) {
					// Mindestabstand (Erzeuger): jeder nachspielende Knoten
					// verwirft eine Runde < 24 h nach seiner letzten Marke
					// (distributionRoundToSkip). Fail-closed: Marken nicht
					// lesbar -> keine Runde in diesem Takt.
					frei, err := chainState.VerteilungAbstandFreiAb()
					if err != nil {
						// Fehlertext nur ins Log: der Grund steht oeffentlich
						// in /api/health/combined.
						fmt.Printf("[POOLS] Mindestabstand nicht pruefbar: %v\n", err)
						return "Mindestabstand nicht pruefbar, keine Runde (Details im Knotenlog)", false
					}
					if keeper.VerteilAbstandErlaubt(time.Now().Unix(), frei) {
						return "", true
					}
					if t, ok := keeper.VerteilAbstandWiederholung(frei, time.Now(), berlin); ok {
						abstandZiel = t
					}
					return fmt.Sprintf("Mindestabstand: die letzte Runde liegt noch keine 24 h zurueck (frei ab %s)",
						time.Unix(frei, 0).In(berlin).Format("02.01. 15:04:05")), true
				}(); grund != "" {
					fmt.Printf("[POOLS] Verteilung jetzt nicht: %s\n", grund)
					keeper.RecordDistributionOutcome("skipped", grund)
					if !pruefbar {
						retrySoon = true
					}
				} else if grund, nachweiseOffen := chainState.LebensnachweiseOffenGrund(time.Now().Unix()); grund != "" {
					// Lebensnachweis (#410, lebensnachweis_runde.go): erst wenn
					// jeder angewandte Nachweis in einem Block steht -- VOR der
					// Tagessperre, sonst fiele der Tag aus. Bald erneut pruefen:
					// die Nachweise kommen mit dem naechsten Block.
					fmt.Printf("[POOLS] Verteilung jetzt nicht: %s\n", grund)
					keeper.RecordDistributionOutcome("skipped", grund)
					retrySoon = true
					// Nur offene Lebensnachweise lassen die Runde rutschen --
					// nur dann die Annahme kurz anhalten (#412, Befund 4).
					if nachweiseOffen && chainState.LebensnachweisAnnahmeHalten(time.Now().Unix()) {
						lnZiel = time.Now().Add(keeper.LebensnachweisHaltWiederholung)
					}
				} else if gewonnen, sperreFehler := chainState.TryLockDistribution(); sperreFehler != nil {
					// Die Sperre liess sich nicht pruefen oder nicht setzen
					// (Fehler der eigenen Datenbank): keine Runde und keine
					// Meldung "lief anderswo". Bald erneut pruefen; dann
					// entscheidet die Sperre.
					fmt.Printf("[POOLS] Verteilung jetzt nicht: %v\n", sperreFehler)
					keeper.RecordDistributionOutcome("skipped", "distribution lock could not be checked (database error)")
					retrySoon = true
				} else if gewonnen {
					// FIX (audit3, P0 #3): the entire distribution round — UBI, validator
					// pool, LP pool, escrow move/release, AND every resulting outbox TX —
					// now runs as ONE all-or-nothing DB transaction via
					// RunDailyDistributionAtomic (state.go). The previous version ran each
					// sub-step as its own immediately-committing operation and only
					// serialized them against ProduceBlock's ticker via
					// WithBlockProductionPaused — that closed the block-timing race but
					// never made the mutations and their outbox TXs atomic with each other:
					// a crash or DB error between any mutation and its SavePendingTx call
					// still produced state no other node could ever replay, and an outbox
					// failure was only ever logged as an ALERT with an in-memory fallback,
					// never rolled back. WithBlockProductionPaused is kept wrapping this
					// call as defense-in-depth (it blocks ProduceBlock from even starting
					// tip/parent selection during this window, not just the cs.mu-guarded
					// part RunDailyDistributionAtomic itself already serializes against).
					bc.WithBlockProductionPaused(func() {
						ubiAt = time.Now().Unix()
						if err := chainState.RunDailyDistributionAtomic(ubiAt); err != nil {
							fmt.Printf("[POOLS] ✗ Distribution FAILED and was fully rolled back: %v\n", err)
							keeper.RecordDistributionOutcome("failed", keeper.VerteilungFehlerOeffentlich(err))
							// Ein Lebensnachweis kam zwischen Vorpruefung und
							// Runde (#410): die Runde ist zurueckgerollt und hat
							// nicht stattgefunden -- Sperre freigeben und bald
							// wiederholen, statt den Tag ausfallen zu lassen.
							if errors.Is(err, keeper.ErrLebensnachweiseOffen) {
								if lErr := chainState.VerteilungsSperreLoesen(); lErr != nil {
									fmt.Printf("[POOLS] ✗ Tagessperre nicht freigegeben: %v\n", lErr)
								} else {
									// Ob angehalten wird, entscheidet die
									// naechste Vorpruefung (nur bei offenen
									// Lebensnachweisen, nie bei Lesefehlern).
									retrySoon = true
								}
								return
							}
							chainState.LebensnachweisAnnahmeFreigeben()
							return
						}
						chainState.LebensnachweisAnnahmeFreigeben()
						fmt.Printf("[POOLS] ✓ Distribution done at %s\n", time.Now().In(berlin).Format("02.01. 15:04:05"))
						keeper.RecordDistributionOutcome("ran", "round executed; UBI: "+keeper.LetztesUBIErgebnis())
					})
				} else {
					fmt.Printf("[POOLS] Distribution already ran within the last 24h on this or another node — skipping\n")
					keeper.RecordDistributionOutcome("ran_elsewhere", "distribution lock held: the last round (this or another node) is less than 23h55m old")
					// Lief die letzte Runde GESTERN, nur spaeter als 20:00 (ein
					// Retry wegen Sync oder fehlender Lease, Pruefung von #354),
					// ist sie noch keine 23 h 55 min her -- ohne erneute Pruefung
					// fiele der heutige Tag ganz aus. Also bald wieder pruefen,
					// bis die Frist um ist. Lief sie heute, gilt morgen.
					//
					// Gemessen an der letzten AUSGEFUEHRTEN Runde und nur, wenn
					// die Sperre bis kurz nach dem Termin frei wird -- sonst lag
					// die letzte Runde weit neben 20:00, und Nachholen hielte sie
					// dort fest (verteilung_zeitplan.go).
					//
					// Laesst sich eine der beiden Marken nicht lesen, bald
					// erneut pruefen: Die Sperre entscheidet dann selbst und
					// schliesst bei einem Lesefehler ab.
					letzteRunde, fehlerRunde := chainState.LetzteVerteilungsrunde()
					sperreAb, fehlerSperre := chainState.VerteilungsSperreAb()
					if fehler := errors.Join(fehlerRunde, fehlerSperre); fehler != nil {
						fmt.Printf("[POOLS] Zeitplan nicht lesbar, pruefe bald erneut: %v\n", fehler)
						retrySoon = true
					} else if keeper.VerteilungBaldNachholen(letzteRunde, sperreAb, time.Now(), berlin) {
						retrySoon = true
					}
				}
				if !abstandZiel.IsZero() {
					firstTarget = abstandZiel
				} else if !lnZiel.IsZero() {
					firstTarget = lnZiel
				} else if retrySoon {
					firstTarget = time.Now().Add(distributionHealthRetryInterval)
				} else {
					firstTarget = nextDaily20(time.Now(), berlin)
				}
				chainState.SetNextUBIAt(firstTarget.Unix())
				fmt.Printf("[POOLS] Next distribution at %s Berlin time\n", firstTarget.In(berlin).Format("02.01. 15:04:05"))
			})
		}
	})

	// Register this node's operator wallet so it participates in validator
	// pool distributions. Any node that sets NODE_OPERATOR_WALLET gets
	// included automatically — no code change needed when new nodes join.
	if wallet := os.Getenv("NODE_OPERATOR_WALLET"); wallet != "" {
		if warn := chainState.ValidateNodeOperatorWallet(wallet); warn != "" {
			fmt.Printf("[NODE] ERROR: %s\n", warn)
			fmt.Println("[NODE] NODE_OPERATOR_WALLET rejected — complete biometric registration first")
			// Do NOT register — only verified humans receive validator rewards
		} else {
			chainState.RegisterNode(wallet)
		}
	} else {
		fmt.Println("[NODE] NODE_OPERATOR_WALLET not set — this node won't receive validator rewards")
	}

	fmt.Println("╔════════════════════════════════════════╗")
	fmt.Println("║     Aequitas Node Running ✓            ║")
	// FIX (2026-07-05 audit finding): this was a hardcoded "every 1 second" —
	// the exact same staleness pattern found and fixed everywhere else
	// tonight (/api/status's block_time, the explorer's "~6s" label): correct
	// only by coincidence with whatever BLOCK_TIME happened to be. Build the
	// line from the real constant and pad to match the box width above.
	prodMsg := "     Producing blocks every " + BLOCK_TIME.String()
	trailing := 40 - len(prodMsg)
	if trailing < 1 {
		trailing = 1
	}
	fmt.Printf("║%s%s║\n", prodMsg, strings.Repeat(" ", trailing))
	fmt.Println("╚════════════════════════════════════════╝")

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	// FIX 11: Signal the distribution goroutine to stop cleanly.
	distCancel()
	// FIX 6: Wait for the distribution goroutine to finish any in-progress work
	// before exiting. A 10-second timeout prevents hanging indefinitely.
	select {
	case <-distDone:
	case <-time.After(10 * time.Second):
		fmt.Println("[WARN] Distribution goroutine did not stop in 10 seconds — forcing exit")
	}
	// Den WAL-Rest nach Postgres schreiben: sonst blieb nach jedem geordneten
	// Beenden der Rest der letzten Flush-Takte liegen, und ein Start als
	// Beobachter (oder mit ausgeschaltetem WAL) sperrte danach (wal_rest.go,
	// Pruefung von #331, 2. Durchgang, Befund 3). Was waehrenddessen noch
	// angenommen wird, bleibt im WAL und wird beim naechsten Start eingespielt.
	chainState.FlushWALNow()
	// SCALING_ARCHITECTURE.md Phase 3: pool-address credits are flushed to
	// Postgres on a periodic background timer rather than synchronously per
	// transfer (see pool_flush.go) — a clean shutdown (SIGINT/SIGTERM, e.g.
	// every auto-deploy) is exactly the moment to flush any still-pending
	// credits one last time, so a routine restart never has to rely on the
	// bounded "eventually consistent" window that trade-off accepts for a
	// genuine crash.
	chainState.FlushPoolAccountsNow()
	// Eine Vorladung des Ausgangskorbs (vorlader.go) zurueckgeben -- sonst
	// laegen bei einem Redeploy unter Last bis zu einem Blockdeckel
	// Ueberweisungen beansprucht, aber in keinem Block, bis der Aufraeumer
	// sie nach 10 Minuten wieder oeffnet.
	bc.VorladungFreigeben()
	// Same reasoning as the pool-account flush above, for buffered EVM
	// transaction receipts (receipt_flush.go). These matter for a different
	// reason: getTransactionReceipt answers from in-memory maps that a restart
	// clears, so an unflushed receipt is exactly the row a wallet would need
	// after the restart and would not find. Vor dem Spiegel darunter: Der ist
	// nur Anzeige und kann bis zu seiner Frist warten; bricht ein harter Stopp
	// das ab, sind die Belege schon geschrieben.
	chainState.FlushTxReceiptsNow()
	// SCALING_ARCHITECTURE.md Phase 6: the same for the deferred EVM-mirror
	// sync (evm_mirror_flush.go) — a clean shutdown flushes any pending
	// balanceOf/isHuman/activity slot writes rather than leaving them to the
	// display-lag window.
	chainState.FlushEVMMirrorNow()
	fmt.Println("Node stopped.")
}

// distributionSyncHealthIssue returns a non-empty, human-readable reason if
// this node's view of the chain is not trustworthy enough to run daily pool
// distribution right now, or "" if it's safe to proceed. See its only call
// site (the distribution goroutine above) for why this matters: distribution
// weights validator rewards by THIS node's own locally-observed block
// counts, with no cross-node reconciliation.
func distributionSyncHealthIssue(bc *keeper.BlockDAG) string {
	if bc.IsDegraded() {
		return fmt.Sprintf("node is degraded (%s) — a prior persistence failure may have left this node's view of the chain incomplete", bc.DegradedReason())
	}
	// Only stubs ABOVE the trusted snapshot boundary mean this node's view is
	// genuinely incomplete relative to peers. A boundary stub (the signed-snapshot
	// start-of-history) is shared by the whole network — no node retains blocks
	// below it — so it does not make THIS node's block-count view uniquely
	// incomplete and must not block distribution forever. See
	// UnverifiedSyntheticCheckpointCount.
	if n := bc.UnverifiedSyntheticCheckpointCount(); n > 0 {
		return fmt.Sprintf("%d unverified synthetic-checkpoint stub(s) above the snapshot boundary still active — this node is trusting a placeholder instead of real history for at least one span of blocks", n)
	}
	// A node with peers configured but no successful peer sync in the last
	// hour is a red flag for isolation (e.g. every configured seed/peer
	// unreachable) -- distribution runs once a day, so an hour is a tight
	// bar relative to that cadence while still giving normal transient
	// connectivity blips (a redeploy, a brief network hiccup) comfortable
	// room to recover on their own well before the next scheduled round.
	// PRIMARY_NODE_URLS=keine: ausdruecklich der einzige Validator (seit dem
	// 24.09.2026 Contabo2). Es gibt niemanden, mit dem er sich abgleichen
	// koennte -- das Tor wuerde die taegliche Verteilung sonst fuer immer
	// sperren, obwohl nichts isoliert ist.
	if !keeper.KeineSeeds() && (os.Getenv("PRIMARY_NODE_URL") != "" || os.Getenv("PRIMARY_NODE_URLS") != "" || os.Getenv("PEER_NODES") != "") {
		last := bc.LastSuccessfulPeerSyncAt()
		if last == 0 {
			return "peers are configured but this node has never successfully synced a block from any of them — its view of the chain cannot be trusted yet"
		}
		if age := time.Since(time.Unix(last, 0)); age > time.Hour {
			return fmt.Sprintf("no successful peer sync in %s — this node may be isolated from the rest of the network", age.Round(time.Minute))
		}
	}
	// FIX (2026-07-08 incident): a "successful peer sync" above only proves
	// this node could reach a peer's HTTP API, not that it actually merged a
	// block FROM one — a node stuck self-only producing (circuit-breaker
	// lockout, an unresolved fork, mid-recovery from a resync) can keep
	// polling successfully while every fetched block gets orphaned. That
	// silently skews THIS node's registered_nodes.blocks_produced weights
	// (see IncrementBlockCount) and, worse, means it never SEES a peer's
	// last_ubi_at update either — so it can independently win
	// TryLockDistribution's race at the same 20:00 trigger a healthy peer
	// already used, producing two diverging canonical distributions neither
	// side's dedup catches. See IsIsolatedFromPeers' own comment for the
	// full incident this fixes.
	if bc.IsIsolatedFromPeers() {
		return "no genuine peer block merge recently — this node may be isolated even though peer connectivity otherwise looks fine"
	}
	return ""
}

// isRFC1918OrLoopback returns true if host is a loopback address or an
// RFC 1918 private-network address. Used to block SSRF via BOOTSTRAP_SNAPSHOT_URL.
func isRFC1918OrLoopback(host string) bool {
	ip := net.ParseIP(host)
	if ip == nil {
		// Not a bare IP - hostname; resolve it for the check.
		addrs, err := net.LookupHost(host)
		if err != nil || len(addrs) == 0 {
			return false // cannot resolve; let the HTTP client fail naturally
		}
		ip = net.ParseIP(addrs[0])
		if ip == nil {
			return false
		}
	}
	// FIX 9: Normalise IPv6-mapped IPv4 addresses (e.g. ::ffff:10.0.0.1) to their
	// IPv4 form so the RFC-1918 CIDR checks below match them correctly.
	// net.IP.To4() returns nil for a pure IPv6 address and a 4-byte slice for
	// both native IPv4 and IPv6-mapped IPv4 — exactly what we want here.
	if ip4 := ip.To4(); ip4 != nil {
		ip = ip4
	}
	if ip.IsLoopback() {
		return true
	}
	private := []string{
		"10.0.0.0/8",
		"172.16.0.0/12",
		"192.168.0.0/16",
		"169.254.0.0/16", // link-local
	}
	for _, cidr := range private {
		_, network, _ := net.ParseCIDR(cidr)
		if network != nil && network.Contains(ip) {
			return true
		}
	}
	return false
}

// schnappschussAdresseAusPeer bildet die Snapshot-Adresse aus dem bereits
// konfigurierten Peer. Siehe den Aufrufer dazu, warum ein frischer Knoten
// sonst gar nicht hochkommt.
func schnappschussAdresseAusPeer() string {
	roh := strings.TrimSpace(os.Getenv("PRIMARY_NODE_URL"))
	if roh == "" {
		// PRIMARY_NODE_URLS darf mehrere tragen -- der erste genuegt.
		if mehrere := strings.TrimSpace(os.Getenv("PRIMARY_NODE_URLS")); mehrere != "" {
			roh = strings.TrimSpace(strings.Split(mehrere, ",")[0])
		}
	}
	if roh == "" {
		return ""
	}
	u, err := url.Parse(strings.TrimSuffix(roh, "/"))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host + "/api/snapshot"
}

// signieradresseAntwortGrenze: so viele Byte liest signieradresseVomPeer
// hoechstens aus /api/status des Peers (wie antwortGrenzeStatus im keeper).
const signieradresseAntwortGrenze = 1 << 20

// signieradresseVomPeer fragt beim konfigurierten Peer nach, mit welcher
// Adresse er Bloecke signiert. Nur fuer den Erststart eines leeren Knotens;
// ein gesetztes BOOTSTRAP_SIGNER wird davon nie angefasst. Die Antwort liest
// es hoechstens signieradresseAntwortGrenze Byte weit; eine laengere oder
// abgebrochene Antwort ergibt "" wie eine unlesbare.
func signieradresseVomPeer() string {
	basis := schnappschussAdresseAusPeer()
	if basis == "" {
		return ""
	}
	statusURL := strings.TrimSuffix(basis, "/api/snapshot") + "/api/status"
	hc := &http.Client{Timeout: 15 * time.Second}
	resp, err := hc.Get(statusURL)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, signieradresseAntwortGrenze+1))
	if err != nil || len(body) > signieradresseAntwortGrenze {
		return ""
	}
	var st struct {
		Proposer  string `json:"proposer"`
		Validator string `json:"validator_address"`
		NodeAddr  string `json:"node_address"`
	}
	if json.NewDecoder(bytes.NewReader(body)).Decode(&st) != nil {
		return ""
	}
	for _, k := range []string{st.Proposer, st.Validator, st.NodeAddr} {
		if strings.HasPrefix(strings.ToLower(k), "0x") && len(k) == 42 {
			return k
		}
	}
	return ""
}
