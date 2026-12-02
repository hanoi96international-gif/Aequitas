# Übergabe für die nächste Sitzung

**Zuerst lesen.** Diese Liste wird nach jedem Merge und jedem größeren Schritt aktualisiert,
damit eine Sitzung, die am Nutzungslimit abbricht, ohne Rückfragen weitermachen kann.
Stand: 02.12.2026 ~nachmittags (Sitzung „Mach weiter mit der Übergabe“, Zweig
`claude/trusting-johnson-ixavz5` in allen vier Repos). Frühere Sitzungen stehen weiter unten.
Auftrag des Betreibers (27.11.): „Erstmal alles wegen Fördergeld vergessen. Aequitas komplett auf die
Beine bringen, weiter mit Quantengeld, dass es endlich eine Revolution ist.“

## HIER WEITERMACHEN (02.12.2026, abends – Sitzung „Weiter“, Zweig `claude/weiter-2ttz7w`)

**Der Betreiber hat den Stichtag der Mitbestimmung angehalten** und eine vollständige, sehr kritische
Analyse zu Punkt 5 verlangt: „Alles hängt an dir … Code, den niemand ganz versteht, ist selbst ein
Risiko.“ Ergebnis: **`docs/ANALYSE_UEBERBLICK_2026-12-02.md`**. Kernaussagen:
- 1.002 gemergte PRs, 0 Reviews, Median Öffnen → Merge 7–16 min, bis zu 35 Merges am Tag. `main` ist in
  allen vier Repos ungeschützt. Von den letzten 200 PRs wurden 5 mit roter Prüfung und 7 vor dem Ende der
  Prüfungen gemergt (#708).
- Go ohne Tests: 139.186 Zeilen, seit der Audit-Anfrage (03.11.) +27 %. `replayTransactions` hat 1.819
  Zeilen bei Komplexität 250.
- Konsens: Die bekannte Grundursache der Divergenz ist offen (Sperre statt Wurzel, `annahme_tor.go`). Beim
  Nachspielen wird übersprungen, eine abweichende StateRoot ist nur eine Warnung, und der Kommentar bei
  `block.go:8895` widerspricht dem Code. **Vor einem zweiten Erzeuger ist eine externe Prüfung Pflicht.**
- 12 Stichtage liegen vor der Genesis vom 15.11. (vermutlich toter Code). Die „Wache alle 10 Minuten“
  läuft im Mittel 3,4-mal am Tag. Es gibt keinen Notfallplan und keine GitHub-Organisation.
- Empfehlungen in Reihenfolge stehen dort in Abschnitt 6. Die wichtigsten: `main` schützen, Abkühlzeit
  für Kern-PRs, **Feature-Stopp im Kern bis zur externen Prüfung**, Kern verkleinern.

**Angehaltene Arbeit, Stichtag Mitbestimmung (15.12.2026 09:00 UTC):** Der Zwischenstand-Commit `9220d3ab`
liegt nur auf `origin/claude/trusting-johnson-ixavz5`, nicht auf `main`. Diese Sitzung hatte lokal den
Wächter `mitbestimmung-nicht-verpasst.sh`, seinen Missbrauchstest (12 Fälle grün) und `mitbestimmungStatus()`
ergänzt: `aktiv_ab` fehlt im Schlaf, statt `MaxInt64` zu melden. Das ist **nicht gepusht und nicht
geprüft**, aber nach dem Muster von `pruefer-pq-nicht-verpasst.sh` in wenigen Minuten nachzubauen.
**Nicht weiterbauen**, bevor der Betreiber über den empfohlenen Feature-Stopp entschieden hat.

**Nächster Schritt:** Antwort des Betreibers auf die Empfehlungen 1–3 abwarten. Ohne Antwort nichts am Kern
ändern, auch keine Kommentare in `block.go` (Konsens-Datei: eigener PR mit Prüfung).

## HIER WEITERMACHEN (02.12.2026, nachmittags)

**Iris – Entscheidungshilfe für den Betreiber (Gespräch 02.12.):** Er will investieren, aber nur in etwas, das sicher
funktioniert. Empfehlung: **gekaufter, normgerechter Scanner als Referenz** (IriShield USB MK 2120U, ~189 €; laut
Herstellerhandbuch RAW-Ausgabe 8 Bit, 640 × 480, ISO/IEC 19794-6; SDK Windows/**Linux nur x86-64**/Android – also
Laptop oder Handy, **kein Pi/Jetson**; Lebend-Erkennung nicht gefunden). Vor dem Kauf drei Fragen an IriTech
(collaboration@iritech.com): Linux aarch64? RAW ohne Zusatzlizenz? Lebend-Erkennung? Eigenbau parallel als günstiges
Experiment, **nach der Norm, nicht nach dem Produkt** (Patente), und gegen den Scanner messen. Einschätzung ehrlich:
bessere Bilder als der Scanner unwahrscheinlich; Vorsprung des Eigenbaus liegt in Lebend-Erkennung (LEDs einzeln),
zwei Augen, Offenheit, Dezentralität. Jetson: kein Muss; Kandidat später für Prüfstelle/Ortsgruppen-Box.

**Gebaut (Zweig, PR folgt):** `forschung/iris-station`:
- `qualitaet.py`: sperrt neu bei Iris < 200 px; Messgrößen nach ISO/IEC 29794-6 bei jeder Aufnahme (Graustufen-Bit,
  Median-Kontrast Iris–Pupille/Iris–Sklera ohne Glanzpunkte, Rundheit, Randabstand), nutzbare Irisfläche aus
  open-iris – protokolliert in der signierten Aufnahme, **sperren erst nach der Referenzmessung**.
- `einlesen.py` + Befehl `einlesen`: RAW 640 × 480 / PGM P5 streng; `messung.referenz_einlesen`.
- Befehl `vergleichen`: Eigenbau gegen Referenz, geräteübergreifend, feste Kriterien `messung.GLEICHWERTIG`
  (vorher festgelegt; < 5 Augen = kein Urteil), Sollwerte = 5-%-Quantil der Referenz.
- Doku: Bauanleitung „Sollwerte nach Norm“ (und Korrektur: 200 px ist unser Sollwert, kein geprüfter Normwert),
  MESSPROTOKOLL Teil D, README. Tests 146 grün (20 neu), Mutationsprobe 13/13.

### Stand 02.12.2026 ~09:00 UTC

**Offen: keine PRs.** Zuletzt gemergt: Aequitas **#708** (Preprint mit Weg C §4.5, Anschreiben Vorlage 4, diese
Übergabe), davor #705–#707 und App #156–#158. Zweige `claude/trusting-johnson-ixavz5` nach jedem Merge zurückgesetzt.
Läuft auf C1: `7bbb98c` (seit 01.12. 15:11 UTC; spätere Merges ohne Deploy-Pfad). App: v1.35.0.
**CI-Fund 02.12.:** neue hohe Meldung GHSA-37g9-w4hg-h9qr für `ws` ≤ 8.22.2 (über `ethers` 6.17.0, das `ws` fest auf
8.21.0 pinnt) → `npm audit --omit=dev --audit-level=high` war rot, auch für `main`. Behoben in #708: `overrides`
`{"ethers": {"ws": "8.23.0"}}` in `package.json` – dieselbe Version und Prüfsumme wie die vorhandene Kopie über
hardhat, kein neues Paket; `ws` 7 bei WalletConnect unberührt. Wenn `ethers` selbst ein gepatchtes `ws` pinnt, die
Überschreibung wieder entfernen.

**Wartet nur auf den Betreiber (wichtigste zuerst):**
1. Preprint (PDF aus `EPRINT_ENTWURF.md`, ihm am 02.12. geschickt) bei **IACR ePrint** einreichen.
2. **Vorlage 4** (`forschung/quantengeld/ANSCHREIBEN.md`) mit der PDF an Kent/Pitalúa-García/Rarity schicken – Weg zu
   C4/C5 (erster Token über eine echte Leitung) und zum Gutachten.
3. **Präparatorinnen für Weg B** (`docs/PILOT_PRAEPARATORINNEN_GESUCHT.md`, ≥ 21 bzw. 12).
4. **PQ Stufe 1:** echte Registrierung seit 01.12. 15:11 UTC abwarten, kein Deploy dazwischen.
5. Wahl Fahrplan #4 (Pseudonym je Seite) oder #6 (faire Verlosung); Stichtag Mitbestimmung (eigener PR + Prüfung).

**Nächster Code-Schritt ohne Antwort des Betreibers:** Stichtag `mitbestimmungAbUnix` vorbereiten (PR mit
Deploy-Wächter wie bei den anderen Stichtagen, eigene Sicherheitsprüfung) – Merge und Deploy nur nach seinem Ja; der
Deploy setzt den PQ-Zähler zurück, also erst nach PQ Stufe 1 oder mit seiner bewussten Entscheidung.

### Stand 02.12.2026 ~08:45 UTC

**App v1.35.0 veröffentlicht** (02.12. ~08:30 UTC): App #158 (Version 1.35.0/73) gemergt, Build-Lauf 46826034833
auf `aequitas-app` (`bb5b614`), `app-signatur` vom Betreiber freigegeben, Release-Lauf 46841329439:
https://github.com/hanoi96international-gif/Aequitas-App/releases/tag/v1.35.0 (APK-SHA-256 `f57a8b8c…8ad1`). Enthält
Kasse, Mitbestimmen (zeigt bis zum Stichtag „noch nicht freigeschaltet“), Mit Aequitas anmelden, fairer Anteil.
Hinweis: Das automatische Sicherheitsfilter der Sitzung hat einmal einen Merge und einen Wächter für das automatische
Veröffentlichen abgelehnt; Merge/Veröffentlichen nur auf ausdrückliches Wort des Betreibers, nie unbeaufsichtigt.

**Quantengeld (Betreiber 02.12.: „Mach weiter besonders mit Quantengeld“):**
- Ehrlicher Stand: Weg C ist auf der Kette fertig und schläft; was fehlt (Dienst der Validatoren mit Blättern +
  Mehrfach-Beweis für S3, Ausgeber-Werkzeug, Stichtag) hängt am Datenweg Sender → Prüfer und damit am Gerät (C4).
  Weg B läuft, wartet auf Präparatorinnen (≥ 21 bzw. 12).
- **Preprint aktualisiert:** `forschung/quantengeld/EPRINT_ENTWURF.md` neuer **§4.5 Weg C** (Sender/Abschnitte,
  Melden/Ziehen/Ausgeben, Pfand, Mehrfach-Beweis, Gerätevorgabe, ehrlicher Stand), §6/§8/Abstract/Fragen nachgeführt.
  PDF (13 Seiten) dem Betreiber geschickt. **Einreichen bei IACR ePrint: nur der Betreiber** (eigenes Konto). Danach
  Vorlage 4 (`ANSCHREIBEN.md`, an Kent/Pitalúa-García/Rarity, jetzt mit Preprint und Bitte um ersten Token über eine
  echte Leitung) verschicken. Das ist der Weg zu C4/C5 und zum Gutachten, auf das mehrere Punkte warten.

## Stand 01.12.2026 ~11:40 UTC (überholt)

**Gemergt (Betreiber: „Ja mergen“):** App **#157** → `d8af11c` (Anmelden-Seite), Aequitas **#706** → `dfed2e1`
(`sdk/anmelden`). Zweige zurückgesetzt. **Offen: keine Funktions-PRs** (nur ggf. der Übergabe-PR mit diesem Stand).

**Wartet nur auf den Betreiber:**
- ~~Deploy-Lauf 46626221497~~ **erledigt:** vom Betreiber auf GitHub freigegeben, C1 ausgerollt **01.12. 15:11 UTC**
  (`7bbb98c`; lebt, Höhe steigt, keine Rücknahme). Mitbestimmung schläft weiter. **PQ Stufe 1: der Zähler
  `pq_beobachtet` zählt jetzt ab 01.12. 15:11 UTC** – nächste echte Registrierung abwarten, kein Deploy dazwischen.
  Hinweis für den Betreiber: Freigaben (Deploy `produktion`, App-Signatur `app-signatur`) gibt es nur auf GitHub
  (Actions → Lauf → „Review deployments“), nicht in der Aequitas-App.
- **App-Release:** Kasse, Mitbestimmen (zeigt bis zum Stichtag nur „noch nicht freigeschaltet“), Anmelden. Vorher
  Versions-PR 1.34.0/72 → 1.35.0/73 (app.json version, versionCode, iOS-buildNumber gleich). Dann `build-apk.yml`
  (Freigabe `app-signatur` auf GitHub), dann `release-apk.yml`.
- **Was danach:** Fahrplan #4 (Pseudonym je Seite, ZK) oder #6 (faire Verlosung) – gefragt, noch keine Antwort.

**Nächste Code-Schritte (wenn der Betreiber nichts anderes sagt):**
1. Nach dem Deploy: Stichtag `mitbestimmungAbUnix` (eigener PR, ≥ Ausrollen + Puffer, eigene Sicherheitsprüfung,
   Deploy-Wächter wie bei den anderen Stichtagen).
2. Anmelden: Beispielseite für `sdk/anmelden` (zum Ausprobieren mit der App) und später Validator-Bescheinigung statt
   eines Knotens (Entscheidung B, Schritt 2).

## Stand 01.12.2026 ~11:30 UTC (überholt)

**Gemergt (Betreiber: „Mergen und weitermachen“):** App **#156** → `5dde8a3` (Kasse, Mitbestimmen, cross-spawn),
Aequitas **#705** → `7bbb98c` (Mitbestimmung schlafend + Forschung/Doku + Entwurf Anmelden). Beide Zweige danach
zurückgesetzt. **Deploy-Lauf 46626221497** (durch #705, Kettencode) wartet nach der CI auf die Freigabe
`produktion` – nur der Betreiber. Er ändert im Betrieb nichts Sichtbares (Mitbestimmung schläft), rollt aber
`grundpfeiler.md` (Kredit-Entscheidung) aus und **startet C1 neu**: Der Zähler `pq_beobachtet` für PQ Stufe 1
beginnt dann wieder bei 0.

**Fahrplan #3 „Mit Aequitas anmelden“ v1 – gebaut (01.12.), Entscheidungen nach Empfehlung** (A SIWE, B ein Knoten,
C Name aus dem Fahrplan, D v1 jetzt; in `docs/ANMELDEN_MIT_AEQUITAS.md` Abschnitt 8 vermerkt, änderbar):
- App `ee13595`: `lib/anmelden.ts` (Link fail-closed prüfen, EIP-4361-Nachricht, Unterschrift prüfen, POST nur an
  den angezeigten Ursprung ohne Weiterleitung), `app/anmelden.tsx` (Ziel groß, ehrlich „Seite sieht die Adresse“,
  nur Menschen), Scanner im Wallet erkennt `aequitasapp://anmelden?`, 12 Sprachen. 11 Tests, Mutationsprobe 8/8,
  Suite 1765 grün.
- Aequitas: `sdk/anmelden/anmelden.ts` + README (viem, keine neue Abhängigkeit), Tests `test/anmelden_sdk.ts`
  (`npx hardhat test nodejs --no-compile test/anmelden_sdk.ts`, 11 grün; viem/siwe liest die Nachricht),
  Mutationsprobe 5/6 (die sechste ist doppelt abgesichert). Gemeinsamer Prüfvektor (Nachricht + Unterschrift)
  in App und SDK. Kette unberührt, kein Deploy-Pfad.
- Hinweis: `hardhat test` ohne `--no-compile` braucht den Solidity-Compiler-Download (in der Sitzung gesperrt); `tsc`
  im Aequitas-Repo zeigt 256 alte Fehler der Vertragstests ohne erzeugte Typen – nicht von hier.

**Nächste Schritte:**
1. PRs für #3 (App + Aequitas) prüfen lassen und nach Ja mergen.
2. Betreiber: Deploy 46626221497 freigeben oder bewusst warten (PQ-Zähler, s. oben).
3. Danach Stichtag `mitbestimmungAbUnix` (eigener PR mit Prüfung) und App-Release (Kasse, Mitbestimmen, Anmelden).
4. Fahrplan #4 (Pseudonym je Seite, ZK) oder #6 (faire Verlosung) – Betreiber wählt.

## Stand 01.12.2026 ~07:40 UTC (überholt)

**Wo die Arbeit liegt:** Die Sitzung vom 28.–30.11. hat nach dem Merge von #704 auf
`claude/handover-second-validator-8uibye` weitergearbeitet, **ohne PR** (Iris-Brille, MPC-Abgleich, DSFA-Entwurf,
Fahrplan, Kredit-Entwurf, Mitbestimmung Kette; App: Kasse im Wallet). Diese Sitzung hat das per Fast-Forward auf
**`claude/trusting-johnson-ixavz5`** übernommen (Aequitas und App) und dort weitergemacht. Der alte Zweig ist damit
überholt. **Offen: keine PRs** – der Fahrplan sieht je Punkt einen PR vor; PRs nur, wenn der Betreiber es sagt.

**Diese Sitzung (01.12.):**
- **Eigene Sicherheitsprüfung Mitbestimmung (Kette)** – `docs/SICHERHEITSPRUEFUNG_MITBESTIMMUNG_2026-12-01.md`.
  Drei Befunde, alle behoben in `eb1ed83`:
  1. **hoch:** Leiter nahm mit `time.Now()` an, Nachspielende mit der Blockzeit → StateRoot-Abweichung bei jeder
     Frage, und eine Stimme in der letzten Sekunde hätte den ganzen Block ungültig gemacht. Jetzt Bezugszeit in
     `DistributionAt` (vom Leiter gesetzt), alle Zeitentscheidungen mit ihr; Blockzeit prüft nur das Fenster.
  2. mittel: Lesegrenze 1.160 < erreichbar 1.180 Fragen → Knoten hätte beim Start angehalten. Grenze 1.180, beim
     Einfügen erzwungen.
  3. niedrig: Seitenzahl-Überlauf im GET-Endpunkt (Panik) geklemmt; Fragenliste seitenweise ≤ 100.
  Tests: Leiter gegen Nachspieler, Endpunkt, Missbrauch der Bezugszeit, Grenze, Seiten; Mutationsprobe 11/11;
  `go test ./x/humanity/...` und `-race` grün.
- **App-Seite Mitbestimmen** (App `170f5d7`): `app/mitbestimmung.tsx`, Einstieg im Wallet, `lib/mitbestimmung.ts`
  (Nachrichten mit Prüfvektoren aus Go, normText wie Go bis zum Fixpunkt, Unterschrift vor dem Senden geprüft),
  12 Sprachen, Hinweis „Deine Stimme ist öffentlich“ neben jedem Knopf. 16 neue Tests, ganze Suite 1753 grün, tsc
  und Lint sauber. Kommt mit dem nächsten App-Release (zusammen mit der Kasse `2982592`).
- **App-CI war rot ohne eigene Schuld:** neue kritische Meldung GHSA-ghv9-86vm-4v8m für `cross-spawn` ≤ 7.0.6 (nur
  Werkzeuge, nicht in der APK) → `npm audit --omit=dev --audit-level=critical` scheitert. Behoben in App `fd34624`
  (nur Sperrdatei, 7.1.2; Diff vorher gelesen, Prüfsumme = geprüftes Paket). **Bis das gemergt ist, ist auch die CI
  von `aequitas-app` beim nächsten Lauf rot.** Weitere (nicht kritische) Meldungen: image-size (hoch), fflate, glob.
- Notiz: lokal braucht die App `npx -y npm@11 ci` (npm 10 meldet die Sperrdatei als nicht passend; die CI nutzt npm 11).

**PRs offen (01.12. ~08:00 UTC, Betreiber sagte „Weiter“):** App **#156** (Kasse + Mitbestimmen + cross-spawn, CI grün),
Aequitas **#705** (Mitbestimmung + Forschung/Doku + Entwurf #3; Sicherheitsprüfung als PR-Kommentar). Je Repo ein PR,
weil nur dieser Zweig gepusht werden darf. **Merge nur nach ausdrücklichem Ja**, #156 zuerst.
**Fahrplan #3:** Entwurf `docs/ANMELDEN_MIT_AEQUITAS.md` (SIWE empfohlen, keine Kettenänderung; Entscheidungen A–D
beim Betreiber). Kein Code vor dem Ja.

**Nächste Schritte (in dieser Reihenfolge):**
1. (erledigt: PRs #156/#705 angelegt) Ursprünglich: Betreiber fragen, ob PRs für das, was auf dem Zweig liegt? Vorschlag: (a) Aequitas-PR „Iris-Brille, MPC-Prototyp,
   Fahrplan, Kredit-Entwurf“ (nur `forschung/` und `docs/`), (b) Aequitas-PR „Mitbestimmung Stufe 1 (schlafend)“ mit
   der Sicherheitsprüfung als Kommentar, (c) App-PR „Kasse + Mitbestimmen + cross-spawn“ (zuerst, damit die App-CI wieder grün ist). Merge nur nach Ja, Squash mit voller
   Kopf-SHA, Zweig danach zurücksetzen.
2. Nach dem Merge der Kette: Ausrollen (Deploy-Freigabe Betreiber), dann eigener PR für den Stichtag
   `mitbestimmungAbUnix` (≥ Ausrollen + Puffer, mit eigener Prüfung) und App-Release.
3. Fahrplan #3 „Mit Aequitas anmelden“ v1: nach den Entscheidungen A–D aus `docs/ANMELDEN_MIT_AEQUITAS.md` bauen
   (App `lib/anmelden.ts` + Seite, Bibliothek `sdk/anmelden/`, keine Kettenänderung). Am besten nach dem Merge von
   #705, als eigener PR.
4. Iris-Brille: wartet auf Hardware (Abschnitt unten), nichts weiter bauen.

**Noch offen beim Betreiber (unverändert):** Iris-Marke nach Austritt befristet/unbefristet; Registrierungen bis zur
Iris pausieren oder Gesicht weiter; vier Lohnfragen; Kredit Stufe 1 (Mensch als Lieferant? jetzt oder mit dem
Pilot?). **PQ Stufe 1** wartet auf eine echte Registrierung (seit 28.11. 08:39 UTC kein Deploy; aus der Sitzung ist
`/api/status` nicht erreichbar – Proxy 403 –, also ungeprüft).

## Stand 29.11.2026 ~10:00 UTC (überholt, Zweig `claude/handover-second-validator-8uibye`)

**Gemergt: PR #704** (Iris-Station) am 28.11. ~19:40 UTC als `ec9f758` (Squash). CI vorher komplett grün, auch der
Job `open-iris` mit dem echten Segmentierungsmodell (Merkmal (2,16,256,2), 73 % gültig, künstliches Auge).
Sicherheitsprüfung als PR-Kommentar, keine Befunde ≥ 8. Kein Deploy-Pfad berührt (kein Deploy ausgelöst).
**Offen: keine PRs.** Zweig nach dem Merge zurückgesetzt (wie immer).

### ⚠ CI rot auf dem Arbeitszweig (29.11., behoben)

Drei Doku-Commits (`5d082df`, `0c33b06`, `9cb32b0`) waren rot: `docs/GRUNDPFEILER.md` geändert, aber die Kopie, die
der Knoten als Seite ausliefert (`x/humanity/keeper/assets/grundpfeiler.md`), nicht → `TestGrundpfeiler_KopieGleichDemDokument`.
Behoben durch Kopieren. **Lehre: auch vor reinen Doku-Commits `go test ./x/humanity/...` laufen lassen und nach jedem
Push den CI-Lauf prüfen.** Gemergt war nichts davon.

### Aufbau „Alles umsetzen“ (29.11.2026)

Betreiber will alle Ideen umsetzen. Reihenfolge und Grundsätze: **`docs/AUFBAU_FAHRPLAN.md`** (16 Punkte).
- **#1 erledigt (App, Zweig `claude/handover-second-validator-8uibye`, kein PR):** Kasse als Komponente
  `components/Kasse.tsx`, im Wallet unter „Empfangen“ für jede Adresse (Pilotladen auf Menschenkonto). Tests
  `lib/__tests__/kasse_komponente.test.tsx` (7, inkl. Missbrauch); ganze Suite 1737 grün. docs.expo.dev war nicht
  erreichbar; keine neue Expo-API benutzt. Kommt mit dem nächsten App-Release (Freigabe Betreiber).
- **#2 Kette gebaut, schlafend (30.11.):** `x/humanity/keeper/mitbestimmung.go` + `mitbestimmung_test.go` (12 Tests,
  Mutationsprobe 8/8). Arten `frage_stellen`, `frage_unterstuetzen`, `stimme` (EIP-191 vom Menschen), Register in
  chain_config `mitbestimmung` (StateRoot nur nicht leer, Snapshot, Checkpoint, Rückroll, registerSicherung),
  block_tauglich, bekannteTxArt, API `/api/mitbestimmung[/frage|/unterstuetzen|/stimme]`. `kein_entzug_test`:
  alle drei geldNurGutschrift. Ganze Suite + `-race` grün. Stichtag `mitbestimmungAbUnix` = MaxInt64.
  **Offen:** App-Seite (12 Sprachen), eigene Sicherheitsprüfung des Diffs, PR nur auf Wunsch, Stichtag erst nach
  Ausrollen. Danach #3 „Mit Aequitas anmelden“ v1.

### Kredit / „Bank“ auf Aequitas (29.11.2026)

- Betreiber will ein Lending-Protokoll. Empfehlung (angenommen): **kein Aave-artiger Pool** (nur gegen Sicherheit,
  Banklizenz, Vertrags-Grenze 250 AEQ, Versteck vor Haltegebühr), sondern der Stufenplan aus
  `WIRTSCHAFT_REIFEPRUEFUNG.md` 4.3.
- **Grundsatz des Betreibers: kein Minus-Guthaben, kein neues Geld durch Kredit – niemals.** → Stufe 3
  (gegenseitiger Kredit) gestrichen, in GRUNDPFEILER und REIFEPRUEFUNG vermerkt.
- **Entwurf Stufe 1 Zahlungsziel:** `docs/KREDIT_STUFE1_ZAHLUNGSZIEL.md` (Ablauf, Grenzen, Missbrauch, 5 Fragen,
  Recht, Bauplan). Kein Code. Offen beim Betreiber: Mensch als Lieferant? Grenzen ok? Bauen jetzt oder mit dem Pilot
  (Beschluss 02.10.: kein Unternehmens-Code vor dem Pilot)?
- Stufe 2 (Darlehen zwischen Menschen) erst nach Iris und Rechtsprüfung. Nebentätigkeit: Betreiber klärt selbst.

### ⏸ WARTET AUF HARDWARE – Iris-Brille (festgehalten 29.11.2026 auf Wunsch des Betreibers)

**Bis die Teile da sind, nichts weiter bauen.** Entwurf liegt in `forschung/iris-brille/` (Commit `884029f`):
README mit Teileliste, Links, Schaltung, Augensicherheit; `gehaeuse.scad` (OpenSCAD, Parameter oben); `druck/`
mit `koerper.stl`, `deckel.stl` und Vorschaubildern. Nichts gedruckt, nichts anprobiert.

**Entscheidungen des Betreibers (29.11.):**
- Tragbar, so klein wie möglich, soll **gut aussehen** (kein „Fernglas“), **keine Station** nötig – nur USB am Laptop,
  später am Handy.
- Lieber Eigenbau (alle Rechte), aber erst ein Test, ob er taugt. Endgültige A/B-Entscheidung **nach** den Messwerten.
- **Kein Förderantrag** (Prototype Fund o. ä.) – würde als Nebentätigkeit zählen. Nicht wieder vorschlagen.
- Test mit Freunden/Kollegen privat (nicht in Arbeitszeit/Betrieb), nur Freiwillige, Einwilligung
  (`iris-station/EINWILLIGUNG_TESTPERSON.md`), keine Bilder, kein Geld für den Scan.

**Technik (Entwurf 1):** USB-Kamera Arducam **B0332** (OV9281 Global Shutter, ohne IR-Filter, mitgeliefertes
~2,8-mm-Objektiv) je Auge, LED-Steuerung **Waveshare RP2040-Zero** (Pico 51 mm passt nicht zwischen die Kameras),
je Auge 2 × TSHG6400 (GP0–GP3, je 2 × 100 Ω ≈ 65 mA), rote Blickpunkt-LED (GP4, 560 Ω), weiße LED (GP5, 100 Ω),
alle über BC337-40. Gehäuse 150 × 64 × 72 mm, Hornhaut–Objektiv 45 mm → Iris ~260 px (gerechnet, nicht gemessen),
IR 19–45 W/m² je Auge (Grenzwert dauerhaft 100), Trennwand zwischen den Augen.

**Bestellung (Betreiber, Stufe 1 = eine Kamera):** B0332 bei Welectron 56,90 € (~5 Wochen) oder Antratek 59,49 €
(2–3 Wochen); RP2040-Zero Welectron 4,90 €; 5 × TSHG6400 DigiKey 751-1213-ND (Lager prüfen); Kleinteile aus dem
bisherigen DigiKey-Korb; Schrauben M2 × 6 / M3 × 10 Senkkopf, Moosgummi, Klebeband. Ohne Druck ~85 €.
Aus dem DigiKey-Korb **streichen**: Pi 5, Camera Module 3, IR-Filter, TPM, Netzteil, SD-Karte.
Druck: erst PLA-Probedruck (Bekannter), dann PA12 (SLS/MJF) über JLC3DP/Craftcloud – **Angebot fehlt**.

**Wenn die Hardware da ist – in dieser Reihenfolge:**
1. `LINSEN_HOEHE` (Objektivfront über Platine) und Lochbild an der echten B0332 messen → `gehaeuse.scad`, STL neu.
2. Testprogramm für den Laptop schreiben: UVC-Kamera (OpenCV kommt schon mit open-iris, keine neue Abhängigkeit),
   Ablauf wie `station/ablauf.py` (Qualität, Glanz L/R, Pupillenreflex, open-iris), Python 3.11-Umgebung,
   Windows/Mac/Linux. Ergebnis: Tabelle gleiches/fremdes Auge.
3. Firmware RP2040-Zero (MicroPython): LEDs per USB-Seriell schalten, **Notaus nach 10 s im Gerät selbst**,
   alles aus bei Verbindungsabbruch; Missbrauchstests (unbekannter Befehl, Dauer-an, Abbruch).
4. Strom je LED messen (Augensicherheit), dann erst ans Auge.
5. Machbarkeitstest (vorher festgelegt): 5 Personen × beide Augen × 5 Aufnahmen. **Bestanden**, wenn gleiches Auge
   HD < 0,30 in ≥ 9/10 Vergleichen, fremde Augen immer > 0,40, Iris ≥ 200 px und scharf.
6. Bestanden → zweite Kamera, PA12-Druck, später Signatur-Chip (ATECC608) in der Brille + Merkmal in der App
   (Handy-Betrieb). Nicht bestanden → nachbessern oder Weg A (IriShield MK2120U 199 € bei biometricsupply.com).

**Korrekturen früherer Angaben:** Pi 5 (4 GB) kostet jetzt ~134–160 € (nicht 65 €) → frühere V2-Summen
(420–460 €) um ~70–100 € zu niedrig. BK2121U neu ~480 $/499 € (190 $ nur gebraucht). Zertifizierung (z. B. iBeta
PAD) grob 20–50 k$ – erst nötig, wenn ein Kunde sie verlangt.

**Leute zum Scannen bewegen (besprochen 29.11.):** Test: Neugier + Live-Vorführung (Code zerfällt in 3 Zufallsteile).
Betrieb: Nutzen = gleicher Anteil (Grundeinkommen), Vertrauen vor Werbung, Scan nur mit Prüfer vor Ort; kein Geld für
den Scan (Worldcoin-Lehre, Freiwilligkeit Art. 7 DSGVO) – Fachanwalt: ob ein zweiter Weg ohne Iris nötig ist.

