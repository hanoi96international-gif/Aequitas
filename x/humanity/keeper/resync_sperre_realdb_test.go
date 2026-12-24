package keeper

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lib/pq"
)

// tabelleHalten haelt eine Tabelle wie pg_dump: ACCESS SHARE bis zum Ende einer
// offenen Transaktion. loslassen beendet sie.
func tabelleHalten(t *testing.T, cs *ChainState, tabelle string) (loslassen func()) {
	t.Helper()
	tx, err := cs.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback() })
	if _, err := tx.Exec(`LOCK TABLE ` + tabelle + ` IN ACCESS SHARE MODE`); err != nil {
		t.Fatal(err)
	}
	return func() {
		if err := tx.Rollback(); err != nil && err != sql.ErrTxDone {
			t.Error(err)
		}
	}
}

// weiterreichen beantwortet eine Anfrage mit dem, was unter url steht.
func weiterreichen(rw http.ResponseWriter, url string) {
	antwort, err := http.Get(url)
	if err != nil {
		http.Error(rw, err.Error(), http.StatusBadGateway)
		return
	}
	defer antwort.Body.Close()
	_, _ = io.Copy(rw, antwort.Body)
}

func resyncSperreKurz(t *testing.T, frist, pause time.Duration, versuche int) {
	t.Helper()
	f, p, v := resyncSperrFrist, resyncSperrPause, resyncSperrVersuche
	t.Cleanup(func() { resyncSperrFrist, resyncSperrPause, resyncSperrVersuche = f, p, v })
	resyncSperrFrist, resyncSperrPause, resyncSperrVersuche = frist, pause, versuche
}

