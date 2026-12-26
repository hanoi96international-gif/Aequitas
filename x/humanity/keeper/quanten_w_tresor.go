package keeper

// QK1c: DER TRESOR HAELT IM SPEICHER NUR KOEPFE (OFFEN, QK1)
//
// Ein ganzer Eintrag traegt je Stelle einen Anteil, ein Blatt und beim eigenen
// Abschnitt die Koeffizienten, dazu die Pakete der anderen Validatoren: bei
// 4.096 Stellen fast 1 MB. Im Speicher bleibt je Eintrag nur sein Kopf, etwa
// 1 KB: genug fuer die Grenzen, den Takt und jede Pruefung an der Kette. Den
// Rest liest laden bei Bedarf aus der Ablage und vergisst ihn danach.
//
// FAIL-CLOSED: Der Kopf kennt den SHA-256 der abgelegten Zeile. Fehlt sie oder
// ist es eine andere, auch eine frueher vom Dienst selbst versiegelte, wird
// nichts herausgegeben, bestaetigt oder offengelegt. Ist die Ablage nur gerade
// nicht lesbar, bleibt der Eintrag stehen, und der Takt versucht es wieder.
//
// BEGRENZT: Hoechstens quantenWGanzeZugleich Anfragen von aussen arbeiten
// zugleich mit ganzen Eintraegen (mitPlatz), jede Lesung hat eine Frist
// (quantenWLesenFrist). Der Takt laeuft in einer Schleife, nimmt keinen Platz
// und haelt hoechstens einen ganzen Eintrag: Anfragen koennen ihn nicht
// aussperren.

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"time"
)

const (
	quantenWGanzeZugleich = 8
	quantenWPlatzWarten   = 2 * time.Second
	quantenWLesenFrist    = 5 * time.Second
)

// errQuantenWTresor: Der Tresor kann gerade nicht antworten (Ablage nicht
// lesbar, Zeile fehlt oder passt nicht, alle Plaetze belegt). Kein Nein zur
// Sache: aussen 503, nie 409. Der Text nennt keine Einzelheiten der Ablage.
var errQuantenWTresor = errors.New("Tresor gerade nicht verfuegbar")

// errQuantenWStand: Konto, Validator-Register oder Nullifier des Ausgebers sind
// gerade nicht lesbar, oder der Name fehlt am Uebergang des Stichtags
// (errQuantenWStichtag). Auch das ist kein Nein zur Sache: aussen 503.
var errQuantenWStand = errors.New("Konto, Register oder Nullifier gerade nicht lesbar")

// quantenWTresorKopf: was der Dienst je Eintrag im Speicher haelt. Koepfe werden
// nach dem Anlegen nicht veraendert, nur ersetzt oder entfernt.
type quantenWTresorKopf struct {
	K           string
	N, T, X     int
	Validatoren []string
	Zeit        int64
	Praeger     string
	Mensch      string
	Art         string
	Wartend     bool
	// Geheim: nur bei W-Noten, das Geheimnis der Hash-Kette (32 Byte, hex).
	Geheim string
	// Der eigene Abschnitt [Von, Bis) einer Ausgabe in Abschnitten.
	Abschnitt bool
	Von, Bis  int
	ProbeArt  int
	// zeile: SHA-256 der abgelegten, versiegelten Zeile.
	zeile [32]byte
	// vielleicht: Das Ersetzen durch diesen Eintrag meldete einen Fehler. Seine
	// Zeile kann trotzdem stehen, etwa wenn die Verbindung erst nach dem
	// Schreiben riss. laden nimmt den, dessen Zeile es findet.
	vielleicht *quantenWTresorKopf
}

// quantenWKopfVon: der Kopf zu e, abgelegt als roh.
func quantenWKopfVon(e *quantenWTresorEintrag, roh []byte) *quantenWTresorKopf {
	k := &quantenWTresorKopf{K: e.K, N: e.N, T: e.T, X: e.X, Validatoren: e.Validatoren, Zeit: e.Zeit, Praeger: e.Praeger, Mensch: e.Mensch,
		Art: e.Art, Wartend: e.Wartend, Geheim: e.Geheim, zeile: sha256.Sum256(roh)}
	if st := e.Abschnitt; st != nil {
		k.Abschnitt, k.Von, k.Bis, k.ProbeArt = true, st.Von, st.Bis, st.ProbeArt
	}
	return k
}

