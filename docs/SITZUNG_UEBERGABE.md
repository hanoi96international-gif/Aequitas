# Übergabe für die nächste Sitzung

**Zuerst lesen.** Nur der aktuelle Stand, höchstens etwa 150 Zeilen
(AGENTS.md). Nach jedem Merge und jedem größeren Schritt aktualisieren und
pushen. Erledigtes steht in `docs/archiv/` (bis 02.12.2026 und vom 03.12.).
Was nur der Betreiber tun kann, steht nur in **`docs/BETREIBER_LISTE.md`**.

Stand: 03.12.2026 (Sitzung „Weiter“, Zweig `claude/weiter-2ttz7w` in Aequitas,
biometric und proof-server).

## Auftrag des Betreibers (02.12.2026)

> „Alle Fehler müssen behoben werden bevor wir weiter machen mit Quantengeld etc“

- **Zuerst Fehler beheben und aufräumen.** Neue Funktionen ruhen, bis die Liste
  unten abgearbeitet ist. Im Kern gilt zusätzlich der **Feature-Stopp** aus
  AGENTS.md bis zur externen, menschlichen Prüfung.
- Grund: `docs/ANALYSE_UEBERBLICK_2026-12-02.md` (Befunde H1–H4, M1–M4, N1,
  Empfehlungen in Abschnitt 6, Nachträge in Abschnitt 8 und 9).

## Live

- Kette neu ab Genesis 15.11.2026 16:00 UTC (`aequitas-1926-1794758400`), ein
  Validator (C1), ein Vergleichsdienst, Coordinator im Einzelbetrieb.
- C1 läuft mit `7bbb98c` (seit 01.12. 15:11 UTC). Was danach gemergt wurde, hat
  keinen Deploy-Pfad. App v1.35.0 (02.12.).
- Der Standardzweig ist geschützt in Aequitas (`main`) und Aequitas-App
  (`aequitas-app`), `docs/github/MAIN_SCHUTZ.md`. In biometric und proof-server
  erst mit einem bezahlten Plan (A2). Offene PRs: keine, in keinem Repo.
- Von hier aus nicht erreichbar: `aequitas.digital`. Live-Werte liefern die
  Workflows (`wache.yml`, `pruefstand-live.yml`).

## Zweig `claude/weiter-2ttz7w`, noch nicht gemergt

**Aequitas, Doku und Regeln (kein Kern):** `4d2f0be1`, `012541c2`, `74187a17`,
`bcd644ac`, `5e13eabd`, `8bfc9702`, `ba7b5f07`, `2aed23db`, `799021cf`,
`4a47766c`, `66a0c64d` und dieser Stand. Inhalt: Analyse, Regeln in AGENTS.md,
`MAIN_SCHUTZ.md`, Betreiberliste, `STICHTAGE_VOR_GENESIS.md`, Sichtung in
`OFFEN.md`, Invarianten-Seite, Audit-Anfrage, Notfallplan-Entwurf,
`REPO_GROESSE.md`. Dazu ein Test-Skript
(`scripts/test_quanten_leitung_nicht_verpasst.sh`, Zeile in `ci.yml`), in
`wache.yml` nur Name und Kommentar.

**Aequitas, Kern**, je ein eigener PR in dieser Reihenfolge:

| # | Commit | Inhalt |
|---|---|---|
| 1 | `626ec7f6` | Fehler: `register_human` wurde beim Nachspielen auch bei Datenbankfehlern übersprungen. Jetzt nur, wenn die Wallet schon ein Mensch ist, sonst geht der ganze Block zurück. Missbrauchstest mit echter Datenbank, 4 Gegenproben rot |
| 2 | `9b2ecdbb` | Fehler: Scheiterte nach einem Fehler das Zurückrollen, lief der Knoten mit unsicherem Speicher weiter. Jetzt Neustart unter der Sperre. Tests mit und ohne Datenbank, Quelltexttest, 4 Gegenproben rot |
| 3 | `188b9b3f` | 24 Lesesperren mit `defer`, ohne Panik gleichwertig. +233/−179, fast nur Einrückung: `git show -w` zeigt +124/−70 |
| 4 | `f535725a` | Test: Bündel-Antworten der RPC müssen zum eigenen Eintrag gehören |
| 5 | `a779691b` | Test für den Genesis-Wächter (mit `ci.yml`-Zeile). Der StateRoot-Kommentar in `block.go` beschreibt jetzt, was der Code tut; der Syntaxbaum ohne Kommentare ist unverändert |
| 6 | `802d291b` | Toter Code: 29 nie benutzte Funktionen, Variablen und Felder (28 Dateien, +91/−343, nur Löschungen) |

