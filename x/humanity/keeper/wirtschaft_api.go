package keeper

// HTTP-Schnittstelle fuer Unternehmen (wirtschaft.go).
//
//   GET  /api/wirtschaft/regeln        alle Zahlen, damit Website und App sie nicht abschreiben
//   GET  /api/wirtschaft/konto?adresse= Kontoart, Freibetraege, Liegegeld-Vorschau
//   GET  /api/unternehmen              oeffentliches Register mit Monatssummen
//   POST /api/unternehmen/eroeffnen    signiert von Unternehmensadresse UND Mensch
//   POST /api/unternehmen/mitinhaber   signiert vom neuen Menschen UND einem Verantwortlichen
//   POST /api/unternehmen/schliessen   signiert von einem Verantwortlichen, Konto leer
//
// Die Nachrichten sind menschenlesbar (personal_sign in der Wallet) und tragen
// eine Zeit; angenommen wird nur innerhalb von 5 Minuten. Ein zweites
// Einreichen derselben Nachricht scheitert am Zustand (schon eingetragen).

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"
)

func unternehmenEroeffnenNachricht(u, m, name, kategorie string, zeit int64) string {
	return fmt.Sprintf("Aequitas: Unternehmenskonto eroeffnen\nUnternehmen: %s\nVerantwortlich: %s\nName: %s\nKategorie: %s\nZeit: %d", u, m, name, kategorie, zeit)
}

func unternehmenMitinhaberNachricht(u, m string, zeit int64) string {
	return fmt.Sprintf("Aequitas: Mitinhaber aufnehmen\nUnternehmen: %s\nNeu verantwortlich: %s\nZeit: %d", u, m, zeit)
}

func unternehmenSchliessenNachricht(u string, zeit int64) string {
	return fmt.Sprintf("Aequitas: Unternehmenskonto schliessen\nUnternehmen: %s\nZeit: %d", u, zeit)
}

func zeitFrisch(zeit int64) bool {
	d := time.Now().Unix() - zeit
	return d <= 300 && d >= -60
}

