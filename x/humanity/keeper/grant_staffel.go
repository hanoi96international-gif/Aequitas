package keeper

// Gestaffelter Zuschuss (WP 2 aus docs/LEBENDIGKEIT_GEGEN_DEEPFAKES.md).
//
// WAS. Eine Registrierung, die der Coordinator als "gelb" einstuft
// (Lebendigkeit unsicher oder Herkunft auffaellig), bekommt die 1.000 AEQ
// nicht auf einmal: 200 sofort, 800 als Staffel ueber 30 Tage -- und die
// Staffel laeuft erst, wenn eine zweite Lebendigkeitspruefung (Transaktion
// liveness_renewal) bestanden ist. Bleibt sie aus, pausiert die Staffel; sie
// laeuft weiter, sobald sie kommt. Niemand verliert etwas ausser Zeit. Eine
// Deepfake-Farm dagegen muesste jede Kunstfigur zweimal durch eine zufaellige
// Pruefung bringen, um an den Grossteil des Zuschusses zu kommen.
//
// GELDMENGE. Die vollen 1.000 AEQ entstehen bei der Registrierung -- 200 im
// Guthaben, 800 in GrantStagedRest. Die Summe aus beiden ist der Zuschuss;
// TotalSupply = Menschen x 1.000 bleibt wahr (supply_measured.go zaehlt
// GrantStagedRest mit, siehe dort). Der Rest ist nicht ausgebbar, nicht
// uebertragbar und unterliegt keiner Demurrage: er ist ein Anspruch, kein
// Guthaben.
//
// SPAETESTENS AN TAG 30 (Entscheidung 18.10.2026, docs/VERIFIER_PRINZIPIEN.md
// "Festgelegte Entscheidungen"). Die Zweitpruefung BESCHLEUNIGT die Staffel,
// sie ist keine Bedingung: Ab GrantStagedUntil (Registrierung + 30 Tage)
// gibt die Tagesrunde den ganzen Rest frei, auch ohne Erneuerung. Mit
// Erneuerung laeuft vorher die Tagesrate, und an Tag 30 kommt der Rest --
// wer die Pruefung macht, ist nie langsamer als wer sie auslaesst. Anhalten
// kann die Freigabe an Tag 30 nur ein begruendeter Einspruch verschiedener
// Betreiber-Menschen (staffel_einspruch.go), und auch der nur befristet.
// Keine Regel haelt einem Menschen Geld ohne Zeitgrenze zurueck.
// staffelFreigabeHoechstens ist die eine Rechnung dafuer -- beim Erzeuger
// (grantReleasesLocked) wie beim Nachspielen (nachrechnen_freigabe.go).
//
// SCHLAFEND. Nichts davon wirkt vor stagedGrantActivationUnix. Bis dahin wird
// grant_class ignoriert (voller Zuschuss wie immer), liveness_renewal und
// grant_release sind Leerlauf. Die Konstante steht auf 2100 -- WP 4 setzt das
// echte Datum, wenn die Schwellen aus echten Aufnahmen stehen (mindestens 20
// echte Registrierungen). Ein Datum im Code und nicht in einer
// Umgebungsvariablen, weil alle Knoten dieselbe Antwort geben muessen: ein
// Knoten mit anderer Einstellung liefe auseinander.
//
// DETERMINISMUS. Der Produzent entscheidet (Klasse aus der Herkunftsnotiz des
// eigenen /api/prove, Freigaben im Tagesdurchlauf nach Adressreihenfolge aus
// der Datenbank), die Bloecke tragen die Betraege, das Nachspielen wendet sie
// an -- dasselbe Modell wie ubi_distribution. Alle drei Felder stehen im
// accountLeaf (nur wenn sie ungleich null sind, damit bestehende Konten ihren
// Blattwert behalten) und im Snapshot (omitempty, aus demselben Grund).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net"
	"net/http"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	// 2100-01-01T00:00:00Z, Platzhalter. WP 4 setzt das echte Datum -- aber
	// erst, wenn drei Dinge stehen (TestStaffel_SchlaeftBisZulassungUndStreng
	// wird sonst rot, und ihn zu aendern ist die bewusste Entscheidung):
	//   - Coordinatoren werden im Konsens zugelassen und entzogen -- der
	//     Baustein steht (coordinator_zulassung.go; registerLeserAb <=
	//     Staffel, erzwungen in TestStaffel_ZulassungVorDerStaffel), aber
	//     eine Bindung im Register kostet nichts (Sicherheitsdurchgang #310,
	//     H1): OFFEN, was die Zulassung knapp macht;
	//   - der strenge Modus beginnt spaetestens mit der Staffel;
	//   - Bindung und Bescheinigung tragen die Chain-ID
	//     (coordinator_nachrichten.go, v2; im Konsens nur v2);
	//   - die Staffel haelt nichts ohne Zeitgrenze zurueck: spaetestens 30
	//     Tage nach der Registrierung frei, angehalten nur durch begruendeten
	//     Einspruch im Quorum (docs/VERIFIER_PRINZIPIEN.md, 18.10.2026).
	stagedGrantActivationUnix int64 = 4102444800

	grantKlasseSofort     = "sofort"
	grantKlasseGestaffelt = "gestaffelt"

	grantSofortAnteil  = 200.0 // AEQ sofort im Guthaben
	grantStaffelAnteil = 800.0 // AEQ als Staffel
	grantStaffelTage   = 30

	// Die Zweitpruefung zaehlt erst ab Tag 7 nach der Registrierung. Sonst
	// ist sie keine Pruefung an einem ANDEREN Tag, sondern dieselbe Sitzung
	// zweimal -- und genau die Wiederholung ueber Tage ist es, die eine
	// Deepfake-Farm teuer macht (docs/LEBENDIGKEIT_GEGEN_DEEPFAKES.md).
	erneuerungMindestTage = 7
)

// stagedGrantActivationOverride: nur fuer Tests (0 = Konstante gilt).
var stagedGrantActivationOverride atomic.Int64

func stagedGrantAktiv(blockUnix int64) bool {
	return blockUnix >= stagedGrantAb()
}

// stagedGrantAb: der Stichtag der Staffel (Konstante oder Testwert).
func stagedGrantAb() int64 {
	if o := stagedGrantActivationOverride.Load(); o > 0 {
		return o
	}
	return stagedGrantActivationUnix
}

// grantStaffelTagesrate ist der Betrag, den ein Tagesdurchlauf freigibt:
// 800 / 30, auf 6 Stellen gerundet (round6 ist die Rundung der ganzen
// Kette). 30 Tage x 26,666667 = 800,00001; der letzte Tag gibt nur den Rest.
func grantStaffelTagesrate() float64 {
	return round6(grantStaffelAnteil / grantStaffelTage)
}

