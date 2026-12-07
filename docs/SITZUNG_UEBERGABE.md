# Übergabe für die nächste Sitzung

**Zuerst lesen.** Nur der aktuelle Stand, höchstens etwa 150 Zeilen
(AGENTS.md); nach jedem Merge und größeren Schritt aktualisieren und pushen.
Erledigtes steht in `docs/archiv/`. Was nur der Betreiber tun kann, steht nur
in **`docs/BETREIBER_LISTE.md`**.

Stand: 07.12.2026, 17:55 UTC. Gemergt am 07.12.: #747 (`3f3e49e8`), #750 (Kern, A2 der
Quantengeld-Sitzung), #751 (`dc673d76`, Kern, Schritt 9), #752 (`08a9ebf7`, Quantengeld A5),
#755 (`405964d6`, Quantengeld A4). Offen: #753 (Kern, Schritt 5a, mit dieser Übergabe; Prüfung
gepostet: Code richtig, Hinweise H1 bis H4, im PR behoben; Nachprüfung bei
`session_01TjisVyzgQphKKA6LoxALpU`). #746: Prüfung und Nachprüfung gepostet, nichts offen.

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
- **Gemergt am 03. bis 07.12.:** Archive vom 04. bis 07.12., zuletzt #747, #750 bis #752 und #755 (07.12.).
- **Vor dem nächsten Deploy des Knotens** (Betreiberliste E9): Seit #723 muss
  der Knoten seinen Proxy per Name finden (`VERTRAUTER_PROXY`, ohne Variable
  `aequitas-caddy`), sonst zählen alle Nutzer unter einer Adresse.
- **23.12.: Umzug von C1** (E7, `docs/UMZUG_C1_2026-12-23.md`). Der Ziel-PR ändert
  Kern-Dateien (`p2p.go`, `sync_blocks.go`) und wird am 23.12. gemergt: spätestens
  am 22.12. öffnen und prüfen lassen, am 23.12. keinen anderen Kern-PR mergen.

## Fehler beheben: nächste Schritte (Reihenfolge)

