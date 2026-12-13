package keeper

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"sync"
	"testing"
	"time"
)

// OFFEN Nr. 104: Die Reservierung einer Nonce (eth_sendRawTransaction,
// oeffentlich) haelt die Sperre der Nonce-Shard des Absenders, die er mit
// allen Absendern derselben Shard teilt. Gelesen wird die Untergrenze ohne
// diese Sperre, jeder Zugriff auf evm_nonces hat eine Frist (nonceDBFrist),
// ein Lesefehler in LoadNonce kommt als Fehler und nicht als 0, und der
// Vorlauf eines Buendels beginnt nach nonceVorlaufFrist keinen Absender mehr.

// nonceGelesen: LoadNonce, die ein Lesefehler den Test beenden laesst.
func nonceGelesen(t *testing.T, cs *ChainState, addr string) uint64 {
	t.Helper()
	n, err := cs.LoadNonce(addr)
	if err != nil {
		t.Fatalf("LoadNonce(%s): %v", addr, err)
	}
	return n
}

// warmesKonto legt addr mit NaechsteNonce nonce in den Speicher: Die Kette ist
// ohne Datenbank zu lesen.
func warmesKonto(cs *ChainState, addr string, nonce int64) {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	cs.accounts.Set(addr, &AccountState{Address: addr, IsHuman: true, Balance: NewDecimal(10), NaechsteNonce: nonce})
}

// gleicheShard: eine Adresse ab Nummer ab, die in derselben Nonce-Shard liegt
// wie addr.
func gleicheShard(t *testing.T, srv *EVMRPCServer, addr string, ab int) string {
	t.Helper()
	ziel := srv.nonceShardFor(addr)
	for i := ab; i < ab+1_000_000; i++ {
		if a := distTestAddr(i); a != addr && srv.nonceShardFor(a) == ziel {
			return a
		}
	}
	t.Fatal("keine Adresse in derselben Shard gefunden")
	return ""
}

// Missbrauch: evm_nonces ist nicht zu lesen, die Kette schon (das Konto steht
// im Speicher, NaechsteNonce 3). Hat dieser Knoten schon weiter reserviert,
// steht das nur in evm_nonces. Eine 0 aus einem verschluckten Lesefehler gab
// eth_getTransactionCount und der Reservierung die 3 der Kette: Die Wallet
// bekam eine verbrauchte Nonce genannt, und die Shard behielt sie.
func TestLoadNonce_LesefehlerKommtAlsFehler(t *testing.T) {
	cs := newTestState()
	cs.db = zaehlDB(t)
	srv := NewEVMRPCServer(&BlockDAG{state: cs}, cs)
	addr := distTestAddr(0x6a01)
	warmesKonto(cs, addr, 3)

	if n, err := cs.LoadNonce(addr); err == nil {
		t.Fatalf("LoadNonce bei unlesbarem evm_nonces: %d ohne Fehler", n)
	}
	if n, err := cs.gespeicherteNonce(addr); err == nil {
		t.Fatalf("gespeicherteNonce bei unlesbarem evm_nonces: %d ohne Fehler", n)
	}
	param, _ := json.Marshal(addr)
	if a, f := srv.getTransactionCount([]json.RawMessage{param}); f == nil || f.Message != nonceUnbekannt {
		t.Errorf("eth_getTransactionCount bei unlesbarem evm_nonces: %v %+v, erwartet %q", a, f, nonceUnbekannt)
	}
	if f := srv.reserveNoncePerItem(nonceTestTx(3), addr); f == nil || f.Message != nonceUnbekannt {
		t.Errorf("Reservierung bei unlesbarem evm_nonces: %+v, erwartet %q", f, nonceUnbekannt)
	}
	if w := shardWert(srv, addr); w != 0 {
		t.Errorf("die Shard behielt %d bei unlesbarem evm_nonces", w)
	}
}

// Das Gelesene hebt die Shard nur an: Reservierte eine andere Anfrage,
// waehrend diese las, steht dort schon mehr.
func TestUebernimmUntergrenze_NurAnheben(t *testing.T) {
	s := &nonceShard{nonces: map[string]uint64{"a": 7}}
	uebernimmUntergrenze(s, "a", 5)
	uebernimmUntergrenze(s, "b", 0)
	if s.nonces["a"] != 7 {
		t.Errorf("gesenkt auf %d", s.nonces["a"])
	}
	if _, da := s.nonces["b"]; da {
		t.Error("0 als Wert eingetragen")
	}
	uebernimmUntergrenze(s, "a", 9)
	if s.nonces["a"] != 9 {
		t.Errorf("nicht angehoben: %d", s.nonces["a"])
	}
}

