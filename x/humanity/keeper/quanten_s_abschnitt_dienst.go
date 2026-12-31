package keeper

// QUANTENGELD VARIANTE S -- AUSGABE IN ABSCHNITTEN IM DIENST DER VALIDATOREN (A2b)
//
// Bausteine: quanten_s_abschnitt.go. Begruendung und Ablauf:
// forschung/quantengeld/DEZENTRAL.md 8.
//
//  1. ABSCHNITT (POST /api/quanten-w/validator/abschnitt, vom Ausgeber,
//     unterschrieben, nur ein Mensch mit Deckung): Validator x holt die
//     Messung SEINES Abschnitts aus seiner eigenen Messquelle (nie ueber die
//     API), zieht Salz und Stellen-Bit, teilt jede Stelle t-von-v und
//     antwortet mit den Blaettern, x verschluesselt fuer die Inhaberin und je
//     anderem Validator einem verschluesselten, unterschriebenen Buendel. Er
//     legt den Eintrag WARTEND ab (gilt als offener Auftrag). Bei Stichprobe v2
//     und bei einem Token fuer Zahlungen nennt er auch die Zaehlung.
//  2. OEFFNUNG (GET /api/quanten-w/validator/oeffnung?k=&b=): die Werte
//     seines Abschnitts mit Stellen-Bit b, verschluesselt fuer die
//     Annahmestelle b aus dem Auftrag -- nur sie kann sie lesen. Ein Token fuer
//     Zahlungen hat keine Annahmestellen: Der Schritt entfaellt.
//  3. BESTAETIGEN (wie bisher, mit Buendeln statt Anteilen): Buendel der
//     anderen pruefen und oeffnen, Anteile aller Stellen zusammensetzen,
//     Blaetter gegen die Wurzel, dann dieselbe Bestaetigung wie immer.
//
// Die Kette aendert sich nicht: Wurzel, Anteile, Bestaetigung und Offenlegung
// haben dieselbe Form wie bei der Ausgabe mit einem Auftrag.

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	ethcrypto "github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/crypto/ecies"
)

const (
	quantenSDomAbschnittAuftrag = "aequitas-quanten-s-abschnitt-auftrag-v1"
	quantenSDomAbschnittAntwort = "aequitas-quanten-s-abschnitt-antwort-v1"
	quantenSDomFuerInhaberin    = "aequitas-quanten-s-fuer-inhaberin-v1"
	quantenSDomOeffnung         = "aequitas-quanten-s-oeffnung-v1"
	// Eine Messquelle-Datei: hoechstens so gross, hoechstens so viele Abschnitte.
	quantenSMessDateiMax        = 16 << 20
	quantenSMessAbschnitteMax   = 256
	quantenSAbschnittKoerperMax = 64 << 10
)

// quantenSAbschnittStand: was ein Validator zu SEINEM Abschnitt haelt.
type quantenSAbschnittStand struct {
	Von int `json:"von"`
	Bis int `json:"bis"`
	// Koeff[i][j]: Koeffizient j des Polynoms der Stelle Von+i (hex);
	// Koeff[i][0] ist der gesalzene Wert. Daraus entstehen die Anteile fuer
	// jeden Validator, bei einer Wiederholung dieselben.
	Koeff             [][]string `json:"koeff"`
	X                 string     `json:"x"` // Messergebnisse der Inhaberin auf dem Abschnitt
	Inhaberin         string     `json:"inhaberin"`
	InhaberinSchl     string     `json:"inhaberin_schluessel"`
	Schluessel        []string   `json:"schluessel"`
	Stellen           []string   `json:"stellen"`
	StellenSchluessel []string   `json:"stellen_schluessel"`
	AuftragHash       string     `json:"auftrag_hash"`
	// Stichprobe v2 (quanten_s_probe_v2.go, DEZENTRAL.md 16): je Annahmestelle
	// b das Salz (geheim bis zur Oeffnung), der Teil-Hash und die Zaehlung
	// (Treffer, Fehler) dieses Abschnitts. Token fuer Zahlungen: nur die
	// Zaehlung, eine fuer den ganzen Abschnitt. Bei der Praeparation fest, damit
	// eine Wiederholung dasselbe liefert.
	ProbeArt int      `json:"probe_art,omitempty"`
	Salze    []string `json:"salze,omitempty"`
	Teile    []string `json:"teile,omitempty"`
	Zaehlung [][2]int `json:"zaehlung,omitempty"`
	// BasenHash: Hash des Chiffrats der Basen, wenn die Inhaberin y
	// verschluesselt hat (quanten_s_basen_chiffrat.go); sonst leer.
	BasenHash string `json:"basen_hash,omitempty"`
}

// QuantenSAbschnittAnfrage: der Auftrag des Ausgebers an Validator X.
type QuantenSAbschnittAnfrage struct {
	K           string   `json:"k"`
	N           int      `json:"n"`
	T           int      `json:"t"`
	Tol         int      `json:"tol"`
	X           int      `json:"x"`
	Validatoren []string `json:"validatoren"`
	Schluessel  []string `json:"schluessel"`
	Basen       string   `json:"basen"` // y der Inhaberin auf Abschnitt X, '0'/'1'
	// BasenVerschluesselt: statt Basen -- y, von der Inhaberin an diesen
	// Validator verschluesselt (quanten_s_basen_chiffrat.go). Genau eines
	// von beiden.
	BasenVerschluesselt string   `json:"basen_verschluesselt,omitempty"`
	Inhaberin           string   `json:"inhaberin"`
	InhaberinSchluessel string   `json:"inhaberin_schluessel"`
	Stellen             []string `json:"stellen"`
	StellenSchluessel   []string `json:"stellen_schluessel"`
	Zeit                int64    `json:"zeit"`
	Praeger             string   `json:"praeger"`
	PraegerSig          string   `json:"praeger_sig"`
	// ProbeArt 2: Stichprobe erst nach der Bindung (DEZENTRAL.md 16). Der
	// Validator meldet Teil-Hash und Zaehlung statt die Stichprobe vor der
	// Ausgabe zu oeffnen. 3: Token fuer Zahlungen, ohne Annahmestellen und
	// Stichproben (quanten_s_zahlung.go), nur mit Zaehlung. 0 = wie bisher.
	ProbeArt int `json:"probe_art,omitempty"`
	// KZufall: nur bei ProbeArt 3, daraus kommt K (quantenSZahlungK).
	KZufall string `json:"k_zufall,omitempty"`
	// mensch: hinter dem Ausgeber; setzt quantenSAbschnittPruefen, nie der Auftrag.
	mensch string
}

// QuantenSAbschnittAntwort: was Validator X dem Ausgeber zurueckgibt.
type QuantenSAbschnittAntwort struct {
	K             string   `json:"k"`
	X             int      `json:"x"`
	Von           int      `json:"von"`
	Bis           int      `json:"bis"`
	Blaetter      []string `json:"blaetter"`
	FuerInhaberin string   `json:"fuer_inhaberin"`
	Buendel       []string `json:"buendel"`
	BuendelSig    []string `json:"buendel_sig"`
	Validator     string   `json:"validator"`
	Sig           string   `json:"sig"`
	// Bei ProbeArt 2 je Annahmestelle der Teil-Hash (hex) und die Zaehlung
	// (Treffer, Fehler) dieses Abschnitts; bei ProbeArt 3 nur eine Zaehlung ueber
	// alle seine Stellen.
	Teile    []string `json:"teile,omitempty"`
	Zaehlung [][2]int `json:"zaehlung,omitempty"`
	// BasenHash: Hash des geoeffneten Chiffrats (nur bei verschluesselten
	// Basen); unterschrieben, damit die Inhaberin einen Tausch erkennt.
	BasenHash string `json:"basen_hash,omitempty"`
}

