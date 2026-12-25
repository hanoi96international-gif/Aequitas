package keeper

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// proofAttrappe: ein Proof-Server auf 127.0.0.1, also unter einer privaten
// Adresse wie im Betrieb. antwort bestimmt den Status je Meldung.
type proofAttrappe struct {
	mu        sync.Mutex
	meldungen []map[string]string
	antwort   func(m map[string]string) int
}

func neueProofAttrappe(t *testing.T) *proofAttrappe {
	t.Helper()
	p := &proofAttrappe{antwort: func(map[string]string) int { return 200 }}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/store-bio" || r.Header.Get("x-chain-token") != "geheim" {
			w.WriteHeader(401)
			return
		}
		var m map[string]string
		if err := json.NewDecoder(r.Body).Decode(&m); err != nil {
			w.WriteHeader(400)
			return
		}
		p.mu.Lock()
		p.meldungen = append(p.meldungen, m)
		status := p.antwort(m)
		p.mu.Unlock()
		w.WriteHeader(status)
	}))
	t.Cleanup(srv.Close)
	t.Setenv("PROOF_SERVER_URLS", srv.URL)
	t.Setenv("PROOF_SERVER_URL", "")
	t.Setenv("CHAIN_SERVICE_TOKEN", "geheim")
	return p
}

// wallets: die gemeldeten Paare "Schluessel Wallet" in der Folge der Meldungen.
func (p *proofAttrappe) paare() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	var out []string
	for _, m := range p.meldungen {
		out = append(out, m["bioHashKey"]+" "+m["wallet"])
	}
	return out
}

func proofTestKey(i int) string { return fmt.Sprintf("0x%064x", i) }

// Nr. 228: Der Proof-Server steht nur im internen Netz. Die Meldung muss ihn
// dort erreichen, mit Dienstzugang.
func TestProofSync_ErreichtProofServerImInternenNetz(t *testing.T) {
	p := neueProofAttrappe(t)
	w := distTestAddr(0x7b01)
	if versucht, err := notifyProofServer(proofTestKey(1), w); !versucht || err != nil {
		t.Fatalf("Meldung: versucht %t, Fehler %v", versucht, err)
	}
	if got := p.paare(); len(got) != 1 || got[0] != proofTestKey(1)+" "+w {
		t.Fatalf("angekommen: %v", got)
	}
}

// Missbrauch: Ein Proof-Server, der weiterleitet, bekommt den Dienstzugang
// nicht zu einem Dritten getragen, und die Meldung gilt als gescheitert.
func TestProofSync_FolgtKeinerWeiterleitung(t *testing.T) {
	var dritter int
	ziel := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { dritter++ }))
	defer ziel.Close()
	um := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, ziel.URL+"/store-bio", http.StatusTemporaryRedirect)
	}))
	defer um.Close()
	t.Setenv("PROOF_SERVER_URLS", um.URL)
	t.Setenv("CHAIN_SERVICE_TOKEN", "geheim")
	if _, err := notifyProofServer(proofTestKey(1), distTestAddr(0x7b01)); err == nil {
		t.Error("eine Weiterleitung gilt als Erfolg")
	}
	if dritter != 0 {
		t.Errorf("%d Anfragen beim Dritten", dritter)
	}
}

// Der Proof-Server nimmt nur keccak256; ein roher dezimaler Hash aus der
// Warteschlange wird umgerechnet, alles andere bleibt, wie es ist.
func TestProofSync_Schluessel(t *testing.T) {
	soll, err := computeBioHashKeyFromBioHash("12345")
	if err != nil {
		t.Fatal(err)
	}
	for ein, aus := range map[string]string{"12345": soll, soll: soll, proofTestKey(7): proofTestKey(7), "kaputt": "kaputt", "": ""} {
		if got := proofSyncSchluessel(ein); got != aus {
			t.Errorf("proofSyncSchluessel(%q) = %q, erwartet %q", ein, got, aus)
		}
	}
	p := neueProofAttrappe(t)
	if _, err := notifyProofServer("12345", distTestAddr(0x7b01)); err != nil {
		t.Fatal(err)
	}
	if got := p.paare(); len(got) != 1 || !strings.HasPrefix(got[0], soll+" ") {
		t.Fatalf("angekommen: %v, erwartet %s", got, soll)
	}
}

func proofUmzuege(cs *ChainState, e ...umzugErledigt) {
	cs.umzugReg.Store((&umzugRegister{Erledigt: e}).fertig())
}

