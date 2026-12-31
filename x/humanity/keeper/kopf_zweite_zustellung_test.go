package keeper

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"
)

// OFFEN Nr. 141 (Pruefung von #819, Hinweis H1): Alle Zustellungen desselben
// Blocks teilen eine Zeile in chain_blocks. AddPeerBlock legt den Kopf vor dem
// Nachspielen an (ON CONFLICT DO NOTHING) und loescht ihn wieder, wenn das
// Nachspielen scheitert -- erst nachdem es replayMu freigegeben hat. Spielte
// eine zweite Zustellung den Block inzwischen nach, loeschte das ihren Kopf:
// entweder vor ihrem Markieren (das UPDATE traf 0 Zeilen, ohne Fehler) oder
// nach ihrem Commit. Der Zustand des Blocks war dann festgeschrieben, sein Kopf
// fehlte (P2-05: "state committed, block invisible on restart").
//
// Jetzt loescht DeleteBlockFromDB nur einen Kopf mit replayed = false, und
// replayTransactions rollt einen Block zurueck, dessen Kopf vor dem
// Nachspielen gespeichert war (Block.kopfGespeichert) und beim Markieren
// fehlt.

// kopfZeile: ob der Kopf von hash in chain_blocks liegt und wie replayed steht.
func kopfZeile(t *testing.T, cs *ChainState, hash string) (da, nachgespielt bool) {
	t.Helper()
	err := cs.db.QueryRow(`SELECT replayed FROM chain_blocks WHERE hash = $1`, hash).Scan(&nachgespielt)
	if errors.Is(err, sql.ErrNoRows) {
		return false, false
	}
	if err != nil {
		t.Fatal(err)
	}
	return true, nachgespielt
}

// kopfWegNachTest: raeumt den Kopf nach dem Test weg, auch einen
// nachgespielten (DeleteBlockFromDB laesst den stehen).
func kopfWegNachTest(t *testing.T, cs *ChainState, hash string) {
	t.Helper()
	t.Cleanup(func() { _, _ = cs.db.Exec(`DELETE FROM chain_blocks WHERE hash = $1`, hash) })
}

func kopfTestBlock(name string) *Block {
	return &Block{
		Hash:      name + time.Now().Format("150405.000000000"),
		Height:    1000,
		Proposer:  "0x000000000000000000000000000000000000beef",
		Timestamp: time.Now().Unix(),
	}
}

// MISSBRAUCH: Die erste Zustellung scheitert und loescht den Kopf, nachdem
// eine zweite den Block schon nachgespielt hat. Der Kopf bleibt. Gegenprobe:
// ein Kopf, der nicht nachgespielt ist, wird geloescht wie bisher.
func TestDeleteBlockFromDB_NachgespieltenKopfBehalten_RealDB(t *testing.T) {
	truncateDistTestTables(t)
	cs := testKnoten(t, "unused-kopf-behalten-test.json")
	if !cs.useDB {
		t.Fatal("keine Datenbank")
	}
	b := kopfTestBlock("0xkopfbehalten")
	kopfWegNachTest(t, cs, b.Hash)
	if err := cs.SaveBlockToDB(b, false); err != nil {
		t.Fatal(err)
	}
	gefunden, err := cs.kopfAlsNachgespieltMarkieren(context.Background(), b.Hash)
	if err != nil || !gefunden {
		t.Fatalf("Markieren: gefunden %v, Fehler %v", gefunden, err)
	}
	if err := cs.DeleteBlockFromDB(b.Hash); err != nil {
		t.Fatal(err)
	}
	if da, nachgespielt := kopfZeile(t, cs, b.Hash); !da || !nachgespielt {
		t.Fatalf("nachgespielter Kopf geloescht oder veraendert (da %v, nachgespielt %v)", da, nachgespielt)
	}

	n := kopfTestBlock("0xkopfnichtnachgespielt")
	kopfWegNachTest(t, cs, n.Hash)
	if err := cs.SaveBlockToDB(n, false); err != nil {
		t.Fatal(err)
	}
	if err := cs.DeleteBlockFromDB(n.Hash); err != nil {
		t.Fatal(err)
	}
	if da, _ := kopfZeile(t, cs, n.Hash); da {
		t.Fatal("ein nicht nachgespielter Kopf wurde nicht geloescht")
	}
	// Ohne Zeile meldet das Markieren: nicht gefunden, ohne Fehler.
	if gefunden, err := cs.kopfAlsNachgespieltMarkieren(context.Background(), n.Hash); err != nil || gefunden {
		t.Fatalf("Markieren ohne Kopf: gefunden %v, Fehler %v", gefunden, err)
	}
}

