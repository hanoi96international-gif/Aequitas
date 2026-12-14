package keeper

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"
)

// OFFEN Nr. 143: reloadPoolFromDB las den Pool immer ueber cs.db, also ueber
// eine andere Verbindung als die Transaktion des Vorgangs. Beim Nachspielen
// eines Blocks mit zwei Vorgaengen am Pool sah der zweite darum den Stand von
// vor dem Block und ueberschrieb die Wirkung des ersten auf den Pool, waehrend
// dessen Konten belastet blieben. reloadPoolFromDBCtx liest jetzt ueber die
// Transaktion des Vorgangs, ohne sie ueber den Pool mit Frist.

// poolTestKnoten: ein Knoten mit Datenbank, der Pool bei 1000/1000/1000 und
// drei Konten mit je 100 AEQ und 100 tUSD; das dritte haelt 5 Anteile.
func poolTestKnoten(t *testing.T, datei string) (*ChainState, [3]string) {
	t.Helper()
	truncateDistTestTables(t)
	cs := testKnoten(t, datei)
	if !cs.useDB {
		t.Fatal("keine Datenbank")
	}
	konten := [3]string{distTestAddr(381), distTestAddr(382), distTestAddr(383)}
	cs.mu.Lock()
	defer cs.mu.Unlock()
	cs.pool = &PoolState{ReserveAEQ: NewDecimal(1000), ReserveTUSD: NewDecimal(1000), TotalLPShares: NewDecimal(1000)}
	if err := cs.savePoolToDBCtx(context.Background()); err != nil {
		t.Fatal(err)
	}
	for i, k := range konten {
		acc := &AccountState{Address: k, Balance: NewDecimal(100), TUsdBalance: NewDecimal(100)}
		if i == 2 {
			acc.LPShares = NewDecimal(5)
		}
		cs.accounts.Set(k, acc)
		if err := cs.saveAccountToDB(acc); err != nil {
			t.Fatal(err)
		}
	}
	return cs, konten
}

type poolStand struct{ aeq, tusd, lp float64 }

func poolInDB(t *testing.T, cs *ChainState) poolStand {
	t.Helper()
	var p poolStand
	if err := cs.db.QueryRow(poolLesenSQL).Scan(&p.aeq, &p.tusd, &p.lp); err != nil {
		t.Fatal(err)
	}
	return p
}

func poolImSpeicher(cs *ChainState) poolStand {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	return poolStand{cs.pool.ReserveAEQ.Float(), cs.pool.ReserveTUSD.Float(), cs.pool.TotalLPShares.Float()}
}

// poolVorgaenge: Tausch AEQ -> tUSD (Konto 0), Einzahlung (Konto 1), Abzug
// von 5 Anteilen (Konto 2), in dieser Reihenfolge.
func poolVorgaenge(k [3]string) []Transaction {
	return []Transaction{
		{Type: "swap_aeq_tusd", Wallet: k[0], Amount: 10, AmountOut: 9},
		{Type: "add_liquidity", Wallet: k[1], Amount: 10, AmountOut: 10, LPShares: 10},
		{Type: "remove_liquidity", Wallet: k[2], Amount: 5},
	}
}

// poolSzenario spielt die drei Vorgaenge in einem Block oder in drei Bloecken
// nach und gibt den Pool (Datenbank) und die drei Konten zurueck.
func poolSzenario(t *testing.T, einBlock bool) (poolStand, [3][3]float64) {
	t.Helper()
	cs, k := poolTestKnoten(t, "unused-pool-szenario-test.json")
	dag := nachspielDAG(cs)
	code, _ := neustartMerken(t, cs)
	jetzt := time.Now().Unix()
	txs := poolVorgaenge(k)
	var bloecke []*Block
	if einBlock {
		bloecke = []*Block{{Height: 1, Hash: "pool-ein-block", Timestamp: jetzt, Transactions: txs}}
	} else {
		for i, tx := range txs {
			bloecke = append(bloecke, &Block{Height: int64(i + 1), Hash: "pool-block-" + string(rune('a'+i)), Timestamp: jetzt, Transactions: []Transaction{tx}})
		}
	}
	for _, b := range bloecke {
		if !dag.replayTransactions(b, false) {
			t.Fatalf("%s nicht nachgespielt", b.Hash)
		}
	}
	if *code != -1 {
		t.Fatalf("Neustart (Code %d)", *code)
	}
	p := poolInDB(t, cs)
	if s := poolImSpeicher(cs); s != p {
		t.Fatalf("Pool im Speicher %+v, in der Datenbank %+v", s, p)
	}
	var konten [3][3]float64
	for i, a := range k {
		if err := cs.db.QueryRow(`SELECT balance, tusd_balance, lp_shares FROM chain_accounts WHERE address = $1`, a).
			Scan(&konten[i][0], &konten[i][1], &konten[i][2]); err != nil {
			t.Fatal(err)
		}
	}
	return p, konten
}

