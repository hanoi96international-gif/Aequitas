package keeper

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"runtime/debug"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/lib/pq"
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
	t.Run("vor dem Buchen", func(t *testing.T) { stapelEineScheitert(t, false) })
	t.Run("mitten im Buchen", func(t *testing.T) { stapelEineScheitert(t, true) })
}

// verfallen: ein Konto, dessen Verfall beim Senden zuerst gebucht wird. Danach
// reichen seine 2000 AEQ nicht mehr fuer 2000: Das scheitert mitten im Buchen.
func verfallen(t *testing.T, cs *ChainState, addr string) {
	t.Helper()
	seedConcurrentTestAccount(t, cs, addr, 2000, 1000)
}

func stapelEineScheitert(t *testing.T, mitten bool) {
	cs := newConcurrentTransferTestState(t)
	jetzt := time.Now().Unix()
	a, b, arm, leer := distTestAddr(0x7001), distTestAddr(0x7002), distTestAddr(0x7003), distTestAddr(0x7004)
	ziel, voll := distTestAddr(0x7005), distTestAddr(0x7006)
	seedConcurrentTestAccount(t, cs, a, 500, jetzt)
	seedConcurrentTestAccount(t, cs, b, 500, jetzt)
	seedConcurrentTestAccount(t, cs, arm, 3, jetzt)
	seedNichtMensch(t, cs, voll, freiGrenze) // nimmt nichts mehr an
	alt := distTestAddr(0x7007)
	verfallen(t, cs, alt)
	if !mitten {
		wirtschaftAn(t) // Grenze fuer freie Adressen, kein Verfall
	}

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
		if i%20 == 3 && mitten {
			dazu(alt, ziel, 2000, "insufficient balance")
		} else if i%20 == 3 {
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
	for wallet, stand := range map[string]float64{voll: freiGrenze, alt: 2000} {
		if acc, _ := cs.accounts.Get(wallet); acc.Balance != NewDecimal(stand) {
			t.Errorf("%s hat %v AEQ, erwartet %v", wallet, acc.Balance.Float(), stand)
		}
	}
	vorher := cs.accountSetXOR
	cs.rebuildStateAccumulators()
	if cs.accountSetXOR != vorher {
		t.Error("die Summe der Konten passt nach dem Zurueckrollen nicht zur Datenbank")
	}
}

// MISSBRAUCH: Viele ungedeckte Ueberweisungen in einem Stapel kosten keine
// einzige zurueckgerollte Transaktion. Jede Pruefung steht vor der ersten
// Aenderung; der erste Versuch beantwortet alle.
func TestStapelTeilen_SicherGescheiterteOhneNeuenVersuch_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	jetzt := time.Now().Unix()
	a, arm, leer, ziel := distTestAddr(0x7021), distTestAddr(0x7022), distTestAddr(0x7023), distTestAddr(0x7024)
	voll, reich := distTestAddr(0x7025), distTestAddr(0x7027)
	seedConcurrentTestAccount(t, cs, reich, wealthCapMultiplier*registrationGrant, jetzt)
	seedConcurrentTestAccount(t, cs, a, 500, jetzt)
	seedConcurrentTestAccount(t, cs, arm, 3, jetzt)
	seedNichtMensch(t, cs, voll, freiGrenze)
	if ueberweisungsGebuehrFuer(3, 3) <= 0 {
		t.Fatal("der Test braucht eine Gebuehr")
	}
	for i, f := range []struct {
		name, from, to string
		betrag         float64
		fehler         string
	}{
		{"kein Konto", leer, ziel, 1, "insufficient balance"},
		{"zu wenig", arm, ziel, 4, "insufficient balance"},
		{"ohne Rest fuer die Gebuehr", arm, distTestAddr(0x7026), 3, "insufficient balance"},
		{"an sich selbst", a, strings.ToUpper(a), 1, "self-transfer not allowed"},
		{"keine Zahl", a, ziel, math.NaN(), "invalid transfer amount"},
		{"Empfaenger voll", a, voll, 1, "free address"},
		{"Empfaenger an der Vermoegensgrenze", a, reich, 1, "wealth cap"},
	} {
		t.Run(f.name, func(t *testing.T) {
			if f.to == voll {
				wirtschaftAn(t)
			}
			if f.to == reich {
				cs.humanCountMu.Lock()
				cs.humanCount = 5 // ohne Menschen gibt es keine Grenze
				cs.humanCountMu.Unlock()
			}
			batch := []*transferBatchRequest{newBatchRequest(a, ziel, 1, "0xv"+f.name+"1")}
			for i := 0; i < 60; i++ {
				batch = append(batch, newBatchRequest(f.from, f.to, f.betrag, fmt.Sprintf("0xv%s-%d", f.name, i)))
			}
			batch = append(batch, newBatchRequest(a, ziel, 1, "0xv"+f.name+"2"))
			log := logVon(t, func() {
				if i, err := cs.stapelVersuchen(batch); err != nil {
					t.Fatalf("der Versuch bricht an Mitglied %d ab: %v", i, err)
				}
			})
			if !strings.Contains(log, "Batch committed: 2 transfer(s)") {
				t.Errorf("das Log zaehlt nicht die gebuchten: %q", log)
			}
			if hashes, _ := stapelAusgang(t, cs); len(hashes) != 2*(i+1) {
				t.Errorf("im Ausgang %d, erwartet %d", len(hashes), 2*(i+1))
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
	kalt := newBatchRequest(arm, ziel, 2, "0xkalt")
	cs.processTransferBatch([]*transferBatchRequest{kalt})
	if res := <-kalt.result; res.err != nil {
		t.Errorf("kaltes Konto mit Deckung: %v", res.err)
	}
	// Auch wenn keine einzige gebucht wird, liest jede ihren eigenen Grund.
	alle := []*transferBatchRequest{newBatchRequest(leer, ziel, 1, "0xk1"), newBatchRequest(a, a, 1, "0xk2")}
	cs.processTransferBatch(alle)
	for i, fehler := range []string{"insufficient balance", "self-transfer not allowed"} {
		if res := <-alle[i].result; res.err == nil || res.err.Error() != fehler {
			t.Errorf("%d: %v, erwartet %q", i, res.err, fehler)
		}
	}
}

// stapelDreiStuecke: Die erste scheitert mitten im Buchen, danach gibt es drei
// Stuecke. antworten prueft jedes gegen seinen Fehler, nil heisst gebucht.
func stapelDreiStuecke(t *testing.T, cs *ChainState) (batch []*transferBatchRequest, antworten func(...error)) {
	t.Helper()
	a, alt, ziel := distTestAddr(0x7031), distTestAddr(0x7032), distTestAddr(0x7033)
	seedConcurrentTestAccount(t, cs, a, 500, time.Now().Unix())
	verfallen(t, cs, alt)
	batch = append(batch, newBatchRequest(alt, ziel, 2000, "0xspaet"))
	for i := 0; i < 2*stapelNachFehler+5; i++ {
		batch = append(batch, newBatchRequest(a, ziel, 1, fmt.Sprintf("0xdrei%d", i)))
	}
	return batch, func(erwartet ...error) {
		t.Helper()
		gebucht := 0
		for i, req := range batch {
			var err error
			select {
			case res := <-req.result:
				err = res.err
			default:
				t.Fatalf("%d: keine Antwort", i)
			}
			if i == 0 {
				if err == nil || err.Error() != "insufficient balance" {
					t.Errorf("0: %v", err)
				}
				continue
			}
			will := erwartet[(i-1)/stapelNachFehler]
			if (err == nil) != (will == nil) || !errors.Is(err, will) {
				t.Fatalf("%d: %v, erwartet %v", i, err, will)
			}
			if err == nil {
				gebucht++
				continue
			}
			// "Offen" liest nur, wer gebucht sein koennte.
			text, offen := failedTransferText(req.from, err)
			if offen != (will == errStapelPanik || will == errCommitOffen) || text != internalUnknownText && text != internalNonceUsedText {
				t.Fatalf("%d: %q, offen %v", i, text, offen)
			}
		}
		if hashes, _ := stapelAusgang(t, cs); len(hashes) != gebucht {
			t.Errorf("im Ausgang %d, gebucht gemeldet %d", len(hashes), gebucht)
		}
	}
}

// MISSBRAUCH: Ist in einem Stueck keine einzige buchbar, haelt das die Stuecke
// danach nicht auf.
func TestStapelTeilen_StueckOhneBuchbare_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	batch, antworten := stapelDreiStuecke(t, cs)
	for _, req := range batch[1 : 1+stapelNachFehler] {
		req.from = distTestAddr(0x7034) // hat kein Konto
	}
	cs.processTransferBatch(batch)
	for i, req := range batch[1 : 1+stapelNachFehler] {
		res := <-req.result
		if res.err == nil || res.err.Error() != "insufficient balance" {
			t.Errorf("%d: %v", i+1, res.err)
		}
		req.result <- transferBatchResult{err: errNichtVersucht} // fuer antworten: nicht gebucht
	}
	antworten(errNichtVersucht, nil, nil)
}

// MISSBRAUCH: Faellt die Datenbank aus, nachdem eine Ueberweisung scheiterte,
// wartet nicht jedes Stueck noch einmal auf sie.
func TestStapelTeilen_DatenbankfehlerNachDemTeilen_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	batch, antworten := stapelDreiStuecke(t, cs)
	stoeren(t, cs, "pending_txs", "INSERT", "true")
	cs.processTransferBatch(batch)
	if n := gestoert(t, cs); n != 1 {
		t.Errorf("%d Versuche, erwartet einen", n)
	}
	var pqErr *pq.Error
	for i, req := range batch[1:] {
		res := <-req.result
		if !errors.As(res.err, &pqErr) {
			t.Errorf("%d: %v, erwartet der Fehler der Datenbank", i+1, res.err)
		}
		req.result <- res
	}
	antworten(pqErr, pqErr, pqErr)
}

// stoeren laesst jede Anweisung dieser Art an der Tabelle scheitern, wenn wann
// gilt, und zaehlt sie. gestoert liefert die Zahl.
func stoeren(t *testing.T, cs *ChainState, tabelle, art, wann string) {
	t.Helper()
	weg := `DROP TRIGGER IF EXISTS stoerung ON ` + tabelle + `; DROP FUNCTION IF EXISTS stoerung; DROP SEQUENCE IF EXISTS stoerungen`
	if _, err := cs.db.Exec(weg + `; CREATE SEQUENCE stoerungen; CREATE FUNCTION stoerung() RETURNS trigger LANGUAGE plpgsql AS
		$$ BEGIN PERFORM nextval('stoerungen'); IF ` + wann + ` THEN RAISE EXCEPTION 'gestoert'; END IF; RETURN NULL; END $$;
		CREATE TRIGGER stoerung AFTER ` + art + ` ON ` + tabelle + ` FOR EACH STATEMENT EXECUTE FUNCTION stoerung()`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := cs.db.Exec(weg); err != nil {
			t.Error(err)
		}
	})
}

func gestoert(t *testing.T, cs *ChainState) (n int) {
	t.Helper()
	if err := cs.db.QueryRow(`SELECT CASE WHEN is_called THEN last_value ELSE 0 END FROM stoerungen`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

var errCommitOffen = errors.New("Verbindung weg")

// Ist der Ausgang eines Stuecks offen, gilt das nicht fuer die Stuecke danach:
// Sie waren noch nicht an der Reihe.
func TestStapelTeilen_AusgangOffenNurFuerDasStueck_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	batch, antworten := stapelDreiStuecke(t, cs)
	code, _ := neustartMerken(t, cs)
	alt := txCommit
	t.Cleanup(func() { txCommit = alt })
	commits := 0
	txCommit = func(tx *sql.Tx) error {
		if commits++; commits == 2 {
			tx.Rollback()
			return errCommitOffen
		}
		return alt(tx)
	}
	cs.processTransferBatch(batch)
	if *code != 9 {
		t.Errorf("Neustart %d, erwartet 9", *code)
	}
	antworten(nil, errCommitOffen, errNichtVersucht)
}

// Eine Panik im zweiten Stueck: Das erste ist gebucht, vom zweiten ist es
// offen, das dritte war nicht an der Reihe. Ihren Text liest niemand.
func TestStapelPanik_ImZweitenStueck_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	batch, antworten := stapelDreiStuecke(t, cs)
	geworfen := panikIn(t, "stapelVersuchen", func() bool { return len(batch[1].result) == 1 })
	cs.processTransferBatch(batch)
	if !geworfen.Load() {
		t.Fatal("der Test braucht eine Panik")
	}
	antworten(nil, errStapelPanik, errNichtVersucht)
}

// panikIn laesst die Uhr einmal mit "geheim" panieren, wenn sie aus der
// Funktion wo gelesen wird und wann gilt.
func panikIn(t *testing.T, wo string, wann func() bool) *atomic.Bool {
	var geworfen atomic.Bool
	vorher := setzeZeitQuelleFuerTest(func() time.Time {
		if wann() && strings.Contains(string(debug.Stack()), wo) && geworfen.CompareAndSwap(false, true) {
			panic("geheim")
		}
		return time.Now()
	})
	t.Cleanup(func() { setzeZeitQuelleFuerTest(vorher) })
	return &geworfen
}

// Dasselbe im parallelen Weg.
func TestStapelPanik_ParallelerWeg_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	a, b := distTestAddr(0x7041), distTestAddr(0x7042)
	for _, w := range []string{a, b} {
		seedConcurrentTestAccount(t, cs, w, 500, time.Now().Unix())
	}
	geworfen := panikIn(t, "effectiveBalance", func() bool { return true })
	batch := []*transferBatchRequest{newBatchRequest(a, b, 1, "0xp1"), newBatchRequest(a, b, 1, "0xp2")}
	if handled := cs.processTransferBatchConcurrent(batch); !handled || !geworfen.Load() {
		t.Fatalf("handled %v, Panik %v; der Test braucht beides", handled, geworfen.Load())
	}
	for i, req := range batch {
		if res := <-req.result; !errors.Is(res.err, errStapelPanik) || strings.Contains(res.err.Error(), "geheim") {
			t.Errorf("%d: %v", i, res.err)
		}
	}
}

