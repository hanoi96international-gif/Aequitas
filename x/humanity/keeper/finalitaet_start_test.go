package keeper

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// OFFEN Nr. 160: (a) Scheiterte beim Start das eine Lesen des Checkpoints, galt
// 0 als gelesen, und isFinalityViolation wies bis zum naechsten eigenen
// Checkpoint keinen zu alten Block ab. (b) Einen Checkpoint ueber der eigenen
// Hoehe setzte der Start nur in der Datenbank auf 0; im Speicher blieb der alte
// Wert, und der Knoten wies weiter jeden Block darunter ab.

// finalitaetTestAufbau: ein Knoten vor finalitaetBeimStart, mit diesen Werten in
// chain_config ("" heisst: kein Eintrag).
func finalitaetTestAufbau(t *testing.T, hoehe, final, score string) (*ChainState, *BlockDAG) {
	t.Helper()
	cs := newConcurrentTransferTestState(t)
	cs.stopEVMMirrorFlushWorkerForTest()
	schluessel := map[string]string{"max_block_height": hoehe, "finalized_height": final, "finalized_blue_score": score, "finalized_hash": "0xalt"}
	aufraeumen := func() {
		for k := range schluessel {
			if _, err := cs.db.Exec(`DELETE FROM chain_config WHERE key = $1`, k); err != nil {
				t.Errorf("%s: %v", k, err)
			}
		}
	}
	aufraeumen()
	t.Cleanup(aufraeumen)
	t.Cleanup(func() { checkpointGespeichert(t, cs) }) // laeuft vor aufraeumen
	for k, v := range schluessel {
		if v == "" {
			continue
		}
		if err := cs.setConfigValueDB(k, v); err != nil {
			t.Fatal(err)
		}
	}
	return cs, nachspielDAG(cs)
}

// checkpointGespeichert wartet, bis im Hintergrund kein Checkpoint mehr
// gespeichert wird.
func checkpointGespeichert(t *testing.T, cs *ChainState) {
	t.Helper()
	for ende := time.Now().Add(20 * time.Second); ; time.Sleep(2 * time.Millisecond) {
		cs.finalizedMu.RLock()
		laeuft := cs.finalizedSpeichert
		cs.finalizedMu.RUnlock()
		if !laeuft {
			return
		}
		if time.Now().After(ende) {
			t.Fatal("der Checkpoint ist nach 20 s nicht gespeichert")
		}
	}
}

// resyncGanz: ein Resync, nach dem das Tor gleich wieder aufgeht.
func resyncGanz(dag *BlockDAG, url, signer string) error {
	fertig, err := dag.ResyncFromSnapshotURL(url, signer)
	if err == nil {
		fertig()
	}
	return err
}

func TestFinalitaetBeimStart_RealDB(t *testing.T) {
	for _, f := range []struct {
		name, hoehe, final, score string
		dagHoehe                  int64
		erwartetHoehe, erwartet   int64
		erwartetScore             int64
	}{
		{"neuer Knoten", "", "", "", 0, 0, 0, 0},
		{"Checkpoint unter der Hoehe", "5000", "4900", "4800", 0, 5000, 4900, 4800},
		{"Checkpoint auf der Hoehe", "5000", "5000", "4800", 0, 5000, 5000, 4800},
		{"geladene Bloecke stehen hoeher", "10", "4900", "4800", 5000, 5000, 4900, 4800},
		{"Checkpoint ueber der Hoehe", "10", "4900", "4800", 0, 10, 0, 0},
		{"Checkpoint nach unvollstaendigem Leeren", "0", "67293", "67000", 0, 0, 0, 0},
	} {
		t.Run(f.name, func(t *testing.T) {
			cs, dag := finalitaetTestAufbau(t, f.hoehe, f.final, f.score)
			dag.height = f.dagHoehe
			if err := dag.finalitaetBeimStart(context.Background()); err != nil {
				t.Fatal(err)
			}
			if !cs.finalizedCacheLoaded {
				t.Error("der Start hat den Checkpoint nicht gemerkt")
			}
			h, s := cs.GetFinalizedCheckpoint()
			if dag.height != f.erwartetHoehe || h != f.erwartet || s != f.erwartetScore {
				t.Errorf("Hoehe %d, Checkpoint %d/%d; erwartet %d, %d/%d", dag.height, h, s, f.erwartetHoehe, f.erwartet, f.erwartetScore)
			}
			// Speicher und Datenbank sagen dasselbe.
			dh, ds, err := cs.finalizedCheckpointLesen(context.Background())
			if err != nil || dh != h || ds != s {
				t.Errorf("in der Datenbank steht %d/%d (%v), im Speicher %d/%d", dh, ds, err, h, s)
			}
			if hash := cs.getConfigValueDB("finalized_hash"); f.final != "" && (hash == "0") != (f.erwartet == 0) {
				t.Errorf("finalized_hash %q bei Checkpoint %d", hash, h)
			}
		})
	}
}

// Missbrauch: Ein Peer schickt einen Block weit unter der Finalitaet. Mit dem
// geladenen Checkpoint weist der Knoten ihn ab, nach dem Zuruecksetzen eines
// unmoeglichen Checkpoints nimmt er die Kette wieder an.
func TestFinalitaetBeimStart_AlterBlockEinesPeers_RealDB(t *testing.T) {
	alt := &Block{Hash: "0xb", Height: 1}
	for _, f := range []struct {
		hoehe string
		weist bool
	}{{"5000", true}, {"10", false}} {
		_, dag := finalitaetTestAufbau(t, f.hoehe, "4900", "4800")
		if err := dag.finalitaetBeimStart(context.Background()); err != nil {
			t.Fatal(err)
		}
		if weist := dag.isFinalityViolation(alt); weist != f.weist {
			t.Errorf("Hoehe %s: alter Block abgewiesen = %v, erwartet %v", f.hoehe, weist, f.weist)
		}
	}
}

