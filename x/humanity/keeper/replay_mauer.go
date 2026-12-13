package keeper

import (
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/lib/pq"
)

// Wenn derselbe Block immer wieder abgewiesen wird, ist der Knoten zugemauert.
//
// # DAS BEOBACHTETE VERHALTEN
//
// Am 02.09.2026 mehrfach am PRIMARY gesehen. Beim Nachspielen scheitert eine
// einzelne Ueberweisung:
//
//	[REPLAY] ✗ Transfer 0x…->0x… 0.000010: insufficient balance
//	         (have 0.000000 after demurrage, need 0.000010) (block #5517970)
//	         — rolling back whole block
//	[REPLAY] ✗ Block #5517970 rolled back due to a genuine state-inconsistency
//	         failure — block rejected
//
// Einmal beobachtet mit 3.525 Transaktionen im Block, verworfen wegen einer.
//
// # WARUM DAS NICHT VON SELBST HEILT
//
// Mit dem verworfenen Block fehlen dessen Gutschriften dauerhaft. Jeder
// spaetere Block, der dieselben Konten beruehrt, scheitert damit ebenso -- der
// Knoten wiederholt die Abweisung endlos, sammelt Waisen (61 gesehen) und
// faellt weiter zurueck (1.425 Bloecke). Er kann sich nicht selbst
// herausarbeiten; nur ein Resync bringt ihn zurueck.
//
// Die vorhandenen Waechter merken das erst spaet: die Aushunger-Erkennung
// braucht 5 Minuten, der Divergenz-Vergleich schaltete sich bei
// Tip-Fragmentierung ganz ab, und die Resync-Sperre stand auf 30 Minuten. Am
// Primary, der Website und Explorer traegt, ist das viel zu lang.
//
// # WARUM ERST BEI WIEDERHOLUNG
//
// Eine EINZELNE Abweisung ist kein Beweis: sie kann ein echt ungueltiger Block
// eines fehlerhaften oder boesartigen Peers sein, und den zu verwerfen ist
// genau richtig -- daraufhin den eigenen Zustand wegzuwerfen waere ein
// Angriffsweg. Dreimal DERSELBE Block heisst dagegen, dass der Knoten an ihm
// nicht vorbeikommt.
//
// # WARUM JE BLOCK UND NUR MIT BELEG (Pruefung 16.10.2026)
//
// Bis dahin zaehlte die Mauer je HOEHE, paketweit, und loeste bei drei
// Abweisungen ohne weiteren Beleg die endgueltige Heilung samt os.Exit aus
// (autoheal.go). Das liess sich von aussen ausloesen:
//
//   - Ein zugelassener, boesartiger Erzeuger schob drei verschiedene
//     ungueltige Bloecke derselben Hoehe -- drei Abweisungen, Heilung.
//   - Steckt der Knoten ohnehin (kein Block gelingt, also keine Ruecksetzung),
//     genuegte jede dritte Abweisung irgendeines Blocks dieser Hoehe -- auch
//     eines Blocks, den nur der Angreifer fuehrt.
//
// Die Heilung ersetzt den Zustand aus dem Snapshot und startet den Knoten neu,
// alle autoHealFailedResyncRetry (3 min) wieder -- ein Erzeuger konnte damit
// jeden Knoten dauerhaft in den Neustart treiben.
//
// Darum jetzt zweierlei:
//
//  1. Gezaehlt wird je Block-Hash (hoechstens replayMauerMaxBloecke Eintraege
//     je Knoten). Verschiedene Bloecke derselben Hoehe summieren sich nicht.
//  2. Die Wiederholung allein beweist nur, dass DIESER Knoten den Block nicht
//     annimmt -- nicht, dass das Netz ihn angenommen hat. Geheilt wird nur
//     mit Beleg, dass der Block kanonisch ist (mauerBelegt):
//     - er kam per HTTP-Sync von einem eingetragenen Seed (FromSync): der
//     Seed fuehrt ihn in seiner eigenen Kette, oder
//     - eine Waise eines ANDEREN Erzeugers wartet auf ihn: ein zweiter,
//     zugelassener Erzeuger hat ihn nachgespielt und darauf gebaut.
//     Waisen entstehen erst hinter Signatur-, Erzeuger-, Finalitaets- und
//     Sperrpruefung; die Unterschrift eines fremden Erzeugers kann der
//     Angreifer nicht faelschen.
//     Ohne Beleg bleibt es bei der Abweisung; die uebrigen Waechter
//     (Aushunger-Erkennung, Divergenz-Vergleich) bleiben zustaendig.
//
// Die Zaehlung wird bei jedem erfolgreichen Nachspielen zurueckgesetzt -- sie
// misst ausschliesslich das Feststecken.
//
// # STOERUNGEN DER EIGENEN DATENBANK ZAEHLEN NICHT
//
// Scheitert das Nachspielen am Schreiben der gesammelten Konten oder am Lesen
// der Schluessel der Wurzel, weil die eigene Datenbank gestoert ist
// (eigeneDBStoerung: Verbindung weg, Platte voll, Frist abgelaufen, ...), war
// der Block nicht falsch, und eine Heilung hilft nicht: Sie schreibt in
// dieselbe Datenbank. Solche Abweisungen zaehlen nur in abweisungen und
// eigeneStoerungen, nie in folgen (merkeAbweisungNachFehler). Fehler, die am
// Block liegen koennen, zaehlen weiter wie jede andere Abweisung.
const replayMauerSchwelle = 3

