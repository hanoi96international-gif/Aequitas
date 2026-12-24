package keeper

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"net"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lib/pq"
)

// zaehlDialer verbindet wie pq selbst und zaehlt, wie oft suche an die
// Datenbank geht.
type zaehlDialer struct {
	suche []byte
	n     atomic.Int64
}

func (z *zaehlDialer) Dial(netz, adresse string) (net.Conn, error) {
	return z.DialContext(context.Background(), netz, adresse)
}

func (z *zaehlDialer) DialTimeout(netz, adresse string, frist time.Duration) (net.Conn, error) {
	ctx, ende := context.WithTimeout(context.Background(), frist)
	defer ende()
	return z.DialContext(ctx, netz, adresse)
}

func (z *zaehlDialer) DialContext(ctx context.Context, netz, adresse string) (net.Conn, error) {
	c, err := (&net.Dialer{}).DialContext(ctx, netz, adresse)
	if err != nil {
		return nil, err
	}
	return zaehlLeitung{c, z}, nil
}

type zaehlLeitung struct {
	net.Conn
	z *zaehlDialer
}

func (c zaehlLeitung) Write(b []byte) (int, error) {
	c.z.n.Add(int64(bytes.Count(b, c.z.suche)))
	return c.Conn.Write(b)
}

// einzelabfragen zaehlt ab jetzt, wie oft cs nach einem einzelnen Konto fragt.
func einzelabfragen(t *testing.T, cs *ChainState) *atomic.Int64 {
	t.Helper()
	verbinder, err := pq.NewConnector(os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	z := &zaehlDialer{suche: []byte("FROM chain_accounts WHERE lower(address) = $1")}
	verbinder.Dialer(z)
	alt := cs.db
	cs.db = sql.OpenDB(verbinder)
	t.Cleanup(func() {
		cs.db.Close()
		cs.db = alt
	})
	// Der Zaehler sieht eine solche Abfrage wirklich.
	cs.mu.Lock()
	cs.ensureAccountLoaded(distTestAddr(0x7fff))
	cs.mu.Unlock()
	if z.n.Swap(0) != 1 {
		t.Fatal("der Zaehler sieht die Abfrage nicht")
	}
	return &z.n
}

// MISSBRAUCH: Ein Ziel ohne Konto kann jeder nennen, so viele wie er will. Der
// Schnappschuss fragt alle in einer Abfrage; danach fragt keine Ueberweisung
// unter der Sperre noch einmal einzeln.
func TestStapel_ZieleOhneKontoOhneEinzelabfrage_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	a, leer := distTestAddr(0x7101), distTestAddr(0x7102)
	seedConcurrentTestAccount(t, cs, a, 500, time.Now().Unix())
	n := einzelabfragen(t, cs)

	const viele = 40
	var batch []*transferBatchRequest
	for i := 0; i < viele; i++ {
		batch = append(batch,
			newBatchRequest(a, distTestAddr(0x7200+i), 600, fmt.Sprintf("0xzuviel%d", i)),
			newBatchRequest(leer, distTestAddr(0x7300+i), 1, fmt.Sprintf("0xleer%d", i)),
			// Zweimal dasselbe neue Ziel: Die zweite trifft das Konto, das
			// die erste angelegt hat.
			newBatchRequest(a, distTestAddr(0x7400+i/2), 1, fmt.Sprintf("0xgut%d", i)))
	}
	if i, err := cs.stapelVersuchen(batch); err != nil {
		t.Fatalf("Mitglied %d: %v", i, err)
	}
	if n := n.Load(); n != 0 {
		t.Errorf("%d Einzelabfragen, erwartet keine", n)
	}
	for i, req := range batch {
		if res := <-req.result; (res.err == nil) != (i%3 == 2) {
			t.Errorf("%d: %v", i, res.err)
		}
	}
	for i := 0; i < viele/2; i++ {
		var stand float64
		if err := cs.db.QueryRow(`SELECT balance FROM chain_accounts WHERE address = $1`, distTestAddr(0x7400+i)).Scan(&stand); err != nil || stand != 2 {
			t.Errorf("neues Konto %d: %v AEQ, %v", i, stand, err)
		}
	}
	for i := 0; i < viele; i++ {
		if imSpeicher(cs, distTestAddr(0x7200+i)) || imSpeicher(cs, distTestAddr(0x7300+i)) {
			t.Errorf("abgelehntes Ziel %d hat ein Konto", i)
		}
	}
}

