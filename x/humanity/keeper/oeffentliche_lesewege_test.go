package keeper

import (
	"context"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"errors"
	"math"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
)

// Oeffentliche Lesewege (eth_call, /api/nonce, Briefkasten, Vorpruefung einer
// Bindung): Fuer ein kaltes oder unbekanntes Konto nehmen sie nie die
// Schreibsperre, setzen nichts in den Speicher ein, warten hoechstens
// kontoAnsichtFrist auf die Datenbank und geben ein nicht lesbares Konto
// nicht als leeres aus.

// nonceFragen ruft /api/nonce: Status und genannte Nonce.
func nonceFragen(cs *ChainState, wallet string) (int, int64) {
	rec := httptest.NewRecorder()
	(&APIServer{state: cs}).handleNonce(rec, httptest.NewRequest(http.MethodGet, "/api/nonce?wallet="+wallet, nil))
	var antwort struct{ Nonce int64 }
	if rec.Code == http.StatusOK && json.Unmarshal(rec.Body.Bytes(), &antwort) != nil {
		return -1, 0
	}
	return rec.Code, antwort.Nonce
}

// nebenLeser fuehrt frage aus, waehrend ein anderer cs.mu als Leser haelt:
// Ein Weg mit der Schreibsperre kaeme erst danach weiter.
func nebenLeser(t *testing.T, cs *ChainState, was string, frage func()) {
	t.Helper()
	fertig := make(chan struct{})
	cs.mu.RLock()
	go func() {
		defer close(fertig)
		frage()
	}()
	select {
	case <-fertig:
		cs.mu.RUnlock()
	case <-time.After(10 * time.Second):
		cs.mu.RUnlock()
		<-fertig
		t.Fatalf("%s wartet auf die Schreibsperre", was)
	}
}

func TestOeffentlicheLesewege_OhneSchreibsperre_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	warm, kalt, ohne := distTestAddr(0x61cd), distTestAddr(0x61ab), distTestAddr(0x6103)
	seedNichtMensch(t, cs, warm, 70)
	cs.mu.Lock()
	err := cs.saveAccountToDB(&AccountState{Address: kalt, Balance: NewDecimal(123.45), NaechsteAuftragsNonce: 7})
	cs.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	kaltMachen(t, cs, kalt)
	// Fuer ein Konto im Speicher gilt dessen Stand, nicht die Zeile.
	standImSpeicher(t, cs, warm, 71)
	gross := func(a string) string { return "0x" + strings.ToUpper(a[2:]) }

	nebenLeser(t, cs, "ein Vertragsaufruf", func() {
		got, err := cs.GetAccountsForAddresses(t.Context(), []string{gross(warm), warm, gross(kalt), ohne, gross(kalt)})
		if err != nil || len(got) != 2 {
			t.Errorf("%d Konten (%v), erwartet das warme und das kalte", len(got), err)
			return
		}
		for _, acc := range got {
			if will := map[string]float64{warm: 71, kalt: 123.45}[acc.Address]; acc.Balance != NewDecimal(will) {
				t.Errorf("%s: %v AEQ, erwartet %v", acc.Address, acc.Balance.Float(), will)
			}
		}
	})
	nebenLeser(t, cs, "/api/nonce", func() {
		for _, f := range []struct {
			wallet string
			status int
			nonce  int64
		}{
			{kalt, http.StatusOK, 7}, {gross(kalt), http.StatusOK, 7}, {ohne, http.StatusOK, 0},
			{"", http.StatusBadRequest, 0}, {kalt + "0", http.StatusBadRequest, 0}, {"0x" + strings.Repeat("z", 40), http.StatusBadRequest, 0},
		} {
			if status, nonce := nonceFragen(cs, f.wallet); status != f.status || nonce != f.nonce {
				t.Errorf("/api/nonce %q: %d, Nonce %d; erwartet %d, %d", f.wallet, status, nonce, f.status, f.nonce)
			}
		}
	})
	if imSpeicher(cs, kalt) || imSpeicher(cs, ohne) {
		t.Fatal("ein Leseweg hat ein Konto in cs.accounts eingesetzt")
	}
}

