package keeper

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// tokenZeile und nachweisZeile: der Eintrag zu w.p.K, wie er in der Tabelle steht.
func (w *qsWelt) kompaktZeile(art string) string {
	return w.cs.quantenWJetzt().form().zeilen()[quantenWZeile{art, w.p.K}]
}

func probeAlsListe(probe []int) string {
	roh, _ := json.Marshal(probe)
	return `"probe":` + string(roh)
}

func probeAlsFeld(probe []int, n int) string {
	menge := map[int]bool{}
	for _, i := range probe {
		menge[i] = true
	}
	return fmt.Sprintf(`"probe_feld":%q`, quantenWBitfeld(menge, n))
}

// Eine Anmeldung von vor dem Stichtag steht als Liste im Register. Die erste
// Transaktion danach, auch die eines anderen Tokens, schreibt sie als Bitfeld;
// offengelegt und eingeloest wird sie wie sonst.
func TestQuantenSKompakt_Umstellung(t *testing.T) {
	w := neueQsWelt(t, 128, 80)
	z := qwT0
	wurzelJeEintragAb(t, z+30)
	w.bereit(z)
	w.annehmen(w.anmeldenTx(w.stelle[0], 0, w.probe[0], w.vorlage(0, w.keys[w.anna])), z+10)
	liste, feld := probeAlsListe(w.probe[0]), probeAlsFeld(w.probe[0], 128)
	if s := w.kompaktZeile(quantenWArtTok); !strings.Contains(s, liste) || strings.Contains(s, "probe_feld") {
		t.Fatalf("vor dem Stichtag: %s", s)
	}
	p := w.p
	w.annehmen(w.menschNote(1), z+30)
	w.p = p
	s := w.kompaktZeile(quantenWArtTok)
	if !strings.Contains(s, feld) || strings.Contains(s, `"probe":`) {
		t.Fatalf("ab dem Stichtag: %s", s)
	}
	gelesen, err := quantenWRegisterLesen(w.cs.quantenWJetzt().kodiert())
	if err != nil || gelesen.kodiert() != w.cs.quantenWJetzt().kodiert() {
		t.Fatalf("gelesen und wieder geschrieben: %v", err)
	}
	if g := w.offenlegenAlle(0, z+40); g.Urteil != "echt" || g.WertAn != w.stelle[0] {
		t.Fatalf("Einloesen: %+v", g)
	}
}

// Dasselbe fuer die Anmeldung im Nachweis einer Faelschung.
func TestQuantenSKompakt_Nachweis(t *testing.T) {
	wurzelJeEintragAb(t, qwT0+1_000_000)
	w, _ := neueFwWelt(t, true)
	z := w.fwEnde() + 100
	wurzelJeEintragAb(t, z+30)
	w.annehmen(w.fwAnmeldenTx(w.stelle[1], 1, w.p.bits, w.anna), z)
	liste, feld := probeAlsListe(w.probe[1]), probeAlsFeld(w.probe[1], w.p.n)
	if s := w.kompaktZeile(quantenWArtNachweis); !strings.Contains(s, liste) || strings.Contains(s, "probe_feld") {
		t.Fatalf("vor dem Stichtag: %s", s)
	}
	p := w.p
	w.annehmen(w.menschNote(1), z+30)
	w.p = p
	if s := w.kompaktZeile(quantenWArtNachweis); !strings.Contains(s, feld) || strings.Contains(s, `"probe":`) {
		t.Fatalf("ab dem Stichtag: %s", s)
	}
	gut := w.cs.quantenWJetzt().kodiert()
	if r, err := quantenWRegisterLesen(gut); err != nil || r.kodiert() != gut {
		t.Fatalf("gelesen und wieder geschrieben: %v", err)
	}
	for name, s := range map[string]string{
		"als Liste": strings.Replace(gut, feld, liste, 1),
		"ohne":      strings.Replace(gut, ","+feld, "", 1),
	} {
		if s == gut {
			t.Errorf("%s: nichts geaendert", name)
		} else if _, err := quantenWRegisterLesen(s); err == nil {
			t.Errorf("%s: angenommen", name)
		}
	}
	// Auch hier gilt die Grenze der Stellen, wenn der Token einen Menschen traegt.
	for mensch, soll := range map[string]bool{"": true, w.bert: false} {
		reg := w.cs.quantenWJetzt().kopie()
		n := *reg.Nachweis.hole(w.p.K)
		n.Token.N, n.Token.Mensch, n.Token.Anmeldung = quantenSStellenHoechstens+8, mensch, nil
		n.Token.D = strings.Repeat("00", n.Token.N/8)
		reg.Nachweis.setze(w.p.K, &n)
		if _, err := quantenWRegisterLesen(reg.kodiert()); (err == nil) != soll {
			t.Errorf("Nachweis mit %d Stellen, Mensch %q: %v", n.Token.N, mensch, err)
		}
	}
	if g := w.fwOffenlegenAlle(z + 40); g.Urteil != quantenSUrteilFaelschung {
		t.Fatalf("Nachweis: %+v", g)
	}
}

