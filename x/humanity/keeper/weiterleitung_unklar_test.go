package keeper

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"os"
	"strconv"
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
			if k := rec.Header(); k.Get("Content-Type") != "application/json" || k.Get("Access-Control-Allow-Origin") != "*" {
				t.Errorf("Koepfe %v: eine Webseite von anderer Herkunft kann den Text nicht lesen", k)
			}
		})
	}
}

// halterAntwort: ein Client, der seine Antwort erst abnimmt, wenn er darf.
type halterAntwort struct {
	*httptest.ResponseRecorder
	schreibt chan struct{}
	weiter   chan struct{}
}

func (h halterAntwort) Write(b []byte) (int, error) {
	h.schreibt <- struct{}{}
	<-h.weiter
	return h.ResponseRecorder.Write(b)
}

// Missbrauch: Viele grosse Antworten zugleich, die ihre Clients nicht abnehmen.
// Der Knoten haelt hoechstens weiterleitungGrosseAntworten davon; die naechste
// grosse ist unklar, kleine gehen weiter durch, und danach ist wieder Platz.
func TestWeiterleitung_GrosseAntwortenBegrenzt(t *testing.T) {
	ziel := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n, _ := strconv.Atoi(r.URL.Query().Get("n"))
		io.WriteString(w, strings.Repeat("x", n))
	}))
	defer ziel.Close()
	rufe := func(w http.ResponseWriter, n int) weiterleitungAusgang {
		return leiteWeiter(w, httptest.NewRequest(http.MethodPost, fmt.Sprintf("/rpc?n=%d", n), nil), ziel.URL, []byte("x"))
	}
	h := halterAntwort{schreibt: make(chan struct{}), weiter: make(chan struct{})}
	fertig := make(chan weiterleitungAusgang)
	for i := 0; i < weiterleitungGrosseAntworten; i++ {
		go func() {
			fertig <- rufe(halterAntwort{httptest.NewRecorder(), h.schreibt, h.weiter}, weiterleitungAntwortKlein+1)
		}()
		<-h.schreibt
	}
	rec := httptest.NewRecorder()
	if a := rufe(rec, weiterleitungAntwortKlein+1); a != weiterUnklar || rec.Body.Len() != 0 {
		t.Errorf("eine weitere grosse Antwort: Ausgang %d, %d Byte", a, rec.Body.Len())
	}
	rec = httptest.NewRecorder()
	if a := rufe(rec, weiterleitungAntwortKlein); a != weiterBeantwortet || rec.Body.Len() != weiterleitungAntwortKlein {
		t.Errorf("eine kleine Antwort daneben: Ausgang %d, %d Byte", a, rec.Body.Len())
	}
	close(h.weiter)
	for i := 0; i < weiterleitungGrosseAntworten; i++ {
		if a := <-fertig; a != weiterBeantwortet {
			t.Errorf("gehaltene Antwort: Ausgang %d", a)
		}
	}
	if n := len(grosseAntwortPlaetze); n != 0 {
		t.Fatalf("%d Plaetze bleiben belegt", n)
	}
	rec = httptest.NewRecorder()
	if a := rufe(rec, weiterleitungAntwortKlein+1); a != weiterBeantwortet || rec.Body.Len() != weiterleitungAntwortKlein+1 {
		t.Errorf("danach: Ausgang %d, %d Byte", a, rec.Body.Len())
	}
}

// panikNach: liefert n Byte und loest dann eine Panik aus.
type panikNach struct{ n int }

func (p *panikNach) Read(b []byte) (int, error) {
	if p.n == 0 {
		panic("Panik beim Lesen")
	}
	n := min(p.n, len(b))
	p.n -= n
	return n, nil
}

func (p *panikNach) Close() error { return nil }

type rundreise func(*http.Request) (*http.Response, error)

