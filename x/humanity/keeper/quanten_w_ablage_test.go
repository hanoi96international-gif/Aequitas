package keeper

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"errors"
	"io"
	"net"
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
	db, err := sql.Open("postgres", tresorDBAdresse(t).String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Exec(`DROP SCHEMA IF EXISTS ` + tresorSchema + ` CASCADE`); db.Close() })
	for _, s := range []string{`DROP SCHEMA IF EXISTS ` + tresorSchema + ` CASCADE`, `CREATE SCHEMA ` + tresorSchema,
		`CREATE TABLE quanten_w_tresor (k TEXT PRIMARY KEY, daten BYTEA NOT NULL)`} {
		if _, err := db.Exec(s); err != nil {
			t.Fatal(err)
		}
	}
	return quantenWDBAblage{db: db}, db
}

const tresorSchema = "tresor_probe"

func tresorDBAdresse(t *testing.T) *url.URL {
	t.Helper()
	if os.Getenv("DATABASE_URL") == "" {
		t.Skip("braucht DATABASE_URL (wegwerfbare lokale Datenbank)")
	}
	ziel, err := url.Parse(os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal("DATABASE_URL ist keine Adresse") // ohne den Fehler: Er nennte das Passwort
	}
	q := ziel.Query()
	q.Set("search_path", tresorSchema)
	ziel.RawQuery = q.Encode()
	return ziel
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
	// ersetzen nur, wenn noch die bekannte Zeile dasteht; angelegt wird nichts.
	if err := a.ersetzen(eins, sha256.Sum256([]byte("alt")), []byte("falsch")); !errors.Is(err, errQuantenWTresor) {
		t.Fatalf("andere Zeile ersetzt: %v", err)
	}
	if err := a.ersetzen(strings.Repeat("3", 64), sha256.Sum256(nil), []byte("falsch")); !errors.Is(err, errQuantenWTresor) {
		t.Fatalf("fehlende Zeile ersetzt: %v", err)
	}
	if err := a.ersetzen(eins, sha256.Sum256([]byte("neu\x00\xff")), []byte("dritte")); err != nil {
		t.Fatal(err)
	}
	// Dasselbe noch einmal: database/sql wiederholt einen Befehl nach einem Abriss.
	if err := a.ersetzen(eins, sha256.Sum256([]byte("neu\x00\xff")), []byte("dritte")); err != nil {
		t.Fatalf("Wiederholung: %v", err)
	}
	if z := tresorZeilen(a); len(z) != 2 || string(z[eins]) != "dritte" || string(z[zwei]) != "b" {
		t.Fatalf("nach dem Ersetzen: %q", z)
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

// Reisst die Verbindung, waehrend die Datenbank den Befehl noch hat, meldet die
// Ablage einen Fehler, und ausgefuehrt wird er spaeter doch. Eine Zeile, die
// inzwischen ein anderer Aufruf geschrieben hat, bleibt dann stehen.
func TestQuantenWTresor_SpaeterBefehl_RealDB(t *testing.T) {
	a, db := tresorDB(t)
	db.SetMaxOpenConns(4)
	k := strings.Repeat("4", 64)
	alt := []byte("wartend")
	for _, f := range []struct {
		name   string
		vorher []byte
		zuerst string // der andere Aufruf, noch nicht abgeschlossen
		spaet  func(quantenWDBAblage) error
	}{
		{"setzen", nil, `INSERT INTO quanten_w_tresor (k, daten) VALUES ($1, $2)`,
			func(x quantenWDBAblage) error { return x.setzen(k, []byte("spaet")) }},
		{"ersetzen", alt, `UPDATE quanten_w_tresor SET daten = $2 WHERE k = $1`,
			func(x quantenWDBAblage) error { return x.ersetzen(k, sha256.Sum256(alt), []byte("spaet")) }},
	} {
		if err := a.loeschen(k); err != nil {
			t.Fatal(err)
		}
		if f.vorher != nil {
			if err := a.setzen(k, f.vorher); err != nil {
				t.Fatal(err)
			}
		}
		tx, err := db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(f.zuerst, k, []byte("bestaetigt")); err != nil {
			t.Fatal(err)
		}
		fern, trennen := tresorDBUeber(t)
		fehler := make(chan error, 1)
		go func() { fehler <- f.spaet(fern) }()
		wartet := func() (n int) {
			if err := db.QueryRow(`SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock' AND query LIKE '%quanten_w_tresor%'`).Scan(&n); err != nil {
				t.Fatal(err)
			}
			return n
		}
		bis := func(n int) {
			for ende := time.Now().Add(20 * time.Second); wartet() != n; time.Sleep(20 * time.Millisecond) {
				if time.Now().After(ende) {
					t.Fatalf("%s: %d Befehle warten, nicht %d", f.name, wartet(), n)
				}
			}
		}
		bis(1)
		trennen()
		if err := <-fehler; err == nil || errors.Is(err, errQuantenWTresor) {
			t.Fatalf("%s: abgerissene Verbindung: %v", f.name, err)
		}
		bis(1) // die Datenbank hat den Befehl noch
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		bis(0)
		// Ausgefuehrt ist der Befehl, wenn er keine Sperre an der Tabelle mehr hat.
		sperre, err := db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := sperre.Exec(`LOCK TABLE quanten_w_tresor IN ACCESS EXCLUSIVE MODE`); err != nil {
			t.Fatal(err)
		}
		if err := sperre.Rollback(); err != nil {
			t.Fatal(err)
		}
		if b, err := a.lesen(k); err != nil || string(b) != "bestaetigt" {
			t.Fatalf("%s: nach dem spaeten Befehl steht da %q (%v)", f.name, b, err)
		}
	}
}

// tresorDBUeber: dieselbe Ablage ueber eine Leitung, die sich trennen laesst.
func tresorDBUeber(t *testing.T) (quantenWDBAblage, func()) {
	t.Helper()
	ziel := tresorDBAdresse(t)
	hinten, err := net.Dial("tcp", ziel.Host)
	if err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ziel.Host = l.Addr().String()
	db, err := sql.Open("postgres", ziel.String())
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	vorn := make(chan net.Conn, 1)
	go func() {
		c, err := l.Accept()
		l.Close() // nur eine Verbindung: Nach dem Trennen kommt keine neue zustande
		if err != nil {
			return
		}
		vorn <- c
		go io.Copy(c, hinten)
		io.Copy(hinten, c)
	}()
	t.Cleanup(func() { l.Close(); db.Close(); hinten.Close() })
	// Getrennt wird nur vorn: Die Datenbank arbeitet weiter.
	return quantenWDBAblage{db: db}, func() { (<-vorn).Close() }
}
