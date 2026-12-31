package keeper

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

// Laufzeit der Noten und Token (quanten_w_laufzeit.go) gegen die echten Regeln,
// mit annehmendem und nachspielendem Knoten im Gleichschritt.

func ablaufTx(K string) Transaction {
	return Transaction{Type: quantenWAblaufTxArt, QuantenW: &QuantenWAngaben{K: K}}
}

// ablaufWelt: ab dem Stichtag; der Ausgeber w.praeger hat den Nullifier pfNBert.
func ablaufWelt(t *testing.T) *qsWelt {
	t.Helper()
	wurzelJeEintragAb(t, 1)
	w := neueIPfandWelt(t, true)
	w.nullifier(pfNBert, w.praeger)
	return w
}

// Eine Note und ein Token laufen genau quantenWLaufzeit nach der Ausgabe ab. Der
// Wert geht an die Wallet, die der Mensch hinter dem Ausgeber jetzt hat; der Platz
// wird frei, und der Eintrag bleibt als abgelaufen gemerkt.
func TestQuantenWLaufzeit_NoteUndToken(t *testing.T) {
	w := ablaufWelt(t)
	ende := qwT0 + quantenWLaufzeit
	w.annehmen(w.menschNote(1), qwT0+1)
	note := w.p.K
	w.annehmen(w.menschToken(1), qwT0+1)
	token := w.p.K
	if ab := w.ansicht()["laeuft_ab"]; ab != ende {
		t.Errorf("Ansicht des Tokens nennt %v, erwartet %d", ab, ende)
	}
	alt := w.praeger
	neu := w.alsPraeger(true) // umgezogen
	w.nullifier(pfNBert, neu)
	altVorher, neuVorher, topf := w.stand(w.cs, alt), w.stand(w.cs, neu), w.stand(w.cs, quantenWTopfAddr)

	for i, K := range []string{note, token} {
		w.p.K = K
		if r := w.regel(ablaufTx(K), ende); r != "quanten_w_frist" {
			t.Errorf("%d: am letzten Tag: %q", i, r)
		}
		tx := w.annehmen(ablaufTx(K), ende+1)
		if g := tx.QuantenW; g.WertAn != neu || g.Urteil != quantenWUrteilAbgelaufen || g.Wert != 2_000_000 || g.PfandAn != "" {
			t.Errorf("%d: gerechnet %+v", i, g)
		}
		if r := w.regel(ablaufTx(K), ende+2); r != "quanten_w_unbekannt" {
			t.Errorf("%d: zweimal abgelaufen: %q", i, r)
		}
		if tot, _ := w.cs.quantenWJetzt().Tote.lies(K); tot != (quantenWTot{Zeit: qwT0, Ende: ende + 1, Urteil: quantenWUrteilAbgelaufen, Mensch: pfNBert}) {
			t.Errorf("%d: gemerkt %+v", i, tot)
		}
		if v := w.ansicht(); v["tot"] != true || v["urteil"] != quantenWUrteilAbgelaufen || v["ende"] != ende+1 {
			t.Errorf("%d: Ansicht %v", i, v)
		}
	}
	reg := w.cs.quantenWJetzt()
	if reg.Noten.zahl() != 0 || reg.Token.zahl() != 0 {
		t.Error("der Platz ist nicht frei")
	}
	if w.stand(w.cs, alt) != altVorher || w.stand(w.cs, neu) != neuVorher+topf || w.stand(w.cs, quantenWTopfAddr) != 0 || w.summe(w.cs) != w.summe(w.nach) {
		t.Error("das Geld ging nicht ganz an die neue Wallet")
	}
	if r, err := quantenWRegisterLesen(reg.kodiert()); err != nil || r.kodiert() != reg.kodiert() {
		t.Errorf("Register nicht wieder lesbar: %v", err)
	}
	if s := w.cs.quantenWStand(context.Background(), time.Unix(ende+30, 0)); s == nil || s.Abgelaufen != 2 || s.Tot != 0 || s.UrteilOffen != 0 {
		t.Errorf("oeffentlicher Stand: %+v", s)
	}
}

