package keeper

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"net/http"
	"net/http/httptest"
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

// Quelltext-Wache: kein Rumpf einer HTTP-Antwort (resp.Body, res.Body) geht
// ungebremst in io.ReadAll oder json.NewDecoder. Eine neue Stelle muss
// antwortLesen/antwortDekodieren oder io.LimitReader nehmen.
func TestAntwortGrenze_KeinUngebremstesLesen(t *testing.T) {
	dateien, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	var funde []string
	for _, datei := range dateien {
		if strings.HasSuffix(datei, "_test.go") {
			continue
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, datei, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) != 1 {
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
			if !(pkg.Name == "io" && fn.Sel.Name == "ReadAll") && !(pkg.Name == "json" && fn.Sel.Name == "NewDecoder") {
				return true
			}
			arg, ok := call.Args[0].(*ast.SelectorExpr)
			if !ok || arg.Sel.Name != "Body" {
				return true
			}
			if x, ok := arg.X.(*ast.Ident); ok && (x.Name == "resp" || x.Name == "res") {
				funde = append(funde, fset.Position(call.Pos()).String())
			}
			return true
		})
	}
	for _, f := range funde {
		t.Errorf("Antwortrumpf ohne Grenze gelesen: %s", f)
	}
}
