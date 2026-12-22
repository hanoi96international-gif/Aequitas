package keeper

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// OFFEN Nr. 162: Ging die Antwort des Leiters verloren, bearbeitete der Folger
// die Anfrage selbst, und sein Tor antwortete "konnte nicht weiterleiten, bitte
// erneut versuchen" -- obwohl der Leiter gebucht haben konnte.

// leiterDerBucht nimmt jede Anfrage an (gebucht zaehlt) und antwortet dann nicht:
// Er haelt die Verbindung (stumm) oder schliesst sie.
func leiterDerBucht(t *testing.T, stumm bool) (url string, gebucht *atomic.Int64) {
	t.Helper()
	gebucht = &atomic.Int64{}
	ende := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		gebucht.Add(1)
		if stumm {
			<-ende
			return
		}
		c, _, err := w.(http.Hijacker).Hijack()
		if err == nil {
			c.Close()
		}
	}))
	t.Cleanup(func() { close(ende); srv.Close() })
	alt := weiterleitungsKlient.Timeout
	weiterleitungsKlient.Timeout = 300 * time.Millisecond
	t.Cleanup(func() { weiterleitungsKlient.Timeout = alt })
	return srv.URL, gebucht
}

// ohneLeiter: eine Adresse, an der niemand lauscht.
func ohneLeiter(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return "http://" + l.Addr().String()
}

