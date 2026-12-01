package keeper

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

// Mitbestimmung Stufe 1 (mitbestimmung.go, docs/MITBESTIMMUNG_STUFE1.md):
// Gutfall und jeder Angriff aus Abschnitt 4 des Entwurfs.

const mbT int64 = 1_800_000_000

type mbFall struct {
	t   *testing.T
	cs  *ChainState
	key []*ecdsa.PrivateKey
	adr []string
	ctx context.Context
}

func neuerMbFall(t *testing.T, menschen int) *mbFall {
	t.Helper()
	vorher := mitbestimmungAbOverride.Load()
	mitbestimmungAbOverride.Store(1)
	t.Cleanup(func() { mitbestimmungAbOverride.Store(vorher) })
	f := &mbFall{t: t, cs: newTestState(), ctx: context.Background()}
	for i := 0; i < menschen; i++ {
		k, a := neuerSchluessel(t)
		addHuman(f.cs, a, 1000)
		f.key = append(f.key, k)
		f.adr = append(f.adr, a)
	}
	return f
}

func (f *mbFall) frageTx(i int, titel, text, art string, min, max, tage, zeit int64) Transaction {
	sig := personalSign(f.t, f.key[i], frageStellenNachricht(f.adr[i], titel, text, art, min, max, tage, zeit))
	return Transaction{Type: frageStellenTxArt, Wallet: f.adr[i],
		Frage: &FrageAngaben{Titel: titel, Text: text, Art: art, Min: min, Max: max, Tage: tage, Zeit: zeit, Sig: sig}}
}

func (f *mbFall) unterstTx(i int, id string, zeit int64) Transaction {
	return Transaction{Type: frageUnterstuetzenTxArt, Wallet: f.adr[i],
		Frage: &FrageAngaben{ID: id, Zeit: zeit, Sig: personalSign(f.t, f.key[i], frageUnterstuetzenNachricht(id, f.adr[i], zeit))}}
}

func (f *mbFall) stimmeTx(i int, id, wahl string, zeit int64) Transaction {
	return Transaction{Type: stimmeTxArt, Wallet: f.adr[i],
		Frage: &FrageAngaben{ID: id, Wahl: wahl, Zeit: zeit, Sig: personalSign(f.t, f.key[i], stimmeNachricht(id, f.adr[i], wahl, zeit))}}
}

// urteil: Pruefung wie bei Annahme und Nachspielen; ohne Befund angewandt.
// Ohne Bezugszeit gilt die Annahme zur Blockzeit bz (wie beim Leiter).
func (f *mbFall) urteil(tx Transaction, bz int64) string {
	f.t.Helper()
	if tx.DistributionAt == 0 {
		tx.DistributionAt = bz
	}
	reg, b := f.cs.mitbestimmungUrteilLocked(f.ctx, &tx, bz)
	if b.regel != "" {
		return b.regel
	}
	if err := f.cs.mitbestimmungSetzenLocked(f.ctx, reg); err != nil {
		f.t.Fatal(err)
	}
	return ""
}

func (f *mbFall) ok(tx Transaction, bz int64) {
	f.t.Helper()
	if r := f.urteil(tx, bz); r != "" {
		f.t.Fatalf("%s abgelehnt: %s", tx.Type, r)
	}
}

func (f *mbFall) befund(tx Transaction, bz int64, regel string) {
	f.t.Helper()
	vorher := f.cs.mitbestimmungJetzt().kodiert()
	if r := f.urteil(tx, bz); r != regel {
		f.t.Fatalf("%s: Befund %q, erwartet %q", tx.Type, r, regel)
	}
	if f.cs.mitbestimmungJetzt().kodiert() != vorher {
		f.t.Fatal("abgelehnte Transaktion hat das Register veraendert")
	}
}

// laufendeFrage: A stellt, alle anderen unterstuetzen -> laufend.
func (f *mbFall) laufendeFrage(art string, min, max int64) string {
	f.t.Helper()
	f.ok(f.frageTx(0, "Haltegebuehr senken?", "Von 0,5 auf 0,4 Prozent im Monat.", art, min, max, 7, mbT), mbT)
	id := frageID(f.adr[0], "Haltegebuehr senken?", "Von 0,5 auf 0,4 Prozent im Monat.", art, min, max, 7, mbT)
	for i := 1; i < len(f.adr) && f.cs.mitbestimmungJetzt().Fragen[0].Beginn == 0; i++ {
		f.ok(f.unterstTx(i, id, mbT+10), mbT+20)
	}
	return id
}

