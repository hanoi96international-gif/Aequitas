package keeper

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// exportNullifierNr: ein Nullifier dieser Tests (kanonisch, dezimal), getrennt
// von denen der Schreiber-Tests.
func exportNullifierNr(i int) string { return fmt.Sprintf("%d", 0x43000000+i) }

// exportWallet: die Wallet zu exportNullifierNr(i).
func exportWallet(i int) string { return distTestAddr(0x430000 + i) }

// exportHakenSetzen: snapshotNachDerSperre fuer die Dauer des Tests.
func exportHakenSetzen(t *testing.T, haken func()) {
	t.Helper()
	vorher := snapshotNachDerSperre
	snapshotNachDerSperre = haken
	t.Cleanup(func() { snapshotNachDerSperre = vorher })
}

// exportFristSetzen: snapshotNullifierFrist fuer den Rest des Tests.
func exportFristSetzen(t *testing.T, frist time.Duration) {
	t.Helper()
	vorher := snapshotNullifierFrist
	snapshotNullifierFrist = frist
	t.Cleanup(func() { snapshotNullifierFrist = vorher })
}

// pruefeSnapshotNullifier: snap traegt genau die Nullifier in erwartet, mit
// diesen Wallets.
func pruefeSnapshotNullifier(t *testing.T, stufe string, snap *StateSnapshot, erwartet map[string]string) {
	t.Helper()
	if len(snap.Nullifiers) != len(erwartet) {
		t.Errorf("%s: %d Nullifier im Snapshot, erwartet %d: %v", stufe, len(snap.Nullifiers), len(erwartet), snap.Nullifiers)
	}
	for n, w := range erwartet {
		if got, da := snap.Nullifiers[n]; !da || got != w {
			t.Errorf("%s: Nullifier %s: %q (da: %v), erwartet %q", stufe, n, got, da, w)
		}
	}
}

// exportEinfuegen: ein Nullifier nur in die Tabelle, am Zwischenspeicher
// vorbei (wie nach dem Umzug oder ueber maxInMemNullifiers hinaus).
func exportEinfuegen(t *testing.T, cs *ChainState, i int) {
	t.Helper()
	if _, err := cs.db.Exec(`INSERT INTO nullifiers (nullifier, wallet_address) VALUES ($1, $2)`, exportNullifierNr(i), exportWallet(i)); err != nil {
		t.Fatalf("Nullifier %d einfuegen: %v", i, err)
	}
}

// exportKnoten: ein Knoten mit echter Datenbank, leere Tabellen.
func exportKnoten(t *testing.T) *ChainState {
	t.Helper()
	truncateDistTestTables(t)
	cs := testKnoten(t, "unused-export-nullifier-test.json")
	if !cs.useDB || cs.db == nil {
		t.Fatal("erwartet eine echte PostgreSQL-Verbindung")
	}
	return cs
}

// exportAmHakenAnhalten: Der erste Export, der an snapshotNachDerSperre
// kommt, bleibt dort stehen, bis freigeben laeuft (spaetestens am
// Testende). drin zaehlt die Exporte am Haken, hoechstens den Hoechststand.
func exportAmHakenAnhalten(t *testing.T) (ersterDrin <-chan struct{}, freigeben func(), hoechstens *atomic.Int32) {
	t.Helper()
	drin := make(chan struct{})
	weiter := make(chan struct{})
	var zugleich, spitze atomic.Int32
	var erster sync.Once
	exportHakenSetzen(t, func() {
		n := zugleich.Add(1)
		for {
			m := spitze.Load()
			if n <= m || spitze.CompareAndSwap(m, n) {
				break
			}
		}
		erster.Do(func() {
			close(drin)
			<-weiter
		})
		zugleich.Add(-1)
	})
	freigeben = sync.OnceFunc(func() { close(weiter) })
	t.Cleanup(freigeben)
	return drin, freigeben, &spitze
}

