package keeper

import (
	"fmt"
	"math"
	"sync/atomic"
	"time"
)

// DIE BLOCKZEIT, ZU DER JEDER ANDERE KNOTEN DEN BLOCK ANNIMMT (05.10.2026).
//
// Auftraege mit Nachweis (auftrag_nachweis.go: Tausch, Liquiditaet, Faucet,
// Vormund, Lebenszeichen, Unternehmen, Vorbehalt, Validator-Bindung) tragen
// den Zeitpunkt ihrer Unterschrift, und jeder Nachspielende prueft ihn gegen
// die BLOCKZEIT: hoechstens eine Stunde alt, hoechstens fuenf Minuten voraus.
// Ein Verstoss macht den ganzen Block ungueltig. Aehnlich haengen Erneuerung,
// V8-Registrierung, Umlauf und Rundenmarke an der Blockzeit.
//
// Der Erzeuger stempelte bisher jeden Block mit seiner Uhr. Der Ausgang
// ueberlebt aber einen Neustart (pending_txs): ein Absturz in der Nacht, ein
// Neustart am Morgen, und der erste Block traegt einen Tausch von vor sieben
// Stunden mit der Zeit von jetzt. Jeder andere Knoten weist ihn ab -- und mit
// ihm jeden Block, der auf ihm aufbaut. Mit einem einzigen Erzeuger steht die
// Kette.
//
// WEGLASSEN IST KEINE LOESUNG (Sicherheitspruefung #297): der Erzeuger hat
// den Auftrag bei der Annahme schon angewendet. Laesst er ihn weg, weicht
// sein Zustand dauerhaft ab -- und ein spaeterer Auftrag, der darauf aufbaut
// (ein Tausch mit dem tUSD aus dem weggelassenen Faucet), haelt die Kette
// trotzdem an.
//
// Stattdessen waehlt der Erzeuger die Blockzeit: jetzt, wenn alle Auftraege
// des Blocks dazu passen (der Normalfall); sonst die SPAETESTE Zeit zwischen
// der Zeit der Eltern und jetzt, zu der alle passen. Der erste Block nach
// einem Absturz traegt damit die Zeit, zu der seine Auftraege angenommen
// wurden -- genau den Block, der vor dem Absturz entstanden waere. Nichts wird
// weggelassen, jeder Knoten wendet an, was der Erzeuger angewendet hat. Die
// Nachspielenden lassen eine Blockzeit bis 120 s vor den Eltern zu und
// begrenzen sie nach hinten nicht (zeitstempel_pruefung.go); der Erzeuger
// geht nie vor seine Eltern.
//
// Passen nicht alle zu einer Zeit, traegt der Block den laengsten Anfang, der
// passt, und der Rest folgt im naechsten (blockZeitPraefix). Passt schon die
// erste Transaktion zu keiner Zeit, entsteht kein Block (fail-closed): lieber steht
// die Erzeugung laut, als dass ein Block entsteht, den jeder abweist, oder
// ein Zustand, den nur dieser Knoten hat. Damit das nicht eintritt, haelt
// annahme_pause.go die Annahme an, solange die Erzeugung steht oder der
// Ausgang von vor dem Start noch nicht verblockt ist: die Auftraege eines
// Blocks liegen dann zeitlich nah beieinander, und ihre Fenster ueberlappen.

// blockZeitZurueck: Bloecke, deren Zeit vor jetzt lag, weil ihre Auftraege
// es verlangten. blockZeitKonflikte: Versuche ohne gemeinsame Zeit.
var (
	blockZeitZurueck     atomic.Int64
	blockZeitGeteilt     atomic.Int64
	blockZeitKonflikte   atomic.Int64
	blockZeitLetzterGrnd atomic.Value // string
	blockZeitLetzteMeld  atomic.Int64
)

// BlockZeitStand: fuer /api/health/combined.
func BlockZeitStand() map[string]interface{} {
	grund, _ := blockZeitLetzterGrnd.Load().(string)
	return map[string]interface{}{
		"bedeutung": "Blockzeit nach den Auftraegen (block_tauglich.go). zurueckdatiert: Bloecke, die die Zeit ihrer Annahme " +
			"tragen statt der Uhr (nach einem Neustart normal). geteilt: Bloecke, die nur den Anfang des Ausgangs trugen, weil der Rest erst " +
			"zu einer spaeteren Zeit passt. konflikte > 0: der ERSTE Auftrag im Ausgang passt zu keiner Blockzeit seit den Eltern -- " +
			"dieser Knoten erzeugt dann keinen Block und nimmt nach 30 s nichts mehr an. " +
			"Abhilfe durch einen Menschen: den Knoten vom Seed neu aufsetzen (Resync) und seinen Ausgang verwerfen.",
		"zurueckdatiert":   blockZeitZurueck.Load(),
		"geteilt":          blockZeitGeteilt.Load(),
		"konflikte":        blockZeitKonflikte.Load(),
		"letzter_konflikt": grund,
	}
}

// zeitFenster: die Blockzeiten [von, bis], zu denen eine Transaktion die
// zeitabhaengigen Regeln der Nachspielenden besteht. Leer, wenn von > bis.
type zeitFenster struct{ von, bis int64 }

