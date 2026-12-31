package keeper

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
)

// grenzenMuster: ein laufender Token, ein Nachweis und das Pfand dazu, ohne
// Menschen (wie von vor dem Stichtag).
func grenzenMuster(t *testing.T) (*quantenWSEintrag, *quantenSNachweis, quantenSIPfand) {
	t.Helper()
	v, _ := neueFwWelt(t, true)
	reg := v.cs.quantenWJetzt()
	n := *reg.Nachweis.hole(v.p.K)
	n.Token.Mensch = ""
	leb, err := quantenWSTokenLesen(n.Token)
	if err != nil {
		t.Fatal(err)
	}
	return leb, &n, reg.IPfand.hole(v.p.K)
}

func grenzenK(i int) string { return fmt.Sprintf("%02x%062x", i%256, i+1) }

// grenzenFuellen: zahl Plaetze, je zur Haelfte Token und Nachweise.
func grenzenFuellen(r *quantenWRegister, ab, zahl int, leb *quantenWSEintrag, n *quantenSNachweis, pfand quantenSIPfand) {
	r.JeEintrag = quantenWJeEintragAktiv(qwT0)
	for i := ab; i < ab+zahl; i++ {
		k := grenzenK(i)
		if i%2 == 0 {
			r.Token.setze(k, leb)
			continue
		}
		x := *n
		x.Token.K = k
		r.Nachweis.setze(k, &x)
		r.IPfand.setze(k, pfand)
	}
}

// grenzenSetzen: dasselbe auf beiden Knoten, mit der Deckung im Topf.
func (w *qsWelt) grenzenSetzen(ab, zahl int, leb *quantenWSEintrag, n *quantenSNachweis, pfand quantenSIPfand) {
	w.t.Helper()
	w.fwSetzen(func(r *quantenWRegister) { grenzenFuellen(r, ab, zahl, leb, n, pfand) })
	w.fwGuthaben(quantenWTopfAddr, w.cs.quantenWJetzt().summeAnteile())
}

// grenzenGross: beides mit mehr Stellen, als ein neuer Token haben darf.
func grenzenGross(leb *quantenWSEintrag, n *quantenSNachweis) (*quantenWSEintrag, *quantenSNachweis) {
	e, x := leb.tiefeKopie(), *n
	e.token.N = quantenSStellenHoechstens + 1
	e.token.D = quantenWBitsPacken(make([]int, e.token.N))
	x.Token.N, x.Token.D = e.token.N, e.token.D.hex()
	return e, &x
}

// Kleine Plaetze: Token und Nachweise zusammen, und eine offene Bestellung haelt
// ihren frei. Der letzte Platz geht an den, der bestellt hat.
func TestQuantenWGrenzen_KleinVoll(t *testing.T) {
	wurzelJeEintragAb(t, 1)
	leb, n, pfand := grenzenMuster(t)
	w := neueBWelt(t)
	w.grenzenSetzen(0, quantenWPlaetzeKlein-1, leb, n, pfand)
	besteller, bestellt, val, valKeys := w.praeger, w.p, w.val, w.valKeys
	gelost := w.bestelltUndGelost()

	w.alsPraeger(true)
	for name, tx := range map[string]Transaction{
		"Token":      w.menschToken(1),
		"Bestellung": w.bestellenTx(w.praeger, w.keys[w.praeger], w.p.K, 5, w.p.t, w.z),
	} {
		if r := w.regel(tx, w.z+900); r != "quanten_w_voll" {
			t.Errorf("%s ohne Platz: %q", name, r)
		}
	}
	if r := w.regel(w.menschNote(2), w.z+900); r != "" {
		t.Errorf("eine Note braucht keinen Platz der Token: %q", r)
	}
	reg := w.cs.quantenWJetzt()
	if r := reg.platzFrei(quantenWPlatzKlein, w.p.K, w.z+quantenSBestellFrist).regel; r != "" {
		t.Errorf("verfallene Bestellung haelt den Platz: %q", r)
	}

	w.praeger, w.p = besteller, bestellt
	w.annehmen(w.ausgabeMit(gelost, w.z+900), w.z+900)
	if klein, gross := w.cs.quantenWJetzt().belegt(); klein != quantenWPlaetzeKlein || gross != 0 {
		t.Fatalf("%d kleine und %d grosse Plaetze belegt", klein, gross)
	}
	w.val, w.valKeys = val, valKeys
	if r := w.regel(w.menschToken(3), w.z+900); r != "quanten_w_voll" {
		t.Errorf("volles Register: %q", r)
	}
}

