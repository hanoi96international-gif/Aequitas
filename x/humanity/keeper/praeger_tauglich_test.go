package keeper

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"testing"
	"time"
)

// quantenWPraegerTauglich prueft fuer den Dienst der Validatoren, ob ein
// Praeger ausgeben darf. Der Dienst haelt cs.mu nicht (OFFEN.md, Eintrag zu
// quantenWPraegerTauglich): Konten und Register liest es vor der Sperre nur
// ueber den Pool und hoechstens kontoAnsichtFrist lang, ein Konto setzt es
// nicht ein, einen Lesefehler merkt es sich nicht.

// praegerGeht: Ist er tauglich?
func praegerGeht(cs *ChainState, wallet string) bool {
	_, err := quantenWPraegerTauglich(cs, wallet, true)
	return err == nil
}

// praegerUnlesbar: Der Dienst konnte nicht lesen; das ist kein Nein (aussen 503).
func praegerUnlesbar(cs *ChainState, wallet string) bool {
	_, err := quantenWPraegerTauglich(cs, wallet, true)
	return errors.Is(err, errQuantenWStand) && !errors.Is(err, errQuantenW)
}

// praegerNein: ein Nein nach den Regeln (aussen 409).
func praegerNein(cs *ChainState, wallet string, neu bool) bool {
	_, err := quantenWPraegerTauglich(cs, wallet, neu)
	return errors.Is(err, errQuantenW) && !errors.Is(err, errQuantenWStand)
}

// praegerZeile legt die Zeile eines Kontos an (Stand in AEQ) und nimmt es aus
// dem Speicher (kalt).
func praegerZeile(t *testing.T, cs *ChainState, addr string, stand float64, mensch bool) {
	t.Helper()
	cs.mu.Lock()
	err := cs.saveAccountToDB(&AccountState{Address: addr, IsHuman: mensch, Balance: NewDecimal(stand)})
	cs.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	kaltMachen(t, cs, addr)
}

// praegerImSpeicher legt ein Konto nur in den Speicher, ohne Zeile.
func praegerImSpeicher(cs *ChainState, addr string, stand float64, mensch bool) {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	cs.accounts.Set(addr, &AccountState{Address: addr, IsHuman: mensch, Balance: NewDecimal(stand)})
}

// praegerBinden traegt im Validator-Register die Bindung der Signieradresse
// signing an betreiber ein, nachdem es fruehere Eintraege beider Adressen
// geloescht hat (ein frueherer Lauf auf derselben Datenbank). Die
// Unterschriften prueft die Kette beim Eintragen, nicht das Lesen; hier
// bleiben sie leer.
func praegerBinden(t *testing.T, cs *ChainState, signing, betreiber string) {
	t.Helper()
	if err := cs.InitValidatorRegisterTable(); err != nil {
		t.Fatal(err)
	}
	if _, err := cs.db.Exec(`DELETE FROM validator_register WHERE operator_wallet = $1 OR signing_address = $2`, betreiber, signing); err != nil {
		t.Fatal(err)
	}
	if _, err := cs.db.Exec(`INSERT INTO validator_register (operator_wallet, signing_address, bindung_ts, sig_operator, sig_signing)
		VALUES ($1, $2, $3, '', '')`, betreiber, signing, time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
}

// Kalte Konten (Zeile, nicht im Speicher) ergeben dieselbe Entscheidung wie
// Konten im Speicher. Kein Konto kommt in den Speicher, und eine Zeile mit
// Version 0 bleibt bei 0. ensureAccountLoadedCtx, das der Dienst vorher ohne
// cs.mu rief, setzte die Konten ein und hob die Version auf 1.
func TestQuantenWPraegerTauglich_KalteKonten_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	mensch, armerMensch := distTestAddr(0x5701), distTestAddr(0x5702)
	gebunden, ungebunden, anNichtMensch, kein := distTestAddr(0x5703), distTestAddr(0x5704), distTestAddr(0x5705), distTestAddr(0x5706)
	praegerZeile(t, cs, mensch, 5, true)
	praegerZeile(t, cs, armerMensch, 0.5, true)
	for _, a := range []string{gebunden, ungebunden, anNichtMensch, kein} {
		praegerZeile(t, cs, a, 5, false)
	}
	praegerBinden(t, cs, gebunden, mensch)
	praegerBinden(t, cs, anNichtMensch, kein)
	if _, err := cs.db.Exec(`UPDATE chain_accounts SET version = 0 WHERE address = $1`, gebunden); err != nil {
		t.Fatal(err)
	}

	for a, soll := range map[string]bool{mensch: true, armerMensch: false, gebunden: true, ungebunden: false, anNichtMensch: false, distTestAddr(0x57ff): false} {
		if praegerGeht(cs, a) != soll || praegerNein(cs, a, true) == soll {
			t.Errorf("%s: soll %v", a, soll)
		}
	}
	for _, a := range []string{mensch, armerMensch, gebunden, ungebunden, anNichtMensch, kein} {
		if imSpeicher(cs, a) {
			t.Errorf("%s: in den Speicher gelegt", a)
		}
	}
	var version int64
	if err := cs.db.QueryRow(`SELECT version FROM chain_accounts WHERE address = $1`, gebunden).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != 0 {
		t.Errorf("Version %d statt 0: das Lesen hat die Zeile geaendert", version)
	}
}