func offenesFenster() zeitFenster { return zeitFenster{math.MinInt64, math.MaxInt64} }

func (f *zeitFenster) eng(von, bis int64) {
	if von > f.von {
		f.von = von
	}
	if bis < f.bis {
		f.bis = bis
	}
}

func sattAdd(a, b int64) int64 {
	if b > 0 && a > math.MaxInt64-b {
		return math.MaxInt64
	}
	if b < 0 && a < math.MinInt64-b {
		return math.MinInt64
	}
	return a + b
}

// auftragsFenster: das Zeitfenster einer Transaktion -- mit den Regeln, die
// zur Zeit jetzt gelten. Eine Regel, die erst spaeter gilt, kann den Bereich
// vor jetzt nicht betreffen; eine, die vor jetzt noch nicht galt, wird hier
// streng angesetzt (blockZeitFuer prueft die gewaehlte Zeit danach genau).
func auftragsFenster(tx *Transaction, jetzt int64) zeitFenster {
	f := offenesFenster()
	// PQ-Ueberweisung (pq_ueberweisung.go): erst in Bloecke ab dem Stichtag
	// -- sonst stuende sie um den Stichtag in Bloecken, die jeder Knoten
	// abweist (Sicherheitspruefung von #488).
	if tx.PQ != nil {
		f.eng(pqUeberweisungAb(), math.MaxInt64)
	}
	// ML-DSA-Unterschrift eines Umzugs-Auftrags (umzug_pq.go): nur an Antrag,
	// Widerruf und Code, erst in Bloecke ab dem Stichtag.
	if tx.Umzug != nil && tx.Umzug.PQ != nil {
		if !umzugPQErlaubt(tx) {
			return zeitFenster{1, 0}
		}
		f.eng(umzugPQAb(), math.MaxInt64)
	}
	// Quanten-Angaben (quanten_geld.go): erst in Bloecke ab dem Stichtag.
	if tx.Quanten != nil || tx.Type == quantenFreischaltungTxArt {
		f.eng(quantenGeldAb(), math.MaxInt64)
	}
	if tx.Type == quantenFreischaltungTxArt {
		f.eng(sattAdd(tx.DistributionAt, -nachweisHoechstensVoraus), sattAdd(tx.DistributionAt, nachweisHoechstensAlt))
	}
	// Offline-Bargeld (offline_einbindung.go): Angaben nur an den Offline-
	// Arten, erst ab dem Stichtag; Pfand und Kuendigung im Fenster ihrer
	// unterschriebenen Zeit, der Abschluss hoechstens 60 s vor seiner
	// Rundenzeit.
	if tx.Offline != nil || istOfflineTxArt(tx.Type) {
		if tx.Offline == nil || !istOfflineTxArt(tx.Type) {
			return zeitFenster{1, 0}
		}
		f.eng(offlineAb(), math.MaxInt64)
		z := tx.DistributionAt
		switch tx.Type {
		case offlinePfandTxArt, offlineKuendigungTxArt:
			f.eng(sattAdd(z, -offlineHoechstensVoraus), sattAdd(z, offlineHoechstensAlt))
		case offlineAbschlussTxArt:
			f.eng(sattAdd(z, -60), math.MaxInt64)
		}
	}
	// Variante W (quanten_w_kette.go): Angaben nur an den W-Arten, erst ab
	// dem Stichtag; Praegen und Anfrage im Fenster ihrer unterschriebenen Zeit.
	if tx.QuantenW != nil || istQuantenWTxArt(tx.Type) {
		if tx.QuantenW == nil || !istQuantenWTxArt(tx.Type) {
			return zeitFenster{1, 0}
		}
		f.eng(quantenWAb(), math.MaxInt64)
		// Jeder Knoten rechnet mit BuchAt (quantenWBuchZeit): nur in Bloecke,
		// zu denen es passt.
		f.eng(sattAdd(tx.BuchAt, -60), sattAdd(tx.BuchAt, quantenWBuchSpielFuer(tx.Type)))
		// Buchzeit vor dem Stichtag der Pfaender: Block vor dem Stichtag
		// (quanten_s_pfaender_grenze.go).
		quantenSPfaenderFenster(tx, &f)
		if tx.Type == quantenWPraegenTxArt || tx.Type == quantenWAnfrageTxArt {
			f.eng(sattAdd(tx.DistributionAt, -quantenWVoraus), sattAdd(tx.DistributionAt, quantenWAlt))
		}
	}
	// PQ-Schluessel eines Pruefer-Dienstes (pruefer_dienst_pq.go): nur an
	// seiner Art, erst ab dem Stichtag, issued_at im Nachweisfenster.
	if tx.DienstPQ != nil || tx.Type == prueferDienstPQTxArt {
		if tx.DienstPQ == nil || tx.Type != prueferDienstPQTxArt {
			return zeitFenster{1, 0}
		}
		f.eng(prueferDienstPQAb(), math.MaxInt64)
		f.eng(sattAdd(tx.DistributionAt, -nachweisHoechstensVoraus), sattAdd(tx.DistributionAt, nachweisHoechstensAlt))
	}
	switch {
	case tx.Type == "validator_bindung":
		// validator_register.go: immer geprueft (nicht an die Signaturpflicht
		// gebunden), und erst ab dem Stichtag.
		f.eng(validatorRegisterAb(), math.MaxInt64)
		if tx.Nachweis == nil {
			return zeitFenster{1, 0}
		}
		z := tx.Nachweis.Zeit
		f.eng(sattAdd(z, -nachweisHoechstensVoraus), sattAdd(z, nachweisHoechstensAlt))
	case braucheNachweis(tx.Type) && signierteUeberweisungenPflicht(jetzt):
		if tx.Nachweis == nil {
			// Ohne Nachweis nur vor der Pflicht (Rest aus der Zeit davor).
			f.eng(math.MinInt64, signierteUeberweisungenAb()-1)
		} else if nachweisMitZeit(tx) {
			z := tx.Nachweis.Zeit
			f.eng(sattAdd(z, -nachweisHoechstensVoraus), sattAdd(z, nachweisHoechstensAlt))
		}
	}
	// chain_id_wechsel.go: eine Ueberweisung mit 1926 nur in Bloecke vor dem
	// Stichtag, mit der neuen ID nur ab ihm. Liegt beim Stichtag noch eine
	// 1926-Ueberweisung im Ausgang (angenommen vor der Pause), traegt der
	// Block die spaeteste Zeit davor -- wie nach einem Absturz.
	if g, ok := chainIDFenster(tx); ok {
		f.eng(g.von, g.bis)
	}
	// wirtschaft.go (buchZeitBeimNachspielen): der Nachspielende nimmt BuchAt
	// nur, wenn es hoechstens 60 s nach und hoechstens 7 Tage vor dem Block
	// liegt -- sonst still die Blockzeit, und Gebuehren und Liegegeld-Uhren
	// wichen ab (Sicherheitspruefung #297, zweiter Durchgang).
	if tx.BuchAt > 0 && wirtschaftAktiv(tx.BuchAt) {
		f.eng(sattAdd(tx.BuchAt, -60), sattAdd(tx.BuchAt, 7*86400))
	}
	switch tx.Type {
	case checkpointTxArt:
		f.eng(checkpointTxAb(), math.MaxInt64)
	case "slash_equivocation":
		// strafe_abrechnung.go: ab registerLeserAb nur frische Beweise (vor dem
		// Stichtag gilt keine Grenze, und eine Zeit danach waehlt der Erzeuger
		// dann nicht).
		if registerLeserAktiv(jetzt) {
			f.eng(sattAdd(tx.DetectedAt, -nachweisHoechstensVoraus), sattAdd(tx.DetectedAt, strafBeweisFrisch))
		}
	case "slash_abrechnung":
		// strafe_abrechnung.go: erst ab der Faelligkeit.
		f.eng(strafeFaelligAb(tx.DetectedAt), math.MaxInt64)
	case "liveness_renewal":
		// nachrechnen_erneuerung.go (erneuerung_zeit): nur im strengen Modus.
		if stagedGrantAktiv(jetzt) && nachrechnenStreng(jetzt) {
			if tx.DistributionAt <= 0 {
				return zeitFenster{1, 0}
			}
			f.eng(sattAdd(tx.DistributionAt, -erneuerungHoechstensVoraus), sattAdd(tx.DistributionAt, erneuerungHoechstensAlt))
		}
	case "grant_release":
		// grant_staffel.go (freigabe_rundenzeit): die Rundenzeit liegt
		// hoechstens 60 s nach dem Block.
		if tx.DistributionAt > 0 {
			f.eng(sattAdd(tx.DistributionAt, -60), math.MaxInt64)
		}
	case staffelEinspruchTxArt:
		// staffel_einspruch.go: erst ab der Staffel; issued_at hoechstens
		// 5 min nach und hoechstens 7 Tage vor dem Block (einspruch_zeit).
		f.eng(stagedGrantAb(), math.MaxInt64)
		if tx.DistributionAt <= 0 {
			return zeitFenster{1, 0}
		}
		f.eng(sattAdd(tx.DistributionAt, -nachweisHoechstensVoraus), sattAdd(tx.DistributionAt, erneuerungHoechstensAlt))
	case umzugCodeTxArt, umzugAnkuendigenTxArt:
		// umzug.go: erst ab dem Stichtag; unterschrieben hoechstens 5 min
		// nach und hoechstens einen Tag vor dem Block (umzug_zeit).
		f.eng(umzugAb(), math.MaxInt64)
		if tx.DistributionAt <= 0 {
			return zeitFenster{1, 0}
		}
		f.eng(sattAdd(tx.DistributionAt, -umzugHoechstensVoraus), sattAdd(tx.DistributionAt, umzugHoechstensAlt))
		// Ein Code-Auftrag von vor dem Stichtag der Code-Regeln nur in einen
		// Block davor (umzug_zeit in umzugCodeUrteilLocked).
		if tx.Type == umzugCodeTxArt && !umzugCodeRegeln(tx.DistributionAt) {
			f.eng(math.MinInt64, umzugCodeRegelnAb()-1)
		}
		// Ein Antrag MIT Code von vor dem Stichtag "nur der letzte Code" nur
		// in einen Block davor (umzug_zeit in umzugAnkuendigenUrteilLocked).
		if tx.Type == umzugAnkuendigenTxArt && tx.Umzug != nil && tx.Umzug.Code != "" && !umzugNurLetzterCode(tx.DistributionAt) {
			f.eng(math.MinInt64, umzugNurLetzterCodeAb()-1)
		}
	case umzugWiderrufTxArt:
		f.eng(umzugAb(), math.MaxInt64)
	case frageStellenTxArt, frageUnterstuetzenTxArt, stimmeTxArt:
		// mitbestimmung.go: erst ab dem Stichtag; unterschrieben hoechstens
		// 5 min nach und eine Stunde vor dem Block (mitbestimmung_zeit).
		f.eng(mitbestimmungAb(), math.MaxInt64)
		if tx.Frage == nil || tx.Frage.Zeit <= 0 {
			return zeitFenster{1, 0}
		}
		f.eng(sattAdd(tx.Frage.Zeit, -mitbestimmungVoraus), sattAdd(tx.Frage.Zeit, mitbestimmungAlt))
	case pqZusageTxArt:
		// pq_zusage.go: wie das Urteil (pq_zeit).
		g := pqZusageFenster(*tx)
		f.eng(g.von, g.bis)
	case umzugVollzugTxArt:
		// Die Rundenzeit liegt hoechstens 60 s nach dem Block (umzug_frist).
		f.eng(umzugAb(), math.MaxInt64)
		if tx.DistributionAt > 0 {
			f.eng(sattAdd(tx.DistributionAt, -60), math.MaxInt64)
		}
	case satzTxArt:
		// satz_plan.go: erst ab dem Gleichgewicht; issued_at wie beim
		// Einspruch (satz_zeit); gilt_ab 30 bis 90 Tage nach dem Block
		// (satz_vorlauf).
		f.eng(gleichgewichtAb(), math.MaxInt64)
		if tx.DistributionAt <= 0 || tx.Satz == nil {
			return zeitFenster{1, 0}
		}
		f.eng(sattAdd(tx.DistributionAt, -nachweisHoechstensVoraus), sattAdd(tx.DistributionAt, erneuerungHoechstensAlt))
		f.eng(sattAdd(tx.Satz.GiltAb, -satzVorlaufMax), sattAdd(tx.Satz.GiltAb, -satzVorlaufMin))
	case verifierTxArt:
		// verifier_register.go: erst ab dem Stichtag; issued_at hoechstens
		// 5 min nach und hoechstens nachweisHoechstensAlt vor dem Block
		// (verifier_zeit) -- enger als beim Satz, weil die Wirkung daran
		// haengt (Reihenfolge, Kopf der Datei).
		f.eng(verifierRegisterAb(), math.MaxInt64)
		if tx.DistributionAt <= 0 || tx.Verifier == nil {
			return zeitFenster{1, 0}
		}
		f.eng(sattAdd(tx.DistributionAt, -nachweisHoechstensVoraus), sattAdd(tx.DistributionAt, nachweisHoechstensAlt))
	case "proof_of_life":
		// lebensnachweis.go: angewandt nur ab lebensnachweisAktiv und mit
		// issued_at hoechstens 5 min nach dem Block; im strengen Modus
		// ausserdem hoechstens 7 Tage alt (lebensnachweis_zeit).
		f.eng(max(lebensnachweisAb(), registerLeserAb()), math.MaxInt64)
		if tx.DistributionAt > 0 {
			f.eng(sattAdd(tx.DistributionAt, -nachweisHoechstensVoraus), math.MaxInt64)
			if nachrechnenStreng(jetzt) {
				f.eng(math.MinInt64, sattAdd(tx.DistributionAt, erneuerungHoechstensAlt))
			}
		}
	case "ubi_distribution":
		// nachrechnen_ubi.go (ubi_rundenzeit): im strengen Modus hoechstens
		// 10 min neben dem Block, wie der Abschluss.
		if tx.DistributionAt > 0 && nachrechnenStreng(jetzt) {
			f.eng(sattAdd(tx.DistributionAt, -600), sattAdd(tx.DistributionAt, 600))
		}
	case "register_human":
		// pruefeRegistrierungV8: die Annahmezeit liegt hoechstens 5 min nach
		// dem Block.
		if vertragV8() && tx.RegAt > 0 {
			f.eng(sattAdd(tx.RegAt, -v8NachspielKarenz), math.MaxInt64)
		}
		// bio_bescheinigung_konsens.go: ohne Bescheinigung nur vor dem
		// Stichtag (Sicherheitspruefung des Diffs, F2). Ohne diese Zeile
		// waehlte blockZeitPraefix "jetzt", auch wenn die Eltern noch vor dem
		// Stichtag liegen und eine fruehere Blockzeit die Registrierung
		// getragen haette.
		// bio_bescheinigung_register.go: Bindungen von Pruefer-Schluesseln erst
		// ab dem Stichtag und hoechstens registerBindungFenster nach der
		// Bescheinigung.
		if b := tx.BioBescheinigung; b != nil && len(b.Bindungen) > 0 {
			f.eng(bescheinigungRegisterAb(), sattAdd(b.Zeit, registerBindungFenster))
		}
		if ab := bescheinigungAb(); ab > 0 && tx.BioBescheinigung == nil {
			f.eng(math.MinInt64, ab-1)
		}
	case "umlauf", "distribution_round_marker":
		// wirtschaft.go/umlauf_lp.go: die Rundenzeit liegt hoechstens 60 s
		// nach dem Block.
		if jetzt >= rundenZeitStrengAbUnix || (tx.Type == "umlauf" && tx.DistributionAt >= umlaufMitLPAbUnix) {
			f.eng(sattAdd(tx.DistributionAt, -60), math.MaxInt64)
		}
		// nachrechnen.go (rundenmarke): im strengen Modus hoechstens 10 min
		// neben dem Block.
		if tx.Type == "distribution_round_marker" && nachrechnenStreng(jetzt) {
			f.eng(sattAdd(tx.DistributionAt, -600), sattAdd(tx.DistributionAt, 600))
		}
	case "ubi_distribution_finalize":
		// nachrechnen.go (ubi_abschluss_zeit): wie die Rundenmarke.
		if nachrechnenStreng(jetzt) {
			f.eng(sattAdd(tx.DistributionAt, -600), sattAdd(tx.DistributionAt, 600))
		}
	}
	return f
}

