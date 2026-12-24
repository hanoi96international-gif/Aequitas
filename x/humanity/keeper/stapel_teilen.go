package keeper

import (
	"errors"
	"fmt"
	"runtime/debug"
	"slices"
)

// stapel_teilen.go: Eine Ueberweisung, die sich nicht buchen laesst, darf die
// uebrigen ihres Stapels nicht mitnehmen (OFFEN Nr. 187). Wer im selben Stapel
// steht, bestimmt nur der Zufall der Ankunft, und eine Ueberweisung ohne
// Deckung kann jeder einreichen.

// stapelNachFehler: So viele Ueberweisungen stehen hoechstens in einem Stueck,
// nachdem im Stapel eine gescheitert ist. Jeder weitere Fehlschlag darin rollt
// dann hoechstens dieses Stueck zurueck.
const stapelNachFehler = 50

// errStapelPanik: Eine Panik brach den Stapel ab. Der Wortlaut "outcome
// unknown" zaehlt (outcomeUnknown): Es gibt dann keine Quittung "gescheitert".
// Der Text der Panik steht nur im Log.
var errStapelPanik = errors.New("transfer batch aborted by an internal error, outcome unknown")

// errNichtVersucht: Der Stapel brach ab, bevor diese Ueberweisung an der Reihe
// war. Gebucht ist sie sicher nicht.
var errNichtVersucht = errors.New("transfer batch stopped by an internal error before this transfer was tried")

// nichtsGeaendert: Die Ueberweisung scheiterte an einer Pruefung, bevor
// transferMutateLocked etwas geaendert hatte. Der Stapel geht dann ohne sie
// weiter, in derselben Transaktion: Sonst kostete jede ungedeckte
// Ueberweisung, und die kann jeder einreichen, ein Zurueckrollen.
type nichtsGeaendert struct{ error }

func (e nichtsGeaendert) Unwrap() error { return e.error }

// processTransferBatch bucht jede Ueberweisung des Stapels, die sich buchen
// laesst, und beantwortet jede. Scheitert eine erst mitten im Buchen
// (stapelVersuchen), ist alles zurueckgerollt: Sie bekommt ihren Fehler, und
// die uebrigen werden in ihrer Reihenfolge ohne sie gebucht, in Stuecken von
// hoechstens stapelNachFehler. Jede Runde beantwortet mindestens eine
// Ueberweisung oder ein ganzes Stueck; mehr Transaktionen als Ueberweisungen
// plus Stuecke gibt es also nie. Nach einem Fehler der Datenbank oder einer
// Panik folgt kein weiteres Stueck: Es wartete nur auf dieselbe Frist.
func (cs *ChainState) processTransferBatch(batch []*transferBatchRequest) {
	stueck, offen := batch, [][]*transferBatchRequest{}
	defer func() {
		if r := recover(); r != nil {
			fmt.Printf("[PANIC RECOVERED] processTransferBatch: %v\n%s\n", r, debug.Stack())
			beantworten(errStapelPanik, stueck)
			beantworten(errNichtVersucht, offen...)
		}
	}()
	for {
		i, err := cs.stapelVersuchen(stueck)
		switch {
		case err != nil && i < 0:
			if outcomeUnknown(err.Error()) {
				err = errNichtVersucht // offen ist nur der Ausgang dieses Stuecks
			}
			beantworten(err, offen...)
			return
		case err != nil:
			stueck[i].result <- transferBatchResult{err: err}
			offen = append(ohneMitglied(stueck, i), offen...)
		}
		if len(offen) == 0 {
			return
		}
		stueck, offen = offen[0], offen[1:]
	}
}

// beantworten gibt jedem Mitglied err, das noch keine Antwort hat.
func beantworten(err error, stuecke ...[]*transferBatchRequest) {
	for _, req := range slices.Concat(stuecke...) {
		select {
		case req.result <- transferBatchResult{err: err}:
		default: // die Antwort liegt schon im Kanal
		}
	}
}

// ohneMitglied teilt den Stapel ohne sein Mitglied i in Stuecke von hoechstens
// stapelNachFehler, in derselben Reihenfolge.
func ohneMitglied(stapel []*transferBatchRequest, i int) [][]*transferBatchRequest {
	return slices.AppendSeq(slices.Collect(slices.Chunk(stapel[:i], stapelNachFehler)), slices.Chunk(stapel[i+1:], stapelNachFehler))
}
