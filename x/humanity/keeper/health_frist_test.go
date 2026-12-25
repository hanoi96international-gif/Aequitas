package keeper

// Nr. 159: /api/health/combined ist oeffentlich und fragt die Datenbank an
// vielen Stellen. Alle zusammen haben eine Frist (healthLeseFrist), und was
// nicht zu lesen war, steht in der Antwort als nicht lesbar, nie als 0.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// healthBericht: die Teile der Antwort, die aus der Datenbank kommen.
type healthBericht struct {
	Vorbehalte struct {
		Offen int `json:"offen"`
	} `json:"vorbehalte"`
	Chain struct {
		Status         string         `json:"status"`
		Notes          []string       `json:"notes"`
		Wiederholungen int            `json:"registration_recovery_pending"`
		Geldmenge      map[string]any `json:"supply_reconciliation"`
		Verteilung     map[string]any `json:"distribution"`
		Nullifiers     *int           `json:"chain_nullifiers"`
		BioHashes      *int           `json:"chain_bio_hashes"`
		BioIndex       map[string]any `json:"bio_index"`
		Proof          map[string]any `json:"proof_server_sync_queue"`
		Spiegel        map[string]any `json:"evm_mirror_sync_queue"`
	} `json:"chain"`
}

func healthAbfragen(t *testing.T, a *APIServer, ctx context.Context) (b healthBericht, roh string) {
	t.Helper()
	rec := httptest.NewRecorder()
	a.handleCombinedHealth(rec, httptest.NewRequest("GET", "/api/health/combined", nil).WithContext(ctx))
	roh = rec.Body.String()
	if err := json.Unmarshal([]byte(roh), &b); err != nil {
		t.Errorf("Bericht ist kein JSON: %v", err)
	}
	return b, roh
}

// menschenHinweis: Der Bericht sagt, dass eine der beiden Zahlen fehlt.
func (b healthBericht) menschenHinweis() bool {
	return b.Chain.Status != "healthy" && slices.ContainsFunc(b.Chain.Notes, func(n string) bool {
		return strings.Contains(n, "nullifiers or bio_hashes could not be read")
	})
}

// fehlt: Der Bericht ist nicht gesund und nennt feld als nicht lesbar.
func (b healthBericht) fehlt(feld string) bool {
	return b.Chain.Status != "healthy" && slices.ContainsFunc(b.Chain.Notes, func(n string) bool {
		return strings.Contains(n, "null or -1 below") && strings.Contains(n, feld)
	})
}

// nichtsLesbar: Jede Angabe aus der Datenbank sagt, dass sie fehlt.
func nichtsLesbar(t *testing.T, wo string, b healthBericht) {
	t.Helper()
	c := b.Chain
	for was, ok := range map[string]bool{
		"status":                        c.Status != "healthy",
		"vorbehalte":                    b.Vorbehalte.Offen == -1,
		"registration_recovery_pending": c.Wiederholungen == -1,
		"supply_reconciliation":         c.Geldmenge["measured"] == nil && c.Geldmenge["measured_error"] == supplyNichtMessbar && c.Geldmenge["difference"] == nil,
		"distribution":                  c.Verteilung["healthy"] == false && c.Verteilung["last_payout_at"] == nil && c.Verteilung["last_round_at"] == nil && c.Verteilung["next_attempt_at"] == nil,
		"chain_nullifiers":              c.Nullifiers == nil,
		"chain_bio_hashes":              c.BioHashes == nil,
		"bio_index":                     c.BioIndex["eintraege"] == nil && c.BioIndex["menschen"] == nil && c.BioIndex["erklaerung"] == nil,
		"proof_server_sync_queue":       c.Proof["readable"] == false,
		"evm_mirror_sync_queue":         c.Spiegel["readable"] == false,
		"Hinweis":                       b.menschenHinweis() && b.fehlt("vorbehalte") && b.fehlt("supply_reconciliation") && b.fehlt("distribution"),
	} {
		if !ok {
			t.Errorf("%s: %s sagt nicht, dass es nicht lesbar war", wo, was)
		}
	}
}

