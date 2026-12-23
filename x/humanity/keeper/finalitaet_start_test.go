package keeper

import (
	"context"
	"os"
	"strings"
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
	for _, k := range []string{"max_block_height", "finalized_height", "finalized_blue_score"} {
		cs, dag := finalitaetTestAufbau(t, "5000", "4900", "4800")
		if err := cs.setConfigValueDB(k, "keine Zahl"); err != nil {
			t.Fatal(err)
		}
		if err := dag.finalitaetBeimStart(context.Background()); err == nil || !strings.Contains(err.Error(), k) {
			t.Errorf("%s ist keine Zahl: Fehler %v", k, err)
		}
		if cs.finalizedCacheLoaded {
			t.Errorf("%s ist keine Zahl: ein Checkpoint gilt als gelesen", k)
		}
	}

	cs, dag := finalitaetTestAufbau(t, "5000", "4900", "4800")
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

// NewBlockchain startet nicht, wenn finalitaetBeimStart scheitert.
func TestNewBlockchain_OhneFinalitaetKeinStart(t *testing.T) {
	src, err := os.ReadFile("block.go")
	if err != nil {
		t.Fatal(err)
	}
	_, nach, ok := strings.Cut(string(src), "if err := dag.finalitaetBeimStart(context.Background()); err != nil {")
	if !ok {
		t.Fatal("NewBlockchain ruft finalitaetBeimStart nicht")
	}
	zweig, _, _ := strings.Cut(nach, "\n\t}\n")
	if !strings.Contains(zweig, "os.Exit(1)") {
		t.Error("nach einem Fehler startet der Knoten trotzdem")
	}
}
