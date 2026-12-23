package keeper

import (
	"database/sql"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

// Diese Begrenzung war zweimal hintereinander scheinbar gesund und tatsaechlich
// wirkungslos, und beide Male sah es von aussen gleich aus: "0 entfernt". Erst
// summierte sie pg_column_size ueber 51 Millionen Zeilen und lief ins
// statement_timeout; dann sortierte sie nach block_height, wofuer es keinen
// Index gab, und lief wieder ins Zeitlimit. Gemeldet wurde beide Male eine
// beruhigende Null, waehrend die Tabelle bei 13,8 GB stand und kurz darauf
// beide Boxen mit voller Platte standen.
//
// Die Tests hier pruefen darum nicht, DASS geloescht wird -- das braucht eine
// Datenbank --, sondern die vier Eigenschaften, deren Verlust genau diese
// stille Null zurueckbringt.

func quelle(t *testing.T, datei string) string {
	t.Helper()
	b, err := os.ReadFile(datei)
	if err != nil {
		t.Fatalf("%s nicht lesbar: %v", datei, err)
	}
	return string(b)
}

func TestTxIndexPrune_LoeschtOhneSortierungUeberEineIndizierteSpalte(t *testing.T) {
	body := quelle(t, "tx_index_prune.go")

	if strings.Contains(body, "ORDER BY block_height") {
		t.Error("das Loeschen sortiert wieder nach block_height. Eine sortierte Auswahl kann " +
			"den Hoehenindex nicht nutzen, wenn sie ueber ctid geht -- sie scannt die ganze " +
			"Tabelle, reisst das Zeitlimit und entfernt nichts, meldet aber 0 statt eines " +
			"Fehlers. Stattdessen eine Bedingung WHERE block_height < grenze verwenden.")
	}
	if !strings.Contains(body, "DELETE FROM chain_tx_block_index WHERE block_height < $1") {
		t.Error("die Loeschbedingung ueber die Hoehe ist weg. Sie ist die einzige Form, die " +
			"den Index nutzen kann und trotzdem die aeltesten Zeilen zuerst trifft.")
	}
}

func TestTxIndexPrune_KuerztNichtOhneIndex(t *testing.T) {
	body := quelle(t, "tx_index_prune.go")

	if !strings.Contains(body, "hoehenIndexDa()") {
		t.Fatal("die Begrenzung prueft nicht mehr, ob der Hoehenindex existiert. Ohne ihn ist " +
			"jedes Loeschen ein Tabellenscan: es laeuft ins Zeitlimit und meldet 0 entfernt. " +
			"Lieber gar nicht kuerzen und das sagen, als eine Null melden, die nach Ordnung " +
			"aussieht.")
	}
	vorIndex := strings.Index(body, "hoehenIndexDa()")
	vorDelete := strings.Index(body, "DELETE FROM chain_tx_block_index")
	if vorIndex > vorDelete {
		t.Error("die Indexpruefung steht hinter dem Loeschen statt davor und kann es damit " +
			"nicht mehr verhindern.")
	}
}

func TestTxIndexPrune_BautDenIndexOhneSchreibsperre(t *testing.T) {
	body := quelle(t, "tx_index_prune.go")

	if !strings.Contains(body, "CREATE INDEX CONCURRENTLY idx_tx_block_index_hoehe") {
		t.Error("der Hoehenindex wird nicht mehr CONCURRENTLY gebaut. Ein gewoehnliches " +
			"CREATE INDEX sperrt chain_tx_block_index gegen Schreibzugriffe, und in diese " +
			"Tabelle schreibt JEDER angenommene Block -- auf 49 Millionen Zeilen waere das " +
			"ein Stillstand der Blockhoehe von Minuten.")
	}
	// CONCURRENTLY laeuft nicht in einer Transaktion, also greift das bewaehrte
	// SET LOCAL aus snapshot.go hier nicht; es braucht eine eigene Verbindung.
	if !strings.Contains(body, "cs.db.Conn(ctx)") || !strings.Contains(body, "SET statement_timeout = 0") {
		t.Error("die lange Anweisung laeuft nicht mehr auf einer eigenen Verbindung mit " +
			"aufgehobenem Zeitlimit. Ein SET auf dem Verbindungsvorrat traefe irgendeine " +
			"Verbindung, und der Indexaufbau liefe wieder in die fuenf Sekunden.")
	}
	if !strings.Contains(body, "DROP INDEX CONCURRENTLY IF EXISTS idx_tx_block_index_hoehe") {
		t.Error("ein fehlgeschlagener CONCURRENTLY-Aufbau hinterlaesst in Postgres einen " +
			"ungueltigen Index, den der naechste Versuch nicht ueberschreibt. Ohne das " +
			"vorherige Aufraeumen bliebe die Begrenzung dauerhaft aus. CONCURRENTLY, weil " +
			"ein gewoehnliches DROP INDEX auf eine laufende Sicherung wartet und alle aufhaelt.")
	}
}

// Ein ungueltiger Hoehenindex aus einem abgebrochenen Aufbau gilt als fehlend
// und wird neu gebaut; ist nicht nachzusehen, gibt es einen Fehler statt eines
// Neubaus.
func TestTxIndexPrune_UngueltigerIndexWirdNeuGebaut_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	cs.ensureTxBlockIndexTable()
	da := func(soll bool, wann string) {
		t.Helper()
		if ist, err := cs.hoehenIndexDa(); err != nil || ist != soll {
			t.Fatalf("%s: da=%v, %v", wann, ist, err)
		}
	}
	hoehenIndexBauen(t, cs)
	da(true, "gebaut")
	if _, err := cs.db.Exec(`UPDATE pg_index SET indisvalid = false WHERE indexrelid = 'idx_tx_block_index_hoehe'::regclass`); err != nil {
		t.Fatal(err)
	}
	da(false, "ungueltig")
	hoehenIndexBauen(t, cs)
	da(true, "neu gebaut")

	zu, err := sql.Open("postgres", os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	zu.Close()
	if _, err := (&ChainState{db: zu}).hoehenIndexDa(); err == nil {
		t.Error("nicht nachzusehen, aber kein Fehler")
	}
}

// hoehenIndexBauen: wie legeHoehenIndexAn; baut gerade der Durchgang, den
// NewChainState startet, wartet es ihn ab.
func hoehenIndexBauen(t *testing.T, cs *ChainState) {
	t.Helper()
	for ende := time.Now().Add(time.Minute); ; time.Sleep(10 * time.Millisecond) {
		err := cs.legeHoehenIndexAn()
		if err == nil {
			return
		}
		if !errors.Is(err, errHoehenIndexImBau) || time.Now().After(ende) {
			t.Fatal(err)
		}
	}
}

// Zwei Durchgaenge zugleich: Einer baut, der andere fasst den Index im Aufbau
// nicht an und wartet nicht. Danach genuegt der gebaute.
func TestTxIndexPrune_EinAufbauZurZeit_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	cs.ensureTxBlockIndexTable()
	hoehenIndexBauen(t, cs)
	stand := func() (oid int64, gueltig bool) {
		t.Helper()
		if err := cs.db.QueryRow(`SELECT indexrelid::bigint, indisvalid FROM pg_index WHERE indexrelid = 'idx_tx_block_index_hoehe'::regclass`).Scan(&oid, &gueltig); err != nil {
			t.Fatal(err)
		}
		return oid, gueltig
	}
	ungueltig := func() {
		t.Helper()
		if _, err := cs.db.Exec(`UPDATE pg_index SET indisvalid = false WHERE indexrelid = 'idx_tx_block_index_hoehe'::regclass`); err != nil {
			t.Fatal(err)
		}
	}

	// Ein Aufbau laeuft (die Sperre ist gehalten, der Index noch ungueltig).
	for ende := time.Now().Add(time.Minute); !hoehenIndexMu.TryLock(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(ende) {
			t.Fatal("der Aufbau im Hintergrund endet nicht")
		}
	}
	ungueltig()
	vorher, _ := stand()
	fertig := make(chan error, 1)
	go func() {
		cs.pruneTxIndex()
		fertig <- cs.legeHoehenIndexAn()
	}()
	select {
	case err := <-fertig:
		if !errors.Is(err, errHoehenIndexImBau) {
			t.Errorf("zweiter Aufbau: %v", err)
		}
	case <-time.After(20 * time.Second):
		t.Error("der zweite Durchgang wartet auf den ersten")
	}
	if oid, gueltig := stand(); oid != vorher || gueltig {
		t.Errorf("Index im Aufbau angefasst: %d -> %d, gueltig %v", vorher, oid, gueltig)
	}
	hoehenIndexMu.Unlock()

	// Viele zugleich: kein Fehler ausser "wird gerade gebaut", am Ende gueltig.
	fehler := make(chan error, 8)
	for i := 0; i < cap(fehler); i++ {
		go func() { fehler <- cs.legeHoehenIndexAn() }()
	}
	for i := 0; i < cap(fehler); i++ {
		if err := <-fehler; err != nil && !errors.Is(err, errHoehenIndexImBau) {
			t.Error(err)
		}
	}
	gebaut, gueltig := stand()
	if !gueltig {
		t.Error("nach dem Aufbau ungueltig")
	}
	// Ist er da, baut ihn ein weiterer Aufruf nicht neu.
	hoehenIndexBauen(t, cs)
	if oid, _ := stand(); oid != gebaut {
		t.Errorf("gueltiger Index neu gebaut: %d -> %d", gebaut, oid)
	}
}