func TestMitbestimmung_Gutfall(t *testing.T) {
	f := neuerMbFall(t, 3)
	leer := f.cs.StateRoot()
	id := f.laufendeFrage(frageArtJaNein, 0, 0)
	fe := f.cs.mitbestimmungJetzt().Fragen[0]
	if fe.Beginn != mbT+20 || fe.Ende != mbT+20+7*tagSek || len(fe.Unterstuetzer) != 3 {
		t.Fatalf("Frage nicht gestartet: %+v", fe)
	}
	f.ok(f.stimmeTx(0, id, stimmeJa, mbT+100), mbT+100)
	f.ok(f.stimmeTx(1, id, stimmeNein, mbT+100), mbT+100)
	f.ok(f.stimmeTx(2, id, stimmeEnthaltung, mbT+100), mbT+100)
	// Aenderung: es zaehlt die letzte
	f.ok(f.stimmeTx(1, id, stimmeJa, mbT+200), mbT+200)
	e := f.cs.mitbestimmungJetzt().Fragen[0].ergebnis()
	if e.Ja != 2 || e.Nein != 0 || e.Enthaltung != 1 || e.Stimmen != 3 {
		t.Fatalf("Ergebnis falsch: %+v", e)
	}
	if f.cs.StateRoot() == leer {
		t.Fatal("StateRoot muss das Register enthalten")
	}
}

func TestMitbestimmung_LeeresRegisterAendertKeineWurzel(t *testing.T) {
	cs := newTestState()
	addHuman(cs, "0x"+strings.Repeat("a", 40), 1000)
	ohne := cs.StateRoot()
	cs.mitbestimmungReg.Store((&mitbestimmungRegister{}).fertig())
	if cs.StateRoot() != ohne || cs.mitbestimmungWurzel() != "" {
		t.Fatal("leeres Register darf die StateRoot nicht aendern")
	}
}

func TestMitbestimmung_SchlafendVorStichtag(t *testing.T) {
	f := neuerMbFall(t, 1)
	mitbestimmungAbOverride.Store(mbT + 1000)
	f.befund(f.frageTx(0, "Titel", "", frageArtJaNein, 0, 0, 7, mbT), mbT, "mitbestimmung_form")
	if bekannteTxArt(frageStellenTxArt, mbT) || !bekannteTxArt(stimmeTxArt, mbT+1000) {
		t.Fatal("Arten muessen bis zum Stichtag unbekannt sein")
	}
}

func TestMitbestimmung_StrengLehntAbBeobachtungZaehlt(t *testing.T) {
	f := neuerMbFall(t, 2)
	k, fremd := neuerSchluessel(t) // kein Mensch
	tx := Transaction{Type: frageStellenTxArt, Wallet: fremd, DistributionAt: mbT, Frage: &FrageAngaben{Titel: "T", Art: frageArtJaNein, Tage: 7, Zeit: mbT,
		Sig: personalSign(t, k, frageStellenNachricht(fremd, "T", "", frageArtJaNein, 0, 0, 7, mbT))}}
	nachrechnenModus(t, true)
	if err := f.cs.applyMitbestimmungLocked(f.ctx, &tx, mbT); err == nil {
		t.Fatal("streng: Befund muss den Block ablehnen")
	}
	nachrechnenModus(t, false)
	vorher := erhaltungZaehler("mitbestimmung_kein_mensch")
	if err := f.cs.applyMitbestimmungLocked(f.ctx, &tx, mbT); err != nil {
		t.Fatalf("Beobachtungsmodus: zaehlen statt ablehnen, war %v", err)
	}
	if erhaltungZaehler("mitbestimmung_kein_mensch") != vorher+1 || !f.cs.mitbestimmungJetzt().leer() {
		t.Fatal("Befund muss gezaehlt und nie angewandt werden")
	}
}

