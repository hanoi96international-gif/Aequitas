package keeper

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// Jede Sperre von cs.mu, dag.mu und den weiteren Sperren aus
// gepruefteSperre wird mit defer freigegeben (OFFEN 7b).
//
// Paniert etwas zwischen Lock und einem Unlock ohne defer, bleibt die Sperre
// liegen: ein recover weiter oben (HTTP-Handler, SafeCall) faengt die Panik,
// der Knoten steht trotzdem -- und bei einem einzelnen Validator merkt das
// der Totmann nicht. Regel: direkt nach X.Lock()/X.RLock() folgt
// `defer X.Unlock()` (bzw. RUnlock) oder ein `defer func() { ... X.Unlock()
// ... }()`. Was die Regel noch nicht erfuellt, steht in sperreOhneDefer --
// die Liste darf nur kuerzer werden: eine neue Stelle schlaegt an, und eine
// behobene muss aus der Liste.
//
// Nach cs.mu.Lock() darf statt dessen `defer X.beiPanik()` stehen, nach
// dag.mu.Lock() `defer X.beiPanikDag()`, nach dag.replayMu.Lock()
// `defer X.beiPanikNachspiel()` (panikFreigaben). Dann gibt die Funktion
// diese Sperre nur mit X.entsperren() frei, nie direkt und nie in einem
// weiteren defer auf demselben Weg (freigabenNebenBeiPanik). Ein
// solches defer steht nur als naechste Anweisung nach dem Lock einer Sperre
// aus gepruefteSperre, in derselben Anweisungsliste und ohne Marke. Jedes
// andere, auch in einem Funktionsliteral oder einem anderen defer, ist ein
// Fund "Funktion (beiPanik ohne Lock)".
//
// X.entsperren() steht nur nach einem solchen richtig platzierten
// `defer X.beiPanik()` mit demselben X, in derselben oder einer umgebenden
// Funktion; sonst ist es ein Fund "Funktion (entsperren ohne beiPanik)".
// Ebenso jedes entsperren, das nicht selbst ohne Argument aufgerufen wird
// (Methodenwert wie `frei := s.entsperren`, Methodenausdruck). Ausgenommen
// sind nur die beiPanik-Methoden selbst, mit vollem Namen (panikMethoden).
// Die Regel vergleicht Empfaenger und Stelle im Quelltext, keine Wege
// (Grenzen bei entsperrenOhneBeiPanik).
//
// Ein Lock/RLock einer Sperre aus gepruefteSperre steht als eigene
// Anweisung in einer Anweisungsliste, wo die Regel oben es sieht. Steht es
// anders (mit Marke, im Init von if/switch/for, in go), ist es ein Fund
// "Funktion (Lock ausserhalb einer Liste)". Ausgenommen ist nur
// `X.Unlock(); defer X.Lock()` (bzw. RUnlock/RLock) mit demselben X direkt
// hintereinander in derselben Liste: Die Funktion gibt die Sperre fuer
// einen Abschnitt ab und nimmt sie beim Verlassen wieder (sperrtWieder).
// Das gilt nicht im Rumpf einer Schleife derselben Funktion und nicht in
// einer Funktion mit goto: Das defer laeuft erst beim Verlassen der
// Funktion, und der zweite Durchlauf gaebe eine freie Sperre frei.
//
// Geklammerte Aufrufe zaehlen wie ungeklammerte: (cs.mu.Lock)(),
// (cs.mu).Lock() und defer (s.beiPanik)() (aufrufSelektor, ausdruck).
//
// Lock, Unlock, RLock, RUnlock, TryLock und TryRLock jeder Sperre stehen nur
// als Aufruf ohne Argument. Ein Methodenwert (`u := cs.mu.Unlock; defer
// u()`) oder Methodenausdruck (`(*sync.Mutex).Unlock(&cs.mu)`) ist ein Fund
// "Funktion (Methodenwert)": Ueber ihn liefe eine Freigabe an allen Regeln
// oben vorbei (Pruefung von #733, Hinweis 2). Die Regel vergleicht nur den
// Namen: Jeder Selektor mit diesem Namen im Rumpf einer Funktion, auch ein
// Feld oder die Methode eines anderen Typs, ist ein Fund, wenn er nicht
// ohne Argument aufgerufen wird. Auf Paketebene ist es jeder (siehe unten).
//
// Ebenso reichen RLocker, NewCond, Locker und Cond (aus sync) eine Sperre
// unter einem anderen Namen weiter, als sync.Locker, an dem keine Regel oben
// greift. Jeder Selektor mit einem dieser Namen ist ein Fund "Funktion
// (Locker)", auch ein Aufruf und ebenfalls nur am Namen (fuenfte
// Nachpruefung von #735, Hinweis 1): im Rumpf einer Funktion und in ihrer
// Signatur (Typparameter, Parameter, Ergebnisse).
//
// Ausserhalb der Funktionen (Paketebene: type, var, const, auch in einem
// Funktionsliteral dort) sperrt der Kern nichts, und die Regeln oben greifen
// dort nicht. Deshalb ist dort jeder Selektor aus sperrMethoden oder
// lockerNamen und jedes entsperren, beiPanik, beiPanikDag oder
// beiPanikNachspiel ein Fund, aufgerufen oder nicht: "Paketebene (Sperre)"
// oder "Paketebene (Locker)".
// Ein Punkt-Import von sync ist ein Fund "Paketebene (Punkt-Import von
// sync)", auch mit dem Pfad als Rohtext: Mit ihm stuenden NewCond, Locker
// und Cond ohne Selektor da (Pruefung von #737, N1, H1, H2; Nachpruefung,
// H1).
//
// TryLock und TryRLock prueft die Regel bei jeder Sperre, nicht nur bei den
// Sperren oben: Ihre Freigabe haengt an einer Bedingung und geht leicht
// verloren. Erlaubt sind nur die zwei Formen aus tryForm; jeder andere
// Try-Aufruf ist ein Fund "Funktion (Try)".
func TestSperre_ImmerMitDefer(t *testing.T) {
	gefunden := map[string]int{}
	funktionen := map[string]bool{}
	dateien, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, datei := range dateien {
		if strings.HasSuffix(datei, "_test.go") {
			continue
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, datei, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, v := range sperrenOhneDefer(f) {
			gefunden[datei+":"+v]++
		}
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok {
				funktionen[funktionsName(fd)] = true
			}
		}
	}
	for m := range panikMethoden {
		if !funktionen[m] {
			t.Errorf("%s steht in panikMethoden, die Methode gibt es aber nicht -- Liste kuerzen", m)
		}
	}
	var neu, erledigt []string
	for k, n := range gefunden {
		if sperreOhneDefer[k] < n {
			neu = append(neu, k)
		}
	}
	for k, n := range sperreOhneDefer {
		if gefunden[k] < n {
			erledigt = append(erledigt, k)
		}
	}
	sort.Strings(neu)
	sort.Strings(erledigt)
	for _, k := range neu {
		t.Errorf("Sperre ohne defer: %s (%d) -- %s", k, gefunden[k], abhilfe(k))
	}
	for _, k := range erledigt {
		t.Errorf("%s steht noch in sperreOhneDefer, hat aber nur noch %d Stellen -- Liste kuerzen", k, gefunden[k])
	}
}

// abhilfeUnbekannt: der Rat bei einem Zusatz, den abhilfe nicht kennt.
// TestSperre_PruefungErkenntJedeForm prueft, dass kein Fund ihn bekommt.
const abhilfeUnbekannt = "unbekannter Zusatz -- abhilfe ergaenzen"

// abhilfe: was bei einem Fund aus TestSperre_ImmerMitDefer zu tun ist, je
// nach seinem Zusatz (sperrenOhneDefer, paketebene). Ein Fund ohne Zusatz
// (er endet nicht auf ")") ist ein Lock ohne passendes defer. Ein Zusatz
// ohne eigenen Fall bekommt abhilfeUnbekannt (Nachpruefung von #737, H3).
func abhilfe(fund string) string {
	switch {
	case strings.HasSuffix(fund, "(doppelt)"):
		return "neben `defer X.Unlock()` die Sperre nicht noch selbst freigeben"
	case strings.HasSuffix(fund, "(beiPanik)"):
		return "neben `defer X.beiPanik()` nur mit X.entsperren() freigeben, nie direkt und nie in einem weiteren defer"
	case strings.HasSuffix(fund, "(beiPanik ohne Lock)"):
		return "`defer X.beiPanik()` nur als naechste Anweisung nach cs.mu.Lock(), `defer X.beiPanikDag()` nach dag.mu.Lock(), `defer X.beiPanikNachspiel()` nach dag.replayMu.Lock()"
	case strings.HasSuffix(fund, "(entsperren ohne beiPanik)"):
		return "X.entsperren() nur als Aufruf und nur nach einem richtig platzierten `defer X.beiPanik()` mit demselben X"
	case strings.HasSuffix(fund, "(Lock ausserhalb einer Liste)"):
		return "Lock/RLock als eigene Anweisung in einer Anweisungsliste, direkt gefolgt vom defer, das freigibt"
	case strings.HasSuffix(fund, "(Try)"):
		return "TryLock/TryRLock nur in einer der beiden Formen aus tryForm"
	case strings.HasSuffix(fund, "(Methodenwert)"):
		return "Lock, Unlock, RLock, RUnlock, TryLock und TryRLock nur als Aufruf ohne Argument"
	case strings.HasSuffix(fund, "(Locker)"):
		return "die Sperre nicht als sync.Locker weiterreichen (RLocker, NewCond, Locker, Cond)"
	case strings.HasSuffix(fund, "(Sperre)"):
		return "auf Paketebene nichts sperren, freigeben oder als Wert ablegen; das gehoert in eine Funktion"
	case strings.HasSuffix(fund, "(Punkt-Import von sync)"):
		return "sync mit seinem Namen importieren"
	case !strings.HasSuffix(fund, ")"):
		return "mit defer freigeben, oder zustandAendern"
	}
	return abhilfeUnbekannt
}

