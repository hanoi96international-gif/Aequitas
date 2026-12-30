package keeper

// PFAND JE PRAEPARATORIN (P2, Plan Pfaender in forschung/quantengeld/DEZENTRAL.md;
// Spezifikation forschung/quantengeld/s_pfaender.py, Regeln R-P1 bis R-P3)
//
// Melden mit Pfand (R-P1) und das Los nur mit Pfand gelten ab dem eigenen
// Stichtag des Pfands je Praeparatorin (quantenSPraepPfandAbUnix, unten;
// heute schlafend). Die Rueckgabe (R-P3) nimmt die Kette schon ab dem
// Stichtag der Pfaender (quantenSPfaenderAbUnix, mit P3 und P4); solange P2
// schlaeft, liegt kein Pfand, und jede Rueckgabe wird abgewiesen.
//
//   - R-P1 Melden kostet quantenSPraepPfand (10 AEQ) von der Wallet in den
//     Pfandtopf (quantenWPfandAddr). Ohne Deckung: abgewiesen. Wer schon vor
//     dem Stichtag des Pfands gemeldet ist (ohne Pfand), legt es mit einem
//     neuen Melden nach; der Eintrag behaelt seine Meldezeit. Ins Los (Abbild
//     der Bestellung) kommt ab diesem Stichtag nur, wer ein Pfand liegen hat.
//   - R-P2 Das Pfand gehoert dem MENSCHEN: der Eintrag merkt sich den
//     Nullifier N der Wallet beim Melden. Die Rueckgabe geht an die Wallet,
//     der N DANN gehoert (nach einem Umzug die neue, nie die alte). Ein Mensch
//     hat hoechstens ein Pfand im Register (gleiches N). Ohne Nullifier
//     (Konto ohne Gesicht, kann nicht umziehen) geht es an das Konto selbst.
//   - R-P3 Zurueck (neue Art quanten_w_s_pfand_zurueck, ausloesen darf jeder,
//     ohne Unterschrift): fruehestens quantenSPraepHaltezeit (30 Tage) nach
//     der Abmeldung UND erst, wenn kein Token mehr laeuft, in dessen Los das
//     Konto steht, und die Nachweis-Frist jedes beendeten verstrichen ist
//     (P2a: Lose je Token) -- und keine offene Bestellung es gelost hat.
//     Sonst meldete sich ab, wer gerade mitgefaelscht hat, und holte das
//     Pfand vor dem Nachweis.
//
// Ein Eintrag mit Pfand wird nie aufgeraeumt (quantenSPraepAufraeumen); nach
// der Rueckgabe gilt fuer ihn der Nachlauf wie bisher.
//
// ZEIT: alle Bedingungen der Rueckgabe sind "fruehestens"; eine
// zurueckdatierte Buchzeit der Rueckgabe (quantenWBuchSpiel) macht sie nur
// strenger. Ihre Anfaenge sind aber selbst Buchzeiten: die Haltezeit beginnt
// bei der Abmeldung, die Nachweis-Frist beim Ende des Tokens. Beide darf ein
// Blockerzeuger bis quantenWBuchSpiel zurueckdatieren und die Frist so
// verkuerzen (Befund B1 in docs/OFFEN.md).
//
// GELD BLEIBT ERHALTEN (R-P6): Melden bucht Wallet -> Pfandtopf, Rueckgabe
// Pfandtopf -> Wallet des Menschen, je genau quantenSPraepPfand.
//
// SCHLAFEND, solange quantenSPraepPfandAbUnix MaxInt64 ist. Setzt die
// Pfaender und damit "Los behalten" (P2a) voraus: ohne Lose koennte kein
// Knoten R-P3 pruefen.

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
)

const (
	quantenSPfandZurueckTxArt = "quanten_w_s_pfand_zurueck"

	// 10 AEQ je Praeparatorin (Betreiber, 22.11.2026).
	quantenSPraepPfand int64 = 10_000_000
	// Zurueck fruehestens so lange nach der Abmeldung (Betreiber, 22.11.2026).
	quantenSPraepHaltezeit int64 = 30 * 86400
)

// STICHTAG DER PFAENDER (Kettenregel; P3 Pfand der Inhaberin, P4 Nachweis
// einer Faelschung). Gesetzt vom Betreiber am 26.11.2026: 27.11.2026
// 09:00 UTC, nach "Los behalten" (07:00 UTC) und nach App 1.32.0 (P5c).
// Das Pfand je Praeparatorin (P2) schaltet er NICHT ein -- es schlaeft
// hinter quantenSPraepPfandAbUnix. Nie rueckwirkend: der Deploy-Waechter
// .github/neustart/quanten-s-pfaender-nicht-verpasst.sh haelt jeden Wechsel
// an, der nicht mindestens 30 Minuten in der Zukunft liegt oder einen
// laufenden Stichtag aendern wuerde.
var quantenSPfaenderAbUnix int64 = 1795770000

