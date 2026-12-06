# Archiv der Übergabe: 06.12.2026

Erledigtes aus `docs/SITZUNG_UEBERGABE.md`. Der aktuelle Stand steht dort.

## Gemergt

Am 06.12., jeweils mit „Squash and merge“ und der vollen SHA, der Baum danach
gleich dem des geprüften Kopfs. Kern-PRs auf das Wort des Betreibers vom 04.12.
abends ohne Abkühlzeit (Ausnahme von Regel 3, Wortlaut in D5 und in jedem PR):

| Repo | PR | Inhalt |
|---|---|---|
| Aequitas | #737 | Kern, nur ein Test: Nachzug zur fünften Nachprüfung von #735 (H1, H2). Die Wache meldet `RLocker`, `NewCond`, `sync.Locker` und `sync.Cond`; die Kommentare sagen, dass die Regeln nur den Namen vergleichen. Die Prüfung fand einen niedrigen Befund (N1: die Locker-Regel las nur Rümpfe, nicht Signaturen und Paketebene) und drei Hinweise (H1: Methodenwerte auf Paketebene; H2: Punkt-Import von `sync`; H3: Reichweite in Sicherheit 2); N1, H1 und H2 behebt ein zweiter Commit, H3 die berichtigte Beschreibung. Die Nachprüfung fand keinen Befund und drei Hinweise (H1: Punkt-Import mit Rohtext-Pfad; H2: ein veraltetes Zitat in der Beschreibung; H3: `abhilfe` fiel bei einem unbekannten Zusatz still zurück); H1 und H3 behebt ein dritter Commit, H2 die berichtigte Beschreibung. Die zweite Nachprüfung fand keinen Befund. `db-tests` war im ersten Durchgang rot (`TestFlushWALBatch_FailureRequeuesForRetry`: der Flush-Arbeiter leert die Schlange, die der Test zählt; nicht von diesem PR) und nach einem Neustart des Jobs grün; Ursache und Fix stehen einmal auf dem PR, der Fix kommt als eigener PR (`OFFEN.md`, Tests). CI grün (`e3eec2fa`) |
| Aequitas | dieser PR | Doku nach #737: Übergabe, `OFFEN.md` (sieben neue Zeilen vom 06.12., gefunden beim Vorbereiten von Schritt 5 der Übergabe und in den Testläufen), dieses Archiv. Prüfung ohne hohen, mittleren oder niedrigen Befund, drei Hinweise (H1: die Grenze der Wache, eigenes Interface und anderer Name, stand nicht in ihrem Kommentar, sondern in der Beschreibung von #737; H2: ein Platzhalter in dieser Zeile; H3: „Punkt 5“ statt „Übergabe, Schritt 5“); alle behebt ein zweiter Commit. |
