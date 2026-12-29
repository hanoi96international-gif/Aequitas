package keeper

import (
	"context"
	"crypto/ecdsa"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/ethereum/go-ethereum/crypto"
)

// StateSnapshot is a complete, portable export of the Go-state needed to
// bootstrap a new node that has no PostgreSQL database of its own.
// It includes accounts, pool reserves, nullifiers, and bio-registration
// commitments — sufficient to validate new registrations, swaps, and
// transfers without access to the primary database.
// Version marks the snapshot schema version. P3-11: lets importers detect schema changes.
const SnapshotVersion = 1

type StateSnapshot struct {
	Version   int   `json:"version"`
	Timestamp int64 `json:"timestamp"`
	// Height is the producer's BlockDAG height at export time. A node that
	// bootstraps from this snapshot already reflects the cumulative effect
	// of every block up to and including this height — without recording
	// that cutoff, the importer's subsequent HTTP-SYNC catch-up (which
	// always starts from height 0, since dag.blocks is empty in memory
	// after any restart regardless of what the snapshot seeded into
	// cs.accounts) would replay those same historical blocks' transactions
	// a second time on top of the already-current imported balances —
	// silently double-applying every transfer/swap/registration that ever
	// happened before the snapshot was taken. See ImportSnapshotFromURL
	// and replayTransactions' use of "snapshot_import_height".
	Height             int64                     `json:"height"`
	Accounts           []*AccountState           `json:"accounts"`
	Pool               *PoolState                `json:"pool"`
	Nullifiers         map[string]string         `json:"nullifiers"`          // nullifier → wallet (sentinel 0x01 if wallet redacted)
	NullifiersRedacted bool                      `json:"nullifiers_redacted"` // true when wallet addresses replaced with sentinel (public tier)
	BioRegistrations   []SnapshotBioRegistration `json:"bio_registrations"`
	ChainConfig        map[string]string         `json:"chain_config,omitempty"` // critical timing keys for secondary state sync
	// Unternehmensregister (wirtschaft.go) -- Konsens, weil es die
	// Vermoegensgrenze entscheidet. Leer vor der Aktivierung.
	Unternehmen []*unternehmenEintrag `json:"unternehmen,omitempty"`
	// Treuhand-Zeilen (escrow_accounts) -- Konsens, seit sie in der StateRoot
	// stehen (treuhand_stateroot.go). omitempty: ohne Treuhand bleibt der
	// Snapshot byte-gleich, seine Signatur auch.
	Treuhand []SnapshotTreuhand `json:"treuhand,omitempty"`
	// Validator-Register (validator_register.go) -- Konsens, steht in der
	// StateRoot, sobald es Eintraege hat. omitempty wie Treuhand.
	Validatoren []SnapshotValidator `json:"validatoren,omitempty"`
	// Verlauf der Bindungen (validator_register.go, validator_verlauf) --
	// jede Zeile mit beiden Unterschriften. omitempty wie oben.
	ValidatorVerlauf []SnapshotValidator `json:"validator_verlauf,omitempty"`
	// Koepfe: ab dem Stichtag der Checkpoint-Transaktionen die Blockkoepfe
	// der letzten Minuten (snapshot_koepfe.go). omitempty: bisherige
	// Snapshots bleiben byte-gleich.
	Koepfe []SnapshotKopf `json:"koepfe,omitempty"`
	// QuantenNoten: die angemeldeten Quanten-Noten (quanten_geld.go, QG3:
	// eigene Tabelle, die Saetze stehen weiter in ChainConfig). Konsens --
	// das Register steht in der StateRoot. omitempty: ohne Noten bleibt der
	// Snapshot byte-gleich.
	QuantenNoten []quantenNoteEintrag `json:"quanten_noten,omitempty"`
	Signature    string               `json:"signature,omitempty"` // ECDSA over SHA256(JSON without this field)
}

type SnapshotBioRegistration struct {
	Commitment    string `json:"commitment"`
	WalletAddress string `json:"wallet_address"`
	BioHash       string `json:"bio_hash,omitempty"`
}

// ExportSnapshot captures the live Go-state and, if signingKey is non-nil,
// signs the JSON payload so consumers can verify authenticity. height must
// be the producer's current BlockDAG height (it's set here, before signing,
// rather than by the caller afterward, so it's covered by the signature
// like everything else in the snapshot) — see StateSnapshot.Height's
// comment for why the importer needs this cutoff.
//
// includeSensitive controls whether nullifier→wallet linkages and
// bio_registrations (commitment↔wallet↔txHash) are included.
//
// FIX (2026-06-28, SNAPSHOT_TOKEN redesign): these two fields are the only
// part of a snapshot that isn't already public-by-design (account
// balances, pool state, and config timing are all visible via the regular
// explorer API anyway). Bundling them into one bulk, anonymously-fetchable
// export is a much more convenient mass-correlation target than scraping
// the same associations one registration at a time out of historical
// blocks — that's what SNAPSHOT_TOKEN actually protects. To check
// registrations a bootstrapping node doesn't need either field:
// nullifier UNIQUENESS depends on the key being present in the map — see
// nullifierBenutzt (which does an EXISTS check, not wallet != ""). The
// public snapshot uses a sentinel wallet address so importing nodes write
// a non-zero value into the EVM usedNullifiers slot (the V7 contract
// treats zero address as "not used"). bio_registrations is
// explicitly non-consensus bookkeeping (doesn't affect StateRoot).
//
// Ein Knoten aus dem oeffentlichen Snapshot kennt aber zu keinem Nullifier
// darin die Wallet. Registrierungen prueft er richtig; einen Block, der die
// Wallet braucht (Umzug, Pfand, der Mensch hinter einer Ausgabe), kann er nicht
// rechnen und nimmt ihn nicht an (errNullifierOhneWallet). includeSensitive=true
// (token required) keeps the original full export for authoritative
// resync/recovery.
func (cs *ChainState) ExportSnapshot(signingKey *ecdsa.PrivateKey, height int64, includeSensitive bool) *StateSnapshot {
	return cs.ExportSnapshotMitHoehe(signingKey, func() int64 { return height }, includeSensitive)
}

// ExportSnapshotMitHoehe ist ExportSnapshot; die Hoehe liefert hoehe (die
// aktuelle Hoehe des BlockDAG). Sie wird direkt vor cs.mu gerufen, nach dem
// Warten auf Platz und Verbindung fuer die Nullifier (nullifierStandOeffnen).
// So liegt zwischen der Hoehe und dem Zustand unter der Sperre nicht mehr
// Zeit als ohne dieses Warten.
func (cs *ChainState) ExportSnapshotMitHoehe(signingKey *ecdsa.PrivateKey, hoehe func() int64, includeSensitive bool) *StateSnapshot {
	// cs.mu.Lock(), NICHT RLock -- der Snapshot muss ein Zustand zu EINEM
	// Zeitpunkt sein.
	//
	// # DER FEHLER, DEN DAS BEHEBT
	//
	// Hier stand RLock. Der WAL-Schnellpfad (transfer_wal.go) haelt fuer seine
	// Dauer aber EBENFALLS nur cs.mu.RLock() und verlaesst sich zur
	// Ausschliessung auf die Konten-Shards. Zwei Lesesperren schliessen
	// einander nicht aus: der Snapshot las also, waehrend Ueberweisungen
	// mitten hineinliefen, und lieferte einen ZERRISSENEN Zustand -- manche
	// Konten vor, manche nach derselben Ueberweisung.
	//
	// Live nachgewiesen am 02.09.2026. Ein Knoten resynct, meldet Erfolg, und
	// scheitert unmittelbar am naechsten Block:
	//
	//	[RESYNC] ✓ Replaced local state with 2037 accounts from snapshot
	//	[RESYNC] ✓ Seeded trusted checkpoint at height 5529871
	//	[AUTO-HEAL] ✓ In-process resync succeeded — no restart needed.
	//	[REPLAY] ✗ Transfer 0x86e1…: insufficient balance
	//	         (have 0.000000, need 0.000010) (block #5529872)
	//	         — rolling back whole block
	//
	// Das Konto hatte im Snapshot 0, obwohl der Block direkt danach daraus
	// ueberweist. Der Knoten weist den Block ab, kommt nie darueber hinaus,
	// sammelt Waisen und resynct erneut -- in denselben kaputten Zustand.
	// Das ist die Endlosschleife, die den Primary tagelang instabil gemacht
	// hat: nicht Langsamkeit, sondern ein Snapshot, der nie konsistent war.
	//
	// # WARUM DIE EXKLUSIVE SPERRE VERTRETBAR IST
	//
	// Ein Snapshot wird nur auf Anfrage erzeugt, nicht im Betrieb. Der
	// gesperrte Abschnitt ist ein Durchlauf ueber die Konten im Speicher --
	// bei den gemessenen 2.037 Konten Mikrosekunden --, mit Datenbank dazu
	// ein Rundgang zu ihr (festlegen, ein SELECT 1). Antwortet sie darauf
	// nicht, gibt festlegen nach snapshotFestlegenFrist auf: kein Snapshot,
	// die Sperre wird frei. Dafuer ist er dann das, was sein Name behauptet.
	//
	// defer: Der Abschnitt liest nur und kopiert. Nach einer Panik bleibt
	// kein halber Zustand, die Sperre wird nur frei.
	//
	// Nullifier: Mit Datenbank kommen sie aus der Tabelle nullifiers, im
	// Stand zum Zeitpunkt unter der Sperre (nullifierStand: Transaktion vor
	// der Sperre begonnen, unter ihr festgelegt, zuletzt gelesen). Ist die
	// Tabelle nicht lesbar, gibt es keinen Snapshot, wie bei Treuhand und
	// Validator-Register. Ohne Datenbank ist die Map cs.nullifiers die
	// Quelle; unter der Schreibsperre schreibt sie niemand.
	var (
		quantenNoten  []quantenNoteEintrag
		quantenWJetzt *quantenWStand
		accounts      []*AccountState
		pool          PoolState
		nullifiers    map[string]string
		stand         *nullifierStand
		standFehler   error
	)
	if cs.db != nil {
		s, err := cs.nullifierStandOeffnen()
		if err != nil {
			fmt.Printf("[SNAPSHOT] ✗ Nullifier-Tabelle nicht lesbar -- kein Snapshot: %v\n", err)
			return nil
		}
		defer s.schliessen()
		stand = s
	}
	height := hoehe()
	func() {
		cs.mu.Lock()
		defer cs.mu.Unlock()
		// Die Noten aus dem Speicher, zum selben Zeitpunkt wie die Konten (der
		// Topf, an dem ihr Wert haengt, ist eines davon).
		quantenNoten = append([]quantenNoteEintrag(nil), cs.quantenGeldJetzt().Noten...)
		// Ebenso das Register der Variante W (quanten_w_tabelle.go): steht in
		// der Tabelle, reist im Snapshot als ein Wert wie bisher.
		quantenWJetzt = cs.quantenWStandJetzt()
		accounts = make([]*AccountState, 0, cs.accounts.Len())
		cs.accounts.Range(func(_ string, acc *AccountState) bool {
			cp := *acc
			accounts = append(accounts, &cp)
			return true
		})
		if cs.pool != nil {
			pool = *cs.pool
		}
		if stand != nil {
			standFehler = stand.festlegen()
			return
		}
		nullifiers = make(map[string]string, len(cs.nullifiers))
		for k, v := range cs.nullifiers {
			nullifiers[k] = snapshotNullifierWallet(v, includeSensitive)
		}
	}()
	snapshotNachDerSperre()
	if standFehler != nil {
		fmt.Printf("[SNAPSHOT] ✗ Nullifier-Tabelle nicht lesbar -- kein Snapshot: %v\n", standFehler)
		return nil
	}

	snap := &StateSnapshot{
		Version:            SnapshotVersion,
		Timestamp:          time.Now().Unix(),
		Height:             height,
		Accounts:           accounts,
		Pool:               &pool,
		Nullifiers:         nullifiers,
		NullifiersRedacted: !includeSensitive,
		Unternehmen:        cs.unternehmenFuerSnapshot(),
		QuantenNoten:       quantenNoten,
	}
	// Treuhand und Validator-Register stehen in der StateRoot. Sind sie
	// nicht lesbar, gibt es KEINEN Snapshot: ohne sie truege er einen
	// anderen Zustand als den der Kette, unterschrieben -- ein Resync daraus
	// leerte beim Empfaenger beide Tabellen.
	if t, err := cs.treuhandFuerSnapshot(); err != nil {
		fmt.Printf("[SNAPSHOT] ✗ Treuhand-Zeilen nicht lesbar -- kein Snapshot: %v\n", err)
		return nil
	} else {
		snap.Treuhand = t
	}
	if v, err := cs.validatorRegisterLesen(); err != nil {
		fmt.Printf("[SNAPSHOT] ✗ Validator-Register nicht lesbar -- kein Snapshot: %v\n", err)
		return nil
	} else {
		snap.Validatoren = v
	}
	if v, err := cs.validatorVerlaufLesen(); err != nil {
		fmt.Printf("[SNAPSHOT] ✗ Verlauf des Validator-Registers nicht lesbar -- kein Snapshot: %v\n", err)
		return nil
	} else {
		snap.ValidatorVerlauf = v
	}

	// Pull bio_registrations from DB (commitment → wallet only).
	// bio_hash is intentionally omitted from the snapshot — it is a biometric
	// identifier and must not be exported to peer nodes. A new node can verify
	// commitment uniqueness without needing the raw bio_hash.
	// Not exported at all in the public (includeSensitive=false) tier — see
	// this function's doc comment.
	if cs.db != nil && includeSensitive {
		rows, err := cs.db.Query(`SELECT commitment, wallet_address FROM bio_registrations`)
		if err == nil {
			// P2-FIX: use explicit Close() not defer — defer fires at function return
			// (after the signing step), keeping the DB connection occupied unnecessarily.
			for rows.Next() {
				var commitment, wallet string
				if scanErr := rows.Scan(&commitment, &wallet); scanErr != nil {
					fmt.Printf("[SNAPSHOT] Warning: bio_registrations scan error: %v\n", scanErr)
					continue
				}
				snap.BioRegistrations = append(snap.BioRegistrations, SnapshotBioRegistration{
					Commitment:    commitment,
					WalletAddress: wallet,
				})
			}
			rows.Close()
		}
	}

	// Export critical config values so secondary nodes have matching timing state.
	// FIX (audit 2026-06-28 recheck 4, P0-1): cs.mu.RUnlock() already ran
	// above — this read must use the plain DB-only variant, never
	// cs.dbExec()/cs.activeTx.
	snap.ChainConfig = map[string]string{}
	for _, key := range snapshotKonfigListe {
		if val := cs.getConfigValueDB(key); val != "" {
			snap.ChainConfig[key] = val
		}
	}
	if wert := quantenWJetzt.alsWert(); wert != "" {
		snap.ChainConfig[quantenWKonfigSchluessel] = wert
	}

	// Koepfe fuer die Vorfahren-Suche (snapshot_koepfe.go), nur ab dem
	// Stichtag. Ein Lesefehler laesst sie weg: der Snapshot bleibt nutzbar,
	// ein frischer Knoten wiederholt dann Checkpoint-Bloecke, bis er die
	// Koepfe nachgeladen hat.
	if koepfe, err := cs.snapshotKoepfeExport(snap.Timestamp); err != nil {
		fmt.Printf("[SNAPSHOT] ⚠ Blockkoepfe nicht exportiert: %v\n", err)
	} else {
		snap.Koepfe = koepfe
	}

	// Die Nullifier aus der Tabelle zuletzt: Ihr Stand ist unter der Sperre
	// festgelegt, wann sie gelesen werden, aendert ihn nicht. Die Lesevorgaenge
	// oben (Treuhand, Register, chain_config) sehen den jeweils letzten Stand
	// ihrer Tabellen und kommen so frueh nach der Sperre wie vorher.
	if stand != nil {
		gelesen, err := stand.lesen(includeSensitive)
		stand.schliessen()
		if err != nil {
			fmt.Printf("[SNAPSHOT] ✗ Nullifier-Tabelle nicht lesbar -- kein Snapshot: %v\n", err)
			return nil
		}
		snap.Nullifiers = gelesen
	}

	if signingKey != nil {
		body, _ := json.Marshal(snap)
		hash := sha256.Sum256(body)
		sig, err := crypto.Sign(hash[:], signingKey)
		if err == nil {
			snap.Signature = hex.EncodeToString(sig)
		}
	}

	return snap
}

