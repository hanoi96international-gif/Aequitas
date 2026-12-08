package keeper

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/lib/pq"
)

// OFFEN.md, Zeile „Neu 06.12. (beim Schreiben von Schritt 5 der Uebergabe,
// Teil b): Scheitert eine Registrierung nach SaveNullifier …“, Haelfte
// gesperrter Weg. RegisterHumanAtomic schreibt den Nullifier zuletzt in fn
// (runAtomicWithOutbox). Scheitert danach der Ausgang, rollt
// runAtomicWithOutbox zurueck: Konto, Zeilen und nullifierSetXOR kamen
// zurueck, der Eintrag in cs.nullifiers aber nicht. Bis zum Neustart meldete
// nullifierBenutzt den Nullifier als benutzt, und die Person wurde abgewiesen.
// Jetzt nimmt jedes Zurueckrollen mit dem Schnappschuss ihn heraus
// (blockRollbackSnapshot.neueNullifier): nach einem Fehler vor dem Commit,
// nach einem Commit, der sicher nichts festschrieb (errNichtFestgeschrieben),
// und nach einer Panik in fn (atomicAbschluss.beiPanik).

const (
	gesperrtNullifier  = "0x0000000000000000000000000000000000000000000000000000000000037a01"
	gesperrtNullifier2 = "0x0000000000000000000000000000000000000000000000000000000000037a02"
	gesperrtNullifier3 = "0x0000000000000000000000000000000000000000000000000000000000037a03"
	gesperrtNullifier4 = "0x0000000000000000000000000000000000000000000000000000000000037a04"
)

// gesperrtImSpeicher: steht der Nullifier in cs.nullifiers?
func gesperrtImSpeicher(cs *ChainState, n string) bool {
	canon, err := canonicalNullifier(n)
	if err != nil {
		panic(err)
	}
	cs.nullifiersMu.Lock()
	defer cs.nullifiersMu.Unlock()
	_, ok := cs.nullifiers[canon]
	return ok
}

// gesperrtInDB: die Wallet der Zeile des Nullifiers, ok == false ohne Zeile.
func gesperrtInDB(t *testing.T, cs *ChainState, n string) (wallet string, ok bool) {
	t.Helper()
	canon, err := canonicalNullifier(n)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := cs.db.Query(`SELECT wallet_address FROM nullifiers WHERE nullifier = $1`, canon)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	if !rows.Next() {
		return "", false
	}
	if err := rows.Scan(&wallet); err != nil {
		t.Fatal(err)
	}
	return wallet, true
}

// nullifierSumme: nullifierSetXOR, gelesen wie fuer die StateRoot
// (wurzelSummenLocked unter cs.mu).
func nullifierSumme(cs *ChainState) [32]byte {
	cs.mu.RLock()
	defer cs.mu.RUnlock()
	_, n := cs.wurzelSummenLocked()
	return n
}

// nullifierZurueckgenommen: Nach dem Zurueckrollen steht n weder in der
// Datenbank noch in cs.nullifiers, gilt nicht als benutzt, und
// nullifierSetXOR steht wie vorher.
func nullifierZurueckgenommen(t *testing.T, cs *ChainState, n string, nullXOR [32]byte) {
	t.Helper()
	if _, ok := gesperrtInDB(t, cs, n); ok {
		t.Fatal("Testaufbau: der Nullifier steht nach dem Zurueckrollen in der Datenbank")
	}
	if gesperrtImSpeicher(cs, n) {
		t.Fatal("der Nullifier steht nach dem Zurueckrollen noch in cs.nullifiers")
	}
	if nullifierBelegt(t, cs, n) {
		t.Fatal("der Nullifier gilt als benutzt, steht aber nicht in der Datenbank -- die Person wuerde bis zum Neustart abgewiesen")
	}
	if nullifierSumme(cs) != nullXOR {
		t.Fatal("nullifierSetXOR nicht zurueckgenommen")
	}
}