// Mit Datenbank ist die Tabelle nullifiers die Quelle der Nullifier im
// Snapshot, im Stand unter der Schreibsperre (OFFEN Zeile 44):
//   - 1 steht nur in der Tabelle (wie nach dem Umzug): im Snapshot.
//   - 2 steht nur im Zwischenspeicher (Zeile 37): nicht im Snapshot.
//   - 4, beansprucht, steht in beiden: im Snapshot.
//   - 3 kommt nach dem Freigeben der Sperre in die Tabelle: nicht in diesem
//     Snapshot, im naechsten.
//
// Die oeffentliche Stufe nennt dieselben Wallets, aber keine bio_registrations.
// Die Hoehe fragt der Export erst, wenn er Platz und Verbindung hat.
func TestExportSnapshot_NullifierAusDerTabelle_RealDB(t *testing.T) {
	cs := exportKnoten(t)
	exportEinfuegen(t, cs, 1)
	cs.mu.Lock()
	cs.nullifiersMu.Lock()
	cs.nullifiers[exportNullifierNr(2)] = exportWallet(2)
	cs.nullifiersMu.Unlock()
	cs.mu.Unlock()
	if ok, err := cs.TryClaimNullifier(exportNullifierNr(4), exportWallet(4)); err != nil || !ok {
		t.Fatalf("TryClaimNullifier: %v, %v", ok, err)
	}
	if _, da, _ := imZwischenspeicher(cs, exportNullifierNr(1)); da {
		t.Fatal("Testaufbau: Nullifier 1 steht im Zwischenspeicher")
	}

	var aufrufe int
	var hakenFehler error
	exportHakenSetzen(t, func() {
		aufrufe++
		if aufrufe == 1 {
			_, hakenFehler = cs.db.Exec(`INSERT INTO nullifiers (nullifier, wallet_address) VALUES ($1, $2)`, exportNullifierNr(3), exportWallet(3))
		}
	})
	platzBelegt := false
	snap := cs.ExportSnapshotMitHoehe(nil, func() int64 {
		platzBelegt = len(snapshotNullifierPlatz) == 1
		return 7
	}, true)
	if hakenFehler != nil {
		t.Fatalf("Nullifier 3 nach der Sperre einfuegen: %v", hakenFehler)
	}
	if snap == nil {
		t.Fatal("kein Snapshot")
	}
	if snap.Height != 7 {
		t.Errorf("Height = %d, erwartet 7", snap.Height)
	}
	if !platzBelegt {
		t.Error("die Hoehe kam, bevor der Export Platz und Verbindung fuer die Nullifier hatte")
	}
	if snap.NullifiersRedacted {
		t.Error("vertrauliche Stufe als geschwaerzt markiert")
	}
	pruefeSnapshotNullifier(t, "vertraulich", snap, map[string]string{
		exportNullifierNr(1): exportWallet(1),
		exportNullifierNr(4): exportWallet(4),
	})

	oeffentlich := cs.ExportSnapshot(nil, 8, false)
	if oeffentlich == nil {
		t.Fatal("kein oeffentlicher Snapshot")
	}
	if !oeffentlich.NullifiersRedacted {
		t.Error("oeffentliche Stufe nicht als solche markiert")
	}
	pruefeSnapshotNullifier(t, "oeffentlich", oeffentlich, map[string]string{
		exportNullifierNr(1): exportWallet(1),
		exportNullifierNr(3): exportWallet(3),
		exportNullifierNr(4): exportWallet(4),
	})
}

// Ohne Token verlaesst nur die Zuordnung Nullifier und Wallet den Knoten, nicht
// bio_registrations. Kennt er eine Wallet selbst nicht (leer oder Platzhalter),
// nennt er in beiden Stufen den Platzhalter, nie eine leere (V7 laese den
// Nullifier als frei); mit SNAPSHOT_TOKEN nimmt ihn dann niemand an, ebenso wenig
// die oeffentliche Stufe.
func TestExportSnapshot_WasDieOeffentlicheStufeNennt_RealDB(t *testing.T) {
	cs := exportKnoten(t)
	exportEinfuegen(t, cs, 1)
	if _, err := cs.db.Exec(`INSERT INTO bio_registrations (commitment, wallet_address, tx_hash, bio_hash) VALUES ('e44-probe', $1, 'tx', 'e44-geheim')`, exportWallet(1)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.db.Exec(`DELETE FROM bio_registrations WHERE commitment = 'e44-probe'`) })
	stufen := func(luecke bool, erwartet map[string]string) {
		t.Helper()
		for _, voll := range []bool{true, false} {
			snap := cs.ExportSnapshot(nil, 1, voll)
			if snap == nil {
				t.Fatal("kein Snapshot")
			}
			pruefeSnapshotNullifier(t, fmt.Sprintf("voll %v", voll), snap, erwartet)
			if abgelehnt := snapshotVollstaendig(snap) != nil; abgelehnt != (luecke || !voll) {
				t.Errorf("voll %v, Luecke %v: mit Token abgelehnt %v", voll, luecke, abgelehnt)
			}
			text, err := json.Marshal(snap)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(text), "e44-probe") != voll || strings.Contains(string(text), "e44-geheim") {
				t.Errorf("voll %v: bio_registrations %v", voll, snap.BioRegistrations)
			}
		}
	}
	stufen(false, map[string]string{exportNullifierNr(1): exportWallet(1)})
	for n, wallet := range map[int]string{2: "", 3: snapshotNullifierPlatzhalter} {
		if _, err := cs.db.Exec(`INSERT INTO nullifiers (nullifier, wallet_address) VALUES ($1, $2)`, exportNullifierNr(n), wallet); err != nil {
			t.Fatal(err)
		}
	}
	stufen(true, map[string]string{
		exportNullifierNr(1): exportWallet(1),
		exportNullifierNr(2): snapshotNullifierPlatzhalter,
		exportNullifierNr(3): snapshotNullifierPlatzhalter,
	})
}

