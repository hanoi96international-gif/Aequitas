# Erledigt am 03.12.2026 (Sitzung „Weiter“, Zweig `claude/weiter-2ttz7w`)

Aus der Übergabe hierher verschoben. Der aktuelle Stand steht in
`docs/SITZUNG_UEBERGABE.md`. Nichts davon ist gemergt, solange die Übergabe
es nicht sagt.

## Kern (Aequitas)

- **Offen 2 behoben** (`9b2ecdbb`): Scheitert nach einem Fehler das
  Zurückrollen, startet der Knoten unter der Sperre neu, wie nach einer
  Panik. Alle sieben Fehlerpfade gehen über `zurueckrollenOderNeustart`. Ein
  Quelltexttest hält das für neue Aufrufe fest. Doku: `4a47766c`.
- **24 Lesesperren mit `defer`** (`188b9b3f`): Jede `RLock`-Stelle ohne
  `defer` ist in eine kleine Funktion gefasst oder hat das `defer` direkt
  hinter dem `RLock`. Ohne Panik gleichwertig. `sperreOhneDefer` hält nur noch
  die 17 Schreibstellen.

## Doku und Betrieb (Aequitas, `66a0c64d`)

- `wache.yml` heißt „Wache“. Der Kommentar nennt den echten Takt (im Mittel
  3,4 Läufe am Tag, Median 7,1 h, längste Lücke 21,5 h, Befund M1) und
  verweist auf B1.
- `docs/NOTFALLPLAN.md` als Entwurf, ohne Namen, Orte oder Geheimnisse
  (Betreiberliste A6).
- `docs/REPO_GROESSE.md`: gemessen statt geschätzt. Die Historie bleibt
  unverändert.
- Nachtrag in `docs/ANALYSE_UEBERBLICK_2026-12-02.md`, Abschnitt 9.

## Biometrie (`aequitas-biometric-beta`)

- `cd7f880`: CI-Job `sandbox-als-root`. Er lässt die Sandbox-Tests als root
  laufen und schlägt bei jedem Überspringen fehl. Die Dateien liegen dafür
  unter `/tmp`, weil der Arbeiter auf eine fremde Kennung wechselt. Lauf
  47048128637: alle drei Jobs grün, 28 bestanden.
- `cd7f880`: `AGENTS.md` (Regeln an Python angepasst) und `CLAUDE.md`.
- `ef7f465`: `persist-credentials: false` in `alter-modell-messen.yml` und
  `build-and-publish-image.yml`.

## Proof-Server (`aequitas-proof-server`)

- `6addf52`: `AGENTS.md` (Regeln an Node angepasst, eigene Regel für Schaltung
  und Zeremonie), `CLAUDE.md`, `persist-credentials: false` in `ci.yml`.

## Nachprüfung alter Kern-PRs (Befund H2), Stand 03.12.

41 von 41 geprüft: Kern-Diff gelesen und mit dem heutigen Code abgeglichen.

- Ohne Befund: #213 #216 #218 #219 #220 #232 #240 #279 #280 #294 #301 #304 #305
  #413 #416 #422 #462 #468 #469 #470 #487 #498 #513 #570 #573 #579 #604 #613
  #614 #617 #622 #645 #676 #679. In #579 und #617 ändern sich im Kern nur
  Kommentare.
- Mit Befund: #221 und #222. Die Warteschlangen der Block-Pushes haben keine
  Obergrenze, und bei Überlauf startet jeder Push eine eigene Goroutine
  (`OFFEN.md`, neu 03.12.). #632: `NeuesteBlockZeit` gibt eine Lesesperre
  aus `TryRLock` ohne `defer` frei; die Sperrprüfung erkennt Try-Formen nicht
  (`OFFEN.md`, Code 7b).