// replayMauerMaxBloecke begrenzt die Zaehlung je Knoten. Ist sie voll, faellt
// der Eintrag mit der kleinsten Zahl heraus -- ein festsitzender Block, der
// schon nahe an der Schwelle steht, wird von neuen Eintraegen nicht verdraengt.
const replayMauerMaxBloecke = 64

type replayMauer struct {
	mu     sync.Mutex
	folgen map[string]int // Block-Hash -> Abweisungen seit dem letzten Erfolg
	// Fuer die Anzeige: der zuletzt abgewiesene Block.
	letzteHoehe  int64
	letzteFolgen int
	// abgewehrt: Schwelle erreicht, aber ohne Beleg -- keine Heilung. Bleibt
	// ueber Erfolge hinweg stehen; steigt er, schiebt jemand Bloecke, die
	// nur dieser Knoten nicht annimmt.
	abgewehrt atomic.Int64
	// abweisungen: alle Abweisungen seit dem Start, nie zurueckgesetzt.
	abweisungen atomic.Int64
	// eigeneStoerungen: die Abweisungen darunter, die eine Stoerung der
	// eigenen Datenbank ausloeste (merkeEigeneStoerung). Nie zurueckgesetzt.
	eigeneStoerungen atomic.Int64
}

// merkeBlockAbweisung zaehlt eine Abweisung dieses Blocks und meldet, ob er
// die Schwelle erreicht hat. Rein rechnerisch, keine Sperre ausser der
// eigenen -- der Aufrufer haelt die globale Zustandssperre, dort darf nichts
// Schweres passieren.
func (m *replayMauer) merkeBlockAbweisung(hash string, hoehe int64) (mauer bool, folgen int) {
	m.abweisungen.Add(1)
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.folgen == nil {
		m.folgen = make(map[string]int)
	}
	if _, bekannt := m.folgen[hash]; !bekannt && len(m.folgen) >= replayMauerMaxBloecke {
		kleinster, kleinsteZahl := "", int(^uint(0)>>1)
		for h, f := range m.folgen {
			if f < kleinsteZahl || (f == kleinsteZahl && h < kleinster) {
				kleinster, kleinsteZahl = h, f
			}
		}
		delete(m.folgen, kleinster)
	}
	m.folgen[hash]++
	folgen = m.folgen[hash]
	m.letzteHoehe, m.letzteFolgen = hoehe, folgen
	return folgen >= replayMauerSchwelle, folgen
}

// merkeEigeneStoerung zaehlt eine Abweisung wegen einer Stoerung der eigenen
// Datenbank (eigeneDBStoerung) in abweisungen und eigeneStoerungen, nicht in
// folgen: Sie fuehrt nie zur Schwelle und loescht keine Zaehlung.
func (m *replayMauer) merkeEigeneStoerung() {
	m.abweisungen.Add(1)
	m.eigeneStoerungen.Add(1)
}

