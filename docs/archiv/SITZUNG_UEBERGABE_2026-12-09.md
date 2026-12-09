# Archiv der Übergabe: 09.12.2026

Erledigtes aus `docs/SITZUNG_UEBERGABE.md`. Der aktuelle Stand steht dort.

## Gemergt

Am 09.12., mit „Squash and merge“ und der vollen SHA, der Baum danach gleich
dem des geprüften Kopfs (bei #769 auf #768, siehe dort).

| Repo | PR | Inhalt |
|---|---|---|
| Aequitas | #767 | Kern, Zeile 37 von `OFFEN.md`, gesperrter Weg. Übernimmt #766 unverändert per Cherry-Pick (Archiv 08.12., „Kern“). Scheitert eine Registrierung in `runAtomicWithOutbox` nach `SaveNullifier`, nimmt jedes Zurückrollen mit dem Schnappschuss (Fehler vor dem Commit, Commit ohne Wirkung, Panik oder `runtime.Goexit` in fn) den neu eingetragenen Nullifier aus `cs.nullifiers` (`mitZuruecknahme`, `saveNullifierNeu`, `blockRollbackSnapshot.neueNullifier`). Geprüft von `session_011TNNxDcDR67JxsZoSiznaL`: Prüfung 7529264111 am Kopf `e727845e` (kein Fehler im Code; Punkte 1 bis 7, drei niedrig, vier Hinweise), Nachprüfung 7530301979 am Kopf `52932c5d` (zwei neue Hinweise), zweite Nachprüfung 7542599748 am Kopf `8891f21d` (nichts offen). Alles im PR behoben. Gegenproben N1 bis N11, W1 und W2 13 von 13 rot, dazu C und G zur Nachprüfung; die Gegenproben der Prüfsitzung wie erwartet (F als Gegenstück zu G grün). CI 16 von 16 grün. Squash `18fb9fc5` um 06:32 UTC, Baum gleich dem Kopf `8891f21d`. |
| Aequitas | #768 | Außerhalb des Kerns, aus der Quantengeld-Sitzung (Zweig `claude/quantengeld-05oxix`): Die Testskripte starten ihren Testserver auf einem freien Port vom System statt auf einem Zufallsport (`scripts/testserver.sh`, dazu der CI-Schritt `test_testserver.sh`; Nachprüfung auf #743, H12). Geprüft von `session_014qgGeHtobkdNv83UJS6QU8` (Kommentare 7542128824 und 7542831675). Squash `018b5abe` um 06:45 UTC. |
| Aequitas | #769 | Kern, Zeile 43 von `OFFEN.md`, Teil 1: `transferConcurrent` und `transferConcurrentWALGesperrt` ändern kein Konto mehr, das in `cs.accounts` steht; sie setzen eine geänderte Kopie mit `SetLocked` ein, unter den Shard-Sperren und erst nach dem Commit bzw. dem WAL-Anhang. Der Job `race` führt jetzt die Tests der Schnellpfade, des WAL und der Leser mit Postgres unter `-race` aus (in der CI 96 Tests, keiner übersprungen). Tests `konto_veroeffentlichung_test.go`. Gegenproben Z1, Z4, Z5 3 von 3 rot. Geprüft von `session_011TNNxDcDR67JxsZoSiznaL`: Prüfung 7543201126 am Kopf `c4197371` ohne Punkt (eigene Gegenproben 11 von 11 rot). CI 16 von 16 grün. Squash `abd9cd17` um 08:11 UTC. Dazwischen kam #768 auf `main`; der Baum des Merges ist deshalb der Drei-Wege-Merge aus `018b5abe` und dem geprüften Kopf (`git merge-tree`), der Diff hat dieselbe `patch-id` wie der geprüfte. |

## Kern

- **Merge von #767:** Nach der zweiten Nachprüfung („Mergen: ja“) und mit fertiger, grüner CI;
  der Betreiber schrieb dazu im Gespräch „Ja mergen“.
- **Zeile 43 geteilt:** Der Entwurf (`7f0b7269`, etwa 550 Zeilen im Kern) war für einen PR zu
  groß. Teil 1 (Überweisung und WAL-Schnellpfad, dazu der CI-Schritt unter `-race` mit Datenbank)
  kam als eigener PR; Teil 2 (Stapel und Registrierung) folgt danach.
- **Merge von #769:** Nach der Prüfung („Mergen: ja“) und mit fertiger, grüner CI; der Betreiber
  schrieb dazu im Gespräch „Mergen und weiter“. Die Weiterleitung des Prüftexts hatte ein `&` als
  `&amp;` maskiert; gepostet ist das Original aus der Eingabe der Prüfsitzung (Vergleich nach dem
  Entmaskieren gleich).
- **Teil 2** (Stapel und Registrierung) kam als #771. Beim Bau fiel ein älterer Fehler auf, jetzt
  in `OFFEN.md`: `registerHumanConcurrent` legt für eine kalte Adresse mit Zeile ein neues Konto an
  und überschreibt die Zeile (erst ab 5 Mio. Konten). Er kommt in den PR zu den kalten Konten.
- **Verweise auf `OFFEN.md`:** Die Kommentare von Teil 1 nennen den Eintrag mit seinem Text statt
  mit „Zeile 43“, wie der Test zu Zeile 37 in #767. Sechs ältere Testkommentare nennen `OFFEN.md`
  noch mit einer Zeilennummer (`rlock_leser_test.go`, `snapshot_nullifier_test.go`,
  `nullifier_schreiber_test.go`, `nullifier_abfrage_test.go`); sie kommen in den PR zu den vier
  Tests mit Lesern, der zwei dieser Dateien ohnehin ändert.
- **Zwei neue Befunde** vom Durchsehen zu Zeile 43 stehen jetzt in `OFFEN.md` (vorher nur in der
  Übergabe): `handleWirtschaftKonto` lädt über `gruenderStand` ein kaltes Konto ohne Sperre und
  setzt es ein; die Ansichten von Quanten-W laden den Topf unter `cs.mu.RLock`.