// blockTauglich: besteht die Transaktion in einem Block mit dieser Blockzeit
// die zeitabhaengigen Regeln jedes Nachspielenden? Genau, mit den Regeln, die
// zu blockZeit gelten.
func blockTauglich(tx *Transaction, blockZeit int64) error {
	if tx.DienstPQ != nil || tx.Type == prueferDienstPQTxArt {
		if tx.DienstPQ == nil || tx.Type != prueferDienstPQTxArt {
			return fmt.Errorf("dienst_pq nur an %s", prueferDienstPQTxArt)
		}
		if !prueferDienstPQAktiv(blockZeit) {
			return fmt.Errorf("%s vor dem Stichtag (Block %d)", prueferDienstPQTxArt, blockZeit)
		}
		if z := tx.DistributionAt; z <= 0 || z > sattAdd(blockZeit, nachweisHoechstensVoraus) || z < blockZeit-nachweisHoechstensAlt {
			return fmt.Errorf("PQ-Schluessel freigegeben %d, Block %d", z, blockZeit)
		}
	}
	if tx.PQ != nil && !pqUeberweisungAktiv(blockZeit) {
		return fmt.Errorf("PQ-Ueberweisung vor dem Stichtag (Block %d)", blockZeit)
	}
	if tx.Umzug != nil && tx.Umzug.PQ != nil {
		if !umzugPQErlaubt(tx) {
			return fmt.Errorf("PQ-Unterschrift an %s", tx.Type)
		}
		if !umzugPQAktiv(blockZeit) {
			return fmt.Errorf("%s mit PQ-Unterschrift vor dem Stichtag (Block %d)", tx.Type, blockZeit)
		}
	}
	if err := quantenFeldErlaubt(tx, blockZeit); err != nil {
		return err
	}
	if err := offlineFeldErlaubt(tx, blockZeit); err != nil {
		return err
	}
	if istOfflineTxArt(tx.Type) && !offlineZeitGueltig(tx, blockZeit) {
		return fmt.Errorf("%s: Zeit %d passt nicht zu Block %d", tx.Type, tx.DistributionAt, blockZeit)
	}
	if err := quantenWFeldErlaubt(tx, blockZeit); err != nil {
		return err
	}
	if istQuantenWTxArt(tx.Type) {
		zeit, ok := quantenWBuchZeit(tx.Type, tx.BuchAt, blockZeit)
		if !ok {
			return fmt.Errorf("%s: gebucht um %d passt nicht zu Block %d", tx.Type, tx.BuchAt, blockZeit)
		}
		if !quantenWZeitGueltig(tx, zeit) {
			return fmt.Errorf("%s: Zeit %d passt nicht zu %d", tx.Type, tx.DistributionAt, zeit)
		}
	}
	if tx.Type == quantenFreischaltungTxArt {
		if !quantenGeldAktiv(blockZeit) {
			return fmt.Errorf("quanten_freischaltung vor dem Stichtag (Block %d)", blockZeit)
		}
		if z := tx.DistributionAt; z <= 0 || z < blockZeit-nachweisHoechstensAlt || z > sattAdd(blockZeit, nachweisHoechstensVoraus) {
			return fmt.Errorf("quanten_freischaltung beschlossen %d, Block %d", z, blockZeit)
		}
	}
	if tx.Type == "validator_bindung" {
		if !validatorRegisterAktiv(blockZeit) {
			return fmt.Errorf("validator_bindung vor dem Stichtag (Block %d)", blockZeit)
		}
		if tx.Nachweis == nil {
			return fmt.Errorf("validator_bindung ohne Nachweis")
		}
		if z := tx.Nachweis.Zeit; z < blockZeit-nachweisHoechstensAlt || z > blockZeit+nachweisHoechstensVoraus {
			return fmt.Errorf("validator_bindung unterschrieben um %d, Block %d", z, blockZeit)
		}
	} else if braucheNachweis(tx.Type) && signierteUeberweisungenPflicht(blockZeit) {
		if tx.Nachweis == nil {
			return fmt.Errorf("%s ohne Nachweis, Block %d", tx.Type, blockZeit)
		}
		if nachweisMitZeit(tx) {
			if z := tx.Nachweis.Zeit; z < blockZeit-nachweisHoechstensAlt || z > blockZeit+nachweisHoechstensVoraus {
				return fmt.Errorf("%s unterschrieben um %d, Block %d (Fenster -%ds/+%ds)", tx.Type, z, blockZeit, nachweisHoechstensAlt, nachweisHoechstensVoraus)
			}
		}
	}
	if err := chainIDTauglich(tx, blockZeit); err != nil {
		return err
	}
	if tx.BuchAt > 0 && wirtschaftAktiv(tx.BuchAt) && buchZeitBeimNachspielen(tx.BuchAt, blockZeit) != tx.BuchAt {
		return fmt.Errorf("%s gebucht um %d, Block %d (Nachspielende naehmen die Blockzeit)", tx.Type, tx.BuchAt, blockZeit)
	}
	switch tx.Type {
	case checkpointTxArt:
		// checkpoint_tx.go: erst ab dem Stichtag. Zu alt ist kein Grund zum
		// Abweisen (uebersprungen) -- sonst stuende die Erzeugung.
		if !checkpointTxAktiv(blockZeit) {
			return fmt.Errorf("checkpoint_zertifikat vor dem Stichtag (Block %d)", blockZeit)
		}
		if tx.Checkpoint == nil {
			return fmt.Errorf("checkpoint_zertifikat ohne Zertifikat")
		}
	case "slash_equivocation":
		if err := beweisFrischPruefen(tx.DetectedAt, blockZeit); err != nil {
			return err
		}
	case "slash_abrechnung":
		if ab := strafeFaelligAb(tx.DetectedAt); blockZeit < ab {
			return fmt.Errorf("slash_abrechnung faellig ab %d, Block %d", ab, blockZeit)
		}
	case "liveness_renewal":
		if stagedGrantAktiv(blockZeit) && nachrechnenStreng(blockZeit) {
			if z := tx.DistributionAt; z <= 0 || blockZeit-z > erneuerungHoechstensAlt || z-blockZeit > erneuerungHoechstensVoraus {
				return fmt.Errorf("Erneuerung bescheinigt %d, Block %d", z, blockZeit)
			}
		}
	case "grant_release":
		if tx.DistributionAt > blockZeit+60 {
			return fmt.Errorf("Freigabe zur Runde %d, Block %d", tx.DistributionAt, blockZeit)
		}
	case satzTxArt:
		if !gleichgewichtAktiv(blockZeit) {
			return fmt.Errorf("satz_ankuendigung vor dem Gleichgewicht (Block %d)", blockZeit)
		}
		if z := tx.DistributionAt; z <= 0 || z > sattAdd(blockZeit, nachweisHoechstensVoraus) || blockZeit-z > erneuerungHoechstensAlt {
			return fmt.Errorf("Satz bescheinigt %d, Block %d", z, blockZeit)
		}
		if tx.Satz == nil || tx.Satz.GiltAb < sattAdd(blockZeit, satzVorlaufMin) || tx.Satz.GiltAb > sattAdd(blockZeit, satzVorlaufMax) {
			return fmt.Errorf("Satz ohne gueltigen Vorlauf, Block %d", blockZeit)
		}
	case verifierTxArt:
		if !verifierRegisterAktiv(blockZeit) {
			return fmt.Errorf("verifier_zulassung vor dem Stichtag (Block %d)", blockZeit)
		}
		if z := tx.DistributionAt; z <= 0 || z > sattAdd(blockZeit, nachweisHoechstensVoraus) || z < blockZeit-nachweisHoechstensAlt {
			return fmt.Errorf("Pruefer-Aenderung bescheinigt %d, Block %d", z, blockZeit)
		}
	case umzugCodeTxArt, umzugAnkuendigenTxArt:
		if !umzugAktiv(blockZeit) {
			return fmt.Errorf("%s vor dem Stichtag (Block %d)", tx.Type, blockZeit)
		}
		if z := tx.DistributionAt; z <= 0 || z > sattAdd(blockZeit, umzugHoechstensVoraus) || blockZeit-z > umzugHoechstensAlt {
			return fmt.Errorf("%s unterschrieben %d, Block %d", tx.Type, z, blockZeit)
		}
		if tx.Type == umzugCodeTxArt && !umzugCodeRegeln(tx.DistributionAt) && umzugCodeRegeln(blockZeit) {
			return fmt.Errorf("umzug_code unterschrieben %d vor dem Stichtag der Code-Regeln, Block %d danach", tx.DistributionAt, blockZeit)
		}
		if tx.Type == umzugAnkuendigenTxArt && tx.Umzug != nil && tx.Umzug.Code != "" && !umzugNurLetzterCode(tx.DistributionAt) && umzugNurLetzterCode(blockZeit) {
			return fmt.Errorf("umzug_ankuendigen mit Code bescheinigt %d vor dem Stichtag \"nur der letzte Code\", Block %d danach", tx.DistributionAt, blockZeit)
		}
	case frageStellenTxArt, frageUnterstuetzenTxArt, stimmeTxArt:
		if !mitbestimmungAktiv(blockZeit) {
			return fmt.Errorf("%s vor dem Stichtag (Block %d)", tx.Type, blockZeit)
		}
		if tx.Frage == nil || tx.Frage.Zeit <= 0 || tx.Frage.Zeit > sattAdd(blockZeit, mitbestimmungVoraus) || blockZeit-tx.Frage.Zeit > mitbestimmungAlt {
			return fmt.Errorf("%s ausserhalb des Zeitfensters (Block %d)", tx.Type, blockZeit)
		}
	case pqZusageTxArt:
		if !pqZusageAktiv(blockZeit) {
			return fmt.Errorf("pq_zusage vor dem Stichtag (Block %d)", blockZeit)
		}
		if z := tx.DistributionAt; z <= 0 || !pqZusageAktiv(z) || z > sattAdd(blockZeit, umzugHoechstensVoraus) || blockZeit-z > umzugHoechstensAlt {
			return fmt.Errorf("pq_zusage unterschrieben %d, Block %d", z, blockZeit)
		}
	case umzugWiderrufTxArt, umzugVollzugTxArt:
		if !umzugAktiv(blockZeit) {
			return fmt.Errorf("%s vor dem Stichtag (Block %d)", tx.Type, blockZeit)
		}
	case staffelEinspruchTxArt:
		if !stagedGrantAktiv(blockZeit) {
			return fmt.Errorf("staffel_einspruch vor der Staffel (Block %d)", blockZeit)
		}
		if z := tx.DistributionAt; z <= 0 || z > sattAdd(blockZeit, nachweisHoechstensVoraus) || blockZeit-z > erneuerungHoechstensAlt {
			return fmt.Errorf("Einspruch bescheinigt %d, Block %d", z, blockZeit)
		}
	case "proof_of_life":
		// Angenommen wird nur, wenn lebensnachweisAktiv(jetzt): ein Block
		// davor oder mit issued_at mehr als 5 min nach ihm hiesse, dass jeder
		// Nachspielende nicht anwendet, was der Erzeuger angewandt hat.
		if !lebensnachweisAktiv(blockZeit) {
			return fmt.Errorf("proof_of_life vor dem Stichtag oder vor registerLeserAb (Block %d)", blockZeit)
		}
		if z := tx.DistributionAt; z > 0 && z > sattAdd(blockZeit, nachweisHoechstensVoraus) {
			return fmt.Errorf("Lebensnachweis bescheinigt %d, Block %d", z, blockZeit)
		}
		if z := tx.DistributionAt; z > 0 && nachrechnenStreng(blockZeit) && blockZeit-z > erneuerungHoechstensAlt {
			return fmt.Errorf("Lebensnachweis bescheinigt %d, Block %d (strenger Modus)", z, blockZeit)
		}
	case "ubi_distribution":
		if d := tx.DistributionAt - blockZeit; tx.DistributionAt > 0 && nachrechnenStreng(blockZeit) && (d > 600 || d < -600) {
			return fmt.Errorf("Grundeinkommen zur Runde %d, Block %d (strenger Modus)", tx.DistributionAt, blockZeit)
		}
	case "register_human":
		if vertragV8() && tx.RegAt > blockZeit+v8NachspielKarenz {
			return fmt.Errorf("Registrierung angenommen um %d, Block %d", tx.RegAt, blockZeit)
		}
		// Ab dem Stichtag weist jeder Knoten eine Registrierung ohne
		// Bescheinigung ab (bio_bescheinigung_konsens.go). Die Annahme
		// verlangt sie schon einen Tag vorher; dies faengt nur, was davor
		// angenommen und nie verblockt wurde.
		if bescheinigungAktiv(blockZeit) && tx.BioBescheinigung == nil {
			return fmt.Errorf("Registrierung ohne Bescheinigung, Block %d", blockZeit)
		}
	case "umlauf":
		if rundenZeitNachBlock(tx.DistributionAt, blockZeit) || umlaufLPZeitVorgezogen(tx.DistributionAt, blockZeit) {
			return fmt.Errorf("Umlauf zur Runde %d, Block %d", tx.DistributionAt, blockZeit)
		}
	case "distribution_round_marker":
		if rundenZeitNachBlock(tx.DistributionAt, blockZeit) {
			return fmt.Errorf("Rundenmarke %d, Block %d", tx.DistributionAt, blockZeit)
		}
		if d := tx.DistributionAt - blockZeit; nachrechnenStreng(blockZeit) && (d > 600 || d < -600) {
			return fmt.Errorf("Rundenmarke %d, Block %d (strenger Modus)", tx.DistributionAt, blockZeit)
		}
	case "ubi_distribution_finalize":
		if d := tx.DistributionAt - blockZeit; nachrechnenStreng(blockZeit) && (d > 600 || d < -600) {
			return fmt.Errorf("UBI-Abschluss %d, Block %d (strenger Modus)", tx.DistributionAt, blockZeit)
		}
	}
	return nil
}

