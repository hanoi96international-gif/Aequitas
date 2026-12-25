package keeper

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// proofAttrappe: ein Proof-Server auf 127.0.0.1, also unter einer privaten
// Adresse wie im Betrieb. antwort bestimmt den Status je Meldung, fehler den
// Grund, den ein 409 nennt.
type proofAttrappe struct {
	mu        sync.Mutex
	meldungen []map[string]string
	antwort   func(m map[string]string) int
	fehler    string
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
		fehler := p.fehler
		p.mu.Unlock()
		w.WriteHeader(status)
		if status == 409 {
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"success": false, "error": fehler})
		}
	}))
	t.Cleanup(srv.Close)
	t.Setenv("PROOF_SERVER_URLS", srv.URL)
	t.Setenv("PROOF_SERVER_URL", "")
	t.Setenv("CHAIN_SERVICE_TOKEN", "geheim")
	return p
}

// wieBioStore laesst die Attrappe antworten wie addBioHash des Proof-Servers:
// ein Hash je Wallet und eine Wallet je Hash. Sie fuehrt bekannt fort.
func (p *proofAttrappe) wieBioStore(bekannt map[string]string) {
	p.antwort = func(m map[string]string) int {
		k, w := m["bioHashKey"], m["wallet"]
		if alt, ok := bekannt[k]; ok {
			if alt == w {
				return 200
			}
			p.fehler = "bio_hash_already_registered"
			return 409
		}
		for _, x := range bekannt {
			if x == w {
				p.fehler = "wallet_already_registered"
				return 409
			}
		}
		bekannt[k] = w
		return 200
	}
}

// paare: die gemeldeten Paare "Schluessel Wallet" in der Folge der Meldungen.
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
// ein: nur Menschen, und gemeldet unter ihrer heutigen Wallet. Danach ruht er.
func TestProofSync_Abgleich_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	proofSchlangeLeeren(t, cs)
	p := neueProofAttrappe(t)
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
	if s := proofSchlange(t, cs); len(s) != 2 || s[proofTestKey(1)] != mensch || s[proofTestKey(2)] != alt {
		t.Fatalf("eingereiht: %v", s)
	}
	if faellig := cs.LoadProofServerSyncQueue(); len(faellig) != 2 {
		t.Fatalf("faellig: %v", faellig)
	}
	RetryProofServerSyncQueue(cs)
	leer("nach der Meldung")
	if got := p.paare(); len(got) != 2 || !slices.Contains(got, proofTestKey(1)+" "+mensch) || !slices.Contains(got, proofTestKey(2)+" "+neu) {
		t.Fatalf("gemeldet: %v", got)
	}
	a.proofServerAbgleich()
	leer("zweiter Durchgang am selben Tag")
	a.proofAbgleich.zuletzt = time.Now().Add(-proofAbgleichAbstand)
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

// bio_hashes mit bekannter Zeit: der Mensch steht seit seit unter w.
func proofBioHash(t *testing.T, cs *ChainState, k, w string, seit int64) {
	t.Helper()
	if _, err := cs.db.Exec(`INSERT INTO bio_hashes (hash, wallet_address, created_at) VALUES ($1, $2, to_timestamp($3::bigint)::timestamp)`, k, w, seit); err != nil {
		t.Fatal(err)
	}
}

// Schon gemeldet und danach umgezogen: Der Proof-Server fuehrt den Hash unter
// der alten Wallet und antwortet 409. Der Hash ist bekannt, die Meldung ist
// damit erledigt und bleibt nicht als Daueralarm stehen. Ein 409, weil die
// Wallet vergeben ist, heisst das Gegenteil und bleibt.
func TestProofSync_NachUmzugSchonBekannt_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	proofSchlangeLeeren(t, cs)
	p := neueProofAttrappe(t)
	alt, neu, dritter := distTestAddr(0x7b50), distTestAddr(0x7b51), distTestAddr(0x7b52)
	bekannt := map[string]string{proofTestKey(1): alt, proofTestKey(9): dritter}
	p.wieBioStore(bekannt)
	jetzt := time.Now().Unix()
	proofBioHash(t, cs, proofTestKey(1), alt, jetzt-7200)
	proofBioHash(t, cs, proofTestKey(2), dritter, jetzt-7200)
	seedConcurrentTestAccount(t, cs, neu, 1, 0)
	seedConcurrentTestAccount(t, cs, dritter, 1, 0)
	proofUmzuege(cs, umzugErledigt{Nullifier: "1", Alt: alt, Neu: neu, Am: jetzt - 3600})
	if n, err := cs.proofSyncNachreihen(); err != nil || n != 2 {
		t.Fatalf("eingereiht %d, %v", n, err)
	}
	RetryProofServerSyncQueue(cs)
	if got := p.paare(); len(got) != 2 || got[0] != proofTestKey(1)+" "+neu {
		t.Fatalf("gemeldet: %v", got)
	}
	if rest := proofSchlange(t, cs); len(rest) != 1 || rest[proofTestKey(2)] != dritter {
		t.Fatalf("Warteschlange: %v, erwartet nur den unbekannten Hash", rest)
	}
	if bekannt[proofTestKey(1)] != alt {
		t.Fatalf("Proof-Server: %v", bekannt)
	}
}