func (a *APIServer) handleWirtschaftRegeln(w http.ResponseWriter, r *http.Request) {
	writeJSONCORS(w)
	// Kurs aus dem internen Pool -- nur zur Einordnung, er steuert keine
	// Regel (Konzept Abschnitt 9). tUSD ist Testgeld aus dem Faucet, der Pool winzig:
	// kein Euro-Wert, und das steht dabei.
	kurs := map[string]interface{}{
		"hinweis": "tUSD ist Testgeld; der Kurs ist kein Euro- oder Dollarwert und steuert keine Regel",
	}
	if a.state != nil {
		if rAEQ, rTUSD := a.state.GetPoolReserves(); rAEQ > 0 && rTUSD > 0 {
			kurs["aeq_in_tusd"] = rTUSD / rAEQ
			kurs["fairer_anteil_in_tusd"] = registrationGrant * rTUSD / rAEQ
			kurs["pool_reserve_aeq"] = rAEQ
		}
	}
	// geltend: welche Zahlen JETZT gelten. Seit dem Gleichgewicht
	// (wirtschaft3.go, 07.11.2026) die unter "gleichgewicht"; "mensch",
	// "unternehmen", "frei" und "ueberweisung_prozent" beschreiben dann die
	// Regeln davor (sie gelten nur noch beim Nachspielen alter Bloecke). Ohne
	// dieses Feld las sich die Antwort, als gaelten die alten Freibetraege
	// noch -- die Felder bleiben, damit keine Anzeige bricht.
	geltend, geltendHinweis := "bisher", "Es gelten die Zahlen unter mensch, unternehmen, frei und ueberweisung_prozent; gleichgewicht ist noch nicht aktiv."
	if gleichgewichtAktiv(time.Now().Unix()) {
		geltend, geltendHinweis = "gleichgewicht", "Es gelten die Zahlen unter gleichgewicht: jedes Guthaben gibt umlauf_prozent_monat ab, kein Freibetrag, keine Ueberweisungsgebuehr, alles als Grundeinkommen an alle Menschen. mensch, unternehmen, frei und ueberweisung_prozent beschreiben die Regeln vor gleichgewicht.aktiv_ab und gelten nur fuer aeltere Bloecke. Vermoegensgrenze, freie_adresse_grenze und ausstiegsabgabe_prozent gelten weiter."
	}
	json.NewEncoder(w).Encode(map[string]interface{}{
		"geltend":         geltend,
		"geltend_hinweis": geltendHinweis,
		"kurs":            kurs,
		// Was ein Mensch, der die ganzen 30 Tage dabei war, an Grundeinkommen
		// bekommen hat (kundschaft.go). null = noch nicht berechnet.
		"grundeinkommen_30_tage": grundeinkommenStand(a.state),
		"aktiv":                  wirtschaftAktiv(time.Now().Unix()),
		"aktiv_ab":               wirtschaftAktivAbUnix,
		// Alle Betraege unten sind Vielfache davon (siehe wirtschaft.go).
		"fairer_anteil": registrationGrant,
		"in_fairen_anteilen": map[string]interface{}{
			"mensch_gebuehrenfreie_ausgaben_monat": menschFreiAusgabenMonat / registrationGrant,
			"mensch_tausch_frei_monat":             menschTauschFreiMonat / registrationGrant,
			"mensch_spar_freibetrag":               menschSparFreibetrag / registrationGrant,
			"mensch_vermoegensgrenze":              float64(wealthCapMultiplier),
			"unternehmen_sockel":                   unternehmenSockel / registrationGrant,
			"freie_adresse_grenze":                 freiGrenze / registrationGrant,
		},
		"mensch": map[string]interface{}{
			"gebuehrenfreie_ausgaben_monat": menschFreiAusgabenMonat,
			"tausch_frei_monat":             menschTauschFreiMonat,
			"spar_freibetrag":               menschSparFreibetrag,
			"umlauf_prozent_monat":          menschUmlaufMonat * 100,
			"vermoegensgrenze":              registrationGrant * wealthCapMultiplier,
		},
		"unternehmen": map[string]interface{}{
			"sockel": unternehmenSockel,
			// Freibetrag nach Umsatz (Konzept Abschnitt 4.2)
			"frei_bis_monatsumsaetze":          umsatzFreiFaktor,
			"liegegeld_prozent_monat":          liegeRate1Monat * 100,
			"liegegeld2_ab_monatsumsaetzen":    umsatzStufe2Faktor,
			"liegegeld2_prozent_monat":         liegeRate2Monat * 100,
			"umsatz_fenster_tage":              umsatzFensterTage,
			"umsatz_jahr_tage":                 umsatzJahrTage,
			"gruendung_tage":                   gruendungTage,
			"gruendung_einmal_je_mensch_tage":  gruendungAbstandTage,
			"eigene_einlage_abgabefrei":        true,
			"mensch_zaehlt_hoechstens_quartal": menschZaehltJeUntQuartal,
			"liegegeld_pruefung":               liegegeldPruefungStand(),
			"nachrechnen":                      nachrechnenStand(),
			"zwischen_unternehmen_zaehlt":      "ueberschuss",
			"max_je_mensch":                    maxUnternehmenJeMensch,
			"max_verantwortliche":              maxVerantwortlicheJeUnt,
			"kategorien":                       sortierteKategorien(),
		},
		"frei": map[string]interface{}{
			"grenze":               freiGrenze,
			"umlauf_prozent_monat": freiUmlaufMonat * 100,
		},
		"ausstiegsabgabe_prozent": float64(ausstiegsAbgabeBps) / 100,
		"ueberweisung_prozent":    float64(ueberweisungsGebuehrBps) / 100,
		"abgaben_gehen_an":        "grundeinkommen",
		// Das Gleichgewicht (wirtschaft3.go), aktiv seit gleichgewichtAktivAbUnix.
		// Ist es aktiv, gelten seine Zahlen statt "mensch", "unternehmen",
		// "frei" und "ueberweisung_prozent" oben (siehe "geltend").
		"gleichgewicht": a.state.gleichgewichtStand(time.Now().Unix()),
	})
}

func sortierteKategorien() []string {
	var k []string
	for x := range unternehmenKategorien {
		k = append(k, x)
	}
	sort.Strings(k)
	return k
}

