package keeper

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
)

// testRecipientHex is a well-formed (40 hex char) throwaway recipient
// address used by every signed test tx below.
const testRecipientHex = "0x00000000000000000000000000000000000000be"

// signedRawHex builds a signed legacy tx (same shape contabo-loadtest/main.go
// uses against the real network) and returns its "0x"-prefixed raw hex plus
// the sender address the server-side ecrecover is expected to produce.
func signedRawHex(t *testing.T, nonce uint64, to string) (rawHex string, senderAddr string) {
	t.Helper()
	priv, err := crypto.GenerateKey()
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	tx := types.NewTransaction(nonce, addrFromHexForTest(t, to), big.NewInt(0), 21000, big.NewInt(0), nil)
	signer := types.NewEIP155Signer(big.NewInt(1926))
	signedTx, err := types.SignTx(tx, signer, priv)
	if err != nil {
		t.Fatalf("SignTx: %v", err)
	}
	raw, err := signedTx.MarshalBinary()
	if err != nil {
		t.Fatalf("MarshalBinary: %v", err)
	}
	return "0x" + hex.EncodeToString(raw), strings.ToLower(crypto.PubkeyToAddress(priv.PublicKey).Hex())
}

// txHashAusRaw: der Hash, den eth_sendRawTransaction fuer rawHex melden muss
// (tx.Hash() der dekodierten Transaktion, wie sendRawTransaction ihn bildet).
func txHashAusRaw(t *testing.T, rawHex string) string {
	t.Helper()
	raw, err := hex.DecodeString(strings.TrimPrefix(rawHex, "0x"))
	if err != nil {
		t.Fatalf("raw hex: %v", err)
	}
	var tx types.Transaction
	if err := tx.UnmarshalBinary(raw); err != nil {
		t.Fatalf("UnmarshalBinary: %v", err)
	}
	return tx.Hash().Hex()
}

func addrFromHexForTest(t *testing.T, s string) [20]byte {
	t.Helper()
	b, err := hex.DecodeString(strings.TrimPrefix(s, "0x"))
	if err != nil || len(b) != 20 {
		t.Fatalf("bad test address %q", s)
	}
	var out [20]byte
	copy(out[:], b)
	return out
}

// TestDecodeAndRecoverSender_MatchesOriginalInlineLogic locks in that the
// extracted pure helper (evm_rpc.go) behaves identically to the inline code
// it replaced: valid tx -> correct sender, invalid hex/tx/signature -> the
// same error classification (senderErr distinguishes -32602 vs -32603 in
// sendRawTransaction).
func TestDecodeAndRecoverSender_MatchesOriginalInlineLogic(t *testing.T) {
	rawHex, wantSender := signedRawHex(t, 0, testRecipientHex)

	tx, sender, senderErr, err := decodeAndRecoverSender(rawHex)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if senderErr {
		t.Fatalf("senderErr should be false on success")
	}
	if tx == nil {
		t.Fatalf("expected non-nil tx")
	}
	if sender != wantSender {
		t.Fatalf("sender = %s, want %s", sender, wantSender)
	}

	if _, _, _, err := decodeAndRecoverSender("0xzzzz"); err == nil {
		t.Fatalf("expected error for invalid hex")
	}
	if _, _, _, err := decodeAndRecoverSender("0xdeadbeef"); err == nil {
		t.Fatalf("expected error for garbage (undecodable) transaction bytes")
	}
}

