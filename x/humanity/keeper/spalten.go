package keeper

import (
	"context"
	"database/sql"
	"fmt"
)

// Nachtraeglich angelegte Spalten, Spaltentypen und der eindeutige Index auf
// bio_hash. Alles hier sieht erst nach und aendert die Tabelle nur, wenn etwas
// fehlt: ALTER TABLE und DROP INDEX brauchen die staerkste Sperre, auch wenn es
// nichts zu tun gibt. Sie warten damit auf jeden, der die Tabelle gerade
// liest, etwa eine Sicherung mit pg_dump, und halten alle auf, die nach ihnen
// kommen.
//
// Namen, Definitionen und Typen sind feste Texte aus dem Code, nie eine
// Eingabe: Postgres nimmt sie in ALTER TABLE nicht als Parameter.

// spalteSicherstellen legt tabelle.spalte mit dieser Definition an, wenn sie
// fehlt.
func spalteSicherstellen(ctx context.Context, db *sql.DB, tabelle, spalte, definition string) error {
	var da bool
	if err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM pg_attribute
		WHERE attrelid = $1::regclass AND attname = $2)`, tabelle, spalte).Scan(&da); err != nil {
		return fmt.Errorf("Spalte %s.%s: %w", tabelle, spalte, err)
	}
	if da {
		return nil
	}
	if _, err := db.ExecContext(ctx, `ALTER TABLE `+tabelle+` ADD COLUMN IF NOT EXISTS `+spalte+` `+definition); err != nil {
		return fmt.Errorf("Spalte %s.%s: %w", tabelle, spalte, err)
	}
	return nil
}

// betragSpalteSicherstellen stellt tabelle.spalte auf NUMERIC(20,6) um, wenn
// sie einen anderen Typ hat.
func betragSpalteSicherstellen(ctx context.Context, db *sql.DB, tabelle, spalte string) error {
	var typ string
	if err := db.QueryRowContext(ctx, `SELECT format_type(atttypid, atttypmod) FROM pg_attribute
		WHERE attrelid = $1::regclass AND attname = $2`, tabelle, spalte).Scan(&typ); err != nil {
		return fmt.Errorf("Typ von %s.%s: %w", tabelle, spalte, err)
	}
	if typ == "numeric(20,6)" {
		return nil
	}
	if _, err := db.ExecContext(ctx, `ALTER TABLE `+tabelle+` ALTER COLUMN `+spalte+
		` TYPE NUMERIC(20,6) USING `+spalte+`::NUMERIC(20,6)`); err != nil {
		return fmt.Errorf("Typ von %s.%s: %w", tabelle, spalte, err)
	}
	return nil
}

// bioHashIndexSicherstellen baut den eindeutigen Index auf
// bio_registrations.bio_hash neu, wenn es ihn nicht genau so gibt: eindeutig,
// gueltig und nur ueber Zeilen mit einem nicht leeren bio_hash. Eine alte
// Fassung schloss nur NULL aus, nicht die leere Zeichenkette. Den Inhalt prueft
// das nicht: Ein beschaedigter Index, den Postgres als gueltig fuehrt, bleibt,
// bis ihn jemand mit REINDEX neu baut, wie bei jedem anderen Index.
func bioHashIndexSicherstellen(ctx context.Context, db *sql.DB) error {
	var da bool
	if err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM pg_index i JOIN pg_class c ON c.oid = i.indexrelid
		WHERE i.indrelid = 'bio_registrations'::regclass AND c.relname = 'uidx_bio_registrations_bio_hash'
		  AND i.indisunique AND i.indisvalid AND pg_get_indexdef(i.indexrelid)
		      LIKE '% (bio_hash) WHERE ((bio_hash IS NOT NULL) AND (bio_hash <> ''''::text))')`).Scan(&da); err != nil {
		return fmt.Errorf("Index auf bio_hash: %w", err)
	}
	if da {
		return nil
	}
	for _, q := range []string{
		`DROP INDEX IF EXISTS uidx_bio_registrations_bio_hash`,
		`CREATE UNIQUE INDEX IF NOT EXISTS uidx_bio_registrations_bio_hash ON bio_registrations(bio_hash) WHERE bio_hash IS NOT NULL AND bio_hash != ''`,
	} {
		if _, err := db.ExecContext(ctx, q); err != nil {
			return fmt.Errorf("Index auf bio_hash: %w", err)
		}
	}
	return nil
}

// spalteOderWarnung: spalteSicherstellen; ein Fehler steht nur im Log. Fehlt
// die Spalte dann, scheitern die Abfragen, die sie brauchen.
func (cs *ChainState) spalteOderWarnung(tabelle, spalte, definition string) {
	dbWarnung(spalteSicherstellen(context.Background(), cs.db, tabelle, spalte, definition))
}

// betragSpalteOderWarnung: betragSpalteSicherstellen; ein Fehler steht nur im Log.
func (cs *ChainState) betragSpalteOderWarnung(tabelle, spalte string) {
	dbWarnung(betragSpalteSicherstellen(context.Background(), cs.db, tabelle, spalte))
}

func dbWarnung(err error) {
	if err != nil {
		fmt.Printf("[DB] ⚠ %v\n", err)
	}
}
