package keeper

// QK3b: TOKEN FUER ZAHLUNGEN (schlafend)
//
// Spezifikation: forschung/quantengeld/s_zahlung.py; Einordnung:
// forschung/quantengeld/UMSTELLUNG.md, 3.4.
//
// Ein solcher Token steht im selben Register und kommt mit derselben
// Transaktion quanten_w_s_ausgeben wie die uebrigen S-Token, mit probe_art 3:
// keine Stichprobe. Er nennt weder Annahmestellen noch Stichproben. Wen er
// bezahlt und mit welchem Betrag, sagt erst eine Vorlage der Inhaberin; geprueft
// werden dann alle Stellen in einer Transaktion (quanten_s_zahlung_buchen.go).
//
// Binden, Waehlen, Anmelden, Offenlegen und die Frist der bisherigen Token weist
// die Kette bei ihm ab.
//
// WAS BEI DER AUSGABE GILT
//   - Alles, was fuer jeden S-Token gilt: Deckung, Unterschrift des Ausgebers,
//     Bestaetigungen aller Validatoren, Grenzen je Mensch und im Register.
//     Ausgeber und Validatoren unterschreiben die Art mit ("|probe:3"); eine
//     Bestaetigung fuer eine andere Art gilt also nicht.
//   - Genug Stellen fuer die Pruefgroesse der Kette (quantenWKNote), und so
//     wenige, dass alle Werte in eine Transaktion passen.
//   - Nur Weg A: kein bestelltes und kein vorgemerktes K.
//   - Der Mensch hinter dem Ausgeber ist bekannt, denn an ihn geht der Wert
//     zurueck, wenn nichts daraus wird. Darum gibt es diese Token fruehestens mit
//     der Wurzel je Eintrag (quanten_w_wurzel.go).
//   - Inhaberin ist der Ausgeber selbst. Gehoerte der Token jemand anderem,
//     genuegte ein Validator mit falschen Ergebnissen, damit die Zahlung
//     durchfaellt und der Wert beim Ausgeber landet.
//   - K gehoert dem Ausgeber: Es kommt aus seiner Wallet und einer Zufallszahl,
//     die er bei der Ausgabe nennt (quantenSZahlungK). Wer K vorher sieht, kann es
//     weder ausgeben noch bestellen. K beginnt mit einer Kennung, die ab dem
//     Stichtag nichts anderes haben darf.
//   - Die Ausgabe folgt hoechstens eine Stunde nach der unterschriebenen Zeit, und
//     die Buchzeit liegt hoechstens zwei Minuten vor dem Block. Darum vergisst die
//     Kette einen beendeten Token nach gut zwei Stunden statt nach gut acht Tagen
//     (quantenWBehaltenFuer), und der Mensch hat den Platz fuer die naechste
//     Zahlung frueher wieder frei. Dass K auch mit zurueckgestellter Blockzeit nicht
//     wiederkommt, haelt quanten_w_vergessen.go fest.

import (
	"crypto/sha256"
	"encoding/hex"
	"math"
	"strings"
	"sync/atomic"
)

const (
	// quantenSZahlungAbUnix: Stichtag, math.MaxInt64 = schlafend.
	quantenSZahlungAbUnix int64 = math.MaxInt64

	quantenSProbeKeine = 3 // QuantenWAngaben.ProbeArt und quantenSToken.ProbeArt

	// quantenSZahlungStellen: der groesste Eintrag der Tabelle bei 2 % Toleranz.
	// Je Stelle braucht die Offenlegung 34 Zeichen, zusammen 59 KiB; die
	// Weiterleitung an den Leiter nimmt 64 (zumLeiterRumpfHoechstens). Mit mehr
	// Toleranz geht es nur, wenn wenige Validatoren luegen duerfen: bei 3 aus 5
	// hoechstens 2 %.
	quantenSZahlungStellen = 1760

	quantenSZahlungKVorn = "7a61686c" // Kennung in K ("zahl")

	// quantenSZahlungAlt: so alt darf die unterschriebene Zeit der Ausgabe sein.
	// quantenSZahlungBehalten: danach nimmt kein Block dieselbe Ausgabe mehr an,
	// mit einer Stunde Abstand.
	quantenSZahlungAlt      int64 = 3600
	quantenSZahlungBehalten       = quantenSZahlungAlt + quantenWVoraus + quantenSBestellBuchSpiel + 3600
)

// quantenSZahlungAbOverride: nur fuer Tests (0 = Konstante gilt).
var quantenSZahlungAbOverride atomic.Int64

func quantenSZahlungAb() int64 {
	if v := quantenSZahlungAbOverride.Load(); v != 0 {
		return v
	}
	return quantenSZahlungAbUnix
}

func quantenSZahlungAktiv(t int64) bool {
	return t >= quantenSZahlungAb() && quantenWJeEintragAktiv(t)
}

func quantenSZahlungStatus(m map[string]interface{}) {
	if ab := quantenSZahlungAb(); ab != math.MaxInt64 {
		m["zahlung_ab"] = ab
	}
}

func (e *quantenSToken) zahlung() bool { return e.ProbeArt == quantenSProbeKeine }

