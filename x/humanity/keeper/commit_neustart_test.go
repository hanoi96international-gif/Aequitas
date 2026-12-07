package keeper

import (
	"context"
	"database/sql"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// Pruefung von #712, Befund 1 (OFFEN.md, 04.12.; Uebergabe, Schritt 5a):
// Meldete der Commit einen Fehler, rollten runAtomicWithOutbox,
// runAtomicDistributionWithOutbox und replayTransactions Speicher und
// Datenbank zurueck. Geschah der Commit trotzdem (die Verbindung riss nach
// dem Festschreiben ab), schrieb das Zurueckrollen den alten Stand ueber den
// festgeschriebenen: neue Konten geloescht, chain_config zurueckgesetzt,
// beides ohne Versionspruefung. Jetzt startet commitOderNeustart den Knoten
// unter der Sperre neu und fasst weder Speicher noch Datenbank an.

// commitGeschahMitFehler ersetzt txCommit: Der Commit geschieht in der
// Datenbank, gemeldet wird trotzdem ein Fehler, wie wenn die Verbindung nach
// dem Festschreiben abreisst. Gibt die Zahl der Aufrufe zurueck.
func commitGeschahMitFehler(t *testing.T) *int {
	t.Helper()
	n := 0
	alt := txCommit
	txCommit = func(tx *sql.Tx) error {
		n++
		if err := tx.Commit(); err != nil {
			t.Errorf("Testaufbau: der echte Commit scheiterte: %v", err)
			return err
		}
		return errors.New("Verbindung nach dem Commit abgerissen (Test)")
	}
	t.Cleanup(func() { txCommit = alt })
	return &n
}

// kontoInDB: Die Zeile von addr steht in chain_accounts und traegt den Saldo
// soll.
func kontoInDB(t *testing.T, cs *ChainState, addr string, soll float64) {
	t.Helper()
	var v float64
	err := cs.db.QueryRow(`SELECT balance::float8 FROM chain_accounts WHERE lower(address) = $1`, addr).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("Konto %s fehlt in der Datenbank -- die festgeschriebene Zeile wurde geloescht", addr)
	}
	if err != nil {
		t.Fatal(err)
	}
	if v != soll && v != soll*float64(DecimalPrecision) {
		t.Fatalf("Konto %s in der Datenbank: %v, festgeschrieben war %v", addr, v, soll)
	}
}

// nachCommitFehler: gemeinsame Pruefung nach einem Commit, der geschah und
// einen Fehler meldete. Neustart unter der Sperre, danach frei; activeTx leer;
// der Wert in chain_config und die Zeile im Ausgang sind die
// festgeschriebenen.
func nachCommitFehler(t *testing.T, cs *ChainState, code *int, unterSperre *bool, commits *int, ubiNeu, txHash string) {
	t.Helper()
	if *commits != 1 {
		t.Fatalf("Testaufbau: %d Commits, erwartet einer", *commits)
	}
	if *code != 9 || !*unterSperre {
		t.Fatalf("Commit meldet einen Fehler: Neustart-Code %d, unter der Sperre %v -- erwartet 9, true", *code, *unterSperre)
	}
	if !cs.mu.TryLock() {
		t.Fatal("cs.mu bleibt gesperrt")
	}
	offen := cs.activeTx
	cs.mu.Unlock()
	if offen != nil {
		t.Fatal("activeTx bleibt gesetzt")
	}
	if v, ok := cs.getConfigValueExistsDB("last_ubi_at"); !ok || v != ubiNeu {
		t.Fatalf("chain_config last_ubi_at = %q (vorhanden %v), festgeschrieben war %q", v, ok, ubiNeu)
	}
	var n int
	if err := cs.db.QueryRow(`SELECT count(*) FROM pending_txs WHERE tx_json LIKE '%' || $1 || '%'`, txHash).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("%d Zeilen im Ausgang fuer %s, festgeschrieben war eine", n, txHash)
	}
}

