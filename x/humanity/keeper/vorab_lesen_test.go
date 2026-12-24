package keeper

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Lesewege ohne cs.mu (OFFEN.md, die Zeilen zu quantenWAnnehmen vor der
// Sperre und zu kontoNurLesen): Sie lesen nur ueber den Pool, nie ueber
// dbExecCtx, und hoechstens kontoAnsichtFrist lang.

// vorabNullifier legt in der Tabelle nullifiers einen Nullifier fuer wallet
// an, die Adresse in Grossbuchstaben (gelesen wird sie klein; wallet braucht
// dafuer Buchstaben, sonst bricht der Test ab). Davor steht ein anderer
// Nullifier einer fremden Wallet: Wer nicht nach dem Nullifier fragt, findet
// zuerst ihn.
func vorabNullifier(t *testing.T, cs *ChainState, wallet string) string {
	t.Helper()
	gross := "0x" + strings.ToUpper(wallet[2:])
	if gross == wallet {
		t.Fatalf("%s hat keine Buchstaben: gross und klein geschrieben gleich", wallet)
	}
	fremd, n := "53"+strings.Repeat("0", 70)+"2", "53"+strings.Repeat("0", 70)+"1"
	t.Cleanup(func() { cs.db.Exec(`DELETE FROM nullifiers WHERE nullifier IN ($1, $2)`, fremd, n) })
	for _, z := range [][2]string{{fremd, distTestAddr(0x53ff)}, {n, gross}} {
		if _, err := cs.db.Exec(`INSERT INTO nullifiers (nullifier, wallet_address) VALUES ($1, $2)`, z[0], z[1]); err != nil {
			t.Fatal(err)
		}
	}
	return n
}

// vorabRegister setzt ein Register mit je einem Eintrag, der den Nullifier n
// traegt: Rueckgabe des Pfands einer Praeparatorin (P2), Pfand der Inhaberin
// (P3) und Frist von S3. Es liefert die Transaktionen dazu.
func vorabRegister(cs *ChainState, konto, n string) []Transaction {
	reg := neuesQuantenWRegister()
	kP3, kS3 := fmt.Sprintf("%064x", 0x5301), fmt.Sprintf("%064x", 0x5302)
	reg.Praep[quantenSPraepK(konto)] = quantenSPraep{Konto: konto, N: n}
	reg.IPfand.setze(kP3, quantenSIPfand{Betrag: 1, Konto: konto, N: n})
	reg.S3[kS3] = &quantenS3Vormerkung{Von: konto, N: n}
	cs.quantenWReg.Store(&quantenWStand{reg: reg})
	return []Transaction{
		pfZurueckTx(konto),
		ipZurueckTx(kP3),
		{Type: quantenS3FristTxArt, QuantenW: &QuantenWAngaben{K: kS3}},
	}
}

// beendeteBlockTransaktion setzt eine schon beendete Transaktion als die des
// Blocks, mit der Test-Goroutine als Besitzerin. dbExecCtx gibt sie dann
// jedem Aufruf auf dieser Goroutine, dessen ctx keine Transaktion traegt: so
// wie ein Leser, der auf der Goroutine des Blocks nach dem Ende der
// Transaktion ueber dbExecCtx liest. Es prueft, dass dbExecCtx sie dort
// wirklich gibt. Mit AEQUITAS_ACTIVETX_STRICT=1 gaebe es den Pool, und ein
// Leser ueber dbExecCtx waere ebenso gruen wie einer ueber den Pool; der Test
// bricht dann ab, statt nichts zu pruefen. t.Cleanup nimmt die Transaktion
// wieder weg.
func beendeteBlockTransaktion(t *testing.T, cs *ChainState) {
	t.Helper()
	beendet, err := cs.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if err := beendet.Rollback(); err != nil {
		t.Fatal(err)
	}
	cs.mu.Lock()
	cs.setActiveTx(beendet)
	cs.mu.Unlock()
	t.Cleanup(func() {
		cs.mu.Lock()
		cs.setActiveTx(nil)
		cs.mu.Unlock()
	})
	if got := cs.dbExecCtx(context.Background()); got != sqlExecutor(beendet) {
		t.Fatalf("dbExecCtx gibt %T statt der beendeten Transaktion (AEQUITAS_ACTIVETX_STRICT=1?): "+
			"ein Leser ueber dbExecCtx bestuende den Test auch", got)
	}
}

// Liegt auf der lesenden Goroutine eine beendete Transaktion des Blocks
// (beendeteBlockTransaktion), bekaeme ein Leser ueber dbExecCtx diese: Die
// Abfrage scheiterte, die Wallet des Nullifiers fehlte unter den Konten, und
// die Annahme wiese unter der Sperre mit "wiederholen" ab. quantenWVorabKonten
// liest ueber den Pool und findet sie.
func TestQuantenWVorabKonten_BeendeteBlockTransaktion_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	konto, neu := distTestAddr(0x5311), distTestAddr(0x53a1)
	txs := vorabRegister(cs, konto, vorabNullifier(t, cs, neu))

	beendeteBlockTransaktion(t, cs)
	for _, tx := range txs {
		if k := cs.quantenWVorabKonten(&tx); !slices.Contains(k, neu) || !slices.Contains(k, konto) {
			t.Errorf("%s: Konten %v, erwartet %s (Wallet des Nullifiers) und %s", tx.Type, k, neu, konto)
		}
	}
}