// tokenMax nennt genau dann mehr als die lebenden Token, wenn die Kette noch einen
// kleinen Token ohne Bestellung annimmt. Falsch waere teuer: Die App reichte ein,
// die Kette wiese ab, und die Ausgabe haenge ueber eine Woche.
func TestQuantenWGrenzen_TokenMax(t *testing.T) {
	leb, n, pfand := grenzenMuster(t)
	gross, _ := grenzenGross(leb, n)
	const zeit = qwT0 + 30*86400
	offen, verfallen := &quantenSBestellung{Zeit: zeit}, &quantenSBestellung{Zeit: zeit - quantenSBestellFrist - 1}
	tote := func(r *quantenWRegister, zahl int, ende int64) {
		for i := 0; i < zahl; i++ {
			r.Tote.setze(grenzenK(i+50000), quantenWTot{Zeit: ende, Ende: ende})
		}
	}
	best := func(r *quantenWRegister, zahl int, b *quantenSBestellung) {
		for i := 0; i < zahl; i++ {
			r.Best[grenzenK(i+60000)] = b
		}
	}
	for _, f := range []struct {
		was     string
		fuellen func(r *quantenWRegister)
		frei    int
	}{
		{"leer", func(r *quantenWRegister) {}, 2048},
		{"zur Haelfte Nachweise, voll", func(r *quantenWRegister) { grenzenFuellen(r, 0, 2048, leb, n, pfand) }, 0},
		{"zur Haelfte Nachweise, einer frei", func(r *quantenWRegister) { grenzenFuellen(r, 0, 2047, leb, n, pfand) }, 1},
		{"der letzte ist bestellt", func(r *quantenWRegister) { grenzenFuellen(r, 0, 2047, leb, n, pfand); best(r, 1, offen) }, 0},
		{"die Bestellung ist verfallen", func(r *quantenWRegister) { grenzenFuellen(r, 0, 2047, leb, n, pfand); best(r, 1, verfallen) }, 1},
		{"mehr bestellt als frei", func(r *quantenWRegister) { grenzenFuellen(r, 0, 2047, leb, n, pfand); best(r, 3, offen) }, 0},
		{"grosse belegen keinen kleinen Platz", func(r *quantenWRegister) {
			for i := range 5 {
				r.Token.setze(grenzenK(i), gross)
			}
		}, 2048},
		{"das Fenster der beendeten ist voll", func(r *quantenWRegister) { tote(r, quantenWToteJeEintrag, zeit) }, 0},
		{"einer weniger", func(r *quantenWRegister) { tote(r, quantenWToteJeEintrag-1, zeit) }, 2048},
		{"voll, aber abgelaufen", func(r *quantenWRegister) { tote(r, quantenWToteJeEintrag, qwT0) }, 2048},
	} {
		t.Run(f.was, func(t *testing.T) {
			wurzelJeEintragAb(t, 1)
			r := neuesQuantenWRegister()
			r.JeEintrag = true
			f.fuellen(r)
			vorher := r.Tote.zahl()
			if max := r.tokenMax(zeit); max != r.Token.zahl()+f.frei {
				t.Fatalf("token_max %d bei %d Token, erwartet %d frei", max, r.Token.zahl(), f.frei)
			}
			if r.Tote.zahl() != vorher {
				t.Fatal("die Auskunft raeumt im Register auf")
			}
			neu := r.kopie()
			quantenWToteAufraeumen(neu, zeit)
			if geht := neu.fensterFrei("neu", zeit).regel == "" && neu.platzFrei(quantenWPlatzKlein, "neu", zeit).regel == ""; geht != (f.frei > 0) {
				t.Fatalf("die Kette nimmt an: %v", geht)
			}
		})
	}
}

// Grosse Plaetze: Token ueber eine Leitung, Token mit vielen Stellen von vor dem
// Stichtag und ihre Nachweise. Eine Vormerkung haelt ihren frei.
func TestQuantenWGrenzen_GrossVoll(t *testing.T) {
	wurzelJeEintragAb(t, 1)
	leb, n, pfand := grenzenMuster(t)
	leb, n = grenzenGross(leb, n)
	w := neueS3Welt(t)
	w.grenzenSetzen(0, quantenWPlaetzeGross-1, leb, n, pfand)
	K := strings.Repeat("7e", 32)
	w.annehmen(w.vormerkenTx(w.praeger, w.keys[w.praeger], K, w.anna, s3N, s3Deckung, w.z), w.z)
	erste := w.praeger
	w.alsPraeger(true)
	if r := w.regel(w.vormerkenTx(w.praeger, w.keys[w.praeger], strings.Repeat("7f", 32), w.anna, s3N, s3Deckung, w.z), w.z); r != "quanten_w_voll" {
		t.Errorf("zweite Vormerkung ohne Platz: %q", r)
	}
	if r := w.regel(w.menschToken(1), w.z); r != "" {
		t.Errorf("ein kleiner Token braucht keinen grossen Platz: %q", r)
	}
	reg := w.cs.quantenWJetzt()
	for name, f := range map[string]struct {
		K    string
		zeit int64
		soll string
	}{
		"das vorgemerkte K":      {K, w.z, ""},
		"ein anderes K":          {w.p.K, w.z, "quanten_w_voll"},
		"nach der Vormerkfrist":  {w.p.K, w.z + quantenS3Frist + 1, ""},
		"am Ende der Vormerkung": {w.p.K, w.z + quantenS3Frist, "quanten_w_voll"},
	} {
		if r := reg.platzFrei(quantenWPlatzGross, f.K, f.zeit).regel; r != f.soll {
			t.Errorf("%s: %q, erwartet %q (Vormerkung von %s)", name, r, f.soll, kurzAdresse(erste))
		}
	}
}

// Die Ausgabe ueber eine Leitung braucht einen grossen Platz, auch wenn kleine
// frei sind.
func TestQuantenWGrenzen_AusgabeUeberLeitung(t *testing.T) {
	wurzelJeEintragAb(t, 1)
	leb, n, pfand := grenzenMuster(t)
	leb, n = grenzenGross(leb, n)
	w := neueS3AWelt(t)
	zeit := w.z + 10 + quantenS3ZiehAbstand + 10
	w.grenzenSetzen(0, quantenWPlaetzeGross, leb, n, pfand)
	if r := w.regel(w.ausgebenS3Tx(zeit, w.praeger, nil), zeit); r != "quanten_w_voll" {
		t.Errorf("kein grosser Platz: %q", r)
	}
	w.fwSetzen(func(r *quantenWRegister) { r.Token.loesche(grenzenK(0)) })
	w.annehmen(w.ausgebenS3Tx(zeit, w.praeger, nil), zeit)
	if klein, gross := w.cs.quantenWJetzt().belegt(); klein != 0 || gross != quantenWPlaetzeGross {
		t.Errorf("%d kleine und %d grosse Plaetze belegt", klein, gross)
	}
	if _, gross := w.cs.quantenWJetzt().zahlVon(w.praeger); gross != 1 {
		t.Errorf("%d grosse des Menschen", gross)
	}
}

