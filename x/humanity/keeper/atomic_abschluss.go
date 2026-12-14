package keeper

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"runtime/debug"

	"github.com/lib/pq"
)

// atomicAbschluss: was runAtomicWithOutbox und
// runAtomicDistributionWithOutbox bei einer PANIK in fn tun (OFFEN 7b).
//
// Beide halten cs.mu ueber die ganze DB-Transaktion, mit cs.activeTx gesetzt
// und dem Speicher womoeglich schon veraendert. Paniert fn, fing bisher ein
// recover weiter oben die Panik (HTTP-Handler, SafeCall) -- cs.mu blieb aber
// gesperrt, die Transaktion offen, der Speicher halb geschrieben. Der Knoten
// stand, statt neu zu starten, und bei einem einzelnen Validator merkt das
// der Totmann nicht (kein Peer voraus). Ueber das oeffentliche RPC erreichbar.
//
// Jetzt dasselbe wie im Fehlerpfad: Transaktion zurueck, Speicher aus dem
// Schnappschuss, activeTx leer, Sperre frei -- und die Panik geht weiter
// nach oben (der Aufrufer bekommt seine 500). Gelingt das Zurueckrollen
// nicht, ist der Zustand nicht mehr verlaesslich: dann Neustart (der Zustand
// kommt aus der Datenbank), statt mit einem halben Speicher weiterzulaufen.
// Nach tx.Commit (abgeschlossen) wird nichts zurueckgerollt -- die Datenbank
// traegt dann den neuen Stand, der Speicher auch.
type atomicAbschluss struct {
	cs       *ChainState
	tx       *sql.Tx
	snap     *blockRollbackSnapshot
	gesperrt bool
	// imCommit: vom Commit (commitOderNeustart) bis zum Ende seiner
	// Behandlung. Paniert es hier, startet der Knoten neu (Pruefung #339):
	// im Treiber oder nach einem gescheiterten Commit vor dem Neustart ist
	// der Ausgang der Transaktion unbekannt, beim Zurueckrollen nach einem
	// Commit, der sicher nichts festschrieb (errNichtFestgeschrieben), ist
	// der Speicher halb zurueckgerollt.
	imCommit bool
	// abgeschlossen: tx.Commit ist gelungen; die Datenbank traegt den neuen
	// Stand, der Speicher auch -- nichts zurueckrollen.
	abgeschlossen bool
}

// atomicNeustart: os.Exit, im Test ersetzbar.
var atomicNeustart = os.Exit

// entsperren: der regulaere Weg -- markiert und gibt frei, in einem Schritt.
func (a *atomicAbschluss) entsperren() {
	a.gesperrt = false
	a.cs.mu.Unlock()
}

// beiPanik: als defer direkt nach cs.mu.Lock(). Laeuft bei jedem Verlassen;
// war die Sperre regulaer freigegeben (entsperren), tut es nichts. Sonst ist
// die Funktion abnormal verlassen worden -- durch eine Panik oder durch
// runtime.Goexit (r == nil) -- und es wird aufgeraeumt. Der Neustart, wenn
// noetig, geschieht UNTER der Sperre: sonst koennte eine andere Goroutine
// den halben Zustand noch sehen oder speichern.
func (a *atomicAbschluss) beiPanik() {
	if !a.gesperrt {
		return
	}
	r := recover()
	switch {
	case a.abgeschlossen:
		a.cs.setActiveTx(nil)
	case a.imCommit:
		fmt.Printf("[ATOMIC] ✗ Panik waehrend des Commits (%v) -- Ausgang der Transaktion unbekannt; Neustart\n%s\n", r, debug.Stack())
		os.Stdout.Sync()
		atomicNeustart(9)
		a.cs.setActiveTx(nil)
	default:
		a.cs.setActiveTx(nil)
		a.tx.Rollback()
		if a.snap != nil && !a.zurueckrollen() {
			fmt.Printf("[ATOMIC] ✗ Panik (%v) und das Zurueckrollen des Speichers gelang nicht -- Zustand unzuverlaessig; Neustart\n%s\n", r, debug.Stack())
			os.Stdout.Sync()
			atomicNeustart(9)
		}
	}
	a.entsperren()
	if r != nil {
		panic(r)
	}
}

