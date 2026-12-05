package keeper

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ethereum/go-ethereum/crypto"

	"github.com/hanoi96international-gif/aequitas-chain/x/humanity/mpc"
)

// ─── PEER REGISTRY ───────────────────────────────────────────────────────────

// PeerRegistry tracks known peer nodes with heartbeat timestamps.
//
// DOC FIX (audit 2026-08-14): this used to say "the primary node
// (IS_PRIMARY_NODE=true) collects registrations from secondary nodes". That
// has not been true for a long time and actively misleads — nothing in this
// file, or anywhere else, branches on IS_PRIMARY_NODE. EVERY node accepts
// /api/peers/register and serves /api/peers; "primary" is purely a matter of
// which URL other operators happen to have configured as their seed, not a
// role the code assigns or enforces. IS_PRIMARY_NODE today controls exactly
// two things, neither of them peer-related: the cosmetic "is_primary" field
// in /api/status, and the RESET_DB_STATE refusal in resetDBStateForBootstrap
// (state.go). Daily pool distribution is likewise decentralized — every node
// is eligible, deduplicated via TryLockDistribution's Postgres CAS (see
// main.go's own comment on the distribution round).
var GlobalPeerRegistry = &PeerRegistry{peers: make(map[string]time.Time)}

type PeerRegistry struct {
	mu    sync.RWMutex
	peers map[string]time.Time // URL → last heartbeat

	// mpcReady records which peers advertised that they can actually serve the
	// duplicate check.
	//
	// Committee selection draws from candidates by hash. Without this it would
	// draw from EVERY registered peer, including ones that never enabled MPC —
	// and a drawn member that cannot take part stalls every comparison the
	// committee is asked for, halting registration for everybody. The default is
	// false, so a peer running older code, or one that simply does not offer the
	// service, is never drawn.
	mpcReady map[string]bool

	// signingAddr maps URL → the peer's validator signing address, recorded
	// when a peer registers and proves ownership of that key.
	//
	// The registration endpoint has always received both halves and kept only
	// the URL, which left nothing able to answer "which address is reachable
	// where". MPC committee selection needs exactly that join: a validator can
	// only be a committee member if its endpoint is known AND its signing
	// address is known, because peers authenticate its contributions against
	// that address.
	signingAddr map[string]string

	// angelegtMit: URL -> Signieradresse, mit der der Eintrag neu angelegt
	// wurde, solange sich die URL seitdem nur mit dieser Adresse gemeldet
	// hat. Fehlt, wenn er ohne Adresse neu kam; faellt weg, sobald sich die
	// URL ohne Adresse oder mit einer anderen meldet. register braucht das,
	// wenn eine Signieradresse die URL wechselt: Einen Eintrag, den sie
	// selbst angelegt hat und den sonst niemand meldet, entfernt sie ganz;
	// jeden anderen laesst sie ohne Adresse stehen.
	angelegtMit map[string]string
}

func (pr *PeerRegistry) Register(url string) {
	pr.RegisterWithAddress(url, "")
}

// RegisterWithAddress records a peer's URL together with the signing address it
// authenticated as.
//
// An empty address records the heartbeat but leaves the peer ineligible for MPC
// committee membership — correct, because without a verified address there is
// nothing to check its contributions against.
//
// It says NOTHING about MPC, and that distinction is the whole point of the
// split below. This used to call RegisterWithMPC(url, addr, false), which meant
// every ordinary heartbeat asserted "this peer does not serve MPC" — and
// Register() runs on every sync cycle. Any peer that had advertised readiness
// was demoted again within seconds, so the candidate list could never hold more
// than the node itself and no committee could ever be formed. Measured
// 2026-08-23 on both boxes: 503 "1 validators advertise an MPC endpoint, need
// 2". Silence is not the same as "no", and only the authenticated registration
// that actually carries the field gets to answer the question.
func (pr *PeerRegistry) RegisterWithAddress(url, signingAddress string) {
	pr.register(url, signingAddress, nil)
}

// RegisterWithMPC additionally records whether the peer offers to serve the
// private duplicate check.
func (pr *PeerRegistry) RegisterWithMPC(url, signingAddress string, mpcReady bool) {
	pr.register(url, signingAddress, &mpcReady)
}

// register is the one writer. mpcReady == nil means "this caller does not know",
// which leaves any previously recorded answer untouched.
//
// Die Liste ist begrenzt: Kommt eine neue Adresse, raeumt register zuerst
// Eintraege weg, die laenger als peerVergessenNach nichts gemeldet haben.
// Haelt die Liste danach noch peerRegistryMax Adressen, verdraengt eine
// Anmeldung mit Signieradresse den am laengsten stillen Eintrag ohne
// Signieradresse; sonst bleibt die neue Adresse draussen. So kann eine Liste
// voller Adressen ohne Nachweis (etwa aus der Antwort eines Seeds) keinen
// Validator aussperren, der sich mit seiner Adresse anmeldet. Bekannte
// Adressen melden sich weiter.
//
// Je Signieradresse gilt hoechstens eine URL: Meldet sich eine Signieradresse
// unter einer neuen URL an, verliert ihr alter Eintrag die Signieradresse und
// die MPC-Angabe. Sonst belegte ein einzelner gebundener Schluessel mit
// wechselnden URLs (eine Anmeldung je registrationRateLimitWindow) Platz um
// Platz, den nichts verdraengt, bis kein anderer Validator mehr hineinkommt
// (erste Pruefung von #728, niedrig 1). MPCCandidates zaehlte ihn dann auch
// mehrfach. Hat die Signieradresse den alten Eintrag selbst angelegt und hat
// sich die URL seitdem nur mit ihr gemeldet (angelegtMit), faellt er ganz
// weg. Jeden anderen Eintrag laesst sie ohne Adresse stehen:
// /api/peers/register prueft nicht, wem eine URL gehoert. Sonst koennte ein
// gebundener Schluessel erst die URL eines anderen Peers beanspruchen und
// dann mit einem Wechsel dessen Eintrag loeschen, etwa den des Seeds, der bei
// voller Liste ohne Adresse nicht zurueckkaeme (zweite Pruefung von #728,
// N1). Aus demselben Grund faellt angelegtMit weg, sobald sich eine bekannte
// URL ohne Adresse oder mit einer anderen meldet: Ein Schluessel kann eine
// URL anlegen, bevor sich der echte Peer meldet, etwa der Seed, den
// registerAndDiscover erst nach der Anmeldung bei ihm eintraegt (Pruefung von
// #729, N1a).
func (pr *PeerRegistry) register(url, signingAddress string, mpcReady *bool) {
	if url == "" {
		return
	}
	url = strings.TrimRight(url, "/")
	pr.mu.Lock()
	defer pr.mu.Unlock()
	if addr := strings.ToLower(signingAddress); addr != "" {
		for alt, a := range pr.signingAddr {
			if a != addr || alt == url {
				continue
			}
			if pr.angelegtMit[alt] == addr {
				pr.entfernenLocked(alt)
				continue
			}
			delete(pr.signingAddr, alt)
			delete(pr.mpcReady, alt)
		}
	}
	if _, bekannt := pr.peers[url]; !bekannt {
		pr.alteWegraeumenLocked(time.Now())
		if len(pr.peers) >= peerRegistryMax && (signingAddress == "" || !pr.ohneAdresseVerdraengenLocked()) {
			return
		}
		if signingAddress != "" {
			if pr.angelegtMit == nil {
				pr.angelegtMit = map[string]string{}
			}
			pr.angelegtMit[url] = strings.ToLower(signingAddress)
		}
	} else if pr.angelegtMit[url] != strings.ToLower(signingAddress) {
		delete(pr.angelegtMit, url)
	}
	pr.peers[url] = time.Now()
	if signingAddress != "" {
		if pr.signingAddr == nil {
			pr.signingAddr = map[string]string{}
		}
		pr.signingAddr[url] = strings.ToLower(signingAddress)
	}
	if mpcReady != nil {
		if pr.mpcReady == nil {
			pr.mpcReady = map[string]bool{}
		}
		pr.mpcReady[url] = *mpcReady
	}
}

// peerRegistryMax: so viele Adressen haelt PeerRegistry hoechstens.
// ActivePeers zaehlt nur Eintraege der letzten 5 Minuten; synchronisiert wird
// mit hoechstens maxSyncPeers davon.
const peerRegistryMax = 256

// peerVergessenNach: ein Eintrag, der so lange nichts gemeldet hat, wird beim
// naechsten neuen Eintrag weggeraeumt.
const peerVergessenNach = time.Hour

// ohneAdresseVerdraengenLocked entfernt den am laengsten stillen Eintrag
// ohne Signieradresse ganz (entfernenLocked). false, wenn jeder Eintrag eine
// Signieradresse hat. pr.mu gehalten.
func (pr *PeerRegistry) ohneAdresseVerdraengenLocked() bool {
	opfer, aeltester := "", time.Time{}
	for url, zuletzt := range pr.peers {
		if pr.signingAddr[url] != "" {
			continue
		}
		if opfer == "" || zuletzt.Before(aeltester) {
			opfer, aeltester = url, zuletzt
		}
	}
	if opfer == "" {
		return false
	}
	pr.entfernenLocked(opfer)
	return true
}

// alteWegraeumenLocked entfernt Eintraege, die laenger als peerVergessenNach
// nichts gemeldet haben, ganz (entfernenLocked). pr.mu gehalten.
func (pr *PeerRegistry) alteWegraeumenLocked(jetzt time.Time) {
	for url, zuletzt := range pr.peers {
		if jetzt.Sub(zuletzt) > peerVergessenNach {
			pr.entfernenLocked(url)
		}
	}
}

// entfernenLocked entfernt einen Eintrag ganz: Zeitpunkt, Signieradresse,
// MPC-Angabe und angelegtMit. pr.mu gehalten.
func (pr *PeerRegistry) entfernenLocked(url string) {
	delete(pr.peers, url)
	delete(pr.signingAddr, url)
	delete(pr.mpcReady, url)
	delete(pr.angelegtMit, url)
}

// MPCCandidates returns peers that advertise both an endpoint and a verified
// signing address, plus this node itself.
//
// Only recently-seen peers: a committee member that is not reachable cannot
// take part, and additive sharing means one absent member stalls every
// comparison the committee is asked for.
// MPCCandidates returns peers eligible for committee membership: recently seen,
// with a verified signing address, AND advertising that they serve the check.
//
// selfAddress is empty when THIS node is not an MPC party, which keeps it out of
// its own candidate list for the same reason.
func (pr *PeerRegistry) MPCCandidates(selfURL, selfAddress string) []mpc.Party {
	pr.mu.RLock()
	defer pr.mu.RUnlock()

	var out []mpc.Party
	self := strings.TrimRight(selfURL, "/")
	if self != "" && selfAddress != "" {
		out = append(out, mpc.Party{URL: self, Address: strings.ToLower(selfAddress)})
	}
	for url, lastSeen := range pr.peers {
		if url == self || time.Since(lastSeen) >= 5*time.Minute {
			continue
		}
		addr := pr.signingAddr[url]
		if addr == "" {
			continue
		}
		if !pr.mpcReady[url] {
			// Eligible only if the peer said it can serve. A committee member
			// that cannot take part stalls every comparison it is asked for.
			continue
		}
		out = append(out, mpc.Party{URL: url, Address: addr})
	}
	return out
}

// ActivePeers returns peers that sent a heartbeat in the last 5 minutes,
// excluding selfURL so a node never syncs with itself.
func (pr *PeerRegistry) ActivePeers(selfURL string) []string {
	pr.mu.RLock()
	defer pr.mu.RUnlock()
	self := strings.TrimRight(selfURL, "/")
	var result []string
	for url, lastSeen := range pr.peers {
		if time.Since(lastSeen) < 5*time.Minute && url != self {
			result = append(result, url)
		}
	}
	return result
}

func (pr *PeerRegistry) AllPeers() []string {
	pr.mu.RLock()
	defer pr.mu.RUnlock()
	result := make([]string, 0, len(pr.peers))
	for url := range pr.peers {
		result = append(result, url)
	}
	return result
}

// ─── BLOCK SYNC ──────────────────────────────────────────────────────────────

// cgnatNetz: RFC 6598 (100.64.0.0/10). Weder privat nach net.IP.IsPrivate
// noch oeffentlich: Provider-NAT, Tailscale -- und bei manchen Clouds
// interne Dienste (Alibaba-Metadaten 100.100.100.200).
var cgnatNetz = mussNetze("100.64.0.0/10")

// nichtOeffentlich: zu dieser Adresse waehlt der Knoten nie (SSRF-Schutz fuer
// pinningDialer und isAllowedPeerURL).
//
// Bis 16.10.2026 prueften beide nur Loopback, privat, Link-Local, Multicast
// und unspezifiziert. Durch rutschten CGNAT (100.64/10) und die
// Uebersetzungs- und Sonderbereiche -- NAT64 (64:ff9b::/96, 64:ff9b:1::/48)
// fuehrt auf einem Host mit NAT64-Gateway zu JEDER IPv4-Adresse, auch
// 10.0.0.1 oder 127.0.0.1 hinter dem Gateway; dazu 0/8, 198.18/15, 240/4,
// Broadcast, 6to4, Teredo (sonderNetze, leitung_netz.go).
//
// CGNAT bleibt waehlbar, wenn der Betreiber das Netz in
// AEQUITAS_FREILISTE_NETZE nennt (Validatoren im selben Tailscale-Netz) --
// nur CGNAT: ein dort genanntes RFC-1918-Netz oeffnet den Dialer nicht, das
// war nie waehlbar und bleibt es.
func nichtOeffentlich(ip net.IP) bool {
	if ip == nil || ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
		ip.IsMulticast() || ip.IsUnspecified() {
		return true
	}
	if v4 := ip.To4(); v4 != nil && v4.Equal(net.IPv4bcast) {
		return true
	}
	if inNetzen(ip, sonderNetze) {
		return true
	}
	if inNetzen(ip, cgnatNetz) {
		return !inNetzen(ip, freilisteNetze())
	}
	return false
}

// pinningDialer resolves the hostname once, verifies all IPs are public,
// then connects directly to the first IP — bypassing any subsequent DNS
// re-resolution that DNS-rebinding attacks rely on.
func pinningDialer(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	// Literal IP: skip DNS entirely and connect directly.
	// net.LookupHost("173.x.x.x") can fail on Alpine/Docker even for valid
	// public IPs because the minimal resolver doesn't handle PTR/A lookups
	// for already-resolved addresses the same way on all platforms.
	if ip := net.ParseIP(host); ip != nil {
		if nichtOeffentlich(ip) {
			return nil, fmt.Errorf("connection to private/loopback IP rejected: %s", host)
		}
		d := &net.Dialer{Timeout: 10 * time.Second}
		return d.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
	}
	// Hostname: resolve DNS and verify every IP is public (DNS-rebinding guard).
	ips, err := net.LookupHost(host)
	if err != nil || len(ips) == 0 {
		return nil, fmt.Errorf("DNS lookup failed for %s", host)
	}
	for _, ip := range ips {
		parsed := net.ParseIP(ip)
		if nichtOeffentlich(parsed) {
			return nil, fmt.Errorf("DNS resolved to private/loopback address %s for host %s", ip, host)
		}
	}
	d := &net.Dialer{Timeout: 10 * time.Second}
	return d.DialContext(ctx, network, net.JoinHostPort(ips[0], port))
}

var httpSyncClient = &http.Client{
	Timeout: 30 * time.Second,
	// Never follow redirects — a public URL could redirect internally after our check.
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		return http.ErrUseLastResponse
	},
	Transport: &http.Transport{
		DialContext: pinningDialer,
	},
}

// fremdKlient ist der Klient fuer jede Adresse, die NICHT der Betreiber
// selbst eingetragen hat: Anfrage-Parameter (coordinator_url, matching_url)
// und Peer-Register (Audit 2026-09-29, H2).
//
// isAllowedPeerURL prueft nur die Zeichenkette. Ein Hostname, der auf
// 127.0.0.1 oder 169.254.169.254 aufloest, kommt dort durch -- abgefangen
// wird er erst von pinningDialer, und den benutzten die Selbstbedienungs-
// Abrufe nicht: ein blanker http.Client, und jeder konnte diesen Knoten
// Anfragen an sein eigenes internes Netz stellen lassen. Weiterleitungen
// werden aus demselben Grund nie gefolgt.
func fremdKlient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout: timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
		Transport: &http.Transport{DialContext: pinningDialer},
	}
}

const maxSyncPeers = 20

// syncValidatorsFromPeer fetches /api/validators from peerURL and adds any
// previously-unknown addresses to this node's authorized-validator set.
//
// This is how validator registrations propagate across all nodes without
// requiring manual AUTHORIZED_VALIDATORS env-var maintenance: a new validator
// registers with ONE node (via /api/peers/register), and every other node
// that syncs from it — directly or transitively — learns about them here.
func (dag *BlockDAG) syncValidatorsFromPeer(peerURL string) {
	// Ab dem Stichtag kommen Erzeuger und Menschen aus dem Kettenregister
	// (validator_register_leser.go, abgleichBeendet). Was ein Peer hier
	// meldet, nimmt dieser Knoten nicht mehr auf -- auch keine zeitlose
	// Bindung ("authorize validator <adresse>"), die jeder wieder einspielen
	// kann.
	if dag.abgleichBeendet(nowUnix()) {
		return
	}
	resp, err := httpSyncClient.Get(peerURL + "/api/validators")
	if err != nil {
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return
	}
	bodyBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))

	// P2-07: /api/validators has two historical formats:
	//   old nodes:  {"validators":["0xABCD...","0x1234..."]}  ([]string)
	//   new nodes:  {"validators":[{"signing_address":"0x...","human_wallet":"0x...","operator_binding_signature":"0x..."}]}
	// Try the new structured format first; fall back to the old string list.
	var result struct {
		Validators []ValidatorKeyPair `json:"validators"`
	}
	if err := json.Unmarshal(bodyBytes, &result); err != nil || (len(result.Validators) == 0) {
		// Try old format: {"validators":["0x..."]}
		var oldResult struct {
			Validators []string `json:"validators"`
		}
		if err2 := json.Unmarshal(bodyBytes, &oldResult); err2 == nil && len(oldResult.Validators) > 0 {
			fmt.Printf("[PEERS] ⚠ %s serves old validator list format ([]string) — upgrade recommended\n", peerURL)
			// P1-06 (audit): old format carries no binding signature or human_wallet,
			// so any address could be injected by a compromised peer. Only keep
			// addresses we already trust locally — never add new ones via this path.
			for _, addr := range oldResult.Validators {
				addr = strings.ToLower(strings.TrimSpace(addr))
				if !strings.HasPrefix(addr, "0x") || len(addr) != 42 {
					continue
				}
				var alreadyTrusted bool
				func() {
					dag.mu.RLock()
					defer dag.mu.RUnlock()
					alreadyTrusted = dag.authorizedValidators[addr]
				}()
				if !alreadyTrusted {
					fmt.Printf("[PEERS] ⚠ Ignoring unverified legacy validator %s from %s — no binding signature\n", addr, peerURL)
				}
			}
			return
		}
		// Both decode attempts failed or body is empty — nothing to do.
		return
	}

	for _, vkp := range result.Validators {
		signingAddr := strings.ToLower(strings.TrimSpace(vkp.SigningAddress))
		humanWallet := strings.ToLower(strings.TrimSpace(vkp.HumanWallet))
		if !strings.HasPrefix(signingAddr, "0x") || len(signingAddr) != 42 {
			continue
		}
		if !strings.HasPrefix(humanWallet, "0x") || len(humanWallet) != 42 {
			continue
		}
		// P1-03: verify the operator_binding_signature before trusting this
		// signing address.  A malicious peer cannot pair an arbitrary signing
		// key with a known human wallet without also forging the human's
		// personal_sign over "Aequitas: authorize validator <signing_address>".
		// Nodes that predate P1-03 will send an empty signature — accept them
		// with a warning (backward compat) until all nodes are updated.
		if vkp.OperatorBindingSignature != "" {
			bindingMsg := "Aequitas: authorize validator " + signingAddr
			if err := verifyPersonalSign(bindingMsg, vkp.OperatorBindingSignature, humanWallet); err != nil {
				fmt.Printf("[PEERS] ✗ Rejected validator %s from %s: binding signature invalid (%v)\n", signingAddr, peerURL, err)
				continue
			}
		} else {
			// Binding signature absent — only accept if we already trust this
			// address (i.e. it was authorized via local registration), so we
			// don't silently downgrade security for new-to-us addresses.
			var alreadyTrusted bool
			func() {
				dag.mu.RLock()
				defer dag.mu.RUnlock()
				alreadyTrusted = dag.authorizedValidators[signingAddr]
			}()
			if !alreadyTrusted {
				fmt.Printf("[PEERS] ⚠ Skipping validator %s from %s: no binding signature (upgrade peer to propagate it)\n", signingAddr, peerURL)
				continue
			}
		}
		// Only add a signing address whose operator is a known registered human.
		// If the human hasn't registered here yet (registration TX not yet synced),
		// skip for now — the next sync cycle will retry once their TX propagates.
		if dag.state != nil && !dag.state.IsHuman(humanWallet) {
			fmt.Printf("[PEERS] Skipping validator %s: human_wallet %s not registered here yet\n", signingAddr, humanWallet)
			continue
		}
		var already bool
		func() {
			dag.mu.RLock()
			defer dag.mu.RUnlock()
			already = dag.authorizedValidators[signingAddr]
		}()
		if !already {
			fmt.Printf("[PEERS] Auto-authorized validator from %s: %s (human: %s)\n", peerURL, signingAddr, humanWallet)
		}
		dag.AddAuthorizedValidator(signingAddr)
		if vkp.OperatorBindingSignature != "" {
			// Bindung signiert und oben geprueft: fuer "ein Mensch, eine
			// Stimme" in der Leitung (leitung_netz.go).
			dag.merkeValidatorMensch(signingAddr, humanWallet)
		}
	}
}

// syncValidatorsFromAllPeers calls syncValidatorsFromPeer for every currently
// active sync peer. Called immediately when an unknown proposer is detected so
// the registration propagates within the current sync cycle rather than
// waiting up to validatorSyncInterval.
// validatorAbgleichAnstossen: syncValidatorsFromAllPeers in einer eigenen
// Goroutine -- hoechstens eine zugleich (Tempo-Pruefung 15.10.2026). Vorher
// startete jeder Block mit frischem, echt signiertem Schluessel einen
// eigenen Abgleich mit allen Peers; die Drosselkarte wurde bei 500
// Eintraegen geleert. Laeuft schon einer, wird er danach genau einmal
// wiederholt (ein Anstoss in der Zwischenzeit geht nicht verloren).
func (dag *BlockDAG) validatorAbgleichAnstossen() {
	dag.validatorAbgleichNochmal.Store(true)
	if !dag.validatorAbgleichLaeuft.CompareAndSwap(false, true) {
		return
	}
	SafeGoroutine("syncValidatorsFromAllPeers", func() {
		for {
			for dag.validatorAbgleichNochmal.Swap(false) {
				dag.syncValidatorsFromAllPeers()
			}
			dag.validatorAbgleichLaeuft.Store(false)
			// Kam zwischen dem letzten Swap und dem Store ein Anstoss, holt
			// diese Goroutine ihn nach -- sonst ginge er verloren.
			if !dag.validatorAbgleichNochmal.Load() || !dag.validatorAbgleichLaeuft.CompareAndSwap(false, true) {
				return
			}
		}
	})
}