// Ist die Zeile nicht zu lesen (chain_accounts gesperrt, kontenGesperrt), meldet
// der Dienst das nach hoechstens kontoAnsichtFrist, fuer die eigene Wallet des
// Menschen wie fuer seine Signieradresse; angenommen ist damit nichts. Die Adresse
// gilt danach nicht als unlesbar: Ein oeffentlicher Weg merkt sich keinen
// Lesefehler (Kommentar in kontoNurLesenCtx). Kein Konto kommt in den
// Speicher. Lesbar ist er tauglich.
func TestQuantenWPraegerTauglich_KontoUnlesbar_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	mensch, gebunden := distTestAddr(0x5711), distTestAddr(0x5712)
	praegerZeile(t, cs, mensch, 5, true)
	praegerImSpeicher(cs, gebunden, 5, false)
	praegerBinden(t, cs, gebunden, mensch)

	for _, wallet := range []string{mensch, gebunden} {
		var unlesbar bool
		kontenGesperrt(t, cs, func() { unlesbar = praegerUnlesbar(cs, wallet) })
		if !unlesbar {
			t.Fatalf("%s: Konto des Menschen nicht lesbar, und der Dienst meldet etwas anderes", wallet)
		}
	}
	if cs.kontoUnlesbar(mensch) {
		t.Fatal("die Adresse ist als unlesbar gemerkt")
	}
	if imSpeicher(cs, mensch) {
		t.Fatal("in den Speicher gelegt")
	}
	if !praegerGeht(cs, mensch) || !praegerGeht(cs, gebunden) {
		t.Fatal("lesbar und nicht tauglich")
	}
}

// Bei vollem Pool wartet das Lesen des Registers hoechstens kontoAnsichtFrist
// und haelt dabei keine Sperre (beiVollemPool); der Dienst meldet dann, dass er
// nicht lesen kann. Die Konten stehen im Speicher, gelesen wird nur das Register. Mit
// freiem Pool ist er tauglich.
func TestQuantenWPraegerTauglich_VollerPool_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	mensch, gebunden := distTestAddr(0x5721), distTestAddr(0x5722)
	praegerImSpeicher(cs, mensch, 5, true)
	praegerImSpeicher(cs, gebunden, 5, false)
	praegerBinden(t, cs, gebunden, mensch)

	var unlesbar bool
	beiVollemPool(t, cs, func() { unlesbar = praegerUnlesbar(cs, gebunden) })
	if !unlesbar {
		t.Fatal("Register nicht lesbar, und der Dienst meldet etwas anderes")
	}
	if !praegerGeht(cs, gebunden) {
		t.Fatal("mit freiem Pool nicht tauglich")
	}
}

