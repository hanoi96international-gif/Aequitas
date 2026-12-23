package keeper

import (
	"context"
	"database/sql"
	"os"
	"testing"

	"github.com/ethereum/go-ethereum/crypto"
)

// Der Status nennt den Hash genau des Codes, der in der Datenbank liegt;
// ohne Code null statt eines erfundenen Werts. Echte Datenbank, wegwerfbar.
func TestVertragCodeHashAusDerDatenbank_RealDB(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("braucht DATABASE_URL (wegwerfbare lokale Datenbank)")
	}
	db, err := sql.Open("postgres", url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	// Gemeinsame Tabelle: anlegen wie state.go, nur die eigene Zeile anfassen.
	// Bis 02.10.2026 stand hier DROP TABLE -- die V8-Tests danach fanden
	// evm_contracts nicht mehr und scheiterten, je nach Reihenfolge.
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS evm_contracts (address TEXT PRIMARY KEY, bytecode TEXT NOT NULL, deployer TEXT, deployed_at TIMESTAMP DEFAULT NOW())`); err != nil {
		t.Fatal(err)
	}
	cs := &ChainState{db: db, useDB: true}
	const addr = "0x00000000000000000000000000000000c0de0001"
	db.Exec(`DELETE FROM evm_contracts WHERE address = $1`, addr)
	defer db.Exec(`DELETE FROM evm_contracts WHERE address = $1`, addr)
	codeHashMu.Lock()
	delete(codeHashCache, addr)
	codeHashMu.Unlock()

	if st, err := vertragCodeStand(context.Background(), cs, addr); err != nil || st["code_keccak256"] != nil || st["code_bytes"] != 0 {
		t.Fatalf("ohne Code muss der Hash null sein: %v, %v", st, err)
	}
	code := []byte{0x60, 0x80, 0x60, 0x40, 0x52}
	if err := cs.SaveContract(addr, code, "test"); err != nil {
		t.Fatal(err)
	}
	// Leerer Fund wird hoechstens einmal je Minute neu gefragt: Zwischenspeicher leeren.
	codeHashMu.Lock()
	delete(codeHashCache, addr)
	codeHashMu.Unlock()
	h, n, err := vertragCodeHash(context.Background(), cs, addr)
	if err != nil || h != crypto.Keccak256Hash(code).Hex() || n != len(code) {
		t.Fatalf("Hash %s/%d, erwartet %s/%d", h, n, crypto.Keccak256Hash(code).Hex(), len(code))
	}
}