func TestMitbestimmung_Missbrauch(t *testing.T) {
	f := neuerMbFall(t, 4)
	id := f.laufendeFrage(frageArtJaNein, 0, 0)
	k, fremd := neuerSchluessel(t)

	// Nicht-Mensch stimmt
	f.befund(Transaction{Type: stimmeTxArt, Wallet: fremd, Frage: &FrageAngaben{ID: id, Wahl: stimmeJa, Zeit: mbT + 50,
		Sig: personalSign(t, k, stimmeNachricht(id, fremd, stimmeJa, mbT+50))}}, mbT+50, "mitbestimmung_kein_mensch")
	// fremde Unterschrift (Mensch 1 unterschreibt fuer Mensch 2)
	tx := f.stimmeTx(2, id, stimmeJa, mbT+50)
	tx.Frage.Sig = personalSign(t, f.key[1], stimmeNachricht(id, f.adr[2], stimmeJa, mbT+50))
	f.befund(tx, mbT+50, "mitbestimmung_unterschrift")
	// Unterschrift fuer eine andere Wahl
	tx = f.stimmeTx(2, id, stimmeJa, mbT+50)
	tx.Frage.Wahl = stimmeNein
	f.befund(tx, mbT+50, "mitbestimmung_unterschrift")
	// Unterschrift fuer eine andere Frage
	anderes := strings.Repeat("0", 32)
	tx = f.stimmeTx(2, anderes, stimmeJa, mbT+50)
	tx.Frage.ID = id
	f.befund(tx, mbT+50, "mitbestimmung_unterschrift")
	// unbekannte Frage
	f.befund(f.stimmeTx(2, anderes, stimmeJa, mbT+50), mbT+50, "mitbestimmung_unbekannt")
	// unzulaessige Wahl
	f.befund(f.stimmeTx(2, id, "vielleicht", mbT+50), mbT+50, "mitbestimmung_form")
	// fremde Felder
	tx = f.stimmeTx(2, id, stimmeJa, mbT+50)
	tx.To = f.adr[0]
	f.befund(tx, mbT+50, "mitbestimmung_form")
	// zu alt / zu weit voraus
	f.befund(f.stimmeTx(2, id, stimmeJa, mbT-4000), mbT+50, "mitbestimmung_zeit")
	f.befund(f.stimmeTx(2, id, stimmeJa, mbT+1000), mbT+50, "mitbestimmung_zeit")
	// Wiederholung und aeltere Stimme ersetzen keine neuere
	f.ok(f.stimmeTx(2, id, stimmeJa, mbT+60), mbT+60)
	f.befund(f.stimmeTx(2, id, stimmeJa, mbT+60), mbT+70, "mitbestimmung_alt")
	f.befund(f.stimmeTx(2, id, stimmeNein, mbT+55), mbT+70, "mitbestimmung_alt")
	// hoechstens stimmAenderungenMax Aenderungen
	for n := 1; n <= stimmAenderungenMax; n++ {
		f.ok(f.stimmeTx(2, id, []string{stimmeJa, stimmeNein}[n%2], mbT+60+int64(n)), mbT+60+int64(n))
	}
	f.befund(f.stimmeTx(2, id, stimmeEnthaltung, mbT+100), mbT+100, "mitbestimmung_grenze")
	// Unterstuetzen einer laufenden Frage / doppelt
	f.befund(f.unterstTx(3, id, mbT+50), mbT+50, "mitbestimmung_status")
	// nach dem Ende keine Stimme mehr
	ende := f.cs.mitbestimmungJetzt().Fragen[0].Ende
	f.befund(f.stimmeTx(3, id, stimmeJa, ende), ende, "mitbestimmung_status")
}

func TestMitbestimmung_StimmeVorBeginnUndDoppelteUnterstuetzung(t *testing.T) {
	f := neuerMbFall(t, 20) // Schwelle 10
	f.ok(f.frageTx(0, "Frage", "Text", frageArtJaNein, 0, 0, 7, mbT), mbT)
	id := frageID(f.adr[0], "Frage", "Text", frageArtJaNein, 0, 0, 7, mbT)
	f.befund(f.stimmeTx(1, id, stimmeJa, mbT+5), mbT+5, "mitbestimmung_status")
	f.ok(f.unterstTx(1, id, mbT+5), mbT+5)
	f.befund(f.unterstTx(1, id, mbT+6), mbT+6, "mitbestimmung_doppelt")
	f.befund(f.unterstTx(0, id, mbT+6), mbT+6, "mitbestimmung_doppelt") // die Stellerin zaehlt schon
	if schwelle(20) != 10 || schwelle(3) != 3 || schwelle(1000) != 20 || schwelle(0) != 1 {
		t.Fatal("Schwelle falsch")
	}
}

