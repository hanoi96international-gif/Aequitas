package keeper

// Der Proof-Server soll jeden Menschen kennen, den dieser Knoten registriert
// hat (Nr. 228).
//
// Die Meldung nach einer Registrierung (notifyProofServerWithRetryQueue) und
// ihre Warteschlange reichen dafuer nicht: Endet der Prozess zwischen
// Registrierung und Meldung, fehlte die Konfiguration oder verliert der
// Proof-Server seine Datenbank, steht der Mensch in keiner Warteschlange. Der
// Abgleich vergleicht deshalb die Zahlen; kennt der Proof-Server weniger
// Menschen als die Kette, meldet der Knoten seine Menschen noch einmal.
//
// Was der Abgleich nicht sieht: Menschen, deren Registrierung ueber einen
// anderen Knoten lief oder ohne Hash kam (sie stehen nicht in bio_hashes);
// Fehlende, wenn der Proof-Server dafuer fremde Eintraege zaehlt, etwa aus
// einer frueheren Kette; und bei mehreren Proof-Servern alle ausser dem
// ersten, der antwortet. Die Kette weist eine Doppelregistrierung in jedem
// Fall selbst ab (Nullifier).

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"
)

const (
	// proofSyncFrist: so lange wartet eine Meldung an /store-bio hoechstens.
	// Der Proof-Server fragt vorher selbst die Kette (bis 8 s).
	proofSyncFrist = 30 * time.Second
	// proofSyncRundeHoechstens: danach beginnt eine Runde der Warteschlange
	// keine neue Meldung mehr. So haelt ein stummer Proof-Server die Schleife
	// nicht laenger auf als bis zu ihrer naechsten Runde.
	proofSyncRundeHoechstens = 4 * time.Minute
	// proofAbgleichAbstand: so lange ruht der Abgleich nach einem Durchgang.
	// Schliesst ein Durchgang die Luecke nicht, verdoppelt sich der Abstand,
	// hoechstens proofAbgleichVerdoppeln-mal (16 Tage).
	proofAbgleichAbstand    = 24 * time.Hour
	proofAbgleichVerdoppeln = 4
	// umzugFesthaltenNach: So alt ist ein Umzug, wenn bio_hashes ihn
	// uebernimmt. Vorher steht er im Umzugsregister (umzugErledigtHalten),
	// und ein zurueckgenommener Block kann ihn dort noch streichen.
	umzugFesthaltenNach int64 = 180 * 86400
	// proofAbgleichSeite: so viele Zeilen von bio_hashes auf einmal.
	proofAbgleichSeite = 500
	// proofAbgleichFrist begrenzt jede Abfrage des Abgleichs.
	proofAbgleichFrist = 30 * time.Second
)

// proofAbgleichLage: was die Schleife der Warteschlange zwischen ihren Runden
// behaelt. Nur sie liest und schreibt es; ein Neustart beginnt von vorn.
type proofAbgleichLage struct {
	zuletzt  time.Time // Ende des letzten Durchgangs
	bekannt  int       // so viele Menschen kannte der Proof-Server damals
	versuche int       // Durchgaenge nacheinander, die die Luecke nicht schlossen
	festBis  int64     // Umzuege bis zu dieser Zeit stehen in bio_hashes
}

// pause: so lange ruht der Abgleich nach dem letzten Durchgang.
func (l *proofAbgleichLage) pause() time.Duration {
	return proofAbgleichAbstand << min(max(l.versuche-1, 0), proofAbgleichVerdoppeln)
}

// proofSyncForm: die einzige Form, die /store-bio annimmt.
var proofSyncForm = regexp.MustCompile(`^0x[0-9a-fA-F]{64}$`)

// proofSyncSchluessel: der Schluessel in der Form, die /store-bio annimmt.
// Schickte die App nur den rohen Hash (bio_hash, dezimal), steht der in der
// Warteschlange; der Proof-Server nimmt nur keccak256.
func proofSyncSchluessel(k string) string {
	if strings.HasPrefix(k, "0x") {
		return k
	}
	if h, err := computeBioHashKeyFromBioHash(k); err == nil {
		return h
	}
	return k
}