// Ohne Datenbank: Meldet der Commit einen Fehler, startet commitOderNeustart
// unter der Sperre neu und gibt den Fehler zurueck; ohne Fehler kein
// Neustart.
func TestCommitOderNeustart_FehlerStartetNeuUnterSperre(t *testing.T) {
	cs := newTestState()
	code, unterSperre := neustartMerken(t, cs)
	alt := txCommit
	t.Cleanup(func() { txCommit = alt })
	fehler := errors.New("Verbindung nach dem Commit abgerissen")
	txCommit = func(*sql.Tx) error { return fehler }
	cs.mu.Lock()
	err := commitOderNeustart(nil, "test")
	cs.mu.Unlock()
	if !errors.Is(err, fehler) {
		t.Fatalf("Fehler des Commits nicht weitergegeben: %v", err)
	}
	if *code != 9 || !*unterSperre {
		t.Fatalf("Commit meldet einen Fehler: Neustart-Code %d, unter der Sperre %v -- erwartet 9, true", *code, *unterSperre)
	}

	*code = -1
	txCommit = func(*sql.Tx) error { return nil }
	cs.mu.Lock()
	err = commitOderNeustart(nil, "test")
	cs.mu.Unlock()
	if err != nil || *code != -1 {
		t.Fatalf("Gutfall: Fehler %v, Neustart-Code %d", err, *code)
	}
}

// Missbrauch (Auftrag ueber runAtomicWithOutbox, oeffentliches RPC): Der
// Auftrag zieht A ab, legt ein neues Konto an und setzt last_ubi_at. Der
// Commit geschieht und meldet einen Fehler. Danach traegt die Datenbank den
// ganzen Auftrag statt eines Mischstands, und der Speicher ist unberuehrt.
func TestAtomic_CommitGeschahMitFehlerOhneMischstand_RealDB(t *testing.T) {
	cs := zustandFuerAtomicPanik(t)
	const frisch = "0x00000000000000000000000000000000000c0a01"
	const ubiNeu, txHash = "1800000101", "0xcommitgeschahmitfehler01"
	code, unterSperre := neustartMerken(t, cs)
	commits := commitGeschahMitFehler(t)

	err := cs.runAtomicWithOutbox([]string{atomicA, frisch}, false, func(ctx context.Context) (Transaction, error) {
		a, _ := cs.accounts.Get(atomicA)
		a.Balance = NewDecimal(990)
		if err := cs.saveAccountToDBCtx(ctx, a); err != nil {
			return Transaction{}, err
		}
		f := &AccountState{Address: frisch, Balance: NewDecimal(10)}
		cs.accounts.Set(frisch, f)
		if err := cs.saveAccountToDBCtx(ctx, f); err != nil {
			return Transaction{}, err
		}
		if err := cs.setConfigValueCtx(ctx, "last_ubi_at", ubiNeu); err != nil {
			return Transaction{}, err
		}
		return Transaction{Type: "noop", TxHash: txHash}, nil
	})
	if err == nil {
		t.Fatal("Testaufbau: runAtomicWithOutbox meldet den Fehler des Commits nicht")
	}
	nachCommitFehler(t, cs, code, unterSperre, commits, ubiNeu, txHash)
	if a := acct(cs, atomicA); a == nil || a.Balance.Float() != 990 {
		t.Fatal("Speicher zurueckgerollt (A)")
	}
	if f := acct(cs, frisch); f == nil || f.Balance.Float() != 10 {
		t.Fatal("Speicher zurueckgerollt (neues Konto)")
	}
	kontoInDB(t, cs, atomicA, 990)
	kontoInDB(t, cs, frisch, 10)
}

// Missbrauch (Verteilung ueber runAtomicDistributionWithOutbox, voller
// Schnappschuss): Die Runde schreibt B und last_ubi_at. Der Commit geschieht
// und meldet einen Fehler. Danach traegt die Datenbank die ganze Runde.
func TestVerteilung_CommitGeschahMitFehlerOhneMischstand_RealDB(t *testing.T) {
	cs := zustandFuerAtomicPanik(t)
	const ubiNeu, txHash = "1800000102", "0xcommitgeschahmitfehler02"
	code, unterSperre := neustartMerken(t, cs)
	commits := commitGeschahMitFehler(t)

	err := cs.runAtomicDistributionWithOutbox(func(ctx context.Context) ([]Transaction, error) {
		b, _ := cs.accounts.Get(atomicB)
		b.Balance = NewDecimal(5)
		if err := cs.saveAccountToDBCtx(ctx, b); err != nil {
			return nil, err
		}
		if err := cs.setConfigValueCtx(ctx, "last_ubi_at", ubiNeu); err != nil {
			return nil, err
		}
		return []Transaction{{Type: "noop", TxHash: txHash}}, nil
	})
	if err == nil {
		t.Fatal("Testaufbau: runAtomicDistributionWithOutbox meldet den Fehler des Commits nicht")
	}
	nachCommitFehler(t, cs, code, unterSperre, commits, ubiNeu, txHash)
	if b := acct(cs, atomicB); b == nil || b.Balance.Float() != 5 {
		t.Fatal("Speicher zurueckgerollt (B)")
	}
	kontoInDB(t, cs, atomicB, 5)
}

