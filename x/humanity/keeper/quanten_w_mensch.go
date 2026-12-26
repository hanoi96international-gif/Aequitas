package keeper

import (
	"context"
	"fmt"
	"strings"
)

// QK1b: GRENZE JE MENSCH (forschung/quantengeld/UMSTELLUNG.md, 3.3 Punkt 4;
// OFFEN Nr. 65)
//
// Das Register hat eine feste Zahl von Plaetzen (quanten_w_grenzen.go). Ohne
// Grenze belegt ein einzelner Mensch alle und sperrt damit jede weitere
// Ausgabe. Ab dem Stichtag der Wurzel je Eintrag (quanten_w_wurzel.go) merkt
// sich jede neue Note und jeder neue Token den Menschen hinter dem Ausgeber,
// auch nach dem Ende. Je Mensch gibt es hoechstens quantenWJeMenschHoechstens
// Eintraege, W und S zusammen: die lebenden und die beendeten im Fenster
// (quantenWToteBehalten). Zaehlten nur die lebenden, fuellte ein Mensch mit
// Ausgeben und Einloesen die beendeten. Von den grossen (W-Noten, Token ueber
// eine Leitung) hat er hoechstens quantenWGrosseJeMensch.
//
// DER MENSCH ist das Konto des Ausgebers, wenn es zu einem registrierten
// Menschen gehoert, sonst der Betreiber, an den es im Validator-Register
// gebunden ist. Gemerkt wird sein Nullifier: Er bleibt nach einem Umzug auf eine
// neue Wallet derselbe. Hat er keinen, gilt sein Konto (ohne Nullifier gibt es
// keinen Umzug). Ein Ausgeber ohne Menschen gibt ab dem Stichtag nichts mehr
// aus.
//
// Eintraege von vor dem Stichtag kennen keinen Menschen und zaehlen fuer
// niemanden; sie enden mit ihrer Einloesung.
//
// BESTELLEN UND VORMERKEN nehmen ein Pfand und weisen darum schon dort ab, wenn
// kein Platz ist oder zu viele beendete Eintraege im Fenster sind. Offene
// Bestellungen und Vormerkungen zaehlen nicht zu den Eintraegen des Menschen; im
// Register halten sie ihren Platz frei (platzFrei). Ein Mensch haelt so fuer kurze
// Zeit etwas mehr Plaetze, als er Eintraege haben darf: je Wallet eine Bestellung,
// bis ihre Frist endet. Belegt er seinen letzten Eintrag anders oder zieht er vor der Ausgabe
// auf eine neue Wallet um (hinter der alten steht dann kein Mensch mehr),
// scheitert die Ausgabe, und die Frist der Bestellung oder Vormerkung laeuft wie
// sonst ab, mit ihren Folgen fuer das Pfand. Ausloesen kann beides nur er selbst.

const (
	quantenWJeMenschHoechstens = 32
	// Nicht weniger als im Dienst der Validatoren (quantenWJePraegerHoechstens).
	quantenWGrosseJeMensch = 4
)

// neuesFormat: Gilt fuer eine Transaktion mit der Buchzeit zeit schon das
// Format ab dem Stichtag? Einmal umgestellt, bleibt es dabei.
func (r *quantenWRegister) neuesFormat(zeit int64) bool {
	return r.JeEintrag || quantenWJeEintragAktiv(zeit)
}

// zahlVon: Eintraege des Menschen, lebend und beendet, und davon die Noten und
// grossen Token, die einen Platz belegen.
func (r *quantenWRegister) zahlVon(mensch string) (alle, gross int) {
	for _, a := range r.Noten.auszuege(quantenWNotenAuszug) {
		alle += a.namen[mensch]
		gross += a.namen[mensch]
	}
	for _, a := range r.Token.auszuege(quantenWTokenAuszug) {
		alle += a.namen[mensch]
		gross += a.grosse[mensch]
	}
	for _, a := range r.Tote.auszuege(quantenWToteAuszug) {
		alle += a.namen[mensch]
	}
	for _, a := range r.Nachweis.auszuege(quantenSNachweisAuszug) {
		gross += a.grosse[mensch]
	}
	return alle, gross
}

// quantenWIstMenschLocked: Ist das Konto jetzt ein Mensch? Anders als bei
// quantenSPraepIstMenschLocked ist ein nicht lesbares Konto ein Fehler, kein
// Nein. Caller haelt cs.mu.
func (cs *ChainState) quantenWIstMenschLocked(ctx context.Context, konto string) (bool, error) {
	if err := cs.kontenLadenLocked(ctx, konto); err != nil {
		return false, fmt.Errorf("quanten_w: %w", err)
	}
	return cs.quantenSPraepIstMenschLocked(ctx, konto), nil
}

