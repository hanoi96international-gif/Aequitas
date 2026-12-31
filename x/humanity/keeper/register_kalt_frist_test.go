package keeper

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"
)

// Schnellpfad der Registrierung (registerHumanConcurrent), OFFEN.md, die
// Zeilen zum kalten Konto mit Zeile und zum Warten ohne Frist unter
// cs.mu.RLock: Eine kalte Adresse mit Zeile geht an den gesperrten Weg, die
// Verbindung holt der Weg hoechstens schnellpfadVerbindungFrist lang, und die
// Transaktion selbst hat keine Frist.

// regKaltTx: eine Registrierung mit Nullifier fuer addr.
func regKaltTx(addr string, n int) Transaction {
	return Transaction{Type: "register_human", Wallet: addr, Nullifier: fmt.Sprintf("0x%064x", n), TxHash: fmt.Sprintf("0xregkalt%06x", n)}
}

// summen: accountSetXOR, nullifierSetXOR und humanCount unter cs.mu.
func summen(cs *ChainState) ([32]byte, [32]byte, int64) {
	cs.mu.RLock()
	defer cs.mu.RUnlock()
	return cs.accountSetXOR, cs.nullifierSetXOR, cs.humanCountLocked()
}

// wieAusDB: Die Summen im Speicher sind die, die der Knoten beim Start aus
// der Datenbank rechnet (rebuildStateAccumulators liest jede Zeile von
// chain_accounts und nullifiers).
func wieAusDB(t *testing.T, cs *ChainState) {
	t.Helper()
	inhaberWieNeuBerechnet(t, cs)
	k, n, m := summen(cs)
	cs.mu.Lock()
	cs.rebuildStateAccumulators()
	cs.mu.Unlock()
	if k2, n2, m2 := summen(cs); k != k2 || n != n2 || m != m2 {
		t.Fatalf("Speicher und Datenbank weichen ab: Konten gleich %v, Nullifier gleich %v, Menschen %d/%d", k == k2, n == n2, m, m2)
	}
}

// zeileVon: Stand, Mensch, Nonce und Version der Zeile von addr; da=false
// ohne Zeile.
func zeileVon(t *testing.T, cs *ChainState, addr string) (stand float64, mensch bool, nonce, version int64, da bool) {
	t.Helper()
	rows, err := cs.db.Query(`SELECT balance::float8, is_human, naechste_nonce, version FROM chain_accounts WHERE lower(address) = $1`, addr)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	if !rows.Next() {
		return 0, false, 0, 0, false
	}
	if err := rows.Scan(&stand, &mensch, &nonce, &version); err != nil {
		t.Fatal(err)
	}
	return stand, mensch, nonce, version, true
}

// nichtsGeschrieben: Die Registrierung von tx hat weder den Speicher noch die
// Datenbank geaendert.
func nichtsGeschrieben(t *testing.T, cs *ChainState, tx Transaction, k, n [32]byte, m int64) {
	t.Helper()
	if imSpeicher(cs, tx.Wallet) {
		t.Error("das Konto steht im Speicher")
	}
	if k2, n2, m2 := summen(cs); k != k2 || n != n2 || m != m2 {
		t.Errorf("Summen geaendert: Konten gleich %v, Nullifier gleich %v, Menschen %d/%d", k == k2, n == n2, m, m2)
	}
	ausgangZeilen(t, cs, tx.TxHash, 0)
	var nz int
	if err := cs.db.QueryRow(`SELECT count(*) FROM nullifiers WHERE lower(wallet_address) = $1`, tx.Wallet).Scan(&nz); err != nil || nz != 0 {
		t.Errorf("Nullifier der Wallet in der Tabelle: %d (%v)", nz, err)
	}
}

// Missbrauch (Zeile zum kalten Konto mit Zeile): Die Adresse hat eine Zeile
// mit Guthaben und Nonce, steht aber nicht im Speicher. Vorher legte der
// Schnellpfad ein neues Konto an und ueberschrieb die Zeile (Version 0,
// UPSERT): Guthaben und Nonce weg, das Blatt der alten Zeile blieb in
// accountSetXOR. Jetzt nimmt er nicht teil und aendert nichts, und der
// gesperrte Weg (RegisterHumanAtomic) laedt das Konto und registriert es.
func TestRegisterHumanConcurrent_KaltMitZeile_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	addr := distTestAddr(0x5201)
	cs.mu.Lock()
	acc := &AccountState{Address: addr, Balance: NewDecimal(50), NaechsteNonce: 7, LastActivityAt: time.Now().Unix()}
	if err := cs.saveAccountToDB(acc); err != nil {
		cs.mu.Unlock()
		t.Fatal(err)
	}
	cs.mu.Unlock()
	kaltMachen(t, cs, addr)
	_, _, _, version, _ := zeileVon(t, cs, addr)
	k, n, m := summen(cs)
	tx := regKaltTx(addr, 0x5201)

	applied, err := cs.registerHumanConcurrent(addr, tx)
	if applied || err != nil {
		t.Fatalf("kaltes Konto mit Zeile: applied=%v, err=%v; erwartet false, nil (der gesperrte Weg laedt es)", applied, err)
	}
	nichtsGeschrieben(t, cs, tx, k, n, m)
	if s, mensch, nonce, v, da := zeileVon(t, cs, addr); !da || s != 50 || mensch || nonce != 7 || v != version {
		t.Fatalf("Zeile geaendert: da %v, Stand %v, Mensch %v, Nonce %d, Version %d (vorher %d)", da, s, mensch, nonce, v, version)
	}

	if err := cs.RegisterHumanAtomic(addr, tx); err != nil {
		t.Fatalf("RegisterHumanAtomic: %v", err)
	}
	if s, mensch, nonce, _, _ := zeileVon(t, cs, addr); s != 1050 || !mensch || nonce != 7 {
		t.Fatalf("nach der Registrierung: Stand %v, Mensch %v, Nonce %d; erwartet 1050, true, 7", s, mensch, nonce)
	}
	ausgangZeilen(t, cs, tx.TxHash, 1)
	wieAusDB(t, cs)
}

