package keeper

import (
	"context"
	"strings"
	"testing"
	"time"
)

// OFFEN Nr. 142 (Pruefung von #821, Hinweis H1): replayTransactions schrieb
// das Ergebnis des StateRoot-Vergleichs in die Zaehler, bevor es den Kopf
// markierte und festschrieb. Rollte der Block danach zurueck (Kopf fehlt
// beim Markieren, ein Commit, der nichts festschrieb), blieben die Zaehler
// stehen, und der naechste Versuch zaehlte denselben Block noch einmal. Bei
// Gleichheit loeschte schon der gescheiterte Versuch die Zaehler des
// Erzeugers. Jetzt zaehlt replayTransactions erst nach dem Commit
// (stateRootZaehlen).

const srTestErzeuger = "0x000000000000000000000000000000000000C142"

// srStand: was der StateRoot-Vergleich fuer einen Erzeuger gezaehlt hat.
type srStand struct {
	alle, echt, geschwister int
	vergleiche, abweichend  uint64
	gleich                  uint64
	fehlschlaege            int // Lauf des Erzeugers in der Sicherung
	letzterAbweichender     string
}

func srStandLesen(dag *BlockDAG, erzeuger string) srStand {
	var s srStand
	dag.stateRootMismatchesMu.Lock()
	s.alle = dag.stateRootMismatches[erzeuger]
	s.echt = dag.stateRootEcht[erzeuger]
	s.geschwister = dag.stateRootGeschwister[erzeuger]
	dag.stateRootMismatchesMu.Unlock()
	dag.srBeobachtung.mu.Lock()
	if b := dag.srBeobachtung.je[stateRootSchluessel(erzeuger)]; b != nil {
		s.vergleiche, s.abweichend, s.gleich = b.Vergleiche, b.Abweichend, b.Gleich
	}
	dag.srBeobachtung.mu.Unlock()
	dag.proposerBreaker.mu.Lock()
	s.fehlschlaege = dag.proposerBreaker.failRun[strings.ToLower(erzeuger)]
	dag.proposerBreaker.mu.Unlock()
	dag.replayMismatchMu.Lock()
	s.letzterAbweichender = dag.lastReplayMismatchHash
	dag.replayMismatchMu.Unlock()
	return s
}

// srTestAufbau: ein Knoten mit Datenbank, ein Sender mit 100 AEQ und ein DAG,
// der Bloecke auf ihm nachspielt.
func srTestAufbau(t *testing.T, datei string, nr int) (*ChainState, *BlockDAG, string, string) {
	t.Helper()
	truncateDistTestTables(t)
	cs := testKnoten(t, datei)
	if !cs.useDB {
		t.Fatal("keine Datenbank")
	}
	sender, empfaenger := distTestAddr(nr), distTestAddr(nr+1)
	cs.mu.Lock()
	if err := cs.saveAccountToDB(&AccountState{Address: sender, Balance: NewDecimal(100)}); err != nil {
		cs.mu.Unlock()
		t.Fatal(err)
	}
	cs.mu.Unlock()
	return cs, nachspielDAG(cs), sender, empfaenger
}

// MISSBRAUCH: Ein Block mit falscher StateRoot, dessen Kopf beim Markieren
// fehlt (eine erste Zustellung hat ihn geloescht, Nr. 141), rollt zurueck.
// Gezaehlt wird nichts: keine Abweichung, kein Eintrag in der Beobachtung,
// kein Fehlschlag in der Sicherung des Erzeugers. Erneut zugestellt (Kopf
// wieder da) zaehlt derselbe Block genau einmal.
func TestNachspielen_KopfFehltZaehltStateRootNicht_RealDB(t *testing.T) {
	cs, dag, sender, empfaenger := srTestAufbau(t, "unused-sr-kopf-fehlt-test.json", 361)
	block := &Block{Height: 1, Hash: "sr-kopf-fehlt-" + time.Now().Format("150405.000000000"),
		Proposer: srTestErzeuger, StateRoot: "falsche-wurzel",
		Transactions: []Transaction{{Type: "transfer", Wallet: sender, To: empfaenger, Amount: 10}}}
	kopfWegNachTest(t, cs, block.Hash)
	code, _ := neustartMerken(t, cs)

	if err := cs.SaveBlockToDB(block, false); err != nil {
		t.Fatal(err)
	}
	block.kopfGespeichert = true
	if err := cs.DeleteBlockFromDB(block.Hash); err != nil {
		t.Fatal(err)
	}
	if dag.replayTransactions(block, false) {
		t.Fatal("Testaufbau: Block ohne Kopf als nachgespielt gemeldet")
	}
	if *code != -1 {
		t.Fatalf("Neustart (Code %d)", *code)
	}
	if s := srStandLesen(dag, srTestErzeuger); s != (srStand{}) {
		t.Fatalf("zurueckgerollter Block hat gezaehlt: %+v", s)
	}

	if err := cs.SaveBlockToDB(block, false); err != nil {
		t.Fatal(err)
	}
	dag.replayFailures = make(map[string]replayFailureState)
	if !dag.replayTransactions(block, false) {
		t.Fatal("mit Kopf nicht nachgespielt")
	}
	s := srStandLesen(dag, srTestErzeuger)
	if s.alle != 1 || s.echt+s.geschwister != 1 || s.vergleiche != 1 || s.abweichend != 1 || s.fehlschlaege != 1 || s.letzterAbweichender != block.Hash {
		t.Fatalf("festgeschriebener Block soll genau einmal zaehlen: %+v", s)
	}
	if *code != -1 {
		t.Fatalf("Neustart (Code %d)", *code)
	}
}

