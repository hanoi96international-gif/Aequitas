package keeper

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"testing/iotest"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/lib/pq"

	"github.com/hanoi96international-gif/aequitas-chain/x/humanity/mpc"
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
			"dial tcp 10.0.0.5:5432: connect: connection refused":                                     internalErrorText,
			"commit failed, outcome unknown: pq: server closed":                                       internalUnknownText,
			"mpc: reading /srv/geheim/tripel: open /srv/geheim/tripel: no such file or directory":     internalErrorText,
			`mpc: allocator is unreachable: Post "http://10.0.0.5:8080/x": context deadline exceeded`: internalErrorText,
			"Transfer failed: transfer applied but not durable: write /data/wal/7: no space left":     internalUnknownText,
			"triples: open tripel/3.bin: no such file or directory":                                   internalErrorText,
			"insufficient balance": "insufficient balance",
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
	log = logVon(t, func() {
		stateErrorText("swap", "0xab", errors.New("pq: kaputt\n[API] erfunden "+strings.Repeat("x", 5000)))
	})
	if strings.Count(log, "\n") != 1 || !strings.Contains(log, `pq: kaputt\n[API] erfunden`) || len(log) > 1200 {
		t.Errorf("Log von stateErrorText (%d Zeichen): %.300s", len(log), log)
	}
}

// Eine gescheiterte Ueberweisung: Die Nonce ist verbraucht, "retry" waere falsch.
// Kann sie doch gebucht sein, steht das da; eine Ablehnung bleibt, wie sie ist.
func TestFailedTransferText(t *testing.T) {
	for _, f := range []struct {
		err  error
		soll string
	}{
		{errors.New("insufficient balance"), "Transfer failed: insufficient balance"},
		{fmt.Errorf("outbox: %w", &pq.Error{Message: "geheim"}), internalNonceUsedText},
		{&os.LinkError{Op: "rename", Old: "geheim", New: "geheim2", Err: os.ErrInvalid}, internalNonceUsedText},
		{os.NewSyscallError("fsync", os.ErrInvalid), internalNonceUsedText},
		{fmt.Errorf("commit failed, outcome unknown (not rolled back): %w", &pq.Error{Message: "geheim"}), internalUnknownText},
		{fmt.Errorf("transfer applied but not durable: %w", &fs.PathError{Op: "write", Path: "/geheim", Err: syscall.ENOSPC}), internalUnknownText},
		{errors.New("commit failed, outcome unknown (not rolled back): geheim"), internalUnknownText}, // auch ohne bekannten Typ
		{errFruehereUeberweisungenOffen, errFruehereUeberweisungenOffen.Error() + nonceUsedNote},
		{fmt.Errorf("%w: gleich", ErrAnnahmePausiert), ErrAnnahmePausiert.Error() + ": gleich" + nonceUsedNote},
		{ErrNichtLeiter, ErrNichtLeiter.Error() + nonceUsedNote},
	} {
		if got, offen := failedTransferText("0xab", f.err); got != f.soll || offen != (f.soll == internalUnknownText) {
			t.Errorf("%v: %q, offen %v", f.err, got, offen)
		}
	}
	if strings.Contains(internalNonceUsedText, "retry") || publicErrorText(internalNonceUsedText) != internalNonceUsedText {
		t.Error("der Text raet zum Wiederholen oder kommt nicht durch den Filter")
	}
}

