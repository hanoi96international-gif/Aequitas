package keeper

import (
	"encoding/hex"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
)

// Nr. 145, Schritt 2: Durch die gemeinsamen Ausgaenge geht kein Text des
// Treibers, auch wenn ein Handler err.Error() weiterreicht.
func TestPublicErrorText_GemeinsameAusgaenge(t *testing.T) {
	const treiber = `transfer failed: pq: new row for relation "pending_txs" violates check constraint "geheim"`
	ausgaenge := map[string]func(http.ResponseWriter, string){
		"jsonError":     func(w http.ResponseWriter, m string) { jsonError(w, m, http.StatusConflict) },
		"mpcJSONError":  func(w http.ResponseWriter, m string) { mpcJSONError(w, http.StatusConflict, m) },
		"errorResponse": func(w http.ResponseWriter, m string) { json.NewEncoder(w).Encode(errorResponse(7, -32603, m)) },
		"writeError":    func(w http.ResponseWriter, m string) { writeError(w, -32603, m, 7) },
	}
	for name, aus := range ausgaenge {
		text := func(m string) string {
			rec := httptest.NewRecorder()
			aus(rec, m)
			var ohne struct {
				Error json.RawMessage `json:"error"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &ohne); err != nil {
				t.Fatalf("%s: %v: %s", name, err, rec.Body.String())
			}
			if strings.HasSuffix(name, "JSONError") || name == "jsonError" {
				if rec.Code != http.StatusConflict {
					t.Errorf("%s: Status %d", name, rec.Code)
				}
				var s string
				json.Unmarshal(ohne.Error, &s)
				return s
			}
			var o struct {
				Code    int    `json:"code"`
				Message string `json:"message"`
			}
			json.Unmarshal(ohne.Error, &o)
			if o.Code != -32603 {
				t.Errorf("%s: Code %d", name, o.Code)
			}
			return o.Message
		}
		for eingabe, soll := range map[string]string{
			treiber: internalErrorText,
			"dial tcp 10.0.0.5:5432: connect: connection refused":        internalErrorText,
			"commit failed, outcome unknown: pq: server closed":          internalUnknownText,
			"insufficient balance":                                       "insufficient balance",
			"bescheinigung: only entries starting with v3:, v3k: or pq:": "bescheinigung: only entries starting with v3:, v3k: or pq:",
			"bescheinigung: malformed or too many pq entries":            "bescheinigung: malformed or too many pq entries",
		} {
			if got := text(eingabe); got != soll {
				t.Errorf("%s: %q wurde zu %q", name, eingabe, got)
			}
		}
	}
}

// Der Grund steht im Log, in einer Zeile und gekuerzt: Ein Teil des Textes kann
// vom Aufrufer kommen.
func TestPublicErrorText_Log(t *testing.T) {
	log := logVon(t, func() {
		publicErrorText("pq: kaputt\n[API] erfunden " + strings.Repeat("x", 5000))
		publicErrorText("insufficient balance")
	})
	if strings.Count(log, "\n") != 1 || !strings.Contains(log, `pq: kaputt\n[API] erfunden`) || len(log) > 700 {
		t.Errorf("Log (%d Zeichen): %.300s", len(log), log)
	}
}

// Echte Wege: JSON-RPC, das Lebenszeichen des Vormunds, die Korrektur des Pools
// und die Registrierung. Die letzten beiden schreiben ihre Antwort selbst.
func TestFehlertext_AndereWege_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	cs.stopEVMMirrorFlushWorkerForTest()
	a := &APIServer{state: cs, blockchain: nachspielDAG(cs)}
	sperren := `ALTER TABLE pending_txs ADD CONSTRAINT geheim_pending_txs CHECK (false) NOT VALID`
	freigeben := `ALTER TABLE pending_txs DROP CONSTRAINT IF EXISTS geheim_pending_txs`
	sql := func(t *testing.T, befehl string) {
		t.Helper()
		if _, err := cs.db.Exec(befehl); err != nil {
			t.Fatal(err)
		}
	}
	konto := func(t *testing.T, adresse string) {
		t.Helper()
		cs.mu.Lock()
		defer cs.mu.Unlock()
		acc := &AccountState{Address: adresse, IsHuman: true, Balance: NewDecimal(100), LastActivityAt: 1}
		if err := cs.saveAccountToDB(acc); err != nil {
			t.Fatal(err)
		}
		cs.accounts.Set(adresse, acc)
	}
	ohneInterna := func(t *testing.T, antwort string) {
		t.Helper()
		if !strings.Contains(antwort, internalErrorText) || strings.Contains(antwort, "geheim") || strings.Contains(antwort, "pending_txs") || strings.Contains(antwort, "pq:") {
			t.Errorf("Antwort: %s", antwort)
		}
	}
	sql(t, freigeben)
	t.Cleanup(func() { cs.db.Exec(freigeben) })
	jetzt := time.Now().Unix()

	t.Run("JSON-RPC", func(t *testing.T) {
		srv := NewEVMRPCServer(&BlockDAG{state: cs}, cs)
		k := neuerTestSchluessel(t)
		konto(t, k.addr)
		sql(t, sperren)
		senden := func(nonce uint64) string {
			tx, err := types.SignTx(types.NewTransaction(nonce, addrFromHexForTest(t, testRecipientHex), big.NewInt(1e18), 21000, big.NewInt(0), nil),
				types.NewEIP155Signer(chainIDFuer(jetzt)), k.key)
			if err != nil {
				t.Fatal(err)
			}
			roh, err := tx.MarshalBinary()
			if err != nil {
				t.Fatal(err)
			}
			rec := httptest.NewRecorder()
			srv.handleRPC(rec, httptest.NewRequest("POST", "/rpc", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"eth_sendRawTransaction","params":["`+hexutil.Encode(roh)+`"]}`)))
			return rec.Body.String()
		}
		ohneInterna(t, senden(0))
		sql(t, freigeben)
		// Wie auf Ethereum: Die gescheiterte Ueberweisung hat ihre Nonce verbraucht.
		if antwort := senden(1); !strings.Contains(antwort, `"result":"0x`) {
			t.Errorf("nach dem Fehler: %s", antwort)
		}
	})

	t.Run("Lebenszeichen", func(t *testing.T) {
		wardKey, _ := crypto.GenerateKey()
		vormundKey, _ := crypto.GenerateKey()
		ward, vormund := adrVon(wardKey), adrVon(vormundKey)
		konto(t, ward)
		konto(t, vormund)
		if err := cs.VormundSetzen(ward, vormund, &Auftragsnachweis{Sig: personalSign(t, wardKey, vormundSetzenNachricht(vormund, jetzt)), Zeit: jetzt}); err != nil {
			t.Fatal(err)
		}
		bestaetigen := func() (int, string) {
			registerRateLimit.Delete("confirm-alive:192.0.2.1")
			body, _ := json.Marshal(map[string]interface{}{"wallet": ward, "guardian": vormund, "ts": jetzt,
				"signature": personalSign(t, vormundKey, lebenszeichenNachricht(ward, jetzt))})
			rec := httptest.NewRecorder()
			a.handleConfirmAlive(rec, httptest.NewRequest("POST", "/", strings.NewReader(string(body))))
			return rec.Code, rec.Body.String()
		}
		sql(t, sperren)
		code, antwort := bestaetigen()
		ohneInterna(t, antwort)
		if code != http.StatusInternalServerError {
			t.Errorf("Status %d", code)
		}
		sql(t, freigeben)
		if code, antwort := bestaetigen(); code != http.StatusOK {
			t.Errorf("nach dem Fehler: %d %s", code, antwort)
		}
	})

	t.Run("Korrektur des Pools", func(t *testing.T) {
		t.Setenv("ALLOW_POOL_CORRECTION", "true")
		cs.mu.Lock()
		cs.pool = &PoolState{ReserveAEQ: NewDecimal(1000), ReserveTUSD: NewDecimal(1000), TotalLPShares: NewDecimal(1000)}
		err := cs.savePoolToDB()
		cs.mu.Unlock()
		if err != nil {
			t.Fatal(err)
		}
		sql(t, sperren)
		req := httptest.NewRequest("POST", "/", strings.NewReader(`{"burn_aeq":1,"burn_tusd":1,"confirm":"reserve-korrigieren"}`))
		req.RemoteAddr = "127.0.0.1:4000"
		rec := httptest.NewRecorder()
		a.handlePoolCorrection(rec, req)
		sql(t, freigeben)
		ohneInterna(t, rec.Body.String())
	})

	t.Run("Registrierung", func(t *testing.T) {
		k, relayer := neuerTestSchluessel(t), neuerTestSchluessel(t)
		t.Setenv("RELAYER_PRIVATE_KEY", hex.EncodeToString(crypto.FromECDSA(relayer.key)))
		t.Setenv("REQUIRE_PROVE_PROVENANCE", "false") // das Tor davor, hier nicht gemeint
		srv := NewEVMRPCServer(&BlockDAG{state: cs}, cs)
		srv.evm = &EVMEngine{}
		b := &APIServer{state: cs, blockchain: a.blockchain, evmRPC: srv}
		commitment, nullifier, frist := big.NewInt(11), big.NewInt(987654321), jetzt+600
		sig := v8Unterschrift(t, k.key, v8RegisterDigest(chainIDFuer(jetzt), common.HexToAddress(V7_CONTRACT_ADDR), v8NetzSalt(),
			common.HexToAddress(k.addr), commitment, nullifier, big.NewInt(0), big.NewInt(frist)))
		body, _ := json.Marshal(map[string]interface{}{"wallet": k.addr, "pA": []string{"1", "2"}, "pB": [][]string{{"1", "2"}, {"3", "4"}}, "pC": []string{"1", "2"},
			"pubSignals": []string{"11", "987654321"}, "signature": hexutil.Encode(sig), "deadline": frist, "circuitVersion": 3, "zkNullifier": "987654321"})
		sql(t, `ALTER TABLE nullifiers RENAME TO geheim_nullifiers`)
		defer sql(t, `ALTER TABLE geheim_nullifiers RENAME TO nullifiers`)
		req := httptest.NewRequest("POST", "/api/register", strings.NewReader(string(body)))
		ipBurst.Delete("register:192.0.2.1")
		rec := httptest.NewRecorder()
		b.handleRegister(rec, req)
		ohneInterna(t, rec.Body.String())
	})
}

