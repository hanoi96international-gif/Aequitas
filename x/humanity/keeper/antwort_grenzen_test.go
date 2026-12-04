package keeper

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Antworten anderer Dienste haben eine feste Obergrenze: die des Seeds auf
// /api/peers/register (registerAndDiscover, seedAntwortHoechstens) und die
// von /health des Proof-Servers (proofServerStatusRunde,
// proofServerHealthHoechstens). Vorher lasen beide mit io.ReadAll ohne
// Grenze; ein Dienst konnte bis zur Zeitgrenze beliebig viel Speicher binden.
// Eine Antwort, die vor ihrem angekuendigten Ende abbricht, zaehlt ebenfalls
// nicht.

// jsonGenau: ein gueltiges JSON-Objekt mit genau n Bytes. kopf beginnt das
// Objekt und endet nach einem Komma; die Fuellung steht in einem Feld, das
// der Knoten nicht liest.
func jsonGenau(t *testing.T, n int, kopf string) []byte {
	t.Helper()
	anfang := kopf + `"fuellung":"`
	ende := `"}`
	rest := n - len(anfang) - len(ende)
	if rest < 0 {
		t.Fatalf("n = %d ist kleiner als Kopf und Ende", n)
	}
	b := []byte(anfang + strings.Repeat("a", rest) + ende)
	if len(b) != n {
		t.Fatalf("Testantwort hat %d statt %d Bytes", len(b), n)
	}
	var probe map[string]interface{}
	if err := json.Unmarshal(b, &probe); err != nil {
		t.Fatalf("Testantwort ist kein JSON: %v", err)
	}
	return b
}

// zuLangeAntworten: Antworten ueber der Grenze von grenze Bytes, jede fuer
// sich gueltiges JSON.
func zuLangeAntworten(t *testing.T, grenze int, kopf string) []struct {
	was  string
	body []byte
} {
	t.Helper()
	return []struct {
		was  string
		body []byte
	}{
		{"ein Byte zu lang", jsonGenau(t, grenze+1, kopf)},
		// Wer nur bis zur Grenze liest und nicht ein Byte weiter, saehe
		// hier gueltiges JSON und naehme die Antwort an.
		{"genau an der Grenze und ein Leerzeichen dahinter", append(jsonGenau(t, grenze, kopf), ' ')},
		{"weit zu lang", jsonGenau(t, 4*grenze, kopf)},
	}
}

// dienst: ein Server, der auf pfad mit Status 200 und body antwortet.
func dienst(t *testing.T, pfad string, body []byte) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != pfad {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(body)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

// dienstMitAbbruch: wie dienst, kuendigt aber mit Content-Length 100 Bytes
// mehr an, als er schickt. Der Server schliesst die Verbindung danach; der
// Leser bekommt body und einen Lesefehler.
func dienstMitAbbruch(t *testing.T, pfad string, body []byte) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != pfad {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Length", strconv.Itoa(len(body)+100))
		w.Write(body)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

// dienstOhneEnde: ein Server, der auf pfad n Bytes schickt und die Antwort
// dann nicht beendet, bis der Aufrufer die Verbindung schliesst oder der
// Test endet.
func dienstOhneEnde(t *testing.T, pfad string, n int) string {
	t.Helper()
	freigabe := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != pfad {
			http.NotFound(w, r)
			return
		}
		// Den Rumpf der Anfrage ganz lesen: erst danach merkt der Server,
		// wenn der Aufrufer die Verbindung schliesst.
		io.Copy(io.Discard, r.Body)
		w.Write(bytes.Repeat([]byte(" "), n))
		w.(http.Flusher).Flush()
		select {
		case <-r.Context().Done():
		case <-freigabe:
		}
	}))
	// Aufraeumen in umgekehrter Reihenfolge: erst die Freigabe, dann
	// srv.Close, das auf den Handler wartet.
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(freigabe) })
	return srv.URL
}

// innerhalb: f muss vor der Frist zurueckkehren. Sonst liest f ueber die
// Grenze hinaus und wartet auf den Rest einer Antwort, die nicht endet.
func innerhalb(t *testing.T, frist time.Duration, f func()) {
	t.Helper()
	fertig := make(chan struct{})
	go func() {
		defer close(fertig)
		f()
	}()
	select {
	case <-fertig:
	case <-time.After(frist):
		t.Fatalf("nach %v nicht zurueckgekehrt: liest ueber die Grenze hinaus", frist)
	}
}

