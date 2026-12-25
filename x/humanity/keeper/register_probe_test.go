package keeper

import "fmt"

// Jeder Test dieses Pakets, der eines dieser Register nach den Regeln aendert,
// prueft nebenbei, dass ein Knoten es nach einem Neustart byte-gleich wieder
// lesen kann (OFFEN Nr. 208). Ein Register, das die Regeln erzeugen und das
// Lesen abweist, hielte den Knoten beim naechsten Start an.
var registerLeser = map[string]func(string) (string, error){
	satzKonfigSchluessel: func(s string) (string, error) {
		r, err := satzPlanLesen(s)
		return r.kodiert(), err
	},
	verifierKonfigSchluessel:      registerRundweg(verifierRegisterLesen),
	umzugKonfigSchluessel:         registerRundweg(umzugRegisterLesen),
	mitbestimmungKonfigSchluessel: registerRundweg(mitbestimmungRegisterLesen),
	offlineKonfigSchluessel:       registerRundweg(offlineRegisterLesen),
	quantenGeldKonfigSchluessel:   registerRundweg(quantenGeldRegisterLesen),
}

func registerRundweg[R interface{ kodiert() string }](lesen func(string) (R, error)) func(string) (string, error) {
	return func(s string) (string, error) {
		r, err := lesen(s)
		if err != nil {
			return "", err
		}
		return r.kodiert(), nil
	}
}

func init() {
	registerSetzenProbe = func(schluessel, kodiert string) {
		g, err := registerLeser[schluessel](kodiert)
		if err != nil {
			panic(fmt.Sprintf("%s: gesetzt, aber nach dem naechsten Start nicht lesbar: %v", schluessel, err))
		}
		if g != kodiert {
			panic(schluessel + ": gelesen anders als gesetzt")
		}
	}
}
