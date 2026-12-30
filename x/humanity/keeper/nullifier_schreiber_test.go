package keeper

import (
	"context"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/crypto"
)

// OFFEN.md Zeile 42, Schreiber: nullifierBenutzt liest die Map cs.nullifiers
// ohne cs.mu, nur unter nullifiersMu, bei jeder Registrierung ueber die API.
// Darum haelt jedes Schreiben der Map und des Felds diese Sperre, auch unter
// der Schreibsperre cs.mu (siehe das Feld nullifiersMu): tryClaimNullifierLocked,
// releaseNullifierLocked, SaveNullifier, das Zurueckrollen
// (restoreFromRollbackLockedCtx, neueNullifier), der Umzug, Snapshot-Import
// und Resync, das Laden beim Start. Ohne sie meldet `go test -race` in den
// Tests unten und in nullifier_zuruecknahme_test.go einen Datenwettlauf, oder
// Go beendet den Prozess (concurrent map read and map write).

// TestNullifierMap_SchreibenNurUnterNullifiersMu (am Quelltext): Jedes
// Schreiben der Map cs.nullifiers (Zuweisung an einen Eintrag, delete, clear)
// und jede Zuweisung an das Feld steht in ihrer Funktion hinter einem
// nullifiersMu.Lock(), ohne ein Unlock() ohne defer dazwischen. Gezaehlt
// werden nur Lock() und Unlock() im selben Block wie das Schreiben oder in
// einem, der es umschliesst: Ein Lock() in einem Zweig, der vorher endet,
// schuetzt nichts danach; ein Unlock() in so einem Zweig gilt als Zweig, der
// mit return endet (wie in SaveNullifier). Die Wache sieht Stellen im
// Quelltext, keine Wege. Dafuer sind die Tests mit -race unten da.
func TestNullifierMap_SchreibenNurUnterNullifiersMu(t *testing.T) {
	dateien, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	gefunden := 0
	for _, datei := range dateien {
		if strings.HasSuffix(datei, "_test.go") {
			continue
		}
		fs := token.NewFileSet()
		f, err := parser.ParseFile(fs, datei, nil, 0)
		if err != nil {
			t.Fatalf("%s: %v", datei, err)
		}
		type bereich struct {
			von, bis token.Pos
			name     string
		}
		var ruempfe, bloecke []bereich
		aufgeschoben := map[*ast.CallExpr]bool{}
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.FuncDecl:
				if x.Body != nil {
					ruempfe = append(ruempfe, bereich{x.Body.Pos(), x.Body.End(), x.Name.Name})
				}
			case *ast.FuncLit:
				ruempfe = append(ruempfe, bereich{x.Body.Pos(), x.Body.End(), "Funktionsliteral"})
			case *ast.BlockStmt:
				bloecke = append(bloecke, bereich{x.Pos(), x.End(), ""})
			case *ast.DeferStmt:
				aufgeschoben[x.Call] = true
			}
			return true
		})
		innerster := func(liste []bereich, p token.Pos) int {
			best := -1
			for i, b := range liste {
				if b.von <= p && p < b.bis && (best < 0 || b.von > liste[best].von) {
					best = i
				}
			}
			return best
		}
		// Lock und Unlock von nullifiersMu je Funktionsrumpf, in der
		// Reihenfolge im Quelltext, mit dem Block, in dem sie stehen.
		type aufruf struct {
			pos, von, bis token.Pos
			lock          bool
		}
		aufrufe := map[int][]aufruf{}
		ast.Inspect(f, func(n ast.Node) bool {
			c, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := c.Fun.(*ast.SelectorExpr)
			if !ok || (sel.Sel.Name != "Lock" && sel.Sel.Name != "Unlock") {
				return true
			}
			mu, ok := sel.X.(*ast.SelectorExpr)
			if !ok || mu.Sel.Name != "nullifiersMu" {
				return true
			}
			if sel.Sel.Name == "Unlock" && aufgeschoben[c] {
				return true
			}
			var von, bis token.Pos
			if b := innerster(bloecke, c.Pos()); b >= 0 {
				von, bis = bloecke[b].von, bloecke[b].bis
			}
			r := innerster(ruempfe, c.Pos())
			aufrufe[r] = append(aufrufe[r], aufruf{c.Pos(), von, bis, sel.Sel.Name == "Lock"})
			return true
		})
		istMap := func(e ast.Expr) bool {
			s, ok := e.(*ast.SelectorExpr)
			return ok && s.Sel.Name == "nullifiers"
		}
		pruefe := func(p token.Pos, was string) {
			gefunden++
			r := innerster(ruempfe, p)
			geschuetzt := false
			for _, a := range aufrufe[r] {
				if a.pos >= p {
					break
				}
				if a.von <= p && p < a.bis {
					geschuetzt = a.lock
				}
			}
			if !geschuetzt {
				name := "ausserhalb einer Funktion"
				if r >= 0 {
					name = ruempfe[r].name
				}
				t.Errorf("%s: %s schreibt %s ohne nullifiersMu.Lock() davor -- nullifierBenutzt liest die Map ohne cs.mu, ein Schreiben daneben beendet den Prozess",
					fs.Position(p), name, was)
			}
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch s := n.(type) {
			case *ast.AssignStmt:
				for _, l := range s.Lhs {
					if istMap(l) {
						pruefe(l.Pos(), "das Feld cs.nullifiers")
					}
					if ix, ok := l.(*ast.IndexExpr); ok && istMap(ix.X) {
						pruefe(l.Pos(), "einen Eintrag der Map")
					}
				}
			case *ast.CallExpr:
				if id, ok := s.Fun.(*ast.Ident); ok && (id.Name == "delete" || id.Name == "clear") && len(s.Args) > 0 && istMap(s.Args[0]) {
					pruefe(s.Pos(), id.Name+" auf der Map")
				}
			}
			return true
		})
	}
	// Testaufbau: tryClaimNullifierLocked (2), SaveNullifier (2),
	// releaseNullifierLocked, Import (2), Resync, replaceInMemory...,
	// loadFromDB, Umzug (2).
	if gefunden < 12 {
		t.Fatalf("Testaufbau: nur %d Schreibstellen gefunden, erwartet mindestens 12 -- liest die Wache den Quelltext noch?", gefunden)
	}
}

