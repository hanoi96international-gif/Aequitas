package keeper

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// OFFEN Nr. 171 und 173: Bloecke, deren Nachspielen ein Absturz abgebrochen hat
// (chain_blocks.replayed = false), nach dem naechsten Start.

type unfertigTest struct {
	t                  *testing.T
	cs                 *ChainState
	dag                *BlockDAG
	sender, empfaenger string
	marke              string
}

// unfertigAufbau: ein Knoten mit dem nachgespielten Block "basis" auf Hoehe 10
// als Spitze und einem Sender mit 100 AEQ.
func unfertigAufbau(t *testing.T, n int) *unfertigTest {
	t.Helper()
	truncateDistTestTables(t)
	cs := testKnoten(t, "unused-unfertig-test.json")
	if !cs.useDB {
		t.Fatal("keine Datenbank")
	}
	cs.ensureReplayedColumn() // wie nach dem Laden der Bloecke beim Start
	u := &unfertigTest{t: t, cs: cs, sender: distTestAddr(n), empfaenger: distTestAddr(n + 1), marke: time.Now().Format("150405.000000000")}
	cs.mu.Lock()
	err := cs.saveAccountToDB(&AccountState{Address: u.sender, Balance: NewDecimal(100)})
	cs.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	u.konfig("snapshot_import_height", "0")
	u.konfig("max_block_height", "10")
	u.neu()
	return u
}

func (u *unfertigTest) konfig(key, wert string) {
	u.t.Helper()
	if err := u.cs.setConfigValueDB(key, wert); err != nil {
		u.t.Fatal(err)
	}
	u.t.Cleanup(func() { u.cs.db.Exec(`DELETE FROM chain_config WHERE key = $1`, key) })
}

// neu: derselbe Knoten nach einem Start, nur mit "basis" im Speicher.
func (u *unfertigTest) neu() {
	u.dag = nachspielDAG(u.cs)
	basis := &Block{Hash: "basis" + u.marke, Height: 10}
	u.dag.blocks = map[string]*Block{basis.Hash: basis}
	u.dag.replayedBlocks[basis.Hash] = true
	u.dag.tips = map[string]bool{basis.Hash: true}
	u.dag.height, u.dag.bootHeight = 10, 10
}

// block: name auf hoehe mit einer Ueberweisung ueber betrag. offen legt ihn wie
// nach einem Absturz ab: in chain_blocks unfertig, in dag.blocks geladen und zur
// Reparatur vorgemerkt.
func (u *unfertigTest) block(name, eltern string, hoehe int64, betrag float64, offen bool) *Block {
	u.t.Helper()
	bau := func() *Block {
		return &Block{Hash: name + u.marke, Height: hoehe, ParentHashes: []string{eltern + u.marke},
			Transactions: []Transaction{{Type: "transfer", Wallet: u.sender, To: u.empfaenger, Amount: betrag}}}
	}
	b := bau()
	kopfWegNachTest(u.t, u.cs, b.Hash)
	if offen {
		if err := u.cs.SaveBlockToDB(b, false); err != nil {
			u.t.Fatal(err)
		}
		b.NichtNachgespielt = true
		u.dag.blocks[b.Hash] = b
		u.dag.unreplayedAtBoot = append(u.dag.unreplayedAtBoot, bau())
	}
	return b
}

func (u *unfertigTest) pruefen(wo string, erhalten float64, hoehe int64, spitzen ...string) {
	u.t.Helper()
	ist := 0.0
	if e := acct(u.cs, u.empfaenger); e != nil {
		ist = e.Balance.Float()
	}
	if ist != erhalten {
		u.t.Errorf("%s: Empfaenger hat %v, erwartet %v", wo, ist, erhalten)
	}
	if db := u.cs.getConfigValueDB("max_block_height"); u.dag.height != hoehe || db != fmt.Sprint(hoehe) {
		u.t.Errorf("%s: Hoehe %d, gespeichert %s, erwartet %d", wo, u.dag.height, db, hoehe)
	}
	var sind []string
	for h := range u.dag.tips {
		sind = append(sind, h[:len(h)-len(u.marke)])
	}
	slices.Sort(sind)
	if !slices.Equal(sind, spitzen) {
		u.t.Errorf("%s: Spitzen %v, erwartet %v", wo, sind, spitzen)
	}
	replayFrei(u.t, u.dag)
	dagSperreFrei(u.t, u.dag)
}

func (u *unfertigTest) zeile(b *Block, nachgespielt bool) {
	u.t.Helper()
	if da, ist := kopfZeile(u.t, u.cs, b.Hash); !da || ist != nachgespielt {
		u.t.Errorf("Block %s: da %v, nachgespielt %v, erwartet %v", b.Hash, da, ist, nachgespielt)
	}
}

// Ein Kind kommt vor der Reparatur an: Der unfertige Vorfahr wird nachgespielt,
// nicht als "schon enthalten" vermerkt, auch wenn er nicht ueber bootHeight
// liegt. Die Reparatur danach wendet ihn nicht noch einmal an.
func TestUnfertig_KindVorDerReparatur_RealDB(t *testing.T) {
	for _, boot := range []int64{10, 11} {
		u := unfertigAufbau(t, 701)
		u.dag.bootHeight = boot
		offen := u.block("offen", "basis", 11, 10, true)
		kind := u.block("kind", "offen", 12, 5, false)
		if !u.dag.replayInCanonicalOrder(kind) {
			t.Fatal("Kind nicht nachgespielt")
		}
		u.zeile(offen, true)
		u.pruefen(fmt.Sprintf("bootHeight %d, Vorfahr", boot), 15, 11, "offen")
		// Das Kind haengt AddPeerBlock danach selbst ein, noch unter replayMu.
		u.dag.blocks[kind.Hash] = kind
		u.dag.spitzeEinhaengenLocked(kind, false)
		u.dag.setHeight(kind.Height)
		u.konfig("max_block_height", "12")
		u.dag.repairUnreplayedBlocks()
		u.pruefen(fmt.Sprintf("bootHeight %d, Reparatur", boot), 15, 12, "kind")
	}
}

// Die Reparatur haengt ein, was sie nachgespielt hat. Scheitert ein Block, bleibt
// sein Elternteil Spitze, und seine Kinder werden nicht angewandt.
func TestUnfertig_ReparaturHaengtEin_RealDB(t *testing.T) {
	u := unfertigAufbau(t, 703)
	eins := u.block("eins", "basis", 11, 10, true)
	scheitert := u.block("scheitert", "eins", 12, 5, true)
	danach := u.block("danach", "scheitert", 13, 1, true)
	enkel := u.block("enkel", "danach", 14, 1, true)
	u.pruefen("nach dem Start", 0, 10, "basis")
	// Ohne Kopf in chain_blocks rollt das Nachspielen zurueck (OFFEN Nr. 141).
	if err := u.cs.DeleteBlockFromDB(scheitert.Hash); err != nil {
		t.Fatal(err)
	}
	u.dag.repairUnreplayedBlocks()
	u.pruefen("nach der Reparatur", 10, 11, "eins")
	u.zeile(eins, true)
	for _, b := range []*Block{danach, enkel} {
		u.zeile(b, false)
	}
}

// Ein unfertiger Block unter der eigenen Hoehe, ohne Kind: Er wird Spitze, die
// Hoehe bleibt. Ein Block, den der Speicher-DAG nicht hat (weit
// unter dem Ladefenster), aendert nur den Zustand.
func TestUnfertig_UnterDerHoehe_RealDB(t *testing.T) {
	u := unfertigAufbau(t, 705)
	u.block("seite", "davor", 9, 10, true)
	alt := u.block("alt", "aelter", 3, 5, true)
	delete(u.dag.blocks, alt.Hash)
	u.dag.repairUnreplayedBlocks()
	u.pruefen("nach der Reparatur", 15, 10, "basis", "seite")
	u.zeile(alt, true)
}