func quantenSHashListe(l []string) string {
	h := sha256.Sum256([]byte(strings.Join(l, ",")))
	return hex.EncodeToString(h[:])
}

// quantenSAbschnittAuftragNachricht: was der Ausgeber unterschreibt.
func quantenSAbschnittAuftragNachricht(q QuantenSAbschnittAnfrage) string {
	hb := sha256.Sum256([]byte(q.Basen))
	m := fmt.Sprintf("%s|chain:%d|%s|%s|%d|%d|%d|%d|%s|%s|%x|%s|%s|%s|%s|%d", quantenSDomAbschnittAuftrag, eingefroreneChainID,
		strings.ToLower(q.Praeger), q.K, q.N, q.T, q.Tol, q.X, strings.Join(q.Validatoren, ","), strings.Join(q.Schluessel, ","), hb,
		strings.ToLower(q.Inhaberin), q.InhaberinSchluessel, strings.Join(q.Stellen, ","), strings.Join(q.StellenSchluessel, ","), q.Zeit)
	if q.ProbeArt != 0 { // bisherige Auftraege: Nachricht unveraendert
		m += fmt.Sprintf("|probe:%d", q.ProbeArt)
	}
	if q.BasenVerschluesselt != "" { // Basen ist dann leer; Klartext-Auftraege unveraendert
		m += "|basen:" + quantenSBasenHash(q.BasenVerschluesselt)
	}
	return m
}

// quantenSAbschnittAntwortNachricht: was der Validator ueber seine Antwort
// unterschreibt -- der Ausgeber kann sie weiterleiten, nicht aendern.
func quantenSAbschnittAntwortNachricht(a QuantenSAbschnittAntwort) string {
	return quantenSAbschnittAntwortNachrichtAus(a.K, a.X, a.Von, a.Bis, quantenSHashListe(a.Blaetter), a.FuerInhaberin,
		quantenSHashListe(a.Buendel), quantenSHashListe(a.BuendelSig), a.Teile, a.Zaehlung, a.BasenHash)
}

// quantenSAbschnittAntwortNachrichtAus: dieselbe Nachricht aus den Hashes der
// Buendel -- damit die Inhaberin die Unterschrift des Validators pruefen kann,
// ohne die (fuer andere Validatoren verschluesselten) Buendel zu bekommen
// (quanten_s_rollen.go). Byte-gleich mit quantenSAbschnittAntwortNachricht.
func quantenSAbschnittAntwortNachrichtAus(K string, x, von, bis int, blaetterHash, fuerInhaberin, buendelHash, buendelSigHash string, teile []string, zaehlung [][2]int, basenHash string) string {
	hf := sha256.Sum256([]byte(fuerInhaberin))
	m := fmt.Sprintf("%s|chain:%d|%s|%d|%d|%d|%s|%x|%s|%s", quantenSDomAbschnittAntwort, eingefroreneChainID, K, x, von, bis,
		blaetterHash, hf, buendelHash, buendelSigHash)
	if teile != nil || zaehlung != nil { // nur bei ProbeArt 2 und 3
		z := make([]string, 0, 2*len(zaehlung))
		for _, p := range zaehlung {
			z = append(z, strconv.Itoa(p[0]), strconv.Itoa(p[1]))
		}
		m += fmt.Sprintf("|teile:%s|zaehlung:%s", strings.Join(teile, ","), strings.Join(z, ","))
	}
	if basenHash != "" { // nur bei verschluesselten Basen
		m += "|basen:" + basenHash
	}
	return m
}

// ------------------------------------------------------------ Messquelle

// quantenSMessquelle: die eigene Messung eines Abschnitts -- (u, t, x) zu den
// Basen y der Inhaberin. Jeder Datensatz genau einmal (dieselben Zustaende in
// zwei Token waeren eine gemeinsame Kopie).
type quantenSMessquelle interface {
	abschnitt(y []int) (u, t, x []int, wo string, err error)
}

// quantenSMessDatei: Datei von hardware_ibm.py --s-abschnitte (Pilot) mit
// fertig gemessenen Abschnitten (Basen y vorab gezogen). Ein benutzter
// Abschnitt wird sofort aus der Datei geloescht (atomar ersetzt), bevor er
// verwendet wird. Nur fuer Messungen, die VOR dem Start feststehen; wer
// waehrend des Betriebs misst, nimmt ein Verzeichnis
// (quanten_s_messverzeichnis.go).
type quantenSMessDatei struct {
	mu   sync.Mutex
	pfad string
}

type quantenSMessDateiInhalt struct {
	Abschnitte []quantenSMessDatensatz `json:"abschnitte"`
}

type quantenSMessDatensatz struct {
	U   string `json:"u"`
	T   string `json:"t"`
	Y   string `json:"y"`
	X   string `json:"x"`
	Wo  string `json:"wo"`
	Job string `json:"job"`
}