// quantenSPfaenderAbOverride: nur fuer Tests (0 = Stichtag oben).
var quantenSPfaenderAbOverride atomic.Int64

func quantenSPfaenderAb() int64 {
	if v := quantenSPfaenderAbOverride.Load(); v != 0 {
		return v
	}
	return quantenSPfaenderAbUnix
}

// quantenSPfaenderAktiv: setzt "Los behalten" voraus (und damit Weg B).
func quantenSPfaenderAktiv(t int64) bool {
	return quantenSLosBehaltenAktiv(t) && t >= quantenSPfaenderAb()
}

// STICHTAG DES PFANDS JE PRAEPARATORIN (P2). Seit dem Befund vom 26.11.2026
// (der Verfall der Gelosten ist nicht beweisbar, siehe quanten_s_faelschung.go)
// hat das Pfand keinen Verfall mehr und wird nicht verlangt (Betreiber,
// 26.11.2026). Der Code bleibt, schlafend hinter diesem eigenen Stichtag --
// der Stichtag der Pfaender schaltet ihn NICHT ein.
var quantenSPraepPfandAbUnix int64 = 9223372036854775807

// quantenSPraepPfandAbOverride: nur fuer Tests (0 = Stichtag oben).
var quantenSPraepPfandAbOverride atomic.Int64

func quantenSPraepPfandAb() int64 {
	if v := quantenSPraepPfandAbOverride.Load(); v != 0 {
		return v
	}
	return quantenSPraepPfandAbUnix
}

// quantenSPraepPfandAktiv: das Pfand je Praeparatorin (P2) -- setzt die
// Pfaender voraus und hat einen eigenen Stichtag.
func quantenSPraepPfandAktiv(t int64) bool {
	return quantenSPfaenderAktiv(t) && t >= quantenSPraepPfandAb()
}

// quantenSPfaenderStatus: fuer /api/status (fehlt = schlafend).
func quantenSPfaenderStatus(m map[string]interface{}) {
	if ab := quantenSPfaenderAb(); ab != math.MaxInt64 {
		m["pfaender_ab"] = ab
	}
	if ab := quantenSPraepPfandAb(); ab != math.MaxInt64 {
		m["praep_pfand_ab"] = ab
	}
}

func istQuantenSPfandTxArt(t string) bool { return t == quantenSPfandZurueckTxArt }

// quantenSPfandNurEigeneFelder: die Rueckgabe traegt nur K (des Eintrags);
// Pfand und Empfaenger rechnet jeder Knoten selbst. Ohne Wallet, ohne Zeit.
func quantenSPfandNurEigeneFelder(tx *Transaction, q QuantenWAngaben) bool {
	q.Pfand, q.PfandAn = 0, ""
	return reflect.DeepEqual(q, QuantenWAngaben{}) && tx.QuantenW.Index == 0 && tx.Wallet == "" && tx.DistributionAt == 0
}

// quantenSPraepPfandGueltig: Pfand und Nullifier eines Eintrags (fail-closed).
func quantenSPraepPfandGueltig(pfand int64, n string) bool {
	if pfand < 0 || pfand > quantenSPraepPfand {
		return false
	}
	return n == "" || (pfand > 0 && umzugNullifierKanonisch(n))
}

// quantenSPraepEinPfandJeMensch: hoechstens ein Eintrag mit Pfand je
// Nullifier (Lesen, fail-closed).
func quantenSPraepEinPfandJeMensch(m map[string]quantenSPraep) error {
	gesehen := map[string]bool{}
	for _, e := range m {
		if e.N == "" {
			continue
		}
		if gesehen[e.N] {
			return errors.New("quanten_w: zwei Pfaender eines Menschen")
		}
		gesehen[e.N] = true
	}
	return nil
}