// Ist etwas nicht zu lesen, meldet der Start einen Fehler, und zwar begrenzt,
// auch wenn keine Verbindung frei wird. Gemerkt wird nichts.
func TestFinalitaetBeimStart_NichtLesbar_RealDB(t *testing.T) {
	cs, dag := finalitaetTestAufbau(t, "5000", "4900", "4800")
	for k, gut := range map[string]string{"max_block_height": "5000", "finalized_height": "4900", "finalized_blue_score": "4800"} {
		for _, v := range []string{"keine Zahl", "", " ", "-1", "12abc", "12 34", " 12", "12 ", "1e3", "99999999999999999999"} {
			if err := cs.setConfigValueDB(k, v); err != nil {
				t.Fatal(err)
			}
			if err := dag.finalitaetBeimStart(context.Background()); err == nil || !strings.Contains(err.Error(), k) {
				t.Errorf("%s = %q: Fehler %v", k, v, err)
			}
			if cs.finalizedCacheLoaded {
				t.Fatalf("%s = %q: ein Checkpoint gilt als gelesen", k, v)
			}
		}
		if err := cs.setConfigValueDB(k, gut); err != nil {
			t.Fatal(err)
		}
	}
	dag.height = 0
	freigeben := vollerPool(t, cs)
	min, max := kontoAnsichtFrist-time.Second, kontoAnsichtFrist+3*time.Second
	start := innerhalb(t, "voller Pool", min, max, func() {
		if err := dag.finalitaetBeimStart(context.Background()); err == nil {
			t.Error("voller Pool: kein Fehler")
		}
	})
	// Auch der Checkpoint allein: So liest ihn GetFinalizedCheckpoint ohne Start.
	<-innerhalb(t, "voller Pool, nur der Checkpoint", min, max, func() {
		if h, _, err := cs.finalizedCheckpointLesen(context.Background()); err == nil {
			t.Errorf("voller Pool: Checkpoint %d ohne Fehler", h)
		}
	})
	<-innerhalb(t, "voller Pool, Zuruecksetzen", min, max, func() {
		if err := cs.finalizedCheckpointNullenDB(context.Background()); err == nil {
			t.Error("voller Pool: zurueckgesetzt ohne Fehler")
		}
	})
	<-start
	if cs.finalizedCacheLoaded || dag.height != 0 {
		t.Error("voller Pool: der Start hat trotz Fehler etwas gemerkt")
	}
	freigeben()
	if err := dag.finalitaetBeimStart(context.Background()); err != nil {
		t.Fatal(err)
	}
	if h, s := cs.GetFinalizedCheckpoint(); h != 4900 || s != 4800 {
		t.Errorf("danach: Checkpoint %d/%d", h, s)
	}
}

// Auch ohne Start merkt sich GetFinalizedCheckpoint nach einem Lesefehler nicht
// die 0: Der naechste Aufruf liest neu.
func TestGetFinalizedCheckpoint_LesefehlerWirdNichtGemerkt_RealDB(t *testing.T) {
	cs, _ := finalitaetTestAufbau(t, "5000", "4900", "4800")
	if err := cs.setConfigValueDB("finalized_blue_score", "keine Zahl"); err != nil {
		t.Fatal(err)
	}
	if h, s := cs.GetFinalizedCheckpoint(); h != 0 || s != 0 {
		t.Errorf("Lesefehler: %d/%d", h, s)
	}
	if err := cs.setConfigValueDB("finalized_blue_score", "4800"); err != nil {
		t.Fatal(err)
	}
	if h, s := cs.GetFinalizedCheckpoint(); h != 4900 || s != 4800 {
		t.Errorf("danach: %d/%d, erwartet 4900/4800", h, s)
	}
}

// Laesst sich der unmoegliche Checkpoint nicht zuruecksetzen, gilt im Speicher
// trotzdem 0, und der Knoten startet. Der naechste Start sieht ihn wieder.
func TestFinalitaetBeimStart_SchreibfehlerBlockiertNicht_RealDB(t *testing.T) {
	cs, dag := finalitaetTestAufbau(t, "10", "4900", "4800")
	vorher := cs.db.Stats().MaxOpenConnections
	cs.db.SetMaxOpenConns(1)
	nurLesen := func(an string) {
		if _, err := cs.db.Exec(`SET default_transaction_read_only = ` + an); err != nil {
			t.Fatal(err)
		}
	}
	nurLesen("on")
	t.Cleanup(func() { cs.db.SetMaxOpenConns(vorher) })
	err := dag.finalitaetBeimStart(context.Background())
	nurLesen("off")
	if err != nil {
		t.Fatal(err)
	}
	if h, s := cs.GetFinalizedCheckpoint(); h != 0 || s != 0 {
		t.Errorf("im Speicher %d/%d, erwartet 0/0", h, s)
	}
	if h, _, err := cs.finalizedCheckpointLesen(context.Background()); err != nil || h != 4900 {
		t.Errorf("der Test hat das Schreiben nicht verhindert: %d (%v)", h, err)
	}
}

// Scheitert das Zuruecksetzen an einem der drei Schluessel, bleiben alle stehen.
// Stuende dann nur finalized_height auf 0, saehe der naechste Start nichts mehr
// zu berichtigen.
func TestFinalitaetBeimStart_ZuruecksetzenGanzOderGarNicht_RealDB(t *testing.T) {
	cs, dag := finalitaetTestAufbau(t, "10", "4900", "4800")
	configSchreibenAendern(t, cs, "finalized_blue_score", `RAISE EXCEPTION 'gesperrt (Test)'`)
	if err := dag.finalitaetBeimStart(context.Background()); err != nil {
		t.Fatal(err)
	}
	if h, s := cs.GetFinalizedCheckpoint(); h != 0 || s != 0 {
		t.Errorf("im Speicher %d/%d, erwartet 0/0", h, s)
	}
	for k, erwartet := range map[string]string{"finalized_height": "4900", "finalized_blue_score": "4800", "finalized_hash": "0xalt"} {
		if v := cs.getConfigValueDB(k); v != erwartet {
			t.Errorf("%s = %q, erwartet %q", k, v, erwartet)
		}
	}
}