// Ein Aufrufer, der aufgegeben hat, kommt nicht mehr in den Befehl; von zwei
// Anfragen fuer dieselbe Adresse bleibt die erste, die zweite bekommt einen
// Fehler. Sonst traefe ein Befehl dieselbe Zeile zweimal, und beide hoerten
// "reserviert".
func TestNonceBuendelOrdnen(t *testing.T) {
	neu := func(a string, e, n uint64) *nonceReserveRequest {
		return &nonceReserveRequest{address: a, expected: e, next: n, result: make(chan nonceReserveResult, 1)}
	}
	a1, a2, b, c := neu("a", 5, 6), neu("a", 5, 7), neu("b", 1, 2), neu("c", 3, 4)
	c.aufgegeben.Store(true)
	gueltig, doppelt := nonceBuendelOrdnen([]*nonceReserveRequest{a1, c, a2, b})
	if len(gueltig) != 2 || gueltig[0] != a1 || gueltig[1] != b {
		t.Fatalf("gueltig %v", gueltig)
	}
	if len(doppelt) != 1 || doppelt[0] != a2 {
		t.Fatalf("doppelt %v", doppelt)
	}

	cs := newTestState()
	a1, a2, b, c = neu("a", 5, 6), neu("a", 5, 7), neu("b", 1, 2), neu("c", 3, 4)
	c.aufgegeben.Store(true)
	cs.processNonceBatch([]*nonceReserveRequest{a1, c, a2, b})
	if r := <-a1.result; !r.reserved || r.err != nil {
		t.Errorf("erste Anfrage: %+v", r)
	}
	if r := <-a2.result; r.reserved || !errors.Is(r.err, errNonceDoppeltImBuendel) {
		t.Errorf("zweite Anfrage fuer dieselbe Adresse: %+v", r)
	}
	if r := <-b.result; !r.reserved || r.err != nil {
		t.Errorf("andere Adresse: %+v", r)
	}
	select {
	case r := <-c.result:
		t.Errorf("aufgegebene Anfrage beantwortet: %+v", r)
	default:
	}
}

// Ein Sammler, der nicht abholt oder nicht antwortet, haelt den Aufrufer
// hoechstens bis zur Frist; danach ist die Anfrage als aufgegeben markiert.
func TestReserveNonceBatched_Frist(t *testing.T) {
	for _, fall := range []struct {
		name  string
		kanal chan *nonceReserveRequest
	}{
		{"Sammler holt nicht ab", make(chan *nonceReserveRequest)},
		{"Sammler antwortet nicht", make(chan *nonceReserveRequest, 1)},
	} {
		t.Run(fall.name, func(t *testing.T) {
			cs := newTestState()
			cs.nonceBatchOnce.Do(func() { cs.nonceBatchCh = fall.kanal })
			ctx, abbruch := context.WithTimeout(context.Background(), 200*time.Millisecond)
			defer abbruch()
			start := time.Now()
			ok, err := cs.reserveNonceBatched(ctx, "0xabc", 5, 6)
			if d := time.Since(start); d > 2*time.Second {
				t.Fatalf("wartete %v", d)
			}
			if ok || !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("ok=%v err=%v, erwartet die abgelaufene Frist", ok, err)
			}
			if cap(fall.kanal) == 1 {
				req := <-fall.kanal
				if !req.aufgegeben.Load() {
					t.Error("die Anfrage ist nicht als aufgegeben markiert")
				}
			}
		})
	}
}

// voller Pool: eine Verbindung, und die haelt der Test.
func vollerPool(t *testing.T, cs *ChainState) (freigeben func()) {
	t.Helper()
	vorher := cs.db.Stats().MaxOpenConnections
	cs.db.SetMaxOpenConns(1)
	t.Cleanup(func() { cs.db.SetMaxOpenConns(vorher) })
	conn, err := cs.db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	f := sync.OnceFunc(func() { conn.Close() })
	t.Cleanup(f)
	return f
}

// innerhalb: fn laeuft in einer Goroutine und muss nach mindestens min und
// hoechstens max fertig sein.
func innerhalb(t *testing.T, name string, min, max time.Duration, fn func()) chan struct{} {
	t.Helper()
	fertig := make(chan struct{})
	start := time.Now()
	go func() {
		defer close(fertig)
		fn()
		if d := time.Since(start); d < min || d > max {
			t.Errorf("%s: fertig nach %v, erwartet zwischen %v und %v", name, d, min, max)
		}
	}()
	return fertig
}