// TestHandleRPC_BatchParallelSendRawTransaction exercises the actual HTTP
// batch path (handleRPC) end-to-end: a batch mixing valid signed txs, a
// non-sendRawTransaction method, and malformed sendRawTransaction entries,
// confirming the parallel decode+ecrecover pre-pass (added 2026-07-25)
// produces byte-for-byte the same shape of response, in the same order, as
// the pre-existing serial code did -- run under -race to catch any data race
// introduced by the new worker-pool pre-pass.
func TestHandleRPC_BatchParallelSendRawTransaction(t *testing.T) {
	// Prueft den Weg vor dem Chain-ID-Wechsel (signiert mit 1926), unabhaengig
	// vom Datum des Testlaufs; danach: TestChainIDWechsel_*, *NeueChainID.
	wechselAb(t, math.MaxInt64)
	// Die Annahmekontrolle lehnt einen Validator ab, der seit 30 s keinen Block
	// produziert hat. In diesem Test produziert nie jemand einen, was unter dem
	// Race-Detector (deutlich langsamer) nach genau 30 s zuschlaegt: der Lauf vom
	// 06.09.2026 scheiterte mit -32005 "has not produced a block since starting
	// 32s ago". Geprueft wird hier das Buendelverhalten, nicht die
	// Annahmekontrolle -- die hat ihre eigenen Tests in admission_control_test.go.
	noteBlockProduced()
	cs := newTestState()
	dag := &BlockDAG{state: cs}
	srv := NewEVMRPCServer(dag, cs)

	const n = 12
	type expect struct {
		sender string
		hash   string
	}
	batchItems := make([]string, 0, n+3)
	expects := make(map[int]expect)

	for i := 0; i < n; i++ {
		rawHex, sender := signedRawHex(t, 0, testRecipientHex)
		idx := len(batchItems)
		batchItems = append(batchItems, fmt.Sprintf(
			`{"jsonrpc":"2.0","id":%d,"method":"eth_sendRawTransaction","params":["%s"]}`, idx, rawHex))
		expects[idx] = expect{sender: sender, hash: txHashAusRaw(t, rawHex)}
	}
	// Non-sendRawTransaction entry interleaved in the middle.
	chainIDIdx := len(batchItems)
	batchItems = append(batchItems, fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"eth_chainId","params":[]}`, chainIDIdx))

	// Malformed entries: invalid hex, and structurally invalid tx bytes.
	badHexIdx := len(batchItems)
	batchItems = append(batchItems, fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"eth_sendRawTransaction","params":["0xzz"]}`, badHexIdx))
	badTxIdx := len(batchItems)
	batchItems = append(batchItems, fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"eth_sendRawTransaction","params":["0xdeadbeef"]}`, badTxIdx))

	body := "[" + strings.Join(batchItems, ",") + "]"

	req := httptest.NewRequest("POST", "/rpc", bytes.NewBufferString(body))
	w := httptest.NewRecorder()
	srv.handleRPC(w, req)

	var results []map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &results); err != nil {
		t.Fatalf("response not valid JSON array: %v\nbody: %s", err, w.Body.String())
	}
	if len(results) != len(batchItems) {
		t.Fatalf("got %d results, want %d", len(results), len(batchItems))
	}

	for idx, exp := range expects {
		res := results[idx]
		if errField, ok := res["error"]; ok {
			t.Fatalf("result[%d] (sender %s) unexpectedly errored: %v", idx, exp.sender, errField)
		}
		hashVal, _ := res["result"].(string)
		if hashVal == "" || !strings.HasPrefix(hashVal, "0x") {
			t.Fatalf("result[%d]: expected a tx hash result, got %#v", idx, res["result"])
		}
		// Die Antwort gehoert zu GENAU diesem Eintrag. Ein Buendelweg, der die
		// Antworten parallel einsammelt und dabei vertauscht, gaebe jedem
		// Absender den Hash eines anderen -- jede Antwort waere trotzdem ein
		// Hash, und die Pruefung darueber bliebe gruen.
		if !strings.EqualFold(hashVal, exp.hash) {
			t.Fatalf("result[%d] (sender %s): hash %s, want %s -- Antworten vertauscht?", idx, exp.sender, hashVal, exp.hash)
		}
	}

	chainRes := results[chainIDIdx]
	if got, _ := chainRes["result"].(string); got != "0x786" {
		t.Fatalf("eth_chainId result = %v, want 0x786", chainRes["result"])
	}

	for _, idx := range []int{badHexIdx, badTxIdx} {
		res := results[idx]
		errObj, ok := res["error"].(map[string]interface{})
		if !ok {
			t.Fatalf("result[%d]: expected an error object, got %#v", idx, res["result"])
		}
		code, _ := errObj["code"].(float64)
		if code != -32602 {
			t.Fatalf("result[%d]: error code = %v, want -32602", idx, errObj["code"])
		}
	}
}

// Ende zu Ende durch den HTTP-Handler: ein Batch mit zwei aufeinanderfolgenden
// Transaktionen desselben Absenders an einen NUR LESENDEN Knoten. Beide muessen
// mit der Meldung des Annahme-Tors abgelehnt werden, und die Nonce muss danach
// unberuehrt sein. Bis zum 23.09.2026 reservierte die Vorab-Reservierung des
// Batch-Wegs die Nonces 0 und 1, bevor das Tor ablehnte (nonce_batch_reserve.go)
// -- die Wallet haette auf diesem Knoten fortan Nonce 2 genannt bekommen und
// waere am annehmenden Knoten mit "nonce too high" gescheitert.
func TestHandleRPC_BatchAnNurLesendenKnotenVerbrenntKeineNonce(t *testing.T) {
	noteBlockProduced()
	cs := newTestState()
	cs.SetzeNurLesend(true)
	dag := &BlockDAG{state: cs}
	srv := NewEVMRPCServer(dag, cs)

	priv, err := crypto.GenerateKey()
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	sender := strings.ToLower(crypto.PubkeyToAddress(priv.PublicKey).Hex())
	signer := types.NewEIP155Signer(big.NewInt(1926))
	var eintraege []string
	for n := uint64(0); n < 2; n++ {
		tx := types.NewTransaction(n, addrFromHexForTest(t, testRecipientHex), big.NewInt(0), 21000, big.NewInt(0), nil)
		signiert, err := types.SignTx(tx, signer, priv)
		if err != nil {
			t.Fatalf("SignTx: %v", err)
		}
		roh, _ := signiert.MarshalBinary()
		eintraege = append(eintraege, fmt.Sprintf(
			`{"jsonrpc":"2.0","id":%d,"method":"eth_sendRawTransaction","params":["0x%s"]}`, n, hex.EncodeToString(roh)))
	}

	req := httptest.NewRequest("POST", "/rpc", bytes.NewBufferString("["+strings.Join(eintraege, ",")+"]"))
	w := httptest.NewRecorder()
	srv.handleRPC(w, req)

	var antworten []map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &antworten); err != nil {
		t.Fatalf("Antwort ist kein JSON-Array: %v -- %s", err, w.Body.String())
	}
	if len(antworten) != 2 {
		t.Fatalf("%d Antworten, erwartet 2: %s", len(antworten), w.Body.String())
	}
	for i, a := range antworten {
		fehler, _ := a["error"].(map[string]interface{})
		meldung, _ := fehler["message"].(string)
		if !strings.Contains(meldung, "nimmt keine Ueberweisungen an") {
			t.Errorf("Eintrag %d: erwartet die Ablehnung des Annahme-Tors, bekam %v", i, a)
		}
	}
	if got := srv.nonceShardFor(sender).nonces[sender]; got != 0 {
		t.Errorf("die Nonce des Absenders steht auf %d, erwartet 0 -- der nur lesende Knoten hat sie "+
			"verbrannt, bevor das Tor ablehnte", got)
	}
}
