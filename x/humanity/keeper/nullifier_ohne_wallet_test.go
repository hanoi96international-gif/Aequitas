package keeper

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/crypto"
)

// oeffentlicheNullifier: die Nullifier, die ein Knoten aus dem oeffentlichen
// Snapshot von cs bekommt, mit ihren Wallets.
func oeffentlicheNullifier(t *testing.T, cs *ChainState) map[string]string {
	t.Helper()
	snap := cs.ExportSnapshot(nil, 1, false)
	if snap == nil || len(snap.Nullifiers) == 0 {
		t.Fatal("kein oeffentlicher Snapshot mit Nullifiern")
	}
	return snap.Nullifiers
}

// verschwiegeneNullifier: dieselben Nullifier, wie der oeffentliche Snapshot
// frueherer Fassungen sie nannte: mit dem Platzhalter statt der Wallet.
func verschwiegeneNullifier(t *testing.T, cs *ChainState) map[string]string {
	t.Helper()
	out := map[string]string{}
	for n := range oeffentlicheNullifier(t, cs) {
		out[n] = snapshotNullifierPlatzhalter
	}
	return out
}

// Ein Knoten aus dem oeffentlichen Snapshot kennt hinter jeder Ausgabe denselben
// Menschen wie ein voller Knoten (E44): Er rechnet dieselben Bloecke.
func TestOeffentlicherSnapshot_AusgabeWieVollerKnoten(t *testing.T) {
	wurzelJeEintragAb(t, 1)
	w := neueQsWelt(t, 64, 24)
	w.nullifier(pfNAnna, w.praeger)
	w.nach.nullifiers = oeffentlicheNullifier(t, w.cs)
	for i, tx := range []Transaction{w.menschNote(1), w.menschToken(1)} {
		for wer, cs := range map[string]*ChainState{"voll": w.cs, "aus dem oeffentlichen Snapshot": w.nach} {
			cs.mu.Lock()
			u, err := cs.quantenWBescheidLocked(context.Background(), &tx, qwT0+1)
			cs.mu.Unlock()
			if err != nil || u.regel != "" {
				t.Errorf("Art %d, %s: %q %v", i, wer, u.regel, err)
			}
		}
	}
	w.nach.mu.Lock()
	defer w.nach.mu.Unlock()
	if n, _, err := w.nach.quantenSNullifierVonLocked(context.Background(), w.praeger); err != nil || n != pfNAnna {
		t.Errorf("Mensch hinter der Wallet: %q %v, erwartet %q", n, err, pfNAnna)
	}
}

// Zwei Knoten, einer aus einem Snapshot ohne Wallets: Er weiss nicht, welcher
// Mensch hinter einer Ausgabe steht. Er meldet das als nicht lesbaren Zustand
// und rechnet nicht still einen anderen Menschen als das Netz (Nr. 220). Fuer
// eine Wallet, deren Nullifier er seither selbst gesehen hat, rechnet er gleich.
func TestNullifierOhneWallet_Ausgabe(t *testing.T) {
	wurzelJeEintragAb(t, 1)
	w := neueQsWelt(t, 64, 24)
	w.nullifier(pfNAnna, w.praeger)
	w.nach.nullifiers = verschwiegeneNullifier(t, w.cs)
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
				t.Errorf("%s, Art %d, Knoten aus einem Snapshot ohne Wallets: Befund %q, Fehler %v", wer, i, regel, err)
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
		auskunft, err3 := cs.GetWalletByNullifier(n)
		if imBlock != wallet || davor != wallet || auskunft != wallet || !errors.Is(err1, fehler) || !errors.Is(err2, fehler) || !errors.Is(err3, fehler) {
			t.Errorf("%s: %q %v, davor %q %v, Auskunft %q %v; erwartet %q %v", wer, imBlock, err1, davor, err2, auskunft, err3, wallet, fehler)
		}
	}
	eintragen(nA, anna)
	frage("voll", anna, nA, nil)
	frage("voll, ohne Nullifier", ohne, "", nil)
	inhaber("voll", nA, anna, nil)

	for n, wallet := range verschwiegeneNullifier(t, cs) {
		eintragen(n, wallet)
	}
	eintragen(nA, "") // sehr alter Snapshot
	frage("leere Wallet", anna, "", errNullifierOhneWallet)
	inhaber("leere Wallet", nA, "", errNullifierOhneWallet)
	eintragen(nA, snapshotNullifierPlatzhalter)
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

