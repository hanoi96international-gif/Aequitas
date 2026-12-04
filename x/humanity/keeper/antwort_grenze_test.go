package keeper

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// zuGrosserServer antwortet auf jede Anfrage mit 200 und einem gueltigen
// JSON-Anfang, dem ein Feld mit groesse Byte folgt: lesbar, aber zu gross.
func zuGrosserServer(t *testing.T, groesse int) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"height":7,"hash":"abc","offset":3,"peers":[],"validators":[],"x":"`)
		block := strings.Repeat("a", 64<<10)
		for n := 0; n < groesse; n += len(block) {
			if _, err := io.WriteString(w, block); err != nil {
				return
			}
		}
		io.WriteString(w, `"}`)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func kleinerServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"height":7,"hash":"abc","offset":3,"peers":[],"validators":[]}`+"\n")
	}))
	t.Cleanup(srv.Close)
	return srv
}

// Lokale Testserver: der echte Client weist Loopback ab (pinningDialer).
func syncClientFuerTest(t *testing.T) {
	t.Helper()
	echt := httpSyncClient
	httpSyncClient = &http.Client{}
	t.Cleanup(func() { httpSyncClient = echt })
}

func TestAntwortLesen_GrenzeGenau(t *testing.T) {
	if b, err := antwortLesen(strings.NewReader("12345"), 5); err != nil || string(b) != "12345" {
		t.Fatalf("genau an der Grenze: %q, %v", b, err)
	}
	if b, err := antwortLesen(strings.NewReader("123456"), 5); err == nil || b != nil {
		t.Fatalf("ein Byte ueber der Grenze muss ein Fehler ohne Daten sein: %q, %v", b, err)
	}
	var v struct{ A int }
	if err := antwortDekodieren(strings.NewReader(`{"A":1}`+"\n"), 64, &v); err != nil || v.A != 1 {
		t.Fatalf("gueltig: %v %v", v, err)
	}
	if err := antwortDekodieren(strings.NewReader(`{"A":2,"B":"`+strings.Repeat("x", 100)+`"}`), 64, &v); err == nil {
		t.Fatal("zu gross darf nicht dekodiert werden")
	}
}

// endlosLeser liefert Byte ohne Ende und zaehlt, wie viele gelesen wurden.
// Nach stopp Byte meldet er einen Fehler, damit ein Leser ohne Grenze den
// Test nicht ewig laufen laesst, sondern ihn rot macht.
type endlosLeser struct{ gelesen, stopp int64 }

func (z *endlosLeser) Read(p []byte) (int, error) {
	if z.gelesen >= z.stopp {
		return 0, errors.New("endlosLeser: Stopp erreicht")
	}
	if rest := z.stopp - z.gelesen; int64(len(p)) > rest {
		p = p[:rest]
	}
	for i := range p {
		p[i] = 'a'
	}
	z.gelesen += int64(len(p))
	return len(p), nil
}

// Missbrauch: ein Absender schickt ohne Ende. Gelesen werden hoechstens
// grenze+1 Byte, danach kommt ein Fehler ohne Daten. Der Speicher bleibt
// begrenzt, gleich wie viel der Absender schickt.
func TestAntwortLesen_LiestHoechstensGrenzePlusEins(t *testing.T) {
	const grenze = 64 << 10
	z := &endlosLeser{stopp: 64 * grenze}
	if b, err := antwortLesen(z, grenze); err == nil || b != nil {
		t.Fatalf("Antwort ohne Ende: %d Byte, %v", len(b), err)
	}
	if z.gelesen > grenze+1 {
		t.Fatalf("antwortLesen: %d Byte gelesen, hoechstens %d erlaubt", z.gelesen, grenze+1)
	}
	z = &endlosLeser{stopp: 64 * grenze}
	var v struct{ A int }
	if err := antwortDekodieren(z, grenze, &v); err == nil || z.gelesen > grenze+1 {
		t.Fatalf("antwortDekodieren: %d Byte gelesen, %v", z.gelesen, err)
	}
}

// fehlerNachLeser liefert erst daten und dann einen Lesefehler, wie eine
// Verbindung, die mitten im Rumpf abbricht.
type fehlerNachLeser struct{ daten *strings.Reader }

func (f fehlerNachLeser) Read(p []byte) (int, error) {
	if f.daten.Len() == 0 {
		return 0, io.ErrUnexpectedEOF
	}
	return f.daten.Read(p)
}

// Missbrauch: die Antwort bricht nach einem Anfang ab, der fuer sich
// gueltiges JSON ist. Beide Leser geben einen Fehler und keine Daten; der
// Anfang gilt nie als ganze Antwort.
func TestAntwortLesen_AbgebrocheneAntwort(t *testing.T) {
	if b, err := antwortLesen(fehlerNachLeser{strings.NewReader(`{"A":1}`)}, 64); err == nil || b != nil {
		t.Fatalf("abgebrochen gelesen: %q, %v", b, err)
	}
	var v struct{ A int }
	if err := antwortDekodieren(fehlerNachLeser{strings.NewReader(`{"A":1}`)}, 64, &v); err == nil || v.A != 0 {
		t.Fatalf("abgebrochen dekodiert: %+v, %v", v, err)
	}
}

// abbrechenderServer kuendigt 1000 Byte Rumpf an, schickt ein vollstaendiges
// JSON-Objekt und schliesst dann die Verbindung.
func abbrechenderServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hj, ok := w.(http.Hijacker)
		if !ok {
			t.Error("abbrechenderServer: kein Hijacker")
			return
		}
		conn, buf, err := hj.Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		defer conn.Close()
		buf.WriteString("HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: 1000\r\n\r\n")
		buf.WriteString(`{"height":7,"peers":[],"validators":[]}`)
		buf.Flush()
	}))
	t.Cleanup(srv.Close)
	return srv
}

// Missbrauch: der Seed bricht die Antwort auf die Registrierung mitten im
// Rumpf ab. Das gilt nicht als Anmeldung, auch wenn der Anfang gueltig ist.
func TestAntwortGrenze_RegistrierungAbgebrochen(t *testing.T) {
	syncClientFuerTest(t)
	echteRegistry := GlobalPeerRegistry
	GlobalPeerRegistry = &PeerRegistry{peers: make(map[string]time.Time)}
	t.Cleanup(func() { GlobalPeerRegistry = echteRegistry })
	if newGhostdagTestDAG().registerAndDiscover("http://self.invalid:8080", abbrechenderServer(t).URL) {
		t.Error("registerAndDiscover: abgebrochene Antwort als Anmeldung gewertet")
	}
}

// Missbrauch: ein Peer oder Seed schickt eine gueltige, aber uebergrosse
// Antwort. Jeder Leser weist sie ab, statt sie ganz in den Speicher zu legen.
func TestAntwortGrenze_PeerUndSeedUebergross(t *testing.T) {
	syncClientFuerTest(t)
	gross := zuGrosserServer(t, antwortGrenzeStatus+1)
	klein := kleinerServer(t)

	if _, ok := holePeerHoehe(gross.URL); ok {
		t.Error("holePeerHoehe: uebergrosse Antwort angenommen")
	}
	if h, ok := holePeerHoehe(klein.URL); !ok || h != 7 {
		t.Errorf("holePeerHoehe: Gutfall %d %v", h, ok)
	}
	if _, ok := fetchPrimaryHeight(gross.URL); ok {
		t.Error("fetchPrimaryHeight: uebergrosse Antwort angenommen")
	}
	if h, ok := fetchPrimaryHeight(klein.URL); !ok || h != 7 {
		t.Errorf("fetchPrimaryHeight: Gutfall %d %v", h, ok)
	}
	if hash, ok := fetchPrimaryBlockHash(klein.URL, 1); !ok || hash != "abc" {
		t.Errorf("fetchPrimaryBlockHash: Gutfall %q %v", hash, ok)
	}

	echteRegistry := GlobalPeerRegistry
	GlobalPeerRegistry = &PeerRegistry{peers: make(map[string]time.Time)}
	t.Cleanup(func() { GlobalPeerRegistry = echteRegistry })
	dag := newGhostdagTestDAG()
	if dag.registerAndDiscover("http://self.invalid:8080", gross.URL) {
		t.Error("registerAndDiscover: uebergrosse Antwort als Erfolg gewertet")
	}
	if !dag.registerAndDiscover("http://self.invalid:8080", klein.URL) {
		t.Error("registerAndDiscover: Gutfall abgewiesen")
	}
}

func TestAntwortGrenze_BlockUebergross(t *testing.T) {
	syncClientFuerTest(t)
	gross := zuGrosserServer(t, antwortGrenzeBlock+1)
	if _, ok := fetchPrimaryBlockHash(gross.URL, 1); ok {
		t.Error("fetchPrimaryBlockHash: uebergrosse Antwort angenommen")
	}
}

func TestAntwortGrenze_TripleVerteilerUebergross(t *testing.T) {
	gross := zuGrosserServer(t, antwortGrenzeTriple+1)
	if _, err := fetchTripleRange(gross.URL, "t", "s", 1); err == nil {
		t.Error("fetchTripleRange: uebergrosse Antwort angenommen")
	}
	klein := kleinerServer(t)
	if off, err := fetchTripleRange(klein.URL, "t", "s", 1); err != nil || off != 3 {
		t.Errorf("fetchTripleRange: Gutfall %d %v", off, err)
	}
}

func TestAntwortGrenze_ProofServerUebergross(t *testing.T) {
	gross := zuGrosserServer(t, antwortGrenzeStatus+1)
	t.Setenv("PROOF_SERVER_URLS", gross.URL)
	t.Setenv("PROOF_SERVER_URL", "")
	a := &APIServer{}
	a.proofServerRundeFuerTest()
	if a.proofServerStatus != nil {
		t.Error("proofServerStatusRunde: uebergrosse Antwort als Status uebernommen")
	}

	klein := kleinerServer(t)
	t.Setenv("PROOF_SERVER_URLS", klein.URL)
	a.proofServerRundeFuerTest()
	if a.proofServerStatus == nil {
		t.Error("proofServerStatusRunde: Gutfall nicht uebernommen")
	}
}

func (a *APIServer) proofServerRundeFuerTest() {
	vorher := proofServerZuletztOkUnix.Load()
	defer proofServerZuletztOkUnix.Store(vorher)
	a.proofServerStatusRunde()
}

// kernOrdner: die Pakete des Kerns (AGENTS.md), von diesem Ordner aus.
var kernOrdner = []string{".", "../mpc", "../wal", "../bereiche", "../secp", "../../../cmd/aequitasd"}

// Quelltext-Wache: im ganzen Kern geht kein Rumpf einer HTTP-Antwort
// (resp.Body, res.Body) ungebremst in io.ReadAll, ioutil.ReadAll,
// json.NewDecoder oder io.Copy. Eine neue Stelle muss antwortLesen,
// antwortDekodieren oder io.LimitReader nehmen.
func TestAntwortGrenze_KeinUngebremstesLesen(t *testing.T) {
	for _, ordner := range kernOrdner {
		dateien, err := filepath.Glob(filepath.Join(ordner, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		if len(dateien) == 0 {
			t.Fatalf("keine Go-Dateien in %s", ordner)
		}
		for _, datei := range dateien {
			if strings.HasSuffix(datei, "_test.go") {
				continue
			}
			for _, f := range ungebremsteLeser(t, datei) {
				t.Errorf("Antwortrumpf ohne Grenze gelesen: %s", f)
			}
		}
	}
}

// Die Wache selbst: jede der vier Formen wird gefunden, die begrenzten
// Formen nicht.
func TestAntwortGrenze_WacheFindetJedeForm(t *testing.T) {
	datei := filepath.Join(t.TempDir(), "probe.go")
	quelle := `package probe

