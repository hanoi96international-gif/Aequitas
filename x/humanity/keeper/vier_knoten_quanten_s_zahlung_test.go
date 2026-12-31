package keeper

// Zahlen mit einem Token auf vier Knoten: die Validatoren messen, eine Inhaberin
// gibt aus, legt vor und legt offen -- ueber dieselben HTTP-Wege wie die App. Der
// Token hat die groesste erlaubte Zahl von Stellen; 3 von 4 Validatoren genuegen.

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/rand"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestVierKnotenQuantenSZahlung_RealDB(t *testing.T) { vierKnotenZahlen(t, false) }

// Ein Validator faellt nach der Vorlage aus: Die anderen drei zahlen trotzdem.
func TestVierKnotenQuantenSZahlungAusfall_RealDB(t *testing.T) { vierKnotenZahlen(t, true) }

func vierKnotenZahlen(t *testing.T, ausfall bool) {
	skipUnlessRealDBBenchEnv(t)
	if testing.Short() {
		t.Skip("laeuft in echter Zeit")
	}
	quantenWAbOverride.Store(nowUnix() - 86400)
	quantenWKNoteOverride.Store(quantenSZahlungStellen) // die Tabelle kennt 3 von 4 erst ab mehr Stellen
	t.Cleanup(func() { quantenWAbOverride.Store(0); quantenWKNoteOverride.Store(0) })
	zahlungAb(t, nowUnix()-60)
	wurzelJeEintragAb(t, nowUnix()-60)

	netz := neuesVierKnotenNetz(t)
	dienste := qsDiensteStarten(t, netz)
	inhaberin, laden := netz.sender[4], netz.sender[5]
	leiter := netz.warteAufLeiter(t, -1, 30*time.Second)
	folger := netz.ks[(leiter+1)%len(netz.ks)]
	var vs []QuantenSValidator
	for _, k := range netz.ks {
		vs = append(vs, QuantenSValidator{Adresse: k.addr, API: k.srv.URL})
	}
	adressen, netze, err := quantenSValidatorenPruefen(vs, 3)
	if err != nil {
		t.Fatal(err)
	}
	eigen, err := neuerQuantenSHTTP(folger.srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range append(netze, eigen) {
		h.klient = qwKlient
	}
	mehr := &quantenSMehrNetz{quantenSHTTP: eigen, validatoren: netze}
	ctx, halt := context.WithTimeout(context.Background(), 5*time.Minute)
	defer halt()
	unterschrieben := func(msg string) string { return personalSign(t, inhaberin.key, msg) }

	// Messen: jeder Validator seinen Abschnitt, zu den Basen der Inhaberin.
	const n, tol, wert, betrag = quantenSZahlungStellen, quantenWTolStandard, 5_000_000, 1_234_567
	r := rand.New(rand.NewSource(time.Now().UnixNano()))
	basen := QuantenSBasen{N: n}
	for i, d := range dienste {
		d.messquelleSetzen(&qsaMessung{r: rand.New(rand.NewSource(r.Int63()))})
		von, bis, _ := quantenSAbschnitt(n, len(dienste), i+1)
		y := make([]int, bis-von)
		for j := range y {
			y[j] = r.Intn(2)
		}
		basen.Basen = append(basen.Basen, qsBitsText(y))
	}
	runde := &quantenSRunde{n: n, v: len(adressen), t: 3, validatoren: adressen, ausgeber: inhaberin.addr, zeit: time.Now().Unix(), blaetter: make([][32]byte, n)}
	if err := runde.schluesselHolen(ctx, mehr); err != nil {
		t.Fatal(err)
	}
	zufall := fmt.Sprintf("%064x", r.Int63())
	runde.K = quantenSZahlungK(inhaberin.addr, zufall)
	K, x := runde.K, make([]int, n)
	var buendel, buendelSig [][]string
	for xi := 1; xi <= runde.v; xi++ {
		q := QuantenSAbschnittAnfrage{K: K, N: n, T: 3, Tol: tol, X: xi, Validatoren: adressen, Schluessel: runde.schl, Inhaberin: inhaberin.addr,
			InhaberinSchluessel: quantenSPubHex(inhaberin.key), Zeit: runde.zeit, Praeger: inhaberin.addr, Basen: basen.Basen[xi-1], ProbeArt: quantenSProbeKeine, KZufall: zufall}
		q.PraegerSig = unterschrieben(quantenSAbschnittAuftragNachricht(q))
		a, err := mehr.abschnitt(ctx, xi, q)
		if err != nil {
			t.Fatalf("Validator %d praepariert nicht: %v", xi, err)
		}
		xs, err := quantenSFuerInhaberinOeffnen(inhaberin.key, a.FuerInhaberin, K, a.Von, a.Bis)
		if err != nil {
			t.Fatal(err)
		}
		copy(x[a.Von:], xs)
		for i, h := range a.Blaetter {
			runde.blaetter[a.Von+i], _ = quantenWHex32(h)
		}
		buendel, buendelSig = append(buendel, a.Buendel), append(buendelSig, a.BuendelSig)
	}
	runde.wurzel = quantenWMerkleWurzel(runde.blaetter)
	aus := QuantenWAngaben{K: K, N: n, T: 3, Tol: tol, Wurzel: hex.EncodeToString(runde.wurzel[:]), Validatoren: adressen, Inhaber: inhaberin.addr, Deckung: wert, ProbeArt: quantenSProbeKeine, KZufall: zufall}
	for xi := 1; xi <= runde.v; xi++ {
		q := QuantenWBestaetigenAnfrage{K: K, N: n, T: 3, Tol: tol, X: xi, Wurzel: aus.Wurzel, Validatoren: adressen, Zeit: runde.zeit, Art: "s", Praeger: inhaberin.addr}
		for _, bl := range runde.blaetter {
			q.Blaetter = append(q.Blaetter, hex.EncodeToString(bl[:]))
		}
		for p := range buendel {
			q.Buendel, q.BuendelSig = append(q.Buendel, buendel[p][xi-1]), append(q.BuendelSig, buendelSig[p][xi-1])
		}
		q.PraegerSig = unterschrieben(quantenWDienstAuftrag(q))
		sig, err := mehr.bestaetigen(ctx, q)
		if err != nil {
			t.Fatalf("Validator %d bestaetigt nicht: %v", xi, err)
		}
		aus.Bestaetigungen = append(aus.Bestaetigungen, sig)
	}
	aus.WalletSig = unterschrieben(quantenWSAusgabeNachrichtArt(inhaberin.addr, K, n, 3, aus.Wurzel, adressen, nil, nil, inhaberin.addr, wert, runde.zeit, tol, quantenSProbeKeine))
	if err := eigen.einreichen(ctx, quantenWSAusgebenTxArt, inhaberin.addr, runde.zeit, aus); err != nil {
		t.Fatalf("Ausgabe: %v", err)
	}
	warten := func(was string, da func(cs *ChainState) bool) {
		t.Helper()
		for _, k := range netz.ks {
			for cs, _, _ := k.teile(); !k.aus.Load() && !da(cs); time.Sleep(100 * time.Millisecond) {
				if ctx.Err() != nil {
					t.Fatalf("%s: Knoten %d nicht", was, k.i)
				}
			}
		}
	}
	token := func(cs *ChainState) *quantenWSEintrag { return cs.quantenWJetzt().Token.hole(K) }
	warten("ausgegeben", func(cs *ChainState) bool { return token(cs) != nil })
	guthaben := func(a string) int64 {
		cs, _, _ := folger.teile()
		konto, ok := vierKonto(cs, a)
		if !ok {
			t.Fatalf("Konto %s fehlt", a)
		}
		return konto.Balance.Micro()
	}
	vorherL, vorherI := guthaben(laden.addr), guthaben(inhaberin.addr)

	// Vorlegen: Empfaenger, Betrag, Wechselgeld und die Bindung, sonst nichts.
	ys, xs, salz := strings.Join(basen.Basen, ""), qsBitsText(x), strings.Repeat("5a", 32)
	v := &quantenSVorlage{An: laden.addr, Betrag: betrag, Wechsel: inhaberin.addr, Beginn: time.Now().Unix()}
	v.Bindung = quantenSBindung(K, v, ys, xs, salz)
	vorgelegt := time.Now()
	if err := eigen.einreichen(ctx, quantenSVorlegenTxArt, "", v.Beginn, QuantenWAngaben{K: K, An: v.An, Betrag: v.Betrag, Wechsel: v.Wechsel,
		Bindung: v.Bindung, WalletSig: unterschrieben(quantenSVorlageNachricht(K, v))}); err != nil {
		t.Fatalf("Vorlage: %v", err)
	}

	// Der Validator, dem sie offenlegt: nicht der, der ausfaellt.
	an := netze[(leiter+1)%len(netze)]
	stand := func(methode, pfad string, roh []byte) (st QuantenSZahlungStand, err error) {
		code, body, err := an.anfrage(ctx, methode, pfad, roh)
		if err == nil && code != http.StatusOK {
			err = fmt.Errorf("HTTP %d: %s", code, quantenSFehlertext(body))
		}
		if err == nil {
			err = json.Unmarshal(body, &st)
		}
		return st, err
	}
	zahlung := "/api/quanten-w/validator/zahlung"
	for {
		if st, err := stand(http.MethodGet, zahlung+"?k="+K, nil); err == nil && st.Endgueltig {
			if st.Vorlage != v.Bindung || st.Offengelegt {
				t.Fatalf("Stand: %+v", st)
			}
			break
		}
		if ctx.Err() != nil {
			t.Fatal("die Vorlage wird nicht endgueltig")
		}
		time.Sleep(500 * time.Millisecond)
	}
	endgueltig := time.Now()
	if ausfall {
		weg := netz.ks[(leiter+2)%len(netz.ks)]
		weg.aus.Store(true)
		weg.anhalten()
	}
	roh, err := json.Marshal(QuantenSOffenlegungAnfrage{K: K, Y: ys, X: xs, Salz: salz})
	if err != nil {
		t.Fatal(err)
	}
	if st, err := stand(http.MethodPost, zahlung, roh); err != nil || !st.Offengelegt || st.Durchgefallen {
		t.Fatalf("Offenlegung: %+v, %v", st, err)
	}
	warten("bezahlt", func(cs *ChainState) bool { return token(cs) == nil })
	t.Logf("%d Stellen, 3 von 4: endgueltig nach %s, bezahlt nach weiteren %s", n, endgueltig.Sub(vorgelegt).Round(time.Second), time.Since(endgueltig).Round(time.Second))
	if l, i := guthaben(laden.addr)-vorherL, guthaben(inhaberin.addr)-vorherI; l != betrag || i != wert-betrag {
		t.Errorf("Laden +%d, Wechselgeld +%d", l, i)
	}
	warten("Tresore leer", func(cs *ChainState) bool { return len(cs.quantenWDienstJetzt().schluessel()) == 0 })
	netz.pruefeGleichstand(t, "nach einer Zahlung mit Quantengeld")
}