// Missbrauch: Nur genau dieser Grund mit genau diesem Status zaehlt als
// bekannt. Alles andere bleibt ein Fehlschlag.
func TestProofSync_409OhneBekanntenHash(t *testing.T) {
	p := neueProofAttrappe(t)
	for _, f := range []struct {
		status int
		grund  string
	}{{409, ""}, {409, "wallet_already_registered"}, {409, "bio_hash_already_registered!"}, {403, "bio_hash_already_registered"}, {500, "bio_hash_already_registered"}, {204, ""}} {
		p.antwort, p.fehler = func(map[string]string) int { return f.status }, f.grund
		if _, err := notifyProofServer(proofTestKey(1), distTestAddr(0x7b01)); err == nil {
			t.Errorf("Status %d mit %q gilt als gemeldet", f.status, f.grund)
		}
	}
}

// Ein Umzug kann nach seiner Bescheinigung noch bis zu einem Tag warten. Wird
// der Mensch dazwischen eingereiht, gilt trotzdem die Zeit aus bio_hashes und
// damit die neue Wallet.
func TestProofSync_UmzugNachDemEinreihen_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	proofSchlangeLeeren(t, cs)
	p := neueProofAttrappe(t)
	alt, neu := distTestAddr(0x7b60), distTestAddr(0x7b61)
	jetzt := time.Now().Unix()
	seedConcurrentTestAccount(t, cs, alt, 1, 0)
	proofBioHash(t, cs, proofTestKey(1), alt, jetzt-86400)
	if n, err := cs.proofSyncNachreihen(); err != nil || n != 1 {
		t.Fatalf("eingereiht %d, %v", n, err)
	}
	proofUmzuege(cs, umzugErledigt{Nullifier: "1", Alt: alt, Neu: neu, Am: jetzt - 3600})
	RetryProofServerSyncQueue(cs)
	if got := p.paare(); len(got) != 1 || got[0] != proofTestKey(1)+" "+neu {
		t.Fatalf("gemeldet: %v, erwartet %s", got, neu)
	}
}

