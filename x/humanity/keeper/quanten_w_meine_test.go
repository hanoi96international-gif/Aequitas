package keeper

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

// GET /api/quanten-w/meine (quanten_w_meine.go): nur die eigenen Eintraege und
// Pfaender, nach dem Menschen und nicht nach der Wallet, und lieber keine Antwort
// als eine, in der etwas fehlt.

func meineAbfragen(t *testing.T, cs *ChainState, methode, wallet string) (int, quantenWMeineAntwort) {
	t.Helper()
	rec := httptest.NewRecorder()
	(&APIServer{state: cs}).handleQuantenWMeine(rec, httptest.NewRequest(methode, "/api/quanten-w/meine?wallet="+wallet, nil))
	var a quantenWMeineAntwort
	if rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &a); err != nil {
			t.Fatal(err)
		}
	}
	return rec.Code, a
}

func meineK(i int) string { return fmt.Sprintf("%064x", i) }

func meineTokenEintrag(mensch, inhaber string, zeit int64, probeArt int, vorlage bool) *quantenWSEintrag {
	e := &quantenWSEintrag{token: &quantenSToken{N: 8, Inhaber: inhaber, Deckung: 5_000_000, T: 1, NVal: 1, Tol: 2, C: -1, ProbeArt: probeArt}, Zeit: zeit, Mensch: mensch}
	if vorlage {
		e.token.Vorlage = &quantenSVorlage{}
	}
	return e
}

// meineSetzen: das Register ohne die Pruefungen der Buchung, nur zum Lesen.
func meineSetzen(cs *ChainState, f func(r *quantenWRegister)) {
	reg := neuesQuantenWRegister()
	f(reg)
	cs.quantenWReg.Store(&quantenWStand{reg: reg})
}

func TestQuantenWMeine_NurEigeneUndAuchNachEinemUmzug(t *testing.T) {
	cs := newTestState()
	alt, neu, fremd := distTestAddr(0x51), distTestAddr(0x52), distTestAddr(0x53)
	cs.nullifiers = map[string]string{"11": alt, "12": fremd}
	const z = int64(1_800_000_000)
	meineSetzen(cs, func(r *quantenWRegister) {
		r.Token.setze(meineK(3), meineTokenEintrag("11", alt, z+10, quantenSProbeKeine, true))
		r.Token.setze(meineK(1), meineTokenEintrag("11", fremd, z, 0, false))
		r.Token.setze(meineK(2), meineTokenEintrag("11", alt, z, quantenSProbeKeine, false))
		r.Token.setze(meineK(4), meineTokenEintrag("12", alt, z, 0, false)) // ein anderer Mensch gab ihn aus, alt haelt ihn nur
		r.Token.setze(meineK(5), meineTokenEintrag("", alt, z, 0, false))   // vor dem Stichtag: kein Mensch gemerkt
		r.Token.setze(meineK(6), meineTokenEintrag(alt, alt, z, 0, false))  // zaehlt fuer das Konto, nicht fuer Nullifier 11
		r.Noten.setze(meineK(7), &quantenWEintrag{note: &quantenWNote{}, Zeit: z - 5, Mensch: "11"})
		r.Noten.setze(meineK(8), &quantenWEintrag{note: &quantenWNote{}, Zeit: z, Mensch: "12"})
		r.IPfand.setze(meineK(21), quantenSIPfand{Betrag: 21, Konto: alt, N: "11"})
		r.IPfand.setze(meineK(22), quantenSIPfand{Betrag: 22, Konto: alt, N: "11", Ende: z + 9})
		r.IPfand.setze(meineK(23), quantenSIPfand{Betrag: 23, Konto: neu, N: "11", Ende: z})
		r.IPfand.setze(meineK(24), quantenSIPfand{Betrag: 24, Konto: alt, N: "12", Ende: z}) // gehoert dem Menschen 12
		r.IPfand.setze(meineK(25), quantenSIPfand{Betrag: 25, Konto: fremd, Ende: z})
		r.IPfand.setze(meineK(26), quantenSIPfand{Betrag: 26, Konto: alt, Ende: z + 1}) // ohne Nullifier gegeben
	})
	ab := func(zeit int64) int64 { return zeit + quantenWLaufzeit }
	eintraege := []quantenWMeinEintrag{
		{K: meineK(7), Art: "w", LaeuftAb: ab(z - 5)},
		{K: meineK(1), Art: "s", Deckung: 5_000_000, LaeuftAb: ab(z)},
		{K: meineK(2), Art: "s", ProbeArt: 3, Deckung: 5_000_000, LaeuftAb: ab(z)},
		{K: meineK(3), Art: "s", ProbeArt: 3, Deckung: 5_000_000, LaeuftAb: ab(z + 10), Vorgelegt: true},
	}
	frist := func(ende int64) int64 { return ende + quantenSNachweisFrist }
	pfaender := []quantenWMeinPfand{{meineK(23), 23, frist(z)}, {meineK(22), 22, frist(z + 9)}, {meineK(21), 21, 0}}
	mitKonto := []quantenWMeinPfand{pfaender[0], {meineK(26), 26, frist(z + 1)}, pfaender[1], pfaender[2]}

	code, a := meineAbfragen(t, cs, http.MethodGet, "0X"+alt[2:]) // andere Schreibweise
	if soll := (quantenWMeineAntwort{Wallet: alt, Eintraege: eintraege, Pfaender: mitKonto}); code != http.StatusOK || !reflect.DeepEqual(a, soll) {
		t.Fatalf("%d\n%+v\nerwartet\n%+v", code, a, soll)
	}
	// Umzug: Der Mensch hat jetzt die Wallet neu. Alles folgt ihm, ausser was er ohne Nullifier gab.
	cs.nullifiers["11"] = neu
	if code, a = meineAbfragen(t, cs, http.MethodGet, neu); code != http.StatusOK || !reflect.DeepEqual(a.Eintraege, eintraege) || !reflect.DeepEqual(a.Pfaender, pfaender) {
		t.Fatalf("nach dem Umzug: %d %+v", code, a)
	}
	// Die alte Wallet hat keinen Nullifier mehr: nur, was unter dem Konto selbst steht.
	if code, a = meineAbfragen(t, cs, http.MethodGet, alt); code != http.StatusOK || len(a.Eintraege) != 1 || a.Eintraege[0].K != meineK(6) || len(a.Pfaender) != 1 || a.Pfaender[0].K != meineK(26) {
		t.Fatalf("alte Wallet: %d %+v", code, a)
	}
}