// Haengt die Datenbank, enden alle Wege nach der Frist, und keiner nennt einen
// falschen Stand: kein leeres Konto, keine Nonce 0, kein Brief, kein Urteil
// ueber den Betreiber (das faellt dann unter der Sperre).
func TestOeffentlicheLesewege_FristUndFehler_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	kalt := distTestAddr(0x6111)
	kaltesKonto(t, cs, kalt, 0)
	warm := distTestAddr(0x6113)
	addHuman(cs, warm, 0)
	evm, err := NewEVMEngine(cs)
	if err != nil {
		t.Fatal(err)
	}
	von := bkNeu(t)
	inhalt := bkInhalt(8, 1)
	sig := bkAblegenSig(t, von, kalt, inhalt, bkJetzt)

	weiter := distTestAddr(0x6115)
	cs.accounts.Set(weiter, &AccountState{Address: weiter, NaechsteAuftragsNonce: 5})
	fragen := func(wallet string, nonce int64) {
		if err := cs.ConsumeSwapNonce(wallet, nonce); err == nil {
			t.Errorf("Nonce %d verbraucht, ohne dass swap_nonces erreichbar war", nonce)
		}
	}
	pruefen := func(t *testing.T) {
		var wg sync.WaitGroup
		for _, f := range []func(){
			func() { // das Konto steht im Speicher, Code und Speicher des Vertrags nicht
				if _, _, err := evm.newStateDB(common.HexToAddress(warm)); !errors.Is(err, errVertraegeNichtLesbar) {
					t.Errorf("Vertragsaufruf ohne lesbaren Vertrag: %v", err)
				}
			},
			func() { // beim Nachspielen, unter der Sperre des Aufrufers
				if _, _, err := evm.newStateDBLocked(common.HexToAddress(warm), common.HexToAddress(warm)); !errors.Is(err, errVertraegeNichtLesbar) {
					t.Errorf("Vertragsaufruf unter der Sperre ohne lesbaren Vertrag: %v", err)
				}
			},
			func() {
				if code, rpcErr := (&EVMRPCServer{state: cs}).getCode([]json.RawMessage{json.RawMessage(`"` + warm + `"`)}); rpcErr == nil {
					t.Errorf("eth_getCode nennt %v", code)
				}
			},
			func() { fragen(warm, 0) },
			func() { fragen(warm, 4) },
			func() { fragen(weiter, 5) }, // zieht zuerst die eigene Tabelle nach
			func() { cs.RestoreSwapNonce(warm, 0) },
			func() { // Bindung und Verlauf haengen: es entscheidet die Annahme
				if err := cs.bindungVorpruefen(warm, distTestAddr(0x6112), time.Now().Unix()); err != nil {
					t.Errorf("Vorpruefung der Bindung entscheidet, ohne den Verlauf zu kennen: %v", err)
				}
			},
			func() {
				if _, err := cs.GetAccountsForAddresses(t.Context(), []string{kalt}); !errors.Is(err, errKontenNichtLesbar) {
					t.Errorf("Vertragsaufruf: %v", err)
				}
			},
			func() {
				if status, _ := nonceFragen(cs, kalt); status != http.StatusServiceUnavailable {
					t.Errorf("/api/nonce: %d statt 503", status)
				}
			},
			func() {
				if _, _, err := evm.newStateDB(common.HexToAddress(kalt)); !errors.Is(err, errKontenNichtLesbar) {
					t.Errorf("Vertragsaufruf mit einem Konto, das nicht zu lesen ist: %v", err)
				}
			},
			func() { // der gemeinsame Stand steht im Speicher, swap_nonces nicht
				if status, _ := nonceFragen(cs, warm); status != http.StatusServiceUnavailable {
					t.Errorf("/api/nonce fuer ein warmes Konto: %d statt 503", status)
				}
			},
			func() {
				if err := cs.ConsumeSwapNonce(kalt, 0); err == nil {
					t.Error("Nonce verbraucht, ohne den gemeinsamen Stand zu kennen")
				}
			},
			func() {
				if _, err := cs.briefAblegen(von.addr, kalt, inhalt, bkJetzt, sig, bkJetzt); bkCode(err) != http.StatusServiceUnavailable {
					t.Errorf("Briefkasten: %v, erwartet ein Lesefehler", err)
				}
			},
			func() {
				if err := cs.bindungVorpruefen(kalt, distTestAddr(0x6112), time.Now().Unix()); err != nil {
					t.Errorf("Vorpruefung der Bindung entscheidet trotz Lesefehler: %v", err)
				}
			},
		} {
			wg.Add(1)
			go func() { defer wg.Done(); f() }()
		}
		wg.Wait()
	}
	beiVollemPool(t, cs, func() { pruefen(t) })
	zweite := distTestAddr(0x6114)
	kaltesKonto(t, cs, zweite, 0)
	for was, sicht := range map[string]string{
		"eine unlesbare Zeile": `SELECT address, CASE WHEN address <> '` + zweite + `' THEN balance END AS balance, is_human, last_activity_at FROM chain_accounts_weg`,
		"ein Abbruch":          `SELECT * FROM chain_accounts_weg WHERE address <> '` + zweite + `' OR 1 / (length(address) - 42) > 0`,
	} {
		weg := abfrageStatt(t, cs, "chain_accounts", sicht)
		if got, err := cs.GetAccountsForAddresses(t.Context(), []string{kalt, zweite}); !errors.Is(err, errKontenNichtLesbar) {
			t.Errorf("%s: %d Konten, Fehler %v", was, len(got), err)
		}
		weg()
	}
	// Nur das Konto ist nicht zu lesen, swap_nonces schon: Deren Stand allein
	// ist keine Antwort.
	lesbar := kontenUnlesbar(t, cs)
	if status, nonce := nonceFragen(cs, kalt); status != http.StatusServiceUnavailable {
		t.Errorf("/api/nonce ohne den gemeinsamen Stand: %d, Nonce %d; erwartet 503", status, nonce)
	}
	lesbar()
	if err := cs.db.Close(); err != nil {
		t.Fatal(err)
	}
	pruefen(t)
}