// MISSBRAUCH: Die zweite Zustellung haelt die Zeile gerade in ihrer
// Transaktion (markiert, noch nicht festgeschrieben), als die erste loescht.
// Das Loeschen wartet auf sie. Schreibt sie fest, bleibt der Kopf; rollt sie
// zurueck, wird er geloescht wie bisher.
func TestDeleteBlockFromDB_WartetAufMarkierendeTransaktion_RealDB(t *testing.T) {
	truncateDistTestTables(t)
	cs := testKnoten(t, "unused-kopf-warten-test.json")
	if !cs.useDB {
		t.Fatal("keine Datenbank")
	}
	for _, festschreiben := range []bool{true, false} {
		b := kopfTestBlock("0xkopfwarten")
		kopfWegNachTest(t, cs, b.Hash)
		if err := cs.SaveBlockToDB(b, false); err != nil {
			t.Fatal(err)
		}
		tx, err := cs.db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		if gefunden, err := cs.kopfAlsNachgespieltMarkieren(withTx(context.Background(), tx), b.Hash); err != nil || !gefunden {
			_ = tx.Rollback()
			t.Fatalf("Markieren in der Transaktion: gefunden %v, Fehler %v", gefunden, err)
		}
		fertig := make(chan error, 1)
		go func() { fertig <- cs.DeleteBlockFromDB(b.Hash) }()
		select {
		case err := <-fertig:
			_ = tx.Rollback()
			t.Fatalf("das Loeschen wartete nicht auf die markierende Transaktion (Fehler %v)", err)
		case <-time.After(300 * time.Millisecond):
		}
		if festschreiben {
			err = tx.Commit()
		} else {
			err = tx.Rollback()
		}
		if err != nil {
			t.Fatal(err)
		}
		select {
		case err := <-fertig:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(blockLoeschenFrist + time.Second):
			t.Fatal("das Loeschen kam nach dem Ende der Transaktion nicht zurueck")
		}
		da, nachgespielt := kopfZeile(t, cs, b.Hash)
		if festschreiben && (!da || !nachgespielt) {
			t.Fatalf("festgeschrieben: Kopf geloescht oder nicht nachgespielt (da %v, nachgespielt %v)", da, nachgespielt)
		}
		if !festschreiben && da {
			t.Fatal("zurueckgerollt: der nicht nachgespielte Kopf blieb stehen")
		}
	}
}

