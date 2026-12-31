package keeper

// QUANTENGELD VARIANTE S -- STUFE S2b TEIL 2: EINBINDUNG IN DIE KETTE
// (seit 17.11.2026 17:00 UTC im Hauptnetz freigeschaltet, mit W)
//
// Die Regeln (quanten_s.go; Spezifikation forschung/quantengeld/s_kette.py,
// KetteS) haengen hier an der Kette -- als weitere Satzart IM W-Modul
// (quanten_w_kette.go). Damit gelten Stichtag (quantenWAbUnix, MaxInt64 =
// schlafend), Buchzeit (BuchAt), StateRoot, Snapshot, Checkpoint, Rueckroll
// und Nachspielen unveraendert mit; das Register der Variante W traegt die
// Token unter "token".
//
// DIE SECHS ARTEN
//
//   - quanten_w_s_ausgeben (Wallet = Ausgeber, unterschrieben): Deckung
//     Wallet -> W-Topf (Anteile wie eine W-Note); Token mit n, t, Wurzel,
//     Toleranz, Inhaberin, den ZWEI Annahmestellen und je Stelle der
//     Bindung ihrer geheimen Stichprobe; ein Token fuer Zahlungen hat beides
//     nicht (quanten_s_zahlung.go). ALLE Validatoren bestaetigen per
//     EIP-191 (Wurzel, Stichproben, Ausgabezeit), jeder im Validator-Register
//     an einen Menschen gebunden, alle an verschiedene (wie Variante W).
//   - quanten_w_s_binden / quanten_w_s_waehlen (Wallet = Inhaberin,
//     unterschrieben): die maskierten Basen d und die Wahl c, je einmal.
//   - quanten_w_s_anmelden (Wallet = Annahmestelle b, unterschrieben): die
//     Vorlage x mit der Unterschrift der Inhaberin (quantenSVorlageText) und
//     die Stichprobe der Stelle.
//   - quanten_w_s_offenlegen (ohne Wallet): ein Teil der Offenlegung (<= 64
//     Stellen der Stichprobe, der Reihe nach); die Pruefsummen beweisen ihn.
//   - quanten_w_s_frist (ohne Wallet): beendet eine Anmeldung, die nicht in
//     der Frist offengelegt wurde (kein Fehlversuch).
//
// ANNAHMESTELLEN FEST BEI DER AUSGABE (Abweichung von s_kette.py, die eine
// beliebige Stelle anmelden laesst): die Vorlage der Inhaberin bindet K, b und
// x, aber nicht die Adresse der Stelle. Die Anmeldung legt die geheime
// Stichprobe offen; wer sie in der Warteschlange sieht, koennte sie kopieren,
// zuerst anmelden und die Deckung einloesen. Darum darf nur die Stelle b
// anmelden, deren Adresse bei der Ausgabe steht -- und nur sie wird bezahlt.
//
// GELD: wie Variante W. Der Wert haengt an den Anteilen im W-Topf (die
// Umlaufabgabe trifft ihn wie jede Note). Bestanden: Wert an die Stelle.
// Nach quantenWFehlMax falschen Vorlagen ist der Token tot, der Wert geht ans
// Grundeinkommen. Kein Pfand: nur die festgelegte Stelle meldet an.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	quantenWSAusgebenTxArt   = "quanten_w_s_ausgeben"
	quantenWSBindenTxArt     = "quanten_w_s_binden"
	quantenWSWaehlenTxArt    = "quanten_w_s_waehlen"
	quantenWSAnmeldenTxArt   = "quanten_w_s_anmelden"
	quantenWSOffenlegenTxArt = "quanten_w_s_offenlegen"
	quantenWSFristTxArt      = "quanten_w_s_frist"

	quantenWSDomAusgabe  = "aequitas-quanten-s-ausgabe-v1"
	quantenWSDomBest     = "aequitas-quanten-s-anteile-v1"
	quantenWSDomBinden   = "aequitas-quanten-s-binden-v1"
	quantenWSDomWahl     = "aequitas-quanten-s-wahl-v1"
	quantenWSDomAnmelden = "aequitas-quanten-s-anmelden-v1"

	// Lebende Token im Register vor dem Stichtag der Wurzel je Eintrag (je
	// Token bis ~4 KB Bindung und eine Anmeldung bis ~100 KB; jede Transaktion
	// kodiert alle). Danach gelten die Grenzen in quanten_w_grenzen.go.
	quantenWTokenHoechstens = 16
)

func istQuantenWSTxArt(t string) bool {
	switch t {
	case quantenWSAusgebenTxArt, quantenWSBindenTxArt, quantenWSWaehlenTxArt, quantenWSAnmeldenTxArt, quantenWSOffenlegenTxArt, quantenWSFristTxArt:
		return true
	}
	return false
}