// Vor dem Stichtag bleibt es bei 16 lebenden Token und 1.024 toten Eintraegen;
// Nachweise belegen keinen Platz.
func TestQuantenWGrenzen_VorDemStichtag(t *testing.T) {
	leb, n, pfand := grenzenMuster(t)
	w := neueQsWelt(t, 64, 24)
	wurzelJeEintragAb(t, qwT0+100)
	w.grenzenSetzen(0, 2*quantenWTokenHoechstens-2, leb, n, pfand) // die Haelfte sind Token
	w.fwSetzen(func(r *quantenWRegister) {
		for i := range quantenWToteHoechstens - 1 {
			r.Tote.setze(grenzenK(100+i), quantenWTot{Zeit: qwT0})
		}
	})
	if r := w.regel(w.menschToken(1), qwT0+1); r != "" {
		t.Fatalf("der letzte Platz: %q", r)
	}
	if r := w.regel(w.menschNote(1), qwT0+1); r != "" {
		t.Fatalf("der letzte Platz, Note: %q", r)
	}
	w.fwSetzen(func(r *quantenWRegister) { r.Tote.setze(grenzenK(99), quantenWTot{Zeit: qwT0}) })
	for name, tx := range map[string]Transaction{"Note": w.menschNote(1), "Token": w.menschToken(1)} {
		if r := w.regel(tx, qwT0+1); r != "quanten_w_voll" {
			t.Errorf("1.024 tote Eintraege, %s: %q", name, r)
		}
		if r := w.regel(tx, qwT0+100); r != "" {
			t.Errorf("ab dem Stichtag, %s: %q", name, r)
		}
	}
	w.fwSetzen(func(r *quantenWRegister) { r.Tote.loesche(grenzenK(99)); r.Token.setze(grenzenK(98), leb) })
	if r := w.regel(w.menschToken(1), qwT0+1); r != "quanten_w_voll" {
		t.Errorf("16 lebende Token: %q", r)
	}
	if r := w.regel(w.menschToken(1), qwT0+100); r != "" {
		t.Errorf("16 lebende Token ab dem Stichtag: %q", r)
	}
}

// Zu viele beendete Eintraege im Fenster halten die Ausgabe an, bis sie
// vergessen sind.
func TestQuantenWGrenzen_Tote(t *testing.T) {
	wurzelJeEintragAb(t, 1)
	w := neueBWelt(t)
	w.fwSetzen(func(r *quantenWRegister) {
		r.JeEintrag = true
		for i := range quantenWToteJeEintrag {
			r.Tote.setze(grenzenK(i), quantenWTot{Zeit: qwT0, Ende: qwT0, Urteil: quantenWUrteilTot})
		}
	})
	for name, tx := range map[string]Transaction{"Note": w.menschNote(1), "Token": w.menschToken(1)} {
		if r := w.regel(tx, w.z); r != "quanten_w_voll" {
			t.Errorf("%s: %q", name, r)
		}
	}
	w.fwSetzen(func(r *quantenWRegister) { r.Tote.loesche(grenzenK(0)) })
	if r := w.regel(w.menschToken(1), w.z); r != "" {
		t.Errorf("wieder Platz: %q", r)
	}
}

// toteVoll: so viele beendete Eintraege, dass es keine neue Ausgabe gibt.
func (w *qsWelt) toteVoll() {
	w.t.Helper()
	w.fwSetzen(func(r *quantenWRegister) {
		r.JeEintrag = true
		for i := range quantenWToteJeEintrag {
			r.Tote.setze(grenzenK(i), quantenWTot{Zeit: qwT0, Ende: qwT0, Urteil: quantenWUrteilTot})
		}
	})
}

