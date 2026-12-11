package keeper

// STUFE 1.0 -- JEDE UEBERWEISUNG IST VON JEDEM VALIDATOR NACHPRUEFBAR.
//
// Siehe docs/SKALIERUNG_DEZENTRAL.md. Der Befund vom 25.09.2026: Ueberweisungen
// entstehen nur aus vom Absender signierten EVM-Transaktionen
// (eth_sendRawTransaction). Der annehmende Knoten prueft die Signatur -- in den
// Block kamen aber nur Wallet, To, Amount und TxHash. Beim Nachspielen pruefte
// jeder andere Validator nur die Signatur des BLOCKS (AddPeerBlock), nie die
// des Absenders, und die Nonce lebte nur im RPC-Server des annehmenden Knotens.
// Wer den annehmenden Knoten kontrolliert, konnte also Ueberweisungen von
// fremden Konten in Bloecke schreiben, ohne dass es irgendwer bemerken konnte.
// Das ist genau die zentrale Instanz, die Aequitas nicht haben darf -- und
// Stufe 2 (mehrere annehmende Knoten) haette sie auf jeden Validator
// ausgeweitet.
//
// Ab der Aktivierung gilt:
//
//  1. Jede Ueberweisung traegt ihre signierte Rohform (Transaction.Roh).
//  2. Jeder Validator prueft beim Nachspielen, vorab und parallel fuer den
//     ganzen Block (das ist zugleich Stufe 1.2): Absender aus der Signatur ==
//     Wallet, Empfaenger und Betrag == was signiert wurde, die Chain-ID der
//     Blockzeit (chainIDFuer, chain_id_wechsel.go), keccak(Roh) == TxHash.
//  3. Schutz gegen das erneute Einreichen im GEMEINSAMEN Zustand: jedes Konto
//     fuehrt NaechsteNonce. Eine Ueberweisung braucht nonce >= NaechsteNonce,
//     danach gilt NaechsteNonce = nonce + 1. Wallets, die schon Nonces ueber 0
//     haben, funktionieren unveraendert. Innerhalb eines Blocks muessen die
//     Nonces desselben Absenders also steigen.
//  4. Ein Verstoss macht den GANZEN Block ungueltig: der Erzeuger hat sich
//     falsch verhalten. Das ist bewusst kein "Ueberweisung ueberspringen" --
//     eine gefaelschte Ueberweisung ist kein Zustandsunterschied, sondern ein
//     Angriff.
//
// Der Erzeuger setzt NaechsteNonce bei der ANNAHME (er spielt seine eigenen
// Bloecke nicht nach), alle anderen beim NACHSPIELEN -- beide landen beim
// selben Wert. Vor der Aktivierung ist der Wert ueberall 0 und geht nicht in
// den Blattwert ein (accountLeaf), alte Bloecke ergeben denselben StateRoot.

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/big"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/ethereum/go-ethereum/core/types"
)

// signierteUeberweisungenAbUnix: Blockzeit, ab der die Pruefung Pflicht ist.
//
// math.MaxInt64 heisst: AUS. Gesetzt wird der Wert erst, wenn ALLE Knoten
// diese Version laufen -- ein aelterer Knoten verwirft Bloecke mit Roh am
// Blockhash (er kennt das Feld nicht und rechnet ohne es), und ein Knoten
// ohne diese Pruefung wuerde gefaelschte Ueberweisungen weiter annehmen.
// Wie KNIGHTDAG_ACTIVATION_HEIGHT: ein Wert, auf allen Knoten gleich.
//
// 2026-09-26T20:00:00Z, vom Betreiber am 26.09.2026 freigegeben und auf
// seinen Wunsch von 21:00 vorgezogen. Der Vorlauf (Rohform anhaengen) beginnt
// damit sofort nach dem Ausrollen; was davor ohne Rohform angenommen wurde,
// steht nach Sekunden in einem Block, lange vor 20:00. Seit #202 nimmt auch der
// WAL-Schnellpfad signierte Ueberweisungen an (wal_nonce_reihenfolge.go).
// Rueckweg: wieder math.MaxInt64, ausrollen.
const signierteUeberweisungenAbUnix int64 = 1790452800

// signierteUeberweisungenVorlauf: so lange VOR der Aktivierung nehmen
// annehmende Knoten die Rohform schon in ihre Ueberweisungen auf. Sonst
// landete eine kurz vor der Grenze angenommene Ueberweisung ohne Roh in einem
// Block kurz danach -- und jeder andere Validator verwuerfe ihn.
const signierteUeberweisungenVorlauf int64 = 3600