func (f rundreise) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// Auch eine Panik mitten im Lesen einer grossen Antwort gibt den Platz frei.
func TestWeiterleitung_PlatzFreiNachPanik(t *testing.T) {
	alt := weiterleitungsKlient
	defer func() { weiterleitungsKlient = alt }()
	weiterleitungsKlient = &http.Client{Transport: rundreise(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: &panikNach{weiterleitungAntwortKlein + 5}}, nil
	})}
	belegt := -1
	func() {
		defer func() {
			if recover() == nil {
				t.Error("keine Panik: Der Test prueft nichts")
			}
			belegt = len(grosseAntwortPlaetze)
		}()
		leiteWeiter(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/rpc", nil), "http://ziel.invalid", []byte("x"))
	}()
	if belegt != 0 {
		t.Fatalf("%d Plaetze bleiben belegt", belegt)
	}
}

// Ein Antwortkopf allein ist keine Antwort: Der Proxy vor dem Ziel meldet einen
// verlorenen Knoten mit 502, und eine Verbindung kann mitten im Rumpf abreissen.
// Der Absender bekommt dann nie ein leeres oder halbes "200".
func TestWeiterleitung_AusgangNachAntwort(t *testing.T) {
	for _, f := range []struct {
		name         string
		status       int
		rumpf        string
		angekuendigt int // Content-Length, wenn groesser als der Rumpf
		erwartet     weiterleitungAusgang
	}{
		{"ganze Antwort", 200, `{"ok":true}`, 0, weiterBeantwortet},
		{"Ablehnung des Knotens", 400, `{"error":"x"}`, 0, weiterBeantwortet},
		{"Knoten begrenzt", 429, `{"error":"x"}`, 0, weiterBeantwortet},
		{"innerer Fehler des Knotens", 500, `{"error":"x"}`, 0, weiterBeantwortet},
		{"Knoten nimmt nichts an", 503, `{"error":"x"}`, 0, weiterBeantwortet},
		{"Proxy ohne Knoten", 502, "", 0, weiterUnklar},
		{"Proxy ohne Knoten, mit Seite", 502, "<html>", 0, weiterUnklar},
		{"Proxy wartet zu lange", 504, "", 0, weiterUnklar},
		{"Proxy mit eigenem Status", 522, "", 0, weiterUnklar},
		{"Kopf ohne Rumpf", 200, "", 100, weiterUnklar},
		{"halber Rumpf", 200, `{"result":"0x`, 100, weiterUnklar},
		{"Rumpf an der Grenze", 200, strings.Repeat("x", weiterleitungAntwortMax), 0, weiterBeantwortet},
		{"Rumpf ueber der Grenze", 200, strings.Repeat("x", weiterleitungAntwortMax+1), 0, weiterUnklar},
		{"grosser Rumpf reisst ab", 200, strings.Repeat("x", weiterleitungAntwortKlein+5), weiterleitungAntwortKlein + 100, weiterUnklar},
	} {
		t.Run(f.name, func(t *testing.T) {
			ziel := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				io.Copy(io.Discard, r.Body)
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Access-Control-Allow-Origin", "*")
				if f.angekuendigt > 0 {
					w.Header().Set("Content-Length", fmt.Sprint(f.angekuendigt))
				}
				w.WriteHeader(f.status)
				io.WriteString(w, f.rumpf)
			}))
			defer ziel.Close()
			rec := httptest.NewRecorder()
			a := leiteWeiter(rec, httptest.NewRequest(http.MethodPost, "/rpc", nil), ziel.URL, []byte("x"))
			if a != f.erwartet {
				t.Fatalf("Ausgang %d, erwartet %d", a, f.erwartet)
			}
			if n := len(grosseAntwortPlaetze); n != 0 {
				t.Fatalf("%d Plaetze fuer grosse Antworten bleiben belegt", n)
			}
			if a == weiterUnklar {
				if rec.Body.Len() != 0 || len(rec.Header()) != 0 {
					t.Fatalf("nach unklar steht schon etwas in der Antwort: %v, %d Byte", rec.Header(), rec.Body.Len())
				}
				return
			}
			if rec.Code != f.status || rec.Body.String() != f.rumpf || rec.Header().Get("Content-Type") != "application/json" || rec.Header().Get("Access-Control-Allow-Origin") != "*" {
				t.Fatalf("Status %d, Koepfe %v, %d Byte", rec.Code, rec.Header(), rec.Body.Len())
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

// verbindungsVerlauf spielt einem Client die Schritte einer gescheiterten Anfrage
// vor, wie net/http sie meldet: "suche" (GetConn), "steht" (GotConn).
type verbindungsVerlauf []string

func (v verbindungsVerlauf) RoundTrip(r *http.Request) (*http.Response, error) {
	spur := httptrace.ContextClientTrace(r.Context())
	for _, schritt := range v {
		if schritt == "suche" {
			spur.GetConn("leiter")
		} else {
			spur.GotConn(httptrace.GotConnInfo{})
		}
	}
	return nil, errors.New("keine Antwort")
}

// net/http versucht es ein zweites Mal, wenn auf einer alten Verbindung nichts
// geschrieben wurde. Scheitert dann der Aufbau der neuen, ist nichts angekommen.
func TestWeiterleitung_AusgangNachVerbindung(t *testing.T) {
	alt := weiterleitungsKlient.Transport
	t.Cleanup(func() { weiterleitungsKlient.Transport = alt })
	for _, f := range []struct {
		verlauf  verbindungsVerlauf
		erwartet weiterleitungAusgang
	}{
		{verbindungsVerlauf{"suche"}, weiterNichtAngekommen},
		{verbindungsVerlauf{"suche", "steht"}, weiterUnklar},
		{verbindungsVerlauf{"suche", "steht", "suche"}, weiterNichtAngekommen},
		{verbindungsVerlauf{"suche", "steht", "suche", "steht"}, weiterUnklar},
	} {
		weiterleitungsKlient.Transport = f.verlauf
		rec := httptest.NewRecorder()
		a := leiteWeiter(rec, httptest.NewRequest(http.MethodPost, "/rpc", nil), "http://leiter", []byte("x"))
		if a != f.erwartet || rec.Body.Len() != 0 {
			t.Errorf("%v: Ausgang %d, erwartet %d; Antwort %q", f.verlauf, a, f.erwartet, rec.Body.String())
		}
	}
}

// Die Abfrage der Nonce bucht nichts: Kommt vom Leiter keine Antwort,
// beantwortet dieser Knoten sie selbst, statt leer zu antworten.
func TestWeiterleitungUnklar_NonceAbfrageBeantwortetSelbst(t *testing.T) {
	url, gefragt := leiterDerBucht(t, false)
	gerufen := 0
	h, _ := zumLeiterMitLeiter(t, url, func(w http.ResponseWriter, r *http.Request) { gerufen++ })
	h(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/nonce?wallet="+testRecipientHex, nil))
	if gefragt.Load() == 0 || gerufen != 1 {
		t.Fatalf("Leiter %d-mal gefragt, Handler lief %d-mal", gefragt.Load(), gerufen)
	}
}

// Missbrauch: Ein Buendel mit mehr Posten, als /rpc bearbeitet, bekommt eine
// einzige Antwort und nicht je Posten eine.
func TestWeiterleitungUnklar_BuendelBegrenzt(t *testing.T) {
	for posten, einzeln := range map[int]bool{rpcMaxBuendel: false, rpcMaxBuendel + 1: true} {
		rec := httptest.NewRecorder()
		schreibeWeiterleitungUnklar(rec, []byte("["+strings.Repeat("{},", posten-1)+"{}]"))
		if n := strings.Count(rec.Body.String(), WeiterleitungUnklarText); einzeln && n != 1 || !einzeln && n != posten {
			t.Errorf("%d Posten: %d Antworten", posten, n)
		}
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

	// Missbrauch: JSON laesst fuer denselben Namen andere Schreibweisen zu. Auch
	// so geschrieben ist die Ueberweisung neben einer Nonce-Abfrage unklar.
	abfrage := `{"jsonrpc":"2.0","id":3,"method":"eth_getTransactionCount","params":["` + testRecipientHex + `","pending"]}`
	vorher := gebucht.Load()
	anders := strings.Replace(ueberweisungsAnfrage(`1`, raw), "eth_send", `\u0065th_send`, 1)
	if roh := string(rpcRoh(srv, "["+abfrage+","+anders+"]")); strings.Count(roh, WeiterleitungUnklarText) != 2 || gebucht.Load() != vorher+1 {
		t.Fatalf("andere Schreibweise: beim Leiter %d, Antwort %s", gebucht.Load()-vorher, roh)
	}

	// Eine Nonce-Abfrage bucht nichts: Der Folger beantwortet sie selbst.
	a = rpcAntwort(t, srv, abfrage)
	if a.Error.Code != 0 || a.Result == nil {
		t.Fatalf("Nonce-Abfrage: %+v", a)
	}
}

func TestRpcKannUeberweisen(t *testing.T) {
	const abfrage = `{"method":"eth_getTransactionCount","params":["0x01"]}`
	for body, erwartet := range map[string]bool{
		abfrage:                               false,
		`[` + abfrage + `,` + abfrage + `]`:   false,
		`[]`:                                  false,
		`{"method":"eth_sendRawTransaction"}`: true,
		`{"METHOD":"eth_sendRawTransaction"}`: true,
		`[` + abfrage + `,{"method":"eth_sendRawTransaction"}]`: true,
		// Bei doppelten Namen gilt der letzte, wie beim Bearbeiten.
		`{"method":"eth_chainId","method":"eth_sendRawTransaction"}`: true,
		// Nicht lesbar: im Zweifel ja.
		`[` + abfrage:         true,
		`[` + abfrage + `,7]`: true,
		` [` + abfrage + `]`:  true,
		``:                    true,
	} {
		if a := rpcKannUeberweisen([]byte(body)); a != erwartet {
			t.Errorf("%q: %v, erwartet %v", body, a, erwartet)
		}
	}
}

// "Erneut versuchen" gehoert nicht in einen Text ueber einen unklaren Ausgang.
// Die App erkennt ihn an "outcome unknown" (NICHT_KLAR, lib/ueberweisung.ts), der
// Explorer am Anfang (ablehnungText, assets/explorer.js).
func TestWeiterleitungUnklarText(t *testing.T) {
	s := strings.ToLower(WeiterleitungUnklarText)
	for _, verboten := range []string{"try again", "retry", "erneut", "busy"} {
		if strings.Contains(s, verboten) {
			t.Errorf("der Text enthaelt %q", verboten)
		}
	}
	if !strings.HasPrefix(WeiterleitungUnklarText, "outcome unknown") {
		t.Error("App und Explorer erkennen den Text nicht")
	}
}

// Der Explorer nennt einen unklaren Ausgang nicht "failed": Jede Ablehnung einer
// buchenden Anfrage geht durch ablehnungText.
func TestWeiterleitungUnklar_ExplorerSagtNichtGescheitert(t *testing.T) {
	roh, err := os.ReadFile("assets/explorer.js")
	if err != nil {
		t.Fatal(err)
	}
	s := string(roh)
	if !strings.Contains(s, "g.startsWith('outcome unknown') ? '⚠ '") {
		t.Error("ablehnungText unterscheidet den unklaren Ausgang nicht")
	}
	if n := strings.Count(s, "swapLog(ablehnungText('"); n != 4 {
		t.Errorf("ablehnungText steht an %d Stellen, erwartet 4 (Tausch, Faucet, Liquiditaet hinein und heraus)", n)
	}
	if strings.Contains(s, "failed: ' + sanitize(data.message)") {
		t.Error("eine Ablehnung meldet \"failed\", ohne den unklaren Ausgang zu unterscheiden")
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
		`{"id":7}`:          `7`,
		`{"id":-1}`:         `-1`,
		`{"id":"a"}`:        `"a"`,
		`{"id":null}`:       `null`,
		`{}`:                `null`,
		`{"id":true}`:       `null`,
		`{"id":{"a":1}}`:    `null`,
		`{"id":[1,2,3]}`:    `null`,
		"{\"id\":\"\xff\"}": `null`,
		`{"id":7`:           `null`,
		`[{"id":7}]`:        `null`,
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