// configSchreibenAendern: bis zum Testende laeuft bei jedem Schreiben dieses
// Schluessels in chain_config die Anweisung tu (PL/pgSQL).
func configSchreibenAendern(t *testing.T, cs *ChainState, schluessel, tu string) {
	t.Helper()
	const weg = `DROP TRIGGER IF EXISTS test_config_schreiben ON chain_config; DROP FUNCTION IF EXISTS test_config_schreiben()`
	t.Cleanup(func() {
		if _, err := cs.db.Exec(weg); err != nil {
			t.Error(err)
		}
	})
	if _, err := cs.db.Exec(weg + `; CREATE FUNCTION test_config_schreiben() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN IF NEW.key = '` + schluessel + `' THEN ` + tu + `; END IF; RETURN NEW; END $$;
CREATE TRIGGER test_config_schreiben BEFORE INSERT OR UPDATE ON chain_config FOR EACH ROW EXECUTE FUNCTION test_config_schreiben()`); err != nil {
		t.Fatal(err)
	}
}

// Das echte NewBlockchain in einem eigenen Prozess. Der gespeicherte Block steht
// ueber max_block_height: Pruefte der Start den Checkpoint vor dem Laden der
// Bloecke, loeschte er einen gueltigen. Ist ein Wert nicht zu lesen, endet der
// Prozess beim ersten Fehler mit Code 1.
func TestNewBlockchain_FinalitaetImKindprozess_RealDB(t *testing.T) {
	const kind, gestartet = "FINALITAET_KIND", "KIND GESTARTET"
	if os.Getenv(kind) == "1" {
		cs := NewChainState("unused-finalitaet-kind.json")
		dag := NewBlockchain("finalitaet-kind", cs)
		h, s := cs.GetFinalizedCheckpoint()
		fmt.Printf("%s Hoehe %d Checkpoint %d/%d\n", gestartet, dag.Height(), h, s)
		os.Stdout.Sync()
		os.Exit(0)
	}
	cs, _ := finalitaetTestAufbau(t, "10", "5900", "5800")
	block := &Block{Hash: "finalitaet-start-6000", Height: 6000, ParentHashes: []string{"finalitaet-start-5999"}, Proposer: "0xtest", Timestamp: time.Now().Unix()}
	if err := cs.SaveBlockToDB(block, true); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := cs.db.Exec(`DELETE FROM chain_blocks WHERE hash = $1`, block.Hash); err != nil {
			t.Error(err)
		}
	})
	for _, f := range []struct {
		schluessel, wert string
		code             int
		erwartet         string
	}{
		{"max_block_height", "10", 0, gestartet + " Hoehe 6000 Checkpoint 5900/5800"},
		{"max_block_height", "kaputt", 1, `could not read the stored height: config "max_block_height" must be`},
		{"finalized_height", "kaputt", 1, `could not restore height and finality checkpoint from chain_config: config "finalized_height" must be`},
	} {
		vorher := cs.getConfigValueDB(f.schluessel)
		if err := cs.setConfigValueDB(f.schluessel, f.wert); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(os.Args[0], "-test.run=^TestNewBlockchain_FinalitaetImKindprozess_RealDB$")
		cmd.Env = append(os.Environ(), kind+"=1")
		aus, err := cmd.CombinedOutput()
		if cmd.ProcessState == nil {
			t.Fatal(err)
		}
		if code := cmd.ProcessState.ExitCode(); code != f.code || !strings.Contains(string(aus), f.erwartet) || strings.Count(string(aus), "FATAL") != code {
			t.Errorf("%s = %q: Code %d, erwartet %d und %q\n%s", f.schluessel, f.wert, code, f.code, f.erwartet, aus)
		}
		if err := cs.setConfigValueDB(f.schluessel, vorher); err != nil {
			t.Fatal(err)
		}
	}
}

// Ist eine der beiden Hoehen nicht zu lesen, aendert
// RefreshBootHeightAfterSnapshotImport nichts und meldet es.
func TestRefreshBootHeight_NichtLesbar_RealDB(t *testing.T) {
	cs, dag := finalitaetTestAufbau(t, "5000", "", "")
	configMerken(t, cs, "snapshot_import_height")
	setze := func(k, v string) {
		t.Helper()
		if err := cs.setConfigValueDB(k, v); err != nil {
			t.Fatal(err)
		}
	}
	setze("snapshot_import_height", "7000")
	dag.blocks["alt"] = &Block{Hash: "alt", Height: 3}
	for k, gut := range map[string]string{"max_block_height": "5000", "snapshot_import_height": "7000"} {
		setze(k, "kaputt")
		if err := dag.RefreshBootHeightAfterSnapshotImport(true); err == nil || !strings.Contains(err.Error(), k) {
			t.Errorf("%s nicht lesbar: Fehler %v", k, err)
		}
		if dag.blocks["alt"] == nil || dag.bootHeight != 0 || dag.height != 0 {
			t.Errorf("%s nicht lesbar: trotzdem geaendert (bootHeight %d, Hoehe %d)", k, dag.bootHeight, dag.height)
		}
		setze(k, gut)
	}
	freigeben := vollerPool(t, cs)
	<-innerhalb(t, "voller Pool", kontoAnsichtFrist-time.Second, kontoAnsichtFrist+3*time.Second, func() {
		if err := dag.RefreshBootHeightAfterSnapshotImport(true); err == nil {
			t.Error("voller Pool: kein Fehler")
		}
	})
	if dag.blocks["alt"] == nil || dag.bootHeight != 0 || dag.height != 0 {
		t.Errorf("voller Pool: trotzdem geaendert (bootHeight %d, Hoehe %d)", dag.bootHeight, dag.height)
	}
	freigeben()
	if err := dag.RefreshBootHeightAfterSnapshotImport(false); err != nil {
		t.Fatal(err)
	}
	if dag.bootHeight != 7000 || dag.height != 5000 {
		t.Errorf("bootHeight %d, Hoehe %d; erwartet 7000 und 5000", dag.bootHeight, dag.height)
	}
	// Nach einem Resync zaehlt auch eine hoehere max_block_height, zu der kein
	// Block in chain_blocks steht.
	setze("max_block_height", "900000009")
	if err := dag.RefreshBootHeightAfterSnapshotImport(true); err != nil {
		t.Fatal(err)
	}
	if dag.bootHeight != 900000009 {
		t.Errorf("nach einem Resync: bootHeight %d, erwartet 900000009", dag.bootHeight)
	}
}