// Ohne Datenbank liest die Vorpruefung dieselbe Map: Platzhalter und leere
// Wallet sind ein Fehler, ein fehlender Eintrag nicht.
func TestNullifierOhneWallet_VorLesenImSpeicher(t *testing.T) {
	cs := newTestState()
	w := distTestAddr(0x44a1)
	cs.nullifiers = map[string]string{"11": snapshotNullifierPlatzhalter, "12": "", "13": w}
	for n, soll := range map[string]struct {
		wallet string
		fehler error
	}{"11": {"", errNullifierOhneWallet}, "12": {"", errNullifierOhneWallet}, "13": {w, nil}, "14": {"", nil}} {
		if got, err := cs.nullifierInhaberVorLesen(n); got != soll.wallet || !errors.Is(err, soll.fehler) {
			t.Errorf("Nullifier %s: %q %v, erwartet %q %v", n, got, err, soll.wallet, soll.fehler)
		}
	}
	if n, _, err := cs.nullifierVonVorLesen(w); n != "13" || err != nil {
		t.Errorf("bekannte Wallet: %q %v", n, err)
	}
	delete(cs.nullifiers, "11")
	if n, _, err := cs.nullifierVonVorLesen(distTestAddr(0x44a2)); n != "" || !errors.Is(err, errNullifierOhneWallet) {
		t.Errorf("fremde Wallet neben einer leeren: %q %v", n, err)
	}
}

// Die Auskuenfte der API: Weiss der Knoten nicht, wem ein Nullifier gehoert
// oder welchen eine Wallet hat, sagt er das (503). „Niemand“ hiesse fuer den
// Coordinator „nicht registriert“, und ein unterschriebener Nachweis ohne
// Nullifier saehe gueltig aus.
func TestNullifierOhneWallet_Auskuenfte(t *testing.T) {
	cs := newTestState()
	mensch, spaeter, keiner := distTestAddr(0x44b1), distTestAddr(0x44b2), distTestAddr(0x44b3)
	for _, w := range []string{mensch, spaeter, keiner} {
		cs.accounts.Set(w, &AccountState{Address: w, IsHuman: true})
	}
	cs.nullifiers = map[string]string{"21": snapshotNullifierPlatzhalter, "22": spaeter}
	k, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	a := &APIServer{state: cs, blockchain: &BlockDAG{state: cs, signingKey: k}}
	frage := func(h http.HandlerFunc, pfad string) (int, map[string]interface{}) {
		t.Helper()
		ipBurst.Range(func(k, _ any) bool { ipBurst.Delete(k); return true })
		rec := httptest.NewRecorder()
		h(rec, httptest.NewRequest(http.MethodGet, pfad, nil))
		var out map[string]interface{}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("%s: %v in %q", pfad, err, rec.Body)
		}
		return rec.Code, out
	}
	for _, f := range []struct {
		h      http.HandlerFunc
		pfad   string
		status int
		feld   string
		wert   interface{}
	}{
		{a.handleUmzugStand, "/api/umzug?n=21", 503, "inhaber", nil},
		{a.handleUmzugStand, "/api/umzug?n=22", 200, "inhaber", spaeter},
		{a.handleUmzugStand, "/api/umzug?n=23", 200, "inhaber", ""},
		{a.handleNullifierPasst, "/api/nullifier-passt?n=21&wallet=" + mensch, 503, "passt", nil},
		{a.handleNullifierPasst, "/api/nullifier-passt?n=21&wallet=" + snapshotNullifierPlatzhalter, 503, "passt", nil},
		{a.handleNullifierPasst, "/api/nullifier-passt?n=22&wallet=" + spaeter, 200, "passt", true},
		{a.handleNullifierPasst, "/api/nullifier-passt?n=22&wallet=" + mensch, 200, "passt", false},
		{a.handleNullifierPasst, "/api/nullifier-passt?n=0&wallet=" + mensch, 400, "passt", nil},
		{a.handleHumanityCredential, "/api/humanity/credential?wallet=" + mensch, 503, "is_human", nil},
		{a.handleHumanityCredential, "/api/humanity/credential?wallet=" + spaeter, 200, "nullifier", "22"},
	} {
		status, out := frage(f.h, f.pfad)
		if status != f.status || out[f.feld] != f.wert {
			t.Errorf("%s: %d %v; erwartet %d, %s = %v", f.pfad, status, out, f.status, f.feld, f.wert)
		}
		if text := fmt.Sprint(out["error"]); status == 503 && !strings.HasSuffix(text, " not known on this node") {
			t.Errorf("%s: Grund %q, erwartet die fehlende Zuordnung", f.pfad, text)
		}
	}
	// Fehlt nirgends eine Wallet und hat der Mensch trotzdem keinen Nullifier
	// (ein Umzug zwischen den beiden Abfragen), gibt es auch keinen Nachweis.
	cs.nullifiers = map[string]string{"22": spaeter}
	if status, out := frage(a.handleHumanityCredential, "/api/humanity/credential?wallet="+keiner); status != 503 || out["validator_signature"] != nil {
		t.Errorf("Mensch ohne Nullifier: %d %v", status, out)
	}
	cs.nullifiers = map[string]string{"22": spaeter, "24": spaeter} // darf es nicht geben
	if status, out := frage(a.handleHumanityCredential, "/api/humanity/credential?wallet="+spaeter); status != 503 || out["validator_signature"] != nil {
		t.Errorf("Wallet mit zwei Nullifiern: %d %v", status, out)
	}
}