// allesLesbar: Jede Angabe aus der Datenbank traegt eine Zahl.
func allesLesbar(t *testing.T, wo string, b healthBericht, nullifiers, bioHashes int) {
	t.Helper()
	c := b.Chain
	for was, ok := range map[string]bool{
		"vorbehalte":                    b.Vorbehalte.Offen >= 0,
		"registration_recovery_pending": c.Wiederholungen >= 0,
		"supply_reconciliation":         c.Geldmenge["measured"] != nil && c.Geldmenge["measured_error"] == nil && c.Geldmenge["breakdown"] != nil,
		"distribution":                  c.Verteilung["last_payout_at"] != nil && c.Verteilung["last_round_at"] != nil && c.Verteilung["next_attempt_at"] != nil,
		"chain_nullifiers":              c.Nullifiers != nil && *c.Nullifiers == nullifiers,
		"chain_bio_hashes":              c.BioHashes != nil && *c.BioHashes == bioHashes,
		"bio_index":                     c.BioIndex["eintraege"] == float64(bioHashes) && c.BioIndex["menschen"] == float64(nullifiers) && c.BioIndex["erklaerung"] != nil,
		"proof_server_sync_queue":       c.Proof["readable"] == true,
		"evm_mirror_sync_queue":         c.Spiegel["readable"] == true,
		"Hinweis":                       !slices.ContainsFunc(c.Notes, func(n string) bool { return strings.Contains(n, "could not be read") }),
	} {
		if !ok {
			t.Errorf("%s: %s traegt nicht den Wert der Datenbank: %+v", wo, was, b)
		}
	}
}

func healthTestAufbau(t *testing.T) (*ChainState, *APIServer) {
	t.Helper()
	cs := newConcurrentTransferTestState(t)
	cs.stopEVMMirrorFlushWorkerForTest()
	// Reste anderer Tests machten den Bericht schon ohne Lesefehler zu "warn".
	if _, err := cs.db.Exec(`DELETE FROM registration_recovery; DELETE FROM evm_mirror_sync_queue; DELETE FROM proof_server_sync_queue`); err != nil {
		t.Fatal(err)
	}
	poolLesenInFolge.Store(0)
	messungVergessen()
	t.Cleanup(messungVergessen)
	a := &APIServer{state: cs, blockchain: nachspielDAG(cs)}
	cs.GetFinalizedCheckpoint() // im Knoten laedt ihn finalitaetBeimStart, lange vor der ersten Anfrage
	return cs, a
}

// Missbrauch: Der Pool ist voll (viele Anfragen zugleich genuegen). Vorher
// wartete jede Anfrage an vielen Stellen ohne Grenze auf eine Verbindung. Jetzt
// kommt jede nach healthLeseFrist zurueck, auch wenn mehrere auf dieselbe
// Messung der Geldmenge warten. Danach stimmen die Zahlen sofort wieder.
func TestHealthCombined_VollerPoolKommtNachDerFristZurueck_RealDB(t *testing.T) {
	if healthLeseFrist > 4*time.Second {
		t.Errorf("healthLeseFrist ist %v, deploy-c1.sh wartet nur 5 s auf die ganze Antwort", healthLeseFrist)
	}
	cs, a := healthTestAufbau(t)
	leeren := func() {
		if _, err := cs.db.Exec(`DELETE FROM nullifiers; DELETE FROM bio_hashes`); err != nil {
			t.Errorf("Leeren: %v", err)
		}
	}
	leeren()
	t.Cleanup(leeren)
	for i, n := range []string{"0xa1", "0xa2", "0xa3"} {
		if err := cs.SaveNullifier(context.Background(), n, distTestAddr(0x7a10+i)); err != nil {
			t.Fatal(err)
		}
	}
	if err := cs.SaveBioHash("b1", distTestAddr(0x7a01), ""); err != nil {
		t.Fatal(err)
	}

	freigeben := vollerPool(t, cs)
	fertigInnerhalb(t, "drei Anfragen zugleich bei vollem Pool", healthLeseFrist+time.Second, func() {
		var alle sync.WaitGroup
		for range 3 {
			alle.Go(func() {
				b, roh := healthAbfragen(t, a, context.Background())
				nichtsLesbar(t, "voller Pool", b)
				if strings.Contains(roh, "deadline") {
					t.Error("die oeffentliche Antwort nennt den Fehler der Datenbank")
				}
			})
		}
		alle.Wait()
	})

	// Wer auflegt, wartet nicht; der Bericht wird trotzdem fertig.
	aufgelegt, auflegen := context.WithCancel(context.Background())
	auflegen()
	fertigInnerhalb(t, "abgebrochene Anfrage", healthLeseFrist/3, func() {
		if b, _ := healthAbfragen(t, a, aufgelegt); b.Chain.Status != "unhealthy" {
			t.Errorf("abgebrochene Anfrage: Status %q", b.Chain.Status)
		}
	})
	freigeben()
	bauFertig(t, &a.healthAntwort)
	verbindungFrei(t, cs, "nach dem vollen Pool")

	// Weder die abgelaufene noch die abgebrochene Messung bleibt fuer andere im
	// Zwischenspeicher.
	b, _ := healthAbfragen(t, a, context.Background())
	allesLesbar(t, "freier Pool", b, 3, 1)
}

