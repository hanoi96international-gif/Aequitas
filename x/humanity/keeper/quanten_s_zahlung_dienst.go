package keeper

// QK3d: ZAHLEN MIT EINEM TOKEN IM DIENST DER VALIDATOREN (schlafend)
//
// Regeln der Kette: quanten_s_zahlung_buchen.go; Spezifikation:
// forschung/quantengeld/s_zahlung.py.
//
//  1. STAND (GET /api/quanten-w/validator/zahlung?k=): Ist die Vorlage dieses
//     Tokens hier endgueltig, und liegt die Offenlegung schon vor? Die App fragt
//     das, bevor sie etwas herausgibt.
//  2. OFFENLEGEN (POST an dieselbe Adresse, von der App): y, x und Salz. Der
//     Dienst nimmt sie nur an, wenn die Vorlage endgueltig ist und sie deren
//     Bindung oeffnen. Eine Unterschrift braucht es nicht: Mit der Bindung steht
//     alles fest, und andere Werte oeffnen sie nicht.
//  3. ANTEILE (GET .../anteile wie bisher, index 0, ab 0): Ist die Vorlage
//     endgueltig, gibt jeder Validator seine Anteile aller Stellen heraus,
//     unterschrieben. Vorher niemandem: Fiele die Vorlage noch aus der Kette,
//     koennte die Inhaberin mit den Werten eine neue unterschreiben, die ohne
//     Messung besteht.
//  4. BEZAHLEN (taktZahlung): Ein Dienst, der die Offenlegung hat, setzt aus t
//     Validatoren die Werte zusammen, prueft sie wie die Kette und reicht eine
//     Transaktion ein. Haben mehrere die Offenlegung, gilt ihre feste Reihenfolge
//     (darfEinreichen).
//
// Faellt die Messung durch, reicht der Dienst nichts ein: Die Kette wiese es ab.
// Nach der Frist reicht er weiter ein, denn dann geht der Wert zurueck. Damit hat es
// keine Eile mehr: Solche Zahlungen kommen nach allen anderen dran (reihenfolge) und
// nach jedem Fehlschlag seltener (zahlungRuht).
//
// Die Offenlegung und die Hoehe, auf der dieser Dienst die Vorlage zuerst sah, liegen
// nur im Speicher. Nach einem Neustart gilt die Vorlage erst wieder als endgueltig,
// wenn die Kette noch einmal so weit gewachsen ist; bis dahin gibt es keine Anteile.
// Der Stand meldet beides, und die App wartet und schickt sie dann noch einmal.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"time"
)

// quantenSOffenlegungKoerperMax: y und x zu je quantenSZahlungStellen Zeichen, das
// Salz und K.
const quantenSOffenlegungKoerperMax = 8 << 10

// QuantenSOffenlegungAnfrage: was die Inhaberin nach der Vorlage herausgibt.
type QuantenSOffenlegungAnfrage struct {
	K    string `json:"k"`
	Y    string `json:"y"`
	X    string `json:"x"`
	Salz string `json:"salz"`
}

// quantenSOffenlegung: angenommen, sie oeffnet diese Bindung. durchgefallen: Die
// Werte liegen vor, und die Kette wiese die Zahlung ab. Nur unter d.mu aendern.
type quantenSOffenlegung struct {
	bindung, y, x, salz string
	durchgefallen       bool
}

// QuantenSZahlungStand: die Antwort auf 1. und 2.
type QuantenSZahlungStand struct {
	K             string `json:"k"`
	Validator     string `json:"validator"`
	Vorlage       string `json:"vorlage"` // ihre Bindung
	Endgueltig    bool   `json:"endgueltig"`
	Offengelegt   bool   `json:"offengelegt"`
	Durchgefallen bool   `json:"durchgefallen"`
}

// quantenSVorlageSicht: alles, was die Zahlung bestimmt (fuer reif).
func quantenSVorlageSicht(K string, v *quantenSVorlage) string {
	h := sha256.Sum256([]byte(fmt.Sprintf("%s|%d", quantenSVorlageNachricht(K, v), v.Zeit)))
	return "z3|" + K + "|" + hex.EncodeToString(h[:])
}