// MISSBRAUCH, doppelte Anwendung: Der Snapshot enthaelt den Block schon. Weder
// der gewoehnliche Weg noch die Reparatur wendet ihn an, und die Zeile gilt
// danach als nachgespielt. Einen Block darueber spielt die Reparatur nach.
func TestUnfertig_ImSnapshotNichtNochEinmal_RealDB(t *testing.T) {
	for _, force := range []bool{false, true} {
		u := unfertigAufbau(t, 707)
		u.konfig("snapshot_import_height", "20")
		enthalten := u.block("enthalten", "basis", 20, 10, true)
		darueber := u.block("darueber", "enthalten", 21, 5, true)
		if !force {
			if !u.dag.replayTransactions(enthalten, false) {
				t.Fatal("ein Block, den der Snapshot enthaelt, wird abgewiesen")
			}
			u.zeile(enthalten, true)
		}
		u.dag.repairUnreplayedBlocks()
		u.pruefen(fmt.Sprintf("force %v", force), 5, 21, "darueber")
		u.zeile(enthalten, true)
		u.zeile(darueber, true)
		if offen, _, err := u.cs.LoadUnreplayedBlocksFromDB(0, math.MaxInt64); err != nil || slices.ContainsFunc(offen, func(b *Block) bool { return b.Hash == enthalten.Hash }) {
			t.Errorf("force %v: der naechste Start haelt ihn weiter fuer unfertig (%v)", force, err)
		}
	}
}

// Die Hoehe des Snapshots ist nicht zu lesen: Der Block wird nicht angewandt und
// nicht als erledigt vermerkt; der naechste Versuch holt ihn nach.
func TestUnfertig_SnapshotHoeheNichtLesbar_RealDB(t *testing.T) {
	u := unfertigAufbau(t, 709)
	offen := u.block("offen", "basis", 11, 10, true)
	u.konfig("snapshot_import_height", "keine Zahl")
	for _, force := range []bool{false, true} {
		if u.dag.replayTransactions(offen, force) || u.dag.nachgespieltImSpeicher(offen.Hash) {
			t.Fatalf("force %v: angenommen, obwohl die Hoehe des Snapshots unbekannt ist", force)
		}
		u.pruefen(fmt.Sprintf("force %v", force), 0, 10, "basis")
		u.zeile(offen, false)
	}
	u.konfig("snapshot_import_height", "0")
	u.dag.repairUnreplayedBlocks()
	u.pruefen("danach", 10, 11, "offen")
}

// Ein gewoehnlicher Block bis bootHeight gilt weiter als angewandt.
func TestUnfertig_GewoehnlicherBlockBisBootHeight_RealDB(t *testing.T) {
	u := unfertigAufbau(t, 711)
	for _, f := range []struct {
		hoehe    int64
		erhalten float64
	}{{10, 0}, {11, 10}} {
		if !u.dag.replayTransactions(u.block(fmt.Sprint("neu", f.hoehe), "basis", f.hoehe, 10, false), false) {
			t.Fatal("nicht angenommen")
		}
		// Einhaengen ist Sache des Aufrufers (AddPeerBlock).
		u.pruefen(fmt.Sprint("Hoehe ", f.hoehe), f.erhalten, 10, "basis")
	}
}

// Ein unfertiger Block auf bootHeight belegt sie nicht: Sonst liesse
// AddPeerBlock Bloecke bis dorthin ungespeichert durch.
func TestUnfertig_BelegtBootHeightNicht_RealDB(t *testing.T) {
	for _, fertig := range []bool{false, true} {
		u := unfertigAufbau(t, 713)
		delete(u.dag.blocks, "basis"+u.marke)
		offen := u.block("offen", "davor", 10, 10, true)
		if fertig {
			u.dag.nachgespieltMerken(offen.Hash)
		}
		if err := u.dag.RefreshBootHeightAfterSnapshotImport(false); err != nil {
			t.Fatal(err)
		}
		if u.dag.bootHeightCheckpointBacked != fertig {
			t.Errorf("nachgespielt %v: bootHeight belegt %v", fertig, u.dag.bootHeightCheckpointBacked)
		}
	}
}

// MISSBRAUCH, Doppelsignatur: Ein eigener Block kam von einem Peer zurueck, und
// der Prozess endete beim Nachspielen. Der Knoten signiert keinen zweiten auf
// dieselben Eltern; nach der Reparatur baut er darueber weiter. Dasselbe gilt,
// solange chain_blocks nicht zu lesen ist.
func TestUnfertig_KeinZweiterEigenerBlock_RealDB(t *testing.T) {
	u := unfertigAufbau(t, 715)
	selbst := "0x00000000000000000000000000000000000000b9"
	u.dag.selfProposer, u.dag.nodeID = selbst, selbst
	u.dag.bootTime = time.Now()
	loeschen := func() { u.cs.db.Exec(`DELETE FROM chain_blocks WHERE lower(proposer) = $1`, selbst) }
	loeschen()
	t.Cleanup(loeschen)
	offen := u.block("offen", "basis", 11, 10, true)
	if _, err := u.cs.db.Exec(`UPDATE chain_blocks SET proposer = $2, timestamp = $3 WHERE hash = $1`, offen.Hash, selbst, time.Now().Unix()-60); err != nil {
		t.Fatal(err)
	}
	keinBlock := func(wo string) {
		t.Helper()
		produktionLetzterGrnd.Store("")
		if b := u.dag.ProduceBlock(); b != nil {
			t.Fatalf("%s: eigener Block #%d auf %v", wo, b.Height, b.ParentHashes)
		}
		if grund, _ := produktionLetzterGrnd.Load().(string); grund != "zweite_instanz_gleiche_hoehe" {
			t.Fatalf("%s: Grund %q", wo, grund)
		}
	}
	keinBlock("vor der Reparatur")
	u.dag.repairUnreplayedBlocks()
	u.pruefen("nach der Reparatur", 10, 11, "offen")
	func() {
		if _, err := u.cs.db.Exec(`ALTER TABLE chain_blocks RENAME TO chain_blocks_weg`); err != nil {
			t.Fatal(err)
		}
		defer u.cs.db.Exec(`ALTER TABLE chain_blocks_weg RENAME TO chain_blocks`)
		keinBlock("chain_blocks nicht lesbar")
	}()
	produktionLetzterGrnd.Store("")
	b := u.dag.ProduceBlock()
	if b == nil || b.Height != 12 || !slices.Equal(b.ParentHashes, []string{offen.Hash}) {
		t.Fatalf("nach der Reparatur kein Block darueber: %+v (%v)", b, produktionLetzterGrnd.Load())
	}
}

// MISSBRAUCH, doppelte Anwendung: Waehrend der Reparatur ersetzt ein Resync den
// Zustand, und der neue enthaelt den Block schon. Die Reparatur wartet am Tor und
// wendet ihn danach nicht an; geht das Tor nicht auf, bleibt er liegen.
func TestUnfertig_ResyncWaehrendDerReparatur_RealDB(t *testing.T) {
	u := unfertigAufbau(t, 717)
	alt := reparaturTorFrist
	t.Cleanup(func() { reparaturTorFrist = alt })
	offen := u.block("offen", "basis", 11, 10, true)
	nochmal := slices.Clone(u.dag.unreplayedAtBoot)

	oeffnen := u.dag.resyncTorSchliessen()
	reparaturTorFrist = 50 * time.Millisecond
	u.dag.repairUnreplayedBlocks()
	u.pruefen("Tor bleibt zu", 0, 10, "basis")
	u.zeile(offen, false)

	reparaturTorFrist = time.Minute
	u.dag.unreplayedAtBoot = nochmal
	fertig := make(chan struct{})
	go func() {
		defer close(fertig)
		u.dag.repairUnreplayedBlocks()
	}()
	select {
	case <-fertig:
		t.Error("die Reparatur wartet nicht auf das Tor")
	case <-time.After(300 * time.Millisecond):
	}
	u.konfig("snapshot_import_height", "11")
	oeffnen()
	<-fertig
	u.pruefen("nach dem Resync", 0, 11, "offen")
	u.zeile(offen, true)
	if n := u.dag.resyncTorDrin.Load(); n != 0 {
		t.Errorf("%d Durchgaenge gelten noch als hinter dem Tor", n)
	}
}