**Strategie und MPC-Abgleich – Stand 28.11. abends (Zweig `claude/handover-second-validator-8uibye`, kein PR):**
- Traum des Betreibers: nicht nur Aequitas, sondern **Behörden** (Einreise, Jobcenter, Prüfungen) eine Software-Lösung
  verkaufen, bei der **niemand ein ganzes Merkmal sieht**. Weg **A** (gekaufter zertifizierter Scanner + eigene
  Software, z. B. IriShield MK2120U ~200 € oder BK2121U binokular, MOSIP-zertifiziert) oder **B** (eigene V2-Station
  ~420–460 €, 2× OV9281 Global Shutter) – **noch unentschieden**, entscheidet der Machbarkeitstest der Iris-Brille (oben).
- **Gebaut:** `forschung/iris-station/station/abgleich.py` – 3 Betreiber, replizierte Anteile in Z_2^32, Skalarprodukt
  z = 4·d − v (> 0 ⇔ HD < 0,375), 31 Drehungen, maskiertes Öffnen + Subtraktions-Schaltkreis mit Beaver-Tripel, ODER-Baum,
  nur 1 Bit je Eintrag aufgedeckt. Modell ehrlich: semi-honest, ehrliche Mehrheit, Dealer. 17 Tests (gleich Klartext auch
  an der Schwelle, Gleichverteilung, Absprache zweier Betreiber dokumentiert), Mutationsprobe 4/4 erkannt.
  Messung `bench_abgleich.py` (4 Kerne): 1 000 Einträge 1,3 s je Betreiber, 5 000 → 9,1 s; Netz 2,2 KB/Eintrag, 38 Runden;
  256 KiB/Eintrag. Doku und nächste Schritte (16 Bit, GPU, Netz, ohne Dealer, malicious, ABIS-Schnittstelle):
  `forschung/iris-station/ABGLEICH.md`. Außerdem `DSFA_ENTWURF.md` (Entwurf, prüfen lassen).
- Rechtlich offen: Widerruf (Art. 7 Abs. 3/17) gegen dauerhafte Einmaligkeit → Fachanwalt.

**Iris-Eigenbau – Stand 29.11.:** Einkauf geklärt, Bauanleitung auf **2 Kameras** umgestellt (je Auge eine Camera
Module 3 Wide NoIR, CAM/DISP 0 = links, 1 = rechts), **3 IR-LEDs Vishay TSHG6400** (TSHG6200 ausverkauft; links außen,
Mitte für beide Augen, rechts außen; je 2 × 100 Ω parallel ≈ 65 mA; Augensicherheit ≤ ca. 19 W/m², ≥ 5-fache
Reserve), IR-Filter 720 nm **34 mm** (weiße LEDs außerhalb, rote Blickpunkt-LED vor dem Filterrand, ca. 13° neben der
Achse – beobachten), Pins: IR 17/27/22, weiß GPIO5 (Pin 29), rot 23; TPM erst später. Einkauf gemischt: DigiKey
(Elektronik über Teilenummern), Amazon nur Prime (SD, Jumper, Steckbrett, VR-Brille DESTEK V5, Multimeter), eBay
(Filter). Amazon-Verfügbarkeit ist aus der Cloud-Sitzung nicht prüfbar (Bot-Abruf vom Rechte-System gesperrt; eigene
Umgebung „Aequitas mit Amazon-Prüfung“ existiert, kann gelöscht werden). **Offen:** Software auf zwei Kameras und drei
Glanz-Bilder erweitern (heute: eine Kamera, linkes Auge, LEDs links/Mitte).

**Iris-Eigenbau – früherer Stand:**
- Betreiber lehnt E1/E2/E4 ab, Richtung **E3 Iris** mit Eigenbau-Station (`docs/ENTSCHEIDUNG_EINMALIGKEIT.md`).
- Hardware: Pi 5 (vielerorts ausverkauft → Geizhals „lagernd“, Notlösung Pi 4), Camera Module 3 **NoIR Wide**, 2× Vishay
  TSHG6200 mit je 2×220 Ω parallel (~30 mA, ~17 W/m², ~6-fache Reserve IEC 62471), **BC337-40** (nicht BS170),
  LetsTrust TPM, Gehäuse = umgebaute Handy-VR-Brille (7–9 cm). Anleitung `forschung/iris-station/BAUANLEITUNG.md`.
  Der Betreiber bestellt gerade; **nichts lief bisher auf echter Hardware.**
- Software `forschung/iris-station/` (README): Qualität, Glanz-Test L/R, Pupillenreflex, open-iris, Anteile additiv
  mod 2^16 je Betreiber (X25519+ChaCha20-Poly1305, an Nonce/Betreiber/Index gebunden), TPM-Signatur, LED-Notaus.
  109 Tests ohne Hardware (inkl. Missbrauch), eigener Workflow `iris-station.yml` (bewusst nicht in ci.yml = Deploy-Pforte).
- open-iris 1.11.2 pinnt Pakete nur bis **Python 3.11** → Station im System-Python, open-iris als Hilfsprozess
  `merkmal_dienst.py` in `~/iris-venv` (Pipe). `einrichten.sh` (Bookworm: System-3.11; Trixie: uv) – shellcheck-sauber,
  auf dem Pi noch nicht gelaufen. aarch64-Pakete für 3.11 vorhanden (nachgeprüft).
- **CI-Fund:** onnxruntime 1.16.3 **x86_64** hat GNU_STACK=RWE → neue glibc lädt es nicht. `execstack_entfernen.py`
  löscht das Flag (sicherer als GLIBC_TUNABLES). Die **aarch64**-Datei für den Pi ist schon RW (nachgeprüft).
- `pruefe_open_iris.py`: Mantel gegen echtes open-iris (Segmentierung als Attrappe, Hugging Face ist in der Cloud-
  Sitzung gesperrt): Form (2,16,256,2), gleiches Auge 0,017, anderes 0,481. `--modell` (echtes Modell) läuft nur in der CI.
- Messung: `MESSPROTOKOLL.md` (20 Personen × 2 Augen × 5 Aufnahmen × 2 Tage; Fälschungen B1–B7), Einwilligung
  `EINWILLIGUNG_TESTPERSON.md` (**Vorlage, rechtlich prüfen lassen**).
- Ehrlich offen: Kontaktlinsen-Erkennung fehlt; Schwellen vorläufig (nur verschärfen); Nonce-Einmaligkeit und MPC auf
  der Gegenseite nicht gebaut; Anteile n-aus-n; Root auf dem Pi kann Bilder einschleusen.

**Nächste Schritte:** (1) Wenn Teile da sind: Bauanleitung Schritt 2–8 mit dem Betreiber, `einrichten.sh`
auf dem Pi, Kalibrierung, erste eigene Aufnahme. (2) Messprotokoll. (3) Danach Schwellen aus Messwerten (PR).

**Noch offen beim Betreiber:** Iris-Marke nach Austritt befristet oder unbefristet? Registrierungen bis zur Iris pausieren
oder Gesichtsprüfung weiterlaufen lassen? Die vier Lohnfragen (Service-Topf %, Präparatorinnen-Lohn, Koordinator/
Verifier je Registrierung, Gründerliste). **PQ Stufe 1** wartet weiter auf eine echte Registrierung seit 28.11. 08:39 UTC.

## Früherer Stand (28.11.2026 ~10:15 UTC)

**Grundsatz des Betreibers (28.11., „das darfst du nie vergessen“):** Aequitas ist **Geld von einem Menschen für
Menschen**. Einmaligkeit („ein Mensch, eine Registrierung, die er lebenslang behält“) muss **dezentral** und
**ohne Staat** gelöst werden. Ausweis-/Pass-/EU-Wallet-Prüfung als Anker lehnt er ab („sonst könnte ich gleich einen
Ausweis-Check machen“).

**Offen:** keine PRs (außer dem Übergabe-PR dieses Stands). App **v1.34.0 veröffentlicht** (Release-Lauf 46123368693).

**Heute zusätzlich gemergt:** App #155 (Wallet: „X % deines fairen Anteils“ + Netto im Monat; Play-Store-Texte ehrlich
„ein Knoten im Testbetrieb“, Test `storeTexte.test.ts`; noch in keinem Release), Aequitas #700 (Übergabe), #701
(Selbsttest `deploy/knoten/pruefen.sh`). Deploy #698 (Zähler der Präparatorinnen) live seit 08:39 UTC.

**Laufende Grundsatzfrage – Einmaligkeit ohne Gesicht/Staat (Analyse, noch keine Entscheidung, KEIN Code):**
- Bericht mit Quellen: `forschung/einmaligkeit/BERICHT_2026-11-28.md`, Rohnotizen `forschung/einmaligkeit/notizen/`
  (viele Primärquellen waren in der Sitzung gesperrt: arxiv, ePrint, EDPB, BayLDA, world.org – im Bericht „(Auszug)“).
- Kern: drei Teilprobleme. (1) **Gleichzeitig zwei Registrierungen** → synchrone Treffen in drand-gelosten
  Kleingruppen (Physik; drand-Los gibt es schon aus Weg B). (2) **Neuanfang nach Austritt** → nur ein Gedächtnis
  hilft: gespeicherte Biometrie (rechtlich heikel: Art. 9, BayLDA-Worldcoin, keine Ausnahme „Betrugsabwehr“) oder
  Menschen (Bürgen mit Pfand, Anfechtung, Ortsgruppen ~100–300). Eine **Staffel des Startbetrags verhindert den
  Neuanfang NICHT** (Betreiber hat das zurecht beanstandet: jede Staffel mit Ende wird durch Neuanfang zurückgesetzt).
  (3) **Gekaufte/gemietete Konten** (Idena ~40 %, World-IDs für ~30 $) → jährlich selbst erscheinen, Rückholbarkeit.
- Anonymität gelöst: Semaphore v4 (MIT, Audit 03/2024, Jahresgruppen + Tages-Nullifier).
- Heutige Gesichtsprüfung am Handy = schwächster Anker (Injektion/Deepfake, BioBind: 1,8 % Umgehung). Iris ist der
  stärkste Körper-Anker, braucht aber NIR-Gerät (z. B. IriShield ~180–190 $), Rechtsträger und MPC.
- **Neu und nirgends gebaut:** Duplikat-Anfechtung durch **gleichzeitiges Erscheinen** beider verdächtiger Konten.
- Betreiber war zuletzt unzufrieden mit dem Hin und Her (Gesicht → ohne Biometrie → Iris). **Fester Bezugspunkt jetzt:
  `docs/ENTSCHEIDUNG_EINMALIGKEIT.md`** (Grundsatz / gelöst / offen / Entscheidungen E1–E4 / Plan) und die Simulation
  `forschung/einmaligkeit/simulation.py` (Selbsttest in der CI). Nächster Schritt: Betreiber entscheidet E1–E4; erst
  nach E1 Code (schlafend, mit Missbrauchstests). Nicht wieder von vorn anfangen.

**Lohn für Aufgaben (offen, Entscheidung des Betreibers nötig):** Analyse im Gespräch: Knoten/Verifier/Coordinator
bekommen heute praktisch nichts (Validator-Topf nur aus 40 % der Swap-Gebühr). Vorschlag: Dienste-Topf aus ~10 % der
Umlaufabgabe (je Mensch, gedeckelt, nur nachweisbare Leistung), Präparatorinnen bezahlt der Ausgeber (1 AEQ je Ausgabe),
Bürgen/Abstimmen bewusst unbezahlt. Betreiber hat vier Fragen noch nicht beantwortet. Ein angefangener, **nicht
geprüfter** Code-Entwurf (Lohn je Gelosten, schlafend) liegt als `docs/entwuerfe/LOHN_PRAEPARATORINNEN.patch` –
nur nach Entscheidung und mit Tests/Sicherheitsprüfung verwenden.

**DSGVO-Befunde (für die Anwältin):** Marke nach Widerruf ohne tragfähige Grundlage; Verifier als Art.-26-Mitverantwort-
liche haften gesamtschuldnerisch (besser Art. 28 + Freistellung über einen Rechtsträger); `deploy/knoten/einrichten.sh`
macht jeden Knotenbetreiber zum Verifier (Trennung Validator/Verifier wäre nötig); Vergleichsdienste bekommen heute das
Bild; Festplattenverschlüsselung fehlt (`03_TOM.md`).

**PQ Stufe 1 wartet:** `bescheinigung.pq_ab_unix` erst setzen, wenn der Knoten seit dem letzten Start (28.11. 08:39 UTC)
eine echte Registrierung mit gültigen PQ-Unterschriften sah (`/api/status` → `pq_beobachtet.ok ≥ 1`, `falsch = 0`);
kein Deploy dazwischen.

## Auf einen Blick (28.11.2026 ~00:20 UTC)

**Offen:** keine PRs in Aequitas, Aequitas-App, aequitas-biometric-beta, aequitas-proof-server.

**Heute gemergt (Reihenfolge):**
| Repo | PR | Inhalt |
|---|---|---|
| biometric-beta | #129–#133 | Dependabot (google-auth, fastapi, redis, python-multipart, cbor2), alle grün |
| Aequitas | #692 | C2b-2b-3a Pfand gegen Abbruch nach der Meldung; `s3_versuch.py` (≤ 2⁻³⁹·⁶ je Versuch); `docs/ZWEITER_KNOTEN_GESUCHT.md` |
| Aequitas | #693 | C2b-2b-3b Ausgabe über die gezogene Teilmenge (Blatt teil[i] im Baum über alle Pulse, `k_min`) |
| Aequitas | #694 | Gerätevorgabe `s3_geraet.py` (Eigenbau μ ≤ 0,05 + Si-SPAD reicht, auch 4 von 7) |
| Aequitas | #695 | C2b-2b-4 mehrere Sender (Meldung/Teilmenge je Abschnitt, schließt „schiefe Meldung“); Prüfvektor der App; Mehrfach-Beweis `quanten_s3_beweis.go` |
| App | #151 | Inhaberin über eine Leitung: melden und ziehen (`lib/quantenS3Inhaberin.ts`) |
| App | #152 | Mehrfach-Beweis (`lib/quantenS3Beweis.ts`) |
| Aequitas | #696 | Probelauf Weg C; ehrliche Website (12 Sprachen); `docs/PILOT_PRAEPARATORINNEN_GESUCHT.md` |
| App | #153 | ehrlicher Leitsatz (12 Sprachen) |
| Aequitas | #698 | Probelauf Weg B bis zum Einlösen; Live-Zähler der Präparatorinnen auf der Website |
| App | #154 | 1.34.0: IBM-Zugang vor dem Speichern prüfen, Anleitung zum IBM-Konto (12 Sprachen) |

**Weg C (Quantengeld durch Physik) – Stand:** Kette fertig und schlafend (`quantenS3AbUnix` = MaxInt64): Leitungen
(C2a), Vormerken/Melden/Ziehen/Frist, Pfand, Ausgabe über die Teilmenge, mehrere Sender. App: Inhaberin
melden/ziehen (noch in keinem Bildschirm). Mehrfach-Beweis in Spezifikation/Knoten/App gleich. Probelauf mit
Nachbau grün. **Ehrlich:** „durch Physik unkopierbar“ braucht Quanten-Hardware bei der Inhaberin (Sender +
Einzelphotonen-Empfänger). Ohne Labor bleibt es „niemand kann allein fälschen“ (Schwelle, Weg B). Kosten
(recherchiert 27.11.): Partner ~0 € Hardware; Eigenbau grob 25–60 T€ (SPAD 4,5–15 T$ je Stück); QKD-Paar 100–220 T$.

**Nächste Code-Schritte (nur mit Gerät sinnvoll, C4):** Dienst der Validatoren liefert für einen S3-Token die n
Blätter + Mehrfach-Beweis; Annahmestelle in der App prüft damit (`pruefsumme(K, teil[j], w)`); Ausgeber-Werkzeug
(Wurzel aus den Blättern der Sender); Offenlegen in kleineren Teilen; dann Stichtag mit Deploy-Wächter.
Plan: `forschung/quantengeld/WEG_C.md` (C2b-2b-3c Teil 2).

**Nur der Betreiber (wichtigste zuerst):**
1. **Zweiter Knotenbetreiber** (`docs/ZWEITER_KNOTEN_GESUCHT.md`): Reihenfolge – sein Dienst läuft, dann aufnehmen,
   dann Test-Registrierung (ab dem zweiten Prüfer kann der Betreiber allein niemanden registrieren).
2. **Präparatorinnen für den Pilot Weg B** (`docs/PILOT_PRAEPARATORINNEN_GESUCHT.md`): ≥ 21 (bzw. 12) Menschen mit
   eigenem IBM-Konto.
3. **Impressum/Datenschutz** (`rechtstexte-setzen.yml`), **DSGVO-Entscheidung**, Deepfake-Aufnahmen
   (`docs/BETA_BEREITSCHAFT.md` Abschnitt 3).
4. **Weg C:** Labor/Partner mit Photonen-Sender und -Empfänger (Vorlagen `forschung/quantengeld/ANSCHREIBEN.md`).
5. Förderung ruht (Betreiber 27.11.).

**Arbeitsweise (unverändert):** Sicherheitsabschnitt (5 Fragen) in jedem PR; bei Konsens eigene Sicherheitsprüfung
als PR-Kommentar; Missbrauchstests und Mutationen; `go test -race` grün; Übergabe nach jedem Merge; Merge per Squash
mit voller Kopf-SHA, danach Zweig auf `main` zurücksetzen (`git checkout -B <zweig> origin/main`,
`git merge -s ours --no-edit origin/<zweig>`, push).

**Stand 28.11. ~09:30 UTC — HIER WEITERMACHEN** (Betreiber: „Alles was aufgezählt ist der Reihe nach“:
1 Grundeinkommen sichtbar, 2 PQ Stufe 1, 3 Play Store, 4 Einstieg zweiter Knoten):
- **Deploy #698 live** (28.11. 08:39 UTC, Freigabe `produktion`): Zähler der Präparatorinnen auf der Website.
- **1 + 3: App-PR #155** (offen): Wallet zeigt „X % deines fairen Anteils“ und „Netto im Monat ungefähr ±Y AEQ
  (Grundeinkommen 30 Tage − Umlaufabgabe)“ (`lib/fairerAnteil.ts`); Play-Store-Texte ehrlich („auf Dezentralität
  angelegt“, ein Knoten im Testbetrieb) in 12 Sprachen mit Test `storeTexte.test.ts`. Keine Version gezählt
  (kommt mit dem nächsten Release). Play Store sonst: nur Betreiber (Konto, 12 Tester 14 Tage, Bildschirmfotos).
- **2: PQ Stufe 1 wartet** (kein Code nötig): `bescheinigung.pq_ab_unix` in `genesis.json` setzen darf erst, wenn
  der laufende Knoten **seit seinem letzten Start** eine echte Registrierung mit gültigen PQ-Unterschriften
  gesehen hat (`/api/status` → `bescheinigung_konsens.pq_beobachtet.ok ≥ 1`, `falsch = 0`; Wächter
  `.github/neustart/bio-pq-bereit.sh` im Deploy). Der Knoten startete zuletzt 28.11. 08:39 UTC neu (Zähler 0).
  Also: nächste echte Registrierung abwarten, **ohne Deploy dazwischen**, dann Stichtag ≥ jetzt + 30 min
  setzen (PR, eigene Sicherheitsprüfung). Nicht vorher mergen: der Wächter hielte sonst jeden Deploy an.
- **4: dieser PR**: Selbsttest `deploy/knoten/pruefen.sh` (lesend; auf dem Server oder `pruefen.sh IP` von
  außen; 0 bereit / 2 noch nicht fertig / 1 Fehler), Test `scripts/test_knoten_pruefen.sh` in der CI,
  Anleitung und Checkliste nennen ihn.

**Stand 28.11. ~00:20 UTC** (Betreiber: „Revolution ohne Labor“ → „Ja alles umsetzen“):
- **Gemergt:** Aequitas #698 (3fddf97), App #154 (071966f, 1.34.0). Keine PRs offen.
- **Veröffentlicht 28.11. 07:55 UTC:** App **v1.34.0** (Build-Lauf 46086512493, signiert mit dem Release-Schlüssel,
  APK-SHA-256 `f92cfd14…f048c`): https://github.com/hanoi96international-gif/Aequitas-App/releases/tag/v1.34.0
- **Aequitas #698:** Probelauf Weg B bis zum Einlösen (`quanten_s_wegb_probelauf_test.go`: 20
  Präparatorinnen, Los v=5, t=3; Doppelvorlage ohne Bund abgewiesen; Absprache t−1 abgewiesen; Gegenprobe t
  besteht); Live-Zähler der Präparatorinnen auf der Website (`qb-zaehler`, 12 Sprachen, Test
  `TestLanding_ZaehlerPraeparatorinnen`); Einladung nennt die Zugangsprüfung.
- **App #154** (1.34.0, gemergt): IBM-Zugang wird vor dem Speichern bei IBM geprüft (Anmeldung + Geräteliste, keine
  Rechenzeit), Fehler mit Grund, Anleitung zum IBM-Konto (12 Sprachen). Nach dem Merge: `build-apk.yml`
  (Betreiber gibt `app-signatur` frei), dann `release-apk.yml`.

**Stand 27.11. ~21:45 UTC** (erledigt) (Betreiber: „Alles umsetzen“, erledigt):
- **Gemergt:** Aequitas **#696** (a07c03f6: Probelauf Weg C `quanten_s3_probelauf_test.go`, ehrliche Website
  `qg-h2`/`logo-sub` in 12 Sprachen mit Test, Einladung `docs/PILOT_PRAEPARATORINNEN_GESUCHT.md`), App **#153**
  (5026ec48: `marke.leitsatz` ohne „fälschungssicher“, Test `ehrlicheTexte.test.ts`). Keine PRs offen.
- Weg C: weiter Code nur mit Gerät sinnvoll (Dienst der Validatoren mit Blättern + Mehrfach-Beweis, Ausgeber-Werkzeug;
  hängt an C4). Pilot Weg B: Einladung liegt bereit, braucht ≥ 21 (bzw. 12) Menschen mit eigenem IBM-Konto.
- Nur Betreiber: Impressum/Datenschutz, DSGVO, zweiter Server mit eigenem Betreiber, Präparatorinnen werben.

**Stand 27.11. ~18:00 UTC (überholt)** (Zweig `claude/handover-second-validator-8uibye`, alle Repos):
- **Gemergt:** Aequitas **#695** (3a3674ac, C2b-2b-4 mehrere Sender + Prüfvektor der App + Mehrfach-Beweis
  `quanten_s3_beweis.go`), App **#151** (b7e5bb4f, Inhaberin melden/ziehen, `lib/quantenS3Inhaberin.ts`), App **#152**
  (09ac2729, Mehrfach-Beweis `lib/quantenS3Beweis.ts`). Keine PRs offen.
- Weg C Stand: Kette fertig (schlafend), Gerätevorgabe (`s3_geraet.py`), App kann als Inhaberin melden/ziehen (noch in
  keinem Bildschirm), Mehrfach-Beweis in Spezifikation/Knoten/App gleich.
- **Nächster Code-Schritt (C2b-2b-3c Teil 2b):** Dienst der Validatoren liefert für einen Token über eine Leitung die
  n Blätter + Mehrfach-Beweis (statt aller N Blätter); Annahmestelle in der App prüft damit und rechnet
  `pruefsumme(K, teil[j], w)`. Hängt am Ausgeber-Werkzeug für S3 (Wurzel aus den Blättern der Sender), und das an der
  Frage, wie ein Sender seine Werte an die Validatoren gibt (C4, mit dem Gerät zu klären).
- Beta (nur Betreiber): Impressum/Datenschutz, DSGVO, zweiter Server mit eigenem Betreiber, Deepfake-Aufnahmen.

**Stand 27.11. ~17:45 UTC (überholt)** (Zweig `claude/handover-second-validator-8uibye`):
- Gemergt: **#694** (db14f90f, Gerätevorgabe `s3_geraet.py`).
- **Offen: PR #695 (C2b-2b-4, mehrere Sender, Konsens, schlafend).** Entscheidung des Betreibers: „Beides“ (Kette für
  mehrere Sender, erster Versuch mit einem Sender erlaubt, gekennzeichnet). Sicherheitsprüfung als PR-Kommentar steht.
  Nach grüner CI mergen (Squash, volle Kopf-SHA), Zweig zurücksetzen, Abo beenden.
- Inhalt #695: Vormerkung nennt v (praep_zahl), Sender x = Abschnitt [(x−1)N/v, xN/v); Meldung je Abschnitt ≥ γ_det,
  Teilmenge je Abschnitt gleich viele (schließt „schiefe Meldung“ der Inhaberin im Bund mit einem Sender); Ausgabe mit
  genau v Validatoren; v = 1 byte-gleich (Vektoren unverändert, App unberührt); Vektor `--vektor-s3-sender`. 17 Mutationen rot.
- **Danach (C2b-2b-3c):** Werkzeuge/App für Weg C (Ausgeber: Vormerken mit v Sendern, Abschnitte wie Weg A; Inhaberin:
  Meldung aus Empfänger-Datei; Annahmestelle prüft pulse/k_min/sender; Offenlegen in kleineren Teilen), dann Stichtag.

**Stand 27.11. ~17:15 UTC (überholt)** (Zweig `claude/handover-second-validator-8uibye`):
- **Betreiber 27.11.: „Erstmal alles wegen Fördergeld vergessen. Aequitas komplett auf die Beine bringen, weiter mit
  Quantengeld, dass es endlich eine Revolution ist.“** Förderung ruht.
- **Offen: PR #694 Gerätevorgabe** (`s3_geraet.py`, nur Rechnung/Doku, kein Konsens). Ergebnis: Eigenbau mit μ ≤ 0,05 und
  Si-SPAD reicht rechnerisch, auch mit Schwelle 4 von 7 (≤ 1,1 M Pulse ≈ 1 s bei 1 MHz). Nach grüner CI mergen.
- **Designfrage für C4 (an den Betreiber gestellt):** Wer den Sender bedient, kennt die Werte. Ein Sender = t 1 von 1
  (gegen die Inhaberin Physik, gegen den Senderbetreiber Vertrauen). Für t von v braucht es v Sender (je ein Abschnitt,
  wie Weg B). Die S3-Ausgabe im Knoten geht heute über Weg A (Validatoren mit Anteilen); für v Sender passt eher das
  Abschnitt-Modell von Weg B → vor weiteren Werkzeugen entscheiden.
- Beta-Punkte (nur Betreiber, `BETA_BEREITSCHAFT.md` Abschnitt 3): Impressum/Datenschutz (`rechtstexte-setzen.yml`),
  DSGVO, zweiter Server mit eigenem Betreiber, Deepfake-Aufnahmen, Umgebung `produktion`, Sicherung außer Haus.

**Stand 27.11. ~16:45 UTC (überholt)** (Zweig `claude/handover-second-validator-8uibye`):
- **Gemergt: #693 (c2d577ed, C2b-2b-3b, Ausgabe über die gezogene Teilmenge, Konsens, schlafend).** Keine PRs offen.
  Kettenteil von Weg C damit fertig.
- **Gespräch mit dem Betreiber 27.11. (Richtung):** „Durch Physik unkopierbar“ geht nur mit Quanten-Hardware bei der
  Inhaberin (Sender, Einzelphotonen-Empfänger). Kosten recherchiert: Partner-Labor ~0 € Hardware; eigener Minimal-Aufbau
  grob 25–60 T€ (SPAD-Detektoren bei DigiKey 4,5–15 T$ je Stück, 2–4 nötig; Time Tagger und Optik nur geschätzt);
  kommerzielles QKD-Paar 100–220 T$ und gibt meist keine Rohdaten je Puls. Ohne Labor ehrlich: „niemand kann allein
  fälschen“ (Schwelle, Weg B), nicht „durch Physik“. Förderung: Prototype Fund/Software Sprint (Frist 30.11.2026, bis
  47,5 T€ Einzelperson, nur abtrennbarer Open-Source-Baustein), Unitary-Microgrant (~4 T$, passt), NLnet NGI0 Commons
  geschlossen. Offen beim Betreiber: Wohnsitz DE + selbstständig? → dann Antrag Prototype Fund entwerfen.
- Inhalt: Ausgabe eines vorgemerkten K nur nach dem Ziehen, vor der Frist, mit Ausgeber/Inhaberin/Wurzel/Deckung der
  Vormerkung, n = Teilmenge; k = `quantenSKLeitung` (festgehaltene θ/frei), k = 0 oder 2k > n abgewiesen. Token-Felder
  `pulse`, `n_puls`, `k_min` (fehlen bei bisherigen Token → StateRoot gleich). Einlösen/Nachweis: Blatt teil[i] im Baum
  über **alle** Pulse (Pfade bis 26, bisherige 14). Stichprobe beim Anmelden ≥ k_min. Deckung Pfandtopf → W-Topf, Pfand
  zurück. 27 Mutationen rot. Spezifikation: `ausgeben_s3` ohne erklärtes k; Selbsttest mit echter Prägung bis Einlösen.
- **Danach C2b-2b-3c** (`WEG_C.md`): Werkzeuge/App (kleinere Offenlegungs-Teile wegen langer Pfade, Annahmestelle prüft
  `pulse`/`k_min`), dann Stichtag mit Deploy-Wächter. Braucht eine eingetragene Leitung und C4 (Betreiber).

**Stand 27.11. ~16:00 UTC (überholt)** (Sitzung „Weiter mit Übergabe / zweiter Validator“, Zweig
`claude/handover-second-validator-8uibye` in allen vier Repos):
- **#691 war schon gemergt** (9ced925); Erinnerung und Abo waren weg. biometric-beta: Dependabot #129–#133 gemergt
  (alle grün, nur Versionen mit Hash-Pins).
- **Gemergt: Aequitas #692 (f7e24c37, C2b-2b-3a, Pfand gegen Abbruch nach der Meldung, Konsens, schlafend).** Keine PRs
  offen. CI-Hinweis: `TestWALAusgang_SpeicherungWartetAufHaltbarkeit_RealDB` kippte einmal auf Zeit (463 ms > 2×150 ms),
  im Parallel-Lauf und im einen Neulauf grün -- Zeitgrenze im Test ist knapp für langsame Runner; beobachten.
- Inhalt #692: Vormerken legt Deckung **und** Pfand (`quantenS3PfandFuer` = max(1 AEQ, ⌈10 % D⌉)) in den Pfandtopf;
  Frist ohne Meldung: beides zurück; nach Meldung: Deckung zurück, Pfand ans Grundeinkommen (Felder `pfand`/`pfand_an`
  = Rückzahlung, `wert` = verfallenes Pfand, `wert_an` leer = Grundeinkommen). `s3_versuch.py`: je Versuch ≤ 2⁻³⁹·⁶
  (CI-Kurzlauf). 13 Mutationen rot.
- **Neu: `docs/ZWEITER_KNOTEN_GESUCHT.md`** — Einladung zum Weitergeben (DE + kurz EN) und Checkliste des Betreibers
  für die Aufnahme des zweiten Prüfers/Validators (Reihenfolge: erst sein Dienst läuft, dann aufnehmen, dann
  Test-Registrierung mit zwei Bescheinigungen). Betreiber sucht gerade einen zweiten Menschen.
- **Danach C2b-2b-3b** (Plan in `WEG_C.md`): Ausgabe über die Teilmenge; Blatt teil[i] in der Wurzel über alle N
  Pulse (betrifft Prüfpfade beim Einlösen!), Prüfgröße beim Anmelden ≥ `quantenSKLeitung`, 2k ≤ n bei der Ausgabe,
  Deckung aus dem Pfandtopf in den W-Topf, Pfand zurück. Dann Stichtag mit Deploy-Wächter.
