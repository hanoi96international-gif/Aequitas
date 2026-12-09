# Übergabe für die nächste Sitzung

**Zuerst lesen.** Nur der aktuelle Stand, höchstens etwa 150 Zeilen (AGENTS.md); nach jedem Merge
und größeren Schritt aktualisieren und pushen. Erledigtes steht in `docs/archiv/`. Was nur der
Betreiber tun kann, steht nur in **`docs/BETREIBER_LISTE.md`**.

Stand: 08.12.2026, 20:32 UTC. Gemergt am 08.12.: #759 (`f57dcb84`, Quantengeld A3), #760
(`38829d9f`), #761 (`a25dfe3d`, F11), #762 (`fe544cf1`, Kern `wurzel-wettlauf`), #764 (`f5a6f852`,
Kern 5b), #765 (`342523c5`, Kern 5c); am 07.12.: #747, #750 bis #753, #755 (SHAs: Archive).
Offen: #767 (Kern, Zeile 37, gesperrter Weg). Er übernimmt #766 unverändert per Cherry-Pick; die
Sitzung von #766 ist beendet (Betreiber, 08.12.). Prüfung von `session_011TNNxDcDR67JxsZoSiznaL`
(Kommentar auf #767): kein Fehler im Code, „Mergen: nein“ bis zu den Punkten 1 bis 7 (drei
niedrig, vier Hinweise). Nachprüfung (Kommentar, 20:30 UTC): 1 bis 7 behoben, kein neuer
Fehler, „Mergen: nein“ bis zu zwei neuen Hinweisen; behoben im letzten Commit, die zweite
Nachprüfung macht dieselbe Prüfsitzung. Kern-Sitzung seit 19:11 UTC:
`session_011TNNxAyT2iAxMCKMc2yzTZ` (Zweig `claude/fehlerbehebung-fortsetzen-r18bu6`). #763 ist
geschlossen (Archiv 08.12., „Kern“).
Entwurf zu Zeile 43 (nicht geprüft): `7f0b7269`, mit CI-Schritt unter `-race` mit Datenbank, im
Sitzungszweig gesichert (Merges `-s ours`, `7105eb34` und `d4632bb4`). Mit etwa 550 Zeilen im Kern
zu groß für einen PR; er wird geteilt: zuerst Überweisung und WAL, dann Stapel und Registrierung.
Beim Durchsehen gefunden, noch nicht in `OFFEN.md` (kommt mit dem ersten PR zu Zeile 43):
`handleWirtschaftKonto` ruft `umlaufBetrag` ohne `cs.mu` (über `gruenderStand` lädt es ein kaltes
Konto ohne Sperre, dazu liest es `cs.satzPlan`); die Ansichten von Quanten-W laden Konten unter
`RLock` (`quantenWMikroLocked` ruft `ensureAccountLoadedCtx`).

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
`ProduceBlock`, 9, 5a, `wurzel-wettlauf`, 5b und 5c (#735 bis #765). Je ein Kern-PR, in dieser
Reihenfolge: Zeile 37 (#767), die Kontofelder (Zeile 43, zwei PRs), die beiden Befunde vom
08.12. abends (oben, ohne Sperre und unter `RLock` geladen), die vier Tests mit Lesern (`OFFEN.md`,
neu 08.12.), 46, 47 und 48, die übrigen Befunde vom 06. und 07.12., ein Test mit Datenbank zur
Lücke aus #747, 5d, 3, 4, 6, 7, 8.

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
von #163, Befund 2) und Überschreiben des Schlüssels nach einem Lesefehler (neu 09.12.; Stand:
Abschnitt Quantengeld); biometric: pip und Pakete mit Hash (`tests.yml`,
`alter-modell-messen.yml`, `torch`; braucht `download.pytorch.org`). Alle M-Punkte in `OFFEN.md`
gelten vor E1, neu dazu der Nachweis für `PeerRegistry` und die Sperrprüfung nach einem
Ladefehler. Ohne Sicherheitsfehler und nicht vor dem Quantengeld nötig: Expo SDK heben (App, vor
dem 01.03.2027, dann laufen die Ausnahmen in `audit-ausnahmen.json` ab), Stichtage vor der Genesis
entfernen (`docs/STICHTAGE_VOR_GENESIS.md`, je Stichtag ein Kern-PR), `dbExec()`.

**Nicht in einer Sitzung lösbar:** Grundursache H3 (Annahmeweg neu, externe
Prüfung), Pflicht vor einem zweiten Erzeuger (`annahme_tor.go`).

## Quantengeld (eigene Sitzung, parallel seit 06.12.)

> „Bitte Bau beim Quantengeld weiter und versuche umsetzbare Lösungen für die Hauptprobleme
> zu finden damit das Quantengeld auch bald gelauncht werden kann“ (06.12. abends)

Stand: 09.12.2026, 16:45 UTC. Sitzung `session_014qgGeHKkFLhM32FrvC1158` (Zweig
`claude/quantengeld-05oxix` in allen vier Repos), behebt Fehler neben dem Kern. Prüfsitzungen:
`session_014qgGeGJ1Z6JEb47AsFZqqm` (#770), `session_014qgGeHQ3yDshszftFtJJuM` (App #173, #174).
Plan: `UEBERGANG.md` 10. Gemergtes steht in den Archiven, App #173 in `OFFEN.md`.

- **Offen #770** (Umzugstest wartet begrenzt; Prüfstand-Tunnel auf freiem Port mit Grenzen und
  Prüfungen; dazu diese Übergabe): Punkte der Prüfung behoben (`c877c0de`), Nachprüfung läuft.
- **Offen App #174** (iOS-Schlüsselbund, Schritt 2 von 2): Prüfung behoben in `9f502a6` (Wächter
  auf dem TypeScript-Parser), Nachprüfung als Nächstes. Der Kopf `8feadcc` (Merge `-s ours`, kein
  Diff) sichert die Entwürfe für Schritt 3 (`dd3d62e`) und Schritt 4 (`fa350f8`).
- **Danach, je ein App-PR:** Schritt 3 (Speicherfehler sichtbar), Schritt 4 (Import und
  Wiederherstellen: Speicher- und Netzfehler nicht als falsche Phrase), dann der Befund vom 09.12.
  (`OFFEN.md`: Lesefehler der Wallet-Adresse, Überschreiben des Schlüssels).
- **F11:** Den Text des Releases zu A3 berichtigt der Betreiber von Hand (Sitzungen: 403). Die
  Erinnerung ist auf seinen Wunsch auf den 09.12., 18:00 Uhr deutscher Zeit verschoben
  (`send_later` in dieser Sitzung). Weiter nur mit dem Betreiber (Betreiberliste E und F): F1, F2,
  F8 bis F11, E10, E11.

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
