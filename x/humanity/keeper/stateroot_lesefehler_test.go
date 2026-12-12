package keeper

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Missbrauch (Lesefehler bei den Schluesseln der Wurzel): chain_config ist
// nicht lesbar. Vorher rechneten StateRoot, stateRootMitCheckpoint und
// StateRootComponentBreakdown mit last_ubi_at "" weiter, als fehlte der
// Schluessel. Jetzt gibt es keine Wurzel ("") und keine Bestandteile (Fehler),
// und der Endpunkt antwortet 503 ohne den Fehlertext. Ein fehlender Schluessel
// bleibt kein Fehler: Dann gibt es eine Wurzel, nur eine andere.
func TestStateRoot_LesefehlerGibtKeineWurzel_RealDB(t *testing.T) {
	truncateDistTestTables(t)
	cs := testKnoten(t, "unused-stateroot-lesefehler-test.json")
	if !cs.useDB {
		t.Fatal("expected a live PostgreSQL connection (cs.useDB == false) -- check DATABASE_URL")
	}
	if err := cs.setConfigValueDB("last_ubi_at", "1234"); err != nil {
		t.Fatal(err)
	}
	mit := cs.StateRoot()
	if mit == "" {
		t.Fatal("StateRoot leer, obwohl chain_config lesbar ist")
	}
	dag := nachspielDAG(cs)
	a := &APIServer{blockchain: dag}

	zurueck := chainConfigWeg(t, cs)
	if r := cs.StateRoot(); r != "" {
		t.Errorf("StateRoot bei einem Lesefehler: %q, erwartet \"\"", r)
	}
	if r := cs.stateRootMitCheckpoint(""); r != "" {
		t.Errorf("stateRootMitCheckpoint bei einem Lesefehler: %q, erwartet \"\"", r)
	}
	if b, err := cs.StateRootComponentBreakdown(); err == nil {
		t.Errorf("StateRootComponentBreakdown ohne Fehler (StateRoot %q, last_ubi_at %q)", b.StateRoot, b.LastUBIAt)
	}
	if _, err := dag.DivergenzAuskunftFuer(); err == nil {
		t.Error("DivergenzAuskunftFuer ohne Fehler")
	}
	rec := httptest.NewRecorder()
	a.handleStateRootComponents(rec, httptest.NewRequest(http.MethodGet, "/api/debug/stateroot-components", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("Endpunkt antwortet %d, erwartet 503 (Antwort %q)", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "chain_config") {
		t.Errorf("Endpunkt gibt den Datenbankfehler heraus: %q", rec.Body.String())
	}
	zurueck()

	if r := cs.StateRoot(); r != mit {
		t.Errorf("StateRoot danach %q, vorher %q", r, mit)
	}
	if b := bestandteile(t, cs); b.StateRoot != mit || b.LastUBIAt != "1234" {
		t.Errorf("Bestandteile danach: StateRoot %q, last_ubi_at %q", b.StateRoot, b.LastUBIAt)
	}
	if _, err := cs.db.Exec(`DELETE FROM chain_config WHERE key = 'last_ubi_at'`); err != nil {
		t.Fatal(err)
	}
	if ohne := cs.StateRoot(); ohne == "" || ohne == mit {
		t.Errorf("StateRoot ohne last_ubi_at: %q (mit: %q); erwartet eine andere, nicht leere Wurzel", ohne, mit)
	}
}

// Missbrauch (Lesefehler beim Blockbau): chain_config ist nicht lesbar. Vorher
// trug der Block eine Wurzel, die mit last_ubi_at "" gerechnet war. Jetzt
// entsteht in diesem Takt kein Block (Grund stateroot_unlesbar), und der
// Auftrag bleibt liegen. Gegenprobe: Mit lesbarer chain_config entsteht der
// Block, mit der Wurzel von StateRoot.
func TestProduceBlock_OhneLesbareStateRootKeinBlock_RealDB(t *testing.T) {
	truncateDistTestTables(t)
	cs := testKnoten(t, "unused-stateroot-lesefehler-test.json")
	if !cs.useDB {
		t.Fatal("expected a live PostgreSQL connection (cs.useDB == false) -- check DATABASE_URL")
	}
	if err := cs.setConfigValueDB("last_ubi_at", "1234"); err != nil {
		t.Fatal(err)
	}
	vorherW := wirtschaftAktivOverride.Load()
	wirtschaftAktivOverride.Store(1)
	t.Cleanup(func() { wirtschaftAktivOverride.Store(vorherW) })
	dag := nachspielDAG(cs)
	self := "0x00000000000000000000000000000000000000b8"
	dag.selfProposer, dag.nodeID = self, self
	// Bloecke dieses Erzeugers aus frueheren Laeufen loeschen: Sonst haelt
	// die Sperre gegen eine zweite Instanz (HasBlockFromProposerAtHeight)
	// den Blockbau an, bevor die StateRoot gerechnet wird.
	bloeckeLoeschen := func() {
		if _, err := cs.db.Exec(`DELETE FROM chain_blocks WHERE lower(proposer) = $1`, self); err != nil {
			t.Fatal(err)
		}
	}
	bloeckeLoeschen()
	t.Cleanup(bloeckeLoeschen)
	dag.AddTransaction(Transaction{Type: "transfer", Wallet: "0xa", To: "0xb", BuchAt: time.Now().Unix() - 7*86400 - 1000})

	zurueck := chainConfigWeg(t, cs)
	produktionLetzterGrnd.Store("")
	b := dag.ProduceBlock()
	grund, _ := produktionLetzterGrnd.Load().(string)
	zurueck()
	if b != nil {
		t.Fatalf("Block gebaut (StateRoot %q), obwohl chain_config nicht lesbar war", b.StateRoot)
	}
	if grund != "stateroot_unlesbar" {
		t.Fatalf("Grund %q, erwartet stateroot_unlesbar", grund)
	}
	dag.txMu.Lock()
	liegen := len(dag.pendingTxs)
	dag.txMu.Unlock()
	if liegen != 1 {
		t.Errorf("%d Auftraege liegen, erwartet 1", liegen)
	}

	erwartet := cs.StateRoot()
	produktionLetzterGrnd.Store("")
	if b = dag.ProduceBlock(); b == nil {
		grund, _ = produktionLetzterGrnd.Load().(string)
		t.Fatalf("Gegenprobe: kein Block mit lesbarer chain_config (Grund %q)", grund)
	}
	if b.StateRoot == "" || b.StateRoot != erwartet {
		t.Errorf("Gegenprobe: StateRoot im Block %q, erwartet %q", b.StateRoot, erwartet)
	}
}

// Missbrauch (Lesefehler erst beim Vergleich der Wurzel): Die Sicherung vor
// dem Block gelingt, danach wird chain_config unlesbar, waehrend das
// Nachspielen in dbTx auf die Zeile des Senders wartet. Vorher las der
// Vergleich last_ubi_at als "" und zaehlte eine Abweichung, die es nicht gibt
// (der Zaehler kann eine Heilung ausloesen, autoheal.go). Jetzt weist das
// Nachspielen den Block ab, ohne gezaehlte Abweichung, und dbTx rollt zurueck:
// Konten und last_ubi_at stehen in der Datenbank wie vorher. Der Ruecklauf im
// Speicher schreibt danach in chain_config, das noch fehlt; also startet der
// Knoten unter der Sperre neu (zurueckrollenOderNeustart, Code 9).
func TestNachspielen_LesefehlerBeimWurzelVergleichWeistAb_RealDB(t *testing.T) {
	truncateDistTestTables(t)
	cs := testKnoten(t, "unused-stateroot-lesefehler-test.json")
	if !cs.useDB {
		t.Fatal("expected a live PostgreSQL connection (cs.useDB == false) -- check DATABASE_URL")
	}
	sender, empfaenger := distTestAddr(341), distTestAddr(342)
	cs.mu.Lock()
	if err := cs.saveAccountToDB(&AccountState{Address: sender, Balance: NewDecimal(100)}); err != nil {
		cs.mu.Unlock()
		t.Fatal(err)
	}
	cs.mu.Unlock()
	if err := cs.setConfigValueDB("last_ubi_at", "1234"); err != nil {
		t.Fatal(err)
	}
	dag := nachspielDAG(cs)
	block := &Block{Height: 1, Hash: "stateroot-lesefehler-1", Proposer: distTestAddr(343), StateRoot: "behauptet",
		Transactions: []Transaction{{Type: "transfer", Wallet: sender, To: empfaenger, Amount: 10}}}
	code, unterSperre := neustartMerken(t, cs)

	ctx, abbrechen := context.WithTimeout(context.Background(), 30*time.Second)
	defer abbrechen()
	fremd, err := cs.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer fremd.Rollback()
	if _, err := fremd.Exec(`SELECT 1 FROM chain_accounts WHERE address = $1 FOR UPDATE`, sender); err != nil {
		t.Fatal(err)
	}
	var fremdPID int
	if err := fremd.QueryRow(`SELECT pg_backend_pid()`).Scan(&fremdPID); err != nil {
		t.Fatal(err)
	}
	ergebnis := make(chan bool, 1)
	go func() { ergebnis <- dag.replayTransactions(block, false) }()
	wartetAufSperre(t, cs, fremdPID)
	zurueck := chainConfigWeg(t, cs)
	if err := fremd.Rollback(); err != nil {
		t.Fatal(err)
	}
	var nachgespielt bool
	select {
	case nachgespielt = <-ergebnis:
	case <-time.After(30 * time.Second):
		t.Fatal("Nachspielen nach 30 s nicht fertig")
	}
	zurueck()

	if nachgespielt {
		t.Error("Block nachgespielt, obwohl die Schluessel der Wurzel nicht lesbar waren")
	}
	if *code != 9 || !*unterSperre {
		t.Errorf("Neustart: Code %d, unter der Sperre %v; erwartet 9 unter der Sperre", *code, *unterSperre)
	}
	dag.stateRootMismatchesMu.Lock()
	gezaehlt := len(dag.stateRootMismatches) + len(dag.stateRootEcht) + len(dag.stateRootGeschwister)
	dag.stateRootMismatchesMu.Unlock()
	if gezaehlt != 0 {
		t.Errorf("Abweichung gezaehlt (%d Eintraege), obwohl nichts verglichen werden konnte", gezaehlt)
	}
	sperreFrei(t, cs)
	kontoInDB(t, cs, sender, 100)
	kontoNichtInDB(t, cs, empfaenger)
	if v, ok := configDB(t, cs, "last_ubi_at"); !ok || v != "1234" {
		t.Errorf("last_ubi_at danach: %q, vorhanden %v; erwartet \"1234\"", v, ok)
	}
}

// Missbrauch (Lesefehler im Divergenz-Waechter): Ohne lesbare eigene
// Bestandteile verglich der Waechter Werte aus last_ubi_at "" mit dem Seed und
// meldete eine Abweichung, die es nicht gibt. Jetzt fragt er in dieser Runde
// keinen Seed. Gegenprobe: Mit lesbarer chain_config fragt er.
func TestDivergenzWaechter_OhneEigeneBestandteileKeinVergleich_RealDB(t *testing.T) {
	truncateDistTestTables(t)
	cs := testKnoten(t, "unused-stateroot-lesefehler-test.json")
	if !cs.useDB {
		t.Fatal("expected a live PostgreSQL connection (cs.useDB == false) -- check DATABASE_URL")
	}
	var anfragen atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		anfragen.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"state_root":"anders","ruhe_seit_s":3600,"offen":0}`))
	}))
	defer srv.Close()
	dag := nachspielDAG(cs)
	dag.syncPeerMu.Lock()
	dag.trustedSeeds = map[string]bool{srv.URL: true}
	dag.syncPeerMu.Unlock()
	vorherRuhe := letzteEigeneUeberweisungNs.Load()
	letzteEigeneUeberweisungNs.Store(time.Now().Add(-time.Hour).UnixNano())
	t.Cleanup(func() { letzteEigeneUeberweisungNs.Store(vorherRuhe) })
	hoehe := dag.heightSchnell.Load()
	peerEchteHoeheMu.Lock()
	peerEchteHoehe[srv.URL], peerEchteHoeheAt[srv.URL], peerEchteHoeheEigene[srv.URL] = hoehe, time.Now(), hoehe
	peerEchteHoeheMu.Unlock()
	t.Cleanup(func() {
		peerEchteHoeheMu.Lock()
		delete(peerEchteHoehe, srv.URL)
		delete(peerEchteHoeheAt, srv.URL)
		delete(peerEchteHoeheEigene, srv.URL)
		peerEchteHoeheMu.Unlock()
	})
	ungueltig, vergleiche := divergenzAuskunftUngueltig.Load(), divergenzVergleiche.Load()

	zurueck := chainConfigWeg(t, cs)
	dag.divergenzEinmalPruefen()
	zurueck()
	if n := anfragen.Load(); n != 0 || divergenzAuskunftUngueltig.Load() != ungueltig || divergenzVergleiche.Load() != vergleiche {
		t.Errorf("Waechter fragte den Seed trotz unlesbarer eigener Bestandteile (%d Anfragen, ungueltig %d -> %d, Vergleiche %d -> %d)",
			n, ungueltig, divergenzAuskunftUngueltig.Load(), vergleiche, divergenzVergleiche.Load())
	}

	dag.divergenzEinmalPruefen()
	if anfragen.Load() == 0 && divergenzAuskunftUngueltig.Load() == ungueltig {
		t.Error("Gegenprobe: Waechter fragte den Seed auch mit lesbarer chain_config nicht -- der Testaufbau erreicht den Vergleich nicht")
	}
}
