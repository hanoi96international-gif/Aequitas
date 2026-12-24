package keeper

import (
	"context"
	"database/sql"
	"testing"
	"time"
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
