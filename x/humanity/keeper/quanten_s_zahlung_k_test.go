package keeper

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// K eines Tokens fuer Zahlungen und wie lange die Kette ein beendetes K behaelt
// (quanten_s_zahlung.go).

// MISSBRAUCH: Wer K vor dem Block sieht, kann es nicht selbst ausgeben, und niemand
// nimmt ein K, das nicht aus seiner Wallet kommt.
func TestQuantenSZahlungK_GehoertDemAusgeber(t *testing.T) {
	w := zahlungWelt(t)
	fremd := strings.Repeat("ab", 32)
	for name, aendern := range map[string]func(q *QuantenWAngaben){
		"K aus einer anderen Wallet": func(q *QuantenWAngaben) { q.K = quantenSZahlungK(w.anna, zahlKZufall) },
		"andere Zufallszahl":         func(q *QuantenWAngaben) { q.KZufall = fremd },
		"ohne Zufallszahl":           func(q *QuantenWAngaben) { q.K, q.KZufall = quantenSZahlungK(w.praeger, ""), "" },
		"Zufallszahl zu kurz": func(q *QuantenWAngaben) {
			q.K, q.KZufall = quantenSZahlungK(w.praeger, "6c"), "6c"
		},
		"ohne Kennung":          func(q *QuantenWAngaben) { q.K = fremd },
		"Kennung mit anderem K": func(q *QuantenWAngaben) { q.K = quantenSZahlungKVorn + fremd[8:] },
	} {
		if r := w.regel(w.zahlungTx(aendern), qwT0+1); r != "quanten_w_form" {
			t.Errorf("%s: %q", name, r)
		}
	}
	// Anna nimmt K, Zufallszahl und Bestaetigungen aus der Ausgabe eines anderen.
	tx := w.zahlungTx(nil)
	q := tx.QuantenW
	tx.Wallet, q.Inhaber = w.anna, w.anna
	q.WalletSig = personalSign(t, w.keys[w.anna], quantenWSAusgabeNachrichtArt(w.anna, q.K, q.N, q.T, q.Wurzel, q.Validatoren, nil, nil, w.anna, q.Deckung, qwT0, q.Tol, q.ProbeArt))
	if r := w.regel(tx, qwT0+1); r != "quanten_w_form" {
		t.Errorf("fremde Ausgabe uebernommen: %q", r)
	}
	if K := quantenSZahlungK(w.praeger, zahlKZufall); !istHash64(K) || K == quantenSZahlungK(w.anna, zahlKZufall) || K == quantenSZahlungK(w.praeger, fremd) {
		t.Errorf("K = %s", K)
	}
	if r := w.regel(w.zahlungTx(nil), qwT0+1); r != "" {
		t.Errorf("die echte Ausgabe: %q", r)
	}
}

