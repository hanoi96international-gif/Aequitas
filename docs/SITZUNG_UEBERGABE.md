# Übergabe für die nächste Sitzung

**Zuerst lesen.** Nur der aktuelle Stand, höchstens etwa 150 Zeilen
(AGENTS.md); nach jedem Merge und größeren Schritt aktualisieren und pushen.
Erledigtes steht in `docs/archiv/`. Was nur der Betreiber tun kann, steht nur
in **`docs/BETREIBER_LISTE.md`**.

Stand: 04.12.2026 (Zweig `claude/great-cerf-hpnx5e` in allen vier Repos).

## Aufträge des Betreibers

> „Alle Fehler müssen behoben werden bevor wir weiter machen mit Quantengeld etc“ (02.12.)

> „Mergen und App bauen sobald fertig“ (03.12.)

- **Zuerst Fehler beheben und aufräumen.** Neue Funktionen ruhen; im Kern gilt
  der **Feature-Stopp** aus AGENTS.md bis zur externen, menschlichen Prüfung
  (Grund: `docs/ANALYSE_UEBERBLICK_2026-12-02.md`). **Danach Quantengeld und
  Quantensicherheit, außerhalb des Kerns** (`forschung/`): „ja ist mir recht“
  (04.12.) auf diesen Vorschlag. PQ Stufe 1 braucht weiter eine Ausnahme.
- **Die Sitzung mergt, was fertig ist** (Betreiberliste D5): CI grün und fertig,
  Prüfkommentar einer anderen Sitzung ohne hohen oder mittleren Befund,
  „Squash and merge“ mit der vollen SHA. Kern-PRs zusätzlich nach Regel 3.
- **App bauen:** `build-apk.yml` (`release`) von Hand. Das Signieren gibt der
  Betreiber frei (`app-signatur`), veröffentlicht wird nur auf sein Wort.

## Live

- Kette ab Genesis 15.11.2026 16:00 UTC (`aequitas-1926-1794758400`), ein
  Validator (C1 mit `7bbb98c` seit 01.12.; später Gemergtes hat keinen
  Deploy-Pfad), ein Vergleichsdienst, Coordinator allein. App v1.35.1.
- **App 1.35.1 (74) ist veröffentlicht** (04.12., Archiv). #165 bis #169
  ändern nur einen Test.
- Geschützt: `main` (Aequitas) und `aequitas-app` (`docs/github/MAIN_SCHUTZ.md`);
  biometric und proof-server erst mit einem bezahlten Plan (A2).
- **Gemergt am 03. und 04.12.:** Liste und Einzelheiten in `docs/archiv/`.
- **Offen:**
  - Aequitas #712 = Kern 2, Kopf `e47c998163677919f2f04a93e0c0684750eda7d8`:
    CI grün (16/16), Prüfkommentar ohne hohen oder mittleren Befund. Merge
    frühestens am 05.12. (UTC). Befunde: Fehler beheben, Punkt 4, und B2.
  - Aequitas-App #169 (Wächter zerlegt wie Groovy, Befund 1 aus #168): mittlerer
    Befund der Prüfung von `e63d8a0` behoben in `ab533a6`. Kopf jetzt
    `ab533a686175f2e1e5d92fa74d14da900ee484c6`, Prüfsitzung zum Nachtrag läuft.
  - Dieser Doku-PR. Er geht über den Sitzungszweig, sobald #712 gemergt ist.

## Kern-PRs, je einzeln in dieser Reihenfolge

