package keeper

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/crypto"
)

// Schreiber der Nullifier-Map unter der Schreibsperre cs.mu (OFFEN.md
// Zeile 42, Schreiber), der Export der Nullifier (Zeile 44) und
// /api/check-nullifier (Zeile 45).
//
// IsNullifierUsed liest cs.nullifiers ohne cs.mu, nur unter nullifiersMu.
// Jeder Schreiber haelt darum nullifiersMu, auch unter der Schreibsperre.
// Ohne die Sperre meldet `go test -race` hier einen Datenwettlauf; ohne
// -race kann Go den Prozess beenden (concurrent map read and map write).

// TestNullifierSchreiber_UnterNullifiersMu_OhneDB: IsNullifierUsed laeuft
// ohne cs.mu, waehrend TryClaimNullifier, ReleaseNullifier und
// replaceInMemoryFromSnapshotLocked die Map unter der Schreibsperre
// schreiben. Ohne Datenbank, laeuft also auch im Race-Job der CI.
func TestNullifierSchreiber_UnterNullifiersMu_OhneDB(t *testing.T) {
	cs := newAccumTestState()
	const runden = 500
	nullifierNr := func(i int) string { return fmt.Sprintf("%d", 0x42100000+i) }
	walletNr := func(i int) string { return distTestAddr(0x421000 + i) }

	stop := make(chan struct{})
	var leser sync.WaitGroup
	leser.Add(1)
	abfragen := 0
	go func() {
		defer leser.Done()
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			default:
			}
			_ = cs.IsNullifierUsed(nullifierNr(i % runden))
			abfragen++
		}
	}()

	for i := 0; i < runden; i++ {
		ok, err := cs.TryClaimNullifier(nullifierNr(i), walletNr(i))
		if err != nil || !ok {
			close(stop)
			leser.Wait()
			t.Fatalf("TryClaimNullifier(%d) = %v, %v", i, ok, err)
		}
		if i%2 == 1 {
			cs.ReleaseNullifier(nullifierNr(i))
		}
		if i%100 == 99 {
			// Der Resync setzt eine neue Map ein (snapshot.go).
			cs.mu.Lock()
			neu := map[string]string{}
			cs.nullifiersMu.Lock()
			for k, v := range cs.nullifiers {
				neu[k] = v
			}
			cs.nullifiersMu.Unlock()
			cs.replaceInMemoryFromSnapshotLocked(&StateSnapshot{Nullifiers: neu})
			cs.mu.Unlock()
		}
	}
	close(stop)
	leser.Wait()

	if abfragen == 0 {
		t.Fatal("Testaufbau: keine Abfrage kam zum Zug")
	}
	for _, i := range []int{0, 1, runden - 2, runden - 1} {
		if got, want := cs.IsNullifierUsed(nullifierNr(i)), i%2 == 0; got != want {
			t.Errorf("IsNullifierUsed(%d) = %v, erwartet %v", i, got, want)
		}
	}
}

// TestExportSnapshot_NullifierAusDerTabelle_RealDB: Mit Datenbank nimmt der
// Export die Nullifier aus der Tabelle, nicht aus dem Zwischenspeicher. Ein
// Eintrag nur in der Tabelle (der Umzug leert den Zwischenspeicher, ueber
// maxInMemNullifiers kommt keiner hinein) fehlte sonst im Snapshot; einer nur
// im Zwischenspeicher (OFFEN.md Zeile 37) kaeme hinein.
func TestExportSnapshot_NullifierAusDerTabelle_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	nurTabelle, nurSpeicher := distTestAddr(0x4401), distTestAddr(0x4402)
	if _, err := cs.db.Exec(`INSERT INTO nullifiers (nullifier, wallet_address) VALUES ($1, $2)`, "4401", nurTabelle); err != nil {
		t.Fatalf("Testaufbau: %v", err)
	}
	cs.mu.Lock()
	cs.nullifiersMu.Lock()
	cs.nullifiers["4402"] = nurSpeicher
	cs.nullifiersMu.Unlock()
	cs.mu.Unlock()

	snap := cs.ExportSnapshot(nil, 1, true)
	if snap == nil {
		t.Fatal("ExportSnapshot = nil")
	}
	if got := snap.Nullifiers["4401"]; got != nurTabelle {
		t.Errorf("Nullifier aus der Tabelle: %q, erwartet %q", got, nurTabelle)
	}
	if got, ok := snap.Nullifiers["4402"]; ok {
		t.Errorf("Nullifier nur im Zwischenspeicher steht im Snapshot (%q)", got)
	}
	// Oeffentlich: derselbe Schluessel, die Wallet ersetzt.
	oeffentlich := cs.ExportSnapshot(nil, 1, false)
	if oeffentlich == nil {
		t.Fatal("ExportSnapshot (oeffentlich) = nil")
	}
	if got := oeffentlich.Nullifiers["4401"]; got != "0x0000000000000000000000000000000000000001" {
		t.Errorf("oeffentlicher Snapshot: Wallet %q statt des Platzhalters", got)
	}
}

