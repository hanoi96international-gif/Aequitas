package keeper

import (
	"testing"
	"time"
)

// Schnellpfad der Registrierung (registerHumanConcurrent), OFFEN Nr. 107:
// Jede Anweisung seiner Transaktion wartet hoechstens schnellpfadSperrFrist
// auf eine Sperre der Datenbank. Laeuft die Frist ab, gibt er einen Fehler
// zurueck, aendert nichts und gibt nicht an den gesperrten Weg ab, der unter
// cs.mu.Lock() sonst noch einmal auf dieselbe Sperre wartete.

// Die Frist liegt ueber dem Warten, das TestRegisterHumanConcurrent_TransaktionOhneFrist_RealDB
// zulaesst (schnellpfadVerbindungFrist + 0,5 s), und unter statement_timeout
// (5 s, NewChainState): Sonst griffe sie dort oder nie.
func TestSchnellpfadSperrFrist_LiegtZwischenDenAnderenFristen(t *testing.T) {
	if schnellpfadSperrFrist <= schnellpfadVerbindungFrist+500*time.Millisecond || schnellpfadSperrFrist >= 5*time.Second {
		t.Fatalf("schnellpfadSperrFrist %v: erwartet mehr als %v und weniger als 5s", schnellpfadSperrFrist, schnellpfadVerbindungFrist+500*time.Millisecond)
	}
}

// sperrFremd: eine fremde, offene Transaktion fuehrt stmt aus und haelt so eine
// Sperre; zurueck kommen die Transaktion und ihre Prozessnummer.
func sperrFremd(t *testing.T, cs *ChainState, stmt string, args ...any) (rollback func(), pid int) {
	t.Helper()
	fremd, err := cs.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { fremd.Rollback() })
	if _, err := fremd.Exec(stmt, args...); err != nil {
		t.Fatal(err)
	}
	if err := fremd.QueryRow(`SELECT pg_backend_pid()`).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	return func() {
		if err := fremd.Rollback(); err != nil {
			t.Fatal(err)
		}
	}, pid
}

// registrierenGegenSperre: registriert tx auf dem Schnellpfad, waehrend die
// Verbindung pid eine Sperre haelt, auf die er wartet. Gemessen wird, wie
// lange ein Block danach auf cs.mu.Lock() wartet und wie lange der Weg
// braucht.
func registrierenGegenSperre(t *testing.T, cs *ChainState, tx Transaction, pid int) (applied bool, err error, blockWartet, dauer time.Duration) {
	t.Helper()
	start := time.Now()
	fertig := make(chan struct{})
	go func() {
		defer close(fertig)
		applied, err = cs.registerHumanConcurrent(tx.Wallet, tx)
	}()
	wartetAufSperre(t, cs, pid)
	blockAb := time.Now()
	gesperrt := make(chan struct{})
	go func() {
		cs.mu.Lock()
		cs.mu.Unlock()
		close(gesperrt)
	}()
	select {
	case <-gesperrt:
		blockWartet = time.Since(blockAb)
	case <-time.After(8 * time.Second):
		t.Fatal("ein Block wartete 8 s auf cs.mu.Lock()")
	}
	select {
	case <-fertig:
		dauer = time.Since(start)
	case <-time.After(8 * time.Second):
		t.Fatal("der Schnellpfad war nach 8 s nicht fertig")
	}
	return applied, err, blockWartet, dauer
}

// Missbrauch: Eine fremde, offene Transaktion haelt die Zeile einer kalten
// Adresse (ein INSERT, das nicht festgeschrieben ist). Vorher wartete das
// Beanspruchen der Adresse bis statement_timeout (5 s) unter cs.mu.RLock, und
// der Weg gab dann an den gesperrten Weg ab, der unter cs.mu.Lock() noch einmal
// wartete. Jetzt kehrt er nach schnellpfadSperrFrist mit einem Fehler zurueck,
// ein Block wartet nicht laenger, und nichts ist geschrieben.
func TestRegisterHumanConcurrent_FremdeSperreAufDerAdresse_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	addr := distTestAddr(0x5301)
	tx := regKaltTx(addr, 0x5301)
	code, _ := neustartMerken(t, cs)
	k, n, m := summen(cs)
	freigeben, pid := sperrFremd(t, cs, `INSERT INTO chain_accounts (address, balance, is_human, version) VALUES ($1, 0, false, 1)`, addr)

	applied, err, blockWartet, dauer := registrierenGegenSperre(t, cs, tx, pid)
	if !applied || !sperreAbgelaufen(err) || *code != -1 {
		t.Fatalf("applied=%v, err=%v, Neustart-Code %d; erwartet true, abgelaufene Sperre, kein Neustart", applied, err, *code)
	}
	if grenze := schnellpfadSperrFrist + time.Second; dauer > grenze || blockWartet > grenze {
		t.Fatalf("Weg brauchte %v, ein Block wartete %v; erwartet hoechstens %v", dauer, blockWartet, grenze)
	}
	freigeben()
	if _, _, _, _, da := zeileVon(t, cs, addr); da {
		t.Fatal("nach dem Rollback der fremden Transaktion steht eine Zeile der Adresse")
	}
	nichtsGeschrieben(t, cs, tx, k, n, m)
	wieAusDB(t, cs)
}