// schnappschussNachLesefehler: ein Konto mit 500 AEQ steht nur in der
// Datenbank, und das Vorladen des Schnappschusses scheitert daran.
func schnappschussNachLesefehler(t *testing.T, cs *ChainState, w string) *blockRollbackSnapshot {
	t.Helper()
	seedConcurrentTestAccount(t, cs, w, 500, time.Now().Unix())
	kaltMachen(t, cs, w)
	tx, err := cs.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`SELECT 1/0`); err == nil {
		t.Fatal("die Transaktion sollte abgebrochen sein")
	}
	cs.mu.Lock()
	defer cs.mu.Unlock()
	cs.setActiveTx(tx)
	defer cs.setActiveTx(nil)
	return cs.snapshotForRollbackLocked([]string{w}, false, nil)
}

// Konnte der Schnappschuss ein Konto nicht lesen, heisst das nicht, dass es
// keines gibt: Der naechste Zugriff fragt die Datenbank.
func TestSchnappschuss_UnlesbaresKontoWirdGefragt_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	w := distTestAddr(0x7111)
	ctx := mitZuruecknahme(context.Background(), schnappschussNachLesefehler(t, cs, w))
	cs.mu.Lock()
	defer cs.mu.Unlock()
	cs.ensureAccountLoadedCtx(ctx, w)
	if acc, da := cs.accounts.Get(w); !da || acc.Balance != NewDecimal(500) {
		t.Fatalf("Konto geladen: %v (%+v)", da, acc)
	}
}

// Dasselbe beim Zurueckrollen: Hat der Vorgang fuer die Adresse ein frisches
// Konto angelegt, faellt es nur aus dem Speicher. Die Zeile bleibt.
func TestSchnappschuss_UnlesbaresKontoBleibtInDerDatenbank_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	w := distTestAddr(0x7112)
	snap := schnappschussNachLesefehler(t, cs, w)
	cs.mu.Lock()
	cs.accounts.Set(w, &AccountState{Address: w, Balance: NewDecimal(1)})
	err := cs.restoreFromRollbackLocked(snap)
	cs.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	var stand float64
	if err := cs.db.QueryRow(`SELECT balance FROM chain_accounts WHERE address = $1`, w).Scan(&stand); err != nil || stand != 500 {
		t.Errorf("in der Datenbank %v AEQ (%v), erwartet 500", stand, err)
	}
	if imSpeicher(cs, w) {
		t.Error("das frische Konto steht noch im Speicher")
	}
}

// Hat der Schnappschuss die Datenbank erreicht, ist die Adresse wieder lesbar.
// Sonst wiese das Speichern ein neues Konto fuer sie weiter ab.
func TestSchnappschuss_OhneZeileIstLesbar_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	a, neu := distTestAddr(0x7121), distTestAddr(0x7122)
	seedConcurrentTestAccount(t, cs, a, 500, time.Now().Unix())
	cs.kontoUnlesbarMerken(neu)
	req := newBatchRequest(a, neu, 1, "0xwiederlesbar")
	cs.processTransferBatch([]*transferBatchRequest{req})
	if res := <-req.result; res.err != nil {
		t.Fatal(res.err)
	}
	if cs.kontoUnlesbar(neu) {
		t.Error("die Adresse gilt weiter als unlesbar")
	}
}