// MISSBRAUCH: Tausch, Einzahlung und Abzug in einem Block ergeben denselben
// Pool und dieselben Konten wie in drei Bloecken. Vorher setzten Einzahlung
// und Abzug den Pool auf den Stand vor dem Block zurueck: Die Reserve verlor
// den Einsatz des Tauschs, und der Abzug rechnete mit der alten Reserve.
func TestNachspielen_PoolVorgaengeEinBlockWieEinzeln_RealDB(t *testing.T) {
	einzelnPool, einzelnKonten := poolSzenario(t, false)
	zusammenPool, zusammenKonten := poolSzenario(t, true)
	if zusammenPool != einzelnPool {
		t.Fatalf("Pool nach einem Block %+v, nach drei Bloecken %+v", zusammenPool, einzelnPool)
	}
	if zusammenKonten != einzelnKonten {
		t.Fatalf("Konten nach einem Block %v, nach drei Bloecken %v", zusammenKonten, einzelnKonten)
	}
}

// MISSBRAUCH: Zwei Einzahlungen zu je 10 AEQ und 10 tUSD in einem Block. Die
// Reserve waechst um beide, nicht nur um die zweite.
func TestNachspielen_ZweiEinzahlungenEinBlock_RealDB(t *testing.T) {
	cs, k := poolTestKnoten(t, "unused-pool-zwei-einzahlungen-test.json")
	dag := nachspielDAG(cs)
	code, _ := neustartMerken(t, cs)
	b := &Block{Height: 1, Hash: "pool-zwei-einzahlungen", Timestamp: time.Now().Unix(), Transactions: []Transaction{
		{Type: "add_liquidity", Wallet: k[0], Amount: 10, AmountOut: 10, LPShares: 10},
		{Type: "add_liquidity", Wallet: k[1], Amount: 10, AmountOut: 10, LPShares: 10},
	}}
	if !dag.replayTransactions(b, false) {
		t.Fatal("nicht nachgespielt")
	}
	if *code != -1 {
		t.Fatalf("Neustart (Code %d)", *code)
	}
	soll := poolStand{1020, 1020, 1020}
	if p := poolInDB(t, cs); p != soll {
		t.Fatalf("Pool %+v, erwartet %+v: eine Einzahlung ging verloren", p, soll)
	}
	if p := poolImSpeicher(cs); p != soll {
		t.Fatalf("Pool im Speicher %+v, erwartet %+v", p, soll)
	}
}