// Missbrauch: Wer mitten in einer Abfrage auflegt, kostet keine Verbindung der
// Datenbank (H1 der Pruefung von #834). Haengt die Abfrage am Fragenden, verwirft
// lib/pq die Verbindung, und die naechste Anfrage baut eine neue auf.
func TestHealthCombined_AuflegenKostetKeineVerbindung_RealDB(t *testing.T) {
	cs, a := healthTestAufbau(t)
	sichtStatt(t, cs, "nullifiers", `WHERE (SELECT pg_sleep(0.4) IS NOT NULL)`)
	vorher := cs.db.Stats().MaxOpenConnections
	cs.db.SetMaxOpenConns(1)
	t.Cleanup(func() { cs.db.SetMaxOpenConns(vorher) })
	verbindung := func() (pid int) {
		if err := cs.db.QueryRow(`SELECT pg_backend_pid()`).Scan(&pid); err != nil {
			t.Fatal(err)
		}
		return pid
	}
	erste := verbindung()
	ctx, auflegen := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer auflegen()
	healthAbfragen(t, a, ctx)
	a.healthAntwort.mu.Lock()
	laeuft := a.healthAntwort.laeuft != nil
	a.healthAntwort.mu.Unlock()
	if ctx.Err() == nil || !laeuft {
		t.Fatalf("der Test hat nicht waehrend der Abfrage aufgelegt (%v, laeuft noch: %v)", ctx.Err(), laeuft)
	}
	bauFertig(t, &a.healthAntwort)
	if jetzt := verbindung(); jetzt != erste {
		t.Errorf("nach dem Auflegen eine neue Verbindung: %d statt %d", jetzt, erste)
	}
}

// Fehlt eine Tabelle, meldet genau diese Zahl "nicht lesbar". Vorher standen
// dort 0 Menschen oder 0 Eintraege, und eine nicht lesbare Reserve des Pools
// galt als 0 -- es saehe aus, als fehlte Geld.
func TestHealthCombined_FehlendeTabelleIstNichtNull_RealDB(t *testing.T) {
	cs, a := healthTestAufbau(t)
	ohne := func(tabelle string, pruefen func(b healthBericht)) {
		t.Helper()
		if _, err := cs.db.Exec(`ALTER TABLE ` + tabelle + ` RENAME TO ` + tabelle + `_weg`); err != nil {
			t.Fatal(err)
		}
		defer func() {
			if _, err := cs.db.Exec(`ALTER TABLE ` + tabelle + `_weg RENAME TO ` + tabelle); err != nil {
				t.Errorf("Aufraeumen %s: %v", tabelle, err)
			}
			messungVergessen()
		}()
		messungVergessen()
		b, roh := healthAbfragen(t, a, context.Background())
		if strings.Contains(roh, "does not exist") {
			t.Errorf("ohne %s: die oeffentliche Antwort nennt den Fehler der Datenbank", tabelle)
		}
		pruefen(b)
	}
	ohne("nullifiers", func(b healthBericht) {
		if b.Chain.Nullifiers != nil || b.Chain.BioIndex["menschen"] != nil || b.Chain.BioHashes == nil || !b.menschenHinweis() {
			t.Errorf("ohne nullifiers: %+v", b.Chain)
		}
	})
	ohne("bio_hashes", func(b healthBericht) {
		if b.Chain.BioHashes != nil || b.Chain.BioIndex["eintraege"] != nil || b.Chain.Nullifiers == nil || !b.menschenHinweis() {
			t.Errorf("ohne bio_hashes: %+v", b.Chain)
		}
	})
	ohne("liquidity_pool", func(b healthBericht) {
		if g := b.Chain.Geldmenge; g["measured"] != nil || g["measured_error"] != supplyNichtMessbar || g["reconciled"] != nil {
			t.Errorf("ohne liquidity_pool: %v", g)
		}
		if parts, err := cs.supplyBreakdown(context.Background()); err == nil {
			t.Errorf("Aufteilung ohne lesbare Reserve: %v", parts)
		}
	})
}