// Ein Vorgang, der ein Konto gespeichert hat, ohne seinen Inhalt zu aendern:
// Die Zeile geht mit der Transaktion auf die alte Version zurueck, also muss
// der Speicher das auch. Sonst scheitert jedes weitere Speichern des Kontos.
func TestZurueckrollen_NurDieVersionGeaendert_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	a := distTestAddr(0x7131)
	acc := seedConcurrentTestAccount(t, cs, a, 500, time.Now().Unix())
	vorher := acc.Version
	absicht := errors.New("Absicht")
	err := cs.runAtomicWithOutbox([]string{a}, false, func(ctx context.Context) (Transaction, error) {
		if err := cs.saveAccountToDBCtx(ctx, acc); err != nil {
			return Transaction{}, err
		}
		if acc.Version == vorher {
			t.Error("der Test braucht eine neue Version")
		}
		return Transaction{}, absicht
	})
	if !errors.Is(err, absicht) {
		t.Fatal(err)
	}
	cs.mu.Lock()
	defer cs.mu.Unlock()
	jetzt, _ := cs.accounts.Get(a)
	var version int64
	if err := cs.db.QueryRow(`SELECT version FROM chain_accounts WHERE address = $1`, a).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if jetzt.Version != version {
		t.Errorf("Version im Speicher %d, in der Datenbank %d", jetzt.Version, version)
	}
	if err := cs.saveAccountToDB(jetzt); err != nil {
		t.Errorf("das Konto laesst sich nicht mehr speichern: %v", err)
	}
}

// ueberweisenInTransaktion ruft transferMutateLocked in einer Transaktion auf
// und rollt sie zurueck.
func ueberweisenInTransaktion(t *testing.T, cs *ChainState, from, to string, betrag float64) error {
	t.Helper()
	tx, err := cs.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	cs.mu.Lock()
	defer cs.mu.Unlock()
	_, _, _, _, _, err = cs.transferMutateLocked(withTx(context.Background(), tx), from, to, betrag)
	return err
}

// "Nichts geaendert" laesst den Stapel weiterlaufen. Das darf nur sagen, wer
// wirklich nichts geaendert hat.
func TestUeberweisung_FehlerNachEinerAenderungIstKeinNichts_RealDB(t *testing.T) {
	const gnade = demurrageGracePeriodSeconds
	for _, f := range []struct {
		name     string
		anteile  float64 // des Absenders, von insgesamt 1
		idle     int64
		betrag   float64
		stoere   string // Tabelle, deren Schreiben scheitert
		wirt     bool
		erwartet string
	}{
		// Der Verfall holt 0,00001 AEQ aus dem Pool. Die Anteile dafuer und
		// das tUSD runden auf 0: Das Konto ist gleich, der Pool nicht.
		{"Verfall nur im Pool", 0.002, gnade + 10, 1, "", false, "insufficient balance"},
		{"Verfall scheitert", 1, 10 * gnade, 1, "liquidity_pool", false, "could not settle demurrage for sender"},
		{"Buchfuehrung scheitert", 0, 0, 1, "wirtschaft_buch", true, "buch speichern"},
	} {
		t.Run(f.name, func(t *testing.T) {
			cs := newConcurrentTransferTestState(t)
			a, ziel := distTestAddr(0x7141), distTestAddr(0x7142)
			guthaben := 0.0
			if f.anteile == 0 {
				guthaben = 100
			}
			seedConcurrentTestAccount(t, cs, a, guthaben, time.Now().Unix()-f.idle)
			cs.mu.Lock()
			cs.pool = &PoolState{ReserveAEQ: NewDecimal(1_000_000), ReserveTUSD: NewDecimal(100), TotalLPShares: NewDecimal(1)}
			acc, _ := cs.accounts.Get(a)
			acc.LPShares = NewDecimal(f.anteile)
			err := errors.Join(cs.savePoolToDB(), cs.saveAccountToDB(acc))
			vorher, topf := *acc, cs.pool.ReserveAEQ
			cs.mu.Unlock()
			if err != nil {
				t.Fatal(err)
			}
			if f.wirt {
				wirtschaftAn(t)
			}
			if f.stoere != "" {
				stoeren(t, cs, f.stoere, "INSERT OR UPDATE", "true")
			}
			err = ueberweisenInTransaktion(t, cs, a, ziel, f.betrag)
			if err == nil || !strings.Contains(err.Error(), f.erwartet) {
				t.Fatalf("%v, erwartet %q", err, f.erwartet)
			}
			if errors.As(err, new(nichtsGeaendert)) {
				t.Errorf("gilt als \"nichts geaendert\": %v", err)
			}
			if f.stoere == "" && (*acc != vorher || cs.pool.ReserveAEQ == topf) {
				t.Errorf("der Test braucht ein gleiches Konto und einen geaenderten Pool: Konto gleich %v, Pool %v statt %v", *acc == vorher, cs.pool.ReserveAEQ, topf)
			}
		})
	}
}

