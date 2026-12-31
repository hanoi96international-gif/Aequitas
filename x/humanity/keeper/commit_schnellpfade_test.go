package keeper

import (
	"database/sql"
	"errors"
	"math"
	"runtime"
	"testing"
	"time"

	"github.com/lib/pq"
)

// Uebergabe, Schritt 5b (Pruefung von #712, Befund 1, fuer die Schnellpfade):
// Meldete der Commit einen Fehler, nahmen transferConcurrent,
// registerHumanConcurrent und processTransferBatchConcurrent accountSetXOR
// zurueck und meldeten einen Fehler, in der Annahme, Postgres habe die
// Transaktion verworfen. Geschah der Commit trotzdem, lief der Knoten mit dem
// alten Speicher weiter, waehrend die Datenbank den Vorgang trug. Jetzt
// startet commitOderNeustart den Knoten unter den gehaltenen Sperren neu
// (cs.mu.RLock und die Shard-Sperren). Eine Panik oder runtime.Goexit vom
// Beginn der Transaktion an, bis der Speicher wieder zur Datenbank passt,
// startet ebenso neu (schnellpfadFenster); vorher blieb dabei die Transaktion
// offen und accountSetXOR halb veraendert. Ein regulaerer Fehler vor dem
// Commit nimmt alles zurueck, bei der Registrierung jetzt auch einen neu
// eingetragenen Nullifier, und startet nicht neu. Ebenso ein Commit, der
// sicher nichts festschrieb (errNichtFestgeschrieben, Pruefung von #753, H1).

// schnellNeustart: was der ersetzte atomicNeustart bei seinem Aufruf sah.
type schnellNeustart struct {
	code       int
	aufrufe    int
	csGehalten bool               // cs.mu war gesperrt (TryLock scheiterte)
	shardsFrei []string           // Adressen, deren Shard dabei frei war
	salden     map[string]float64 // Saldo im Speicher; -1: kein Konto
	offeneTx   int                // Verbindungen in einer offenen Transaktion; -1: nicht lesbar
}

// schnellNeustartMerken ersetzt atomicNeustart. Der Aufruf kommt aus der
// Goroutine des Schnellpfads, die ihre Shard-Sperren haelt; ein Konto liest
// er deshalb mit GetLocked, und nur unter einer eigenen Sperre, wenn der
// Shard frei ist.
func schnellNeustartMerken(t *testing.T, cs *ChainState, addrs ...string) *schnellNeustart {
	t.Helper()
	m := &schnellNeustart{code: -1}
	alt := atomicNeustart
	atomicNeustart = func(n int) {
		m.code = n
		m.aufrufe++
		if cs.mu.TryLock() {
			cs.mu.Unlock()
		} else {
			m.csGehalten = true
		}
		m.salden = map[string]float64{}
		for _, a := range addrs {
			unlock, frei := cs.accounts.TryLockAddrs(a)
			m.salden[a] = -1
			if acc, ok := cs.accounts.GetLocked(a); ok {
				m.salden[a] = acc.Balance.Float()
			}
			if frei {
				unlock()
				m.shardsFrei = append(m.shardsFrei, a)
			}
		}
		if err := cs.db.QueryRow(`SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND state LIKE 'idle in transaction%'`).Scan(&m.offeneTx); err != nil {
			m.offeneTx = -1
		}
	}
	t.Cleanup(func() { atomicNeustart = alt })
	return m
}

// pruefen: genau ein Neustart mit Code 9, unter cs.mu und den Shard-Sperren
// aller Adressen; die Salden im Speicher waren dabei die von vorher.
func (m *schnellNeustart) pruefen(t *testing.T, vorher map[string]float64) {
	t.Helper()
	if m.aufrufe != 1 || m.code != 9 {
		t.Fatalf("Neustart: %d Aufrufe, Code %d -- erwartet genau einer mit 9", m.aufrufe, m.code)
	}
	if !m.csGehalten || len(m.shardsFrei) > 0 {
		t.Fatalf("Neustart: cs.mu gehalten %v, freie Shards %v -- erwartet unter cs.mu und allen Shard-Sperren", m.csGehalten, m.shardsFrei)
	}
	for a, v := range vorher {
		if m.salden[a] != v {
			t.Fatalf("Speicher beim Neustart: %s traegt %v, vorher %v -- der Schnellpfad schrieb vor dem Neustart", a, m.salden[a], v)
		}
	}
}