func quantenSBitsLesen(s string, n int) ([]int, bool) {
	if len(s) != n {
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

func (m *quantenSMessDatei) abschnitt(y []int) ([]int, []int, []int, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	roh, err := quantenSMessDateiLesen(m.pfad)
	if err != nil {
		return nil, nil, nil, "", err
	}
	var in quantenSMessDateiInhalt
	dec := json.NewDecoder(bytes.NewReader(roh))
	dec.DisallowUnknownFields()
	// Folgt dem Objekt noch etwas ausser Leerraum, wird die Datei abgewiesen
	// (quantenSMessNurLeerraum, wie im Verzeichnis); es ginge sonst beim
	// Zurueckschreiben verloren.
	if err := dec.Decode(&in); err != nil || !quantenSMessNurLeerraum(dec) || len(in.Abschnitte) > quantenSMessAbschnitteMax {
		return nil, nil, nil, "", quantenWFehler("Messquelle unlesbar")
	}
	soll := qsBitsText(y)
	for j, d := range in.Abschnitte {
		if d.Y != soll {
			continue
		}
		u, ok1 := quantenSBitsLesen(d.U, len(y))
		t, ok2 := quantenSBitsLesen(d.T, len(y))
		x, ok3 := quantenSBitsLesen(d.X, len(y))
		if !ok1 || !ok2 || !ok3 {
			return nil, nil, nil, "", quantenWFehler("Messquelle: Abschnitt %d kaputt", j)
		}
		// Erst loeschen, dann verwenden: ein Absturz danach verschwendet den
		// Abschnitt, verwendet ihn aber nie zweimal.
		in.Abschnitte = append(in.Abschnitte[:j], in.Abschnitte[j+1:]...)
		neu, err := json.Marshal(in)
		if err != nil {
			return nil, nil, nil, "", err
		}
		tmp := m.pfad + ".neu"
		if err := os.WriteFile(tmp, neu, 0o600); err != nil {
			return nil, nil, nil, "", fmt.Errorf("Messquelle schreiben: %w", err)
		}
		if err := os.Rename(tmp, m.pfad); err != nil {
			return nil, nil, nil, "", fmt.Errorf("Messquelle ersetzen: %w", err)
		}
		return u, t, x, d.Wo + " " + d.Job, nil
	}
	return nil, nil, nil, "", quantenWFehler("keine Messung zu diesen Basen")
}

// quantenSMessNurLeerraum: nach dem ersten Decode darf nur noch Leerraum
// folgen. Das zweite Decode liefert dann genau io.EOF. dec.More reicht dafuer
// nicht: Es meldet false, sobald als Naechstes } oder ] kommt, auch wenn
// danach noch Text steht.
func quantenSMessNurLeerraum(dec *json.Decoder) bool {
	return errors.Is(dec.Decode(&struct{}{}), io.EOF)
}

// quantenSMessDateiLesen: nur eine gewoehnliche Datei, und davon hoechstens
// quantenSMessDateiMax Byte (quantenSMessLesen). Die Pruefung am Pfad sorgt
// dafuer, dass eine FIFO oder ein Geraet in der Regel gar nicht erst geoeffnet
// wird; quantenSMessLesen prueft am offenen Handle noch einmal.
func quantenSMessDateiLesen(pfad string) ([]byte, error) {
	info, err := os.Stat(pfad)
	if err != nil {
		return nil, quantenWFehler("Messquelle nicht lesbar")
	}
	if !info.Mode().IsRegular() {
		return nil, quantenWFehler("Messquelle ist keine gewoehnliche Datei")
	}
	return quantenSMessLesen(pfad, info, quantenSMessDateiMax)
}

// quantenSMessLesen: liest hoechstens grenze Byte aus pfad, wenn dort noch die
// gewoehnliche Datei liegt, die info beschreibt (os.Stat oder os.Lstat des
// Aufrufers, der die Dateiart schon geprueft hat). Eine groessere Datei wird
// abgewiesen, ohne sie ganz zu lesen. Beide Messquellen lesen so: die Datei
// (quantenSMessDateiLesen) und jeder Eintrag im Verzeichnis.
//
// Die Dateiart wird damit zweimal geprueft: vom Aufrufer am Pfad, damit eine
// FIFO oder ein Geraet in der Regel gar nicht erst geoeffnet wird, und hier
// am offenen Handle, das auch dieselbe Datei sein muss. Wurde der Pfad
// dazwischen ausgetauscht, wird nichts gelesen.
//
// O_NONBLOCK: Liegt am Pfad inzwischen eine FIFO, kehrt das Oeffnen sofort
// zurueck, statt auf einen Schreiber zu warten. Der Aufrufer haelt seine
// Sperre; ein Warten hielte jeden weiteren Abschnitt des Dienstes an. Fuer
// eine gewoehnliche Datei hat das Flag keine Wirkung. O_NOCTTY: Ein Terminal
// am Pfad wird nicht zum steuernden Terminal des Knotens. Beide Flags wirken
// unter Unix; unter Windows laesst Go sie aus.
//
// Ein Geraet, das erst nach der Pruefung des Aufrufers an den Pfad kam, wird
// geoeffnet, aber nicht gelesen. Den Pfad austauschen kann nur, wer im
// Verzeichnis der Messquelle schreiben darf.
func quantenSMessLesen(pfad string, info os.FileInfo, grenze int64) ([]byte, error) {
	f, err := os.OpenFile(pfad, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOCTTY, 0)
	if err != nil {
		return nil, quantenWFehler("Messquelle nicht lesbar")
	}
	defer f.Close()
	offen, err := f.Stat()
	if err != nil || !offen.Mode().IsRegular() || !os.SameFile(info, offen) {
		return nil, quantenWFehler("Messquelle ausgetauscht")
	}
	roh, err := io.ReadAll(io.LimitReader(f, grenze+1))
	if err != nil {
		return nil, quantenWFehler("Messquelle nicht lesbar")
	}
	if int64(len(roh)) > grenze {
		return nil, quantenWFehler("Messquelle zu gross")
	}
	return roh, nil
}

// quantenSMessquelleAusUmgebung: AEQUITAS_QS_MESSQUELLE = Pfad eines
// Verzeichnisses (Betrieb: je Messung eine Datei, hardware_ibm.py
// --s-abschnitt) oder einer Datei (Pilot, --s-abschnitte). Leer: dieser
// Validator praepariert keine Abschnitte.
func quantenSMessquelleAusUmgebung() quantenSMessquelle {
	p := strings.TrimSpace(os.Getenv("AEQUITAS_QS_MESSQUELLE"))
	if p == "" {
		return nil
	}
	p = filepath.Clean(p)
	if fi, err := os.Stat(p); err == nil && fi.IsDir() {
		return &quantenSMessVerzeichnis{dir: p}
	}
	return &quantenSMessDatei{pfad: p}
}

// ------------------------------------------------------------ Abschnitt

// quantenSAbschnittPruefen: alles, was ohne Tresor geprueft werden kann.
//
// Heraus kommt auch y des Abschnitts: aus Basen oder, bei verschluesselten
// Basen, erst nach der Unterschrift des Ausgebers mit dem eigenen Schluessel
// geoeffnet (quanten_s_basen_chiffrat.go).
func (d *quantenWDienst) quantenSAbschnittPruefen(q *QuantenSAbschnittAnfrage) (von, bis int, y string, err error) {
	q.K = strings.ToLower(strings.TrimSpace(q.K))
	if !istHash64(q.K) {
		return 0, 0, "", quantenWFehler("K")
	}
	reg := d.cs.quantenWJetzt()
	if reg.Noten.hole(q.K) != nil || reg.Token.hole(q.K) != nil {
		return 0, 0, "", quantenWFehler("schon ausgegeben")
	}
	if _, tot := reg.Tote.lies(q.K); tot {
		return 0, 0, "", quantenWFehler("war schon ausgegeben")
	}
	v := len(q.Validatoren)
	zahlung, stellen := q.ProbeArt == quantenSProbeKeine, 2
	if zahlung {
		stellen = 0
	} else if quantenSZahlungKKurz(q.K, max(q.Zeit, d.jetzt())) {
		// Die Kette naehme so eine Ausgabe nie an (quantenSZahlungKFremd); hier
		// belegte sie das K eines anderen.
		return 0, 0, "", quantenWFehler("so beginnt nur K eines Tokens fuer Zahlungen")
	}
	if len(q.Schluessel) != v || len(q.Stellen) != stellen || len(q.StellenSchluessel) != stellen {
		return 0, 0, "", quantenWFehler("Zahl der Schluessel oder Annahmestellen")
	}
	gesehen := map[string]bool{}
	for j, a := range q.Validatoren {
		if !kanonischeAdresse(a) || gesehen[a] {
			return 0, 0, "", quantenWFehler("Validator nicht kanonisch oder doppelt")
		}
		gesehen[a] = true
		if _, err := quantenSSchluesselPruefen(q.Schluessel[j], a); err != nil {
			return 0, 0, "", quantenWFehler("Validator %d: %v", j+1, err)
		}
	}
	if q.X < 1 || q.X > v || q.Validatoren[q.X-1] != d.adresse {
		return 0, 0, "", quantenWFehler("Nummer %d gehoert nicht zu diesem Validator", q.X)
	}
	q.Inhaberin = strings.ToLower(strings.TrimSpace(q.Inhaberin))
	if !kanonischeAdresse(q.Inhaberin) {
		return 0, 0, "", quantenWFehler("Inhaberin")
	}
	if _, err := quantenSSchluesselPruefen(q.InhaberinSchluessel, q.Inhaberin); err != nil {
		return 0, 0, "", quantenWFehler("Inhaberin: %v", err)
	}
	for b, s := range q.Stellen {
		if !kanonischeAdresse(s) || s == q.Inhaberin || (b == 1 && s == q.Stellen[0]) {
			return 0, 0, "", quantenWFehler("Annahmestelle %d", b)
		}
		if _, err := quantenSSchluesselPruefen(q.StellenSchluessel[b], s); err != nil {
			return 0, 0, "", quantenWFehler("Annahmestelle %d: %v", b, err)
		}
	}
	// Form des Tokens (wie die Kette); jede Stelle bekommt mindestens k_note.
	if _, err := neuerQuantenSToken(q.N, q.Inhaberin, [32]byte{}, 1, [2][32]byte{}, q.T, v, q.Tol); err != nil {
		return 0, 0, "", err
	}
	if err := d.stellenErlaubt(q.N); err != nil {
		return 0, 0, "", err
	}
	kn := quantenWKNote(q.Tol, q.T, v)
	klein := 0
	for x := 1; x <= v; x++ {
		a, b, ok := quantenSAbschnitt(q.N, v, x)
		if !ok {
			return 0, 0, "", quantenWFehler("Abschnitte")
		}
		klein += (b - a) / 2
	}
	if zahlung {
		// Wie die Kette bei der Ausgabe: Was sie aus diesen Gruenden abwiese,
		// verbraucht hier keine Messung. Die Bindung der Validatoren, den Platz im
		// Register und die Hoehe der Deckung prueft erst die Kette.
		if !quantenSZahlungAktiv(min(d.jetzt(), q.Zeit)) {
			return 0, 0, "", quantenWFehler("Token fuer Zahlungen sind noch nicht aktiv")
		}
		if !quantenSZahlungGroesse(q.N, q.Tol, q.T, v) {
			return 0, 0, "", quantenWFehler("n = %d: mindestens %d und hoechstens %d", q.N, kn, quantenSZahlungStellen)
		}
		if reg.Best[q.K] != nil || reg.S3[q.K] != nil {
			return 0, 0, "", quantenWFehler("K ist bestellt oder vorgemerkt")
		}
		if _, da := reg.IPfand.lies(q.K); da {
			return 0, 0, "", quantenWFehler("zu K liegt noch das Pfand einer Inhaberin")
		}
	} else if kn <= 0 || klein < kn {
		return 0, 0, "", quantenWFehler("zu wenige Stellen je Annahmestelle (%d, verlangt %d)", klein, kn)
	}
	von, bis, _ = quantenSAbschnitt(q.N, v, q.X)
	if q.BasenVerschluesselt != "" {
		// Genau eines: verschluesselt ODER Klartext, nie beides.
		if q.Basen != "" || !quantenSBasenChiffratForm(q.BasenVerschluesselt) {
			return 0, 0, "", quantenWFehler("verschluesselte Basen: Form, oder zugleich Klartext")
		}
	} else {
		if len(q.Basen) != bis-von {
			return 0, 0, "", quantenWFehler("Basen: %d statt %d", len(q.Basen), bis-von)
		}
		if _, ok := quantenSBitsLesen(q.Basen, bis-von); !ok {
			return 0, 0, "", quantenWFehler("Basen: nur 0 und 1")
		}
	}
	if q.ProbeArt != 0 && q.ProbeArt != 2 && !zahlung {
		return 0, 0, "", quantenWFehler("Art der Stichprobe %d", q.ProbeArt)
	}
	q.Praeger = strings.ToLower(strings.TrimSpace(q.Praeger))
	alt := quantenWAlt
	if zahlung {
		if q.Inhaberin != q.Praeger {
			return 0, 0, "", quantenWFehler("Inhaberin ist nicht der Ausgeber")
		}
		if !istHash64(q.KZufall) || q.K != quantenSZahlungK(q.Praeger, q.KZufall) {
			return 0, 0, "", quantenWFehler("K kommt nicht aus der Wallet des Ausgebers und k_zufall")
		}
		alt = quantenSZahlungAlt
	}
	if !kanonischeAdresse(q.Praeger) || !kanonischeSignatur(q.PraegerSig) ||
		verifyPersonalSign(quantenSAbschnittAuftragNachricht(*q), q.PraegerSig, q.Praeger) != nil {
		return 0, 0, "", quantenWFehler("Auftrag nicht vom Ausgeber unterschrieben")
	}
	if q.mensch, err = d.praegerTauglich(q.Praeger); err != nil {
		return 0, 0, "", err
	}
	jetzt := d.jetzt()
	if q.Zeit < jetzt-alt || q.Zeit > jetzt+quantenWVoraus {
		return 0, 0, "", quantenWFehler("Ausgabezeit ausserhalb des Fensters")
	}
	if q.BasenVerschluesselt == "" {
		return von, bis, q.Basen, nil
	}
	// Erst jetzt oeffnen: Auftrag unterschrieben, Ausgeber tauglich, Zeit im Fenster.
	y, err = quantenSBasenOeffnen(d.key, d.adresse, q.BasenVerschluesselt, q.N, q.Validatoren, q.X, q.Inhaberin)
	if err != nil {
		return 0, 0, "", err
	}
	return von, bis, y, nil
}

// abschnittPraeparieren: Auftrag pruefen, eigene Messung holen, Werte,
// Anteile, Buendel; wartend ablegen. Derselbe Auftrag noch einmal: dieselben
// Werte und Anteile (neu verschluesselt).
func (d *quantenWDienst) abschnittPraeparieren(q QuantenSAbschnittAnfrage) (QuantenSAbschnittAntwort, error) {
	von, bis, yText, err := d.quantenSAbschnittPruefen(&q)
	if err != nil {
		return QuantenSAbschnittAntwort{}, err
	}
	auftragHash := sha256.Sum256([]byte(quantenSAbschnittAuftragNachricht(q)))
	vorher, _, err := d.laden(q.K)
	if err != nil {
		return QuantenSAbschnittAntwort{}, err
	}
	if vorher != nil {
		if vorher.Abschnitt == nil || vorher.Abschnitt.AuftragHash != hex.EncodeToString(auftragHash[:]) {
			return QuantenSAbschnittAntwort{}, quantenWFehler("schon ein anderer Auftrag fuer dieses K")
		}
		return d.abschnittAntwort(vorher)
	}
	mq := d.quelle()
	if mq == nil {
		return QuantenSAbschnittAntwort{}, quantenWFehler("dieser Validator hat keine eigene Messquelle")
	}
	// Grenzen vor der Messung (sonst verbraucht ein Auftrag ueber der Grenze
	// einen Datensatz) und noch einmal unter derselben Sperre beim Ablegen.
	if err := d.abschnittGrenzen(q.Praeger, q.mensch, q.N); err != nil {
		return QuantenSAbschnittAntwort{}, err
	}
	y, _ := quantenSBitsLesen(yText, bis-von)
	u, tw, x, _, err := mq.abschnitt(y)
	if err != nil {
		return QuantenSAbschnittAntwort{}, err
	}
	werte, err := quantenSAbschnittWerte(u, tw)
	if err != nil {
		return QuantenSAbschnittAntwort{}, err
	}
	st := &quantenSAbschnittStand{Von: von, Bis: bis, X: qsBitsText(x), Inhaberin: q.Inhaberin, InhaberinSchl: q.InhaberinSchluessel,
		Schluessel: slices.Clone(q.Schluessel), Stellen: slices.Clone(q.Stellen), StellenSchluessel: slices.Clone(q.StellenSchluessel),
		AuftragHash: hex.EncodeToString(auftragHash[:])}
	if q.BasenVerschluesselt != "" {
		st.BasenHash = quantenSBasenHash(q.BasenVerschluesselt)
	}
	for _, w := range werte {
		koeff := []string{w.Text(16)}
		for j := 1; j < q.T; j++ {
			c, err := rand.Int(rand.Reader, quantenWP)
			if err != nil {
				return QuantenSAbschnittAntwort{}, err
			}
			koeff = append(koeff, c.Text(16))
		}
		st.Koeff = append(st.Koeff, koeff)
	}
	switch q.ProbeArt {
	case 2:
		if err := st.probeV2(q.K, q.X, y, u, tw, x, werte); err != nil {
			return QuantenSAbschnittAntwort{}, err
		}
	case quantenSProbeKeine:
		z, err := quantenSZaehlung(y, u, tw, x)
		if err != nil {
			return QuantenSAbschnittAntwort{}, err
		}
		st.ProbeArt, st.Zaehlung = quantenSProbeKeine, [][2]int{z}
	}
	e := &quantenWTresorEintrag{K: q.K, N: q.N, T: q.T, Tol: q.Tol, X: q.X, Validatoren: slices.Clone(q.Validatoren), Zeit: q.Zeit,
		Praeger: q.Praeger, Mensch: q.mensch, Art: "s", Wartend: true, Abschnitt: st}
	roh, err := d.versiegeln(e)
	if err != nil {
		return QuantenSAbschnittAntwort{}, err
	}
	if err := d.abschnittAblegen(e, roh); err != nil {
		return QuantenSAbschnittAntwort{}, err
	}
	return d.abschnittAntwort(e)
}

// messquelleSetzen / quelle: die eigene Messquelle (unter d.mu, damit ein
// Wechsel waehrend laufender Anfragen sauber ist).
func (d *quantenWDienst) messquelleSetzen(q quantenSMessquelle) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.messquelle = q
}

func (d *quantenWDienst) quelle() quantenSMessquelle {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.messquelle
}

func (d *quantenWDienst) abschnittGrenzen(praeger, mensch string, n int) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.platzLocked(d.cs.quantenWJetzt(), praeger, mensch, "s", n)
}