// Nach einem Umzug wird die heutige Wallet gemeldet. Ein Umzug von vor dem
// Eintrag gehoert jemand anderem.
func TestProofSync_WalletNachUmzug(t *testing.T) {
	cs := newTestState()
	a, b, c := distTestAddr(0x7b0a), distTestAddr(0x7b0b), distTestAddr(0x7b0c)
	proofUmzuege(cs, umzugErledigt{Nullifier: "1", Alt: a, Neu: b, Am: 100}, umzugErledigt{Nullifier: "1", Alt: b, Neu: c, Am: 200}, umzugErledigt{Nullifier: "2", Alt: c, Neu: a, Am: 150})
	for _, f := range []struct {
		w    string
		seit int64
		soll string
	}{
		{a, 50, c}, {strings.ToUpper(a[2:]), 50, strings.ToLower(a[2:])}, {a, 100, c}, {a, 101, a}, {b, 150, c}, {b, 201, b}, {c, 10, a}, {c, 200, c}, {a, 0, c},
	} {
		if got := cs.proofSyncWallet(f.w, f.seit); got != f.soll {
			t.Errorf("proofSyncWallet(%s, %d) = %s, erwartet %s", f.w, f.seit, got, f.soll)
		}
	}
}

func proofSchlangeLeeren(t *testing.T, cs *ChainState) {
	t.Helper()
	leeren := func() {
		if _, err := cs.db.Exec(`DELETE FROM proof_server_sync_queue; DELETE FROM bio_hashes; DELETE FROM nullifiers`); err != nil {
			t.Errorf("Aufraeumen: %v", err)
		}
	}
	leeren()
	t.Cleanup(leeren)
}

func proofSchlange(t *testing.T, cs *ChainState) map[string]string {
	t.Helper()
	rows, err := cs.db.Query(`SELECT bio_hash_key, wallet_address FROM proof_server_sync_queue`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k, w string
		if err := rows.Scan(&k, &w); err != nil {
			t.Fatal(err)
		}
		out[k] = w
	}
	return out
}

// Ein Eintrag ueber der Grenze wird weiter versucht, nach den anderen, und
// geht mit dem ersten Erfolg. So holt der Knoten auch nach, was frueher
// aufgegeben war.
func TestProofSync_GibtNieAuf_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	proofSchlangeLeeren(t, cs)
	p := neueProofAttrappe(t)
	alt, neu := distTestAddr(0x7b10), distTestAddr(0x7b11)
	if _, err := cs.db.Exec(`INSERT INTO proof_server_sync_queue (bio_hash_key, wallet_address, attempts, created_at, next_retry_at, dead)
		VALUES ($1, $2, 25, NOW() - INTERVAL '30 days', 0, TRUE), ($3, $4, 1, NOW(), 0, FALSE)`, proofTestKey(1), alt, proofTestKey(2), neu); err != nil {
		t.Fatal(err)
	}
	p.antwort = func(m map[string]string) int {
		if m["wallet"] == alt {
			return 503
		}
		return 200
	}
	RetryProofServerSyncQueue(cs)
	if got := p.paare(); len(got) != 2 || got[0] != proofTestKey(2)+" "+neu || got[1] != proofTestKey(1)+" "+alt {
		t.Fatalf("Meldungen %v, erwartet erst den neuen, dann den alten Eintrag", got)
	}
	if rest := proofSchlange(t, cs); len(rest) != 1 || rest[proofTestKey(1)] != alt {
		t.Fatalf("Warteschlange nach dem Fehlschlag: %v", rest)
	}
	RetryProofServerSyncQueue(cs)
	if n := len(p.paare()); n != 2 {
		t.Fatalf("vor Ablauf der Wartezeit erneut gemeldet (%d Meldungen)", n)
	}
	p.antwort = func(map[string]string) int { return 200 }
	if _, err := cs.db.Exec(`UPDATE proof_server_sync_queue SET next_retry_at = 0`); err != nil {
		t.Fatal(err)
	}
	RetryProofServerSyncQueue(cs)
	if rest := proofSchlange(t, cs); len(rest) != 0 {
		t.Fatalf("Warteschlange nach dem Erfolg: %v", rest)
	}
}

// Nach einem Umzug meldet die Wiederholung die neue Wallet.
func TestProofSync_WiederholungNachUmzug_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	proofSchlangeLeeren(t, cs)
	p := neueProofAttrappe(t)
	a, b := distTestAddr(0x7b20), distTestAddr(0x7b21)
	jetzt := time.Now().Unix()
	if _, err := cs.db.Exec(`INSERT INTO proof_server_sync_queue (bio_hash_key, wallet_address, created_at) VALUES ($1, $2, NOW() - INTERVAL '2 hours'), ($3, $2, NOW())`, proofTestKey(1), a, proofTestKey(2)); err != nil {
		t.Fatal(err)
	}
	proofUmzuege(cs, umzugErledigt{Nullifier: "1", Alt: a, Neu: b, Am: jetzt - 3600})
	RetryProofServerSyncQueue(cs)
	if got := p.paare(); len(got) != 2 || got[0] != proofTestKey(1)+" "+b || got[1] != proofTestKey(2)+" "+a {
		t.Fatalf("Meldungen %v", got)
	}
}

