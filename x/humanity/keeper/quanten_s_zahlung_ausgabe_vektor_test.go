package keeper

import (
	"bytes"
	"crypto/ecdsa"
	"encoding/hex"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/crypto"
)

// PRUEFVEKTOR: AUSGABE EINES TOKENS FUER ZAHLUNGEN (ProbeArt 3).
//
// testdata/quanten_s_zahlung_ausgabe_vektor.json entsteht hier, mit dem Code des
// Knotens: Auftrag an einen Validator, was dieser ueber seine Antwort und ueber die
// Ausgabe unterschreibt, und die Angaben der Transaktion. Die App baut daraus mit
// ihrem Code (lib/quantenSZahlAusgabe.ts) dieselben Bytes samt Unterschriften; so
// haelt sie jede Aenderung an einer der Nachrichten auf. Schluessel NUR fuer Tests,
// Basen und Blaetter erfunden: Es geht um die Form, nicht um eine Messung.
//
// Neu: AEQUITAS_VEKTOR_SCHREIBEN=1 go test -run TestQuantenSZahlungAusgabeVektor .

const qsZahlungAusgabeVektorPfad = "testdata/quanten_s_zahlung_ausgabe_vektor.json"

type qsZahlungAusgabeVektor struct {
	Hinweis                 string                     `json:"hinweis"`
	AusgeberSchl            string                     `json:"ausgeber_schluessel_nur_test"`
	ValidatorenSchl         []string                   `json:"validatoren_schluessel_nur_test"`
	Basen                   []string                   `json:"basen"`
	Auftrag                 QuantenSAbschnittAnfrage   `json:"auftrag"`
	AuftragNachricht        string                     `json:"auftrag_nachricht"`
	Zaehlung                [][2]int                   `json:"zaehlung"`
	BlaetterHash            string                     `json:"blaetter_hash"`
	FuerInhaberin           string                     `json:"fuer_inhaberin"`
	BuendelHash             string                     `json:"buendel_hash"`
	BuendelSigHash          string                     `json:"buendel_sig_hash"`
	AntwortNachricht        string                     `json:"antwort_nachricht"`
	Bestaetigen             QuantenWBestaetigenAnfrage `json:"bestaetigen"`
	BestaetigenNachricht    string                     `json:"bestaetigen_nachricht"`
	BestaetigungNachrichten []string                   `json:"bestaetigung_nachrichten"`
	Ausgabe                 QuantenWAngaben            `json:"ausgabe"`
	AusgabeNachricht        string                     `json:"ausgabe_nachricht"`
}

