package keeper

import (
	"encoding/json"
	"math/big"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
	"unsafe"

	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/core/types"
)

// Quittung und Antwort zu einer Ueberweisung, die nach dem Verbrauch der Nonce
// scheitert (transferFailed).
type gescheitertProbe struct {
	cs  *ChainState
	srv *EVMRPCServer
	k   testSchluessel
	an  string
}

func neueGescheitertProbe(t *testing.T) *gescheitertProbe {
	t.Helper()
	langerFlushTakt(t)
	truncateDistTestTables(t)
	cs := newWALTestState(t, filepath.Join(t.TempDir(), "probe.wal"))
	untergrenzeZuruecksetzen(t, cs)
	altFrist := walSeqHaltbarFrist
	walSeqHaltbarFrist = 50 * time.Millisecond
	walSchnellpfadDefekt.Store(false)
	altAb := signierteUeberweisungenOverride.Swap(1)
	t.Cleanup(func() {
		walSeqHaltbarFrist = altFrist
		walSchnellpfadDefekt.Store(false)
		walSpeicherungWartetNichtBis.Store(0)
		signierteUeberweisungenOverride.Store(altAb)
	})
	noteBlockProduced()
	p := &gescheitertProbe{cs: cs, srv: NewEVMRPCServer(&BlockDAG{state: cs, blocks: map[string]*Block{}}, cs), k: neuerTestSchluessel(t), an: distTestAddr(890)}
	seedConcurrentTestAccount(t, cs, p.k.addr, 100, time.Now().Unix())
	seedConcurrentTestAccount(t, cs, p.an, 0, time.Now().Unix())
	return p
}

type rpcAntwortProbe struct {
	Result json.RawMessage `json:"result"`
	Error  *RPCError       `json:"error"`
}

