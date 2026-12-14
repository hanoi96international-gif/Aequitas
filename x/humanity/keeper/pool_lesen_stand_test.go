package keeper

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// H3 der Pruefung von #823: Ist der Pool nicht lesbar, brechen Tausch,
// Liquiditaet, die Wege ins Fluchtkonto und die Tagesrunde ab. Das soll in
// /api/health/combined stehen und die Wache rot machen, nicht nur im Log.

// poolLesenZuruecksetzen setzt die Zahlen von pool_lesen fuer einen Test auf 0
// und stellt am Ende den Stand davor wieder her.
func poolLesenZuruecksetzen(t *testing.T) {
	t.Helper()
	zahlen := []*atomic.Int64{&poolLesenFehler, &poolLesenInFolge, &poolLesenFehlerAt, &poolLesenLetzteMeldung}
	alt := make([]int64, len(zahlen))
	for i, z := range zahlen {
		alt[i] = z.Load()
		z.Store(0)
	}
	t.Cleanup(func() {
		for i, z := range zahlen {
			z.Store(alt[i])
		}
	})
}

// poolLesenZahlen liest die Zahlen aus PoolLesenStand, also so, wie
// /api/health/combined sie zeigt.
func poolLesenZahlen(t *testing.T) (fehler, inFolge, fehlerAt int64) {
	t.Helper()
	m := PoolLesenStand()
	return m["fehler"].(int64), m["fehler_in_folge"].(int64), m["letzter_fehler_at"].(int64)
}

// MISSBRAUCH: Die Transaktion des Vorgangs ist gescheitert, der Pool ist
// darin nicht lesbar. pool_lesen zaehlt jeden Fehler, und fehler_in_folge
// bleibt ueber 0, bis ein Lesen gelingt. Ein Fehler, den der Aufrufer mit
// einem abgebrochenen ctx selbst ausloest, zaehlt nicht. Ein gelungenes Lesen
// setzt nur die Folge auf 0, nicht den Zaehler.
func TestPoolLesenStand_ZaehltBisZumNaechstenLesen_RealDB(t *testing.T) {
	cs, _ := poolTestKnoten(t, "unused-pool-lesen-stand-test.json")
	poolLesenZuruecksetzen(t)
	lesen := func(ctx context.Context) error {
		cs.mu.Lock()
		defer cs.mu.Unlock()
		return cs.reloadPoolFromDBCtx(ctx)
	}
	tx, err := cs.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`SELECT 1/0`); err == nil {
		t.Fatal("Testaufbau: SELECT 1/0 ohne Fehler")
	}
	vorher := time.Now().Unix()
	for i := int64(1); i <= 2; i++ {
		if err := lesen(withTx(context.Background(), tx)); err == nil {
			t.Fatal("Lesen in einer gescheiterten Transaktion ohne Fehler")
		}
		if f, folge, at := poolLesenZahlen(t); f != i || folge != i || at < vorher {
			t.Fatalf("nach %d Fehlern: fehler=%d, fehler_in_folge=%d, letzter_fehler_at=%d (ab %d)", i, f, folge, at, vorher)
		}
	}
	abgebrochen, abbrechen := context.WithCancel(context.Background())
	abbrechen()
	if err := lesen(withTx(abgebrochen, tx)); !errors.Is(err, context.Canceled) {
		t.Fatalf("Lesen mit abgebrochenem ctx: %v, erwartet context.Canceled", err)
	}
	if f, folge, _ := poolLesenZahlen(t); f != 2 || folge != 2 {
		t.Fatalf("nach abgebrochenem ctx: fehler=%d, fehler_in_folge=%d; erwartet 2 und 2", f, folge)
	}
	if err := lesen(context.Background()); err != nil {
		t.Fatal(err)
	}
	if f, folge, _ := poolLesenZahlen(t); f != 2 || folge != 0 {
		t.Fatalf("nach gelungenem Lesen: fehler=%d, fehler_in_folge=%d; erwartet 2 und 0", f, folge)
	}
}