// Missbrauch (Zeile zum Warten ohne Frist): Der Pool ist voll, der Test haelt
// seine einzige Verbindung. Vorher wartete der Schnellpfad unter cs.mu.RLock
// ohne Grenze auf eine Verbindung (is_human, dann cs.db.Begin()), und ein
// Block wartete so lange vor cs.mu.Lock(). Jetzt gibt er nach
// schnellpfadVerbindungFrist auf, ohne etwas geaendert zu haben, und der
// Block bekommt die Sperre.
func TestRegisterHumanConcurrent_VollerPoolSperrtKeinenBlock_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	addr := distTestAddr(0x5202)
	tx := regKaltTx(addr, 0x5202)
	k, n, m := summen(cs)
	vorher := cs.db.Stats().MaxOpenConnections
	cs.db.SetMaxOpenConns(1)
	t.Cleanup(func() { cs.db.SetMaxOpenConns(vorher) })
	conn, err := cs.db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	freigeben := sync.OnceFunc(func() { conn.Close() })
	defer freigeben()

	var applied bool
	var dauer time.Duration
	wartendVorher := cs.db.Stats().WaitCount
	fertig := make(chan struct{})
	go func() {
		defer close(fertig)
		start := time.Now()
		applied, err = cs.registerHumanConcurrent(addr, tx)
		dauer = time.Since(start)
	}()
	// Warten, bis der Weg auf die Verbindung wartet: WaitCount steigt, sobald
	// er sich beim Pool einreiht, und cs.mu.RLock haelt er da schon.
	for bis := time.Now().Add(5 * time.Second); cs.db.Stats().WaitCount == wartendVorher; time.Sleep(time.Millisecond) {
		if time.Now().After(bis) {
			freigeben()
			<-fertig
			t.Fatalf("Testaufbau: der Weg wartete nach 5 s nicht auf eine Verbindung (applied=%v, err=%v)", applied, err)
		}
	}
	gesperrt := make(chan struct{})
	go func() { cs.mu.Lock(); cs.mu.Unlock(); close(gesperrt) }()
	select {
	case <-gesperrt:
	case <-time.After(schnellpfadVerbindungFrist + 3*time.Second):
		freigeben()
		<-fertig
		t.Fatalf("cs.mu.Lock() wartete laenger als %v auf den Schnellpfad, der auf eine Verbindung wartet", schnellpfadVerbindungFrist+3*time.Second)
	}
	<-fertig
	if applied || err != nil {
		t.Fatalf("bei vollem Pool: applied=%v, err=%v; erwartet false, nil", applied, err)
	}
	if dauer < schnellpfadVerbindungFrist {
		t.Fatalf("nach %v aufgegeben, vor der Frist %v: Der Weg wartete nicht auf eine Verbindung", dauer, schnellpfadVerbindungFrist)
	}
	freigeben()
	nichtsGeschrieben(t, cs, tx, k, n, m)
	if _, _, _, _, da := zeileVon(t, cs, addr); da {
		t.Fatal("bei vollem Pool wurde eine Zeile geschrieben")
	}

	// Mit freiem Pool genuegt dem Weg die eine Verbindung: Er fragt nur in
	// seiner Transaktion. Fragte er daneben ueber den Pool, wartete er hier
	// ohne Grenze auf eine zweite (t.Cleanup hebt die Grenze danach auf).
	ergebnis := make(chan error, 1)
	go func() {
		if applied, err := cs.registerHumanConcurrent(addr, tx); !applied || err != nil {
			ergebnis <- fmt.Errorf("applied=%v, err=%v", applied, err)
			return
		}
		ergebnis <- nil
	}()
	select {
	case err := <-ergebnis:
		if err != nil {
			t.Fatalf("mit freiem Pool: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("mit freiem Pool nach 10 s nicht fertig: Der Weg wartet auf eine zweite Verbindung")
	}
	wieAusDB(t, cs)
}

// Die Frist gilt nur dem Warten auf die Verbindung, nicht der Transaktion:
// Eine fremde, offene Transaktion haelt die Zeile der Adresse laenger als
// schnellpfadVerbindungFrist auf. Danach schreibt der Weg und committet, ohne
// Fehler und ohne Neustart. Mit einer Frist ueber die ganze Transaktion
// (cs.db.BeginTx mit Frist) schlueege er fehl, und ein Ablauf direkt vor dem
// Commit startete den Knoten neu (commitOderNeustart).
func TestRegisterHumanConcurrent_TransaktionOhneFrist_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	addr := distTestAddr(0x5203)
	tx := regKaltTx(addr, 0x5203)
	code, _ := neustartMerken(t, cs)
	_, _, m := summen(cs)
	fremd, err := cs.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer fremd.Rollback()
	if _, err := fremd.Exec(`INSERT INTO chain_accounts (address, balance, is_human, version) VALUES ($1, 0, false, 1)`, addr); err != nil {
		t.Fatal(err)
	}

	var applied bool
	fertig := make(chan struct{})
	go func() {
		defer close(fertig)
		applied, err = cs.registerHumanConcurrent(addr, tx)
	}()
	select {
	case <-fertig:
		t.Fatalf("Testaufbau: fertig, bevor die fremde Transaktion endete (applied=%v, err=%v)", applied, err)
	case <-time.After(schnellpfadVerbindungFrist + 500*time.Millisecond):
	}
	if err := fremd.Rollback(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-fertig:
	case <-time.After(10 * time.Second):
		t.Fatal("10 s nach dem Ende der fremden Transaktion nicht fertig")
	}
	if !applied || err != nil || *code != -1 {
		t.Fatalf("applied=%v, err=%v, Neustart-Code %d; erwartet true, nil, kein Neustart", applied, err, *code)
	}
	if s, mensch, _, _, _ := zeileVon(t, cs, addr); s != 1000 || !mensch {
		t.Fatalf("Zeile: Stand %v, Mensch %v; erwartet 1000, true", s, mensch)
	}
	if _, _, m2 := summen(cs); m2 != m+1 {
		t.Fatalf("Menschen %d, erwartet %d", m2, m+1)
	}
	wieAusDB(t, cs)
}

