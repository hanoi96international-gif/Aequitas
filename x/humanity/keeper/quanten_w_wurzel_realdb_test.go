package keeper

import (
	"context"
	"maps"
	"math"
	"strings"
	"testing"
)

// Die Umstellung auf die Wurzel je Eintrag (quanten_w_wurzel.go) gegen eine
// echte Datenbank: Tabelle, Rueckroll, Neustart, Snapshot.
func TestQuantenWWurzel_Umstellung_RealDB(t *testing.T) {
	gepraegt, offen, _, tot, token := qwtStaende(t)
	truncateDistTestTables(t)
	wurzelJeEintragAb(t, math.MaxInt64)
	cs := testKnoten(t, "unused-quanten-w-wurzel-realdb-test.json")
	if !cs.useDB {
		t.Fatal("erwartet eine echte PostgreSQL-Verbindung")
	}
	ctx := context.Background()
	mit := func(r *quantenWRegister, marke bool) *quantenWRegister {
		n := qwtMit(r, token)
		n.JeEintrag = marke
		return n
	}
	tabelle := func() map[quantenWZeile]string {
		out := map[quantenWZeile]string{}
		for _, z := range qwtZeilen(t, cs) {
			out[quantenWZeile{z.art, z.k}] = z.daten
		}
		return out
	}
	alt, neu := mit(gepraegt, false), mit(offen, true)
	if err := qwtSetzen(t, cs, ctx, alt); err != nil {
		t.Fatal(err)
	}
	altZeilen, altWurzel := qwtZeilen(t, cs), cs.quantenWWurzel()

	// Der Block mit der Umstellung geht zurueck: Tabelle und Speicher stehen
	// wieder im alten Format und schreiben darin weiter.
	stand := cs.quantenWReg.Load()
	tx, err := cs.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	err = qwtSetzen(t, cs, withTx(ctx, tx), neu)
	if cs.quantenWWurzel() != wurzelNachgerechnet(neu) {
		t.Fatal("Umstellung: falsche Wurzel")
	}
	cs.quantenWReg.Store(stand)
	tx.Rollback()
	if err != nil {
		t.Fatal(err)
	}
	if !maps.Equal(qwtZeilen(t, cs), altZeilen) || cs.quantenWWurzel() != altWurzel {
		t.Fatal("Rueckroll der Umstellung: Tabelle oder Wurzel anders als vorher")
	}
	if err := qwtSetzen(t, cs, ctx, mit(offen, false)); err != nil {
		t.Fatal(err)
	}

	// Umstellen: der Token bleibt, wie er in der Tabelle steht; dazu kommt
	// der Stand.
	vorher := qwtZeilen(t, cs)
	if err := qwtSetzen(t, cs, ctx, mit(tot, true)); err != nil {
		t.Fatal(err)
	}
	for k, z := range qwtZeilen(t, cs) {
		if z.art == quantenWArtTok && z.xmin != vorher[k].xmin {
			t.Error("Umstellung schreibt unveraenderte Zeilen neu")
		}
	}
	soll := mit(tot, true).form().zeilen()
	wurzel := wurzelNachgerechnet(mit(tot, true))
	soll[quantenWStandZeile] = `{"format":1,"wurzel":"` + strings.TrimPrefix(wurzel, quantenWWurzelTeilNeu) + `"}`
	if !maps.Equal(tabelle(), soll) || cs.quantenWWurzel() != wurzel {
		t.Fatalf("nach der Umstellung: %v", tabelle())
	}

	// Neustart: nur mit gesetztem Stichtag; sonst haelt der Knoten an, statt
	// mit einer anderen Wurzel weiterzulaufen.
	if err := qwtLaden(cs); err == nil {
		t.Fatal("neues Format geladen, obwohl der Stichtag schlaeft")
	}
	quantenWJeEintragAbOverride.Store(math.MaxInt64 - 1) // gesetzt, noch nicht erreicht: der Zustand entscheidet
	nach := testKnoten(t, "unused-quanten-w-wurzel-realdb-test-2.json")
	if nach.quantenWWurzel() != wurzel || !nach.quantenWJetzt().JeEintrag {
		t.Fatal("nach dem Neustart ein anderes Register")
	}

	// Snapshot und Resync: Format und Wurzel kommen beim anderen Knoten an.
	snap := cs.ExportSnapshot(nil, 0, true)
	if snap == nil || snap.ChainConfig[quantenWKonfigSchluessel] != mit(tot, true).kodiert() {
		t.Fatal("Snapshot traegt das Register nicht")
	}
	if err := qwtSetzen(t, cs, ctx, mit(offen, true)); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ALLOW_RESYNC_REGRESSION", "true")
	if err := cs.wendeResyncSnapshotAn(&resyncSnapshot{snap: snap, peerURL: "http://peer.invalid/api/snapshot", signer: resyncTestSigner}); err != nil {
		t.Fatalf("Resync: %v", err)
	}
	if !maps.Equal(tabelle(), soll) || cs.quantenWWurzel() != wurzel {
		t.Fatal("nach dem Resync ein anderes Register")
	}

	// Missbrauch: Die Tabelle hat eine Zeile, die der Speicher nicht kennt,
	// oder andere Daten. Das Schreiben scheitert, der Speicher bleibt.
	k := strings.Repeat("e", 64)
	tote := mit(tot, true)
	tote.Tote[k] = 5
	andere := mit(tot, true)
	for alt := range tot.Tote {
		delete(andere.Tote, alt)
		delete(andere.Enden, alt)
	}
	geaendert := mit(tot, true)
	for alt := range tot.Tote {
		geaendert.Tote[alt]++
	}
	for _, f := range []struct {
		name, tu string
		r        *quantenWRegister
	}{
		{"neue Zeile gibt es schon", `INSERT INTO ` + quantenWTabelle + ` (art, k, daten) VALUES ('tot', '` + k + `', '{}')`, tote},
		{"zu loeschende Zeile hat andere Daten", `UPDATE ` + quantenWTabelle + ` SET daten = '{}' WHERE art = 'tot'`, andere},
		{"zu aendernde Zeile hat andere Daten", `UPDATE ` + quantenWTabelle + ` SET daten = '{}' WHERE art = 'tot'`, geaendert},
		{"zu loeschende Zeile fehlt", `DELETE FROM ` + quantenWTabelle + ` WHERE art = 'tot'`, andere},
		{"zu aendernde Zeile fehlt", `DELETE FROM ` + quantenWTabelle + ` WHERE art = 'tot'`, geaendert},
		{"der Stand fehlt", `DELETE FROM ` + quantenWTabelle + ` WHERE art = 'stand'`, tote},
		{"der Stand ist ein anderer", `UPDATE ` + quantenWTabelle + ` SET daten = '{}' WHERE art = 'stand'`, tote},
	} {
		tx, err := cs.db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(f.tu); err != nil {
			t.Fatalf("%s: %v", f.name, err)
		}
		if err := qwtSetzen(t, cs, withTx(ctx, tx), f.r); err == nil {
			t.Errorf("%s: geschrieben", f.name)
		}
		tx.Rollback()
		if cs.quantenWWurzel() != wurzel {
			t.Errorf("%s: Speicher geaendert", f.name)
		}
	}
	// Ohne Eingriff gehen dieselben Aenderungen durch, zuletzt alles weg.
	for i, r := range []*quantenWRegister{tote, geaendert, andere, neuesQuantenWRegister()} {
		if err := qwtSetzen(t, cs, ctx, r); err != nil {
			t.Fatalf("Aenderung %d: %v", i, err)
		}
	}
	if z := tabelle(); len(z) != 0 || cs.quantenWWurzel() != "" {
		t.Fatalf("leeres Register: %v, Wurzel %q", z, cs.quantenWWurzel())
	}
}
