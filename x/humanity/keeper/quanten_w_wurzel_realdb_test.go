package keeper

import (
	"context"
	"database/sql"
	"fmt"
	"maps"
	"math"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// Die Umstellung auf die Wurzel je Eintrag (quanten_w_wurzel.go) gegen eine
// echte Datenbank: Tabelle, Rueckroll, Neustart, Snapshot.
func TestQuantenWWurzel_Umstellung_RealDB(t *testing.T) {
	wurzelJeEintragAb(t, math.MaxInt64)
	gepraegt, offen, _, tot, token := qwtStaende(t)
	truncateDistTestTables(t)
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

	// Auch nach dem Resync gehoeren Tabelle und gemerktes Format zusammen.
	if nach := testKnoten(t, "unused-quanten-w-wurzel-realdb-test-3.json"); nach.quantenWWurzel() != wurzel {
		t.Fatal("Neustart nach dem Resync: ein anderes Register")
	}

	// Missbrauch: Die Tabelle hat eine Zeile, die der Speicher nicht kennt,
	// oder andere Daten. Das Schreiben scheitert, der Speicher bleibt.
	k := strings.Repeat("e", 64)
	tote := mit(tot, true)
	tote.Tote.setze(k, quantenWTot{Zeit: 5})
	andere := mit(tot, true)
	for alt := range tot.Tote.alle() {
		andere.Tote.loesche(alt)
	}
	geaendert := mit(tot, true)
	for alt := range tot.Tote.alle() {
		x := geaendert.Tote.hole(alt)
		x.Zeit++
		geaendert.Tote.setze(alt, x)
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

// Die Tabelle steht nicht so da, wie der Knoten sie hinterliess. Beim Start,
// beim Umstellen und beim Leeren faellt das auf: Der Knoten haelt an, statt mit
// einer anderen StateRoot weiterzulaufen (OFFEN Nr. 207).
func TestQuantenWWurzel_TabelleBeschaedigt_RealDB(t *testing.T) {
	wurzelJeEintragAb(t, math.MaxInt64)
	gepraegt, offen, _, tot, token := qwtStaende(t)
	truncateDistTestTables(t)
	wurzelJeEintragAb(t, math.MaxInt64-1)
	cs := testKnoten(t, "unused-quanten-w-beschaedigt-realdb-test.json")
	if !cs.useDB {
		t.Fatal("erwartet eine echte PostgreSQL-Verbindung")
	}
	ctx := context.Background()
	mit := func(r *quantenWRegister, marke bool) *quantenWRegister {
		n := qwtMit(r, token)
		n.JeEintrag = marke
		return n
	}
	tabelle, konfig := quantenWTabelle, `chain_config WHERE key = '`+quantenWFormatSchluessel+`'`
	fremd := `INSERT INTO ` + tabelle + ` (art, k, daten) VALUES ('tot', '` + strings.Repeat("e", 64) + `', '{"k":"` + strings.Repeat("e", 64) + `","zeit":5}')`
	umziehen := func(r *quantenWRegister) string {
		return `; INSERT INTO chain_config (key, value) VALUES ('` + quantenWKonfigSchluessel + `', '` + r.kodiert() + `') ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`
	}
	// Jeder Eingriff in eigener Transaktion, die danach zurueckgeht. Mit
	// unveraenderter Tabelle muss es jedes Mal gelingen.
	pruefe := func(wann string, tun func(context.Context) error, eingriffe map[string]string) {
		t.Helper()
		eingriffe["unveraendert"] = `SELECT 1`
		for name, sql := range eingriffe {
			stand := cs.quantenWReg.Load()
			tx, err := cs.db.Begin()
			if err != nil {
				t.Fatal(err)
			}
			if _, err := tx.Exec(sql); err != nil {
				t.Fatalf("%s, %s: %v", wann, name, err)
			}
			err = tun(withTx(ctx, tx))
			tx.Rollback()
			if (err == nil) != (name == "unveraendert") {
				t.Errorf("%s, %s: %v", wann, name, err)
			}
			if err != nil && cs.quantenWReg.Load() != stand {
				t.Errorf("%s, %s: Speicher geaendert", wann, name)
			}
			cs.quantenWReg.Store(stand)
		}
	}
	setzen := func(r *quantenWRegister) func(context.Context) error {
		return func(ctx context.Context) error { return qwtSetzen(t, cs, ctx, r) }
	}
	laden := func(ctx context.Context) error {
		cs.mu.Lock()
		defer cs.mu.Unlock()
		return cs.quantenWLaden(ctx)
	}

	// Der erste Eintrag ueberhaupt kommt schon mit Wurzel je Eintrag: Die
	// Tabelle muss leer sein.
	pruefe("Umstellen aus leer", setzen(mit(gepraegt, true)), map[string]string{"fremde Zeile": fremd})

	if err := qwtSetzen(t, cs, ctx, mit(gepraegt, false)); err != nil {
		t.Fatal(err)
	}
	pruefe("Umstellen", setzen(mit(offen, true)), map[string]string{
		"fremde Zeile":                  fremd,
		"fremde statt eigener Zeile":    fremd + `; DELETE FROM ` + tabelle + ` WHERE art = 'token'`,
		"eine unveraenderte ist weg":    `DELETE FROM ` + tabelle + ` WHERE art = 'token'`,
		"eine unveraenderte ist anders": `UPDATE ` + tabelle + ` SET daten = daten || ' ' WHERE art = 'token'`,
		"eine zu aendernde ist anders":  `UPDATE ` + tabelle + ` SET daten = daten || ' ' WHERE art = 'note'`,
	})
	pruefe("Start im alten Format", laden, map[string]string{
		"neues Format gemerkt": `INSERT INTO chain_config (key, value) VALUES ('` + quantenWFormatSchluessel + `', '1')`,
	})

	if err := qwtSetzen(t, cs, ctx, mit(tot, true)); err != nil {
		t.Fatal(err)
	}
	pruefe("Start", laden, map[string]string{
		"nur der Stand fehlt":              `DELETE FROM ` + tabelle + ` WHERE art = 'stand'`,
		"Stand fehlt, dazu fremde Zeile":   fremd + `; DELETE FROM ` + tabelle + ` WHERE art = 'stand'`,
		"die Tabelle ist leer":             `DELETE FROM ` + tabelle,
		"das gemerkte Format fehlt":        `DELETE FROM ` + konfig,
		"ein unbekanntes Format gemerkt":   `UPDATE chain_config SET value = '2' WHERE key = '` + quantenWFormatSchluessel + `'`,
		"fremde Zeile":                     fremd,
		"leer, dazu ein Wert zum Umziehen": `DELETE FROM ` + tabelle + umziehen(mit(tot, true)),
	})
	pruefe("Leeren", setzen(neuesQuantenWRegister()), map[string]string{
		"fremde Zeile":       fremd,
		"eine Zeile ist weg": `DELETE FROM ` + tabelle + ` WHERE art = 'token'`,
		"andere Daten":       `UPDATE ` + tabelle + ` SET daten = daten || ' ' WHERE art = 'token'`,
		"der Stand ist weg":  `DELETE FROM ` + tabelle + ` WHERE art = 'stand'`,
		"ein anderer Stand":  `UPDATE ` + tabelle + ` SET daten = '{}' WHERE art = 'stand'`,
	})

	// Leeren und im alten Format neu beginnen: Der Start passt jedes Mal. Ein
	// geleertes Register bleibt als geleert gemerkt, bis wieder etwas darin
	// steht; so lange faellt jede Zeile in der Tabelle auf.
	gemerkt := func(wann, soll string) {
		t.Helper()
		if ist := cs.getConfigValue(quantenWFormatSchluessel); ist != soll {
			t.Fatalf("%s: gemerktes Format %q, erwartet %q", wann, ist, soll)
		}
	}
	leer := neuesQuantenWRegister()
	schritte := []struct {
		r      *quantenWRegister
		format string
	}{{leer, "leer"}, {leer, "leer"}, {mit(gepraegt, false), ""}, {mit(offen, true), "1"}, {leer, "leer"}, {mit(offen, true), "1"}, {leer, "leer"}}
	for _, neustart := range []bool{true, false} {
		if err := qwtSetzen(t, cs, ctx, mit(tot, true)); err != nil {
			t.Fatal(err)
		}
		for i, s := range schritte {
			wann := fmt.Sprintf("Schritt %d, Neustart dazwischen %v", i, neustart)
			if err := qwtSetzen(t, cs, ctx, s.r.kopie()); err != nil {
				t.Fatalf("%s: %v", wann, err)
			}
			gemerkt(wann, s.format)
			stand := cs.quantenWReg.Load()
			if err := qwtLaden(cs); err != nil || cs.quantenWWurzel() != stand.wurzel {
				t.Fatalf("%s: nach dem Laden Wurzel %s statt %s (%v)", wann, cs.quantenWWurzel(), stand.wurzel, err)
			}
			gemerkt(wann+", geladen", s.format)
			if !neustart {
				cs.quantenWReg.Store(stand)
			}
		}
	}
	geleert := func(wann string) {
		t.Helper()
		pruefe(wann+", Start", laden, map[string]string{
			"fremde Zeile":                          fremd,
			"fremde Zeile, dazu ein Wert":           fremd + umziehen(mit(tot, true)),
			"umgestellt gemerkt, aber keine Zeilen": `UPDATE chain_config SET value = '1' WHERE key = '` + quantenWFormatSchluessel + `'`,
		})
		for name, r := range map[string]*quantenWRegister{"umgestellt": mit(offen, true), "altes Format": mit(gepraegt, false), "leer": leer} {
			pruefe(wann+", danach "+name, setzen(r), map[string]string{"fremde Zeile": fremd})
		}
	}
	geleert("Geleert, ohne Neustart")
	if err := qwtLaden(cs); err != nil {
		t.Fatal(err)
	}
	geleert("Geleert, nach einem Neustart")

	// Ein Resync ersetzt die Tabelle samt gemerktem Format, auch durch ein
	// Register im alten Format oder durch ein leeres.
	t.Setenv("ALLOW_RESYNC_REGRESSION", "true")
	for wert, format := range map[string]string{mit(gepraegt, false).kodiert(): "", mit(tot, true).kodiert(): "1", "": "leer"} {
		if err := qwtSetzen(t, cs, ctx, mit(offen, true)); err != nil {
			t.Fatal(err)
		}
		snap := cs.ExportSnapshot(nil, 0, true)
		snap.ChainConfig[quantenWKonfigSchluessel] = wert
		if wert == "" {
			delete(snap.ChainConfig, quantenWKonfigSchluessel)
		}
		if _, da := snap.ChainConfig[quantenWFormatSchluessel]; da {
			t.Fatal("der Snapshot traegt das Format dieses Knotens")
		}
		if err := cs.wendeResyncSnapshotAn(&resyncSnapshot{snap: snap, peerURL: "http://peer.invalid/api/snapshot", signer: resyncTestSigner}); err != nil {
			t.Fatalf("Resync: %v", err)
		}
		if err := qwtLaden(cs); err != nil || cs.quantenWStandJetzt().alsWert() != wert {
			t.Fatalf("nach dem Resync: %v", err)
		}
		gemerkt("Resync", format)
		if wert == "" {
			geleert("Resync auf ein leeres Register")
		}
		if err := qwtSetzen(t, cs, ctx, leer); err != nil {
			t.Fatal(err)
		}
	}
}

// zeilenZaehler zaehlt, wie viele Zeilen eine Abfrage liefert.
type zeilenZaehler struct {
	sqlExecutor
	zeilen int
}

func (z *zeilenZaehler) Query(q string, args ...interface{}) (*sql.Rows, error) {
	rows, err := z.sqlExecutor.Query(q, args...)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		z.zeilen++
	}
	rows.Close()
	return z.sqlExecutor.Query(q, args...)
}

// Viele fremde Zeilen: Der Vergleich holt hoechstens eine mehr als erwartet,
// denn so lange ist der Zustand gesperrt.
func TestQuantenWWurzel_VergleichBegrenzt_RealDB(t *testing.T) {
	truncateDistTestTables(t)
	cs := testKnoten(t, "unused-quanten-w-begrenzt-realdb-test.json")
	tx, err := cs.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT INTO ` + quantenWTabelle + ` (art, k, daten) SELECT 'tot', to_char(i, 'FM0000'), 'x' FROM generate_series(1, 500) i`); err != nil {
		t.Fatal(err)
	}
	soll := map[quantenWZeile]string{}
	for i := 1; i <= 500; i++ {
		soll[quantenWZeile{quantenWArtTot, fmt.Sprintf("%04d", i)}] = "x"
	}
	if err := quantenWTabelleIst(tx, soll); err != nil {
		t.Fatalf("gleiche Zeilen: %v", err)
	}
	for _, n := range []int{0, 1, 499} {
		weniger := map[quantenWZeile]string{}
		for i := 1; i <= n; i++ {
			weniger[quantenWZeile{quantenWArtTot, fmt.Sprintf("%04d", i)}] = "x"
		}
		z := &zeilenZaehler{sqlExecutor: tx}
		if err := quantenWTabelleIst(z, weniger); err == nil || z.zeilen > n+1 {
			t.Errorf("%d erwartet: %d Zeilen geholt, Fehler %v", n, z.zeilen, err)
		}
	}
}

// RESET_DB_STATE verwirft den Zustand eines zweiten Knotens, bevor er einen
// Snapshot einliest. Blieben die Register des Quantengelds stehen, hielte der
// naechste Start an (umgestellt, aber kein Format gemerkt), oder der Knoten
// behielte still sein altes Register.
func TestQuantenWWurzel_Reset_RealDB(t *testing.T) {
	const kind = "QUANTEN_RESET_KIND"
	if os.Getenv(kind) == "1" {
		NewChainState("unused-quanten-w-reset-realdb-test.json") // endet mit os.Exit(0)
		fmt.Println("NICHT ZURUECKGESETZT")
		os.Exit(1)
	}
	wurzelJeEintragAb(t, math.MaxInt64-1)
	gepraegt, _, _, _, token := qwtStaende(t)
	eigeneDatenbank(t)
	for name, marke := range map[string]bool{"altes Format": false, "umgestellt": true} {
		cs := testKnoten(t, "unused-quanten-w-reset-realdb-test.json")
		r := qwtMit(gepraegt, token)
		r.JeEintrag = marke
		if err := qwtSetzen(t, cs, context.Background(), r); err != nil {
			t.Fatal(err)
		}
		if _, err := cs.db.Exec(`INSERT INTO ` + quantenNotenTabelle + ` (k, satz, von, anteile) VALUES ('k', 's', 'v', 1)`); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(os.Args[0], "-test.run=^"+t.Name()+"$")
		cmd.Env = append(os.Environ(), kind+"=1", "RESET_DB_STATE=true", "ALLOW_DESTRUCTIVE_MAINTENANCE=true", "IS_PRIMARY_NODE=false", "BOOTSTRAP_SNAPSHOT_URL=http://peer.invalid/api/snapshot")
		if aus, err := cmd.CombinedOutput(); err != nil || !strings.Contains(string(aus), "[DB-RESET] Done") {
			t.Fatalf("%s: Reset: %v\n%s", name, err, aus)
		}
		for _, tabelle := range []string{quantenNotenTabelle, quantenWTabelle, "chain_config"} {
			var n int
			if err := cs.db.QueryRow(`SELECT COUNT(*) FROM ` + tabelle).Scan(&n); err != nil || n != 0 {
				t.Errorf("%s: nach dem Reset %d Zeilen in %s (%v)", name, n, tabelle, err)
			}
		}
		if err := qwtLaden(cs); err != nil || !cs.quantenWJetzt().leer() {
			t.Errorf("%s: Start nach dem Reset: %v", name, err)
		}
	}
}