func (a *APIServer) handleWirtschaftKonto(w http.ResponseWriter, r *http.Request) {
	writeJSONCORS(w)
	addr, ok := normAdresse(r.URL.Query().Get("adresse"))
	if !ok {
		jsonError(w, "adresse must be a 0x address", http.StatusBadRequest)
		return
	}
	cs := a.state
	jetzt := time.Now().Unix()
	// Steht das abgefragte Konto nicht im Speicher, liest kontoVorLesen seine
	// Zeile vor der Sperre, ohne cs.mu und mit Frist; eingesetzt wird es
	// nicht. Unter cs.mu.RLock gilt das Konto in cs.accounts, sonst diese
	// Zeile (ansichtsKontoLocked); ohne Zeile bleibt alles 0. Ist die Zeile
	// nicht zu lesen, gibt es 503 statt Stand 0 und Art "frei".
	vorab, err := cs.kontoVorLesen(r.Context(), addr)
	var stand, abgabeStand, lpWert float64
	istMensch := false
	if err == nil {
		func() {
			cs.mu.RLock()
			defer cs.mu.RUnlock()
			var acc *AccountState
			if acc, err = cs.ansichtsKontoLocked(addr, vorab); err == nil && acc != nil {
				stand = acc.Balance.Float()
				istMensch = acc.IsHuman
				abgabeStand = cs.umlaufStandLocked(acc, jetzt)
				lpWert = cs.lpValueLockedAEQ(acc)
			}
		}()
	}
	if err != nil {
		jsonError(w, "account data temporarily unavailable, please retry", http.StatusServiceUnavailable)
		return
	}
	art := cs.kontoartVon(addr, istMensch)
	antwort := map[string]interface{}{
		"adresse": addr, "art": art.String(), "guthaben": stand,
		// Wert der LP-Anteile in AEQ; ab umlaufMitLPAbUnix zaehlt er zur
		// Grundlage der Umlaufabgabe (abgabe_grundlage).
		"lp_wert": round6(lpWert), "abgabe_grundlage": round6(abgabeStand),
		"aktiv": wirtschaftAktiv(jetzt),
		// Gilt das Gleichgewicht (wirtschaft3.go)? Dann kostet keine
		// Ueberweisung etwas, und gebuehrenfrei_rest_monat spielt keine Rolle.
		// Die App schaltet daran um, nicht an einer eigenen Uhr; fehlt das
		// Feld (alter Knoten), rechnet sie mit der bisherigen Gebuehr.
		"gleichgewicht": gleichgewichtAktiv(jetzt),
	}
	wi := cs.wirt()
	wi.mu.Lock()
	k := wi.kontoAnsichtLocked(addr, jetzt)
	switch art {
	case artMensch:
		antwort["gebuehrenfrei_rest_monat"] = round6(math.Max(0, menschFreiAusgabenMonat-k.Ausgegeben))
		antwort["tausch_frei_rest_monat"] = round6(math.Max(0, menschTauschFreiMonat-k.Getauscht))
		antwort["eigene_einlage_abgabefrei"] = round6(k.Eingezahlt)
		antwort["lohn_monat"] = round6(k.Lohn)
		antwort["unternehmen"] = wi.unternehmenVon(addr)
	case artUnternehmen:
		e := wi.unternehmen[addr]
		if e != nil {
			antwort["name"] = e.Name
			antwort["kategorie"] = e.Kategorie
			antwort["verantwortliche"] = len(e.Verantwortliche)
		}
		umsatz := wi.umsatzAnsichtLocked(addr, jetzt)
		antwort["umsatz"] = map[string]interface{}{
			"monatsumsatz":                    round6(umsatz),
			"monatsumsatz_90_tage":            round6(wi.monatsUmsatzLocked(k, wi.mittelTageLocked(e, jetzt, umsatzFensterTage), jetzt)),
			"monatsumsatz_jahr":               round6(wi.monatsUmsatzLocked(k, wi.mittelTageLocked(e, jetzt, umsatzJahrTage), jetzt)),
			"in_gruendung":                    wi.inGruendungLocked(e, jetzt),
			"knoten_daten_tage":               wi.knotenTageLocked(jetzt),
			"frei_bis":                        round6(math.Max(unternehmenSockel, umsatzFreiFaktor*umsatz)),
			"hohe_stufe_ab":                   round6(math.Max(unternehmenSockel, umsatzStufe2Faktor*umsatz)),
			"mindestens_gemittelt_ueber_tage": umsatzMindestTage,
		}
		antwort["eigene_einlage_abgabefrei"] = round6(k.Eingezahlt)
		antwort["monat"] = map[string]float64{"einnahmen": round6(k.Einnahmen), "lohn_gezahlt": round6(k.LohnGezahlt), "entnahmen": round6(k.Entnahmen)}
	case artFrei:
		antwort["grenze"] = freiGrenze
	}
	wi.mu.Unlock()
	if art != artSystem {
		// Die Abgabe eines Unternehmens haengt nur vor dem Gleichgewicht und
		// bei einem Stand ueber 0 am Stand seiner Gruenderin
		// (umlaufBetragRohMit). Nur dann ruft die Ansicht kontostandVorLesen:
		// Steht das Konto der Gruenderin nicht im Speicher, liest es ihren
		// Stand vor der Sperre, ohne cs.mu und mit Frist; eingesetzt wird es
		// nicht. Unter cs.mu.RLock stehen der Satz des Gleichgewichts
		// (cs.satzPlan) und die Konten (gruenderStandAnsichtLocked). Ist ein
		// Stand nicht zu lesen, gibt es keinen Betrag statt eines falschen.
		var gruenderin kontostandVorab
		var lesefehler error
		if art == artUnternehmen && abgabeStand > 0 && !gleichgewichtAktiv(jetzt) {
			if g := cs.gruenderVon(addr); g != "" {
				gruenderin, lesefehler = cs.kontostandVorLesen(r.Context(), g)
			}
		}
		var abgabe float64
		if lesefehler == nil {
			func() {
				cs.mu.RLock()
				defer cs.mu.RUnlock()
				abgabe = cs.umlaufBetragMit(addr, art, abgabeStand, jetzt, sekundenJeMonat, func(u string) float64 {
					g, err := cs.gruenderStandAnsichtLocked(u, gruenderin)
					if err != nil {
						lesefehler = err
					}
					return g
				})
			}()
		}
		if lesefehler != nil {
			jsonError(w, "account data temporarily unavailable, please retry", http.StatusServiceUnavailable)
			return
		}
		antwort["abgabe_pro_monat_bei_diesem_stand"] = abgabe
	}
	json.NewEncoder(w).Encode(antwort)
}