var errVorabBlock = errors.New("Block ohne Buchung")

// nebenBloecken laesst block in einer eigenen Goroutine immer wieder laufen.
// lesen ruft es erst, wenn block eine Runde hinter sich hat, und so lange,
// bis lesen mindestens runden Mal lief und block mindestens bloeckeMin Runden
// hinter sich hat. Ob sich beide ueberlappen, haengt so nicht am Scheduler.
// Laeuft binnen 10 s kein Block oder sind es nach einer Minute zu wenige,
// bricht der Test ab, ebenso bei einem Fehler aus block oder lesen. Zurueck
// kommt die Zahl der Bloecke.
func nebenBloecken(t *testing.T, block func() error, lesen func(i int) error, runden int, bloeckeMin int64) int64 {
	t.Helper()
	var halt atomic.Bool
	var bloecke atomic.Int64
	ersterBlock := make(chan struct{})
	blockFehler := make(chan error, 1)
	fertig := make(chan struct{})
	go func() {
		defer close(fertig)
		for !halt.Load() {
			if err := block(); err != nil {
				blockFehler <- err
				return
			}
			if bloecke.Add(1) == 1 {
				close(ersterBlock)
			}
		}
	}()
	anhalten := func() {
		halt.Store(true)
		<-fertig
	}
	select {
	case <-ersterBlock:
	case err := <-blockFehler:
		anhalten()
		t.Fatalf("Block: %v", err)
	case <-time.After(10 * time.Second):
		anhalten()
		t.Fatal("binnen 10 s lief kein Block")
	}
	frist := time.Now().Add(time.Minute)
	for i := 0; i < runden || bloecke.Load() < bloeckeMin; i++ {
		select {
		case err := <-blockFehler:
			anhalten()
			t.Fatalf("Block: %v", err)
		default:
		}
		if time.Now().After(frist) {
			anhalten()
			t.Fatalf("nach einer Minute erst %d Bloecke", bloecke.Load())
		}
		if err := lesen(i); err != nil {
			anhalten()
			t.Fatalf("Lauf %d: %v", i, err)
		}
	}
	anhalten()
	select {
	case err := <-blockFehler:
		t.Fatalf("Block: %v", err)
	default:
	}
	return bloecke.Load()
}

// Neben laufenden Bloecken (runAtomicWithOutbox: cs.mu.Lock(), setActiveTx
// mit der Transaktion des Blocks, setActiveTx(nil)) findet
// quantenWVorabKonten die Wallet jedes Mal. Gelesen wird erst, wenn ein
// Block lief, und so lange, bis mindestens 20 liefen (nebenBloecken). Unter
// -race (CI, Job race) meldet sich kein Wettlauf: Gelesen wird ohne cs.mu,
// nur ueber den Pool. Deshalb steht der Test im Muster des Race-Schritts in
// ci.yml. Einen Leser ueber dbExecCtx zeigt er nicht: dbExecCtx gibt einer
// fremden Goroutine nie die Transaktion des Blocks (OFFEN Nr. 105). Das zeigt
// TestQuantenWVorabKonten_BeendeteBlockTransaktion_RealDB auf der Goroutine
// des Besitzers.
func TestQuantenWVorabKonten_NebenBloecken_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	konto, neu := distTestAddr(0x5321), distTestAddr(0x53b1)
	txs := vorabRegister(cs, konto, vorabNullifier(t, cs, neu))

	bloecke := nebenBloecken(t, func() error {
		err := cs.runAtomicWithOutbox(nil, false, func(context.Context) (Transaction, error) {
			return Transaction{}, errVorabBlock
		})
		if errors.Is(err, errVorabBlock) {
			return nil
		}
		return err
	}, func(i int) error {
		tx := txs[i%len(txs)]
		if k := cs.quantenWVorabKonten(&tx); !slices.Contains(k, neu) {
			return fmt.Errorf("%s: Konten %v ohne die Wallet des Nullifiers %s", tx.Type, k, neu)
		}
		return nil
	}, 300, 20)
	t.Logf("%d Bloecke nebenher", bloecke)
}

// beiVollemPool: Der Test haelt die einzige Verbindung des Pools, und frage
// laeuft in einer eigenen Goroutine. Waehrend sie wartet, bekommt ein Block
// cs.mu.Lock() binnen 1 s; frage ist fruehestens nach kontoAnsichtFrist
// fertig (sie wartete auf eine Verbindung) und spaetestens 5 s danach.
func beiVollemPool(t *testing.T, cs *ChainState, frage func()) {
	t.Helper()
	beiVollemPoolMitFrist(t, cs, kontoAnsichtFrist, frage)
}

