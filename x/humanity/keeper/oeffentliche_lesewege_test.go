package keeper

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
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
		got, err := cs.GetAccountsForAddresses([]string{gross(warm), warm, gross(kalt), ohne, gross(kalt)})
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

	pruefen := func(t *testing.T) {
		var wg sync.WaitGroup
		for _, f := range []func(){
			func() {
				if _, err := cs.GetAccountsForAddresses([]string{kalt}); !errors.Is(err, errKontenNichtLesbar) {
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
		if got, err := cs.GetAccountsForAddresses([]string{kalt, zweite}); !errors.Is(err, errKontenNichtLesbar) {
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
