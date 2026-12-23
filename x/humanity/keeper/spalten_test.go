package keeper

import (
	"context"
	"database/sql"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

// gelesenGehalten haelt tabelle mit ACCESS SHARE, wie pg_dump es tut, solange f laeuft.
func gelesenGehalten(t *testing.T, db *sql.DB, tabelle string, f func()) {
	t.Helper()
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`LOCK TABLE ` + tabelle + ` IN ACCESS SHARE MODE`); err != nil {
		t.Fatal(err)
	}
	f()
}

func TestSpalten_NurWennNoetig_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	ctx, db := context.Background(), cs.db
	tu := func(q string) {
		t.Helper()
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	weg := func() { tu(`DROP SCHEMA IF EXISTS spalten_fremd CASCADE; DROP TABLE IF EXISTS spalten_probe`) }
	weg()
	t.Cleanup(weg)
	// Dieselbe Tabelle in einem anderen Schema zaehlt nicht.
	tu(`CREATE SCHEMA spalten_fremd; CREATE TABLE spalten_fremd.spalten_probe (height BIGINT, betrag NUMERIC(20,6))`)
	tu(`CREATE TABLE spalten_probe (id INT PRIMARY KEY, betrag FLOAT NOT NULL DEFAULT 0)`)
	tu(`INSERT INTO spalten_probe VALUES (1, 12.3456784)`)

	// Eine Spalte height gibt es auch in anderen Tabellen; hier fehlt sie.
	anlegen := func(ctx context.Context) error {
		return spalteSicherstellen(ctx, db, "spalten_probe", "height", `BIGINT NOT NULL DEFAULT 7`)
	}
	umstellen := func(ctx context.Context) error {
		return betragSpalteSicherstellen(ctx, db, "spalten_probe", "betrag")
	}
	// Fehlt etwas und die Tabelle ist gesperrt, ist das nach der Frist des
	// Aufrufers ein Fehler, nie ein stilles "ist da".
	for name, f := range map[string]func(context.Context) error{"Spalte": anlegen, "Typ": umstellen} {
		gelesenGehalten(t, db, "spalten_probe", func() {
			kurz, ab := context.WithTimeout(ctx, 500*time.Millisecond)
			defer ab()
			<-innerhalb(t, name+" fehlt, Tabelle gesperrt", 0, 3*time.Second, func() {
				if err := f(kurz); err == nil {
					t.Errorf("%s fehlt, Tabelle gesperrt: kein Fehler", name)
				}
			})
		})
		if err := f(ctx); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	var height int64
	var betrag, typ string
	if err := db.QueryRow(`SELECT height, betrag::TEXT, pg_typeof(betrag)::TEXT FROM spalten_probe`).Scan(&height, &betrag, &typ); err != nil || height != 7 || betrag != "12.345678" || typ != "numeric" {
		t.Errorf("height %d, betrag %s (%s), %v", height, betrag, typ, err)
	}
	// Ist alles da, wartet niemand auf den, der die Tabelle liest.
	gelesenGehalten(t, db, "spalten_probe", func() {
		<-innerhalb(t, "alles da", 0, 2*time.Second, func() {
			for name, f := range map[string]func(context.Context) error{"Spalte": anlegen, "Typ": umstellen} {
				if err := f(ctx); err != nil {
					t.Errorf("%s da: %v", name, err)
				}
			}
		})
	})
	// NUMERIC mit anderer Genauigkeit ist ein anderer Typ.
	tu(`ALTER TABLE spalten_probe ALTER COLUMN betrag TYPE NUMERIC(20,2)`)
	if err := umstellen(ctx); err != nil {
		t.Fatal(err)
	}
	tu(`UPDATE spalten_probe SET betrag = 0.000001`)
	if err := db.QueryRow(`SELECT betrag::TEXT FROM spalten_probe`).Scan(&betrag); err != nil || betrag != "0.000001" {
		t.Errorf("nach NUMERIC(20,2): %s, %v", betrag, err)
	}
	for name, err := range map[string]error{
		"Spalte":     spalteSicherstellen(ctx, db, "gibt_es_nicht", "height", `BIGINT`),
		"Typ":        betragSpalteSicherstellen(ctx, db, "gibt_es_nicht", "betrag"),
		"Typ/Spalte": betragSpalteSicherstellen(ctx, db, "spalten_probe", "gibt_es_nicht"),
	} {
		if err == nil || !strings.Contains(err.Error(), "gibt_es_nicht") {
			t.Errorf("%s ohne Tabelle oder Spalte: %v", name, err)
		}
	}
}

func TestBioHashIndex_NurWennNoetig_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	ctx, db := context.Background(), cs.db
	const name = `uidx_bio_registrations_bio_hash`
	tu := func(q string) {
		t.Helper()
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	leeren := func() { tu(`DELETE FROM bio_registrations WHERE commitment LIKE 'index-probe-%'`) }
	leeren()
	t.Cleanup(func() {
		leeren()
		if err := bioHashIndexSicherstellen(ctx, db); err != nil {
			t.Error(err)
		}
	})
	kennung := func() (oid string) {
		t.Helper()
		if err := db.QueryRow(`SELECT indexrelid::TEXT FROM pg_index WHERE indexrelid = $1::regclass AND indisvalid`, name).Scan(&oid); err != nil {
			t.Fatalf("gueltiger Index: %v", err)
		}
		return oid
	}
	for fall, vorher := range map[string]string{
		"fehlt":            `SELECT 1`,
		"alte Fassung":     `CREATE UNIQUE INDEX ` + name + ` ON bio_registrations(bio_hash) WHERE bio_hash IS NOT NULL`,
		"ohne Bedingung":   `CREATE UNIQUE INDEX ` + name + ` ON bio_registrations(bio_hash)`,
		"nicht eindeutig":  `CREATE INDEX ` + name + ` ON bio_registrations(bio_hash) WHERE bio_hash IS NOT NULL AND bio_hash != ''`,
		"falsche Spalte":   `CREATE UNIQUE INDEX ` + name + ` ON bio_registrations(commitment) WHERE bio_hash IS NOT NULL AND bio_hash != ''`,
		"nicht fertig":     `CREATE UNIQUE INDEX ` + name + ` ON bio_registrations(bio_hash) WHERE bio_hash IS NOT NULL AND bio_hash != ''; UPDATE pg_index SET indisvalid = false WHERE indexrelid = '` + name + `'::regclass`,
		"zweite Spalte":    `CREATE UNIQUE INDEX ` + name + ` ON bio_registrations(commitment, bio_hash) WHERE bio_hash IS NOT NULL AND bio_hash != ''`,
		"andere Bedingung": `CREATE UNIQUE INDEX ` + name + ` ON bio_registrations(bio_hash) WHERE bio_hash IS NOT NULL AND bio_hash != '' AND tx_hash IS NULL`,
	} {
		tu(`DROP INDEX IF EXISTS ` + name)
		tu(vorher)
		if err := bioHashIndexSicherstellen(ctx, db); err != nil {
			t.Fatalf("%s: %v", fall, err)
		}
		// Leere bio_hash duerfen mehrfach vorkommen, andere nur einmal.
		tu(`INSERT INTO bio_registrations (commitment, wallet_address, tx_hash, bio_hash) VALUES
			('index-probe-1', 'w', 'a', ''), ('index-probe-2', 'w', 'a', ''), ('index-probe-3', 'w', 'a', 'index-probe')`)
		if _, err := db.Exec(`INSERT INTO bio_registrations (commitment, wallet_address, tx_hash, bio_hash) VALUES ('index-probe-4', 'w', 'a', 'index-probe')`); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s: derselbe bio_hash ein zweites Mal: %v", fall, err)
		}
		leeren()
		vor := kennung()
		gelesenGehalten(t, db, "bio_registrations", func() {
			<-innerhalb(t, "Index da", 0, 2*time.Second, func() {
				if err := bioHashIndexSicherstellen(ctx, db); err != nil {
					t.Errorf("%s, Index da: %v", fall, err)
				}
			})
		})
		if nach := kennung(); nach != vor {
			t.Errorf("%s: Index neu gebaut (%s, vorher %s), obwohl er da war", fall, nach, vor)
		}
	}
	// Dubletten verhindern den Index: Das ist ein Fehler, kein stilles "ist da".
	tu(`DROP INDEX ` + name)
	tu(`INSERT INTO bio_registrations (commitment, wallet_address, tx_hash, bio_hash) VALUES
		('index-probe-1', 'w', 'a', 'index-probe'), ('index-probe-2', 'w', 'a', 'index-probe')`)
	if err := bioHashIndexSicherstellen(ctx, db); err == nil || !strings.Contains(err.Error(), name) {
		t.Errorf("Dubletten: %v", err)
	}
}