// MISSBRAUCH, Mischung alter und neuer Zustand: Solange die Reparatur einen Block
// anwendet, tauscht kein Resync den Zustand.
func TestUnfertig_ReparaturHaeltDasTor_RealDB(t *testing.T) {
	u := unfertigAufbau(t, 731)
	u.block("offen", "basis", 11, 10, true)
	u.cs.mu.Lock()
	fertig := make(chan struct{})
	go func() {
		defer close(fertig)
		u.dag.repairUnreplayedBlocks()
	}()
	for ende := time.Now().Add(20 * time.Second); u.dag.resyncTorDrin.Load() == 0 && time.Now().Before(ende); {
		time.Sleep(time.Millisecond)
	}
	oeffnen := u.dag.resyncTorSchliessen()
	err := u.dag.warteBisResyncTorLeer(100 * time.Millisecond)
	u.cs.mu.Unlock()
	if err == nil {
		t.Error("das Tor gilt als leer, waehrend die Reparatur einen Block anwendet")
	}
	if err := u.dag.warteBisResyncTorLeer(20 * time.Second); err != nil {
		t.Error(err)
	}
	oeffnen()
	<-fertig
	u.pruefen("danach", 10, 11, "offen")
}

// NewEVMRPCServer startet die Reparatur nicht (sie kaeme vor Import und Resync);
// UnfertigeBloeckeNachholen startet sie, und nur mit EVM.
func TestUnfertig_StartErstNachDemImport_RealDB(t *testing.T) {
	u := unfertigAufbau(t, 733)
	offen := u.block("offen", "basis", 11, 10, true)
	liegen := func() int {
		u.dag.mu.RLock()
		defer u.dag.mu.RUnlock()
		return len(u.dag.unreplayedAtBoot)
	}
	u.dag.evm = nil
	u.dag.UnfertigeBloeckeNachholen()
	NewEVMRPCServer(u.dag, u.cs)
	if u.dag.evm == nil {
		t.Fatal("Testaufbau: keine EVM")
	}
	time.Sleep(200 * time.Millisecond)
	if liegen() != 1 {
		t.Error("die Reparatur laeuft schon")
	}
	u.dag.UnfertigeBloeckeNachholen()
	for ende := time.Now().Add(20 * time.Second); !u.dag.nachgespieltImSpeicher(offen.Hash); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(ende) {
			t.Fatal("die Reparatur startet nicht")
		}
	}
	u.dag.replayMu.Lock() // das Einhaengen abwarten
	u.dag.replayMu.Unlock()
	u.pruefen("danach", 10, 11, "offen")
}

// Ein unfertiger Block weit unter der Spitze behaelt seinen Rumpf, bis er
// nachgespielt ist: Sonst liefe er leer durch, und seine Ueberweisung fehlte.
func TestUnfertig_WirdNichtAusgeduennt_RealDB(t *testing.T) {
	u := unfertigAufbau(t, 719)
	offen := u.block("offen", "basis", 11, 10, true)
	offen.TxRoot = "wurzel"
	u.dag.setHeight(11 + ausduennAbHoehen + 1)
	u.konfig("max_block_height", fmt.Sprint(u.dag.height))
	u.dag.ausduennenEinmal()
	if offen.ausgeduennt || len(offen.Transactions) != 1 {
		t.Fatal("der unfertige Block hat keinen Rumpf mehr")
	}
	if !u.dag.replayInCanonicalOrder(u.block("kind", "offen", 12, 5, false)) {
		t.Fatal("Kind nicht nachgespielt")
	}
	u.pruefen("Kind", 15, u.dag.height, "offen")
	u.dag.ausduennenEinmal()
	if !offen.ausgeduennt {
		t.Error("nachgespielt, aber nicht ausgeduennt")
	}
}

// Nach einem gewoehnlichen Start hebt ein Block, der vor
// RefreshBootHeightAfterSnapshotImport dazukommt, bootHeight nicht: Sein
// Geschwister steht nicht im Zustand und wird angewandt.
func TestUnfertig_NeuerBlockHebtBootHeightNicht_RealDB(t *testing.T) {
	for _, reparaturZuerst := range []bool{false, true} {
		u := unfertigAufbau(t, 721)
		u.block("offen", "basis", 11, 10, true)
		if reparaturZuerst {
			u.dag.repairUnreplayedBlocks()
		}
		if err := u.dag.RefreshBootHeightAfterSnapshotImport(false); err != nil {
			t.Fatal(err)
		}
		if !reparaturZuerst {
			u.dag.repairUnreplayedBlocks()
		}
		if u.dag.bootHeight != 10 {
			t.Errorf("Reparatur zuerst %v: bootHeight %d", reparaturZuerst, u.dag.bootHeight)
		}
		if !u.dag.replayInCanonicalOrder(u.block("geschwister", "basis", 11, 5, false)) {
			t.Fatal("Geschwister nicht angenommen")
		}
		u.pruefen(fmt.Sprintf("Reparatur zuerst %v", reparaturZuerst), 15, 11, "offen")
	}
}

// Die Zeile eines unfertigen Elternblocks ist nicht zu lesen, er fehlt also in
// der Reparatur. Sein Kind wartet, ausser der Snapshot enthaelt den Elternblock.
func TestUnfertig_ElternblockUnlesbar_RealDB(t *testing.T) {
	for _, imSnapshot := range []bool{false, true} {
		u := unfertigAufbau(t, 723)
		eltern := u.block("eltern", "basis", 11, 10, true)
		kind := u.block("kind", "eltern", 12, 5, true)
		delete(u.dag.blocks, eltern.Hash)
		if imSnapshot {
			u.konfig("snapshot_import_height", "11")
		}
		if _, err := u.cs.db.Exec(`UPDATE chain_blocks SET parent_hashes = 'kaputt' WHERE hash = $1`, eltern.Hash); err != nil {
			t.Fatal(err)
		}
		geladen, _, err := u.cs.LoadUnreplayedBlocksFromDB(0, math.MaxInt64)
		if err != nil {
			t.Fatal(err)
		}
		u.dag.unreplayedAtBoot = slices.DeleteFunc(geladen, func(b *Block) bool { return !strings.HasSuffix(b.Hash, u.marke) })
		if len(u.dag.unreplayedAtBoot) != 1 {
			t.Fatalf("%d Bloecke geladen, erwartet nur das Kind", len(u.dag.unreplayedAtBoot))
		}
		u.dag.repairUnreplayedBlocks()
		if imSnapshot {
			u.pruefen("im Snapshot", 5, 12, "basis", "kind")
		} else {
			u.pruefen("Elternblock fehlt", 0, 10, "basis")
		}
		u.zeile(kind, imSnapshot)
	}
}

