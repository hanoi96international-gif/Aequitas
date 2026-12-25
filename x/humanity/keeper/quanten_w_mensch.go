package keeper

import (
	"context"
	"fmt"
	"strings"
)

// QK1b: GRENZE JE MENSCH (forschung/quantengeld/UMSTELLUNG.md, 3.3 Punkt 4;
// OFFEN Nr. 65)
//
// Das Register hat eine feste Zahl von Plaetzen. Ohne Grenze belegt ein
// einzelner Mensch alle und sperrt damit jede weitere Ausgabe. Ab dem Stichtag
// der Wurzel je Eintrag (quanten_w_wurzel.go) merkt sich jede neue Note und
// jeder neue Token den Menschen hinter dem Ausgeber, und je Mensch leben
// hoechstens quantenWJeMenschHoechstens, W und S zusammen.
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
// kein Platz ist. Offene Bestellungen und Vormerkungen belegen selbst keinen
// Platz. Belegt der Mensch den Platz danach anders oder zieht er vor der Ausgabe
// auf eine neue Wallet um (hinter der alten steht dann kein Mensch mehr),
// scheitert die Ausgabe, und die Frist der Bestellung oder Vormerkung laeuft wie
// sonst ab, mit ihren Folgen fuer das Pfand. Ausloesen kann beides nur er selbst.

// quantenWJeMenschHoechstens: so viele Noten und Token je Mensch zugleich. Dieselbe
// Zahl wie im Dienst der Validatoren (quantenWJePraegerHoechstens); sie waechst
// mit den Grenzen des Registers.
const quantenWJeMenschHoechstens = 4

// neuesFormat: Gilt fuer eine Transaktion mit der Buchzeit zeit schon das
// Format ab dem Stichtag? Einmal umgestellt, bleibt es dabei.
func (r *quantenWRegister) neuesFormat(zeit int64) bool {
	return r.JeEintrag || quantenWJeEintragAktiv(zeit)
}

// zahlVon: lebende Noten und Token des Menschen.
func (r *quantenWRegister) zahlVon(mensch string) (n int) {
	for _, a := range r.Noten.auszuege(quantenWNotenAuszug) {
		n += a.namen[mensch]
	}
	for _, a := range r.Token.auszuege(quantenWTokenAuszug) {
		n += a.namen[mensch]
	}
	return n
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

// quantenWMenschLocked: der Mensch hinter dem Ausgeber wallet, wenn er noch
// einen Platz hat. "" ohne Befund: vor dem Stichtag. Fehler = Zustand nicht
// lesbar (Konto, Validator-Register oder Nullifier). Caller haelt cs.mu.
func (cs *ChainState) quantenWMenschLocked(ctx context.Context, wallet string, reg *quantenWRegister, zeit int64) (string, quantenWBescheid, error) {
	if !reg.neuesFormat(zeit) {
		return "", quantenWBescheid{}, nil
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
	mensch, mehrere, err := cs.quantenSNullifierVonLocked(ctx, konto)
	if err != nil {
		return "", quantenWBescheid{}, fmt.Errorf("quanten_w: Nullifier nicht lesbar: %w", err)
	}
	if mehrere || (mensch != "" && !umzugNullifierKanonisch(mensch)) {
		return "", quantenWBefund("quanten_w_mensch", "%s: Nullifier nicht eindeutig", kurzAdresse(konto)), nil
	}
	if mensch == "" {
		mensch = konto
	}
	if n := reg.zahlVon(mensch); n >= quantenWJeMenschHoechstens {
		return "", quantenWBefund("quanten_w_je_mensch", "schon %d Noten und Token dieses Menschen im Umlauf, hoechstens %d", n, quantenWJeMenschHoechstens), nil
	}
	return mensch, quantenWBescheid{}, nil
}

// menschenGueltig: die gemerkten Menschen eines gelesenen Registers
// (fail-closed: was so nie entstehen konnte, wird abgewiesen).
func (r *quantenWRegister) menschenGueltig() error {
	zahl := map[string]int{}
	pruefe := func(k, m string) error {
		if m == "" {
			return nil
		}
		if zahl[m]++; !r.JeEintrag || !(kanonischeAdresse(m) || umzugNullifierKanonisch(m)) || zahl[m] > quantenWJeMenschHoechstens {
			return fmt.Errorf("quanten_w: %s: Mensch des Ausgebers", kurzHash(k))
		}
		return nil
	}
	for k, e := range r.Noten.alle() {
		if err := pruefe(k, e.Mensch); err != nil {
			return err
		}
	}
	for k, e := range r.Token.alle() {
		if err := pruefe(k, e.Mensch); err != nil {
			return err
		}
	}
	return nil
}
