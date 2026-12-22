package keeper

// Tests zu docs/OFFEN.md, Nr. 106 (Teil 3): Ein Lesefehler bei last_ubi_at
// ist kein "nie gelaufen". Vorher las GetLastUBIAt mit getConfigValueDB, das
// jeden Lesefehler als leeren Wert nahm (0). TryLockDistribution uebersprang
// dann die Sperre ueber Knoten hinweg und setzte die eigene Sperre, der
// Planer und DistributionHealth sahen "nie".

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

// sperreVersuchen ist TryLockDistribution; ein Fehler beendet den Test.
func sperreVersuchen(t *testing.T, cs *ChainState) bool {
	t.Helper()
	gewonnen, err := cs.TryLockDistribution()
	if err != nil {
		t.Fatalf("TryLockDistribution: %v", err)
	}
	return gewonnen
}

// auszahlungZuletzt ist GetLastUBIAt; ein Fehler beendet den Test.
func auszahlungZuletzt(t *testing.T, cs *ChainState) int64 {
	t.Helper()
	v, err := cs.GetLastUBIAt()
	if err != nil {
		t.Fatalf("GetLastUBIAt: %v", err)
	}
	return v
}

// rundeZuletzt ist LetzteVerteilungsrunde; ein Fehler beendet den Test.
func rundeZuletzt(t *testing.T, cs *ChainState) int64 {
	t.Helper()
	v, err := cs.LetzteVerteilungsrunde()
	if err != nil {
		t.Fatalf("LetzteVerteilungsrunde: %v", err)
	}
	return v
}

// sperreSeit ist VerteilungsSperreAb; ein Fehler beendet den Test.
func sperreSeit(t *testing.T, cs *ChainState) int64 {
	t.Helper()
	v, err := cs.VerteilungsSperreAb()
	if err != nil {
		t.Fatalf("VerteilungsSperreAb: %v", err)
	}
	return v
}

// lastUBIAtLesenErsetzen setzt die Naht lastUBIAtLesen fuer diesen Test.
func lastUBIAtLesenErsetzen(t *testing.T, f func(*ChainState) (int64, error)) {
	t.Helper()
	vorher := lastUBIAtLesen
	lastUBIAtLesen = f
	t.Cleanup(func() { lastUBIAtLesen = vorher })
}

// Missbrauch: last_ubi_at laesst sich nicht lesen, das Setzen der Sperre
// gelaenge aber. Vorher galt der Lesefehler als 0, die Sperre ueber Knoten
// hinweg fiel weg, und TryLockDistribution setzte distribution_lock_at und
// liess die Runde zu. Jetzt: Fehler, keine Sperre gesetzt, keine Runde.
func TestTryLockDistribution_LesefehlerSetztKeineSperre_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	// Ein anderer Knoten hat vor einer Stunde ausgezahlt.
	frisch := time.Now().Add(-time.Hour).Unix()
	if err := cs.setConfigValueDB("last_ubi_at", fmt.Sprint(frisch)); err != nil {
		t.Fatal(err)
	}
	if _, da := configDB(t, cs, "distribution_lock_at"); da {
		t.Fatal("Voraussetzung: keine Sperre")
	}

	lastUBIAtLesenErsetzen(t, func(*ChainState) (int64, error) {
		return 0, errors.New("Verbindung abgelehnt (Test)")
	})
	gewonnen, err := cs.TryLockDistribution()
	if err == nil || gewonnen {
		t.Fatalf("Lesefehler: gewonnen %v, Fehler %v; erwartet keine Runde und einen Fehler", gewonnen, err)
	}
	if v, da := configDB(t, cs, "distribution_lock_at"); da {
		t.Fatalf("Lesefehler hat die Sperre gesetzt (%q)", v)
	}

	// Gegenprobe ohne Lesefehler: last_ubi_at ist frisch, also keine Runde,
	// ohne Fehler und ohne Sperre.
	lastUBIAtLesen = func(cs *ChainState) (int64, error) { return cs.GetLastUBIAt() }
	if sperreVersuchen(t, cs) {
		t.Fatal("frische Auszahlung eines anderen Knotens: keine Runde")
	}
	if _, da := configDB(t, cs, "distribution_lock_at"); da {
		t.Fatal("frische Auszahlung: keine Sperre gesetzt")
	}
	// Ist die Auszahlung alt, gewinnt der Knoten die Sperre.
	if err := cs.setConfigValueDB("last_ubi_at", fmt.Sprint(time.Now().Add(-25*time.Hour).Unix())); err != nil {
		t.Fatal(err)
	}
	if !sperreVersuchen(t, cs) {
		t.Fatal("alte Auszahlung, keine Sperre: die Sperre muss gelingen")
	}
}

