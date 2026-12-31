package keeper

// QUANTENGELD VARIANTE W UND S -- STUFE W2d: DER DIENST DER VALIDATOREN
// (laeuft ab quantenWAbUnix, im Hauptnetz seit 17.11.2026 17:00 UTC)
//
// Was ein Validator einer W-Note tun muss, damit die Kette sie pruefen kann
// (Regeln: quanten_w*.go, Spezifikation wiesner_kette.py):
//
//   - TRESOR: seine Anteile (je Stelle ein Shamir-Anteil an x = seine Nummer),
//     die Merkle-Blaetter (fuer die Pfade) und das Geheimnis seiner Hash-Kette.
//     Verschluesselt abgelegt (AES-256-GCM, Schluessel aus dem Signierschluessel
//     des Knotens, K als Zusatzdaten), begrenzt (quanten_w_dienst_grenzen.go).
//     Im Speicher bleibt je Eintrag nur sein Kopf (quanten_w_tresor.go).
//   - BESTAETIGEN (POST /api/quanten-w/validator/bestaetigen, vom Praeger):
//     prueft Form, Groessen, Toleranz/k_note, seine Nummer, das Zeitfenster
//     und dass die Blaetter genau die Wurzel ergeben; erzeugt das Geheimnis,
//     legt alles ab und unterschreibt die Bestaetigung (EIP-191 seiner
//     Signieradresse) mit seinem Anker.
//   - ANTEILE HERAUSGEBEN (GET /api/quanten-w/validator/anteile): seine Anteile
//     und Pfade fuer einen Teil der gezogenen Stellen -- NUR wenn auf der Kette
//     die Anfrage mit dieser Nummer offen ist UND ihre Antwort schon steht.
//     Vorher wuerde der Halter die Geheimnisse der Aufforderung erfahren und
//     koennte faelschen (fail-closed).
//   - NICHTS VOR DER FINALITAET (reif): den Wert der Hash-Kette gibt der
//     Dienst erst heraus, wenn die ANFRAGE final ist, die Anteile erst, wenn
//     die ANTWORT final ist. "Die Antwort steht" im eigenen Zustand reicht
//     nicht: faellt ihr Block noch aus der Kette, haette der Anfragende die
//     Anteile gesehen und reichte danach die richtige Antwort ein -- jede
//     Faelschung ginge durch. Ebenso koennte er nach dem Zufall seine Anfrage
//     in anderer Groesse neu unterbringen und sich die Aufforderung
//     aussuchen. Final heisst: der Stand wurde bei DAG-Hoehe h gesehen,
//     steht unveraendert da, und der finalisierte Checkpoint hat h erreicht
//     (darunter ordnet kein Knoten mehr um, finality.go). Ohne Quelle fuer
//     Hoehe und Finalitaet wird nichts reif (fail-closed).
//   - HINTERGRUND (quantenWDienst.takt): eigenen Zufall einreichen, sobald eine
//     Anfrage auf ihn wartet; Teile der Offenlegung sammeln (eigene Anteile +
//     die der anderen Validatoren von den Nachbarn des Knotens und aus
//     QUANTEN_W_PEERS) und einreichen; abgelaufene Fristen einreichen; Noten
//     und Token nach ihrer Laufzeit beenden (quanten_w_laufzeit.go); tote
//     Noten aus dem Tresor entfernen.
//
// Jeder Knoten prueft jede eingereichte Transaktion selbst (Pruefsummen,
// Hash-Ketten): der Dienst ist bequem, nicht vertraut. Ein falscher Anteil
// eines Nachbarn faellt an der Pruefsumme auf; dann wird eine andere Auswahl
// versucht (hoechstens quantenWSammelVersuche).
//
// NACHBARN SIND FREMDE. Die Liste kommt aus den Sync-Peers und Seeds des
// Knotens (QuantenWNachbarn) -- dorthin kommt jeder oeffentliche Knoten.
// Deshalb: nur oeffentliche Adressen, DNS einmal aufgeloest, keine
// Weiterleitung (fremdKlient, wie jeder Abruf an eine Adresse, die nicht der
// Betreiber gesetzt hat); alle gleichzeitig unter EINER Frist (ein Nachbar,
// der nicht antwortet, haelt den Takt nicht auf); und jede Ausgabe ist vom
// Validator unterschrieben, dessen Anteile sie traegt (quantenWAnteilEcht).
// Ohne die Unterschrift belegte ein Fremder, der schneller antwortet, mit
// erfundenen Anteilen jeden Platz, und keine Auswahl passte je.

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ethereum/go-ethereum/accounts"
	"github.com/ethereum/go-ethereum/crypto"
)

const (
	// Die Grenzen des Tresors vor dem Stichtag der Wurzel je Eintrag; danach
	// quantenWDienstGrenzenFuer.
	quantenWTresorHoechstens = 64
	// Noch nicht gepraegte Bestaetigungen: hoechstens so viele insgesamt
	// (sonst belegt ein Fremder den Tresor -- Sicherheitspruefung W2d).
	quantenWOffeneHoechstens = 32
	// Je Praeger hoechstens so viele Eintraege, die einen Platz belegen:
	// noch nicht gepraegt, oder als Note bzw. Token lebend (belegtLocked). Ab
	// dem Stichtag gilt die Zahl nur noch fuer die noch nicht gepraegten.
	// Zaehlte die Grenze nur die noch nicht gepraegten, belegte ein Mensch
	// mit 16 AEQ Deckung nach und nach alle Plaetze einer Art im Register
	// (quantenWNotenHoechstens, quantenWTokenHoechstens) und sperrte jede
	// weitere Ausgabe (OFFEN Nr. 65, Weg A). Der Dienst zaehlt je Adresse, ab
	// dem Stichtag je Mensch wie die Kette (quanten_w_mensch.go), und nur, was
	// er selbst bestaetigt hat.
	quantenWJePraegerHoechstens = 4
	quantenWDomAuftrag          = "aequitas-quanten-w-auftrag-v2"
	// Bestaetigen: n bis 16384 Anteile (~34 Zeichen) und Blaetter (~66 Zeichen).
	quantenWTresorKoerperMax = 2 << 20
	quantenWDienstTakt       = 5 * time.Second
	quantenWPeerZeit         = 5 * time.Second
	// Sind schon t Validatoren beisammen, wird auf weitere (fuer andere
	// Auswahlen, falls einer falsche Anteile liefert) nur so lange gewartet.
	quantenWPeerNachlauf    = time.Second
	quantenWPeerAntwortMax  = 256 << 10
	quantenWPeersHoechstens = 32
	quantenWSammelVersuche  = 8
	// Staffel beim Offenlegen (Beobachtung aus #549): je Versuch EIN
	// zustaendiger Validator (quantenWZustaendig) reicht die Teile ohne Pause
	// nacheinander ein, hoechstens quantenWTeileJeTakt je Takt; die anderen
	// springen fuer einen Teil ein, der quantenWStaffelWarten lang offen
	// ist. Vorher reichten alle jeden Teil gleichzeitig ein (die meisten
	// abgewiesen, gegen die Burst-Grenze), und bei k_note = 5200 (82 Teile)
	// dauerte die Offenlegung mit einem Teil je Takt ~7 Minuten.
	quantenWTeileJeTakt   = 8
	quantenWStaffelWarten = 2 * int64(quantenWDienstTakt/time.Second)
	// So lange darf ein Takt hoechstens einreichen und auf Nachbarn oder den
	// Stand warten; was offen bleibt, kommt im naechsten Takt (reihenfolge).
	quantenWTaktZeit        = 30 * time.Second
	burstQuantenWDienstJeIP = 30
	quantenWDomTresor       = "aequitas-quanten-w-tresor-v1|"
	quantenWDomAnteil       = "aequitas-quanten-w-anteil-v1|"
)

// quantenWTresorEintrag: was ein Validator zu einer Note haelt. Abgelegt
// verschluesselt; Klartext nur, solange ihn jemand braucht (laden).
type quantenWTresorEintrag struct {
	K           string   `json:"k"`
	N           int      `json:"n"`
	T           int      `json:"t"`
	Tol         int      `json:"tol"`
	X           int      `json:"x"`
	Validatoren []string `json:"validatoren"`
	Wurzel      string   `json:"wurzel"`
	Zeit        int64    `json:"zeit"`
	Geheim      string   `json:"geheim"`
	Anteile     []string `json:"anteile"`  // hex, je Stelle der eigene Anteil
	Blaetter    []string `json:"blaetter"` // hex, Merkle-Blaetter
	Praeger     string   `json:"praeger"`
	// Mensch: der Mensch hinter dem Praeger beim Ablegen (quantenWPraegerTauglich).
	// Leer bei Eintraegen einer Fassung, die ihn noch nicht merkte.
	Mensch string `json:"mensch,omitempty"`
	// Variante S (quanten_w_s_kette.go): "s" und die zwei Stichproben-
	// Bindungen; ohne Hash-Kette (Geheim leer).
	Art    string   `json:"art,omitempty"`
	Proben []string `json:"proben,omitempty"`
	// Ausgabe in Abschnitten (quanten_s_abschnitt_dienst.go): Wartend = nur
	// der eigene Abschnitt ist praepariert, noch keine Bestaetigung. Solange
	// gilt der Eintrag wie ein offener Auftrag (Grenzen, Aufraeumen).
	Wartend   bool                    `json:"wartend,omitempty"`
	Abschnitt *quantenSAbschnittStand `json:"abschnitt,omitempty"`
	// AnteilOeffnung: je anderer Praeparator x (dezimal) die zwei Pakete,
	// die er diesem Validator fuer die Annahmestellen mitgab (R9,
	// quanten_s_anteil_oeffnung.go). Nur bei Stichprobe v2.
	AnteilOeffnung map[string][]string `json:"anteil_oeffnung,omitempty"`
}

// quantenWAblage: wohin der Tresor schreibt (Datenbank oder Speicher).
type quantenWAblage interface {
	// jede: f fuer jede Zeile, eine nach der anderen; der erste Fehler von f
	// bricht ab und kommt unveraendert zurueck.
	jede(f func(k string, b []byte) error) error
	// lesen: die Zeile zu k; nil = keine.
	lesen(k string) ([]byte, error)
	// setzen: die Zeile zu einem k ohne Kopf. Steht schon eine da (ein frueheres
	// setzen meldete einen Fehler und schrieb trotzdem), ersetzt es sie.
	setzen(k string, b []byte) error
	// ersetzen: die Zeile zu k durch b, wenn noch die mit SHA-256 alt dasteht,
	// sonst errQuantenWTresor und nichts ist geaendert.
	ersetzen(k string, alt [32]byte, b []byte) error
	loeschen(k string) error
}

type quantenWSpeicherAblage struct {
	mu sync.Mutex
	m  map[string][]byte
}

func (s *quantenWSpeicherAblage) jede(f func(string, []byte) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, v := range s.m {
		if err := f(k, slices.Clone(v)); err != nil {
			return err
		}
	}
	return nil
}
func (s *quantenWSpeicherAblage) lesen(k string) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.m[k]), nil
}
func (s *quantenWSpeicherAblage) setzen(k string, b []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.m == nil {
		s.m = map[string][]byte{}
	}
	s.m[k] = append([]byte(nil), b...)
	return nil
}
func (s *quantenWSpeicherAblage) ersetzen(k string, alt [32]byte, b []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if sha256.Sum256(s.m[k]) != alt {
		return errQuantenWTresor
	}
	s.m[k] = slices.Clone(b)
	return nil
}
func (s *quantenWSpeicherAblage) loeschen(k string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.m, k)
	return nil
}

type quantenWDBAblage struct{ db *sql.DB }

func (d quantenWDBAblage) jede(f func(string, []byte) error) error {
	rows, err := d.db.Query(`SELECT k, daten FROM quanten_w_tresor`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var k string
		var b []byte
		if err := rows.Scan(&k, &b); err != nil {
			return err
		}
		if err := f(k, b); err != nil {
			return err
		}
	}
	return rows.Err()
}
func (d quantenWDBAblage) lesen(k string) ([]byte, error) {
	ctx, abbrechen := context.WithTimeout(context.Background(), quantenWLesenFrist)
	defer abbrechen()
	var b []byte
	err := d.db.QueryRowContext(ctx, `SELECT daten FROM quanten_w_tresor WHERE k = $1`, k).Scan(&b)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return b, err
}

// setzen und ersetzen ueberschreiben nie eine Zeile, die der Aufrufer nicht
// kennt. Reisst die Verbindung, kann die Datenbank den Befehl noch spaeter
// ausfuehren; eine Zeile, die der Dienst inzwischen geschrieben und bestaetigt
// hat, bleibt dann stehen.
func (d quantenWDBAblage) setzen(k string, b []byte) error {
	if neu, err := d.eine(`INSERT INTO quanten_w_tresor (k, daten) VALUES ($1, $2) ON CONFLICT (k) DO NOTHING`, k, b); err != nil || neu {
		return err
	}
	alt, err := d.lesen(k)
	if err != nil {
		return err
	}
	return d.ersetzen(k, sha256.Sum256(alt), b)
}
func (d quantenWDBAblage) ersetzen(k string, alt [32]byte, b []byte) error {
	// Steht b schon da, ist es gut: database/sql wiederholt den Befehl nach einem Abriss.
	neu := sha256.Sum256(b)
	ersetzt, err := d.eine(`UPDATE quanten_w_tresor SET daten = $2 WHERE k = $1 AND sha256(daten) IN ($3, $4)`, k, b, alt[:], neu[:])
	if err == nil && !ersetzt {
		err = errQuantenWTresor
	}
	return err
}

