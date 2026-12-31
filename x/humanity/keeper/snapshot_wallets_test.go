package keeper

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/crypto"
)

// walletsPeer: ein Peer, der liefern() unterschrieben ausliefert. Liefert die
// Adresse und den Unterzeichner.
func walletsPeer(t *testing.T, liefern func() *StateSnapshot) (url, signer string) {
	t.Helper()
	resyncLokalErlauben(t)
	key, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s := liefern()
		snapshotSignieren(t, s, key)
		_ = json.NewEncoder(w).Encode(s)
	}))
	t.Cleanup(srv.Close)
	return srv.URL + "/api/snapshot", crypto.PubkeyToAddress(key.PublicKey).Hex()
}

// Eine Quelle unterschreibt richtig, nennt hinter einem Nullifier aber eine
// Wallet, die es dort nicht geben kann. Die StateRoot verraet das erst ab dem
// Stichtag (nullifier_inhaber.go). Der Knoten lehnt den ganzen Snapshot ab, und die
// Meldung nennt weder Wallet noch Nullifier.
func TestSnapshotAbruf_FalscheWallet(t *testing.T) {
	t.Setenv("SNAPSHOT_TOKEN", "")
	gut := distTestAddr(0x44d1)
	var nullifier map[string]string
	url, signer := walletsPeer(t, func() *StateSnapshot {
		return &StateSnapshot{Timestamp: time.Now().Unix(), Nullifiers: nullifier}
	})
	for _, f := range []struct {
		name  string
		zwei  string
		grund string // leer: wird angenommen
	}{
		{"zwei verschiedene", distTestAddr(0x44d2), ""},
		{"Quelle kennt eine nicht", snapshotNullifierPlatzhalter, ""},
		{"keine Adresse", "unsinn-4711", "invalid wallet"},
		{"leer", "", "invalid wallet"},
		{"zu kurz", gut[:41], "invalid wallet"},
		{"Null-Adresse", "0x" + strings.Repeat("0", 40), "invalid wallet"},
		{"dieselbe", gut, "one wallet for two"},
		{"dieselbe, gross geschrieben", "0X" + strings.ToUpper(gut[2:]), "one wallet for two"},
	} {
		nullifier = map[string]string{"4711001": gut, "4711002": f.zwei}
		snap, err := fetchAndValidateSnapshot(url, signer)
		if f.grund == "" {
			if err != nil || snap == nil {
				t.Errorf("%s: %v", f.name, err)
			}
			continue
		}
		if err == nil || snap != nil || !strings.Contains(err.Error(), f.grund) {
			t.Errorf("%s: %v, erwartet %q", f.name, err, f.grund)
		} else if strings.Contains(err.Error(), "4711") || strings.Contains(err.Error(), gut) {
			t.Errorf("%s: die Meldung nennt den Inhalt: %v", f.name, err)
		}
	}
	// Zwei Platzhalter sind keine Wallet bei zwei Nullifiern.
	nullifier = map[string]string{"4711001": snapshotNullifierPlatzhalter, "4711002": snapshotNullifierPlatzhalter}
	if _, err := fetchAndValidateSnapshot(url, signer); err != nil {
		t.Errorf("zwei Platzhalter: %v", err)
	}
}

// Steht in der eigenen Tabelle eine Wallet, die es dort nicht geben kann, gibt
// die Quelle in keiner Stufe einen Snapshot heraus, statt einen zu
// unterschreiben, den jeder neue Knoten ablehnt. Eine leere Wallet wird zum
// Platzhalter und haelt ihn nicht auf.
func TestExportSnapshot_UnmoeglicheWallet_RealDB(t *testing.T) {
	cs := exportKnoten(t)
	exportEinfuegen(t, cs, 1)
	for _, f := range []struct {
		name, wallet string
		gut          bool
	}{
		{"dieselbe Wallet", exportWallet(1), false},
		{"keine Adresse", "unsinn", false},
		{"Null-Adresse", "0x" + strings.Repeat("0", 40), false},
		{"leer", "", true},
		{"eigene", exportWallet(2), true},
	} {
		if _, err := cs.db.Exec(`INSERT INTO nullifiers (nullifier, wallet_address) VALUES ($1, $2)
			ON CONFLICT (nullifier) DO UPDATE SET wallet_address = EXCLUDED.wallet_address`, exportNullifierNr(2), f.wallet); err != nil {
			t.Fatal(err)
		}
		for _, voll := range []bool{true, false} {
			if snap := cs.ExportSnapshot(nil, 1, voll); (snap != nil) != f.gut {
				t.Errorf("%s, voll %v: Snapshot %v, erwartet %v", f.name, voll, snap != nil, f.gut)
			}
		}
	}
}

