package keeper

import (
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/lib/pq"
)

// startWarnung: was initDB meldet, wenn eine Anweisung scheitert.
var startWarnung = regexp.MustCompile(`\[DB\] (⚠|initDB warning|FATAL)`)

// startProbe legt ein eigenes, leeres Schema an und gibt eine Verbindung dorthin
// zurueck, dazu starte: ein ganzer Start des Knotens in einem eigenen Prozess
// auf diesem Schema. So zaehlt nicht, was andere Tests in der Datenbank
// gelassen haben. Im Kindprozess laeuft nur der Start.
func startProbe(t *testing.T) (db *sql.DB, starte func(name string)) {
	t.Helper()
	const kind, fertig, schema = "START_PROBE_KIND", "KIND GESTARTET", "start_probe"
	if os.Getenv(kind) == "1" {
		cs := NewChainState("unused-start-probe.json")
		dag := NewBlockchain("start-probe", cs)
		// Was sonst die API und die ersten Bloecke anlegen.
		cs.ensureGHOSTDAGColumns()
		cs.ensureReplayedColumn()
		cs.ensureTxRootColumn()
		richteProveHerkunftDBEin(cs.db)
		fmt.Printf("%s Hoehe %d\n", fertig, dag.Height())
		os.Stdout.Sync()
		os.Exit(0)
	}
	if os.Getenv("AEQUITAS_TPS_BENCH") != "1" || os.Getenv("DATABASE_URL") == "" {
		t.Skip("nur mit AEQUITAS_TPS_BENCH=1 und DATABASE_URL (eine wegwerfbare Datenbank)")
	}
	ziel, err := url.Parse(os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal("DATABASE_URL ist keine Adresse") // ohne den Fehler: Er nennte das Passwort
	}
	q := ziel.Query()
	q.Set("search_path", schema)
	ziel.RawQuery = q.Encode()
	if db, err = sql.Open("postgres", ziel.String()); err != nil {
		t.Fatal(err)
	}
	weg := func() {
		if _, err := db.Exec(`DROP SCHEMA IF EXISTS ` + schema + ` CASCADE`); err != nil {
			t.Error(err)
		}
	}
	t.Cleanup(func() { weg(); db.Close() })
	weg()
	if _, err := db.Exec(`CREATE SCHEMA ` + schema); err != nil {
		t.Fatal(err)
	}
	return db, func(name string) {
		t.Helper()
		cmd := exec.Command(os.Args[0], "-test.run=^"+t.Name()+"$")
		cmd.Env = append(os.Environ(), kind+"=1", "DATABASE_URL="+ziel.String())
		if aus, err := cmd.CombinedOutput(); err != nil || !strings.Contains(string(aus), fertig) || startWarnung.Match(aus) {
			t.Fatalf("Start %s: %v\n%s", name, err, aus)
		}
	}
}

// Eine Sicherung (pg_dump) haelt alle Tabellen mit ACCESS SHARE, bis sie fertig
// ist. Der Start des Knotens darf auf sie nicht warten: Jede Anweisung, die die
// staerkste Sperre braucht, wartete sonst bis zur Frist von fuenf Sekunden und
// hielt solange alle anderen Abfragen auf die Tabelle auf.
func TestStart_WaehrendEinerSicherung_RealDB(t *testing.T) {
	db, starte := startProbe(t)
	starte("ohne Sicherung")

	sicherung, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer sicherung.Rollback()
	var tabellen []string
	if err := sicherung.QueryRow(`SELECT array_agg(tablename) FROM pg_tables WHERE schemaname = current_schema()`).Scan(pq.Array(&tabellen)); err != nil || len(tabellen) < 30 {
		t.Fatalf("%d Tabellen: %v", len(tabellen), err)
	}
	for _, name := range tabellen {
		if _, err := sicherung.Exec(`LOCK TABLE ` + pq.QuoteIdentifier(name) + ` IN ACCESS SHARE MODE`); err != nil {
			t.Fatal(err)
		}
	}
	// Wer auf die staerkste Sperre wartet, steht in pg_locks, bis er sie hat
	// oder nach fuenf Sekunden aufgibt.
	ende, wartend := make(chan struct{}), make(chan []string, 1)
	go func() {
		gesehen := map[string]bool{}
		for {
			var q []string
			if err := db.QueryRow(`SELECT COALESCE(array_agg(a.query), '{}') FROM pg_locks l JOIN pg_stat_activity a USING (pid)
				WHERE NOT l.granted AND l.mode = 'AccessExclusiveLock' AND a.datname = current_database()`).Scan(pq.Array(&q)); err != nil {
				q = []string{err.Error()}
			}
			for _, s := range q {
				gesehen[s] = true
			}
			select {
			case <-ende:
				var alle []string
				for s := range gesehen {
					alle = append(alle, s)
				}
				sort.Strings(alle)
				wartend <- alle
				return
			case <-time.After(20 * time.Millisecond):
			}
		}
	}()
	func() {
		defer close(ende) // auch, wenn der Start scheitert
		starte("waehrend der Sicherung")
	}()
	if alle := <-wartend; len(alle) > 0 {
		t.Errorf("%d Anweisungen warten beim Start auf die Sicherung:\n%s", len(alle), strings.Join(alle, "\n"))
	}
}

