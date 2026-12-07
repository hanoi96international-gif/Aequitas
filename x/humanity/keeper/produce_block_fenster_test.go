package keeper

import (
	"runtime"
	"strings"
	"testing"
)

// ProduceBlock nach dem Speichern (OFFEN.md, 06.12.): Zwischen dem Speichern
// des Blocks in der Datenbank und dem Ende der Eintraege im Speicher-DAG
// (blocks, replayedBlocks, tips, Hoehe, Checkpoint) startet eine Panik den
// Knoten neu, solange replayMu und dag.mu gehalten sind. Davor und danach
// geht sie wie bisher ohne Neustart nach oben, und beide Sperren werden
// frei. Ohne Datenbank (newDeterminismTestDAG) gelingt das Speichern immer.

// nilMapPanik: r ist die Laufzeitpanik beim Schreiben in eine fehlende Map.
// Die Tests am Anfang und am Ende des Fensters zeigen damit, dass die Panik
// von dem Eintrag kommt, dessen Map sie entfernt haben.
func nilMapPanik(r interface{}) bool {
	e, ok := r.(runtime.Error)
	return ok && strings.Contains(e.Error(), "assignment to entry in nil map")
}

// produziereMitPanik ruft ProduceBlock und faengt die Panik, die
// herausgeht.
func produziereMitPanik(dag *BlockDAG) (b *Block, r interface{}) {
	defer func() { r = recover() }()
	return dag.ProduceBlock(), nil
}

// Gutfall: Ohne Eingriff entsteht ein Block, ohne Neustart. Zeigt auch, dass
// ProduceBlock in diesem Aufbau alle Tore passiert und bis zum Ende laeuft;
// die fuenf ProduceBlock-Tests danach aendern daran je eine Stelle.
func TestProduceBlock_OhnePanikKeinNeustart(t *testing.T) {
	dag, _ := newDeterminismTestDAG()
	code, _, _ := dagNeustartMerken(t, dag)
	b, r := produziereMitPanik(dag)
	if r != nil || b == nil {
		t.Fatalf("ohne Eingriff: Panik %v, Block %v", r, b != nil)
	}
	if *code != -1 {
		t.Fatalf("Neustart (Code %d) ohne Panik", *code)
	}
	if !dag.tips[b.Hash] || dag.blocks[b.Hash] != b || !dag.nachgespieltImSpeicher(b.Hash) {
		t.Fatal("der erzeugte Block steht nicht ganz im Speicher-DAG")
	}
	dagSperreFrei(t, dag)
	replayFrei(t, dag)
}

// Missbrauch: Die Panik kommt nach dem Speichern, mitten im Eintragen: Das
// Eintragen in replayedBlocks paniert, weil die Map fehlt (vor dem Speichern
// schreibt ProduceBlock nicht hinein, und Lesen ginge auch ohne Map). Der
// Block steht da schon in blocks, aber nicht in tips, und die Hoehe ist alt:
// ein halber Speicher-DAG. Neustart unter beiden Sperren.
func TestProduceBlock_PanikNachDemSpeichernStartetNeuUnterSperre(t *testing.T) {
	dag, _ := newDeterminismTestDAG()
	code, dagGehalten, replayGehalten := dagNeustartMerken(t, dag)
	dag.replayedBlocks = nil
	b, r := produziereMitPanik(dag)
	if r == nil {
		t.Fatalf("keine Panik aus ProduceBlock (Block %v, Neustart-Code %d): ohne Neustart erreicht der Test "+
			"das Fenster nicht, mit Neustart geht die Panik danach nicht weiter nach oben", b != nil, *code)
	}
	if *code != 9 || !*dagGehalten || !*replayGehalten {
		t.Fatalf("Panik nach dem Speichern: Neustart-Code %d, unter dag.mu %v, unter replayMu %v "+
			"(erwartet: 9, beide gehalten)", *code, *dagGehalten, *replayGehalten)
	}
	dagSperreFrei(t, dag)
	replayFrei(t, dag)
	if len(dag.blocks) != 1 || len(dag.tips) != 0 || dag.height != 0 {
		t.Fatalf("%d Bloecke, %d Spitzen, Hoehe %d (erwartet: der Block in blocks, keine Spitze, Hoehe 0)",
			len(dag.blocks), len(dag.tips), dag.height)
	}
}