// quantenWMenschZu: unter welchem Namen ein Mensch mit diesem Konto zaehlt, sein
// Nullifier n, ohne einen sein Konto. false = nicht eindeutig.
func quantenWMenschZu(konto, n string, mehrere bool) (string, bool) {
	switch {
	case mehrere || (n != "" && !umzugNullifierKanonisch(n)):
		return "", false
	case n == "":
		return konto, true
	}
	return n, true
}

// quantenWMenschLocked: der Mensch hinter dem Ausgeber wallet, wenn das
// Register und er fuer K noch einen Platz haben und die beendeten Eintraege im
// Fenster die Ausgabe nicht aufhalten. "" ohne Befund: vor dem
// Stichtag. Fehler = Zustand nicht lesbar. Caller haelt cs.mu.
//
// Gezaehlt wird, was nach dem Aufraeumen bleibt. Aufgeraeumt wird sonst erst
// mit der naechsten Ausgabe: Waeren alle Eintraege von einem Menschen und nur
// abgelaufene dabei, kaeme sie nie.
func (cs *ChainState) quantenWMenschLocked(ctx context.Context, wallet, K string, platz quantenWPlatz, reg *quantenWRegister, zeit int64) (string, quantenWBescheid, error) {
	if !reg.neuesFormat(zeit) {
		return "", quantenWBescheid{}, nil
	}
	reg = reg.kopie()
	quantenWToteAufraeumen(reg, zeit)
	if u := reg.fensterFrei(K, zeit); u.regel != "" {
		return "", u, nil
	}
	if u := reg.platzFrei(platz, K, zeit); u.regel != "" {
		return "", u, nil
	}
	konto := wallet
	ist, err := cs.quantenWIstMenschLocked(ctx, konto)
	if err == nil && !ist {
		var b string
		if b, err = quantenWBetreiberVon(cs, ctx, wallet); err != nil {
			return "", quantenWBescheid{}, fmt.Errorf("quanten_w: Validator-Register nicht lesbar: %w", err)
		}
		if konto = strings.ToLower(b); konto != "" {
			ist, err = cs.quantenWIstMenschLocked(ctx, konto)
		}
	}
	if err != nil {
		return "", quantenWBescheid{}, err
	}
	if !ist {
		return "", quantenWBefund("quanten_w_mensch", "hinter dem Ausgeber %s steht kein registrierter Mensch", kurzAdresse(wallet)), nil
	}
	n, mehrere, err := cs.quantenSNullifierVonLocked(ctx, konto)
	if err != nil {
		return "", quantenWBescheid{}, fmt.Errorf("quanten_w: Nullifier nicht lesbar: %w", err)
	}
	mensch, ok := quantenWMenschZu(konto, n, mehrere)
	if !ok {
		return "", quantenWBefund("quanten_w_mensch", "%s: Nullifier nicht eindeutig", kurzAdresse(konto)), nil
	}
	alle, gross := reg.zahlVon(mensch)
	if alle >= quantenWJeMenschHoechstens {
		return "", quantenWBefund("quanten_w_je_mensch", "schon %d Noten und Token dieses Menschen im Umlauf oder vor kurzem beendet, hoechstens %d", alle, quantenWJeMenschHoechstens), nil
	}
	if platz != quantenWPlatzKlein && gross >= quantenWGrosseJeMensch {
		return "", quantenWBefund("quanten_w_je_mensch", "schon %d Noten und Token ueber eine Leitung dieses Menschen, hoechstens %d", gross, quantenWGrosseJeMensch), nil
	}
	return mensch, quantenWBescheid{}, nil
}

// menschenGueltig: die gemerkten Menschen eines gelesenen Registers
// (fail-closed: was so nie entstehen konnte, wird abgewiesen).
func (r *quantenWRegister) menschenGueltig() error {
	alle, gross := map[string]int{}, map[string]int{}
	pruefe := func(k, m string, zaehlt, istGross bool) error {
		if m == "" {
			return nil
		}
		if zaehlt {
			alle[m]++
		}
		if istGross {
			gross[m]++
		}
		if !r.JeEintrag || !(kanonischeAdresse(m) || umzugNullifierKanonisch(m)) || alle[m] > quantenWJeMenschHoechstens || gross[m] > quantenWGrosseJeMensch {
			return fmt.Errorf("quanten_w: %s: Mensch des Ausgebers", kurzHash(k))
		}
		return nil
	}
	for k, e := range r.Noten.alle() {
		if err := pruefe(k, e.Mensch, true, true); err != nil {
			return err
		}
	}
	for k, e := range r.Token.alle() {
		if err := pruefe(k, e.Mensch, true, quantenSGross(e.token.N, e.token.Pulse)); err != nil {
			return err
		}
	}
	for k, t := range r.Tote.alle() {
		if err := pruefe(k, t.Mensch, true, false); err != nil {
			return err
		}
	}
	for k, n := range r.Nachweis.alle() {
		if err := pruefe(k, n.Token.Mensch, false, quantenSGross(n.Token.N, n.Token.Pulse)); err != nil {
			return err
		}
	}
	return nil
}
