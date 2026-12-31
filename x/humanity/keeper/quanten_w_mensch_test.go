package keeper

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"
)

// menschNote und menschToken: eine weitere Ausgabe von w.praeger mit eigenem K.
func (w *qsWelt) menschNote(i int) Transaction {
	w.p = qwPraegen(w.p.n, 3, 5, int64(9000+i))
	return w.praegenTx(qwT0, 2_000_000)
}

func (w *qsWelt) menschToken(i int) Transaction {
	w.p = qwPraegen(w.p.n, 3, 5, int64(9500+i))
	return w.ausgebenTx(qwT0, 2_000_000)
}

func (w *qsWelt) regel(tx Transaction, zeit int64) string {
	w.t.Helper()
	a, b := w.bescheid(w.cs, tx, zeit).regel, w.bescheid(w.nach, tx, zeit).regel
	if a != b {
		w.t.Fatalf("Knoten uneins: %q und %q", a, b)
	}
	return a
}

// beendet: zahl vor kurzem beendete Eintraege dieses Menschen.
func (w *qsWelt) beendet(mensch string, zahl int) {
	w.t.Helper()
	w.fwSetzen(func(r *quantenWRegister) {
		r.JeEintrag = true
		for i := range zahl {
			h := quantenWHash([]byte(mensch), []byte{byte(i)})
			r.Tote.setze(hex.EncodeToString(h[:]), quantenWTot{Zeit: qwT0, Ende: qwT0, Urteil: quantenWUrteilTot, Mensch: mensch})
		}
	})
}

// alsPraeger: ab hier gibt diese Wallet aus.
func (w *qsWelt) alsPraeger(menschlich bool) string {
	k, a := neuerSchluessel(w.t)
	w.keys[a], w.praeger = k, a
	for _, cs := range []*ChainState{w.cs, w.nach} {
		if menschlich {
			addHuman(cs, a, 100)
		} else {
			cs.accounts.Set(a, &AccountState{Address: a, Balance: NewDecimal(100)})
		}
	}
	return a
}

// Ein Mensch hat hoechstens quantenWJeMenschHoechstens Eintraege, W und S
// zusammen, lebend und vor kurzem beendet, ueber jede seiner Adressen: seine
// Wallet, die Signieradresse seines Validators, die neue Wallet nach einem
// Umzug. Andere bleiben davon unberuehrt.
func TestQuantenWMensch_GrenzeUeberAlleAdressen(t *testing.T) {
	wurzelJeEintragAb(t, 1)
	w := neueQsWelt(t, 64, 24)
	z := qwT0
	alt := w.praeger
	w.nullifier(pfNAnna, alt)
	w.beendet(pfNAnna, quantenWJeMenschHoechstens-4)
	w.annehmen(w.menschNote(1), z+1)
	w.annehmen(w.menschToken(1), z+1)
	signier := w.alsPraeger(false)
	if r := w.regel(w.menschNote(2), z+1); r != "quanten_w_mensch" {
		t.Fatalf("ungebundene Adresse gibt aus: %q", r)
	}
	w.betreiber[signier] = alt
	w.annehmen(w.menschNote(2), z+1)
	letzte := w.p.K
	w.annehmen(w.menschToken(2), z+1)

	voll := func(wer string) {
		t.Helper()
		for i, tx := range []Transaction{w.menschNote(3), w.menschToken(3)} {
			if r := w.regel(tx, z+2); r != "quanten_w_je_mensch" {
				t.Errorf("%s, Art %d: %q, erwartet die Grenze je Mensch", wer, i, r)
			}
		}
	}
	voll("Signieradresse")
	w.praeger = alt
	voll("eigene Wallet")
	w.alsPraeger(true)
	w.nullifier(pfNAnna, w.praeger)
	voll("neue Wallet nach dem Umzug")

	// Ein anderer Mensch, ohne Nullifier: Sein Konto zaehlt.
	umgezogen := w.praeger
	anderer := w.alsPraeger(true)
	w.annehmen(w.menschNote(4), z+3)
	if m := w.cs.quantenWJetzt().Noten.hole(w.p.K).Mensch; m != anderer {
		t.Errorf("Mensch %q, erwartet das Konto", m)
	}

	// Ist ein Eintrag vergessen, ist wieder ein Platz frei.
	for _, cs := range []*ChainState{w.cs, w.nach} {
		reg := cs.quantenWJetzt().kopie()
		reg.Noten.loesche(letzte)
		cs.mu.Lock()
		err := cs.quantenWSetzenLocked(context.Background(), reg)
		cs.mu.Unlock()
		if err != nil {
			t.Fatal(err)
		}
	}
	w.praeger = umgezogen
	w.annehmen(w.menschToken(5), z+4)
	if m := w.cs.quantenWJetzt().Token.hole(w.p.K).Mensch; m != pfNAnna {
		t.Errorf("Mensch %q, erwartet der Nullifier", m)
	}
	voll("nach dem Nachruecken")
}

