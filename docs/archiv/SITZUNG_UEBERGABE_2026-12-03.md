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

37 von 41 geprüft: Kern-Diff gelesen und mit dem heutigen Code abgeglichen.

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
- Offen: #514 #616 #696 #698, die Website-Skripte. Stichprobe: `innerHTML`
  bekommt nur feste Übersetzungstexte oder Werte durch `sanitize`. Eine
  vollständige XSS-Prüfung fehlt noch.