// snapshotMitFremderKonfig enthaelt auch Schluessel, die nur dem empfangenden
// Knoten gehoeren.
func snapshotMitFremderKonfig() *StateSnapshot {
	return &StateSnapshot{Timestamp: time.Now().Unix(), Height: 10,
		Accounts: []*AccountState{{Address: "0x00000000000000000000000000000000000000aa", Balance: NewDecimal(5)}},
		ChainConfig: map[string]string{"last_ubi_at": "1700000000", "max_block_height": "kaputt", "finalized_height": "kaputt",
			"finalized_blue_score": "-1", "snapshot_import_height": "", autoResyncPendingKey: "1"}}
}

// configMerken stellt diese Schluessel am Testende wieder her.
func configMerken(t *testing.T, cs *ChainState, schluessel ...string) {
	t.Helper()
	for _, k := range schluessel {
		v, da, err := cs.getConfigValueExistsDB(k)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if da {
				_ = cs.setConfigValueDB(k, v)
			} else {
				_, _ = cs.db.Exec(`DELETE FROM chain_config WHERE key = $1`, k)
			}
		})
	}
}

// Missbrauch: Der Snapshot eines Peers schreibt in chain_config nur, was ein
// Export enthaelt. Mit einem fremden Wert in den Schluesseln der Finalitaet
// startete der Knoten sonst nicht mehr. Wie viele Schluessel wegfallen, steht im
// Log, ihre Namen nicht. Die Liste steht hier ausgeschrieben: Fehlte im Export
// einer, haette ein Knoten nach einem Import einen anderen Zustand.
//
// Import und Resync laufen in einem eigenen Prozess: So liest der Test das Log,
// ohne os.Stdout zu tauschen, waehrend der Knoten im Hintergrund schreibt.
func TestSnapshotImport_FremdeKonfigSchluessel_RealDB(t *testing.T) {
	jetzt := nowUnix()
	soll := []string{"last_ubi_at", "last_validators_at", "last_lp_at", "last_treasury_at",
		"letzter_checkpoint", "gleichgewicht_satz_plan", "verifier_register", "umzug_register", "mitbestimmung", "quanten_geld", "offline_bargeld"}
	if !slices.Equal(snapshotKonfigListe, soll) {
		t.Errorf("Export enthaelt %q, erwartet %q", snapshotKonfigListe, soll)
	}
	for _, k := range append([]string{quantenWKonfigSchluessel}, snapshotKonfigListe...) {
		if k != letzterCheckpointSchluessel && !snapshotKonfigUebernehmen(k, jetzt) {
			t.Errorf("%s steht im Export und wird nicht uebernommen", k)
		}
	}
	const kind = "FREMDE_KONFIG_KIND"
	if os.Getenv(kind) != "1" {
		if os.Getenv("AEQUITAS_TPS_BENCH") != "1" {
			t.Skip("Import und Resync brauchen AEQUITAS_TPS_BENCH=1 und DATABASE_URL")
		}
		cmd := exec.Command(os.Args[0], "-test.run=^TestSnapshotImport_FremdeKonfigSchluessel_RealDB$", "-test.v", "-test.timeout=2m")
		cmd.Env = append(os.Environ(), kind+"=1")
		aus, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v\n%s", err, aus)
		}
		const zeile = "[SNAPSHOT] ⚠ 5 chain_config-Schluessel des Snapshots nicht uebernommen"
		for _, weg := range []string{"Import", "Resync"} {
			_, log, da := strings.Cut(string(aus), "BEGINN "+weg)
			log, _, ende := strings.Cut(log, "ENDE "+weg)
			if !da || !ende || strings.Count(log, zeile) != 1 || strings.Contains(log, autoResyncPendingKey) {
				t.Errorf("Log beim %s: %q", weg, log)
			}
		}
		return
	}
	for _, weg := range []string{"Import", "Resync"} {
		t.Run(weg, func(t *testing.T) {
			cs, dag := finalitaetTestAufbau(t, "", "", "")
			configMerken(t, cs, "last_ubi_at", "snapshot_import_height", autoResyncPendingKey)
			for _, k := range []string{"last_ubi_at", "snapshot_import_height", "finalized_hash", autoResyncPendingKey} {
				if _, err := cs.db.Exec(`DELETE FROM chain_config WHERE key = $1`, k); err != nil {
					t.Fatal(err)
				}
			}
			url, signer := signierterPeer(t, snapshotMitFremderKonfig())
			holen := cs.ImportSnapshotFromURL
			if weg == "Resync" {
				holen = func(url, signer string) error { return resyncGanz(dag, url, signer) }
			}
			fmt.Println("BEGINN " + weg)
			err := holen(url, signer)
			fmt.Println("ENDE " + weg)
			if err != nil {
				t.Fatal(err)
			}
			if v := cs.getConfigValueDB("last_ubi_at"); v != "1700000000" {
				t.Errorf("last_ubi_at %q: der Snapshot wurde nicht uebernommen", v)
			}
			if v := cs.getConfigValueDB(autoResyncPendingKey); v != "" {
				t.Errorf("%s = %q aus dem Snapshot", autoResyncPendingKey, v)
			}
			if err := nachspielDAG(cs).finalitaetBeimStart(context.Background()); err != nil {
				t.Errorf("nach dem %s startet der Knoten nicht: %v", weg, err)
			}
		})
	}
}

// Ist die Hoehe nach dem Austausch nicht zu lesen, startet der Knoten neu: Die
// Datenbank traegt schon den neuen Zustand, der Block-Graph noch den alten.
func TestPerformResync_HoeheNichtLesbarStartetNeu_RealDB(t *testing.T) {
	cs, _ := finalitaetTestAufbau(t, "", "", "")
	configMerken(t, cs, "last_ubi_at", "snapshot_import_height")
	dag := newGhostdagTestDAG()
	dag.state = cs
	code, _, _ := dagNeustartMerken(t, dag)
	url, signer := signierterPeer(t, snapshotMitFremderKonfig())
	configSchreibenAendern(t, cs, "max_block_height", `NEW.value := 'kaputt'`)
	if err := dag.PerformResync(url, signer, ""); err == nil || !strings.Contains(err.Error(), "max_block_height") {
		t.Errorf("Fehler %v", err)
	}
	if *code != 9 {
		t.Errorf("Neustart mit Code %d, erwartet 9", *code)
	}
}

