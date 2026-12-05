# Archiv der Übergabe: 03.12.2026 abends und 04.12.2026

Erledigtes aus `docs/SITZUNG_UEBERGABE.md`. Der aktuelle Stand steht dort.

## Gemergt

- Am 03.12.: Aequitas #710 (Doku und Regeln), Aequitas-App #159 bis #162,
  biometric #134, proof-server #37 (siehe auch das Archiv vom 03.12.).
- Am 04.12., jeweils mit „Squash and merge“ und der vollen SHA, der Baum
  danach gleich dem des geprüften Kopfs (bei #712 und #714 der Diff, weil ihr
  Zweig hinter `main` lag; bei #716 der Baum selbst, `3afdfbe1`):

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
| Aequitas | #715 | Doku nach #714 (Übergabe, Archiv, Betreiberliste D5, `OFFEN.md`). Prüfung ohne hohen oder mittleren Befund; ihr niedriger Befund (Richtwert von 400 Zeilen gegen „ein PR für Kern 3 bis 9“) ist in #716 und D5 geklärt. CI grün (`1a3491d4`) |
| Aequitas | #716 | Kern 3 bis 9 als ein PR, ein Commit je Kern (Abschnitt unten), auf das Wort des Betreibers ohne Abkühlzeit. Prüfung Commit für Commit ohne hohen oder mittleren Befund; ihr niedriger Befund (Kern 5: die Kommentare in `replayTransactions` nennen nicht alle Stellen, die überspringen) kommt mit dem nächsten Kern-PR. CI grün (`4ec7f9fa`) |
| Aequitas | #717 | Nachzug zur Prüfung von #714: In `db-tests` dürfen sich nur Tests aus `.github/db-tests-uebersprungen.txt` überspringen, jeder Eintrag muss sich überspringen, MUSTER und AUSSER ohne „/“ (`scripts/db_tests_pruefen.sh`); dazu die Doku nach #716. Prüfung ohne hohen oder mittleren Befund (ein niedriger, vier Hinweise: Nachzug nach #718), CI grün. Squash-Nachricht nur aus den fünf eigenen Commits (ohne die über `-s ours` angehängten Kern-Commits); Baum gleich dem geprüften Kopf `72bc0b73` (`837555b1`) |
| Aequitas | #718 | Kern: Schreibsperren, Teil 1 (fünf Stellen mit `defer`, wo nach einer Panik kein halber Zustand bleibt; Kommentare in `replayTransactions`). Prüfung ohne hohen oder mittleren Befund (ein niedriger: `slash_abrechnung` fehlte in der Kommentarliste, Fix in #720; zwei Hinweise), CI 16/16 grün. Gemergt 30 Minuten nach dem Öffnen von der Prüfsitzung, auf das Wort des Betreibers in jener Sitzung (Ausnahme von Regel 3, Wortlaut in #719); Baum gleich dem geprüften Kopf `9e1b9229` (`4e993238`) |
| biometric | #135 | Dependabot: uvicorn 0.54.0 → 0.55.0 im Coordinator. Prüfung ohne hohen oder mittleren Befund (drei Hinweise, keiner verlangt eine Änderung), CI grün (`dacacbea`) |
| biometric | #136 | Dependabot: httpx 0.28.1 → 0.29.0 im Coordinator. Prüfung ohne hohen oder mittleren Befund (ein Hinweis), CI grün. Gemergt nach grüner CI von `main` mit #135; der Merge bringt genau den Diff des PR (`ca256958`) |
| biometric | #137 | `scripts/pytest_bericht_pruefen.py` liest den pytest-Bericht höchstens `GROESSTE + 1` Bytes weit, für jede Art von Datei (vorher `getsize`, dann alles; Hinweis aus der Nachprüfung von #134). Prüfung ohne hohen oder mittleren Befund (ein niedriger: `main()` ungetestet; zwei Hinweise), CI grün (`53c8ca08`) |
| biometric | #138 | Nachzug zur Prüfung von #137: Der Selbsttest ruft `main()` mit sieben Fällen auf, die Mindestzahl nimmt nur ASCII-Ziffern. Prüfung ohne Befund (vier Hinweise, keiner verlangt eine Änderung), CI 3/3 grün. Baum gleich dem geprüften Kopf `162aa1fc` (`784c8462`) |
| Aequitas | #720 | Kern: Antworten anderer Dienste nur bis zu einer festen Größe lesen (`antwort_grenze.go`, acht Stellen, Quelltext-Wache), Kommentar `slash_abrechnung` (Prüfung von #718, niedrig 1). Prüfung ohne hohen oder mittleren Befund, CI grün (`d75d5220`) |
| Aequitas | #723 | Kern: `X-Forwarded-For` nur vom eigenen Proxy (`VERTRAUTER_PROXY`, ohne Variable `aequitas-caddy`). Unverändert aus #721 (gleiche `patch-id`), neu über den Sitzungszweig, weil der Zweig von #721 nach #720 nicht mehr den aktuellen `main` enthielt; #721 geschlossen. Prüfung ohne hohen oder mittleren Befund, CI grün (`fe5e350d`) |
| Aequitas | #724 | Kern: Lesegrenzen nachgezogen (Prüfung von #720, niedrig 1 und 2): Test für den Lesestopp und die abgebrochene Antwort, `signieradresseVomPeer`, `attemptStoreBio`, `handlePoolCorrection`, Quelltext-Wache für den ganzen Kern. Prüfung ohne Befund (zwei Hinweise), CI grün (`de6f155a`) |
| Aequitas | #725 | Kern: Kopf vom Gateway wieder zählen und melden (Prüfung von #721, niedrig 1); die Abkürzung „jede private Adresse ist der Proxy“ nur noch in den sieben Tests, die sie brauchen (Hinweis 3). Prüfung mit einem niedrigen Befund (ein Test hatte ohne die Abkürzung keinen Zahn mehr), im PR behoben, Nachprüfung ohne Befund, CI grün (`c62d04ac`) |
| Aequitas | dieser PR | Doku: Inhalt von #719 (Ausnahme in D5) und #722 (CI-Testfall, `OFFEN.md`, Archiv), beide geschlossen; neue Übergabe, Betreiberliste E9, Kommentar im `deploy/Caddyfile` (Prüfung von #721, Hinweis 2) |

Die Übergabe, die diese Prüfsitzung auf dasselbe Wort schrieb, wurde
Aequitas #713. Auf dessen Zweig kam danach, auf das Wort des Betreibers, der
vollständige Doku-Stand dieser Sitzung (bis dahin nur als Patch beim
Betreiber).

## Schreibsperren, Teil 1: vom Patch zu #718

Die Sitzung von #717 schrieb den Kern-PR „Schreibsperren, Teil 1“ und gab
ihn am Nutzungslimit als Patch an den Betreiber. Der Betreiber lud ihn in
die nächste Sitzung hoch; sie setzte ihn unverändert mit `git am` auf `main`
nach #717 und öffnete ihn als #718 (04.12., 21:21 UTC). So ging nichts
verloren.

## Kern 3 bis 9 (#716)

Geschrieben am 02. und 03.12. (Sitzung „Weiter“), am 04.12. per `git
cherry-pick -x` aus `claude/weiter-2ttz7w` auf `main` nach #715 gesetzt.

| Kern | Commit (Ursprung) | Inhalt |
|---|---|---|
| 3 | `ab65dda9` (`188b9b3f`) | 24 Lesesperren mit `defer`, ohne Panik gleichwertig; fast nur Einrückung |
| 4 | `3357e0ae` (`f535725a`) | Test: Bündel-Antworten der RPC müssen zum eigenen Eintrag gehören |
| 5 | `76e7ebd5` (`a779691b`) | Test für den Genesis-Wächter; zwei StateRoot-Kommentare in `replayTransactions` beschreiben, was der Code tut |
| 6 | `12f88a7f` (`802d291b`) | Toter Code: 29 nie benutzte Funktionen, Variablen und Felder |
| 7 | `d1ef4d2f` (`1364a582`) | `NeuesteBlockZeit` und die Sperre der Leistungsprobe mit `defer`; die Sperrprüfung erfasst `TryLock`/`TryRLock` |
| 8 | `5dcd2d05` (`89c52d29`) | Nach dem Zurückrollen blieb `humanCount` (`TotalHumans`, `TotalSupply`) um eins zu hoch |
| 9 | `eb8155f3` (`ee3e23f7`) | INFO-8: Die Wiederholung der Registrierung erkennt „schon Mensch“ am Fehlerwert, nicht am Text |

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