// Bricht das Lesen der Bloecke ab, ist das ein Fehler und keine kuerzere Liste.
func TestUnfertig_AbbruchBeimLesenIstFehler_RealDB(t *testing.T) {
	u := unfertigAufbau(t, 725)
	u.block("eins", "basis", 11, 10, true)
	u.block("zwei", "eins", 12, 5, true)
	// Die zweite Zeile scheitert erst beim Lesen ihres Rumpfs, nicht schon beim
	// Bestimmen der Seite.
	var spalten string
	if err := u.cs.db.QueryRow(`SELECT string_agg(CASE column_name WHEN 'transactions'
			THEN '(1 / (height - 12))::text' ELSE quote_ident(column_name) END, ', ' ORDER BY ordinal_position)
		FROM information_schema.columns WHERE table_schema = current_schema() AND table_name = 'chain_blocks'`).Scan(&spalten); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{`ALTER TABLE chain_blocks RENAME TO chain_blocks_echt`,
		`CREATE VIEW chain_blocks AS SELECT * FROM chain_blocks_echt WHERE height = 11
			UNION ALL SELECT ` + spalten + ` FROM chain_blocks_echt WHERE height = 12`} {
		if _, err := u.cs.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	defer func() {
		for _, q := range []string{`DROP VIEW chain_blocks`, `ALTER TABLE chain_blocks_echt RENAME TO chain_blocks`} {
			if _, err := u.cs.db.Exec(q); err != nil {
				t.Error(err)
			}
		}
	}()
	if bloecke, _, err := u.cs.LoadUnreplayedBlocksFromDB(0, math.MaxInt64); err == nil || !strings.Contains(err.Error(), "rows broke off") {
		t.Errorf("%d unfertige Bloecke, Fehler %v", len(bloecke), err)
	}
	if bloecke, err := u.cs.LoadBlocksFromDB(1); err == nil || !strings.Contains(err.Error(), "division by zero") {
		t.Errorf("%d Bloecke im Fenster, Fehler %v", len(bloecke), err)
	}
}

// Ein unfertiger Block unter dem Ladefenster steht nur in der Datenbank. Die
// Reparatur liest ihn selbst und spielt ihn vor dem aus dem Fenster nach. Ist
// die Liste nicht zu lesen, versucht sie es wieder und wendet solange nichts an.
func TestUnfertig_UnterDemFenster_RealDB(t *testing.T) {
	u := unfertigAufbau(t, 741)
	alt := u.block("alt", "basis", 11, 90, true)
	null := u.block("null", "davor", 0, 1, true) // auch die unterste Hoehe
	kind := u.block("kind", "alt", 12, 5, true)
	u.dag.blocks, u.dag.tips = map[string]*Block{kind.Hash: kind}, map[string]bool{}
	u.dag.unreplayedAtBoot = slices.DeleteFunc(u.dag.unreplayedAtBoot, func(b *Block) bool { return b.Hash != kind.Hash })
	u.dag.unfertigeUnter = 12
	pause := unfertigePause
	unfertigePause = 20 * time.Millisecond
	defer func() { unfertigePause = pause }()

	umbenennen := func(von, nach string) {
		t.Helper()
		if _, err := u.cs.db.Exec(`ALTER TABLE ` + von + ` RENAME TO ` + nach); err != nil {
			t.Fatal(err)
		}
	}
	umbenennen("chain_blocks", "chain_blocks_weg")
	fertig := make(chan struct{})
	go func() { defer close(fertig); u.dag.repairUnreplayedBlocks() }()
	select {
	case <-fertig:
		t.Error("die Reparatur endet ohne Liste")
	case <-time.After(300 * time.Millisecond):
	}
	umbenennen("chain_blocks_weg", "chain_blocks")
	select {
	case <-fertig:
	case <-time.After(20 * time.Second):
		t.Fatal("die Reparatur endet nicht")
	}
	for _, b := range []*Block{null, alt, kind} {
		u.zeile(b, true)
	}
	u.pruefen("danach", 96, 12, "kind")
}

// beiPanik ruft bei jeder Meldung einer abgefangenen Panik auf, in derselben
// Goroutine.
type beiPanik func()

func (f beiPanik) Write(p []byte) (int, error) { f(); return len(p), nil }

// Eine Panik beim Lesen beendet nur diesen Versuch: Der naechste liest die Liste,
// und die Reparatur laeuft weiter.
func TestUnfertig_PanikBeimLesen(t *testing.T) {
	pause, aus := unfertigePause, panikAusgabe
	defer func() { unfertigePause, panikAusgabe = pause, aus }()
	unfertigePause = time.Millisecond
	dag := &BlockDAG{unfertigeUnter: 12} // ohne state paniert das Lesen
	meldungen := 0
	panikAusgabe = beiPanik(func() {
		if meldungen++; meldungen == 3 {
			dag.state = &ChainState{}
		}
	})
	dag.unfertigeUnterFenster(func(seite []*Block) { t.Errorf("%d Bloecke ohne Datenbank", len(seite)) })
	if meldungen != 3 {
		t.Errorf("%d Paniken, erwartet drei", meldungen)
	}
}

// Oberhalb des Fensters liest die Reparatur nichts nach: Dort legt der laufende
// Knoten selbst Koepfe ab, die gerade nachgespielt werden.
func TestUnfertig_NurUnterDemFenster_RealDB(t *testing.T) {
	u := unfertigAufbau(t, 743)
	laufend := u.block("laufend", "basis", 11, 10, true)
	u.dag.unreplayedAtBoot = nil
	u.dag.unfertigeUnter = 11
	u.dag.repairUnreplayedBlocks()
	u.zeile(laufend, false)
	u.pruefen("danach", 0, 10, "basis")
}

// langeAbfrage darf laenger dauern als statement_timeout, aber nicht laenger als
// ihre Frist, und laesst die Verbindung mit der alten Grenze zurueck.
func TestLangeAbfrage_RealDB(t *testing.T) {
	truncateDistTestTables(t) // auch das Opt-in-Tor
	adresse, err := url.Parse(os.Getenv("DATABASE_URL"))
	if err != nil || adresse.Host == "" {
		t.Fatalf("DATABASE_URL ist keine Adresse: %v", err)
	}
	fragen := adresse.Query()
	fragen.Set("statement_timeout", "200")
	adresse.RawQuery = fragen.Encode()
	db, err := sql.Open("postgres", adresse.String())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	cs := &ChainState{db: db}
	schlafen := func(ctx context.Context, conn *sql.Conn) error {
		_, err := conn.ExecContext(ctx, `SELECT pg_sleep(0.5)`)
		return err
	}
	if err := cs.langeAbfrage(20*time.Second, schlafen); err != nil {
		t.Errorf("innerhalb der Frist: %v", err)
	}
	var grenze string
	if err := db.QueryRow(`SHOW statement_timeout`).Scan(&grenze); err != nil || grenze != "200ms" {
		t.Errorf("danach gilt %q, %v", grenze, err)
	}
	if err := cs.langeAbfrage(100*time.Millisecond, schlafen); err == nil {
		t.Error("nach der Frist kein Fehler")
	}
	if err := db.QueryRow(`SHOW statement_timeout`).Scan(&grenze); err != nil || grenze != "200ms" {
		t.Errorf("nach der Frist gilt %q, %v", grenze, err)
	}

	// Die Frist gilt fuer alles zusammen, auch wenn jede Abfrage kurz ist, und
	// fuer das Warten auf eine freie Verbindung.
	if err := cs.langeAbfrage(200*time.Millisecond, func(ctx context.Context, conn *sql.Conn) error {
		for i := 0; i < 20; i++ {
			if _, err := conn.ExecContext(ctx, `SELECT pg_sleep(0.05)`); err != nil {
				return err
			}
		}
		return nil
	}); err == nil {
		t.Error("viele kurze Abfragen dauern laenger als die Frist: kein Fehler")
	}
	besetzt, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	ende := make(chan error, 1)
	go func() {
		ende <- cs.langeAbfrage(100*time.Millisecond, func(context.Context, *sql.Conn) error { return nil })
	}()
	select {
	case err := <-ende:
		if err == nil {
			t.Error("keine Verbindung frei: kein Fehler")
		}
	case <-time.After(5 * time.Second):
		t.Error("wartet laenger als die Frist auf eine Verbindung")
	}
	besetzt.Close()
}

// Ist nicht zu lesen, ob ein Block schon nachgespielt ist, wird er nicht
// angewandt. Bei vollem Pool endet jede Abfrage der Hoehe nach ihrer Frist.
func TestUnfertig_NichtLesbarHeisstNichtAnwenden_RealDB(t *testing.T) {
	u := unfertigAufbau(t, 727)
	b := u.block("neu", "basis", 11, 10, false)
	func() {
		if _, err := u.cs.db.Exec(`ALTER TABLE chain_blocks RENAME COLUMN replayed TO replayed_weg`); err != nil {
			t.Fatal(err)
		}
		defer u.cs.db.Exec(`ALTER TABLE chain_blocks RENAME COLUMN replayed_weg TO replayed`)
		if _, err := u.cs.IsBlockReplayedInDB(b.Hash); err == nil {
			t.Error("kein Fehler")
		}
		if u.dag.replayTransactions(b, true) || u.dag.nachgespieltImSpeicher(b.Hash) {
			t.Error("angewandt, obwohl unbekannt ist, ob er schon angewandt ist")
		}
		if !u.dag.elternteilUnfertig(b) {
			t.Error("Elternblock nicht lesbar, gilt aber als fertig")
		}
	}()
	u.pruefen("nicht lesbar", 0, 10, "basis")
	freigeben := vollerPool(t, u.cs)
	hoehe := innerhalb(t, "zustandEnthaelt", kontoAnsichtFrist-time.Second, kontoAnsichtFrist+3*time.Second, func() {
		if _, err := u.dag.zustandEnthaelt(b, false); err == nil {
			t.Error("voller Pool: kein Fehler")
		}
	})
	zeile := innerhalb(t, "IsBlockReplayedInDB", kontoAnsichtFrist-time.Second, kontoAnsichtFrist+3*time.Second, func() {
		if _, err := u.cs.IsBlockReplayedInDB(b.Hash); err == nil {
			t.Error("voller Pool: kein Fehler beim Lesen der Zeile")
		}
	})
	spaetestens := time.After(kontoAnsichtFrist + 5*time.Second)
	for _, fertig := range []chan struct{}{hoehe, zeile} {
		select {
		case <-fertig:
		case <-spaetestens:
			t.Error("eine Abfrage wartet ohne Frist auf eine Verbindung")
		}
	}
	freigeben()
	<-hoehe
	<-zeile
}

// Ein unfertiger Vorfahr, dessen Zeile inzwischen fehlt, wird wie in der
// Reparatur nicht angewandt (OFFEN Nr. 141). Geschwister laufen auf beiden Wegen
// in derselben Reihenfolge.
func TestUnfertig_VorfahrOhneZeileUndReihenfolge_RealDB(t *testing.T) {
	u := unfertigAufbau(t, 729)
	offen := u.block("offen", "basis", 11, 10, true)
	if err := u.cs.DeleteBlockFromDB(offen.Hash); err != nil {
		t.Fatal(err)
	}
	if u.dag.replayInCanonicalOrder(u.block("kind", "offen", 12, 5, false)) {
		t.Error("Kind angenommen, obwohl der Kopf seines Elternblocks fehlt")
	}
	u.pruefen("ohne Zeile", 0, 10, "basis")

	bloecke := []*Block{{Hash: "d", Height: 3}, {Hash: "b", Height: 2, BlueScore: 1}, {Hash: "a", Height: 2, BlueScore: 1}, {Hash: "c", Height: 2, BlueScore: 5}}
	slices.SortFunc(bloecke, func(a, b *Block) int {
		if nachspielReihenfolge(a, b) {
			return -1
		}
		return 1
	})
	reihe := ""
	for _, b := range bloecke {
		reihe += b.Hash
	}
	if reihe != "cabd" {
		t.Errorf("Reihenfolge %s, erwartet cabd", reihe)
	}
}

// Zwei unfertige Geschwister, die der Sender nicht beide decken kann: Die
// Reparatur nimmt wie replayInCanonicalOrder das schwerere zuerst.
func TestUnfertig_ReparaturInKanonischerReihenfolge_RealDB(t *testing.T) {
	u := unfertigAufbau(t, 735)
	u.block("leicht", "basis", 11, 80, true)
	u.block("schwer", "basis", 11, 70, true)
	u.dag.unreplayedAtBoot[1].BlueScore = 5
	u.dag.repairUnreplayedBlocks()
	u.pruefen("nach der Reparatur", 70, 11, "leicht", "schwer")
}

// MISSBRAUCH, doppelte Anwendung: Die Zeile sagt "nachgespielt", der Merker im
// Speicher ist leer, und nur das Lesen der Zeile scheitert; alles danach ginge
// wieder. Der Block wird nicht noch einmal angewandt.
func TestUnfertig_NurDieZeileNichtLesbar_RealDB(t *testing.T) {
	u := unfertigAufbau(t, 745)
	b := u.block("fertig", "basis", 11, 10, false)
	if err := u.cs.SaveBlockToDB(b, false); err != nil {
		t.Fatal(err)
	}
	b.kopfGespeichert = true
	if !u.dag.replayTransactions(b, false) {
		t.Fatal("nicht angewandt")
	}
	u.dag.nachgespieltLeeren()
	sperre, err := u.cs.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer sperre.Rollback()
	if _, err := sperre.Exec(`LOCK TABLE chain_blocks IN ACCESS EXCLUSIVE MODE`); err != nil {
		t.Fatal(err)
	}
	// Nur dieses Lesen zaehlt: Danach wartet sofort die naechste Abfrage der
	// Tabelle, und auch die darf nicht der Grund der Abweisung sein.
	wartet := func() (ja bool) {
		if err := u.cs.db.QueryRow(`SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE datname = current_database()
			AND wait_event_type = 'Lock' AND query LIKE 'SELECT replayed FROM chain_blocks%')`).Scan(&ja); err != nil {
			t.Error(err)
		}
		return ja
	}
	bis := func(was string, ja func() bool) {
		t.Helper()
		for ende := time.Now().Add(15 * time.Second); !ja(); time.Sleep(5 * time.Millisecond) {
			if time.Now().After(ende) {
				t.Fatal(was)
			}
		}
	}
	ergebnis := make(chan bool, 1)
	go func() { ergebnis <- u.dag.replayTransactions(b, false) }()
	bis("das Lesen der Zeile wartet nicht auf die Sperre", wartet)
	bis("das Lesen der Zeile endet nicht", func() bool { return !wartet() })
	sperre.Rollback()
	if <-ergebnis {
		t.Error("angenommen, obwohl unbekannt war, ob er schon angewandt ist")
	}
	u.pruefen("nach dem Lesefehler", 10, 10, "basis")
}

// Der unfertige Elternblock eines unfertigen Vorfahren liegt unter dem
// Ladefenster: Der Vorfahr wartet, bis die Reparatur beide der Reihe nach
// nachgespielt hat.
func TestUnfertig_VorfahrWartetAufSeinenElternblock_RealDB(t *testing.T) {
	u := unfertigAufbau(t, 747)
	alt := u.block("alt", "basis", 11, 90, true)
	kind := u.block("kind", "alt", 12, 5, true)
	enkel := u.block("enkel", "kind", 13, 1, false)
	delete(u.dag.blocks, alt.Hash)
	u.dag.unreplayedAtBoot = slices.DeleteFunc(u.dag.unreplayedAtBoot, func(b *Block) bool { return b.Hash == alt.Hash })
	u.dag.unfertigeUnter = 12
	if u.dag.replayInCanonicalOrder(enkel) {
		t.Error("Enkel angenommen, obwohl ein Vorfahr auf seinen Elternblock wartet")
	}
	u.zeile(kind, false)
	u.pruefen("vor der Reparatur", 0, 10, "basis")
	u.dag.repairUnreplayedBlocks()
	if !u.dag.replayInCanonicalOrder(enkel) {
		t.Error("Enkel nach der Reparatur abgewiesen")
	}
	u.pruefen("nach der Reparatur", 96, 12, "basis", "kind")
}

// Eine frische Kopie eines unfertigen Blocks bis bootHeight gilt als angewandt
// (zustandEnthaelt). Die Reparatur glaubt der Zeile, nicht diesem Merker.
func TestUnfertig_ReparaturGlaubtDerZeile_RealDB(t *testing.T) {
	u := unfertigAufbau(t, 749)
	offen := u.block("offen", "davor", 9, 10, true)
	kopie := *offen
	kopie.NichtNachgespielt = false
	if !u.dag.replayTransactions(&kopie, false) || !u.dag.nachgespieltImSpeicher(offen.Hash) {
		t.Fatal("die Kopie gilt nicht als angewandt; dann prueft der Test nichts")
	}
	u.dag.repairUnreplayedBlocks()
	u.zeile(offen, true)
	u.pruefen("nach der Reparatur", 10, 10, "basis", "offen")
	u.dag.unreplayedAtBoot = []*Block{offen}
	u.dag.repairUnreplayedBlocks()
	u.pruefen("zweite Reparatur", 10, 10, "basis", "offen")
}

// MISSBRAUCH, Doppelsignatur: Ein Resync im laufenden Prozess loescht die eigenen
// Bloecke ueber dem Snapshot. Kommt einer von einem Peer zurueck und ist noch
// nicht nachgespielt, entsteht auf seiner Hoehe kein zweiter, obwohl dieser
// Prozess sie schon einmal erzeugt hat.
func TestUnfertig_KeinZweiterBlockNachResync_RealDB(t *testing.T) {
	u := unfertigAufbau(t, 751)
	selbst := "0x00000000000000000000000000000000000000ba"
	u.dag.selfProposer, u.dag.nodeID = selbst, selbst
	u.dag.bootTime = time.Now().Add(-time.Minute)
	loeschen := func() { u.cs.db.Exec(`DELETE FROM chain_blocks WHERE lower(proposer) = $1`, selbst) }
	loeschen()
	t.Cleanup(loeschen)
	u.dag.producedHeights = map[int64]bool{11: true}
	u.dag.vorgaengerUebernommen.Store(true)
	if err := u.dag.RefreshBootHeightAfterSnapshotImport(true); err != nil {
		t.Fatal(err)
	}
	basis := &Block{Hash: "basis" + u.marke, Height: 10}
	u.dag.blocks, u.dag.tips = map[string]*Block{basis.Hash: basis}, map[string]bool{basis.Hash: true}
	u.dag.height, u.dag.bootHeight = 10, 10
	zurueck := u.block("zurueck", "basis", 11, 10, true)
	vorgaenger := u.block("vorgaenger", "davor", 9, 1, false)
	if err := u.cs.SaveBlockToDB(vorgaenger, true); err != nil {
		t.Fatal(err)
	}
	for b, zeit := range map[*Block]int64{zurueck: time.Now().Unix(), vorgaenger: u.dag.bootTime.Unix() - 60} {
		if _, err := u.cs.db.Exec(`UPDATE chain_blocks SET proposer = $2, timestamp = $3 WHERE hash = $1`, b.Hash, selbst, zeit); err != nil {
			t.Fatal(err)
		}
	}
	produktionLetzterGrnd.Store("")
	if b := u.dag.ProduceBlock(); b != nil {
		t.Fatalf("zweiter eigener Block #%d auf %v", b.Height, b.ParentHashes)
	}
	if grund, _ := produktionLetzterGrnd.Load().(string); grund != "zweite_instanz_gleiche_hoehe" {
		t.Fatalf("Grund %q", grund)
	}
	if !u.dag.ownsProducedHeight(9) {
		t.Error("der nachgespielte Block des Vorgaengers gilt nach dem Resync als fremd")
	}
}

// Viele unfertige Bloecke: Die Reparatur haelt hoechstens eine Seite im Speicher,
// trennt keine Hoehe, laesst nach einem gescheiterten Block nichts aus und
// berichtigt die Zeilen im Snapshot, ohne sie zu laden.
func TestUnfertig_Seitenweise_RealDB(t *testing.T) {
	u := unfertigAufbau(t, 753)
	jeSeite := unfertigeJeSeite
	unfertigeJeSeite = 2
	defer func() { unfertigeJeSeite = jeSeite }()
	u.konfig("snapshot_import_height", "4")
	imSnapshot := []*Block{u.block("s3", "genesis", 3, 50, true), u.block("s4", "s3", 4, 50, true)}
	fuenf := u.block("h5", "s4", 5, 1, true)
	u.block("h6a", "h5", 6, 1, true)
	u.block("h6b", "h5", 6, 1, true)
	u.block("h6c", "h5", 6, 1, true)
	sieben := []*Block{u.block("h7a", "h6a", 7, 1, true), u.block("h7b", "h6a", 7, 1, true)}
	u.block("h8a", "h6b", 8, 1, true)
	wartet := u.block("h8b", "h7a", 8, 1, true)
	neun := u.block("h9", "h8a", 9, 1, true)
	u.dag.blocks, u.dag.unreplayedAtBoot = map[string]*Block{"basis" + u.marke: u.dag.blocks["basis"+u.marke]}, nil
	u.dag.unfertigeUnter = 9 // h9 liegt im Fenster, oben ebenso
	oben := u.block("oben", "h9", 9, 1, true)
	delete(u.dag.blocks, oben.Hash)
	u.dag.unreplayedAtBoot = nil
	// Eine Seite nur mit unlesbaren Bloecken: Danach geht es weiter, und wer auf
	// einen davon baut, wartet.
	for _, b := range sieben {
		if _, err := u.cs.db.Exec(`UPDATE chain_blocks SET parent_hashes = 'kaputt' WHERE hash = $1`, b.Hash); err != nil {
			t.Fatal(err)
		}
	}
	// Solange ein Resync laeuft, gilt die Hoehe des Snapshots nicht: Keine Zeile
	// wird berichtigt.
	frist := reparaturTorFrist
	reparaturTorFrist = 50 * time.Millisecond
	oeffnen := u.dag.resyncTorSchliessen()
	if err := u.dag.unfertigeImSnapshotBerichtigen(9); err == nil {
		t.Error("waehrend eines Resyncs berichtigt")
	}
	oeffnen()
	reparaturTorFrist = frist
	for _, b := range imSnapshot {
		u.zeile(b, false)
	}
	var seiten []string
	u.dag.unfertigeUnterFenster(func(seite []*Block) {
		namen := []string{}
		for _, b := range seite {
			namen = append(namen, strings.TrimSuffix(b.Hash, u.marke))
		}
		slices.Sort(namen)
		seiten = append(seiten, strings.Join(namen, " "))
	})
	if ist := strings.Join(seiten, "|"); ist != "h5 h6a h6b h6c||h8a h8b" {
		t.Errorf("Seiten %q", ist)
	}
	for _, b := range imSnapshot {
		u.zeile(b, true)
	}
	if log := logVon(t, func() { u.dag.repairUnreplayedBlocks() }); !strings.Contains(log, "Done: 5 block(s) repaired, 1 failed") {
		t.Errorf("gezaehlt ueber alle Seiten: %s", log)
	}
	u.zeile(fuenf, true)
	for _, b := range append(sieben, wartet, neun) {
		u.zeile(b, false)
	}
	u.pruefen("nach der Reparatur", 5, 10, "basis")
}

// markierenScheitert laesst das Markieren von b so oft scheitern: der Block wird
// angewandt und zurueckgerollt, wie bei einem kurzen Fehler der Datenbank.
// versuche zaehlt, wie oft es versucht wurde.
func (u *unfertigTest) markierenScheitert(b *Block, mal int) (versuche func() int, weg func()) {
	u.t.Helper()
	ausfuehren := func(q string) {
		u.t.Helper()
		if _, err := u.cs.db.Exec(q); err != nil {
			u.t.Fatal(err)
		}
	}
	weg = func() {
		ausfuehren(`DROP TRIGGER IF EXISTS markieren_kaputt ON chain_blocks; DROP FUNCTION IF EXISTS markieren_kaputt; DROP SEQUENCE IF EXISTS markieren_versuche`)
	}
	weg()
	u.t.Cleanup(weg)
	ausfuehren(`CREATE SEQUENCE markieren_versuche`)
	ausfuehren(fmt.Sprintf(`CREATE FUNCTION markieren_kaputt() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
		IF nextval('markieren_versuche') <= %d THEN RAISE EXCEPTION 'markieren kaputt'; END IF; RETURN NEW; END $$`, mal))
	ausfuehren(fmt.Sprintf(`CREATE TRIGGER markieren_kaputt BEFORE UPDATE ON chain_blocks FOR EACH ROW
		WHEN (OLD.hash = '%s' AND NEW.replayed) EXECUTE FUNCTION markieren_kaputt()`, b.Hash))
	return func() (n int) {
		if err := u.cs.db.QueryRow(`SELECT CASE WHEN is_called THEN last_value ELSE 0 END FROM markieren_versuche`).Scan(&n); err != nil {
			u.t.Error(err)
		}
		return n
	}, weg
}

// altUndKind: alt liegt unter dem Ladefenster, sein Kind darin; beide unfertig.
func altUndKind(t *testing.T, n int) (u *unfertigTest, alt, kind *Block) {
	u = unfertigAufbau(t, n)
	alt, kind = u.block("alt", "basis", 11, 90, true), u.block("kind", "alt", 12, 5, true)
	delete(u.dag.blocks, alt.Hash)
	u.dag.unreplayedAtBoot = slices.DeleteFunc(u.dag.unreplayedAtBoot, func(b *Block) bool { return b.Hash == alt.Hash })
	u.dag.unfertigeUnter = 12
	return u, alt, kind
}

// Ein Block unter dem Ladefenster scheitert nur voruebergehend (OFFEN Nr. 188):
// Der naechste Versuch holt ihn und seinen Nachfahren nach, der Reihe nach und
// jeden einmal; wer weiter scheitert, bleibt allein offen. Einen Kopf, den der
// laufende Knoten gerade erst abgelegt hat, fasst er nicht an.
func TestUnfertig_GescheiterteNochmal_RealDB(t *testing.T) {
	u, alt, kind := altUndKind(t, 755)
	unlesbar := u.block("unlesbar", "basis", 11, 1, true)
	stur := u.block("stur", "unlesbar", 12, 1, true) // sein Elternblock ist nie zu lesen
	if _, err := u.cs.db.Exec(`UPDATE chain_blocks SET parent_hashes = 'kaputt' WHERE hash = $1`, unlesbar.Hash); err != nil {
		t.Fatal(err)
	}
	u.dag.unreplayedAtBoot = slices.DeleteFunc(u.dag.unreplayedAtBoot, func(b *Block) bool { return b.Hash == unlesbar.Hash })
	u.markierenScheitert(alt, 2)
	offen := u.dag.repairUnreplayedBlocks()
	fremd := u.block("fremd", "basis", 11, 1, false)
	if err := u.cs.SaveBlockToDB(fremd, false); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 2; i++ {
		if len(offen) != 3 || !offen[alt.Hash] || !offen[kind.Hash] || !offen[stur.Hash] {
			t.Fatalf("offen nach Versuch %d: %v", i, offen)
		}
		u.pruefen(fmt.Sprintf("Versuch %d", i), 0, 10, "basis")
		offen = u.dag.gescheiterteNochmal(offen)
	}
	if len(offen) != 1 || !offen[stur.Hash] {
		t.Errorf("danach offen: %v, erwartet nur den, dessen Elternblock nicht zu lesen ist", offen)
	}
	u.zeile(stur, false)
	u.zeile(alt, true)
	u.zeile(kind, true)
	u.zeile(fremd, false)
	u.pruefen("nachgeholt", 95, 12, "basis", "kind")
}

// Der gescheiterte Elternblock steht beim naechsten Versuch nicht mehr unfertig
// in chain_blocks: Hat ihn der gewoehnliche Weg nachgespielt, kommt sein Kind
// dran. Fehlt seine Zeile, wartet das Kind; sonst fehlte seine Wirkung.
func TestUnfertig_ElternblockInzwischen_RealDB(t *testing.T) {
	for _, nachgespielt := range []bool{true, false} {
		u, alt, kind := altUndKind(t, 757)
		_, weg := u.markierenScheitert(alt, 1)
		offen := u.dag.repairUnreplayedBlocks()
		weg()
		q := `UPDATE chain_blocks SET replayed = true WHERE hash = $1`
		if !nachgespielt {
			q = `DELETE FROM chain_blocks WHERE hash = $1`
		}
		if _, err := u.cs.db.Exec(q, alt.Hash); err != nil {
			t.Fatal(err)
		}
		offen = u.dag.gescheiterteNochmal(offen)
		u.zeile(kind, nachgespielt)
		if nachgespielt != (offen == nil) {
			t.Errorf("Elternblock nachgespielt %v, danach offen %v", nachgespielt, offen)
		}
	}
}

// Ist nicht zu lesen, ob der Elternblock inzwischen nachgespielt ist, wartet das
// Kind (OFFEN Nr. 202).
func TestUnfertig_InzwischenNichtLesbar_RealDB(t *testing.T) {
	u := unfertigAufbau(t, 765)
	alt := u.block("alt", "basis", 11, 90, true)
	if _, err := u.cs.db.Exec(`UPDATE chain_blocks SET replayed = true WHERE hash = $1`, alt.Hash); err != nil {
		t.Fatal(err)
	}
	if !u.dag.inzwischenNachgespielt(alt.Hash) {
		t.Fatal("die Zeile sagt nachgespielt")
	}
	db := u.cs.db
	defer func() { u.cs.db = db }()
	zu, err := sql.Open("postgres", os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	zu.Close()
	u.cs.db = zu
	if u.dag.inzwischenNachgespielt(alt.Hash) {
		t.Error("nicht lesbar gilt als nachgespielt")
	}
}

// Eine Panik in einem wiederholten Versuch beendet nur diesen: Der naechste holt
// den Block und sein Kind nach (OFFEN Nr. 202).
func TestUnfertig_PanikImVersuch_RealDB(t *testing.T) {
	u, alt, kind := altUndKind(t, 767)
	pause := unfertigePause
	unfertigePause = 10 * time.Millisecond
	defer func() { unfertigePause = pause }()
	NewEVMRPCServer(u.dag, u.cs)
	u.markierenScheitert(alt, 1)
	// Durch das Tor gehen je Durchgang erst das Berichtigen, dann alt. Der vierte
	// Gang ist alt im ersten wiederholten Versuch.
	var gaenge atomic.Int32
	resyncTorZwischenHaken = func() {
		if gaenge.Add(1) == 4 {
			panic("Versuch kaputt (Test)")
		}
	}
	defer func() { resyncTorZwischenHaken = nil }()
	u.dag.UnfertigeBloeckeNachholen()
	for ende := time.Now().Add(20 * time.Second); !u.dag.nachgespieltImSpeicher(kind.Hash); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(ende) {
			t.Fatalf("nach der Panik kein weiterer Versuch (%d Gaenge)", gaenge.Load())
		}
	}
	u.dag.replayMu.Lock() // das Einhaengen abwarten
	u.dag.replayMu.Unlock()
	if n := gaenge.Load(); n < 7 {
		t.Errorf("%d Gaenge durch das Tor, erwartet mindestens sieben", n)
	}
	u.pruefen("danach", 95, 12, "basis", "kind")
}

// Gescheiterte Versuche der Reparatur zaehlen in die Replay-Mauer (OFFEN
// Nr. 202): An der Schwelle heilt sich der Knoten, wenn ein anderer Erzeuger auf
// den Block gebaut hat. Fuehrt ihn nur sein eigener Erzeuger, heilt er sich
// nicht.
func TestUnfertig_VersucheZaehlenInDieMauer_RealDB(t *testing.T) {
	geheilt := heilungMerken(t)
	for _, belegt := range []bool{true, false} {
		u, alt, _ := altUndKind(t, 769)
		_, weg := u.markierenScheitert(alt, math.MaxInt32)
		waise := &Block{Hash: "waise" + u.marke, Height: 12, ParentHashes: []string{alt.Hash}, Proposer: alt.Proposer}
		if belegt {
			waise.Proposer = "0xanderer"
		}
		u.dag.orphans = map[string][]*Block{alt.Hash: {waise}}
		offen := u.dag.repairUnreplayedBlocks()
		for i := 2; i <= replayMauerSchwelle; i++ {
			if n := u.dag.ReplayMauerStand()["folgen"]; n != i-1 {
				t.Errorf("vor Versuch %d gezaehlt: %v", i, n)
			}
			select {
			case g := <-geheilt:
				t.Fatalf("Heilung vor der Schwelle: %s", g)
			default:
			}
			offen = u.dag.gescheiterteNochmal(offen)
		}
		heilt := false
		for ende := time.Now().Add(20 * time.Second); !heilt && u.dag.replayMauer.abgewehrt.Load() == 0; {
			select {
			case <-geheilt:
				heilt = true
			case <-time.After(2 * time.Millisecond):
				if time.Now().After(ende) {
					t.Fatal("an der Schwelle geschieht nichts")
				}
			}
		}
		if heilt != belegt {
			t.Errorf("belegt %v, geheilt %v", belegt, heilt)
		}
		weg()
	}
}

// Zwischen dem Lesen und dem Anwenden verschwindet die Zeile eines Blocks unter
// dem Fenster. Er scheitert, und sein Kind im Fenster wartet auf ihn, obwohl
// chain_blocks den Elternblock nicht mehr kennt.
func TestUnfertig_OffeneSeitenHaltenDasFensterAuf_RealDB(t *testing.T) {
	u, alt, kind := altUndKind(t, 759)
	durchgaenge := 0
	resyncTorZwischenHaken = func() {
		if durchgaenge++; durchgaenge == 2 { // der erste berichtigt den Snapshot
			if err := u.cs.DeleteBlockFromDB(alt.Hash); err != nil {
				t.Error(err)
			}
		}
	}
	defer func() { resyncTorZwischenHaken = nil }()
	if offen := u.dag.repairUnreplayedBlocks(); len(offen) != 2 || durchgaenge != 2 {
		t.Errorf("offen %v nach %d Durchgaengen, erwartet beide nach zwei", offen, durchgaenge)
	}
	u.zeile(kind, false)
	u.pruefen("Elternblock fehlt", 0, 10, "basis")
}

// Scheitert ein Block immer wieder, werden die Abstaende laenger; sobald es geht,
// ist er dran, und danach endet die Reparatur.
func TestUnfertig_VersucheWerdenSeltener_RealDB(t *testing.T) {
	u, alt, kind := altUndKind(t, 761)
	pause := unfertigePause
	unfertigePause = 10 * time.Millisecond
	defer func() { unfertigePause = pause }()
	NewEVMRPCServer(u.dag, u.cs)
	versuche, weg := u.markierenScheitert(alt, math.MaxInt32)
	u.dag.UnfertigeBloeckeNachholen()
	time.Sleep(1500 * time.Millisecond)
	if n := versuche(); n < 2 || n > 8 {
		t.Errorf("%d Versuche in 1,5 s, erwartet zwei bis acht", n)
	}
	weg()
	for ende := time.Now().Add(20 * time.Second); !u.dag.nachgespieltImSpeicher(kind.Hash); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(ende) {
			t.Fatal("kein weiterer Versuch")
		}
	}
	u.dag.replayMu.Lock() // das Einhaengen abwarten
	u.dag.replayMu.Unlock()
	u.pruefen("danach", 95, 12, "basis", "kind")
}

