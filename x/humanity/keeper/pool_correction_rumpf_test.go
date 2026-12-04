package keeper

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Missbrauch: ein Rumpf ueber der Grenze wird nicht gelesen, auch wenn er
// gueltiges JSON ist. Ohne Grenze kaeme die Anfrage bis zur Pruefung des
// Bestaetigungsworts.
func TestPoolCorrection_RumpfUeberGrenze(t *testing.T) {
	t.Setenv("ALLOW_POOL_CORRECTION", "true")
	rumpf := `{"confirm":"falsch","x":"` + strings.Repeat("a", poolCorrectionRumpfGrenze) + `"}`
	req := httptest.NewRequest(http.MethodPost, "/api/admin/pool-correction", strings.NewReader(rumpf))
	req.RemoteAddr = "127.0.0.1:4000"
	rec := httptest.NewRecorder()
	(&APIServer{}).handlePoolCorrection(rec, req)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "unlesbarer Rumpf") {
		t.Fatalf("Rumpf ueber der Grenze: %d %s", rec.Code, rec.Body.String())
	}

	klein := httptest.NewRequest(http.MethodPost, "/api/admin/pool-correction", strings.NewReader(`{"confirm":"falsch"}`))
	klein.RemoteAddr = "127.0.0.1:4000"
	rec = httptest.NewRecorder()
	(&APIServer{}).handlePoolCorrection(rec, klein)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "confirm muss") {
		t.Fatalf("kleiner Rumpf: %d %s", rec.Code, rec.Body.String())
	}
}
