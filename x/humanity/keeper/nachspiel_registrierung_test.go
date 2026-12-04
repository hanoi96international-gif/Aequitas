package keeper

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
)

// Befund 02.12.2026 (docs/BLOCK_ANWENDEN_INVARIANTEN.md, Offen 1): Beim
// Nachspielen wurde eine Registrierung bei JEDEM Fehler aus
// registerHumanMitZeitenLocked uebersprungen. Ein Speicherfehler kommt aber
// erst, nachdem das Konto im Speicher schon Mensch mit Startbetrag ist -- der
// Block liefe dann mit diesem halben Stand weiter. Ueberspringen darf nur
// "schon registriert", alles andere rollt den Block zurueck.

func TestNachspielRegistrierung_NurSchonRegistriertWirdUebersprungen(t *testing.T) {
	const w = "0x00000000000000000000000000000000000a0102"
	cs := newTestState()
	cs.mu.Lock()
	if err := cs.registerHumanMitZeitenLocked(context.Background(), w, 5_000_000, 5_000_000, ""); err != nil {
		cs.mu.Unlock()
		t.Fatal(err)
	}
	vorher := acct(cs, w).Balance.String()
	err := cs.registerHumanMitZeitenLocked(context.Background(), w, 5_000_100, 5_000_100, "")
	cs.mu.Unlock()

	if !nachspielRegistrierungUeberspringen(err) {
		t.Fatalf("zweite Registrierung derselben Wallet muss uebersprungen werden, Fehler %v", err)
	}
	// Der Text bleibt gleich: /api/register gibt ihn in der Antwort weiter.
	// Erkannt wird der Fall nur mit errors.Is (auch in recoveryErledigt).
	if err.Error() != "already registered" {
		t.Fatalf("Text geaendert: %q", err.Error())
	}
	if got := acct(cs, w).Balance.String(); got != vorher {
		t.Fatalf("uebersprungene Registrierung hat den Saldo geaendert: %s statt %s", got, vorher)
	}
	if !nachspielRegistrierungUeberspringen(fmt.Errorf("aussen: %w", errSchonRegistriert)) {
		t.Fatal("eingewickeltes errSchonRegistriert nicht erkannt")
	}

	// Missbrauch: kein anderer Fehler darf zum Ueberspringen fuehren, auch
	// nicht einer mit demselben Text aus einer anderen Quelle.
	for _, e := range []error{
		fmt.Errorf("could not save account: %w", errVersionConflict),
		fmt.Errorf("could not enforce wealth cap: %w", errors.New("pool")),
		errors.New("already registered"),
		errors.New("connection reset by peer"),
	} {
		if nachspielRegistrierungUeberspringen(e) {
			t.Fatalf("Fehler %q wuerde uebersprungen statt den Block zurueckzurollen", e)
		}
	}
}

// Der Zweig in replayTransactions selbst: nach registerHumanMitZeitenLocked
// entscheidet nachspielRegistrierungUeberspringen, und der andere Weg setzt
// hardFailure. Ein Beweis-Fixture fuer den ganzen Nachspielweg gibt es nicht
// (Groth16 ueber den Vertrag), deshalb wie nullifier_proof_binding_test.go am
// Quelltext.
func TestNachspielen_RegistrierungsfehlerRolltBlockZurueck(t *testing.T) {
	src, err := os.ReadFile("block.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(src)
	start := strings.Index(text, "dag.state.registerHumanMitZeitenLocked(context.Background(), wallet, block.Timestamp,")
	if start < 0 {
		t.Fatal("Aufruf von registerHumanMitZeitenLocked in replayTransactions nicht gefunden")
	}
	ende := strings.Index(text[start:], "// Track this claim")
	if ende < 0 {
		t.Fatal("Ende des Fehlerzweigs nicht gefunden")
	}
	zweig := text[start : start+ende]
	pruefung := strings.Index(zweig, "if nachspielRegistrierungUeberspringen(err) {")
	if pruefung < 0 {
		t.Fatal("der Fehlerzweig fragt nicht nachspielRegistrierungUeberspringen")
	}
	if !strings.Contains(zweig[pruefung:], "hardFailure = true") {
		t.Fatal("ein Fehler, der nicht uebersprungen wird, setzt kein hardFailure -- der Block liefe mit halbem Stand weiter")
	}
	if !strings.Contains(zweig, "releaseNullifierLocked(context.Background(), nullifier)") {
		t.Fatal("der Nullifier wird im Fehlerzweig nicht mehr freigegeben")
	}
}

// Mit echter Datenbank: ein Versionskonflikt beim Speichern. Er kommt, nachdem
// das Konto im Speicher schon Mensch ist, und darf nicht uebersprungen werden.
func TestNachspielRegistrierung_SpeicherfehlerNichtUebersprungen_RealDB(t *testing.T) {
	truncateDistTestTables(t) // Opt-in-Tor: AEQUITAS_TPS_BENCH=1 und DATABASE_URL
	cs := testKnoten(t, "unused-reg-speicherfehler.json")
	if !cs.useDB {
		t.Fatal("keine Datenbank")
	}
	db, err := sql.Open("postgres", os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	const w = "0x00000000000000000000000000000000000a0101"
	if _, err := db.Exec(`INSERT INTO chain_accounts (address, balance, version) VALUES ($1, 0, 1)
		ON CONFLICT (address) DO UPDATE SET balance = 0, version = 1`, w); err != nil {
		t.Fatal(err)
	}
	cs.mu.Lock()
	cs.ensureAccountLoaded(w)
	// Ein anderer Schreiber aendert die Zeile: die gepruefte Speicherung muss
	// als Konflikt scheitern.
	if _, err := db.Exec(`UPDATE chain_accounts SET version = version + 1 WHERE address = $1`, w); err != nil {
		cs.mu.Unlock()
		t.Fatal(err)
	}
	err = cs.registerHumanMitZeitenLocked(context.Background(), w, 5_000_000, 5_000_000, "")
	acc, _ := cs.accounts.Get(w)
	halb := acc != nil && acc.IsHuman
	cs.mu.Unlock()

	if err == nil {
		t.Fatal("Speichern trotz fremder Aenderung gelungen -- der Test prueft nichts")
	}
	if !halb {
		t.Fatal("Vorbedingung: das Konto ist vor dem Speichern schon als Mensch markiert")
	}
	if nachspielRegistrierungUeberspringen(err) {
		t.Fatalf("Speicherfehler %v wuerde uebersprungen -- der Block liefe mit dem halben Stand weiter", err)
	}
}