// Ein Fehler der Datenbank wird gemerkt wie bisher (sonst fragte ihn jede
// Anfrage neu ab), aber eine fehlende Zeile des Pools ist kein Fehler.
func TestMeasuredTotalAEQ_WasGemerktWird_RealDB(t *testing.T) {
	cs, _ := healthTestAufbau(t)
	bg := context.Background()
	if _, err := cs.db.Exec(`DELETE FROM liquidity_pool`); err != nil {
		t.Fatal(err)
	}
	if _, ok, grund := cs.MeasuredTotalAEQ(bg); !ok {
		t.Errorf("ohne Zeile in liquidity_pool: nicht messbar (%s)", grund)
	}
	messungVergessen()
	if _, err := cs.db.Exec(`ALTER TABLE chain_accounts RENAME TO chain_accounts_weg`); err != nil {
		t.Fatal(err)
	}
	_, ok, _ := cs.MeasuredTotalAEQ(bg)
	if _, err := cs.db.Exec(`ALTER TABLE chain_accounts_weg RENAME TO chain_accounts`); err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Error("ohne chain_accounts messbar")
	}
	if _, ok, _ := cs.MeasuredTotalAEQ(bg); ok {
		t.Error("der Fehler der Datenbank wurde nicht gemerkt")
	}
}

// sichtStatt ersetzt tabelle durch eine Sicht auf sie mit dem Zusatz sicht, etwa
// einer Bedingung, die wartet oder scheitert.
func sichtStatt(t *testing.T, cs *ChainState, tabelle, sicht string) (zurueck func()) {
	t.Helper()
	return abfrageStatt(t, cs, tabelle, `SELECT * FROM `+tabelle+`_weg `+sicht)
}

// abfrageStatt ersetzt tabelle durch eine Sicht mit dieser Abfrage; die Tabelle
// heisst solange <tabelle>_weg.
func abfrageStatt(t *testing.T, cs *ChainState, tabelle, abfrage string) (zurueck func()) {
	t.Helper()
	if _, err := cs.db.Exec(`ALTER TABLE ` + tabelle + ` RENAME TO ` + tabelle + `_weg; CREATE VIEW ` + tabelle + ` AS ` + abfrage); err != nil {
		t.Fatal(err)
	}
	f := sync.OnceFunc(func() {
		messungVergessen()
		if _, err := cs.db.Exec(`DROP VIEW ` + tabelle + `; ALTER TABLE ` + tabelle + `_weg RENAME TO ` + tabelle); err != nil {
			t.Errorf("Aufraeumen %s: %v", tabelle, err)
		}
	})
	t.Cleanup(f)
	return f
}

// Eine Summe, die laenger dauert als eine Anfrage wartet, laeuft weiter, und die
// naechste Anfrage bekommt sie. Haengt die Messung an der Anfrage, beginnt jede
// von vorn, und die Geldmenge ist nie messbar (N2 der Pruefung von #833).
func TestMeasuredTotalAEQ_LangsameSummeWirdTrotzdemFertig_RealDB(t *testing.T) {
	cs, a := healthTestAufbau(t)
	sichtStatt(t, cs, "liquidity_pool", `WHERE (SELECT pg_sleep(4) IS NOT NULL)`)
	fertigInnerhalb(t, "Anfrage waehrend der Messung", healthLeseFrist+900*time.Millisecond, func() {
		b, _ := healthAbfragen(t, a, context.Background())
		if b.Chain.Geldmenge["measured"] != nil || !b.fehlt("supply_reconciliation") {
			t.Errorf("Geldmenge nach der Frist: %v, %v", b.Chain.Geldmenge, b.Chain.Notes)
		}
	})
	// Kuerzer als eine neue Messung braeuchte.
	ctx, abbruch := context.WithTimeout(context.Background(), 2*time.Second)
	defer abbruch()
	if _, ok, grund := cs.MeasuredTotalAEQ(ctx); !ok {
		t.Errorf("die laufende Messung kam nicht an: %s", grund)
	}
}

// Bekommt die Messung keine Verbindung, endet sie nach supplyMessFrist, auch wenn
// der Fragende laenger wartet. Gemerkt wird das nicht: Sonst bestimmte ein kurz
// voller Pool noch eine Minute lang die Antwort fuer alle.
func TestMeasuredTotalAEQ_AblaufDerMessfristWirdNichtGemerkt_RealDB(t *testing.T) {
	cs, _ := healthTestAufbau(t)
	freigeben := vollerPool(t, cs)
	fertigInnerhalb(t, "Messung bei vollem Pool", supplyMessFrist+time.Second, func() {
		if _, ok, grund := cs.MeasuredTotalAEQ(context.Background()); ok || grund != supplyNichtMessbar {
			t.Errorf("ohne Verbindung: messbar=%v, Grund %q", ok, grund)
		}
	})
	freigeben()
	if _, ok, grund := cs.MeasuredTotalAEQ(context.Background()); !ok {
		t.Errorf("Pool wieder frei, aber nicht messbar: %s", grund)
	}
}