// blockZeitFuer: die Blockzeit fuer einen Block mit diesen Transaktionen.
// jetzt, wenn alle dazu passen; sonst die spaeteste Zeit in [elternZeit,
// jetzt], zu der alle passen. Fehler: es gibt keine -- dann entsteht kein
// Block.
func blockZeitFuer(txs []Transaction, jetzt, elternZeit int64) (int64, error) {
	alleJetzt := true
	for i := range txs {
		if blockTauglich(&txs[i], jetzt) != nil {
			alleJetzt = false
			break
		}
	}
	if alleJetzt {
		return jetzt, nil
	}
	f := offenesFenster()
	f.eng(elternZeit, jetzt)
	engster := -1
	for i := range txs {
		g := auftragsFenster(&txs[i], jetzt)
		vorher := f
		f.eng(g.von, g.bis)
		if f.von > f.bis {
			engster = i
			f = vorher
			break
		}
	}
	if engster >= 0 {
		tx := &txs[engster]
		return 0, fmt.Errorf("%s von %s passt zu keiner gemeinsamen Blockzeit zwischen %d und %d (Eltern %d, jetzt %d): %v",
			tx.Type, kurzAdresse(tx.Wallet), f.von, f.bis, elternZeit, jetzt, blockTauglich(tx, jetzt))
	}
	t := f.bis
	// Genau pruefen, mit den Regeln, die zu t gelten.
	for i := range txs {
		if err := blockTauglich(&txs[i], t); err != nil {
			return 0, fmt.Errorf("Blockzeit %d (Eltern %d, jetzt %d) besteht nicht: %v", t, elternZeit, jetzt, err)
		}
	}
	return t, nil
}

