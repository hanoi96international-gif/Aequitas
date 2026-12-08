package keeper

import (
	"context"
	"math"
	"testing"
)

// OFFEN.md, Zeile „Neu 06.12. (beim Schreiben von Schritt 5 der Uebergabe,
// Teil b): Scheitert eine Registrierung nach SaveNullifier …“, Haelfte
// gesperrter Weg. RegisterHumanAtomic schreibt den Nullifier zuletzt in fn
// (runAtomicWithOutbox). Scheitert danach der Ausgang, rollt
// runAtomicWithOutbox zurueck: Konto, Zeilen und nullifierSetXOR kamen
// zurueck, der Eintrag in cs.nullifiers aber nicht. Bis zum Neustart meldete
// nullifierBenutzt den Nullifier als benutzt, und die Person wurde abgewiesen.
// Jetzt nimmt das Zurueckrollen ihn heraus (blockRollbackSnapshot.neueNullifier).

const (
	gesperrtNullifier  = "0x0000000000000000000000000000000000000000000000000000000000037a01"
	gesperrtNullifier2 = "0x0000000000000000000000000000000000000000000000000000000000037a02"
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

// Missbrauch: Die Registrierung nimmt den gesperrten Weg (gestaffelte Klasse),
// und ihr Ausgang laesst sich nicht schreiben (ein Betrag, den JSON nicht
// kennt). Danach steht der Nullifier weder in der Datenbank noch im Speicher,
// nullifierSetXOR und humanCount stehen wie vorher, und dieselbe Person kann
// sich gleich danach registrieren.
func TestNullifier_ZurueckrollenImGesperrtenWeg_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	addr := distTestAddr(1201)
	tx := Transaction{Type: "register_human", Wallet: addr, Nullifier: gesperrtNullifier, GrantClass: grantKlasseGestaffelt, TxHash: "0xgesperrt1201"}

	cs.mu.RLock()
	nullXOR := cs.nullifierSetXOR
	cs.mu.RUnlock()
	menschen := cs.humanCountLocked()

	kaputt := tx
	kaputt.AmountOut = math.NaN()
	if err := cs.RegisterHumanAtomic(addr, kaputt); err == nil {
		t.Fatal("kein Fehler gemeldet -- der Ausgang liess sich nicht schreiben")
	}
	if _, ok := gesperrtInDB(t, cs, gesperrtNullifier); ok {
		t.Fatal("Testaufbau: der Nullifier steht nach dem Zurueckrollen in der Datenbank")
	}
	if gesperrtImSpeicher(cs, gesperrtNullifier) {
		t.Fatal("der Nullifier steht nach dem Zurueckrollen noch in cs.nullifiers")
	}
	if nullifierBelegt(t, cs, gesperrtNullifier) {
		t.Fatal("der Nullifier gilt als benutzt, steht aber nicht in der Datenbank -- die Person wuerde bis zum Neustart abgewiesen")
	}
	cs.mu.RLock()
	nullXORNach := cs.nullifierSetXOR
	cs.mu.RUnlock()
	if nullXORNach != nullXOR {
		t.Fatal("nullifierSetXOR nicht zurueckgenommen")
	}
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
	cs.mu.RLock()
	nullXORNach = cs.nullifierSetXOR
	cs.mu.RUnlock()
	if nullXORNach != erwartet {
		t.Fatal("zweiter Versuch: nullifierSetXOR zaehlt den Nullifier nicht genau einmal")
	}
	if got := cs.humanCountLocked(); got != menschen+1 {
		t.Fatalf("zweiter Versuch: humanCount %d, erwartet %d", got, menschen+1)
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
