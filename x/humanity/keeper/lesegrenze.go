package keeper

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/lib/pq"
)

// Audit 14.11.2026, B7: oeffentliche Lesepfade.
//
//  1. lesenBegrenzt: eine Grenze je Absender und Endpunkt (lesenJeAbsender
//     in burstFenster) fuer die Lese-Endpunkte, die bisher keine hatten. Die
//     Karte dahinter (ipBurst) ist selbst begrenzt. Grosszuegig genug fuer
//     Website und App (Explorer: /api/status und /api/blocks alle 6 s).
//  2. kontoNurLesen: ein Konto, das nicht im Speicher steht, wird OHNE Sperre
//     direkt aus der Datenbank gelesen (cs.db, nie die laufende Transaktion),
//     hoechstens kontoAnsichtFrist lang, und NICHT in den Speicher gelegt.
//     Ist die Zeile nicht zu lesen, ist das Konto unbekannt, nicht leer.
//     Vorher nahm jede Anfrage fuer eine unbekannte Adresse bis zu viermal
//     die exklusive Sperre cs.mu, die sich Blockerzeugung und Nachspielen
//     teilen.
//  3. lesbareAdresse: nur 0x + 40 Hex (Gross/Klein egal).
const lesenJeAbsender = 600

func (a *APIServer) lesenBegrenzt(name string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !burstErlaubt("lesen:"+name+":"+erneuerungsAbsender(r), lesenJeAbsender, burstFenster) {
			writeJSONCORS(w)
			jsonError(w, "too many requests from this address", http.StatusTooManyRequests)
			return
		}
		next(w, r)
	}
}

func lesbareAdresse(s string) (string, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	return s, kanonischeAdresse(s)
}

// kontoNurLesen: der Stand eines Kontos, das nicht im Speicher steht, ohne
// Sperre und ohne es anzulegen. Warten auf eine Verbindung und Abfrage
// zusammen hoechstens kontoAnsichtFrist lang. ok=false: nicht in der
// Datenbank oder nicht lesbar, auch nach Ablauf der Frist; der Aufrufer sieht
// beides gleich, ok=false heisst also "unbekannt". Wer damit entscheidet,
// behandelt es wie "nein" (weist ab) oder prueft unter der Sperre erneut.
// Wer "keine Zeile" von "nicht lesbar" trennen muss, liest mit
// kontoNurLesenCtx oder readAccountGemeldet (die Untergrenze der Nonce in
// gespeicherteNonce, die Wiederholung der Registrierung in
// vorEVMIntentAufloesen, Nonce und Guthaben fuer /api/pq/stand in
// pqKontoStand).
func (cs *ChainState) kontoNurLesen(addr string) (*AccountState, bool) {
	ctx, abbruch := context.WithTimeout(context.Background(), kontoAnsichtFrist)
	defer abbruch()
	acc, err := cs.kontoNurLesenCtx(ctx, addr)
	return acc, err == nil && acc != nil
}