// grantKlasseNormalisiert bildet alles, was nicht ausdruecklich "gestaffelt"
// ist, auf "sofort" ab -- ein Tippfehler darf niemanden schlechter stellen.
func grantKlasseNormalisiert(k string) string {
	if strings.EqualFold(strings.TrimSpace(k), grantKlasseGestaffelt) {
		return grantKlasseGestaffelt
	}
	return grantKlasseSofort
}

// grantBeiRegistrierung teilt den Zuschuss auf. Vor der Aktivierung: alles
// sofort, egal was die Klasse sagt.
func grantBeiRegistrierung(klasse string, blockUnix int64) (sofort, staffel float64) {
	if !stagedGrantAktiv(blockUnix) || grantKlasseNormalisiert(klasse) != grantKlasseGestaffelt {
		return registrationGrant, 0
	}
	return grantSofortAnteil, grantStaffelAnteil
}

// EIN ZEITPUNKT (05.10.2026).
//
// GrantStagedUntil und LivenessRenewedAt stehen im Blatt der StateRoot
// (accountLeaf, sobald eine Staffel existiert). Bis hierhin setzte der
// annehmende Knoten beide nach SEINER Uhr (Registrierung: time.Now(),
// Erneuerung: now) und jeder Nachspielende nach der Blockzeit -- zwei
// verschiedene Werte, also ab der Aktivierung fuer jedes gestaffelte Konto
// eine StateRoot-Abweichung zwischen Erzeuger und allen anderen. Jetzt nehmen
// beide denselben Wert aus der Transaktion:
//
//   - Registrierung: RegAt, den Annahmezeitpunkt, den der Erzeuger in die
//     Transaktion schreibt (V8 wie V7; V8 prueft ihn zusaetzlich gegen die
//     Unterschrift der Wallet, pruefeRegistrierungV8). staffelRegZeit
//     begrenzt ihn auf [Blockzeit - 1 Tag, Blockzeit + 5 min] -- auf beiden
//     Seiten, beim Erzeuger mit seiner Uhr. Ohne die untere Grenze verkuerzte
//     eine rueckdatierte Registrierung die Wartezeit bis zur Erneuerung oder
//     fiele vor die Aktivierung (voller Zuschuss sofort); ohne die obere
//     liesse ein vordatierter (bis MaxInt64) die Staffel ewig laufen oder
//     liefe ueber. Kommt eine Registrierung mehr als einen Tag nach der
//     Annahme in einen Block (Wiederanlauf), greift die untere Grenze beim
//     Erzeuger und beim Nachspielenden an verschiedenen Uhren -- dieses eine
//     Konto weicht dann um die Sekunden bis zum Block ab; die Kette haelt
//     nicht an.
//   - Erneuerung: issued_at aus der Bescheinigung (DistributionAt) als WERT.
//     Ob die Staffel gilt, entscheidet weiter die Blockzeit -- sonst haette
//     ein Erzeuger mit einem issued_at nach dem Stichtag die Erneuerung schon
//     heute setzen koennen (zweiter Sicherheitsdurchgang zu #295). issued_at
//     darf hoechstens 5 min nach dem Block liegen; fehlt er oder liegt er
//     spaeter, schaltet die Erneuerung nichts frei (nachrechnen_erneuerung.go
//     meldet sie).
//
// Vor der Aktivierung aendert sich nichts: Vor 2100 ist jede Staffel
// Leerlauf, gemessen an der Blockzeit wie bisher, und RegAt aendert an einer
// Registrierung ohne Staffel nichts.

// staffelRegZeit: der Zeitpunkt, nach dem eine Registrierung ihre Staffel
// bemisst -- beim Nachspielen mit der Blockzeit, beim Erzeuger mit seiner
// Uhr. Ohne RegAt oder mit einem RegAt nach (Bezug + 5 min) der Bezug selbst.
func staffelRegZeit(regAt, bezug int64) int64 {
	if regAt <= 0 || regAt > bezug+v8NachspielKarenz {
		return bezug
	}
	if fruehestens := bezug - 86400; regAt < fruehestens {
		return fruehestens
	}
	return regAt
}

// applyLivenessRenewalDeltaLocked wendet eine liveness_renewal an: der
// Zeitpunkt wird gesetzt, die Staffel darf laufen. Idempotent -- ein zweites
// Nachspielen derselben Erneuerung aendert nichts. Vor der Aktivierung
// Leerlauf, gemessen an der Blockzeit (bei der Annahme: jetzt). zeit ist
// der bescheinigte Zeitpunkt (issued_at) und wird der Wert -- bei der
// Annahme wie beim Nachspielen (siehe "EIN ZEITPUNKT"); fehlt er oder liegt
// er mehr als 5 min nach dem Block, schaltet die Erneuerung nichts frei.
// Caller haelt cs.mu.
func (cs *ChainState) applyLivenessRenewalDeltaLocked(ctx context.Context, address string, zeit, blockUnix int64) error {
	if !stagedGrantAktiv(blockUnix) {
		return nil
	}
	if zeit <= 0 || zeit > blockUnix+nachweisHoechstensVoraus {
		return nil
	}
	address = strings.ToLower(strings.TrimSpace(address))
	cs.ensureAccountLoadedCtx(ctx, address)
	acc, ok := cs.accounts.Get(address)
	if !ok || !acc.IsHuman {
		return fmt.Errorf("liveness_renewal fuer %s: kein registrierter Mensch", address)
	}
	if acc.LivenessRenewedAt >= zeit {
		return nil // schon erneuert (Replay derselben Transaktion)
	}
	acc.LivenessRenewedAt = zeit
	return cs.saveAccountToDBCtx(ctx, acc)
}

