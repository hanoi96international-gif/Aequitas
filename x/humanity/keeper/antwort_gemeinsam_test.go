package keeper

// Nr. 161: /api/status und /api/health/combined sind oeffentlich. Keine Anfrage
// wartet ohne Grenze, und was nicht zu lesen war, ist null, nie 0.

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/libp2p/go-libp2p"
)

// bauFertig wartet, bis bei g kein Bau mehr laeuft.
func bauFertig(t *testing.T, g *gemeinsameAntwort) {
	t.Helper()
	g.mu.Lock()
	b := g.laeuft
	g.mu.Unlock()
	if b == nil {
		return
	}
	select {
	case <-b.fertig:
	case <-time.After(15 * time.Second):
		t.Fatal("der Bau wird nicht fertig")
	}
}

// statusTestAufbau: healthTestAufbau, dazu ein Kopf und ein P2P-Knoten, wie
// /api/status sie braucht, und kein gemerkter Stand.
func statusTestAufbau(t *testing.T) (*ChainState, *APIServer) {
	t.Helper()
	cs, a := healthTestAufbau(t)
	a.blockchain.blocks["kopf"] = &Block{Hash: "kopf", Height: 1, Timestamp: time.Now().Unix()}
	a.blockchain.tips["kopf"] = true
	h, err := libp2p.New(libp2p.NoListenAddrs) // node_id in der Antwort
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { h.Close() })
	a.p2pNode = &P2PNode{host: h}
	statusZwischenspeicher.vergessen()
	codeHashVergessen()
	t.Cleanup(func() {
		bauFertig(t, &a.statusAntwort)
		bauFertig(t, &a.healthAntwort)
		statusZwischenspeicher.vergessen()
	})
	return cs, a
}

func codeHashVergessen() {
	codeHashMu.Lock()
	defer codeHashMu.Unlock()
	codeHashCache = map[string]codeHashEintrag{}
}

func (l *letzterGuterStatus) vergessen() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.stand, l.da = nil, false
}

func statusAbfragen(t *testing.T, a *APIServer, ctx context.Context) (s map[string]any) {
	t.Helper()
	rec := httptest.NewRecorder()
	a.handleStatus(rec, httptest.NewRequest("GET", "/api/status", nil).WithContext(ctx))
	if err := json.Unmarshal(rec.Body.Bytes(), &s); err != nil {
		t.Errorf("Antwort ist kein JSON: %v", err)
	}
	return s
}

var statusToepfe = []string{"pool_validators", "pool_lp", "pool_ubi", "pool_treasury"}

// Missbrauch: Sind alle Verbindungen belegt, kommt jede Anfrage begrenzt zurueck,
// und Toepfe und Termin sind null. So ein Stand ersetzt nicht den letzten guten.
func TestStatus_VollerPool_RealDB(t *testing.T) {
	cs, a := statusTestAufbau(t)
	if err := cs.setConfigValueDB("next_ubi_at", "0"); err != nil {
		t.Fatal(err)
	}
	gut := statusAbfragen(t, a, context.Background())
	for _, topf := range statusToepfe {
		if _, ok := gut[topf].(string); !ok {
			t.Errorf("freier Pool: %s = %v", topf, gut[topf])
		}
	}
	if gut["ubi_next_payout_secs"] != 0.0 || gut["supply_measured"] == nil {
		t.Errorf("freier Pool: Termin %v, Geldmenge %v", gut["ubi_next_payout_secs"], gut["supply_measured"])
	}

	messungVergessen()
	codeHashVergessen()
	freigeben := vollerPool(t, cs)
	fertigInnerhalb(t, "zehn Anfragen bei vollem Pool", statusAntwortFrist, func() {
		var alle sync.WaitGroup
		for range 10 {
			alle.Go(func() {
				s := statusAbfragen(t, a, context.Background())
				for _, feld := range append([]string{"ubi_next_payout_secs", "supply_measured"}, statusToepfe...) {
					if w, da := s[feld]; !da || w != nil {
						t.Errorf("voller Pool: %s = %v (da: %v), erwartet null", feld, w, da)
					}
				}
				if s["stand_veraltet"] != nil || s["total_humans"] == nil {
					t.Errorf("voller Pool: veraltet %v, Menschen %v", s["stand_veraltet"], s["total_humans"])
				}
			})
		}
		alle.Wait()
	})
	freigeben()
	if alt, da := statusZwischenspeicher.holen(1); !da || alt["pool_ubi"] != gut["pool_ubi"] {
		t.Errorf("der unvollstaendige Stand hat den letzten guten ersetzt: %v", alt["pool_ubi"])
	}
}