// fetchAndValidateSnapshot downloads a StateSnapshot from peerURL, checks its
// age, and verifies its signature against expectedSignerHex if non-empty.
// Shared by ImportSnapshotFromURL (merge mode) and ResyncFromSnapshotURL
// (authoritative-replace mode) — every safety check here (SSRF-blocking
// client, age window, signature verification) must apply identically to
// both, so it lives in exactly one place instead of two copies that could
// drift apart.
// errSnapshotRateLimited marks the one failure that is worth waiting out
// rather than giving up on: the peer's own anti-bulk-download throttle.
var errSnapshotRateLimited = errors.New("snapshot server is rate limiting this node (HTTP 429)")

// fetchSnapshotWaitingOutRateLimit retries fetchAndValidateSnapshot when, and
// only when, the peer answers 429.
//
// The peer's window is 30 seconds per IP, so the wait is deliberately just past
// it. Everything else -- a bad signature, an unreachable host, a stale
// snapshot -- still fails on the first attempt, because those do not get better
// by asking again and a recovering node must not sit in a retry loop against a
// peer that is genuinely wrong.
func fetchSnapshotWaitingOutRateLimit(peerURL, expectedSignerHex string) (*StateSnapshot, error) {
	return retryWhileRateLimited(snapshotRetryAttempts, snapshotRetryWarten, func() (*StateSnapshot, error) {
		return fetchAndValidateSnapshot(peerURL, expectedSignerHex)
	})
}

// snapshotRetryWait is deliberately just past handleSnapshot's 30-second
// public-tier window, so one wait is enough rather than merely likely.
const (
	snapshotRetryAttempts = 4
	snapshotRetryWait     = 35 * time.Second
)

// snapshotRetryWarten: die Wartezeit, die fetchSnapshotWaitingOutRateLimit
// wirklich benutzt. Im Betrieb immer snapshotRetryWait; nur Tests verkuerzen
// sie, um einen lange drosselnden Peer zu zeigen, ohne Minuten zu warten
// (resync_vor_tor_test.go). Die Zahl der Versuche bleibt fest.
var snapshotRetryWarten = snapshotRetryWait

// retryWhileRateLimited is the decision this fix turns on, separated from the
// network so it can be tested without one: the snapshot fetcher refuses
// loopback addresses (SSRF guard), which makes an httptest server unusable
// against the real fetch path.
//
// Retries ONLY errSnapshotRateLimited. Everything else -- a bad signature, an
// unreachable host, a stale snapshot -- returns immediately, because those do
// not improve by asking again and a recovering node must not sit in a retry
// loop against a peer that is genuinely wrong.
func retryWhileRateLimited(attempts int, wait time.Duration, fetch func() (*StateSnapshot, error)) (*StateSnapshot, error) {
	var err error
	for i := 1; i <= attempts; i++ {
		var snap *StateSnapshot
		snap, err = fetch()
		if err == nil {
			return snap, nil
		}
		if !errors.Is(err, errSnapshotRateLimited) {
			return nil, err
		}
		if i < attempts {
			fmt.Printf("[SNAPSHOT] peer is rate limiting this node; waiting %s before attempt %d of %d\n",
				wait, i+1, attempts)
			time.Sleep(wait)
		}
	}
	return nil, fmt.Errorf("peer kept rate limiting the snapshot fetch across %d attempts: %w", attempts, err)
}

// snapshotDialLokal (Snapshot-Abruf und Checkpoint-Bloecke beim Resync):
// nur fuer Tests, deren Knoten auf 127.0.0.x lauschen
// (vier_knoten_realdb_test.go) -- wie leitungDialLokal. Im Betrieb nie
// gesetzt: dann waehlt der Snapshot-Abruf ausschliesslich ueber
// pinningDialer (SSRF-Schutz). Ein eigener Schalter, nicht leitungDialLokal:
// den setzt leitung_dial_test.go per init() fuer das ganze Testpaket, und
// Tests, die den Schutz beim Snapshot-Abruf erwarten, sollen ihn behalten.
// Keine Pruefung am Snapshot (Signatur, Alter, Register, Rueckschritt)
// haengt an diesem Schalter, nur die Wahl der Zieladresse.
var snapshotDialLokal atomic.Bool

func snapshotDial(ctx context.Context, network, addr string) (net.Conn, error) {
	if snapshotDialLokal.Load() {
		return (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, network, addr)
	}
	return pinningDialer(ctx, network, addr)
}

// pruefeSnapshotAlter: weder aus der Zukunft (mehr als 60 s) noch aelter als
// SNAPSHOT_MAX_AGE_SECONDS (Vorgabe 24 h). Beim Abruf geprueft und beim
// ersetzenden Resync unmittelbar vor dem Austausch noch einmal
// (wendeResyncSnapshotAn) -- zwischen beidem kann der Abruf Minuten dauern.
func pruefeSnapshotAlter(ts int64) error {
	now := time.Now().Unix()
	if ts > now+60 {
		return fmt.Errorf("snapshot timestamp is in the future (%d seconds ahead)", ts-now)
	}
	maxAge := int64(86400) // 24 hours default
	if v := os.Getenv("SNAPSHOT_MAX_AGE_SECONDS"); v != "" {
		if n, err := fmt.Sscanf(v, "%d", &maxAge); n != 1 || err != nil {
			maxAge = 86400
		}
	}
	if now-ts > maxAge {
		return fmt.Errorf("snapshot is too old (%d seconds, max %d) — set SNAPSHOT_MAX_AGE_SECONDS to override", now-ts, maxAge)
	}
	return nil
}