// applyGrantReleaseDeltaLocked bewegt einen Freigabebetrag vom Staffelrest
// ins Guthaben. Der Betrag stammt aus der Transaktion (vom Produzenten
// berechnet), wird aber auf den vorhandenen Rest gedeckelt -- ein Block kann
// nie mehr freigeben, als das Konto traegt. Caller haelt cs.mu.
func (cs *ChainState) applyGrantReleaseDeltaLocked(ctx context.Context, address string, amount float64, blockUnix int64) error {
	if !stagedGrantAktiv(blockUnix) {
		return nil
	}
	address = strings.ToLower(strings.TrimSpace(address))
	if amount <= 0 {
		return fmt.Errorf("grant_release fuer %s: Betrag %.6f", address, amount)
	}
	cs.ensureAccountLoadedCtx(ctx, address)
	acc, ok := cs.accounts.Get(address)
	if !ok || !acc.IsHuman {
		return fmt.Errorf("grant_release fuer %s: kein registrierter Mensch", address)
	}
	if acc.GrantStagedRest <= 0 {
		return nil // nichts mehr offen -- Replay einer schon angewandten Freigabe
	}
	frei := NewDecimal(amount)
	if frei > acc.GrantStagedRest {
		frei = acc.GrantStagedRest
	}
	acc.GrantStagedRest -= frei
	acc.Balance = acc.Balance.Add(frei)
	if acc.GrantStagedRest == 0 {
		acc.GrantStagedUntil = 0
	}
	touchActivityAt(acc, blockUnix)
	if err := cs.enforceWealthCapLockedCtx(ctx, acc); err != nil {
		return err
	}
	return cs.saveAccountToDBCtx(ctx, acc)
}

// Was staffelFreigabeHoechstens ueber eine Freigabe sagt, wenn sie nichts
// freigeben darf -- die Namen der Befunde beim Nachspielen.
const (
	freigabeOhneLebenszeichen = "freigabe_ohne_lebenszeichen"
	freigabeAngehalten        = "freigabe_angehalten"
)

// staffelFreigabeHoechstens: wie viel eine Tagesrunde zur Rundenzeit t
// hoechstens freigeben darf -- die eine Rechnung fuer Erzeuger und
// Nachspielende, nur aus dem Kettenzustand des Kontos und t:
//
//   - kein offener Rest: 0;
//   - ab GrantStagedUntil (Tag 30) der ganze Rest -- ausser ein Einspruch
//     haelt ihn an (staffelEinspruchHaelt);
//   - vorher mit gueltiger Erneuerung die Tagesrate, gedeckelt auf den Rest;
//   - sonst 0, mit dem Grund als Befundname.
//
// Ein GrantStagedUntil von 0 bei offenem Rest gibt es nur in Testkonten von
// vor dieser Regel; es zaehlt als "Tag 30 noch nicht erreicht".
func staffelFreigabeHoechstens(acc *AccountState, t int64) (betrag float64, regel string) {
	if acc == nil || acc.GrantStagedRest <= 0 {
		return 0, ""
	}
	rest := round6(acc.GrantStagedRest.Float())
	angehalten := staffelEinspruchHaelt(acc, t)
	if acc.GrantStagedUntil > 0 && t >= acc.GrantStagedUntil && !angehalten {
		return rest, ""
	}
	if staffelErneuertGueltig(acc) {
		return math.Min(grantStaffelTagesrate(), rest), ""
	}
	if angehalten {
		return 0, freigabeAngehalten
	}
	return 0, freigabeOhneLebenszeichen
}

// grantReleasesLocked berechnet die Freigaben eines Tagesdurchlaufs nach
// staffelFreigabeHoechstens: mit Erneuerung die Tagesrate, ab Tag 30 der
// ganze Rest. Jede Freigabe traegt die Rundenzeit (DistributionAt), damit
// jeder Nachspielende mit derselben Zeit rechnet. Reihenfolge nach Adresse
// aus der Datenbank, damit jeder Knoten dieselben Transaktionen in derselben
// Reihenfolge sieht. Ohne Datenbank (Tests) aus dem Speicher, sortiert. Vor
// der Aktivierung leer. Caller haelt cs.mu.
func (cs *ChainState) grantReleasesLocked(ctx context.Context, ubiAt int64) ([]Transaction, error) {
	if !stagedGrantAktiv(ubiAt) {
		return nil, nil
	}
	var adressen []string
	if cs.db != nil {
		// Nur eine Vorauswahl (Erneuerung oder Tag 30 erreicht); ob und wie
		// viel, entscheidet staffelFreigabeHoechstens.
		rows, err := cs.dbExecCtx(ctx).Query(
			`SELECT lower(address) FROM chain_accounts
			 WHERE is_human = true AND COALESCE(grant_staged_rest, 0) > 0
			   AND (COALESCE(liveness_renewed_at, 0) > 0
			        OR (COALESCE(grant_staged_until, 0) > 0 AND grant_staged_until <= $1))
			 ORDER BY lower(address)`, ubiAt)
		if err != nil {
			return nil, fmt.Errorf("grant releases: %w", err)
		}
		for rows.Next() {
			var a string
			if rows.Scan(&a) == nil {
				adressen = append(adressen, a)
			}
		}
		rows.Close()
	} else {
		cs.accounts.Range(func(a string, acc *AccountState) bool {
			if acc.IsHuman && acc.GrantStagedRest > 0 {
				adressen = append(adressen, strings.ToLower(a))
			}
			return true
		})
		sort.Strings(adressen)
	}
	offen, err := cs.offeneStaffelAuftraege(ctx)
	if err != nil {
		// Fail-closed wie die Vorauswahl oben: ohne Wissen, was offen ist,
		// keine Runde. Ein Lesefehler mitten in der Datenbank-Transaktion
		// liesse sie ohnehin nicht weiterlaufen.
		return nil, fmt.Errorf("grant releases: offene Auftraege: %w", err)
	}
	var txs []Transaction
	for _, a := range adressen {
		if offen[a] {
			continue
		}
		cs.ensureAccountLoadedCtx(ctx, a)
		acc, ok := cs.accounts.Get(a)
		if !ok || !acc.IsHuman {
			continue
		}
		betrag, _ := staffelFreigabeHoechstens(acc, ubiAt)
		if betrag <= 0 {
			continue
		}
		if err := cs.applyGrantReleaseDeltaLocked(ctx, a, betrag, ubiAt); err != nil {
			return nil, err
		}
		txs = append(txs, Transaction{Type: "grant_release", Wallet: a, Amount: betrag, DistributionAt: ubiAt})
	}
	return txs, nil
}