// Wer seine Antwort schon hat, behaelt sie, auch wenn er sie noch nicht geholt
// hat. Ein zweites Schreiben in den vollen Kanal hielte den Stapel sonst an.
func TestBeantworten_VollerKanal(t *testing.T) {
	voll, leer := newBatchRequest("0xa", "0xb", 1, "0x1"), newBatchRequest("0xa", "0xb", 1, "0x2")
	voll.result <- transferBatchResult{fromLost: 7}
	<-innerhalb(t, "beantworten", 0, 5*time.Second, func() {
		beantworten(errNichtVersucht, []*transferBatchRequest{voll}, []*transferBatchRequest{leer})
	})
	if res := <-voll.result; res.err != nil || res.fromLost != 7 {
		t.Errorf("die fruehere Antwort ist weg: %+v", res)
	}
	if res := <-leer.result; !errors.Is(res.err, errNichtVersucht) {
		t.Errorf("ohne Antwort: %+v", res)
	}
}

// Ein Versionskonflikt ist ein innerer Fehler. Sein Text nennt Konten aus dem
// ganzen Stapel und geht nicht nach aussen.
func TestVersionskonfliktOhneAdressen(t *testing.T) {
	err := fmt.Errorf("could not batch-save 2 account(s): %w",
		fmt.Errorf("version conflict for account(s) %v: %w", []string{"0xfremd"}, errVersionConflict))
	if text, offen := failedTransferText("0xa", err); offen || text != internalNonceUsedText {
		t.Errorf("%q, offen %v", text, offen)
	}
	if text := stateErrorText("swap", "0xa", err); text != internalErrorText {
		t.Errorf("%q", text)
	}
}