// /api/health/combined zeigt pool_lesen. Solange fehler_in_folge ueber 0 ist,
// steht chain.status nicht auf "healthy", und ein Hinweis nennt den Pool;
// nach einem gelungenen Lesen steht der Hinweis nicht mehr da.
func TestPoolLesenStand_ImGesundheitsbericht_RealDB(t *testing.T) {
	cs, _ := poolTestKnoten(t, "unused-pool-lesen-bericht-test.json")
	poolLesenZuruecksetzen(t)
	a := &APIServer{state: cs, blockchain: nachspielDAG(cs)}
	bericht := func() (status string, poolHinweis bool, box map[string]interface{}) {
		t.Helper()
		rec := httptest.NewRecorder()
		a.handleCombinedHealth(rec, httptest.NewRequest("GET", "/api/health/combined", nil))
		var out struct {
			Chain struct {
				Status string   `json:"status"`
				Notes  []string `json:"notes"`
			} `json:"chain"`
			PoolLesen map[string]interface{} `json:"pool_lesen"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("Bericht ist kein JSON: %v", err)
		}
		for _, n := range out.Chain.Notes {
			if strings.Contains(n, "liquidity_pool could not be read") {
				poolHinweis = true
			}
		}
		return out.Chain.Status, poolHinweis, out.PoolLesen
	}
	if _, hinweis, box := bericht(); hinweis || box == nil || box["fehler_in_folge"] != float64(0) {
		t.Fatalf("lesbarer Pool: Hinweis %v, pool_lesen %v", hinweis, box)
	}
	tx, err := cs.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`SELECT 1/0`); err == nil {
		t.Fatal("Testaufbau: SELECT 1/0 ohne Fehler")
	}
	cs.mu.Lock()
	err = cs.reloadPoolFromDBCtx(withTx(context.Background(), tx))
	cs.mu.Unlock()
	if err == nil {
		t.Fatal("Lesen in einer gescheiterten Transaktion ohne Fehler")
	}
	status, hinweis, box := bericht()
	if status == "healthy" || !hinweis {
		t.Fatalf("Pool nicht lesbar: status %q, Hinweis %v", status, hinweis)
	}
	if box["fehler_in_folge"] != float64(1) || box["fehler"] != float64(1) {
		t.Fatalf("pool_lesen %v, erwartet fehler und fehler_in_folge 1", box)
	}
	cs.mu.Lock()
	err = cs.reloadPoolFromDBCtx(context.Background())
	cs.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if _, hinweis, box := bericht(); hinweis || box["fehler_in_folge"] != float64(0) {
		t.Fatalf("wieder lesbar: Hinweis %v, pool_lesen %v", hinweis, box)
	}
}

// MISSBRAUCH (Log fluten): Ein dauerhaft nicht lesbarer Pool schreibt
// hoechstens eine Meldung je poolLesenMeldeAbstand ins Log, auch wenn viele
// Vorgaenge zugleich scheitern.
func TestPoolLesenStand_MeldetHoechstensEinmalJeAbstand(t *testing.T) {
	poolLesenZuruecksetzen(t)
	const start = 1_900_000_000
	for _, f := range []struct {
		jetzt    int64
		erwartet bool
	}{
		{start, true},
		{start, false},
		{start + poolLesenMeldeAbstand - 1, false},
		{start + poolLesenMeldeAbstand, true},
		{start + poolLesenMeldeAbstand + 1, false},
		{start + 3*poolLesenMeldeAbstand, true},
	} {
		if got := poolLesenMeldenJetzt(f.jetzt); got != f.erwartet {
			t.Fatalf("poolLesenMeldenJetzt(%d) = %v, erwartet %v", f.jetzt-start, got, f.erwartet)
		}
	}
	// Zwei Aufrufer haben dieselbe letzte Meldung gelesen, bevor einer sie
	// ersetzt hat: Nur der erste meldet.
	gelesen := poolLesenLetzteMeldung.Load()
	if !poolLesenMeldenSeit(gelesen, start+5*poolLesenMeldeAbstand) {
		t.Fatal("erster Aufrufer meldet nicht")
	}
	if poolLesenMeldenSeit(gelesen, start+5*poolLesenMeldeAbstand) {
		t.Fatal("zweiter Aufrufer mit demselben gelesenen Wert meldet auch")
	}
	// Gleichzeitig: In jeder Runde starten 64 Goroutinen zugleich (Schranke)
	// mit derselben Zeit; genau eine darf melden.
	for runde := int64(0); runde < 200; runde++ {
		jetzt := start + (10+runde)*poolLesenMeldeAbstand
		var bereit, fertig sync.WaitGroup
		los := make(chan struct{})
		var gemeldet atomic.Int64
		for i := 0; i < 64; i++ {
			bereit.Add(1)
			fertig.Add(1)
			go func() {
				defer fertig.Done()
				bereit.Done()
				<-los
				if poolLesenMeldenJetzt(jetzt) {
					gemeldet.Add(1)
				}
			}()
		}
		bereit.Wait()
		close(los)
		fertig.Wait()
		if n := gemeldet.Load(); n != 1 {
			t.Fatalf("Runde %d, 64 gleichzeitige Fehler: %d Meldungen, erwartet 1", runde, n)
		}
	}
}

// H7 der Nachpruefung von #823: Springt die Uhr zurueck, meldet das Log beim
// naechsten Fehler wieder, statt zu schweigen, bis die Uhr den alten Stand
// erreicht. Auch dann meldet von zwei Aufrufern mit demselben gelesenen Wert
// nur einer.
func TestPoolLesenStand_MeldetNachZurueckgesprungenerUhr(t *testing.T) {
	poolLesenZuruecksetzen(t)
	const start = 1_900_000_000
	for _, f := range []struct {
		jetzt    int64
		erwartet bool
	}{
		{start, true},
		{start - 3600, true},
		{start - 3600, false},
		{start - 3600 + poolLesenMeldeAbstand - 1, false},
		{start - 3600 + poolLesenMeldeAbstand, true},
		{start - 3600 + poolLesenMeldeAbstand - 1, true},
	} {
		if got := poolLesenMeldenJetzt(f.jetzt); got != f.erwartet {
			t.Fatalf("poolLesenMeldenJetzt(%d) = %v, erwartet %v", f.jetzt-start, got, f.erwartet)
		}
	}
	gelesen := poolLesenLetzteMeldung.Load()
	if !poolLesenMeldenSeit(gelesen, gelesen-10) {
		t.Fatal("erster Aufrufer meldet nach zurueckgesprungener Uhr nicht")
	}
	if poolLesenMeldenSeit(gelesen, gelesen-10) {
		t.Fatal("zweiter Aufrufer mit demselben gelesenen Wert meldet auch")
	}
}

// MISSBRAUCH (H6 der Nachpruefung von #823): Nach einem Neustart stehen die
// Zahlen auf 0. Ist der Pool dann nicht lesbar, zaehlt PoolLesenBeimStart
// den Fehler, und die Wache bleibt rot. Ohne Datenbank zaehlt es nichts.
func TestPoolLesenBeimStart_ZaehltEinenFehler(t *testing.T) {
	poolLesenZuruecksetzen(t)
	(&ChainState{}).PoolLesenBeimStart()
	if f, folge, _ := poolLesenZahlen(t); f != 0 || folge != 0 {
		t.Fatalf("ohne Datenbank: fehler=%d, fehler_in_folge=%d; erwartet 0 und 0", f, folge)
	}
	db, err := sql.Open("postgres", "host=/nicht/vorhanden sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	vorher := time.Now().Unix()
	(&ChainState{db: db}).PoolLesenBeimStart()
	if f, folge, at := poolLesenZahlen(t); f != 1 || folge != 1 || at < vorher {
		t.Fatalf("Pool nicht lesbar: fehler=%d, fehler_in_folge=%d, letzter_fehler_at=%d (ab %d); erwartet 1, 1", f, folge, at, vorher)
	}
}

// PoolLesenBeimStart beweist, dass der Pool lesbar ist, und setzt die Folge
// auf 0. Den Pool im Speicher aendert es nicht.
func TestPoolLesenBeimStart_LiestOhneDenSpeicherZuAendern_RealDB(t *testing.T) {
	cs, _ := poolTestKnoten(t, "unused-pool-start-test.json")
	poolLesenZuruecksetzen(t)
	poolLesenInFolge.Store(2)
	cs.mu.Lock()
	cs.pool.ReserveAEQ = NewDecimal(555)
	cs.mu.Unlock()
	cs.PoolLesenBeimStart()
	if f, folge, _ := poolLesenZahlen(t); f != 0 || folge != 0 {
		t.Fatalf("lesbarer Pool: fehler=%d, fehler_in_folge=%d; erwartet 0 und 0", f, folge)
	}
	if p := poolImSpeicher(cs); p.aeq != 555 {
		t.Fatalf("Speicher veraendert (%v); PoolLesenBeimStart soll nur zaehlen", p.aeq)
	}
	if _, err := cs.db.Exec(`DELETE FROM liquidity_pool WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	poolLesenInFolge.Store(2)
	cs.PoolLesenBeimStart()
	if f, folge, _ := poolLesenZahlen(t); f != 0 || folge != 0 {
		t.Fatalf("ohne Zeile (noch nie gespeichert): fehler=%d, fehler_in_folge=%d; erwartet 0 und 0", f, folge)
	}
}

// MISSBRAUCH (voller Pool beim Start): PoolLesenBeimStart wartet hoechstens
// poolLeseFrist auf eine Verbindung und zaehlt den Fehler; der Start geht
// danach weiter.
func TestPoolLesenBeimStart_VollerPoolMitFrist_RealDB(t *testing.T) {
	cs, _ := poolTestKnoten(t, "unused-pool-start-frist-test.json")
	poolLesenZuruecksetzen(t)
	vollerPool(t, cs)
	fertig := innerhalb(t, "PoolLesenBeimStart bei vollem Pool", poolLeseFrist-time.Second, poolLeseFrist+5*time.Second, cs.PoolLesenBeimStart)
	select {
	case <-fertig:
	case <-time.After(poolLeseFrist + 15*time.Second):
		t.Fatal("PoolLesenBeimStart wartet bei vollem Pool ohne Grenze")
	}
	if f, folge, _ := poolLesenZahlen(t); f != 1 || folge != 1 {
		t.Fatalf("Fehler durch poolLeseFrist nicht gezaehlt: fehler=%d, fehler_in_folge=%d", f, folge)
	}
}
