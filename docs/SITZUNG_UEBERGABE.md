# Übergabe für die nächste Sitzung

**Zuerst lesen.** Nur der aktuelle Stand, höchstens etwa 150 Zeilen
(AGENTS.md). Nach jedem Merge und jedem größeren Schritt aktualisieren und
pushen. Erledigtes steht in `docs/archiv/` (bis 02.12.2026 und vom 03.12.).
Was nur der Betreiber tun kann, steht nur in **`docs/BETREIBER_LISTE.md`**.

Stand: 04.12.2026 (Prüfsitzung zu App #169). Die Abschnitte ab „Zweig
`claude/weiter-2ttz7w`“ sind vom 03.12.; was seitdem gemergt ist, steht unter
„Live“.

## Auftrag des Betreibers (02.12.2026)

> „Alle Fehler müssen behoben werden bevor wir weiter machen mit Quantengeld etc“

- **Zuerst Fehler beheben und aufräumen.** Neue Funktionen ruhen, bis die Liste
  unten abgearbeitet ist. Im Kern gilt zusätzlich der **Feature-Stopp** aus
  AGENTS.md bis zur externen, menschlichen Prüfung.
- Grund: `docs/ANALYSE_UEBERBLICK_2026-12-02.md` (Befunde H1–H4, M1–M4, N1,
  Empfehlungen in Abschnitt 6, Nachträge in Abschnitt 8 und 9).

## Live

- Kette neu ab Genesis 15.11.2026 16:00 UTC (`aequitas-1926-1794758400`), ein
  Validator (C1), ein Vergleichsdienst, Coordinator im Einzelbetrieb.
- C1 läuft mit `7bbb98c` (seit 01.12. 15:11 UTC). Was danach gemergt wurde, hat
  keinen Deploy-Pfad. App v1.35.0 (02.12.).
- Der Standardzweig ist geschützt in Aequitas (`main`) und Aequitas-App
  (`aequitas-app`), `docs/github/MAIN_SCHUTZ.md`. In biometric und proof-server
  erst mit einem bezahlten Plan (A2).
- **Gemergt seit 03.12.:** Aequitas #710 (Doku und Regeln), #711 (Kern 1),
  App #159 und #161 bis #168 (Android-Bau: tasks-vision fest auf 1.2.3,
  Handmodell geprüft, Wächter für feste Versionen; #163: keine Sicherung der
  App-Daten).
- **App #169** (Wächter zerlegt wie Groovy: Slashy-Strings, `\r`, dreifache
  Zeichenketten): zwei Prüfungen anderer Sitzungen als Kommentar. Befund 1
  (mittel) der ersten ist in `ab533a6` behoben, die Nachprüfung fand keinen
  hohen oder mittleren Befund (Differenzprüfung mit Groovy 3.0.24, 56.512
  Fälle). Am 04.12. mit „Squash and merge“ gemergt (`17467b3b`), CI grün.
  Offen als Hinweis: ein Gutfall mit `"""` und vier oder fünf
  Anführungszeichen fehlt.
- biometric #134 und proof-server #37: Stand am 04.12. nicht nachgesehen
  (diese Sitzung hatte keinen Zugriff auf die beiden Repos).
- **Nächster App-PR:** Code in `"${...}"` (GString) prüft der Wächter in
  `lib/__tests__/androidBau.test.ts` wie Text; `ependenc`- und `add`-Regeln
  greifen dort nicht. Eigener PR mit eigener Prüfung.
- **Offen: Aequitas #712 (Kern 2,** Neustart, wenn das Zurückrollen
  scheitert), geöffnet 04.12., Prüfkommentar vorhanden. Merge frühestens
  05.12. (höchstens ein Kern-PR pro Tag), dann Kern 3 bis 7 je einzeln.
- Von hier aus nicht erreichbar: `aequitas.digital`. Live-Werte liefern die
  Workflows (`wache.yml`, `pruefstand-live.yml`).

## Zweig `claude/weiter-2ttz7w`, noch nicht gemergt

**Aequitas, Doku und Regeln (kein Kern), PR #710:** Analyse, Regeln,
Betreiberliste, Sichtungen, Invarianten, Audit-Anfrage, Notfallplan, ein
Test-Skript mit `ci.yml`-Zeile, in `wache.yml` nur Name und Kommentar.

**Aequitas, Kern**, je ein eigener PR in dieser Reihenfolge:

