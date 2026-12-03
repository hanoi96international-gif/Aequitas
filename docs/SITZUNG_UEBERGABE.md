# Übergabe für die nächste Sitzung

**Zuerst lesen.** Diese Datei hält nur den aktuellen Stand, höchstens etwa 150
Zeilen (AGENTS.md). Nach jedem Merge und jedem größeren Schritt aktualisieren und
pushen. Erledigtes wandert nach `docs/archiv/`. Der Verlauf bis zum 02.12.2026
steht in `docs/archiv/SITZUNG_UEBERGABE_bis_2026-12-02.md`.

Was nur der Betreiber tun kann, steht an **einer** Stelle:
**`docs/BETREIBER_LISTE.md`**. Keine weiteren Listen offener Punkte anlegen.

Stand: 03.12.2026 (Sitzung „Weiter“, Zweig `claude/weiter-2ttz7w`).

## Auftrag des Betreibers (02.12.2026)

> „Alle Fehler müssen behoben werden bevor wir weiter machen mit Quantengeld etc“

Das heißt:
- **Zuerst Fehler beheben und aufräumen.** Quantengeld, Iris, Mitbestimmung und
  alle anderen neuen Funktionen ruhen, bis die Liste unten abgearbeitet ist.
- Im Kern gilt zusätzlich der **Feature-Stopp** aus AGENTS.md, bis eine externe,
  menschliche Prüfung abgeschlossen ist. Kern sind `x/humanity/keeper`,
  `x/humanity/{mpc,wal,bereiche,secp}`, `cmd/aequitasd`, `contracts/` und
  `genesis.json`.
- Grund für beides: `docs/ANALYSE_UEBERBLICK_2026-12-02.md` (Befunde H1–H4,
  M1–M4, N1, Empfehlungen in Abschnitt 6, Nachtrag in Abschnitt 8).

## Live

- Kette neu ab Genesis 15.11.2026 16:00 UTC (`aequitas-1926-1794758400`), ein
  Validator (C1), ein Vergleichsdienst, Coordinator im Einzelbetrieb.
- C1 läuft mit `7bbb98c` (seit 01.12. 15:11 UTC). Was danach gemergt wurde, hat
  keinen Deploy-Pfad.
- App v1.35.0 (02.12.).
- `main` ist in Aequitas und Aequitas-App geschützt (seit 02.12. 23:13 Uhr,
  `docs/github/MAIN_SCHUTZ.md`). In biometric und proof-server geht das erst mit
  einem bezahlten Plan.
- Offene PRs: keine, in keinem der vier Repos.
- Von hier aus nicht erreichbar: `aequitas.digital` (die Netzregel der Sitzung
  lässt es nicht durch). Live-Werte liefern die Workflows (`wache.yml`,
  `pruefstand-live.yml`).

## Zweig `claude/weiter-2ttz7w` (Aequitas), noch nicht gemergt

| Commit | Inhalt | Kern? |
|---|---|---|
| `4d2f0be1` | Analyse zu Punkt 5, Übergabe | nein |
| `012541c2` | AGENTS.md: Feature-Stopp, Merge-Regeln; `MAIN_SCHUTZ.md`; Test für den Wächter der Quantenleitungen | nein |
| `a779691b` | Test für den Genesis-Wächter (`scripts/test_genesis_passt.sh`, Zeile in `ci.yml`); der StateRoot-Kommentar in `block.go` beschreibt jetzt, was der Code tut | **ja**, nur ein Kommentar |
| `74187a17`, `bcd644ac` | `MAIN_SCHUTZ.md`: Anleitung verbessert, Regeln eingerichtet und nachgeprüft | nein |
| `f535725a` | Test: Bündel-Antworten der RPC müssen zum eigenen Eintrag gehören (Testlücke) | **ja**, nur Test |
| `802d291b` | Toter Code im Kern: 29 nie benutzte Funktionen, Variablen und Felder entfernt (28 Dateien, +91/−343) | **ja** |
| `5e13eabd` | `docs/STICHTAGE_VOR_GENESIS.md` (alle 23 geprüft, keiner herabstufbar), Nachtrag zur Analyse | nein |
| `8bfc9702`, `ba7b5f07`, `2aed23db` | Betreiberliste, kurze Übergabe, Archiv; Sichtung in `OFFEN.md`; Invarianten-Seite, Audit-Anfrage | nein |
| `626ec7f6` | Fehler: `register_human` wurde beim Nachspielen auch bei Datenbankfehlern übersprungen. Jetzt nur bei „schon registriert“, sonst ganzer Block zurück. Dazu drei veraltete Kommentare. Missbrauchstest mit echter Datenbank, 4 Gegenproben rot | **ja** |
| `9b2ecdbb` | Fehler: Scheiterte nach einem Fehler das Zurückrollen, lief der Knoten mit unsicherem Speicher weiter. Jetzt Neustart unter der Sperre (wie nach einer Panik), alle sieben Fehlerpfade über `zurueckrollenOderNeustart`. Tests mit und ohne Datenbank, Quelltexttest, 4 Gegenproben rot | **ja** |
| dieser Stand | Doku zu `9b2ecdbb` (Invarianten, `OFFEN.md`, Übergabe) | nein |