// MISSBRAUCH: Ab dem Stichtag traegt nichts anderes ein K mit der Kennung. Sonst
// bestellte jemand das K einer fremden Ausgabe, oder ein bisheriger Token waere zu
// frueh vergessen und liesse sich noch einmal ausgeben.
func TestQuantenSZahlungK_KennungNurDort(t *testing.T) {
	w := zahlungWelt(t)
	zahlungAb(t, qwT0)
	K := w.p.K
	ausgeben := w.ausgebenTx(qwT0, 10_000_000)
	arten := map[string]Transaction{"Note": w.praegenTx(qwT0, 10_000_000), "bisheriger Token": ausgeben}
	for _, art := range []string{quantenSBestellenTxArt, quantenS3VormerkenTxArt} {
		arten[art] = Transaction{Type: art, Wallet: w.anna, DistributionAt: qwT0, QuantenW: &QuantenWAngaben{K: K}}
	}
	for name, tx := range arten {
		if !quantenSZahlungKFremd(&tx, qwT0) {
			t.Errorf("%s mit Kennung: erlaubt", name)
		}
		if !quantenSZahlungKFremd(&tx, qwT0-1) {
			t.Errorf("%s mit Kennung, im letzten Block vor dem Stichtag: erlaubt", name)
		}
		if r := w.regel(tx, qwT0+1); r != "quanten_w_form" {
			t.Errorf("%s mit Kennung: %q", name, r)
		}
		// Vor dem Stichtag gilt die bisherige Regel, und die Kette behaelt das K dann
		// so lange wie bisher. Danach hilft eine frueher unterschriebene Zeit nicht.
		vor, q := tx, *tx.QuantenW
		vor.DistributionAt, vor.QuantenW = qwT0-1, &q
		if quantenSZahlungKFremd(&vor, qwT0-1) || quantenWBehaltenFuer(K, qwT0-1) != quantenWToteBehalten {
			t.Errorf("%s vor dem Stichtag: abgewiesen oder zu kurz behalten", name)
		}
		if !quantenSZahlungKFremd(&vor, qwT0) || w.regel(vor, qwT0) != "quanten_w_form" {
			t.Errorf("%s vor dem Stichtag unterschrieben, danach eingereicht: erlaubt", name)
		}
		// Auch nicht mit einer zurueckdatierten Buchzeit.
		vor.BuchAt = qwT0 - 1
		if _, ok := quantenWBuchZeitTx(&vor, qwT0-1); !ok {
			t.Errorf("%s im letzten Block vor dem Stichtag: abgewiesen", name)
		}
		if _, ok := quantenWBuchZeitTx(&vor, qwT0); ok {
			t.Errorf("%s nach dem Stichtag, davor gebucht: erlaubt", name)
		}
		q.K = strings.Repeat("ab", 32)
		if tx.QuantenW = &q; quantenSZahlungKFremd(&tx, qwT0) {
			t.Errorf("%s ohne Kennung: abgewiesen", name)
		}
	}
	for name, tx := range map[string]Transaction{"Token fuer Zahlungen": w.zahlungTx(nil), "Ablaufen": ablaufTx(K)} {
		if quantenSZahlungKFremd(&tx, qwT0) {
			t.Errorf("%s: abgewiesen", name)
		}
	}
	// k_zufall gibt es nur dort.
	w.p.neuesK(strings.Repeat("ab", 32))
	bisher := w.ausgebenTx(qwT0, 10_000_000)
	if r := w.regel(bisher, qwT0+1); r != "" {
		t.Fatalf("bisheriger Token: %q", r)
	}
	bisher.QuantenW.KZufall = zahlKZufall
	if r := w.regel(bisher, qwT0+1); r != "quanten_w_form" {
		t.Errorf("bisheriger Token mit k_zufall: %q", r)
	}
}

// MISSBRAUCH: Eine alte Ausgabe kommt nicht zurueck. Sie gilt eine Stunde, und ein
// Block darf sie hoechstens zwei Minuten zurueckdatieren.
func TestQuantenSZahlungK_AusgabeNurKurz(t *testing.T) {
	w := zahlungWelt(t)
	tx := w.zahlungTx(nil)
	spaet := qwT0 + quantenSZahlungAlt
	if r := w.regel(tx, spaet); r != "" {
		t.Errorf("nach einer Stunde: %q", r)
	}
	if r := w.regel(tx, spaet+1); r != "quanten_w_zeit" {
		t.Errorf("nach mehr als einer Stunde: %q", r)
	}
	tx.BuchAt = spaet
	if zeit, ok := quantenWBuchZeitTx(&tx, spaet+quantenSBestellBuchSpiel); !ok || zeit != spaet {
		t.Errorf("zwei Minuten zurueckdatiert: %d, %v", zeit, ok)
	}
	if _, ok := quantenWBuchZeitTx(&tx, spaet+quantenSBestellBuchSpiel+1); ok {
		t.Error("weiter zurueckdatiert: angenommen")
	}
	if err := w.nachspielen(tx, spaet+quantenSBestellBuchSpiel+1); err == nil || !strings.Contains(err.Error(), "passt nicht zu Block") {
		t.Errorf("weiter zurueckdatiert im Block: %v", err)
	}
	if f := auftragsFenster(&tx, spaet); f.bis != spaet+quantenSBestellBuchSpiel {
		t.Errorf("Fenster bis %d", f.bis)
	}
	// Wer einen Block baut, nimmt sie nur bis dorthin auf.
	if err := blockTauglich(&tx, spaet+quantenSBestellBuchSpiel); err != nil {
		t.Errorf("Block an der Grenze: %v", err)
	}
	if blockTauglich(&tx, spaet+quantenSBestellBuchSpiel+1) == nil {
		t.Error("Block dahinter: aufgenommen")
	}
	// Fuer die bisherigen Token bleibt es bei einem Tag und sieben Tagen.
	w.p.neuesK(strings.Repeat("ab", 32))
	tx = w.ausgebenTx(qwT0, 10_000_000)
	if r := w.regel(tx, qwT0+quantenWAlt); r != "" {
		t.Errorf("bisheriger Token nach einem Tag: %q", r)
	}
	tx.BuchAt = qwT0 + 1
	if _, ok := quantenWBuchZeitTx(&tx, qwT0+1+quantenWBuchSpiel); !ok || quantenWBuchSpielTx(&tx) != quantenWBuchSpiel {
		t.Error("bisheriger Token, sieben Tage zurueckdatiert: abgewiesen")
	}
}