// zurueckrollen: true, wenn der Speicher wieder dem Schnappschuss entspricht.
func (a *atomicAbschluss) zurueckrollen() (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	return a.cs.restoreFromRollbackLocked(a.snap) == nil
}

// zurueckrollenOderNeustart: der Fehlerpfad (keine Panik) nach einem Vorgang,
// der VOR seinem Commit scheiterte -- runAtomicWithOutbox und
// runAtomicDistributionWithOutbox nach einem Fehler, replayTransactions nach
// einem hardFailure oder einem Fehler beim Kontenschreiben. Der Aufrufer hat
// die Transaktion schon zurueckgerollt und haelt cs.mu. Nach einem
// gescheiterten Commit rollt nur zurueck, wem commitOderNeustart meldet, dass
// sicher nichts festgeschrieben ist (errNichtFestgeschrieben).
//
// restoreFromRollbackLocked setzt den Speicher auf den Schnappschuss und
// schreibt die alten Werte noch einmal in die Datenbank. Scheitert das (ein
// Fehler der Datenbank, ein Versionskonflikt), ist nicht mehr sicher, dass
// Speicher und Datenbank denselben Stand tragen. Dann Neustart wie nach einer
// Panik (beiPanik): Der Zustand kommt danach aus der Datenbank.
// Weiterzulaufen hiesse, Bloecke und Antworten aus einem Speicher zu bauen,
// den die Datenbank nicht traegt. Der Neustart geschieht unter der
// gehaltenen Sperre, damit niemand den Zwischenstand sieht oder speichert.
//
// wo nennt den Aufrufer im Log.
func (cs *ChainState) zurueckrollenOderNeustart(snap *blockRollbackSnapshot, wo string) {
	err := cs.restoreFromRollbackLocked(snap)
	if err == nil {
		return
	}
	fmt.Printf("[ROLLBACK] ✗ %s: Zurueckrollen gescheitert (%v) -- Speicher und Datenbank koennen abweichen; Neustart\n", wo, err)
	os.Stdout.Sync()
	atomicNeustart(9)
}

// txCommit: (*sql.Tx).Commit, im Test ersetzbar (ein Commit, der in der
// Datenbank geschah und trotzdem einen Fehler meldet).
var txCommit = (*sql.Tx).Commit

// errNichtFestgeschrieben: commitOderNeustart meldet einen Commit, der sicher
// nichts festgeschrieben hat. Der Aufrufer rollt dann zurueck wie bei einem
// Fehler vor dem Commit.
var errNichtFestgeschrieben = errors.New("commit: nichts festgeschrieben")

