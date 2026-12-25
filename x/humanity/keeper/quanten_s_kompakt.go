package keeper

import "fmt"

// QK1b: KLEINE TOKEN (forschung/quantengeld/UMSTELLUNG.md, 3.3)
//
// Alle Token stehen in einem Register, das jeder Knoten im Speicher haelt und
// das als ein Wert im Snapshot reist. Damit viele hineinpassen, ist jeder klein.
// Beides gilt mit der Wurzel je Eintrag (quanten_w_wurzel.go), also ab
// demselben Stichtag:
//
//   - Die Stichprobe einer Anmeldung steht als Bitfeld da statt als Liste:
//     je Stelle des Tokens ein Bit. Die Liste braucht bei 4.096 Stellen bis
//     etwa 10 KB, das Bitfeld 1 KB. Im Speicher bleibt es die Liste.
//   - Ein neuer Token hat hoechstens quantenSStellenHoechstens Stellen. Fuer
//     Token ueber eine Leitung (Weg C) gilt das nicht: Sie brauchen wegen der
//     Verluste mehr Stellen und haben ihre eigene Grenze.
//
// Token von vor dem Stichtag behalten ihre Stellen.

// quantenSStellenHoechstens: Der Token hat zwei Annahmestellen, jede prueft
// eine eigene Stichprobe von k Stellen, also n >= 2k. Bei 2 % Toleranz ist k je
// nach Validatoren 552 bis 1.760 (quantenWKTabelle). Bei mehr Toleranz reichen
// 4.096 Stellen nicht fuer jede Zahl von Validatoren: bei 3 % und vier von sieben
// waeren es 4.288. Einen solchen Token gibt es im neuen Format nicht.
const quantenSStellenHoechstens = 4096

// quantenSZuVieleStellen: mehr Stellen, als ein Token im neuen Format haben darf.
func quantenSZuVieleStellen(n int, ueberLeitung bool) bool {
	return !ueberLeitung && n > quantenSStellenHoechstens
}

// zuVieleStellen: So kann der Eintrag nie entstanden sein. Einen Menschen traegt
// nur ein Token, der im neuen Format ausgegeben ist; fuer ihn galt die Grenze.
func (e *quantenWSEintrag) zuVieleStellen() bool {
	return e.Mensch != "" && quantenSZuVieleStellen(e.token.N, e.token.Pulse != "")
}

// kompakt: die Anmeldung in der Form ab dem Stichtag. a bleibt, wie sie ist.
func (a *quantenWSAnmeldungForm) kompakt(n int) *quantenWSAnmeldungForm {
	if a == nil {
		return nil
	}
	k := *a
	menge := make(map[int]bool, len(a.Probe))
	for _, i := range a.Probe {
		menge[i] = true
	}
	k.Probe, k.ProbeFeld = nil, quantenWBitfeld(menge, n)
	return &k
}

// ausfuehrlich: die Anmeldung mit der Stichprobe als Liste. Fail-closed: In
// jedem Format gilt nur eine der beiden Formen; ein leeres Feld der anderen zaehlt
// wie keines. n kommt aus derselben Eingabe wie das Bitfeld und wird begrenzt,
// bevor daraus eine Liste wird.
func (a *quantenWSAnmeldungForm) ausfuehrlich(n int, jeEintrag bool) (*quantenWSAnmeldungForm, error) {
	if a == nil {
		return nil, nil
	}
	if (a.ProbeFeld != "") != jeEintrag || (a.Probe != nil) == jeEintrag {
		return nil, fmt.Errorf("Stichprobe der Anmeldung in der falschen Form")
	}
	if !jeEintrag {
		return a, nil
	}
	if n < 2 || n > quantenWNMax {
		return nil, fmt.Errorf("Stichprobe der Anmeldung: %d Stellen", n)
	}
	k := *a
	var ok bool
	if k.Probe, ok = quantenWBitfeldLesen(a.ProbeFeld, n); !ok {
		return nil, fmt.Errorf("Stichprobe der Anmeldung: Bitfeld")
	}
	k.ProbeFeld = ""
	return &k, nil
}
