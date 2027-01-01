package keeper

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"
)

// OFFEN Nr. 167: Nach einem Resync ohne Checkpoint-Block steht max_block_height
// auf 0, die alten Bloecke liegen aber noch in chain_blocks. Der naechste Start
// las dann alle in den Speicher statt nur der letzten startupLoadWindow.

// ladefensterBloecke legt je Hoehe einen Block in chain_blocks ab.
func ladefensterBloecke(t *testing.T, cs *ChainState, hoehen ...int64) {
	t.Helper()
	t.Cleanup(func() {
		if _, err := cs.db.Exec(`DELETE FROM chain_blocks WHERE hash LIKE 'ladefenster-%'`); err != nil {
			t.Error(err)
		}
	})
	for _, h := range hoehen {
		b := &Block{Hash: fmt.Sprintf("ladefenster-%d", h), Height: h, ParentHashes: []string{fmt.Sprintf("ladefenster-%d", h-1)}, Proposer: "0xtest", Timestamp: time.Now().Unix()}
		if err := cs.SaveBlockToDB(b, true); err != nil {
			t.Fatal(err)
		}
	}
}

// ladefensterOffen macht aus dem Block auf hoehe einen, dessen Nachspielen ein
// Absturz abgebrochen hat.
func ladefensterOffen(t *testing.T, cs *ChainState, hoehe int64) {
	t.Helper()
	erg, err := cs.db.Exec(`UPDATE chain_blocks SET replayed = false WHERE hash = $1`, fmt.Sprintf("ladefenster-%d", hoehe))
	if err != nil {
		t.Fatal(err)
	}
	if n, err := erg.RowsAffected(); err != nil || n != 1 {
		t.Fatalf("%d Zeilen geaendert, %v", n, err)
	}
}