// TestExportSnapshot_NullifierNichtLesbar_KeinSnapshot: Laesst sich die
// Tabelle nicht lesen, gibt es keinen Snapshot (fail-closed), statt eines
// Snapshots mit dem Zwischenspeicher oder ganz ohne Nullifier. Ohne
// Datenbank-Server: der Anschluss verbindet nie.
func TestExportSnapshot_NullifierNichtLesbar_KeinSnapshot(t *testing.T) {
	cs := newAccumTestState()
	db, versuche := nieVerbindenDB(t)
	cs.db = db
	cs.nullifiers["4403"] = distTestAddr(0x4403)
	if snap := cs.ExportSnapshot(nil, 1, true); snap != nil {
		t.Errorf("ExportSnapshot ohne lesbare Nullifier = %d Nullifier, erwartet nil", len(snap.Nullifiers))
	}
	if versuche.versuche.Load() == 0 {
		t.Error("Testaufbau: der Export hat die Datenbank nie gefragt")
	}
}

// TestCheckNullifier_WieDieRegistrierung: /api/check-nullifier antwortet
// wie die Pruefung beim Registrieren (IsNullifierUsed). Ein belegter
// Nullifier in Hex-Form heisst belegt; eine nicht lesbare Eingabe ist 400.
// Ohne Datenbank.
func TestCheckNullifier_WieDieRegistrierung(t *testing.T) {
	cs := newAccumTestState()
	a := &APIServer{state: cs}
	dezimal := "4405"
	ok, err := cs.TryClaimNullifier(dezimal, distTestAddr(0x4405))
	if err != nil || !ok {
		t.Fatalf("Testaufbau: %v, %v", ok, err)
	}
	hexForm := "0x" + new(big.Int).SetInt64(4405).Text(16)

	frage := func(n string) (int, string) {
		rec := httptest.NewRecorder()
		a.handleCheckNullifier(rec, httptest.NewRequest(http.MethodGet, "/api/check-nullifier?n="+n, nil))
		return rec.Code, strings.TrimSpace(rec.Body.String())
	}
	for _, n := range []string{dezimal, hexForm} {
		if code, body := frage(n); code != http.StatusOK || body != `{"used":true}` {
			t.Errorf("belegt, n=%s: %d %s, erwartet 200 {\"used\":true}", n, code, body)
		}
	}
	if code, body := frage("4406"); code != http.StatusOK || body != `{"used":false}` {
		t.Errorf("frei: %d %s, erwartet 200 {\"used\":false}", code, body)
	}
	if code, _ := frage("kein-nullifier"); code != http.StatusBadRequest {
		t.Errorf("nicht lesbare Eingabe: %d, erwartet 400", code)
	}
	// Den Inhaber findet GetWalletByNullifier auch in der Hex-Form.
	if got := cs.GetWalletByNullifier(hexForm); got != distTestAddr(0x4405) {
		t.Errorf("GetWalletByNullifier(%s) = %q, erwartet den Inhaber", hexForm, got)
	}
}

// TestCheckNullifier_ZeileOhneWallet_RealDB: Eine Zeile ohne Wallet (alte
// Zeilen aus einem oeffentlichen Snapshot) ist belegt. Bisher zaehlte
// GetWalletByNullifier(n) != "", und die Zeile hiess frei.
func TestCheckNullifier_ZeileOhneWallet_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	a := &APIServer{state: cs}
	if _, err := cs.db.Exec(`INSERT INTO nullifiers (nullifier, wallet_address) VALUES ($1, '')`, "4407"); err != nil {
		t.Fatalf("Testaufbau: %v", err)
	}
	rec := httptest.NewRecorder()
	a.handleCheckNullifier(rec, httptest.NewRequest(http.MethodGet, "/api/check-nullifier?n=4407", nil))
	if body := strings.TrimSpace(rec.Body.String()); rec.Code != http.StatusOK || body != `{"used":true}` {
		t.Errorf("Zeile ohne Wallet: %d %s, erwartet 200 {\"used\":true}", rec.Code, body)
	}
}