// offengelegt: die Offenlegung zu genau dieser Vorlage; nil = keine.
func (d *quantenWDienst) offengelegt(K string, v *quantenSVorlage) *quantenSOffenlegung {
	d.mu.Lock()
	defer d.mu.Unlock()
	if o := d.zahlungen[K]; o != nil && o.bindung == v.Bindung {
		kopie := *o
		return &kopie
	}
	return nil
}

// zahlungZu: der Token zu K, wenn er eine Vorlage hat und dieser Dienst Anteile
// dazu haelt.
func (d *quantenWDienst) zahlungZu(K string) (*quantenSToken, error) {
	tok := d.cs.quantenWJetzt().Token.hole(K)
	if tok == nil || !tok.token.zahlung() || d.eintrag(K) == nil {
		return nil, quantenWFehler("kein Token fuer Zahlungen in diesem Tresor")
	}
	if tok.token.Vorlage == nil {
		return nil, quantenWFehler("noch keine Vorlage")
	}
	return tok.token, nil
}

func (d *quantenWDienst) zahlungStand(K string) (QuantenSZahlungStand, error) {
	t, err := d.zahlungZu(K)
	if err != nil {
		return QuantenSZahlungStand{}, err
	}
	st := QuantenSZahlungStand{K: K, Validator: d.adresse, Vorlage: t.Vorlage.Bindung, Endgueltig: d.reif(quantenSVorlageSicht(K, t.Vorlage))}
	if o := d.offengelegt(K, t.Vorlage); o != nil {
		st.Offengelegt, st.Durchgefallen = true, o.durchgefallen
	}
	return st, nil
}

// offenlegungAnnehmen: y, x und Salz zu einer endgueltigen Vorlage merken,
// hoechstens eine je Eintrag im Tresor. Noch einmal zu derselben Vorlage aendert
// nichts.
func (d *quantenWDienst) offenlegungAnnehmen(q QuantenSOffenlegungAnfrage) (QuantenSZahlungStand, error) {
	t, err := d.zahlungZu(q.K)
	if err != nil {
		return QuantenSZahlungStand{}, err
	}
	if !d.reif(quantenSVorlageSicht(q.K, t.Vorlage)) {
		return QuantenSZahlungStand{}, quantenWFehler("die Vorlage ist noch nicht endgueltig")
	}
	if _, _, u := t.offenlegungPruefen(&QuantenWAngaben{K: q.K, Y: q.Y, X: q.X, Salz: q.Salz}); u.regel != "" {
		return QuantenSZahlungStand{}, quantenWFehler("%s", u.text)
	}
	d.offenlegungMerken(t.Vorlage, q)
	return d.zahlungStand(q.K)
}

// offenlegungMerken: nur, solange der Eintrag im Tresor steht. Hat der Dienst ihn
// inzwischen vergessen, bliebe die Offenlegung sonst liegen.
func (d *quantenWDienst) offenlegungMerken(v *quantenSVorlage, q QuantenSOffenlegungAnfrage) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if o := d.zahlungen[q.K]; d.eintraege[q.K] == nil || o != nil && o.bindung == v.Bindung {
		return
	}
	if d.zahlungen == nil {
		d.zahlungen = map[string]*quantenSOffenlegung{}
	}
	d.zahlungen[q.K] = &quantenSOffenlegung{bindung: v.Bindung, y: q.Y, x: q.X, salz: q.Salz}
}

// anteileZahlung: die eigenen Anteile aller Stellen, erst nach der Endgueltigkeit
// der Vorlage. Ohne Pfade, denn mit allen Werten rechnet jeder die Wurzel selbst.
func (d *quantenWDienst) anteileZahlung(K string, t *quantenSToken, index, ab int) (QuantenWAnteilAusgabe, error) {
	if index != 0 || ab != 0 {
		return QuantenWAnteilAusgabe{}, quantenWFehler("index %d, ab %d: hier nur 0", index, ab)
	}
	if t.Vorlage == nil || !d.reif(quantenSVorlageSicht(K, t.Vorlage)) {
		return QuantenWAnteilAusgabe{}, quantenWFehler("keine endgueltige Vorlage -- vorher kein Anteil")
	}
	e, _, err := d.laden(K)
	if err != nil {
		return QuantenWAnteilAusgabe{}, err
	}
	if e == nil || len(e.Anteile) != t.N { // ein wartender Eintrag hat noch keine
		return QuantenWAnteilAusgabe{}, quantenWFehler("keine Anteile zu diesem Token im Tresor")
	}
	return QuantenWAnteilAusgabe{K: K, X: e.X, Y: e.Anteile}, nil
}