// Ein beendeter Token fuer Zahlungen belegt den Platz seines Menschen gut zwei
// Stunden, jeder andere weiter gut acht Tage. Solange dieselbe Ausgabe noch gelten
// koennte, ist K gemerkt.
func TestQuantenSZahlungK_FrueherVergessen(t *testing.T) {
	w := zahlungWelt(t)
	erste := w.zahlungTx(nil)
	if letzter := quantenSZahlungAlt + quantenSBestellBuchSpiel; quantenSZahlungBehalten <= letzter+quantenWVoraus {
		t.Fatalf("behalten %d s, aber noch %d s lang gueltig", quantenSZahlungBehalten, letzter)
	}
	ende := qwT0 + 50
	alt := strings.Repeat("ab", 32)                         // ein bisheriger Token
	davor := quantenSZahlungKVorn + strings.Repeat("0", 56) // Kennung, aber vor dem Stichtag ausgegeben
	w.fwSetzen(func(r *quantenWRegister) {
		r.JeEintrag = true
		r.toteMerken(alt, pfNBert, qwT0, ende, quantenWUrteilEingeloest)
		r.toteMerken(davor, pfNBert, 1, ende, quantenWUrteilEingeloest)
		r.toteMerken(erste.QuantenW.K, pfNBert, qwT0, ende, quantenWUrteilEingeloest)
		for i := range quantenWJeMenschHoechstens - 3 {
			r.toteMerken(quantenSZahlungK(w.praeger, fmt.Sprintf("%064x", i)), pfNBert, qwT0, ende, quantenWUrteilEingeloest)
		}
	})
	zahlungAb(t, 2)
	naechste := func(zeit int64) Transaction {
		zufall := fmt.Sprintf("%064x", 1<<20)
		w.p.neuesK(quantenSZahlungK(w.praeger, zufall))
		return w.zahlungTxUm(zeit, func(q *QuantenWAngaben) { q.KZufall = zufall })
	}
	grenze := ende + quantenSZahlungBehalten
	if r := w.regel(naechste(grenze), grenze); r != "quanten_w_je_mensch" {
		t.Fatalf("%d beendete, noch gemerkt: %q", quantenWJeMenschHoechstens, r)
	}
	if r := w.regel(erste, ende+1); r != "quanten_w_doppelt" {
		t.Errorf("dieselbe Ausgabe noch einmal: %q", r)
	}
	w.annehmen(naechste(grenze+1), grenze+1)
	reg := w.cs.quantenWJetzt()
	var da []string
	for k := range reg.Tote.alle() {
		da = append(da, k)
	}
	slices.Sort(da)
	if !slices.Equal(da, []string{davor, alt}) {
		t.Errorf("noch gemerkt: %v", da)
	}
	if reg.Vergessen != (quantenWVergessen{Zahlung: qwT0}) {
		t.Errorf("vergessene Zeiten: %+v", reg.Vergessen)
	}
	// Die erste Ausgabe ist vergessen, gilt aber zu keiner Zeit mehr, auch nicht in
	// einem Block, der weit zurueckdatiert ist (viele Bloecke zu je zwei Minuten).
	for _, zeit := range []int64{qwT0, qwT0 + 1, qwT0 + 5, grenze + 1, grenze + 1 + quantenSZahlungAlt} {
		if r := w.regel(erste, zeit); r != "quanten_w_zeit" {
			t.Errorf("alte Ausgabe um %d: %q", zeit, r)
		}
	}
	if err := w.nachspielen(func() Transaction { tx := erste; tx.BuchAt = qwT0 + 1; return tx }(), grenze+2); err == nil || !strings.Contains(err.Error(), "passt nicht zu Block") {
		t.Errorf("alte Ausgabe zurueckdatiert: %v", err)
	}
}