// Die Gebuehr liest die Buchfuehrung nur. Eine abgelehnte Ueberweisung legt
// dort weder ein Konto an, noch stellt sie Zaehler um.
func TestGebuehr_AbgelehnteLaesstBuchfuehrungGleich_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	wirtschaftAn(t)
	jetzt := time.Now().Unix()
	ohne, vormonat, ziel, gut := distTestAddr(0x7151), distTestAddr(0x7152), distTestAddr(0x7153), distTestAddr(0x7154)
	seedConcurrentTestAccount(t, cs, gut, 500, jetzt)
	seedConcurrentTestAccount(t, cs, ohne, 5, jetzt)
	seedConcurrentTestAccount(t, cs, vormonat, 5, jetzt)
	w := cs.wirt()
	alt := buchKonto{Monat: monatVon(jetzt) - 1, Ausgegeben: 7000, Lohn: 3}
	w.mitSperre(func() { k := alt; w.buch[vormonat] = &k })

	gleich := func(t *testing.T) {
		t.Helper()
		w.mitSperre(func() {
			if k := w.buch[ohne]; k != nil {
				t.Errorf("Buchkonto fuer den Abgelehnten: %+v", *k)
			}
			if k := fmt.Sprintf("%+v", *w.buch[vormonat]); k != fmt.Sprintf("%+v", alt) {
				t.Errorf("Zaehler des Vormonats umgestellt: %s", k)
			}
		})
	}
	// Eine wird gebucht: Sonst naehme das Zurueckrollen die Buchfuehrung mit.
	batch := []*transferBatchRequest{newBatchRequest(ohne, ziel, 10, "0xb1"), newBatchRequest(gut, ziel, 10, "0xb2"), newBatchRequest(vormonat, ziel, 10, "0xb3")}
	cs.processTransferBatch(batch)
	for i, req := range batch {
		if res := <-req.result; (res.err == nil) != (i == 1) || i != 1 && res.err.Error() != "insufficient balance" {
			t.Errorf("%d: %v", i, res.err)
		}
	}
	gleich(t)
	// Der Freibetrag gilt je Monat: Was im Vormonat ausgegeben wurde, zaehlt
	// nicht mehr.
	for _, wer := range []string{ohne, vormonat} {
		if g := cs.gebuehrMitWirtschaft(wer, ziel, artMensch, artFrei, menschFreiAusgabenMonat, 1e6, jetzt); g != 0 {
			t.Errorf("%s: Gebuehr %v im Freibetrag", wer, g)
		}
		if g := cs.gebuehrMitWirtschaft(wer, ziel, artMensch, artFrei, menschFreiAusgabenMonat+1000, 1e6, jetzt); math.Abs(g-1) > 1e-9 {
			t.Errorf("%s: Gebuehr %v ueber dem Freibetrag, erwartet 1", wer, g)
		}
	}
	gleich(t)
}