// eine: Hat der Befehl genau eine Zeile geschrieben?
func (d quantenWDBAblage) eine(befehl string, args ...any) (bool, error) {
	r, err := d.db.Exec(befehl, args...)
	if err != nil {
		return false, err
	}
	n, err := r.RowsAffected()
	return n == 1, err
}
func (d quantenWDBAblage) loeschen(k string) error {
	_, err := d.db.Exec(`DELETE FROM quanten_w_tresor WHERE k = $1`, k)
	return err
}

// quantenWZaehler: was ein Dienst getan hat -- nur Zaehler, kein Inhalt
// (keine Anteile, keine Stellen). Macht nachvollziehbar, woran eine
// Offenlegung haengt (etwa zwei Validatoren, die sich gegenseitig
// behindern), ohne die Knotenprotokolle zu brauchen.
type quantenWZaehler struct {
	eingereicht     atomic.Int64 // Teile, die der eigene Knoten angenommen hat
	abgewiesen      atomic.Int64 // Teile, die er abgewiesen hat
	eingesprungen   atomic.Int64 // Versuche, fuer die dieser Dienst als Ersatz einsprang
	nachbarAbfragen atomic.Int64 // Runden, in denen die Nachbarn gefragt wurden
	restGenutzt     atomic.Int64 // Teile aus dem Rest eines gekuerzten Teils
}

// Zaehlerstand: die Zaehler als Abbild (fuer Tests, Status, Pilot).
func (d *quantenWDienst) Zaehlerstand() map[string]int64 {
	z := &d.zaehler
	return map[string]int64{
		"eingereicht": z.eingereicht.Load(), "abgewiesen": z.abgewiesen.Load(),
		"eingesprungen": z.eingesprungen.Load(), "nachbar_abfragen": z.nachbarAbfragen.Load(),
		"rest_genutzt": z.restGenutzt.Load(),
	}
}

// quantenWDienst: Tresor und Hintergrundarbeit eines Validators.
type quantenWDienst struct {
	zaehler   quantenWZaehler
	mu        sync.Mutex
	cs        *ChainState
	key       *ecdsa.PrivateKey
	adresse   string
	aead      cipher.AEAD
	ablage    quantenWAblage
	eintraege map[string]*quantenWTresorKopf
	// plaetze: fuer Anfragen, die mit ganzen Eintraegen arbeiten (mitPlatz).
	plaetze chan struct{}
	// peers: vom Betreiber gesetzt (QUANTEN_W_PEERS, auch private Netze),
	// abgerufen ueber client. nachbarn: die Nachbarn des Knotens -- nur
	// Adressen, die erlaubt zulaesst, abgerufen ueber fremd.
	// peerZeit/nachlauf: Fristen eines Abrufs (Tests verkuerzen sie).
	peers    []string
	client   *http.Client
	nachbarn func() []string
	erlaubt  func(string) bool
	fremd    *http.Client
	peerZeit time.Duration
	nachlauf time.Duration
	taktZeit time.Duration
	// einreichen: eine W-Transaktion an die Kette (im Betrieb ueber die
	// eigene API zum Leiter; in Tests direkt).
	einreichen func(art string, q QuantenWAngaben) error
	// jeFenster: so viele Einreichungen nimmt der Knoten je burstFenster von
	// einem Absender an (StarteQuantenWDienst; 0 = keine Grenze, nur Tests).
	// gebucht: wann dieser Dienst zuletzt eingereicht hat, hoechstens
	// jeFenster Zeiten (senden). Unter mu.
	jeFenster int
	gebucht   []time.Time
	// pauseBis: Der Knoten nahm gerade nichts an; bis dahin reicht dieser
	// Dienst nichts ein (senden). Unter mu.
	pauseBis time.Time
	// voll: die Nachbarn (URL), die in diesem Takt keine Anfrage mehr annahmen.
	// vollZuerst: wie viele es schon beim ersten Eintrag waren, fuer den dieser
	// Takt fragte; -1: noch keiner (nachbarAnteile). Nur der Takt benutzt beide.
	voll       map[string]bool
	vollZuerst int
	// stumm: je K die wievielte Einreichung ohne Antwort des Knotens es zuletzt
	// war (stummNr zaehlt mit); leer, sobald ein Takt ohne eine solche auskam
	// (senden, reihenfolge, takt). Unter mu.
	stumm   map[string]int
	stummNr int
	// gescheitert: je K, wann dieser Dienst zuletzt nicht weiterkam; bis er
	// selbst wieder einen Teil einreicht oder der Versuch endet (ausgangMerken,
	// reihenfolge). gescheitertNr zaehlt mit. Unter mu.
	gescheitert   map[string]quantenWScheitern
	gescheitertNr int
	// ablaufVersucht: je Art und K eines abgelaufenen Eintrags, wann dieser
	// Dienst es zuletzt einreichte (ablaufEinreichen). Nur der Takt benutzt es.
	ablaufVersucht map[string]int64
	jetzt          func() int64
	// hoehe: DAG-Hoehe dieses Knotens; final: Hoehe des finalisierten
	// Checkpoints (StarteQuantenWDienst setzt beide). sicht: bei welcher
	// Hoehe ein Stand zum ersten Mal gesehen wurde (reif); durch den Tresor
	// begrenzt, der Takt vergisst, was es nicht mehr gibt.
	hoehe func() int64
	final func() int64
	sicht map[string]int64
	// blockZeit: Zeit des neuesten Blocks dieses Knotens, 0 = unbekannt. Erst wenn
	// sie weit genug ist, gilt etwas als nie ausgegeben (takt).
	blockZeit func() int64
	// faellig: je Versuch (K, index), den ein anderer zuerst einreichen soll,
	// wo er stand, als die Wartezeit der Staffel begann, und wann das war
	// (darfEinreichen); wie sicht begrenzt und aufgeraeumt.
	faellig map[string]quantenWMarke
	// gesendet: wann dieser Dienst einen Teil (K, Versuch, ab) zuletzt
	// eingereicht hat; wie sicht begrenzt und aufgeraeumt. Bei Zahlungen zaehlt
	// auch der Versuch, den der Knoten abwies oder dem Anteile fehlten.
	gesendet map[string]int64
	// eingesprungen: Versuche (K, index), fuer die dieser Dienst anstelle
	// des Zustaendigen eingereicht hat -- er macht ohne Wartezeit weiter,
	// hoechstens bis zu dieser Stelle (darfEinreichen); wie sicht begrenzt
	// und aufgeraeumt.
	eingesprungen map[string]int
	// Nachweis nach dem Ende (quanten_s_nachweis.go): ende = die letzte
	// gesehene Anmeldung je Token (Basen auf dem eigenen Abschnitt, Stelle);
	// nachweise = die offengelegten Abschnitte beendeter Token (nachweisReihe:
	// die aeltesten zuerst, nachweisWerte: so viele Werte haben sie zusammen),
	// begrenzt in nachweisMerken. Unter mu.
	ende          map[string]quantenSEnde
	nachweise     map[string]*QuantenSNachweis
	nachweisReihe []string
	nachweisWerte int
	// rest: was von einem gekuerzten, angenommenen Teil uebrig ist (je K
	// hoechstens einer, unter mu; mit der Note vergessen). Spart den
	// Nachbarn die zweite Abfrage derselben Seite (quantenWTeilKuerzen).
	rest map[string]quantenWRest
	// zahlungen: je Token fuer Zahlungen, was seine Inhaberin offengelegt hat
	// (quanten_s_zahlung_dienst.go). Unter mu; mit dem Eintrag vergessen.
	zahlungen map[string]*quantenSOffenlegung
	// messquelle: woher dieser Validator die Messung SEINES Abschnitts holt
	// (quanten_s_abschnitt_dienst.go); nil = er praepariert keine Abschnitte.
	messquelle quantenSMessquelle
}

// quantenWMarke: eine Offenlegung stand zur Zeit zeit an der Stelle ab.
type quantenWMarke struct {
	ab   int
	zeit int64
}

// quantenWScheitern: wann eine Offenlegung zuletzt nicht weiterkam, und als
// wievielte (laufende Nummer).
type quantenWScheitern struct {
	zeit int64
	nr   int
}

// quantenWRest: zusammengesetzte Offenlegung ab Stelle ab des Versuchs index,
// mit den Positionen, fuer die sie gilt.
type quantenWRest struct {
	index, ab int
	stellen   []int
	offen     []QuantenWOffen
}

// quantenWZustaendig: welcher Validator (1-basiert) die Teile eines Versuchs
// zuerst einreicht -- verteilt ueber K und den Versuch.
func quantenWZustaendig(K string, index, v int) int {
	if v <= 0 {
		return 0
	}
	b, _ := hex.DecodeString(K[:2])
	start := 0
	if len(b) == 1 {
		start = int(b[0])
	}
	return (start+index)%v + 1
}

// quantenWRang: der Abstand dieses Validators zum Zustaendigen des Versuchs
// (0 = er selbst, sonst 1 .. v-1). false: kein gueltiger Eintrag.
func quantenWRang(K string, e *quantenWTresorKopf, index int) (int64, bool) {
	v := len(e.Validatoren)
	if v <= 0 || e.X < 1 || e.X > v {
		return 0, false
	}
	return int64(((e.X-quantenWZustaendig(K, index, v))%v + v) % v), true
}

// quantenWGenug: um so viele Stellen muss ein Versuch mit laenge Stellen in
// dauer Sekunden weiterkommen, damit die anderen weiter warten: so schnell, dass
// die halbe Kettenfrist fuer alle Stellen reicht. Einreichen kann jeder. Zaehlte
// jede einzelne Stelle als Fortschritt, hielte einer alle anderen vom
// Einspringen ab und liesse die Frist verstreichen.
func quantenWGenug(laenge int, dauer int64) int {
	halb := quantenWFristOffen / 2
	return max(1, int((int64(laenge)*max(0, dauer)+halb-1)/halb))
}

// darfEinreichen: der Zustaendige sofort; jeder andere in fester Reihenfolge
// (Rang r = Abstand zum Zustaendigen, 1 .. v-1), wenn der Versuch in
// r * quantenWStaffelWarten nicht genug vorankam (quantenWGenug; der Zustaendige
// faellt aus). laenge: die Stellen des ganzen Versuchs. Wer einmal
// eingesprungen ist, macht die folgenden Teile desselben Versuchs ohne
// Wartezeit weiter, bis ein anderer schneller ist: Kam er mit einem Teil nicht
// durch und der Versuch ging doch genug voran, tritt er zurueck und wartet die
// Staffel neu ab. Sonst reichten mehrere jeden Teil doppelt ein, gegen die
// Burst-Grenze.
//
// Befund 17.11.2026: Vorher wartete JEDER Teil die Staffel neu ab, und alle
// uebrigen Validatoren sprangen gleichzeitig ein. Fiel der Zustaendige aus,
// dauerten 5.200 Stellen (~163 Teile zu 10-15 s) etwa so lange wie die
// Kettenfrist (30 min), und das Einloesen scheiterte an einem einzigen
// fehlenden Validator; die doppelten Einreichungen gingen gegen die
// Burst-Grenze.
func (d *quantenWDienst) darfEinreichen(K string, e *quantenWTresorKopf, index, ab, laenge int, jetzt int64, gesehen map[string]bool) bool {
	rang, ok := quantenWRang(K, e, index)
	if !ok {
		return false // kein gueltiger Eintrag: nichts einreichen (fail-closed)
	}
	if rang == 0 {
		return true
	}
	dran := fmt.Sprintf("d|%s|%d", K, index)
	key := fmt.Sprintf("f|%s|%d", K, index)
	gesehen[key] = true
	d.mu.Lock()
	defer d.mu.Unlock()
	if bis, da := d.eingesprungen[dran]; da {
		if ab <= bis {
			gesehen[dran] = true
			return true
		}
		delete(d.eingesprungen, dran)
		delete(d.faellig, key) // die Wartezeit beginnt von vorn
	}
	seit, da := d.faellig[key]
	// Schaut der Dienst erst nach mehr als der Wartezeit wieder hin (langer
	// Takt), zaehlt die ganze Zeit. ab kleiner: neue Anmeldung, gleiche Nummer.
	if !da || ab < seit.ab || ab-seit.ab >= quantenWGenug(laenge, max(rang*quantenWStaffelWarten, jetzt-seit.zeit)) {
		if da || len(d.faellig) < quantenWSichtHoechstens {
			d.faellig[key] = quantenWMarke{ab: ab, zeit: jetzt}
		}
		return false
	}
	if jetzt-seit.zeit < rang*quantenWStaffelWarten {
		return false
	}
	if len(d.eingesprungen) < quantenWSichtHoechstens {
		d.eingesprungen[dran] = math.MaxInt
		gesehen[dran] = true
		d.zaehler.eingesprungen.Add(1)
	}
	return true
}

// quantenWSichtHoechstens: gemerkte Sichtungen -- je Note hoechstens eine
// Anfrage und eine Antwort. Voll = nichts Neues wird reif (fail-closed). Vier je
// Eintrag, den der Tresor je halten kann (quantenWDienstGrenzenFuer).
var quantenWSichtHoechstens = 4 * quantenWDienstGrenzenFuer(true).tresor

