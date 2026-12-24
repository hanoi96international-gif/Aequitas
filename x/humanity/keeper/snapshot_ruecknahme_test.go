package keeper

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"unsafe"

	"github.com/lib/pq"
)

// speicherAbdruck: jedes Feld von cs, wie es im Speicher steht, ohne Zeigern zu
// folgen. Ein neu gesetzter Zeiger, eine andere Zahl oder Summe faellt auf.
func speicherAbdruck(cs *ChainState) map[string]string {
	v := reflect.ValueOf(cs).Elem()
	abdruck := map[string]string{}
	for i := range v.NumField() {
		f := v.Field(i)
		abdruck[v.Type().Field(i).Name] = fmt.Sprintf("%x", unsafe.Slice((*byte)(f.Addr().UnsafePointer()), f.Type().Size()))
	}
	return abdruck
}

// ruecknahmeAusnahmen: Felder, die ein gescheiterter Import oder Resync anders
// hinterlassen darf, mit Grund.
var ruecknahmeAusnahmen = map[string]string{
	"kontenErsetzt":        "Zaehler, der nur steigt: der EVM-Spiegel schreibt danach hoechstens einmal zu viel",
	"finalizedMarke":       "Marke, die nur steigt: haelt einen Lauf im Hintergrund davon ab, den Checkpoint zu aendern",
	"finalizedCacheLoaded": "danach geladen; den Wert selbst prueft der Test ueber GetFinalizedCheckpoint",
}

// Missbrauch (OFFEN Nr. 34): Import und Resync scheitern an ihrem letzten
// Schritt vor dem Commit, nachdem sie Konten, Pool, Unternehmen, Register und
// Nullifier des Snapshots schon in den Speicher genommen haben. Vorher blieben
// die Unternehmen (auch in der Datenbank), der Beginn der Buchfuehrung, die
// Umlaufrunde und die Blattwerte der fremden Konten stehen, und die StateRoot
// war bis zum Neustart falsch.
func TestSnapshotRuecknahme_AllesWieVorher_RealDB(t *testing.T) {
	const firma, fremd = "0x00000000000000000000000000000000000f3401", "0x00000000000000000000000000000000000f3402"
	for _, w := range schnappWege() {
		for _, scheitern := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s/scheitert=%v", w.name, scheitern), func(t *testing.T) {
				cs := schnappAufbau(t)
				tun := func(frage string, args ...any) {
					t.Helper()
					if _, err := cs.db.Exec(frage, args...); err != nil {
						t.Fatal(err)
					}
				}
				weg := `DELETE FROM wirtschaft_unternehmen; DELETE FROM wirtschaft_meta`
				tun(weg)
				t.Cleanup(func() { cs.db.Exec(weg) }) //nolint:errcheck
				schnappFuellen = func(s *StateSnapshot) {
					s.Unternehmen = []*unternehmenEintrag{{Adresse: fremd, Name: "Fremd", EroeffnetAm: 1}}
					s.Pool = &PoolState{ReserveAEQ: NewDecimal(3), ReserveTUSD: NewDecimal(4)}
					s.Nullifiers = map[string]string{"0xn34": schnappNeu}
				}
				t.Cleanup(func() { schnappFuellen = nil })
				cs.mu.Lock()
				cs.wirt().unternehmen = map[string]*unternehmenEintrag{firma: {Adresse: firma, Name: "Laden", EroeffnetAm: 1}}
				err := cs.speichereUnternehmen(context.Background(), cs.wirt().unternehmen[firma])
				if err == nil {
					err = cs.setzeBuchSeit(context.Background(), 1234)
				}
				cs.umlaufRunde = umlaufRundePruefung{aktiv: true, phase: 2, at: 77, n: 1, belastet: map[string]int64{firma: 1}}
				cs.mu.Unlock()
				if err != nil {
					t.Fatal(err)
				}
				cs.GetFinalizedCheckpoint()
				schnappWAL(t)
				unternehmen := func() string {
					var namen []string
					if err := cs.db.QueryRow(`SELECT COALESCE(array_agg(name ORDER BY address), '{}') FROM wirtschaft_unternehmen`).Scan(pq.Array(&namen)); err != nil {
						t.Fatal(err)
					}
					var speicher []string
					for _, e := range cs.unternehmenFuerSnapshot() {
						speicher = append(speicher, e.Name)
					}
					var seit int64
					if err := cs.db.QueryRow(`SELECT wert FROM wirtschaft_meta WHERE schluessel = 'buch_seit'`).Scan(&seit); err != nil {
						t.Fatal(err)
					}
					return fmt.Sprint(namen, speicher, seit == 1234, cs.wirt().buchSeit == seit)
				}
				checkpointGespeichert(t, cs)
				wurzel, vorher := cs.StateRoot(), speicherAbdruck(cs)
				if wurzel == "" {
					t.Fatal("Testaufbau: keine StateRoot")
				}
				if scheitern {
					tun(`ALTER TABLE wal_ausgang_vermerk RENAME TO wal_ausgang_vermerk_34`)
				}
				err = w.los(t, cs)
				tun(`ALTER TABLE IF EXISTS wal_ausgang_vermerk_34 RENAME TO wal_ausgang_vermerk`)
				if (err != nil) != scheitern {
					t.Fatalf("Fehler %v", err)
				}
				schnappSperreFrei(t, cs)
				if !scheitern {
					soll := "[Laden Fremd] [Laden Fremd] false true"
					if w.ersetzt {
						soll = "[Fremd] [Fremd] false true"
					}
					if ist := unternehmen(); ist != soll {
						t.Errorf("Unternehmen danach %s, erwartet %s", ist, soll)
					}
					if neu := neuGestartet(cs); neu.StateRoot() != cs.StateRoot() {
						t.Error("die StateRoot nach dem Neustart ist eine andere")
					}
					return
				}
				schnappWieVorher(t, cs)
				if ist := unternehmen(); ist != "[Laden] [Laden] true true" {
					t.Errorf("Unternehmen danach %s", ist)
				}
				if r := cs.umlaufRunde; r.unsicher || r.phase != 2 || r.at != 77 || len(r.belastet) != 1 {
					t.Errorf("Umlaufrunde danach %+v", r)
				}
				if _, da := cs.nullifiers["0xn34"]; da {
					t.Error("der Nullifier des Snapshots steht noch im Speicher")
				}
				if ist := cs.StateRoot(); ist != wurzel {
					t.Errorf("StateRoot danach %s, vorher %s", ist, wurzel)
				}
				checkpointGespeichert(t, cs) // das Speichern des Checkpoints im Hintergrund
				var anders []string
				for feld, ist := range speicherAbdruck(cs) {
					if ist != vorher[feld] && ruecknahmeAusnahmen[feld] == "" {
						anders = append(anders, feld)
					}
				}
				if slices.Sort(anders); len(anders) > 0 {
					t.Errorf("nicht zurueckgenommen: %v", anders)
				}
			})
		}
	}
}