// signierteUeberweisungenOverride: nur fuer Tests (0 = Konstante gilt).
var signierteUeberweisungenOverride atomic.Int64

func signierteUeberweisungenAb() int64 {
	if o := signierteUeberweisungenOverride.Load(); o != 0 {
		return o
	}
	return signierteUeberweisungenAbUnix
}

// signierteUeberweisungenPflicht: gilt die Pruefung fuer einen Block mit
// dieser Blockzeit?
func signierteUeberweisungenPflicht(blockZeit int64) bool {
	return blockZeit >= signierteUeberweisungenAb()
}

// signierteUeberweisungenAufnehmen: soll eine jetzt angenommene Ueberweisung
// ihre Rohform tragen und ihre Nonce gegen den gemeinsamen Zustand pruefen?
func signierteUeberweisungenAufnehmen(jetzt int64) bool {
	ab := signierteUeberweisungenAb()
	return ab != math.MaxInt64 && jetzt >= ab-signierteUeberweisungenVorlauf
}

// ErrUeberweisungNichtSigniert: der Block traegt eine Ueberweisung, die ihr
// Absender so nicht unterschrieben hat (oder deren Nonce verbraucht ist).
var ErrUeberweisungNichtSigniert = errors.New("Ueberweisung nicht vom Absender signiert")

// betragAusWei rechnet genau so um wie sendRawTransaction -- dieselbe
// Rechnung, damit der Vergleich mit Transaction.Amount bitgenau ist.
func betragAusWei(wei *big.Int) float64 {
	decimals := new(big.Float).SetInt(weiPerAEQ)
	f, _ := new(big.Float).Quo(new(big.Float).SetInt(wei), decimals).Float64()
	return f
}

// ueberweisungAusRoh liest Empfaenger und Betrag aus einer signierten
// Transaktion -- in exakt der Reihenfolge und nach exakt den Regeln der beiden
// Ueberweisungszweige von sendRawTransaction (evm_rpc.go): zuerst die
// einfache AEQ-Ueberweisung, dann transfer(address,uint256) an den
// V7-Vertrag. Alles andere ist keine Ueberweisung.
func ueberweisungAusRoh(t *types.Transaction) (to string, betrag float64, ok bool) {
	if t.To() == nil {
		return "", 0, false
	}
	if len(t.Data()) == 0 && t.Value().Sign() > 0 {
		return strings.ToLower(t.To().Hex()), betragAusWei(t.Value()), true
	}
	d := t.Data()
	if len(d) >= 68 && strings.EqualFold(t.To().Hex(), V7_CONTRACT_ADDR) &&
		d[0] == 0xa9 && d[1] == 0x05 && d[2] == 0x9c && d[3] == 0xbb {
		to := strings.ToLower(("0x" + fmt.Sprintf("%x", d[16:36])))
		return to, betragAusWei(new(big.Int).SetBytes(d[36:68])), true
	}
	return "", 0, false
}