// Nur was nicht zu lesen war, fehlt.
func TestStatus_EinzelneAngabeNichtLesbar_RealDB(t *testing.T) {
	cs, a := statusTestAufbau(t)
	for tabelle, weg := range map[string]string{"chain_accounts": "pool_ubi", "chain_config": "ubi_next_payout_secs"} {
		zurueck := sichtStatt(t, cs, tabelle, `WHERE 1/(SELECT 0) = 1`)
		lesefehlerVergessen()
		var s map[string]any
		log := logVon(t, func() { s = statusAbfragen(t, a, context.Background()) })
		zurueck()
		for feld, zeile := range map[string]string{"pool_ubi": "[API] status: pools: ", "ubi_next_payout_secs": "[API] status: next_ubi_at: "} {
			if strings.Contains(log, zeile) != (feld == weg) {
				t.Errorf("ohne %s: Log %q", tabelle, log)
			}
		}
		for _, feld := range []string{"pool_ubi", "ubi_next_payout_secs"} {
			if (s[feld] == nil) != (feld == weg) {
				t.Errorf("ohne %s: %s = %v", tabelle, feld, s[feld])
			}
		}
		if roh, _ := json.Marshal(s); strings.Contains(string(roh), "division") {
			t.Errorf("ohne %s: Fehler der Datenbank in der Antwort", tabelle)
		}
	}
	if _, da := statusZwischenspeicher.holen(1); da {
		t.Error("ein unvollstaendiger Stand wurde gemerkt")
	}
}

// Bricht das Lesen der Toepfe mitten in der Liste ab, fehlen alle: Der Rest
// saehe sonst leer aus.
func TestStatusMetrics_AbbruchMittenInDenToepfen_RealDB(t *testing.T) {
	cs, _ := statusTestAufbau(t)
	bg := context.Background()
	for _, topf := range []string{validatorsPoolAddr, ubiPoolAddr} {
		if _, err := cs.db.Exec(`INSERT INTO chain_accounts (address, balance) VALUES ($1, 5) ON CONFLICT (address) DO UPDATE SET balance = 5`, topf); err != nil {
			t.Fatal(err)
		}
	}
	if m, err := cs.StatusMetrics(bg); err != nil || m.PoolUBI != 5 || m.PoolValidators != 5 {
		t.Fatalf("lesbar: %+v, %v", m, err)
	}
	for name, abfrage := range map[string]string{
		"zweite Zeile scheitert":  `SELECT address, 5/(row_number() OVER () - 2) AS balance FROM chain_accounts_weg WHERE address IN ('` + validatorsPoolAddr + `', '` + ubiPoolAddr + `')`,
		"Guthaben ist keine Zahl": `SELECT address, NULL::float8 AS balance FROM chain_accounts_weg`,
	} {
		zurueck := abfrageStatt(t, cs, "chain_accounts", abfrage)
		_, err := cs.StatusMetrics(bg)
		zurueck()
		if err == nil {
			t.Errorf("%s: kein Fehler", name)
		}
	}
}

// Der Code der Register-Vertraege wird mit derselben Frist gelesen. Ein
// Lesefehler gilt nicht eine Minute lang als "kein Code".
func TestVertragCodeHash_VollerPool_RealDB(t *testing.T) {
	cs, _ := statusTestAufbau(t)
	freigeben := vollerPool(t, cs)
	defer freigeben()
	ctx, abbruch := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer abbruch()
	fertigInnerhalb(t, "Vertragscode bei vollem Pool", 2*time.Second, func() {
		if h, n, err := vertragCodeHash(ctx, cs, V7_CONTRACT_ADDR); h != "" || n != 0 || err == nil {
			t.Errorf("Code ohne Verbindung: %q, %d, %v", h, n, err)
		}
	})
	if e, da := codeHashCache[strings.ToLower(V7_CONTRACT_ADDR)]; da {
		t.Errorf("der Lesefehler wurde festgehalten: %+v", e)
	}
}