// TestIsNullifierUsed_LesefehlerGiltAlsBenutzt: Scheitert die Abfrage der
// Tabelle, meldet IsNullifierUsed belegt (fail-closed), nie frei;
// nullifierBenutzt gibt den Fehler weiter, und /api/check-nullifier
// antwortet 503 statt einer Aussage.
func TestIsNullifierUsed_LesefehlerGiltAlsBenutzt(t *testing.T) {
	cs := newAccumTestState()
	db, _ := nieVerbindenDB(t)
	cs.db = db
	if !cs.IsNullifierUsed("4408") {
		t.Error("IsNullifierUsed bei einem Lesefehler = frei, erwartet belegt")
	}
	if _, err := cs.nullifierBenutzt("4408"); err == nil {
		t.Error("nullifierBenutzt bei einem Lesefehler ohne Fehler")
	}
	a := &APIServer{state: cs}
	rec := httptest.NewRecorder()
	a.handleCheckNullifier(rec, httptest.NewRequest(http.MethodGet, "/api/check-nullifier?n=4408", nil))
	if rec.Code != http.StatusServiceUnavailable || strings.Contains(rec.Body.String(), `"used"`) {
		t.Errorf("/api/check-nullifier bei einem Lesefehler: %d %s, erwartet 503 ohne Aussage", rec.Code, rec.Body.String())
	}
}

// haengtDB: ein database/sql-Anschluss, dessen Abfragen haengen, bis ihr
// Kontext ablaeuft -- eine Datenbank, die nicht antwortet, statt einen
// Fehler zu melden.
type haengtVerbinder struct{}

func (haengtVerbinder) Connect(context.Context) (driver.Conn, error) { return haengtConn{}, nil }
func (haengtVerbinder) Driver() driver.Driver                        { return haengtTreiber{} }

type haengtTreiber struct{}

func (haengtTreiber) Open(string) (driver.Conn, error) { return haengtConn{}, nil }

type haengtConn struct{}

