package keeper

// Der Proof-Server kennt jeden Menschen, den dieser Knoten registriert hat
// (Nr. 228).
//
// Die Meldung nach einer Registrierung (notifyProofServerWithRetryQueue) und
// ihre Warteschlange reichen dafuer nicht: Endet der Prozess zwischen
// Registrierung und Meldung, fehlte die Konfiguration oder verliert der
// Proof-Server seine Datenbank, steht der Mensch in keiner Warteschlange. Der
// Abgleich vergleicht deshalb die Zahlen und reiht Fehlende neu ein.

import (
	"context"
	"fmt"
	"strings"
	"time"
)

const (
	// proofSyncFrist: so lange wartet eine Meldung an /store-bio hoechstens.
	// Der Proof-Server fragt vorher selbst die Kette (bis 8 s).
	proofSyncFrist = 30 * time.Second
	// proofAbgleichAbstand: so lange ruht der Abgleich nach einem Durchgang.
	proofAbgleichAbstand = 24 * time.Hour
	// proofAbgleichSeite: so viele Zeilen von bio_hashes auf einmal.
	proofAbgleichSeite = 500
	// proofAbgleichFrist begrenzt jede Abfrage des Abgleichs.
	proofAbgleichFrist = 30 * time.Second
)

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

// proofServerAbgleich reiht die Menschen neu ein, die dieser Knoten
// registriert hat, wenn der Proof-Server weniger kennt, als die Kette zaehlt.
// Antwortet er nicht oder ohne Zahl, geschieht nichts. Laeuft nur in der
// Schleife der Warteschlange.
func (a *APIServer) proofServerAbgleich() {
	if a.state == nil || a.state.db == nil || !proofSyncKonfiguriert() || time.Now().Before(a.proofAbgleichAb) {
		return
	}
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
	if int(bekannt) >= menschen {
		return
	}
	neu, err := a.state.proofSyncNachreihen()
	if err != nil {
		fmt.Printf("[PROOF-ABGLEICH] abgebrochen nach %d: %v\n", neu, err)
		return
	}
	a.proofAbgleichAb = time.Now().Add(proofAbgleichAbstand)
	fmt.Printf("[PROOF-ABGLEICH] Proof-Server kennt %d von %d Menschen, %d neu eingereiht\n", int(bekannt), menschen, neu)
}

// proofSyncNachreihen legt fuer jeden Eintrag in bio_hashes, dessen Mensch
// heute auf der Kette steht, eine faellige Zeile in proof_server_sync_queue an,
// wenn dort noch keine ist. Eintraege ohne Menschen (etwa aus der Zeit vor
// einem neuen Genesis) bleiben draussen.
func (cs *ChainState) proofSyncNachreihen() (neu int, err error) {
	for ab := ""; ; {
		seite, err := cs.proofSyncSeite(ab)
		if err != nil {
			return neu, err
		}
		for _, e := range seite {
			ab = e.BioHashKey
			w := cs.proofSyncWallet(e.Wallet, e.Seit)
			mensch, err := cs.istMenschGelesen(w)
			if err != nil {
				return neu, fmt.Errorf("Konto lesen: %w", err)
			}
			if !mensch {
				continue
			}
			ctx, abbruch := context.WithTimeout(context.Background(), proofAbgleichFrist)
			res, err := cs.db.ExecContext(ctx,
				`INSERT INTO proof_server_sync_queue (bio_hash_key, wallet_address, last_error)
				 VALUES ($1, $2, 'Abgleich') ON CONFLICT (bio_hash_key) DO NOTHING`, e.BioHashKey, w)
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