// Der Dienst misst nur fuer ein K des Ausgebers und eine Zeit, die die Kette noch
// annimmt, und vergisst eine Messung ohne Ausgabe nach gut zwei Stunden.
func TestQuantenSZahlungKDienst(t *testing.T) {
	a := zahlDienste(t, 140)
	d := a.d[1]
	fremd := strings.Repeat("ab", 32)
	jetzt := a.zeit
	for name, f := range map[string]func(q *QuantenSAbschnittAnfrage){
		"anderes K":                  func(q *QuantenSAbschnittAnfrage) { q.K = fremd },
		"K aus einer anderen Wallet": func(q *QuantenSAbschnittAnfrage) { q.K = quantenSZahlungK(a.w.anna, zahlKZufall) },
		"andere Zufallszahl":         func(q *QuantenSAbschnittAnfrage) { q.KZufall = fremd },
		"ohne Zufallszahl":           func(q *QuantenSAbschnittAnfrage) { q.KZufall = "" },
		"zu alt":                     func(q *QuantenSAbschnittAnfrage) { q.Zeit = jetzt - quantenSZahlungAlt - 1 },
	} {
		if _, err := d.abschnittPraeparieren(a.zahlAuftrag(2, f)); err == nil {
			t.Errorf("%s: angenommen", name)
		}
	}
	q := a.zahlAuftrag(2, func(q *QuantenSAbschnittAnfrage) { q.Zeit = jetzt - quantenSZahlungAlt })
	if _, _, _, err := d.quantenSAbschnittPruefen(&q); err != nil {
		t.Errorf("eine Stunde alt: %v", err)
	}
	a.zahlPraeparieren(t)
	a.qsDienste.zeit = a.zeit + quantenSZahlungBehalten
	if a.takt(); d.eintrag(a.K) == nil {
		t.Error("zu frueh vergessen")
	}
	a.qsDienste.zeit++
	if a.takt(); d.eintrag(a.K) != nil {
		t.Error("eine Messung ohne Ausgabe bleibt liegen")
	}
}