// beiVollemPoolMitFrist: wie beiVollemPool, fuer einen Leser mit der Frist
// frist statt kontoAnsichtFrist.
func beiVollemPoolMitFrist(t *testing.T, cs *ChainState, frist time.Duration, frage func()) {
	t.Helper()
	vorher := cs.db.Stats().MaxOpenConnections
	cs.db.SetMaxOpenConns(1)
	t.Cleanup(func() { cs.db.SetMaxOpenConns(vorher) })
	conn, err := cs.db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	freigeben := sync.OnceFunc(func() { conn.Close() })
	defer freigeben()

	start := time.Now()
	fertig := make(chan struct{})
	go func() {
		defer close(fertig)
		frage()
	}()
	// Nach einem Fehlschlag: die Verbindung freigeben und hoechstens 10 s auf
	// frage warten. Haengt frage auch dann noch (etwa weil sie danach unter
	// cs.mu eine zweite Verbindung braucht, die es bei einer Verbindung im Pool
	// nicht gibt), meldet der Test das, statt bis zum Zeitlimit von go test zu
	// haengen. Der Cleanup gibt dem Pool danach seine Groesse zurueck.
	scheitern := func(format string, args ...any) {
		t.Helper()
		freigeben()
		select {
		case <-fertig:
		case <-time.After(10 * time.Second):
			t.Error("frage haengt auch mit freier Verbindung noch")
		}
		t.Fatalf(format, args...)
	}
	// Nach einer Sekunde wartet frage laengst auf eine Verbindung.
	time.Sleep(time.Second)
	gesperrt := make(chan struct{})
	go func() { cs.mu.Lock(); cs.mu.Unlock(); close(gesperrt) }()
	select {
	case <-gesperrt:
	case <-time.After(time.Second):
		scheitern("cs.mu.Lock() wartet auf einen Leser, der auf eine Verbindung wartet")
	}
	select {
	case <-fertig:
		if d := time.Since(start); d < frist {
			t.Fatalf("fertig nach %v, vor der Frist %v: frage wartete nicht auf eine Verbindung", d, frist)
		}
	case <-time.After(frist + 5*time.Second):
		scheitern("frage wartete laenger als %v auf eine Verbindung", frist+5*time.Second)
	}
}

// Bei vollem Pool wartet quantenWVorabKonten hoechstens kontoAnsichtFrist auf
// die Wallet des Nullifiers und haelt dabei keine Sperre. Danach fehlt sie
// unter den Konten (die Annahme weist dann unter der Sperre mit
// "wiederholen" ab); mit freiem Pool ist sie da.
func TestQuantenWVorabKonten_VollerPool_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	konto, neu := distTestAddr(0x5331), distTestAddr(0x53c1)
	tx := vorabRegister(cs, konto, vorabNullifier(t, cs, neu))[0]
	var k []string
	beiVollemPool(t, cs, func() { k = cs.quantenWVorabKonten(&tx) })
	if slices.Contains(k, neu) || !slices.Contains(k, konto) {
		t.Fatalf("bei vollem Pool: Konten %v, erwartet %s ohne %s", k, konto, neu)
	}
	if k = cs.quantenWVorabKonten(&tx); !slices.Contains(k, neu) {
		t.Fatalf("mit freiem Pool: Konten %v ohne %s", k, neu)
	}
}

// kontoNurLesen (readAccount, also GetBalance, IsHuman und weitere, und
// GetDemurrageStatus) wartet bei vollem Pool hoechstens kontoAnsichtFrist
// und antwortet dann wie bei einem Lesefehler: "unbekannt". Mit freiem Pool
// liest es die Zeile, ohne das Konto in den Speicher zu legen.
func TestKontoNurLesen_VollerPool_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	kalt := distTestAddr(0x5601)
	// Seit 100 Tagen still: der Schwund laeuft schon.
	seedConcurrentTestAccount(t, cs, kalt, 123.45, time.Now().Unix()-demurrageGracePeriodSeconds-10*86400)
	kaltMachen(t, cs, kalt)

	var stand float64
	var mensch bool
	var status DemurrageStatus
	beiVollemPool(t, cs, func() {
		var wg sync.WaitGroup
		wg.Add(3)
		go func() { defer wg.Done(); stand = cs.GetBalance(kalt) }()
		go func() { defer wg.Done(); mensch = cs.IsHuman(kalt) }()
		go func() { defer wg.Done(); status = cs.GetDemurrageStatus(kalt) }()
		wg.Wait()
	})
	if stand != 0 || mensch || status.Active {
		t.Fatalf("bei vollem Pool: Stand %v, Mensch %v, Schwund %+v; erwartet unbekannt", stand, mensch, status)
	}
	if s, m, st := cs.GetBalance(kalt), cs.IsHuman(kalt), cs.GetDemurrageStatus(kalt); s <= 0 || !m || !st.Active {
		t.Fatalf("mit freiem Pool: Stand %v, Mensch %v, Schwund %+v; erwartet die Zeile", s, m, st)
	}
	if imSpeicher(cs, kalt) {
		t.Fatal("kontoNurLesen hat das Konto in den Speicher gelegt")
	}
}