// Nach dem Ende beginnt nichts Neues mehr; am letzten Tag geht es noch.
func TestQuantenWLaufzeit_DanachBeginntNichts(t *testing.T) {
	w := ablaufWelt(t)
	ende := qwT0 + quantenWLaufzeit
	pruefe := func(was string, tx Transaction) {
		t.Helper()
		if r := w.regel(tx, ende+1); r != "quanten_w_abgelaufen" {
			t.Errorf("%s nach dem Ende: %q", was, r)
		}
		if r := w.regel(tx, ende); r != "" {
			t.Errorf("%s am letzten Tag: %q", was, r)
		}
	}
	w.annehmen(w.ausgebenTx(qwT0, 10_000_000), qwT0+1)
	pruefe("Bindung", w.bindenTx(w.anna))
	w.annehmen(w.bindenTx(w.anna), qwT0+2)
	pruefe("Wahl", w.waehlenTx(w.anna, "1"))
	w.annehmen(w.waehlenTx(w.anna, "1"), qwT0+3)
	pruefe("Anmeldung", w.anmeldenTx(w.stelle[0], 0, w.probe[0], w.vorlage(0, w.keys[w.anna])))
	w.p = qwPraegen(200, 3, 5, 77)
	w.annehmen(w.praegenTx(qwT0, 10_000_000), qwT0+4)
	pruefe("Anfrage", w.anfrageTx(w.anna, 0, 16, "", ende))
}

// Eine Einloesung, die vorher begonnen hat, geht vor: Solange ihre Frist laeuft,
// laeuft der Token nicht ab, und die Stelle bekommt ihr Geld.
func TestQuantenWLaufzeit_OffeneAnmeldungGehtVor(t *testing.T) {
	for _, fall := range []struct {
		name      string
		offenlegt bool
	}{{"offengelegt", true}, {"Frist vorbei", false}} {
		t.Run(fall.name, func(t *testing.T) {
			w := ablaufWelt(t)
			ende := qwT0 + quantenWLaufzeit
			w.bereit(qwT0)
			w.annehmen(w.anmeldenTx(w.stelle[0], 0, w.probe[0], w.vorlage(0, w.keys[w.anna])), ende)
			for _, z := range []int64{ende + 1, ende + quantenWFristOffen} {
				if r := w.regel(ablaufTx(w.p.K), z); r != "quanten_w_gebunden" {
					t.Fatalf("um %d: %q", z, r)
				}
			}
			stelle, praeger := w.stand(w.cs, w.stelle[0]), w.stand(w.cs, w.praeger)
			if fall.offenlegt {
				if g := w.offenlegenAlle(0, ende+quantenWFristOffen); g.Urteil != "echt" || g.WertAn != w.stelle[0] {
					t.Fatalf("Einloesen nach dem Ende: %+v", g)
				}
				if w.stand(w.cs, w.stelle[0]) != stelle+10_000_000 {
					t.Error("die Stelle bekam ihr Geld nicht")
				}
				return
			}
			w.annehmen(ablaufTx(w.p.K), ende+quantenWFristOffen+1)
			if w.stand(w.cs, w.praeger) != praeger+10_000_000 || w.stand(w.cs, w.stelle[0]) != stelle {
				t.Error("der Wert ging nicht an den Ausgeber")
			}
			// Das Pfand der Inhaberin wird frei wie nach jedem Ende.
			p := w.cs.quantenWJetzt().IPfand.hole(w.p.K)
			if p.Ende != ende+quantenWFristOffen+1 {
				t.Fatalf("Pfand der Inhaberin: %+v", p)
			}
			if tx := w.annehmen(ipZurueckTx(w.p.K), p.Ende+quantenSNachweisFrist+1); tx.QuantenW.PfandAn != w.anna {
				t.Errorf("Pfand an %s", tx.QuantenW.PfandAn)
			}
		})
	}
}