// B1 der Pruefung von #886: Sind zu viele beendete Eintraege im Fenster, nimmt
// weder eine Bestellung noch eine Vormerkung ein Pfand. Wer es schon gezahlt hat,
// bekommt seinen Token trotzdem; alle anderen warten.
func TestQuantenWGrenzen_ToteUndPfand(t *testing.T) {
	wurzelJeEintragAb(t, 1)
	t.Run("bestellen", func(t *testing.T) {
		w := neueBWelt(t)
		w.toteVoll()
		tx := w.bestellenTx(w.praeger, w.keys[w.praeger], w.p.K, 5, w.p.t, w.z)
		if r := w.regel(tx, w.z); r != "quanten_w_voll" {
			t.Errorf("Bestellung bei vollem Fenster: %q", r)
		}
		if r := w.regel(tx, w.z+quantenWToteBehalten+1); r != "quanten_w_zeit" {
			t.Errorf("Vorbedingung: spaeter waere nur die Unterschrift zu alt, nicht %q", r)
		}
		w.fwSetzen(func(r *quantenWRegister) { r.Tote.loesche(grenzenK(0)) })
		if r := w.regel(tx, w.z); r != "" {
			t.Errorf("Bestellung mit Platz im Fenster: %q", r)
		}
	})
	t.Run("vormerken", func(t *testing.T) {
		w := neueS3Welt(t)
		w.toteVoll()
		tx := w.vormerkenTx(w.praeger, w.keys[w.praeger], strings.Repeat("7e", 32), w.anna, s3N, s3Deckung, w.z)
		if r := w.regel(tx, w.z); r != "quanten_w_voll" {
			t.Errorf("Vormerkung bei vollem Fenster: %q", r)
		}
		w.fwSetzen(func(r *quantenWRegister) { r.Tote.loesche(grenzenK(0)) })
		if r := w.regel(tx, w.z); r != "" {
			t.Errorf("Vormerkung mit Platz im Fenster: %q", r)
		}
	})
	t.Run("schon bestellt", func(t *testing.T) {
		w := neueBWelt(t)
		besteller, bestellt, val, valKeys := w.praeger, w.p, w.val, w.valKeys
		gelost := w.bestelltUndGelost()
		w.toteVoll()
		w.alsPraeger(true)
		if r := w.regel(w.menschToken(1), w.z+900); r != "quanten_w_voll" {
			t.Errorf("ohne Bestellung: %q", r)
		}
		w.praeger, w.p = besteller, bestellt
		vorher := w.stand(w.cs, besteller)
		w.annehmen(w.ausgabeMit(gelost, w.z+900), w.z+900)
		reg := w.cs.quantenWJetzt()
		if reg.Token.hole(w.p.K) == nil || len(reg.Best) != 0 || reg.Tote.zahl() != quantenWToteJeEintrag {
			t.Fatalf("Token %v, %d Bestellungen, %d beendete", reg.Token.hole(w.p.K), len(reg.Best), reg.Tote.zahl())
		}
		if pfand := w.stand(w.cs, besteller) - vorher + bwDeckung; pfand != quantenSBestellPfandFuer(bwDeckung) {
			t.Errorf("Pfand zurueck: %d", pfand)
		}
		w.val, w.valKeys = val, valKeys
		if r := w.regel(w.menschToken(2), w.z+900); r != "quanten_w_voll" {
			t.Errorf("danach ohne Bestellung: %q", r)
		}
	})
	t.Run("schon vorgemerkt", func(t *testing.T) {
		w := neueS3AWelt(t)
		zeit := w.z + 10 + quantenS3ZiehAbstand + 10
		w.toteVoll()
		tx := w.ausgebenS3Tx(zeit, w.praeger, nil)
		w.annehmen(tx, zeit)
		if reg := w.cs.quantenWJetzt(); reg.Token.hole(tx.QuantenW.K) == nil || len(reg.S3) != 0 {
			t.Fatal("kein Token zur Vormerkung")
		}
	})
}

// Die Ausnahme fuer Bestelltes und Vorgemerktes endet, bevor das Register nicht
// mehr lesbar waere, und gilt nur bis zum Ende der Frist und nur fuer das eigene K.
func TestQuantenWGrenzen_FensterFrei(t *testing.T) {
	wurzelJeEintragAb(t, 1)
	leb, _, _ := grenzenMuster(t)
	const best, vorg, fremd = 90001, 90002, 90003
	g := quantenWGrenzenFuer(true)
	reg := func(tote, token int) *quantenWRegister {
		r := neuesQuantenWRegister()
		r.JeEintrag = true
		r.Best[grenzenK(best)] = &quantenSBestellung{Zeit: qwT0}
		r.S3[grenzenK(vorg)] = &quantenS3Vormerkung{Zeit: qwT0}
		for i := range tote {
			r.Tote.setze(grenzenK(i), quantenWTot{Zeit: qwT0})
		}
		for i := range token {
			r.Token.setze(grenzenK(20000+i), leb)
		}
		return r
	}
	if g.danach != quantenSBestellJeEintrag+quantenS3VormerkungenHoechstens || quantenWGrenzenFuer(false).danach != 0 {
		t.Errorf("Zahl der Ausnahmen: %d", g.danach)
	}
	platz, voll := reg(g.tote-1, 0), reg(g.tote, 0)
	knapp, amEnde := reg(g.toteMax()-3, 2), reg(g.toteMax()-2, 2)
	mitNote := reg(g.toteMax()-2, 1)
	mitNote.Noten.setze(grenzenK(30000), &quantenWEintrag{})
	for _, f := range []struct {
		name string
		r    *quantenWRegister
		k    int
		zeit int64
		frei bool
	}{
		{"Platz", platz, fremd, qwT0, true},
		{"voll", voll, fremd, qwT0, false},
		{"voll, bestellt", voll, best, qwT0, true},
		{"voll, vorgemerkt", voll, vorg, qwT0, true},
		{"Bestellung kurz vor dem Ende", voll, best, qwT0 + quantenSBestellFrist - 1, true},
		{"Bestellung verfallen", voll, best, qwT0 + quantenSBestellFrist, false},
		{"Vormerkung am letzten Tag", voll, vorg, qwT0 + quantenS3Frist, true},
		{"Vormerkung verfallen", voll, vorg, qwT0 + quantenS3Frist + 1, false},
		{"einer passt noch", knapp, best, qwT0, true},
		{"keiner passt mehr", amEnde, best, qwT0, false},
		{"keiner passt mehr, vorgemerkt", amEnde, vorg, qwT0, false},
		{"keiner passt mehr, eine Note lebt", mitNote, best, qwT0, false},
	} {
		if u := f.r.fensterFrei(grenzenK(f.k), f.zeit); (u.regel == "") != f.frei {
			t.Errorf("%s: %q", f.name, u.regel)
		}
	}
}

