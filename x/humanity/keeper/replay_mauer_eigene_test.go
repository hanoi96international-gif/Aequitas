package keeper

import (
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/lib/pq"
)

// Welche Fehler gelten als Stoerung der eigenen Datenbank (zaehlen nicht in
// die Replay-Mauer), welche koennen am Block liegen (zaehlen weiter)?
// Eingewickelt wie in sammlerSchreiben ("batch save failed: %w").
func TestEigeneDBStoerung_Arten(t *testing.T) {
	pqFehler := func(code string) error {
		return fmt.Errorf("batch save failed: %w", &pq.Error{Code: pq.ErrorCode(code)})
	}
	eigene := map[string]error{
		"Verbindung abgerissen (08006)":     pqFehler("08006"),
		"Platte voll (53100)":               pqFehler("53100"),
		"statement_timeout (57014)":         pqFehler("57014"),
		"Datenbank faehrt herunter (57P01)": pqFehler("57P01"),
		"Lesefehler der Platte (58030)":     pqFehler("58030"),
		"interner Fehler (XX000)":           pqFehler("XX000"),
		"Tabelle fehlt (42P01)":             pqFehler("42P01"),
		"keine Rechte (42501)":              pqFehler("42501"),
		"Verklemmung (40P01)":               pqFehler("40P01"),
		"Serialisierung (40001)":            pqFehler("40001"),
		"Sperre abgelaufen (55P03)":         pqFehler("55P03"),
		"driver.ErrBadConn":                 fmt.Errorf("x: %w", driver.ErrBadConn),
		"sql.ErrConnDone":                   fmt.Errorf("x: %w", sql.ErrConnDone),
		"Datenstrom abgerissen":             fmt.Errorf("x: %w", io.ErrUnexpectedEOF),
		"io.EOF":                            fmt.Errorf("x: %w", io.EOF),
		"Netzfehler":                        fmt.Errorf("x: %w", &net.OpError{Op: "read", Err: errors.New("connection reset")}),
		"keine Verbindung moeglich (08001)": pqFehler("08001"),
	}
	for name, err := range eigene {
		if !eigeneDBStoerung(err) {
			t.Errorf("%s: gilt nicht als Stoerung der eigenen Datenbank", name)
		}
	}
	// Missbrauch: Diese Fehler koennen am Block liegen. Gaelten sie als
	// eigene Stoerung, fuehrte ein Block, an dem der Knoten deterministisch
	// scheitert, nie zur Heilung.
	amBlock := map[string]error{
		"nil":                             nil,
		"Zahl zu gross (22003)":           pqFehler("22003"),
		"Text ungueltig (22P02)":          pqFehler("22P02"),
		"doppelter Schluessel (23505)":    pqFehler("23505"),
		"Transaktion abgebrochen (25P02)": pqFehler("25P02"),
		"Objekt in Benutzung (55006)":     pqFehler("55006"),
		"Versionskonflikt":                fmt.Errorf("version conflict for account(s) [0x1]: %w", errVersionConflict),
		"Fehler ohne erkennbare Art":      errors.New("etwas anderes"),
	}
	for name, err := range amBlock {
		if eigeneDBStoerung(err) {
			t.Errorf("%s: gilt als Stoerung der eigenen Datenbank und zaehlte nicht mehr in die Mauer", name)
		}
	}
}

// heilungMerken ersetzt die endgueltige Heilung durch einen Kanal.
func heilungMerken(t *testing.T) <-chan string {
	t.Helper()
	geheilt := make(chan string, 8)
	vorher := replayMauerHeilen
	replayMauerHeilen = func(_ *BlockDAG, grund string) { geheilt <- grund }
	t.Cleanup(func() { replayMauerHeilen = vorher })
	return geheilt
}

// Missbrauch (OFFEN Nr. 108): Derselbe Block scheitert immer wieder an einer
// Stoerung der eigenen Datenbank, und das Netz fuehrt ihn (vom Seed). Er
// zaehlt nicht in die Mauer, es gibt keine Heilung. Scheitert derselbe Block
// danach an einem Fehler, der am Block liegen kann, zaehlt er wie bisher, und
// an der Schwelle heilt der Knoten.
func TestReplayMauer_EigeneStoerungHeiltNicht(t *testing.T) {
	geheilt := heilungMerken(t)
	dag := newOrphanTestDAG()
	b := &Block{Hash: "seed-eigene-0123456789", Height: 30, Proposer: "0xe4c11", FromSync: true}
	eigen := fmt.Errorf("batch save failed: %w", &pq.Error{Code: "57014"})

	for i := 0; i < 3*replayMauerSchwelle; i++ {
		dag.merkeAbweisungNachFehler(b, eigen)
	}
	select {
	case g := <-geheilt:
		t.Fatalf("Heilung nach Stoerungen der eigenen Datenbank: %s", g)
	case <-time.After(300 * time.Millisecond):
	}
	dag.replayMauer.mu.Lock()
	folgen := dag.replayMauer.folgen[b.Hash]
	dag.replayMauer.mu.Unlock()
	if folgen != 0 {
		t.Errorf("folgen = %d nach Stoerungen der eigenen Datenbank, erwartet 0", folgen)
	}
	stand := dag.ReplayMauerStand()
	if stand["eigene"] != int64(3*replayMauerSchwelle) || stand["abweisungen"] != int64(3*replayMauerSchwelle) {
		t.Errorf("Stand: eigene %v, abweisungen %v; erwartet je %d", stand["eigene"], stand["abweisungen"], 3*replayMauerSchwelle)
	}

	amBlock := fmt.Errorf("batch save failed: %w", &pq.Error{Code: "22003"})
	for i := 0; i < replayMauerSchwelle; i++ {
		dag.merkeAbweisungNachFehler(b, amBlock)
	}
	select {
	case g := <-geheilt:
		if !strings.Contains(g, "#30") {
			t.Fatalf("falscher Grund: %s", g)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Block, der am Block-Fehler festsitzt und vom Seed kommt, hat keine Heilung ausgeloest")
	}
	if e := dag.ReplayMauerStand()["eigene"]; e != int64(3*replayMauerSchwelle) {
		t.Errorf("eigene = %v nach Fehlern am Block, erwartet unveraendert %d", e, 3*replayMauerSchwelle)
	}
}

// Eine Stoerung der eigenen Datenbank loescht keine Zaehlung: Zwischen zwei
// Abweisungen am Block zaehlt sie weder mit noch setzt sie zurueck.
func TestReplayMauer_EigeneStoerungLoeschtKeineZaehlung(t *testing.T) {
	heilungMerken(t)
	dag := newOrphanTestDAG()
	b := &Block{Hash: "zwischen-0123456789", Height: 31, Proposer: "0xe4c11"}
	amBlock := errors.New("etwas anderes")
	eigen := fmt.Errorf("x: %w", driver.ErrBadConn)

	for i := 0; i < replayMauerSchwelle-1; i++ {
		dag.merkeAbweisungNachFehler(b, amBlock)
	}
	dag.merkeAbweisungNachFehler(b, eigen)
	dag.replayMauer.mu.Lock()
	folgen := dag.replayMauer.folgen[b.Hash]
	dag.replayMauer.mu.Unlock()
	if folgen != replayMauerSchwelle-1 {
		t.Fatalf("folgen = %d nach einer eigenen Stoerung, erwartet unveraendert %d", folgen, replayMauerSchwelle-1)
	}
	if mauer, _ := dag.replayMauer.merkeBlockAbweisung(b.Hash, b.Height); !mauer {
		t.Fatal("die naechste Abweisung am Block erreicht die Schwelle nicht")
	}
}
