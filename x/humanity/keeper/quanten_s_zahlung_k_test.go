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
		if !quantenSZahlungKFremd(&tx) {
			t.Errorf("%s mit Kennung: erlaubt", name)
		}
		if r := w.regel(tx, qwT0+1); r != "quanten_w_form" {
			t.Errorf("%s mit Kennung: %q", name, r)
		}
		// Vor dem Stichtag unterschrieben gilt die bisherige Regel, und die Kette
		// behaelt das K dann so lange wie bisher.
		vor, q := tx, *tx.QuantenW
		vor.DistributionAt, vor.QuantenW = qwT0-1, &q
		if quantenSZahlungKFremd(&vor) || quantenWBehaltenFuer(K, qwT0-1) != quantenWToteBehalten {
			t.Errorf("%s vor dem Stichtag: abgewiesen oder zu kurz behalten", name)
		}
		q.K = strings.Repeat("ab", 32)
		if tx.QuantenW = &q; quantenSZahlungKFremd(&tx) {
			t.Errorf("%s ohne Kennung: abgewiesen", name)
		}
	}
	for name, tx := range map[string]Transaction{"Token fuer Zahlungen": w.zahlungTx(nil), "Ablaufen": ablaufTx(K)} {
		if quantenSZahlungKFremd(&tx) {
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
