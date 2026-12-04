# Übergabe für die nächste Sitzung

**Zuerst lesen.** Nur der aktuelle Stand, höchstens etwa 150 Zeilen
(AGENTS.md); nach jedem Merge und größeren Schritt aktualisieren und pushen.
Erledigtes steht in `docs/archiv/`. Was nur der Betreiber tun kann, steht nur
in **`docs/BETREIBER_LISTE.md`**.

Stand: 04.12.2026 abends, nach #714 (Zweig `claude/sharp-hypatia-ty2r8f` in allen vier Repos).

## Aufträge des Betreibers

> „Alle Fehler müssen behoben werden bevor wir weiter machen mit Quantengeld etc“ (02.12.)

> „Mergen und App bauen sobald fertig“ (03.12.)

> „Alles Kerne auf einmal nicht ein pro Tag“ (04.12.)

- **Zuerst Fehler beheben und aufräumen.** Neue Funktionen ruhen; im Kern gilt
  der **Feature-Stopp** aus AGENTS.md bis zur externen, menschlichen Prüfung
  (Grund: `docs/ANALYSE_UEBERBLICK_2026-12-02.md`). **Danach Quantengeld und
  Quantensicherheit, außerhalb des Kerns** (`forschung/`): „ja ist mir recht“
  (04.12.) auf diesen Vorschlag. PQ Stufe 1 braucht weiter eine Ausnahme.
- **Die Sitzung mergt, was fertig ist** (Betreiberliste D5): CI grün und fertig,
  Prüfkommentar einer anderen Sitzung ohne hohen oder mittleren Befund,
  „Squash and merge“ mit der vollen SHA. Kern-PRs zusätzlich nach Regel 3.
- **Ausnahme von Regel 3 für Kern 2 bis 9** (04.12., Wortlaut oben, D5):
  #712 ging am Tag des Öffnens; Kern 3 bis 9 kommen als **ein** PR, ein Commit
  je Kern, Merge ohne Abkühlzeit, der Wortlaut im PR. Alles andere bleibt.
  Für spätere Kern-PRs gilt Regel 3 wieder, außer der Betreiber sagt es anders.
- **App bauen:** `build-apk.yml` (`release`) von Hand. Das Signieren gibt der
  Betreiber frei (`app-signatur`), veröffentlicht wird nur auf sein Wort.

## Live

- Kette ab Genesis 15.11.2026 16:00 UTC (`aequitas-1926-1794758400`), ein
  Validator (C1 mit `7bbb98c` seit 01.12.; später Gemergtes hat keinen
  Deploy-Pfad), ein Vergleichsdienst, Coordinator allein. **App 1.35.1 (74)**,
  veröffentlicht am 04.12. (Archiv); #165 bis #171 ändern nur Tests und Kommentare.
- Geschützt: `main` (Aequitas) und `aequitas-app` (`docs/github/MAIN_SCHUTZ.md`);
  biometric und proof-server erst mit einem bezahlten Plan (A2).
