package keeper

import (
	"encoding/json"
	"net/http"
	"sort"
)

// GET /api/quanten-w/meine?wallet=0x...: welche Noten und Token im Register auf
// den Menschen hinter dieser Wallet zaehlen und welche Pfaender ihr zustehen. Damit
// findet ein neues oder neu eingerichtetes Geraet wieder, was es nicht mehr kennt
// (QA2): Endet ein Token, ohne dass er bezahlt hat, geht sein Wert an diesen
// Menschen zurueck (quanten_w_laufzeit.go); ein Pfand zahlt die Kette nur auf
// Anforderung mit seinem K aus (quanten_s_inhaberin_pfand.go).
//
// Nur Lesen, nichts Geheimes: Jedes K und jeder Ausgeber steht in den Bloecken,
// der Stand einzeln in /api/quanten-w/note. Die Wallet weist sich nicht aus.
//
// Zugeordnet wird wie beim Auszahlen: nach dem Nullifier des Menschen, ohne einen
// nach der Wallet. Nach einem Umzug steht also alles bei der neuen Wallet. Wer
// vor dem Stichtag der Wurzel je Eintrag ausgegeben hat, ist nicht gemerkt; solche
// Eintraege fehlen hier und laufen nicht ab.
//
// Grenzen: lesenBegrenzt je Absender; ist das Register leer, keine Abfrage der
// Datenbank, sonst eine mit Frist (nullifierVonVorLesen). Das Register ist ohne
// cs.mu lesbar. Ein Mensch hat hoechstens quantenWJeMenschHoechstens Eintraege;
// von den Pfaendern kommen hoechstens quantenWMeinePfaender, die aeltesten zuerst.
const quantenWMeinePfaender = 256

type quantenWMeinEintrag struct {
	K        string `json:"k"`
	Art      string `json:"art"` // "w" Note, "s" Token
	ProbeArt int    `json:"probe_art,omitempty"`
	Deckung  int64  `json:"deckung,omitempty"` // nur Token
	LaeuftAb int64  `json:"laeuft_ab"`
	// Vorgelegt: Mit diesem Token fuer Zahlungen ist gerade eine Zahlung vorgelegt.
	Vorgelegt bool `json:"vorgelegt,omitempty"`
}

type quantenWMeinPfand struct {
	K      string `json:"k"`
	Betrag int64  `json:"betrag"`
	// ZurueckNach: erst danach zahlt die Kette es zurueck; 0 = der Token laeuft noch.
	ZurueckNach int64 `json:"zurueck_nach,omitempty"`
}

type quantenWMeineAntwort struct {
	Wallet    string                `json:"wallet"`
	Eintraege []quantenWMeinEintrag `json:"eintraege"`
	Pfaender  []quantenWMeinPfand   `json:"pfaender"`
	// Mehr: Es gibt mehr Pfaender, als hier stehen.
	Mehr bool `json:"mehr,omitempty"`
}

// quantenWMeine: die Antwort fuer eine kanonische Wallet. ok=false: Wer der
// Mensch hinter der Wallet ist, laesst sich gerade nicht sagen (Zustand nicht
// lesbar oder nicht eindeutig); dann gibt es keine Antwort statt einer, in der
// etwas fehlt.
func (cs *ChainState) quantenWMeine(wallet string) (antwort *quantenWMeineAntwort, ok bool) {
	a := &quantenWMeineAntwort{Wallet: wallet, Eintraege: []quantenWMeinEintrag{}, Pfaender: []quantenWMeinPfand{}}
	reg := cs.quantenWJetzt()
	if reg.Noten.zahl() == 0 && reg.Token.zahl() == 0 && reg.IPfand.zahl() == 0 {
		return a, true
	}
	n, mehrere, err := cs.nullifierVonVorLesen(wallet)
	if err != nil {
		return nil, false
	}
	mensch, ok := quantenWMenschZu(wallet, n, mehrere)
	if !ok {
		return nil, false
	}
	for m, auszug := range reg.Noten.auszuege(quantenWNotenAuszug) {
		if auszug.namen[mensch] == 0 {
			continue
		}
		for k, e := range m {
			if e.Mensch == mensch {
				a.Eintraege = append(a.Eintraege, quantenWMeinEintrag{K: k, Art: "w", LaeuftAb: quantenWLaeuftAb(e.Mensch, e.Zeit)})
			}
		}
	}
	for m, auszug := range reg.Token.auszuege(quantenWTokenAuszug) {
		if auszug.namen[mensch] == 0 {
			continue
		}
		for k, e := range m {
			if e.Mensch == mensch {
				a.Eintraege = append(a.Eintraege, quantenWMeinEintrag{K: k, Art: "s", ProbeArt: e.token.ProbeArt, Deckung: e.token.Deckung,
					LaeuftAb: quantenWLaeuftAb(e.Mensch, e.Zeit), Vorgelegt: e.token.Vorlage != nil})
			}
		}
	}
	for k, p := range reg.IPfand.alle() {
		if (p.N != "" && p.N == n) || (p.N == "" && p.Konto == wallet) {
			e := quantenWMeinPfand{K: k, Betrag: p.Betrag}
			if p.Ende != 0 {
				e.ZurueckNach = sattAdd(p.Ende, quantenSNachweisFrist)
			}
			a.Pfaender = append(a.Pfaender, e)
		}
	}
	sort.Slice(a.Eintraege, func(i, j int) bool {
		x, y := a.Eintraege[i], a.Eintraege[j]
		return x.LaeuftAb < y.LaeuftAb || (x.LaeuftAb == y.LaeuftAb && x.K < y.K)
	})
	// Zuerst, was schon zurueckkann, dann was noch laeuft (0).
	sort.Slice(a.Pfaender, func(i, j int) bool {
		x, y := a.Pfaender[i], a.Pfaender[j]
		if (x.ZurueckNach == 0) != (y.ZurueckNach == 0) {
			return y.ZurueckNach == 0
		}
		return x.ZurueckNach < y.ZurueckNach || (x.ZurueckNach == y.ZurueckNach && x.K < y.K)
	})
	if len(a.Pfaender) > quantenWMeinePfaender {
		a.Pfaender, a.Mehr = a.Pfaender[:quantenWMeinePfaender], true
	}
	return a, true
}

func (a *APIServer) handleQuantenWMeine(w http.ResponseWriter, r *http.Request) {
	writeJSONCORS(w)
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		jsonError(w, "GET only", http.StatusMethodNotAllowed)
		return
	}
	wallet, ok := lesbareAdresse(r.URL.Query().Get("wallet"))
	if !ok {
		jsonError(w, "wallet: 0x and 40 hex characters", http.StatusBadRequest)
		return
	}
	antwort, ok := a.state.quantenWMeine(wallet)
	if !ok {
		jsonError(w, "owner data temporarily unavailable, please retry", http.StatusServiceUnavailable)
		return
	}
	json.NewEncoder(w).Encode(antwort)
}
