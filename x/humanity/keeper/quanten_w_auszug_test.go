package keeper

import (
	"fmt"
	"math"
	"math/rand"
	"slices"
	"sync"
	"testing"
)

// Der gemerkte Auszug je Fach sagt immer dasselbe wie ein Durchlauf ueber alle
// Eintraege -- auf jeder Kopie, auch wenn Original und Kopie sich danach
// verschieden aendern.
func TestQuantenWAuszug_WieGezaehlt(t *testing.T) {
	r := rand.New(rand.NewSource(11))
	name := func() string { return fmt.Sprintf("0x%040x", r.Intn(5)) }
	stellen := func() (int, string) { // klein, zu viele Stellen, ueber eine Leitung
		return []int{64, quantenSStellenHoechstens, quantenSStellenHoechstens + 1}[r.Intn(3)], []string{"", "", "aa"}[r.Intn(3)]
	}
	alle := []*quantenWRegister{neuesQuantenWRegister()}
	for schritt := range 6000 {
		reg, k := alle[r.Intn(len(alle))], karteK(r.Intn(60))
		switch r.Intn(12) {
		case 0:
			if n := reg.kopie(); len(alle) < 8 {
				alle = append(alle, n)
			} else {
				alle[r.Intn(len(alle))] = n
			}
		case 1:
			reg.Noten.setze(k, &quantenWEintrag{Anteile: r.Int63n(1000) + 1, Mensch: name()})
		case 2:
			n, pulse := stellen()
			reg.Token.setze(k, &quantenWSEintrag{token: &quantenSToken{N: n, Pulse: pulse}, Anteile: r.Int63n(1000) + 1, Mensch: name()})
		case 3:
			reg.Tote.setze(k, quantenWTot{Zeit: r.Int63n(1000) + 1, Ende: r.Int63n(1000), Mensch: name()})
		case 4, 5:
			reg.Lose.setze(k, []string{name(), name()})
		case 6:
			reg.Noten.loesche(k)
		case 7:
			reg.Token.loesche(k)
		case 8:
			reg.Tote.loesche(k)
		case 9:
			reg.Lose.loesche(k)
		case 10:
			n, pulse := stellen()
			reg.Nachweis.setze(k, &quantenSNachweis{Token: quantenWSTokenForm{N: n, Pulse: pulse, Mensch: name()}})
		case 11:
			reg.Nachweis.loesche(k)
		}
		if schritt%3 != 0 {
			continue
		}
		reg = alle[r.Intn(len(alle))]
		var summe int64
		zahl, grosse, imLos := map[string]int{}, map[string]int{}, map[string]int{}
		klein, gross := 0, 0
		platz := func(n int, pulse, mensch string) {
			if pulse == "" && n <= quantenSStellenHoechstens {
				klein++
				return
			}
			gross++
			grosse[mensch]++
		}
		for _, e := range reg.Noten.alle() {
			summe += e.Anteile
			zahl[e.Mensch]++
			grosse[e.Mensch]++
		}
		for _, e := range reg.Token.alle() {
			summe += e.Anteile
			zahl[e.Mensch]++
			platz(e.token.N, e.token.Pulse, e.Mensch)
		}
		for _, n := range reg.Nachweis.alle() {
			platz(n.Token.N, n.Token.Pulse, n.Token.Mensch)
		}
		for _, e := range reg.Tote.alle() {
			zahl[e.Mensch]++
		}
		if k, g := reg.belegt(); k != klein || g != gross {
			t.Fatalf("Schritt %d: %d kleine und %d grosse Plaetze, gezaehlt %d und %d", schritt, k, g, klein, gross)
		}
		for _, los := range reg.Lose.alle() {
			for _, x := range los {
				imLos[x]++
			}
		}
		aeltestes := int64(math.MaxInt64)
		for _, x := range reg.Tote.alle() {
			aeltestes = min(aeltestes, x.zuletzt())
		}
		if got := reg.summeAnteile(); got != summe {
			t.Fatalf("Schritt %d: Summe %d, gezaehlt %d", schritt, got, summe)
		}
		for i := range 5 {
			m := fmt.Sprintf("0x%040x", i)
			los := 0
			for _, a := range reg.Lose.auszuege(quantenSLoseAuszug) {
				los += a.namen[m]
			}
			if alle, g := reg.zahlVon(m); alle != zahl[m] || g != grosse[m] || los != imLos[m] {
				t.Fatalf("Schritt %d: %s zaehlt %d, %d und %d, gezaehlt %d, %d und %d", schritt, m, alle, g, los, zahl[m], grosse[m], imLos[m])
			}
		}
		got := int64(math.MaxInt64)
		for _, a := range reg.Tote.auszuege(quantenWToteAuszug) {
			got = min(got, a.aeltestes)
		}
		if got != aeltestes {
			t.Fatalf("Schritt %d: aeltestes %d, gezaehlt %d", schritt, got, aeltestes)
		}
	}
}

