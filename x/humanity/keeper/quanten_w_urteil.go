package keeper

// QUANTENGELD W UND S -- EINDEUTIGES URTEIL (DEZENTRAL.md 17, R10)
//
// BEFUND: Endet ein Token (eingeloest oder tot nach quantenWFehlMax falschen
// Vorlagen), legt die Kette ihn in beiden Faellen in Tote ab, und die
// oeffentliche Ansicht sagt fuer beide nur {"tot": true}. Das Urteil stand
// nur in der entscheidenden Transaktion (urteil "echt" mit wert_an der Stelle
// oder "abgewiesen" mit dem Wert ans Grundeinkommen). Die Werkzeuge
// schlossen deshalb aus der Zahl der Fehlversuche: nach 0 oder 1 kann ein
// verschwundener Token nur eingeloest sein -- beim letzten Versuch (2) nicht
// mehr, und dort meldeten sie gar nicht erst an. Ausserdem merkt sich die
// Kette einen Token nur, wenn er hoechstens quantenWToteBehalten nach der
// Ausgabe endet; spaeter verschwand er spurlos (dieselbe Ansicht wie "nie
// ausgegeben").
//
// AB DEM STICHTAG schreibt jeder Knoten beim Ende selbst, aus dem Block, den
// er nachrechnet: Urteil ("eingeloest", "tot", "abgelaufen",
// quanten_w_laufzeit.go, oder "zurueck", quanten_s_zahlung_buchen.go) und Zeit
// des Endes, im Eintrag unter Tote --
// immer, auch nach langer Laufzeit. Aufgeraeumt wird
// er quantenWBehaltenFuer nach dem spaeteren von Ausgabe und Ende. Vor dem
// Stichtag bleibt alles byte-gleich (die Felder fehlen, die StateRoot ist
// dieselbe). Konsensaenderung: ein aelterer Knoten rechnete nach dem
// Stichtag eine andere StateRoot -- darum der Stichtag und der Deploy-Waechter
// .github/neustart/quanten-urteil-nicht-verpasst.sh.

import (
	"math"
	"sync/atomic"
)

// STICHTAG DES EINDEUTIGEN URTEILS (Kettenregel). Als Zahl geschrieben, der
// Waechter liest sie; 9223372036854775807 = math.MaxInt64 = schlafend.
//
// Vom Betreiber am 21.11.2026 verlangt ("Stichtag muss sofort sein"). Der erste
// Stichtag (22.11.2026 09:30 UTC) wurde verpasst -- der Deploy wurde erst danach
// freigegeben, der Waechter hat ihn korrekt abgelehnt. Neu, nie rueckwirkend:
// 22.11.2026 13:00 UTC = 1795352400. Frueher ging nicht: CI, Merge und die CI des
// Deploys liegen davor, und der Deploy-Waechter
// (.github/neustart/quanten-urteil-nicht-verpasst.sh) verlangt beim Ausrollen
// mindestens 30 min Vorlauf. Einziger Validator im Hauptnetz ist C1; er
// bekommt die Regel mit diesem Deploy.
var (
	quantenWUrteilAbUnix int64 = 1795352400
)

// quantenWUrteilAbOverride: nur fuer Tests (0 = Stichtag oben).
var quantenWUrteilAbOverride atomic.Int64

func quantenWUrteilAb() int64 {
	if v := quantenWUrteilAbOverride.Load(); v != 0 {
		return v
	}
	return quantenWUrteilAbUnix
}

func quantenWUrteilAktiv(t int64) bool { return t >= quantenWUrteilAb() }

const (
	quantenWUrteilEingeloest = "eingeloest"
	quantenWUrteilTot        = "tot"
	quantenWUrteilAbgelaufen = "abgelaufen" // quanten_w_laufzeit.go
	quantenWUrteilZurueck    = "zurueck"    // verspaetete Zahlung (quanten_s_zahlung_buchen.go)
)

// quantenWTot: ein beendeter Token oder eine beendete Note. Zeit ist die
// Praege- bzw. Ausgabezeit. Ende und Urteil gibt es ab dem Stichtag, immer
// beide; davor 0 und "". Mensch: wie in der Note oder im Token
// (quanten_w_mensch.go).
type quantenWTot struct {
	Zeit   int64
	Ende   int64
	Urteil string
	Mensch string
}

// zuletzt: ab hier zaehlt, wie lange der Eintrag bleibt (quantenWBehaltenFuer).
func (t quantenWTot) zuletzt() int64 { return max(t.Zeit, t.Ende) }

// toteMerken: K endet im Block mit blockZeit (zeit = Praege- bzw.
// Ausgabezeit). Vor dem Stichtag wie bisher: nur gemerkt, wenn die Ausgabe
// hoechstens quantenWToteBehalten zurueckliegt, ohne Urteil.
func (r *quantenWRegister) toteMerken(k, mensch string, zeit, blockZeit int64, urteil string) {
	if quantenWUrteilAktiv(blockZeit) {
		r.Tote.setze(k, quantenWTot{Zeit: zeit, Ende: blockZeit, Urteil: urteil, Mensch: mensch})
		return
	}
	if zeit >= blockZeit-quantenWToteBehalten {
		r.Tote.setze(k, quantenWTot{Zeit: zeit, Mensch: mensch})
	}
}

// quantenWUrteilGueltig: was im Register stehen darf (Lesen, fail-closed).
// "abgelaufen" und "zurueck" gibt es nur mit Mensch, und den nur im Format ab dem Stichtag
// der Wurzel je Eintrag (menschenGueltig).
func quantenWUrteilGueltig(ende int64, urteil, mensch string) bool {
	switch urteil {
	case "":
		return ende == 0
	case quantenWUrteilEingeloest, quantenWUrteilTot:
		return ende > 0 && ende < math.MaxInt64
	case quantenWUrteilAbgelaufen, quantenWUrteilZurueck:
		return mensch != "" && ende > 0 && ende < math.MaxInt64
	}
	return false
}

// quantenWUrteilStatus: fuer /api/status (fehlt = schlafend).
func quantenWUrteilStatus(m map[string]interface{}) {
	if ab := quantenWUrteilAb(); ab != math.MaxInt64 {
		m["urteil_ab"] = ab
	}
}
