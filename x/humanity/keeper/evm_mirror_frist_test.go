package keeper

import (
	"fmt"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
)

// OFFEN Nr. 105, Teil 3b: Der Flush des EVM-Spiegels hielt cs.mu.RLock ueber
// seine Anweisungen an Postgres und wartete bei vollem Pool ohne Grenze auf
// eine Verbindung. Ein wartender Schreiber (cs.mu.Lock, etwa das Nachspielen
// eines Blocks) hielt dann auch jeden neuen Leser auf.

const spiegelTestVertrag = "0x00000000000000000000000000000000000f1a5c"

// spiegelAdressen: n Adressen ab nr, mit Konto (warm) und Guthaben i+1.
func spiegelAdressen(cs *ChainState, nr, n int) []string {
	addrs := make([]string, n)
	cs.mu.Lock()
	defer cs.mu.Unlock()
	for i := range addrs {
		addrs[i] = distTestAddr(nr + i)
		cs.accounts.Set(addrs[i], &AccountState{Address: addrs[i], Balance: NewDecimal(float64(i + 1)), IsHuman: true})
	}
	return addrs
}

// spiegelVorgemerkt: die Menge der Adressen, die auf den naechsten Takt warten.
func spiegelVorgemerkt(cs *ChainState) map[evmMirrorDirtyKey]bool {
	cs.evmMirrorDirtyMu.Lock()
	defer cs.evmMirrorDirtyMu.Unlock()
	m := make(map[evmMirrorDirtyKey]bool, len(cs.evmMirrorDirty))
	for k := range cs.evmMirrorDirty {
		m[k] = true
	}
	return m
}

func alleVorgemerkt(t *testing.T, cs *ChainState, wo string, vertraege map[string][]string) {
	t.Helper()
	m, soll := spiegelVorgemerkt(cs), 0
	for vertrag, addrs := range vertraege {
		soll += len(addrs)
		for _, a := range addrs {
			if !m[evmMirrorDirtyKey{a, vertrag}] {
				t.Errorf("%s: %s bei %s ist nicht mehr vorgemerkt -- der Spiegel holte den Wert nie nach", wo, a, vertrag)
			}
		}
	}
	if len(m) != soll {
		t.Errorf("%s: %d Adressen vorgemerkt, erwartet %d", wo, len(m), soll)
	}
}

