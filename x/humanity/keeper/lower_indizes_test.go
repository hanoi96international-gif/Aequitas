package keeper

import (
	"database/sql"
	"os"
	"strings"
	"testing"
)

// Die Nonce-Abfrage jeder Ueberweisung (LoadNonce) und die Kontoabfrage
// muessen einen Index benutzen -- sonst lesen sie die ganze Tabelle, und das
// wird mit jedem Konto des Netzes langsamer (lower_indizes.go).
func TestLowerIndizes_AbfragenBenutzenIndex_RealDB(t *testing.T) {
	truncateDistTestTables(t) // Opt-in-Tor: AEQUITAS_TPS_BENCH=1 und DATABASE_URL
	cs := testKnoten(t, "unused-lower-indizes.json")
	if !cs.useDB {
		t.Fatal("keine Datenbank")
	}
	if fehlend := cs.lowerIndizesBauen(); len(fehlend) > 0 {
		t.Fatalf("nicht gebaut: %v", fehlend)
	}
	// Zweimal ist dasselbe wie einmal (bei jedem Start aufgerufen).
	if fehlend := cs.lowerIndizesBauen(); len(fehlend) > 0 {
		t.Fatalf("zweiter Lauf: nicht gebaut: %v", fehlend)
	}

	db, err := sql.Open("postgres", os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	// Der Indexbau darf die Spalten-Migrationen nicht verdraengen (Befund
	// Pruefstand 01.10.2026: chain_blocks.blue_score fehlte, der Knoten
	// beendete sich). Nach dem Bau muessen sie da sein.
	for _, spalte := range []string{"blue_score", "selected_parent", "blues", "tx_root", "replayed"} {
		var n int
		db.QueryRow(`SELECT count(*) FROM information_schema.columns WHERE table_name = 'chain_blocks' AND column_name = $1`, spalte).Scan(&n)
		if n != 1 {
			t.Fatalf("chain_blocks.%s fehlt nach dem Indexbau", spalte)
		}
	}
	// Genug Zeilen, dass der Planer einen Index einer Tabellen-Lesung vorzieht.
	if _, err := db.Exec(`INSERT INTO evm_nonces (address, nonce)
		SELECT '0x' || lpad(to_hex(g), 40, '0'), g FROM generate_series(1, 20000) g
		ON CONFLICT DO NOTHING`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`ANALYZE evm_nonces`); err != nil {
		t.Fatal(err)
	}
	plan := func(q string, args ...interface{}) string {
		rows, err := db.Query(`EXPLAIN `+q, args...)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var b strings.Builder
		for rows.Next() {
			var z string
			rows.Scan(&z)
			b.WriteString(z + "\n")
		}
		return b.String()
	}
	p := plan(`SELECT nonce FROM evm_nonces WHERE lower(address) = $1`, "0x0000000000000000000000000000000000000abc")
	if strings.Contains(p, "Seq Scan") || !strings.Contains(p, "idx_evm_nonces_lower") {
		t.Fatalf("LoadNonce liest ohne Index:\n%s", p)
	}

	// Die unfertigen Bloecke findet der Start ueber den Teilindex, nicht durch
	// Lesen aller Bloecke.
	if _, err := db.Exec(`INSERT INTO chain_blocks (hash, height, parent_hashes, proposer, timestamp, replayed)
		SELECT 'lower-' || g, g, '[]', '', 0, g % 5000 <> 0 FROM generate_series(1, 20000) g`); err != nil {
		t.Fatal(err)
	}
	defer db.Exec(`DELETE FROM chain_blocks WHERE hash LIKE 'lower-%'`) //nolint:errcheck
	if _, err := db.Exec(`ANALYZE chain_blocks`); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{plan(unfertigeSeitenende, 0, 15000, 1000), plan(unfertigeAbfrage, 0, 15000)} {
		if strings.Contains(p, "Seq Scan") || !strings.Contains(p, "idx_chain_blocks_unfertig") {
			t.Errorf("unfertige Bloecke ohne Teilindex:\n%s", p)
		}
	}
	if offen, bis, err := cs.LoadUnreplayedBlocksFromDB(0, 15000); err != nil || len(offen) != 2 || bis != 10000 {
		t.Errorf("%d unfertige Bloecke unter 15000 bis Hoehe %d, %v; erwartet 2 bis 10000", len(offen), bis, err)
	}

	// Und dasselbe Ergebnis wie vorher: gemischt geschriebene Adresse findet
	// die klein gespeicherte Zeile.
	addr := "0x00000000000000000000000000000000000000ff"
	if got := nonceGelesen(t, cs, strings.ToUpper(addr[:2])+strings.ToUpper(addr[2:])); got != 255 {
		t.Fatalf("LoadNonce = %d, erwartet 255", got)
	}
}

// Der doppelte Index auf chain_accounts(lower(address)) wird entfernt --
// aber nur, wenn der verbleibende gueltig da ist (sonst bliebe die Tabelle
// ohne Index).
func TestLowerIndizes_DoppelterIndexNurMitErsatzEntfernt_RealDB(t *testing.T) {
	truncateDistTestTables(t)
	cs := testKnoten(t, "unused-lower-indizes-doppelt.json")
	if !cs.useDB {
		t.Fatal("keine Datenbank")
	}
	db, err := sql.Open("postgres", os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	da := func(name string) bool {
		var n int
		db.QueryRow(`SELECT count(*) FROM pg_indexes WHERE indexname = $1`, name).Scan(&n)
		return n == 1
	}
	t.Cleanup(func() {
		db.Exec(`CREATE INDEX IF NOT EXISTS idx_chain_accounts_lower_address ON chain_accounts(lower(address))`)
	})

	// Ohne Ersatz: der doppelte bleibt.
	if _, err := db.Exec(`CREATE INDEX IF NOT EXISTS idx_chain_accounts_lower ON chain_accounts(lower(address))`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`DROP INDEX IF EXISTS idx_chain_accounts_lower_address`); err != nil {
		t.Fatal(err)
	}
	cs.lowerIndizesBauen()
	if !da("idx_chain_accounts_lower") {
		t.Fatal("doppelter Index entfernt, obwohl der Ersatz fehlt")
	}

	// Mit Ersatz: der doppelte geht, der Ersatz bleibt.
	if _, err := db.Exec(`CREATE INDEX idx_chain_accounts_lower_address ON chain_accounts(lower(address))`); err != nil {
		t.Fatal(err)
	}
	cs.lowerIndizesBauen()
	if da("idx_chain_accounts_lower") || !da("idx_chain_accounts_lower_address") {
		t.Fatalf("doppelt: %v, Ersatz: %v", da("idx_chain_accounts_lower"), da("idx_chain_accounts_lower_address"))
	}
}