// abschnittAblegen: den wartenden Eintrag ablegen -- unter derselben Sperre
// wie die erneute Pruefung der Grenzen (zwei Auftraege zugleich).
func (d *quantenWDienst) abschnittAblegen(e *quantenWTresorEintrag, roh []byte) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, da := d.eintraege[e.K]; da {
		return quantenWFehler("schon ein Auftrag fuer dieses K")
	}
	if err := d.platzLocked(d.cs.quantenWJetzt(), e.Praeger, e.Mensch, e.Art, e.N); err != nil {
		return err
	}
	if err := d.ablage.setzen(e.K, roh); err != nil {
		return err
	}
	d.eintraege[e.K] = quantenWKopfVon(e, roh)
	return nil
}

// abschnittVollenden: den wartenden Eintrag durch den vollstaendigen ersetzen,
// nur wenn ihn inzwischen niemand geaendert hat (alt ist noch sein Kopf, und
// seine Zeile steht noch da). Bei einem anderen Fehler der Ablage gilt danach,
// welche der beiden Zeilen dasteht (laden).
func (d *quantenWDienst) abschnittVollenden(alt *quantenWTresorKopf, neu *quantenWTresorEintrag, roh []byte) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.eintraege[alt.K] != alt {
		return quantenWFehler("Abschnitt: gleichzeitig geaendert")
	}
	kopf := quantenWKopfVon(neu, roh)
	if err := d.ablage.ersetzen(alt.K, alt.zeile, roh); err != nil {
		if !errors.Is(err, errQuantenWTresor) {
			unklar := *alt
			unklar.vielleicht = kopf
			d.eintraege[alt.K] = &unklar
		}
		return err
	}
	d.eintraege[alt.K] = kopf
	return nil
}

