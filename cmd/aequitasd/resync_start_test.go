package main

import (
	"go/ast"
	"testing"
)

// Die Reparatur unfertiger Bloecke startet erst, wenn dag.evm steht
// (NewAPIServer) und Import, Resync und bootHeight erledigt sind. MISSBRAUCH,
// doppelte Anwendung: Liefe sie vorher, traefe sie den alten Zustand, waehrend
// ein Snapshot ihn ersetzt, der den Block schon enthaelt.
func TestStart_ReparaturNachImportUndResync(t *testing.T) {
	liste := mainAnweisungen(t)
	rpc := enthaeltAufruf(liste, "keeper", "NewAPIServer")
	hoehe := enthaeltAufruf(liste, "bc", "RefreshBootHeightAfterSnapshotImport")
	reparatur := direkterAufruf(liste, "bc", "UnfertigeBloeckeNachholen")
	if !(0 <= rpc && rpc < hoehe && hoehe < reparatur) {
		t.Errorf("Reihenfolge in main: NewAPIServer %d, Hoehe %d, Reparatur %d", rpc, hoehe, reparatur)
	}
}

// Der Resync im Start laesst das Tor zu (keeper.ResyncFromSnapshotURL), bis main
// resyncFertig ruft. Missbrauch: Ginge es vorher auf, naehme der Knoten Bloecke
// ueber /api/blocks/push an, solange sein Block-Graph noch der alte ist. Riefe
// main es nie, naehme er nach einem Resync keinen Block mehr an.
func TestStart_TorNachResyncErstZuletztAuf(t *testing.T) {
	liste := mainAnweisungen(t)
	fertig, zugewiesen := -1, false
	for i, st := range liste {
		if es, ok := st.(*ast.ExprStmt); ok {
			if c, ok := es.X.(*ast.CallExpr); ok {
				if id, ok := c.Fun.(*ast.Ident); ok && id.Name == "resyncFertig" {
					fertig = i
				}
			}
		}
		ast.Inspect(st, func(n ast.Node) bool {
			if a, ok := n.(*ast.AssignStmt); ok && len(a.Lhs) == 1 && len(a.Rhs) == 1 {
				l, okL := a.Lhs[0].(*ast.Ident)
				r, okR := a.Rhs[0].(*ast.Ident)
				zugewiesen = zugewiesen || okL && okR && l.Name == "resyncFertig" && r.Name == "fertig"
			}
			return true
		})
	}
	if !zugewiesen {
		t.Error("main merkt sich nicht, wie das Tor nach dem Resync wieder aufgeht")
	}
	resync := enthaeltAufruf(liste, "bc", "ResyncFromSnapshotURL")
	hoehe := enthaeltAufruf(liste, "bc", "RefreshBootHeightAfterSnapshotImport")
	bruecke := enthaeltAufruf(liste, "bc", "BridgeHistoricalGap")
	sync := enthaeltAufruf(liste, "bc", "StartHTTPBlockSync")
	if !(0 <= resync && resync < hoehe && hoehe < bruecke && bruecke < fertig && fertig < sync) {
		t.Errorf("Reihenfolge in main: Resync %d, Hoehe %d, Bruecke %d, resyncFertig %d, Sync %d", resync, hoehe, bruecke, fertig, sync)
	}
}