// proofSyncWallet: die Wallet, unter der der Mensch heute gefuehrt wird, der
// zur Zeit seit unter w stand. Nach einem Umzug ist w kein Mensch mehr, und
// der Proof-Server wiese die Meldung ab. Umzuege vor seit gehoeren zu jemand
// anderem, der w frueher hatte. Erledigt ist nach Zeit sortiert.
func (cs *ChainState) proofSyncWallet(w string, seit int64) string {
	w = strings.ToLower(w)
	for _, u := range cs.umzugRegisterJetzt().Erledigt {
		if u.Alt == w && u.Am >= seit {
			w, seit = u.Neu, u.Am
		}
	}
	return w
}

// proofUmzuegeFesthalten schreibt Umzuege, die aelter als umzugFesthaltenNach
// sind, in bio_hashes fort: Dort stehen danach die neue Wallet und die Zeit
// des Umzugs. Das Umzugsregister vergisst sie spaeter, und dann gaelte die
// alte Wallet, die inzwischen einem anderen Menschen gehoeren kann. Eine
// Zeile, die juenger als der Umzug ist, gehoert schon diesem anderen; darum
// aendert ein zweiter Lauf nichts. Laeuft nur in der Schleife der
// Warteschlange.
func (a *APIServer) proofUmzuegeFesthalten() {
	if a.state == nil || a.state.db == nil {
		return
	}
	bis := time.Now().Unix() - umzugFesthaltenNach
	for _, u := range a.state.umzugRegisterJetzt().Erledigt {
		if u.Am <= a.proofAbgleich.festBis {
			continue
		}
		if u.Am > bis {
			break
		}
		ctx, abbruch := context.WithTimeout(context.Background(), proofAbgleichFrist)
		_, err := a.state.db.ExecContext(ctx,
			`UPDATE bio_hashes SET wallet_address = $1, created_at = to_timestamp($2::bigint)::timestamp
			 WHERE lower(wallet_address) = $3 AND created_at <= to_timestamp($2::bigint)::timestamp`, u.Neu, u.Am, u.Alt)
		abbruch()
		if err != nil {
			fmt.Printf("[PROOF-ABGLEICH] Umzug festhalten: %v\n", err)
			return
		}
	}
	a.proofAbgleich.festBis = bis
}

// proofServerRunde: was die Schleife der Warteschlange je Runde tut.
func (a *APIServer) proofServerRunde() {
	SafeCall("proofUmzuegeFesthalten", a.proofUmzuegeFesthalten)
	SafeCall("proofServerAbgleich", a.proofServerAbgleich)
	SafeCall("RetryProofServerSyncQueue", func() { RetryProofServerSyncQueue(a.state) })
}

// proofServerAbgleich reiht die Menschen neu ein, die dieser Knoten
// registriert hat, wenn der Proof-Server weniger kennt, als die Kette zaehlt.
// Antwortet er nicht oder ohne Zahl, geschieht nichts. Nach einem Durchgang
// ruht der Abgleich (pause), nach einem Lesefehler nicht: Dann kommt er in der
// naechsten Runde wieder. Kennt der Proof-Server weniger Menschen als beim
// letzten Durchgang, hat er welche verloren, und der kurze Abstand gilt
// wieder. Laeuft nur in der Schleife der Warteschlange.
func (a *APIServer) proofServerAbgleich() {
	if a.state == nil || a.state.db == nil || !proofSyncKonfiguriert() {
		return
	}
	lage := &a.proofAbgleich
	a.proofStatusMu.RLock()
	bekannt, ok := a.proofServerStatus["bio_hash_count"].(float64)
	a.proofStatusMu.RUnlock()
	if !ok {
		return
	}
	ctx, abbruch := context.WithTimeout(context.Background(), proofAbgleichFrist)
	defer abbruch()
	menschen, err := a.state.CountChainNullifiers(ctx)
	if err != nil {
		fmt.Printf("[PROOF-ABGLEICH] %v\n", err)
		return
	}
	if int(bekannt) >= menschen || int(bekannt) < lage.bekannt {
		lage.versuche = 0
	}
	if int(bekannt) >= menschen || time.Since(lage.zuletzt) < lage.pause() {
		return
	}
	neu, err := a.state.proofSyncNachreihen()
	if err != nil {
		fmt.Printf("[PROOF-ABGLEICH] abgebrochen nach %d: %v\n", neu, err)
		return
	}
	lage.zuletzt, lage.bekannt = time.Now(), int(bekannt)
	lage.versuche++
	fmt.Printf("[PROOF-ABGLEICH] Proof-Server kennt %d von %d Menschen, %d neu eingereiht, naechster Durchgang fruehestens in %s\n",
		int(bekannt), menschen, neu, lage.pause())
}