func TestMitbestimmung_FrageForm(t *testing.T) {
	f := neuerMbFall(t, 2)
	for _, fall := range []struct {
		titel, text, art string
		min, max, tage   int64
	}{
		{"", "Text", frageArtJaNein, 0, 0, 7},                   // ohne Titel
		{"Zwei\nZeilen", "", frageArtJaNein, 0, 0, 7},           // nicht normalisiert
		{" Titel", "", frageArtJaNein, 0, 0, 7},                 // nicht normalisiert
		{strings.Repeat("x", 121), "", frageArtJaNein, 0, 0, 7}, // zu lang
		{"T", "", frageArtJaNein, 0, 0, 6},                      // zu kurz
		{"T", "", frageArtJaNein, 0, 0, 31},                     // zu lang
		{"T", "", frageArtJaNein, 1, 5, 7},                      // Spanne bei Ja/Nein
		{"T", "", frageArtZahl, 5, 5, 7},                        // leere Spanne
		{"T", "", frageArtZahl, -1, 5, 7},                       // negativ
		{"T", "", frageArtZahl, 0, frageZahlMax + 1, 7},         // zu gross
		{"T", "", "auswahl", 0, 0, 7},                           // unbekannte Art
	} {
		f.befund(f.frageTx(0, fall.titel, fall.text, fall.art, fall.min, fall.max, fall.tage, mbT), mbT, "mitbestimmung_form")
	}
}

func TestMitbestimmung_ZahlUndMedian(t *testing.T) {
	f := neuerMbFall(t, 5)
	id := f.laufendeFrage(frageArtZahl, 0, 100)
	for i, w := range []string{"40", "45", "50", "100", stimmeEnthaltung} {
		f.ok(f.stimmeTx(i, id, w, mbT+100), mbT+100)
	}
	for _, w := range []string{"101", "-1", "007", "4.5", "1e2", ""} {
		f.befund(f.stimmeTx(0, id, w, mbT+200), mbT+200, "mitbestimmung_form")
	}
	e := f.cs.mitbestimmungJetzt().Fragen[0].ergebnis()
	// Ausreisser 100 verschiebt den Median nicht
	if e.Median == nil || *e.Median != 45 || e.Enthaltung != 1 {
		t.Fatalf("Median falsch: %+v", e)
	}
}

func TestMitbestimmung_Grenzen(t *testing.T) {
	f := neuerMbFall(t, 30)
	// eine offene Frage je Mensch
	f.ok(f.frageTx(0, "Eins", "", frageArtJaNein, 0, 0, 7, mbT), mbT)
	f.befund(f.frageTx(0, "Zwei", "", frageArtJaNein, 0, 0, 7, mbT+1), mbT+1, "mitbestimmung_grenze")
	// hoechstens fragenHoechstens offene Fragen im Netz
	for i := 1; i < fragenHoechstens; i++ {
		f.ok(f.frageTx(i, "Frage "+strconv.Itoa(i), "", frageArtJaNein, 0, 0, 7, mbT), mbT)
	}
	f.befund(f.frageTx(fragenHoechstens, "Zu viel", "", frageArtJaNein, 0, 0, 7, mbT), mbT, "mitbestimmung_voll")
	// nach dem Verfall (30 Tage ohne genug Unterstuetzung) wieder frei
	spaeter := mbT + frageVorschlagTage*tagSek
	f.ok(f.frageTx(0, "Zwei", "", frageArtJaNein, 0, 0, 7, spaeter), spaeter)
	if n := len(f.cs.mitbestimmungJetzt().Fragen); n != 1 {
		t.Fatalf("verfallene Fragen muessen weg sein, %d uebrig", n)
	}
	// hoechstens fragenJeMenschJahr in 365 Tagen
	noch := spaeter + frageVorschlagTage*tagSek
	f.ok(f.frageTx(0, "Drei", "", frageArtJaNein, 0, 0, 7, noch), noch)
	noch += frageVorschlagTage * tagSek
	f.befund(f.frageTx(0, "Vier", "", frageArtJaNein, 0, 0, 7, noch), noch, "mitbestimmung_grenze")
	// Unterstuetzungen je Mensch
	g := neuerMbFall(t, 40)
	for i := 0; i < unterstuetzungenJeMensch+1; i++ {
		g.ok(g.frageTx(i+1, "F"+strconv.Itoa(i), "", frageArtJaNein, 0, 0, 7, mbT), mbT)
	}
	reg := g.cs.mitbestimmungJetzt()
	for i := 0; i < unterstuetzungenJeMensch; i++ {
		g.ok(g.unterstTx(0, reg.Fragen[i].ID, mbT+1), mbT+1)
	}
	g.befund(g.unterstTx(0, reg.Fragen[unterstuetzungenJeMensch].ID, mbT+1), mbT+1, "mitbestimmung_grenze")
}