// MISSBRAUCH: Der Kopf war vor dem Nachspielen gespeichert (kopfGespeichert)
// und ist beim Markieren weg, weil eine erste Zustellung ihn geloescht hat.
// Der Block rollt zurueck: nichts festgeschrieben, Speicher wie vorher, kein
// Neustart, die Replay-Mauer zaehlt nichts. Erneut zugestellt (Kopf wieder
// angelegt) spielt er nach, mit Kopf.
func TestNachspielen_KopfFehltRolltZurueck_RealDB(t *testing.T) {
	truncateDistTestTables(t)
	cs := testKnoten(t, "unused-kopf-fehlt-test.json")
	if !cs.useDB {
		t.Fatal("keine Datenbank")
	}
	sender, empfaenger := distTestAddr(341), distTestAddr(342)
	cs.mu.Lock()
	if err := cs.saveAccountToDB(&AccountState{Address: sender, Balance: NewDecimal(100)}); err != nil {
		cs.mu.Unlock()
		t.Fatal(err)
	}
	cs.mu.Unlock()
	dag := nachspielDAG(cs)
	block := &Block{Height: 1, Hash: "kopf-fehlt-" + time.Now().Format("150405.000000000"),
		Transactions: []Transaction{{Type: "transfer", Wallet: sender, To: empfaenger, Amount: 10}}}
	kopfWegNachTest(t, cs, block.Hash)
	code, _ := neustartMerken(t, cs)

	if err := cs.SaveBlockToDB(block, false); err != nil {
		t.Fatal(err)
	}
	block.kopfGespeichert = true
	// Die erste Zustellung ist gescheitert und loescht den Kopf.
	if err := cs.DeleteBlockFromDB(block.Hash); err != nil {
		t.Fatal(err)
	}

	if dag.replayTransactions(block, false) {
		t.Fatal("Block ohne Kopf als nachgespielt gemeldet -- sein Zustand stuende ohne Kopf in der Datenbank")
	}
	if *code != -1 {
		t.Fatalf("Neustart (Code %d), obwohl nichts festgeschrieben ist", *code)
	}
	sperreFrei(t, cs)
	if n := dag.replayMauer.abweisungen.Load(); n != 0 {
		t.Fatalf("Replay-Mauer zaehlt %d Abweisungen -- am Block liegt es nicht", n)
	}
	if e := acct(cs, empfaenger); e != nil {
		t.Fatalf("Speicher nicht zurueckgerollt (Empfaenger mit %v)", e.Balance.Float())
	}
	if s := acct(cs, sender); s != nil && s.Balance.Float() != 100 {
		t.Fatalf("Speicher nicht zurueckgerollt (Sender mit %v)", s.Balance.Float())
	}
	kontoInDB(t, cs, sender, 100)
	kontoNichtInDB(t, cs, empfaenger)
	if da, _ := kopfZeile(t, cs, block.Hash); da {
		t.Fatal("Testaufbau: der Kopf ist wieder da")
	}
	if dag.nachgespieltImSpeicher(block.Hash) {
		t.Fatal("Block als nachgespielt gemerkt")
	}

	// Erneut zugestellt: Kopf wieder angelegt, die Wartezeit nach dem
	// Fehlschlag abgelaufen.
	if err := cs.SaveBlockToDB(block, false); err != nil {
		t.Fatal(err)
	}
	dag.replayFailures = make(map[string]replayFailureState)
	if !dag.replayTransactions(block, false) {
		t.Fatal("mit Kopf nicht nachgespielt")
	}
	if da, nachgespielt := kopfZeile(t, cs, block.Hash); !da || !nachgespielt {
		t.Fatalf("nach dem Nachspielen: da %v, nachgespielt %v", da, nachgespielt)
	}
	if e := acct(cs, empfaenger); e == nil || e.Balance.Float() <= 0 {
		t.Fatal("die Ueberweisung wurde nicht angewandt")
	}
	if *code != -1 {
		t.Fatalf("Neustart (Code %d)", *code)
	}
}