// Mit Datenbank: Fehlt die Wallet nur im Zwischenspeicher, zaehlt die Tabelle.
// Die Diagnose fuer den Betreiber nennt „nicht bekannt“ als eigenes Feld. Laesst
// sich die Tabelle nicht abfragen, ist das nie „niemand“.
func TestNullifierOhneWallet_Auskunft_RealDB(t *testing.T) {
	cs := exportKnoten(t)
	anna, bert := exportWallet(1), exportWallet(2)
	nA, nB := exportNullifierNr(1), exportNullifierNr(2)
	setzen := func(n, wallet string) {
		t.Helper()
		if _, err := cs.db.Exec(`INSERT INTO nullifiers (nullifier, wallet_address) VALUES ($1, $2)
			ON CONFLICT (nullifier) DO UPDATE SET wallet_address = EXCLUDED.wallet_address`, n, wallet); err != nil {
			t.Fatal(err)
		}
	}
	diagnose := func(wer, wallet string, da, unbekannt bool) {
		t.Helper()
		if i := cs.GetRegistrationDebugInfo(wallet); i.NullifierExists != da || i.NullifierUnknown != unbekannt {
			t.Errorf("%s: vorhanden %v, unbekannt %v; erwartet %v, %v", wer, i.NullifierExists, i.NullifierUnknown, da, unbekannt)
		}
	}
	a := &APIServer{state: cs, blockchain: nachspielDAG(cs)}
	// Die Zustandsanzeige nennt den Grund, warum Umzuege und Meldungen haengen.
	anzeige := func(erwartet string) {
		t.Helper()
		rec := httptest.NewRecorder()
		a.handleCombinedHealth(rec, httptest.NewRequest(http.MethodGet, "/api/health/combined", nil))
		for _, text := range []string{"does not know the wallet of at least one nullifier", "nullifiers could not be read"} {
			if strings.Contains(rec.Body.String(), text) != (text == erwartet) {
				t.Errorf("Zustandsanzeige: %q erwartet, %s", erwartet, rec.Body)
			}
		}
	}
	setzen(nA, anna)
	anzeige("")
	cs.nullifiers = map[string]string{nA: snapshotNullifierPlatzhalter}
	if w, err := cs.GetWalletByNullifier(nA); err != nil || w != anna {
		t.Errorf("Platzhalter im Zwischenspeicher, Wallet in der Tabelle: %q %v", w, err)
	}
	diagnose("Mensch", anna, true, false)
	diagnose("kein Mensch", bert, false, false)
	setzen(nB, "")
	anzeige("does not know the wallet of at least one nullifier")
	setzen(nB, snapshotNullifierPlatzhalter)
	anzeige("does not know the wallet of at least one nullifier")
	diagnose("Mensch neben einem Platzhalter", anna, true, false)
	diagnose("vielleicht der hinter dem Platzhalter", bert, false, true)
	cs.db.Close()
	if w, err := cs.GetWalletByNullifier(nB); err == nil || w != "" {
		t.Errorf("Tabelle nicht abfragbar: %q %v", w, err)
	}
	diagnose("Tabelle nicht abfragbar", anna, false, true)
	// Die Auskuenfte nennen das nicht „hier nicht bekannt“.
	anzeige("nullifiers could not be read")
	for pfad, h := range map[string]http.HandlerFunc{
		"/api/umzug?n=" + nB: a.handleUmzugStand,
		"/api/nullifier-passt?n=" + nB + "&wallet=" + anna: a.handleNullifierPasst,
	} {
		rec := httptest.NewRecorder()
		h(rec, httptest.NewRequest(http.MethodGet, pfad, nil))
		if rec.Code != 503 || !strings.Contains(rec.Body.String(), "not readable right now") {
			t.Errorf("%s: %d %s", pfad, rec.Code, rec.Body)
		}
	}
}

