package keeper

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
)

// OFFEN Nr. 105, Teil 3b: Befunde der Pruefung 7963498953 (an #831).

// MISSBRAUCH (N1): Der Flush hat die alten Werte schon gelesen und haengt in
// Postgres, waehrend ein Resync alle Konten ersetzt und den Spiegel neu
// aufbaut. Danach schreibt der Flush die alten Werte darueber. Er muss die
// Adressen wieder vormerken, damit der naechste Takt die neuen schreibt; sonst
// bliebe der alte Wert stehen, bis das Konto wieder bewegt wird.
func TestSpiegelFlush_ResyncDazwischen_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	cs.stopEVMMirrorFlushWorkerForTest()
	spiegelTestLeeren(t, cs, spiegelTestVertrag)
	addrs := spiegelAdressen(cs, 0x7100, 2) // Guthaben 1 und 2
	weg, bleibt := addrs[0], addrs[1]

	// Die Zeile isHuman von weg sperren: Der Flush schreibt weg zuerst und
	// haengt dort; bleibt kommt danach, und der Neuaufbau trifft weg nicht.
	slot := mappingSlot(common.HexToAddress(weg).Bytes(), spiegelSlotIsHuman()).Hex()
	if err := cs.SaveStorageSlot(spiegelTestVertrag, slot, common.Hash{}.Hex()); err != nil {
		t.Fatal(err)
	}
	tx, err := cs.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	var pid int
	if err := tx.QueryRow(`SELECT pg_backend_pid() FROM evm_storage WHERE address = $1 AND slot = $2 FOR UPDATE`, spiegelTestVertrag, slot).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	fertig := make(chan []string, 1)
	go func() { fertig <- cs.flushEVMMirrorChunk(spiegelTestVertrag, []string{weg, bleibt}) }()
	wartetAufSperre(t, cs, pid)

	cs.mu.Lock()
	cs.replaceInMemoryFromSnapshotLocked(&StateSnapshot{Accounts: []*AccountState{{Address: bleibt, Balance: NewDecimal(7), IsHuman: true}}})
	cs.mu.Unlock()
	if err := cs.MigrateEVMFromGoState(spiegelTestVertrag); err != nil {
		t.Fatal(err)
	}
	neu := common.BigToHash(aeqToWei(7)).Hex()
	if got := readBalanceOfSlotFromDB(t, cs, spiegelTestVertrag, bleibt); got != neu {
		t.Fatalf("Vorbedingung: %q nach dem Neuaufbau, erwartet %q", got, neu)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if offen := <-fertig; len(offen) != 0 {
		t.Fatalf("der Flush meldet %v als nicht geschrieben", offen)
	}
	if got, alt := readBalanceOfSlotFromDB(t, cs, spiegelTestVertrag, bleibt), common.BigToHash(aeqToWei(2)).Hex(); got != alt {
		t.Fatalf("Vorbedingung: %q nach dem haengenden Flush, erwartet den alten Wert %q", got, alt)
	}
	alleVorgemerkt(t, cs, "nach dem Resync neben dem Flush", map[string][]string{spiegelTestVertrag: addrs})
	cs.flushEVMMirrorDirty()
	if got := readBalanceOfSlotFromDB(t, cs, spiegelTestVertrag, bleibt); got != neu {
		t.Errorf("%q im Spiegel nach dem naechsten Takt, erwartet %q", got, neu)
	}
	alleVorgemerkt(t, cs, "nach dem naechsten Takt", nil)
}

// MISSBRAUCH (N2): Haengt der Arbeiter auf einer toten Verbindung, haelt er
// evmMirrorFlushMu ohne Grenze. Das Beenden wartet darauf hoechstens
// spiegelBeendenFrist.
func TestSpiegelBeenden_HaengenderArbeiter(t *testing.T) {
	cs, _ := newMirrorRoutingTestState(t)
	cs.stopEVMMirrorFlushWorkerForTest()
	cs.SyncBalancesToEVM(spiegelTestVertrag, spiegelAdressen(cs, 0x7200, 1)...)
	cs.evmMirrorFlushMu.Lock()
	defer cs.evmMirrorFlushMu.Unlock()
	fertigInnerhalb(t, "FlushEVMMirrorNow neben einem haengenden Arbeiter", spiegelBeendenFrist+3*time.Second, cs.FlushEVMMirrorNow)
}