// Wird der Platz knapp, kuerzt der Knoten die Transaktionspakete, auch wenn
// der Hoehenindex fehlt und sein Aufbau haengt.
func TestNotfallKuerzung_WartetNichtAufDenHoehenindex_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	cs.ensureTxBlockIndexTable()
	bis := func(was string, wahr func() bool) {
		t.Helper()
		for ende := time.Now().Add(20 * time.Second); !wahr(); time.Sleep(10 * time.Millisecond) {
			if time.Now().After(ende) {
				t.Fatal(was)
			}
		}
	}
	// Die Durchgaenge beim Start des Prozesses vorbeilassen: Baute einer von
	// ihnen den Index, wartete die Notfallkuerzung ohnehin nicht.
	bis("keine Durchgaenge beim Start", func() bool { return txIndexLaeufe.Load() > 0 && txBatchPruneRuns.Load() > 0 })
	time.Sleep(200 * time.Millisecond)
	hoehenIndexBauen(t, cs)
	if _, err := cs.db.Exec(`UPDATE pg_index SET indisvalid = false WHERE indexrelid = 'idx_tx_block_index_hoehe'::regclass`); err != nil {
		t.Fatal(err)
	}
	// Eine offene Transaktion, die in die Tabelle schreibt: Der Aufbau wartet.
	schreibt, err := cs.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer schreibt.Rollback()
	if _, err := schreibt.Exec(`LOCK TABLE chain_tx_block_index IN ROW EXCLUSIVE MODE`); err != nil {
		t.Fatal(err)
	}
	vorher := txBatchPruneRuns.Load()
	fertig := make(chan struct{})
	go func() {
		defer close(fertig)
		plattenNotfallKuerzer.Load().(func())()
	}()
	bis("der Aufbau des Hoehenindex wartet nicht: Der Test prueft nichts", func() (wartet bool) {
		if err := cs.db.QueryRow(`SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE datname = current_database()
			AND wait_event_type = 'Lock' AND query LIKE 'DROP INDEX CONCURRENTLY%hoehe%')`).Scan(&wartet); err != nil {
			t.Fatal(err)
		}
		return wartet
	})
	bis("die Transaktionspakete warten auf den Hoehenindex", func() bool { return txBatchPruneRuns.Load() > vorher })
	schreibt.Rollback()
	select {
	case <-fertig:
	case <-time.After(30 * time.Second):
		t.Fatal("die Kuerzung endet nicht")
	}
	bis("der Hoehenindex steht danach nicht", func() bool { da, err := cs.hoehenIndexDa(); return err == nil && da })
}

