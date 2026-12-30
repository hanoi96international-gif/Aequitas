package keeper

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/crypto"
)

// TestSnapshotDial_OhneSchalterKeinLoopback: der Test-Schalter
// snapshotDialLokal (snapshot.go) ist im Betrieb aus, und dann gilt fuer den
// Snapshot-Abruf und die Checkpoint-Bloecke beim Resync weiter der
// SSRF-Schutz von pinningDialer. Missbrauch: BOOTSTRAP_SNAPSHOT_URL bzw. die
// Leiter-URL zeigt auf Loopback.
func TestSnapshotDial_OhneSchalterKeinLoopback(t *testing.T) {
	alt := snapshotDialLokal.Load()
	snapshotDialLokal.Store(false)
	defer snapshotDialLokal.Store(alt)

	var erreicht int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		erreicht++
		w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	if _, err := fetchAndValidateSnapshot(srv.URL+"/api/snapshot", "0x0000000000000000000000000000000000000001"); err == nil ||
		!strings.Contains(err.Error(), "private/loopback") {
		t.Fatalf("Snapshot-Abruf von Loopback: %v, erwartet Abweisung durch pinningDialer", err)
	}
	if _, err := fetchAndVerifyBlockFromPeer(srv.URL, 1); err == nil || !strings.Contains(err.Error(), "private/loopback") {
		t.Fatalf("Checkpoint-Block von Loopback: %v, erwartet Abweisung durch pinningDialer", err)
	}
	if _, err := fetchAndVerifySiblingsAtHeight(srv.URL, 1); err == nil || !strings.Contains(err.Error(), "private/loopback") {
		t.Fatalf("Geschwister von Loopback: %v, erwartet Abweisung durch pinningDialer", err)
	}
	if erreicht != 0 {
		t.Fatalf("der Loopback-Server wurde %d-mal erreicht", erreicht)
	}
}

// Mit SNAPSHOT_TOKEN nimmt der Knoten nur den vollen Snapshot, der zu jedem
// Nullifier die Wallet nennt (Nr. 220). Ein falscher Token bringt sonst mit
// Status 200 den oeffentlichen, und ein voller Knoten verloere beim Resync
// unbemerkt seine bio_registrations. Ohne Token gilt der oeffentliche; er nennt
// die Wallets auch (E44).
func TestSnapshotAbruf_TokenVerlangtVollen(t *testing.T) {
	alt := snapshotDialLokal.Load()
	snapshotDialLokal.Store(true)
	defer snapshotDialLokal.Store(alt)
	k, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	quelle := newTestState()
	voll := map[string]string{"21": distTestAddr(0x44c1), "22": distTestAddr(0x44c2)}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(quelle.ExportSnapshot(k, 1, r.Header.Get("Authorization") == "Bearer richtig"))
	}))
	defer srv.Close()
	unterzeichner := crypto.PubkeyToAddress(k.PublicKey).Hex()
	for _, f := range []struct {
		name, token string
		nullifier   map[string]string
		gut         bool
	}{
		{"richtiger Token", "richtig", voll, true},
		{"falscher Token", "falsch", voll, false},
		{"ohne Token", "", voll, true},
		{"Quelle kennt eine Wallet selbst nicht", "richtig", map[string]string{"21": distTestAddr(0x44c1), "22": snapshotNullifierPlatzhalter}, false},
		{"leere Wallet", "richtig", map[string]string{"21": ""}, false},
		{"noch kein Mensch", "falsch", nil, true},
	} {
		quelle.nullifiers = f.nullifier
		t.Setenv("SNAPSHOT_TOKEN", f.token)
		snap, err := fetchAndValidateSnapshot(srv.URL, unterzeichner)
		if (err == nil) != f.gut || (snap != nil) != f.gut {
			t.Errorf("%s: %v", f.name, err)
		}
		if !f.gut && err != nil && !strings.Contains(err.Error(), "SNAPSHOT_TOKEN is set") {
			t.Errorf("%s: Grund %v", f.name, err)
		}
		if f.gut {
			pruefeSnapshotNullifier(t, f.name, snap, f.nullifier)
		}
	}
}
