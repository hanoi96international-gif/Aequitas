package keeper

import (
	"fmt"
	"slices"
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
		if offen, err := u.cs.LoadUnreplayedBlocksFromDB(); err != nil || slices.ContainsFunc(offen, func(b *Block) bool { return b.Hash == enthalten.Hash }) {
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