// Heraus kommt der Name, unter dem der Mensch auf der Kette zaehlt: sein Nullifier,
// ueber die eigene Wallet wie ueber eine Signieradresse, ohne einen sein Konto. Das
// Lesen wartet bei vollem Pool hoechstens kontoAnsichtFrist, ohne Sperre. Dann und
// bei zwei Nullifiern gibt es ab dem Stichtag nichts, davor bleibt der Name leer.
func TestQuantenWPraegerTauglich_Mensch_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	mensch, gebunden, ohne := distTestAddr(0x5751), distTestAddr(0x5752), distTestAddr(0x5753)
	praegerImSpeicher(cs, mensch, 5, true)
	praegerImSpeicher(cs, gebunden, 5, false)
	praegerImSpeicher(cs, ohne, 5, true)
	praegerBinden(t, cs, gebunden, mensch)
	nullifier := func(n, wallet string) {
		t.Helper()
		if _, err := cs.db.Exec(`INSERT INTO nullifiers (nullifier, wallet_address) VALUES ($1, $2) ON CONFLICT (nullifier) DO UPDATE SET wallet_address = $2`, n, wallet); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _, _ = cs.db.Exec(`DELETE FROM nullifiers WHERE nullifier = $1`, n) })
	}
	pruefe := func(was, wallet, soll string) {
		t.Helper()
		for _, neu := range []bool{false, true} {
			if m, err := quantenWPraegerTauglich(cs, wallet, neu); err != nil || m != soll {
				t.Errorf("%s (%v): Mensch %q (%v), erwartet %q", was, neu, m, err, soll)
			}
		}
	}
	vorher := func(was string) {
		t.Helper()
		if m, err := quantenWPraegerTauglich(cs, mensch, false); err != nil || m != "" {
			t.Errorf("%s, vor dem Stichtag: Mensch %q (%v), erwartet keinen", was, m, err)
		}
	}
	nullifier("5751", distTestAddr(0x5759)) // eine andere Wallet
	pruefe("ohne Nullifier", mensch, mensch)
	pruefe("Signieradresse, ihr Mensch ohne Nullifier", gebunden, mensch)
	nullifier("5751", mensch)
	pruefe("eigene Wallet", mensch, "5751")
	pruefe("Signieradresse", gebunden, "5751")
	pruefe("ein anderer ohne Nullifier", ohne, ohne)
	beiVollemPool(t, cs, func() { vorher("voller Pool") })
	beiVollemPool(t, cs, func() {
		if !praegerUnlesbar(cs, mensch) {
			t.Error("voller Pool: der Nullifier ist nicht lesbar, und der Dienst meldet etwas anderes")
		}
	})
	nullifier("5752", mensch)
	vorher("zwei Nullifier")
	if !praegerNein(cs, mensch, true) {
		t.Error("zwei Nullifier: kein Nein")
	}
}

// beimUmzug: quantenWPraegerTauglich fuer wallet, waehrend ein Umzug fertig wird. Die
// Transaktion des Umzugs sperrt tabelle; umzug laeuft, sobald das Lesen darauf
// wartet, danach geht das Lesen weiter.
func beimUmzug(t *testing.T, cs *ChainState, tabelle, wallet string, neu bool, umzug func(*sql.Tx) error) (string, error) {
	t.Helper()
	tx, err := cs.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`LOCK TABLE ` + tabelle + ` IN ACCESS EXCLUSIVE MODE`); err != nil {
		t.Fatal(err)
	}
	var mensch string
	fertig := make(chan error, 1)
	go func() {
		m, err := quantenWPraegerTauglich(cs, wallet, neu)
		mensch = m
		fertig <- err
	}()
	for wartet, start := 0, time.Now(); wartet == 0; {
		if time.Since(start) > kontoAnsichtFrist/2 {
			t.Fatalf("das Lesen wartet nicht auf %s", tabelle)
		}
		if err := tx.QueryRow(`SELECT count(*) FROM pg_locks WHERE relation = $1::regclass AND NOT granted`, tabelle).Scan(&wartet); err != nil {
			t.Fatal(err)
		}
		time.Sleep(5 * time.Millisecond)
	}
	if err := umzug(tx); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	err = <-fertig
	return mensch, err
}