// reif: ist der Stand unter diesem Schluessel final? Die erste Frage merkt
// die DAG-Hoehe; reif ist er, sobald der finalisierte Checkpoint sie
// erreicht hat.
func (d *quantenWDienst) reif(schluessel string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	h, bekannt := d.sicht[schluessel]
	if !bekannt {
		if len(d.sicht) >= quantenWSichtHoechstens {
			return false
		}
		h = d.hoehe()
		d.sicht[schluessel] = h
	}
	return d.final() >= h
}

// sichtRaeumen: Sichtungen, deren Stand es nicht mehr gibt, vergessen.
func (d *quantenWDienst) sichtRaeumen(gesehen map[string]bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for s := range d.sicht {
		if !gesehen[s] {
			delete(d.sicht, s)
		}
	}
	for s := range d.faellig {
		if !gesehen[s] {
			delete(d.faellig, s)
		}
	}
	for s := range d.gesendet {
		if !gesehen[s] {
			delete(d.gesendet, s)
		}
	}
	for s := range d.eingesprungen {
		if !gesehen[s] {
			delete(d.eingesprungen, s)
		}
	}
}

// ausgangMerken: Kam der Teil ab des Versuchs durch (err nil)? Wenn nicht, endet
// das Einspringen, sobald der Versuch ohne diesen Dienst um genug Stellen
// weitergeht (eingesprungen), und der Eintrag rueckt in der Folge nach hinten
// (gescheitert), bis der Dienst selbst wieder einen Teil einreicht. Kleine
// Schritte eines anderen aendern daran nichts, sonst hielte er damit einen
// Eintrag vorn, der nie durchkommt. weiter: Der Versuch ging waehrenddessen um
// genug Stellen voran; dann ist er nicht gescheitert. Brach der Takt ab oder ging
// gerade nichts (errQuantenWSpaeter), lag es nicht am Versuch: Dann bleibt alles,
// wie es war.
func (d *quantenWDienst) ausgangMerken(ctx context.Context, K string, index, ab, genug int, weiter bool, jetzt int64, err error) {
	if errors.Is(err, errQuantenWSpaeter) || (err != nil && ctx.Err() != nil) {
		return
	}
	dran := fmt.Sprintf("d|%s|%d", K, index)
	d.mu.Lock()
	defer d.mu.Unlock()
	bis := math.MaxInt
	if err == nil {
		delete(d.gescheitert, K)
	} else {
		bis = ab + genug - 1
		if !weiter {
			d.gescheitertNr++
			d.gescheitert[K] = quantenWScheitern{zeit: jetzt, nr: d.gescheitertNr}
		}
	}
	if _, da := d.eingesprungen[dran]; da {
		d.eingesprungen[dran] = bis
	}
}

// schonGesendet: Hat dieser Dienst den Teil ab schon eingereicht und steht
// er noch nicht im eigenen Stand, wartet er quantenWStaffelWarten, bevor er
// ihn noch einmal einreicht. Befund 17.11.2026 (Pilot, k = 5.200): Ist der
// Zustaendige nicht der Leiter, kommt sein Teil erst mit dem naechsten Block
// in seinen Stand; vorher las die Schleife denselben Offen-Stand, holte die
// Anteile bei den Nachbarn neu und reichte denselben Teil noch einmal ein --
// beides zaehlte gegen die Burst-Grenzen (burstQuantenWJeIP,
// burstQuantenWDienstJeIP). Die Grenzen bleiben, wie sie sind.
func (d *quantenWDienst) schonGesendet(K string, index, ab int, jetzt int64, gesehen map[string]bool) bool {
	key := fmt.Sprintf("g|%s|%d|%d", K, index, ab)
	d.mu.Lock()
	defer d.mu.Unlock()
	t0, da := d.gesendet[key]
	if da {
		gesehen[key] = true
	}
	return da && jetzt-t0 < quantenWStaffelWarten
}

// gesendetMerken: den eingereichten Teil fuer schonGesendet merken
// (hoechstens quantenWSichtHoechstens Eintraege).
func (d *quantenWDienst) gesendetMerken(K string, index, ab int, jetzt int64, gesehen map[string]bool) {
	key := fmt.Sprintf("g|%s|%d|%d", K, index, ab)
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, da := d.gesendet[key]; da || len(d.gesendet) < quantenWSichtHoechstens {
		d.gesendet[key] = jetzt
		gesehen[key] = true
	}
}

// quantenWNachziehenWarten: so lange wartet ein Takt hoechstens darauf, dass
// ein eingereichter Teil im eigenen Stand steht, bevor er den naechsten
// angeht (sonst erst im naechsten Takt).
const quantenWNachziehenWarten = 2 * time.Second

// nachziehen: wartet (begrenzt, abbrechbar), bis weiter() wahr ist.
func (d *quantenWDienst) nachziehen(ctx context.Context, weiter func() bool) bool {
	ende := time.Now().Add(quantenWNachziehenWarten)
	for !weiter() {
		if time.Now().After(ende) {
			return false
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(100 * time.Millisecond):
		}
	}
	return true
}

// errQuantenWSpaeter: Gerade geht es nicht (Takt zu Ende, Fenster voll, Grenze
// eines Knotens erreicht); am Teil lag es nicht. errQuantenWNichtAngekommen, auch
// ein errQuantenWSpaeter: Der eigene Knoten hat nicht geantwortet. Der Teil kann
// trotzdem angekommen sein; das zeigt dann der Stand.
var (
	errQuantenWSpaeter         = errors.New("quanten_w: gerade nicht moeglich, spaeter noch einmal")
	errQuantenWNichtAngekommen = fmt.Errorf("%w: der Knoten hat nicht geantwortet", errQuantenWSpaeter)
	errQuantenWAnteileFehlen   = errors.New("quanten_w: nicht genug passende Anteile")
)

// quantenWSendePause: so lange reicht der Dienst nichts ein, nachdem der Knoten
// nichts annahm (Status 429 oder keine Antwort).
const quantenWSendePause = time.Duration(quantenWStaffelWarten) * time.Second

// nochFrei: Nimmt der Knoten jetzt noch eine Einreichung dieses Dienstes an?
// Sonst lohnt keine Abfrage bei den Nachbarn: Der Teil kaeme nicht an, und die
// Abfrage zaehlte gegen deren Grenze.
func (d *quantenWDienst) nochFrei() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.gebucht = slices.DeleteFunc(d.gebucht, func(t time.Time) bool { return time.Since(t) >= burstFenster })
	return !time.Now().Before(d.pauseBis) && (d.jeFenster <= 0 || len(d.gebucht) < d.jeFenster)
}

// senden: einreichen, solange der Takt laeuft und das Fenster es erlaubt.
// Gebucht wird nach der Antwort, also nie frueher als beim Knoten, auch wenn er
// den Teil abweist. Was er nicht gezaehlt hat (Status 429, keine Antwort), zaehlt
// auch hier nicht; danach ist quantenWSendePause Ruhe. Kam keine Antwort, sind
// nach der Pause erst die anderen dran (stumm, reihenfolge). Nur der Takt ruft es
// auf, eine Einreichung nach der anderen.
func (d *quantenWDienst) senden(ctx context.Context, art string, q QuantenWAngaben) error {
	if ctx.Err() != nil || !d.nochFrei() {
		return errQuantenWSpaeter
	}
	err := d.einreichen(art, q)
	d.mu.Lock()
	defer d.mu.Unlock()
	if errors.Is(err, errQuantenWNichtAngekommen) {
		d.stummNr++
		d.stumm[q.K] = d.stummNr
	}
	if errors.Is(err, errQuantenWSpaeter) {
		d.pauseBis = time.Now().Add(quantenWSendePause)
	} else if d.jeFenster > 0 {
		d.gebucht = append(d.gebucht, time.Now())
	}
	return err
}

// stummVergessen: Blieb seit nr keine Antwort des Knotens mehr aus, gilt fuer alle
// wieder die gewoehnliche Folge.
func (d *quantenWDienst) stummVergessen(nr int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.stummNr == nr {
		clear(d.stumm)
	}
}

// quantenWEinreicher: reicht ueber die API des eigenen Knotens ein.
func quantenWEinreicher(client *http.Client, apiBasis string) func(string, QuantenWAngaben) error {
	return func(art string, q QuantenWAngaben) error {
		body, err := json.Marshal(map[string]interface{}{"wallet": "", "zeit": 0, "quanten_w": q})
		if err != nil {
			return err
		}
		res, err := client.Post(strings.TrimRight(apiBasis, "/")+"/api/quanten-w/"+strings.TrimPrefix(art, "quanten_w_"), "application/json", strings.NewReader(string(body)))
		if err != nil {
			return fmt.Errorf("%w: %v", errQuantenWNichtAngekommen, err)
		}
		defer res.Body.Close()
		io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
		switch res.StatusCode {
		case http.StatusOK:
			return nil
		case http.StatusTooManyRequests:
			return errQuantenWSpaeter
		}
		return fmt.Errorf("Status %d", res.StatusCode)
	}
}