// Auch nach einer Panik in der Messung kommen die Wartenden frei, und die
// naechste Anfrage misst neu.
func TestSupplyMessen_PanikGibtDenPlatzFrei(t *testing.T) {
	messungVergessen()
	t.Cleanup(messungVergessen)
	m := &supplyMessung{fertig: make(chan struct{}), reason: supplyNichtMessbar}
	measuredSupplyMu.Lock()
	measuredSupplyLaeuft = m
	measuredSupplyMu.Unlock()
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("ohne Datenbank keine Panik -- der Test prueft nichts")
			}
		}()
		(&ChainState{}).supplyMessen(m)
	}()
	select {
	case <-m.fertig:
	default:
		t.Error("die Wartenden kommen nicht frei")
	}
	measuredSupplyMu.Lock()
	defer measuredSupplyMu.Unlock()
	if m.ok || measuredSupplyLaeuft != nil || !measuredSupplyCache.fetched.IsZero() {
		t.Errorf("nach der Panik: messbar=%v, Platz belegt=%v, gemerkt=%v", m.ok, measuredSupplyLaeuft != nil, measuredSupplyCache.fetched)
	}
	measuredSupplyLaeuft = nil // sonst wartet das Aufraeumen auf m
}

// Missbrauch: Wer auf die Messung eines anderen wartet und auflegt, gibt sofort
// auf. Viele abgebrochene Anfragen starten zusammen hoechstens eine Messung.
func TestMeasuredTotalAEQ_WartenAufAndereEndetMitDerAnfrage_RealDB(t *testing.T) {
	cs, _ := healthTestAufbau(t)
	freigeben := vollerPool(t, cs)
	aufgelegt, auflegen := context.WithCancel(context.Background())
	auflegen()
	var erste *supplyMessung
	for i := range 50 {
		fertigInnerhalb(t, "abgebrochene Anfrage hinter einer Messung", time.Second, func() {
			if _, ok, grund := cs.MeasuredTotalAEQ(aufgelegt); ok || grund != supplyNichtMessbar {
				t.Errorf("abgebrochene Anfrage: messbar=%v, Grund %q", ok, grund)
			}
		})
		measuredSupplyMu.Lock()
		m := measuredSupplyLaeuft
		measuredSupplyMu.Unlock()
		if i == 0 {
			erste = m
		}
		if m == nil || m != erste {
			t.Fatalf("Anfrage %d begann eine eigene Messung", i+1)
		}
	}
	freigeben()
	fertigInnerhalb(t, "Messung danach", healthLeseFrist, func() {
		if _, ok, grund := cs.MeasuredTotalAEQ(context.Background()); !ok {
			t.Errorf("danach nicht messbar: %s", grund)
		}
	})
}

// Missbrauch: Eine Messung, die nie fertig wird, haelt /api/status hoechstens
// statusMessFrist auf, und wer auflegt, wartet gar nicht.
func TestStatus_WartetNichtLaengerAufDieMessung_RealDB(t *testing.T) {
	if statusMessFrist <= 5*time.Second || statusMessFrist >= supplyMessFrist {
		t.Errorf("statusMessFrist ist %v: laenger als statement_timeout (5 s), kuerzer als supplyMessFrist (%v)", statusMessFrist, supplyMessFrist)
	}
	_, a := statusTestAufbau(t)
	haengt := &supplyMessung{fertig: make(chan struct{})}
	measuredSupplyMu.Lock()
	measuredSupplyLaeuft = haengt
	measuredSupplyMu.Unlock()
	defer func() {
		measuredSupplyMu.Lock()
		measuredSupplyLaeuft = nil
		measuredSupplyMu.Unlock()
		close(haengt.fertig)
	}()
	aufgelegt, auflegen := context.WithCancel(context.Background())
	auflegen()
	fertigInnerhalb(t, "wer auflegt, hinter einer haengenden Messung", time.Second, func() {
		if s := statusAbfragen(t, a, aufgelegt); s["stand_veraltet"] != true {
			t.Errorf("nicht als veraltet gekennzeichnet: %v", s)
		}
	})
	fertigInnerhalb(t, "/api/status hinter einer haengenden Messung", statusAntwortFrist, func() {
		s := statusAbfragen(t, a, context.Background())
		if s["stand_veraltet"] != nil || s["supply_measured"] != nil || s["supply_measured_error"] != supplyNichtMessbar {
			t.Errorf("%v, %v, %v", s["stand_veraltet"], s["supply_measured"], s["supply_measured_error"])
		}
	})
}