**Reihenfolge nachgeprüft (03.12.):** Auf `origin/main` (`5faa5a02`) erst alle
Doku-Commits, dann die Kern-Commits 1–6 als Cherry-Pick: keiner hat einen
Konflikt, und der Endstand gleicht dem Zweig. `a779691b` braucht vorher
`012541c2` (gemeinsame Zeilen in `ci.yml`), deshalb kommt der Doku-PR zuerst.
Ob jeder Zwischenstand für sich baut und die keeper-Tests mit Datenbank
besteht, prüft ein Lauf vom 03.12. Das Ergebnis wird hier nachgetragen.

**biometric:** `cd7f880`: CI-Job `sandbox-als-root`, grün, `AGENTS.md`,
`CLAUDE.md`. `ef7f465`: `persist-credentials: false`.
**proof-server:** `6addf52`: `AGENTS.md`, `CLAUDE.md`,
`persist-credentials: false`. **App:** keine Änderung (Schritt 5 unten).

**So in PRs bringen (nur auf Wort des Betreibers, Betreiberliste D4):**
1. Je ein PR für die Doku in Aequitas, für biometric und für proof-server. Nach
   grüner, fertiger CI mergebar.
2. Danach die Kern-Commits 1–6 **je einzeln**. Je PR eine
   **Sicherheitsprüfung durch eine andere Sitzung** (frischer Kontext, nur Diff
   und betroffene Dateien), Ergebnis als PR-Kommentar. Gemergt frühestens am
   Kalendertag nach dem Öffnen, höchstens ein Kern-PR pro Tag.
3. Ohne weitere Zweige geht es nacheinander über den Sitzungszweig:
   `git checkout -B claude/weiter-2ttz7w origin/main`, den nächsten Commit per
   `git cherry-pick`, dann `git merge -s ours --no-edit origin/claude/weiter-2ttz7w`
   und normal pushen. Nie Force-Push.
4. Bis zum 22.12. fertig werden: Am 23.12. zieht C1 um, der Ziel-PR ändert
   ebenfalls Kern-Dateien (`docs/UMZUG_C1_2026-12-23.md`, Betreiberliste E7).

## Fehler beheben: nächste Schritte (Reihenfolge)

1. **17 Schreibsperren ohne `defer`** (`sperreOhneDefer`, 15 Funktionen).
   Kein bloßes `defer`: Unter `Lock` ändert der Code den Zustand, nach einer
   Panik gäbe das `defer` einen halben Zustand frei. Je Stelle prüfen:
   - Ändert der Code unter der Sperre nichts, was andere lesen: `defer` reicht,
     Nachweis wie bei `188b9b3f`.
   - Sonst Neustart unter der Sperre: für `cs.mu` mit `zustandAendern`
     (`atomic_abschluss.go`); für `dag.mu` fehlt das Gegenstück noch.
   - `AddPeerBlock` (2 Stellen) gibt die Sperre absichtlich vor Kanal-Sendungen
     frei („Fix 2“). Eigener, vorsichtiger Schritt, zuletzt.
   - Missbrauchstest je Muster: Panik unter der Sperre, dann muss der Neustart
     kommen (`atomicNeustart` ersetzen wie in `zurueckrollen_neustart_test.go`).
2. **`X-Forwarded-For` nur vom eigenen Proxy glauben** (`OFFEN.md`, Abschnitt
   „Ratenbegrenzung“). Heute glaubt `clientIP` jeder privaten Adresse außer
   dem Gateway. Stimmt die Proxy-Adresse nicht, zählen alle Nutzer als einer
   und bekommen 429. Darum zuerst klären, wie der Knoten die Adresse seines
   Proxys sicher erfährt (Caddy als Container in `aequitas-net`, siehe
   `deploy/`), dann ändern und den Angriff testen: ein anderer Container setzt
   den Kopf.
3. **Registrierungs-Wiederholung** (`OFFEN.md`, Code 7): INFO-8 (Fehler über
   Teilstring, besser typisiert, mit Gleichwertigkeitsnachweis), INFO-7 (Rest).
   LOW-4 nur als Anleitung für den SQL-Weg: Eine neue Admin-Aktion wäre ein
   zustandsändernder Endpunkt und fällt unter den Feature-Stopp.