// pruefeUeberweisungsRoh prueft eine einzelne Ueberweisung gegen ihre
// signierte Rohform und gibt deren Nonce zurueck. Zustandslos und damit
// beliebig parallel ausfuehrbar. blockZeit: die Zeit des Blocks, der sie
// traegt -- nach ihr richtet sich die Chain-ID (chain_id_wechsel.go).
func pruefeUeberweisungsRoh(tx *Transaction, blockZeit int64) (uint64, error) {
	if tx.PQ != nil {
		// Stufe 3 (pq_ueberweisung.go): ML-DSA-65 statt EVM-Rohform.
		n, err := pruefePQUeberweisung(tx, blockZeit)
		if err != nil {
			return 0, fmt.Errorf("%w: %v", ErrUeberweisungNichtSigniert, err)
		}
		return n, nil
	}
	if tx.Roh == "" {
		return 0, fmt.Errorf("%w: keine Rohform (TxHash %s)", ErrUeberweisungNichtSigniert, tx.TxHash)
	}
	t, absender, _, err := decodeAndRecoverSender(tx.Roh)
	if err != nil {
		return 0, fmt.Errorf("%w: Rohform unlesbar: %v", ErrUeberweisungNichtSigniert, err)
	}
	if cid := t.ChainId(); !chainIDGiltFuer(cid, blockZeit) {
		return 0, fmt.Errorf("%w: Chain-ID %v statt %d", ErrUeberweisungNichtSigniert, cid, chainIDWertFuer(blockZeit))
	}
	if absender != strings.ToLower(strings.TrimSpace(tx.Wallet)) {
		return 0, fmt.Errorf("%w: signiert von %s, im Block steht %s", ErrUeberweisungNichtSigniert, absender, tx.Wallet)
	}
	if !strings.EqualFold(t.Hash().Hex(), strings.TrimSpace(tx.TxHash)) {
		return 0, fmt.Errorf("%w: TxHash %s passt nicht zur Rohform (%s)", ErrUeberweisungNichtSigniert, tx.TxHash, t.Hash().Hex())
	}
	to, betrag, ok := ueberweisungAusRoh(t)
	if !ok {
		return 0, fmt.Errorf("%w: Rohform ist keine Ueberweisung", ErrUeberweisungNichtSigniert)
	}
	if to != strings.ToLower(strings.TrimSpace(tx.To)) {
		return 0, fmt.Errorf("%w: signiert an %s, im Block an %s", ErrUeberweisungNichtSigniert, to, tx.To)
	}
	if betrag != tx.Amount {
		return 0, fmt.Errorf("%w: signiert %.18g AEQ, im Block %.18g", ErrUeberweisungNichtSigniert, betrag, tx.Amount)
	}
	if t.Nonce() >= math.MaxInt64 {
		return 0, fmt.Errorf("%w: Nonce %d zu gross", ErrUeberweisungNichtSigniert, t.Nonce())
	}
	return t.Nonce(), nil
}

// nonceAusVorlage: die Nonce der signierten Rohform einer gerade
// angenommenen Ueberweisung. Die Signatur hat sendRawTransaction bereits
// geprueft; hier wird nur gelesen.
func nonceAusVorlage(vorlage Transaction) (uint64, bool) {
	if vorlage.PQ != nil {
		// PQ-Ueberweisung: die Unterschrift hat handlePQUeberweisung
		// geprueft (pruefePQUeberweisung).
		if vorlage.PQ.Nonce >= math.MaxInt64 {
			return 0, false
		}
		return vorlage.PQ.Nonce, true
	}
	if vorlage.Roh == "" {
		return 0, false
	}
	// Nur lesen, nicht wiederherstellen: die Signatur hat sendRawTransaction
	// gerade geprueft (Stufe 1.2).
	t, err := decodeRohTransaktion(vorlage.Roh)
	if err != nil || t.Nonce() >= math.MaxInt64 {
		return 0, false
	}
	return t.Nonce(), true
}

// setzeNaechsteNonce hebt NaechsteNonce auf nonce+1, nie herunter. Der
// Blattwert wird vom Speichern des Kontos nachgezogen; wer nicht speichert,
// muss updateAccountLeafLocked selbst rufen.
func setzeNaechsteNonce(acc *AccountState, nonce uint64) bool {
	n := int64(nonce) + 1
	if acc == nil || n <= acc.NaechsteNonce {
		return false
	}
	acc.NaechsteNonce = n
	return true
}

// ueberweisungsNonce: Ergebnis der Vorpruefung fuer eine Ueberweisung im Block.
type ueberweisungsNonce struct {
	idx      int
	absender string
	nonce    uint64
}

// pruefeUeberweisungenImBlock prueft alle Ueberweisungen eines Blocks
// parallel gegen ihre Rohform (Stufe 1.2: jede Signatur einmal, auf allen
// Kernen). Die Rueckgabe steht in Blockreihenfolge. Bei mehreren Fehlern wird
// der mit dem kleinsten Index gemeldet, damit jeder Knoten dieselbe Meldung
// schreibt. blockZeit: block.Timestamp (Chain-ID, chain_id_wechsel.go).
func pruefeUeberweisungenImBlock(txs []Transaction, blockZeit int64) ([]ueberweisungsNonce, error) {
	if n := pqUeberweisungGrenze(txs); n < len(txs) {
		return nil, fmt.Errorf("%w: mehr als %d PQ-Nachweise (Ueberweisungen, Umzugs-Auftraege) im Block", ErrUeberweisungNichtSigniert, pqUeberweisungenJeBlock)
	}
	var idx []int
	for i := range txs {
		if txs[i].Type == "transfer" {
			idx = append(idx, i)
		}
	}
	if len(idx) == 0 {
		return nil, nil
	}
	out := make([]ueberweisungsNonce, len(idx))
	fehler := make([]error, len(idx))
	workers := runtime.NumCPU()
	if workers > len(idx) {
		workers = len(idx)
	}
	var wg sync.WaitGroup
	var naechster atomic.Int64
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				k := int(naechster.Add(1) - 1)
				if k >= len(idx) {
					return
				}
				tx := &txs[idx[k]]
				n, err := pruefeUeberweisungsRoh(tx, blockZeit)
				out[k] = ueberweisungsNonce{idx: idx[k], absender: strings.ToLower(strings.TrimSpace(tx.Wallet)), nonce: n}
				fehler[k] = err
			}
		}()
	}
	wg.Wait()
	for k, err := range fehler {
		if err != nil {
			return nil, fmt.Errorf("Transaktion %d: %w", idx[k], err)
		}
	}
	return out, nil
}

