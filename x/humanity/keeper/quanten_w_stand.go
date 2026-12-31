package keeper

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"sync"
	"time"
)

// GET /api/quanten-w/stand: der oeffentliche Ueberblick ueber Variante W/S
// fuer Website und App -- wie viele Noten und Token leben, wie viele beendet
// sind (eingeloest, tot, abgelaufen, Urteil offen) und die zuletzt beendeten. Nur Lesen,
// nichts Geheimes (dasselbe steht einzeln in /api/quanten-w/note).
//
// Grenzen: lesenBegrenzt je Absender; die Antwort wird hoechstens alle
// quantenWStandFrische neu gerechnet (die Zaehlung laeuft ueber das ganze
// Register unter cs.mu.RLock, also nie je Anfrage); "zuletzt" hat hoechstens
// quantenWStandZuletzt Eintraege.
const (
	quantenWStandFrische = 15 * time.Second
	quantenWStandZuletzt = 5
)

type quantenWStandEnde struct {
	K      string `json:"k"`
	Urteil string `json:"urteil"`
	Ende   int64  `json:"ende"`
}

type quantenWStandAntwort struct {
	Aktiv       bool                `json:"aktiv"`
	NotenW      int                 `json:"noten_w"`
	TokenS      int                 `json:"token_s"`
	TokenMax    int                 `json:"token_max"`
	Beendet     int                 `json:"beendet"`
	Eingeloest  int                 `json:"eingeloest"`
	Tot         int                 `json:"tot"`
	Abgelaufen  int                 `json:"abgelaufen"`
	Zurueck     int                 `json:"zurueck,omitempty"` // verspaetete Zahlungen (quanten_s_zahlung_buchen.go)
	UrteilOffen int                 `json:"urteil_offen"`
	TopfMikro   int64               `json:"topf_mikro"`
	Zuletzt     []quantenWStandEnde `json:"zuletzt"`
	Stand       int64               `json:"stand"`
}

var quantenWStandZwischen struct {
	sync.Mutex
	cs      *ChainState // fuer welchen Zustand (Tests haben mehrere)
	zeit    time.Time
	antwort *quantenWStandAntwort
}

// quantenWStandRechnen zaehlt das Register (unter RLock, wie quantenWNoteAnsicht).
// topfVorab liest der Aufrufer vor der Sperre mit kontostandVorLesen. nil
// heisst: Der Stand des Topfs fehlt (quantenWMikroAnsichtLocked); dann gibt
// es keine Antwort statt einer falschen.
func (cs *ChainState) quantenWStandRechnen(jetzt time.Time, topfVorab kontostandVorab) *quantenWStandAntwort {
	cs.mu.RLock()
	defer cs.mu.RUnlock()
	reg := cs.quantenWJetzt()
	topf, err := cs.quantenWMikroAnsichtLocked(quantenWTopfAddr, topfVorab)
	if err != nil {
		return nil
	}
	a := &quantenWStandAntwort{
		Aktiv:     quantenWAktiv(jetzt.Unix()),
		NotenW:    reg.Noten.zahl(),
		TokenS:    reg.Token.zahl(),
		TokenMax:  reg.tokenMax(jetzt.Unix()),
		Beendet:   reg.Tote.zahl(),
		TopfMikro: topf,
		Zuletzt:   []quantenWStandEnde{},
		Stand:     jetzt.Unix(),
	}
	alle := make([]quantenWStandEnde, 0, reg.Tote.zahl())
	for k, en := range reg.Tote.alle() {
		switch {
		case en.Urteil == "":
			a.UrteilOffen++
			continue
		case en.Urteil == quantenWUrteilEingeloest:
			a.Eingeloest++
		case en.Urteil == quantenWUrteilTot:
			a.Tot++
		case en.Urteil == quantenWUrteilAbgelaufen:
			a.Abgelaufen++
		case en.Urteil == quantenWUrteilZurueck:
			a.Zurueck++
		default:
			// Unbekanntes Urteil: nicht als Erfolg zaehlen und nicht zeigen.
			a.UrteilOffen++
			continue
		}
		alle = append(alle, quantenWStandEnde{K: k, Urteil: en.Urteil, Ende: en.Ende})
	}
	sort.Slice(alle, func(i, j int) bool {
		if alle[i].Ende != alle[j].Ende {
			return alle[i].Ende > alle[j].Ende
		}
		return alle[i].K < alle[j].K
	})
	if len(alle) > quantenWStandZuletzt {
		alle = alle[:quantenWStandZuletzt]
	}
	a.Zuletzt = append(a.Zuletzt, alle...)
	return a
}