// blockZeitPraefix: wie blockZeitFuer, aber ein Block muss nicht alles
// tragen. Passen nicht alle Transaktionen zu einer gemeinsamen Zeit, nimmt
// der Block den laengsten Anfang (in Annahmereihenfolge), der zu einer passt,
// mit der spaetesten solchen Zeit; der Rest kommt in den naechsten Block mit
// einer spaeteren. Die Reihenfolge bleibt, weggelassen wird nichts
// (Sicherheitspruefung #297, zweiter Durchgang: alles oder nichts stand
// dauerhaft still, sobald ein alter Auftrag neben einer frischen Rundenmarke
// lag). Fehler nur, wenn schon die erste Transaktion zu keiner Zeit zwischen
// den Eltern und jetzt passt -- dann entsteht kein Block.
func blockZeitPraefix(txs []Transaction, jetzt, elternZeit int64) (int, int64, error) {
	// Hoechstens ein checkpoint_zertifikat je Block (checkpoint_tx.go): ab
	// dem zweiten in den naechsten Block -- sonst wiese jeder andere Knoten
	// den Block ab.
	if n := checkpointTxGrenze(txs); n < len(txs) {
		txs = txs[:n]
	}
	// Hoechstens pqUeberweisungenJeBlock PQ-Ueberweisungen (pq_ueberweisung.go).
	if n := pqUeberweisungGrenze(txs); n < len(txs) {
		txs = txs[:n]
	}
	if t, err := blockZeitFuer(txs, jetzt, elternZeit); err == nil {
		return len(txs), t, nil
	}
	f := offenesFenster()
	f.eng(elternZeit, jetzt)
	k := 0
	for k < len(txs) {
		g := auftragsFenster(&txs[k], jetzt)
		vorher := f
		f.eng(g.von, g.bis)
		if f.von > f.bis {
			f = vorher
			break
		}
		k++
	}
	if k == 0 {
		g := auftragsFenster(&txs[0], jetzt)
		return 0, 0, fmt.Errorf("%s von %s passt nur in Bloecke zwischen %d und %d, moeglich ist [%d (Eltern), %d (jetzt)]",
			txs[0].Type, kurzAdresse(txs[0].Wallet), g.von, g.bis, elternZeit, jetzt)
	}
	t := f.bis
	for i := 0; i < k; i++ {
		if err := blockTauglich(&txs[i], t); err != nil {
			return 0, 0, fmt.Errorf("Blockzeit %d fuer die ersten %d (Eltern %d, jetzt %d) besteht nicht: %v", t, k, elternZeit, jetzt, err)
		}
	}
	return k, t, nil
}

// blockZeitKonfliktMelden: zaehlt und meldet (hoechstens einmal je Minute).
func blockZeitKonfliktMelden(err error) {
	blockZeitKonflikte.Add(1)
	blockZeitLetzterGrnd.Store(err.Error())
	jetzt := time.Now().Unix()
	if l := blockZeitLetzteMeld.Load(); jetzt-l >= 60 && blockZeitLetzteMeld.CompareAndSwap(l, jetzt) {
		fmt.Printf("[BLOCK] ✗ Kein Block: %v. Ein Block mit diesen Auftraegen wuerde von jedem anderen Knoten abgewiesen, "+
			"Weglassen liesse diesen Knoten abweichen. Die Annahme haelt nach 30 s an (annahme_pause.go). Abhilfe: Resync vom Seed, Ausgang verwerfen.\n", err)
	}
}
