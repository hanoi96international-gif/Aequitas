package keeper

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"
)

// gemeinsameAntwort baut eine oeffentliche Auskunft einmal fuer alle, die
// gleichzeitig fragen (docs/OFFEN.md Nr. 161). Die Fristen der Abfragen begrenzen
// nicht alles: Ein Bau kann auf cs.mu warten oder auf eine Verbindung, auf der die
// Datenbank gar nicht mehr antwortet. Dann haengt nur der Bau, keine Anfrage.
type gemeinsameAntwort struct {
	mu     sync.Mutex
	laeuft *antwortBau
	offen  int // begonnene Bauten, die noch nicht fertig sind
}

// Nach bauAufgegeben beginnt neben einem haengenden Bau ein neuer: Sonst machte
// eine einzige tote Verbindung die Auskunft blind. Mehr als bauOffenMax haengen
// nie zugleich.
const (
	bauAufgegeben = time.Minute
	bauOffenMax   = 5
)

// antwortBau: ein Bau und seine Antwort, lesbar, sobald fertig geschlossen ist.
type antwortBau struct {
	beginn  time.Time
	fertig  chan struct{}
	antwort []byte // nil nach einer Panik oder wenn sie kein JSON ergibt
}

// holen liefert die Antwort des laufenden Baus; laeuft keiner oder haengt er
// laenger als bauAufgegeben, beginnt es einen.
// Es wartet bis frist nach dessen Beginn, nicht nach dem der Anfrage: Hinter
// einem Bau, der schon laenger haengt, wartet niemand mehr. nil, wenn bis dahin
// oder bis ctx endet nichts fertig ist. Der Bau selbst laeuft weiter.
func (g *gemeinsameAntwort) holen(ctx context.Context, was string, frist time.Duration, bauen func() map[string]interface{}) []byte {
	g.mu.Lock()
	b := g.laeuft
	if b == nil || time.Since(b.beginn) > bauAufgegeben && g.offen < bauOffenMax {
		neu := &antwortBau{beginn: time.Now(), fertig: make(chan struct{})}
		b, g.laeuft = neu, neu
		g.offen++
		SafeGoroutine(was, func() {
			defer func() {
				g.mu.Lock()
				g.offen--
				if g.laeuft == neu {
					g.laeuft = nil
				}
				g.mu.Unlock()
				close(neu.fertig)
			}()
			roh, err := json.Marshal(bauen())
			if err != nil {
				lesefehlerMelden(context.Background(), "[API] "+was+": answer", err)
				return
			}
			neu.antwort = append(roh, '\n')
		})
	}
	g.mu.Unlock()
	warten, abbruch := context.WithDeadline(ctx, b.beginn.Add(frist))
	defer abbruch()
	select {
	case <-b.fertig:
		return b.antwort
	case <-warten.Done():
		return nil
	}
}

// statusAntwortFrist, healthAntwortFrist: so lange nach dem Beginn eines Baus
// wartet eine Anfrage hoechstens. Laenger als die Fristen der Abfragen darin
// (statusMessFrist, healthLeseFrist), damit eine Antwort mit fehlenden Angaben
// noch ankommt; healthAntwortFrist kuerzer als die 5 s von deploy-c1.sh.
const (
	statusAntwortFrist = statusMessFrist + time.Second
	healthAntwortFrist = healthLeseFrist + time.Second
)

// handleStatus: /api/status. Ist die Antwort nicht rechtzeitig fertig, kommt der
// letzte gute Stand (status_ohne_sperre.go).
func (a *APIServer) handleStatus(w http.ResponseWriter, r *http.Request) {
	writeJSONCORS(w)
	if antwort := a.statusAntwort.holen(r.Context(), "api-status", statusAntwortFrist, a.statusBauen); antwort != nil {
		w.Write(antwort)
		return
	}
	json.NewEncoder(w).Encode(a.statusErsatz())
}

// statusErsatz: der letzte gute Stand mit aktueller Hoehe; ohne einen solchen
// (frisch gestartet) wenigstens Hoehe und Netzangaben.
func (a *APIServer) statusErsatz() map[string]interface{} {
	hoehe := a.blockchain.HeightSchnell()
	if alt, da := statusZwischenspeicher.holen(hoehe); da {
		return alt
	}
	return statusNotstand(hoehe)
}

// handleCombinedHealth: /api/health/combined. Ist der Bericht nicht rechtzeitig
// fertig, kommt 503 mit einem kurzen Bericht, der nicht gesund ist. Er traegt die
// Hoehe: Andere Knoten lesen sie hier (fetchAndSetSyncTarget) und hielten sich
// ohne sie fuer eingeholt.
func (a *APIServer) handleCombinedHealth(w http.ResponseWriter, r *http.Request) {
	writeJSONCORS(w)
	if antwort := a.healthAntwort.holen(r.Context(), "api-health", healthAntwortFrist, a.healthBauen); antwort != nil {
		w.Write(antwort)
		return
	}
	w.WriteHeader(http.StatusServiceUnavailable)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"chain": map[string]interface{}{
			"status":  "unhealthy",
			"healthy": false,
			"height":  a.blockchain.HeightSchnell(),
			"notes":   []string{"health report not ready in time (a state lock or the database is not answering) or it failed (see the node log); everything except height is unknown"},
		},
	})
}