// reihenfolge: in dieser Folge geht der Takt die Eintraege durch. Zuerst kommt,
// was keine Offenlegung hat, dann die aelteste (ihre Frist endet zuerst). Je
// Rang zaehlt sie quantenWStaffelWarten juenger: So arbeiten die Validatoren
// nicht alle am selben Token, und das K, das der Ausgeber waehlt, verschiebt
// hoechstens um diese Zeit. Kam der Dienst mit einer Offenlegung zuletzt nicht
// weiter (gescheitert), zaehlt dieser Zeitpunkt statt ihres Beginns, bei gleicher
// Zeit die Folge der Versuche: So kommt jede wieder an die Reihe, bevor eine
// andere ein zweites Mal scheitert.
//
// Ist die Frist einer Anfrage oder Anmeldung abgelaufen, bleibt nur, sie zu melden.
// Das rettet niemandem eine Frist und belegt doch eine Einreichung; darum kommt es
// nach allen laufenden Offenlegungen, spaetestens nach zweimal quantenWFristOffen
// aber davor.
//
// Eine Zahlung dagegen beendet auch nach ihrer Frist erst das Bezahlen (der Wert
// geht zurueck). Fehlen dafuer die Anteile, bleibt sie bis zum Ende der Laufzeit.
// Sie kommt darum nach allem anderen, sonst staenden solche Zahlungen allen neuen
// im Weg, und untereinander gilt dieselbe Folge.
//
// In beiden Gruppen zuletzt kommt, worauf der Knoten zuletzt nicht antwortete (stumm), und
// darunter zuerst, was am laengsten wartet. Laege es an diesen Eintraegen, hielten
// sie sonst nach jeder Pause wieder alle auf.
func (d *quantenWDienst) reihenfolge(reg *quantenWRegister, jetzt int64) []string {
	ks := d.schluessel()
	seit, laeuft, nr := make(map[string]int64, len(ks)), make(map[string]bool), make(map[string]int)
	spaet := make(map[string]bool) // Zahlungen nach ihrer Frist
	for _, K := range ks {
		var beginn, frist int64
		index := -1 // nichts offenzulegen
		if tok := reg.Token.hole(K); tok != nil && tok.token.Anmeldung != nil {
			a := tok.token.Anmeldung
			beginn, frist, index = a.Zeit, quantenWFristOffen, tok.token.Fehl
		} else if tok != nil && tok.token.Vorlage != nil && d.offengelegt(K, tok.token.Vorlage) != nil {
			beginn, index = tok.token.Vorlage.Zeit, 0
			spaet[K] = quantenSZahlungSpaet(tok.token.Vorlage, jetzt) > 0
		} else if ein := reg.Noten.hole(K); ein != nil && ein.note.Anfrage != nil {
			a := ein.note.Anfrage
			if a.Antwort != nil {
				beginn, frist, index = a.AntwortZeit, quantenWFristOffen, a.Index
			} else if a.Basen != nil {
				beginn, frist = a.Gezogen, quantenWFristAntwort
			}
		}
		if frist > 0 && jetzt > beginn+frist {
			seit[K] = beginn + frist + quantenWFristOffen
		} else if e := d.eintrag(K); e != nil && index >= 0 {
			rang, _ := quantenWRang(K, e, index)
			seit[K], laeuft[K] = beginn+rang*quantenWStaffelWarten, true
		}
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	maps.DeleteFunc(d.stumm, func(K string, _ int) bool { return d.eintraege[K] == nil })
	for K, m := range d.gescheitert {
		if laeuft[K] { // vor dem Beginn: ein frueherer Versuch, max uebergeht ihn
			seit[K], nr[K] = max(seit[K], m.zeit), m.nr
		} else {
			delete(d.gescheitert, K)
		}
	}
	sort.SliceStable(ks, func(i, j int) bool {
		a, b := ks[i], ks[j]
		if spaet[a] != spaet[b] {
			return spaet[b]
		}
		if d.stumm[a] != d.stumm[b] {
			return d.stumm[a] < d.stumm[b]
		}
		return seit[a] < seit[b] || (seit[a] == seit[b] && nr[a] < nr[b])
	})
	return ks
}

// quantenWAnfrageSicht, quantenWAntwortSicht: alles, was die Aufforderung
// bzw. das Urteil bestimmt -- eine ANDERE Anfrage oder Antwort an derselben
// Stelle ist ein anderer Stand und wartet neu.
func quantenWAnfrageSicht(K string, a *quantenWAnfrage) string {
	return fmt.Sprintf("z|%s|%d|%s|%d|%d|%d|%s", K, a.Index, a.Von, a.K, a.Zeit, a.Pfand, a.EinloesenAn)
}

func quantenWAntwortSicht(K string, a *quantenWAnfrage) string {
	return fmt.Sprintf("o|%s|%d|%s|%d|%v|%v|%v|%d", K, a.Index, a.Von, a.Gezogen, a.Stellen, a.Basen, a.Antwort, a.AntwortZeit)
}

func neuerQuantenWDienst(cs *ChainState, key *ecdsa.PrivateKey, ablage quantenWAblage, peers []string,
	einreichen func(string, QuantenWAngaben) error) (*quantenWDienst, error) {
	if key == nil {
		return nil, errors.New("quanten_w: kein Signierschluessel")
	}
	// Schluessel des Tresors aus dem Signierschluessel (nie ausgegeben).
	sk := sha256.Sum256(append([]byte(quantenWDomTresor), crypto.FromECDSA(key)...))
	blk, err := aes.NewCipher(sk[:])
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(blk)
	if err != nil {
		return nil, err
	}
	if len(peers) > quantenWPeersHoechstens {
		peers = peers[:quantenWPeersHoechstens]
	}
	d := &quantenWDienst{cs: cs, key: key, adresse: strings.ToLower(crypto.PubkeyToAddress(key.PublicKey).Hex()),
		aead: aead, ablage: ablage, eintraege: map[string]*quantenWTresorKopf{}, plaetze: make(chan struct{}, quantenWGanzeZugleich), peers: peers,
		client: quantenWPeerKlient(nil), erlaubt: isAllowedPeerURL, fremd: quantenWPeerKlient(pinningDialer),
		peerZeit: quantenWPeerZeit, nachlauf: quantenWPeerNachlauf, taktZeit: quantenWTaktZeit, einreichen: einreichen, gescheitert: map[string]quantenWScheitern{}, voll: map[string]bool{}, stumm: map[string]int{}, jetzt: nowUnix,
		hoehe: func() int64 { return 0 }, final: func() int64 { return -1 }, blockZeit: func() int64 { return 0 }, sicht: map[string]int64{}, faellig: map[string]quantenWMarke{}, gesendet: map[string]int64{}, eingesprungen: map[string]int{}}
	// Jede Zeile einmal oeffnen, im Speicher bleibt nur ihr Kopf. Fail-closed:
	// kein Start mit kaputtem Tresor.
	err = ablage.jede(func(k string, b []byte) error {
		e, err := d.oeffnen(k, b)
		if err != nil {
			return fmt.Errorf("Eintrag %s: %w", k[:min(12, len(k))], err)
		}
		d.eintraege[k] = quantenWKopfVon(e, b)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("quanten_w: Tresor nicht lesbar: %w", err)
	}
	return d, nil
}

func (d *quantenWDienst) versiegeln(e *quantenWTresorEintrag) ([]byte, error) {
	klar, err := json.Marshal(e)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, d.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return d.aead.Seal(nonce, nonce, klar, []byte(e.K)), nil
}

func (d *quantenWDienst) oeffnen(k string, b []byte) (*quantenWTresorEintrag, error) {
	ns := d.aead.NonceSize()
	if len(b) < ns {
		return nil, errors.New("zu kurz")
	}
	klar, err := d.aead.Open(nil, b[:ns], b[ns:], []byte(k))
	if err != nil {
		return nil, errors.New("Siegel passt nicht")
	}
	var e quantenWTresorEintrag
	if err := json.Unmarshal(klar, &e); err != nil || e.K != k {
		return nil, errors.New("Inhalt passt nicht")
	}
	return &e, nil
}

// QuantenWBestaetigenAnfrage: was der Praeger einem Validator schickt.
type QuantenWBestaetigenAnfrage struct {
	K           string   `json:"k"`
	N           int      `json:"n"`
	T           int      `json:"t"`
	Tol         int      `json:"tol"`
	X           int      `json:"x"`
	Wurzel      string   `json:"wurzel"`
	Validatoren []string `json:"validatoren"`
	Zeit        int64    `json:"zeit"`
	Anteile     []string `json:"anteile"`
	Blaetter    []string `json:"blaetter"`
	// Der Praeger unterschreibt den Auftrag (EIP-191, quantenWAuftragNachricht):
	// nur ein Mensch mit Deckung belegt Platz im Tresor.
	Praeger    string `json:"praeger"`
	PraegerSig string `json:"praeger_sig"`
	// Variante S: Art "s" und die zwei Stichproben-Bindungen (hex); der
	// Auftrag ist dann quantenWSAuftragNachricht, die Bestaetigung die der
	// S-Ausgabe (quantenWSBestaetigungNachricht), ohne Anker.
	Art    string   `json:"art,omitempty"`
	Proben []string `json:"proben,omitempty"`
	// Ausgabe in Abschnitten: je Validator (1-basiert an [x-1]) das Buendel
	// seiner Anteile fuer den Empfaenger und die Unterschrift des
	// Praeparators; am eigenen Platz leer. Anteile bleibt dann leer, und der
	// Auftrag bindet den Hash der Buendel (quantenWDienstAuftrag).
	Buendel    []string `json:"buendel,omitempty"`
	BuendelSig []string `json:"buendel_sig,omitempty"`
}

const quantenWSDomAuftrag = "aequitas-quanten-s-auftrag-v1"

// quantenWSAuftragNachricht: der Auftrag des Ausgebers eines S-Tokens an
// einen Validator -- wie bei W mit dem Hash seiner Anteile, dazu die
// Stichproben-Bindungen.
func quantenWSAuftragNachricht(praeger, K string, n, t, tol, x int, wurzel string, validatoren, proben []string, zeit int64, anteileHash string) string {
	return fmt.Sprintf("%s|chain:%d|%s|%s|%d|%d|%d|%d|%s|%s|%s|%d|%s", quantenWSDomAuftrag, eingefroreneChainID,
		strings.ToLower(praeger), K, n, t, tol, x, wurzel, strings.Join(validatoren, ","), strings.Join(proben, ","), zeit, anteileHash)
}

// quantenWAuftragNachricht: was der Praeger dem Validator unterschreibt --
// seit v2 auch den Hash SEINER Anteile (quantenWAnteileHash). Sonst koennte
// wer den Auftrag auf dem Weg abfaengt, ihn mit anderen Anteilen zuerst
// einreichen: der Validator bestaetigte die Note, haette aber Anteile, die
// nicht zur Wurzel passen -- die Note waere unpruefbar und K belegt.
func quantenWAuftragNachricht(praeger, K string, n, t, tol, x int, wurzel string, validatoren []string, zeit int64, anteileHash string) string {
	return fmt.Sprintf("%s|chain:%d|%s|%s|%d|%d|%d|%d|%s|%s|%d|%s", quantenWDomAuftrag, eingefroreneChainID,
		strings.ToLower(praeger), K, n, t, tol, x, wurzel, strings.Join(validatoren, ","), zeit, anteileHash)
}

// quantenWAnteileHash: SHA-256 ueber die Anteile eines Validators (hex, in
// Reihenfolge der Stellen, durch Komma getrennt).
func quantenWAnteileHash(anteile []string) string {
	h := sha256.Sum256([]byte(strings.Join(anteile, ",")))
	return hex.EncodeToString(h[:])
}

// bestaetigen: pruefen, ablegen, unterschreiben. Gibt Anker und Bestaetigung.
func (d *quantenWDienst) bestaetigen(q QuantenWBestaetigenAnfrage) (anker string, sig string, err error) {
	if q.Art == "s" {
		if err := d.stellenErlaubt(q.N); err != nil {
			return "", "", err
		}
	}
	if len(q.Buendel) > 0 || len(q.BuendelSig) > 0 {
		return d.bestaetigenAbschnitt(q) // Ausgabe in Abschnitten (quanten_s_abschnitt_dienst.go)
	}
	q.K = strings.ToLower(strings.TrimSpace(q.K))
	if !istHash64(q.K) || quantenSZahlungKKurz(q.K, max(q.Zeit, d.jetzt())) {
		return "", "", quantenWFehler("K") // Token fuer Zahlungen gibt es nur in Abschnitten
	}
	reg := d.cs.quantenWJetzt()
	if reg.Noten.hole(q.K) != nil || reg.Token.hole(q.K) != nil {
		return "", "", quantenWFehler("Note schon gepraegt")
	}
	if _, tot := reg.Tote.lies(q.K); tot {
		return "", "", quantenWFehler("Note war schon gepraegt")
	}
	gesehenV := map[string]bool{}
	for _, v := range q.Validatoren {
		if !kanonischeAdresse(v) || gesehenV[v] {
			return "", "", quantenWFehler("Validator nicht kanonisch oder doppelt")
		}
		gesehenV[v] = true
	}
	var proben [2][32]byte
	switch q.Art {
	case "":
		if q.Proben != nil {
			return "", "", quantenWFehler("Stichproben nur bei Variante S")
		}
		if _, err := quantenWPraegenPruefen(false, q.K, q.N, q.T, q.Validatoren, len(q.Validatoren), len(q.Validatoren), q.Tol); err != nil {
			return "", "", err
		}
	case "s":
		ok := len(q.Proben) == 2
		for i := 0; ok && i < 2; i++ {
			proben[i], ok = quantenWHex32(q.Proben[i])
		}
		if !ok {
			return "", "", quantenWFehler("S: zwei Stichproben-Bindungen")
		}
		if _, err := neuerQuantenSToken(q.N, d.adresse, [32]byte{}, 1, proben, q.T, len(q.Validatoren), q.Tol); err != nil {
			return "", "", err
		}
	default:
		return "", "", quantenWFehler("Art %q", q.Art)
	}
	if q.X < 1 || q.X > len(q.Validatoren) || q.Validatoren[q.X-1] != d.adresse {
		return "", "", quantenWFehler("Nummer %d gehoert nicht zu diesem Validator", q.X)
	}
	// Der Auftrag: unterschrieben von einem Menschen mit mindestens der
	// kleinsten Deckung (sonst belegt ein Fremder kostenlos den Tresor).
	q.Praeger = strings.ToLower(strings.TrimSpace(q.Praeger))
	if !kanonischeAdresse(q.Praeger) || !kanonischeSignatur(q.PraegerSig) ||
		verifyPersonalSign(quantenWDienstAuftrag(q), q.PraegerSig, q.Praeger) != nil {
		return "", "", quantenWFehler("Auftrag nicht vom Praeger unterschrieben")
	}
	mensch, err := d.praegerTauglich(q.Praeger)
	if err != nil {
		return "", "", err
	}
	jetzt := d.jetzt()
	if q.Zeit < jetzt-quantenWAlt || q.Zeit > jetzt+quantenWVoraus {
		return "", "", quantenWFehler("Praegezeit ausserhalb des Fensters")
	}
	if len(q.Anteile) != q.N || len(q.Blaetter) != q.N {
		return "", "", quantenWFehler("Zahl der Anteile oder Blaetter")
	}
	wurzel, ok := quantenWHex32(q.Wurzel)
	if !ok {
		return "", "", quantenWFehler("Wurzel")
	}
	blaetter := make([][32]byte, q.N)
	for i, h := range q.Blaetter {
		b, ok := quantenWHex32(h)
		if !ok {
			return "", "", quantenWFehler("Blatt %d", i)
		}
		blaetter[i] = b
	}
	for i, y := range q.Anteile {
		if len(y) == 0 || len(y) > 32 || !kleinHex(y) {
			return "", "", quantenWFehler("Anteil %d", i)
		}
		v, ok := new(big.Int).SetString(y, 16)
		if !ok || v.Cmp(quantenWP) >= 0 {
			return "", "", quantenWFehler("Anteil %d", i)
		}
	}
	if quantenWMerkleWurzel(blaetter) != wurzel {
		return "", "", quantenWFehler("Blaetter ergeben nicht die Wurzel")
	}
	// Derselbe Auftrag noch einmal (die Antwort ging verloren): dieselbe
	// Bestaetigung mit demselben Anker -- sonst braeuchte der Praeger ein
	// neues K. Ein ANDERER Auftrag fuer dasselbe K bleibt abgewiesen.
	vorher, _, err := d.laden(q.K)
	if err != nil {
		return "", "", err
	}
	if vorher != nil {
		if !quantenWGleicherAuftrag(vorher, q) {
			return "", "", quantenWFehler("schon bestaetigt (anderer Auftrag)")
		}
		if q.Art == "s" {
			return d.bestaetigungSUnterschreiben(q, wurzel, proben, 0)
		}
		g, ok := quantenWHex32(vorher.Geheim)
		if !ok {
			return "", "", quantenWFehler("Tresor: Geheimnis unlesbar")
		}
		return d.bestaetigungUnterschreiben(q, wurzel, quantenWKetteVor(g, quantenWZufallL))
	}
	var geheim [32]byte
	var a [32]byte
	e := &quantenWTresorEintrag{K: q.K, N: q.N, T: q.T, Tol: q.Tol, X: q.X, Validatoren: append([]string(nil), q.Validatoren...),
		Wurzel: q.Wurzel, Zeit: q.Zeit, Anteile: append([]string(nil), q.Anteile...),
		Blaetter: append([]string(nil), q.Blaetter...), Praeger: q.Praeger, Mensch: mensch, Art: q.Art, Proben: append([]string(nil), q.Proben...)}
	if q.Art == "" {
		if _, err := rand.Read(geheim[:]); err != nil {
			return "", "", err
		}
		a = quantenWKetteVor(geheim, quantenWZufallL)
		e.Geheim, e.Proben = hex.EncodeToString(geheim[:]), nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, da := d.eintraege[q.K]; da {
		return "", "", quantenWFehler("schon bestaetigt")
	}
	if err := d.platzLocked(reg, q.Praeger, mensch, q.Art, q.N); err != nil {
		return "", "", err
	}
	roh, err := d.versiegeln(e)
	if err != nil {
		return "", "", err
	}
	if err := d.ablage.setzen(q.K, roh); err != nil {
		return "", "", err
	}
	d.eintraege[q.K] = quantenWKopfVon(e, roh)
	if q.Art == "s" {
		return d.bestaetigungSUnterschreiben(q, wurzel, proben, 0)
	}
	return d.bestaetigungUnterschreiben(q, wurzel, a)
}

// quantenWDienstAuftrag: was der Praeger bzw. Ausgeber unterschrieben hat.
func quantenWDienstAuftrag(q QuantenWBestaetigenAnfrage) string {
	if q.Art == "s" && len(q.Buendel) > 0 {
		// Ausgabe in Abschnitten: der Ausgeber kennt die Anteile nicht, er
		// bindet die Buendel, die er weiterleitet.
		return quantenWSAuftragNachricht(q.Praeger, q.K, q.N, q.T, q.Tol, q.X, q.Wurzel, q.Validatoren, q.Proben, q.Zeit, quantenWAnteileHash(q.Buendel))
	}
	if q.Art == "s" {
		return quantenWSAuftragNachricht(q.Praeger, q.K, q.N, q.T, q.Tol, q.X, q.Wurzel, q.Validatoren, q.Proben, q.Zeit, quantenWAnteileHash(q.Anteile))
	}
	return quantenWAuftragNachricht(q.Praeger, q.K, q.N, q.T, q.Tol, q.X, q.Wurzel, q.Validatoren, q.Zeit, quantenWAnteileHash(q.Anteile))
}

// bestaetigungSUnterschreiben: die Bestaetigung einer S-Ausgabe (kein Anker).
// probeArt kommt nie aus der Anfrage: bei einer Ausgabe in Abschnitten aus dem
// eigenen Tresor, bei einem einzelnen Auftrag ist sie immer 0. Der Ausgeber hat den
// Auftrag unterschrieben.
func (d *quantenWDienst) bestaetigungSUnterschreiben(q QuantenWBestaetigenAnfrage, wurzel [32]byte, proben [2][32]byte, probeArt int) (string, string, error) {
	msg := quantenWSBestaetigungNachrichtArt(q.K, wurzel, q.N, q.T, q.Validatoren, q.X, proben, q.Zeit, q.Tol, probeArt, q.Praeger)
	s, err := crypto.Sign(accounts.TextHash([]byte(msg)), d.key)
	if err != nil {
		return "", "", err
	}
	s[64] += 27
	return "", "0x" + hex.EncodeToString(s), nil
}

func (d *quantenWDienst) bestaetigungUnterschreiben(q QuantenWBestaetigenAnfrage, wurzel, a [32]byte) (string, string, error) {
	msg := quantenWBestaetigungNachricht(q.K, wurzel, q.N, q.T, q.Validatoren, q.X, a, q.Zeit, q.Tol)
	s, err := crypto.Sign(accounts.TextHash([]byte(msg)), d.key)
	if err != nil {
		return "", "", err
	}
	s[64] += 27
	return hex.EncodeToString(a[:]), "0x" + hex.EncodeToString(s), nil
}

// quantenWGleicherAuftrag: dieselbe Note, derselbe Praeger, dieselben
// Anteile und Blaetter -- dann darf die Bestaetigung wiederholt werden.
func quantenWGleicherAuftrag(e *quantenWTresorEintrag, q QuantenWBestaetigenAnfrage) bool {
	return e.K == q.K && e.N == q.N && e.T == q.T && e.Tol == q.Tol && e.X == q.X && e.Wurzel == q.Wurzel && e.Zeit == q.Zeit &&
		e.Praeger == q.Praeger && slices.Equal(e.Validatoren, q.Validatoren) && slices.Equal(e.Anteile, q.Anteile) && slices.Equal(e.Blaetter, q.Blaetter) &&
		e.Art == q.Art && slices.Equal(e.Proben, q.Proben)
}

// quantenWPraegerTauglich: mindestens die kleinste Deckung, und entweder selbst ein
// Mensch oder die Signieradresse eines Validators, die im Validator-Register
// an einen Menschen gebunden ist (so gibt C1 mit dem eigenen Schluessel aus,
// quanten_s_ausgabe.go). Heraus kommt, unter welchem Namen dieser Mensch zaehlt,
// derselbe wie auf der Kette (quantenWMenschZu): So bleiben eigene Wallet,
// Signieradressen und die neue Wallet nach einem Umzug ein Mensch.
//
// neu (ab dem Stichtag): Ohne eindeutigen Namen gibt es nichts. Davor zaehlt der
// Dienst je Adresse; der Name wird schon gemerkt, wenn es ihn gibt, sonst bleibt
// er leer.
//
// Der Dienst ruft es ohne cs.mu. Die Konten liest praegerKontoAnsicht, das
// Register quantenWBetreiberVorLesen, den Nullifier nullifierVonVorLesen: ohne
// cs.mu nur ueber den Pool und mit Frist; eingesetzt wird kein Konto. Ein Fehler
// ist errQuantenW (nicht tauglich) oder errQuantenWStand (nicht lesbar).
//
// Es liest nacheinander, nicht alles zu einem Zeitpunkt. Wird dazwischen ein Umzug
// fertig, kann der Nullifier zu einem anderen Stand gehoeren als das Konto: Zieht
// der Mensch weg, steht beim alten Konto keiner mehr, zieht er zurueck, steht dort
// noch keiner. Das Konto selbst waere dann der falsche Name. Darum muss das Konto
// vor und nach dem Lesen des Nullifiers ein Mensch sein: Der Umzug aendert das
// Menschsein im selben Block.
// var: Tests ohne Datenbank setzen ein.
var quantenWPraegerTauglich = func(cs *ChainState, wallet string, neu bool) (mensch string, err error) {
	nein := quantenWFehler("Praeger bzw. Ausgeber ist kein Mensch mit Deckung")
	mikro, ist, err := cs.praegerKontoAnsicht(wallet)
	if err != nil {
		return "", err
	}
	if mikro < quantenMindestDeckungMik {
		return "", nein
	}
	konto := wallet
	mussMenschSein := func() error {
		_, ist, err := cs.praegerKontoAnsicht(konto)
		if err == nil && !ist {
			return nein
		}
		return err
	}
	if !ist {
		b, err := quantenWBetreiberVorLesen(cs, wallet)
		if err != nil {
			return "", errQuantenWStand
		}
		konto = strings.ToLower(b)
		if konto == "" {
			return "", nein
		}
		if err := mussMenschSein(); err != nil {
			return "", err
		}
	}
	n, mehrere, unlesbar := cs.nullifierVonVorLesen(konto)
	if err := mussMenschSein(); err != nil {
		return "", err
	}
	if unlesbar != nil {
		if neu {
			return "", errQuantenWStand
		}
		return "", nil
	}
	mensch, eindeutig := quantenWMenschZu(konto, n, mehrere)
	if !eindeutig && neu {
		return "", quantenWFehler("Nullifier des Praegers bzw. Ausgebers nicht eindeutig")
	}
	return mensch, nil
}

// quantenWBetreiberVorLesen: wie quantenWBetreiberVon, fuer Aufrufer ohne
// cs.mu (quantenWPraegerTauglich); validatorZuSignieradresseVorLesen liest
// das Register nur ueber den Pool und mit Frist. var: Tests ohne Datenbank
// setzen eine Tabelle ein.
var quantenWBetreiberVorLesen = func(cs *ChainState, signing string) (string, error) {
	return cs.validatorZuSignieradresseVorLesen(signing)
}

// praegerKontoAnsicht: Kontostand (Balance) in Mikro-AEQ und Mensch-Merkmal
// des Kontos addr, fuer quantenWPraegerTauglich; ohne Konto 0 und kein Mensch. Der
// Aufrufer haelt cs.mu nicht. Steht das Konto nicht im Speicher, liest
// kontoVorLesen vorher seine Zeile, ohne cs.mu, ueber den Pool und hoechstens
// kontoAnsichtFrist lang. Unter cs.mu.RLock gilt dann das Konto in cs.accounts,
// sonst diese Zeile (ansichtsKontoLocked). Es setzt kein Konto ein und merkt sich
// keinen Fehler. Ist die Zeile nicht zu lesen, kommt errQuantenWStand.
func (cs *ChainState) praegerKontoAnsicht(addr string) (mikro int64, mensch bool, err error) {
	v, err := cs.kontoVorLesen(context.Background(), addr)
	if err != nil {
		return 0, false, errQuantenWStand
	}
	cs.mu.RLock()
	defer cs.mu.RUnlock()
	acc, err := cs.ansichtsKontoLocked(addr, v)
	if err != nil {
		return 0, false, errQuantenWStand
	}
	if acc == nil {
		return 0, false, nil
	}
	return acc.Balance.Micro(), acc.IsHuman, nil
}

// praegerTauglich: Ab dem Stichtag zaehlt der Dienst je Mensch wie die Kette.
func (d *quantenWDienst) praegerTauglich(wallet string) (mensch string, err error) {
	return quantenWPraegerTauglich(d.cs, wallet, d.cs.quantenWJetzt().neuesFormat(d.jetzt()))
}

// QuantenWAnteilAusgabe: die Anteile EINES Validators fuer einen Teil.
type QuantenWAnteilAusgabe struct {
	K       string     `json:"k"`
	Index   int        `json:"index"`
	Ab      int        `json:"ab"`
	X       int        `json:"x"`
	Stellen []int      `json:"stellen"`
	Y       []string   `json:"y"`
	Pfade   [][]string `json:"pfade"`
	// Sig: Unterschrift des Validators X ueber alles andere
	// (quantenWAnteilNachricht) -- ein Nachbar, der nicht Validator X ist,
	// kann keine Anteile in seinem Namen liefern.
	Sig string `json:"sig,omitempty"`
}

// quantenWAnteilNachricht: was der Validator zu seiner Ausgabe unterschreibt
// (JSON ohne Sig: eindeutig, jede Laenge und Grenze steht darin).
func quantenWAnteilNachricht(a QuantenWAnteilAusgabe) string {
	a.Sig = ""
	b, _ := json.Marshal(a)
	h := sha256.Sum256(b)
	return quantenWDomAnteil + hex.EncodeToString(h[:])
}

// anteilUnterschreiben: die eigene Ausgabe unterschreiben.
func (d *quantenWDienst) anteilUnterschreiben(a *QuantenWAnteilAusgabe) error {
	s, err := crypto.Sign(accounts.TextHash([]byte(quantenWAnteilNachricht(*a))), d.key)
	if err != nil {
		return err
	}
	s[64] += 27
	a.Sig = "0x" + hex.EncodeToString(s)
	return nil
}

// quantenWAnteilEcht: die Ausgabe stammt vom Validator X der Note.
func quantenWAnteilEcht(e *quantenWTresorKopf, a QuantenWAnteilAusgabe) bool {
	if a.X < 1 || a.X > len(e.Validatoren) || a.Sig == "" {
		return false
	}
	return verifyPersonalSign(quantenWAnteilNachricht(a), a.Sig, e.Validatoren[a.X-1]) == nil
}

// eintrag: der Kopf zu K (nil = keiner).
func (d *quantenWDienst) eintrag(K string) *quantenWTresorKopf {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.eintraege[K]
}

// schluessel: die K im Tresor, sortiert.
func (d *quantenWDienst) schluessel() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	ks := make([]string, 0, len(d.eintraege))
	for k := range d.eintraege {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}

// anteile: eigene Anteile fuer a.Stellen[ab : ab+quantenWOffenTeil] -- nur
// wenn die Anfrage index offen ist und ihre Antwort steht (fail-closed).
func (d *quantenWDienst) anteile(K string, index, ab int) (QuantenWAnteilAusgabe, error) {
	e := d.eintrag(K)
	if e == nil {
		return QuantenWAnteilAusgabe{}, quantenWFehler("Note nicht im Tresor")
	}
	if tok := d.cs.quantenWJetzt().Token.hole(K); tok != nil {
		return d.anteileS(K, e, tok.token, index, ab)
	}
	ein := d.cs.quantenWJetzt().Noten.hole(K)
	if ein == nil || ein.note.Anfrage == nil || ein.note.Anfrage.Index != index {
		return QuantenWAnteilAusgabe{}, quantenWFehler("keine offene Anfrage %d", index)
	}
	a := ein.note.Anfrage
	if a.Antwort == nil || a.Basen == nil {
		return QuantenWAnteilAusgabe{}, quantenWFehler("die Antwort steht noch aus -- vorher kein Anteil")
	}
	if !d.reif(quantenWAntwortSicht(K, a)) {
		return QuantenWAnteilAusgabe{}, quantenWFehler("die Antwort ist noch nicht final -- vorher kein Anteil")
	}
	return d.anteilAusgabe(K, index, ab, a.Stellen)
}

// anteileS: eigene Anteile fuer die Stichprobe einer S-Anmeldung, Teil ab --
// nur wenn die Anmeldung final ist (sonst laege die Stichprobe nach einem
// Rueckroll offen, ohne dass eingeloest wurde). index = Zahl der bisherigen
// Fehlversuche des Tokens (benennt den Versuch). Ein Token fuer Zahlungen geht nach
// anteileZahlung.
func (d *quantenWDienst) anteileS(K string, e *quantenWTresorKopf, t *quantenSToken, index, ab int) (QuantenWAnteilAusgabe, error) {
	if e.Art != "s" {
		return QuantenWAnteilAusgabe{}, quantenWFehler("kein S-Token im Tresor")
	}
	if t.zahlung() {
		return d.anteileZahlung(K, t, index, ab)
	}
	if t.Anmeldung == nil || index != t.Fehl {
		return QuantenWAnteilAusgabe{}, quantenWFehler("keine offene Anmeldung %d", index)
	}
	if !d.reif(quantenWSAnmeldungSicht(K, t)) {
		return QuantenWAnteilAusgabe{}, quantenWFehler("die Anmeldung ist noch nicht final -- vorher kein Anteil")
	}
	return d.anteilAusgabe(K, index, ab, t.Anmeldung.Probe)
}

// quantenWSAnmeldungSicht: alles, was die Offenlegung einer S-Anmeldung
// bestimmt (als Hash: die Stichprobe kann lang sein).
func quantenWSAnmeldungSicht(K string, t *quantenSToken) string {
	a := t.Anmeldung
	h := sha256.Sum256([]byte(fmt.Sprintf("%d|%d|%s|%d|%v|%s", t.Fehl, a.B, a.Stelle, a.Zeit, a.Probe, a.X.hex())))
	return "s|" + K + "|" + hex.EncodeToString(h[:])
}

// anteilAusgabe: eigene Anteile und Merkle-Pfade fuer stellen[ab : ab+Teil].
func (d *quantenWDienst) anteilAusgabe(K string, index, ab int, stellen []int) (QuantenWAnteilAusgabe, error) {
	if ab < 0 || ab >= len(stellen) {
		return QuantenWAnteilAusgabe{}, quantenWFehler("ab %d", ab)
	}
	e, _, err := d.laden(K)
	if err != nil {
		return QuantenWAnteilAusgabe{}, err
	}
	if e == nil {
		return QuantenWAnteilAusgabe{}, quantenWFehler("Note nicht im Tresor")
	}
	bis := min(ab+quantenWOffenTeil, len(stellen))
	blaetter := make([][32]byte, e.N)
	for i, h := range e.Blaetter {
		blaetter[i], _ = quantenWHex32(h)
	}
	// Den Baum EINMAL bauen (nicht je Stelle: bei n = 16384 waeren das
	// sonst ~2 Mio. Hashes je Abruf -- Sicherheitspruefung W2d).
	ebenen := quantenWMerkleEbenen(blaetter)
	out := QuantenWAnteilAusgabe{K: K, Index: index, Ab: ab, X: e.X}
	for _, i := range stellen[ab:bis] {
		if i < 0 || i >= e.N {
			return QuantenWAnteilAusgabe{}, quantenWFehler("Stelle %d", i)
		}
		out.Stellen = append(out.Stellen, i)
		out.Y = append(out.Y, e.Anteile[i])
		var p []string
		for _, h := range quantenWPfadAusEbenen(ebenen, i) {
			p = append(p, hex.EncodeToString(h[:]))
		}
		out.Pfade = append(out.Pfade, p)
	}
	return out, nil
}

// quantenWMerkleEbenen: alle Ebenen des Baums (ungerade Ebenen verdoppeln
// das letzte Blatt, wie quantenWMerkleWurzel).
func quantenWMerkleEbenen(blaetter [][32]byte) [][][32]byte {
	ebene := append([][32]byte(nil), blaetter...)
	var out [][][32]byte
	for len(ebene) > 1 {
		if len(ebene)%2 == 1 {
			ebene = append(ebene, ebene[len(ebene)-1])
		}
		out = append(out, ebene)
		naechste := make([][32]byte, 0, len(ebene)/2)
		for j := 0; j < len(ebene); j += 2 {
			naechste = append(naechste, quantenWKnoten(ebene[j], ebene[j+1]))
		}
		ebene = naechste
	}
	return out
}

func quantenWPfadAusEbenen(ebenen [][][32]byte, i int) [][32]byte {
	var pfad [][32]byte
	for _, e := range ebenen {
		pfad = append(pfad, e[i^1])
		i /= 2
	}
	return pfad
}

// quantenWSammeln: aus den Ausgaben mehrerer Validatoren (gleiche Stellen)
// je Stelle t Anteile verschiedener x -- die Auswahl wahl (Nummern der
// Ausgaben). nil, wenn die Auswahl nicht passt.
func quantenWSammeln(aus []QuantenWAnteilAusgabe, wahl []int, t int) []QuantenWOffen {
	if len(wahl) != t || t == 0 {
		return nil
	}
	erste := aus[wahl[0]]
	gesehen := map[int]bool{}
	for _, w := range wahl {
		a := aus[w]
		if gesehen[a.X] || len(a.Stellen) != len(erste.Stellen) || len(a.Y) != len(a.Stellen) || len(a.Pfade) != len(a.Stellen) {
			return nil
		}
		for j := range a.Stellen {
			if a.Stellen[j] != erste.Stellen[j] {
				return nil
			}
		}
		gesehen[a.X] = true
	}
	var out []QuantenWOffen
	for j := range erste.Stellen {
		o := QuantenWOffen{Pfad: erste.Pfade[j]}
		for _, w := range wahl {
			o.Anteile = append(o.Anteile, QuantenWAnteilAngabe{X: aus[w].X, Y: aus[w].Y[j]})
		}
		out = append(out, o)
	}
	return out
}

// quantenWAuswahlen: alle t-Auswahlen aus m, die die eigene (Nummer 0)
// enthalten, in fester Reihenfolge -- hoechstens grenze. Zuerst kommen solche, in
// denen jeder andere einmal fehlt: Sonst stuende, wer am schnellsten falsche
// Anteile liefert, in jeder der ersten Auswahlen.
func quantenWAuswahlen(m, t, grenze int) [][]int {
	var out [][]int
	dazu := func(w []int) {
		if len(out) < grenze && !slices.ContainsFunc(out, func(o []int) bool { return slices.Equal(o, w) }) {
			out = append(out, slices.Clone(w))
		}
	}
	// m-t bleiben je Auswahl draussen: erst die letzten, dann die davor, bis jeder
	// andere einmal fehlte.
	andere, draussen := m-1, m-t
	for ab := 0; t >= 1 && draussen > 0 && ab < andere; ab += draussen {
		w := []int{0}
		for i := 1; i < m; i++ {
			if ((andere-i-ab)%andere+andere)%andere >= draussen {
				w = append(w, i)
			}
		}
		dazu(w)
	}
	var rek func(start int, cur []int)
	rek = func(start int, cur []int) {
		if len(out) >= grenze {
			return
		}
		if len(cur) == t {
			dazu(cur)
			return
		}
		for i := start; i < m; i++ {
			rek(i+1, append(cur, i))
		}
	}
	if t >= 1 && m >= t {
		rek(1, []int{0})
	}
	return out
}

// quantenWPeerKlient: ein Klient fuer Nachbarn -- folgt keiner Weiterleitung
// (eine erlaubte Adresse duerfte sonst ins interne Netz umleiten). dial nil:
// der gewoehnliche Dialer (nur fuer die Adressen des Betreibers).
// quantenWTestQuelle: NUR in Tests gesetzt (im Betrieb nil). Mehrere Knoten
// in einem Prozess fragen sonst alle von 127.0.0.1 ab und teilen sich die
// Burst-Grenze je Absender -- im Betrieb hat jeder Validator seine eigene
// Adresse. Liefert den Dialer, der von der Adresse des eigenen Knotens aus
// verbindet.
var quantenWTestQuelle func(apiBasis string) func(context.Context, string, string) (net.Conn, error)

func quantenWPeerKlient(dial func(context.Context, string, string) (net.Conn, error)) *http.Client {
	c := &http.Client{Timeout: quantenWPeerZeit, CheckRedirect: ohneUmleitung}
	if dial != nil {
		c.Transport = &http.Transport{DialContext: dial}
	}
	return c
}

// quantenWPeer: eine Basis-URL; fremd = ein Nachbar des Knotens (nicht vom
// Betreiber gesetzt).
type quantenWPeer struct {
	url   string
	fremd bool
}

// peerListe: erst die Adressen des Betreibers, dann die Nachbarn des Knotens,
// soweit erlaubt -- ohne Doppelte, hoechstens quantenWPeersHoechstens.
func (d *quantenWDienst) peerListe() []quantenWPeer {
	var out []quantenWPeer
	schon := map[string]bool{}
	dazu := func(u string, fremd bool) {
		u = strings.TrimRight(strings.TrimSpace(u), "/")
		if u == "" || schon[u] || (fremd && !d.erlaubt(u)) {
			return
		}
		schon[u] = true
		out = append(out, quantenWPeer{url: u, fremd: fremd})
	}
	for _, p := range d.peers {
		if len(out) >= quantenWPeersHoechstens {
			return out
		}
		dazu(p, false)
	}
	if d.nachbarn != nil {
		for _, p := range d.nachbarn() {
			if len(out) >= quantenWPeersHoechstens {
				return out
			}
			dazu(p, true)
		}
	}
	return out
}

// nachbarAnteile: die Ausgaben der anderen Validatoren -- alle Peers
// gleichzeitig unter einer gemeinsamen Frist (peerZeit). Es zaehlt nur eine
// vom Validator X der Note unterschriebene Ausgabe fuer genau die Stellen
// dieses Teils (wie die eigene: eine alte, echt unterschriebene Ausgabe mit
// anderer Stichprobe -- S nach einer Frist, gleiche Nummer -- belegte sonst
// den Platz von X), je Validator die erste.
// Schluss, sobald alle anderen Validatoren da sind, alle Peers geantwortet
// haben oder die Frist ablaeuft; sind schon t beisammen, wird nur noch
// nachlauf gewartet. Hoechstens quantenWPeersHoechstens Abrufe; keiner
// ueberlebt die Rueckkehr lange (die Frist wird abgebrochen, der Kanal ist
// gepuffert, kein Sender bleibt haengen).
//
// Wer mit Status 429 antwortet, wird bis zum Ende des Takts nicht mehr gefragt.
// verpasst: so viele Nachbarn nahmen beim ersten Eintrag dieses Takts noch
// Anfragen an und jetzt nicht mehr; der erste hatte es also besser. Wer schon da
// voll war, zaehlt nicht: Das galt fuer alle gleich, und ein Nachbar, der immer
// 429 antwortet, entschuldigt niemanden. Ist keiner mehr zu fragen, zaehlen alle.
func (d *quantenWDienst) nachbarAnteile(ctx context.Context, K string, e *quantenWTresorKopf, eigen QuantenWAnteilAusgabe) (out []QuantenWAnteilAusgabe, verpasst int) {
	alle := d.peerListe()
	peers := slices.DeleteFunc(slices.Clone(alle), func(p quantenWPeer) bool { return d.voll[p.url] })
	if len(peers) == 0 {
		return nil, len(alle)
	}
	d.zaehler.nachbarAbfragen.Add(1)
	ctx, abbrechen := context.WithTimeout(ctx, d.peerZeit)
	defer abbrechen()
	type antwort struct {
		a    QuantenWAnteilAusgabe
		voll string // die URL, wenn der Nachbar mit 429 antwortete
	}
	antworten := make(chan antwort, len(peers))
	for _, p := range peers {
		c := d.client
		if p.fremd {
			c = d.fremd
		}
		go func(c *http.Client, basis string) {
			a, err := d.peerAnteile(ctx, c, basis, K, eigen.Index, eigen.Ab)
			if err != nil || !slices.Equal(a.Stellen, eigen.Stellen) || !quantenWAnteilEcht(e, a) {
				a = QuantenWAnteilAusgabe{} // X = 0: nichts Brauchbares
			}
			r := antwort{a: a}
			if errors.Is(err, errQuantenWSpaeter) {
				r.voll = basis
			}
			antworten <- r
		}(c, p.url)
	}
	da := map[int]bool{eigen.X: true}
	var nachlauf <-chan time.Time
	var uhr *time.Timer
	defer func() {
		if uhr != nil {
			uhr.Stop()
		}
	}()
sammeln:
	for offen := len(peers); offen > 0 && len(da) < len(e.Validatoren); {
		select {
		case <-ctx.Done():
			break sammeln
		case <-nachlauf:
			break sammeln
		case r := <-antworten:
			a := r.a
			if r.voll != "" {
				d.voll[r.voll] = true
			}
			offen--
			if a.X == 0 || da[a.X] {
				continue
			}
			da[a.X] = true
			out = append(out, a)
			if uhr == nil && len(da) >= e.T {
				uhr = time.NewTimer(d.nachlauf)
				nachlauf = uhr.C
			}
		}
	}
	if d.vollZuerst < 0 {
		d.vollZuerst = len(d.voll)
	}
	return out, len(d.voll) - d.vollZuerst
}

// peerAnteile: die Ausgabe eines Nachbarn (Grenzen: Zeit, Groesse, Form).
func (d *quantenWDienst) peerAnteile(ctx context.Context, c *http.Client, basis, K string, index, ab int) (QuantenWAnteilAusgabe, error) {
	u := strings.TrimRight(basis, "/") + "/api/quanten-w/validator/anteile?" + url.Values{
		"k": {K}, "index": {strconv.Itoa(index)}, "ab": {strconv.Itoa(ab)}}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return QuantenWAnteilAusgabe{}, err
	}
	res, err := c.Do(req)
	if err != nil {
		return QuantenWAnteilAusgabe{}, err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusTooManyRequests {
		return QuantenWAnteilAusgabe{}, errQuantenWSpaeter
	}
	if res.StatusCode != http.StatusOK {
		return QuantenWAnteilAusgabe{}, fmt.Errorf("Status %d", res.StatusCode)
	}
	var a QuantenWAnteilAusgabe
	dec := json.NewDecoder(io.LimitReader(res.Body, quantenWPeerAntwortMax))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&a); err != nil {
		return QuantenWAnteilAusgabe{}, err
	}
	if a.K != K || a.Index != index || a.Ab != ab || len(a.Stellen) > quantenWOffenTeil {
		return QuantenWAnteilAusgabe{}, errors.New("Ausgabe passt nicht zur Anfrage")
	}
	return a, nil
}

// takt: eine Runde Hintergrundarbeit (begrenzt: je Note hoechstens ein Zufall,
// quantenWTeileJeTakt Teile der Offenlegung oder eine Frist; nach taktZeit
// beginnt nichts Neues mehr, nur eine laufende Einreichung endet noch). Zuletzt
// ein Schritt fuer das Ablaufen (ablaufEinreichen).
func (d *quantenWDienst) takt(ctx context.Context) {
	jetzt := d.jetzt()
	if !quantenWAktiv(jetzt) {
		return
	}
	kette := min(jetzt, d.blockZeit())
	reg := d.cs.quantenWJetzt()
	gesehen := map[string]bool{}
	defer d.sichtRaeumen(gesehen)
	// Nach Ablauf wird nichts mehr eingereicht oder abgefragt; gesichtet wird
	// trotzdem jeder Eintrag, sonst vergaesse sichtRaeumen seinen Stand.
	ctx, halt := context.WithTimeout(ctx, d.taktZeit)
	defer halt()
	d.voll, d.vollZuerst = map[string]bool{}, -1
	folge := d.reihenfolge(reg, jetzt)
	if d.nochFrei() { // sonst reicht dieser Takt nichts ein und sagt nichts darueber
		defer d.stummVergessen(d.stummNr)
	}
	for _, K := range folge {
		e := d.eintrag(K)
		if e == nil {
			continue
		}
		if tok := reg.Token.hole(K); tok != nil {
			d.taktS(ctx, K, e, tok.token, jetzt, gesehen)
			continue
		}
		ein := reg.Noten.hole(K)
		if ein == nil {
			// Tot oder nie gepraegt: nach dem Praegefenster vergessen. Ein
			// S-Abschnitt (Stichprobe v2) wird vorher offengelegt -- erst,
			// wenn das Ende final ist (quanten_s_nachweis.go). Dafuer bleibt er
			// so lange, wie die Kette den toten Eintrag behaelt: ab dem Ende,
			// denn ein Token kann lange nach der Ausgabe enden.
			t, tot := reg.Tote.lies(K)
			uhr := jetzt
			if !tot {
				// Liegt der Knoten zurueck (Neustart), fehlt ihm vielleicht nur der
				// Block mit der Ausgabe. Darum zaehlt, wie weit die Kette ist.
				uhr = kette
			}
			vorbei := max(e.Zeit, t.zuletzt()) < uhr-quantenWBehaltenFuer(K, e.Zeit)
			if tot && e.ProbeArt == quantenSProbeKeine && !vorbei {
				// Faellt der Block mit der Zahlung noch aus der Kette, braucht sie
				// die Anteile noch einmal.
				sicht := "s-ende|" + K
				gesehen[sicht] = true
				if !d.reif(sicht) {
					continue
				}
			}
			if tot && e.Art == "s" && e.Abschnitt && e.ProbeArt == 2 && !e.Wartend {
				sicht := "s-ende|" + K
				gesehen[sicht] = true
				if !d.reif(sicht) {
					// Das Ende ist noch nicht final: noch nichts offenlegen.
					// Steht die Finalitaet still, wird der Eintrag nach dem
					// Fenster trotzdem vergessen -- ohne Nachweis.
					if vorbei {
						d.vergessen(K)
					}
					continue
				}
				// Steht der Nachweis schon, scheiterte nur das Loeschen.
				if _, err := d.nachweis(K); err != nil {
					n, err := d.nachweisZu(K)
					if errors.Is(err, errQuantenWTresor) && !vorbei {
						continue // im naechsten Takt noch einmal; so lange nichts vergessen
					}
					if err == nil {
						d.nachweisMerken(n)
					} else {
						fmt.Printf("[quanten_s] Nachweis fuer %s nicht gebaut: %v\n", K[:12], err)
					}
				}
			}
			if tot || vorbei {
				d.vergessen(K)
			}
			continue
		}
		a := ein.note.Anfrage
		if a == nil {
			continue
		}
		x := e.X - 1
		if a.Basen == nil {
			gesehen[quantenWAnfrageSicht(K, a)] = true
		} else if a.Antwort != nil {
			gesehen[quantenWAntwortSicht(K, a)] = true
		}
		switch {
		case a.Basen == nil && x < len(ein.note.ZIndex) && ein.note.ZIndex[x] < a.Index:
			if !d.reif(quantenWAnfrageSicht(K, a)) {
				continue // die Anfrage ist noch nicht final
			}
			g, _ := hex.DecodeString(e.Geheim)
			var gh [32]byte
			copy(gh[:], g)
			z := quantenWKetteVor(gh, quantenWZufallL-1-a.Index)
			_ = d.senden(ctx, quantenWZufallTxArt, QuantenWAngaben{K: K, Index: a.Index,
				Zufall: []QuantenWZufall{{V: e.X, Z: hex.EncodeToString(z[:])}}})
		case a.Antwort != nil && a.Offen < len(a.Stellen) && jetzt <= a.AntwortZeit+quantenWFristOffen:
			d.offenlegen(ctx, K, e, a.Index, len(a.Stellen), jetzt, gesehen, func() (int, bool) {
				n := d.cs.quantenWJetzt().Noten.hole(K)
				if n == nil || n.note.Anfrage == nil || n.note.Anfrage.Index != a.Index || n.note.Anfrage.Antwort == nil {
					return 0, false
				}
				return n.note.Anfrage.Offen, n.note.Anfrage.Offen < len(n.note.Anfrage.Stellen)
			}, func(ab int, offen []QuantenWOffen) error {
				return d.senden(ctx, quantenWOffenlegenTxArt, QuantenWAngaben{K: K, Index: a.Index, Ab: ab, Offen: offen})
			})
		case (a.Antwort == nil && a.Basen != nil && jetzt > a.Gezogen+quantenWFristAntwort) ||
			(a.Antwort != nil && jetzt > a.AntwortZeit+quantenWFristOffen):
			_ = d.senden(ctx, quantenWFristTxArt, QuantenWAngaben{K: K, Index: a.Index})
		}
	}
	d.ablaufEinreichen(ctx, d.cs.quantenWJetzt(), jetzt) // zuletzt: Einloesungen gehen vor
}

// taktS: ein S-Token mit offener Anmeldung -- nach der Finalitaet in Teilen
// offenlegen; nach der Frist die Frist einreichen. Ein Token fuer Zahlungen geht
// nach taktZahlung.
func (d *quantenWDienst) taktS(ctx context.Context, K string, e *quantenWTresorKopf, t *quantenSToken, jetzt int64, gesehen map[string]bool) {
	if t.zahlung() {
		d.taktZahlung(ctx, K, e, t, jetzt, gesehen)
		return
	}
	// Stichprobe v2: Bindung und Wahl sichten, sobald sie stehen -- ab dann
	// laeuft die Finalitaet fuer die Oeffnung (oeffnungFuerStelle), und die
	// Sichtung bleibt ueber die Takte erhalten (sichtRaeumen).
	if e.Abschnitt && e.ProbeArt == 2 && t.D != "" && t.C != -1 {
		sicht := quantenSBindungSicht(K, t)
		gesehen[sicht] = true
		d.reif(sicht)
		d.endeMerken(K, e, t) // fuer den Nachweis nach dem Ende
	}
	a := t.Anmeldung
	if a == nil || e.Art != "s" {
		return
	}
	sicht := quantenWSAnmeldungSicht(K, t)
	gesehen[sicht] = true
	if jetzt > a.Zeit+quantenWFristOffen {
		_ = d.senden(ctx, quantenWSFristTxArt, QuantenWAngaben{K: K})
		return
	}
	if !d.reif(sicht) {
		return // die Anmeldung ist noch nicht final
	}
	d.offenlegen(ctx, K, e, t.Fehl, len(a.Probe), jetzt, gesehen, func() (int, bool) {
		n := d.cs.quantenWJetzt().Token.hole(K)
		if n == nil || n.token.Anmeldung == nil || n.token.Fehl != t.Fehl || quantenWSAnmeldungSicht(K, n.token) != sicht {
			return 0, false
		}
		return n.token.Anmeldung.Offen, true
	}, func(ab int, offen []QuantenWOffen) error {
		return d.senden(ctx, quantenWSOffenlegenTxArt, QuantenWAngaben{K: K, Ab: ab, Offen: offen})
	})
}

// offenlegen: die naechsten Teile eines Versuchs, hoechstens
// quantenWTeileJeTakt. laenge: die Stellen des ganzen Versuchs. stand nennt die
// naechste offene Stelle im eigenen Stand (false: dieser Versuch hat keine mehr).
// War ein anderer schneller, aber nur um wenige Stellen, geht es gleich weiter,
// sobald der eigene Stand das zeigt (nachziehen).
func (d *quantenWDienst) offenlegen(ctx context.Context, K string, e *quantenWTresorKopf, index, laenge int, jetzt int64, gesehen map[string]bool,
	stand func() (ab int, ok bool), einreichen func(ab int, offen []QuantenWOffen) error) {
	rang, _ := quantenWRang(K, e, index)
	genug := quantenWGenug(laenge, max(1, rang)*quantenWStaffelWarten)
	for i := 0; i < quantenWTeileJeTakt; i++ {
		ab, ok := stand()
		// darfEinreichen vor schonGesendet: es haelt das Einspringen auch in
		// einem Takt fest, der nur auf den Stand wartet. Beide vor der Frage,
		// ob noch etwas geht: Sie merken sich den Stand (sichtRaeumen).
		if !ok || !d.darfEinreichen(K, e, index, ab, laenge, jetzt, gesehen) || d.schonGesendet(K, index, ab, jetzt, gesehen) {
			return
		}
		if ctx.Err() != nil || !d.nochFrei() {
			return
		}
		anders := func() bool { neu, ok := stand(); return !ok || neu != ab }
		err := d.teilOffenlegen(ctx, K, e, index, ab, anders, func(offen []QuantenWOffen) error { return einreichen(ab, offen) })
		neu, _ := stand() // 0, wenn der Versuch zu Ende ist
		weiter := neu-ab >= genug
		d.ausgangMerken(ctx, K, index, ab, genug, weiter, jetzt, err)
		if err != nil {
			if !weiter && neu > ab && !errors.Is(err, errQuantenWSpaeter) {
				continue
			}
			return
		}
		d.gesendetMerken(K, index, ab, jetzt, gesehen)
		if !d.nachziehen(ctx, anders) {
			return
		}
	}
}

// teilPasst: dieselbe Pruefung der Anteile und Pfade wie in der Kette
// (quantenWAuswertenBlaetter), vorab am eigenen Stand. So kostet ein falscher
// Anteil eines Nachbarn keine Einreichung. Treffer und Fehler zaehlt erst die
// Kette; Basen und Antworten bleiben hier leer.
func (d *quantenWDienst) teilPasst(K string, stellen []int, offen []QuantenWOffen) bool {
	reg := d.cs.quantenWJetzt()
	leer := make([]int, len(stellen))
	if tok := reg.Token.hole(K); tok != nil {
		s := tok.token
		gelesen, ok := quantenWOffenLesenMax(offen, s.pfadMax())
		pulse, err := s.pulse()
		if !ok || err != nil {
			return false
		}
		_, _, err = quantenWAuswertenBlaetter(K, s.baum(), pulse, s.T, s.NVal, s.Wurzel, stellen, leer, leer, gelesen)
		return err == nil
	}
	ein := reg.Noten.hole(K)
	gelesen, ok := quantenWOffenLesen(offen)
	if ein == nil || !ok {
		return false
	}
	_, _, err := quantenWAuswerten(K, ein.note.N, ein.note.T, len(ein.note.Validatoren), ein.note.Wurzel, stellen, leer, leer, gelesen)
	return err == nil
}

// teilOffenlegen: eigene Anteile und die von Nachbarn sammeln, t passende
// zusammenstellen und einreichen (fuer W-Anfragen und S-Anmeldungen). Je Aufruf
// hoechstens eine Einreichung: Die Anteile sind vorher geprueft; weist der
// Knoten den Teil trotzdem ab, war ein anderer schneller. Darauf, dass der eigene
// Stand das zeigt (anders), wartet nachziehen. nil: eingereicht;
// errQuantenWSpaeter: gerade nicht.
//
// Fehlen Anteile, und koennten sie von Nachbarn kommen, die nur noch dem ersten
// Eintrag dieses Takts antworteten (verpasst, nachbarAnteile), ist der Teil nicht
// gescheitert: errQuantenWSpaeter. So rueckt niemand nach hinten, weil andere vor
// ihm die Grenze eines Nachbarn aufbrauchten, und trotzdem kommt jeder reihum
// zuerst dran. Das gilt auch mit t Ausgaben ohne passende Auswahl: Echt heisst nur
// unterschrieben, die richtigen Anteile koennen gerade die verpassten sein.
func (d *quantenWDienst) teilOffenlegen(ctx context.Context, K string, e *quantenWTresorKopf, index, ab int, anders func() bool, einreichen func([]QuantenWOffen) error) error {
	// Die eigene Pruefung laeuft IMMER (Finalitaet, offene Anfrage/Anmeldung)
	// -- auch wenn der Rest eines frueheren Teils wiederverwendet wird.
	eigen, err := d.anteile(K, index, ab)
	if err != nil {
		return err
	}
	r, ausRest := d.restNehmen(K, index, ab, eigen.Stellen)
	if !ausRest {
		fremde, verpasst := d.nachbarAnteile(ctx, K, e, eigen)
		aus := append([]QuantenWAnteilAusgabe{eigen}, fremde...)
		for _, wahl := range quantenWAuswahlen(len(aus), e.T, quantenWSammelVersuche) {
			if offen := quantenWSammeln(aus, wahl, e.T); offen != nil && d.teilPasst(K, eigen.Stellen, offen) {
				r = quantenWRest{stellen: eigen.Stellen, offen: offen}
				break
			}
		}
		if r.offen == nil {
			if verpasst > 0 && len(aus)+verpasst >= e.T {
				return errQuantenWSpaeter
			}
			return errQuantenWAnteileFehlen
		}
	}
	teil := quantenWTeilKuerzen(r.offen)
	if err := einreichen(teil); errors.Is(err, errQuantenWSpaeter) {
		d.restMerken(K, index, ab, r.stellen, r.offen) // gilt weiter
		return err
	} else if err != nil {
		d.zaehler.abgewiesen.Add(1)
		// War ein anderer schneller, gilt weiter, was er uebrig liess
		// (restNehmen). Sonst vergessen: das naechste Mal bei den Nachbarn neu
		// holen.
		if d.nachziehen(ctx, anders) {
			d.restMerken(K, index, ab, r.stellen, r.offen)
		} else {
			d.restMerken(K, index, ab, nil, nil)
		}
		return err
	}
	d.zaehler.eingereicht.Add(1)
	if ausRest {
		d.zaehler.restGenutzt.Add(1)
	}
	if quantenWRestLohnt(len(teil), len(r.offen)-len(teil)) {
		d.restMerken(K, index, ab+len(teil), r.stellen[len(teil):], r.offen[len(teil):])
	} else {
		d.restMerken(K, index, ab+len(teil), nil, nil) // vergessen
	}
	return nil
}

// restMerken: gepruefte Anteile, die noch niemand eingereicht hat, fuer den
// naechsten Teil behalten (leer: vergessen).
func (d *quantenWDienst) restMerken(K string, index, ab int, stellen []int, offen []QuantenWOffen) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(offen) == 0 || len(stellen) != len(offen) || d.eintraege[K] == nil {
		delete(d.rest, K)
		return
	}
	if d.rest == nil {
		d.rest = map[string]quantenWRest{}
	}
	d.rest[K] = quantenWRest{index: index, ab: ab, stellen: slices.Clone(stellen), offen: slices.Clone(offen)}
}

// restNehmen: der gemerkte Rest ab der Stelle ab, wenn er zu diesem Teil passt --
// selber Versuch und dieselben Positionen wie die eigene Seite (die aus dem
// aktuellen Stand kommt). Was vor ab liegt, ist schon offen und faellt weg. Sonst
// nichts (und vergessen).
func (d *quantenWDienst) restNehmen(K string, index, ab int, stellen []int) (quantenWRest, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	r, ok := d.rest[K]
	if !ok {
		return quantenWRest{}, false
	}
	weg := ab - r.ab
	if r.index != index || weg < 0 || weg >= len(r.stellen) {
		delete(d.rest, K)
		return quantenWRest{}, false
	}
	r.ab, r.stellen, r.offen = ab, r.stellen[weg:], r.offen[weg:]
	n := min(len(r.stellen), len(stellen))
	if n == 0 || !slices.Equal(r.stellen[:n], stellen[:n]) {
		delete(d.rest, K)
		return quantenWRest{}, false
	}
	r.stellen, r.offen = r.stellen[:n], r.offen[:n]
	return r, true
}

// quantenWTeilRumpfBudget: so gross darf die JSON-Liste eines Teils werden,
// damit der ganze Rumpf (mit Wallet, Zeit, K, Ab) unter
// zumLeiterRumpfHoechstens bleibt -- dort liegen die W/S-Routen (zumLeiter).
// Befund 17.11.2026: Ein Teil mit 64 Stellen, t = 3 und 14 Pfadknoten je
// Stelle (n = 10.400, volle Tabelle fuer 3 von 4) war groesser als 64 KiB; die
// Weiterleitung antwortete 413, die Offenlegung blieb bei 0 stehen, und die
// Wiederholungen jedes Takts fuellten die Burst-Grenze der Nachbarn.
const quantenWTeilRumpfBudget = zumLeiterRumpfHoechstens - 8<<10

// quantenWTeilKuerzen: haelt einen Teil unter quantenWTeilRumpfBudget, indem
// er von hinten gekuerzt wird -- auf den LAENGSTEN Anfang, der passt
// (binaere Suche, mindestens eine Stelle). Die Kette nimmt Teile mit 1 bis
// quantenWOffenTeil Stellen ab a.Offen; der naechste Teil beginnt dort, wo
// dieser endet. Keine Grenze wird gelockert, keine Regel der Kette geaendert.
//
// Befund 18.11.2026 (Pilot 44271941121 gegen 44257006958, je 40 ms, Zaehler
// je Dienst): Bisher wurde ein zu grosser Teil halbiert (64 -> 32 Stellen bei
// 3 von 4, Tiefe 14), obwohl 50 passen. Genau zugeschnitten braucht dieselbe
// Offenlegung 38 % weniger Einreichungen (325 -> 200, also weniger
// Transaktionen in den Bloecken) bei gleicher Rate (rund 1.000 Stellen/min).
// Die Burst-Grenze (20 je Minute) war also NICHT der Engpass; begrenzend ist
// die Abfolge je Teil (Teil im Stand, dann der naechste; Nachbarrunde mit
// quantenWPeerNachlauf). Siehe forschung/quantengeld/HEUTE.md 3.3d.
func quantenWTeilKuerzen(offen []QuantenWOffen) []QuantenWOffen {
	passt := func(n int) bool {
		roh, err := json.Marshal(offen[:n])
		return err == nil && len(roh) <= quantenWTeilRumpfBudget
	}
	if len(offen) <= 1 || passt(len(offen)) {
		return offen
	}
	// Invariante: lo passt (oder ist 1, die Untergrenze), hi passt nicht.
	lo, hi := 1, len(offen)
	for hi-lo > 1 {
		mitte := (lo + hi) / 2
		if passt(mitte) {
			lo = mitte
		} else {
			hi = mitte
		}
	}
	return offen[:lo]
}

// quantenWRestLohnt: Einen Rest fuer den naechsten Teil merken, nur wenn er
// mindestens so viele Stellen hat wie der gerade eingereichte Teil. Sonst
// traegt eine Einreichung nur fuer den Rest weniger als ein frisch
// zugeschnittener Teil. Abgewogen wird eine Transaktion in der Kette (jede
// Einreichung) gegen eine Abfrage bei den Nachbarn (nicht in der Kette);
// gemessen: 15-25 % mehr Abfragen fuer 38 % weniger Einreichungen.
func quantenWRestLohnt(teil, rest int) bool {
	return rest > 0 && rest >= teil
}

func (d *quantenWDienst) vergessen(K string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.ablage.loeschen(K) == nil {
		delete(d.eintraege, K)
		delete(d.rest, K)
		delete(d.ende, K)
		delete(d.zahlungen, K)
	}
}

// laufen: der Hintergrund, bis ctx endet.
func (d *quantenWDienst) laufen(ctx context.Context) {
	t := time.NewTicker(quantenWDienstTakt)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			// Eine Panik in einem Takt beendet den Arbeiter nicht.
			SafeCall("quanten-w-dienst", func() { d.takt(ctx) })
		}
	}
}