// Zu viele offene Bestellungen halten das Bestellen an: 32 vor dem Stichtag,
// 512 danach. Ein Register mit mehr ist nicht lesbar.
func TestQuantenWGrenzen_Bestellungen(t *testing.T) {
	for name, f := range map[string]struct {
		ab   int64
		voll int
	}{"vor dem Stichtag": {math.MaxInt64, quantenSBestellHoechstens}, "danach": {1, quantenSBestellJeEintrag}} {
		t.Run(name, func(t *testing.T) {
			wurzelJeEintragAb(t, f.ab)
			w := neueBWelt(t)
			w.annehmen(w.bestellenTx(w.praeger, w.keys[w.praeger], w.p.K, 5, w.p.t, w.z), w.z)
			b := *w.best(w.cs)
			fuellen := func(r *quantenWRegister, bis int) {
				for i := len(r.Best); i < bis; i++ {
					x := b
					x.Ausgeber = fmt.Sprintf("0x%040x", i+1)
					r.Best[grenzenK(i)] = &x
				}
			}
			w.fwSetzen(func(r *quantenWRegister) { fuellen(r, f.voll) })
			reg := w.cs.quantenWJetzt().kopie()
			if err := quantenWLesbar(reg); err != nil {
				t.Errorf("%d Bestellungen nicht lesbar: %v", f.voll, err)
			}
			if fuellen(reg, f.voll+1); quantenWLesbar(reg) == nil {
				t.Errorf("%d Bestellungen gelesen", f.voll+1)
			}
			w.alsPraeger(true)
			w.p = qwPraegen(w.p.n, 3, 5, 9700)
			tx := w.bestellenTx(w.praeger, w.keys[w.praeger], w.p.K, 5, w.p.t, w.z)
			if r := w.regel(tx, w.z); r != "quanten_w_voll" {
				t.Errorf("%d Bestellungen: %q", f.voll, r)
			}
			w.fwSetzen(func(r *quantenWRegister) { delete(r.Best, grenzenK(1)) })
			if r := w.regel(tx, w.z); r != "" {
				t.Errorf("wieder Platz: %q", r)
			}
		})
	}
}

// Ein Nachweis gibt seinen Platz mit dem toten Eintrag frei, auch wenn niemand
// das Pfand zurueckgibt. Laeuft noch eine Anmeldung, bleibt alles, bis sie
// verfaellt. Das Pfand bekommt die Inhaberin danach trotzdem.
func TestQuantenWGrenzen_NachweisGehtMitDemToten(t *testing.T) {
	wurzelJeEintragAb(t, 1)
	w, _ := neueFwWelt(t, true)
	K, ende := w.p.K, w.cs.quantenWJetzt().Nachweis.hole(w.p.K).Ende
	weg := ende + quantenWToteBehalten + 1

	stand := func(r *quantenWRegister) [4]bool {
		_, tot := r.Tote.lies(K)
		_, los := r.Lose.lies(K)
		_, pfand := r.IPfand.lies(K)
		return [4]bool{tot, r.Nachweis.hole(K) != nil, los, pfand}
	}
	reg := w.cs.quantenWJetzt().kopie()
	quantenWToteAufraeumen(reg, weg-1)
	if s := stand(reg); s != [4]bool{true, true, true, true} {
		t.Fatalf("zu frueh aufgeraeumt: %v", s)
	}
	quantenWToteAufraeumen(reg, weg)
	if s := stand(reg); s != [4]bool{false, false, false, true} {
		t.Fatalf("aufgeraeumt: %v, erwartet nur das Pfand", s)
	}
	if err := quantenWLesbar(reg); err != nil {
		t.Fatal(err)
	}

	mit := w.cs.quantenWJetzt().kopie()
	n := *mit.Nachweis.hole(K)
	n.Token.Anmeldung = &quantenWSAnmeldungForm{Zeit: weg}
	mit.Nachweis.setze(K, &n)
	quantenWToteAufraeumen(mit, weg+quantenWFristOffen)
	if s := stand(mit); s != [4]bool{true, true, true, true} {
		t.Fatalf("laufende Anmeldung: %v", s)
	}
	quantenWToteAufraeumen(mit, weg+quantenWFristOffen+1)
	if s := stand(mit); s != [4]bool{false, false, false, true} {
		t.Fatalf("verfallene Anmeldung: %v", s)
	}

	vorher := w.stand(w.cs, w.anna)
	betrag := reg.IPfand.hole(K).Betrag
	w.fwSetzen(func(r *quantenWRegister) { quantenWToteAufraeumen(r, weg) })
	w.annehmen(Transaction{Type: quantenSIPfandZurueckTxArt, QuantenW: &QuantenWAngaben{K: K}}, weg)
	if got := w.stand(w.cs, w.anna) - vorher; got != betrag {
		t.Errorf("zurueck an die Inhaberin: %d, erwartet %d", got, betrag)
	}
}