Erledigt aus „1-9 erstmal fixen“: 1 (#735, #736), Methodenwerte aus 9 und Nachzug (#737),
Testbefunde vom 06.12. (#741), 2a (#745), 2b (#746), `ProduceBlock` (#747), 9 (#751). Je ein
Kern-PR, in dieser Reihenfolge: 5a (#753) bis 5c, Zeile 37 von `OFFEN.md` (gesperrter Weg), die
übrigen Befunde vom 06. und 07.12. (Wurzel: `wurzel-wettlauf`), ein Test mit Datenbank zur Lücke
aus #747, 5d, 3, 4, 6, 7, 8.
In der Historie des Sitzungszweigs, je nach dem Vorgänger per Cherry-Pick auf `main`: 5a
(`cc5386f4`; in #753 als `55dc89be`, gleiche `patch-id`; auf `main` mit dessen Merge), 5b
(`7cdeb818`, dazu `ad860029`: `neustartBeiAbbruch` statt `beiPanik`, sonst meldet
`TestSperre_ImmerMitDefer` das `defer`), 5c (`b3e56621`), Zeile 37, gesperrter Weg (`2c9617a4`).
Gegenproben am 07.12.: 5b 23 von 23, 5c 13 von 13, Zeile 37 5 von 5 rot; die vollen Läufe mit
Datenbank stehen aus. Seit #753 (H1) rollt ein Commit, der sicher nichts festschrieb
(`pq.ErrInFailedTransaction`, `errNichtFestgeschrieben`), zurück; in 5b und 5c nachziehen.

3. **Konten-Shards:** `Range`, `Len`, `CombinedXOR` mit `defer` (Prüfung von
   #734, N1); bei `LockAddrs`/`TryLockAddrs` prüft die Wache die Aufrufer.
4. **Die Wache prüft jede Sperre,** auch in `mpc` und `wal`. Die übrigen Stellen
   (`OFFEN.md`: 209 an 74 Sperren in `keeper`, 15 an 8 in `mpc` und `wal`) kommen
   in `sperreOhneDefer`, danach dateiweise Umbau. Ihre Grenzen (eigenes
   Interface, anderer Name; #737, „Nicht hier“) kommen in ihren Kommentar.
5. **Commit gescheitert gemeldet, aber geschehen** (Prüfung von #712, Befund 1): Neustart unter
   der Sperre. a: Wege unter `cs.mu`; b: Schnellpfade, mit Panik ab `Begin` und Nullifier beim
   Abbruch; c: Import und Resync, WAL-Untergrenze in ihrer Transaktion; d: V7-Upgrade.
6. **Registrierungs-Wiederholung:** INFO-7 (Rest); LOW-4 nur als Anleitung für
   den SQL-Weg (eine Admin-Aktion wäre ein neuer Endpunkt, Feature-Stopp).
7. **`pushSchlangen`:** Obergrenze, verwerfen statt Goroutine, Aufräumen.
8. **Website `aktiv_ab`:** nur gültige Daten.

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

> „Bitte Bau beim Quantengeld weiter und versuche umsetzbare Lösungen für die Hauptprobleme
> zu finden damit das Quantengeld auch bald gelauncht werden kann“ (06.12. abends)

- Bis 07.12. nachmittags `session_01Y8yGds4mEXFsMfvMt1ZZSP` (am Nutzungslimit), seitdem „Übergabe
  Quantengeld“ (`session_011TNNxDJckmRRYt6Fi2kVpX`, Zweig `claude/uebergabe-quantengeld-0z97q9`).
  Gemergt: #748 bis #750, #752 (A5). Plan: `UEBERGANG.md` 10. **A4 ist #755** (`kasse.py`; Prüfung:
  `session_011TNNxCY3s2mPsvnaQgXWVe`, Befunde behoben, Nachprüfung dort), **danach A3** (R7-Nachweise
  dauerhaft ablegen, Frist 19.02.2027; Ja am 07.12., vor dem ersten Ablegen nachfragen, F7; Patch nur
  beim Betreiber, sonst neu: nachrechnen mit `aequitasd quanten-s-nachweis` gegen `http://127.0.0.1`).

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
- Toten Code und Umbauten nachweisen: Syntaxbaum ohne Kommentare vergleichen
  (`go/parser` mit Modus 0, `go/printer`), staticcheck mit `GOTOOLCHAIN=go1.27.4`.
- **Vor jedem Push** die Schritte des CI-Jobs `test` lokal (`go build ./cmd/aequitasd`,
  `go vet ./...`, `go test ./...`), auch bei Kommentaren (Tests lesen `block.go`).
- **Go-Tests lokal und CI `db-tests`** (Datenbank-Variablen, `-race`, Gruppen,
  übersprungene Tests): `docs/GO_TESTS.md`.
- GitHub nur über `gh api`; Einstellungen, Umgebungen, Secrets und der Inhalt von
  Artefakten der Actions-Läufe sind aus der Sitzung nicht erreichbar (ihre Angaben
  mit `expires_at` schon: `gh api …/runs/<id>/artifacts`), `aequitas.digital` auch
  nicht (Live-Werte: `wache.yml`, `pruefstand-live.yml`).
- **Nur ein PR zur Zeit** über den Sitzungszweig. Fehlt einem fremden PR `main`
  oder braucht er Fixes: unverändert per Cherry-Pick neu (gleiche `patch-id`, die
  Prüfung gilt weiter), Fixes obendrauf, den alten mit Verweis schließen (#740 → #741,
  #744 → #745). Arbeitet die fremde Sitzung noch, vorher den Betreiber fragen.
- **Wochenlimit** (`get_session`, `rate_limit_info`; `allowed_warning` = nahe an der Grenze):
  eine Prüfsitzung für mehrere PRs (Kern, #751 und #753: `session_01TjisVyzgQphKKA6LoxALpU`;
  Quantengeld: im PR; am Nutzungslimit per `send_message` fortsetzen, nicht erreichbar: eine
  neue), im Hintergrund warten. Nur ohne `send_message`: Prüf-Agent (D5). Am 07.12. unerreichbar:
  `session_01Y8yGds4mEXFsMfvMt1ZZSP`, `session_01Y8yGduBWr1xyDyBM35txLk`; Prüftexte darum sofort posten.