// Beim Beenden kommen die Belege vor dem Spiegel: Dauert der Spiegel, sind sie
// schon geschrieben, wenn ein harter Stopp folgt.
func TestSpiegelBeenden_BelegeZuerst(t *testing.T) {
	roh, err := os.ReadFile("../../../cmd/aequitasd/main.go")
	if err != nil {
		t.Fatal(err)
	}
	quelle := string(roh)
	belege, spiegel := "chainState.FlushTxReceiptsNow()", "chainState.FlushEVMMirrorNow()"
	if strings.Count(quelle, belege) != 1 || strings.Count(quelle, spiegel) != 1 {
		t.Fatal("main.go ruft die beiden Flushes nicht genau einmal")
	}
	if strings.Index(quelle, belege) > strings.Index(quelle, spiegel) {
		t.Error("main.go schreibt den Spiegel vor den Belegen")
	}
}

// eintragSetzen: eine Zeile der Warteschlange, alterStunden alt, seit faellig
// (nil: ohne next_retry_at, wie vor der Umstellung).
func eintragSetzen(t *testing.T, cs *ChainState, addr string, faellig any, tot bool, alterStunden int) {
	t.Helper()
	if _, err := cs.db.Exec(`INSERT INTO evm_mirror_sync_queue (address, contract_addr, next_retry_at, dead, created_at)
VALUES ($1, $2, $3, $4, NOW() - $5 * INTERVAL '1 hour')`, addr, spiegelTestVertrag, faellig, tot, alterStunden); err != nil {
		t.Fatal(err)
	}
}

func schlangeLeeren(t *testing.T, cs *ChainState) {
	t.Helper()
	if _, err := cs.db.Exec(`DELETE FROM evm_mirror_sync_queue`); err != nil {
		t.Fatal(err)
	}
}

// eintraege: die Adressen der Warteschlange, sortiert.
func eintraege(t *testing.T, cs *ChainState) []string {
	t.Helper()
	var s string
	if err := cs.db.QueryRow(`SELECT coalesce(string_agg(address, ',' ORDER BY address), '') FROM evm_mirror_sync_queue`).Scan(&s); err != nil {
		t.Fatal(err)
	}
	if s == "" {
		return nil
	}
	return strings.Split(s, ",")
}

// N3: Bei vollem Pool wartet das Laden der Warteschlange hoechstens seine
// Frist.
func TestSpiegelWarteschlange_LadenBeiVollemPool_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	cs.stopEVMMirrorFlushWorkerForTest()
	freigeben := vollerPool(t, cs)
	fertigInnerhalb(t, "LoadEVMMirrorSyncQueue bei vollem Pool", spiegelSchreibFrist+3*time.Second, func() {
		if e := cs.LoadEVMMirrorSyncQueue(); len(e) != 0 {
			t.Errorf("%d Eintraege ohne Verbindung", len(e))
		}
	})
	freigeben()
	verbindungFrei(t, cs, "nach dem Laden bei vollem Pool")
}

// N3: Ein aufgegebener Eintrag (dead) kommt nicht wieder; einer ohne
// next_retry_at (vor der Umstellung) kommt vor 200 faelligen.
func TestSpiegelWarteschlange_AufgegebenUndOhneZeit_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	cs.stopEVMMirrorFlushWorkerForTest()
	schlangeLeeren(t, cs)
	spiegelTestLeeren(t, cs, spiegelTestVertrag)
	if _, err := cs.db.Exec(`INSERT INTO evm_mirror_sync_queue (address, contract_addr, next_retry_at, created_at)
SELECT '0x' || lpad(to_hex(x'7300'::int + i), 40, '0'), $1, 1, NOW() - INTERVAL '2 hours' FROM generate_series(1, 200) AS i`, spiegelTestVertrag); err != nil {
		t.Fatal(err)
	}
	tot, ohneZeit := distTestAddr(0x7400), distTestAddr(0x7401)
	eintragSetzen(t, cs, tot, 0, true, 3)
	eintragSetzen(t, cs, ohneZeit, nil, false, 1)
	erster := cs.LoadEVMMirrorSyncQueue()
	if len(erster) != 200 || !slices.Contains(erster, evmMirrorSyncQueueEntry{ohneZeit, spiegelTestVertrag}) {
		t.Errorf("erster Durchgang: %d Eintraege, der ohne next_retry_at dabei: %t", len(erster), slices.Contains(erster, evmMirrorSyncQueueEntry{ohneZeit, spiegelTestVertrag}))
	}
	zweiter := cs.LoadEVMMirrorSyncQueue()
	if len(zweiter) != 1 {
		t.Errorf("zweiter Durchgang: %d Eintraege, erwartet den einen uebrigen", len(zweiter))
	}
	if e := (evmMirrorSyncQueueEntry{tot, spiegelTestVertrag}); slices.Contains(erster, e) || slices.Contains(zweiter, e) {
		t.Error("ein aufgegebener Eintrag wurde wieder geladen")
	}
}