// Auch die Aufteilung der Geldmenge haelt die Frist ein, wenn die Summe schon
// gemerkt ist.
func TestHealthCombined_AufteilungHaeltDieFristEin_RealDB(t *testing.T) {
	cs, a := healthTestAufbau(t)
	if _, ok, grund := cs.MeasuredTotalAEQ(context.Background()); !ok {
		t.Fatal(grund)
	}
	vollerPool(t, cs)
	lesefehlerVergessen()
	t.Cleanup(lesefehlerVergessen)
	fertigInnerhalb(t, "Aufteilung bei vollem Pool", healthLeseFrist+time.Second, func() {
		b, _ := healthAbfragen(t, a, context.Background())
		lesefehlerMu.Lock()
		if _, ok := lesefehlerZuletzt["[SUPPLY] breakdown failed"]; !ok {
			t.Error("der Fehler der Aufteilung steht nicht im Log")
		}
		lesefehlerMu.Unlock()
		if g := b.Chain.Geldmenge; g["measured"] == nil || g["breakdown"] != nil || g["breakdown_error"] == nil || !b.fehlt("supply_reconciliation") {
			t.Errorf("Geldmenge: %v, %v", g, b.Chain.Notes)
		}
	})
}

// Ist nur eine der drei Marken der Tagesrunde nicht lesbar, fehlt genau sie, und
// der Bericht ist nicht gesund. Die Rundenmarke haelt dabei die Frist ein.
func TestHealthCombined_EinzelneMarkeNichtLesbar_RealDB(t *testing.T) {
	cs, a := healthTestAufbau(t)
	if _, err := cs.db.Exec(`INSERT INTO chain_config (key, value) VALUES ('last_ubi_at','5'),('last_distribution_round_at','7'),('next_ubi_at','9')
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`); err != nil {
		t.Fatal(err)
	}
	pruefe := func(wo, sicht, weg string) {
		t.Helper()
		zurueck := sichtStatt(t, cs, "chain_config", sicht)
		defer zurueck()
		b, roh := healthAbfragen(t, a, context.Background())
		v := b.Chain.Verteilung
		if v["healthy"] != false || v["problem"] != verteilungNichtLesbar || !b.fehlt("distribution") || strings.Contains(roh, "division") {
			t.Errorf("%s: %v, %v", wo, v, b.Chain.Notes)
		}
		for feld, wert := range map[string]any{"last_payout_at": 5.0, "last_round_at": 7.0, "next_attempt_at": 9.0} {
			if feld == weg {
				wert = nil
			}
			if v[feld] != wert && !(feld == "next_attempt_at" && strings.Contains(sicht, "pg_sleep")) {
				t.Errorf("%s: %s = %v, erwartet %v", wo, feld, v[feld], wert)
			}
		}
	}
	pruefe("next_ubi_at", `WHERE key <> 'next_ubi_at' OR 1/(length(key)-11) = 1`, "next_attempt_at")
	pruefe("Rundenmarke", `WHERE key <> 'last_distribution_round_at' OR pg_sleep(4.5) IS NOT NULL`, "last_round_at")
}

// Der Gesamtstatus sagt, wenn eine Angabe fehlt (N3 der Pruefung von #833).
func TestHealthCombined_FehlendeAngabeIstNichtGesund_RealDB(t *testing.T) {
	cs, a := healthTestAufbau(t)
	if b, _ := healthAbfragen(t, a, context.Background()); b.Chain.Status != "healthy" {
		t.Fatalf("alles lesbar: Status %q, Hinweise %q", b.Chain.Status, b.Chain.Notes)
	}
	for tabelle, feld := range map[string]string{"vorbehalte_offen": "vorbehalte", "liquidity_pool": "supply_reconciliation", "chain_config": "distribution"} {
		messungVergessen()
		zurueck := sichtStatt(t, cs, tabelle, `WHERE 1/(SELECT 0) = 1`)
		b, _ := healthAbfragen(t, a, context.Background())
		zurueck()
		if !b.fehlt(feld) {
			t.Errorf("ohne %s: Status %q, Hinweise %q", tabelle, b.Chain.Status, b.Chain.Notes)
		}
	}
}

// lesefehlerVergessen: Der naechste Lesefehler jeder Stelle steht wieder im Log.
func lesefehlerVergessen() {
	lesefehlerMu.Lock()
	defer lesefehlerMu.Unlock()
	clear(lesefehlerZuletzt)
}