// quantenWStand: die zwischengespeicherte Antwort, hoechstens quantenWStandFrische alt.
// Ist sie aelter, liest kontostandVorLesen den Stand des Topfs, wenn sein
// Konto nicht im Speicher steht, vor beiden Sperren (der des
// Zwischenspeichers und cs.mu): Eine langsame Abfrage haelt so weder einen
// Block noch andere Anfragen auf. Ist der Topf nicht zu lesen, gibt es nil,
// und der Zwischenspeicher bleibt, wie er ist.
func (cs *ChainState) quantenWStand(ctx context.Context, jetzt time.Time) *quantenWStandAntwort {
	if a := quantenWStandFrisch(cs, jetzt); a != nil {
		return a
	}
	topfVorab, err := cs.kontostandVorLesen(ctx, quantenWTopfAddr)
	if err != nil {
		return nil
	}
	return cs.quantenWStandMitVorab(jetzt, topfVorab)
}

// quantenWStandMitVorab: der Teil von quantenWStand nach dem Vorlesen, unter
// der Sperre des Zwischenspeichers. Hat eine andere Anfrage ihn inzwischen
// erneuert, gilt ihre Antwort; sonst rechnet quantenWStandRechnen mit
// topfVorab. Gespeichert wird nur eine Antwort, nie nil.
func (cs *ChainState) quantenWStandMitVorab(jetzt time.Time, topfVorab kontostandVorab) *quantenWStandAntwort {
	z := &quantenWStandZwischen
	z.Lock()
	defer z.Unlock()
	if a := quantenWStandFrischLocked(cs, jetzt); a != nil {
		return a
	}
	a := cs.quantenWStandRechnen(jetzt, topfVorab)
	if a != nil {
		z.antwort, z.zeit, z.cs = a, jetzt, cs
	}
	return a
}

// quantenWStandFrisch: die zwischengespeicherte Antwort fuer cs, wenn sie
// hoechstens quantenWStandFrische alt ist, sonst nil.
func quantenWStandFrisch(cs *ChainState, jetzt time.Time) *quantenWStandAntwort {
	z := &quantenWStandZwischen
	z.Lock()
	defer z.Unlock()
	return quantenWStandFrischLocked(cs, jetzt)
}

// quantenWStandFrischLocked ist quantenWStandFrisch; der Aufrufer haelt die
// Sperre des Zwischenspeichers.
func quantenWStandFrischLocked(cs *ChainState, jetzt time.Time) *quantenWStandAntwort {
	z := &quantenWStandZwischen
	if z.antwort != nil && z.cs == cs && jetzt.Sub(z.zeit) >= 0 && jetzt.Sub(z.zeit) < quantenWStandFrische {
		return z.antwort
	}
	return nil
}

func (a *APIServer) handleQuantenWStand(w http.ResponseWriter, r *http.Request) {
	writeJSONCORS(w)
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		jsonError(w, "GET only", http.StatusMethodNotAllowed)
		return
	}
	antwort := a.state.quantenWStand(r.Context(), time.Now())
	if antwort == nil {
		jsonError(w, "status temporarily unavailable, please retry", http.StatusServiceUnavailable)
		return
	}
	json.NewEncoder(w).Encode(antwort)
}