func (dag *BlockDAG) syncValidatorsFromAllPeers() {
	dag.syncPeerMu.Lock()
	peers := make([]string, 0, len(dag.activeSyncPeers)+len(dag.trustedSeeds))
	for p := range dag.activeSyncPeers {
		peers = append(peers, p)
	}
	// FIX (2026-07-26): fall back to the configured seeds when no sync peer is
	// registered yet. This function's only caller is AddPeerBlock's
	// unknown-proposer gate, which fires the instant a block from an unknown
	// validator arrives — and blocks start arriving before StartPeerDiscovery
	// has finished registering anyone. Iterating an empty activeSyncPeers made
	// the call a silent no-op at exactly the moment it mattered most, and
	// (before unknownProposerLastRecovery) that no-op was the node's only
	// attempt. A seed is a URL an operator configured, so asking it for a
	// validator list is no weaker than asking a self-registered sync peer;
	// AddAuthorizedValidator still applies its own checks to whatever comes
	// back.
	if len(peers) == 0 {
		for s := range dag.trustedSeeds {
			peers = append(peers, s)
		}
	}
	dag.syncPeerMu.Unlock()
	if len(peers) == 0 {
		// The primary has no seeds and, this early, no registered peers — so
		// there is genuinely nobody to ask. Say so: the caller has just
		// rejected a block and dropped its orphans, and silence here is what
		// made that state invisible for hours on 2026-07-26.
		fmt.Println("[DAG] ⚠ Cannot learn unknown proposer: no sync peers registered and no seeds configured — will retry while blocks from it keep arriving")
		return
	}
	for _, peer := range peers {
		dag.syncValidatorsFromPeer(peer)
	}
}

// startSyncForPeer starts a long-running syncWithNode goroutine for peerURL.
// No-op if already syncing that URL or if the peer cap is reached.
func (dag *BlockDAG) startSyncForPeer(peerURL string) {
	peerURL = strings.TrimRight(peerURL, "/")
	if !isAllowedPeerURL(peerURL) {
		fmt.Printf("[PEERS] Rejected peer URL (must be public HTTPS): %s\n", peerURL)
		return
	}
	dag.syncPeerMu.Lock()
	already := dag.activeSyncPeers[peerURL]
	tooMany := len(dag.activeSyncPeers) >= maxSyncPeers
	if !already && !tooMany {
		dag.activeSyncPeers[peerURL] = true
	}
	dag.syncPeerMu.Unlock()
	if already || tooMany {
		return
	}
	go func() {
		defer func() {
			dag.syncPeerMu.Lock()
			delete(dag.activeSyncPeers, peerURL)
			dag.syncPeerMu.Unlock()
			// FIX (P0-3, beta-launch audit 2026-07-05): see panic_recovery.go's
			// comment — this is the exact call chain the audit flagged: a panic
			// anywhere in syncWithNode/doSyncOnce/fetchBlocksSince/
			// syncValidatorsFromPeer, reachable via the public
			// /api/peers/register endpoint, used to crash the entire node.
			if r := recover(); r != nil {
				fmt.Printf("[PANIC RECOVERED] sync goroutine for peer %s: %v\n%s\n", peerURL, r, debug.Stack())
			}
		}()
		dag.syncWithNode(peerURL)
	}()
}

// fetchBlocksSince fetches up to `limit` blocks with Height > minHeight from
// nodeURL. afterHash, when non-empty, uses cursor-based pagination to return
// blocks after (minHeight, afterHash) in canonical order — avoiding the
// same-height sibling skip bug (P1-02) where advancing min_height to the
// last-seen height could miss siblings that didn't fit on the previous page.
func (dag *BlockDAG) fetchBlocksSince(nodeURL string, minHeight int64, afterHash string, limit int) ([]*Block, bool, error) {
	// Ask for headers rather than whole blocks, then fill the bodies in below.
	// This is the requester's own opt-in and is what makes the scheme safe: a
	// peer on older code ignores the parameter and answers in full, which this
	// function handles identically because the fill-in step is a no-op for a
	// block that already has its transactions. See tx_batch_pull.go for the
	// measurement that motivated it — 1.03 GB of compressed block bodies served
	// in one minute, to two peers.
	return dag.fetchBlocksSincePage(nodeURL, minHeight, afterHash, limit, true)
}

// GEKUERZTE SEITEN, 15.09.2026. /api/blocks deckelt eine Seite nach Bytes
// (Rumpf-Budget 12 MB, Antwortdeckel) und meldet das mit X-Blocks-Truncated
// -- fetchBlocksByHashes las den Header, diese Funktion nicht. Eine kurze
// Seite galt hier als "Spitze erreicht", der Zeiger sprang auf die hoechste
// Hoehe der Seite, und der naechste Zyklus begann syncOverlap (20) Hoehen
// darunter. Bei Bloecken aus einem Lastlauf (3.000-7.000 Ueberweisungen,
// 300 KB und mehr) deckt eine 12-MB-Seite gerade 20 Hoehen: der Zeiger kam
// nie vom Fleck. Gemessen nach 8,8 Stunden Leerlauf: 148,9 GB ueber
// /api/blocks von C1 an C2 und 148,8 GB zurueck -- 12 MB alle 2,6 s, je
// Box, seit dem Neustart hinter dem Lastlauf. Dazu Postgres-Lesen und
// -Entpacken derselben 37 Bloecke, zwei Drittel der Leerlauf-CPU beider
// Knoten. Jetzt: eine gekuerzte Seite ist nie die letzte -- der Zyklus
// blaettert mit after_hash weiter, bis eine ungekuerzte kurze Seite die
// Spitze belegt (begrenzt durch maxPagesPerCall und das Zeitbudget).
func seiteWarDieLetzte(anzahl, pageSize int, deepScan, usedFallback, gekuerzt bool) bool {
	return anzahl < pageSize && !deepScan && !usedFallback && !gekuerzt
}

// zyklusStoppenNachSeite: "diese Seite brachte nichts Neues" hiess bisher
// "Zyklus beenden" -- gedacht als Fork-Erkennung (der Peer liefert Bloecke,
// die dieser Knoten nicht anfuegen kann). Es feuerte aber auch, wenn die
// Seite nur BEKANNTE Bloecke trug -- und der Ueberlapp von 20 Hoehen, mit
// dem jeder Zyklus beginnt, besteht unter Last aus genau solchen (per Push
// laengst da). Live 15.09.2026, C1 gegen C2: "Page above height 6629576
// added 0 of 16 blocks -- stopping" 13 Zyklen hintereinander an derselben
// Hoehe; der Zeiger fiel 376 Hoehen hinter die Spitze, die Anfragen landeten
// unter dem Speicherfenster des Peers, und der lieferte 12-MB-Seiten mit
// Ruempfen aus seiner Datenbank -- 35 % seiner CPU mitten im Lastlauf.
// Bekannt ist Fortschritt, nicht Stillstand: nur wenn eine Seite Bloecke
// traegt, die weder bekannt noch anfuegbar sind, endet der Zyklus.
func zyklusStoppenNachSeite(hinzugefuegt, bekannt, gesamt int, deepScan bool) bool {
	return !deepScan && hinzugefuegt == 0 && bekannt < gesamt
}

// schonBekannt: dieser Knoten hat den Block bereits -- im Speicher-DAG,
// oder unterhalb des Speicherfensters in der Datenbank, dort nachgespielt
// (blockAltBekannt). Genau die zwei
// Faelle, in denen doSyncOnce (exists) bzw. AddPeerBlock (altBekannt) ihn
// ohnehin ohne Rumpf durchwinken. Fuer so einen Block wird kein Rumpf
// nachgeladen: der Ueberlapp von 20 Hoehen (syncOverlap) besteht fast nur
// aus solchen Bloecken, und unter Last tragen sie Tausende Ueberweisungen.
func (dag *BlockDAG) schonBekannt(b *Block) bool {
	if b == nil || b.Hash == "" {
		return false
	}
	if dag.hasBlockInMemory(b.Hash) {
		return true
	}
	bekannt, _ := dag.blockAltBekannt(b)
	return bekannt
}