// seedClientOhneSperre: httpSyncClient laesst sonst keine Adresse auf dem
// eigenen Rechner zu. Fuer die Dauer des Tests gilt ein Client ohne diese
// Sperre und ohne Zeitgrenze.
func seedClientOhneSperre(t *testing.T) {
	t.Helper()
	echt := httpSyncClient
	httpSyncClient = &http.Client{}
	t.Cleanup(func() { httpSyncClient = echt })
}

// anmelden: registerAndDiscover gegen seed; dazu, ob validator aufgenommen
// wurde.
func anmelden(seed, validator string) (ok, aufgenommen bool) {
	dag := newGhostdagTestDAG()
	ok = dag.registerAndDiscover("http://self.invalid:8080", seed)
	dag.mu.RLock()
	defer dag.mu.RUnlock()
	return ok, dag.authorizedValidators[validator]
}

const testValidator = "0xcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcd"

func TestRegisterAndDiscover_AntwortGrenze(t *testing.T) {
	seedClientOhneSperre(t)
	kopf := `{"peers":[],"validators":["` + testValidator + `"],`

	// Genau an der Grenze: angenommen. Zeigt auch, dass der Test etwas
	// beweist: dieselbe Antwort nimmt den Validator auf.
	seed := dienst(t, "/api/peers/register", jsonGenau(t, seedAntwortHoechstens, kopf))
	if ok, auf := anmelden(seed, testValidator); !ok || !auf {
		t.Fatalf("Antwort mit genau %d Bytes abgelehnt (ok=%v, aufgenommen=%v)", seedAntwortHoechstens, ok, auf)
	}

	// Missbrauch: Antworten ueber der Grenze. Gescheitert, nichts
	// aufgenommen.
	for _, f := range zuLangeAntworten(t, seedAntwortHoechstens, kopf) {
		seed := dienst(t, "/api/peers/register", f.body)
		if ok, auf := anmelden(seed, testValidator); ok || auf {
			t.Fatalf("%s angenommen (ok=%v, aufgenommen=%v)", f.was, ok, auf)
		}
	}
}

// Missbrauch: der Seed schickt ein Byte mehr als die Grenze und beendet die
// Antwort nie. registerAndDiscover liest nur bis dahin und kehrt zurueck,
// ohne auf den Rest zu warten (der Client hier hat keine Zeitgrenze).
func TestRegisterAndDiscover_LiestNichtUeberDieGrenze(t *testing.T) {
	seedClientOhneSperre(t)
	seed := dienstOhneEnde(t, "/api/peers/register", seedAntwortHoechstens+1)
	var ok bool
	innerhalb(t, 5*time.Second, func() { ok, _ = anmelden(seed, testValidator) })
	if ok {
		t.Fatal("Antwort ueber der Grenze als gelungene Anmeldung gezaehlt")
	}
}

// Missbrauch: Status 200, aber kein JSON. Vorher galt das als gelungene
// Anmeldung mit leeren Listen, und die Wiederholung endete.
func TestRegisterAndDiscover_KeinJSONIstGescheitert(t *testing.T) {
	seedClientOhneSperre(t)
	seed := dienst(t, "/api/peers/register", []byte("<html>kein JSON</html>"))
	if ok, _ := anmelden(seed, testValidator); ok {
		t.Fatal("Antwort ohne JSON als gelungene Anmeldung gezaehlt")
	}
}

// Missbrauch: die Antwort bricht vor ihrem angekuendigten Ende ab, das
// Gelesene ist aber gueltiges JSON. Gescheitert, nichts aufgenommen.
func TestRegisterAndDiscover_AbgebrocheneAntwortIstGescheitert(t *testing.T) {
	seedClientOhneSperre(t)
	body := []byte(`{"peers":[],"validators":["` + testValidator + `"]}`)

	// Gegenprobe: vollstaendig geschickt, nimmt dieselbe Antwort den
	// Validator auf.
	if ok, auf := anmelden(dienst(t, "/api/peers/register", body), testValidator); !ok || !auf {
		t.Fatalf("vollstaendige Antwort abgelehnt (ok=%v, aufgenommen=%v)", ok, auf)
	}
	if ok, auf := anmelden(dienstMitAbbruch(t, "/api/peers/register", body), testValidator); ok || auf {
		t.Fatalf("abgebrochene Antwort angenommen (ok=%v, aufgenommen=%v)", ok, auf)
	}
}