// Ist der Vertragscode nicht lesbar, sind Hash und Laenge null, nicht "kein
// Code", der Grund steht im Log, und der Stand gilt nicht als guter.
func TestStatus_VertragscodeNichtLesbar_RealDB(t *testing.T) {
	cs, a := statusTestAufbau(t)
	code := func(s map[string]any, feld string) map[string]any { m, _ := s[feld].(map[string]any); return m }
	zurueck := sichtStatt(t, cs, "evm_contracts", `WHERE 1/(SELECT 0) = 1`)
	lesefehlerVergessen()
	var s map[string]any
	log := logVon(t, func() { s = statusAbfragen(t, a, context.Background()) })
	zurueck()
	for _, feld := range []string{"register_contract_code", "bio_verifier_code"} {
		if c := code(s, feld); c["adresse"] == nil || c["code_keccak256"] != nil || c["code_bytes"] != nil {
			t.Errorf("nicht lesbar: %s = %v", feld, c)
		}
	}
	if !strings.Contains(log, "[API] status: contract code: ") {
		t.Errorf("kein Grund im Log: %q", log)
	}
	if _, da := statusZwischenspeicher.holen(1); da {
		t.Error("ein Stand ohne Vertragscode wurde gemerkt")
	}
	s = statusAbfragen(t, a, context.Background())
	for _, feld := range []string{"register_contract_code", "bio_verifier_code"} {
		if c := code(s, feld); c["code_bytes"] == nil {
			t.Errorf("wieder lesbar: %s = %v", feld, c)
		}
	}
	if _, da := statusZwischenspeicher.holen(1); !da {
		t.Error("ein vollstaendiger Stand wurde nicht gemerkt")
	}
	// Auch einer der beiden allein; der andere ist noch bekannt.
	for _, addr := range []string{V7_CONTRACT_ADDR, BIO_VERIFIER_ADDR} {
		statusAbfragen(t, a, context.Background())
		codeHashMu.Lock()
		delete(codeHashCache, strings.ToLower(addr))
		codeHashMu.Unlock()
		statusZwischenspeicher.vergessen()
		zurueck := sichtStatt(t, cs, "evm_contracts", `WHERE 1/(SELECT 0) = 1`)
		statusAbfragen(t, a, context.Background())
		zurueck()
		if _, da := statusZwischenspeicher.holen(1); da {
			t.Errorf("ein Stand ohne den Code von %s wurde gemerkt", addr)
		}
	}
}

// Wartet ein Bau nach dem Lesen der Toepfe auf cs.mu, sind seine Zahlen so alt
// wie sein Beginn, nicht so alt wie sein Ende.
func TestStatus_AlterZaehltAbDemLesen_RealDB(t *testing.T) {
	cs, a := statusTestAufbau(t)
	cs.mu.Lock()
	loslassen := sync.OnceFunc(cs.mu.Unlock)
	t.Cleanup(loslassen)
	aufgelegt, auflegen := context.WithCancel(context.Background())
	auflegen()
	statusAbfragen(t, a, aufgelegt) // der Bau beginnt und wartet
	time.Sleep(1200 * time.Millisecond)
	loslassen()
	bauFertig(t, &a.statusAntwort)
	if s, da := statusZwischenspeicher.holen(1); !da || s["stand_alter_sekunden"].(int64) < 1 {
		t.Errorf("gemerkt %v, Alter %v, der Bau begann vor ueber 1 s", da, s["stand_alter_sekunden"])
	}
}

// Missbrauch: Haelt jemand cs.mu fest, kommen beide Auskuenfte trotzdem, mit der
// aktuellen Hoehe. Wer spaeter fragt, wartet gar nicht mehr, und hinter der
// Sperre steht je Auskunft nur ein Bau, nicht eine Goroutine je Anfrage.
func TestStatusUndHealth_GehalteneZustandssperre_RealDB(t *testing.T) {
	cs, a := statusTestAufbau(t)
	a.blockchain.setHeight(4711)
	status := func(wo string) {
		if s := statusAbfragen(t, a, context.Background()); s["height"] != 4711.0 || s["stand_veraltet"] != true || s["netz_kennung"] != netzKennung() {
			t.Errorf("%s: /api/status: %v", wo, s)
		}
	}
	health := func(wo string) {
		rec := httptest.NewRecorder()
		a.handleCombinedHealth(rec, httptest.NewRequest("GET", "/api/health/combined", nil))
		var b struct{ Chain map[string]any }
		if err := json.Unmarshal(rec.Body.Bytes(), &b); err != nil || rec.Code != http.StatusServiceUnavailable ||
			b.Chain["height"] != 4711.0 || b.Chain["healthy"] != false || b.Chain["status"] != "unhealthy" ||
			!strings.Contains(rec.Body.String(), "see the node log") {
			t.Errorf("%s: /api/health/combined: %d %s", wo, rec.Code, rec.Body)
		}
	}
	cs.mu.Lock()
	loslassen := sync.OnceFunc(cs.mu.Unlock)
	t.Cleanup(loslassen)
	erster := innerhalb(t, "/api/health/combined", healthLeseFrist, healthAntwortFrist+time.Second, func() { health("gehalten") })
	fertigInnerhalb(t, "/api/status", statusAntwortFrist+time.Second, func() { status("gehalten") })
	<-erster
	vorher := runtime.NumGoroutine()
	fertigInnerhalb(t, "hundert spaetere Anfragen", 2*time.Second, func() {
		for range 50 {
			status("spaeter")
			health("spaeter")
		}
	})
	if n := runtime.NumGoroutine(); n > vorher+5 {
		t.Errorf("%d Goroutinen, vorher %d", n, vorher)
	}
	loslassen()
	bauFertig(t, &a.statusAntwort)
	bauFertig(t, &a.healthAntwort)
	if s := statusAbfragen(t, a, context.Background()); s["stand_veraltet"] != nil {
		t.Errorf("nach dem Loslassen noch veraltet: %v", s["stand_hinweis"])
	}
	if b, _ := healthAbfragen(t, a, context.Background()); b.Chain.Nullifiers == nil {
		t.Error("nach dem Loslassen kein voller Bericht")
	}
}