// logVon: was waehrend fn auf der Standardausgabe landet, auch von Arbeitern, die
// ein frueherer Test zurueckliess. Umgelenkt wird der Dateideskriptor: Die
// Variable os.Stdout lesen diese Arbeiter gleichzeitig. Eine Datei statt einer
// Pipe, damit viel Ausgabe fn nicht anhaelt.
func logVon(t *testing.T, fn func()) string {
	t.Helper()
	datei, err := os.Create(filepath.Join(t.TempDir(), "ausgabe"))
	if err != nil {
		t.Fatal(err)
	}
	defer datei.Close()
	aus := int(os.Stdout.Fd())
	alt, err := unix.Dup(aus)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(alt)
	if err := unix.Dup2(int(datei.Fd()), aus); err != nil {
		t.Fatal(err)
	}
	func() {
		defer func() {
			if err := unix.Dup2(alt, aus); err != nil {
				t.Error(err)
			}
		}()
		fn()
	}()
	b, err := os.ReadFile(datei.Name())
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Missbrauch: Fremde fuellen mit Anfragen das Log nicht. Je Stelle steht ein
// Lesefehler hoechstens einmal je Minute da, nach einem Abbruch durch den
// Aufrufer gar keiner. Jede Stelle nennt aber ihren Fehler.
func TestLesefehlerMelden_Gedrosselt(t *testing.T) {
	lesefehlerVergessen()
	t.Cleanup(lesefehlerVergessen)
	bg := context.Background()
	abgebrochen, abbrechen := context.WithCancel(bg)
	abbrechen()
	abgelaufen, ende := context.WithTimeout(bg, 0)
	defer ende()
	log := logVon(t, func() {
		lesefehlerMelden(abgebrochen, "[A]", errors.New("nie"))
		for range 100 {
			lesefehlerMelden(bg, "[A]", errors.New("eins"))
			lesefehlerMelden(abgelaufen, "[B]", errors.New("zwei"))
		}
	})
	if log != "[A]: eins\n[B]: zwei\n" {
		t.Errorf("Log: %q", log)
	}
	lesefehlerMu.Lock()
	lesefehlerZuletzt["[A]"] = time.Now().Add(-lesefehlerAbstand)
	lesefehlerMu.Unlock()
	if log := logVon(t, func() { lesefehlerMelden(bg, "[A]", errors.New("drei")) }); log != "[A]: drei\n" {
		t.Errorf("nach dem Abstand: %q", log)
	}

	// Jede Angabe, die fehlt, nennt ihren Fehler im Log (H4), und die Anzeige
	// verdeckt nicht den der Hintergrundarbeit.
	db := sql.OpenDB(fehlerVerbinder{})
	defer db.Close()
	cs := newTestState()
	cs.db = db
	messungVergessen()
	t.Cleanup(messungVergessen)
	lesefehlerVergessen()
	log = logVon(t, func() {
		healthAbfragen(t, &APIServer{state: cs, blockchain: nachspielDAG(cs)}, bg)
		cs.CountUnrecoveredRegistrations()
	})
	for _, stelle := range []string{"proof_server_sync_queue", "evm_mirror_sync_queue", "vorbehalte_offen", "health/combined: last_payout_at", "health/combined: last_round_at", "health/combined: next_attempt_at", "health/combined: nullifiers", "health/combined: bio_hashes", "health/combined: registration_recovery", "[RECOVERY] ⚠ registration_recovery", "[SUPPLY] could not measure"} {
		if n := strings.Count(log, stelle); n != 1 {
			t.Errorf("%s steht %d Mal im Log, erwartet 1", stelle, n)
		}
	}
}

// Ein Grund fuer degraded ist oeffentlich, auch ueber die uebersprungene
// Tagesrunde (N1 der Pruefung von #833). Kein Aufrufer setzt einen Fehler im
// Wortlaut ein. Der Test kennt dafuer nur die Namen im Grund: Ein unbekannter
// faellt auf; was in einem bekannten steht, prueft er nicht.
func TestDegraded_GruendeOhneFehlerImWortlaut(t *testing.T) {
	setzt := regexp.MustCompile(`SetBootstrapDegraded\(|degradedReason \+?= |const reason = `)
	fehler := regexp.MustCompile(`(?i)err\b|%v|%w|\.Error\(`)
	text := regexp.MustCompile("`[^`]*`" + `|"(?:[^"\\]|\\.)*"`)
	name := regexp.MustCompile(`[A-Za-z_]\w*`)
	reasonGesetzt := regexp.MustCompile(`\breason [:+]?= `)
	// Was ausser festem Text in einem Grund stehen darf: Hoehe, Nummer, Wallet,
	// Hash und beleg (ein fester Text aus evmBelegtRegistrierung). Ein neuer Name
	// kommt erst nach einem Blick auf seine Herkunft hierher.
	erlaubt := map[string]bool{}
	for _, n := range strings.Fields("SetBootstrapDegraded degradedReason const string fmt Sprintf len batch block Height id wallet beleg txHash") {
		erlaubt[n] = true
	}
	dateien, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	stellen := 0
	for _, f := range append(dateien, "../../../cmd/aequitasd/main.go") {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		roh, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		src := string(roh)
		for _, o := range setzt.FindAllStringIndex(src, -1) {
			// Die Anweisung bis zum Zeilenende auf Klammertiefe 0.
			tiefe, bis := 0, o[0]
			for ; bis < len(src) && (src[bis] != '\n' || tiefe > 0); bis++ {
				switch src[bis] {
				case '(':
					tiefe++
				case ')':
					tiefe--
				}
			}
			stellen++
			a := src[o[0]:bis]
			if fehler.MatchString(a) {
				t.Errorf("%s: %s", f, a)
			}
			// "reason" ist der Parameter von SetBootstrapDegraded selbst oder ein
			// "const reason", das der Test als eigene Stelle findet und das bis
			// hierher nichts verdeckt.
			davor := src[max(0, o[0]-400):bis]
			_, seither, konstant := strings.Cut(davor, "const reason = ")
			erlaubt["reason"] = strings.HasPrefix(a, "SetBootstrapDegraded(reason string)") ||
				konstant && !reasonGesetzt.MatchString(seither)
			for _, n := range name.FindAllString(text.ReplaceAllString(a, ""), -1) {
				if !erlaubt[n] {
					t.Errorf("%s: %s im Grund, Herkunft ungeprueft: %s", f, n, a)
				}
			}
		}
	}
	if stellen < 9 {
		t.Errorf("nur %d Stellen gefunden -- sucht der Test noch das Richtige?", stellen)
	}
}

// Die Texte der Anzeige nennen nie einen Fehler im Wortlaut (HN7 der
// Nachpruefung von #832): weder den der Tagesrunde noch den der
// Checkpoint-Runde.
func TestHealthCombined_GruendeOhneFehlertext(t *testing.T) {
	db := fmt.Errorf("UBI: %w", errors.New(datenbankText))
	if g := VerteilungFehlerOeffentlich(db); g == "" || strings.Contains(g, "geheim") || strings.Contains(g, "UBI") {
		t.Errorf("Grund einer gescheiterten Runde: %q", g)
	}
	if g := VerteilungFehlerOeffentlich(fmt.Errorf("%s: %w", datenbankText, ErrLebensnachweiseOffen)); g != ErrLebensnachweiseOffen.Error() {
		t.Errorf("Grund bei offenen Lebensnachweisen: %q", g)
	}
	main, err := os.ReadFile("../../../cmd/aequitasd/main.go")
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(main), `RecordDistributionOutcome("failed", keeper.VerteilungFehlerOeffentlich(err))`); n != 1 {
		t.Errorf("main.go nutzt VerteilungFehlerOeffentlich %d Mal, erwartet 1", n)
	}
	for _, z := range strings.Split(string(main), "\n") {
		if strings.Contains(z, "RecordDistributionOutcome(") && strings.Contains(z, "err.Error()") {
			t.Errorf("main.go gibt einen Fehler im Wortlaut weiter: %s", strings.TrimSpace(z))
		}
	}

	// Ohne Signierschluessel scheitert die Checkpoint-Runde mit einem Fehler.
	jetzt := time.Now().Unix()
	dag := newOrphanTestDAG()
	takt := func(alter int64) any {
		jetzt += checkpointSlotLaenge
		b := &Block{Hash: "0xb1", Timestamp: jetzt - alter}
		dag.blocks = map[string]*Block{b.Hash: b}
		dag.letzterEigenerBlock.Store(b.Hash)
		dag.checkpointTakt(&Leitung{ich: "0xa", leiter: "0xa"}, jetzt)
		return dag.CheckpointStand()["letzter_fehler"]
	}
	if g := takt(checkpointWahlMindestAlt); g != "Runde gescheitert (Details im Knotenlog)" {
		t.Errorf("gescheiterte Checkpoint-Runde: %q", g)
	}
	if g := takt(checkpointHoechstensAlt + 1); g != "kein Block im erlaubten Alter" {
		t.Errorf("Checkpoint ohne passenden Block: %q", g)
	}
}