// Eine Sicherung haelt eine Tabelle, waehrend der Austausch sie leeren will: Er
// gibt nach der Frist auf, haelt cs.mu nicht weiter und hat nichts geaendert.
// Ohne Frist stuende der Knoten, bis die Sicherung fertig ist.
func TestWendeResyncSnapshotAn_FremdeSperre_RealDB(t *testing.T) {
	cs, _ := finalitaetTestAufbau(t, "5000", "4900", "4800")
	configMerken(t, cs, "last_ubi_at", "snapshot_import_height")
	altImport := cs.getConfigValueDB("snapshot_import_height")
	resyncSperreKurz(t, 100*time.Millisecond, 0, 1)
	konto := distTestAddr(0x175001)
	cs.accounts.Set(konto, &AccountState{Address: konto, Balance: NewDecimal(7)})
	s := snapshotMitFremderKonfig()
	s.Height = 5000
	wurzel := cs.StateRoot()
	if wurzel == "" {
		t.Fatal("Testaufbau: keine StateRoot")
	}
	g := &resyncSnapshot{snap: s, peerURL: "http://peer.invalid/api/snapshot", signer: resyncTestSigner}

	for _, tabelle := range []string{"chain_accounts", "nullifiers", "escrow_accounts", "validator_register", "validator_verlauf"} {
		loslassen := tabelleHalten(t, cs, tabelle)
		fertig := make(chan error, 1)
		beginn := time.Now()
		go func() { fertig <- cs.wendeResyncSnapshotAn(g) }()
		select {
		case err := <-fertig:
			if !sperreAbgelaufen(err) {
				t.Errorf("%s: %v, erwartet eine abgelaufene Sperre", tabelle, err)
			}
		case <-time.After(20 * time.Second):
			loslassen()
			<-fertig
			t.Fatalf("%s: der Austausch wartet nach %s noch auf die fremde Sperre", tabelle, time.Since(beginn).Round(time.Second))
		}
		loslassen()
		if !cs.mu.TryLock() {
			t.Fatalf("%s: cs.mu ist nach dem Abbruch noch gesperrt", tabelle)
		}
		cs.mu.Unlock()
		if acc, da := cs.accounts.Get(konto); !da || acc.Balance != NewDecimal(7) {
			t.Errorf("%s: der abgebrochene Austausch hat die Konten im Speicher geaendert", tabelle)
		}
		if w := cs.StateRoot(); w != wurzel {
			t.Errorf("%s: StateRoot nach dem Abbruch %.12s, vorher %.12s", tabelle, w, wurzel)
		}
		if h := cs.getConfigValueDB("snapshot_import_height"); h != altImport {
			t.Errorf("%s: snapshot_import_height %q -> %q trotz Abbruch", tabelle, altImport, h)
		}
	}

	if err := cs.wendeResyncSnapshotAn(g); err != nil {
		t.Fatalf("derselbe Snapshot ohne fremde Sperre: %v", err)
	}
	// Die Frist gehoert der Transaktion: Keine Verbindung des Pools behaelt sie.
	for i := cs.db.Stats().Idle; i > 0; i-- {
		conn, err := cs.db.Conn(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		var wert string
		if err := conn.QueryRowContext(context.Background(), `SHOW lock_timeout`).Scan(&wert); err != nil || wert != "0" {
			t.Errorf("lock_timeout einer Verbindung danach %q (%v), erwartet \"0\"", wert, err)
		}
	}
}

// Der ganze Weg: Solange die Sicherung laeuft, versucht der Resync es wieder,
// und dazwischen ist das Tor offen. Endet sie, gelingt er. Endet sie nicht, ist
// es nach der festen Zahl von Versuchen ein Fehler, und nichts ist geaendert.
func TestResyncFromSnapshotURL_WartetAufSicherung_RealDB(t *testing.T) {
	cs, dag := finalitaetTestAufbau(t, "5000", "4900", "4800")
	configMerken(t, cs, "last_ubi_at", "snapshot_import_height")
	altImport := cs.getConfigValueDB("snapshot_import_height")
	s := snapshotMitFremderKonfig()
	s.Height = 5000
	url, signer := signierterPeer(t, s)

	const pause = 700 * time.Millisecond
	resyncSperreKurz(t, 50*time.Millisecond, pause, 2)
	loslassen := tabelleHalten(t, cs, "chain_accounts")
	beginn := time.Now()
	if fertig, err := dag.ResyncFromSnapshotURL(url, signer); !sperreAbgelaufen(err) || fertig != nil {
		t.Errorf("Sicherung laeuft durch: %v, erwartet eine abgelaufene Sperre", err)
	}
	if d := time.Since(beginn); d < pause {
		t.Errorf("zwei Versuche in %s, ohne die Pause von %s dazwischen", d, pause)
	}
	if dag.resyncInProgress.Load() || !dag.resyncLaeuftMu.TryLock() {
		t.Fatal("nach dem letzten Versuch ist das Tor zu oder kein weiterer Resync moeglich")
	}
	dag.resyncLaeuftMu.Unlock()
	if h := cs.getConfigValueDB("snapshot_import_height"); h != altImport {
		t.Errorf("snapshot_import_height %q -> %q trotz Abbruch", altImport, h)
	}

	resyncSperrPause, resyncSperrVersuche = 300*time.Millisecond, 100
	type ergebnis struct {
		fertig func()
		err    error
	}
	e := make(chan ergebnis, 1)
	go func() {
		fertig, err := dag.ResyncFromSnapshotURL(url, signer)
		e <- ergebnis{fertig, err}
	}()
	// Erst zu (ein Versuch laeuft), dann offen (Pause), dann endet die Sicherung.
	warteBis := func(zu bool) {
		t.Helper()
		for ende := time.Now().Add(20 * time.Second); dag.resyncInProgress.Load() != zu; time.Sleep(time.Millisecond) {
			if time.Now().After(ende) {
				t.Fatalf("das Tor wird nicht zu=%v", zu)
			}
		}
	}
	warteBis(true)
	warteBis(false)
	select {
	case r := <-e:
		t.Fatalf("der Resync endet, waehrend die Sicherung laeuft: %v", r.err)
	default:
	}
	loslassen()
	select {
	case r := <-e:
		if r.err != nil {
			t.Fatal(r.err)
		}
		if !dag.resyncInProgress.Load() {
			t.Error("nach dem Austausch ist das Tor offen, bevor der Aufrufer fertig ist")
		}
		r.fertig()
	case <-time.After(20 * time.Second):
		t.Fatal("der Resync gelingt nach dem Ende der Sicherung nicht")
	}
	if dag.resyncInProgress.Load() {
		t.Error("am Ende ist das Tor zu")
	}
	if h := cs.getConfigValueDB("snapshot_import_height"); h != "5000" {
		t.Errorf("snapshot_import_height %q nach dem Resync, erwartet 5000", h)
	}
}

// Eine fremde Transaktion haelt eine Tabelle und will danach eine, die der
// Austausch schon hat: Beide warteten aufeinander, und Postgres bricht den
// Austausch vor seiner Frist ab. Auch dann ist nichts geaendert, und der
// naechste Versuch gelingt.
func TestResyncFromSnapshotURL_NachVerklemmung_RealDB(t *testing.T) {
	cs, dag := finalitaetTestAufbau(t, "5000", "4900", "4800")
	configMerken(t, cs, "last_ubi_at", "snapshot_import_height")
	s := snapshotMitFremderKonfig()
	s.Height = 5000
	url, signer := signierterPeer(t, s)
	resyncSperreKurz(t, 15*time.Second, 10*time.Millisecond, 3)

	fremd, err := cs.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer fremd.Rollback()
	// Die Verklemmung soll der Austausch bemerken, nicht die fremde Transaktion.
	for _, a := range []string{`SET LOCAL deadlock_timeout = '60s'`, `SET LOCAL statement_timeout = 0`, `LOCK TABLE escrow_accounts IN ACCESS SHARE MODE`} {
		if _, err := fremd.Exec(a); err != nil {
			t.Fatal(err)
		}
	}
	verklemmungen := func() (n int) {
		if err := cs.db.QueryRow(`SELECT deadlocks FROM pg_stat_database WHERE datname = current_database()`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	vorher := verklemmungen()
	ende := make(chan error, 1)
	go func() {
		fertig, err := dag.ResyncFromSnapshotURL(url, signer)
		if err == nil {
			fertig()
		}
		ende <- err
	}()
	// Der Austausch hat chain_accounts und wartet auf escrow_accounts.
	datenbankWartet(t, cs, "relation")
	if _, err := fremd.Exec(`LOCK TABLE chain_accounts IN ACCESS SHARE MODE`); err != nil {
		t.Fatalf("die fremde Transaktion ist das Opfer, nicht der Austausch: %v", err)
	}
	if err := fremd.Rollback(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-ende:
		if err != nil {
			t.Fatalf("nach einer Verklemmung: %v, erwartet einen gelungenen zweiten Versuch", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("der Resync endet nicht")
	}
	for bis := time.Now().Add(10 * time.Second); verklemmungen() == vorher; time.Sleep(50 * time.Millisecond) {
		if time.Now().After(bis) {
			t.Fatal("Testaufbau: es gab keine Verklemmung")
		}
	}
	if h := cs.getConfigValueDB("snapshot_import_height"); h != "5000" {
		t.Errorf("snapshot_import_height %q nach dem Resync, erwartet 5000", h)
	}
}

func TestFremdeSperre(t *testing.T) {
	for code, soll := range map[pq.ErrorCode]bool{"55P03": true, "40P01": true, "57014": false, "23505": false, "40001": false} {
		if ist := fremdeSperre(fmt.Errorf("resync: %w", &pq.Error{Code: code})); ist != soll {
			t.Errorf("%s: %v, erwartet %v", code, ist, soll)
		}
	}
	if fremdeSperre(nil) || fremdeSperre(errors.New("55P03")) {
		t.Error("ein Fehler ohne Code gilt als fremde Sperre")
	}
}

// Der ueberholte Leiter verwirft, was er angenommen hat; sein Zustand enthaelt
// es noch. Bis der des neuen Leiters da ist, bleibt das Tor zu. Bekommt er ihn
// nicht, startet der Knoten mit dem Vermerk neu, statt mit dem alten Zustand
// Bloecke zu bauen.
func TestLeitungUeberholt_BleibtZuBisDerZustandDaIst_RealDB(t *testing.T) {
	for _, f := range []struct {
		name      string
		scheitert int32  // so viele Abrufe scheitern
		selbst    bool   // Leiter ist dieser Knoten
		panik     bool   // der erste Neustart paniert
		vermerk   bool   // der Vermerk fuer den Neustart ist erst nach dem fuenften Versuch speicherbar
		fehlt     string // diese Einstellung des Starts kommt erst beim fuenften Versuch
		neustart  bool
	}{
		{"beim dritten Versuch", 2, false, false, false, "", false},
		{"nie", 1 << 30, false, false, false, "", true},
		{"nie, mit einer Panik", 1 << 30, false, true, false, "", true},
		{"nie, Vermerk zuerst nicht speicherbar", 1 << 30, false, false, true, "", true},
		{"nie, zuerst ohne Quelle fuer den Start", 1 << 30, false, false, false, "BOOTSTRAP_SNAPSHOT_URL", true},
		{"nie, zuerst ohne Unterzeichner fuer den Start", 1 << 30, false, false, false, "BOOTSTRAP_SIGNER", true},
		{"selbst der Leiter", 0, true, false, false, "", true},
	} {
		t.Run(f.name, func(t *testing.T) {
			cs, dag := finalitaetTestAufbau(t, "5000", "4900", "4800")
			configMerken(t, cs, "last_ubi_at", "snapshot_import_height", autoResyncPendingKey)
			v, p, w := leitungStandVersuche, leitungStandPause, leiterWarten
			t.Cleanup(func() { leitungStandVersuche, leitungStandPause, leiterWarten = v, p, w })
			leitungStandVersuche, leitungStandPause, leiterWarten = 3, time.Millisecond, 30*time.Millisecond
			t.Setenv("BOOTSTRAP_SNAPSHOT_URL", "https://quelle.example/api/snapshot")
			t.Setenv("BOOTSTRAP_SIGNER", "0xquelle")
			if f.fehlt != "" {
				t.Setenv(f.fehlt, "")
			}
			s := snapshotMitFremderKonfig()
			s.Height = 5000
			url, signer := signierterPeer(t, s)
			var abrufe atomic.Int32
			var offen, ohneVermerk atomic.Bool
			peer := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/api/snapshot" {
					http.NotFound(rw, r)
					return
				}
				if !dag.resyncInProgress.Load() {
					offen.Store(true)
				}
				n := abrufe.Add(1)
				if !f.vermerk && cs.getConfigValueDB(autoResyncPendingKey) != "1" {
					ohneVermerk.Store(true)
				}
				if f.vermerk && n == 5 {
					if _, err := cs.db.Exec(`DROP TRIGGER test_config_schreiben ON chain_config`); err != nil {
						t.Error(err)
					}
				}
				if f.fehlt != "" && n == 5 {
					os.Setenv(f.fehlt, "jetzt gesetzt") //nolint:errcheck // t.Setenv stellt sie zurueck
				}
				if n <= f.scheitert {
					http.Error(rw, "kaputt", http.StatusInternalServerError)
					return
				}
				weiterreichen(rw, url)
			}))
			t.Cleanup(peer.Close)
			adresse := strings.ToLower(signer)
			l := &Leitung{ich: "0xich", leiter: adresse, urls: map[string]string{adresse: peer.URL}}
			if f.selbst {
				l.ich = adresse
			}
			cs.leitung.Store(l)
			t.Cleanup(func() { cs.leitung.Store(nil) })
			if f.vermerk {
				configSchreibenAendern(t, cs, autoResyncPendingKey, "RAISE EXCEPTION 'nicht speicherbar'")
			}
			neustarts, zuBeimNeustart := 0, false
			alt := atomicNeustart
			t.Cleanup(func() { atomicNeustart = alt })
			panik := f.panik
			atomicNeustart = func(int) {
				if panik {
					panik = false
					panic("im Test")
				}
				neustarts++
				zuBeimNeustart = dag.resyncInProgress.Load()
			}

			dag.leitungUeberholt(7)

			if offen.Load() {
				t.Error("das Tor ist offen, waehrend der Zustand des neuen Leiters noch fehlt")
			}
			if dag.resyncInProgress.Load() {
				t.Error("am Ende ist das Tor zu")
			}
			if ohneVermerk.Load() {
				t.Error("endet der Prozess waehrend eines Versuchs, weiss der Start nichts davon")
			}
			vermerk := cs.getConfigValueDB(autoResyncPendingKey) == "1"
			if f.neustart != (neustarts == 1 && zuBeimNeustart && vermerk) || !f.neustart && (neustarts != 0 || vermerk) {
				t.Errorf("Neustarts %d (Tor zu: %v), Vermerk %v; Neustart erwartet: %v", neustarts, zuBeimNeustart, vermerk, f.neustart)
			}
			if h := cs.getConfigValueDB("snapshot_import_height"); (h == "5000") == f.neustart {
				t.Errorf("snapshot_import_height %q, Neustart erwartet: %v", h, f.neustart)
			}
			if n := abrufe.Load(); f.selbst && n != 0 {
				t.Error("der Knoten holt seinen eigenen Snapshot")
			} else if f.panik && n != 4 || f.fehlt != "" && n != 5 || f.vermerk && n != 6 {
				t.Errorf("%d Abrufe bis zum Neustart", n)
			}
		})
	}
}

// Haelt jemand die Zeile des Vermerks, holt der Knoten den Zustand trotzdem.
func TestLeitungUeberholt_VermerkHaeltNichtAuf_RealDB(t *testing.T) {
	datenbankFristAnheben(t)
	cs, dag := finalitaetTestAufbau(t, "5000", "4900", "4800")
	configMerken(t, cs, autoResyncPendingKey)
	frist := leitungVermerkFrist
	t.Cleanup(func() { leitungVermerkFrist = frist })
	leitungVermerkFrist = 100 * time.Millisecond
	resyncLokalErlauben(t)
	var abrufe atomic.Int32
	peer := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		abrufe.Add(1)
		http.Error(rw, "kaputt", http.StatusInternalServerError)
	}))
	t.Cleanup(peer.Close)
	if err := cs.setConfigValueDB(autoResyncPendingKey, ""); err != nil {
		t.Fatal(err)
	}
	fremd, err := cs.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer fremd.Rollback() //nolint:errcheck // Test
	if _, err := fremd.Exec(`UPDATE chain_config SET value = '' WHERE key = $1`, autoResyncPendingKey); err != nil {
		t.Fatal(err)
	}
	fertig := make(chan bool, 1)
	go func() {
		defer close(fertig)
		fertig <- dag.leitungStandHolen(&Leitung{ich: "0xich", leiter: "0xer", urls: map[string]string{"0xer": peer.URL}}, 1)
	}()
	select {
	case da := <-fertig:
		if da || abrufe.Load() != 1 {
			t.Fatalf("fertig %v nach %d Abrufen", da, abrufe.Load())
		}
	case <-time.After(15 * time.Second):
		t.Error("der Versuch wartet auf die Zeile des Vermerks")
		fremd.Rollback() //nolint:errcheck // Test
		<-fertig
	}
}