// MISSBRAUCH (eine Verbindung): Die Transaktion des Vorgangs haelt die
// einzige Verbindung des Pools und hat liquidity_pool schon geaendert.
// reloadPoolFromDBCtx liest ueber sie, sofort und mit ihrem eigenen Stand.
// Ueber cs.db wartete es ohne Grenze auf eine zweite Verbindung.
func TestReloadPoolFromDBCtx_LiestUeberDieTransaktion_RealDB(t *testing.T) {
	cs, _ := poolTestKnoten(t, "unused-pool-ueber-tx-test.json")
	vorher := cs.db.Stats().MaxOpenConnections
	cs.db.SetMaxOpenConns(1)
	t.Cleanup(func() { cs.db.SetMaxOpenConns(vorher) })
	tx, err := cs.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`UPDATE liquidity_pool SET reserve_aeq = 777, reserve_tusd = 888, total_lp_shares = 999 WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	fertig := make(chan error, 1)
	go func() {
		cs.mu.Lock()
		defer cs.mu.Unlock()
		fertig <- cs.reloadPoolFromDBCtx(withTx(context.Background(), tx))
	}()
	select {
	case err := <-fertig:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("reloadPoolFromDBCtx wartet auf eine Verbindung neben der Transaktion")
	}
	if p := poolImSpeicher(cs); p != (poolStand{777, 888, 999}) {
		t.Fatalf("Pool im Speicher %+v: nicht der Stand der Transaktion", p)
	}
}

// MISSBRAUCH (voller Pool, keine Transaktion): reloadPoolFromDBCtx gibt nach
// poolLeseFrist einen Fehler zurueck, statt ohne Grenze zu warten, und laesst
// den Speicher, wie er ist. Der Fehler durch die eigene Frist zaehlt in
// pool_lesen (der ctx des Aufrufers ist nicht abgelaufen).
func TestReloadPoolFromDBCtx_VollerPoolMitFrist_RealDB(t *testing.T) {
	cs, _ := poolTestKnoten(t, "unused-pool-frist-test.json")
	poolLesenZuruecksetzen(t)
	cs.mu.Lock()
	cs.pool.ReserveAEQ = NewDecimal(555)
	cs.mu.Unlock()
	vollerPool(t, cs)
	var err error
	fertig := innerhalb(t, "reloadPoolFromDBCtx bei vollem Pool", poolLeseFrist-time.Second, poolLeseFrist+5*time.Second, func() {
		cs.mu.Lock()
		defer cs.mu.Unlock()
		err = cs.reloadPoolFromDBCtx(context.Background())
	})
	select {
	case <-fertig:
	case <-time.After(poolLeseFrist + 15*time.Second):
		t.Fatal("reloadPoolFromDBCtx wartet bei vollem Pool ohne Grenze")
	}
	if err == nil {
		t.Fatal("bei vollem Pool ohne Fehler")
	}
	if p := poolImSpeicher(cs); p.aeq != 555 {
		t.Fatalf("Speicher veraendert (%v), obwohl nichts gelesen wurde", p.aeq)
	}
	if f, folge, _ := poolLesenZahlen(t); f != 1 || folge != 1 {
		t.Fatalf("Fehler durch poolLeseFrist nicht gezaehlt: fehler=%d, fehler_in_folge=%d", f, folge)
	}
}

// MISSBRAUCH (fail-closed): Ist die Transaktion des Vorgangs schon
// gescheitert, gibt reloadPoolFromDBCtx den Fehler zurueck; der Aufrufer
// rechnet nicht mit dem Speicher weiter. Ebenso bricht die Einzahlung ab.
func TestReloadPoolFromDBCtx_GescheiterteTransaktionMeldetFehler_RealDB(t *testing.T) {
	cs, k := poolTestKnoten(t, "unused-pool-tx-kaputt-test.json")
	tx, err := cs.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`SELECT 1/0`); err == nil {
		t.Fatal("Testaufbau: SELECT 1/0 ohne Fehler")
	}
	ctx := withTx(context.Background(), tx)
	cs.mu.Lock()
	defer cs.mu.Unlock()
	if err := cs.reloadPoolFromDBCtx(ctx); err == nil {
		t.Fatal("Lesen in einer gescheiterten Transaktion ohne Fehler")
	}
	if err := cs.addLiquidityDeltaLocked(ctx, k[0], 10, 10, 10, 0, time.Now().Unix()); err == nil {
		t.Fatal("Einzahlung ohne lesbaren Pool ohne Fehler")
	}
	if cs.pool.ReserveAEQ.Float() != 1000 {
		t.Fatalf("Pool im Speicher veraendert: %v", cs.pool.ReserveAEQ.Float())
	}
}

// MISSBRAUCH (fail-closed, H1 der Pruefung von #823): Ist der ctx des
// Vorgangs abgebrochen, liest reloadPoolFromDBCtx auch in der Transaktion
// nicht, sondern gibt context.Canceled zurueck; der Speicher bleibt, wie er
// ist, und die Einzahlung bricht ab. Die Transaktion selbst bleibt dabei
// brauchbar: Mit einem ctx, der nicht abgebrochen ist, liest es danach ihren
// Stand.
func TestReloadPoolFromDBCtx_AbbruchImCtxInDerTransaktion_RealDB(t *testing.T) {
	cs, k := poolTestKnoten(t, "unused-pool-tx-abbruch-test.json")
	tx, err := cs.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`UPDATE liquidity_pool SET reserve_aeq = 777, reserve_tusd = 888, total_lp_shares = 999 WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	abgebrochen, abbrechen := context.WithCancel(context.Background())
	abbrechen()
	ctx := withTx(abgebrochen, tx)
	unterSperre := func(f func()) {
		cs.mu.Lock()
		defer cs.mu.Unlock()
		f()
	}
	unterSperre(func() {
		if err := cs.reloadPoolFromDBCtx(ctx); !errors.Is(err, context.Canceled) {
			t.Errorf("Lesen mit abgebrochenem ctx: Fehler %v, erwartet context.Canceled", err)
		}
		if err := cs.addLiquidityDeltaLocked(ctx, k[0], 10, 10, 10, 0, time.Now().Unix()); err == nil {
			t.Error("Einzahlung mit abgebrochenem ctx ohne Fehler")
		}
	})
	if p := poolImSpeicher(cs); p != (poolStand{1000, 1000, 1000}) {
		t.Fatalf("Pool im Speicher %+v: veraendert trotz abgebrochenem ctx", p)
	}
	unterSperre(func() {
		if err := cs.reloadPoolFromDBCtx(withTx(context.Background(), tx)); err != nil {
			t.Errorf("Transaktion nach dem Abbruch nicht mehr lesbar: %v", err)
		}
	})
	if p := poolImSpeicher(cs); p != (poolStand{777, 888, 999}) {
		t.Fatalf("Pool im Speicher %+v: nicht der Stand der Transaktion", p)
	}
}