- Nur Betreiber: zweiter Prüfer/Validator, C4 (Partner und Gerät), Deploy-Freigaben nach #690/#691/#692 (eilt nicht).

**Stand 27.11. ~14:45 UTC (überholt)** (Sitzung „Quantengeld Revolution“, Zweig
`claude/quantengeld-revolution-eskpsn`, Arbeitsbaum sauber, alles gepusht):
- **Offen: Aequitas PR #691 (C2b-2b-2).** Code-Stand 1da3736a: CI (Run 46016328503) **ganz grün**. Danach nur noch
  Übergabe-Commits (nur Doku); vor dem Merge die CI auf dem aktuellen Kopf abwarten und dessen volle SHA nehmen. Sicherheitsprüfung als PR-Kommentar steht (kein Befund,
  der aufhält). **Nächster Handgriff: mergen** (Squash, volle Kopf-SHA aus dem PR holen), dann Zweig zurücksetzen
  (`git checkout -B claude/quantengeld-revolution-eskpsn origin/main`, `git merge -s ours --no-edit
  origin/claude/quantengeld-revolution-eskpsn`, push), Abo #691 beenden, Erinnerung `trig_01Uq6y9uDuP2A9NKncqXcVVW`
  (15:20 UTC) löschen, diese Übergabe nachziehen.
- Inhalt #691: `quanten_s3_vormerkung.go`, vier Arten `quanten_w_s3_vormerken`, `…_melden`, `…_ziehen`, `…_frist`,
  schlafend hinter `quantenS3AbUnix` (MaxInt64) **und** `quantenLeitungAktiv`. Vormerken nur durch einen Menschen,
  Deckung in den Pfandtopf, θ/frei/γ der Leitung in der Vormerkung festgehalten, Nullifier des Ausgebers dabei; je
  Ausgeber eine, höchstens 16. Melden genau einmal, ≤ 128 KiB Hex, nur SHA-256 im Register. Ziehen: Meldung noch
  einmal + feste drand-Runde (erste ab Meldung + 600 s; Meldezeit höchstens 120 s zurückdatiert). Frist nach 1 h,
  zahlt an die Wallet des Nullifiers (Umzug, wie P3). Vorgemerktes K: kein Prägen, keine S-Ausgabe, keine Bestellung.
  Spezifikation `s_kette.KetteS3` angepasst; 28 Mutationen im Knoten rot.
- Gemergt heute zuvor: #689 (fff022c8, Spezifikation `KetteS3`), **#690 (7a976256, γ_det im Register der Leitungen)**.
- **Betreiber:** Deploy nach #690 (und nach #691) in `produktion` freigeben -- eilt nicht, alles schläft. Vor jedem
  Stichtag der Leitungen bzw. von S3 müssen alle Knoten diesen Stand haben (strenges Laden des Registers).
- **Danach C2b-2b-3** (Plan in `forschung/quantengeld/WEG_C.md`): Ausgabe über die gezogene Teilmenge (n = Pulse der
  Teilmenge, Prüfgröße je Annahmestelle ≥ `quantenSKLeitung` mit den festgehaltenen θ/frei, Wurzel und Deckung der
  Vormerkung, Deckung genau einmal in den W-Topf). **Befund, Bedingung vor dem Stichtag:** Abbruch nach dem Ziehen
  kostet heute nichts (Deckung kommt zurück); Ausgeber und Inhaberin im Bund könnten neu vormerken, bis eine
  Teilmenge viele freie Pulse trägt (wie B2c). Lösung: Pfand, das beim Abbruch nach dem Ziehen verfällt (wie
  `quantenSBestellPfandFuer`), oder Prüfgröße, die mit den Versuchen rechnet. Erst dann Stichtag mit Deploy-Wächter
  (`.github/neustart/…-nicht-verpasst.sh` nach dem Muster `quanten-leitung-nicht-verpasst.sh`, Statusfeld
  `quanten_w.s3_ab`, Test-Skript in `ci.yml`).
- Nur Betreiber: zweiter Prüfer, C4 (Partner und Gerät).
- Arbeitsweise wie bisher: Sicherheitsabschnitt (5 Fragen) in jedem PR, eigene Sicherheitsprüfung als Kommentar bei
  Konsens, Missbrauchstests und Mutationen, `go test -race` grün, Übergabe nach jedem Merge.

**Stand 27.11. ~11:00 UTC (überholt)** (Sitzung „Quantengeld Revolution“):
- Gemergt: #687 (bbd7d3c8, C2b-1 Meldung und Teilmenge, nur Rechnung), **#688 (51b15dfe, Befund und Abhilfe):**
  seit dem Stichtag der Pfänder (09:00 UTC) nahm die Kette keine Bindung mit Pfandgeber an (`pfand_von` fehlte in
  `quantenWKonten`, Annahme wies als „wiederholen“ ab) -- App ab 1.32.0 und Werkzeuge betroffen. Jetzt gesperrt und
  geladen; Ausgabe-Werkzeug gibt das Pfand selbst, Inhaberin-Werkzeug mit `--pfandgeber-variable`.
  **Deploy nach #688 gelaufen (13:05 UTC, grün): Bindungen mit Pfandgeber gehen wieder.** Vier-Knoten-Tests laufen in echter Zeit: S-Tests pinnen die Pfänder,
  `TestVierKnotenQuantenSPfand_RealDB` läuft mit aktiven Pfändern.
- Nächster Code-Schritt **C2b-2** (Transaktion „Meldung“ und Token-Art „Leitung“, schlafend).

**Stand 27.11. ~09:45 UTC (überholt)** (Sitzung „Quantengeld Revolution“):
- **App v1.33.0 veröffentlicht** (09:37 UTC, Release-Schlüssel 473e9de3…). Deploy nach #686 (Run 45958681305) grün.
- App #150 gemergt (8b4b5018): Release ohne zweite Freigabe (Entscheidung des Betreibers 27.11.). Nur das Signieren
  braucht den Betreiber; `scripts/release_lauf_pruefen.sh` prüft Herkunft, Signieren und „neuer als das neueste
  Release“. **Releases veröffentliche ich selbst** (`release-apk.yml` mit run_id und Tag, nach freigegebenem Signieren).
- C2b in drei schlafenden Schritten: (1) Meldung Λ auf der Kette, höchstens 65.536 Pulse, Lücken-kodiert, Teilmenge
  mit Zufall eines Blocks nach der Meldung (Vektor `quanten_s3_vektor.json`); (2) Prüfgröße `quantenSKLeitung` für
  Token mit eingetragener Leitung; (3) Pulse statt Qubits bei den Präparatorinnen.
- Nächster Code-Schritt **C2b** (siehe unten).

**Stand 27.11. ~07:35 UTC (überholt)** (Sitzung „Quantengeld Revolution“):
- Gemergt: Aequitas #686 (8d03a53f, **C2a Register der Leitungen**, Konsens, schlafend). Deploy für #682
  (Run 45911249854) lief schon 06:21 UTC erfolgreich: die Regel „Betreiber allein reicht nicht“ greift 12:00 UTC.
  Der Merge von #686 startet einen neuen Deploy (Betreiber gibt `produktion` frei; nichts daran eilt, C2a schläft).
- **App 1.33.0:** Build 45952703198 grün, Job `signieren` wartet auf `app-signatur` (Betreiber). Danach
  `release-apk.yml` mit `run_id` 45952703198, Tag `v1.33.0`.
- Nächster Code-Schritt **C2b**: Token-Art „Leitung“ (nennt eine eingetragene Leitung, Meldung Λ, Teilmenge mit
  Zufall nach der Meldung, `quantenSKLeitung` mit θ/frei der Leitung), schlafend, eigene Sicherheitsprüfung.

**Stand 27.11. ~07:30 UTC (überholt)** (Sitzung „Quantengeld Revolution“):
- Gemergt: Aequitas #685 (C3-Vektor), App #148 (1.33.0), App #149 (C3, `lib/quantenSEmpfaenger.ts`).
- **Weg C, C2a gebaut** (PR „Register der Leitungen“, Konsens, schlafend hinter `quantenLeitungAbUnix`):
  Entscheidung des Betreibers 27.11.: Messwerte einer Leitung (θ, frei) mit ⅔ der Prüfer, mindestens 5,
  über die vorhandene Freischaltung (`leitung-…`, eigene Domäne der Stimmen). Nächster Schritt **C2b**
  (Token-Art „Leitung“ mit `quantenSKLeitung`). Ein Stichtag für C2a nur mit C2b zusammen.
- **App 1.33.0:** Build 45952703198 → Signieren (`app-signatur`), dann `release-apk.yml` (Tag `v1.33.0`).
- **Betreiber, eilig:** Deploy für #682 (Run 45911249854) **vor 11:30 UTC** freigeben.

**Stand 27.11. ~06:45 UTC (überholt)** (Sitzung „Quantengeld Revolution“, Zweig
`claude/quantengeld-revolution-eskpsn`):
- **App 1.33.0** (App #148, 48bbf6c1): Automatik und ehrliche Texte. Build läuft: Run 45952703198
  (`build-apk.yml`, release). Danach: Signieren (`app-signatur`, Betreiber), `release-apk.yml` mit
  `run_id` = 45952703198, Tag `v1.33.0`.
- **Weg C, C3 gebaut** (App-PR „Weg C, C3“ und dieser PR): Format `aequitas-empfaenger-v1`
  (`lib/quantenSEmpfaenger.ts`), Meldung und Teilmenge gleich wie `s_kette.py --vektor-s3` (CI-Vergleich).
  Nächster Schritt **C2** (Token-Art „Leitung“ im Knoten, schlafend, eigene Sicherheitsprüfung).
- **Betreiber, eilig:** Deploy für #682 (Run 45911249854) **vor 11:30 UTC** freigeben (Stichtag 12:00 UTC).

**Stand 26.11. ~23:35 UTC (überholt bis auf den Deploy)** (Sitzung „Quantengeld Revolution“, Zweig
`claude/quantengeld-revolution-eskpsn` in Aequitas und Aequitas-App; Basis `main` bzw. `aequitas-app`). Keine PRs offen.
- **Gemergt:**
  - Aequitas #681 (c9429bae): Stichtag der Pfänder 27.11.2026 09:00 UTC; Deploy 45905267726 erfolgreich. App 1.32.0
    ist veröffentlicht (#683).
  - Aequitas #682 (bb765cf1): **„Der Betreiber allein erschafft keine Menschen“** (`bio_bescheinigung_zwei_menschen.go`,
    Konsens, Stichtag **27.11.2026 12:00 UTC**): Sobald das Prüfer-Register einen zweiten Menschen hat, weist jeder
    Knoten Registrierung/Umzug ab, die nur Genesis-Schlüssel (= Betreiber) tragen. Dazu Weg C mit C1 (Prüfgröße über
    eine echte Leitung, `WEG_C.md`, nur Rechnung) und die Website ohne Überversprechen (12 Sprachen).
  - App #147 (0c87e51f): Automatik für Präparatorin und Ausgeber; `marke.p1` ehrlich. Kommt ins nächste Release
    (Version noch nicht hochgezählt).
- **Betreiber, eilig:** Deploy von C1 für #682 (Run 45911249854) **vor 11:30 UTC am 27.11.** freigeben (`produktion`);
  sonst hält der Wächter jeden späteren Deploy an, und der Stichtag muss neu gesetzt werden. Danach
  `/api/status` → `bescheinigung_konsens.zwei_menschen_ab = 1795780800`.
- **Damit das Versprechen gilt, fehlt nur noch ein Mensch:** ein zweiter Prüfer mit eigenem Coordinator und
  Vergleichsdienst (`docs/VERIFIER_EINRICHTEN.md`). Erst aufnehmen, wenn sein Dienst angemeldet ist (sonst stehen
  Registrierungen still, fail-closed).
- **Nächste Schritte (Code):** Weg C2 (Token-Art „Leitung“ im Knoten, schlafend, eigene Sicherheitsprüfung), C3
  (Format Empfänger ↔ App mit Nachbau). App-Release mit #147 (Version hochzählen, `build-apk.yml`).

**Stand 26.11. ~22:35 UTC (überholt)** (Sitzung „Quantengeld Revolution“, Zweig
`claude/quantengeld-revolution-eskpsn`):
- **#681 gemergt** (c9429bae): Stichtag der Pfänder 27.11.2026 09:00 UTC. **Deploy von C1 vor 08:30 UTC freigeben**
  (Betreiber), vorher App 1.32.0 freigeben (`app-signatur`).
- **Offen:** PR „Weg C und ehrliche Website“ (dieser Zweig) und App #147 (Automatik + `marke.p1` ehrlich).
- **Weg C** (`forschung/quantengeld/WEG_C.md`): Der Leitsatz „Quantengeld, das die Physik selbst unkopierbar macht“
  wird wahr, wenn die Inhaberin Photonen selbst misst. Nächster Schritt **C1**: Prüfgröße im Knoten mit Verkippung θ
  und freiem Anteil (Prüfvektor aus `wiesner_parameter.py` `s3_stichprobe`). Dann C2 (Token-Art „Leitung“,
  schlafend), C3 (Format Empfänger ↔ App mit Nachbau). C4 Partner/Gerät: Betreiber.
- **Website:** Leitsatz als Ziel („entwickelt“). Überversprechen berichtigt („cannot forge it“, „Kopie abgewiesen“,
  „niemand kann Geld für erfundene Menschen erschaffen“, absolutes „fälschungssicher“ im Hero). Test
  `TestLanding_QuantengeldEhrlichMitWegC`.

**Stand 26.11. ~22:15 UTC (überholt)** (Sitzung „Quantengeld Revolution“, Zweig
`claude/quantengeld-revolution-eskpsn` in allen vier Repos):
- **Stichtag der Pfänder = 27.11.2026 09:00 UTC** (Betreiber, 26.11.: „27.11. 09 Uhr“, gelesen als UTC wie in der
  Frage). PR „Stichtag der Pfänder“ in Aequitas, mit Sicherheitsprüfung als Kommentar. P2 bleibt schlafend.
- **Reihenfolge, damit nichts bricht:**
  1. ~~App 1.32.0 freigeben~~ **erledigt** (26.11. 22:56 UTC, Release `v1.32.0`, Lauf 45905584327).
     Mit 1.31 scheitert ab dem Stichtag jede Bindung eines S-Tokens (kein Pfandgeber) -- Nutzer brauchen 1.32.0.
  2. ~~PR mergen, Deploy von C1~~ **erledigt** (#681 c9429ba3, Deploy 45905267726 erfolgreich, 26.11. ~22:45 UTC).
  3. Nach 09:00 UTC: `/api/status` → `quanten_w.pfaender_ab = 1795770000`; eine Bindung zeigt `pfand_inhaberin`.
- **App #147 (offen):** Automatik für Präparatorin und Ausgeber im Pilot (Briefkasten-Runden von selbst, solange
  die Seite offen ist; Ausgeben bleibt von Hand). Kommt ins nächste Release nach 1.32.0.
- Danach offen: Pilot Weg B (mind. 21 Gemeldete für 4 von 7), `PILOT_WEG_B.md`.

**Stand 26.11. ~21:45 UTC — (überholt, Stichtag siehe oben)** (Sitzung „Überprüfe alle Arbeiten“, Zweig `claude/zen-bohr-aull6p`
in Aequitas und Aequitas-App; Aequitas-Basis `main`, App-Basis `aequitas-app`). Keine PRs offen.
- **Gemergt:**
  - Aequitas #678 (fb817d61): Stichtag der Pfänder nach der Blockzeit, Spezifikation `s_pfaender.py`, Pilot-Größe.
    Deploy auf C1 erfolgreich (Run 45893823830).
  - App #145 (95bb716b): ehrliche Texte (12 Sprachen), Größe des Loses vor dem Bestellen.
  - Aequitas #679 (0eba6ef8): P5c im Knoten (Ansicht `nachweis_fehl`/`nachweis_offen`, Prüfvektor). Nur Ansicht.
    Deploy 45899276496 lief an; die Freigabe von `produktion` gibt der Betreiber (eilt nicht).
  - App #146 (eabad024): **1.32.0** mit P5c (Stoff sichern, Nachweis führen, Karte „Fälschung nachweisen“).
- **App 1.32.0 veröffentlicht** (26.11. 22:56 UTC): Build 45898897668 signiert, Release-Lauf 45905584327,
  Tag `v1.32.0`, Asset `app-release.apk`. Noch prüfen (aus der Cloud-Umgebung nicht erreichbar): die Kette meldet
  die neue Version, `/download/app.apk` zeigt auf das neue Release.
- **Stichtag der Pfänder:** gesetzt (#681, 27.11.2026 09:00 UTC) und ausgerollt; siehe oben. `quantenSPraepPfandAbUnix`
  bleibt schlafend. Seit #678 nimmt der Knoten **von 08:55 bis 09:00 UTC keine W-Transaktion an** (wiederholbar,
  503) -- in dieser Zeit nichts am Quantengeld einreichen.
- **Stichtag P2a** (27.11.2026 07:00 UTC) ist ausgerollt; nach 07:00 UTC `/api/status` → `quanten_w.los_ab =
  1795762800` prüfen.
- **Pilot Weg B:** mindestens 3·v Gemeldete (21 für 4 von 7, 12 für 3 von 4); die App zeigt die Zahl vor dem
  Bestellen.

**Nachtrag 26.11. ~21:20 UTC — P5c gebaut** (erledigt, siehe oben) (Sitzung „Überprüfe alle Arbeiten“, Zweig `claude/zen-bohr-aull6p`):
- **#678 und App #145 gemergt** (Prüfung: Stichtag der Pfänder nach der Blockzeit, Spezifikation, Pilot-Größe,
  ehrliche App-Texte). Deploy von C1 für #678 wartet auf Freigabe (schläft, eilt nicht).
- **P5c (Nachweis einer Fälschung in der App) gebaut**, Details `DEZENTRAL.md` „P5c“. PRs: Aequitas (Ansicht
  `nachweis_fehl`/`nachweis_offen`, Prüfvektor, Doku) und App (Stoff sichern, Nachweis führen, Karte, 12 Sprachen).
  **Punkt 1 der „Nächsten Schritte“ unten ist damit erledigt.**
- **Danach:** App-Release (Version hochzählen, `build-apk.yml`), dann setzt der Betreiber den Stichtag der Pfänder.
  `quantenSPraepPfandAbUnix` bleibt schlafend.

**Nachtrag 26.11. ~22:00 UTC — Prüfung aller Arbeiten zum Quantengeld** (Sitzung „Überprüfe alle Arbeiten“,
Zweig `claude/zen-bohr-aull6p` in Aequitas und Aequitas-App; Details `DEZENTRAL.md`, Abschnitt „Prüfung der Arbeiten
zum Quantengeld (26.11.2026, zweite Sitzung)“). Lief parallel zur Sitzung unten; beide auf `main` abgestimmt.
- **Erledigt in diesem Zweig (PRs offen):**
  - Spezifikation `s_pfaender.py` an die Entscheidung angepasst (nur Inhaberin, D + 10 %, kein Verfall) —
    **Punkt 2 der „Nächsten Schritte“ unten ist damit erledigt, nicht doppelt anfassen.**
  - Stichtag der Pfänder nach der Blockzeit (`quanten_s_pfaender_grenze.go`, Konsens, schlafend): Buchzeit vor dem
    Stichtag ⇒ Block davor, Annahmepause 5 min vor dem Stichtag.
  - Missbrauchstest `TestQuantenSFaelschung_EigeneStelleB`, Kopf von `quanten_s_faelschung.go` berichtigt.
  - Pilot: **mindestens 3·v Gemeldete** (21 für v = 7, 12 für v = 4) in `docs/PILOT_WEG_B.md`; die App zeigt die
    Zahl vor dem Bestellen und bestellt nicht, wenn sie nicht reicht.
  - App-Texte ehrlich (12 Sprachen): kein „niemand kann sie kopieren“ mehr; gewöhnliche Daten, Schwelle t von v,
    wer einen Abschnitt präpariert (samt Anbieter), kennt ihn.
- **Beim Merge beachten:** Der App-PR berührt die Sprachdateien (neue Schlüssel nach `qaT`, geänderte `qKarte`,
  `qtText`, `marke.p3`); App-PR #144 ändert andere Schlüssel derselben Dateien.

**Stand 26.11. ~21:00 UTC — HIER WEITERMACHEN** (Sitzung „Weiter mit Übergabe“, Zweig
`claude/uebergabe-fortsetzen-8sor22` in allen vier Repos; Aequitas-Basis `main`, App-Basis `aequitas-app`):

**Offen, in dieser Reihenfolge:**
1. **Knoten-PR #677** (Aequitas). Inhalt:
   - P4b: Der Nachweis legt Werte w mit Merkle-Pfad offen statt Anteilen.
   - Die Entscheidung des Betreibers ist umgesetzt (siehe unten).
   - Zwei Sicherheitskommentare stehen im PR.
   - Lokal: Race-Suite grün, Mutationen rot.
   - Bei grüner CI mergen (Squash, volle 40-stellige SHA **lesen, nicht raten**), dann den Zweig zurücksetzen
     (`git checkout -B <zweig> origin/main` + `git merge -s ours origin/<zweig>` + Push).
2. **App-PR #144** (Aequitas-App). Die App liest `praep_pfand_ab` und `pfand_bindung`, Text „Deckung plus 10 %“.
   Merge nach #677.
3. **Deploys von C1 (Betreiber gibt frei):** #676 (Run 45883930887, Feld `deckung`) wartet. Nach dem Merge von #677
   kommt ein neuer Lauf, der beides enthält; die älteren wartenden Läufe kann der Betreiber ablehnen. Alles darin
   schläft.
4. **Stichtag P2a** (Los je Token): 27.11.2026 07:00 UTC, auf C1 ausgerollt. Danach prüfen:
   `/api/status` → `quanten_w.los_ab = 1795762800`; ein neuer Weg-B-Token zeigt `los` in `/api/quanten-w/note`.

**Entscheidungen des Betreibers am 26.11.** (Details in `DEZENTRAL.md`, Abschnitte „BEFUND, Blocker“ und
„Entscheidung des Betreibers (26.11.)“):
- **Nur die Inhaberin haftet.** Ein bestandener Nachweis (P4) gibt nur ihr Pfand an Stelle B.
  - Grund: Die Öffnungen gehen an beide Stellen. Eine Stelle B, die mit der Inhaberin zusammenarbeitet, kennt die
    Werte ihrer Stichprobe; ein Verfall der Gelosten ließe ehrliche Präparatorinnen abschöpfen.