// unternehmenKaltHoechstens: so viele Guthaben von Unternehmen, deren Konto
// nicht im Speicher steht, liest eine Anfrage an die Liste. Gibt es mehr, sind
// es immer dieselben: die ersten nach Adresse. Die uebrigen haben null. Mehr
// kalte Unternehmen brauchen Seiten, keine hoehere Grenze.
const unternehmenKaltHoechstens = 5000

// handleUnternehmenListe: das oeffentliche Register. Guthaben kalter Konten
// liest es vorher in einer Abfrage. War eines nicht zu lesen (Fehler, Frist,
// ueber unternehmenKaltHoechstens), steht dort null statt 0: Das Register
// selbst bleibt abrufbar.
func (a *APIServer) handleUnternehmenListe(w http.ResponseWriter, r *http.Request) {
	writeJSONCORS(w)
	cs := a.state
	jetzt := time.Now().Unix()
	liste := cs.unternehmenFuerSnapshot()
	var adressen []string
	for _, e := range liste {
		if e.offen() {
			adressen = append(adressen, e.Adresse)
		}
	}
	vorab, err := cs.kontostaendeVorLesen(r.Context(), adressen, unternehmenKaltHoechstens)
	if err != nil {
		fmt.Printf("[API] unternehmen: Guthaben kalter Konten nicht lesbar: %v\n", err)
	}
	kundschaft, _, _ := cs.kundschaftUndGrundeinkommen()
	out := make([]map[string]interface{}, 0, len(liste))
	for _, e := range liste {
		if !e.offen() {
			continue
		}
		guthaben := func() interface{} {
			cs.mu.RLock()
			defer cs.mu.RUnlock()
			stand, err := cs.kontostandAnsichtLocked(e.Adresse, vorab[e.Adresse])
			if err != nil {
				return nil
			}
			return round6(stand.Float())
		}()
		wi := cs.wirt()
		wi.mu.Lock()
		k := wi.kontoAnsichtLocked(e.Adresse, jetzt)
		monat := map[string]float64{"einnahmen": round6(k.Einnahmen), "lohn_gezahlt": round6(k.LohnGezahlt), "entnahmen": round6(k.Entnahmen)}
		wi.mu.Unlock()
		out = append(out, map[string]interface{}{
			"adresse": e.Adresse, "name": e.Name, "kategorie": e.Kategorie,
			"verantwortliche": len(e.Verantwortliche), "eroeffnet_am": e.EroeffnetAm,
			"guthaben": guthaben, "monat": monat,
			// Verschiedene verifizierte Menschen, die in 90 Tagen hier bezahlt
			// haben (kundschaft.go). null = noch nicht berechnet.
			"kundschaft_90_tage": kundschaftWert(kundschaft, e.Adresse),
			// Selbst angegeben (unternehmen_verzeichnis.go); die Webseite
			// prueft jede App selbst ueber /.well-known/aequitas.txt.
			"verzeichnis": map[string]interface{}{
				"ort": e.Ort, "annahme": e.Annahme, "webseite": e.Webseite,
				"stand": e.VerzeichnisZeit, "selbst_angegeben": true,
			},
			"buergen_anzahl": e.BuergenAnzahl,
			// Weitergabe im Netz und Ausstieg, 90 Tage (kundschaft.go).
			// null = noch nicht berechnet.
			"weitergabe": weitergabeAnzeige(e.Adresse),
		})
	}
	json.NewEncoder(w).Encode(map[string]interface{}{
		"aktiv": wirtschaftAktiv(jetzt), "aktiv_ab": wirtschaftAktivAbUnix,
		"anzahl": len(out), "unternehmen": out,
	})
}