// H2: Nach einem Neustart weiss der Knoten nicht, ob die Tabelle leer ist. Eine
// geglueckte Schreibung loescht deshalb auch einen aufgegebenen Eintrag, den
// kein Durchgang mehr laedt. Steht nur noch ein solcher da, gilt die Tabelle
// nicht als leer.
func TestSpiegelWarteschlange_AufgegebenerNachNeustartGeloescht_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	cs.stopEVMMirrorFlushWorkerForTest()
	schlangeLeeren(t, cs)
	spiegelTestLeeren(t, cs, spiegelTestVertrag)
	addr := spiegelAdressen(cs, 0x7500, 1)[0]
	eintragSetzen(t, cs, addr, 0, true, 1)
	RetryEVMMirrorSyncQueue(cs)
	if cs.evmMirrorQueueLeer.Load() {
		t.Error("die Tabelle gilt als leer, obwohl ein aufgegebener Eintrag dasteht")
	}
	cs.SyncBalancesToEVM(spiegelTestVertrag, addr)
	cs.flushEVMMirrorDirty()
	if e := eintraege(t, cs); len(e) != 0 {
		t.Errorf("nach der geglueckten Schreibung noch in der Warteschlange: %v", e)
	}
	RetryEVMMirrorSyncQueue(cs)
	if !cs.evmMirrorQueueLeer.Load() {
		t.Error("die leere Tabelle gilt nicht als leer -- jeder Teil fragt sie umsonst")
	}
}

// Ist die Datenbank weg, gilt die Tabelle nicht (mehr) als leer.
func TestSpiegelWarteschlange_LesefehlerHeisstNichtLeer(t *testing.T) {
	cs, _ := newMirrorRoutingTestState(t)
	cs.evmMirrorQueueLeer.Store(true)
	RetryEVMMirrorSyncQueue(cs)
	if cs.evmMirrorQueueLeer.Load() {
		t.Error("nach einem Lesefehler gilt die Tabelle als leer")
	}
}

// H2: Ein Eintrag, dessen Konto es nicht mehr gibt, verschwindet nach einem
// Tag, auch ein aufgegebener. Ein juengerer bleibt (das WAL schreibt ein neues
// Konto erst spaeter nach chain_accounts), ebenso einer mit Konto.
func TestSpiegelWarteschlange_OhneKontoNachEinemTagWeg_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	cs.stopEVMMirrorFlushWorkerForTest()
	schlangeLeeren(t, cs)
	spiegelTestLeeren(t, cs, spiegelTestVertrag)
	altOhne, altOhneTot, jungOhne, altMit := distTestAddr(0x7600), distTestAddr(0x7601), distTestAddr(0x7602), distTestAddr(0xabcd)
	if _, err := cs.db.Exec(`INSERT INTO chain_accounts (address, balance) VALUES ($1, 1)`, "0x"+strings.ToUpper(altMit[2:])); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := cs.db.Exec(`DELETE FROM chain_accounts WHERE lower(address) = $1`, altMit); err != nil {
			t.Errorf("Aufraeumen: %v", err)
		}
	})
	spaeter := time.Now().Unix() + 3600
	eintragSetzen(t, cs, altOhne, spaeter, false, 25)
	eintragSetzen(t, cs, altOhneTot, 0, true, 25)
	eintragSetzen(t, cs, jungOhne, spaeter, false, 23)
	eintragSetzen(t, cs, altMit, spaeter, false, 25)
	RetryEVMMirrorSyncQueue(cs)
	if got, want := eintraege(t, cs), []string{jungOhne, altMit}; !slices.Equal(got, want) {
		t.Errorf("in der Warteschlange: %v, erwartet %v", got, want)
	}
}

