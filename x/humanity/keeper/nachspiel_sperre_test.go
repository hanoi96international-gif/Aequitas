package keeper

import (
	"runtime"
	"testing"
	"time"
)

// replayMu (Uebergabe, Schritt 2b): AddPeerBlock und repairUnreplayedBlocks
// halten replayMu ueber das Nachspielen. Verlaesst eine von ihnen die Sperre
// durch eine Panik oder runtime.Goexit, startet der Knoten unter der Sperre
// neu (nachspielSperre). Vorher blieb replayMu liegen, wenn die Panik
// ausserhalb von cs.mu geschah. Danach wartete jede Annahme eines fremden
// Blocks und jede Erzeugung auf die Sperre: Der Knoten stand.

// MISSBRAUCH: Unter der Snapshot-Hoehe (hier bootHeight) traegt
// replayTransactions einen Block ausserhalb von cs.mu als nachgespielt ein.
// Ohne Map replayedBlocks paniert das, waehrend AddPeerBlock replayMu haelt.
// Dann Neustart unter replayMu; danach ist replayMu frei, und die Panik geht
// weiter nach oben.
func TestAddPeerBlock_PanikImNachspielenStartetNeuUnterSperre(t *testing.T) {
	dag, blk := peerBlockDAG(t)
	dag.replayFailures = make(map[string]replayFailureState)
	dag.replayedBlocks = nil
	dag.bootHeight = 5
	code, _, replayGehalten := dagNeustartMerken(t, dag)
	if r := panikAuffangen(func() { dag.AddPeerBlock(blk) }); r == nil {
		t.Fatal("Testaufbau: keine Panik im Nachspielen")
	}
	if _, drin := dag.blocks[blk.Hash]; drin {
		t.Fatal("Testaufbau: die Panik kam erst beim Einhaengen")
	}
	if *code != 9 {
		t.Fatalf("Panik im Nachspielen, aber kein Neustart (Code %d) -- replayMu bliebe liegen oder ein halber Zustand frei", *code)
	}
	if !*replayGehalten {
		t.Fatal("Neustart ohne gehaltenes replayMu -- ProduceBlock koennte auf dem halben Zustand bauen")
	}
	replayFrei(t, dag)
	dagSperreFrei(t, dag)
}

// Gegenstueck zum Missbrauchstest: Scheitert das Nachspielen regulaer (hier:
// der Block ist nach einem Fehlschlag noch zurueckgestellt), gibt AddPeerBlock
// replayMu frei, ohne Neustart, und nimmt den Block spaeter an.
func TestAddPeerBlock_ScheiterndesNachspielenGibtFreiOhneNeustart(t *testing.T) {
	dag, blk := peerBlockDAG(t)
	dag.replayFailures = map[string]replayFailureState{blk.Hash: {count: 1, lastTriedAt: time.Now()}}
	dag.softRetryBlocks = map[string]*Block{}
	dag.softRetryFirstAt = map[string]time.Time{}
	code, _, _ := dagNeustartMerken(t, dag)
	if dag.AddPeerBlock(blk) {
		t.Fatal("Testaufbau: Block trotz Zurueckstellung angenommen")
	}
	if *code != -1 {
		t.Fatalf("Neustart (Code %d) nach einem regulaer gescheiterten Nachspielen", *code)
	}
	replayFrei(t, dag)
	dagSperreFrei(t, dag)
	delete(dag.replayFailures, blk.Hash)
	if !dag.AddPeerBlock(blk) {
		t.Fatal("nach dem Ende der Zurueckstellung wird der Block nicht angenommen")
	}
	if *code != -1 {
		t.Fatalf("Neustart (Code %d) bei der Annahme", *code)
	}
	replayFrei(t, dag)
}