// Missbrauch am Anfang der Eintraege im Speicher-DAG: Das Eintragen in
// dag.blocks paniert, weil die Map fehlt (vor dem Speichern liest
// ProduceBlock dag.blocks nur). Davor liegen im Fenster Korb, Rueckstau,
// Gebuehren, Index, SaveTxBatch und das Kuerzen von pendingTxs; dort findet
// sich ohne Datenbank keine Panik, die ein Test ausloesen koennte (Korb und
// Index sind im Test-DAG aus, der Block hat keine Transaktionen). Der Test
// faengt deshalb nur ein Fenster, das erst nach dem Eintragen in dag.blocks
// beginnt; ein Fenster, das dazwischen beginnt, faengt er nicht. Neustart
// unter beiden Sperren; danach ist dag.blocks noch nil, keine Spitze, Hoehe
// alt.
func TestProduceBlock_PanikAmAnfangDesFenstersStartetNeuUnterSperre(t *testing.T) {
	dag, _ := newDeterminismTestDAG()
	code, dagGehalten, replayGehalten := dagNeustartMerken(t, dag)
	dag.blocks = nil
	_, r := produziereMitPanik(dag)
	if !nilMapPanik(r) || *code != 9 || !*dagGehalten || !*replayGehalten {
		t.Fatalf("Panik beim Eintragen in dag.blocks: weitergereicht %v, Neustart-Code %d, unter dag.mu %v, "+
			"unter replayMu %v (erwartet: die Panik an der fehlenden Map, 9, beide gehalten)",
			r, *code, *dagGehalten, *replayGehalten)
	}
	dagSperreFrei(t, dag)
	replayFrei(t, dag)
	if dag.blocks != nil || len(dag.tips) != 0 || dag.height != 0 {
		t.Fatalf("dag.blocks %v, %d Spitzen, Hoehe %d (erwartet: dag.blocks nil, keine Spitze, Hoehe 0)",
			dag.blocks != nil, len(dag.tips), dag.height)
	}
}

// Missbrauch am Ende der Eintraege im Speicher-DAG: Das Eintragen der neuen
// Spitze paniert, weil die Map fehlt (vor dem Speichern liest ProduceBlock
// dag.tips nur, und das Loeschen der Eltern geht auch ohne Map). Der Block
// steht da schon in blocks und replayedBlocks, aber nicht in tips, und die
// Hoehe ist alt. Neustart unter beiden Sperren. Danach liegen im Fenster
// noch setHeight und der Checkpoint; dort findet sich ohne Datenbank keine
// Panik, die ein Test ausloesen koennte (der Weg ueber die Datenbank im
// Checkpoint laeuft in einer eigenen Goroutine). Der Test faengt deshalb
// nur ein Fenster, das vor dem Eintragen der Spitze endet.
func TestProduceBlock_PanikAmEndeDesFenstersStartetNeuUnterSperre(t *testing.T) {
	dag, _ := newDeterminismTestDAG()
	code, dagGehalten, replayGehalten := dagNeustartMerken(t, dag)
	dag.tips = nil
	_, r := produziereMitPanik(dag)
	if !nilMapPanik(r) || *code != 9 || !*dagGehalten || !*replayGehalten {
		t.Fatalf("Panik beim Eintragen der Spitze: weitergereicht %v, Neustart-Code %d, unter dag.mu %v, "+
			"unter replayMu %v (erwartet: die Panik an der fehlenden Map, 9, beide gehalten)",
			r, *code, *dagGehalten, *replayGehalten)
	}
	dagSperreFrei(t, dag)
	replayFrei(t, dag)
	if len(dag.blocks) != 1 || dag.height != 0 {
		t.Fatalf("%d Bloecke, Hoehe %d (erwartet: der Block in blocks, Hoehe 0)", len(dag.blocks), dag.height)
	}
	for h := range dag.blocks {
		if !dag.nachgespieltImSpeicher(h) {
			t.Fatal("der Block steht nicht in replayedBlocks: die Panik kam nicht am Ende des Fensters")
		}
	}
}