func TestMitbestimmung_RegisterKanonisch(t *testing.T) {
	f := neuerMbFall(t, 3)
	id := f.laufendeFrage(frageArtJaNein, 0, 0)
	f.ok(f.stimmeTx(1, id, stimmeJa, mbT+100), mbT+100)
	roh := f.cs.mitbestimmungJetzt().kodiert()
	r, err := mitbestimmungRegisterLesen(roh)
	if err != nil || r.hash != f.cs.mitbestimmungJetzt().hash {
		t.Fatalf("Register nicht wieder lesbar: %v", err)
	}
	for _, kaputt := range []string{
		" " + roh,
		strings.Replace(roh, `"w":"ja"`, `"w":"vielleicht"`, 1),
		strings.Replace(roh, `"fragen":[`, `"neu":1,"fragen":[`, 1),
		strings.Replace(roh, id, strings.ToUpper(id), 1),
	} {
		if _, err := mitbestimmungRegisterLesen(kaputt); err == nil {
			t.Fatalf("manipuliertes Register angenommen: %s", kaputt[:60])
		}
		if pruefeSnapshotKonfig(mitbestimmungKonfigSchluessel, kaputt) == nil {
			t.Fatal("Snapshot mit manipuliertem Register angenommen")
		}
	}
}

func TestMitbestimmung_Rueckroll(t *testing.T) {
	f := neuerMbFall(t, 3)
	id := f.laufendeFrage(frageArtJaNein, 0, 0)
	vorher := f.cs.mitbestimmungJetzt().kodiert()
	snap := f.cs.snapshotForRollback(nil, false)
	f.ok(f.stimmeTx(0, id, stimmeJa, mbT+100), mbT+100)
	if f.cs.mitbestimmungJetzt().kodiert() == vorher {
		t.Fatal("Stimme nicht gespeichert")
	}
	if err := f.cs.restoreFromRollback(snap); err != nil {
		t.Fatal(err)
	}
	if f.cs.mitbestimmungJetzt().kodiert() != vorher {
		t.Fatal("Rueckroll muss das Register zuruecksetzen")
	}
}

func TestMitbestimmung_BlockTauglich(t *testing.T) {
	f := neuerMbFall(t, 1)
	tx := f.frageTx(0, "T", "", frageArtJaNein, 0, 0, 7, mbT)
	tx.DistributionAt = mbT
	if err := blockTauglich(&tx, mbT+10); err != nil {
		t.Fatalf("passender Block abgelehnt: %v", err)
	}
	if blockTauglich(&tx, mbT+mitbestimmungAlt+1) == nil || blockTauglich(&tx, mbT-mitbestimmungVoraus-1) == nil {
		t.Fatal("Block ausserhalb des Zeitfensters angenommen")
	}
	mitbestimmungAbOverride.Store(mbT + 100)
	if blockTauglich(&tx, mbT+10) == nil {
		t.Fatal("Block vor dem Stichtag angenommen")
	}
}

// ------------------------------------------------------------ Sicherheitspruefung 01.12.2026

// mbZwei: Leiter und Nachspieler mit denselben Menschen (dieselben Schluessel).
func mbZwei(t *testing.T, menschen int) (leiter *mbFall, nach *ChainState) {
	t.Helper()
	leiter = neuerMbFall(t, menschen)
	nach = newTestState()
	for _, a := range leiter.adr {
		addHuman(nach, a, 1000)
	}
	return leiter, nach
}