// abschnittAnteil: Anteil des Validators xv an Stelle Von+i (Polynom).
func quantenSAnteilAus(koeff []string, xv int) (*big.Int, error) {
	y := new(big.Int)
	for j := len(koeff) - 1; j >= 0; j-- {
		c, ok := new(big.Int).SetString(koeff[j], 16)
		if !ok {
			return nil, errors.New("Tresor: Koeffizient")
		}
		y.Mul(y, big.NewInt(int64(xv))).Add(y, c).Mod(y, quantenWP)
	}
	return y, nil
}

func (st *quantenSAbschnittStand) anteileFuer(xv int) ([]string, error) {
	out := make([]string, len(st.Koeff))
	for i, k := range st.Koeff {
		y, err := quantenSAnteilAus(k, xv)
		if err != nil {
			return nil, err
		}
		out[i] = y.Text(16)
	}
	return out, nil
}

func (st *quantenSAbschnittStand) wert(i int) (*big.Int, error) {
	w, ok := new(big.Int).SetString(st.Koeff[i][0], 16)
	if !ok {
		return nil, errors.New("Tresor: Wert")
	}
	return w, nil
}

// abschnittAntwort: Blaetter, x fuer die Inhaberin, Buendel; unterschrieben.
func (d *quantenWDienst) abschnittAntwort(e *quantenWTresorEintrag) (QuantenSAbschnittAntwort, error) {
	st := e.Abschnitt
	a := QuantenSAbschnittAntwort{K: e.K, X: e.X, Von: st.Von, Bis: st.Bis, Validator: d.adresse}
	for i := range st.Koeff {
		w, err := st.wert(i)
		if err != nil {
			return a, err
		}
		b := quantenWPruefsumme(e.K, st.Von+i, w)
		a.Blaetter = append(a.Blaetter, hex.EncodeToString(b[:]))
	}
	pubI, err := quantenSSchluesselPruefen(st.InhaberinSchl, st.Inhaberin)
	if err != nil {
		return a, err
	}
	fi, err := json.Marshal(map[string]interface{}{"dom": quantenSDomFuerInhaberin, "k": e.K, "von": st.Von, "bis": st.Bis, "x": st.X})
	if err != nil {
		return a, err
	}
	c, err := ecies.Encrypt(rand.Reader, ecies.ImportECDSAPublic(pubI), fi, nil, nil)
	if err != nil {
		return a, err
	}
	a.FuerInhaberin = hex.EncodeToString(c)
	for xv := 1; xv <= len(e.Validatoren); xv++ {
		if xv == e.X {
			a.Buendel, a.BuendelSig = append(a.Buendel, ""), append(a.BuendelSig, "")
			continue
		}
		pub, err := quantenSSchluesselPruefen(st.Schluessel[xv-1], e.Validatoren[xv-1])
		if err != nil {
			return a, err
		}
		an, err := st.anteileFuer(xv)
		if err != nil {
			return a, err
		}
		pakete, err := st.anteilOeffnungPakete(e.K, e.X, xv)
		if err != nil {
			return a, err
		}
		ch, sg, err := quantenSBuendelVersiegeln(d.key, pub, quantenSBuendelInhalt{K: e.K, Von: st.Von, Bis: st.Bis, Praeparator: e.X, Empfaenger: xv, Anteile: an, Oeffnung: pakete})
		if err != nil {
			return a, err
		}
		a.Buendel, a.BuendelSig = append(a.Buendel, ch), append(a.BuendelSig, sg)
	}
	a.Teile, a.Zaehlung = slices.Clone(st.Teile), slices.Clone(st.Zaehlung) // beide leer bei ProbeArt 0
	a.BasenHash = st.BasenHash
	a.Sig, err = quantenSUnterschreiben(d.key, quantenSAbschnittAntwortNachricht(a))
	return a, err
}

// probeV2: Salz, Teil-Hash und Zaehlung je Annahmestelle (s_kette.py
// Praeparator.probe_teil / probe_zaehlung). Der Validator kennt y, u, t und
// x seines Abschnitts, weil er die Messung selbst gemacht hat; er meldet nur
// Zahlen und einen gesalzenen Hash -- keine Stelle der Stichproben.
func (st *quantenSAbschnittStand) probeV2(K string, xv int, y, u, tw, x []int, werte []*big.Int) error {
	n := st.Bis - st.Von
	if len(y) != n || len(u) != n || len(tw) != n || len(x) != n || len(werte) != n {
		return errors.New("Stichprobe v2: Laengen")
	}
	st.ProbeArt, st.Salze, st.Teile, st.Zaehlung = 2, nil, nil, nil
	for b := 0; b < 2; b++ {
		var salz [32]byte
		if _, err := rand.Read(salz[:]); err != nil {
			return err
		}
		var stellen []int
		tr, fe := 0, 0
		for i, w := range werte {
			if quantenSStellenBit(w) != b {
				continue
			}
			stellen = append(stellen, st.Von+i)
			if y[i] == u[i] {
				tr++
				if x[i] != tw[i] {
					fe++
				}
			}
		}
		h := quantenSProbeTeilHash(K, b, xv, salz, stellen)
		st.Salze = append(st.Salze, hex.EncodeToString(salz[:]))
		st.Teile = append(st.Teile, hex.EncodeToString(h[:]))
		st.Zaehlung = append(st.Zaehlung, [2]int{tr, fe})
	}
	return nil
}