// Die Grenzen je fuer sich, ohne Datenbank und mit kurzer Frist.
func TestGemeinsameAntwort(t *testing.T) {
	bg := context.Background()
	const lang = 20 * time.Second

	// Gleichzeitige Anfragen teilen einen Bau und seine Antwort.
	g := &gemeinsameAntwort{}
	var bauten atomic.Int32
	weiter := make(chan struct{})
	bauen := func() map[string]any {
		bauten.Add(1)
		<-weiter
		return map[string]any{"n": 1}
	}
	aufgelegt, auflegen := context.WithCancel(bg)
	auflegen()
	fertigInnerhalb(t, "wer auflegt", time.Second, func() {
		if a := g.holen(aufgelegt, "test", lang, bauen); a != nil {
			t.Errorf("wer auflegt, bekommt %s", a)
		}
	})
	var alle sync.WaitGroup
	for range 20 {
		alle.Go(func() {
			if a := g.holen(bg, "test", lang, bauen); string(a) != "{\"n\":1}\n" {
				t.Errorf("Antwort %q", a)
			}
		})
	}
	close(weiter)
	alle.Wait()
	bauFertig(t, g)
	// Wer erst nach dem Ende kommt, bekommt einen neuen Bau.
	vorher := bauten.Load()
	if g.holen(bg, "test", lang, bauen); bauten.Load() != vorher+1 {
		t.Errorf("nach dem Ende kein neuer Bau: %d, vorher %d", bauten.Load(), vorher)
	}
	// Was fertig ist, zaehlt nicht mehr: Sonst begaenne nach bauOffenMax Bauten
	// neben einem haengenden nie wieder ein neuer.
	g.mu.Lock()
	if g.offen != 0 || g.laeuft != nil {
		t.Errorf("nach dem Ende noch %d Bauten offen, einer laeuft: %v", g.offen, g.laeuft != nil)
	}
	g.mu.Unlock()

	// Die Frist zaehlt ab dem Beginn des Baus.
	haengt := make(chan struct{})
	h := &gemeinsameAntwort{}
	bauten.Store(0)
	haengen := func() map[string]any { bauten.Add(1); <-haengt; return nil }
	const kurz = 300 * time.Millisecond
	<-innerhalb(t, "haengender Bau", kurz-50*time.Millisecond, kurz+time.Second, func() {
		if a := h.holen(bg, "test", kurz, haengen); a != nil {
			t.Errorf("haengender Bau liefert %s", a)
		}
	})
	fertigInnerhalb(t, "hinter dem haengenden Bau", kurz/2, func() {
		for range 20 {
			if a := h.holen(bg, "test", kurz, haengen); a != nil {
				t.Errorf("haengender Bau liefert %s", a)
			}
		}
	})
	if n := bauten.Load(); n != 1 {
		t.Errorf("%d Bauten zugleich", n)
	}

	// Haengt ein Bau schon lange, beginnt ein neuer, aber nie mehr als
	// bauOffenMax zugleich. Endet ein alter, bleibt der neue der laufende.
	altern := func() {
		h.mu.Lock()
		h.laeuft.beginn = h.laeuft.beginn.Add(-bauAufgegeben)
		h.mu.Unlock()
	}
	for range 3 * bauOffenMax {
		altern()
		h.holen(bg, "test", 0, haengen)
	}
	fertigInnerhalb(t, "die Bauten beginnen", time.Second, func() {
		for bauten.Load() < bauOffenMax {
			time.Sleep(time.Millisecond)
		}
	})
	if n := bauten.Load(); n != bauOffenMax {
		t.Errorf("%d Bauten haengen zugleich, hoechstens %d", n, bauOffenMax)
	}
	h.mu.Lock()
	h.offen-- // Platz fuer einen, der nicht haengt
	h.mu.Unlock()
	altern()
	alterEndet, neuerEndet := make(chan struct{}), make(chan struct{})
	h.holen(aufgelegt, "test", lang, func() map[string]any { <-alterEndet; return nil })
	h.mu.Lock()
	alter := h.laeuft
	h.offen--
	h.mu.Unlock()
	altern()
	h.holen(aufgelegt, "test", lang, func() map[string]any { <-neuerEndet; return map[string]any{} })
	close(alterEndet)
	<-alter.fertig
	fertigInnerhalb(t, "der neue Bau neben dem haengenden", time.Second, func() {
		h.mu.Lock()
		if h.laeuft == nil || h.laeuft == alter {
			t.Error("das Ende des alten Baus hat den neuen verdraengt")
		}
		h.mu.Unlock()
		time.AfterFunc(10*time.Millisecond, func() { close(neuerEndet) })
		if a := h.holen(bg, "test", lang, haengen); string(a) != "{}\n" {
			t.Errorf("Antwort des neuen Baus: %q", a)
		}
	})
	close(haengt)

	// Eine Panik kostet eine Antwort, nicht den Knoten und nicht die naechste.
	p := &gemeinsameAntwort{}
	fertigInnerhalb(t, "Panik im Bau", time.Second, func() {
		if a := p.holen(bg, "test", lang, func() map[string]any { panic("Test") }); a != nil {
			t.Errorf("Panik liefert %s", a)
		}
		if a := p.holen(bg, "test", lang, func() map[string]any { return map[string]any{} }); string(a) != "{}\n" {
			t.Errorf("nach der Panik: %q", a)
		}
	})

	// Laesst sich eine Antwort nicht darstellen, fehlt sie, und der Grund steht im Log.
	lesefehlerVergessen()
	if log := logVon(t, func() {
		if a := p.holen(bg, "test", lang, func() map[string]any { return map[string]any{"gini": math.NaN()} }); a != nil {
			t.Errorf("Antwort mit NaN: %s", a)
		}
	}); !strings.Contains(log, "[API] test: answer: json: unsupported value: NaN") {
		t.Errorf("kein Grund im Log: %q", log)
	}

	if statusAntwortFrist <= statusMessFrist || healthAntwortFrist <= healthLeseFrist || healthAntwortFrist >= 5*time.Second {
		t.Errorf("Fristen: Status %v/%v, Health %v/%v (deploy-c1.sh wartet 5 s)", statusAntwortFrist, statusMessFrist, healthAntwortFrist, healthLeseFrist)
	}
	// Ein Bau, der nur langsam ist, wird nicht verdoppelt; einer, der haengt,
	// macht die Auskunft hoechstens zwei Minuten blind.
	if bauAufgegeben < 2*statusAntwortFrist || bauAufgegeben > 2*time.Minute {
		t.Errorf("bauAufgegeben ist %v", bauAufgegeben)
	}
}

// Website und Explorer zeigen einen Topf, der nicht zu lesen war, nicht als leer,
// und kennzeichnen einen alten Stand.
func TestStatus_SeitenZeigenNullNichtAlsLeer(t *testing.T) {
	for datei, stellen := range map[string][]string{
		"assets/explorer.js": {"const fmtPool = v => v == null ? '—' :", "fillBar && d.ubi_next_payout_secs != null", "    markOldFigures(d);\n"},
		"assets/landing.js":  {"    markOldFigures(d);\n"},
		"assets/dapp.js":     {"d.pool_ubi == null ? '—' :", "d.pool_validators == null ? '—' :", "if (d.ubi_next_payout_secs != null) document.getElementById('h-ubi-bar')", "nodeBusyNote = !d.stand_veraltet ? '' :"},
	} {
		roh, err := os.ReadFile(datei)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range stellen {
			if strings.Count(string(roh), s) != 1 {
				t.Errorf("%s: %q fehlt", datei, s)
			}
		}
	}
}