// Befund 1 der Sicherheitspruefung: der Leiter nimmt mit seiner Uhr an, die
// anderen spielen spaeter mit der Blockzeit nach. Beide muessen zum selben
// Register (und damit zur selben StateRoot-Zeile) kommen -- auch, wenn der
// Block erst nach dem Ende der Abstimmung oder nach dem Verfall entsteht.
func TestMitbestimmung_AnnahmeGleichNachspielen(t *testing.T) {
	nachrechnenModus(t, true)
	l, nach := mbZwei(t, 4)
	ctx := context.Background()
	schritt := func(tx Transaction, annahme, block int64) {
		t.Helper()
		tx.DistributionAt = annahme
		l.ok(tx, annahme)
		nach.mu.Lock()
		err := nach.applyMitbestimmungLocked(ctx, &tx, block)
		nach.mu.Unlock()
		if err != nil {
			t.Fatalf("%s: Nachspielen zur Blockzeit %d (Annahme %d) abgelehnt: %v", tx.Type, block, annahme, err)
		}
		if l.cs.mitbestimmungJetzt().kodiert() != nach.mitbestimmungJetzt().kodiert() || l.cs.mitbestimmungWurzel() != nach.mitbestimmungWurzel() {
			t.Fatalf("%s: Register von Leiter und Nachspieler weichen ab\nLeiter: %s\nNach:   %s", tx.Type,
				l.cs.mitbestimmungJetzt().kodiert(), nach.mitbestimmungJetzt().kodiert())
		}
	}
	// Block jeweils 40 s nach der Annahme (Normalfall: Blocktakt, Warteschlange).
	const spaeter = 40
	titel, text := "Haltegebuehr senken?", "Von 0,5 auf 0,4 Prozent."
	schritt(l.frageTx(0, titel, text, frageArtJaNein, 0, 0, 7, mbT), mbT, mbT+spaeter)
	id := frageID(l.adr[0], titel, text, frageArtJaNein, 0, 0, 7, mbT)
	if g := nach.mitbestimmungJetzt().Fragen[0].Gestellt; g != mbT {
		t.Fatalf("gestellt muss die Annahmezeit sein, nicht die Blockzeit: %d", g)
	}
	for i := 1; i < len(l.adr) && l.cs.mitbestimmungJetzt().Fragen[0].Beginn == 0; i++ {
		schritt(l.unterstTx(i, id, mbT+10), mbT+20, mbT+20+spaeter)
	}
	fe := nach.mitbestimmungJetzt().Fragen[0]
	if fe.Beginn != mbT+20 {
		t.Fatalf("Beginn muss die Annahmezeit sein: %+v", fe)
	}
	schritt(l.stimmeTx(1, id, stimmeJa, mbT+100), mbT+100, mbT+100+spaeter)
	// Stimme in der letzten Sekunde, Block erst nach dem Ende: gilt bei beiden.
	ende := fe.Ende
	schritt(l.stimmeTx(2, id, stimmeNein, ende-1), ende-1, ende+spaeter)
	// Neue Frage kurz vor dem Verfall einer zweiten, Block danach.
	schritt(l.frageTx(1, "Zweite", "", frageArtJaNein, 0, 0, 7, mbT+200), mbT+200, mbT+200+spaeter)
	id2 := frageID(l.adr[1], "Zweite", "", frageArtJaNein, 0, 0, 7, mbT+200)
	knapp := mbT + 200 + frageVorschlagTage*tagSek - 1
	schritt(l.unterstTx(3, id2, knapp), knapp, knapp+spaeter)
	if len(nach.mitbestimmungJetzt().Fragen) != 2 {
		t.Fatal("die zweite Frage muss bei beiden noch stehen")
	}
	// Nach dem Ende abgelehnt -- bei beiden gleich, unabhaengig von der Blockzeit.
	spaet := l.stimmeTx(3, id, stimmeJa, ende)
	spaet.DistributionAt = ende
	if r := l.urteil(spaet, ende); r != "mitbestimmung_status" {
		t.Fatalf("Stimme nach dem Ende: %q", r)
	}
}

