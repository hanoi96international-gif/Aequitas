package keeper

import (
	"encoding/json"
	"math/big"
	"sync"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
)

// Ist die Zeile eines Kontos, das nicht im Speicher steht, nicht zu lesen,
// ist das Konto unbekannt, nicht leer (lesegrenze.go, kontoNurLesen). Wer mit
// dem Wert entscheidet und "unbekannt" nicht wie "keine Zeile" behandeln
// darf, liest mit readAccountGemeldet.

// kontenGesperrt sperrt chain_accounts (ACCESS EXCLUSIVE) in einer eigenen
// Transaktion, solange frage laeuft: Jede Abfrage der Tabelle wartet und
// scheitert nach 5 s (kontoAnsichtFrist; dieselbe Grenze setzt auch
// statement_timeout des Pools, siehe NewChainState). Die Frist allein prueft
// darum der Test mit vollem Pool (beiVollemPool), nicht dieser. frage laeuft
// in einer eigenen Goroutine und ist fruehestens nach der Frist fertig,
// spaetestens 5 s danach, sonst bricht der Test ab.
func kontenGesperrt(t *testing.T, cs *ChainState, frage func()) {
	t.Helper()
	sperre, err := cs.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	freigeben := sync.OnceFunc(func() { sperre.Rollback() })
	defer freigeben()
	if _, err := sperre.Exec(`LOCK TABLE chain_accounts IN ACCESS EXCLUSIVE MODE`); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	fertig := make(chan struct{})
	go func() {
		defer close(fertig)
		frage()
	}()
	select {
	case <-fertig:
		if d := time.Since(start); d < kontoAnsichtFrist {
			t.Fatalf("fertig nach %v, vor der Frist %v: frage wartete nicht auf chain_accounts", d, kontoAnsichtFrist)
		}
	case <-time.After(kontoAnsichtFrist + 5*time.Second):
		freigeben()
		<-fertig
		t.Fatalf("frage wartete laenger als %v", kontoAnsichtFrist+5*time.Second)
	}
}

// kaltesKonto legt die Zeile eines Menschen mit NaechsteNonce nonce an, nicht
// im Speicher.
func kaltesKonto(t *testing.T, cs *ChainState, addr string, nonce int64) {
	t.Helper()
	cs.mu.Lock()
	err := cs.saveAccountToDB(&AccountState{Address: addr, IsHuman: true, Balance: NewDecimal(10), NaechsteNonce: nonce})
	cs.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	kaltMachen(t, cs, addr)
}

func shardWert(srv *EVMRPCServer, addr string) uint64 {
	s := srv.nonceShardFor(addr)
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.nonces[addr]
}

// nonceTestTx: ein Vertragsaufruf (mit Daten), also immer ueber den
// Compare-and-swap in evm_nonces, nie ueber den Weg ohne Umlauf.
func nonceTestTx(nonce uint64) *types.Transaction {
	an := common.HexToAddress(distTestAddr(0x58ff))
	return types.NewTx(&types.LegacyTx{Nonce: nonce, To: &an, Value: big.NewInt(1), Gas: 50000, GasPrice: big.NewInt(1), Data: []byte{1}})
}