// Eine offene Anfrage an eine Note: Fehlt nur die Antwort, bucht erst die Frist
// das Pfand. Liefern die Validatoren den Zufall nicht, hielte sie die Note sonst
// fuer immer fest: Nach dem Nachlauf laeuft die Note ab, und wer angefragt hat,
// bekommt sein Pfand zurueck.
func TestQuantenWLaufzeit_OffeneAnfrage(t *testing.T) {
	w := ablaufWelt(t)
	ende := qwT0 + quantenWLaufzeit
	w.p = qwPraegen(200, 3, 5, 78)
	w.annehmen(w.praegenTx(qwT0, 10_000_000), qwT0+1)
	anna, praeger, topf := w.stand(w.cs, w.anna), w.stand(w.cs, w.praeger), w.stand(w.cs, quantenWPfandAddr)
	w.annehmen(w.anfrageTx(w.anna, 0, 16, "", ende), ende)
	pfand := w.anfrage(w.cs).Pfand
	if pfand <= 0 {
		t.Fatal("kein Pfand")
	}
	if r := w.regel(ablaufTx(w.p.K), ende+quantenWAblaufNachlauf); r != "quanten_w_gebunden" {
		t.Errorf("im Nachlauf: %q", r)
	}
	if s := w.cs.quantenWJetzt().abgelaufene(ende + quantenWAblaufNachlauf); len(s) != 0 {
		t.Errorf("im Nachlauf reichte der Dienst %v ein", s)
	}
	mitZufall := w.cs.quantenWJetzt().Noten.hole(w.p.K).tiefeKopie()
	mitZufall.note.Anfrage.Basen, mitZufall.note.Anfrage.Gezogen = []int{0}, ende+quantenWAblaufNachlauf
	reg := &quantenWRegister{}
	reg.Noten.setze(w.p.K, mitZufall)
	if e, _ := reg.lebend(w.p.K, ende+10*quantenWAblaufNachlauf); !e.laeuft || e.pfand != 0 {
		t.Errorf("Zufall da, Antwort offen: %+v", e)
	}
	if s := reg.abgelaufene(ende + quantenWAblaufNachlauf + quantenWFristAntwort); len(s) != 0 {
		t.Errorf("vor der Frist reichte der Dienst %v ein", s)
	}
	if s := reg.abgelaufene(ende + quantenWAblaufNachlauf + quantenWFristAntwort + 1); len(s) != 1 || s[0].art != quantenWFristTxArt || s[0].q.K != w.p.K {
		t.Errorf("nach der Frist reichte der Dienst %v ein", s)
	}
	tx := w.annehmen(ablaufTx(w.p.K), ende+quantenWAblaufNachlauf+1)
	if g := tx.QuantenW; g.Pfand != pfand || g.PfandAn != w.anna || g.WertAn != w.praeger {
		t.Errorf("gerechnet %+v", g)
	}
	if w.stand(w.cs, w.anna) != anna || w.stand(w.cs, w.praeger) != praeger+10_000_000 || w.stand(w.cs, quantenWPfandAddr) != topf {
		t.Error("Pfand oder Wert falsch gebucht")
	}
}

// Was vor dem Stichtag ausgegeben wurde, kennt keinen Menschen und laeuft nie ab,
// auch nicht nach dem Umstellen. Vorher ist die Art unbekannt.
func TestQuantenWLaufzeit_Stichtag(t *testing.T) {
	w := neueQsWelt(t, 64, 24)
	ab := qwT0 + 30
	wurzelJeEintragAb(t, ab)
	w.annehmen(w.menschNote(1), qwT0+1)
	alt := w.p.K
	w.annehmen(w.menschToken(1), ab)
	neu := w.p.K
	if bekannteTxArt(quantenWAblaufTxArt, ab-1) || !bekannteTxArt(quantenWAblaufTxArt, ab) {
		t.Error("die Art gilt nicht ab dem Stichtag")
	}
	spaet := qwT0 + 100*quantenWLaufzeit
	if r := w.regel(ablaufTx(alt), spaet); r != "quanten_w_ohne_ablauf" {
		t.Errorf("Note von vorher: %q", r)
	}
	if s := w.cs.quantenWJetzt().abgelaufene(spaet); len(s) != 1 || s[0].q.K != neu {
		t.Errorf("der Dienst reichte %v ein", s)
	}
	w.p.K = alt
	if v := w.ansicht(); v["laeuft_ab"] != nil {
		t.Errorf("Ansicht der Note von vorher: %v", v["laeuft_ab"])
	}
	if r := w.regel(w.anfrageTx(w.anna, 0, 16, "", spaet), spaet); r == "quanten_w_abgelaufen" {
		t.Error("die Note von vorher nimmt keine Anfrage mehr an")
	}
}