// fetchBlocksSincePage is fetchBlocksSince with an explicit choice of whether
// to request stripped blocks, so the fallback path can re-ask for full ones.
func (dag *BlockDAG) fetchBlocksSincePage(nodeURL string, minHeight int64, afterHash string, limit int, stripped bool) ([]*Block, bool, error) {
	url := fmt.Sprintf("%s/api/blocks?min_height=%d&limit=%d", nodeURL, minHeight, limit)
	if stripped {
		url += "&stripped=1"
	}
	if afterHash != "" {
		url += "&after_hash=" + afterHash
	}
	resp, err := httpSyncClient.Get(url)
	if err != nil {
		return nil, false, err
	}
	defer resp.Body.Close()
	// FIX: this used to decode resp.Body unconditionally regardless of HTTP
	// status — a 500/403/429/HTML error page got handed to json.Unmarshal
	// and surfaced as an opaque decode error indistinguishable from "peer
	// sent malformed JSON". Checking the status explicitly means operators
	// see the real cause (e.g. "peer returned 503") instead of a generic
	// decode failure during exactly the kind of outage/drift situation
	// where that distinction matters most.
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
		return nil, false, fmt.Errorf("peer returned HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	// FIX (2026-07-25, "es merged nix" incident): this used to discard
	// io.ReadAll's own error (`body, _ := ...`) — a connection cut short
	// mid-response (peer WriteTimeout, reset) silently became "here is a
	// complete, malformed JSON body" instead of "the read itself failed",
	// indistinguishable from the peer having genuinely sent bad data.
	// Surfacing readErr distinctly, and including the actual byte count on
	// an unmarshal failure, is what let this incident's root cause (the
	// primary silently truncating a large page write under load) be
	// diagnosed at all instead of looking like unexplained peer corruption.
	//
	// FIX (2026-07-25, follow-up — the 10 MB cap this originally shipped
	// with became the SAME failure by a different door): confirmed live on
	// Contabo1/Contabo2 within the hour, both the full pageSize=500 request
	// AND the smaller pageSize=25 fallback (see fetchWithSmallerPageFallback)
	// failed with "decoding response body (10485760 bytes): unexpected end
	// of JSON input" — 10485760 = exactly 10<<20, i.e. io.LimitReader itself
	// was silently truncating a genuinely large-but-valid page at this
	// chain's current block density (dense multi-proposer KnightDAG merges),
	// not a peer-side write failure. io.LimitReader returns io.EOF once N
	// bytes are read, which io.ReadAll treats as a normal, errorless end —
	// so this looked identical to a truncated response with readErr==nil,
	// same as the original incident. Worse, doSyncOnce returns immediately
	// on a page==0 failure, before ever calling advancePeerSyncHeight — so
	// minHeight never moves and the exact same oversized page is
	// re-requested every single cycle, forever, which also permanently
	// pins cleanSyncStreak at 0 and blocks local block production (the
	// "Contabo produziert keine eigenen Blöcke" symptom). 64 MB matches the
	// order of magnitude already trusted elsewhere for a full peer response
	// (see snapshot.go's 50<<20) — generous enough for this chain's current
	// live block sizes without removing the cap's original purpose (bounding
	// memory use against a malicious/broken peer).
	// Siehe seiteWarDieLetzte: eine gekuerzte Seite ist nie die letzte.
	gekuerzt := resp.Header.Get("X-Blocks-Truncated") == "1"
	body, readErr := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if readErr != nil {
		return nil, false, fmt.Errorf("reading response body: %w", readErr)
	}
	var blocks []*Block
	if err := json.Unmarshal(body, &blocks); err != nil {
		return nil, false, fmt.Errorf("decoding response body (%d bytes): %w", len(body), err)
	}
	if !stripped {
		return blocks, gekuerzt, nil
	}
	// Fill in any body the peer left out. FetchTxBatch checks this node's own
	// batch store first, so a block whose transactions already arrived over the
	// push path costs nothing at all here — that is where the saving comes
	// from, not merely from moving the bytes to a second request.
	//
	// FAIL SOFT. If even one body cannot be obtained, the whole page is
	// re-fetched in full rather than returned with holes. A block missing its
	// transactions would not merely be incomplete: calculateBlockHash falls
	// back to the carried TxRoot when the transaction list is empty, so an
	// unfilled block still hashes correctly and would be applied as though it
	// had no transactions at all. Silently dropping a page of transfers is the
	// one outcome this must never produce, so the fallback is unconditional.
	for _, b := range blocks {
		if b == nil || !dag.state.NeedsTxBatch(b) {
			continue
		}
		if dag.schonBekannt(b) {
			strippedBekanntUebersprungen.Add(1)
			continue
		}
		// This peer honoured ?stripped=1, which is proof it understands bodies
		// by reference — so this node may strip its own PUSHES to it.
		//
		// That proof was previously unobtainable in exactly the case that needed
		// it. recordTxBatchCapability is otherwise only called on a push
		// RESPONSE, and a push that times out has no response: pushes time out
		// because blocks are large, blocks stay large because stripping is off,
		// and stripping stays off because it needs a successful push. Measured
		// live after all three nodes were running the code: zero stripped pushes
		// in ten minutes and a steady trickle of "[BLOCK-PUSH] ✗ context
		// deadline exceeded" to both peers.
		//
		// Deliberately proof, not optimism. Stripping toward a peer that turned
		// out not to understand it would hand it a block whose transaction list
		// is empty but whose hash still verifies from the carried TxRoot — it
		// would apply cleanly as an empty block and silently drop the transfers.
		// A served stripped block is direct evidence, so nothing is assumed.
		recordTxBatchCapability(nodeURL, true)

		txs, err := dag.FetchTxBatch(b.TxRoot, nodeURL)
		if err == nil {
			err = dag.state.AttachTxBatch(b, txs)
		}
		if err != nil {
			fmt.Printf("[HTTP-SYNC] ⚠ could not complete stripped block %s from %s (%v) — re-fetching this page in full\n",
				b.Hash[:min(16, len(b.Hash))], nodeURL, err)
			return dag.fetchBlocksSincePage(nodeURL, minHeight, afterHash, limit, false)
		}
	}
	return blocks, gekuerzt, nil
}

// fetchBlocksSinceWithFallback wraps fetchBlocksSince with one retry at a
// much smaller page size on failure. A large page (pageSize=500, the max
// doSyncOnce ever requests) can fail against a peer that's currently slow
// (e.g. just restarted, still catching up itself) even though the peer is
// otherwise reachable and healthy — see fetchBlocksSince's and handleBlocks'
// (api.go) own comments for the mechanism. Confirmed live 2026-07-25: both
// secondaries stuck retrying an identical failing 500-block page forever,
// completely unable to advance ("es merged nix"), immediately after the
// primary itself restarted under load. A much smaller page is far cheaper
// for a loaded peer to build and far less likely to hit the same failure,
// letting sync make SOME progress instead of stalling completely until the
// peer's load happens to subside on its own.
//
// Returns usedFallback=true when the smaller retry is what actually
// succeeded, so the caller's "a short page means we've reached the peer's
// tip" pagination logic (doSyncOnce) knows NOT to draw that conclusion from
// this page's size alone — a fallback page is short because it was asked to
// be, not because the peer has nothing more.
func (dag *BlockDAG) fetchBlocksSinceWithFallback(nodeURL string, minHeight int64, afterHash string, pageSize int) (blocks []*Block, usedFallback bool, gekuerzt bool, err error) {
	blocks, usedFallback, err = fetchWithSmallerPageFallback(nodeURL, minHeight, pageSize, fallbackPageSize,
		func(size int) ([]*Block, error) {
			var e error
			blocks, gekuerzt, e = dag.fetchBlocksSince(nodeURL, minHeight, afterHash, size)
			return blocks, e
		})
	return blocks, usedFallback, gekuerzt, err
}

// fallbackPageSize is how small fetchBlocksSinceWithFallback retries after a
// full-size page fails — small enough to be cheap for an already-loaded
// peer to build, per that function's own comment.
const fallbackPageSize = 25

// fetchWithSmallerPageFallback is fetchBlocksSinceWithFallback's retry
// policy, factored out of it so it can be unit-tested against a fake
// attempt function without any real network call — fetchBlocksSince always
// goes through httpSyncClient's pinningDialer, which deliberately rejects
// loopback/private addresses (an SSRF/DNS-rebinding guard — see
// pinningDialer's own comment), making it unusable directly against an
// httptest.Server. nodeURL/minHeight are passed through only for the
// warning log line, not used in the retry decision itself.
func fetchWithSmallerPageFallback(nodeURL string, minHeight int64, pageSize, smallerPageSize int, attempt func(size int) ([]*Block, error)) (blocks []*Block, usedFallback bool, err error) {
	blocks, err = attempt(pageSize)
	if err == nil {
		return blocks, false, nil
	}
	if pageSize <= smallerPageSize {
		return nil, false, err // already small; nothing smaller to fall back to
	}
	fmt.Printf("[HTTP-SYNC] ⚠ Page fetch (min_height=%d, pageSize=%d) from %s failed (%v) — retrying at a smaller page size (%d)\n",
		minHeight, pageSize, nodeURL, err, smallerPageSize)
	fallbackBlocks, fallbackErr := attempt(smallerPageSize)
	if fallbackErr != nil {
		return nil, false, fmt.Errorf("full page failed (%v), smaller fallback page also failed: %w", err, fallbackErr)
	}
	return fallbackBlocks, true, nil
}

// fetchBlocksByHashes resolves multiple missing-parent hashes in a single
// HTTP round trip via /api/blocks/by-hash, instead of one request per hash.
// Returns only the blocks nodeURL actually has — silently omits any hash it
// doesn't (that's not an error here; the caller checks which hashes are
// still missing afterward). See fetchMissingAncestors' comment for why this
// batching, not a longer timeout, is the real fix for the orphan-abandon
// storm seen during a large catch-up.
func (dag *BlockDAG) fetchBlocksByHashes(nodeURL string, hashes []string) ([]*Block, bool, error) {
	body, _ := json.Marshal(map[string][]string{"hashes": hashes})
	resp, err := httpSyncClient.Post(nodeURL+"/api/blocks/by-hash", "application/json", bytes.NewReader(body))
	if err != nil {
		return nil, false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
		return nil, false, fmt.Errorf("peer returned HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(respBody)))
	}
	// The peer says it stopped early because the response hit its byte budget.
	// The hashes it left out were never looked up, so they must NOT be counted
	// as ones it does not have -- that count drives orphanAbandonAfter, and
	// abandoning a block the peer actually holds is how a node ends up unable
	// to bridge back to the chain at all.
	truncated := resp.Header.Get("X-Blocks-Truncated") == "1"
	blocks, err := decodeBlocksByHashResponse(resp.Body)
	return blocks, truncated, err
}

// blocksByHashReadCap bounds how much of a peer's answer is read. An unbounded
// read from a peer is a memory DoS, so the cap stays; what adapts is the batch.
const blocksByHashReadCap = 20 << 20

// decodeBlocksByHashResponse applies the read cap and decodes.
//
// Kept separate from the HTTP call so the size policy is testable without a
// network: httpSyncClient refuses loopback addresses (pinningDialer's
// DNS-rebinding guard), which is correct and not worth weakening for a test.
//
// Reads ONE BYTE past the cap so a response that fills it can be told apart
// from one that merely came close. Without that distinction the truncated body
// reaches json.Unmarshal and surfaces as "unexpected end of JSON input" - a
// parse error that says nothing about size, and that is exactly how this
// failure presented on 2026-08-21.
func decodeBlocksByHashResponse(r io.Reader) ([]*Block, error) {
	body, err := io.ReadAll(io.LimitReader(r, blocksByHashReadCap+1))
	if err != nil {
		return nil, err
	}
	if len(body) > blocksByHashReadCap {
		return nil, errResponseTooLarge
	}
	var blocks []*Block
	if err := json.Unmarshal(body, &blocks); err != nil {
		return nil, err
	}
	return blocks, nil
}

// errResponseTooLarge reports that a peer's answer exceeded the client read
// cap, so the batch has to be split rather than retried unchanged.
//
// maxBlocksByHashPerRequest is 500, and api.go sized it against blocks of
// "~2 KB each ... at 500 hashes is ~1 MB — still comfortably under the 20 MB
// client read cap". That holds for near-empty blocks. A block carrying a few
// thousand transfers is closer to 1 MB on its own, so the same 500 hashes ask
// for several hundred MB — and the cap silently truncates rather than
// refusing. A node that fell behind during a throughput run therefore could
// not fetch the ancestors it needed to catch up, every later block queued as
// an orphan, and the node stopped advancing entirely while looking healthy.
//
// Splitting on this error rather than raising the cap keeps the cap doing its
// job (an unbounded read from a peer is a memory DoS) while making the batch
// size adapt to what blocks actually weigh, which no fixed constant can know.
var errResponseTooLarge = errors.New("peer response exceeded the client read cap")

// fetchBlocksByHashesAdaptive fetches a chunk, halving it on each
// errResponseTooLarge until it fits or a single hash is left. A lone hash that
// still does not fit is a genuine error: no split can make it smaller.
func (dag *BlockDAG) fetchBlocksByHashesAdaptive(nodeURL string, hashes []string) ([]*Block, bool, error) {
	return splitOnOversize(hashes, nodeURL, func(chunk []string) ([]*Block, bool, error) {
		return dag.fetchBlocksByHashes(nodeURL, chunk)
	})
}

// splitOnOversize runs fetch, halving the batch on each errResponseTooLarge
// until it fits or one hash is left. A lone hash that still does not fit is a
// genuine error: no split makes it smaller.
//
// The full batch is tried first, so an ordinary catch-up still costs one round
// trip and only a genuinely heavy one pays for extra requests.
//
// Takes fetch as a parameter so the splitting can be tested without a network:
// httpSyncClient refuses loopback addresses (pinningDialer's DNS-rebinding
// guard), which is correct and not worth weakening for a test.
func splitOnOversize(hashes []string, label string, fetch func([]string) ([]*Block, bool, error)) ([]*Block, bool, error) {
	blocks, truncated, err := fetch(hashes)
	if !errors.Is(err, errResponseTooLarge) {
		return blocks, truncated, err
	}
	if len(hashes) <= 1 {
		return nil, false, fmt.Errorf("a single block from %s exceeds the %d MB read cap", label, blocksByHashReadCap>>20)
	}
	mid := len(hashes) / 2
	fmt.Printf("[HTTP-SYNC] response for %d blocks from %s exceeded the read cap - splitting into %d + %d\n",
		len(hashes), label, mid, len(hashes)-mid)
	first, t1, err := splitOnOversize(hashes[:mid], label, fetch)
	if err != nil {
		return nil, false, err
	}
	second, t2, err := splitOnOversize(hashes[mid:], label, fetch)
	if err != nil {
		return nil, false, err
	}
	return append(first, second...), t1 || t2, nil
}

// fetchMissingAncestors resolves orphaned blocks by walking backward one
// specific hash at a time, instead of waiting for them to fall inside
// doSyncOnce's height-windowed (?min_height=) pagination.
//
// FIX: that height window only ever looks near THIS node's own current
// frontier (dag.Height()-syncOverlap). Once a node's chain has drifted from
// a peer's by more than the overlap window — which can start from any
// transient gap, however brief — the actual common-ancestor blocks needed
// to bridge the two chains permanently fall outside that window and are
// never fetched again: every later block from that peer queues as an
// orphan whose missing parent doSyncOnce will never ask for. Confirmed in
// production: cd20 and a VPS secondary both briefly merged with the primary
// right after first connecting (small gap, within the 20-block overlap),
// then permanently regressed to fully isolated single-parent chains once
// that gap — for whatever transient reason — exceeded 20 blocks. This walks
// directly from "what hash is missing" instead of "what height window might
// contain it", so it has no such ceiling: each resolved ancestor's own
// AddPeerBlock call may reveal a further ancestor still missing, which gets
// picked up on the next call here (capped at maxAncestorFetchPerCycle per
// call to bound a single cycle's work, not the total depth reachable across
// repeated calls). Re-snapshots the orphan set after each batch so a chain
// of N missing ancestors in a row gets walked all the way back to a known
// block within a single call, not one hop per call.
// triggerOrphanResolve runs fetchMissingAncestors against every peer this
// node is currently syncing with, in parallel, right now — instead of
// waiting for each peer's own up-to-6s syncWithNode ticker to come around.
//
// Coordination: at most one resolve pass runs at a time (orphanResolveInFlight),
// since concurrent passes would just duplicate the same peer requests. If a
// new orphan triggers this while a pass is already running, that arrival is
// recorded (orphanResolveAgain) and the in-flight pass loops once more
// immediately after finishing — so a burst of orphans arriving faster than
// one pass can complete still gets a fresh attempt covering all of them,
// rather than silently relying on the next periodic tick.
func (dag *BlockDAG) triggerOrphanResolve() {
	dag.orphanResolveMu.Lock()
	if dag.orphanResolveInFlight {
		dag.orphanResolveAgain = true
		dag.orphanResolveMu.Unlock()
		return
	}
	dag.orphanResolveInFlight = true
	dag.orphanResolveMu.Unlock()

	for {
		dag.syncPeerMu.Lock()
		peers := make([]string, 0, len(dag.activeSyncPeers))
		for p := range dag.activeSyncPeers {
			peers = append(peers, p)
		}
		dag.syncPeerMu.Unlock()

		var wg sync.WaitGroup
		for _, peerURL := range peers {
			wg.Add(1)
			go func(p string) {
				defer wg.Done()
				// FIX (P0-3, beta-launch audit 2026-07-05): see panic_recovery.go.
				defer func() {
					if r := recover(); r != nil {
						fmt.Printf("[PANIC RECOVERED] fetchMissingAncestors goroutine for peer %s: %v\n%s\n", p, r, debug.Stack())
					}
				}()
				dag.fetchMissingAncestors(p)
			}(peerURL)
		}
		wg.Wait()

		dag.orphanResolveMu.Lock()
		if !dag.orphanResolveAgain {
			dag.orphanResolveInFlight = false
			dag.orphanResolveMu.Unlock()
			return
		}
		dag.orphanResolveAgain = false
		dag.orphanResolveMu.Unlock()
		// loop again — another orphan arrived mid-pass
	}
}

func (dag *BlockDAG) fetchMissingAncestors(nodeURL string) {
	// FIX (2026-06-28, second incident): this used to cap at 2000 hashes
	// PER CALL and build toFetch by iterating dag.MissingParentHashes()'s
	// map — Go map iteration order is randomized per call, so once the
	// true backlog exceeded 2000 distinct hashes (confirmed live: tens of
	// thousands, after several restarts each fragmented a validator's own
	// chain into short-lived forks), each call only ever got a random
	// ~2000-hash sample of the total. Hashes unlucky enough to keep
	// missing the sample could sit unattempted for a long time — not
	// because any peer lacked them (verified live: the primary's
	// /api/blocks/by-hash answered one such hash immediately on request),
	// purely because of sampling. Now chunks ALL currently-pending,
	// not-on-cooldown hashes into <=maxBlocksByHashPerRequest-sized
	// batches (matching the server's own per-request cap, api.go) and
	// sends every chunk, so a single call genuinely attempts the entire
	// backlog rather than a random slice of it. totalFetched bounds a
	// single call's total work (not which hashes get tried) so a runaway
	// backlog can't make one call run forever.
	const maxBatchSize = maxBlocksByHashPerRequest
	const totalFetchedCap = 50000
	totalFetched := 0
	for totalFetched < totalFetchedCap {
		// PendingFetchHashes (not MissingParentHashes): also services
		// finality-checkpoint-walk gaps, which deliberately do NOT feed
		// wantDeepScan below — see registerFinalityWalkGap's own comment.
		hashes := dag.PendingFetchHashes()
		if len(hashes) == 0 {
			return
		}
		// FIX (P0, 2026-07-24 — root cause of a full-node freeze, confirmed
		// live via a goroutine dump): this used to call dag.GetBlockByHash(hash)
		// — a single-hash lookup that falls back to its own individual
		// Postgres round trip (database/sql -> lib/pq -> net.(*conn).Read) for
		// any hash not already resident in dag.blocks — ONCE PER HASH in this
		// loop. PendingFetchHashes() is exactly the field whose own comment
		// above (2026-06-28 FIX) documents growing into the TENS OF THOUSANDS
		// under a severe backlog — confirmed live again here: with the backlog
		// this large, this loop alone made tens of thousands of sequential,
		// unbatched DB round trips per call, on a node whose Postgres is
		// already CPU-starved sharing the box with aequitas-node — a goroutine
		// dump caught doSyncOnce parked in [IO wait] inside exactly this call,
		// for the entire duration dag.height sat completely frozen while the
		// primary raced thousands of blocks ahead. Replaced with the same
		// pattern already used elsewhere in this file (ghostdagBatchPrefetch,
		// prefetchParentsFromDB): check dag.blocks for every hash under ONE
		// RLock, then resolve whatever's still missing with AT MOST ONE
		// LoadBlocksByHashesFromDB round trip, instead of up to len(hashes).
		resolved := make(map[string]bool, len(hashes))
		dbCandidates := make([]string, 0, len(hashes))
		func() {
			dag.mu.RLock()
			defer dag.mu.RUnlock()
			for _, hash := range hashes {
				if _, ok := dag.blocks[hash]; ok {
					resolved[hash] = true
				} else {
					dbCandidates = append(dbCandidates, hash)
				}
			}
		}()
		if dag.state != nil && len(dbCandidates) > 0 {
			if found, err := dag.state.LoadBlocksByHashesFromDB(dbCandidates); err == nil {
				for _, b := range found {
					resolved[b.Hash] = true
				}
			}
		}
		pending := make([]string, 0, len(hashes))
		for _, hash := range hashes {
			if resolved[hash] {
				// Resolved (possibly via a path other than this loop, e.g. a
				// concurrent orphan resolution). finalityWalkGaps/
				// produceStuckGaps have no other cleanup path — clear both
				// here so a long-lived node doesn't accumulate one entry per
				// gap ever seen (clearProduceStuckGap is a harmless no-op if
				// hash was never a ProduceBlock stuck-gap).
				dag.clearFinalityWalkGap(hash)
				dag.clearProduceStuckGap(hash)
				// FIX (P0, 2026-07-25 night — Contabo1 stopped producing over ONE
				// stale orphan): a hash resolved LOCALLY (found in dag.blocks or
				// via LoadBlocksByHashesFromDB — typically a parent below this
				// node's in-memory window that lives only in the DB) never goes
				// through AddPeerBlock, and AddPeerBlock's success path is the
				// ONLY place waiting orphans were ever popped. So the orphans
				// waiting on a locally-resolvable parent sat in the queue
				// forever: never attached, never abandoned (the local resolve
				// meant no fetch attempt was ever recorded against the hash),
				// and counted as a permanently-unresolved deferral by
				// reconcileDeferrals — which held the clean-sync streak at zero
				// and blocked block production indefinitely (confirmed live:
				// Contabo1 fully synced at the tip, "1 deferred block(s)
				// unresolved" every cycle, zero blocks produced). Re-drive the
				// waiters through AddPeerBlock now that their parent is
				// resolvable: they either attach (prefetchParentsFromDB pulls
				// the DB-resident parent into memory), queue on a DIFFERENT
				// still-missing hash (progress), or get waved through the
				// below-boot/finality gates as moot — in every case they leave
				// this queue instead of gating production forever.
				if waiting := dag.popOrphans(hash); len(waiting) > 0 {
					fmt.Printf("[HTTP-SYNC] ✓ Missing parent %s... resolved locally — re-driving %d waiting orphan(s)\n",
						hash[:min(16, len(hash))], len(waiting))
					for _, w := range waiting {
						dag.AddPeerBlock(w)
					}
				}
				continue
			}
			if !dag.shouldAttemptFetch(hash) {
				// Tried this exact hash too recently (orphanFetchCooldown) —
				// skip it this pass instead of re-hitting every peer for a
				// hash that just failed moments ago. See orphanFetchCooldown.
				continue
			}
			pending = append(pending, hash)
		}
		if len(pending) == 0 {
			return // every pending hash is either known now or on cooldown
		}
		fetchedThisRound := 0
		// Hat der Peer in dieser Runde mindestens einmal vollstaendig
		// geantwortet? Nur dann sagt "kein Treffer" etwas ueber ihn aus
		// (ahnen_unerreichbar.go).
		vollstaendigGeantwortet := false
		for i := 0; i < len(pending); i += maxBatchSize {
			chunk := pending[i:min(i+maxBatchSize, len(pending))]
			blocks, truncated, err := dag.fetchBlocksByHashesAdaptive(nodeURL, chunk)
			if err != nil {
				fmt.Printf("[HTTP-SYNC] ✗ Could not batch-fetch %d missing ancestor(s) from %s: %v\n", len(chunk), nodeURL, err)
				continue // network failure — don't count as genuine peer confirmation
			}
			if !truncated {
				vollstaendigGeantwortet = true
			}
			// Count an attempt only for hashes the peer confirmed it does NOT have
			// (i.e. the fetch succeeded but the hash was absent from the response).
			// A network error never counts — it says nothing about whether the peer
			// has the block, and we must not burn through orphanAbandonAfter budget
			// on transient connectivity issues.
			// A TRUNCATED answer says nothing about the hashes it left out --
			// the peer stopped at its response byte budget before looking them
			// up. Counting those as "the peer does not have it" spends
			// orphanAbandonAfter budget on blocks the peer is holding, and a
			// node that abandons the ancestors bridging it to the chain never
			// reconnects to it. Under load, when blocks are full, truncation is
			// the NORMAL case rather than the exception.
			if !truncated {
				returned := make(map[string]bool, len(blocks))
				for _, block := range blocks {
					returned[block.Hash] = true
				}
				for _, h := range chunk {
					if !returned[h] {
						dag.RecordOrphanAttempt(h)
					}
				}
			}
			for _, block := range blocks {
				fetchedThisRound++
				// SECURITY (P0, launch audit 2026-07-03): only an operator-
				// configured seed is a trust anchor for the FromSync gate
				// bypass — see isTrustedSyncSource / trustedSeeds field doc.
				// A block from any other (dynamically self-registered) sync
				// peer still goes through AddPeerBlock's normal authorization/
				// suspension/finality gates.
				block.FromSync = dag.isTrustedSyncSource(nodeURL)
				// FIX (durable fix, 2026-07-04): this IS the exact deliberate,
				// targeted ancestor fetch the circuit breaker's SelfFetched
				// exemption exists for — see that field's own comment (block.go).
				// Set regardless of trusted-seed status: authorization is a
				// wholly separate, still-fully-enforced gate a few lines below.
				block.SelfFetched = true
				if !dag.AddPeerBlock(block) {
					// Block was fetched from the peer but rejected locally
					// (bad signature, unauthorized proposer, etc.).  Count it
					// as an attempt so that orphans waiting on this hash can
					// age out via the normal TTL path instead of hanging
					// indefinitely.  abandonOrphansWaitingFor (called from
					// AddPeerBlock on unauthorized-proposer rejection) handles
					// the immediate cleanup; RecordOrphanAttempt here is a
					// backstop for other rejection reasons.
					dag.RecordOrphanAttempt(block.Hash)
				}
			}
		}
		totalFetched += fetchedThisRound
		if fetchedThisRound == 0 {
			// Der Peer hatte keinen der angefragten Eltern. Einmal ist das
			// harmlos -- er kennt den Block vielleicht noch nicht. Mehrere
			// Runden hintereinander heissen, dass er ihn nicht HAT: seit dem
			// letzten Resync haelt er nur noch die juengsten Bloecke
			// (TRUNCATE chain_blocks in snapshot.go), und dann ist Aufholen
			// von ihm aus unmoeglich. Siehe ahnen_unerreichbar.go.
			// Netzfehler und abgeschnittene Antworten zaehlen nicht.
			// Und nur, wenn ein Seed die Kinder dieser Eltern selbst geliefert
			// hat -- nicht ein Push (Pruefung von #380, F2).
			if vollstaendigGeantwortet && dag.seedFuehrtWaiseAuf(pending) {
				if aussichtslos, folgen := dag.ahnenLeerlauf.merkeLeerlauf(nodeURL); aussichtslos {
					dag.loeseHeilungWegenUnerreichbarerAhnenAus(nodeURL, folgen)
				}
			}
			return // peer had none of the currently-pending hashes (yet) — stop for this cycle
		}
		dag.ahnenLeerlauf.merkeErfolg(nodeURL)
	}
}

// doSyncOnce walks nodeURL's block history forward from our own current
// height, fetching pageSize-sized pages until it catches up to the peer's
// tip. Returns false on a network/decode error (used by syncWithNode to
// back off), true otherwise — including the normal "nothing new" case.
//
// FIX: this used to page via ?offset=dag.TotalBlocks() — i.e. treat "how
// many blocks do I have" as a position into the PEER's own array. That only
// works as long as both sides accumulate the exact same number of entries
// at the exact same pace, which breaks the moment more than one validator
// produces concurrently (the normal, intended BlockDAG case): each side
// merges multi-parent siblings at its own pace, so the two nodes' local
// block COUNTS drift apart from each other even when both are otherwise
// healthy. A node whose count fell out of step with the peer's array
// position kept requesting the same already-fully-known window forever —
// confirmed in production: a node stuck ~640 blocks behind never advanced,
// growing its own isolated, never-reconciled side chain instead. HEIGHT is
// the one frontier marker that stays meaningful regardless of how many
// duplicate-height siblings either side has — paging by "give me everything
// above the highest height I've already got" can't get stuck the same way.
// deepScanMinInterval throttles how often ONE peer's doSyncOnce call may run
// a full deepScan pass — see claimDeepScanSlot's own comment for why this is
// keyed per nodeURL, not shared across peers.
const deepScanMinInterval = 30 * time.Second

// claimDeepScanSlot reports whether nodeURL may run a deepScan pass right
// now, and if so, atomically claims the slot (starting this peer's own
// cooldown) so a concurrent call for the SAME peer can't also claim it.
//
// FIX (P0, 2026-07-04 — real root cause of a night of persistent merge
// failures): this cooldown used to be a single dag-wide timestamp shared by
// EVERY peer's syncWithNode goroutine. Each peer ticks independently and
// calls doSyncOnce, which checked/updated that one shared value — whichever
// peer's goroutine happened to check first within a given window claimed
// deepScan for ALL peers that window, permanently starving the others.
// Confirmed live: with Primary and a second, still-isolated peer both
// configured, the second peer's goroutine consistently won the shared slot,
// so Primary — the one peer whose bulk catch-up actually mattered — never
// got its own deepScan turn, leaving this node stuck on the slow,
// one-hash-at-a-time fetchMissingAncestors path indefinitely (too slow to
// keep pace with continuous multi-validator production). Keyed per nodeURL
// now so every peer gets its own independent cooldown.
func (dag *BlockDAG) claimDeepScanSlot(nodeURL string) bool {
	now := time.Now().Unix()
	dag.lastDeepScanAtMu.Lock()
	defer dag.lastDeepScanAtMu.Unlock()
	if now-dag.lastDeepScanAt[nodeURL] < int64(deepScanMinInterval.Seconds()) {
		return false
	}
	dag.lastDeepScanAt[nodeURL] = now
	return true
}

// deepScanPageBudgetPerCall bounds how many pages ONE doSyncOnce call walks
// while in deepScan mode — see deepScanResumeHeight's own struct comment
// (block.go) for the incident this closes. 20 pages (10,000 blocks at
// pageSize=500) keeps a single call's worst-case duration to roughly a
// second or two of real work instead of up to maxPagesPerCall (2000 pages,
// 1,000,000 blocks), which measured live took minutes and blocked this
// peer's entire sync loop for that whole span.
const deepScanPageBudgetPerCall = 20

// getDeepScanResumeHeight/setDeepScanResumeHeight read and update
// deepScanResumeHeight (see that field's own struct comment, block.go).
func (dag *BlockDAG) getDeepScanResumeHeight(nodeURL string) int64 {
	dag.lastDeepScanAtMu.Lock()
	defer dag.lastDeepScanAtMu.Unlock()
	return dag.deepScanResumeHeight[nodeURL]
}

func (dag *BlockDAG) setDeepScanResumeHeight(nodeURL string, height int64) {
	dag.lastDeepScanAtMu.Lock()
	defer dag.lastDeepScanAtMu.Unlock()
	dag.deepScanResumeHeight[nodeURL] = height
}

// getPeerSyncHeight/advancePeerSyncHeight track peerSyncHeight (see that
// field's own struct comment for the incident this exists to fix) — the
// highest height this node has actually imported FROM nodeURL specifically,
// independent of dag.Height() (which also reflects this node's own
// self-production and can race arbitrarily far ahead of real per-peer
// catch-up progress).
func (dag *BlockDAG) getPeerSyncHeight(nodeURL string) int64 {
	dag.syncPeerMu.Lock()
	defer dag.syncPeerMu.Unlock()
	return dag.peerSyncHeight[nodeURL]
}

func (dag *BlockDAG) advancePeerSyncHeight(nodeURL string, height int64) {
	dag.syncPeerMu.Lock()
	defer dag.syncPeerMu.Unlock()
	fortgeschritten := height > dag.peerSyncHeight[nodeURL]
	if fortgeschritten {
		dag.peerSyncHeight[nodeURL] = height
	}
	// Zeitstempel IMMER setzen, auch wenn die Hoehe gleich blieb -- siehe
	// peerSyncSeenAt's eigenen Kommentar: ein feststeckender Peer ist genau
	// der Fall, den die Bremse braucht.
	if dag.peerSyncSeenAt == nil {
		dag.peerSyncSeenAt = make(map[string]time.Time)
		dag.peerSyncEigeneHoehe = make(map[string]int64)
	}
	dag.peerSyncSeenAt[nodeURL] = time.Now()
	// Die eigene Hoehe im selben Moment festhalten -- aber NUR, wenn oben auch
	// die Peer-Hoehe fortgeschrieben wurde.
	//
	// peerSyncHeight ist ein Hoechststand ("if height > ..."), diese hier war
	// es nicht: sie wurde bei jedem Aufruf gesetzt. Uebergeben wird highestSeen
	// -- die hoechste Hoehe, die DIESE Sync-Runde gesehen hat, nicht die Hoehe
	// des Peers. Holt eine Runde nichts Neues, bleibt der eine Wert stehen und
	// der andere laeuft weiter; die Differenz waechst dann mit jedem selbst
	// produzierten Block. Am 11.09.2026 standen dadurch 5.160 Bloecke
	// "Rueckstand" zwischen zwei byte-identischen Knoten.
	if dag.peerSyncEigeneHoehe == nil {
		dag.peerSyncEigeneHoehe = make(map[string]int64)
	}
	if fortgeschritten {
		dag.peerSyncEigeneHoehe[nodeURL] = dag.heightSchnell.Load()
	}
}

// cleanSyncStreakThreshold is how many CONSECUTIVE doSyncOnce cycles in a
// row must find nothing unmerged from a peer before hasCaughtUpWithAllPeers
// trusts it — one clean cycle could just be luck (e.g. a page landing
// between two concurrent bursts); several in a row is a genuine signal.
const cleanSyncStreakThreshold = 3

// recordCleanSyncCycle and resetCleanSyncStreak maintain cleanSyncStreak
// (see that field's own struct comment for the full incident this closes).
// doSyncOnce calls exactly one of these at the end of every cycle: clean if
// every page it fetched from nodeURL either had nothing new, or attached
// everything it did have; reset the instant a page returns blocks this
// node could NOT merge — the live signature of an active fork, not
// evidence of being caught up no matter how the raw height numbers read.
func (dag *BlockDAG) recordCleanSyncCycle(nodeURL string) {
	dag.syncPeerMu.Lock()
	defer dag.syncPeerMu.Unlock()
	dag.cleanSyncStreak[nodeURL]++
}

func (dag *BlockDAG) resetCleanSyncStreak(nodeURL string) {
	dag.syncPeerMu.Lock()
	defer dag.syncPeerMu.Unlock()
	dag.cleanSyncStreak[nodeURL] = 0
}

// hasCaughtUpWithAllPeers reports whether EVERY seed in seeds has reached
// cleanSyncStreakThreshold consecutive clean sync cycles — see
// cleanSyncStreak's own struct comment. Requires at least one seed to have
// been observed at all (an empty/all-unknown seed list is not "caught up",
// it's "hasn't started trying yet").
func (dag *BlockDAG) hasCaughtUpWithAllPeers(seeds []string) bool {
	if len(seeds) == 0 {
		return false
	}
	dag.syncPeerMu.Lock()
	defer dag.syncPeerMu.Unlock()
	for _, seed := range seeds {
		if dag.cleanSyncStreak[seed] < cleanSyncStreakThreshold {
			return false
		}
	}
	return true
}

// deepScanFloor is doSyncOnce's deepScan minHeight — see that call site's
// own FIX comment for the full 2026-07-04 permanent-non-convergence
// incident. BootHeight() is only a safe, inclusive-enough floor when
// BootHeightCheckpointBacked() is true: /api/blocks?min_height=N is
// EXCLUSIVE (Height > N), so using BootHeight() as the floor permanently
// excludes that exact height from every fetch — correct when a checkpoint-
// seeded resync already placed a real, verified block there (dag.blocks'
// anchor for the first block above it), but for a plain restart BootHeight
// is just a locally-computed number with no such guarantee. Confirmed live:
// a peer's real common-ancestor block sat exactly at BootHeight, and no
// number of deepScan passes could ever recover once it was permanently
// excluded.
//
// FIX (P0, 2026-07-24 — "this can't be happening on every redeploy", and it
// was): the non-checkpoint-backed branch used to return 0 outright, on the
// reasoning that a genuinely isolated node must be able to find its real
// common ancestor however deep. That reasoning is sound about CORRECTNESS
// and wrong about COST, because it made the deepest possible search the
// DEFAULT for the most ordinary event there is — a plain restart.
//
// BootHeightCheckpointBacked() is true only in the resync branch of
// RefreshBootHeightAfterSnapshotImport; an ordinary redeploy therefore
// always landed on `return 0`. doSyncOnce starts every restart with an empty
// peerSyncHeight, falls into its `minHeight < 0` branch, and adopts this
// floor — so every redeploy without a resync sent the node re-walking from
// genesis, ~1.78M blocks in deepScanPageBudgetPerCall-sized strides, while
// foreign_attach sat at 0 and its height stayed frozen for many minutes.
// Confirmed live on Contabo1: healthy and merging for 27 minutes
// (foreign_attach 102, merging 3 tips, +1111 blocks), restarted by a
// deploy, and immediately back to 0 attaches at a frozen height — while an
// EARLIER restart the same evening recovered inside 161 seconds purely
// because an in-process resync had just set checkpointBacked and this
// function returned BootHeight instead of 0.
//
// The floor does not have to be right, only cheap and recoverable: a full
// sweep that reaches the peer's tip while still leaving blocks unmerged
// calls lowerDeepScanFloor, which halves the distance toward
// finalityFloorLimit() on each such sweep and so converges on a genuinely
// deep common ancestor in O(log(floor)) passes (see its own comment — that
// mechanism exists precisely for "the floor was too high"). So this is a
// STARTING GUESS with an adaptive escape hatch, not a guarantee that has to
// hold on the first try. Starting just below bootHeight makes the ordinary
// case — a node whose own chain is intact and merely needs the last few
// hundred blocks — resolve in one short sweep, and costs a genuinely deep
// divergence only a handful of extra halvings.
//
// The margin below bootHeight is what keeps the original 2026-07-04
// incident closed: min_height is EXCLUSIVE, so a floor AT bootHeight would
// again permanently exclude a common ancestor sitting exactly there.
func (dag *BlockDAG) deepScanFloor() int64 {
	if dag.BootHeightCheckpointBacked() {
		return dag.BootHeight()
	}
	boot := dag.BootHeight()
	if boot <= plainRestartDeepScanMargin {
		return 0 // young chain — the whole history is within one sweep anyway
	}
	return boot - plainRestartDeepScanMargin
}

// plainRestartDeepScanMargin is how far BELOW bootHeight deepScanFloor starts
// on a plain, non-checkpoint-backed restart — see that function's own comment.
//
// Sized for the real question after an ordinary restart: how far can this
// node's chain have diverged from its peers' while it was down? A deploy is
// a couple of minutes, i.e. low hundreds of blocks at BLOCK_TIME=1s, so 5000
// covers that case many times over while still being one cheap sweep
// (deepScanPageBudgetPerCall alone covers 10,000 blocks per call). Anything
// deeper is handled by lowerDeepScanFloor's halving rather than by guessing
// a bigger number here — which is exactly why this constant only has to be
// generous, not correct.
const plainRestartDeepScanMargin = 5000

// finalityFloorLimit is the lowest height lowerDeepScanFloor will ever narrow
// a peer's floor down to. isFinalityViolation (finality.go) unconditionally
// rejects any block below finalizedHeight-finalityHeightSlack regardless of
// how far back deepScan searches — so searching past that point can never
// recover anything, it would only waste a full sweep re-scanning a range
// doSyncOnce's own isFinalityViolation pre-check already silently skips
// every block in. Returns 0 (no limit beyond deepScan's own genesis floor)
// before any checkpoint has been finalized yet.
func (dag *BlockDAG) finalityFloorLimit() int64 {
	if dag.state == nil {
		return 0
	}
	finalizedHeight, _ := dag.state.GetFinalizedCheckpoint()
	if finalizedHeight == 0 {
		return 0
	}
	limit := finalizedHeight - finalityHeightSlack
	if limit < 0 {
		return 0
	}
	return limit
}

// effectiveDeepScanFloor is deepScanFloor(), further narrowed to nodeURL's
// own deepScanFloorOverride if lowerDeepScanFloor has already lowered it for
// this specific peer (see that function's own comment for when/why). Reads
// the override under lastDeepScanAtMu — the same per-peer bookkeeping lock
// deepScanFloorOverride's own struct comment documents (block.go).
func (dag *BlockDAG) effectiveDeepScanFloor(nodeURL string) int64 {
	floor := dag.deepScanFloor()
	dag.lastDeepScanAtMu.Lock()
	override, ok := dag.deepScanFloorOverride[nodeURL]
	dag.lastDeepScanAtMu.Unlock()
	if ok && override < floor {
		return override
	}
	return floor
}

// clearDeepScanFloorOverride resets nodeURL back to trusting deepScanFloor()
// as-is — called once a deepScan sweep against this peer actually resolves
// cleanly, so a LATER, unrelated gap doesn't inherit a floor lowered to chase
// a completely different incident.
func (dag *BlockDAG) clearDeepScanFloorOverride(nodeURL string) {
	dag.lastDeepScanAtMu.Lock()
	delete(dag.deepScanFloorOverride, nodeURL)
	dag.lastDeepScanAtMu.Unlock()
}

// lowerDeepScanFloor narrows nodeURL's deepScan floor after a FULL sweep
// starting at sweptFrom (deepScanFloor()/the previous override, whichever
// doSyncOnce actually started this sweep from) reached the peer's tip
// (reachedPeerTip) yet still could not merge everything (sawUnmergedBlocks).
//
// FIX (P0, 2026-07-10 — Primary/Contabo1 permanent-partial-merge incident):
// deepScanFloor()'s checkpoint-backed branch only guarantees THIS node's own
// history is anchored by a real block at BootHeight — it says nothing about
// whether a SPECIFIC peer's fork was ever fully merged before BootHeight
// advanced past it. Confirmed live: after a sustained sync-starvation
// incident (see the deepScan-page-budget fix this session, 7a9dc58), Primary
// kept missing a contiguous run of Contabo1's own chain sitting BELOW its own
// (checkpoint-backed, correctly-anchored-for-ITS-OWN-history) BootHeight — a
// full deepScan sweep from that floor to Contabo1's tip reached the tip
// cleanly but never touched the gap, because the gap was never IN [floor,
// tip] to begin with. Halving the distance toward finalityFloorLimit() each
// time this happens (rather than jumping straight to 0/the finality limit)
// keeps the common case — a gap just below the floor, e.g. from a bounded
// starvation incident — cheap to find in one or two sweeps, while still
// guaranteeing convergence for a pathologically deep gap within
// O(log(floor)) sweeps. Never lowers at or below finalityFloorLimit(): past
// that point isFinalityViolation would reject the recovered block anyway
// (see that function's own comment), so there is nothing further to gain by
// searching there — see abandonOrphansWaitingFor's new call site
// (AddPeerBlock's finality gate) for what actually happens to orphans stuck
// at that boundary.
func (dag *BlockDAG) lowerDeepScanFloor(nodeURL string, sweptFrom int64) {
	limit := dag.finalityFloorLimit()
	if sweptFrom <= limit {
		return // already at (or below) the lowest floor worth trying
	}
	newFloor := limit + (sweptFrom-limit)/2
	dag.lastDeepScanAtMu.Lock()
	dag.deepScanFloorOverride[nodeURL] = newFloor
	dag.lastDeepScanAtMu.Unlock()
	fmt.Printf("[HTTP-SYNC] ⚠ Full deepScan sweep from height %d to %s's tip still left blocks unmerged — lowering this peer's deepScan floor to %d to search further back for a common ancestor\n",
		sweptFrom, nodeURL, newFloor)
}

// deferralsAreNotResolving was the time-based attempt at the check doSyncOnce
// now performs directly, and is kept only so its failure mode stays on record:
// the `totalAdded > 0` early-out below scored a cycle as clean whenever the
// node merged ANY block, including a single unrelated gap-fill from
// fetchMissingAncestors, while orphaning the peer's entire live chain. A forked
// node reached the clean-streak threshold through that hole and resumed
// producing on its own branch.
//
// doSyncOnce instead re-checks each deferred hash against the DAG after
// fetching, which requires no timer, no grace window and no "did we merge
// anything" proxy: either the block is there or it is not.
//
// Deliberately unreferenced. Do not reintroduce it as a gate.
//
// maxTrackedDeferralsPerPeer bounds the watch list below. A restart backlog can
// defer thousands of blocks in one cycle; past this many the peer is plainly
// not merely a page boundary ahead, and keeping more hashes buys no extra
// signal — the ones already tracked will answer the question.
const maxTrackedDeferralsPerPeer = 4096

// reconcileDeferrals decides whether this peer's deferred blocks are ordinary
// catch-up or a fork, and returns how many are fork evidence.
//
// FIX (P0, 2026-07-25, second pass — the first pass deadlocked production):
// the check this replaces asked whether the blocks deferred THIS cycle were in
// the DAG by the end of THIS cycle. On a live chain the answer is always no,
// and not because of a fork: the newest blocks arrive by push while their
// parents are still in flight, so every single cycle ends with a handful of
// tip blocks legitimately unresolved. Confirmed live within minutes of
// deploying it — Contabo1 was 16 blocks off the primary's tip, merging
// normally ("Added 130 new blocks", "Tips: 4", checkpoint advancing), and
// still printed
//
//	[HTTP-SYNC] ⚠ 21 of 21 deferred block(s) still not in the DAG ...
//	[BLOCK] ⏳ Not yet 3 consecutive clean sync cycles with every trusted seed
//
// once a second, forever. A healthy node could never reach the threshold, so
// neither secondary produced a single block. That is the same class of defect
// as the one it was fixing, from the opposite direction.
//
// The distinction that actually separates the two cases is TIME, not the cycle
// boundary: a parent that is merely in flight arrives within a propagation
// delay; a parent on a branch this node will never receive never arrives at
// all. So a deferred hash is recorded with the moment it was first seen, and
// only counts against the peer once it has survived proposerBreakerOrphanGrace
// — the project's existing notion of how long a parent may legitimately still
// be on the wire (8s baseline, widened by TuneProposerBreakerForBlockTime, and
// the very window IsWithinOrphanGrace already deferred the block under).
//
// Resolved hashes are dropped, so the list only ever holds genuinely open
// deferrals and a healthy node converges to zero and produces.
func (dag *BlockDAG) reconcileDeferrals(nodeURL string, deferred []string) int {
	now := time.Now().Unix()
	graceSecs := int64(proposerBreakerOrphanGrace.Seconds())

	// FIX (P0, 2026-07-25 night — Contabo1 stopped producing over ONE stale
	// orphan): a deferred block whose height has since fallen below the
	// finality floor (finalized height minus finalityHeightSlack) is moot,
	// not fork evidence: isFinalityViolation would REJECT that same block if
	// it re-arrived today, and the below-boot checkpoint gate in AddPeerBlock
	// deliberately never stores such blocks in dag.blocks — so the
	// "resolved = present in dag.blocks" test below can never clear it, no
	// matter how healthy the node is. Confirmed live: Contabo1, byte-identical
	// with the network at the tip, sat with exactly one such historical
	// deferral (#1856766, ~700 blocks below its finalized checkpoint) and
	// produced nothing for hours. Judging catch-up by a block that finality
	// has already passed judges nothing — drop it. Heights come from the
	// orphan queue itself (the deferred block is, by construction, sitting
	// there waiting on its missing parent). Both lookups happen before
	// deferredWatchMu so lock ordering stays leaf-only.
	var finalityFloor int64
	if dag.state != nil {
		if fh, _ := dag.state.GetFinalizedCheckpoint(); fh > finalityHeightSlack {
			finalityFloor = fh - finalityHeightSlack
		}
	}
	// Fetched UNCONDITIONALLY, not just when a finality floor exists: the
	// membership of this map — not only the heights in it — is now load-bearing.
	// See the "no longer queued" check in the loop below.
	queuedHeights := dag.queuedOrphanHeights()

	dag.deferredWatchMu.Lock()
	defer dag.deferredWatchMu.Unlock()
	if dag.deferredWatch == nil {
		dag.deferredWatch = make(map[string]map[string]int64)
	}
	watch := dag.deferredWatch[nodeURL]
	if watch == nil {
		watch = make(map[string]int64, len(deferred))
		dag.deferredWatch[nodeURL] = watch
	}
	for _, h := range deferred {
		if _, tracked := watch[h]; !tracked && len(watch) < maxTrackedDeferralsPerPeer {
			watch[h] = now
		}
	}
	if len(watch) == 0 {
		return 0
	}

	stale := 0
	dag.mu.RLock()
	defer dag.mu.RUnlock()
	for h, firstSeen := range watch {
		if _, present := dag.blocks[h]; present {
			delete(watch, h)
			continue
		}
		height, stillQueued := queuedHeights[h]
		// FIX (P0, 2026-07-26 — Contabo1 produced nothing for hours over TWO
		// stale deferrals): a deferred hash that is no longer in the orphan
		// queue AND never made it into dag.blocks can never leave this watch
		// list by any existing path, so it pins the peer's clean-sync streak at
		// zero forever and blocks production for good.
		//
		// The 2026-07-25 moot check below was written for the same class of
		// defect and misses this case by construction: it looks the height up
		// in queuedOrphanHeights(), which only knows blocks STILL SITTING in
		// the orphan queue. Once a deferral leaves that queue unresolved —
		// abandonOrphansWaitingFor dropping it when its parent was refused, or
		// the orphanAbandonAfter TTL expiring it — the hash is in neither
		// dag.blocks nor the queue, so "resolved" is false and "known" is
		// false, and both escape hatches are shut at once.
		//
		// Measured live: Contabo1 at height 1939945, byte-identical state root
		// with both peers, orphan_missing_parents = 0, zero AddPeerBlock
		// rejections in 4000 log lines — and clean_sync_streak 1059 against
		// Contabo2 but exactly 0 against the primary, printing "2 deferred
		// block(s) have now gone unresolved for longer than 48s" once a second
		// and producing nothing. The two hashes were deferred during the
		// unknown-proposer fork earlier that day and abandoned from the queue
		// when it healed.
		//
		// Dropping them cannot blind the fork detector. This node has already
		// stopped waiting for these blocks; nothing will ever act on them
		// again. A peer that is genuinely forked keeps producing, so every
		// cycle contributes FRESH deferrals that enter this watch normally and
		// still stall the streak — which is precisely how the 2026-07-25
		// "forgave deferrals outright" regression was caught. What is dropped
		// here is only the residue of a fork that is already over.
		// Deliberately gated on orphanAbandonAfter (15 min), NOT on the 48s
		// grace: at the grace boundary a not-yet-queued deferral is still
		// exactly the fork evidence TestReconcileDeferrals_DeferralOutlivingThe
		// GraceCounts exists to protect, and dropping it there would re-open the
		// 2026-07-25 hole where a forked node scored clean and produced on its
		// own branch. orphanAbandonAfter is this codebase's own existing
		// threshold for "this orphan is never going to resolve", so past it the
		// hash is residue by the project's own definition. A genuinely forked
		// peer keeps producing, so fresh deferrals keep entering this watch and
		// keep the streak at zero long before anything here reaches 15 minutes.
		if !stillQueued && now-firstSeen > int64(orphanAbandonAfter.Seconds()) {
			delete(watch, h)
			continue
		}
		// Moot check — see the finalityFloor comment above: finality has
		// passed this block's height, it can never be stored, so it must
		// never count against this peer's catch-up judgment.
		if finalityFloor > 0 && height < finalityFloor {
			delete(watch, h)
			continue
		}
		if now-firstSeen > graceSecs {
			stale++
		}
	}
	return stale
}

// queuedOrphanHeights returns hash→height for every block currently sitting
// in the orphan queue (the values of dag.orphans, i.e. blocks waiting on a
// missing parent). Used by reconcileDeferrals to recognize deferred blocks
// whose height finality has since passed — see its finalityFloor comment.
func (dag *BlockDAG) queuedOrphanHeights() map[string]int64 {
	dag.orphansMu.Lock()
	defer dag.orphansMu.Unlock()
	m := make(map[string]int64)
	for _, waiting := range dag.orphans {
		for _, b := range waiting {
			m[b.Hash] = b.Height
		}
	}
	return m
}

// forgetDeferral removes ONE hash from every peer's deferral watch. Called
// when a block is accepted WITHOUT being stored (AddPeerBlock's below-boot
// checkpoint gate — "this data is already covered by the snapshot") — the one
// acceptance path reconcileDeferrals' presence-in-dag.blocks test can never
// clear on its own, which otherwise leaves a permanently-stale watch entry
// gating production. See the 2026-07-25 Contabo1 incident in
// reconcileDeferrals' finalityFloor comment.
func (dag *BlockDAG) forgetDeferral(hash string) {
	dag.deferredWatchMu.Lock()
	for _, watch := range dag.deferredWatch {
		delete(watch, hash)
	}
	dag.deferredWatchMu.Unlock()
}

// forgetDeferralWatch drops a peer's watch list. Called after a resync, where
// every recorded hash refers to the pre-resync chain and would otherwise
// condemn the fresh one it knows nothing about.
func (dag *BlockDAG) forgetDeferralWatch() {
	dag.deferredWatchMu.Lock()
	dag.deferredWatch = nil
	dag.deferredWatchMu.Unlock()
}

//nolint:unused // retained as documentation of a fixed defect
func deferralsAreNotResolving(dag *BlockDAG, totalDeferred, totalAdded int) bool {
	if totalDeferred == 0 || totalAdded > 0 {
		return false
	}
	lastMerge := dag.lastSuccessfulPeerSyncAt.Load()
	if lastMerge <= 0 {
		return false
	}
	return time.Now().Unix()-lastMerge > int64(proposerBreakerOrphanGrace.Seconds())
}

func (dag *BlockDAG) doSyncOnce(nodeURL string) (ok bool) {
	const pageSize = 500
	const maxPagesPerCall = 2000 // hard cap: 1,000,000 blocks per call — headroom, not unbounded
	// FIX: requesting strictly "height > my own height" misses SIBLINGS at
	// or just below that height that other validators produced. A later
	// block's parent can be one of those siblings (e.g. the peer's own
	// previous block, at a height I already consider "done" because MY
	// own block at that height got there first) — if I never fetched it,
	// AddPeerBlock rejects every subsequent block built on top of it for
	// missing a parent I don't have, forever. Confirmed in production:
	// three concurrent validators each kept seeing ONLY their own
	// single-parent chain in their own /api/blocks output — never each
	// other's blocks — because the height-exclusive fetch never pulled in
	// the sibling branches needed to resolve later parents. Re-requesting
	// a small overlap window of already-"passed" heights each cycle is
	// cheap (AddPeerBlock dedupes by hash) and guarantees sibling forks
	// from other validators get imported before something builds on them.
	const syncOverlap = 20
	// deepScan: when we have orphan blocks whose parents aren't in our normal
	// overlap window, drop all the way to height 0 and scan forward.  The
	// hash-by-hash approach (fetchMissingAncestors) can only walk back one
	// level per HTTP request — for a peer whose validator chain started
	// thousands of blocks ago that takes hours.  Fetching in height-ordered
	// pages is O(N/pageSize) requests for N missing blocks, not O(N).
	// deepScan stays true for the duration of this call; the next call will
	// re-evaluate whether orphans still exist.
	//
	// THROTTLE (P2-01 audit, confirmed live on Contabo 2026-06-30): a large
	// genuinely-unresolvable orphan backlog (stale references to a node's own
	// pre-fix bad blocks, never resolvable from any peer) keeps
	// MissingParentHashes() non-empty for the full 15-minute
	// orphanAbandonAfter window. Without this throttle, every 6s sync tick
	// re-ran the O(chain length) full walk for that entire window — confirmed
	// live: 99% CPU sustained for minutes at chain length ~50,000 with ~8,500
	// distinct missing parents pending abandonment, and the normal windowed
	// sync below (which WOULD have kept making real progress) never got a
	// chance to run because deepScan always took over. At most one full
	// height-0 walk per deepScanMinInterval; fetchMissingAncestors (the
	// cheap, targeted hash lookup) still runs every single cycle regardless.
	wantDeepScan := len(dag.MissingParentHashes()) > 0
	// FIX (P0, 2026-07-10): a deepScan pass already IN PROGRESS (resume
	// height beyond the floor — see deepScanResumeHeight's struct comment)
	// must not wait out claimDeepScanSlot's 30s-per-peer cooldown between
	// each bounded continuation — that cooldown exists to throttle how
	// often an expensive full walk gets STARTED, not to throttle an
	// already-bounded, already-cheap continuation of one already running.
	// Gating continuations on it too would make walking past a large
	// already-known historical region (e.g. ~680,000 blocks, confirmed
	// live) take tens of minutes in 30s-spaced 10,000-block increments
	// instead of well under a minute back-to-back.
	resumingDeepScan := dag.getDeepScanResumeHeight(nodeURL) > 0
	deepScan := wantDeepScan && (resumingDeepScan || dag.claimDeepScanSlot(nodeURL))
	// FIX (audit 2026-07-06, definitive root cause of a 3-node non-merging
	// incident): this used to be dag.Height()-syncOverlap — dag.Height() is
	// the highest height from ANY source, including this node's own
	// continuous self-production, which races ahead of real per-peer catch-
	// up once this node produces a block every tick while nodeURL's blocks
	// arrive with any latency at all. Once self-production had raced far
	// enough ahead, this window permanently requested a range past
	// nodeURL's actual next block — and since deepScan only activates once
	// something has ALREADY failed to attach as an orphan, no missing-
	// parent entry was ever created to trigger recovery either: the gap
	// silently persisted forever, visible live as one node successfully
	// merging blocks from every peer while its peers' own canonical chains
	// never advanced past their pre-existing self-produced history no
	// matter how many times they were resynced. peerSyncHeight (see its own
	// struct comment) tracks progress against THIS peer specifically,
	// immune to this node's own production rate.
	minHeight := dag.getPeerSyncHeight(nodeURL) - syncOverlap
	if minHeight < 0 || deepScan {
		// See deepScanFloor's own comment for why this is NOT simply
		// dag.BootHeight() — the 2026-07-04 permanent-non-convergence
		// incident this fixes. effectiveDeepScanFloor further narrows this
		// to nodeURL's own deepScanFloorOverride if an earlier full sweep
		// against this specific peer already proved deepScanFloor() itself
		// sits above the real common ancestor — see lowerDeepScanFloor's
		// own comment.
		minHeight = dag.effectiveDeepScanFloor(nodeURL)
		if deepScan {
			// Resume a previously-bounded pass instead of restarting the
			// full historical walk from the floor every call — see
			// deepScanResumeHeight's own struct comment (block.go).
			if resume := dag.getDeepScanResumeHeight(nodeURL); resume > minHeight {
				minHeight = resume
			}
		}
	}
	// sweepFloor records where THIS deepScan sweep actually started (before
	// the per-page loop below advances minHeight forward as its own cursor)
	// — lowerDeepScanFloor needs the sweep's starting point, not wherever it
	// ended up, to know how far below it to search next.
	sweepFloor := minHeight
	totalAdded := 0
	highestSeen := int64(-1)
	// sawUnmergedBlocks feeds cleanSyncStreak (see that field's own struct
	// comment) — set true the instant a page contains a genuinely new block
	// (not genesis, not already known — see the per-block loop below) that
	// AddPeerBlock REFUSED. That is the live signature of an active fork:
	// real data exists on nodeURL that this node cannot place, which no
	// amount of waiting on a height number alone can distinguish from
	// "genuinely nothing new".
	//
	// A block merely DEFERRED behind a still-in-flight parent is explicitly
	// not that — see the IsWithinOrphanGrace branch in the per-block loop for
	// why counting those here made a restart take minutes to resume
	// producing. Those are collected in deferredHashes instead and CHECKED at
	// the end of the cycle: a deferral is benign only if it actually resolved.
	sawUnmergedBlocks := false
	agedOrphans := 0
	deferredHashes := make([]string, 0, 64)
	// P1-02: track (minHeight, afterHash) cursor so same-height siblings that
	// don't fit in one page are not skipped.  afterHash is empty for the first
	// page (ordinary Height > minHeight query) and set to the last block's hash
	// whenever a full page is returned, advancing the cursor into the next page.
	var afterHash string
	// FIX (P0, 2026-07-10): deepScan uses a much smaller page budget than an
	// ordinary catch-up call — see deepScanPageBudgetPerCall's own comment
	// for the incident this closes (an unbounded deepScan pass blocking
	// this peer's entire sync loop for minutes). reachedPeerTip records
	// whether this call ended because the peer genuinely had nothing more
	// (a true empty page), vs. merely running out of this call's budget —
	// only the former means a deepScan pass has actually finished a
	// complete sweep (see the len(blocks)==0 branch below and this
	// function's post-loop bookkeeping).
	pagesBudget := maxPagesPerCall
	if deepScan {
		pagesBudget = deepScanPageBudgetPerCall
	}
	// ZEITBUDGET FUER DEN GANZEN ZYKLUS. pagesBudget allein begrenzt nur die
	// ANZAHL der Seiten (2000), nicht ihre Dauer. Jede Seite darf 30 s
	// brauchen (httpSyncClient), also ist ein Aufruf praktisch unbegrenzt --
	// und der Aufrufer holt erst die naechste Runde, wenn diese zurueckkehrt.
	//
	// GEMESSEN am 06.09.2026 auf C1 unter Last: clean_cycles 0, saemtliche
	// resets_* 0, seitenfehler 0, bei 149 gate_skips und stalled=206s. Alle
	// Zaehler auf null heisst, dass noteStreakOutcome am Ende NIE erreicht
	// wurde -- der Zyklus lief noch. Die Hoehe stieg dabei weiter, weil Bloecke
	// ueber /api/blocks/push ankommen und diesen Pfad gar nicht brauchen. Der
	// Knoten sah damit von aussen gesund aus und produzierte trotzdem nichts:
	// ohne abgeschlossenen Zyklus waechst der Streak nicht, und ohne Streak
	// bleibt das Tor zu.
	//
	// Ein abgelaufenes Budget ist KEIN Fehler: es wird wie das Seitenbudget
	// behandelt (Schleife verlassen, melden was angehaengt wurde), damit ein
	// Knoten, der ehrlich aufholt, weiter saubere Zyklen sammelt statt sie zu
	// verlieren. Das Aufholen dauert dadurch nicht laenger -- es zerfaellt nur
	// in mehrere Zyklen, von denen jeder einzelne gewertet wird.
	zyklusBudget := 20 * time.Second
	if deepScan {
		zyklusBudget = 45 * time.Second
	}
	zyklusStart := time.Now()
	budgetAbgelaufen := false
	reachedPeerTip := false
	for page := 0; page < pagesBudget; page++ {
		if time.Since(zyklusStart) > zyklusBudget {
			budgetAbgelaufen = true
			fmt.Printf("[HTTP-SYNC] ⏱ %s: Zeitbudget von %s nach %d Seite(n) aufgebraucht — dieser Zyklus wird gewertet, der naechste macht weiter%c", nodeURL, zyklusBudget, page, 10)
			break
		}
		blocks, usedFallback, gekuerzt, err := dag.fetchBlocksSinceWithFallback(nodeURL, minHeight, afterHash, pageSize)
		if err != nil {
			fmt.Printf("[HTTP-SYNC] ✗ Could not fetch page (min_height=%d) from %s: %v\n", minHeight, nodeURL, err)
			if page == 0 {
				// Sichtbar machen, dass dieser Zyklus gescheitert ist.
				//
				// Vorher kehrte dieser Zweig zurueck, OHNE noteStreakOutcome zu
				// rufen -- der Zyklus zaehlte also weder als sauber noch als
				// Ruecksetzung. Auf dem Primary am 05.09.2026 sah das so aus:
				//
				//	clean_cycles 0, resets_* 0, gate_skips 293, never_produced true
				//
				// Alle Zaehler auf null liest sich wie "es passiert nichts",
				// waehrend in Wahrheit JEDER Zyklus an einer zu grossen Seite
				// scheiterte. Die Ursache lag Stunden im Dunkeln, weil genau
				// die Zahl fehlte, die sie benannt haette. Ein Zaehler, der den
				// haeufigsten Fehlerfall nicht abbilden kann, ist keiner.
				//
				// Als Ruecksetzung gezaehlt, weil ein Zyklus, der nicht einmal
				// eine Seite lesen konnte, kein Beleg fuer "aufgeholt" ist.
				merkeSyncSeitenfehler()
				noteStreakOutcome(true, 0, false, 0)
				return false // never even got a first page — treat as a failed sync attempt
			}
			break // got at least one page this call; report what we added
		}
		if len(blocks) == 0 {
			reachedPeerTip = true
			break // caught up — peer has nothing newer than our height
		}
		addedThisPage := 0
		bekanntThisPage := 0 // schon im Speicher-DAG -- siehe zyklusStoppenNachSeite
		for _, block := range blocks {
			// Das Zeitbudget auch HIER pruefen, nicht nur je Seite. Die teure
			// Arbeit steckt in dieser Schleife: eine Seite kann acht Bloecke mit
			// je 7.000 Ueberweisungen tragen, also 56.000 Stueck, die einzeln
			// geprueft und angehaengt werden. Wird das Budget nur am
			// Seitenanfang geprueft, laeuft ein Zyklus trotzdem minutenlang --
			// und ein Zyklus, der nicht endet, wird nie gewertet.
			//
			// GEMESSEN am 07.09.2026, nachdem das Seiten-Budget schon eingebaut
			// war: C2 stand mit clean_cycles 0, saemtlichen resets_* 0,
			// seitenfehler 0 und 185 gate_skips bei stalled=420s. Dieselbe
			// Signatur wie zuvor auf C1 -- alle Zaehler null, weil das Ende der
			// Funktion nie erreicht wurde.
			if time.Since(zyklusStart) > zyklusBudget {
				budgetAbgelaufen = true
				break
			}
			// Der Blockproduktion Platz machen, falls sie wartet. Hier wird KEINE
			// Sperre gehalten -- AddPeerBlock nimmt sie je Block selbst und gibt
			// sie wieder frei -- also ist dies genau der Moment, in dem ein
			// Wartender zum Zug kommen kann. Siehe produktion_vorrang.go.
			syncLaesstProduktionVor()
			// FIX: genesis is always created locally and AddPeerBlock always
			// rejects a peer-supplied genesis (by design — see its own
			// comment). Without this skip, every single sync cycle forever
			// re-attempts and re-logs "Rejected peer genesis", since it's
			// never marked as "exists" and so never short-circuits like a
			// normal already-known block would.
			if block.IsGenesis {
				continue
			}
			if block.Height > highestSeen {
				highestSeen = block.Height
			}
			// SECURITY (P0, launch audit 2026-07-03): see isTrustedSyncSource.
			block.FromSync = dag.isTrustedSyncSource(nodeURL)
			// FIX (audit 2026-07-06): skip a block that's already below our
			// own finalized checkpoint before ever queueing it as an orphan —
			// isFinalityViolation would reject it later anyway (block.go's
			// AddPeerBlock calls it), but only after paying for a full
			// dag.mu write-lock, orphan-queue insert, and log line. Confirmed
			// live: a large backlog page fetched right after a snapshot
			// resync (this peer's history spans a window our own pruning
			// window has already moved past) produced hundreds of these
			// pointless orphan/reject cycles per page. Harmless to skip here
			// — a genuinely useful gap-fill within finalityHeightSlack of the
			// checkpoint still passes this check unchanged.
			exists, violatesFinality := dag.bekanntOderUnterFinalitaet(block)
			if exists {
				bekanntThisPage++
			}
			if violatesFinality {
				// FIX (2026-07-24): skipping the block stays exactly as
				// above — but it must not also be REPORTED as a clean sync
				// cycle. This branch means real data exists on nodeURL that
				// this node is structurally unable to take (its own hard
				// finality checkpoint has sealed those heights off), which
				// is the signature of a fork, not of being caught up. Left
				// counting as clean, cleanSyncStreak climbed to its
				// threshold on exactly the peer this node could merge
				// nothing from, and hasCaughtUpWithAllPeers (block.go)
				// reported "caught up with every trusted seed" for it.
				//
				// Cannot pin a trusted seed's streak at 0 and stall
				// production: isFinalityViolation returns false outright for
				// block.FromSync, which doSyncOnce sets from
				// isTrustedSyncSource on the line above — so for a seed this
				// branch is unreachable by construction. It only ever
				// corrects the streak of a non-seed peer, whose value feeds
				// SyncDiagnostics rather than any gate.
				//
				// AB DEM FROMSYNC-STICHTAG (fromsync_stichtag.go) gilt das
				// nicht mehr: fuer Bloecke ab dem Stichtag, und ab Empfangszeit
				// Ab fuer jeden FromSync-Block (Stelle 2, Befund F2). Dann ist
				// der Zweig auch fuer einen Seed erreichbar, und ein Seed, der nur
				// Bloecke unter der eigenen Finalitaet liefert, zaehlt nicht
				// als sauber. Das ist gewollt -- es ist die Signatur einer
				// Gabel --, kann aber das Sync-Tor (hasCaughtUpWithAllPeers)
				// gegen diesen Seed geschlossen halten. Siehe
				// docs/FROMSYNC_STICHTAG.md, "Was danach anders ist".
				sawUnmergedBlocks = true
				continue
			}
			// FIX (durable fix, 2026-07-04): doSyncOnce's own ordered paged
			// catch-up is exactly the deliberate, self-initiated fetch the
			// circuit breaker's SelfFetched exemption exists for — see that
			// field's own comment (block.go). Authorization remains a wholly
			// separate, still-fully-enforced gate below.
			block.SelfFetched = true
			if !exists {
				if dag.AddPeerBlock(block) {
					addedThisPage++
				} else if dag.IsWithinOrphanGrace(block) {
					// FIX (P1, 2026-07-25 — "es dauert immer noch ewig bis die
					// Contabos nach dem Redeploy wieder laufen"): a block that
					// AddPeerBlock DEFERRED is not a block it REFUSED, and only
					// the second is evidence of a fork.
					//
					// cleanSyncStreak gates block production through
					// hasCaughtUpWithAllPeers (block.go): three CONSECUTIVE
					// cycles per seed with nothing unmerged. Counting a
					// deferred block as unmerged made that unreachable during
					// exactly the situation a restart creates. Ordered paged
					// catch-up walks a backlog in height order across pages of
					// 500; a page boundary routinely lands between a block and
					// a parent that is one page further on, so the child is
					// queued as an orphan and resolved seconds later by
					// fetchMissingAncestors or by the next page. That is the
					// normal, healthy shape of catch-up — and it reset the
					// streak to 0 on essentially every cycle for as long as the
					// backlog lasted. Nothing bounded the wait:
					// syncStallTimeout (ProduceBlock's escape valve) only opens
					// after 90s of NO peer activity at all, and a node busily
					// draining a backlog keeps it firmly shut. The node stayed
					// up, synced, served /api/status — and silently produced
					// nothing, which from the explorer is indistinguishable
					// from a dead box. 75fc466 cut the deep-scan cost of a
					// restart but never touched this, which is why redeploys
					// still took many minutes to resume producing.
					//
					// IsWithinOrphanGrace (block.go) is the exact distinction
					// already trusted for the same class of decision by both
					// circuit breakers: true ONLY when the block fails purely
					// on a missing parent that is still within
					// proposerBreakerOrphanGrace (48s at BLOCK_TIME=1s). It
					// re-derives the missing parent itself, so a block rejected
					// for any other reason — bad signature, unauthorized
					// proposer, finality violation, far-ahead fork — returns
					// false and still resets the streak immediately.
					//
					// The deferral is NOT forgiven here. It is recorded and
					// re-checked once this cycle has finished fetching, below —
					// see the unresolvedDeferrals block after
					// fetchMissingAncestors. The original version of this branch
					// forgave it outright, on the argument that a diverged peer's
					// unreachable parents "age past the grace within one window".
					// That argument was wrong and cost a full day of downtime:
					// the peer keeps producing, so every cycle brings brand-new
					// blocks whose parents are by construction always younger
					// than the grace. See the post-loop comment for the whole
					// failure chain.
					deferredHashes = append(deferredHashes, block.Hash)
				} else if dag.IsOrphanRejection(block) {
					// An orphan whose parent aged past the grace window. Still
					// an orphan, not an invalid block — so it belongs with the
					// deferrals and their trend test, NOT on the immediate-reset
					// path. Measured on Contabo2: 39 resets from this case
					// against zero from deferrals, which is exactly why the
					// backlog escape sat at zero escapes while the gate stayed
					// shut. See IsOrphanRejection in backlog_vs_fork.go.
					agedOrphans++
					deferredHashes = append(deferredHashes, block.Hash)
				} else {
					// Genuinely not an orphan: bad signature, unauthorized
					// proposer, finality violation, far-ahead fork. The
					// immediate reset is correct here and nothing softens it.
					sawUnmergedBlocks = true
				}
			}
		}
		totalAdded += addedThisPage
		// FIX (P2-01 audit, confirmed live on Contabo 2026-06-30): a
		// short page (< pageSize) does NOT reliably mean "peer's tip is
		// within this page" once a deep scan is re-walking ALREADY-KNOWN
		// history. Block production isn't uniformly dense across height —
		// a sparse window (e.g. an early region with fewer concurrent
		// validators) can return fewer than pageSize blocks despite being
		// nowhere near the actual tip. Breaking here during deepScan made
		// every cycle restart from height 0 and exit at the exact same
		// premature sparse window, never reaching the real frontier —
		// confirmed live: dag.height sat motionless for 10+ minutes while
		// orphan housekeeping discarded hundreds of dead-end siblings,
		// because the one page containing the real next height was never
		// fetched. Outside deepScan this remains a correct, cheap signal
		// (normal forward sync only ever requests pages it expects to be
		// at or near the tip), so only deepScan skips the early break.
		if seiteWarDieLetzte(len(blocks), pageSize, deepScan, usedFallback, gekuerzt) {
			afterHash = "" // last page — reset cursor
			break          // peer's tip is within this page
		}
		if gekuerzt {
			syncSeitenGekuerzt.Add(1)
		}
		// Full page returned: advance the cursor to the last block so the
		// next request picks up from that exact position in canonical order.
		// This avoids the same-height sibling skip: if all 500 blocks are at
		// height H, the next request uses ?min_height=H&after_hash=<last>
		// instead of ?min_height=H (which would re-fetch the same 500 blocks).
		lastBlock := blocks[len(blocks)-1]
		minHeight = lastBlock.Height
		afterHash = lastBlock.Hash
		if zyklusStoppenNachSeite(addedThisPage, bekanntThisPage, len(blocks), deepScan) {
			// Normal mode: nothing new AND nothing merely known in a full
			// page -- stop. Looping again would get the same page forever.
			fmt.Printf("[HTTP-SYNC] ⚠ Page above height %d added 0 of %d blocks (%d known) — stopping sync from %s for this cycle\n", minHeight, len(blocks), bekanntThisPage, nodeURL)
			break
		}
	}
	if deepScan {
		if reachedPeerTip {
			// A full sweep actually completed — see deepScanResumeHeight's
			// struct comment for why this resets to 0 (not just stops
			// advancing): a LATER deepScan triggered by a fresh, unrelated
			// orphan must start a genuine full sweep from the true floor
			// again, not silently resume from "already at the tip" and skip
			// over whatever new gap it was actually triggered to find.
			dag.setDeepScanResumeHeight(nodeURL, 0)
			if sawUnmergedBlocks {
				// The sweep walked all the way from sweepFloor to nodeURL's
				// own tip and STILL couldn't merge everything — the real
				// common ancestor isn't in [sweepFloor, tip] at all, it must
				// be below sweepFloor. See lowerDeepScanFloor's own comment.
				dag.lowerDeepScanFloor(nodeURL, sweepFloor)
			} else {
				// Fully resolved — stop overriding so a later, unrelated gap
				// against this same peer starts from the normal floor again
				// instead of inheriting a floor lowered to chase this one.
				dag.clearDeepScanFloorOverride(nodeURL)
			}
		} else {
			// Budget exhausted mid-walk — continue from here next call
			// instead of restarting from the floor.
			dag.setDeepScanResumeHeight(nodeURL, minHeight)
		}
	}
	if highestSeen >= 0 {
		// Advance regardless of totalAdded: a page can be entirely orphans
		// (addedThisPage==0) yet still genuinely reflect nodeURL's real
		// height — fetchMissingAncestors resolves those by hash separately,
		// and re-requesting the same already-seen range forever would only
		// reproduce the exact non-convergence this cursor exists to avoid.
		dag.advancePeerSyncHeight(nodeURL, highestSeen)
	}
	if totalAdded > 0 {
		var tipCount int
		func() {
			dag.mu.RLock()
			defer dag.mu.RUnlock()
			tipCount = len(dag.tips)
		}()
		deferredNote := ""
		if len(deferredHashes) > 0 {
			// Deliberately distinct wording from "unmerged": these have not yet
			// reset the clean-sync streak — whether they do is decided below,
			// once they have had their chance to resolve.
			deferredNote = fmt.Sprintf(" | %d deferred behind in-flight parents", len(deferredHashes))
		}
		fmt.Printf("[HTTP-SYNC] ✓ Added %d new blocks from %s | DAG tips: %d | height %d%s\n", totalAdded, nodeURL, tipCount, dag.Height(), deferredNote)
	}

	// Resolve any orphans (this cycle's or earlier ones) by fetching their
	// specific missing-parent hash directly — see fetchMissingAncestors for
	// why the height-windowed pagination above can't reach them once the
	// gap exceeds syncOverlap.
	//
	// Deliberately BEFORE the clean-streak decision below: this call is what
	// actually closes a page-boundary gap, so a deferral must be given its
	// chance to resolve before it is judged. Running it afterwards, as this
	// function used to, would count every page-boundary orphan as unresolved
	// on the very cycle that was about to fix it.
	dag.fetchMissingAncestors(nodeURL)
	// FIX (P0, 2026-07-25 — root cause of "nothing merges", found after the
	// secondaries forked below their own finality floor and could not be
	// healed by anything short of a full snapshot resync):
	//
	// The IsWithinOrphanGrace exemption above (see its own FIX comment) stops
	// a block DEFERRED behind an in-flight parent from resetting the streak,
	// so an ordinary restart backlog can reach the threshold and resume
	// producing. Its stated safety argument was: "a genuinely diverged peer
	// serves blocks whose parents this node will never receive; those parents
	// age past the grace within one window and every subsequent cycle resets
	// the streak again."
	//
	// That argument does not hold on a live chain. The peer keeps producing,
	// so every cycle brings BRAND NEW blocks whose parents are, by
	// construction, always younger than the grace window — they are deferred,
	// never refused, no matter how permanently forked this node is. The streak
	// therefore climbed to the threshold on a node that had merged literally
	// nothing (confirmed live: foreign_attach count 0 on both secondaries,
	// while ~1000 blocks/cycle arrived and every single one orphaned).
	// hasCaughtUpWithAllPeers then reported "caught up", ProduceBlock started
	// producing on this node's OWN branch, and those self-produced blocks were
	// finalized locally — putting the real common ancestor below this node's
	// own finality floor, where isFinalityViolation rejects every one of the
	// peer's blocks and lowerDeepScanFloor is not allowed to search. That is
	// an unrecoverable fork: the node can then only ever be fixed by replacing
	// its whole state from a snapshot, which is exactly the resync loop that
	// ran all day.
	//
	// 9d1fe80 tried to close this with a TIME-based heuristic
	// (deferralsAreNotResolving: "deferred something, merged nothing, and
	// nothing has merged anywhere for longer than the grace"). That still had
	// the hole that matters: its `totalAdded > 0` early-out meant a node which
	// merged a single old gap-fill block while orphaning the peer's entire
	// current chain was still scored as a clean cycle. On a live chain that is
	// not a corner case — fetchMissingAncestors succeeds at *something* most
	// cycles — so a forked node kept climbing to the threshold anyway.
	//
	// The check below is the direct one, and needs no timer and no heuristic:
	// a deferral is benign if and only if the block IS IN THE DAG by the end of
	// the cycle. fetchMissingAncestors has already run, so a page-boundary
	// orphan — the case the exemption exists for, where the parent was simply
	// one page further on — is merged by now and counts as clean, leaving a
	// restart backlog exactly as fast as before. A block deferred because its
	// parent lives on a branch this node will never receive is still missing,
	// counts as unmerged, and holds the streak at 0 on the very first cycle
	// rather than after a grace window that never expires.
	unresolvedDeferrals := dag.reconcileDeferrals(nodeURL, deferredHashes)
	// Ein Zyklus, der am Zeitbudget endete, hat seine Seiten nicht zu Ende
	// gelesen. Was dabei aufgeschoben blieb, ist deshalb kein Beleg fuer eine
	// Abspaltung, sondern schlicht noch nicht an der Reihe: der Elternblock
	// steht mit hoher Wahrscheinlichkeit auf einer Seite, die dieser Aufruf
	// gar nicht mehr geholt hat. Wuerde das als Ruecksetzung zaehlen, braeche
	// genau der Abbruch den Streak, den das Budget retten soll -- und ein
	// Knoten unter Last erreichte das Tor nie.
	if budgetAbgelaufen && unresolvedDeferrals > 0 {
		fmt.Printf("[HTTP-SYNC] ⏱ %s: %d aufgeschobene(r) Block/Bloecke beim Budgetende noch offen — nicht als Ruecksetzung gewertet, der naechste Zyklus liest weiter%c",
			nodeURL, unresolvedDeferrals, 10)
		unresolvedDeferrals = 0
	}
	if unresolvedDeferrals > 0 {
		fmt.Printf("[HTTP-SYNC] ⚠ %s: %d deferred block(s) have now gone unresolved for longer than %s — treating as NOT caught up (a fork looks exactly like this; see doSyncOnce's own comment)\n",
			nodeURL, unresolvedDeferrals, proposerBreakerOrphanGrace)
	}
	// A shrinking unresolved set is a backlog, not a fork — see
	// backlog_vs_fork.go for the trap this opens, and note that it is OFF
	// unless an operator switched it on. sawUnmergedBlocks is deliberately NOT
	// covered: that flag means a block failed for a reason other than a parent
	// still in flight (bad signature, unauthorized proposer, finality
	// violation, far-ahead fork), where an immediate reset is correct.
	backlog := !sawUnmergedBlocks &&
		dag.isShrinkingBacklogFor(nodeURL, unresolvedDeferrals)
	// Which of the two causes is resetting the streak — inferred from logs
	// three times and guessed wrong twice; see sync_streak_stats.go.
	noteStreakOutcome(sawUnmergedBlocks, unresolvedDeferrals, backlog, agedOrphans)
	if (sawUnmergedBlocks || unresolvedDeferrals > 0) && !backlog {
		dag.resetCleanSyncStreak(nodeURL)
	} else {
		dag.recordCleanSyncCycle(nodeURL)
	}
	return true
}

// validatorSyncInterval: re-sync the validator list from each peer this often.
// Ensures a validator that registered with any peer propagates to all nodes
// within this window, with zero manual configuration.
// validatorSyncInterval: how many HTTP-sync ticks between full validator-list
// refreshes from each peer. Base tick is 1s → 50 ticks ≈ 50s.
const validatorSyncInterval = 50

func (dag *BlockDAG) syncWithNode(nodeURL string) {
	// Fetch validator list immediately on first connect — this is the moment
	// a new peer (e.g. a VPS with its own validator registrations) becomes
	// known to us, and we want to accept their blocks from the first sync tick.
	dag.syncValidatorsFromPeer(nodeURL)

	// Try immediately on first call — no initial delay. doSyncOnce itself
	// pages through full history starting from whatever we already have
	// locally, so this one call already performs the initial catch-up.
	// 1s base: matches BLOCK_TIME so a peer's block arrives at our tips
	// within one tick and can be included as a parent in the next
	// ProduceBlock, enabling genuine multi-parent GHOSTDAG merges.
	// (Old value was 6s — blocks arrived 6 ticks late, no merges.)
	stand := &syncTaktStand{backoff: 1 * time.Second}
	if dag.doSyncOnce(nodeURL) {
		dag.state.peerMerken(nodeURL, time.Now()) // peer_vorrat.go
	}
	ticker := time.NewTicker(stand.backoff)
	defer ticker.Stop()
	// aufgeben: endet der Abgleich (syncPeerAufgebenNach), gibt er seinen
	// Platz frei. Ueber einen eigenen Kanal, damit der Takt selbst nur
	// SafeCall bleibt (takt_abgesichert_test.go).
	aufgeben := make(chan struct{})
	beendet := false
	for {
		select {
		case <-aufgeben:
			return
		case <-ticker.C:
			// Je Takt abgesichert: eine Panik (etwa eine unerwartete Antwort
			// dieses Peers) beendete sonst den Abgleich mit ihm fuer immer.
			SafeCall("syncWithNode", func() {
				if beendet {
					return
				}
				if stand.fehlFolge >= syncPeerAufgebenNach && !dag.isTrustedSyncSource(nodeURL) {
					fmt.Printf("[PEERS] Abgleich mit %s nach %d gescheiterten Takten beendet (Platz frei)\n", nodeURL, stand.fehlFolge)
					beendet = true
					close(aufgeben)
					return
				}
				stand.runde(
					func() { dag.syncValidatorsFromPeer(nodeURL) },
					func() bool {
						ok := dag.doSyncOnce(nodeURL)
						if ok {
							dag.state.peerMerken(nodeURL, time.Now()) // peer_vorrat.go
						}
						return ok
					},
					ticker.Reset,
				)
			})
		}
	} // end for
} // end syncWithNode

// bekanntOderUnterFinalitaet: liegt der Peer-Block schon vor, oder liegt er
// unter dem eigenen finalisierten Checkpoint? Unter dag.mu (lesend), mit
// defer: isFinalityViolation laeuft auf einem Block eines Peers, und eine
// Panik darin liess die Lesesperre sonst liegen -- jeder spaetere
// dag.mu.Lock() und danach jeder Leser stuende, der Knoten auch
// (Pruefung #337, NIEDRIG). Vorher fing das recover der Sync-Goroutine die
// Panik, die Sperre blieb trotzdem.
func (dag *BlockDAG) bekanntOderUnterFinalitaet(block *Block) (exists, violatesFinality bool) {
	dag.mu.RLock()
	defer dag.mu.RUnlock()
	_, exists = dag.blocks[block.Hash]
	return exists, !exists && dag.isFinalityViolation(block)
}

// syncTaktStand: Zaehler und Wartezeit des Abgleichs mit EINEM Peer.
type syncTaktStand struct {
	backoff time.Duration
	ticks   int
	// fehlFolge: Takte ohne gelungenen Abgleich in Folge.
	fehlFolge int
}

// syncPeerAufgebenNach: so viele gescheiterte Takte in Folge (mit 30 s
// Abstand gut zehn Minuten), dann endet der Abgleich mit einem Peer, der
// kein Seed ist, und gibt seinen Platz in maxSyncPeers frei (Pruefung der
// gemerkten Peers, MITTEL: vorher endete syncWithNode nie, wechselnde URLs
// belegten so alle Plaetze). Kommt der Peer wieder, meldet er sich neu an
// oder kommt ueber Leitung bzw. Vorrat zurueck.
const syncPeerAufgebenNach = 20

// runde: ein Takt des Abgleichs. Scheitert er -- auch durch eine Panik, die
// ein Peer mit einer unerwarteten Antwort ausloesen kann --, verdoppelt sich
// die Wartezeit bis 30 s. Sonst bliebe ein Peer, der jede Antwort zur Panik
// macht, bei einem Abruf je Sekunde, ohne Ende (Pruefung #337). Die Panik
// selbst faengt der Aufrufer (SafeCall); das defer hier laeuft beim Abwickeln
// vorher.
func (st *syncTaktStand) runde(validatoren func(), abgleich func() bool, neuerTakt func(time.Duration)) {
	gelungen := false
	defer func() {
		if gelungen {
			st.fehlFolge = 0
			if st.backoff > 1*time.Second {
				st.backoff = 1 * time.Second
				neuerTakt(st.backoff)
			}
			return
		}
		st.fehlFolge++
		st.backoff *= 2
		if st.backoff > 30*time.Second {
			st.backoff = 30 * time.Second
		}
		neuerTakt(st.backoff)
	}()
	st.ticks++
	if st.ticks%validatorSyncInterval == 0 {
		validatoren()
	}
	gelungen = abgleich()
}

// ─── PEER DISCOVERY ──────────────────────────────────────────────────────────

// StartPeerDiscovery handles automatic peer registration and discovery.
//
// Environment variables:
//
//	SELF_URL          — this node's own public URL (required for registration)
//	PRIMARY_NODE_URL  — primary node to register with (omit on the primary itself).
//	                     Daily pool distribution (UBI/validator/LP/escrow, see
//	                     main.go) is gated separately by DISTRIBUTION_ENABLED,
//	                     NOT by this variable — a node missing PRIMARY_NODE_URL
//	                     used to silently self-identify as the distribution
//	                     authority, which is exactly the duplicate-distribution
//	                     failure class this whole mechanism exists to prevent.
//	                     All nodes distribute by default; set DISTRIBUTION_ENABLED=false
//	                     to opt a specific node out (cross-node dedup prevents double-credit).
//	PRIMARY_NODE_URLS — OPTIONAL comma-separated list of ADDITIONAL seed nodes
//	                     to register/discover peers through, alongside
//	                     PRIMARY_NODE_URL. Purely a bootstrap-resilience
//	                     mechanism (scale audit): with only a single
//	                     PRIMARY_NODE_URL, that one node being temporarily
//	                     unreachable (deploy, restart, outage) stops a new
//	                     node from ever discovering the rest of the network
//	                     or registering as a validator, and stops every
//	                     already-connected node from learning about NEW
//	                     peers/validators until it comes back — a real
//	                     single point of failure at a 100-node target where
//	                     "exactly one fixed bootstrap node" doesn't hold up
//	                     the way it might at 2-3 nodes. Has NO effect on
//	                     DISTRIBUTION_ENABLED/distribution-authority
//	                     semantics, which remain governed solely by
//	                     PRIMARY_NODE_URL + DISTRIBUTION_ENABLED as before —
//	                     this only widens which nodes can be used to learn
//	                     the peer/validator list from.
//	PEER_NODES        — comma-separated static peer list (optional fallback)
//
// Flow for secondary nodes (VPS/self-hosted):
//  1. POST /api/peers/register to EVERY configured seed (PRIMARY_NODE_URL
//     plus PRIMARY_NODE_URLS) with our own URL, merging whichever respond
//  2. Receive current peer list, start syncing each peer
//  3. Every 30s: repeat against all configured seeds to heartbeat + discover new peers
//
// Flow for the primary node (IS_PRIMARY_NODE=true):
//   - Accepts registrations, serves peer list — no outbound registration needed
//
// NormalizeNodeURL prepends "https://" to rawURL if it has no http(s) scheme.
// Hosting providers' "public domain" variables are often bare hostnames with
// no scheme; SELF_URL/
// PRIMARY_NODE_URL set from those would otherwise fail isAllowedPeerURL's
// "must be public HTTPS" check and silently break peer registration.
func NormalizeNodeURL(rawURL string) string {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return rawURL
	}
	if strings.HasPrefix(rawURL, "http://") || strings.HasPrefix(rawURL, "https://") {
		return rawURL
	}
	return "https://" + rawURL
}

// seedURLs returns the deduplicated, normalized list of nodes to register
// and discover peers through: PRIMARY_NODE_URL plus any extra entries from
// PRIMARY_NODE_URLS (see StartPeerDiscovery's comment for why having more
// than one matters at scale). selfURL is excluded so a node never tries to
// register with itself.
// defaultPublicSeed is the well-known public Aequitas network entry point.
// Setup simplification (scale audit): a brand-new operator joining the
// existing public network should not have to look up or be handed a
// PRIMARY_NODE_URL before their node can do anything — that is exactly the
// kind of extra required variable this audit pass set out to eliminate. If
// the operator hasn't configured anything, default to this. PRIMARY_NODE_URL
// / PRIMARY_NODE_URLS remain available to override or extend it (e.g. a
// private/test deployment that must never reach the public network sets
// PRIMARY_NODE_URL to its own seed instead). Safe even for the official
// primary itself: seedURLs always excludes selfURL, so a node whose own
// SELF_URL happens to equal this default simply filters it out below.
const defaultPublicSeed = "https://aequitas.digital"

// defaultPublicSeeds is the built-in seed list used when neither
// PRIMARY_NODE_URL nor PRIMARY_NODE_URLS is set.
//
// MIGRATION (Railway decommissioned, 2026-08-14): this used to be the single
// defaultPublicSeed constant above. Railway hosted what that domain pointed
// at, and with Railway gone a zero-config node's only built-in HTTP entry
// point stopped being the chain — while the P2P bootstrap default had gone
// stale at the same time for the same reason (see defaultBootstrapNodes,
// p2p.go). A newcomer could reach the network by neither transport. Confirmed
// live 2026-08-14: both surviving validators reported "peers":null.
//
// ORDER MATTERS, AND THE VALIDATOR IPs COME FIRST. The obvious arrangement —
// canonical domain first, IPs as fallback — was tried and is wrong here. A
// hostname only says who ANSWERS, never which chain they answer FOR. Measured
// the same day: aequitas.digital resolved to a host serving a node at height
// 96 with 0 humans and no peers, while the real chain was past 3.74 million.
// A newcomer taking that as its first seed would have bootstrapped from an
// empty chain and then had to be rebuilt.
//
// The validator IPs are addresses this project controls and can verify. The
// domain stays in the list — it is the intended long-term entry point and
// costs only one extra attempt when it is right — but it is consulted AFTER
// the addresses that are known to carry the real chain, so a
// misconfigured, expired, or hijacked DNS record cannot silently seed a new
// node from the wrong chain.
//
// The IPs are plain http:// on purpose: isAllowedPeerURL (this file)
// deliberately permits http for LITERAL public IPs and requires https only
// for HOSTNAMES, because that requirement exists to stop DNS rebinding, which
// an IP literal is not subject to.
//
// NOTE for the bootstrap validators themselves: these entries are aliases for
// those very nodes, and seedURLs can only filter out an exact selfURL match —
// it cannot know that "https://aequitas.digital" and "http://173.249.37.118:8080"
// are the same machine. Contabo1 and Contabo2 must therefore set
// PRIMARY_NODE_URLS explicitly (pointing at each other), which bypasses this
// default list entirely. See docs/MIGRATION_RAILWAY_TO_CONTABO.md.
//
// CONTABO1 (173.249.37.118) IST RAUS, seit dem 24.09.2026: das Abo lief aus
// und wird nicht verlaengert. Eine gekuendigte Adresse vergibt der Anbieter
// irgendwann neu -- wer dann dort auf :8080 antwortet, waere fuer jeden
// frischen Knoten ein "vertrauenswuerdiger" Seed. Genau das, was die
// Reihenfolge oben fuer DNS verhindern soll, darf eine abgelaufene IP nicht
// durch die Hintertuer wieder einfuehren.
//
// Der neue C1 (netcup, 188.172.229.121) steht seit dem 26.09.2026 an erster
// Stelle: er ist der Primary, und aequitas.digital zeigt auf ihn.
//
// CONTABO2 (194.163.188.71) IST RAUS, seit dem 03.10.2026; am 21.10.2026
// meldete die IP einen fremden Host-Schluessel -- sie ist neu vergeben. Aus
// demselben Grund wie oben steht sie hier nicht mehr.
var defaultPublicSeeds = []string{
	"http://188.172.229.121:8080", // neuer C1 (netcup) — Primary seit 26.09.2026
	defaultPublicSeed,             // canonical domain, consulted last (see above)
}

// keineSeeds: PRIMARY_NODE_URLS=keine (oder "none") heisst ausdruecklich
// "dieser Knoten hat keine Seeds -- er ist der einzige Validator" (seit
// 24.09.2026 der Fall fuer Contabo2). Ohne diesen Wert faellt ein leerer
// Eintrag auf defaultPublicSeeds zurueck, und ein einzelner Validator
// befragte dann tote oder fremde Adressen als Seed: /api/wache stuende auf
// 503 ("Seed antwortet nicht"), und die Selbstheilung verglich gegen eine
// Adresse, die jemand anderem gehoeren kann.
//
// Nur fuer den Knoten, der die Kette traegt. Ein FRISCHER Knoten ohne Seeds
// produziert ab Genesis eine eigene Kette (siehe StartPeerDiscovery) -- das
// ist hier gewollt nur, wenn er die Kette ist.
// KeineSeeds ist keineSeeds fuer main.go (Verteilungs-Tor).
func KeineSeeds() bool { return keineSeeds() }

func keineSeeds() bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv("PRIMARY_NODE_URLS")))
	return v == "keine" || v == "none"
}

