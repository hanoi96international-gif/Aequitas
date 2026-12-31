package keeper

// STICHTAGE DES QUANTENGELDS NACH DER BLOCKZEIT (Befund der Pruefung vom 26.11.2026)
//
// Jede W-Transaktion rechnet mit ihrer Buchzeit (quantenWBuchZeit): BuchAt,
// die Zeit der Annahme, darf bis quantenWBuchSpiel (gut 7 Tage) vor dem Block
// liegen. Ob die Pfaender gelten, entschied darum die Buchzeit. Ein
// Blockerzeuger, der eine Bindung NACH dem Stichtag in einen Block schreibt,
// ihr aber eine Buchzeit VOR dem Stichtag gibt, haette die Regeln der
// Pfaender umgangen: Bindung ohne Pfand der Inhaberin (P3), Einloesen ohne
// Nachweis-Eintrag (P4), Melden ohne Pfand (P2).
//
// Darum, wie beim Wechsel der Chain-ID (chain_id_wechsel.go):
//   - Nachspielen (quantenWBuchZeit): eine W-Transaktion mit Buchzeit vor
//     dem Stichtag gehoert in einen Block vor dem Stichtag. Sonst ist der
//     Block falsch.
//   - Erzeuger (auftragsFenster): waehlt fuer sie eine Blockzeit vor dem
//     Stichtag.
//   - Annahme: quantenWStichtagPause vor dem Stichtag nimmt der Knoten keine
//     W-Transaktion an (wiederholbar, 503). Was davor angenommen wurde, steht
//     lange vor dem Stichtag in einem Block.
//
// Dieselbe Grenze gilt fuer den Stichtag der Wurzel je Eintrag
// (quanten_w_wurzel.go): Zurueckdatiert entstuende sonst nach ihm noch eine Note
// oder ein Token ohne Menschen, solange das Register leer oder im alten Format
// ist. Fuer solche Eintraege gibt es keine Grenze je Mensch und keine Laufzeit
// (quanten_w_mensch.go, quanten_w_laufzeit.go); sie belegten ihren Platz fuer immer.
//
// Und fuer den Stichtag der Token fuer Zahlungen (quanten_s_zahlung.go): Zurueckdatiert
// naehme sonst nach ihm noch eine andere Transaktion das K eines solchen Tokens.
//
// GRENZE: Verglichen wird mit der Zeit des Blocks. Die waehlt der Erzeuger, bis
// zeitstempelRueckToleranz (120 s) vor dem juengsten Elternblock, und die Eltern
// waehlt er auch. Kurz nach einem Stichtag kann er also noch einen Block mit einer
// Zeit davor schreiben, bis die Finalitaet ueber solche Eltern hinweg ist
// (isFinalityViolation). Beim Umstellen wird das Register darum auch danach
// angesehen (UMSTELLUNG.md, QK1d).
//
// Solange ein Stichtag schlaeft (math.MaxInt64), aendert er nichts: kein
// Block, keine StateRoot, keine Annahme. Fuer "Los behalten" (P2a, Stichtag
// 27.11.2026 07:00 UTC, schon ausgerollt) gilt das bewusst NICHT: eine
// Regelaenderung dort braeuchte einen eigenen Stichtag, und seit dem Nachweis
// ohne Strafe der Gelosten haengt am Los kein Geld mehr.

import (
	"fmt"
	"math"
)

// quantenWStichtagPause: so lange vor einem solchen Stichtag nimmt der Knoten
// keine W-Transaktion an.
const quantenWStichtagPause int64 = 300

// quantenWStichtage: die Stichtage, ueber die hinweg keine W-Transaktion
// zurueckdatiert sein darf; math.MaxInt64 = schlaeft.
func quantenWStichtage() [3]int64 {
	return [3]int64{quantenSPfaenderAb(), quantenWJeEintragAb(), quantenSZahlungAb()}
}

// quantenWStichtagGrenzeOk: liegen Buchzeit und Blockzeit auf derselben Seite
// jedes Stichtags? Nur "Buchzeit davor, Block danach" ist falsch
// (eine Buchzeit bis 60 s nach dem Block laesst quantenWBuchZeit zu; sie
// gilt dann schon als danach, und das ist der echte Zeitpunkt der Annahme).
func quantenWStichtagGrenzeOk(buchAt, blockZeit int64) bool {
	for _, ab := range quantenWStichtage() {
		if ab != math.MaxInt64 && buchAt < ab && blockZeit >= ab {
			return false
		}
	}
	return true
}

// quantenWStichtagFenster: fuer den Erzeuger -- die Blockzeiten, zu denen die
// Grenze haelt (auftragsFenster).
func quantenWStichtagFenster(tx *Transaction, f *zeitFenster) {
	for _, ab := range quantenWStichtage() {
		if ab != math.MaxInt64 && tx.BuchAt < ab {
			f.eng(math.MinInt64, ab-1)
		}
	}
}

// quantenWStichtagPausePruefen: bei der Annahme (jetzt = BuchAt).
func quantenWStichtagPausePruefen(jetzt int64) error {
	for _, ab := range quantenWStichtage() {
		if ab != math.MaxInt64 && jetzt < ab && jetzt >= sattAdd(ab, -quantenWStichtagPause) {
			return fmt.Errorf("%w: neue Regeln des Quantengelds gelten ab %d -- W-Transaktionen danach wieder", ErrAnnahmePausiert, ab)
		}
	}
	return nil
}