// naechsteNoncenFuerBlockLocked prueft die Nonces eines Blocks in
// Blockreihenfolge gegen den gemeinsamen Zustand und gibt zurueck, auf
// welchen Wert NaechsteNonce je Absender danach steht. cs.mu gehalten.
func (cs *ChainState) naechsteNoncenFuerBlockLocked(ctx context.Context, liste []ueberweisungsNonce) (map[string]int64, error) {
	stand := make(map[string]int64, len(liste))
	for _, u := range liste {
		cur, ok := stand[u.absender]
		if !ok {
			cs.ensureAccountLoadedCtx(ctx, u.absender)
			if acc, da := cs.accounts.Get(u.absender); da {
				cur = acc.NaechsteNonce
			}
		}
		if int64(u.nonce) < cur {
			return nil, fmt.Errorf("Transaktion %d: %w: Nonce %d von %s ist verbraucht (naechste erlaubte %d)",
				u.idx, ErrUeberweisungNichtSigniert, u.nonce, u.absender, cur)
		}
		stand[u.absender] = int64(u.nonce) + 1
	}
	return stand, nil
}

// setzeNaechsteNoncenLocked schreibt das Ergebnis von
// naechsteNoncenFuerBlockLocked in die Konten -- in fester Reihenfolge, damit
// jeder Knoten dieselben Schritte tut. Konten, die es nicht gibt, bleiben
// unberuehrt: deren Ueberweisung scheitert ohnehin am Absender. sammler darf
// nil sein, dann wird sofort gespeichert. cs.mu gehalten.
func (cs *ChainState) setzeNaechsteNoncenLocked(ctx context.Context, neu map[string]int64, sammler *kontenSammler) error {
	adressen := make([]string, 0, len(neu))
	for a := range neu {
		adressen = append(adressen, a)
	}
	sort.Strings(adressen)
	for _, a := range adressen {
		acc, ok := cs.accounts.Get(a)
		if !ok || neu[a] <= acc.NaechsteNonce {
			continue
		}
		acc.NaechsteNonce = neu[a]
		cs.updateAccountLeafLocked(acc)
		if sammler != nil {
			sammler.hinzufuegen(acc)
			continue
		}
		if err := cs.saveAccountToDBCtx(ctx, acc); err != nil {
			return fmt.Errorf("NaechsteNonce fuer %s speichern: %w", a, err)
		}
	}
	return nil
}

// setzeVorlaufNoncenLocked: im Vorlauf vor der Pflicht dieselbe Wirkung auf
// NaechsteNonce wie die Annahme -- jede Ueberweisung mit gueltiger Rohform
// hebt die Nonce ihres Absenders, nie herunter. Ungueltige oder fehlende
// Rohformen bleiben ohne Wirkung und ohne Ablehnung: im Vorlauf ist die
// Rohform noch freiwillig. blockZeit: block.Timestamp. cs.mu gehalten.
func (cs *ChainState) setzeVorlaufNoncenLocked(ctx context.Context, txs []Transaction, blockZeit int64, sammler *kontenSammler) error {
	neu := map[string]int64{}
	for i := range txs {
		if txs[i].Type != "transfer" || txs[i].Roh == "" {
			continue
		}
		n, err := pruefeUeberweisungsRoh(&txs[i], blockZeit)
		if err != nil {
			continue
		}
		a := strings.ToLower(strings.TrimSpace(txs[i].Wallet))
		if int64(n)+1 > neu[a] {
			neu[a] = int64(n) + 1
		}
	}
	if len(neu) == 0 {
		return nil
	}
	for a := range neu {
		cs.ensureAccountLoadedCtx(ctx, a)
	}
	return cs.setzeNaechsteNoncenLocked(ctx, neu, sammler)
}