// Das echte NewBlockchain in einem eigenen Prozess: Zahl der Bloecke, Hoehe,
// bootHeight und Spitzen. Ist chain_blocks nicht zu lesen, endet der Prozess mit
// Code 1.
func TestNewBlockchain_LadefensterNachResync_RealDB(t *testing.T) {
	const kind = "LADEFENSTER_KIND"
	if art := os.Getenv(kind); art != "" {
		cs := NewChainState("unused-ladefenster-kind.json")
		if art == "ohne-bloecke" {
			if _, err := cs.db.Exec(`ALTER TABLE chain_blocks RENAME TO chain_blocks_weg`); err != nil {
				t.Fatal(err)
			}
		}
		dag := NewBlockchain("ladefenster-kind", cs)
		var spitzen []string
		for hash := range dag.tips {
			if !dag.blocks[hash].IsGenesis {
				spitzen = append(spitzen, strings.TrimPrefix(hash, "ladefenster-"))
			}
		}
		slices.Sort(spitzen)
		vorgemerkt := []int64{}
		for _, b := range dag.unreplayedAtBoot {
			vorgemerkt = append(vorgemerkt, b.Height)
			if im := dag.blocks[b.Hash]; im == b || !im.NichtNachgespielt {
				t.Fatalf("Block %d: vorgemerkt ohne eigene Kopie oder im Speicher nicht als unfertig", b.Height)
			}
		}
		slices.Sort(vorgemerkt)
		fmt.Printf("KIND Hoehe %d bootHeight %d Spitzen %v Vorgemerkt %v Unter %d\n", dag.Height(), dag.bootHeight, spitzen, vorgemerkt, dag.unfertigeUnter)
		os.Stdout.Sync()
		os.Exit(0)
	}
	start := func(art string) (string, error) {
		cmd := exec.Command(os.Args[0], "-test.run=^TestNewBlockchain_LadefensterNachResync_RealDB$")
		cmd.Env = append(os.Environ(), kind+"="+art)
		aus, err := cmd.CombinedOutput()
		return string(aus), err
	}
	const oben = int64(900_005_000)
	unten := oben - startupLoadWindow
	cs, _ := finalitaetTestAufbau(t, "", "", "")
	ladefensterBloecke(t, cs, 5, 900_000_000, unten-1, unten, oben)
	type fall struct {
		hoehe    string
		geladen  int
		boot     int64
		erwartet string
		offen    []int64
	}
	pruefen := func(name string, f fall) {
		t.Helper()
		if f.hoehe != "" {
			if err := cs.setConfigValueDB("max_block_height", f.hoehe); err != nil {
				t.Fatal(err)
			}
		} else if _, err := cs.db.Exec(`DELETE FROM chain_config WHERE key = 'max_block_height'`); err != nil {
			t.Fatal(err)
		}
		aus, err := start("1")
		erwartet := fmt.Sprintf("KIND Hoehe %d bootHeight %d Spitzen %s Vorgemerkt %v Unter %d\n", f.boot, f.boot, f.erwartet, append([]int64{}, f.offen...), f.boot-startupLoadWindow)
		if err != nil || !strings.Contains(aus, erwartet) || !strings.Contains(aus, fmt.Sprintf("Restored %d durable block(s)", f.geladen)) {
			t.Errorf("%s, max_block_height %q: %v, erwartet %d geladene Bloecke und %q\n%s", name, f.hoehe, err, f.geladen, erwartet, aus)
		}
	}
	beide, nurOben := fmt.Sprintf("[%d %d]", unten, oben), fmt.Sprintf("[%d]", oben)
	for _, f := range []fall{
		{"0", 2, oben, beide, nil},
		{"", 2, oben, beide, nil},
		// Der Knoten laeuft die Kette nach dem Resync gerade von unten ab.
		{"900000001", 2, oben, beide, nil},
		{fmt.Sprint(oben), 2, oben, beide, nil},
		{fmt.Sprint(oben + 1), 1, oben + 1, nurOben, nil},
	} {
		pruefen("gewoehnlich", f)
	}
	// Direkt ueber der Spitze und weit ueber der Kette liegt je ein Block,
	// dessen Nachspielen ein Absturz abgebrochen hat. Beide sind geladen, aber
	// Hoehe, bootHeight und Spitzen bleiben bei der eigenen Kette (OFFEN Nr. 171).
	// Der unfertige Block unter dem Fenster ist nicht vorgemerkt, ihn liest erst
	// die Reparatur (unfertigeUnterFenster).
	ladefensterOffen(t, cs, unten-1)
	fern := oben + 2*startupLoadWindow
	var vorgemerkt []int64
	for i, offen := range []int64{oben + 1, fern} {
		vorgemerkt = append(vorgemerkt, offen)
		ladefensterBloecke(t, cs, offen)
		ladefensterOffen(t, cs, offen)
		for _, hoehe := range []string{"0", fmt.Sprint(oben)} {
			pruefen("abgebrochen", fall{hoehe, 3 + i, oben, beide, vorgemerkt})
		}
	}
	aus, err := start("ohne-bloecke")
	if _, zurueck := cs.db.Exec(`ALTER TABLE chain_blocks_weg RENAME TO chain_blocks`); zurueck != nil {
		t.Fatal(zurueck)
	}
	var ende *exec.ExitError
	if !errors.As(err, &ende) || ende.ExitCode() != 1 || strings.Count(aus, "FATAL") != 1 ||
		!strings.Contains(aus, "FATAL: could not read the stored height: highest block in chain_blocks") {
		t.Errorf("chain_blocks nicht zu lesen: %v, erwartet Code 1 mit einer Meldung\n%s", err, aus)
	}
}

// Fehlt die Spalte replayed noch (neue Datenbank), legt ladefensterHoehe sie an.
func TestLadefensterHoehe_OhneSpalteReplayed_RealDB(t *testing.T) {
	cs, _ := finalitaetTestAufbau(t, "5000", "", "")
	const oben = int64(900_005_000)
	ladefensterBloecke(t, cs, oben)
	if _, err := cs.db.Exec(`ALTER TABLE chain_blocks RENAME COLUMN replayed TO replayed_weg`); err != nil {
		t.Fatal(err)
	}
	h, err := cs.ladefensterHoehe(context.Background())
	for _, s := range []string{`ALTER TABLE chain_blocks DROP COLUMN IF EXISTS replayed`, `ALTER TABLE chain_blocks RENAME COLUMN replayed_weg TO replayed`} {
		if _, err := cs.db.Exec(s); err != nil {
			t.Fatal(err)
		}
	}
	if err != nil || h != oben {
		t.Errorf("Hoehe %d, %v, erwartet %d", h, err, oben)
	}
}

// Eine Sicherung (pg_dump) haelt chain_blocks mit ACCESS SHARE, bis sie fertig
// ist. Der Knoten startet trotzdem: Das Lesen der Hoehe wartet nicht auf sie.
func TestLadefensterHoehe_WaehrendEinerSicherung_RealDB(t *testing.T) {
	cs, _ := finalitaetTestAufbau(t, "5000", "", "")
	const oben = int64(900_005_000)
	ladefensterBloecke(t, cs, oben)
	sicherung, err := cs.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer sicherung.Rollback()
	if _, err := sicherung.Exec(`LOCK TABLE chain_blocks IN ACCESS SHARE MODE`); err != nil {
		t.Fatal(err)
	}
	<-innerhalb(t, "Sicherung laeuft", 0, kontoAnsichtFrist-time.Second, func() {
		if h, err := cs.ladefensterHoehe(context.Background()); err != nil || h != oben {
			t.Errorf("Hoehe %d, %v, erwartet %d", h, err, oben)
		}
		neu := &ChainState{db: cs.db}
		neu.ensureReplayedColumn()
	})
}