// quantenSZaehlung: (Treffer, Fehler) ueber alle Stellen eines Abschnitts, fuer einen
// Token fuer Zahlungen. Der Ausgeber zaehlt daraus vor der Ausgabe zusammen, ob seine
// Messung bestehen wird: Einen Token, der nicht besteht, bekommt er erst am Ende
// der Laufzeit zurueck.
func quantenSZaehlung(y, u, tw, x []int) (z [2]int, err error) {
	if len(u) != len(y) || len(tw) != len(y) || len(x) != len(y) {
		return z, errors.New("Zaehlung: Laengen")
	}
	for i := range y {
		if y[i] == u[i] {
			z[0]++
			if x[i] != tw[i] {
				z[1]++
			}
		}
	}
	return z, nil
}

// quantenSFuerInhaberinOeffnen: die Inhaberin liest x ihres Abschnitts.
func quantenSFuerInhaberinOeffnen(schl *ecdsa.PrivateKey, chiffrat, K string, von, bis int) ([]int, error) {
	if len(chiffrat) == 0 || len(chiffrat) > 2*(quantenWNMax+4096) || !kleinHex(chiffrat) {
		return nil, quantenWFehler("fuer die Inhaberin: Form")
	}
	c, _ := hex.DecodeString(chiffrat)
	roh, err := ecies.ImportECDSA(schl).Decrypt(c, nil, nil)
	if err != nil {
		return nil, quantenWFehler("fuer die Inhaberin: nicht fuer diesen Schluessel")
	}
	var in struct {
		Dom string `json:"dom"`
		K   string `json:"k"`
		Von int    `json:"von"`
		Bis int    `json:"bis"`
		X   string `json:"x"`
	}
	dec := json.NewDecoder(bytes.NewReader(roh))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil || in.Dom != quantenSDomFuerInhaberin || in.K != K || in.Von != von || in.Bis != bis {
		return nil, quantenWFehler("fuer die Inhaberin: passt nicht")
	}
	x, ok := quantenSBitsLesen(in.X, bis-von)
	if !ok {
		return nil, quantenWFehler("fuer die Inhaberin: x")
	}
	return x, nil
}

// ------------------------------------------------------------ Oeffnung

// oeffnungFuerStelle: die Werte des eigenen Abschnitts mit Stellen-Bit b,
// verschluesselt fuer die Annahmestelle b aus dem Auftrag.
func (d *quantenWDienst) oeffnungFuerStelle(K string, b int) (string, error) {
	if b != 0 && b != 1 {
		return "", quantenWFehler("Stelle 0 oder 1")
	}
	kopf := d.eintrag(K)
	if kopf == nil || !kopf.Abschnitt {
		return "", quantenWFehler("kein Abschnitt zu diesem K")
	}
	if kopf.ProbeArt == quantenSProbeKeine {
		return "", quantenWFehler("ein Token fuer Zahlungen hat keine Annahmestellen")
	}
	// Stichprobe v2: erst, wenn Bindung d und Wahl c auf der Kette stehen --
	// vorher weiss die Stelle nichts, was sie der Inhaberin verraten koennte
	// (Befund 5i, DEZENTRAL.md 16).
	if kopf.ProbeArt == 2 {
		tok := d.cs.quantenWJetzt().Token.hole(K)
		if tok == nil || tok.token == nil || tok.token.D == "" || tok.token.C == -1 {
			return "", quantenWFehler("Oeffnung erst nach Bindung und Wahl auf der Kette (Stichprobe v2)")
		}
		// Fuer den Nachweis nach dem Ende (quanten_s_nachweis.go): Bindung und
		// Wahl stehen -- jeder praeparierende Validator kommt hier vorbei,
		// bevor eine Stelle anmelden kann.
		d.endeMerken(K, kopf, tok.token)
		// Nichts vor der Finalitaet (wie die Anteile, quanten_w_validator.go):
		// faellt der Block der Bindung noch aus der Kette, haette eine
		// bestochene Stelle die Stichprobe gesehen, und die Inhaberin baende
		// danach mit diesem Wissen neu.
		if !d.reif(quantenSBindungSicht(K, tok.token)) {
			return "", quantenWFehler("Oeffnung erst, wenn Bindung und Wahl final sind (Stichprobe v2)")
		}
	}
	e, _, err := d.laden(K)
	if err != nil {
		return "", err
	}
	// Die Art der Stichprobe muss die sein, zu der oben geprueft wurde.
	if e == nil || e.Abschnitt == nil || e.Abschnitt.ProbeArt != kopf.ProbeArt {
		return "", quantenWFehler("kein Abschnitt zu diesem K")
	}
	st := e.Abschnitt
	if st.ProbeArt == 2 && len(st.Salze) != 2 {
		return "", errors.New("Tresor: Salze der Stichprobe v2")
	}
	pub, err := quantenSSchluesselPruefen(st.StellenSchluessel[b], st.Stellen[b])
	if err != nil {
		return "", err
	}
	werte := map[string]string{}
	for i := range st.Koeff {
		w, err := st.wert(i)
		if err != nil {
			return "", err
		}
		if quantenSStellenBit(w) == b {
			werte[strconv.Itoa(st.Von+i)] = w.Text(16)
		}
	}
	inhalt := map[string]interface{}{"dom": quantenSDomOeffnung, "k": K, "b": b, "x": e.X, "von": st.Von, "bis": st.Bis, "werte": werte}
	if st.ProbeArt == 2 {
		inhalt["salz"] = st.Salze[b] // fuer das Anmelden: die Kette rechnet den Teil-Hash nach
	}
	roh, err := json.Marshal(inhalt)
	if err != nil {
		return "", err
	}
	c, err := ecies.Encrypt(rand.Reader, ecies.ImportECDSAPublic(pub), roh, nil, nil)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(c), nil
}

// abschnittFuerInhaberin: was Inhaberin und Annahmestelle zu diesem K von
// DIESEM Validator brauchen (quanten_s_rollen.go) -- seine unterschriebene
// Antwort, die Buendel fuer die anderen Validatoren nur als Hashes. x steht
// nur fuer die Inhaberin verschluesselt darin; Blaetter, Teil-Hashes und
// Zaehlungen sind Bindungen ohne Geheimnis. Erst, wenn der Token auf der
// Kette steht, und nur bei Stichprobe v2: Bei der bisherigen Art kennen die
// Stellen ihre Stichprobe schon aus der Ausgabe, ein Token fuer Zahlungen hat
// keine Stellen.
func (d *quantenWDienst) abschnittFuerInhaberin(K string) (QuantenSPaketAbschnitt, error) {
	// Zuerst die Kette: vor der Ausgabe dieselbe Antwort, ob ein Abschnitt im
	// Tresor liegt oder nicht -- der Endpunkt verraet nicht, was vorbereitet ist.
	if tok := d.cs.quantenWJetzt().Token.hole(K); tok == nil || tok.token == nil {
		return QuantenSPaketAbschnitt{}, quantenWFehler("erst, wenn der Token auf der Kette steht")
	}
	kopf := d.eintrag(K)
	if kopf == nil || !kopf.Abschnitt {
		return QuantenSPaketAbschnitt{}, quantenWFehler("kein Abschnitt zu diesem K")
	}
	if kopf.ProbeArt != 2 {
		return QuantenSPaketAbschnitt{}, quantenWFehler("nur bei Stichprobe v2")
	}
	e, _, err := d.laden(K)
	if err != nil {
		return QuantenSPaketAbschnitt{}, err
	}
	if e == nil || e.Abschnitt == nil {
		return QuantenSPaketAbschnitt{}, quantenWFehler("kein Abschnitt zu diesem K")
	}
	a, err := d.abschnittAntwort(e)
	if err != nil {
		return QuantenSPaketAbschnitt{}, err
	}
	return quantenSPaketAbschnittAus(a), nil
}