// MISSBRAUCH: Der Erzeuger datiert eine Ausgabe nach dem Stichtag um Tage zurueck.
// Sie haette keinen Menschen und liefe nie ab; 16 solche Noten sperrten das Praegen
// fuer immer. Jeder Nachspielende weist den Block ab, und der Erzeuger nimmt sie
// nur in einen Block vor dem Stichtag.
func TestQuantenWLaufzeit_NieUeberDenStichtagZurueckdatiert(t *testing.T) {
	for _, art := range []string{"Note", "Token"} {
		t.Run(art, func(t *testing.T) {
			w := neueQsWelt(t, 64, 24)
			ab := qwT0 + 1000
			wurzelJeEintragAb(t, ab)
			tx := w.menschNote(1)
			if art == "Token" {
				tx = w.menschToken(1)
			}
			u := w.bescheid(w.cs, tx, ab-10)
			if u.regel != "" {
				t.Fatal(u.regel)
			}
			q := *tx.QuantenW
			q.Anteile = u.felder.Anteile
			tx.QuantenW, tx.BuchAt = &q, ab-10
			for _, block := range []int64{ab, ab + 10, ab + 6*86400} {
				if err := w.nachspielen(tx, block); err == nil || !strings.Contains(err.Error(), "gebucht um") {
					t.Errorf("Block %d s nach dem Stichtag: %v", block-ab, err)
				}
			}
			if f := auftragsFenster(&tx, ab+10); f.bis != ab-1 {
				t.Errorf("Fenster bis %d, erwartet %d", f.bis, ab-1)
			}
			if err := w.nachspielen(tx, ab-5); err != nil {
				t.Errorf("Block vor dem Stichtag: %v", err)
			}
		})
	}
}

// MISSBRAUCH: Den Empfaenger und den Wert rechnet jeder Knoten selbst; ein Block,
// der etwas anderes nennt, ist falsch. Zusaetzliche Felder werden abgewiesen.
func TestQuantenWLaufzeit_Missbrauch(t *testing.T) {
	w := ablaufWelt(t)
	spaet := qwT0 + quantenWLaufzeit + 1
	w.annehmen(w.menschToken(1), qwT0+1)
	K := w.p.K
	echt := QuantenWAngaben{K: K, Wert: 2_000_000, WertAn: w.praeger, Urteil: quantenWUrteilAbgelaufen}
	for name, f := range map[string]func(tx *Transaction){
		"anderer Empfaenger": func(tx *Transaction) { tx.QuantenW.WertAn = w.bert },
		"mehr Wert":          func(tx *Transaction) { tx.QuantenW.Wert++ },
		"ans Grundeinkommen": func(tx *Transaction) { tx.QuantenW.WertAn, tx.QuantenW.Urteil = "", quantenWUrteilTot },
		"Pfand dazu":         func(tx *Transaction) { tx.QuantenW.Pfand, tx.QuantenW.PfandAn = 1, w.bert },
		"mit Wallet":         func(tx *Transaction) { tx.Wallet = w.bert },
		"mit Index":          func(tx *Transaction) { tx.QuantenW.Index = 1 },
		"mit Zeit":           func(tx *Transaction) { tx.DistributionAt = spaet },
		"mit Bits":           func(tx *Transaction) { tx.QuantenW.Bits = "1" },
		"zu frueh gebucht":   func(tx *Transaction) { tx.BuchAt = spaet - 1 },
		"in der Zukunft":     func(tx *Transaction) { tx.BuchAt = spaet + 100 },
		"anderes K":          func(tx *Transaction) { tx.QuantenW.K = strings.Repeat("a", 64) },
		"kaputtes K":         func(tx *Transaction) { tx.QuantenW.K = "a" },
	} {
		q := echt
		tx := Transaction{Type: quantenWAblaufTxArt, BuchAt: spaet, QuantenW: &q}
		f(&tx)
		if err := w.nachspielen(tx, spaet+7); err == nil {
			t.Errorf("%s: im Block angenommen", name)
		}
	}
	if w.nach.quantenWJetzt().Token.hole(K) == nil {
		t.Fatal("ein falscher Block hat den Token beendet")
	}
	if err := w.nachspielen(Transaction{Type: quantenWAblaufTxArt, BuchAt: spaet, QuantenW: &echt}, spaet+7); err != nil {
		t.Errorf("der richtige Block wird abgewiesen: %v", err)
	}
}