// sperrenOhneDefer: je Verstoss ein Eintrag mit dem Funktionsnamen, bei
// Bedarf mit Zusatz: Lock/RLock einer Sperre aus gepruefteSperre ohne
// passendes defer (ohne Zusatz), "(doppelt)", "(beiPanik)", "(beiPanik ohne
// Lock)", "(entsperren ohne beiPanik)", "(Lock ausserhalb einer Liste)",
// "(Try)", "(Methodenwert)", "(Locker)". Funktionsliterale zaehlen zu ihrer
// Funktion. Dazu kommen die Funde aus paketebene (Signaturen, Paketebene,
// Punkt-Import).
func sperrenOhneDefer(f *ast.File) []string {
	var aus []string
	for _, d := range f.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || fd.Body == nil {
			continue
		}
		name := funktionsName(fd)
		// Doppelt freigegeben: eine Funktion mit `defer X.Unlock()` darf X
		// nicht auch noch selbst freigeben (ausser in einer eigenen
		// Funktionsliteral) -- das waere ein nicht abfangbarer Fatal-Fehler.
		aus = append(aus, doppelteFreigaben(fd.Body, name)...)
		aus = append(aus, freigabenNebenBeiPanik(fd.Body, name)...)
		tryRichtig := map[*ast.CallExpr]bool{}
		panikRichtig := map[*ast.DeferStmt]bool{}
		lockGesehen := map[*ast.CallExpr]bool{}
		inSchleife, mitGoto := schleifenUndGoto(fd.Body)
		ast.Inspect(fd.Body, func(n ast.Node) bool {
			var liste []ast.Stmt
			switch b := n.(type) {
			case *ast.BlockStmt:
				liste = b.List
			case *ast.CaseClause:
				liste = b.Body
			case *ast.CommClause:
				liste = b.Body
			default:
				return true
			}
			for i, st := range liste {
				if c := tryForm(liste, i); c != nil {
					tryRichtig[c] = true
				}
				if d, ok := st.(*ast.DeferStmt); ok {
					if i > 0 && !inSchleife[n] && !mitGoto && sperrtWieder(liste[i-1], d.Call) {
						lockGesehen[d.Call] = true // `X.Unlock(); defer X.Lock()`
					}
					if panikDeferNachLock(liste, i, d) {
						panikRichtig[d] = true
					}
				}
				mu, art := sperrAufruf(st)
				if mu == "" {
					continue
				}
				lockGesehen[st.(*ast.ExprStmt).X.(*ast.CallExpr)] = true
				if i+1 < len(liste) && freigabeImDefer(liste[i+1], mu, art) {
					continue
				}
				aus = append(aus, name)
			}
			return true
		})
		// Erst wenn alle Formen gesammelt sind: jeder uebrige Try-Aufruf,
		// jedes uebrige Lock einer gepruefteSperre und jedes uebrige
		// beiPanik-defer ist ein Fund, auch in einem Funktionsliteral, in
		// einem anderen defer oder mit Marke. Ebenso jede Sperrmethode, die
		// nicht ohne Argument aufgerufen wird (der Aufruf kommt vor seinem
		// Selektor an die Reihe), und jeder Selektor aus lockerNamen.
		gerufen := map[*ast.SelectorExpr]bool{}
		ast.Inspect(fd.Body, func(n ast.Node) bool {
			switch k := n.(type) {
			case *ast.SelectorExpr:
				if sperrMethoden[k.Sel.Name] && !gerufen[k] {
					aus = append(aus, name+" (Methodenwert)")
				}
				if lockerNamen[k.Sel.Name] {
					aus = append(aus, name+" (Locker)")
				}
			case *ast.CallExpr:
				if sel, ok := aufrufSelektor(k.Fun); ok && sperrMethoden[sel.Sel.Name] {
					gerufen[sel] = true
					if len(k.Args) != 0 {
						aus = append(aus, name+" (Methodenwert)")
					}
				}
				if mu, _ := trySperre(k); mu != "" && !tryRichtig[k] {
					aus = append(aus, name+" (Try)")
				}
				if istSperrAufruf(k) && !lockGesehen[k] {
					aus = append(aus, name+" (Lock ausserhalb einer Liste)")
				}
			case *ast.DeferStmt:
				if istEinPanikDefer(k) && !panikRichtig[k] {
					aus = append(aus, name+" (beiPanik ohne Lock)")
				}
			}
			return true
		})
		if !panikMethoden[name] {
			aus = append(aus, entsperrenOhneBeiPanik(fd.Body, name, panikRichtig)...)
		}
	}
	return append(aus, paketebene(f)...)
}

// paketebene: Funde ausserhalb der Funktionsruempfe. In der Signatur einer
// Funktion (Typparameter, Parameter, Ergebnisse) ist jeder Selektor aus
// lockerNamen ein Fund "Funktion (Locker)". In einer Deklaration auf
// Paketebene (type, var, const, auch in einem Funktionsliteral dort) ist
// jeder Selektor aus lockerNamen ein Fund "Paketebene (Locker)", jeder aus
// sperrMethoden und jedes entsperren, beiPanik, beiPanikDag oder
// beiPanikNachspiel ein Fund "Paketebene (Sperre)", aufgerufen oder nicht.
// Ein Punkt-Import von sync ist ein Fund "Paketebene (Punkt-Import von
// sync)"; verglichen wird der entpackte Pfad, auch als Rohtext, und ein
// Pfad, der sich nicht entpacken laesst, ist ebenfalls ein Fund. Den
// Empfaenger liest die Regel nicht: Er nennt nur einen Typ dieses Pakets,
// nie einen aus sync.
func paketebene(f *ast.File) []string {
	var aus []string
	for _, imp := range f.Imports {
		if imp.Name == nil || imp.Name.Name != "." {
			continue
		}
		if pfad, err := strconv.Unquote(imp.Path.Value); err != nil || pfad == "sync" {
			aus = append(aus, "Paketebene (Punkt-Import von sync)")
		}
	}
	for _, d := range f.Decls {
		switch x := d.(type) {
		case *ast.FuncDecl:
			name := funktionsName(x)
			ast.Inspect(x.Type, func(n ast.Node) bool {
				if sel, ok := n.(*ast.SelectorExpr); ok && lockerNamen[sel.Sel.Name] {
					aus = append(aus, name+" (Locker)")
				}
				return true
			})
		case *ast.GenDecl:
			ast.Inspect(x, func(n ast.Node) bool {
				sel, ok := n.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				name := sel.Sel.Name
				if lockerNamen[name] {
					aus = append(aus, "Paketebene (Locker)")
				}
				if _, panik := panikFreigaben[name]; sperrMethoden[name] || panik || name == "entsperren" {
					aus = append(aus, "Paketebene (Sperre)")
				}
				return true
			})
		}
	}
	return aus
}

// sperrMethoden: die Methoden einer Sperre, die nur als Aufruf ohne
// Argument stehen duerfen, nie als Methodenwert. Die Regel vergleicht nur den
// Namen: Jeder Selektor mit diesem Namen im Rumpf einer Funktion, auch ein
// Feld oder die Methode eines anderen Typs, ist ein Fund, wenn er nicht
// ohne Argument aufgerufen wird; auf Paketebene jeder (paketebene).
var sperrMethoden = map[string]bool{
	"Lock": true, "Unlock": true, "RLock": true, "RUnlock": true, "TryLock": true, "TryRLock": true,
}

// lockerNamen: Namen aus sync, ueber die eine Sperre als sync.Locker unter
// einem anderen Namen weiterginge (RLocker, NewCond, Locker, Cond). Jeder
// Selektor mit einem dieser Namen ist ein Fund, auch ein Aufruf: im Rumpf
// und in der Signatur einer Funktion und auf Paketebene (paketebene). Die
// Regel vergleicht nur den Namen.
var lockerNamen = map[string]bool{
	"RLocker": true, "NewCond": true, "Locker": true, "Cond": true,
}

// funktionsName: "Typ.Methode" bei einer Methode mit Zeiger-Empfaenger,
// sonst der Name der Funktion.
func funktionsName(fd *ast.FuncDecl) string {
	name := fd.Name.Name
	if fd.Recv != nil && len(fd.Recv.List) == 1 {
		if s, ok := fd.Recv.List[0].Type.(*ast.StarExpr); ok {
			if id, ok := s.X.(*ast.Ident); ok {
				name = id.Name + "." + name
			}
		}
	}
	return name
}