// quantenWSNurEigeneFelder: je S-Art nur ihre Angaben (q: K und Index schon
// geleert). Keine Art traegt eine Nummer.
func quantenWSNurEigeneFelder(tx *Transaction, q QuantenWAngaben) bool {
	if tx.QuantenW.Index != 0 {
		return false
	}
	// (Leeres salze ist schon in quantenWNurEigeneFelder wie fehlend.)
	ohneWallet := tx.Wallet == "" && tx.DistributionAt == 0
	switch tx.Type {
	case quantenWSAusgebenTxArt:
		q.N, q.T, q.Wurzel, q.Validatoren, q.Bestaetigungen, q.Deckung, q.Tol = 0, 0, "", nil, nil, 0, 0
		q.Inhaber, q.Annahme, q.Proben, q.WalletSig, q.PQ, q.Anteile, q.ProbeArt = "", nil, nil, "", nil, 0, 0
		q.Pfand, q.PfandAn = 0, "" // gerechnet: Weg B gibt das Pfand der Bestellung zurueck
		if istQuantenSZahlungAusgabe(tx) {
			q.KZufall = ""
		}
		return reflect.DeepEqual(q, QuantenWAngaben{})
	case quantenWSBindenTxArt:
		q.D, q.WalletSig, q.PQ, q.Pfand, q.PfandVon, q.PfandSig = "", "", nil, 0, "", "" // Pfand: gerechnet; Pfandgeber (P3)
	case quantenWSWaehlenTxArt:
		q.C, q.WalletSig, q.PQ = "", "", nil
	case quantenWSAnmeldenTxArt:
		q.B, q.X, q.Probe, q.Vorlage, q.WalletSig, q.PQ, q.Salze = "", "", nil, "", "", nil, nil
	case quantenWSOffenlegenTxArt:
		q.Ab, q.Offen, q.Wert, q.WertAn, q.Urteil = 0, nil, 0, "", ""
		return reflect.DeepEqual(q, QuantenWAngaben{}) && ohneWallet
	case quantenWSFristTxArt:
		q.Wert, q.WertAn, q.Urteil = 0, "", ""
		return reflect.DeepEqual(q, QuantenWAngaben{}) && ohneWallet
	default:
		return false
	}
	return reflect.DeepEqual(q, QuantenWAngaben{}) && tx.DistributionAt == 0
}

// ------------------------------------------------------------ Saetze