// Missbrauch: Die Registrierung nimmt den gesperrten Weg (gestaffelte Klasse),
// und ihr Ausgang laesst sich nicht schreiben (ein Betrag, den JSON nicht
// kennt). Danach steht der Nullifier weder in der Datenbank noch im Speicher,
// nullifierSetXOR und humanCount stehen wie vorher, und dieselbe Person kann
// sich gleich danach registrieren.
func TestNullifier_ZurueckrollenImGesperrtenWeg_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	addr := distTestAddr(1201)
	tx := Transaction{Type: "register_human", Wallet: addr, Nullifier: gesperrtNullifier, GrantClass: grantKlasseGestaffelt, TxHash: "0xgesperrt1201"}

	nullXOR := nullifierSumme(cs)
	menschen := cs.humanCountLocked()

	kaputt := tx
	kaputt.AmountOut = math.NaN()
	if err := cs.RegisterHumanAtomic(addr, kaputt); err == nil {
		t.Fatal("kein Fehler gemeldet -- der Ausgang liess sich nicht schreiben")
	}
	nullifierZurueckgenommen(t, cs, gesperrtNullifier, nullXOR)
	if got := cs.humanCountLocked(); got != menschen {
		t.Fatalf("humanCount %d, vorher %d", got, menschen)
	}
	if acc := acct(cs, addr); acc != nil && acc.IsHuman {
		t.Fatal("das Konto gilt nach dem Zurueckrollen als Mensch")
	}

	// Dieselbe Person gleich danach: Die Registrierung gelingt und traegt den
	// Nullifier in Datenbank, Speicher und nullifierSetXOR ein.
	if err := cs.RegisterHumanAtomic(addr, tx); err != nil {
		t.Fatalf("zweiter Versuch: %v", err)
	}
	if w, ok := gesperrtInDB(t, cs, gesperrtNullifier); !ok || w != addr {
		t.Fatalf("zweiter Versuch: Zeile des Nullifiers %v, Wallet %q -- erwartet %q", ok, w, addr)
	}
	if !nullifierBelegt(t, cs, gesperrtNullifier) {
		t.Fatal("zweiter Versuch: der Nullifier gilt nicht als benutzt")
	}
	erwartet := nullXOR
	xorInto(&erwartet, nullifierLeaf(mustCanonicalNullifier(t, gesperrtNullifier)))
	if nullifierSumme(cs) != erwartet {
		t.Fatal("zweiter Versuch: nullifierSetXOR zaehlt den Nullifier nicht genau einmal")
	}
	if got := cs.humanCountLocked(); got != menschen+1 {
		t.Fatalf("zweiter Versuch: humanCount %d, erwartet %d", got, menschen+1)
	}
}

// Missbrauch: Der Commit der Registrierung im gesperrten Weg schreibt sicher
// nichts (eine Anweisung unmittelbar davor scheitert, lib/pq meldet
// ErrInFailedTransaction). runAtomicWithOutbox rollt ohne Neustart zurueck
// wie vor dem Commit (errNichtFestgeschrieben), auch den Nullifier.
func TestNullifier_ZurueckrollenNachCommitOhneWirkung_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	code, _ := neustartMerken(t, cs)
	addr := distTestAddr(1203)
	tx := Transaction{Type: "register_human", Wallet: addr, Nullifier: gesperrtNullifier3, GrantClass: grantKlasseGestaffelt, TxHash: "0xgesperrt1203"}
	nullXOR := nullifierSumme(cs)
	commits, gemeldet := commitBeobachten(t, func(tx *sql.Tx) { anweisungScheitertUebergangen(t, tx) })

	err := cs.RegisterHumanAtomic(addr, tx)
	if !errors.Is(err, errNichtFestgeschrieben) {
		t.Fatalf("RegisterHumanAtomic meldet %v, erwartet errNichtFestgeschrieben", err)
	}
	if *commits != 1 || !errors.Is(*gemeldet, pq.ErrInFailedTransaction) {
		t.Fatalf("Testaufbau: %d Commits, gemeldet %v -- erwartet einen mit pq.ErrInFailedTransaction", *commits, *gemeldet)
	}
	if *code != -1 {
		t.Fatalf("Neustart (Code %d), obwohl sicher nichts festgeschrieben ist", *code)
	}
	nullifierZurueckgenommen(t, cs, gesperrtNullifier3, nullXOR)
	if acc := acct(cs, addr); acc != nil && acc.IsHuman {
		t.Fatal("das Konto gilt nach dem Zurueckrollen als Mensch")
	}
}

// Missbrauch: fn paniert im gesperrten Weg, nachdem es den Nullifier neu
// eingetragen hat. atomicAbschluss.beiPanik rollt mit demselben Schnappschuss
// zurueck und gibt die Sperre frei; die Panik geht weiter, kein Neustart.
func TestNullifier_ZurueckrollenNachPanik_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	code, _ := neustartMerken(t, cs)
	addr := distTestAddr(1204)
	nullXOR := nullifierSumme(cs)
	const panik = "Test: Panik nach dem Nullifier"

	func() {
		defer func() {
			if r := recover(); r != panik {
				t.Fatalf("Panik %v, erwartet die aus fn", r)
			}
		}()
		_ = cs.runAtomicWithOutbox([]string{addr}, false, func(ctx context.Context) (Transaction, error) {
			if err := cs.SaveNullifier(ctx, gesperrtNullifier4, addr); err != nil {
				t.Errorf("Testaufbau: SaveNullifier: %v", err)
				return Transaction{}, err
			}
			if !gesperrtImSpeicher(cs, gesperrtNullifier4) {
				t.Error("Testaufbau: der Nullifier steht vor der Panik nicht in cs.nullifiers")
			}
			panic(panik)
		})
	}()
	if *code != -1 {
		t.Fatalf("Neustart (Code %d) -- das Zurueckrollen nach der Panik gelang nicht", *code)
	}
	if !cs.mu.TryLock() {
		t.Fatal("cs.mu bleibt nach der Panik gesperrt")
	}
	cs.mu.Unlock()
	nullifierZurueckgenommen(t, cs, gesperrtNullifier4, nullXOR)
}