// panikMethoden: die Methoden, die eine Sperre bei einer Panik freigeben und
// dazu selbst entsperren aufrufen. Nur sie nimmt die entsperren-Regel aus,
// mit vollem Namen (funktionsName): Eine andere Funktion oder Methode
// gleichen Namens ist keine (Dritte Nachpruefung von #735, Hinweis 1).
// TestSperre_ImmerMitDefer prueft, dass es jede gibt.
var panikMethoden = map[string]bool{
	"atomicAbschluss.beiPanik":          true,
	"neustartSperre.beiPanik":           true,
	"dagSperre.beiPanikDag":             true,
	"nachspielSperre.beiPanikNachspiel": true,
}

// sperrtWieder: vorher ist die Anweisung X.Unlock() (bzw. X.RUnlock()),
// wieder der Aufruf X.Lock() (bzw. X.RLock()) mit demselben X, beide ohne
// Argument, auch geklammert. Gibt ausdruck X nicht ganz wieder ("?"), passt
// es nie: x[0].mu und x[1].mu saehen gleich aus. Nur in dieser Form darf ein
// defer eine Sperre nehmen (Dritte Nachpruefung von #735, niedrig 1), und
// nur ausserhalb von Schleifen in einer Funktion ohne goto -- das prueft der
// Aufrufer mit schleifenUndGoto (Vierte Nachpruefung von #735, niedrig 1).
func sperrtWieder(vorher ast.Stmt, wieder *ast.CallExpr) bool {
	e, ok := vorher.(*ast.ExprStmt)
	if !ok {
		return false
	}
	frei, ok := e.X.(*ast.CallExpr)
	if !ok || len(frei.Args) != 0 || len(wieder.Args) != 0 {
		return false
	}
	f, ok1 := aufrufSelektor(frei.Fun)
	w, ok2 := aufrufSelektor(wieder.Fun)
	if !ok1 || !ok2 {
		return false
	}
	if mu := ausdruck(f.X); mu != ausdruck(w.X) || strings.Contains(mu, "?") {
		return false
	}
	return (f.Sel.Name == "Unlock" && w.Sel.Name == "Lock") || (f.Sel.Name == "RUnlock" && w.Sel.Name == "RLock")
}

// schleifenUndGoto: inSchleife enthaelt jeden Knoten im Rumpf einer for- oder
// range-Schleife des Rumpfs, ohne den Inhalt von Funktionsliteralen in der
// Schleife (deren defer laeuft am Ende des Literals, also je Durchlauf).
// mitGoto: der Rumpf, Funktionsliterale eingeschlossen, enthaelt ein goto;
// ein goto zurueck bildet auch eine Schleife.
func schleifenUndGoto(rumpf *ast.BlockStmt) (inSchleife map[ast.Node]bool, mitGoto bool) {
	inSchleife = map[ast.Node]bool{}
	ast.Inspect(rumpf, func(n ast.Node) bool {
		var schleife *ast.BlockStmt
		switch s := n.(type) {
		case *ast.BranchStmt:
			if s.Tok == token.GOTO {
				mitGoto = true
			}
			return true
		case *ast.ForStmt:
			schleife = s.Body
		case *ast.RangeStmt:
			schleife = s.Body
		default:
			return true
		}
		ast.Inspect(schleife, func(m ast.Node) bool {
			if _, ok := m.(*ast.FuncLit); ok {
				return false
			}
			inSchleife[m] = true
			return true
		})
		return true
	})
	return inSchleife, mitGoto
}

// istSperrAufruf: c ist X.Lock() oder X.RLock() (auch geklammert) auf einer
// Sperre aus gepruefteSperre.
func istSperrAufruf(c *ast.CallExpr) bool {
	sel, ok := aufrufSelektor(c.Fun)
	return ok && len(c.Args) == 0 && (sel.Sel.Name == "Lock" || sel.Sel.Name == "RLock") && gepruefteSperre(ausdruck(sel.X))
}

// entsperrenOhneBeiPanik: je Aufruf X.entsperren() ein Eintrag "name
// (entsperren ohne beiPanik)", wenn vor ihm (im Quelltext) kein richtig
// platziertes `defer X.beiPanik()` (panikRichtig) mit demselben X steht, in
// derselben Funktion oder einer, die sie umgibt (etwa ein fail-Abschluss in
// einem Funktionsliteral). entsperren gibt die Sperre frei; ohne das
// beiPanik-defer prueft die Wache diese Freigabe sonst nirgends (Zweite
// Nachpruefung von #735, Hinweis 1: neben `defer cs.mu.Unlock()` gaebe es
// die Sperre doppelt frei).
//
// Grenzen (Dritte Nachpruefung von #735, Hinweis 2): Die Regel vergleicht
// nur den Empfaenger (ausdruck) und die Stelle im Quelltext, keine Wege und
// keine Bindungen. Ein doppeltes entsperren, ein entsperren in einem
// anderen Zweig als das Lock und ein gleichnamiger, anders gebundener
// Empfaenger (etwa ein Parameter eines Funktionsliterals) fallen ihr nicht
// auf. Einen Empfaenger, den ausdruck nicht ganz wiedergibt ("?", etwa
// x[0]), ordnet sie nie zu: entsperren darauf ist immer ein Fund. Ebenso
// jedes entsperren, das nicht selbst ohne Argument aufgerufen wird: einen
// Methodenwert (`frei := s.entsperren; frei()`) oder einen Aufruf mit
// Argument koennte sie keinem beiPanik zuordnen (Vierte Nachpruefung von
// #735, Hinweis 1). Ein Methodenausdruck wie
// `(*neustartSperre).entsperren(s)` faellt schon ueber "?" auf.
func entsperrenOhneBeiPanik(rumpf *ast.BlockStmt, name string, panikRichtig map[*ast.DeferStmt]bool) []string {
	var aus []string
	aufgerufen := map[*ast.SelectorExpr]bool{}
	var gehe func(n ast.Node, umgebend map[string]token.Pos)
	gehe = func(n ast.Node, umgebend map[string]token.Pos) {
		eigene := map[string]token.Pos{}
		for k, v := range umgebend {
			eigene[k] = v
		}
		ast.Inspect(n, func(m ast.Node) bool {
			if _, ok := m.(*ast.FuncLit); ok && m != n {
				return false
			}
			if d, ok := m.(*ast.DeferStmt); ok && panikRichtig[d] {
				sel, _ := aufrufSelektor(d.Call.Fun)
				if x := ausdruck(sel.X); eigene[x] == token.NoPos || d.Pos() < eigene[x] {
					eigene[x] = d.Pos()
				}
			}
			return true
		})
		ast.Inspect(n, func(m ast.Node) bool {
			switch k := m.(type) {
			case *ast.FuncLit:
				if m != n {
					gehe(k, eigene)
					return false
				}
			case *ast.CallExpr:
				sel, ok := aufrufSelektor(k.Fun)
				if !ok || sel.Sel.Name != "entsperren" {
					return true
				}
				aufgerufen[sel] = true
				if x := ausdruck(sel.X); len(k.Args) != 0 || strings.Contains(x, "?") || eigene[x] == token.NoPos || eigene[x] > k.Pos() {
					aus = append(aus, name+" (entsperren ohne beiPanik)")
				}
			case *ast.SelectorExpr:
				// Der Aufruf oben kommt vor seinem Selektor an die Reihe.
				if k.Sel.Name == "entsperren" && !aufgerufen[k] {
					aus = append(aus, name+" (entsperren ohne beiPanik)")
				}
			}
			return true
		})
	}
	gehe(rumpf, map[string]token.Pos{})
	return aus
}

// trySperre: Sperre und Art ("Lock"/"RLock") eines Aufrufs X.TryLock() oder
// X.TryRLock(), sonst "". Anders als sperrAufruf gilt das fuer jede Sperre.
func trySperre(e ast.Expr) (string, string) {
	c, ok := e.(*ast.CallExpr)
	if !ok || len(c.Args) != 0 {
		return "", ""
	}
	sel, ok := aufrufSelektor(c.Fun)
	if !ok {
		return "", ""
	}
	switch sel.Sel.Name {
	case "TryLock":
		return ausdruck(sel.X), "Lock"
	case "TryRLock":
		return ausdruck(sel.X), "RLock"
	}
	return "", ""
}

// tryForm: der Try-Aufruf, wenn liste[i] eine der zwei erlaubten Formen ist,
// sonst nil. Beide ohne Init und ohne else, damit die Freigabe auf einen Blick
// zu sehen ist:
//
//	if !X.TryLock() {
//		...
//		return            // oder panic(...) als letzte Anweisung
//	}
//	defer X.Unlock()      // direkt danach, wie bei Lock
//
//	if X.TryLock() {
//		defer X.Unlock()  // als erste Anweisung
//		...
//	}
//
// Die Sperre muss ein Name sein (kein Index wie s[i].mu). Sonst laesst sich
// nicht pruefen, dass das defer dieselbe Sperre freigibt.
func tryForm(liste []ast.Stmt, i int) *ast.CallExpr {
	wenn, ok := liste[i].(*ast.IfStmt)
	if !ok || wenn.Init != nil || wenn.Else != nil {
		return nil
	}
	bed, nicht := wenn.Cond, false
	if u, ok := bed.(*ast.UnaryExpr); ok && u.Op == token.NOT {
		bed, nicht = u.X, true
	}
	mu, art := trySperre(bed)
	if mu == "" || strings.Contains(mu, "?") {
		return nil
	}
	if nicht {
		if !endetMitRueckkehr(wenn.Body) || i+1 >= len(liste) || !freigabeImDefer(liste[i+1], mu, art) {
			return nil
		}
	} else if len(wenn.Body.List) == 0 || !freigabeImDefer(wenn.Body.List[0], mu, art) {
		return nil
	}
	return bed.(*ast.CallExpr)
}