// Fehlt tx_root oder pq_stempel und gelingt das Anlegen nicht, gelten die
// Spalten nicht als da; der naechste Aufruf legt sie an.
func TestEnsureTxRootColumn_WaehrendEinerSicherung_RealDB(t *testing.T) {
	cs, _ := finalitaetTestAufbau(t, "5000", "", "")
	cs.ensureTxRootColumn()
	cs.ensureGHOSTDAGColumns()
	tu := func(q string) {
		t.Helper()
		if _, err := cs.db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	gelesenGehalten(t, cs.db, "chain_blocks", func() {
		<-innerhalb(t, "Spalten da", 0, 2*time.Second, func() {
			neu := &ChainState{db: cs.db}
			neu.ensureTxRootColumn()
			neu.ensureGHOSTDAGColumns()
			if !neu.txRootSpalteDa.Load() {
				t.Error("Spalten da, aber nicht erkannt")
			}
		})
	})
	for _, spalte := range []string{"tx_root", "pq_stempel"} {
		zurueck := func() {
			tu(`ALTER TABLE chain_blocks DROP COLUMN IF EXISTS ` + spalte)
			tu(`ALTER TABLE chain_blocks RENAME COLUMN probe_weg TO ` + spalte)
		}
		tu(`ALTER TABLE chain_blocks RENAME COLUMN ` + spalte + ` TO probe_weg`)
		umbenannt := true
		t.Cleanup(func() { // nur, wenn der Test vorher abbricht
			if umbenannt {
				zurueck()
			}
		})
		neu := &ChainState{db: cs.db}
		gelesenGehalten(t, cs.db, "chain_blocks", neu.ensureTxRootColumn)
		if neu.txRootSpalteDa.Load() {
			t.Errorf("%s nicht angelegt, gilt aber als da", spalte)
		}
		neu.ensureTxRootColumn()
		if !neu.txRootSpalteDa.Load() {
			t.Errorf("%s: zweiter Versuch ohne Erfolg", spalte)
		}
		tu(`SELECT ` + spalte + ` FROM chain_blocks LIMIT 0`) // scheitert, wenn sie fehlt
		zurueck()
		umbenannt = false
	}
}

// Jede Aenderung an einer Tabelle laeuft ueber spalten.go und sieht damit erst
// nach, ob sie noetig ist. Jede Spalte daraus steht in nachgezogen
// (TestStart_ZiehtDasSchemaNach_RealDB).
func TestSpalten_KeinAlterTableDaneben(t *testing.T) {
	erlaubt := map[string]string{
		"spalten.go":              "sieht erst nach",
		"coordinator_registry.go": "sieht selbst erst nach, mit eigener Sperrfrist",
	}
	dateien, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	gesehen, spalten := 0, 0
	aufruf := regexp.MustCompile(`palte(?:OderWarnung|Sicherstellen)\([^"]*"(\w+)", "(\w+)"`)
	for _, d := range dateien {
		if !strings.HasSuffix(d.Name(), ".go") || strings.HasSuffix(d.Name(), "_test.go") {
			continue
		}
		b, err := os.ReadFile(d.Name())
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range aufruf.FindAllStringSubmatch(string(b), -1) {
			spalten++
			if !strings.Contains(nachgezogen, "\n"+m[1]+"."+m[2]+" ") {
				t.Errorf("%s: %s.%s fehlt in nachgezogen", d.Name(), m[1], m[2])
			}
		}
		for i, zeile := range strings.Split(string(b), "\n") {
			if strings.Contains(zeile, "_ = ") && strings.Contains(zeile, "icherstellen(") {
				t.Errorf("%s:%d: Fehler verworfen: %s", d.Name(), i+1, strings.TrimSpace(zeile))
			}
			if strings.HasPrefix(strings.TrimSpace(zeile), "//") || !strings.Contains(strings.ToUpper(zeile), "ALTER TABLE") {
				continue
			}
			gesehen++
			if erlaubt[d.Name()] == "" {
				t.Errorf("%s:%d aendert eine Tabelle ohne spalten.go: %s", d.Name(), i+1, strings.TrimSpace(zeile))
			}
		}
	}
	if gesehen < 3 || spalten < 45 {
		t.Errorf("nur %d Stellen und %d Spalten gesehen, die Suche ist kaputt", gesehen, spalten)
	}
}