// Missbrauch (voller Pool): Jede Anfrage an evm_nonces wartet auf eine
// Verbindung. Vorher wartete die Reservierung eines neuen Absenders ohne
// Frist und unter der Sperre seiner Nonce-Shard -- und mit ihr jeder Absender
// derselben Shard, auch einer, dessen Nonce die Shard schon kennt.
// eth_getTransactionCount, die Reservierung selbst, der Nachtrag und der
// Befehl des Sammlers warteten ebenfalls ohne Grenze.
func TestNonceFrist_VollerPool_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	srv := NewEVMRPCServer(&BlockDAG{state: cs}, cs)
	withProducedAt(t, time.Now().Unix())
	vorher := signierteUeberweisungenOverride.Load()
	signierteUeberweisungenOverride.Store(math.MaxInt64)
	t.Cleanup(func() { signierteUeberweisungenOverride.Store(vorher) })

	kalt := distTestAddr(0x6b01)
	nachbar := gleicheShard(t, srv, kalt, 0x6c00)
	frage := distTestAddr(0x6b02)
	neu := distTestAddr(0x6b03)         // ohne Zeile: ReserveNonce legt sie an
	mitNachtrag := distTestAddr(0x6b04) // offener Nachtrag vor dem Compare-and-swap
	var buendelKonten []string
	for i := 0; i < 6; i++ {
		buendelKonten = append(buendelKonten, distTestAddr(0x6d01+i))
	}
	for _, a := range append([]string{kalt, nachbar, frage, neu, mitNachtrag}, buendelKonten...) {
		if _, err := cs.db.Exec(`DELETE FROM evm_nonces WHERE address = $1`, a); err != nil {
			t.Fatal(err)
		}
	}
	kaltesKonto(t, cs, kalt, 9)
	kaltesKonto(t, cs, frage, 9)
	if _, err := cs.db.Exec(`INSERT INTO evm_nonces (address, nonce) VALUES ($1, 4)`, nachbar); err != nil {
		t.Fatal(err)
	}
	s := srv.nonceShardFor(nachbar)
	s.mu.Lock()
	s.nonces[nachbar] = 4
	s.mu.Unlock()
	// Ein offener Nachtrag, ohne den Schreiber im Hintergrund (er laeuft erst
	// nach dem ersten merkeNonceNachtrag): ReserveNonce schreibt ihn selbst,
	// vor dem Compare-and-swap.
	cs.nonceNachtrag.mu.Lock()
	if cs.nonceNachtrag.offen != nil {
		cs.nonceNachtrag.mu.Unlock()
		t.Fatal("der Schreiber der Nachtraege laeuft schon")
	}
	cs.nonceNachtrag.offen = map[string]uint64{mitNachtrag: 7}
	cs.nonceNachtrag.mu.Unlock()

	freigeben := vollerPool(t, cs)
	start := time.Now()
	grenze := nonceDBFrist + time.Second

	var fehlerKalt, fehlerFrage *RPCError
	var antwortFrage interface{}
	var errReserve, errNachtrag, errNeu, errMitNachtrag error
	var okReserve, okNeu, okMitNachtrag bool
	param, _ := json.Marshal(frage)
	fertig := []chan struct{}{
		innerhalb(t, "Reservierung eines neuen Absenders", nonceDBFrist, grenze, func() {
			fehlerKalt = srv.reserveNoncePerItem(nonceTestTx(9), kalt)
		}),
		innerhalb(t, "eth_getTransactionCount", nonceDBFrist, grenze, func() {
			antwortFrage, fehlerFrage = srv.getTransactionCount([]json.RawMessage{param})
		}),
		innerhalb(t, "ReserveNonce", nonceDBFrist, grenze, func() {
			okReserve, errReserve = cs.ReserveNonce(nachbar, 4, 5)
		}),
		innerhalb(t, "ReserveNonce, Zeile anlegen", nonceDBFrist, grenze, func() {
			okNeu, errNeu = cs.ReserveNonce(neu, 0, 1)
		}),
		innerhalb(t, "ReserveNonce mit offenem Nachtrag", nonceDBFrist, grenze, func() {
			okMitNachtrag, errMitNachtrag = cs.ReserveNonce(mitNachtrag, 7, 8)
		}),
		innerhalb(t, "Nachtrag", nonceDBFrist, grenze, func() {
			ctx, abbruch := context.WithTimeout(context.Background(), nonceDBFrist)
			defer abbruch()
			errNachtrag = cs.schreibeNonceNachtraegeMap(ctx, map[string]uint64{nachbar: 7})
		}),
	}

	// Die Sperre der Shard ist frei, waehrend die Reservierung von kalt auf
	// eine Verbindung wartet: Der Nachbar in derselben Shard wartet nicht mit.
	time.Sleep(300 * time.Millisecond)
	gesperrt := make(chan struct{})
	go func() { s.mu.Lock(); s.mu.Unlock(); close(gesperrt) }()
	select {
	case <-gesperrt:
	case <-time.After(500 * time.Millisecond):
		freigeben()
		for _, f := range fertig {
			<-f
		}
		t.Fatal("die Sperre der Shard wartet auf eine Reservierung, die auf eine Verbindung wartet")
	}
	for _, f := range fertig {
		select {
		case <-f:
		case <-time.After(grenze + 5*time.Second):
			freigeben()
			<-f
			t.Fatalf("eine Anfrage an evm_nonces wartete laenger als %v", grenze+5*time.Second)
		}
	}
	if fehlerKalt == nil || fehlerKalt.Message != nonceUnbekannt {
		t.Errorf("Reservierung bei vollem Pool: %+v, erwartet %q", fehlerKalt, nonceUnbekannt)
	}
	if antwortFrage != nil || fehlerFrage == nil || fehlerFrage.Message != nonceUnbekannt {
		t.Errorf("eth_getTransactionCount bei vollem Pool: %v %+v, erwartet %q", antwortFrage, fehlerFrage, nonceUnbekannt)
	}
	if okReserve || errReserve == nil {
		t.Errorf("ReserveNonce bei vollem Pool: ok=%v err=%v", okReserve, errReserve)
	}
	if okNeu || errNeu == nil {
		t.Errorf("ReserveNonce (Zeile anlegen) bei vollem Pool: ok=%v err=%v", okNeu, errNeu)
	}
	if okMitNachtrag || errMitNachtrag == nil {
		t.Errorf("ReserveNonce mit offenem Nachtrag bei vollem Pool: ok=%v err=%v", okMitNachtrag, errMitNachtrag)
	}
	if errNachtrag == nil {
		t.Error("Nachtrag bei vollem Pool ohne Fehler")
	}
	if w := shardWert(srv, kalt); w != 0 {
		t.Errorf("die Shard behielt %d bei vollem Pool", w)
	}

	// Der Vorlauf eines Buendels mit sechs neuen Absendern: Jeder wartet bis
	// zu nonceDBFrist auf evm_nonces. Nach nonceVorlaufFrist beginnt er keinen
	// weiteren, und deren Posten antworten wiederholbar.
	var posten []*precomputedSendTx
	for _, a := range buendelKonten {
		posten = append(posten, &precomputedSendTx{tx: nonceTestTx(0), sender: a}, &precomputedSendTx{tx: nonceTestTx(1), sender: a})
	}
	<-innerhalb(t, "Vorlauf des Buendels", nonceVorlaufFrist, nonceVorlaufFrist+grenze, func() {
		srv.preReserveBatchNonces(posten, allIndexes(len(posten)))
	})
	for i, p := range posten {
		if p.nonceReserved || !p.untergrenzeUnbekannt {
			t.Errorf("Posten %d (%s) bei vollem Pool: reserviert=%v unbekannt=%v", i, p.sender, p.nonceReserved, p.untergrenzeUnbekannt)
		}
	}

	// Der Befehl des Sammlers hat seine eigene Frist: Er wartet nicht bis zur
	// Freigabe des Pools und schreibt dann eine Reservierung, die ihr
	// Aufrufer laengst als gescheitert gemeldet hat.
	if d := nonceDBFrist + time.Second - time.Since(start); d > 0 {
		time.Sleep(d)
	}
	freigeben()
	time.Sleep(500 * time.Millisecond)
	if n := nonceGelesen(t, cs, nachbar); n != 4 {
		t.Errorf("evm_nonces des Nachbarn %d nach der Freigabe, erwartet 4: der Sammler schrieb nach der Frist", n)
	}
	for a, w := range map[string]uint64{neu: 0, mitNachtrag: 0} {
		if n := nonceGelesen(t, cs, a); n != w {
			t.Errorf("evm_nonces von %s %d nach der Freigabe, erwartet %d: geschrieben nach der Frist", a, n, w)
		}
	}
	if t.Failed() {
		return
	}

	// Mit freiem Pool gilt die Kette (9).
	if f := srv.reserveNoncePerItem(nonceTestTx(9), kalt); f != nil {
		t.Errorf("Reservierung mit freiem Pool: %v", f.Message)
	}
	if w := shardWert(srv, kalt); w != 10 {
		t.Errorf("Shard %d mit freiem Pool, erwartet 10", w)
	}
}