// offeneStaffelAuftraege: die Wallets, fuer die eine angewandte Erneuerung
// oder ein angewandter Einspruch noch in keinem Block steht.
//
// WARUM. Der Erzeuger wendet beide bei der Annahme sofort an
// (runAtomicWithOutbox), die Transaktion steht aber erst im naechsten Block.
// Gaebe die Tagesrunde dazwischen frei, und stuende die Runde in einem Block
// VOR der Erneuerung (andere Blockaufteilung, zurueckgelegter Ausgang),
// saehe jeder Nachspielende eine Freigabe ohne gueltige Pruefung
// (freigabe_ohne_lebenszeichen, freigabe_angehalten) -- im strengen Modus ein
// ungueltiger Block. Dieselbe Lage wie beim Lebensnachweis
// (lebensnachweis_runde.go); hier genuegt es, genau diese Wallets eine
// Runde auszulassen: ob eine Freigabe FEHLT, prueft kein Nachspielender, und
// am naechsten Tag steht der Auftrag im Block. Kein Konsens, nur der
// Erzeuger. Ohne Datenbank (Tests) gibt es keinen Ausgang.
func (cs *ChainState) offeneStaffelAuftraege(ctx context.Context) (map[string]bool, error) {
	offen := map[string]bool{}
	if cs.db == nil {
		return offen, nil
	}
	rows, err := cs.dbExecCtx(ctx).Query(
		`SELECT DISTINCT lower(tx_json::json ->> 'wallet') FROM pending_txs
		  WHERE included_at = 0 AND (tx_json::json ->> 'type') IN ('liveness_renewal', $1, 'umzug_ankuendigen')`,
		staffelEinspruchTxArt)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var w string
		if err := rows.Scan(&w); err != nil {
			return nil, err
		}
		offen[w] = true
	}
	return offen, rows.Err()
}

// StaffelStand fuer /api/balance und die App: was offen ist, ob die Staffel
// laeuft, wann erneuert wurde.
func StaffelStand(acc *AccountState) map[string]interface{} {
	if acc == nil || (acc.GrantStagedRest == 0 && acc.LivenessRenewedAt == 0) {
		return nil
	}
	m := map[string]interface{}{
		"rest_aeq":      acc.GrantStagedRest.Float(),
		"laeuft":        acc.GrantStagedRest > 0 && staffelErneuertGueltig(acc),
		"erneuert_am":   acc.LivenessRenewedAt,
		"bis":           acc.GrantStagedUntil,
		"frei_ab":       staffelFreiAb(acc),
		"tagesrate_aeq": grantStaffelTagesrate(),
		"bedeutung":     "Teil des Startzuschusses. Er wird spaetestens 30 Tage nach der Registrierung ganz frei; eine zweite Lebendigkeitspruefung ab Tag 7 gibt ihn schon vorher taeglich frei. Kein Verlust.",
	}
	if acc.StaffelEinspruchAm > 0 {
		m["einspruch_am"] = acc.StaffelEinspruchAm
	}
	return m
}

// ------------------------------------------------------------ Herkunft

// proveHerkunftKlasse haelt je Nullifier die Klasse fest, die der
// Proof-Server aus der Coordinator-Bescheinigung gelesen hat (grantClass in
// der /prove-Antwort). Wie proveHerkunft: kurzlebig, nur im Arbeitsspeicher.
var proveHerkunftKlasse sync.Map

// grantKlasseAusHerkunft liefert die Klasse fuer einen Nullifier ("" = keine
// Notiz = sofort).
func grantKlasseAusHerkunft(nullifier string) string {
	v, ok := proveHerkunftKlasse.Load(nullifierSchluessel(nullifier))
	if !ok {
		return ""
	}
	k, _ := v.(string)
	return k
}

// merkeProveKlasse liest grantClass aus einer /prove-Antwort.
func merkeProveKlasse(respBody []byte) {
	var b struct {
		ZKNullifier string `json:"zkNullifier"`
		GrantClass  string `json:"grantClass"`
	}
	if err := json.Unmarshal(respBody, &b); err != nil || b.ZKNullifier == "" || b.GrantClass == "" {
		return
	}
	proveHerkunftKlasse.Store(nullifierSchluessel(b.ZKNullifier), grantKlasseNormalisiert(b.GrantClass))
}

// ------------------------------------------------------------ API

// erneuerungsGrenze: hoechstens burstErneuerungJeIP Erneuerungen je Minute und
// Absender (Pruefung #314, LOW-3: je Anfrage eine Registerabfrage und die
// Zulassung, beides Datenbank). Gezaehlt auf dem Knoten, den der Coordinator
// erreicht -- VOR der Weiterleitung zum Zustaendigen (zumLeiter), sonst
// zaehlte der Zustaendige alle Anfragen eines Folgers unter dessen Adresse
// (ein Angreifer sperrte so jeden ehrlichen Coordinator hinter demselben
// Folger aus) oder, mit dem Folger in der Freiliste, gar nicht (Pruefung von
// #319, MEDIUM-1). Beim Empfaenger zaehlt eine weitergeleitete Anfrage
//   - mit gueltigem Nachweis (weiterleitung_nachweis.go) unter dem Absender,
//     fuer den der Folger sie unterschrieben hat -- mit derselben Grenze, in
//     einem eigenen Zaehler je Folger. Ein Angreifer verbraucht so nur sein
//     eigenes Budget; einen gemeinsamen Vorrat gibt es nicht (Pruefungen von
//     #319, MEDIUM-7 und MEDIUM-11);
//   - ohne Nachweis von einem Knoten der Freiliste (TCP-Adresse; aeltere
//     Folger) gar nicht;
//   - sonst -- auch mit gefaelschtem Kopf -- wie eine direkte Anfrage unter
//     ihrer Adresse (Pruefung von #319, LOW-8).
//
// Hoechstens burstNachweisPruefungJeIP Nachweise je Minute und Absender
// werden geprueft oder sind gerade in Pruefung -- unabhaengig vom
// Direktzaehler. Gueltige zaehlen danach nicht mehr mit.
//
// Vor der Aktivierung der Staffel nichts (der Handler antwortet 409).
func (a *APIServer) erneuerungsGrenze(next http.HandlerFunc) http.HandlerFunc {
	return a.nachweisGrenze(erneuerungsGrenzArt, next)
}

// nachweisGrenzArt: was eine Annahme mit Coordinator-Bescheinigung
// (Erneuerung, Lebensnachweis) an der Grenze unterscheidet -- je Art eigene
// Zaehler, sonst verbrauchte die eine das Budget der anderen.
type nachweisGrenzArt struct {
	aktiv      func(int64) bool
	inaktiv    string // Antwort (409) vor dem Stichtag
	direkt     string // Praefix des Direktzaehlers je Absender
	pruefung   string // Praefix des Zaehlers fuer Nachweispruefungen
	von        string // Praefix weitergeleiteter Anfragen (Karte erneuerungVon)
	zuVieleTxt string // Antwort (429)
}

var erneuerungsGrenzArt = nachweisGrenzArt{
	aktiv:      stagedGrantAktiv,
	inaktiv:    "staged grant not active yet",
	direkt:     "liveness-renewal:",
	pruefung:   "liveness-renewal-pruefung:",
	von:        erneuerungVonPraefix,
	zuVieleTxt: "too many renewal requests from this address -- please retry in a minute",
}

