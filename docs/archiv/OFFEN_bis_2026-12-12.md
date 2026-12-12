# Offen – Übergabe (Stand 08.10.2026)

> **Seit dem 02.12.2026 nur noch die Liste bekannter Fehler im Code.** Gültig
> sind die Abschnitte „Code – danach“, „Audit 14.11.2026 – Stand“ und
> „Ratenbegrenzung – bekannte Lücken“. Bei jedem Punkt steht dazu, ob er erledigt
> ist. Die Übergabe (`docs/SITZUNG_UEBERGABE.md`) sagt, woran gerade gearbeitet
> wird. Der Abschnitt „Betrieb – bei dir“ ist überholt: Was nur der Betreiber
> tun kann, steht in `docs/BETREIBER_LISTE.md`.

## Sichtung vom 02.12.2026: was davon heute wirkt

Erste Sichtung nach dem Auftrag des Betreibers („Alle Fehler müssen behoben
werden“). Grundlage sind die Einträge unten, Stichproben im Code und der heutige
Betrieb: ein Validator, ein Coordinator, ein Vergleichsdienst. Gruppen:

- **H**: wirkt heute im Einzelbetrieb. Zuerst beheben.
- **M**: wirkt erst mit mehreren Validatoren oder Coordinatoren. Vor
  Betreiberpunkt E1 beheben und in den Prüfauftrag aufnehmen.
- **R**: bewusst hingenommenes Restrisiko, Begründung beim Eintrag.
- **E**: erledigt.
- **B**: Betrieb, steht in `docs/BETREIBER_LISTE.md`.