// commitOderNeustart: der Commit eines Vorgangs, der Speicher und Datenbank
// zusammen aendert. Unter cs.mu (runAtomicWithOutbox,
// runAtomicDistributionWithOutbox, replayTransactions) ist der Speicher dann
// schon veraendert. Die Schnellpfade (transferConcurrent,
// registerHumanConcurrent, processTransferBatchConcurrent) halten cs.mu.RLock
// und die Shard-Sperren der beruehrten Konten; bis zum Commit haben sie im
// Speicher nur accountSetXOR veraendert (die Registrierung auch den
// Nullifier), die Konten schreiben sie erst danach (schnellpfadFenster). Der
// Aufrufer haelt seine Sperren.
//
// Meldet der Commit einen Fehler, ist sein Ausgang in der Regel unbekannt:
// Reisst etwa die Verbindung ab, nachdem die Datenbank festgeschrieben hat,
// kommt der Fehler trotzdem. Ein Zurueckrollen schriebe dann den alten Stand
// ueber den festgeschriebenen, und eine Versionspruefung haben dabei nur
// Kontozeilen: Neue Konten loeschte es aus chain_accounts, Werte in
// chain_config setzte es zurueck. Die Datenbank truege einen Mischstand, den
// der naechste Start laedt (Pruefung von #712, Befund 1). Ein Schnellpfad
// liefe mit dem alten Speicher weiter, obwohl die Datenbank den Vorgang
// tragen kann. Deshalb startet der Knoten sofort neu, unter den gehaltenen
// Sperren und ohne Speicher oder Datenbank anzufassen. Danach kommt der
// Zustand aus der Datenbank, mit dem Vorgang oder ohne ihn, aber nicht halb.
//
// Sicher ist der Ausgang nur bei pq.ErrInFailedTransaction: War in der
// Transaktion vorher eine Anweisung gescheitert, schickt lib/pq kein COMMIT,
// sondern rollt zurueck und meldet diesen Fehler. Postgres hat die
// Transaktion dann schon beim Scheitern der Anweisung verworfen, und nichts
// ist festgeschrieben. Das geschieht, wenn ein Schreibvorgang in der
// Transaktion seinen Fehler uebergeht, etwa uebersprungeneSichern oder
// kopfAlsNachgespieltMarkieren beim Nachspielen. Dann startet der Knoten
// nicht neu: commitOderNeustart gibt errNichtFestgeschrieben zurueck, und
// der Aufrufer rollt zurueck und weist ab wie bei einem Fehler vor dem
// Commit.
//
// Gibt den Fehler des Commits zurueck. Mit errNichtFestgeschrieben kehrt es
// ohne Neustart zurueck; mit jedem anderen Fehler nur, wenn atomicNeustart im
// Test ersetzt ist, und der Aufrufer gibt dann seine Sperren frei, ohne
// zurueckzurollen. wo nennt den Aufrufer im Log.
func commitOderNeustart(tx *sql.Tx, wo string) error {
	err := txCommit(tx)
	if err == nil {
		return nil
	}
	if errors.Is(err, pq.ErrInFailedTransaction) {
		fmt.Printf("[COMMIT] ✗ %s: die Transaktion war schon gescheitert (%v) -- nichts festgeschrieben; Zurueckrollen wie vor dem Commit\n", wo, err)
		return fmt.Errorf("%w: %w", errNichtFestgeschrieben, err)
	}
	fmt.Printf("[COMMIT] ✗ %s: Commit meldet einen Fehler (%v) -- ob er geschah, ist unbekannt; Neustart ohne Zurueckrollen\n", wo, err)
	os.Stdout.Sync()
	atomicNeustart(9)
	return err
}

// schnellpfadFenster: das Fenster eines Schnellpfads vom Beginn seiner
// Transaktion, bis der Speicher wieder zur Datenbank passt.
// transferConcurrent, registerHumanConcurrent und
// processTransferBatchConcurrent schreiben darin zuerst die Datenbank in ihrer
// Transaktion und accountSetXOR (die Registrierung auch den Nullifier), die
// Konten erst nach dem Commit. Paniert es in diesem Fenster, oder verlaesst
// runtime.Goexit die Funktion dort, ist der Speicher halb geaendert. Vor dem
// Commit bliebe dazu die Transaktion mit ihren Zeilensperren offen; nach dem
// Commit (etwa eine Panik im Treiber, nachdem die Datenbank festgeschrieben
// hat) kann die Datenbank den Vorgang tragen und der Speicher nicht. Dann
// Neustart unter den gehaltenen Sperren (panikNeustart); die Panik geht danach
// weiter nach oben.
//
// So geht es: w := &schnellpfadFenster{wo: "..."} und defer
// w.neustartBeiAbbruch() nach dem letzten Sperren und nach dem defer, das die
// Verbindung zurueckgibt (fertig von transaktionMitVerbindungsfrist, bei der
// Registrierung conn.Close), damit es vor dem Freigeben und vor dem
// Zurueckrollen laeuft; transferConcurrent beginnt mit cs.db.Begin() und hat
// kein solches defer. w.oeffnen(tx) direkt nach dem Beginn der Transaktion
// (transaktionMitVerbindungsfrist, in transferConcurrent cs.db.Begin(), bei
// der Registrierung conn.BeginTx). w.schliessen(), sobald der Speicher wieder
// zur Datenbank passt: nach dem Zuruecknehmen vor dem Commit und nach einem
// Commit, der sicher nichts festschrieb (errNichtFestgeschrieben; Rollback,
// accountSetXOR und Nullifier zurueck), im Zweig nach jedem anderen Fehler des
// Commits (der Neustart ist dort schon gerufen) und sobald der Speicher den
// Vorgang traegt.
type schnellpfadFenster struct {
	wo string
	tx *sql.Tx // nil: das Fenster ist zu
}