// endetMitRueckkehr: Die letzte Anweisung des Blocks ist return oder
// panic(...). Sonst liefe der Code nach einem gescheiterten Try weiter, und
// das defer gaebe eine Sperre frei, die er nie bekommen hat.
func endetMitRueckkehr(b *ast.BlockStmt) bool {
	if len(b.List) == 0 {
		return false
	}
	switch s := b.List[len(b.List)-1].(type) {
	case *ast.ReturnStmt:
		return true
	case *ast.ExprStmt:
		c, ok := s.X.(*ast.CallExpr)
		if !ok {
			return false
		}
		id, ok := c.Fun.(*ast.Ident)
		return ok && id.Name == "panic"
	}
	return false
}

// doppelteFreigaben: je Sperre mit defer-Freigabe im Rumpf (ohne
// Funktionsliterale) ein Eintrag "name (doppelt)", wenn sie dort auch direkt
// freigegeben wird.
func doppelteFreigaben(rumpf *ast.BlockStmt, name string) []string {
	perDefer := map[string]bool{}
	direkt := map[string]int{}
	var gehe func(n ast.Node, imDefer bool)
	gehe = func(n ast.Node, imDefer bool) {
		ast.Inspect(n, func(m ast.Node) bool {
			switch k := m.(type) {
			case *ast.FuncLit:
				if !imDefer {
					return false
				}
			case *ast.DeferStmt:
				gehe(k.Call, true)
				return false
			case *ast.CallExpr:
				if sel, ok := aufrufSelektor(k.Fun); ok && (sel.Sel.Name == "Unlock" || sel.Sel.Name == "RUnlock") {
					mu := ausdruck(sel.X)
					if gepruefteSperre(mu) {
						if imDefer {
							perDefer[mu+"."+sel.Sel.Name] = true
						} else {
							direkt[mu+"."+sel.Sel.Name]++
						}
					}
				}
			}
			return true
		})
	}
	gehe(rumpf, false)
	var aus []string
	for k := range perDefer {
		if direkt[k] > 0 {
			aus = append(aus, name+" (doppelt)")
		}
	}
	return aus
}

// panikFreigaben: Methode, die als defer direkt nach dem Lock stehen darf,
// und die Sperre, die sie bei einer Panik freigibt -- beiPanik
// (atomicAbschluss, neustartSperre) fuer cs.mu, beiPanikDag (dagSperre) fuer
// dag.mu, beiPanikNachspiel (nachspielSperre) fuer replayMu.
var panikFreigaben = map[string]string{"beiPanik": "cs.mu", "beiPanikDag": "dag.mu", "beiPanikNachspiel": "replayMu"}

// freigabenNebenBeiPanik: Hat der Rumpf ein `defer X.beiPanik()` (bzw.
// beiPanikDag, beiPanikNachspiel), geben die regulaeren Wege die Sperre mit
// X.entsperren() frei, das die Freigabe vermerkt. Je Verstoss ein Eintrag
// "name (beiPanik)":
//   - eine direkte Freigabe (Pruefung von #727, niedrig 1). Sie vermerkt
//     nichts: beiPanik hielte die Sperre fuer noch gehalten, startete den
//     Knoten nach jedem erfolgreichen Durchlauf neu bzw. gaebe sie ein
//     zweites Mal frei. Gezaehlt wird auch in Funktionsliteralen (etwa einem
//     fail-Abschluss), nicht in einem defer: Eine eigene Sperre mit eigenem
//     defer (etwa der Weg ohne Datenbank in runAtomicWithOutbox) bleibt
//     erlaubt.
//   - ein defer, das die Sperre freigibt und in derselben Funktion auf
//     einem Weg mit dem beiPanik-defer liegt (deferNebenBeiPanik). Es gaebe
//     die Sperre auf jedem regulaeren Weg ein zweites Mal frei.
//
// Die Regel ist bewusst grob: Auch eine neue Sperre mit eigenem
// `defer X.Unlock()` nach X.entsperren() zaehlt, obwohl sie richtig waere
// (Pruefung von #733, Hinweis 1). Dafuer eine zweite Sperre mit eigenem
// beiPanik nehmen, wie die zwei dagSperre in AddPeerBlock.
func freigabenNebenBeiPanik(rumpf *ast.BlockStmt, name string) []string {
	var aus []string
	for methode, mu := range panikFreigaben {
		hatBeiPanik := false
		ast.Inspect(rumpf, func(n ast.Node) bool {
			if d, ok := n.(*ast.DeferStmt); ok && istPanikDefer(d, methode) {
				hatBeiPanik = true
			}
			return !hatBeiPanik
		})
		if !hatBeiPanik {
			continue
		}
		ast.Inspect(rumpf, func(n ast.Node) bool {
			switch k := n.(type) {
			case *ast.DeferStmt:
				return false
			case *ast.CallExpr:
				if gibtFrei(k, mu) {
					aus = append(aus, name+" (beiPanik)")
				}
			}
			return true
		})
		for i := deferNebenBeiPanik(rumpf, methode, mu); i > 0; i-- {
			aus = append(aus, name+" (beiPanik)")
		}
	}
	return aus
}

// deferNebenBeiPanik: Zahl der defers, die mu freigeben und in derselben
// Funktion auf einem Weg mit `defer X.methode()` liegen. Jede
// Funktionsliteral ist eine eigene Funktion mit eigenen defers.
//   - Steht das defer nach dem ersten beiPanik-defer, zaehlt es immer
//     (Pruefung von #730, niedrig 1). Es liefe zuerst (LIFO), mit derselben
//     Wirkung wie eine direkte Freigabe.
//   - Steht es davor, zaehlt es ebenso (Pruefung von #733, niedrig 1), es
//     sei denn, jeder Weg durch dieses defer verlaesst die Funktion, bevor
//     ein beiPanik-defer angemeldet wird (wegEndetVorher). So bleibt der
//     Weg ohne Datenbank in runAtomicWithOutbox erlaubt.
func deferNebenBeiPanik(rumpf *ast.BlockStmt, methode, mu string) int {
	type eintrag struct {
		pfad []ast.Node // von rumpf bis zum defer
		frei bool       // gibt mu frei; sonst das beiPanik-defer
	}
	var defers []eintrag
	var eigene []*ast.BlockStmt
	var stapel []ast.Node
	hatGoto := false
	ast.Inspect(rumpf, func(m ast.Node) bool {
		if m == nil {
			stapel = stapel[:len(stapel)-1]
			return true
		}
		switch k := m.(type) {
		case *ast.FuncLit:
			eigene = append(eigene, k.Body)
			return false
		case *ast.BranchStmt:
			hatGoto = hatGoto || k.Tok == token.GOTO
		case *ast.DeferStmt:
			pfad := append(append([]ast.Node(nil), stapel...), k)
			if istPanikDefer(k, methode) {
				defers = append(defers, eintrag{pfad: pfad})
				return false
			}
			frei := false
			ast.Inspect(k.Call, func(x ast.Node) bool {
				if c, ok := x.(*ast.CallExpr); ok && gibtFrei(c, mu) {
					frei = true
				}
				return true
			})
			ast.Inspect(k.Call, func(x ast.Node) bool {
				if f, ok := x.(*ast.FuncLit); ok {
					eigene = append(eigene, f.Body)
					return false
				}
				return true
			})
			if frei {
				defers = append(defers, eintrag{pfad: pfad, frei: true})
			}
			return false
		}
		stapel = append(stapel, m)
		return true
	})
	n := 0
	gesehen := false // ast.Inspect geht in Quelltextfolge
	for _, e := range defers {
		switch {
		case !e.frei:
			gesehen = true
		case gesehen || hatGoto || !wegEndetVorher(e.pfad, methode):
			n++
		}
	}
	if !gesehen {
		n = 0 // kein beiPanik-defer in dieser Funktion
	}
	for _, b := range eigene {
		n += deferNebenBeiPanik(b, methode, mu)
	}
	return n
}

// wegEndetVorher: pfad (von der Funktion bis zu einem defer, das vor jedem
// beiPanik-defer steht) liegt in einem Block, der mit return oder panic
// endet, kein `defer X.methode()` und kein break, continue, goto oder
// fallthrough enthaelt und in keiner Schleife steht. Wer diesen Block
// betritt, verlaesst die Funktion also, ohne beiPanik anzumelden. Goto
// prueft der Aufrufer fuer die ganze Funktion.
func wegEndetVorher(pfad []ast.Node, methode string) bool {
	for _, n := range pfad {
		switch b := n.(type) {
		case *ast.ForStmt, *ast.RangeStmt:
			return false
		case *ast.BlockStmt:
			if blockEndetOhneBeiPanik(b, b.List, methode) {
				return true
			}
		case *ast.CaseClause:
			if blockEndetOhneBeiPanik(b, b.Body, methode) {
				return true
			}
		case *ast.CommClause:
			if blockEndetOhneBeiPanik(b, b.Body, methode) {
				return true
			}
		}
	}
	return false
}