// nachgezogen: jede Spalte, die der Start nachtraeglich anlegt oder umstellt,
// mit Typ, Vorgabe ("-": keine) und ob sie NULL verbietet.
const nachgezogen = `
bio_hashes.nullifier text -
bio_registrations.bio_hash text -
chain_accounts.balance numeric(20,6) 0 NOT NULL
chain_accounts.demurrage_14_day_warning_shown boolean false NOT NULL
chain_accounts.faucet_claimed boolean false NOT NULL
chain_accounts.grant_staged_rest double precision 0 NOT NULL
chain_accounts.grant_staged_until bigint 0 NOT NULL
chain_accounts.last_activity_at bigint 0 NOT NULL
chain_accounts.lebensnachweis_am bigint 0 NOT NULL
chain_accounts.liveness_renewed_at bigint 0 NOT NULL
chain_accounts.lp_shares numeric(20,6) 0 NOT NULL
chain_accounts.naechste_auftrag_nonce bigint 0 NOT NULL
chain_accounts.naechste_nonce bigint 0 NOT NULL
chain_accounts.staffel_einspruch_am bigint 0 NOT NULL
chain_accounts.tusd_balance numeric(20,6) 0 NOT NULL
chain_accounts.version bigint 0 NOT NULL
chain_accounts.wal_seq bigint 0 NOT NULL
chain_blocks.blue_score bigint 0
chain_blocks.blues text '[]'::text
chain_blocks.pq_stempel text -
chain_blocks.replayed boolean true NOT NULL
chain_blocks.selected_parent text ''::text
chain_blocks.transactions_z bytea -
chain_blocks.tx_root text -
equivocation_evidence.slash_applied boolean false NOT NULL
equivocation_evidence.strafe_offen boolean false NOT NULL
evm_mirror_sync_queue.dead boolean false NOT NULL
evm_mirror_sync_queue.next_retry_at bigint -
evm_tx_receipts.contract_addr text -
liquidity_pool.reserve_aeq numeric(20,6) 0 NOT NULL
liquidity_pool.reserve_tusd numeric(20,6) 0 NOT NULL
liquidity_pool.total_lp_shares numeric(20,6) 0 NOT NULL
pending_txs.included_at bigint 0 NOT NULL
pending_txs.included_block_hash text -
pending_txs.wal_seq bigint 0 NOT NULL
proof_server_sync_queue.dead boolean false NOT NULL
proof_server_sync_queue.next_retry_at bigint -
prove_herkunft.bescheinigung text ''::text NOT NULL
registered_nodes.blocks_produced bigint 0 NOT NULL
registered_nodes.signing_address text ''::text
validator_keys.matching_url text -
validator_keys.personhood_key text -
validator_register.ueberholt boolean false NOT NULL
validator_slots.binding_signature text ''::text
wirtschaft_unternehmen.verzeichnis text ''::text NOT NULL
`