// spiegelZeilen: Zahl der Zeilen von vertrag in tabelle (spalte: address oder
// contract_addr).
func spiegelZeilen(t *testing.T, cs *ChainState, tabelle, spalte, vertrag string) int {
	t.Helper()
	var n int
	if err := cs.db.QueryRow(`SELECT count(*) FROM `+tabelle+` WHERE `+spalte+` = $1`, vertrag).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func spiegelTestLeeren(t *testing.T, cs *ChainState, vertraege ...string) {
	t.Helper()
	leeren := func() {
		for _, v := range vertraege {
			for _, q := range []string{`DELETE FROM evm_storage WHERE address = $1`, `DELETE FROM evm_mirror_sync_queue WHERE contract_addr = $1`} {
				if _, err := cs.db.Exec(q, v); err != nil {
					t.Errorf("Aufraeumen: %v", err)
				}
			}
		}
	}
	leeren()
	t.Cleanup(leeren)
}

// MISSBRAUCH (voller Pool): Waehrend der Flush auf eine Verbindung wartet,
// bekommt ein Schreiber cs.mu sofort. Der Takt endet nach einer Frist, auch
// bei mehreren Teilen und zwei Vertraegen, und keine Adresse geht verloren:
// Mit freiem Pool schreibt der naechste Takt alle.
func TestSpiegelFlush_VollerPoolOhneChainSperre_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	cs.stopEVMMirrorFlushWorkerForTest()
	const zweiter = "0x00000000000000000000000000000000000f1a5d"
	spiegelTestLeeren(t, cs, spiegelTestVertrag, zweiter)
	addrs := spiegelAdressen(cs, 0x7b00, 2*evmMirrorFlushChunk+3)
	andere := addrs[:5]
	cs.SyncBalancesToEVM(spiegelTestVertrag, addrs...)
	cs.SyncBalancesToEVM(zweiter, andere...)
	vertraege := map[string][]string{spiegelTestVertrag: addrs, zweiter: andere}

	freigeben := vollerPool(t, cs)
	wartend := cs.db.Stats().WaitCount
	fertig := innerhalb(t, "Flush des Spiegels bei vollem Pool", spiegelSchreibFrist-200*time.Millisecond, spiegelSchreibFrist+3*time.Second, cs.flushEVMMirrorDirty)
	for ende := time.Now().Add(3 * time.Second); cs.db.Stats().WaitCount == wartend; time.Sleep(time.Millisecond) {
		if time.Now().After(ende) {
			t.Fatal("Vorbedingung: der Flush wartet nicht auf eine Verbindung")
		}
	}
	fertigInnerhalb(t, "cs.mu.Lock neben dem wartenden Flush", time.Second, func() {
		cs.mu.Lock()
		cs.mu.Unlock() //nolint:staticcheck // nur das Bekommen der Sperre zaehlt
	})
	select {
	case <-fertig:
		t.Fatal("der Flush war schon fertig -- der Test sagt nichts ueber die Sperre")
	default:
	}
	fertigInnerhalb(t, "Ende des Flush bei vollem Pool", 3*spiegelSchreibFrist, func() { <-fertig })
	alleVorgemerkt(t, cs, "nach dem Flush bei vollem Pool", vertraege)

	freigeben()
	verbindungFrei(t, cs, "nach dem Flush bei vollem Pool")
	fertigInnerhalb(t, "Flush mit freiem Pool", 2*spiegelSchreibFrist, cs.flushEVMMirrorDirty)
	verbindungFrei(t, cs, "nach dem Flush mit freiem Pool")
	alleVorgemerkt(t, cs, "nach dem Flush mit freiem Pool", nil)
	for vertrag, liste := range vertraege {
		for i, a := range liste {
			want := common.BigToHash(aeqToWei(float64(i + 1))).Hex()
			if got := readBalanceOfSlotFromDB(t, cs, vertrag, a); got != want {
				t.Fatalf("%s bei %s: %q im Spiegel, erwartet %q", a, vertrag, got, want)
			}
		}
		if n := spiegelZeilen(t, cs, "evm_mirror_sync_queue", "contract_addr", vertrag); n != 0 {
			t.Errorf("%s: %d Eintraege in der Warteschlange nach einem vollen Pool, erwartet keinen", vertrag, n)
		}
	}
}