// quantenSBindungSicht: Schluessel der Sichtung von Bindung d und Wahl c
// eines Tokens (fuer reif); aendert sich d oder c, ist es eine neue Sichtung.
func quantenSBindungSicht(K string, t *quantenSToken) string {
	h := sha256.Sum256([]byte(fmt.Sprintf("%s|%d", t.D.hex(), t.C)))
	return "s2|" + K + "|" + hex.EncodeToString(h[:])
}

// quantenSOeffnungEntschluesseln: die Annahmestelle liest die Oeffnung von
// Validator x (Abschnitt [von, bis)); jede Stelle muss darin liegen.
func quantenSOeffnungEntschluesseln(schl *ecdsa.PrivateKey, chiffrat, K string, b, x, von, bis int) (map[int]*big.Int, error) {
	out, salz, err := quantenSOeffnungLesen(schl, chiffrat, K, b, x, von, bis)
	if err == nil && salz != nil {
		return nil, quantenWFehler("Oeffnung: Stichprobe v2 (mit Salz) erwartet keine Ladung wie bisher")
	}
	return out, err
}

// quantenSOeffnungEntschluesselnV2: dasselbe fuer die Stichprobe v2 -- mit
// dem Salz des Teil-Hashes (32 Byte); ohne Salz abgewiesen.
func quantenSOeffnungEntschluesselnV2(schl *ecdsa.PrivateKey, chiffrat, K string, b, x, von, bis int) (map[int]*big.Int, [32]byte, error) {
	out, salz, err := quantenSOeffnungLesen(schl, chiffrat, K, b, x, von, bis)
	if err != nil {
		return nil, [32]byte{}, err
	}
	if salz == nil {
		return nil, [32]byte{}, quantenWFehler("Oeffnung: Salz der Stichprobe v2 fehlt")
	}
	return out, *salz, nil
}

func quantenSOeffnungLesen(schl *ecdsa.PrivateKey, chiffrat, K string, b, x, von, bis int) (map[int]*big.Int, *[32]byte, error) {
	if len(chiffrat) == 0 || len(chiffrat) > quantenSBuendelHoechstens || !kleinHex(chiffrat) {
		return nil, nil, quantenWFehler("Oeffnung: Form")
	}
	c, _ := hex.DecodeString(chiffrat)
	roh, err := ecies.ImportECDSA(schl).Decrypt(c, nil, nil)
	if err != nil {
		return nil, nil, quantenWFehler("Oeffnung: nicht fuer diese Stelle")
	}
	var in struct {
		Dom   string            `json:"dom"`
		K     string            `json:"k"`
		B     int               `json:"b"`
		X     int               `json:"x"`
		Von   int               `json:"von"`
		Bis   int               `json:"bis"`
		Werte map[string]string `json:"werte"`
		Salz  *string           `json:"salz"`
	}
	dec := json.NewDecoder(bytes.NewReader(roh))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil || in.Dom != quantenSDomOeffnung || in.K != K || in.B != b || in.X != x || in.Von != von || in.Bis != bis {
		return nil, nil, quantenWFehler("Oeffnung: passt nicht")
	}
	var salz *[32]byte
	if in.Salz != nil {
		h, ok := quantenWHex32(*in.Salz)
		if !ok {
			return nil, nil, quantenWFehler("Oeffnung: Salz")
		}
		salz = &h
	}
	out := map[int]*big.Int{}
	for si, wh := range in.Werte {
		i, err := strconv.Atoi(si)
		if err != nil || i < von || i >= bis || len(wh) == 0 || len(wh) > 33 || !kleinHex(wh) {
			return nil, nil, quantenWFehler("Oeffnung: Stelle %q", si)
		}
		w, ok := new(big.Int).SetString(wh, 16)
		if !ok {
			return nil, nil, quantenWFehler("Oeffnung: Wert %q", si)
		}
		out[i] = w
	}
	return out, salz, nil
}

// ------------------------------------------------------------ Bestaetigen

// bestaetigenAbschnitt: der wartende Eintrag wird mit den Buendeln der anderen
// vollstaendig, dann dieselbe Bestaetigung wie bei der Ausgabe mit einem
// Auftrag. Fail-closed: kein wartender Eintrag, anderer Auftrag, ein Buendel
// nicht vom Praeparator oder nicht fuer diesen Validator, eigene Blaetter
// anders, Blaetter ergeben nicht die Wurzel.
func (d *quantenWDienst) bestaetigenAbschnitt(q QuantenWBestaetigenAnfrage) (string, string, error) {
	q.K = strings.ToLower(strings.TrimSpace(q.K))
	if !istHash64(q.K) || q.Art != "s" || len(q.Anteile) != 0 {
		return "", "", quantenWFehler("Abschnitt: K, Art oder Anteile")
	}
	e, kopf, err := d.laden(q.K)
	if err != nil {
		return "", "", err
	}
	if e == nil || e.Abschnitt == nil {
		return "", "", quantenWFehler("Abschnitt: kein Abschnitt zu diesem K")
	}
	v := len(e.Validatoren)
	q.Praeger = strings.ToLower(strings.TrimSpace(q.Praeger))
	if q.N != e.N || q.T != e.T || q.Tol != e.Tol || q.X != e.X || q.Zeit != e.Zeit || q.Praeger != e.Praeger ||
		!slices.Equal(q.Validatoren, e.Validatoren) || len(q.Buendel) != v || len(q.BuendelSig) != v || len(q.Blaetter) != q.N {
		return "", "", quantenWFehler("Abschnitt: passt nicht zum Auftrag")
	}
	// Bei einem Token fuer Zahlungen gibt es keine Stichproben. Ein Auftrag mit
	// leerer Liste gilt darum nur fuer ihn, und seiner fuer keinen anderen.
	var proben [2][32]byte
	ok := len(q.Proben) == 2
	if e.Abschnitt.ProbeArt == quantenSProbeKeine {
		ok = len(q.Proben) == 0
	}
	for i := 0; ok && i < len(q.Proben); i++ {
		proben[i], ok = quantenWHex32(q.Proben[i])
	}
	wurzel, okW := quantenWHex32(q.Wurzel)
	if !ok || !okW {
		return "", "", quantenWFehler("Abschnitt: Stichproben-Bindungen oder Wurzel")
	}
	if !kanonischeSignatur(q.PraegerSig) || verifyPersonalSign(quantenWDienstAuftrag(q), q.PraegerSig, q.Praeger) != nil {
		return "", "", quantenWFehler("Abschnitt: Bestaetigung nicht vom Ausgeber beauftragt")
	}
	if !e.Wartend {
		// Schon bestaetigt: derselbe Auftrag bekommt dieselbe Bestaetigung.
		if e.Wurzel != q.Wurzel || !slices.Equal(e.Blaetter, q.Blaetter) || !slices.Equal(e.Proben, q.Proben) {
			return "", "", quantenWFehler("Abschnitt: schon bestaetigt (anderer Auftrag)")
		}
		return d.bestaetigungSUnterschreiben(q, wurzel, proben, e.Abschnitt.ProbeArt)
	}
	blaetter := make([][32]byte, q.N)
	for i, h := range q.Blaetter {
		b, ok := quantenWHex32(h)
		if !ok {
			return "", "", quantenWFehler("Abschnitt: Blatt %d", i)
		}
		blaetter[i] = b
	}
	if quantenWMerkleWurzel(blaetter) != wurzel {
		return "", "", quantenWFehler("Abschnitt: Blaetter ergeben nicht die Wurzel")
	}
	st := e.Abschnitt
	eigen, err := st.anteileFuer(e.X)
	if err != nil {
		return "", "", err
	}
	anteile := make([]string, q.N)
	for i := range st.Koeff {
		w, err := st.wert(i)
		if err != nil {
			return "", "", err
		}
		if quantenWPruefsumme(q.K, st.Von+i, w) != blaetter[st.Von+i] {
			return "", "", quantenWFehler("Abschnitt: eigenes Blatt %d anders", st.Von+i)
		}
		anteile[st.Von+i] = eigen[i]
	}
	var oeffnungen map[string][]string
	for xv := 1; xv <= v; xv++ {
		if xv == e.X {
			if q.Buendel[xv-1] != "" || q.BuendelSig[xv-1] != "" {
				return "", "", quantenWFehler("Abschnitt: Buendel an sich selbst")
			}
			continue
		}
		von, bis, _ := quantenSAbschnitt(q.N, v, xv)
		an, pakete, err := quantenSBuendelOeffnenPakete(d.key, q.Buendel[xv-1], q.BuendelSig[xv-1], e.Validatoren[xv-1], q.K, xv, e.X, von, bis)
		if err != nil {
			return "", "", err
		}
		// Stichprobe v2: ohne die Pakete fuer die Annahmestellen kein
		// Bestaetigen -- sonst haengt das Laden wieder allein am Praeparator.
		if st.ProbeArt == 2 {
			if len(pakete) != 2 {
				return "", "", quantenWFehler("Abschnitt: Buendel von %d ohne Pakete fuer die Annahmestellen (Stichprobe v2)", xv)
			}
			if oeffnungen == nil {
				oeffnungen = map[string][]string{}
			}
			oeffnungen[strconv.Itoa(xv)] = pakete
		}
		for i, y := range an {
			anteile[von+i] = y.Text(16)
		}
	}
	for i, y := range anteile {
		if y == "" {
			return "", "", quantenWFehler("Abschnitt: Anteil %d fehlt", i)
		}
	}
	if _, err := neuerQuantenSToken(q.N, d.adresse, [32]byte{}, 1, proben, q.T, v, q.Tol); err != nil {
		return "", "", err
	}
	neu := *e
	neu.Wartend, neu.Wurzel, neu.Anteile, neu.Blaetter, neu.Proben = false, q.Wurzel, anteile, slices.Clone(q.Blaetter), slices.Clone(q.Proben)
	neu.AnteilOeffnung = oeffnungen
	roh, err := d.versiegeln(&neu)
	if err != nil {
		return "", "", err
	}
	if err := d.abschnittVollenden(kopf, &neu, roh); err != nil {
		return "", "", err
	}
	return d.bestaetigungSUnterschreiben(q, wurzel, proben, st.ProbeArt)
}

