package keeper

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// OFFEN Nr. 163: Vor der Weiterleitung zaehlte handleRPC die Posten eines
// Buendels mit einer Textsuche nach dem ueblichen Schluessel. Anders
// geschriebene Schluessel zaehlten nicht, und die Grenze je Adresse griff zu spaet.

func TestRpcPostenZahl(t *testing.T) {
	p := `{"method":"x","params":["a,b",[1,2],{"c":3}]}`
	for body, erwartet := range map[string]int{
		``:                            1,
		p:                             1,
		`[]`:                          1,
		`[` + p + `]`:                 1,
		`[` + p + `,` + p + `]`:       2,
		"[ " + p + " ,\n" + p + "]\n": 2,
		`[{"METHOD":"x"},{"m\u0065thod":"x"},{}]`:      3,
		`[{"id":"\",\"","method":"x"},{"id":"\\"},{}]`: 3,
		`["\",\",",1]`:           2,
		`[7,"a,b",null,[1,2,3]]`: 4,
		`[` + strings.Repeat(p+`,`, rpcMaxBuendel-1) + p + `]`: rpcMaxBuendel,
		`[` + strings.Repeat(p+`,`, rpcMaxBuendel) + p + `]`:   rpcMaxBuendel + 1,
		// Ueber der Grenze hoert das Zaehlen auf.
		`[` + strings.Repeat(`7,`, 100000) + `7]`: rpcMaxBuendel + 1,
	} {
		if n := rpcPostenZahl([]byte(body)); n != erwartet {
			t.Errorf("%.60q: %d Posten, erwartet %d", body, n, erwartet)
		}
	}
}

// Fuer jede Liste, die encoding/json liest, zaehlt rpcPostenZahl dasselbe.
func FuzzRpcPostenZahl(f *testing.F) {
	for _, s := range []string{`[]`, `[{}]`, `[{"a":"\\"},{"b":"\""}]`, `[[1,[2,3]],"],[",{"x":{"y":[1,2]}}]`, "[1 ,\t2]", `["\u0022,",1]`, `[1,2`, `[]]`} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, body []byte) {
		if len(body) == 0 || body[0] != '[' {
			return
		}
		var posten []json.RawMessage
		if json.Unmarshal(body, &posten) != nil {
			return
		}
		if n, erwartet := rpcPostenZahl(body), min(max(len(posten), 1), rpcMaxBuendel+1); n != erwartet {
			t.Fatalf("%q: %d Posten, encoding/json liest %d", body, n, len(posten))
		}
	})
}

// folgerMitLeiter: ein Folger vor einem Leiter, der jede Anfrage beantwortet und
// ihre Posten zaehlt.
func folgerMitLeiter(t *testing.T, ip string) (rufe func(body string) string, posten *atomic.Int64) {
	t.Helper()
	posten = &atomic.Int64{}
	leiter := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var alle []json.RawMessage
		if json.Unmarshal(body, &alle) != nil {
			alle = make([]json.RawMessage, 1)
		}
		posten.Add(int64(len(alle)))
		io.WriteString(w, "vom Leiter")
	}))
	t.Cleanup(leiter.Close)
	rpcRateLimit.Delete(ip)
	t.Cleanup(func() { rpcRateLimit.Delete(ip) })
	_, cs := zumLeiterMitLeiter(t, leiter.URL, nil)
	srv := NewEVMRPCServer(&BlockDAG{state: cs}, cs)
	return func(body string) string {
		req := httptest.NewRequest("POST", "/rpc", strings.NewReader(body))
		req.RemoteAddr = ip + ":1234"
		rec := httptest.NewRecorder()
		srv.handleRPC(rec, req)
		return rec.Body.String()
	}, posten
}

// Missbrauch: Gleich wie die Schluessel geschrieben sind, erreichen den Leiter in
// einem Fenster hoechstens rpcRateLimitMax Posten von einer Adresse.
func TestRatenbegrenzung_VorWeiterleitungJePosten(t *testing.T) {
	for _, schluessel := range []string{`method`, `Method`, `m\u0065thod`} {
		t.Run(schluessel, func(t *testing.T) {
			rufe, posten := folgerMitLeiter(t, "203.0.113.163")
			p := fmt.Sprintf(`{"id":1,"%s":"eth_getTransactionCount","params":["%s","pending"]}`, schluessel, testRecipientHex)
			buendel := "[" + strings.Repeat(p+",", 39) + p + "]"
			for i := 0; i < 20; i++ {
				rufe(buendel)
			}
			if n := posten.Load(); n != int64(rpcRateLimitMax/40*40) {
				t.Fatalf("%d Posten beim Leiter, Grenze %d", n, rpcRateLimitMax)
			}
		})
	}
}