// Missbrauch: Ein Umzug wird fertig, waehrend der Dienst liest, nach dem Konto und
// vor dem Nullifier. Beim alten Konto steht dann kein Nullifier mehr. Der Auftrag
// darf nicht unter dem alten Konto als eigenem Menschen durchgehen: Es ist keiner
// mehr. Fuer die eigene Wallet wie fuer eine Signieradresse, vor und ab dem Stichtag.
// Die Zeile des Umzugs haelt die Sperre, auf die das Lesen des Nullifiers wartet.
func TestQuantenWPraegerTauglich_UmzugDazwischen_RealDB(t *testing.T) {
	for i, fall := range []struct {
		signier, neu bool
	}{{false, true}, {true, true}, {false, false}} {
		cs := newConcurrentTransferTestState(t)
		alt, ziel, wallet := distTestAddr(0x5760+4*i), distTestAddr(0x5761+4*i), distTestAddr(0x5762+4*i)
		praegerImSpeicher(cs, alt, 5, true)
		praegerImSpeicher(cs, ziel, 5, false)
		praegerImSpeicher(cs, wallet, 5, false)
		praegerBinden(t, cs, wallet, alt)
		if !fall.signier {
			wallet = alt
		}
		n := fmt.Sprint(5760 + i)
		if _, err := cs.db.Exec(`INSERT INTO nullifiers (nullifier, wallet_address) VALUES ($1, $2) ON CONFLICT (nullifier) DO UPDATE SET wallet_address = $2`, n, alt); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _, _ = cs.db.Exec(`DELETE FROM nullifiers WHERE nullifier = $1`, n) })
		if m, err := quantenWPraegerTauglich(cs, wallet, fall.neu); err != nil || m != n {
			t.Fatalf("vor dem Umzug: %q, %v", m, err)
		}

		m, err := beimUmzug(t, cs, "nullifiers", wallet, fall.neu, func(tx *sql.Tx) error {
			_, err := tx.Exec(`UPDATE nullifiers SET wallet_address = $1 WHERE nullifier = $2`, ziel, n)
			praegerImSpeicher(cs, alt, 5, false)
			praegerImSpeicher(cs, ziel, 5, true)
			return err
		})
		if !errors.Is(err, errQuantenW) || m != "" {
			t.Errorf("%+v: Mensch %q, %v; erwartet ein Nein", fall, m, err)
		}
		if m, err := quantenWPraegerTauglich(cs, ziel, fall.neu); err != nil || m != n {
			t.Errorf("%+v, neue Wallet: %q, %v", fall, m, err)
		}
	}
}