// Ist die Tabelle nullifiers nicht lesbar, gibt es keinen Snapshot, auch
// wenn der Zwischenspeicher Nullifier hat. Danach ist der Platz wieder frei:
// Der naechste Export bekommt ihn vor seiner Frist.
func TestExportSnapshot_OhneLesbareNullifierTabelle_KeinSnapshot_RealDB(t *testing.T) {
	cs := exportKnoten(t)
	if ok, err := cs.TryClaimNullifier(exportNullifierNr(1), exportWallet(1)); err != nil || !ok {
		t.Fatalf("TryClaimNullifier: %v, %v", ok, err)
	}
	if _, err := cs.db.Exec(`ALTER TABLE nullifiers RENAME TO nullifiers_export_test`); err != nil {
		t.Fatal(err)
	}
	umbenannt := true
	zurueck := func() error {
		if !umbenannt {
			return nil
		}
		umbenannt = false
		_, err := cs.db.Exec(`ALTER TABLE nullifiers_export_test RENAME TO nullifiers`)
		return err
	}
	t.Cleanup(func() { _ = zurueck() })

	if snap := cs.ExportSnapshot(nil, 1, true); snap != nil {
		t.Errorf("Snapshot ohne lesbare Tabelle nullifiers, mit %d Nullifiern", len(snap.Nullifiers))
	}
	if err := zurueck(); err != nil {
		t.Fatal(err)
	}
	exportFristSetzen(t, 5*time.Second)
	snap := cs.ExportSnapshot(nil, 2, true)
	if snap == nil {
		t.Fatal("kein Snapshot nach dem Zuruecknennen: Platz nicht freigegeben?")
	}
	pruefeSnapshotNullifier(t, "danach", snap, map[string]string{exportNullifierNr(1): exportWallet(1)})
}

// exportTransaktionenOhneAnfrage: Verbindungen dieser Datenbank in einer
// Transaktion, deren letzte Anweisung das BEGIN mit REPEATABLE READ war
// (nullifierStandOeffnen, vor festlegen).
func exportTransaktionenOhneAnfrage(t *testing.T, cs *ChainState) int {
	t.Helper()
	var n int
	if err := cs.db.QueryRow(`SELECT count(*) FROM pg_stat_activity
		WHERE datname = current_database() AND state = 'idle in transaction'
		AND query LIKE 'BEGIN ISOLATION LEVEL REPEATABLE READ%'`).Scan(&n); err != nil {
		t.Fatalf("pg_stat_activity: %v", err)
	}
	return n
}

// Missbrauch: viele Exporte zugleich (der oeffentliche /api/snapshot
// erlaubt je Adresse einen in 30 s, Adressen gibt es viele). Hoechstens einer
// haelt eine Verbindung fuer die Nullifier; die anderen warten ohne
// Verbindung und bekommen danach ihren Snapshot.
func TestExportSnapshot_HoechstensEinExportMitVerbindung_RealDB(t *testing.T) {
	cs := exportKnoten(t)
	exportEinfuegen(t, cs, 1)
	ersterDrin, freigeben, hoechstens := exportAmHakenAnhalten(t)

	const weitere = 4
	ergebnisse := make(chan *StateSnapshot, weitere+1)
	go func() { ergebnisse <- cs.ExportSnapshot(nil, 1, true) }()
	select {
	case <-ersterDrin:
	case <-time.After(30 * time.Second):
		t.Fatal("der erste Export kam nicht nach der Sperre an")
	}
	for i := 0; i < weitere; i++ {
		go func() { ergebnisse <- cs.ExportSnapshot(nil, 1, true) }()
	}
	// Eine Sekunde lang, waehrend der erste Export steht: Keiner der anderen
	// kommt nach der Sperre an, keiner haelt eine begonnene Transaktion.
	offen := 0
	for ende := time.Now().Add(time.Second); time.Now().Before(ende); time.Sleep(20 * time.Millisecond) {
		offen = max(offen, exportTransaktionenOhneAnfrage(t, cs))
	}
	if h := hoechstens.Load(); h != 1 {
		t.Errorf("%d Exporte zugleich nach der Sperre, erwartet 1", h)
	}
	if offen != 0 {
		t.Errorf("%d wartende Exporte hielten eine Transaktion (Verbindung)", offen)
	}

	freigeben()
	for i := 0; i < weitere+1; i++ {
		select {
		case snap := <-ergebnisse:
			if snap == nil {
				t.Error("ein Export ohne Snapshot")
			} else {
				pruefeSnapshotNullifier(t, "zugleich", snap, map[string]string{exportNullifierNr(1): exportWallet(1)})
			}
		case <-time.After(60 * time.Second):
			t.Fatalf("nur %d von %d Exporten kamen zurueck", i, weitere+1)
		}
	}
	if h := hoechstens.Load(); h != 1 {
		t.Errorf("%d Exporte zugleich nach der Sperre, erwartet 1", h)
	}
}

