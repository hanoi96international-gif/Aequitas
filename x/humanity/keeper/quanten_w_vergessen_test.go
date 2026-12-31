package keeper

import (
	"context"
	"math"
	"reflect"
	"strings"
	"testing"
)

// Ein vergessenes K kommt nicht wieder (quanten_w_vergessen.go).

// MISSBRAUCH: Ein bisheriger Token ist beendet und vergessen. Wer seine Bloecke weit
// genug zurueckdatiert, reicht dieselbe Ausgabe noch einmal ein.
func TestQuantenWVergessen_BisherigeToken(t *testing.T) {
	w := ablaufWelt(t)
	erste := w.menschToken(1)
	w.annehmen(erste, qwT0+1)
	ende := qwT0 + 50
	w.fwSetzen(func(r *quantenWRegister) {
		r.Token.loesche(erste.QuantenW.K)
		r.toteMerken(erste.QuantenW.K, pfNBert, qwT0, ende, quantenWUrteilEingeloest)
	})
	if r := w.regel(erste, qwT0+2); r != "quanten_w_doppelt" {
		t.Fatalf("noch gemerkt: %q", r)
	}
	aufraeumen := func(zeit int64) {
		w.fwSetzen(func(r *quantenWRegister) { quantenWToteAufraeumen(r, zeit); r.marke(zeit) })
	}
	aufraeumen(ende + quantenWToteBehalten)
	if v := w.cs.quantenWJetzt().Vergessen; v != (quantenWVergessen{}) {
		t.Fatalf("zu frueh vergessen: %+v", v)
	}
	aufraeumen(ende + quantenWToteBehalten + 1)
	reg := w.cs.quantenWJetzt()
	if reg.Tote.zahl() != 0 || reg.Vergessen != (quantenWVergessen{Sonst: qwT0}) || reg.leer() || !reg.JeEintrag {
		t.Fatalf("nicht vergessen: %+v", reg.Vergessen)
	}
	if r := w.regel(erste, qwT0+2); r != "quanten_w_zeit" {
		t.Errorf("dieselbe Ausgabe noch einmal, zurueckdatiert: %q", r)
	}
	if err := w.nachspielen(func() Transaction { tx := erste; tx.BuchAt = qwT0 + 2; return tx }(), qwT0+3); err == nil || !strings.Contains(err.Error(), "vergessen") {
		t.Errorf("in einem Block: %v", err)
	}
}

// Im bisherigen Format steht die Zeile nie: Ein Register mit ihr liesse sich nach
// einem Neustart nicht mehr lesen.
func TestQuantenWVergessen_BisherigesFormat(t *testing.T) {
	wurzelJeEintragAb(t, math.MaxInt64)
	reg := neuesQuantenWRegister()
	reg.toteMerken(strings.Repeat("ab", 32), "", qwT0, qwT0+50, quantenWUrteilEingeloest)
	zeit := qwT0 + 51 + quantenWToteBehalten
	if reg.neuesFormat(zeit) {
		t.Fatal("schon das neue Format")
	}
	quantenWToteAufraeumen(reg, zeit)
	if reg.Tote.zahl() != 0 || reg.Vergessen != (quantenWVergessen{}) || !reg.leer() {
		t.Errorf("tot: %d, vergessen: %+v", reg.Tote.zahl(), reg.Vergessen)
	}
}