// quantenSZahlungRuheHoechstens: So lange ruht eine Zahlung nach ihrer Frist hoechstens
// zwischen zwei Versuchen (Sekunden).
const quantenSZahlungRuheHoechstens int64 = 3600

// quantenSZahlungSpaet: so viele Sekunden ist die Frist dieser Vorlage vorbei; 0 =
// der Empfaenger kann noch bezahlt werden.
func quantenSZahlungSpaet(v *quantenSVorlage, jetzt int64) int64 {
	return max(0, jetzt-v.Zeit-quantenWFristOffen)
}

// zahlungRuht: Nach der Frist folgt auf einen Fehlschlag eine Pause, ein Achtel der
// Zeit seit dem Ende der Frist. Sonst belegte eine Zahlung, zu der die Anteile fehlen,
// bis zum Ende ihrer Laufzeit in jedem Takt die Nachbarn.
func (d *quantenWDienst) zahlungRuht(K string, v *quantenSVorlage, jetzt int64) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	m, da := d.gescheitert[K]
	return da && jetzt < m.zeit+min(quantenSZahlungSpaet(v, jetzt)/8, quantenSZahlungRuheHoechstens)
}

// taktZahlung: ein Token fuer Zahlungen. Liegt die Offenlegung zu seiner
// endgueltigen Vorlage hier, reicht der Dienst die Zahlung ein, hoechstens einmal
// je Takt.
func (d *quantenWDienst) taktZahlung(ctx context.Context, K string, e *quantenWTresorKopf, t *quantenSToken, jetzt int64, gesehen map[string]bool) {
	if t.Vorlage == nil {
		return
	}
	sicht := quantenSVorlageSicht(K, t.Vorlage)
	gesehen[sicht] = true
	o := d.offengelegt(K, t.Vorlage)
	if !d.reif(sicht) || o == nil || o.durchgefallen {
		return
	}
	if !d.darfEinreichen(K, e, 0, 0, 1, jetzt, gesehen) || d.schonGesendet(K, 0, 0, jetzt, gesehen) || d.zahlungRuht(K, t.Vorlage, jetzt) || ctx.Err() != nil || !d.nochFrei() {
		return
	}
	err := d.zahlungEinreichen(ctx, K, e, t, o)
	d.ausgangMerken(ctx, K, 0, 0, 1, false, jetzt, err)
	if !errors.Is(err, errQuantenWSpaeter) {
		d.gesendetMerken(K, 0, 0, jetzt, gesehen) // auch nach einem Nein: erst nach der Pause wieder
	}
}

func (d *quantenWDienst) zahlungEinreichen(ctx context.Context, K string, e *quantenWTresorKopf, t *quantenSToken, o *quantenSOffenlegung) error {
	eigen, err := d.anteileZahlung(K, t, 0, 0)
	if err != nil {
		return err
	}
	fremde, verpasst := d.nachbarAnteile(ctx, K, e, eigen)
	aus := append([]QuantenWAnteilAusgabe{eigen}, fremde...)
	q := QuantenWAngaben{K: K, Y: o.y, X: o.x, Salz: o.salz}
	for _, wahl := range quantenWAuswahlen(len(aus), t.T, quantenWSammelVersuche) {
		werte, ok := quantenSZahlWerteSammeln(K, t, aus, wahl)
		if !ok {
			continue
		}
		q.Werte = werte
		if u := t.messungPruefen(&q); u.regel != "" {
			d.durchgefallen(K, t.Vorlage)
			fmt.Printf("[quanten_s] Zahlung %s nicht eingereicht: %s\n", K[:12], u.text)
			return errQuantenWSpaeter // nicht gescheitert: Es gibt nichts einzureichen
		}
		if err := d.senden(ctx, quantenSBezahlenTxArt, q); err != nil {
			if !errors.Is(err, errQuantenWSpaeter) {
				d.zaehler.abgewiesen.Add(1)
			}
			return err
		}
		d.zaehler.eingereicht.Add(1)
		return nil
	}
	if verpasst > 0 && len(aus)+verpasst >= t.T {
		return errQuantenWSpaeter
	}
	return errQuantenWAnteileFehlen
}