func seedURLs(selfURL string) []string {
	if keineSeeds() {
		return nil
	}
	seen := map[string]bool{selfURL: true}
	var out []string
	add := func(raw string) {
		u := strings.TrimRight(NormalizeNodeURL(raw), "/")
		if u == "" || seen[u] {
			return
		}
		seen[u] = true
		out = append(out, u)
	}
	add(os.Getenv("PRIMARY_NODE_URL"))
	for _, raw := range strings.Split(os.Getenv("PRIMARY_NODE_URLS"), ",") {
		add(raw)
	}
	if len(out) == 0 {
		for _, s := range defaultPublicSeeds {
			add(s)
		}
	}
	return out
}

// PrimarySeedURL returns the single best URL to compare against for
// divergence self-checks: the same PRIMARY_NODE_URL/PRIMARY_NODE_URLS/
// defaultPublicSeed resolution order seedURLs uses for peer discovery, so a
// zero-config node (no PRIMARY_NODE_URL set) still gets a real primary to
// compare against instead of the empty string. Exported for main.go, which
// hands this straight to StartDivergenceAutoHeal.
func PrimarySeedURL(selfURL string) string {
	urls := seedURLs(selfURL)
	if len(urls) == 0 {
		return ""
	}
	return urls[0]
}

// isTrustedSyncSource reports whether nodeURL is one of this node's
// operator-configured seed/static-peer URLs (see the trustedSeeds field doc
// on BlockDAG for why this, and not activeSyncPeers, is the right trust
// anchor for block.FromSync).
func (dag *BlockDAG) isTrustedSyncSource(nodeURL string) bool {
	dag.syncPeerMu.Lock()
	defer dag.syncPeerMu.Unlock()
	return dag.trustedSeeds[nodeURL]
}