// Weist Postgres die Werte ab (kein Ablauf der Frist), kommt jede Adresse in
// evm_mirror_sync_queue statt in den naechsten Takt. RetryEVMMirrorSyncQueue
// merkt sie wieder vor; glueckt die Schreibung, ist der Eintrag weg. Eine
// kalte Adresse bleibt in der Warteschlange: Fuer sie schrieb der Takt nichts.
func TestSpiegelFlush_AbgewieseneSchreibungInDieWarteschlange_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	cs.stopEVMMirrorFlushWorkerForTest()
	spiegelTestLeeren(t, cs, spiegelTestVertrag)
	addrs := spiegelAdressen(cs, 0x7c00, evmMirrorFlushChunk+2)

	const sperre = "spiegel_test_abweisen"
	aufheben := func() {
		if _, err := cs.db.Exec(`ALTER TABLE evm_storage DROP CONSTRAINT IF EXISTS ` + sperre); err != nil {
			t.Errorf("Aufraeumen: %v", err)
		}
	}
	aufheben()
	if _, err := cs.db.Exec(fmt.Sprintf(`ALTER TABLE evm_storage ADD CONSTRAINT %s CHECK (address <> '%s') NOT VALID`, sperre, spiegelTestVertrag)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(aufheben)

	cs.SyncBalancesToEVM(spiegelTestVertrag, addrs...)
	cs.flushEVMMirrorDirty()
	alleVorgemerkt(t, cs, "nach der Abweisung", nil)
	if n := spiegelZeilen(t, cs, "evm_mirror_sync_queue", "contract_addr", spiegelTestVertrag); n != len(addrs) {
		t.Fatalf("%d Eintraege in der Warteschlange, erwartet %d", n, len(addrs))
	}
	if !cs.evmMirrorQueueMaybeNonEmpty.Load() {
		t.Error("evmMirrorQueueMaybeNonEmpty ist falsch, obwohl Eintraege warten")
	}

	aufheben()
	kalt := distTestAddr(0x7cff)
	if err := cs.spiegelSchlangeEintragen(t.Context(), kalt, spiegelTestVertrag, "Test"); err != nil {
		t.Fatal(err)
	}
	if _, err := cs.db.Exec(`UPDATE evm_mirror_sync_queue SET next_retry_at = 0 WHERE contract_addr = $1`, spiegelTestVertrag); err != nil {
		t.Fatal(err)
	}
	RetryEVMMirrorSyncQueue(cs)
	alleVorgemerkt(t, cs, "nach RetryEVMMirrorSyncQueue", map[string][]string{spiegelTestVertrag: append([]string{kalt}, addrs...)})
	cs.flushEVMMirrorDirty()
	alleVorgemerkt(t, cs, "nach dem zweiten Flush", nil)
	for i, a := range addrs {
		want := common.BigToHash(aeqToWei(float64(i + 1))).Hex()
		if got := readBalanceOfSlotFromDB(t, cs, spiegelTestVertrag, a); got != want {
			t.Fatalf("%s: %q im Spiegel, erwartet %q", a, got, want)
		}
	}
	if got := readBalanceOfSlotFromDB(t, cs, spiegelTestVertrag, kalt); got != "" {
		t.Errorf("kalte Adresse: %q geschrieben, erwartet nichts", got)
	}
	var rest string
	if err := cs.db.QueryRow(`SELECT coalesce(string_agg(address, ','), '') FROM evm_mirror_sync_queue WHERE contract_addr = $1`, spiegelTestVertrag).Scan(&rest); err != nil {
		t.Fatal(err)
	}
	if rest != kalt {
		t.Errorf("in der Warteschlange: %q, erwartet nur die kalte Adresse %s", rest, kalt)
	}
}

// spiegelDurchgang: ein Durchgang der Warteschlange und der Flush danach.
func spiegelDurchgang(cs *ChainState) {
	RetryEVMMirrorSyncQueue(cs)
	cs.flushEVMMirrorDirty()
}

// Nach einem Neustart ist evmMirrorQueueMaybeNonEmpty falsch, die Tabelle aber
// nicht leer. Der Durchgang, der den Eintrag faellig findet, schreibt die
// Adresse und loescht ihn; sonst schriebe jeder Durchgang sie wieder, fuer
// immer.
func TestSpiegelWarteschlange_NachNeustartGeleert_RealDB(t *testing.T) {
	cs := newConcurrentTransferTestState(t)
	cs.stopEVMMirrorFlushWorkerForTest()
	spiegelTestLeeren(t, cs, spiegelTestVertrag)
	addr := spiegelAdressen(cs, 0x7a00, 1)[0]
	if err := cs.spiegelSchlangeEintragen(t.Context(), addr, spiegelTestVertrag, "Test"); err != nil {
		t.Fatal(err)
	}

	// Noch nicht faellig: Der Durchgang fasst den Eintrag nicht an.
	spiegelDurchgang(cs)
	if cs.evmMirrorQueueMaybeNonEmpty.Load() {
		t.Fatal("Vorbedingung: die Marke ist noch wahr, obwohl kein Eintrag faellig war")
	}
	if n := spiegelZeilen(t, cs, "evm_mirror_sync_queue", "contract_addr", spiegelTestVertrag); n != 1 {
		t.Fatalf("%d Eintraege vor der Faelligkeit, erwartet 1", n)
	}

	if _, err := cs.db.Exec(`UPDATE evm_mirror_sync_queue SET next_retry_at = 0 WHERE contract_addr = $1`, spiegelTestVertrag); err != nil {
		t.Fatal(err)
	}
	spiegelDurchgang(cs)
	if got, want := readBalanceOfSlotFromDB(t, cs, spiegelTestVertrag, addr), common.BigToHash(aeqToWei(1)).Hex(); got != want {
		t.Errorf("%q im Spiegel, erwartet %q", got, want)
	}
	if n := spiegelZeilen(t, cs, "evm_mirror_sync_queue", "contract_addr", spiegelTestVertrag); n != 0 {
		t.Errorf("%d Eintraege nach der geglueckten Schreibung, erwartet keinen", n)
	}
}