func blockEndetOhneBeiPanik(block ast.Node, liste []ast.Stmt, methode string) bool {
	if !endetMitRueckkehr(&ast.BlockStmt{List: liste}) {
		return false
	}
	sauber := true
	ast.Inspect(block, func(m ast.Node) bool {
		switch k := m.(type) {
		case *ast.FuncLit:
			return false
		case *ast.BranchStmt:
			sauber = false
		case *ast.DeferStmt:
			if istPanikDefer(k, methode) {
				sauber = false
			}
		}
		return sauber
	})
	return sauber
}

// panikDeferNachLock: true, wenn d = liste[i] ein `defer X.methode()` aus
// panikFreigaben ist und direkt nach einem Lock/RLock einer gepruefteSperre
// steht. Jedes andere beiPanik-defer meldet sperrenOhneDefer als "(beiPanik
// ohne Lock)": Die Funktion haelt die Sperre dort womoeglich gar nicht, oder
// ein anderes defer gibt sie frei (Pruefung von #735, Hinweis 1: Sperre
// aussen mit `defer cs.mu.Unlock()`, beiPanik in einem Funktionsliteral;
// Nachpruefung, niedrig 1: dort hinter dem Lock einer fremden Sperre). Ob
// Sperre und Art zur Methode passen, prueft freigabeImDefer fuer das Lock
// davor.
func panikDeferNachLock(liste []ast.Stmt, i int, d *ast.DeferStmt) bool {
	if !istEinPanikDefer(d) || i == 0 {
		return false
	}
	mu, _ := sperrAufruf(liste[i-1])
	return mu != ""
}

// istEinPanikDefer: d ist `defer X.methode()` mit einer Methode aus
// panikFreigaben.
func istEinPanikDefer(d *ast.DeferStmt) bool {
	for methode := range panikFreigaben {
		if istPanikDefer(d, methode) {
			return true
		}
	}
	return false
}

// istPanikDefer: d ist `defer X.methode()`, auch geklammert.
func istPanikDefer(d *ast.DeferStmt, methode string) bool {
	sel, ok := aufrufSelektor(d.Call.Fun)
	return ok && sel.Sel.Name == methode
}

// aufrufSelektor: der Selektor X.methode der aufgerufenen Funktion, auch
// geklammert wie in (X.methode)(). Sonst false, etwa bei einem Methodenwert
// in einer Variablen.
func aufrufSelektor(fun ast.Expr) (*ast.SelectorExpr, bool) {
	sel, ok := ast.Unparen(fun).(*ast.SelectorExpr)
	return sel, ok
}

// gibtFrei: c ist X.Unlock() auf mu (Endung des Ausdrucks).
func gibtFrei(c *ast.CallExpr, mu string) bool {
	sel, ok := aufrufSelektor(c.Fun)
	return ok && sel.Sel.Name == "Unlock" && strings.HasSuffix(ausdruck(sel.X), mu)
}

// sperrAufruf: Ist st die Anweisung X.Lock() oder X.RLock() ohne Argument
// (auch geklammert) auf einer Sperre aus gepruefteSperre, die Sperre
// (ausdruck, etwa "cs.mu" oder "cs.penaltyMu") und "Lock" bzw. "RLock";
// sonst "".
func sperrAufruf(st ast.Stmt) (string, string) {
	e, ok := st.(*ast.ExprStmt)
	if !ok {
		return "", ""
	}
	c, ok := e.X.(*ast.CallExpr)
	if !ok || len(c.Args) != 0 {
		return "", ""
	}
	sel, ok := aufrufSelektor(c.Fun)
	if !ok || (sel.Sel.Name != "Lock" && sel.Sel.Name != "RLock") {
		return "", ""
	}
	mu := ausdruck(sel.X)
	if !gepruefteSperre(mu) {
		return "", ""
	}
	return mu, sel.Sel.Name
}

// gepruefteSperre: die Sperren, die die Regel abdeckt -- cs.mu, dag.mu (auch
// als d.mu), x.state.mu, die Buchfuehrung (w.mu; das Zuruecksetzen nach einer
// Panik wartet auf sie), offeneVorbehalteMu, cs.penaltyMu (AddPeerBlock
// nimmt sie beim Pruefen unter dag.mu, ueber IsValidatorSuspended),
// replayedMu (replayedBlocks, replayFailures; das Nachspielen und die
// Annahme fremder Bloecke nehmen sie) und replayMu (die Annahme fremder
// Bloecke haelt sie vom Nachspielen bis nach dem Einhaengen, die Reparatur
// nach dem Start je Block, ProduceBlock bis zu seinem Ende).
func gepruefteSperre(mu string) bool {
	for _, endung := range []string{"cs.mu", "dag.mu", "state.mu", "cs.penaltyMu", "replayedMu", "replayMu"} {
		if strings.HasSuffix(mu, endung) {
			return true
		}
	}
	return mu == "d.mu" || mu == "w.mu" || mu == "offeneVorbehalteMu"
}

func freigabeImDefer(st ast.Stmt, mu, art string) bool {
	d, ok := st.(*ast.DeferStmt)
	if !ok {
		return false
	}
	// atomicAbschluss.beiPanik und neustartSperre.beiPanik (cs.mu),
	// dagSperre.beiPanikDag (dag.mu) und nachspielSperre.beiPanikNachspiel
	// (replayMu) geben die Sperre bei einer Panik frei; die regulaeren Wege
	// entsperren selbst und markieren das.
	if sel, ok := aufrufSelektor(d.Call.Fun); ok && art == "Lock" {
		if gesperrt, ok := panikFreigaben[sel.Sel.Name]; ok && strings.HasSuffix(mu, gesperrt) {
			return true
		}
	}
	frei := "Unlock"
	if art == "RLock" {
		frei = "RUnlock"
	}
	treffer := false
	ast.Inspect(d.Call, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok && sel.Sel.Name == frei && ausdruck(sel.X) == mu {
			treffer = true
		}
		return !treffer
	})
	return treffer
}

func ausdruck(e ast.Expr) string {
	switch k := e.(type) {
	case *ast.Ident:
		return k.Name
	case *ast.SelectorExpr:
		return ausdruck(k.X) + "." + k.Sel.Name
	case *ast.ParenExpr:
		return ausdruck(k.X)
	}
	return "?"
}

// sperreOhneDefer: Datei:Funktion -> Zahl der Stellen, die die Regel noch
// nicht erfuellen. Nur kuerzer werden lassen. Es steht hier nur noch
// TryLockAddrs: Es nimmt mehrere Sperren nacheinander, gibt bei einem
// Fehlschlag die schon genommenen selbst frei und reicht sonst eine
// Freigabefunktion an den Aufrufer.
var sperreOhneDefer = map[string]int{
	"sharded_accounts.go:shardedAccounts.TryLockAddrs (Try)": 1,
}