// Ein ungueltiger Index wird ersetzt. Scheitert das Nachsehen, gibt es einen
// Fehler: CREATE INDEX IF NOT EXISTS hielte den ungueltigen sonst fuer fertig.
func TestIndexNebenlaeufig_UngueltigerIndex_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	cs.db.SetMaxOpenConns(1) // damit SET search_path fuer jede Anweisung gilt
	tu := func(q string) {
		t.Helper()
		if _, err := cs.db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	tu(`DROP SCHEMA IF EXISTS index_probe CASCADE; CREATE SCHEMA index_probe;
		CREATE TABLE index_probe.tabelle (a BIGINT); CREATE INDEX index_probe_a ON index_probe.tabelle (a);
		UPDATE pg_index SET indisvalid = false WHERE indexrelid = 'index_probe.index_probe_a'::regclass`)
	t.Cleanup(func() { tu(`RESET search_path; DROP SCHEMA IF EXISTS index_probe CASCADE`) })
	gueltig := func() (ja bool) {
		t.Helper()
		if err := cs.db.QueryRow(`SELECT indisvalid FROM pg_catalog.pg_index WHERE indexrelid = 'index_probe.index_probe_a'::regclass`).Scan(&ja); err != nil {
			t.Fatal(err)
		}
		return ja
	}
	// Eine fremde Tabelle pg_index vor der echten: Das Nachsehen scheitert.
	tu(`CREATE TABLE index_probe.pg_index (x INT); SET search_path = index_probe, pg_catalog`)
	if err := cs.indexNebenlaeufigSicherstellen("index_probe_a", "index_probe.tabelle (a)"); err == nil || gueltig() {
		t.Errorf("nicht nachzusehen: Fehler %v, Index gueltig %v", err, gueltig())
	}
	tu(`DROP TABLE index_probe.pg_index`)
	if err := cs.indexNebenlaeufigSicherstellen("index_probe_a", "index_probe.tabelle (a)"); err != nil || !gueltig() {
		t.Errorf("ungueltig: Fehler %v, Index gueltig %v", err, gueltig())
	}
}