// Die Annahme ueber den Endpunkt setzt die Bezugszeit; der Nachspieler kommt
// mit dem Auftrag aus dem Ausgang zum selben Register, auch Sekunden spaeter.
func TestMitbestimmung_EndpunktSetztBezugszeit(t *testing.T) {
	l, nach := mbZwei(t, 2)
	l.cs.annehmendAusdruecklich.Store(true)
	var ausgang []Transaction
	l.cs.ausgangOhneDB = func(tx Transaction) { ausgang = append(ausgang, tx) }
	a := &APIServer{state: l.cs}
	jetzt := nowUnix()
	titel := "Mehr Knoten?"
	sig := personalSign(t, l.key[0], frageStellenNachricht(l.adr[0], titel, "", frageArtJaNein, 0, 0, 7, jetzt))
	roh, _ := json.Marshal(map[string]interface{}{"wallet": l.adr[0], "titel": titel, "text": "", "art": frageArtJaNein, "tage": 7, "zeit": jetzt, "sig": sig})
	r := httptest.NewRequest(http.MethodPost, "/api/mitbestimmung/frage", bytes.NewReader(roh))
	r.RemoteAddr = "198.51.100.7:1"
	w := httptest.NewRecorder()
	a.handleFrageStellen(w, r)
	if w.Code != http.StatusOK || len(ausgang) != 1 {
		t.Fatalf("Annahme: %d %s, Ausgang %d", w.Code, w.Body.String(), len(ausgang))
	}
	tx := ausgang[0]
	if tx.DistributionAt < jetzt || tx.DistributionAt > nowUnix() {
		t.Fatalf("Bezugszeit nicht die Annahmezeit: %d", tx.DistributionAt)
	}
	block := tx.DistributionAt + 7
	if err := blockTauglich(&tx, block); err != nil {
		t.Fatalf("Block 7 s spaeter: %v", err)
	}
	nachrechnenModus(t, true)
	nach.mu.Lock()
	err := nach.applyMitbestimmungLocked(context.Background(), &tx, block)
	nach.mu.Unlock()
	if err != nil || nach.mitbestimmungJetzt().kodiert() != l.cs.mitbestimmungJetzt().kodiert() {
		t.Fatalf("Nachspielen weicht ab: %v", err)
	}
}

// Missbrauch der Bezugszeit: fehlt sie, liegt sie weit vor oder nach dem
// Block (ein Erzeuger datiert zurueck) oder ist die Unterschrift alt gegen
// sie, wird der Auftrag abgelehnt -- im Urteil und in blockTauglich.
func TestMitbestimmung_BezugszeitMissbrauch(t *testing.T) {
	f := neuerMbFall(t, 1)
	mk := func(bezug, zeit int64) Transaction {
		tx := f.frageTx(0, "T", "", frageArtJaNein, 0, 0, 7, zeit)
		tx.DistributionAt = bezug
		return tx
	}
	for _, fall := range []struct {
		name               string
		bezug, zeit, block int64
	}{
		{"ohne Bezugszeit", 0, mbT, mbT},
		{"Bezugszeit ueber eine Stunde vor dem Block", mbT, mbT, mbT + mitbestimmungAlt + 1},
		{"Bezugszeit ueber 5 min nach dem Block", mbT + mitbestimmungVoraus + 1, mbT, mbT},
		{"Unterschrift ueber eine Stunde vor der Bezugszeit", mbT + mitbestimmungAlt + 1, mbT, mbT + mitbestimmungAlt + 1},
		{"Unterschrift ueber 5 min nach der Bezugszeit", mbT, mbT + mitbestimmungVoraus + 1, mbT},
	} {
		tx := mk(fall.bezug, fall.zeit)
		reg, b := f.cs.mitbestimmungUrteilLocked(f.ctx, &tx, fall.block)
		if b.regel != "mitbestimmung_zeit" || reg != nil {
			t.Fatalf("%s: Befund %q", fall.name, b.regel)
		}
		if blockTauglich(&tx, fall.block) == nil {
			t.Fatalf("%s: blockTauglich nimmt an", fall.name)
		}
	}
	// Bezugszeit vor dem Stichtag, Block danach: abgelehnt.
	mitbestimmungAbOverride.Store(mbT + 10)
	tx := mk(mbT, mbT)
	if _, b := f.cs.mitbestimmungUrteilLocked(f.ctx, &tx, mbT+20); b.regel != "mitbestimmung_form" {
		t.Fatalf("Bezugszeit vor dem Stichtag: %q", b.regel)
	}
}

