# Archiv der Übergabe: 03.12.2026 abends und 04.12.2026

Erledigtes aus `docs/SITZUNG_UEBERGABE.md`. Der aktuelle Stand steht dort.

## Gemergt

- Am 03.12.: Aequitas #710 (Doku und Regeln), Aequitas-App #159 bis #162,
  biometric #134, proof-server #37 (siehe auch das Archiv vom 03.12.).
- Am 04.12., jeweils mit „Squash and merge“ und der vollen SHA, der Baum
  danach gleich dem des geprüften Kopfs (bei #712 und #714 der Diff, weil ihr
  Zweig hinter `main` lag):

| Repo | PR | Inhalt |
|---|---|---|
| Aequitas | #711 | Kern 1: Das Nachspielen überspringt `register_human` nur bei „schon registriert“ |
| Aequitas-App | #163 | Android-Sicherung und Geräteübertragung aus |
| Aequitas-App | #164 | Nachzug zu den Prüfungen von #162 und #163 |
| Aequitas-App | #165 | Nachzug zur Prüfung von #164 (Wächter für feste Versionen) |
| Aequitas-App | #166 | Nachzug zur Prüfung von #165: Der Wächter weist `add` auch auf einem Empfänger ab; seine Laufzeit wächst nicht mehr mit dem Quadrat der Länge |
| Aequitas-App | #167 | Nachzug zur Prüfung von #166: Die Ausnahme `sockets.add(s)` gilt nur als eigene Anweisung |
| Aequitas-App | #168 | Nachzug zur Prüfung von #167: „}“ vor `sockets.add(s)` zählt nicht (Befehlskette `foo {} sockets.add(s)`) |
| Aequitas-App | #169 | Nachzug zur Prüfung von #168: Der Wächter zerlegt wie Groovy (Slashy-Strings, `\r`, dreifache Zeichenketten). Befund 1 (mittel) der ersten Prüfung in `ab533a6` behoben. Gemergt hat die Prüfsitzung des Nachtrags auf das Wort des Betreibers, nach grüner CI (`17467b3b`) |
| Aequitas | #713 | Doku vom 04.12. (Übergabe, Betreiberliste, `OFFEN.md`, Archiv) und CI `db-tests`: zweite Datenbank je Gruppe, Gruppe `rest`. Gemergt auf das Wort des Betreibers („Direkt mergen“) nach grüner CI (`4bf66f8c`). Die Prüfung kam vor dem Merge (15:44 UTC, Merge 15:53 UTC), ohne hohen oder mittleren Befund; ihr niedriger Befund ging in #714 |
| Aequitas-App | #170 | Der Wächter für feste Versionen prüft Code in GStrings (`${...}`, `$name`) wie Code außerhalb von Zeichenketten und weist `$/` und `#` ab; Differenzprüfung gegen Groovy 3.0.24. Dazu nennt der Kommentar in `release-apk.yml` die echte APK-Größe (~265 MB). Prüfung ohne hohen oder mittleren Befund, CI grün (`aec42897`) |
| Aequitas-App | #171 | Nachzug zur Prüfung von #170: Der Zeittest des Wächters prüft lange Zeichenketten mit vielen `$`-Stellen. Prüfung ohne hohen oder mittleren Befund, CI grün (`c05acf6d`) |
| Aequitas | #712 | Kern 2: Scheitert nach einem Fehler das Zurückrollen, startet der Knoten unter der Sperre neu. Prüfung ohne hohen oder mittleren Befund, CI grün. Gemergt am Tag des Öffnens auf das Wort des Betreibers: „Alles Kerne auf einmal nicht ein pro Tag“. Der Zweig enthielt #713 nicht; geprüft, dass der Merge genau den Diff des PR bringt (`7fa78f78`) |
| Aequitas | #714 | Nachzug zur Prüfung von #713: In `db-tests` läuft jeder Test in einer Gruppe (am Ende geprüft) und nie aus dem Go-Cache (`-count=1`). Prüfung ohne hohen oder mittleren Befund, CI grün. Der Zweig enthielt #712 nicht; der Merge bringt genau den Diff des PR (`2e632cbe`) |

Die Übergabe, die diese Prüfsitzung auf dasselbe Wort schrieb, wurde
Aequitas #713. Auf dessen Zweig kam danach, auf das Wort des Betreibers, der
vollständige Doku-Stand dieser Sitzung (bis dahin nur als Patch beim
Betreiber).

## App-Bau 1.35.1

- Der erste Release-Bau (Lauf 47202307803) scheiterte: `tasks-vision` stand
  auf „latest.release“ und zog 1.3.0. Die verlangt minSdk 28, die App hat 24.
  Jetzt steht die Version fest auf 1.2.3, und das Handmodell hat dieselbe
  SHA-256 wie auf dem Server.
- Neuer Lauf 47287012757 auf `aequitas-app` `767c761` (mit #160 bis #164):
  `build` grün. Den Lauf 47223024497 brach dabei `concurrency` in
  `build-apk.yml` ab. Nach der Freigabe des Betreibers signiert und am 04.12.
  auf sein Wort veröffentlicht (Lauf 47350659530, Release v1.35.1).

## Verlorene Doku-Commits vom 03.12.

Die Commits `504fe835` und `ec613bb7` (Übergabe, Betreiberliste, `OFFEN.md`,
CI-Gruppe `rest`) kamen nie auf GitHub: #711 belegte den einzigen erlaubten
Zweig, und der Container der alten Sitzung wurde abgeräumt. Der Doku-PR vom
04.12. holt sie nach. Lehre: Lokale Commits, die nicht auf den Zweig können,
sofort als Patch an den Betreiber geben.

## CI `db-tests`

- Tests mit zwei Knoten wie `TestAnnahmeGegenNachspielen_RealDB_*` liefen in
  der CI nie. Kein Gruppenmuster nahm sie (`_RealDB$` passt nicht auf
  `_RealDB_` mitten im Namen), und es gab keine zweite Datenbank.
- Jetzt hat jede Gruppe zwei Wegwerf-Datenbanken (`DATABASE_URL`,
  `AEQUITAS_DB_B`). Die Gruppe `rest` am Ende nimmt jeden keeper-Test, den
  keine Gruppe davor nimmt. Lokal mit PostgreSQL 16: alle Gruppen grün,
  `rest` in 133 s.
- `TestZweiProduzenten_RealDB_*` überspringen weiter bewusst, außer mit
  `AEQUITAS_REPRODUZIERE_DIVERGENZ=1`: Sie zeigen einen offenen Fehler mit
  zwei Erzeugern.