// Missbrauch wie im Test davor, mit einer Registrierung im Block (Pruefung
// von #821): Der Block beansprucht einen Nullifier, mit einem echten Beweis,
// den der BioVerifier der Kette prueft. Dann fehlt sein Kopf beim Markieren,
// und der Block rollt zurueck. Der Rueckweg gibt den Nullifier frei: Danach
// ist er weder im Speicher noch in der Tabelle belegt, die Summe
// nullifierSetXOR steht wie vorher, und die Wallet ist kein Mensch. Ohne die
// Freigabe bliebe er im Speicher belegt, und die erneute Zustellung
// uebersprange die Registrierung als schon vergeben. Dass der Block den
// Nullifier vor dem Markieren beansprucht hat, zeigt die erneute Zustellung:
// Sie registriert die Wallet mit ihm.
func TestNachspielen_KopfFehltGibtNullifierFrei_RealDB(t *testing.T) {
	// V7: Unter V8 verlangte das Nachspielen zusaetzlich die Unterschrift der
	// Wallet (pruefeRegistrierungV8); um die geht es hier nicht.
	zurueck := _setVertragForTest(&vertragKonfig{version: vertragVersionV7})
	defer zurueck()
	truncateDistTestTables(t)
	cs := testKnoten(t, "unused-kopf-fehlt-nullifier-test.json")
	if !cs.useDB {
		t.Fatal("keine Datenbank")
	}
	evm, err := NewEVMEngine(cs)
	if err != nil {
		t.Fatal(err)
	}
	EnsureContractsDeployed(evm, cs, "0x00000000000000000000000000000000000d0e01")
	dag := nachspielDAG(cs)
	dag.evm = evm

	wallet := distTestAddr(348)
	tx := Transaction{Type: "register_human", Wallet: wallet}
	nullifier := bioBeweisFuerTx(t, &tx)
	tx.Nullifier = nullifier
	if nullifierBelegt(t, cs, nullifier) {
		t.Fatal("Testaufbau: der Nullifier ist schon vor dem Block belegt")
	}
	cs.mu.RLock()
	summeVorher := cs.nullifierSetXOR
	cs.mu.RUnlock()
	block := &Block{Height: 1, Hash: "kopf-fehlt-nullifier-" + time.Now().Format("150405.000000000"),
		Transactions: []Transaction{tx}}
	kopfWegNachTest(t, cs, block.Hash)
	code, _ := neustartMerken(t, cs)

	if err := cs.SaveBlockToDB(block, false); err != nil {
		t.Fatal(err)
	}
	block.kopfGespeichert = true
	// Die erste Zustellung ist gescheitert und loescht den Kopf.
	if err := cs.DeleteBlockFromDB(block.Hash); err != nil {
		t.Fatal(err)
	}

	if dag.replayTransactions(block, false) {
		t.Fatal("Block ohne Kopf als nachgespielt gemeldet")
	}
	if *code != -1 {
		t.Fatalf("Neustart (Code %d), obwohl nichts festgeschrieben ist", *code)
	}
	sperreFrei(t, cs)
	if n := dag.replayMauer.abweisungen.Load(); n != 0 {
		t.Fatalf("Replay-Mauer zaehlt %d Abweisungen -- der Block scheiterte nicht am fehlenden Kopf", n)
	}
	if nullifierBelegt(t, cs, nullifier) {
		t.Fatal("Nullifier nach dem zurueckgerollten Block belegt: eine Registrierung damit gaelte als schon vergeben")
	}
	cs.nullifiersMu.Lock()
	_, imSpeicher := cs.nullifiers[nullifier]
	cs.nullifiersMu.Unlock()
	if imSpeicher {
		t.Fatal("Nullifier steht nach dem zurueckgerollten Block im Zwischenspeicher")
	}
	var zeilen int
	if err := cs.db.QueryRow(`SELECT count(*) FROM nullifiers WHERE nullifier = $1`, nullifier).Scan(&zeilen); err != nil {
		t.Fatal(err)
	}
	if zeilen != 0 {
		t.Fatalf("%d Zeilen in nullifiers, obwohl der Block zurueckgerollt ist", zeilen)
	}
	cs.mu.RLock()
	summeNachher := cs.nullifierSetXOR
	cs.mu.RUnlock()
	if summeNachher != summeVorher {
		t.Fatal("nullifierSetXOR steht nach dem zurueckgerollten Block anders als vorher")
	}
	inhaberWieNeuBerechnet(t, cs)
	if cs.IsHuman(wallet) {
		t.Fatal("Wallet ist ein Mensch, obwohl der Block zurueckgerollt ist")
	}

	// Erneut zugestellt: Kopf wieder angelegt, die Wartezeit nach dem
	// Fehlschlag abgelaufen. Die Registrierung kommt mit demselben Nullifier
	// zustande.
	if err := cs.SaveBlockToDB(block, false); err != nil {
		t.Fatal(err)
	}
	dag.replayFailures = make(map[string]replayFailureState)
	if !dag.replayTransactions(block, false) {
		t.Fatal("mit Kopf nicht nachgespielt")
	}
	if !cs.IsHuman(wallet) {
		t.Fatal("die Registrierung kam bei der erneuten Zustellung nicht zustande")
	}
	if !nullifierBelegt(t, cs, nullifier) {
		t.Fatal("Nullifier nach der Registrierung nicht belegt")
	}
	if da, nachgespielt := kopfZeile(t, cs, block.Hash); !da || !nachgespielt {
		t.Fatalf("nach dem Nachspielen: da %v, nachgespielt %v", da, nachgespielt)
	}
	if *code != -1 {
		t.Fatalf("Neustart (Code %d)", *code)
	}
}