// Missbrauch: Waehrend die Reservierung die Untergrenze liest (ohne Sperre),
// reserviert eine andere Anfrage desselben Absenders weiter. Das Gelesene
// darf die Shard nicht zuruecksetzen, sonst ginge dieselbe Nonce zweimal
// durch die Reservierung.
func TestNonceFrist_GelesenesSenktDieShardNicht_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	srv := NewEVMRPCServer(&BlockDAG{state: cs}, cs)
	kalt := distTestAddr(0x6e01)
	if _, err := cs.db.Exec(`DELETE FROM evm_nonces WHERE address = $1`, kalt); err != nil {
		t.Fatal(err)
	}
	kaltesKonto(t, cs, kalt, 9)
	s := srv.nonceShardFor(kalt)

	sperre, err := cs.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	freigeben := sync.OnceFunc(func() { sperre.Rollback() })
	defer freigeben()
	if _, err := sperre.Exec(`LOCK TABLE evm_nonces IN ACCESS EXCLUSIVE MODE`); err != nil {
		t.Fatal(err)
	}
	var f *RPCError
	fertig := innerhalb(t, "Reservierung", 0, nonceDBFrist+time.Second, func() {
		f = srv.reserveNoncePerItem(nonceTestTx(9), kalt)
	})
	time.Sleep(300 * time.Millisecond)
	gesetzt := make(chan struct{})
	go func() {
		s.mu.Lock()
		s.nonces[kalt] = 12
		s.mu.Unlock()
		close(gesetzt)
	}()
	select {
	case <-gesetzt:
	case <-time.After(500 * time.Millisecond):
		t.Error("die Sperre der Shard wartet auf das Lesen der Untergrenze")
	}
	time.Sleep(500 * time.Millisecond)
	freigeben()
	<-fertig
	<-gesetzt
	if f == nil || !strings.HasPrefix(f.Message, "nonce too low") {
		t.Errorf("Reservierung der 9 nach einer Reservierung bis 12: %+v, erwartet \"nonce too low\"", f)
	}
	if w := shardWert(srv, kalt); w != 12 {
		t.Errorf("Shard %d, erwartet 12", w)
	}
}