// Hat der Mensch gerade keine Wallet, bleibt der Eintrag stehen, bis er wieder
// eine hat. Ein Ausgeber ohne Nullifier bekommt den Wert auf sein Konto.
func TestQuantenWLaufzeit_Empfaenger(t *testing.T) {
	w := ablaufWelt(t)
	spaet := qwT0 + quantenWLaufzeit + 1
	w.annehmen(w.menschToken(1), qwT0+1)
	K := w.p.K
	w.nullifier(pfNBert, "")
	if r := w.regel(ablaufTx(K), spaet); r != "quanten_w_empfaenger" {
		t.Errorf("ohne Wallet: %q", r)
	}
	w.nullifier(pfNBert, w.bert)
	if tx := w.annehmen(ablaufTx(K), spaet); tx.QuantenW.WertAn != w.bert {
		t.Errorf("Wert an %s", tx.QuantenW.WertAn)
	}
	ohne := w.alsPraeger(true)
	w.annehmen(w.menschToken(2), qwT0+1)
	if tx := w.annehmen(ablaufTx(w.p.K), spaet); tx.QuantenW.WertAn != ohne {
		t.Errorf("ohne Nullifier: Wert an %s", tx.QuantenW.WertAn)
	}
}

// Ueber die echte Annahme und den Endpunkt: Die neue Wallet nach einem Umzug und
// das Konto der offenen Anfrage sind vorher gesperrt, und der zweite Knoten spielt
// den Block nach.
func TestQuantenWLaufzeit_Annahme(t *testing.T) {
	w := ablaufWelt(t)
	quantenWAbOverride.Store(1)
	quantenSPfaenderAbOverride.Store(1)
	w.annehmen(w.menschToken(1), qwT0+1)
	token := w.p.K
	w.p = qwPraegen(200, 3, 5, 79)
	w.annehmen(w.praegenTx(qwT0, 10_000_000), qwT0+1)
	note := w.p.K
	w.annehmen(w.anfrageTx(w.anna, 0, 16, "", qwT0+2), qwT0+2)
	// Beide in die Vergangenheit: quantenWAnnehmen rechnet mit der echten Zeit.
	vorher := nowUnix() - quantenWLaufzeit - quantenWAblaufNachlauf - 10
	w.fwSetzen(func(r *quantenWRegister) {
		e := r.Token.hole(token).tiefeKopie()
		e.Zeit = vorher
		r.Token.setze(token, e)
		n := r.Noten.hole(note).tiefeKopie()
		n.Zeit = vorher
		r.Noten.setze(note, n)
	})
	w.nullifier(pfNBert, w.alsPraeger(true))
	if k := w.cs.quantenWVorabKonten(&Transaction{Type: quantenWAblaufTxArt, QuantenW: &QuantenWAngaben{K: note}}); !slices.Contains(k, w.praeger) || !slices.Contains(k, w.anna) {
		t.Errorf("vorher gesperrt: %v", k)
	}
	fertig, err := w.cs.quantenWAnnehmen(ablaufTx(token))
	if err != nil || fertig.QuantenW.WertAn != w.praeger {
		t.Fatalf("Annahme: %v %+v", err, fertig.QuantenW)
	}
	if k := quantenWKonten(&fertig); !slices.Contains(k, w.praeger) {
		t.Errorf("beim Nachspielen gesichert: %v", k)
	}
	if err := w.nachspielen(fertig, fertig.BuchAt+3); err != nil {
		t.Fatalf("Nachspielen: %v", err)
	}
	fertig, err = w.cs.quantenWAnnehmen(ablaufTx(note))
	if err != nil || fertig.QuantenW.PfandAn != w.anna {
		t.Fatalf("Annahme mit offener Anfrage: %v %+v", err, fertig.QuantenW)
	}
	if err := w.nachspielen(fertig, fertig.BuchAt+3); err != nil {
		t.Fatalf("Nachspielen mit offener Anfrage: %v", err)
	}
	rec := httptest.NewRecorder()
	a := &APIServer{state: w.cs}
	a.handleQuantenW(quantenWAblaufTxArt)(rec, httptest.NewRequest(http.MethodPost, "/api/quanten-w/ablauf", strings.NewReader(`{"quanten_w":{"k":"`+token+`"}}`)))
	if rec.Code == http.StatusOK || !strings.Contains(rec.Body.String(), "quanten_w_unbekannt") {
		t.Errorf("Endpunkt: %d %s", rec.Code, rec.Body.String())
	}
}