// Scheitert ein Resync, nachdem er den Checkpoint im Speicher zurueckgesetzt hat,
// steht danach wieder der alte, wie in der Datenbank. Missbrauch: Ein Block weit
// darunter wird weiter abgewiesen.
func TestResync_GescheitertBehaeltCheckpoint_RealDB(t *testing.T) {
	cs, dag := finalitaetTestAufbau(t, "5000", "4900", "4800")
	configMerken(t, cs, "last_ubi_at", "snapshot_import_height")
	if err := dag.finalitaetBeimStart(context.Background()); err != nil {
		t.Fatal(err)
	}
	cs.SetFinalizedCheckpoint("0xneu", 4950, 4850)
	checkpointGespeichert(t, cs)
	s := snapshotMitFremderKonfig()
	s.Height = 5000
	url, signer := signierterPeer(t, s)
	configSchreibenAendern(t, cs, "finalized_hash", `RAISE EXCEPTION 'gesperrt (Test)'`)
	if err := resyncGanz(dag, url, signer); err == nil || !strings.Contains(err.Error(), "could not reset finalized checkpoint") {
		t.Fatalf("Resync: %v, erwartet ein Fehler beim Zuruecksetzen des Checkpoints", err)
	}
	if got, want := cs.finalitaetSichern(), (finalitaetStand{true, 4950, 4850, "0xneu"}); got != want {
		t.Errorf("im Speicher %+v, erwartet %+v", got, want)
	}
	if h, s, err := cs.finalizedCheckpointLesen(context.Background()); err != nil || h != 4950 || s != 4850 {
		t.Errorf("in der Datenbank %d/%d (%v), erwartet 4950/4850", h, s, err)
	}
	if !dag.isFinalityViolation(&Block{Hash: "0xb", Height: 1}) {
		t.Error("nach dem gescheiterten Resync gilt ein alter Block nicht mehr als Verstoss")
	}
}

// Ist die eigene Hoehe nicht zu lesen, gibt es keinen Resync: Sonst fiele die
// Schranke gegen einen aelteren Snapshot weg. Vor dem Abruf und unmittelbar vor
// dem Austausch.
func TestResync_EigeneHoeheNichtLesbar_RealDB(t *testing.T) {
	cs, _ := finalitaetTestAufbau(t, "kaputt", "", "")
	configMerken(t, cs, "last_ubi_at", "snapshot_import_height")
	t.Setenv("ALLOW_RESYNC_REGRESSION", "true")
	s := snapshotMitFremderKonfig()
	url, signer := signierterPeer(t, s)
	const text = `refusing resync: own height not readable: config "max_block_height"`
	if _, err := cs.holeResyncSnapshot(url, signer); err == nil || !strings.Contains(err.Error(), text) {
		t.Errorf("Abruf: %v", err)
	}
	g := &resyncSnapshot{snap: s, peerURL: url, signer: signer}
	if err := cs.wendeResyncSnapshotAn(g); err == nil || !strings.Contains(err.Error(), text) {
		t.Errorf("Austausch: %v", err)
	}
	if _, da := cs.accounts.Get(s.Accounts[0].Address); da {
		t.Error("der Snapshot wurde trotzdem angewendet")
	}
	// Mit lesbarer Hoehe geht derselbe Weg.
	if err := cs.setConfigValueDB("max_block_height", "5000"); err != nil {
		t.Fatal(err)
	}
	if err := cs.wendeResyncSnapshotAn(g); err != nil {
		t.Errorf("mit lesbarer Hoehe: %v", err)
	}
}

// Der Lauf von finishCheckpointWalkFromDB haelt kein Tor, ein Resync wartet also
// nicht auf ihn. Missbrauch: Er begann vor dem Resync und endet waehrenddessen
// oder danach. Der Checkpoint der alten Kette zaehlt dann nicht mehr: Nach einem
// gescheiterten Resync steht in Speicher und Datenbank der Stand von davor, nach
// einem gelungenen 0.
func TestResync_AlterLaufAendertCheckpointNicht_RealDB(t *testing.T) {
	for _, f := range []struct {
		name, tu string
		erwartet int64
	}{
		{"der Resync scheitert", `PERFORM pg_sleep(0.5); RAISE EXCEPTION 'gesperrt (Test)'`, 4900},
		{"der Resync gelingt", `PERFORM pg_sleep(0.5)`, 0},
	} {
		t.Run(f.name, func(t *testing.T) {
			cs, dag := finalitaetTestAufbau(t, "5000", "4900", "4800")
			configMerken(t, cs, "last_ubi_at", "snapshot_import_height")
			initOrphanTracking(dag)
			if err := dag.finalitaetBeimStart(context.Background()); err != nil {
				t.Fatal(err)
			}
			alt := &Block{Hash: strings.Repeat("a1", 32), Height: 4950, BlueScore: 4850}
			t.Cleanup(func() { _, _ = cs.db.Exec(`DELETE FROM chain_blocks WHERE hash = $1`, alt.Hash) })
			if err := cs.SaveBlockToDB(alt, true); err != nil {
				t.Fatal(err)
			}
			pruefe := func(wann string) {
				t.Helper()
				if h, _ := cs.GetFinalizedCheckpoint(); h != f.erwartet {
					t.Errorf("%s: im Speicher %d, erwartet %d", wann, h, f.erwartet)
				}
				if h, _, err := cs.finalizedCheckpointLesen(context.Background()); err != nil || h != f.erwartet {
					t.Errorf("%s: in der Datenbank %d (%v), erwartet %d", wann, h, err, f.erwartet)
				}
			}
			s := snapshotMitFremderKonfig()
			s.Height = 5000
			url, signer := signierterPeer(t, s)
			configSchreibenAendern(t, cs, "finalized_hash", f.tu)
			marke := cs.finalitaetMarke()
			waehrend := make(chan bool, 1)
			go func() {
				ende := time.Now().Add(20 * time.Second)
				for h, _ := cs.GetFinalizedCheckpoint(); h != 0; h, _ = cs.GetFinalizedCheckpoint() {
					if time.Now().After(ende) {
						waehrend <- false
						return
					}
					time.Sleep(time.Millisecond)
				}
				dag.checkpointLaufAusDB(alt.Hash, 4850, marke)
				waehrend <- true
			}()
			if err := resyncGanz(dag, url, signer); (err != nil) != (f.erwartet != 0) {
				t.Fatalf("Resync: %v", err)
			}
			if !<-waehrend {
				t.Fatal("der Resync hat den Checkpoint nicht zurueckgesetzt")
			}
			pruefe("Lauf waehrend des Resync")
			dag.checkpointLaufAusDB(alt.Hash, 4850, marke)
			dag.checkpointLaufAusDB("fehlt", 4850, marke)
			pruefe("Lauf nach dem Resync")
			if offen := dag.PendingFetchHashes(); len(offen) != 0 {
				t.Errorf("der alte Lauf fordert Bloecke an: %v", offen)
			}
			// Ein Lauf, der jetzt beginnt, zaehlt.
			configSchreibenAendern(t, cs, "finalized_hash", `NULL`)
			dag.finishCheckpointWalkFromDB(alt.Hash, 4850)
			for ende := time.Now().Add(20 * time.Second); ; time.Sleep(5 * time.Millisecond) {
				if h, _ := cs.GetFinalizedCheckpoint(); h == alt.Height {
					break
				}
				if time.Now().After(ende) {
					t.Fatal("ein neuer Lauf setzt den Checkpoint nicht")
				}
			}
			checkpointGespeichert(t, cs)
			if h := cs.getConfigValueDB("finalized_hash"); h != alt.Hash {
				t.Errorf("neuer Lauf: gespeichert ist %q", h)
			}
		})
	}
}

