# Archiv der Übergabe: 07.12.2026

Erledigtes aus `docs/SITZUNG_UEBERGABE.md`. Der aktuelle Stand steht dort.

## Gemergt

Am 07.12., mit „Squash and merge“ und der vollen SHA, der Baum danach gleich
dem des geprüften Kopfs. Kern-PRs auf das Wort des Betreibers vom 04.12.
abends ohne Abkühlzeit (Ausnahme von Regel 3, Wortlaut in D5 und in jedem PR).
#747 steht im Archiv vom 06.12., die PRs der Quantengeld-Sitzung in deren
Abschnitt der Übergabe.

| Repo | PR | Inhalt |
|---|---|---|
| Aequitas | #751 | Kern, Schritt 9 der Übergabe (Prüfung von #727, Hinweis 1): `runtime.Goexit` unter `cs.mu` startet auch in `zustandAendern` und im `defer` von `replayTransactions` neu. Ein Merker `regulaer` zeigt den regulären Ausgang; in `replayTransactions` steht er direkt vor jedem `return` nach `dag.state.mu.Lock()`, und jedes solche `return` gibt nur Bezeichner oder Literale zurück (Quelltextwache). `panikNeustart` meldet einen Goexit nicht mehr als Panik (`panikGrund`). Dazu `OFFEN.md` (Zeile 7b erledigt; zwei neue Zeilen, beide schon vorher vorhanden: Commit-Fehler in `ProduceBlock` und in `flushWALBatch`, obwohl der Commit geschah), Übergabe, Archiv vom 06.12., Betreiberliste D6. Geprüft von `session_01TjisVyzgQphKKA6LoxALpU` (Kommentar `7476397251`: Punkt 1 niedrig, Hinweise H2 bis H5), alles im PR behoben; Nachprüfung am Kopf `e3678fb7` ohne offenen Punkt (`7482167492`). CI 16 von 16 grün. Squash `dc673d76`. |

## Nachgetragen

- **#746** (gemergt am 06.12.): Prüfung nach dem Merge (`7476397591`) und
  Nachprüfung (`7482167856`) von `session_01TjisVyzgQphKKA6LoxALpU`: kein
  Befund. H1 ist in der Beschreibung von #746 behoben, H2 mit #751. Nichts ist
  offen.
