package keeper

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lib/pq"
)

// proofAttrappe: ein Proof-Server auf 127.0.0.1, also unter einer privaten
// Adresse wie im Betrieb. antwort bestimmt den Status je Meldung, fehler den
// Grund, den jede Ablehnung nennt.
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
		if status != 200 && status != 204 {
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

// proofMensch: ein Mensch der Kette mit seinem Hash, ohne Nullifier in
// bio_hashes, wenn alt.
func proofMensch(t *testing.T, cs *ChainState, hash, nullifier, wallet string, alt bool) {
	t.Helper()
	inDerKette, err := canonicalNullifier(nullifier)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cs.db.Exec(`INSERT INTO nullifiers (nullifier, wallet_address) VALUES ($1, $2)`, inDerKette, wallet); err != nil {
		t.Fatal(err)
	}
	seedConcurrentTestAccount(t, cs, wallet, 1, 0)
	if alt {
		nullifier = ""
	}
	if err := cs.SaveBioHash(hash, wallet, nullifier); err != nil {
		t.Fatal(err)
	}
}

// proofUmzug vollzieht einen Umzug, wie ihn ein Block vollzieht.
func proofUmzug(t *testing.T, cs *ChainState, nullifier, alt, neu string, am int64) {
	t.Helper()
	cs.mu.Lock()
	defer cs.mu.Unlock()
	if err := cs.umzugVollziehenLocked(context.Background(), nullifier, alt, neu, am); err != nil {
		t.Fatal(err)
	}
}

func proofSchlangeLeeren(t *testing.T, cs *ChainState) {
	t.Helper()
	leeren := func() {
		if _, err := cs.db.Exec(`DELETE FROM proof_server_sync_queue; DELETE FROM bio_hashes; DELETE FROM nullifiers; DELETE FROM chain_config WHERE key = '` + umzugKonfigSchluessel + `'`); err != nil {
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

// Gemeldet wird jeder Hash unter der Wallet, die sein Mensch heute hat, auch
// wenn dieselbe Wallet nacheinander zweien gehoerte und die Umzuege im Register
// in anderer Folge stehen als in den Bloecken. Was dort laengst vergessen ist,
// zaehlt genauso. Der Mensch kann vor oder nach dem Einreihen umziehen.
func TestProofSync_WalletNachUmzug_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	proofSchlangeLeeren(t, cs)
	p := neueProofAttrappe(t)
	a, b, c, d, e := distTestAddr(0x7b20), distTestAddr(0x7b21), distTestAddr(0x7b22), distTestAddr(0x7b23), distTestAddr(0x7b24)
	jetzt := time.Now().Unix()
	proofMensch(t, cs, proofTestKey(1), "101", a, false)
	proofMensch(t, cs, proofTestKey(2), "0x66", c, false) // 102, wie es die App schicken kann
	proofMensch(t, cs, proofTestKey(3), "103", d, false)
	// 1 zieht von a nach b, danach 2 von c nach a, mit aelterer Bescheinigung.
	proofUmzug(t, cs, "101", a, b, jetzt)
	proofUmzug(t, cs, "102", c, a, jetzt-600)
	if u := cs.umzugRegisterJetzt().Erledigt; len(u) != 2 || u[0].Nullifier != "102" {
		t.Fatalf("Register: %+v", u)
	}
	if n, err := cs.proofSyncNachreihen(); err != nil || n != 3 {
		t.Fatalf("eingereiht %d, %v", n, err)
	}
	proofUmzug(t, cs, "103", d, e, jetzt)
	cs.umzugReg.Store((&umzugRegister{}).fertig())
	RetryProofServerSyncQueue(cs)
	got := p.paare()
	slices.Sort(got)
	if soll := []string{proofTestKey(1) + " " + b, proofTestKey(2) + " " + a, proofTestKey(3) + " " + e}; !slices.Equal(got, soll) {
		t.Fatalf("gemeldet %v, erwartet %v", got, soll)
	}
}

// Zeilen von vor der Spalte bekommen den Nullifier des Menschen nachgetragen,
// der heute unter ihrer Wallet steht, aber nur, wenn sicher ist, dass er
// gemeint ist: kein Umzug an dieser Wallet, und von mehreren Zeilen die
// juengste. Vorhandenes bleibt. Zeilen mit Umzug bleiben ohne Menschen, auch
// wenn das Register den Umzug vergessen hat und der naechste Prozess nachtraegt.
func TestProofSync_NullifierNachtragen_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	proofSchlangeLeeren(t, cs)
	w := func(i int) string { return distTestAddr(0x7b70 + i) }
	proofMensch(t, cs, proofTestKey(1), "101", w(1), true)
	proofMensch(t, cs, proofTestKey(2), "102", w(2), true)
	proofMensch(t, cs, proofTestKey(4), "104", w(4), true)
	proofMensch(t, cs, proofTestKey(7), "107", w(7), false)
	jetzt := time.Now().Unix()
	proofUmzug(t, cs, "102", w(2), w(3), jetzt) // w3 bezogen, w2 verlassen
	proofMensch(t, cs, proofTestKey(5), "105", w(2), true)
	proofMensch(t, cs, proofTestKey(10), "110", w(8), false)
	proofUmzug(t, cs, "110", w(8), w(9), jetzt) // bringt seinen Nullifier mit
	if _, err := cs.db.Exec(`UPDATE bio_hashes SET wallet_address = upper(wallet_address) WHERE hash = ANY($1)`, pq.Array([]string{proofTestKey(1), proofTestKey(2)})); err != nil {
		t.Fatal(err)
	}
	for _, k := range []struct {
		hash, wallet, zeit string
	}{
		{proofTestKey(3), w(3), "NOW()"},                                      // wer unter w3 steht, kam durch Umzug
		{proofTestKey(6), w(6), "NOW()"},                                      // kein Mensch der Kette
		{proofTestKey(8), w(7), "NOW() + INTERVAL '1 hour'"},                  // w7 hat schon seine Zeile
		{proofTestKey(9), strings.ToUpper(w(4)), "NOW() - INTERVAL '1 hour'"}, // aeltere Zeile von w4
	} {
		if _, err := cs.db.Exec(`INSERT INTO bio_hashes (hash, wallet_address, created_at) VALUES ($1, $2, `+k.zeit+`)`, k.hash, k.wallet); err != nil {
			t.Fatal(err)
		}
	}
	stand := func() map[int]string {
		out := map[int]string{}
		for i := 1; i <= 10; i++ {
			var n sql.NullString
			if err := cs.db.QueryRow(`SELECT nullifier FROM bio_hashes WHERE hash = $1`, proofTestKey(i)).Scan(&n); err != nil {
				t.Fatal(err)
			}
			if n.Valid {
				out[i] = n.String
			}
		}
		return out
	}
	soll := map[int]string{1: "101", 2: "", 3: "", 4: "104", 5: "", 7: "107", 10: "110"}
	for _, lauf := range []string{"erster Prozess", "naechster Prozess, Umzug vergessen"} {
		a := &APIServer{state: cs}
		a.proofNullifierNachtragen()
		if got := stand(); !maps.Equal(got, soll) {
			t.Fatalf("%s: nachgetragen %v, erwartet %v", lauf, got, soll)
		}
		if !a.proofAbgleich.nachgetragen {
			t.Errorf("%s: gilt nicht als erledigt", lauf)
		}
		cs.umzugReg.Store((&umzugRegister{}).fertig())
	}
	if n, err := cs.proofSyncNachreihen(); err != nil || n != 4 {
		t.Errorf("eingereiht %d (%v), erwartet nur die vier mit Menschen", n, err)
	}
}

// Nachgetragen wird einmal je Prozess. Ist die Datenbank gestoert, kommt es in
// der naechsten Runde wieder.
func TestProofSync_NachtragenNachFehler_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	proofSchlangeLeeren(t, cs)
	mensch := distTestAddr(0x7b7a)
	proofMensch(t, cs, proofTestKey(1), "101", mensch, true)
	a := &APIServer{state: cs}
	proofOhneTabelle(t, cs, "nullifiers", a.proofNullifierNachtragen)
	if a.proofAbgleich.nachgetragen {
		t.Fatal("ein Fehler gilt als erledigt")
	}
	a.proofNullifierNachtragen()
	if n, err := cs.proofSyncNachreihen(); err != nil || n != 1 || !a.proofAbgleich.nachgetragen {
		t.Fatalf("eingereiht %d, %v", n, err)
	}
	// Danach laeuft es in diesem Prozess nicht noch einmal.
	if _, err := cs.db.Exec(`UPDATE bio_hashes SET nullifier = NULL`); err != nil {
		t.Fatal(err)
	}
	a.proofNullifierNachtragen()
	var leer bool
	if err := cs.db.QueryRow(`SELECT nullifier IS NULL FROM bio_hashes`).Scan(&leer); err != nil || !leer {
		t.Errorf("noch einmal nachgetragen (%v)", err)
	}
}

// proofOhneTabelle: f laeuft, waehrend die Tabelle fehlt.
func proofOhneTabelle(t *testing.T, cs *ChainState, tabelle string, f func()) {
	t.Helper()
	umbenennen := func(von, nach string) {
		if _, err := cs.db.Exec(`ALTER TABLE ` + von + ` RENAME TO ` + nach); err != nil {
			t.Error(err)
		}
	}
	umbenennen(tabelle, tabelle+"_weg")
	defer umbenennen(tabelle+"_weg", tabelle)
	f()
}

// Beide Wege der Registrierung geben den Nullifier mit, den sie beansprucht
// haben.
func TestProofSync_RegistrierungNenntDenNullifier(t *testing.T) {
	b := functionBodyFromSource(t, "register.go", "func (a *APIServer) registerOnV7(")
	if alle, mit := strings.Count(b, "a.state.SaveBioHash("), strings.Count(b, "ioHashKey, wallet, effectiveNullifier)"); alle != 2 || mit != 2 {
		t.Errorf("SaveBioHash steht %d-mal da, davon %d-mal mit dem Nullifier; erwartet 2 und 2", alle, mit)
	}
}

// Ein Nullifier, der sich nicht lesen laesst, kostet nicht den Hash.
func TestProofSync_HashOhneNullifier_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	proofSchlangeLeeren(t, cs)
	w := distTestAddr(0x7b7b)
	for i, n := range []string{"", "kaputt", "-1"} {
		if err := cs.SaveBioHash(proofTestKey(i), w, n); err != nil {
			t.Fatal(err)
		}
		var leer bool
		if err := cs.db.QueryRow(`SELECT nullifier IS NULL FROM bio_hashes WHERE hash = $1 AND wallet_address = $2`, proofTestKey(i), w).Scan(&leer); err != nil || !leer {
			t.Errorf("%q: leer %t, %v", n, leer, err)
		}
	}
}