// Aufraeumen: genau die faelligen Toten gehen, mit ihrem Los, wenn kein
// Nachweis es braucht; ab dem Stichtag der Wurzel je Eintrag geht der Nachweis
// mit. Das Original bleibt, auch mit schon gemerktem Auszug.
func TestQuantenWAuszug_AufraeumenWieGezaehlt(t *testing.T) {
	wurzelJeEintragAb(t, 1) // stellt am Ende zurueck
	r := rand.New(rand.NewSource(12))
	for lauf := range 300 {
		jeEintrag := lauf%3 == 0
		if quantenWJeEintragAbOverride.Store(math.MaxInt64); jeEintrag {
			quantenWJeEintragAbOverride.Store(1)
		}
		alt := neuesQuantenWRegister()
		for i := range 40 {
			alt.Tote.setze(karteK(i), quantenWTot{Zeit: r.Int63n(100) + 1, Ende: r.Int63n(100)})
			alt.Lose.setze(karteK(i), []string{"a"})
			if i%5 == 0 {
				alt.Nachweis.setze(karteK(i), &quantenSNachweis{})
			}
		}
		if lauf%2 == 0 {
			quantenWToteAufraeumen(alt, 0) // nichts faellig, aber gemerkt
		}
		vorher, grenze := alt.kodiert(), r.Int63n(110)
		neu := alt.kopie()
		for i := range 5 {
			neu.Tote.setze(karteK(40+i), quantenWTot{Zeit: r.Int63n(100) + 1})
		}
		soll := neu.kopie()
		quantenWToteAufraeumen(neu, grenze+quantenWToteBehalten)
		for k, x := range soll.Tote.alle() {
			_, da := neu.Tote.lies(k)
			los, hatte, hat := neu.Lose.hole(k) != nil, soll.Nachweis.hole(k) != nil, neu.Nachweis.hole(k) != nil
			faellig := max(x.Zeit, x.Ende) < grenze
			bleibt := hatte && (!faellig || !jeEintrag)
			if da == faellig || hat != bleibt || (soll.Lose.hole(k) != nil && los != (!faellig || bleibt)) {
				t.Fatalf("Lauf %d, Grenze %d: %+v da=%v los=%v Nachweis vorher=%v, nachher=%v", lauf, grenze, x, da, los, hatte, hat)
			}
		}
		if alt.kodiert() != vorher {
			t.Fatal("das Original hat sich geaendert")
		}
	}
}

// Nach einer Aenderung wird nur ihr Fach neu gerechnet, die anderen kommen aus
// der vorigen Karte.
func TestQuantenWAuszug_NurDasGeaenderteFach(t *testing.T) {
	var a quantenWKarte[int]
	gerechnet := 0
	rechne := func(m map[string]int) *quantenWFachAuszug {
		gerechnet++
		return &quantenWFachAuszug{anteile: int64(len(m))}
	}
	zahl := func(c *quantenWKarte[int]) (n int) {
		for _, x := range c.auszuege(rechne) {
			n += int(x.anteile)
		}
		return n
	}
	for i := range 700 {
		a.setze(karteK(i), i)
	}
	if zahl(&a) != 700 || gerechnet != 7 {
		t.Fatalf("%d Faecher gerechnet, erwartet 7", gerechnet)
	}
	var b quantenWKarte[int]
	a.kopieIn(&b)
	b.setze(karteK(700), 700)
	if zahl(&b) != 701 || zahl(&a) != 700 || gerechnet != 8 {
		t.Errorf("Kopie: %d Faecher gerechnet, erwartet 8", gerechnet)
	}
	b.loesche(karteK(700)) // das Fach gehoert b schon
	if zahl(&b) != 700 || gerechnet != 9 {
		t.Errorf("eigenes Fach: %d Faecher gerechnet, erwartet 9", gerechnet)
	}
	for range b.auszuege(rechne) {
		break // ein abgebrochener Durchlauf endet
	}
}