// eigeneDBStoerung meldet, ob err eine Stoerung der eigenen Datenbank ist, die
// nichts ueber den Block sagt:
//   - die Verbindung: SQLSTATE-Klasse 08, dazu driver.ErrBadConn,
//     sql.ErrConnDone, ein abgerissener Datenstrom (io.EOF,
//     io.ErrUnexpectedEOF) und jeder Netzfehler (net.Error);
//   - fehlende Ressourcen (53, etwa volle Platte, kein Speicher, zu viele
//     Verbindungen);
//   - ein Abbruch durch Frist oder Betreiber (57, darunter statement_timeout
//     und das Herunterfahren der Datenbank);
//   - ein Fehler des Systems (58, etwa ein Lesefehler der Platte) und ein
//     interner Fehler der Datenbank (XX);
//   - Schema oder Rechte der eigenen Datenbank (42, etwa eine fehlende
//     Tabelle oder fehlende Rechte): Die Anweisungen sind fester Text, ein
//     Block setzt nur Parameter;
//   - ein Abbruch wegen Verklemmung oder Serialisierung (40) und eine
//     abgelaufene Sperre (55P03).
//
// Alles andere gilt als moeglich vom Block verursacht: Datenfehler (22),
// verletzte Bedingungen (23), eine schon abgebrochene Transaktion (25P02; die
// Anweisung davor kann am Block gescheitert sein), ein Versionskonflikt
// zwischen Speicher und Datenbank (errVersionConflict; den behebt eine
// Heilung) und jeder Fehler, dessen Art sich nicht erkennen laesst.
func eigeneDBStoerung(err error) bool {
	if err == nil {
		return false
	}
	var pqErr *pq.Error
	if errors.As(err, &pqErr) {
		switch pqErr.Code.Class() {
		case "08", "40", "42", "53", "57", "58", "XX":
			return true
		}
		return pqErr.Code == "55P03"
	}
	for _, ziel := range []error{driver.ErrBadConn, sql.ErrConnDone, io.EOF, io.ErrUnexpectedEOF} {
		if errors.Is(err, ziel) {
			return true
		}
	}
	var netErr net.Error
	return errors.As(err, &netErr)
}

// merkeAbweisungNachFehler zaehlt einen Block, den beim Nachspielen ein Fehler
// beim Schreiben der gesammelten Konten oder beim Lesen der Schluessel der
// Wurzel abwies. Eine Stoerung der eigenen Datenbank (eigeneDBStoerung) zaehlt
// nicht in die Mauer (merkeEigeneStoerung); jeder andere Fehler zaehlt wie jede
// andere Abweisung (merkeBlockAbweisung, an der Schwelle loeseHeilungAus). Der
// Aufrufer haelt die globale Zustandssperre; hier passiert nichts Schweres.
func (dag *BlockDAG) merkeAbweisungNachFehler(block *Block, err error) {
	if eigeneDBStoerung(err) {
		dag.replayMauer.merkeEigeneStoerung()
		fmt.Printf("[REPLAY] Block #%d: Stoerung der eigenen Datenbank -- zaehlt nicht in die Replay-Mauer\n", block.Height)
		return
	}
	if mauer, folgen := dag.replayMauer.merkeBlockAbweisung(block.Hash, block.Height); mauer {
		dag.loeseHeilungAus(block, folgen)
	}
}

// merkeBlockErfolg loescht die Zaehlung -- der Knoten kommt voran.
func (m *replayMauer) merkeBlockErfolg() {
	m.mu.Lock()
	if len(m.folgen) != 0 || m.letzteFolgen != 0 {
		m.folgen = nil
		m.letzteHoehe, m.letzteFolgen = 0, 0
	}
	m.mu.Unlock()
}