// Kennt der Proof-Server weniger Menschen als die Kette, reiht der Abgleich
// ein: nur Menschen, und gemeldet unter ihrer heutigen Wallet. Danach ruht er.
func TestProofSync_Abgleich_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	proofSchlangeLeeren(t, cs)
	p := neueProofAttrappe(t)
	mensch, alt, neu := distTestAddr(0x7b30), distTestAddr(0x7b31), distTestAddr(0x7b32)
	proofMensch(t, cs, proofTestKey(1), "101", mensch, false)
	proofMensch(t, cs, proofTestKey(2), "102", alt, false)
	proofUmzug(t, cs, "102", alt, neu, time.Now().Unix())
	// Diesen Nullifier kennt die Kette nicht, und dieser Hash hat keinen.
	for i, n := range []string{"103", ""} {
		if err := cs.SaveBioHash(proofTestKey(3+i), mensch, n); err != nil {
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
// in der Warteschlange steht, bleibt, wie es ist. Ein Schluessel in falscher
// Form auf einer vollen Seite beendet den Durchgang nicht.
func TestProofSync_AbgleichSeiten_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	proofSchlangeLeeren(t, cs)
	mensch := distTestAddr(0x7b40)
	n := 2*proofAbgleichSeite + 1
	if _, err := cs.db.Exec(`INSERT INTO nullifiers (nullifier, wallet_address) VALUES ('101', $1)`, mensch); err != nil {
		t.Fatal(err)
	}
	if _, err := cs.db.Exec(`INSERT INTO bio_hashes (hash, wallet_address, nullifier) SELECT '0x' || lpad(to_hex(i), 64, '0'), $1, '101' FROM generate_series(1, $2::int) i`, mensch, n); err != nil {
		t.Fatal(err)
	}
	if _, err := cs.db.Exec(`INSERT INTO proof_server_sync_queue (bio_hash_key, wallet_address, attempts, next_retry_at) VALUES ($1, 'alt', 7, 9999999999)`, proofTestKey(3)); err != nil {
		t.Fatal(err)
	}
	if _, err := cs.db.Exec(`UPDATE bio_hashes SET hash = hash || '-' WHERE hash = $1`, proofTestKey(5)); err != nil {
		t.Fatal(err)
	}
	neu, err := cs.proofSyncNachreihen()
	if err != nil || neu != n-2 {
		t.Fatalf("eingereiht %d (%v), erwartet %d", neu, err, n-2)
	}
	s := proofSchlange(t, cs)
	if len(s) != n-1 || s[proofTestKey(3)] != "alt" || s[proofTestKey(n)] != mensch {
		t.Fatalf("Warteschlange: %d Zeilen, die bestehende %q", len(s), s[proofTestKey(3)])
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
	proofMensch(t, cs, proofTestKey(1), "101", alt, false)
	proofMensch(t, cs, proofTestKey(2), "102", dritter, false)
	proofUmzug(t, cs, "101", alt, neu, time.Now().Unix())
	if n, err := cs.proofSyncNachreihen(); err != nil || n != 2 {
		t.Fatalf("eingereiht %d, %v", n, err)
	}
	RetryProofServerSyncQueue(cs)
	if got := p.paare(); len(got) != 2 || !slices.Contains(got, proofTestKey(1)+" "+neu) {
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

// Schliesst ein Durchgang die Luecke nicht, wird der Abstand laenger, aber
// nicht ohne Grenze. Verliert der Proof-Server Menschen, gilt wieder der
// kurze.
func TestProofSync_AbstandWaechst_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	proofSchlangeLeeren(t, cs)
	neueProofAttrappe(t)
	mensch := distTestAddr(0x7b90)
	proofMensch(t, cs, proofTestKey(1), "101", mensch, false)
	if _, err := cs.db.Exec(`INSERT INTO nullifiers (nullifier, wallet_address) SELECT 'proofsync-' || i, $1 || i FROM generate_series(1, 8) i`, mensch); err != nil {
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
// Warteschlange, weder ueber den Abgleich noch gleich nach der Registrierung:
// Sonst schluege die Anzeige fuer immer an, und jeder koennte das ausloesen.
// Ein roher dezimaler Hash ist umrechenbar und kommt hinein.
func TestProofSync_KaputteSchluessel_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	proofSchlangeLeeren(t, cs)
	p := neueProofAttrappe(t)
	p.antwort = func(map[string]string) int { return 503 }
	mensch := distTestAddr(0x7ba0)
	proofMensch(t, cs, "12345", "101", mensch, false)
	kaputt := []string{"kaputt", "0x12", "", " 12345", "-5", strings.Repeat("9", 79), proofTestKey(1) + "00", proofTestKey(1)[:65] + "g", proofTestKey(1) + "\n"}
	for _, k := range kaputt {
		if err := cs.SaveBioHash(k, mensch, "101"); err != nil {
			t.Fatal(err)
		}
	}
	if n, err := cs.proofSyncNachreihen(); err != nil || n != 1 {
		t.Fatalf("eingereiht %d, %v", n, err)
	}
	vorher := proofSyncFehlgeschl.Load()
	for _, k := range kaputt {
		notifyProofServerWithRetryQueue(cs, k, mensch)
	}
	if s := proofSchlange(t, cs); len(s) != 1 || s["12345"] != mensch || len(p.paare()) != 0 {
		t.Fatalf("Warteschlange: %v, gemeldet: %v", s, p.paare())
	}
	if n := proofSyncFehlgeschl.Load() - vorher; n != int64(len(kaputt)) {
		t.Errorf("%d Fehlschlaege gezaehlt, erwartet %d", n, len(kaputt))
	}
	notifyProofServerWithRetryQueue(cs, proofTestKey(1), mensch)
	if s := proofSchlange(t, cs); s[proofTestKey(1)] != mensch {
		t.Fatalf("ein gueltiger Schluessel fehlt nach dem Fehlschlag: %v", s)
	}
}

// Ist die Datenbank gestoert, gilt der Durchgang nicht als gemacht und kommt
// in der naechsten Runde wieder.
func TestProofSync_AbgleichNachFehler_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	proofSchlangeLeeren(t, cs)
	neueProofAttrappe(t)
	mensch := distTestAddr(0x7bb0)
	proofMensch(t, cs, proofTestKey(1), "101", mensch, false)
	a := &APIServer{state: cs, proofServerStatus: map[string]interface{}{"bio_hash_count": float64(0)}}
	for _, tabelle := range []string{"bio_hashes", "nullifiers"} {
		proofOhneTabelle(t, cs, tabelle, a.proofServerAbgleich)
		if s := proofSchlange(t, cs); len(s) != 0 || !a.proofAbgleich.zuletzt.IsZero() {
			t.Fatalf("ohne %s: eingereiht %v, letzter Durchgang %s", tabelle, s, a.proofAbgleich.zuletzt)
		}
	}
	a.proofServerAbgleich()
	if s := proofSchlange(t, cs); s[proofTestKey(1)] != mensch {
		t.Fatalf("danach: %v", s)
	}
}

// Eine Runde traegt nach, gleicht ab und meldet, alles in einem Zug. Die
// Schleife ruft sie auf.
func TestProofSync_Runde_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	proofSchlangeLeeren(t, cs)
	p := neueProofAttrappe(t)
	mensch := distTestAddr(0x7bc0)
	proofMensch(t, cs, proofTestKey(1), "101", mensch, true)
	a := &APIServer{state: cs, proofServerStatus: map[string]interface{}{"bio_hash_count": float64(0)}}
	a.proofServerRunde()
	if got := p.paare(); len(got) != 1 || got[0] != proofTestKey(1)+" "+mensch {
		t.Fatalf("gemeldet: %v", got)
	}
	src, err := os.ReadFile("api.go")
	if err != nil {
		t.Fatal(err)
	}
	if _, schleife, ok := strings.Cut(string(src), `SafeGoroutine("RetryProofServerSyncQueue-loop", func() {`); !ok || !strings.Contains(schleife[:min(len(schleife), 700)], "\n\t\t\tSafeCall(\"proofServerRunde\", s.proofServerRunde)\n") {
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
