package keeper

// Nr. 159: /api/health/combined ist oeffentlich und fragt die Datenbank an
// vielen Stellen. Alle zusammen haben eine Frist (healthLeseFrist), und was
// nicht zu lesen war, steht in der Antwort als nicht lesbar, nie als 0.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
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
		"Hinweis":                       b.menschenHinweis(),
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
	messungVergessen()
	t.Cleanup(messungVergessen)
	a := &APIServer{state: cs, blockchain: nachspielDAG(cs)}
	cs.GetFinalizedCheckpoint() // im Knoten laedt ihn NewBlockDAG, lange vor der ersten Anfrage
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
	if err := cs.SaveBioHash("b1", distTestAddr(0x7a01)); err != nil {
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

	// Wer auflegt, haelt nichts auf.
	aufgelegt, auflegen := context.WithCancel(context.Background())
	auflegen()
	fertigInnerhalb(t, "abgebrochene Anfrage", healthLeseFrist/3, func() {
		b, _ := healthAbfragen(t, a, aufgelegt)
		nichtsLesbar(t, "abgebrochene Anfrage", b)
	})
	freigeben()
	verbindungFrei(t, cs, "nach dem vollen Pool")

	// Weder die abgelaufene noch die abgebrochene Messung bleibt fuer andere im
	// Zwischenspeicher.
	b, _ := healthAbfragen(t, a, context.Background())
	allesLesbar(t, "freier Pool", b, 3, 1)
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

// Missbrauch: Wer auf die Messung eines anderen wartet und auflegt, gibt sofort
// auf und haelt keinen Platz. Danach misst der Naechste.
func TestMeasuredTotalAEQ_WartenAufAndereEndetMitDerAnfrage_RealDB(t *testing.T) {
	cs, _ := healthTestAufbau(t)
	measuredSupplyPlatz <- struct{}{} // ein anderer misst
	belegt := true
	frei := func() {
		if belegt {
			belegt = false
			<-measuredSupplyPlatz
		}
	}
	defer frei()
	aufgelegt, auflegen := context.WithCancel(context.Background())
	auflegen()
	fertigInnerhalb(t, "abgebrochene Anfrage hinter einer Messung", time.Second, func() {
		if _, ok, grund := cs.MeasuredTotalAEQ(aufgelegt); ok || grund != supplyNichtMessbar {
			t.Errorf("abgebrochene Anfrage: messbar=%v, Grund %q", ok, grund)
		}
	})
	frei()
	fertigInnerhalb(t, "Messung danach", healthLeseFrist, func() {
		if _, ok, grund := cs.MeasuredTotalAEQ(context.Background()); !ok {
			t.Errorf("danach nicht messbar: %s", grund)
		}
	})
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