// Die Marke gilt ab dem Sichern, nicht erst ab dem Zuruecksetzen, und ein Lauf
// senkt den Checkpoint nie.
func TestFinalitaetVorruecken(t *testing.T) {
	cs := newTestState()
	cs.SetFinalizedCheckpoint("0xalt", 4900, 4800)
	marke := cs.finalitaetMarke()
	if cs.finalitaetVorruecken(marke, "0xgleich", 4900, 4850) || cs.finalitaetVorruecken(marke, "0xtiefer", 4899, 4850) {
		t.Error("ein Lauf bis zur selben oder einer tieferen Hoehe aendert den Checkpoint")
	}
	if !cs.finalitaetVorruecken(marke, "0xneu", 4950, 4850) {
		t.Error("ein hoeherer Checkpoint wird nicht gesetzt")
	}
	stand := cs.finalitaetSichern()
	if want := (finalitaetStand{true, 4950, 4850, "0xneu"}); stand != want {
		t.Errorf("gesichert %+v, erwartet %+v", stand, want)
	}
	if cs.finalitaetVorruecken(marke, "0xspaet", 4960, 4860) {
		t.Error("ein Lauf von vor dem Sichern setzt den Checkpoint noch")
	}
	cs.finalitaetZuruecksetzenAuf(stand)
	if got := cs.finalitaetSichern(); got != stand {
		t.Errorf("zurueckgegeben %+v, erwartet %+v", got, stand)
	}
}

// checkpointRiegel schliesst einen Riegel in der Datenbank, an dem ein Trigger
// haengen bleibt; freigeben oeffnet ihn, spaetestens am Testende.
func checkpointRiegel(t *testing.T, cs *ChainState, riegel int) (freigeben func()) {
	t.Helper()
	c, err := cs.db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.ExecContext(context.Background(), `SELECT pg_advisory_lock($1)`, riegel); err != nil {
		t.Fatal(err)
	}
	freigeben = sync.OnceFunc(func() {
		if _, err := c.ExecContext(context.Background(), `SELECT pg_advisory_unlock($1)`, riegel); err != nil {
			t.Error(err)
		}
		c.Close()
	})
	t.Cleanup(freigeben)
	return freigeben
}

// datenbankFristAnheben: ohne das braeche schon die Datenbank eine Anweisung
// nach 5 s ab, und der Test saehe die Frist des Knotens nicht. Vor dem Aufbau
// aufrufen.
func datenbankFristAnheben(t *testing.T) {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if strings.Contains(url, "?") {
		url += "&"
	} else {
		url += "?"
	}
	t.Setenv("DATABASE_URL", url+"statement_timeout=60000")
}

// datenbankWartet kehrt zurueck, sobald in dieser Datenbank jemand auf eine
// Sperre dieser Art wartet.
func datenbankWartet(t *testing.T, cs *ChainState, art string) {
	t.Helper()
	for ende := time.Now().Add(20 * time.Second); ; time.Sleep(2 * time.Millisecond) {
		var n int
		if err := cs.db.QueryRow(`SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock' AND wait_event = $1`, art).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n > 0 {
			return
		}
		if time.Now().After(ende) {
			t.Fatal("das Speichern haengt nicht")
		}
	}
}

// Missbrauch: Ein Speichern begann vor dem Resync und kommt erst nach ihm in der
// Datenbank an, weil sie haengt. Speicher und Datenbank tragen danach trotzdem
// denselben Checkpoint. Waehrend sie haengt, wartet hoechstens eine Goroutine,
// egal wie oft er weiterrueckt.
func TestResync_SpaetesSpeichernDesCheckpoints_RealDB(t *testing.T) {
	const riegel = 7166001
	for _, f := range []struct {
		name      string
		scheitert bool
		weitere   int64 // Checkpoints, waehrend das Speichern haengt
		erwartet  int64
		hash      string
	}{
		{"der Resync gelingt", false, 0, 0, "0"},
		{"viele Checkpoints, der Resync gelingt", false, 999, 0, "0"},
		{"viele Checkpoints, der Resync scheitert", true, 999, 5949, "0xletzter"},
	} {
		t.Run(f.name, func(t *testing.T) {
			cs, dag := finalitaetTestAufbau(t, "6000", "4900", "4800")
			configMerken(t, cs, "last_ubi_at", "snapshot_import_height")
			if err := dag.finalitaetBeimStart(context.Background()); err != nil {
				t.Fatal(err)
			}
			s := snapshotMitFremderKonfig()
			s.Height = 6000
			url, signer := signierterPeer(t, s)
			// Das Schreiben von 4950 haengt am Riegel, noch ohne Sperre der Zeile.
			tu := fmt.Sprintf(`IF NEW.value = '4950' AND TG_OP = 'INSERT' THEN PERFORM pg_advisory_xact_lock(%d); END IF`, riegel)
			if f.scheitert {
				tu += `; IF NEW.value = '0' AND TG_OP = 'UPDATE' THEN RAISE EXCEPTION 'gesperrt (Test)'; END IF`
			}
			configSchreibenAendern(t, cs, "finalized_height", tu)
			freigeben := checkpointRiegel(t, cs, riegel)
			cs.SetFinalizedCheckpoint("0xspaet", 4950, 4850)
			datenbankWartet(t, cs, "advisory")
			vorher := runtime.NumGoroutine()
			for h := int64(4951); h <= 4950+f.weitere; h++ {
				cs.SetFinalizedCheckpoint("0xletzter", h, h-100)
			}
			if n := runtime.NumGoroutine() - vorher; n > 5 {
				t.Errorf("%d Goroutinen mehr nach %d Checkpoints", n, f.weitere)
			}
			if err := resyncGanz(dag, url, signer); (err != nil) != f.scheitert {
				t.Fatalf("Resync: %v", err)
			}
			freigeben()
			checkpointGespeichert(t, cs)
			if h, _ := cs.GetFinalizedCheckpoint(); h != f.erwartet {
				t.Errorf("im Speicher %d, erwartet %d", h, f.erwartet)
			}
			if h, _, err := cs.finalizedCheckpointLesen(context.Background()); err != nil || h != f.erwartet {
				t.Errorf("in der Datenbank %d (%v), erwartet %d", h, err, f.erwartet)
			}
			if h := cs.getConfigValueDB("finalized_hash"); h != f.hash {
				t.Errorf("Hash in der Datenbank %q, erwartet %q", h, f.hash)
			}
		})
	}
}