// Der Proof-Server bekommt nie den Platzhalter gemeldet und auch nicht die
// Wallet der Warteschlange, wenn der Knoten die heutige nicht kennt: Der
// Eintrag wartet. Andere Menschen kommen dran, und sobald die Wallet da ist,
// geht auch dieser hinaus.
func TestNullifierOhneWallet_ProofServer_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	proofSchlangeLeeren(t, cs)
	p := neueProofAttrappe(t)
	w := func(i int) string { return distTestAddr(0x7c00 + i) }
	for i, n := range []string{"201", "202", "203", "204", "205"} {
		proofMensch(t, cs, proofTestKey(i+1), n, w(i+1), false)
	}
	setzen := func(wallet, n string) {
		t.Helper()
		if _, err := cs.db.Exec(`UPDATE nullifiers SET wallet_address = $1 WHERE nullifier = $2`, wallet, n); err != nil {
			t.Fatal(err)
		}
	}
	melden := func() []string {
		t.Helper()
		if _, err := cs.db.Exec(`UPDATE proof_server_sync_queue SET next_retry_at = 0`); err != nil {
			t.Fatal(err)
		}
		vorher := len(p.paare())
		RetryProofServerSyncQueue(cs)
		neu := slices.Clone(p.paare()[vorher:])
		slices.Sort(neu)
		return neu
	}
	paar := func(i int) string { return proofTestKey(i) + " " + w(i) }
	cs.QueueProofServerSync(proofTestKey(1), w(1), "stand schon in der Warteschlange")
	cs.QueueProofServerSync(proofTestKey(3), w(3), "stand schon in der Warteschlange")
	// 1 und 3 stehen schon in der Warteschlange, 2 und 5 noch nicht.
	setzen(snapshotNullifierPlatzhalter, "201")
	setzen(snapshotNullifierPlatzhalter, "202")
	setzen("", "203")
	setzen("", "205")
	if n, err := cs.proofSyncNachreihen(); err != nil || n != 1 {
		t.Fatalf("eingereiht %d, %v; erwartet nur den Menschen mit bekannter Wallet", n, err)
	}
	if got := melden(); !slices.Equal(got, []string{paar(4)}) {
		t.Fatalf("gemeldet %v, erwartet %v", got, paar(4))
	}
	if rest := proofSchlange(t, cs); len(rest) != 2 || rest[proofTestKey(1)] != w(1) || rest[proofTestKey(3)] != w(3) {
		t.Fatalf("Warteschlange: %v", rest)
	}
	for i, n := range []string{"201", "202", "203"} {
		setzen(w(i+1), n)
	}
	setzen(w(5), "205")
	if n, err := cs.proofSyncNachreihen(); err != nil || n != 3 { // der gemeldete kommt mit, er schadet nicht
		t.Fatalf("eingereiht %d, %v", n, err)
	}
	if got := melden(); !slices.Equal(got, []string{paar(1), paar(2), paar(3), paar(4), paar(5)}) {
		t.Fatalf("gemeldet %v", got)
	}
}
