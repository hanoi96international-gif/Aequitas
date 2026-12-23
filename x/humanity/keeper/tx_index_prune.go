package keeper

import (
	"context"
	sql2 "database/sql"
	"errors"
	"fmt"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

// chain_tx_block_index begrenzen -- die Tabelle hatte keine Obergrenze.
//
// Sie beantwortet "in welchem Block lag diese Transaktion" fuer
// eth_getTransactionByHash und eth_getTransactionReceipt. Geschrieben wird je
// Transaktion eine Zeile; entfernt wurde nie eine. Fuer chain_tx_batches gibt
// es seit dem 28.07.2026 ein Byte-Budget (tx_batch_prune.go), fuer diesen
// Index nicht -- dessen eigener Kommentar nennt ihn sogar ausdruecklich als
// unabhaengig gefuehrt.
//
// WAS DARAUS WURDE. Am 09.09.2026 mass das Launch-Gate-Audit 13 GB fuer diese
// eine Tabelle. Am 11.09.2026 standen BEIDE Boxen bei 0 MB freiem Platz,
// Postgres war auf beiden gestorben und die Produktion seit Stunden
// stillgelegt. Die Lasttests dieser Woche haben Millionen Zeilen erzeugt --
// jede einzelne bleibt bis heute liegen.
//
// WARUM DAS KUERZEN SICHER IST. Der Index ist kein Konsens. Beide Aufrufer
// behandeln einen Fehlschlag schon heute als nicht toedlich und sagen auch
// warum: "the block itself is valid and committed, and a missing index entry
// degrades to the pre-existing fallback behaviour rather than rejecting
// anything". Die Transaktionen selbst liegen in chain_blocks.transactions und
// bleiben unangetastet -- verloren geht nur die schnelle Antwort auf eine
// Abfrage nach einem sehr alten Transaktionshash, und die faellt auf denselben
// Ersatzweg zurueck, den ein fehlender Eintrag ohnehin nimmt.
//
// WARUM EIN BYTE-BUDGET. Dieselbe Begruendung wie bei chain_tx_batches: eine
// Zeilenzahl sagt nichts ueber den belegten Platz, und Platz ist das, was
// ausgeht. Gemessen wird ueber pg_column_size der lebenden Zeilen, nicht ueber
// die physische Tabellengroesse -- ein DELETE gibt die Seiten erst mit VACUUM
// zurueck, eine Schleife auf der physischen Groesse wuerde also loeschen, bis
// die Tabelle leer ist.
//
// Die aeltesten zuerst: wer nach einem Transaktionshash fragt, fragt fast
// immer nach einem juengeren.
const txIndexMaxBytesVorgabe int64 = 2 << 30 // 2 GiB

const (
	// Jede Minute, nicht alle zehn: siehe txIndexSanftAb.
	txIndexPruneIntervall = time.Minute
	// Wie viele Hoehen je Durchgang fallen. Bei rund acht Eintraegen je Block
	// im Mittel sind das groessenordnungsmaessig eine halbe Million Zeilen --
	// gross genug, um einen Rueckstand von 40 Millionen in wenigen Durchgaengen
	// abzubauen, klein genug fuer eine Anweisung innerhalb des Zeitlimits.
	txIndexHoehenSchritt = 60000
	txIndexBudgetEnv     = "AEQUITAS_TX_INDEX_MAX_BYTES"
	// GLEICHMAESSIG STATT STOSSWEISE (15.09.2026). Der erste Entwurf lief alle
	// zehn Minuten und loeschte dann bis unters Budget -- am 14.09. um 22:47
	// auf C2 5,16 Millionen Zeilen am Stueck. Ein Stoss dieser Groesse zieht
	// einen Autovacuum-Lauf ueber den 1,2-GB-Index nach sich, und der fiel
	// mitten in einen Messlauf: fsync 34 ms statt 9, Replay hielt die Sperre
	// sekundenlang. Jetzt: ab 90 % des Budgets je Minute EIN Schritt (rund
	// eine halbe Million Zeilen), so bleibt Vacuum ein Rinnsal. Erst ueber
	// dem Doppelten des Budgets (Rueckstand wie am 11.09.) faellt alles in
	// einem Durchgang.
	txIndexSanftAb   = 0.9
	txIndexNotfallAb = 2.0
)

var (
	txIndexPruneOnce sync.Once
	txIndexGeloescht atomic.Int64
	txIndexLaeufe    atomic.Int64
	txIndexLetzteMB  atomic.Int64
	txIndexZeilen    atomic.Int64
	hoehenIndexMu    sync.Mutex // legeHoehenIndexAn: ein Aufbau zur Zeit
)

var errHoehenIndexImBau = errors.New("ein anderer Durchgang baut ihn gerade")

// txIndexBytesJeZeile ist die gemessene Groesse einer Zeile einschliesslich
// ihres Indexanteils: 15 GB auf 51.155.972 Zeilen am 11.09.2026 auf C1.
const txIndexBytesJeZeile int64 = 293

func txIndexBudget() int64 {
	if roh := os.Getenv(txIndexBudgetEnv); roh != "" {
		if n, err := strconv.ParseInt(roh, 10, 64); err == nil && n > 0 {
			return n
		}
	}
	return txIndexMaxBytesVorgabe
}

// starteTxIndexPrune haelt chain_tx_block_index in seinem Budget.
func (cs *ChainState) starteTxIndexPrune() {
	if cs.db == nil {
		return
	}
	txIndexPruneOnce.Do(func() {
		fmt.Printf("[TX-INDEX] Begrenzung aktiv: chain_tx_block_index wird auf %d MB gehalten (aelteste zuerst)\n",
			txIndexBudget()>>20)
		SafeGoroutine("txIndexPrune", func() {
			t := time.NewTicker(txIndexPruneIntervall)
			defer t.Stop()
			cs.pruneTxIndex()
			for range t.C {
				SafeCall("txIndexPrune", func() {
					cs.pruneTxIndex()
				})
			}
		})
	})
}

func (cs *ChainState) pruneTxIndex() {
	if cs.db == nil {
		return
	}
	// Auf einer frischen Datenbank legt erst der erste Eintrag die Tabelle
	// an -- bis dahin scheiterte hier der Index ("Begrenzung greift nicht")
	// und Postgres protokollierte einen ERROR. Einmalig, idempotent.
	cs.ensureTxBlockIndexTable()
	budget := txIndexBudget()
	txIndexLaeufe.Add(1)
	// Ohne den Hoehenindex ist jedes Loeschen ein Scan ueber die ganze
	// Tabelle. Lieber gar nicht kuerzen als in ein Zeitlimit laufen und
	// dabei "0 entfernt" melden -- genau diese stille Null hat den Fehler
	// am 11.09.2026 einen Durchgang lang verdeckt.
	da, err := cs.hoehenIndexDa()
	if err != nil {
		fmt.Printf("[TX-INDEX] ⚠ Hoehenindex nicht nachsehbar, Begrenzung greift diesen Durchgang nicht: %v\n", err)
		return
	}
	if !da {
		if err := cs.legeHoehenIndexAn(); err != nil {
			fmt.Printf("[TX-INDEX] ⚠ Hoehenindex fehlt und liess sich nicht anlegen, Begrenzung greift nicht: %v\n", err)
			return
		}
	}
	// DIE SCHAETZUNG EINMAL LESEN UND DANN FORTSCHREIBEN.
	//
	// Der erste Anlauf las reltuples in jedem Schleifendurchgang neu -- und
	// reltuples aendert sich durch ein DELETE nicht, sondern erst, wenn
	// ANALYZE oder Autovacuum die Statistik nachfuehren. Die Schleife sah
	// darum nach jedem Loeschen weiterhin den alten Stand und loeschte weiter.
	// Ergebnis am 11.09.2026: aus 49.366.584 Zeilen wurden 95.357 statt der
	// rund sieben Millionen, die ins Budget gepasst haetten. Nicht gefaehrlich
	// -- der Index ist kein Konsens --, aber eben auch nicht das, was hier
	// steht. Die tatsaechlich geloeschte Zeilenzahl kennt der DELETE selbst;
	// damit laesst sich die Schaetzung waehrend des Durchgangs fortschreiben.
	zeilen, err := cs.zeilenSchaetzung()
	if err != nil {
		fmt.Printf("[TX-INDEX] ⚠ Groesse nicht messbar, Begrenzung greift diesen Durchgang nicht: %v\n", err)
		return
	}
	// Gedeckelt, damit ein entgleister Zustand hier nicht endlos dreht; was
	// uebrig bleibt, holt der naechste Durchgang.
	schritte := 200
	if lebend := zeilen * txIndexBytesJeZeile; float64(lebend) <= txIndexNotfallAb*float64(budget) {
		schritte = 1 // im Band: ein Schritt je Minute
	}
	for i := 0; i < schritte; i++ {
		lebend := zeilen * txIndexBytesJeZeile
		txIndexLetzteMB.Store(lebend >> 20)
		txIndexZeilen.Store(zeilen)
		if float64(lebend) <= txIndexSanftAb*float64(budget) {
			return
		}
		// UEBER DIE HOEHE LOESCHEN, nicht ueber eine sortierte Auswahl.
		//
		// Der erste Entwurf holte die aeltesten ctids per ORDER BY. Ohne Index
		// auf block_height ist das ein Scan ueber die ganze Tabelle -- bei 49
		// Millionen Zeilen lief er ins statement_timeout, entfernte nichts,
		// und die Begrenzung meldete brav "0 entfernt", waehrend die Tabelle
		// bei 13,8 GB stand. Der Index kommt jetzt aus tx_block_index.go; die
		// Bedingung unten kann ihn nutzen, eine ctid-Auswahl koennte es nicht.
		var grenze int64
		if err := cs.db.QueryRow(
			`SELECT COALESCE(min(block_height),0) + $1 FROM chain_tx_block_index`, txIndexHoehenSchritt,
		).Scan(&grenze); err != nil {
			fmt.Printf("[TX-INDEX] ⚠ untere Hoehe nicht lesbar: %v\n", err)
			return
		}
		// Auf eigener Verbindung ohne Zeitlimit: eine halbe Million Zeilen
		// brauchen laenger als fuenf Sekunden. Gesperrt werden dabei nur die
		// alten Zeilen selbst -- niemand schreibt dorthin, neue Eintraege
		// entstehen am oberen Ende. Die Blockannahme merkt davon nichts.
		res, err := cs.langeAnweisung(
			`DELETE FROM chain_tx_block_index WHERE block_height < $1`, grenze)
		if err != nil {
			fmt.Printf("[TX-INDEX] ⚠ konnte nicht kuerzen (bleibt uebergross bis zum naechsten Durchgang): %v\n", err)
			return
		}
		n, _ := res.RowsAffected()
		if n == 0 {
			return
		}
		txIndexGeloescht.Add(n)
		zeilen -= n
		if zeilen < 0 {
			zeilen = 0
		}
		// Die Statistik nachfuehren, damit der NAECHSTE Durchgang nicht wieder
		// mit einem veralteten reltuples anfaengt. Innerhalb dieses Durchgangs
		// traegt die Fortschreibung oben; ueber Durchgaenge hinweg braucht es
		// den echten Wert.
		if _, err := cs.langeAnweisung(`ANALYZE chain_tx_block_index`); err != nil {
			fmt.Printf("[TX-INDEX] ⚠ ANALYZE fehlgeschlagen, naechster Durchgang misst evtl. veraltet: %v\n", err)
		}
		// Luft holen. Der Rueckstand vom 11.09.2026 sind ueber 40 Millionen
		// Zeilen; ohne Pause laufen Loeschvorgaenge dieser Groesse dicht an
		// dicht, und Postgres bedient dann vor allem Autovacuum statt der
		// Kette. Die Begrenzung hat es nicht eilig -- sie muss nur schneller
		// sein als das Wachstum.
		time.Sleep(3 * time.Second)
		fmt.Printf("[TX-INDEX] %d Zeilen entfernt (%d MB lebend, Budget %d MB)\n", n, lebend>>20, budget>>20)
	}
}

// TxIndexPruneStand meldet, ob die Begrenzung greift.
func TxIndexPruneStand() map[string]interface{} {
	return map[string]interface{}{
		"bedeutung": "chain_tx_block_index beantwortet nur eth_getTransactionByHash und hat mit " +
			"Konsens nichts zu tun; beide Aufrufer behandeln einen fehlenden Eintrag schon heute " +
			"als unkritisch. Ohne Begrenzung wuchs sie unbegrenzt -- am 09.09.2026 auf 13 GB " +
			"gemessen, am 11.09. standen beide Boxen mit voller Platte.",
		"budget_mb":       txIndexBudget() >> 20,
		"lebend_mb":       txIndexLetzteMB.Load(),
		"zeilen":          txIndexZeilen.Load(),
		"zeilen_entfernt": txIndexGeloescht.Load(),
		"laeufe":          txIndexLaeufe.Load(),
	}
}

// hoehenIndexDa sagt, ob es den Index auf block_height gibt und er gueltig ist.
// Ein abgebrochener Aufbau laesst einen ungueltigen zurueck, den keine Abfrage
// benutzt; er zaehlt nicht.
func (cs *ChainState) hoehenIndexDa() (da bool, err error) {
	err = cs.db.QueryRow(`SELECT EXISTS (SELECT 1 FROM pg_index
		WHERE indexrelid = to_regclass('idx_tx_block_index_hoehe') AND indisvalid)`).Scan(&da)
	return da, err
}

// legeHoehenIndexAn baut den Index, ohne die Blockannahme anzuhalten.
//
// CONCURRENTLY, weil ein gewoehnliches CREATE INDEX die Tabelle fuer die
// Dauer des Aufbaus gegen Schreibzugriffe sperrt. Diese Tabelle wird bei
// JEDEM angenommenen Block beschrieben -- eine Sperre von Minuten waere ein
// Stillstand der Hoehe von Minuten. CONCURRENTLY laeuft dafuer nicht in einer
// Transaktion, weshalb hier eine eigene Verbindung noetig ist statt des
// bewaehrten SET LOCAL aus snapshot.go.
//
// Schlaegt der Aufbau fehl, bleibt in Postgres ein ungueltiger Index zurueck,
// den ein zweiter Versuch nicht ueberschreiben wuerde; darum vorher raeumen,
// auch das CONCURRENTLY: Ein gewoehnliches DROP INDEX wartete auf jeden, der
// die Tabelle liest, etwa eine Sicherung, und hielte solange alle auf, die
// nach ihm kommen.
//
// Einer zur Zeit: Ein Index im Aufbau ist noch ungueltig. Ein zweiter
// Durchgang (pruneTxIndex laeuft jede Minute und dazu, wenn die Platte knapp
// wird) raeumte ihn weg, und Postgres braeche einen der beiden mit "deadlock
// detected" ab. Der zweite wartet nicht, sondern bekommt errHoehenIndexImBau:
// Nach ihm kommt im Notfall noch die Kuerzung der Transaktionspakete.
func (cs *ChainState) legeHoehenIndexAn() error {
	if !hoehenIndexMu.TryLock() {
		return errHoehenIndexImBau
	}
	defer hoehenIndexMu.Unlock()
	if da, err := cs.hoehenIndexDa(); err != nil || da {
		return err // inzwischen gebaut
	}
	fmt.Println("[TX-INDEX] lege Hoehenindex an (im Hintergrund, ohne Schreibsperre) ...")
	start := time.Now()
	if _, err := cs.langeAnweisung(`DROP INDEX CONCURRENTLY IF EXISTS idx_tx_block_index_hoehe`); err != nil {
		return err
	}
	if _, err := cs.langeAnweisung(
		`CREATE INDEX CONCURRENTLY idx_tx_block_index_hoehe ON chain_tx_block_index (block_height)`,
	); err != nil {
		return err
	}
	fmt.Printf("[TX-INDEX] Hoehenindex steht nach %s\n", time.Since(start).Round(time.Second))
	return nil
}

// langeAnweisung fuehrt eine Anweisung aus, die laenger als das globale
// statement_timeout von fuenf Sekunden braucht.
//
// Auf einer EIGENEN Verbindung: ein SET auf cs.db traefe irgendeine
// Verbindung aus dem Vorrat, und die naechste Anweisung liefe wieder mit
// Zeitlimit. Die harte Obergrenze kommt stattdessen vom Kontext -- ohne sie
// koennte eine entgleiste Anweisung hier ewig laufen. Vor der Rueckgabe in den
// Vorrat gilt das Zeitlimit wieder; sonst liefe jede spaetere Abfrage auf
// dieser Verbindung ohne.
func (cs *ChainState) langeAnweisung(sql string, args ...interface{}) (sql2.Result, error) {
	ctx, abbruch := context.WithTimeout(context.Background(), 20*time.Minute)
	defer abbruch()
	conn, err := cs.db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, `SET statement_timeout = 0`); err != nil {
		return nil, err
	}
	defer conn.ExecContext(ctx, `RESET statement_timeout`) // nach Ablauf von ctx verwirft lib/pq die Verbindung selbst
	return conn.ExecContext(ctx, sql, args...)
}