| # | Commit | Inhalt |
|---|---|---|
| 1 | `626ec7f6` | **Gemergt 04.12. (#711).** `register_human` wird beim Nachspielen nur noch bei „schon registriert“ übersprungen |
| 2 | `9b2ecdbb` | **= #712, Merge ab 05.12.** Scheitert nach einem Fehler das Zurückrollen, startet der Knoten unter der Sperre neu |
| 3 | `188b9b3f` | 24 Lesesperren mit `defer`, ohne Panik gleichwertig. Fast nur Einrückung: `git show -w` zeigt +124/−70 |
| 4 | `f535725a` | Test: Bündel-Antworten der RPC müssen zum eigenen Eintrag gehören |
| 5 | `a779691b` | Test für den Genesis-Wächter (mit `ci.yml`-Zeile). Der StateRoot-Kommentar in `block.go` beschreibt, was der Code tut |
| 6 | `802d291b` | Toter Code: 29 nie benutzte Funktionen, Variablen und Felder (nur Löschungen) |
| 7 | `1364a582` | Fehler: `TryRLock` und die Sperre der Leistungsprobe ohne `defer`; nach einer Panik blieb die Probe-Sperre liegen. Braucht 3 |
| 8 | `89c52d29` | Fehler: Nach dem Zurückrollen blieb die Zahl der Menschen (`humanCount`, damit `TotalHumans` und `TotalSupply`) um eins zu hoch. Missbrauchstest mit Datenbank |
| 9 | `ee3e23f7` | Fehler INFO-8: Die Wiederholung der Registrierung erkennt „schon Mensch“ am Fehlerwert, nicht am Text. Braucht 8 (Test) |

- Reihenfolge nachgeprüft (03.12., Archiv). Die Commits holt
  `git fetch origin claude/weiter-2ttz7w` (in dessen Historie, Merge mit `ours`).
- **So:** `git checkout -B claude/great-cerf-hpnx5e origin/main`, den Commit per
  `git cherry-pick -x`, `git merge -s ours --no-edit origin/claude/great-cerf-hpnx5e`,
  normal pushen. Nie Force-Push. Gemergt wird nur mit „Squash and merge“
  (A14). Je PR eine Prüfsitzung mit eigenem Auftrag: nur Diff, eigene
  Gegenproben, CI-Stand, ein Kommentar (Aufbau wie die Prüfkommentare in #712).
- Zwischen zwei Kern-PRs darf ein Nicht-Kern-PR über denselben Zweig gehen.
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
   zurück; die Datenbank kann einen Mischstand tragen, den der Neustart lädt.
   Erst prüfen, ob der Commit doch geschah (Kontoversionen), sonst sofort neu
   starten. Eigener Kern-PR nach Kern 2.
5. **Expo SDK heben (App), vor dem 01.03.2027:** Dann laufen die Ausnahmen für
   `tar` und `image-size` in `audit-ausnahmen.json` ab. Eigener, großer Schritt
   mit vollem Testlauf und neuem Build; kein Kern.
6. **Stichtage vor der Genesis entfernen** (`docs/STICHTAGE_VOR_GENESIS.md`):
   je Stichtag ein Kern-PR samt Wächter, Test, `ci.yml`-Zeile und `/api/status`-
   Feld; Nachweis: Nachspielen ab Block 1 mit derselben StateRoot. Nach Kern 1–9.
7. **Neben dem Kern** (je ein eigener PR, `OFFEN.md`):
   - App, nach #169: GString-Lücke im Wächter (`OFFEN.md`). Der Code liegt als
     `gstring-wip.patch` beim Betreiber (auf `ab533a6`, Jest grün); es fehlen
     Groovy-Nachprüfung, Gegenproben und die ganze CI. Dazu: `release-apk.yml`
     nennt im Kommentar ~85 MB, die APK hat seit 1.34.0 265 MB.
   - App: WalletConnect-Daten in SecureStore; iOS-Einträge ohne
     `THIS_DEVICE_ONLY` prüfen (Prüfung von #163, Befund 2).
   - biometric: pip und `torch` ohne Hash (braucht `download.pytorch.org` im
     Netz der Sitzung).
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
  Betreiber geben: Am 03.12. gingen zwei Doku-Commits mit dem Container verloren.
  Prüfsitzungen können am Nutzungslimit abbrechen: mit `get_session` nachsehen.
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
  jeden keeper-Test, den keine Gruppe davor nimmt. Neue Gruppen vor `rest`.
- GitHub nur über `gh api`; Einstellungen, Umgebungen, Secrets und Artefakte
  von Actions-Läufen sind aus der Sitzung nicht erreichbar. `dl.google.com`
  (Googles Maven) ist seit 03.12. im Netz der Sitzung frei. `aequitas.digital`
  nicht; Live-Werte: `wache.yml`, `pruefstand-live.yml`.
- Groovy-Fälle in echtem Groovy nachprüfen: `/opt/gradle-8.14.3/lib/groovy-3.0.24.jar`
  (wie im App-Bau). Escapes aus Backslash, u und vier Hexziffern im Befehlstext
  wandelt das Werkzeug vor bash um: Testdateien mit node oder python erzeugen.
  Jede Länge einer Folge prüfen: Groovy schließt drei bis fünf Anführungszeichen
  mit den letzten drei, ab sechs mit den ersten drei.
