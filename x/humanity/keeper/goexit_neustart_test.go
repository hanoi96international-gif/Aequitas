package keeper

import (
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"runtime"
	"strings"
	"testing"
)

// Goexit einheitlich (Pruefung von #727, Hinweis 1; Uebergabe, Schritt 9):
// zustandAendern und das defer in replayTransactions starten auch dann unter
// der Sperre neu, wenn runtime.Goexit die Sperre verlaesst, nicht nur bei
// einer Panik -- wie neustartSperre, dagSperre, nachspielSperre und
// neustartFenster. Vorher gaben beide die Sperre bei Goexit ohne Neustart
// frei. Der regulaere Weg bleibt ohne Neustart.

func TestZustandAendern_GoexitStartetNeuUnterSperre(t *testing.T) {
	cs := newTestState()
	code, unterSperre := neustartMerken(t, cs)
	fertig := make(chan struct{})
	go func() {
		defer close(fertig)
		cs.zustandAendern("test", func() { runtime.Goexit() })
	}()
	<-fertig
	if *code != 9 || !*unterSperre {
		t.Fatalf("Goexit in zustandAendern: Neustart-Code %d, unter der Sperre %v -- erwartet 9, true", *code, *unterSperre)
	}
	sperreFrei(t, cs)
}

// nachspielenMitCheckpoint: ein Block mit einer gueltigen Checkpoint-
// Transaktion, ohne Datenbank. Das Nachspielen ruft checkpointReplayLeser
// unter cs.mu (siehe replayTransactions, Fall checkpointTxArt); die Tests
// ersetzen ihn.
func nachspielenMitCheckpoint(t *testing.T) (*vorschlagFall, *Block) {
	t.Helper()
	f := neuerVorschlagFall(t, false)
	checkpointTxAn(t)
	d := f.dag
	d.bootHeight = 0
	d.replayFailures = make(map[string]replayFailureState)
	d.stateRootMismatches = map[string]int{}
	d.stateRootMismatchLastAt = map[string]int64{}
	alt := checkpointReplayLeser
	checkpointReplayLeser = func(sqlExecutor) kopfLeser { return f.koepfe.leser() }
	t.Cleanup(func() { checkpointReplayLeser = alt })
	b1 := f.blocks[1]
	b := &Block{Height: 901, Hash: cpHash(9101), Timestamp: b1.Timestamp + 200, ParentHashes: []string{b1.Hash},
		Transactions: []Transaction{neueCheckpointTx(f.zertFuer(t, b1))}}
	return f, b
}

// Missbrauch: runtime.Goexit unter cs.mu, mitten im Nachspielen (im
// Checkpoint-Leser). Neustart unter der Sperre, danach ist sie frei.
func TestReplay_GoexitStartetNeuUnterSperre(t *testing.T) {
	f, b := nachspielenMitCheckpoint(t)
	d := f.dag
	erreicht := false
	leser := checkpointReplayLeser
	checkpointReplayLeser = func(q sqlExecutor) kopfLeser {
		erreicht = true
		runtime.Goexit()
		return leser(q)
	}
	code, unterSperre := neustartMerken(t, d.state)
	fertig := make(chan struct{})
	go func() {
		defer close(fertig)
		d.replayTransactions(b, true)
	}()
	<-fertig
	if !erreicht {
		t.Fatal("Testaufbau: das Nachspielen erreichte den Checkpoint-Leser nicht")
	}
	if *code != 9 || !*unterSperre {
		t.Fatalf("Goexit beim Nachspielen: Neustart-Code %d, unter der Sperre %v -- erwartet 9, true", *code, *unterSperre)
	}
	sperreFrei(t, d.state)
}

// Gutfall: Ohne Datenbank ist der Checkpoint nicht pruefbar, und das
// Nachspielen weist den Block regulaer ab (return false); ein leerer Block
// wird regulaer nachgespielt (return true). Beides ohne Neustart.
func TestReplay_RegulaerOhneNeustart(t *testing.T) {
	f, b := nachspielenMitCheckpoint(t)
	d := f.dag
	code, _ := neustartMerken(t, d.state)
	if d.replayTransactions(b, true) {
		t.Fatal("Testaufbau: der Block mit Checkpoint wurde ohne Datenbank nachgespielt")
	}
	if *code != -1 {
		t.Fatalf("Neustart (Code %d) nach regulaerem Abweisen", *code)
	}
	leer := &Block{Height: 902, Hash: cpHash(9102), Timestamp: b.Timestamp, ParentHashes: b.ParentHashes}
	if !d.replayTransactions(leer, true) {
		t.Fatal("Testaufbau: der leere Block wurde nicht nachgespielt")
	}
	if *code != -1 {
		t.Fatalf("Neustart (Code %d) nach regulaerem Nachspielen", *code)
	}
	sperreFrei(t, d.state)
}

