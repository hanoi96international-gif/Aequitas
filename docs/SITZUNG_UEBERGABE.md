# Übergabe für die nächste Sitzung

**Zuerst lesen.** Nur der aktuelle Stand, höchstens etwa 150 Zeilen
(AGENTS.md); nach jedem Merge und größeren Schritt aktualisieren und pushen.
Erledigtes steht in `docs/archiv/`. Was nur der Betreiber tun kann, steht nur
in **`docs/BETREIBER_LISTE.md`**.

Stand: 04.12.2026, 22:10 UTC. #717 und #718 sind gemergt, kein PR offen.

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
- **Neue Ausnahme von Regel 3** (04.12. abends, D5): „Alle offenen Punkte fixen
  und du darfst bis wirklich alles sauber, korrekt und fehlerfrei ist mergen ohne
  abkühlpjase“. Die Kern-PRs der Fehlerbehebung (Schritte unten) brauchen keine
  Abkühlzeit mehr und dürfen am selben Tag gemergt werden. Es bleiben: ein
  Kern-PR je Thema, etwa 400 Zeilen, CI grün und fertig, Prüfkommentar einer
  anderen Sitzung ohne hohen oder mittleren Befund, Wortlaut im PR.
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
- **Offen** (04.12., 22:40 UTC, Sitzung am Limit): beide brauchen eine
  **Prüfsitzung** (andere Sitzung) und grüne CI, dann Merge ohne Abkühlzeit.
  1. #719 (kein Kern): Ausnahme von Regel 3 in D5, diese Übergabe.
  2. #720 (Kern, Zweig `claude/kern-antwortgrenze`): Antworten anderer Dienste
     nur bis zu einer festen Größe (`antwort_grenze.go`, 8 Stellen, Quelltext-
     Wache), dazu Kommentar `slash_abrechnung` (niedrig 1 aus #718). Lokal grün.
  #717 und #718 sind am 04.12. gemergt.
  - biometric, proof-server, App: nichts offen.
- **23.12.: Umzug von C1** (E7, `docs/UMZUG_C1_2026-12-23.md`). Der Ziel-PR ändert
  Kern-Dateien (`p2p.go`, `sync_blocks.go`) und wird am 23.12. gemergt: spätestens
  am 22.12. öffnen und prüfen lassen, am 23.12. keinen anderen Kern-PR mergen.

## Fehler beheben: nächste Schritte (Reihenfolge)

1. **Schreibsperren ohne `defer`** (`sperreOhneDefer`: nach #718 noch 12 Stellen in
   10 Funktionen). Kein
   bloßes `defer` (nach einer Panik gäbe es einen halben Zustand frei): Ändert der
   Code unter der Sperre nichts, was andere lesen, oder bleibt nach einer Panik
   kein halber Zustand, reicht `defer` (Nachweis wie Kern 3), sonst Neustart unter
   der Sperre (`cs.mu`: `zustandAendern` in `atomic_abschluss.go`; für `dag.mu`
   fehlt das Gegenstück). `AddPeerBlock` (2 Stellen, „Fix 2“) zuletzt und
   vorsichtig. Missbrauchstest je Muster: Panik unter der Sperre, dann Neustart
   (wie `zurueckrollen_neustart_test.go`). **Teil 1 ist gemergt** (#718).
   Nicht bei
   `flushPoolAccountsIfDirty`: Nach dem Speichern setzt der Code die `Version`
   der Konten im Speicher; eine Panik dazwischen ließe sie hinter der Datenbank.
   Schon vorher da: `shardedAccounts.Range` gibt die Sperre eines Shards ohne
   `defer` frei (`OFFEN.md`, Code 7b).
   Dazu aus #718 („Nicht hier“): `io.ReadAll` ohne Größengrenze in
   `registerAndDiscover` und `proofServerStatusRunde`.
2. **`X-Forwarded-For` nur vom eigenen Proxy glauben** (`OFFEN.md`,
   „Ratenbegrenzung“). Heute glaubt `clientIP` jeder privaten Adresse außer dem
   Gateway. Entwurf (noch nicht im Repo): neue Datei `vertrauter_proxy.go`,
   `VERTRAUTER_PROXY` (Komma-Liste aus Namen oder IPs, ohne Variable
   `aequitas-caddy`, der Container in `deploy/caddy-neuer-server.sh`), per
   Docker-DNS aufgelöst, Stand 30 s gültig, genau eine Anfrage löst neu auf
   (`TryLock`), höchstens 8 Namen und 64 Adressen, Aufloesen mit 2 s Frist.
   `kopfQuelleVertrauenswuerdig` verlangt zusätzlich Loopback oder eine Adresse
   des Proxys. Fail-closed: nicht auflösbar → Kopf nur von Loopback und festen
   IPs, Wechsel gemeldet. Für die alten Tests in einer `init()` des Tests
   `istEigenerProxy` auf „alle“ setzen (sie prüfen CGNAT und Gateway), neue Tests
   setzen echte Adressen; Angriffstest: Container 10.0.0.6 setzt den Kopf, der
   Proxy ist 10.0.0.5. Vor dem Deploy prüfen, dass der Knoten im Netz
   `aequitas-net` den Namen `aequitas-caddy` auflöst, sonst zählen alle Nutzer
   unter Caddy.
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