// MISSBRAUCH: Ein Block mit falscher StateRoot, dessen Commit nichts
// festschreibt (das Markieren scheitert in der Transaktion, lib/pq meldet
// ErrInFailedTransaction), rollt zurueck und zaehlt in der Replay-Mauer wie
// bisher, aber nicht im StateRoot-Vergleich.
func TestNachspielen_NichtsFestgeschriebenZaehltStateRootNicht_RealDB(t *testing.T) {
	cs, dag, sender, empfaenger := srTestAufbau(t, "unused-sr-nichts-fest-test.json", 363)
	block := &Block{Height: 1, Hash: "sr-nichts-fest-" + time.Now().Format("150405.000000000"),
		Proposer: srTestErzeuger, StateRoot: "falsche-wurzel",
		Transactions: []Transaction{{Type: "transfer", Wallet: sender, To: empfaenger, Amount: 10}}}
	code, _ := neustartMerken(t, cs)
	chainBlocksSperren(t, cs)

	if dag.replayTransactions(block, false) {
		t.Fatal("Testaufbau: Block als nachgespielt gemeldet, obwohl sein Commit nichts festschrieb")
	}
	if *code != -1 {
		t.Fatalf("Neustart (Code %d)", *code)
	}
	if n := dag.replayMauer.abweisungen.Load(); n != 1 {
		t.Fatalf("Testaufbau: Replay-Mauer zaehlt %d Abweisungen, erwartet eine (errNichtFestgeschrieben)", n)
	}
	kontoNichtInDB(t, cs, empfaenger)
	if s := srStandLesen(dag, srTestErzeuger); s != (srStand{}) {
		t.Fatalf("Block, dessen Commit nichts festschrieb, hat gezaehlt: %+v", s)
	}
}

// MISSBRAUCH bei Gleichheit: Die Zaehler eines Erzeugers stehen (frueher
// abgewichen). Ein Block von ihm mit passender StateRoot, dessen Kopf beim
// Markieren fehlt, rollt zurueck und loescht sie nicht. Erst der
// festgeschriebene Block loescht sie und zaehlt den Treffer.
func TestNachspielen_KopfFehltLoeschtStateRootZaehlerNicht_RealDB(t *testing.T) {
	cs, dag, _, _ := srTestAufbau(t, "unused-sr-gleich-test.json", 365)
	jetzt := time.Now().Unix()
	dag.stateRootMismatchesMu.Lock()
	dag.stateRootMismatches[srTestErzeuger] = 3
	dag.stateRootMismatchLastAt[srTestErzeuger] = jetzt
	dag.stateRootEcht = map[string]int{srTestErzeuger: 3}
	dag.stateRootEchtLastAt = map[string]int64{srTestErzeuger: jetzt}
	dag.stateRootMismatchesMu.Unlock()

	// Ein Block ohne Transaktionen aendert den Zustand nicht: Seine passende
	// StateRoot ist die von jetzt.
	cs.mu.Lock()
	ubi, _, err := cs.getConfigValueExistsCtx(context.Background(), "last_ubi_at")
	var cp string
	if err == nil {
		cp, _, err = cs.getConfigValueExistsCtx(context.Background(), letzterCheckpointSchluessel)
	}
	wurzel := cs.stateRootLocked(ubi, cp)
	cs.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	block := &Block{Height: 1, Hash: "sr-gleich-" + time.Now().Format("150405.000000000"),
		Proposer: srTestErzeuger, StateRoot: wurzel}
	kopfWegNachTest(t, cs, block.Hash)
	code, _ := neustartMerken(t, cs)

	if err := cs.SaveBlockToDB(block, false); err != nil {
		t.Fatal(err)
	}
	block.kopfGespeichert = true
	if err := cs.DeleteBlockFromDB(block.Hash); err != nil {
		t.Fatal(err)
	}
	if dag.replayTransactions(block, false) {
		t.Fatal("Testaufbau: Block ohne Kopf als nachgespielt gemeldet")
	}
	vorher := srStand{alle: 3, echt: 3}
	if s := srStandLesen(dag, srTestErzeuger); s != vorher {
		t.Fatalf("zurueckgerollter Block hat die Zaehler veraendert: %+v, erwartet %+v", s, vorher)
	}

	if err := cs.SaveBlockToDB(block, false); err != nil {
		t.Fatal(err)
	}
	dag.replayFailures = make(map[string]replayFailureState)
	if !dag.replayTransactions(block, false) {
		t.Fatal("mit Kopf nicht nachgespielt")
	}
	if s := srStandLesen(dag, srTestErzeuger); s != (srStand{vergleiche: 1, gleich: 1}) {
		t.Fatalf("festgeschriebener Block mit passender StateRoot: %+v, erwartet nur einen Treffer", s)
	}
	if *code != -1 {
		t.Fatalf("Neustart (Code %d)", *code)
	}
}