// Welcher Knoten nicht antwortet, darf der Aufrufer wissen, nicht warum.
func TestReicheEintragungWeiter_OhneGrund(t *testing.T) {
	const p = "https://127.0.0.1:1"
	GlobalPeerRegistry.mu.Lock()
	GlobalPeerRegistry.peers[p] = time.Now()
	GlobalPeerRegistry.mu.Unlock()
	t.Cleanup(func() {
		GlobalPeerRegistry.mu.Lock()
		delete(GlobalPeerRegistry.peers, p)
		GlobalPeerRegistry.mu.Unlock()
	})
	for _, e := range (&APIServer{}).reicheEintragungWeiter([]byte(`{}`)) {
		if e["node"] == p {
			if e["error"] != "node not reachable at "+p {
				t.Errorf("error: %v", e["error"])
			}
			return
		}
	}
	t.Error("der Knoten fehlt in der Antwort")
}

// Wer an den gemeinsamen Ausgaengen vorbei err.Error() schreibt, umgeht den
// Filter. Erlaubt sind nur die Stellen, deren Fehler aus der Pruefung der
// Anfrage kommen (Form, Unterschrift, Pause der Annahme).
func TestFehlertext_KeinWegVorbei(t *testing.T) {
	erlaubt := map[string]int{"register.go": 1, "swap.go": 10}
	gezaehlt := 0
	direkt := regexp.MustCompile(`(Encode\(|http\.Error\().*\.Error\(\)`)
	eigene := regexp.MustCompile(`(?:jsonError\(w, |mpcJSONError\(w, [\w.]+, |Message: |writeError\(w, -?\d+, )"((?:[^"\\]|\\.)*)"`)
	dateien, err := filepath.Glob("*.go")
	if err != nil || len(dateien) < 100 {
		t.Fatalf("%d Dateien, %v", len(dateien), err)
	}
	for _, name := range dateien {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		roh, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if n := len(direkt.FindAll(roh, -1)); n != erlaubt[name] {
			t.Errorf("%s: %d Antworten mit err.Error() am Filter vorbei, erlaubt %d -- jsonError, mpcJSONError oder stateErrorText benutzen", name, n, erlaubt[name])
		}
		// Eine eigene Meldung, die wie der Treiber anfaengt, kaeme nie an.
		for _, m := range eigene.FindAllSubmatch(roh, -1) {
			text := string(m[1])
			if publicErrorText(text) != text {
				t.Errorf("%s: %q geht nicht durch den Filter", name, text)
			}
			gezaehlt++
		}
	}
	if gezaehlt < 300 {
		t.Errorf("nur %d eigene Meldungen gefunden", gezaehlt)
	}
}