// In jedem Format gilt nur eine Form, und das Bitfeld nur kanonisch.
func TestQuantenSKompakt_FormStreng(t *testing.T) {
	for _, neu := range []bool{false, true} {
		w := neueQsWelt(t, 124, 80)
		if neu {
			wurzelJeEintragAb(t, 1)
		} else {
			wurzelJeEintragAb(t, qwT0+1_000_000)
		}
		w.bereit(qwT0)
		w.annehmen(w.anmeldenTx(w.stelle[0], 0, w.probe[0], w.vorlage(0, w.keys[w.anna])), qwT0+10)
		gut := w.cs.quantenWJetzt().kodiert()
		if r, err := quantenWRegisterLesen(gut); err != nil || r.kodiert() != gut {
			t.Fatalf("neu %v: gelesen und wieder geschrieben: %v", neu, err)
		}
		liste, feld := probeAlsListe(w.probe[0]), probeAlsFeld(w.probe[0], 124)
		ist, andere := liste, feld
		if neu {
			ist, andere = feld, liste
		}
		faelle := map[string]string{
			"die andere Form": andere,
			"beide":           feld + "," + liste,
			"leere Liste":     `"probe":[]`,
			"leeres Feld":     `"probe_feld":""`,
			"beide leer":      `"probe":[],"probe_feld":""`,
		}
		if neu {
			hexa := strings.TrimSuffix(strings.TrimPrefix(feld, `"probe_feld":"`), `"`)
			faelle["ein Byte zu lang"] = `"probe_feld":"` + hexa + `00"`
			faelle["ein Byte zu kurz"] = `"probe_feld":"` + hexa[:len(hexa)-2] + `"`
			faelle["Bit ab n"] = `"probe_feld":"` + hexa[:len(hexa)-2] + `f0"`
			faelle["grosse Buchstaben"] = `"probe_feld":"` + strings.ToUpper(hexa) + `"`
			faelle["nicht hexadezimal"] = `"probe_feld":"` + strings.Repeat("zz", len(hexa)/2) + `"`
			faelle["andere Stichprobe"] = probeAlsFeld(w.probe[1], 124)
		}
		for name, f := range faelle {
			if s := strings.Replace(gut, ist, f, 1); s == gut {
				t.Errorf("neu %v, %s: nichts geaendert", neu, name)
			} else if _, err := quantenWRegisterLesen(s); err == nil {
				t.Errorf("neu %v, %s: angenommen", neu, name)
			}
		}
	}
}

// Gelesen steht die Stichprobe nur als Liste im Speicher, und ein kaputtes
// Bitfeld faellt schon beim Umrechnen auf, nicht erst an der Unterschrift.
func TestQuantenSKompakt_Ausfuehrlich(t *testing.T) {
	voll := &quantenWSAnmeldungForm{Probe: []int{0, 9, 11}, X: "01", Zeit: 7}
	k := voll.kompakt(12)
	if k.Probe != nil || k.ProbeFeld != "010a" || !slices.Equal(voll.Probe, []int{0, 9, 11}) {
		t.Fatalf("kompakt: %+v aus %+v", k, voll)
	}
	if z, err := k.ausfuehrlich(12, true); err != nil || !reflect.DeepEqual(z, voll) {
		t.Fatalf("und zurueck: %+v, %v", z, err)
	}
	for _, feld := range []string{"010a00", "01", "011a", "010A", "zzzz", "0000"} {
		if z, err := (&quantenWSAnmeldungForm{ProbeFeld: feld}).ausfuehrlich(12, true); err == nil {
			t.Errorf("Bitfeld %q angenommen: %+v", feld, z)
		}
	}
	// Angriff: ein riesiges n mit passend langem Bitfeld. Die Liste dazu braeuchte
	// ein Vielfaches der Eingabe an Speicher; sie entsteht gar nicht erst.
	for n, gut := range map[int]bool{0: false, 1: false, 2: true, quantenWNMax: true, quantenWNMax + 1: false, 1 << 22: false} {
		a := &quantenWSAnmeldungForm{ProbeFeld: quantenWBitfeld(map[int]bool{0: true}, max(n, 1))}
		if _, err := a.ausfuehrlich(n, true); (err == nil) != gut {
			t.Errorf("n = %d: %v", n, err)
		}
	}
}