// Abgelaufene Eintraege zaehlen nicht, auch wenn sie noch niemand aufgeraeumt
// hat: weder je Mensch noch als belegter Platz. Sonst koennte ein Mensch, der
// allein ausgibt, nie wieder ausgeben.
func TestQuantenWGrenzen_AbgelaufeneZaehlenNicht(t *testing.T) {
	wurzelJeEintragAb(t, 1)
	leb, n, pfand := grenzenMuster(t)
	w := neueBWelt(t)
	w.beendet(w.praeger, quantenWJeMenschHoechstens)
	spaet := qwT0 + quantenWToteBehalten
	token := func(zeit int64) Transaction {
		w.p = qwPraegen(w.p.n, 3, 5, zeit)
		return w.ausgebenTx(zeit, 2_000_000)
	}
	bestellen := func(zeit int64) Transaction {
		return w.bestellenTx(w.praeger, w.keys[w.praeger], w.p.K, 5, w.p.t, zeit)
	}
	pruefe := func(name string, zeit int64, soll string) {
		t.Helper()
		if r := w.regel(token(zeit), zeit); r != soll {
			t.Errorf("%s, Ausgabe: %q, erwartet %q", name, r, soll)
		}
		if r := w.regel(bestellen(zeit), zeit); r != soll {
			t.Errorf("%s, Bestellung: %q, erwartet %q", name, r, soll)
		}
	}
	pruefe("im Fenster", spaet, "quanten_w_je_mensch")
	pruefe("abgelaufen", spaet+1, "")

	w.grenzenSetzen(0, quantenWPlaetzeKlein, leb, n, pfand)
	w.fwSetzen(func(r *quantenWRegister) {
		for k, x := range r.Nachweis.alle() {
			r.Tote.setze(k, quantenWTot{Zeit: 1, Ende: x.Ende, Urteil: quantenWUrteilEingeloest})
		}
	})
	pruefe("Nachweise im Fenster", n.Ende+quantenWToteBehalten, "quanten_w_voll")
	pruefe("Nachweise abgelaufen", n.Ende+quantenWToteBehalten+1, "")
	vorher := w.cs.quantenWJetzt().Nachweis.zahl()
	zeit := n.Ende + quantenWToteBehalten + 1
	w.annehmen(token(zeit), zeit)
	if reg := w.cs.quantenWJetzt(); vorher != quantenWPlaetzeKlein/2 || reg.Nachweis.zahl() != 0 || reg.Tote.zahl() != 0 || reg.IPfand.zahl() != vorher {
		t.Errorf("%d Nachweise, danach %d, %d tote Eintraege, %d Pfaender", vorher, reg.Nachweis.zahl(), reg.Tote.zahl(), reg.IPfand.zahl())
	}
}

// Lesen, fail-closed: genau die Grenze geht, eins mehr nicht. Grosse von vor
// dem Stichtag duerfen mehr sein, aber kein neuer neben ihnen.
func TestQuantenWGrenzen_LesenStreng(t *testing.T) {
	wurzelJeEintragAb(t, 1)
	leb, n, pfand := grenzenMuster(t)
	gLeb, gN := grenzenGross(leb, n)
	fremd := fmt.Sprintf("0x%040x", 77)
	leitung := leb.tiefeKopie()
	pulse, err := quantenS3Kodieren(alleBis(leitung.token.N))
	if err != nil {
		t.Fatal(err)
	}
	leitung.token.Pulse, leitung.token.NPuls, leitung.token.KMin, leitung.Mensch = pulse, leitung.token.N, 1, fremd
	vorher := quantenWGrenzenFuer(false)
	nachweis := func(r *quantenWRegister, k string, n *quantenSNachweis) {
		x := *n
		x.Token.K = k
		r.Nachweis.setze(k, &x)
		r.IPfand.setze(k, pfand)
	}
	leitungen := func(r *quantenWRegister, zahl int) {
		for i := range zahl {
			x := *n
			x.Token.Pulse, x.Token.NPuls, x.Token.KMin, x.Token.Mensch = pulse, leitung.token.NPuls, 1, fremd
			nachweis(r, grenzenK(i), &x)
		}
	}
	for _, f := range []struct {
		name  string
		bauen func(r *quantenWRegister)
		gut   bool
	}{
		{"kleine an der Grenze", func(r *quantenWRegister) { grenzenFuellen(r, 0, quantenWPlaetzeKlein, leb, n, pfand) }, true},
		{"ein kleiner zu viel", func(r *quantenWRegister) { grenzenFuellen(r, 0, quantenWPlaetzeKlein+1, leb, n, pfand) }, false},
		{"grosse an der Grenze", func(r *quantenWRegister) {
			grenzenFuellen(r, 0, quantenWPlaetzeGross-1, gLeb, gN, pfand)
			r.Token.setze(grenzenK(9000), leitung)
		}, true},
		{"ein neuer grosser zu viel", func(r *quantenWRegister) {
			grenzenFuellen(r, 0, quantenWPlaetzeGross, gLeb, gN, pfand)
			r.Token.setze(grenzenK(9000), leitung)
		}, false},
		{"grosse von vor dem Stichtag", func(r *quantenWRegister) {
			for i := range vorher.token {
				r.Token.setze(grenzenK(i), gLeb)
			}
			for i := range vorher.ipfand() {
				nachweis(r, grenzenK(100+i), gN)
			}
		}, true},
		{"mehr als vor dem Stichtag moeglich", func(r *quantenWRegister) {
			for i := range vorher.token + 1 {
				r.Token.setze(grenzenK(i), gLeb)
			}
			for i := range vorher.ipfand() {
				nachweis(r, grenzenK(100+i), gN)
			}
		}, false},
		{"tote an der Grenze", func(r *quantenWRegister) {
			for i := range r.grenzen().toteMax() {
				r.Tote.setze(grenzenK(i), quantenWTot{Zeit: 1})
			}
		}, true},
		{"ein toter zu viel", func(r *quantenWRegister) {
			for i := range r.grenzen().toteMax() + 1 {
				r.Tote.setze(grenzenK(i), quantenWTot{Zeit: 1})
			}
		}, false},
		{"Nachweis eines neuen Tokens mit zu vielen Stellen", func(r *quantenWRegister) {
			x := *gN
			x.Token.Mensch = fremd
			nachweis(r, grenzenK(1), &x)
		}, false},
		{"Nachweis eines neuen Tokens", func(r *quantenWRegister) {
			x := *n
			x.Token.Mensch = fremd
			nachweis(r, grenzenK(1), &x)
		}, true},
		{"Nachweise zu beendeten Eintraegen zaehlen nicht noch einmal", func(r *quantenWRegister) {
			x := *n
			x.Token.Mensch = fremd
			for i := range quantenWJeMenschHoechstens {
				r.Tote.setze(grenzenK(i), quantenWTot{Zeit: 1, Mensch: fremd})
				nachweis(r, grenzenK(i), &x)
			}
		}, true},
		{"Nachweis mit falschem Menschen", func(r *quantenWRegister) {
			x := *n
			x.Token.Mensch = "0x12"
			nachweis(r, grenzenK(1), &x)
		}, false},
		{"Nachweise ueber eine Leitung an der Grenze je Mensch", func(r *quantenWRegister) { leitungen(r, quantenWGrosseJeMensch) }, true},
		{"einer zu viel", func(r *quantenWRegister) { leitungen(r, quantenWGrosseJeMensch+1) }, false},
		{"beendeter Eintrag mit falschem Menschen", func(r *quantenWRegister) {
			r.Tote.setze(grenzenK(1), quantenWTot{Zeit: 1, Mensch: "0x12"})
		}, false},
	} {
		reg := neuesQuantenWRegister()
		reg.JeEintrag = true
		f.bauen(reg)
		if err := quantenWLesbar(reg); (err == nil) != f.gut {
			t.Errorf("%s: %v", f.name, err)
		}
	}
	alt := neuesQuantenWRegister()
	grenzenFuellen(alt, 0, 2*vorher.token+2, leb, n, pfand)
	alt.JeEintrag = false
	if err := quantenWLesbar(alt); err == nil {
		t.Error("17 lebende Token im Format von vor dem Stichtag gelesen")
	}
}