// Das Register nimmt "abgelaufen" nur mit Mensch und Ende an, und nur im Format
// ab dem Stichtag.
func TestQuantenWLaufzeit_RegisterLesen(t *testing.T) {
	w := ablaufWelt(t)
	w.annehmen(w.menschToken(1), qwT0+1)
	w.annehmen(ablaufTx(w.p.K), qwT0+quantenWLaufzeit+1)
	gut := w.cs.quantenWJetzt().kodiert()
	if !strings.Contains(gut, `"urteil":"abgelaufen"`) {
		t.Fatalf("Register: %s", gut)
	}
	for name, aendern := range map[string][2]string{
		"ohne Mensch":      {`,"mensch":"` + pfNBert + `"`, ""},
		"fremdes Urteil":   {`"abgelaufen"`, `"verfallen"`},
		"ohne Endzeit":     {`"ende":1907776001,`, ""},
		"Ende im Endlosen": {`"ende":1907776001`, `"ende":9223372036854775807`},
	} {
		if !strings.Contains(gut, aendern[0]) {
			t.Fatalf("%s: %q steht nicht im Register %s", name, aendern[0], gut)
		}
		if _, err := quantenWRegisterLesen(strings.Replace(gut, aendern[0], aendern[1], 1)); err == nil {
			t.Errorf("%s: angenommen", name)
		}
	}
	if _, err := quantenSUrteilLesen(map[string]interface{}{"tot": true, "urteil": quantenWUrteilAbgelaufen}, 0, false); err == nil || !strings.Contains(err.Error(), "abgelaufen") {
		t.Errorf("Werkzeug: %v", err)
	}
	if ab := quantenWLaeuftAb("x", math.MaxInt64-1); ab != math.MaxInt64 {
		t.Errorf("Ueberlauf der Laufzeit: %d", ab)
	}
}