// MISSBRAUCH (Verdraengung): Ein Durchgang nimmt hoechstens 200 Eintraege, und
// eine kalte Adresse bleibt in der Warteschlange. 200 aeltere kalte Eintraege
// halten einen anderen hoechstens einen Durchgang lang auf, nicht fuer immer,
// und gar nicht, wenn er schon laenger faellig ist als sie.
func TestSpiegelWarteschlange_KalteVerdraengenNicht_RealDB(t *testing.T) {
	const kalte = 200
	for _, fall := range []struct {
		name         string
		faelligSeit  int64 // die kalten: 2
		durchgaenge  int
		schreibtErst bool
	}{
		{"spaeter faellig als die kalten", 3, 2, false},
		{"laenger faellig als die kalten", 1, 1, true},
	} {
		t.Run(fall.name, func(t *testing.T) {
			cs := newConcurrentTransferTestState(t)
			cs.stopEVMMirrorFlushWorkerForTest()
			spiegelTestLeeren(t, cs, spiegelTestVertrag)
			for _, q := range []string{
				`DELETE FROM evm_mirror_sync_queue`,
				`INSERT INTO evm_mirror_sync_queue (address, contract_addr, next_retry_at, created_at)
SELECT '0x' || lpad(to_hex(x'7900'::int + i), 40, '0'), '` + spiegelTestVertrag + `', 2, NOW() - INTERVAL '1 day' FROM generate_series(1, ` + fmt.Sprint(kalte) + `) AS i`,
			} {
				if _, err := cs.db.Exec(q); err != nil {
					t.Fatal(err)
				}
			}
			warm := spiegelAdressen(cs, 0x7a10, 1)[0]
			if _, err := cs.db.Exec(`INSERT INTO evm_mirror_sync_queue (address, contract_addr, next_retry_at) VALUES ($1, $2, $3)`, warm, spiegelTestVertrag, fall.faelligSeit); err != nil {
				t.Fatal(err)
			}

			spiegelDurchgang(cs)
			if got := readBalanceOfSlotFromDB(t, cs, spiegelTestVertrag, warm); (got != "") != fall.schreibtErst {
				t.Fatalf("nach dem ersten Durchgang geschrieben: %t, erwartet %t", got != "", fall.schreibtErst)
			}
			for range fall.durchgaenge - 1 {
				spiegelDurchgang(cs)
			}
			if got, want := readBalanceOfSlotFromDB(t, cs, spiegelTestVertrag, warm), common.BigToHash(aeqToWei(1)).Hex(); got != want {
				t.Errorf("%q im Spiegel nach %d Durchgaengen, erwartet %q -- kalte Adressen verdraengen den Eintrag", got, fall.durchgaenge, want)
			}
			if n := spiegelZeilen(t, cs, "evm_mirror_sync_queue", "contract_addr", spiegelTestVertrag); n != kalte {
				t.Errorf("%d Eintraege uebrig, erwartet die %d kalten", n, kalte)
			}
		})
	}
}

