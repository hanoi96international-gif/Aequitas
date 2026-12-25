package keeper

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"math"
	"math/rand/v2"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
)

// Jeder Test dieses Pakets, der das Register der Varianten W und S aendert,
// prueft nebenbei, dass quantenWUnterschied keine Aenderung uebersieht: Die
// Zeilen vorher plus die gemeldeten Aenderungen muessen die Zeilen nachher
// sein. "Vorher" ist das Bild vom Setzen, nicht neu kodiert -- so faellt auch
// ein Eintrag auf, der an Ort und Stelle geaendert statt ersetzt wurde.
//
// Ebenso prueft jeder dieser Tests, dass der Knoten jedes Register, das er
// setzt, nach einem Neustart wieder lesen kann (quantenWLesbar).
//
// Mit AEQUITAS_TEST_WURZEL_JE_EINTRAG=1 gilt der Stichtag von Anfang an.
var quantenWBilder sync.Map // *quantenWRegister -> map[quantenWZeile]string

func init() {
	if os.Getenv("AEQUITAS_TEST_WURZEL_JE_EINTRAG") == "1" {
		quantenWJeEintragAbOverride.Store(1)
	}
	quantenWSetzenProbe = func(alt, neu *quantenWRegister) {
		nachher := neu.form().zeilen()
		if alt == neu {
			panic("das geltende Register wurde geaendert statt einer Kopie")
		}
		if b, ok := quantenWBilder.LoadAndDelete(alt); ok && alt.JeEintrag != neu.JeEintrag {
			// Wechselt das Format, schreibt der Knoten jede Zeile neu und fragt
			// quantenWUnterschied nicht.
			if !maps.Equal(b.(map[quantenWZeile]string), alt.form().zeilen()) {
				panic("vor dem Wechsel des Formats wurde an Ort und Stelle geaendert")
			}
		} else if ok {
			bild := maps.Clone(b.(map[quantenWZeile]string))
			for _, a := range quantenWUnterschied(alt, neu) {
				if bild[a.zeile] != a.alt {
					panic("quantenWUnterschied: " + a.zeile.art + " wurde an Ort und Stelle geaendert")
				}
				if a.neu == "" {
					delete(bild, a.zeile)
				} else {
					bild[a.zeile] = a.neu
				}
			}
			if !maps.Equal(bild, nachher) {
				panic("quantenWUnterschied hat eine Aenderung uebersehen")
			}
		}
		if err := quantenWLesbar(neu); err != nil {
			panic("gesetzt, aber nach dem naechsten Start nicht lesbar: " + err.Error())
		}
		quantenWBilder.Store(neu, nachher)
	}
}

// quantenWLesbar: Liest der Knoten r wieder, und zwar byte-gleich? Das ist die
// Pruefung beim Start, beim Snapshot und beim Checkpoint. Sie darf nicht
// strenger sein als die Regeln, nach denen r entstanden ist.
func quantenWLesbar(r *quantenWRegister) error {
	if r.JeEintrag && quantenWJeEintragAb() == math.MaxInt64 {
		return nil // neues Format vor dem Stichtag: soll nicht lesbar sein, manche Tests setzen es von Hand
	}
	roh := r.kodiert()
	g, err := quantenWRegisterLesen(roh)
	if err != nil {
		return err
	}
	if g.kodiert() != roh {
		return errors.New("anders gelesen als geschrieben")
	}
	return nil
}

func TestQuantenWWurzel_Schlaeft(t *testing.T) {
	if quantenWJeEintragAbUnix != math.MaxInt64 {
		t.Fatal("Stichtag gesetzt: hier pruefen, dass er freigegeben ist und ein Deploy-Waechter steht")
	}
}

// wurzelJeEintragAb setzt den Stichtag fuer die Dauer des Tests.
func wurzelJeEintragAb(t *testing.T, ab int64) {
	alt := quantenWJeEintragAbOverride.Swap(ab)
	t.Cleanup(func() { quantenWJeEintragAbOverride.Store(alt) })
}

// wurzelNachgerechnet: der Teil der StateRoot, aus allen Zeilen und ohne
// quantenWBaum gerechnet, nach der Beschreibung in quanten_w_wurzel.go.
func wurzelNachgerechnet(r *quantenWRegister) string {
	return wurzelAusZeilen(r.form().zeilen())
}

