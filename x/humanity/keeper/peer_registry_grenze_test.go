package keeper

import (
	"fmt"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Missbrauch: Wer viele Adressen anmeldet (oder ein Seed, der sie nennt),
// fuellt PeerRegistry hoechstens bis peerRegistryMax. Bekannte Adressen
// melden sich weiter; alte Eintraege raeumt der naechste neue weg, samt
// Signieradresse und MPC-Angabe.
func TestPeerRegistry_GrenzeUndAufraeumen(t *testing.T) {
	pr := &PeerRegistry{peers: make(map[string]time.Time)}
	for i := 0; i < peerRegistryMax+50; i++ {
		pr.RegisterWithMPC(fmt.Sprintf("https://p%d.invalid", i), fmt.Sprintf("0x%040x", i), true)
	}
	if n := len(pr.AllPeers()); n != peerRegistryMax {
		t.Fatalf("PeerRegistry haelt %d Adressen, Grenze %d", n, peerRegistryMax)
	}
	if !strings.Contains(strings.Join(pr.AllPeers(), " "), "https://p0.invalid") {
		t.Fatal("eine bekannte Adresse fehlt")
	}
	pr.Register("https://p0.invalid") // bekannt: meldet sich weiter
	pr.mu.Lock()
	gemeldet := pr.peers["https://p0.invalid"]
	pr.mu.Unlock()
	if time.Since(gemeldet) > time.Minute {
		t.Fatal("eine bekannte Adresse kann sich bei voller Liste nicht mehr melden")
	}

	// Alle bis auf p0 sind seit ueber peerVergessenNach still.
	pr.mu.Lock()
	for url := range pr.peers {
		if url != "https://p0.invalid" {
			pr.peers[url] = time.Now().Add(-peerVergessenNach - time.Minute)
		}
	}
	pr.mu.Unlock()
	pr.Register("https://neu.invalid")
	pr.mu.RLock()
	defer pr.mu.RUnlock()
	// p0 hat sich zuletzt ohne Adresse gemeldet, dabei faellt sein angelegtMit
	// weg (Pruefung von #729, N1a); Signieradresse und MPC-Angabe bleiben. Die
	// uebrigen 255 Eintraege hatten angelegtMit und sind weggeraeumt.
	if len(pr.peers) != 2 || len(pr.signingAddr) != 1 || len(pr.mpcReady) != 1 || len(pr.angelegtMit) != 0 {
		t.Fatalf("nach dem Aufraeumen: %d Adressen, %d Signieradressen, %d MPC-Angaben, %d angelegtMit -- erwartet 2, 1, 1, 0",
			len(pr.peers), len(pr.signingAddr), len(pr.mpcReady), len(pr.angelegtMit))
	}
	if _, ok := pr.peers["https://neu.invalid"]; !ok {
		t.Fatal("die neue Adresse fehlt nach dem Aufraeumen")
	}
}

// seedServer antwortet auf die Registrierung mit body.
func seedServer(t *testing.T, body string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

// registerAndDiscoverMitLeererRegistry: eigene PeerRegistry, und kein Sync
// startet (alle Plaetze in activeSyncPeers belegt), damit der Test keine
// Goroutinen ins Netz schickt.
func registerAndDiscoverMitLeererRegistry(t *testing.T, seedURL string) (bool, *PeerRegistry) {
	t.Helper()
	syncClientFuerTest(t)
	echt := GlobalPeerRegistry
	GlobalPeerRegistry = &PeerRegistry{peers: make(map[string]time.Time)}
	t.Cleanup(func() { GlobalPeerRegistry = echt })
	dag := newGhostdagTestDAG()
	dag.syncPeerMu.Lock()
	if dag.activeSyncPeers == nil {
		dag.activeSyncPeers = map[string]bool{}
	}
	for i := 0; i < maxSyncPeers; i++ {
		dag.activeSyncPeers[fmt.Sprintf("belegt-%d", i)] = true
	}
	dag.syncPeerMu.Unlock()
	ok := dag.registerAndDiscover("http://self.invalid:8080", seedURL)
	return ok, GlobalPeerRegistry
}

// Missbrauch: Eine Antwort des Seeds ohne gueltiges JSON ist keine
// Anmeldung. Vorher galt sie als Erfolg mit leeren Listen.
func TestRegisterAndDiscover_KaputteAntwortIstKeineAnmeldung(t *testing.T) {
	ok, _ := registerAndDiscoverMitLeererRegistry(t, seedServer(t, `{"peers":[`).URL)
	if ok {
		t.Fatal("Antwort ohne gueltiges JSON als Anmeldung gewertet")
	}
}

// Missbrauch: Ein Seed nennt viele Adressen, darunter nicht oeffentliche.
// Uebernommen werden nur oeffentliche, hoechstens seedPeersJeAntwort.
func TestRegisterAndDiscover_SeedAdressenGeprueftUndBegrenzt(t *testing.T) {
	var peers []string
	verboten := []string{"http://127.0.0.1:8080", "http://10.0.0.1", "http://192.168.1.2", "ftp://x.invalid", "http://ohne-tls.invalid"}
	peers = append(peers, verboten...)
	for i := 0; i < 3*seedPeersJeAntwort; i++ {
		peers = append(peers, fmt.Sprintf("https://s%d.invalid", i))
	}
	body := `{"peers":["` + strings.Join(peers, `","`) + `"],"validators":[]}`
	srv := seedServer(t, body)
	ok, pr := registerAndDiscoverMitLeererRegistry(t, srv.URL)
	if !ok {
		t.Fatal("Gutfall: Anmeldung abgewiesen")
	}
	alle := pr.AllPeers()
	ausSeed := 0
	for _, u := range alle {
		for _, v := range verboten {
			if u == v {
				t.Errorf("nicht oeffentliche Adresse vom Seed uebernommen: %s", u)
			}
		}
		if strings.HasPrefix(u, "https://s") {
			ausSeed++
		}
	}
	if ausSeed != seedPeersJeAntwort {
		t.Fatalf("%d Adressen vom Seed uebernommen, Grenze %d", ausSeed, seedPeersJeAntwort)
	}
}

// Missbrauch: Eine Liste voller Adressen ohne Nachweis (etwa aus der Antwort
// eines uebernommenen Seeds) sperrt keinen Validator aus, der sich mit
// Signieradresse anmeldet. Er verdraengt den am laengsten stillen Eintrag
// ohne Signieradresse, ganz (auch MPC-Angabe und angelegtMit; einen Eintrag
// ohne Signieradresse mit angelegtMit hinterlaesst eine Adresse, die eine
// fremde URL beansprucht und wieder verlassen hat). Eine weitere Adresse
// ohne Nachweis bleibt draussen.
func TestPeerRegistry_VolleListeSperrtValidatorNichtAus(t *testing.T) {
	pr := &PeerRegistry{peers: make(map[string]time.Time)}
	for i := 0; i < peerRegistryMax; i++ {
		pr.Register(fmt.Sprintf("https://schrott%d.invalid", i))
	}
	pr.mu.Lock()
	pr.peers["https://schrott7.invalid"] = time.Now().Add(-time.Minute) // am laengsten still
	pr.mpcReady = map[string]bool{"https://schrott7.invalid": true}
	pr.angelegtMit = map[string]string{"https://schrott7.invalid": "0x00000000000000000000000000000000000000b2"}
	pr.mu.Unlock()

	pr.Register("https://noch-ein-schrott.invalid")
	pr.RegisterWithMPC("https://validator.invalid", "0x00000000000000000000000000000000000000aa", true)
	stimmig(t, pr, "nach dem Verdraengen")

	pr.mu.RLock()
	defer pr.mu.RUnlock()
	if len(pr.peers) != peerRegistryMax {
		t.Fatalf("%d Adressen, Grenze %d", len(pr.peers), peerRegistryMax)
	}
	if _, ok := pr.peers["https://noch-ein-schrott.invalid"]; ok {
		t.Fatal("eine Adresse ohne Nachweis kam in die volle Liste")
	}
	if pr.signingAddr["https://validator.invalid"] == "" || !pr.mpcReady["https://validator.invalid"] {
		t.Fatal("der Validator mit Signieradresse wurde von der vollen Liste ausgesperrt")
	}
	if _, ok := pr.peers["https://schrott7.invalid"]; ok {
		t.Fatal("verdraengt wurde nicht der am laengsten stille Eintrag ohne Signieradresse")
	}
	if _, ok := pr.mpcReady["https://schrott7.invalid"]; ok {
		t.Fatal("die MPC-Angabe des verdraengten Eintrags blieb stehen")
	}
}

// Missbrauch (Pruefung von #728, niedrig 1): Zwei gebundene Schluessel
// melden sich immer wieder unter neuen URLs an. Je Signieradresse bleibt nur
// die letzte URL; die Liste fuellt sich nicht, ein weiterer Validator kommt
// hinein, und MPCCandidates nennt jede Adresse einmal.
func TestPeerRegistry_EineURLJeSignieradresse(t *testing.T) {
	const a = "0x00000000000000000000000000000000000000a1"
	const b = "0x00000000000000000000000000000000000000b2"
	pr := &PeerRegistry{peers: make(map[string]time.Time)}
	for i := 0; i < 2*peerRegistryMax; i++ {
		pr.RegisterWithMPC(fmt.Sprintf("https://a%d.invalid", i), a, true)
		pr.RegisterWithMPC(fmt.Sprintf("https://b%d.invalid", i), strings.ToUpper(b[:2])+b[2:], true)
	}
	pr.RegisterWithMPC("https://ehrlich.invalid", "0x00000000000000000000000000000000000000c3", true)

	pr.mu.RLock()
	n, letzteA := len(pr.peers), pr.signingAddr[fmt.Sprintf("https://a%d.invalid", 2*peerRegistryMax-1)]
	_, alteA := pr.peers["https://a0.invalid"]
	_, mpcAlt := pr.mpcReady["https://a0.invalid"]
	pr.mu.RUnlock()
	if n != 3 {
		t.Fatalf("%d Eintraege, erwartet 3 (je Signieradresse eine URL)", n)
	}
	if letzteA != a || alteA || mpcAlt {
		t.Fatalf("je Signieradresse muss die letzte URL bleiben (letzte %q, alte noch da %v, alte MPC-Angabe %v)", letzteA, alteA, mpcAlt)
	}
	je := map[string]int{}
	for _, p := range pr.MPCCandidates("", "") {
		je[p.Address]++
	}
	if je[a] != 1 || je[b] != 1 || je["0x00000000000000000000000000000000000000c3"] != 1 {
		t.Fatalf("MPCCandidates je Adresse: %v -- erwartet je 1", je)
	}
}

// Ist jeder Eintrag ein Validator mit Signieradresse, verdraengt ein neuer
// Validator niemanden: Er bleibt draussen.
func TestPeerRegistry_VolleListeNurValidatoren(t *testing.T) {
	pr := &PeerRegistry{peers: make(map[string]time.Time)}
	for i := 0; i < peerRegistryMax; i++ {
		pr.RegisterWithAddress(fmt.Sprintf("https://v%d.invalid", i), fmt.Sprintf("0x%040x", i+1))
	}
	// Eine Adresse, die keiner der Eintraege hat (die haben 0x...001 bis 0x...100).
	pr.RegisterWithAddress("https://v-neu.invalid", "0xeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee")
	pr.mu.RLock()
	defer pr.mu.RUnlock()
	if len(pr.peers) != peerRegistryMax {
		t.Fatalf("%d Adressen, Grenze %d", len(pr.peers), peerRegistryMax)
	}
	if _, ok := pr.peers["https://v-neu.invalid"]; ok {
		t.Fatal("ein Validator hat einen anderen Validator verdraengt")
	}
}

// Missbrauch (zweite Pruefung von #728, N1): Ein gebundener Schluessel
// beansprucht die URL des Seeds (/api/peers/register prueft nicht, wem eine
// URL gehoert) und meldet sich danach unter einer eigenen URL an. Der Seed
// bleibt in der vollen Liste, nur ohne die fremde Signieradresse und
// MPC-Angabe, und meldet sich weiter. Vorher loeschte der Wechsel seinen
// Eintrag, und ohne Adresse kam er nicht zurueck.
func TestPeerRegistry_FremdeURLBeanspruchenUndWechseln(t *testing.T) {
	const seed = "https://seed.invalid"
	const a = "0x00000000000000000000000000000000000000a1"
	pr := &PeerRegistry{peers: make(map[string]time.Time)}
	pr.Register(seed)
	for i := 0; i < peerRegistryMax-1; i++ {
		pr.Register(fmt.Sprintf("https://f%d.invalid", i))
	}
	pr.RegisterWithMPC(seed, a, true) // beansprucht die URL des Seeds
	pr.mu.Lock()
	for url := range pr.peers {
		if url != seed {
			pr.peers[url] = time.Now().Add(-time.Minute) // still, aber nicht vergessen
		}
	}
	pr.mu.Unlock()
	pr.RegisterWithMPC("https://eigen.invalid", a, true) // wechselt

	pr.mu.RLock()
	_, seedDa := pr.peers[seed]
	seedAdr, seedMPC := pr.signingAddr[seed], pr.mpcReady[seed]
	eigen, n := pr.signingAddr["https://eigen.invalid"], len(pr.peers)
	pr.mu.RUnlock()
	if !seedDa {
		t.Fatal("ein fremder Schluessel hat den Eintrag des Seeds geloescht")
	}
	if seedAdr != "" || seedMPC {
		t.Fatalf("der Seed behaelt die fremde Signieradresse %q (MPC %v)", seedAdr, seedMPC)
	}
	if eigen != a || n != peerRegistryMax {
		t.Fatalf("eigene URL mit %q, %d Eintraege -- erwartet %s, %d", eigen, n, a, peerRegistryMax)
	}
	if k := pr.MPCCandidates("", ""); len(k) != 1 || k[0].URL != "https://eigen.invalid" {
		t.Fatalf("MPCCandidates: %v -- erwartet nur die eigene URL", k)
	}
	pr.Register(seed)
	pr.mu.RLock()
	gemeldet := pr.peers[seed]
	pr.mu.RUnlock()
	if time.Since(gemeldet) > time.Minute {
		t.Fatal("der Seed kann sich nicht mehr melden")
	}
	stimmig(t, pr, "Ende")
}

// Ein Schluessel legt eine URL an, bevor sich der echte Peer meldet, etwa die
// des Seeds, den registerAndDiscover erst nach der Anmeldung bei ihm eintraegt.
// Meldet sich die URL danach ohne Adresse oder mit einer anderen, entfernt sein
// Wechsel sie nicht mehr, er laesst sie ohne Adresse stehen (Pruefung von
// #729, N1a). Eine URL, die nur er meldet, entfernt sein Wechsel weiter ganz,
// auch wenn er seine Adresse anders schreibt.
func TestPeerRegistry_AngelegtUndVonAnderenGemeldet(t *testing.T) {
	const k = "0x00000000000000000000000000000000000000a1"
	const kGross = "0x00000000000000000000000000000000000000A1"
	const k2 = "0x00000000000000000000000000000000000000b2"
	const seed, x, neu = "https://seed.invalid", "https://x.invalid", "https://k.invalid"
	bleibtOhneAdresse := func(pr *PeerRegistry, url, wo string) {
		t.Helper()
		pr.mu.RLock()
		_, da := pr.peers[url]
		adr, mpcBereit := pr.signingAddr[url], pr.mpcReady[url]
		pr.mu.RUnlock()
		if !da {
			t.Fatalf("%s: der Wechsel hat %s geloescht, obwohl sich die URL auch anders gemeldet hatte", wo, url)
		}
		if adr != "" || mpcBereit {
			t.Fatalf("%s: %s behaelt die Signieradresse %q (MPC %v)", wo, url, adr, mpcBereit)
		}
		stimmig(t, pr, wo)
	}

	// Ohne Adresse gemeldet, volle Liste.
	pr := &PeerRegistry{peers: make(map[string]time.Time)}
	pr.RegisterWithMPC(seed, k, true) // legt die URL des Seeds an
	pr.Register(seed)                 // der Seed meldet sich ohne Adresse
	for i := 0; len(pr.peers) < peerRegistryMax; i++ {
		pr.Register(fmt.Sprintf("https://f%d.invalid", i))
	}
	pr.mu.Lock()
	for url := range pr.peers {
		if url != seed {
			pr.peers[url] = time.Now().Add(-time.Minute) // still, aber nicht vergessen
		}
	}
	pr.mu.Unlock()
	pr.RegisterWithMPC(neu, k, true) // wechselt
	bleibtOhneAdresse(pr, seed, "ohne Adresse gemeldet")

	// Mit einer anderen Adresse gemeldet, danach wieder beansprucht.
	pr = &PeerRegistry{peers: make(map[string]time.Time)}
	pr.RegisterWithAddress(x, k)
	pr.RegisterWithAddress(x, k2)
	pr.RegisterWithAddress(x, k)
	pr.RegisterWithAddress(neu, k)
	bleibtOhneAdresse(pr, x, "mit anderer Adresse gemeldet")

	// Nur er meldet die URL, einmal mit anders geschriebener Adresse.
	pr = &PeerRegistry{peers: make(map[string]time.Time)}
	pr.RegisterWithMPC(x, k, true)
	pr.RegisterWithMPC(x, kGross, true)
	pr.RegisterWithAddress(neu, k)
	pr.mu.RLock()
	_, xDa := pr.peers[x]
	pr.mu.RUnlock()
	if xDa {
		t.Fatal("eine URL, die nur dieser Schluessel gemeldet hat, bleibt nach seinem Wechsel stehen")
	}
	stimmig(t, pr, "nur er gemeldet")
}

// Ein Herzschlag ueber RegisterWithAddress oder Register sagt nichts ueber
// MPC: Die MPC-Angabe der Anmeldung bleibt, und die URL bleibt Kandidat. Das
// haengt am Schutz alt == url in register (Hinweis H4 der Pruefung von #729).
func TestPeerRegistry_HerzschlagBehaeltMPCAngabe(t *testing.T) {
	const k = "0x00000000000000000000000000000000000000a1"
	const u = "https://v.invalid"
	pr := &PeerRegistry{peers: make(map[string]time.Time)}
	pr.RegisterWithMPC(u, k, true)
	pr.RegisterWithAddress(u, k)
	pr.Register(u)
	pr.mu.RLock()
	adr, mpcBereit := pr.signingAddr[u], pr.mpcReady[u]
	pr.mu.RUnlock()
	if adr != k || !mpcBereit {
		t.Fatalf("nach dem Herzschlag: Adresse %q, MPC %v -- erwartet %s, true", adr, mpcBereit, k)
	}
	if c := pr.MPCCandidates("", ""); len(c) != 1 || c[0].URL != u {
		t.Fatalf("MPCCandidates: %v -- erwartet nur %s", c, u)
	}
	stimmig(t, pr, "Ende")
}

// Eine feste Zufallsfolge von Anmeldungen (mit und ohne Signieradresse und
// MPC-Angabe, alternde Eintraege, volle Liste). Nach jedem Schritt hat jede
// Signieradresse hoechstens eine URL, Signieradresse, MPC-Angabe und
// angelegtMit gibt es nur zu Eintraegen, die es gibt, und angelegtMit nur mit
// der Signieradresse, die der Eintrag hat.
func TestPeerRegistry_ZufallsfolgeBleibtStimmig(t *testing.T) {
	r := rand.New(rand.NewSource(728))
	adressen := []string{"", "0x00000000000000000000000000000000000000a1", "0x00000000000000000000000000000000000000b2",
		"0x00000000000000000000000000000000000000C3", "0x00000000000000000000000000000000000000d4"}
	pr := &PeerRegistry{peers: make(map[string]time.Time)}
	for i := 0; i < 20000; i++ {
		url := fmt.Sprintf("https://u%d.invalid", r.Intn(peerRegistryMax+40))
		adr := adressen[r.Intn(len(adressen))]
		switch r.Intn(10) {
		case 0:
			pr.mu.Lock()
			for u := range pr.peers {
				if r.Intn(4) == 0 {
					pr.peers[u] = pr.peers[u].Add(-peerVergessenNach / 2)
				}
			}
			pr.mu.Unlock()
		case 1, 2:
			pr.RegisterWithMPC(url, adr, r.Intn(2) == 0)
		default:
			pr.RegisterWithAddress(url, adr)
		}
		stimmig(t, pr, fmt.Sprintf("Schritt %d", i))
	}
}

// stimmig: je Signieradresse hoechstens eine URL; signingAddr, mpcReady und
// angelegtMit nur zu vorhandenen Eintraegen; angelegtMit nur mit der
// Signieradresse, die der Eintrag hat; hoechstens peerRegistryMax.
func stimmig(t *testing.T, pr *PeerRegistry, wo string) {
	t.Helper()
	pr.mu.RLock()
	defer pr.mu.RUnlock()
	if len(pr.peers) > peerRegistryMax {
		t.Fatalf("%s: %d Eintraege, Grenze %d", wo, len(pr.peers), peerRegistryMax)
	}
	je := map[string]int{}
	for url, a := range pr.signingAddr {
		je[a]++
		if _, ok := pr.peers[url]; !ok {
			t.Fatalf("%s: Signieradresse zu %s ohne Eintrag", wo, url)
		}
	}
	for a, n := range je {
		if n > 1 {
			t.Fatalf("%s: Signieradresse %s hat %d URLs", wo, a, n)
		}
	}
	for url := range pr.mpcReady {
		if _, ok := pr.peers[url]; !ok {
			t.Fatalf("%s: MPC-Angabe zu %s ohne Eintrag", wo, url)
		}
	}
	for url, a := range pr.angelegtMit {
		if _, ok := pr.peers[url]; !ok {
			t.Fatalf("%s: angelegtMit zu %s ohne Eintrag", wo, url)
		}
		if pr.signingAddr[url] != a {
			t.Fatalf("%s: %s angelegt mit %s, hat aber die Signieradresse %q", wo, url, a, pr.signingAddr[url])
		}
	}
}