// Gegenstueck: Ein Block ohne gespeicherten Kopf (etwa ein Vorfahre aus dem
// Speicher-DAG, darunter Platzhalter ohne Zeile in chain_blocks) spielt nach
// wie bisher; dass das Markieren keine Zeile trifft, bricht ihn nicht ab.
func TestNachspielen_OhneGespeichertenKopfWieBisher_RealDB(t *testing.T) {
	truncateDistTestTables(t)
	cs := testKnoten(t, "unused-kopf-ohne-test.json")
	if !cs.useDB {
		t.Fatal("keine Datenbank")
	}
	sender, empfaenger := distTestAddr(343), distTestAddr(344)
	cs.mu.Lock()
	if err := cs.saveAccountToDB(&AccountState{Address: sender, Balance: NewDecimal(100)}); err != nil {
		cs.mu.Unlock()
		t.Fatal(err)
	}
	cs.mu.Unlock()
	dag := nachspielDAG(cs)
	block := &Block{Height: 1, Hash: "kopf-ohne-" + time.Now().Format("150405.000000000"),
		Transactions: []Transaction{{Type: "transfer", Wallet: sender, To: empfaenger, Amount: 10}}}
	if !dag.replayTransactions(block, false) {
		t.Fatal("ein Block ohne gespeicherten Kopf wird nicht mehr nachgespielt")
	}
	if e := acct(cs, empfaenger); e == nil || e.Balance.Float() <= 0 {
		t.Fatal("die Ueberweisung wurde nicht angewandt")
	}
	if da, _ := kopfZeile(t, cs, block.Hash); da {
		t.Fatal("das Nachspielen hat einen Kopf angelegt")
	}
}