// Missbrauch: Ein Export, der keinen Platz bekommt, wartet hoechstens bis
// zu seiner Frist und gibt dann keinen Snapshot.
func TestExportSnapshot_WartetHoechstensBisZurFrist_RealDB(t *testing.T) {
	cs := exportKnoten(t)
	exportEinfuegen(t, cs, 1)
	ersterDrin, freigeben, _ := exportAmHakenAnhalten(t)

	erster := make(chan *StateSnapshot, 1)
	go func() { erster <- cs.ExportSnapshot(nil, 1, true) }()
	select {
	case <-ersterDrin:
	case <-time.After(30 * time.Second):
		t.Fatal("der erste Export kam nicht nach der Sperre an")
	}

	const frist = 300 * time.Millisecond
	exportFristSetzen(t, frist)
	zweiter := make(chan *StateSnapshot, 1)
	beginn := time.Now()
	go func() { zweiter <- cs.ExportSnapshot(nil, 1, true) }()
	select {
	case snap := <-zweiter:
		if snap != nil {
			t.Error("Snapshot, obwohl ein anderer Export den Platz hielt")
		}
		if d := time.Since(beginn); d < frist {
			t.Errorf("nach %v aufgegeben, vor der Frist von %v", d, frist)
		}
	case <-time.After(10 * time.Second):
		t.Error("der zweite Export wartete ueber seine Frist hinaus")
	}

	freigeben()
	select {
	case snap := <-erster:
		if snap == nil {
			t.Error("der erste Export gab keinen Snapshot")
		}
	case <-time.After(30 * time.Second):
		t.Fatal("der erste Export kam nicht zurueck")
	}
}

// offeneTransaktionen: Verbindungen dieser Datenbank, die in einer
// Transaktion stehen, ausser der eigenen Abfrage.
func offeneTransaktionen(t *testing.T, cs *ChainState) int {
	t.Helper()
	var n int
	if err := cs.db.QueryRow(`SELECT count(*) FROM pg_stat_activity
		WHERE datname = current_database() AND pid <> pg_backend_pid()
		AND state LIKE 'idle in transaction%'`).Scan(&n); err != nil {
		t.Fatalf("pg_stat_activity: %v", err)
	}
	return n
}