func (w *schnellpfadFenster) oeffnen(tx *sql.Tx) { w.tx = tx }
func (w *schnellpfadFenster) schliessen()        { w.tx = nil }

// neustartBeiAbbruch: als defer nach dem letzten Sperren. Ist das Fenster zu,
// tut es nichts, und eine Panik geht unberuehrt weiter. Es gibt keine Sperre
// frei; darum heisst es nicht beiPanik wie die Methoden, die die Wache
// (sperre_mit_defer_test.go) nur direkt nach dem Lock ihrer Sperre erlaubt.
func (w *schnellpfadFenster) neustartBeiAbbruch() {
	if w.tx == nil {
		return
	}
	r := recover()
	panikNeustart(w.wo, r)
	// Nur erreicht, wenn atomicNeustart im Test ersetzt ist: Rollback beendet
	// die Transaktion und gibt ihre Zeilensperren frei, nach einem Commit tut
	// es nichts. Die Verbindung gibt bei cs.db.Begin() der Rollback zurueck,
	// sonst danach das defer des Aufrufers (fertig, bei der Registrierung
	// conn.Close). Im Betrieb endet der Prozess vorher, und Postgres verwirft
	// die offene Transaktion.
	w.tx.Rollback()
	if r != nil {
		panic(r)
	}
}

// zustandAendern: fn unter cs.mu, fuer Aenderungen OHNE Schnappschuss.
// Paniert fn, oder verlaesst runtime.Goexit fn, kann der Zustand halb
// geschrieben sein (etwa ein Kontostand ohne seinen Blattwert in
// accountSetXOR) -- und es gibt kein Zurueck. Dann Neustart unter der
// Sperre, danach die Sperre frei; der Zustand kommt aus der Datenbank. Still
// weiterzulaufen hiesse, mit einem falschen Zustand Bloecke zu bauen
// (OFFEN 7b). regulaer wird erst wahr, wenn fn zurueckgekehrt ist; bei
// runtime.Goexit bleibt es false.
func (cs *ChainState) zustandAendern(label string, fn func()) {
	regulaer := false
	cs.mu.Lock()
	defer func() {
		r := recover()
		if r != nil || !regulaer {
			// Unter der Sperre: niemand sonst sieht oder speichert den halben
			// Zustand, bevor der Prozess endet (Pruefung #339).
			panikNeustart(label, r)
		}
		cs.mu.Unlock()
		if r != nil {
			panic(r) // nur erreicht, wenn atomicNeustart im Test ersetzt ist
		}
	}()
	fn()
	regulaer = true
}

// panikNeustart: meldet mit Stack, wie wo die Sperre verliess (panikGrund),
// und startet neu. r ist der Wert aus recover(). Der Aufrufer haelt die
// Sperre, unter der es geschah, und gibt sie erst danach frei: Niemand sonst
// sieht oder speichert den halben Zustand, bevor der Prozess endet. Kehrt nur
// zurueck, wenn atomicNeustart im Test ersetzt ist.
func panikNeustart(wo string, r interface{}) {
	fmt.Printf("[ZUSTAND] ✗ %s -- der Zustand kann halb geschrieben sein; Neustart\n%s\n", panikGrund(wo, r), debug.Stack())
	os.Stdout.Sync()
	atomicNeustart(9)
}

// panikGrund: die erste Zeile der Meldung von panikNeustart. r != nil ist die
// Panik. r == nil heisst: wo verliess die Sperre ohne Panik und ohne seinen
// regulaeren Ausgang, durch runtime.Goexit (in Tests auch t.FailNow) oder weil
// ein spaeter registriertes defer die Panik schon auffing. panic(nil) kommt
// seit Go 1.21 als *runtime.PanicNilError an, also nicht als nil.
func panikGrund(wo string, r interface{}) string {
	if r == nil {
		return "runtime.Goexit oder Abbruch ohne Panik in " + wo
	}
	return fmt.Sprintf("Panik in %s (%v)", wo, r)
}