- **Gemergt am 03. und 04.12.** (zuletzt #712 = Kern 2 und #714): Liste in `docs/archiv/`.
- **Offen,** in dieser Reihenfolge über den Zweig der Sitzung:
  1. der Doku-PR mit dieser Übergabe (kein Kern): Prüfsitzung, CI, Merge (D5);
  2. Kern 3 bis 9 als ein PR (unten);
  3. Nachzug zur Prüfung von #714 (kein Kern, CI `db-tests`, `OFFEN.md`).

## Kern 3 bis 9: ein PR, ein Commit je Kern

| # | Commit | Inhalt |
|---|---|---|
| 3 | `188b9b3f` | 24 Lesesperren mit `defer`, ohne Panik gleichwertig. Fast nur Einrückung: `git show -w` zeigt +124/−70 |
| 4 | `f535725a` | Test: Bündel-Antworten der RPC müssen zum eigenen Eintrag gehören |
| 5 | `a779691b` | Test für den Genesis-Wächter (mit `ci.yml`-Zeile). Der StateRoot-Kommentar in `block.go` beschreibt, was der Code tut |
| 6 | `802d291b` | Toter Code: 29 nie benutzte Funktionen, Variablen und Felder (nur Löschungen) |
| 7 | `1364a582` | Fehler: `TryRLock` und die Sperre der Leistungsprobe ohne `defer`; nach einer Panik blieb die Probe-Sperre liegen. Braucht 3 |
| 8 | `89c52d29` | Fehler: Nach dem Zurückrollen blieb die Zahl der Menschen (`humanCount`, damit `TotalHumans` und `TotalSupply`) um eins zu hoch. Missbrauchstest mit Datenbank |
| 9 | `ee3e23f7` | Fehler INFO-8: Die Wiederholung der Registrierung erkennt „schon Mensch“ am Fehlerwert, nicht am Text. Braucht 8 (Test) |

- **So:** `git fetch origin claude/weiter-2ttz7w` (dort liegen die Commits),
  `git checkout -B claude/sharp-hypatia-ty2r8f origin/main`, `git merge -s ours
  --no-edit origin/claude/sharp-hypatia-ty2r8f`, die sieben Commits in der
  Reihenfolge der Tabelle per `git cherry-pick -x`, normal pushen.
- **Stand 04.12.:** Ohne Konflikt auf `main` nach #714 (`2e632cb`). Lokal mit
  PostgreSQL 16 grün (dieselben Go-Quellen): build, vet, gofmt, `go test ./...`,
  der Schritt `db-tests` (2948 Tests) und `go test -race ./x/humanity/...`.
- **Prüfung:** eine Prüfsitzung, Commit für Commit (Diff, eigene Gegenproben,
  CI-Stand), ein Kommentar mit Befunden je Kern. Ein hoher oder mittlerer
  Befund hält den ganzen PR auf, bis er behoben und nachgeprüft ist.
- Bis zum 22.12. fertig werden: Am 23.12. zieht C1 um, der Ziel-PR ändert
  ebenfalls Kern-Dateien (`docs/UMZUG_C1_2026-12-23.md`, Betreiberliste E7).

## Fehler beheben: nächste Schritte (Reihenfolge)

1. **17 Schreibsperren ohne `defer`** (`sperreOhneDefer`, 15 Funktionen). Kein
   bloßes `defer` (nach einer Panik gäbe es einen halben Zustand frei): Ändert der
   Code unter der Sperre nichts, was andere lesen, reicht `defer` (Nachweis wie
   Kern 3), sonst Neustart unter der Sperre (`cs.mu`: `zustandAendern` in
   `atomic_abschluss.go`; für `dag.mu` fehlt das Gegenstück). `AddPeerBlock` (2
   Stellen, „Fix 2“) zuletzt und vorsichtig. Missbrauchstest je Muster: Panik
   unter der Sperre, dann Neustart (wie `zurueckrollen_neustart_test.go`).
2. **`X-Forwarded-For` nur vom eigenen Proxy glauben** (`OFFEN.md`,
   „Ratenbegrenzung“). Heute glaubt `clientIP` jeder privaten Adresse außer dem
   Gateway. Zuerst klären, wie der Knoten seinen Proxy sicher erkennt (Caddy in
   `aequitas-net`, `deploy/`); Angriffstest: ein anderer Container setzt den Kopf.
3. **Registrierungs-Wiederholung** (`OFFEN.md`, Code 7): INFO-8 ist Kern 9.
   Offen: INFO-7 (Rest). LOW-4 nur als Anleitung für den SQL-Weg: Eine neue
   Admin-Aktion wäre ein zustandsändernder Endpunkt (Feature-Stopp).
4. **Zurückrollen nach einem Commit, der als gescheitert gemeldet wurde, aber
   geschah** (Prüfung von #712, Befund 1, `OFFEN.md`): Löschungen in
   `chain_accounts` und Werte in `chain_config` gehen ohne Versionsprüfung
   zurück. Erst prüfen, ob der Commit doch geschah (Kontoversionen), sonst
   sofort neu starten. Eigener Kern-PR.
5. **Expo SDK heben (App), vor dem 01.03.2027:** Dann laufen die Ausnahmen für
   `tar` und `image-size` in `audit-ausnahmen.json` ab. Eigener, großer Schritt
   mit vollem Testlauf und neuem Build; kein Kern.
6. **Stichtage vor der Genesis entfernen** (`docs/STICHTAGE_VOR_GENESIS.md`):
   je Stichtag ein Kern-PR samt Wächter, Test, `ci.yml`-Zeile und `/api/status`-
   Feld; Nachweis: Nachspielen ab Block 1 mit derselben StateRoot. Nach Kern 1–9.
7. **Neben dem Kern** (je ein eigener PR, `OFFEN.md`):
   - App: WalletConnect-Daten in SecureStore; iOS-Einträge ohne
     `THIS_DEVICE_ONLY` prüfen (Prüfung von #163, Befund 2).
   - biometric: pip und `torch` ohne Hash (braucht `download.pytorch.org`).
   - Kern, reiht sich ein: `pushSchlangen` ohne Obergrenze, Website (`aktiv_ab`).
8. **`dbExec()` entfernen:** später, rein mechanisch (bewusst stehen gelassen).

**Nicht in einer Sitzung lösbar:** Grundursache H3 (Annahmeweg neu bauen,
externe Prüfung), Pflicht vor einem zweiten Erzeuger (`annahme_tor.go`).

## Angehalten (nicht weiterbauen)

- **Stichtag Mitbestimmung (15.12.2026):** `9220d3ab` nur auf
  `origin/claude/trusting-johnson-ixavz5`; Feature-Stopp, auf `main` schlafend.
- Quantengeld (Wege B und C), Iris-Station, PQ Stufe 1: Betreiberliste F.

## Arbeitsweise (vom Betreiber festgelegt)

- Antworten auf Deutsch, mit „du“. Bei allem, was eine Freigabe braucht, den
  Link schicken. Gemergt wird nach D5, veröffentlicht nur auf ausdrückliches
  Wort des Betreibers, beides nach den Regeln in AGENTS.md.
- Nie Geheimnisse im Chat erfragen. Keine Impressum-Daten erfinden. Das Repo
  ist öffentlich: keine persönlichen Daten, keine Angriffsanleitungen.
- Push nur auf den Zweig der Sitzung, **nie Force-Push**, keine Zweige löschen,
  keine Historie umschreiben. Squash-Merge mit der vollen 40-stelligen SHA.
  Danach prüfen, dass der Baum des Ergebnisses der des geprüften Kopfs ist.
- Jeder PR hat den Abschnitt **Sicherheit** (5 Fragen aus AGENTS.md). Zu jeder
  neuen Prüfung ein Missbrauchstest. Gegenprobe durch Mutation: die Regel
  zurückdrehen, dann muss der Test rot werden. Die Mutation muss bauen.
- Niedrige Befunde einer Prüfung gehen in einen Nachzug-PR mit neuer Prüfung.
  Lokale Commits, die nicht auf den Zweig können, sofort als Patch an den
  Betreiber. Prüfsitzungen können am Nutzungslimit abbrechen (`get_session`).
- Toten Code und Umbauten nachweisen: Syntaxbaum ohne Kommentare vergleichen
  (`go/parser` mit Modus 0, `go/printer`), staticcheck mit `GOTOOLCHAIN=go1.27.4`.
- **Vor jedem Push** die Schritte des CI-Jobs `test` lokal (`go build ./cmd/aequitasd`,
  `go vet ./...`, `go test ./...`), auch bei reinen Kommentaren: Quelltext-Tests
  lesen `block.go`; am 03.12. machte so ein Kommentar `test` und `race` rot.
- Lokale Go-Tests: zuerst `df -h /`, bei vollem Platz `go clean -cache`; nach
  einem Neustart `pg_ctlcluster 16 main start`. Datenbank-Tests nur mit
  `AEQUITAS_TPS_BENCH=1`, `DATABASE_URL=postgres://postgres:postgres@localhost:5432/<Wegwerf-DB>?sslmode=disable`
  und für zwei Knoten `AEQUITAS_DB_B` (zweite Wegwerf-DB), sonst übersprungen.
- CI `db-tests`: Jede Gruppe hat zwei eigene Datenbanken. `rest` am Ende nimmt
  jeden keeper-Test, der in keinem MUSTER davor steht; was ein AUSSER
  herausnimmt, muss eine andere Gruppe nehmen. Am Ende prüft der Schritt, dass
  jeder Test in einer Gruppe lief. Neue Gruppen vor `rest`, ohne „/“. Jede
  Gruppe läuft mit `-count=1`: Ein Ergebnis aus dem Go-Cache macht den Job rot.
- GitHub nur über `gh api`; Einstellungen, Umgebungen, Secrets und Artefakte
  von Actions-Läufen sind aus der Sitzung nicht erreichbar. `dl.google.com`
  (Googles Maven) ist seit 03.12. im Netz der Sitzung frei. `aequitas.digital`
  nicht; Live-Werte: `wache.yml`, `pruefstand-live.yml`.
- Groovy-Fälle in echtem Groovy nachprüfen (`/opt/gradle-8.14.3/lib/groovy-3.0.24.jar`,
  wie im App-Bau), Testdateien mit node oder python erzeugen: Escapes aus
  Backslash, u und vier Hexziffern wandelt das Werkzeug vor bash um.