// Missbrauch (Nachspielen eines Peer-Blocks): eine Ueberweisung an ein neues
// Konto. Der Commit geschieht und meldet einen Fehler. Der Block gilt als
// nicht nachgespielt, die Datenbank traegt ihn aber ganz, nicht halb; der
// Speicher ist unberuehrt.
func TestNachspielen_CommitGeschahMitFehlerOhneMischstand_RealDB(t *testing.T) {
	truncateDistTestTables(t)
	cs := testKnoten(t, "unused-commit-neustart-test.json")
	if !cs.useDB {
		t.Fatal("expected a live PostgreSQL connection (cs.useDB == false) -- check DATABASE_URL")
	}
	sender, empfaenger := distTestAddr(311), distTestAddr(312)
	cs.mu.Lock()
	if err := cs.saveAccountToDB(&AccountState{Address: sender, Balance: NewDecimal(100)}); err != nil {
		cs.mu.Unlock()
		t.Fatal(err)
	}
	cs.mu.Unlock()
	dag := newOrphanTestDAG()
	dag.state = cs
	dag.bootHeight = 0
	dag.replayedBlocks = make(map[string]bool)
	dag.replayFailures = make(map[string]replayFailureState)
	dag.stateRootMismatches = map[string]int{}
	dag.stateRootMismatchLastAt = map[string]int64{}
	block := &Block{Height: 1, Hash: "commit-geschah-mit-fehler-1",
		Transactions: []Transaction{{Type: "transfer", Wallet: sender, To: empfaenger, Amount: 10}}}
	code, unterSperre := neustartMerken(t, cs)
	commits := commitGeschahMitFehler(t)

	if dag.replayTransactions(block, false) {
		t.Fatal("Block nach einem Fehler des Commits als nachgespielt gemeldet")
	}
	if *commits != 1 {
		t.Fatalf("Testaufbau: %d Commits, erwartet einer", *commits)
	}
	if *code != 9 || !*unterSperre {
		t.Fatalf("Commit meldet einen Fehler: Neustart-Code %d, unter der Sperre %v -- erwartet 9, true", *code, *unterSperre)
	}
	sperreFrei(t, cs)
	if e := acct(cs, empfaenger); e == nil || e.Balance.Float() != 10 {
		t.Fatal("Speicher zurueckgerollt (Empfaenger)")
	}
	kontoInDB(t, cs, sender, 90)
	kontoInDB(t, cs, empfaenger, 10)
}

// commitRuecknahmen: Aufrufe, die Speicher oder Datenbank auf einen
// Schnappschuss zuruecksetzen, einen Nullifier freigeben, eine Transaktion
// verwerfen oder accountSetXOR zuruecknehmen (die Schnellpfade), dazu die
// lokalen Ruecknahmen von Import und Resync (revertInMemory, restoreInMemory
// und fail, das restoreInMemory ruft).
var commitRuecknahmen = map[string]bool{
	"revertInMemory":               true,
	"restoreInMemory":              true,
	"fail":                         true,
	"zurueckrollenOderNeustart":    true,
	"restoreFromRollback":          true,
	"restoreFromRollbackLocked":    true,
	"restoreFromRollbackLockedCtx": true,
	"releaseNullifierLocked":       true,
	"Rollback":                     true,
	"abortWithRollback":            true,
	"revertAccountSetXOR":          true,
	"revertLeaves":                 true,
	"xorInto":                      true,
}