// Zurueckrollen schreibt nur, was sich geaendert hatte. Sonst kostete jeder
// Fehlschlag so viele Schreibvorgaenge, wie der Vorgang Konten nennt.
func TestZurueckrollen_SchreibtNurGeaendertes_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	var konten []string
	for i := 0; i < 6; i++ {
		konten = append(konten, distTestAddr(0x7051+i))
		seedConcurrentTestAccount(t, cs, konten[i], 10, time.Now().Unix())
	}
	neu, nie := distTestAddr(0x7061), distTestAddr(0x7062)
	cs.mu.Lock()
	cs.pool = &PoolState{ReserveAEQ: NewDecimal(50), ReserveTUSD: NewDecimal(50), TotalLPShares: NewDecimal(50)}
	err := cs.savePoolToDB()
	summe := cs.accountSetXOR
	cs.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []struct {
		name, tabelle, art string
		pool               bool
		schreiben          int
	}{
		{"ein Konto geaendert", "chain_accounts", "UPDATE", false, 1},
		{"eins angelegt", "chain_accounts", "DELETE", false, 1},
		{"Pool gleich", "liquidity_pool", "UPDATE", false, 0},
		{"Pool geaendert", "liquidity_pool", "UPDATE", true, 1},
	} {
		t.Run(f.name, func(t *testing.T) {
			stoeren(t, cs, f.tabelle, f.art, "false")
			absicht := errors.New("Absicht")
			err := cs.runAtomicWithOutbox(append([]string{neu, nie}, konten...), false, func(context.Context) (Transaction, error) {
				acc, _ := cs.accounts.Get(konten[2])
				acc.Balance = NewDecimal(1)
				cs.accounts.Set(neu, &AccountState{Address: neu, Balance: NewDecimal(9)})
				if f.pool {
					cs.pool.ReserveAEQ = NewDecimal(49)
				}
				return Transaction{}, absicht
			})
			if !errors.Is(err, absicht) {
				t.Fatal(err)
			}
			if n := gestoert(t, cs); n != f.schreiben {
				t.Errorf("%d Mal geschrieben, erwartet %d", n, f.schreiben)
			}
			cs.mu.Lock()
			defer cs.mu.Unlock()
			for _, w := range konten {
				acc, _ := cs.accounts.Get(w)
				var stand float64
				var version int64
				if err := cs.db.QueryRow(`SELECT balance, version FROM chain_accounts WHERE address = $1`, w).Scan(&stand, &version); err != nil {
					t.Fatal(err)
				}
				if acc.Balance != NewDecimal(10) || stand != 10 || acc.Version != version {
					t.Errorf("%s: Speicher %v (Version %d), Datenbank %v (Version %d)", w, acc.Balance.Float(), acc.Version, stand, version)
				}
			}
			if _, da := cs.accounts.Get(neu); da || cs.pool.ReserveAEQ != NewDecimal(50) || cs.accountSetXOR != summe {
				t.Errorf("neues Konto %v, Pool %v, Summe gleich %v", da, cs.pool.ReserveAEQ.Float(), cs.accountSetXOR == summe)
			}
		})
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
	geworfen := false
	cs.ausgangOhneDB = func(Transaction) { geworfen = true; panic("geheim") }
	// Nur eine: Fuer jede weitere schriebe der Stapel schon vorher in die
	// Datenbank, die es hier nicht gibt.
	req := newBatchRequest("0xa", "0xb", 1, "0x1")
	cs.processTransferBatch([]*transferBatchRequest{req})
	res := <-req.result
	text, offen := failedTransferText("0xa", res.err)
	if !geworfen || !offen || text != internalUnknownText || strings.Contains(res.err.Error(), "geheim") {
		t.Errorf("Panik %v, %q, offen %v (%v)", geworfen, text, offen, res.err)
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

// Ohne Datenbank kommt die Quittung aus dem Speicher: fuer einen angelegten
// Vertrag mit seiner Adresse, fuer einen gescheiterten Aufruf als gescheitert.
func TestSendRaw_QuittungVonVertragUndAufruf(t *testing.T) {
	wechselAb(t, math.MaxInt64)
	noteBlockProduced()
	cs := newTestState()
	srv := NewEVMRPCServer(&BlockDAG{state: cs}, cs)
	a := neuerTestSchluessel(t)
	t.Setenv("RELAYER_ADDRESS", a.addr)
	v7 := common.HexToAddress(V7_CONTRACT_ADDR)
	sel := "13b81eb0"
	if vertragV8() {
		sel = v8RegisterSelector
	}
	for i, f := range []struct {
		inner   *types.LegacyTx
		status  string
		vertrag bool
	}{
		{&types.LegacyTx{Data: common.FromHex("0x600160005360016000f3")}, "0x1", true}, // ein Byte Code
		{&types.LegacyTx{To: &v7, Data: common.FromHex(sel)}, "0x0", false},            // dort liegt kein Code
	} {
		f.inner.Nonce, f.inner.Gas, f.inner.GasPrice = uint64(i), 210000, aeqWei(0)
		stx, err := types.SignNewTx(a.key, types.NewEIP155Signer(aeqWei(0).SetInt64(1926)), f.inner)
		if err != nil {
			t.Fatal(err)
		}
		roh, err := stx.MarshalBinary()
		if err != nil {
			t.Fatal(err)
		}
		rerr := rohSenden(srv, fmt.Sprintf("0x%x", roh))
		p, _ := json.Marshal(stx.Hash().Hex())
		q, qerr := srv.getTransactionReceipt([]json.RawMessage{p})
		quittung, _ := q.(map[string]interface{})
		if qerr != nil || (rerr == nil) != (f.status == "0x1") || quittung["status"] != f.status {
			t.Errorf("%d: gesendet %v, Quittung %v %v; erwartet %s", i, rerr, quittung, qerr, f.status)
		}
		if adresse, _ := quittung["contractAddress"].(string); common.IsHexAddress(adresse) != f.vertrag {
			t.Errorf("%d: Vertrag %v in der Quittung", i, quittung["contractAddress"])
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