| # | Commit | Inhalt |
|---|---|---|
| 1 | `626ec7f6` | Fehler: `register_human` wurde beim Nachspielen auch bei Datenbankfehlern übersprungen. Jetzt nur, wenn die Wallet schon ein Mensch ist, sonst geht der ganze Block zurück. Missbrauchstest mit echter Datenbank, 4 Gegenproben rot |
| 2 | `9b2ecdbb` | Fehler: Scheiterte nach einem Fehler das Zurückrollen, lief der Knoten mit unsicherem Speicher weiter. Jetzt Neustart unter der Sperre. Tests mit und ohne Datenbank, Quelltexttest, 4 Gegenproben rot |
| 3 | `188b9b3f` | 24 Lesesperren mit `defer`, ohne Panik gleichwertig. +233/−179, fast nur Einrückung: `git show -w` zeigt +124/−70 |
| 4 | `f535725a` | Test: Bündel-Antworten der RPC müssen zum eigenen Eintrag gehören |
| 5 | `a779691b` | Test für den Genesis-Wächter (mit `ci.yml`-Zeile). Der StateRoot-Kommentar in `block.go` beschreibt jetzt, was der Code tut; der Syntaxbaum ohne Kommentare ist unverändert |
| 6 | `802d291b` | Toter Code: 29 nie benutzte Funktionen, Variablen und Felder (28 Dateien, +91/−343, nur Löschungen) |
| 7 | `1364a582` | Fehler: `TryRLock` in `NeuesteBlockZeit` und die Sperre der Leistungsprobe ohne `defer`; nach einer Panik blieb die Probe-Sperre liegen (jede weitere Probe 429). Die Sperrprüfung erfasst `TryLock`/`TryRLock` bei jeder Sperre. Missbrauchstests, 9 Gegenproben rot. Braucht 3 (dieselbe Testdatei) |

**Reihenfolge nachgeprüft (03.12.):** Auf `origin/main` erst der Doku-PR, dann
die Kern-Commits 1–6 als Cherry-Pick: kein Konflikt, Endstand gleich dem alten
Zweig. `a779691b` braucht die `ci.yml`-Zeile aus dem Doku-PR. Jeder
Zwischenstand baut, `go vet` sauber, keeper- und `realdb`-Tests grün (Archiv).
Kern 7 lässt sich danach ohne Konflikt anwenden, keeper-Tests mit `-race`
grün. Die Kern-Commits 1–7 liegen lokal und in der Historie des Sitzungszweigs.

**biometric #134, proof-server #37, App #159:** Inhalt und Commits stehen in
den PRs. Die Prüfbefunde sind behoben und nachgeprüft (PR-Kommentare).

**So in PRs bringen** (Betreiber am 03.12.: „Alles ausdrücklich erlauben“, D4):
1. Je ein PR für die Doku in Aequitas, für biometric und für proof-server.
2. Danach die Kern-Commits 1–7 **je einzeln**, je mit **Sicherheitsprüfung
   durch eine andere Sitzung** (Ergebnis als PR-Kommentar). Gemergt frühestens
   am Kalendertag nach dem Öffnen, höchstens ein Kern-PR pro Tag.
3. Ohne weitere Zweige nacheinander über den Sitzungszweig:
   `git checkout -B claude/weiter-2ttz7w origin/main`, die Commits des PRs per
   `git cherry-pick`, `git merge -s ours --no-edit origin/claude/weiter-2ttz7w`,
   normal pushen. Nie Force-Push. Der Zweig trägt die alten Commits dann nur in
   der Historie: Gemergt wird deshalb nur mit „Squash and merge“ (A14).
4. Bis zum 22.12. fertig werden: Am 23.12. zieht C1 um, der Ziel-PR ändert
   ebenfalls Kern-Dateien (`docs/UMZUG_C1_2026-12-23.md`, Betreiberliste E7).

## Fehler beheben: nächste Schritte (Reihenfolge)

1. **17 Schreibsperren ohne `defer`** (`sperreOhneDefer`, 15 Funktionen).
   Kein bloßes `defer`: Unter `Lock` ändert der Code den Zustand, nach einer
   Panik gäbe das `defer` einen halben Zustand frei. Je Stelle prüfen:
   - Ändert der Code unter der Sperre nichts, was andere lesen: `defer` reicht,
     Nachweis wie bei `188b9b3f`.
   - Sonst Neustart unter der Sperre: für `cs.mu` mit `zustandAendern`
     (`atomic_abschluss.go`); für `dag.mu` fehlt das Gegenstück noch.
   - `AddPeerBlock` (2 Stellen) gibt die Sperre absichtlich vor Kanal-Sendungen
     frei („Fix 2“). Eigener, vorsichtiger Schritt, zuletzt.
   - Missbrauchstest je Muster: Panik unter der Sperre, dann muss der Neustart
     kommen (`atomicNeustart` ersetzen wie in `zurueckrollen_neustart_test.go`).