// Missbrauch: Eine fremde, offene Transaktion haelt den Nullifier der
// Registrierung (fuer eine andere Wallet, nicht festgeschrieben). Der Weg hat
// das Konto schon geschrieben, als das Eintragen des Nullifiers auf die
// Sperre wartet. Nach schnellpfadSperrFrist nimmt er alles zurueck:
// accountSetXOR, nullifierSetXOR und die Zeile des Kontos sind wie vorher.
func TestRegisterHumanConcurrent_FremdeSperreAufDemNullifier_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	addr := distTestAddr(0x5302)
	tx := regKaltTx(addr, 0x5302)
	kanon, err := canonicalNullifier(tx.Nullifier)
	if err != nil {
		t.Fatal(err)
	}
	code, _ := neustartMerken(t, cs)
	k, n, m := summen(cs)
	freigeben, pid := sperrFremd(t, cs, `INSERT INTO nullifiers (nullifier, wallet_address) VALUES ($1, $2)`, kanon, distTestAddr(0x5303))

	applied, err, blockWartet, dauer := registrierenGegenSperre(t, cs, tx, pid)
	if !applied || !sperreAbgelaufen(err) || *code != -1 {
		t.Fatalf("applied=%v, err=%v, Neustart-Code %d; erwartet true, abgelaufene Sperre, kein Neustart", applied, err, *code)
	}
	if grenze := schnellpfadSperrFrist + time.Second; dauer > grenze || blockWartet > grenze {
		t.Fatalf("Weg brauchte %v, ein Block wartete %v; erwartet hoechstens %v", dauer, blockWartet, grenze)
	}
	freigeben()
	if _, _, _, _, da := zeileVon(t, cs, addr); da {
		t.Fatal("die Zeile des Kontos blieb nach dem Abbruch stehen")
	}
	nichtsGeschrieben(t, cs, tx, k, n, m)
	wieAusDB(t, cs)
}

// Missbrauch: Die Frist gilt nur in der Transaktion des Wegs (SET LOCAL).
// Eine Verbindung, die er in den Pool zurueckgibt, wartet danach wieder ohne
// lock_timeout; sonst brach sie fremde Anweisungen nach zwei Sekunden ab, die
// laenger warten duerfen (etwa die Sperren der Blockproduktion).
func TestRegisterHumanConcurrent_SperrFristBleibtInDerTransaktion_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	cs.db.SetMaxOpenConns(1) // der Weg und die Abfrage danach teilen sich die eine Verbindung
	t.Cleanup(func() { cs.db.SetMaxOpenConns(20) })
	addr := distTestAddr(0x5304)
	if applied, err := cs.registerHumanConcurrent(addr, regKaltTx(addr, 0x5304)); !applied || err != nil {
		t.Fatalf("applied=%v, err=%v; erwartet true, nil", applied, err)
	}
	var wert string
	if err := cs.db.QueryRow(`SHOW lock_timeout`).Scan(&wert); err != nil {
		t.Fatal(err)
	}
	if wert != "0" {
		t.Fatalf("lock_timeout der Verbindung nach dem Weg: %q, erwartet \"0\"", wert)
	}
}

// Missbrauch ueber den Eingang der Registrierung (RegisterHumanAtomic): Nach
// einer abgelaufenen Sperre im Schnellpfad nimmt der gesperrte Weg nicht teil.
// Sonst wartete er unter cs.mu.Lock() bis statement_timeout noch einmal auf
// dieselbe Sperre, und jeder Block mit ihm.
func TestRegisterHumanAtomic_AbgelaufeneSperreNichtNochEinmalGesperrt_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	addr := distTestAddr(0x5305)
	tx := regKaltTx(addr, 0x5305)
	code, _ := neustartMerken(t, cs)
	k, n, m := summen(cs)
	freigeben, _ := sperrFremd(t, cs, `INSERT INTO chain_accounts (address, balance, is_human, version) VALUES ($1, 0, false, 1)`, addr)

	start := time.Now()
	err := cs.RegisterHumanAtomic(addr, tx)
	dauer := time.Since(start)
	if !sperreAbgelaufen(err) || *code != -1 {
		t.Fatalf("err=%v, Neustart-Code %d; erwartet abgelaufene Sperre, kein Neustart", err, *code)
	}
	if grenze := schnellpfadSperrFrist + time.Second; dauer > grenze {
		t.Fatalf("RegisterHumanAtomic brauchte %v, erwartet hoechstens %v", dauer, grenze)
	}
	freigeben()
	nichtsGeschrieben(t, cs, tx, k, n, m)
	wieAusDB(t, cs)
}