func (p *gescheitertProbe) rufen(t *testing.T, methode, wert string) (a rpcAntwortProbe) {
	t.Helper()
	rec := httptest.NewRecorder()
	p.srv.handleRPC(rec, httptest.NewRequest("POST", "/rpc", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"`+methode+`","params":["`+wert+`"]}`)))
	if err := json.Unmarshal(rec.Body.Bytes(), &a); err != nil {
		t.Fatalf("%v: %s", err, rec.Body.String())
	}
	return a
}

func (p *gescheitertProbe) senden(t *testing.T, nonce uint64) (hash string, a rpcAntwortProbe) {
	t.Helper()
	tx, err := types.SignTx(types.NewTransaction(nonce, addrFromHexForTest(t, p.an), big.NewInt(1e18), 21000, big.NewInt(0), nil),
		types.NewEIP155Signer(chainIDFuer(time.Now().Unix())), p.k.key)
	if err != nil {
		t.Fatal(err)
	}
	roh, err := tx.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	return strings.ToLower(tx.Hash().Hex()), p.rufen(t, "eth_sendRawTransaction", hexutil.Encode(roh))
}

// status: "" = keine Quittung.
func (p *gescheitertProbe) status(t *testing.T, hash string) string {
	t.Helper()
	a := p.rufen(t, "eth_getTransactionReceipt", hash)
	if a.Error != nil {
		t.Fatal(a.Error)
	}
	var q *struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal(a.Result, &q); err != nil {
		t.Fatal(err)
	}
	if q == nil {
		return ""
	}
	return q.Status
}

func (p *gescheitertProbe) saldo(t *testing.T, adresse string) float64 {
	t.Helper()
	acc, ok := p.cs.accounts.Get(adresse)
	if !ok {
		t.Fatal("kein Konto ", adresse)
	}
	return acc.Balance.Float()
}

// Plattenfehler des WAL: Die Ueberweisung ist im Speicher gebucht und kommt in
// einen Block. "Gescheitert" liesse die Person noch einmal zahlen.
func TestTransferFailed_OffenOhneQuittung_RealDB(t *testing.T) {
	p := neueGescheitertProbe(t)
	datei := *(**os.File)(unsafe.Pointer(reflect.ValueOf(p.cs.wal).Elem().FieldByName("file").UnsafeAddr()))
	if err := datei.Close(); err != nil { // jeder weitere Schreibversuch scheitert
		t.Fatal(err)
	}
	hash, a := p.senden(t, 0)
	if a.Error == nil || a.Error.Code != -32603 || a.Error.Message != internalUnknownText {
		t.Fatalf("Antwort %s %+v", a.Result, a.Error)
	}
	if s := p.saldo(t, p.an); s != 1 {
		t.Fatalf("beim Empfaenger stehen %v, der Test braucht eine gebuchte Ueberweisung", s)
	}
	if s := p.status(t, hash); s != "" {
		t.Errorf("Quittung %q, obwohl offen ist, ob gebucht wurde", s)
	}
	p.cs.FlushWALNow()
	p.cs.flushTxReceipts()
	var ausgang, quittungen int
	if err := p.cs.db.QueryRow(`SELECT (SELECT count(*) FROM pending_txs), (SELECT count(*) FROM evm_tx_receipts WHERE tx_hash = $1)`, hash).Scan(&ausgang, &quittungen); err != nil {
		t.Fatal(err)
	}
	if ausgang != 1 || quittungen != 0 {
		t.Errorf("im Ausgang %d, erwartet 1; gespeicherte Quittungen %d, erwartet 0", ausgang, quittungen)
	}
	// Ein Block traegt sie: Jetzt gibt es die Quittung.
	b := &Block{Height: 1, Hash: strings.Repeat("ab", 32), Transactions: []Transaction{{Type: "transfer", Wallet: p.k.addr, To: p.an, Amount: 1, TxHash: hash}}}
	p.srv.dag.mu.Lock()
	p.srv.dag.blocks[b.Hash] = b
	p.srv.dag.mu.Unlock()
	if _, err := p.cs.db.Exec(`INSERT INTO chain_tx_block_index (tx_hash, block_height, block_hash, tx_index) VALUES ($1, 1, $2, 0)`, hash, b.Hash); err != nil {
		t.Fatal(err)
	}
	if s := p.status(t, hash); s != "0x1" {
		t.Errorf("im Block, aber Quittung %q", s)
	}
}

// "Gleich nochmal" nach dem Verbrauch der Nonce: Dieselbe Transaktion wird
// abgelehnt, also sagt die Antwort, dass eine neue noetig ist.
func TestTransferFailed_FruehereOffen_RealDB(t *testing.T) {
	p := neueGescheitertProbe(t)
	walSchnellpfadDefekt.Store(true) // der serielle Weg
	offen := func(n int) {
		p.cs.walFlushMu.Lock()
		defer p.cs.walFlushMu.Unlock()
		if p.cs.walRohOffen == nil {
			p.cs.walRohOffen = map[string]int{}
		}
		if p.cs.walRohOffen[p.k.addr] = n; n == 0 {
			delete(p.cs.walRohOffen, p.k.addr)
		}
	}
	offen(1)
	hash, a := p.senden(t, 0)
	if a.Error == nil || a.Error.Code != -32603 || a.Error.Message != errFruehereUeberweisungenOffen.Error()+nonceUsedNote {
		t.Fatalf("Antwort %s %+v", a.Result, a.Error)
	}
	if s := p.status(t, hash); s != "0x0" {
		t.Errorf("Quittung %q, erwartet gescheitert", s)
	}
	// Auch nach einem Neustart: Die Quittung ist gespeichert.
	if _, _, s, _, da := p.cs.GetTxReceipt(hash); !da || s != "0x0" {
		t.Errorf("gespeicherte Quittung %q, vorhanden %v", s, da)
	}
	if s := p.saldo(t, p.k.addr); s != 100 {
		t.Errorf("Saldo %v nach einer Ablehnung", s)
	}
	offen(0)
	if _, a := p.senden(t, 0); a.Error == nil || !strings.Contains(a.Error.Message, "nonce too low") {
		t.Errorf("dieselbe noch einmal: %s %+v", a.Result, a.Error)
	}
	if hash, a := p.senden(t, 1); a.Error != nil || p.status(t, hash) != "0x1" {
		t.Errorf("mit neuer Nonce: %s %+v", a.Result, a.Error)
	}
}
