# Übergabe für die nächste Sitzung

**Zuerst lesen.** Nur der aktuelle Stand, höchstens etwa 150 Zeilen
(AGENTS.md); nach jedem Merge und größeren Schritt aktualisieren und pushen.
Erledigtes steht in `docs/archiv/`. Was nur der Betreiber tun kann, steht nur
in **`docs/BETREIBER_LISTE.md`**.

Stand: 06.12.2026, 17:15 UTC. Offen nur #746 (Kern 2b, mit dieser Übergabe); in
Aequitas-App, biometric, proof-server keiner. CI und Prüfung abwarten, Befunde
beheben, mergen. Weiter: der Stapel (unten), als Nächstes `ProduceBlock` (lokal
auf 2b gebaut, Patch `produceblock.patch` beim Betreiber, D6).

## Aufträge des Betreibers

> „Alle Fehler müssen behoben werden bevor wir weiter machen mit Quantengeld etc“ (02.12.)

> „Mergen und App bauen sobald fertig“ (03.12.); „Alles Kerne auf einmal nicht
> ein pro Tag“ (04.12.), dazu: „Ja, gilt auch für die 400 Zeilen, alles in einem
> PR“ (04.12., in der Prüfsitzung von #715)

> „Auch kleine und niedrige Befunde direkt lösen wenn sie auftreten nicht
> tolerieren“ (05.12.), dazu „1-9 erstmal fixen“ (05.12., Liste unten)

- **Zuerst Fehler beheben und aufräumen.** Neue Funktionen ruhen; im Kern gilt
  der **Feature-Stopp** aus AGENTS.md bis zur externen, menschlichen Prüfung
  (Grund: `docs/ANALYSE_UEBERBLICK_2026-12-02.md`). **Danach Quantengeld und
  Quantensicherheit, außerhalb des Kerns** (`forschung/`): „ja ist mir recht“
  (04.12.) auf diesen Vorschlag. PQ Stufe 1 braucht weiter eine Ausnahme.
- **Die Sitzung mergt, was fertig ist** (Betreiberliste D5): CI grün und fertig,
  Prüfkommentar einer anderen Sitzung, jeder Befund (auch niedrig und Hinweis) im
  selben PR behoben und nachgeprüft, „Squash and merge“ mit der vollen SHA.
- **Ausnahme von Regel 3** (04.12. abends, D5): „Alle offenen Punkte fixen und
  du darfst bis wirklich alles sauber, korrekt und fehlerfrei ist mergen ohne
  abkühlpjase“. Kern-PRs der Fehlerbehebung ohne Abkühlzeit. Es bleiben: ein
  Kern-PR je Thema, etwa 400 Zeilen, CI grün und fertig, Prüfung nach D5
  (oben), Wortlaut im PR.
- **App bauen:** `build-apk.yml` (`release`) von Hand. Das Signieren gibt der
  Betreiber frei (`app-signatur`), veröffentlicht wird nur auf sein Wort.

## Live

- Kette ab Genesis 15.11.2026 16:00 UTC (`aequitas-1926-1794758400`), ein
  Validator (C1 mit `7bbb98c` seit 01.12.; später Gemergtes hat keinen
  Deploy-Pfad), ein Vergleichsdienst, Coordinator allein. **App 1.35.1 (74)**
  seit 04.12. (#165 bis #171 danach ändern nur Tests und Kommentare).
- Geschützt: `main` (Aequitas) und `aequitas-app` (`docs/github/MAIN_SCHUTZ.md`);
  biometric und proof-server erst mit einem bezahlten Plan (A2).
- **Gemergt am 03. bis 06.12.:** Archive vom 04. bis 06.12., zuletzt #743 und #745.
- **Vor dem nächsten Deploy des Knotens** (Betreiberliste E9): Seit #723 muss
  der Knoten seinen Proxy per Name finden (`VERTRAUTER_PROXY`, ohne Variable
  `aequitas-caddy`), sonst zählen alle Nutzer unter einer Adresse.
- **23.12.: Umzug von C1** (E7, `docs/UMZUG_C1_2026-12-23.md`). Der Ziel-PR ändert
  Kern-Dateien (`p2p.go`, `sync_blocks.go`) und wird am 23.12. gemergt: spätestens
  am 22.12. öffnen und prüfen lassen, am 23.12. keinen anderen Kern-PR mergen.

## Fehler beheben: nächste Schritte (Reihenfolge)

Erledigt aus „1-9 erstmal fixen“: 1 (#735, #736), Methodenwerte aus 9 und
Nachzug (#737), Testbefunde vom 06.12. (#741), 2a (#745). Je ein Kern-PR, in
dieser Reihenfolge: 2b (#746), `ProduceBlock` (`OFFEN.md`, 06.12.), 9
(`goexit`), 5a bis 5c (`commit-neustart`, `-schnellpfade`, `-schnappschuss`),
die übrigen Befunde vom 06.12. (Wurzel: `wurzel-wettlauf`), 5d, 3, 4, 6, 7, 8.
Die Zweige `lokal/…` sind weg; Patches an den Betreiber (D6), sonst neu bauen.

2. **Nachspiel-Sperren:** a (`replayedMu` mit `defer`) ist gemergt (#745). b
   (Neustart unter `replayMu` nach Panik oder Goexit) ist #746, neu gebaut von der
   Sitzung von #745 (Patch `schritt2b_neu_2.patch` beim Betreiber, D6).
3. **Konten-Shards:** `Range`, `Len`, `CombinedXOR` mit `defer` (Prüfung von
   #734, N1); bei `LockAddrs`/`TryLockAddrs` prüft die Wache die Aufrufer.
4. **Die Wache prüft jede Sperre,** auch in `mpc` und `wal`. Die übrigen Stellen
   (`OFFEN.md`: 209 an 74 Sperren in `keeper`, 15 an 8 in `mpc` und `wal`) kommen
   in `sperreOhneDefer`, danach dateiweise Umbau. Ihre Grenzen (eigenes
   Interface, anderer Name; #737, „Nicht hier“) kommen in ihren Kommentar.
5. **Zurückrollen, wenn ein Commit als gescheitert galt, aber geschah** (Prüfung
   von #712, Befund 1): Neustart unter der Sperre, ohne den Speicher anzufassen.
   a: Wege unter `cs.mu`; b: Schnellpfade; c: Import und Resync, die
   WAL-Untergrenze in ihrer Transaktion; d: V7-Upgrade (Sicherung fail-closed).
6. **Registrierungs-Wiederholung:** INFO-7 (Rest); LOW-4 nur als Anleitung für
   den SQL-Weg (eine Admin-Aktion wäre ein neuer Endpunkt, Feature-Stopp).
7. **`pushSchlangen`:** Obergrenze, verwerfen statt Goroutine, Aufräumen.
8. **Website `aktiv_ab`:** nur gültige Daten.
9. **Goexit einheitlich** (Prüfung von #727, H1): `zustandAendern`, `replayTransactions`.

**Bis zum Quantengeld** (05.12.): 2 bis 9, die neuen Befunde und neben dem Kern
(`OFFEN.md`, je ein PR): App: WalletConnect-Daten in SecureStore, iOS-Einträge ohne
`THIS_DEVICE_ONLY` (Prüfung von #163, Befund 2); biometric: pip und Pakete mit Hash
(`tests.yml`, `alter-modell-messen.yml`, `torch`; braucht `download.pytorch.org`).
Alle M-Punkte in `OFFEN.md` gelten vor E1, neu dazu der Nachweis für `PeerRegistry`
und die Sperrprüfung nach einem Ladefehler. Ohne Sicherheitsfehler und nicht vor
dem Quantengeld nötig: Expo SDK heben (App, vor dem 01.03.2027, dann laufen die
Ausnahmen in `audit-ausnahmen.json` ab), Stichtage vor der Genesis entfernen
(`docs/STICHTAGE_VOR_GENESIS.md`, je Stichtag ein Kern-PR), `dbExec()`.

**Nicht in einer Sitzung lösbar:** Grundursache H3 (Annahmeweg neu, externe
Prüfung), Pflicht vor einem zweiten Erzeuger (`annahme_tor.go`).

## Quantengeld (eigene Sitzung, parallel seit 06.12.)

> „Machen wir weiter beim Quantengeld […] Bitte Bau beim Quantengeld weiter und versuche
> umsetzbare Lösungen für die Hauptprobleme zu finden damit das Quantengeld auch bald
> gelauncht werden kann“ (06.12. abends), dazu „748 mergen“.

- **#748 gemergt** (`a39e2d0`, 06.12. 21:10 UTC, auf das Wort des Betreibers, CI 16 von 16).
  Offen aus seiner Prüfung (Kommentar auf #748): N1 bis N3 und H1 bis H6, als eigener PR;
  dazu Abschnitt E von `forschung/quantengeld/OFFEN.md` in die Betreiberliste überführen.
  Die Sitzung von #748 (`session_011TNNxD5f9V4UyDzEBuxwpQ`) ist pausiert.
- **Weiter:** `session_01Y8yGds4mEXFsMfvMt1ZZSP`, Zweig `claude/confident-goldberg-9rzgc6`:
  Übergangslösung bis zu mehr Hardware (`forschung/quantengeld/UEBERGANG.md`, in Arbeit).
  Danach in `forschung/`: W8, Weg C (C2b-2b-3c Teil 2), Preprint. Kern und App nur als
  Fehlerkorrektur oder mit Ausnahme vom Feature-Stopp.
- #747 (Kern `ProduceBlock`, andere Sitzung) braucht vor dem Merge `main` nach #748.

## Angehalten (nicht weiterbauen)

- **Stichtag Mitbestimmung (15.12.2026):** `9220d3ab` nur auf
  `origin/claude/trusting-johnson-ixavz5`; Feature-Stopp, auf `main` schlafend.
- Iris-Station, PQ Stufe 1: Betreiberliste F. Quantengeld: eigener Abschnitt oben.

## Arbeitsweise (vom Betreiber festgelegt)

- Antworten auf Deutsch, mit „du“. Bei allem, was eine Freigabe braucht, den
  Link schicken. Veröffentlicht wird nur auf ausdrückliches Wort des Betreibers.
- Nie Geheimnisse im Chat erfragen. Keine Impressum-Daten erfinden. Das Repo
  ist öffentlich: keine persönlichen Daten, keine Angriffsanleitungen.
- Push nur auf den Zweig der Sitzung, **nie Force-Push**, keine Zweige löschen,
  keine Historie umschreiben. Squash-Merge mit der vollen 40-stelligen SHA, danach
  prüfen, dass der Baum des Ergebnisses der des geprüften Kopfs ist. Der nächste
  PR geht über denselben Zweig: `git checkout -B <Zweig> origin/main`, `git merge
  -s ours --no-edit origin/<Zweig>`, dann die neuen Commits, normal pushen.
- Jeder PR hat den Abschnitt **Sicherheit** (5 Fragen aus AGENTS.md). Zu jeder
  neuen Prüfung ein Missbrauchstest. Gegenprobe durch Mutation: die Regel
  zurückdrehen, dann muss der Test rot werden. Die Mutation muss bauen.
- Jeder Befund einer Prüfung, auch niedrig oder Hinweis, wird im selben PR
  behoben und nachgeprüft (05.12.). Lokale Commits, die nicht auf den Zweig
  können, sofort als Patch an den Betreiber (ein neuer Container hat sie nicht).
- **Prüfsitzungen posten nicht selbst** (der Auftrag kommt nicht vom Betreiber).
  Ihr Auftrag verlangt den Kommentartext zwischen Markern in der Antwort; die
  schreibende Sitzung reicht ihn unverändert weiter, mit Herkunft (seit #728).
- Toten Code und Umbauten nachweisen: Syntaxbaum ohne Kommentare vergleichen
  (`go/parser` mit Modus 0, `go/printer`), staticcheck mit `GOTOOLCHAIN=go1.27.4`.
- **Vor jedem Push** die Schritte des CI-Jobs `test` lokal (`go build ./cmd/aequitasd`,
  `go vet ./...`, `go test ./...`), auch bei Kommentaren (Tests lesen `block.go`).
- Lokale Go-Tests: zuerst `df -h /`, bei vollem Platz `go clean -cache`; nach
  einem Neustart `pg_ctlcluster 16 main start`. Datenbank-Tests nur mit
  `AEQUITAS_TPS_BENCH=1`, `DATABASE_URL=postgres://postgres:postgres@localhost:5432/<Wegwerf-DB>?sslmode=disable`
  und für zwei Knoten `AEQUITAS_DB_B` (zweite Wegwerf-DB), sonst übersprungen;
  `go test -race` wie in der CI ohne diese drei Variablen (sonst rot). WAL-Tests
  vor dem Abgleich oder mit Absturz ohne ihn: `walArbeiterAngehalten` (#741).
- CI `db-tests`: Jede Gruppe hat zwei eigene Datenbanken und läuft mit
  `-count=1` (ein Ergebnis aus dem Go-Cache macht den Job rot). `rest` am Ende
  nimmt jeden keeper-Test, der in keinem MUSTER davor steht; was ein AUSSER
  herausnimmt, muss eine andere Gruppe nehmen; neue Gruppen vor `rest`. Ein Test,
  der sich dort überspringt, braucht einen Eintrag mit Grund in
  `.github/db-tests-uebersprungen.txt`, und jeder Eintrag muss sich überspringen;
  MUSTER und AUSSER ohne „/“ (am Ende prüft `scripts/db_tests_pruefen.sh` alles).
- GitHub nur über `gh api`; Einstellungen, Umgebungen, Secrets und Artefakte
  von Actions-Läufen sind aus der Sitzung nicht erreichbar, `aequitas.digital`
  auch nicht (Live-Werte: `wache.yml`, `pruefstand-live.yml`).
- **Nur ein PR zur Zeit** über den Sitzungszweig. Fehlt einem fremden PR `main`
  oder braucht er Fixes: unverändert per Cherry-Pick neu (gleiche `patch-id`, die
  Prüfung gilt weiter), Fixes obendrauf, den alten mit Verweis schließen (#740 → #741,
  #744 → #745). Arbeitet die fremde Sitzung noch, vorher den Betreiber fragen.
- **Wochenlimit** (`get_session`, `rate_limit_info`; `allowed_warning` = nahe an
  der Grenze): eine Prüfsitzung für mehrere PRs (zuletzt `session_01Y8yGduqNfhRn7AexcZ5VNr`,
  für #745 und #746; am Nutzungslimit per `send_message` fortsetzen, nicht erreichbar: eine
  neue), im Hintergrund warten. Nur ohne `send_message`: Prüf-Agent, Wortlaut in D5.
