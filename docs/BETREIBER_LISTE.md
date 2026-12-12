# Betreiberliste – was nur du tun kannst

Stand 11.12.2026. Das ist die **einzige** Liste der Punkte, die nur der Betreiber
erledigen kann (AGENTS.md). Sie ersetzt die Betreiber-Abschnitte in `OFFEN.md`,
`ERINNERUNG.md`, `WAS_DU_NOCH_TUN_MUSST.md`, `BETA_BEREITSCHAFT.md` und
`LAUNCH_CHECKLISTE.md`. Diese Dateien bleiben als Geschichte.

**Für Sitzungen:** Neue Betreiber-Punkte nur hier eintragen. Ist einer erledigt,
den Status mit Datum ändern. Erledigtes, das älter als ein Monat ist, wandert nach
`docs/archiv/`.

**Status:**
- **offen**: noch zu tun.
- **teilweise**: ein Teil ist erledigt, der Rest steht in der Zeile.
- **prüfen**: Der Stand ist von einer Sitzung aus nicht sichtbar (Server,
  Einstellungen, Secrets). Du siehst nach und trägst das Ergebnis ein.
- **erledigt**: mit Datum.

„Seit“ ist das Datum, an dem der Punkt zuerst aufgeschrieben wurde.

## Auftrag des Betreibers (02.12.2026)

> „Alle Fehler müssen behoben werden bevor wir weiter machen mit Quantengeld etc“

Bis dahin ruhen Quantengeld, Iris, Mitbestimmung und andere neue Funktionen
(Abschnitt F). Im Kern gilt ohnehin der Feature-Stopp aus AGENTS.md. Quantengeld
in `forschung/` ist seit 06.12.2026 wieder aufgenommen (Abschnitt F); der
Feature-Stopp im Kern gilt weiter.

## A. Zugang und Schlüssel (zuerst)