// pruefeAnnahmeNonce: vor dem Annehmen einer Ueberweisung -- eine Nonce
// unter NaechsteNonce ist verbraucht und wuerde den naechsten Block fuer
// jeden anderen Validator ungueltig machen. Nur lesend, und nur eine
// VORPRUEFUNG: verbindlich ist die Pruefung unter der Sperre direkt vor der
// Buchung (transfer_wal.go, pruefeNonceLocked) -- sie faengt alles, was
// hier durchgeht.
//
// NIE AUF DIE KONTENSPERRE WARTEN (27.09.2026, gemessen). Hier stand
// cs.accounts.Get -- das nimmt die Shard-Sperre BLOCKIEREND, und genau die
// haelt flushWALBatch fuer seine ganze Postgres-Transaktion (im Mittel 33 ms,
// bis 415 ms). Jede Ueberweisung eines Absenders in diesem Shard wartete
// also auf den Flush: 23 von 66 ms je Ueberweisung lagen in diesem Vorlauf.
// Dasselbe Muster wurde am 22.08.2026 im Schnellpfad schon einmal gemessen
// und entfernt (46 ms, siehe transfer_wal.go). Jetzt: ist der Shard frei,
// wird unter seiner Sperre geprueft (auch das vorher ungeschuetzte Lesen von
// NaechsteNonce); ist er belegt, entfaellt die Vorpruefung.
//
// AUCH NICHT AUF cs.mu WARTEN (28.09.2026). Das RLock davor blieb blockierend
// -- und ein RWMutex laesst neue Leser warten, sobald ein Schreiber haelt ODER
// WARTET. cs.mu schreibend halten der Blockbau (sperren_ms 70) und jeder
// Buchungslauf (runAtomicWithOutbox, 14 ms); gemessen wartete er zu 97,6 %
// seiner Zeit auf die Sperre. Jede Ueberweisung stand dahinter an: 52 von
// 106 ms je Posten lagen im Vorlauf, und das hier war dort die einzige
// Sperre. Dieselbe Regel wie beim Shard: ist cs.mu gerade nicht lesbar,
// entfaellt die Vorpruefung -- verbindlich ist ohnehin pruefeNonceLocked.
func (cs *ChainState) pruefeAnnahmeNonce(absender string, nonce uint64) error {
	if !cs.mu.TryRLock() {
		annahmeNonceVorpruefungUebersprungen.Add(1)
		annahmeNonceVorpruefungOhneZustand.Add(1)
		return nil
	}
	defer cs.mu.RUnlock()
	if cs.accounts == nil {
		return nil
	}
	addr := strings.ToLower(absender)
	unlock, frei := cs.accounts.TryLockAddrs(addr)
	if !frei {
		annahmeNonceVorpruefungUebersprungen.Add(1)
		return nil
	}
	defer unlock()
	acc, ok := cs.accounts.GetLocked(addr)
	if !ok {
		return nil // kaltes Konto: die Annahme laedt es; NaechsteNonce ist dort, wo es fehlt, 0
	}
	if int64(nonce) < acc.NaechsteNonce {
		return fmt.Errorf("nonce too low: %d (next allowed %d)", nonce, acc.NaechsteNonce)
	}
	return nil
}

// Wie oft die Vorpruefung entfiel (Shard oder cs.mu belegt), und davon wie
// oft wegen cs.mu.
var (
	annahmeNonceVorpruefungUebersprungen atomic.Int64
	annahmeNonceVorpruefungOhneZustand   atomic.Int64
)