// Ist die Datenbank weg (jede Verbindung scheitert sofort), fragt ein Takt sie
// hoechstens zweimal: einmal fuer die Werte, einmal fuer die Warteschlange.
// Alle Adressen aller Teile bleiben vorgemerkt.
func TestSpiegelFlush_DatenbankWegBehaeltAlles(t *testing.T) {
	cs, nie := newMirrorRoutingTestState(t)
	cs.stopEVMMirrorFlushWorkerForTest()
	addrs := spiegelAdressen(cs, 0x7d00, 3*evmMirrorFlushChunk+1)
	cs.SyncBalancesToEVM(spiegelTestVertrag, addrs...)
	cs.SyncBalancesToEVM("0xf2", addrs[:3]...)
	cs.flushEVMMirrorDirty()
	alleVorgemerkt(t, cs, "ohne Datenbank", map[string][]string{spiegelTestVertrag: addrs, "0xf2": addrs[:3]})
	if n := nie.versuche.Load(); n != 2 {
		t.Errorf("%d Verbindungsversuche in einem Takt, erwartet 2", n)
	}
}

// Die Werte liest der Flush nur unter cs.mu: Haelt ein Schreiber die Sperre
// (ein Block mitten im Nachspielen), wartet er und schreibt danach den Stand
// nach dem Vorgang, nie einen Zwischenstand.
func TestSpiegelFlush_LiestUnterChainSperre(t *testing.T) {
	cs, nie := newMirrorRoutingTestState(t)
	cs.stopEVMMirrorFlushWorkerForTest()
	addrs := spiegelAdressen(cs, 0x7e00, 1)
	cs.SyncBalancesToEVM(spiegelTestVertrag, addrs...)
	cs.mu.Lock()
	fertig := innerhalb(t, "Flush hinter einem Schreiber", 100*time.Millisecond, 10*time.Second, cs.flushEVMMirrorDirty)
	time.Sleep(150 * time.Millisecond)
	if n := nie.versuche.Load(); n != 0 {
		t.Errorf("der Flush fragte die Datenbank, waehrend ein Schreiber cs.mu hielt (%d Versuche)", n)
	}
	cs.mu.Unlock()
	fertigInnerhalb(t, "Flush nach dem Schreiber", 10*time.Second, func() { <-fertig })
	if n := nie.versuche.Load(); n == 0 {
		t.Error("nach dem Schreiber kam der Flush nicht bis zur Datenbank")
	}
}

// Hoechstens ein Flush zur Zeit: Sonst koennte beim Beenden der Arbeiter
// einen aelteren Wert nach dem neueren aus FlushEVMMirrorNow schreiben.
func TestSpiegelFlush_NurEinLaufZurZeit(t *testing.T) {
	cs, nie := newMirrorRoutingTestState(t)
	cs.stopEVMMirrorFlushWorkerForTest()
	addrs := spiegelAdressen(cs, 0x7f00, 1)
	cs.SyncBalancesToEVM(spiegelTestVertrag, addrs...)
	cs.evmMirrorFlushMu.Lock()
	fertig := innerhalb(t, "zweiter Flush", 100*time.Millisecond, 10*time.Second, cs.FlushEVMMirrorNow)
	time.Sleep(150 * time.Millisecond)
	if n := nie.versuche.Load(); n != 0 {
		t.Errorf("ein zweiter Flush lief neben dem ersten (%d Versuche)", n)
	}
	alleVorgemerkt(t, cs, "vor dem zweiten Flush", map[string][]string{spiegelTestVertrag: addrs})
	cs.evmMirrorFlushMu.Unlock()
	fertigInnerhalb(t, "zweiter Flush nach dem ersten", 10*time.Second, func() { <-fertig })
}