// H1: Paniert ein Teil, kommen seine Adressen in die Warteschlange, statt
// vergessen zu werden, und die der anderen Teile werden geschrieben.
func TestSpiegelFlush_PanikVergisstNichts_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	cs.stopEVMMirrorFlushWorkerForTest()
	schlangeLeeren(t, cs)
	spiegelTestLeeren(t, cs, spiegelTestVertrag)
	addrs := spiegelAdressen(cs, 0x7700, 2*evmMirrorFlushChunk)
	cs.mu.Lock()
	cs.accounts.Set(addrs[0], nil) // kontowerteFuerSpiegel paniert daran
	cs.mu.Unlock()
	cs.SyncBalancesToEVM(spiegelTestVertrag, addrs...)
	cs.flushEVMMirrorDirty()
	alleVorgemerkt(t, cs, "nach dem Takt mit einer Panik", nil)
	schlange := eintraege(t, cs)
	if len(schlange) != evmMirrorFlushChunk || !slices.Contains(schlange, addrs[0]) {
		t.Errorf("%d Adressen in der Warteschlange, erwartet die %d des Teils mit der Panik", len(schlange), evmMirrorFlushChunk)
	}
	for _, a := range addrs {
		if geschrieben := readBalanceOfSlotFromDB(t, cs, spiegelTestVertrag, a) != ""; geschrieben == slices.Contains(schlange, a) {
			t.Errorf("%s: geschrieben %t, in der Warteschlange %t", a, geschrieben, !geschrieben)
		}
	}
}

// N4: Beide Warteschlangen werden richtig gezaehlt, auch wenn die Verbindung
// nicht in UTC rechnet. Vorher wies Postgres die Anweisung ab, und die Anzeige
// meldete immer 0.
func TestSchlangenZaehlen_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	cs.stopEVMMirrorFlushWorkerForTest()
	cs.db.SetMaxOpenConns(1)
	if _, err := cs.db.Exec(`SET TIME ZONE 'Asia/Tokyo'`); err != nil {
		t.Fatal(err)
	}
	for _, s := range []struct {
		tabelle, spalten string
		welche           func(proof, spiegel schlangenStand) schlangenStand
	}{
		{"evm_mirror_sync_queue", "address, contract_addr", func(_, s schlangenStand) schlangenStand { return s }},
		{"proof_server_sync_queue", "bio_hash_key, wallet_address", func(p, _ schlangenStand) schlangenStand { return p }},
	} {
		leeren := func() {
			if _, err := cs.db.Exec(`DELETE FROM ` + s.tabelle); err != nil {
				t.Fatal(err)
			}
		}
		leeren()
		if st := s.welche(cs.schlangenZaehlen(context.Background())); st != (schlangenStand{}) {
			t.Errorf("%s leer: %+v", s.tabelle, st)
		}
		if _, err := cs.db.Exec(`INSERT INTO ` + s.tabelle + ` (` + s.spalten + `, dead, created_at) VALUES
('0xa1', '0xf1', FALSE, NOW() - INTERVAL '1 hour'), ('0xa2', '0xf1', FALSE, NOW() - INTERVAL '2 hours'), ('0xa3', '0xf1', TRUE, NOW() - INTERVAL '5 hours')`); err != nil {
			t.Fatal(err)
		}
		if st := s.welche(cs.schlangenZaehlen(context.Background())); st.wartend != 2 || st.tot != 1 || st.alterSek < 7200 || st.alterSek > 7260 || st.err != nil {
			t.Errorf("%s: %+v; erwartet 2 wartend, 1 aufgegeben, 7200 s alt, kein Fehler", s.tabelle, st)
		}
		leeren()
	}
}