// proofSyncNachreihen legt fuer jeden Eintrag in bio_hashes, dessen Mensch
// heute auf der Kette steht, eine faellige Zeile in proof_server_sync_queue an,
// wenn dort noch keine ist. Eintraege ohne Menschen (etwa aus der Zeit vor
// einem neuen Genesis) bleiben draussen, ebenso Schluessel, die der
// Proof-Server nie annimmt. Welche Wallet gemeldet wird, entscheidet erst die
// Meldung (LoadProofServerSyncQueue).
func (cs *ChainState) proofSyncNachreihen() (neu int, err error) {
	for ab := ""; ; {
		seite, err := cs.proofSyncSeite(ab)
		if err != nil {
			return neu, err
		}
		for _, e := range seite {
			ab = e.BioHashKey
			if !proofSyncForm.MatchString(proofSyncSchluessel(e.BioHashKey)) {
				fmt.Printf("[PROOF-ABGLEICH] Ein Eintrag von %s hat keinen gueltigen Schluessel\n", kurzAdresse(e.Wallet))
				continue
			}
			mensch, err := cs.istMenschGelesen(cs.proofSyncWallet(e.Wallet, e.Seit))
			if err != nil {
				return neu, fmt.Errorf("Konto lesen: %w", err)
			}
			if !mensch {
				continue
			}
			ctx, abbruch := context.WithTimeout(context.Background(), proofAbgleichFrist)
			res, err := cs.db.ExecContext(ctx,
				`INSERT INTO proof_server_sync_queue (bio_hash_key, wallet_address, last_error)
				 VALUES ($1, $2, 'Abgleich') ON CONFLICT (bio_hash_key) DO NOTHING`, e.BioHashKey, e.Wallet)
			abbruch()
			if err != nil {
				return neu, fmt.Errorf("einreihen: %w", err)
			}
			if n, _ := res.RowsAffected(); n > 0 {
				neu++
			}
		}
		if len(seite) < proofAbgleichSeite {
			return neu, nil
		}
	}
}

// proofSyncSeite: die naechsten Zeilen von bio_hashes nach dem Schluessel ab.
func (cs *ChainState) proofSyncSeite(ab string) ([]proofServerSyncQueueEntry, error) {
	ctx, abbruch := context.WithTimeout(context.Background(), proofAbgleichFrist)
	defer abbruch()
	rows, err := cs.db.QueryContext(ctx,
		`SELECT hash, wallet_address, COALESCE(EXTRACT(EPOCH FROM created_at AT TIME ZONE current_setting('TimeZone')), 0)::bigint
		 FROM bio_hashes WHERE hash > $1 ORDER BY hash LIMIT $2`, ab, proofAbgleichSeite)
	if err != nil {
		return nil, fmt.Errorf("bio_hashes lesen: %w", err)
	}
	defer rows.Close()
	var seite []proofServerSyncQueueEntry
	for rows.Next() {
		var e proofServerSyncQueueEntry
		if err := rows.Scan(&e.BioHashKey, &e.Wallet, &e.Seit); err != nil {
			return nil, fmt.Errorf("bio_hashes lesen: %w", err)
		}
		seite = append(seite, e)
	}
	return seite, rows.Err()
}