// Ein Dienst war weg, und sein Knoten hat den Block mit der Ausgabe noch nicht: Die
// Anteile bleiben, bis die Kette weit genug ist, nicht bis die Uhr es ist.
func TestQuantenSZahlungKDienst_KnotenLiegtZurueck(t *testing.T) {
	a := zahlDienste(t, 140)
	a.zahlPraeparieren(t)
	d, tag := a.d[1], int64(86400)
	a.qsDienste.zeit += 10 * tag
	for _, rueck := range []int64{10 * tag, 10*tag - quantenSZahlungBehalten} {
		a.rueckstand = rueck
		if a.takt(); d.eintrag(a.K) == nil {
			t.Fatalf("neuester Block %d s hinter der Uhr: Anteile geloescht", rueck)
		}
	}
	// Ohne bekannten Block erst recht; so beginnt jeder Dienst.
	neu, err := neuerQuantenWDienst(a.w.cs, d.key, &quantenWSpeicherAblage{}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if z := neu.blockZeit(); z != 0 {
		t.Fatalf("neuer Dienst: Blockzeit %d", z)
	}
	zeit := d.blockZeit
	d.blockZeit = neu.blockZeit
	if a.takt(); d.eintrag(a.K) == nil {
		t.Fatal("ohne Block: Anteile geloescht")
	}
	d.blockZeit = zeit
	a.rueckstand--
	if a.takt(); d.eintrag(a.K) != nil {
		t.Error("die Kette ist weit genug, die Messung ohne Ausgabe bleibt liegen")
	}
	// Eine Blockzeit vor der Uhr beschleunigt nichts.
	b := zahlDienste(t, 140)
	b.zahlPraeparieren(t)
	b.rueckstand = -10 * tag
	if b.takt(); b.d[1].eintrag(b.K) == nil {
		t.Error("Block aus der Zukunft: Anteile geloescht")
	}
}

// MISSBRAUCH: Wer das K einer fremden Zahlung kennt, belegt es auch bei den
// Validatoren nicht mit einem Auftrag fuer etwas anderes. Sonst wiese der Dienst
// danach den echten ab.
func TestQuantenSZahlungKDienst_FremdesK(t *testing.T) {
	a := zahlDienste(t, 140)
	d, w := a.d[1], a.w
	stellen := []string{a.s.stelle[0], a.s.stelle[1]}
	schluessel := []string{pubHex(w.keys[stellen[0]]), pubHex(w.keys[stellen[1]])}
	fremd := func(K string, art int, zeit int64) error {
		q := a.zahlAuftrag(2, func(q *QuantenSAbschnittAnfrage) {
			q.K, q.ProbeArt, q.KZufall, q.Zeit, q.Stellen, q.StellenSchluessel = K, art, "", zeit, stellen, schluessel
		})
		_, _, _, err := d.quantenSAbschnittPruefen(&q)
		return err
	}
	note := func(K, art string, zeit int64) error {
		q := a.anfrageBestaetigen(2)
		q.K, q.Zeit, q.Art = K, zeit, art
		_, _, err := d.bestaetigen(a.auftrag(q, w.praeger))
		return err
	}
	for _, zeit := range []int64{a.zeit, a.zeit - quantenWAlt + 1} { // auch vor dem Stichtag unterschrieben
		quantenSZahlungAbOverride.Store(a.zeit)
		for _, art := range []int{0, 2} {
			if err := fremd(a.K, art, zeit); err == nil || !strings.Contains(err.Error(), "so beginnt nur K") {
				t.Errorf("Art %d, Zeit %d: %v", art, zeit-a.zeit, err)
			}
			if err := fremd(strings.Repeat("ab", 32), art, zeit); err != nil {
				t.Errorf("Art %d ohne Kennung, Zeit %d: %v", art, zeit-a.zeit, err)
			}
		}
		if err := note(a.K, "", zeit); err == nil || d.eintrag(a.K) != nil {
			t.Errorf("Note, Zeit %d: angenommen (%v)", zeit-a.zeit, err)
		}
	}
	if err := note(strings.Repeat("cd", 32), "", a.zeit); err != nil {
		t.Errorf("Note ohne Kennung: %v", err)
	}
	// Vor dem Stichtag aendert sich nichts.
	quantenSZahlungAbOverride.Store(a.zeit + 1)
	if err := fremd(a.K, 0, a.zeit); err != nil {
		t.Errorf("vor dem Stichtag: %v", err)
	}
	quantenSZahlungAbOverride.Store(a.zeit)
	if _, err := d.abschnittPraeparieren(a.zahlAuftrag(2, nil)); err != nil {
		t.Errorf("der echte Auftrag danach: %v", err)
	}
	// Der Dienst nimmt auch keinen, dessen Zeit die Kette nicht annaehme.
	if _, err := d.abschnittPraeparieren(a.zahlAuftrag(2, func(q *QuantenSAbschnittAnfrage) { q.Zeit = a.zeit - 1 })); err == nil || !strings.Contains(err.Error(), "noch nicht aktiv") {
		t.Errorf("vor dem Stichtag unterschrieben: %v", err)
	}
}
