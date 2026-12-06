package keeper

import (
	"runtime"
	"testing"
)

// Schreibsperren, Teil 3 (OFFEN 7b): AddPeerBlock haelt dag.mu zweimal --
// beim Pruefen und beim Einhaengen. Paniert etwas beim Pruefen, wird die
// Sperre frei (dort bleibt kein halber Zustand). Paniert etwas beim
// Einhaengen, startet der Knoten neu, waehrend er dag.mu und replayMu haelt.
// Vorher blieb dag.mu in beiden Faellen liegen: Der Knoten stand.

// dagNeustartMerken ersetzt atomicNeustart: merkt den Code und ob dag.mu und
// replayMu beim Neustart gehalten waren.
func dagNeustartMerken(t *testing.T, dag *BlockDAG) (code *int, dagGehalten, replayGehalten *bool) {
	t.Helper()
	c, d, r := -1, false, false
	alt := atomicNeustart
	atomicNeustart = func(n int) {
		c = n
		if dag.mu.TryLock() {
			dag.mu.Unlock()
		} else {
			d = true
		}
		if dag.replayMu.TryLock() {
			dag.replayMu.Unlock()
		} else {
			r = true
		}
	}
	t.Cleanup(func() { atomicNeustart = alt })
	return &c, &d, &r
}

// dagSperreFrei: dag.mu ist frei (und bleibt es).
func dagSperreFrei(t *testing.T, dag *BlockDAG) {
	t.Helper()
	if !dag.mu.TryLock() {
		t.Fatal("dag.mu bleibt nach der Panik gesperrt -- der Knoten stuende")
	}
	dag.mu.Unlock()
}

// replayFrei: replayMu ist frei.
func replayFrei(t *testing.T, dag *BlockDAG) {
	t.Helper()
	if !dag.replayMu.TryLock() {
		t.Fatal("replayMu bleibt gesperrt")
	}
	dag.replayMu.Unlock()
}

// peerBlockDAG: ein Block, den AddPeerBlock ohne Eingriff annimmt
// (zugelassener Erzeuger, Genesis als Elternteil, Zustand ohne Datenbank).
func peerBlockDAG(t *testing.T) (*BlockDAG, *Block) {
	t.Helper()
	blk := signTestBlockWithParent(t, 1, "deadbeef")
	return fromSyncAnnahmeDAG(t, blk.Proposer, &ChainState{}), blk
}

// Gutfall und Gegenstueck zu den Paniktests: angenommen, kein Neustart,
// beide Sperren frei.
func TestAddPeerBlock_OhnePanikKeinNeustart(t *testing.T) {
	dag, blk := peerBlockDAG(t)
	code, _, _ := dagNeustartMerken(t, dag)
	if !dag.AddPeerBlock(blk) {
		t.Fatal("Testaufbau: Block nicht angenommen")
	}
	if !dag.tips[blk.Hash] {
		t.Fatal("Testaufbau: Block nicht als Spitze eingehaengt")
	}
	// Derselbe Block noch einmal: Ausgang beim Pruefen ("schon bekannt").
	if dag.AddPeerBlock(blk) {
		t.Fatal("ein bekannter Block wurde noch einmal angenommen")
	}
	if *code != -1 {
		t.Fatalf("Neustart (Code %d) ohne Panik", *code)
	}
	dagSperreFrei(t, dag)
	replayFrei(t, dag)
}

// MISSBRAUCH: Ein Eintrag ohne Block unter dem eigenen Hash laesst die erste
// Pruefung unter dag.mu paniken (existing.Proposer). Die Sperre wird frei,
// ohne Neustart, und die Panik geht weiter nach oben (zum recover des
// Aufrufers). Vorher blieb dag.mu liegen.
func TestAddPeerBlock_PanikBeimPruefenGibtSperreFrei(t *testing.T) {
	dag, blk := peerBlockDAG(t)
	dag.blocks[blk.Hash] = nil
	code, _, _ := dagNeustartMerken(t, dag)
	if r := panikAuffangen(func() { dag.AddPeerBlock(blk) }); r == nil {
		t.Fatal("Testaufbau: keine Panik beim Pruefen")
	}
	if *code != -1 {
		t.Fatalf("Neustart (Code %d) nach einer Panik beim Pruefen -- dort bleibt kein halber Zustand", *code)
	}
	dagSperreFrei(t, dag)
	replayFrei(t, dag)
	// Der Knoten nimmt danach wieder Bloecke an.
	delete(dag.blocks, blk.Hash)
	if !dag.AddPeerBlock(blk) {
		t.Fatal("nach der Panik nimmt der Knoten keinen Block mehr an")
	}
}