// Missbrauch unter -race: Das Zurueckrollen loescht aus cs.nullifiers,
// waehrend nullifierBenutzt die Map ohne cs.mu liest (wie eine Registrierung
// ueber die API). Der erste Leser fragt nach Nullifier 0, der vorher
// eingetragen ist; er kommt nie an die Datenbank und damit nie an die Sperre
// ihres Verbindungspools, die die Zugriffe sonst fuer -race ordnen koennte.
// Der zweite fragt nach dem Nullifier der Registrierung. Acht Registrierungen
// im gesperrten Weg scheitern am Ausgang; danach gilt der Nullifier als frei,
// und die neunte gelingt.
func TestNullifier_ZurueckrollenNebenNullifierBenutzt_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	if ok, err := cs.TryClaimNullifier(nullifierNr(0), distTestAddr(0x420000)); err != nil || !ok {
		t.Fatalf("Testaufbau: TryClaimNullifier(0): %v, %v", ok, err)
	}
	addr := distTestAddr(1205)
	n := nullifierNr(3705)
	tx := Transaction{Type: "register_human", Wallet: addr, Nullifier: n, GrantClass: grantKlasseGestaffelt, TxHash: "0xgesperrt1205"}
	kaputt := tx
	kaputt.AmountOut = math.NaN()
	nullXOR := nullifierSumme(cs)

	stop := make(chan struct{})
	var leser sync.WaitGroup
	var ausDemSpeicher, abfragen atomic.Int64
	nullifierLeser(t, cs, stop, &leser, &ausDemSpeicher, func(int) int { return 0 })
	nullifierLeser(t, cs, stop, &leser, &abfragen, func(int) int { return 3705 })
	var einmal sync.Once
	leserAnhalten := func() { einmal.Do(func() { close(stop); leser.Wait() }) }
	t.Cleanup(leserAnhalten)

	for i := 0; i < 8; i++ {
		if err := cs.RegisterHumanAtomic(addr, kaputt); err == nil {
			t.Fatalf("Versuch %d: kein Fehler gemeldet -- der Ausgang liess sich nicht schreiben", i)
		}
	}
	leserAnhalten()
	if ausDemSpeicher.Load() == 0 || abfragen.Load() == 0 {
		t.Fatal("Testaufbau: ein Leser kam nicht zum Zug")
	}
	nullifierZurueckgenommen(t, cs, n, nullXOR)
	if err := cs.RegisterHumanAtomic(addr, tx); err != nil {
		t.Fatalf("Registrierung nach den gescheiterten: %v", err)
	}
	if !nullifierBelegt(t, cs, n) {
		t.Fatal("nach der Registrierung gilt der Nullifier nicht als benutzt")
	}
}

// Nur was dieser Aufruf neu eintraegt, kommt in den Schnappschuss. Stand die
// Zeile schon (dieselbe Wallet, festgeschrieben), gehoert der Eintrag im
// Speicher zu ihr, und ein Zurueckrollen darf ihn nicht nehmen. Ohne
// Schnappschuss im Kontext (Schnellpfade, Nachspielen) vermerkt es nichts.
func TestNullifier_NurNeuEingetrageneInDenSchnappschuss_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	addr := distTestAddr(1202)

	cs.mu.Lock()
	_, neu, err := cs.saveNullifierNeu(context.Background(), gesperrtNullifier2, addr)
	cs.mu.Unlock()
	if err != nil || !neu {
		t.Fatalf("erstes Speichern ohne Schnappschuss: neu %v, Fehler %v", neu, err)
	}

	snap := &blockRollbackSnapshot{}
	cs.mu.Lock()
	_, neu, err = cs.saveNullifierNeu(mitZuruecknahme(context.Background(), snap), gesperrtNullifier2, addr)
	cs.mu.Unlock()
	if err != nil || neu {
		t.Fatalf("zweites Speichern derselben Wallet: neu %v, Fehler %v -- erwartet nicht neu, ohne Fehler", neu, err)
	}
	if len(snap.neueNullifier) != 0 {
		t.Fatalf("Schnappschuss vermerkt %v -- die Zeile stand schon, ihr Eintrag im Speicher muss bleiben", snap.neueNullifier)
	}

	snap2 := &blockRollbackSnapshot{}
	cs.mu.Lock()
	kanon, neu, err := cs.saveNullifierNeu(mitZuruecknahme(context.Background(), snap2), gesperrtNullifier, addr)
	cs.mu.Unlock()
	if err != nil || !neu {
		t.Fatalf("neuer Nullifier mit Schnappschuss: neu %v, Fehler %v", neu, err)
	}
	if len(snap2.neueNullifier) != 1 || snap2.neueNullifier[0] != kanon {
		t.Fatalf("Schnappschuss vermerkt %v -- erwartet genau %q", snap2.neueNullifier, kanon)
	}
}

// mustCanonicalNullifier: die kanonische Form von n.
func mustCanonicalNullifier(t *testing.T, n string) string {
	t.Helper()
	canon, err := canonicalNullifier(n)
	if err != nil {
		t.Fatal(err)
	}
	return canon
}