4. **Nachprüfung der 41 Kern-PRs ohne Sicherheitskommentar** (Befund H2), in
   einer anderen Sitzung als der, die sie geschrieben hat: #213 #216 #218 #219
   #220 #221 #222 #232 #240 #279 #280 #294 #301 #304 #305 #413 #416 #422 #462
   #468 #469 #470 #487 #498 #513 #514 #570 #573 #579 #604 #613 #614 #616 #617
   #622 #632 #645 #676 #679 #696 #698. Je PR den Kern-Diff lesen
   (`gh api repos/hanoi96international-gif/Aequitas/pulls/<n>/files`), mit dem
   heutigen Code abgleichen, Befunde als Fehlerkorrektur-PR.
   Stand 03.12.: #213, #218 und #294 ohne Befund, #222 mit einem (`OFFEN.md`,
   neu 03.12.). Weiter nach Risiko: #221 #220 #219 #216 #232 #305 #416 #622
   #645, dann der Rest (meist Stichtage, Ansichten, Doku).
5. **App (Aequitas-App), blockiert:** `ws`-Lücke GHSA-37g9-w4hg-h9qr wie
   Aequitas #708 per `overrides` schließen (6.2.7, 7.5.14, 8.23.0). Die CI soll
   schon bei „hoch“ rot werden, Ausnahmen nur begründet und mit Ablaufdatum in
   einer Datei. Dazu die Regeln „Pruefbarkeit“ und „Sicherheit“ in die
   AGENTS.md der App. Die App-AGENTS.md verlangt vorher die Expo-Doku v54. Am
   03.12. durfte die Sitzung `docs.expo.dev` nicht lesen (Netzfreigabe erteilt,
   der Abruf selbst wurde abgelehnt). Der Betreiber entscheidet, wie es weitergeht.
6. **Stichtage vor der Genesis entfernen** (`docs/STICHTAGE_VOR_GENESIS.md`):
   je Stichtag ein Kern-PR, samt Wächter, dessen Test, `ci.yml`-Zeile und
   `/api/status`-Feld. Nachweis: Nachspielen ab Block 1 auf dem Server mit
   derselben StateRoot. Erst nach den PRs oben.
7. **`dbExec()` entfernen:** später, rein mechanisch (bewusst stehen gelassen).

**Nicht in einer Sitzung lösbar:** Grundursache H3 (Annahmeweg neu bauen,
externe Prüfung), Pflicht vor einem zweiten Erzeuger (`annahme_tor.go`).

## Angehalten (nicht weiterbauen)

- **Stichtag Mitbestimmung (15.12.2026):** Zwischenstand `9220d3ab` liegt nur
  auf `origin/claude/trusting-johnson-ixavz5`. Ein neuer Stichtag fällt unter
  den Feature-Stopp. Auf `main` schläft sie (`mitbestimmungAbUnix = math.MaxInt64`).
- Quantengeld (Wege B und C), Iris-Station, PQ Stufe 1: Betreiberliste F.

## Arbeitsweise (vom Betreiber festgelegt)

- Antworten auf Deutsch, mit „du“. Bei allem, was eine Freigabe braucht, den
  Link schicken. Mergen und Veröffentlichen nur auf ausdrückliches Wort des
  Betreibers und nach den Regeln in AGENTS.md.
- Nie Geheimnisse im Chat erfragen. Keine Impressum-Daten erfinden. Das Repo
  ist öffentlich: keine persönlichen Daten, keine Angriffsanleitungen.
- Push nur auf den Zweig der Sitzung, **nie Force-Push**, keine Zweige löschen,
  keine Historie umschreiben. Squash-Merge mit der vollen 40-stelligen SHA.
- Jeder PR hat den Abschnitt **Sicherheit** (5 Fragen aus AGENTS.md). Zu jeder
  neuen Prüfung ein Missbrauchstest. Gegenprobe durch Mutation: die Regel
  zurückdrehen, dann muss der Test rot werden.
- Toten Code und Umbauten nachweisen: Syntaxbaum ohne Kommentare vergleichen
  (`go/parser` mit Modus 0, `go/printer`), staticcheck mit `GOTOOLCHAIN=go1.27.4`.
- Lokale Go-Tests: zuerst `df -h /`, bei vollem Platz `go clean -cache`. Nach
  einem Neustart des Containers ist PostgreSQL aus: `pg_ctlcluster 16 main
  start`. Datenbank-Tests (`_RealDB`) laufen nur mit `AEQUITAS_TPS_BENCH=1` und
  `DATABASE_URL=postgres://postgres:postgres@localhost:5432/aeq_ci_realdb?sslmode=disable`,
  sonst werden sie übersprungen. Einrichtung: Archiv, Abschnitt „Unruhe
  im Vier-Knoten-Test“.
- Leserechte auf GitHub gehen über `gh api`. Einstellungen, Umgebungen und
  Secrets lassen sich aus der Sitzung weder lesen noch schreiben.
