package keeper

import (
	"bytes"
	"database/sql"
	"errors"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

// tresorDB: die Ablage in einem eigenen, leeren Schema einer wegwerfbaren
// Datenbank, dazu eine Verbindung dorthin.
func tresorDB(t *testing.T) (quantenWDBAblage, *sql.DB) {
	t.Helper()
	if os.Getenv("DATABASE_URL") == "" {
		t.Skip("braucht DATABASE_URL (wegwerfbare lokale Datenbank)")
	}
	ziel, err := url.Parse(os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal("DATABASE_URL ist keine Adresse") // ohne den Fehler: Er nennte das Passwort
	}
	const schema = "tresor_probe"
	q := ziel.Query()
	q.Set("search_path", schema)
	ziel.RawQuery = q.Encode()
	db, err := sql.Open("postgres", ziel.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Exec(`DROP SCHEMA IF EXISTS ` + schema + ` CASCADE`); db.Close() })
	for _, s := range []string{`DROP SCHEMA IF EXISTS ` + schema + ` CASCADE`, `CREATE SCHEMA ` + schema,
		`CREATE TABLE quanten_w_tresor (k TEXT PRIMARY KEY, daten BYTEA NOT NULL)`} {
		if _, err := db.Exec(s); err != nil {
			t.Fatal(err)
		}
	}
	return quantenWDBAblage{db: db}, db
}

// Die Ablage in der Datenbank: Eine Zeile, die fehlt, ist kein Fehler; ein Fehler
// ist nie "fehlt". Haengt die Datenbank, endet das Lesen nach seiner Frist.
func TestQuantenWTresor_Ablage_RealDB(t *testing.T) {
	a, db := tresorDB(t)
	eins, zwei := strings.Repeat("1", 64), strings.Repeat("2", 64)
	if b, err := a.lesen(eins); b != nil || err != nil {
		t.Fatalf("fehlende Zeile: %v %v", b, err)
	}
	for _, z := range []struct{ k, b string }{{eins, "alt"}, {zwei, "b"}, {eins, "neu\x00\xff"}} {
		if err := a.setzen(z.k, []byte(z.b)); err != nil {
			t.Fatal(err)
		}
	}
	if b, err := a.lesen(eins); err != nil || !bytes.Equal(b, []byte("neu\x00\xff")) {
		t.Fatalf("ersetzte Zeile: %q %v", b, err)
	}
	if z := tresorZeilen(a); len(z) != 2 || string(z[eins]) != "neu\x00\xff" || string(z[zwei]) != "b" {
		t.Fatalf("alle Zeilen: %q", z)
	}
	halt, n := errors.New("halt"), 0
	if err := a.jede(func(string, []byte) error { n++; return halt }); err != halt || n != 1 {
		t.Fatalf("Abbruch: %v nach %d Zeilen", err, n)
	}
	if err := a.loeschen(eins); err != nil {
		t.Fatal(err)
	}
	if b, err := a.lesen(eins); b != nil || err != nil {
		t.Fatalf("geloeschte Zeile: %v %v", b, err)
	}

	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`LOCK TABLE quanten_w_tresor IN ACCESS EXCLUSIVE MODE`); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if b, err := a.lesen(zwei); b != nil || err == nil || time.Since(start) > 3*quantenWLesenFrist {
		t.Fatalf("gesperrte Tabelle: %q %v nach %s", b, err, time.Since(start))
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`DROP TABLE quanten_w_tresor`); err != nil {
		t.Fatal(err)
	}
	if b, err := a.lesen(zwei); b != nil || err == nil {
		t.Fatalf("ohne Tabelle: %q %v", b, err)
	}
	if err := a.jede(func(string, []byte) error { return nil }); err == nil {
		t.Fatal("ohne Tabelle: jede ohne Fehler")
	}
}
