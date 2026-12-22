package keeper

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Regression for a fatal I shipped on 2026-08-15: the cache's mutex lived
// inside the cached struct, and a refresh assigned a whole new struct value —
// replacing the held, locked mutex with a fresh unlocked one. The deferred
// Unlock then released an unlocked mutex, which Go reports as
//
//	fatal error: sync: unlock of unlocked mutex
//
// and which, unlike a panic, no recover() can catch: it terminates the process.
// Every call to /api/health/combined killed the node, and the deploy
// verification step added the same day polls precisely that endpoint.
//
// The mutex is a separate variable now. This exercises the lock/refresh/unlock
// sequence the live code performs, several times in a row — under the old
// arrangement the second Unlock is the one that kills the process, so a single
// pass would not have caught it either.
func TestMeasuredSupplyCache_RefreshDoesNotDisturbTheLock(t *testing.T) {
	for i := 0; i < 5; i++ {
		measuredSupplyMu.Lock()
		measuredSupplyCache.value = float64(i)
		measuredSupplyCache.ok = true
		measuredSupplyCache.err = ""
		measuredSupplyCache.fetched = time.Now()
		measuredSupplyMu.Unlock()
	}
	measuredSupplyMu.Lock()
	got := measuredSupplyCache.value
	measuredSupplyMu.Unlock()
	if got != 4 {
		t.Fatalf("cached value = %v, want 4", got)
	}
}

// Concurrent callers must be safe too — the health endpoint is polled by the
// deploy gate, by monitoring and by the explorer at the same time. Run with
// -race to make this meaningful.
func TestMeasuredSupplyCache_ConcurrentRefresh(t *testing.T) {
	done := make(chan struct{})
	for g := 0; g < 8; g++ {
		go func(n int) {
			defer func() { done <- struct{}{} }()
			for i := 0; i < 50; i++ {
				measuredSupplyMu.Lock()
				measuredSupplyCache.value = float64(n * i)
				measuredSupplyCache.fetched = time.Now()
				measuredSupplyMu.Unlock()
			}
		}(g)
	}
	for g := 0; g < 8; g++ {
		<-done
	}
}

// With no database the function must say so rather than reporting a plausible
// zero — the distinction this whole audit kept finding missing.
func TestMeasuredTotalAEQ_NoDatabaseIsNotZero(t *testing.T) {
	cs := newTestState()
	total, ok, reason := cs.MeasuredTotalAEQ(context.Background())
	if ok {
		t.Fatalf("want ok=false without a database, got total=%v", total)
	}
	if reason == "" {
		t.Fatal("want a reason explaining why it could not be measured")
	}
	rec := cs.SupplyReconciliation(context.Background())
	if rec["measured"] != nil {
		t.Errorf("measured = %v, want nil when it could not be measured", rec["measured"])
	}
	if rec["measured_error"] == nil {
		t.Error("want measured_error set so a reader cannot mistake this for a real zero")
	}
}

// fehlerVerbinder: ein Anschluss, dessen Verbindungsaufbau mit einem Text
// scheitert, wie ihn die Datenbank liefern koennte.
type fehlerVerbinder struct{}

const datenbankText = "dial tcp 10.9.8.7:5432: geheimer Text der Datenbank"

func (fehlerVerbinder) Connect(context.Context) (driver.Conn, error) {
	return nil, errors.New(datenbankText)
}

func (fehlerVerbinder) Driver() driver.Driver { return nil }

// messungVergessen: Der naechste Aufruf von MeasuredTotalAEQ misst neu. Eine
// noch laufende Messung wartet es ab, sonst merkte sie sich danach ihren Stand.
func messungVergessen() {
	measuredSupplyMu.Lock()
	for m := measuredSupplyLaeuft; m != nil; m = measuredSupplyLaeuft {
		measuredSupplyMu.Unlock()
		<-m.fertig
		measuredSupplyMu.Lock()
	}
	defer measuredSupplyMu.Unlock()
	measuredSupplyCache.fetched = time.Time{}
}

// HN6 der Nachpruefung von #832: Ist die Datenbank nicht lesbar, sagen die
// Angaben zur Geldmenge das mit einem festen Text. Vorher stand der Fehler der
// Datenbank (Adresse, Tabellen) in der oeffentlichen Antwort.
func TestSupplyMessung_FehlerDerDatenbankNichtOeffentlich(t *testing.T) {
	db := sql.OpenDB(fehlerVerbinder{})
	t.Cleanup(func() { db.Close() })
	cs := newTestState()
	cs.db = db
	messungVergessen()
	t.Cleanup(messungVergessen)

	// supply_measured_error in /api/status; der zweite Aufruf liest den
	// Zwischenspeicher.
	for i := 0; i < 2; i++ {
		if _, ok, grund := cs.MeasuredTotalAEQ(context.Background()); ok || !strings.HasPrefix(grund, "could not sum chain_accounts") || strings.Contains(grund, "geheim") {
			t.Errorf("Aufruf %d: ok %t, Grund %q", i+1, ok, grund)
		}
	}
	// Die Messung gelingt noch aus dem Zwischenspeicher, die Aufteilung nicht.
	measuredSupplyMu.Lock()
	measuredSupplyCache.value, measuredSupplyCache.ok, measuredSupplyCache.err, measuredSupplyCache.fetched = 0, true, "", time.Now()
	measuredSupplyMu.Unlock()
	rec := cs.SupplyReconciliation(context.Background())
	if grund, _ := rec["breakdown_error"].(string); rec["breakdown"] != nil || !strings.HasPrefix(grund, "could not read the breakdown") {
		t.Errorf("Aufteilung ohne Datenbank: %v", rec)
	}

	if m := leistungMessen(db); m.Fehler != "Commit-Messung gescheitert (Details im Knotenlog)" {
		t.Errorf("Fehler der Commit-Messung: %q", m.Fehler)
	}

	// Die ganze Antwort von /api/health/combined.
	for _, vergessen := range []bool{false, true} {
		if vergessen {
			messungVergessen()
		}
		a := &APIServer{state: cs, blockchain: nachspielDAG(cs)}
		rec := httptest.NewRecorder()
		a.handleCombinedHealth(rec, httptest.NewRequest("GET", "/api/health/combined", nil))
		if !json.Valid(rec.Body.Bytes()) {
			t.Fatalf("kein JSON: %q", rec.Body.String())
		}
		if s := rec.Body.String(); strings.Contains(s, "geheim") || strings.Contains(s, "10.9.8.7") {
			t.Error("die oeffentliche Antwort nennt den Fehler der Datenbank")
		}
	}
}