// MISSBRAUCH: Ohne Spitzen-Map paniert das Einhaengen (dag.tips[hash] =
// true), nachdem der Block schon in dag.blocks steht und nachgespielt ist.
// Dann Neustart unter dag.mu und replayMu; danach ist dag.mu frei, und die
// Panik geht weiter nach oben. Vorher blieb dag.mu liegen.
func TestAddPeerBlock_PanikBeimEinhaengenStartetNeuUnterSperre(t *testing.T) {
	dag, blk := peerBlockDAG(t)
	dag.tips = nil
	code, dagGehalten, replayGehalten := dagNeustartMerken(t, dag)
	if r := panikAuffangen(func() { dag.AddPeerBlock(blk) }); r == nil {
		t.Fatal("Testaufbau: keine Panik beim Einhaengen")
	}
	if _, drin := dag.blocks[blk.Hash]; !drin {
		t.Fatal("Testaufbau: die Panik kam vor dem Einhaengen")
	}
	if *code != 9 {
		t.Fatalf("Panik beim Einhaengen, aber kein Neustart (Code %d)", *code)
	}
	if !*dagGehalten || !*replayGehalten {
		t.Fatalf("Neustart ohne gehaltene Sperren (dag.mu %v, replayMu %v) -- eine andere Goroutine koennte den halb eingehaengten Block sehen oder darauf bauen", *dagGehalten, *replayGehalten)
	}
	// Danach sind beide Sperren frei: Die Panik laeuft weiter durch
	// nachspiel.beiPanikNachspiel, das replayMu freigibt (ausserhalb des
	// Tests endet der Prozess schon beim ersten Neustart).
	dagSperreFrei(t, dag)
	replayFrei(t, dag)
}

func TestDagSperre_PanikGibtFreiOhneNeustart(t *testing.T) {
	dag := newOrphanTestDAG()
	code, _, _ := dagNeustartMerken(t, dag)
	r := panikAuffangen(func() {
		s := &dagSperre{dag: dag}
		dag.mu.Lock()
		defer s.beiPanikDag()
		panic("beim Pruefen")
	})
	if r == nil {
		t.Fatal("Die Panik ging verloren -- der Aufrufer muss sie sehen")
	}
	if *code != -1 {
		t.Fatalf("Neustart (Code %d) ohne neustart", *code)
	}
	dagSperreFrei(t, dag)
}

func TestDagSperre_PanikStartetNeuUnterSperre(t *testing.T) {
	dag := newOrphanTestDAG()
	code, dagGehalten, _ := dagNeustartMerken(t, dag)
	r := panikAuffangen(func() {
		s := &dagSperre{dag: dag, wo: "test", neustart: true}
		dag.mu.Lock()
		defer s.beiPanikDag()
		panic("halb eingehaengt")
	})
	if r == nil {
		t.Fatal("Die Panik ging verloren -- der Aufrufer muss sie sehen")
	}
	if *code != 9 || !*dagGehalten {
		t.Fatalf("Panik unter der Sperre: Neustart-Code %d, unter der Sperre %v -- erwartet 9, true", *code, *dagGehalten)
	}
	dagSperreFrei(t, dag)
}

// runtime.Goexit verlaesst die Sperre ohne Panik: mit neustart trotzdem
// Neustart unter der Sperre (der Zustand kann halb sein), ohne nur frei.
func TestDagSperre_GoexitWieEinePanik(t *testing.T) {
	for _, neustart := range []bool{false, true} {
		dag := newOrphanTestDAG()
		code, dagGehalten, _ := dagNeustartMerken(t, dag)
		fertig := make(chan struct{})
		go func() {
			defer close(fertig)
			s := &dagSperre{dag: dag, wo: "test", neustart: neustart}
			dag.mu.Lock()
			defer s.beiPanikDag()
			runtime.Goexit()
		}()
		<-fertig
		if neustart && (*code != 9 || !*dagGehalten) {
			t.Fatalf("Goexit mit neustart: Code %d, unter der Sperre %v -- erwartet 9, true", *code, *dagGehalten)
		}
		if !neustart && *code != -1 {
			t.Fatalf("Goexit ohne neustart: Neustart (Code %d)", *code)
		}
		dagSperreFrei(t, dag)
	}
}

func TestDagSperre_RegulaererAusgangOhneNeustart(t *testing.T) {
	for _, neustart := range []bool{false, true} {
		dag := newOrphanTestDAG()
		code, _, _ := dagNeustartMerken(t, dag)
		func() {
			s := &dagSperre{dag: dag, wo: "test", neustart: neustart}
			dag.mu.Lock()
			defer s.beiPanikDag()
			s.entsperren()
			// Nach der Freigabe arbeitet die Funktion ohne Sperre weiter;
			// eine Panik dort faengt beiPanikDag nicht ab.
		}()
		if *code != -1 {
			t.Fatalf("Neustart (Code %d) nach regulaerer Freigabe", *code)
		}
		dagSperreFrei(t, dag)
		r := panikAuffangen(func() {
			s := &dagSperre{dag: dag, wo: "test", neustart: neustart}
			dag.mu.Lock()
			defer s.beiPanikDag()
			s.entsperren()
			panic("nach der Freigabe")
		})
		if r == nil || *code != -1 {
			t.Fatalf("Panik nach der Freigabe: weitergereicht %v, Neustart-Code %d -- erwartet true, -1", r != nil, *code)
		}
		dagSperreFrei(t, dag)
	}
}