// bio_hashes haelt alte Umzuege fest, bevor das Register sie vergisst. Danach
// wird ein Hash nie der Wallet zugeschrieben, die inzwischen einem anderen
// Menschen gehoert, und ein zweiter Lauf aendert nichts.
func TestProofSync_UmzuegeFesthalten_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	proofSchlangeLeeren(t, cs)
	a, b, c, d := distTestAddr(0x7b70), distTestAddr(0x7b71), distTestAddr(0x7b72), distTestAddr(0x7b73)
	jetzt := time.Now().Unix()
	tag := func(n int64) int64 { return jetzt - n*86400 }
	// 1 zog von a nach b. 2 zog danach von c nach a. 3 registrierte sich
	// danach auf c und zog vor kurzem nach d.
	proofBioHash(t, cs, proofTestKey(1), a, tag(360))
	proofBioHash(t, cs, proofTestKey(2), strings.ToUpper(c), tag(359))
	proofBioHash(t, cs, proofTestKey(3), c, tag(250))
	alle := []umzugErledigt{{Nullifier: "1", Alt: a, Neu: b, Am: tag(300)}, {Nullifier: "2", Alt: c, Neu: a, Am: tag(280)}, {Nullifier: "3", Alt: c, Neu: d, Am: tag(10)}}
	proofUmzuege(cs, alle...)
	soll := map[string]string{proofTestKey(1): b, proofTestKey(2): a, proofTestKey(3): d}
	pruefen := func(wann string) {
		t.Helper()
		seite, err := cs.proofSyncSeite("")
		if err != nil || len(seite) != 3 {
			t.Fatalf("%s: %d Zeilen, %v", wann, len(seite), err)
		}
		for _, e := range seite {
			if got := cs.proofSyncWallet(e.Wallet, e.Seit); got != soll[e.BioHashKey] {
				t.Errorf("%s: %s steht unter %s, erwartet %s", wann, e.BioHashKey[64:], got, soll[e.BioHashKey])
			}
		}
	}
	pruefen("vorher")
	api := &APIServer{state: cs}
	api.proofUmzuegeFesthalten()
	pruefen("festgehalten")
	(&APIServer{state: cs}).proofUmzuegeFesthalten()
	pruefen("noch einmal nach einem Neustart")
	if w := cs.GetWalletByStoredBioHash(proofTestKey(3)); w != c {
		t.Errorf("junger Umzug schon festgehalten: %s", w)
	}
	proofUmzuege(cs, alle[2])
	pruefen("nach dem Vergessen")

	// Dieselbe Schleife uebernimmt spaeter, was inzwischen alt genug ist,
	// und fasst nichts zweimal an.
	api.proofAbgleich.festBis = tag(300)
	proofUmzuege(cs, umzugErledigt{Nullifier: "1", Alt: b, Neu: c, Am: tag(300)}, umzugErledigt{Nullifier: "2", Alt: a, Neu: d, Am: tag(200)})
	api.proofUmzuegeFesthalten()
	if x, y := cs.GetWalletByStoredBioHash(proofTestKey(1)), cs.GetWalletByStoredBioHash(proofTestKey(2)); x != b || y != d {
		t.Errorf("zweiter Lauf: %s und %s, erwartet %s und %s", x, y, b, d)
	}
}

// Die Zeiten stimmen auch, wenn die Datenbank nicht in UTC rechnet.
func TestProofSync_Zeitzone_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	proofSchlangeLeeren(t, cs)
	db, err := sql.Open("postgres", os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`SET TIME ZONE 'Asia/Tokyo'`); err != nil {
		t.Fatal(err)
	}
	vorher := cs.db
	cs.db = db
	defer func() { cs.db = vorher }()
	a, b := distTestAddr(0x7b80), distTestAddr(0x7b81)
	if err := cs.SaveBioHash(proofTestKey(1), a); err != nil {
		t.Fatal(err)
	}
	cs.QueueProofServerSync(proofTestKey(1), a, "x")
	cs.QueueProofServerSync(proofTestKey(2), a, "x")
	if _, err := db.Exec(`UPDATE proof_server_sync_queue SET next_retry_at = 0`); err != nil {
		t.Fatal(err)
	}
	jetzt := time.Now().Unix()
	seite, err := cs.proofSyncSeite("")
	if err != nil {
		t.Fatal(err)
	}
	alle := append(seite, cs.LoadProofServerSyncQueue()...)
	if len(alle) != 3 {
		t.Fatalf("%d Zeilen", len(alle))
	}
	for _, e := range alle {
		if e.Seit < jetzt-60 || e.Seit > jetzt+60 {
			t.Errorf("%s: %d s neben der Uhr", e.BioHashKey[64:], e.Seit-jetzt)
		}
	}
	am := jetzt - umzugFesthaltenNach - 86400
	if _, err := db.Exec(`UPDATE bio_hashes SET created_at = to_timestamp($1::bigint)::timestamp`, am-60); err != nil {
		t.Fatal(err)
	}
	proofUmzuege(cs, umzugErledigt{Nullifier: "1", Alt: a, Neu: b, Am: am})
	(&APIServer{state: cs}).proofUmzuegeFesthalten()
	if seite, err = cs.proofSyncSeite(""); err != nil || len(seite) != 1 || seite[0].Wallet != b || seite[0].Seit != am {
		t.Errorf("festgehalten: %+v, %v; erwartet %s seit %d", seite, err, b, am)
	}
}