// nachweisGrenze: die Grenze aus erneuerungsGrenze, je Art (oben).
func (a *APIServer) nachweisGrenze(art nachweisGrenzArt, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			next(w, r)
			return
		}
		// Vor dem Stichtag gleich hier: nichts zaehlen, nichts unterschreiben
		// und weiterleiten, nur damit der Zustaendige 409 sagt (Pruefung von
		// #319, INFO-22).
		if !art.aktiv(time.Now().Unix()) {
			writeJSONCORS(w)
			jsonError(w, art.inaktiv, http.StatusConflict)
			return
		}
		absender := erneuerungsAbsender(r)
		schluessel := art.direkt + absender
		if r.Header.Get(weitergeleitetKopf) != "" {
			// Die Pruefung haengt nicht am Direktzaehler: ein gescheiterter
			// Nachweis faellt dort hinein und sperrte sonst auch die
			// gueltigen danach (Pruefung von #319, LOW-24). Ihre Kosten
			// (Koerper lesen, ecrecover) deckelt eine eigene, grosszuegige
			// Grenze je Absender. Gebucht wird VOR der Pruefung -- ein
			// Nachsehen ohne Buchung liess gleichzeitige Anfragen (langsamer
			// Koerper) alle vorbei, bevor die erste buchte (LOW-30). Ein
			// gueltiger Nachweis bekommt seine Buchung zurueck: sonst teilten
			// sich die eines ehrlichen Folgers das Budget mit jedem, der ueber
			// ihn kommt, und ein Angreifer mit 21 Adressen sperrte alle hinter
			// ihm aus (MEDIUM-28).
			fuer := ""
			pruefung := art.pruefung + absender
			if r.Header.Get(weiterleitungNachweisKopf) != "" {
				if gebucht, ok := burstBuchen(pruefung, burstNachweisPruefungJeIP, burstFenster); ok {
					fuer = a.state.weiterleitungFuer(r, time.Now())
					if fuer != "" {
						burstErstatten(pruefung, gebucht)
					}
				}
			}
			if fuer != "" {
				schluessel = art.von + fuer
			} else if rpcRateLimitFrei(r) {
				next(w, r)
				return
			}
		}
		if !burstErlaubt(schluessel, burstErneuerungJeIP, burstFenster) {
			writeJSONCORS(w)
			jsonError(w, art.zuVieleTxt, http.StatusTooManyRequests)
			return
		}
		next(w, r)
	}
}

// erneuerungsAbsender: unter welcher Adresse eine Erneuerung zaehlt -- die
// IP aus clientIP in einer Schreibweise, und wenn clientIP keine IP ist
// (Kopf eines privaten TCP-Partners), die TCP-Adresse: sonst zaehlte jede
// erfundene Schreibweise unter einem neuen Schluessel (Pruefung von #319,
// INFO-23). zumLeiter leitet eine solche Anfrage nicht weiter.
func erneuerungsAbsender(r *http.Request) string {
	if ip := net.ParseIP(clientIP(r)); ip != nil {
		return ip.String()
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.String()
	}
	return host
}