// Am Quelltext: In replayTransactions steht direkt vor jedem return nach
// dag.state.mu.Lock() die Anweisung regulaer = true, und sie steht nirgends
// sonst. Jedes solche return gibt nur Bezeichner oder Literale zurueck. Ein
// return in einem Funktionsliteral verlaesst replayTransactions nicht und
// zaehlt nicht. Fehlte der Merker an einem Ausgang, startete der Knoten dort
// auf dem regulaeren Weg neu; stuende er frueher, verdeckte er ein spaeteres
// runtime.Goexit. Ein Aufruf im return liefe nach dem Merker, ein
// runtime.Goexit darin ebenso (Pruefung von #751, H3).
func TestReplayTransactions_JedesReturnSetztRegulaer(t *testing.T) {
	fs := token.NewFileSet()
	datei, err := parser.ParseFile(fs, "block.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var fd *ast.FuncDecl
	for _, d := range datei.Decls {
		if f, ok := d.(*ast.FuncDecl); ok && f.Name.Name == "replayTransactions" && f.Recv != nil {
			fd = f
		}
	}
	if fd == nil {
		t.Fatal("replayTransactions nicht gefunden")
	}
	text := func(n ast.Node) string {
		var b strings.Builder
		printer.Fprint(&b, fs, n)
		return b.String()
	}
	istMerker := func(s ast.Stmt) bool {
		a, ok := s.(*ast.AssignStmt)
		return ok && a.Tok == token.ASSIGN && text(a) == "regulaer = true"
	}
	var sperre token.Pos
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		if _, ok := n.(*ast.FuncLit); ok {
			return false
		}
		if es, ok := n.(*ast.ExprStmt); ok && sperre == 0 && text(es) == "dag.state.mu.Lock()" {
			sperre = es.Pos()
		}
		return true
	})
	if sperre == 0 {
		t.Fatal("dag.state.mu.Lock() in replayTransactions nicht gefunden")
	}
	returns, merker := 0, 0
	liste := func(stmts []ast.Stmt) {
		for i, s := range stmts {
			if istMerker(s) {
				merker++
				if i+1 >= len(stmts) {
					t.Errorf("%s: regulaer = true ohne return danach", fs.Position(s.Pos()))
				} else if _, ok := stmts[i+1].(*ast.ReturnStmt); !ok {
					t.Errorf("%s: regulaer = true ohne return direkt danach", fs.Position(s.Pos()))
				}
			}
			if r, ok := s.(*ast.ReturnStmt); ok && r.Pos() > sperre {
				returns++
				if i == 0 || !istMerker(stmts[i-1]) {
					t.Errorf("%s: return nach dag.state.mu.Lock() ohne regulaer = true direkt davor", fs.Position(r.Pos()))
				}
				for _, e := range r.Results {
					switch e.(type) {
					case *ast.Ident, *ast.BasicLit:
					default:
						t.Errorf("%s: return %s nach dag.state.mu.Lock() -- nach dem Merker nur Bezeichner oder Literale, ein Aufruf liefe ohne Neustart bei runtime.Goexit", fs.Position(r.Pos()), text(e))
					}
				}
			}
		}
	}
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.BlockStmt:
			liste(x.List)
		case *ast.CaseClause:
			liste(x.Body)
		case *ast.CommClause:
			liste(x.Body)
		case *ast.LabeledStmt:
			if _, ok := x.Stmt.(*ast.ReturnStmt); ok {
				t.Errorf("%s: return mit Marke -- die Pruefung liest nur Anweisungslisten", fs.Position(x.Pos()))
			}
		}
		return true
	})
	if returns < 5 {
		t.Fatalf("nur %d return nach der Sperre gefunden (am 06.12. waren es 5) -- liest die Pruefung noch die richtige Stelle?", returns)
	}
	if merker != returns {
		t.Fatalf("%d-mal regulaer = true, aber %d return nach der Sperre", merker, returns)
	}
}

// Pruefung von #751, H4: Verliess runtime.Goexit die Sperre, meldete
// panikNeustart „Panik in … (<nil>)“, und wer das Log las, suchte eine Panik.
// Jetzt nennt die Meldung Goexit; eine echte Panik meldet sie wie bisher mit
// ihrem Wert.
func TestPanikGrund_GoexitIstKeinePanik(t *testing.T) {
	if g := panikGrund("Nachspielen Block #7", nil); strings.HasPrefix(g, "Panik in") || g != "runtime.Goexit oder Abbruch ohne Panik in Nachspielen Block #7" {
		t.Fatalf("ohne Panik: %q -- erwartet runtime.Goexit und den Ort, nicht „Panik in … (<nil>)“", g)
	}
	if g := panikGrund("zustandAendern", "kaputt"); g != "Panik in zustandAendern (kaputt)" {
		t.Fatalf("mit Panik: %q", g)
	}
	var r interface{}
	func() {
		defer func() { r = recover() }()
		panic(nil)
	}()
	if g := panikGrund("Test", r); !strings.HasPrefix(g, "Panik in Test (") {
		t.Fatalf("panic(nil): %q -- erwartet eine Panik (seit Go 1.21 *runtime.PanicNilError)", g)
	}
}
