# Übergabe für die nächste Sitzung

**Zuerst lesen.** Nur der aktuelle Stand, höchstens etwa 150 Zeilen (AGENTS.md); nach jedem Merge
und größeren Schritt aktualisieren und pushen. Erledigtes steht in `docs/archiv/`. Was nur der
Betreiber tun kann, steht nur in **`docs/BETREIBER_LISTE.md`**.

Stand: 08.12.2026, 14:10 UTC. Gemergt am 08.12.: #759 (`f57dcb84`, Quantengeld A3), #760
(`38829d9f`, Nachtrag A3), #761 (`a25dfe3d`, F11); am 07.12.: #747, #750 bis #753, #755 (SHAs: Archive).
Offen: #762 (Kern, `wurzel-wettlauf`, mit dieser Übergabe): fertig geprüft, `main` mit #761 eingemischt.
**Doppelt:** #763 (`claude/kern-nach-uebergabe-q8dz`) einer zweiten Kern-Sitzung (`session_014qgGeLLeAJXQvbftnGKNPz`,
gestartet 06:31 UTC, für diese Sitzung nicht sichtbar) behandelt dieselben Zeilen; dort offen N1 (mittel), still seit 07:21 UTC.

## Aufträge des Betreibers

> „Alle Fehler müssen behoben werden bevor wir weiter machen mit Quantengeld etc“ (02.12.)