- **Pfand der Inhaberin = Deckung + 10 %** (`quantenSIPfandFuer`). Es kommt vom **Pfandgeber** (Menschen-Wallet,
  #675), weil der Schlüssel der Inhaberin je Token frisch ist und kein Guthaben hat.
- **Pfand der Präparatorinnen (P2) wird nicht verlangt.** Es hat einen eigenen Stichtag `quantenSPraepPfandAbUnix`
  und schläft. Der Stichtag der Pfänder schaltet es nicht ein.
- Stichtag P2a: 27.11. 07:00 UTC (früher am Tag entschieden).

**Nächste Schritte (nach 1–3):**
1. **P5c (App, Stelle B): Nachweis einer Fälschung**, mit Werten statt Anteilen.
   - **Aufbewahren:** Beim Annehmen (`lib/quantenSStelle.ts` `annehmenAlsStelle`; Weg B `lib/quantenSStelleWegB.ts`)
     verschlüsselt in der Ablage aufbewahren, bis `nachweis_bis` (7 Tage nach dem Ende) vorbei ist:
     - Vorlage (K, b, x, Unterschrift der Inhaberin), Stichprobe, Salze;
     - je Stelle der Stichprobe den Wert w (aus den Öffnungen, `oe`) und den Merkle-Pfad aus den Blättern.
   - **Auslöser:** Das eigene Anmelden scheitert, weil der Token an der anderen Stelle eingelöst ist. In der Ansicht
     steht dann `tot`, Urteil eingelöst, `nachweis_stelle` = eigene Nummer und `nachweis_bis` > jetzt. Dann
     erscheint die Karte „Fälschung nachweisen“.
   - **Anmelden:** `s_faelschung_anmelden` mit {k, b, x, probe, vorlage, salze, wallet_sig}. Die Unterschrift der
     Stelle geht über `aequitas-quanten-s-faelschung-anmelden-v1|chain:1926|wallet|K|b|sha256(x)|sha256(probe)|fehl`
     (`fehl` aus der Ansicht des Nachweises, anfangs 0).
   - **Offenlegen:** `s_faelschung_offenlegen` in Teilen zu höchstens 64 Stellen, ohne Wallet und Zeit, je Stelle
     `{anteile: [], pfad: [...], w: "<hex, klein, ohne führende Null>"}`. `anteile` muss leer sein.
   - **Erfolg:** Urteil `faelschung`; B bekommt das Pfand der Inhaberin (D + 10 %).
   - **Gegenprobe:** Knoten-Test `TestQuantenSFaelschung_WerteStattAnteile`, Helfer `fwWerteTx`.
2. **Spezifikation nachziehen:** `forschung/quantengeld/s_pfaender.py` (P1) rechnet noch mit „10 % je Gelostem“
   und Pfand = D. An die Entscheidung anpassen (nur Inhaberin, D + 10 %, P2 ohne Verfall), Selbsttest grün halten.
3. **App-Release:** Version hochzählen, `build-apk.yml` (Variante release), Signieren, `release-apk.yml`.
4. **Stichtag der Pfänder** (`quantenSPfaenderAbUnix`) erst nach dem Release mit P5c; der Betreiber nennt Datum
   und Uhrzeit. `quantenSPraepPfandAbUnix` bleibt schlafend.

**Lehren dieser Sitzung** (ergänzt die Liste im Abschnitt von 16:00 UTC):
- **Jede „Beweis“-Regel gegen Absprachen prüfen.** Wer bekommt die Daten legal? Die Öffnungen gehen an beide
  Stellen, also beweist „B besteht nach A“ kein Leck der Gelosten.
- **Einen Nachweis nicht von den Beschuldigten abhängig machen.** Anteile der Mitfälscher waren nötig, jetzt
  reichen Werte mit Pfad.
- **Konten, die Geld geben sollen, auf Guthaben prüfen.** Der Inhaberin-Schlüssel ist frisch, daher der
  Pfandgeber.
- **Merge-SHA immer mit `git rev-parse` lesen, nie aus Kurzform raten** (409 bei #676).

**Stand 26.11. ~16:00 UTC — HIER WEITERMACHEN** (Sitzung „Weiter mit Übergabe“, Zweig
`claude/uebergabe-fortsetzen-8sor22` in allen vier Repos):
- **Plan Pfänder (P1–P5, `DEZENTRAL.md` „Entscheidung Beweisweg und Plan Pfänder“):**
  - **P1** (Spezifikation `s_pfaender.py`): gemergt, #668.
  - **P2a** (Los je Token behalten, eigener Stichtag `quantenSLosBehaltenAbUnix`): gemergt, #670 d9bb7fc5.
  - **P2** (Pfand je Präparatorin, 10 AEQ, Rückgabe `quanten_w_s_pfand_zurueck`): gemergt, #671 1a08955e.
  - **P3** (Pfand der Inhaberin = D bei der Bindung, Rückgabe `quanten_w_s_ipfand_zurueck`): gemergt, #672 95dd0a65
    (Sicherheitsprüfung als PR-Kommentar, ein Befund im PR behoben, Mutationen 38/38). Keine PRs offen.
  - Alles **schläft**: P2a hinter `quantenSLosBehaltenAbUnix`; P2, P3 (und später P4) hinter
    `quantenSPfaenderAbUnix`, der „Los behalten“ voraussetzt. Je ein Deploy-Wächter in `.github/neustart/`.
- **Nächster Schritt P4: Nachweis `quanten_w_s_faelschung`.**
  - Bedingungen: Token eingelöst an Stelle A; die andere Stelle B legt eine von der Inhaberin unterschriebene
    Vorlage vor, die B's Stichprobe besteht (Prüfung wie Anmelden/Offenlegen gegen die Wurzel). Nur in der Frist,
    einmal je K.
  - Folge: das Pfand der Inhaberin (`IPfand`) an B, je Geloster (`Lose[K]`) 10 % ihres Pfands (`Praep[..].Pfand`)
    an B.
  - **Die Frist mit der Blockzeit prüfen, nicht mit der Buchzeit.** Die Buchzeit kann um `quantenWBuchSpiel`
    zurückdatiert werden und würde ein „spätestens“ verlängern.
  - Das Los nur aus dem eigenen Register nehmen, nie aus dem Nachweis.
  - Offen für P4: Wurzel, Proben und Stellen des eingelösten Tokens müssen bis zum Ende der Frist bleiben. Heute
    löscht das Ende den Token, und nur Tote/Enden/Lose/IPfand bleiben; P4 braucht dazu einen Eintrag.
  - Danach **P5 App**: Pfand anzeigen und bestätigen (Melden, Binden), Rückgaben, Nachweis an der Stelle. Erst
    dann den Stichtag der Pfänder setzen (Betreiber).
- **Wartet auf den Betreiber:**
  - Deploys P2a (#670) und #667 sind auf C1 ausgerollt (freigegeben, erfolgreich). Offen: Deploy für P3 (#672,
    enthält P2): https://github.com/hanoi96international-gif/Aequitas/actions/runs/45857153706 (Code schläft).
    Der wartende Deploy für P2 (Run 45850259983) ist dadurch überholt und kann abgelehnt werden.
  - Stichtag P2a (Empfehlung: bald, damit Token des Pilots ihr Los tragen): Datum und Uhrzeit in UTC nennen,
    dann PR mit Sicherheitsprüfung.
  - Pilot Weg B (Menschen, IBM-Konten) nach `docs/PILOT_WEG_B.md`.
- **Lehren dieser Sitzung:**
  - Neue Arten **immer** in `kein_entzug_test.go` eintragen (`ersetzbareKonstanten` und die Geld-Einordnung).
    Sonst werden test, race und db-tests rot.
  - Tests über den **echten Annahmeweg** (`quantenWAnnehmen`) schreiben. Sie sperrt die Konten vor dem Bescheid,
    und ein Empfänger, der erst im Bescheid feststeht, muss vorher gesperrt werden (Befund P2).
  - Mutationen erst auf **grüner** Basis werten. Während ein Mutationslauf läuft, nichts committen: er tauscht
    Quelldateien aus.
  - Prüfungen des Registers auch für den Fall ohne Token/Tote testen (`leer()`; Befund P3).
- **Werkzeug:**
  - Lokales Postgres: `/usr/lib/postgresql/16/bin`, Daten in `/var/tmp/pgdata_los`, Start mit
    `su postgres -c "pg_ctl -D /var/tmp/pgdata_los -o '-p 5432 -k /tmp' start"`.
  - `_RealDB`-Tests mit `AEQUITAS_TPS_BENCH=1 DATABASE_URL=postgres://postgres@localhost:5432/aeq_los?sslmode=disable`.
  - CI-Logs: `curl -sL https://api.github.com/repos/hanoi96international-gif/Aequitas/actions/jobs/<id>/logs`.

**Stand 25.11. (frühere Sitzung)** (Sitzung „Weiter mit Übergabe“, Zweig `claude/uebergabe-fortsetzen-8sor22` in
allen vier Repos):
- **4c-2c gebaut** (Ausgeber beauftragt und sammelt): App `lib/quantenSAusgeberRunde.ts` (`beauftragen`,
  `auftraegeSenden`, `antwortAufnehmen`, `antwortenStand`), Antworten kommen über die gemeinsame Briefkasten-Runde
  `runde` (ein Leser je Wallet, verteilt nach Art). Tests Ende zu Ende mit vier Präparatorinnen + Missbrauch;
  Knoten-Prüfvektor `quanten_s_ausgeber_auftrag_vektor_test.go`. **Gemergt:** Aequitas #653 (d80718b4), App #128
  (471aaa81, zusammen mit 2b′).
- **2b′ gebaut und gemergt** (App #128): Zustand der Inhaberin AES-256-GCM in der Ablage, im SecureStore nur der
  Anker (Schlüssel, Platz, Hash) — vorher ging in Weg B nur v = 4 mit t = 1, der Pilot 4 von 7 nicht. Details
  `DEZENTRAL.md` „B4b-4c-2b′“.
- **2d gebaut** (Ausgeber holt die Bestätigungen): App `bestaetigungenAnfordern`/`bestaetigungAufnehmen`, `runde`
  unterscheidet Art `bestaetigung` nach Inhalt (genau `{k,x,sig}` = Antwort an den Ausgeber). Knoten-Prüfvektor
  `quanten_s_ausgeber_bestaetigen_vektor_test.go`. **Gemergt:** Aequitas #655 (d9f4fd4d), App #129
  (8a30362a, mit 2e).
- **2e gebaut** (Ausgabe gegen das Los): App `ausgeben`, Knoten-Prüfvektor `quanten_s_ausgeber_ausgeben_vektor_test.go`
  (im selben PR wie 2d, gemergt). Details `DEZENTRAL.md` „B4b-4c-2e“.
- **2f-1 gebaut** (Paket an die Inhaberin): App `paketSenden` (Ausgeber), `paketAbholen` in
  `lib/quantenSInhaberinPaket.ts` (Inhaberin, geprüft mit `annehmen` gegen die Kette und ihre Liste der Gelosten).
  App-PR und dieser Doku-PR offen; Merge nach grüner CI.
- **2f-1 gemergt** (Aequitas #657 0bfeaf0f, App #130 70b9c032).
- **2f-2a gemergt** (Aequitas #658 6dc5c16d, App #131 0722c324).
- **2f-2b gemergt** (Aequitas #659 df0a8c7b, App #132 550d09ec): Annahmestelle in Weg B; Weg B in der App Ende zu
  Ende durchgespielt. Entscheidung: Liste der Gelosten kommt mit der Vorlage.
- **2f-2c gebaut** (R9-Ausweg: Paket des Ausgebers auch an die Stellen; fehlende Geloste aus Paket + Paketen der
  anderen). App-PR und dieser Doku-PR offen.
- **Messung in Pilot-Größe (v = 7, t = 4, n = 2822), Ergebnis in `DEZENTRAL.md`:** Antworten zusammen ~4,2 MB >
  Grenze 4 MB des Ausgebers — **blockiert den Pilot**. Vorrang vor der Oberfläche (Betreiber: „alles zum Besten von
  Aequitas“, 25.11.):
  1. **Große Daten in Dateien — gemergt** (App #134 bc909991: `lib/dateiAblage.ts`, Ausgeber mit `dateien`, Grenzen an den
     Transport gekoppelt; Test in Pilot-Größe `quantenSWegBPilot.test.ts`). Das Paket der Stelle ist klein genug
     (~200 KB), bleibt in der Ablage. In der Oberfläche `dateien: dateiAblage()` setzen.
  2. **Ausgeber aus dem eigenen Los ausschließen — gemergt** (Aequitas #661 0168d7f0, Konsens schlafend,
     Sicherheitsprüfung als PR-Kommentar; App #135 eccaf69e: die App prüft es an drei Stellen selbst).
  3. In der Oberfläche standardmäßig zwei Knoten fragen.
- **GitHub hing am 25.11. ~16 Uhr** beim Merge von App #135 (502/500, „Merge already in progress“) — später
  ging es ohne Änderung. Bei so etwas: Zustand lesen, später erneut, notfalls dem Betreiber den Link schicken.
- **4c-3 Oberfläche gebaut** (Details `DEZENTRAL.md` „B4b-4c-3“): **gemergt** App #136 (bdf18fd0, Präparatorin:
  IBM-Zugang + Runde), App #137 (1d7ad782, Ausgeber-Seite `quanten-ausgabe`), App #138 (feddfda3, Inhaberin und
  Annahmestelle in Weg B auf der Token-Seite). App-Zweig danach zurückgesetzt. Aequitas #662
  (Übergabe) gemergt (ea4de7b5).
- Aequitas #663 (Übergabe 4c-3) gemergt (64ab6357).
- **4c-4 gebaut** (Messung der Präparatorin fortsetzbar, `DEZENTRAL.md` „B4b-4c-4“): **gemergt** App #139 (0b53d6bc),
  App-Zweig zurückgesetzt. Befund: Auf echten Geräten wäre der IBM-Auftrag beim Schließen der App verloren
  gegangen und der Auftrag quittiert worden.
- **Nächste Schritte:**
  1. App-Release (Build von Hand, `build-apk.yml`). **Korrektur:** Es gibt zurzeit keinen zweiten Knoten (proof2
     seit 03.10. aus, Launch-Checkliste Punkt 16) — `EXPO_PUBLIC_*_FALLBACKS` also nicht setzen, sondern prüfen/leeren.
     Im Pilot fragt die Präparatorin vor einer Öffnung nur C1 (ehrlich offen in `docs/PILOT_WEG_B.md`).
  2. Echtes Gerät: Dateiablage, SecureStore, IBM-Warteschlange, Dauer einer Runde (nichts davon lief bisher außerhalb
     von Tests).
  3. Stichtag Weg B (nur Betreiber, mit Deploy-Wächter), danach Pilot B5 mit 7 Menschen.
  4. Später, falls nötig: K und Bestellung über den Briefkasten statt Kopieren (neue Hüllen-Art).
- Anleitung für Betreiber und Pilot: `docs/PILOT_WEG_B.md` (Rollen, Ablauf, Stichtag, was hängt).
- **Stichtag Weg B: 26.11.2026 09:00 UTC** (Betreiber 25.11. „morgen Vormittag“), in diesem PR mit neuem
  Deploy-Wächter; Deploy von C1 MUSS vor 08:30 UTC laufen (Wächter: 30 min Puffer), Freigabe durch den Betreiber.
  **#665 gemergt** (0b6e7f11) und **auf C1 ausgerollt** (Deploy 45696380801, 25.11. 21:15 UTC; Wächter Weg B
  bestanden, „C1 lebt und die Höhe steigt“ grün). Weg B gilt ab 26.11. 09:00 UTC.
  **App 1.31.0 veröffentlicht** (#140 f955ef12, Build 45694153436 signiert, Release 45702424871, Tag v1.31.0).
  Nächster Schritt: Pilot nach `docs/PILOT_WEG_B.md` (Betreiber: Menschen, IBM-Konten); P1 Spezifikation der Pfänder.
- **Rollen zusammengefasst** (Betreiber 25.11.: „immer das Beste“): für Menschen nur noch **Nutzer**, **Präparatorin**
  (Handy, IBM) und **Knotenbetreiber** (Server: Validator + Verifier); „zugelassen“ (Prüfer-Register, 2/3-Abstimmung)
  ist ein Status, kein Job. Neu `deploy/knoten/einrichten.sh` (ein Befehl für beide, gemeinsame Mindestwerte
  4 Kerne/12 GB/80 GB, Wallet und IP einmal; Test `scripts/test_knoten_einrichten.sh`), `docs/KNOTEN_EINRICHTEN.md`.
  App-Tab „Knoten“ zeigt zuerst den gemeinsamen Befehl: **gemergt** App #141 (7922ccd2), Aequitas #667 (ecd7e45f).
- **P1 Pfänder gebaut und gemergt** (#668 0829e7c1). Werte angenommen: Pfand der Inhaberin = D, Frist = 7 Tage.
- **Befund beim Bau von P2:** Die Kette speichert nach der Ausgabe nicht, wer gelost war (nur `NVal`; Bestellung mit
  Los wird bei der Ausgabe gelöscht). **Nächster Schritt: P2a „Los je Token behalten“** (Konsens, schlafend, mit
  Sicherheitsprüfung), dann P2–P5 (`DEZENTRAL.md`, „Entscheidung Beweisweg und Plan Pfänder“). Ein angefangener
  Entwurf von P2 wurde verworfen, nichts davon ist auf `main`.
- **P2a gebaut (26.11.)**: `quanten_s_los_behalten.go`, Konsens, schlafend hinter eigenem Stichtag
  `quantenSLosBehaltenAbUnix` (MaxInt64) mit Deploy-Wächter `.github/neustart/quanten-s-los-nicht-verpasst.sh`
  (Test `scripts/test_quanten_s_los_nicht_verpasst.sh` in `ci.yml`, Wächter in `deploy-c1.yml`). Die Kette hält
  bei der Ausgabe aus Weg B das Los fest, bis der tote Eintrag aufgeräumt wird (gut 8 Tage nach dem Ende, also
  länger als die Frist von 7 Tagen). Mutationen 26/26 rot, Tabelle gegen echtes Postgres geprüft. PR mit eigener
  Sicherheitsprüfung (PR-Kommentar). **Empfehlung an den Betreiber:** den Stichtag von P2a bald setzen, damit die
  Token des Pilots ihr Los tragen. Danach P2 (Pfand je Präparatorin).
  **#670 gemergt** (d9bb7fc5, CI 16/16 grün). Kein Deploy nötig, solange der Stichtag schläft (der nächste Deploy
  von C1 nimmt den Code mit; der Wächter lässt „schlafend“ durch).
- **P2 gebaut (26.11.)**: `quanten_s_pfaender.go`, Pfand je Präparatorin (10 AEQ, Nullifier, Rückgabe
  `quanten_w_s_pfand_zurueck` frühestens 30 Tage nach Abmeldung und nie, solange gebunden). Schläft hinter dem
  Stichtag der Pfänder `quantenSPfaenderAbUnix` (auch für P3, P4) mit Wächter `quanten-s-pfaender-nicht-verpasst.sh`.
  PR mit Sicherheitsprüfung. **Für P4 merken:** die Frist des Nachweises mit der Blockzeit prüfen, nicht mit der
  Buchzeit (zurückdatierbar um `quantenWBuchSpiel`). Danach P3 (Pfand der Inhaberin = D bei der Bindung).
  **#671 gemergt** (1a08955e). CI-Lehre: neue Arten in `kein_entzug_test.go` (ersetzbareKonstanten + Geld-Einordnung)
  eintragen; sonst wird db-tests/test/race rot.
- **P3 gebaut (26.11.)**: `quanten_s_inhaberin_pfand.go`, Pfand der Inhaberin = D bei der Bindung, Rückgabe
  `quanten_w_s_ipfand_zurueck` nach Ende + 7 Tagen; gleicher Stichtag der Pfänder. PR mit Sicherheitsprüfung.
  Danach **P4** (Nachweis `quanten_w_s_faelschung`; Frist mit Blockzeit!) und **P5** (App).
- Lokales Postgres für `_RealDB`-Tests: `/usr/lib/postgresql/16/bin` (initdb als Nutzer postgres in `/var/tmp`),
  dann `AEQUITAS_TPS_BENCH=1 DATABASE_URL=postgres://postgres@localhost:5432/<db>?sslmode=disable`.
- **Beweisweg entschieden** (25.11.): Inhaberin haftet + 10 % je Gelostem. Plan P1–P5 in `DEZENTRAL.md`
  („Entscheidung Beweisweg und Plan Pfänder“), eigener Stichtag nach dem Pilotstart. **Offen (Betreiber):** Höhe des
  Pfands der Inhaberin (Vorschlag D) und Frist für den Nachweis (Vorschlag 7 Tage). Nächster Schritt: P1 Spezifikation.
- Offene PRs: nur dieser Übergabe-PR (Merge nach grüner CI).
- Freigaben: keine offen (25.11. ~07:40 UTC geprüft: kein Lauf wartet). Die C1-Deploys zu #629–#634 sind erledigt
  (letzter Deploy 24.11. erfolgreich). Wunsch des Betreibers: bei jeder Freigabe sofort den direkten Link schicken.
- _(erledigt 25.11., #661/App #135)_ Der Ausgeber stand ggf. im eigenen Los — die Kette schließt ihn jetzt aus.
- Hinweis 4c-3: `docs.expo.dev` ist aus der Cloud-Umgebung nicht erreichbar; die Expo-54-APIs an den Typen in
  `node_modules` prüfen (so bei `expo-file-system` 19 geschehen) und auf einem echten Gerät testen.

**Stand 24.11. ~11:30 UTC (frühere Sitzung)** (Sitzung „Weiter nach Übergabe“, Zweig `claude/weiter-nach-uebergabe-gqogtx`
in allen vier Repos):
- **4c-2a gebaut** (Ausgeber bestellt und lost): App `lib/quantenSAusgeber.ts` + Tests (1423 grün, 18 Mutationen rot),
  Knoten-Prüfvektor `quanten_s_ausgeber_bestellen_vektor_test.go` (Bestellen + Losen mit echtem Beacon angenommen).
  PRs: Aequitas (Vektor + Doku) und App — siehe PR-Liste; Merge nach grüner CI, erst Aequitas, dann App.
- **Plan 4c-2** steht in `DEZENTRAL.md` („Plan 4c-2“): 2b Inhaberin verschlüsselt an `pub` der Gelosten, 2c Aufträge
  als Hüllen + Antworten prüfen, 2d Bestätigungen, 2e Ausgabe gegen das Los + Paket, 2f Annehmen + Öffnungen.
  **2a gemergt** (#651 / App #126). **2b gebaut** (App `neuWegB`, 1436 Tests grün; Aequitas: Missbrauchstest
  gefälschtes Pfand im Block + Doku) — PRs offen, Merge nach grüner CI auf Wunsch des Betreibers. **Danach 2c.**
- Befund 2a: Niemand reichte bisher `quanten_w_s_losen` ein; das macht jetzt der Ausgeber (drand-Relais, feste Liste).

**Stand 24.11. ~09:20 UTC** (frühere Sitzung) (Sitzung „Weiter mit Übergabe“, Zweig `claude/uebergabe-fortsetzen-g5xqox`):
- **Offene PRs:** keine in der App. Aequitas: dieser Übergabe-PR (nur Doku), Merge nach grüner CI.
- **Erledigt in dieser Sitzung (alles gemergt):**
  - Aequitas #645 (Nachzug Inhaberin), #646 (B4b-4a: `pub` der Präparatorin im Register, schlafend, Sicherheitsprüfung
    als PR-Kommentar), #647/#648 (Prüfvektor Briefkasten, Doku), #649 (Prüfvektor Abschnitts-Auftrag, Plan B4b-4c,
    **gorilla/websocket auf d67f41855da4 wegen GO-2026-6278** — neu in der Datenbank am 24.11., ohne Tag behoben).
  - Ältere PRs geprüft und geschlossen: #637, #628, #340, App #111 (Inhalte gesichert: `DEZENTRAL.md` „Offen vor dem
    Stichtag“, `docs/OFFEN.md` Punkt 3).
  - App #117 (Register liest `pub`), #118 (Briefkasten-Client), #119 (Hülle), #120 (4c-1a Auftrag prüfen, 4c-1b
    `antwortBauen`), #121 (4c-1c Tresor: Seed + `drbg`, AES-GCM, SecureStore), #122 (4c-1d Ablauf `runde()`),
    #123 (4c-1e IBM-Messer), #124 (4c-1f Bestätigung, nur EINE Ausgabe je K), #125 (4c-1g Öffnung nach finaler
    Bindung/Wahl). **4c-1 (die App als Präparatorin, ohne Oberfläche) ist damit vollständig.**
- **Nächster Schritt 4c-2:** Ausgeber/Inhaberin in Weg B über den Briefkasten — bestellen, Los abwarten, Aufträge
  (`QuantenSAbschnittAnfrage` mit an die Gelosten verschlüsselten Basen, `basenVerschluesseln`) als Hüllen Art `auftrag`
  an die Gelosten (Schlüssel aus dem Register, `pubPasst`), Antworten prüfen und sammeln (wie
  `quanten_s_ausgabe_abschnitte.go`: Unterschrift, Abschnitt, `basen_hash`, Stichprobe v2), Wurzel und Proben,
  Bestätigungs-Anfragen (`BestaetigenAnfrage`, Hülle Art `bestaetigung`, Bündel der anderen weiterreichen),
  Bestätigungen sammeln, Ausgabe gegen das Los einreichen; Annahmestellen holen Öffnungen per Hülle Art `oeffnung`.
  Vorlage für die Testhilfe: `anfrageBauen` in `lib/__tests__/quantenSPraepAblauf.test.ts`. Danach 4c-3 Oberfläche
  (Expo 54 — vorher die Doku der Version lesen, AGENTS.md der App; 12 Sprachen), dann App-Release, Stichtag Weg B
  (Betreiber), Pilot B5.
- **Arbeitsweise bewährt:** je Schritt eigener PR, Tests + Missbrauchstests + Mutationen (Mutationen mit `timeout`,
  eine hängende Mutation zählt als rot), Merge mit voller SHA, danach Zweig neu + `merge -s ours`, Check-in per
  `send_later` statt Warten. App-CI ~1–3 min, Aequitas-CI ~15 min.
- **Werkzeuge:** App-`npm ci` mit `npx -y npm@11 ci --ignore-scripts`; Postgres lokal `pg_ctlcluster 16 main start`,
  DB `aequitas_ci`, `AEQUITAS_TPS_BENCH=1 DATABASE_URL=postgres://postgres:postgres@localhost:5432/aequitas_ci?sslmode=disable`.
- _(erledigt 24.11.)_ C1-Deploys zu #629–#634.

**Verlauf 23.11./24.11., Sitzung „Weiter mit Übergabe“ (Zweig `claude/uebergabe-fortsetzen-g5xqox`) — Einzelschritte:**
- **#645 gemergt** (71700871, Nachzug der Inhaberin; CI ganz grün).
- **#646 (B4b-4a) und App #117 gemergt** (4b3e484a / fc849bdd), CI grün. Kein offener PR mehr.
- _War:_ **B4b-4a gebaut: PR #646** — Register der Präparatoren trägt `pub` (secp256k1, 04…, 130 Hex), den jeder
  Knoten aus der EIP-191-Meldung wiederherstellt (`quantenSPraepPubAusSig`); Lesen prüft Form, Kurve und Konto
  (`quantenSPraepPubPasst`); Melden mit ML-DSA → `quanten_s_praep_schluessel`; API zeigt `pub`; Prüfvektor B4a um
  `pub` ergänzt. Paket lokal grün, RealDB grün, 7 Mutationen rot. **Sicherheitsprüfung als PR-Kommentar gepostet.**
  Merge nach grüner CI (Konsens, aber schlafend).
- **App #117:** `registerLesen` verlangt `pub` und prüft ihn selbst (`pubPasst` über `schluesselPruefen`);
  1242 Tests grün, 4 Mutationen rot. Merge nach #646.
- **#647 und App #118 gemergt** (6289741a / 4a259612).
- **#648 und App #119 gemergt** (572f4cbb / 26f24d05). B4b-4b vollständig. Kein offener PR.
- **24.11. ~07:40 UTC:**
  - **Gemergt:** Aequitas #649 (9f452d21: Prüfvektor Abschnitts-Auftrag, Plan B4b-4c, **gorilla/websocket auf
    d67f41855da4 wegen GO-2026-6278** — seit 24.11. in der Datenbank, über libp2p/go-ethereum erreichbar, ohne Tag
    behoben), App #120 (f42a8401: 4c-1a Auftrag prüfen, 4c-1b `antwortBauen`/`antwortAufAuftrag`/`messbitsZiehen`),
    App #121 (e2c18175: 4c-1c Tresor `lib/quantenSPraepTresor.ts` — Seed + `drbg` statt großer Werte, AES-256-GCM
    in der Ablage, Schlüssel in SecureStore, ≤ 16 Fälle, ≤ 1 MB). Kein offener PR.
  - **App #122 gemergt** (d016ddbb, 4c-1d): `runde()` in `lib/quantenSPraepAblauf.ts` — Briefe abholen, Hüllen
    öffnen (Hülle liefert jetzt `pub` des Absenders aus der Unterschrift), Auftrag beantworten (Absender =
    Ausgeber, gleiche Antwort aus dem Seed bei Wiederholung, Fall sichern vor dem Senden, Antwort als Hülle an
    den Ausgeber; Bündel stecken in der Antwort), quittieren nur vor der ersten unvollständigen Nachricht.
  - **App #123 gemergt** (a0bdc562, 4c-1e): `lib/quantenSPraepIbm.ts` — `ibmMesser` (Gerät nur aus der eigenen
    Instanz, ≤ 64 Kreise je Auftrag, Status bis Frist 2 h, Mehrheit aus 5 Schüssen), IBM-Zugang geheim in SecureStore.
  - **App #124 gemergt** (556c7c9f, 4c-1f): `bestaetigungBeantworten` im Ablauf (Anfrage als Hülle `bestaetigung`,
    Werte aus dem Seed, `bestaetigen`, Unterschrift + Anteile + Pakete im Tresor, nur EINE Ausgabe je K).
  - **App #125 gemergt** (99b6c793, 4c-1g): `oeffnungBeantworten` — nur an Stelle b, Token = bestätigte Ausgabe
    (eigene Unterschrift gegen Wurzel/Proben der Kette), Bindung+Wahl final (Sichtung mit Höhe, `finalized_height`
    aus `/api/health/combined`), alle befragten Knoten einig, Stichprobe v2. **4c-1 damit vollständig.**
  - **(siehe oben) 4c-2** Ausgeber/Inhaberin in Weg B über den Briefkasten (Gegenstück zu 4c-1: bestellen, Los
    abwarten, Aufträge als Hüllen an die Gelosten, Antworten prüfen/sammeln, Bestätigungs-Anfragen, Ausgabe gegen
    das Los einreichen; Stellen holen Öffnungen per Hülle). Vorbild `quanten_s_ausgabe_abschnitte.go`
    (`quantenSRunde`), App `quantenSInhaberin.ts`. Danach 4c-3 Oberfläche (Expo 54, 12 Sprachen).
  - _War:_ 4c-1g Öffnung: Anfrage der Annahmestelle (Hülle Art `oeffnung`), nur wenn der Token auf der
    Kette final gebunden und gewählt ist (Stand vom Knoten lesen, selbst prüfen; b = Wahl, Absender = Stelle b), dann
    `oeffnungFuerStelle` + gespeicherte Pakete der anderen, Stand `geoeffnet`. Danach 4c-2, 4c-3.
  - _War:_ 4c-1f Bestätigung (`bestaetigen` aus `quantenSPraeparieren` mit `EigenerAbschnitt` aus
    dem Fall: Werte/Koeffizienten über `antwortAusFall`/`drbg` wiederherstellen; Anfrage des Ausgebers als Hülle Art
    `bestaetigung`, Antwort als Hülle zurück, Stand `bestaetigt`), dann Öffnung (Art `oeffnung`) erst nach finaler
    Bindung und Wahl auf der Kette, Stand `geoeffnet`. Danach 4c-2 (Ausgeber Weg B) und 4c-3 (Oberfläche).
  - _War:_ 4c-1d Ablauf der Präparatorin (`lib/quantenSPraepAblauf.ts`): Briefe abholen
    (`briefkasten.abholen`), Hüllen öffnen (`oeffnen` + `Zusammensetzer`, Liste `gesehenListe` speichern), Auftrag
    prüfen (`auftragPruefen` mit `bestellungenLesen` aus dem Register), Fall mit neuem Seed in den Tresor, messen
    (`ibmQuantum` + `abschnittKreise`/`abschnittAuswerten`, IBM-Schlüssel in SecureStore), Antwort an den Ausgeber
    und Bündel an die anderen als Hüllen (`einpacken`, `ablegen`), Stand `beantwortet`. Danach Bestätigung
    (`bestaetigen`) und Öffnung erst nach finaler Bindung und Wahl. Alles mit eingespeister Umgebung testbar.
  - **4c-2 Hinweis:** Das Ausgeber-Werkzeug `quanten_s_ausgabe_abschnitte.go` spricht die Validatoren über die
    Schnittstelle `quantenSAbschnittNetz` an — der Briefkasten kann dort eine zweite Umsetzung werden.
- **24.11. ~06:45 UTC: 4c-1a gebaut (PRs #649 / App #120):** App `lib/quantenSPraepAuftrag.ts` (Auftrag prüfen gegen
  die Bestellung, Basen öffnen; 1344 Tests grün, 20 Mutationen rot) und Knoten-Prüfvektor
  `quanten_s_praep_auftrag_vektor_test.go`. Merge nach grüner CI. Danach Rest von 4c-1 (messen, Antwort/Bündel
  als Hüllen, Tresor, Bestätigung, Öffnung).
- _(erledigt)_ **B4b-4c nach Plan in `DEZENTRAL.md` („Plan B4b-4c“).** Erst 4c-1 (Ablauf der Präparatorin als
  Bibliothek), dann 4c-2 (Ausgeber/Inhaberin in Weg B über den Briefkasten — fehlt bisher ganz), dann 4c-3
  Oberfläche. Vor UI-Code die Expo-54-Doku lesen (AGENTS.md der App).
- B4b-4b Teil 3: App `lib/quantenSHuelle.ts` (Hülle: unterschreiben mit Empfänger, dann
  ECIES; Teile ≤ 30.000 Byte; Zusammensetzer begrenzt, gegen Wiederholung, speicherbar); 1307 Tests grün,
  17 Mutationen rot. Doku in `DEZENTRAL.md` „B4b-4b“. _(erledigt: B4b-4c-1)_
- B4b-4b Teil 2: Prüfvektor `testdata/briefkasten_vektor.json` (Knoten lässt genau diese
  Anfragen durch) und App `lib/briefkasten.ts` (ablegen/abholen/quittieren, Antwort streng gelesen; 1277 Tests grün,
  10 Mutationen rot). Kein Konsens. **Danach Teil 3:** Hülle der Protokoll-Nachrichten (Art, K, Absender-Unterschrift
  IM Inhalt, ECIES an `pub` des Empfängers, Teile ≤ 64 KB), dann B4b-4c Oberfläche.
- _War nächster Schritt:_ **B4b-4b (Rest):** Nachrichten über den Briefkasten (Auftrag an `pub` der Gelosten, Antwort,
  Bündel, Bestätigung, Öffnung), jede selbst unterschrieben, große Abschnitte in Teile ≤ 64 KB. Dann B4b-4c Oberfläche.
- **Ältere PRs geprüft und geschlossen (Auftrag des Betreibers):** #637 und App #111 (durch #639/#640 bzw. App
  #112/#113 ersetzt), #628 (Code durch B2a–B2d ersetzt; Pfand je Präparator und Beweisweg-Entwurf nach
  `DEZENTRAL.md` „Offen vor dem Stichtag“ übernommen), #340 (Kegel-Anker, Basis zu alt; Verweis in `docs/OFFEN.md`
  Punkt 3). Zweige bleiben bestehen. Damit keine fremden offenen PRs mehr.
- Postgres lokal: `pg_ctlcluster 16 main start`, Passwort `postgres`, DB `aequitas_ci`, Tests mit
  `AEQUITAS_TPS_BENCH=1 DATABASE_URL=postgres://postgres:postgres@localhost:5432/aequitas_ci?sslmode=disable`.

**Stand 23.11. ~18:00 UTC, Sitzung „Weiter nach Übergabe“ (Zweig `claude/weiter-nach-uebergabe-zyl7c6`, alle vier Repos):**
- **B4b-2 auf Hardware belegt** (Probe Lauf 5, `ibm_marrakesh`, App-Körper angenommen, 0 Fehler bei 18 Treffern; die 403
  davor kamen von der Kennung `Python-urllib`). App schickt feste Kennung (App #113).
- **B4b-3 vollständig gemergt** (Bausteine der Präparatorin in `lib/quantenSPraeparieren.ts`, je gegen einen Prüfvektor,
  den der Knoten mit eigenem Code prüft):
  - 3a App #114 / #642: Werte mit Stellen-Bit, Shamir, Blätter, Bündel (`quanten_s_praep_buendel_vektor_test.go`).
  - 3b App #115 / #643: Stichprobe v2, Pakete für die Annahmestellen, `fuer_inhaberin`, Öffnung, Antwort
    (`quanten_s_praep_antwort_vektor_test.go`).
  - 3c App #116 / #644: `bestaetigen()` wie `bestaetigenAbschnitt` (`quanten_s_praep_bestaetigen_vektor_test.go`).
- **Offen: PR (dieser Zweig) Nachzug der Inhaberin:** db-tests von #644 war einmal rot
  (`TestVierKnotenQuantenSRollen_RealDB`: „Validator 3: Abschnitt: HTTP 409: erst, wenn der Token auf der Kette steht“) —
  Rennen, kein Fehler von #644 (derselbe Stand im Push-Lauf grün). Ursache auch im Betrieb möglich: die Inhaberin liest
  den Stand von einem Knoten, ein anderer Validator hat den Block noch nicht. `quantenSFuerInhaberinNachzug` fragt bei
  genau dieser Antwort bis 20 × 0,5 s erneut, jeder andere Fehler sofort. Merge nach „Weiter“.
- **Befund vor B4b-4 (Lücke im Protokoll):** Ausgeber und Inhaberin müssen den Auftrag an eine geloste Präparatorin
  verschlüsseln (Basen y sind geheim), kennen aber ihren öffentlichen Schlüssel nicht — das Register
  (`quantenSPraep`: Konto, Gemeldet, Abgemeldet) speichert keinen. **Plan B4b-4a (Kette, schlafend):** jeder Knoten stellt
  den Schlüssel aus der Melde-Unterschrift wieder her (`quantenWUnterschrift` in `quanten_s_praeparatoren.go` prüft sie
  schon) und legt ihn im Eintrag ab (`pub`, 65 Byte unkomprimiert), API zeigt ihn. App ändert nichts. Konsensänderung,
  aber Weg B schläft (Stichtag MaxInt64) → ohne Risiko jetzt; eigene Sicherheitsprüfung als PR-Kommentar, Missbrauchstest.
  **B4b-4b:** Nachrichten über den Briefkasten (Auftrag, Antwort, Bündel direkt an die Empfänger, Bestätigung, Öffnung),
  jede selbst unterschrieben (der Knoten des Kastens ist nicht vertrauenswürdig), große Abschnitte in Teile ≤ 64 KB
  (ein Bündel braucht grob 250 Byte je Stelle → ab ~260 Stellen je Abschnitt mehrere Briefe). **B4b-4c:** Oberfläche.
- **Nächster Schritt B4b-4: Ablauf und Oberfläche der Präparatorin in der App** — IBM-Schlüssel und Tresor (Werte,
  Koeffizienten, Salze, Anteile) sicher im Gerät (SecureStore, Größe beachten), gelost werden erkennen (Register/Los,
  `lib/quantenSPraeparator.ts`), Messung über `lib/ibmQuantum.ts` + `lib/quantenSSchaltkreis.ts`, Antwort über den
  Briefkasten (B3), Bestätigen, Öffnung und Pakete erst nach finaler Bindung und Wahl. 12 Sprachen. App-Release erst,
  wenn Nutzer damit etwas tun können; Stichtag Weg B entscheidet der Betreiber.
- C1-Deploys zu #629–#634 warten weiter auf Freigabe der Umgebung `produktion`.
- Werkzeuge: App-`npm ci` mit `npx -y npm@11 ci --ignore-scripts`; Prüfvektoren der App neu schreiben mit
  `AEQUITAS_VEKTOR_SCHREIBEN=1 npx jest quantenSPraeparieren` und nach `x/humanity/keeper/testdata/` kopieren.

**Stand 23.11. (spaeter), Sitzung „Weiter nach Übergabe“ (Zweig `claude/weiter-nach-uebergabe-zyl7c6`):**
- #636 und App #110 sind gemergt. **Probe Lauf 2** ([45183774130](https://github.com/hanoi96international-gif/Aequitas/actions/runs/45183774130),
  13:25 UTC): Instanz gefunden, dann `kein freies Geraet`, ohne Artefakt und ohne Grund. Die Auswahl entspricht
  `least_busy` aus qiskit-ibm-runtime 0.52.1.