// laden: der ganze Eintrag zu K aus der Ablage, mit dem Kopf, zu dem er passt;
// nil, nil, nil = keiner. Nie unter d.mu rufen.
//
// Zwischen dem Kopf und dem Lesen kann der Eintrag ersetzt (abschnittVollenden)
// oder vergessen werden. Beide schreiben unter d.mu erst die Ablage, dann den
// Kopf: Passt die Zeile nicht, zeigt der Kopf danach, ob es daran lag.
func (d *quantenWDienst) laden(K string) (*quantenWTresorEintrag, *quantenWTresorKopf, error) {
	kopf := d.eintrag(K)
	for versuch := 0; kopf != nil && versuch < 3; versuch++ {
		roh, err := d.ablage.lesen(K)
		if err != nil {
			fmt.Printf("[quanten_w] Tresor nicht lesbar: %v\n", err)
			return nil, nil, errQuantenWTresor
		}
		zeile := sha256.Sum256(roh)
		if neu := kopf.vielleicht; neu != nil && zeile == neu.zeile {
			if kopf = d.kopfErsetzen(kopf, neu); kopf != neu {
				continue // inzwischen gilt ein anderer Kopf: seine Zeile lesen
			}
		}
		if zeile == kopf.zeile {
			e, err := d.oeffnen(K, roh)
			if err != nil {
				fmt.Printf("[quanten_w] Tresor-Eintrag %s: %v\n", K[:min(12, len(K))], err)
				return nil, nil, errQuantenWTresor
			}
			return e, kopf, nil
		}
		jetzt := d.eintrag(K)
		if jetzt == kopf {
			fmt.Printf("[quanten_w] Tresor-Eintrag %s: die Zeile fehlt oder ist eine andere\n", K[:min(12, len(K))])
			return nil, nil, errQuantenWTresor
		}
		kopf = jetzt
	}
	if kopf != nil {
		return nil, nil, errQuantenWTresor
	}
	return nil, nil, nil
}

// kopfErsetzen: alt durch neu, wenn alt noch der Kopf ist. Ergebnis: der Kopf,
// der jetzt gilt (nil = keiner).
func (d *quantenWDienst) kopfErsetzen(alt, neu *quantenWTresorKopf) *quantenWTresorKopf {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.eintraege[alt.K] == alt {
		d.eintraege[alt.K] = neu
	}
	return d.eintraege[alt.K]
}

// platzNehmen: einer der Plaetze fuer Anfragen, die mit ganzen Eintraegen
// arbeiten; hoechstens quantenWPlatzWarten warten. Ohne Fehler muss der
// Aufrufer frei genau einmal rufen.
func (d *quantenWDienst) platzNehmen(ctx context.Context) (frei func(), err error) {
	uhr := time.NewTimer(quantenWPlatzWarten)
	defer uhr.Stop()
	select {
	case d.plaetze <- struct{}{}:
		return func() { <-d.plaetze }, nil
	case <-ctx.Done():
	case <-uhr.C:
	}
	return nil, errQuantenWTresor
}

// mitPlatz: f auf einem der Plaetze ausfuehren. Ein Fehler ist beantwortet
// (false). Der Platz ist wieder frei, bevor der Aufrufer die Antwort sendet: Eine
// Gegenstelle, die langsam liest, haelt keinen.
func (d *quantenWDienst) mitPlatz(w http.ResponseWriter, r *http.Request, was string, f func() error) bool {
	frei, err := d.platzNehmen(r.Context())
	if err == nil {
		err = func() error { defer frei(); return f() }()
	}
	if err != nil {
		quantenWDienstFehler(w, was, err)
	}
	return err == nil
}

// quantenWDienstFehler: die Antwort zu einem Fehler des Dienstes. Ein Nein nach
// den Regeln (errQuantenW) ist 409 mit Grund, ein Tresor oder ein Stand der Kette,
// der gerade nicht lesbar ist, 503; alles andere 500 ohne Einzelheiten.
func quantenWDienstFehler(w http.ResponseWriter, was string, err error) {
	switch {
	case errors.Is(err, errQuantenW):
		jsonError(w, "rejected: "+err.Error(), http.StatusConflict)
	case errors.Is(err, errQuantenWTresor), errors.Is(err, errQuantenWStand):
		jsonError(w, "quantum money validator service busy, please retry", http.StatusServiceUnavailable)
	default:
		fmt.Printf("[quanten_w] %s gescheitert: %v\n", was, err)
		jsonError(w, "internal error", http.StatusInternalServerError)
	}
}