| # | Punkt | Seit | Status | Fertig heißt, Anleitung |
|---|---|---|---|---|
| A1 | `main` schützen in Aequitas und Aequitas-App | 02.12.2026 | **erledigt** 02.12.2026 | `docs/github/MAIN_SCHUTZ.md`. Wird die Regel bei einer Störung abgeschaltet: Aus und An mit Datum und Uhrzeit hier eintragen. |
| A2 | `main` schützen in den privaten Repos (biometric, proof-server) | 02.12.2026 | offen | Braucht einen bezahlten Plan (Pro oder Team). Bis dahin: mergen nur mit grüner, fertiger CI. |
| A3 | Umgebung `produktion` in allen vier Repos: dich als Prüfer eintragen, nur `main` zulassen, SSH-Schlüssel nur als Umgebungs-Secrets, Repo-Secrets und `CONTABO2_SSH_KEY` löschen | 14.10.2026 | teilweise | In Aequitas warten Deploys auf deine Freigabe. Für App, proof-server und biometric war die Prüferregel am 27.11. noch offen. Ob die Secrets umgezogen sind, kann eine Sitzung nicht sehen. `docs/SERVER_FREIGABE.md` |
| A4 | Railway-Token in Railway widerrufen und das Secret löschen | 14.09.2026 | prüfen | Railway ist seit dem 14.09. abgeschaltet. `docs/SERVER_FREIGABE.md`, Abschnitt „Offen“ |
| A5 | GitHub-Organisation mit zwei Inhabern und Pflicht-2FA | 03.11.2026 | offen | Alles hängt heute an einem Konto (Befund H4). `docs/GITHUB_ORGANISATION.md` |
| A6 | Notfallplan ausfüllen: Vertrauensperson, Ort der versiegelten Schlüssel und Codes | 02.12.2026 | offen | Entwurf: `docs/NOTFALLPLAN.md`, seit #710 auf `main`. Die Lücken füllst nur du, nicht im Repo. |
| A7 | Signierschlüssel des Validators von deiner persönlichen Wallet trennen (`RELAYER_PRIVATE_KEY`) | 01.09.2026 | prüfen | Am 24.10. war es derselbe Schlüssel. Seit dem Neustart vom 15.11. nicht neu geprüft. Wechsel ändert die Identität des Erzeugers, also nicht kurz vor einem Start. |
| A8 | IPv6 und docker-proxy auf C1: `ss -ltnp 'sport = :8080'`. Steht dort `docker-proxy` auf `[::]:8080`, Port 8080 nur auf IPv4 veröffentlichen. Für 80/443 gilt dasselbe: Nimmt docker-proxy IPv6 an, zählen alle IPv6-Nutzer unter einer Adresse und bremsen einander aus. Abhilfe: IPv6 im Docker-Netz einschalten oder `"userland-proxy": false` in `/etc/docker/daemon.json` | 08.10.2026 | prüfen | `docs/OFFEN.md`, Abschnitte „Ratenbegrenzung“ (MEDIUM-5) und „Betrieb – bei dir“ |
| A9 | `coordinator_keys` und `validator_keys` auf C1 auf Schlüssel kleiner Ordnung prüfen | 08.10.2026 | prüfen | wie A8 |
| A10 | `COORDINATOR_BETREIBER_WALLET` und `VALIDATOR_BETREIBER_WALLET` auf C1 gesetzt | 08.10.2026 | prüfen | Ohne sie stellt der Dienst keinen Besitznachweis aus (gewollt). |
| A11 | Sicherung der Biometrie: Zurückspielen einmal üben | 16.10.2026 | prüfen | Laut Analyse vom 02.12. liegt der private Schlüssel nur offline bei dir. Ob die Übung lief, ist nirgends belegt. `docs/BIOMETRIE_SICHERUNG.md` |
| A12 | Festplattenverschlüsselung auf den Servern, die Merkmale halten | 03.10.2026 | offen | Vor dem Öffnen des Biometrie-Riegels. |
| A13 | Entscheiden: Muss ein PR-Zweig vor dem Merge auf dem Stand von `main` sein? (Regel für den Hauptzweig, in Aequitas `main-schutz`, in Aequitas-App `typecheck-lint-test` → „Require branches to be up to date before merging“) | 03.12.2026 | offen | Heute aus. Empfehlung: einschalten in Aequitas und Aequitas-App; ein offener PR braucht dann nach jedem Merge „Update branch“ und eine neue CI. Bis dahin halten die Sitzungen die Regel selbst ein (`docs/github/MAIN_SCHUTZ.md`). |
| A14 | Nur „Squash and merge“ erlauben, in allen vier Repos | 03.12.2026 | offen | Je Repo: Settings → General → Abschnitt „Pull Requests“: nur „Allow squash merging“ anlassen, „Allow merge commits“ und „Allow rebase merging“ ausschalten. In Aequitas und Aequitas-App zusätzlich in der Regel für den Hauptzweig (Aequitas: `main-schutz`, Aequitas-App: `typecheck-lint-test`) unter „Require a pull request before merging“ → „Allowed merge methods“ nur „Squash“ (die Vorlagen in `docs/github/` haben das schon). Grund: Die Sitzungszweige hängen Kern- und App-Commits per Merge mit `ours` nur in die Historie, ohne Inhalt. Ein Merge-Commit würde sie auf `main` als schon gemergt markieren. Ein Rebase brächte sie ungeprüft auf `main` (Prüfung von #710, Befund N1). Bis dahin bei jedem PR nur „Squash and merge“ klicken. |
| A15 | Sicherung der Biometrie quantensicher: Schlüssel `age1pq1…` offline erzeugen und mit `sicherung-einrichten.yml` eintragen (Quantensicherheit Stufe 0) | 14.11.2026 | prüfen | Der Code nimmt den Schlüssel seit 14.11. an; ob er eingetragen ist, ist aus der Sitzung nicht sichtbar. Bis dahin wären heute abgeholte Archive später mit einem Quantenrechner lesbar. `docs/BIOMETRIE_SICHERUNG.md`, `docs/QUANTENSICHERHEIT.md` (Stufe 0). Aus `forschung/quantengeld/OFFEN.md` E übernommen (06.12.2026). |

## B. Überwachung

| # | Punkt | Seit | Status | Fertig heißt, Anleitung |
|---|---|---|---|---|
| B1 | Externer Dienst fragt `https://aequitas.digital/api/wache` alle 5 Minuten ab und alarmiert dich unabhängig von GitHub | 14.10.2026 | offen | Die Wache auf GitHub läuft im Mittel nur 3,4-mal am Tag (Befund M1). Ein Totalausfall von C1 kann sonst einen halben Tag unbemerkt bleiben. Die Seite antwortet bei Rot mit 503. |
| B2 | Den Knoten auf wiederholte Neustarts mit `[ROLLBACK] ✗` im Log überwachen | 04.12.2026 | offen | Gilt nach einem Deploy mit Kern 2 (#712), also seit dem Deploy vom 07.12. (`ddf5b32`, E12): Scheitert nach einem Fehler das Zurückrollen, startet der Knoten unter der Sperre neu. Unter Datenbankdruck kann schon ein gewöhnlicher Fehlerfall so einen Neustart auslösen (Prüfung von #712, Befund 2). Vorher hieß der Log-Text `[ATOMIC] CRITICAL` oder `[REPLAY] CRITICAL`; eine Überwachung auf die alten Texte muss angepasst werden (Hinweis 4). Fertig heißt: Mehrere Neustarts hintereinander lösen einen Alarm aus. |

## C. Recht und Datenschutz

| # | Punkt | Seit | Status | Fertig heißt, Anleitung |
|---|---|---|---|---|
| C1 | Impressum und Datenschutzerklärung veröffentlichen | 29.08.2026 | prüfen | Am 11.11. antworteten `/impressum` und `/datenschutz` mit 404. Ein Lauf von `rechtstexte-setzen.yml` mit deinen echten Angaben. Eine Sitzung erfindet sie nie. `docs/RECHTSTEXTE_FREISCHALTEN.md` |
| C2 | Verantwortlichen für den Datenschutz benennen | 03.10.2026 | offen | Fehlt in Einwilligung, Datenschutzerklärung und Impressum. |
| C3 | DSGVO-Entscheidung (Phase 2) vor echten Biometriedaten | 29.08.2026 | offen | `ALLOW_REAL_BIOMETRIC_DATA` und `LEGAL_SIGNOFF_DATE`. Unterlagen in `aequitas-biometric-beta/docs/dsgvo/`. |
| C4 | DSFA prüfen lassen: BayLDA-Bescheid zu Worldcoin, EDPB-Leitlinien 02/2025, Konsultation der Aufsicht (Art. 36) | 03.10.2026 | offen | Vor dem Öffnen des Biometrie-Riegels. |
| C5 | Vereinbarung über gemeinsame Verantwortung (Art. 26 DSGVO) | 03.10.2026 | offen | Vor dem zweiten Validator. |
| C6 | Kanzlei für die Fragen in `RECHTSFRAGEN_UNTERNEHMEN.md` | 02.10.2026 | offen | Am 02.10. bewusst zurückgestellt. Vor echtem Wert (Euro, Pilotladen, Kredit). |

## D. Prüfung und zweiter Mensch

| # | Punkt | Seit | Status | Fertig heißt, Anleitung |
|---|---|---|---|---|
| D1 | Externe Prüfung des Konsens-Kerns beauftragen | 03.11.2026 | offen | Pflicht vor einem zweiten Erzeuger (Befund H3). Anfrage: `docs/AUDIT_ANFRAGE.md`, Prüfauftrag: `docs/BLOCK_ANWENDEN_INVARIANTEN.md`. Hebt den Feature-Stopp auf. |
| D2 | Ein zweiter, technisch fähiger Mensch liest Kern-PRs vor dem Merge | 02.12.2026 | offen | Zum Beispiel eine bezahlte Go-Entwicklerin für ein paar Stunden pro Woche. |
| D3 | Eine Ökonomin oder ein Ökonom liest die Wirtschaftsregeln gegen | 03.10.2026 | offen | `WIRTSCHAFT_ZAHLENPRUEFUNG.md`, `GRUNDPFEILER.md` |
| D4 | Über die PRs der Fehlerbehebung entscheiden | 02.12.2026 | erledigt 03.12.2026 | Antwort: „Alles ausdrücklich erlauben“. PRs offen: Aequitas-App #159, biometric #134, proof-server #37, Doku-PR in Aequitas. Die sechs Kern-Commits folgen je einzeln, ein PR pro Tag (Übergabe). |
| D5 | Fertige PRs mergen oder der Sitzung das Mergen erlauben | 03.12.2026 | erledigt 03.12.2026 | Deine Antwort: „Mergen und App bauen sobald fertig“. Seitdem mergt die Sitzung selbst, **immer mit „Squash and merge“** und der vollen SHA (A14), nur bei grüner, fertiger CI und mit einem Prüfkommentar einer anderen Sitzung ohne hohen oder mittleren Befund. Bei Kern-PRs gilt zusätzlich Regel 3 aus `AGENTS.md`: höchstens einer pro Tag, frühestens am Kalendertag nach dem Öffnen, nie zwei zusammen. **Ausnahme vom 04.12.:** „Alles Kerne auf einmal nicht ein pro Tag“. Für Kern 2 bis 9 galt Regel 3 nicht, auch nicht ihr Richtwert von etwa 400 Zeilen („Ja, gilt auch für die 400 Zeilen, alles in einem PR“, 04.12. in der Prüfsitzung von #715): #712 ging am Tag des Öffnens, Kern 3 bis 9 kamen als ein PR ohne Abkühlzeit (#716, ein Commit je Kern, geprüft Commit für Commit). Für spätere Kern-PRs gilt Regel 3 wieder, außer du sagst es anders. **Ausnahme vom 04.12. abends** (nach #718): „Alle offenen Punkte fixen und du darfst bis wirklich alles sauber, korrekt und fehlerfrei ist mergen ohne abkühlpjase“, davor für #718: „Ich erlaube dir zu mergen“. Damit entfällt die Abkühlzeit für die Kern-PRs der Fehlerbehebung, bis die Liste der Übergabe abgearbeitet ist. Es bleiben: ein Kern-PR je Thema, etwa 400 Zeilen, CI grün und fertig, Prüfkommentar einer anderen Sitzung ohne hohen oder mittleren Befund; jeder PR zitiert den Wortlaut. **Seit 05.12.:** „Auch kleine und niedrige Befunde direkt lösen wenn sie auftreten nicht tolerieren“. Jeder Befund der Prüfung, auch niedrig oder Hinweis, wird im selben PR behoben und von einer anderen Sitzung nachgeprüft, bevor gemergt wird. Für #735 sagtest du am 05.12. abends „Mergen“, bevor die zwei Hinweise der fünften Nachprüfung behoben waren; sie kommen als eigener Kern-PR. Veröffentlicht wird weiter nur auf dein ausdrückliches Wort. **06.12. nachmittags** (eine Sitzung ohne Werkzeuge für eine eigene Prüfsitzung und ohne Go 1.27.4): Auf ihre Frage „Wer soll #742 und danach 2a/2b prüfen? In dieser Sitzung fehlen die Werkzeuge, um eine eigene Prüfsitzung zu erreichen.“ hast du „Prüf-Agent hier (Empfohlen)“ gewählt: Ein getrennter Agent mit frischem Kontext prüft, sieht nur Diff und Dateien und committet nichts; die Sitzung postet seinen Text mit Herkunft. Auf „Hier lässt sich Go 1.27.4 nicht laden, also gibt es keine lokalen Tests und Gegenproben. Wo sollen 2a und 2b laufen?“ hast du „Hier, CI als Maßstab (Empfohlen)“ gewählt. |
| D6 | Patches der Sitzungen vom 06.12. einer neuen Sitzung anhängen, falls du sie hast | 06.12.2026 | offen | Die Zweige `lokal/…` (`flush-test-fest`, `replaymu-auf-1b`, `goexit`, `commit-neustart`, `commit-schnellpfade`, `commit-schnappschuss`, `wurzel-wettlauf`) lagen nur im Container der Sitzung vom 06.12. früh und sind mit ihm weg. Laut ihrer Übergabe hat sie dir die Patches geschickt; ob sie angekommen sind, weißt nur du. Ohne Patch baut die Sitzung neu (Übergabe), der Patch spart nur Zeit. `flush-test-fest` ist neu gebaut (#741, übernimmt #740), `replaymu-auf-1b` ersetzen 2a und 2b. `schritt2a.patch` und `schritt2b.patch` (Sitzung vom 06.12. vormittags, Übergabe, Schritt 2) sind am 06.12. angekommen, danke; bitte aufheben, bis 2b gemergt ist. Ebenso angekommen ist `uebergabe_2a_2b.tar.gz` (06.12. nachmittags: beide Commits auf `main` nach #741, PR-Entwürfe, Prüfauftrag, Gegenproben, Läufe); bitte ebenfalls aufheben, bis 2b gemergt ist. Am 06.12. nachmittags hat dir die Sitzung `session_011TNNxCKpfFUbKcyPB7x9V5` zwei neue Patches geschickt: 2a und 2b auf `main` nach #741, mit derselben patch-id wie `schritt2a.patch` und `schritt2b.patch` (die auf `7ccf6935` beruhen) und mit dem Commit-Text dieser Sitzung; ob sie angekommen sind, weißt nur du. Bitte bis zum Merge von 2b aufheben. Am 06.12. um 16:21 UTC hat dir die Sitzung `session_01Y8yGdtRxynjssujM1ZZS2i` (#745) `schritt2b_neu.patch` geschickt: 2b, von ihr neu gebaut, weil ihr die alten Patches nicht vorlagen, lokal auf #744. Um 16:55 UTC folgte `schritt2b_neu_2.patch`, die Fassung nach den Gegenproben auf dem Kopf `4574127` von #745; sie ersetzt die von 16:21 UTC und ist der Kern-Commit von #746. 2a und 2b sind gemergt (#745, #746); ihre Patches braucht es nicht mehr. Um 17:15 UTC folgte `produceblock.patch` (Kern-PR `ProduceBlock`, `OFFEN.md` 06.12.), um 17:23 UTC `produceblock_2.patch`; der ersetzt ihn und ist der Kern-Commit von #747. Bitte aufheben, bis #747 gemergt ist. Offen sind noch die Patches zu `goexit`, `commit-neustart`, `commit-schnellpfade`, `commit-schnappschuss` und `wurzel-wettlauf`. **Stand 07.12., nach dem Merge von #751:** #747 und #751 sind gemergt; ihre Patches braucht es nicht mehr. `goexit`, `commit-neustart`, `commit-schnellpfade` und `commit-schnappschuss` hat die Sitzung `session_01TjisVz594BShpXhZ1wT9xe` neu gebaut (Schritt 9: #751; 5a, 5b und 5c liegen in der Historie ihres Zweigs auf GitHub); deren alte Patches braucht es auch nicht mehr. Offen bleibt nur der Patch zu `wurzel-wettlauf`; ohne ihn baut die Sitzung neu. |

## E. Betrieb und Netz

| # | Punkt | Seit | Status | Fertig heißt, Anleitung |
|---|---|---|---|---|
| E1 | Zweiter, unabhängiger Knotenbetreiber | 03.10.2026 | offen | **Erst nach D1** (H3). `docs/ZWEITER_KNOTEN_GESUCHT.md` |
| E2 | Zwei-Personen-Test: dieselbe Person auf zweitem Gerät wird abgewiesen, eine andere kommt durch. Damit die Schwelle kalibrieren | 01.09.2026 | offen | `docs/DOPPELREGISTRIERUNG_TEST.md` |
| E3 | Aufnahmen für die Lebendigkeit (Deepfake), Schwellen nach mindestens 20 echten Registrierungen | 14.09.2026 | offen | `docs/BETA_BEREITSCHAFT.md`, Abschnitt 0a |
| E4 | Altersmodell messen und freigeben, erst dann `ALTERSPRUEFUNG=erzwingen` | 03.10.2026 | offen | `aequitas-biometric-beta/docs/ALTERSMODELL.md`: am 03.10. nicht freigegeben. |
| E5 | Play Store: Konto, 12 Tester über 14 Tage, Bildschirmfotos | 13.09.2026 | offen | Texte und Anleitung liegen in der App: `store/PLAY_STORE.md`, `store/play/`. |
| E6 | Eintrag der Chain-ID 19260930 bei ethereum-lists einreichen | 17.10.2026 | prüfen | `docs/ETHEREUM_LISTS_PR.md` |
| E7 | **Umzug von C1 auf einen kleineren Server am 23.12.2026** | 22.11.2026 | offen | Ablauf, Abnahme und Rückweg: `docs/UMZUG_C1_2026-12-23.md`. Bis 22.12.: messen, bestellen, prüfen, proben, DNS-TTL senken, Sicherungen. Der Ziel-PR ändert auch Kern-Dateien (`p2p.go`, `sync_blocks.go`). Deshalb gilt Regel 3 aus AGENTS.md: spätestens am 22.12. öffnen, eigene Sicherheitsprüfung, am 23.12. kein anderer Kern-PR. |
| E8 | App 1.35.1 signieren und veröffentlichen | 04.12.2026 | erledigt 04.12.2026 | Release v1.35.1 aus Lauf 47287012757 (Tag auf `767c761`): nach deiner Freigabe signiert und auf dein Wort („Ja veröffentlichen“) veröffentlicht, Lauf 47350659530 von `release-apk.yml`. |
| E9 | Vor dem nächsten Deploy des Knotens prüfen, dass er seinen Proxy per Name findet | 04.12.2026 | offen | Seit #723 glaubt der Knoten `X-Forwarded-For` nur noch vom eigenen Proxy: Einträge in `VERTRAUTER_PROXY`, ohne Variable der Containername `aequitas-caddy`. Vor dem Deploy, spätestens beim Umzug (E7): `docker exec aequitas-node getent hosts aequitas-caddy` muss eine Adresse zeigen. Sonst `VERTRAUTER_PROXY` auf den Namen oder die feste Adresse des Proxys setzen. Ohne das zählen alle Nutzer hinter Caddy unter einer Adresse und laufen gemeinsam in die Grenzen je Absender (Log `[GRENZE] ⚠ eigener Proxy nicht aufloesbar`). Seit dem Deploy vom 07.12. (`ddf5b32`, E12) läuft #723 auf C1; die Prüfung ist also schon jetzt fällig. Am 11.12. liefen vier Deploys (`5cdb9b6`, `f58eb85` und zweimal `68ca8fe`; E12, E13); steht hier kein Ergebnis, ist die Prüfung weiter fällig. |
| E10 | Vor E1 entscheiden: Ausnahme vom Feature-Stopp für eine Konsensänderung des Quantengelds mit Stichtag (Befunde B1 und B2 in `OFFEN.md`) | 06.12.2026 | offen | Heute ohne Wirkung, solange nur C1 Blöcke erzeugt; mit einem zweiten Erzeuger kann ein einzelner Block die Frist eines Nachweises (P4) schließen und kurze Fristen von W und S sofort ablaufen lassen. Vorschlag der Sitzung „Quantengeld“: ein kurzes Buchspiel (120 s, wie bei der Bestellung) für alle Arten von W und S, deren Buchzeit eine Frist beginnt oder beendet, ab einem Stichtag mit Deploy-Wächter. Fertig heißt: Du gibst die Ausnahme mit ausdrücklichen Worten (sie steht dann wörtlich im PR) oder lehnst ab; die Spezifikation kommt vorher nach `forschung/`. Der Test, der B1 zeigt, liegt als Patch bei dir (`b1_nachweis_ende_test.patch`, Chat der Sitzung „Quantengeld“ am 06.12.); er gehört in den PR der Abhilfe. |
| E11 | Entscheiden: Grenze für lebende W-Noten und S-Token je Mensch (Befund B3 in `OFFEN.md`) | 06.12.2026 | offen | Heute kann ein Mensch mit 16 AEQ alle 16 Plätze einer Art belegen und weitere Ausgaben sperren. Möglich ohne Konsensänderung: Der Dienst von C1 zählt je Ausgeber auch die lebenden Noten und Token (Weg A; Weg B bleibt offen). Mit Konsensänderung (Ausnahme vom Feature-Stopp): eine Grenze je Mensch auf der Kette oder eine Laufzeit. Fertig heißt: Du wählst einen Weg oder nimmst das Restrisiko hin. |
| E12 | Entscheiden: den Knoten neu ausrollen (Läufe 48080850880, 48775531467 und 48829643453 von `deploy-c1.yml`) | 11.12.2026 | erledigt 11.12.2026 | **Am 11.12. zweimal ausgerollt, den dritten Lauf hast du abgelehnt.** Wie hier beschrieben, baute jeder freigegebene Lauf den Stand von `main` zur Zeit der Freigabe, nicht den Commit seiner CI (`OFFEN.md`, neu 11.12.): (1) Lauf 48080850880 (CI an `fe544cf1`, wartete seit dem 08.12.), freigegeben um 16:44 UTC, baute `5cdb9b6` (#777; Zeile „Stand: 5cdb9b6“ in Job 147538961349). (2) Lauf 48775531467 (CI an `c4f46601`), freigegeben um 17:13 UTC, baute `f58eb85` (#778; Zeile „Stand: f58eb85“ in Job 150154286141). Danach nahm C1 an, und die Höhe stieg (2244614 → 2244644). Den Baum von `f58eb85` hat die CI von #778 geprüft: 16 von 16 Prüfungen grün am Kopf `34cc8944` mit demselben Baum, darunter govulncheck; das Image baut mit Go 1.27.5 (`Dockerfile`). C1 läuft damit seit 17:15 UTC mit allen Kern-PRs bis #778; vorher lief `ddf5b32` (07.12.). (3) Lauf 48829643453 (`f58eb851`, nach #778, CI 8 von 8 grün) hast du um 17:39 UTC abgelehnt (Job 150171075628); er hätte denselben Stand ein zweites Mal gebaut. Kein Lauf wartet mehr. **Bis zum Merge des Deploy-Fixes** (`OFFEN.md`, neu 11.12.) baut jeder freigegebene Lauf weiter `main` zur Zeit der Freigabe. Ein Merge, der etwas ins Image bringt (Pfade in `deploy-c1.yml`), startet einen eigenen Lauf; ein Merge nur mit Tests, Workflows, `scripts/` oder Doku startet keinen. Gib einen Lauf frei, wenn seine CI grün ist und kein neuerer dahinter wartet; die Zeile „Stand: …“ im Log seines Jobs `c1` muss dann seinen Commit zeigen. E9 und B2 gelten für den laufenden Stand weiter. |
| E13 | Entscheiden: den Deploy-Lauf nach dem Merge des Deploy-Fixes (#784, gemergt mit #790) freigeben oder ablehnen | 11.12.2026 | erledigt 12.12.2026 | **Freigegeben am 12.12.:** Lauf 48909404983 von `deploy-c1.yml` (Commit `96e4f487`, #790, neues Skript), Job `c1` von 06:47 bis 06:49 UTC grün. Im Log stehen „Laufender Stand 189e9af (git_commit aus /api/status) ist 96e4f48 oder ein Vorfahre davon“, „Stand: 96e4f48“, „C1 nimmt an.“ und in der Nachkontrolle „Stand 96e4f48 passt zu 96e4f48“. C1 läuft seitdem mit `96e4f48`. Davor lief der Lauf 48902932416 (nach #789, altes Skript; freigegeben um 00:38 UTC, „Stand: 189e9af“). Hier stand der Punkt bis zum 12.12., 07:50 UTC noch als offen. **Für spätere Läufe** von `deploy-c1.yml` (etwa nach #791 der Kern-Sitzung): Jeder baut genau den Commit, den seine CI geprüft hat, und nur, wenn C1 mit diesem Commit oder einem Vorfahren davon läuft. Freigeben, wenn die CI des Laufs grün ist, der Lauf auf `main` steht und kein neuerer dahinter wartet; einen älteren, der noch wartet, ablehnen (der neue enthält dessen Commit). Bricht ein Lauf ab („ABBRUCH vor dem Bau, der Knoten bleibt, wie er ist: …“), bleibt C1 unverändert; schick mir die Zeile. Nur beim Abbruch „… keinem Commit auf main eindeutig zuzuordnen“ gibt es einen Ausweg: `deploy-c1.yml` von Hand mit `ohne_rueckschritt_schutz=ja` starten. Scheitert die Nachkontrolle, nimmt der Lauf das Image von vorher zurück. E9 und B2 gelten weiter. |
| E14 | Entscheiden: App 1.35.2 (75) veröffentlichen | 11.12.2026 | erledigt 11.12.2026 | **Veröffentlicht am 11.12. um 23:52 UTC** als Release v1.35.2: Lauf 48901173463 von `release-apk.yml` aus dem Bau 48889235520 von `build-apk.yml` (Commit `d1f341d`, App #181; `signieren` nach deiner Freigabe von `app-signatur`). Der Schritt „Lauf pruefen“ (`scripts/release_lauf_pruefen.sh`) war grün. Hier stand der Punkt bis zum 12.12. noch als offen. Neu gegenüber 1.35.1: Einträge im iOS-Schlüsselbund ans Gerät gebunden (App #173, #175); Speicher-, Lese- und Netzfehler meldet die App als solche, nicht als falsche Phrase, und überschreibt nach einem Lesefehler keine Wallet (App #177, #178, #180); Wallet-Tests (App #181); Wächter im Android-Bau (App #164 bis #171); Audit (App #172). Das sichere Senden aus dem Tresor (QA1a, App #183) ist nicht drin; es kommt mit 1.35.3 (76), E15. |
| E15 | Freigeben: App 1.35.3 (76) signieren, dann entscheiden: veröffentlichen | 12.12.2026 | offen | Auf dein „App bauen“ vom 12.12. **Stand 08:30 UTC:** Der Bau ist fertig: Lauf **48947579335** von `build-apk.yml` (`release`), `aequitas-app` am Commit `5be73bd` (App #184); der Job `build` ist um 08:28 UTC grün geworden. Der Job `signieren` wartet. **Freigeben:** Umgebung `app-signatur`, auf der Seite des Laufs. Die Version ist 1.35.3 (76), denn v1.35.2 ist veröffentlicht (E14), und `scripts/release_lauf_pruefen.sh` gibt nur einen neueren Tag frei. Neu gegenüber 1.35.2: das sichere Senden aus dem Tresor (QA1a, App #183: Prüfung vor dem Senden, Frist, „unklar“ statt „nicht gesendet“, kein doppeltes Zahlen), Senden und Unterschreiben nur aus dem angezeigten Tresor (QA1a2, App #184), und der Wiederherstellungscode einer Wallet lässt sich wieder hinterlegen (seit App #129 meldete die Seite dafür „kein Tresor“; App #184). Noch nicht drin: QA1a3 (App #185, in Prüfung). In 1.35.3 wie schon in 1.35.2 fragt die App vor dem Seed des Tresors nicht nach der Gerätesperre, wenn der Seed ohne Biometrie-Pflicht liegt: weil das Gerät beim Einrichten keine Biometrie hatte, auch wenn sie später dazukam. Das Entfernen der Wallet löscht den Seed noch nicht. QA1a3 kommt mit dem nächsten Bau. Veröffentlicht wird nur auf dein Wort; dann startet die Sitzung `release-apk.yml` mit diesem Lauf, und `scripts/release_lauf_pruefen.sh` prüft ihn. |

## F. Quantengeld und Geparktes

Am 02.12.2026 hast du Quantengeld und andere neue Funktionen geparkt, bis die
Fehler behoben sind. Deine Antwort vom 04.12.2026 auf den Vorschlag, danach
außerhalb des Kerns (`forschung/`) mit Quantengeld und Quantensicherheit
weiterzumachen: „ja ist mir recht“. Für F5 gab es damit bis zum 11.12.2026
keine Ausnahme vom Feature-Stopp (seitdem Teil des Umbaus, F12).

Am 06.12.2026 hast du das Quantengeld wieder aufgenommen: „Bitte Bau beim
Quantengeld weiter und versuche umsetzbare Lösungen für die Hauptprobleme zu
finden damit das Quantengeld auch bald gelauncht werden kann“. F1, F2 und F8 bis
F10 sind darum offen, F7 ist erledigt, F11 kam am 08.12.2026 dazu. Der Plan dazu
steht in `forschung/quantengeld/UEBERGANG.md`, Abschnitt 10, nach deiner Vorgabe
„Hab kein Kapital für hohe Investitionen“: Keiner dieser Punkte kostet Geld. Der
Feature-Stopp im Kern gilt weiter.

Am 11.12.2026 abends hast du die Umstellung beschlossen: „Es soll komplett auf
Quantengeld umgestellt werden. Also gar keine andere Auswahl mehr“, „Das muss
alles vollständig auf Website und App implementiert werden“, „Es soll richtig
Quantengeld sein. Für alles wo es heute noch keine Lösung gibt Umwege bauen.
Aequitas ist nur noch Quantengeld“, „Die Lücken müssen alle geschlossen werden.
Das muss alles Alltagstauglich sein“ und zur Wallet mit zwei Fächern (Konto im
Tresor, Token) „Das soll auch implementiert werden“ und „Senden muss auch möglich
sein“. Gewählt hast du drei Optionen, deren Text die Sitzung geschrieben hat:
„Alles im Tresor“ („Jede Wallet ist nur noch quantensicher (ML-DSA), keine
klassische Wallet mehr zur Wahl. Senden, Grundeinkommen, Prüfer, Wächter,
Treuhand, Unternehmen gehen vom Tresor aus. Machbar, braucht aber neue
Transaktionsarten im Kern.“), „Ja, Ausnahme“ („Ausnahme vom Feature-Stopp im Kern
für die Umstellung auf Quantengeld (Website und Kette). Kern-PRs der Umstellung
einzeln nach Regel 3, abgestimmt mit der Kern-Sitzung, nie in Dateien ihrer
offenen Arbeit.“) und „Sofort nur Quantengeld“ („Die klassische Überweisung
verschwindet sofort aus App und Website. Ist kein Token frei oder die Rechenzeit
aufgebraucht, wartet die Zahlung oder scheitert.“). Die Sitzung liest „Senden muss
auch möglich sein“ so: Senden bleibt, aus dem Tresor (quantensicher); nur die
klassische Überweisung fällt weg. Für die Umstellung gilt eine Ausnahme vom
Feature-Stopp im Kern, sonst gilt er weiter. Jeder Kern-PR der Umstellung zitiert
den Text der Option „Ja, Ausnahme“ (F12).

Danach am 11.12.2026 abends: „1 Kern Änderungen pro Tag vorerst aufheben bis der
Umbau erledigt ist“. Gewählt hast du „Auch aufheben“ („Ein Kern-PR des Umbaus darf
am selben Tag gemergt werden, sobald die CI grün und fertig ist und die getrennte
Prüfung ohne offenen Befund vorliegt. Je Thema bleibt es ein PR mit etwa 400
Zeilen.“) und „Ja, ganzer Umbau“ („Kern-PRs für Token, Website und den Tresor für
alle, bis der Umbau erledigt ist.“). Auf die Frage, was gilt, wenn beim Senden kein
Token frei ist, kamen zwei Gegenfragen: „Wieso freier Token? Es sind doch immer
welche im Umlauf ?“ und „Wieso nur 16 zeitgleich ? Es sollen ja 1000 für die
Registrierung vergeben werden. Das muss optimiert werden und analysiert werden“
(F13).

| # | Punkt | Seit | Status |
|---|---|---|---|
| F1 | Preprint zum Quantengeld bei IACR ePrint einreichen, danach Vorlage 4 (`forschung/quantengeld/ANSCHREIBEN.md`) verschicken. Davon hängen Partner, Gerät und Gutachten ab | 02.12.2026 | offen (wieder seit 06.12.2026) |
| F2 | Präparatorinnen für Weg B, mindestens 12 (`docs/PILOT_PRAEPARATORINNEN_GESUCHT.md`); Partner mit Einzelphotonen-Aufbau für Weg C, kostenlos über eine Abschlussarbeit oder ein Praktikum an einer Uni (`forschung/quantengeld/ANSCHREIBEN.md`, Vorlage 5) oder über Kent und Bristol (Vorlage 4), beides nach F1; später ein Konto für eine Ionenfalle (kostenlos: AQT über Open Quantum, 50 $ je 90 Tage). Plan ohne Kapital: `forschung/quantengeld/UEBERGANG.md`, Abschnitt 10 | 17.11.2026 | offen (wieder seit 06.12.2026) |
| F3 | Iris: Referenzscanner kaufen, vorher drei Fragen an den Hersteller (`forschung/iris-station/`) | 02.12.2026 | geparkt |
| F4 | Mitbestimmung: Stichtag angehalten, Wahl Fahrplan #4 oder #6 | 02.12.2026 | geparkt. Ein neuer Stichtag fällt unter den Feature-Stopp. |
| F5 | PQ Stufe 1: `pq_ab_unix` setzen, nachdem eine echte Registrierung gültige PQ-Unterschriften gezeigt hat | 28.11.2026 | offen, Teil des Umbaus seit 11.12.2026 („Ja, ganzer Umbau“, F12). Vorher geparkt, weil eine Aktivierung im Kern unter den Feature-Stopp fiel. |
| F6 | Förderung | 27.11.2026 | ruht (deine Entscheidung vom 27.11.) |
| F7 | Entscheiden: R7-Nachweise dauerhaft archivieren (heute nur 90 Tage als Artefakt). Mit ja baut die Sitzung das außerhalb des Kerns als eigenen PR; dem Archiv muss niemand glauben, jeder Nachweis wird gegen die Kette nachgerechnet (`UEBERGANG.md`, P3) | 06.12.2026 | **erledigt** 08.12.2026: abgelegt als Release [`quanten-s-nachweis-a5acd868…`](https://github.com/hanoi96international-gif/Aequitas/releases/tag/quanten-s-nachweis-a5acd86829f9b42e88e1f53c537e20f364bdc498f9e62919fc7fdfd5b161ab0f) (Tag auf `f57dcb84`, #759) im Lauf 47996852816, nach dem Lauf 47996538976 ohne Ablegen. Jeder rechnet ihn mit `scripts/quanten_s_archiv.py pruefen` nach. Dein Ja vom 07.12.2026, ausdrücklich auch zum öffentlichen Ablegen: „Ja Erlaubnis erteil für a3“, am Abend bestätigt: „Ja, mergen und ablegen“. Die Frist 19.02.2027 (Verfall der Artefakte) ist damit gegenstandslos. Zum Text des Releases: F11 |
| F8 | Anschreiben an den BMFTR-Verbund verschicken (`forschung/quantengeld/ANSCHREIBEN.md`, Vorlage 2): Speicher für Variante W | 18.11.2026 | offen, nach F1; gehört zu Stufe 3 (`UEBERGANG.md` Abschnitt 6) |
| F9 | Gutachten zum Quantengeld: eine Gutachterin oder einen Gutachter für `docs/QUANTENGELD_PRUEFAUFTRAG.md` finden | 18.11.2026 | offen. Vor Stufe 2; der Preprint (F1) ist der Weg dahin |
| F10 | Kostenloses Testkonto bei IQM Resonance (Starter) für den zweiten Anbieter in Weg B (Schritt B2 in `UEBERGANG.md` 10). Den Schlüssel nur als Secret der Umgebung eintragen, nie in den Chat | 06.12.2026 | offen, wenn B2 dran ist |
| F11 | **Wichtig:** Den Text des Releases `quanten-s-nachweis-a5acd868…` von Hand berichtigen, etwa eine Minute. Dein Ja vom 08.12.2026: „Ja, mit Vermerk“. Eine Sitzung darf Releases nicht ändern (GitHub antwortet 403, „not permitted for this session type“). So geht es: [Formular „Edit release“](https://github.com/hanoi96international-gif/Aequitas/releases/edit/quanten-s-nachweis-a5acd86829f9b42e88e1f53c537e20f364bdc498f9e62919fc7fdfd5b161ab0f) öffnen; „an der gewählten Stelle 0 0 bei 283.“ durch „an der gewählten Annahmestelle 0: 0 Fehler bei 283 Treffern.“ ersetzen; am Ende nach einer Leerzeile „Text berichtigt am TT.MM.JJJJ; Tag und Dateien unverändert.“ mit dem Datum des Tages anfügen; sonst nichts ändern, kein Haken bei „latest“ oder „pre-release“; „Update release“. Danach prüft eine Sitzung Text, Tag, Dateien, dass das Release keine Vorabversion ist und dass `latest` weiter `app-v1.3.3` ist. Die Zahlen im Release stimmen; das Skript ist seit #760 berichtigt. Das Release ist nicht unveränderlich (`immutable: false`). Dem Archiv muss trotzdem niemand glauben, `pruefen` rechnet gegen Wurzel und Proben auf der Kette nach | 08.12.2026 | **offen**, du; am 09.12.2026 um 21:10 UTC stand dort noch der alte Text, Erinnerung im Gespräch am selben Abend |
| F12 | Bestätigen, mit eigenen Worten: die Ausnahme vom Feature-Stopp im Kern für die Umstellung auf Quantengeld (Text der Option „Ja, Ausnahme“ oben). Die Prüfung von #788 hielt eine eigene Bestätigung für eindeutiger als eine gewählte Option. Dazu: Gilt sie auch für den Tresor-Teil („Alles im Tresor“, damit auch PQ Stufe 1, F5)? | 11.12.2026 | erledigt 11.12.2026. Deine Worte: „1 Kern Änderungen pro Tag vorerst aufheben bis der Umbau erledigt ist“. Gewählt: „Ja, ganzer Umbau“ (auch der Tresor für alle, F5) und „Auch aufheben“ (keine Abkühlzeit). Jeder Kern-PR des Umbaus zitiert das, je Thema einer, etwa 400 Zeilen, CI grün und fertig, getrennte Prüfung. |
| F13 | Entscheiden: Was gilt, wenn beim Senden kein frischer Token da ist? Vorschlag der Sitzung: Token bleiben im Umlauf (wer mit einem Token bezahlt wird, bekommt wieder einen; das Netz hält einen Vorrat, den Sammelläufe auf dem Quantenrechner auffüllen). Ist der Vorrat leer, geht die Zahlung quantensicher aus dem Tresor, damit Senden immer geht. Vorher analysiert die Sitzung die Grenze von 16 lebenden Token, wie du es verlangt hast (Plan `forschung/quantengeld/UMSTELLUNG.md`). | 11.12.2026 | offen |
