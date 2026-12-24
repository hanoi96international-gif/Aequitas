package keeper

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/crypto"
	"github.com/lib/pq"

	"github.com/hanoi96international-gif/aequitas-chain/x/humanity/wal"
)

// Uebergabe, Schritt 5c (OFFEN.md: Pruefung von #712, Befund 1, Teil c, und
// „Neu 06.12.“ zur Untergrenze des WAL): Snapshot-Import und Resync
// (snapshot.go) ersetzen den Zustand in einer Transaktion. Meldete ihr Commit
// einen Fehler, rollten sie den Speicher zurueck, obwohl der Commit geschehen
// sein konnte; und die Untergrenze des WAL setzten sie erst nach dem Commit,
// in eigenen Schreibvorgaengen. Starb der Prozess dazwischen, fehlte sie, und
// der naechste Start spielte das WAL ueber den ersetzten Zustand. Jetzt
// committen beide ueber commitOderNeustart, und die Untergrenze steht in der
// Transaktion des Ersatzes: Scheitert sie, wird nichts ersetzt. Ein Commit,
// der sicher nichts festschrieb (errNichtFestgeschrieben, Pruefung von #753,
// H1), nimmt zurueck wie ein Fehler vor dem Commit.

const (
	schnappAlt   = "0x00000000000000000000000000000000005c0a01" // vor dem Ersatz in Speicher und Datenbank
	schnappNeu   = "0x00000000000000000000000000000000005c0a02" // kommt mit dem Snapshot
	schnappKopf  = 5                                            // Saetze in der WAL-Datei des Tests
	schnappAltWS = 7                                            // wal_seq von schnappAlt vor dem Ersatz
)

// schnappWAL: eine WAL-Datei mit schnappKopf Saetzen unter AEQUITAS_WAL_PATH.
// Das WAL ist in den Tests nicht offen; die Untergrenze liest den Kopf aus der
// Datei (walKopfFuerBoden).
func schnappWAL(t *testing.T) {
	t.Helper()
	pfad := filepath.Join(t.TempDir(), "schnapp.wal")
	w, err := wal.Open(pfad)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < schnappKopf; i++ {
		payload, _ := json.Marshal(walTransferRecord{From: schnappAlt, To: schnappNeu, Amount: 1, TxHash: "0x5c"})
		if _, err := w.Append(payload); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AEQUITAS_WAL_PATH", pfad)
}

// schnappAufbau: ein Knoten mit Datenbank. schnappAlt steht in Speicher und
// Datenbank (Saldo 5, wal_seq 7), im Ausgang des WAL steht ein Vermerk
// (seq 3), eine Untergrenze gibt es noch nicht.
func schnappAufbau(t *testing.T) *ChainState {
	t.Helper()
	truncateDistTestTables(t)
	cs := testKnoten(t, "unused-commit-schnappschuss-test.json")
	if !cs.useDB {
		t.Fatal("erwartet eine echte PostgreSQL-Verbindung")
	}
	t.Cleanup(cs.erzeugerInstanzFreigeben)
	alt := &AccountState{Address: schnappAlt, Balance: NewDecimal(5)}
	cs.mu.Lock()
	cs.accounts.Set(schnappAlt, alt)
	err := cs.saveAccountToDBCtx(context.Background(), alt)
	cs.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cs.db.Exec(`UPDATE chain_accounts SET wal_seq = $1 WHERE lower(address) = $2`, schnappAltWS, schnappAlt); err != nil {
		t.Fatal(err)
	}
	if _, err := cs.db.Exec(`INSERT INTO wal_ausgang_vermerk (seq) VALUES (3)`); err != nil {
		t.Fatal(err)
	}
	return cs
}

// schnappFuellen ergaenzt den Snapshot eines Tests, nil: nichts.
var schnappFuellen func(*StateSnapshot)

// schnappSnapshot: ein Snapshot mit genau einem Konto, schnappNeu (Saldo 9),
// und dem, was schnappFuellen ergaenzt.
func schnappSnapshot() *StateSnapshot {
	s := &StateSnapshot{
		Timestamp: time.Now().Unix(),
		Accounts:  []*AccountState{{Address: schnappNeu, Balance: NewDecimal(9)}},
	}
	if schnappFuellen != nil {
		schnappFuellen(s)
	}
	return s
}

// schnappWeg: ein Weg, der den Zustand aus schnappSnapshot ersetzt oder
// ergaenzt. ersetzt: Der Resync loescht schnappAlt; der Import laesst es
// stehen.
type schnappWeg struct {
	name    string
	ersetzt bool
	los     func(t *testing.T, cs *ChainState) error
}

func schnappWege() []schnappWeg {
	return []schnappWeg{
		{name: "Resync", ersetzt: true, los: func(t *testing.T, cs *ChainState) error {
			return cs.wendeResyncSnapshotAn(&resyncSnapshot{snap: schnappSnapshot(), peerURL: "http://peer.invalid/api/snapshot", signer: resyncTestSigner})
		}},
		{name: "Import", ersetzt: false, los: func(t *testing.T, cs *ChainState) error {
			srv, signer := schnappPeer(t)
			return cs.ImportSnapshotFromURL(srv.URL+"/api/snapshot", signer)
		}},
	}
}

// schnappPeer: ein Peer, der schnappSnapshot unterschrieben ausliefert.
// Liefert den Server und die Adresse des Unterzeichners.
func schnappPeer(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	resyncLokalErlauben(t)
	key, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s := schnappSnapshot()
		snapshotSignieren(t, s, key)
		_ = json.NewEncoder(w).Encode(s)
	}))
	t.Cleanup(srv.Close)
	return srv, crypto.PubkeyToAddress(key.PublicKey).Hex()
}