// ReplayMauerStand zeigt den Zaehler in /api/health/combined.
func (dag *BlockDAG) ReplayMauerStand() map[string]interface{} {
	var h, abgewehrt, abweisungen, eigene int64
	var f, n int
	if dag != nil {
		abgewehrt = dag.replayMauer.abgewehrt.Load()
		abweisungen = dag.replayMauer.abweisungen.Load()
		eigene = dag.replayMauer.eigeneStoerungen.Load()
		dag.replayMauer.mu.Lock()
		h, f, n = dag.replayMauer.letzteHoehe, dag.replayMauer.letzteFolgen, len(dag.replayMauer.folgen)
		dag.replayMauer.mu.Unlock()
	}
	return map[string]interface{}{
		"hoehe":       h,
		"folgen":      f,
		"bloecke":     n,
		"schwelle":    replayMauerSchwelle,
		"abgewehrt":   abgewehrt,
		"abweisungen": abweisungen,
		"eigene":      eigene,
		"bedeutung": "Wie oft derselbe Block (hoehe = zuletzt abgewiesener) seit dem letzten Erfolg " +
			"beim Nachspielen abgewiesen wurde. Ab der Schwelle -- und nur mit Beleg, dass der Block " +
			"kanonisch ist (vom Seed oder von einem anderen Erzeuger bebaut) -- loest der Knoten die " +
			"Heilung selbst aus. folgen>0 heisst: er kommt gerade nicht weiter. abgewehrt zaehlt " +
			"Bloecke an der Schwelle ohne diesen Beleg (keine Heilung) -- steigt er, schiebt ein Erzeuger " +
			"Bloecke, die das Netz nicht fuehrt. eigene zaehlt Abweisungen wegen einer Stoerung der eigenen " +
			"Datenbank; sie zaehlen nicht in folgen",
	}
}

// mauerBelegt: haelt das Netz diesen Block fuer kanonisch? Siehe oben. Nimmt
// orphansMu -- nur ausserhalb der Zustandssperre aufrufen.
func (dag *BlockDAG) mauerBelegt(b *Block) (bool, string) {
	if b.FromSync {
		return true, "vom Seed per Sync geliefert"
	}
	dag.orphansMu.Lock()
	defer dag.orphansMu.Unlock()
	for _, w := range dag.orphans[b.Hash] {
		if w != nil && !strings.EqualFold(w.Proposer, b.Proposer) {
			return true, fmt.Sprintf("Waise #%d von %s wartet darauf", w.Height, kurzAdresse(w.Proposer))
		}
	}
	return false, ""
}

// loeseHeilungAus prueft den Beleg und startet die Selbstheilung -- beides
// ausserhalb der gehaltenen Sperre.
func (dag *BlockDAG) loeseHeilungAus(b *Block, folgen int) {
	hoehe, hash, erzeuger := b.Height, b.Hash, b.Proposer
	SafeGoroutine("replayMauerHeilung", func() {
		belegt, beleg := dag.mauerBelegt(b)
		if !belegt {
			dag.replayMauer.abgewehrt.Add(1)
			fmt.Printf("[REPLAY] Block #%d (%s...) von %s %d-mal abgewiesen, aber ohne Beleg, dass das Netz "+
				"ihn fuehrt -- keine Heilung, der Block bleibt abgewiesen\n",
				hoehe, hash[:min(16, len(hash))], kurzAdresse(erzeuger), folgen)
			return
		}
		grund := fmt.Sprintf("block #%d rejected %d times in a row on replay (%s) — this node cannot "+
			"get past it and will not recover on its own", hoehe, folgen, beleg)
		fmt.Printf("[REPLAY] ⛑ %s — triggering self-heal\n", grund)
		// Endgueltig: derselbe Block scheitert deterministisch, kein Zuwarten
		// aendert daran etwas. Die lange Sperre haette hier nur den Stillstand
		// verlaengert -- am 02.09.2026 live um 17 Minuten.
		replayMauerHeilen(dag, grund)
	})
}

// replayMauerHeilen: die endgueltige Heilung. Variable nur, damit Tests den
// os.Exit am Ende durch einen Zaehler ersetzen koennen.
var replayMauerHeilen = func(dag *BlockDAG, grund string) {
	dag.triggerAutoResyncEndgueltig(grund)
}