// nullifierNr: ein Nullifier in kanonischer Form (dezimal).
func nullifierNr(i int) string { return fmt.Sprintf("%d", 0x42000000+i) }

// nullifierLeser fragt nullifierBenutzt bis stop in einer Schleife, wie eine
// Registrierung ueber die API (registerOnV7), ohne cs.mu; im i-ten Durchgang
// nach dem Nullifier welcher(i). Nach jeder Abfrage zaehlt es zaehler hoch.
// Ein Fehler der Abfrage laesst den Test scheitern und beendet den Leser. Der
// Kanal, den es zurueckgibt, schliesst, sobald der Leser endet (nach stop
// oder nach einem Fehler); leserLaufen wartet damit auf den Start.
func nullifierLeser(t *testing.T, cs *ChainState, stop <-chan struct{}, wg *sync.WaitGroup, zaehler *atomic.Int64, welcher func(i int) int) <-chan struct{} {
	beendet := make(chan struct{})
	wg.Add(1)
	go func() {
		defer wg.Done()
		defer close(beendet)
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			default:
			}
			if _, err := cs.nullifierBenutzt(nullifierNr(welcher(i))); err != nil {
				t.Errorf("nullifierBenutzt im Leser: %v", err)
				return
			}
			zaehler.Add(1)
		}
	}()
	return beendet
}

// leserLaufen wartet, bis jeder Zaehler groesser als 0 ist, jeder Leser also
// mindestens eine Abfrage hinter sich hat. Ein Test ruft es, bevor die
// Schreiber beginnen; sonst haengt es vom Scheduler ab, ob Lesen und
// Schreiben ueberhaupt ueberlappen. Endet ein Leser vorher (sein Kanal aus
// nullifierLeser ist zu), bricht der Test ab. Eine Zeitgrenze gibt es nicht;
// laeuft ein Leser nie, haelt go test -timeout den Test an.
func leserLaufen(t *testing.T, beendet []<-chan struct{}, zaehler ...*atomic.Int64) {
	t.Helper()
	for {
		alle := true
		for _, z := range zaehler {
			if z.Load() == 0 {
				alle = false
			}
		}
		if alle {
			return
		}
		for _, b := range beendet {
			select {
			case <-b:
				t.Fatal("Testaufbau: ein Leser endete, bevor jeder Leser eine Abfrage hinter sich hatte")
			default:
			}
		}
		runtime.Gosched()
	}
}

// nullifierBelegt fragt nullifierBenutzt; ein Fehler laesst den Test sofort
// scheitern, er gilt nie als Antwort.
func nullifierBelegt(t *testing.T, cs *ChainState, nullifier string) bool {
	t.Helper()
	benutzt, err := cs.nullifierBenutzt(nullifier)
	if err != nil {
		t.Fatalf("nullifierBenutzt(%s): %v", nullifier, err)
	}
	return benutzt
}

