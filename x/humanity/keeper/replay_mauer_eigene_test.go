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

// Missbrauch (OFFEN Nr. 108): Derselbe Block scheitert wiederholt an einer
// Stoerung der eigenen Datenbank, und das Netz fuehrt ihn (vom Seed). Unter
// replayMauerEigeneSchwelle zaehlt er nicht in die Mauer, es gibt keine
// Heilung. Scheitert derselbe Block danach an einem Fehler, der am Block
// liegen kann, zaehlt er wie bisher, und an der Schwelle heilt der Knoten.
func TestReplayMauer_EigeneStoerungHeiltNicht(t *testing.T) {
	geheilt := heilungMerken(t)
	dag := newOrphanTestDAG()
	b := &Block{Hash: "seed-eigene-0123456789", Height: 30, Proposer: "0xe4c11", FromSync: true}
	eigen := fmt.Errorf("batch save failed: %w", &pq.Error{Code: "57014"})

	const unter = replayMauerEigeneSchwelle - 1
	if unter < 3*replayMauerSchwelle {
		t.Fatalf("replayMauerEigeneSchwelle %d: unter ihr muessen mehr als %d Stoerungen liegen", replayMauerEigeneSchwelle, 3*replayMauerSchwelle)
	}
	for i := 0; i < unter; i++ {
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
	if stand["eigene"] != int64(unter) || stand["abweisungen"] != int64(unter) {
		t.Errorf("Stand: eigene %v, abweisungen %v; erwartet je %d", stand["eigene"], stand["abweisungen"], unter)
	}
	if stand["eigene_folgen"] != unter || stand["eigene_hoehe"] != int64(30) || stand["folgen"] != 0 {
		t.Errorf("Stand: eigene_folgen %v, eigene_hoehe %v, folgen %v; erwartet %d, 30, 0", stand["eigene_folgen"], stand["eigene_hoehe"], stand["folgen"], unter)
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
	if e := dag.ReplayMauerStand()["eigene"]; e != int64(unter) {
		t.Errorf("eigene = %v nach Fehlern am Block, erwartet unveraendert %d", e, unter)
	}
}

// Die Schwelle fuer eigene Stoerungen liegt ueber der Schwelle der Mauer
// (eine kurze Stoerung heilt nicht) und ist klein genug, dass ein Knoten, der
// an derselben Stoerung desselben Blocks festsitzt, mit der Wartezeit
// zwischen den Versuchen (replayBackoffFor) nach hoechstens 15 Minuten die
// Heilung erreicht (H2 der Nachpruefung von #814). Eine sehr grosse Schwelle
// hoebe die Behebung von B1 auf.
func TestReplayMauer_EigeneSchwelleIstBegrenzt(t *testing.T) {
	if replayMauerEigeneSchwelle <= replayMauerSchwelle || replayMauerEigeneSchwelle > 20 {
		t.Fatalf("replayMauerEigeneSchwelle = %d, erwartet ueber %d und hoechstens 20", replayMauerEigeneSchwelle, replayMauerSchwelle)
	}
	var bisHeilung time.Duration
	for n := 1; n < replayMauerEigeneSchwelle+replayMauerSchwelle-1; n++ {
		bisHeilung += replayBackoffFor(n)
	}
	if bisHeilung > 15*time.Minute {
		t.Fatalf("Wartezeit bis zur Heilung %v, erwartet hoechstens 15 min", bisHeilung)
	}
	if bisHeilung < time.Minute {
		t.Fatalf("Wartezeit bis zur Heilung %v: eine kurze Stoerung der Datenbank loeste schon eine Heilung aus", bisHeilung)
	}
}

// Missbrauch (B1 der Pruefung von #814): Derselbe Block loest bei jedem
// Versuch dieselbe Stoerung der eigenen Datenbank aus (etwa 57014 beim
// Schreiben sehr vieler Konten), und das Netz fuehrt ihn. Ab der
// replayMauerEigeneSchwelle-ten Stoerung zaehlt jede weitere als Abweisung,
// und nach replayMauerSchwelle davon heilt der Knoten. Ohne Grenze heilte er
// nie. Der Stand zeigt das Feststecken an der eigenen Datenbank.
func TestReplayMauer_EigeneStoerungZaehltAbEigenerSchwelle(t *testing.T) {
	geheilt := heilungMerken(t)
	dag := newOrphanTestDAG()
	b := &Block{Hash: "seed-gross-0123456789", Height: 40, Proposer: "0xe4c11", FromSync: true}
	eigen := fmt.Errorf("batch save failed: %w", &pq.Error{Code: "57014"})

	for i := 1; i < replayMauerEigeneSchwelle; i++ {
		dag.merkeAbweisungNachFehler(b, eigen)
	}
	if s := dag.ReplayMauerStand(); s["folgen"] != 0 || s["eigene_folgen"] != replayMauerEigeneSchwelle-1 {
		t.Fatalf("vor der Schwelle: folgen %v, eigene_folgen %v; erwartet 0, %d", s["folgen"], s["eigene_folgen"], replayMauerEigeneSchwelle-1)
	}
	for i := 0; i < replayMauerSchwelle-1; i++ {
		dag.merkeAbweisungNachFehler(b, eigen)
	}
	select {
	case g := <-geheilt:
		t.Fatalf("Heilung vor der Schwelle der Mauer: %s", g)
	case <-time.After(300 * time.Millisecond):
	}
	if s := dag.ReplayMauerStand(); s["folgen"] != replayMauerSchwelle-1 {
		t.Fatalf("folgen = %v, erwartet %d", s["folgen"], replayMauerSchwelle-1)
	}
	dag.merkeAbweisungNachFehler(b, eigen)
	select {
	case g := <-geheilt:
		if !strings.Contains(g, "#40") {
			t.Fatalf("falscher Grund: %s", g)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Block, der jedes Mal an derselben Stoerung der eigenen Datenbank scheitert und vom Seed kommt, hat nie eine Heilung ausgeloest")
	}
	gesamt := int64(replayMauerEigeneSchwelle + replayMauerSchwelle - 1)
	s := dag.ReplayMauerStand()
	if s["abweisungen"] != gesamt || s["eigene"] != gesamt {
		t.Errorf("abweisungen %v, eigene %v; erwartet je %d (keine doppelte Zaehlung)", s["abweisungen"], s["eigene"], gesamt)
	}
}

// Ohne Beleg, dass das Netz den Block fuehrt, heilt auch eine wiederkehrende
// eigene Stoerung nicht: Der Block bleibt abgewiesen, abgewehrt steigt.
func TestReplayMauer_EigeneStoerungOhneBelegHeiltNicht(t *testing.T) {
	geheilt := heilungMerken(t)
	dag := newOrphanTestDAG()
	b := &Block{Hash: "fremd-gross-0123456789", Height: 41, Proposer: "0xbad"}
	eigen := fmt.Errorf("batch save failed: %w", &pq.Error{Code: "53200"})
	for i := 0; i < replayMauerEigeneSchwelle+replayMauerSchwelle-1; i++ {
		dag.merkeAbweisungNachFehler(b, eigen)
	}
	frist := time.Now().Add(5 * time.Second)
	for dag.replayMauer.abgewehrt.Load() == 0 && time.Now().Before(frist) {
		time.Sleep(10 * time.Millisecond)
	}
	if a := dag.replayMauer.abgewehrt.Load(); a != 1 {
		t.Fatalf("abgewehrt = %d, erwartet 1", a)
	}
	select {
	case g := <-geheilt:
		t.Fatalf("Heilung ohne Beleg: %s", g)
	case <-time.After(300 * time.Millisecond):
	}
}

// Die eigenen Stoerungen zaehlen je Block und seit dem letzten Erfolg:
// Stoerungen verschiedener Bloecke summieren sich nicht, ein Erfolg setzt
// zurueck, und die Zaehlung bleibt auf replayMauerMaxBloecke Eintraege
// begrenzt, ohne einen Block nahe der Schwelle zu verdraengen.
func TestReplayMauer_EigeneStoerungJeBlockUndBegrenzt(t *testing.T) {
	heilungMerken(t)
	dag := newOrphanTestDAG()
	eigen := fmt.Errorf("x: %w", driver.ErrBadConn)
	a := &Block{Hash: "a-0123456789", Height: 50, FromSync: true}
	b := &Block{Hash: "b-0123456789", Height: 51, FromSync: true}
	for i := 1; i < replayMauerEigeneSchwelle; i++ {
		dag.merkeAbweisungNachFehler(a, eigen)
		dag.merkeAbweisungNachFehler(b, eigen)
	}
	dag.replayMauer.mu.Lock()
	n := len(dag.replayMauer.folgen)
	dag.replayMauer.mu.Unlock()
	if n != 0 {
		t.Fatalf("Stoerungen zweier Bloecke haben sich summiert: %d Bloecke in folgen", n)
	}

	dag.replayMauer.merkeBlockErfolg()
	if s := dag.ReplayMauerStand(); s["eigene_folgen"] != 0 || s["eigene_hoehe"] != int64(0) {
		t.Fatalf("nach einem Erfolg: eigene_folgen %v, eigene_hoehe %v; erwartet 0", s["eigene_folgen"], s["eigene_hoehe"])
	}
	for i := 1; i < replayMauerEigeneSchwelle; i++ {
		dag.merkeAbweisungNachFehler(a, eigen)
	}
	for i := 0; i < 2*replayMauerMaxBloecke; i++ {
		dag.merkeAbweisungNachFehler(&Block{Hash: fmt.Sprintf("neu-%04d", i), Height: int64(100 + i)}, eigen)
	}
	dag.replayMauer.mu.Lock()
	n, nahe := len(dag.replayMauer.eigeneFolgen), dag.replayMauer.eigeneFolgen[a.Hash]
	f := len(dag.replayMauer.folgen)
	dag.replayMauer.mu.Unlock()
	if n > replayMauerMaxBloecke {
		t.Errorf("eigeneFolgen hat %d Eintraege, Grenze %d", n, replayMauerMaxBloecke)
	}
	if nahe != replayMauerEigeneSchwelle-1 {
		t.Errorf("Block nahe der Schwelle verdraengt oder zurueckgesetzt: %d, erwartet %d", nahe, replayMauerEigeneSchwelle-1)
	}
	if f != 0 {
		t.Errorf("folgen hat %d Eintraege nach einzelnen Stoerungen, erwartet 0", f)
	}
	dag.merkeAbweisungNachFehler(a, eigen)
	dag.replayMauer.mu.Lock()
	fa := dag.replayMauer.folgen[a.Hash]
	dag.replayMauer.mu.Unlock()
	if fa != 1 {
		t.Errorf("die %d. Stoerung des Blocks nahe der Schwelle zaehlt nicht: folgen %d", replayMauerEigeneSchwelle, fa)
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
