# Übergabe für die nächste Sitzung

**Zuerst lesen.** Nur der aktuelle Stand, höchstens etwa 150 Zeilen (AGENTS.md); nach jedem Merge
und größeren Schritt aktualisieren und pushen. Erledigtes steht in `docs/archiv/`. Was nur der
Betreiber tun kann, steht nur in **`docs/BETREIBER_LISTE.md`**.

Stand: 09.12.2026, 21:00 UTC. Gemergt am 09.12.: #767 (`18fb9fc5`, Kern, Zeile 37), #768
(`018b5abe`, Testskripte), #769 (`abd9cd17`) und #771 (`ac481741`, Kern, Zeile 43, Teil 1 und 2);
am 08.12.: #759 bis #762, #764, #765 (SHAs: Archive). Offen: #772 (Kern, K1a unten).
Kern-Sitzung seit 09.12., 20:23 UTC: `session_013bRLzGxXeYjsErFMSNS8oQ` (Zweig
`claude/wizardly-faraday-qlju7h`). Sie übernahm von `session_011TNNxAyT2iAxMCKMc2yzTZ`; deren
Zweig `claude/fehlerbehebung-fortsetzen-r18bu6` hält K1 und K2 (Merge `-s ours` `b47af6a6`).
Prüfsitzung der Kern-PRs bis #771: `session_011TNNxDcDR67JxsZoSiznaL` (für `get_session` hier
„not found“); ab #772 eine neue, im PR genannt.
Neben dem Kern offen (Quantengeld-Sitzung): #770 (Testskripte und Prüfstand; Nachprüfung am Kopf
`a586cb75`: zwei niedrige Befunde offen) und App #174 (iOS-Schlüsselbund); gemergt: App #172, #173.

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
`ProduceBlock`, 9, 5a, `wurzel-wettlauf`, 5b und 5c (#735 bis #765), Zeile 37 (#767), Zeile 43
(#769, #771). Je ein Kern-PR, in dieser Reihenfolge („kalt“: Zeile in `chain_accounts`, nicht in
`cs.accounts`; heute lädt der Knoten alle Konten, kalt wird eines erst ab 5 Mio.):

- **K1** (Commit `8f45eb22`, Kern +489/−38) ist am 09.12. nach den Zeilen von `OFFEN.md` geteilt,
  damit jeder Kern-PR bei etwa 400 Zeilen bleibt. **K1a** (#772, Zeile 50): `kontostandAnsichtLocked`
  (Frist 5 s, Lesefehler 503) und `/api/wirtschaft/konto`; im PR dazu die neuen Zeilen 53 bis 56.
  **K1b** (Zeile 51): die Ansichten von Quanten-W aus `8f45eb22`, mit ihrem Test.
- **K2** (52 und 55), `07c93f5d` und `fd16a186`: Die Registrierung nimmt
  bei einer kalten Adresse mit Zeile den gesperrten Weg; `/api/wirtschaft/konto` liest ein kaltes
  abgefragtes Konto ohne Sperre mit Frist, Lesefehler 503. Kern +359/−55, in `ci.yml` das
  Race-Muster um `TestWirtschaftKonto_Kalt` ergänzt. Gegenproben 9 von 9 rot.
- **K3** (53 und 56): `quantenWAnnehmen` liest vor der Sperre über `umzugNullifierInhaberLocked` und
  `dbExecCtx` das Feld `cs.activeTx` ohne `cs.mu`; `kontoNurLesen` wartet ohne Frist auf eine
  Verbindung (neu beim Bau von K2). Fix: vor der Sperre über den Pool lesen, mit Frist.
- Danach die vier Tests mit Lesern (`OFFEN.md` 49; im selben PR die Testkommentare, die `OFFEN.md`
  mit Zeilennummer nennen, und `snapshotForRollback` in eine Testdatei, 54), 46, 47 und 48, die
  übrigen Befunde vom 06. und 07.12., ein Test mit Datenbank zur Lücke aus #747, 5d, 3, 4, 6, 7, 8.

3. **Konten-Shards:** `Range`, `Len`, `CombinedXOR` mit `defer` (Prüfung von #734, N1); bei
   `LockAddrs`/`TryLockAddrs` prüft die Wache die Aufrufer.
4. **Die Wache prüft jede Sperre,** auch in `mpc` und `wal`. Die übrigen Stellen (`OFFEN.md`: 209 an
   74 Sperren in `keeper`, 15 an 8 in `mpc` und `wal`) kommen in `sperreOhneDefer`, danach
   dateiweise Umbau. Ihre Grenzen (eigenes Interface, anderer Name; #737) in ihren Kommentar.
5. **Commit gescheitert gemeldet, aber geschehen** (Prüfung von #712, Befund 1): Neustart unter
   der Sperre. a bis c erledigt (#753, #764, #765); offen d: V7-Upgrade.
6. **Registrierungs-Wiederholung:** INFO-7 (Rest); LOW-4 nur als Anleitung für den SQL-Weg.
7. **`pushSchlangen`:** Obergrenze, verwerfen statt Goroutine, Aufräumen.
8. **Website `aktiv_ab`:** nur gültige Daten.

**Bis zum Quantengeld** (05.12.): 2 bis 9, die neuen Befunde und neben dem Kern (`OFFEN.md`, je
ein PR): App: WalletConnect-Daten in SecureStore, iOS-Einträge ohne `THIS_DEVICE_ONLY` (Prüfung
von #163, Befund 2; Biometrie mit App #173 erledigt, Rest in App #174); biometric: pip und Pakete
mit Hash (`tests.yml`, `alter-modell-messen.yml`, `torch`; braucht `download.pytorch.org`). Alle
M-Punkte in `OFFEN.md` gelten vor E1, neu dazu der Nachweis für `PeerRegistry` und die Sperrprüfung
nach einem Ladefehler. Ohne Sicherheitsfehler und nicht vor dem Quantengeld nötig: Expo SDK heben
(App, vor dem 01.03.2027, dann laufen die Ausnahmen in `audit-ausnahmen.json` ab), Stichtage vor
der Genesis entfernen (`docs/STICHTAGE_VOR_GENESIS.md`, je Stichtag ein Kern-PR), `dbExec()`.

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
  eine Prüfsitzung für mehrere PRs (Kern und Quantengeld: im PR genannt; am Nutzungslimit per
  `send_message` fortsetzen, nicht erreichbar: eine neue), im Hintergrund warten. Nur ohne
  `send_message`: Prüf-Agent (D5). Prüftexte sofort posten: Sitzungen werden unerreichbar, und
  „not found“ heißt nicht sicher beendet (Archiv vom 07.12.).
