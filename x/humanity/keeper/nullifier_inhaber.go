package keeper

import (
	"crypto/sha256"
	"crypto/sha3"
	"encoding/binary"
	"strconv"
	"strings"
)

// WALLET JE NULLIFIER IN DER STATEROOT (OFFEN Nr. 241)
//
// nullifierSetXOR rechnet nur die Nullifier ein, nicht die Wallet dahinter.
// Nennt die Quelle eines Snapshots zu zwei Menschen die vertauschten Wallets,
// stimmt die StateRoot trotzdem, und der Knoten rechnet anders als das Netz,
// sobald ein Block die Wallet braucht (Ausgabe und Pfand des Quantengelds,
// Umzug).
//
// nullifierInhaberSumme ist die Summe ueber alle Paare (Nullifier, Wallet).
// Sie wird mit jeder Aenderung nachgefuehrt und beim Start, nach Import und
// Resync aus der ganzen Tabelle gerechnet (rebuildStateAccumulators).
//
// WANN SIE GILT (nullifierInhaberAktivLocked): In die StateRoot geht ihr Hash
// ein, solange das Register von W und S die Wurzel je Eintrag traegt
// (JeEintrag, quanten_w_wurzel.go), also ab der ersten Transaktion des
// Quantengelds nach dem Stichtag quantenWJeEintragAb. Ohne eine solche
// Transaktion gilt sie ab der ersten Runde nach dem Stichtag, die
// Grundeinkommen auszahlt (last_ubi_at; eine Tagesrunde mit leerem Topf laesst
// den Wert stehen). Beides steht selbst in der StateRoot: Jeder Knoten wechselt
// an derselben Stelle der Kette, und die Uhr des Knotens zaehlt nicht. Bis
// dahin bleibt die StateRoot byte-gleich.
//
// WAS SIE LEISTET: Eine abweichende StateRoot wird gezaehlt und gemeldet, sie
// weist keinen Block ab (replayTransactions). Ein Knoten mit falschen Wallets
// oder mit Platzhaltern statt Wallets faellt also auf, angehalten wird er nicht.
//
// WARUM KEINE XOR-SUMME: Wer zu etwa 256 Eintraegen je zwei Inhalte zur Wahl
// hat, bringt eine XOR-Summe durch Loesen eines Gleichungssystems auf jeden
// gewuenschten Wert (TestXORSummeLaesstSichFaelschen). Diese Summe ist LtHash
// mit 1.024 Stellen zu 16 Bit: Jedes Paar wird mit SHAKE256 zu 1.024 Zahlen, die
// Summe zaehlt stellenweise modulo 65.536. Zwei Mengen mit gleicher Summe zu
// finden, ist so schwer wie ein Gitterproblem mit rund 200 Bit Sicherheit.

const (
	nullifierInhaberStellen = 1024
	nullifierInhaberDom     = "aequitas-nullifier-inhaber-v1|chain:1926|"
	nullifierInhaberTeil    = "|nullInhaber:"
)

// nullifierInhaberSumme: Nullwert = leere Menge. Ein Wert ohne Zeiger, damit
// der Schnappschuss eines Blocks (blockRollbackSnapshot) ihn kopiert.
type nullifierInhaberSumme [nullifierInhaberStellen]uint16

func nullifierInhaberBlatt(nullifier, wallet string) (blatt nullifierInhaberSumme) {
	x := sha3.NewSHAKE256()
	x.Write([]byte(nullifierInhaberDom))
	x.Write([]byte(nullifier))
	x.Write([]byte{'|'})
	x.Write([]byte(strings.ToLower(wallet)))
	var roh [2 * nullifierInhaberStellen]byte
	x.Read(roh[:])
	for i := range blatt {
		blatt[i] = binary.LittleEndian.Uint16(roh[2*i:])
	}
	return blatt
}

func (s *nullifierInhaberSumme) dazu(nullifier, wallet string) {
	b := nullifierInhaberBlatt(nullifier, wallet)
	for i := range s {
		s[i] += b[i]
	}
}

func (s *nullifierInhaberSumme) weg(nullifier, wallet string) {
	b := nullifierInhaberBlatt(nullifier, wallet)
	for i := range s {
		s[i] -= b[i]
	}
}

func (s *nullifierInhaberSumme) hash() [32]byte {
	var roh [2 * nullifierInhaberStellen]byte
	for i, v := range s {
		binary.LittleEndian.PutUint16(roh[2*i:], v)
	}
	return sha256.Sum256(roh[:])
}

// nullifierInhaberAktivLocked: geht die Summe in die StateRoot ein (oben, "Wann
// sie gilt")? Ein leerer oder unlesbarer Wert von last_ubi_at zaehlt nicht, auf
// jedem Knoten gleich. Der Aufrufer haelt cs.mu.
func (cs *ChainState) nullifierInhaberAktivLocked(lastUBIAt string) bool {
	if cs.quantenWJetzt().JeEintrag {
		return true
	}
	t, err := strconv.ParseInt(lastUBIAt, 10, 64)
	return err == nil && quantenWJeEintragAktiv(t)
}

// nullifierEinrechnen nimmt einen neuen Nullifier mit seiner Wallet in beide
// Summen auf, nullifierAusrechnen nimmt ihn heraus (mit derselben Wallet). Der
// Aufrufer haelt cs.mu als Schreibsperre oder cs.mu.RLock und nullifiersMu.
func (cs *ChainState) nullifierEinrechnen(nullifier, wallet string) {
	xorInto(&cs.nullifierSetXOR, nullifierLeaf(nullifier))
	cs.nullifierInhaber.dazu(nullifier, wallet)
}

func (cs *ChainState) nullifierAusrechnen(nullifier, wallet string) {
	xorInto(&cs.nullifierSetXOR, nullifierLeaf(nullifier))
	cs.nullifierInhaber.weg(nullifier, wallet)
}
