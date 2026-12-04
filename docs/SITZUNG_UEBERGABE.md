# Übergabe für die nächste Sitzung

**Zuerst lesen.** Nur der aktuelle Stand, höchstens etwa 150 Zeilen
(AGENTS.md); nach jedem Merge und größeren Schritt aktualisieren und pushen.
Erledigtes steht in `docs/archiv/`. Was nur der Betreiber tun kann, steht nur
in **`docs/BETREIBER_LISTE.md`**.

Stand: 04.12.2026, 20:55 UTC, am Nutzungslimit (Zweig `claude/wonderful-gates-tmdapw` in allen vier Repos).

## Aufträge des Betreibers

> „Alle Fehler müssen behoben werden bevor wir weiter machen mit Quantengeld etc“ (02.12.)

> „Mergen und App bauen sobald fertig“ (03.12.)

> „Alles Kerne auf einmal nicht ein pro Tag“ (04.12.), dazu: „Ja, gilt auch für
> die 400 Zeilen, alles in einem PR“ (04.12., in der Prüfsitzung von #715)

- **Zuerst Fehler beheben und aufräumen.** Neue Funktionen ruhen; im Kern gilt
  der **Feature-Stopp** aus AGENTS.md bis zur externen, menschlichen Prüfung
  (Grund: `docs/ANALYSE_UEBERBLICK_2026-12-02.md`). **Danach Quantengeld und
  Quantensicherheit, außerhalb des Kerns** (`forschung/`): „ja ist mir recht“
  (04.12.) auf diesen Vorschlag. PQ Stufe 1 braucht weiter eine Ausnahme.
- **Die Sitzung mergt, was fertig ist** (Betreiberliste D5): CI grün und fertig,
  Prüfkommentar einer anderen Sitzung ohne hohen oder mittleren Befund,
  „Squash and merge“ mit der vollen SHA. Kern-PRs zusätzlich nach Regel 3.
- **Die Ausnahme von Regel 3 ist verbraucht** (04.12., Wortlaut oben, D5): Kern 2
  ging als #712 am Tag des Öffnens, Kern 3 bis 9 als **ein** PR (#716, ein
  Commit je Kern, ohne Abkühlzeit und über dem Richtwert von 400 Zeilen). Für
  jeden weiteren Kern-PR gilt Regel 3 wieder: einzeln, höchstens einer pro Tag,
  Merge frühestens am Kalendertag nach dem Öffnen, etwa 400 Zeilen; außer der
  Betreiber sagt es anders.
- **App bauen:** `build-apk.yml` (`release`) von Hand. Das Signieren gibt der
  Betreiber frei (`app-signatur`), veröffentlicht wird nur auf sein Wort.

## Live

- Kette ab Genesis 15.11.2026 16:00 UTC (`aequitas-1926-1794758400`), ein
  Validator (C1 mit `7bbb98c` seit 01.12.; später Gemergtes hat keinen
  Deploy-Pfad), ein Vergleichsdienst, Coordinator allein. **App 1.35.1 (74)**,
  veröffentlicht am 04.12. (Archiv); #165 bis #171 ändern nur Tests und Kommentare.
- Geschützt: `main` (Aequitas) und `aequitas-app` (`docs/github/MAIN_SCHUTZ.md`);
  biometric und proof-server erst mit einem bezahlten Plan (A2).