// Das Berichtigen haelt einen Resync nur einen Abschnitt lang auf. Zwischen zwei
// Abschnitten kommt er dran, und danach gilt seine Hoehe.
func TestUnfertig_BerichtigenInAbschnitten_RealDB(t *testing.T) {
	u := unfertigAufbau(t, 763)
	jeSeite, frist := unfertigeJeSeite, reparaturTorFrist
	unfertigeJeSeite, reparaturTorFrist = 2, 50*time.Millisecond
	defer func() { unfertigeJeSeite, reparaturTorFrist, resyncTorZwischenHaken = jeSeite, frist, nil }()
	u.konfig("snapshot_import_height", "7")
	var bloecke []*Block
	for h := int64(1); h <= 8; h++ {
		bloecke = append(bloecke, u.block(fmt.Sprint("s", h), "davor", h, 1, true))
	}
	stand := func(wo string, bis int64) {
		t.Helper()
		for _, b := range bloecke {
			if _, ist := kopfZeile(t, u.cs, b.Hash); ist != (b.Height <= bis) {
				t.Errorf("%s: Block #%d nachgespielt %v", wo, b.Height, ist)
			}
		}
	}
	durchgaenge := 0
	var oeffnen func()
	resyncTorZwischenHaken = func() {
		if durchgaenge++; durchgaenge == 2 {
			oeffnen = u.dag.resyncTorSchliessen()
		}
	}
	if err := u.dag.unfertigeImSnapshotBerichtigen(9); err == nil {
		t.Error("ein Resync laeuft, aber kein Fehler")
	}
	resyncTorZwischenHaken = nil
	if err := u.dag.warteBisResyncTorLeer(time.Second); err != nil {
		t.Error(err)
	}
	stand("ein Resync kommt dazwischen", 2)
	oeffnen()
	resyncTorZwischenHaken = func() { // nach dem ersten Abschnitt gilt eine andere Hoehe
		if durchgaenge++; u.cs.getConfigValueDB("snapshot_import_height") == "7" {
			if _, ist := kopfZeile(t, u.cs, bloecke[3].Hash); ist {
				u.konfig("snapshot_import_height", "5")
			}
		}
	}
	if err := u.dag.unfertigeImSnapshotBerichtigen(9); err != nil {
		t.Error(err)
	}
	stand("kleinere Hoehe nach dem Resync", 5)
	resyncTorZwischenHaken = nil
	u.konfig("snapshot_import_height", "7")
	if err := u.dag.unfertigeImSnapshotBerichtigen(7); err != nil {
		t.Error(err)
	}
	stand("nur unter der verlangten Hoehe", 6)
}