// alleDer64 laesst nullifierLeser reihum nach den Nullifiern 0 bis 63 fragen.
func alleDer64(i int) int { return i % 64 }

// signierterPeer: ein Peer, der s unterschrieben ausliefert. Liefert die URL
// des Snapshots und die Adresse des Unterzeichners.
func signierterPeer(t *testing.T, s *StateSnapshot) (string, string) {
	t.Helper()
	resyncLokalErlauben(t)
	key, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	snapshotSignieren(t, s, key)
	body, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	return srv.URL + "/api/snapshot", crypto.PubkeyToAddress(key.PublicKey).Hex()
}

// snapshotMitNullifiern: ein Snapshot nur mit den Nullifiern von bis
// (ausschliesslich), jeder mit seiner Wallet.
func snapshotMitNullifiern(von, bis int) *StateSnapshot {
	n := make(map[string]string, bis-von)
	for i := von; i < bis; i++ {
		n[nullifierNr(i)] = distTestAddr(0x420000 + i)
	}
	return &StateSnapshot{Timestamp: time.Now().Unix(), Nullifiers: n}
}

// Missbrauch ohne Datenbank (wie im Race-Job der CI): nullifierBenutzt laeuft
// in einer Schleife, waehrend TryClaimNullifier und ReleaseNullifier
// (tryClaimNullifierLocked, releaseNullifierLocked; ebenso das Nachspielen),
// replaceInMemoryFromSnapshotLocked (Resync) und ein Snapshot-Import die Map
// unter der Schreibsperre schreiben. Dazu CountChainNullifiers unter
// cs.mu.RLock neben SaveNullifier unter cs.mu.RLock (wie im Schnellpfad der
// Registrierung).
func TestNullifierSchreiber_NebenNullifierBenutzt_OhneDB(t *testing.T) {
	cs := newAccumTestState()
	url, signer := signierterPeer(t, snapshotMitNullifiern(32, 96))

	stop := make(chan struct{})
	var leser sync.WaitGroup
	var abfragen, zaehlungen atomic.Int64
	nullifierLeser(t, cs, stop, &leser, &abfragen, alleDer64)
	leser.Add(1)
	go func() {
		defer leser.Done()
		for {
			select {
			case <-stop:
				return
			default:
			}
			_, _ = cs.CountChainNullifiers(context.Background())
			zaehlungen.Add(1)
		}
	}()

	var fehler []string
	for i := 0; i < 64; i++ {
		ok, err := cs.TryClaimNullifier(nullifierNr(i), distTestAddr(0x420000+i))
		if err != nil || !ok {
			fehler = append(fehler, fmt.Sprintf("TryClaimNullifier(%d): %v, %v", i, ok, err))
		}
		if i%2 == 1 {
			cs.ReleaseNullifier(nullifierNr(i))
		}
	}
	for k := 0; k < 8; k++ {
		cs.mu.Lock()
		cs.replaceInMemoryFromSnapshotLocked(snapshotMitNullifiern(0, 32))
		cs.mu.Unlock()
	}
	if err := cs.ImportSnapshotFromURL(url, signer); err != nil {
		fehler = append(fehler, fmt.Sprintf("ImportSnapshotFromURL: %v", err))
	}
	for i := 96; i < 160; i++ {
		cs.mu.RLock()
		if err := cs.SaveNullifier(t.Context(), nullifierNr(i), distTestAddr(0x420000+i)); err != nil {
			fehler = append(fehler, fmt.Sprintf("SaveNullifier(%d): %v", i, err))
		}
		cs.mu.RUnlock()
	}
	close(stop)
	leser.Wait()

	for _, f := range fehler {
		t.Error(f)
	}
	if abfragen.Load() == 0 || zaehlungen.Load() == 0 {
		t.Fatal("Testaufbau: kein Leser kam zum Zug")
	}
	// Endstand: 0..31 aus dem Resync, 32..95 aus dem Import, 96..159 gespeichert.
	for _, i := range []int{0, 31, 32, 95, 96, 159} {
		if !nullifierBelegt(t, cs, nullifierNr(i)) {
			t.Errorf("Nullifier %d fehlt nach Resync, Import und Speichern", i)
		}
	}
	if n, err := cs.CountChainNullifiers(context.Background()); n != 160 || err != nil {
		t.Errorf("CountChainNullifiers = %d, %v, erwartet 160", n, err)
	}
}