// ------------------------------------------------------------ HTTP

func (a *APIServer) handleQuantenWBestaetigen(w http.ResponseWriter, r *http.Request) {
	writeJSONCORS(w)
	if r.Method != http.MethodPost {
		jsonError(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	d := a.state.quantenWDienstJetzt()
	if d == nil || !quantenWAktiv(time.Now().Unix()) {
		jsonError(w, "quantum money variant W validator service not active", http.StatusConflict)
		return
	}
	if !burstErlaubt("quanten-w-dienst:"+erneuerungsAbsender(r), burstQuantenWDienstJeIP, burstFenster) {
		jsonError(w, "too many requests from this address", http.StatusTooManyRequests)
		return
	}
	var q QuantenWBestaetigenAnfrage
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, quantenWTresorKoerperMax))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&q); err != nil {
		jsonError(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	var anker, sig string
	if !d.mitPlatz(w, r, "Bestaetigen", func() (err error) { anker, sig, err = d.bestaetigen(q); return }) {
		return
	}
	json.NewEncoder(w).Encode(map[string]string{"validator": d.adresse, "anker": anker, "bestaetigung": sig})
}

func (a *APIServer) handleQuantenWAnteile(w http.ResponseWriter, r *http.Request) {
	writeJSONCORS(w)
	d := a.state.quantenWDienstJetzt()
	if d == nil || !quantenWAktiv(time.Now().Unix()) {
		jsonError(w, "quantum money variant W validator service not active", http.StatusConflict)
		return
	}
	if !burstErlaubt("quanten-w-dienst:"+erneuerungsAbsender(r), burstQuantenWDienstJeIP, burstFenster) {
		jsonError(w, "too many requests from this address", http.StatusTooManyRequests)
		return
	}
	K := strings.ToLower(r.URL.Query().Get("k"))
	index, e1 := strconv.Atoi(r.URL.Query().Get("index"))
	ab, e2 := strconv.Atoi(r.URL.Query().Get("ab"))
	if !istHash64(K) || e1 != nil || e2 != nil {
		jsonError(w, "k, index, ab", http.StatusBadRequest)
		return
	}
	var out QuantenWAnteilAusgabe
	if !d.mitPlatz(w, r, "Anteile", func() (err error) { out, err = d.anteile(K, index, ab); return }) {
		return
	}
	if err := d.anteilUnterschreiben(&out); err != nil {
		jsonError(w, "internal error", http.StatusInternalServerError)
		return
	}
	json.NewEncoder(w).Encode(out)
}

// quantenWDienstJetzt: der Dienst dieses Knotens (nil = keiner).
func (cs *ChainState) quantenWDienstJetzt() *quantenWDienst {
	return cs.quantenWDienstZeiger.Load()
}

// StarteQuantenWDienst: Tresor oeffnen und Hintergrund starten -- nur mit
// Signierschluessel. Die Peers (Basis-URLs der anderen Validatoren): die
// Nachbarn des Knotens (nachbarn, bei jedem Abruf neu; fremd, also nur
// oeffentliche Adressen) und dazu QUANTEN_W_PEERS (vom Betreiber gesetzt,
// kommagetrennt, nur http(s), auch private Netze); eingereicht wird ueber
// die eigene API (apiBasis), die zum Leiter leitet. hoehe: die DAG-Hoehe
// dieses Knotens (fuer reif); nil = nichts wird reif. blockZeit: Zeit seines
// neuesten Blocks; nil = was nicht im Register steht, bleibt im Tresor.
func (cs *ChainState) StarteQuantenWDienst(ctx context.Context, key *ecdsa.PrivateKey, apiBasis string, hoehe, blockZeit func() int64, nachbarn func() []string) error {
	if key == nil {
		return nil
	}
	var ablage quantenWAblage = &quantenWSpeicherAblage{}
	if cs.db != nil {
		if _, err := cs.db.Exec(`CREATE TABLE IF NOT EXISTS quanten_w_tresor (k TEXT PRIMARY KEY, daten BYTEA NOT NULL)`); err != nil {
			return err
		}
		ablage = quantenWDBAblage{db: cs.db}
	}
	var peers []string
	for _, p := range strings.Split(os.Getenv("QUANTEN_W_PEERS"), ",") {
		p = strings.TrimSpace(p)
		if u, err := url.Parse(p); err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" {
			peers = append(peers, p)
		}
	}
	client := &http.Client{Timeout: quantenWPeerZeit}
	if quantenWTestQuelle != nil {
		client.Transport = &http.Transport{DialContext: quantenWTestQuelle(apiBasis)}
	}
	d, err := neuerQuantenWDienst(cs, key, ablage, peers, quantenWEinreicher(client, apiBasis))
	if err != nil {
		return err
	}
	d.nachbarn = nachbarn
	d.messquelle = quantenSMessquelleAusUmgebung()
	d.jeFenster = burstQuantenWJeIP
	if quantenWTestQuelle != nil {
		d.client = quantenWPeerKlient(quantenWTestQuelle(apiBasis))
	}
	if hoehe != nil {
		d.hoehe = hoehe
		d.final = func() int64 {
			h, _ := cs.GetFinalizedCheckpoint()
			return h
		}
	}
	if blockZeit != nil {
		d.blockZeit = blockZeit
	}
	cs.quantenWDienstZeiger.Store(d)
	go d.laufen(ctx)
	return nil
}
