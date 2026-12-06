# Archiv der Übergabe: 06.12.2026

Erledigtes aus `docs/SITZUNG_UEBERGABE.md`. Der aktuelle Stand steht dort.

## Gemergt

Am 06.12., jeweils mit „Squash and merge“ und der vollen SHA, der Baum danach
gleich dem des geprüften Kopfs. Kern-PRs auf das Wort des Betreibers vom 04.12.
abends ohne Abkühlzeit (Ausnahme von Regel 3, Wortlaut in D5 und in jedem PR):

| Repo | PR | Inhalt |
|---|---|---|
| Aequitas | #737 | Kern, nur ein Test: Nachzug zur fünften Nachprüfung von #735 (H1, H2). Die Wache meldet `RLocker`, `NewCond`, `sync.Locker` und `sync.Cond`; die Kommentare sagen, dass die Regeln nur den Namen vergleichen. Die Prüfung fand einen niedrigen Befund (N1: die Locker-Regel las nur Rümpfe, nicht Signaturen und Paketebene) und drei Hinweise (H1: Methodenwerte auf Paketebene; H2: Punkt-Import von `sync`; H3: Reichweite in Sicherheit 2); N1, H1 und H2 behebt ein zweiter Commit, H3 die berichtigte Beschreibung. Die Nachprüfung fand keinen Befund und drei Hinweise (H1: Punkt-Import mit Rohtext-Pfad; H2: ein veraltetes Zitat in der Beschreibung; H3: `abhilfe` fiel bei einem unbekannten Zusatz still zurück); H1 und H3 behebt ein dritter Commit, H2 die berichtigte Beschreibung. Die zweite Nachprüfung fand keinen Befund. `db-tests` war im ersten Durchgang rot (`TestFlushWALBatch_FailureRequeuesForRetry`: der Flush-Arbeiter leert die Schlange, die der Test zählt; nicht von diesem PR) und nach einem Neustart des Jobs grün; Ursache und Fix stehen einmal auf dem PR, der Fix kommt als eigener PR (`OFFEN.md`, Tests). CI grün (`e3eec2fa`) |
| Aequitas | #738 | Doku nach #737: Übergabe, `OFFEN.md` (sieben neue Zeilen vom 06.12., gefunden beim Vorbereiten von Schritt 5 der Übergabe und in den Testläufen), dieses Archiv. Prüfung ohne hohen, mittleren oder niedrigen Befund, drei Hinweise (H1: die Grenze der Wache, eigenes Interface und anderer Name, stand nicht in ihrem Kommentar, sondern in der Beschreibung von #737; H2: ein Platzhalter in dieser Zeile; H3: „Punkt 5“ statt „Übergabe, Schritt 5“); alle behebt ein zweiter Commit. Die Nachprüfung fand keinen Befund und einen Hinweis (H4: die Beschreibung nannte noch 149 statt 150 Zeilen), behoben in der Beschreibung. Danach waren die schreibende Sitzung und ihre Prüfsitzung nicht mehr erreichbar; die Sitzung vom 06.12. vormittags übernahm den PR, eine weitere getrennte Sitzung prüfte H4 nach (ein Hinweis, H5: der Abschnitt „Prüfung“ nannte die alte Prüfsitzung; behoben in der Beschreibung) und dann H5 (ohne Befund). CI grün (`21b33c8e`) |
| Aequitas | dieser PR | Doku nach #738: Übergabe (die Zweige `lokal/…` lagen nur im alten Container und sind weg, die Patches hat der Betreiber), `OFFEN.md` (dasselbe an den drei Stellen „lokal vorbereitet“), Betreiberliste D6, dieses Archiv. Prüfung ohne hohen, mittleren oder niedrigen Befund, zwei Hinweise (H1: die Zeit unter „Stand“ lag nach dem Commit; H2: die Rückgabe der Patches stand nicht in der Betreiberliste, jetzt D6); beide behebt ein zweiter Commit. |