func TestQuantenWVergessen_JeArt(t *testing.T) {
	zahlungWelt(t)
	zahlungAb(t, 100)
	K := quantenSZahlungKVorn + strings.Repeat("0", 56)
	var v quantenWVergessen
	for _, f := range []struct {
		K    string
		zeit int64
		soll quantenWVergessen
	}{
		{strings.Repeat("ab", 32), 500, quantenWVergessen{Sonst: 500}},
		{strings.Repeat("ab", 32), 400, quantenWVergessen{Sonst: 500}}, // die juengste zaehlt
		{K, 700, quantenWVergessen{Sonst: 500, Zahlung: 700}},
		{K, 600, quantenWVergessen{Sonst: 500, Zahlung: 700}},
		{K, 99, quantenWVergessen{Sonst: 500, Zahlung: 700}}, // vor dem Stichtag ein bisheriger
	} {
		if v.merken(f.K, f.zeit); v != f.soll {
			t.Fatalf("%s um %d: %+v", f.K[:8], f.zeit, v)
		}
	}
	zahlung, sonst := &QuantenWAngaben{K: K, ProbeArt: quantenSProbeKeine}, &QuantenWAngaben{K: K}
	for _, f := range []struct {
		art    string
		q      *QuantenWAngaben
		grenze int64 // so jung ist zu alt; 0: nie
	}{
		{quantenWSAusgebenTxArt, zahlung, 700}, {quantenWSAusgebenTxArt, sonst, 500}, {quantenWPraegenTxArt, sonst, 500},
		{quantenSBestellenTxArt, sonst, 500}, {quantenS3VormerkenTxArt, sonst, 500},
		{quantenWAnfrageTxArt, sonst, 0}, {quantenSVorlegenTxArt, sonst, 0}, {quantenWAblaufTxArt, sonst, 0},
	} {
		for _, zeit := range []int64{0, 1, 500, 501, 700, 701} {
			if got := v.zuAlt(&Transaction{Type: f.art, DistributionAt: zeit, QuantenW: f.q}); got != (f.grenze > 0 && zeit <= f.grenze) {
				t.Errorf("%s um %d: %v", f.art, zeit, got)
			}
		}
	}
	if (quantenWVergessen{}).zuAlt(&Transaction{Type: quantenWPraegenTxArt, DistributionAt: 1, QuantenW: sonst}) {
		t.Error("ohne Vergessenes zu alt")
	}
}

// MISSBRAUCH: Ein Peer liefert vergessene Zeiten, die so nie im Register stehen.
func TestQuantenWVergessen_RegisterLesen(t *testing.T) {
	zahlungWelt(t)
	r := neuesQuantenWRegister()
	r.JeEintrag, r.Vergessen = true, quantenWVergessen{Sonst: 5, Zahlung: 7}
	gut := r.kodiert()
	zeile := `{"k":"` + quantenWVergessenK + `","sonst":5,"zahlung":7}`
	if gut != `{"format":1,"vergessen":[`+zeile+`]}` {
		t.Fatalf("kodiert: %s", gut)
	}
	if n, err := quantenWRegisterLesen(gut); err != nil || n.Vergessen != r.Vergessen || n.kodiert() != gut || n.kopie().Vergessen != r.Vergessen {
		t.Fatalf("nicht gleich zurueckgelesen: %v", err)
	}
	for name, s := range map[string]string{
		"altes Format":    strings.Replace(gut, `"format":1,`, "", 1),
		"zwei Zeilen":     strings.Replace(gut, zeile, zeile+","+zeile, 1),
		"anderes K":       strings.Replace(gut, `"k":"0`, `"k":"1`, 1),
		"negativ":         strings.Replace(gut, `:5`, `:-5`, 1),
		"negativ zahlung": strings.Replace(gut, `:7`, `:-7`, 1),
		"nichts":          strings.NewReplacer(`:5`, `:0`, `:7`, `:0`).Replace(gut),
		"leere Liste":     `{"format":1,"vergessen":[]}`,
	} {
		if _, err := quantenWRegisterLesen(s); err == nil {
			t.Errorf("%s: angenommen", name)
		}
	}
}

// Mit Datenbank: Die vergessenen Zeiten ueberstehen einen Neustart, auch wenn sonst
// nichts mehr im Register steht.
func TestQuantenWVergessen_Neustart_RealDB(t *testing.T) {
	truncateDistTestTables(t)
	zahlungWelt(t)
	cs := testKnoten(t, "unused-quanten-w-vergessen-realdb-test.json")
	if !cs.useDB {
		t.Fatal("erwartet eine echte PostgreSQL-Verbindung")
	}
	for _, v := range []quantenWVergessen{{Zahlung: 7}, {Sonst: 5, Zahlung: 9}} {
		r := cs.quantenWJetzt().kopie()
		r.JeEintrag, r.Vergessen = true, v
		if err := qwtSetzen(t, cs, context.Background(), r); err != nil {
			t.Fatal(err)
		}
		wieder := testKnoten(t, "unused-quanten-w-vergessen-realdb-test-2.json")
		if got := wieder.quantenWJetzt(); got.Vergessen != v || wieder.quantenWWurzel() != cs.quantenWWurzel() || !reflect.DeepEqual(got.form(), r.form()) {
			t.Errorf("nach dem Neustart: %+v statt %+v", got.Vergessen, v)
		}
	}
}