// Ein Resync der Selbstheilung dauert laenger als ihre kurze Sperre. Ein
// zweiter Ausloeser stellt sich nicht dahinter an, und die Sperre zaehlt ab dem
// Ende.
func TestSelbstheilung_HoechstensEinerUndSperreAbEnde_RealDB(t *testing.T) {
	cs, dag := finalitaetTestAufbau(t, "5000", "4900", "4800")
	configMerken(t, cs, "last_ubi_at", "snapshot_import_height", autoResyncLastAtKey, autoResyncPendingKey)
	s := snapshotMitFremderKonfig()
	s.Height = 5000
	url, signer := signierterPeer(t, s)
	frei, freigeben := resyncFreigabe()
	defer freigeben()
	var abrufe atomic.Int32
	peer := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		abrufe.Add(1)
		<-frei
		weiterreichen(rw, url)
	}))
	t.Cleanup(peer.Close)
	dag.resyncBootstrapURL, dag.resyncSigner = peer.URL+"/api/snapshot", signer

	erster := make(chan struct{})
	go func() { defer close(erster); dag.triggerAutoResyncEndgueltig("Test") }()
	for ende := time.Now().Add(20 * time.Second); abrufe.Load() == 0; time.Sleep(time.Millisecond) {
		if time.Now().After(ende) {
			t.Fatal("die Heilung holt keinen Snapshot")
		}
	}
	// So lange, dass die kurze Sperre des ersten schon abgelaufen ist.
	if err := cs.setConfigValueDB(autoResyncLastAtKey, "1"); err != nil {
		t.Fatal(err)
	}
	zweiter := make(chan struct{})
	go func() { defer close(zweiter); dag.triggerAutoResyncEndgueltig("Test") }()
	select {
	case <-zweiter:
	case <-time.After(10 * time.Second):
		t.Error("der zweite Ausloeser wartet auf den ersten Resync")
	}
	if dag.lastAutoResyncSuppressedLogAt.Load() == 0 {
		t.Error("der uebergangene Ausloeser steht nicht im Log")
	}
	freigeben()
	<-erster
	<-zweiter
	if n := abrufe.Load(); n != 1 {
		t.Errorf("%d Resyncs, erwartet 1", n)
	}
	if at, _ := strconv.ParseInt(cs.getConfigValueDB(autoResyncLastAtKey), 10, 64); time.Now().Unix()-at > 60 {
		t.Errorf("die Sperre zaehlt ab %d, nicht ab dem Ende", at)
	}
	if dag.selbstheilungLaeuft.Load() {
		t.Error("danach ist keine weitere Heilung moeglich")
	}
}
