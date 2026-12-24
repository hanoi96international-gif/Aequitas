package keeper

import (
	"context"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// Befund 02.12.2026 (docs/BLOCK_ANWENDEN_INVARIANTEN.md, Offen 2): Scheiterte
// nach einem Fehler das Zurueckrollen, stand nur CRITICAL im Log, und der
// Knoten lief mit einem Speicher weiter, den die Datenbank womoeglich nicht
// traegt. Jetzt startet er neu wie nach einer Panik (zurueckrollenOderNeustart).

// neustartMerken ersetzt atomicNeustart: Code und ob die Sperre dabei
// gehalten war.
func neustartMerken(t *testing.T, cs *ChainState) (code *int, unterSperre *bool) {
	t.Helper()
	c, u := -1, false
	alt := atomicNeustart
	atomicNeustart = func(n int) {
		c = n
		if cs.mu.TryLock() {
			cs.mu.Unlock()
		} else {
			u = true
		}
	}
	t.Cleanup(func() { atomicNeustart = alt })
	return &c, &u
}

func TestZurueckrollenOderNeustart_ScheitertStartetNeuUnterSperre(t *testing.T) {
	const w = "0x00000000000000000000000000000000000a7b01"
	cs := newTestState()
	cs.mu.Lock()
	cs.accounts.Set(w, &AccountState{Address: w, Balance: NewDecimal(5)}) // Version 0: nie gespeichert
	snap := cs.snapshotForRollbackLocked([]string{w}, false, nil)
	acct(cs, w).Balance = NewDecimal(1) // der gescheiterte Vorgang
	cs.mu.Unlock()
	// Ein Lesefehler der Datenbank fuer diese Adresse: saveAccountToDBInnerCtx
	// weist das Zurueckschreiben einer Version 0 dann ab -- das Zurueckrollen
	// scheitert.
	cs.kontoUnlesbarMerken(w)
	code, unterSperre := neustartMerken(t, cs)

	cs.mu.Lock()
	cs.zurueckrollenOderNeustart(snap, "test")
	cs.mu.Unlock()

	if *code != 9 {
		t.Fatalf("Zurueckrollen gescheitert, aber kein Neustart (Code %d) -- der Knoten liefe mit unsicherem Stand weiter", *code)
	}
	if !*unterSperre {
		t.Fatal("Neustart ohne gehaltene Sperre -- eine andere Goroutine koennte den Zwischenstand speichern")
	}
}

func TestZurueckrollenOderNeustart_GelingtOhneNeustart(t *testing.T) {
	const w = "0x00000000000000000000000000000000000a7b03"
	cs := newTestState()
	cs.mu.Lock()
	cs.accounts.Set(w, &AccountState{Address: w, Balance: NewDecimal(5)})
	snap := cs.snapshotForRollbackLocked([]string{w}, false, nil)
	acct(cs, w).Balance = NewDecimal(1)
	cs.mu.Unlock()
	code, _ := neustartMerken(t, cs)

	cs.mu.Lock()
	cs.zurueckrollenOderNeustart(snap, "test")
	cs.mu.Unlock()

	if *code != -1 {
		t.Fatalf("Neustart (Code %d), obwohl das Zurueckrollen gelang", *code)
	}
	if got := acct(cs, w).Balance.String(); got != NewDecimal(5).String() {
		t.Fatalf("Saldo nicht zurueckgesetzt: %s", got)
	}
}

// Ueber runAtomicWithOutbox mit echter Datenbank: der Vorgang scheitert, und
// das Zurueckschreiben eines Kontos danach auch.
func TestAtomic_FehlerUndRueckrollenScheitertStartetNeu_RealDB(t *testing.T) {
	cs := zustandFuerAtomicPanik(t)
	const frisch = "0x00000000000000000000000000000000000a7b02"
	cs.mu.Lock()
	cs.accounts.Set(frisch, &AccountState{Address: frisch, Balance: NewDecimal(3)}) // Version 0, keine Zeile
	cs.mu.Unlock()
	code, unterSperre := neustartMerken(t, cs)

	err := cs.runAtomicWithOutbox([]string{atomicA, frisch}, false, func(ctx context.Context) (Transaction, error) {
		halbeBuchung(t, cs, ctx)
		acct(cs, frisch).Balance = NewDecimal(1) // nur Geaendertes wird zurueckgeschrieben
		cs.kontoUnlesbarMerken(frisch)           // Lesefehler waehrend des Vorgangs
		return Transaction{}, errors.New("Vorgang scheitert")
	})
	if err == nil {
		t.Fatal("der Vorgang sollte scheitern")
	}
	if *code != 9 {
		t.Fatalf("Zurueckrollen gescheitert, aber kein Neustart (Code %d)", *code)
	}
	if !*unterSperre {
		t.Fatal("Neustart ohne gehaltene Sperre")
	}
	if !cs.mu.TryLock() {
		t.Fatal("Sperre bleibt liegen")
	}
	cs.mu.Unlock()
}

// Jeder Aufruf des Zurueckrollens im Produktionscode steht an einer dieser
// Stellen. Ein neuer Fehlerpfad, der restoreFromRollbackLocked direkt ruft und
// den Fehler nur protokolliert, schlaegt hier an.
var erlaubteRueckrollAufrufe = map[string]string{
	"ChainState.zurueckrollenOderNeustart:restoreFromRollbackLocked":    "Fehlerpfad: bei Fehler Neustart",
	"atomicAbschluss.zurueckrollen:restoreFromRollbackLocked":           "Panikpfad: beiPanik startet neu",
	"ChainState.restoreFromRollback:restoreFromRollbackLocked":          "oeffentliche Form, nur in Tests benutzt",
	"ChainState.restoreFromRollbackLocked:restoreFromRollbackLockedCtx": "die Umsetzung",
	// Innerhalb eines atomaren Vorgangs: der Fehler geht an
	// runAtomicWithOutbox, dessen eigener Schnappschuss dieselben Konten
	// enthaelt und das selbst ueber zurueckrollenOderNeustart zurueckrollt.
	"ChainState.VorbehaltAusfuehren:restoreFromRollbackLocked": "verschachtelt, Fehler an runAtomicWithOutbox",
}

func TestZurueckrollen_JederAufrufStartetBeiFehlerNeu(t *testing.T) {
	dateien, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	gefunden := map[string]bool{}
	var fremd []string
	for _, datei := range dateien {
		if strings.HasSuffix(datei, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), datei, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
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
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				c, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := c.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				switch sel.Sel.Name {
				case "restoreFromRollback", "restoreFromRollbackLocked", "restoreFromRollbackLockedCtx":
					k := name + ":" + sel.Sel.Name
					gefunden[k] = true
					if _, ok := erlaubteRueckrollAufrufe[k]; !ok {
						fremd = append(fremd, datei+" "+k)
					}
				}
				return true
			})
		}
	}
	sort.Strings(fremd)
	for _, k := range fremd {
		t.Errorf("%s: Zurueckrollen ausserhalb von zurueckrollenOderNeustart -- scheitert es, liefe der Knoten weiter", k)
	}
	for k := range erlaubteRueckrollAufrufe {
		if !gefunden[k] {
			t.Errorf("%s steht in erlaubteRueckrollAufrufe, kommt aber nicht mehr vor -- Liste kuerzen", k)
		}
	}
}