// kontoNurLesenCtx liest wie kontoNurLesen, trennt aber "keine Zeile"
// (nil, nil) von einem Lesefehler (nil, err); ctx begrenzt das Warten auf
// eine Verbindung und die Abfrage.
func (cs *ChainState) kontoNurLesenCtx(ctx context.Context, addr string) (*AccountState, error) {
	if cs.db == nil {
		return nil, nil
	}
	acc := &AccountState{Address: addr}
	var bal, tusd, lp, staffelRest float64
	var version int64
	err := cs.db.QueryRowContext(ctx,
		`SELECT balance, is_human, tusd_balance, lp_shares,
		        COALESCE(last_activity_at, 0), COALESCE(version, 1),
		        COALESCE(faucet_claimed, false),
		        COALESCE(demurrage_14_day_warning_shown, false),
		        COALESCE(grant_staged_rest, 0), COALESCE(grant_staged_until, 0), COALESCE(liveness_renewed_at, 0),
		        COALESCE(naechste_nonce, 0), COALESCE(naechste_auftrag_nonce, 0),
		        COALESCE(lebensnachweis_am, 0), COALESCE(staffel_einspruch_am, 0)
		 FROM chain_accounts WHERE lower(address) = $1`, addr,
	).Scan(&bal, &acc.IsHuman, &tusd, &lp, &acc.LastActivityAt, &version,
		&acc.FaucetClaimed, &acc.Demurrage14DayWarningShown, &staffelRest, &acc.GrantStagedUntil, &acc.LivenessRenewedAt,
		&acc.NaechsteNonce, &acc.NaechsteAuftragsNonce, &acc.LebensnachweisAm, &acc.StaffelEinspruchAm)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		// Bewusst NICHT kontoUnlesbarMerken (Pruefung von #515, Befund 2):
		// dieser Weg ist oeffentlich und mit beliebigen Adressen erreichbar.
		// Haette er gemerkt, fuellte eine Lese-Flut waehrend eines
		// Datenbank-Aussetzers die Liste bis zum Ueberlauf -- danach galt
		// JEDE Adresse als unlesbar, bis zum Neustart (kein frisches Konto,
		// kein Block mit neuem Empfaenger). Ein Lesen hier schreibt nie;
		// jeder Schreibweg laedt vorher ueber ensureAccountLoadedCtx, und
		// das merkt sich den Fehler selbst.
		return nil, err
	}
	acc.Balance = NewDecimal(bal)
	acc.TUsdBalance = NewDecimal(tusd)
	acc.LPShares = NewDecimal(lp)
	acc.GrantStagedRest = NewDecimal(staffelRest)
	acc.Version = version
	return acc, nil
}

// errKontenNichtLesbar: die Datenbank antwortete nicht oder nicht rechtzeitig.
// Der Text geht an den Aufrufer, die Ursache nur ins Log.
var errKontenNichtLesbar = errors.New("account data temporarily unavailable, please retry shortly")

// kontenNurLesenCtx: wie kontoNurLesenCtx fuer mehrere Adressen (klein
// geschrieben) in einer Abfrage, nur mit den Feldern, die ein Kontostand
// braucht. Adressen ohne Zeile fehlen im Ergebnis; ein Lesefehler, auch mitten
// im Ergebnis, ist ein Fehler.
func (cs *ChainState) kontenNurLesenCtx(ctx context.Context, addrs []string) ([]*AccountState, error) {
	if cs.db == nil || len(addrs) == 0 {
		return nil, nil
	}
	rows, err := cs.db.QueryContext(ctx,
		`SELECT lower(address), balance, is_human, COALESCE(last_activity_at, 0)
		 FROM chain_accounts WHERE lower(address) = ANY($1)`, pq.Array(addrs))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*AccountState
	for rows.Next() {
		acc := &AccountState{}
		var bal float64
		if err := rows.Scan(&acc.Address, &bal, &acc.IsHuman, &acc.LastActivityAt); err != nil {
			return nil, err
		}
		acc.Balance = NewDecimal(bal)
		out = append(out, acc)
	}
	return out, rows.Err()
}

// demurrageStatusVon: wie GetDemurrageStatus, nur lesend (ohne den
// 14-Tage-Hinweis als gezeigt zu vermerken) -- fuer kalte Konten. acc ist nil
// ohne Konto.
func demurrageStatusVon(acc *AccountState, jetzt int64) DemurrageStatus {
	if acc == nil || acc.LastActivityAt == 0 {
		return DemurrageStatus{Active: false, DaysUntilStart: float64(demurrageGracePeriodSeconds) / 86400}
	}
	secondsUntilStart := demurrageGracePeriodSeconds - (jetzt - acc.LastActivityAt)
	if secondsUntilStart <= 0 {
		return DemurrageStatus{Active: true}
	}
	days := float64(secondsUntilStart) / 86400
	st := DemurrageStatus{Active: false, DaysUntilStart: days}
	if days <= 7 {
		st.ShowSevenDayNotice = true
	} else if days <= 14 && !acc.Demurrage14DayWarningShown {
		st.ShowFourteenDayNotice = true
	}
	return st
}

// logKurz: Text vom Aufrufer fuer ein Log -- hoechstens n Bytes (an einer
// gueltigen UTF-8-Grenze gekuerzt); zusammen mit %q landen Zeilenumbrueche
// und Steuerzeichen nur maskiert im Log (Audit B13).
func logKurz(s string, n int) string {
	if len(s) <= n {
		return s
	}
	s = s[:n]
	for len(s) > 0 && !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return s + "…"
}