// Bricht die Antwort eines anderen Dienstes ab, steht der Grund nicht im Text:
// Er nennt die Adresse, zu der ein Name im Netz des Knotens aufloest.
func TestAntwortReisstAb_OhneGrund(t *testing.T) {
	grund := errors.New("read tcp 10.0.0.9:5->10.0.0.5:443: connection reset")
	for soll, lesen := range map[string]func(int, io.Reader) (string, string, error){
		"the coordinator's answer broke off":      besitznachweisAusAntwort,
		"the matching service's answer broke off": bezeugungsnachweisAusAntwort,
	} {
		if _, _, err := lesen(http.StatusOK, iotest.ErrReader(grund)); err == nil || err.Error() != soll {
			t.Errorf("%q statt %q", err, soll)
		}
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
		// Ohne eigenen Block nimmt der Knoten nach 30 s nichts mehr an; im vollen
		// Lauf ist der Prozess hier schon aelter (admission_control_test.go prueft das).
		noteBlockProduced()
		srv := NewEVMRPCServer(&BlockDAG{state: cs}, cs)
		k := neuerTestSchluessel(t)
		konto(t, k.addr)
		sql(t, sperren)
		token := append(common.FromHex("a9059cbb"), append(common.LeftPadBytes(common.FromHex(testRecipientHex), 32),
			common.LeftPadBytes(big.NewInt(1e18).Bytes(), 32)...)...)
		senden := func(nonce uint64, daten []byte) string {
			an, wert, gas := addrFromHexForTest(t, testRecipientHex), big.NewInt(1e18), uint64(21000)
			if daten != nil {
				an, wert, gas = common.HexToAddress(V7_CONTRACT_ADDR), big.NewInt(0), 100000
			}
			tx, err := types.SignTx(types.NewTransaction(nonce, an, wert, gas, big.NewInt(0), daten),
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
		for nonce, daten := range [][]byte{nil, token} { // gewoehnlich und ueber den Vertrag
			if antwort := senden(uint64(nonce), daten); !strings.Contains(antwort, `"message":"`+internalNonceUsedText+`"`) {
				t.Errorf("Antwort: %s", antwort)
			}
		}
		sql(t, freigeben)
		// Wie auf Ethereum: Die gescheiterten Ueberweisungen haben ihre Nonce verbraucht.
		if antwort := senden(1, token); !strings.Contains(antwort, "nonce too low") {
			t.Errorf("dieselbe noch einmal: %s", antwort)
		}
		if antwort := senden(2, nil); !strings.Contains(antwort, `"result":"0x`) {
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

	// Die EVM-Transaktion ist durch, das Buchen danach scheitert: Die Antwort
	// nennt den Hash und raet nicht zum Wiederholen. (Der Vertrag hier nimmt
	// alles an, geprueft wird nur, was danach kommt.)
	t.Run("Registrierung nach der EVM", func(t *testing.T) {
		if err := cs.SaveContract(strings.ToLower(V7_CONTRACT_ADDR), []byte{0x00}, "test"); err != nil {
			t.Fatal(err)
		}
		defer sql(t, `DELETE FROM evm_contracts`)
		relayer := neuerTestSchluessel(t)
		t.Setenv("RELAYER_PRIVATE_KEY", hex.EncodeToString(crypto.FromECDSA(relayer.key)))
		t.Setenv("REQUIRE_PROVE_PROVENANCE", "false") // das Tor davor, hier nicht gemeint
		srv := NewEVMRPCServer(&BlockDAG{state: cs}, cs)
		srv.evm.SetCode(common.HexToAddress(V7_CONTRACT_ADDR), []byte{0x00})
		b := &APIServer{state: cs, blockchain: a.blockchain, evmRPC: srv}
		registrieren := func(nullifier int64) (string, string) {
			k := neuerTestSchluessel(t)
			sig := v8Unterschrift(t, k.key, v8RegisterDigest(chainIDFuer(jetzt), common.HexToAddress(V7_CONTRACT_ADDR), v8NetzSalt(),
				common.HexToAddress(k.addr), big.NewInt(11), big.NewInt(nullifier), big.NewInt(0), big.NewInt(jetzt+600)))
			n := strconv.FormatInt(nullifier, 10)
			body, _ := json.Marshal(map[string]interface{}{"wallet": k.addr, "pA": []string{"1", "2"}, "pB": [][]string{{"1", "2"}, {"3", "4"}}, "pC": []string{"1", "2"},
				"pubSignals": []string{"11", n}, "signature": hexutil.Encode(sig), "deadline": jetzt + 600, "circuitVersion": 3, "zkNullifier": n})
			ipBurst.Delete("register:192.0.2.1")
			noteBlockProduced()
			rec := httptest.NewRecorder()
			b.handleRegister(rec, httptest.NewRequest("POST", "/api/register", strings.NewReader(string(body))))
			var r RegisterResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &r); err != nil || r.Success {
				t.Fatalf("%v: %s", err, rec.Body.String())
			}
			return strings.ToLower(k.addr), r.Message
		}
		pruefen := func(text, zusatz string) string {
			t.Helper()
			m := regexp.MustCompile(`^registration succeeded on-chain \(tx (0x[0-9a-f]{64})\) `).FindStringSubmatch(text)
			if m == nil || !strings.Contains(text, "do not register again") || !strings.Contains(text, zusatz) ||
				strings.Contains(text, "retry shortly") || strings.Contains(text, "geheim") || strings.Contains(text, "pq:") {
				t.Fatalf("Antwort: %s", text)
			}
			return m[1]
		}
		sql(t, `DELETE FROM registration_recovery`)
		defer sql(t, `DELETE FROM registration_recovery`)
		sql(t, sperren)
		defer sql(t, freigeben)
		wallet, text := registrieren(1122334455)
		hash := pruefen(text, "recovery is queued")
		var vorgemerkt string
		if err := cs.db.QueryRow(`SELECT evm_tx_hash FROM registration_recovery WHERE wallet = $1`, wallet).Scan(&vorgemerkt); err != nil || vorgemerkt != hash {
			t.Errorf("vorgemerkt %q, genannt %q, %v", vorgemerkt, hash, err)
		}
		// Auch das Vormerken scheitert: Der Hash steht dann nur in der Antwort.
		sql(t, `DELETE FROM registration_recovery`)
		sql(t, `ALTER TABLE registration_recovery ADD CONSTRAINT geheim_recovery CHECK (evm_tx_hash = '')`)
		defer sql(t, `ALTER TABLE registration_recovery DROP CONSTRAINT geheim_recovery`)
		_, text = registrieren(5544332211)
		pruefen(text, "contact the operator with this transaction hash")
	})
}

// Fehlen die Tripel oder bricht der Vergleich ab, steht der Grund nur im Log:
// Er nennt eine Datei dieses Knotens oder die Adresse der anderen Partei.
func TestMPCCheck_OhneInterna_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	t.Setenv("MPC_CLIENT_TOKEN", "tok")
	key, _ := crypto.GenerateKey()
	mb, err := mpc.NewMailbox(2, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	addrs := []common.Address{crypto.PubkeyToAddress(key.PublicKey), {1}}
	a := &APIServer{state: cs, blockchain: &BlockDAG{state: cs}, mpc: &mpcNode{mailbox: mb, index: 0, insecure: true,
		peers: []string{"http://127.0.0.1:1/ich", "http://127.0.0.1:1/geheim"}, auth: &validatorAuthenticator{index: 0, priv: key, addrs: addrs}}}
	row := mpc.PartyTemplate{1, 2}
	if err := cs.SaveMPCShare("geheim-1", "static", 0, row); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.DeleteMPCShare("geheim-1") })
	pruefen := func(session string) string {
		body, _ := json.Marshal(mpcSubmission{Session: session, Row: hex.EncodeToString(encodeRow(row)), Keys: []uint32{1}, Threshold: 1})
		ctx, ende := context.WithTimeout(context.Background(), 30*time.Second)
		defer ende()
		req := httptest.NewRequest("POST", "/", strings.NewReader(string(body))).WithContext(ctx)
		req.Header.Set("Authorization", "Bearer tok")
		rec := httptest.NewRecorder()
		a.handleMPCCheck(rec, req)
		if rec.Code != http.StatusServiceUnavailable {
			t.Errorf("Status %d", rec.Code)
		}
		return strings.TrimSpace(rec.Body.String())
	}
	t.Setenv("MPC_TRIPLE_FILE", filepath.Join(t.TempDir(), "geheim"))
	if antwort := pruefen("s1"); antwort != `{"error":"no multiplication triples for this comparison"}` {
		t.Errorf("Tripel fehlen: %s", antwort)
	}
	ts, err := mpc.GenerateTriples(64, 2)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(os.Getenv("MPC_TRIPLE_FILE"), mpc.EncodeTriples(ts[0]), 0o600); err != nil {
		t.Fatal(err)
	}
	if antwort := pruefen("s2"); antwort != `{"error":"the duplicate check could not complete, please try again"}` {
		t.Errorf("Partei antwortet nicht: %s", antwort)
	}
}

func TestMPCRefuse_GrundNurImLog(t *testing.T) {
	rec := httptest.NewRecorder()
	log := logVon(t, func() {
		mpcRefuse(rec, http.StatusServiceUnavailable, "fester Text", errors.New("open /geheim\n[MPC] erfunden "+strings.Repeat("x", 5000)))
	})
	if rec.Code != http.StatusServiceUnavailable || strings.TrimSpace(rec.Body.String()) != `{"error":"fester Text"}` {
		t.Errorf("Antwort %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.HasPrefix(log, `[MPC] fester Text: "open /geheim\n[MPC] erfunden x`) || strings.Count(log, "\n") != 1 || len(log) > 1200 {
		t.Errorf("Log (%d Zeichen): %.200s", len(log), log)
	}
}

// Wer an den gemeinsamen Ausgaengen vorbei einen Fehlertext schreibt, umgeht den
// Filter. Gesucht wird in jeder Funktion mit einem http.ResponseWriter nach
// err.Error() und nach einem Fehler als Argument von fmt, auch ueber den Umweg
// einer Variablen, einer Map oder einer Hilfsfunktion, die ihn als string
// oder in einer Map zurueckgibt. Erlaubt sind nur die Stellen, deren Text der Knoten
// selbst schreibt: aus der Pruefung der Anfrage (Form, Unterschrift, Pause der
// Annahme) oder schon ohne Grund (nichtErreichbar), und registerOnV7: Es vergleicht
// den Text nur und gibt den Fehler als error zurueck.
func TestFehlertext_KeinWegVorbei(t *testing.T) {
	erlaubt := map[string]int{"register.go": 2, "swap.go": 10, "validator_selfservice.go": 1, "../mpc/httptransport.go": 2}
	gefiltert := regexp.MustCompile(`^(jsonError|mpcJSONError|mpcRefuse|writeError|errorResponse|publicErrorText|stateErrorText|jsonStateError|fmt\.Print(f|ln)|log\.\w+|Log\.\w+|errors\.(Is|As)|strings\.(Contains|HasPrefix))$`)
	fehler := regexp.MustCompile(`^(e|err|err[A-Z0-9]\w*|\w+Err|\w*[fF]ehler|grund|cause)$`)
	eigene := regexp.MustCompile(`(?:jsonError\(w, |mpcJSONError\(w, [\w.]+, |Message: |writeError\(w, -?\d+, )"((?:[^"\\]|\\.)*)"`)
	dateien, _ := filepath.Glob("*.go")
	andere, _ := filepath.Glob("../mpc/*.go")
	if len(dateien) < 100 || len(andere) < 5 {
		t.Fatalf("%d und %d Dateien", len(dateien), len(andere))
	}
	gezaehlt := 0
	inhalt, helfer := map[string][]byte{}, map[string]bool{}
	for _, name := range append(dateien, andere...) {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		roh, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		inhalt[name] = roh
	}
	// Bis keine neue Hilfsfunktion dazukommt: Eine kann eine andere rufen.
	for vorher := -1; vorher != len(helfer); {
		vorher = len(helfer)
		for name, roh := range inhalt {
			fehlertexteAmFilterVorbei(t, name, roh, gefiltert, fehler, helfer)
		}
	}
	for name, roh := range inhalt {
		if n := fehlertexteAmFilterVorbei(t, name, roh, gefiltert, fehler, helfer); n != erlaubt[name] {
			t.Errorf("%s: %d Antworten mit einem Fehlertext am Filter vorbei, erlaubt %d -- jsonError, mpcJSONError oder stateErrorText benutzen", name, n, erlaubt[name])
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
	// Gegenprobe: die Umwege, die eine Suche in der Zeile von Encode( uebersaehe.
	const umwege = `package x
func a(w http.ResponseWriter) { text := err.Error(); json.NewEncoder(w).Encode(text) }
func b(w http.ResponseWriter) { m := map[string]string{}; m["error"] = err.Error() }
func c(w http.ResponseWriter) { fmt.Fprintf(w, "%v", err) }
var d = func(w http.ResponseWriter) { m := fmt.Sprintf("x: %v", dbErr); w.Write([]byte(m)) }
func gut(w http.ResponseWriter) { jsonError(w, "x: "+err.Error(), 500); fmt.Printf("%v", err) }
func hilfe() (int, string) { return 1, err.Error() }
func hilfe2() string { _, s := hilfe(); return s }
func e(w http.ResponseWriter) { json.NewEncoder(w).Encode(hilfe2()) }
func gut2(w http.ResponseWriter) { jsonError(w, hilfe2(), 500) }
func keineHilfe() (string, error) { return "", fmt.Errorf("x: %w", err) }
func gut3(w http.ResponseWriter) { s, _ := keineHilfe(); w.Write([]byte(s)) }
func (a A) karte() map[string]any { return map[string]any{"x": err.Error()} }
func f(w http.ResponseWriter) { holen(w, a.karte) }`
	probe := map[string]bool{}
	for i := 0; i < 2; i++ {
		fehlertexteAmFilterVorbei(t, "umwege.go", []byte(umwege), gefiltert, fehler, probe)
	}
	if n := fehlertexteAmFilterVorbei(t, "umwege.go", []byte(umwege), gefiltert, fehler, probe); n != 6 || len(probe) != 3 {
		t.Errorf("Gegenprobe: %d Umwege gefunden, erwartet 6; Hilfsfunktionen %v", n, probe)
	}
}

// Zaehlt die Fehlertexte, die in einer Funktion mit http.ResponseWriter am Filter
// vorbeigehen. Eine Funktion ohne ihn, die einen Fehlertext enthaelt und string oder
// eine Map zurueckgibt, kommt in helfer; ihr Aufruf zaehlt dann wie err.Error().
func fehlertexteAmFilterVorbei(t *testing.T, name string, roh []byte, gefiltert, fehler *regexp.Regexp, helfer map[string]bool) (n int) {
	t.Helper()
	datei, err := parser.ParseFile(token.NewFileSet(), name, roh, 0)
	if err != nil {
		t.Fatal(err)
	}
	gerufen := func(c *ast.CallExpr) string {
		switch f := c.Fun.(type) {
		case *ast.Ident:
			return f.Name
		case *ast.SelectorExpr:
			if x, ok := f.X.(*ast.Ident); ok {
				return x.Name + "." + f.Sel.Name
			}
			return "." + f.Sel.Name
		}
		return ""
	}
	var pfad []ast.Node
	ast.Inspect(datei, func(k ast.Node) bool {
		if k == nil {
			pfad = pfad[:len(pfad)-1]
			return true
		}
		pfad = append(pfad, k)
		c, ok := k.(*ast.CallExpr)
		if !ok {
			return true
		}
		// Auch als Wert uebergeben: holen(..., a.healthBauen).
		treffer := slices.ContainsFunc(c.Args, func(arg ast.Expr) bool {
			x, ok := arg.(*ast.SelectorExpr)
			return ok && helfer[x.Sel.Name]
		})
		if f, ok := c.Fun.(*ast.SelectorExpr); ok && f.Sel.Name == "Error" && len(c.Args) == 0 {
			treffer = true
		} else if g := gerufen(c); helfer[g[strings.LastIndex(g, ".")+1:]] {
			treffer = true
		} else if strings.HasPrefix(g, "fmt.") {
			for _, arg := range c.Args {
				if id, ok := arg.(*ast.Ident); ok && fehler.MatchString(id.Name) {
					treffer = true
				}
			}
		}
		if !treffer {
			return true
		}
		inAntwort, gibtText := false, ""
		for i := len(pfad) - 1; i >= 0; i-- {
			var typ *ast.FuncType
			switch x := pfad[i].(type) {
			case *ast.CallExpr:
				if gefiltert.MatchString(gerufen(x)) {
					return true
				}
			case *ast.FuncDecl:
				typ = x.Type
				if typ.Results != nil && gerufen(c) != "fmt.Errorf" {
					for _, r := range typ.Results.List {
						_, karte := r.Type.(*ast.MapType)
						if id, ok := r.Type.(*ast.Ident); karte || ok && id.Name == "string" {
							gibtText = x.Name.Name
						}
					}
				}
			case *ast.FuncLit:
				typ = x.Type
			}
			if typ == nil || typ.Params == nil {
				continue
			}
			for _, p := range typ.Params.List {
				if s, ok := p.Type.(*ast.SelectorExpr); ok && s.Sel.Name == "ResponseWriter" {
					inAntwort = true
				}
			}
		}
		if inAntwort {
			n++
		} else if gibtText != "" && gibtText != "String" && gibtText != "Error" { // sonst zaehlte jedes x.String()
			helfer[gibtText] = true
		}
		return true
	})
	return n
}