// Missbrauch: dasselbe in der Gegenrichtung. Die Signieradresse ist noch an die alte
// Wallet gebunden, und der Mensch zieht auf sie zurueck, waehrend der Dienst liest.
// Laese er zuerst den Nullifier (noch keiner da) und dann das Konto (schon ein
// Mensch), zaehlte derselbe Mensch unter der Wallet ein zweites Mal. Das Konto steht
// hier nur in der Datenbank, und auf seine Zeile wartet das Lesen.
func TestQuantenWPraegerTauglich_RueckzugDazwischen_RealDB(t *testing.T) {
	for i, neu := range []bool{true, false} {
		cs := newConcurrentTransferTestState(t)
		alt, von, signier := distTestAddr(0x5770+4*i), distTestAddr(0x5771+4*i), distTestAddr(0x5772+4*i)
		praegerZeile(t, cs, alt, 5, false)
		praegerImSpeicher(cs, von, 5, true)
		praegerImSpeicher(cs, signier, 5, false)
		praegerBinden(t, cs, signier, alt)
		n := fmt.Sprint(5770 + i)
		if _, err := cs.db.Exec(`INSERT INTO nullifiers (nullifier, wallet_address) VALUES ($1, $2) ON CONFLICT (nullifier) DO UPDATE SET wallet_address = $2`, n, von); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _, _ = cs.db.Exec(`DELETE FROM nullifiers WHERE nullifier = $1`, n) })
		if !praegerNein(cs, signier, neu) {
			t.Fatal("vor dem Rueckzug: kein Nein")
		}
		m, err := beimUmzug(t, cs, "chain_accounts", signier, neu, func(tx *sql.Tx) error {
			if _, err := tx.Exec(`UPDATE nullifiers SET wallet_address = $1 WHERE nullifier = $2`, alt, n); err != nil {
				return err
			}
			_, err := tx.Exec(`UPDATE chain_accounts SET is_human = true WHERE address = $1`, alt)
			return err
		})
		if err != nil || m != n {
			t.Errorf("neu %v: Mensch %q, %v; erwartet %q", neu, m, err, n)
		}
	}
}

// Liegt auf der lesenden Goroutine eine beendete Transaktion des Blocks
// (beendeteBlockTransaktion), bekaeme ein Leser ueber dbExecCtx diese: Das
// Lesen des Registers scheiterte, und ein gebundener Praeger galte als nicht
// tauglich. Gelesen wird ueber den Pool, er ist tauglich.
func TestQuantenWPraegerTauglich_BeendeteBlockTransaktion_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	mensch, gebunden := distTestAddr(0x5731), distTestAddr(0x5732)
	praegerImSpeicher(cs, mensch, 5, true)
	praegerImSpeicher(cs, gebunden, 5, false)
	praegerBinden(t, cs, gebunden, mensch)

	beendeteBlockTransaktion(t, cs)
	if !praegerGeht(cs, gebunden) {
		t.Fatal("neben einer beendeten Transaktion des Blocks nicht tauglich: das Register ist nicht ueber den Pool gelesen")
	}
}

// Neben laufenden Bloecken (runAtomicWithOutbox), die die beiden Konten unter
// cs.mu.Lock() an Ort und Stelle schreiben, ist ein gebundener Praeger jedes
// Mal tauglich. Unter -race (CI, Job race) meldet sich kein Wettlauf: Die
// Konten liest es unter cs.mu.RLock, das Register ohne cs.mu nur ueber den
// Pool, nicht ueber cs.activeTx. Deshalb steht der Test im Muster des
// Race-Schritts in ci.yml.
func TestQuantenWPraegerTauglich_NebenBloecken_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	mensch, gebunden := distTestAddr(0x5741), distTestAddr(0x5742)
	praegerImSpeicher(cs, mensch, 5, true)
	praegerImSpeicher(cs, gebunden, 5, false)
	praegerBinden(t, cs, gebunden, mensch)

	bloecke := nebenBloecken(t, func() error {
		err := cs.runAtomicWithOutbox(nil, false, func(context.Context) (Transaction, error) {
			for _, a := range []string{mensch, gebunden} {
				if acc, ok := cs.accounts.Get(a); ok {
					stand, istMensch := acc.Balance, acc.IsHuman
					acc.Balance, acc.IsHuman = stand, istMensch
				}
			}
			return Transaction{}, errVorabBlock
		})
		if errors.Is(err, errVorabBlock) {
			return nil
		}
		return err
	}, func(int) error {
		if !praegerGeht(cs, gebunden) {
			return errors.New("nicht tauglich")
		}
		return nil
	}, 300, 20)
	t.Logf("%d Bloecke nebenher", bloecke)
}