// Die Grenze der Stellen gilt fuer neue Token ab dem Stichtag. Groessere von
// vorher bleiben lesbar; einer mit einem Menschen konnte so nicht entstehen.
func TestQuantenSKompakt_Stellen(t *testing.T) {
	z := qwT0
	wurzelJeEintragAb(t, z+30)
	zuViele := quantenSStellenHoechstens + 1
	w := neueQsWelt(t, zuViele, 24)
	tx := w.ausgebenTx(z, 2_000_000)
	if r := w.regel(tx, z+30); r != "quanten_w_form" {
		t.Fatalf("ab dem Stichtag mit %d Stellen: %q", zuViele, r)
	}
	w.annehmenIm(tx, z+29, z+29)
	alt := w.p.K
	w.annehmen(w.menschNote(1), z+30)
	reg := w.cs.quantenWJetzt()
	gut := reg.kodiert()
	if r, err := quantenWRegisterLesen(gut); err != nil || r.Token.hole(alt).token.N != zuViele {
		t.Fatalf("der Token von vorher: %v", err)
	}
	// Einmal umgestellt, gilt die Grenze auch fuer eine Buchzeit davor.
	if r := w.regel(w.menschToken(1), z+29); r != "quanten_w_form" {
		t.Errorf("umgestellt, Buchzeit vor dem Stichtag, %d Stellen: %q", zuViele, r)
	}
	mit := *reg.Token.hole(alt)
	mit.Mensch = w.bert
	reg = reg.kopie()
	reg.Token.setze(alt, &mit)
	if _, err := quantenWRegisterLesen(reg.kodiert()); err == nil || !strings.Contains(err.Error(), "Stellen") {
		t.Errorf("mit Menschen und %d Stellen: %v", zuViele, err)
	}
	if quantenSZuVieleStellen(quantenWNMax, true) || !quantenSZuVieleStellen(zuViele, false) || quantenSZuVieleStellen(quantenSStellenHoechstens, false) {
		t.Error("Grenze der Stellen")
	}
	an := neueQsWelt(t, quantenSStellenHoechstens, 24)
	an.annehmen(an.ausgebenTx(z, 2_000_000), z+30)
}

// Ein Token ueber eine Leitung (Weg C) darf auch im neuen Format mehr als
// quantenSStellenHoechstens Stellen haben: beim Ausgeben und beim Lesen des
// Registers, auch mit angemeldeter Stichprobe.
func TestQuantenSKompakt_LeitungMehrStellen(t *testing.T) {
	wurzelJeEintragAb(t, 1)
	w := neueS3AWelt(t)
	z := w.z + quantenS3ZiehAbstand + 100
	w.bisAngemeldet(z, 0)
	tok, reg := w.token(w.cs), w.cs.quantenWJetzt()
	e := reg.Token.hole(w.p.K)
	if tok == nil || tok.N <= quantenSStellenHoechstens || tok.Pulse == "" || e.Mensch == "" || !reg.JeEintrag {
		t.Fatalf("Vorbedingung: Token %+v, neues Format %v", tok, reg.JeEintrag)
	}
	kodiert := reg.kodiert()
	r, err := quantenWRegisterLesen(kodiert)
	if err != nil {
		t.Fatalf("Token ueber eine Leitung mit %d Stellen: %v", tok.N, err)
	}
	if r.kodiert() != kodiert || !reflect.DeepEqual(r.Token.hole(w.p.K).token.Anmeldung.Probe, tok.Anmeldung.Probe) {
		t.Fatal("gelesen steht etwas anderes im Register")
	}
}