func (haengtConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("haengtConn: kein Prepare")
}
func (haengtConn) Close() error              { return nil }
func (haengtConn) Begin() (driver.Tx, error) { return nil, errors.New("haengtConn: kein Begin") }
func (haengtConn) QueryContext(ctx context.Context, _ string, _ []driver.NamedValue) (driver.Rows, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

// TestExportSnapshot_HaengendeDB_FristUndEinerZugleich: Haengt die
// Datenbank, haelt der Export die Schreibsperre hoechstens fuer die Frist
// und gibt dann keinen Snapshot. Ein zweiter Export zugleich wartet auf den
// Platz hoechstens snapshotExportWarten und bekommt danach keinen; ein Leser
// daneben wartet hoechstens etwa die Frist. Ohne Datenbank-Server.
func TestExportSnapshot_HaengendeDB_FristUndEinerZugleich(t *testing.T) {
	cs := newAccumTestState()
	db := sql.OpenDB(haengtVerbinder{})
	t.Cleanup(func() { db.Close() })
	cs.db = db
	altFrist, altWarten := snapshotNullifierFrist, snapshotExportWarten
	snapshotNullifierFrist, snapshotExportWarten = 500*time.Millisecond, 100*time.Millisecond
	t.Cleanup(func() { snapshotNullifierFrist, snapshotExportWarten = altFrist, altWarten })

	erster := make(chan *StateSnapshot, 1)
	go func() { erster <- cs.ExportSnapshot(nil, 1, true) }()
	// Warten, bis der erste Export die Schreibsperre haelt.
	sperreBelegt := func() bool {
		if cs.mu.TryRLock() {
			cs.mu.RUnlock()
			return false
		}
		return true
	}
	frist := time.Now().Add(5 * time.Second)
	for !sperreBelegt() {
		if time.Now().After(frist) {
			t.Fatal("Testaufbau: der erste Export haelt die Sperre nicht")
		}
		time.Sleep(time.Millisecond)
	}
	start := time.Now()
	if snap := cs.ExportSnapshot(nil, 1, true); snap != nil {
		t.Error("zweiter Export neben einem haengenden lieferte einen Snapshot")
	}
	if d := time.Since(start); d > 400*time.Millisecond {
		t.Errorf("zweiter Export wartete %v, erwartet hoechstens etwa snapshotExportWarten (100ms)", d)
	}
	// Ein Leser daneben wartet hoechstens etwa die Frist -- mit eigener
	// Frist, damit ein Fehler rot statt haengend endet.
	gelesen := make(chan time.Duration, 1)
	go func() {
		cs.mu.RLock()
		gelesen <- time.Since(start)
		cs.mu.RUnlock()
	}()
	select {
	case d := <-gelesen:
		if d > 2*time.Second {
			t.Errorf("cs.mu.RLock wartete %v neben einem haengenden Export, erwartet hoechstens etwa die Frist", d)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("cs.mu.RLock nach 3 s nicht frei: der Export haelt die Schreibsperre ueber die Frist hinaus")
	}
	select {
	case snap := <-erster:
		if snap != nil {
			t.Error("Export mit haengender Datenbank lieferte einen Snapshot")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Export mit haengender Datenbank kam nicht zurueck")
	}
	if freigeben, ok := cs.snapshotExportBelegen(); !ok {
		t.Error("der Platz blieb nach dem Export belegt")
	} else {
		freigeben()
	}
}

// TestExportSnapshot_ZweiterWartetAufDenErsten: Laeuft ein Export, wartet
// ein zweiter auf ihn und liefert danach einen Snapshot, statt sofort keinen
// (der Resync eines anderen Knotens wiederholt nur bei 429, nicht bei 503).
// Ohne Datenbank.
func TestExportSnapshot_ZweiterWartetAufDenErsten(t *testing.T) {
	cs := newAccumTestState()
	freigeben, ok := cs.snapshotExportBelegen() // ein laufender Export
	if !ok {
		t.Fatal("Testaufbau: Platz nicht frei")
	}
	go func() {
		time.Sleep(200 * time.Millisecond)
		freigeben()
	}()
	if snap := cs.ExportSnapshot(nil, 1, true); snap == nil {
		t.Error("zweiter Export bekam keinen Snapshot, obwohl der erste nach 200ms fertig war")
	}
	// Ein zweiter ChainState hat seinen eigenen Platz.
	andere := newAccumTestState()
	belegt, _ := cs.snapshotExportBelegen()
	defer belegt()
	start := time.Now()
	if snap := andere.ExportSnapshot(nil, 1, true); snap == nil || time.Since(start) > time.Second {
		t.Error("der Export eines anderen ChainState wartete auf diesen Platz")
	}
}

// TestImport_ZuruecknehmenNurEigeneNullifier_RealDB: Scheitert der Import
// beim Speichern, nimmt er aus dem Zwischenspeicher nur die Nullifier heraus,
// die er selbst hinzugefuegt hat. Bisher nahm er jeden heraus, den der
// Snapshot mit derselben Wallet nennt, auch einen, der schon vorher da war.
func TestImport_ZuruecknehmenNurEigeneNullifier_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	vorher, vorherWallet := "4410", distTestAddr(0x4410)
	neu, neuWallet := "4411", distTestAddr(0x4411)
	if ok, err := cs.TryClaimNullifier(vorher, vorherWallet); err != nil || !ok {
		t.Fatalf("Testaufbau: %v, %v", ok, err)
	}
	if !cs.IsNullifierUsed(vorher) {
		t.Fatal("Testaufbau: der vorhandene Nullifier fehlt")
	}

	key, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	signer := strings.ToLower(crypto.PubkeyToAddress(key.PublicKey).Hex())
	snap := StateSnapshot{
		Version:   SnapshotVersion,
		Timestamp: time.Now().Unix(),
		Height:    1,
		Pool:      &PoolState{},
		Nullifiers: map[string]string{
			vorher: vorherWallet,
			neu:    neuWallet,
			// Postgres nimmt kein NUL-Byte in TEXT: das Speichern scheitert.
			"4412\x00": distTestAddr(0x4412),
		},
	}
	body, _ := json.Marshal(snap)
	hash := sha256.Sum256(body)
	sig, err := crypto.Sign(hash[:], key)
	if err != nil {
		t.Fatal(err)
	}
	snap.Signature = hex.EncodeToString(sig)
	signiert, _ := json.Marshal(snap)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(signiert)
	}))
	defer srv.Close()
	alt := snapshotDialLokal.Load()
	snapshotDialLokal.Store(true)
	defer snapshotDialLokal.Store(alt)

	if err := cs.ImportSnapshotFromURL(srv.URL+"/api/snapshot", signer); err == nil || !strings.Contains(err.Error(), "nullifier") {
		t.Fatalf("Import = %v, erwartet einen Fehler beim Speichern der Nullifier", err)
	}
	cs.mu.RLock()
	cs.nullifiersMu.Lock()
	_, vorherDa := cs.nullifiers[vorher]
	_, neuDa := cs.nullifiers[neu]
	cs.nullifiersMu.Unlock()
	cs.mu.RUnlock()
	if !vorherDa {
		t.Error("der Import hat beim Zuruecknehmen einen Nullifier entfernt, der vorher schon da war")
	}
	if neuDa {
		t.Error("der Import hat seinen eigenen Nullifier nach dem Fehler nicht zurueckgenommen")
	}
}

// TestGetWalletByNullifier_KleinAusDerTabelle_RealDB: Aus der Tabelle kommt
// die Wallet klein wie aus dem Zwischenspeicher, auch wenn die Zeile sie in
// anderer Schreibweise traegt.
func TestGetWalletByNullifier_KleinAusDerTabelle_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	wallet := distTestAddr(0x4413)
	if _, err := cs.db.Exec(`INSERT INTO nullifiers (nullifier, wallet_address) VALUES ($1, $2)`, "4413", strings.ToUpper(wallet)); err != nil {
		t.Fatalf("Testaufbau: %v", err)
	}
	if got := cs.GetWalletByNullifier("4413"); got != wallet {
		t.Errorf("GetWalletByNullifier = %q, erwartet %q", got, wallet)
	}
}