// proofServerStandSichern: proofServerZuletztOkUnix gilt fuer den ganzen
// Prozess. Der Test beginnt bei 0 (nie gelesen, also leert eine
// Runde ohne Antwort den Stand nicht) und stellt den alten Wert danach
// wieder her.
func proofServerStandSichern(t *testing.T) {
	t.Helper()
	vorher := proofServerZuletztOkUnix.Load()
	proofServerZuletztOkUnix.Store(0)
	t.Cleanup(func() { proofServerZuletztOkUnix.Store(vorher) })
}

// proofServerRunde: eine Runde von proofServerStatusRunde gegen den
// Proof-Server unter url, mit dem alten Stand {"alt": true}; das Ergebnis ist
// der Stand danach.
func proofServerRunde(t *testing.T, url string) map[string]interface{} {
	t.Helper()
	t.Setenv("PROOF_SERVER_URLS", url)
	a := &APIServer{proofServerStatus: map[string]interface{}{"alt": true}}
	a.proofServerStatusRunde()
	return a.proofServerStatusKopie()
}

func TestProofServerStatus_AntwortGrenze(t *testing.T) {
	proofServerStandSichern(t)
	kopf := `{"status":"ok",`

	// Genau an der Grenze: gespeichert.
	st := proofServerRunde(t, dienst(t, "/health", jsonGenau(t, proofServerHealthHoechstens, kopf)))
	if st["status"] != "ok" || st["alt"] != nil {
		t.Fatalf("Antwort mit genau %d Bytes nicht gespeichert: %v", proofServerHealthHoechstens, st["status"])
	}
	// Missbrauch: Antworten ueber der Grenze. Der alte Stand bleibt.
	for _, f := range zuLangeAntworten(t, proofServerHealthHoechstens, kopf) {
		st := proofServerRunde(t, dienst(t, "/health", f.body))
		if st["alt"] != true || st["status"] != nil {
			t.Fatalf("%s gespeichert", f.was)
		}
	}
}

// Missbrauch: der Proof-Server schickt ein Byte mehr als die Grenze und
// beendet die Antwort nie. Die Runde liest nur bis dahin und kehrt zurueck.
// Die Frist ist kuerzer als die Zeitgrenze der Abfrage (acht Sekunden);
// sonst endete auch ein Lesen ohne Grenze rechtzeitig, mit einem Lesefehler.
func TestProofServerStatus_LiestNichtUeberDieGrenze(t *testing.T) {
	proofServerStandSichern(t)
	url := dienstOhneEnde(t, "/health", proofServerHealthHoechstens+1)
	t.Setenv("PROOF_SERVER_URLS", url)
	a := &APIServer{proofServerStatus: map[string]interface{}{"alt": true}}
	innerhalb(t, 4*time.Second, a.proofServerStatusRunde)
	if st := a.proofServerStatusKopie(); st["alt"] != true {
		t.Fatalf("Stand nach einer Antwort ueber der Grenze: %v", st)
	}
}

// Missbrauch: die Antwort bricht vor ihrem angekuendigten Ende ab, das
// Gelesene ist aber gueltiges JSON. Der alte Stand bleibt.
func TestProofServerStatus_AbgebrocheneAntwortZaehltNicht(t *testing.T) {
	proofServerStandSichern(t)
	body := []byte(`{"status":"ok"}`)

	// Gegenprobe: vollstaendig geschickt, wird dieselbe Antwort gespeichert.
	if st := proofServerRunde(t, dienst(t, "/health", body)); st["status"] != "ok" {
		t.Fatalf("vollstaendige Antwort nicht gespeichert: %v", st)
	}
	if st := proofServerRunde(t, dienstMitAbbruch(t, "/health", body)); st["alt"] != true || st["status"] != nil {
		t.Fatalf("abgebrochene Antwort gespeichert: %v", st)
	}
}