func TestSperre_PruefungErkenntJedeForm(t *testing.T) {
	verboten := []string{
		`cs.mu.Lock(); arbeit(); cs.mu.Unlock()`,
		`dag.mu.RLock(); x := dag.blocks[h]; dag.mu.RUnlock(); _ = x`,
		`d.state.mu.Lock(); arbeit(); d.state.mu.Unlock()`,
		`cs.mu.Lock(); defer cs.mu.RUnlock()`,      // falsche Freigabe
		`cs.mu.RLock(); defer anders.mu.RUnlock()`, // andere Sperre
		`if a { cs.mu.Lock(); arbeit(); cs.mu.Unlock() }`,
		`d.mu.Lock(); d.computeGHOSTDAGState(b); d.mu.Unlock()`,
		`w.mu.Lock(); arbeit(); w.mu.Unlock()`,
		`offeneVorbehalteMu.Lock(); arbeit(); offeneVorbehalteMu.Unlock()`,
		`cs.penaltyMu.Lock(); cs.loadPenaltyCacheLocked(); cs.penaltyMu.Unlock()`,
		`cs.penaltyMu.RLock(); p := cs.penaltyCache[k]; cs.penaltyMu.RUnlock(); _ = p`,
		`cs.mu.Lock(); defer cs.mu.Unlock(); if a { cs.mu.Unlock() }`, // doppelt
		`dag.mu.Lock(); defer ab.beiPanik()`,                          // beiPanik nur fuer cs.mu
		`cs.mu.Lock(); defer ab.beiPanikDag()`,                        // beiPanikDag nur fuer dag.mu
		`dag.mu.RLock(); defer ab.beiPanikDag()`,                      // nur fuer Lock
		// Neben defer X.beiPanik() gibt nur X.entsperren() frei (Pruefung von #727)
		`cs.mu.Lock(); defer s.beiPanik(); arbeit(); cs.mu.Unlock()`,
		`cs.mu.Lock(); defer s.beiPanik(); fail := func() { cs.mu.Unlock() }; fail()`,
		`dag.mu.Lock(); defer s.beiPanikDag(); arbeit(); dag.mu.Unlock()`,
		`dag.mu.Lock(); defer s.beiPanikDag(); s.entsperren(); go func() { dag.mu.Unlock() }()`,
		// ... auch nicht in einem spaeteren defer (Pruefung von #730)
		`cs.mu.Lock(); defer s.beiPanik(); defer cs.mu.Unlock()`,
		`cs.mu.Lock(); defer s.beiPanik(); defer func() { cs.mu.Unlock() }()`,
		`cs.mu.Lock(); defer s.beiPanik(); if a { defer cs.mu.Unlock() }`,
		`dag.mu.Lock(); defer s.beiPanikDag(); defer dag.mu.Unlock()`,
		`func() { cs.mu.Lock(); defer s.beiPanik(); defer cs.mu.Unlock() }()`,
		// ... und nicht in einem defer davor auf demselben Weg (Pruefung von #733)
		`cs.mu.Lock(); defer cs.mu.Unlock(); defer s.beiPanik(); s.entsperren()`,
		`dag.mu.Lock(); defer dag.mu.Unlock(); defer s.beiPanikDag(); s.entsperren()`,
		`cs.mu.Lock(); defer func() { cs.mu.Unlock() }(); defer s.beiPanik(); s.entsperren()`,
		`if a { defer cs.mu.Unlock() }; cs.mu.Lock(); defer s.beiPanik(); s.entsperren()`,
		`if a { cs.mu.Lock(); defer cs.mu.Unlock(); if b { return } }; cs.mu.Lock(); defer s.beiPanik(); s.entsperren()`,
		`switch { case a: cs.mu.Lock(); defer cs.mu.Unlock(); if b { break }; return }; cs.mu.Lock(); defer s.beiPanik(); s.entsperren()`,
		`for { if a { cs.mu.Lock(); defer cs.mu.Unlock(); return }; cs.mu.Lock(); defer s.beiPanik(); s.entsperren() }`,
		`if a { cs.mu.Lock(); defer cs.mu.Unlock(); defer s.beiPanik(); return }`,
		`L: if a { cs.mu.Lock(); defer cs.mu.Unlock(); return }; cs.mu.Lock(); defer s.beiPanik(); s.entsperren(); goto L`,
		`func() { cs.mu.Lock(); defer cs.mu.Unlock(); defer s.beiPanik(); s.entsperren() }()`,
		// Wegverfolgung: ein Block mit return VOR dem defer macht es nicht
		// sauber (Pruefung von #735, niedrig 1)
		`if a { return }; cs.mu.Lock(); defer cs.mu.Unlock(); defer s.beiPanik(); s.entsperren()`,
		`if a { return }; defer cs.mu.Unlock(); cs.mu.Lock(); defer s.beiPanik(); s.entsperren()`,
		`switch { case a: return }; defer dag.mu.Unlock(); dag.mu.Lock(); defer s.beiPanikDag(); s.entsperren()`,
		// beiPanik nur direkt nach dem Lock seiner Sperre (Pruefung von #735, Hinweis 1)
		`cs.mu.Lock(); defer cs.mu.Unlock(); func() { defer s.beiPanik(); s.entsperren() }()`,
		`dag.mu.Lock(); defer dag.mu.Unlock(); func() { defer s.beiPanikDag(); s.entsperren() }()`,
		`defer s.beiPanik(); arbeit()`,
		`cs.mu.Lock(); defer cs.mu.Unlock(); func() { arbeit(); defer s.beiPanik(); s.entsperren() }()`,
		`cs.mu.Lock(); arbeit(); defer s.beiPanik(); s.entsperren()`,
		// ... auch nicht hinter dem Lock einer fremden Sperre, mit Marke oder
		// geklammert (Nachpruefung von #735, niedrig 1 und Hinweis 1)
		`cs.mu.Lock(); defer cs.mu.Unlock(); func() { andere.mu.Lock(); defer s.beiPanik(); s.entsperren() }()`,
		`dag.mu.Lock(); defer dag.mu.Unlock(); func() { andere.mu.Lock(); defer s.beiPanikDag(); s.entsperren() }()`,
		`cs.mu.Lock(); defer cs.mu.Unlock(); func() { L: defer s.beiPanik(); s.entsperren(); goto L }()`,
		`cs.mu.Lock(); defer cs.mu.Unlock(); func() { defer (s.beiPanik)(); s.entsperren() }()`,
		`cs.mu.Lock(); defer cs.mu.Unlock(); defer func() { defer s.beiPanik() }()`,
		// geklammerte Aufrufe zaehlen wie ungeklammerte
		`(cs.mu.Lock)(); arbeit(); cs.mu.Unlock()`,
		`(cs.mu).Lock(); arbeit(); cs.mu.Unlock()`,
		`cs.mu.Lock(); defer cs.mu.Unlock(); if a { (cs.mu.Unlock)() }`, // doppelt
		`cs.mu.Lock(); defer s.beiPanik(); arbeit(); (cs.mu.Unlock)()`,
		`cs.mu.Lock(); defer (s.beiPanik)(); defer cs.mu.Unlock()`,
		`go func() { if (x.mu.TryLock)() { arbeit(); x.mu.Unlock() } }()`,
		// Lock ausserhalb einer Liste (Zweite Nachpruefung von #735, niedrig 1)
		`L: cs.mu.Lock(); arbeit(); cs.mu.Unlock(); goto L`,
		`if cs.mu.Lock(); a { arbeit() }; cs.mu.Unlock()`,
		`switch cs.mu.Lock(); { }; cs.mu.Unlock()`,
		`for cs.penaltyMu.RLock(); a; { arbeit() }; cs.penaltyMu.RUnlock()`,
		`go dag.mu.Lock()`,
		// defer X.Lock() nur direkt nach X.Unlock() mit demselben X (Dritte
		// Nachpruefung von #735, niedrig 1)
		`defer cs.mu.Lock()`,
		`cs.mu.Lock(); defer cs.mu.Unlock(); defer cs.mu.Lock()`,
		`cs.mu.Unlock(); defer dag.mu.Lock()`,
		`cs.mu.RUnlock(); defer cs.mu.Lock()`,
		`if a { defer cs.penaltyMu.RLock() }`,
		`cs.mu.Unlock(); arbeit(); defer cs.mu.Lock()`,
		`x[0].cs.mu.Unlock(); defer x[1].cs.mu.Lock()`,
		// ... und nicht in einer Schleife oder neben goto (Vierte Nachpruefung
		// von #735, niedrig 1)
		`for { cs.mu.Unlock(); defer cs.mu.Lock() }`,
		`for _, x := range xs { if a { dag.mu.Unlock(); defer dag.mu.Lock() } }`,
		`func() { for a { dag.mu.RUnlock(); defer dag.mu.RLock() } }()`,
		`L: arbeit(); cs.mu.Unlock(); defer cs.mu.Lock(); goto L`,
		`cs.mu.Unlock(); defer cs.mu.Lock(); func() { goto M; M: arbeit() }()`,
		// entsperren nur nach seinem beiPanik-defer (Zweite Nachpruefung von
		// #735, Hinweis 1)
		`cs.mu.Lock(); defer cs.mu.Unlock(); s.entsperren()`,
		`cs.mu.Lock(); defer cs.mu.Unlock(); func() { defer func() { s.beiPanik() }(); s.entsperren() }()`,
		`cs.mu.Lock(); defer s.beiPanik(); t.entsperren()`,
		`s.entsperren(); cs.mu.Lock(); defer s.beiPanik(); s.entsperren()`,
		`func() { cs.mu.Lock(); defer s.beiPanik(); s.entsperren() }(); s.entsperren()`,
		// ... und nie auf einem Empfaenger mit Index (Dritte Nachpruefung von
		// #735, Hinweis 2)
		`cs.mu.Lock(); defer x[0].beiPanik(); y[1].entsperren()`,
		`cs.mu.Lock(); defer x[0].beiPanik(); x[0].entsperren()`,
		// ... und nie als Methodenwert oder Methodenausdruck (Vierte
		// Nachpruefung von #735, Hinweis 1)
		`cs.mu.Lock(); defer s.beiPanik(); frei := s.entsperren; frei()`,
		`frei := s.entsperren; frei()`,
		`cs.mu.Lock(); defer s.beiPanik(); fertig(s.entsperren)`,
		`cs.mu.Lock(); defer s.beiPanik(); go fertig(s.entsperren)`,
		`cs.mu.Lock(); defer s.beiPanik(); (*neustartSperre).entsperren(s)`,
		`cs.mu.Lock(); defer s.beiPanik(); s.entsperren(nil)`,
		`cs.mu.Lock(); defer s.beiPanik(); func() { f := s.entsperren; f() }()`,
		// Sperrmethoden nie als Methodenwert (Pruefung von #733, Hinweis 2)
		`cs.mu.Lock(); defer s.beiPanik(); u := cs.mu.Unlock; defer u()`,
		`cs.mu.Lock(); defer cs.mu.Unlock(); u := cs.mu.Unlock; u()`,
		`l := dag.mu.RLock; l(); defer dag.mu.RUnlock()`,
		`cs.mu.Lock(); defer func(u func()) { u() }(cs.mu.Unlock)`,
		`ok := x.mu.TryLock; if ok() { x.mu.Unlock() }`,
		`(*sync.Mutex).Lock(&cs.mu); defer cs.mu.Unlock()`,
		`u := andere.sperre.Unlock; andere.sperre.Lock(); u()`,
		// nur am Namen: auch ein Feld gleichen Namens (fuenfte Nachpruefung
		// von #735, Hinweis 2; grob, sichere Richtung)
		`_ = t.Lock`,
		// Sperre als sync.Locker unter anderem Namen (fuenfte Nachpruefung
		// von #735, Hinweis 1)
		`r := cs.mu.RLocker(); r.Lock(); arbeit(); r.Unlock()`,
		`c := sync.NewCond(&cs.mu); c.L.Lock(); arbeit(); c.L.Unlock()`,
		`var l sync.Locker = &dag.mu; l.Lock(); defer l.Unlock()`,
		`c := sync.Cond{L: &cs.mu}; c.L.Lock(); defer c.L.Unlock()`,
		// bewusst grob (Pruefung von #733, Hinweis 1): richtig, aber gemeldet
		`dag.mu.Lock(); defer s.beiPanikDag(); s.entsperren(); dag.mu.Lock(); defer dag.mu.Unlock()`,
		// Try-Formen, bei jeder Sperre
		`if dag.mu.TryRLock() { arbeit(); dag.mu.RUnlock() }`,
		`if !cs.mu.TryLock() { return }; arbeit(); cs.mu.Unlock()`,
		`if !x.mu.TryLock() { return }; defer x.mu.RUnlock()`,          // falsche Freigabe
		`if !x.mu.TryLock() { return }; defer y.mu.Unlock()`,           // andere Sperre
		`if !x.mu.TryLock() { return }; arbeit(); defer x.mu.Unlock()`, // defer nicht direkt danach
		`if !x.mu.TryLock() { log() }; defer x.mu.Unlock()`,            // ohne return weiter
		`if !x.mu.TryLock() {}; defer x.mu.Unlock()`,
		`if x.mu.TryLock() { defer x.mu.Unlock() } else { arbeit() }`,
		`if ok := x.mu.TryLock(); ok { defer x.mu.Unlock() }`,
		`if arbeit(); !x.mu.TryLock() { return }; defer x.mu.Unlock()`, // Init
		`if x.mu.TryLock() && a { defer x.mu.Unlock() }`,
		`if x.mu.TryLock() { arbeit(); defer x.mu.Unlock() }`,
		`if !(x.mu.TryLock()) { return }; defer x.mu.Unlock()`,
		`ok := x.mu.TryLock(); if !ok { return }; defer x.mu.Unlock()`,
		`return x.mu.TryLock()`,
		`x.mu.TryLock()`,
		`if !s[i].mu.TryLock() { return }; defer s[i].mu.Unlock()`, // Index: nicht pruefbar
		`go func() { if x.mu.TryLock() { arbeit(); x.mu.Unlock() } }()`,
		// replayedMu (Uebergabe, Schritt 2)
		`dag.replayedMu.Lock(); x := dag.replayedBlocks[h]; dag.replayedMu.Unlock(); _ = x`,
		`dag.replayedMu.Lock(); if dag.replayedBlocks[h] { dag.replayedMu.Unlock(); return }; dag.replayedMu.Unlock()`,
		`d.replayedMu.Lock(); arbeit(); d.replayedMu.Unlock()`,
		`dag.replayedMu.Lock(); defer s.beiPanik()`,    // beiPanik nur fuer cs.mu
		`dag.replayedMu.Lock(); defer s.beiPanikDag()`, // beiPanikDag nur fuer dag.mu
		`defer func() { dag.replayedMu.Lock(); arbeit(); dag.replayedMu.Unlock() }()`,
		// replayMu (Uebergabe, Schritt 2b): die alten Formen in
		// repairUnreplayedBlocks und AddPeerBlock
		`dag.replayMu.Lock(); ok := dag.replayTransactions(b, true); dag.replayMu.Unlock(); _ = ok`,
		`for _, b := range gap { dag.replayMu.Lock(); arbeit(b); dag.replayMu.Unlock() }`,
		`dag.replayMu.Lock(); if !dag.replayInCanonicalOrder(b) { dag.replayMu.Unlock(); return }; dag.replayMu.Unlock()`,
		// ... beiPanikNachspiel nur fuer replayMu, und replayMu nur mit ihm
		`dag.replayMu.Lock(); defer s.beiPanik()`,
		`dag.replayMu.Lock(); defer s.beiPanikDag()`,
		`cs.mu.Lock(); defer s.beiPanikNachspiel()`,
		`dag.mu.Lock(); defer s.beiPanikNachspiel()`,
		`dag.replayedMu.Lock(); defer s.beiPanikNachspiel()`, // replayedMu ist eine andere Sperre
		// ... neben beiPanikNachspiel gibt nur entsperren frei
		`dag.replayMu.Lock(); defer s.beiPanikNachspiel(); arbeit(); dag.replayMu.Unlock()`,
		`dag.replayMu.Lock(); defer s.beiPanikNachspiel(); if a { s.entsperren(); return }; dag.replayMu.Unlock()`,
		`dag.replayMu.Lock(); defer s.beiPanikNachspiel(); defer dag.replayMu.Unlock()`,
		`dag.replayMu.Lock(); defer dag.replayMu.Unlock(); defer s.beiPanikNachspiel(); s.entsperren()`,
		// ... nur direkt nach dem Lock, und entsperren nur danach
		`defer s.beiPanikNachspiel(); arbeit()`,
		`dag.replayMu.Lock(); arbeit(); defer s.beiPanikNachspiel(); s.entsperren()`,
		`dag.replayMu.Lock(); defer dag.replayMu.Unlock(); func() { defer s.beiPanikNachspiel(); s.entsperren() }()`,
		`dag.replayMu.Lock(); defer dag.replayMu.Unlock(); s.entsperren()`,
		`dag.replayMu.Lock(); defer s.beiPanikNachspiel(); t.entsperren()`,
	}
	erlaubt := []string{
		`cs.mu.Lock(); defer cs.mu.Unlock(); arbeit()`,
		`dag.mu.RLock(); defer dag.mu.RUnlock()`,
		`cs.penaltyMu.Lock(); defer cs.penaltyMu.Unlock(); cs.loadPenaltyCacheLocked()`,
		`cs.mu.Lock(); defer func() { r := recover(); cs.mu.Unlock(); _ = r }()`,
		`cs.mu.Lock(); defer ab.beiPanik()`,
		`cs.mu.Lock(); defer s.beiPanik(); arbeit(); s.entsperren()`,
		`(cs.mu).Lock(); defer cs.mu.Unlock(); arbeit()`,
		`cs.mu.Lock(); defer (s.beiPanik)(); arbeit(); s.entsperren()`,
		`cs.mu.Lock(); defer (cs.mu).Unlock(); arbeit()`,
		`if !(x.mu).TryLock() { return }; defer x.mu.Unlock()`,
		`func() { dag.mu.Unlock(); defer dag.mu.Lock(); arbeit() }()`,
		`func() { dag.mu.RUnlock(); defer dag.mu.RLock(); arbeit() }()`,
		`func() { (dag.mu).Unlock(); defer (dag.mu.Lock)(); arbeit() }()`,
		`for a { func() { dag.mu.Unlock(); defer dag.mu.Lock(); arbeit() }() }`,
		`for _, x := range xs { func() { cs.mu.Unlock(); defer cs.mu.Lock(); arbeit(x) }() }`,
		`func() { dag.mu.Unlock(); defer dag.mu.Lock(); for a { arbeit() } }()`,
		`cs.mu.Lock(); defer s.beiPanik(); arbeit(); (s.entsperren)()`,
		`cs.mu.Lock(); defer (cs.mu.Unlock)(); arbeit()`,
		`var mu sync.RWMutex; mu.RLock(); defer mu.RUnlock(); arbeit()`,
		`cs.mu.Lock(); defer s.beiPanik(); fail := func() { s.entsperren() }; if a { fail(); return }; s.entsperren()`,
		`cs.mu.Lock(); defer s.beiPanik(); s.entsperren(); dag.mu.Lock(); defer e.beiPanikDag(); func() { e.entsperren() }()`,
		`if a { cs.mu.Lock(); defer cs.mu.Unlock(); return }; cs.mu.Lock(); defer ab.beiPanik(); ab.entsperren()`,
		`if a { cs.mu.Lock(); defer cs.mu.Unlock(); x, err := fn(); if err == nil { y(x) }; return err }; cs.mu.Lock(); defer s.beiPanik(); s.entsperren()`,
		`if a { cs.mu.Lock(); defer cs.mu.Unlock(); panic("x") }; cs.mu.Lock(); defer s.beiPanik(); s.entsperren()`,
		`switch { case a: cs.mu.Lock(); defer cs.mu.Unlock(); return }; cs.mu.Lock(); defer s.beiPanik(); s.entsperren()`,
		`select { case <-c: dag.mu.Lock(); defer dag.mu.Unlock(); return }; dag.mu.Lock(); defer s.beiPanikDag(); s.entsperren()`,
		`func() { cs.mu.Lock(); defer cs.mu.Unlock() }(); cs.mu.Lock(); defer s.beiPanik(); s.entsperren()`,
		`dag.mu.Lock(); defer s.beiPanikDag(); arbeit(); s.entsperren()`,
		`dag.mu.Lock(); defer s.beiPanikDag(); s.entsperren(); func() { dag.mu.RLock(); defer dag.mu.RUnlock() }()`,
		`dag.mu.Lock(); defer s.beiPanikDag(); s.entsperren(); dag.mu.Lock(); defer e.beiPanikDag(); e.entsperren()`,
		`cs.mu.Lock(); defer s.beiPanik(); s.entsperren(); go func() { cs.mu.Lock(); defer cs.mu.Unlock() }()`,
		`cs.mu.Lock(); defer s.beiPanik(); s.entsperren(); dag.mu.Lock(); defer dag.mu.Unlock()`,
		`andere.sperre.Lock(); arbeit(); andere.sperre.Unlock()`,
		`func() { cs.mu.Lock(); defer cs.mu.Unlock() }(); go func() { cs.mu.Lock(); defer cs.mu.Unlock() }()`,
		`cs.mu.Lock(); defer func() { if r := recover(); r != nil { cs.mu.Unlock(); panic(r) }; cs.mu.Unlock() }()`,
		`if !x.mu.TryLock() { return }; defer x.mu.Unlock(); arbeit()`,
		`if !dag.mu.TryRLock() { return nil, false }; defer dag.mu.RUnlock()`,
		`if !probeRechnet.TryLock() { zaehle(); return }; defer probeRechnet.Unlock()`,
		`if !x.mu.TryLock() { panic("belegt") }; defer x.mu.Unlock()`,
		`if !x.mu.TryLock() { return }; defer func() { r := recover(); x.mu.Unlock(); _ = r }()`,
		`if x.mu.TryLock() { defer x.mu.Unlock(); arbeit() }`,
		`go func() { if !x.mu.TryLock() { return }; defer x.mu.Unlock() }()`,
		// replayedMu (Uebergabe, Schritt 2): die Zugriffe auf replayedBlocks
		// und replayFailures, die Suche in collectUnreplayedAncestors
		`dag.replayedMu.Lock(); defer dag.replayedMu.Unlock(); return dag.replayedBlocks[h]`,
		`func() { dag.replayedMu.Lock(); defer dag.replayedMu.Unlock(); dfs(t) }()`,
		// replayMu (Uebergabe, Schritt 2b): ProduceBlock, AddPeerBlock und
		// repairUnreplayedBlocks
		`dag.replayMu.Lock(); defer dag.replayMu.Unlock(); arbeit()`,
		`dag.replayMu.Lock(); defer s.beiPanikNachspiel(); arbeit(); s.entsperren()`,
		`dag.replayMu.Lock(); defer s.beiPanikNachspiel(); if !ok { s.entsperren(); return }; dag.mu.Lock(); defer e.beiPanikDag(); arbeit(); e.entsperren(); s.entsperren()`,
		`for _, b := range gap { ok := func() bool { s := neu(b); dag.replayMu.Lock(); defer s.beiPanikNachspiel(); ok := arbeit(b); s.entsperren(); return ok }(); _ = ok }`,
	}
	// Jeder Fund, den ein Fall hier erzeugt, hat eine Abhilfe zu seinem
	// Zusatz (Nachpruefung von #737, H3).
	pruefeQuelle := func(quelle string) int {
		f, err := parser.ParseFile(token.NewFileSet(), "p.go", "package p\n"+quelle+"\n", 0)
		if err != nil {
			t.Fatal(err)
		}
		funde := sperrenOhneDefer(f)
		for _, fund := range funde {
			if abhilfe(fund) == abhilfeUnbekannt {
				t.Errorf("Fund %q ohne Abhilfe (%s)", fund, quelle)
			}
		}
		return len(funde)
	}
	pruefe := func(rumpf string) int {
		return pruefeQuelle("func f() {\n" + rumpf + "\n}")
	}
	for _, r := range verboten {
		if pruefe(r) == 0 {
			t.Errorf("nicht erkannt: %s", r)
		}
	}
	for _, r := range erlaubt {
		if n := pruefe(r); n != 0 {
			t.Errorf("faelschlich gemeldet: %s", r)
		}
	}
	// Die entsperren-Regel nimmt nur die Methoden aus panikMethoden aus, mit
	// vollem Namen (Dritte Nachpruefung von #735, Hinweis 1).
	for _, q := range []string{
		`func beiPanik(s *neustartSperre) { s.entsperren() }`,
		`func (x *anders) beiPanik() { x.entsperren() }`,
		`func (s *neustartSperre) beiPanikDag() { s.entsperren() }`,
		`func (s neustartSperre) beiPanik() { s.entsperren() }`,
		`func (x *anders) beiPanikNachspiel() { x.entsperren() }`,
		`func (s *nachspielSperre) beiPanikDag() { s.entsperren() }`,
	} {
		if pruefeQuelle(q) == 0 {
			t.Errorf("nicht erkannt: %s", q)
		}
	}
	for _, q := range []string{
		`func (a *atomicAbschluss) beiPanik() { a.entsperren() }`,
		`func (s *neustartSperre) beiPanik() { if s.frei { return }; s.entsperren() }`,
		`func (s *dagSperre) beiPanikDag() { s.entsperren() }`,
		`func (s *nachspielSperre) beiPanikNachspiel() { if s.frei { return }; s.entsperren() }`,
	} {
		if n := pruefeQuelle(q); n != 0 {
			t.Errorf("faelschlich gemeldet: %s", q)
		}
	}
	// Signatur, Paketebene und Punkt-Import (Pruefung von #737, N1, H1, H2)
	for _, q := range []string{
		`func hilf(l sync.Locker) { l.Lock(); l.Unlock() }`,
		`func g() sync.Locker { return nil }`,
		`func (x *t) warte(c *sync.Cond) {}`,
		`func f[L sync.Locker](l L) {}`,
		`type h struct{ l sync.Locker }`,
		`type h struct{ c *sync.Cond }`,
		`type h struct{ sync.Locker }`,
		`type L = sync.Locker`,
		`var c = sync.NewCond(&g.mu)`,
		`var r = g.mu.RLocker()`,
		`var u = g.mu.Unlock`,
		`var f = func() { g.mu.Lock(); g.mu.Unlock() }`,
		`var e = s.entsperren`,
		`var p = func(s *neustartSperre) { defer s.beiPanik() }`,
		`var q = func(s *dagSperre) { defer s.beiPanikDag() }`,
		`var n = func(s *nachspielSperre) { defer s.beiPanikNachspiel() }`,
		`var m = dag.replayMu.Unlock`,
		"import . \"sync\"\nfunc f() { c := NewCond(&cs.mu); _ = c }",
		"import . `sync`\nfunc f() { c := NewCond(&cs.mu); _ = c }",
	} {
		if pruefeQuelle(q) == 0 {
			t.Errorf("nicht erkannt: %s", q)
		}
	}
	for _, q := range []string{
		`var mu sync.RWMutex`,
		`type h struct{ mu sync.Mutex; n int }`,
		`func f(mu *sync.RWMutex) { mu.RLock(); defer mu.RUnlock() }`,
		"import s \"sync\"\nvar mu s.Mutex",
		"import \"sync\"\nvar einmal sync.Once",
	} {
		if n := pruefeQuelle(q); n != 0 {
			t.Errorf("faelschlich gemeldet: %s", q)
		}
	}
}