// Der Dienst loest das Ablaufen von allein aus, auch ohne den Eintrag in seinem
// Tresor: einen Schritt je Takt, die aeltesten zuerst. Ein Eintrag, dessen
// Ausgeber keine Wallet hat, haelt die anderen nicht auf und kommt spaeter wieder
// dran. Ist das Sendefenster mehr als halb voll, wartet das Ablaufen.
func TestQuantenWLaufzeit_Dienst(t *testing.T) {
	wurzelJeEintragAb(t, 1)
	q := neueQwDienste(t, 64)
	w := &qsWelt{qwWelt: q.w}
	w.vorbereiten(24)
	var ks []string
	ausgeben := func(i int, zeit int64) {
		w.p = qwPraegen(64, 3, 5, int64(9700+i))
		w.annehmen(w.ausgebenTx(zeit, 2_000_000), zeit+1)
		ks = append(ks, w.p.K)
	}
	w.nullifier(pfNBert, w.praeger)
	ausgeben(0, qwT0) // haengt: gleich ohne Wallet
	w.nullifier(pfNBert, "")
	w.nullifier(pfNAnna, w.praeger)
	ausgeben(1, qwT0+10)
	ausgeben(2, qwT0+20)
	ausgeben(3, qwT0+86400) // laeuft noch
	d := q.d[0]
	var gesendet []string
	echt := d.einreichen
	d.einreichen = func(art string, a QuantenWAngaben) error {
		gesendet = append(gesendet, art+"|"+a.K)
		return echt(art, a)
	}
	takt := func(soll ...string) {
		t.Helper()
		gesendet = nil
		d.takt(context.Background())
		for i := range soll {
			soll[i] = quantenWAblaufTxArt + "|" + soll[i]
		}
		if !slices.Equal(gesendet, soll) {
			t.Fatalf("eingereicht %v, erwartet %v", gesendet, soll)
		}
	}
	q.zeit = qwT0 + quantenWLaufzeit
	takt() // am letzten Tag nichts
	q.zeit += 100
	d.jeFenster, d.gebucht = 4, slices.Repeat([]time.Time{time.Now()}, 2)
	takt() // halb voll
	d.gebucht = d.gebucht[:1]
	takt(ks[0]) // abgewiesen: keine Wallet
	d.jeFenster, d.gebucht = 0, nil
	takt(ks[1])
	takt(ks[2])
	takt()
	if n := w.cs.quantenWJetzt().Token.zahl(); n != 2 {
		t.Fatalf("%d Token leben, erwartet 2", n)
	}
	w.nullifier(pfNBert, w.bert)
	takt() // derselbe Schritt erst spaeter wieder
	q.zeit += quantenWAblaufNochmal
	takt(ks[0])
	if tot, _ := w.cs.quantenWJetzt().Tote.lies(ks[0]); tot.Urteil != quantenWUrteilAbgelaufen {
		t.Errorf("der haengende Eintrag: %+v", tot)
	}
	q.zeit += quantenWAblaufNochmal
	takt()
	if len(d.ablaufVersucht) != 0 {
		t.Errorf("gemerkt bleibt %v", d.ablaufVersucht)
	}
}

// Viele Eintraege, deren Ausgeber keine Wallet hat, halten einen spaeteren nicht
// auf: Zuerst kommt, was noch nie versucht wurde. Gemerkt wird nur, was noch im
// Register steht.
func TestQuantenWLaufzeit_DienstVieleHaengende(t *testing.T) {
	reg := &quantenWRegister{}
	K := func(i int) string { return fmt.Sprintf("%064x", i) }
	const haengend = 800
	for i := 0; i <= haengend; i++ {
		reg.Token.setze(K(i), &quantenWSEintrag{Anteile: 1, Zeit: int64(1000 + i), Mensch: pfNBert, token: &quantenSToken{}})
	}
	versuche := map[string]int{}
	d := &quantenWDienst{stumm: map[string]int{}, einreichen: func(_ string, q QuantenWAngaben) error {
		versuche[q.K]++
		return errors.New("quanten_w_empfaenger")
	}}
	jetzt := 1000 + haengend + quantenWLaufzeit + 1
	for range haengend + 1 {
		d.ablaufEinreichen(context.Background(), reg, jetzt)
		jetzt += 5
	}
	if len(versuche) != haengend+1 || versuche[K(haengend)] != 1 {
		t.Fatalf("%d von %d Eintraegen versucht, der spaeteste %d-mal", len(versuche), haengend+1, versuche[K(haengend)])
	}
	for i := 1; i <= haengend; i++ {
		reg.Token.loesche(K(i))
	}
	d.ablaufEinreichen(context.Background(), reg, jetzt)
	if len(d.ablaufVersucht) != 1 || versuche[K(0)] != 2 {
		t.Errorf("gemerkt %d, der letzte Eintrag %d-mal versucht", len(d.ablaufVersucht), versuche[K(0)])
	}
}

// Ein Fenster fuer eine Einreichung laesst das Ablaufen zu, wenn es leer ist.
func TestQuantenWLaufzeit_HalbFrei(t *testing.T) {
	for _, f := range []struct {
		fenster, gebucht int
		frei             bool
	}{{0, 9, true}, {1, 0, true}, {1, 1, false}, {20, 9, true}, {20, 10, false}} {
		d := &quantenWDienst{jeFenster: f.fenster, gebucht: make([]time.Time, f.gebucht)}
		for i := range d.gebucht {
			d.gebucht[i] = time.Now()
		}
		if d.halbFrei() != f.frei {
			t.Errorf("%d von %d gebucht: frei %v", f.gebucht, f.fenster, !f.frei)
		}
	}
}