func (d *quantenWDienst) durchgefallen(K string, v *quantenSVorlage) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if o := d.zahlungen[K]; o != nil && o.bindung == v.Bindung {
		o.durchgefallen = true
	}
}

// quantenSZahlWerteSammeln: die Werte aller Stellen aus den Anteilen der Auswahl,
// in der Form der Transaktion. false: Ein Anteil passt nicht zur Form, oder die
// Werte ergeben die Wurzel der Ausgabe nicht, etwa weil einer falsch ist.
func quantenSZahlWerteSammeln(K string, t *quantenSToken, aus []QuantenWAnteilAusgabe, wahl []int) (string, bool) {
	anteile := make([][]*big.Int, len(wahl))
	for j, w := range wahl {
		if len(aus[w].Y) != t.N {
			return "", false
		}
		for _, h := range aus[w].Y {
			y, ok := new(big.Int), len(h) > 0 && len(h) <= quantenSWertZeichen && kleinHex(h)
			if ok {
				_, ok = y.SetString(h, 16)
			}
			if !ok {
				return "", false
			}
			anteile[j] = append(anteile[j], y)
		}
	}
	// Dieselben Validatoren an jeder Stelle: Wie schwer jeder zaehlt, sagt eine
	// Zusammensetzung mit 1 fuer ihn und 0 fuer die anderen.
	gewicht := make([]*big.Int, len(wahl))
	for j := range wahl {
		eins := make([]quantenWAnteil, len(wahl))
		for l, w := range wahl {
			eins[l] = quantenWAnteil{X: aus[w].X, Y: new(big.Int)}
		}
		eins[j].Y.SetInt64(1)
		gewicht[j] = quantenWZusammensetzen(eins)
	}
	var text strings.Builder
	blaetter := make([][32]byte, t.N)
	for i := range blaetter {
		wert := new(big.Int)
		for j, g := range gewicht {
			wert.Add(wert, new(big.Int).Mul(g, anteile[j][i]))
		}
		wert.Mod(wert, quantenWP)
		blaetter[i] = quantenWPruefsumme(K, i, wert)
		fmt.Fprintf(&text, "%0*x", quantenSWertZeichen, wert)
	}
	return text.String(), len(wahl) == t.T && quantenWMerkleWurzel(blaetter) == t.Wurzel
}

func (a *APIServer) handleQuantenSZahlung(w http.ResponseWriter, r *http.Request) {
	writeJSONCORS(w)
	d := a.state.quantenWDienstJetzt()
	if d == nil || !quantenSZahlungAktiv(time.Now().Unix()) {
		jsonError(w, "quantum money payment tokens not active", http.StatusConflict)
		return
	}
	if !burstErlaubt("quanten-w-dienst:"+erneuerungsAbsender(r), burstQuantenWDienstJeIP, burstFenster) {
		jsonError(w, "too many requests from this address", http.StatusTooManyRequests)
		return
	}
	q := QuantenSOffenlegungAnfrage{K: r.URL.Query().Get("k")}
	switch r.Method {
	case http.MethodGet:
	case http.MethodPost:
		q.K = ""
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, quantenSOffenlegungKoerperMax))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&q); err != nil {
			jsonError(w, "invalid JSON", http.StatusBadRequest)
			return
		}
	default:
		jsonError(w, "GET or POST only", http.StatusMethodNotAllowed)
		return
	}
	if !istHash64(q.K) {
		jsonError(w, "k", http.StatusBadRequest)
		return
	}
	var st QuantenSZahlungStand
	var err error
	if r.Method == http.MethodGet {
		st, err = d.zahlungStand(q.K)
	} else {
		st, err = d.offenlegungAnnehmen(q)
	}
	if err != nil {
		quantenWDienstFehler(w, "Zahlung", err)
		return
	}
	json.NewEncoder(w).Encode(st)
}