// Vor dem Stichtag bleibt alles, wie es war; was dann entstand, zaehlt fuer
// niemanden. Einmal umgestellt, gilt die Grenze auch fuer eine frueher gebuchte
// Transaktion: Eine Buchzeit darf etwas nach ihrem Block liegen, also stellt schon
// ein Block kurz vor dem Stichtag um.
func TestQuantenWMensch_Stichtag(t *testing.T) {
	w := neueQsWelt(t, 64, 24)
	z := qwT0
	wurzelJeEintragAb(t, z+30)
	for i := 1; i <= quantenWGrosseJeMensch+1; i++ {
		w.annehmen(w.menschNote(i), z+1)
	}
	if s := w.cs.quantenWJetzt().kodiert(); strings.Contains(s, "mensch") {
		t.Error("vor dem Stichtag steht ein Mensch im Register")
	}
	w.annehmenIm(w.menschToken(1), z+30, z+28)
	for i := 2; i <= quantenWJeMenschHoechstens; i++ {
		w.annehmenIm(w.menschToken(i), z+29, z+29)
	}
	if n, _ := w.cs.quantenWJetzt().zahlVon(w.praeger); n != quantenWJeMenschHoechstens {
		t.Errorf("%d Eintraege des Menschen, erwartet %d", n, quantenWJeMenschHoechstens)
	}
	if r := w.regel(w.menschNote(9), z+29); r != "quanten_w_je_mensch" {
		t.Errorf("frueher gebucht: %q", r)
	}
}

// Ist nicht lesbar, wer hinter dem Ausgeber steht, wird nichts ausgegeben und
// nichts abgewiesen: Der Knoten rechnet spaeter noch einmal. Zwei Nullifier fuer
// ein Konto darf es nicht geben.
func TestQuantenWMensch_NichtLesbarUndUneindeutig(t *testing.T) {
	wurzelJeEintragAb(t, 1)
	w := neueQsWelt(t, 64, 24)
	w.nullifier(pfNAnna, w.praeger)
	w.nullifier(pfNBert, w.praeger)
	if r := w.regel(w.menschNote(1), qwT0+1); r != "quanten_w_mensch" {
		t.Errorf("zwei Nullifier: %q", r)
	}
	w.nullifier(pfNBert, "")
	w.nullifier(pfNAnna, "")
	w.nullifier("0x12", w.praeger)
	if r := w.regel(w.menschNote(1), qwT0+1); r != "quanten_w_mensch" {
		t.Errorf("Nullifier in falscher Schreibweise: %q", r)
	}

	signier := w.alsPraeger(false)
	vorher := quantenWBetreiberVon
	t.Cleanup(func() { quantenWBetreiberVon = vorher })
	quantenWBetreiberVon = func(cs *ChainState, ctx context.Context, a string) (string, error) {
		if strings.EqualFold(a, signier) {
			return "", errors.New("im Test")
		}
		return vorher(cs, ctx, a)
	}
	for i, tx := range []Transaction{w.menschNote(1), w.menschToken(1)} {
		w.cs.mu.Lock()
		u, err := w.cs.quantenWBescheidLocked(context.Background(), &tx, qwT0+1)
		w.cs.mu.Unlock()
		if err == nil || u.regel != "" {
			t.Errorf("Art %d: Befund %q, Fehler %v; erwartet nur den Fehler", i, u.regel, err)
		}
	}
	// Der Betreiber ist kein Mensch (mehr).
	_, fremd := neuerSchluessel(t)
	quantenWBetreiberVon = func(cs *ChainState, ctx context.Context, a string) (string, error) {
		if strings.EqualFold(a, signier) {
			return fremd, nil
		}
		return vorher(cs, ctx, a)
	}
	if r := w.regel(w.menschToken(1), qwT0+1); r != "quanten_w_mensch" {
		t.Errorf("Betreiber ohne Registrierung: %q", r)
	}
}

