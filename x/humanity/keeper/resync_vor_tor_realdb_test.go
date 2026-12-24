package keeper

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Missbrauch gegen eine echte Datenbank: der Snapshot war beim Abruf noch
// innerhalb der Rueckschritt-Schranke, aber der Knoten lief waehrend des
// Abrufs weiter (das Tor ist dabei offen, PerformResync). Der Austausch prueft
// gegen die JETZIGE Hoehe und weist ab -- nichts wird geschrieben.
func TestWendeResyncSnapshotAn_RueckschrittGegenJetzigeHoehe_RealDB(t *testing.T) {
	truncateDistTestTables(t)
	cs := testKnoten(t, "unused-resync-vor-tor-test.json")
	if !cs.useDB {
		t.Fatal("erwartet eine echte PostgreSQL-Verbindung")
	}
	t.Cleanup(cs.erzeugerInstanzFreigeben)
	t.Setenv("ALLOW_RESYNC_REGRESSION", "")
	configMerken(t, cs, "max_block_height", "snapshot_import_height")
	altImport := cs.getConfigValueDB("snapshot_import_height")

	g := &resyncSnapshot{
		snap:    &StateSnapshot{Timestamp: time.Now().Unix(), Height: 2000},
		peerURL: "http://peer.invalid/api/snapshot",
		signer:  resyncTestSigner,
	}
	// Beim Abruf: lokal 2500 -- 500 hinter, innerhalb der Schranke.
	if err := cs.setConfigValueDB("max_block_height", "2500"); err != nil {
		t.Fatal(err)
	}
	if err := cs.pruefeResyncRueckschritt(g.peerURL, g.snap.Height); err != nil {
		t.Fatalf("beim Abruf schon abgewiesen: %v", err)
	}
	// Waehrend des Abrufs weiter: lokal 3500 -- 1500 hinter.
	if err := cs.setConfigValueDB("max_block_height", "3500"); err != nil {
		t.Fatal(err)
	}
	err := cs.wendeResyncSnapshotAn(g)
	if err == nil || !strings.Contains(err.Error(), "refusing resync") {
		t.Fatalf("Austausch gegen die jetzige Hoehe: %v, erwartet Abweisung", err)
	}
	if h := cs.getConfigValueDB("snapshot_import_height"); h != altImport {
		t.Fatalf("snapshot_import_height %q -> %q: der abgewiesene Snapshot hat geschrieben", altImport, h)
	}
	if h := cs.getConfigValueDB("max_block_height"); h != "3500" {
		t.Fatalf("max_block_height %q: der abgewiesene Snapshot hat geschrieben", h)
	}
}

// Kann der Knoten seine eigene Hoehe nicht lesen (Wert zerstoert, Datenbank
// weg), fragt er den Peer gar nicht erst: Der drosselt den Snapshot je
// Absenderadresse, und jeder vergebliche Abruf naehme ihn anderen weg.
func TestHoleResyncSnapshot_OhneEigeneHoeheKeinAbruf_RealDB(t *testing.T) {
	truncateDistTestTables(t)
	cs := testKnoten(t, "unused-resync-hoehe-test.json")
	t.Cleanup(cs.erzeugerInstanzFreigeben)
	resyncLokalErlauben(t)
	configMerken(t, cs, "max_block_height")
	var abrufe atomic.Int64
	peer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		abrufe.Add(1)
		http.Error(w, "kein Snapshot", http.StatusTeapot)
	}))
	t.Cleanup(peer.Close)
	// Eine geschlossene Verbindung, wie bei einem Knoten, der gerade endet.
	zu, err := sql.Open("postgres", "postgres://nirgends.invalid/x")
	if err != nil {
		t.Fatal(err)
	}
	if err := zu.Close(); err != nil {
		t.Fatal(err)
	}

	for _, f := range []struct {
		name, hoehe string
		cs          *ChainState
		grund       string
		abrufe      int64
	}{
		{"zerstoerter Wert", "zerstoert", cs, "own height not readable", 0},
		{"Datenbank zu", "7", &ChainState{db: zu, useDB: true}, "own height not readable", 0},
		{"Gegenprobe: lesbar", "7", cs, "HTTP 418", 1},
	} {
		if err := cs.setConfigValueDB("max_block_height", f.hoehe); err != nil {
			t.Fatal(err)
		}
		_, err := f.cs.holeResyncSnapshot(peer.URL+"/api/snapshot", resyncTestSigner)
		if err == nil || !strings.Contains(err.Error(), f.grund) || abrufe.Load() != f.abrufe {
			t.Fatalf("%s: %v nach %d Abrufen, erwartet %q nach %d", f.name, err, abrufe.Load(), f.grund, f.abrufe)
		}
		// Dieselbe Regel nach dem Abruf und vor dem Austausch: Die Hoehe kann
		// auch dazwischen unlesbar werden.
		if err := f.cs.pruefeResyncRueckschritt(peer.URL, 7); (err != nil) != (f.abrufe == 0) {
			t.Fatalf("%s: Rueckschritt-Schranke: %v", f.name, err)
		}
	}
}