- **PR #638 (offen):** Die Probe nennt je Instanz HTTP und je Gerät Name, Status, Schlange, Qubits und den Grund
  (Artefakt + Fehlermeldung). Nach dem Merge Probe erneut starten (ref `main`), den Betreiber um Freigabe von
  `quantenhardware` bitten (Link), Grund lesen. Dann Probe **und** App (`geraeteListe`/`geraetWaehlen` in
  `lib/ibmQuantum.ts`) anpassen.
- **#638 gemergt.** Lauf 3 ([45189335566](https://github.com/hanoi96international-gif/Aequitas/actions/runs/45189335566)):
  `Instanz 1: HTTP 403` bei `/backends`. Ursache (am Quelltext von qiskit-ibm-runtime 0.52.1 belegt): Der Host folgt
  der Region im CRN (`us-east` → `quantum.cloud.ibm.com`, `eu-de` → `eu-de.quantum.cloud.ibm.com`); Probe und App
  schickten immer an us-east. **PRs (offen):** Aequitas (Probe `api_basis`, Region im Bericht) und App
  (`apiBasis`, Suche übergeht unbekannte Regionen). Nach dem Merge Probe erneut starten (Freigabe `quantenhardware`).
- **#639 und App #112 gemergt.** Lauf 4 ([45207545850](https://github.com/hanoi96international-gif/Aequitas/actions/runs/45207545850)):
  Instanz liegt in **us-east**, `/backends` trotzdem **403** — die Region war nicht die Ursache (Änderung bleibt, sie
  entspricht qiskit). qiskit kam mit demselben Schlüssel am 22.11. durch (quanten-s-ausgabe 45050231784). Nächster
  Verdacht: `urllib` schickt `User-Agent: Python-urllib/3.13`, den vorgeschaltete Schutzsysteme oft mit 403 abweisen.
  **PR (offen):** eigene Kennung, Text und `server`-Kopf der Fehlerantwort im Bericht. Danach Lauf 5.
- **#640 gemergt. Probe Lauf 5 GRÜN** ([45213805068](https://github.com/hanoi96international-gif/Aequitas/actions/runs/45213805068),
  23.11. 16:14 UTC): `ibm_marrakesh`, Auftrag `dc26bvqnj2vs73dg7i0g`, **Körper der App angenommen**, COMPLETED,
  **einfache Ergebnisform** (`results[i].data.c.samples`), **0 Fehler bei 18 Treffern**. Ursache der 403 war die
  Kennung `Python-urllib` (einzige Änderung zwischen Lauf 4 und 5). App bekommt dieselbe feste Kennung
  (App-PR offen). **B4b-2 damit belegt.**
- **App #113 und #641 gemergt.** **B4b-3a gebaut (PRs offen, Zweig `claude/weiter-nach-uebergabe-zyl7c6`):** App
  `lib/quantenSPraeparieren.ts` (Werte mit Stellen-Bit, Shamir, Blätter, Bündel), Prüfvektor aus der App mit festem
  Zufall, Knoten öffnet genau diese Bündel (`quanten_s_praep_buendel_vektor_test.go`); 6 + 2 Mutationen rot.
  **App #115 und #643 gemergt (B4b-3b). B4b-3c gebaut:** App #116 (`bestaetigen()`, offen, CI grün) und Aequitas-PR
  (Knoten prüft den dritten Vektor, `quanten_s_praep_bestaetigen_vektor_test.go`); 9 + 4 Mutationen rot. Bausteine der
  Präparatorin damit vollständig. **Nächster Schritt B4b-4:** Ablauf und Oberfläche in der App.
  _Vorher:_ **App #114 und #642 gemergt. B4b-3b gebaut:** Stichprobe v2, Pakete für die Annahmestellen,
  `fuer_inhaberin`, Öffnung, unterschriebene Antwort (App), Knoten prüft den zweiten Vektor ganz
  (`quanten_s_praep_antwort_vektor_test.go`); 7 + 2 Mutationen rot. **Nächster Schritt B4b-3c:** Bestätigung nach
  der Wurzel (`bestaetigenAbschnitt`, `bestaetigungSUnterschreiben`), dann B4b-4 Ablauf/UI.
  B4b-4: Präparator-Seite (Schlüssel sicher im Gerät, Ablauf gelost → präparieren → Anteile über Briefkasten → öffnen).

**Stand 23.11. ~13:10 UTC, Sitzung „Weiter nach Übergabe“ (Zweig `claude/weiter-nach-uebergabe-r1zjrz`, alle vier Repos):**
- **Gemergt nach „Weiter“ (12:40 UTC):** Aequitas **#635** (971ab3ba; B4b-1 qiskit-Gegenprobe + B4b-2 IBM-REST-Probe)
  und Aequitas-App **#109** (236c9814; B4b-2 `lib/ibmQuantum.ts`). Kein offener PR mehr aus dieser Sitzung.
- **Probe Lauf 1 (45179139174, 13:02 UTC) abgebrochen:** `IBM_QUANTUM_INSTANCE`/`IBM_QUANTUM_BACKEND` sind im Repo
  nicht gesetzt (qiskit findet sie selbst). IBM wurde nicht erreicht; der Schlüssel kam an.
- **Offen, CI lief bei Übergabe (13:10 UTC):** Aequitas **#636** (Kopf 7fac971d: Probe findet Instanz über IBM Cloud
  Global Search und Gerät mit kürzester Schlange selbst; Selbsttest ohne Netz) und Aequitas-App **#110** (Kopf 205ab0f:
  `instanzenSuchen`, `geraeteListe`, `geraetWaehlen` in `lib/ibmQuantum.ts`; 1215 Tests, 14 Mutationen rot). Beide
  lokal grün. Merge nur nach „Weiter“.
- **Nach dem Merge:** Probe erneut starten (`mcp__github__actions_run_trigger`, `run_workflow`,
  `quanten-s-rest-probe.yml`, ref `main`) — der Betreiber hat gesagt „Mach du das“, er klickt nur die Freigabe von
  `quantenhardware` (Link zum Lauf schicken). Dann Logs/Artefakt lesen: angenommen? `ergebnis_form`? Fehler bei
  Treffern ≤ 10 %? Bei Ablehnung Grund lesen und App + Vektor anpassen.
- Geplanter Check-in 13:28 UTC (Probe auswerten) läuft noch; Abonnements auf #636 und App #110 aktiv.
- **IBM-Doku über die Websuche gelesen** (direkter Abruf aus der Sitzung gesperrt; nicht umgehen): OpenQASM-3-Text in
  `pubs` ist der dokumentierte Weg. Ergebnis ohne `support_qiskit` in der einfachen Form `results[i].data.c.samples`
  (Hex je Schuss); mit `support_qiskit: true` (Python-Client) die kodierte Form mit `__type__`-Hüllen. App und Probe
  lesen beide Formen streng; Prüfvektoren `ibm_ergebnis_vektor.json` (echt, RuntimeEncoder) und
  `ibm_ergebnis_einfach_vektor.json` (Form der Doku) in beiden Repos, gleiche Schüsse.
- **Nach dem Merge:** Betreiber startet `quanten-s-rest-probe.yml` (Actions, Umgebung `quantenhardware` freigeben;
  3 Schaltkreise × 5 Schüsse). Artefakt `ibm-rest-probe` lesen: `ergebnis_form`, Fehler bei Treffern (≤ 10 %).
  Wird der Auftrag abgewiesen, steht der Grund von IBM im Bericht → Körper in `auftragKoerper` anpassen, Vektor in
  beiden Repos neu, Probe wiederholen.
- **Danach:** B4b-3 Anteile, Merkle und Bestätigung in TS (Prüfvektoren aus dem Knoten); B4b-4 Präparator-Seite
  (Schlüssel sicher im Gerät speichern, Qubit-Auswahl, Ablauf gelost → präparieren → Anteile über Briefkasten → öffnen);
  App-Release erst, wenn Nutzer etwas tun können. Stichtag Weg B entscheidet der Betreiber; dann Pilot B5.
- **C1-Deploys zu #629–#634** warten weiter auf Freigabe der Umgebung `produktion` durch den Betreiber (Code schläft).
- **Werkzeuge in dieser Sitzung:** App-`npm ci` nur mit `npx -y npm@11 ci --ignore-scripts`; Postgres für realdb-Tests
  unter `/var/tmp/aeq-pgtest` (Port 5433, Start siehe frühere Abschnitte); nach Squash-Merge Zweig neu von main und
  `git merge -s ours` des alten Kopfs (Force-Push ist gesperrt, siehe „Arbeitsweise“).

**Stand 23.11. ~12:30 UTC (dieselbe Sitzung):**
- **#634 (B3 Briefkasten) gemergt** (6bbe85dd). Betreiber hat B4b **Weg 1** gewählt (alles im Handy, IBM-Schlüssel
  bleibt im Gerät).
- **App #108 offen (B4b-1, grün):** `lib/quantenSSchaltkreis.ts` (Schaltkreis eines Abschnitts in nativen Gattern als
  OpenQASM 3, Mehrheit), gegen qiskit geprüft (`forschung/quantengeld/app_schaltkreis_pruefen.py`). Merge nach Freigabe.
- **App #108 gemergt (6520f2c0).** Betreiber: „Weg 1 so umsetzen“.
- **B4b-2 gebaut:** App `lib/ibmQuantum.ts` (IBM direkt aus dem Handy, Form aus qiskit-ibm-runtime belegt, Ergebnis
  bitgenau wie RuntimeEncoder) + Aequitas `quanten-s-rest-probe.yml` / `ibm_rest_probe.py`: schickt GENAU den
  Auftrag der App an echte Hardware. **Nächster Schritt: Betreiber startet die Probe** (Umgebung `quantenhardware`);
  Ergebnis im Artefakt `ibm-rest-probe`. Wird der Auftrag abgewiesen: Grund lesen, Form anpassen.
- Danach B4b-2: Anteile, Merkle und Bestätigung in TS (Prüfvektoren aus dem Knoten), B4b-3: UI und Briefkasten.

**Stand 23.11. ~12:00 UTC (dieselbe Sitzung):**
- **#633 (B4a-Vektor) und App #107 (B4a) gemergt** (d980bf63 / 010bcbcc) nach „Weiter“.
- **B3 gebaut (PR von diesem Zweig): Briefkasten** `briefkasten.go` — ablegen (nur Menschen, unterschrieben),
  abholen/quittieren (nur Empfänger), alle Grenzen fest, 8 Tage Verfall, kein Konsens. Neuer öffentlicher Eingang:
  eigene Sicherheitsprüfung als PR-Kommentar vor dem Merge.
- **Nächster Schritt B4b:** App als Präparatorin, Teil 2 (gelost werden erkennen, Abschnitt präparieren mit
  IBM-Schlüssel nur im Gerät, Anteile über den Briefkasten verteilen, öffnen). Danach Stichtag (Betreiber) und Pilot B5.

**Stand 23.11. ~11:30 UTC (dieselbe Sitzung):**
- **#632 (B2d, Wächter Blockzeit) gemergt** (2b433761). Dabei behoben: db-tests 429 durch geteilte Ratenzähler
  zwischen Vier-Knoten-Tests (Test-Isolation, `neuesVierKnotenNetz` leert `ipBurst`).
- **B4a gebaut (PRs von diesem Zweig in Aequitas und Aequitas-App):** die App meldet/abmeldet sich als Präparatorin
  mit der Menschen-Wallet (`lib/quantenSPraeparator.ts`, Karte auf der Quantengeld-Seite, 12 Sprachen);
  Prüfvektor `testdata/quanten_s_praep_vektor.json` in beiden Repos. Wirkt erst mit Stichtag von Weg B.
- **Nächste Schritte:** B3 (Briefkasten bei den Knoten), dann B4b (präparieren auf dem Handy), Stichtag (Betreiber),
  Pilot B5. App-Release (1.30.3) erst, wenn es für Nutzer etwas zu tun gibt (Weg B schläft).

**Stand 23.11. ~08:30 UTC (dieselbe Sitzung):**
- **#631 (B2c, Pfand) gemergt** (bb89a8f8) nach „Weiter“. C1-Deploys zu #629–#631 warten auf `produktion` (Code schläft).
- **B2d gebaut: PR #632 (Wächter Blockzeit)**, Merge erst nach Freigabe; — `chain.neuester_block_zeit` in `/api/health/combined`
  (`blockzeit_waechter.go`, ohne Warten auf dag.mu), Wache rot bei > 300 s Rückstand gegen die eigene Uhr. Keine
  Konsensänderung. Wirkt erst nach einem C1-Deploy (vorher nur Hinweis).
- **Weg B ist damit fertig bis auf den Stichtag** — Entscheidung des Betreibers. Sinnvolle Reihenfolge: B4 (App als
  Präparatorin: melden, bestellen, losen, Abschnitt präparieren), B3 (Briefkasten), dann Stichtag und Pilot B5.

**Stand 23.11. ~07:00 UTC (dieselbe Sitzung):**
- **#630 (B2b) gemergt** (a5ceb51d) nach „Weiter“ des Betreibers. C1-Deploy wartet auf `produktion` (Code schläft).
- **B2c gebaut: PR #631 (Pfand je Bestellung)**, Sicherheitsprüfung als PR-Kommentar, Merge erst nach Freigabe; — max(1 AEQ, 10 % der bestellten Deckung), zurück bei
  der Ausgabe, verfällt ans Grundeinkommen (neue Art `quanten_w_s_bestellung_frist` oder beim nächsten Bestellen).
  Macht „Abbruch und neu bestellen“ unwirtschaftlich (≥ 3 D erwartete Kosten). 11 Mutationen rot.
- **Nächster Schritt B2d:** Wächter Blockzeit gegen echte Zeit (vorher klären, ob C1 bei Leerlauf leere Blöcke
  erzeugt, sonst Fehlalarme); danach Stichtag für Weg B — nur auf Entscheidung des Betreibers. Dann B3 (Briefkasten),
  B4 (App als Präparatorin), B5 (Pilot).

**Stand 23.11. ~01:00 UTC (dieselbe Sitzung):**
- **#629 (B2a) gemergt** (bfb25203) nach „Weiter“ des Betreibers. C1-Deploy dazu: Lauf nach dem Push auf main
  (wartet auf `produktion`; Code schläft, kein Eilbedarf).
- **B2b gebaut: PR #630** (Sicherheitsprüfung als PR-Kommentar; Merge erst nach Freigabe des Betreibers): `quanten_s_bestellung.go` — Bestellen (Abbild in der Bestellung, Buchzeit
  ≤ 120 s vor dem Block), Losen mit fester drand-Runde (Bestellzeit + 10 min), Ausgabe nur durch die Gelosten.
  11 Tests (auch echter Beacon), 19 Mutationen rot; Prägen mit bestelltem K gesperrt. **Befund:** Abbruch und neu bestellen (1 − (1 − p)^m), in
  `s_weg_b.py` 7b; gebremst durch eine Bestellung je Mensch und Frist. **Weg B bleibt schlafend bis B2c (Pfand).**
- Nächster Schritt **B2c**: Pfand je Bestellung, Wächter Blockzeit gegen drand, dann Stichtag (Betreiber).

**Stand 22.11. ~22:30 UTC, Sitzung „Weiter nach Übergabe“ (Zweig `claude/weiter-nach-uebergabe-r1zjrz`, alle vier Repos):**
- **Erledigt seit der letzten Übergabe (geprüft):** #627 gemergt (e9918877) und auf C1 (Deploy 45058105105 grün,
  der doppelte Handlauf 45058108805 abgebrochen). App **1.30.2 veröffentlicht** (Android 45074127310, iOS 45074539717,
  Tag `v1.30.2`). Zweige aufgeräumt: je Repo nur noch Hauptzweig, laufende Sitzungszweige und
  `claude/weiter-gehts-vm8979-kegel` (#340, Betreiber entscheidet); biometric-beta noch `dependabot/pip/matching-service/av-19.0.1`.
- **B2a gebaut: PR #629 (Register der Präparatoren)**, Sicherheitsprüfung als PR-Kommentar gepostet, CI grün (f5a04bf4), mergebar; Merge erst nach Freigabe des Betreibers; schlafend (`quantenSWegBAbUnix` = MaxInt64),
  `x/humanity/keeper/quanten_s_praeparatoren.go`, `DEZENTRAL.md` 18 „B2a“. Arten `quanten_w_s_praep_melden`/`_abmelden`
  (ohne Wallet = Aufräumen nach Umzug), Abbild zur Zeit T für B2b, `GET /api/quanten-w/praeparatoren`.
  9 Tests (auch echte DB), 13 Mutationen rot. Vor dem Merge: eigene Sicherheitsprüfung als PR-Kommentar (Konsens).
- **Nächster Schritt B2b** (eigener PR, danach Stichtag mit Deploy-Wächter): Bestellung Weg B mit Abbild in der
  Bestellung (Frist < `quantenSPraepNachlauf`), `_losen` mit drand, Ausgabe gegen das Los. Pfand als B2c.
- Offen beim Betreiber: Freigaberegel für Umgebung `produktion` in App, proof-server, biometric-beta; #340 (Kegel).

**Jetzt (21.11. ~18:00 UTC):**
- **C1 läuft mit #614** (Deploy [44909800768](https://github.com/hanoi96international-gif/Aequitas/actions/runs/44909800768),
  `produktion` freigegeben, grün 21.11. 17:27 UTC, Höhe steigt, keine Rücknahme). Der
  Nachweis von 3.3k war vorher gesichert (Artefakt 14709715416).
- **#615 gemergt (b47bb04c): R8, Basen y je Validator verschlüsselt** (`DEZENTRAL.md` 17 „R8“,
  `quanten_s_basen_chiffrat.go`): `quanten-s-inhaberin neu --verschluesseln adr=api,…`;
  Ausgeber reicht nur Chiffrate weiter (Vormerkung, Auftrag), Validator öffnet nach der
  Unterschrift des Ausgebers, unterschreibt den Hash, Inhaberin erkennt Tausch (BEFUND).
  Keine Kettenänderung; Änderung am Validator-Dienst → eigene Sicherheitsprüfung als
  PR-Kommentar (#615: nichts Ausnutzbares; Restrisiko „Chiffrat nicht an die
  Validatorenliste gebunden“ im selben PR geschlossen). 8 Tests, 22 Mutationen rot. Nach dem Merge: C1-Deploy (Dienst) bei
  Gelegenheit; wirkt erst, wenn ein Validator selbst misst (A5). Hauptnetz-Workflow
  (Weg `rollen`) nimmt weiter nur Klartext.
- **App #96 gemergt (a16b94b6): Bestellung mit verschlüsselten Basen** (Schalter beim
  Bestellen, Hash in der Antwort geprüft, 1068 Tests). **App #97: Version 1.29.0** (danach
  Builds APK/iOS, Freigabe `app-signatur`).
- **PR (dieser Stand): Prüfvektor R8 Go↔App** (`testdata/quanten_s_basen_vektor.json`, Go
  öffnet das App-Chiffrat) **und Website `/quanten`**: neuer Abschnitt „Getrennte Rollen
  und ein öffentlicher Nachweis“ (21.11., ibm_kingston, 0 Fehler bei 540; R8; ehrlich:
  ein Validator) in 12 Sprachen. Nach dem Merge: **ein** C1-Deploy (`produktion`) für #615
  und die Website; der Deploy-Lauf zu #615 ist damit überholt.
- **#616 gemergt (12f2567b).** C1-Deploy für #615 + #616: Lauf 44943089221 (wartet auf
  `produktion`); der Lauf zu #615 (44941819960) ist abgebrochen (überholt). App 1.29.0:
  Builds APK 44941892943 (Signieren mit `app-signatur`), iOS 44941895660; danach
  `release-apk.yml`/`release-ios.yml` mit Tag `v1.29.0`.
- **PR (dieser Stand): Node-Guides und Railway** – die 12 PDFs (`downloads/`) und
  `docs/aequitas-node-guide.pdf` neu aus `build/node_guide.py` (Mindestwerte aus
  `einrichten.sh`, Druck mit Chromium: `node build/node_guide_pdf.cjs`); alte Generatoren
  und `docs/VALIDATOR_RAILWAY.md` entfernt; README/Whitepaper auf C1 (netcup). Gleiches in
  App, biometric-beta und proof-server (Railway-Reste).
- **Zweige aufräumen (Sitzung „Weiter Übergabe“, Zweig `claude/weiter-uebergabe-1a9yql`, Stand 22.11. ~20:50 UTC):**
  - Betreiber: „Alles, was gebraucht wird, übernehmen und umsetzen, alles andere löschen.“ Durchsicht aller
    nicht gemergten Zweige: übernommen `docs/AUDIT_2026-11-14.md` und `docs/IRIS_PROTOTYP_EINKAUFSLISTE.md`;
    #609 und biometric Dependabot #100/#106/#107/#108 gemergt, #79/#98/#99/#101/#110 geschlossen. Alle übrigen
    nicht gemergten Zweige stehen je Repo in `.github/zweige-loeschen.txt` (Spitze + Name). **Bleibt:**
    `claude/weiter-gehts-vm8979-kegel` + #340 (Kegel, Konsens, HOCH 2 offen; Betreiber entscheidet).
  - Workflow `zweige-aufraeumen.yml` (alle vier Repos): löscht gemergte Zweige und mit `liste=true` die Liste;
    vorher Git-Bundle als Artefakt `zweige-sicherung` (90 Tage), gelöscht wird nur, was mit genau dieser Spitze
    im Bundle steckt; offene PRs und Zweige < 2 Tage bleiben.
  - **Stand:** In App, proof-server und biometric-beta sind die Listen-Zweige gelöscht (gesichert). Die gemergten
    Zweige stehen noch: Fehler `for-each-ref 'refs/remotes/origin/*'` traf keine Namen mit Schrägstrich, behoben
    (Präfix-Abgleich, Test mit `claude/tief/…`). Korrektur-PRs: App #104, proof-server #36 (beide grün),
    biometric-beta #128, Aequitas: dieser PR #625 (auch Liste und die zwei Dokumente).
  - **Nächste Schritte:** #625, #104, #36, #128 mergen (volle SHA), dann je Repo `zweige-aufraeumen.yml` mit
    `modus=loeschen`, `liste=true` (App: ref `aequitas-app`). Ergebnis mit `git ls-remote --heads origin | wc -l`
    prüfen. In App, proof-server, biometric-beta hat die Umgebung `produktion` keine Freigaberegel (Läufe ohne
    Freigabe) — Betreiber fragen, ob Required reviewers gesetzt werden sollen.
- **Stand 22.11. ~18:50 UTC — SITZUNGSENDE (Limit 95 %). Nächste Sitzung macht hier weiter:**
  1. **#627 (Aequitas) mergen**, sobald CI auf dem Kopf grün ist (enthält auch `quanten_s_los.go` +
     Vektor `testdata/quanten_s_los_vektor.json`, drand-Prüfung mit echtem Beacon Runde 1.000.000).
     Danach `deploy-c1.yml` starten, Betreiber gibt `produktion` frei. Prüfen: `/api/quanten-w/stand`
     antwortet, `/quanten` zeigt Abschnitt `qapp`.
  2. **App 1.30.2:** #105 und #106 gemergt (ffbf0b81). Builds laufen: APK 45056590596 (wartet auf
     Freigabe `app-signatur` durch den Betreiber), iOS 45056593213. Danach `release-apk.yml`
     (run_id 45056590596, Tag `v1.30.2`) und `release-ios.yml` starten, Links an den Betreiber.
  3. **B2 weiter (eigener PR NACH #627):** Register-Tx (melden/abmelden mit Zeit, nur IsHuman, ein Mensch
     ein Eintrag), Bestellung Weg B, `_losen` mit drand (`drandQuicknet.pruefen`, Rundenzeit ≥ Bestellzeit
     + Abstand), Los aus dem Stand ZUR Bestellung (`quantenSLos`), S-Ausgabe verlangt `Validatoren == Los`,
     Stichtag, Sicherheitsprüfung als PR-Kommentar. Pfand als B2b.
  4. Geplante Rückfragen (send_later) um 19:08 und 19:15 UTC sind gesetzt; sie prüfen Builds und #627.
- **Stand 22.11. ~18:45 UTC (diese Sitzung, Zweig `claude/cl-uebergabe-weitermachen-jdz5h7`) — NÄCHSTE SCHRITTE:**
  1. **#627 mergen**, sobald CI auf dem Kopf (`acbc63e8` oder neuer) grün ist; dann C1-Deploy
     (`deploy-c1.yml`, Freigabe `produktion`) starten und dem Betreiber den Link schicken. #627 enthält:
     Website `qapp` (12 Sprachen), `docs/QUANTENGELD_S_2026-11-22.md`, `/api/quanten-w/stand`
     (Sicherheitsprüfung als PR-Kommentar), Weg B B1 (`s_weg_b.py`, CI), drand-Prüfung
     (`drand_zufall.go`, noch nicht verdrahtet; echter quicknet-Beacon Runde 1.000.000 als Test grün;
     gnark-crypto direkt), Abmelde-Lücke im Los geschlossen.
  2. **App-Release** für #105 (Überblick W/S, klare Meldungen): Version erhöhen (1.30.2), Builds,
     Freigabe `app-signatur`, Links an den Betreiber.
  3. **B2 (Kette, eigener PR, Stichtag, eigene Sicherheitsprüfung):** Tx `quanten_w_s_praeparator_melden`/
     `_abmelden` (nur IsHuman-Konten, ein Mensch ein Eintrag, Meldezeit und Abmeldezeit im Register),
     Bestellung Weg B (K, v, t, Zeit), `_losen` mit drand-Runde (Zeit der Runde ≥ Bestellzeit + Abstand,
     `drandQuicknet.pruefen`), Los = v kleinste H(Zufall, K, Konto) aus dem Stand ZUR Bestellung,
     S-Ausgabe mit Bestellung verlangt `Validatoren == Los` (Präparatoren statt gebundener Validatoren),
     Pfand (B2b). Prüfvektor aus `s_weg_b.py` erzeugen (`--vektor`).
  4. Danach B3 (Briefkasten), B4 (App als Präparatorin), B5 (Pilot, 7 Menschen).