// PeerSyncDiagnostics is a read-only snapshot of one currently-registered
// peer's sync state, for operator visibility (/api/health/combined) into
// internals that were previously only ever visible as scattered log lines —
// see SyncDiagnostics' own comment for why this exists.
type PeerSyncDiagnostics struct {
	PeerURL               string `json:"peer_url"`
	PeerSyncHeight        int64  `json:"peer_sync_height"`
	CleanSyncStreak       int    `json:"clean_sync_streak"`
	DeepScanResumeHeight  int64  `json:"deep_scan_resume_height"`
	DeepScanFloorOverride int64  `json:"deep_scan_floor_override"`
}

// SyncDiagnostics returns a snapshot of every currently-registered peer's
// sync state.
//
// FIX (P0, 2026-07-10): while investigating the Primary/Contabo1
// permanent-partial-merge incident, bootHeight/BootHeightCheckpointBacked/
// finalized_height/deepScanFloorOverride/deepScanResumeHeight — the exact
// values needed to tell "haven't searched far back enough yet" apart from
// "permanently walled off by hard finality" apart from "already fully
// converged" — turned out to be visible NOWHERE except grep-ing raw process
// logs (no API endpoint exposed any of them). That forced every diagnosis to
// go through a slow log-paste-and-guess cycle instead of one API call.
// Exposed via /api/health/combined's new sync_diagnostics field alongside
// this method's sibling values (BootHeight/BootHeightCheckpointBacked,
// dag.state.GetFinalizedCheckpoint(), finalityHeightSlack).
func (dag *BlockDAG) SyncDiagnostics() []PeerSyncDiagnostics {
	dag.syncPeerMu.Lock()
	peers := make([]string, 0, len(dag.activeSyncPeers))
	for p := range dag.activeSyncPeers {
		peers = append(peers, p)
	}
	dag.syncPeerMu.Unlock()
	sort.Strings(peers) // deterministic order for a human reading the JSON

	result := make([]PeerSyncDiagnostics, 0, len(peers))
	for _, p := range peers {
		dag.syncPeerMu.Lock()
		syncHeight := dag.peerSyncHeight[p]
		streak := dag.cleanSyncStreak[p]
		dag.syncPeerMu.Unlock()

		dag.lastDeepScanAtMu.Lock()
		resumeHeight := dag.deepScanResumeHeight[p]
		floorOverride := dag.deepScanFloorOverride[p]
		dag.lastDeepScanAtMu.Unlock()

		result = append(result, PeerSyncDiagnostics{
			PeerURL:               p,
			PeerSyncHeight:        syncHeight,
			CleanSyncStreak:       streak,
			DeepScanResumeHeight:  resumeHeight,
			DeepScanFloorOverride: floorOverride,
		})
	}
	return result
}