// Auch jeder Vorgang des Briefkastens hat diese Frist.
func TestBriefkasten_Frist_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	a := bkNeu(t)
	addHuman(cs, a.addr, 0)
	an := distTestAddr(0x6121)
	inhalt := bkInhalt(8, 1)
	ablegen, abholen := bkAblegenSig(t, a, an, inhalt, bkJetzt), personalSign(t, a.k, briefAbholenNachricht(a.addr, 0, bkJetzt))
	quittieren := personalSign(t, a.k, briefQuittierenNachricht(a.addr, 1, bkJetzt))
	beiVollemPool(t, cs, func() {
		var wg sync.WaitGroup
		for was, f := range map[string]func() error{
			"ablegen":    func() error { _, err := cs.briefAblegen(a.addr, an, inhalt, bkJetzt, ablegen, bkJetzt); return err },
			"abholen":    func() error { _, _, err := cs.briefAbholen(a.addr, 0, bkJetzt, abholen, bkJetzt); return err },
			"quittieren": func() error { _, err := cs.briefQuittieren(a.addr, 1, bkJetzt, quittieren, bkJetzt); return err },
		} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if err := f(); bkCode(err) != http.StatusServiceUnavailable {
					t.Errorf("%s: %v, erwartet ein Lesefehler", was, err)
				}
			}()
		}
		wg.Wait()
	})
}