// MISSBRAUCH: Ohne Zustand paniert das Nachspielen in der Reparatur nach dem
// Start vor cs.mu (beim Lesen der Snapshot-Hoehe), waehrend
// repairUnreplayedBlocks replayMu haelt. Dann Neustart unter replayMu;
// danach ist replayMu frei, und die Panik geht weiter nach oben.
func TestRepairUnreplayedBlocks_PanikStartetNeuUnterSperre(t *testing.T) {
	dag, _ := peerBlockDAG(t)
	dag.replayFailures = make(map[string]replayFailureState)
	dag.state = nil
	dag.unreplayedAtBoot = []*Block{{Hash: "luecke", Height: 7}}
	code, _, replayGehalten := dagNeustartMerken(t, dag)
	if r := panikAuffangen(func() { dag.repairUnreplayedBlocks() }); r == nil {
		t.Fatal("Testaufbau: keine Panik beim Nachspielen in der Reparatur")
	}
	if *code != 9 || !*replayGehalten {
		t.Fatalf("Panik in der Reparatur: Neustart-Code %d, unter replayMu %v -- erwartet 9, true", *code, *replayGehalten)
	}
	replayFrei(t, dag)
}

// Gutfall: Die Reparatur spielt einen Block ohne Neustart nach und gibt
// replayMu frei.
func TestRepairUnreplayedBlocks_OhnePanikKeinNeustart(t *testing.T) {
	dag, _ := peerBlockDAG(t)
	dag.replayFailures = make(map[string]replayFailureState)
	genesis := dag.blocks["deadbeef"]
	dag.unreplayedAtBoot = []*Block{genesis}
	code, _, _ := dagNeustartMerken(t, dag)
	dag.repairUnreplayedBlocks()
	if *code != -1 {
		t.Fatalf("Neustart (Code %d) ohne Panik", *code)
	}
	if !dag.nachgespieltImSpeicher(genesis.Hash) {
		t.Fatal("Testaufbau: die Reparatur hat den Block nicht nachgespielt")
	}
	replayFrei(t, dag)
}

func TestNachspielSperre_PanikStartetNeuUnterSperre(t *testing.T) {
	dag := newOrphanTestDAG()
	code, _, replayGehalten := dagNeustartMerken(t, dag)
	r := panikAuffangen(func() {
		s := &nachspielSperre{dag: dag, wo: "test"}
		dag.replayMu.Lock()
		defer s.beiPanikNachspiel()
		panic("halb nachgespielt")
	})
	if r == nil {
		t.Fatal("Die Panik ging verloren -- der Aufrufer muss sie sehen")
	}
	if *code != 9 || !*replayGehalten {
		t.Fatalf("Panik unter replayMu: Neustart-Code %d, unter der Sperre %v -- erwartet 9, true", *code, *replayGehalten)
	}
	replayFrei(t, dag)
}

// runtime.Goexit verlaesst die Sperre ohne Panik: trotzdem Neustart unter
// der Sperre (der Zustand kann halb sein), nicht nur frei.
func TestNachspielSperre_GoexitWieEinePanik(t *testing.T) {
	dag := newOrphanTestDAG()
	code, _, replayGehalten := dagNeustartMerken(t, dag)
	fertig := make(chan struct{})
	go func() {
		defer close(fertig)
		s := &nachspielSperre{dag: dag, wo: "test"}
		dag.replayMu.Lock()
		defer s.beiPanikNachspiel()
		runtime.Goexit()
	}()
	<-fertig
	if *code != 9 || !*replayGehalten {
		t.Fatalf("Goexit unter replayMu: Neustart-Code %d, unter der Sperre %v -- erwartet 9, true", *code, *replayGehalten)
	}
	replayFrei(t, dag)
}

// Nach entsperren tut beiPanikNachspiel nichts: kein Neustart, und eine
// spaetere Panik geht unberuehrt weiter.
func TestNachspielSperre_RegulaererAusgangOhneNeustart(t *testing.T) {
	dag := newOrphanTestDAG()
	code, _, _ := dagNeustartMerken(t, dag)
	func() {
		s := &nachspielSperre{dag: dag, wo: "test"}
		dag.replayMu.Lock()
		defer s.beiPanikNachspiel()
		s.entsperren()
	}()
	if *code != -1 {
		t.Fatalf("Neustart (Code %d) nach regulaerer Freigabe", *code)
	}
	replayFrei(t, dag)
	r := panikAuffangen(func() {
		s := &nachspielSperre{dag: dag, wo: "test"}
		dag.replayMu.Lock()
		defer s.beiPanikNachspiel()
		s.entsperren()
		panic("nach der Freigabe")
	})
	if r == nil || *code != -1 {
		t.Fatalf("Panik nach der Freigabe: weitergereicht %v, Neustart-Code %d -- erwartet true, -1", r != nil, *code)
	}
	replayFrei(t, dag)
}