// trustedSeedsSetzen liest PEER_NODES und PRIMARY_NODE_URL(S) und setzt
// daraus den Vertrauensanker fuer FromSync (trustedSeeds) -- vollstaendig
// ersetzend. Aus StartPeerDiscovery herausgeloest, damit
// vier_knoten_realdb_test.go genau diesen Weg nimmt, ohne die endlosen
// Sync-Goroutinen von StartPeerDiscovery zu starten. selfURL ist schon
// normalisiert.
func (dag *BlockDAG) trustedSeedsSetzen(selfURL string) (staticP, seeds []string) {
	staticP = staticPeers(selfURL)
	seeds = seedURLs(selfURL)
	dag.syncPeerMu.Lock()
	dag.trustedSeeds = make(map[string]bool, len(staticP)+len(seeds))
	for _, p := range staticP {
		dag.trustedSeeds[p] = true
	}
	for _, s := range seeds {
		dag.trustedSeeds[s] = true
	}
	dag.syncPeerMu.Unlock()
	return staticP, seeds
}

func (dag *BlockDAG) StartPeerDiscovery(selfURL string) {
	selfURL = strings.TrimRight(NormalizeNodeURL(selfURL), "/")

	fmt.Println("── Starting Peer Discovery ──────────────")
	// OHNE SELF_URL: nur ziehen, nicht anmelden.
	//
	// PROBE VOM 12.09.2026 (leerer Knoten auf einem Runner hinter NAT, drei
	// Umgebungsvariablen): diese Funktion kehrte hier zurueck, also gab es
	// keine Seeds, keinen Sync-Zyklus -- und damit auch kein Sync-Tor. Der
	// Knoten produzierte ab Sekunde eins Block #1, #2, #3 ... auf einer
	// eigenen Kette ab Genesis, schob sie per P2P an beide Validatoren und
	// hatte nach 20 Minuten 1.200 eigene Bloecke bei "Hoehe 1.048" -- die
	// Anzeige sah aus wie Fortschritt. Das ist der Fork-Flood-Vorfall vom
	// 02.07.2026, diesmal aus der eigenen Anleitung heraus.
	//
	// Ziehen braucht keine eigene Adresse; nur die Anmeldung beim Seed (die
	// dem Netz sagt, wo DIESER Knoten erreichbar ist). Ein Knoten hinter
	// einem Router holt sich so die Kette und folgt ihr -- Validator wird er
	// erst mit SELF_URL, und das sagt das Log ihm.
	nurZiehen := selfURL == ""
	if nurZiehen {
		fmt.Println("[PEERS] SELF_URL not set — Bloecke werden von den Seeds gezogen, aber dieser Knoten meldet sich nirgends an (Beobachter, kein Validator). SELF_URL setzen, um mitzuproduzieren.")
	} else {
		fmt.Printf("[PEERS] Self: %s\n", selfURL)
	}

	// Seed from explicit PEER_NODES (backwards compat + manual override)
	// Populate the FromSync trust anchor before starting any sync goroutine
	// below that could read it (dag.startSyncForPeer / registerAndDiscover
	// spawn the goroutines that eventually call isTrustedSyncSource).
	staticP, seeds := dag.trustedSeedsSetzen(selfURL)

	for _, peer := range staticP {
		GlobalPeerRegistry.Register(peer)
		dag.startSyncForPeer(peer)
		fmt.Printf("[PEERS] Static peer: %s\n", peer)
	}

	// Gemerkte Peers (peer_vorrat.go): ohne sie faende ein Neustart ohne
	// erreichbaren Seed niemanden. Nie als trustedSeeds.
	dag.gemerktePeersZiehen(selfURL)

	if len(seeds) > 0 {
		for _, seed := range seeds {
			fmt.Printf("[PEERS] Seed: %s\n", seed)
			if nurZiehen {
				dag.startSyncForPeer(seed)
				continue
			}
			ok := dag.registerAndDiscover(selfURL, seed)
			// A seed never includes itself in its own peer list (/api/peers
			// only contains registered secondary nodes). Start syncing from
			// it directly so this node always receives that seed's blocks,
			// even if every OTHER peer it discovers is unreachable.
			dag.startSyncForPeer(seed)
			// FIX (durable fix, 2026-07-09): a failed registration (rate
			// limit, transient network error) used to be a one-shot,
			// permanent failure for this node's whole uptime — this node's
			// OWN block-fetching from the seed still worked via
			// startSyncForPeer above, but the seed never learned THIS
			// node's URL (so it couldn't push blocks back), and any OTHER
			// peer only the seed knew about was never discovered either.
			// Confirmed live: a registration that hit the seed's per-IP
			// rate limit during a burst of restarts left the node in
			// exactly that state for its entire remaining uptime, with no
			// automatic recovery short of a manual restart. Retry in the
			// background with backoff instead of accepting the first
			// failure as final.
			if !ok {
				seedCopy := seed
				SafeGoroutine("registerAndDiscover-retry-"+seedCopy, func() {
					backoff := 10 * time.Second
					for attempt := 1; attempt <= 8; attempt++ {
						time.Sleep(backoff)
						fmt.Printf("[PEERS] Retrying registration with %s (attempt %d)...\n", seedCopy, attempt+1)
						if dag.registerAndDiscover(selfURL, seedCopy) {
							fmt.Printf("[PEERS] ✓ Registration with %s succeeded on retry attempt %d.\n", seedCopy, attempt)
							return
						}
						backoff *= 2
						if backoff > 5*time.Minute {
							backoff = 5 * time.Minute
						}
					}
					fmt.Printf("[PEERS] ✗ Giving up retrying registration with %s after repeated failures — this node's own block-fetching from it still works, but it won't learn peers only %s knows about until the next restart.\n", seedCopy, seedCopy)
				})
			}
		}
		// Initial-sync gate: fetch each seed's current height so ProduceBlock
		// can defer production until we've caught up. This prevents the
		// "diverged chain on restart" bug: without this gate, a restarting node
		// produces on its own DB state before the sync loop has pulled in the
		// seed's newer blocks, creating a fork that requires RESYNC to fix.
		// Uses the highest reported height across all seeds as the target.
		//
		// FIX (P0, 2026-07-10 — root cause of Contabo1 forking almost
		// immediately after every RESYNC_FROM_SNAPSHOT boot, twice in a row):
		// this call used to fire exactly ONCE, in the same instant as peer
		// discovery starts — which is also essentially the same instant
		// RESYNC_FROM_SNAPSHOT just seeded dag.height near bootHeight from the
		// snapshot. Confirmed live: the one-shot query caught the seed barely
		// one block past the checkpoint it had JUST supplied, so target ended
		// up only marginally ahead of this node's own already-near-bootHeight
		// dag.height — satisfying dag.height >= target-10 (block.go's
		// ProduceBlock gate) and clearing the gate within seconds, while the
		// REST of boot (P2P setup, primary registration hitting a 429 rate
		// limit and retrying with backoff — all real wall-clock time the real
		// network keeps producing through) was still ahead. Production then
		// resumed on a node that was, in reality, dozens of blocks behind the
		// live tip, exactly reproducing the fork this gate exists to prevent.
		// Re-querying on a short ticker instead of once keeps target tracking
		// the seed's ACTUAL current height throughout the whole boot sequence,
		// not just the instant peer discovery began; fetchAndSetSyncTarget's
		// own "maxHeight <= dag.Height()" check already makes each call a
		// cheap no-op once genuinely caught up.
		//
		// FIX (found on self-review before this ever shipped): the first
		// version of this loop stopped as soon as syncTargetHeight read 0 —
		// but 0 is ALSO the value it starts at before the very first call
		// ever runs, and is exactly what the first call sets it to when the
		// gate fails to engage at all (maxHeight <= dag.Height(), the precise
		// failure mode this fix exists to close: the seed's height, queried
		// in the same instant as the snapshot, isn't meaningfully ahead of
		// this node's already-near-bootHeight dag.Height() yet). That reading
		// would have made the loop exit after its very first tick without
		// ever re-querying — silently reproducing the exact bug this commit
		// fixes. There is no cheap way to distinguish "genuinely caught up"
		// from "gate never engaged" from syncTargetHeight alone, so just keep
		// polling unconditionally for the whole bounded window instead —
		// each call is a couple of small HTTP GETs, negligible cost for the
		// duration below.
		dag.syncPeerMu.Lock()
		dag.syncGateSeeds = append([]string(nil), seeds...)
		dag.syncPeerMu.Unlock()
		dag.armInitialSyncGate(false)
	} else {
		fmt.Println("[PEERS] No PRIMARY_NODE_URL/PRIMARY_NODE_URLS configured — accepting registrations from peers")
	}

	SafeGoroutine("registerAndDiscover-ticker", func() {
		ticker := time.NewTicker(30 * time.Second)
		for range ticker.C {
			// FIX (P0-3, beta-launch audit 2026-07-05): recover per-tick, not
			// just once for the whole goroutine — see safeCall's comment.
			SafeCall("registerAndDiscover-tick", func() {
				// Re-resolve every tick, not just at startup: seedURLs only
				// every depends on env vars (cheap), and re-reading means an
				// operator can add PRIMARY_NODE_URLS to an already-running node
				// (e.g. to recover from a single seed going down) without a
				// restart.
				for _, seed := range seedURLs(selfURL) {
					dag.registerAndDiscover(selfURL, seed)
				}
				dag.healSyntheticCheckpoints()
			})
		}
	})
}