// Jede Art des Quantengelds ist an den zwei Stellen eingetragen, die sonst still
// fehlen: den Konten, die ein Block vor dem Buchen festhaelt, und der API.
func TestQuantenW_JedeArtEingetragen(t *testing.T) {
	mux := newRoutingTestServer().buildMux()
	zahl := 0
	for _, art := range ersetzbareKonstanten {
		if !istQuantenWTxArt(art) {
			continue
		}
		zahl++
		tx := Transaction{Type: art, QuantenW: &QuantenWAngaben{K: strings.Repeat("a", 64), WertAn: "0x" + strings.Repeat("b", 40), PfandAn: "0x" + strings.Repeat("c", 40)}}
		konten, _ := blockTouchedAddresses(&Block{Transactions: []Transaction{tx}})
		for _, a := range []string{quantenWTopfAddr, quantenWPfandAddr, tx.QuantenW.WertAn, tx.QuantenW.PfandAn} {
			if !slices.Contains(konten, a) {
				t.Errorf("%s: %s wird vor dem Block nicht festgehalten", art, a)
			}
		}
		pfad := "/api/quanten-w/" + strings.TrimPrefix(art, "quanten_w_")
		if _, muster := mux.Handler(httptest.NewRequest(http.MethodPost, pfad, nil)); muster != pfad {
			t.Errorf("%s: %s fuehrt zu %q", art, pfad, muster)
		}
	}
	if zahl < 25 {
		t.Fatalf("nur %d Arten geprueft", zahl)
	}
}

// Die Werkzeuge nennen, was aus dem Wert wurde, an der echten Ansicht des Knotens:
// Zu einem beendeten Token nennt sie weder Art noch Inhaber noch Stellen.
func TestQuantenSBeendet(t *testing.T) {
	defer qsv2Vorbereiten(t)()
	wurzelJeEintragAb(t, 1) // "abgelaufen" gibt es nur in diesem Format
	w := neueQsrWelt(t)
	p := w.ausgeben(t)
	neu := *w.dat
	w.annehmen(t, p)
	vl := QuantenSVorlage{K: p.K, X: w.dat.X}
	ctx, cs := context.Background(), w.q.w.cs
	mensch := w.q.w.cs.quantenWJetzt().Token.hole(p.K).Mensch
	for urteil, teil := range map[string]string{
		quantenWUrteilEingeloest: "schon eingeloest", quantenWUrteilAbgelaufen: "an den Ausgeber zurueck",
		quantenWUrteilTot: "an das Grundeinkommen", quantenWUrteilZurueck: "kam zu spaet", "": "ist beendet",
	} {
		reg := cs.quantenWJetzt().kopie()
		reg.Token.loesche(p.K)
		tot := quantenWTot{Zeit: qwT0, Mensch: mensch}
		if urteil != "" {
			tot.Ende, tot.Urteil = qwT0+1, urteil
		}
		reg.Tote.setze(p.K, tot)
		cs.mu.Lock()
		err := cs.quantenWSetzenLocked(ctx, reg)
		cs.mu.Unlock()
		if err != nil {
			t.Fatal(err)
		}
		frisch := neu
		annehmen := quantenSInhaberinAnnehmen(ctx, w.netz, &frisch, w.q.w.val, p, io.Discard)
		_, einloesen := quantenSInhaberinEinloesen(ctx, w.netz, time.Minute, w.dat, func() error { return nil }, 0, nil, io.Discard)
		_, stelle := quantenSAnnahmeLauf(ctx, w.stelle(0), vl, w.q.w.val, w.netz, io.Discard)
		for name, err := range map[string]error{"Inhaberin nimmt an": annehmen, "Inhaberin loest ein": einloesen, "Annahmestelle": stelle} {
			if err == nil || !strings.Contains(err.Error(), teil) {
				t.Errorf("%s, Urteil %q: %v", name, urteil, err)
			}
		}
	}
}