// Missbrauch: Wer seine Grenze erreicht hat, kostet diesen Knoten keine
// Signatur-Wiederherstellung mehr. Die Ablehnung bleibt je Posten mit id.
func TestRatenbegrenzung_ErreichtKostetKeineWiederherstellung(t *testing.T) {
	const ip = "203.0.113.164"
	rufe, posten := folgerMitLeiter(t, ip)
	raw, _ := signedRawHex(t, 0, testRecipientHex)
	buendel := "[" + ueberweisungsAnfrage(`1`, raw) + "," + ueberweisungsAnfrage(`2`, raw) + "]"
	if a := rufe(buendel); a != "vom Leiter" || posten.Load() != 2 {
		t.Fatalf("unter der Grenze: %q, %d Posten beim Leiter", a, posten.Load())
	}
	for !rpcRateLimitErreicht(ip) {
		rpcRateLimited(ip)
	}
	vorher := absenderTreffer.Load() + absenderVerfehlt.Load()
	var antworten []rpcTestAntwort
	roh := rufe(buendel)
	if err := json.Unmarshal([]byte(roh), &antworten); err != nil || len(antworten) != 2 {
		t.Fatalf("%v: %s", err, roh)
	}
	for i, a := range antworten {
		if a.Error.Code != -32005 || a.ID != float64(i+1) {
			t.Errorf("Posten %d: %+v", i, a)
		}
	}
	if n := absenderTreffer.Load() + absenderVerfehlt.Load() - vorher; n != 0 || posten.Load() != 2 {
		t.Fatalf("%d Wiederherstellungen, %d Posten beim Leiter", n, posten.Load())
	}
}

// Missbrauch: Laeuft das Fenster zwischen der Vorabfrage und dem Zaehlen ab,
// lehnt der Folger trotzdem ab, statt aus seinem eigenen Stand zu antworten. Jeder
// Posten zaehlt im neuen Fenster.
func TestRatenbegrenzung_FensterendeWaehrendDerAnfrage(t *testing.T) {
	const ip = "203.0.113.168"
	rufe, posten := folgerMitLeiter(t, ip)
	p := fmt.Sprintf(`{"id":1,"method":"eth_getTransactionCount","params":["%s","pending"]}`, testRecipientHex)
	defer func() { rpcUhr = time.Now }()
	for _, fall := range []struct {
		name, body string
		zahl       int
	}{{"Buendel", "[" + p + "," + p + "," + p + "]", 3}, {"einzeln", p, 1}} {
		rpcUhr = time.Now
		rpcRateLimit.Delete(ip)
		for !rpcRateLimitErreicht(ip) {
			rpcRateLimited(ip)
		}
		// Die Vorabfrage liest die Uhr als Erste; danach ist das Fenster vorbei.
		gelesen := 0
		rpcUhr = func() time.Time {
			if gelesen++; gelesen == 1 {
				return time.Now()
			}
			return time.Now().Add(2 * rpcRateLimitWindow)
		}
		a := rufe(fall.body)
		if strings.Count(a, "rate limited") != fall.zahl || strings.Contains(a, `"result"`) || posten.Load() != 0 {
			t.Fatalf("%s: %d Posten beim Leiter, Antwort %.300s", fall.name, posten.Load(), a)
		}
		v, _ := rpcRateLimit.Load(ip)
		if n := v.(*rpcRateLimitEntry).count; n != fall.zahl {
			t.Fatalf("%s: %d im neuen Fenster gezaehlt, erwartet %d", fall.name, n, fall.zahl)
		}
	}
}

// rpcRateLimitErreicht sagt voraus, was rpcRateLimited gleich antwortet, und
// zaehlt selbst nicht. Ist das Fenster vorbei, ist die Grenze nicht erreicht.
func TestRpcRateLimitErreicht(t *testing.T) {
	const ip = "203.0.113.165"
	rpcRateLimit.Delete(ip)
	defer rpcRateLimit.Delete(ip)
	for i := 0; i < rpcRateLimitMax+2; i++ {
		erreicht := rpcRateLimitErreicht(ip)
		if erreicht != rpcRateLimitErreicht(ip) || rpcRateLimited(ip) != erreicht {
			t.Fatalf("Anfrage %d: erreicht=%v stimmt nicht mit rpcRateLimited ueberein", i+1, erreicht)
		}
	}
	v, _ := rpcRateLimit.Load(ip)
	e := v.(*rpcRateLimitEntry)
	e.mu.Lock()
	e.windowStart = time.Now().Add(-2 * rpcRateLimitWindow)
	e.mu.Unlock()
	if rpcRateLimitErreicht(ip) || rpcRateLimited(ip) {
		t.Fatal("nach dem Fenster gilt die alte Grenze noch")
	}
}