Nachweise: `go test ./...` grün, vorher auch `-race`; `gofmt`; staticcheck meldet
die entfernten Stellen nicht mehr. Syntaxbäume ohne Kommentare: In `a779691b`
ist `block.go` unverändert. In `802d291b` wird in jeder Go-Datei nur gelöscht;
die einzige andere Änderung ist ein umbenannter Name in einer Testmeldung.

**So in PRs bringen (nur auf Wort des Betreibers):**
1. Ein PR nur mit Doku und Regeln (alle Zeilen „nein“). Kann sofort nach grüner
   CI gemergt werden.
2. Danach die fünf Kern-Commits **je einzeln**, in dieser Reihenfolge:
   `626ec7f6` (Fehler im Nachspielen, wichtigster), `9b2ecdbb` (Neustart,
   wenn das Zurückrollen scheitert), `f535725a` (Test),
   `a779691b` (Kommentar), `802d291b` (toter Code). Je PR eine
   **Sicherheitsprüfung durch eine andere Sitzung** (frischer Kontext, nur Diff
   und betroffene Dateien), Ergebnis als PR-Kommentar. Gemergt frühestens am
   Kalendertag nach dem Öffnen, höchstens ein Kern-PR pro Tag.
3. Getrennte PRs brauchen getrennte Zweige. Die Sitzung darf nur auf ihren
   eigenen Zweig pushen: weitere Zweige nur mit Erlaubnis des Betreibers.
   Sonst nacheinander über den Sitzungszweig, nie mit Force-Push.
4. Bis zum 22.12. fertig werden: Am 23.12. zieht C1 um, der Ziel-PR ändert
   ebenfalls Kern-Dateien (`docs/UMZUG_C1_2026-12-23.md`, Betreiberliste E7).

## Fehler beheben: nächste Schritte (Reihenfolge)

1. **Bekannte Fehler im Code, Gruppe H beheben.** Die Sichtung steht oben in
   `docs/OFFEN.md` (02.12.). Die beiden Funde vom 02.12. sind behoben
   (Offen 1: `626ec7f6`, Offen 2: `9b2ecdbb`, je eigener PR). Als Nächstes
   die 41 Sperren ohne `defer` (`sperreOhneDefer`, eine Panik hält sonst den
   einzigen Validator an), in kleinen Kern-PRs. Dann `X-Forwarded-For` nur
   vom eigenen Proxy glauben, dann die Robustheit bei der
   Registrierungs-Wiederholung. Gruppe M kommt in den Prüfauftrag und muss
   vor Betreiberpunkt E1 erledigt sein.
2. ~~Invarianten-Seite und Audit-Anfrage~~ erledigt am 02.12.
   (`docs/BLOCK_ANWENDEN_INVARIANTEN.md`, `docs/AUDIT_ANFRAGE.md`).
   Abschicken der Anfrage: Betreiberliste D1.
3. **Nachprüfung der 41 Kern-PRs ohne Sicherheitskommentar** (Befund H2), in
   einer anderen Sitzung als der, die sie geschrieben hat: #213 #216 #218 #219
   #220 #221 #222 #232 #240 #279 #280 #294 #301 #304 #305 #413 #416 #422 #462
   #468 #469 #470 #487 #498 #513 #514 #570 #573 #579 #604 #613 #614 #616 #617
   #622 #632 #645 #676 #679 #696 #698. Je PR den Kern-Diff lesen
   (`gh api repos/hanoi96international-gif/Aequitas/pulls/<n>/files`), mit dem
   heutigen Code abgleichen, Befunde als Fehlerkorrektur-PR. Ein Fund ist ein
   Fehler, kein Feature.
