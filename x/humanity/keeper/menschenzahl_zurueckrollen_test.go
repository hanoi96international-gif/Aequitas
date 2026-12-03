package keeper

import (
	"context"
	"strings"
	"testing"
)

// Befund 03.12.2026 (beim Test zu INFO-8): registerHumanMitZeitenLocked
// zaehlt humanCount, sobald das Konto gespeichert ist. Scheiterte danach
// etwas (Nullifier einer anderen Wallet, Ausgang, Commit, beim Nachspielen
// ein spaeterer Fehler im Block), rollten Konto und Zeilen zurueck, die Zahl
// aber nicht. TotalHumans und TotalSupply blieben bis zum Neustart zu hoch.

func menschenZaehler(cs *ChainState) int64 {
	cs.humanCountMu.Lock()
	defer cs.humanCountMu.Unlock()
	return cs.humanCount
}

// Ohne Datenbank, also in jeder CI: Schnappschuss, Registrierung,
// Zurueckrollen. Die Zahl steht danach wieder auf dem Stand des
// Schnappschusses. Er ist nicht null, damit auch ein vergessenes Sichern
// auffaellt (Zurueckrollen auf null).
func TestZurueckrollen_SetztMenschenZahlZurueck(t *testing.T) {
	const vorher = "0x00000000000000000000000000000000000a0201"
	const w = "0x00000000000000000000000000000000000a0202"
	cs := newTestState()
	cs.mu.Lock()
	defer cs.mu.Unlock()
	if err := cs.registerHumanMitZeitenLocked(context.Background(), vorher, 5_000_000, 5_000_000, ""); err != nil {
		t.Fatal(err)
	}
	stand := menschenZaehler(cs)
	if stand != 1 {
		t.Fatalf("Vorbedingung: ein Mensch, gezaehlt %d", stand)
	}

	snap := cs.snapshotForRollbackLocked([]string{w}, false, nil)
	if err := cs.registerHumanMitZeitenLocked(context.Background(), w, 5_000_100, 5_000_100, ""); err != nil {
		t.Fatal(err)
	}
	if got := menschenZaehler(cs); got != stand+1 {
		t.Fatalf("Vorbedingung: die Registrierung zaehlt, %d statt %d", got, stand+1)
	}
	if err := cs.restoreFromRollbackLocked(snap); err != nil {
		t.Fatal(err)
	}
	if got := menschenZaehler(cs); got != stand {
		t.Fatalf("nach dem Zurueckrollen %d Menschen gezaehlt, erwartet %d", got, stand)
	}
	if acc, ok := cs.accounts.Get(w); ok && acc.IsHuman {
		t.Fatal("Vorbedingung verfehlt: das Konto ist nach dem Zurueckrollen noch Mensch")
	}
}

// Missbrauch mit Datenbank: eine zweite Wallet versucht sich mit dem
// Nullifier einer schon registrierten zu registrieren. Auf dem gesperrten
// Weg (gestaffelte Klasse) zaehlt registerHumanMitZeitenLocked schon, bevor
// SaveNullifier scheitert. Die Registrierung wird zurueckgerollt, und
// TotalHumans und TotalSupply bleiben. Der nebenlaeufige Weg zaehlt erst nach
// dem Commit und bleibt als Gegenprobe gleich.
func TestRegistrierung_GescheitertZaehltNicht_RealDB(t *testing.T) {
	for i, klasse := range []string{grantKlasseGestaffelt, ""} {
		t.Run(map[string]string{grantKlasseGestaffelt: "gesperrt_gestaffelt", "": "nebenlaeufig"}[klasse], func(t *testing.T) {
			truncateDistTestTables(t) // Opt-in-Tor: AEQUITAS_TPS_BENCH=1 und DATABASE_URL
			cs := testKnoten(t, "unused-reg-zaehlt-nicht.json")
			if !cs.useDB {
				t.Fatal("keine Datenbank")
			}
			v := "0x00000000000000000000000000000000000a03" + []string{"01", "11"}[i]
			w := "0x00000000000000000000000000000000000a03" + []string{"02", "12"}[i]
			n := "0x" + strings.Repeat([]string{"a3", "b3"}[i], 32)
			if err := cs.RegisterHumanAtomic(v, Transaction{Type: "register_human", Wallet: v, Nullifier: n}); err != nil {
				t.Fatal(err)
			}
			menschen, angebot := cs.TotalHumans(), cs.TotalSupply()
			if menschen != 1 {
				t.Fatalf("Vorbedingung: ein Mensch, gezaehlt %d", menschen)
			}

			err := cs.RegisterHumanAtomic(w, Transaction{Type: "register_human", Wallet: w, Nullifier: n, GrantClass: klasse})
			if err == nil || !strings.Contains(err.Error(), "different wallet") {
				t.Fatalf("zweite Wallet mit demselben Nullifier: Fehler %v", err)
			}
			if cs.IsHuman(w) {
				t.Fatal("zweite Wallet ist Mensch geworden")
			}
			if got := cs.TotalHumans(); got != menschen {
				t.Fatalf("TotalHumans %d nach der gescheiterten Registrierung, erwartet %d", got, menschen)
			}
			if got := cs.TotalSupply(); got != angebot {
				t.Fatalf("TotalSupply %.0f nach der gescheiterten Registrierung, erwartet %.0f", got, angebot)
			}
		})
	}
}