// Davor: Die Panik kommt beim Waehlen der Eltern, vor dem Speichern (eine
// Spitze mit einem Eintrag in dag.blocks mit nil-Block). Nichts ist
// gespeichert, kein Neustart; beide Sperren werden frei.
func TestProduceBlock_PanikVorDemSpeichernOhneNeustart(t *testing.T) {
	dag, _ := newDeterminismTestDAG()
	code, _, _ := dagNeustartMerken(t, dag)
	dag.tips["0xnil"] = true
	dag.blocks["0xnil"] = nil
	b, r := produziereMitPanik(dag)
	if r == nil {
		t.Fatalf("keine Panik (Block %v)", b != nil)
	}
	if *code != -1 {
		t.Fatalf("Neustart (Code %d) bei einer Panik vor dem Speichern", *code)
	}
	dagSperreFrei(t, dag)
	replayFrei(t, dag)
	if len(dag.blocks) != 1 || len(dag.tips) != 1 || dag.height != 0 {
		t.Fatalf("%d Bloecke, %d Spitzen, Hoehe %d: vor dem Speichern hat sich der Speicher-DAG veraendert",
			len(dag.blocks), len(dag.tips), dag.height)
	}
}

// Danach: Die Panik kommt nach dem Checkpoint, beim Benachrichtigen
// (Senden auf einen geschlossenen Kanal). Der Block steht da schon ganz im
// Speicher-DAG: kein Neustart, beide Sperren werden frei.
func TestProduceBlock_PanikNachDemEintragenOhneNeustart(t *testing.T) {
	dag, _ := newDeterminismTestDAG()
	code, _, _ := dagNeustartMerken(t, dag)
	zu := make(chan struct{})
	close(zu)
	dag.newBlockSubsMu.Lock()
	dag.newBlockSubs = map[chan struct{}]struct{}{zu: {}}
	dag.newBlockSubsMu.Unlock()
	vorher := dag.height
	b, r := produziereMitPanik(dag)
	if r == nil {
		t.Fatalf("keine Panik (Block %v)", b != nil)
	}
	if *code != -1 {
		t.Fatalf("Neustart (Code %d) bei einer Panik nach dem Eintragen", *code)
	}
	dagSperreFrei(t, dag)
	replayFrei(t, dag)
	if dag.height != vorher+1 || len(dag.tips) != 1 {
		t.Fatalf("Hoehe %d (vorher %d), %d Spitzen: der Block steht nicht ganz im Speicher-DAG",
			dag.height, vorher, len(dag.tips))
	}
	for h := range dag.tips {
		if dag.blocks[h] == nil || !dag.nachgespieltImSpeicher(h) {
			t.Fatalf("die neue Spitze %s steht nicht ganz im Speicher-DAG", h)
		}
	}
}

// Der Baustein allein: Panik und runtime.Goexit vor schliessen() starten
// neu, danach nicht.
func TestNeustartFenster_PanikStartetNeu(t *testing.T) {
	dag, _ := newDeterminismTestDAG()
	code, _, _ := dagNeustartMerken(t, dag)
	var r interface{}
	func() {
		defer func() { r = recover() }()
		f := &neustartFenster{wo: "Test"}
		defer f.neustartBeiAbbruch()
		panic("im Fenster")
	}()
	if r != "im Fenster" || *code != 9 {
		t.Fatalf("Panik im Fenster: Neustart-Code %d, weitergereicht %v (erwartet: 9, die Panik)", *code, r)
	}
}

func TestNeustartFenster_GoexitWieEinePanik(t *testing.T) {
	dag, _ := newDeterminismTestDAG()
	code, _, _ := dagNeustartMerken(t, dag)
	fertig := make(chan struct{})
	go func() {
		defer close(fertig)
		f := &neustartFenster{wo: "Test"}
		defer f.neustartBeiAbbruch()
		runtime.Goexit()
	}()
	<-fertig
	if *code != 9 {
		t.Fatalf("Goexit im Fenster: Neustart-Code %d (erwartet: 9)", *code)
	}
}

func TestNeustartFenster_NachSchliessenKeinNeustart(t *testing.T) {
	dag, _ := newDeterminismTestDAG()
	code, _, _ := dagNeustartMerken(t, dag)
	func() {
		f := &neustartFenster{wo: "Test"}
		defer f.neustartBeiAbbruch()
		f.schliessen()
	}()
	var r interface{}
	func() {
		defer func() { r = recover() }()
		f := &neustartFenster{wo: "Test"}
		defer f.neustartBeiAbbruch()
		f.schliessen()
		panic("nach dem Fenster")
	}()
	if r != "nach dem Fenster" || *code != -1 {
		t.Fatalf("nach schliessen(): Neustart-Code %d, weitergereicht %v (erwartet: -1, die Panik)", *code, r)
	}
}
