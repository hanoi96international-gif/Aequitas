package keeper

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
)

// Eine Ueberweisung, die sich nicht buchen laesst, nimmt die uebrigen ihres
// Stapels nicht mit (stapel_teilen.go).

// stapelAusgang: die Hashes im Ausgangskorb, in der Reihenfolge der Bloecke,
// und was sie jedem Absender abziehen.
func stapelAusgang(t *testing.T, cs *ChainState) (hashes []string, abzug map[string]Decimal) {
	t.Helper()
	rows, err := cs.db.Query(`SELECT tx_json FROM pending_txs ORDER BY wal_seq, id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	abzug = map[string]Decimal{}
	for rows.Next() {
		var z []byte
		var tx Transaction
		if err := rows.Scan(&z); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(z, &tx); err != nil {
			t.Fatal(err)
		}
		hashes = append(hashes, tx.TxHash)
		abzug[tx.Wallet] = abzug[tx.Wallet].Add(NewDecimal(tx.Amount)).Add(NewDecimal(tx.Gebuehr))
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return hashes, abzug
}

func TestStapelTeilen_EineScheitertAllein_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	wirtschaftAn(t)
	jetzt := time.Now().Unix()
	a, b, arm, leer := distTestAddr(0x7001), distTestAddr(0x7002), distTestAddr(0x7003), distTestAddr(0x7004)
	ziel, voll := distTestAddr(0x7005), distTestAddr(0x7006)
	seedConcurrentTestAccount(t, cs, a, 500, jetzt)
	seedConcurrentTestAccount(t, cs, b, 500, jetzt)
	seedConcurrentTestAccount(t, cs, arm, 3, jetzt)
	seedNichtMensch(t, cs, voll, freiGrenze) // nimmt nichts mehr an: scheitert erst beim Buchen

	var batch []*transferBatchRequest
	will := map[string]string{} // Hash -> Fehler, "" heisst gebucht
	var gebucht []string
	dazu := func(from, to string, betrag float64, fehler string) {
		h := fmt.Sprintf("0xstapel%03d", len(batch))
		batch = append(batch, newBatchRequest(from, to, betrag, h))
		if will[h] = fehler; fehler == "" {
			gebucht = append(gebucht, h)
		}
	}
	dazu(a, ziel, 1, "")
	dazu(leer, ziel, 1, "insufficient balance") // kein Konto
	dazu(arm, ziel, 4, "insufficient balance")
	dazu(b, b, 1, "self-transfer not allowed")
	dazu(a, ziel, math.NaN(), "invalid transfer amount")
	// Genug, dass nach dem ersten Fehlschlag mehrere Stuecke entstehen.
	for i := 0; i < 2*stapelNachFehler+7; i++ {
		dazu([]string{a, b}[i%2], ziel, 1, "")
		if i%20 == 3 {
			dazu(b, voll, 1, "free address")
		}
	}
	dazu(arm, ziel, 2, "") // vom armen Konto geht, was gedeckt ist

	cs.processTransferBatch(batch)
	for i, req := range batch {
		h := req.pendingTxTemplate.TxHash
		select {
		case res := <-req.result:
			if (res.err == nil) != (will[h] == "") || res.err != nil && !strings.Contains(res.err.Error(), will[h]) {
				t.Errorf("%d (%s): %v, erwartet %q", i, h, res.err, will[h])
			}
			// Niemand liest, wer sonst im Stapel stand.
			if res.err != nil && strings.Contains(res.err.Error(), "0x") {
				t.Errorf("%d: der Fehler nennt eine Adresse: %v", i, res.err)
			}
		default:
			t.Errorf("%d (%s): keine Antwort", i, h)
		}
	}
	hashes, abzug := stapelAusgang(t, cs)
	if fmt.Sprint(hashes) != fmt.Sprint(gebucht) {
		t.Errorf("im Ausgang %v\nerwartet   %v", hashes, gebucht)
	}
	cs.mu.Lock()
	defer cs.mu.Unlock()
	for wallet, anfang := range map[string]float64{a: 500, b: 500, arm: 3} {
		acc, _ := cs.accounts.Get(wallet)
		if will := NewDecimal(anfang).Sub(abzug[wallet]); acc.Balance != will || abzug[wallet] == 0 {
			t.Errorf("%s: %v AEQ, erwartet %v", wallet, acc.Balance.Float(), will.Float())
		}
	}
	if acc, _ := cs.accounts.Get(voll); acc.Balance != NewDecimal(freiGrenze) {
		t.Errorf("das volle Konto hat %v AEQ", acc.Balance.Float())
	}
	vorher := cs.accountSetXOR
	cs.rebuildStateAccumulators()
	if cs.accountSetXOR != vorher {
		t.Error("die Summe der Konten passt nach dem Zurueckrollen nicht zur Datenbank")
	}
}

// MISSBRAUCH: Viele ungedeckte Ueberweisungen in einem Stapel kosten keine
// einzige zurueckgerollte Transaktion. Was sicher scheitert, steht fest, bevor
// gebucht wird; der erste Versuch beantwortet alle.
func TestStapelTeilen_SicherGescheiterteOhneNeuenVersuch_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	jetzt := time.Now().Unix()
	a, arm, leer, ziel := distTestAddr(0x7021), distTestAddr(0x7022), distTestAddr(0x7023), distTestAddr(0x7024)
	seedConcurrentTestAccount(t, cs, a, 500, jetzt)
	seedConcurrentTestAccount(t, cs, arm, 3, jetzt)
	for _, f := range []struct {
		name, from, to string
		betrag         float64
		fehler         string
	}{
		{"kein Konto", leer, ziel, 1, "insufficient balance"},
		{"zu wenig", arm, ziel, 4, "insufficient balance"},
		{"an sich selbst", a, strings.ToUpper(a), 1, "self-transfer not allowed"},
		{"keine Zahl", a, ziel, math.NaN(), "invalid transfer amount"},
	} {
		t.Run(f.name, func(t *testing.T) {
			batch := []*transferBatchRequest{newBatchRequest(a, ziel, 1, "0xv"+f.name+"1")}
			for i := 0; i < 60; i++ {
				batch = append(batch, newBatchRequest(f.from, f.to, f.betrag, fmt.Sprintf("0xv%s-%d", f.name, i)))
			}
			batch = append(batch, newBatchRequest(a, ziel, 1, "0xv"+f.name+"2"))
			if i, err := cs.stapelVersuchen(batch); err != nil {
				t.Fatalf("der Versuch bricht an Mitglied %d ab: %v", i, err)
			}
			for i, req := range batch {
				res := <-req.result
				if gut := i == 0 || i == len(batch)-1; gut != (res.err == nil) || !gut && !strings.Contains(res.err.Error(), f.fehler) {
					t.Errorf("%d: %v", i, res.err)
				}
			}
		})
	}
	// Ein Konto, das nur in der Datenbank steht, ist kein leeres.
	kaltMachen(t, cs, arm)
	cs.mu.Lock()
	defer cs.mu.Unlock()
	if err := cs.sicherNichtBuchbarLocked(t.Context(), newBatchRequest(arm, ziel, 3, "0xkalt")); err != nil {
		t.Errorf("kaltes Konto mit Deckung: %v", err)
	}
}

// Ein Fehler der Datenbank gehoert keiner einzelnen Ueberweisung: Alle bekommen
// ihn, und es bleibt bei einem Versuch. Sonst wartete ein Stapel bei jeder
// Ueberweisung noch einmal auf dieselbe Frist.
func TestStapelTeilen_DatenbankfehlerNurEinVersuch_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	a, alt, ziel := distTestAddr(0x7011), distTestAddr(0x7012), distTestAddr(0x7013)
	seedConcurrentTestAccount(t, cs, a, 500, time.Now().Unix())
	seedConcurrentTestAccount(t, cs, alt, 1, 1000)
	// Der Verfall von alt ist groesser als sein Guthaben und holt den Rest aus
	// dem Pool: Das schreibt mitten im Buchen, nicht erst am Ende des Stapels.
	cs.mu.Lock()
	cs.pool = &PoolState{ReserveAEQ: NewDecimal(50_000), ReserveTUSD: NewDecimal(50_000), TotalLPShares: NewDecimal(50_000)}
	acc, _ := cs.accounts.Get(alt)
	acc.LPShares = NewDecimal(50_000)
	err := errors.Join(cs.savePoolToDB(), cs.saveAccountToDB(acc))
	cs.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	// Nur das erste Schreiben scheitert: Ein zweiter Versuch gelaenge.
	weg := `DROP TRIGGER IF EXISTS kaputt ON liquidity_pool; DROP FUNCTION IF EXISTS kaputt; DROP SEQUENCE IF EXISTS versuche`
	if _, err := cs.db.Exec(`CREATE SEQUENCE versuche; CREATE FUNCTION kaputt() RETURNS trigger LANGUAGE plpgsql AS
		$$ BEGIN IF nextval('versuche') = 1 THEN RAISE EXCEPTION 'kaputt'; END IF; RETURN NEW; END $$;
		CREATE TRIGGER kaputt BEFORE UPDATE ON liquidity_pool FOR EACH ROW EXECUTE FUNCTION kaputt()`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := cs.db.Exec(weg); err != nil {
			t.Error(err)
		}
	})
	batch := []*transferBatchRequest{
		newBatchRequest(a, ziel, 1, "0xdb1"),
		newBatchRequest(alt, ziel, 0.5, "0xdb2"),
		newBatchRequest(a, ziel, 1, "0xdb3"),
	}
	cs.processTransferBatch(batch)
	for i, req := range batch {
		if res := <-req.result; res.err == nil || !isInternalError(res.err) {
			t.Errorf("%d: %v, erwartet der Fehler der Datenbank", i, res.err)
		}
	}
	if hashes, _ := stapelAusgang(t, cs); len(hashes) != 0 {
		t.Errorf("gebucht %v, obwohl jede einen Fehler bekam", hashes)
	}
}

func TestOhneMitglied(t *testing.T) {
	const n = 2*stapelNachFehler + 30
	stapel := make([]*transferBatchRequest, n)
	for i := range stapel {
		stapel[i] = &transferBatchRequest{amount: float64(i)}
	}
	for _, weg := range []int{0, 1, stapelNachFehler, n - 1} {
		naechste := 0
		for _, stueck := range ohneMitglied(stapel, weg) {
			if len(stueck) == 0 || len(stueck) > stapelNachFehler {
				t.Errorf("ohne %d: ein Stueck mit %d", weg, len(stueck))
			}
			for _, req := range stueck {
				if naechste == weg {
					naechste++
				}
				if int(req.amount) != naechste {
					t.Fatalf("ohne %d: %v an der Stelle von %d", weg, req.amount, naechste)
				}
				naechste++
			}
		}
		if naechste != n && !(weg == n-1 && naechste == n-1) {
			t.Errorf("ohne %d: nur bis %d", weg, naechste)
		}
	}
}

// Nach einer Panik ist offen, was gebucht ist, und ihr Text geht niemanden
// ausserhalb etwas an.
func TestStapelPanik_AusgangOffen(t *testing.T) {
	cs := newTestState()
	cs.accounts.Set("0xa", &AccountState{Address: "0xa", Balance: NewDecimal(10), LastActivityAt: time.Now().Unix()})
	cs.ausgangOhneDB = func(Transaction) { panic("geheim") }
	batch := []*transferBatchRequest{newBatchRequest("0xa", "0xb", 1, "0x1"), newBatchRequest("0xa", "0xb", 1, "0x2")}
	cs.processTransferBatch(batch)
	for i, req := range batch {
		res := <-req.result
		text, offen := failedTransferText("0xa", res.err)
		if !offen || text != internalUnknownText {
			t.Errorf("%d: %q, offen %v (%v)", i, text, offen, res.err)
		}
	}
}

func rohSenden(srv *EVMRPCServer, roh string) *RPCError {
	p, _ := json.Marshal(roh)
	_, rerr := srv.sendRawTransaction([]json.RawMessage{p}, nil)
	return rerr
}

// Solange eine Ueberweisung laeuft, gibt es keine Quittung, und stuerzt sie ab,
// auch danach nicht. Vorher stand "gelungen" schon vor dem Buchen da.
func TestSendRaw_QuittungErstNachDemBuchen(t *testing.T) {
	signierteUeberweisungenOverride.Store(1)
	t.Cleanup(func() { signierteUeberweisungenOverride.Store(math.MaxInt64) })
	wechselAb(t, math.MaxInt64)
	noteBlockProduced()
	cs := newTestState()
	srv := NewEVMRPCServer(&BlockDAG{state: cs}, cs)
	a, ziel := neuerTestSchluessel(t), neuerTestSchluessel(t).addr
	cs.accounts.Set(a.addr, &AccountState{Address: a.addr, Balance: NewDecimal(1000), LastActivityAt: time.Now().Unix()})
	quittung := func(hash string) any {
		p, _ := json.Marshal(hash)
		q, rerr := srv.getTransactionReceipt([]json.RawMessage{p})
		if rerr != nil {
			t.Fatal(rerr)
		}
		if q == nil {
			return nil
		}
		return q.(map[string]interface{})["status"]
	}
	for i, tx := range []Transaction{signiere(t, a, ziel, aeqWei(1), 0, 1926), signiereV7(t, a, ziel, aeqWei(1), 1)} {
		var mitten any = "nicht gebucht"
		cs.ausgangOhneDB = func(Transaction) { mitten = quittung(tx.TxHash) }
		if rerr := rohSenden(srv, tx.Roh); rerr != nil {
			t.Fatalf("%d: %v", i, rerr)
		}
		if danach := quittung(tx.TxHash); mitten != nil || danach != "0x1" {
			t.Errorf("%d: waehrend des Buchens %v, danach %v; erwartet keine und 0x1", i, mitten, danach)
		}
	}

	cs.ausgangOhneDB = func(Transaction) { panic("mitten im Buchen") }
	for i, tx := range []Transaction{signiere(t, a, ziel, aeqWei(1), 2, 1926), signiereV7(t, a, ziel, aeqWei(1), 3)} {
		func() {
			defer func() { recover() }()
			rohSenden(srv, tx.Roh)
			t.Errorf("%d: der Test braucht eine Panik", i)
		}()
		if q := quittung(tx.TxHash); q != nil {
			t.Errorf("%d: Quittung %v nach einem Absturz mitten im Buchen", i, q)
		}
	}
}

// Auch eine Transaktion, die nach dem Verbrauch der Nonce abgelehnt wird, zaehlt
// fuer die Verdraengung. Sonst blieben ihre Angaben fuer immer im Speicher.
func TestSendRaw_AbgelehnteWerdenVerdraengt(t *testing.T) {
	wechselAb(t, math.MaxInt64)
	noteBlockProduced()
	cs := newTestState()
	srv := NewEVMRPCServer(&BlockDAG{state: cs}, cs)
	a := neuerTestSchluessel(t)
	an := common.HexToAddress(neuerTestSchluessel(t).addr)
	for i, inner := range []*types.LegacyTx{
		{To: &an, Data: make([]byte, 100)},           // Aufruf eines fremden Vertrags
		{Data: []byte{1, 2, 3}},                      // Vertrag anlegen
		{To: &an},                                    // nichts zu tun
		{To: &an, Value: aeqWei(5)},                  // nicht gedeckt
		{To: &an, Value: aeqWei(5), Data: []byte{1}}, // zu kurz fuer einen Aufruf
	} {
		inner.Nonce, inner.Gas, inner.GasPrice = uint64(i), 21000, aeqWei(0)
		stx, err := types.SignNewTx(a.key, types.NewEIP155Signer(aeqWei(0).SetInt64(1926)), inner)
		if err != nil {
			t.Fatal(err)
		}
		roh, err := stx.MarshalBinary()
		if err != nil {
			t.Fatal(err)
		}
		rerr := rohSenden(srv, fmt.Sprintf("0x%x", roh))
		hash := stx.Hash().Hex()
		sh := srv.txMetaShardFor(hash)
		n := 0
		for _, h := range sh.order {
			if h == hash {
				n++
			}
		}
		if _, da := sh.senders[hash]; !da || n != 1 {
			t.Errorf("%d (%v): Eintrag %v, %d Mal im Ring; erwartet genau einmal", i, rerr, da, n)
		}
		// Ohne Datenbank kennt nur dieser Vermerk das Scheitern.
		if gelungen, da := sh.status[hash]; inner.Value != nil && inner.Data == nil && (gelungen || !da) {
			t.Errorf("%d (%v): Ausgang %v, vermerkt %v; erwartet gescheitert", i, rerr, gelungen, da)
		}
	}
}

// Der Ausgang steht beim Eintrag, mit allem, was dazugehoert. Ist der Eintrag
// schon verdraengt, schreibt der Ausgang keinen neuen: Ihn entfernte niemand
// mehr.
func TestAusgangFesthalten_NachVerdraengung(t *testing.T) {
	srv := &EVMRPCServer{}
	srv.initTxMetaShards()
	srv.ausgangFesthalten("0xweg", true, func(sh *txMetaShard) { sh.deployed["0xweg"] = "0x1" })
	sh := srv.txMetaShardFor("0xweg")
	if len(sh.status)+len(sh.deployed) != 0 {
		t.Errorf("Eintraege ohne Platz im Ring: %v %v", sh.status, sh.deployed)
	}
	sh.senders["0xweg"] = "0xa"
	srv.ausgangFesthalten("0xweg", true, func(sh *txMetaShard) { sh.deployed["0xweg"] = "0x1" })
	if !sh.status["0xweg"] || sh.deployed["0xweg"] != "0x1" {
		t.Errorf("Ausgang %v, Vertrag %v; erwartet beides beim Eintrag", sh.status, sh.deployed)
	}
}