func alleBis(n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = i
	}
	return out
}

// Ein Register an allen Grenzen zugleich hat zwei Zeilen mehr als Eintraege: die
// des Stands und die der vergessenen Zeiten (quanten_w_vergessen.go). Auch sie
// passen unter die Zeilengrenze des Ladens. Nach dem Stichtag
// ist keine Grenze kleiner als vorher, sonst waere ein Register nach dem
// Umstellen nicht mehr lesbar.
func TestQuantenWGrenzen_ZeilenUndUmstellen(t *testing.T) {
	alt, neu := quantenWGrenzenFuer(false), quantenWGrenzenFuer(true)
	for _, g := range []quantenWGrenzen{alt, neu} {
		tote := g.tote + quantenWNotenHoechstens + g.token
		if g == neu { // Bestelltes und Vorgemerktes kommt auch danach noch
			tote += quantenSBestellJeEintrag + quantenS3VormerkungenHoechstens
		}
		pfaender := g.token + tote
		lose := g.token + tote + pfaender // je Token, je totem K, je Nachweis
		if soll := quantenWNotenHoechstens + g.token + tote + quantenSPraepHoechstens + g.best + lose + 2*pfaender + quantenS3VormerkungenHoechstens + 2; g.zeilen() != soll {
			t.Errorf("Zeilengrenze %d, noetig %d", g.zeilen(), soll)
		}
	}
	if neu.token < alt.token || neu.tote < alt.tote || neu.best < alt.best || quantenWPlaetzeKlein < alt.token+alt.ipfand() {
		t.Errorf("nach dem Stichtag kleiner: %+v und %+v", alt, neu)
	}
}