func wurzelAusZeilen(zeilen map[quantenWZeile]string) string {
	hash := func(teile ...string) string {
		h := sha256.Sum256([]byte(strings.Join(teile, "")))
		return string(h[:])
	}
	alle := slices.SortedFunc(maps.Keys(zeilen), quantenWZeile.vergleiche)
	teile := []string{"aequitas-quanten-w-register-v2|chain:1926|"}
	for i := 0; i < 256; i++ {
		fach, anfang := "", fmt.Sprintf("%02x", i)
		for _, z := range alle {
			if strings.HasPrefix(z.k, anfang) {
				fach += hash("aequitas-quanten-w-blatt-v1|chain:1926|", z.art, "|", z.k, "|", zeilen[z])
			}
		}
		if fach == "" {
			teile = append(teile, strings.Repeat("\x00", 32))
		} else {
			teile = append(teile, hash("aequitas-quanten-w-fach-v1|chain:1926|", string([]byte{byte(i)}), fach))
		}
	}
	return "|quantenw2:" + hex.EncodeToString([]byte(hash(teile...)))
}

func leererQuantenWBaum(t *testing.T) *quantenWBaum {
	t.Helper()
	b, err := quantenWBaumAus(nil)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// Feste Werte, ausserhalb von Go gerechnet (Python, hashlib).
func TestQuantenWWurzel_Vektor(t *testing.T) {
	a, b, c := "00"+strings.Repeat("a", 62), "00"+strings.Repeat("b", 62), "ff"+strings.Repeat("1", 62)
	zeilen := map[quantenWZeile]string{
		{"tot", a}: `{"k":"` + a + `","zeit":5}`, {"los", a}: `{"k":"x"}`, {"los", b}: `{"k":"w"}`, {"tot", b}: `{"k":"y"}`, {"praep", c}: `{"k":"z"}`}
	baum, err := quantenWBaumAus(zeilen)
	if err != nil {
		t.Fatal(err)
	}
	const soll, leer = "8dce8e149908c614f7cc6c797c91107a69c4dc4caa56ad2fd362cae4f4fa10a4", "b3b1406d432290d57d1b8ddfad5ab1f91c5100443ad2b76442b3b4159887a265"
	if w := baum.wurzel; w != soll {
		t.Errorf("Wurzel %s, erwartet %s", w, soll)
	}
	if w := leererQuantenWBaum(t).wurzel; w != leer {
		t.Errorf("leerer Baum %s, erwartet %s", w, leer)
	}
	if w := wurzelAusZeilen(zeilen); w != quantenWWurzelTeilNeu+soll {
		t.Errorf("Nachrechnung im Test %s", w)
	}
	zeilen[quantenWStandZeile] = `{"format":1,"wurzel":"` + soll + `"}`
	if !maps.Equal(baum.tabelle(), zeilen) {
		t.Errorf("Tabelle %v", baum.tabelle())
	}
}

// Jede Aenderung an einem Baum muss zu seinem Stand passen.
func TestQuantenWWurzel_FalscherStandWirdAbgewiesen(t *testing.T) {
	a, b := quantenWZeile{"tot", "00" + strings.Repeat("a", 62)}, quantenWZeile{"tot", "00" + strings.Repeat("b", 62)}
	baum, err := quantenWBaumAus(map[quantenWZeile]string{a: "1"})
	if err != nil {
		t.Fatal(err)
	}
	wurzel := baum.wurzel
	for name, aend := range map[string]quantenWAenderung{
		"anlegen, was es gibt":        {zeile: a, neu: "2"},
		"aendern, was es nicht gibt":  {zeile: b, alt: "1", neu: "2"},
		"loeschen, was es nicht gibt": {zeile: b, alt: "1"},
		"aendern mit anderem Stand":   {zeile: a, alt: "9", neu: "2"},
		"loeschen mit anderem Stand":  {zeile: a, alt: "9"},
		"K kein Hash":                 {zeile: quantenWZeile{"tot", "00"}, neu: "1"},
		"K gross geschrieben":         {zeile: quantenWZeile{"tot", "00" + strings.Repeat("A", 62)}, neu: "1"},
		"K leer":                      {zeile: quantenWZeile{"tot", ""}, neu: "1"},
	} {
		if _, err := baum.mit([]quantenWAenderung{aend}); err == nil {
			t.Errorf("%s: angenommen", name)
		}
	}
	// Dieselbe Zeile zweimal in einer Liste: Die zweite passt nicht mehr.
	if _, err := baum.mit([]quantenWAenderung{{zeile: a, alt: "1", neu: "2"}, {zeile: a, alt: "1", neu: "3"}}); err == nil {
		t.Error("eine Zeile zweimal geaendert: angenommen")
	}
	neu, err := baum.mit([]quantenWAenderung{{zeile: a, alt: "1", neu: "2"}, {zeile: b, neu: "3"}})
	if err != nil || neu.wurzel == wurzel {
		t.Fatalf("gueltige Aenderung: %v", err)
	}
	if baum.wurzel != wurzel || baum.faecher[0].blaetter[0].daten != "1" {
		t.Error("der alte Baum hat sich geaendert")
	}
}

// Zufaellige Aenderungen an allen Arten von Eintraegen: Schritt fuer Schritt
// dieselbe Wurzel wie ganz neu gerechnet, und gemeldet wird nur, was sich
// aendert.
func TestQuantenWWurzel_SchrittweiseWieGanz(t *testing.T) {
	gepraegt, offen, geprueft, _, token := qwtStaende(t)
	var noten []*quantenWEintrag
	for _, r := range []*quantenWRegister{gepraegt, offen, geprueft} {
		for _, e := range r.Noten.alle() {
			noten = append(noten, e)
		}
	}
	var tok []*quantenWSEintrag
	for _, e := range token {
		anders := *e
		anders.Anteile++
		tok = append(tok, e, &anders)
	}
	z := rand.New(rand.NewPCG(1, 2))
	zahl := func() int64 { return 1 + z.Int64N(1_000_000) }
	// Je Art: einen Eintrag setzen (jedes Mal ein anderer).
	arten := []struct {
		karte string
		setze func(r *quantenWRegister, k string)
		weg   func(r *quantenWRegister, k string)
	}{
		{"Noten", func(r *quantenWRegister, k string) { r.Noten.setze(k, noten[z.IntN(len(noten))]) }, func(r *quantenWRegister, k string) { r.Noten.loesche(k) }},
		{"Token", func(r *quantenWRegister, k string) { r.Token.setze(k, tok[z.IntN(len(tok))]) }, func(r *quantenWRegister, k string) { r.Token.loesche(k) }},
		{"Tote", func(r *quantenWRegister, k string) { r.Tote.setze(k, quantenWTot{Zeit: zahl()}) }, func(r *quantenWRegister, k string) { r.Tote.loesche(k) }},
		{"Tote, Urteil", func(r *quantenWRegister, k string) {
			r.Tote.setze(k, quantenWTot{Zeit: 5, Ende: zahl(), Urteil: "echt"})
		}, func(r *quantenWRegister, k string) { r.Tote.setze(k, quantenWTot{Zeit: 5}) }},
		{"Tote, nur ein Wert", func(r *quantenWRegister, k string) {
			e := r.Tote.hole(k)
			e.Urteil = []string{"echt", "tot"}[z.IntN(2)]
			r.Tote.setze(k, e)
		}, func(r *quantenWRegister, k string) {
			e := r.Tote.hole(k)
			if z.IntN(2) == 0 {
				e.Zeit = zahl()
			} else {
				e.Ende = zahl()
			}
			r.Tote.setze(k, e)
		}},
		{"Praep", func(r *quantenWRegister, k string) { r.Praep[k] = quantenSPraep{Konto: k, Gemeldet: zahl()} }, func(r *quantenWRegister, k string) { delete(r.Praep, k) }},
		{"Best", func(r *quantenWRegister, k string) { r.Best[k] = &quantenSBestellung{Zeit: zahl()} }, func(r *quantenWRegister, k string) { delete(r.Best, k) }},
		{"Lose", func(r *quantenWRegister, k string) { r.Lose.setze(k, []string{fmt.Sprint(zahl())}) }, func(r *quantenWRegister, k string) { r.Lose.loesche(k) }},
		{"IPfand", func(r *quantenWRegister, k string) { r.IPfand.setze(k, quantenSIPfand{Betrag: zahl()}) }, func(r *quantenWRegister, k string) { r.IPfand.loesche(k) }},
		{"Nachweis", func(r *quantenWRegister, k string) { r.Nachweis.setze(k, &quantenSNachweis{Ende: zahl()}) }, func(r *quantenWRegister, k string) { r.Nachweis.loesche(k) }},
		{"S3", func(r *quantenWRegister, k string) { r.S3[k] = &quantenS3Vormerkung{Zeit: zahl()} }, func(r *quantenWRegister, k string) { delete(r.S3, k) }},
	}
	// Alle Karten des Registers stehen oben: Eine neue muss auch in
	// quantenWUnterschied.
	namen := map[string]bool{"JeEintrag": true}
	for _, a := range arten {
		namen[a.karte] = true
	}
	typ := reflect.TypeFor[quantenWRegister]()
	for i := 0; i < typ.NumField(); i++ {
		if !namen[typ.Field(i).Name] {
			t.Errorf("Feld %s fehlt in diesem Test", typ.Field(i).Name)
		}
	}

	r := neuesQuantenWRegister()
	baum := &quantenWBaum{}
	gemeldet := 0
	for schritt := 0; schritt < 2000; schritt++ {
		n := r.kopie()
		art := arten[z.IntN(len(arten))]
		k := fmt.Sprintf("%02x%062x", []int{0, 7, 255}[z.IntN(3)], z.IntN(6)) // wenige K: Faecher mit vielen Arten
		if z.IntN(3) == 0 {
			art.weg(n, k)
		} else {
			art.setze(n, k)
		}
		aend := quantenWUnterschied(r, n)
		if len(aend) > 1 || (len(aend) == 0) != maps.Equal(r.form().zeilen(), n.form().zeilen()) {
			t.Fatalf("Schritt %d (%s): %d Aenderungen", schritt, art.karte, len(aend))
		}
		gemeldet += len(aend)
		neu, err := baum.mit(aend)
		if err != nil {
			t.Fatalf("Schritt %d (%s): %v", schritt, art.karte, err)
		}
		if quantenWWurzelTeilNeu+neu.wurzel != wurzelNachgerechnet(n) {
			t.Fatalf("Schritt %d (%s): Wurzel weicht ab", schritt, art.karte)
		}
		r, baum = n, neu
	}
	if gemeldet < 1000 {
		t.Errorf("nur %d Aenderungen", gemeldet)
	}
	// Unveraenderte Eintraege werden nicht kodiert: Dieser hier hat keine Note,
	// sein Kodieren braeche ab.
	mitLeerer := r.kopie()
	mitLeerer.Noten.setze(strings.Repeat("9", 64), &quantenWEintrag{})
	eins := mitLeerer.kopie()
	eins.Tote.setze(strings.Repeat("8", 64), quantenWTot{Zeit: 5})
	if aend := quantenWUnterschied(mitLeerer, eins); len(aend) != 1 {
		t.Errorf("neben einem unveraenderten Eintrag %d Aenderungen", len(aend))
	}
	// Mehrere auf einmal: vom leeren Register und zurueck.
	auf, err := (&quantenWBaum{}).mit(quantenWUnterschied(neuesQuantenWRegister(), r))
	if err != nil || auf.wurzel != baum.wurzel {
		t.Fatalf("alles auf einmal: %v", err)
	}
	ab, err := auf.mit(quantenWUnterschied(r, neuesQuantenWRegister()))
	if err != nil || ab.wurzel != leererQuantenWBaum(t).wurzel {
		t.Fatalf("alles weg: %v", err)
	}
}

// Die Umstellung: vor dem Stichtag unveraendert, mit der ersten Transaktion
// ab dem Stichtag neu, danach nie zurueck. Es zaehlt die Buchzeit im Block,
// nicht die Zeit des Blocks (annehmen spielt sieben Sekunden spaeter nach).
func TestQuantenWWurzel_Umstellung(t *testing.T) {
	w := neueQwWelt(t, 200)
	z := qwT0
	wurzelJeEintragAb(t, z+30)
	pruefe := func(wann string, neu bool) {
		t.Helper()
		for _, cs := range []*ChainState{w.cs, w.nach} {
			st := cs.quantenWStandJetzt()
			soll := neuerQuantenWStand(st.reg, st.reg.kodiert()).wurzel
			if neu {
				soll = wurzelNachgerechnet(st.reg)
			}
			if st.reg.JeEintrag != neu || (st.baum != nil) != neu || cs.quantenWWurzel() != soll {
				t.Fatalf("%s: JeEintrag %v, Wurzel %s, erwartet %s", wann, st.reg.JeEintrag, cs.quantenWWurzel(), soll)
			}
			if strings.Contains(st.alsWert(), `"format"`) != neu {
				t.Fatalf("%s: Snapshot-Wert %s", wann, st.alsWert())
			}
		}
	}
	w.annehmen(w.praegenTx(z, 10_000_000), z+1)
	w.annehmen(w.anfrageTx(w.anna, 0, 16, "", z+10), z+29) // nachgespielt um z+36
	pruefe("vor dem Stichtag", false)
	w.annehmen(w.zufallTx(0, 0, 1, 2, 3, 4), z+30)
	pruefe("am Stichtag", true)
	a := w.anfrage(w.cs)
	w.annehmen(w.antwortTx(w.anna, 0, w.p.ehrlich(a.Stellen, a.Basen)), z+29)
	pruefe("frueher gebucht", true)

	// Ein Bescheid, der abweist, stellt nichts um; das geltende Register
	// bleibt, wie es ist.
	vorher := w.cs.quantenWJetzt()
	if u := w.bescheid(w.cs, w.praegenTx(z, 10_000_000), z+40); u.regel == "" || w.cs.quantenWJetzt() != vorher {
		t.Fatalf("zweites Praegen: %q", u.regel)
	}
}

func TestQuantenWWurzel_Marke(t *testing.T) {
	t.Setenv("DATABASE_URL", "") // sonst laedt der Knoten unten, was andere Tests dort liessen
	wurzelJeEintragAb(t, 100)
	voll := func() *quantenWRegister {
		r := neuesQuantenWRegister()
		r.Tote.setze(strings.Repeat("a", 64), quantenWTot{Zeit: 5})
		return r
	}
	r := voll()
	for _, f := range []struct {
		zeit int64
		soll bool
	}{{99, false}, {100, true}, {99, true}, {1, true}} {
		if r.marke(f.zeit); r.JeEintrag != f.soll {
			t.Fatalf("Zeit %d: Marke %v", f.zeit, r.JeEintrag)
		}
	}
	if !r.kopie().JeEintrag {
		t.Error("die Kopie verliert die Marke")
	}
	// Ohne Eintraege keine Marke: Ein leeres Register sieht nach einem
	// Neustart sonst anders aus.
	for k := range r.Tote.alle() {
		r.Tote.loesche(k)
	}
	if r.marke(100); r.JeEintrag {
		t.Error("leeres Register mit Marke")
	}
	cs := NewChainState(t.TempDir() + "/marke.json")
	r.JeEintrag = true
	if err := qwtSetzen(t, cs, context.Background(), r); err == nil {
		t.Error("leeres Register mit Marke gesetzt")
	}

	// Lesen: das neue Format nur, wenn der Stichtag gesetzt ist, sonst keins.
	r = voll()
	r.marke(100)
	neu := r.kodiert()
	if g, err := quantenWRegisterLesen(neu); err != nil || !g.JeEintrag || g.kodiert() != neu {
		t.Fatalf("neues Format: %v", err)
	}
	if g, err := quantenWRegisterLesen(voll().kodiert()); err != nil || g.JeEintrag {
		t.Fatalf("altes Format: %v", err)
	}
	// 0 heisst "ohne Wurzel je Eintrag" und steht dann nicht da.
	for _, falsch := range []string{`"format":2`, `"format":-1`, `"format":0`, `"format":null`, `"format":"1"`, `"format":1.0`} {
		if _, err := quantenWRegisterLesen(strings.Replace(neu, `"format":1`, falsch, 1)); err == nil {
			t.Errorf("%s gelesen", falsch)
		}
	}
	if _, err := quantenWRegisterLesen(`{"format":1}`); err == nil {
		t.Error("leeres Register im neuen Format gelesen")
	}
	quantenWJeEintragAbOverride.Store(math.MaxInt64)
	if _, err := quantenWRegisterLesen(neu); err == nil {
		t.Error("neues Format gelesen, obwohl der Stichtag schlaeft")
	}
}

// Ein Register an allen Grenzen zugleich hat eine Zeile mehr als Eintraege:
// die des Stands. Auch sie passt unter die Zeilengrenze des Ladens.
func TestQuantenWWurzel_ZeilengrenzeMitStand(t *testing.T) {
	eintraege := 2*quantenWNotenHoechstens + 2*quantenWTokenHoechstens + quantenWToteHoechstens +
		quantenSPraepHoechstens + quantenSBestellHoechstens + quantenSLoseHoechstens +
		2*quantenSIPfandHoechstens + quantenS3VormerkungenHoechstens
	if quantenWZeilenHoechstens != eintraege+1 {
		t.Fatalf("Zeilengrenze %d, noetig %d", quantenWZeilenHoechstens, eintraege+1)
	}
}
