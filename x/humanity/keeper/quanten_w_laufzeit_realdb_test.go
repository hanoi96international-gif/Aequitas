package keeper

import (
	"context"
	"testing"
)

// Mit Datenbank: Ist nicht lesbar, wem der Nullifier gehoert, kommt ein Fehler
// und kein Befund, und der Token bleibt. Danach laeuft er ueber die echte Annahme
// ab, und nach einem Neustart steht dasselbe da: Geld, Urteil und Wurzel.
func TestQuantenWLaufzeit_RealDB(t *testing.T) {
	truncateDistTestTables(t)
	w := ablaufWelt(t)
	quantenWAbOverride.Store(1)
	quantenSPfaenderAbOverride.Store(1)
	w.annehmen(w.menschToken(1), qwT0+1)
	K := w.p.K
	w.fwSetzen(func(r *quantenWRegister) {
		e := r.Token.hole(K).tiefeKopie()
		e.Zeit = nowUnix() - quantenWLaufzeit - 10
		r.Token.setze(K, e)
	})

	cs := testKnoten(t, "unused-quanten-w-laufzeit-realdb-test.json")
	if !cs.useDB {
		t.Fatal("erwartet eine echte PostgreSQL-Verbindung")
	}
	neu := distTestAddr(0x5a11) // nach einem Umzug: weder im Speicher noch im Register
	praegerZeile(t, cs, neu, 5, true)
	praegerZeile(t, cs, quantenWTopfAddr, 2, false)
	t.Cleanup(func() { cs.db.Exec(`DELETE FROM nullifiers WHERE nullifier = $1`, pfNBert) })
	if _, err := cs.db.Exec(`INSERT INTO nullifiers (nullifier, wallet_address) VALUES ($1, $2)`, pfNBert, neu); err != nil {
		t.Fatal(err)
	}
	if err := qwtSetzen(t, cs, context.Background(), w.cs.quantenWJetzt().kopie()); err != nil {
		t.Fatal(err)
	}

	kaputt, err := cs.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := kaputt.Exec(`SELECT 1/0`); err == nil {
		t.Fatal("Testaufbau: SELECT 1/0 ohne Fehler")
	}
	tx := ablaufTx(K)
	cs.mu.Lock()
	u, err := cs.quantenWBescheidLocked(withTx(context.Background(), kaputt), &tx, nowUnix())
	cs.mu.Unlock()
	if err == nil || u.regel != "" {
		t.Errorf("Inhaber nicht lesbar: Befund %q, Fehler %v; erwartet nur den Fehler", u.regel, err)
	}
	if err := kaputt.Rollback(); err != nil {
		t.Fatal(err)
	}

	fertig, err := cs.quantenWAnnehmen(tx)
	if err != nil || fertig.QuantenW.WertAn != neu || fertig.QuantenW.Wert != 2_000_000 {
		t.Fatalf("Annahme: %v %+v", err, fertig.QuantenW)
	}
	wieder := testKnoten(t, "unused-quanten-w-laufzeit-realdb-test-2.json")
	if wieder.quantenWWurzel() != cs.quantenWWurzel() || wieder.quantenWWurzel() == "" {
		t.Error("nach dem Neustart eine andere Wurzel")
	}
	tot, da := wieder.quantenWJetzt().Tote.lies(K)
	if !da || tot.Urteil != quantenWUrteilAbgelaufen || tot.Mensch != pfNBert || wieder.quantenWJetzt().Token.hole(K) != nil {
		t.Errorf("nach dem Neustart gemerkt: %+v", tot)
	}
	konto, err := wieder.kontostandVorLesen(context.Background(), neu)
	if err != nil {
		t.Fatal(err)
	}
	wieder.mu.RLock()
	stand, err := wieder.quantenWMikroAnsichtLocked(neu, konto)
	wieder.mu.RUnlock()
	if err != nil || stand != 7_000_000 {
		t.Errorf("nach dem Neustart hat die Wallet %d, Fehler %v", stand, err)
	}
}