// MISSBRAUCH: In einer gescheiterten Transaktion ist nichts lesbar. Konto des
// Ausgebers, Konto des Betreibers und Nullifier stehen nacheinander nur in der
// Datenbank: Jedes Mal kommt ein Fehler ohne Mensch und ohne Befund, sonst wiese
// der Knoten eine gueltige Transaktion bei der Annahme ab oder merkte sich das
// Konto statt des Nullifiers. Danach, wieder lesbar, kommt der Nullifier. Beim
// Nachspielen rollt auch dieser Fehler den Block zurueck; das prueft der Test
// nicht.
func TestQuantenWMensch_NichtLesbar_RealDB(t *testing.T) {
	wurzelJeEintragAb(t, 1)
	truncateDistTestTables(t)
	cs := testKnoten(t, "unused-quanten-w-mensch-realdb-test.json")
	if !cs.useDB {
		t.Fatal("erwartet eine echte PostgreSQL-Verbindung")
	}
	mensch, signier := distTestAddr(0x5a01), distTestAddr(0x5a02)
	praegerZeile(t, cs, mensch, 5, true)
	praegerZeile(t, cs, signier, 5, false)
	t.Cleanup(func() { cs.db.Exec(`DELETE FROM nullifiers WHERE nullifier = $1`, pfNAnna) })
	if _, err := cs.db.Exec(`INSERT INTO nullifiers (nullifier, wallet_address) VALUES ($1, $2)`, pfNAnna, mensch); err != nil {
		t.Fatal(err)
	}
	vorher := quantenWBetreiberVon
	t.Cleanup(func() { quantenWBetreiberVon = vorher })
	quantenWBetreiberVon = func(_ *ChainState, _ context.Context, a string) (string, error) {
		if a == signier {
			return mensch, nil
		}
		return "", nil
	}
	reg := &quantenWRegister{JeEintrag: true}
	frage := func(ctx context.Context, wallet string) (string, string, error) {
		cs.mu.Lock()
		defer cs.mu.Unlock()
		m, u, err := cs.quantenWMenschLocked(ctx, wallet, strings.Repeat("c", 64), quantenWPlatzKlein, reg, qwT0)
		return m, u.regel, err
	}
	for _, f := range []struct {
		was, wallet string
		warm        []string
	}{
		{"Konto des Ausgebers", mensch, nil},
		{"Konto des Betreibers", signier, []string{signier}},
		{"Nullifier", mensch, []string{mensch}},
	} {
		kaltMachen(t, cs, mensch)
		kaltMachen(t, cs, signier)
		cs.mu.Lock()
		err := cs.kontenLadenLocked(context.Background(), f.warm...)
		cs.mu.Unlock()
		if err != nil {
			t.Fatal(err)
		}
		tx, err := cs.db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(`SELECT 1/0`); err == nil {
			t.Fatal("Testaufbau: SELECT 1/0 ohne Fehler")
		}
		if m, regel, err := frage(withTx(context.Background(), tx), f.wallet); err == nil || m != "" || regel != "" {
			t.Errorf("%s nicht lesbar: Mensch %q, Befund %q, Fehler %v; erwartet nur den Fehler", f.was, m, regel, err)
		}
		if err := tx.Rollback(); err != nil {
			t.Fatal(err)
		}
		if m, regel, err := frage(context.Background(), f.wallet); err != nil || m != pfNAnna || regel != "" {
			t.Errorf("%s wieder lesbar: Mensch %q, Befund %q, Fehler %v", f.was, m, regel, err)
		}
	}
}