// N4: Sind die Warteschlangen nicht lesbar, sagt die Anzeige das, statt 0 zu
// melden, und nennt den Fehler der Datenbank nicht. Bei vollem Pool warten
// beide Zaehler zusammen nur schlangenZaehlFrist, nicht jeder fuer sich (HN4
// der Pruefung 6467637111). deploy-c1.sh bricht eine Abfrage nach 5 s ab.
func TestSchlangenZaehlen_NichtLesbarInDerAnzeige_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	cs.stopEVMMirrorFlushWorkerForTest()
	schlangeLeeren(t, cs)
	if schlangenZaehlFrist > 4*time.Second {
		t.Errorf("schlangenZaehlFrist ist %v, deploy-c1.sh wartet nur 5 s auf die ganze Antwort", schlangenZaehlFrist)
	}
	freigeben := vollerPool(t, cs)
	fertigInnerhalb(t, "Zaehlen bei vollem Pool", schlangenZaehlFrist+time.Second, func() {
		if proof, spiegel := cs.schlangenZaehlen(context.Background()); proof.err == nil || spiegel.err == nil {
			t.Errorf("Zaehlen ohne Verbindung meldet keinen Fehler: %+v, %+v", proof, spiegel)
		}
	})
	// Legt der Fragende auf, endet das Warten sofort, nicht erst nach der Frist
	// (HN5 der Nachpruefung von #832).
	aufgelegt, auflegen := context.WithCancel(context.Background())
	auflegen()
	fertigInnerhalb(t, "Zaehlen nach abgebrochener Anfrage", schlangenZaehlFrist/3, func() {
		if proof, spiegel := cs.schlangenZaehlen(aufgelegt); proof.err == nil || spiegel.err == nil {
			t.Errorf("Zaehlen nach abgebrochener Anfrage meldet keinen Fehler: %+v, %+v", proof, spiegel)
		}
	})
	freigeben()
	verbindungFrei(t, cs, "nach dem Zaehlen bei vollem Pool")

	a := &APIServer{state: cs, blockchain: nachspielDAG(cs)}
	bericht := func() (hinweis bool, lesbar []any, roh string) {
		t.Helper()
		rec := httptest.NewRecorder()
		a.handleCombinedHealth(rec, httptest.NewRequest("GET", "/api/health/combined", nil))
		var out struct {
			Chain struct {
				Status string         `json:"status"`
				Notes  []string       `json:"notes"`
				Proof  map[string]any `json:"proof_server_sync_queue"`
				Evm    map[string]any `json:"evm_mirror_sync_queue"`
			} `json:"chain"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("Bericht ist kein JSON: %v", err)
		}
		hinweis = slices.ContainsFunc(out.Chain.Notes, func(n string) bool { return strings.Contains(n, "evm_mirror_sync_queue could not be read") })
		if hinweis && out.Chain.Status == "healthy" {
			t.Error("Status healthy trotz nicht lesbarer Warteschlange")
		}
		return hinweis, []any{out.Chain.Proof["readable"], out.Chain.Evm["readable"]}, rec.Body.String()
	}
	if hinweis, lesbar, _ := bericht(); hinweis || lesbar[0] != true || lesbar[1] != true {
		t.Errorf("lesbar: Hinweis %t, readable %v", hinweis, lesbar)
	}
	if _, err := cs.db.ExecContext(context.Background(), `ALTER TABLE evm_mirror_sync_queue RENAME TO evm_mirror_sync_queue_weg`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := cs.db.Exec(`ALTER TABLE evm_mirror_sync_queue_weg RENAME TO evm_mirror_sync_queue`); err != nil {
			t.Errorf("Aufraeumen: %v", err)
		}
	})
	hinweis, lesbar, roh := bericht()
	if !hinweis || lesbar[0] != true || lesbar[1] != false {
		t.Errorf("nicht lesbar: Hinweis %t, readable %v", hinweis, lesbar)
	}
	if strings.Contains(roh, "does not exist") {
		t.Error("die oeffentliche Antwort nennt den Fehler der Datenbank")
	}
}

// HN1 der Pruefung 6467637111: Der Abstand verdoppelt sich je Fehlschlag bis
// 4 Stunden und laeuft auch nach sehr vielen nicht ueber. Vorher wies Postgres
// den 59. Eintrag in Folge ab ("bigint out of range"): Beim Spiegel kam der
// Teil dann in jeden Takt zurueck, statt bis zum naechsten Versuch zu warten.
func TestSchlangen_AbstandLaeuftNichtUeber_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	cs.stopEVMMirrorFlushWorkerForTest()
	schlangeLeeren(t, cs)
	spiegelTestLeeren(t, cs, spiegelTestVertrag)
	addr, schluessel := distTestAddr(0x7800), "hn1-abstand"
	proofLeeren := func() {
		if _, err := cs.db.Exec(`DELETE FROM proof_server_sync_queue WHERE bio_hash_key = $1`, schluessel); err != nil {
			t.Errorf("Aufraeumen: %v", err)
		}
	}
	proofLeeren()
	t.Cleanup(proofLeeren)
	for _, s := range []struct {
		tabelle, wo string
		eintragen   func()
	}{
		{"evm_mirror_sync_queue", "address = '" + addr + "'", func() {
			if err := cs.spiegelSchlangeEintragen(context.Background(), addr, spiegelTestVertrag, "Test"); err != nil {
				t.Errorf("Eintragen beim Spiegel: %v", err)
			}
		}},
		{"proof_server_sync_queue", "bio_hash_key = '" + schluessel + "'", func() { cs.QueueProofServerSync(schluessel, addr, "Test") }},
	} {
		s.eintragen() // legt die Zeile mit attempts = 1 an
		for _, f := range []struct{ vorher, abstand int }{{1, 120}, {2, 240}, {7, 7680}, {8, 14400}, {19, 14400}, {58, 14400}, {63, 14400}, {5000, 14400}} {
			if _, err := cs.db.Exec(`UPDATE `+s.tabelle+` SET attempts = $1, next_retry_at = 0 WHERE `+s.wo, f.vorher); err != nil {
				t.Fatal(err)
			}
			s.eintragen()
			var versuche, abstand int
			var tot bool
			if err := cs.db.QueryRow(`SELECT attempts, next_retry_at - EXTRACT(EPOCH FROM last_attempt_at AT TIME ZONE current_setting('TimeZone'))::bigint, dead FROM `+s.tabelle+` WHERE `+s.wo).Scan(&versuche, &abstand, &tot); err != nil {
				t.Fatal(err)
			}
			if versuche != f.vorher+1 || abstand < f.abstand-1 || abstand > f.abstand+1 || tot != (versuche >= retryQueueMaxAttempts) {
				t.Errorf("%s nach %d Fehlschlaegen: attempts %d, naechster Versuch in %d s, aufgegeben %t; erwartet %d, %d s, %t",
					s.tabelle, f.vorher, versuche, abstand, tot, f.vorher+1, f.abstand, versuche >= retryQueueMaxAttempts)
			}
		}
	}
}

// HN2 der Pruefung 6467637111: Traegt der Flush eine Adresse ein, waehrend
// spiegelSchlangeLeerPruefen noch liest, gilt die Tabelle danach nicht als
// leer. Der Eintrag selbst waere hier fuer das Lesen noch unsichtbar; der Test
// setzt darum nur die Marke, wie es spiegelSchlangeEintragen danach tut.
func TestSpiegelWarteschlange_EintragWaehrendDerPruefung_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	cs.stopEVMMirrorFlushWorkerForTest()
	schlangeLeeren(t, cs)
	tx, err := cs.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	var pid int
	if err := tx.QueryRow(`SELECT pg_backend_pid()`).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`LOCK TABLE evm_mirror_sync_queue IN ACCESS EXCLUSIVE MODE`); err != nil {
		t.Fatal(err)
	}
	cs.evmMirrorQueueLeer.Store(false)
	fertig := make(chan struct{})
	go func() { defer close(fertig); cs.spiegelSchlangeLeerPruefen() }()
	wartetAufSperre(t, cs, pid)
	cs.evmMirrorQueueLeer.Store(false) // der Eintrag des Flush
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	<-fertig
	if cs.evmMirrorQueueLeer.Load() {
		t.Error("die Tabelle gilt als leer, obwohl waehrend des Lesens ein Eintrag kam -- er bliebe nach der Schreibung stehen")
	}
	cs.spiegelSchlangeLeerPruefen()
	if !cs.evmMirrorQueueLeer.Load() {
		t.Error("die leere Tabelle gilt nach einer ungestoerten Pruefung nicht als leer")
	}
}

// panikVerbinder: ein Anschluss, dessen Verbindungsaufbau paniert. Jeder
// Zugriff auf die Datenbank paniert dann im Aufrufer.
type panikVerbinder struct{ versuche atomic.Int64 }

func (p *panikVerbinder) Connect(context.Context) (driver.Conn, error) {
	p.versuche.Add(1)
	panic("panikVerbinder (Test)")
}

func (p *panikVerbinder) Driver() driver.Driver { return nil }

// HN2 der Pruefung 6467637111: Paniert erst das Schreiben und dann auch das
// Eintragen in die Warteschlange, bleiben alle Adressen vorgemerkt, die des
// Teils und die der folgenden, und der Takt endet nach diesem Teil.
func TestSpiegelFlush_PanikAuchBeimEintragenVergisstNichts(t *testing.T) {
	p := &panikVerbinder{}
	db := sql.OpenDB(p)
	t.Cleanup(func() { db.Close() })
	cs := &ChainState{db: db, accounts: newShardedAccounts()}
	cs.stopEVMMirrorFlushWorkerForTest()
	addrs := spiegelAdressen(cs, 0x7900, 2*evmMirrorFlushChunk)
	cs.SyncBalancesToEVM(spiegelTestVertrag, addrs...)
	cs.flushEVMMirrorDirty()
	if n := p.versuche.Load(); n != 2 {
		t.Errorf("%d Zugriffe auf die Datenbank, erwartet 2 (schreiben, eintragen)", n)
	}
	alleVorgemerkt(t, cs, "nach zwei Paniken in einem Teil", map[string][]string{spiegelTestVertrag: addrs})
}

// Die Anzeige nennt zu jeder Warteschlange deren eigene Zahlen, nicht die der
// anderen.
func TestSchlangenZaehlen_JedeMitIhrenZahlenInDerAnzeige_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	cs.stopEVMMirrorFlushWorkerForTest()
	leeren := func() {
		if _, err := cs.db.Exec(`DELETE FROM evm_mirror_sync_queue; DELETE FROM proof_server_sync_queue`); err != nil {
			t.Errorf("Leeren: %v", err)
		}
	}
	leeren()
	t.Cleanup(leeren)
	if _, err := cs.db.Exec(`INSERT INTO evm_mirror_sync_queue (address, contract_addr, dead, created_at) VALUES
('0xa1', '0xf1', FALSE, NOW() - INTERVAL '1 hour'), ('0xa2', '0xf1', TRUE, NOW()), ('0xa3', '0xf1', TRUE, NOW()), ('0xa4', '0xf1', TRUE, NOW());
INSERT INTO proof_server_sync_queue (bio_hash_key, wallet_address, dead, created_at) VALUES
('k1', '0xf1', FALSE, NOW() - INTERVAL '3 hours'), ('k2', '0xf1', FALSE, NOW()), ('k3', '0xf1', TRUE, NOW())`); err != nil {
		t.Fatal(err)
	}
	a := &APIServer{state: cs, blockchain: nachspielDAG(cs)}
	rec := httptest.NewRecorder()
	a.handleCombinedHealth(rec, httptest.NewRequest("GET", "/api/health/combined", nil))
	type zahlen struct {
		Pending  int   `json:"pending"`
		Dead     int   `json:"dead"`
		Alter    int64 `json:"oldest_age_secs"`
		Readable bool  `json:"readable"`
	}
	var out struct {
		Chain struct {
			Status string   `json:"status"`
			Notes  []string `json:"notes"`
			Proof  zahlen   `json:"proof_server_sync_queue"`
			Evm    zahlen   `json:"evm_mirror_sync_queue"`
		} `json:"chain"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("Bericht ist kein JSON: %v", err)
	}
	for _, s := range []struct {
		name                 string
		ist                  zahlen
		wartend, tot, alterH int
	}{{"proof_server_sync_queue", out.Chain.Proof, 2, 1, 3}, {"evm_mirror_sync_queue", out.Chain.Evm, 1, 3, 1}} {
		soll := int64(s.alterH) * 3600
		if s.ist.Pending != s.wartend || s.ist.Dead != s.tot || s.ist.Alter < soll || s.ist.Alter > soll+60 || !s.ist.Readable {
			t.Errorf("%s: %+v; erwartet %d wartend, %d aufgegeben, %d s alt, lesbar", s.name, s.ist, s.wartend, s.tot, soll)
		}
	}
	if out.Chain.Status == "healthy" || !slices.ContainsFunc(out.Chain.Notes, func(n string) bool {
		return strings.HasPrefix(n, "1 proof-server sync and 3 EVM-mirror sync entries")
	}) {
		t.Errorf("Status %q, Hinweise %q: erwartet eine Warnung mit 1 und 3 aufgegebenen Eintraegen", out.Chain.Status, out.Chain.Notes)
	}
}