// unternehmenEinreichen: gemeinsamer Weg fuer die drei POSTs.
func (a *APIServer) unternehmenEinreichen(w http.ResponseWriter, konten []string, tx Transaction, anwenden func(ctx context.Context) error) {
	cs := a.state
	if err := cs.annahmeBeginnen(konten[0]); err != nil {
		jsonError(w, err.Error(), http.StatusServiceUnavailable)
		return
	}
	defer cs.annahmeEnde()
	if err := cs.runAtomicWithOutbox(konten, false, func(ctx context.Context) (Transaction, error) {
		if err := anwenden(ctx); err != nil {
			return Transaction{}, err
		}
		return tx, nil
	}); err != nil {
		jsonError(w, strings.ReplaceAll(err.Error(), ": "+ErrZustandLehntAb.Error(), ""), http.StatusConflict)
		return
	}
	json.NewEncoder(w).Encode(map[string]interface{}{"ok": true, "typ": tx.Type, "unternehmen": tx.Wallet})
}

func (a *APIServer) handleUnternehmenEroeffnen(w http.ResponseWriter, r *http.Request) {
	writeJSONCORS(w)
	if r.Method != http.MethodPost {
		jsonError(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Unternehmen    string `json:"unternehmen"`
		Mensch         string `json:"mensch"`
		Name           string `json:"name"`
		Kategorie      string `json:"kategorie"`
		Zeit           int64  `json:"zeit"`
		SigUnternehmen string `json:"sig_unternehmen"`
		SigMensch      string `json:"sig_mensch"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&req); err != nil {
		jsonError(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	now := time.Now().Unix()
	if !wirtschaftAktiv(now) {
		jsonError(w, "business accounts are not active yet", http.StatusConflict)
		return
	}
	u, ok1 := normAdresse(req.Unternehmen)
	m, ok2 := normAdresse(req.Mensch)
	if !ok1 || !ok2 {
		jsonError(w, "unternehmen and mensch must be 0x addresses", http.StatusBadRequest)
		return
	}
	if !zeitFrisch(req.Zeit) {
		jsonError(w, "zeit expired or in the future", http.StatusBadRequest)
		return
	}
	name := normName(req.Name)
	kat := strings.ToLower(strings.TrimSpace(req.Kategorie))
	msg := unternehmenEroeffnenNachricht(u, m, name, kat, req.Zeit)
	if err := verifyPersonalSign(msg, req.SigUnternehmen, u); err != nil {
		jsonError(w, "business signature invalid: "+err.Error(), http.StatusForbidden)
		return
	}
	if err := verifyPersonalSign(msg, req.SigMensch, m); err != nil {
		jsonError(w, "human signature invalid: "+err.Error(), http.StatusForbidden)
		return
	}
	tx := Transaction{Type: "unternehmen_eroeffnen", Wallet: u, To: m, Name: name, Kategorie: kat,
		Nachweis: nachweisFuerAnnahme(Auftragsnachweis{Sig: req.SigUnternehmen, Sig2: req.SigMensch, Zeit: req.Zeit})}
	a.unternehmenEinreichen(w, []string{u, m}, tx, func(ctx context.Context) error {
		return a.state.applyUnternehmenEroeffnenLocked(ctx, u, m, name, kat, now)
	})
}

func (a *APIServer) handleUnternehmenMitinhaber(w http.ResponseWriter, r *http.Request) {
	writeJSONCORS(w)
	if r.Method != http.MethodPost {
		jsonError(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Unternehmen       string `json:"unternehmen"`
		Mensch            string `json:"mensch"`
		Verantwortlich    string `json:"verantwortlich"`
		Zeit              int64  `json:"zeit"`
		SigMensch         string `json:"sig_mensch"`
		SigVerantwortlich string `json:"sig_verantwortlich"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&req); err != nil {
		jsonError(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	now := time.Now().Unix()
	u, ok1 := normAdresse(req.Unternehmen)
	m, ok2 := normAdresse(req.Mensch)
	v, ok3 := normAdresse(req.Verantwortlich)
	if !ok1 || !ok2 || !ok3 || !wirtschaftAktiv(now) {
		jsonError(w, "invalid addresses or not active yet", http.StatusBadRequest)
		return
	}
	if !zeitFrisch(req.Zeit) {
		jsonError(w, "zeit expired or in the future", http.StatusBadRequest)
		return
	}
	a.state.wirt().mu.Lock()
	e := a.state.wirt().offenesUnternehmenLocked(u)
	berechtigt := e != nil && e.istVerantwortlich(v)
	a.state.wirt().mu.Unlock()
	if !berechtigt {
		jsonError(w, "verantwortlich is not responsible for this business", http.StatusForbidden)
		return
	}
	msg := unternehmenMitinhaberNachricht(u, m, req.Zeit)
	if verifyPersonalSign(msg, req.SigMensch, m) != nil || verifyPersonalSign(msg, req.SigVerantwortlich, v) != nil {
		jsonError(w, "signatures invalid", http.StatusForbidden)
		return
	}
	tx := Transaction{Type: "unternehmen_mitinhaber", Wallet: u, To: m,
		Nachweis: nachweisFuerAnnahme(Auftragsnachweis{Sig: req.SigMensch, Sig2: req.SigVerantwortlich, Von2: v, Zeit: req.Zeit})}
	a.unternehmenEinreichen(w, []string{u, m}, tx, func(ctx context.Context) error {
		return a.state.applyUnternehmenMitinhaberLocked(ctx, u, m, now)
	})
}

func (a *APIServer) handleUnternehmenSchliessen(w http.ResponseWriter, r *http.Request) {
	writeJSONCORS(w)
	if r.Method != http.MethodPost {
		jsonError(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Unternehmen    string `json:"unternehmen"`
		Verantwortlich string `json:"verantwortlich"`
		Zeit           int64  `json:"zeit"`
		Sig            string `json:"sig"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&req); err != nil {
		jsonError(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	now := time.Now().Unix()
	u, ok1 := normAdresse(req.Unternehmen)
	v, ok2 := normAdresse(req.Verantwortlich)
	if !ok1 || !ok2 || !zeitFrisch(req.Zeit) {
		jsonError(w, "invalid addresses or zeit", http.StatusBadRequest)
		return
	}
	a.state.wirt().mu.Lock()
	e := a.state.wirt().offenesUnternehmenLocked(u)
	berechtigt := e != nil && e.istVerantwortlich(v)
	a.state.wirt().mu.Unlock()
	if !berechtigt {
		jsonError(w, "not responsible for this business", http.StatusForbidden)
		return
	}
	if err := verifyPersonalSign(unternehmenSchliessenNachricht(u, req.Zeit), req.Sig, v); err != nil {
		jsonError(w, "signature invalid: "+err.Error(), http.StatusForbidden)
		return
	}
	tx := Transaction{Type: "unternehmen_schliessen", Wallet: u, To: v,
		Nachweis: nachweisFuerAnnahme(Auftragsnachweis{Sig: req.Sig, Zeit: req.Zeit})}
	a.unternehmenEinreichen(w, []string{u}, tx, func(ctx context.Context) error {
		return a.state.applyUnternehmenSchliessenLocked(ctx, u, now)
	})
}

func weitergabeAnzeige(adresse string) interface{} {
	g, ok := weitergabeVon(adresse)
	if !ok {
		return nil
	}
	return g.quoten()
}

func kundschaftWert(je map[string]int, adresse string) interface{} {
	if je == nil {
		return nil
	}
	return je[adresse] // nicht in der Antwort: 0 Kundinnen und Kunden
}

func grundeinkommenStand(cs *ChainState) map[string]interface{} {
	_, ubi, ok := cs.kundschaftUndGrundeinkommen()
	if !ok {
		return map[string]interface{}{"je_mensch": nil, "in_fairen_anteilen": nil}
	}
	return map[string]interface{}{
		"je_mensch":          round6(ubi),
		"in_fairen_anteilen": round6(ubi / registrationGrant),
		"hinweis":            "Summe der letzten 30 Tage fuer einen Menschen, der die ganze Zeit registriert war; aus dem Kontoverlauf, kein Konsens",
	}
}