func TestWeiterleitungUnklar_RESTFordertNichtZumWiederholenAuf(t *testing.T) {
	for _, stumm := range []bool{true, false} {
		t.Run(fmt.Sprintf("stumm=%v", stumm), func(t *testing.T) {
			url, gebucht := leiterDerBucht(t, stumm)
			h, _ := zumLeiterMitLeiter(t, url, func(w http.ResponseWriter, r *http.Request) {
				t.Error("der Folger bearbeitet eine Anfrage, die der Leiter gebucht haben kann")
			})
			rec := httptest.NewRecorder()
			h(rec, httptest.NewRequest(http.MethodPost, "/api/swap", strings.NewReader(`{"wallet":"0x01"}`)))
			if gebucht.Load() != 1 {
				t.Fatalf("beim Leiter kamen %d Anfragen an, erwartet 1", gebucht.Load())
			}
			var a struct {
				Error   string `json:"error"`
				Message string `json:"message"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &a); err != nil || rec.Code != http.StatusGatewayTimeout || a.Error != WeiterleitungUnklarText || a.Message != WeiterleitungUnklarText {
				t.Fatalf("Status %d, Antwort %q (%v)", rec.Code, rec.Body.String(), err)
			}
		})
	}
}

// Kam die Anfrage nicht an, bleibt es wie bisher: selbst bearbeiten, das Tor
// lehnt wiederholbar ab.
func TestWeiterleitungNichtAngekommen_BearbeitetSelbst(t *testing.T) {
	gerufen := 0
	h, cs := zumLeiterMitLeiter(t, ohneLeiter(t), func(w http.ResponseWriter, r *http.Request) {
		gerufen++
		b, _ := io.ReadAll(r.Body)
		if string(b) != "x" {
			t.Errorf("Rumpf %q", b)
		}
	})
	h(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/api/swap", strings.NewReader("x")))
	if gerufen != 1 {
		t.Fatalf("der Handler lief %d-mal, erwartet 1", gerufen)
	}
	srv := NewEVMRPCServer(&BlockDAG{state: cs}, cs)
	raw, _ := signedRawHex(t, 0, testRecipientHex)
	// -32005 heisst wiederholbar; den Text bestimmt das erste Tor, das ablehnt.
	if a := rpcAntwort(t, srv, ueberweisungsAnfrage(`7`, raw)); a.Error.Code != -32005 || a.Error.Message == WeiterleitungUnklarText {
		t.Fatalf("Folger ohne erreichbaren Leiter: %+v", a)
	}
}

type rpcTestAntwort struct {
	ID    interface{} `json:"id"`
	Error struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
	Result interface{} `json:"result"`
}

func ueberweisungsAnfrage(id, raw string) string {
	return fmt.Sprintf(`{"jsonrpc":"2.0","id":%s,"method":"eth_sendRawTransaction","params":["%s"]}`, id, raw)
}

func rpcRoh(srv *EVMRPCServer, body string) []byte {
	rec := httptest.NewRecorder()
	srv.handleRPC(rec, httptest.NewRequest("POST", "/rpc", strings.NewReader(body)))
	return rec.Body.Bytes()
}

func rpcAntwort(t *testing.T, srv *EVMRPCServer, body string) (a rpcTestAntwort) {
	t.Helper()
	roh := rpcRoh(srv, body)
	if err := json.Unmarshal(roh, &a); err != nil {
		t.Fatalf("keine JSON-Antwort: %v (%s)", err, roh)
	}
	return a
}

func TestWeiterleitungUnklar_RPC(t *testing.T) {
	url, gebucht := leiterDerBucht(t, false)
	_, cs := zumLeiterMitLeiter(t, url, nil)
	srv := NewEVMRPCServer(&BlockDAG{state: cs}, cs)
	raw, _ := signedRawHex(t, 0, testRecipientHex)

	a := rpcAntwort(t, srv, ueberweisungsAnfrage(`7`, raw))
	if a.Error.Code != -32603 || a.Error.Message != WeiterleitungUnklarText || a.ID != float64(7) || gebucht.Load() != 1 {
		t.Fatalf("einzeln: %+v, beim Leiter %d", a, gebucht.Load())
	}

	var alle []rpcTestAntwort
	roh := rpcRoh(srv, "["+ueberweisungsAnfrage(`1`, raw)+`,{"jsonrpc":"2.0","id":"b","method":"eth_chainId"}]`)
	if err := json.Unmarshal(roh, &alle); err != nil || len(alle) != 2 {
		t.Fatalf("Buendel: %v (%s)", err, roh)
	}
	for i, id := range []interface{}{float64(1), "b"} {
		if alle[i].ID != id || alle[i].Error.Code != -32603 || alle[i].Error.Message != WeiterleitungUnklarText {
			t.Fatalf("Buendel, Posten %d: %+v", i, alle[i])
		}
	}

	// Eine Nonce-Abfrage bucht nichts: Der Folger beantwortet sie selbst.
	a = rpcAntwort(t, srv, `{"jsonrpc":"2.0","id":3,"method":"eth_getTransactionCount","params":["`+testRecipientHex+`","pending"]}`)
	if a.Error.Code != 0 || a.Result == nil {
		t.Fatalf("Nonce-Abfrage: %+v", a)
	}
}

// "Erneut versuchen" gehoert nicht in einen Text ueber einen unklaren Ausgang,
// und die App erkennt ihn an "forward" (VIELLEICHT_GEBUCHT, lib/ueberweisung.ts).
func TestWeiterleitungUnklarText(t *testing.T) {
	s := strings.ToLower(WeiterleitungUnklarText)
	for _, verboten := range []string{"try again", "retry", "erneut", "busy"} {
		if strings.Contains(s, verboten) {
			t.Errorf("der Text enthaelt %q", verboten)
		}
	}
	if !strings.Contains(s, "forward") {
		t.Error("die App erkennt den Text nicht")
	}
}

// Eine Ablehnung ohne die id der Anfrage ordnet ein Client nicht zu; er haelt
// dann auch eine klare Ablehnung fuer einen unklaren Ausgang.
func TestAblehnungTraegtDieID(t *testing.T) {
	t.Setenv(inflightGrenzeEnv, "100")
	inflightZuruecksetzen()
	defer inflightZuruecksetzen()
	inflightAktuell.Store(100) // voll
	raw, _ := signedRawHex(t, 0, testRecipientHex)
	for _, mitLeitung := range []bool{false, true} {
		cs := newTestState()
		if mitLeitung {
			cs.leitung.Store(&Leitung{})
		}
		srv := NewEVMRPCServer(&BlockDAG{state: cs}, cs)
		for id, erwartet := range map[string]interface{}{`7`: float64(7), `"a-1"`: "a-1"} {
			if a := rpcAntwort(t, srv, ueberweisungsAnfrage(id, raw)); a.Error.Code != -32005 || a.ID != erwartet {
				t.Fatalf("Leitung %v, id %s: %+v", mitLeitung, id, a)
			}
		}
		cs.leitung.Store(nil)
	}
}

// Missbrauch: Die id kommt von aussen. Zurueck geht nur eine kurze Zahl oder ein
// kurzer Text, und ein grosser Rumpf wird dafuer nicht gelesen.
func TestAnfrageID_Grenzen(t *testing.T) {
	for body, erwartet := range map[string]string{
		`{"id":7}`:       `7`,
		`{"id":-1}`:      `-1`,
		`{"id":"a"}`:     `"a"`,
		`{"id":null}`:    `null`,
		`{}`:             `null`,
		`{"id":true}`:    `null`,
		`{"id":{"a":1}}`: `null`,
		`{"id":[1,2,3]}`: `null`,
		`{"id":7`:        `null`,
		`[{"id":7}]`:     `null`,
		`{"id":"` + strings.Repeat("x", 62) + `"}`:                        `"` + strings.Repeat("x", 62) + `"`,
		`{"id":"` + strings.Repeat("x", 63) + `"}`:                        `null`,
		`{"id":7,"x":"` + strings.Repeat("x", anfrageIDKoerperMax) + `"}`: `null`,
	} {
		b, err := json.Marshal(errorResponse(anfrageID([]byte(body)), -32005, "x"))
		if err != nil {
			t.Fatalf("%.40s: %v", body, err)
		}
		if !strings.Contains(string(b), `"id":`+erwartet+`,`) {
			t.Errorf("%.40s: %.120s, erwartet id %.40s", body, b, erwartet)
		}
	}
}

// Dasselbe fuer die Ratenbegrenzung: einzeln, im Buendel und vor der
// Weiterleitung. Begrenzt wird wie bisher, nichts erreicht den Leiter.
func TestRatenbegrenzungTraegtDieID(t *testing.T) {
	const ip = "203.0.113.162"
	defer rpcRateLimit.Delete(ip)
	for i := 0; i < rpcRateLimitMax; i++ {
		rpcRateLimited(ip)
	}
	url, gebucht := leiterDerBucht(t, false)
	_, cs := zumLeiterMitLeiter(t, url, nil)
	folger := NewEVMRPCServer(&BlockDAG{state: cs}, cs)
	allein := newTestState()
	ohne := NewEVMRPCServer(&BlockDAG{state: allein}, allein)
	raw, _ := signedRawHex(t, 0, testRecipientHex)
	rufe := func(srv *EVMRPCServer, body string) string {
		req := httptest.NewRequest("POST", "/rpc", strings.NewReader(body))
		req.RemoteAddr = ip + ":1234"
		rec := httptest.NewRecorder()
		srv.handleRPC(rec, req)
		return rec.Body.String()
	}
	for name, antwort := range map[string]string{
		"einzeln":    rufe(ohne, ueberweisungsAnfrage(`7`, raw)),
		"Buendel":    rufe(ohne, "["+ueberweisungsAnfrage(`7`, raw)+"]"),
		"vor Leiter": rufe(folger, ueberweisungsAnfrage(`7`, raw)),
	} {
		if !strings.Contains(antwort, `"id":7,`) || !strings.Contains(antwort, "rate limited") {
			t.Errorf("%s: %s", name, antwort)
		}
	}
	if gebucht.Load() != 0 {
		t.Fatal("eine begrenzte Anfrage erreichte den Leiter")
	}
}