// Wer keinen Platz mehr hat, zahlt weder fuer eine Bestellung noch fuer eine
// Vormerkung ein Pfand.
func TestQuantenWMensch_BestellenUndVormerken(t *testing.T) {
	wurzelJeEintragAb(t, 1)
	t.Run("bestellen", func(t *testing.T) {
		w := neueBWelt(t)
		w.beendet(w.praeger, quantenWJeMenschHoechstens-quantenWGrosseJeMensch-1)
		for i := 1; i <= quantenWGrosseJeMensch; i++ {
			w.annehmen(w.menschNote(i), w.z)
		}
		w.p = qwPraegen(w.p.n, 3, 5, 9899)
		if r := w.regel(w.bestellenTx(w.praeger, w.keys[w.praeger], w.p.K, 5, w.p.t, w.z), w.z); r != "" {
			t.Errorf("vier Noten sperren die kleinen Token: %q", r)
		}
		w.beendet(w.praeger, quantenWJeMenschHoechstens-quantenWGrosseJeMensch)
		w.p = qwPraegen(w.p.n, 3, 5, 9900)
		if r := w.regel(w.bestellenTx(w.praeger, w.keys[w.praeger], w.p.K, 5, w.p.t, w.z), w.z); r != "quanten_w_je_mensch" {
			t.Errorf("%q", r)
		}
		w.alsPraeger(true)
		w.annehmen(w.bestellenTx(w.praeger, w.keys[w.praeger], w.p.K, 5, w.p.t, w.z), w.z)
	})
	t.Run("vormerken", func(t *testing.T) {
		w := neueS3Welt(t)
		for i := 1; i <= quantenWGrosseJeMensch; i++ {
			w.annehmen(w.menschNote(i), w.z)
		}
		if r := w.regel(w.menschNote(9), w.z); r != "quanten_w_je_mensch" {
			t.Errorf("fuenfte Note: %q", r)
		}
		K := strings.Repeat("7e", 32)
		if r := w.regel(w.vormerkenTx(w.praeger, w.keys[w.praeger], K, w.anna, s3N, s3Deckung, w.z), w.z); r != "quanten_w_je_mensch" {
			t.Errorf("%q", r)
		}
		w.alsPraeger(true)
		w.annehmen(w.vormerkenTx(w.praeger, w.keys[w.praeger], K, w.anna, s3N, s3Deckung, w.z), w.z)
	})
}