// MISSBRAUCH, Resync gesperrt: Kommt ein Abschnitt an chain_blocks nicht heran,
// gibt er das Tor frei, bevor ein wartender Resync aufgibt.
func TestUnfertig_BerichtigenGibtDasTorFrei_RealDB(t *testing.T) {
	if berichtigenFrist >= resyncTorLeerMax {
		t.Errorf("ein Abschnitt dauert bis zu %s, ein Resync wartet nur %s", berichtigenFrist, resyncTorLeerMax)
	}
	u := unfertigAufbau(t, 765)
	u.konfig("snapshot_import_height", "11")
	offen := u.block("offen", "basis", 11, 10, true)
	frist := berichtigenFrist
	berichtigenFrist = 300 * time.Millisecond
	defer func() { berichtigenFrist = frist }()
	sperre, err := u.cs.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer sperre.Rollback()
	if _, err := sperre.Exec(`LOCK TABLE chain_blocks IN ACCESS EXCLUSIVE MODE`); err != nil {
		t.Fatal(err)
	}
	fertig := innerhalb(t, "berichtigen", 200*time.Millisecond, 10*time.Second, func() {
		if err := u.dag.unfertigeImSnapshotBerichtigen(12); err == nil {
			t.Error("gesperrte Tabelle, aber kein Fehler")
		}
	})
	select {
	case <-fertig:
	case <-time.After(20 * time.Second):
		t.Error("haelt das Tor, solange die Tabelle gesperrt ist")
	}
	sperre.Rollback()
	<-fertig
	if err := u.dag.warteBisResyncTorLeer(time.Second); err != nil {
		t.Error(err)
	}
	u.zeile(offen, false)
}