// quantenSNullifierVonLocked: der Nullifier der Wallet ("" = keiner). mehrere:
// die Wallet steht bei mehr als einem (darf nicht sein; der Aufrufer weist ab).
// Fehler = Zustand nicht lesbar, auch wenn die Wallet hier bei keinem steht,
// einem Nullifier aber die Wallet fehlt (errNullifierOhneWallet): Es koennte
// ihrer sein.
func (cs *ChainState) quantenSNullifierVonLocked(ctx context.Context, wallet string) (n string, mehrere bool, err error) {
	wallet = strings.ToLower(wallet)
	if cs.db == nil {
		cs.nullifiersMu.Lock()
		defer cs.nullifiersMu.Unlock()
		var ohneWallet error
		for x, w := range cs.nullifiers {
			inhaber, err := nullifierInhaber(w)
			if err != nil {
				ohneWallet = err
			}
			if err != nil || inhaber != wallet {
				continue
			}
			if n != "" {
				return "", true, nil
			}
			n = x
		}
		if n == "" && ohneWallet != nil {
			return "", false, ohneWallet
		}
		return n, false, nil
	}
	rows, err := cs.dbExecCtx(ctx).Query(nullifierVonSQL, wallet, snapshotNullifierPlatzhalter)
	if err != nil {
		return "", false, err
	}
	return nullifierAusZeilen(rows)
}

// nullifierVonVorLesen: wie quantenSNullifierVonLocked, fuer Aufrufer ohne cs.mu.
// Es liest nur ueber den Pool, hoechstens kontoAnsichtFrist lang (wie
// validatorZuSignieradresseVorLesen).
func (cs *ChainState) nullifierVonVorLesen(wallet string) (n string, mehrere bool, err error) {
	if cs.db == nil {
		return cs.quantenSNullifierVonLocked(context.Background(), wallet) // liest dann nur cs.nullifiers
	}
	ctx, abbruch := context.WithTimeout(context.Background(), kontoAnsichtFrist)
	defer abbruch()
	rows, err := cs.db.QueryContext(ctx, nullifierVonSQL, strings.ToLower(wallet), snapshotNullifierPlatzhalter)
	if err != nil {
		return "", false, err
	}
	return nullifierAusZeilen(rows)
}

// nullifierVonSQL: die Nullifier zu einer Wallet ($1), hoechstens zwei, und eine
// Zeile ohne Nullifier, wenn irgendwo die Wallet fehlt (der Platzhalter $2, oder
// leer). Auf einem vollen Knoten geht beides ueber den Index auf
// lower(wallet_address); steht der Platzhalter fast ueberall, darf Postgres die
// Tabelle stattdessen bis zum ersten Treffer lesen.
const nullifierVonSQL = `(SELECT nullifier, false FROM nullifiers WHERE lower(wallet_address) = $1 LIMIT 2)
	UNION ALL (SELECT '', true FROM nullifiers WHERE lower(wallet_address) IN ($2, '') LIMIT 1)`

// nullifierAusZeilen liest die Zeilen von nullifierVonSQL und schliesst rows.
func nullifierAusZeilen(rows *sql.Rows) (n string, mehrere bool, err error) {
	defer rows.Close()
	var alle []string
	ohneWallet := false
	for rows.Next() {
		var x string
		var platzhalter bool
		if err := rows.Scan(&x, &platzhalter); err != nil {
			return "", false, err
		}
		if platzhalter {
			ohneWallet = true
			continue
		}
		alle = append(alle, x)
	}
	if err := rows.Err(); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", false, err
	}
	switch len(alle) {
	case 0:
		if ohneWallet {
			return "", false, errNullifierOhneWallet
		}
		return "", false, nil
	case 1:
		return alle[0], false, nil
	}
	return "", true, nil
}

// quantenSPfandMeldenLocked: R-P1/R-P2 beim Melden (ab dem Stichtag). alt:
// der Eintrag des Kontos, falls da (dann nur Nachlegen: gemeldet, ohne
// Pfand). Gibt den neuen Eintrag und den Weg ins Pfand -- oder einen Befund.
func (cs *ChainState) quantenSPfandMeldenLocked(ctx context.Context, reg *quantenWRegister, K, wallet string, e quantenSPraep) (quantenSPraep, quantenWWeg, quantenWBescheid, error) {
	n, mehrere, err := cs.quantenSNullifierVonLocked(ctx, wallet)
	if err != nil {
		return e, quantenWWeg{}, quantenWBescheid{}, err
	}
	if mehrere || (n != "" && !umzugNullifierKanonisch(n)) {
		return e, quantenWWeg{}, quantenWBefund("quanten_s_pfand_mensch", "%s: Nullifier nicht eindeutig", kurzAdresse(wallet)), nil
	}
	if n != "" {
		for k, x := range reg.Praep {
			if k != K && x.N == n && x.Pfand > 0 {
				return e, quantenWWeg{}, quantenWBefund("quanten_s_pfand_mensch", "dieser Mensch hat schon ein Pfand (Konto %s); erst zurueckholen", kurzAdresse(x.Konto)), nil
			}
		}
	}
	if cs.quantenWMikroLocked(ctx, wallet) < quantenSPraepPfand {
		return e, quantenWWeg{}, quantenWBefund("quanten_w_deckung", "%s hat keine %d Mikro-AEQ Pfand", kurzAdresse(wallet), quantenSPraepPfand), nil
	}
	e.Pfand, e.N = quantenSPraepPfand, n
	return e, quantenWWeg{wallet, quantenWPfandAddr, quantenSPraepPfand}, quantenWBescheid{}, nil
}