// ------------------------------------------------------------ Endpunkte

func (a *APIServer) handleQuantenSAbschnitt(w http.ResponseWriter, r *http.Request) {
	writeJSONCORS(w)
	if r.Method != http.MethodPost {
		jsonError(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	d := a.state.quantenWDienstJetzt()
	if d == nil || !quantenWAktiv(time.Now().Unix()) {
		jsonError(w, "quantum money validator service not active", http.StatusConflict)
		return
	}
	if !burstErlaubt("quanten-w-dienst:"+erneuerungsAbsender(r), burstQuantenWDienstJeIP, burstFenster) {
		jsonError(w, "too many requests from this address", http.StatusTooManyRequests)
		return
	}
	var q QuantenSAbschnittAnfrage
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, quantenSAbschnittKoerperMax))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&q); err != nil {
		jsonError(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	var out QuantenSAbschnittAntwort
	if !d.mitPlatz(w, r, "Abschnitt", func() (err error) { out, err = d.abschnittPraeparieren(q); return }) {
		return
	}
	json.NewEncoder(w).Encode(out)
}

// handleQuantenSSchluessel: der oeffentliche Schluessel dieses Validators
// (fuer die Buendel an ihn). Wer ihn abruft, prueft ihn gegen die Adresse
// (quantenSSchluesselPruefen) -- ein falscher Schluessel faellt dort auf.
func (a *APIServer) handleQuantenSSchluessel(w http.ResponseWriter, r *http.Request) {
	writeJSONCORS(w)
	d := a.state.quantenWDienstJetzt()
	if d == nil || !quantenWAktiv(time.Now().Unix()) {
		jsonError(w, "quantum money validator service not active", http.StatusConflict)
		return
	}
	json.NewEncoder(w).Encode(map[string]string{"validator": d.adresse, "schluessel": hex.EncodeToString(ethcrypto.FromECDSAPub(&d.key.PublicKey))})
}

// handleQuantenSFuerInhaberin: GET /api/quanten-w/validator/fuer-inhaberin?k=
// -- der Abschnitt dieses Validators fuer Inhaberin und Annahmestelle
// (abschnittFuerInhaberin). Oeffentlich und nur lesend; begrenzt wie die
// anderen Anfragen an den Dienst.
func (a *APIServer) handleQuantenSFuerInhaberin(w http.ResponseWriter, r *http.Request) {
	writeJSONCORS(w)
	if r.Method != http.MethodGet {
		jsonError(w, "GET only", http.StatusMethodNotAllowed)
		return
	}
	d := a.state.quantenWDienstJetzt()
	if d == nil || !quantenWAktiv(time.Now().Unix()) {
		jsonError(w, "quantum money validator service not active", http.StatusConflict)
		return
	}
	if !burstErlaubt("quanten-w-dienst:"+erneuerungsAbsender(r), burstQuantenWDienstJeIP, burstFenster) {
		jsonError(w, "too many requests from this address", http.StatusTooManyRequests)
		return
	}
	K := strings.ToLower(r.URL.Query().Get("k"))
	if !istHash64(K) {
		jsonError(w, "k", http.StatusBadRequest)
		return
	}
	var out QuantenSPaketAbschnitt
	if !d.mitPlatz(w, r, "Abschnitt fuer die Inhaberin", func() (err error) { out, err = d.abschnittFuerInhaberin(K); return }) {
		return
	}
	json.NewEncoder(w).Encode(out)
}

func (a *APIServer) handleQuantenSOeffnung(w http.ResponseWriter, r *http.Request) {
	writeJSONCORS(w)
	d := a.state.quantenWDienstJetzt()
	if d == nil || !quantenWAktiv(time.Now().Unix()) {
		jsonError(w, "quantum money validator service not active", http.StatusConflict)
		return
	}
	if !burstErlaubt("quanten-w-dienst:"+erneuerungsAbsender(r), burstQuantenWDienstJeIP, burstFenster) {
		jsonError(w, "too many requests from this address", http.StatusTooManyRequests)
		return
	}
	K := strings.ToLower(r.URL.Query().Get("k"))
	b, err := strconv.Atoi(r.URL.Query().Get("b"))
	if !istHash64(K) || err != nil {
		jsonError(w, "k, b", http.StatusBadRequest)
		return
	}
	var c string
	if !d.mitPlatz(w, r, "Oeffnung", func() (err error) { c, err = d.oeffnungFuerStelle(K, b); return }) {
		return
	}
	json.NewEncoder(w).Encode(map[string]interface{}{"k": K, "b": b, "validator": d.adresse, "oeffnung": c})
}
