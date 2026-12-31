package keeper

import (
	"context"
	"encoding/hex"
	"math/big"
	"strconv"
	"strings"
	"testing"
)

// inhaberNeuBerechnet: die Summe ueber alle Paare (Nullifier, Wallet), aus der
// Tabelle, ohne Datenbank aus cs.nullifiers.
func inhaberNeuBerechnet(t *testing.T, cs *ChainState) (s nullifierInhaberSumme) {
	t.Helper()
	if cs.db == nil {
		for n, w := range cs.nullifiers {
			s.dazu(n, w)
		}
		return s
	}
	rows, err := cs.db.Query(`SELECT nullifier, wallet_address FROM nullifiers`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var n, w string
		if err := rows.Scan(&n, &w); err != nil {
			t.Fatal(err)
		}
		s.dazu(n, w)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return s
}

func inhaberWieNeuBerechnet(t *testing.T, cs *ChainState) {
	t.Helper()
	if cs.nullifierInhaber != inhaberNeuBerechnet(t, cs) {
		t.Fatal("nullifierInhaber weicht von der vollen Neuberechnung ab")
	}
}

const (
	inhaberA = "0x1111111111111111111111111111111111111111"
	inhaberB = "0xabababababababababababababababababababab"
)

func inhaberZustand(t *testing.T, paare ...string) *ChainState {
	t.Helper()
	cs := newAccumTestState()
	for i := 0; i < len(paare); i += 2 {
		if err := cs.SaveNullifier(context.Background(), paare[i], paare[i+1]); err != nil {
			t.Fatal(err)
		}
	}
	inhaberWieNeuBerechnet(t, cs)
	return cs
}

// Feste Werte, mit einem eigenen Programm (Python, hashlib) nach der
// Beschreibung in nullifier_inhaber.go gerechnet. Aendern sie sich, rechnen
// alte und neue Knoten verschiedene StateRoots.
func TestNullifierInhaber_FesteWerte(t *testing.T) {
	for _, f := range []struct {
		name  string
		paare []string
		soll  string
	}{
		{"leer", nil, "e5a00aa9991ac8a5ee3109844d84a55583bd20572ad3ffcd42792f3c36b183ad"},
		{"zwei Menschen", []string{"4711001", inhaberA, "4711002", inhaberB}, "8d4fa70b16d94a8ffe1bdfd1ff6c5b6d9e9a9303e2cf9b5a72cd212e99f986fc"},
		{"andere Reihenfolge, Wallet gross geschrieben", []string{"4711002", "0x" + strings.ToUpper(inhaberB[2:]), "4711001", inhaberA}, "8d4fa70b16d94a8ffe1bdfd1ff6c5b6d9e9a9303e2cf9b5a72cd212e99f986fc"},
		{"Wallets vertauscht", []string{"4711001", inhaberB, "4711002", inhaberA}, "2792ce1b915c93e1a64b85a289de55c9290465ce984cb35c239c08d6249467e5"},
	} {
		// Nachgefuehrt, und so, wie die Aufschluesselung sie nach der vollen
		// Neuberechnung (ohne Datenbank aus cs.nullifiers) meldet.
		cs := inhaberZustand(t, f.paare...)
		h := cs.nullifierInhaber.hash()
		cs.nullifierInhaber = nullifierInhaberSumme{1}
		cs.rebuildStateAccumulators()
		if ist, neu := hex.EncodeToString(h[:]), bestandteile(t, cs).NullifierInhaber; ist != f.soll || neu != f.soll {
			t.Errorf("%s: %s, neu gerechnet %s, erwartet %s", f.name, ist, neu, f.soll)
		}
	}
}

// Der Angriff aus OFFEN Nr. 241: Eine Quelle vertauscht die Wallets zweier
// Menschen. Bis zur ersten Tagesrunde nach dem Stichtag sieht die StateRoot
// gleich aus, danach nicht mehr. Davor ist sie byte-gleich mit der bisherigen.
func TestNullifierInhaber_VertauschteWalletsAendernDieStateRoot(t *testing.T) {
	const ab = 1900000000
	echt := inhaberZustand(t, "4711001", inhaberA, "4711002", inhaberB)
	falsch := inhaberZustand(t, "4711001", inhaberB, "4711002", inhaberA)
	wurzelJeEintragAb(t, quantenWJeEintragAbUnix)
	if quantenWJeEintragAbUnix <= ab+86400 {
		t.Fatal("Stichtag gesetzt: hier einen Zeitpunkt danach nehmen")
	}
	runden := []string{"", "x", "0", strconv.Itoa(ab - 1), strconv.Itoa(ab), strconv.Itoa(ab + 86400)}
	schlafend := map[string]string{}
	for _, r := range runden {
		schlafend[r] = echt.stateRootLocked(r, "")
		if falsch.stateRootLocked(r, "") != schlafend[r] {
			t.Fatalf("Testaufbau: letzte Runde %q, vor dem Stichtag unterscheiden sich die Zustaende schon anders", r)
		}
	}
	quantenWJeEintragAbOverride.Store(ab)
	for i, r := range runden {
		aktiv := i >= 4
		wurzel := echt.stateRootLocked(r, "")
		if (wurzel != schlafend[r]) != aktiv {
			t.Errorf("letzte Runde %q: StateRoot anders als bisher %v, erwartet %v", r, wurzel != schlafend[r], aktiv)
		}
		if (falsch.stateRootLocked(r, "") != wurzel) != aktiv {
			t.Errorf("letzte Runde %q: vertauschte Wallets faellt auf %v, erwartet %v", r, !aktiv, aktiv)
		}
	}
	// Ohne eine Runde, die Grundeinkommen auszahlt, gilt sie, solange das
	// Register des Quantengelds die Wurzel je Eintrag traegt.
	for _, je := range []bool{false, true} {
		for _, cs := range []*ChainState{echt, falsch} {
			reg := neuesQuantenWRegister()
			reg.JeEintrag = je
			cs.quantenWReg.Store(neuerQuantenWStand(reg, ""))
		}
		wurzel := echt.stateRootLocked("", "")
		if (wurzel != schlafend[""]) != je || (falsch.stateRootLocked("", "") != wurzel) != je {
			t.Errorf("Register je Eintrag %v: StateRoot anders als bisher %v, vertauschte Wallets faellt auf %v", je, wurzel != schlafend[""], falsch.stateRootLocked("", "") != wurzel)
		}
	}
	// Der Schnappschuss eines Blocks traegt die Summe: Ein zurueckgerollter
	// Umzug laesst nichts zurueck.
	snap, err := echt.snapshotForRollback(nil, false)
	if err != nil {
		t.Fatal(err)
	}
	vorher := echt.nullifierInhaber
	echt.nullifierInhaber.weg("4711001", inhaberA)
	echt.nullifierInhaber.dazu("4711001", distTestAddr(0x241))
	if err := echt.restoreFromRollbackLocked(snap); err != nil {
		t.Fatal(err)
	}
	if echt.nullifierInhaber != vorher {
		t.Fatal("die Summe ist nach dem Zurueckrollen eine andere")
	}
}

// Der Umzug des Menschseins aendert die Wallet hinter dem Nullifier und damit
// die Summe, der Nullifier selbst bleibt.
func TestNullifierInhaber_Umzug(t *testing.T) {
	f := neuerUzFall(t)
	delete(f.cs.nullifiers, uzN)
	if err := f.cs.SaveNullifier(context.Background(), uzN, f.alt); err != nil {
		t.Fatal(err)
	}
	summe, nullXOR := f.cs.nullifierInhaber, f.cs.nullifierSetXOR
	if err := f.cs.umzugVollziehenLocked(context.Background(), uzN, f.alt, f.neu, uzZeit); err != nil {
		t.Fatal(err)
	}
	inhaberWieNeuBerechnet(t, f.cs)
	if f.cs.nullifierInhaber == summe || f.cs.nullifierSetXOR != nullXOR {
		t.Fatal("der Umzug muss die Summe der Paare aendern und die der Nullifier lassen")
	}
	f.cs.releaseNullifierLocked(context.Background(), uzN)
	if f.cs.nullifierInhaber != (nullifierInhaberSumme{}) {
		t.Fatal("ohne Nullifier ist die Summe nicht leer")
	}
}

// Warum keine XOR-Summe: Wer zu 300 Nullifiern je zwei fremde Wallets zur Wahl
// hat, trifft die XOR-Summe der echten Paare durch Loesen eines
// Gleichungssystems, in Sekundenbruchteilen. Dieselbe Auswahl faellt mit
// nullifierInhaberSumme auf.
func TestXORSummeLaesstSichFaelschen(t *testing.T) {
	const n = 300
	name := func(i int) string { return strconv.Itoa(4711000 + i) }
	blatt := func(i int, w string) *big.Int {
		h := nullifierLeaf(name(i) + "|" + w)
		return new(big.Int).SetBytes(h[:])
	}
	echt := func(i int) string { return distTestAddr(0x10000 + i) }
	fremd := func(i int, zweite bool) string {
		if zweite {
			return distTestAddr(0x30000 + i)
		}
		return distTestAddr(0x20000 + i)
	}
	rest, ziel := new(big.Int), new(big.Int)
	for i := range n {
		ziel.Xor(ziel, blatt(i, echt(i)))
		rest.Xor(rest, blatt(i, fremd(i, false)))
	}
	rest.Xor(rest, ziel)
	type zeile struct{ wert, wahl *big.Int }
	basis := map[int]zeile{} // hoechstes Bit -> Zeile
	senken := func(wert, wahl *big.Int) bool {
		for wert.BitLen() > 0 {
			z, da := basis[wert.BitLen()]
			if !da {
				return false
			}
			wert.Xor(wert, z.wert)
			wahl.Xor(wahl, z.wahl)
		}
		return true
	}
	for i := range n {
		wert, wahl := new(big.Int).Xor(blatt(i, fremd(i, false)), blatt(i, fremd(i, true))), new(big.Int).SetBit(new(big.Int), i, 1)
		if !senken(wert, wahl) {
			basis[wert.BitLen()] = zeile{wert, wahl}
		}
	}
	wahl := new(big.Int)
	if !senken(rest, wahl) {
		t.Fatal("Testaufbau: das Gleichungssystem hat keine Loesung")
	}
	var echteSumme, falscheSumme nullifierInhaberSumme
	xor := new(big.Int)
	for i := range n {
		w := fremd(i, wahl.Bit(i) == 1)
		if w == echt(i) {
			t.Fatal("Testaufbau: eine Wallet ist echt")
		}
		xor.Xor(xor, blatt(i, w))
		echteSumme.dazu(name(i), echt(i))
		falscheSumme.dazu(name(i), w)
	}
	if xor.Cmp(ziel) != 0 {
		t.Fatal("Testaufbau: die XOR-Summe der falschen Wallets trifft die echte nicht")
	}
	if echteSumme == falscheSumme || echteSumme.hash() == falscheSumme.hash() {
		t.Fatal("die Faelschung trifft auch die neue Summe")
	}
}

// Mit Datenbank: Ein Knoten, der neu startet, rechnet dieselbe Summe, auch bei
// einer Wallet, die gross geschrieben in der Tabelle steht. Eine Freigabe nimmt
// genau das Paar heraus, das in der Zeile stand; ohne Zeile aendert sie nichts.
func TestNullifierInhaber_StartUndFreigabe_RealDB(t *testing.T) {
	cs := exportKnoten(t)
	exportEinfuegen(t, cs, 1)
	exportEinfuegen(t, cs, 2)
	if _, err := cs.db.Exec(`UPDATE nullifiers SET wallet_address = upper(wallet_address) WHERE nullifier = $1`, exportNullifierNr(2)); err != nil {
		t.Fatal(err)
	}
	cs.rebuildStateAccumulators()
	var soll nullifierInhaberSumme
	soll.dazu(exportNullifierNr(1), exportWallet(1))
	eine := soll
	soll.dazu(exportNullifierNr(2), exportWallet(2))
	if cs.nullifierInhaber != soll {
		t.Fatal("die Summe aus der Tabelle ist eine andere")
	}
	if neu := neuGestartet(cs); neu.nullifierInhaber != soll {
		t.Fatal("nach dem Neustart ist die Summe eine andere")
	}
	for range 2 { // die zweite Freigabe findet keine Zeile mehr
		cs.ReleaseNullifier(exportNullifierNr(2))
		if cs.nullifierInhaber != eine {
			t.Fatal("nach der Freigabe stimmt die Summe nicht")
		}
	}
	inhaberWieNeuBerechnet(t, cs)
}