// Missbrauch: Scheitert der Compare-and-swap, liest die Reservierung neu,
// ohne die Sperre. Reserviert inzwischen eine andere Anfrage weiter, bleibt
// deren Wert in der Shard.
func TestNonceFrist_NeuLesenNachCASSenktDieShardNicht_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	srv := NewEVMRPCServer(&BlockDAG{state: cs}, cs)
	kalt := distTestAddr(0x6f01)
	kaltesKonto(t, cs, kalt, 9)
	if _, err := cs.db.Exec(`INSERT INTO evm_nonces (address, nonce) VALUES ($1, 4)
		ON CONFLICT (address) DO UPDATE SET nonce = 4`, kalt); err != nil {
		t.Fatal(err)
	}
	s := srv.nonceShardFor(kalt)
	s.mu.Lock()
	s.nonces[kalt] = 2 // stimmt nicht mit evm_nonces: der Compare-and-swap scheitert
	s.mu.Unlock()

	sperre, err := cs.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	freigeben := sync.OnceFunc(func() { sperre.Rollback() })
	defer freigeben()
	if _, err := sperre.Exec(`LOCK TABLE chain_accounts IN ACCESS EXCLUSIVE MODE`); err != nil {
		t.Fatal(err)
	}
	var f *RPCError
	fertig := innerhalb(t, "Reservierung", 0, kontoAnsichtFrist+time.Second, func() {
		f = srv.reserveNoncePerItem(nonceTestTx(2), kalt)
	})
	time.Sleep(500 * time.Millisecond)
	gesetzt := make(chan struct{})
	go func() {
		s.mu.Lock()
		s.nonces[kalt] = 20
		s.mu.Unlock()
		close(gesetzt)
	}()
	select {
	case <-gesetzt:
	case <-time.After(500 * time.Millisecond):
		t.Error("die Sperre der Shard wartet auf das Neulesen nach dem Compare-and-swap")
	}
	time.Sleep(500 * time.Millisecond)
	freigeben()
	<-fertig
	<-gesetzt
	if f == nil || !strings.HasPrefix(f.Message, "nonce already reserved") {
		t.Errorf("Reservierung mit falschem Wert der Shard: %+v, erwartet \"nonce already reserved\"", f)
	}
	if w := shardWert(srv, kalt); w != 20 {
		t.Errorf("Shard %d, erwartet 20", w)
	}
}