// Lassen sich die Unternehmen des Snapshots nicht speichern, scheitern Import und
// Resync mit diesem Grund; vorher liefen sie ohne sie weiter.
func TestSnapshotRuecknahme_UnternehmenNichtSpeicherbar_RealDB(t *testing.T) {
	for _, w := range schnappWege() {
		t.Run(w.name, func(t *testing.T) {
			cs := schnappAufbau(t)
			schnappFuellen = func(s *StateSnapshot) {
				s.Unternehmen = []*unternehmenEintrag{{Adresse: "0x00000000000000000000000000000000000f3402", Name: "Fremd", EroeffnetAm: 1}}
			}
			t.Cleanup(func() { schnappFuellen = nil })
			if _, err := cs.db.Exec(`ALTER TABLE wirtschaft_unternehmen RENAME COLUMN name TO name_34`); err != nil {
				t.Fatal(err)
			}
			// Andere Tests lassen Zeilen in der Tabelle liegen.
			vorher := cs.unternehmenFuerSnapshot()
			err := w.los(t, cs)
			if _, zurueck := cs.db.Exec(`ALTER TABLE wirtschaft_unternehmen RENAME COLUMN name_34 TO name`); zurueck != nil {
				t.Fatal(zurueck)
			}
			if err == nil || !strings.Contains(err.Error(), "unternehmen speichern") {
				t.Errorf("Fehler %v, erwartet den beim Speichern der Unternehmen", err)
			}
			schnappSperreFrei(t, cs)
			schnappWieVorher(t, cs)
			if nachher := cs.unternehmenFuerSnapshot(); !reflect.DeepEqual(nachher, vorher) {
				t.Errorf("%d Unternehmen im Speicher, vorher %d", len(nachher), len(vorher))
			}
		})
	}
}

// neuGestartet: ein zweiter ChainState an derselben Datenbank, nur geladen.
func neuGestartet(cs *ChainState) *ChainState {
	n := newTestState()
	n.db, n.useDB, n.nullifiers = cs.db, true, map[string]string{}
	n.loadFromDB()
	return n
}