2. **`X-Forwarded-For` nur vom eigenen Proxy glauben** (`OFFEN.md`, Abschnitt
   „Ratenbegrenzung“). Heute glaubt `clientIP` jeder privaten Adresse außer
   dem Gateway. Stimmt die Proxy-Adresse nicht, zählen alle Nutzer als einer
   und bekommen 429. Darum zuerst klären, wie der Knoten die Adresse seines
   Proxys sicher erfährt (Caddy als Container in `aequitas-net`, siehe
   `deploy/`), dann ändern und den Angriff testen: ein anderer Container setzt
   den Kopf.
3. **Registrierungs-Wiederholung** (`OFFEN.md`, Code 7): INFO-8 (Fehler über
   Teilstring, besser typisiert, mit Gleichwertigkeitsnachweis), INFO-7 (Rest).
   LOW-4 nur als Anleitung für den SQL-Weg: Eine neue Admin-Aktion wäre ein
   zustandsändernder Endpunkt und fällt unter den Feature-Stopp.
4. **Expo SDK heben (App), vor dem 01.03.2027:** Dann laufen die Ausnahmen
   für `tar` und `image-size` in `audit-ausnahmen.json` ab, und die CI der App
   wird rot. Die Doku zu SDK 54 steht nicht mehr auf docs.expo.dev. Eigener,
   großer Schritt mit vollem Testlauf und neuem Build; kein Kern.
5. **Stichtage vor der Genesis entfernen** (`docs/STICHTAGE_VOR_GENESIS.md`):
   je Stichtag ein Kern-PR, samt Wächter, dessen Test, `ci.yml`-Zeile und
   `/api/status`-Feld. Nachweis: Nachspielen ab Block 1 auf dem Server mit
   derselben StateRoot. Erst nach den PRs oben.
6. **Neben dem Kern, sobald #159 und #134 gemergt sind** (je ein eigener PR,
   Funde aus `OFFEN.md` vom 03.12.): App zuerst, `resetWalletConnectStorage`
   löscht den Zustand des Quantengelds (**H**); dazu WalletConnect-Daten und
   Android-Sicherung. biometric: pip und `torch` ohne Hash. Die Website
   (`aktiv_ab`) ist Kern und reiht sich ein.
7. **`dbExec()` entfernen:** später, rein mechanisch (bewusst stehen gelassen).

**Nicht in einer Sitzung lösbar:** Grundursache H3 (Annahmeweg neu bauen,
externe Prüfung), Pflicht vor einem zweiten Erzeuger (`annahme_tor.go`).

## Angehalten (nicht weiterbauen)

- **Stichtag Mitbestimmung (15.12.2026):** Zwischenstand `9220d3ab` liegt nur
  auf `origin/claude/trusting-johnson-ixavz5`. Ein neuer Stichtag fällt unter
  den Feature-Stopp. Auf `main` schläft sie (`mitbestimmungAbUnix = math.MaxInt64`).
- Quantengeld (Wege B und C), Iris-Station, PQ Stufe 1: Betreiberliste F.

## Arbeitsweise (vom Betreiber festgelegt)

- Antworten auf Deutsch, mit „du“. Bei allem, was eine Freigabe braucht, den
  Link schicken. Mergen und Veröffentlichen nur auf ausdrückliches Wort des
  Betreibers und nach den Regeln in AGENTS.md.
- Nie Geheimnisse im Chat erfragen. Keine Impressum-Daten erfinden. Das Repo
  ist öffentlich: keine persönlichen Daten, keine Angriffsanleitungen.
- Push nur auf den Zweig der Sitzung, **nie Force-Push**, keine Zweige löschen,
  keine Historie umschreiben. Squash-Merge mit der vollen 40-stelligen SHA.
- Jeder PR hat den Abschnitt **Sicherheit** (5 Fragen aus AGENTS.md). Zu jeder
  neuen Prüfung ein Missbrauchstest. Gegenprobe durch Mutation: die Regel
  zurückdrehen, dann muss der Test rot werden.
- Toten Code und Umbauten nachweisen: Syntaxbaum ohne Kommentare vergleichen
  (`go/parser` mit Modus 0, `go/printer`), staticcheck mit `GOTOOLCHAIN=go1.27.4`.
- Lokale Go-Tests: zuerst `df -h /`, bei vollem Platz `go clean -cache`. Nach
  einem Neustart des Containers ist PostgreSQL aus: `pg_ctlcluster 16 main
  start`. Datenbank-Tests (`_RealDB`) laufen nur mit `AEQUITAS_TPS_BENCH=1` und
  `DATABASE_URL=postgres://postgres:postgres@localhost:5432/aeq_ci_realdb?sslmode=disable`,
  sonst werden sie übersprungen. Einrichtung: Archiv, Abschnitt „Unruhe
  im Vier-Knoten-Test“.
- Leserechte auf GitHub gehen über `gh api`. Einstellungen, Umgebungen und
  Secrets lassen sich aus der Sitzung weder lesen noch schreiben.
