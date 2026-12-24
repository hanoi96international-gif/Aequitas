package keeper

import (
	"context"
	"errors"
	"fmt"
	"runtime/debug"
	"slices"
	"strings"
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

// processTransferBatch bucht jede Ueberweisung des Stapels, die sich buchen
// laesst, und beantwortet jede. Scheitert eine mitten in der Transaktion
// (stapelVersuchen), ist alles zurueckgerollt: Sie bekommt ihren Fehler, und
// die uebrigen werden in ihrer Reihenfolge ohne sie gebucht, in Stuecken von
// hoechstens stapelNachFehler. Jede Runde beantwortet mindestens eine
// Ueberweisung oder ein ganzes Stueck; mehr Transaktionen als Ueberweisungen
// plus Stuecke gibt es also nie.
func (cs *ChainState) processTransferBatch(batch []*transferBatchRequest) {
	defer func() {
		if r := recover(); r != nil {
			fmt.Printf("[PANIC RECOVERED] processTransferBatch: %v\n%s\n", r, debug.Stack())
			for _, req := range batch {
				select {
				case req.result <- transferBatchResult{err: errStapelPanik}:
				default: // hat schon eine Antwort
				}
			}
		}
	}()
	offen := [][]*transferBatchRequest{batch}
	for len(offen) > 0 {
		stueck := offen[0]
		offen = offen[1:]
		i, err := cs.stapelVersuchen(stueck)
		if err == nil {
			continue
		}
		stueck[i].result <- transferBatchResult{err: err}
		offen = append(ohneMitglied(stueck, i), offen...)
	}
}

// ohneMitglied teilt den Stapel ohne sein Mitglied i in Stuecke von hoechstens
// stapelNachFehler, in derselben Reihenfolge.
func ohneMitglied(stapel []*transferBatchRequest, i int) [][]*transferBatchRequest {
	return slices.AppendSeq(slices.Collect(slices.Chunk(stapel[:i], stapelNachFehler)), slices.Chunk(stapel[i+1:], stapelNachFehler))
}

// sicherNichtBuchbarLocked sagt, was an einer Ueberweisung schon feststeht,
// ohne dass ein Konto geaendert ist: Der Betrag ist ungueltig, sie geht an den
// Absender selbst, oder sein Guthaben reicht auch ohne Verfall und Gebuehr
// nicht. nil heisst nicht, dass sie gelingt (transferMutateLocked entscheidet).
// Caller haelt cs.mu.
func (cs *ChainState) sicherNichtBuchbarLocked(ctx context.Context, req *transferBatchRequest) error {
	if err := pruefeUeberweisungsBetrag(req.amount); err != nil {
		return err
	}
	from := strings.ToLower(req.from)
	if from == strings.ToLower(req.to) {
		return errors.New("self-transfer not allowed")
	}
	cs.ensureAccountLoadedCtx(ctx, from)
	if acc, ok := cs.accounts.Get(from); !ok || acc.Balance.Float() < req.amount {
		return errors.New("insufficient balance")
	}
	return nil
}