// MISSBRAUCH ueber AddPeerBlock selbst: Die Zustellung hat ihren Kopf
// gespeichert und wartet auf replayMu (hier vom Test gehalten, wie von einer
// ersten Zustellung desselben Blocks). Diese scheitert und loescht den Kopf.
// Danach darf die Zustellung den Block nicht annehmen: kein Block im DAG ohne
// Kopf. Die naechste Zustellung legt den Kopf wieder an und nimmt ihn an.
func TestAddPeerBlock_KopfVonErsterZustellungGeloescht_RealDB(t *testing.T) {
	truncateDistTestTables(t)
	cs := testKnoten(t, "unused-kopf-addpeer-test.json")
	if !cs.useDB {
		t.Fatal("keine Datenbank")
	}
	blk := signTestBlockWithParent(t, 1, "deadbeef")
	dag := fromSyncAnnahmeDAG(t, blk.Proposer, cs)
	dag.replayFailures = make(map[string]replayFailureState)
	dag.softRetryBlocks = map[string]*Block{}
	dag.softRetryFirstAt = map[string]time.Time{}
	kopfWegNachTest(t, cs, blk.Hash)
	code, _, _ := dagNeustartMerken(t, dag)

	dag.replayMu.Lock()
	angenommen := make(chan bool, 1)
	go func() { angenommen <- dag.AddPeerBlock(blk) }()
	frist := time.Now().Add(10 * time.Second)
	for {
		if da, _ := kopfZeile(t, cs, blk.Hash); da {
			break
		}
		if time.Now().After(frist) {
			dag.replayMu.Unlock()
			t.Fatal("Testaufbau: AddPeerBlock hat den Kopf nicht angelegt")
		}
		time.Sleep(10 * time.Millisecond)
	}
	// Die erste Zustellung scheitert und loescht den Kopf.
	if err := cs.DeleteBlockFromDB(blk.Hash); err != nil {
		dag.replayMu.Unlock()
		t.Fatal(err)
	}
	dag.replayMu.Unlock()
	select {
	case ok := <-angenommen:
		if ok {
			t.Fatal("Block ohne Kopf angenommen -- sein Zustand stuende ohne Kopf in der Datenbank")
		}
	case <-time.After(30 * time.Second):
		t.Fatal("AddPeerBlock kam nicht zurueck")
	}
	if da, _ := kopfZeile(t, cs, blk.Hash); da {
		t.Fatal("Testaufbau: der Kopf ist wieder da")
	}
	if dag.hasBlockInMemory(blk.Hash) {
		t.Fatal("Block ohne Kopf im Speicher-DAG")
	}
	if *code != -1 {
		t.Fatalf("Neustart (Code %d)", *code)
	}
	replayFrei(t, dag)
	dagSperreFrei(t, dag)

	// Naechste Zustellung (nach der Wartezeit des Fehlschlags).
	dag.replayFailures = make(map[string]replayFailureState)
	if !dag.AddPeerBlock(blk) {
		t.Fatal("die naechste Zustellung wird nicht angenommen")
	}
	if da, nachgespielt := kopfZeile(t, cs, blk.Hash); !da || !nachgespielt {
		t.Fatalf("nach der Annahme: da %v, nachgespielt %v", da, nachgespielt)
	}
	if *code != -1 {
		t.Fatalf("Neustart (Code %d)", *code)
	}
}

// MISSBRAUCH bei der Reparatur nach dem Start: Ein Block aus chain_blocks
// mit replayed = false wird nachgespielt, sein Kopf ist inzwischen weg. Die
// Reparatur schreibt seinen Zustand nicht fest.
func TestRepairUnreplayedBlocks_KopfFehltRolltZurueck_RealDB(t *testing.T) {
	truncateDistTestTables(t)
	cs := testKnoten(t, "unused-kopf-reparatur-test.json")
	if !cs.useDB {
		t.Fatal("keine Datenbank")
	}
	sender, empfaenger := distTestAddr(345), distTestAddr(346)
	cs.mu.Lock()
	if err := cs.saveAccountToDB(&AccountState{Address: sender, Balance: NewDecimal(100)}); err != nil {
		cs.mu.Unlock()
		t.Fatal(err)
	}
	cs.mu.Unlock()
	dag := nachspielDAG(cs)
	block := &Block{Height: 1, Hash: "kopf-reparatur-" + time.Now().Format("150405.000000000"),
		Transactions: []Transaction{{Type: "transfer", Wallet: sender, To: empfaenger, Amount: 10}}}
	kopfWegNachTest(t, cs, block.Hash)
	if err := cs.SaveBlockToDB(block, false); err != nil {
		t.Fatal(err)
	}
	if err := cs.DeleteBlockFromDB(block.Hash); err != nil {
		t.Fatal(err)
	}
	dag.unreplayedAtBoot = []*Block{block}
	code, _ := neustartMerken(t, cs)
	dag.repairUnreplayedBlocks()
	if *code != -1 {
		t.Fatalf("Neustart (Code %d)", *code)
	}
	if e := acct(cs, empfaenger); e != nil {
		t.Fatalf("Reparatur ohne Kopf angewandt (Empfaenger mit %v)", e.Balance.Float())
	}
	kontoInDB(t, cs, sender, 100)
	kontoNichtInDB(t, cs, empfaenger)
	if dag.nachgespieltImSpeicher(block.Hash) {
		t.Fatal("Block als nachgespielt gemerkt")
	}
	replayFrei(t, dag)
}