// neustartSperre: cs.mu fuer Wege, die die Sperre an mehreren Ausgaengen
// selbst freigeben (ImportSnapshotFromURL, wendeResyncSnapshotAn). So geht
// es: s := &neustartSperre{cs: cs, wo: "..."}, dann cs.mu.Lock(), direkt
// danach defer s.beiPanik(). Jeder regulaere Ausgang ruft s.entsperren()
// statt cs.mu.Unlock().
//
// Verlaesst die Funktion die Sperre anders, durch eine Panik oder
// runtime.Goexit, kann der Zustand im Speicher halb ersetzt sein, und kein
// Schnappschuss deckt alles ab, was diese Wege aendern. Dann Neustart unter
// der Sperre wie bei zustandAendern; der Zustand kommt danach aus der
// Datenbank. Eine offene Transaktion verwirft die Datenbank, wenn der
// Prozess endet.
type neustartSperre struct {
	cs   *ChainState
	wo   string
	frei bool
}

// entsperren: der regulaere Ausgang -- markiert und gibt frei.
func (s *neustartSperre) entsperren() {
	s.frei = true
	s.cs.mu.Unlock()
}

// beiPanik: als defer direkt nach cs.mu.Lock(). War die Sperre regulaer
// freigegeben, tut es nichts. Sonst Neustart unter der Sperre, dann
// activeTx leer und die Sperre frei; die Panik geht weiter nach oben.
func (s *neustartSperre) beiPanik() {
	if s.frei {
		return
	}
	r := recover()
	panikNeustart(s.wo, r)
	s.cs.setActiveTx(nil)
	s.entsperren()
	if r != nil {
		panic(r)
	}
}

// dagSperre: dag.mu fuer AddPeerBlock. Es gibt die Sperre an vielen
// Ausgaengen selbst frei und arbeitet danach ohne sie weiter; ein defer
// dag.mu.Unlock() liefe erst am Ende der ganzen Funktion. So geht es:
// s := &dagSperre{dag: dag}, dann dag.mu.Lock(), direkt danach
// defer s.beiPanikDag(). Jeder regulaere Ausgang ruft genau einmal
// s.entsperren() statt dag.mu.Unlock(). Das defer laeuft erst am Ende der
// Funktion; nach entsperren() tut es nichts, auch bei einer spaeteren Panik.
//
// Verlaesst die Funktion die Sperre anders, durch eine Panik oder
// runtime.Goexit:
//   - neustart == false: beiPanikDag gibt die Sperre frei wie ein defer
//     dag.mu.Unlock(). Nur fuer Abschnitte, nach denen kein halber Zustand
//     bleibt (der Nachweis steht an der Stelle).
//   - neustart == true: Neustart unter der Sperre wie bei neustartSperre
//     (wo nennt die Stelle im Log). Weitere Sperren, die der Aufrufer
//     haelt, bleiben dabei gehalten.
//
// In beiden Faellen geht eine Panik danach weiter nach oben.
type dagSperre struct {
	dag      *BlockDAG
	wo       string
	neustart bool
	frei     bool
}

// entsperren: der regulaere Ausgang -- markiert und gibt frei.
func (s *dagSperre) entsperren() {
	s.frei = true
	s.dag.mu.Unlock()
}

// beiPanikDag: als defer direkt nach dag.mu.Lock(). War die Sperre regulaer
// freigegeben, tut es nichts. Sonst, mit neustart, Neustart unter der
// Sperre; dann die Sperre frei.
func (s *dagSperre) beiPanikDag() {
	if s.frei {
		return
	}
	if !s.neustart {
		s.entsperren() // eine Panik laeuft danach von selbst weiter
		return
	}
	r := recover()
	panikNeustart(s.wo, r)
	s.entsperren()
	if r != nil {
		panic(r) // nur erreicht, wenn atomicNeustart im Test ersetzt ist
	}
}