> „Mergen und App bauen sobald fertig“ (03.12.); „Alles Kerne auf einmal nicht
> ein pro Tag“ (04.12.), dazu: „Ja, gilt auch für die 400 Zeilen, alles in einem
> PR“ (04.12., in der Prüfsitzung von #715; galt nur für #716, danach D5 unten)

> „Auch kleine und niedrige Befunde direkt lösen wenn sie auftreten nicht
> tolerieren“ (05.12.), dazu „1-9 erstmal fixen“ (05.12., Liste unten)

- **Zuerst Fehler beheben und aufräumen.** Neue Funktionen ruhen; im Kern gilt der **Feature-Stopp**
  aus AGENTS.md bis zur externen, menschlichen Prüfung (`docs/ANALYSE_UEBERBLICK_2026-12-02.md`).
  **Danach Quantengeld und Quantensicherheit, außerhalb des Kerns** (`forschung/`): „ja ist mir
  recht“ (04.12.). PQ Stufe 1 braucht weiter eine Ausnahme.
- **Die Sitzung mergt, was fertig ist** (D5): CI grün und fertig, Prüfkommentar einer anderen
  Sitzung, jeder Befund (auch Hinweis) im selben PR behoben und nachgeprüft, Squash mit voller SHA.
  Ausnahme von Regel 3 (04.12. abends): „Alle offenen Punkte fixen und du darfst bis wirklich alles
  sauber, korrekt und fehlerfrei ist mergen ohne abkühlpjase“. Es bleiben: ein Kern-PR je Thema,
  etwa 400 Zeilen, CI grün und fertig, Prüfung wie eben, Wortlaut im PR.
- **App bauen:** `build-apk.yml` (`release`) von Hand. Das Signieren gibt der
  Betreiber frei (`app-signatur`), veröffentlicht wird nur auf sein Wort.

## Live

- Kette ab Genesis 15.11.2026 16:00 UTC (`aequitas-1926-1794758400`), ein Validator (C1 mit
  `7bbb98c` seit 01.12.; später Gemergtes hat keinen Deploy-Pfad), ein Vergleichsdienst,
  Coordinator allein. **App 1.35.1 (74)** seit 04.12. (#165 bis #171: nur Tests und Kommentare).
- Geschützt: `main` (Aequitas) und `aequitas-app` (`docs/github/MAIN_SCHUTZ.md`);
  biometric und proof-server erst mit einem bezahlten Plan (A2).
- **Vor dem nächsten Deploy des Knotens** (E9): Seit #723 muss der Knoten seinen Proxy per Name
  finden (`VERTRAUTER_PROXY`, sonst `aequitas-caddy`), sonst zählen alle Nutzer unter einer Adresse.
- **23.12.: Umzug von C1** (E7, `docs/UMZUG_C1_2026-12-23.md`). Der Ziel-PR ändert
  Kern-Dateien (`p2p.go`, `sync_blocks.go`) und wird am 23.12. gemergt: spätestens
  am 22.12. öffnen und prüfen lassen, am 23.12. keinen anderen Kern-PR mergen.

## Fehler beheben: nächste Schritte (Reihenfolge)

Erledigt aus „1-9 erstmal fixen“: 1, Methodenwerte aus 9, Testbefunde vom 06.12., 2a, 2b,
`ProduceBlock`, 9 und 5a (#735 bis #753). Je ein Kern-PR, in dieser Reihenfolge:
`wurzel-wettlauf` (#762: Zeilen 36, 42, 44 und 45 von `OFFEN.md`); 5b, 5c, Zeile 37 (gesperrter
Weg), die Kontofelder (Zeile 43), 46, 47 und 48, die übrigen Befunde vom 06. und 07.12., ein Test
mit Datenbank zur Lücke aus #747, 5d, 3, 4, 6, 7, 8.
In der Historie des Zweigs `claude/weiter-nach-uebergabe-nh4qhe` (Kern-Sitzung), je nach dem
Vorgänger per Cherry-Pick auf `main`: 5b mit dem Zweig `errNichtFestgeschrieben` (`c52af1cd`,
`59f5515d`, `7f43702c`), 5c ebenso (`c8a11ec4`), Zeile 37 (`2c9617a4`, noch auf dem alten 5c).
Gegenproben am 07.12., alle rot: 5b 23 von 23 und zum Zweig 8 von 8, 5c 13 von 13 (zum Zweig
stehen sie aus), Zeile 37 5 von 5. 5b und 5c laufen mit Datenbank unter `-race` grün. Auf #762 aufgesetzt in
der Historie des Sitzungszweigs (`680aa091`). Nach dem Merge dort `IsNullifierUsed` durch
`nullifierBelegt` ersetzen (`commit_schnellpfade_test.go`, `nullifier_zuruecknahme_test.go`,
Kommentar in `state.go`); lokal schon in `lokal/37-auf-5c-762h`.

**#762 bis zum Merge:** Prüfung (`session_01TjisVyzgQphKKA6LoxALpU`, Kopf `22ae1e9e`): kein Befund,
Hinweise H1 bis H3, behoben in `35057c15` (H2: `festlegen` wartet unter `cs.mu` höchstens 5 s),
`de3fbab4` (H3) und der Beschreibung (H1). Nachprüfung (Kopf `e4482436`): neu Punkt 1, ein Test
hing vom Scheduler ab, behoben in `013653ff`. Zweite Nachprüfung am Kopf `ef3000fd` (gepostet,
7519263809): nichts offen, „Mergen: ja“; CI dort 8 von 8 grün. Danach `main` (#761, nur Doku)
eingemischt. Offen: CI am neuen Kopf grün und fertig, dann Squash mit voller SHA und Baumvergleich.

3. **Konten-Shards:** `Range`, `Len`, `CombinedXOR` mit `defer` (Prüfung von #734, N1); bei
   `LockAddrs`/`TryLockAddrs` prüft die Wache die Aufrufer.
4. **Die Wache prüft jede Sperre,** auch in `mpc` und `wal`. Die übrigen Stellen (`OFFEN.md`: 209 an
   74 Sperren in `keeper`, 15 an 8 in `mpc` und `wal`) kommen in `sperreOhneDefer`, danach
   dateiweise Umbau. Ihre Grenzen (eigenes Interface, anderer Name; #737) in ihren Kommentar.
5. **Commit gescheitert gemeldet, aber geschehen** (Prüfung von #712, Befund 1): Neustart unter
   der Sperre. a: Wege unter `cs.mu`; b: Schnellpfade, mit Panik ab `Begin` und Nullifier beim
   Abbruch; c: Import und Resync, WAL-Untergrenze in ihrer Transaktion; d: V7-Upgrade.
6. **Registrierungs-Wiederholung:** INFO-7 (Rest); LOW-4 nur als Anleitung für den SQL-Weg.
7. **`pushSchlangen`:** Obergrenze, verwerfen statt Goroutine, Aufräumen.
8. **Website `aktiv_ab`:** nur gültige Daten.

**Bis zum Quantengeld** (05.12.): 2 bis 9, die neuen Befunde und neben dem Kern (`OFFEN.md`, je
ein PR): App: WalletConnect-Daten in SecureStore, iOS-Einträge ohne `THIS_DEVICE_ONLY` (Prüfung
von #163, Befund 2); biometric: pip und Pakete mit Hash (`tests.yml`, `alter-modell-messen.yml`,
`torch`; braucht `download.pytorch.org`). Alle M-Punkte in `OFFEN.md` gelten vor E1, neu dazu der
Nachweis für `PeerRegistry` und die Sperrprüfung nach einem Ladefehler. Ohne Sicherheitsfehler und
nicht vor dem Quantengeld nötig: Expo SDK heben (App, vor dem 01.03.2027, dann laufen die
Ausnahmen in `audit-ausnahmen.json` ab), Stichtage vor der Genesis entfernen
(`docs/STICHTAGE_VOR_GENESIS.md`, je Stichtag ein Kern-PR), `dbExec()`.

**Nicht in einer Sitzung lösbar:** Grundursache H3 (Annahmeweg neu, externe
Prüfung), Pflicht vor einem zweiten Erzeuger (`annahme_tor.go`).

## Quantengeld (eigene Sitzung, parallel seit 06.12.)

> „Bitte Bau beim Quantengeld weiter und versuche umsetzbare Lösungen für die Hauptprobleme
> zu finden damit das Quantengeld auch bald gelauncht werden kann“ (06.12. abends)

- Gemergt: #748 bis #750, #752 (A5), #755 (A4), #759 und #760 (A3); Plan: `UEBERGANG.md` 10. Seit
  07.12. abends `session_014qgGeHKkFLhM32FrvC1158` (Zweig `claude/quantengeld-05oxix`), Prüfsitzung
  `session_014qgGeHtobkdNv83UJS6QU8`; frühere Sitzungen: Archiv 07.12.
- **A3 erledigt (08.12.):** Release `quanten-s-nachweis-a5acd868…` (Tag `f57dcb84`), mit `pruefen`
  nachgerechnet (Archiv 08.12.). Den Text berichtigt der Betreiber von Hand (F11, Sitzungen: 403).
  Erinnerung per `send_later` in `session_014qgGeHKkFLhM32FrvC1158`, 08.12. 17:00 UTC; fällt sie
  aus, gilt F11. Weiter nur mit dem Betreiber (Betreiberliste E und F): F1, F2, F8 bis F11, E10, E11.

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
  behoben und nachgeprüft (05.12.). Lokale Commits, die noch nicht in einen PR
  gehören, sichert ein Merge `-s ours` im Sitzungszweig (Historie, kein Diff).
- **Prüfsitzungen posten nicht selbst** (der Auftrag kommt nicht vom Betreiber).
  Ihr Auftrag verlangt den Kommentartext zwischen Markern in der Antwort; die
  schreibende Sitzung reicht ihn unverändert weiter, mit Herkunft (seit #728).
- Toten Code und Umbauten nachweisen: Syntaxbaum ohne Kommentare vergleichen (`go/parser` mit
  Modus 0, `go/printer`), staticcheck mit `GOTOOLCHAIN=go1.27.4`.
- **Vor jedem Push** die Schritte des CI-Jobs `test` lokal (`go build ./cmd/aequitasd`,
  `go vet ./...`, `go test ./...`), auch bei Kommentaren (Tests lesen `block.go`). Mit Datenbank,
  `-race`, Gruppen wie `db-tests`, übersprungene Tests: `docs/GO_TESTS.md`.
- GitHub nur über `gh api`; Einstellungen, Umgebungen, Secrets, Inhalte von Artefakten und
  `aequitas.digital` sind nicht erreichbar (Live-Werte: `wache.yml`, `pruefstand-live.yml`).
- **Nur ein PR zur Zeit** über den Sitzungszweig. Fehlt einem fremden PR `main` oder braucht er
  Fixes: unverändert per Cherry-Pick neu (gleiche `patch-id`), Fixes obendrauf, den alten mit
  Verweis schließen (#740 → #741). Arbeitet die fremde Sitzung noch, vorher den Betreiber fragen.
- **Wochenlimit** (`get_session`, `rate_limit_info`; `allowed_warning` = nahe an der Grenze):
  eine Prüfsitzung für mehrere PRs (Kern, #751, #753 und #762: `session_01TjisVyzgQphKKA6LoxALpU`;
  Quantengeld: im PR; am Nutzungslimit per `send_message` fortsetzen, nicht erreichbar: eine
  neue), im Hintergrund warten. Nur ohne `send_message`: Prüf-Agent (D5). Prüftexte sofort posten:
  Sitzungen werden unerreichbar, und „not found“ heißt nicht sicher beendet (Archiv vom 07.12.).