// Endet ein Eintrag, eingeloest oder gesperrt, zaehlt er bis zum Ende des
// Fensters weiter fuer den Menschen, der ihn ausgegeben hat. Sonst koennte er
// ohne Grenze ausgeben und einloesen.
func TestQuantenWMensch_BeendeteBehaltenDenMenschen(t *testing.T) {
	wurzelJeEintragAb(t, 1)
	pruefe := func(name string, w *qwWelt, urteil string) {
		t.Helper()
		for _, cs := range []*ChainState{w.cs, w.nach} {
			reg := cs.quantenWJetzt()
			tot, da := reg.Tote.lies(w.p.K)
			if alle, gross := reg.zahlVon(pfNAnna); !da || tot.Urteil != urteil || tot.Mensch != pfNAnna || alle != 1 || gross != 0 {
				t.Errorf("%s: %+v (%v), der Mensch zaehlt %d und %d", name, tot, da, alle, gross)
			}
		}
	}
	// Auch bevor sich das Register merkt, wie ein Eintrag endete.
	for _, mitUrteil := range []bool{false, true} {
		qwuAktiv(t)
		urteil := func(u string) string { return u }
		if !mitUrteil {
			quantenWUrteilAbOverride.Store(math.MaxInt64)
			urteil = func(string) string { return "" }
		}
		for _, tot := range []bool{false, true} {
			w := neueQsWelt(t, 124, 80)
			w.nullifier(pfNAnna, w.praeger)
			w.bereit(qwT0)
			if tot {
				w.totMachen(qwT0 + 50)
				pruefe("gesperrter Token", w.qwWelt, urteil(quantenWUrteilTot))
			} else {
				w.einloesen(qwT0 + 50)
				pruefe("eingeloester Token", w.qwWelt, urteil(quantenWUrteilEingeloest))
			}
		}
	}

	w := neueQwWelt(t, 200)
	z := qwT0
	w.nullifier(pfNAnna, w.praeger)
	w.annehmen(w.praegenTx(z, 10_000_000), z+1)
	w.annehmen(w.anfrageTx(w.bert, 0, qwLK, w.bert, z+100), z+101)
	w.annehmen(w.zufallTx(0), z+102)
	a := w.anfrage(w.cs)
	w.annehmen(w.antwortTx(w.bert, 0, w.p.ehrlich(a.Stellen, a.Basen)), z+103)
	w.annehmen(w.offenTx(0, a.Stellen), z+104)
	pruefe("eingeloeste Note", w, quantenWUrteilEingeloest)
}

// Ein Register mit einem Menschen, der so nie entstehen konnte, wird abgewiesen:
// aus einem Snapshot oder aus der Tabelle.
func TestQuantenWMensch_RegisterStreng(t *testing.T) {
	wurzelJeEintragAb(t, 1)
	w := neueQsWelt(t, 64, 24)
	w.nullifier(pfNAnna, w.praeger)
	w.beendet(pfNAnna, quantenWJeMenschHoechstens-4)
	for i := 1; i <= 2; i++ {
		w.annehmen(w.menschNote(i), qwT0+1)
		w.annehmen(w.menschToken(i), qwT0+1)
	}
	w.alsPraeger(true)
	w.annehmen(w.menschNote(3), qwT0+1)
	gut := w.cs.quantenWJetzt().kodiert()
	r, err := quantenWRegisterLesen(gut)
	if err != nil {
		t.Fatal(err)
	}
	anna, grosse := r.zahlVon(pfNAnna)
	andere, _ := r.zahlVon(w.praeger)
	if r.kodiert() != gut || anna != quantenWJeMenschHoechstens || grosse != 2 || andere != 1 {
		t.Fatalf("gelesen und wieder geschrieben: %d (%d grosse) und %d Eintraege, gleich: %v", anna, grosse, andere, r.kodiert() == gut)
	}
	mensch := func(m string) string { return fmt.Sprintf(`"mensch":%q`, m) }
	for name, s := range map[string]string{
		"ein Eintrag zu viel":                  strings.Replace(gut, mensch(w.praeger), mensch(pfNAnna), 1),
		"grosse Buchstaben":                    strings.Replace(gut, mensch(w.praeger), mensch(strings.ToUpper(w.praeger)), 1),
		"Nullifier hexadezimal":                strings.Replace(gut, mensch(pfNAnna), mensch("0x12"), 1),
		"Nullifier mit fuehrender Null":        strings.Replace(gut, mensch(pfNAnna), mensch("0"+pfNAnna), 1),
		"im Format von vor dem Stichtag":       strings.Replace(gut, fmt.Sprintf(`"format":%d,`, quantenWFormatEintrag), "", 1),
		"alle vom selben, bei Noten wie Token": strings.ReplaceAll(gut, mensch(w.praeger), mensch(pfNAnna)),
	} {
		if s == gut {
			t.Errorf("%s: nichts geaendert", name)
		} else if _, err := quantenWRegisterLesen(s); err == nil {
			t.Errorf("%s: angenommen", name)
		}
	}
}