// Die Verbindung geht mit dem gewoehnlichen Zeitlimit in den Vorrat zurueck,
// auch wenn die lange Anweisung scheitert.
func TestLangeAnweisung_ZeitlimitGiltDanachWieder_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	cs.db.SetMaxOpenConns(1) // dieselbe Verbindung
	var vorher, nachher string
	if err := cs.db.QueryRow(`SHOW statement_timeout`).Scan(&vorher); err != nil || vorher == "0" {
		t.Fatalf("Zeitlimit vorher %q, %v", vorher, err)
	}
	for _, q := range []string{`SELECT 1`, `SELECT 1/0`} {
		if _, err := cs.langeAnweisung(q); (err != nil) != (q == `SELECT 1/0`) {
			t.Fatalf("%s: %v", q, err)
		}
		if err := cs.db.QueryRow(`SHOW statement_timeout`).Scan(&nachher); err != nil || nachher != vorher {
			t.Errorf("nach %s: Zeitlimit %q statt %q, %v", q, nachher, vorher, err)
		}
	}
}

func TestTxIndexPrune_IndexEntstehtNichtImStartpfad(t *testing.T) {
	body := quelle(t, "tx_block_index.go")

	if strings.Contains(body, "CREATE INDEX") {
		t.Error("der Hoehenindex wird wieder beim Anlegen der Tabelle erzeugt. Auf einer " +
			"leeren Tabelle ist das kostenlos, auf einer gewachsenen dauert es Minuten -- " +
			"in einer Anweisung mit fuenf Sekunden Zeitlimit, die zudem die Blockannahme " +
			"sperrt. Er gehoert in den Hintergrund, siehe legeHoehenIndexAn().")
	}
}

// Die Zeilenzahl darf nicht per count(*) kommen: auch das ist in Postgres ein
// vollstaendiger Scan und liefe in dasselbe Zeitlimit wie die Byte-Summe, die
// hier schon einmal eine 0 MB bei 15 GB Tabelle gemeldet hat.
func TestTxIndexPrune_MisstUeberReltuplesUndMeldetFehler(t *testing.T) {
	body := quelle(t, "tx_index_prune.go")

	if strings.Contains(body, "SELECT count(*) FROM chain_tx_block_index") {
		t.Error("die Groesse wird wieder per count(*) gemessen -- ein Tabellenscan ueber " +
			"Millionen Zeilen, der ins Zeitlimit laeuft.")
	}
	if !strings.Contains(body, "reltuples") {
		t.Error("reltuples ist weg; ohne die Statistik-Schaetzung ist die Messung wieder ein Scan.")
	}
	if !strings.Contains(body, "Groesse nicht messbar") {
		t.Error("ein Messfehler wird nicht mehr gemeldet. Genau dieses stille Schlucken hat " +
			"die Begrenzung wie funktionierend aussehen lassen: 0 MB bei 15 GB Tabelle.")
	}
}