// MISSBRAUCH: Eine Goroutine haelt eine offene Transaktion in cs.activeTx,
// eine andere liest den Pool ohne Transaktion im ctx. Sie bekommt
// errFremdeTransaktion und liest weder ueber die fremde Transaktion noch ueber
// eine eigene Verbindung daneben. Tausch, Einzahlung, Abzug und die Wege ins
// Fluchtkonto brechen dann ab, ohne ein Konto zu schreiben oder zu rechnen.
func TestReloadPoolFromDBCtx_FremdeGoroutineLiestNicht_RealDB(t *testing.T) {
	cs, k := poolTestKnoten(t, "unused-pool-fremd-test.json")
	tx, err := cs.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	cs.setActiveTx(tx)
	defer func() { cs.setActiveTx(nil); _ = tx.Rollback() }()
	if _, err := tx.Exec(`UPDATE liquidity_pool SET reserve_aeq = 777 WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	fehler := make(chan error, 1)
	go func() {
		cs.mu.Lock()
		defer cs.mu.Unlock()
		fehler <- cs.reloadPoolFromDBCtx(context.Background())
	}()
	select {
	case err = <-fehler:
	case <-time.After(10 * time.Second):
		t.Fatal("die fremde Goroutine wartet")
	}
	if !errors.Is(err, errFremdeTransaktion) {
		t.Fatalf("fremde Goroutine: %v; erwartet errFremdeTransaktion", err)
	}
	if p := poolImSpeicher(cs); p.aeq != 1000 {
		t.Fatalf("Pool im Speicher %v: die fremde Goroutine hat gelesen", p.aeq)
	}

	// Die Aufrufer brechen dann ab, bevor sie etwas schreiben: Ohne den Abbruch
	// schriebe die fremde Goroutine das Konto ueber den Pool (dbExecCtx) und
	// scheiterte erst am Speichern des Pools.
	jetzt := time.Now().Unix()
	vorgaenge := map[string]func() error{
		"swap": func() error {
			_, _, _, err := cs.swapLockedMitAbgabe(context.Background(), k[0], 10, true, 0)
			return err
		},
		"add_liquidity": func() error {
			return cs.addLiquidityDeltaLocked(context.Background(), k[1], 10, 10, 10, 0, jetzt)
		},
		"remove_liquidity": func() error {
			return cs.removeLiquidityDeltaLocked(context.Background(), k[2], 5, 0, jetzt)
		},
		"escrow_move": func() error {
			return cs.applyEscrowMoveDeltaLocked(context.Background(), k[2], 0, 5, 0, jetzt)
		},
		// Die Konten sind seit 1970 inaktiv: Ohne den Abbruch kaemen sie
		// ins Fluchtkonto.
		"escrow": func() error {
			_, err := cs.checkAndMoveToEscrowLocked(context.Background())
			return err
		},
	}
	for name, vorgang := range vorgaenge {
		go func() {
			cs.mu.Lock()
			defer cs.mu.Unlock()
			fehler <- vorgang()
		}()
		select {
		case err = <-fehler:
		case <-time.After(10 * time.Second):
			t.Fatalf("%s: die fremde Goroutine wartet", name)
		}
		if !errors.Is(err, errFremdeTransaktion) {
			t.Fatalf("%s: %v; erwartet errFremdeTransaktion", name, err)
		}
	}
	for i, a := range k {
		var aeq, tusd, lp float64
		if err := cs.db.QueryRow(`SELECT balance, tusd_balance, lp_shares FROM chain_accounts WHERE address = $1`, a).Scan(&aeq, &tusd, &lp); err != nil {
			t.Fatal(err)
		}
		soll := [3]float64{100, 100, 0}
		if i == 2 {
			soll[2] = 5
		}
		if [3]float64{aeq, tusd, lp} != soll {
			t.Fatalf("Konto %d in der Datenbank %v, erwartet %v: ein Vorgang schrieb ohne lesbaren Pool", i, [3]float64{aeq, tusd, lp}, soll)
		}
		cs.mu.Lock()
		acc, _ := cs.accounts.Get(a)
		imSpeicher := [3]float64{acc.Balance.Float(), acc.TUsdBalance.Float(), acc.LPShares.Float()}
		cs.mu.Unlock()
		if imSpeicher != soll {
			t.Fatalf("Konto %d im Speicher %v, erwartet %v: ein Vorgang rechnete ohne lesbaren Pool", i, imSpeicher, soll)
		}
	}
	if p := poolImSpeicher(cs); p != (poolStand{1000, 1000, 1000}) {
		t.Fatalf("Pool im Speicher %+v: ein Vorgang rechnete ohne lesbaren Pool", p)
	}
}

// MISSBRAUCH (fail-closed, N2 der Pruefung von #822): Ist der Pool beim Start
// nicht lesbar, wandelt MigrateStrandedPoolTUsdFeesV1 nichts um und setzt das
// Merkzeichen nicht, damit der naechste Start es wieder versucht. Uebergeht
// sie den Lesefehler, scheitert hier zwar das Speichern des Pools, aber das
// Merkzeichen steht danach, und das liegengebliebene tUSD wird nie mehr
// umgewandelt. Der Lesefehler kommt hier von einer fremden Goroutine: Die
// Transaktion in cs.activeTx gehoert dem Test, die Migration laeuft daneben.
func TestMigrateStrandedPoolTUsdFeesV1_PoolNichtLesbar_RealDB(t *testing.T) {
	cs, _ := poolTestKnoten(t, "unused-pool-migration-test.json")
	const merkzeichen = "migrated_stranded_pool_tusd_fees_v1"
	cs.mu.Lock()
	topf := &AccountState{Address: validatorsPoolAddr, TUsdBalance: NewDecimal(4)}
	cs.accounts.Set(validatorsPoolAddr, topf)
	err := cs.saveAccountToDB(topf)
	cs.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	topfInDB := func() [2]float64 {
		t.Helper()
		var aeq, tusd float64
		if err := cs.db.QueryRow(`SELECT balance, tusd_balance FROM chain_accounts WHERE address = $1`, validatorsPoolAddr).Scan(&aeq, &tusd); err != nil {
			t.Fatal(err)
		}
		return [2]float64{aeq, tusd}
	}
	migration := func(name string) {
		t.Helper()
		fertig := make(chan struct{})
		go func() {
			defer close(fertig)
			cs.MigrateStrandedPoolTUsdFeesV1()
		}()
		select {
		case <-fertig:
		case <-time.After(10 * time.Second):
			t.Fatalf("%s: die Migration wartet", name)
		}
	}

	tx, err := cs.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	cs.setActiveTx(tx)
	migration("Pool nicht lesbar")
	cs.setActiveTx(nil)
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if v := cs.getConfigValueDB(merkzeichen); v != "" {
		t.Fatalf("Merkzeichen %q gesetzt, obwohl der Pool nicht lesbar war: kein neuer Versuch beim naechsten Start", v)
	}
	if k := topfInDB(); k != [2]float64{0, 4} {
		t.Fatalf("Topf in der Datenbank %v, erwartet [0 4]: umgewandelt ohne lesbaren Pool", k)
	}
	if p := poolInDB(t, cs); p != (poolStand{1000, 1000, 1000}) {
		t.Fatalf("Pool in der Datenbank %+v: geschrieben ohne lesbaren Pool", p)
	}
	if p := poolImSpeicher(cs); p != (poolStand{1000, 1000, 1000}) {
		t.Fatalf("Pool im Speicher %+v: gerechnet ohne lesbaren Pool", p)
	}

	// Der naechste Start: Der Pool ist lesbar, die Migration holt die
	// Umwandlung nach und setzt das Merkzeichen.
	migration("Pool lesbar")
	if v := cs.getConfigValueDB(merkzeichen); v != "1" {
		t.Fatalf("Merkzeichen %q nach der Umwandlung, erwartet \"1\"", v)
	}
	k := topfInDB()
	if k[1] != 0 || k[0] <= 0 {
		t.Fatalf("Topf in der Datenbank %v: das tUSD wurde beim zweiten Start nicht umgewandelt", k)
	}
	// Die Reserve gibt aeqOut ungerundet ab, das Konto bekommt es auf sechs
	// Stellen gerundet (convertTUsdFeeToAEQLocked).
	if p := poolInDB(t, cs); p.tusd != 1004 || math.Abs(p.aeq-(1000-k[0])) > 1e-5 || p.lp != 1000 {
		t.Fatalf("Pool in der Datenbank %+v nach der Umwandlung von 4 tUSD in %v AEQ", p, k[0])
	}
}
