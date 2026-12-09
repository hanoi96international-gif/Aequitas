# Archiv der Übergabe: 09.12.2026

Erledigtes aus `docs/SITZUNG_UEBERGABE.md`. Der aktuelle Stand steht dort.

## Gemergt

Am 09.12., mit „Squash and merge“ und der vollen SHA, der Baum danach gleich
dem des geprüften Kopfs.

| Repo | PR | Inhalt |
|---|---|---|
| Aequitas | #767 | Kern, Zeile 37 von `OFFEN.md`, gesperrter Weg. Übernimmt #766 unverändert per Cherry-Pick (Archiv 08.12., „Kern“). Scheitert eine Registrierung in `runAtomicWithOutbox` nach `SaveNullifier`, nimmt jedes Zurückrollen mit dem Schnappschuss (Fehler vor dem Commit, Commit ohne Wirkung, Panik oder `runtime.Goexit` in fn) den neu eingetragenen Nullifier aus `cs.nullifiers` (`mitZuruecknahme`, `saveNullifierNeu`, `blockRollbackSnapshot.neueNullifier`). Geprüft von `session_011TNNxDcDR67JxsZoSiznaL`: Prüfung 7529264111 am Kopf `e727845e` (kein Fehler im Code; Punkte 1 bis 7, drei niedrig, vier Hinweise), Nachprüfung 7530301979 am Kopf `52932c5d` (zwei neue Hinweise), zweite Nachprüfung 7542599748 am Kopf `8891f21d` (nichts offen). Alles im PR behoben. Gegenproben N1 bis N11, W1 und W2 13 von 13 rot, dazu C und G zur Nachprüfung; die Gegenproben der Prüfsitzung wie erwartet (F als Gegenstück zu G grün). CI 16 von 16 grün. Squash `18fb9fc5` um 06:32 UTC, Baum gleich dem Kopf `8891f21d`. |

## Kern

- **Merge von #767:** Nach der zweiten Nachprüfung („Mergen: ja“) und mit fertiger, grüner CI;
  der Betreiber schrieb dazu im Gespräch „Ja mergen“.
- **Zeile 43 geteilt:** Der Entwurf (`7f0b7269`, etwa 550 Zeilen im Kern) war für einen PR zu
  groß. Teil 1 (Überweisung und WAL-Schnellpfad, dazu der CI-Schritt unter `-race` mit Datenbank)
  kam als eigener PR; Teil 2 (Stapel und Registrierung) folgt danach.
- **Verweise auf `OFFEN.md`:** Die Kommentare von Teil 1 nennen den Eintrag mit seinem Text statt
  mit „Zeile 43“, wie der Test zu Zeile 37 in #767. Sechs ältere Testkommentare nennen `OFFEN.md`
  noch mit einer Zeilennummer (`rlock_leser_test.go`, `snapshot_nullifier_test.go`,
  `nullifier_schreiber_test.go`, `nullifier_abfrage_test.go`); sie kommen in den PR zu den vier
  Tests mit Lesern, der zwei dieser Dateien ohnehin ändert.
- **Zwei neue Befunde** vom Durchsehen zu Zeile 43 stehen jetzt in `OFFEN.md` (vorher nur in der
  Übergabe): `handleWirtschaftKonto` lädt über `gruenderStand` ein kaltes Konto ohne Sperre und
  setzt es ein; die Ansichten von Quanten-W laden den Topf unter `cs.mu.RLock`.