// Ebenso eines, in dem ein Mensch einen grossen Eintrag zu viel hat, auch wenn
// er insgesamt unter seiner Grenze bleibt.
func TestQuantenWMensch_GrosseStreng(t *testing.T) {
	wurzelJeEintragAb(t, 1)
	w := neueQsWelt(t, 64, 24)
	w.nullifier(pfNAnna, w.praeger)
	for i := range quantenWGrosseJeMensch {
		w.annehmen(w.menschNote(i+1), qwT0+1)
	}
	w.alsPraeger(true)
	w.annehmen(w.menschNote(quantenWGrosseJeMensch+1), qwT0+1)
	gut := w.cs.quantenWJetzt().kodiert()
	if _, err := quantenWRegisterLesen(gut); err != nil {
		t.Fatal(err)
	}
	s := strings.Replace(gut, fmt.Sprintf(`"mensch":%q`, w.praeger), fmt.Sprintf(`"mensch":%q`, pfNAnna), 1)
	if _, err := quantenWRegisterLesen(s); s == gut || err == nil || !strings.Contains(err.Error(), "Mensch des Ausgebers") {
		t.Errorf("%d grosse Eintraege eines Menschen: %v", quantenWGrosseJeMensch+1, err)
	}
}

// Einloesen und Anmelden aendern eine Kopie des Eintrags. Fehlt darin ein Feld,
// etwa der Mensch, zaehlte der Eintrag danach fuer niemanden mehr. Ein neues
// Feld faellt hier auf, solange es im Test leer ist.
func TestQuantenWMensch_KopieVollstaendig(t *testing.T) {
	wurzelJeEintragAb(t, 1)
	w := neueQsWelt(t, 64, 24)
	w.nullifier(pfNAnna, w.praeger)
	w.annehmen(w.menschNote(1), qwT0+1)
	note := w.cs.quantenWJetzt().Noten.hole(w.p.K).tiefeKopie()
	note.note.Benutzt[1] = true // die Kopie macht aus "keine Karte" eine leere
	w.annehmen(w.menschToken(1), qwT0+1)
	token := w.cs.quantenWJetzt().Token.hole(w.p.K)
	for _, f := range []struct{ alt, neu any }{{note, note.tiefeKopie()}, {token, token.tiefeKopie()}} {
		v := reflect.ValueOf(f.alt).Elem()
		for i := range v.NumField() {
			if v.Field(i).IsZero() {
				t.Errorf("%s.%s ist leer, der Vergleich sagt nichts darueber", v.Type(), v.Type().Field(i).Name)
			}
		}
		if !reflect.DeepEqual(f.alt, f.neu) {
			t.Errorf("%s: die Kopie weicht ab", v.Type())
		}
	}
}

// Die Grenze je Mensch laesst mehreren Menschen Platz.
func TestQuantenWMensch_GrenzeUnterDemRegister(t *testing.T) {
	if 3*quantenWGrosseJeMensch > min(quantenWNotenHoechstens, quantenWPlaetzeGross) || 50*quantenWJeMenschHoechstens > min(quantenWPlaetzeKlein, quantenWToteJeEintrag) ||
		quantenWGrosseJeMensch < quantenWJePraegerHoechstens {
		t.Error("ein Mensch belegt zu viel vom Register, oder die Kette ist strenger als der Dienst der Validatoren")
	}
	if quantenWJeEintragAbUnix != math.MaxInt64 {
		t.Error("Stichtag gesetzt: Vorher den Text der Website und der App zur Grenze je Mensch pruefen")
	}
}
