package keeper

import (
	"context"
	"errors"
	"testing"
)

// oeffentlicheNullifier: die Nullifier, die ein Knoten aus dem oeffentlichen
// Snapshot von cs bekommt.
func oeffentlicheNullifier(t *testing.T, cs *ChainState) map[string]string {
	t.Helper()
	snap := cs.ExportSnapshot(nil, 1, false)
	if snap == nil || len(snap.Nullifiers) == 0 {
		t.Fatal("kein oeffentlicher Snapshot mit Nullifiern")
	}
	return snap.Nullifiers
}

// Zwei Knoten, einer aus dem oeffentlichen Snapshot: Er weiss nicht, welcher
// Mensch hinter einer Ausgabe steht. Er meldet das als nicht lesbaren Zustand
// und rechnet nicht still einen anderen Menschen als das Netz (Nr. 220). Fuer
// eine Wallet, deren Nullifier er seither selbst gesehen hat, rechnet er gleich.
func TestNullifierOhneWallet_Ausgabe(t *testing.T) {
	wurzelJeEintragAb(t, 1)
	w := neueQsWelt(t, 64, 24)
	w.nullifier(pfNAnna, w.praeger)
	w.nach.nullifiers = oeffentlicheNullifier(t, w.cs)
	frage := func(cs *ChainState, tx Transaction) (string, error) {
		cs.mu.Lock()
		defer cs.mu.Unlock()
		u, err := cs.quantenWBescheidLocked(context.Background(), &tx, qwT0+1)
		return u.regel, err
	}
	pruefe := func(wer string, unbekannt bool) {
		t.Helper()
		for i, tx := range []Transaction{w.menschNote(1), w.menschToken(1)} {
			if regel, err := frage(w.cs, tx); err != nil || regel != "" {
				t.Errorf("%s, Art %d, voller Knoten: %q %v", wer, i, regel, err)
			}
			regel, err := frage(w.nach, tx)
			if regel != "" || errors.Is(err, errNullifierOhneWallet) != unbekannt || (err != nil) != unbekannt {
				t.Errorf("%s, Art %d, Knoten aus dem oeffentlichen Snapshot: Befund %q, Fehler %v", wer, i, regel, err)
			}
		}
	}
	pruefe("Mensch aus dem Snapshot", true)
	w.alsPraeger(true)
	pruefe("Mensch ohne Nullifier", true) // hier nicht zu unterscheiden
	w.nullifier(pfNBert, w.praeger)
	pruefe("spaeter registriert", false)
}

// Umzug auf einem solchen Knoten: weder abgewiesen noch verfallen noch
// vollzogen, sondern nicht lesbar. Das gilt fuer den Nullifier selbst und fuer
// die Frage, ob die neue Wallet schon einen hat.
func TestNullifierOhneWallet_Umzug(t *testing.T) {
	z := uzZeit + 100
	for _, fall := range []struct {
		was        string
		nullifiers func(alt string) map[string]string
	}{
		{"alte Wallet unbekannt", func(string) map[string]string {
			return map[string]string{uzN: snapshotNullifierPlatzhalter}
		}},
		{"andere Wallet unbekannt", func(alt string) map[string]string {
			return map[string]string{uzN: alt, pfNAnna: snapshotNullifierPlatzhalter}
		}},
	} {
		f := neuerUzFall(t)
		if b := f.anwenden(f.antrag(f.neuKey, f.neu, f.alt, uzN, z, ""), z+10); len(b) != 0 {
			t.Fatalf("%s: Antrag vorher: %v", fall.was, b)
		}
		offen, _ := f.cs.umzugRegisterJetzt().offen(uzN)
		f.cs.nullifiers = fall.nullifiers(f.alt)
		vorher, zaehler := f.cs.umzugRegisterJetzt().hash, uzZaehler()
		tx := f.antrag(f.neuKey, f.neu, f.alt, uzN, z+20, "")
		f.cs.mu.Lock()
		errAntrag := f.cs.applyUmzugLocked(context.Background(), &tx, z+30)
		u, errVollzug := f.cs.umzugVollzugBedingungenLocked(context.Background(), offen)
		f.cs.mu.Unlock()
		if !errors.Is(errAntrag, errNullifierOhneWallet) || len(uzNeu(zaehler)) != 0 {
			t.Errorf("%s: Antrag: Fehler %v, Befunde %v", fall.was, errAntrag, uzNeu(zaehler))
		}
		if !errors.Is(errVollzug, errNullifierOhneWallet) || u.verfallen {
			t.Errorf("%s: Vollzug: Fehler %v, verfallen %v", fall.was, errVollzug, u.verfallen)
		}
		if f.cs.umzugRegisterJetzt().hash != vorher || !f.mensch(f.alt) || f.mensch(f.neu) {
			t.Errorf("%s: Zustand geaendert", fall.was)
		}
	}
}