// Haengt erst das Einfuegen des Briefs, endet auch das nach der Frist, nicht
// nur durch statement_timeout auf dem Server.
func TestBriefkasten_FristBeimEinfuegen_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	a := bkNeu(t)
	addHuman(cs, a.addr, 0)
	an := distTestAddr(0x6122)
	inhalt := bkInhalt(8, 1)
	sig := bkAblegenSig(t, a, an, inhalt, bkJetzt)
	if _, err := cs.briefAblegen(a.addr, an, inhalt, bkJetzt, sig, bkJetzt); err != nil {
		t.Fatal(err)
	}
	cs.db.SetMaxOpenConns(1)
	if _, err := cs.db.Exec(`SET statement_timeout = 0`); err != nil {
		t.Fatal(err)
	}
	// Eine fremde, offene Transaktion entfernt denselben Brief: Das Einfuegen
	// wartet auf ihr Ende.
	fremd, err := sql.Open("postgres", os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer fremd.Close()
	tx, err := fremd.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM briefkasten WHERE an = $1`, an); err != nil {
		t.Fatal(err)
	}
	fertigInnerhalb(t, "das Einfuegen", kontoAnsichtFrist+3*time.Second, func() {
		if _, err := cs.briefAblegen(a.addr, an, inhalt, bkJetzt, sig, bkJetzt); bkCode(err) != http.StatusServiceUnavailable {
			t.Errorf("%v, erwartet ein Lesefehler", err)
		}
	})
}

// Ist der Speicher eines Vertrags nicht oder nur halb zu lesen, antwortet kein
// Aufruf mit einem leeren Wert, und keiner sagt, der Vertrag habe abgelehnt.
func TestVertragsaufruf_VertragNichtLesbar_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	srv := NewEVMRPCServer(&BlockDAG{state: cs}, cs)
	ziel := distTestAddr(0x6141)
	// PUSH1 0 SLOAD PUSH1 0 MSTORE PUSH1 32 PUSH1 0 RETURN: gibt Platz 0 zurueck.
	if err := cs.SaveContract(ziel, common.FromHex("60005460005260206000f3"), "test"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.db.Exec(`DELETE FROM evm_contracts; DELETE FROM evm_storage`) })
	if _, err := cs.db.Exec(`INSERT INTO evm_storage (address, slot, value) VALUES ($1, $2, $3), ($1, $4, $3)`,
		ziel, common.Hash{}.Hex(), common.BigToHash(big.NewInt(1)).Hex(), common.BigToHash(big.NewInt(9)).Hex()); err != nil {
		t.Fatal(err)
	}
	aufruf := func() (interface{}, *RPCError) {
		return srv.ethCall([]json.RawMessage{json.RawMessage(`{"to":"` + ziel + `","data":"0x01020304"}`)})
	}
	eins := common.BigToHash(big.NewInt(1)).Hex()
	if got, rpcErr := aufruf(); rpcErr != nil || got != eins {
		t.Fatalf("lesbar: %v, %v", got, rpcErr)
	}
	for was, f := range map[string][2]string{
		"eine unlesbare Zeile im Speicher":   {"evm_storage", `SELECT address, slot, CASE WHEN slot <> '` + common.Hash{}.Hex() + `' THEN value END AS value FROM evm_storage_weg`},
		"ein Abbruch nach der ersten Zeile":  {"evm_storage", `SELECT address, slot, value FROM evm_storage_weg WHERE slot = '` + common.Hash{}.Hex() + `' OR 1 / (length(slot) - 66) > 0`},
		"eine unlesbare Zeile der Vertraege": {"evm_contracts", `SELECT address, NULL::text AS bytecode FROM evm_contracts_weg`},
		"unlesbarer Code":                    {"evm_contracts", `SELECT address, 'zz'::text AS bytecode FROM evm_contracts_weg`},
	} {
		weg := abfrageStatt(t, cs, f[0], f[1])
		if got, rpcErr := aufruf(); rpcErr == nil || rpcErr.Message != errVertraegeNichtLesbar.Error() {
			t.Errorf("%s: %v, %v", was, got, rpcErr)
		}
		if _, _, err := srv.evm.newStateDBLocked(common.HexToAddress(ziel), common.Address{}); !errors.Is(err, errVertraegeNichtLesbar) {
			t.Errorf("%s, unter der Sperre: %v", was, err)
		}
		weg()
	}
	if got, rpcErr := aufruf(); rpcErr != nil || got != eins {
		t.Fatalf("wieder lesbar: %v, %v", got, rpcErr)
	}
	// Unter der Sperre (Nachspielen) zaehlt nur der gerufene Vertrag: Ein
	// anderer, der nicht zu lesen ist, haelt keinen Block auf.
	defer abfrageStatt(t, cs, "evm_storage", `SELECT address, slot, NULL::text AS value FROM evm_storage_weg`)()
	leer := distTestAddr(0x6142)
	if err := cs.SaveContract(leer, common.FromHex("602a60005260206000f3"), "test"); err != nil {
		t.Fatal(err)
	}
	ret, err := srv.evm.CallContractLocked(common.Address{}, common.HexToAddress(leer), nil, big.NewInt(0))
	if err != nil || new(big.Int).SetBytes(ret).Int64() != 42 {
		t.Errorf("Vertrag ohne Speicher unter der Sperre: %x, %v", ret, err)
	}
	if _, err := srv.evm.CallContractLocked(common.Address{}, common.HexToAddress(ziel), nil, big.NewInt(0)); !errors.Is(err, errVertraegeNichtLesbar) || err.Error() != "stateDB: "+errVertraegeNichtLesbar.Error() {
		t.Errorf("Vertrag mit unlesbarem Speicher unter der Sperre: %v", err)
	}
}

// Missbrauch: Hat ein anderer Knoten die Nonce schon verbraucht und laesst
// sich die eigene Tabelle nicht nachziehen, gilt die alte Nonce nicht noch
// einmal.
func TestConsumeSwapNonce_NachziehenScheitert_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	w := distTestAddr(0x6151)
	seedNichtMensch(t, cs, w, 10)
	cs.mu.Lock()
	acc, _ := cs.accounts.Get(w)
	acc.NaechsteAuftragsNonce = 5
	cs.mu.Unlock()
	if _, err := cs.db.Exec(`INSERT INTO swap_nonces (wallet_address, next_nonce) VALUES ($1, 3)
		ON CONFLICT (wallet_address) DO UPDATE SET next_nonce = 3`, w); err != nil {
		t.Fatal(err)
	}
	if _, err := cs.db.Exec(`CREATE OR REPLACE FUNCTION nachziehen_scheitert() RETURNS trigger LANGUAGE plpgsql AS
		$$ BEGIN RAISE EXCEPTION 'gestoert'; END $$;
		CREATE TRIGGER nachziehen_scheitert BEFORE INSERT ON swap_nonces FOR EACH ROW EXECUTE FUNCTION nachziehen_scheitert()`); err != nil {
		t.Fatal(err)
	}
	heil := sync.OnceFunc(func() {
		if _, err := cs.db.Exec(`DROP TRIGGER nachziehen_scheitert ON swap_nonces`); err != nil {
			t.Error(err)
		}
	})
	t.Cleanup(heil)
	if err := cs.ConsumeSwapNonce(w, 3); err == nil {
		t.Error("Nonce 3 ein zweites Mal verbraucht")
	}
	heil()
	if err := cs.ConsumeSwapNonce(w, 3); err == nil {
		t.Error("Nonce 3 nach dem Nachziehen verbraucht")
	}
	if err := cs.ConsumeSwapNonce(w, 5); err != nil {
		t.Errorf("Nonce 5: %v", err)
	}
}

// Fuer ein kaltes Konto gilt derselbe Verfall wie fuer eines im Speicher.
func TestGetAccountsForAddresses_VerfallKalterKonten_RealDB(t *testing.T) {
	// Wie TestMain: die Regel vor der Umlaufsicherung.
	wirtschaftAktivOverride.Store(math.MaxInt64)
	cs := newConcurrentTransferTestState(t)
	w := distTestAddr(0x6161)
	seedConcurrentTestAccount(t, cs, w, 50_000, time.Now().Unix()-3*demurrageGracePeriodSeconds)
	stand := func() float64 {
		t.Helper()
		got, err := cs.GetAccountsForAddresses(t.Context(), []string{w})
		if err != nil || len(got) != 1 {
			t.Fatalf("%d Konten, %v", len(got), err)
		}
		return got[0].Balance.Float()
	}
	warm := stand()
	if warm <= 0 || warm > 49_000 {
		t.Fatalf("im Speicher %v AEQ: der Test braucht einen Verfall", warm)
	}
	kaltMachen(t, cs, w)
	if kalt := stand(); math.Abs(kalt-warm) > 0.01 {
		t.Errorf("kalt %v AEQ, im Speicher %v", kalt, warm)
	}
}

// Die Ansicht des Kontos nimmt die Schreibsperre nur, um den 14-Tage-Hinweis
// einmal zu vermerken; auch bei gleichzeitigen Anfragen erscheint er einmal.
func TestDemurrageStatus_SperreNurFuerDenHinweis(t *testing.T) {
	cs := newTestState()
	const tag = 86400
	bald, spaeter := distTestAddr(0x6171), distTestAddr(0x6172)
	cs.accounts.Set(bald, &AccountState{Address: bald, LastActivityAt: nowUnix() - demurrageGracePeriodSeconds + 3*tag})
	nebenLeser(t, cs, "der Hinweis der letzten Woche", func() {
		if st := cs.GetDemurrageStatus(bald); !st.ShowSevenDayNotice || st.ShowFourteenDayNotice {
			t.Errorf("drei Tage vorher: %+v", st)
		}
	})
	// Viele Runden: Der Fehler faellt nur auf, wenn zwei Anfragen den Hinweis
	// lesen, bevor eine ihn vermerkt.
	for runde := range 500 {
		cs.accounts.Set(spaeter, &AccountState{Address: spaeter, LastActivityAt: nowUnix() - demurrageGracePeriodSeconds + 10*tag})
		var hinweise atomic.Int64
		var wg sync.WaitGroup
		los := make(chan struct{})
		for range 16 {
			wg.Go(func() {
				<-los
				if cs.GetDemurrageStatus(spaeter).ShowFourteenDayNotice {
					hinweise.Add(1)
				}
			})
		}
		close(los)
		wg.Wait()
		if n := hinweise.Load(); n != 1 {
			t.Fatalf("Runde %d: der Hinweis erschien %d-mal", runde, n)
		}
	}
	nebenLeser(t, cs, "der schon gezeigte Hinweis", func() {
		if st := cs.GetDemurrageStatus(spaeter); st.ShowFourteenDayNotice || st.DaysUntilStart < 9 {
			t.Errorf("zehn Tage vorher, schon gezeigt: %+v", st)
		}
	})
}

// Missbrauch: Eine lange Eingabe voller Adressen fragt die Datenbank nicht.
func TestVertragsaufruf_ZuVieleAdressen(t *testing.T) {
	cs := newTestState()
	e, err := NewEVMEngine(cs)
	if err != nil {
		t.Fatal(err)
	}
	eingabe := func(n int) []byte {
		d := make([]byte, 4+32*n)
		for i := 0; i < n; i++ {
			binary.BigEndian.PutUint32(d[4+32*i+28:], uint32(i+1))
		}
		return d
	}
	ziel := common.HexToAddress("0x00000000000000000000000000000000000000ff")
	_, err = e.CallContract(common.Address{}, ziel, eingabe(aufrufAdressenHoechstens-1), big.NewInt(0), false)
	if err == nil || !strings.Contains(err.Error(), "too many address arguments") {
		t.Fatalf("eine Adresse zu viel: %v", err)
	}
	if _, _, err := e.newStateDB(append([]common.Address{{}, ziel}, addressLikeWordsInCalldata(eingabe(aufrufAdressenHoechstens-2))...)...); err != nil {
		t.Fatalf("genau die Grenze: %v", err)
	}
}

// /api/wealth-cap nennt dieselbe Zahl der Menschen wie /api/status, auch wenn
// Konten nicht im Speicher stehen.
func TestWealthCapInfo_ZaehltKalteMenschen_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	for i := 0; i < 3; i++ {
		seedConcurrentTestAccount(t, cs, distTestAddr(0x6130+i), 1000, time.Now().Unix())
	}
	func() {
		cs.mu.Lock()
		defer cs.mu.Unlock()
		cs.rebuildStateAccumulators()
	}()
	kaltMachen(t, cs, distTestAddr(0x6131))
	_, _, _, menschen := cs.GetWealthCapInfo()
	m, err := cs.StatusMetrics(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if menschen != m.Humans || menschen < 3 {
		t.Fatalf("/api/wealth-cap zaehlt %d Menschen, /api/status %d", menschen, m.Humans)
	}
}