// handleLivenessRenewal nimmt eine Erneuerung entgegen: der Coordinator hat
// eine zweite Lebendigkeitspruefung bestanden gesehen und das mit seinem
// Ed25519-Schluessel bescheinigt (erneuerungsNachricht, mit Chain-ID).
// Der Schluessel muss im Coordinator-Register dieses Knotens stehen (daher
// kommt die Bindung, die in die Transaktion geht); ueber die Gueltigkeit
// entscheidet bescheinigungPruefen, wie bei jedem Nachspielenden. Angenommen
// wird nur fuer Konten mit offener Staffel -- fuer alle anderen gibt es nichts
// zu erneuern. Vor der Aktivierung antwortet der Endpunkt 409.
func (a *APIServer) handleLivenessRenewal(w http.ResponseWriter, r *http.Request) {
	writeJSONCORS(w)
	if r.Method != http.MethodPost {
		jsonError(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	if !stagedGrantAktiv(time.Now().Unix()) {
		jsonError(w, "staged grant not active yet", http.StatusConflict)
		return
	}
	var req struct {
		Wallet    string `json:"wallet"`
		IssuedAt  int64  `json:"issued_at"`
		Signature string `json:"signature"`
		PublicKey string `json:"public_key"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&req); err != nil {
		jsonError(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	wallet := strings.ToLower(strings.TrimSpace(req.Wallet))
	if len(wallet) != 42 || !strings.HasPrefix(wallet, "0x") {
		jsonError(w, "wallet must be a 0x address", http.StatusBadRequest)
		return
	}
	now := time.Now().Unix()
	if req.IssuedAt <= 0 || now-req.IssuedAt > 900 || req.IssuedAt-now > 60 {
		jsonError(w, "attestation expired or from the future", http.StatusBadRequest)
		return
	}
	// Die Bindung des Schluessels kommt aus dem Register dieses Knotens --
	// in die Transaktion, wo jeder andere sie selbst prueft
	// (bescheinigungPruefen). Fehlt der Eintrag oder hat er keine
	// Unterschriften (vor dem 06.10.2026 eingetragen), muss der Coordinator
	// sich einmal neu eintragen.
	// Die Unterschrift der Bescheinigung haengt nur am Schluessel und der
	// Nachricht: VOR der Registerabfrage -- eine Muell-Unterschrift kostet
	// keine Datenbank. Dieselbe Pruefung wie in bescheinigungPruefen (unten
	// noch einmal), mit derselben Schreibweise (erneuerungsTransaktion).
	if !ed25519PruefenStreng(strings.ToLower(strings.TrimSpace(req.PublicKey)), ed25519SigNormal(req.Signature),
		[]byte(erneuerungsNachricht(wallet, req.IssuedAt))) {
		jsonError(w, "invalid renewal attestation: Bescheinigung passt nicht zu Wallet und Zeitpunkt (oder ist keine Ed25519-Unterschrift in kanonischer Schreibweise)", http.StatusForbidden)
		return
	}
	bindung, ok, err := a.state.coordinatorBindungLesen(r.Context(), req.PublicKey)
	if err != nil {
		// Zeitgrenze, Abbruch oder Datenbank: abgelehnt wie "nicht
		// eingetragen", aber mit dem Rat zu wiederholen -- nicht, sich neu
		// einzutragen (Pruefung von #319, INFO-8). Die Einzelheiten gehen
		// ins Log, nicht an den Aufrufer.
		fmt.Printf("[API] liveness renewal: coordinator register not readable for %q: %v\n", kurzAdresse(wallet), err)
		jsonError(w, "coordinator register temporarily unavailable, please retry shortly", http.StatusServiceUnavailable)
		return
	}
	if !ok {
		jsonError(w, "renewal attestation not signed by a registered coordinator (or its registration predates stored signatures -- register the coordinator key again)", http.StatusForbidden)
		return
	}
	tx := erneuerungsTransaktion(wallet, req.IssuedAt, req.PublicKey, req.Signature, bindung)
	if err := a.state.bescheinigungAnnehmen(erneuerungsNachricht, wallet, req.IssuedAt, tx.Bescheinigung); err != nil {
		if errors.Is(err, errKontoNichtLesbar) {
			kontoNichtLesbarAntwort(w, "liveness renewal", tx.Bescheinigung.Mensch, err)
			return
		}
		// Ein Datenbankfehler (Zulassung) traegt Treiber- und Hostangaben:
		// die gehen ins Log, nicht an den Aufrufer (Sicherheitsdurchgang
		// #312).
		if annahmeFehlerIntern(err) {
			fmt.Printf("[API] liveness renewal failed for %s: %v\n", kurzAdresse(wallet), err)
			jsonError(w, "internal error, please retry shortly", http.StatusInternalServerError)
			return
		}
		jsonError(w, "invalid renewal attestation: "+err.Error(), http.StatusForbidden)
		return
	}
	// Ein kaltes Konto (Zeile in der Datenbank, nicht im Speicher) wird vor
	// der Sperre gelesen und nicht eingesetzt; das tut erst der atomare Teil
	// unten. Ist die Zeile nicht zu lesen, wird abgelehnt, mit dem Rat zu
	// wiederholen -- nicht mit "kein Rest".
	// Diese erste Pruefung spart nur den Rest; entschieden wird unten, unter
	// der Sperre.
	vorab, err := a.state.kontoVorLesen(r.Context(), wallet)
	var ablehnung error
	if err == nil {
		func() {
			a.state.mu.RLock()
			defer a.state.mu.RUnlock()
			var acc *AccountState
			if acc, err = a.state.ansichtsKontoLocked(wallet, vorab); err == nil {
				ablehnung = erneuerungAblehnung(acc, req.IssuedAt, now)
			}
		}()
	}
	if err != nil {
		kontoNichtLesbarAntwort(w, "liveness renewal", wallet, err)
		return
	}
	if ablehnung != nil {
		erneuerungAblehnungAntwort(w, ablehnung)
		return
	}
	// Durchs Annahme-Tor wie jeder andere Auftrag fuer ein Konto: nur der
	// Knoten, der fuer dieses Konto annimmt (Folger leiten weiter,
	// zumLeiter) -- sonst laegen Erneuerungen desselben Kontos in
	// Geschwisterbloecken.
	if err := a.state.annahmeBeginnen(wallet); err != nil {
		jsonError(w, err.Error(), http.StatusServiceUnavailable)
		return
	}
	defer a.state.annahmeEnde()
	if err := a.state.runAtomicWithOutbox([]string{wallet}, false, func(ctx context.Context) (Transaction, error) {
		// Schon erneuert: nichts mehr in den Ausgang. Die Erneuerung schaltet
		// einmal frei (LivenessRenewedAt > 0); jede weitere waere nur eine
		// Transaktion mehr in den Bloecken -- dieselbe Anfrage binnen 15
		// Minuten noch einmal geschickt lag sonst mehrfach im Ausgang
		// (zweiter Sicherheitsdurchgang #300). Unter der Sperre geprueft, damit
		// zwei gleichzeitige Anfragen nicht beide durchkommen. Nach einem
		// Einspruch (staffel_einspruch.go) zaehlt nur eine NEUERE Pruefung --
		// sie beendet die Pause, darum wird sie dann wieder angenommen.
		if err := a.state.kontenLadenLocked(ctx, wallet); err != nil {
			return Transaction{}, err
		}
		acc, _ := a.state.accounts.Get(wallet)
		if acc != nil && staffelErneuertGueltig(acc) {
			return Transaction{}, errSchonErneuert
		}
		// Noch einmal, jetzt unter der Sperre: Seit der ersten Pruefung kann
		// ein Block den Rest freigegeben haben.
		if err := erneuerungAblehnung(acc, req.IssuedAt, now); err != nil {
			return Transaction{}, err
		}
		if err := a.state.applyLivenessRenewalDeltaLocked(ctx, wallet, req.IssuedAt, now); err != nil {
			return Transaction{}, err
		}
		return tx, nil
	}); err != nil {
		if errors.Is(err, errSchonErneuert) {
			json.NewEncoder(w).Encode(map[string]interface{}{"ok": true, "wallet": wallet, "schon_erneuert": true})
			return
		}
		if errors.Is(err, errKontoNichtLesbar) {
			kontoNichtLesbarAntwort(w, "liveness renewal", wallet, err)
			return
		}
		if erneuerungAblehnungAntwort(w, err) {
			return
		}
		if annahmeFehlerIntern(err) {
			fmt.Printf("[API] liveness renewal failed for %s: %v\n", kurzAdresse(wallet), err)
			jsonError(w, "internal error, please retry shortly", http.StatusInternalServerError)
			return
		}
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	json.NewEncoder(w).Encode(map[string]interface{}{"ok": true, "wallet": wallet, "renewed_at": req.IssuedAt})
}

// errSchonErneuert: das Konto ist schon erneuert -- nichts in den Ausgang.
var errSchonErneuert = errors.New("schon erneuert")

// errKeineStaffel: kein Mensch oder kein offener Rest -- nichts zu erneuern.
var errKeineStaffel = errors.New("no staged grant on this wallet")

const erneuerungZuFruehText = "second liveness check counts from day 7 after registration"

// erneuerungZuFrueh: vor Tag 7 (erneuerungFruehestens).
type erneuerungZuFrueh struct{ ab int64 }

func (e *erneuerungZuFrueh) Error() string { return erneuerungZuFruehText }

// erneuerungAblehnung: warum die Annahme eine Erneuerung fuer acc ablehnt; nil:
// sie darf. acc ist nil ohne Konto. Der Aufrufer haelt cs.mu, zum Lesen
// genuegt.
//
// Nur bei der Annahme -- nicht in applyLivenessRenewalDeltaLocked: das
// Nachspielen bestehender Bloecke darf sich nicht aendern. Der Coordinator
// prueft dasselbe schon vor der Aufnahme (erneuerung.py); das hier haelt auch,
// wenn ein Coordinator es nicht tut.
// Tag 7 gilt fuer die Bescheinigung selbst, nicht nur fuer ihre Annahme -- so
// prueft es jeder Nachspielende (erneuerung_zu_frueh). Sonst nahme dieser
// Knoten eine an Tag 6 ausgestellte Bescheinigung an Tag 7 an, und im strengen
// Modus wiese jeder andere den Block ab.
func erneuerungAblehnung(acc *AccountState, issuedAt, jetzt int64) error {
	if acc == nil || !acc.IsHuman || acc.GrantStagedRest <= 0 {
		return errKeineStaffel
	}
	if ab := erneuerungFruehestens(acc); jetzt < ab || issuedAt < ab {
		return &erneuerungZuFrueh{ab: ab}
	}
	return nil
}

// erneuerungAblehnungAntwort schreibt die Antwort (409) auf eine Ablehnung aus
// erneuerungAblehnung; false: err ist keine, geschrieben ist nichts.
func erneuerungAblehnungAntwort(w http.ResponseWriter, err error) bool {
	var frueh *erneuerungZuFrueh
	switch {
	case errors.Is(err, errKeineStaffel):
		jsonError(w, errKeineStaffel.Error(), http.StatusConflict)
	case errors.As(err, &frueh):
		w.WriteHeader(http.StatusConflict)
		json.NewEncoder(w).Encode(map[string]interface{}{"error": erneuerungZuFruehText, "frueh_ab": frueh.ab})
	default:
		return false
	}
	return true
}

// erneuerungFruehestens: ab wann eine Erneuerung angenommen wird -- Tag 7
// nach der Registrierung. Die Registrierzeit steckt in GrantStagedUntil
// (Registrierung + 30 Tage, gesetzt in registerHumanMitKlasseLocked). Ohne
// offene Staffel 0: dann gibt es ohnehin nichts zu erneuern.
func erneuerungFruehestens(acc *AccountState) int64 {
	if acc == nil || acc.GrantStagedUntil == 0 {
		return 0
	}
	return acc.GrantStagedUntil - int64(grantStaffelTage-erneuerungMindestTage)*86400
}

// Lebendigkeitsbescheinigung: was der Coordinator unterschrieben hat, so wie
// es in der Transaktion steht. Der Zeitpunkt steht in DistributionAt.
type Lebendigkeitsbescheinigung struct {
	PublicKey string `json:"public_key"`
	Signature string `json:"signature"`
	// DIE BINDUNG DES SCHLUESSELS, IN DER BESCHEINIGUNG SELBST (06.10.2026).
	//
	// Bis hierhin pruefte jeder Knoten den Schluessel gegen SEIN
	// Coordinator-Register (coordinator_keys) -- und das ist knotenlokal:
	// zwei Knoten mit verschiedenem Register haetten denselben Block
	// verschieden beurteilt, sobald die Staffel gilt. Jetzt traegt die
	// Bescheinigung, was eine Eintragung ausmacht: den Menschen, dem der
	// Schluessel gehoert, seine Freigabe (coordinatorFreigabeNachricht,
	// EIP-191) und den Besitznachweis des Schluessels
	// (coordinatorBesitzNachricht, Ed25519), beide mit Chain-ID. Jeder Knoten
	// prueft sie selbst, dazu, dass der Mensch registriert ist -- dieselbe
	// Bedingung wie bei einer Eintragung, nur ohne lokale Liste.
	Mensch        string `json:"mensch,omitempty"`
	MenschSig     string `json:"mensch_sig,omitempty"`
	SchluesselSig string `json:"schluessel_sig,omitempty"`
}

// erneuerungsTransaktion: die liveness_renewal mit der Bescheinigung --
// vorher trug sie nur Wallet und Zeitpunkt, und kein Nachspielender konnte
// pruefen, ob es die zweite Lebendigkeitspruefung gab. Jede Unterschrift in
// ihrer einen Schreibweise; bescheinigungPruefen nimmt keine andere.
func erneuerungsTransaktion(wallet string, issuedAt int64, publicHex, signatureHex string, bindung CoordinatorBindung) Transaction {
	return Transaction{Type: "liveness_renewal", Wallet: wallet, DistributionAt: issuedAt,
		Bescheinigung: &Lebendigkeitsbescheinigung{
			PublicKey:     strings.ToLower(strings.TrimSpace(publicHex)),
			Signature:     ed25519SigNormal(signatureHex),
			Mensch:        strings.ToLower(strings.TrimSpace(bindung.Mensch)),
			MenschSig:     kanonischeSignaturVersuch(bindung.MenschSig),
			SchluesselSig: ed25519SigNormal(bindung.SchluesselSig),
		}}
}

// CoordinatorMenschStand: was bescheinigungPruefen ueber den Menschen hinter
// einem Coordinator-Schluessel aus dem Kettenzustand braucht.
type CoordinatorMenschStand func(mensch string) (istMensch, staffelOffen bool)

// coordinatorMenschStand: dasselbe fuer die Annahme, ohne gehaltene Sperre. War
// das Konto nicht zu lesen, kommt errKontoNichtLesbar: unbekannt ist nicht
// "kein Mensch".
func (cs *ChainState) coordinatorMenschStand(mensch string) (istMensch, staffelOffen bool, err error) {
	err = cs.readAccountGemeldet(mensch, func(acc *AccountState) {
		istMensch, staffelOffen = acc.IsHuman, acc.GrantStagedRest > 0
	})
	if err != nil {
		return false, false, fmt.Errorf("%w: %w", errKontoNichtLesbar, err)
	}
	return istMensch, staffelOffen, nil
}

// bescheinigungAnnehmen prueft eine Bescheinigung bei der Annahme, ohne
// gehaltene Sperre: dieselben Regeln wie beim Nachspielen
// (bescheinigungPruefenFuer), Mensch und Zulassung aus dem heutigen Stand. War
// das Konto des Menschen nicht zu lesen, ist sie abgelehnt, mit
// errKontoNichtLesbar.
func (cs *ChainState) bescheinigungAnnehmen(nachricht func(wallet string, issuedAt int64) string, wallet string, issuedAt int64, b *Lebendigkeitsbescheinigung) error {
	var unlesbar error
	stand := func(mensch string) (bool, bool) {
		istMensch, staffelOffen, err := cs.coordinatorMenschStand(mensch)
		unlesbar = err
		return istMensch, staffelOffen
	}
	err := bescheinigungPruefenFuer(nachricht, wallet, issuedAt, b, stand, cs.coordinatorZugelassen)
	if unlesbar != nil {
		return unlesbar
	}
	return err
}

// bescheinigungPruefen: ist die Bescheinigung fuer wallet zu issuedAt
// gueltig? Jeder Knoten rechnet sie selbst nach, ohne Coordinator-Register:
//   - Bindung: Freigabe des Menschen (EIP-191, kanonische Schreibweise) und
//     Besitznachweis des Schluessels (Ed25519, streng -- kein Schluessel
//     kleiner Ordnung, ed25519_streng.go);
//   - der Mensch ist registriert und hat KEINE offene Staffel (stand, aus
//     dem Kettenzustand), und er ist nicht selbst der Erneuerte;
//   - die Ed25519-Unterschrift ueber Domaene|Wallet|Zeitpunkt.
//
// WER COORDINATOR SEIN KANN (Sicherheitspruefung #300, HIGH-1). Ein Konto
// mit offener Staffel ist ausgeschlossen: sonst bescheinigte eine frisch
// registrierte Kunstfigur der naechsten die zweite Pruefung, und die Staffel
// koste eine Farm nichts. Das allein reichte nicht gegen eine Farm, die ein
// altes oder fertig gestaffeltes Konto besitzt -- darum zusaetzlich die
// Zulassung im Konsens: nur, wer zur Zeit der Bescheinigung einen
// Validator-Schluessel im Kettenregister haelt (coordinator_zulassung.go).
func bescheinigungPruefen(wallet string, issuedAt int64, b *Lebendigkeitsbescheinigung, stand CoordinatorMenschStand, zugelassen CoordinatorZulassung) error {
	return bescheinigungPruefenFuer(erneuerungsNachricht, wallet, issuedAt, b, stand, zugelassen)
}

// bescheinigungPruefenFuer: dieselben Regeln mit dem Satz einer anderen Art
// (lebensnachweis.go: lebensnachweisNachricht). Jede Art hat ihre eigene
// Domaene -- eine Erneuerungs-Bescheinigung besteht hier nicht als
// Lebensnachweis und umgekehrt.
func bescheinigungPruefenFuer(nachricht func(wallet string, issuedAt int64) string, wallet string, issuedAt int64, b *Lebendigkeitsbescheinigung, stand CoordinatorMenschStand, zugelassen CoordinatorZulassung) error {
	if b == nil {
		return fmt.Errorf("keine Bescheinigung")
	}
	pub := b.PublicKey
	if len(pub) != 64 || !kleinHex(pub) {
		return fmt.Errorf("Schluessel ist kein Ed25519-Schluessel (64 Hex, klein)")
	}
	mensch := b.Mensch
	if !kanonischeAdresse(mensch) {
		return fmt.Errorf("Bindung fehlt: kein Mensch zum Schluessel")
	}
	if mensch == strings.ToLower(strings.TrimSpace(wallet)) {
		return fmt.Errorf("ein Coordinator bescheinigt sich nicht selbst")
	}
	if !verifyCoordinatorPossession(pub, b.SchluesselSig, mensch) {
		return fmt.Errorf("Besitznachweis des Schluessels fehlt oder ist falsch")
	}
	if !kanonischeSignatur(b.MenschSig) {
		return fmt.Errorf("Freigabe des Menschen nicht in kanonischer Schreibweise")
	}
	if err := pruefePersonalSignGemerkt(coordinatorFreigabeNachricht(pub), b.MenschSig, mensch); err != nil {
		return fmt.Errorf("Freigabe des Menschen: %v", err)
	}
	msg := nachricht(wallet, issuedAt)
	if !ed25519PruefenStreng(pub, b.Signature, []byte(msg)) {
		return fmt.Errorf("Bescheinigung passt nicht zu Wallet und Zeitpunkt (oder ist keine Ed25519-Unterschrift in kanonischer Schreibweise)")
	}
	// Der Kettenzustand erst nach jeder Unterschrift (Sicherheitsdurchgang
	// #312, LOW-1): stand laedt das Konto, unter Umstaenden aus der
	// Datenbank -- eine Muell-Unterschrift soll keinen Zugriff kosten.
	istMensch, staffelOffen := stand(mensch)
	if !istMensch {
		return fmt.Errorf("%s ist kein registrierter Mensch", kurzAdresse(mensch))
	}
	if staffelOffen {
		return fmt.Errorf("%s hat selbst eine offene Staffel -- bescheinigt keine Erneuerung", kurzAdresse(mensch))
	}
	// Zulassung im Konsens (coordinator_zulassung.go): nur, wer zur Zeit der
	// Bescheinigung einen Validator-Schluessel im Kettenregister haelt. Vor
	// registerLeserAb ist niemand zugelassen. ZULETZT, nach jeder
	// Unterschrift (Sicherheitsdurchgang #310, M1): die Zulassung liest die
	// Datenbank, und eine Anfrage mit Muell-Unterschrift soll keine Abfrage
	// kosten.
	if !registerLeserAktiv(issuedAt) {
		return fmt.Errorf("Coordinatoren sind vor registerLeserAb nicht im Konsens zugelassen")
	}
	ok, err := zugelassen(mensch, issuedAt)
	if err != nil {
		// Jeder Lesefehler der Zulassung ist einer der Infrastruktur, nie des
		// Aufrufers: errZulassungNichtLesbar -- der API-Rand antwortet 500
		// ohne Text (annahmeFehlerIntern), auch fuer Treiberfehler, die
		// isInternalError nicht kennt (TLS beim Verbindungsaufbau, mit
		// Hostnamen).
		return fmt.Errorf("%w: %w", errZulassungNichtLesbar, err)
	}
	if !ok {
		return fmt.Errorf("%s haelt zur Zeit der Bescheinigung keinen Validator-Schluessel -- nicht als Coordinator zugelassen", kurzAdresse(mensch))
	}
	return nil
}

// errZulassungNichtLesbar: die Zulassung war nicht lesbar (bescheinigungPruefen).
var errZulassungNichtLesbar = errors.New("Zulassung nicht lesbar")

// annahmeFehlerIntern: gehoert der Fehler der Annahme einer Erneuerung ins
// Log statt in die Antwort? Datenbank- und Treiberfehler tragen Tabellen-
// und Hostnamen (Sicherheitsdurchgang #312/#314).
func annahmeFehlerIntern(err error) bool {
	return errors.Is(err, errZulassungNichtLesbar) || isInternalError(err)
}

// StaffelStandVon liest den Staffelstand eines Kontos (auch eines kalten).
func (cs *ChainState) StaffelStandVon(address string) map[string]interface{} {
	var st map[string]interface{}
	cs.readAccount(strings.TrimSpace(address), func(acc *AccountState) {
		st = StaffelStand(acc)
	})
	return st
}