- Bemerkungen ohne Fehler: Bei #213 entfällt unter Last nur die
  Nonce-Vorprüfung der Annahme. Verbindlich prüfen die Annahme unter der Sperre
  des Absenders und jeder Knoten beim Nachspielen. Die Stichhöhe aus #498 galt
  nur für die alte Kette; die heutige `genesis.json` setzt `pq_stempel.ab_hoehe`
  auf 3600.
- Website-Skripte #514 #616 #696 #698 (XSS-Prüfung, 03.12.): kein Fund. #514
  (Explorer) schreibt Werte über `textContent`, als Zahl oder als per Muster
  geprüfte Adresse. #698 setzt die Zähler über `setText` (`textContent`). #616
  und #696 bringen nur Übersetzungstexte ohne Markup oder Links. `setLang` in
  `landing.js` füllt `innerHTML` nur aus der festen Tabelle `T` und mit einem
  Datum. Nebenbefund, niedrig: ein unsinniges `aktiv_ab` des eigenen Knotens
  ergibt „Invalid Date“ (`OFFEN.md`, neu 03.12., Website).

## Sicherheitsprüfung der vier PRs (03.12.)

Je eine andere Sitzung hat geprüft, Ergebnis als PR-Kommentar. Keine hohen und
keine mittleren Befunde.

- **proof-server #37:** ohne Befund. Der Hinweis (`persist-credentials` im Job
  `test` von `build-image.yml`) ist in `6e7a212` behoben. Den Nachtrag hat die
  Prüfsitzung geschrieben. Ihr Auftrag erlaubte nur einen Kommentar, deshalb
  steht er im Wortlaut und mit Herkunftsangabe von der schreibenden Sitzung im
  PR.
- **App #159:** Niedrig: Eine Meldung ohne Paketnamen bekam „?“, und eine
  Ausnahme mit dem Schlüssel „?“ passte darauf. Behoben in `3b50907`: Namen und
  Schlüssel müssen gültige npm-Namen sein, die Zählung muss genau stimmen, jede
  neue Prüfung hat einen Test (56 Fälle). Der `glob`-Bereich bleibt, er ist
  genau die Vereinigung zweier GHSA-Bereiche. Der Hinweis zu WalletConnect
  steht in `OFFEN.md`.
- **biometric #134:** Niedrig: xfail, xpass und abgewählte Tests wurden nicht
  erkannt, und die Tests prüften weniger, als der Job verspricht. Behoben in
  `6384b02`: Suchmuster und JUnit-Prüfer mit Mindestzahl, zwei neue Tests
  (no_new_privs, alle Grenzen, UID/GID/Gruppen/Fähigkeiten, kein Weg zurück zu
  root), Testwerkzeuge mit Hash. Rest in `OFFEN.md`.
- **Doku-PR #710:** Niedrig: Abschnitt 8 der Analyse nannte Kern-Commits als
  behoben, die noch nicht auf `main` sind. Hinweise: Bindung der Prüfungen an
  GitHub Actions in den JSON-Dateien, Abschalten der Regel und Regel 2,
  `strict` bewusst entscheiden (Betreiberliste A13), `${PID:-}` im Trap des
  Test-Skripts. Alles in diesem PR behoben.

## Reihenfolge der Kern-PRs nachgeprüft (03.12.)

Auf `origin/main` (`5faa5a02`) erst alle Doku-Commits, dann die Kern-Commits 1–6
(`626ec7f6`, `9b2ecdbb`, `188b9b3f`, `f535725a`, `a779691b`, `802d291b`) als
Cherry-Pick: keiner hat einen Konflikt, und der Endstand gleicht dem alten
Zweig. `a779691b` braucht vorher `012541c2` (gemeinsame Zeilen in `ci.yml`),
deshalb kommt der Doku-PR zuerst. Jeder Zwischenstand einzeln: baut, `go vet`
sauber, keeper-Tests und Gruppe `realdb` (frische Datenbank) grün, 280–281
bestanden, 0 rot. Die zwei Tests mit `AEQUITAS_DB_B` überspringt auch die CI;
auf dem Zweig sind sie grün.