- **Gemergt am 03. und 04.12.** (zuletzt #715, #716 = Kern 3 bis 9, biometric
  #135 und #136): Liste in `docs/archiv/`. Damit sind alle Kern-Commits aus
  `claude/weiter-2ttz7w` (Kern 1 bis 9) auf `main`.
- **Offen,** nacheinander über den Zweig der Sitzung:
  1. #717 (kein Kern): Nachzug zur Prüfung von #714 (CI `db-tests`) und diese
     Übergabe. Um 20:55 UTC: CI von `ac070a8a` grün bis auf `db-tests` (lief
     noch), kein Prüfkommentar. Der Kopf danach ändert nur Übergabe und `OFFEN.md`.
     CI und Prüfkommentar zum letzten Kopf abwarten (fehlt er: neue Prüfsitzung).
  2. Danach der Kern-PR „Schreibsperren, Teil 1“ (Schritt 1 unten): zwei Commits,
     +101/−65, lokal grün. Merge frühestens am Kalendertag nach dem Öffnen
     (Regel 3). Er ist nicht auf GitHub: Der Betreiber hat ihn als Patch
     `kern_sperren_teil1.patch` (`git am` auf `main` nach #717), PR-Text und
     Prüfauftrag als `kern_sperren_teil1_pr.md` (04.12.).
  - biometric, proof-server, App: nichts offen.
- **23.12.: Umzug von C1** (E7, `docs/UMZUG_C1_2026-12-23.md`). Der Ziel-PR ändert
  Kern-Dateien (`p2p.go`, `sync_blocks.go`) und wird am 23.12. gemergt: spätestens
  am 22.12. öffnen und prüfen lassen, am 23.12. keinen anderen Kern-PR mergen.

## Fehler beheben: nächste Schritte (Reihenfolge)

1. **17 Schreibsperren ohne `defer`** (`sperreOhneDefer`, 15 Funktionen). Kein
   bloßes `defer` (nach einer Panik gäbe es einen halben Zustand frei): Ändert der
   Code unter der Sperre nichts, was andere lesen, oder bleibt nach einer Panik
   kein halber Zustand, reicht `defer` (Nachweis wie Kern 3), sonst Neustart unter
   der Sperre (`cs.mu`: `zustandAendern` in `atomic_abschluss.go`; für `dag.mu`
   fehlt das Gegenstück). `AddPeerBlock` (2 Stellen, „Fix 2“) zuletzt und
   vorsichtig. Missbrauchstest je Muster: Panik unter der Sperre, dann Neustart
   (wie `zurueckrollen_neustart_test.go`). **Teil 1** („Offen“ oben): `defer` bei
   `prefetchParentsFromDB`, `prefetchMergeSetFromDB`, `gemeinsameAuftragsNonce`,
   `ExportSnapshot` und `registerAndDiscover`, dazu die Kommentare in
   `replayTransactions` (Prüfung von #716, niedrig 1). Nicht bei
   `flushPoolAccountsIfDirty`: Nach dem Speichern setzt der Code die `Version`
   der Konten im Speicher; eine Panik dazwischen ließe sie hinter der Datenbank.
   Schon vorher da: `shardedAccounts.Range` gibt die Sperre eines Shards ohne
   `defer` frei (`OFFEN.md`, Code 7b); im PR-Text von Teil 1 unter „Nicht hier“.
2. **`X-Forwarded-For` nur vom eigenen Proxy glauben** (`OFFEN.md`,
   „Ratenbegrenzung“). Heute glaubt `clientIP` jeder privaten Adresse außer dem
   Gateway. Zuerst klären, wie der Knoten seinen Proxy sicher erkennt (Caddy in
   `aequitas-net`, `deploy/`); Angriffstest: ein anderer Container setzt den Kopf.
3. **Registrierungs-Wiederholung** (`OFFEN.md`, Code 7): INFO-8 erledigt (#716,
   Kern 9). Offen: INFO-7 (Rest). LOW-4 nur als Anleitung für den SQL-Weg: Eine neue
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
   Feld; Nachweis: Nachspielen ab Block 1 mit derselben StateRoot. Kern 1 bis 9
   sind gemergt; jeder Stichtag ist ein eigener Kern-PR nach Regel 3.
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
  Der nächste PR geht über denselben Zweig: `git checkout -B <Zweig>
  origin/main`, `git merge -s ours --no-edit origin/<Zweig>`, dann die neuen
  Commits, normal pushen.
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
  Ein Test, der sich dort überspringt, braucht einen Eintrag mit Grund in
  `.github/db-tests-uebersprungen.txt`, und jeder Eintrag muss sich
  überspringen; MUSTER und AUSSER ohne „/“ (`scripts/db_tests_pruefen.sh`).
- GitHub nur über `gh api`; Einstellungen, Umgebungen, Secrets und Artefakte
  von Actions-Läufen sind aus der Sitzung nicht erreichbar. `dl.google.com`
  (Googles Maven) ist seit 03.12. im Netz der Sitzung frei. `aequitas.digital`
  nicht; Live-Werte: `wache.yml`, `pruefstand-live.yml`.
- Groovy-Fälle in echtem Groovy nachprüfen (`/opt/gradle-8.14.3/lib/groovy-3.0.24.jar`,
  wie im App-Bau), Testdateien mit node oder python erzeugen: Escapes aus
  Backslash, u und vier Hexziffern wandelt das Werkzeug vor bash um.