// Der ganze Weg des oeffentlichen Snapshots: Export, Abruf, Import und Resync in
// die Datenbank, dann die Fragen, die ein Block stellt. Ein neuer Knoten kennt
// danach zu jedem Nullifier die Wallet, seine Zustandsabfrage meldet nichts, und
// bio_registrations hat er nicht. Mit einer falschen Wallet darin uebernimmt er
// nichts.
func TestOeffentlicherSnapshot_GanzerWeg_RealDB(t *testing.T) {
	t.Setenv("SNAPSHOT_TOKEN", "")
	quelle := exportKnoten(t)
	exportEinfuegen(t, quelle, 1)
	exportEinfuegen(t, quelle, 2)
	if _, err := quelle.db.Exec(`INSERT INTO bio_registrations (commitment, wallet_address, tx_hash, bio_hash) VALUES ('e44-weg', $1, 'tx', '')`, exportWallet(1)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { quelle.db.Exec(`DELETE FROM bio_registrations WHERE commitment = 'e44-weg'`) })
	oeffentlich, err := json.Marshal(quelle.ExportSnapshot(nil, 1, false))
	if err != nil {
		t.Fatal(err)
	}
	falsch := false
	url, signer := walletsPeer(t, func() *StateSnapshot {
		s := &StateSnapshot{}
		if err := json.Unmarshal(oeffentlich, s); err != nil {
			t.Error(err)
		}
		if falsch {
			s.Nullifiers[exportNullifierNr(2)] = exportWallet(1)
		}
		return s
	})
	for _, weg := range []struct {
		name string
		los  func(cs *ChainState) error
	}{
		{"Import", func(cs *ChainState) error { return cs.ImportSnapshotFromURL(url, signer) }},
		{"Resync", func(cs *ChainState) error {
			g, err := cs.holeResyncSnapshot(url, signer)
			if err != nil {
				return err
			}
			return cs.wendeResyncSnapshotAn(g)
		}},
	} {
		if _, err := quelle.db.Exec(`DELETE FROM bio_registrations WHERE commitment = 'e44-weg'`); err != nil {
			t.Fatal(err)
		}
		neu := exportKnoten(t) // leert die Tabellen
		falsch = true
		if err := weg.los(neu); err == nil || !strings.Contains(err.Error(), "one wallet for two") {
			t.Errorf("%s, falsche Wallet: %v", weg.name, err)
		}
		if n, err := neu.CountChainNullifiers(context.Background()); err != nil || n != 0 {
			t.Errorf("%s, falsche Wallet: %d Nullifier uebernommen, %v", weg.name, n, err)
		}
		falsch = false
		if err := weg.los(neu); err != nil {
			t.Fatalf("%s: %v", weg.name, err)
		}
		for i := 1; i <= 2; i++ {
			if w, err := neu.GetWalletByNullifier(exportNullifierNr(i)); err != nil || w != exportWallet(i) {
				t.Errorf("%s: Wallet zu %d: %q %v, erwartet %q", weg.name, i, w, err, exportWallet(i))
			}
			neu.mu.Lock()
			n, mehrere, err := neu.quantenSNullifierVonLocked(context.Background(), exportWallet(i))
			neu.mu.Unlock()
			if err != nil || mehrere || n != exportNullifierNr(i) {
				t.Errorf("%s: Mensch hinter Wallet %d: %q %v %v", weg.name, i, n, mehrere, err)
			}
		}
		// Die Summe der StateRoot ueber (Nullifier, Wallet) wie an der Quelle.
		var summe nullifierInhaberSumme
		summe.dazu(exportNullifierNr(1), exportWallet(1))
		summe.dazu(exportNullifierNr(2), exportWallet(2))
		if neu.nullifierInhaber != summe {
			t.Errorf("%s: nullifierInhaber ist eine andere als an der Quelle", weg.name)
		}
		if da, err := neu.nullifierOhneWalletDa(context.Background()); err != nil || da {
			t.Errorf("%s: Zustandsabfrage meldet eine fehlende Wallet: %v %v", weg.name, da, err)
		}
		if w := neu.GetWalletByCommitment("e44-weg"); w != "" {
			t.Errorf("%s: bio_registrations kam mit (%q)", weg.name, w)
		}
	}
}