// nullifierEinfuegenSperren: Ein Trigger laesst das Einfuegen genau dieses
// Nullifiers in die Tabelle nullifiers scheitern, bis zum Testende.
func nullifierEinfuegenSperren(t *testing.T, cs *ChainState, nullifier string) {
	t.Helper()
	if nullifier == "" || strings.Trim(nullifier, "0123456789") != "" {
		t.Fatalf("Testaufbau: %q ist kein dezimaler Nullifier", nullifier)
	}
	for _, q := range []string{
		`CREATE OR REPLACE FUNCTION test_nullifier_gesperrt() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.nullifier = '` + nullifier + `' THEN RAISE EXCEPTION 'Nullifier gesperrt (Test)'; END IF; RETURN NEW; END $$`,
		`DROP TRIGGER IF EXISTS test_nullifier_gesperrt ON nullifiers`,
		`CREATE TRIGGER test_nullifier_gesperrt BEFORE INSERT ON nullifiers FOR EACH ROW EXECUTE FUNCTION test_nullifier_gesperrt()`,
	} {
		if _, err := cs.db.Exec(q); err != nil {
			t.Fatalf("Trigger anlegen: %v", err)
		}
	}
	t.Cleanup(func() {
		cs.db.Exec(`DROP TRIGGER IF EXISTS test_nullifier_gesperrt ON nullifiers`)
	})
}

// imZwischenspeicher: die Wallet zum Nullifier in cs.nullifiers, und ob er
// dort steht; dazu die Zahl der Eintraege.
func imZwischenspeicher(cs *ChainState, nullifier string) (string, bool, int) {
	cs.nullifiersMu.Lock()
	defer cs.nullifiersMu.Unlock()
	w, da := cs.nullifiers[nullifier]
	return w, da, len(cs.nullifiers)
}