// Ein volles Register braucht hoechstens drei Viertel des Snapshots, den ein
// Knoten annimmt (50 MB). Gerechnet mit dem groessten Eintrag je Art, so wie er
// im Snapshot steht: als Text in einem Text. Ein Los hat nur ein Token, der
// bestellt war, und dann hoechstens quantenSLosVMax Salze; ein kleiner Token mit
// Los ist darum nie groesser als einer mit quantenWVMax Salzen ohne. Grosse Token
// von vor dem Stichtag sind nicht dabei (quanten_w_grenzen.go).
func TestQuantenWGrenzen_SnapshotPasst(t *testing.T) {
	groesse := func(v any) int {
		t.Helper()
		roh, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		text, err := json.Marshal(string(roh))
		if err != nil {
			t.Fatal(err)
		}
		return len(text)
	}
	K, adr := strings.Repeat("ab", 32), "0x"+strings.Repeat("ab", 20)
	nullifier := strings.Repeat("9", 76)
	bits := func(n int) string { return strings.Repeat("ab", (n+7)/8) }
	token := func(n, v int, pulse string) quantenWSTokenForm {
		f := quantenWSTokenForm{K: K, N: n, Inhaber: adr, Wurzel: K, Deckung: 1 << 50, Proben: [2]string{K, K}, T: 16, NVal: v, Tol: 100000,
			D: bits(n), C: 1, Fehl: 1, Anteile: 1 << 60, Zeit: 1 << 40, Stellen: [2]string{adr, adr}, ProbeArt: 2, Mensch: nullifier, Pulse: pulse}
		if pulse != "" {
			f.NPuls, f.KMin = quantenS3PulsMax, n
		}
		salze := make([]string, v)
		for i := range salze {
			salze[i] = K
		}
		f.Anmeldung = &quantenWSAnmeldungForm{B: 1, Stelle: adr, X: bits(n), ProbeFeld: bits(n), Offen: n, Treffer: n, Fehler: n, Zeit: 1 << 40, Salze: salze}
		return f
	}
	liste := func(n int) []string {
		out := make([]string, n)
		for i := range out {
			out[i] = adr
		}
		return out
	}
	// Je Puls so viele Zeichen, wie es geht: 6 ab einem Abstand von 16.384,
	// sonst 4 ab 128. Alle zusammen passen in quantenS3PulsMax.
	pulse := make([]int, quantenWNMax)
	for i := 1; i < quantenWNMax; i++ {
		abstand := 16384
		if quantenS3PulsMax-pulse[i-1]-abstand <= (quantenWNMax-i)*128 {
			abstand = 128
		}
		pulse[i] = pulse[i-1] + abstand
	}
	pulseText, err := quantenS3Kodieren(pulse)
	if err != nil {
		t.Fatal(err)
	}
	klein, gross := groesse(token(quantenSStellenHoechstens, quantenWVMax, "")), groesse(token(quantenWNMax, quantenWVMax, pulseText))
	los := groesse(quantenSLosForm{K: K, Los: liste(quantenSLosVMax)})
	if mitLos := groesse(token(quantenSStellenHoechstens, quantenSLosVMax, "")) + los; mitLos > klein {
		t.Fatalf("Token mit Los %d Byte, ohne %d", mitLos, klein)
	}
	ipfand := groesse(quantenSIPfandForm{K: K, Betrag: 1 << 50, Konto: adr, N: nullifier, Ende: 1 << 40})
	tot := groesse(quantenWTotForm{K: K, Zeit: 1 << 40, Ende: 1 << 40, Urteil: quantenWUrteilEingeloest, Mensch: nullifier})
	best := groesse(quantenSBestellungForm{K: K, Ausgeber: adr, V: 16, T: 16, Zeit: 1 << 40, Deckung: 1 << 50, Pfand: 1 << 50, Abbild: liste(quantenSPraepHoechstens), Runde: 1 << 40, Zufall: K, Los: liste(quantenSLosVMax)})
	// Eine W-Note mit offener Anfrage ueber alle Stellen.
	bitsW := make([]int, quantenWNMax)
	hashes := func(n int) []string { return slices.Repeat([]string{K}, n) }
	note := groesse(quantenWNoteForm{K: K, N: quantenWNMax, T: 16, Wurzel: K, Validatoren: liste(quantenWVMax), Tol: 100000, KNote: quantenWNMax,
		Z: hashes(quantenWVMax), ZIndex: slices.Repeat([]int{quantenWZufallL}, quantenWVMax), Anteile: 1 << 60, Zeit: 1 << 40, Benutzt: bits(quantenWNMax),
		Fehl: 2, Gesperrt: true, Zaehl: quantenWZufallL, Mensch: nullifier,
		Anfrage: &quantenWAnfrage{Von: adr, K: quantenWNMax, Zeit: 1 << 40, Pfand: 1 << 50, EinloesenAn: adr, Stellen: alleBis(quantenWNMax), Basen: bitsW,
			Gezogen: 1 << 40, Antwort: bitsW, AntwortZeit: 1 << 40, Offen: quantenWNMax, Treffer: quantenWNMax, Fehler: quantenWNMax}})
	vorgemerkt := groesse(quantenS3VormerkungForm{K: K, Von: adr, N: nullifier, Inhaber: adr, Leitung: strings.Repeat("a", 32), Theta: 1 << 30, Frei: 1 << 30,
		Gamma: 1 << 30, NPuls: quantenS3PulsMax, Sender: quantenWVMax, Wurzel: K, Deckung: 1 << 50, Pfand: 1 << 50, Zeit: 1 << 40, Meldung: K,
		Gemeldet: quantenS3MeldungMax, MeldungZeit: 1 << 40, Runde: 1 << 40, Zufall: K, Teil: pulseText})
	praep := groesse(quantenSPraepForm{K: K, Konto: adr, Pub: strings.Repeat("ab", 65), Gemeldet: 1 << 40, Abgemeldet: 1 << 40, Pfand: 1 << 50, N: nullifier})
	t.Logf("Byte je Eintrag: Token klein %d, gross %d, Los %d, Pfand %d, beendet %d, Bestellung %d, Note %d, Vormerkung %d, Praeparator %d",
		klein, gross, los, ipfand, tot, best, note, vorgemerkt, praep)

	g := quantenWGrenzenFuer(true)
	summe := quantenWPlaetzeKlein*klein + quantenWPlaetzeGross*gross + g.toteMax()*(tot+los) + g.ipfand()*ipfand + g.best*best +
		quantenWNotenHoechstens*note + quantenS3VormerkungenHoechstens*vorgemerkt + quantenSPraepHoechstens*praep
	t.Logf("volles Register: %.1f MB", float64(summe)/(1<<20))
	if summe > 50<<20/4*3 {
		t.Errorf("volles Register: %d Byte, mehr als drei Viertel des Snapshots", summe)
	}
}