- **Stand 22.11. ~18:40 UTC (diese Sitzung):**
  - **Aequitas #627 offen:** Website `/quanten` Abschnitt `qapp` (erstes S über die App, 12 Sprachen),
    `docs/QUANTENGELD_S_2026-11-22.md` (dauerhafter Nachweis; beendete Token verschwinden nach ~8 Tagen
    aus dem Register), neuer Lese-Endpunkt `GET /api/quanten-w/stand` (Überblick, 15 s gecacht,
    lesenBegrenzt, 5 Mutationen rot). Sicherheitsprüfung als PR-Kommentar gepostet. Nach Merge:
    C1-Deploy (`produktion`), dann App zeigt die Karte.
  - **Aequitas-App #105 offen:** `beendetAbweisen` (Inhaberin + Annahmestelle: „bereits eingeloest“
    statt irreführender Meldungen) und Quantengeld-Seite mit Überblick W/S und Urteil je Token.
    Suite 1123 grün. Kommt mit dem nächsten App-Release (1.30.2 o. ä.).
  - **App #105 gemergt (ba03fc7d).** #627 abonniert; nach grünem CI mergen, dann C1-Deploy-Link an den Betreiber.
  - **Betreiber hat Weg B gewählt („Präparieren per App“).** B1 fertig auf diesem Zweig (in #627):
    `forschung/quantengeld/s_weg_b.py` (Selbsttest im CI, 8 Mutationen rot), `DEZENTRAL.md` 18 mit Zahlen
    und B2-Entwurf (Zufall für das Los aus drand, BLS-Prüfung in jedem Knoten mit gnark-crypto).
    **Nächster Schritt B2:** Kette (Präparatoren-Register mit Menschenbindung, drand-Los, Ausgabe gegen
    das Los, Pfand) mit Stichtag, Prüfvektor aus `s_weg_b.py`, eigene Sicherheitsprüfung.
- **Stand 22.11. ~17:55 UTC (diese Sitzung, Zweig `claude/cl-uebergabe-weitermachen-jdz5h7`):**
  - **#626 gemergt (690daf98): C1 aufräumen.** Prüflauf 45050955665: belegt 161 von 251 GB;
    48 anonyme unbenutzte Volumes 78,8 GB (Reste der dind-Prüfstände), 89 unbenutzte Images
    (~43,9 GB), Build-Cache ~10,7 GB; nichts Benanntes unbenutzt. Betreiber hat „Ja“ gesagt →
    **Löschlauf 45051960318 grün: belegt jetzt 14 GB von 251 GB (6 %)**, Images 7,3 GB, Volumes
    0,99 GB (nur benutzte), Build-Cache 0; „Knoten antwortet.“ Umzug muss nur noch ~1 GB Daten tragen.
  - **Erstes Quantengeld S Ende-zu-Ende:** Ausgabe quanten-s-ausgabe.yml 45050231784 grün
    (ibm_marrakesh, Mehrheit aus 5 Schüssen, Job dc1ifvlhdvas73bksj8g, 0/585 Fehler bei passender
    Basis), K = `ffb9ff3538bd51abaad2c303adc8f55a07aff983c2c366d456d6b93d114aad84`, n = 1104,
    Inhaberin 0x3797…47d9, Stellen 0x3066…42dc (C1) / 0x5abc…60b4 (Betreiber). App: abgeholt
    („angenommen“), an Stelle 1 gebunden + gewählt, Vorlage gescannt; **wartet auf Öffnung
    (Finalität) und Urteil (≤ 33 min)**. Danach Urteil „eingeloest“ prüfen
    (`/api/quanten-w/note?k=…`; aus dieser Umgebung blockt der Proxy aequitas.digital → Screenshot
    vom Betreiber). **ERLEDIGT 17:55 UTC: Urteil der Kette „eingeloest“, vorab selbst gerechnet „besteht“
    (0 Fehler bei 301 Treffern), Annahmestelle 0x5abc…60b4.** Erstes Quantengeld S ist damit Ende-zu-Ende
    ausgegeben, abgeholt und eingelöst. Nächster Test: dieselbe Vorlage erneut scannen → muss abgelehnt
    werden (Doppelausgabe). Fehlerbild-Artefakt fehlerbild-45050231784 noch ungelesen (Proxy blockt Download).
- **Stand 22.11. ~17:25 UTC (nur diese Sitzung arbeitet weiter, Zweig `claude/cl-uebergabe-weitermachen-jdz5h7`):**
  - **App 1.30.1 veröffentlicht** (Android release 45047533683; iOS release 45048474002 freigegeben).
  - **Beta-Stufe #624 auf C1** (Deploy 45044230412 grün).
  - **Auslastung C1 gemessen** (auslastung-c1.yml 45043076420, 60 min): alle Dienste zusammen
    **~1,8 GB RAM** (Postgres 1,2 GB, Vergleichsdienst 0,26 GB, Rest < 0,13 GB je Dienst), CPU im
    Mittel **0,04 Kerne**, Spitze je Dienst ≤ 0,1 Kern, Last-Spitze 3,7 (kurz). Nutzdaten klein
    (validator_pgdata 830 MB); auf C1 liegen 79 GB verwaiste anonyme Volumes und 44 GB alte
    Images (freigebbar) — der Umzug nimmt nur Volumes laufender Container mit.
    **Urteil:** 4 Kerne / 8 GB reichen mit viel Luft (RAM 4×, CPU > 50×). Offen bleibt nur die
    Geteiltheit der Kerne: nach Bestellung `neuer-c1-pruefen.yml` (Steal < 5 %, ≥ 20.000 Sig/s).
- **Stand 22.11. ~16:40 UTC, Sitzung „Weiter Übergabe“ (Zweig `claude/weiter-uebergabe-1a9yql`, alle vier Repos):**
  1. **App-Fehler getRandomBytes(1104) behoben: App #101 gemergt (cdedf15a)** (1.30.1, versionCode/buildNumber 67).
     `zufallInStuecken` in `lib/quantenSInhaberin.ts` zieht höchstens 1024 Byte je Aufruf, fail-closed.
     15 Tests, Gegenprobe 6 rot, Suite 1108 grün. Builds laufen: APK
     [45042698436](https://github.com/hanoi96international-gif/Aequitas-App/actions/runs/45042698436) (Signieren:
     Freigabe `app-signatur`), iOS [45042700994](https://github.com/hanoi96international-gif/Aequitas-App/actions/runs/45042700994).
     Danach `release-apk.yml` (run_id 45042698436, Tag `v1.30.1`) und `release-ios.yml`. iOS-Release 1.30.0 war erfolgreich (45037104268).
  2. **Beta-Stufe (42d881e) als PR auf diesem Zweig.** Die Schwelle wirkt nur lokal (Leistungsnachweis
     des eigenen Knotens, Kandidatenprobe beim Anmeldeknoten), sie ist kein Kettenzustand, also gibt es
     keine Spaltung beim Umstellen. Gegenprobe: Knoten oder einrichten.sh einzeln geändert → Test rot.
     Danach: eigene Sicherheitsprüfung als PR-Kommentar, Merge, C1-Deploy (`produktion`).
  3. Unverändert offen: Umzug-Messung (`auslastung-c1.yml`, Betreiber).
- **Stand 22.11. ~16:10 UTC (Sitzungsende) — NÄCHSTE SCHRITTE IN DIESER REIHENFOLGE:**
  1. **APP-FEHLER (dringend, vom Betreiber gemeldet, Screenshot):** Annahmestelle/Bestellung
     bricht ab mit `expo-crypto: getRandomBytes(1104) expected a valid number from range
     0...1024`. Ursache: `getRandomBytes` liefert höchstens 1024 Byte je Aufruf; die App fragt
     bei n = 1104 auf einmal. Fix in Aequitas-App: `u.zufall(n)` in Stücken ≤ 1024 ziehen
     (zentral in der Umgebung, `lib/quantenSInhaberin.ts` `zufall: (n) => getRandomBytes(n)`),
     Test mit n > 1024 (Mock, der > 1024 wirft), dann App 1.30.1 (versionCode/buildNumber 67),
     Build + Release (Freigaben `app-signatur`, Links an den Betreiber).
  2. **Beta-Stufe Validatoren:** Commit 42d881ea auf dem Zweig (lokal committet; prüfen, ob
     gepusht, sonst pushen), noch **kein PR**: Knoten `leistungsVorgabe` 4 Kerne / 20.000 Sig/s /
     5 ms, `einrichten.sh` 4 Kerne / 7500 MB / 40 GB + Steal-Prüfung (>5 % abgelehnt), neuer
     Test `leistungsnachweis_einrichten_test.go` (Knoten = einrichten.sh), Anleitung (12 PDFs neu),
     Website `ng-need-d` (12 Sprachen), `VALIDATOR_EINRICHTEN.md` mit Zusage (Erhöhung nur nach
     Messung, 3 Monate Vorlauf). Keeper-Suite grün. PR mit Sicherheit-Abschnitt + getrennte
     Sicherheitsprüfung (Leistungsprobe = Zulassung neuer Validatoren); danach C1-Deploy
     (Freigabe `produktion`, keine Frist). Wichtig für den Umzug: ohne diese Senkung wäre ein
     neuer C1 mit 4 Kernen nicht mehr „leiterfähig“.
  3. **Umzug C1 (23.12.):** Betreiber startet `auslastung-c1.yml` (dauer 3600) und schickt das
     Ergebnis; dann Servergröße empfehlen. Betreiber erwägt Contabo Cloud VPS Plus 4 (4 GETEILTE
     vCPU, 8 GB, 16,34 €): Steal mit `neuer-c1-pruefen.yml` prüfen; einrichten.sh lehnt > 5 % ab.
  4. iOS-Release 1.30.0 (run 45037104268) wartete auf `app-signatur` — prüfen.
  Arbeitsweise: Betreiber will Antworten auf **Deutsch** und zu jeder Freigabe den direkten Link.
- **App 1.30.0:** Android-Release v1.30.0 veröffentlicht; iOS-Release (run 45037104268) wartet auf `app-signatur`.
- **Stand 22.11. ~14:45 UTC: UMZUG C1 am 23.12.2026 auf kleineren Server (Betreiber).**
  Vorbereitet (PR offen): `docs/UMZUG_C1_2026-12-23.md` (Ablauf, Abnahme, Rückweg,
  Fehlerbilder); `c1-umzug.yml` (inventar/vorbereiten/probe/umziehen/zurueck/aufraeumen,
  age-verschlüsselt Box zu Box, nie zwei Knoten mit demselben Schlüssel);
  `auslastung-c1.yml` (Größe messen); `neuer-c1-pruefen.yml`; `scripts/c1_ziel_wechseln.py`
  + `lint_c1_ziel.py` (IP + Host-Schlüssel in einem Schritt). **#623 gemergt (1340a0fd).**
  Befund im CI behoben: Auspacken setzte / /var /var/lib auf 0700 (jetzt nur Manifest-Pfade,
  --no-overwrite-dir, Test prüft Rechte). Betreiber erwägt Contabo Cloud VPS Plus 4 (4 geteilte
  vCPU, 8 GB): erst messen; Steal-Zeit mit neuer-c1-pruefen.yml prüfen. Nächste Schritte des
  Betreibers: `auslastung-c1.yml` (dauer 3600) laufen lassen, danach Server wählen.
  Danach (offen): Beta-Mindeststufe für Validatoren (4 dedizierte Kerne, 8 GB, 40 GB,
  Erhöhung nur nach Messung und 3 Monaten Vorlauf) — vom Betreiber gewollt.
- **Stand 22.11. ~14:00 UTC:** **C1 hat #622** (Deploy 45024947456 ausgerollt 13:31 UTC, git 972468c).
  **App 1.30.0** (versionCode/buildNumber 66) gemergt (App #100, 1b53524); APK-Build
  [45028306511](https://github.com/hanoi96international-gif/Aequitas-App/actions/runs/45028306511) und
  iOS-Build laufen. Danach `release-apk.yml` (run_id, tag v1.30.0, Umgebung `app-signatur` ->
  Betreiber freigeben), dann `release-ios.yml`. Offen danach: erster IBM-Lauf (Fehlerbild),
  erster Token mit Urteil.
- **Stand 22.11. ~13:00 UTC:** Annahmestelle (Go-Werkzeug `quanten_s_ausgabe`) fragt Öffnung und
  Anteil-Pakete je Aufruf nur noch **einmal** (`quantenSHTTP.versuche = 1`); die Schleife in
  `quantenSStichprobeV2Laden` fragt nach und weicht sofort auf die Anteile aus. Vorher hielt ein toter
  Präparator die Stelle 8 Versuche (bis ~6 min) auf. Andere Anfragen unverändert 8, nie mehr.
  Die App fragte schon nur einmal (`oeffnungEinmal`). **#622 gemergt (972468c9)**; C1-Deploy
  [45024947456](https://github.com/hanoi96international-gif/Aequitas/actions/runs/45024947456) wartet auf `produktion` (keine Frist, kein Stichtag).
- **Stand 22.11. ~12:30 UTC:** **C1-Deploy 45016276994 erfolgreich** (freigegeben 12:22, ausgerollt
  12:23, alle Stichtag-Wächter grün, Höhe steigt). R10 (eindeutiges Urteil) gilt ab **13:00 UTC**.
  **Bestätigt (Betreiber, /api/status): `quanten_w.urteil_ab = 1795352400`, git_commit bd9a905.**
  Noch offen: erster Token mit `urteil`; erster Hauptnetz-Lauf
  `quanten-s-ausgabe.yml` liefert das erste Fehlerbild. Danach: Annahmestelle schneller auf Anteile,
  App 1.30.0.
- **Stand 22.11. ~11:00 UTC:** C1-Deploy 44997306685 (#620) **fehlgeschlagen**: erst 10:52 freigegeben,
  Wächter `quanten-urteil-nicht-verpasst.sh` lehnte Stichtag 09:30 korrekt ab (C1 läuft weiter ohne
  R10/Fehlerbild, schlafend). **Neuer Stichtag 22.11.2026 13:00 UTC = 1795352400** (**#621 gemergt, bd9a9055**).
  C1-Deploy [45016276994](https://github.com/hanoi96international-gif/Aequitas/actions/runs/45016276994): **bis 12:30 UTC** freigeben; danach `/api/status` -> `quanten_w.urteil_ab`.
  Wieder verpasst: neuen Stichtag wählen (nie rückwirkend).
- **Stand 22.11. ~07:35 UTC:** **#620 (R10 + Fehlerbild) gemergt (870cc66e), App #99 gemergt
  (47d10f46).** C1-Deploy [44997306685](https://github.com/hanoi96international-gif/Aequitas/actions/runs/44997306685)
  wartet auf `produktion` -- muss **vor 09:00 UTC** freigegeben sein (Stichtag 09:30 UTC).
  Danach: nach 09:30 `/api/status` -> `quanten_w.urteil_ab` prüfen; erster Token mit Urteil;
  erster Hauptnetz-Lauf `quanten-s-ausgabe.yml` liefert das erste Fehlerbild (HEUTE.md 3.3l).
  Neuer App-Build (1.30.0) für R9/R10 erst sinnvoll mit mehreren Validatoren bzw. nach dem Stichtag.
  Offen: Annahmestelle wechselt schneller zu den Anteilen (heute 8 Versuche je Aufruf).
- **Stand 22.11. ~07:10 UTC:** R10 und Fehlerbild fertig, Stichtag des eindeutigen Urteils
  **22.11.2026 09:30 UTC = 1795339800** (Betreiber: „sofort“). PR offen (siehe unten), danach
  Merge und C1-Deploy **vor 09:00 UTC** freigeben (Wächter: 30 min Vorlauf). Verpasst: neuen
  Stichtag wählen (nie rückwirkend). Mutationen 17/17 rot, Keeper-Suite grün auch mit aktiver Regel.
- **Stand 21.11. ~22:15 UTC (Sitzungslimit voll):**
  - **#619 (R9) gemergt (f3c4f01b).** C1-Deploy dafür startet durch den Merge -> Link an den
    Betreiber zur Freigabe `produktion`. **App #99** (R9 in der App) grün -> nach #619 mergen.
  - **IN ARBEIT, auf diesem Zweig committet (WIP, noch kein PR): R10 eindeutiges Urteil +
    Fehlerbild gegen die Kalibrierung.**
    - Urteil (Konsensregel, `x/humanity/keeper/quanten_w_urteil.go`): `Tote`-Einträge bekommen
      optional `urteil` (eingeloest/tot) und `ende`; Register `Enden`; `toteMerken` in W und S;
      Aufräumen ab dem späteren von Ausgabe und Ende; Ansicht zeigt `urteil`, lebende Token
      `urteil_eindeutig`; Werkzeug `quantenSUrteilLesen` (letzter Versuch nur mit Urteil der
      Kette). Status `quanten_w.urteil_ab`; Wächter `.github/neustart/quanten-urteil-nicht-verpasst.sh`
      + `scripts/test_quanten_urteil_nicht_verpasst.sh` (CI, deploy-c1). Tests
      `quanten_w_urteil_test.go` grün, Keeper-Suite grün.
    - **Betreiber will den Stichtag SOFORT:** `quantenWUrteilAbUnix` (heute MaxInt64 = schlafend)
      auf jetzt + Vorlauf setzen. Der Wächter verlangt beim Deploy >= 30 min Zukunft; CI + Merge +
      Deploy-CI dauern ~45 min -> z. B. Merge-Zeit + 75 min, als Zahl in Sekunden.
    - **Offen vor dem PR:** Mutationsprüfung des Urteils (Skript wurde abgebrochen; danach
      `delete(neu.Enden, k)` in `quantenWToteAufraeumen` wiederhergestellt -- Diff prüfen!),
      DEZENTRAL.md 17 „R10“ und HEUTE.md 3.3l schreiben, Sicherheitsprüfung als PR-Kommentar
      (Konsensänderung!), Vier-Knoten-Tests (`pg_ctlcluster 16 main start`).
    - App: als WIP-Commit auf dem Zweig von App #99 gepusht (vor dem Merge von #99 entscheiden:
      mit #99 mergen ist harmlos, solange die Kette schläft): `lib/quantenSStelle.ts` `urteilLesen`, letzter Versuch nur mit
      `urteil_eindeutig`; Tests in `quantenSStelle.test.ts` (43 grün).
    - Fehlerbild (`forschung/quantengeld/fehlerbild.py`, Selbsttest grün): beobachtete gegen
      erwartete Fehler je Schuss (Auslese + 1-Qubit-Gatter aus der Tageskalibrierung, Target),
      Lage je Qubit (LR), andere Basis fair und unabhängig. Nur Summen werden veröffentlicht.
      `hardware_ibm.py` misst je Stelle Qubit, Schüsse, Gatterfehler; `--fehlerbild DATEI`;
      Workflow `quanten-s-ausgabe.yml` lädt Artefakt `fehlerbild-<run>` hoch; CI ruft den
      Selbsttest. Lokal mit FakeMarrakesh dreimal „passt“ (8–10 Fehler, erwartet ~10,7).
    - Offen danach: Annahmestelle wechselt schneller zu den Anteilen (heute 8 Versuche je Aufruf
      an einen toten Knoten).
- **Stand 21.11. ~21:20 UTC (dieselbe Sitzung):**
  - **Ausgerollt und freigegeben:** C1-Deploy [44946689259](https://github.com/hanoi96international-gif/Aequitas/actions/runs/44946689259)
    grün (#615–#618 auf C1, auch der CGNAT-Fix der Kette). App 1.29.0 veröffentlicht
    (APK Release-Lauf 44947017301, iPhone 44947153941). Coordinator und Vergleichsdienst
    mit Image edc3d7a0 (biometric #125), Proof-Server mit 4f84295e (#33), alle drei grün.
  - **PRs offen: Aequitas #619 (R9) und App #99 (Annahmestelle aus Anteilen).**
    Sicherheitsprüfung als Kommentar in #619 (nichts Ausnutzbares). Alle 8
    Vier-Knoten-Quantentests lokal grün (597 s). Nach CI: #619 mergen, C1-Deploy
    (Freigabe-Link an den Betreiber), dann App #99 mergen (kein neuer Build nötig, bis
    es mehrere Validatoren gibt).
  - **Damals in Arbeit:** R9
    Öffnung aus t Anteilen (`quanten_s_anteil_oeffnung.go`, DEZENTRAL.md 17 R9). Pakete
    je Annahmestelle im Bündel, `GET /api/quanten-w/validator/anteil-oeffnung` und
    `/blaetter`, Ausweichweg in `quantenSStichprobeV2Laden` und `quantenSBlaetterHolen`.
    Keeper-Suite grün; neuer Vier-Knoten-Test `…RollenAusfallVorDemLaden_RealDB` lokal
    grün (Postgres 16 im Container: `pg_ctlcluster 16 main start`, Passwort postgres).
    Mutationen 18 von 20 rot (zwei doppelte Absicherungen). Offen: alle Vier-Knoten-Tests,
    PR, eigene Sicherheitsprüfung (Validator-Dienst, Netzwerk-Eingang), Merge, C1-Deploy.
    Danach: App-Annahmestelle (lib/quantenSStelle.ts) mit demselben Ausweichweg.
- **Stand 21.11. ~20:15 UTC, Sitzung „CL Übergabe weitermachen“ (Zweig
  `claude/cl-uebergabe-weitermachen-jdz5h7`):**
  - **Gemergt:** Aequitas #617 (a44d707e, Node-Guides, Railway raus), App #98 (12f2367b,
    Railway-Hosts nie), proof-server #33 (4f84295e: `RAILWAY_ENVIRONMENT` lockert weder
    `trust proxy` noch TLS der Datenbank), biometric-beta #125 (edc3d7a0: CGNAT
    100.64/10 nicht mehr als Proxy vertraut, Vergleichsdienst nimmt den LETZTEN
    XFF-Eintrag, Widerspruch prüft den Einhängepunkt statt Railway-Variablen,
    railway.json weg, DEPLOY/DSGVO auf Stand). Sicherheitsprüfung je als PR-Kommentar.
    Damit sind die Railway-Reste unten erledigt.
  - **Freigaben beim Betreiber (Links immer direkt schicken, Wunsch des Betreibers):**
    C1-Deploy jetzt Lauf [44945069368](https://github.com/hanoi96international-gif/Aequitas/actions/runs/44945069368)
    (#615+#616+#617; ersetzt 44943089221). APK-Signatur
    [44941892943](https://github.com/hanoi96international-gif/Aequitas-App/actions/runs/44941892943),
    danach `release-apk.yml`/`release-ios.yml` (iOS-run_id 44941895660) mit Tag `v1.29.0`.
  - Coordinator/Vergleichsdienst (#125) und Proof-Server (#33) wirken erst nach einem
    Ausrollen über die `bio-*.yml`-Workflows bzw. den Proof-Server-Weg (Freigabe).
  - **Offen (eigener PR mit Sicherheitsprüfung):** Die Kette vertraut CGNAT noch
    (`x/humanity/keeper/register.go`, `clientIP()`/`isPrivateOrLoopback()`), gleiche
    Begründung wie #125.
- **Stand 21.11. ~20:30 UTC (Sitzungslimit nahe) – offen:**
  - **Aequitas #617** (Node-Guides neu, Railway raus): CI abwarten, mergen.
  - **App #98** (Railway-Hosts nie verwenden, ENDPOINTS.md): CI abwarten, mergen.
    Danach ggf. App 1.29.1 (nur wenn gewünscht; Laufzeit-Schutz wirkt erst mit neuem Build).
  - **Freigaben beim Betreiber:** C1-Deploy 44943089221 (`produktion`, #615+#616);
    APK-Signatur in 44941892943 (`app-signatur`); danach `release-apk.yml` und
    `release-ios.yml` (run_id iOS 44941895660) mit Tag `v1.29.0`.
  - **Railway-Reste noch nicht bearbeitet:**
    - aequitas-biometric-beta (Zweig `claude/admiring-bohr-ob0u0p` lokal, nichts
      committet): `railway.json` + `matching-service/railway.json` löschen,
      `.gitignore` Railway-Zeilen, `DEPLOY.md` Abschnitt „Auf Railway“ auf Server/C1
      umschreiben, `render.yaml`/Dockerfile/`build-and-publish-image.yml`-Kommentare;
      Code: `widerspruch.py` (Railway-Dauerhaftigkeitszweig), CGNAT `100.64.0.0/10`
      als vertrauter Proxy in `mengengrenze.py` und `matching-service/app/main.py`
      entfernen (Härtung, mit Missbrauchstest), `test_quorum_fails_closed.py`-URL;
      DSGVO-Unterlagen (`docs/dsgvo/*`, `DATENSCHUTZ_PHASE2.md`, `BEZEUGUNGS_QUORUM.md`)
      auf Stand: Railway entfallen seit 14.09.2026, nichts Neues erfinden.
      Vorbestehend rot auf main: `coordinator/tests/test_zerlegung_sandbox.py` (3 Tests),
      unabhängig von Railway – prüfen.
    - aequitas-proof-server: `RAILWAY_ENVIRONMENT`-Zweige in `server.js` (trust proxy,
      Dev/Prod-Wächter) und `bio_store.js` (TLS-Ausnahme) entfernen, Tests in
      `test/startup_guard.test.js` anpassen, README.
  - **Beantwortet:** Validator-Hardware (8 dedizierte Kerne, 16 GB, 60 GB NVMe, 20–40 €/Monat,
    IBM nur fürs Quantengeld zusätzlich); Railway reicht nicht als zweiter Validator
    (zweiter Mensch nötig, Leistung/Ports/root fehlen).
- **Danach (Reihenfolge):** Öffnung aus t
  Anteilen (Verfügbarkeit); Urteil eindeutig (eingelöst/tot); Fehlerbild gegen die
  Kalibrierung.

**Davor (20.11. ~14:00 UTC), Auftrag: „Baue die neue App / Nimm alles vor was du selber bauen
kannst / Abschnitt 5 (heute weltweit unmöglich) so gut wie möglich umsetzen“:**
- **App 1.26.0:** App #90 gemergt (a437f714, nur Version). Builds gestartet: APK
  [44748661869](https://github.com/hanoi96international-gif/Aequitas-App/actions/runs/44748661869)
  (Signieren wartet auf Freigabe `app-signatur`), iOS
  [44748666661](https://github.com/hanoi96international-gif/Aequitas-App/actions/runs/44748666661)
  (grün). Danach `release-apk.yml` (run_id 44748661869, Tag `v1.26.0`), dann
  `release-ios.yml` (run_id 44748666661, Tag `v1.26.0`), beide mit Freigabe `app-signatur`.
- **Anleitung: erster Hauptnetz-Lauf mit getrennten Rollen (die App als Inhaberin)** –
  braucht C1 mit #608 und #611 sowie App 1.27.0:
  1. App → Quanten-Token → Bestellen: n = 1104, v = 1, Stelle 0 „C1 eintragen“, Stelle 1
     „Mein Konto eintragen“ → Bestellung anlegen → Kopieren.
  2. Workflow `quanten-s-ausgabe.yml`: modus `ibm`, weg `rollen`, toleranz `2`,
     bestellung = der kopierte Text → Freigaben `quantenhardware`, `produktion`.
  3. Zusammenfassung des Laufs: K und Validatoren-Zeile → App → Abholen (oder
     „C1 eintragen“).
  4. App → Einlösen an Stelle 0 (C1) → QR-Code. Den Text des QR-Codes (z. B. per
     Bildschirmfoto und Texterkennung) in `quanten-s-annahme.yml` (Eingabe `vorlage`) →
     Freigabe `produktion` → Urteil, Nachweis (Artefakt).
  - Alternativ Stelle 1 (eigenes Konto): ein zweites Gerät mit der App öffnet
    „Annahmestelle“ unter demselben Konto und scannt den QR-Code.
- **#611 gemergt (62da2c5a): R7, Nachweis nach dem Ende** (Sicherheitsprüfung als
  PR-Kommentar, nichts Ausnutzbares; zwei Härtungen umgesetzt). C1-Deploy dafür wartet auf
  `produktion`. App #93 („Nachweis prüfen“) offen, danach App 1.28.0.
- **Damals: R7, Nachweis nach dem Ende** (`DEZENTRAL.md` 17 „R7“, `HEUTE.md`
  Abschnitt 2): Ist ein Token eingelöst oder tot und das Ende final, legt jeder Validator
  seinen Abschnitt offen (`/api/quanten-w/validator/nachweis`); `quanten-s-nachweis`
  rechnet nach, `quanten-s-annahme --nachweis-warten` prüft nach dem Einlösen,
  `quanten-s-annahme.yml` legt den Nachweis als Artefakt ab. Vier echte Knoten grün
  (alle 7 Vier-Knoten-Quantentests 357 s), 16 Mutationen rot. Braucht C1-Deploy.
- **#610 gemergt (c6ad8a9b): Prüfvektor Annahmestelle (R6).** App #91 und #92 (1.27.0)
  gemergt; Builds APK 44783544816 / iOS 44783551300, danach Freigaben `app-signatur`.
- **#608 gemergt (038df902): R5** (siehe unten). **C1 läuft mit #608** (Deploy
  [44782879350](https://github.com/hanoi96international-gif/Aequitas/actions/runs/44782879350),
  grün 20.11. ~18:20 UTC). Sicherheitsprüfung als PR-Kommentar; daraus die
  Härtung: der Knoten legt die geöffnete Messung selbst ab (root fasst das
  Messverzeichnis nicht an).
- **App 1.26.0 veröffentlicht** (APK und iPhone). **App 1.27.0** (Annahmestelle): APK
  und iPhone veröffentlicht (20.11. ~19:00 UTC). **App 1.28.0** (Nachweis prüfen, App #93/#94): APK veröffentlicht
  (20.11. 19:57 UTC); iPhone (`release-ios.yml`, run_id 44797392243) wartet auf `app-signatur`.
- **C1 läuft mit #611** (Deploy [44795136352](https://github.com/hanoi96international-gif/Aequitas/actions/runs/44795136352),
  grün): Nachweis nach dem Ende ist im Hauptnetz.
- **Nächster Schritt des Betreibers:** erster Hauptnetz-Lauf mit getrennten Rollen (Anleitung
  unten), danach auswerten und in `HEUTE.md` dokumentieren (wie 3.3i).
- **App 1.28.1** (Fix „Mein Konto eintragen“ ohne eigene Wallet, Fehler als Fenster; App #95
  gemergt): APK signiert und veröffentlicht (Release `v1.28.1`, 21.11. 11:04 UTC, Run
  44897252646). iPhone veröffentlicht (`release-ios.yml`, Run
  [44898168375](https://github.com/hanoi96international-gif/Aequitas-App/actions/runs/44898168375),
  grün 21.11. 12:28 UTC).
- **Erster öffentlicher Nachweis im Hauptnetz: gelaufen** (`HEUTE.md` 3.3k; Run
  [44904131085](https://github.com/hanoi96international-gif/Aequitas/actions/runs/44904131085),
  21.11. 12:29–12:51 UTC, IBM `ibm_kingston`, Job `dc0otnthdvas73bjqts0`): Token
  `a5acd86829f9b42e88e1f53c537e20f364bdc498f9e62919fc7fdfd5b161ab0f` eingelöst,
  Doppelvorlage abgewiesen, Nachweis: Präparation ergibt Wurzel und Proben der Ausgabe,
  0 Fehler bei 540 Treffern (an Stelle 0 bei 283). Wurzel
  `20aebc24f11eb6c595f733c149ea0e80a6085f5da03a889b8f85af63a933f77c`, Proben
  `167c8af901ba1dd1d84a1319b436e29c49e21c5f988a76ce7aa2de76cddafe2c,132c68ba827d1f81cda9e4f18c702d69201aa070af6a37ef1d67009489a5b254`.
  - **Panne:** Schritt „Nachweis holen“ brach ab (`[RPC] ⚠ AEQUITAS_RPC_QUIET_TX=1` vor dem
    JSON, weil die Warnung auf stdout ging). **#613 gemergt (5cc29a46): stdout rein** – Warnung nach
    stderr, Test mit der Umgebung von C1, Workflows lesen JSON ab `{`, neuer Workflow
    `quanten-s-nachweis.yml` (holt, rechnet nach, Artefakt; ohne Schlüssel/Freigabe).
  - **Reihenfolge nach dem Merge:** ZUERST `quanten-s-nachweis.yml` mit K, Wurzel, Proben
    (oben) laufen lassen – der Nachweis liegt auf C1 nur im Speicher. ERST DANACH den
    C1-Deploy (`produktion`) freigeben; der Neustart löscht ihn.
  - `quanten-s-nachweis.yml` für diesen Token gestartet (Run
    [44908263239](https://github.com/hanoi96international-gif/Aequitas/actions/runs/44908263239)).
    Grün, Artefakt `nachweis-a5acd868…` (ID 14708432454, 90 Tage): Roh und Bericht, 0 Fehler
    bei 540 Treffern, an Stelle 0 bei 283, gegen Wurzel und Proben der Ausgabe. **Aber:** der
    Satz in der Zusammenfassung („nicht gegen die Ausgabe geprüft“) war falsch – der Workflow
    fragte `wurzel_gegen == "angegeben"`, der Prüfer setzt bei angegebener Wurzel aber
    `"kette"` (ein veralteter Kommentar nannte „angegeben“). **#614 gemergt (266eca23):**
    Workflow fragt `"kette"`, Kommentar richtig. Zweiter Lauf von `quanten-s-nachweis.yml`
    ([44909811057](https://github.com/hanoi96international-gif/Aequitas/actions/runs/44909811057),
    grün, Artefakt-ID 14709715416 bis 19.02.2027). **Nachweis gesichert.**
  - C1-Deploy: Lauf zu #613 (44908253368) abgebrochen (überholt), Lauf zu #614
    [44909800768](https://github.com/hanoi96international-gif/Aequitas/actions/runs/44909800768)
    enthält beides und wartet nach dem CI auf `produktion`.
  - CI zu #613: `db-tests` im Push-Lauf 44907012291 rot
    (`TestVierKnoten_RealDB/SnapshotResyncNachLoeschung`: nach 90 s keine Einigkeit, Knoten 2
    nach dem Snapshot mit fehlenden Eltern), im PR-Lauf 44907054179 mit demselben Stand grün.
    Wackler, unabhängig von #613; beobachten, wenn er wiederkommt.
- **C1 läuft mit #612** (Deploy [44882966225](https://github.com/hanoi96international-gif/Aequitas/actions/runs/44882966225),
  grün 21.11. 11:04 UTC, C1 lebt, Höhe steigt, keine Rücknahme). Damit ist der nächste Schritt
  des Betreibers möglich: `quanten-s-ausgabe.yml` (modus `ibm`, weg `abschnitte-v2`) →
  erster öffentlicher Nachweis im Hauptnetz; Ergebnis danach in `HEUTE.md` auswerten.
- **#612 gemergt (4b252ab5): Nachweis auch im Weg `abschnitte-v2`** (`--nachweis-warten 20m` im
  C1-Skript, Zusammenfassung und Artefakt im Workflow). Nach Merge und C1-Deploy erzeugt
  ein Lauf `quanten-s-ausgabe.yml` (modus `ibm`, weg `abschnitte-v2`) den ersten
  öffentlichen Nachweis im Hauptnetz – ohne App.
- **Lehre:** vor jedem Push die GANZE Paket-Suite laufen lassen (`go test ./x/humanity/keeper/`),
  nicht nur `-run`-Filter: `TestSperre_ImmerMitDefer` fand in #611 eine Sperre ohne `defer`.
- **App #91 offen: die App als Annahmestelle (R6)** (`lib/quantenSStelle.ts`, Karte
  „Annahmestelle“, „C1 eintragen“, „Mein Konto eintragen“; 1040 App-Tests). **PR (dieser
  Stand): Prüfvektor dafür** (`quanten_s_stelle_vektor_test.go`, `DEZENTRAL.md` 17 „R6“).
  Danach App 1.27.0 bauen.
- **Damals: R5, getrennte Rollen im Hauptnetz, Messung versiegelt**
  (`DEZENTRAL.md` 17 „R5“): Weg `rollen` (Bestellung aus der App als Eingabe),
  `quanten-s-annahme.yml` (C1 löst als Annahmestelle ein), `s_versiegeln.py` +
  `aequitasd quanten-s-messung-oeffnen` (Messung nur als Chiffrat durch GitHub). Braucht
  nach dem Merge den C1-Deploy (neuer Befehl).
- **Aufgabenliste danach** (in dieser Reihenfolge): App: C1 als Stelle übernehmen, eigenes
  Konto als Stelle, Annahmestelle mit QR-Leser in der App; Hardware-Beleg nach dem Einlösen
  (Messprotokoll offenlegen, gegen die Wurzel auf der Kette prüfbar, Fehlerbild gegen die
  Kalibrierung); Basen y je Validator verschlüsseln; Öffnung aus t Anteilen; Urteil
  eindeutig (eingelöst/tot).

**Zuletzt (Sitzung „Weiter“, 20.11. ~10:00 UTC):**
- **#598 gemergt (90e0e622): Pilot mit Stichprobe v2 grün** (`HEUTE.md` 3.3h, `DEZENTRAL.md` 16
  Schritt 5). Eingabe `stichprobe_v2`, Beobachter im Vier-Knoten-Test liest im Register jedes
  Knotens `probe_art` und die nachgerechneten Salze nach. Läufe
  [44564851989](https://github.com/hanoi96international-gif/Aequitas/actions/runs/44564851989) und
  [44568310804](https://github.com/hanoi96international-gif/Aequitas/actions/runs/44568310804)
  grün (beide Tests, auch mit Ausfall; Lauf 2: „probe_art 2, 4 Salze“ auf der Kette).
  Gegenprobe (Werkzeug im alten Weg bei verlangtem v2) rot. Am Knoten ändert sich nichts
  (nur Test, Workflow, Doku).
- **C1 läuft mit #602 (a6f4674, Deploy #108, 20.11. 06:58 UTC), davor #599 (cb3b494): Stichtag der Stichprobe v2 ausgerollt.** Deploy #107
  [44584732345](https://github.com/hanoi96international-gif/Aequitas/actions/runs/44584732345)
  freigegeben 18:33 UTC, grün (Höhe 348716 → 348746). Wächter-Zeile: „Stichtag Stichprobe v2:
  Repo 1795116600, laufend 9223372036854775807, jetzt 1795113226 – neuer Stichtag liegt in
  der Zukunft – ausrollen erlaubt“. **Scharf ab 19.11.2026 19:30 UTC (Blockzeit).**
  Freigabe des Betreibers 19.11. ~17:50 UTC: „Stichtag heute so schnell wie möglich“
  (#599 gemergt, cb3b4948, mit Sicherheit und eigener Prüfung).
  - **Belegt scharf:** Wache-Lauf [44601606565](https://github.com/hanoi96international-gif/Aequitas/actions/runs/44601606565)
    (19:45:58 UTC, grün): „Quantengeld ab 1794934800 (aktiv), probe_v2_ab 1795116600
    (aktiv)“. Seit **#600 (fa17e401)** gibt die Wache beide Stichtage als Hinweis aus.
    Aus der Sandbox ist `/api/status` von C1 nicht erreichbar (Netzsperre).
  - Die Wache läuft trotz `*/10` nur alle paar Stunden (GitHub drosselt). Für einen
    Beleg sofort: `wache.yml` per `workflow_dispatch` starten (nur lesend, keine Freigabe).
  - Doku zur Freischaltung: `HEUTE.md` 3.3h und 4, `DEZENTRAL.md` 16 Schritt 6,
    Prüfauftrag S 2 (**#601 gemergt, c9a964dd**).
  - **Nächste Schritte:**
    - ~~Erster Hauptnetz-Token mit `--stichprobe-v2`~~ – erledigt 20.11. (oben). **Vorbereitet, #602 gemergt
      (a6f46747, `DEZENTRAL.md` 16 Schritt 7):** Messverzeichnis auf C1 beim Deploy,
      `quanten-s-ausgabe.yml` mit `weg = abschnitte-v2`, k = 552 bei 2 %. Reihenfolge:
      PR mergen → C1-Deploy (Freigabe `produktion`, legt Verzeichnis und override an;
      im Protokoll `AEQUITAS_QS_MESSQUELLE=/data/quanten`) → Workflow mit `modus = ibm`,
      `weg = abschnitte-v2` (Freigaben `quantenhardware` und `produktion`).
      **C1-Deploy #108 grün** ([44611475140](https://github.com/hanoi96international-gif/Aequitas/actions/runs/44611475140),
      freigegeben 20.11. 06:56 UTC): „Messverzeichnis /srv/aequitas-quanten (10001, 0700) und
      docker-compose.override.yml aus docker-compose.quanten.yml“, im Knoten
      `AEQUITAS_QS_MESSQUELLE=/data/quanten`, C1 nimmt an, Höhe 393266 → 393296.
      **ERSTER TOKEN MIT STICHPROBE V2 IM HAUPTNETZ: GRÜN** (20.11. 09:00–09:16 UTC,
      [44691759501](https://github.com/hanoi96international-gif/Aequitas/actions/runs/44691759501)):
      `ibm_kingston`, Job `dbvvuols2omc7388hnu0`, 1.104 Qubits, Fehler 0/548 (ein Schuss 1/548);
      K = `1a1e0800…6f23edd5`, Deckung 1 AEQ; Stichproben 5m02s nach der Wahl (Finalität);
      Doppelvorlage an Stelle 0 abgewiesen, ehrliche Vorlage an C1 eingelöst, 15m21s.
      Dokumentiert in `HEUTE.md` 3.3i und `DEZENTRAL.md` 16 Schritt 7 (**#603 gemergt, c8b79f9b**).
      Probelauf im Rauschmodell grün: [44605960500](https://github.com/hanoi96international-gif/Aequitas/actions/runs/44605960500).
    - **#604 gemergt (b0b8cb17, 20.11. 10:38 UTC):** Token-Ansicht (`/api/quanten-w/note`)
      nennt `probe_art: 2` bei v2-Tokens (bisherige ohne Feld); Kurzfassungen `HEUTE.md` und
      `DEZENTRAL.md` 1 auf Stand 20.11. **C1-Deploy wartet auf Freigabe `produktion`:**
      [44720986652](https://github.com/hanoi96international-gif/Aequitas/actions/runs/44720986652).
      App-Anzeige („Stichprobe erst nach der Bindung“) gemergt (App #87, 1b0de09c).
    - **Jetzt (Auftrag 20.11.: „Dezentrales Quantengeld muss komplett implementiert werden“):**
      **PR (dieser Stand): getrennte Rollen R1–R3** (`DEZENTRAL.md` 17, `HEUTE.md` 3.3j).
      - Neu: `quanten_s_rollen.go`; Befehle `quanten-s-inhaberin neu|annehmen|einloesen`,
        `quanten-s-annahme`, `quanten-s-ausgabe --fuer-inhaberin`.
      - Ansicht `/api/quanten-w/note`: zusätzlich `wurzel`, `proben`, `d` (nach der
        Bindung), `c` (nach der Wahl). Kein Konsens geändert.
      - Werkzeug in Schritte zerlegt (`quantenSRunde`, `quantenSAusgabeEinreichen`,
        `quantenSBinden`/`Waehlen`, `quantenSAnmeldenUrteil`,
        `quantenSStichprobeV2Laden` je Stelle); bisherige Tests unverändert grün.
      - **#605 gemergt (a90b5386, 20.11. ~12:00 UTC).** Belege: 15 Tests, 24/24 Mutationen rot, `-race` grün. Vier Knoten lokal grün
        (`TestVierKnotenQuantenSRollen(Ausfall)_RealDB`, 51 s / 62 s); die bisherigen
        Vier-Knoten-Wege ebenfalls.
      - Pilot-Workflow: Eingabe `rollen = ja` (mit `abschnitte`, `stichprobe_v2 = ja`).
      - **Pilot `rollen = ja` auf GitHub grün:** [44728392142](https://github.com/hanoi96international-gif/Aequitas/actions/runs/44728392142)
        (k = 1.760, Toleranz 2 %, beide Tests; `DEZENTRAL.md` 17). **C1-Deploy (Ansicht)
        wartet auf Freigabe `produktion`** (deploy-c1.yml nach dem Merge).
      - **R4a – #606 gemergt (7dcfe2e7, 20.11. ~12:40 UTC)** (Aufgabe #29, `DEZENTRAL.md` 17 „R4a“; 33/33 Mutationen rot,
        vier Knoten lokal grün, Vorlage 486 Byte): Endpunkt `GET /api/quanten-w/validator/fuer-inhaberin?k=`
        (öffentlich, nur lesend, erst wenn der Token auf der Kette steht, nur v2),
        `quanten-s-inhaberin abholen --k` (ohne Paket des Ausgebers), Vorlage ohne Blätter
        (Stelle holt und prüft sie selbst). Pilot [44734484196](https://github.com/hanoi96international-gif/Aequitas/actions/runs/44734484196)
        grün (Vorlage 3.750 statt 239.603 Byte bei n = 3.520).
      - **R4b – #607 gemergt (f98828e6): Prüfvektor für die App** (`quanten_s_inhaberin_vektor_test.go`,
        `testdata/quanten_s_inhaberin_vektor.json`; neu schreiben mit
        `AEQUITAS_VEKTOR_SCHREIBEN=1 go test -run TestQuantenSInhaberinVektor`, danach nach
        `Aequitas-App/lib/__tests__/vektoren/` kopieren).
        - **App #88 gemergt (116763fa):** `lib/quantenS.ts` (Rechnung, 15 Fälle gegen den Vektor,
          11 Mutationen rot, kanonische Unterschrift mit s ≤ N/2) und `lib/quantenSInhaberin.ts`
          (Ablauf neu/abholen/einloesen/vergessen; 10 Fälle gegen Schein-Kette und
          Schein-Validatoren aus dem Vektor, 12 Mutationen rot). Neue Abhängigkeit
          `@noble/ciphers` 2.4.0 exakt (nur AES-CTR; mit **npm 11** installiert wie im CI, npm 10
          hätte WalletConnect-Abhängigkeiten umgehängt). 1002 App-Tests, tsc grün.
        - `docs.expo.dev` ist aus dieser Umgebung gesperrt: API aus den Typen der installierten
          v54-Pakete (expo-crypto `getRandomBytes(n): Uint8Array`, SecureStore-Wert ≤ 2048 Byte).
        - **App #89 gemergt (ba77ee5b): Teil 2b, Bildschirm** `app/quanten-token.tsx` (Bestellung
          als QR/kopieren, K und Validatoren, Stelle wählen, Vorlage **nur als QR**, keine
          Zwischenablage), 29 Texte in 12 Sprachen, 5 Bildschirm-Tests, 1010 App-Tests grün.
          Noch in keinem Build (build-apk/release-apk nur von Hand).
      - **CI: db-tests, Gruppe `realdb`, an der 10-Minuten-Grenze** (Push-Lauf 44737311991 rot:
        Abbruch in `TestVierKnoten_RealDB` nach 600 s; die zwei neuen Rollen-Läufe kosten ~2 min).
        In diesem PR: eigene Gruppe `quanten` für die 7 Vier-Knoten-Quantentests (eigene DB,
        eigene 10-Minuten-Grenze); geprüft, dass genau dieselben 282 Tests laufen. Kein Test
        abgeschwächt oder übersprungen. Mit #607 gemergt; Push- und PR-Lauf grün.
      - **C1 läuft mit #606 (7dcfe2e7):** Deploy
        [44737199569](https://github.com/hanoi96international-gif/Aequitas/actions/runs/44737199569)
        grün (20.11. 13:10 UTC; enthält #604/#605/#606: Ansicht mit `probe_art`, `wurzel`,
        `proben`, `d`, `c`; Endpunkt `fuer-inhaberin`). #607 änderte den Knoten nicht.
      - **Danach:** Hauptnetz-Lauf mit getrennten Rollen (Workflow, IBM-Freigabe);
        QR-Leser für die Annahmestelle; Öffnung aus Anteilen (Verfügbarkeit); y je
        Validator verschlüsseln.
      - Lokale Postgres für RealDB-Tests: `pg_ctlcluster 16 main start`, Datenbank
        `aeq_pilot`, `DATABASE_URL=postgres://postgres:postgres@localhost:5432/aeq_pilot?sslmode=disable`,
        `AEQUITAS_TPS_BENCH=1`. Vorher `df -h /`; der Go-Cache wuchs bei Mutationen auf
        26 GB (`go clean -cache`).
    - Der zweite Mensch als Validator (Rollen trennen, A5).
    - Ein Gutachter (Prüfauftrag S 2).
- Davor: #597 gemergt (d079bf34, Werkzeug im v2-Weg, 14 Mutationen rot).

**Davor (19.11. ~09:45 UTC):**
- **C1 läuft mit #592** (Deploy #102 [44476883826](https://github.com/hanoi96international-gif/Aequitas/actions/runs/44476883826), grün).
- **#593 gemergt (702f4490): Befund 5i** (`DEZENTRAL.md` 16, Prüfauftrag S 2 und S 8).
  - Eine Annahmestelle, die mit der Inhaberin zusammenarbeitet, lässt sie an beiden
    Stellen durchkommen. Belegt in `s_kette.py` 5i, mit Gegenprobe.
  - Heute ohne Gefahr: Das Werkzeug war in allen Läufen alle Rollen zugleich.
  - Vor einer Ausgabe an Dritte: Rollen trennen, die beiden Stellen müssen einander
    vertrauen.
  - Ausweg spezifiziert in `s_kette.py` 5j (8 Mutationen rot): Stichprobe erst nach der
    Bindung (gesalzener Teil-Hash und Zählung je Abschnitt beim Validator, Öffnung erst
    nach Bindung und Wahl, Kette rechnet `probe_hash_v2` nach).
  - **#594 gemergt (822dc7bb):** Prüfvektor `--vektor-probe-v2` und Go-Bausteine
    `quanten_s_probe_v2.go` (noch nicht eingehängt). Kein C1-Deploy nötig (nichts
    aufgerufen); er kommt mit dem nächsten Merge, der den Knoten ändert.
  - **#595 gemergt (bb5f5cb0): Stichprobe v2 im Dienst** (`DEZENTRAL.md` 16, Schritt 2): Teil-Hash
    und Zählung in der Antwort, Öffnung erst nach Bindung und Wahl **und deren
    Finalität** (eigener Befund); bisherige Aufträge unverändert. 14 Mutationen rot.
  - **#596 gemergt (1cd3dcc3): Kettenregel `probe_art = 2`, schlafend** (`DEZENTRAL.md` 16,
    Schritt 3), mit Deploy-Wächter und `/api/status`. Ganzer v2-Weg im Test eingelöst.
    Wichtig: vor dem Stichtag **abweisen**, nicht übergehen, denn der Blockhash läuft
    über das JSON der Transaktionen.
  - **Nächster Schritt:** Werkzeug im v2-Weg. Danach die Freigabe des Betreibers mit
    Stichtag; nur die Zahl `quantenSProbeV2AbUnix` ändert sich.
- **#592 gemergt (f0ca4d53): Basen automatisch zum Validator** (`DEZENTRAL.md` 15).
  - Endpunkt `POST /api/quanten-w/validator/vormerken` (unterschrieben, Mensch mit
    Deckung, begrenzt: 8 wartend, 8 je Ausgeber und Tag, 32 am Tag).
  - Server: `quanten-messen.sh --warteschlange`; mit `quanten-einrichten.sh
    --automatisch` jede Minute per systemd-Timer, höchstens `QS_JE_TAG` am Tag; der
    Zähler liegt außerhalb des Knoten-Verzeichnisses.
  - Werkzeug: `aequitasd quanten-s-ausgabe --messen-warten DAUER`; ohne Basen zieht es
    sie selbst.
  - Dieselben Basen höchstens einmal am Tag (gegen wiederholte Vormerkungen).
  - Gegenprobe: 36 Mutationen, 35 rot, eine gleichwertig.
  - C1 braucht den Deploy (Freigabe `produktion`; neuer Endpunkt, ohne Messverzeichnis
    weist C1 jede Vormerkung ab).
  - Sandbox-Rest: Ein Heredoc-Fehler hat `/aequitas-quanten.timer` im Wurzelverzeichnis
    der Sandbox angelegt. Das Entfernen hat die Sicherheitsprüfung abgelehnt; die Datei
    ist harmlos und nur in dieser Sandbox.
- **C1 läuft mit #591** (Deploy #101 [44407183836](https://github.com/hanoi96international-gif/Aequitas/actions/runs/44407183836),
  freigegeben, ausgerollt 22:51–22:53 UTC, lebt, Höhe steigt, keine Rücknahme).
- **#591 gemergt (69ec4382, A5-Werkzeug).** Für C1 ändert sich nichts am Knoten (nur
  Skripte, Doku, Geräteangabe in `hardware_ibm.py`).
- **C1 läuft mit #590** (Deploy #100 [44377653613](https://github.com/hanoi96international-gif/Aequitas/actions/runs/44377653613), 20:12 UTC grün).
- **Chip-Pilot 2 % / k = 1.760 grün** ([44388535029](https://github.com/hanoi96international-gif/Aequitas/actions/runs/44388535029),
  `HEUTE.md` 3.3g): 0/3.497 Fehler mit Mehrheit (ein Schuss: 24), beide Tests grün, auch
  mit Ausfall. Befund: Jeder Auftrag wählt seinen Chip selbst; die Messung nannte nur
  den letzten (`ibm_fez` und `ibm_marrakesh` belegt). Jetzt steht das Gerät in jeder Zeile.
- **#591 (A5-Werkzeug für den Server eines Validators, `DEZENTRAL.md` 14):**
  `deploy/validator/quanten-einrichten.sh`, `quanten-messen.sh`,
  `docker-compose.quanten.yml`, Test `scripts/test_quanten_messen_skript.sh` (in CI),
  Anleitung `docs/VALIDATOR_EINRICHTEN.md` „Quantengeld“. Danach hängt A5 nur noch am
  zweiten Menschen.
- Davor: **C1 lief mit #588** (Deploy #99, 17:54 UTC grün). Davor #587 (Deploy #98, 16:09 UTC; perf-c1 Lauf 4 grün). Damit sind auch
  #580 (S-Ansicht nennt v) und #585 (Abschnitts-Dienst) auf C1. C1 präpariert Abschnitte
  erst mit `AEQUITAS_QS_MESSQUELLE`; ohne weist es jeden Abschnitts-Auftrag ab (Vorgabe).
- **Auftrag 18.11.: „Bring das dezentrale Quantengeld komplett zu laufen, ggf. mit eigener
  Forschung“.** Plan und Stand in `forschung/quantengeld/DEZENTRAL.md`.
  - **#582 gemergt: Befund und A1.** Die Ausgabe präparierte alle Stellen in einem
    Auftrag. Weg A: Präparation je Validator, spezifiziert in `s_kette.py`, Selbsttest 5.
  - **#583 gemergt (A2-Entwurf, Stellen-Bit):**
    - Befund: Die Stichproben müssen bis zur Bindung geheim sein (5g).
    - Lösung: das Stellen-Bit im Salz (5h), Kette unverändert.
    - Entwurf des Dienstes in `DEZENTRAL.md` 8.
  - **#584 gemergt (A2a, Bausteine in Go):** `quanten_s_abschnitt.go` mit Test und
    Prüfvektor aus der Spezifikation.
  - **#585 gemergt (A2b Dienst):** Endpunkte `abschnitt` und `oeffnung`, Bestätigung
    mit Bündeln, Messquelle `AEQUITAS_QS_MESSQUELLE` (`DEZENTRAL.md` 10).
  - **#586 gemergt (A3 Werkzeug im Abschnitts-Modus):** Eingabe `basen` →
    Abschnitts-Modus. Endpunkt `schluessel` (`DEZENTRAL.md` 11).
  - **#587 gemergt (A4 Pilot im Abschnitts-Modus):** `--s-abschnitte`, Vier-Knoten-Tests
    im Abschnitts-Modus, Workflow-Wahl `ausgabe`.
  - **Erste Pilotläufe im Abschnitts-Modus (`HEUTE.md` 3.3e):**
    - Rauschmodell [44340478883](https://github.com/hanoi96international-gif/Aequitas/actions/runs/44340478883)
      und **IBM `ibm_marrakesh`** [44341842380](https://github.com/hanoi96international-gif/Aequitas/actions/runs/44341842380):
      Test ohne Ausfall **grün**. Je Validator ein eigener Auftrag, Doppelvorlage
      abgewiesen, ehrliche eingelöst, 4 Knoten gleich, Chip-Fehler 0,79 %.
    - Ausfall-Test in beiden **rot** nach 15 s: „keine Messung zu diesen Basen“. Ursache
      im Pilot: Beide Tests lasen dieselbe Messung, der Dienst gibt jeden Abschnitt nur
      einmal her (richtig so).
  - **#588 gemergt (799f6783, Pilot mit zwei Ausgaben + A5 vorbereitet):**
    - `--ausgaben 2`, je Test eine Ausgabe. Nachlauf im Rauschmodell
      [44347416357](https://github.com/hanoi96international-gif/Aequitas/actions/runs/44347416357):
      **beide Tests grün**, auch mit Ausfall eines Validators.
    - A5 vorbereitet (`DEZENTRAL.md` 13): Messquelle als Verzeichnis (je Messung eine Datei
      `<sha256(y)>.json`, der Dienst entfernt vor Verwendung) und
      `hardware_ibm.py --s-abschnitt VERZEICHNIS --basen Y` für einen Validator im Betrieb.
  - **IBM-Nachlauf [44356741223](https://github.com/hanoi96international-gif/Aequitas/actions/runs/44356741223)
    auf `ibm_fez`: beide Tests grün**, auch mit Ausfall eines Validators (Fehler
    0,52–0,68 %). **A4 fertig.** Auffällig: im Test „alle vier“ 192 von 392 Einreichungen
    abgewiesen (Doppelarbeit, nichts falsch verbucht), 772–845 Stellen/min.
  - **#589 gemergt** (f8736ffb, nur Doku: IBM-Nachlauf grün, A4 fertig).
  - **#590 gemergt (3076da22).** Nach dem Merge braucht C1 den Deploy (Freigabe
    `produktion`); für C1 ändert sich nur das Werkzeug (Probe, `--toleranz`).
  - **Auftrag 18:40 UTC: „Es muss zu 99,9999999 Prozent safe sein.“** Im selben PR #590:
    exakte Probe der ehrlichen Vorlage vor jeder Ausgabe (`quantenSEhrlichBesteht`, beide
    Stellen, jede Toleranz), Toleranz wählbar (`--toleranz`; 2 % → k = 1.760). Fälschung
    bleibt ≤ 2⁻⁴⁰. Pilot 2 % / k 1.760 im Rauschmodell grün (`HEUTE.md` 3.3g).
  - **Auftrag 18:00 UTC: „Die Fehlerquote muss deutlich gesenkt werden.“** PR (dieser Stand):
    `hardware_ibm.py --wiederholen R` (Standard 5): je Stelle R Schüsse in derselben Basis y,
    die Mehrheit entscheidet. Rauschmodell: ein Schuss 0,30–0,54 %, Mehrheit aus 5 je
    0/≈2.000. Bei falscher Basis bleibt x Zufall (geprüft). Die Qubit-Wahl war schon
    optimal (`HEUTE.md` 3.3f). Chip `ibm_fez`: 4/10.393 statt 82/10.393 (0,04 % statt
    0,79 %); Vier-Knoten-Pilot im Rauschmodell und auf dem Chip grün, auch mit Ausfall.
  - **Nächste Schritte:** A5 (zweiter Mensch als Validator mit eigenem Server und
    Quantenkonto) ist Sache des Betreibers. Zu beobachten: Doppelarbeit beim Offenlegen
    (Zähler „abgewiesen“), falls die Rate im Betrieb knapp wird.
- **App 1.25.0 (App #86 gemergt, a5f5cf44):** Netto-Zeile und Zahlen der Tagesrunde (#84),
  t von v Validatoren (#85).
  - iOS-Build [44342709659](https://github.com/hanoi96international-gif/Aequitas-App/actions/runs/44342709659) grün.
  - **Veröffentlicht:** APK als Release `v1.25.0`
    ([44360909681](https://github.com/hanoi96international-gif/Aequitas-App/actions/runs/44360909681), 17:52 UTC),
    iOS an dasselbe Release und die SideStore-Quelle
    ([44364337989](https://github.com/hanoi96international-gif/Aequitas-App/actions/runs/44364337989), 18:01 UTC).
- **#581 gemergt (eigene Antworten W7/W8, nur Doku):**
  - Falsche Anteile weist die Kette als Ganzes ab.
  - v − t + 1 Validatoren können blockieren. Bei W kann das die letzte Einlösung
    zunichtemachen; der Wert geht dann ans Grundeinkommen.
  - Restlücke beim Register je Zeile.
  - Im Prüfauftrag und in `OFFEN.md` D.4.
- **#580 und App #85 gemergt.** Die App zeigt bei Note und Token „t von v Validatoren“, bei
  v = 1 einen Hinweis: ein Validator kennt das ganze Geheimnis.
  - Wirksam erst mit dem C1-Deploy von #580 und einem App-Release; beides gibt der
    Betreiber frei.
  - Die App kommt ohne `v` vom Knoten aus: dann zeigt sie die Zeile nicht.
- **#579 gemergt (Prüfauftrag auf Stand 18.11.):**
  - `docs/QUANTENGELD_PRUEFAUFTRAG.md` hat einen Abschnitt „Vorab“: W und S laufen seit
    17.11. 17:00 UTC im Hauptnetz, vor dem Gutachten.
  - Neue Fragen: Betrieb mit einem Validator (W2, S8), Offenlegung durch Ersatz und
    Zuschneiden (W8), Register je Zeile (W7).
  - `OFFEN.md` und `ANALYSE.md`: W6/S5 „anders gekommen“, die Burst-Aussage ist korrigiert.
  - Kopfkommentare der Go-Dateien: „freigeschaltet“ statt „schlafend“, nur Kommentare.
- **Gemergt bis #578.**
  - Pilot S mit Netzlaufzeit `latenz_ms`: 40 und 100 ms je Richtung grün.
  - IBM-Chip `ibm_kingston` grün: 0,59 % Fehler, Doppelvorlage abgewiesen, ehrliche eingelöst.
  - Zähler im Validator-Dienst.
  - Genaues Zuschneiden der Teile: gleich schnell, 38 % weniger Einreichungen.
  - Schlange je Modus.
  - Alle Läufe, auch fehlgeschlagene und zurückgenommene, stehen in `HEUTE.md` 3.3d.
- **Offenlegung:** rund 1.000 Stellen/min. 5.200 Stellen brauchen 5–8 min, die Kettenfrist
  ist 30 min.
  - Engpass ist die Abfolge je Teil (Teil im Stand, dann der nächste; 1 s Nachlauf je
    Nachbarrunde). Laufzeit und Burst-Grenze sind es nicht, beides gemessen.
  - Bewusst nicht weiter beschleunigt. Wird die Frist im Betrieb knapp, ist der nächste
    Hebel das Vorausholen der nächsten Anteile.
  - Der Versuch „Ersatz tritt zurück“ war schlechter und wurde zurückgenommen.
- **Wartet auf den Betreiber:**
  - Gutachter suchen. Der Prüfauftrag ist auf dem Stand vom 18.11.
  - Freigaben: C1-Deploy von #590 (`produktion`). Auf Wunsch: Chip-Pilot mit 2 % und
    k = 1.760 (`quantenhardware`), das ist noch nicht gelaufen.
  - A5: ein zweiter Mensch als Validator mit eigenem Server und eigenem Quantenkonto;
    Hardware-Partner (QKD) für die Messung der Inhaberin.
- **Offen bei Quantengeld (`OFFEN.md` D.4):** Server im echten Netz statt Knoten in einem
  Job, und das Gutachten (Betreiber).
- **Messen von hier:** Zusammenfassung und Artefakte sind gesperrt. Das Ergebnis steht am
  Protokollende (`get_job_logs`, höchstens 5.000 Zeilen). Die Zähler je Dienst stehen im
  Ergebnisblock.
- Wirtschaft: Analyse in `docs/WIRTSCHAFT_STARTBETRAG.md`. Offen sind die Vorschläge in
  Abschnitt 5: Staffel scharf schalten, feste Beträge als Vielfache.

## Arbeitsweise (vom Betreiber festgelegt)

- Antworten auf Deutsch. Bei allem, was eine Freigabe braucht, den Link schicken.
  Mergen ist vorab freigegeben.
- Nie Geheimnisse im Chat erfragen (GitHub-Secrets oder Credential-Formular). Keine
  Impressum-Daten erfinden.
- Push nur auf den Zweig, den die Sitzung vorgibt (alle vier Repos; zuletzt
  `claude/admiring-bohr-ob0u0p`, davor `claude/weiter-uw2p42`). Nach einem
  Squash-Merge, `<zweig>` = der Zweig der Sitzung:
  1. `git checkout -B <zweig> origin/main`
  2. committen
  3. `git merge -s ours origin/<zweig>`
  4. normal pushen

  **Nie Force-Push**, auch nicht in Hintergrundjobs. Die App hat die Basis `aequitas-app`.
- Squash-Merge immer mit der vollen 40-stelligen SHA (`expectedHeadSha`).
- Jeder PR hat einen Abschnitt **Sicherheit** (5 Fragen aus AGENTS.md). Änderungen an
  Konsens, Signaturen, Kontoständen und Netzwerk-Eingängen bekommen vor dem Merge eine
  eigene Sicherheitsprüfung des Diffs als PR-Kommentar. Zu jeder neuen Regel ein
  Missbrauchstest; Gegenprobe durch Mutation (Regel zurückdrehen → Test muss rot werden).
- Lokale Go-Tests: Erst `df -h /` prüfen. Bei vollem Platz `go clean -cache`. Die
  Fehlermeldung „MB of disk left“ kommt vom Container, nicht vom Code.

## Hauptaugenmerk: dezentrales Quantengeld (Stand 17.11. ~17:35 UTC)

**Gemergt (#563):** Register von W und S als eigene Tabelle `quanten_w_eintraege`
(`quanten_w_tabelle.go`): eine Zeile je Note, Token und toter Note, nur Geändertes
wird geschrieben, StateRoot und Snapshot-Format unverändert, Umzug aus `chain_config`
beim Laden. Dazu im selben PR die Rechnung zu **B5** (`wiesner_mehrstufig.py`):
zwei Stufen sparen einer echten Note im Mittel 20–52 % Stellen bei unverändert 2⁻⁴⁰
(Vergleich bei gleichem e; mit der Garantie der heutigen Prüfung sind es 16–31 %, siehe
unten).
**W2e entschieden (17.11., `wiesner_mehrstufig.py`):** nicht jetzt bauen.
- **Gerechnet mit der Garantie, die die feste Prüfung heute gibt:** Eine volle Prüfung in
  zwei Stufen braucht im Mittel 16–31 % weniger Stellen. Dafür müssen k_max = 1,5–1,9 ×
  k_note frei sein, und 3–11 % der Prüfungen brauchen eine zweite Runde.
- Beim **Einlösen** hilft es der Lebensdauer nicht, Einlösen ist das Letzte einer Note.
- Es ist eine Optimierung, keine Sicherheitsfrage. Bauen, wenn die Stellen je Note im
  Pilot der Engpass sind.
- **Was bereitliegt:**
  - In `wiesner_mehrstufig.py` (Docstring und `w2e_*`): die Grenzen, ganzzahlig und zur
    sicheren Seite gerundet, und die Tabelle.
  - Ablauf-Entwurf und Missbrauchsfälle: PR #565, Abschnitt „Entwurf W2e“ in dieser Datei.
    Der Entwurf gilt dort fürs Einlösen; sinnvoll ist er aber für die volle Prüfung, mit e
    aus der heutigen Garantie statt einem neuen Feld.

**App-Anzeige für W und S erledigt (App #79, gemergt 17.11.):**
- Auf der Quantengeld-Seite „Note oder Token nachsehen“: Kennung K eingeben, dann den
  Stand von `GET /api/quanten-w/note` anzeigen. Gilt für W-Note, S-Token, tot, unbekannt.
- Nur Anzeige; die Antwort wird streng gelesen (`lib/quantenW.ts`). Texte in 12 Sprachen.
- Noch nicht in einer veröffentlichten Version. Kommt mit dem nächsten App-Release, das
  braucht die Freigabe des Betreibers.
- `docs.expo.dev` ist in der Umgebung erlaubt, war aber in der Sitzung noch nicht
  erreichbar. Geprüft wurde gegen die installierten Pakete (Expo 54.0.35, expo-router
  6.0.24, React Native 0.81.5).

**W/S im Hauptnetz freigeschaltet (Entscheidung des Betreibers, 17.11., #568 gemergt):**
- Stichtag **17.11.2026 17:00 UTC** (`quantenWAbUnix = 1794934800`), auf Wunsch des Betreibers vom 18.11. 18:00 vorgezogen.
- **Deploy auf C1 wartet auf die Freigabe des Betreibers:**
  [44092755346](https://github.com/hanoi96international-gif/Aequitas/actions/runs/44092755346).
  Nach dem Deploy prüfen: `/api/status` zeigt `quanten_w.ab = 1795024800`.
- Ohne Gutachten und ohne Pilot mit Partner; die Risiken sind im Code und im PR genannt.
- Deploy-Wächter `.github/neustart/quanten-w-nicht-verpasst.sh` mit Test; `/api/status`
  nennt `quanten_w.ab`.
- C1 muss vor 17:30 UTC am 18.11. mit diesem Stand laufen, sonst hält der Wächter an.
- Danach: erste S-Ausgabe auf dem Hauptnetz über einen Workflow, mit IBM als Gerät des
  Halters.

**Erste S-Ausgabe: Werkzeug gebaut (PR „Quantengeld S: Werkzeug für die erste Ausgabe“).**
Eine frühere Sitzung hatte das schon lokal gebaut, aber nie gepusht; der Container war weg.
Neu gebaut, darum: **lokale Arbeit sofort committen und pushen.**
- `aequitasd quanten-s-ausgabe` (`x/humanity/keeper/quanten_s_ausgabe.go`): C1 ist mit
  seinem Knotenschlüssel Ausgeber und einziger Validator (t = v = 1, k = 840 je Stelle,
  Toleranz 4 %). Inhaberin und die zweite Stelle sind Wegwerfschlüssel, nur im Speicher.
  Erst die Doppelvorlage an der falschen Stelle (muss abgewiesen werden), dann die
  ehrliche an C1 (der Wert kommt zurück). Das Urteil kommt aus dem Stand, die
  Bestätigung des Dienstes wird nachgeprüft.
- Prüfer-Dienst: Aufträge auch von einer an einen Menschen gebundenen Signieradresse mit
  Deckung (`quantenWPraegerTauglich`), nicht nur vom Menschen selbst.
- `hardware_ibm.py --s-messen DATEI`, `deploy/quanten-s-ausgabe.sh` (läuft als UID 10001
  im Container, Messung nur über stdin, danach gelöscht) und der Workflow
  `quanten-s-ausgabe.yml` (Mess-Job in `quantenhardware`, Ausgabe in `produktion`). Der
  Linter `lint_server_freigabe.py` erlaubt dafür in `quantenhardware` genau
  `secrets.IBM_QUANTUM_TOKEN`.
- Geprüft: Rauschmodell `ibm_marrakesh` (2/847 Fehler) durch die volle Kette in-process,
  Doppelvorlage abgewiesen, ehrliche eingelöst. Gegenprobe: 22 Mutationen, alle rot.
- Stichtag mit #570 auf **17.11. 17:00 UTC** vorgezogen, auf C1 ausgerollt.
- **ERLEDIGT 17.11. 17:32 UTC: erster S-Token im Hauptnetz** (Lauf 44132434033, `ibm_fez`,
  1/794 Fehler): Doppelvorlage abgewiesen, ehrliche Vorlage eingelöst. Details in
  `forschung/quantengeld/HEUTE.md` 3.3c.
- Der erste Versuch scheiterte, weil die **Signieradresse von C1**
  (`0x3066639af1653325100c1074a9696612dbdc42dc`) keine Deckung hatte. `0x0be8…d016` ist die
  Betreiber-Wallet, nicht C1. Der Betreiber hat 2 AEQ an C1 überwiesen (1 AEQ bleibt dort).
- **Stand 17.11. ~19:50 UTC (Sitzung „Übergabe“, Nutzungslimit fast erreicht):**
  - **PR #572 offen** (Zweig `claude/ubergabe-v2cgv1`): Sicherheitsprüfung als Kommentar
    (keine Einwände). CI abwarten, dann Squash-Merge mit voller SHA, danach C1-Deploy
    freigeben lassen. Inhalt: Pilot-Workflow, Ratengrenze C1, Fuß 15.11.2026,
    `kohaerent.py`, `sdp_nachpruefung.py`, Teil-Kürzung, Rest-Wiederverwendung.
  - **Befund und Korrektur (in #572):** Bei voller Tabellengröße (k = 5.200, 3 von 4) war ein
    Teil der Offenlegung (64 Stellen, 14 Pfadknoten) > 64 KiB (`zumLeiterRumpfHoechstens`)
    → 413, Offenlegung blieb bei 0. Jetzt kürzt der Dienst Teile (`quantenWTeilKuerzen`) und
    verwendet den Rest wieder (`restMerken/restNehmen`). Keine Grenze gelockert, keine
    Kettenregel geändert.
  - **Strenge Schranke (`kohaerent.py`):** Gegen jeden verschränkten und adaptiven Angriff
    hält die Tabelle 2⁻⁴⁰ mit 27–43 Bit Reserve; exakte SDPs bestätigen 1 und 2 Stellen
    (`sdp_nachpruefung.py`, braucht cvxpy). Möglich nach Gutachten: k 550 statt 840.
  - **Pilot lokal in voller Größe** lief zuletzt (Präfix `aeq_pw_`): Offenlegung kommt voran.
    Gemessen mit Kürzung, Rest und eigener Adresse je Knoten: ~224 Stellen/min, also
    ~23 min für 5.200 Stellen > 15 min Frist des Werkzeugs (Kette: 30 min). Vermuteter
    Engpass: Burst-Grenze beim Einreichen (`burstQuantenWJeIP` = 20/min je IP) bei
    ~32 Stellen je Teil -- NICHT lockern. Nächste Schritte: (1) mit Diagnose messen,
    welche Grenze bindet; (2) mehr Stellen je Einreichung ohne Grenzänderung (z. B. Teile
    nicht halbieren, sondern auf das Budget genau zuschneiden); (3) Frist des Werkzeugs
    für volle Größe an die Kettenfrist anlehnen (25 min), im Test ebenso.
    **Nie zwei Vier-Knoten-Tests gleichzeitig mit demselben Präfix** (`DROP ... FORCE`).
  - Nach dem Merge: `quanten-s-pilot.yml` mit `modus=rauschen` selbst starten; `modus=ibm`
    braucht die Freigabe in `quantenhardware` (k = 5.200 → 10.400 Qubits).
  - App 1.24.1 komplett veröffentlicht (APK und IPA).
- **Stand 17.11. ~18:45 UTC (Sitzung „Übergabe“):**
  - **#571 gemergt** (Website `/quanten`, S mit mehreren Validatoren); Sicherheitsprüfung als
    PR-Kommentar. **C1-Deploy wartet auf Freigabe:**
    [44147906409](https://github.com/hanoi96international-gif/Aequitas/actions/runs/44147906409).
  - **Gegenprobe t = 4 bei Ausfall:** erster Lauf ungültig (zwei Vier-Knoten-Tests liefen
    gleichzeitig auf denselben Datenbanken `aeq_vier_0..3`). **Zwei Vier-Knoten-Tests nie
    gleichzeitig ohne eigenes `AEQUITAS_VIER_DB_PRAEFIX` laufen lassen** -- der zweite
    löscht dem ersten die Datenbanken (`DROP ... WITH (FORCE)`), die Knoten laufen
    auseinander (tausende StateRoot-Abweichungen). Wiederholung allein: Ergebnis als
    Kommentar an #571.
  - **Pilot mit vier Validatoren auf echter Hardware** (PR dieser Sitzung):
    `quanten-s-pilot.yml` misst auf IBM (`quantenhardware`) oder im Rauschmodell und lässt
    vier echte Knoten im Job prägen, Doppelvorlage abweisen, einlösen (3 von 4, mit und ohne
    Ausfall). Kein Server, keine Server-Schlüssel. Der Vier-Knoten-Test liest die Messung
    aus `AEQUITAS_QS_MESSUNG`. Lokal mit 1.680 Stellen grün (420 s, 3/831 Fehler, vier
    Knoten gleich). Ehrliche Grenze: 840 Stellen je Stelle, die Tabelle verlangt für 3 von 4
    5.200 -- Ablauf, nicht volle Sicherheitsstufe. Nach dem Merge: Modus `rauschen` selbst
    starten, Modus `ibm` braucht die Freigabe in `quantenhardware`.
  - **Ratengrenze C1:** `perf-c1-setzen.sh` setzt `AEQUITAS_RPC_RATE_LIMIT_MAX` jetzt leer
    (Vorgabe 200 je 10 s) und bricht ab, wenn der Knoten noch eine Anhebung meldet (im
    selben PR, Test `TestRPCRatengrenzeAusUmgebung`). Wirksam erst, wenn der Betreiber
    `perf-c1.yml` startet und freigibt. Vor C1 liegt nur Caddy (kein CDN), die Vorgabe
    trifft also je Nutzer. `AEQUITAS_RPC_QUIET_TX=1` bleibt (nur Protokollzeilen, keine
    Schutzgrenze; steht auch in `docker-compose.yml`).
  - **App 1.24.1:** #83 gemergt. APK-Bau
    [44146926619](https://github.com/hanoi96international-gif/Aequitas-App/actions/runs/44146926619),
    iOS-Bau [44146933331](https://github.com/hanoi96international-gif/Aequitas-App/actions/runs/44146933331)
    (erster Versuch rot: Netzabbruch beim Laden von hermes-engine von Maven, neu gestartet).
    Danach `release-apk.yml` (run_id, Tag `v1.24.1`) und `release-ios.yml` -- Freigaben
    Betreiber. iOS-Release 1.24.0 wartet ebenfalls auf Freigabe.

**Als Nächstes:** Voraussetzungen von W6 (für eine Freischaltung mit Gutachten).
- Gutachten: Vorlagen in `ANSCHREIBEN.md`, verschickt der Betreiber.
- Pilot im Testnetz: mehrere Validatoren mit Dienst, Prägen bis Einlösen auf echter
  Hardware.

Auftrag des Betreibers: dezentrales Quantengeld auf heutigem Stand funktionsfähig, damit
Aequitas ernstzunehmendes Quantengeld ist. „Alles umsetzen.“ Die Liste der offenen Punkte
steht in `forschung/quantengeld/OFFEN.md`.

**Erledigt heute Abend:**
- **#545 Befund Klonangriff:** Die Toleranz von 15 % war gebrochen (Kloner 14,6 %).
  Dazu kamen `wiesner_parameter.py` und Variante S (S-Token ohne Speicher,
  Stichproben-Annahmestellen, `s_kette.py`).
- **#546 W2c sichere Prüfgrößen** (Knoten und Spezifikation):
  - Toleranz je Note, k_note aus einer exakten Tabelle mit Absprache-Grenze
    f = (t−1)/v.
  - Offenlegen in Teilen.
  - Kleinste Prüfung ⌈n/255⌉, damit die Ketten nicht billig leerbar sind.
- **#547 (gemergt):**
  - **W2d Validator-Dienst** (`quanten_w_validator.go`): Tresor, Bestätigung mit
    unterschriebenem Auftrag, Anteile erst nach der Antwort, Hintergrund (Zufall, Teile
    über `QUANTEN_W_PEERS`, Fristen).
  - **S2a:** Regeln für Variante S im Knoten (`quanten_s.go`, Prüfvektor).
  - **S2b Teil 1:** Einlösen in Teilen (anmelden, offenlegen, Frist, Fehlversuche).
- **App 1.23.2** komplett veröffentlicht (APK und IPA, `quelle.json` geprüft).
- **S-Token auf echter IBM-Hardware** (Lauf 43927782462): 1.680 Qubits, 0,46 % Fehler,
  angenommen; Doppelvorlage abgewiesen.

**Zusammengeführt mit der Sitzung „Weiter“ (#549, gemergt 16.11. ~20:15 UTC):**
Deren eigener Validator-Dienst liegt nur zum Nachlesen im Zweig `claude/weiter-8vzgu9`
(Commit 64861990, nicht gemergt). Der Dienst aus #547 deckt ihn ab. Übernommen wurde nur,
was zusätzlich war:
- **Nichts vor der Finalität** (`reif` in `quanten_w_validator.go`): Zufall erst, wenn die
  Anfrage final ist, Anteile erst, wenn die Antwort final ist (gesehen bei DAG-Höhe h,
  finalisierter Checkpoint ≥ h). Vorher reichte „die Antwort steht im eigenen Zustand“.
  `StarteQuantenWDienst` bekommt dafür die DAG-Höhe.
- **Ende-zu-Ende-Test mit vier Knoten** (`TestVierKnotenQuantenW_RealDB`, läuft in
  `db-tests`): Präger und Halter über echtes HTTP, alles Übrige tun die Dienste.
- **Gegenprobe:** 17 Mutationen am Dienst, alle rot. Drei blieben zuerst grün (fremde
  Nummer, voller Tresor, Takt vor dem Stichtag) und eine baute nicht (Zeitfenster); dafür
  gibt es jetzt `TestQuantenWDienst_NummerTresorStichtag`.

Nicht übernommen, als Beobachtung für später:
- Der Auftrag des Prägers (`quantenWAuftragNachricht`) bindet die Wurzel, aber nicht die
  Anteile. Wer einen Auftrag auf dem Weg abfängt, könnte ihn mit anderen Anteilen zuerst
  einreichen; die Note wäre dann unprüfbar und K belegt. Abhilfe: Hash der Anteile in die
  Nachricht.
- `bestaetigen` ist nicht wiederholbar („schon bestaetigt“). Geht die Antwort verloren,
  braucht der Präger ein neues K.
- Alle Validatoren reichen jeden Teil der Offenlegung gleichzeitig ein (keine Staffel);
  drei von vier Einreichungen werden abgewiesen und zählen gegen die Burst-Grenze.
- Bei 3 von 4 Validatoren verlangt die Tabelle k_note = 5200, das sind 82 Teile. Mit
  einem Teil je Takt (5 s) dauert die Offenlegung rund 7 Minuten; die Frist ist 30.

**Nächste Schritte:**
1. ~~S2a und S2b Teil 1~~ – gemergt (#547).
2. **S2b Teil 2 – Variante S in die Kette eingehängt, schlafend** (#551,
   `quanten_w_s_kette.go`): sechs Arten im W-Modul
   (`quanten_w_s_ausgeben`, `_binden`, `_waehlen`, `_anmelden`, `_offenlegen`, `_frist`).
   - Register `token` (höchstens 16), d und x als Bitfeld.
   - Wert über Anteile im W-Topf, mit Umlaufabgabe.
   - Validatorprüfung gemeinsam mit W (`quantenWValidatorenLocked`).
   - **Abweichung von `s_kette.py`:** Die zwei Annahmestellen stehen bei der Ausgabe fest,
     und nur Stelle b darf anmelden. Die Vorlage bindet die Adresse der Stelle nicht, und
     die Stichprobe wäre sonst aus der Warteschlange kopierbar (Vorauslaufen).
   - Die Unterschrift der Stelle bindet die Zahl der Fehlversuche. Sonst ließe sich eine
     fehlgeschlagene Anmeldung wiederholen, bis der Token tot ist.
   - Gemergt mit #551. `s_kette.py` ist um die festen Stellen nachgezogen (#552). Die
     Fehlversuche in der Unterschrift der Stelle sind nur im Knoten modelliert, die
     Spezifikation kennt keine Stellen-Unterschrift.
   - Validator-Dienst für S mit #554 (`quanten_w_validator.go`):
     - Auftrag mit `art: "s"` und Stichproben-Bindungen, Bestätigung ohne Anker.
     - Anteile nur für die Stichprobe einer **finalen** Anmeldung und den laufenden Versuch
       (Nummer = Fehlversuche).
     - Takt: in Teilen offenlegen, nach der Frist die Frist einreichen. Lebende Token
       bleiben im Tresor.
3. **Validator-Dienst W, Beobachtungen aus #549:**
   - Erledigt mit #552: (1) Der Auftrag bindet den Hash der Anteile
     (`quantenWAuftragNachricht` v2). (2) Ein identischer Auftrag bekommt dieselbe
     Bestätigung, ein anderer für dasselbe K bleibt abgewiesen.
   - (3) und (4) mit #555:
     - Je Versuch ein zuständiger Validator (`quantenWZustaendig`, verteilt über K). Er
       reicht bis zu 8 Teile je Takt ein; die anderen springen erst ein, wenn ein Teil
       10 s offen ist.
     - Damit dauern 82 Teile rund 1 Minute statt 7, sofern die Teile sofort im Zustand
       stehen (der Knoten ist Leiter). Sonst begrenzt die Blockzeit.
4. **W:** mehrstufige Prüfung; Fehlerkorrektur messen; ~~Ende-zu-Ende-Test mit vier
   Knoten für den Dienst~~ (erledigt, siehe oben); Register als Tabelle (vor W6).
   - **Peers aus dem Knoten** (#557, gemergt):
     - Der Dienst fragt die Sync-Peers und Seeds (`BlockDAG.QuantenWNachbarn`) und dazu
       `QUANTEN_W_PEERS` ab. Alle gleichzeitig, mit 5 s Frist und 1 s Nachlauf, sobald
       t beisammen sind.
     - Nachbarn nur öffentlich, über `pinningDialer`, ohne Weiterleitung. Auch die
       Adressen des Betreibers folgen keiner Weiterleitung mehr.
     - Die Anteile-API unterschreibt (`sig`, `quantenWAnteilNachricht`). Von Nachbarn
       zählt nur, was Validator X der Note unterschrieben hat.
     - Offen: Die Liste ist „alle bekannten Knoten“, nicht „die Validatoren der Note“.
       Eine Zuordnung Validator → URL im Register gibt es noch nicht; mit der
       Unterschrift ist das für die Sicherheit nicht nötig, nur für weniger Abrufe.
5. **App:** W- und S-Anzeige.
6. **Ionenfalle** (Konto des Betreibers), Vorlage 4 abschicken (Betreiber).
7. **Gutachten (W5/S4):** Der Prüfauftrag (`docs/QUANTENGELD_PRUEFAUFTRAG.md`) ist auf
   den Stand von W2c, W2d und Variante S gebracht. Vorher fragte er noch nach 15 % und
   k = min(64, frei). Es fehlt nur noch ein Gutachter (Betreiber).
8. **ePrint-Entwurf** (`forschung/quantengeld/EPRINT_ENTWURF.md`, englisch): Varianten W
   und S, Parameter und Klon-Befund, Umsetzung, Ergebnisse auf IBM, offene Fragen. Die
   Literatur ist an arXiv geprüft. Veröffentlichen (IACR ePrint) nur durch den Betreiber.
9. ~~**W3 auf dem echten Chip**~~ – gelaufen (Lauf 43973771243, `ibm_fez`, HEUTE.md 3.3):
   - Ohne Warten 2,4 % Fehler je Treffer, Annahme 0,90; Note Nr. 1 echt.
   - Sicher prüfbar mit Toleranz 6 % und 1.360 Stellen (`wiesner_parameter.suche`).
   - Mit Teleportation 12,5 %: keine sichere Toleranz unter 14,6 %.
   - Ab 20 µs 29–40 %, die Note ist verloren.
   - `wiesner_hardware.TOLERANZ` steht jetzt auf 4 % statt 15 %.
10. **S3 – Ausgabe über eine echte Leitung gerechnet** (ANALYSE.md 5c,
    `wiesner_parameter.py` Abschnitt S3, Prüfauftrag S Fragen 6 und 7):
    - Kent u. a. 2022, QT1 (Lemma 2/3, Satz 1) ist umgesetzt, ihre Abb. 5 nachgerechnet.
      Mutationen: sechs von sechs erkannt.
    - Befund 1: Kents Handsender ist sicher, sobald Basen und Werte aus dem Zufall der
      Validatoren kommen (β = 0).
    - Befund 2: Die Tabelle für ideale Qubits reicht über eine Leitung nicht. Bei 10° und
      3 % käme ein Fälscher in 1,4 % durch. `s3_stichprobe` rechnet mit λ(θ) und dem
      Mehrphotonen-Anteil.
    - **Lücke geschlossen:** Die Größe der Stichprobe prüfte niemand. Jetzt lädt
      `s_kette.stelle_laden` nur mit mindestens k_note Stellen (fail-closed, `labor_k` nur
      für Tests). Mutationen: drei von drei erkannt, Prüfvektor unverändert. Der Knoten
      prüft die Größe bewusst nicht: Beim Anmelden ist die Annahme schon geschehen. Die
      App der Annahmestelle muss dieselbe Regel bekommen.
    - Meldung Λ und öffentliche Teilmenge sind als Bausteine in `s_kette.py` spezifiziert
      (`s3_meldung`, `s3_teilmenge`; Mutationen vier von vier).
    - Offen vor S3 mit Gerät: die Tabelle im Knoten mit θ und dem Anteil freier Stellen,
      dazu die Einbindung der Bausteine in `KetteS` und den Knoten.
13. **Abschnitt C analysiert** (ANALYSE.md 5d, mit Empfehlung, was zuerst kommt):
    - **C1:** Auf einer Kette fällt der relativistische Vorteil weg. Es bleibt
      Unfälschbarkeit ohne Rechenannahme.
    - **C2:** Kommerzielle QKD-Dienste liefern nur Schlüssel. Es braucht ein Testbett
      oder einen Partner.
    - **C4:** Halb-quantisches Geld braucht beim Halter einen Quantencomputer und einen
      Speicher. Beobachten.
    - **C5:** Quantengeld heißen nur W und S, nie „Quantenwährung“.
    - **Offen:** nur C6 (Ionenfalle, Konto des Betreibers).

11. **B6 beantwortet – Fehlerkorrektur je Stelle** (HEUTE.md 3.3, `wiesner_schutz.py`,
    `wiesner_hardware.note_steane`, Workflow `wiesner = steane`):
    - Im Rauschmodell `ibm_marrakesh` ist der Steane-Code bei jeder Wartezeit schlechter
      als ungeschützt: ohne Warten 0,8 % gegen 0,3 %, nach 20 µs 9,8 % gegen 3,0 %.
    - Exakt gerechnet hilft er mit IBM-Werten nie, mit Werten einer Ionenfalle bei 0,3–6 %
      Rohfehler. Mutationen: sieben von sieben erkannt.
    - Der echte Chip bestätigt es (`ibm_fez`, Lauf 43986013444, 17.11. 06:12 UTC): ohne
      Warten 4,6 % gegen 0,6 %, nach 5 µs 11,4 % gegen 5,3 %. Eingetragen in HEUTE.md
      3.3. B6 ist damit abgeschlossen.
12. **Aufteilung zwischen den Sitzungen** (17.11., Sitzung „friendly-davinci“, Zweig
    `claude/friendly-davinci-i4iww1`; eine Nachricht an die andere Sitzung kam nicht an):
    - **Hier:** S3, B6, Abschnitt C von OFFEN.md als Analyse, S3-Ablauf in `s_kette.py`.
    - **Bei der Sitzung „Weiter“:** Register von W und S als Tabelle, mehrstufige
      Prüfung bei W (B5), App-Anzeige. `quanten_w*.go` und `quanten_s.go` fasst diese
      Sitzung nicht an.

## Offene PRs

| Repo | PR | Inhalt | Nächster Schritt |
|---|---|---|---|
| – | – | keine offenen PRs der Sitzung „Weiter“ | – |

Gemergt am 16./17.11. (diese Sitzung): #561 (B6 Steane-Code je Stelle, Abschnitt C
analysiert, S3-Bausteine), #560 (S3 über eine echte Leitung, Mindestgröße der Stichprobe),
#558.

**Wartet auf Freigabe des Betreibers:**
- Deploy von #557 auf C1 ([43974452277](https://github.com/hanoi96international-gif/Aequitas/actions/runs/43974452277)).

Gemergt am 17.11. (Sitzung „Weiter“):
- #563 (W/S-Register als Tabelle; B5 gerechnet, `wiesner_mehrstufig.py`)
- #559 (Übergabe)

Gemergt am 16.11.:
- #558 (andere Sitzung: Prüfauftrag auf Stand W2c/W2d/S, ePrint-Entwurf, `OFFEN.md`
  aufgeräumt, Prägen ohne Vertrauen auf echtem Chip)
- #557 (Validator-Dienst: Nachbarn des Knotens, gleichzeitig abgefragt, Anteile
  unterschrieben)
- #556 (Übergabe nach #555)
- #555 (Validator-Dienst: Staffel, bis 8 Teile je Takt)
- #554 (Validator-Dienst für Variante S)
- #552 (Validator-Dienst W: Auftrag bindet Anteile, Bestätigen wiederholbar; `s_kette.py`
  feste Annahmestellen; Stichtag-Wächter-Tests warten auf den Testserver statt `sleep 1`)
- #551 (S2b Teil 2: Variante S schlafend in der Kette)
- #550 (Übergabe nach #549)
- #549 (Validator-Dienst W: nichts vor der Finalität, Ende-zu-Ende-Test auf vier Knoten)
- #544 (OFFEN.md), #545 (Klonangriff, Variante S), #546 (W2c), #547 (W2d, S2a, S2b Teil 1)
- #539 (Variante W: Regeln im Knoten W2a, Prägen ohne Vertrauen W3, Ablauf mit der Kette
  W4 ohne Partner)
- #540, #541, #542 (W2b schlafend eingehängt, W5 Prüfauftrag)
- #543 (Vier-Knoten-Test)

## Unruhe im Vier-Knoten-Test (Aufgabe #65) — Korrektur in #543

`TestVierKnoten_RealDB` kippte am 16.11. zweimal im Push-Lauf (`db-tests`), mit zwei
verschiedenen Ursachen. Beide lagen im Test, nicht im Knoten; keine Prüfung wurde
gelockert.

1. **Lauf von 3e0dec65** (`LeiterFaelltAusUndZiehtNach`, 90 s „keine Einigkeit“): Holt der
   alte Leiter seinen Zustand per Snapshot, während der Spender zwei Geschwister-Spitzen
   auf der Snapshot-Höhe führt, setzt er nur die kanonische als Spitze (block.go, so
   gewollt). Wurzel und Konten sind gleich, die Spitzen erst nach dem nächsten Block – und
   in der Ruhe des Tests erzeugt niemand. Korrektur: Steht alles außer den Spitzen 5 s
   gleich, erzeugt ein Knoten genau einen Block; danach gilt die volle Prüfung
   unverändert. `leiterAusfall` stellt die Lage jetzt bei jedem Lauf her
   (`zweiGeschwisterSpitzen`). Gegenprobe: ohne die Zusammenführung kippt der Lauf lokal
   genau wie in der CI. Erneutes Anbieten der Spitzen (Idee der Vorsitzung) hilft nicht:
   der Knoten kennt den Block bereits.
2. **Lauf von d75ba6ca** (`TrustedSeedsFromSync`, „Schwelle ohne Beleg nicht als abgewehrt
   gezaehlt“): Die Replay-Mauer zählt Abweisungen in Folge und löscht die Zählung bei jedem
   erfolgreich nachgespielten Block. Die Ruhe begann erst nach dem Bau des Angriffsblocks;
   ein spät ankommender ehrlicher Block setzte die Folge zurück. Korrektur: Ruhe vor dem
   Bau, `warteStill`, gewartet wird auf die beiden Ereignisse selbst. Diese Ursache ist aus
   Code und CI-Meldung abgeleitet, lokal nicht nachgestellt.

Dazu: `spitzenBefund` (wer kennt welche Spitze) bei Uneinigkeit, und `db-tests` druckt bei
Rot die letzten Testmeldungen.

Lokal laufen lassen: PostgreSQL 16 liegt im Container (`pg_ctlcluster 16 main start`,
Passwort per `ALTER USER postgres PASSWORD 'postgres'`). Liegt schon ein Cluster in
`/home/postgres/pgdata` (Vertrauen ohne Passwort): eine alte `postmaster.pid` löschen, dann
`su postgres -c "/usr/lib/postgresql/16/bin/pg_ctl -D /home/postgres/pgdata -o '-p 5432 -k /tmp' -l /home/postgres/pgdata/pg.log start"`.
Danach

```
AEQUITAS_TPS_BENCH=1 DATABASE_URL="postgres://postgres:postgres@localhost:5432/aeq_ci_realdb?sslmode=disable" \
  go test ./x/humanity/keeper/ -run 'TestVierKnoten_RealDB$' -v -timeout 15m
```

## Danach (Reihenfolge)

0. ~~**App 1.23.2**~~ – vollständig veröffentlicht (APK und IPA, `quelle.json` geprüft).

1. **W5 (Aufgabe #64):** `docs/QUANTENGELD_PRUEFAUFTRAG.md` ist um Variante W erweitert
   (#542). Offen: Gutachter suchen (Anschreiben wie `ANSCHREIBEN.md`).
2. **Flake (#65):** Korrektur im PR (Abschnitt oben). Nach dem Merge ein paar Push-Läufe
   beobachten; kippt `db-tests` wieder, stehen die Meldungen jetzt am Ende des Protokolls.
3. **Ionenfalle:** Konto des Betreibers nötig (Quantinuum Nexus oder die Alternativen in
   ANALYSE.md), als GitHub-Secret `QUANTINUUM_TOKEN`. Erst fragen, wenn der Betreiber so weit
   ist.
4. **PQ Stufe 1 (#44):** Registrierung des Nutzers (Höhe 4304, tx 0x34233121…) auf den
   PQ-Teil prüfen, dann `pq_ab_unix` setzen.
5. **Analyse der Wirtschaftsregeln (Wunsch des Betreibers, 17.11.):** Erster Teil erledigt:
   `docs/WIRTSCHAFT_STARTBETRAG.md`. Frage 100 statt 1.000 AEQ: bei 1.000 bleiben (nominal
   neutral, g/P = y/V; Umstellung kostet Konsensänderung und Umrechnung aller Bestände).
   Vorschläge dort: Staffel scharf schalten, sobald ihre Voraussetzungen stehen, App-Anzeige
   netto und als Anteil am fairen Anteil, feste Beträge als Vielfache. Bisheriger Text: Umlaufabgabe seit dem
   Gleichgewicht (07.11.2026): 0,5 %/Monat auf das ganze Guthaben, ohne Freibetrag, täglich
   anteilig, unter 0,001 AEQ je Tag nicht eingezogen, alles ins Grundeinkommen. Der alte
   Freibetrag (5 × 1.000 AEQ) steht noch im Code, gilt aber nur vor dem Stichtag. Prüfen:
   Wirkung, Fairness, Umgehung, Anzeige. Idee: In der App Grundeinkommen und Abgabe desselben
   Durchlaufs in einer Zeile zeigen (bei einem einzigen Menschen heben sie sich auf). Erst
   nach dem Quantengeld.
6. **Ältere offene Aufgaben:**
   - #42 Play Store
   - #45 Stufe 0
   - #54 und #56: wahrscheinlich durch #516–#518 erledigt, prüfen
   - #57 V8-Vertragsprüfung

## Live-Stand (zuletzt geprüft)

- Kette neu ab Genesis 15.11.2026 16:00 UTC (`aequitas-1926-1794758400`), Höhe ~77.600.
- 1 Mensch, C1 gebunden, PQ-Stempel 51 ok.
- Quantengeld auf IBM `ibm_marrakesh`: W4 ohne Wartezeit echt eingelöst (Annahme 0,998).
  Mit 20 µs plus Teleportation abgewiesen. Der 3-Qubit-Schutz brachte keinen messbaren
  Gewinn (`forschung/quantengeld/HEUTE.md`).