4. **App (Aequitas-App):** `ws`-Lücke GHSA-37g9-w4hg-h9qr wie Aequitas #708 per
   `overrides` schließen. Die CI soll schon bei „hoch“ rot werden; eine
   Ausnahme nur begründet und mit Ablaufdatum in einer Datei. Vorher die
   Expo-Doku v54 lesen (App-AGENTS.md). Dazu die Regeln „Pruefbarkeit“ und
   „Sicherheit“ in die AGENTS.md der App.
5. **Biometrie:** ein CI-Job, der die Sandbox-Tests als root laufen lässt. Der
   Produktionspfad gibt als root seine Rechte ab, das prüft die CI heute
   nicht (N1).
6. **AGENTS.md und CLAUDE.md (`@AGENTS.md`)** in biometric und proof-server, mit
   denselben Regeln wie in Aequitas, angepasst an Python.
7. **Wache:** Die Doku nennt „alle 10 Minuten“, tatsächlich läuft sie im
   Mittel 3,4-mal am Tag (M1). Die Doku richtigstellen. Der externe Dienst ist
   Betreiberpunkt B1.
8. **Notfallplan** (`docs/NOTFALLPLAN.md`) als Entwurf. Keine Namen oder Orte
   erfinden: Die Lücken füllt der Betreiber außerhalb des Repos.
9. **Repo-Größe (N1):** 31 Versionen der APK und ein Binary in der Historie.
   Nur feststellen und dokumentieren, **keine** Historie umschreiben.
10. **Stichtage vor der Genesis entfernen** (`docs/STICHTAGE_VOR_GENESIS.md`):
    je Stichtag ein Kern-PR, samt Wächter, dessen Test, `ci.yml`-Zeile und
    `/api/status`-Feld. Nachweis: Nachspielen ab Block 1 auf dem Server mit
    derselben StateRoot. Erst nach den PRs aus dem Abschnitt oben.
11. **`dbExec()` entfernen** ist ein späterer, rein mechanischer Schritt
    (bewusst stehen gelassen).

**Nicht in einer Sitzung lösbar:** die Grundursache H3 (Annahmeweg neu bauen,
externe Prüfung). Sie ist Pflicht vor einem zweiten Erzeuger. Bis dahin gilt:
nur ein annehmender Knoten (`annahme_tor.go`).

## Angehalten (nicht weiterbauen)

- **Stichtag Mitbestimmung (15.12.2026):** Zwischenstand `9220d3ab` liegt nur
  auf `origin/claude/trusting-johnson-ixavz5`. Ein neuer Stichtag fällt unter
  den Feature-Stopp. Auf `main` schläft die Mitbestimmung
  (`mitbestimmungAbUnix = math.MaxInt64`).
- Quantengeld (Wege B und C), Iris-Station, PQ Stufe 1: geparkt, siehe
  Betreiberliste, Abschnitt F.

## Arbeitsweise (vom Betreiber festgelegt)

- Antworten auf Deutsch, mit „du“. Bei allem, was eine Freigabe braucht, den
  Link schicken. Mergen und Veröffentlichen nur auf ausdrückliches Wort des
  Betreibers und nach den Regeln in AGENTS.md.
- Nie Geheimnisse im Chat erfragen (GitHub-Secrets oder das Formular für
  Zugangsdaten). Keine Impressum-Daten erfinden. Das Repo ist öffentlich:
  keine persönlichen Daten, keine Angriffsanleitungen.
- Push nur auf den Zweig der Sitzung, **nie Force-Push**, keine Zweige löschen,
  keine Historie umschreiben. Nach einem Squash-Merge:
  `git checkout -B <zweig> origin/main`, committen,
  `git merge -s ours --no-edit origin/<zweig>`, normal pushen. Die App hat die
  Basis `aequitas-app`.
- Squash-Merge immer mit der vollen 40-stelligen SHA.
- Jeder PR hat den Abschnitt **Sicherheit** (5 Fragen aus AGENTS.md). Zu jeder
  neuen Prüfung ein Missbrauchstest. Gegenprobe durch Mutation: die Regel
  zurückdrehen, dann muss der Test rot werden.
- Toten Code nachweisen: Syntaxbaum ohne Kommentare vergleichen
  (`go/parser` mit Modus 0, `go/printer`), staticcheck mit
  `GOTOOLCHAIN=go1.27.4`.
- Lokale Go-Tests: zuerst `df -h /`. Bei vollem Platz `go clean -cache`.
  PostgreSQL 16 für `db-tests`: Anleitung im Archiv, Abschnitt „Unruhe im
  Vier-Knoten-Test“.
- Leserechte auf GitHub gehen über `gh api`. Einstellungen, Umgebungen und
  Secrets lassen sich aus der Sitzung weder lesen noch schreiben.