// Missbrauch: Ein Buendel ueber der Grenze geht nicht an den Leiter und bekommt
// eine einzige Antwort, auch bei voller Warteschlange.
func TestWeiterleitung_UebergrossesBuendelBleibtHier(t *testing.T) {
	for _, voll := range []bool{false, true} {
		t.Run(fmt.Sprintf("voll=%v", voll), func(t *testing.T) {
			if voll {
				t.Setenv(inflightGrenzeEnv, "100")
				inflightZuruecksetzen()
				defer inflightZuruecksetzen()
				inflightAktuell.Store(100)
			}
			rufe, posten := folgerMitLeiter(t, "203.0.113.166")
			raw, _ := signedRawHex(t, 0, testRecipientHex)
			a := rufe("[" + strings.Repeat(ueberweisungsAnfrage(`1`, raw)+",", rpcMaxBuendel) + ueberweisungsAnfrage(`1`, raw) + "]")
			if !strings.Contains(a, "batch too large") || len(a) > 200 || posten.Load() != 0 {
				t.Fatalf("%d Posten beim Leiter, Antwort %.200s", posten.Load(), a)
			}
		})
	}
}

// Eine Liste mit Leerraum davor zaehlt als einer: Jeder Knoten lehnt sie als
// Ganzes ab, ohne einen Posten zu bearbeiten.
func TestRPC_ListeNachLeerraumWirdAbgelehnt(t *testing.T) {
	p := fmt.Sprintf(`{"id":1,"method":"eth_getTransactionCount","params":["%s","pending"]}`, testRecipientHex)
	body := " [" + p + "," + p + "]"
	if n := rpcPostenZahl([]byte(body)); n != 1 {
		t.Fatalf("%d Posten", n)
	}
	_, cs := zumLeiterMitLeiter(t, "", nil)
	rec := httptest.NewRecorder()
	NewEVMRPCServer(&BlockDAG{state: cs}, cs).handleRPC(rec, httptest.NewRequest("POST", "/rpc", strings.NewReader(body)))
	var a rpcTestAntwort
	if err := json.Unmarshal(rec.Body.Bytes(), &a); err != nil || a.Error.Code != -32700 {
		t.Fatalf("%v: %s", err, rec.Body)
	}
}

// Ein volles Buendel geht weiter an den Leiter. Wer von der Grenze freigestellt
// ist (Validatoren leiten fuer viele Menschen weiter), bleibt es auch hier.
func TestWeiterleitung_VollesBuendelUndFreigestellteAbsender(t *testing.T) {
	const ip = "203.0.113.167"
	alt := rpcRateLimitFreiListe.Load()
	defer rpcRateLimitFreiListe.Store(alt)
	rufe, posten := folgerMitLeiter(t, ip)
	p := fmt.Sprintf(`{"id":1,"method":"eth_getTransactionCount","params":["%s","pending"]}`, testRecipientHex)
	buendel := "[" + strings.Repeat(p+",", rpcMaxBuendel-1) + p + "]"
	if a := rufe(buendel); a != "vom Leiter" || posten.Load() != rpcMaxBuendel {
		t.Fatalf("volles Buendel: %.200q, %d Posten beim Leiter", a, posten.Load())
	}
	for !rpcRateLimitErreicht(ip) {
		rpcRateLimited(ip)
	}
	rpcRateLimitFreiErgaenzen([]string{ip})
	if a := rufe(buendel); a != "vom Leiter" || posten.Load() != 2*rpcMaxBuendel {
		t.Fatalf("freigestellt: %.200q, %d Posten beim Leiter", a, posten.Load())
	}
}

func BenchmarkRpcPostenZahl(b *testing.B) {
	p := ueberweisungsAnfrage(`1`, "0x"+strings.Repeat("ab", 110))
	body := []byte("[" + strings.Repeat(p+",", rpcMaxBuendel-1) + p + "]")
	b.SetBytes(int64(len(body)))
	for i := 0; i < b.N; i++ {
		rpcPostenZahl(body)
	}
}