// Missbrauch: Ein Speichern liest den Checkpoint, waehrend der Resync ihn schon
// zurueckgesetzt hat, und schreibt 0; dann scheitert der Resync. Danach steht
// auch in der Datenbank wieder der alte.
func TestResync_ZurueckgegebenerCheckpointWirdGespeichert_RealDB(t *testing.T) {
	cs, dag := finalitaetTestAufbau(t, "5000", "4900", "4800")
	if err := dag.finalitaetBeimStart(context.Background()); err != nil {
		t.Fatal(err)
	}
	stand := cs.finalitaetSichern()
	tx, err := cs.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if err := cs.ResetFinalizedCheckpointCtx(withTx(context.Background(), tx)); err != nil {
		t.Fatal(err)
	}
	cs.finalitaetNachtragen()
	datenbankWartet(t, cs, "transactionid")
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	checkpointGespeichert(t, cs)
	if h, _, err := cs.finalizedCheckpointLesen(context.Background()); err != nil || h != 0 {
		t.Fatalf("Aufbau: gespeichert ist %d (%v), erwartet 0", h, err)
	}
	cs.finalitaetZuruecksetzenAuf(stand)
	checkpointGespeichert(t, cs)
	if h, s, err := cs.finalizedCheckpointLesen(context.Background()); err != nil || h != 4900 || s != 4800 {
		t.Errorf("gespeichert %d/%d (%v), erwartet 4900/4800", h, s, err)
	}
}

// Missbrauch: Ein Wert laesst sich nicht schreiben. Dann bleibt der ganze alte
// Checkpoint stehen, nie eine neue Hoehe neben altem Score.
func TestCheckpointSpeichern_GanzOderGarNicht_RealDB(t *testing.T) {
	for _, k := range []string{"finalized_height", "finalized_blue_score", "finalized_hash"} {
		t.Run(k, func(t *testing.T) {
			cs, _ := finalitaetTestAufbau(t, "5000", "4900", "4800")
			configSchreibenAendern(t, cs, k, `RAISE EXCEPTION 'gesperrt (Test)'`)
			cs.SetFinalizedCheckpoint("0xneu", 4950, 4850)
			checkpointGespeichert(t, cs)
			h, s, err := cs.finalizedCheckpointLesen(context.Background())
			if hash := cs.getConfigValueDB("finalized_hash"); err != nil || h != 4900 || s != 4800 || hash != "0xalt" {
				t.Errorf("gespeichert %d/%d/%q (%v), erwartet 4900/4800/0xalt", h, s, hash, err)
			}
		})
	}
}