// schnappKonto: der Saldo von addr in der Datenbank; ok == false, wenn die
// Zeile fehlt.
func schnappKonto(t *testing.T, cs *ChainState, addr string) (saldo float64, walSeq int64, ok bool) {
	t.Helper()
	err := cs.db.QueryRow(`SELECT balance::float8, wal_seq FROM chain_accounts WHERE lower(address) = $1`, addr).Scan(&saldo, &walSeq)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, false
	}
	if err != nil {
		t.Fatal(err)
	}
	if saldo >= float64(DecimalPrecision) {
		saldo /= float64(DecimalPrecision)
	}
	return saldo, walSeq, true
}

// schnappVermerke: die Vermerke im Ausgang des WAL.
func schnappVermerke(t *testing.T, cs *ChainState) int {
	t.Helper()
	var n int
	if err := cs.db.QueryRow(`SELECT count(*) FROM wal_ausgang_vermerk`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// schnappSpeicher: steht addr im Speicher?
func schnappSpeicher(cs *ChainState, addr string) bool {
	cs.mu.RLock()
	defer cs.mu.RUnlock()
	_, ok := cs.accounts.Get(addr)
	return ok
}

// schnappWieVorher: Datenbank und Speicher tragen nichts vom Snapshot und
// keine Untergrenze; der Vermerk steht noch.
func schnappWieVorher(t *testing.T, cs *ChainState) {
	t.Helper()
	if saldo, ws, ok := schnappKonto(t, cs, schnappAlt); !ok || saldo != 5 || ws != schnappAltWS {
		t.Fatalf("schnappAlt in der Datenbank: vorhanden %v, Saldo %v, wal_seq %d -- erwartet unveraendert (5, %d)", ok, saldo, ws, schnappAltWS)
	}
	if _, _, ok := schnappKonto(t, cs, schnappNeu); ok {
		t.Fatal("schnappNeu steht in der Datenbank -- der Ersatz wurde geschrieben, obwohl er scheiterte")
	}
	if v, ok := configDB(t, cs, walRecoveryFloorKey); ok {
		t.Fatalf("Untergrenze %q steht in der Datenbank -- erwartet keine", v)
	}
	if n := schnappVermerke(t, cs); n != 1 {
		t.Fatalf("%d Vermerke im Ausgang -- erwartet der eine von vorher", n)
	}
	if !schnappSpeicher(cs, schnappAlt) || schnappSpeicher(cs, schnappNeu) {
		t.Fatalf("Speicher: schnappAlt %v, schnappNeu %v -- erwartet wie vorher (true, false)",
			schnappSpeicher(cs, schnappAlt), schnappSpeicher(cs, schnappNeu))
	}
}

// schnappMitBoden: Die Datenbank traegt den Ersatz und mit ihm die
// Untergrenze schnappKopf; die Vermerke sind weg, die naechste Vermerk-Seq ist
// schnappKopf+1.
func schnappMitBoden(t *testing.T, cs *ChainState, w schnappWeg) {
	t.Helper()
	if saldo, _, ok := schnappKonto(t, cs, schnappNeu); !ok || saldo != 9 {
		t.Fatalf("schnappNeu in der Datenbank: vorhanden %v, Saldo %v -- erwartet 9", ok, saldo)
	}
	_, ws, ok := schnappKonto(t, cs, schnappAlt)
	if w.ersetzt && ok {
		t.Fatal("schnappAlt steht nach dem Resync noch in der Datenbank")
	}
	if !w.ersetzt && (!ok || ws != 0) {
		t.Fatalf("schnappAlt nach dem Import: vorhanden %v, wal_seq %d -- erwartet vorhanden mit wal_seq 0 (ueber der Untergrenze)", ok, ws)
	}
	if v, _ := configDB(t, cs, walRecoveryFloorKey); v != strconv.Itoa(schnappKopf) {
		t.Fatalf("Untergrenze in der Datenbank %q -- erwartet %d: Der Ersatz steht ohne sie da, und der naechste Start spielte das WAL darueber", v, schnappKopf)
	}
	if n := schnappVermerke(t, cs); n != 0 {
		t.Fatalf("%d Vermerke im Ausgang nach dem Ersatz -- erwartet keiner", n)
	}
	if v, _ := configDB(t, cs, walVermerkAbKey); v != strconv.Itoa(schnappKopf+1) {
		t.Fatalf("%s = %q -- erwartet %d", walVermerkAbKey, v, schnappKopf+1)
	}
}

// schnappSperreFrei: cs.mu und activeTx sind frei.
func schnappSperreFrei(t *testing.T, cs *ChainState) {
	t.Helper()
	if !cs.mu.TryLock() {
		t.Fatal("cs.mu bleibt gesperrt")
	}
	offen := cs.aktiveTxRoh()
	cs.mu.Unlock()
	if offen != nil {
		t.Fatal("activeTx bleibt gesetzt")
	}
}

// Gutfall: Die Untergrenze und die Vermerke stehen nach dem Ersatz in der
// Datenbank, ohne Neustart.
func TestSchnappschuss_UntergrenzeMitDemErsatz_RealDB(t *testing.T) {
	for _, w := range schnappWege() {
		t.Run(w.name, func(t *testing.T) {
			cs := schnappAufbau(t)
			schnappWAL(t)
			code, _ := neustartMerken(t, cs)
			if err := w.los(t, cs); err != nil {
				t.Fatalf("%s: %v", w.name, err)
			}
			if *code != -1 {
				t.Fatalf("Gutfall: Neustart mit Code %d", *code)
			}
			schnappSperreFrei(t, cs)
			schnappMitBoden(t, cs, w)
			if !schnappSpeicher(cs, schnappNeu) || schnappSpeicher(cs, schnappAlt) != !w.ersetzt {
				t.Fatalf("Speicher: schnappNeu %v, schnappAlt %v", schnappSpeicher(cs, schnappNeu), schnappSpeicher(cs, schnappAlt))
			}
		})
	}
}

// Gutfall wie bisher: Ist die WAL-Datei nicht da (os.Stat scheitert), gibt es
// keine Untergrenze, und nichts wird verworfen (walKopfFuerBoden); der Ersatz
// gelingt.
func TestSchnappschuss_OhneWALDateiKeinBoden_RealDB(t *testing.T) {
	for _, w := range schnappWege() {
		t.Run(w.name, func(t *testing.T) {
			cs := schnappAufbau(t)
			t.Setenv("AEQUITAS_WAL_PATH", filepath.Join(t.TempDir(), "fehlt.wal"))
			code, _ := neustartMerken(t, cs)
			if err := w.los(t, cs); err != nil {
				t.Fatalf("%s: %v", w.name, err)
			}
			if *code != -1 {
				t.Fatalf("Neustart mit Code %d", *code)
			}
			schnappSperreFrei(t, cs)
			if _, _, ok := schnappKonto(t, cs, schnappNeu); !ok {
				t.Fatal("schnappNeu fehlt in der Datenbank")
			}
			if v, ok := configDB(t, cs, walRecoveryFloorKey); ok {
				t.Fatalf("Untergrenze %q ohne WAL-Datei", v)
			}
			if n := schnappVermerke(t, cs); n != 1 {
				t.Fatalf("%d Vermerke -- ohne lesbare Datei wird nichts verworfen, erwartet 1", n)
			}
		})
	}
}

// Missbrauch: Die Untergrenze laesst sich nicht schreiben (die Tabelle der
// Vermerke fehlt), oder die WAL-Datei ist da und laesst sich nicht oeffnen
// (ein Socket). Dann ersetzt der Weg nichts, in der Datenbank nicht und im
// Speicher nicht, und meldet den Fehler; kein Neustart. Vorher stand der
// Ersatz ohne Untergrenze da.
func TestSchnappschuss_OhneUntergrenzeKeinErsatz_RealDB(t *testing.T) {
	faelle := []struct {
		name    string
		stoeren func(t *testing.T, cs *ChainState) (heilen func())
	}{
		{"Untergrenze nicht schreibbar", func(t *testing.T, cs *ChainState) func() {
			schnappWAL(t)
			if _, err := cs.db.Exec(`ALTER TABLE wal_ausgang_vermerk RENAME TO wal_ausgang_vermerk_5c`); err != nil {
				t.Fatal(err)
			}
			heilen := func() {
				if _, err := cs.db.Exec(`ALTER TABLE IF EXISTS wal_ausgang_vermerk_5c RENAME TO wal_ausgang_vermerk`); err != nil {
					t.Errorf("Tabelle der Vermerke nicht zurueck: %v", err)
				}
			}
			t.Cleanup(heilen)
			return heilen
		}},
		{"WAL-Datei nicht lesbar", func(t *testing.T, cs *ChainState) func() {
			pfad := filepath.Join(t.TempDir(), "w.sock")
			l, err := net.Listen("unix", pfad)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { l.Close() })
			t.Setenv("AEQUITAS_WAL_PATH", pfad)
			return func() {}
		}},
	}
	for _, w := range schnappWege() {
		for _, f := range faelle {
			t.Run(w.name+"/"+f.name, func(t *testing.T) {
				cs := schnappAufbau(t)
				code, _ := neustartMerken(t, cs)
				heilen := f.stoeren(t, cs)
				err := w.los(t, cs)
				heilen()
				if err == nil || !strings.Contains(err.Error(), "WAL recovery floor") {
					t.Fatalf("%s ohne Untergrenze: Fehler %v -- erwartet einen Fehler der Untergrenze, und nichts ersetzt", w.name, err)
				}
				if *code != -1 {
					t.Fatalf("Neustart mit Code %d -- ein Fehler vor dem Commit startet nicht neu", *code)
				}
				schnappSperreFrei(t, cs)
				schnappWieVorher(t, cs)
			})
		}
	}
}

// Missbrauch: Der Commit geschieht und meldet trotzdem einen Fehler (die
// Verbindung reisst nach dem Festschreiben ab). Der Knoten startet unter cs.mu
// neu und fasst den Speicher nicht an; die Datenbank traegt den Ersatz und mit
// ihm die Untergrenze. Vorher stellte der Resync den alten Speicher wieder her,
// der Import nahm seine Ergaenzung zurueck, und die Untergrenze fehlte.
func TestSchnappschuss_CommitGeschahMitFehlerStartetNeu_RealDB(t *testing.T) {
	for _, w := range schnappWege() {
		t.Run(w.name, func(t *testing.T) {
			cs := schnappAufbau(t)
			schnappWAL(t)
			code, unterSperre := neustartMerken(t, cs)
			commits := commitGeschahMitFehler(t)
			err := w.los(t, cs)
			if err == nil || !strings.Contains(err.Error(), "outcome unknown") {
				t.Fatalf("%s: Fehler %v -- erwartet den Fehler des Commits, ohne Zurueckrollen", w.name, err)
			}
			if *commits != 1 {
				t.Fatalf("Testaufbau: %d Commits, erwartet einer", *commits)
			}
			if *code != 9 || !*unterSperre {
				t.Fatalf("Neustart-Code %d, unter cs.mu %v -- erwartet 9, true", *code, *unterSperre)
			}
			schnappSperreFrei(t, cs)
			schnappMitBoden(t, cs, w)
			if !schnappSpeicher(cs, schnappNeu) {
				t.Fatal("schnappNeu fehlt im Speicher -- der Speicher wurde nach dem Commit zurueckgenommen")
			}
			if w.ersetzt && schnappSpeicher(cs, schnappAlt) {
				t.Fatal("schnappAlt steht wieder im Speicher -- der Resync stellte den alten Speicher nach dem Commit wieder her")
			}
		})
	}
}

// Missbrauch (Pruefung von #753, H1, fuer Import und Resync): Unmittelbar vor
// dem Commit scheitert eine Anweisung in der Transaktion, und ihr Fehler wird
// uebergangen. Der echte Commit meldet dann pq.ErrInFailedTransaction: Sicher
// ist nichts festgeschrieben. Kein Neustart; der Weg nimmt den Speicher
// zurueck wie bei einem Fehler vor dem Commit, die Datenbank traegt nichts vom
// Ersatz und keine Untergrenze, und er meldet errNichtFestgeschrieben.
func TestSchnappschuss_CommitOhneWirkungNimmtZurueck_RealDB(t *testing.T) {
	for _, w := range schnappWege() {
		t.Run(w.name, func(t *testing.T) {
			cs := schnappAufbau(t)
			schnappWAL(t)
			code, _ := neustartMerken(t, cs)
			commits, gemeldet := commitBeobachten(t, func(tx *sql.Tx) { anweisungScheitertUebergangen(t, tx) })
			err := w.los(t, cs)
			if *commits != 1 {
				t.Fatalf("Testaufbau: %d Commits, erwartet einer", *commits)
			}
			if !errors.Is(*gemeldet, pq.ErrInFailedTransaction) {
				t.Fatalf("Testaufbau: der Commit meldete %v, erwartet pq.ErrInFailedTransaction", *gemeldet)
			}
			if *code != -1 {
				t.Fatalf("Neustart (Code %d), obwohl sicher nichts festgeschrieben ist", *code)
			}
			if !errors.Is(err, errNichtFestgeschrieben) {
				t.Fatalf("%s: Fehler %v, erwartet errNichtFestgeschrieben", w.name, err)
			}
			schnappSperreFrei(t, cs)
			schnappWieVorher(t, cs)
		})
	}
}