// Am Quelltext: Wer einen Schnappschuss fuer das Zurueckrollen nimmt
// (snapshotForRollbackLocked), haelt cs.mu und veraendert den Speicher vor
// dem Commit; wer schnellpfadFenster nutzt (die Schnellpfade), hat vor dem
// Commit accountSetXOR veraendert; wer neustartSperre nutzt (Import und
// Resync), ergaenzt oder ersetzt den Speicher vor dem Commit. Alle committen
// nur ueber commitOderNeustart, nie direkt ueber Commit oder txCommit, und
// nach dem Commit steht keiner der Aufrufe aus commitRuecknahmen, ausser im
// Rumpf eines `if errors.Is(…, errNichtFestgeschrieben)`: Dort ist sicher,
// dass der Commit nichts festschrieb. Die acht Aufrufer von
// commitOderNeustart haben einen solchen Zweig. Als Commit gilt ein Aufruf
// von commitOderNeustart oder einer lokalen Funktion, die es ruft
// (commitOrRollback in replayTransactions), ausser mit dem Argument false.
// txCommit ruft nur commitOderNeustart, und nur Tests weisen es neu zu.
//
// Die Pruefung liest Stellen im Quelltext, keine Wege: Ein Zurueckrollen, das
// vor dem Commit steht und erst danach laeuft (etwa in einem defer), faende
// sie nicht, und ob der Fehler im Zweig der des Commits ist, prueft sie
// nicht (das tun die Tests in commit_nichts_festgeschrieben_test.go).
func TestSchnappschuss_CommitNurUeberCommitOderNeustart(t *testing.T) {
	dateien, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	var funde []string
	ueberHelfer := map[string]bool{}
	mitZweig := map[string]bool{}
	for _, datei := range dateien {
		if strings.HasSuffix(datei, "_test.go") {
			continue
		}
		fs := token.NewFileSet()
		f, err := parser.ParseFile(fs, datei, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if a, ok := n.(*ast.AssignStmt); ok {
				for _, l := range a.Lhs {
					if id, ok := l.(*ast.Ident); ok && id.Name == "txCommit" {
						funde = append(funde, fs.Position(a.Pos()).String()+": txCommit wird ausserhalb eines Tests neu zugewiesen")
					}
				}
			}
			return true
		})
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			name := fd.Name.Name
			if fd.Recv != nil && len(fd.Recv.List) == 1 {
				if s, ok := fd.Recv.List[0].Type.(*ast.StarExpr); ok {
					if id, ok := s.X.(*ast.Ident); ok {
						name = id.Name + "." + name
					}
				}
			}
			// Lokale Funktionen, die commitOderNeustart rufen.
			commitHuellen := map[string]bool{}
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				a, ok := n.(*ast.AssignStmt)
				if !ok || len(a.Lhs) != 1 || len(a.Rhs) != 1 {
					return true
				}
				id, ok1 := a.Lhs[0].(*ast.Ident)
				fl, ok2 := a.Rhs[0].(*ast.FuncLit)
				if ok1 && ok2 && ruftFunktion(fl.Body, "commitOderNeustart") {
					commitHuellen[id.Name] = true
				}
				return true
			})
			// geprueft: die Funktion nimmt einen Schnappschuss oder nutzt
			// schnellpfadFenster oder neustartSperre.
			var geprueft bool
			var commitPos token.Pos
			type aufruf struct {
				name string
				pos  token.Pos
			}
			var aufrufe []aufruf
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				if cl, ok := n.(*ast.CompositeLit); ok {
					if id, ok := cl.Type.(*ast.Ident); ok && (id.Name == "schnellpfadFenster" || id.Name == "neustartSperre") {
						geprueft = true
					}
				}
				c, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				var callee string
				switch fn := c.Fun.(type) {
				case *ast.SelectorExpr:
					callee = fn.Sel.Name
				case *ast.Ident:
					callee = fn.Name
				}
				aufrufe = append(aufrufe, aufruf{callee, c.Pos()})
				switch {
				case callee == "snapshotForRollbackLocked":
					geprueft = true
				case callee == "txCommit" && name != "commitOderNeustart":
					funde = append(funde, fs.Position(c.Pos()).String()+": "+name+" ruft txCommit direkt")
				case callee == "commitOderNeustart" || commitHuellen[callee] && !argumentFalse(c):
					if !istInFunktionsliteral(fd.Body, c) && (commitPos == 0 || c.Pos() < commitPos) {
						commitPos = c.Pos()
					}
				}
				return true
			})
			if !geprueft {
				continue
			}
			for _, a := range aufrufe {
				if a.name == "Commit" {
					funde = append(funde, fs.Position(a.pos).String()+": "+name+" veraendert den Speicher vor dem Commit und committet direkt, nicht ueber commitOderNeustart")
				}
			}
			if commitPos == 0 {
				continue
			}
			ueberHelfer[name] = true
			zweige := nichtFestgeschriebenZweige(fd.Body)
			mitZweig[name] = len(zweige) > 0
			for _, a := range aufrufe {
				if commitRuecknahmen[a.name] && a.pos > commitPos && !innerhalbVon(zweige, a.pos) {
					funde = append(funde, fs.Position(a.pos).String()+": "+name+" ruft "+a.name+" nach dem Commit -- sein Ausgang kann unbekannt sein")
				}
			}
		}
	}
	sort.Strings(funde)
	for _, f := range funde {
		t.Error(f)
	}
	for _, n := range []string{"BlockDAG.replayTransactions", "ChainState.runAtomicDistributionWithOutbox", "ChainState.runAtomicWithOutbox",
		"ChainState.processTransferBatchConcurrent", "ChainState.registerHumanConcurrent", "ChainState.transferConcurrent",
		"ChainState.ImportSnapshotFromURL", "ChainState.wendeResyncSnapshotAn"} {
		if !ueberHelfer[n] {
			t.Errorf("%s committet nicht (mehr) ueber commitOderNeustart -- liest die Pruefung noch die richtige Stelle?", n)
		}
		if !mitZweig[n] {
			t.Errorf("%s hat keinen Zweig errors.Is(…, errNichtFestgeschrieben) -- nach einem Commit, der sicher nichts festschrieb, bliebe der Speicher veraendert", n)
		}
	}
}