// healSyntheticCheckpoints actively tries to replace every synthetic-
// checkpoint stub this node currently trusts with the real block, by
// batch-fetching their hashes from every active sync peer (scale audit /
// "no fake blocks" fix). Without this, AddPeerBlock's new stub-healing
// support (block.go) only fires passively — i.e. only if a real block
// happens to arrive unprompted via gossip or a forward-sync page that
// happens to cover it — which could mean a node stays stuck trusting a
// placeholder indefinitely even once a peer with the real history is
// available. Cheap to call every tick: SyntheticCheckpointHashes itself
// short-circuits via the atomic counter when there's nothing to heal, which
// is the overwhelmingly common case.
func (dag *BlockDAG) healSyntheticCheckpoints() {
	hashes := dag.SyntheticCheckpointHashes()
	if len(hashes) == 0 {
		return
	}
	dag.syncPeerMu.Lock()
	peers := make([]string, 0, len(dag.activeSyncPeers))
	for p := range dag.activeSyncPeers {
		peers = append(peers, p)
	}
	dag.syncPeerMu.Unlock()
	healed := 0
	for _, peerURL := range peers {
		for i := 0; i < len(hashes); i += maxBlocksByHashPerRequest {
			chunk := hashes[i:min(i+maxBlocksByHashPerRequest, len(hashes))]
			blocks, _, err := dag.fetchBlocksByHashes(peerURL, chunk)
			if err != nil || len(blocks) == 0 {
				continue
			}
			isTrusted := dag.isTrustedSyncSource(peerURL)
			for _, b := range blocks {
				// SECURITY (P0, launch audit 2026-07-03): see isTrustedSyncSource.
				b.FromSync = isTrusted
				// FIX (durable fix, 2026-07-04): healing a synthetic checkpoint
				// is also a deliberate, self-initiated fetch — see
				// SelfFetched's own comment (block.go).
				b.SelfFetched = true
				if dag.AddPeerBlock(b) {
					healed++
				}
			}
		}
	}
	if healed > 0 {
		fmt.Printf("[BLOCK] ✓ Healed %d synthetic-checkpoint stub(s) with real data from peers (%d still active)\n", healed, dag.SyntheticCheckpointCount())
	}
}

// registerAndDiscover POSTs our URL and signing address to the primary's
// /api/peers/register. The primary adds our signing address to its authorized
// validator set so our blocks are accepted without any manual configuration.
// We receive the peer list and the current authorized validator addresses back.
// fetchAndSignPeerChallenge implements the same manual flow the node
// operator UI already documents (GET a challenge, sign it, send the
// signature back) automatically: fetches a fresh challenge for signerAddr
// from primaryURL and signs it with signingKey using the personal_sign /
// "Ethereum Signed Message" scheme VerifyPeerChallenge expects (see
// block.go). Returns "" (not an error) on any failure — signing is a
// best-effort upgrade over PEER_SECRET, not a hard requirement, since a
// node with PEER_SECRET configured should keep working exactly as before
// even if the challenge round-trip fails for some transient reason.
//
// NUR ECHTE CHALLENGES (05.10.2026). Bis dahin unterschrieb der Knoten
// JEDEN Text, den der Seed als "challenge" zurueckgab, mit seinem
// Blocksignierschluessel -- als personal_sign, also genau in der Form, in der
// die Kette Zustimmungen prueft. Ein boesartiger oder uebernommener Seed (oder
// wer eine http-Seed-URL mitliest) bekam damit beliebige Saetze von diesem
// Schluessel unterschrieben, etwa "Aequitas: validator key linked to human
// <seine Wallet>" (/api/register-validator-key) -- und bei Betreibern, deren
// Wallet derselbe Schluessel ist, auch jeden Auftrag dieser Wallet.
// IssuePeerChallenge gibt immer einen sha256-Hash in Hex aus (64 Zeichen);
// nur so etwas wird unterschrieben. Kein Satz, den die Kette als Zustimmung
// liest, hat diese Form.
func fetchAndSignPeerChallenge(primaryURL, signerAddr string, signingKey *ecdsa.PrivateKey) string {
	if signingKey == nil || signerAddr == "" {
		return ""
	}
	resp, err := httpSyncClient.Get(primaryURL + "/api/peers/challenge?address=" + signerAddr)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ""
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
	var result struct {
		Challenge string `json:"challenge"`
	}
	if err := json.Unmarshal(body, &result); err != nil || !echteChallenge(result.Challenge) {
		return ""
	}
	msg := fmt.Sprintf("\x19Ethereum Signed Message:\n%d%s", len(result.Challenge), result.Challenge)
	hash := crypto.Keccak256Hash([]byte(msg))
	sig, err := crypto.Sign(hash.Bytes(), signingKey)
	if err != nil {
		return ""
	}
	return "0x" + hex.EncodeToString(sig)
}

// echteChallenge: die Form, die IssuePeerChallenge erzeugt -- genau 64
// Hex-Ziffern, klein.
func echteChallenge(c string) bool {
	if len(c) != 64 {
		return false
	}
	for i := 0; i < len(c); i++ {
		if !(c[i] >= '0' && c[i] <= '9' || c[i] >= 'a' && c[i] <= 'f') {
			return false
		}
	}
	return true
}

// registerAndDiscover POSTs our URL and signing address to the primary's
// /api/peers/register, automatically proving private-key ownership via a
// signed challenge (see fetchAndSignPeerChallenge) rather than relying on
// PEER_SECRET alone.
//
// FIX (decentralization): this used to send peer_secret but never a
// signature, even though api.go's handlePeerRegister already accepts EITHER
// a matching PEER_SECRET OR a valid challenge-response signature
// (secretOK || sigOK) — the signature path existed only for the
// manual/operator-documented flow, never wired into the automatic one. In
// practice this meant a single shared secret was the ONLY thing that
// determined whether a new node could join: leaking it lets anyone register
// as a peer, and rotating it (e.g. after a leak) breaks every legitimate
// node's auto-join until each one is individually updated. Every node that
// can sign its own blocks (RELAYER_PRIVATE_KEY, required for block
// production anyway) can now prove ownership of its signing address the
// same way the manual flow always could, making PEER_SECRET an optional
// bootstrap fallback instead of the only practical path.
// registerAndDiscover returns whether registration succeeded, so callers can
// retry a transient failure (rate limit, network blip) instead of leaving
// this node permanently stuck — see the retry loop in StartPeerDiscovery.
func (dag *BlockDAG) registerAndDiscover(selfURL, primaryURL string) bool {
	signerAddr := ""
	if dag.signingKey != nil {
		signerAddr = strings.ToLower(crypto.PubkeyToAddress(dag.signingKey.PublicKey).Hex())
	}
	signature := fetchAndSignPeerChallenge(primaryURL, signerAddr, dag.signingKey)

	// Resolve the operator binding signature. Prefer the explicit env var
	// (set manually via /node-binding for cases where the operator wallet
	// is separate from the RELAYER key). Auto-sign when the two coincide:
	// if NODE_OPERATOR_WALLET matches the RELAYER address (same private
	// key), the node can produce the EIP-191 binding proof itself without
	// the operator doing anything out-of-band. This is the common
	// single-key deployment pattern.
	operatorBindingSig := os.Getenv("NODE_OPERATOR_BINDING_SIGNATURE")
	if operatorBindingSig == "" && dag.signingKey != nil && signerAddr != "" {
		nodeWallet := strings.ToLower(strings.TrimSpace(os.Getenv("NODE_OPERATOR_WALLET")))
		if nodeWallet == "" {
			nodeWallet = signerAddr
		}
		if nodeWallet == signerAddr {
			bindingMsg := "Aequitas: authorize validator " + signerAddr
			msg := fmt.Sprintf("\x19Ethereum Signed Message:\n%d%s", len(bindingMsg), bindingMsg)
			hash := crypto.Keccak256Hash([]byte(msg))
			if sig, err := crypto.Sign(hash.Bytes(), dag.signingKey); err == nil {
				operatorBindingSig = "0x" + hex.EncodeToString(sig)
			}
		}
	}

	// mpc_ready was a dead field for its whole existence. handlePeerRegister has
	// always read it into PeerRegistry.mpcReady, and committee selection has
	// always required it — but nothing anywhere ever SENT it, so every node's
	// candidate list contained itself and nobody else. Measured 2026-08-23 on
	// both boxes:
	//
	//   503 "mpc: 1 validators advertise an MPC endpoint, need 2 for a
	//        committee of that size"
	//
	// map[string]any rather than map[string]string because of it: a bool cannot
	// go into the old map, and encoding it as "true" would have arrived as
	// false, which is the same dead field with more steps.
	body, _ := json.Marshal(map[string]any{
		"url":                        selfURL,
		"signing_address":            signerAddr,
		"signature":                  signature,
		"peer_secret":                os.Getenv("PEER_SECRET"),
		"node_operator_wallet":       strings.ToLower(os.Getenv("NODE_OPERATOR_WALLET")),
		"operator_binding_signature": operatorBindingSig,
		"mpc_ready":                  MPCServing(),
	})
	resp, err := httpSyncClient.Post(
		primaryURL+"/api/peers/register", "application/json", bytes.NewReader(body))
	if err != nil {
		fmt.Printf("[PEERS] Could not reach primary %s: %v\n", primaryURL, err)
		return false
	}
	defer resp.Body.Close()
	// FIX: this used to decode the response body unconditionally, regardless
	// of HTTP status. If the primary rejects registration (e.g. 403 because
	// NODE_OPERATOR_WALLET isn't a registered human yet), the body is
	// {"error":"..."} — decoding that into {Peers, Validators} silently
	// yields two empty slices with no error. The node then never learns the
	// primary's proposer address as an authorized validator, so every block
	// from the primary gets rejected by AddPeerBlock's "not an authorized
	// validator" check forever — visible only as "stuck at block 1", with no
	// indication why, since the actual rejection reason (this 403) was never
	// logged on the secondary's side at all.
	bodyBytes, lesErr := antwortLesen(resp.Body, antwortGrenzeStatus)
	if lesErr != nil {
		// Zu gross oder abgebrochen: wie eine abgelehnte Registrierung, der
		// Wiederholungslauf von StartPeerDiscovery versucht es spaeter.
		fmt.Printf("[PEERS] ✗ Antwort von %s auf die Registrierung nicht lesbar: %v — neuer Versuch spaeter\n", primaryURL, lesErr)
		return false
	}
	if resp.StatusCode != http.StatusOK {
		// FIX (durable fix, 2026-07-09): this used to be a one-shot attempt
		// with no retry anywhere — a transient failure (rate limit, brief
		// network blip) left the node permanently stuck with no peer/
		// validator discovery from this seed until an operator manually
		// restarted it. Confirmed live: a registration request that hit
		// this primary's own 30s-per-IP rate limit (itself triggered by
		// a burst of restarts in a short window) meant this node never
		// learned the OTHER secondary's peer URL via this seed's response
		// for the rest of its uptime — startSyncForPeer(primaryURL) below
		// still runs regardless and keeps pulling this seed's own blocks,
		// but peer discovery of anyone ELSE only this seed knows about
		// stayed stuck. Now returns false so StartPeerDiscovery's retry
		// loop tries again with backoff instead of accepting this as final.
		fmt.Printf("[PEERS] ✗ Registration with primary %s rejected (HTTP %d): %s — will retry with backoff (check NODE_OPERATOR_WALLET is a registered human, and PEER_SECRET/signature, if this keeps failing)\n",
			primaryURL, resp.StatusCode, strings.TrimSpace(string(bodyBytes)))
		return false
	}
	var result struct {
		Peers      []string `json:"peers"`
		Validators []string `json:"validators"`
	}
	// Ohne gueltiges JSON ist die Anmeldung nicht bestaetigt: neuer Versuch
	// spaeter, wie bei einer abgelehnten Anmeldung.
	if err := json.Unmarshal(bodyBytes, &result); err != nil {
		fmt.Printf("[PEERS] ✗ Antwort von %s auf die Registrierung ist kein gueltiges JSON: %v — neuer Versuch spaeter\n", primaryURL, err)
		return false
	}

	// FIX (audit 2026-07-06): a seed never lists itself in its own /api/peers
	// response (see StartPeerDiscovery's comment — that response only
	// contains OTHER registered secondary nodes, since a seed has no need to
	// sync from itself). That meant this node's own GlobalPeerRegistry —
	// and therefore its own /api/peers, used by e.g. the explorer's topology
	// view — never included the seed itself, even though registration just
	// succeeded and startSyncForPeer(primaryURL) below keeps it as an active
	// block-sync source. Register it explicitly now that we know it's live.
	primaryURLTrimmed := strings.TrimRight(primaryURL, "/")
	if primaryURLTrimmed != selfURL {
		GlobalPeerRegistry.Register(primaryURLTrimmed)
	}

	// Add newly discovered authorized validators to our local set so we
	// accept blocks from them without requiring AUTHORIZED_VALIDATORS env var.
	// Ab dem Stichtag nicht mehr (wie syncValidatorsFromPeer): die Liste des
	// Seeds ist nicht unterschrieben, und wer erzeugt, sagt das Register.
	abgleichZu := dag.abgleichBeendet(nowUnix())
	// defer: Jeder Schritt nimmt hoechstens einen Produzenten auf (ein
	// Map-Eintrag) und setzt validatorBestaetigt atomar. Nach einer Panik
	// sind also nur weniger Produzenten aufgenommen, als die Liste nennt.
	func() {
		dag.mu.Lock()
		defer dag.mu.Unlock()
		for _, addr := range result.Validators {
			addr = strings.ToLower(strings.TrimSpace(addr))
			if addr != "" && !abgleichZu && !dag.authorizedValidators[addr] && dag.nimmProduzentAufLocked(addr) {
				fmt.Printf("[PEERS] Auto-authorized validator: %s\n", addr)
			}
			if addr != "" && addr == signerAddr && !dag.validatorBestaetigt.Swap(true) {
				fmt.Printf("[PEERS] ✓ %s nennt diesen Knoten als Validator — Produktion freigegeben\n", primaryURL)
			}
		}
	}()

	// Adressen aus der Antwort des Seeds: nur oeffentliche (isAllowedPeerURL,
	// wie bei einer direkten Anmeldung) und hoechstens seedPeersJeAntwort
	// davon. Die Liste kommt von aussen und darf PeerRegistry nicht fuellen.
	uebernommen := 0
	for _, peer := range result.Peers {
		if uebernommen >= seedPeersJeAntwort {
			break
		}
		peer = strings.TrimRight(peer, "/")
		if peer == selfURL || !isAllowedPeerURL(peer) {
			continue
		}
		uebernommen++
		GlobalPeerRegistry.Register(peer)
		dag.startSyncForPeer(peer)
	}
	return true
}

// seedPeersJeAntwort: so viele Adressen nimmt registerAndDiscover hoechstens
// aus einer Antwort des Seeds.
const seedPeersJeAntwort = 64

// isAllowedPeerURL returns true for URLs pointing to public IP addresses.
// HTTPS is preferred; HTTP is accepted for literal public IP addresses
// (e.g. http://173.249.37.118:8080) so VPS nodes without a domain can
// participate. HTTP with a hostname is still rejected (DNS-rebinding risk).
func isAllowedPeerURL(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return false
	}
	if u.Scheme != "https" && u.Scheme != "http" {
		return false
	}
	host := u.Hostname()
	if host == "" || host == "0.0.0.0" || host == "[::]" {
		return false
	}
	// IPv6 mit Zone (fe80::1%eth0): net.ParseIP liest das nicht, die Adresse
	// fiele sonst in den Namenszweig und bestuende mit https. Eine Zone
	// meint immer eine lokale Schnittstelle.
	if strings.Contains(host, "%") {
		return false
	}

	// Literal IP: allow HTTP or HTTPS as long as the IP is public.
	if ip := net.ParseIP(host); ip != nil {
		return !nichtOeffentlich(ip)
	}

	// Hostname: require HTTPS to prevent DNS-rebinding attacks.
	if u.Scheme != "https" {
		return false
	}

	// FIX 10: DNS lookup removed from isAllowedPeerURL to eliminate TOCTOU race
	// (DNS may resolve differently at connect time vs. check time, enabling
	// DNS-rebinding). The actual IP validation is authoritative in pinningDialer,
	// which resolves DNS once and pins the connection to the resolved IP.
	// String-level checks for obviously private literal IPs are still done above.
	return true
}

// staticPeers reads the PEER_NODES env var for backwards compatibility.
func staticPeers(selfURL string) []string {
	raw := os.Getenv("PEER_NODES")
	if raw == "" {
		return nil
	}
	var out []string
	for _, p := range strings.Split(raw, ",") {
		p = strings.TrimSpace(strings.TrimRight(p, "/"))
		if p != "" && p != selfURL {
			out = append(out, p)
		}
	}
	return out
}

// StartHTTPBlockSync is an alias kept for call-site compatibility.
func (dag *BlockDAG) StartHTTPBlockSync(selfURL string) {
	dag.StartPeerDiscovery(selfURL)
}

// syncTargetRefreshInterval is how often StartPeerDiscovery's goroutine
// re-queries the seeds' current height while this node hasn't caught up yet
// (see that call site's own FIX comment) — frequent enough that the target
// stays close to the seed's real live tip throughout a slow boot sequence
// (P2P setup, rate-limited registration retries), not just the single
// instant peer discovery began. Matched to BLOCK_TIME's 1s floor, not a
// slower round number: ProduceBlock's gate (block.go, "dag.height >=
// target-10") checks the CURRENT value of a target that is only ever as
// fresh as the last refresh — any interval slower than production's own
// cadence reopens a window where a stale target lets a premature block
// through before the next refresh corrects it, which is exactly how the
// live fork this fix closes was produced (within the first 1-3 blocks of
// boot). The gate's own 10-block buffer already covers the residual one-tick
// lag this cadence still allows.
const syncTargetRefreshInterval = 1 * time.Second

// syncTargetRefreshMaxDuration bounds the refresh goroutine's own lifetime —
// see its call site's own comment. Generous margin above syncStallTimeout
// (90s): that gate already lets ProduceBlock resume independently long
// before this fires; this only guarantees the goroutine itself eventually
// stops polling a seed that never becomes reachable.
const syncTargetRefreshMaxDuration = 10 * time.Minute

// seedIsAbsorbed reports whether a seed reporting seedHeight has genuinely
// been absorbed by this node, given pulledFromSeed — how far this node has
// actually PULLED from that specific seed (peerSyncHeight, immune to this
// node's own production rate; see that field's own struct comment).
//
// Extracted as a pure function so the exact comparison is unit-testable
// without a network round trip, matching syncStarvationTickConfirms'
// precedent in autoheal.go. It is the single point where
// fetchAndSetSyncTarget decides whether the initial-sync gate engages, and
// it is only ever as truthful as pulledFromSeed is CURRENT: an in-process
// resync rolls this node's chain back but leaves peerSyncHeight at its
// pre-rollback high-water mark unless resetPeerSyncProgress clears it, in
// which case this reads "absorbed" for a seed hundreds of blocks ahead and
// the gate never engages at all.
func seedIsAbsorbed(seedHeight, pulledFromSeed int64) bool {
	return seedHeight <= pulledFromSeed
}

// fetchAndSetSyncTarget queries each seed's /api/health/combined for its
// current block height and sets syncTargetHeight to the maximum found.
// ProduceBlock defers production until dag.height is within 10 of this
// target so a restarting node never produces on a stale fork while the
// sync loop is still catching up. Called in a goroutine from StartPeerDiscovery.
func (dag *BlockDAG) fetchAndSetSyncTarget(seeds []string) {
	type healthResp struct {
		Chain struct {
			Height int64 `json:"height"`
		} `json:"chain"`
	}
	var maxHeight int64
	caughtUpWithEverySeed := true
	for _, seed := range seeds {
		resp, err := httpSyncClient.Get(seed + "/api/health/combined")
		if err != nil {
			// FIX (P0, 2026-07-24 — the live fork this gate exists to prevent,
			// produced BY this gate's own fail-open): an unreachable seed used
			// to `continue` silently, contributing nothing to maxHeight AND
			// leaving caughtUpWithEverySeed true. A node whose only
			// still-answering seed happened to sit at its own height therefore
			// concluded "caught up with everyone", opened the gate, and started
			// producing on a chain hundreds of blocks behind the seed it could
			// not reach — which is exactly what happened on both Contabos: the
			// gate logged "deferring until height 1770421 (currently 1770421)",
			// its own height, while the primary was at 1771238 and absent from
			// the calculation entirely. Every resync re-forked within seconds
			// for this reason.
			//
			// "I could not ask this seed where it is" is not evidence of being
			// caught up with it — it is the absence of evidence, and this gate
			// must fail CLOSED on it. A genuinely down seed is already handled,
			// deliberately and separately, by ProduceBlock's syncStallTimeout
			// escape valve (see its own comment: "a downed/unreachable primary
			// must not halt this node forever"), so failing closed here cannot
			// strand a node — it only stops it from forking during the window
			// where the seed is merely unreachable *right now*.
			fmt.Printf("[SYNC] ⚠ Seed %s did not answer /api/health/combined (%v) — treating as NOT caught up rather than assuming this node is current with it (see fetchAndSetSyncTarget's own comment)\n", seed, err)
			caughtUpWithEverySeed = false
			continue
		}
		var h healthResp
		if err := antwortDekodieren(resp.Body, antwortGrenzeStatus, &h); err != nil {
			// Same reasoning as the unreachable case above: a seed that
			// answered with something this node cannot parse has told it
			// nothing about its height, so it cannot count as "caught up".
			fmt.Printf("[SYNC] ⚠ Seed %s returned an unparseable /api/health/combined response (%v) — treating as NOT caught up\n", seed, err)
			caughtUpWithEverySeed = false
		} else {
			if h.Chain.Height > maxHeight {
				maxHeight = h.Chain.Height
			}
			// FIX (P0, 2026-07-10 — remaining gap after the refresh-cadence
			// fix above): comparing against dag.Height() (raw dag.height,
			// which THIS node's own self-production also advances) let a
			// node that had started producing on still-incomplete data
			// silently look "caught up" the moment its own block count
			// happened to reach the seed's last-observed height — exactly
			// the same self-production-races-ahead hazard doSyncOnce's own
			// peerSyncHeight already exists to avoid (see that field's
			// struct comment). getPeerSyncHeight tracks blocks genuinely
			// PULLED from this specific seed, immune to this node's own
			// production rate, so it stays a faithful signal of real
			// historical absorption through the exact window this gate
			// protects. Confirmed live: even with the 1s refresh cadence,
			// Contabo1 still forked ~30 blocks after every fresh checkpoint
			// once self-production started outracing the dag.Height()
			// comparison.
			if !seedIsAbsorbed(h.Chain.Height, dag.getPeerSyncHeight(seed)) {
				caughtUpWithEverySeed = false
			}
		}
		resp.Body.Close()
	}
	// FIX (P0, 2026-07-24, SAME DAY as the fix below — that one deadlocked the
	// entire network and this is the correction): the floor added below could
	// only ever be cleared by dag.height RISING, and the only thing that
	// raises it on a node already level with its peers is producing a block —
	// which the gate itself blocks. Every node (primary included, once Railway
	// redeployed it) sat at height 1772331 logging "deferring block production
	// until 1772342 (currently 1772331)" once per second, forever. A gate whose
	// exit condition can only be met by the action it gates is a deadlock, and
	// it stopped the chain.
	//
	// The real signal for "this node is behind" is positive evidence that some
	// seed is AHEAD of it — not the caughtUpWithEverySeed bookkeeping, which
	// compares against getPeerSyncHeight (blocks genuinely PULLED from that
	// seed) and is therefore legitimately zero right after a resync even when
	// this node is exactly level with everyone. Being level is not being
	// behind; there is nothing to catch up to, and holding here helps nobody.
	//
	// So: no seed above us -> no gate, whatever the bookkeeping says. This is
	// checked BEFORE caughtUpWithEverySeed precisely because that flag alone
	// was what let a level node gate itself.
	if maxHeight <= dag.Height() {
		return
	}
	if caughtUpWithEverySeed {
		return // genuinely absorbed every seed's chain — no gate needed
	}
	// FIX (P0, 2026-07-24 — the other half of the fail-open above, and the
	// part that made it permanent): ProduceBlock's gate reads
	//
	//	if target := dag.syncTargetHeight.Load(); target > 0 {
	//	    if dag.height >= target-10 { dag.syncTargetHeight.Store(0) ... }
	//
	// — i.e. a target this node ALREADY meets doesn't just fail to gate, it
	// clears the gate to 0 permanently, for the rest of the process's life.
	// So whenever the seed that actually matters is missing from maxHeight
	// (unreachable/unparseable — see above), storing the raw maxHeight is
	// worse than storing nothing: it hands ProduceBlock a target it satisfies
	// on the spot and disables the only thing standing between a
	// freshly-checkpointed node and forking off its own chain.
	//
	// We reach this line only when at least one seed is known NOT to be
	// absorbed yet, so "keep the gate shut" is the correct answer even when
	// the real target height is unknown. Floor it just above this node's own
	// height so the gate holds until a later refresh supplies a genuine
	// number; syncStallTimeout remains the escape valve for a seed that stays
	// down (see ProduceBlock's own comment), so this cannot strand the node.
	// maxHeight is guaranteed > dag.Height() here (checked above), so this
	// target is always genuinely reachable by SYNCING rather than only by
	// producing — which is what makes it a gate and not a deadlock.
	dag.syncTargetHeight.Store(maxHeight)
	fmt.Printf("[SYNC] Initial-sync gate active: deferring block production until height %d (currently %d)\n",
		maxHeight, dag.Height())
}