// Missbrauch mit Datenbank (Job db-tests; lokal auch mit -race): dieselben
// Schreiber auf ihren Wegen mit Datenbank -- TryClaimNullifier und
// ReleaseNullifier, ein Snapshot-Import, ein Resync --, neben nullifierBenutzt
// in einer Schleife. Dazu die Fehlerwege, ausgeloest von einem Trigger, der
// das Einfuegen eines Nullifiers scheitern laesst: Der Import nimmt dann nur
// seine neuen Eintraege aus dem Zwischenspeicher zurueck, nie einen, der
// vorher schon da war, auch nicht mit derselben Wallet; der Resync setzt die
// alte Map wieder ein.
func TestNullifierSchreiber_NebenNullifierBenutzt_RealDB(t *testing.T) {
	truncateDistTestTables(t)
	// Ohne WAL-Datei setzen Import und Resync keinen Boden fuer das WAL.
	t.Setenv("AEQUITAS_WAL_PATH", filepath.Join(t.TempDir(), "gibt-es-nicht.wal"))
	cs := testKnoten(t, "unused-nullifier-schreiber-test.json")
	if !cs.useDB {
		t.Fatal("erwartet eine echte PostgreSQL-Verbindung")
	}
	t.Cleanup(cs.erzeugerInstanzFreigeben)
	url, signer := signierterPeer(t, snapshotMitNullifiern(32, 96))
	// Der Import, der scheitert: 200 sperrt der Trigger; 0 stand schon da,
	// mit derselben Wallet.
	boese := snapshotMitNullifiern(200, 210)
	boese.Nullifiers[nullifierNr(0)] = distTestAddr(0x420000)
	boeseURL, boeseSigner := signierterPeer(t, boese)
	// Resync: Hoehe weit oben, so loescht er keine Bloecke und liegt nicht
	// hinter der lokalen Hoehe (Rueckschritt-Schranke).
	resync := func(von, bis int, extra ...int) error {
		s := snapshotMitNullifiern(von, bis)
		for _, i := range extra {
			s.Nullifiers[nullifierNr(i)] = distTestAddr(0x420000 + i)
		}
		s.Height = 1 << 40
		return cs.wendeResyncSnapshotAn(&resyncSnapshot{snap: s, peerURL: "http://peer.invalid/api/snapshot", signer: resyncTestSigner})
	}

	// Zwei Leser. Der erste fragt auch nach Nullifiern, die nicht im
	// Zwischenspeicher stehen, also die Tabelle. Jede Abfrage geht durch die
	// Sperre im Verbindungspool von database/sql, die der Schreiber vor dem
	// Schreiben auch nimmt; das ordnet die Zugriffe fuer -race fast immer, und
	// ein Schreiben ohne nullifiersMu bliebe unbemerkt. Der zweite fragt nur
	// nach Nullifier 0, der ab dem ersten Beanspruchen bis zum Ende im
	// Zwischenspeicher steht, und kommt nie an die Datenbank.
	stop := make(chan struct{})
	var leser sync.WaitGroup
	var abfragen, ausDemSpeicher atomic.Int64
	nullifierLeser(t, cs, stop, &leser, &abfragen, alleDer64)
	nullifierLeser(t, cs, stop, &leser, &ausDemSpeicher, func(int) int { return 0 })
	var einmal sync.Once
	leserAnhalten := func() { einmal.Do(func() { close(stop); leser.Wait() }) }
	t.Cleanup(leserAnhalten)

	pruefe := func(schritt string, belegt, frei []int, eintraege int) {
		t.Helper()
		for _, i := range belegt {
			if !nullifierBelegt(t, cs, nullifierNr(i)) {
				t.Errorf("%s: Nullifier %d gilt als frei", schritt, i)
			}
		}
		for _, i := range frei {
			if nullifierBelegt(t, cs, nullifierNr(i)) {
				t.Errorf("%s: Nullifier %d gilt als belegt", schritt, i)
			}
		}
		if _, _, n := imZwischenspeicher(cs, ""); n != eintraege {
			t.Errorf("%s: %d Eintraege im Zwischenspeicher, erwartet %d", schritt, n, eintraege)
		}
	}

	// Import und Resync fuehren die Statistik der Tabelle nach, sonst liest
	// Postgres sie danach ganz statt ueber den Index (nullifierStatistik).
	statistik := func(schritt string, zeilen int) {
		t.Helper()
		var n float64
		if err := cs.db.QueryRow(`SELECT reltuples FROM pg_class WHERE oid = 'nullifiers'::regclass`).Scan(&n); err != nil || int(n) != zeilen {
			t.Errorf("%s: Statistik nennt %v Zeilen, %v, erwartet %d", schritt, n, err, zeilen)
		}
	}

	// Beanspruchen und Freigeben: die geraden 0..62 bleiben.
	for i := 0; i < 64; i++ {
		if ok, err := cs.TryClaimNullifier(nullifierNr(i), distTestAddr(0x420000+i)); err != nil || !ok {
			t.Fatalf("TryClaimNullifier(%d): %v, %v", i, ok, err)
		}
		if i%2 == 1 {
			cs.ReleaseNullifier(nullifierNr(i))
		}
	}
	pruefe("nach dem Beanspruchen", []int{0, 62}, []int{1, 63}, 32)

	// Import: ergaenzt 32..95.
	if err := cs.ImportSnapshotFromURL(url, signer); err != nil {
		t.Fatalf("ImportSnapshotFromURL: %v", err)
	}
	pruefe("nach dem Import", []int{0, 33, 95}, []int{1, 31}, 80)
	statistik("nach dem Import", 80)

	// Import, der scheitert: nur 200..209 kommen wieder heraus.
	nullifierEinfuegenSperren(t, cs, nullifierNr(200))
	if err := cs.ImportSnapshotFromURL(boeseURL, boeseSigner); err == nil || !strings.Contains(err.Error(), "merge-persist failed") {
		t.Fatalf("Import mit gesperrtem Nullifier: %v, erwartet merge-persist failed", err)
	}
	pruefe("nach dem gescheiterten Import", []int{0, 95}, []int{200, 201, 209}, 80)
	if w, da, _ := imZwischenspeicher(cs, nullifierNr(0)); !da || w != distTestAddr(0x420000) {
		t.Errorf("gescheiterter Import: Nullifier 0 (vorher schon da, dieselbe Wallet) im Zwischenspeicher %v, %q -- das Zurueckrollen nahm einen alten Eintrag mit", da, w)
	}

	// Resync, der scheitert: die alte Map kommt zurueck.
	if err := resync(0, 32, 200); err == nil || !strings.Contains(err.Error(), "could not insert nullifier") {
		t.Fatalf("Resync mit gesperrtem Nullifier: %v, erwartet could not insert nullifier", err)
	}
	pruefe("nach dem gescheiterten Resync", []int{0, 33, 95}, []int{1, 31, 200}, 80)

	// Resync: ersetzt alles durch 0..31.
	if err := resync(0, 32); err != nil {
		t.Fatalf("Resync: %v", err)
	}
	pruefe("nach dem Resync", []int{0, 1, 31}, []int{33, 95, 200}, 32)
	statistik("nach dem Resync", 32)

	leserAnhalten()
	if abfragen.Load() == 0 || ausDemSpeicher.Load() == 0 {
		t.Fatal("Testaufbau: ein Leser kam nicht zum Zug")
	}
	if n, err := cs.CountChainNullifiers(context.Background()); n != 32 || err != nil {
		t.Errorf("CountChainNullifiers = %d, %v nach dem Resync, erwartet 32", n, err)
	}
}