// nichtFestgeschriebenZweige: die Ruempfe der if-Anweisungen in body mit der
// Bedingung errors.Is(x, errNichtFestgeschrieben), genau so geschrieben.
func nichtFestgeschriebenZweige(body ast.Node) []*ast.BlockStmt {
	var zweige []*ast.BlockStmt
	ast.Inspect(body, func(n ast.Node) bool {
		is, ok := n.(*ast.IfStmt)
		if !ok {
			return true
		}
		c, ok := is.Cond.(*ast.CallExpr)
		if !ok || len(c.Args) != 2 {
			return true
		}
		sel, ok := c.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "Is" {
			return true
		}
		if pkg, ok := sel.X.(*ast.Ident); !ok || pkg.Name != "errors" {
			return true
		}
		if id, ok := c.Args[1].(*ast.Ident); ok && id.Name == "errNichtFestgeschrieben" {
			zweige = append(zweige, is.Body)
		}
		return true
	})
	return zweige
}

// innerhalbVon: pos liegt in einem der Bloecke.
func innerhalbVon(bloecke []*ast.BlockStmt, pos token.Pos) bool {
	for _, b := range bloecke {
		if b.Pos() <= pos && pos < b.End() {
			return true
		}
	}
	return false
}

// ruftFunktion: body enthaelt einen Aufruf der Funktion name.
func ruftFunktion(body ast.Node, name string) bool {
	gefunden := false
	ast.Inspect(body, func(n ast.Node) bool {
		if c, ok := n.(*ast.CallExpr); ok {
			if id, ok := c.Fun.(*ast.Ident); ok && id.Name == name {
				gefunden = true
			}
		}
		return !gefunden
	})
	return gefunden
}

// argumentFalse: der Aufruf hat genau ein Argument, das Literal false.
func argumentFalse(c *ast.CallExpr) bool {
	if len(c.Args) != 1 {
		return false
	}
	id, ok := c.Args[0].(*ast.Ident)
	return ok && id.Name == "false"
}

// istInFunktionsliteral: c steht in body innerhalb eines Funktionsliterals.
func istInFunktionsliteral(body ast.Node, c *ast.CallExpr) bool {
	drin := false
	ast.Inspect(body, func(n ast.Node) bool {
		if fl, ok := n.(*ast.FuncLit); ok && fl.Pos() <= c.Pos() && c.End() <= fl.End() {
			drin = true
		}
		return !drin
	})
	return drin
}