// zeilenSchaetzung liefert die Zeilenzahl von chain_tx_block_index.
//
// ZEILEN ZAEHLEN, NICHT BYTES SUMMIEREN. Der erste Entwurf summierte
// pg_column_size ueber alle Zeilen -- die Abfrage, die chain_tx_batches
// benutzt. Dort sind es ein paar tausend Zeilen; hier waren es am 11.09.2026
// 51.155.972. Der Scan lief in das statement_timeout von fuenf Sekunden, der
// Fehler wurde still verschluckt, und die Begrenzung meldete 0 MB bei 15 GB
// Tabelle. Ein Zaehler, der bei einem Fehler eine Null meldet, ist schlimmer
// als keiner: er sagt "alles in Ordnung".
//
// Zeilen zaehlen ist hier auch sachlich richtiger. Der Kommentar in
// tx_batch_prune.go verwirft eine Zeilengrenze, weil DORT die Zeilengroesse um
// drei Groessenordnungen schwankt (ein Rumpf kann 620 KB haben). Diese Tabelle
// hat feste Spalten -- zwei Hashes, eine Hoehe, ein Index -- und damit eine
// nahezu konstante Zeilengroesse: gemessen 15 GB auf 51.155.972 Zeilen, also
// rund 293 Byte einschliesslich Indexanteil.
//
// reltuples, NICHT count(*). Auch count(*) ist in Postgres ein vollstaendiger
// Tabellenscan und liefe bei 51 Millionen Zeilen in dasselbe Zeitlimit. Der
// Preis dafuer steht im Aufrufer: reltuples folgt einem DELETE nicht, sondern
// erst dem naechsten ANALYZE.
func (cs *ChainState) zeilenSchaetzung() (int64, error) {
	var zeilen int64
	err := cs.db.QueryRow(
		`SELECT GREATEST(reltuples::bigint, 0) FROM pg_class WHERE relname = 'chain_tx_block_index'`,
	).Scan(&zeilen)
	return zeilen, err
}