// Schliesst ein Durchgang die Luecke nicht, wird der Abstand laenger, aber
// nicht ohne Grenze. Verliert der Proof-Server Menschen, gilt wieder der
// kurze.
func TestProofSync_AbstandWaechst_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	proofSchlangeLeeren(t, cs)
	neueProofAttrappe(t)
	mensch := distTestAddr(0x7b90)
	seedConcurrentTestAccount(t, cs, mensch, 1, 0)
	proofBioHash(t, cs, proofTestKey(1), mensch, time.Now().Unix())
	if _, err := cs.db.Exec(`INSERT INTO nullifiers (nullifier, wallet_address) SELECT 'proofsync-' || i, $1 || i FROM generate_series(1, 9) i`, mensch); err != nil {
		t.Fatal(err)
	}
	a := &APIServer{state: cs}
	// laeuft: ob der Abgleich so lange nach dem letzten Durchgang einreiht.
	laeuft := func(bekannt int, nach time.Duration) bool {
		t.Helper()
		if _, err := cs.db.Exec(`DELETE FROM proof_server_sync_queue`); err != nil {
			t.Fatal(err)
		}
		a.proofServerStatus = map[string]interface{}{"bio_hash_count": float64(bekannt)}
		a.proofAbgleich.zuletzt = time.Now().Add(-nach)
		a.proofServerAbgleich()
		return len(proofSchlange(t, cs)) == 1
	}
	const tag = 24 * time.Hour
	if !laeuft(8, 365*tag) {
		t.Fatal("der erste Durchgang fehlt")
	}
	for i, tage := range []time.Duration{1, 2, 4, 8, 16, 16, 16} {
		if laeuft(8, tage*tag-time.Minute) {
			t.Fatalf("Durchgang %d kam vor %d Tagen", i+2, tage)
		}
		if !laeuft(8, tage*tag+time.Minute) {
			t.Fatalf("Durchgang %d fehlt nach %d Tagen", i+2, tage)
		}
	}
	if laeuft(7, tag-time.Minute) {
		t.Error("nach einem Verlust ganz ohne Abstand")
	}
	a.proofAbgleich.versuche = 7
	if !laeuft(7, tag+time.Minute) {
		t.Error("nach einem Verlust gilt weiter der lange Abstand")
	}
	a.proofAbgleich.versuche = 7
	if laeuft(9, 365*tag) || a.proofAbgleich.versuche != 0 {
		t.Errorf("ohne Luecke: eingereiht oder %d Versuche", a.proofAbgleich.versuche)
	}
}

// Ein Schluessel, den der Proof-Server nie annimmt, kommt nicht in die
// Warteschlange. Ein roher dezimaler Hash ist umrechenbar und kommt hinein.
func TestProofSync_AbgleichOhneKaputteSchluessel_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	proofSchlangeLeeren(t, cs)
	mensch := distTestAddr(0x7ba0)
	seedConcurrentTestAccount(t, cs, mensch, 1, 0)
	for _, k := range []string{"12345", "kaputt", "0x12", proofTestKey(1) + "00", proofTestKey(1)[:65] + "g", proofTestKey(1) + "\n"} {
		proofBioHash(t, cs, k, mensch, time.Now().Unix())
	}
	if n, err := cs.proofSyncNachreihen(); err != nil || n != 1 {
		t.Fatalf("eingereiht %d, %v", n, err)
	}
	if s := proofSchlange(t, cs); s["12345"] != mensch {
		t.Fatalf("Warteschlange: %v", s)
	}
}

// Ist ein Konto nicht lesbar, heisst das nicht "kein Mensch": Der Durchgang
// bricht ab und kommt in der naechsten Runde wieder.
func TestProofSync_AbgleichKontoUnlesbar_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	proofSchlangeLeeren(t, cs)
	neueProofAttrappe(t)
	mensch := distTestAddr(0x7bb0)
	seedConcurrentTestAccount(t, cs, mensch, 1, 0)
	cs.accounts.Delete(mensch)
	proofBioHash(t, cs, proofTestKey(1), mensch, time.Now().Unix())
	if _, err := cs.db.Exec(`INSERT INTO nullifiers (nullifier, wallet_address) VALUES ('proofsync-1', $1)`, mensch); err != nil {
		t.Fatal(err)
	}
	umbenennen := func(von, nach string) {
		if _, err := cs.db.Exec(`ALTER TABLE ` + von + ` RENAME TO ` + nach); err != nil {
			t.Error(err)
		}
	}
	a := &APIServer{state: cs, proofServerStatus: map[string]interface{}{"bio_hash_count": float64(0)}}
	umbenennen("chain_accounts", "chain_accounts_weg")
	a.proofServerAbgleich()
	umbenennen("chain_accounts_weg", "chain_accounts")
	if s := proofSchlange(t, cs); len(s) != 0 || !a.proofAbgleich.zuletzt.IsZero() {
		t.Fatalf("eingereiht %v, letzter Durchgang %s", s, a.proofAbgleich.zuletzt)
	}
	a.proofServerAbgleich()
	if s := proofSchlange(t, cs); s[proofTestKey(1)] != mensch {
		t.Fatalf("danach: %v", s)
	}
}

