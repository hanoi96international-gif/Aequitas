package keeper

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync/atomic"
	"time"
)

// Zaehlt, wie oft reloadPoolFromDBCtx den Pool nicht lesen konnte.
//
// Ein Fehler beim Lesen bricht den Vorgang ab (fail-closed): Tausch,
// Einzahlung, Abzug, die Wege ins Fluchtkonto und mit ihnen die ganze
// Tagesrunde. Ohne diese Zahlen stuende das nur im Log, und bei Tausch und
// Liquiditaet nicht einmal dort, sondern nur in der Antwort an den Aufrufer.
// /api/health/combined zeigt sie unter pool_lesen und steht auf "warn",
// solange seit dem letzten Fehler kein Lesen gelang; die Wache
// (.github/wache_pruefung.py) wird dann rot (H3 der Pruefung von #823). Den
// Stand klaert erst das naechste Lesen: ein Tausch, eine Aenderung der
// Liquiditaet, die naechste Tagesrunde oder ein Neustart, denn beim Start
// liest PoolLesenBeimStart den Pool einmal. Den Grund schreibt
// poolLesenNotieren ins Log, hoechstens einmal je poolLesenMeldeAbstand.
var (
	poolLesenFehler        atomic.Int64 // Fehler seit dem Start des Knotens
	poolLesenInFolge       atomic.Int64 // Fehler seit dem letzten gelungenen Lesen
	poolLesenFehlerAt      atomic.Int64 // Unix-Sekunden des letzten Fehlers, 0: noch keiner
	poolLesenLetzteMeldung atomic.Int64 // Unix-Sekunden der letzten Meldung im Log
)

// poolLesenMeldeAbstand: Zwischen zwei Meldungen im Log liegen mindestens so
// viele Sekunden. Ein dauerhaft nicht lesbarer Pool flutet das Log damit
// nicht, und der Grund steht trotzdem darin.
const poolLesenMeldeAbstand = 60

// poolLesenNotieren haelt das Ergebnis eines Leseversuchs fest. Ein Lesen
// ohne Fehler, auch eines ohne Zeile, setzt die Folge auf 0. Ein Fehler zaehlt
// nicht, wenn der ctx des Aufrufers schon abgebrochen oder abgelaufen ist:
// Dann hat der Aufrufer aufgegeben, nicht die Datenbank versagt. Die Frist
// poolLeseFrist haengt an einem eigenen ctx; ein Fehler durch sie zaehlt.
func poolLesenNotieren(ctx context.Context, err error) {
	if err == nil {
		poolLesenInFolge.Store(0)
		return
	}
	if ctx.Err() != nil {
		return
	}
	jetzt := time.Now().Unix()
	poolLesenFehler.Add(1)
	folge := poolLesenInFolge.Add(1)
	poolLesenFehlerAt.Store(jetzt)
	if poolLesenMeldenJetzt(jetzt) {
		fmt.Printf("[POOL] ✗ liquidity_pool nicht lesbar (%d Mal in Folge): %v\n", folge, err)
	}
}

// poolLesenMeldenJetzt sagt, ob ein Fehler zur Zeit jetzt ins Log soll: nur,
// wenn die letzte Meldung mindestens poolLesenMeldeAbstand zurueckliegt oder
// die Uhr seitdem zuruecksprang. Von gleichzeitigen Aufrufern bekommt
// hoechstens einer true.
func poolLesenMeldenJetzt(jetzt int64) bool {
	return poolLesenMeldenSeit(poolLesenLetzteMeldung.Load(), jetzt)
}

// poolLesenMeldenSeit: letzte ist die Zeit der letzten Meldung, wie der
// Aufrufer sie gelesen hat. Gemeldet wird, wenn seitdem mindestens
// poolLesenMeldeAbstand vergangen ist oder jetzt vor letzte liegt: Dann sprang
// die Uhr zurueck, und ohne diese Regel schwiege das Log, bis sie den alten
// Stand wieder erreicht (H7 der Nachpruefung von #823). Haben zwei denselben
// Wert gelesen, meldet nur, wer ihn zuerst durch jetzt ersetzt
// (CompareAndSwap); der andere bekommt false.
func poolLesenMeldenSeit(letzte, jetzt int64) bool {
	return (jetzt-letzte >= poolLesenMeldeAbstand || jetzt < letzte) && poolLesenLetzteMeldung.CompareAndSwap(letzte, jetzt)
}

// PoolLesenBeimStart liest den Pool einmal ohne Transaktion, hoechstens
// poolLeseFrist lang, nur fuer pool_lesen (H6 der Nachpruefung von #823): Ein
// Neustart setzt die Zahlen auf 0, und ohne dieses Lesen stuende die Wache
// danach auf gruen, auch wenn der Pool weiter nicht lesbar ist. Der Pool im
// Speicher bleibt, wie er ist, und ein Fehler haelt den Start nicht auf, denn
// jeder Vorgang am Pool liest selbst und bricht bei einem Fehler ab. Fehlt die
// Zeile, gilt das wie in reloadPoolFromDBCtx als gelungenes Lesen.
func (cs *ChainState) PoolLesenBeimStart() {
	if cs.db == nil {
		return
	}
	ctx, abbruch := context.WithTimeout(context.Background(), poolLeseFrist)
	defer abbruch()
	var aeq, tusd, lp float64
	err := cs.db.QueryRowContext(ctx, poolLesenSQL).Scan(&aeq, &tusd, &lp)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	if err != nil {
		err = fmt.Errorf("liquidity_pool lesen beim Start: %w", err)
	}
	poolLesenNotieren(context.Background(), err)
}

// PoolLesenStand zeigt die Zahlen in /api/health/combined.
func PoolLesenStand() map[string]interface{} {
	return map[string]interface{}{
		"fehler":            poolLesenFehler.Load(),
		"fehler_in_folge":   poolLesenInFolge.Load(),
		"letzter_fehler_at": poolLesenFehlerAt.Load(),
		"bedeutung": "fehler_in_folge > 0: liquidity_pool war beim letzten Versuch nicht lesbar, und seitdem gelang kein Lesen; " +
			"Tausch, Liquiditaet, Wege ins Fluchtkonto und die Tagesrunde brechen bis dahin ab. " +
			"Den Stand klaert das naechste Lesen (Tausch, Liquiditaet, Tagesrunde oder Neustart des Knotens). " +
			"Den Grund nennt das Log des Knotens ([POOL] liquidity_pool nicht lesbar)",
	}
}
