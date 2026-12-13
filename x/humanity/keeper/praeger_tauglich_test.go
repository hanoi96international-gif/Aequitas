package keeper

import (
	"context"
	"errors"
	"testing"
	"time"
)

// quantenWPraegerTauglich prueft fuer den Dienst der Validatoren, ob ein
// Praeger ausgeben darf. Der Dienst haelt cs.mu nicht (OFFEN.md, Eintrag zu
// quantenWPraegerTauglich): Konten und Register liest es vor der Sperre nur
// ueber den Pool und hoechstens kontoAnsichtFrist lang, ein Konto setzt es
// nicht ein, einen Lesefehler merkt es sich nicht.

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
		if quantenWPraegerTauglich(cs, a) != soll {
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

// Ist die Zeile nicht zu lesen (chain_accounts gesperrt, kontenGesperrt), ist
// der Praeger nach hoechstens kontoAnsichtFrist nicht tauglich. Die Adresse
// gilt danach nicht als unlesbar: Ein oeffentlicher Weg merkt sich keinen
// Lesefehler (Kommentar in kontoNurLesenCtx). Kein Konto kommt in den
// Speicher. Lesbar ist er tauglich.
func TestQuantenWPraegerTauglich_KontoUnlesbar_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	mensch := distTestAddr(0x5711)
	praegerZeile(t, cs, mensch, 5, true)

	var tauglich bool
	kontenGesperrt(t, cs, func() { tauglich = quantenWPraegerTauglich(cs, mensch) })
	if tauglich {
		t.Fatal("Konto nicht lesbar und trotzdem tauglich")
	}
	if cs.kontoUnlesbar(mensch) {
		t.Fatal("die Adresse ist als unlesbar gemerkt")
	}
	if imSpeicher(cs, mensch) {
		t.Fatal("in den Speicher gelegt")
	}
	if !quantenWPraegerTauglich(cs, mensch) {
		t.Fatal("lesbar und nicht tauglich")
	}
}

// Bei vollem Pool wartet das Lesen des Registers hoechstens kontoAnsichtFrist
// und haelt dabei keine Sperre (beiVollemPool); der Praeger ist dann nicht
// tauglich. Die Konten stehen im Speicher, gelesen wird nur das Register. Mit
// freiem Pool ist er tauglich.
func TestQuantenWPraegerTauglich_VollerPool_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	mensch, gebunden := distTestAddr(0x5721), distTestAddr(0x5722)
	praegerImSpeicher(cs, mensch, 5, true)
	praegerImSpeicher(cs, gebunden, 5, false)
	praegerBinden(t, cs, gebunden, mensch)

	var tauglich bool
	beiVollemPool(t, cs, func() { tauglich = quantenWPraegerTauglich(cs, gebunden) })
	if tauglich {
		t.Fatal("Register nicht lesbar und trotzdem tauglich")
	}
	if !quantenWPraegerTauglich(cs, gebunden) {
		t.Fatal("mit freiem Pool nicht tauglich")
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
	if !quantenWPraegerTauglich(cs, gebunden) {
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
		if !quantenWPraegerTauglich(cs, gebunden) {
			return errors.New("nicht tauglich")
		}
		return nil
	}, 300, 20)
	t.Logf("%d Bloecke nebenher", bloecke)
}