// armInitialSyncGate starts (or restarts) the initial-sync gate's refresh
// loop against syncGateSeeds — see fetchAndSetSyncTarget and ProduceBlock's
// syncTargetHeight gate for what the gate itself does.
//
// Extracted from StartPeerDiscovery so it can run a SECOND time, mid-life,
// after an in-process resync.
//
// FIX (P0, 2026-07-24 — why every one of today's gate fixes still let both
// Contabos re-fork within seconds of an auto-heal resync): this loop was
// started exactly once, from StartPeerDiscovery, and stops for good after
// syncTargetRefreshMaxDuration (10 minutes). PerformResync (autoheal.go) is
// the DEFAULT divergence remedy since 2026-07-04 — triggerAutoResync attempts
// it before any restart-based path — and it rolls dag.height back to a
// trusted checkpoint that necessarily TRAILS the primary's tip (a finality
// checkpoint always does). That re-creates precisely the "seeded behind the
// seed, must not produce until caught up" state the gate exists for, on a
// process that has by then been alive far longer than 10 minutes and so has
// no gate left at all. The node resumed producing at checkpoint+1 immediately
// — re-forking at exactly the checkpoint-lag offset, which is why both
// Contabos sat a FROZEN, identical number of blocks behind the primary after
// every single resync.
//
// syncFirst runs one query synchronously before returning. PerformResync
// needs that: it holds resyncInProgress (which gates ProduceBlock) for its
// whole duration, so arming the gate before that flag clears is what
// guarantees production cannot slip through the window between the state
// swap and the first async refresh tick. This can never deadlock the way the
// 2026-07-24 floor did: fetchAndSetSyncTarget only ever stores a target a
// SEED actually reported above this node's own height, so the target is
// always reachable by syncing rather than only by producing — and an
// unreachable seed simply arms nothing, exactly as at boot.
func (dag *BlockDAG) armInitialSyncGate(syncFirst bool) {
	dag.syncPeerMu.Lock()
	seeds := append([]string(nil), dag.syncGateSeeds...)
	dag.syncPeerMu.Unlock()
	if len(seeds) == 0 {
		return
	}
	if syncFirst {
		dag.fetchAndSetSyncTarget(seeds)
	}
	SafeGoroutine("fetchAndSetSyncTarget", func() {
		if !syncFirst {
			dag.fetchAndSetSyncTarget(seeds)
		}
		ticker := time.NewTicker(syncTargetRefreshInterval)
		defer ticker.Stop()
		deadline := time.Now().Add(syncTargetRefreshMaxDuration)
		for jetzt := range ticker.C {
			if jetzt.After(deadline) {
				return
			}
			SafeCall("fetchAndSetSyncTarget", func() { dag.fetchAndSetSyncTarget(seeds) })
		}
	})
}

// resetPeerSyncProgress clears every per-peer "how far have I already got
// with this peer" marker this node holds. Called by PerformResync
// (autoheal.go) as part of an in-process resync.
//
// FIX (P0, 2026-07-24 — the root cause behind the frozen, exactly-constant
// gap both Contabos held against the primary after every resync): a resync
// rolls dag.blocks/dag.tips/dag.height/dag.orphans back to a trusted
// checkpoint (RefreshBootHeightAfterSnapshotImport, block.go) but used to
// leave ALL of the following untouched, still holding their pre-resync,
// post-fork high-water marks:
//
//   - peerSyncHeight is doSyncOnce's per-peer cursor: minHeight is derived
//     from it as `getPeerSyncHeight(peer) - syncOverlap`. Left stale, the
//     ordered catch-up asks the primary for blocks ABOVE where this node had
//     got to BEFORE the rollback — i.e. it starts above the very gap the
//     resync just created and never requests that range at all.
//   - It is also what fetchAndSetSyncTarget compares each seed's reported
//     height against ("have I absorbed this seed's chain"). Stale, that
//     comparison reads `seedHeight > staleHighWaterMark` == false, so
//     caughtUpWithEverySeed stays true and the initial-sync gate never
//     engages — the same fail-open the 2026-07-24 fix closed for an
//     unreachable seed, reached here through stale data instead.
//   - cleanSyncStreak is the OTHER production gate (hasCaughtUpWithAllPeers,
//     block.go). A streak of 3+ earned before the rollback keeps reading
//     "fully caught up with every trusted seed" immediately after it.
//   - the deepScan cursors describe a historical sweep against a chain this
//     node no longer has; resuming one mid-walk skips the fresh gap.
//
// Net effect: a resync that itself worked perfectly handed a node that was
// genuinely ~800 blocks behind three independent, unanimous "you are fully
// caught up" signals, and it started producing on its own fork seconds
// later. Zeroing these is what makes the gates read the post-rollback truth
// — and it also puts doSyncOnce's own minHeight back below zero, which sends
// it through effectiveDeepScanFloor (the checkpoint) so the catch-up
// re-walks the gap from the checkpoint forward instead of stepping over it.
func (dag *BlockDAG) resetPeerSyncProgress() {
	dag.syncPeerMu.Lock()
	dag.peerSyncHeight = make(map[string]int64)
	dag.peerSyncSeenAt = make(map[string]time.Time)
	dag.cleanSyncStreak = make(map[string]int)
	dag.syncPeerMu.Unlock()

	dag.lastDeepScanAtMu.Lock()
	dag.deepScanResumeHeight = make(map[string]int64)
	dag.deepScanFloorOverride = make(map[string]int64)
	dag.lastDeepScanAt = make(map[string]int64)
	dag.lastDeepScanAtMu.Unlock()

	// Every tracked deferral refers to the PRE-resync chain; keeping them would
	// let hashes this node deliberately no longer wants condemn the fresh chain
	// as forked for a whole grace window after the resync that fixed it.
	dag.forgetDeferralWatch()

	fmt.Println("[RESYNC] ✓ Cleared per-peer sync progress (peerSyncHeight, cleanSyncStreak, deepScan cursors, deferral watch) — the catch-up gates now measure against the post-resync chain, not the pre-resync one")
}

// HTTPBroadcastBlock pushes a freshly-produced block to every active HTTP
// peer via POST /api/blocks/push. This is the HTTP-level complement to the
// libp2p BroadcastBlock call — it works even when port 4001 is firewalled
// (common on Railway). Each peer receives the block within one HTTP round
// trip (~100ms) and inserts it into its dag.tips immediately, so the next
// ProduceBlock tick at every peer includes this block as a parent, producing
// a genuine multi-parent GHOSTDAG merge.
func (dag *BlockDAG) HTTPBroadcastBlock(block *Block) {
	dag.syncPeerMu.Lock()
	peers := make([]string, 0, len(dag.activeSyncPeers))
	for p := range dag.activeSyncPeers {
		peers = append(peers, p)
	}
	dag.syncPeerMu.Unlock()

	if len(peers) == 0 {
		return
	}

	data, err := json.Marshal(block)
	if err != nil {
		return
	}

	// Roadmap step 4 (tx_batch_transport.go): the same block with its
	// transactions removed. Hashes identically — the body is committed to
	// through tx_root, which travels on the header — so a peer that
	// understands the scheme fetches the body itself and validates it against
	// that signed root.
	//
	// This matters precisely because of the 3 s timeout below. A full block at
	// maxTxsPerBlock is megabytes; under load it does not reliably finish
	// inside that window, the push fails, and the peer never adopts the tip —
	// so its next ProduceBlock cannot use this block as a parent and the merge
	// this broadcast exists to cause simply does not happen. The stripped
	// header is a few hundred bytes regardless of how many transactions the
	// block carries, so it always fits.
	//
	// Only ever sent to a peer that has PROVEN it understands it (see
	// txBatchPeerSupports); everyone else keeps getting the complete block
	// exactly as before.
	strippedData, canStrip := strippedBlockPayload(block)
	// Gepackt und vollstaendig -- siehe push_gzip.go: kein zweiter Umlauf fuer
	// den Rumpf beim Empfaenger. Geht vor dem Strippen, wenn der Partner es
	// versteht.
	gzipData, canGzip := gzipPushPayload(data)

	for _, peerURL := range peers {
		peerURL := peerURL
		// Je Partner der Reihe nach, nicht jeder Block in seiner eigenen
		// Goroutine -- siehe push_reihenfolge.go (29.09.2026: ein Takt mit
		// fuenf Bloecken kam in beliebiger Reihenfolge an, die spaeteren
		// wurden Waisen, und C2 stand bis zum naechsten Sync 12 Hoehen
		// zurueck).
		pushGeordnet(peerURL, func() {
			// FIX (P0-3, beta-launch audit 2026-07-05): see panic_recovery.go.
			defer func() {
				if r := recover(); r != nil {
					fmt.Printf("[PANIC RECOVERED] block-push goroutine to %s: %v\n%s\n", peerURL, r, debug.Stack())
				}
			}()
			stripped := canStrip && txBatchPeerSupports(peerURL)
			gepackt := canGzip && gzipPushPeerSupports(peerURL)
			if gepackt {
				stripped = false
			}
			// At most two attempts, and only ever a stripped one followed by
			// the complete block. This is the fail-soft half of bodies by
			// reference: if the receiver cannot obtain the body it answers
			// resend_full, and the block still arrives — one extra round trip,
			// never a lost transaction.
			for attempt := 0; ; attempt++ {
				payload := data
				if gepackt {
					payload = gzipData
				} else if stripped {
					payload = strippedData
				}
				pushResp, ok, zeitUeber := dag.pushBlockOnce(block, peerURL, payload, stripped, gepackt)
				if !ok {
					if zeitUeber {
						// Zu langsam ist nicht "versteht kein gzip": der
						// Partner war beschaeftigt (Nachspielen). Bis zum
						// 29.09.2026 schaltete das hier gzip ab und schob den
						// Block UNGEPACKT nach -- mehrfach so gross, also die
						// naechste Zeitueberschreitung. Einmal dasselbe noch
						// einmal; bleibt es aus, holt der Sync den Block.
						pushZeitUeber.Add(1)
						if attempt == 0 {
							continue
						}
						return
					}
					if gepackt {
						// Gepackt nicht angekommen: Faehigkeit vergessen und den
						// Block sofort auf dem alten Weg nachschieben.
						gzipPushFehlgeschl.Add(1)
						recordGzipPushCapability(peerURL, false)
						gepackt = false
						stripped = canStrip && txBatchPeerSupports(peerURL)
						continue
					}
					return
				}
				if gepackt && !pushResp.OK && attempt == 0 && resp0AblehnungWegenRumpf(pushResp) {
					// Der Partner hat den gepackten Rumpf nicht verstanden
					// (Redeploy auf aelteren Code zwischen zwei Pushes):
					// einmal ungepackt nachschieben.
					gzipPushFehlgeschl.Add(1)
					recordGzipPushCapability(peerURL, false)
					gepackt = false
					stripped = canStrip && txBatchPeerSupports(peerURL)
					continue
				}
				if gepackt {
					gzipPushGesendet.Add(1)
				}
				if pushResp.Action == "resend_full" && stripped && attempt == 0 {
					// This peer understands the scheme but could not reach the
					// body — most likely it has no working route back to us
					// right now. Send it the complete block immediately, and
					// stop stripping toward it until a later response shows the
					// capability working again.
					fmt.Printf("[TX-BATCH] ↻ %s could not fetch the body of block #%d (%s) — resending the complete block\n",
						peerURL, block.Height, pushResp.Reason)
					recordTxBatchCapability(peerURL, false)
					stripped = false
					continue
				}
				if pushResp.Action == "resync_required" {
					dag.reactToResyncSignal(peerURL)
					return
				}
				dag.recordPushRejection(peerURL, pushResp.OK, pushResp.Reason)
				return
			}
		})
	}
}

// blockPushResponse is what a peer answers to a pushed block.
type blockPushResponse struct {
	OK     bool   `json:"ok"`
	Reason string `json:"reason"`
	Action string `json:"action"`
	// TxBatch carries txBatchCapabilityToken when the peer understands block
	// bodies by reference. Present on EVERY response that peer sends, so
	// capability is learned from traffic this node is already exchanging —
	// no probe requests — and, just as importantly, is RE-learned each time:
	// a peer redeployed onto older code stops advertising it and this node
	// goes back to sending complete blocks after a single block.
	TxBatch string `json:"tx_batch"`
}

// pushBlockOnce POSTs one payload to one peer and parses the reply. ok=false
// means there is nothing further to act on (transport failure or unparseable
// response) — both are already reported where they happen.
func (dag *BlockDAG) pushBlockOnce(block *Block, peerURL string, payload []byte, stripped, gepackt bool) (blockPushResponse, bool, bool) {
	var pushResp blockPushResponse
	ctx, cancel := context.WithTimeout(context.Background(), pushFrist(len(payload)))
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, peerURL+"/api/blocks/push", bytes.NewReader(payload))
	if err != nil {
		return pushResp, false, false
	}
	if gepackt {
		req.Header.Set("Content-Encoding", "gzip")
	}
	// Names this node so the receiver knows which peer to ask for the body.
	// Only a hint — resolveTxBatchSources accepts it solely to reorder peers
	// it already talks to, never to add one.
	if stripped {
		if self := strings.TrimSpace(os.Getenv("SELF_URL")); self != "" {
			req.Header.Set(txBatchSourceHeader, self)
		}
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := httpSyncClient.Do(req)
	if err != nil {
		fmt.Printf("[BLOCK-PUSH] ✗ HTTP push block #%d to %s: %v\n", block.Height, peerURL, err)
		return pushResp, false, errors.Is(err, context.DeadlineExceeded) || os.IsTimeout(err)
	}
	defer resp.Body.Close()
	// P0 fix (2026-07-02 liveness audit follow-up): read the response instead
	// of discarding it. A peer that rejects our block because OUR proposer's
	// breaker is open on ITS side is telling us WE may be the diverged one —
	// see handleBlockPush (api.go) for where that signal originates and
	// reactToResyncSignal below for the safety-gated reaction.
	//
	// FIX (P0, 2026-07-04 brutal audit — "sender ignores almost all push
	// rejections"): this used to look at Action alone, silently discarding OK
	// and Reason. A peer whose pushes keep getting rejected for a real reason
	// (not the benign, expected-to-self-resolve "orphaned, within grace
	// period" case) never surfaced anywhere — a genuine, sustained divergence
	// signal was invisible. See pushRejectStreak's own comment for the
	// reaction.
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
	if err != nil || json.Unmarshal(body, &pushResp) != nil {
		return pushResp, false, false
	}
	// Learn (or unlearn) this peer's support for bodies by reference from the
	// response it just sent, before the caller acts on anything else.
	//
	// Only from a response the peer actually produced for this block, though.
	// An HTTP error status says nothing about what the peer's code understands,
	// and treating it as a denial closes a loop that cannot open itself: a
	// COMPLETE block push under load is megabytes and draws a 413, the 413
	// demotes the peer, the demotion stops stripping, and the next push is
	// another oversized complete block. The stripped push would have fit. A
	// peer genuinely running older code stays at the default (unsupported)
	// either way, so declining to demote here cannot cause a block to be
	// stripped toward someone who would not understand it.
	// Gepackte Pushes: der Header steht auf jeder Antwort des neuen Handlers,
	// auch auf einer Ablehnung -- fehlt er, spricht der Partner das nicht.
	recordGzipPushCapability(peerURL, resp.Header.Get(gzipPushHeader) == gzipPushToken)
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		recordTxBatchCapability(peerURL, pushResp.TxBatch == txBatchCapabilityToken)
	} else if pushResp.TxBatch == txBatchCapabilityToken {
		// An error that still carries the token is positive evidence: the peer
		// rejected this block for its own reasons but plainly speaks the scheme.
		recordTxBatchCapability(peerURL, true)
	}
	return pushResp, true, false
}

// reactToResyncSignal is HTTPBroadcastBlock's response to a peer reporting
// that our pushes are not attaching on its side — it is telling us WE may be
// the diverged one. Routed through the same already-gated auto-heal path
// StartDivergenceAutoHeal uses (autoheal.go), re-checking its exact safety
// gate here since triggerAutoResync itself has none: without it, a single
// malicious or misconfigured peer's response could force ANY node — including
// Primary, which must never self-wipe — through os.Exit(1).
func (dag *BlockDAG) reactToResyncSignal(peerURL string) {
	if !dag.recordResyncSignal(peerURL) {
		return // fewer than the current (peer-count-scaled) threshold so far
	}
	bootstrapURL := os.Getenv("BOOTSTRAP_SNAPSHOT_URL")
	bootstrapSigner := os.Getenv("BOOTSTRAP_SIGNER")
	if os.Getenv("AUTO_HEAL_ON_DIVERGENCE") != "true" || bootstrapURL == "" || bootstrapSigner == "" {
		return // same gate StartDivergenceAutoHeal requires — Primary has neither, so this is always a no-op there
	}
	dag.triggerAutoResync(fmt.Sprintf(
		"%d distinct peers signaled resync_required after rejecting our pushed blocks",
		dag.resyncSignalThresholdFor(os.Getenv("SELF_URL"))))
}

// pushRejectStreakThreshold bounds how many CONSECUTIVE non-benign push
// rejections from the SAME peer this node tolerates silently before
// treating it as a genuine divergence signal — roughly 2 minutes of
// sustained rejection at BLOCK_TIME=6s, well past ordinary propagation
// jitter. "orphaned, within grace period" never counts (see
// recordPushRejection): that case is expected to self-resolve via the
// normal pull-sync cycle and isn't evidence of anything wrong.
const pushRejectStreakThreshold = 20

// recordPushRejection is HTTPBroadcastBlock's reaction to a push response
// beyond the already-handled resync_required case — see that call site's
// FIX comment for the incident this closes. accepted=true (ok:true) clears
// the peer's streak. A benign "orphaned, within grace period" is ignored
// entirely: it is the expected shape of ordinary cross-network propagation
// lag, not evidence of divergence (see proposerBreakerOrphanGrace's
// identical reasoning on the receiving side, block.go). Any OTHER rejection
// reason (a genuine orphan past its grace period, or the ambiguous
// "rejected or already known" catch-all) advances a per-peer streak; once
// pushRejectStreakThreshold is crossed, this is exactly as strong a
// divergence signal as an explicit resync_required, so it feeds the SAME
// already-tested, already-safety-gated recordResyncSignal/triggerAutoResync
// path rather than inventing a new, separately-risked reaction.
func (dag *BlockDAG) recordPushRejection(peerURL string, accepted bool, reason string) {
	dag.pushRejectStreakMu.Lock()
	if accepted {
		delete(dag.pushRejectStreak, peerURL)
		dag.pushRejectStreakMu.Unlock()
		return
	}
	if reason == "orphaned, within grace period" {
		dag.pushRejectStreakMu.Unlock()
		return
	}
	if dag.pushRejectStreak == nil {
		dag.pushRejectStreak = make(map[string]int)
	}
	dag.pushRejectStreak[peerURL]++
	streak := dag.pushRejectStreak[peerURL]
	dag.pushRejectStreakMu.Unlock()

	nowNano := time.Now().UnixNano()
	if last := dag.lastPushRejectLogAt.Load(); nowNano-last > int64(time.Second) && dag.lastPushRejectLogAt.CompareAndSwap(last, nowNano) {
		fmt.Printf("[BLOCK-PUSH] ⚠ %s rejected our pushed block (%q) — %d consecutive non-benign rejection(s) (rate-limited)\n", peerURL, reason, streak)
	}
	if streak < pushRejectStreakThreshold {
		return
	}
	dag.pushRejectStreakMu.Lock()
	delete(dag.pushRejectStreak, peerURL) // reset — about to act on it, don't re-fire every push until it re-accumulates
	dag.pushRejectStreakMu.Unlock()

	if !dag.recordResyncSignal(peerURL) {
		return // fewer than the current (peer-count-scaled) threshold so far
	}
	bootstrapURL := os.Getenv("BOOTSTRAP_SNAPSHOT_URL")
	bootstrapSigner := os.Getenv("BOOTSTRAP_SIGNER")
	if os.Getenv("AUTO_HEAL_ON_DIVERGENCE") != "true" || bootstrapURL == "" || bootstrapSigner == "" {
		return // same gate StartDivergenceAutoHeal requires — Primary has neither, so this is always a no-op there
	}
	dag.triggerAutoResync(fmt.Sprintf(
		"%d distinct peers signaled resync_required after rejecting our pushed blocks",
		dag.resyncSignalThresholdFor(os.Getenv("SELF_URL"))))
}

// resyncSignalWindow gates recordResyncSignal's time window — see its own
// comment and HTTPBroadcastBlock's reaction above. minResyncSignalThreshold
// is resyncSignalThresholdFor's floor — see that function's own comment for
// why the real threshold now scales with peer count instead of being fixed.
const (
	resyncSignalWindow       = 60 * time.Second
	minResyncSignalThreshold = 2 // distinct peers within the window, at any peer count
)

// resyncSignalThresholdFor returns how many distinct peers must signal
// resync_required within resyncSignalWindow before this node treats it as a
// genuine divergence signal, scaled to a MAJORITY of currently-known active
// peers rather than a fixed absolute count.
//
// FIX (performance audit 2026-07-06): a fixed threshold of 2 is a
// reasonable, already-proven-safe bar at today's 3-node scale — with only
// 2 other peers possible, it already requires effectively unanimous peer
// agreement before triggering an authoritative, state-replacing resync.
// But the SAME fixed 2 would become a dangerously WEAK bar at a much
// larger peer target (2 out of 100+ known peers), letting a small minority
// of confused or malicious peers force any node through a resync. Never
// below minResyncSignalThreshold — this preserves today's exact behavior
// when the peer count is small (2 known peers -> threshold 2, identical to
// the constant it replaces) and never demands more peers than are known to
// exist, so the signal can't become permanently unreachable.
func (dag *BlockDAG) resyncSignalThresholdFor(selfURL string) int {
	known := len(GlobalPeerRegistry.ActivePeers(selfURL))
	majority := known/2 + 1
	if majority < minResyncSignalThreshold {
		return minResyncSignalThreshold
	}
	return majority
}

// recordResyncSignal records that peerURL just told this node
// action:"resync_required" in response to a block this node pushed, and
// reports whether resyncSignalThresholdFor's current threshold of distinct
// peers has now signaled within resyncSignalWindow. Re-signaling from the
// same peer only refreshes its timestamp — it can never count twice toward
// the threshold, so a single peer can never trigger this alone. Own mutex,
// never dag.mu.
func (dag *BlockDAG) recordResyncSignal(peerURL string) bool {
	dag.resyncSignalMu.Lock()
	defer dag.resyncSignalMu.Unlock()
	if dag.resyncSignalFrom == nil {
		dag.resyncSignalFrom = make(map[string]int64)
	}
	now := time.Now().Unix()
	dag.resyncSignalFrom[peerURL] = now
	distinct := 0
	for _, at := range dag.resyncSignalFrom {
		if now-at <= int64(resyncSignalWindow.Seconds()) {
			distinct++
		}
	}
	return distinct >= dag.resyncSignalThresholdFor(os.Getenv("SELF_URL"))
}