| Eintrag | Gruppe | Warum |
|---|---|---|
| Code 7b: Sperren ohne `defer` (`sperreOhneDefer`). Am 02.12. 41 Stellen in 29 Funktionen. Die 24 Lesestellen haben seit #716 (Kern 3) ein `defer`. Offen waren danach 17 Schreibstellen in 15 Funktionen; fünf davon haben seit #718 (Schreibsperren, Teil 1, `4e993238`) ein `defer`; es bleiben 12 in 10 Funktionen. Dazu, gefunden am 04.12. beim Gegenlesen des Kern-PR „Schreibsperren, Teil 1“ und schon vorher da: `shardedAccounts.Range` ruft den Rückruf unter der Sperre eines Shards und gibt sie ohne `defer` frei, und die Sperrprüfung (`gepruefteSperre`) erfasst die Shard-Sperren nicht. Bricht der Rückruf ab (in `ExportSnapshot` nur bei einem Konto `nil`), bleibt die Sperre des Shards liegen, auch nach #718 (Prüfung von #718, Hinweis 1; Übergabe, Schritt 3). | **H** | Eine Panik zwischen `Lock` und `Unlock` lässt die Sperre liegen. Der einzige Validator steht dann. Der Wachhund meldet das, heilt es aber nicht. Schreibstellen nicht mit bloßem `defer`, sondern je Stelle geprüft (Plan in der Übergabe). **Erledigt mit #716 (Kern 7):** Die Prüfung erfasst `TryLock`/`TryRLock`; `NeuesteBlockZeit` und die Sperre der Leistungsprobe geben mit `defer` frei. **Teil 2 erledigt mit #727 (`1247cd37`):** zehn der zwölf Schreibstellen. Wo nach einer Panik ein halber Zustand bleiben kann, startet der Knoten unter der Sperre neu (`zustandAendern`; neu `neustartSperre` für Import und Resync mit Datenbank; in `replayTransactions` ein `defer` mit `recover` und `panikNeustart`). Sonst gibt ein `defer` frei, mit Nachweis im PR (`pruneOldDAGBlocks`, `queueOrphan`, `repairUnreplayedBlocks`, `ausduennenEinmal`). Seit #730 (`3e224d9b`, Prüfung von #727, niedrig 1) meldet die Wache auch ein direktes `cs.mu.Unlock()` neben `defer X.beiPanik()`. **Teil 3 erledigt mit #733 (`4fe471c6`):** `AddPeerBlock` mit `dagSperre` (Gegenstück zu `neustartSperre` für `dag.mu`); Panik beim Prüfen gibt frei (Nachweis im PR), Panik beim Einhängen startet unter `dag.mu` und `replayMu` neu. In `sperreOhneDefer` bleibt nur `TryLockAddrs (Try)` (Übergabe, Schritt 3). Die Wache meldet seitdem auch ein freigebendes `defer` nach `defer X.beiPanik()` (Prüfung von #730, niedrig 1). **Nachzug erledigt mit #735 (`7c096660`, Prüfung von #733, N1, H1 bis H3):** Die Wache meldet auch ein freigebendes `defer` *vor* `beiPanik`, außer jeder Weg durch dieses `defer` verlässt die Funktion vorher (Weg ohne Datenbank in `runAtomicWithOutbox`). Seit dem zweiten und dritten Commit von #735 (erste Prüfung von #735, Hinweis 1; Nachprüfung, N1 und H1) steht ein `defer X.beiPanik()` nur direkt nach dem `Lock` einer geprüften Sperre; jedes andere, auch mit Marke oder geklammert, ist ein Fund. Geklammerte Aufrufe zählen wie ungeklammerte. Seit dem vierten Commit (zweite Nachprüfung, N1 und H1) meldet die Wache auch ein `Lock` außerhalb einer Anweisungsliste und ein `X.entsperren()` ohne vorangehendes `defer X.beiPanik()` mit demselben `X`. Seit dem fünften Commit (dritte Nachprüfung, N1 und H1–H3) gilt ein `defer X.Lock()` nur direkt nach `X.Unlock()` mit demselben `X`; die `entsperren`-Regel nimmt nur die drei `beiPanik`-Methoden mit vollem Namen aus, und ihre Grenzen (Stelle im Quelltext, keine Wege) stehen im Kommentar. Seit dem sechsten Commit (vierte Nachprüfung, N1 und H1) gilt die Ausnahme `X.Unlock(); defer X.Lock()` nicht in einer Schleife und nicht in einer Funktion mit `goto`, und jedes `entsperren`, das nicht selbst ohne Argument aufgerufen wird, ist ein Fund. Seit dem siebten Commit (Prüfung von #733, H2) ist jede Sperrmethode (`Lock`, `Unlock`, `RLock`, `RUnlock`, `TryLock`, `TryRLock`), die nicht ohne Argument aufgerufen wird, ein Fund „(Methodenwert)“. Der Fehlalarm bei `…entsperren(); dag.mu.Lock(); defer dag.mu.Unlock()` bleibt bewusst und steht im Kommentar. `IsValidatorSuspended` gibt `cs.penaltyMu` mit `defer` frei, die Wache erfasst `cs.penaltyMu`. **Nachzug erledigt mit #737 (`e3eec2fa`, fünfte Nachprüfung von #735, H1 und H2):** Die Wache meldet `RLocker`, `NewCond`, `sync.Locker` und `sync.Cond`, auch in Signaturen und auf Paketebene, dazu einen Punkt-Import von `sync`; die Kommentare sagen, dass die Regeln nur den Namen vergleichen. Ein eigenes Interface und ein anderer Name (etwa `m := &cs.mu; m.Lock()`) bleiben als Grenze; sie stehen in der Beschreibung von #737 („Nicht hier“), in den Kommentar der Wache kommen sie mit Schritt 4 der Übergabe. Offen als Hinweise: `repairUnreplayedBlocks` hält `dag.replayMu` ohne `defer` um `replayTransactions`, und die Prüfung erfasst `replayMu` nicht (schon vorher so; seit #727 startet eine Panik im Nachspielen den Knoten vorher neu). Ebenso hielte eine Panik in `replayInCanonicalOrder` außerhalb von `replayTransactions` (`AddPeerBlock`) `replayMu` fest (#733, „Nicht hier“; Übergabe, Schritt 2). **Beides erledigt mit #746 (Übergabe, Schritt 2b):** `AddPeerBlock` und `repairUnreplayedBlocks` nehmen `replayMu` mit `nachspielSperre`; verlässt eine Panik oder `runtime.Goexit` die Sperre, startet der Knoten unter ihr neu. Die Wache erfasst `replayMu`. `runtime.Goexit` unter der Sperre behandeln die Stellen verschieden: `neustartSperre`, `dagSperre` mit Neustart und seit #746 `nachspielSperre` starten neu, `zustandAendern` und der `defer` in `replayTransactions` geben frei (Prüfung von #727, Hinweis 1; im Produktivcode ruft niemand unter diesen Sperren `Goexit`; Übergabe, Schritt 9). **Erledigt mit #751 (Übergabe, Schritt 9):** Beide starten jetzt auch bei `runtime.Goexit` unter der Sperre neu. Ein Merker `regulaer` steht nach `fn()` beziehungsweise direkt vor jedem regulären `return` unter `cs.mu`; Tests: `goexit_neustart_test.go`. |
| **Neu 05.12. (#735, „Nicht hier“): Sperrprüfung offen nach einem Ladefehler.** `loadPenaltyCacheLockedCtx` setzt `penaltyCacheLoaded` vor der Abfrage. Nach einem Abfragefehler (seit #735 auch nach einer Panik beim Laden) ist der Zwischenspeicher leer oder teilweise gefüllt (`rows.Err()` wird nicht geprüft), und bis zum nächsten `invalidatePenaltyCache` oder Neustart gilt ein fehlender Validator nicht als gesperrt (erste Prüfung von #735, H2). | **M** | Bewusst so gebaut („fail open, like the old per-call path did“), damit ein Datenbankfehler nicht jeden Peer-Block aufhält. Im Einzelbetrieb kommt kein Block von einem gesperrten Erzeuger. Vor E1 entscheiden, ob die Prüfung abschließen soll (Folgen für den Takt). |
| **Neu 05.12. (beim Vorbereiten des Rests von 7b): Weitere Sperren ohne `defer`.** Die Wache liest nur das Paket `x/humanity/keeper` und erfasst dort nur die Sperren in `gepruefteSperre` (`cs.mu`, `dag.mu`, `state.mu`, `cs.penaltyMu`, seit #745 `replayedMu` und seit #746 `replayMu` nach der Endung; `d.mu`, `w.mu` und `offeneVorbehalteMu` nach dem ganzen Namen). Ein Durchlauf mit `go/parser` über die Go-Pakete des Kerns (ohne Tests) fand in `x/humanity/keeper` 221 Stellen an 76 weiteren Sperren, etwa `dag.replayedMu` (10, darunter `collectUnreplayedAncestors` um eine rekursive Suche), `dag.syncPeerMu` (19), `dag.orphansMu` (10), `dag.softRetryMu` (8). Dazu kommen 5 Stellen an 3 Sperren in `x/humanity/mpc` und 10 an 5 in `x/humanity/wal` (darunter `w.mu` in `wal.go`, eine andere Sperre als `w.mu` in `keeper`); diese Pakete liest die Wache nicht. `cmd/aequitasd`, `bereiche` und `secp` haben keine. Gezählt ist jedes `X.Lock()` und `X.RLock()`, das als eigene Anweisung in einer Anweisungsliste steht und nach dem nicht direkt ein `defer` folgt; in `keeper` ohne die Sperren aus `gepruefteSperre`. Seit #745 (Übergabe, Schritt 2a) gibt `replayedMu` jede Stelle mit `defer` frei, und die Wache erfasst sie; in `keeper` bleiben 211 Stellen an 75 Sperren (gleiche Zählung, 06.12.). Seit #746 (Schritt 2b) erfasst die Wache auch `replayMu` (`ProduceBlock` mit `defer`, `AddPeerBlock` und die Reparatur mit `nachspielSperre`); in `keeper` bleiben 209 Stellen an 74 Sperren. | **H** | Wie 7b: Löst etwas zwischen `Lock` und `Unlock` eine Panik aus, bleibt die Sperre liegen. Viele Stellen setzen nur Felder, dort gibt es keine Panik. Sichten je Sperre: Ruft der Abschnitt Code, der eine Panik auslösen kann, und ist er von außen erreichbar? Dann `defer` oder Neustart unter der Sperre, und die Sperre in die Wache; die Wache liest dann auch `mpc` und `wal`. Übergabe, Schritt 4. |
| **Neu 02.12.:** Beim Nachspielen überspringt `register_human` bei **jedem** Fehler aus `registerHumanMitZeitenLocked`, auch bei Datenbankfehlern. Das Konto im Speicher ist dann schon geändert. | **E** | Andere Arten setzen bei Datenbankfehlern hardFailure. **Erledigt 04.12. (#711, Kern-Commit `626ec7f6`):** Nur „schon registriert“ wird übersprungen. `docs/BLOCK_ANWENDEN_INVARIANTEN.md`, Offen 1. |
| **Neu 02.12.:** Scheitert `restoreFromRollbackLocked`, steht nur `CRITICAL` im Log (Nachspielen und Annehmen) | **E** | Speicher und Datenbank konnten abweichen, der Knoten lief weiter. **Erledigt 04.12. (#712, Kern-Commit `9b2ecdbb`, `7fa78f78`):** Neustart unter der Sperre wie nach einer Panik, der Zustand kommt dann aus der Datenbank. `docs/BLOCK_ANWENDEN_INVARIANTEN.md`, Offen 2. |
| **Neu 03.12. (beim Test zu INFO-8 gefunden):** Scheiterte eine Registrierung nach dem Speichern des Kontos (Nullifier, Ausgang, Commit), rollten Konto und Zeilen zurück, die Zahl der Menschen (`humanCount`) aber nicht. | **E** | `TotalHumans` und `TotalSupply` blieben bis zum Neustart um eins zu hoch. **Erledigt 04.12. (#716, Kern 8):** Schnappschuss und Zurückrollen nehmen `humanCount` mit. |
| **Neu 04.12. (Prüfung von #712, Befund 1, schon vorher vorhanden):** Nach einem Commit, der als gescheitert gemeldet wurde, aber geschah, schreibt das Zurückrollen Löschungen in `chain_accounts` (neue Konten) und Werte in `chain_config` ohne Versionsprüfung zurück. Kontozeilen haben eine. | **H** (niedrig, selten) | Die Datenbank kann einen Mischstand tragen, den der Neustart lädt. Fix: Meldet der Commit einen Fehler, startet der Knoten sofort neu, unter der Sperre und ohne Speicher, Nullifier oder Datenbank anzufassen (`commitOderNeustart`, `atomic_abschluss.go`); der Zustand kommt dann aus der Datenbank. Je ein Kern-PR (Übergabe, Schritt 5): a die Wege unter `cs.mu`, b die Schnellpfade, c Import und Resync, d das Upgrade eines Contracts (Zeile unten). **Teil a erledigt mit #753:** `runAtomicWithOutbox`, `runAtomicDistributionWithOutbox` und `replayTransactions` committen über `commitOderNeustart`. Meldet lib/pq `ErrInFailedTransaction` (eine Anweisung davor war gescheitert und wurde übergangen, etwa in `MarkBlockReplayed`), ist sicher nichts festgeschrieben: Dann rollen die drei zurück und weisen ab wie vor dem Commit, ohne Neustart (`errNichtFestgeschrieben`; Prüfung von #753, H1). Tests: `commit_neustart_test.go`, `commit_nichts_festgeschrieben_test.go`. **Teil b erledigt mit #764:** `transferConcurrent`, `registerHumanConcurrent` und `processTransferBatchConcurrent` committen über `commitOderNeustart`, mit dem Zweig `errNichtFestgeschrieben` wie in a. `schnellpfadFenster` hält das Fenster vom Beginn der Transaktion, bis der Speicher wieder zur Datenbank passt; eine Panik oder `runtime.Goexit` darin startet unter den Sperren neu. Tests: `commit_schnellpfade_test.go`. **Teil c erledigt mit #765:** `ImportSnapshotFromURL` und `wendeResyncSnapshotAn` committen über `commitOderNeustart` (Neustart unter `cs.mu`; nur `errNichtFestgeschrieben` nimmt zurück). Tests: `commit_schnappschuss_test.go`. Offen bleibt d (Zeile unten). |
| **Neu 06.12. (beim Lesen für Schritt 5 der Übergabe, schon vorher da):** Import und Resync (`snapshot.go`) setzten die Untergrenze des WAL erst nach ihrem Commit, in eigenen Schreibvorgängen. Starb der Prozess dazwischen, fehlte sie, und der nächste Start spielte das WAL über den ersetzten Zustand (`wal_seq` reist nicht mit dem Snapshot). | **E** | Nur bei einem Absturz genau dazwischen, nur auf Knoten mit WAL-Datei. **Erledigt 08.12. (#765, Kern):** Die Untergrenze, das Verwerfen der Vermerke und `wal_seq` stehen in der Transaktion des Ersatzes (`walBodenSetzen`, `walVermerkeVerwerfenIn`); lässt sich die WAL-Datei nicht lesen oder die Untergrenze nicht schreiben, wird nichts ersetzt. Tests: `commit_schnappschuss_test.go`. |
| **Neu 06.12. (beim Lesen für Schritt 5 der Übergabe, schon vorher da):** Upgrade eines Contracts (`contract_deploy.go`): Scheitert die Sicherung der Speicherplätze (`LoadAllStorageSlots`), läuft das Upgrade mit einer Warnung weiter und löscht den Speicher. Scheitert danach ein Schritt, hat `restoreOnFailure` nichts zum Zurückschreiben. Fehler beim Zurückschreiben (`SaveContract`, `SaveStorageSlot`) übergeht es, der Knoten läuft weiter. | **H** (niedrig, nur V7) | Läuft nur beim Start einer V7-Kette mit neuem Contract-Code, also nur durch den Betreiber. Die Live-Kette ist V8 (`genesis.json`), dort läuft dieser Weg nicht. Fix (Übergabe, Schritt 5, Teil d): ohne Sicherung kein Upgrade (fail-closed); ein Fehler beim Zurückschreiben oder ein gescheiterter Commit startet neu. Eigener Kern-PR. |
| **Neu 06.12. (beim Lesen für Schritt 5 der Übergabe, schon vorher da):** Scheitert ein Import oder Resync (`snapshot.go`) vor dem Commit, nehmen `revertInMemory` und `restoreInMemory` nicht alles zurück, was der Weg vorher im Speicher geändert hat, etwa `unternehmen` und `umlaufRunde`. Beim Import bleiben auch die Blattwerte der neuen Konten in `accountSetXOR` (aus `saveAccountToDBCtx`). | **H** (niedrig, selten) | Der Speicher trägt dann Teile des Snapshots bis zum Neustart, die Wurzel ist bis dahin falsch. Fix: alles zurücknehmen oder nach dem Fehler neu starten. Eigener Kern-PR nach Schritt 5 der Übergabe. |
| **Neu 06.12. (Verdacht, beim Lesen für Schritt 5 der Übergabe):** Der Flush-Arbeiter schreibt WAL-Sätze verzögert nach Postgres. Der Import setzt die Untergrenze auf den Kopf des WAL, ohne vorher zu leeren. Ob nach einem Absturz kurz danach Sätze verloren gehen können, ist offen. | **H** (zu prüfen) | Nur mit `AEQUITAS_WAL_ENABLED`. Prüfen, dann Fix mit Missbrauchstest oder Begründung hier. |
| **Neu 06.12. (beim Schreiben von Schritt 5 der Übergabe, Teil b):** `StateRoot` (`state.go`) liest `accountSetXOR` und `nullifierSetXOR` unter `cs.mu.RLock`, aber ohne `accountSetXORMu` und `nullifiersMu`. Die Schnellpfade schreiben beide unter `cs.mu.RLock` und der jeweiligen Sperre. Das ist ein Datenwettlauf: Eine Wurzel kann aus einem halb geschriebenen Wert entstehen. | **E** | Eine abweichende Wurzel wird heute nur gemeldet, nie abgelehnt (`AddPeerBlock`, `BETA_BEREITSCHAFT.md` 2). Fix: beide unter ihrer Sperre lesen; Test unter `go test -race` (Wurzel parallel zu Überweisungen und Registrierungen). Eigener Kern-PR. **Erledigt 08.12. (#762, Kern):** `wurzelSummenLocked` liest jede Summe unter ihrer Sperre; `StateRoot`, `stateRootMitCheckpoint` und `StateRootComponentBreakdown` lesen über sie. Tests unter `-race` ohne Datenbank und mit den echten Schnellpfaden. |
| **Neu 06.12. (beim Schreiben von Schritt 5 der Übergabe, Teil b):** Scheitert eine Registrierung nach `SaveNullifier`, aber vor dem Commit, bleibt der Nullifier im Speicher. Im Schnellpfad (`registerHumanConcurrent`) bleiben `nullifierSetXOR` und der Eintrag in `cs.nullifiers`; im gesperrten Weg stellt das Zurückrollen `nullifierSetXOR` her, `cs.nullifiers` aber nicht. | **E** | Bis zum Neustart meldete `nullifierBenutzt` den Nullifier als benutzt, die Person konnte sich nicht registrieren (fail-closed); im Schnellpfad war die Wurzel bis dahin falsch. **Hälfte Schnellpfad erledigt mit #764:** Bricht `registerHumanConcurrent` vor dem Commit ab, nimmt es einen Nullifier, den dieser Aufruf neu eingetragen hat (`saveNullifierNeu`), vor dem `Rollback` aus `nullifierSetXOR` und `cs.nullifiers`. **Gesperrter Weg erledigt 08.12. (#767, Kern; übernimmt #766):** `runAtomicWithOutbox` gibt fn seinen Schnappschuss über ctx (`mitZuruecknahme`); `saveNullifierNeu` vermerkt darin jeden neu eingetragenen Nullifier, und jedes Zurückrollen mit dem Schnappschuss (Fehler vor dem Commit, Commit ohne Wirkung, Panik oder `runtime.Goexit` in fn) nimmt ihn unter `nullifiersMu` aus `cs.nullifiers`. `SaveNullifier` ist dort schon der letzte Schritt in fn. Tests: `nullifier_zuruecknahme_test.go`. |
| **Neu 06.12. (Tests):** Vier Auffälligkeiten aus den Testläufen. (1) `TestFlushWALBatch_FailureRequeuesForRetry` war im ersten `db-tests`-Lauf von #737 rot: Der Flush-Arbeiter leert nebenher die Schlange, die der Test zählt. (2) `TestAhnenlauf_BleibtLinear` misst Zeit und wurde unter Last rot (Faktor 65 statt höchstens 40). Umgekehrt erkennt er einen quadratischen Lauf mit billigem Schritt (Zeigervergleich) nur in 1 von 8 Läufen. (3) Jeder Start der Leitung in den Annahme-Tests lässt eine endlose Goroutine `leitung-peers` liegen; auf dem DAG des Tests ohne `activeSyncPeers` endet sie in einer abgefangenen Panik (`assignment to entry in nil map`). (4) Die `pruneTxReceipts`-Tests starten den Aufräumer auf einem leeren `sql.DB{}`; er endet in einer Nil-Zeiger-Panik samt Stack im Log. Beim Neubau dazu gefunden: (5) `newMirrorRoutingTestState` lässt den Flush-Arbeiter des EVM-Spiegels laufen. | **E** | Die CI konnte zufällig rot werden, und das Rauschen verdeckte echte Paniken. **Erledigt 06.12. (#741, übernimmt #740; neu gebaut nach dieser Beschreibung):** (1) Der Test hält den Arbeiter an. (2) Je Länge das Minimum aus sieben Durchgängen, 200 gegen 20.000 Blöcke, die Grenze als Exponent 1,5 (bisher Faktor 40 bei zehnfacher Länge, Exponent 1,6). (3) Ein Haken `leitungPeersZiehenStarten` wie `leitungTaktStarten`, den die Tests ersetzen. (4) Ein Treiber, der nie verbindet. (5) Die Aufräumfunktion hält den Arbeiter an. Aus der Nachprüfung (N1): `TestTransferConcurrentWAL_EligibleTransferSucceeds` war in der CI rot, weil der WAL-Flush-Arbeiter vor der Prüfung abglich; aus demselben Grund konnten fünf Absturz-Tests mit Postgres grün werden, ohne ihren Fall zu prüfen. Diese sechs Tests bauen jetzt mit `walArbeiterAngehalten` und prüfen die Vorbedingung mit `walNochNichtAbgeglichen`. |
| **Neu 06.12. (beim Bau von Schritt 2 der Übergabe):** Paniert `ProduceBlock` nach dem Speichern des Blocks (`blockGespeichert = true`) und vor dem Ende der Speicher-Änderungen (`blocks`, `replayedBlocks`, `tips`, Höhe, Checkpoint), geben die aufgeschobenen Freigaben `replayMu` und `dag.mu` frei; `SafeCall` im Takt von `main` fängt die Panik, ohne Neustart. Der Block steht dann in der Datenbank, aber nicht oder nur halb im Speicher-DAG (etwa in `blocks`, nicht in `tips`), und `pendingTxs` ist womöglich nicht gekürzt. Der Checkpoint (`maybeAdvanceFinalizedCheckpoint`) kommt mit ins Fenster, wie in `AddPeerBlock`, wo er im Neustart-Fenster (`einhaengen`) liegt. Ein halber Zustand ist dort heute nicht bekannt: `releaseFinalitySealedStubs` hält `unverifiedStubHeights` und den Zähler `unverifiedSyntheticCheckpointCount`, an dem die Erzeugung anhält, nach jedem Durchgang gleich (zwischen `delete` und `Add(-1)` steht nichts), und `SetFinalizedCheckpoint` setzt den Speicher in einem Schritt unter `finalizedMu`. Im Fenster ist er auch dann abgedeckt, wenn er später mehr im Speicher ändert. Was danach kommt (Schreiben im Hintergrund, `notifyNewBlock`, `noteBlockProduced`, `eigenerBlockGespeichert`, `merkeProduktionsErfolg`), ändert den Speicher-DAG nicht, nur Zähler, Zeitstempel und Benachrichtigungen zu diesem Block; es bleibt außerhalb. | **E** | Nur bei einer Panik genau in diesem Abschnitt. Fix: nach `blockGespeichert = true` ein `defer` mit `recover` und `panikNeustart`, solange beide Sperren gehalten sind, und eine Marke erst nach dem Checkpoint; Missbrauchstest mit ersetztem `atomicNeustart`, je eine Panik davor und danach. Eigener Kern-PR nach Schritt 2 der Übergabe. **Erledigt 07.12. (#747, gemergt als `3f3e49e8`, Kern-Commit `86f0f61`):** Nach `blockGespeichert = true` bis nach dem Checkpoint startet eine Panik oder `runtime.Goexit` den Knoten neu, solange `replayMu` und `dag.mu` gehalten sind (`neustartFenster` in `atomic_abschluss.go`); davor und danach wie bisher. Tests: `produce_block_fenster_test.go`. Ohne Test bleiben der Abschnitt vom Korb bis zum Kürzen von `pendingTxs` sowie `setHeight` und der Checkpoint: Ohne Datenbank findet sich dort keine Panik, die ein Test auslösen könnte (`produce_block_fenster_test.go`). Für den ersten Abschnitt wäre ein `_RealDB`-Test mit einem Block mit Transaktionen der Weg ohne Testhaken (zweite Nachprüfung von #747, H7); er ist nicht gebaut (Übergabe). |
| **Neu 06.12. (beim Schreiben von Schritt 5a, schon vorher vorhanden):** Meldet in `ProduceBlock` der Commit von `SaveBlockWithPendingTxsAtomic` oder `SaveBlockMitKorb` einen Fehler, obwohl er geschah, steht der Block in der Datenbank, und seine Zeilen in `pending_txs` sind gelöscht. Im Speicher-DAG steht er nicht, und verbreitet wird er nicht (`return nil`). Mit Speicherkorb (`AEQUITAS_BLOCK_AUS_SPEICHER`; auf C1 setzt `deploy/perf-c1-setzen.sh` ihn an) legt die Freigabe danach (`zurueckLegen`) seine Überweisungen in den Korb zurück, und der nächste Block nimmt sie ein zweites Mal. Ohne Korb stehen sie nur in diesem Block. | **H** (niedrig, selten) | Zweimal angewandt wird nichts (Prüfung von #751, Punkt 1): Der Erzeuger spielt seine eigenen Blöcke nicht nach, und jeder andere Knoten lehnt beim Nachspielen einen Block mit einer verbrauchten Nonce ganz ab (`naechsteNoncenFuerBlockLocked`, Pflicht seit `signierteUeberweisungenAbUnix`, also vor der Genesis). Die Folge ist ein Erzeuger, der vom Netz abweicht. Nach seinem nächsten Neustart steht der Block in seinem DAG (`LoadBlocksFromDB`). Holt ein anderer Knoten ihn dann, lehnt er ihn mit Korb ab, weil er die Überweisungen schon aus dem nächsten Block kennt. Ohne Korb fehlen dem Netz die Überweisungen bis dahin, der Erzeuger hat sie angewandt. Den Ablauf nach dem Neustart hat niemand im Einzelnen nachgeprüft. Selten, weil der Commit gelingen und trotzdem einen Fehler melden muss. Fix wie in Schritt 5: Meldet der Commit beim Speichern einen Fehler, startet der Knoten unter `dag.mu` und `replayMu` neu, ohne freizugeben. Eigener Kern-PR. |
| **Neu 07.12. (beim Schreiben von Schritt 5b, schon vorher vorhanden):** Meldet in `flushWALBatch` der Commit einen Fehler, obwohl er geschah, legt `flushWALBatchUndAbschliessen` den Stapel zurück in die Schlange. Der nächste Versuch schreibt seine Zeilen in `pending_txs` ein zweites Mal: `pending_txs` hat keine Eindeutigkeit über `wal_seq` (nur den Index `idx_pending_txs_offen_seq`), und der Vermerk in `wal_ausgang_vermerk` (`ON CONFLICT DO NOTHING`) hält die Zeile nicht auf. Die Salden schreibt der Versuch wegen der `wal_seq`-Prüfung nicht doppelt. Nur ohne Speicherkorb: Mit Korb schreibt der Flush keine Zeilen (`ohneOutbox`). | **H** (niedrig, selten) | Weder `LoadPendingTxs` noch `ProduceBlock` fangen eine doppelte `TxHash` ab (gesucht am 07.12.); die Überweisung kommt ein zweites Mal in einen Block. Zweimal angewandt wird sie nicht (Prüfung von #751, Punkt 1): Die anderen Knoten lehnen den Block wegen der verbrauchten Nonce ab (`naechsteNoncenFuerBlockLocked`, im selben Block über den laufenden Stand, in einem späteren über `NaechsteNonce`). Der Erzeuger hat ihn gespeichert, spielt ihn nicht nach und weicht ab. Selten, weil der Commit gelingen und trotzdem einen Fehler melden muss. Fix: Meldet der Commit einen Fehler, startet der Knoten neu (`commitOderNeustart`). Der Wiederanlauf schreibt fehlende Zeilen anhand des Vermerks nach, ohne Doppel. Eigener Kern-PR. |
| **Neu 07.12. (beim Bau zu Zeile 36, schon vorher vorhanden):** `GetWalletByNullifier` (`evm_storage.go`) und `GetNullifierByWallet` (`api_credential.go`) lesen die Map `cs.nullifiers` unter `cs.mu.RLock`, aber ohne `nullifiersMu`. Der Schnellpfad der Registrierung (`registerHumanConcurrent`, `SaveNullifier`) schreibt die Map unter `cs.mu.RLock` mit `nullifiersMu`. Lesen und Schreiben einer Go-Map zur selben Zeit beendet den Prozess (`concurrent map read and map write`), `recover` fängt das nicht. Erreichbar über öffentliche Endpunkte (etwa `/api/humanity/credential`), während eine Registrierung läuft. `GetNullifierByWallet` durchsucht dazu je Anfrage die ganze Map (bis zu 500.000 Einträge) unter `cs.mu.RLock`. **Ebenso umgekehrt (gefunden beim Bau des Fixes):** `IsNullifierUsed` liest die Map ohne `cs.mu`, nur unter `nullifiersMu`, bei jeder Registrierung über `/api/register` (`registerOnV7`). Mehrere Schreiber halten `nullifiersMu` nicht, weil sie die Schreibsperre `cs.mu` haben: `tryClaimNullifierLocked` und `releaseNullifierLocked` (Nachspielen eines Blocks mit Registrierung, `TryClaimNullifier` und `ReleaseNullifier` im Spiegelweg), der Snapshot-Import (`ImportSnapshotFromURL`) und der Resync (`replaceInMemoryFromSnapshotLocked`, das Wiederherstellen nach einem Fehler). Auch das beendet den Prozess. | **E** | Der Knoten kann abstürzen, unter Last wiederholt, von außen ausgelöst. Wie oft: Der Schnellpfad läuft bei jeder Registrierung über die API auf einem Knoten mit Datenbank, außer bei gestaffeltem Zuschuss (Klasse aus der Antwort von `/prove`) oder wenn er ausweicht (Kappung, Lesefehler). `IsNullifierUsed` läuft bei jeder Registrierung, das Nachspielen mit `tryClaimNullifierLocked` bei jedem Block mit Registrierung. Fix: Jedes Schreiben der Map und des Felds unter `nullifiersMu`, auch unter der Schreibsperre, und jeder Leser ohne die Schreibsperre ebenso; mit Datenbank fragt `GetNullifierByWallet` nur die Tabelle ab (Index auf `lower(wallet_address)`). Im Bau zusammen mit Zeile 36 (lokal, Zweig `wurzel-wettlauf`), mit Missbrauchstests mit und ohne Datenbank. Eigener Kern-PR direkt nach #753. **Erledigt 08.12. (#762, Kern):** Jedes Schreiben der Map und des Felds hält `nullifiersMu`, auch unter der Schreibsperre; jeder Leser ohne sie ebenso; `GetNullifierByWallet` fragt mit Datenbank nur die Tabelle. Eine Wache im Quelltext prüft jede Schreibstelle (mindestens 12). Missbrauchstests mit und ohne Datenbank, Gegenproben 14 von 14 (Leser) und 11 von 11 (Schreiber). |
| **Neu 07.12. (beim Bau zu Zeile 36, schon vorher vorhanden):** Leser unter `cs.mu.RLock` lesen die Felder eines Kontos ohne die Sperre seines Shards, etwa `readAccount` (`GetBalance` und weitere Abfragen). Der Schnellpfad der Überweisung schreibt das Konto unter `cs.mu.RLock` mit der Shard-Sperre an Ort und Stelle (`*fromAcc = fromScratch` in `transfer_concurrent.go`). Das ist ein Datenwettlauf: Eine Abfrage kann alten und neuen Stand gemischt lesen, etwa den neuen Kontostand mit der alten `LastActivityAt`. Die Felder sind Zahlen; einen Absturz sehe ich nicht. Der Race-Job der CI läuft ohne Datenbank, die Schnellpfade laufen dort nie. | **E** | Bisher gesehen nur in Antworten auf Abfragen: Die Wurzel liest die Summen, das Nachspielen hält die Schreibsperre. Die übrigen Leser unter `cs.mu.RLock` sind noch nicht alle durchgesehen. Fix: Felder unter der Shard-Sperre lesen, oder beim Veröffentlichen einen neuen Zeiger setzen, statt zu überschreiben (Sperrreihenfolge beachten: `Range` unter einer gehaltenen Shard-Sperre verklemmt). Dazu ein Lauf der Schnellpfad-Tests mit Datenbank unter `-race`. **Teil 1 erledigt 09.12. (#769, Kern):** `transferConcurrent` und `transferConcurrentWALGesperrt` ändern eine Kopie des Kontos und setzen sie unter den Shard-Sperren mit `SetLocked` in `cs.accounts` ein; das Konto, das ein Leser schon hält, bleibt unverändert. Der Job `race` führt jetzt die Tests der Schnellpfade, des WAL und der Leser (`konto_veroeffentlichung_test.go`) mit Postgres unter `-race` aus. Durchgesehen (statisch, jeder Aufrufweg unter `cs.mu.RLock`): Ein Konto an Ort und Stelle ändern dort nur die vier Schnellpfade. Die Leser einzeln durchzusehen ist damit nach Teil 2 nicht mehr nötig. **Teil 2 erledigt 09.12. (#771, Kern):** `processTransferBatchConcurrent` und `registerHumanConcurrent` setzen ebenso eine Kopie ein; ihre Tests laufen im selben Schritt des Jobs `race`. Unter `cs.mu.RLock` ändert damit kein Weg mehr ein Konto an Ort und Stelle. |
| **Neu 07.12. (beim Bau zu Zeile 42, schon vorher vorhanden):** `ExportSnapshot` (`snapshot.go`) nimmt die Nullifier aus dem Zwischenspeicher `cs.nullifiers`, auch mit Datenbank. Dort fehlen dann Einträge: Der Umzug (`umzugVollziehenLocked`, aktiv seit dem 08.11.) nimmt den Nullifier mit Datenbank nur aus dem Speicher, die Tabelle behält ihn; über `maxInMemNullifiers` hinaus kommt keiner mehr hinein; der Import nimmt beim Zurückrollen auch Einträge heraus, die vorher schon da waren, wenn der Snapshot dieselbe Wallet nennt. Umgekehrt kann dort ein Eintrag stehen, den die Tabelle nicht hat (Zeile 37). Der Resync ersetzt beim Empfänger die ganze Tabelle `nullifiers` durch die Liste aus dem Snapshot (`TRUNCATE`). | **E** | Ein Knoten, der aus so einem Snapshot neu aufsetzt, rechnet eine andere `nullifierSetXOR` als das Netz und weicht beim nächsten Block wieder ab. Einen bei ihm fehlenden Nullifier hält er für frei; eine Registrierung damit nimmt er an, die anderen Knoten lehnen den Block ab. Fix: mit Datenbank die Nullifier im Export aus der Tabelle lesen, unter der Schreibsperre wie die Konten; ist sie nicht lesbar, gibt es keinen Snapshot (wie bei Treuhand und Validator-Register). Der Import nimmt beim Zurückrollen nur die Einträge heraus, die er selbst hinzugefügt hat. Kern-PR zu Zeile 42 oder direkt danach. **Erledigt 08.12. (#762, Kern):** Mit Datenbank liest der Export die Nullifier aus der Tabelle: eine Transaktion mit REPEATABLE READ, vor `cs.mu` begonnen, unter ihr festgelegt, zuletzt gelesen; ohne lesbare Tabelle kein Snapshot. Höchstens ein Export hält dafür eine Verbindung, die anderen warten ohne, höchstens 30 s; unter `cs.mu` wartet er auf die Datenbank höchstens 5 s, sonst kein Snapshot und die Sperre wird frei (Prüfung von #762, H2); die Höhe fragt der Handler erst danach. Der Import nimmt beim Zurückrollen nur seine eigenen Einträge heraus. Gegenproben 17 von 17. Beim Bau gefunden: Zeile 48. |
| **Neu 07.12. (beim Bau zu Zeile 42, schon vorher vorhanden):** `/api/check-nullifier` (`handleCheckNullifier`) antwortet `used` über `GetWalletByNullifier(n) != ""`. `GetWalletByNullifier` bringt `n` nicht in die kanonische Form (`canonicalNullifier`), und ein Eintrag ohne Wallet (alte Zeilen aus einem öffentlichen Snapshot) zählt als frei. Ein belegter Nullifier in Hex-Form oder ohne Wallet heißt dort „frei“. Ebenso findet `GetWalletByNullifier` den Inhaber in der Meldung von `registerOnV7`, in `/api/nullifier-passt` und in der Auskunft zum Umzug nur, wenn `n` schon kanonisch ist. | **E** | Betrifft nur Antworten und Meldungen; die Prüfung beim Registrieren (`IsNullifierUsed`) bringt `n` in die kanonische Form und fragt `EXISTS`. Fix: `/api/check-nullifier` über `IsNullifierUsed`, eine nicht lesbare Eingabe mit 400; `GetWalletByNullifier` kanonisch. Mit dem Kern-PR zu Zeile 42. **Erledigt 08.12. (#762, Kern):** `/api/check-nullifier` fragt über `nullifierBenutzt` wie die Registrierung; 400 für eine nicht lesbare oder über 80 Zeichen lange Eingabe (die kanonische Form rechnet mit `math/big`, eine Million Ziffern gemessen etwa 2 s), 503 ohne abfragbare Tabelle; `GetWalletByNullifier` kanonisch. Dazu beim Bau gefunden: `IsNullifierUsed` hielt einen Nullifier für frei, wenn die Abfrage der Tabelle scheiterte; die Registrierung prüft über `nullifierFuerRegistrierungFrei` (fragt `nullifierBenutzt`) und scheitert bei jedem Fehler mit dem Grund. `IsNullifierUsed` hatte keinen Aufrufer im Betrieb und ist gelöscht (Prüfung von #762, H3); die Tests fragen `nullifierBenutzt` und prüfen den Fehler. Gegenproben 9 von 9. |
| **Neu 07.12. (beim Bau zu Zeile 42, schon vorher vorhanden):** `rebuildStateAccumulators` (`state.go`) rechnet `accountSetXOR`, die Zahl der Menschen und `nullifierSetXOR` aus dem Speicher, wenn mit Datenbank die Abfrage der Tabelle scheitert, ohne Meldung. Zeilen, die sich nicht lesen lassen, überspringt es, und `rows.Err()` prüft es nicht. Mit Datenbank ist der Speicher nur ein Ausschnitt (Konten bis `maxInMemAccounts`, Nullifier siehe die Zeile zu `ExportSnapshot`). | **H** (niedrig) | Die Summen und damit die StateRoot stimmen dann nicht. Das zeigt erst der nächste Block, und der Knoten weicht ab. Läuft beim Start, nach Import und nach Resync; ein Lesefehler direkt danach ist selten. Fix: mit Datenbank nur aus der Tabelle; scheitert das Lesen, fail-closed statt mit einer falschen Summe weiterzulaufen. Eigener Kern-PR. |
| **Neu 07.12. (beim Bau zu Zeile 42, schon vorher vorhanden):** Der Zwischenspeicher `cs.nullifiers` hat die Grenze `maxInMemNullifiers` (500.000) nur beim einzelnen Eintragen (`tryClaimNullifierLocked`, `SaveNullifier`). `loadFromDB` beim Start, der Snapshot-Import und der Resync legen alle Nullifier hinein. | **H** (niedrig) | Der Speicher wächst mit der Zahl der Nullifier ohne Grenze; heute sind es wenige Tausend. Mit Datenbank ist der Zwischenspeicher nur eine Abkürzung (`nullifierBenutzt` und `GetWalletByNullifier` fragen sonst die Tabelle). Fix: mit Datenbank überall dieselbe Grenze; ohne Datenbank ist die Map die Quelle und bleibt vollständig. Erst nach dem Fix zum Export (Zeile zu `ExportSnapshot`), der sonst Einträge verlöre. |
| **Neu 08.12. (beim Bau zu Zeile 44, schon vorher vorhanden):** `ExportSnapshot` (`snapshot.go`) kopiert Konten, Pool und Noten unter `cs.mu`. Treuhand (`escrow_accounts`), Validator-Register und -Verlauf, die Unternehmen und die Werte aus `chain_config` (`last_ubi_at` und weitere) liest es erst nach dem Freigeben der Sperre, im dann letzten Stand. Die Höhe des Snapshots kommt aus `a.blockchain.Height` (von `handleSnapshot` mitgegeben, gerufen direkt vor der Sperre), ohne dass `dag.mu` über den Export gehalten wird. Läuft dazwischen ein Block, trägt der unterschriebene Snapshot Teile verschiedener Blöcke, etwa die Konten vor und die Treuhand nach dem Block, oder die Höhe N mit dem Zustand nach N+1. | **H** (niedrig, selten) | Ein Knoten, der daraus aufsetzt, überspringt beim Nachspielen alles bis zur Höhe des Snapshots (`snapshot_import_height`). Passt der Zustand nicht zu ihr, wendet er einen Block doppelt oder gar nicht an und weicht ab; eine abweichende Wurzel wird heute nur gemeldet (`BETA_BEREITSCHAFT.md` 2). Das Fenster ist kurz: zwischen Höhe und Sperre ein Aufruf, die Lesevorgänge direkt nach der Sperre. #762 vergrößert es nicht (die Höhe kommt nach dem Warten auf Platz und Verbindung, die Nullifier werden zuletzt gelesen). Fix: die Tabellen im festgelegten Stand der Transaktion des Exports lesen (`nullifierStand`), die Unternehmen unter der Sperre kopieren, die Höhe passend zum Zustand unter der Sperre bestimmen (Weg offen). Eigener Kern-PR. |
| **Neu 08.12. (beim Beheben der Prüfung von #767, Punkt 2; schon vorher vorhanden):** Vier Tests mit Lesern prüfen erst nach dem Anhalten der Leser, ob jeder Leser lief: `TestNullifierSchreiber_NebenNullifierBenutzt_OhneDB` und `…_RealDB` (`nullifier_schreiber_test.go`), `TestWurzel_SummenUnterIhrerSperre_OhneDB` und `TestWurzel_ParallelZuSchnellpfaden_RealDB` (`rlock_leser_test.go`). Ob die Leser vor dem Ende der Schreiber überhaupt liefen, hängt vom Scheduler ab. Liefen sie nicht, wird der Test falsch rot, und Lesen und Schreiben überlappten womöglich gar nicht. In `TestNullifier_ZurueckrollenNebenNullifierBenutzt_RealDB` behebt #767 dasselbe (`leserLaufen`). | **H** | Nur Tests: ein falsches Rot in der CI oder ein Lauf, der den Wettlauf nicht zeigt. Fix wie in #767: vor den Schreibern warten, bis jeder Leser eine Runde hinter sich hat. Eigener PR nach #767. |
| **Neu 08.12. (beim Durchsehen zu Zeile 43, schon vorher vorhanden):** `handleWirtschaftKonto` (`/api/wirtschaft/konto`, öffentlich) ruft `umlaufBetrag` erst nach dem Freigeben von `cs.mu`. Für ein Unternehmen lädt das über `gruenderStand` das Konto der Person, die es eröffnet hat, mit `ensureAccountLoadedCtx`, ohne jede Sperre: Steht das Konto nicht im Speicher, liest es die Zeile aus der Datenbank und setzt sie in `cs.accounts` ein. Lädt und ändert ein Block dasselbe Konto dazwischen, überschreibt die Anfrage danach das neue Konto mit der älteren Zeile. Ohne Sperre liest es außerdem `acc.Balance` und, sobald das Gleichgewicht gilt, `cs.satzPlan` (`gleichgewichtSatzZuLocked`). | **E** | Im Speicher stünde dann ein alter Stand mit einem Blatt, das der Block schon aus `accountSetXOR` genommen hat. Die nächste Änderung des Kontos macht die Summe und damit die StateRoot falsch, der Knoten weicht ab. Dafür muss das Konto kalt sein (beim Start lädt der Knoten bis `maxInMemAccounts` Konten, heute also alle) und der Block genau in diese Lücke fallen. Die übrigen Lesefehler betreffen nur die Antwort. Fix: den Betrag unter `cs.mu.RLock` rechnen und ein kaltes Konto nur lesen, nicht einsetzen. Mit Missbrauchstest. Eigener Kern-PR. **Erledigt 09.12. (#772, Kern):** `handleWirtschaftKonto` rechnet die Abgabe unter `cs.mu.RLock` (`umlaufBetragMit`). Braucht die Abgabe den Stand der Gründerin (vor dem Gleichgewicht, Stand über 0) und steht ihr Konto nicht im Speicher, liest `kontostandVorLesen` vorher nur die Spalte `balance` ihrer Zeile, ohne `cs.mu`, über den Pool und höchstens `kontoAnsichtFrist` (5 s) lang, und setzt das Konto nicht ein. Unter der Sperre gilt das Konto in `cs.accounts`, sonst dieser Stand (`gruenderStandAnsichtLocked`, `kontostandAnsichtLocked`). Ist die Zeile nicht zu lesen, antwortet die Ansicht mit 503 statt mit einem falschen Betrag. Tests: `konto_ansicht_test.go`. |
| **Neu 08.12. (beim Durchsehen zu Zeile 43, schon vorher vorhanden):** Die Ansichten von Quanten-W (`quantenWStandRechnen` für `/api/quanten-w/stand`, `quantenWNoteAnsicht` für `/api/quanten-w/note`, beide öffentlich) halten nur `cs.mu.RLock` und rufen `quantenWMikroLocked` für den Topf (`quantenWTopfAddr`). Das lädt mit `ensureAccountLoadedCtx` ein Konto, das nicht im Speicher steht, und setzt es in `cs.accounts` ein, unter `RLock`. `ensureAccountLoaded` verlangt laut Kommentar die Schreibsperre. Eine Ansicht neben einer anderen oder neben einem Schnellpfad kann so ein neueres Konto mit einer älteren Zeile überschreiben. | **E** | Folge wie in der Zeile davor. Heute ist der Topf nicht kalt (siehe dort), solange es ihn gibt. Fix: Die Ansichten laden nicht, sie lesen ein kaltes Konto nur; eingesetzt wird nur unter `cs.mu.Lock`. Mit Missbrauchstest. Eigener Kern-PR nach dem zur Zeile davor (am 09.12. geteilt, damit jeder Kern-PR bei etwa 400 Zeilen bleibt; Übergabe, K1b). **Erledigt 10.12. (#774, Kern):** Die Ansichten von Note, Token und Stand setzen den Topf nicht mehr ein. Steht sein Konto nicht im Speicher, liest `kontostandVorLesen` (aus #772) vorher nur die Spalte `balance` seiner Zeile, ohne `cs.mu` (beim Stand auch ohne die Sperre des Zwischenspeichers), über den Pool und höchstens `kontoAnsichtFrist` (5 s) lang. Unter `cs.mu.RLock` gilt das Konto in `cs.accounts`, sonst dieser Stand (`quantenWMikroAnsichtLocked`). Ist die Zeile nicht zu lesen, antworten die Ansichten mit 503 statt mit einem falschen Wert, und der Stand im Zwischenspeicher bleibt, wie er war. Tests: `konto_ansicht_test.go`. |
| **Neu 09.12. (beim Bau zu Zeile 43, Teil 2, schon vorher vorhanden):** `registerHumanConcurrent` (schneller Weg der Registrierung) prüft bei einer Adresse, die nicht im Speicher steht, in der Datenbank nur `is_human`. Gibt es eine Zeile und ist die Adresse nicht registriert, legt der Weg trotzdem ein neues Konto an (`&AccountState{Address: address}`, Version 0) und speichert es mit dem Zuschuss von 1000 AEQ. `saveAccountToDBCtx` überschreibt bei Version 0 eine vorhandene Zeile (UPSERT): Kontostand, Nonces, Uhren und Lebensnachweis der Zeile gehen verloren, und das Blatt der alten Zeile bleibt in `accountSetXOR` (mit Datenbank beim Start aus allen Zeilen von `chain_accounts` gerechnet). | **E** | Kalt mit Zeile ist ein Konto erst, wenn es mehr Konten gibt, als der Knoten beim Start lädt (`maxInMemAccounts`, 5 Mio.); aus dem Speicher nehmen sonst nur ein gescheiterter Snapshot-Import und das Zurückrollen eines Vorgangs (`restoreFromRollbackLockedCtx`) Konten heraus, und zwar nur solche, die vorher nicht im Speicher standen; ein neues kaltes Konto mit Zeile entsteht dadurch nicht. Dann stimmen Kontostand und StateRoot nicht mehr, der Knoten weicht ab. Fix: Gibt es die Zeile, nimmt der Weg nicht teil (`applied=false`), und der gesperrte Weg lädt das Konto. Mit Missbrauchstest. Eigener Kern-PR, zusammen mit Zeile 58 (am 10.12. von K2 getrennt; Übergabe, K5). **Erledigt 11.12. (#787, Kern, K5):** Steht die Adresse nicht im Speicher, liest `registerHumanConcurrent` erst in seiner Transaktion, unter `cs.mu.RLock` und der Shard-Sperre, ob es ihre Zeile gibt und ob sie ein Mensch ist. Eine Zeile ohne Mensch (oder ein Lesefehler) heißt `applied=false`, ohne etwas zu ändern; `RegisterHumanAtomic` nimmt dann den gesperrten Weg, der das Konto mit `ensureAccountLoadedCtx` unter `cs.mu.Lock()` lädt. Ein Mensch heißt wie bisher `errSchonRegistriert`. Ohne Zeile beansprucht der Weg die Adresse vor dem Schreiben mit `INSERT … ON CONFLICT (address) DO NOTHING` (Prüfung von #787, B1): Hat ein Schreiber ohne `cs.mu` und Shard-Sperre die Zeile seit dem Lesen festgeschrieben, legt es nichts an, und der gesperrte Weg übernimmt. Tests: `register_kalt_frist_test.go` (`…_KaltMitZeile_RealDB`: Zeile, Version und Nonce bleiben; danach 1050 AEQ über den gesperrten Weg, die Summen wie aus der Datenbank; `…_FremdeZeileFestgeschrieben_RealDB`: die fremde Zeile bleibt). |
| **Neu 09.12. (beim Bau zu Zeile 50, schon vorher vorhanden):** `quantenWAnnehmen` (`quanten_w_kette.go`, erreichbar über die öffentliche Annahme von Quanten-W) sucht für die Pfänder (P3, seit ihrem Stichtag aktiv) und die Frist von S3 (schlafend) die Wallet eines Nullifiers schon vor der Sperre, mit `umzugNullifierInhaberLocked`. Ohne `cs.mu` liest das über `dbExecCtx` das Feld `cs.activeTx`, das ein Block unter `cs.mu.Lock()` setzt und leert (`setActiveTx`); unter `-race` ist das ein Datenwettlauf. Fällt das Lesen zwischen die beiden Schreibstellen in `setActiveTx` (erst `activeTxOwnerGID` auf 0, dann `cs.activeTx`), gibt `dbExecCtx` dem fremden Aufrufer statt des Pools den Wert, den `cs.activeTx` beim zweiten Lesen hat: `nil` (die Abfrage paniert), die beendete Transaktion des Blocks (die Abfrage scheitert) oder schon die nächste, die der Block benutzt. | **E** | Das Fenster sind zwei Speicherzugriffe. Eine Panik beendet nur die Anfrage (`net/http` fängt sie, eine Sperre ist nicht gehalten). Scheitert die Abfrage, sperrt `quantenWAnnehmen` die Wallet nicht vorher, und die Prüfung unter der Sperre weist mit „wiederholen“ ab. Läuft sie auf der Transaktion des Blocks, teilen sich zwei Goroutinen eine Verbindung; genau das soll die Wache in `dbExecCtx` verhindern (verdorbene Verbindung, Block abgewiesen). Fix: vor der Sperre nur über den Pool lesen, mit Frist. Mit Missbrauchstest unter `-race`. Eigener Kern-PR, zusammen mit der Zeile zu `kontoNurLesen` (Übergabe, K3). **Erledigt 11.12. (#785, Kern; übernimmt #783 und #781):** Die Konten vor der Sperre sammelt `quantenWVorabKonten`. Die Wallet eines Nullifiers (P2, P3, S3) liest dort `nullifierInhaberVorLesen`: ohne `cs.mu` nur über den Pool (`cs.db`), nie über `dbExecCtx`, und höchstens `kontoAnsichtFrist` (5 s) lang. Ist sie nicht zu lesen, fehlt sie unter den Konten, und die Prüfung unter der Sperre weist mit „wiederholen“ ab, wie bisher. Tests: `vorab_lesen_test.go` (Fenster von `setActiveTx`, neben Blöcken unter `-race`, voller Pool). |
| **Neu 09.12. (beim Bau zu Zeile 50, schon vorher vorhanden):** `snapshotForRollback` (`state.go`) hält nur `cs.mu.RLock` und ruft `snapshotForRollbackLocked`. Das lädt mit `ladeKontenCtx` kalte Konten und setzt sie in `cs.accounts` ein, was nur unter `cs.mu.Lock()` sein darf (Zeile 50). Im Produktivcode ruft `snapshotForRollback` niemand; die Wege dort halten `cs.mu.Lock()` und rufen `snapshotForRollbackLocked`. Nur Tests rufen es. | **H** (niedrig, nur Tests) | Kein Weg im Knoten erreicht es. Ein künftiger Aufrufer bekäme dieselbe Lücke wie in Zeile 50. Fix: in eine Testdatei verschieben (toter Code im Kern), im PR zu Zeile 49 (Übergabe). |
| **Neu 09.12. (beim Bau zu Zeile 50, schon vorher vorhanden):** `handleWirtschaftKonto` (`/api/wirtschaft/konto`, öffentlich) liest das abgefragte Konto nur aus `cs.accounts`. Steht es nicht im Speicher, hat aber eine Zeile in `chain_accounts`, zeigt die Ansicht Guthaben, `lp_wert` und `abgabe_grundlage` 0, einen Menschen als „frei“ (`kontoartVon` ohne `is_human`) und für ein Unternehmen eine Abgabe von 0. | **E** | Nur die Antwort ist falsch, etwa Freibeträge und Abgabe in der App. Kalt mit Zeile ist ein Konto erst ab `maxInMemAccounts` (Zeile 52). Fix: die Zeile ohne `cs.mu` und ohne Einsetzen lesen, mit Frist, und unter `cs.mu.RLock` wie für ein Konto im Speicher rechnen; ein Lesefehler gibt 503. Mit Missbrauchstest. Eigener Kern-PR (Übergabe, K2). **Erledigt 11.12. (#778, Kern):** `handleWirtschaftKonto` zeigt ein kaltes abgefragtes Konto wie eines im Speicher. Steht es nicht im Speicher, liest `kontoVorLesen` vorher seine ganze Zeile (`kontoNurLesenCtx`), ohne `cs.mu`, über den Pool und höchstens `kontoAnsichtFrist` (5 s) lang, und setzt es nicht ein. Unter `cs.mu.RLock` gilt das Konto in `cs.accounts`, sonst diese Zeile (`ansichtsKontoLocked`); ohne Zeile bleibt alles 0. Ist die Zeile nicht zu lesen, antwortet die Ansicht mit 503 statt mit Stand 0 und Art „frei“. Tests: `konto_ansicht_test.go`. |
| **Neu 09.12. (beim Bau zur Zeile davor, schon vorher vorhanden):** `kontoNurLesen` (`lesegrenze.go`) liest ein kaltes Konto für öffentliche Abfragen (`readAccount`, also `GetBalance` und weitere, und `GetDemurrageStatus`) ohne Sperre, aber auch ohne Frist: Ist der Pool voll, wartet die Anfrage, bis eine Verbindung frei wird. | **E** | Eine Sperre hält es nicht, ein Block wartet nicht darauf. Es bindet aber je Anfrage eine Goroutine ohne zeitliche Grenze (AGENTS.md, Sicherheit 2). Fix: mit Frist lesen; ein Lesefehler bleibt „unbekannt“ wie bisher. Mit Missbrauchstest (voller Pool). Eigener Kern-PR, zusammen mit Zeile 53 (Übergabe, K3). **Erledigt 11.12. (#785, Kern; übernimmt #783 und #781):** `kontoNurLesen` liest höchstens `kontoAnsichtFrist` (5 s) lang, das Warten auf eine Verbindung eingeschlossen. Danach gilt das Konto als „unbekannt“, wie bei einem Lesefehler, und nichts kommt in den Speicher. Test: `TestKontoNurLesen_VollerPool_RealDB` (`vorab_lesen_test.go`). Prüfung von #783 (N1, N2): Wer mit dem Wert entscheidet und „unbekannt“ nicht wie „keine Zeile“ behandeln darf, liest mit `readAccountGemeldet`, das einen Lesefehler meldet: die Untergrenze der Nonce (`gespeicherteNonce`, `eth_getTransactionCount`, Zeile 104) und die Wiederholung der Registrierung (`vorEVMIntentAufloesen` mit `istMenschGelesen`). Die lässt einen Vor-EVM-Intent dann liegen; vorher verwarf sie ihn als nie bestätigt oder meldete ihn dem Betreiber (`SetBootstrapDegraded`), obwohl die Wallet Mensch sein kann. Tests: `lesen_gemeldet_test.go`. Nachprüfung von #783 (N1): Auch `/api/pq/stand` liest Nonce und Guthaben so (`pqKontoStand`, ein Lesen) und antwortet bei unlesbarer Zeile 503 statt Nonce 0; `naechsteNonceVon` hatte danach keinen Aufrufer mehr und ist entfernt. Test: `TestPQStand_KontoUnlesbar_RealDB`. |
| **Neu 10.12. (beim Bau zu Zeile 51, schon vorher vorhanden):** `quantenWPraegerTauglich` (`quanten_w_validator.go`) prüft für den Dienst eines Validators, ob ein Präger ausgeben darf; es läuft in `bestaetigen`, `vormerkungPruefen` und `quantenSAbschnittPruefen`, erreichbar über `/api/quanten-w/validator/bestaetigen`, `/vormerken` und `/abschnitt`, jeweils nach der Unterschrift des Prägers. Es lädt das Konto des Prägers und, ist er kein Mensch, das seines Betreibers mit `ensureAccountLoadedCtx`, ganz ohne `cs.mu`: Steht eines nicht im Speicher, setzt es die Zeile in `cs.accounts` ein, was nur unter `cs.mu.Lock()` sein darf (Zeile 50). Ein Lesefehler merkt die Adresse dabei als unlesbar vor (`kontoUnlesbarMerken`), eine Zeile mit Version 0 hebt es in der Datenbank auf 1, und das Laden hat keine Frist (`context.Background()`, nur die Abfrage des Betreibers hat eine). Ohne Sperre liest es außerdem `Balance` und `IsHuman` eines Kontos, das ein Block unter `cs.mu.Lock()` an Ort und Stelle ändert (Datenwettlauf). | **E** | Folge des Einsetzens wie in Zeile 50; heute ist kein Konto kalt (siehe dort). Der Datenwettlauf wirkt auch heute: Die Prüfung kann einen Stand sehen, den ein Block gerade ändert. Fix: unter `cs.mu.RLock` aus dem Speicher lesen, ein kaltes Konto vorher ohne Sperre und mit Frist nur lesen (wie `kontostandVorLesen`, dazu `is_human`), nie einsetzen. Mit Missbrauchstest. Eigener Kern-PR (nach K3). **Erledigt 11.12. (#786, Kern):** `quantenWPraegerTauglich` setzt kein Konto mehr ein und liest den Speicher nur unter `cs.mu.RLock`. Die Konten liest `praegerKontoAnsicht`: Steht eines nicht im Speicher, liest `kontoVorLesen` vorher seine Zeile, ohne `cs.mu`, über den Pool und höchstens `kontoAnsichtFrist` (5 s) lang; unter `cs.mu.RLock` gilt das Konto in `cs.accounts`, sonst diese Zeile (`ansichtsKontoLocked`). Ein Lesefehler heißt nicht tauglich, gemerkt wird er nicht, und eine Zeile mit Version 0 bleibt bei 0. Das Register liest es nur über den Pool und mit derselben Frist (Zeile 105). Tests: `praeger_tauglich_test.go`. |
| **Neu 10.12. (beim Vorbereiten von K2, schon vorher vorhanden):** Der Schnellpfad der Registrierung (`registerHumanConcurrent`, für Registrierungen ohne gestaffelten Zuschuss) hält `cs.mu.RLock` und fragt in dieser Zeit ohne Frist die Datenbank: bei einer Adresse, die nicht im Speicher steht, `is_human` (`QueryRow` ohne Kontext), danach die Transaktion (`cs.db.Begin()`, Schreiben und Commit mit `context.Background()`). Ist der Pool voll, wartet der Weg ohne Grenze auf eine Verbindung, und so lange wartet ein Block vor `cs.mu.Lock()`. Die Reserve des Pools (`atomarReserve`) hält Verbindungen für die frei, die `cs.mu` halten; eine zeitliche Grenze gibt es nicht (AGENTS.md, Sicherheit 2). Die Schnellpfade der Überweisung (`transferConcurrent`, `processTransferBatchConcurrent`) sind ebenso gebaut, laufen aber seit der Aktivierung der Unternehmensregeln (`wirtschaftAktiv`) nicht mehr. | **E** | Erreichbar nur mit einer gültigen Registrierung (Unterschrift, Beweis, Bescheinigung der Biometrie). Fix: `is_human` vor der Sperre mit Frist lesen (wie `kontostandVorLesen`), die Transaktion mit Frist (`BeginTx` mit Kontext); läuft eine Frist ab, nimmt der Weg nicht teil oder gibt einen Fehler, ohne etwas zu ändern. Mit Missbrauchstest (voller Pool). Eigener Kern-PR (nach K4; Übergabe, K5). **Erledigt 11.12. (#787, Kern, K5):** Anders als oben geplant liest der Weg `is_human` nicht vor der Sperre: Ein vorher gelesenes „keine Zeile“ könnte beim Schreiben veraltet sein, und das neue Konto überschriebe die Zeile wie in Zeile 52. Er liest es in seiner Transaktion (Zeile 52). Die Verbindung dafür holt er unter `cs.mu.RLock` mit `cs.db.Conn`, höchstens `schnellpfadVerbindungFrist` (1 s) lang; danach nimmt er nicht teil, ohne etwas geändert zu haben. Eine andere Abfrage über den Pool macht er nicht. Die Frist gilt nur dem Warten auf die Verbindung: Mit einer Frist über die ganze Transaktion (`BeginTx` mit Kontext, wie oben geplant) meldete `tx.Commit` nach ihrem Ablauf einen Fehler, ohne COMMIT zu senden, und `commitOderNeustart` startete den Knoten neu. Die Anweisungen in der Transaktion warten nicht auf den Pool; aufhalten kann sie eine andere offene Transaktion mit einer Sperre auf dieselbe Zeile (dieselbe Adresse oder derselbe Nullifier), so lange sie offen ist (unverändert). Tests: `register_kalt_frist_test.go` (voller Pool: ein Block bekommt `cs.mu.Lock()` nach höchstens der Frist, danach genügt dem Weg eine Verbindung; eine fremde Transaktion hält die Zeile länger als die Frist auf: Commit ohne Fehler und ohne Neustart). Unverändert bleiben die Schnellpfade der Überweisung (`cs.db.Begin()` unter `cs.mu.RLock`); sie laufen seit `wirtschaftAktiv` nicht. |
| **Neu 11.12. (beim Bau von K2, schon vorher vorhanden):** Weitere Ansichten zeigen ein kaltes Konto mit Zeile wie eines ohne Zeile, weil sie nur `cs.accounts` lesen. `handleUnternehmenListe` (`/api/unternehmen`, öffentlich) zeigt für ein kaltes Unternehmen `guthaben` 0. `StaffelStandVon` gibt für ein kaltes Konto nichts zurück: In `/api/balance` fehlt dann `staffel` (die übrigen Felder dort liest `readAccount` aus der Zeile), in der Antwort von `/api/staffel/einspruch` steht `null`. | **H** (niedrig, erst ab 5 Mio. Konten) | Nur die Antwort ist falsch. Fix wie in Zeile 55: vor der Sperre mit Frist lesen, ohne einzusetzen; für die Liste alle kalten Unternehmen in einer Abfrage, mit fester Grenze. Mit Missbrauchstest. Eigener Kern-PR, nach K2 (Übergabe, K6). |
| **Neu 11.12. (beim Bau von K2, schon vorher vorhanden):** `handleLivenessRenewal` (`/api/liveness-renewal`, öffentlich, hinter `erneuerungsGrenze` und `zumLeiter`) prüft vor der Annahme unter `cs.mu.RLock`, ob das Konto ein Mensch mit offenem Staffelrest ist und ab wann es erneuern darf. Das Konto liest es dabei nur aus `cs.accounts`. Für einen kalten Menschen mit offenem Rest antwortet es deshalb 409 („no staged grant on this wallet“), obwohl der atomare Teil danach das Konto unter `cs.mu.Lock()` laden würde. | **H** (niedrig, erst ab 5 Mio. Konten) | Fail-closed: Angenommen wird nichts, die Prüfung ab Tag 7 bleibt. Aber ein kalter Mensch kann seine Lebendigkeit nicht erneuern, und sein Staffelrest bleibt gesperrt, bis ein anderer Weg das Konto lädt, etwa eine Überweisung. Fix: das Konto vor der Sperre mit Frist lesen wie in Zeile 55 (`kontoVorLesen`, `ansichtsKontoLocked`). Mit Missbrauchstest. Eigener Kern-PR, nach K2 (Übergabe, K6). |
| **Neu 11.12. (beim Bau von K2):** Außerhalb der Tests lesen 152 Funktionen in `x/humanity/keeper` `cs.accounts` direkt (`Get` oder `Range`). Gefunden sind bisher die Zeilen 50 bis 53 und 55 bis 60: Ein kaltes Konto wird dort wie eines ohne Zeile behandelt, ohne `cs.mu.Lock()` eingesetzt, oder eine Abfrage hat keine Frist. Eine vollständige Durchsicht fehlt. | **H** | Summen für den Konsens, etwa die Zahl der Menschen für das Grundeinkommen, zählen mit Datenbank in der Datenbank (`countHumanAccountsLocked`), nicht im Speicher. Fix: jede der Funktionen einordnen (Konto vorher unter `cs.mu.Lock()` geladen, oder Ansicht oder Vorprüfung?) und dabei auf Abfragen ohne Frist auf öffentlichen Wegen achten (wie Zeile 56, etwa `briefMensch`). Jeder Befund kommt in eine eigene Zeile. Als Aufruf zählt auch ein Methodenwert, etwa `cs.gruenderStand`, das `umlaufBetrag` und `umlaufBetragRoh` an `umlaufBetragMit` und `umlaufBetragRohMit` übergeben. |
| **Neu 06.12. (Nachprüfung auf #743, H12):** 24 Testskripte unter `scripts/` (Job `workflows`) starten `python3 -m http.server` auf einem Zufallsport zwischen 20000 und 39999 und warten, bis unter dem Port etwas antwortet (fünf Versuche). Lauscht dort zufällig ein fremder Prozess, kann der eigene Server nicht binden, die Schleife hält den fremden für den eigenen, und die Fälle melden ein falsches Urteil. Ein bloß belegter Port lauscht nicht und fällt nicht darunter. | **H** (niedrig, selten) | Nur die CI, kein Code der Kette. Fix: wie `test_offline_nicht_verpasst.sh` seit #743 Port 0 binden und den Port aus einer Datei lesen, mit Gegenprobe „fremder Server lauscht auf dem Port“. Eigener PR. |
| **Neu 06.12. (Prüfung des Quantengelds, B1): Das Ende eines S-Tokens lässt sich zurückdatieren.** Ab dem Ende laufen die Frist des Nachweises (P4, `quantenSNachweisFrist`, 7 Tage) und die Sperre des Pfands der Inhaberin (P3). Das Ende ist die Buchzeit der letzten Offenlegung (`quanten_w_s_offenlegen`, `quantenSIPfandEnde`, `quantenSNachweisAnlegen`), und diese Buchzeit darf `quantenWBuchSpiel` (7 Tage + 60 s) vor dem Block liegen (`quantenWBuchZeit`). Ein Erzeuger kann das Fenster des Nachweises damit schließen, bevor die andere Stelle es nutzen kann, und das Pfand der Inhaberin wird sofort frei. P4 hat das nur für die Anmeldung des Nachweises bedacht (kurzes Buchspiel, `forschung/quantengeld/DEZENTRAL.md`, P4), nicht für den Beginn der Frist. Ebenso beginnt die Haltezeit des Pfands je Präparatorin (P2, 30 Tage, schlafend) bei der Buchzeit der Abmeldung. Ein Test zeigt es; er ist heute rot und liegt darum als Patch beim Betreiber (`b1_nachweis_ende_test.patch`, 06.12., Betreiberliste E10). | **M** | Heute erzeugt nur C1 Blöcke und könnte die Anmeldung ebenso weglassen. Mit einem zweiten Erzeuger (E1) reicht ein einziger Block. Die Abhilfe ändert den Konsens und braucht einen Stichtag, also eine Ausnahme vom Feature-Stopp (Betreiberliste E10): ein kurzes Buchspiel (120 s wie bei der Bestellung) für alle Arten von W und S, deren Buchzeit eine Frist beginnt oder beendet, oder Fristen ab Ende + 7 Tage + Buchspiel. Ein Stichtag zusammen mit B2. |
| **Neu 06.12. (Prüfung des Quantengelds, B2): Die kurzen Fristen von W und S beginnen bei einer Buchzeit, die sich zurückdatieren lässt.** Die Antwortfrist einer W-Anfrage (`quantenWFristAntwort`, 600 s) beginnt beim Zufall (`Gezogen`), die Frist der Offenlegung (`quantenWFristOffen`, 30 min) bei der Antwort oder bei der Anmeldung eines S-Tokens. Diese Buchzeiten dürfen ebenfalls 7 Tage + 60 s vor dem Block liegen; `zufall` (`quanten_w_register.go`) prüft nicht einmal, dass der Zufall nach der Anfrage liegt, `antworten` nicht, dass die Antwort nach dem Zufall liegt. Ein Erzeuger kann eine Frist so ablaufen lassen, bevor der Halter oder die Validatoren handeln konnten. Bei W zählt eine verpasste Antwort als Fehlversuch (`durchgefallen`): Das Pfand der Anfrage geht an das Grundeinkommen, nach `quantenWFehlMax` Fehlversuchen ist die Note für Prüfungen gesperrt (Einlösen geht noch). Verpasst die Offenlegung ihre Frist, kommt das Pfand zurück. In beiden Fällen sind die gezogenen Stellen verbraucht; reichen die freien Stellen danach nicht mehr für eine Einlösung, stirbt die Note, und ihr Wert geht an das Grundeinkommen (`erschoepft`). Trifft es die letzte mögliche Einlösung, geschieht das sofort. Bei S endet eine abgelaufene Anmeldung ohne Fehlversuch; der Token bleibt, die Einlösung verzögert sich. Der Erzeuger gewinnt nichts; der Halter verliert Pfand und Stellen, bei W unter Umständen den Wert. | **M** | Wie B1: Heute kann nur C1 das, und C1 könnte auch einfach zensieren. Dieselbe Abhilfe und derselbe Stichtag wie B1 (Betreiberliste E10). |
| **Neu 06.12. (Prüfung des Quantengelds, B3): Die Plätze für lebende W-Noten und S-Token laufen nie ab.** Das Register nimmt höchstens 16 Noten und 16 Token (`quantenWNotenHoechstens`, `quantenWTokenHoechstens`). Eine Note oder ein Token lebt, bis er eingelöst wird oder stirbt. Der Dienst von C1 bestätigt jedem Menschen mit 1 AEQ Guthaben eine Ausgabe nach Weg A (`praegerTauglich`), höchstens 4 noch nicht geprägte zugleich; geprägte zählen nicht mehr. Ein Mensch mit 16 AEQ Deckung kann so alle Plätze einer Art belegen und jede weitere Ausgabe sperren, solange er will. Sein Geld bleibt seins, er kann einlösen. Über Weg B geht es langsamer (eine Bestellung je Mensch zugleich, Pfand). | **H** (mittel) | Wirkt heute im Hauptnetz und braucht keinen zweiten Erzeuger, anders als B1 und B2: Mit 16 AEQ, für beide Arten mit 32 AEQ, sperrt ein einzelner Mensch die Ausgabe von W und S für alle, ohne Frist und ohne Kosten außer gebundenem Geld. Kein Wert geht verloren. Nach der Prüfung von #748 (N3) von niedrig auf mittel. Ohne Konsensänderung: Der Dienst zählt je Ausgeber auch die lebenden Noten und Token (dann braucht es mehrere Menschen; Weg B bleibt offen). Mit Konsensänderung (Stichtag, Ausnahme vom Feature-Stopp): eine Grenze je Mensch auf der Kette oder eine Laufzeit. Entscheidung: Betreiberliste E11. |
| **Neu 03.12. (Nachprüfung von #221 und #222):** `pushSchlangen` (`push_reihenfolge.go`) hat keine Obergrenze und wird nie aufgeräumt. Jede Partner-Adresse, an die je gepusht wurde, behält eine Goroutine und eine Schlange mit 64 Plätzen. Ist die Schlange voll, startet jeder weitere Push eine eigene Goroutine (`push-ueberlauf`). Sie lebt bis zu zwei Fristen (höchstens rund 30 s) und hält die Nutzlast des Blocks. | **H** (niedrig) | Partner kommen nur mit `PEER_SECRET` oder Validator-Schlüssel hinzu, gleichzeitig höchstens `maxSyncPeers` = 20. Ein hängender Partner bindet trotzdem Speicher für die Blöcke der letzten rund 30 s. Fix: die Schlange schließen, wenn der Partner aus `activeSyncPeers` fällt; bei vollem Puffer den Push verwerfen, denn der Partner holt den Block per Sync. |
| **Neu 03.12. (App):** `npm audit --omit=dev` meldet noch `tar` (19 Meldungen, über `@expo/cli`) und `image-size` (2, über `metro`) als hoch. Beide laufen nur beim Bauen, nicht in der App. | R (bis 01.03.2027) | Befristete Ausnahme in `audit-ausnahmen.json` der App, geprüft von `scripts/audit_pruefen.sh` (Aequitas-App #159). Behebbar erst mit einem neueren Expo SDK. Bis zum Datum das SDK heben oder die Ausnahme neu begründen. **Stand 08.12.:** Drei neue `tar`-Meldungen (Denial of Service beim Entpacken) kamen mit derselben Frist in die Ausnahme; `tar` 7.5.24 behebt eine der alten. Seitdem 21 Kennungen unter `tar` (Aequitas-App #172, `415e0e6d`). Hinweis der Nachprüfung von #172: Neu meldet `npm audit` `minimatch` über `@expo/fingerprint` als niedrig (GHSA-3924-r96c-gp9w, nicht aus #172; das Tor prüft nur hoch und kritisch). Prüfen, ob eine neuere `minimatch` 11 im Override von `package.json` sie behebt, sonst mit dem Heben des SDK. |
| **Neu 03.12. (App, Hinweis aus der Prüfung von #159):** Die Sitzungsdaten von WalletConnect (`lib/walletconnect.ts`, darunter die Sitzungsschlüssel des SDK) liegen in `AsyncStorage`, nicht in `expo-secure-store`. `android.allowBackup` ist nicht gesetzt und damit an (Expo-Standard). Die Android-Sicherung nimmt alle App-Daten außer SecureStore mit, also auch diese. | **H** (niedrig, erst prüfen) | Seed und Wallet-Schlüssel liegen in SecureStore (Stichprobe der Prüfung). Mit den Sitzungsschlüsseln lassen sich Nachrichten dieser WalletConnect-Sitzung lesen und fälschen. Unterschreiben kann man damit nichts. Prüfen, was sonst in `AsyncStorage` liegt. Dann `allowBackup` aus oder Sicherungsregeln ohne diese Daten, und die WalletConnect-Daten in SecureStore. Eigener App-PR. **Stand 04.12.:** Sicherung und Geräteübertragung sind seit #163 aus. Richtigstellung (Prüfung von #163, Befund 1): Die AsyncStorage-Datenbank `RKStorage` lag schon vorher nicht in der Sicherung, denn die Sicherungsregeln von expo-secure-store nahmen nur sharedprefs auf. Offen bleibt: WalletConnect-Daten in SecureStore. |
| **Neu 03.12. (App, Sichtung):** `resetWalletConnectStorage` (`lib/walletconnect.ts`) leert den ganzen `AsyncStorage` (`AsyncStorage.clear()`). Der Kommentar dort sagt, nur WalletConnect nutze ihn. Inzwischen liegen dort auch Daten des Quantengelds: der verschlüsselte Zustand der Inhaberin (`aequitas.quantenS.inhaberin.zustand.*`, der Anker dazu im SecureStore), die Chiffrate der Basen und die Ablage der Präparatorin. Aufgerufen wird es beim Trennen von WalletConnect und beim Öffnen von WalletConnect aus dem Onboarding. | **E** | **Erledigt 03.12. (#160).** Davor brach `zustandLesen` ab (fail-closed): Der Zustand des Tokens auf dem Gerät ist weg. Einen Weg zurück zeigt der Code nicht. Die Seiten des Quantengelds sind in der App erreichbar. Fix: nur Schlüssel löschen, die nicht mit `aequitas.` beginnen, Kommentar anpassen, Test mit Schlüsseln des Quantengelds und `wc@2:`. Eine Liste nur der Schlüssel von WalletConnect wäre enger, ließe aber unbekannte Schlüssel des SDK stehen, und die bringen hängende Sitzungen zurück. Dafür müssen eigene Schlüssel immer mit `aequitas.` beginnen. Eigener App-PR, gleich nach #159. |
| **Neu 04.12. (App, Prüfung von #163, Befund 2):** Einige iOS-Schlüsselbund-Einträge sind ohne `THIS_DEVICE_ONLY` gespeichert. Solche Einträge können mit einer verschlüsselten Sicherung auf ein anderes Gerät wandern. | **E** | Prüfen, welche es sind und ob sie das dürfen; sonst auf `…THIS_DEVICE_ONLY` umstellen. Eigener App-PR. **Sichtung 04.12.:** Seed, private Schlüssel (Wallet, Unternehmen), Gerätegeheimnis und Quantengeld haben `WHEN_UNLOCKED_THIS_DEVICE_ONLY`. Ohne sind 14 Schreibstellen, keine mit Schlüsselmaterial: die Sprache (`LANG_KEY` in `contexts/LanguageContext.tsx`), Adressen (`ADRESSE_MERK` in `tresor.ts`, `WALLET_ADDRESS_KEY` in `wallet.ts`), die Liste der Unternehmensschlüssel (`SCHLUESSEL_LISTE`, zweimal), die Merker in `pq.ts` (`MERK`, `AUTO_VERSUCH`), in `biometricIdentity.ts` Geräte-ID (`DEVICE_ID_KEY`), Bio-Hash (`BIO_HASH_KEY`), `KETTENSCHRITT_KEY`, `GELOESCHT_KEY` und `NACHGEZOGEN_KEY`, dazu `altersbuergschaft.ts` und das Merkzeichen in `AlterNachholen.tsx`. Ans Gerät gehören vor allem Bio-Hash und Geräte-ID. Die Option im Code umzustellen reicht nicht: expo-secure-store ändert bei einem vorhandenen Eintrag nur den Wert (`SecItemUpdate` mit `kSecValueData`), nicht `kSecAttrAccessible`. Vorhandene Einträge brauchen einen Umzug (unter neuem Namen schreiben, dann den alten löschen, beim Lesen auf den alten zurückfallen), damit ein Abbruch dazwischen nichts verliert. Wirkt nur auf iOS-Installationen. **Schritt 1 erledigt mit Aequitas-App #173 (`e3677e06`):** Helfer `lib/geraetSpeicher.ts` mit Umzug, die fünf Einträge der Biometrie. **Schritt 2 erledigt mit Aequitas-App #175 (`8e0ecce`, übernimmt #174):** die übrigen neun Schreibstellen, dazu ein Wächter (`nurAmGeraet.test.ts`), der jedes Schreiben ohne die Option meldet. Folge: Bei einem Gerätewechsel kommen diese Einträge mit der Sicherung nicht mehr mit. Wallet, Tresor und Unternehmen mussten schon vorher neu eingerichtet werden; neu fehlen die Sprache, der gemerkte Hash und die Anfrage der Altersbürgschaft (wer vor der Einschreibung das Telefon wechselt, braucht eine neue Anfrage mit zwei Bürgen). **Schritt 3 erledigt mit Aequitas-App #177 (`d5650ef`, übernimmt #176):** Scheitert ein Speichern oder Löschen, melden Wallet-Tab, „Alter nachholen“ und Registrierung es, und ein neuer Versuch geht. **Schritt 4 erledigt mit Aequitas-App #178 (`9381360`):** Import und Wiederherstellen eines Unternehmens melden Speicher- und Netzfehler nicht mehr als falsche Phrase. Damit ist der Befund erledigt; offen bleibt nur die Zeile darunter (`deleteWallet` auf iOS). |
| **Neu 09.12. (App, Prüfung von Aequitas-App #174, Hinweis 1; schon vorher vorhanden):** `deleteWallet` (`lib/wallet.ts`) sieht auf iOS nicht nach, ob der Schlüssel gelöscht ist; expo-secure-store wertet dort den Status von `SecItemDelete` nicht aus. Scheitert das Löschen still, verschwindet die Wallet aus der App, der Schlüssel bleibt im Schlüsselbund: nur auf diesem Gerät und, wenn das Gerät beim Anlegen Biometrie konnte, hinter ihr. | **H** (niedrig) | Nachsehen ginge nur mit einem Lesen mit `requireAuthentication`, das bei einem verbliebenen Schlüssel nach der Biometrie fragt. Entscheiden, ob das die Abfrage wert ist. Der Kommentar an `deleteWallet` sagt es seit #175 (übernimmt #174). Eigener App-PR. |
| **Neu 09.12. (App, beim Beheben der Prüfung von Aequitas-App #174; schon vorher vorhanden):** Scheitert beim Start das Lesen der Wallet-Adresse (`getStoredAddress` wirft, etwa bei einem Fehler des Schlüsselbunds), zeigt `WalletContext` die Einrichtung. Legt die Person dort eine Wallet an oder importiert eine, überschreibt `persistWallet` den vorhandenen Schlüssel (`aequitas_wallet_secret_v1`) ohne Rückfrage. Ohne gesicherte Phrase ist die alte Wallet dann verloren. Die Adresse selbst prüft `getStoredAddress` nicht gegen ein Muster. | **E** | Fix: Vor dem Schreiben eines neuen Schlüssels nachsehen, ob schon einer da ist, und dann nicht still überschreiben; ein Lesefehler beim Start führt nicht zur Einrichtung, sondern zu einer Meldung mit „erneut versuchen“. Mit Missbrauchstest (Lesefehler, dann Anlegen). Eigener App-PR nach Schritt 3 und 4 von Befund 2, die dieselben Wege ändern. **Erledigt mit Aequitas-App #180 (`256f819`, übernimmt #179):** Ein Lesefehler oder ein Eintrag, der keine Adresse ist, führt beim Start zu einer Meldung mit „erneut versuchen“, nicht zur Einrichtung. `persistWallet` schreibt nur, wenn sich die Adresse lesen lässt und keine dasteht; sonst wirft es (`WALLET_VORHANDEN` oder den Lesefehler). `getStoredAddress` prüft das Muster (`ADRESSE_UNLESBAR`). Beim Start loggt die App nur die Art eines Lesefehlers, beim Anlegen und Importieren zeigt sie feste Texte, nie den Text eines Fehlers des sicheren Speichers. Mit Missbrauchstests (Lesefehler, dann Anlegen; vorhandene Wallet). |
| **Neu 11.12. (App, beim Vorbereiten des PR zum Befund vom 09.12.; schon vorher vorhanden):** `importWallet` mit einer Phrase und `persistMnemonic` (`lib/wallet.ts`) stoßen `pqSpaeterMerken` an: Nach `setTimeout(0)` leitet es den ML-DSA-Schlüssel ab und schreibt den Hash über `lib/geraetSpeicher.ts` in den sicheren Speicher. `lib/__tests__/wallet.test.ts` wartet darauf nicht. Die Aufgabe läuft nach dem Ende der Testdatei weiter, und Jest meldet „You are trying to `import` a file after the Jest environment has been torn down“ (auch im Log der CI). Läuft die Datei allein in einem Prozess (`--runInBand`, bei einer einzelnen Datei die Regel), setzt Jest dabei den Code 1, obwohl alle Tests grün sind. In der CI laufen die Dateien auf mehreren Prozessen, dort bleibt es bei der Meldung. | **E** | Kein Fehler der App, und die CI bleibt aussagekräftig. Aber eine Gegenprobe mit dieser Datei zeigt sich nur an den roten Tests, nicht am Code von Jest; und mit nur einem Prozess wäre auch die CI rot. Fix: Der Test wartet auf die Aufgabe oder ersetzt `pqHashMerken`, mit einer Probe, dass ein einzelner Lauf mit Code 0 endet. Eigener App-PR nach dem Befund vom 09.12., der dieselbe Testdatei ändert. **Erledigt 11.12. (App #181, `d1f341d`):** `wallet.test.ts` ersetzt `pqHashMerken` durch einen Mock, lässt den Timer nach jedem Test laufen und prüft Aufruf, Zeitpunkt, Phrase und Adresse; ein Lauf nur dieser Datei endet mit Code 0 (26 Tests). |
| **Neu 04.12. (App, Prüfung von #163, Hinweis 3):** Der Test liest das gepackte Manifest nicht namensraumbewusst. | **R** | Hinweis, kein Fehler heute. Genauer wäre, das Manifest mit aapt2 zu lesen. |
| **Neu 04.12. (App, Prüfung von #164, Hinweis 3):** Die Tests am Gradle-Task (Frist des Downloads) sind Textproben. | **R** | Ob die Frist wirkt, zeigt der Prüfstand in #164. |
| **04.12. (App, Prüfung von #168, Befund 1, schon vorher da):** `ohneKommentare` im Wächter für feste Versionen (`lib/__tests__/androidBau.test.ts`) kannte keine Slashy-Strings. Ein `'` oder `"` in `/…/` öffnete für den Wächter eine Zeichenkette bis zum Zeilenende, die Regeln auf dem Text ohne Kommentare sahen den Rest der Zeile nicht, etwa nach `def a = /'/;` die Fälle `foo {} sockets.add(s)`, `delegate.add(x)` und `extendsFrom`. | **H** (niedrig) | **Erledigt: Aequitas-App #169** (gemergt 04.12., `17467b3b`). Jeder Schrägstrich außerhalb von Kommentaren und Zeichenketten ist ein Fund, außer einem Slashy-String direkt nach `==~`. Dazu drei gleichartige Stellen, mit Groovy 3.0.24 bestätigt: einzelnes `\r`, `\` vor `\r\n`, Ende und Escapes dreifacher Zeichenketten. Die Prüfung von #169 fand einen mittleren Befund: Ab sechs Anführungszeichen in Folge schließt Groovy mit den ersten drei. Behoben in `ab533a6` (Wurf ab sechs); die Nachprüfung fand keinen hohen oder mittleren Befund. Der Hinweis der Nachprüfung (ein Gutfall mit `"""` und vier oder fünf Anführungszeichen) ist erledigt mit Aequitas-App #170 (`aec42897`). |
| **Neu 04.12. (App, beim Fix von #168 gefunden):** Code in `"${...}"` einer Zeichenkette prüft der Wächter für feste Versionen wie deren Text. Die Regeln für `ependenc` und `add` sehen etwa `"${dependencies.add(c, d)}"` nicht, und Anführungszeichen in `${...}` zerlegt der Wächter anders als Groovy. | **E** | Der Kopf des Tests nennt die Grenze (mit #169). **Erledigt: Aequitas-App #170** (gemergt 04.12., `aec42897`). Den Code von `${...}` und `$name` (auch in `"""..."""`) prüft der Wächter dort wie Code außerhalb von Zeichenketten, ohne die Ausnahmen für `dependencies {` und `sockets.add(s)`. In `${...}` sind nur Namen, Ziffern, Punkte, Kommas, runde Klammern und Leerzeichen erlaubt (die echte `build.gradle` ruft dort etwa `intdiv(1000)` auf); Anführungszeichen, Blöcke und jedes andere `$` sind ein Fund, ebenso ein Name nach `$` mit einem Zeichen außerhalb von ASCII danach. Die Differenzprüfung gegen Groovy 3.0.24 (778.231 Texte) und die Nachprüfung seiner Lexer-Regeln fanden zwei weitere Stellen, die Groovy anders zerlegt: `$/` (Dollar-Slashy-String) und `#` (Groovy liest `#!` am Dateianfang als Kommentarzeile). Beide sind dort ein Fund. Acht Gegenproben werden rot. Bekannte Grenze, im Kopf des Tests genannt: Methodennamen in Anführungszeichen (`'add' x`), `project['dependencies']`, `invokeMethod`, `evaluate`. Hinweis der Prüfung von #170: Der Zeittest hatte keine lange Zeichenkette mit vielen `$`-Stellen (gemessen linear); erledigt mit Aequitas-App #171 (gemergt 04.12., `c05acf6d`). Hingenommen (Prüfung von #171): Ein quadratischer Fehler mit sehr kleinem Faktor fällt einem Zeittest bei diesen Längen nicht auf. |
| **Neu 04.12. (CI):** Keeper-Tests mit Datenbank, die keine Gruppe in `db-tests` nimmt, und Tests mit zwei Knoten (ohne `AEQUITAS_DB_B`) liefen in der CI nie, etwa `TestAnnahmeGegenNachspielen_RealDB_*`. | **E** | Erledigt mit #713 (Doku-PR vom 04.12.): zweite Datenbank je Gruppe, Gruppe `rest` am Ende. Nachzug zur Prüfung von #713 (Befund niedrig 1): `rest` lässt alles aus, was in einem MUSTER steht. Nahm ein AUSSER mehr heraus, als eine andere Gruppe nimmt, liefe ein Test nirgends, etwa ein künftiger `TestVierKnotenQuantenXRealDB`. Jetzt nimmt `realdb` nur heraus, was `quanten` nimmt, und am Ende prüft der Schritt, dass jeder Test, jedes Fuzz-Ziel und jedes Beispiel des Pakets in einer Gruppe lief. Beim Nachprüfen gefunden: Ohne `-count=1` gibt `go test` ein gespeichertes Ergebnis wieder, samt `=== RUN` und `--- PASS`, wenn Testprogramm, Flags und Umgebung gleich sind; setup-go stellt den Go-Cache in jedem CI-Lauf wieder her. Jetzt läuft jede Gruppe mit `-count=1`, und `(cached)` in der Ausgabe macht den Job rot. Gemergt als #714 (`2e632cbe`). |
| **Neu 04.12. (CI, Prüfung von #714, niedrig 1, schon vorher da):** `go test -v` schreibt `=== RUN` auch für einen Test, der sich mit `t.Skip` überspringt. Die Prüfung am Ende von `db-tests` zählt ihn als gelaufen, ebenso die Prüfung je Gruppe auf `--- PASS`, solange ein anderer Test der Gruppe besteht. Fehlte etwa `AEQUITAS_DB_B`, übersprängen sich die Tests mit zwei Knoten still, und der Job bliebe grün. Im CI-Lauf vom 04.12. übersprangen sich 13 Tests auf oberster Ebene, alle mit eigenem Opt-in (etwa `AEQUITAS_SCALING_BENCH`, `AEQUITAS_REPRODUZIERE_DIVERGENZ`). | **E** | **Erledigt mit #717** (`837555b1`): Jeder Übersprung, auch eines Teiltests, muss in `.github/db-tests-uebersprungen.txt` stehen (heute die 13, je mit Grund), und jeder Eintrag dort muss sich überspringen; `run_group` weist MUSTER und AUSSER mit `/` ab (Hinweis 1). Die Regeln stehen in `scripts/db_tests_pruefen.sh`, 23 Fälle in `scripts/test_db_tests_pruefen.sh` (Job `workflows`). Prüfung von #717, niedrig 1: Der Fall „nur ein Teiltest lief“ prüfte eine Ausgabe, die `go test` nie schreibt (ohne die Elternzeile). Erledigt mit dem Nachzug zu #717: Der Fall nimmt die echte Ausgabe und erwartet Grün von `abschluss`; davor schützt allein `muster`. |
| **Neu 11.12. (Deploy, Prüfung von #777, Mittel 1; schon vorher vorhanden):** `deploy/deploy-c1.sh` baut auf C1 den Stand von `main` zur Zeit der Freigabe (`git fetch origin main`, `git reset --hard origin/main`), nicht den Commit, dessen CI der Lauf von `deploy-c1.yml` geprüft hat. Kommt zwischen dem Lauf und der Freigabe ein weiterer Merge auf `main`, geht dessen Code ohne die CI dieses Laufs auf C1; der Lauf des neuen Merges wartet dahinter und rollt denselben Stand ein zweites Mal aus. So geschehen am 07.12.: Lauf 47277403204 (CI an `fcaf7984` vom 04.12.) baute nach der Freigabe um 20:15 UTC `ddf5b32`; danach rollte Lauf 47895181092 denselben Stand um 20:35 UTC noch einmal aus. Ebenso am 11.12.: Lauf 48080850880 (CI an `fe544cf1`, wartete seit dem 08.12.) baute nach der Freigabe um 16:44 UTC `5cdb9b6`, den damaligen `main`, und Lauf 48775531467 (CI an `c4f46601`) nach der Freigabe um 17:13 UTC `f58eb85` (#778; Betreiberliste E12). Zum dritten Mal am 11.12. abends: Lauf 48875465705 (CI an `5109d4e3`, nach #785) baute `68ca8fe`, den damaligen `main` mit #786 und #779 (Zeile „Stand: 68ca8fe“ in Job 150314180174, 21:48–21:49 UTC), und Lauf 48881476519 (CI an `1e246169`, nach #786) rollte denselben Stand um 22:19 UTC noch einmal aus (Job 150340117238; Betreiberliste E13). | **E** | Wirkte bei jedem Deploy des einzigen Validators. **Erledigt 11.12. (#784, Plan vom 11.12., geprüft in #780 und #782):** Beide Aufrufer (`deploy-c1.yml`, `neustart-bei-null.yml`) rufen `deploy-c1.sh` über `.github/neustart/fern.sh` mit `SOLL=<Commit des Laufs>`. Das Skript baut genau diesen Commit. Vorher bricht es ab, ohne den Knoten anzufassen, wenn `SOLL` fehlt, falsch geformt ist oder nicht auf `main` liegt, und wenn der laufende Stand (`git_commit` aus `/api/status`, ohne laufenden Knoten der `HEAD` des Arbeitsbaums) nicht `SOLL` oder ein Vorfahre davon ist; unbekannt oder mehrdeutig zählt wie ein Rückschritt. Ausnahme nur beim Start von Hand (`ohne_rueckschritt_schutz=ja`), nur mit dem Kopf von `main`, im Log und im Namen des Laufs. Der Job `c1` läuft nur auf `main`; das hilft nur gegen ein Versehen auf Zweigen ab diesem Merge, denn ältere Zweige haben den alten Workflow, und ein Zweig kann die Bedingung entfernen. Für alle Zweige begrenzt die Umgebung `produktion` mit „nur `main` zulassen“ (Betreiberliste A3, teilweise) und der Blick auf den Zweig bei der Freigabe. Danach prüft `pruefe-knoten.sh` mit dem Commit des Laufs, dass der Knoten ihn meldet; sonst greift die Rücknahme. Tests im CI-Job `workflows`: `scripts/test_deploy_c1.sh`, `test_pruefe_knoten.sh`, `test_deploy_c1_workflow.py`. Läufe, die vor dem Merge gestartet sind, nutzen ihr altes Skript; keiner wartet (48829643453 am 11.12. um 17:39 UTC abgelehnt; 48875465705 und 48881476519 freigegeben und gelaufen, oben). Der Merge startet selbst einen Lauf (Betreiberliste E13). |
| **Neu 04.12. (Prüfung von #716, niedrig 1, nur Kommentare):** Die zwei Kommentare zum StateRoot in `replayTransactions` (Kern 5) sollen alle Stellen nennen, die überspringen, nennen aber nur das Überspringen wegen `ErrZustandLehntAb`. Es fehlen `register_human` (schon Mensch, Nullifier schon beansprucht, Wallet oder Nullifier fehlt), Transaktionen mit fehlenden Feldern (`transfer`, `swap_*`, Liquidität, `faucet`, `slash_equivocation`) und Ausschüttungen einer schon angewandten Runde. Bei den Tauschen steht „jeder Fehler = hardFailure“, obwohl fehlende Felder überspringen. | **E** | Kein Verhalten, nur Regel 5 (Kommentare beschreiben, was der Code tut). **Erledigt mit #718** (`4e993238`, zweiter Commit, nur Kommentare; Syntaxbaum ohne Kommentare gleich). Es fehlte noch `slash_abrechnung` (Prüfung von #718, niedrig 1, nächste Zeile). |
| **Neu 04.12. (Prüfung von #718, niedrig 1, nur Kommentare):** In der Liste der Stellen, die in `replayTransactions` überspringen, fehlt `slash_abrechnung`: Eine Abrechnung, die schon erledigt ist (`errAbrechnungSchonErledigt`), wird übersprungen. | **E** | Kein Verhalten, nur Regel 5. **Erledigt 04.12. (#720, `d75d5220`).** |
| **Neu 04.12. (beim Gegenlesen von #718, schon vorher da):** `registerAndDiscover` (`sync_blocks.go`) liest die Antwort des Seeds auf `/api/peers/register` mit `io.ReadAll` ohne feste Größengrenze, nur mit der Zeitgrenze von `httpSyncClient` (30 s). `proofServerStatusRunde` (`api.go`) liest `/health` des Proof-Servers ebenso (8 s). | **E** | Beide Adressen trägt der Betreiber ein. Ein übernommener oder fehlerhafter Dienst könnte innerhalb der Zeitgrenze viel Speicher binden. Fix: `io.LimitReader` mit fester Grenze, eine längere Antwort ist ein Fehler (fail-closed), dazu ein Missbrauchstest mit zu langer Antwort. Kern-PR. **Erledigt 04.12. mit #720 (`d75d5220`) und #724 (`de6f155a`).** #720: Acht Stellen lesen Antworten anderer Dienste nur bis zu einer festen Größe (`antwort_grenze.go`; Seed, Peers und `/health` höchstens 1 MiB), eine längere Antwort ist ein Fehler. Beim Vergleich mit einer zweiten Fassung desselben Fixes (an die Sitzung von #720 gemeldet): Kein Test zeigt, dass das Lesen bei der Grenze aufhört (Antwort ohne Ende) oder dass eine abgebrochene Antwort abgewiesen wird; `/health` darf 1 MiB groß sein und geht als `last_status` in `/api/health/combined`; beim Seed gilt eine Antwort ohne gültiges JSON weiter als Anmeldung mit leeren Listen (schon vorher so, jetzt in der nächsten Zeile). #724 (Prüfung von #720): Ein Test zeigt, dass höchstens Grenze+1 Byte gelesen werden und eine abgebrochene Antwort abgewiesen wird; `signieradresseVomPeer` (`cmd/aequitasd`) liest höchstens 1 MiB, der Rumpf von `pool-correction` höchstens 4 KiB; die Quelltext-Wache gilt für den ganzen Kern. Sie erkennt nur die Namen `resp.Body` und `res.Body` (Hinweis der Prüfung von #724; gründlicher wäre eine Prüfung über den Typ mit `go/types`). |
| **Neu 04.12. (beim Fix der Antwortgrenzen, schon vorher da):** `PeerRegistry` (`sync_blocks.go`) hat keine Obergrenze und räumt alte Einträge nie weg. `registerAndDiscover` trägt jede Adresse aus der Antwort des Seeds ein, ohne Zahlgrenze und ohne `isAllowedPeerURL`. Das prüft erst `startSyncForPeer` vor dem Sync, höchstens `maxSyncPeers`. Ist dieser Knoten selbst Seed, gibt er die aktiven Einträge in seiner Antwort auf `/api/peers/register` weiter. | **E** | Direkt anmelden kann sich nur ein Knoten, der als Validator gebunden ist, mit `PEER_SECRET` nur bei `ALLOW_PEER_SECRET_BYPASS=true`. Ein übernommener Seed könnte die Liste aber aufblähen, über mehrere Seeds weiter. Seit #720 bindet eine Antwort höchstens 1 MiB. Dazu (Prüfung von #720, schon vorher da): Eine Antwort des Seeds ohne gültiges JSON gilt als Anmeldung mit leeren Listen. Fix: nur Adressen mit `isAllowedPeerURL` eintragen, die Liste begrenzen und alte Einträge wegräumen; eine Antwort ohne gültiges JSON wie eine abgelehnte Anmeldung behandeln (neuer Versuch später). Ein Kern-PR. **Erledigt mit #728 (`ca97f227`) und #729 (`582c056e`).** Eine Antwort ohne gültiges JSON ist keine Anmeldung. Adressen aus der Antwort nur mit `isAllowedPeerURL`, höchstens 64 je Antwort. `PeerRegistry` hält höchstens 256 Einträge und räumt weg, was seit 1 h nichts gemeldet hat. Bei voller Liste verdrängt eine Anmeldung mit Signieradresse den am längsten stillen Eintrag ohne. Je Signieradresse gilt eine URL; wechselt sie, fällt nur ein Eintrag weg, den sie selbst angelegt hat (#729, Prüfung von #728, N1). Was die Prüfung von #728 als schon vorher da nannte, steht in der nächsten Zeile. |
| **Neu 05.12. (Hinweise der Prüfung von #728):** `/api/peers/register` (`api.go`) prüft nicht, wem eine URL gehört; die Leistungsprobe besteht auch ein fremder, echter Knoten. Ein gebundener Schlüssel kann deshalb die Signieradresse einer fremden URL überschreiben (schon vorher so). Mit dem `PEER_SECRET`-Bypass (nur mit `ALLOW_PEER_SECRET_BYPASS=true`) belegt keine Probe die Signieradresse. Seit der Grenze aus #728 kann ein übernommener Seed `PeerRegistry` mit Adressen ohne Nachweis voll halten (64 je Antwort; vorher wuchs die Liste ohne Grenze). `api.go` schreibt „Registered“ ins Log und ruft `startSyncForPeer`, auch wenn `PeerRegistry` die URL abweist, und URLs werden nicht klein geschrieben, `HTTPS://X` und `https://x` sind zwei Einträge (beides schon vorher so). | **M** (niedrig) | Überschreiben: Der Validator dahinter ist bis zu seiner nächsten Anmeldung (alle 30 s) kein MPC-Kandidat dieses Knotens. Verlässt der Schlüssel die URL wieder, steht der Eintrag ohne Adresse da und kann bei voller Liste verdrängt werden. Bypass: Wer das Geheimnis und die Bindungssignatur eines Validators hat, meldet sich mit dessen Adresse an. Seit #728 fällt dann dessen eigener Eintrag weg (vorher wurde seine URL überschrieben), bis er sich neu anmeldet. Volle Liste: Neue Peers ohne Signieradresse kommen nicht hinein, auch ehrliche Seeds nicht; das trifft die Verbraucher von `ActivePeers` (Weitergabe in der Antwort auf `/api/peers/register`, Quellen in `snapshot.go` und `coordinator_selfservice.go`). Validatoren mit Signieradresse kommen weiter hinein. Fix fürs Überschreiben: ein Nachweis, dass die URL zum Schlüssel gehört (eine Probe an die URL, die der Schlüssel unterschreibt); das ändert den Anmeldeweg, eigener Kern-PR. Log nur bei Erfolg; Schema und Host klein schreiben. |
| **Neu 05.12. (Prüfung von #729):** N1a: `angelegtMit` bleibt beim ersten Schlüssel, auch wenn sich die URL danach ohne Adresse meldet. Ein gebundener Schlüssel kann so die URL des Seeds anlegen, bevor dieser Knoten den Seed kennt (`registerAndDiscover` trägt ihn erst nach der Anmeldung bei ihm ein), und sie mit einem Wechsel löschen; bei voller Liste kommt der Seed dann nicht zurück. H4: Kein Test bemerkt, wenn der Schutz `alt == url` in `register` fehlt; ohne ihn verliert ein Herzschlag die MPC-Angabe. | **E** | **Erledigt mit #732 (`0b09ed69`):** `angelegtMit` fällt weg, sobald sich eine bekannte URL ohne Adresse oder mit einer anderen meldet; dazu ein fester Test für den Herzschlag. Prüfung ohne Befund; Hinweis H1: Ein übernommener Seed kann die URLs eines Schlüssels weitermelden, nach dessen Wechseln bleiben sie als Einträge ohne Adresse bis zu 1 h (nichts Neues gegenüber H1 der Prüfung von #728). |
| **Neu 03.12. (biometric, Hinweise aus der Prüfung von #134):** `tests.yml` hebt pip ohne Version und Hash (`pip install --upgrade pip`). `alter-modell-messen.yml` installiert seine Pakete ohne Hash, meist ohne Version. `torch` kommt in `tests.yml` und im Dockerfile des Vergleichsdienstes zwar mit fester Version, aber ohne Hash aus dem CPU-Index von PyTorch. | **H** (niedrig) | Lieferkette. In der CI liefe ein manipuliertes Paket ohne Geheimnisse und nur mit Leserechten, `torch` aber auch im Image des Vergleichsdienstes. Fix: pip und `torch` mit Hash (eigene Datei je Paketquelle, `--require-hashes`), die Pakete des Messlaufs ebenso. Eigener PR in biometric. Die Testwerkzeuge (pytest, httpx) tragen seit #134 Hashes. Im selben PR ein Hinweis aus der Nachprüfung von #134. Befund: `scripts/pytest_bericht_pruefen.py` liest die Datei nach `getsize` ohne feste Grenze. Fix: `f.read(GROESSTE + 1)` und die Länge prüfen, dann gilt die Grenze für jeden Dateityp. Im Job ist der Pfad fest. **Teil erledigt 04.12.:** `pytest_bericht_pruefen.py` liest höchstens `GROESSTE + 1` Bytes, für jede Art von Datei (biometric #137, `53c8ca08`). Der Nachzug zu dessen Prüfung testet auch `main()` und nimmt als Mindestzahl nur ASCII-Ziffern (#138, `784c8462`). Offen bleiben pip, `torch` und der Messlauf: Dafür muss die Sitzung `download.pytorch.org` erreichen, und das ist gesperrt. |
| **Neu 03.12. (Website, Nachprüfung von #698):** `ladeGleichgewicht` (`x/humanity/keeper/assets/landing.js`) prüft `aktiv_ab` nur auf größer als null. Ein Wert jenseits des Datumsbereichs von JavaScript ergibt „Invalid Date“ im Text, und der Ausweichweg in `texteFuer` (`toISOString`) würfe dann. | R (niedrig) | Die Zahl kommt von `/api/wirtschaft/regeln` des eigenen Knotens. Kein XSS: Die Texte gehen über `textContent`. Fix bei Gelegenheit: nur gültige Daten annehmen. Die Datei liegt unter `x/humanity/keeper`, also Kern-PR. |
| Ratenbegrenzung: `X-Forwarded-For` von jeder privaten Adresse geglaubt | **E** | Andere Container im Docker-Netz konnten einen Absender vortäuschen. **Erledigt 04.12. mit #723 (`fe5e350d`, unverändert aus #721):** nur Loopback und der eigene Proxy (`VERTRAUTER_PROXY`, ohne Variable der Containername `aequitas-caddy`). Die Meldung „vom eigenen Gateway verworfen“ kam danach nicht mehr (Prüfung von #721, niedrig 1): **erledigt mit #725 (`c62d04ac`)**, das Gateway wird vor dem eigenen Proxy geprüft. Vor dem Deploy: Betreiberliste E9. |
| Code 7: Betreiberweg für „EVM-Speicher belegt, Go nicht“ fehlt (LOW-4), Hinweis nur bei leerem Feld (INFO-7) | **H** (niedrig) | Heute nur per SQL lösbar. Robustheit, keine Lücke. INFO-8 (Fehler über Teilstrings erkannt) **erledigt mit #716** (Kern 9). |
| Code 2: Zulassung von Coordinatoren ohne Preis (#310 H1) | M | Schläft bis zur Staffel. |
| Code 3: Anwesenheit nicht aus dem Kegel | M | Das Fenster endet 15 min vor der Runde (`anwesenheitRand`). Bei einem Erzeuger sehen alle dieselben Blöcke. |
| Code 5, 6, 10; Strafbeweis aus Code 7; Folger hält Registrierungen | M | Betreffen mehrere Validatoren (Leiterwechsel, GHOSTDAG, Doppelsignatur). |
| Ratenbegrenzung: Freiliste, eigene Netze, Weiterleitungen im Klartext, Absender der Weiterleitungen, Validatoren außerhalb des Satzes | M | Betreffen nur Satzmitglieder und Weiterleitungen zwischen Validatoren. |
| `BETA_BEREITSCHAFT.md` 2: StateRoot nur gemeldet; Snapshot und Selbstheilung vertrauen C1 | M | Sicher nur mit einem annehmenden Knoten (`annahme_tor.go`). Grundursache H3, Pflicht vor einem zweiten Erzeuger. |
| `ERINNERUNG.md`: strenges Nachrechnen aller Systembuchungen, zweiter Vergleichsdienst | M | Voraussetzung für weitere Validatoren. |
| Ratenbegrenzung: Aufräumen nicht unter einer Sperre, gleichzeitig offene Prüfungen, Freiliste 60 s, volle Karten, zwei Proxys hintereinander | R | Beim Eintrag begründet. Volle Karten sperren neue Absender (fail-closed). Heute steht nur ein Proxy davor. |
| Ratenbegrenzung: Proof-Server zählt den Knoten als einen Absender | R | Entschärft seit dem 14.10. (P5): Der gemeinsame Zähler zählt erst nach der Bescheinigung des Coordinators. Ohne Gesichtsprüfung leert niemand das Budget. |
| Audit B12: `npm audit` der Entwicklungswerkzeuge | R | Laufzeit 0 Meldungen, im CI geprüft. Das WalletConnect-Bündel vor dem nächsten Neubau prüfen. |
| `BETA_BEREITSCHAFT.md` 2: libp2p im Vier-Knoten-Test nicht abgedeckt | R | Testlücke, niedrig. |
| Ratenbegrenzung: IPv6 über Caddy und docker-proxy, Netzprüfung hinter docker-proxy | B | Betreiberliste A8. |
| Code 1, 4, 8, 9; FromSync über Seeds ohne TLS | E | Strenger Modus seit 01.11., FromSync-Stichtag seit 18.10. Beim Eintrag belegt. |
| Audit B2, Stufe 3.6 (PQ) | – | Neue Funktion, schlafend. Geparkt (Betreiberliste F5). |
| **Neu 11.12. (beim Bau von K3, schon vorher vorhanden):** `reserveNoncePerItem` (`evm_rpc.go`) und `reserveOneSenderRun` (`nonce_batch_reserve.go`), erreichbar über `eth_sendRawTransaction` (öffentlich), halten die Sperre des Nonce-Shards des Absenders (einer von 2048) über Abfragen der Datenbank: beim ersten Kontakt nach dem Start `gespeicherteNonce` (`LoadNonce` und `naechsteNonceVonGelesen`), danach `ReserveNonce` mit `nonceNachtragJetzt` (nicht auf dem Weg ohne Umlauf für einfache Überweisungen). `LoadNonce` fragt ohne Kontext und ohne Frist (`cs.db.QueryRow`) und übergeht einen Lesefehler (Nonce 0); `ReserveNonce` und der Nachtrag fragen ebenfalls ohne Frist. Ist der Pool voll, warten diese Anfragen und mit ihnen jeder Absender im selben Shard. `eth_getTransactionCount` liest `LoadNonce` ohne Sperre, aber auch ohne Frist. | **H** (niedrig) | Eine Wiederholung lässt das nicht durch: Die Kette prüft die Nonce unter der Sperre (`pruefeNonceLocked`), und der Compare-and-swap in `evm_nonces` hebt nur an. Ein Lesefehler in `LoadNonce` kann die Vorprüfung mit einem zu kleinen Wert rechnen lassen; eine solche Überweisung weist die Kette ab. `naechsteNonceVonGelesen` liest ein kaltes Konto seit #785 (übernimmt #783 und #781) mit Frist (`readAccountGemeldet`). Ist die Kette nicht zu lesen, legen `gespeicherteNonce` und `eth_getTransactionCount` seit #785 (Prüfung von #783, N1) keinen Wert in die Shard und antworten wiederholbar (`nonceUnbekannt`); vorher blieb dort der Wert aus `evm_nonces` allein, nach einem verlorenen Nachtrag zu klein („nonce too high“ für die richtige Nonce, bis sich der Wert angleicht). Dafür liest jede solche Anfrage neu, je bis zu 5 s unter der Shard-Sperre. Ein Bündel liest die Untergrenze eines Absenders seit #785 (Nachprüfung von #783, H1) einmal, im Vorlauf; scheitert das, antworten dessen Posten ohne neues Lesen (`untergrenzeUnbekannt`). Ohne das läse jeder Posten neu, bei 100 Posten eines Absenders bis zu etwa 500 s. Der Vorlauf liest die Absender aber nacheinander, jeden unter seiner eigenen Shard-Sperre: Ist die Kette nicht zu lesen, wartet ein Bündel je Absender mit mindestens zwei Posten bis zu 5 s, bei 100 Posten von 50 Absendern bis zu etwa 250 s (Prüfung von #785, B2). Die übrigen Abfragen binden je Anfrage eine Goroutine und einen Shard ohne zeitliche Grenze (AGENTS.md, Sicherheit 2). Fix: mit Frist lesen, nicht unter der Shard-Sperre warten (auch nicht im Vorlauf eines Bündels, oder dort eine Frist für den ganzen Vorlauf) und einen Lesefehler in `LoadNonce` melden statt 0, wie seit #783 bei der Kette. Mit Missbrauchstest (voller Pool). Eigener Kern-PR. |
| **Neu 11.12. (beim Bau von K4, schon vorher vorhanden):** `quantenWPraegerTauglich` (Zeile 57) las das Validator-Register über `quantenWBetreiberVon`, also `validatorZuSignieradresseCtx` mit `cs.dbExecCtx(ctx).Query(…)`, ohne `cs.mu`. `dbExecCtx` liest dabei das Feld `cs.activeTx` ohne `cs.mu`, wie in Zeile 53. Und `sqlExecutor` kennt nur `Query` ohne Kontext: Die Frist von 5 s, die der Kommentar nannte, griff nicht, und bei vollem Pool wartete die Anfrage ohne Grenze auf eine Verbindung. Außerhalb der Tests rufen in `x/humanity/keeper` 132 Stellen `dbExecCtx` oder `dbExec`; welche davon ohne `cs.mu` laufen, ist nicht durchgesehen. | **H** | Folgen wie in Zeile 53 (im Fenster von `setActiveTx` bekommt ein fremder Aufrufer die Transaktion des Blocks) und wie in Zeile 56 (keine zeitliche Grenze). Fix: ohne `cs.mu` nur über den Pool und mit Frist lesen; die übrigen Aufrufer einordnen, zusammen mit der Durchsicht aus Zeile 61. Mit Missbrauchstest. **Erledigt für `quantenWPraegerTauglich` 11.12. (#786, Kern):** `validatorZuSignieradresseVorLesen` liest nur über `cs.db` (`QueryContext`), höchstens `kontoAnsichtFrist` lang; die Kette liest das Register weiter über `dbExecCtx` (unter `cs.mu`, in der Transaktion des Blocks). Tests: `praeger_tauglich_test.go` (voller Pool, Fenster von `setActiveTx`, neben Blöcken unter `-race`). Offen: die übrigen Aufrufer. |
| **Neu 11.12. (beim Bau von K5, schon vorher vorhanden):** `getConfigValueExistsCtx` und `getConfigValueExistsDB` (`state.go`) werten jeden Lesefehler als „Schlüssel fehlt“ (`"", false`). So sichern `runAtomicWithOutbox`, `runAtomicDistributionWithOutbox`, das Nachspielen (`block.go`) und `snapshotForRollback` vor einem Vorgang die Schlüssel, die in die StateRoot eingehen (`last_ubi_at`, `letzterCheckpointSchluessel`). Scheitert das Lesen an einem Datenbankfehler und rollt der Vorgang danach zurück (jeder Fehler in `fn`, ein abgewiesener Block), löscht `restoreFromRollbackLockedCtx` den Schlüssel aus `chain_config` (über den Pool, festgeschrieben), obwohl es ihn gab. Ebenso liest `StateRoot` die beiden Schlüssel mit `getConfigValueDB`, das einen Lesefehler als leeren Wert nimmt (`GetLastUBIAt` dann 0, „nie gelaufen“), und `speicherKorbMarkeLesen` meldet nach einem Lesefehler „keine Marke“ ohne Fehler. | **H** (selten, Wirkung hoch) | Braucht einen Lesefehler der eigenen Datenbank, nicht nur einen vollen Pool (der wartet), etwa beim Neustart von Postgres oder bei einer abgelehnten neuen Verbindung. Dann fehlt `last_ubi_at` in der Datenbank, oder die StateRoot trägt einen falschen Wert: Der Knoten weicht ab. Fix: `sql.ErrNoRows` von anderen Fehlern trennen; bei einem anderen Fehler bricht der Vorgang ab, bevor er etwas ändert (fail-closed), und `StateRoot` rechnet nicht mit einem geratenen Wert. Mit Missbrauchstest (Lesefehler, danach ein Vorgang, der zurückrollt). Eigener Kern-PR. **Teil 1 erledigt 11.12. (#789, Kern):** `configWertOderFehlt` trennt `sql.ErrNoRows` von jedem anderen Fehler. Scheitert die Sicherung, beginnen `runAtomicWithOutbox` und `runAtomicDistributionWithOutbox` nicht, das Nachspielen weist den Block ab (wie bei einem gescheiterten Begin), und `snapshotForRollback` und `speicherKorbMarkeLesen` melden den Fehler. Test: `config_lesefehler_test.go` (ein Vorgang, der nach dem Lesefehler zurückrollt, löscht `last_ubi_at` nicht mehr). **Teil 2 erledigt 12.12. (#805, Kern, übernimmt #804, #803 und #791):** `StateRoot` und `stateRootMitCheckpoint` geben bei einem Lesefehler `""` zurück, und `ProduceBlock` baut dann keinen Block (`stateroot_unlesbar`). Das Nachspielen weist den Block bei einem Lesefehler im Vergleich der Wurzel ab, ohne eine Abweichung zu zählen. `StateRootComponentBreakdown` gibt den Fehler zurück: Der Divergenz-Wächter vergleicht nicht, `/api/debug/stateroot-components` antwortet 503. Test: `stateroot_lesefehler_test.go`, auch für die Freigabe der Nullifier, wenn der Rücklauf nach einem Abbruch beim Nachspielen gelingt (Prüfung von #803, B1). **Offen (Teil 3):** `GetLastUBIAt` liest mit `getConfigValueDB` (Lesefehler gleich 0, „nie gelaufen“) und steuert `TryLockDistribution` (dann fällt die Sperre über Knoten hinweg weg), `LetzteVerteilungsrunde`, `VerteilungsSperreAb` und `DistributionHealth`; `TimeUntilNextUBI` hat keinen Aufrufer. |
| **Neu 11.12. (Prüfung von #787, B2, schon vorher vorhanden):** Der Schnellpfad der Registrierung (`registerHumanConcurrent`) hält `cs.mu.RLock` während seiner ganzen Transaktion, und die hat bewusst keine Frist: Nach Ablauf einer Frist über die ganze Transaktion meldete `tx.Commit` einen Fehler, ohne COMMIT zu senden, und `commitOderNeustart` startete den Knoten neu. Eine fremde Zeilen- oder Indexsperre (Adresse, Nullifier) oder eine hängende Verbindung zur Datenbank hält den Weg auf, und so lange wartet ein Block vor `cs.mu.Lock()`. Begrenzt ist seit #787 nur das Holen der Verbindung (`schnellpfadVerbindungFrist`). | **H** (selten, Wirkung mittel) | Eine Sperre wartet heute ohne Grenze, solange die fremde Transaktion offen ist; eine hängende Verbindung hält den Knoten ohnehin auf. Fix: eine Grenze in Postgres für das Warten auf Sperren in dieser Transaktion (`SET LOCAL lock_timeout`). Ein Fehler danach, vor dem Commit, nimmt alles zurück (`abortWithRollback`); beim COMMIT selbst wartet die Transaktion auf keine Zeilensperre mehr. Mit Test (fremde Transaktion hält die Zeile länger als die Grenze). Eigener Kern-PR. |
| **Neu 12.12. (Prüfung von #791, H1, schon vorher vorhanden):** Beim Nachspielen zählt ein Fehler der eigenen Datenbank wie eine Abweisung des Blocks. Scheitert das Schreiben der gesammelten Konten (`sammlerSchreiben`) oder, seit #805, das Lesen der Schlüssel der Wurzel, ruft `replayTransactions` `replayMauer.merkeBlockAbweisung` auf. Nach genug Abweisungen desselben Blocks seit dem letzten erfolgreichen Nachspielen löst `loeseHeilungAus` eine Heilung aus, wenn das Netz den Block belegt führt (`mauerBelegt`), obwohl der Block nicht falsch war. | **H** (niedrig, selten) | Braucht wiederholte Fehler der eigenen Datenbank beim selben Block. Meist startet der Knoten vorher neu, weil auch der Rücklauf in die Datenbank schreibt (`zurueckrollenOderNeustart`, Code 9). Fix: Eigene Fehler beim Nachspielen zählen nicht in die Mauer, für beide Stellen zusammen. Mit Test (derselbe Block scheitert mehrmals an einem lokalen Fehler, keine Heilung). Eigener Kern-PR. |

Kurzliste für die nächste Sitzung. Die vollständige Liste steht in
`docs/ERINNERUNG.md`; diese Datei sagt, **wo die Arbeit gerade steht**.

## Erledigt seit dem 07.10.
- #303 Validator-Register Schritt 3, Teil 1 (Verlauf, Erzeuger mit Frist,
  Strafkonto, Leitung) – gemergt.
- #305 WAL-Testaufbau (Datenrennen beim Stopp) – gemergt.
- #306 Geldstrafe später und für alle gleich abrechnen (M1/M2/L3) – gemergt.
- #304 `VALIDATOR_BETREIBER_WALLET` im Verifier-Skript, Fehlermeldungen – gemergt.
- proof-server #11 und biometric #38 (Schlüssel kleiner Ordnung,
  Besitznachweis nur für den Betreiber) – gemergt.

## In Arbeit (andere Sitzung, offen als PRs)
- **#312 Bündel** aus #307–#311 (ein Deploy statt fünf), CI grün:
  - #307 L1: kein spät eingehängter Block mit Bindung oder Beweis (schlafend)
  - #308 Schritt 3, Teil 2: Validatoren-Belohnung aus der Kette (schlafend)
  - #309 GHOSTDAG: K nicht mehr aus einem lokalen Komitee (wirkt sofort,
    K bleibt 18)
  - #310 Coordinatoren nach dem Register zulassen (Baustein, schlafend;
    H1 offen: eine Bindung kostet nichts)
  - #311 Coordinator-Nachrichten mit Chain-ID (v2)
  - Offen vor dem Merge: getrennte Sicherheitsprüfung der Korrekturen im
    Bündel (läuft), dann Merge.
- Mein Zweig `claude/weiter-gehts-r7rb9w-register3b` (Teil 2) ist durch #308
  **überholt** und wird nicht weiterverfolgt.

## Code – danach
1. ~~**Komitee** (`getEpochCommittee`) aus derselben Menge wie die Belohnung
   statt aus lokal bekannten Adressen.~~ **Erledigt** (`komitee_register.go`,
   schlafend bis `erzeugerSchnittAb`; Commits 32b88cd9…d0f18980).
2. **#310 H1:** Zulassung von Coordinatoren braucht einen Preis
   (eine Bindung kostet nichts) – vor dem Staffel-Stichtag.
3. **Vor dem strengen Modus: Anwesenheit aus dem Vergangenheitskegel**
   eines Ankerblocks zählen statt aller Blöcke im Zeitfenster (#308 zählt
   `chain_blocks` im Fenster: ein Knoten mit einem Block mehr oder weniger –
   etwa an der Finalitätswand – rechnet anders und wiese im strengen Modus
   die Runde ab). Mit dem Kegel zählen nur Vorfahren des Ankers; fehlt einem
   Knoten einer, rechnet er nicht nach statt falsch. Bausteine liegen in
   `claude/weiter-gehts-r7rb9w-register3b` (`bloeckeImKegel`,
   `validatorAnkerWaehlen`, Tests). Entwurf mit Anker in der Gutschrift und
   Vorfahr-Prüfung: PR #340 (geschlossen am 23.11.2026, Basis einen Monat alt,
   nicht mehr mergebar; Zweig `claude/weiter-gehts-vm8979-kegel` bleibt).
   Blockiert war er durch HOCH 2 (Punkt 10); inzwischen gibt es signierte
   Checkpoints (`checkpoint_zertifikat.go`) und `kegel_vorfahr.go` — der
   Entwurf ist neu auf `main` aufzusetzen, nicht zu mergen.
4. **Strenger Modus** spätestens mit der Staffel; Stichtag
   `nachrechnenStrengAbUnix`, sobald `/api/wirtschaft/regeln` über mehrere
   Runden 0 Abweichungen zeigt.
5. Offener Betrieb (ohne `AUTHORIZED_VALIDATORS`) mit über 1.000
   Validatoren: fortgeschriebener statt neu gelesener Stand (Erzeugerprüfung
   und Anwesenheit).
6. **Pausierter Leiter übergibt nicht** (Prüfung von #322, INFO-1; bestand
   schon vorher): Ein Leiter, der nach einem Neustart wieder übernimmt,
   pausiert bis zu seinem ersten eigenen Block; so lange lehnen die
   Leiter-Wege netzweit wiederholbar ab, und bei zwei Validatoren ohne
   `AEQUITAS_LEITUNG_ZWEI_WECHSELN` beendet kein Wechsel das. Fix: eine
   Pause länger als `admissionStallLimit()` im Takt wie einen verlorenen
   Leistungsnachweis behandeln, also übergeben. (Ein Beobachter baut seit #322
   keine Leitung mehr auf und legt nichts in den Ausgang.)
   **Erledigt ab drei Validatoren (Zweig `claude/weiter-gehts-vm8979-leiter`):**
   Hat ein Knoten, der erzeugt, seit 2×`admissionStallLimit()` keinen
   eigenen Block gespeichert (oder trägt ihn das Register nicht), gilt er
   als „stockt“ (`eigeneBloeckeStocken`, im Takt der Leitung): er kündigt
   sich als nicht leiterfähig an und gibt als Leiter nach `StockenFrist`
   (1 min ab Antritt) geordnet ab, notfalls an einen ohne Nachweis. Der
   Empfänger nimmt jede gültige Übergabe des amtierenden Leiters an (sonst
   hing der Abgebende in einem Term ohne Leiter) und gibt selbst weiter,
   wenn er nicht taugt. Tests: `leitung_stockt_test.go`, inkl.
   Zufallslauf mit Lebendigkeit nach der Heilung.
   **Offen bei zwei Validatoren** (getrennte Prüfung, Befunde 1/3/4/5):
   ohne Wahl heilt nichts eine verlorene Übergabe – sie ist nicht
   gespeichert (Neustart verliert sie), ein Empfänger ohne Block wartet
   ohne Frist, und ein Speicherfehler schließt nicht ab. Darum dort
   weiterhin nur mit `AEQUITAS_LEITUNG_ZWEI_WECHSELN`; vorher: Übergabe
   (`offeneUebergabe`, `wartet`) in `LeitSpeicher`, Übergabe nur nach
   erfolgreichem Speichern senden, eigenes `Stockt`-Flag in der Nachricht.
   Schon vor diesem Zweig (Nachprüfung gemessen): mit Schalter endet bei zwei
   eine Netztrennung während eines planmäßigen Wechsels in etwa 1 von 60
   Zufallsläufen ohne Leiter.
   Abgabe erst, wenn der Empfänger eine Lease DIESES Terms quittiert hat
   (er kennt dann den neu gestempelten Satz) – sonst gaben zwei sich die
   Leitung zurück und hingen in Terms ohne Leiter (Nachprüfung, Befund A).
7. **Einträge in `pending_txs` ohne Annahme-Pause** (Prüfung von #322,
   INFO-2; bestand schon vorher): `DoppelsignaturErkannt` (slashing.go,
   ausgelöst von Peer-Blöcken) legt den Strafbeweis auch auf einem Beobachter
   oder pausierten Knoten in den Ausgang; läuft `strafBeweisFrisch` ab, bevor
   der Knoten erzeugt, helfen nur Resync oder Verwerfen.
   **Erledigt (Zweig `claude/weiter-gehts-hklfhc`):**
   `RetryRegistrationRecoveries` holt nach der EVM (Hash gesetzt) nichts
   nach, solange `annahmePauseGrund()` pausiert – auf jedem Knoten, nicht
   nur dem annehmenden (was ein nicht erzeugender Knoten in den Ausgang legt,
   kommt in keinen Block). Und (Prüfung von #329, INFO-13): Vor-EVM-Intents
   (`evm_tx_hash = ''`) registriert die Wiederholung **nie** mehr –
   `vorEVMIntentAufloesen` schließt sie nur: Go-Zustand hat den Menschen →
   erledigt; EVM-Spiegel zeigt ihn, Go nicht → bleibt offen für den
   Betreiber (Degraded-Hinweis); sonst → verworfen, der Nutzer reicht neu
   ein. Erst ab 10 Minuten Alter (sonst evtl. noch unterwegs); ein später
   gesetzter EVM-Hash öffnet einen verworfenen Intent wieder. Der Durchlauf
   liest höchstens 1.000 Zeilen. Tests: `registration_recovery_test.go`.
   Seit der Prüfung von #330: Als Beleg einer bestätigten Registrierung
   zählen auch `commitmentOf`, `nullifierOf` und `usedNullifiers` (= diese
   Wallet), nicht nur `isHuman` (den überschreibt der Go-Spiegel). Scheitert
   der Hash-Vermerk am Intent, legt `/api/register` eine eigene Zeile mit
   Hash an. Offen bleibt hier der Strafbeweis-Teil (`DoppelsignaturErkannt`).
   **Rest aus der Prüfung von #330** (Folge-PR):
   - **Erledigt (Zweig `claude/weiter-gehts-vm8979-wiederholung`):**
     LOW-3 (Zeilen mit Hash zuerst, dann nach `last_attempt_at` – jede
     versuchte Zeile rückt ans Ende, auch liegende Vor-EVM-Intents; Index
     `idx_registration_recovery_reihenfolge`), INFO-7 (Zählung meldet bei
     Lesefehler −1 und Health warnt, statt 0), INFO-3 (`CLEAR_REGISTRATIONS`
     und `RESET_DB_STATE` leeren `registration_recovery`), INFO-4
     (`/api/register` lehnt mit Datenbank ab, wenn der Intent nicht
     geschrieben werden kann – vor jeder EVM-Transaktion), 3. Durchgang
     INFO-1 (`COALESCE` für NULL-Spalten). Offen bleiben die Punkte unten.
   - *LOW-4 Betreiberweg:* Für den Fall „EVM-Speicher belegt, Go nicht“ gibt
     es keine Admin-Aktion (`/api/admin/registration-recovery` listet nur);
     lösen derzeit nur per SQL. Fix: geprüfte Admin-Aktion oder Runbook.
   - *INFO-7 (Rest):* Der Degraded-Hinweis erscheint nur bei leerem Feld.
   - *INFO-8 (bestand schon vorher):* „already registered“ wird über einen
     Teilstring erkannt; besser typisierte Fehler. **Erledigt 04.12. (#716,
     Kern 9):** `errors.Is(err, errSchonRegistriert)`.
   - Ein Knoten, der nie wieder erzeugt (etwa ein früherer Leiter als
     Folger), hält bestätigte Registrierungen in seiner Tabelle fest.
   - ~~*3. Durchgang, INFO-2:*~~ **Erledigt (Zweig
     `claude/weiter-gehts-vm8979-spiegel`):** Jeder Takt jedes
     Hintergrund-Arbeiters (16, nicht nur der Spiegel) läuft in `SafeCall`;
     `TestTakt_JederTaktInSafeCall` hält das für neue Takte fest.
   - ~~*2. Durchgang, INFO-5:*~~ **Erledigt:** `/api/health/combined` und
     `/api/wache` schwärzen Hex-Werte (Wallet, Hash) im Degraded-Grund und
     kürzen ihn; der volle Text steht im Log (`[DEGRADED]`).
7b. **Sperren ohne `defer` mit Aufrufen dazwischen** (Prüfung von #337,
   NIEDRIG; bestand schon vorher). Paniert etwas zwischen `Lock` und
   `Unlock`, bleibt die Sperre liegen: ein HTTP-Handler (`recoverMiddleware`)
   oder ein `SafeCall` fängt die Panik, aber `cs.mu`/`dag.mu` bleibt gesperrt
   – der Knoten steht, statt neu zu starten, und der Totmann sieht das bei
   einem einzelnen Validator nicht (kein Peer voraus).
   - **Erledigt:** der Sync-Pfad (`bekanntOderUnterFinalitaet`, Block eines
     Peers) und die Drosselung der HTTP-Panikmeldungen
     (Zweig `claude/weiter-gehts-vm8979-syncsperre`).
   - **Erledigt (Zweig `claude/weiter-gehts-vm8979-sperren`):**
     `runAtomicWithOutbox` und `runAtomicDistributionWithOutbox` (heißer
     Überweisungspfad, öffentliches RPC): eine Panik in `fn` rollt jetzt wie
     der Fehlerpfad zurück (Transaktion, Speicher aus dem Schnappschuss,
     `activeTx`), gibt `cs.mu` frei und geht weiter nach oben; scheitert das
     Zurückrollen, Neustart. `gebuehrenInsGrundeinkommen` über
     `zustandAendern` (Panik → Sperre frei, Neustart).
   - **Regel als Test:** `TestSperre_ImmerMitDefer` – nach jedem
     `Lock`/`RLock` auf `cs.mu`, `dag.mu`, `x.state.mu` folgt ein passendes
     `defer`. Die übrigen 45 Stellen stehen je Datei und Funktion in
     `sperreOhneDefer`; die Liste darf nur kürzer werden. Abbau in eigenen
     Schritten: reine Lesesperren zuerst (`defer RUnlock`), dann die
     Schreibstellen (Block-Nachspielen, Schnappschuss-Import) mit eigener
     Prüfung.
   - **Erledigt (Zweig `claude/weiter-gehts-vm8979-sperren2`):** 16 Lese-
     und kurze Stellen mit `defer` (u. a. `readAccount` – dort lief `fn`
     unter der Lesesperre –, `GetBlockByHash/-Height`, `StatusMetrics`,
     Wirtschafts-API, `bindungVorpruefen`). Test:
     `TestReadAccount_PanikGibtSperreFrei`. Noch 29 Stellen.

8. **WAL nach einem Rollenwechsel ohne Deckungsprüfung** (Prüfung von
   #322, INFO-15) – **erledigt mit #331:** Ein Knoten, der den Rest seines
   WAL nicht einspielt (Beobachter, `AEQUITAS_WAL_ENABLED` aus, Wiederanlauf
   gescheitert, keine Datenbank), startet nicht, solange das WAL Sätze über
   der Untergrenze trägt, die Absender oder Empfänger laut `wal_seq` nicht
   enthalten (`PruefeWALRest`, `main` beendet sich). Ausweg: als Validator
   mit eingeschaltetem WAL wiederanlaufen lassen, bis der Wiederanlauf
   gelingt – oder den Rest einmalig verwerfen mit
   `AEQUITAS_WAL_REST_VERWERFEN=<Kopf-seq aus der Meldung>` (eine
   stehengebliebene Variable verwirft keinen neuen Rest). So wird ein alter
   Satz nie auf einen weitergelaufenen Stand angewandt.
   - Verworfen: das Parken ungedeckter Sätze im Wiederanlauf (Prüfung von
     #331, Befunde 2 und 4): Wegen 9. (unten) traf es auch den gewöhnlichen
     Absturz und verlor bestätigte Überweisungen.
   - Betrieb: die WAL-Datei nie löschen (die Zählung begänne neu, neue Sätze
     lägen unter der Untergrenze; Prüfung von #331, INFO-6). Ein Beobachter
     mit `RESET_DB_STATE` und vorhandenem WAL startet nicht (leere
     `chain_accounts`) – dann bewusst verwerfen (INFO-7). Dasselbe gilt für
     einen Validator, dessen Wiederanlauf nach dem Reset an „unknown sender“
     scheitert, und für `RESYNC_FROM_SNAPSHOT`/Selbstheilung: Die Sperre
     läuft vor dem Import, der den Rest per Untergrenze ohnehin überholte
     (Prüfung von #331, 2. Durchgang, INFO-4). Fail-closed, lösbar mit
     `AEQUITAS_WAL_REST_VERWERFEN=<Kopf>`.
   - Ein gescheiterter Wiederanlauf sperrt den Start immer, auch wenn
     `wal_seq` keinen Rest mehr zeigt (Merker; 2. Durchgang, Befund 1), und
     ein geordnetes Beenden flusht das WAL (`FlushWALNow`, Befund 3).
9. **WAL-Wiederanlauf bucht doppelt / verliert Ausgangszeilen** (Prüfung
   von #331, Befund 1 und 2. Durchgang; HIGH, bestand schon vorher).
   **Erledigt (Zweig `claude/weiter-gehts-vm8979`, `wal_ausgang.go`):**
   - (a) Jede serielle Speicherung (`saveAccountToDBInnerCtx`,
     `saveAccountsToDBBatchCtx`) schreibt `wal_seq` monoton mit
     (`GREATEST`), nachdem die WAL-Sätze ihres Saldos haltbar sind
     (`walSeqZumSpeichern`, Frist 2 s wie der Flush).
   - (b) Die Ausgangszeile hat einen eigenen Nachweis: `wal_ausgang_vermerk`
     (eine Zeile je Satz), geschrieben in derselben Transaktion wie die Zeile
     in `pending_txs`. Fehlt der Vermerk, schreibt der Wiederanlauf die Zeile
     nach (`walAusgangNachholen`, mit Vermerk) – auch wenn beide Salden den
     Satz schon tragen. Ein Vermerk überlebt die Zeile, ein schon verblockter
     Satz bekommt also keine zweite.
   - Untergrenze `wal_ausgang_vermerk_ab` (chain_config): darunter die alte
     Regel. Gesetzt beim ersten Start mit dieser Fassung (Dateiende),
     angehoben beim Ausschalten des Speicherkorbs (Marke + 1) und von jeder
     Kompaktierungsrunde (`walKuerzenBis`, löscht die Vermerke darunter).
   - Fail-closed: Untergrenze oder Vermerk über dem, was das WAL vergibt
     (Datei ersetzt/gelöscht) → schneller Pfad aus, kein Start
     (`PruefeWALRest`). `PruefeWALRest` zählt auch Sätze ohne Zeile
     (über der Untergrenze, über der Korb-Marke).
   - **Betrieb:** Vor einem Rückschritt auf eine Fassung ohne Vermerke und
     zurück den Schlüssel `wal_ausgang_vermerk_ab` löschen (die alte Fassung
     schreibt Zeilen ohne Vermerk; sonst schriebe der Wiederanlauf sie ein
     zweites Mal).
   - Nach der Prüfung von #332: `wal_seq` über dem WAL-Kopf sperrt den Start
     vor dem Wiederanlauf (MEDIUM-1, LOW-5); nach der ersten ausgebliebenen
     Haltbarkeit schließt der schnelle Pfad und keine Speicherung wartet mehr,
     ein Stapel wartet einmal (MEDIUM-2); vor dem Nachholen einer Zeile der
     Block-Index (MEDIUM-3, nur zusätzlich – der Index wird nachgezogen und
     gekürzt, der Betriebshinweis oben bleibt nötig); `RESET_DB_STATE` leert
     die Vermerke, Verwerfen/Zustandsersatz setzt Vermerke, Untergrenze und
     `wal_seq` über dem Kopf zurück (LOW-4).
   - **Offen:** Der Verlust der WAL-Datei bleibt ein Betreiberfall (fail-closed,
     Ausweg `AEQUITAS_WAL_REST_VERWERFEN`).

10. **GHOSTDAG-Werte sind nicht konsensfest; ein Erzeuger kann die Kette
    aufblähen** (Untersuchung zu #340, HOCH 2). `blue_score`,
    `selected_parent` stehen nicht im Blockhash; Startwerte kommen aus
    Snapshot/Geschwistern von Peers und aus Stubs (lokale Spitze − 1),
    `KNIGHTDAG_ACTIVATION_HEIGHT` ist je Knoten einstellbar. Es gibt keine
    Konsensregel „höchstens ein Block je Slot und Erzeuger“: ein einzelner
    Validator kann beliebig viele Blöcke mit je einem Elternblock signieren
    und Höhe/Blue-Score der Hauptkette überholen. Für viele Validatoren
    nötig: (a) Ratengrenze je Erzeuger als Konsensregel mit Prüfung und
    Strafe, (b) ein **vom Komitee signierter Checkpoint** (mehr als 2/3 des
    Registers signieren alle N Sekunden Höhe+Hash) als Anker für Belohnung
    und Finalität – erst damit ist HOCH 2 aus #340 lösbar. Übergang
    (Vermutung): Anker muss eine Mindestzahl verschiedener gebundener
    Erzeuger in [D−600, D] im Kegel haben.
    **Erledigt (Zweig `claude/weiter-gehts-vm8979-eltern`):** Peer-Blöcke
    mit mehr als 256 oder doppelten Eltern werden vor Hash, Sperre und
    jedem Nachschlag abgewiesen (`eltern_grenze.go`); der Erzeuger bleibt
    darunter. Vorher band ein Block mit zehntausenden Eltern `dag.mu`.
    **Plan Ratengrenze** (Untersuchung 13.10.):
    - Stufe A: Block von P muss einen Zeitstempel ≥ jedem eigenen
      Elternblock + 1 s haben (in AddPeerBlock nach
      `zeitstempelRueckdatiert` und in ProduceBlock vor dem Signieren,
      dieselbe Funktion), Stichtag an der Elternzeit, schlafend.
      Voraussetzung vor dem Einschalten: `ENABLE_MULTI_BLOCK_TICK` aus bzw.
      Zusatzblöcke nur bei neuer Sekunde, `BLOCK_TIME_MS ≥ 1000` – beides
      erzeugt heute ehrlich mehrere eigene Blöcke je Sekunde. Grenzen:
      Stoß von ~241 Blöcken (±120 s Toleranz) > Finalitätstiefe 50;
      mehrere Schlüssel abwechselnd umgehen A.
    - Stufe B: je Block eine Tabelle Erzeuger → jüngste Blockzeit im Kegel
      (Maximum über die Eltern, auf ein Zeitfenster beschnitten) – fängt
      auch abwechselnde Schlüssel; engere Zeit-Toleranz auf eigenen Eltern.
    - Stufe C: Komitee-Checkpoint (siehe oben).
      **Baustein 1 (Zweig `claude/weiter-gehts-vm8979-checkpoint`):**
      `checkpoint_zertifikat.go` – Format (Domäne, Chain-ID, Höhe, Hash,
      Zeit, Epoche, Hash der Komitee-Menge), Unterschreiben, Prüfen gegen
      eine Komitee-Menge: mindestens 4 Mitglieder, mehr als 2/3, kanonisch
      (low-s, v 0/1, Kleinschrift, nach Absender sortiert), nur Mitglieder,
      erst billige Prüfungen, dann Kryptographie. Schlafend, nirgends
      angeschlossen.
      **Baustein 2 (Zweig `claude/weiter-gehts-vm8979-komitee2`):**
      `checkpoint_bindung.go` – Komitee zur Checkpoint-Zeit aus dem
      Register-Stand (`checkpointKomitee`, wie `komiteeAusRegister`, für
      jede Zeit, ohne Nebenwirkung); `checkpointGegenKette`: Block hier
      nachgespielt, Höhe/Zeit passen zum Block, höchstens 600 s alt, nicht
      aus der Zukunft, streng nach dem letzten Checkpoint, Komitee zur
      Blockzeit, nur Listen-Schlüssel (nicht der eigene), erst ab
      `erzeugerSchnittAb`, Monotonie nur über die Zeit (die Höhe ist
      aufblähbar), billige Prüfungen vor Sperre und Nachschlag, nur der
      Block-Kopf aus dem Speicher. Ein anderer Stand ergibt einen anderen
      Komitee-Hash → Ablehnung. Schlafend.
      **Baustein 3 (Zweig `claude/weiter-gehts-vm8979-checkpoint3`):**
      `kegel_vorfahr.go` (`vorfahrSuchen`, begrenzt, Lücke → kein Urteil)
      und `checkpointImTragendenBlock`: Bezugszeit = Zeit des tragenden
      Blocks, Checkpoint-Block muss in dessen Vergangenheit liegen
      (statt „hier nachgespielt“), eigene Lücke → Ablehnung. Schlafend.
      Prüfung Baustein 3 umgesetzt: Kryptographie vor der DB-Suche,
      Grenzen vor dem Lesen (Besuche, Eltern-Verweise, Ebenen),
      `errCheckpointNichtPruefbar` getrennt von „ungültig“, Definition
      „Vorfahr über Blöcke mit Zeit ≥ Grenze“ festgeschrieben.
      **Blocker vor dem Anschluss als Konsensregel:**
      1. KRITISCH: Komitee-Stand ist lokal (30-s-Takt, Wanduhr,
         Lesefehler, Umgebungsliste) – muss aus dem Register-Stand in der
         Vergangenheit des tragenden Blocks kommen, Liste konsensfest.
      2. „Letzter“ Checkpoint: der jüngste in der Vergangenheit des
         tragenden Blocks, im Zustand (StateRoot), nicht lokal zuletzt
         gesehen.
      3. „Nicht prüfbar“ im Nachspielen: zurückstellen/nachladen, nie
         ungültig, nie angenommen.
      4. Snapshot-Grenze: Snapshot muss die Köpfe der letzten 720 s bzw.
         den letzten Checkpoint mitbringen; Knoten ohne DB.
      5. Suche außerhalb von `dag.mu` (inhaltsadressiert) oder als
         rekursives CTE; Ebenen = Abfragen (bis 1024).
      6. Breiter Kegel kann Checkpoints abschalten: Suche entlang der
         Selected-Parent-Kette bzw. Checkpoint als direkter Elternteil.
      7. Transaktionssicht: derselbe `sqlExecutor` wie das Nachspielen.
      8. Unterschreib-Regel, Komitee-Cache je (Stand, Epoche).
      **Baustein 5, Mitglieds-Seite (Zweig `claude/weiter-gehts-vm8979-fahrplan`):**
      `checkpointMitunterschreiben` – unterschreibt nur eigene Sicht,
      je Slot (60 s) höchstens einen Block, nie einen älteren Slot,
      dauerhaft gemerkt vor der Unterschrift.
      **Baustein 5, Leiter-Seite (`checkpoint_vorschlag.go`):** Vorschlag vom
      Leiter unterschrieben und dauerhaft je Slot gemerkt; Mitglied nimmt
      nur den Leiter seiner Sicht an, verlangt den letzten Checkpoint in der
      Vergangenheit; Sammler je Mitglied eine Unterschrift; Beweis für
      Slot-Verbrauch; Leiterwechsel nach 5 leeren Slots (gemeldet).
      **Baustein 5b (`checkpoint_netz.go`, `AEQUITAS_CHECKPOINTS=an`):**
      Vorschlag, Unterschriften und Zertifikat über `/api/checkpoint`;
      letzter Checkpoint dauerhaft je Knoten.
      **Baustein 6 (`checkpoint_tx.go`, schlafend bis `checkpointTxAb`):**
      Zertifikat als Transaktion, letzter Checkpoint im Zustand und in der
      StateRoot. Stichtag-Sperren gelöst (Erzeuger wendet beim eigenen
      Block an, keine Zeitfrist im Konsens, Liste festgeschrieben);
      Baustein 8 (Köpfe im Snapshot) umgesetzt. Offen: Stichtag setzen
      (braucht vier Validatoren, siehe Fahrplan „Einschalten“), Obergrenze
      über Leiterwechsel hinweg, Restrisiko 30-Minuten-Grenze.
      **Fahrplan:** `docs/CHECKPOINT_FAHRPLAN.md` (mit den Entscheidungen
      für den Betreiber).
      **Vor dem Anschluss als Konsensregel (Prüfung Baustein 2, HOCH):**
      dann wäre jede lokale Abweichung ein Split. Nötig: Bezugszeit = Zeit
      des tragenden Blocks; statt „hier nachgespielt“ „in der Vergangenheit
      des tragenden Blocks“; Komitee-Stand aus dieser Vergangenheit;
      konsensfeste Liste im geschlossenen Betrieb; Unterschreib-Regel (nur
      Blöcke des eigenen Zweigs); Komitee je (Stand, Epoche) merken;
      dauerhafter Speicher des letzten Checkpoints; im offenen Betrieb
      Zufall für die Rangfolge.
      **Vor dem Anschließen (Prüfung des Bausteins, HOCH):** das Komitee
      zur Checkpoint-Zeit muss jeder Knoten gleich bestimmen (heute liest
      der geschlossene Betrieb die eigene Liste); Hash/Höhe/Zeit müssen aus
      einem lokal vorhandenen Block kommen, Zeit nahe der Einreichung und
      streng monoton zum letzten Checkpoint. Danach: Unterschriften sammeln
      (signiert, begrenzt), Zertifikat als eigene Transaktionsart in die
      Kette, dann Anker (#340) und Finalität daran.

## Audit 14.11.2026 – Stand

- Erledigt: B3, B4, B5, B6, B7, B9, B13, B14, B15, B16 (#516), B1 Knoten
  (`umzug.go`), B8 (Treuhand Form 2), V8 ohne Befund; Biometrie: B1
  Coordinator (pq: nur auf Wunsch der App), B10, B11 (biometric #120); App:
  B1, B15 (Aequitas-App #68).
- **B2** (Prüfer-Schlüssel aus dem Register ohne PQ-Schlüssel): fertig und
  schlafend -- Knoten (`pruefer_dienst_pq.go`, #518), Dienste geben
  Schlüssel und Besitznachweis heraus (biometric #121), App unterschreibt
  die Freigabe mit dem Tresor-Schlüssel (Aequitas-App #68). Reihenfolge:
  `prueferDienstPQAbUnix` setzen → Prüfer tragen ein → erst dann
  `pq_ab_unix`.
- **Stufe 3.6** (Menschsein und Grundeinkommen in den Tresor): Stichtag
  15.11.2026, 19:00 UTC -- Knoten (`umzug_pq.go`: Antrag, Widerruf und Code mit
  ML-DSA-65 der PQ-Adresse, Gesicht bleibt Pflicht), Coordinator
  (`pq_konto.py`: Umzug, Lebensnachweis, Erneuerung), App (Tresor-Seite,
  Umzug, Code, Lebensnachweis). Wächter `umzug-pq-nicht-verpasst.sh`. Auf der PQ-Adresse fehlen noch: Prüfer
  werden (B1b), Wächter setzen, Treuhand zurückholen -- für das
  Grundeinkommen braucht es keinen davon.
- **B12, Rest:** `npm audit` im Ketten-Repo nach `npm audit fix` (nur
  Lockfile, innerhalb der Semver-Grenzen): 26 Meldungen, alle in
  Entwicklungs-Abhängigkeiten (hardhat-Werkzeuge, WalletConnect/@reown,
  @coinbase/cdp-sdk). Sie gehen auf zod < 4.6.6, undici 5, @fastify/busboy 2
  und axios 1.16.0 (von @coinbase/cdp-sdk fest gepinnt) zurück; behebbar nur
  mit einem Major-Wechsel dieser Pakete in ihren Vorlagen. Laufzeit
  (`--omit=dev`): 0, im CI geprüft. Das ausgelieferte WalletConnect-Bündel
  wird nicht im CI gebaut -- vor dem nächsten Neubau prüfen.

## Ratenbegrenzung – bekannte Lücken
- **`X-Forwarded-For` hinter einem privaten TCP-Partner** (Prüfung von #319,
  LOW-3; seit #324 zählt der letzte Eintrag, IPv6 je /64, und jede Karte der
  Grenzen je Absender hat eine feste Höchstzahl): `clientIP` glaubt dem Kopf
  weiter, sobald die Verbindung von irgendeiner privaten Adresse kommt –
  offen für andere Container im Docker-Netz und vermutlich für
  `docker-proxy` bei Hairpin oder IPv6 auf dem veröffentlichten Port. Fix:
  nur der Adresse des eigenen Proxys glauben (feste Adresse statt
  „privat“; das Gateway der eigenen Routen ist seit #325 ausgenommen).
  Zwei anhängende Proxys: siehe unten.
- **Freiliste ohne Herkunftsnachweis** (Prüfung von #320, LOW-3; bestand
  schon vorher, seit #320 auf den Satz eingeengt): ein Satzmitglied kann
  jede öffentliche IP ankündigen und sie so von den Grenzen je IP
  freistellen lassen – auch eine geteilte Ausgangsadresse (Mobilfunk-CGNAT,
  VPN). Ein Leiter kann bei einem plausiblen Satzwechsel über `m.URLs` auch
  die URLs anderer Mitglieder setzen (leitung.go, `empfangeLease`). Fix:
  nur die TCP-Quelle freistellen, von der eine gültig signierte
  `/api/leitung`-Nachricht dieses Mitglieds kam (oder Übereinstimmung mit
  der angekündigten IP verlangen); besser noch Weiterleitungen selbst
  unterschreiben (wie für die Erneuerung, #319 MEDIUM-7).
- **Eigene Netze nur für private Adressen geprüft** (Prüfung von #320,
  INFO-11; Spielart von LOW-3): Eine öffentliche Adresse ist ohne Einstellung
  freistellbar und wird nie gegen die eigenen Schnittstellen geprüft. Liegt
  das Docker-Netz in einem globalen Präfix (IPv6 `fixed-cidr-v6` aus dem /64
  des Providers, öffentliches `bip`) oder hat die Schnittstelle nur eine
  Hostroute (Kubernetes/Calico, eth0 /32), kann ein böswilliges Mitglied das
  Gateway ankündigen; frei wäre dann alles, was ein Weiterleiter ohne Kopf
  (docker-proxy, L4-Balancer, SNAT) von dort zustellt. Das Deploy
  (`deploy/validator/docker-compose.yml`, Bridge ohne IPv6) ist nicht
  betroffen. Fix mit LOW-3: auch die angekündigte Adresse selbst nie
  freistellen, wenn sie eine eigene Adresse ist oder in einem Netz der
  eigenen Schnittstellen liegt (Hostrouten ausgenommen), und denselben
  Filter auf die beobachtete Quelle anwenden. In /32-Umgebungen das Pod- oder
  Knotennetz nie in `AEQUITAS_FREILISTE_NETZE` nennen.
- **Weiterleitungen im Klartext** (Prüfung von #319, INFO-21): Wer zwischen
  Folger und Zuständigem mithört (`http://IP:8080`) und den Ring der
  Merkliste in unter 30 s mit 20.000 gültigen Weiterleitungen leert, kann
  einen Nachweis noch einmal einspielen; er zählt dann unter dem Budget des
  echten Coordinators. Verzögert er Weiterleitungen über das Zeitfenster
  oder spielt sie vor dem Original ein, scheitern deren Nachweise und
  zählen unter der Adresse des Folgers (30 je Minute); gültige Nachweise
  bleiben davon seit #319 (LOW-24) unberührt. Abgelehnte Nachweise je Grund
  zeigt `/api/health/combined` → `weiterleitung_nachweis` (dort auch
  Uhrabweichung und unbekannte Folger). Abhilfe: TLS zwischen Validatoren.
- **Satzmitglieder bestimmen den Absender ihrer Weiterleitungen** (Prüfung
  von #319, LOW-31 und INFO-38; bewusste Annahme): Der Zuständige zählt eine
  Erneuerung mit gültigem Nachweis unter (Folger, `fuer`), und `fuer` setzt
  der Folger. Ein böswilliges Mitglied des aktuellen Satzes kann so
  beliebig viele Zähler aufmachen; gültige Nachweise bekommen ihre
  Prüfbuchung zurück (netto kein Prüfbudget) – es erreicht den Handler
  (ecrecover, Ed25519, Registerabfrage) so oft, wie es Anfragen schickt. Wo
  der Knoten direkt auf :8080 erreichbar ist, gibt ihm die Freiliste
  dasselbe schon (LOW-3 oben); hinter Caddy stellt die Freiliste nie frei,
  dort ist der Nachweis ein zusätzliches Recht. Im offenen Betrieb kommt
  jeder registrierte Mensch mit einem aufgeholten Knoten in den Satz (einer
  je Mensch). Seine Zähler liegen in einer eigenen Karte
  (`erneuerung_weitergeleitet`, höchstens 200.000 Schlüssel; `fuer` nur in
  der Schreibweise von `clientIP`, IPv6 je /64): füllt er sie, bekommen nur
  neue weitergeleitete Erneuerungen 429, bis das Aufräumen Platz schafft –
  kein anderer Endpunkt. Vertretbar, weil ein Satzmitglied die Annahme als
  Leiter ohnehin anhalten kann (Verfügbarkeit hängt am Satz, nicht die
  Richtigkeit). Auch Außenstehende füllen die Karte über ehrliche Folger,
  ein Schlüssel je Absendernetz und Folger (Prüfung von #319, INFO-41 und
  INFO-46): rund 200.000 Netze geteilt durch die Zahl der Folger, über die
  sie gehen, je ein bis zwei Minuten – ab etwa sieben Folgern billiger, als
  `ipBurst` zu füllen; dann bekommen neue weitergeleitete Erneuerungen 429,
  direkte nicht. Ein Kontingent je Folger verteilt das nur (dieselben Netze
  über alle Folger füllen alle Kontingente). Fix, falls nötig: je
  `fuer`-Netz über alle Folger begrenzen oder bei voller Karte gröber zählen
  (/48); eine Grenze je Unterzeichner hätte den Nachteil, dass ein Angreifer
  mit vielen Netzen über einen ehrlichen Folger dessen Grenze leeren kann.
- **Aufräumen: Prüfen und Löschen nicht unter einer Sperre** (Prüfung von
  #319, INFO-48; bestand schon vorher, nur Theorie): `ipBurstAufraeumen`
  entscheidet unter der Sperre des Eintrags und löscht danach; bucht genau
  dazwischen jemand, geht höchstens diese eine Buchung mit dem Eintrag
  verloren. Fix: unter der Sperre mit `CompareAndDelete` löschen und den
  Eintrag als tot markieren (`burstBuchen` lädt dann neu).
- **Weiterleitende Validatoren außerhalb des Satzes** (Prüfung von #319,
  INFO-37; gegenüber vorher keine Verschlechterung): Bloß zugelassene
  Validatoren, Bewerber und gerade entfernte Mitglieder werden nicht
  anerkannt. Ihre Weiterleitungen zählen beim Zuständigen unter ihrer
  Adresse – 30 je Minute für alle ihre Coordinatoren, und ein Angreifer mit
  einer Adresse sperrt darüber alle aus; der Folger selbst sieht nur die
  429. Aufgenommen wird meist in Sekunden; dauerhaft draußen bleiben ein
  zweiter Schlüssel desselben Menschen, ein Schlüssel ohne bekannten
  Menschen, ein Knoten mehr als 50 Blöcke zurück und einer in der
  Aufnahmesperre (10 min). Betrieb: Coordinatoren nur an Knoten richten,
  die in `/api/health/combined` → `leitung` → `mitglied: true` zeigen. Fix:
  ein Knoten außerhalb des Satzes leitet Erneuerungen nicht weiter, sondern
  antwortet 503 mit Hinweis.
- **Gleichzeitig offene gültige Prüfungen** (Prüfung von #319, LOW-35;
  Rest): Auch eine gültige Weiterleitung belegt ihren Platz im Prüfbudget
  des Folgers, bis sie geprüft ist (Körper lesen, ecrecover, Merkliste –
  Mikrosekunden; die Satzprüfung wartet seit #319 auf keine Sperre). Nur
  wer über einen Folger 600 Weiterleitungen im selben Augenblick beim
  Zuständigen ankommen lässt (600 Adressen in einem Schwall), schiebt die
  folgenden für diesen Augenblick in die Zählung des Folgers.
- Die Freiliste wird etwa einmal je Minute neu aufgebaut: wer den Satz
  verlässt, bleibt bis zu 60 s frei, neue Mitglieder sind bis zu 60 s
  begrenzt.
- **Volle Karten der Grenzen je Absender** (Prüfung von #324, LOW-6, und
  #325, INFO-6; `begrenzte_karte.go`): `registerRateLimit`, `ipBurst`,
  `rpcRateLimit`, `walletRateLimit` und `bindungRateLimit` halten je
  höchstens 200.000 Schlüssel. Ein Angreifer füllt eine davon mit wenigen
  Netzen – ein Absender belegt je Funktion einen Schlüssel (in `ipBurst` mit
  Erneuerung und Prüfbudget aus #319 bis zu sieben), ein /48 hat 65.536 /64,
  `walletRateLimit` füllen schon 8.000–17.000. Bisher war danach jeder neue
  Absender gesperrt. Seit dem
  Folge-PR zählt ein neuer Absender bei voller Karte unter seinem Netz: IPv4
  je /24, IPv6 je /48, über alle Funktionen der Karte, in einer eigenen
  Karte mit höchstens 50.000 Netzen; von einem IPv6-/32 zählen höchstens 64
  /48 je für sich, jedes weitere unter dem /32. Bei `/api/prove` zählt dann
  statt der Wallet das Netz des Absenders. Rest, bewusst so:
  (a) Solange eine Karte voll ist, teilen sich alle neuen Absender eines
  Netzes eine Grenze, über die Funktionen hinweg (zum Beispiel `/api/humans`
  und `/api/price-history` ein 30-s-Fenster je /24); eine einzige Adresse in
  einem fremden /24 kann dessen Grenze aufbrauchen. (b) Wer Adressen in
  50.000 verschiedenen /24 hat (gemietete Residential-Proxys, eine Adresse
  je /24 genügt) oder rund 770 IPv6-/32, füllt auch die Netzkarte und hält
  sie mit etwa 50.000 Anfragen je Minute – dann ist jedes neue Netz
  gesperrt (fail-closed), wie bisher bei voller Karte. Weiter nur mit einer
  Quote je IPv4-/16 (trifft große Provider) oder Verdrängen statt Sperren
  (lockert die Grenze für den Angreifer). (c) Bei voller Wallet-Karte gilt
  für neue Wallets die Grenze je Netz statt je Wallet: dieselbe neue Wallet
  kommt aus drei Netzen binnen 15 s dreimal durch; es bleiben die Grenze je
  IP bei `/api/prove` (12 je Minute) und die Bescheinigung, die der
  Proof-Server verlangt. (d) Die weitergeleiteten Erneuerungen
  (`erneuerung_weitergeleitet`, #319) haben keine Netzkarte: ihr Absender
  steht im Nachweis des Folgers, nicht in der Verbindung; voll trifft dort
  nur neue weitergeleitete Erneuerungen. Speicher: die Netzkarten zusammen
  bis etwa 100 MB ohne Buchungen; jede Buchung im Fenster kostet etwa 24 B
  dazu, gedeckelt durch die Anfragerate. Erkennbar in `/api/health/combined` →
  `grenzen_je_absender.<karte>.je_netz_gezaehlt` und `.grob`.
- **Zwei anhängende Proxys** (Prüfung von #324, INFO-4/INFO-9): `clientIP`
  nimmt den letzten Eintrag von `X-Forwarded-For` – richtig hinter genau
  einem Proxy (Caddy). Kommt ein zweiter davor (CDN, Load-Balancer), ist der
  letzte Eintrag dieser Proxy, und alle Nutzer zählen unter ihm. Dann
  braucht es eine Liste vertrauenswürdiger Proxys und den letzten Eintrag
  davor.
- **IPv6 über Caddy zählt unter dem Gateway** (Prüfung von #324, MEDIUM-5):
  `aequitas-net` hat kein IPv6; IPv6-Verbindungen an 80/443 nimmt
  docker-proxy an und reicht sie vom Gateway des Docker-Netzes an Caddy.
  Caddy setzt dann das Gateway als Absender – alle IPv6-Nutzer teilen sich
  einen Zähler. Das trifft auch Weiterleitungen (Prüfung von #319,
  INFO-43): erreicht ein Folger den Zuständigen so, zählen er und jeder
  IPv6-Angreifer unter dem Gateway; 600 gefälschte Nachweise leeren das
  gemeinsame Prüfbudget, und alle gültigen Weiterleitungen fallen in 30 je
  Minute. Abhilfe im Betrieb (siehe unten): IPv6 im Docker-Netz einschalten
  oder `"userland-proxy": false`; Leitungs-URLs (`SELF_URL`) vor der
  Staffel nur über IPv4.
- **Proof-Server zählt einen Knoten als einen Absender** (Prüfung von #324,
  Nebenbefund): Der Proof-Server begrenzt je IP (`PROVE_RATE_MAX` = 30 je
  Minute, `server.js`) und sieht nur den Knoten. Der Knoten lässt 12 je
  Minute und Absender durch – drei Absender leeren das gemeinsame Budget.
  Fix: Grenze am Knoten auf das Budget des Proof-Servers abstimmen oder den
  Proof-Server je Wallet zählen lassen (der Knoten reicht sie signiert
  durch).

- **Netzprüfung zweier Endpunkte hinter docker-proxy** (Prüfung von #325,
  INFO-7): `/api/sign-validator-challenge` und `/api/snapshot` mit
  `SNAPSHOT_RESTRICT_TO_PRIVATE_NETWORK` lassen nur private Quellen zu – das
  Gateway des Docker-Netzes besteht diese Prüfung, und über docker-proxy
  (IPv6, Hairpin) kommt jeder vom Gateway. Bewusst nicht geändert: genau so
  erreicht auch der Betreiber auf dem Host (`curl 127.0.0.1:8080`) den
  Knoten. Es schützen weiter das ausdrückliche Einschalten
  (`ALLOW_SIGN_VALIDATOR_CHALLENGE`, `SNAPSHOT_RESTRICT_…`) und
  `SNAPSHOT_TOKEN`; mit 8080 nur auf IPv4 (siehe unten) entfällt der Weg.

## Betrieb – bei dir
- **`AEQUITAS_LEITUNG=an` und gescheiterter Start** (seit #329, fail-closed):
  Ist der Signierschlüssel (`RELAYER_PRIVATE_KEY`) ungültig – fehlt er,
  erzeugt der Knoten einen – oder `AEQUITAS_LEITUNG_GENESIS` ungültig, nimmt
  der Knoten nichts an (wiederholbar abgelehnt) und führt keine
  Systemaufträge aus, statt lokal anzunehmen. Lesen geht weiter;
  `/api/register` läuft wie auf einem Folger durch die Prüfungen und scheitert
  erst an der EVM-Übergabe (`-32005`, Nonce unverbraucht) – registriert wird
  nur am annehmenden Knoten (Prüfung von #329, INFO-12). Zu sehen in `/api/health/combined` → `leitung` →
  `gescheitert: true` bzw. `annahme_pause` → `leitung_gescheitert`, im Log
  `[LEITUNG] ✗`. Nach der Korrektur neu starten. Während des Starts (bis die
  Leitung läuft) zeigt `annahme_pause` → `leitung_startet`.
- **Proxy nur im Docker-Netz** (Prüfung von #325, LOW-2): Der Knoten glaubt
  `X-Forwarded-For` nie vom Gateway seines Docker-Netzes. Ein Proxy auf dem
  Host selbst (Dienst, `network_mode: host`, über `127.0.0.1:8080` oder die
  Container-IP) kommt aber genau von dort – dann zählen alle Nutzer unter
  einer Adresse und bekommen schnell 429. Den Proxy darum als Container in
  `aequitas-net` betreiben und den Knoten per Containername ansprechen (so
  alle Caddyfiles in `deploy/`). Erkennbar in `/api/health/combined` →
  `grenzen_je_absender.eigenes_gateway.xff_vom_gateway_verworfen` und im Log
  (`X-Forwarded-For vom eigenen Gateway … verworfen`). Dieselbe Meldung löst
  auch ein Client aus, der über docker-proxy (IPv6, Hairpin) kommt und den
  Kopf selbst setzt – steigt der Zähler ohne Proxy auf dem Host, den
  nächsten Punkt prüfen. Seit #723 muss der Proxy außerdem der eigene sein:
  ein Eintrag in `VERTRAUTER_PROXY`, ohne Variable der Containername
  `aequitas-caddy`. Löst der Name nicht auf, gilt der Kopf nur von Loopback
  und festen Adressen, und alle Nutzer zählen unter der Adresse des Proxys
  (Log `[GRENZE] ⚠ eigener Proxy nicht aufloesbar`, Betreiberliste E9).
- **docker-proxy auf `[::]:8080` prüfen** (Prüfung von #324, MEDIUM-5): auf
  C1 und C2 `ss -ltnp 'sport = :8080'`. Steht dort `docker-proxy` auf
  `[::]:8080`, erreichen IPv6-Clients den Knoten am Proxy vorbei vom
  Gateway aus. Seit dem Folge-PR zu #324 glaubt der Knoten dem Gateway keinen
  `X-Forwarded-For` mehr; trotzdem 8080 nur auf IPv4 veröffentlichen
  (`-p 0.0.0.0:8080:8080`) oder in `/etc/docker/daemon.json`
  `"userland-proxy": false` setzen. Auf Boxen mit Caddy muss 8080 gar nicht
  öffentlich sein.
- `COORDINATOR_BETREIBER_WALLET` und `VALIDATOR_BETREIBER_WALLET` auf den
  Boxen setzen (die Deploy-Workflows übernehmen die alte Umgebung, die neuen
  Variablen kommen nicht von selbst). Ohne sie stellt der Dienst keinen
  Besitz-/Bezeugungsnachweis aus (gewollt, fail-closed).
- Nach dem Deploy von biometric #38: die Coordinator- und
  Personhood-Schlüssel von proof1 **sofort** auf der Kette unter deiner
  Betreiber-Wallet eintragen – oder `COORDINATOR_SIGNING_KEY` /
  `VALIDATOR_SIGNING_KEY` rotieren. Vorher ausgestellte Nachweise gelten sonst
  weiter (der Satz hat kein Datum).
- proof-server #11 vor oder zusammen mit #38 ausrollen (die Workflows lesen
  die Schlüssel jetzt aus `/coordinator/inventory` und `/matching/health`).
- `coordinator_keys` / `validator_keys` auf C1 auf Schlüssel kleiner Ordnung
  prüfen; vor einem Image-Update der Verifier deren `.env` prüfen.
- Stichtage (eure Entscheidung): `validatorRegisterAb`, `registerLeserAb`,
  `erzeugerSchnittAb` (erst wenn `/api/status` → `erzeuger_ohne_bindung`
  leer ist), Staffel, strenges Nachrechnen. Nur geschlossener Betrieb
  (`AUTHORIZED_VALIDATORS`) ist für die Register-Stichtage freigegeben.
- Ein Beobachter (`AEQUITAS_BEOBACHTER=1`) darf in keinem Leitungs-Satz
  stehen (`AEQUITAS_LEITUNG_GENESIS` anderer Knoten, registrierter
  Validator): er baut keine Leitung, die anderen hielten ihn für ein
  Mitglied, das nie antwortet (bei zwei Validatoren nimmt dann niemand an).
  Er warnt beim Start laut, wenn er seine Adresse im Genesis-Satz findet.
- Freiliste der Ratenbegrenzung (#320): Validatoren, deren `SELF_URL` ein
  Name (`https://<domain>`) oder eine private/Tailscale-Adresse ist, werden
  nicht mehr freigestellt; ihre Weiterleitungen laufen beim Leiter in die
  Grenze je IP. Private Netze nur gezielt freigeben:
  `AEQUITAS_FREILISTE_NETZE=100.64.0.0/10` (CIDR, durch Kommas getrennt),
  nie das Docker-Netz des Knotens (Gateway, docker-proxy, Proxy). Der Knoten
  verwirft selbst, was zu weit ist (IPv4 kürzer als /8, IPv6 kürzer als /16)
  oder ein Netz seiner eigenen Schnittstellen berührt, und sagt es einmal im
  Log (`AEQUITAS_FREILISTE_NETZE: … -- ignoriert`). Abgewiesene Adressen
  stehen einmal je Mitglied im Log (`[LEITUNG] ⚠ … wird nicht von der
  Ratenbegrenzung freigestellt`). Anfragen mit `X-Forwarded-For`,
  `Forwarded` oder `X-Real-IP` sind nie freigestellt.
- Staffel-Stichtag (#319, INFO-22): erst setzen, wenn **alle** Validatoren
  eine Version mit unterschriebenen Weiterleitungen fahren. Ein alter Folger
  unterschreibt nicht; steht der Zuständige hinter Caddy, zählt er dessen
  Weiterleitungen unter der Adresse des Folgers, und ein einzelner Absender
  sperrt dann alle Coordinatoren dahinter aus.
- Außerdem aus `ERINNERUNG.md`: C2 / zweiter unabhängiger Betreiber,
  App 1.10.0 als Release, Altersmodell, `PROOF_SERVER_URLS` und
  `CHAIN_SERVICE_TOKEN` auf dem Server, Impressum und Datenschutz,
  Verantwortlicher, DSFA-Punkte, Kanzlei, Ökonom, Pilot.

## Umbau zur einen Liste (Aufträge des Betreibers vom 12.12.2026)

Nächster Doku-PR nach #805 (Wortlaut der Aufträge: `docs/SITZUNG_UEBERGABE.md`). Diese Datei wird
die einzige Liste aller offenen Punkte und Fehler aller vier Repos; `BETREIBER_LISTE.md` zieht
unverändert ein und wird Verweis. Aufbau: Regeln (jeder Punkt einmal, feste Nummer, Spalte „Wer“
mit Sitzung und PR, jeder PR ändert die Liste); 1. Reihenfolge; 2. Betreiberliste; 3. Fehler im
Code (Spalte Nr. = alte Zeilennummer, Erledigtes ins Archiv); 4. weitere Punkte ab Nr. 109;
5. ältere Einzelheiten unverändert (Code verweist darauf). Gesichtet, aufzunehmen: die Listen der
Übergabe, `UMSTELLUNG.md` (QA/QK, 5), `forschung/quantengeld/OFFEN.md`, `OPEN_TASKS.md`,
`AUFBAU_FAHRPLAN.md`, `STICHTAGE_VOR_GENESIS.md`, offene Abschnitte in `CHAIN_ID_WECHSEL`,
`ENTSCHEIDUNG_EINMALIGKEIT`, `KREDIT_STUFE1_ZAHLUNGSZIEL`, `UNTERNEHMEN_KONZEPT`,
`SKALIERUNG_DEZENTRAL`, `KONSENS_UND_AUSFUEHRUNG_2026`, `CHECKPOINT_FAHRPLAN`, `VERIFIER_PRINZIPIEN`
1b, `PILOT_WEG_B`, Mitbestimmung, alte Audits, Launch- und Migrationsreste (prüfen), Forschung
(Iris, Quantengeld), biometric #73 und `DATENSCHUTZ_PHASE2` 6, proof-server
`BIO_MODUS_UMSTELLUNG`; neu: App unlesbare Schlüssel nach Biometrie-Wechsel (#796), App #186
Sprachpunkte, App #182 Folger. Danach AGENTS.md in allen vier Repos.

Einzelheiten dieser neuen Punkte (aus der Übergabe vom 12.12., Prüfung von #804, B1):

- **Reihenfolge:** erst ein App-PR (Lese-Lücke in expo-secure-store, #796): nach einem Wechsel der
  Biometrie unlesbare Schlüssel. Dann **QA1b/QA1c** (`03fec03` aus `claude/sharp-hamilton-u5hlfu`
  aufteilen; Fach „unlesbar“: kein Senden; Render-Test, Lint-Warnung), dann **QA1d**, dann Kern
  **QK1**.
- **App #186:** je Sprache Anrede, Wort für Wallet, pt/fr Name des Codes.
- **App #182:** Folger lehnt trotz Buchung des Leiters ab.
