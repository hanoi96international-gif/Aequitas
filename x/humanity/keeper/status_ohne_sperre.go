package keeper

import (
	"sync"
	"time"
)

// /api/status muss antworten, auch wenn die Sperren belegt sind.
//
// # WAS PASSIERT IST
//
// Am 02.09.2026 meldete der Betreiber, C1 und C2 wuerden "beim Lasttest
// abstuerzen". Nachgemessen: RestartCount 0, ExitCode 0, OOMKilled false,
// Speicher bei 34 %. Nichts war abgestuerzt. Der Container lief seit zwanzig
// Minuten, die Logs waren voller erfolgreich angehaengter Bloecke, Tips 1 --
// und trotzdem kam auf /api/status keine Antwort, weder von aussen noch aus
// dem Container heraus. Auch die Deploy-Pruefung fiel darauf herein und
// meldete "the node answers but its height never moved in 10 minutes".
//
// # WARUM
//
// /api/status braucht LatestBlock() und StatusMetrics(). Beide nehmen einen
// RLock -- auf dag.mu beziehungsweise cs.mu. Waehrend ein Block-Burst
// angewendet wird, haelt der Knoten die zugehoerige SCHREIBsperre, und Go's
// RWMutex sperrt jeden ankommenden Leser aus, sobald ein Schreiber ansteht.
// Die Statusabfrage stellt sich also hinter das Nachspielen von tausend
// Bloecken -- und wer von aussen zusieht, sieht einen toten Knoten.
//
// Das ist dieselbe Aussperrung, die im Ueberweisungspfad 69 % der Zeit
// gefressen hat. Dort war sie ein Durchsatzproblem. Hier ist sie schlimmer:
// die Ueberwachung wird blind, und zwar genau in dem Moment, in dem man sie
// braucht.
//
// # WIE ES BEHOBEN IST
//
// Der Statuspfad versucht die Sperre mit TryRLock und gibt sofort auf, statt
// sich anzustellen. Klappt es, wird die Antwort gebaut UND als letzter guter
// Stand gemerkt. Klappt es nicht, wird dieser Stand ausgeliefert -- mit der
// sperrfreien Hoehe aus dag.heightSchnell und einem ehrlichen Vermerk, dass
// die Zahlen einen Moment alt sind. Das gilt fuer dag.mu. Wartet der Bau auf cs.mu
// oder auf die Datenbank, kommt derselbe Stand nach statusAntwortFrist
// (antwort_gemeinsam.go).
//
// Eine veraltete Antwort ist einer ausbleibenden weit ueberlegen: sie sagt
// "der Knoten lebt und ist beschaeftigt" statt gar nichts, und genau diese
// Unterscheidung hat hier zwei Tage gekostet.
type letzterGuterStatus struct {
	mu        sync.Mutex
	da        bool
	stand     map[string]interface{}
	gelesenAb time.Time // Beginn des Baus: So alt sind seine Zahlen hoechstens
}

var statusZwischenspeicher letzterGuterStatus

// merken legt einen vollstaendig gebauten Status ab. gelesenAb ist die Zeit vor
// dem ersten Lesen, nicht das Ende des Baus: Dazwischen kann er lange gewartet
// haben. Mehrere Bauten koennen zugleich haengen (antwort_gemeinsam.go); wird ein
// alter zuletzt fertig, ersetzt er den neueren Stand nicht.
func (l *letzterGuterStatus) merken(m map[string]interface{}, gelesenAb time.Time) {
	kopie := make(map[string]interface{}, len(m))
	for k, v := range m {
		kopie[k] = v
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.da && !gelesenAb.After(l.gelesenAb) {
		return
	}
	l.stand, l.da, l.gelesenAb = kopie, true, gelesenAb
}

// holen liefert den letzten guten Stand, angereichert um die sperrfreie
// Hoehe und einen Vermerk ueber sein Alter.
func (l *letzterGuterStatus) holen(hoeheJetzt int64) (map[string]interface{}, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.da {
		return nil, false
	}
	aus := make(map[string]interface{}, len(l.stand)+3)
	for k, v := range l.stand {
		aus[k] = v
	}
	// Die Hoehe ist das Einzige, was auch waehrend der Sperre aktuell zu
	// haben ist -- und genau die Zahl, an der jeder ablesen will, ob der
	// Knoten noch vorankommt.
	aus["height"] = hoeheJetzt
	alter := int64(time.Since(l.gelesenAb).Seconds())
	// Die Restzeit bis zur Tagesrunde laeuft weiter, auch wenn der Stand steht.
	if rest, ok := aus["ubi_next_payout_secs"].(int64); ok {
		aus["ubi_next_payout_secs"] = max(0, rest-alter)
	}
	aus["stand_veraltet"] = true
	aus["stand_alter_sekunden"] = alter
	aus["stand_hinweis"] = "Der Knoten ist beschaeftigt (eine Sperre oder die Datenbank antwortet nicht rechtzeitig). " +
		"height ist aktuell, ubi_next_payout_secs fortgerechnet, die uebrigen Zahlen sind vom letzten freien Zeitpunkt. " +
		"Keine Antwort waere hier die schlechtere Auskunft"
	return aus, true
}

// TryLatestBlock ist LatestBlock, das sich nicht anstellt.
func (dag *BlockDAG) TryLatestBlock() (*Block, bool) {
	if !dag.mu.TryRLock() {
		return nil, false
	}
	defer dag.mu.RUnlock()
	var latest *Block
	for hash := range dag.tips {
		b := dag.blocks[hash]
		if b == nil {
			continue
		}
		if latest == nil || b.BlueScore > latest.BlueScore ||
			(b.BlueScore == latest.BlueScore && b.Hash < latest.Hash) {
			latest = b
		}
	}
	return latest, true
}

// statusNotstand: die Antwort, solange es seit dem Start noch keinen
// vollstaendigen Stand gibt -- mit den festen Netzangaben.
//
// Befund 01.10.2026: Ein Mensch registrierte sich wenige Minuten nach einem
// Neustart von C1. Die App prueft vor dem Unterschreiben chain_evm_id und
// netz_kennung aus /api/status (fail-closed). Diese Notantwort enthielt nur
// die Hoehe -- die App brach mit "Netz nicht bestaetigt" ab, NACH der
// Gesichtspruefung und VOR dem Schritt auf der Kette, und die Einschreibung
// blieb verwaist. Chain-ID, Netzkennung und Vertragsversion haengen an
// keiner Sperre (genesis.json, Prozesskonstanten) und gehoeren deshalb immer
// in die Antwort.
func statusNotstand(hoehe int64) map[string]interface{} {
	return map[string]interface{}{
		"height":              hoehe,
		"stand_veraltet":      true,
		"stand_hinweis":       "Knoten beschaeftigt, noch kein vollstaendiger Stand seit dem Start",
		"chain_id":            "aequitas-1",
		"chain_evm_id":        int(chainIDJetzt()),
		"chain_id_wechsel_ab": ChainIDWechselAbFuerStatus(),
		"netz_kennung":        netzKennung(),
		"register_vertrag":    vertragVersion(),
		"register_contract":   V7_CONTRACT_ADDR,
		"contract_v7":         V7_CONTRACT_ADDR,
	}
}