// Ist eine der beiden Hoehen nicht zu lesen, ist das ein Fehler, nie die andere
// Hoehe allein, und zwar begrenzt.
func TestLadefensterHoehe_NichtLesbar_RealDB(t *testing.T) {
	cs, _ := finalitaetTestAufbau(t, "5000", "", "")
	cs.ensureReplayedColumn() // Als erster Test in einer neuen Datenbank faende er sie sonst nicht.
	if err := cs.setConfigValueDB("max_block_height", "kaputt"); err != nil {
		t.Fatal(err)
	}
	if h, err := cs.ladefensterHoehe(context.Background()); err == nil {
		t.Errorf("max_block_height unlesbar: Hoehe %d ohne Fehler", h)
	}
	if err := cs.setConfigValueDB("max_block_height", "5000"); err != nil {
		t.Fatal(err)
	}
	// Beide Tabellen sind gesperrt, chain_config nur die ersten drei Sekunden:
	// Die Frist gilt fuer alle Abfragen zusammen, nicht fuer jede neu. Mit der
	// Spalte replayed wartet das Lesen der Hoehe, ohne sie schon ihr Anlegen.
	for _, name := range []string{"Spalte da", "Spalte fehlt"} {
		if name == "Spalte fehlt" {
			if _, err := cs.db.Exec(`ALTER TABLE chain_blocks RENAME COLUMN replayed TO replayed_weg`); err != nil {
				t.Fatal(err)
			}
		}
		sperren := map[string]*sql.Tx{"chain_config": nil, "chain_blocks": nil}
		for tabelle := range sperren {
			tx, err := cs.db.Begin()
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback()
			if _, err := tx.Exec(`LOCK TABLE ` + tabelle + ` IN ACCESS EXCLUSIVE MODE`); err != nil {
				t.Fatal(err)
			}
			sperren[tabelle] = tx
		}
		gesperrt := innerhalb(t, "chain_blocks gesperrt, "+name, kontoAnsichtFrist-time.Second, kontoAnsichtFrist+2*time.Second, func() {
			if h, err := cs.ladefensterHoehe(context.Background()); err == nil {
				t.Errorf("chain_blocks gesperrt, %s: Hoehe %d ohne Fehler", name, h)
			}
		})
		time.Sleep(3 * time.Second)
		if err := sperren["chain_config"].Rollback(); err != nil {
			t.Fatal(err)
		}
		<-gesperrt
		if err := sperren["chain_blocks"].Rollback(); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := cs.db.Exec(`ALTER TABLE chain_blocks RENAME COLUMN replayed_weg TO replayed`); err != nil {
		t.Fatal(err)
	}
	// Ohne die Tabelle scheitert schon das Nachsehen nach der Spalte replayed,
	// ohne die Spalte height erst die Abfrage.
	for name, s := range map[string][2]string{
		"Tabelle weg": {`ALTER TABLE chain_blocks RENAME TO chain_blocks_weg`, `ALTER TABLE chain_blocks_weg RENAME TO chain_blocks`},
		"Spalte weg":  {`ALTER TABLE chain_blocks RENAME COLUMN height TO height_weg`, `ALTER TABLE chain_blocks RENAME COLUMN height_weg TO height`},
	} {
		if _, err := cs.db.Exec(s[0]); err != nil {
			t.Fatal(err)
		}
		h, err := cs.ladefensterHoehe(context.Background())
		if _, zurueck := cs.db.Exec(s[1]); zurueck != nil {
			t.Fatal(zurueck)
		}
		if err == nil || !strings.Contains(err.Error(), "highest block in chain_blocks") {
			t.Errorf("%s: Hoehe %d, Fehler %v", name, h, err)
		}
	}
	freigeben := vollerPool(t, cs)
	<-innerhalb(t, "voller Pool", kontoAnsichtFrist-time.Second, kontoAnsichtFrist+3*time.Second, func() {
		if h, err := cs.ladefensterHoehe(context.Background()); err == nil {
			t.Errorf("voller Pool: Hoehe %d ohne Fehler", h)
		}
	})
	freigeben()
}