// Der zweite Fehler war das Gegenteil des ersten: die Begrenzung loeschte
// nicht zu wenig, sondern zu viel. Aus 49.366.584 Zeilen wurden 95.357 statt
// der rund sieben Millionen, die ins Budget gepasst haetten. Grund: reltuples
// aendert sich durch ein DELETE nicht, sondern erst durch ANALYZE -- die
// Schleife sah nach jedem Loeschen weiterhin den alten Stand.
func TestTxIndexPrune_SchreibtDieSchaetzungFortStattSieNeuZuLesen(t *testing.T) {
	body := quelle(t, "tx_index_prune.go")

	schleife := strings.Index(body, "for i := 0; i < schritte; i++ {")
	if schleife < 0 {
		t.Fatal("die Loeschschleife ist nicht mehr auffindbar")
	}
	messung := strings.Index(body, "cs.zeilenSchaetzung()")
	if messung < 0 {
		t.Fatal("die Zeilenschaetzung ist weg")
	}
	if messung > schleife {
		t.Error("die Schaetzung wird wieder INNERHALB der Schleife gelesen. reltuples folgt " +
			"einem DELETE nicht, also sieht jeder Durchgang den alten Stand und loescht " +
			"weiter -- am 11.09.2026 bis auf 0,2 Prozent des Budgets herunter.")
	}
	if !strings.Contains(body, "zeilen -= n") {
		t.Error("die geloeschte Zeilenzahl wird nicht mehr von der Schaetzung abgezogen. " +
			"Ohne sie kann die Schleife nicht erkennen, dass sie das Budget bereits " +
			"erreicht hat.")
	}
	if !strings.Contains(body, "ANALYZE chain_tx_block_index") {
		t.Error("ANALYZE ist weg. Die Fortschreibung traegt nur innerhalb eines Durchgangs; " +
			"ueber Durchgaenge hinweg braucht der naechste Lauf den echten Wert.")
	}
}

// Am 11.09.2026 standen beide Boxen bei 0 MB, obwohl die Abzugsrotation lief.
// Die Abzuege waren nur ein Teil; der groessere Verbraucher war eine Tabelle
// ohne Obergrenze. Die Selbsthilfe darf darum nicht bei Dateien aufhoeren --
// und sie darf die Kuerzung nicht davon abhaengig machen, ob auf dieser Box
// zufaellig ein Rotationsskript eingerichtet ist.
func TestPlattenSelbsthilfe_StoesstAuchDieTabellenbegrenzungAn(t *testing.T) {
	body := quelle(t, "plattenplatz.go")

	anstoss := strings.Index(body, "notfallKuerzungAnstossen()")
	if anstoss < 0 {
		t.Fatal("die Selbsthilfe stoesst die Tabellenbegrenzungen nicht mehr an. Dann bleibt " +
			"sie beim Loeschen alter Abzuege stehen -- genau das hat am 11.09.2026 nicht " +
			"gereicht, weil 15 GB in einer Tabelle lagen und nicht in einer Datei.")
	}
	skript := strings.Index(body, "os.Stat(plattenSelbsthilfeSkript)")
	if skript >= 0 && anstoss > skript {
		t.Error("die Tabellenbegrenzung wird erst nach der Pruefung auf das Rotationsskript " +
			"angestossen. Auf einer Box ohne eingerichtete Rotation -- also bei jedem neuen " +
			"Validator -- liefe sie damit nie, obwohl gerade sie dort gebraucht wird.")
	}
}

// 15.09.2026: im Band zwischen 90 % und 200 % des Budgets faellt je Minute
// EIN Schritt, nicht alles auf einmal -- ein Stoss von fuenf Millionen
// Zeilen zog einen Autovacuum-Sturm mitten in einen Messlauf.
func TestTxIndexPrune_LoeschtGleichmaessigStattStossweise(t *testing.T) {
	body := quelle(t, "tx_index_prune.go")
	if !strings.Contains(body, "schritte = 1") || !strings.Contains(body, "txIndexNotfallAb") {
		t.Error("im Band ueber dem Budget muss je Lauf genau ein Schritt fallen; der Vollabbau bleibt dem Notfall (ueber dem Doppelten) vorbehalten")
	}
	if txIndexPruneIntervall != time.Minute {
		t.Errorf("das Intervall muss eine Minute sein, damit ein Schritt je Lauf reicht: %s", txIndexPruneIntervall)
	}
	if txIndexSanftAb >= 1 || txIndexNotfallAb <= 1 {
		t.Error("sanft unter 100 %, Notfall ueber 100 % des Budgets")
	}
}