// schnellSperrenFrei: cs.mu und die Shards der Adressen sind danach frei.
func schnellSperrenFrei(t *testing.T, cs *ChainState, addrs ...string) {
	t.Helper()
	sperreFrei(t, cs)
	unlock, ok := cs.accounts.TryLockAddrs(addrs...)
	if !ok {
		t.Fatal("Shard-Sperren bleiben gehalten -- die Konten stuenden")
	}
	unlock()
}

// ausgangZeilen: so viele Zeilen in pending_txs nennen txHash.
func ausgangZeilen(t *testing.T, cs *ChainState, txHash string, soll int) {
	t.Helper()
	var n int
	if err := cs.db.QueryRow(`SELECT count(*) FROM pending_txs WHERE tx_json LIKE '%' || $1 || '%'`, txHash).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != soll {
		t.Fatalf("%d Zeilen im Ausgang fuer %s, festgeschrieben waren %d", n, txHash, soll)
	}
}

// commitGeschahMitPanik ersetzt txCommit: Der Commit geschieht in der
// Datenbank, danach paniert der Treiber (goexit: verlaesst die Goroutine mit
// runtime.Goexit).
func commitGeschahMitPanik(t *testing.T, goexit bool) {
	t.Helper()
	alt := txCommit
	txCommit = func(tx *sql.Tx) error {
		if err := tx.Commit(); err != nil {
			t.Errorf("Testaufbau: der echte Commit scheiterte: %v", err)
			return err
		}
		if goexit {
			runtime.Goexit()
		}
		panic("Treiber paniert nach dem Commit (Test)")
	}
	t.Cleanup(func() { txCommit = alt })
}

// Die drei Schnellpfade, je mit frischem Zustand. vorher: die Salden vor dem
// Aufruf; db: die festgeschriebenen Salden; hashes: die Zeilen im Ausgang.
type schnellFall struct {
	name     string
	addrs    []string
	vorher   map[string]float64
	db       map[string]float64
	hashes   []string
	aufrufen func(cs *ChainState) error // Fehler des Schnellpfads
}

const schnellNullifier = "0x00000000000000000000000000000000000000000000000000000000000c5b03"

func schnellFaelle() []schnellFall { return schnellFaelleMit(nil) }

