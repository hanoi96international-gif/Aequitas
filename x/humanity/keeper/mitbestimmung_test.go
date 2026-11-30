package keeper

import (
	"context"
	"crypto/ecdsa"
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
func (f *mbFall) urteil(tx Transaction, bz int64) string {
	f.t.Helper()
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
	tx := Transaction{Type: frageStellenTxArt, Wallet: fremd, Frage: &FrageAngaben{Titel: "T", Art: frageArtJaNein, Tage: 7, Zeit: mbT,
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