// quantenSPraepGebunden: steht das Konto im Los eines laufenden Tokens, eines
// beendeten mit offener Nachweis-Frist oder einer offenen Bestellung? Ein
// toter Eintrag ohne Zeit des Endes zaehlt als gebunden (fail-closed).
func quantenSPraepGebunden(reg *quantenWRegister, konto string, zeit int64) bool {
	for m, a := range reg.Lose.auszuege(quantenSLoseAuszug) {
		if a.namen[konto] == 0 {
			continue
		}
		for k, los := range m {
			if !slices.Contains(los, konto) {
				continue
			}
			if reg.Token.hole(k) != nil {
				return true
			}
			// P4: ein Nachweis bindet bis zum Ende seiner Frist und, ist er
			// angemeldet, bis die Anmeldung verfaellt.
			if n := reg.Nachweis.hole(k); n != nil {
				if quantenSNachweisOffen(n, zeit) || zeit <= sattAdd(n.Ende, quantenSNachweisFrist) {
					return true
				}
				if _, tot := reg.Tote.lies(k); !tot {
					continue // nur noch fuer den Nachweis da: Frist vorbei, keine Anmeldung offen
				}
			}
			if t := reg.Tote.hole(k); t.Urteil == "" || zeit <= sattAdd(t.Ende, quantenSNachweisFrist) {
				return true
			}
		}
	}
	for _, b := range reg.Best {
		if slices.Contains(b.Los, konto) {
			return true
		}
	}
	return false
}

func quantenSLoseAuszug(m map[string][]string) *quantenWFachAuszug {
	a := &quantenWFachAuszug{namen: map[string]int{}}
	for _, los := range m {
		for _, konto := range los {
			a.namen[konto]++
		}
	}
	return a
}

// quantenSPfandZurueckBescheidLocked: R-P3. Caller haelt cs.mu.
func (cs *ChainState) quantenSPfandZurueckBescheidLocked(ctx context.Context, tx *Transaction, reg *quantenWRegister, zeit int64) (quantenWBescheid, error) {
	if !quantenSPfaenderAktiv(zeit) {
		return quantenWBefund("quanten_s_pfand_inaktiv", "Pfaender sind noch nicht aktiv"), nil
	}
	q := tx.QuantenW
	e, da := reg.Praep[q.K]
	if !da || e.Pfand <= 0 {
		return quantenWBefund("quanten_s_pfand_unbekannt", "kein Pfand unter %s", q.K[:12]), nil
	}
	if e.Abgemeldet == 0 {
		return quantenWBefund("quanten_s_pfand_gemeldet", "%s ist noch gemeldet", kurzAdresse(e.Konto)), nil
	}
	if ab := sattAdd(e.Abgemeldet, quantenSPraepHaltezeit); zeit < ab {
		return quantenWBefund("quanten_s_pfand_frist", "Pfand von %s zurueck ab %d", kurzAdresse(e.Konto), ab), nil
	}
	if quantenSPraepGebunden(reg, e.Konto, zeit) {
		return quantenWBefund("quanten_s_pfand_gebunden", "%s steht im Los eines Tokens, der laeuft oder dessen Frist offen ist", kurzAdresse(e.Konto)), nil
	}
	an := e.Konto
	if e.N != "" {
		inhaber, err := cs.umzugNullifierInhaberLocked(ctx, e.N)
		if err != nil {
			return quantenWBescheid{}, err
		}
		if inhaber == "" {
			return quantenWBefund("quanten_s_pfand_empfaenger", "der Mensch hinter %s hat keine Wallet", kurzAdresse(e.Konto)), nil
		}
		an = inhaber
	}
	if !kanonischeAdresse(an) || istSystemAdresse(an) {
		return quantenWBefund("quanten_s_pfand_empfaenger", "Empfaenger %s nicht moeglich", kurzAdresse(an)), nil
	}
	neu := reg.kopie()
	pfand := e.Pfand
	e.Pfand, e.N = 0, ""
	neu.Praep[q.K] = e
	return quantenWBescheid{reg: neu, wege: []quantenWWeg{{quantenWPfandAddr, an, pfand}}, felder: QuantenWAngaben{Pfand: pfand, PfandAn: an}}, nil
}