func qsZahlungAusgabeVektorBauen(t *testing.T) qsZahlungAusgabeVektor {
	t.Helper()
	schl := func(b string) (string, *ecdsa.PrivateKey) {
		k, err := crypto.HexToECDSA(strings.Repeat(b, 32))
		if err != nil {
			t.Fatal(err)
		}
		return strings.Repeat(b, 32), k
	}
	const tt, tol, x, zeit, zufall = 3, 2, 2, int64(1_900_000_000), "5a"
	v := qsZahlungAusgabeVektor{Hinweis: "Neu: AEQUITAS_VEKTOR_SCHREIBEN=1 go test -run TestQuantenSZahlungAusgabeVektor ./x/humanity/keeper/"}
	var ausgeber *ecdsa.PrivateKey
	v.AusgeberSchl, ausgeber = schl("99")
	wallet := quantenSAdresse(ausgeber)
	var vk []*ecdsa.PrivateKey
	q := QuantenSAbschnittAnfrage{T: tt, Tol: tol, X: x, Inhaberin: wallet, InhaberinSchluessel: pubHex(ausgeber), Stellen: []string{}, StellenSchluessel: []string{},
		Zeit: zeit, Praeger: wallet, ProbeArt: quantenSProbeKeine, KZufall: strings.Repeat(zufall, 32)}
	for _, b := range []string{"11", "22", "33", "44"} {
		h, k := schl(b)
		v.ValidatorenSchl, vk = append(v.ValidatorenSchl, h), append(vk, k)
		q.Validatoren, q.Schluessel = append(q.Validatoren, quantenSAdresse(k)), append(q.Schluessel, pubHex(k))
		v.Basen = append(v.Basen, "04"+strings.Repeat(b, 80))
	}
	q.K = quantenSZahlungK(wallet, q.KZufall)
	q.N = quantenWKNote(tol, tt, len(vk))
	if !quantenSZahlungGroesse(q.N, tol, tt, len(vk)) {
		t.Fatalf("n = %d ist fuer Zahlungen nicht erlaubt", q.N)
	}
	q.BasenVerschluesselt = v.Basen[x-1]
	v.AuftragNachricht = quantenSAbschnittAuftragNachricht(q)
	q.PraegerSig = personalSign(t, ausgeber, v.AuftragNachricht)
	v.Auftrag = q

	von, bis, ok := quantenSAbschnitt(q.N, len(vk), x)
	if !ok {
		t.Fatal("Abschnitt")
	}
	v.Zaehlung, v.FuerInhaberin = [][2]int{{(bis - von) / 2, 7}}, "04"+strings.Repeat("ab", 90)
	v.BlaetterHash, v.BuendelHash, v.BuendelSigHash = strings.Repeat("b1", 32), strings.Repeat("b2", 32), strings.Repeat("b3", 32)
	v.AntwortNachricht = quantenSAbschnittAntwortNachrichtAus(q.K, x, von, bis, v.BlaetterHash, v.FuerInhaberin, v.BuendelHash, v.BuendelSigHash, nil, v.Zaehlung, quantenSBasenHash(q.BasenVerschluesselt))

	var wurzel [32]byte
	copy(wurzel[:], bytes.Repeat([]byte{0xe7}, 32))
	w := hex.EncodeToString(wurzel[:])
	b := QuantenWBestaetigenAnfrage{K: q.K, N: q.N, T: tt, Tol: tol, X: x, Wurzel: w, Validatoren: q.Validatoren, Zeit: zeit, Praeger: wallet, Art: "s",
		Buendel: []string{"0401", "", "0403", "0404"}, BuendelSig: []string{"0x01", "", "0x03", "0x04"}}
	v.BestaetigenNachricht = quantenWDienstAuftrag(b)
	b.PraegerSig = personalSign(t, ausgeber, v.BestaetigenNachricht)
	v.Bestaetigen = b

	a := QuantenWAngaben{K: q.K, KZufall: q.KZufall, N: q.N, T: tt, Tol: tol, Wurzel: w, Validatoren: q.Validatoren, Deckung: 12_340_000, Inhaber: wallet, ProbeArt: quantenSProbeKeine}
	for i, k := range vk {
		m := quantenWSBestaetigungNachrichtArt(q.K, wurzel, q.N, tt, q.Validatoren, i+1, [2][32]byte{}, zeit, tol, quantenSProbeKeine, wallet)
		v.BestaetigungNachrichten = append(v.BestaetigungNachrichten, m)
		a.Bestaetigungen = append(a.Bestaetigungen, personalSign(t, k, m))
	}
	v.AusgabeNachricht = quantenWSAusgabeNachrichtArt(wallet, q.K, q.N, tt, w, q.Validatoren, nil, nil, wallet, a.Deckung, zeit, tol, quantenSProbeKeine)
	a.WalletSig = personalSign(t, ausgeber, v.AusgabeNachricht)
	v.Ausgabe = a
	return v
}

func TestQuantenSZahlungAusgabeVektor(t *testing.T) {
	neu, err := json.MarshalIndent(qsZahlungAusgabeVektorBauen(t), "", " ")
	if err != nil {
		t.Fatal(err)
	}
	neu = append(neu, '\n')
	if os.Getenv("AEQUITAS_VEKTOR_SCHREIBEN") == "1" {
		if err := os.WriteFile(qsZahlungAusgabeVektorPfad, neu, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	alt, err := os.ReadFile(qsZahlungAusgabeVektorPfad)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(alt, neu) {
		t.Fatal("Der Knoten baut die Nachrichten anders als im Vektor, den die App prueft")
	}
}