// wartetAufSperre: bis ein Vorgang auf eine Sperre der Verbindung mit der
// Prozessnummer pid wartet (pg_blocking_pids), hoechstens 10 s. Vorgaenge,
// die auf etwas anderes warten, zaehlen nicht.
func wartetAufSperre(t *testing.T, cs *ChainState, pid int) {
	t.Helper()
	for bis := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		var n int
		if err := cs.db.QueryRow(`SELECT count(*) FROM pg_stat_activity WHERE $1 = ANY(pg_blocking_pids(pid))`, pid).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n > 0 {
			return
		}
		if time.Now().After(bis) {
			t.Fatalf("Testaufbau: nach 10 s wartet kein Vorgang auf die Verbindung %d", pid)
		}
	}
}

// Missbrauch (Schreiber ohne cs.mu und Shard-Sperre): Eine fremde
// Transaktion legt die Zeile der Adresse an, nachdem der Weg gelesen hat,
// dass es keine gibt, und schreibt sie fest. Ohne Beanspruchung der Adresse
// ueberschrieb der UPSERT die fremde Zeile (Stand 50 -> 1000, Version 1 ->
// 2), und ihr Blatt fehlte in accountSetXOR. Jetzt legt das INSERT ... ON
// CONFLICT DO NOTHING nichts an, der Weg nimmt nicht teil, und die fremde
// Zeile bleibt, wie sie ist.
func TestRegisterHumanConcurrent_FremdeZeileFestgeschrieben_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	addr := distTestAddr(0x5204)
	tx := regKaltTx(addr, 0x5204)
	code, _ := neustartMerken(t, cs)
	k, n, m := summen(cs)
	fremd, err := cs.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer fremd.Rollback()
	if _, err := fremd.Exec(`INSERT INTO chain_accounts (address, balance, is_human, version) VALUES ($1, 50, false, 1)`, addr); err != nil {
		t.Fatal(err)
	}
	var fremdPID int
	if err := fremd.QueryRow(`SELECT pg_backend_pid()`).Scan(&fremdPID); err != nil {
		t.Fatal(err)
	}

	var applied bool
	fertig := make(chan struct{})
	go func() {
		defer close(fertig)
		applied, err = cs.registerHumanConcurrent(addr, tx)
	}()
	wartetAufSperre(t, cs, fremdPID) // der Weg sah keine Zeile und wartet auf die fremde
	if err := fremd.Commit(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-fertig:
	case <-time.After(10 * time.Second):
		t.Fatal("10 s nach dem Commit der fremden Transaktion nicht fertig")
	}
	if applied || err != nil || *code != -1 {
		t.Fatalf("applied=%v, err=%v, Neustart-Code %d; erwartet false, nil, kein Neustart", applied, err, *code)
	}
	if s, mensch, _, version, _ := zeileVon(t, cs, addr); s != 50 || mensch || version != 1 {
		t.Fatalf("fremde Zeile: Stand %v, Mensch %v, Version %d; erwartet 50, false, 1", s, mensch, version)
	}
	nichtsGeschrieben(t, cs, tx, k, n, m)
}