// Eine Runde gleicht ab und meldet gleich danach. Die Schleife ruft sie auf.
func TestProofSync_Runde_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	proofSchlangeLeeren(t, cs)
	p := neueProofAttrappe(t)
	alt, neu := distTestAddr(0x7bc0), distTestAddr(0x7bc1)
	seedConcurrentTestAccount(t, cs, neu, 1, 0)
	jetzt := time.Now().Unix()
	proofBioHash(t, cs, proofTestKey(1), alt, jetzt-300*86400)
	proofUmzuege(cs, umzugErledigt{Nullifier: "1", Alt: alt, Neu: neu, Am: jetzt - 200*86400})
	if _, err := cs.db.Exec(`INSERT INTO nullifiers (nullifier, wallet_address) VALUES ('proofsync-1', $1)`, neu); err != nil {
		t.Fatal(err)
	}
	a := &APIServer{state: cs, proofServerStatus: map[string]interface{}{"bio_hash_count": float64(0)}}
	a.proofServerRunde()
	if got := p.paare(); len(got) != 1 || got[0] != proofTestKey(1)+" "+neu {
		t.Fatalf("gemeldet: %v", got)
	}
	if w := cs.GetWalletByStoredBioHash(proofTestKey(1)); w != neu {
		t.Errorf("Umzug nicht festgehalten: %s", w)
	}
	src, err := os.ReadFile("api.go")
	if err != nil {
		t.Fatal(err)
	}
	if _, schleife, ok := strings.Cut(string(src), `SafeGoroutine("RetryProofServerSyncQueue-loop", func() {`); !ok || !strings.Contains(schleife[:min(len(schleife), 700)], "\n\t\t\ts.proofServerRunde()\n") {
		t.Error("die Schleife in NewAPIServer ruft proofServerRunde nicht auf")
	}
}

// Nach dem Ende der Runde beginnt keine Meldung mehr; was offen ist, bleibt
// faellig.
func TestProofSync_RundeHatEinEnde_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	proofSchlangeLeeren(t, cs)
	p := neueProofAttrappe(t)
	p.antwort = func(map[string]string) int { time.Sleep(120 * time.Millisecond); return 503 }
	for i := 1; i <= 3; i++ {
		if _, err := cs.db.Exec(`INSERT INTO proof_server_sync_queue (bio_hash_key, wallet_address, attempts, next_retry_at) VALUES ($1, $2, 1, 0)`, proofTestKey(i), distTestAddr(0x7bd0+i)); err != nil {
			t.Fatal(err)
		}
	}
	proofSyncRunde(cs, time.Now().Add(100*time.Millisecond))
	if n := len(p.paare()); n != 1 {
		t.Fatalf("%d Meldungen, erwartet 1", n)
	}
	if rest := cs.LoadProofServerSyncQueue(); len(rest) != 2 {
		t.Fatalf("noch faellig: %d, erwartet 2", len(rest))
	}
}

// Zugangsdaten in PROOF_SERVER_URLS stehen in keinem Fehler (last_error, Log).
func TestProofSync_KeineZugangsdatenImFehler(t *testing.T) {
	t.Setenv("PROOF_SERVER_URL", "")
	t.Setenv("CHAIN_SERVICE_TOKEN", "geheimes-token")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(503) }))
	defer srv.Close()
	for _, ziel := range []string{strings.TrimPrefix(srv.URL, "http://"), "127.0.0.1:1", "127.0.0.1:kein-port", "[::1"} {
		t.Setenv("PROOF_SERVER_URLS", "http://nutzer:passwort@"+ziel)
		_, err := notifyProofServer(proofTestKey(1), distTestAddr(0x7b01))
		if err == nil {
			t.Fatalf("%s: kein Fehler", ziel)
		}
		for _, wort := range []string{"nutzer", "passwort", "geheimes-token"} {
			if strings.Contains(err.Error(), wort) {
				t.Errorf("%s: %q steht im Fehler: %v", ziel, wort, err)
			}
		}
	}
}