// pruefeNonceLocked: die Nonce-Pruefung der Annahme UNTER der Sperre, direkt
// vor der Buchung. pruefeAnnahmeNonce (vorab, nur lesend) reicht nicht:
// zwischen ihr und der Buchung kann eine nebenlaeufige Anfrage desselben
// Absenders hoehere Nonces buchen. Gemessen am 26.09.2026 unter Last: C1
// buchte ueber den seriellen Weg Nonce 1316, nachdem 1354 schon gebucht war,
// und schrieb beides in Bloecke -- C2 lehnte sechs davon ab ("Nonce 1316 ...
// ist verbraucht (naechste erlaubte 1355)") und lief auseinander. Der
// WAL-Schnellpfad prueft seit jeher unter der Shard-Sperre
// (transfer_wal.go); der serielle und der Stapel-Weg jetzt ebenso.
// Mindestens cs.mu gehalten.
func pruefeNonceLocked(acc *AccountState, vorlage Transaction) error {
	n, ok := nonceAusVorlage(vorlage)
	if !ok || acc == nil {
		return nil
	}
	if int64(n) < acc.NaechsteNonce {
		return fmt.Errorf("nonce too low: %d (next allowed %d)", n, acc.NaechsteNonce)
	}
	return nil
}

// merkeAngenommeneNonceLocked: fuer Annahmepfade, die das Absenderkonto schon
// gespeichert haben (direkter Pfad, V7) -- NaechsteNonce setzen und das Konto
// in derselben Transaktion (ctx) noch einmal speichern. cs.mu gehalten.
func (cs *ChainState) merkeAngenommeneNonceLocked(ctx context.Context, absender string, vorlage Transaction) error {
	n, ok := nonceAusVorlage(vorlage)
	if !ok {
		return nil
	}
	acc, da := cs.accounts.Get(strings.ToLower(absender))
	if !da || !setzeNaechsteNonce(acc, n) {
		return nil
	}
	cs.updateAccountLeafLocked(acc)
	if err := cs.saveAccountToDBCtx(ctx, acc); err != nil {
		return fmt.Errorf("NaechsteNonce fuer %s speichern: %w", absender, err)
	}
	return nil
}

// ungueltigeSignaturBloecke: wie viele Bloecke dieser Knoten wegen einer nicht
// signierten Ueberweisung oder verbrauchten Nonce abgelehnt hat. Jeder Wert
// ueber 0 heisst: ein Erzeuger hat versucht, etwas in die Kette zu schreiben,
// das der Kontoinhaber nicht unterschrieben hat -- oder es gibt einen Fehler.
var ungueltigeSignaturBloecke atomic.Int64

func merkeUngueltigeSignaturBlock() { ungueltigeSignaturBloecke.Add(1) }

// SignierteUeberweisungenStand fuer /health.
func SignierteUeberweisungenStand() map[string]interface{} {
	ab := signierteUeberweisungenAb()
	aktivAb := interface{}("aus")
	if ab != math.MaxInt64 {
		aktivAb = ab
	}
	return map[string]interface{}{
		"aktiv_ab":                        aktivAb,
		"abgelehnte_bloecke":              ungueltigeSignaturBloecke.Load(),
		"vorlauf_sekunden":                signierteUeberweisungenVorlauf,
		"nonce_vorpruefung_uebersprungen": annahmeNonceVorpruefungUebersprungen.Load(),
		"nonce_vorpruefung_ohne_zustand":  annahmeNonceVorpruefungOhneZustand.Load(),
	}
}

// naechsteNonceVon: NaechsteNonce des Kontos im Kettenzustand (0, wenn es
// das Konto nicht gibt, aber auch, wenn seine Zeile nicht zu lesen ist). Fuer
// die Anzeige (pqKontoStand). Wer damit eine Untergrenze festlegt, nimmt
// naechsteNonceVonGelesen.
func (cs *ChainState) naechsteNonceVon(addr string) uint64 {
	n, _ := cs.naechsteNonceVonGelesen(addr)
	return n
}

// naechsteNonceVonGelesen wie naechsteNonceVon, meldet aber, wenn das Konto
// nicht im Speicher steht und seine Zeile nicht zu lesen war (Lesefehler oder
// kontoAnsichtFrist abgelaufen): Dann ist die Nonce unbekannt, nicht 0. Fuer
// eth_getTransactionCount und gespeicherteNonce.
func (cs *ChainState) naechsteNonceVonGelesen(addr string) (uint64, error) {
	if cs == nil {
		return 0, nil
	}
	// readAccountGemeldet wie GetBalance: der schnelle Annahmeweg aendert
	// NaechsteNonce unter der Kontensperre, nicht unter cs.mu.
	var n int64
	if err := cs.readAccountGemeldet(strings.ToLower(addr), func(acc *AccountState) {
		n = acc.NaechsteNonce
	}); err != nil {
		return 0, err
	}
	if n > 0 {
		return uint64(n), nil
	}
	return 0, nil
}