// Dasselbe aus der echten Datenbank, im Block und davor. Belegt bleibt der
// Nullifier: Eine zweite Registrierung kommt nicht durch.
func TestNullifierOhneWallet_RealDB(t *testing.T) {
	cs := exportKnoten(t)
	ctx := context.Background()
	anna, bert, ohne := exportWallet(1), exportWallet(2), exportWallet(3)
	nA, nB := exportNullifierNr(1), exportNullifierNr(2)
	eintragen := func(n, wallet string) {
		t.Helper()
		if _, err := cs.db.Exec(`INSERT INTO nullifiers (nullifier, wallet_address) VALUES ($1, $2)
			ON CONFLICT (nullifier) DO UPDATE SET wallet_address = EXCLUDED.wallet_address`, n, wallet); err != nil {
			t.Fatal(err)
		}
	}
	frage := func(wer, wallet, n string, fehler error) {
		t.Helper()
		cs.mu.Lock()
		imBlock, m1, err1 := cs.quantenSNullifierVonLocked(ctx, wallet)
		hat, err3 := cs.umzugHatNullifierLocked(ctx, wallet)
		cs.mu.Unlock()
		davor, m2, err2 := cs.nullifierVonVorLesen(wallet)
		if imBlock != n || davor != n || m1 || m2 || hat != (n != "") {
			t.Errorf("%s: %q %v, davor %q %v, hat %v; erwartet %q", wer, imBlock, m1, davor, m2, hat, n)
		}
		for i, err := range []error{err1, err2, err3} {
			if !errors.Is(err, fehler) {
				t.Errorf("%s, Frage %d: Fehler %v, erwartet %v", wer, i, err, fehler)
			}
		}
	}
	inhaber := func(wer, n, wallet string, fehler error) {
		t.Helper()
		cs.mu.Lock()
		imBlock, err1 := cs.umzugNullifierInhaberLocked(ctx, n)
		cs.mu.Unlock()
		davor, err2 := cs.nullifierInhaberVorLesen(n)
		if imBlock != wallet || davor != wallet || !errors.Is(err1, fehler) || !errors.Is(err2, fehler) || cs.GetWalletByNullifier(n) != wallet {
			t.Errorf("%s: %q %v, davor %q %v; erwartet %q %v", wer, imBlock, err1, davor, err2, wallet, fehler)
		}
	}
	eintragen(nA, anna)
	frage("voll", anna, nA, nil)
	frage("voll, ohne Nullifier", ohne, "", nil)
	inhaber("voll", nA, anna, nil)

	for n, wallet := range oeffentlicheNullifier(t, cs) {
		eintragen(n, wallet)
	}
	eintragen(nB, bert) // spaeter registriert
	frage("aus dem Snapshot", anna, "", errNullifierOhneWallet)
	frage("ohne Nullifier", ohne, "", errNullifierOhneWallet)
	frage("spaeter registriert", bert, nB, nil)
	inhaber("aus dem Snapshot", nA, "", errNullifierOhneWallet)
	inhaber("spaeter registriert", nB, bert, nil)
	inhaber("frei", exportNullifierNr(3), "", nil)
	if benutzt, err := cs.nullifierBenutzt(nA); err != nil || !benutzt {
		t.Errorf("belegter Nullifier gilt als frei: %v %v", benutzt, err)
	}
	eintragen(exportNullifierNr(3), bert) // darf es nicht geben: zwei zu einer Wallet
	cs.mu.Lock()
	defer cs.mu.Unlock()
	if hat, err := cs.umzugHatNullifierLocked(ctx, bert); err != nil || !hat {
		t.Errorf("Wallet mit zwei Nullifiern gilt als frei: %v %v", hat, err)
	}
}