// Die Kette ist die Untergrenze der Nonce (gespeicherteNonce): evm_nonces
// kann zurueckliegen, wenn ein Nachtrag verloren ging. Ist NaechsteNonce
// nicht zu lesen (chain_accounts gesperrt, die Abfrage scheitert nach 5 s),
// behaelt die Nonce-Shard keinen Wert aus evm_nonces allein, sonst bekaeme
// eine Wallet mit der richtigen Nonce "nonce too high", bis sich der Wert
// angleicht (Pruefung von #783, N1). Jeder Weg antwortet dann
// wiederholbar: die Reservierung je Transaktion, eth_getTransactionCount,
// der Lauf eines Buendels und die Reservierung, deren Compare-and-swap
// scheiterte (sie vergisst den Wert der Shard). Danach, mit lesbarer Zeile,
// gilt die Kette.
func TestNonceUntergrenze_KetteUnlesbar_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	srv := NewEVMRPCServer(&BlockDAG{state: cs}, cs)
	var konten [4]string
	shards := map[*nonceShard]bool{}
	for i := range konten {
		konten[i] = distTestAddr(0x5801 + i)
		// Nebenlaeufig nur in getrennten Shards, sonst warten sie nacheinander.
		if s := srv.nonceShardFor(konten[i]); shards[s] {
			t.Fatalf("%s teilt die Shard mit einem anderen Konto", konten[i])
		} else {
			shards[s] = true
		}
		kaltesKonto(t, cs, konten[i], 9)
		if _, err := cs.db.Exec(`INSERT INTO evm_nonces (address, nonce) VALUES ($1, 4)
			ON CONFLICT (address) DO UPDATE SET nonce = 4`, konten[i]); err != nil {
			t.Fatal(err)
		}
	}
	// Der Wert der Shard stimmt nicht mit evm_nonces: Der Compare-and-swap
	// scheitert, die Reservierung liest neu.
	falsch := srv.nonceShardFor(konten[3])
	falsch.mu.Lock()
	falsch.nonces[konten[3]] = 2
	falsch.mu.Unlock()
	param, _ := json.Marshal(konten[1])
	lauf := func() []*precomputedSendTx {
		return []*precomputedSendTx{{tx: nonceTestTx(9), sender: konten[2]}, {tx: nonceTestTx(10), sender: konten[2]}}
	}

	var fehlerA, fehlerB, fehlerD *RPCError
	var antwortB interface{}
	posten := lauf()
	kontenGesperrt(t, cs, func() {
		var wg sync.WaitGroup
		wg.Add(4)
		go func() { defer wg.Done(); fehlerA = srv.reserveNoncePerItem(nonceTestTx(9), konten[0]) }()
		go func() { defer wg.Done(); antwortB, fehlerB = srv.getTransactionCount([]json.RawMessage{param}) }()
		go func() { defer wg.Done(); srv.reserveOneSenderRun(konten[2], posten) }()
		go func() { defer wg.Done(); fehlerD = srv.reserveNoncePerItem(nonceTestTx(2), konten[3]) }()
		wg.Wait()
	})
	for name, f := range map[string]*RPCError{"Reservierung": fehlerA, "eth_getTransactionCount": fehlerB, "Compare-and-swap gescheitert": fehlerD} {
		if f == nil || f.Message != nonceUnbekannt {
			t.Errorf("%s bei unlesbarer Kette: %+v, erwartet %q", name, f, nonceUnbekannt)
		}
	}
	if antwortB != nil {
		t.Errorf("eth_getTransactionCount antwortet %v bei unlesbarer Kette", antwortB)
	}
	if posten[0].nonceReserved || posten[1].nonceReserved {
		t.Error("Lauf eines Buendels bei unlesbarer Kette reserviert")
	}
	for _, a := range konten {
		if w := shardWert(srv, a); w != 0 {
			t.Errorf("%s: die Shard behielt %d bei unlesbarer Kette", a, w)
		}
	}
	if t.Failed() {
		return
	}

	// Mit lesbarer Zeile gilt die Kette (9), nicht evm_nonces (4).
	if f := srv.reserveNoncePerItem(nonceTestTx(9), konten[0]); f != nil {
		t.Errorf("Reservierung mit lesbarer Kette: %v", f.Message)
	}
	if a, f := srv.getTransactionCount([]json.RawMessage{param}); f != nil || a != "0x9" {
		t.Errorf("eth_getTransactionCount mit lesbarer Kette: %v %+v, erwartet 0x9", a, f)
	}
	posten = lauf()
	srv.reserveOneSenderRun(konten[2], posten)
	if !posten[0].nonceReserved || !posten[1].nonceReserved {
		t.Error("Lauf eines Buendels mit lesbarer Kette nicht reserviert")
	}
	if f := srv.reserveNoncePerItem(nonceTestTx(9), konten[3]); f != nil {
		t.Errorf("Reservierung nach vergessenem Wert: %v", f.Message)
	}
	for a, w := range map[string]uint64{konten[0]: 10, konten[1]: 9, konten[2]: 11, konten[3]: 10} {
		if g := shardWert(srv, a); g != w {
			t.Errorf("%s: Shard %d, erwartet %d", a, g, w)
		}
		if imSpeicher(cs, a) {
			t.Errorf("%s: das Lesen hat das Konto in den Speicher gelegt", a)
		}
	}
}

// Ist das Konto der Wallet nicht zu lesen, bleibt ein alter Vor-EVM-Intent
// liegen (vorEVMIntentAufloesen: "Lesefehler lassen die Zeile liegen").
// Galt "unbekannt" als "kein Mensch", wurde die Zeile ohne Beleg im
// EVM-Spiegel als nie bestaetigt verworfen und mit Beleg dem Betreiber als
// Fall gemeldet (SetBootstrapDegraded), obwohl die Wallet Mensch ist
// (Pruefung von #783, N2). Mit lesbarer Zeile ist der Intent erledigt.
func TestVorEVMIntent_KontoUnlesbar_RealDB(t *testing.T) {
	cs := recoveryTestKnoten(t, "unused-recovery-konto-unlesbar-test.json")
	commitmentOf := int64(9)
	if vertragV8() {
		commitmentOf = v8SlotCommitmentOf
	}
	ohne, mit := distTestAddr(0x5901), distTestAddr(0x5902)
	for _, w := range []string{ohne, mit} {
		kaltesKonto(t, cs, w, 0)
	}
	vertragsPlatzSetzen(t, cs, mappingSlot(common.HexToAddress(mit).Bytes(), commitmentOf), common.HexToHash("0x0abc"))
	ids := map[string]int64{
		ohne: vorEVMIntentAnlegen(t, cs, ohne, "", vorEVMMindestAlterSek+60),
		mit:  vorEVMIntentAnlegen(t, cs, mit, "", vorEVMMindestAlterSek+60),
	}
	alt := time.Now().Unix() - vorEVMMindestAlterSek - 60
	cs.SetBootstrapDegraded("")

	ergebnis := map[string]vorEVMErgebnis{}
	var mu sync.Mutex
	kontenGesperrt(t, cs, func() {
		var wg sync.WaitGroup
		for w, id := range ids {
			wg.Add(1)
			go func() {
				defer wg.Done()
				e := cs.vorEVMIntentAufloesen(id, w, "", alt, time.Now().Unix())
				mu.Lock()
				ergebnis[w] = e
				mu.Unlock()
			}()
		}
		wg.Wait()
	})
	for w, id := range ids {
		if ergebnis[w] != vorEVMOffen {
			t.Errorf("%s bei unlesbarem Konto: %v, erwartet offen", w, ergebnis[w])
		}
		if zu, le := recoveryZeile(t, cs, id); zu || le != "" {
			t.Errorf("%s bei unlesbarem Konto: geschlossen=%v last_error=%q", w, zu, le)
		}
	}
	if r := cs.BootstrapDegradedReason(); r != "" {
		t.Errorf("Fehlalarm bei unlesbarem Konto: %q", r)
	}
	if t.Failed() {
		return
	}
	for w, id := range ids {
		if e := cs.vorEVMIntentAufloesen(id, w, "", alt, time.Now().Unix()); e != vorEVMErledigt {
			t.Errorf("%s mit lesbarem Konto: %v, erwartet erledigt", w, e)
		}
	}
}