func f() {
	io.ReadAll(resp.Body)
	ioutil.ReadAll(res.Body)
	json.NewDecoder(resp.Body).Decode(&v)
	io.Copy(io.Discard, resp.Body)
	io.ReadAll(io.LimitReader(resp.Body, 1))
	json.NewDecoder(bytes.NewReader(body)).Decode(&v)
	io.Copy(io.Discard, io.LimitReader(res.Body, 1))
	antwortLesen(resp.Body, 1)
}
`
	if err := os.WriteFile(datei, []byte(quelle), 0o600); err != nil {
		t.Fatal(err)
	}
	if funde := ungebremsteLeser(t, datei); len(funde) != 4 {
		t.Fatalf("erwartet 4 Funde, bekommen %d: %v", len(funde), funde)
	}
}

// ungebremsteLeser meldet die Aufrufe in datei, die einen Antwortrumpf ohne
// Grenze lesen.
func ungebremsteLeser(t *testing.T, datei string) []string {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, datei, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var funde []string
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		fn, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		pkg, ok := fn.X.(*ast.Ident)
		if !ok {
			return true
		}
		var arg ast.Expr
		switch {
		case (pkg.Name == "io" || pkg.Name == "ioutil") && fn.Sel.Name == "ReadAll" && len(call.Args) == 1,
			pkg.Name == "json" && fn.Sel.Name == "NewDecoder" && len(call.Args) == 1:
			arg = call.Args[0]
		case pkg.Name == "io" && fn.Sel.Name == "Copy" && len(call.Args) == 2:
			arg = call.Args[1]
		default:
			return true
		}
		if sel, ok := arg.(*ast.SelectorExpr); ok && sel.Sel.Name == "Body" {
			if x, ok := sel.X.(*ast.Ident); ok && (x.Name == "resp" || x.Name == "res") {
				funde = append(funde, fset.Position(call.Pos()).String())
			}
		}
		return true
	})
	return funde
}