// Kann der Knoten nicht sagen, wer hinter der Wallet steht, antwortet er 503
// und nicht mit einer Liste, die nach „nichts da“ aussieht.
func TestQuantenWMeine_LieberKeineAntwort(t *testing.T) {
	cs := newTestState()
	w := distTestAddr(0x61)
	voll := func(r *quantenWRegister) { r.Token.setze(meineK(1), meineTokenEintrag(w, w, 5, 0, false)) }
	for name, n := range map[string]map[string]string{
		"Wallet fehlt":        {"11": snapshotNullifierPlatzhalter},
		"zwei Nullifier":      {"11": w, "12": w},
		"Nullifier ohne Form": {"0x11": w},
	} {
		cs.nullifiers = n
		meineSetzen(cs, voll)
		if code, a := meineAbfragen(t, cs, http.MethodGet, w); code != http.StatusServiceUnavailable {
			t.Errorf("%s: %d %+v", name, code, a)
		}
		// Ein leeres Register: Da ist sicher nichts, auch ohne den Nullifier.
		meineSetzen(cs, func(*quantenWRegister) {})
		if code, a := meineAbfragen(t, cs, http.MethodGet, w); code != http.StatusOK || a.Eintraege == nil || a.Pfaender == nil || len(a.Eintraege)+len(a.Pfaender) != 0 {
			t.Errorf("%s, leeres Register: %d %+v", name, code, a)
		}
	}
	// Allein eine Note oder ein Pfand ist kein leeres Register.
	for i, f := range []func(r *quantenWRegister){
		func(r *quantenWRegister) {
			r.Noten.setze(meineK(1), &quantenWEintrag{note: &quantenWNote{}, Mensch: w})
		},
		func(r *quantenWRegister) { r.IPfand.setze(meineK(1), quantenSIPfand{Betrag: 1, Konto: w}) },
	} {
		cs.nullifiers = map[string]string{}
		meineSetzen(cs, f)
		if code, a := meineAbfragen(t, cs, http.MethodGet, w); code != http.StatusOK || len(a.Eintraege)+len(a.Pfaender) != 1 {
			t.Errorf("Register %d: %d %+v", i, code, a)
		}
	}
}

func TestQuantenWMeine_GrenzenUndForm(t *testing.T) {
	cs := newTestState()
	w := distTestAddr(0x71)
	meineSetzen(cs, func(r *quantenWRegister) {
		for i := range quantenWMeinePfaender + 1 {
			r.IPfand.setze(meineK(i), quantenSIPfand{Betrag: 1, Konto: w, Ende: int64(1000 - i)})
		}
	})
	code, a := meineAbfragen(t, cs, http.MethodGet, w)
	if code != http.StatusOK || !a.Mehr || len(a.Pfaender) != quantenWMeinePfaender || a.Pfaender[0].K != meineK(quantenWMeinePfaender) {
		t.Fatalf("%d, %d Pfaender, mehr %v", code, len(a.Pfaender), a.Mehr)
	}
	meineSetzen(cs, func(r *quantenWRegister) {
		for i := range quantenWMeinePfaender {
			r.IPfand.setze(meineK(i), quantenSIPfand{Betrag: 1, Konto: w})
		}
	})
	if _, a = meineAbfragen(t, cs, http.MethodGet, w); a.Mehr || len(a.Pfaender) != quantenWMeinePfaender {
		t.Fatalf("genau die Grenze: %d, mehr %v", len(a.Pfaender), a.Mehr)
	}
	for _, falsch := range []string{"", "0x", w[2:], w + "0", w[:41] + "g", "%27"} {
		if code, _ := meineAbfragen(t, cs, http.MethodGet, falsch); code != http.StatusBadRequest {
			t.Errorf("Wallet %q: %d", falsch, code)
		}
	}
	if code, _ := meineAbfragen(t, cs, http.MethodPost, w); code != http.StatusMethodNotAllowed {
		t.Errorf("POST: %d", code)
	}
}
