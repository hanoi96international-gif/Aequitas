package keeper

import (
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/lib/pq"
)

// Nr. 145: Tausch, Liquiditaet und Faucet gaben den Text des Treibers an den
// Aufrufer (Tabelle, Constraint, Host). Sie sind oeffentlich.

func TestStateErrorText(t *testing.T) {
	hinter := func(err error) error { return fmt.Errorf("swap: %w", err) }
	flach := func(err error) error { return errors.New("swap: " + err.Error()) } // wie mit %v
	wahl := &net.OpError{Op: "dial", Net: "tcp", Addr: &net.TCPAddr{IP: net.IPv4(203, 0, 113, 7), Port: 5432}, Err: syscall.ECONNREFUSED}
	namen := &net.DNSError{Err: "no such host", Name: "db.intern", Server: "10.0.0.2:53", IsNotFound: true}
	for name, err := range map[string]error{
		"Constraint":         hinter(&pq.Error{Code: "23505", Message: `duplicate key value violates unique constraint "chain_accounts_pkey"`}),
		"Constraint, flach":  flach(&pq.Error{Code: "23505", Message: `duplicate key value violates unique constraint "chain_accounts_pkey"`}),
		"Treiber ohne Typ":   hinter(errors.New("pq: unexpected Bind response 'E'")),
		"Treiber, Vorgabe":   hinter(errors.New("driver: skip fast-path; continue as if unimplemented")),
		"Pool geschlossen":   hinter(errors.New("sql: database is closed")),
		"Verbindung":         hinter(wahl),
		"Verbindung, flach":  flach(wahl),
		"Lesen, flach":       errors.New("read tcp 10.0.0.1:41234->203.0.113.7:5432: connection reset by peer"),
		"Name":               hinter(namen),
		"Name, flach":        flach(namen),
		"Zertifikat":         hinter(x509.HostnameError{Certificate: &x509.Certificate{DNSNames: []string{"db.intern"}}, Host: "203.0.113.7"}),
		"TLS":                hinter(errors.New("tls: failed to verify certificate for db.intern")),
		"Schreiben, flach":   errors.New("write unix @->/var/run/postgresql/.s.PGSQL.5432: broken pipe"),
		"Datei zu":           hinter(&fs.PathError{Op: "write", Path: "/data/wal/7.log", Err: fs.ErrClosed}),
		"Datei":              hinter(&fs.PathError{Op: "write", Path: "/data/wal/7.log", Err: syscall.ENOSPC}),
		"nichts geschrieben": fmt.Errorf("commit failed, nothing committed (state mutation rolled back): %w", errors.New("pq: could not serialize access")),
	} {
		if got := stateErrorText("swap", "0xabc", err); got != internalErrorText {
			t.Errorf("%s: %q", name, got)
		}
	}
	offen := fmt.Errorf("commit failed, outcome unknown (not rolled back): %w", errors.New("pq: server closed the connection"))
	if got := stateErrorText("swap", "0xabc", offen); got != internalUnknownText || strings.Contains(got, "retry") {
		t.Errorf("offener Ausgang: %q", got)
	}
	// Ablehnungen bleiben, wie sie sind, auch wenn ein Wort darin aehnlich aussieht.
	for _, text := range []string{
		"nonce 3 already used or invalid — replay rejected", "insufficient balance (have 1.000000 after demurrage)",
		"bescheinigung.pq: hoechstens 3 Schluessel", "pruefer_dienst_pq: abgelaufen", "please dial back the amount", "outcome unknown",
	} {
		if got := stateErrorText("swap", "0xabc", errors.New(text)); got != text {
			t.Errorf("%q wurde zu %q", text, got)
		}
	}
}