// quantenSZahlungK: das K eines Tokens fuer Zahlungen. zufall: 64 Hex-Zeichen.
func quantenSZahlungK(wallet, zufall string) string {
	h := sha256.Sum256([]byte("aequitas-quanten-s-zahlung-k-v1|" + wallet + "|" + zufall))
	return quantenSZahlungKVorn + hex.EncodeToString(h[:28])
}

func istQuantenSZahlungAusgabe(tx *Transaction) bool {
	return tx.Type == quantenWSAusgebenTxArt && tx.QuantenW != nil && tx.QuantenW.ProbeArt == quantenSProbeKeine
}

// quantenSZahlungKFremd: Will etwas anderes als ein Token fuer Zahlungen ein K mit
// deren Kennung belegen? Das geht ab dem Stichtag nicht mehr, auch nicht mit einer
// frueher unterschriebenen Zeit.
func quantenSZahlungKFremd(tx *Transaction, blockZeit int64) bool {
	return quantenWBelegtK(tx.Type) && quantenSZahlungKKurz(tx.QuantenW.K, max(tx.DistributionAt, blockZeit)) && !istQuantenSZahlungAusgabe(tx)
}

// quantenSZahlungKKurz: Gehoert K, ausgegeben um zeit, sicher zu einem Token fuer
// Zahlungen?
func quantenSZahlungKKurz(K string, zeit int64) bool {
	return strings.HasPrefix(K, quantenSZahlungKVorn) && zeit >= quantenSZahlungAb()
}

// quantenWBehaltenFuer: so lange merkt sich die Kette, dass K beendet ist, und so
// lange haelt ein Validator hoechstens etwas dazu.
func quantenWBehaltenFuer(K string, ausgegeben int64) int64 {
	if quantenSZahlungKKurz(K, ausgegeben) {
		return quantenSZahlungBehalten
	}
	return quantenWToteBehalten
}

func quantenSZahlungGroesse(n, tol, t, v int) bool {
	k := quantenWKNote(tol, t, v)
	return k > 0 && n >= k && n <= quantenSZahlungStellen
}

// quantenSZahlungAusgabe: was bei der Ausgabe nur fuer diese Token gilt. zeit: die
// fruehere von Blockzeit und unterschriebener Zeit. Beide liegen ab dem Stichtag,
// sonst gehoerte K nicht sicher zu diesen Token (quantenSZahlungKKurz).
func quantenSZahlungAusgabe(q *QuantenWAngaben, wallet string, reg *quantenWRegister, zeit int64) quantenWBescheid {
	switch {
	case !quantenSZahlungAktiv(zeit):
		return quantenWBefund("quanten_s_zahlung_inaktiv", "Token fuer Zahlungen sind noch nicht aktiv")
	case len(q.Annahme) != 0 || len(q.Proben) != 0:
		return quantenWBefund("quanten_w_form", "Ein Token fuer Zahlungen hat keine Annahmestellen und keine Stichproben")
	case q.Inhaber != wallet:
		return quantenWBefund("quanten_w_form", "Inhaberin ist nicht der Ausgeber")
	case !istHash64(q.KZufall) || q.K != quantenSZahlungK(wallet, q.KZufall):
		return quantenWBefund("quanten_w_form", "%s kommt nicht aus der Wallet des Ausgebers und k_zufall", q.K[:12])
	case reg.Best[q.K] != nil || reg.S3[q.K] != nil:
		return quantenWBefund("quanten_w_form", "%s ist bestellt oder vorgemerkt", q.K[:12])
	case !quantenSZahlungGroesse(q.N, q.Tol, q.T, len(q.Validatoren)):
		return quantenWBefund("quanten_w_form", "n = %d: mindestens %d und hoechstens %d", q.N, quantenWKNote(q.Tol, q.T, len(q.Validatoren)), quantenSZahlungStellen)
	}
	return quantenWBescheid{}
}

// zahlungGueltig: So kann ein solcher Token im Register stehen. Ohne Bindung gibt es
// weder Wahl noch Anmeldung, ohne Pulse keine Leitung; das prueft quantenWSTokenLesen
// bei jedem Token.
func (f *quantenWSTokenForm) zahlungGueltig() bool {
	return quantenSZahlungKKurz(f.K, f.Zeit) && f.Mensch != "" && f.Proben == [2]string{} && f.Stellen == [2]string{} &&
		f.D == "" && f.Fehl == 0 && f.Pulse == "" && quantenSZahlungGroesse(f.N, f.Tol, f.T, f.NVal) &&
		(f.Vorlage == nil || f.Vorlage.gueltig() && f.Vorlage.Zeit <= quantenWLaeuftAb(f.Mensch, f.Zeit))
}

// quantenSZahlungAnsicht nimmt aus der Ansicht, was es bei diesen Token nicht gibt,
// und nennt die Vorlage: Die App erkennt daran eine, die nicht von ihr kommt.
func quantenSZahlungAnsicht(t *quantenSToken, ansicht map[string]interface{}) {
	if t.zahlung() {
		for _, feld := range []string{"stellen", "gebunden", "gewaehlt", "fehl", "pfand_bindung", "proben"} {
			delete(ansicht, feld)
		}
		if t.Vorlage != nil {
			ansicht["vorlage"], ansicht["vorlage_frist"] = *t.Vorlage, t.Vorlage.frist()
		}
	}
}