func quantenWSHash(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

func quantenWSAusgabeNachricht(wallet, K string, n, t int, wurzel string, validatoren, proben, stellen []string, inhaber string, deckung, zeit int64, tol int) string {
	return fmt.Sprintf("%s|chain:%d|%s|%s|%d|%d|%s|%s|%s|%s|%s|%d|%d|%d", quantenWSDomAusgabe, eingefroreneChainID,
		strings.ToLower(wallet), K, n, t, wurzel, strings.Join(validatoren, ","), strings.Join(proben, ","),
		strings.Join(stellen, ","), strings.ToLower(inhaber), deckung, zeit, tol)
}

// quantenWSAusgabeNachrichtArt: wie quantenWSAusgabeNachricht; bei der
// Stichprobe v2 (probeArt 2) mit "|probe:2", bei einem Token fuer Zahlungen mit
// "|probe:3" -- der Ausgeber bindet die Art, bisherige Ausgaben behalten ihren
// Wortlaut.
func quantenWSAusgabeNachrichtArt(wallet, K string, n, t int, wurzel string, validatoren, proben, stellen []string, inhaber string, deckung, zeit int64, tol, probeArt int) string {
	m := quantenWSAusgabeNachricht(wallet, K, n, t, wurzel, validatoren, proben, stellen, inhaber, deckung, zeit, tol)
	if probeArt != 0 {
		m += fmt.Sprintf("|probe:%d", probeArt)
	}
	return m
}

// quantenWSSalzeLesen: je Abschnitt ein Salz (32 Byte hex).
func quantenWSSalzeLesen(roh []string, v int) ([][32]byte, bool) {
	if len(roh) != v {
		return nil, false
	}
	out := make([][32]byte, v)
	for i, s := range roh {
		h, ok := quantenWHex32(s)
		if !ok {
			return nil, false
		}
		out[i] = h
	}
	return out, true
}

// quantenWSBestaetigungNachricht: was Validator x (1-basiert) bei der Ausgabe
// bestaetigt -- er haelt die Anteile zu dieser Wurzel; dazu die Bindungen der
// Stichproben und die Ausgabezeit (alte Bestaetigungen verfallen wie bei W).
func quantenWSBestaetigungNachricht(K string, wurzel [32]byte, n, t int, validatoren []string, x int, proben [2][32]byte, zeit int64, tol int) string {
	return fmt.Sprintf("%s|chain:%d|%s|%x|%d|%d|%s|%d|%x,%x|%d|%d", quantenWSDomBest, eingefroreneChainID, K, wurzel, n, t,
		strings.Join(validatoren, ","), x, proben[0], proben[1], zeit, tol)
}

// quantenWSBestaetigungNachrichtArt: wie quantenWSBestaetigungNachricht; bei
// einem Token fuer Zahlungen (seine Stichproben sind Nullen) mit "|probe:3" und dem
// Ausgeber: Sonst uebernaehme, wer die Ausgabe vor dem Block sieht, ihre
// Bestaetigungen und gaebe dasselbe K zuerst selbst aus. Die Stichprobe v2 nennt die
// Bestaetigung nicht: So gilt sie seit ihrem Stichtag.
func quantenWSBestaetigungNachrichtArt(K string, wurzel [32]byte, n, t int, validatoren []string, x int, proben [2][32]byte, zeit int64, tol, probeArt int, ausgeber string) string {
	m := quantenWSBestaetigungNachricht(K, wurzel, n, t, validatoren, x, proben, zeit, tol)
	if probeArt == quantenSProbeKeine {
		m += fmt.Sprintf("|probe:%d|%s", probeArt, strings.ToLower(ausgeber))
	}
	return m
}

func quantenWSBindenNachricht(wallet, K, d string) string {
	return fmt.Sprintf("%s|chain:%d|%s|%s|%s", quantenWSDomBinden, eingefroreneChainID, strings.ToLower(wallet), K, quantenWSHash(d))
}

func quantenWSWahlNachricht(wallet, K, c string) string {
	return fmt.Sprintf("%s|chain:%d|%s|%s|%s", quantenWSDomWahl, eingefroreneChainID, strings.ToLower(wallet), K, c)
}

// quantenWSAnmeldenNachricht: bindet auch die Zahl der bisherigen
// Fehlversuche des Tokens. Sonst koennte jeder eine fehlgeschlagene Anmeldung
// unveraendert wieder einreichen, bis der Token tot ist -- und die ehrliche
// andere Stelle bekaeme nichts.
func quantenWSAnmeldenNachricht(wallet, K, b, x string, probe []int, fehl int) string {
	teile := make([]string, len(probe))
	for i, v := range probe {
		teile[i] = strconv.Itoa(v)
	}
	return fmt.Sprintf("%s|chain:%d|%s|%s|%s|%s|%s|%d", quantenWSDomAnmelden, eingefroreneChainID, strings.ToLower(wallet), K, b,
		quantenWSHash(x), quantenWSHash(strings.Join(teile, ",")), fehl)
}

// quantenWSBitsLesen: "0101..." genau n Zeichen.
func quantenWSBitsLesen(s string, n int) ([]int, bool) {
	if len(s) != n || n < 1 {
		return nil, false
	}
	out := make([]int, n)
	for i := 0; i < n; i++ {
		switch s[i] {
		case '0':
		case '1':
			out[i] = 1
		default:
			return nil, false
		}
	}
	return out, true
}

// quantenWSBit: "0" oder "1".
func quantenWSBit(s string) (int, bool) {
	switch s {
	case "0":
		return 0, true
	case "1":
		return 1, true
	}
	return 0, false
}

// quantenWBits: Bits gepackt, acht je Byte, Bit i im Byte i/8 an der Stelle
// i%8. Als Text unveraenderlich: Kopien teilen ihn. "" = keine.
type quantenWBits string

func quantenWBitsPacken(bits []int) quantenWBits {
	b := make([]byte, (len(bits)+7)/8)
	for i, v := range bits {
		if v == 1 {
			b[i/8] |= 1 << (i % 8)
		}
	}
	return quantenWBits(b)
}

func (b quantenWBits) an(i int) int { return int(b[i/8]>>(i%8)) & 1 }

func (b quantenWBits) hex() string { return hex.EncodeToString([]byte(b)) }

// text: die Bits von bis bis-1 als "0101...".
func (b quantenWBits) text(von, bis int) string {
	t := make([]byte, 0, bis-von)
	for i := von; i < bis; i++ {
		t = append(t, byte('0'+b.an(i)))
	}
	return string(t)
}

// quantenWBitsAusHex: genau n Bits in der Form von hex, sonst abgewiesen.
func quantenWBitsAusHex(s string, n int) (quantenWBits, bool) {
	b, err := hex.DecodeString(s)
	if err != nil || n < 1 || len(b) != (n+7)/8 || s != hex.EncodeToString(b) || (n%8 != 0 && b[len(b)-1]>>(n%8) != 0) {
		return "", false
	}
	return quantenWBits(b), true
}

// ------------------------------------------------------------ Register

// quantenWSEintrag: ein lebender S-Token mit seinen Anteilen am W-Topf und
// den Adressen seiner zwei Annahmestellen (leer bei einem Token fuer Zahlungen).
type quantenWSEintrag struct {
	token   *quantenSToken
	Anteile int64
	Zeit    int64 // Ausgabezeit
	Stellen [2]string
	Mensch  string // hinter dem Ausgeber, "" vor dem Stichtag (quanten_w_mensch.go)
}

func (e *quantenWSEintrag) tiefeKopie() *quantenWSEintrag {
	t := *e.token
	if a := e.token.Anmeldung; a != nil {
		k := *a
		k.Probe = append([]int(nil), a.Probe...)
		k.Salze = append([][32]byte(nil), a.Salze...)
		if a.Salze == nil {
			k.Salze = nil
		}
		t.Anmeldung = &k
	}
	return &quantenWSEintrag{token: &t, Anteile: e.Anteile, Zeit: e.Zeit, Stellen: e.Stellen, Mensch: e.Mensch}
}

type quantenWSAnmeldungForm struct {
	B       int    `json:"b"`
	Stelle  string `json:"stelle"`
	X       string `json:"x"`
	Probe   []int  `json:"probe,omitempty"`
	Offen   int    `json:"offen,omitempty"`
	Treffer int    `json:"treffer,omitempty"`
	Fehler  int    `json:"fehler,omitempty"`
	Zeit    int64  `json:"zeit"`
	// Stichprobe v2: je Abschnitt das Salz (hex); fehlt bei bisherigen Token,
	// damit ihr Register und der StateRoot gleich bleiben.
	Salze []string `json:"salze,omitempty"`
	// Ab dem Stichtag der Wurzel je Eintrag statt Probe (quanten_s_kompakt.go).
	ProbeFeld string `json:"probe_feld,omitempty"`
}

type quantenWSTokenForm struct {
	K         string                  `json:"k"`
	N         int                     `json:"n"`
	Inhaber   string                  `json:"inhaber"`
	Wurzel    string                  `json:"wurzel"`
	Deckung   int64                   `json:"deckung"`
	Proben    [2]string               `json:"proben"`
	T         int                     `json:"t"`
	NVal      int                     `json:"n_val"`
	Tol       int                     `json:"tol"`
	D         string                  `json:"d,omitempty"` // leer = nicht gebunden
	C         int                     `json:"c"`           // -1 = nicht gewaehlt
	Fehl      int                     `json:"fehl,omitempty"`
	Anmeldung *quantenWSAnmeldungForm `json:"anmeldung,omitempty"`
	Anteile   int64                   `json:"anteile"`
	Zeit      int64                   `json:"zeit"`
	Stellen   [2]string               `json:"stellen"`
	ProbeArt  int                     `json:"probe_art,omitempty"` // 2 = Stichprobe v2, 3 = fuer Zahlungen (Proben und Stellen leer); fehlt = wie bisher
	// Weg C (quanten_s3_ausgabe.go): ueber eine Leitung ausgegeben. Alle drei
	// fehlen bei bisherigen Token (Register und StateRoot bleiben gleich).
	Pulse string `json:"pulse,omitempty"` // quantenS3Kodieren der Liste der Pulse: Stelle i = ihr Eintrag i
	NPuls int    `json:"n_puls,omitempty"`
	KMin  int    `json:"k_min,omitempty"`
	// Mensch hinter dem Ausgeber (quanten_w_mensch.go); fehlt vor dem Stichtag.
	Mensch string `json:"mensch,omitempty"`
	// Vorlage eines Tokens fuer Zahlungen (quanten_s_zahlung_buchen.go).
	Vorlage *quantenSVorlage `json:"vorlage,omitempty"`
}

func (e *quantenWSEintrag) form(K string) quantenWSTokenForm {
	t := e.token
	f := quantenWSTokenForm{K: K, N: t.N, Inhaber: t.Inhaber, Wurzel: hex.EncodeToString(t.Wurzel[:]), Deckung: t.Deckung,
		Proben: [2]string{hex.EncodeToString(t.Proben[0][:]), hex.EncodeToString(t.Proben[1][:])},
		T:      t.T, NVal: t.NVal, Tol: t.Tol, C: t.C, Fehl: t.Fehl, Anteile: e.Anteile, Zeit: e.Zeit, Stellen: e.Stellen, ProbeArt: t.ProbeArt, Mensch: e.Mensch, Vorlage: t.Vorlage}
	f.Pulse, f.NPuls, f.KMin, f.D = t.Pulse, t.NPuls, t.KMin, t.D.hex()
	if t.zahlung() {
		f.Proben = [2]string{}
	}
	if a := t.Anmeldung; a != nil {
		f.Anmeldung = &quantenWSAnmeldungForm{B: a.B, Stelle: a.Stelle, X: a.X.hex(), Probe: a.Probe,
			Offen: a.Offen, Treffer: a.Treffer, Fehler: a.Fehler, Zeit: a.Zeit}
		for _, z := range a.Salze {
			f.Anmeldung.Salze = append(f.Anmeldung.Salze, hex.EncodeToString(z[:]))
		}
	}
	return f
}

// quantenWSTokenLesen: ein Token aus dem Register (fail-closed: was so nie
// entstehen konnte, wird abgewiesen).
func quantenWSTokenLesen(f quantenWSTokenForm) (*quantenWSEintrag, error) {
	falsch := func(was string) (*quantenWSEintrag, error) {
		return nil, fmt.Errorf("quanten_w: Token %s: %s", f.K[:12], was)
	}
	wurzel, ok1 := quantenWHex32(f.Wurzel)
	var p0, p1 [32]byte
	ok2, ok3 := true, true
	zahlung := f.ProbeArt == quantenSProbeKeine
	if !zahlung {
		p0, ok2 = quantenWHex32(f.Proben[0])
		p1, ok3 = quantenWHex32(f.Proben[1])
	}
	if !ok1 || !ok2 || !ok3 || f.Anteile <= 0 || f.Zeit <= 0 {
		return falsch("Form")
	}
	if zahlung && !f.zahlungGueltig() {
		return falsch("Token fuer Zahlungen")
	}
	if !zahlung && f.Vorlage != nil {
		return falsch("Vorlage")
	}
	if !zahlung && !quantenWSStellenGueltig(f.Stellen, f.Inhaber) {
		return falsch("Stellen")
	}
	t, err := neuerQuantenSToken(f.N, f.Inhaber, wurzel, f.Deckung, [2][32]byte{p0, p1}, f.T, f.NVal, f.Tol)
	if err != nil {
		return falsch("Groessen")
	}
	if f.ProbeArt != 0 && f.ProbeArt != 2 && !zahlung {
		return falsch("Art der Stichprobe")
	}
	t.ProbeArt, t.Vorlage = f.ProbeArt, f.Vorlage
	if f.Pulse != "" || f.NPuls != 0 || f.KMin != 0 {
		pulse, err := quantenS3Dekodieren(f.Pulse)
		if err != nil || len(pulse) != f.N || f.NPuls < 1 || f.NPuls > quantenS3PulsMax || pulse[len(pulse)-1] >= f.NPuls ||
			f.KMin < 1 || 2*f.KMin > f.N {
			return falsch("Leitung (Pulse, N oder Pruefgroesse)")
		}
		t.Pulse, t.NPuls, t.KMin = f.Pulse, f.NPuls, f.KMin
	}
	if f.D != "" {
		if t.D, ok1 = quantenWBitsAusHex(f.D, f.N); !ok1 {
			return falsch("Bindung")
		}
	}
	if f.C < -1 || f.C > 1 || (f.C != -1 && t.D == "") || f.Fehl < 0 || f.Fehl >= quantenWFehlMax {
		return falsch("Wahl oder Fehlversuche")
	}
	t.C, t.Fehl = f.C, f.Fehl
	if a := f.Anmeldung; a != nil {
		x, ok := quantenWBitsAusHex(a.X, f.N)
		if !ok || t.C == -1 || (a.B != 0 && a.B != 1) || a.Stelle != f.Stellen[a.B] || len(a.Probe) == 0 || len(a.Probe) > f.N ||
			a.Offen < 0 || a.Offen >= len(a.Probe) || a.Treffer < 0 || a.Treffer > a.Offen || a.Fehler < 0 || a.Fehler > a.Treffer || a.Zeit <= 0 {
			return falsch("Anmeldung")
		}
		for i, v := range a.Probe {
			if v < 0 || v >= f.N || (i > 0 && v <= a.Probe[i-1]) {
				return falsch("Stichprobe der Anmeldung")
			}
		}
		var salze [][32]byte
		if t.ProbeArt == 2 {
			if salze, ok = quantenWSSalzeLesen(a.Salze, f.NVal); !ok {
				return falsch("Salze der Anmeldung")
			}
		}
		if !t.probePasst(f.K, a.B, a.Probe, salze) || (t.ProbeArt != 2 && len(a.Salze) != 0) || !t.probeGross(len(a.Probe)) {
			return falsch("Stichprobe passt nicht zur Ausgabe")
		}
		t.Anmeldung = &quantenSAnmeldung{B: a.B, Stelle: a.Stelle, X: x, Probe: append([]int(nil), a.Probe...),
			Offen: a.Offen, Treffer: a.Treffer, Fehler: a.Fehler, Zeit: a.Zeit, Salze: salze}
	}
	return &quantenWSEintrag{token: t, Anteile: f.Anteile, Zeit: f.Zeit, Stellen: f.Stellen, Mensch: f.Mensch}, nil
}

// quantenWSStellenGueltig: zwei verschiedene, kanonische Adressen, keine
// Systemadresse und nicht die Inhaberin (sonst bezahlte sie sich selbst).
func quantenWSStellenGueltig(st [2]string, inhaber string) bool {
	for _, s := range st {
		if !kanonischeAdresse(s) || istSystemAdresse(s) || s == inhaber {
			return false
		}
	}
	return st[0] != st[1]
}

// ------------------------------------------------------------ Bescheid

func (cs *ChainState) quantenWSBescheidLocked(ctx context.Context, tx *Transaction, wallet string, reg *quantenWRegister, blockZeit int64) (quantenWBescheid, error) {
	q := tx.QuantenW
	// Stichprobe v2 schlaeft bis zum Stichtag: ein Satz mit ihren Feldern
	// bekommt einen Befund (kommt so in keinen Block -- siehe
	// quantenSProbeV2AbUnix, warum Uebergehen falsch waere).
	if (q.ProbeArt != 0 || len(q.Salze) != 0) && !quantenSProbeV2Aktiv(blockZeit) {
		return quantenWBefund("quanten_w_s_probe_v2", "Stichprobe v2 ist noch nicht aktiv"), nil
	}
	if tx.Type == quantenWSAusgebenTxArt {
		return cs.quantenWSAusgebenBescheidLocked(ctx, tx, wallet, reg, blockZeit)
	}
	alt := reg.Token.hole(q.K)
	if alt == nil {
		return quantenWBefund("quanten_w_unbekannt", "Token %s ist nicht (mehr) da", q.K[:12]), nil
	}
	if alt.token.zahlung() {
		return quantenWBefund("quanten_s_zahlung", "%s: nicht bei einem Token fuer Zahlungen", tx.Type), nil
	}
	neu := alt.tiefeKopie()
	e := neu.token
	u := quantenWBescheid{}
	switch tx.Type {
	case quantenWSBindenTxArt, quantenWSWaehlenTxArt:
		if !kanonischeAdresse(wallet) {
			return quantenWBefund("quanten_w_form", "Wallet nicht kanonisch"), nil
		}
		var nachricht string
		if tx.Type == quantenWSBindenTxArt {
			nachricht = quantenWSBindenNachricht(wallet, q.K, q.D)
		} else {
			nachricht = quantenWSWahlNachricht(wallet, q.K, q.C)
		}
		if err := quantenWUnterschrift(q, nachricht, wallet, blockZeit); err != nil {
			return quantenWBefund("quanten_w_unterschrift", "%s: %v", kurzAdresse(wallet), err), nil
		}
		if tx.Type == quantenWSBindenTxArt {
			d, ok := quantenWSBitsLesen(q.D, e.N)
			if !ok {
				return quantenWBefund("quanten_w_form", "Bindung: genau %d Bits", e.N), nil
			}
			if err := e.binden(wallet, d); err != nil {
				return quantenWBefund("quanten_w_regel", "%v", err), nil
			}
		} else {
			c, ok := quantenWSBit(q.C)
			if !ok {
				return quantenWBefund("quanten_w_form", "Wahl: 0 oder 1"), nil
			}
			if err := e.waehlen(wallet, c); err != nil {
				return quantenWBefund("quanten_w_regel", "%v", err), nil
			}
		}

	case quantenWSAnmeldenTxArt:
		b, ok := quantenWSBit(q.B)
		if !ok || !kanonischeAdresse(wallet) {
			return quantenWBefund("quanten_w_form", "Anmelden: Stelle 0 oder 1, Wallet kanonisch"), nil
		}
		// Nur die bei der Ausgabe festgelegte Stelle b (siehe oben).
		if wallet != alt.Stellen[b] {
			return quantenWBefund("quanten_w_s_stelle", "%s ist nicht Annahmestelle %d dieses Tokens", kurzAdresse(wallet), b), nil
		}
		x, ok := quantenWSBitsLesen(q.X, e.N)
		if !ok || len(q.Probe) == 0 || len(q.Probe) > e.N {
			return quantenWBefund("quanten_w_form", "Anmelden: Vorlage (%d Bits) oder Stichprobe", e.N), nil
		}
		if err := quantenWUnterschrift(q, quantenWSAnmeldenNachricht(wallet, q.K, q.B, q.X, q.Probe, e.Fehl), wallet, blockZeit); err != nil {
			return quantenWBefund("quanten_w_unterschrift", "Stelle %s: %v", kurzAdresse(wallet), err), nil
		}
		if !kanonischeSignatur(q.Vorlage) || pruefePersonalSignGemerkt(quantenSVorlageText(q.K, b, x), q.Vorlage, e.Inhaber) != nil {
			return quantenWBefund("quanten_w_s_vorlage", "Vorlage nicht von der Inhaberin unterschrieben"), nil
		}
		var salze [][32]byte
		if e.ProbeArt == 2 {
			if salze, ok = quantenWSSalzeLesen(q.Salze, e.NVal); !ok {
				return quantenWBefund("quanten_w_form", "Anmelden: je Abschnitt ein Salz (%d)", e.NVal), nil
			}
		} else if len(q.Salze) != 0 {
			return quantenWBefund("quanten_w_form", "Anmelden: Salze nur bei Stichprobe v2"), nil
		}
		if err := e.anmelden(q.K, b, wallet, x, q.Probe, salze, blockZeit); err != nil {
			return quantenWBefund("quanten_w_regel", "%v", err), nil
		}

	case quantenWSOffenlegenTxArt:
		a := e.Anmeldung
		if a == nil || q.Ab < 0 || len(q.Offen) == 0 || len(q.Offen) > quantenWOffenTeil {
			return quantenWBefund("quanten_w_form", "Offenlegen: Anmeldung, Beginn oder Zahl der Stellen"), nil
		}
		offen, ok := quantenWOffenLesenMax(q.Offen, e.pfadMax())
		if !ok {
			return quantenWBefund("quanten_w_form", "Offenlegen: Anteile oder Pfade nicht in gueltiger Form"), nil
		}
		stelle := a.Stelle
		fertig, bestanden, err := e.offenlegenTeil(q.K, q.Ab, offen, blockZeit)
		if err != nil {
			return quantenWBefund("quanten_w_regel", "%v", err), nil
		}
		switch {
		case !fertig:
			u.felder.Urteil = "teil"
		case bestanden:
			u.felder.Urteil, u.felder.WertAn = "echt", stelle
		default:
			u.felder.Urteil = "abgewiesen"
		}

	case quantenWSFristTxArt:
		if !e.frist(blockZeit) {
			return quantenWBefund("quanten_w_frist", "Token %s: keine Anmeldung, deren Frist abgelaufen ist", q.K[:12]), nil
		}
		u.felder.Urteil = "frist"
	}

	u.reg = reg.kopie()
	if e.Eingeloest || e.Tot {
		// Der Wert verlaesst den W-Topf: an die Stelle (bestanden) oder ans
		// Grundeinkommen (tot nach quantenWFehlMax falschen Vorlagen).
		wert := quantenWert(alt.Anteile, cs.quantenWMikroLocked(ctx, quantenWTopfAddr), reg.summeAnteile())
		an := ubiPoolAddr
		if e.Eingeloest {
			an = u.felder.WertAn
		}
		u.wege = append(u.wege, quantenWWeg{quantenWTopfAddr, an, wert})
		u.felder.Wert = wert
		u.reg.Token.loesche(q.K)
		urteil := quantenWUrteilTot
		if e.Eingeloest {
			urteil = quantenWUrteilEingeloest
		}
		u.reg.toteMerken(q.K, alt.Mensch, alt.Zeit, blockZeit, urteil)
		quantenSIPfandEnde(u.reg, q.K, blockZeit) // P3: die Frist laeuft ab dem Ende
		// P4: eingeloest mit Pfand der Inhaberin -- der Stoff fuer einen Nachweis.
		if e.Eingeloest && quantenSPfaenderAktiv(blockZeit) {
			an := 0
			if alt.Stellen[1] == u.felder.WertAn {
				an = 1
			}
			quantenSNachweisAnlegen(u.reg, q.K, neu, an, blockZeit)
		}
		// P2a: das Los bleibt nur zusammen mit dem toten Eintrag (Frist, P4).
		if _, tot := u.reg.Tote.lies(q.K); !tot {
			u.reg.Lose.loesche(q.K)
		}
	} else {
		u.reg.Token.setze(q.K, neu)
	}
	// P3 (quanten_s_inhaberin_pfand.go): ab dem Stichtag der Pfaender nimmt die
	// Bindung das Pfand der Inhaberin (Deckung plus 10 %).
	if tx.Type == quantenWSBindenTxArt && quantenSPfaenderAktiv(blockZeit) {
		return cs.quantenSIPfandBindenLocked(ctx, &u, q, wallet, e.Deckung, blockZeit)
	}
	// Vor dem Stichtag gibt es keinen Pfandgeber: ein Satz mit seinen Feldern
	// wird abgewiesen, nicht still uebergangen.
	if q.PfandVon != "" || q.PfandSig != "" {
		return quantenWBefund("quanten_w_form", "Pfandgeber erst ab dem Stichtag der Pfaender"), nil
	}
	return u, nil
}

// quantenWSAusgebenBescheidLocked: Form, Unterschriften von Ausgeber und
// allen Validatoren, Register der Validatoren, Stellen, Deckung, Anteile.
func (cs *ChainState) quantenWSAusgebenBescheidLocked(ctx context.Context, tx *Transaction, wallet string, reg *quantenWRegister, blockZeit int64) (quantenWBescheid, error) {
	q := tx.QuantenW
	zeit := tx.DistributionAt
	if !kanonischeAdresse(wallet) || istSystemAdresse(wallet) {
		return quantenWBefund("quanten_w_form", "Ausgeber nicht kanonisch"), nil
	}
	if reg.Noten.hole(q.K) != nil || reg.Token.hole(q.K) != nil {
		return quantenWBefund("quanten_w_doppelt", "%s gibt es schon", q.K[:12]), nil
	}
	if _, tot := reg.Tote.lies(q.K); tot {
		return quantenWBefund("quanten_w_doppelt", "%s war schon ausgegeben (tot)", q.K[:12]), nil
	}
	// P3: solange das Pfand einer frueheren Inhaberin zu K liegt, kein neuer
	// Token mit K (es ueberschriebe das Pfand, und das Register waere nicht
	// mehr lesbar).
	if _, da := reg.IPfand.lies(q.K); da {
		return quantenWBefund("quanten_w_doppelt", "zu %s liegt noch das Pfand einer Inhaberin", q.K[:12]), nil
	}
	if !reg.neuesFormat(blockZeit) && reg.Token.zahl() >= quantenWTokenHoechstens {
		return quantenWBefund("quanten_w_voll", "Register voll (%d Token)", reg.Token.zahl()), nil
	}
	zahlung := q.ProbeArt == quantenSProbeKeine
	if zahlung {
		if u := quantenSZahlungAusgabe(q, wallet, reg, min(blockZeit, tx.DistributionAt)); u.regel != "" {
			return u, nil
		}
	}
	wurzel, ok := quantenWHex32(q.Wurzel)
	if !ok || (!zahlung && (len(q.Proben) != 2 || len(q.Annahme) != 2)) || len(q.Bestaetigungen) != len(q.Validatoren) ||
		len(q.Validatoren) < q.T || len(q.Validatoren) > quantenWVMax {
		return quantenWBefund("quanten_w_form", "Wurzel, Stichproben, Stellen oder Bestaetigungen"), nil
	}
	var proben [2][32]byte
	for i := range q.Proben {
		if proben[i], ok = quantenWHex32(q.Proben[i]); !ok {
			return quantenWBefund("quanten_w_form", "Stichprobe %d", i), nil
		}
	}
	inhaber := q.Inhaber
	var stellen [2]string
	copy(stellen[:], q.Annahme)
	if !kanonischeAdresse(inhaber) || istSystemAdresse(inhaber) || (!zahlung && !quantenWSStellenGueltig(stellen, inhaber)) {
		return quantenWBefund("quanten_w_form", "Inhaberin oder Annahmestellen"), nil
	}
	gesehen := map[string]bool{}
	for x, v := range q.Validatoren {
		if !kanonischeAdresse(v) || gesehen[v] {
			return quantenWBefund("quanten_w_form", "Validator %d", x+1), nil
		}
		gesehen[v] = true
	}
	if q.ProbeArt != 0 && q.ProbeArt != 2 && !zahlung {
		return quantenWBefund("quanten_w_form", "Art der Stichprobe %d", q.ProbeArt), nil
	}
	tok, err := neuerQuantenSToken(q.N, inhaber, wurzel, q.Deckung, proben, q.T, len(q.Validatoren), q.Tol)
	if err != nil {
		return quantenWBefund("quanten_w_form", "%v", err), nil
	}
	tok.ProbeArt = q.ProbeArt
	// Weg C (quanten_s3_ausgabe.go): ein vorgemerktes K nur ueber die gezogene
	// Teilmenge, durch den Ausgeber der Vormerkung.
	s3 := reg.S3[q.K]
	if s3 != nil {
		k, u := quantenS3AusgabePruefen(s3, wallet, q, wurzel, blockZeit)
		if k == 0 {
			return u, nil
		}
		tok.Pulse, tok.NPuls, tok.KMin = s3.Teil, s3.NPuls, k
	}
	if reg.neuesFormat(blockZeit) && quantenSZuVieleStellen(q.N, s3 != nil) {
		return quantenWBefund("quanten_w_form", "n = %d, hoechstens %d", q.N, quantenSStellenHoechstens), nil
	}
	if err := quantenWUnterschrift(q, quantenWSAusgabeNachrichtArt(wallet, q.K, q.N, q.T, q.Wurzel, q.Validatoren, q.Proben, q.Annahme, inhaber, q.Deckung, zeit, q.Tol, q.ProbeArt), wallet, blockZeit); err != nil {
		return quantenWBefund("quanten_w_unterschrift", "Ausgeber %s: %v", kurzAdresse(wallet), err), nil
	}
	bestaetigt := func(x int) string {
		return quantenWSBestaetigungNachrichtArt(q.K, wurzel, q.N, q.T, q.Validatoren, x+1, proben, zeit, q.Tol, q.ProbeArt, wallet)
	}
	// Weg B (quanten_s_bestellung.go): ein bestelltes K nur durch die
	// Gelosten, mit dem Schluessel ihrer Konten. Sonst Weg A: gebundene
	// Validatoren verschiedener Menschen.
	if b := reg.Best[q.K]; b != nil {
		if u := quantenSAusgabeGegenLos(b, wallet, q, blockZeit, bestaetigt); u.regel != "" {
			return u, nil
		}
	} else if u, err := cs.quantenWValidatorenLocked(ctx, q.Validatoren, q.Bestaetigungen, bestaetigt); err != nil || u.regel != "" {
		return u, err
	}
	if q.Deckung < quantenMindestDeckungMik {
		return quantenWBefund("quanten_w_deckung", "Deckung %d, mindestens %d Mikro-AEQ", q.Deckung, quantenMindestDeckungMik), nil
	}
	// Ueber eine Leitung liegt die Deckung schon im Pfandtopf.
	if s3 == nil && cs.quantenWMikroLocked(ctx, wallet) < q.Deckung {
		return quantenWBefund("quanten_w_deckung", "%s hat keine %d Mikro-AEQ", kurzAdresse(wallet), q.Deckung), nil
	}
	anteile, ok := quantenAnteileFuer(q.Deckung, cs.quantenWMikroLocked(ctx, quantenWTopfAddr), reg.summeAnteile())
	if !ok {
		return quantenWBefund("quanten_w_voll", "Topf nimmt keinen Token an (Anteile)"), nil
	}
	platz := quantenWPlatzKlein
	if s3 != nil {
		platz = quantenWPlatzGross
	}
	mensch, u, err := cs.quantenWMenschLocked(ctx, wallet, q.K, platz, reg, blockZeit)
	if err != nil || u.regel != "" {
		return u, err
	}
	neu := reg.kopie()
	// Ab dem Stichtag hat das schon quantenWMenschLocked entschieden (fensterFrei).
	if frei := quantenWToteAufraeumen(neu, blockZeit); !frei && !reg.neuesFormat(blockZeit) {
		return quantenWBefund("quanten_w_voll", "zu viele tote Noten und Token im Ausgabefenster"), nil
	}
	neu.Token.setze(q.K, &quantenWSEintrag{token: tok, Anteile: anteile, Zeit: zeit, Stellen: stellen, Mensch: mensch})
	u = quantenWBescheid{reg: neu, wege: []quantenWWeg{{wallet, quantenWTopfAddr, q.Deckung}}, felder: QuantenWAngaben{Anteile: anteile}}
	// Weg C: die Deckung aus dem Pfandtopf genau einmal in den W-Topf, das
	// Pfand zurueck an den Ausgeber; die Vormerkung ist verbraucht.
	if s3 != nil {
		delete(neu.S3, q.K)
		u.wege = []quantenWWeg{{quantenWPfandAddr, quantenWTopfAddr, s3.Deckung}, {quantenWPfandAddr, wallet, s3.Pfand}}
		u.felder.Pfand, u.felder.PfandAn = s3.Pfand, wallet
	}
	// Weg B: die Bestellung ist verbraucht, ihr Pfand geht zurueck.
	if b := reg.Best[q.K]; b != nil {
		delete(neu.Best, q.K)
		// P2a: die Kette behaelt, wer gelost war (quanten_s_los_behalten.go).
		if quantenSLosBehaltenAktiv(blockZeit) {
			neu.Lose.setze(q.K, slices.Clone(b.Los))
		}
		u.wege = append(u.wege, quantenWWeg{quantenWPfandAddr, wallet, b.Pfand})
		u.felder.Pfand, u.felder.PfandAn = b.Pfand, wallet
	}
	return u, nil
}

// quantenWSTokenAnsichtLocked: der oeffentliche Stand eines Tokens (GET
// /api/quanten-w/note zeigt Noten und Token; nil = kein Token). topf ist der
// Stand des Topfs in Mikro-AEQ (quantenWNoteAnsicht liest ihn). Es liest nur
// reg und topf; quantenWNoteAnsicht ruft es unter cs.mu.RLock.
func (cs *ChainState) quantenWSTokenAnsichtLocked(reg *quantenWRegister, k string, topf int64) map[string]interface{} {
	e := reg.Token.hole(k)
	if e == nil {
		return nil
	}
	t := e.token
	// v: Zahl der Validatoren, bei denen das Geheimnis liegt (t davon noetig).
	// Nur Ansicht -- damit sieht jeder, wem er vertraut; bei v = 1 kennt ein
	// einziger Validator das ganze Geheimnis (Pruefauftrag W2, S8).
	ansicht := map[string]interface{}{"k": k, "art": "s", "n": t.N, "t": t.T, "v": t.NVal, "tol": t.Tol, "inhaber": t.Inhaber,
		"stellen": e.Stellen, "gebunden": t.D != "", "gewaehlt": t.C != -1, "fehl": t.Fehl,
		// Die Deckung (oeffentlich, steht in der Ausgabe), als Angabe fuer
		// die App.
		"deckung": t.Deckung,
		// P3: was die Bindung ab dem Stichtag der Pfaender als Pfand nimmt
		// (Deckung + 10 %). Gibt ein Pfandgeber das Pfand, unterschreibt er
		// genau diesen Betrag (quantenSIPfandNachricht).
		"pfand_bindung": quantenSIPfandFuer(t.Deckung),
		"wert_mikro":    quantenWert(e.Anteile, topf, reg.summeAnteile())}
	// 2: Stichprobe v2 (quanten_s_probe_v2.go), vor Bindung und Wahl kannte keine
	// Annahmestelle eine Stelle der Stichproben (Befund 5i greift nicht). 3: ein
	// Token fuer Zahlungen (quanten_s_zahlung.go). Fehlt das Feld, ist es ein
	// Token im bisherigen Weg.
	if t.ProbeArt != 0 {
		ansicht["probe_art"] = t.ProbeArt
	}
	// Weg C: ueber eine Leitung ausgegeben. Wer offenlegt, braucht die Pulse
	// (Blatt teil[i] im Baum ueber n_puls); jede Stichprobe mindestens k_min.
	if t.Pulse != "" {
		ansicht["pulse"] = t.Pulse
		ansicht["n_puls"], ansicht["k_min"] = t.NPuls, t.KMin
		// Sender = Validatoren (je ein Abschnitt); 1 = ein einzelner, vertrauter Sender.
		ansicht["sender"] = t.NVal
	}
	// Ab dem Stichtag steht das Urteil nach dem Ende in der Ansicht
	// (quanten_w_urteil.go) -- erst dann lohnt sich der letzte Versuch fuer
	// ein Werkzeug, das das Urteil lesen muss.
	if quantenWUrteilAktiv(time.Now().Unix()) {
		ansicht["urteil_eindeutig"] = true
	}
	// Wurzel, Proben, Bindung d und Wahl c: oeffentlich (sie stehen in den
	// Transaktionen der Ausgabe, Bindung und Wahl). Damit pruefen Inhaberin
	// und Annahmestelle bei getrennten Rollen (quanten_s_rollen.go) gegen die
	// Kette, statt einem Paket des Ausgebers oder einer Vorlage zu glauben.
	ansicht["wurzel"] = hex.EncodeToString(t.Wurzel[:])
	ansicht["proben"] = []string{hex.EncodeToString(t.Proben[0][:]), hex.EncodeToString(t.Proben[1][:])}
	if t.D != "" {
		ansicht["d"] = t.D.text(0, t.N)
	}
	if t.C != -1 {
		ansicht["c"] = t.C
	}
	if a := t.Anmeldung; a != nil {
		probe := append([]int(nil), a.Probe...)
		sort.Ints(probe)
		ansicht["anmeldung"] = map[string]interface{}{"b": a.B, "stelle": a.Stelle, "probe": probe, "offen": a.Offen, "zeit": a.Zeit}
	}
	// P2a: wer gelost war (Weg B, ab dem Stichtag), aus der Kette statt aus
	// dem Paket des Ausgebers.
	quantenWAblaufAnsicht(e.Mensch, e.Zeit, ansicht)
	quantenSLosAnsicht(reg, k, ansicht)
	quantenSIPfandAnsicht(reg, k, ansicht)
	quantenSZahlungAnsicht(t, ansicht)
	return ansicht
}