// Missbrauch: Die Datenbank antwortet unter cs.mu nicht (festlegen haengt; wie
// lib/pq achtet die Anweisung dann nicht auf ihren Kontext). Der Export wartet
// unter der Sperre hoechstens snapshotFestlegenFrist, gibt keinen Snapshot,
// und cs.mu ist danach frei. Der Platz bleibt belegt, bis die Anweisung
// zurueckkehrt: Ein zweiter Export wartet ohne Verbindung und gibt nach
// seiner Frist keinen Snapshot. Danach sind Platz und Transaktion frei, und
// der naechste Export gibt seinen Snapshot.
func TestExportSnapshot_HaengendeDatenbankUnterDerSperre_RealDB(t *testing.T) {
	cs := exportKnoten(t)
	exportEinfuegen(t, cs, 1)

	const festlegenFrist = 200 * time.Millisecond
	vorherFrist, vorherAbfrage := snapshotFestlegenFrist, snapshotFestlegenAbfrage
	t.Cleanup(func() { snapshotFestlegenFrist, snapshotFestlegenAbfrage = vorherFrist, vorherAbfrage })
	snapshotFestlegenFrist = festlegenFrist
	angekommen := make(chan struct{})
	antworten := make(chan struct{})
	antwortenLassen := sync.OnceFunc(func() { close(antworten) })
	t.Cleanup(antwortenLassen)
	var aufrufe atomic.Int32
	snapshotFestlegenAbfrage = func(ctx context.Context, tx *sql.Tx) error {
		if aufrufe.Add(1) > 1 {
			return vorherAbfrage(ctx, tx)
		}
		close(angekommen)
		<-antworten
		return errors.New("Verbindung abgerissen")
	}

	ergebnis := make(chan *StateSnapshot, 1)
	beginn := time.Now()
	go func() { ergebnis <- cs.ExportSnapshot(nil, 1, true) }()
	select {
	case snap := <-ergebnis:
		if snap != nil {
			t.Error("Snapshot, obwohl die Datenbank unter der Sperre nicht antwortete")
		}
		if d := time.Since(beginn); d < festlegenFrist {
			t.Errorf("nach %v aufgegeben, vor der Frist von %v", d, festlegenFrist)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("der Export haelt cs.mu ueber snapshotFestlegenFrist hinaus, weil die Datenbank nicht antwortet")
	}
	<-angekommen
	if !cs.mu.TryLock() {
		t.Fatal("cs.mu ist nach dem Export noch gesperrt")
	}
	cs.mu.Unlock()
	if len(snapshotNullifierPlatz) != 1 {
		t.Fatal("der Platz ist frei, obwohl die Anweisung noch haengt")
	}

	exportFristSetzen(t, 300*time.Millisecond)
	if snap := cs.ExportSnapshot(nil, 2, true); snap != nil {
		t.Error("zweiter Export mit Snapshot, obwohl die haengende Anweisung den Platz haelt")
	}
	if len(snapshotNullifierPlatz) != 1 {
		t.Fatal("der zweite Export hat den Platz der haengenden Anweisung freigegeben")
	}

	antwortenLassen()
	for ende := time.Now().Add(5 * time.Second); len(snapshotNullifierPlatz) != 0; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(ende) {
			t.Fatal("der Platz blieb belegt, nachdem die Anweisung zurueckkehrte")
		}
	}
	for ende := time.Now().Add(5 * time.Second); offeneTransaktionen(t, cs) != 0; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(ende) {
			t.Fatal("die Transaktion des aufgegebenen Exports blieb offen")
		}
	}

	exportFristSetzen(t, 30*time.Second)
	snap := cs.ExportSnapshot(nil, 3, true)
	if snap == nil {
		t.Fatal("kein Snapshot, nachdem die Datenbank wieder antwortet")
	}
	pruefeSnapshotNullifier(t, "danach", snap, map[string]string{exportNullifierNr(1): exportWallet(1)})
}

// Ohne Datenbank ist die Map cs.nullifiers die Quelle, im Stand unter der
// Schreibsperre; die oeffentliche Stufe nennt dieselben Wallets.
func TestExportSnapshot_OhneDatenbank_NullifierAusDemSpeicher(t *testing.T) {
	cs := newAccumTestState()
	if ok, err := cs.TryClaimNullifier(exportNullifierNr(1), exportWallet(1)); err != nil || !ok {
		t.Fatalf("TryClaimNullifier: %v, %v", ok, err)
	}
	var aufrufe int
	exportHakenSetzen(t, func() {
		aufrufe++
		if aufrufe == 1 {
			if ok, err := cs.TryClaimNullifier(exportNullifierNr(2), exportWallet(2)); err != nil || !ok {
				t.Errorf("TryClaimNullifier nach der Sperre: %v, %v", ok, err)
			}
		}
	})
	snap := cs.ExportSnapshotMitHoehe(nil, func() int64 { return 5 }, true)
	if snap == nil {
		t.Fatal("kein Snapshot")
	}
	if snap.Height != 5 {
		t.Errorf("Height = %d, erwartet 5", snap.Height)
	}
	pruefeSnapshotNullifier(t, "vertraulich", snap, map[string]string{exportNullifierNr(1): exportWallet(1)})

	oeffentlich := cs.ExportSnapshot(nil, 6, false)
	if oeffentlich == nil {
		t.Fatal("kein oeffentlicher Snapshot")
	}
	if !oeffentlich.NullifiersRedacted {
		t.Error("oeffentliche Stufe nicht als solche markiert")
	}
	pruefeSnapshotNullifier(t, "oeffentlich", oeffentlich, map[string]string{
		exportNullifierNr(1): exportWallet(1),
		exportNullifierNr(2): exportWallet(2),
	})
}