// schnellFaelleMit: wie schnellFaelle; aendern bearbeitet jede Transaktion,
// bevor der Schnellpfad sie bekommt.
func schnellFaelleMit(aendern func(*Transaction)) []schnellFall {
	if aendern == nil {
		aendern = func(*Transaction) {}
	}
	a1, a2 := distTestAddr(1101), distTestAddr(1102)
	r := distTestAddr(1103)
	b1, b2, b3, b4 := distTestAddr(1104), distTestAddr(1105), distTestAddr(1106), distTestAddr(1107)
	return []schnellFall{{
		name:   "transferConcurrent",
		addrs:  []string{a1, a2},
		vorher: map[string]float64{a1: 100, a2: 0},
		db:     map[string]float64{a1: nachGebuehr(100, 30), a2: 30},
		hashes: []string{"0xschnellcommit1101"},
		aufrufen: func(cs *ChainState) error {
			tx := Transaction{Type: "transfer", Wallet: a1, To: a2, Amount: 30, TxHash: "0xschnellcommit1101"}
			aendern(&tx)
			_, _, applied, err := cs.transferConcurrent(a1, a2, 30, tx)
			if !applied {
				return errors.New("Testaufbau: Schnellpfad nicht genommen")
			}
			return err
		},
	}, {
		name:   "registerHumanConcurrent",
		addrs:  []string{r},
		vorher: map[string]float64{r: -1},
		db:     map[string]float64{r: 1000},
		hashes: []string{"0xschnellcommit1103"},
		aufrufen: func(cs *ChainState) error {
			tx := Transaction{Type: "register_human", Wallet: r, Nullifier: schnellNullifier, TxHash: "0xschnellcommit1103"}
			aendern(&tx)
			applied, err := cs.registerHumanConcurrent(r, tx)
			if !applied {
				return errors.New("Testaufbau: Schnellpfad nicht genommen")
			}
			return err
		},
	}, {
		name:   "processTransferBatchConcurrent",
		addrs:  []string{b1, b2, b3, b4},
		vorher: map[string]float64{b1: 100, b2: 0, b3: 100, b4: 0},
		db:     map[string]float64{b1: nachGebuehr(100, 30), b2: 30, b3: nachGebuehr(100, 20), b4: 20},
		hashes: []string{"0xschnellcommit1104", "0xschnellcommit1106"},
		aufrufen: func(cs *ChainState) error {
			batch := []*transferBatchRequest{
				newBatchRequest(b1, b2, 30, "0xschnellcommit1104"),
				newBatchRequest(b3, b4, 20, "0xschnellcommit1106"),
			}
			for _, req := range batch {
				aendern(&req.pendingTxTemplate)
			}
			if !cs.processTransferBatchConcurrent(batch) {
				return errors.New("Testaufbau: Schnellpfad nicht genommen")
			}
			var fehler error
			for _, req := range batch {
				res := <-req.result
				if res.err == nil {
					return nil // ein Mitglied ohne Fehler: der Stapel galt als gelungen
				}
				fehler = res.err
			}
			return fehler
		},
	}}
}

// schnellAufbau: frischer Zustand mit den Konten des Falls (-1: kein Konto).
func schnellAufbau(t *testing.T, f schnellFall) *ChainState {
	t.Helper()
	cs := newConcurrentTransferTestState(t)
	for _, a := range f.addrs {
		if v := f.vorher[a]; v >= 0 {
			seedConcurrentTestAccount(t, cs, a, v, time.Now().Unix())
		}
	}
	// Ist der Test rot, kann eine Transaktion des Schnellpfads offen
	// geblieben sein; ihre Zeilensperren hielten das Leeren der Tabellen im
	// naechsten Test fest. Dann ihre Verbindung beenden.
	t.Cleanup(func() {
		if t.Failed() {
			cs.db.Exec(`SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = current_database() AND state LIKE 'idle in transaction%' AND pid <> pg_backend_pid()`)
		}
	})
	return cs
}

// schnellNachher: die Datenbank traegt den ganzen Vorgang, die Sperren sind
// frei; bei der Registrierung steht auch der Nullifier in der Datenbank, und
// humanCount ist im Speicher unveraendert.
func schnellNachher(t *testing.T, cs *ChainState, f schnellFall, menschenVorher int64) {
	t.Helper()
	schnellSperrenFrei(t, cs, f.addrs...)
	for _, a := range f.addrs {
		kontoInDB(t, cs, a, f.db[a])
	}
	for _, h := range f.hashes {
		ausgangZeilen(t, cs, h, 1)
	}
	if f.name == "registerHumanConcurrent" {
		nullifierZeilen(t, cs, 1)
	}
	if got := cs.humanCountLocked(); got != menschenVorher {
		t.Fatalf("humanCount %d, vorher %d -- der Speicher wurde nach dem Commit geschrieben", got, menschenVorher)
	}
}

// nullifierZeilen: so viele Zeilen in nullifiers nennen schnellNullifier.
func nullifierZeilen(t *testing.T, cs *ChainState, soll int) {
	t.Helper()
	kanon, err := canonicalNullifier(schnellNullifier)
	if err != nil {
		t.Fatal(err)
	}
	var n int
	if err := cs.db.QueryRow(`SELECT count(*) FROM nullifiers WHERE nullifier = $1`, kanon).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != soll {
		t.Fatalf("%d Zeilen fuer den Nullifier in der Datenbank, erwartet %d", n, soll)
	}
}