// Viele Leser rechnen denselben Auszug zugleich (unter -race).
func TestQuantenWAuszug_LeserZugleich(t *testing.T) {
	reg := neuesQuantenWRegister()
	for i := range 300 {
		reg.Noten.setze(karteK(i), &quantenWEintrag{Anteile: 1, Mensch: "m"})
		reg.Lose.setze(karteK(i), []string{"m"})
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			n := reg.kopie()
			n.Noten.loesche(karteK(1))
			if alle, _ := reg.zahlVon("m"); reg.summeAnteile() != 300 || alle != 300 || n.summeAnteile() != 299 || !quantenSPraepGebunden(reg, "m", 0) {
				t.Error("Auszug falsch")
			}
		}()
	}
	wg.Wait()
}

// Gebunden: dieselbe Antwort wie ein Durchlauf ueber alle Lose, fuer laufende
// Token, Tote ohne Urteil und Tote vor und nach der Frist.
func TestQuantenWAuszug_GebundenWieGezaehlt(t *testing.T) {
	r := rand.New(rand.NewSource(13))
	for lauf := range 400 {
		reg := neuesQuantenWRegister()
		for i := range 30 {
			k := karteK(i)
			reg.Lose.setze(k, []string{fmt.Sprint(r.Intn(40)), fmt.Sprint(r.Intn(40))})
			switch r.Intn(6) {
			case 0:
				reg.Token.setze(k, &quantenWSEintrag{token: &quantenSToken{}, Anteile: 1})
			case 1:
				reg.Tote.setze(k, quantenWTot{Zeit: 1})
			default:
				reg.Tote.setze(k, quantenWTot{Zeit: 1, Ende: 1 + r.Int63n(3), Urteil: quantenWUrteilTot})
			}
		}
		zeit := quantenSNachweisFrist + r.Int63n(5)
		for x := range 40 {
			konto, soll := fmt.Sprint(x), false
			for k, los := range reg.Lose.alle() {
				d := reg.Tote.hole(k)
				soll = soll || slices.Contains(los, konto) && (reg.Token.hole(k) != nil || d.Urteil == "" || zeit <= d.Ende+quantenSNachweisFrist)
			}
			if got := quantenSPraepGebunden(reg, konto, zeit); got != soll {
				t.Fatalf("Lauf %d, Konto %s: gebunden=%v, gezaehlt %v", lauf, konto, got, soll)
			}
		}
	}
}

// Laufen die Summen ueber, bleibt die Summe am groessten Wert stehen, in einem
// Fach und ueber alle Faecher; sie wird nie negativ.
func TestQuantenWAuszug_SummeGesaettigt(t *testing.T) {
	for _, viele := range []int{1, 60} { // 60 Schluessel liegen in vielen Faechern
		for _, art := range []string{"Noten", "Token"} {
			reg := neuesQuantenWRegister()
			for i := range viele {
				if art == "Noten" {
					reg.Noten.setze(karteK(i), &quantenWEintrag{Anteile: math.MaxInt64 / 2, Mensch: "a"})
				} else {
					reg.Token.setze(karteK(i), &quantenWSEintrag{token: &quantenSToken{}, Anteile: math.MaxInt64 / 2, Mensch: "a"})
				}
			}
			soll := int64(math.MaxInt64)
			if viele == 1 {
				soll = math.MaxInt64 / 2
			}
			if got := reg.summeAnteile(); got != soll {
				t.Errorf("%d %s: Summe %d, erwartet %d", viele, art, got, soll)
			}
		}
	}
}