// fehlertextAnfrage schickt eine signierte Anfrage und liefert die Antwort.
func fehlertextAnfrage(t *testing.T, h http.HandlerFunc, k testSchluessel, nachricht string, felder map[string]interface{}) (erfolg bool, message, roh string) {
	t.Helper()
	felder["wallet"], felder["signature"] = k.addr, persoenlichSignieren(t, k, nachricht)
	body, _ := json.Marshal(felder)
	rec := httptest.NewRecorder()
	h(rec, httptest.NewRequest("POST", "/", strings.NewReader(string(body))))
	var aus struct {
		Success bool   `json:"success"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &aus); err != nil {
		t.Fatalf("%v: %s", err, rec.Body.String())
	}
	return aus.Success, aus.Message, rec.Body.String()
}

// Jeder der vier Endpunkte, jede Stelle der Datenbank, an der er scheitern kann:
// die Nonce und der Ausgang. Beide Constraints nennt Postgres in seinem Fehler.
func TestFehlertext_TauschLiquiditaetFaucet_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	cs.stopEVMMirrorFlushWorkerForTest()
	a := &APIServer{state: cs, blockchain: nachspielDAG(cs)}
	sperren := func(tabelle string) {
		t.Helper()
		if _, err := cs.db.Exec(`ALTER TABLE ` + tabelle + ` ADD CONSTRAINT geheim_` + tabelle + ` CHECK (false) NOT VALID`); err != nil {
			t.Fatal(err)
		}
	}
	freigeben := func() {
		for _, tabelle := range []string{"swap_nonces", "pending_txs"} {
			if _, err := cs.db.Exec(`ALTER TABLE ` + tabelle + ` DROP CONSTRAINT IF EXISTS geheim_` + tabelle); err != nil {
				t.Error(err)
			}
		}
	}
	freigeben()
	t.Cleanup(freigeben)

	jetzt := time.Now().Unix()
	tausch := func(k testSchluessel, nonce int64) (string, map[string]interface{}) {
		return tauschNachrichtV2(k.addr, "aeq_to_tusd", 5, 0, nonce, jetzt),
			map[string]interface{}{"direction": "aeq_to_tusd", "amount": 5, "nonce": nonce, "timestamp": jetzt, "form": 2}
	}
	einlegen := func(k testSchluessel, nonce int64) (string, map[string]interface{}) {
		return liquiditaetNachrichtV2(k.addr, 5, 5, nonce, jetzt),
			map[string]interface{}{"amount_aeq": 5, "amount_tusd": 5, "nonce": nonce, "timestamp": jetzt, "form": 2}
	}
	entnehmen := func(k testSchluessel, nonce int64) (string, map[string]interface{}) {
		return liquiditaetAbNachrichtV2(k.addr, 5, nonce, jetzt),
			map[string]interface{}{"shares": 5, "nonce": nonce, "timestamp": jetzt, "form": 2}
	}
	faucet := func(k testSchluessel, _ int64) (string, map[string]interface{}) {
		return fmt.Sprintf("Aequitas tUSD Faucet Claim: %s ts:%d", k.addr, jetzt), map[string]interface{}{"timestamp": jetzt}
	}
	for _, f := range []struct {
		name      string
		h         http.HandlerFunc
		anfrage   func(testSchluessel, int64) (string, map[string]interface{})
		tabellen  []string
		abgelehnt string // fuer ein unbekanntes Konto, im Wortlaut
	}{
		{"Tausch", a.handleSwap, tausch, []string{"swap_nonces", "pending_txs"}, "account not found"},
		{"Einlegen", a.handleAddLiquidity, einlegen, []string{"swap_nonces", "pending_txs"}, "account not found"},
		{"Entnehmen", a.handleRemoveLiquidity, entnehmen, []string{"swap_nonces", "pending_txs"}, "account not found"},
		{"Faucet", a.handleFaucet, faucet, []string{"pending_txs"}, "only registered humans"},
	} {
		einzahlen := func(t *testing.T, k testSchluessel) {
			t.Helper()
			cs.mu.Lock()
			defer cs.mu.Unlock()
			cs.pool = &PoolState{ReserveAEQ: NewDecimal(1000), ReserveTUSD: NewDecimal(1000), TotalLPShares: NewDecimal(1000)}
			if err := cs.savePoolToDB(); err != nil {
				t.Fatal(err)
			}
			acc := &AccountState{Address: k.addr, IsHuman: true, Balance: NewDecimal(100), TUsdBalance: NewDecimal(100), LPShares: NewDecimal(100), LastActivityAt: jetzt}
			if err := cs.saveAccountToDB(acc); err != nil {
				t.Fatal(err)
			}
			cs.accounts.Set(k.addr, acc)
		}
		scheitert := func(t *testing.T, k testSchluessel, tabelle string) {
			t.Helper()
			sperren(tabelle)
			nachricht, felder := f.anfrage(k, 0)
			ok, message, roh := fehlertextAnfrage(t, f.h, k, nachricht, felder)
			freigeben()
			if ok || message != internalErrorText || strings.Contains(roh, "geheim") || strings.Contains(roh, tabelle) {
				t.Errorf("%s: %s", tabelle, roh)
			}
		}
		t.Run(f.name, func(t *testing.T) {
			k := neuerTestSchluessel(t)
			einzahlen(t, k)
			for _, tabelle := range f.tabellen {
				scheitert(t, k, tabelle)
			}
			// Danach geht dieselbe Anfrage durch: Nichts war gebucht, die Nonce ist frei.
			nachricht, felder := f.anfrage(k, 0)
			if ok, _, roh := fehlertextAnfrage(t, f.h, k, nachricht, felder); !ok {
				t.Errorf("nach dem Fehler: %s", roh)
			}
			fremd := neuerTestSchluessel(t)
			nachricht, felder = f.anfrage(fremd, 0)
			if ok, message, _ := fehlertextAnfrage(t, f.h, fremd, nachricht, felder); ok || !strings.Contains(message, f.abgelehnt) {
				t.Errorf("unbekanntes Konto: %q", message)
			}
		})
		if len(f.tabellen) == 1 {
			continue // der Faucet kennt keinen Vorbehalt
		}
		// Nehmen mehrere Knoten an und liegt der Pool beim Leiter, legt dieser
		// Knoten statt des Auftrags einen Vorbehalt in den Ausgang.
		t.Run(f.name+" ueber einen Vorbehalt", func(t *testing.T) {
			ich, leiter := "0x"+strings.Repeat("1", 40), "0x"+strings.Repeat("2", 40)
			satz := []string{ich, leiter, "0x" + strings.Repeat("3", 40)}
			l := NeueLeitung(ich, "", satz, leiter, true, LeitSpeicher{}, testKonfig(), LeitUmgebung{}, time.Now())
			l.mu.Lock()
			l.term, l.leiter, l.rolle = 5, leiter, leitFolger
			l.vt.term, l.vt.zuteilung, l.vt.geordnet, l.vt.letzteBestaetigt = 5, satz, true, time.Now()
			l.mu.Unlock()
			cs.leitung.Store(l)
			defer cs.leitung.Store(nil)
			k := neuerTestSchluessel(t)
			for zustaendigFuer(k.addr, 5, satz, nil, leiter) != ich {
				k = neuerTestSchluessel(t)
			}
			if !cs.vorbehaltStattDirekt(k.addr) {
				t.Fatal("der Auftrag ginge nicht ueber einen Vorbehalt")
			}
			einzahlen(t, k)
			scheitert(t, k, "pending_txs")
			nachricht, felder := f.anfrage(k, 0)
			if ok, _, roh := fehlertextAnfrage(t, f.h, k, nachricht, felder); !ok || !strings.Contains(roh, "reserved") {
				t.Errorf("nach dem Fehler: %s", roh)
			}
		})
	}
}
