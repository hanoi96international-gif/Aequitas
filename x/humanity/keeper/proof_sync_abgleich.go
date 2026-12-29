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
// anderen Knoten lief oder ohne brauchbaren Hash kam (bio_hashes, Nullifier);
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

	"github.com/lib/pq"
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
	// proofAbgleichSeite: so viele Zeilen von bio_hashes auf einmal.
	proofAbgleichSeite = 500
	// proofAbgleichFrist begrenzt jede Abfrage des Abgleichs.
	proofAbgleichFrist = 30 * time.Second
)

// proofAbgleichLage: was die Schleife der Warteschlange zwischen ihren Runden
// behaelt. Nur sie liest und schreibt es; ein Neustart beginnt von vorn.
type proofAbgleichLage struct {
	zuletzt      time.Time // Ende des letzten Durchgangs
	bekannt      int       // so viele Menschen kannte der Proof-Server damals
	versuche     int       // Durchgaenge nacheinander, die die Luecke nicht schlossen
	nachgetragen bool      // proofNullifierNachtragen ist gelaufen
}

// pause: so lange ruht der Abgleich nach dem letzten Durchgang.
func (l *proofAbgleichLage) pause() time.Duration {
	return proofAbgleichAbstand << min(max(l.versuche-1, 0), proofAbgleichVerdoppeln)
}

// proofSyncForm: Schluessel, die sich melden lassen: der keccak256, den
// /store-bio annimmt, oder der rohe dezimale Hash (proofSyncSchluessel). Gilt
// in Go und als Muster in Postgres.
const proofSyncForm = `^(0x[0-9a-fA-F]{64}|[0-9]{1,78})$`

var proofSyncMeldbar = regexp.MustCompile(proofSyncForm)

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

// proofNullifierNachtragen ergaenzt den Nullifier in den Zeilen von bio_hashes,
// denen er fehlt. Dort sagt nur die Wallet, wer gemeint ist: der Mensch, den die
// Kette heute unter ihr fuehrt, mit seiner juengsten Zeile. Hat ein Umzug die
// Wallet verlassen oder bezogen, ist das nicht sicher. Solche Zeilen bekommen
// einen leeren Nullifier und bleiben damit fuer immer ohne Menschen, auch wenn
// das Umzugsregister den Umzug spaeter vergisst (umzugErledigtHalten). Einmal je
// Prozess: Neue Zeilen bringen ihren Nullifier mit (SaveBioHash).
func (a *APIServer) proofNullifierNachtragen() {
	if a.state == nil || a.state.db == nil || a.proofAbgleich.nachgetragen {
		return
	}
	umgezogen := []string{}
	for _, u := range a.state.umzugRegisterJetzt().Erledigt {
		umgezogen = append(umgezogen, u.Alt, u.Neu)
	}
	ctx, abbruch := context.WithTimeout(context.Background(), proofAbgleichFrist)
	defer abbruch()
	_, err := a.state.db.ExecContext(ctx,
		`UPDATE bio_hashes SET nullifier = '' WHERE nullifier IS NULL AND lower(wallet_address) = ANY($1)`, pq.Array(umgezogen))
	if err == nil {
		_, err = a.state.db.ExecContext(ctx,
			`UPDATE bio_hashes b SET nullifier = n.nullifier FROM nullifiers n
			 WHERE b.nullifier IS NULL AND lower(n.wallet_address) = lower(b.wallet_address)
			   AND NOT EXISTS (SELECT 1 FROM bio_hashes x WHERE lower(x.wallet_address) = lower(b.wallet_address)
			                   AND (x.nullifier IS NOT NULL OR (x.created_at, x.hash) > (b.created_at, b.hash)))`)
	}
	if err != nil {
		fmt.Printf("[PROOF-ABGLEICH] Nullifier nachtragen: %v\n", err)
		return
	}
	a.proofAbgleich.nachgetragen = true
}

// proofServerRunde: was die Schleife der Warteschlange je Runde tut. Eine Panik
// in einem Schritt haelt die anderen nicht auf.
func (a *APIServer) proofServerRunde() {
	SafeCall("proofNullifierNachtragen", a.proofNullifierNachtragen)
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

// proofSyncNachreihen legt fuer jeden Menschen der Kette, dessen Hash in
// bio_hashes steht, eine faellige Zeile in proof_server_sync_queue an, wenn
// dort noch keine ist. Zeilen, deren Nullifier die Kette nicht kennt (etwa aus
// der Zeit vor einem neuen Genesis), bleiben draussen, ebenso Menschen, deren
// Wallet dieser Knoten nicht kennt (errNullifierOhneWallet), und Schluessel, die
// der Proof-Server nie annimmt (proofSyncForm). Welche Wallet gemeldet wird,
// entscheidet erst die Meldung (LoadProofServerSyncQueue).
func (cs *ChainState) proofSyncNachreihen() (neu int, err error) {
	for ab := ""; ; {
		ctx, abbruch := context.WithTimeout(context.Background(), proofAbgleichFrist)
		var gelesen, dazu int
		err := cs.db.QueryRowContext(ctx,
			`WITH seite AS (
			   SELECT b.hash, n.wallet_address FROM bio_hashes b JOIN nullifiers n ON n.nullifier = b.nullifier
			   WHERE b.hash > $1 AND lower(n.wallet_address) NOT IN ('', $4) ORDER BY b.hash LIMIT $2
			 ), dazu AS (
			   INSERT INTO proof_server_sync_queue (bio_hash_key, wallet_address, last_error)
			   SELECT hash, wallet_address, 'Abgleich' FROM seite WHERE hash ~ $3
			   ON CONFLICT (bio_hash_key) DO NOTHING RETURNING 1
			 )
			 SELECT (SELECT COUNT(*) FROM seite), COALESCE((SELECT MAX(hash) FROM seite), ''), (SELECT COUNT(*) FROM dazu)`,
			ab, proofAbgleichSeite, proofSyncForm, snapshotNullifierPlatzhalter).Scan(&gelesen, &ab, &dazu)
		abbruch()
		if err != nil {
			return neu, fmt.Errorf("einreihen: %w", err)
		}
		neu += dazu
		if gelesen < proofAbgleichSeite {
			return neu, nil
		}
	}
}