// Jeder Fund nennt die Abhilfe zu seinem Zusatz, ein Fund ohne Zusatz den
// Rat zum fehlenden defer, ein unbekannter Zusatz abhilfeUnbekannt.
func TestSperre_AbhilfeJeFund(t *testing.T) {
	for fund, erwartet := range map[string]string{
		"state.go:ChainState.f":                             "mit defer freigeben",
		"state.go:ChainState.f (doppelt)":                   "nicht noch selbst freigeben",
		"state.go:ChainState.f (beiPanik)":                  "nur mit X.entsperren() freigeben",
		"state.go:ChainState.f (beiPanik ohne Lock)":        "naechste Anweisung nach cs.mu.Lock()",
		"block.go:BlockDAG.g (beiPanik ohne Lock)":          "`defer X.beiPanikNachspiel()` nach dag.replayMu.Lock()",
		"state.go:ChainState.f (entsperren ohne beiPanik)":  "nach einem richtig platzierten",
		"block.go:BlockDAG.g (Lock ausserhalb einer Liste)": "eigene Anweisung",
		"state.go:ChainState.f (Try)":                       "tryForm",
		"state.go:ChainState.f (Methodenwert)":              "nur als Aufruf ohne Argument",
		"state.go:ChainState.f (Locker)":                    "nicht als sync.Locker",
		"state.go:Paketebene (Locker)":                      "nicht als sync.Locker",
		"state.go:Paketebene (Sperre)":                      "auf Paketebene nichts sperren",
		"state.go:Paketebene (Punkt-Import von sync)":       "mit seinem Namen importieren",
		"state.go:ChainState.f (neu)":                       abhilfeUnbekannt,
	} {
		if a := abhilfe(fund); !strings.Contains(a, erwartet) {
			t.Errorf("abhilfe(%q) = %q, erwartet darin %q", fund, a, erwartet)
		}
	}
}
