package keeper

// Welcher Vertrag laeuft hier wirklich? (Audit von null, 02.10.2026, Punkt 10)
//
// /api/status nannte die Adressen von Registervertrag und BioVerifier, aber
// nicht, welcher Code dort liegt. Wer pruefen wollte, ob der Knoten den
// veroeffentlichten Vertrag ausfuehrt, musste eth_getCode holen und selbst
// hashen -- und wusste dann noch nicht, womit er vergleichen soll.
//
// Jetzt steht neben jeder Adresse der keccak256 des Laufzeit-Codes und seine
// Laenge. Jeder kann ihn mit dem Hash aus dem eigenen Kompilat vergleichen,
// oder zwei Knoten miteinander. Der Hash ist nur eine Anzeige; keine Regel
// haengt an ihm.
//
// Begrenzt: Vertragscode aendert sich nach dem Deploy nicht. Der Hash wird
// beim ersten Fund festgehalten; solange es noch keinen Code gibt, wird
// hoechstens einmal je Minute in der Datenbank nachgesehen. Ein Lesefehler
// wird nicht festgehalten: Er sagt nicht, dass dort kein Code liegt.

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/ethereum/go-ethereum/crypto"
)

type codeHashEintrag struct {
	hash    string
	laenge  int
	gefragt time.Time
}

var (
	codeHashMu    sync.Mutex
	codeHashCache = map[string]codeHashEintrag{}
)

const codeHashNeuVersuch = time.Minute

// vertragCodeHash: keccak256 des Laufzeit-Codes an addr und seine Laenge in
// Byte. ("", 0, nil), wenn dort (noch) kein Code liegt.
func vertragCodeHash(ctx context.Context, cs *ChainState, addr string) (string, int, error) {
	if cs == nil {
		return "", 0, nil
	}
	addr = strings.ToLower(addr)
	codeHashMu.Lock()
	e, ok := codeHashCache[addr]
	if ok && (e.hash != "" || time.Since(e.gefragt) < codeHashNeuVersuch) {
		codeHashMu.Unlock()
		return e.hash, e.laenge, nil
	}
	codeHashMu.Unlock()

	code, err := cs.loadContractCtx(ctx, addr)
	if err != nil {
		return "", 0, err
	}
	neu := codeHashEintrag{gefragt: time.Now()}
	if len(code) > 0 {
		neu.hash = crypto.Keccak256Hash(code).Hex()
		neu.laenge = len(code)
	}
	codeHashMu.Lock()
	codeHashCache[addr] = neu
	codeHashMu.Unlock()
	return neu.hash, neu.laenge, nil
}

// vertragCodeStand fuer /api/status: Liegt kein Code da, ist der Hash null und
// die Laenge 0; war er nicht zu lesen, ist beides null.
func vertragCodeStand(ctx context.Context, cs *ChainState, addr string) (map[string]interface{}, error) {
	h, n, err := vertragCodeHash(ctx, cs, addr)
	var hash, laenge interface{}
	if h != "" {
		hash = h
	}
	if err == nil {
		laenge = n
	}
	return map[string]interface{}{"adresse": addr, "code_keccak256": hash, "code_bytes": laenge}, err
}