// Missbrauch: Das Setzen der Sperre scheitert (Tabelle weg). Vorher meldete
// TryLockDistribution nur false, und der Planer schrieb "lief anderswo".
// Jetzt kommt der Fehler zurueck.
func TestTryLockDistribution_SchreibfehlerIstFehler_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	lastUBIAtLesenErsetzen(t, func(*ChainState) (int64, error) { return 0, nil })
	chainConfigWeg(t, cs)
	gewonnen, err := cs.TryLockDistribution()
	if err == nil || gewonnen {
		t.Fatalf("Schreibfehler: gewonnen %v, Fehler %v; erwartet keine Runde und einen Fehler", gewonnen, err)
	}
}

// Ein Lesefehler kommt bei GetLastUBIAt, LetzteVerteilungsrunde,
// VerteilungsSperreAb und TryLockDistribution als Fehler zurueck, nie als 0.
// DistributionHealth zeigt null statt 0 und ist nicht gesund, mit festem Text
// ohne die Meldung der Datenbank. Danach liest alles wieder; fehlende
// Schluessel sind 0 ohne Fehler.
func TestVerteilung_LesefehlerIstKeinNie_RealDB(t *testing.T) {
	resetDistributionOutcomeForTest()
	t.Cleanup(resetDistributionOutcomeForTest)
	cs := newConcurrentTransferTestState(t)
	if a, r, s := auszahlungZuletzt(t, cs), rundeZuletzt(t, cs), sperreSeit(t, cs); a != 0 || r != 0 || s != 0 {
		t.Fatalf("ohne Schluessel: Auszahlung %d, Runde %d, Sperre %d; erwartet 0", a, r, s)
	}
	for k, v := range map[string]string{"last_ubi_at": "1000", "last_distribution_round_at": "2000", "distribution_lock_at": "3000"} {
		if err := cs.setConfigValueDB(k, v); err != nil {
			t.Fatal(err)
		}
	}
	h := cs.DistributionHealth(context.Background())
	if h["healthy"] != true || h["last_payout_at"] != int64(1000) || h["last_round_at"] != int64(2000) {
		t.Fatalf("lesbar: healthy %v, last_payout_at %v, last_round_at %v", h["healthy"], h["last_payout_at"], h["last_round_at"])
	}

	zurueck := chainConfigWeg(t, cs)
	if v, err := cs.GetLastUBIAt(); err == nil {
		t.Errorf("GetLastUBIAt ohne Fehler: %d", v)
	}
	if v, err := cs.LetzteVerteilungsrunde(); err == nil {
		t.Errorf("LetzteVerteilungsrunde ohne Fehler: %d", v)
	}
	if v, err := cs.VerteilungsSperreAb(); err == nil {
		t.Errorf("VerteilungsSperreAb ohne Fehler: %d", v)
	}
	if gewonnen, err := cs.TryLockDistribution(); err == nil || gewonnen {
		t.Errorf("TryLockDistribution: gewonnen %v, Fehler %v", gewonnen, err)
	}
	h = cs.DistributionHealth(context.Background())
	if h["healthy"] != false || h["last_payout_at"] != nil || h["last_round_at"] != nil {
		t.Errorf("Lesefehler: healthy %v, last_payout_at %v, last_round_at %v; erwartet false, nil, nil",
			h["healthy"], h["last_payout_at"], h["last_round_at"])
	}
	if p, _ := h["problem"].(string); p == "" || strings.Contains(p, "chain_config_weg") || strings.Contains(p, "does not exist") {
		t.Errorf("problem: %q; erwartet den festen Text ohne die Meldung der Datenbank", p)
	}

	// Die zweite Marke (Runde, Sperre) liest spaetereMarke; ihr Lesefehler ist
	// ebenfalls ein Fehler, nicht die Basis.
	for _, k := range []string{"last_distribution_round_at", "distribution_lock_at"} {
		if v, err := cs.spaetereMarke(context.Background(), 5, k); err == nil {
			t.Errorf("spaetereMarke(%s) ohne Fehler: %d", k, v)
		}
	}
	zurueck()
	if a, r, s := auszahlungZuletzt(t, cs), rundeZuletzt(t, cs), sperreSeit(t, cs); a != 1000 || r != 2000 || s != 3000 {
		t.Fatalf("wieder lesbar: Auszahlung %d, Runde %d, Sperre %d", a, r, s)
	}
}