// nachspielSperre: dag.replayMu fuer AddPeerBlock und
// repairUnreplayedBlocks. AddPeerBlock haelt die Sperre vom Nachspielen bis
// nach dem Einhaengen und gibt sie an zwei Ausgaengen selbst frei (nach einem
// gescheiterten Nachspielen und nach dem Einhaengen). So geht es:
// s := &nachspielSperre{dag: dag, wo: "..."}, dann dag.replayMu.Lock(),
// direkt danach defer s.beiPanikNachspiel(). Jeder regulaere Ausgang ruft
// genau einmal s.entsperren() statt dag.replayMu.Unlock(). Das defer laeuft
// erst am Ende der Funktion; nach entsperren() tut es nichts, auch bei einer
// spaeteren Panik.
//
// Verlaesst die Funktion die Sperre anders, durch eine Panik oder
// runtime.Goexit, kann ein Block schon nachgespielt und gespeichert sein,
// ohne im Speicher-DAG zu stehen: etwa nach einer Panik im defer am Anfang
// von replayTransactions, das nach dem Commit und ausserhalb von cs.mu
// laeuft. Wuerde die Sperre dann nur frei, koennte ProduceBlock auf einem
// Zustand bauen, der die Wirkung eines Blocks enthaelt, der nicht unter
// seinen Eltern steht. Deshalb Neustart unter der Sperre wie bei
// neustartSperre (wo nennt die Stelle im Log), gleich wo die Panik geschah,
// auch dort, wo nichts halb bleibt (etwa in der Suche nach Vorfahren, vor
// dem ersten Nachspielen): Die Sperre unterscheidet die Stellen nicht. Der
// Zustand kommt danach aus der Datenbank. Weitere Sperren, die der Aufrufer
// haelt, bleiben dabei gehalten. Eine Panik geht danach weiter nach oben.
type nachspielSperre struct {
	dag  *BlockDAG
	wo   string
	frei bool
}

// entsperren: der regulaere Ausgang -- markiert und gibt frei.
func (s *nachspielSperre) entsperren() {
	s.frei = true
	s.dag.replayMu.Unlock()
}

// beiPanikNachspiel: als defer direkt nach dag.replayMu.Lock(). War die
// Sperre regulaer freigegeben, tut es nichts. Sonst Neustart unter der
// Sperre; dann die Sperre frei.
func (s *nachspielSperre) beiPanikNachspiel() {
	if s.frei {
		return
	}
	r := recover()
	panikNeustart(s.wo, r)
	s.entsperren()
	if r != nil {
		panic(r) // nur erreicht, wenn atomicNeustart im Test ersetzt ist
	}
}

// neustartFenster: ein Abschnitt, in dem der Speicher halb geaendert sein
// kann, waehrend der Aufrufer seine Sperren schon mit defer freigibt (etwa
// ProduceBlock nach dem Speichern des Blocks). So benutzt:
// f := &neustartFenster{wo: "..."} am Anfang des Abschnitts, direkt danach
// defer f.neustartBeiAbbruch(), am Ende des Abschnitts f.schliessen().
// Verlaesst die Funktion den Abschnitt vor schliessen(), durch eine Panik
// oder runtime.Goexit, startet der Knoten neu (panikNeustart; wo nennt die
// Stelle im Log). Dieses defer wird nach den aufgeschobenen Freigaben der
// Sperren registriert und laeuft deshalb vor ihnen (defers laufen in
// umgekehrter Reihenfolge): Beim Neustart sind die Sperren noch gehalten,
// und niemand sieht den halben Zustand. Der Zustand kommt danach aus der
// Datenbank. Nach schliessen() tut neustartBeiAbbruch nichts mehr; eine
// Panik geht dann ohne Neustart weiter nach oben.
type neustartFenster struct {
	wo string
	zu bool
}

// schliessen: das Ende des Abschnitts, ab hier kein Neustart mehr.
func (f *neustartFenster) schliessen() { f.zu = true }

// neustartBeiAbbruch: als defer direkt nach dem Anfang des Abschnitts.
func (f *neustartFenster) neustartBeiAbbruch() {
	if f.zu {
		return
	}
	r := recover()
	panikNeustart(f.wo, r)
	if r != nil {
		panic(r) // nur erreicht, wenn atomicNeustart im Test ersetzt ist
	}
}