// Missbrauch: Ein Speichern beginnt, waehrend die Transaktion des Resync erst die
// Hoehe zurueckgesetzt hat. Es wartet, ohne ihr Score oder Hash zu sperren; sonst
// braeche die Datenbank einen von beiden wegen einer Verklemmung ab.
func TestCheckpointSpeichern_KeineVerklemmungMitResync_RealDB(t *testing.T) {
	cs, dag := finalitaetTestAufbau(t, "5000", "4900", "4800")
	if err := dag.finalitaetBeimStart(context.Background()); err != nil {
		t.Fatal(err)
	}
	tx, err := cs.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	ctx := withTx(context.Background(), tx)
	if err := cs.setConfigValueCtx(ctx, "finalized_height", "0"); err != nil {
		t.Fatal(err)
	}
	cs.SetFinalizedCheckpoint("0xneu", 4950, 4850)
	datenbankWartet(t, cs, "transactionid")
	if err := cs.ResetFinalizedCheckpointCtx(ctx); err != nil {
		t.Fatalf("der Resync scheitert am Speichern: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	// Es hat gewartet und danach geschrieben, statt abgebrochen zu werden.
	checkpointGespeichert(t, cs)
	if h, s, err := cs.finalizedCheckpointLesen(context.Background()); err != nil || h != 4950 || s != 4850 {
		t.Errorf("gespeichert %d/%d (%v), erwartet 4950/4850", h, s, err)
	}
	// Darum speichert der Resync am Ende noch einmal.
	cs.finalitaetNachtragen()
	checkpointGespeichert(t, cs)
	if h, s, err := cs.finalizedCheckpointLesen(context.Background()); err != nil || h != 0 || s != 0 {
		t.Errorf("nachgetragen %d/%d (%v), erwartet 0/0", h, s, err)
	}
}

// Eine haengende Datenbank haelt das Speichern hoechstens kontoAnsichtFrist auf;
// danach speichert der naechste Checkpoint wieder.
func TestCheckpointSpeichern_HaengtNichtEwig_RealDB(t *testing.T) {
	const riegel = 7166002
	datenbankFristAnheben(t)
	cs, _ := finalitaetTestAufbau(t, "6000", "4900", "4800")
	configSchreibenAendern(t, cs, "finalized_height", fmt.Sprintf(`IF NEW.value = '4950' THEN PERFORM pg_advisory_xact_lock(%d); END IF`, riegel))
	freigeben := checkpointRiegel(t, cs, riegel)
	cs.SetFinalizedCheckpoint("0xhaengt", 4950, 4850)
	datenbankWartet(t, cs, "advisory")
	beginn := time.Now()
	checkpointGespeichert(t, cs) // der Riegel ist noch zu
	if d := time.Since(beginn); d > 2*kontoAnsichtFrist {
		t.Errorf("das Speichern hing %s", d)
	}
	freigeben()
	cs.SetFinalizedCheckpoint("0xneu", 4960, 4860)
	checkpointGespeichert(t, cs)
	if h, s, err := cs.finalizedCheckpointLesen(context.Background()); err != nil || h != 4960 || s != 4860 {
		t.Errorf("gespeichert %d/%d (%v), erwartet 4960/4860", h, s, err)
	}
}

// Eine Panik beim Schreiben beendet das Speichern nicht fuer immer. Ein nie
// geladener Checkpoint wird nicht als 0 geschrieben, ein unbekannter Hash nicht
// als leer.
func TestCheckpointSpeichern_NachPanikUndUngeladen_RealDB(t *testing.T) {
	cs, dag := finalitaetTestAufbau(t, "5000", "4900", "4800")
	cs.finalitaetNachtragen()
	checkpointGespeichert(t, cs)
	if h, s, err := cs.finalizedCheckpointLesen(context.Background()); err != nil || h != 4900 || s != 4800 {
		t.Errorf("ungeladen gespeichert: %d/%d (%v)", h, s, err)
	}
	if err := dag.finalitaetBeimStart(context.Background()); err != nil {
		t.Fatal(err)
	}
	cs.finalitaetNachtragen()
	checkpointGespeichert(t, cs)
	if h := cs.getConfigValueDB("finalized_hash"); h != "0xalt" {
		t.Errorf("finalized_hash %q nach dem Start gespeichert, erwartet %q", h, "0xalt")
	}
	db := cs.db
	cs.db = &sql.DB{} // jeder Zugriff paniert
	cs.SetFinalizedCheckpoint("0xa", 4910, 4810)
	checkpointGespeichert(t, cs)
	cs.db = db
	cs.SetFinalizedCheckpoint("0xb", 4920, 4820)
	checkpointGespeichert(t, cs)
	if h, _, err := cs.finalizedCheckpointLesen(context.Background()); err != nil || h != 4920 {
		t.Errorf("nach einer Panik: %d (%v), erwartet 4920", h, err)
	}
}

// Missbrauch: Ein Block von aussen trifft einen Knoten, der gerade seinen Zustand
// ersetzt hat und dessen Block-Graph noch der alte ist. Das Tor bleibt zu, bis
// der Aufrufer fertig ist (beim Start main); so lange beginnt auch kein zweiter
// Resync. Nach einem Fehler ist es wieder offen.
func TestResyncFromSnapshotURL_HaeltDasTor_RealDB(t *testing.T) {
	cs, dag := finalitaetTestAufbau(t, "5000", "4900", "4800")
	configMerken(t, cs, "last_ubi_at", "snapshot_import_height")
	if err := dag.finalitaetBeimStart(context.Background()); err != nil {
		t.Fatal(err)
	}
	offen := func() bool {
		o, verlassen := dag.resyncTorBetreten()
		if o {
			verlassen()
		}
		return o
	}
	frei := func(wann string) {
		t.Helper()
		if !offen() {
			t.Errorf("%s: das Tor ist zu", wann)
		}
		if !dag.resyncLaeuftMu.TryLock() {
			t.Fatalf("%s: kein weiterer Resync moeglich", wann)
		}
		dag.resyncLaeuftMu.Unlock()
	}
	s := snapshotMitFremderKonfig()
	s.Height = 5000
	url, signer := signierterPeer(t, s)
	if fertig, err := dag.ResyncFromSnapshotURL(url, "0x"+strings.Repeat("1", 40)); err == nil || fertig != nil {
		t.Errorf("fremder Unterzeichner: %v", err)
	}
	frei("nach einem abgewiesenen Snapshot")

	configSchreibenAendern(t, cs, "finalized_height", `RAISE EXCEPTION 'gesperrt (Test)'`)
	if fertig, err := dag.ResyncFromSnapshotURL(url, signer); err == nil || fertig != nil {
		t.Errorf("gescheiterter Austausch: %v", err)
	}
	frei("nach einem gescheiterten Austausch")
	checkpointGespeichert(t, cs)
	if h := cs.getConfigValueDB("finalized_hash"); h != "0xalt" { // seit dem Start im Speicher unbekannt
		t.Errorf("finalized_hash %q, erwartet %q", h, "0xalt")
	}
	configSchreibenAendern(t, cs, "finalized_height", `NULL`)

	// Ein laufender Durchgang: Der Austausch beginnt nicht, solange er drin ist.
	altMax := resyncTorLeerMax
	resyncTorLeerMax = 50 * time.Millisecond
	defer func() { resyncTorLeerMax = altMax }()
	_, verlassen := dag.resyncTorBetreten()
	if fertig, err := dag.ResyncFromSnapshotURL(url, signer); err == nil || fertig != nil || !strings.Contains(err.Error(), "nothing changed") {
		t.Errorf("mit laufendem Durchgang: %v", err)
	}
	verlassen()
	frei("nach dem Abbruch")
	if h, _ := cs.GetFinalizedCheckpoint(); h != 4900 {
		t.Errorf("Checkpoint %d nach dem Abbruch, erwartet 4900", h)
	}

	fertig, err := dag.ResyncFromSnapshotURL(url, signer)
	if err != nil {
		t.Fatal(err)
	}
	if offen() {
		t.Error("nach dem Austausch ist das Tor offen, bevor der Aufrufer fertig ist")
	}
	if dag.resyncLaeuftMu.TryLock() {
		t.Error("ein zweiter Resync kann beginnen, bevor der Aufrufer fertig ist")
	}
	fertig()
	frei("am Ende")
}