// Der Start legt in einer leeren wie in einer alten Datenbank jede dieser
// Spalten genau so an und stellt den eindeutigen Index auf bio_hash sicher,
// auch wenn es schon Dubletten gibt: Der aelteste Eintrag bleibt.
func TestStart_ZiehtDasSchemaNach_RealDB(t *testing.T) {
	db, starte := startProbe(t)
	tu := func(q string) {
		t.Helper()
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	soll := strings.Split(strings.TrimSpace(nachgezogen), "\n")
	var spalten []string // "tabelle.spalte"
	for _, z := range soll {
		spalten = append(spalten, strings.Fields(z)[0])
	}
	pruefe := func(name string) {
		t.Helper()
		starte(name)
		var ist []string
		if err := db.QueryRow(`SELECT array_agg(c.relname || '.' || a.attname || ' ' || format_type(a.atttypid, a.atttypmod) || ' ' ||
				COALESCE(pg_get_expr(d.adbin, d.adrelid), '-') || CASE WHEN a.attnotnull THEN ' NOT NULL' ELSE '' END ORDER BY c.relname, a.attname)
			FROM pg_attribute a JOIN pg_class c ON c.oid = a.attrelid LEFT JOIN pg_attrdef d ON d.adrelid = a.attrelid AND d.adnum = a.attnum
			WHERE c.relnamespace = current_schema()::regnamespace AND c.relname || '.' || a.attname = ANY($1)`, pq.Array(spalten)).Scan(pq.Array(&ist)); err != nil {
			t.Fatal(err)
		}
		for _, z := range ist {
			if !slices.Contains(soll, z) {
				t.Errorf("%s: %s", name, z)
			}
		}
		if len(ist) != len(soll) {
			t.Errorf("%s: %d von %d Spalten", name, len(ist), len(soll))
		}
		var index string
		if err := db.QueryRow(`SELECT pg_get_indexdef(indexrelid) FROM pg_index
			WHERE indexrelid = 'uidx_bio_registrations_bio_hash'::regclass AND indisunique AND indisvalid`).Scan(&index); err != nil || !strings.HasSuffix(index, `(bio_hash) WHERE ((bio_hash IS NOT NULL) AND (bio_hash <> ''::text))`) {
			t.Errorf("%s: Index %q, %v", name, index, err)
		}
	}
	pruefe("leer")

	for _, s := range spalten {
		tabelle, spalte, _ := strings.Cut(s, ".")
		if s == "chain_accounts.balance" || tabelle == "liquidity_pool" {
			tu(`ALTER TABLE ` + tabelle + ` ALTER COLUMN ` + spalte + ` TYPE FLOAT`)
		} else {
			tu(`ALTER TABLE ` + tabelle + ` DROP COLUMN ` + spalte + ` CASCADE`)
		}
	}
	tu(`ALTER TABLE liquidity_pool DROP COLUMN total_lp_shares`)
	pruefe("ohne die Spalten")

	tu(`DROP INDEX uidx_bio_registrations_bio_hash`)
	tu(`INSERT INTO bio_registrations (commitment, wallet_address, tx_hash, bio_hash, registered_at) VALUES
		('a', 'w', 't', 'doppelt', '2026-01-03'), ('b', 'w', 't', 'doppelt', '2026-01-01'), ('c', 'w', 't', 'doppelt', '2026-01-02'),
		('d', 'w', 't', 'einzeln', '2026-01-04'), ('e', 'w', 't', '', '2026-01-05'), ('f', 'w', 't', '', '2026-01-06')`)
	pruefe("Dubletten ohne Index")
	var bleiben, gesichert string
	if err := db.QueryRow(`SELECT (SELECT string_agg(commitment, '' ORDER BY commitment) FROM bio_registrations),
		(SELECT string_agg(commitment, '' ORDER BY commitment) FROM bio_registrations_bio_hash_dedup_backup)`).Scan(&bleiben, &gesichert); err != nil || bleiben != "bdef" || gesichert != "ac" {
		t.Errorf("es bleiben %q, gesichert %q, %v", bleiben, gesichert, err)
	}
}