// schnellDBWieVorher: Die Datenbank traegt nichts vom Vorgang: die Salden von
// vorher (-1: kein Konto), keine Zeile im Ausgang, kein Nullifier.
func schnellDBWieVorher(t *testing.T, cs *ChainState, f schnellFall) {
	t.Helper()
	for _, a := range f.addrs {
		if f.vorher[a] >= 0 {
			kontoInDB(t, cs, a, f.vorher[a])
			continue
		}
		var n int
		if err := cs.db.QueryRow(`SELECT count(*) FROM chain_accounts WHERE lower(address) = $1`, a).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 0 {
			t.Fatalf("Konto %s steht in der Datenbank, der Vorgang kam nicht bis zum Commit", a)
		}
	}
	for _, h := range f.hashes {
		ausgangZeilen(t, cs, h, 0)
	}
	nullifierZeilen(t, cs, 0)
}

// keineOffeneTransaktion: Keine Verbindung zu dieser Datenbank bleibt in einer
// offenen Transaktion; die Verbindung und die Zeilensperren des Schnellpfads
// sind frei. Wartet bis zu 5 s, damit eine kurze Transaktion eines anderen
// Arbeiters nicht zaehlt.
func keineOffeneTransaktion(t *testing.T, cs *ChainState) {
	t.Helper()
	frist := time.Now().Add(5 * time.Second)
	for {
		var n int
		if err := cs.db.QueryRow(`SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND state LIKE 'idle in transaction%'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n == 0 {
			return
		}
		if time.Now().After(frist) {
			t.Fatalf("%d Verbindungen bleiben in einer offenen Transaktion -- Verbindung und Zeilensperren des Schnellpfads sind nicht frei", n)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// seqQuelleBricht ersetzt die Quelle der WAL-Seq fuer den Ausgang
// (pendingSeqJetzt). Die Schnellpfade rufen sie beim Schreiben in
// pending_txs, nach den Konten und dem Nullifier und vor dem Commit. Dort
// paniert sie (goexit: verlaesst die Goroutine mit runtime.Goexit).
func seqQuelleBricht(t *testing.T, goexit bool) {
	t.Helper()
	alt := pendingSeqQuelle.Load()
	setzePendingSeqQuelle(func() uint64 {
		if goexit {
			runtime.Goexit()
		}
		panic("Panik vor dem Commit (Test)")
	})
	t.Cleanup(func() { pendingSeqQuelle.Store(alt) })
}

// Missbrauch (oeffentliches RPC: Ueberweisung, Stapel, Registrierung): Der
// Commit geschieht und meldet einen Fehler. Neustart unter cs.mu und allen
// Shard-Sperren, bevor der Speicher etwas davon traegt; die Datenbank traegt
// den ganzen Vorgang.
func TestSchnellpfade_CommitGeschahMitFehlerStartetNeu_RealDB(t *testing.T) {
	for _, f := range schnellFaelle() {
		t.Run(f.name, func(t *testing.T) {
			cs := schnellAufbau(t, f)
			menschen := cs.humanCountLocked()
			m := schnellNeustartMerken(t, cs, f.addrs...)
			commits := commitGeschahMitFehler(t)
			if err := f.aufrufen(cs); err == nil {
				t.Fatal("kein Fehler gemeldet -- der Commit meldete einen")
			}
			if *commits != 1 {
				t.Fatalf("Testaufbau: %d Commits, erwartet einer", *commits)
			}
			m.pruefen(t, f.vorher)
			schnellNachher(t, cs, f, menschen)
		})
	}
}

// Missbrauch: Der Commit geschieht, danach paniert der Treiber. Neustart
// unter allen Sperren, die Panik geht weiter nach oben (im Stapel faengt sie
// das recover am Anfang und meldet sie jeder Ueberweisung).
func TestSchnellpfade_PanikNachDemCommitStartetNeu_RealDB(t *testing.T) {
	for _, f := range schnellFaelle() {
		t.Run(f.name, func(t *testing.T) {
			cs := schnellAufbau(t, f)
			menschen := cs.humanCountLocked()
			m := schnellNeustartMerken(t, cs, f.addrs...)
			commitGeschahMitPanik(t, false)
			var err error
			r := panikAuffangen(func() { err = f.aufrufen(cs) })
			if r == nil && err == nil {
				t.Fatal("weder Panik noch Fehler -- der Treiber panierte")
			}
			m.pruefen(t, f.vorher)
			schnellNachher(t, cs, f, menschen)
		})
	}
}

// Missbrauch: Der Commit geschieht, danach verlaesst runtime.Goexit die
// Goroutine. Neustart unter allen Sperren, danach sind sie frei.
func TestSchnellpfade_GoexitNachDemCommitStartetNeu_RealDB(t *testing.T) {
	for _, f := range schnellFaelle() {
		t.Run(f.name, func(t *testing.T) {
			cs := schnellAufbau(t, f)
			menschen := cs.humanCountLocked()
			m := schnellNeustartMerken(t, cs, f.addrs...)
			commitGeschahMitPanik(t, true)
			fertig := make(chan struct{})
			go func() {
				defer close(fertig)
				f.aufrufen(cs)
			}()
			select {
			case <-fertig:
			case <-time.After(30 * time.Second):
				t.Fatal("der Schnellpfad kehrt nicht zurueck")
			}
			m.pruefen(t, f.vorher)
			schnellNachher(t, cs, f, menschen)
		})
	}
}

// Gutfall: Ohne Fehler im Commit kein Neustart, und der Speicher traegt den
// Vorgang. Faengt ein Fenster, das nach dem Veroeffentlichen offen bleibt
// (dann startete jeder gelungene Aufruf den Knoten neu).
func TestSchnellpfade_OhneFehlerKeinNeustart_RealDB(t *testing.T) {
	for _, f := range schnellFaelle() {
		t.Run(f.name, func(t *testing.T) {
			cs := schnellAufbau(t, f)
			m := schnellNeustartMerken(t, cs, f.addrs...)
			if err := f.aufrufen(cs); err != nil {
				t.Fatalf("Gutfall: %v", err)
			}
			if m.aufrufe != 0 {
				t.Fatalf("Gutfall: %d Neustarts (Code %d)", m.aufrufe, m.code)
			}
			schnellSperrenFrei(t, cs, f.addrs...)
			for _, a := range f.addrs {
				if acc := acct(cs, a); acc == nil || acc.Balance.Float() != f.db[a] {
					t.Fatalf("Gutfall: %s im Speicher %v, erwartet %v", a, acc, f.db[a])
				}
			}
		})
	}
}

// schnellAbbruchVorDemCommit: Vor dem Commit paniert es oder verlaesst
// runtime.Goexit die Goroutine, nachdem der Schnellpfad die Konten (und den
// Nullifier) in seiner Transaktion geschrieben und accountSetXOR veraendert
// hat. Neustart unter cs.mu und allen Shard-Sperren; die Datenbank traegt
// nichts davon, und keine Transaktion bleibt offen.
func schnellAbbruchVorDemCommit(t *testing.T, goexit bool) {
	for _, f := range schnellFaelle() {
		t.Run(f.name, func(t *testing.T) {
			cs := schnellAufbau(t, f)
			menschen := cs.humanCountLocked()
			m := schnellNeustartMerken(t, cs, f.addrs...)
			seqQuelleBricht(t, goexit)
			if goexit {
				fertig := make(chan struct{})
				go func() {
					defer close(fertig)
					f.aufrufen(cs)
				}()
				select {
				case <-fertig:
				case <-time.After(30 * time.Second):
					t.Fatal("der Schnellpfad kehrt nicht zurueck")
				}
			} else {
				var err error
				r := panikAuffangen(func() { err = f.aufrufen(cs) })
				if r == nil && err == nil {
					t.Fatal("weder Panik noch Fehler -- vor dem Commit panierte es")
				}
			}
			m.pruefen(t, f.vorher)
			// Der Neustart kam, solange die Transaktion des Schnellpfads offen
			// war: vor dem Zurueckrollen und vor der Rueckgabe der Verbindung
			// (fertig, bei der Registrierung conn.Close).
			if m.offeneTx < 1 {
				t.Fatalf("beim Neustart %d Verbindungen in einer offenen Transaktion -- der Schnellpfad rollte vor dem Neustart zurueck", m.offeneTx)
			}
			schnellSperrenFrei(t, cs, f.addrs...)
			keineOffeneTransaktion(t, cs)
			schnellDBWieVorher(t, cs, f)
			if got := cs.humanCountLocked(); got != menschen {
				t.Fatalf("humanCount %d, vorher %d", got, menschen)
			}
		})
	}
}

// Missbrauch: eine Panik vor dem Commit. Im Stapel fing das recover am
// Anfang sie vorher still ab und meldete sie jeder Ueberweisung als Fehler,
// waehrend accountSetXOR halb veraendert und die Transaktion mit ihren
// Zeilensperren offen blieb.
func TestSchnellpfade_PanikVorDemCommitStartetNeu_RealDB(t *testing.T) {
	schnellAbbruchVorDemCommit(t, false)
}

// Missbrauch: runtime.Goexit vor dem Commit.
func TestSchnellpfade_GoexitVorDemCommitStartetNeu_RealDB(t *testing.T) {
	schnellAbbruchVorDemCommit(t, true)
}

// Missbrauch: ein regulaerer Fehler vor dem Commit. Der Ausgang laesst sich
// nicht schreiben (ein Betrag, den JSON nicht kennt), oder ein anderer
// Schreiber hob die Version eines Kontos im Stapel. Kein Neustart: Der
// Schnellpfad nimmt alles zurueck und meldet den Fehler. Speicher, Datenbank
// und Akkumulatoren stehen wie vorher, die Sperren sind frei, und keine
// Transaktion bleibt offen. Bei der Registrierung blieb vorher ein neu
// eingetragener Nullifier im Speicher: Er zaehlte in nullifierSetXOR (und
// damit im StateRoot), ohne in der Datenbank zu stehen, und nullifierBenutzt
// wies die Person bis zum Neustart ab.
func TestSchnellpfade_FehlerVorDemCommitKeinNeustart_RealDB(t *testing.T) {
	type fehlerFall struct {
		name string
		f    schnellFall
		vor  func(t *testing.T, cs *ChainState) // nach dem Aufbau, vor dem Aufruf
	}
	var faelle []fehlerFall
	for _, f := range schnellFaelleMit(func(tx *Transaction) { tx.AmountOut = math.NaN() }) {
		faelle = append(faelle, fehlerFall{name: f.name + "/Ausgang", f: f})
	}
	stapel := schnellFaelle()[2]
	faelle = append(faelle, fehlerFall{name: stapel.name + "/Versionskonflikt", f: stapel, vor: func(t *testing.T, cs *ChainState) {
		if _, err := cs.db.Exec(`UPDATE chain_accounts SET version = version + 1 WHERE lower(address) = $1`, stapel.addrs[1]); err != nil {
			t.Fatal(err)
		}
	}})
	for _, ff := range faelle {
		t.Run(ff.name, func(t *testing.T) {
			f := ff.f
			cs := schnellAufbau(t, f)
			if ff.vor != nil {
				ff.vor(t, cs)
			}
			vorher := schnellStandMerken(cs)
			m := schnellNeustartMerken(t, cs, f.addrs...)
			if err := f.aufrufen(cs); err == nil {
				t.Fatal("kein Fehler gemeldet -- vor dem Commit scheiterte es")
			}
			if m.aufrufe != 0 {
				t.Fatalf("%d Neustarts (Code %d) -- ein regulaerer Fehler vor dem Commit startet nicht neu", m.aufrufe, m.code)
			}
			schnellWieVorher(t, cs, f, vorher)
		})
	}
}

// schnellStand: Akkumulatoren und humanCount vor dem Aufruf.
type schnellStand struct {
	kontenXOR, nullXOR [32]byte
	menschen           int64
}

func schnellStandMerken(cs *ChainState) schnellStand {
	cs.mu.RLock()
	defer cs.mu.RUnlock()
	konten, null, _ := cs.wurzelSummenLocked()
	return schnellStand{kontenXOR: konten, nullXOR: null, menschen: cs.humanCountLocked()}
}

// schnellWieVorher: Nach einem Abbruch ohne Neustart stehen Speicher,
// Datenbank und Akkumulatoren wie vorher, die Sperren sind frei, und keine
// Transaktion bleibt offen. Der Nullifier gilt nicht als benutzt.
func schnellWieVorher(t *testing.T, cs *ChainState, f schnellFall, vorher schnellStand) {
	t.Helper()
	schnellSperrenFrei(t, cs, f.addrs...)
	keineOffeneTransaktion(t, cs)
	schnellDBWieVorher(t, cs, f)
	for _, a := range f.addrs {
		acc := acct(cs, a)
		if (f.vorher[a] < 0) != (acc == nil) || acc != nil && acc.Balance.Float() != f.vorher[a] {
			t.Fatalf("%s im Speicher %v, vorher %v", a, acc, f.vorher[a])
		}
	}
	nachher := schnellStandMerken(cs)
	if nachher.kontenXOR != vorher.kontenXOR {
		t.Fatal("accountSetXOR nicht zurueckgenommen -- der StateRoot zaehlte Konten, die die Datenbank nicht traegt")
	}
	if nachher.nullXOR != vorher.nullXOR {
		t.Fatal("nullifierSetXOR nicht zurueckgenommen -- der StateRoot zaehlte einen Nullifier, den die Datenbank nicht traegt")
	}
	inhaberWieNeuBerechnet(t, cs)
	if nullifierBelegt(t, cs, schnellNullifier) {
		t.Fatal("der Nullifier gilt als benutzt, steht aber nicht in der Datenbank -- die Person wuerde bis zum Neustart abgewiesen")
	}
	if nachher.menschen != vorher.menschen {
		t.Fatalf("humanCount %d, vorher %d", nachher.menschen, vorher.menschen)
	}
}

// Missbrauch (Pruefung von #753, H1, fuer die Schnellpfade): Unmittelbar vor
// dem Commit scheitert eine Anweisung in der Transaktion, und ihr Fehler wird
// uebergangen. Der echte Commit meldet dann pq.ErrInFailedTransaction:
// Sicher ist nichts festgeschrieben. Kein Neustart; der Schnellpfad nimmt
// zurueck wie bei einem Fehler vor dem Commit (bei der Registrierung auch den
// neu eingetragenen Nullifier) und meldet errNichtFestgeschrieben.
func TestSchnellpfade_CommitOhneWirkungNimmtZurueck_RealDB(t *testing.T) {
	for _, f := range schnellFaelle() {
		t.Run(f.name, func(t *testing.T) {
			cs := schnellAufbau(t, f)
			vorher := schnellStandMerken(cs)
			m := schnellNeustartMerken(t, cs, f.addrs...)
			commits, gemeldet := commitBeobachten(t, func(tx *sql.Tx) { anweisungScheitertUebergangen(t, tx) })
			err := f.aufrufen(cs)
			if *commits != 1 {
				t.Fatalf("Testaufbau: %d Commits, erwartet einer", *commits)
			}
			if !errors.Is(*gemeldet, pq.ErrInFailedTransaction) {
				t.Fatalf("Testaufbau: der Commit meldete %v, erwartet pq.ErrInFailedTransaction", *gemeldet)
			}
			if m.aufrufe != 0 {
				t.Fatalf("Neustart (Code %d), obwohl sicher nichts festgeschrieben ist", m.code)
			}
			if !errors.Is(err, errNichtFestgeschrieben) {
				t.Fatalf("Fehler %v, erwartet errNichtFestgeschrieben", err)
			}
			schnellWieVorher(t, cs, f, vorher)
		})
	}
}