// Kennt der Proof-Server weniger Menschen als die Kette, reiht der Abgleich
// die Fehlenden ein: nur Menschen, unter ihrer heutigen Wallet, hoechstens
// einmal am Tag.
func TestProofSync_Abgleich_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	proofSchlangeLeeren(t, cs)
	neueProofAttrappe(t)
	mensch, alt, neu, keiner := distTestAddr(0x7b30), distTestAddr(0x7b31), distTestAddr(0x7b32), distTestAddr(0x7b33)
	seedConcurrentTestAccount(t, cs, mensch, 1, 0)
	seedConcurrentTestAccount(t, cs, neu, 1, 0)
	proofUmzuege(cs, umzugErledigt{Nullifier: "2", Alt: alt, Neu: neu, Am: time.Now().Unix()})
	for i, w := range []string{mensch, alt, keiner} {
		if _, err := cs.db.Exec(`INSERT INTO bio_hashes (hash, wallet_address, created_at) VALUES ($1, $2, NOW() - INTERVAL '1 day')`, proofTestKey(i+1), w); err != nil {
			t.Fatal(err)
		}
	}
	for i, w := range []string{mensch, neu} {
		if _, err := cs.db.Exec(`INSERT INTO nullifiers (nullifier, wallet_address) VALUES ($1, $2)`, fmt.Sprint("proofsync-", i), w); err != nil {
			t.Fatal(err)
		}
	}
	a := &APIServer{state: cs}
	stand := func(s map[string]interface{}) { a.proofServerStatus = s }
	leer := func(wann string) {
		t.Helper()
		if s := proofSchlange(t, cs); len(s) != 0 {
			t.Fatalf("%s: eingereiht %v", wann, s)
		}
	}
	stand(nil)
	a.proofServerAbgleich()
	leer("ohne Antwort des Proof-Servers")
	stand(map[string]interface{}{"bio_hash_count": nil})
	a.proofServerAbgleich()
	leer("ohne Zahl")
	stand(map[string]interface{}{"bio_hash_count": float64(2)})
	a.proofServerAbgleich()
	leer("alle bekannt")
	stand(map[string]interface{}{"bio_hash_count": float64(1)})
	t.Setenv("CHAIN_SERVICE_TOKEN", "")
	a.proofServerAbgleich()
	leer("ohne Dienstzugang")
	t.Setenv("CHAIN_SERVICE_TOKEN", "geheim")
	a.proofServerAbgleich()
	if s := proofSchlange(t, cs); len(s) != 2 || s[proofTestKey(1)] != mensch || s[proofTestKey(2)] != neu {
		t.Fatalf("eingereiht: %v", s)
	}
	if faellig := cs.LoadProofServerSyncQueue(); len(faellig) != 2 {
		t.Fatalf("faellig: %v", faellig)
	}
	RetryProofServerSyncQueue(cs)
	leer("nach der Meldung")
	a.proofServerAbgleich()
	leer("zweiter Durchgang am selben Tag")
	a.proofAbgleichAb = time.Now().Add(-time.Second)
	a.proofServerAbgleich()
	if s := proofSchlange(t, cs); len(s) != 2 {
		t.Fatalf("nach dem Abstand: %v", s)
	}
}

// Mehr Eintraege als eine Seite: Jeder kommt genau einmal dran, und was schon
// in der Warteschlange steht, bleibt, wie es ist.
func TestProofSync_AbgleichSeiten_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	proofSchlangeLeeren(t, cs)
	mensch := distTestAddr(0x7b40)
	seedConcurrentTestAccount(t, cs, mensch, 1, 0)
	n := 2*proofAbgleichSeite + 1
	if _, err := cs.db.Exec(`INSERT INTO bio_hashes (hash, wallet_address) SELECT '0x' || lpad(to_hex(i), 64, '0'), $1 FROM generate_series(1, $2::int) i`, mensch, n); err != nil {
		t.Fatal(err)
	}
	if _, err := cs.db.Exec(`INSERT INTO proof_server_sync_queue (bio_hash_key, wallet_address, attempts, next_retry_at) VALUES ($1, 'alt', 7, 9999999999)`, proofTestKey(3)); err != nil {
		t.Fatal(err)
	}
	neu, err := cs.proofSyncNachreihen()
	if err != nil || neu != n-1 {
		t.Fatalf("eingereiht %d (%v), erwartet %d", neu, err, n-1)
	}
	s := proofSchlange(t, cs)
	if len(s) != n || s[proofTestKey(3)] != "alt" || s[proofTestKey(n)] != mensch {
		t.Fatalf("Warteschlange: %d Zeilen, die bestehende %q", len(s), s[proofTestKey(3)])
	}
}