func fetchAndValidateSnapshot(peerURL, expectedSignerHex string) (*StateSnapshot, error) {
	// F18-FIX: use redirect-blocking client with IP validation to prevent
	// SSRF if BOOTSTRAP_SNAPSHOT_URL is set to a private/cloud-metadata IP.
	client := &http.Client{
		Timeout: 60 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
		Transport: &http.Transport{DialContext: snapshotDial},
	}

	req, reqErr := http.NewRequest("GET", peerURL, nil)
	if reqErr != nil {
		return nil, fmt.Errorf("request build failed: %w", reqErr)
	}
	if token := os.Getenv("SNAPSHOT_TOKEN"); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("download failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusTooManyRequests {
		// FIX (2026-08-22, observed on the primary): a 429 here was treated as
		// a terminal failure, and it is the opposite -- the server is saying
		// "try again shortly" and means it.
		//
		// handleSnapshot throttles its public tier to one request per 30
		// seconds per IP, as an anti-bulk-download measure. A recovering
		// validator is polling that same peer for blocks continuously, so a
		// 429 on the snapshot fetch is ordinary, not exceptional. Treating it
		// as fatal turned a clean in-process self-heal into the restart-based
		// fallback, and the restart then hit the same window again at boot.
		//
		// Measured live: the primary sat 1,866 blocks behind for 33 minutes
		// with all four self-heal monitors armed and correctly firing, and
		// recovered only when an operator intervened -- because every attempt
		// died on this line.
		//
		// Reported as its own error so a caller can retry sensibly rather than
		// having to string-match. The endpoint's protection is untouched: this
		// is a client that now waits its turn.
		return nil, errSnapshotRateLimited
	}
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("snapshot server returned HTTP %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 50<<20))
	if err != nil {
		return nil, fmt.Errorf("read failed: %w", err)
	}

	var snap StateSnapshot
	if err := json.Unmarshal(body, &snap); err != nil {
		return nil, fmt.Errorf("parse failed: %w", err)
	}

	if err := pruefeSnapshotAlter(snap.Timestamp); err != nil {
		return nil, err
	}
	if os.Getenv("SNAPSHOT_TOKEN") != "" {
		if err := snapshotNenntWallets(snap.Nullifiers); err != nil {
			return nil, err
		}
	}

	// Signature verification is mandatory when BOOTSTRAP_SIGNER is configured.
	if expectedSignerHex != "" {
		if snap.Signature == "" {
			return nil, fmt.Errorf("snapshot has no signature but BOOTSTRAP_SIGNER is set — import rejected")
		}
		sigCopy := snap.Signature
		snap.Signature = ""
		unsigned, _ := json.Marshal(snap)
		snap.Signature = sigCopy

		hash := sha256.Sum256(unsigned)
		sigBytes, err := hex.DecodeString(snap.Signature)
		if err != nil || len(sigBytes) != 65 {
			return nil, fmt.Errorf("invalid snapshot signature format")
		}
		pubBytes, err := crypto.Ecrecover(hash[:], sigBytes)
		if err != nil {
			return nil, fmt.Errorf("snapshot signature recovery failed: %w", err)
		}
		pubKey, err := crypto.UnmarshalPubkey(pubBytes)
		if err != nil {
			return nil, fmt.Errorf("snapshot public key invalid: %w", err)
		}
		recovered := strings.ToLower(crypto.PubkeyToAddress(*pubKey).Hex())
		expected := strings.ToLower(expectedSignerHex)
		if recovered != expected {
			return nil, fmt.Errorf("snapshot signed by %s, expected %s", recovered, expected)
		}
		fmt.Printf("[SNAPSHOT] ✓ Signature verified (signer: %s)\n", recovered)
	}
	return &snap, nil
}

// ImportSnapshotFromURL downloads a StateSnapshot from peerURL and merges it
// into local state. The import is additive: existing accounts, nullifiers
// and bio-registrations are not overwritten, so it is safe to call on
// partially-populated state (e.g. after a crash mid-import) without
// regressing balances. Verifies the snapshot signature against
// expectedSignerHex, which is mandatory (empty -> error, nothing fetched).
//
// FIX (audit recheck2, P1 #9): this merge-only behavior is exactly right for
// a fresh node bootstrapping (nothing to lose by only ever adding), but is
// NOT a resync — a node with divergent/incorrect local state keeps every
// wrong value, since merge only fills gaps, never corrects existing entries.
// See ResyncFromSnapshotURL below for the authoritative-replace counterpart
// this audit asked for; this function's own merge behavior is unchanged.
func (cs *ChainState) ImportSnapshotFromURL(peerURL, expectedSignerHex string) (err error) {
	// Der Verlauf der Bindungen kam mit: den Stand der Erzeuger neu lesen,
	// nach allen Sperren (validator_register_leser.go).
	defer func() {
		if err == nil {
			cs.erzeugerRegisterAuffrischen()
		}
	}()
	// Ohne erwarteten Unterzeichner keine Pruefung der Signatur
	// (fetchAndValidateSnapshot) -- dann gaebe jeder, der die Adresse
	// beantwortet, Konten und Menschen vor. main.go verweigert das schon;
	// hier zusaetzlich, damit kein kuenftiger Aufrufer es vergisst.
	if strings.TrimSpace(expectedSignerHex) == "" {
		return fmt.Errorf("snapshot import requires BOOTSTRAP_SIGNER — refusing to merge state from an unverified source")
	}
	local := cs.TotalHumans()
	if local > 0 {
		fmt.Printf("[SNAPSHOT] Merging into existing state (%d humans local) — adding missing entries\n", local)
	}
	// Waits out the peer's 30s public-tier throttle instead of failing on it.
	// A recovering node polls that same peer for blocks continuously, so a 429
	// here is ordinary; see fetchSnapshotWaitingOutRateLimit.
	snapPtr, err := fetchSnapshotWaitingOutRateLimit(peerURL, expectedSignerHex)
	if err != nil {
		return err
	}
	snap := *snapPtr
	// Validator-Register selbst pruefen, BEVOR cs.mu gesperrt wird -- die
	// Unterschriften wiederherzustellen kostet Zeit (validator_register.go).
	validatorenBis := snapshotValidatorenBis(snap.Timestamp)
	if err := pruefeSnapshotValidatoren(snap.Validatoren, validatorenBis); err != nil {
		return fmt.Errorf("snapshot import: validator register: %w", err)
	}
	if err := pruefeSnapshotVerlauf(snap.ValidatorVerlauf, validatorenBis); err != nil {
		return fmt.Errorf("snapshot import: validator history: %w", err)
	}
	if err := pruefeSnapshotQuantenNoten(snap.QuantenNoten); err != nil {
		return fmt.Errorf("snapshot import: %w", err)
	}

	// Apply in-memory under lock, then persist outside lock to avoid deadlock.
	// Existing accounts are NOT overwritten — only missing ones are added.
	// This makes the import safe to call on partially-populated state without
	// regressing balances that have advanced via UBI/demurrage since the snapshot.
	var accountsToPersist []*AccountState
	// FIX 12: Skip system pool addresses when MERGING into an already-running
	// node -- a stale snapshot must not override a pool balance that has
	// already moved on locally (e.g. from fees credited since the snapshot
	// was taken). This guard must NOT apply on a genuine fresh bootstrap
	// (existingHumans == 0): there is nothing to "regress" on an empty node,
	// and skipping these four addresses unconditionally meant a freshly
	// bootstrapped node's validators/LP/UBI/treasury pool balances stayed at
	// zero forever while the primary's kept accumulating real fees --
	// guaranteeing a permanent StateRoot mismatch against the primary that
	// looked exactly like ongoing divergence but was actually just this
	// import never having happened. Mirrors the existing existingHumans==0
	// gate already used for cs.pool a few lines below.
	systemAddresses := map[string]bool{
		validatorsPoolAddr: true,
		lpPoolAddr:         true,
		ubiPoolAddr:        true,
		treasuryPoolAddr:   true,
	}
	// FIX 2: Read human count BEFORE acquiring the write lock. TotalHumans()
	// acquires cs.mu.RLock() internally — calling it while holding cs.mu.Lock()
	// would deadlock (write lock is not re-entrant in sync.RWMutex).
	existingHumans := cs.TotalHumans()

	// FIX (audit 2026-06-28 recheck 4, P0-1/P0-2): cs.db.Begin() must happen
	// BEFORE cs.mu.Lock() (same reasoning as runAtomicWithOutbox — a
	// blocking DB call must never run while cs.mu is held), and cs.mu must
	// then stay held continuously from before cs.activeTx is set through
	// the commit/rollback decision. The previous version released cs.mu
	// right after the in-memory mutation, then set cs.activeTx afterwards,
	// with no lock held at all — meaning cs.activeTx was being read AND
	// written outside of cs.mu's protection (a real data race against any
	// concurrent atomic operation doing the same), and the newly-merged
	// in-memory state was visible to other goroutines before this
	// transaction's commit was even attempted.
	var tx *sql.Tx
	if cs.db != nil {
		var err error
		tx, err = cs.db.Begin()
		if err != nil {
			return fmt.Errorf("snapshot import: could not begin transaction: %w", err)
		}
	}

	// Eine Panik unter der Sperre startet neu (neustartSperre): Konten,
	// Nullifier, Pool und Register koennen dann halb ergaenzt sein.
	sperre := &neustartSperre{cs: cs, wo: "Snapshot-Import"}
	cs.mu.Lock()
	defer sperre.beiPanik()
	cs.setActiveTx(tx)
	// See processTransferBatch's own comment for why capturing cs.activeTx
	// into ctx here (cs.mu held throughout) is safe.
	ctx := withTx(context.Background(), tx)
	vorher := cs.snapshotSicherungLocked()
	for _, acc := range snap.Accounts {
		acc.Address = strings.ToLower(acc.Address)
		if existingHumans > 0 && systemAddresses[acc.Address] {
			continue
		}
		if _, exists := cs.accounts.Get(acc.Address); !exists {
			cs.accounts.Set(acc.Address, acc)
			accountsToPersist = append(accountsToPersist, acc)
		}
	}
	cs.umlaufRunde = umlaufRundePruefung{unsicher: true} // wie replaceInMemoryFromSnapshotLocked
	// FIX 11: Only import pool state on genuine cold start (no humans registered).
	// Prevents a stale snapshot from overwriting an active pool that temporarily has
	// zero reserves (e.g., after all liquidity was removed).
	if snap.Pool != nil && existingHumans == 0 && (cs.pool == nil || (cs.pool.ReserveAEQ.Float() == 0 && cs.pool.ReserveTUSD.Float() == 0)) {
		cs.pool = snap.Pool
	}
	// nullifiersMu auch unter cs.mu: nullifierBenutzt liest die Map ohne cs.mu
	// (siehe das Feld nullifiersMu). neueNullifier: nur diese nimmt
	// revertInMemory wieder heraus, nie einen Eintrag, der schon vorher da war.
	var neueNullifier []string
	cs.nullifiersMu.Lock()
	for nullifier, wallet := range snap.Nullifiers {
		if _, exists := cs.nullifiers[nullifier]; !exists {
			cs.nullifiers[nullifier] = wallet
			neueNullifier = append(neueNullifier, nullifier)
		}
	}
	cs.nullifiersMu.Unlock()

	revertInMemory := func() {
		cs.snapshotSicherungZurueckLocked(vorher)
		for _, acc := range accountsToPersist {
			cs.accounts.Delete(acc.Address)
		}
		cs.nullifiersMu.Lock()
		for _, nullifier := range neueNullifier {
			delete(cs.nullifiers, nullifier)
		}
		cs.nullifiersMu.Unlock()
	}

	if cs.db == nil {
		_ = cs.unternehmenAusSnapshot(ctx, snap.Unternehmen, false) // ohne Datenbank kein Fehler
	} else {
		// FIX (audit 2026-06-28 full recheck, P1-2): every DB write below used
		// to be fire-and-forget (errors discarded, function always returned
		// nil). In-memory state (cs.accounts/cs.nullifiers/cs.pool) was
		// already mutated above unconditionally — a DB error here silently
		// left memory ahead of the database: the merge would *look*
		// successful to the caller, but a restart (which reloads from the DB,
		// not from memory) would lose exactly the entries that failed to
		// persist, with no error ever surfaced. Now every write joins one
		// real transaction; any failure before the commit rolls the DB back
		// AND undoes the in-memory additions made above, and
		// ImportSnapshotFromURL returns an error. A commit that reports an
		// error restarts the node under cs.mu without undoing anything
		// (commitOderNeustart): its outcome is unknown. Only a commit that
		// surely wrote nothing (errNichtFestgeschrieben) is undone like a
		// failure before the commit.
		var bodenKopf uint64 // die Untergrenze des WAL, die der Import schreibt
		persistErr := func() error {
			for _, acc := range accountsToPersist {
				if err := cs.saveAccountToDBCtx(ctx, acc); err != nil {
					return fmt.Errorf("saving account %s: %w", acc.Address, err)
				}
			}
			if err := cs.unternehmenAusSnapshot(ctx, snap.Unternehmen, false); err != nil {
				return err
			}
			if err := cs.savePoolToDBCtx(ctx); err != nil {
				return fmt.Errorf("saving pool: %w", err)
			}
			for nullifier, wallet := range snap.Nullifiers {
				if _, err := tx.Exec(
					`INSERT INTO nullifiers (nullifier, wallet_address) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
					nullifier, strings.ToLower(wallet),
				); err != nil {
					// Ohne den Wert: der Fehler kann in einem oeffentlichen
					// Degraded-Grund landen (Pruefung #336, F1).
					return fmt.Errorf("saving nullifier: %w", err)
				}
			}
			// FIX (audit recheck3, P1 — "Snapshot/Resync verliert Chain-seitige
			// bio_hashes"): br.BioHash is ALWAYS empty here — ExportSnapshot
			// deliberately never populates it (see its own comment: biometric
			// data must not leave the exporting node). The `if br.BioHash != ""`
			// guard this used to have was therefore permanently dead code,
			// silently implying bio_hashes import was supported when it never
			// ran. bio_hashes is local-node bookkeeping, not part of what this
			// snapshot format actually carries — removed instead of pretending
			// otherwise.
			for _, br := range snap.BioRegistrations {
				if _, err := tx.Exec(
					`INSERT INTO bio_registrations (commitment, wallet_address, bio_hash) VALUES ($1, $2, $3)
					 ON CONFLICT (commitment) DO NOTHING`,
					br.Commitment, strings.ToLower(br.WalletAddress), br.BioHash,
				); err != nil {
					return fmt.Errorf("saving bio_registration %s: %w", br.Commitment, err)
				}
			}
			// Treuhand ergaenzend wie die Konten: eine bestehende Zeile bleibt.
			// Die Summe baut rebuildStateAccumulators unten neu auf.
			for _, t := range snap.Treuhand {
				if _, err := tx.Exec(
					`INSERT INTO escrow_accounts (wallet_address, amount, moved_at) VALUES ($1, $2, $3)
					 ON CONFLICT (wallet_address) DO NOTHING`,
					strings.ToLower(t.Wallet), t.Amount, t.MovedAt,
				); err != nil {
					return fmt.Errorf("saving escrow %s: %w", t.Wallet, err)
				}
			}
			// Validator-Register ergaenzend; die Unterschriften sind oben vor
			// der Sperre geprueft, ein falscher Eintrag verwirft den Import.
			if err := snapshotKoepfeImportieren(tx, snap.Koepfe, nowUnix(), false); err != nil {
				return fmt.Errorf("saving block heads: %w", err)
			}
			if err := validatorenImportieren(tx, snap.Validatoren, false, validatorenBis); err != nil {
				return fmt.Errorf("saving validator register: %w", err)
			}
			if err := verlaufImportieren(tx, snap.ValidatorVerlauf, snap.Validatoren, false); err != nil {
				return fmt.Errorf("saving validator history: %w", err)
			}
			// Vor der Schleife: hatte der Knoten schon ein Quantengeld-Register?
			// (Saetze in chain_config oder Noten in der Tabelle.)
			quantenRegisterLeer := cs.getConfigValue(quantenGeldKonfigSchluessel) == "" && len(cs.quantenGeldJetzt().Noten) == 0
			snapshotKonfigFremdeMelden(snap.ChainConfig, nowUnix())
			// Import chain_config timing values. Do NOT overwrite if already set —
			// the primary's live value takes precedence over the snapshot's snapshot-time value.
			for key, val := range snap.ChainConfig {
				if err := pruefeSnapshotKonfig(key, val); err != nil {
					return fmt.Errorf("snapshot config %s: %w", key, err)
				}
				if !snapshotKonfigUebernehmen(key, nowUnix()) {
					continue
				}
				if existing := cs.getConfigValue(key); existing == "" {
					if err := cs.setConfigValueCtx(ctx, key, val); err != nil {
						return fmt.Errorf("setting config %s: %w", key, err)
					}
				}
			}
			// Quanten-Noten (QG3) nur zusammen mit den Saetzen: nur in einen
			// Knoten, der noch gar kein Quantengeld-Register hatte (wie vor
			// QG3, als beides ein Wert in chain_config war). Ob Noten und
			// Saetze zusammenpassen, prueft quantenGeldLaden.
			if quantenRegisterLeer {
				if err := quantenNotenImportieren(tx, snap.QuantenNoten, false); err != nil {
					return fmt.Errorf("saving quantum notes: %w", err)
				}
			}
			// Der Satzplan (satz_plan.go) geht in die StateRoot und in jeden
			// Umlauf: aus chain_config neu, wie er jetzt dort steht.
			if err := cs.satzPlanLaden(ctx); err != nil {
				return fmt.Errorf("snapshot config %s: %w", satzKonfigSchluessel, err)
			}
			if err := cs.verifierRegisterLaden(ctx); err != nil {
				return fmt.Errorf("snapshot config %s: %w", verifierKonfigSchluessel, err)
			}
			if err := cs.umzugRegisterLaden(ctx); err != nil {
				return fmt.Errorf("snapshot config %s: %w", umzugKonfigSchluessel, err)
			}
			if err := cs.mitbestimmungLaden(ctx); err != nil {
				return fmt.Errorf("snapshot config %s: %w", mitbestimmungKonfigSchluessel, err)
			}
			if err := cs.quantenGeldLaden(ctx); err != nil {
				return fmt.Errorf("snapshot config %s: %w", quantenGeldKonfigSchluessel, err)
			}
			if err := cs.offlineLaden(ctx); err != nil {
				return fmt.Errorf("snapshot config %s: %w", offlineKonfigSchluessel, err)
			}
			if err := cs.quantenWLaden(ctx); err != nil {
				return fmt.Errorf("snapshot config %s: %w", quantenWKonfigSchluessel, err)
			}
			// FIX (double-apply): on a genuine fresh bootstrap, record the height
			// this snapshot was taken at. cs.accounts above already reflects the
			// cumulative effect of every block up to and including this height —
			// without this marker, the subsequent HTTP-SYNC catch-up (which
			// always starts from height 0, since dag.blocks is empty in memory
			// after any restart) would replay those same blocks' transactions a
			// second time on top of the already-current imported balances.
			// replayTransactions checks this value and skips applying deltas for
			// any block at or below it. See StateSnapshot.Height's comment.
			if existingHumans == 0 && snap.Height > 0 {
				if err := cs.setConfigValueCtx(ctx, "snapshot_import_height", fmt.Sprintf("%d", snap.Height)); err != nil {
					return fmt.Errorf("setting snapshot_import_height: %w", err)
				}
			}
			// Die Untergrenze des WAL in derselben Transaktion: Jeder Satz bis
			// zum Kopf ist mit diesem Import ueberholt, und wal_seq reist nicht
			// mit dem Snapshot (markWALSupersededByStateReplacement). Stuende
			// sie erst nach dem Commit in eigenen Schreibvorgaengen, fehlte
			// sie, wenn der Prozess dazwischen stirbt, und der naechste Start
			// spielte das WAL ueber den ergaenzten Zustand. Ist die Datei da,
			// aber nicht lesbar, oder scheitert das Schreiben, wird nichts
			// importiert.
			kopf, ok, err := cs.walKopfFuerBoden()
			if err != nil {
				return fmt.Errorf("WAL recovery floor: %w", err)
			}
			if ok {
				if err := walBodenSetzen(tx, kopf); err != nil {
					return fmt.Errorf("WAL recovery floor: %w", err)
				}
				bodenKopf = kopf
			}
			return nil
		}()

		// FIX (audit 2026-06-28 recheck 4, P0-1/P0-2): cs.mu stays held from
		// before cs.activeTx was set above through this commit/rollback
		// decision — cleared and unlocked together below, never separately.
		cs.setActiveTx(nil)
		if persistErr != nil {
			if rbErr := tx.Rollback(); rbErr != nil {
				fmt.Printf("[SNAPSHOT] CRITICAL: rollback after failed merge-persist also failed: %v\n", rbErr)
			}
			revertInMemory()
			sperre.entsperren()
			return fmt.Errorf("snapshot import: merge-persist failed, rolled back: %w", persistErr)
		}
		if err := commitOderNeustart(tx, "Snapshot-Import"); err != nil {
			if errors.Is(err, errNichtFestgeschrieben) {
				// Sicher nichts festgeschrieben, und lib/pq hat die
				// Transaktion schon verworfen: den Speicher zuruecknehmen wie
				// vor dem Commit.
				revertInMemory()
				sperre.entsperren()
				return fmt.Errorf("snapshot import: merge-persist commit failed, nothing committed (rolled back): %w", err)
			}
			// Nur erreicht, wenn atomicNeustart im Test ersetzt ist: Speicher
			// und Datenbank bleiben, wie sie sind.
			sperre.entsperren()
			return fmt.Errorf("snapshot import: merge-persist commit failed, outcome unknown (not rolled back): %w", err)
		}
		walBodenMelden(bodenKopf)
	}
	// Rebuild the state-root accumulators from the freshly merged DB: the bulk
	// snapshot INSERTs above bypass saveAccountToDB's incremental hook, so
	// accountSetXOR/nullifierSetXOR must be reseeded from the full tables before
	// the next StateRoot is computed. Still under cs.mu.
	cs.rebuildStateAccumulators()
	sperre.entsperren()
	cs.nullifierStatistik()

	// FIX (audit 2026-06-28 recheck 5, P1-3): this used to only log the
	// error and still return nil — a fresh or merging node could report a
	// successful import while the EVM mirror (everything eth_call and the
	// V7 contract's own storage reads) silently diverged from the Go-state
	// this function just correctly imported. Mirrors ResyncFromSnapshotURL's
	// own fix for the same gap (audit recheck3, P0 #1): the Go-state DB
	// transaction above already committed by this point (EVM is a derived
	// mirror, not the source of truth, so it can't reasonably join that
	// same SQL transaction) — but the caller must be told this didn't
	// fully succeed instead of seeing a bare "✓ Applied" message.
	if err := cs.MigrateEVMFromGoState(V7_CONTRACT_ADDR); err != nil {
		return fmt.Errorf("snapshot import: Go-state committed successfully, but EVM mirror migration failed (EVM state may now be inconsistent — restart to retry the mirror step): %w", err)
	}

	fmt.Printf("[SNAPSHOT] ✓ Applied %d accounts, %d nullifiers, %d bio-registrations\n",
		len(snap.Accounts), len(snap.Nullifiers), len(snap.BioRegistrations))
	return nil
}

// ResyncFromSnapshotURL is ImportSnapshotFromURL's authoritative-replace
// counterpart (audit recheck2, P1 #9): instead of merging (adding only
// missing entries, never correcting existing ones — see
// ImportSnapshotFromURL's own comment), it REPLACES local accounts, pool,
// nullifiers, bio-registrations, and every StateRoot-relevant chain_config
// key with exactly what the snapshot contains. (NOT bio_hashes — see the
// "DELETE FROM bio_hashes" removal below, audit recheck3 P1: that table is
// never part of what a snapshot exports in the first place, so this
// function leaves it alone rather than wiping it without any way to
// restore it.) This is the correct operation for a node KNOWN to have
// diverged — merge mode cannot
// fix that, by construction, since it only ever adds.
//
// Two safety properties apply here that merge mode doesn't need, precisely
// because this can discard local data:
//  1. expectedSignerHex is MANDATORY, with no "proceed unsigned" fallback —
//     resync without a verified signer would let anyone who can reach this
//     URL overwrite this node's entire state with arbitrary data.
//  2. At startup, main.go calls it only with RESYNC_FROM_SNAPSHOT=true or a
//     pending auto-resync, never for an ordinary start. PerformResync calls it
//     on a running node.
//
// Der Abruf laeuft bei offenem Tor. Davor, dass ein Block waehrend des
// Austauschs den alten Block-Graphen mit dem neuen Zustand mischt oder den
// Checkpoint der alten Kette setzt, schuetzt das Tor (resync_tor.go): Es
// schliesst nach dem Abruf und bleibt bei Erfolg zu, bis der Aufrufer fertig
// ruft -- genau einmal, nach RefreshBootHeightAfterSnapshotImport. So lange
// wartet auch jeder andere Resync. Bei einem Fehler ist fertig nil und das Tor
// wieder offen.
//
// Haelt eine fremde Transaktion eine Tabelle, etwa eine Sicherung, scheitert
// der Austausch nach resyncSperrFrist, ohne etwas zu aendern. Dann geht das Tor
// auf, der Knoten laeuft resyncSperrPause weiter, und derselbe Snapshot kommt
// noch einmal dran, hoechstens resyncSperrVersuche mal. Erst danach ist es ein
// Fehler; ohne das Warten hier startete jede Sicherung einen Knoten neu, der
// sich gerade heilen will (triggerAutoResyncMitBeweis). Der Snapshot altert
// dabei: Greift bei einem Versuch die Schranke fuer sein Alter oder den
// Rueckschritt, ist es sofort ein Fehler.
func (dag *BlockDAG) ResyncFromSnapshotURL(peerURL, expectedSignerHex string) (fertig func(), err error) {
	dag.resyncLaeuftMu.Lock()
	oeffnen := func() {}
	ende := func() {
		oeffnen()
		dag.resyncLaeuftMu.Unlock()
	}
	defer func() {
		if fertig == nil {
			ende()
		}
	}()
	g, err := dag.state.holeResyncSnapshot(peerURL, expectedSignerHex)
	if err != nil {
		return nil, err
	}
	for versuch := 1; versuch <= resyncSperrVersuche; versuch++ {
		if versuch > 1 {
			oeffnen()
			fmt.Printf("[RESYNC] Another transaction holds a table (a backup?) — nothing changed, attempt %d of %d, next in %s: %v\n",
				versuch-1, resyncSperrVersuche, resyncSperrPause, err)
			time.Sleep(resyncSperrPause)
		}
		oeffnen = dag.resyncTorSchliessen()
		if err := dag.warteBisResyncTorLeer(resyncTorLeerMax); err != nil {
			return nil, err
		}
		if err = dag.state.wendeResyncSnapshotAn(g); err == nil {
			return ende, nil
		}
		if !fremdeSperre(err) {
			break
		}
	}
	return nil, err
}

// Warten eines Resyncs auf fremde Sperren: je Anweisung hoechstens
// resyncSperrFrist unter cs.mu, dazwischen resyncSperrPause bei offenem Tor.
// Scheitert jeder Versuch an seiner ersten Sperre, sind das zusammen gut fuenf
// Minuten; je Versuch kommen hoechstens resyncTorLeerMax fuer laufende
// Blockdurchgaenge dazu. Die Sicherung des Zustands (backup-ledger.sh)
// laesst die Bloecke aus. Variablen nur, damit ein Test sie verkuerzen kann.
var (
	resyncSperrFrist    = 2 * time.Second
	resyncSperrPause    = 15 * time.Second
	resyncSperrVersuche = 20
)

// resyncSnapshot: ein abgerufener und vollstaendig gepruefter Snapshot fuer
// den ersetzenden Resync. Nur holeResyncSnapshot erzeugt ihn -- nach
// Signatur, Unterzeichner, Alter, Validator-Register und Rueckschritt-
// Schranke --, und wendeResyncSnapshotAn wendet genau diesen an. Dazwischen
// laeuft der Knoten weiter (ResyncFromSnapshotURL): der Abruf samt
// 429-Wartezeiten kann Minuten dauern und darf ihn nicht taub machen.
type resyncSnapshot struct {
	snap           *StateSnapshot
	peerURL        string
	signer         string
	validatorenBis int64
}

// holeResyncSnapshot: Abruf und alle Pruefungen von ResyncFromSnapshotURL,
// ohne eine Sperre und ohne den Zustand zu beruehren.
func (cs *ChainState) holeResyncSnapshot(peerURL, expectedSignerHex string) (*resyncSnapshot, error) {
	if expectedSignerHex == "" {
		return nil, fmt.Errorf("RESYNC_FROM_SNAPSHOT requires BOOTSTRAP_SIGNER set — refusing to replace local state from an unverified source")
	}
	// Ist die eigene Hoehe nicht zu lesen, weist pruefeResyncRueckschritt jeden
	// Snapshot ab. Dann hier schon aufhoeren: Ein Abruf kostete den Peer einen
	// ganzen Export und verbrauchte die 30 s, die er je Absenderadresse
	// drosselt, auch fuer andere Knoten hinter derselben Adresse. Der
	// ueberholte Leiter versucht es immer wieder (leitungStandHolen).
	if _, err := cs.maxBlockHeightLesen(context.Background()); err != nil {
		return nil, fmt.Errorf("refusing resync: own height not readable: %w", err)
	}
	// Waits out the peer's 30s public-tier throttle instead of failing on it.
	// A recovering node polls that same peer for blocks continuously, so a 429
	// here is ordinary; see fetchSnapshotWaitingOutRateLimit.
	snap, err := fetchSnapshotWaitingOutRateLimit(peerURL, expectedSignerHex)
	if err != nil {
		return nil, err
	}
	// Wie beim Import: das Register vor jeder Sperre selbst pruefen.
	validatorenBis := snapshotValidatorenBis(snap.Timestamp)
	if err := pruefeSnapshotValidatoren(snap.Validatoren, validatorenBis); err != nil {
		return nil, fmt.Errorf("resync: validator register: %w", err)
	}
	if err := pruefeSnapshotVerlauf(snap.ValidatorVerlauf, validatorenBis); err != nil {
		return nil, fmt.Errorf("resync: validator history: %w", err)
	}
	if err := pruefeSnapshotQuantenNoten(snap.QuantenNoten); err != nil {
		return nil, fmt.Errorf("resync: %w", err)
	}

	// FIX (audit 2026-08-15, after a live near-miss): refuse a snapshot that
	// would move this node BACKWARDS by more than a rollout's worth of blocks.
	//
	// Resync exists to rescue a node that has fallen behind, so a legitimate
	// snapshot sits at or ahead of local height. The opposite direction is the
	// dangerous one, and it was live: Contabo1 — the authoritative chain, past
	// 3.8 million blocks — had BOOTSTRAP_SNAPSHOT_URL pointing at Contabo2, and
	// its own log carries a boot where it tried to replace its state from there.
	// That evening Contabo2 was serving height 1. The attempt failed on an HTTP
	// 429, and the only other thing in its way was that BOOTSTRAP_SIGNER matched
	// neither node's actual signing key. Two accidents, both outside this code,
	// were all that stood between a restart and 3.8 million blocks being replaced
	// by a chain of one.
	//
	// snap.Height is the producer's own height and is covered by the signature
	// (see ExportSnapshot), so it cannot be forged apart from the payload. The
	// tolerance is deliberately generous — a snapshot is already slightly stale
	// when it is applied, and a busy node advances during the fetch — but it is
	// finite, which is the entire point.
	if err := cs.pruefeResyncRueckschritt(peerURL, snap.Height); err != nil {
		return nil, err
	}
	return &resyncSnapshot{snap: snap, peerURL: peerURL, signer: expectedSignerHex, validatorenBis: validatorenBis}, nil
}

// pruefeResyncRueckschritt: die Rueckschritt-Schranke (siehe oben). Zweimal
// aufgerufen -- nach dem Abruf und unmittelbar vor dem Austausch --, weil die
// lokale Hoehe waehrend des Abrufs weiterlaeuft.
//
// Die lokale Hoehe kommt aus der Datenbank, nicht aus dem BlockDAG: ChainState
// kennt ihn nicht. max_block_height ist derselbe Wert, aus dem NewBlockchain
// seine Hoehe nimmt. Ohne gespeicherte Hoehe (neuer
// Knoten) weist die Schranke nichts ab; ist die Hoehe nicht zu lesen, gibt es
// keinen Resync, auch nicht mit ALLOW_RESYNC_REGRESSION.
func (cs *ChainState) pruefeResyncRueckschritt(peerURL string, snapHeight int64) error {
	localHeight, err := cs.maxBlockHeightLesen(context.Background())
	if err != nil {
		return fmt.Errorf("refusing resync: own height not readable: %w", err)
	}
	if snapHeight+resyncBackwardsTolerance < localHeight {
		if os.Getenv("ALLOW_RESYNC_REGRESSION") != "true" {
			return fmt.Errorf("%s", resyncRegressionMessage(peerURL, snapHeight, localHeight))
		}
		fmt.Printf("[RESYNC] ⚠ ALLOW_RESYNC_REGRESSION=true — accepting a snapshot %d blocks behind local height %d\n",
			localHeight-snapHeight, localHeight)
	}
	return nil
}

// wendeResyncSnapshotAn: der Austausch selbst, fuer einen Snapshot aus
// holeResyncSnapshot. Was sich seit dem Abruf geaendert haben kann, wird hier
// noch einmal geprueft (fail-closed): das Alter und die Rueckschritt-Schranke
// gegen die JETZIGE lokale Hoehe. Signatur, Unterzeichner und Register haengen
// nur am Snapshot selbst, den niemand ausser holeResyncSnapshot erzeugt.
func (cs *ChainState) wendeResyncSnapshotAn(g *resyncSnapshot) (err error) {
	// Wie ImportSnapshotFromURL: den Stand der Erzeuger neu lesen.
	defer func() {
		if err == nil {
			cs.erzeugerRegisterAuffrischen()
		}
	}()
	if g == nil || g.snap == nil || g.signer == "" {
		return fmt.Errorf("resync: no verified snapshot — refusing to replace local state")
	}
	if err := pruefeSnapshotAlter(g.snap.Timestamp); err != nil {
		return fmt.Errorf("resync: %w", err)
	}
	if err := cs.pruefeResyncRueckschritt(g.peerURL, g.snap.Height); err != nil {
		return err
	}
	snap := *g.snap
	peerURL, expectedSignerHex, validatorenBis := g.peerURL, g.signer, g.validatorenBis

	fmt.Printf("[RESYNC] ⚠ Authoritative resync: REPLACING local state with snapshot from %s (signed by %s)\n", peerURL, expectedSignerHex)

	if cs.db == nil {
		// No DB — nothing to make atomic with; replace in-memory only.
		// Eine Panik startet neu: der Speicher kann halb ersetzt sein.
		cs.zustandAendern("Resync ohne Datenbank", func() {
			cs.replaceInMemoryFromSnapshotLocked(&snap)
			_ = cs.unternehmenAusSnapshot(context.Background(), snap.Unternehmen, true) // ohne Datenbank kein Fehler
		})
		// Der Resync ist der Vorgang, der die Divergenz behebt, die der
		// Uebersprungen-Zaehler meldet -- also ist er auch die einzige Stelle,
		// an der der Zaehler abgeraeumt gehoert. Siehe zustand_ablehnung.go.
		cs.UebersprungeneZuruecksetzen()
		fmt.Printf("[RESYNC] ✓ Replaced local state with %d accounts, %d nullifiers, %d bio-registrations from snapshot\n",
			len(snap.Accounts), len(snap.Nullifiers), len(snap.BioRegistrations))
		return nil
	}

	// FIX (audit recheck3, P0 #1): this used to replace in-memory state
	// FIRST, unconditionally, then run several separate, individually
	// auto-committing cs.db.Exec calls (DELETE FROM chain_accounts, DELETE
	// FROM nullifiers, ... re-INSERT each). A crash, DB error, or dropped
	// connection between any two of those statements left the database
	// partially cleared and partially repopulated — and by that point
	// in-memory state had ALREADY been fully replaced, so memory and DB
	// disagreed in two different ways simultaneously. Resync is supposed to
	// be the tool that RESCUES a diverged node; a resync that can itself
	// produce a worse, half-replaced state defeats its own purpose. Now:
	// one real DB transaction for every write below, in-memory state backed
	// up before being touched and restored verbatim on any failure before
	// the commit, so this function's only two outcomes are "fully replaced,
	// in DB and memory together" or "nothing changed at all" — never a
	// partial state in either place. A commit that reports an error restarts
	// the node under cs.mu without restoring anything (commitOderNeustart):
	// its outcome is unknown, and the state comes back from the database.
	// Only a commit that surely wrote nothing (errNichtFestgeschrieben) is
	// restored like a failure before the commit.
	tx, err := cs.db.Begin()
	if err != nil {
		return fmt.Errorf("resync: could not begin transaction: %w", err)
	}

	// Eine Panik unter der Sperre startet neu (neustartSperre): Der Speicher
	// kann dann halb ersetzt sein. restoreInMemory laeuft nur auf den
	// Fehlerwegen vor dem Commit, nicht nach einer Panik und nicht nach einem
	// Fehler des Commits.
	sperre := &neustartSperre{cs: cs, wo: "Resync"}
	cs.mu.Lock()
	defer sperre.beiPanik()
	// Konten und Nullifier ersetzt replaceInMemoryFromSnapshotLocked als
	// Ganzes: Die bisherigen bleiben unveraendert und werden nach einem Fehler
	// wieder eingesetzt.
	vorher := cs.snapshotSicherungLocked()
	vorherKonten, vorherNullifier := cs.accounts, cs.nullifiers
	vorherFinalitaet := cs.finalitaetSichern()
	restoreInMemory := func() {
		cs.snapshotSicherungZurueckLocked(vorher)
		cs.accounts = vorherKonten
		cs.nullifiersMu.Lock() // nullifierBenutzt liest das Feld ohne cs.mu
		cs.nullifiers = vorherNullifier
		cs.nullifiersMu.Unlock()
		cs.finalitaetZuruecksetzenAuf(vorherFinalitaet)
	}

	cs.setActiveTx(tx)
	// See processTransferBatch's own comment for why capturing cs.activeTx
	// into ctx here (cs.mu held throughout) is safe.
	ctx := withTx(context.Background(), tx)
	cs.replaceInMemoryFromSnapshotLocked(&snap)

	fail := func(stepErr error) error {
		restoreInMemory()
		cs.setActiveTx(nil)
		sperre.entsperren()
		tx.Rollback()
		// saveAccountToDBCtx hat den Konten des Snapshots schon Versionen und
		// Blattwerte gegeben, die mit dem Rollback nicht gelten. Ohne die
		// Versionen zurueckzusetzen scheiterte ein zweiter Versuch mit
		// demselben Snapshot daran.
		for _, acc := range snap.Accounts {
			acc.Version, acc.leafHash = 0, [32]byte{}
		}
		return stepErr
	}

	// Replace, not merge: clear every table this snapshot covers before
	// re-inserting its contents, so stale local rows that no longer exist
	// in the (authoritative) snapshot don't survive — all within tx now.
	//
	// chain_blocks is also cleared so the restart's LoadBlocksFromDB starts
	// empty: we need all block headers re-synced from genesis (see
	// max_block_height = "0" below) so dag.blocks is fully populated before
	// Railway's new blocks arrive. Without this, stale headers (from a
	// previous run) would set dag.height to the old max, and doSyncOnce
	// would start from there — leaving a gap whose parent hashes don't
	// exist in dag.blocks, causing every subsequent block to orphan.
	// TRUNCATE, not DELETE, and with the statement timeout lifted for this
	// transaction only.
	//
	// WHY: on 2026-08-21 Contabo1 diverged and could not resync. Every attempt
	// -- boot-time and in-process auto-heal alike -- died at this exact step:
	//
	//   resync failed: resync: could not clear chain_blocks:
	//   pq: canceling statement due to statement timeout (57014)
	//
	// The node held 4.38 million blocks. `DELETE FROM chain_blocks` walks every
	// row and writes an equal volume of WAL, so it cannot finish inside
	// statement_timeout. TRUNCATE unlinks the file instead: constant time, no
	// per-row work.
	//
	// This is a trap that GROWS WITH UPTIME. A young node resyncs fine; the
	// same node months later cannot, and the failure is quiet -- it keeps
	// answering /api/status and looks healthy while being permanently unable to
	// rejoin the chain it diverged from. The only place the reason surfaced was
	// degraded_reason in /api/health/combined.
	//
	// One statement for all four: TRUNCATE takes an ACCESS EXCLUSIVE lock and
	// refuses a table that another references by foreign key unless they go
	// together. That is fine here -- this transaction replaces all of them.
	//
	// SET LOCAL reverts when the transaction ends, so the timeout protecting
	// every other query on this connection is untouched.
	if _, err := tx.Exec(`SET LOCAL statement_timeout = 0`); err != nil {
		return fail(fmt.Errorf("resync: could not lift the statement timeout: %w", err))
	}
	// Die Arbeit hat keine Frist, das Warten auf fremde Sperren schon: Eine
	// laufende Sicherung (pg_dump) haelt jede Tabelle bis zu ihrem Ende, und
	// hier ist cs.mu gesperrt. Laeuft die Frist ab, bleibt alles, wie es war,
	// und ResyncFromSnapshotURL versucht es bei offenem Tor spaeter wieder.
	if _, err := tx.Exec(fmt.Sprintf(`SET LOCAL lock_timeout = %d`, resyncSperrFrist.Milliseconds())); err != nil {
		return fail(fmt.Errorf("resync: could not set the lock timeout: %w", err))
	}
	if _, err := tx.Exec(`TRUNCATE chain_accounts, nullifiers, bio_registrations`); err != nil {
		return fail(fmt.Errorf("resync: could not clear chain_accounts/nullifiers/bio_registrations: %w", err))
	}
	// Treuhand ersetzend wie die Konten (treuhand_stateroot.go): sie steht in
	// der StateRoot, also gilt hier der Stand des Snapshots.
	if _, err := tx.Exec(`TRUNCATE escrow_accounts`); err != nil {
		return fail(fmt.Errorf("resync: could not clear escrow_accounts: %w", err))
	}
	// Quanten-Noten ersetzend wie die Konten (QG3).
	if err := quantenNotenImportieren(tx, snap.QuantenNoten, true); err != nil {
		return fail(fmt.Errorf("resync: %w", err))
	}
	// Ebenso das Register der Variante W (quanten_w_tabelle.go): die Tabelle
	// leeren; quantenWLaden zieht unten den Wert des Snapshots ein (oder laesst
	// sie leer, wenn der Snapshot keinen traegt). War sie schon einmal umgestellt
	// (der Schluessel ist da), ist sie jetzt geleert (quantenWFormatLeer).
	if _, err := tx.Exec(`DELETE FROM ` + quantenWTabelle); err != nil {
		return fail(fmt.Errorf("resync: could not clear %s: %w", quantenWTabelle, err))
	}
	if _, err := tx.Exec(`UPDATE chain_config SET value = $2 WHERE key = $1`, quantenWFormatSchluessel, quantenWFormatLeer); err != nil {
		return fail(fmt.Errorf("resync: could not set %s: %w", quantenWFormatSchluessel, err))
	}
	// chain_blocks wird NICHT mehr mitgeleert -- nur der abweichende Teil
	// oberhalb der Snapshot-Hoehe.
	//
	// # WARUM DAS GEAENDERT WURDE
	//
	// Am 02.09.2026 bis zur Datenbank verfolgt. Nach mehreren Resyncs hielten
	// die beiden Knoten noch:
	//
	//	C1: 580 Bloecke  (5521232 - 5521811)
	//	C2:  21 Bloecke  (5521216 - 5521232)
	//
	// Fragte ein zurueckgefallener Knoten nach einem Elternblock, antwortete
	// der Peer {"error":"block not found"} -- live geprueft fuer Hoehe
	// 5521000 und 5000000. Die Waise war damit NIE aufloesbar: der Knoten
	// sammelte 425 Waisen in 90 Sekunden, fiel weiter zurueck und kam nur
	// durch einen eigenen Resync zurueck -- der ihm dann selbst die Historie
	// nahm. Ein Kreislauf, der sich selbst traegt, und die Ursache der
	// Instabilitaet, die uns einen ganzen Tag gekostet hat.
	//
	// # WARUM DAS BEWAHREN SICHER IST
	//
	// Bloecke werden per HASH abgefragt (/api/block?hash=, /api/blocks/by-hash),
	// und ein Hash ist eine Inhaltsadresse: der Anfragende bekommt genau den
	// Block zu diesem Hash oder gar keinen. Er prueft Signatur und
	// Hash-Uebereinstimmung selbst. Einen falschen Block unterzuschieben ist
	// damit nicht moeglich, unabhaengig davon, auf welchem Zweig er einmal lag.
	//
	// Oberhalb der Snapshot-Hoehe wird trotzdem geloescht: dort liegt der
	// abweichende Schwanz, den dieser Resync gerade verwirft, und der koennte
	// ueber die HOEHENBASIERTE Auslieferung (/api/blocks?min_height=) als
	// "der Block an Hoehe N" herausgehen. Das waere eine echte
	// Fehlinformation.
	//
	// # WARUM DAS NICHT IN DIE ZEITUEBERSCHREITUNG LAEUFT
	//
	// Der Grund fuer das urspruengliche TRUNCATE war ein DELETE ueber 4,38
	// Millionen Zeilen, das statement_timeout riss (siehe oben). Hier wird nur
	// der Schwanz OBERHALB der Snapshot-Hoehe geloescht -- bei einer
	// Divergenz sind das Hunderte bis Tausende Zeilen, nicht Millionen. Das
	// statement_timeout ist in dieser Transaktion ohnehin aufgehoben.
	if snap.Height > 0 {
		if _, err := tx.Exec(`DELETE FROM chain_blocks WHERE height > $1`, snap.Height); err != nil {
			return fail(fmt.Errorf("resync: could not clear diverged blocks above %d: %w", snap.Height, err))
		}
	} else if _, err := tx.Exec(`TRUNCATE chain_blocks`); err != nil {
		// Ohne Snapshot-Hoehe gibt es keinen sicheren Schnitt -- dann wie bisher.
		return fail(fmt.Errorf("resync: could not clear chain_blocks: %w", err))
	}
	// FIX (audit recheck3, P1 — "Snapshot/Resync verliert Chain-seitige
	// bio_hashes"): this used to DELETE FROM bio_hashes here and then only
	// reinsert rows where br.BioHash != "" — which is NEVER true, since
	// ExportSnapshot deliberately never populates BioHash (privacy — see
	// its own comment). The net effect was an unconditional, one-way wipe
	// of this node's entire bio_hashes table on every resync, with no way
	// for THIS mechanism to ever restore it, while still being labeled
	// "authoritative" replace — exactly the dishonesty the audit flagged:
	// a resync can't authoritatively restore data it never had a copy of
	// in the first place. bio_hashes is local-node bookkeeping (see
	// SaveBioHash's comment: a secondary, best-effort lookup index, not a
	// security boundary, not consensus state) — left untouched here,
	// consistent with it never being part of what this snapshot exports.
	var saveErr error
	cs.accounts.Range(func(_ string, acc *AccountState) bool {
		// saveAccountToDBCtx routes through cs.dbExecCtx(ctx), which returns
		// tx (captured above) — joins this transaction.
		if err := cs.saveAccountToDBCtx(ctx, acc); err != nil {
			saveErr = fmt.Errorf("resync: could not save account %s: %w", acc.Address, err)
			return false
		}
		return true
	})
	if saveErr != nil {
		return fail(saveErr)
	}
	if err := cs.unternehmenAusSnapshot(ctx, snap.Unternehmen, true); err != nil {
		return fail(fmt.Errorf("resync: %w", err))
	}
	if snap.Pool != nil {
		if err := cs.savePoolToDBCtx(ctx); err != nil {
			return fail(fmt.Errorf("resync: could not save pool: %w", err))
		}
	}
	for nullifier, wallet := range snap.Nullifiers {
		if _, err := tx.Exec(
			`INSERT INTO nullifiers (nullifier, wallet_address) VALUES ($1, $2)`,
			nullifier, strings.ToLower(wallet),
		); err != nil {
			return fail(fmt.Errorf("resync: could not insert nullifier: %w", err))
		}
	}
	for _, br := range snap.BioRegistrations {
		if _, err := tx.Exec(
			`INSERT INTO bio_registrations (commitment, wallet_address, bio_hash) VALUES ($1, $2, $3) ON CONFLICT (commitment) DO NOTHING`,
			br.Commitment, strings.ToLower(br.WalletAddress), br.BioHash,
		); err != nil {
			return fail(fmt.Errorf("resync: could not insert bio_registration: %w", err))
		}
	}
	for _, t := range snap.Treuhand {
		if _, err := tx.Exec(
			`INSERT INTO escrow_accounts (wallet_address, amount, moved_at) VALUES ($1, $2, $3)`,
			strings.ToLower(t.Wallet), t.Amount, t.MovedAt,
		); err != nil {
			return fail(fmt.Errorf("resync: could not insert escrow: %w", err))
		}
	}
	// Validator-Register ersetzend; Unterschriften oben vor der Sperre geprueft.
	if err := snapshotKoepfeImportieren(tx, snap.Koepfe, nowUnix(), true); err != nil {
		return fail(fmt.Errorf("resync: block heads: %w", err))
	}
	if err := validatorenImportieren(tx, snap.Validatoren, true, validatorenBis); err != nil {
		return fail(fmt.Errorf("resync: validator register: %w", err))
	}
	if err := verlaufImportieren(tx, snap.ValidatorVerlauf, snap.Validatoren, true); err != nil {
		return fail(fmt.Errorf("resync: validator history: %w", err))
	}
	// Authoritative: every StateRoot-relevant config key takes the
	// snapshot's value unconditionally, unlike ImportSnapshotFromURL's
	// merge mode which never overwrites an existing key. setConfigValueCtx now
	// routes through cs.dbExec() too (audit recheck3, P0 #2), so this joins
	// the same transaction instead of auto-committing separately.
	// Der letzte Checkpoint geht in die StateRoot: fehlt er im Snapshot,
	// darf kein eigener alter Wert stehen bleiben.
	if _, da := snap.ChainConfig[letzterCheckpointSchluessel]; !da {
		if err := cs.setConfigValueCtx(ctx, letzterCheckpointSchluessel, ""); err != nil {
			return fail(fmt.Errorf("resync: could not clear %s: %w", letzterCheckpointSchluessel, err))
		}
	}
	// Ebenso der Satzplan (satz_plan.go).
	if _, da := snap.ChainConfig[satzKonfigSchluessel]; !da {
		if err := cs.setConfigValueCtx(ctx, satzKonfigSchluessel, ""); err != nil {
			return fail(fmt.Errorf("resync: could not clear %s: %w", satzKonfigSchluessel, err))
		}
	}
	// Ebenso das Pruefer-Register (verifier_register.go).
	if _, da := snap.ChainConfig[verifierKonfigSchluessel]; !da {
		if err := cs.setConfigValueCtx(ctx, verifierKonfigSchluessel, ""); err != nil {
			return fail(fmt.Errorf("resync: could not clear %s: %w", verifierKonfigSchluessel, err))
		}
	}
	// Ebenso das Umzugs-Register (umzug.go).
	if _, da := snap.ChainConfig[umzugKonfigSchluessel]; !da {
		if err := cs.setConfigValueCtx(ctx, umzugKonfigSchluessel, ""); err != nil {
			return fail(fmt.Errorf("resync: could not clear %s: %w", umzugKonfigSchluessel, err))
		}
	}
	// Ebenso die Mitbestimmung (mitbestimmung.go).
	if _, da := snap.ChainConfig[mitbestimmungKonfigSchluessel]; !da {
		if err := cs.setConfigValueCtx(ctx, mitbestimmungKonfigSchluessel, ""); err != nil {
			return fail(fmt.Errorf("resync: could not clear %s: %w", mitbestimmungKonfigSchluessel, err))
		}
	}
	// Ebenso das Quantengeld-Register (quanten_geld.go).
	if _, da := snap.ChainConfig[quantenGeldKonfigSchluessel]; !da {
		if err := cs.setConfigValueCtx(ctx, quantenGeldKonfigSchluessel, ""); err != nil {
			return fail(fmt.Errorf("resync: could not clear %s: %w", quantenGeldKonfigSchluessel, err))
		}
	}
	// Ebenso das Offline-Register (offline_einbindung.go).
	if _, da := snap.ChainConfig[offlineKonfigSchluessel]; !da {
		if err := cs.setConfigValueCtx(ctx, offlineKonfigSchluessel, ""); err != nil {
			return fail(fmt.Errorf("resync: could not clear %s: %w", offlineKonfigSchluessel, err))
		}
	}
	// Ebenso das Register der Variante W (quanten_w_kette.go).
	if _, da := snap.ChainConfig[quantenWKonfigSchluessel]; !da {
		if err := cs.setConfigValueCtx(ctx, quantenWKonfigSchluessel, ""); err != nil {
			return fail(fmt.Errorf("resync: could not clear %s: %w", quantenWKonfigSchluessel, err))
		}
	}
	snapshotKonfigFremdeMelden(snap.ChainConfig, nowUnix())
	for key, val := range snap.ChainConfig {
		if err := pruefeSnapshotKonfig(key, val); err != nil {
			return fail(fmt.Errorf("resync: config %q: %w", key, err))
		}
		if !snapshotKonfigUebernehmen(key, nowUnix()) {
			continue
		}
		if err := cs.setConfigValueCtx(ctx, key, val); err != nil {
			return fail(fmt.Errorf("resync: could not set config %q: %w", key, err))
		}
	}
	if err := cs.satzPlanLaden(ctx); err != nil {
		return fail(fmt.Errorf("resync: %s: %w", satzKonfigSchluessel, err))
	}
	if err := cs.verifierRegisterLaden(ctx); err != nil {
		return fail(fmt.Errorf("resync: %s: %w", verifierKonfigSchluessel, err))
	}
	if err := cs.umzugRegisterLaden(ctx); err != nil {
		return fail(fmt.Errorf("resync: %s: %w", umzugKonfigSchluessel, err))
	}
	if err := cs.mitbestimmungLaden(ctx); err != nil {
		return fail(fmt.Errorf("resync: %s: %w", mitbestimmungKonfigSchluessel, err))
	}
	if err := cs.quantenGeldLaden(ctx); err != nil {
		return fail(fmt.Errorf("resync: %s: %w", quantenGeldKonfigSchluessel, err))
	}
	if err := cs.offlineLaden(ctx); err != nil {
		return fail(fmt.Errorf("resync: %s: %w", offlineKonfigSchluessel, err))
	}
	if err := cs.quantenWLaden(ctx); err != nil {
		return fail(fmt.Errorf("resync: %s: %w", quantenWKonfigSchluessel, err))
	}
	if snap.Height > 0 {
		if err := cs.setConfigValueCtx(ctx, "snapshot_import_height", fmt.Sprintf("%d", snap.Height)); err != nil {
			return fail(fmt.Errorf("resync: could not set snapshot_import_height: %w", err))
		}
		// Set max_block_height to 0, NOT snap.Height, as the DEFAULT here:
		// dag.height is seeded from max_block_height at startup, and
		// doSyncOnce pages forward from dag.height - syncOverlap. If we
		// stored snap.Height unconditionally, the first sync cycle would
		// request blocks near snap.Height — but dag.blocks only contains
		// genesis at this point (chain_blocks was just cleared above), so
		// every arriving block's parent hash would be missing and the entire
		// chain would orphan permanently -- UNLESS a verified real block gets
		// seeded at that height first. See SeedTrustedCheckpoint (called by
		// main.go right after this function returns, before
		// RefreshBootHeightAfterSnapshotImport reads max_block_height back
		// out): on success it overwrites max_block_height with the real,
		// independently-verified checkpoint height and seeds dag.blocks with
		// the actual block, making a 0-height genesis walk unnecessary. This
		// function always writes "0" first as the safe default that a
		// checkpoint-seed failure (peer unreachable, verification failed,
		// etc.) can never leave the node worse off than today's baseline.
		// With max_block_height = 0, the node
		// restarts at dag.height = 0 and syncs ALL block headers sequentially
		// from genesis; replay is skipped for heights ≤ snapshot_import_height
		// (see zustandEnthaelt), so account state stays
		// correct. bootHeight is still set correctly via snapshot_import_height
		// in RefreshBootHeightAfterSnapshotImport.
		if err := cs.setConfigValueCtx(ctx, "max_block_height", "0"); err != nil {
			return fail(fmt.Errorf("resync: could not reset max_block_height: %w", err))
		}
		// Reset the finalized checkpoint too (P0, 2026-07-02 bootstrap-deadlock):
		// chain_blocks was just wiped and max_block_height set to 0 for a clean
		// genesis-up re-sync. A stale finalized_height left over from BEFORE the
		// wipe (confirmed live on Contabo: finalized_height=67293 with ZERO rows
		// in chain_blocks) is incoherent — the node believes it has finalized a
		// height it can no longer produce a single block below, and the catch-up
		// deadlocks: everything below the stale checkpoint is treated as
		// already-final history that never re-arrives, so the DAG can never be
		// rebuilt from genesis and every block above orphans forever. This is
		// exactly why the FIRST resync of a node works but a SECOND one (after
		// finalization has advanced) hangs. Re-finalization happens naturally via
		// maybeAdvanceFinalizedCheckpoint as the node re-syncs the canonical chain.
		//
		// FIX (P0, 2026-07-03 night): this used to write "0" via the plain
		// setConfigValueCtx calls below directly — which only ever touch chain_config
		// in the DB, never GetFinalizedCheckpoint's in-memory cache
		// (finalizedHeightCache/finalizedCacheLoaded, added by the same night's
		// earlier cadence fix). NewBlockchain's own startup incoherence check
		// (see its call to GetFinalizedCheckpoint) populates that cache from
		// whatever was in the DB BEFORE this resync ever runs — and once
		// finalizedCacheLoaded is true, GetFinalizedCheckpoint NEVER reads the DB
		// again for the rest of this process's life, regardless of what any other
		// code path writes there. Confirmed live: a full resync correctly wiped
		// chain_blocks and dag.height back to 0, but isFinalityViolation kept
		// rejecting every incoming block as "below finalized checkpoint 172871" —
		// the exact stale pre-resync value, permanently deadlocking catch-up
		// again, the identical failure mode this whole reset exists to prevent,
		// just relocated from the DB layer to the cache layer that didn't exist
		// when this code was first written. ResetFinalizedCheckpointCtx resets both
		// atomically; use it instead of reimplementing half of it here.
		if err := cs.ResetFinalizedCheckpointCtx(withTx(context.Background(), tx)); err != nil {
			return fail(fmt.Errorf("resync: could not reset finalized checkpoint: %w", err))
		}
	}

	// Die Untergrenze des WAL in derselben Transaktion. Dieser Ersatz ist der
	// Weg, fuer den es sie gibt (markWALSupersededByStateReplacement): Ohne
	// sie spielte der naechste Start die ganze Geschichte des WAL ueber den
	// eben ersetzten Zustand (live auf Contabo2: 153.429 Saetze, 74 Konten
	// negativ, dauerhaft eine andere StateRoot). Stuende sie erst nach dem
	// Commit in eigenen Schreibvorgaengen, fehlte sie, wenn der Prozess
	// dazwischen stirbt. Ist die Datei da, aber nicht lesbar, oder scheitert
	// das Schreiben, wird nichts ersetzt.
	bodenKopf, bodenOK, err := cs.walKopfFuerBoden()
	if err != nil {
		return fail(fmt.Errorf("resync: WAL recovery floor: %w", err))
	}
	if bodenOK {
		if err := walBodenSetzen(tx, bodenKopf); err != nil {
			return fail(fmt.Errorf("resync: WAL recovery floor: %w", err))
		}
	}

	// FIX (audit 2026-06-28 recheck 4, P0-2): cs.mu used to be released here,
	// BEFORE the commit below — making the freshly-replaced in-memory
	// state visible to every other goroutine while the DB transaction
	// itself was still pending. A concurrent caller could read the new
	// memory state and write against cs.db (cs.activeTx was already nil)
	// before this commit's outcome was even known; if the commit then
	// failed and triggered a revert, that concurrent write would be
	// clobbered without ever being told its assumptions were invalidated.
	// cs.mu now stays held through the commit decision itself, and a commit
	// that reports an error restarts the node under it (commitOderNeustart)
	// instead of reverting. Only a commit that surely wrote nothing
	// (errNichtFestgeschrieben) restores the old memory, like fail before the
	// commit; the Rollback in fail then does nothing.
	cs.setActiveTx(nil)
	if err := commitOderNeustart(tx, "Resync"); err != nil {
		if errors.Is(err, errNichtFestgeschrieben) {
			return fail(fmt.Errorf("resync: commit failed, nothing committed (rolled back): %w", err))
		}
		// Nur erreicht, wenn atomicNeustart im Test ersetzt ist: Speicher und
		// Datenbank bleiben, wie sie sind.
		sperre.entsperren()
		return fmt.Errorf("resync: commit failed, outcome unknown (not rolled back): %w", err)
	}
	cs.finalitaetNachtragen()
	walBodenMelden(bodenKopf)
	// Reseed the state-root accumulators from the authoritative post-resync DB:
	// the bulk replace above bypassed the incremental hooks, so accountSetXOR/
	// nullifierSetXOR must be recomputed before the next StateRoot. This is what
	// makes a resynced node's root match the healthy peer it copied — the whole
	// point of the resync. Still under cs.mu.
	cs.rebuildStateAccumulators()
	sperre.entsperren()
	cs.nullifierStatistik()

	// FIX (audit recheck3, P0 #1): used to only log this and return success
	// regardless — a resync could report "done" while the EVM mirror, which
	// every eth_* RPC call and the V7 contract's own view of balances reads
	// from, silently diverged from the Go-state the rest of this function
	// just correctly resynced. The Go-state DB transaction above already
	// committed by this point (EVM is a derived mirror, not the source of
	// truth, so it can't reasonably be folded into the same SQL
	// transaction) — but the caller must still be told this didn't fully
	// succeed instead of seeing a bare "✓ Replaced local state" message.
	if err := cs.MigrateEVMFromGoState(V7_CONTRACT_ADDR); err != nil {
		return fmt.Errorf("resync: Go-state committed successfully, but EVM mirror migration failed (EVM state may now be inconsistent — re-run resync to retry the mirror step): %w", err)
	}

	// Der Resync ist der Vorgang, der die Divergenz behebt, die der
	// Uebersprungen-Zaehler meldet -- also ist er auch die einzige Stelle,
	// an der der Zaehler abgeraeumt gehoert. Siehe zustand_ablehnung.go.
	cs.UebersprungeneZuruecksetzen()
	fmt.Printf("[RESYNC] ✓ Replaced local state with %d accounts, %d nullifiers, %d bio-registrations from snapshot\n",
		len(snap.Accounts), len(snap.Nullifiers), len(snap.BioRegistrations))
	return nil
}

// fetchAndVerifyBlockFromPeer fetches the single block at height from
// baseURL's /api/block endpoint and cryptographically verifies it exactly
// like AddPeerBlock does for any other incoming block: recomputed hash must
// match the claimed hash, and the ECDSA signature must recover to the
// claimed proposer. This gives the same trust guarantee as accepting the
// block over normal peer gossip — no new "blind trust" is introduced by
// fetching it out-of-band via a plain GET instead.
func fetchAndVerifyBlockFromPeer(baseURL string, height int64) (*Block, error) {
	client := &http.Client{
		Timeout: 30 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
		Transport: &http.Transport{DialContext: snapshotDial},
	}
	resp, err := client.Get(fmt.Sprintf("%s/api/block?height=%d", strings.TrimRight(baseURL, "/"), height))
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("peer returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("read failed: %w", err)
	}
	var block Block
	if err := json.Unmarshal(body, &block); err != nil {
		return nil, fmt.Errorf("parse failed: %w", err)
	}
	if err := verifyFetchedBlock(&block, height); err != nil {
		return nil, err
	}
	return &block, nil
}

// verifyFetchedBlock is fetchAndVerifyBlockFromPeer's cryptographic-checks
// half, split out as a pure function (no network I/O) so it's directly unit
// testable without needing pinningDialer to allow a loopback test server —
// see block_ghostdag_lookup_test.go's TestVerifyFetchedBlock* cases.
func verifyFetchedBlock(block *Block, height int64) error {
	if block.Height != height {
		return fmt.Errorf("peer returned block at height %d, expected %d", block.Height, height)
	}
	if expected := calculateBlockHash(block); expected != block.Hash {
		return fmt.Errorf("hash mismatch: claimed %s, computed %s", block.Hash, expected)
	}
	if block.Signature == "" {
		return fmt.Errorf("block has no signature")
	}
	sigBytes, err := hex.DecodeString(block.Signature)
	if err != nil || len(sigBytes) != 65 {
		return fmt.Errorf("malformed signature")
	}
	hashBytes, err := hex.DecodeString(block.Hash)
	if err != nil {
		return fmt.Errorf("malformed hash: %w", err)
	}
	pubkeyBytes, err := crypto.Ecrecover(hashBytes, sigBytes)
	if err != nil {
		return fmt.Errorf("signature recovery failed: %w", err)
	}
	pubkey, err := crypto.UnmarshalPubkey(pubkeyBytes)
	if err != nil {
		return fmt.Errorf("invalid public key: %w", err)
	}
	recoveredAddr := strings.ToLower(crypto.PubkeyToAddress(*pubkey).Hex())
	if recoveredAddr != strings.ToLower(block.Proposer) {
		return fmt.Errorf("signature mismatch: signer %s, proposer %s", recoveredAddr, block.Proposer)
	}
	return nil
}

// filterAndVerifySiblings is fetchAndVerifySiblingsAtHeight's pure
// filtering+verification half, split out (mirroring verifyFetchedBlock's own
// split from fetchAndVerifyBlockFromPeer) so it's directly unit testable
// without needing pinningDialer to allow a loopback test server. Keeps only
// candidates at exactly height, skips the genesis block, and drops any
// candidate that fails cryptographic verification — a bad/malformed sibling
// from a misbehaving peer is silently skipped, not fatal to the others.
func filterAndVerifySiblings(candidates []*Block, height int64) []*Block {
	var verified []*Block
	for _, b := range candidates {
		if b.Height != height || b.IsGenesis {
			continue
		}
		if err := verifyFetchedBlock(b, height); err != nil {
			continue // best-effort — see fetchAndVerifySiblingsAtHeight's own comment
		}
		verified = append(verified, b)
	}
	return verified
}

// fetchAndVerifySiblingsAtHeight fetches every block at exactly height
// (not just the canonical one) from baseURL and independently verifies
// each — see SeedTrustedCheckpoint's own FIX comment for why this exists.
// Uses /api/blocks?min_height=height-1, which returns every DAG sibling in
// range (unlike /api/block?height=, which resolves to a single canonical
// choice via GetBlockByHeight), then filters to exactly this height. A
// per-block verification failure is skipped, not fatal to the whole call —
// the canonical block (verified separately by fetchAndVerifyBlockFromPeer)
// is what actually matters for the checkpoint itself; siblings are a
// best-effort completeness improvement.
func fetchAndVerifySiblingsAtHeight(baseURL string, height int64) ([]*Block, error) {
	client := &http.Client{
		Timeout: 30 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
		Transport: &http.Transport{DialContext: snapshotDial},
	}
	resp, err := client.Get(fmt.Sprintf("%s/api/blocks?min_height=%d&limit=500", strings.TrimRight(baseURL, "/"), height-1))
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("peer returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, fmt.Errorf("read failed: %w", err)
	}
	var candidates []*Block
	if err := json.Unmarshal(body, &candidates); err != nil {
		return nil, fmt.Errorf("parse failed: %w", err)
	}
	verified := filterAndVerifySiblings(candidates, height)
	return verified, nil
}

// SeedTrustedCheckpoint is the durable-resync speedup: instead of the
// genesis-only reset RefreshBootHeightAfterSnapshotImport otherwise performs
// after a RESYNC_FROM_SNAPSHOT, this fetches and independently verifies the
// REAL block at the just-imported snapshot's height from primaryURL, and if
// it checks out, persists it as the new trusted root -- so the resync only
// needs to replay the handful of blocks produced since, not the entire
// chain since genesis.
//
// FIX (durable fix, 2026-07-03): before this, EVERY auto-heal/manual resync
// re-walked the full historical block-header chain from height 0, no matter
// how far the chain had actually progressed (140,000+ blocks tonight) --
// slow, and prone to exactly the historical-orphan-wall problem this whole
// session kept re-encountering (permanently-lost early blocks needing
// ALLOW_RUNTIME_ORPHAN_BRIDGE + a 15-minute abandon timer per hash). The
// chain already maintains a hard finality checkpoint that every honest node
// treats as a trust boundary no reorg may cross -- RESYNC just never used
// it, unconditionally rebuilding from genesis regardless. This seeds that
// same trust boundary directly: unlike a synthetic-checkpoint stub (a
// height/hash-only placeholder with BlueScore forced to 0, carrying no
// verified content), the checkpoint block seeded here is the REAL,
// signature-verified block -- there is nothing "unverified" about it, so it
// never counts toward UnverifiedSyntheticCheckpointCount and never gates
// production the way a stub above bootHeight would.
//
// Called after a successful ResyncFromSnapshotURL, before
// RefreshBootHeightAfterSnapshotImport reads max_block_height back out.
// Returns false (with no partial side effects beyond logging) on any
// failure -- the caller falls back to the existing, slower-but-always-safe
// genesis walk automatically, since max_block_height stays at the "0" value
// ResyncFromSnapshotURL already wrote.
func (dag *BlockDAG) SeedTrustedCheckpoint(primaryURL string) bool {
	if primaryURL == "" || dag.state == nil || dag.state.db == nil {
		return false
	}
	heightStr := dag.state.getConfigValueDB("snapshot_import_height")
	var height int64
	if _, err := fmt.Sscanf(heightStr, "%d", &height); err != nil || height <= 0 {
		return false
	}
	block, err := fetchAndVerifyBlockFromPeer(primaryURL, height)
	if err != nil {
		fmt.Printf("[RESYNC] ⚠ Could not seed a trusted checkpoint at height %d (%v) — falling back to a full genesis resync\n", height, err)
		return false
	}
	if err := dag.state.SaveBlockToDB(block, true); err != nil {
		fmt.Printf("[RESYNC] ⚠ Verified checkpoint block at height %d but could not persist it (%v) — falling back to a full genesis resync\n", height, err)
		return false
	}
	if err := dag.state.setConfigValueDB("max_block_height", fmt.Sprintf("%d", block.Height)); err != nil {
		fmt.Printf("[RESYNC] ⚠ Verified and saved checkpoint block at height %d but could not update max_block_height (%v) — falling back to a full genesis resync\n", height, err)
		return false
	}
	dag.state.SetFinalizedCheckpoint(block.Hash, block.Height, block.BlueScore)
	fmt.Printf("[RESYNC] ✓ Seeded trusted checkpoint at height %d (%s..., blue_score %d) from %s — resync will replay forward from here instead of genesis\n",
		block.Height, block.Hash[:min(16, len(block.Hash))], block.BlueScore, primaryURL)

	// FIX (P0, 2026-07-04 — true root cause of a night of persistent
	// non-convergence, found live via a byte-for-byte reproduction against
	// the real primary): only the CANONICAL block at the checkpoint height
	// was ever seeded. GHOSTDAG routinely has multiple concurrently-produced
	// blocks (siblings) at the same height, and a later block's merge set
	// can legitimately reference ANY of them as a parent — not just the one
	// GetBlockByHeight picks as canonical. Confirmed live: the very first
	// blocks fetched above a fresh checkpoint referenced a sibling at the
	// checkpoint's OWN height that was never seeded, so ghostdagBlockLookup
	// could never resolve it — permanently orphaning that block and
	// everything built on top, no matter how many sync passes ran, because
	// deepScan's floor deliberately never re-fetches anything at or below
	// the checkpoint (see deepScanFloor's own comment for why that's
	// otherwise correct and necessary). Best-effort: a failure here doesn't
	// invalidate the checkpoint itself, just means fewer siblings are
	// available to resolve against — strictly a completeness improvement
	// over seeding only the canonical block.
	//
	// FIX (2026-07-07 — closes the residual gap this comment already flagged
	// above): querying only primaryURL misses a sibling that simply hadn't
	// propagated to primaryURL YET at the exact moment of this resync — an
	// ordinary cross-provider timing race, not a defect in primaryURL. Once
	// isFinalityViolation's hard wall (finalityHeightSlack=50 blocks) moves
	// past this height, a sibling missed here can never be recovered —
	// maybeAdvanceFinalizedCheckpoint only ever advances forward, and
	// AddPeerBlock hardens it on every accepted peer block with no equivalent
	// "corroborated by more than one source" gate. Widening the sibling fetch
	// to every OTHER already-configured/known seed — seedURLs() (
	// PRIMARY_NODE_URL + PRIMARY_NODE_URLS, the existing dynamic
	// bootstrap-resilience mechanism StartPeerDiscovery already relies on;
	// deliberately NOT the legacy static PEER_NODES list) plus whatever
	// GlobalPeerRegistry already knows about — costs nothing on the common
	// single-seed deployment (both collapse back to just primaryURL) and
	// closes the gap wherever more than one seed/peer is actually reachable.
	sources := []string{primaryURL}
	seenSource := map[string]bool{strings.TrimRight(primaryURL, "/"): true}
	addSource := func(u string) {
		u = strings.TrimRight(u, "/")
		if u == "" || seenSource[u] {
			return
		}
		seenSource[u] = true
		sources = append(sources, u)
	}
	selfURL := strings.TrimRight(NormalizeNodeURL(os.Getenv("SELF_URL")), "/")
	for _, u := range seedURLs(selfURL) {
		addSource(u)
	}
	for _, u := range GlobalPeerRegistry.ActivePeers(selfURL) {
		addSource(u)
	}

	seenSiblingHash := map[string]bool{block.Hash: true}
	saved := 0
	anyErr := false
	for _, src := range sources {
		siblings, sibErr := fetchAndVerifySiblingsAtHeight(src, height)
		if sibErr != nil {
			anyErr = true
			fmt.Printf("[RESYNC] ⚠ Could not fetch sibling blocks at checkpoint height %d from %s (%v)\n", height, src, sibErr)
			continue
		}
		for _, sib := range siblings {
			if seenSiblingHash[sib.Hash] {
				continue // already saved (the canonical block, or a sibling another source also returned)
			}
			seenSiblingHash[sib.Hash] = true
			if err := dag.state.SaveBlockToDB(sib, true); err != nil {
				fmt.Printf("[RESYNC] ⚠ Could not persist sibling block %s... at checkpoint height %d (%v)\n", sib.Hash[:min(16, len(sib.Hash))], height, err)
				continue
			}
			saved++
		}
	}
	if saved > 0 {
		fmt.Printf("[RESYNC] ✓ Also seeded %d sibling block(s) at checkpoint height %d (across %d source(s)) — later blocks referencing them as a merge parent can now resolve\n", saved, height, len(sources))
	} else if anyErr {
		fmt.Printf("[RESYNC] ⚠ No siblings recovered at checkpoint height %d from any of %d source(s) — checkpoint still valid, but a later block referencing a non-canonical sibling here may orphan permanently\n", height, len(sources))
	}
	return true
}

// replaceInMemoryFromSnapshotLocked overwrites cs.accounts/cs.pool/cs.nullifiers
// with snap's contents. Caller must hold cs.mu.
func (cs *ChainState) replaceInMemoryFromSnapshotLocked(snap *StateSnapshot) {
	fresh := newShardedAccounts()
	for _, acc := range snap.Accounts {
		acc.Address = strings.ToLower(acc.Address)
		fresh.Set(acc.Address, acc)
	}
	cs.accounts = fresh
	cs.kontenErsetzt.Add(1)
	// Ein anderer Stand: wo die laufende Umlaufrunde steht, ist unbekannt
	// (nachrechnen_umlauf.go) -- bis zur naechsten Rundenmarke nichts melden.
	cs.umlaufRunde = umlaufRundePruefung{unsicher: true}
	if snap.Pool != nil {
		cs.pool = snap.Pool
	}
	// Die neue Map erst ganz fuellen, dann unter nullifiersMu einsetzen:
	// nullifierBenutzt liest das Feld und die Map ohne cs.mu (siehe das Feld
	// nullifiersMu).
	nullifiers := make(map[string]string, len(snap.Nullifiers))
	for nullifier, wallet := range snap.Nullifiers {
		nullifiers[nullifier] = strings.ToLower(wallet)
	}
	cs.nullifiersMu.Lock()
	cs.nullifiers = nullifiers
	cs.nullifiersMu.Unlock()
}

// resyncBackwardsTolerance is how far behind local height a resync snapshot may
// be before it is refused outright.
//
// A snapshot is always a little stale by the time it is validated and applied,
// and a node under load keeps advancing during the fetch, so a small backwards
// step is normal and harmless — those blocks come back from peers immediately.
// 1,000 blocks is roughly seventeen minutes at BLOCK_TIME=1s: far more slack
// than any real fetch needs, and still nowhere near the millions that separate a
// healthy validator from an empty one.
const resyncBackwardsTolerance = 1000

// resyncRegressionMessage is the refusal an operator actually reads. Split out
// so its content can be pinned by a test: meeting this at 3am, the numbers and
// the deliberate override are the whole point of the message.
func resyncRegressionMessage(peerURL string, snapHeight, localHeight int64) string {
	behind := localHeight - snapHeight
	return fmt.Sprintf(
		"refusing resync: the snapshot from %s is at height %d, %d blocks BEHIND this node's %d — "+
			"resync replaces local state wholesale, so this would discard %d blocks of real history. "+
			"If that rollback is intended, set ALLOW_RESYNC_REGRESSION=true",
		peerURL, snapHeight, behind, localHeight, behind)
}