// mbBeendet: ein Register mit n beendeten (noch aufbewahrten) Fragen.
func mbBeendet(n int, von string, t int64) *mitbestimmungRegister {
	r := &mitbestimmungRegister{}
	for i := 0; i < n; i++ {
		id := fmt.Sprintf("%032x", i+1)
		r.Fragen = append(r.Fragen, frageEintrag{ID: id, Von: von, Titel: "T" + strconv.Itoa(i), Art: frageArtJaNein, Tage: 7,
			Gestellt: t, Unterstuetzer: []string{von}, Beginn: t, Ende: t + 7*tagSek})
	}
	return r.fertig()
}

// Befund 2: die Lesegrenze war kleiner als das Erreichbare (20 x 59 = 1.180
// Fragen) -- ein voller, gueltiger Zustand haette den Knoten beim Start
// angehalten. Jetzt wird dieselbe Grenze beim Einfuegen erzwungen.
func TestMitbestimmung_RegistergrenzeBeimEinfuegen(t *testing.T) {
	if fragenRegisterHoechstens < fragenHoechstens*59 {
		t.Fatalf("Grenze %d kleiner als das Erreichbare %d", fragenRegisterHoechstens, fragenHoechstens*59)
	}
	f := neuerMbFall(t, 2)
	voll := mbBeendet(fragenRegisterHoechstens, f.adr[1], mbT-8*tagSek)
	if _, err := mitbestimmungRegisterLesen(voll.kodiert()); err != nil {
		t.Fatalf("volles Register muss lesbar bleiben: %v", err)
	}
	if _, err := mitbestimmungRegisterLesen(mbBeendet(fragenRegisterHoechstens+1, f.adr[1], mbT-8*tagSek).kodiert()); err == nil {
		t.Fatal("Register ueber der Grenze angenommen")
	}
	if err := f.cs.mitbestimmungSetzenLocked(f.ctx, voll); err != nil {
		t.Fatal(err)
	}
	f.befund(f.frageTx(0, "Neu", "", frageArtJaNein, 0, 0, 7, mbT), mbT, "mitbestimmung_voll")
}

// Die Liste kommt seitenweise (hoechstens 100), riesige Seitenzahlen fuehren
// nicht zu einem Ueberlauf.
func TestMitbestimmung_ListeSeitenweise(t *testing.T) {
	f := neuerMbFall(t, 1)
	jetzt := nowUnix()
	if err := f.cs.mitbestimmungSetzenLocked(f.ctx, mbBeendet(150, f.adr[0], jetzt-8*tagSek)); err != nil {
		t.Fatal(err)
	}
	a := &APIServer{state: f.cs}
	ip := 0
	hole := func(q string) map[string]interface{} {
		t.Helper()
		ip++
		r := httptest.NewRequest(http.MethodGet, "/api/mitbestimmung"+q, nil)
		r.RemoteAddr = "203.0.113." + strconv.Itoa(ip) + ":1"
		w := httptest.NewRecorder()
		a.handleMitbestimmungStand(w, r)
		var m map[string]interface{}
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &m) != nil {
			t.Fatalf("%s: %d %s", q, w.Code, w.Body.String())
		}
		return m
	}
	anzahl := func(m map[string]interface{}, feld string) int {
		if l, ok := m[feld].([]interface{}); ok {
			return len(l)
		}
		if f, ok := m["frage"].(map[string]interface{}); ok {
			l, _ := f[feld].([]interface{})
			return len(l)
		}
		return -1
	}
	if m := hole(""); anzahl(m, "fragen") != mitbestimmungSeiteMax || m["gesamt"].(float64) != 150 {
		t.Fatalf("erste Seite: %d", anzahl(m, "fragen"))
	}
	if n := anzahl(hole("?seite=1"), "fragen"); n != 50 {
		t.Fatalf("zweite Seite: %d", n)
	}
	// 92233720368547759 x 100 laeuft in int64 ueber (negativ): ohne Klemme
	// stuerzte der Abruf beim Schneiden ab.
	for _, q := range []string{"?seite=92233720368547759", "?seite=-5", "?id=" + fmt.Sprintf("%032x", 1) + "&seite=92233720368547759"} {
		if m := hole(q); anzahl(m, "fragen") > 0 || anzahl(m, "stimmen") > 0 {
			t.Fatalf("%s: Seite hinter dem Ende muss leer sein", q)
		}
	}
}
