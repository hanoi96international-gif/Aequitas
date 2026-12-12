# Beta-Bereitschaft — Prüfung vom 14.10.2026, Stand 11.11.2026

> **Archiv seit dem 02.12.2026.** Diese Liste wird nicht mehr gepflegt und passt
> teils nicht mehr zum heutigen Stand. Alles, was offen ist, auch was nur der
> Betreiber tun kann, steht seit dem 12.12.2026 in **`docs/OFFEN.md`** (Abschnitt 10
> dort sagt, wo das Offene aus dieser Datei steht).

Geprüft wurden alle vier Repos: Kette, App, Biometrie und Proof-Server. Die
Fragen waren:

- Funktioniert es?
- Ist es sicher?
- Ist es schnell?
- Ist der Weg zu mehr Validatoren frei?

Dieses Dokument hält fest, was **erledigt** ist, was **im Code offen** ist und
was **nur der Betreiber** tun kann.

Maßstab ist AGENTS.md, „Sicherheit — Launch-Massstab“. Jede Änderung unten
hatte eine getrennte Sicherheitsprüfung. Das Ergebnis steht als Kommentar im
jeweiligen PR.

## 0. Live-Stand 11.11.2026

Gelesen am 11.11.2026 um 20:40 UTC, und zwar von `aequitas.digital/api/status`
und `/api/app-version`. Abschnitt „Live-Stand 01.11.“ darunter ist Verlauf.

| Bereich | Stand |
|---|---|
| Kette | Höhe ~1.831.000, Commit `cf930f6` (= `main` ohne die reine Ausroll-Sperre #475), 1 Mensch, Geldmenge 1.000 AEQ, Abweichung 0. Ein Erzeuger (C1), `erzeuger_ohne_bindung` leer, Register-Vertrag v8. |
| Registrierung | Bescheinigung im Konsens aktiv, Quorum 1, Modus `test`. Coordinator `d3c46a77`, Bezeuger `a73580d9`. |
| Umzug | Seit 08.11. 18:00 UTC aktiv. Seit 09.11. 18:00 UTC gilt ein Wiederherstellungscode je Wallet, nicht änderbar (`umzug_code_fest`). **Ab 12.11.2026 18:00 UTC** zählt beim Umzug mit Code nur der zuletzt angelegte Code (`nur_letzter_code_ab` = 1794506400); Wallets mit mehreren alten Codes sind damit eindeutig. Nach dem Stichtag einmal live prüfen: `/api/umzug?adresse=…` zeigt `codes_gueltig` = 1. |
| App | Release **v1.18.5**. Der Knoten meldet sie an die App (Update-Meldung). Er fragt GitHub nur, wenn jemand `/api/app-version` aufruft, höchstens alle 30 Minuten, nach einem Fehlschlag nach 2 Minuten, und einmal beim Start. Gemergt und noch nicht gebaut: 1.18.6 (App #62: Fehlertexte beim Umzug, „Code doch angekommen“, O/I/L im Code) und App #63 (glob/minimatch, nur Build). |
| Abhängigkeiten | Go 1.26.11 (GO-2026-6859). Biometrie: setuptools 84.2 (Vergleichsdienst neu ausgerollt). App, `npm audit --omit=dev`: übrig sind nur zwei Pakete, beide im Build: `image-size` (Metro übergibt einen Pfad, den 2.x nicht kann) und `deepmerge` (kein Fix). `decode-uri-component` liegt als eigene Fassung in `vendor/` und läuft in linearer Zeit. |
| Ausroll-Sperren | Jeder Stichtag hat eine Sperre in `.github/neustart/`: B1b, Umzug, Code-Regeln, letzter Code, Verifier. Sie hält an, wenn die Antwort des Knotens kaputt ist oder eine Zahl nicht streng passt (#475). |
| Rechtstexte | `/impressum` und `/datenschutz` antworten weiter **404**. |

**Grenzen, die bleiben, solange es nur einen Betreiber gibt.** Alle sind
bekannt und beschrieben. Keine davon lässt sich allein mit Code beheben.

1. **Ein Erzeuger, ein Vergleichsdienst.** Fällt C1 aus, stehen Kette,
   Registrierung und App-API. Die Wiederherstellung ist geübt
   (`wiederherstellung-ueben.yml`). Abhilfe bringt
   erst ein zweiter Server mit eigenem Betreiber (`docs/VALIDATOREN_HINZUFUEGEN.md`).
2. **StateRoot-Abweichung wird nur angezeigt.** Jeder Knoten rechnet selbst
   nach. Bei einer Abweichung hält aber kein Knoten an, denn mit einem Erzeuger
   gäbe es niemanden, gegen den man abstimmen könnte. Durchgesetzt wird erst
   mit mehreren Validatoren (`docs/KONSENS_UND_AUSFUEHRUNG_2026.md`).
3. **Leiterwechsel bei genau zwei Validatoren** braucht den Schalter
   `AEQUITAS_LEITUNG_ZWEI_WECHSELN`. Ab drei Validatoren wechselt die Leitung
   von selbst (`docs/OFFEN.md`, Punkt 6).
4. **Gesichtsvergleich und Lebendigkeit sind nicht kalibriert.** Dafür fehlen
   echte Aufnahmen (`docs/DEEPFAKE_TEST.md`). Die gestaffelte Freischaltung
   schläft bis zum Stichtag 2100.
5. **libp2p nur teilweise getestet.** Die Tests decken den Aufbau ab
   (`p2p_bootstrap_test.go`) und mehrere Knoten mit echter Datenbank
   (`vier_knoten_realdb_test.go`). Der Betrieb über libp2p zwischen zwei
   echten Servern lässt sich erst mit einem zweiten Server prüfen.
6. **Durchsatz.** Gemessen sind gut 16.000 Ketten-TPS auf C1 (02.10.). Mehr
   bringt erst die verteilte Annahme mit mehreren Validatoren, und die schläft
   (`MaxInt64`). Ein Umbau vorher brächte bei einem Server nichts und wäre ein
   Konsens-Risiko.

**Was nur du tun kannst, geordnet nach Wichtigkeit.**

1. **Impressum und Datenschutz** (Blocker 3): die sieben `LEGAL_*`-Angaben,
   dann `rechtstexte-setzen.yml`. Ohne sie ist ein öffentlicher Start in
   Deutschland nicht zulässig.
2. **App 1.18.6 bauen und veröffentlichen:** `build-apk.yml` (Signier-Freigabe),
   danach `release-apk.yml`.
3. **Zweiter Server mit eigenem Betreiber.** Das ist der wichtigste Schritt zur
   Dezentralität und hebt die Grenzen 1–3 auf.
4. **Deepfake-Aufnahmen** und **Zwei-Personen-Test** (Grenze 4).
5. **DSGVO-Entscheidung** (Blocker 5). Danach eigener `MATCHER_INDEX_KEY` und
   Echtmodus.
6. **Externe Prüfung** (`docs/AUDIT_ANFRAGE.md`), **Play Store**
   (`docs/PLAY_STORE.md`), **GitHub-Organisation** (`docs/GITHUB_ORGANISATION.md`).

Erledigt seit dem 02.11. (alle mit getrennter Sicherheitsprüfung im PR):
Umzug mit Gesicht und 14 Tagen Zeitschloss (#467, Stichtag vorgezogen in #468), Code-Regeln (#472) mit
Annahme-Pause vor jedem Stichtag, Website-FAQ in 12 Sprachen (#473),
App-Version nach Neustart und Fehlschlag (#469, #470, #474), Go 1.26.11 (#474),
strengere Ausroll-Sperren (#475), App 1.18.x mit Code-Einrichtung auf der
Startseite und eindeutigen Fehlertexten (App #57–#63), setuptools 84 im
Vergleichsdienst (biometric #117).

## 0.1 Live-Stand 01.11.2026

Gelesen am 01.11.2026 mit `betrieb-pruefen-c1.yml` (Lauf 41346637556) und
`server-haerten.yml` im Modus `pruefen` (Lauf 41346634665). Beide sind grün
und lesen nur.

Es läuft **ein** Server: C1 (netcup, 188.172.229.121,
`proof1.aequitas.digital`).

| Bereich | Stand |
|---|---|
| Kette | Höhe ~968.500, etwa ein Block je Sekunde. `chain.healthy`, 1 Mensch, keine Kontostand-Abweichung. Im Knoten-Log der letzten 24 h steht kein Fehler, nur eine abgewiesene, zu schnell wiederholte Peer-Registrierung. |
| Stichtage 01.11.2026 00:00 UTC | **Strenges Nachrechnen** (`nachrechnenStrengAbUnix`): aktiv. **Lebensnachweis** (`lebensnachweisAbUnix`): aktiv, pausiert aber 395 Tage lang niemanden. Ab dem Stichtag lehnt `umlauf_alte_runde` (#440) Umläufe mit alter Rundenzeit ab. Die verteilte Annahme schläft weiter (`MaxInt64`). Issue #412, Befund 1 ist damit nicht ausgelöst. |
| Registrierung | Coordinator ok, **Quorum 1 im Einzelbetrieb** (höchstens 25 Registrierungen am Tag, heute 0). Vergleichsdienst im Testmodus (`real_data_unlocked=false`, Galerie: 1 Test-Eintrag). Proof-Server steht auf `required`, die Bescheinigung hat Form v2 und verlangt den Modus `test`. Coordinator-Schlüssel `d3c46a77`, Bezeuger `a73580d9`. |
| Grundeinkommen | Die tägliche Runde läuft (`last_distribution_round_at` 01.11.), aber der Topf ist leer (`topf_leer`). Es wird also nichts ausgezahlt. Ausgezahlt wurde zuletzt am 22.10. |
| App | Release **v1.13.0**. v1.13.1 (Staffel Tag 30, Einspruch, Antwortfrist im Widerspruch; App #47) ist gemergt und wird gebaut. |
| Server-Zugang | Seit dem 28./29.10.2026 erreichen **nur** Workflows des öffentlichen Aequitas-Repos C1, und jeder Lauf wartet auf die Freigabe in `produktion`. Die privaten Repos bauen nur Images (GHCR) und haben keinen Server-Schlüssel mehr. Ihre Server-Workflows sind entfernt (biometric #96, proof-server #30). Jede Host-Prüfung nimmt genau eine ed25519-Zeile mit festem Fingerabdruck. `lint_keyscan.py` hält das fest (#446). |
| Härtung C1 | SSH nur mit Schlüssel, root nur mit Schlüssel, root-Passwort gesperrt (L). sshd bietet nur `publickey` an. Alle 7 Container haben eine Log-Grenze. ufw ist aktiv: offen sind 22, 80, 443, 4001 und 8080 (8080 bewusst für Peers). |
| Sicherung | Ledger nachts. Biometrie und Proof-DB werden seit dem 30.10. jede Nacht erfolgreich mit `age` verschlüsselt gesichert (`backup-biometrie-verschluesselt.yml`). |
| Abhängigkeiten | Am 01.11. mit der vollständigen Go-Schwachstellendatenbank geprüft (4.731 Einträge). x/net 0.62, x/crypto 0.58, edwards25519 1.1.1 (#449). Übrig ist nur GO-2026-5932 (openpgp, ohne Fix, nicht importiert). Biometrie: `pip-audit` sauber nach pyasn1 0.6.5 (#103). Proof-Server: `npm audit` sauber nach body-parser 2.4.0 (#31). App: nur Build-Werkzeuge betroffen, dazu `decode-uri-component` über expo-router (lokaler Deep-Link-DoS). |
| Konto | GitHub-Zugang mit Passkey und Authenticator-App. UptimeRobot überwacht von außen. Alte Secrets (`Railway`, `CONTABO2_SSH_KEY` u. a.) sind gelöscht. |

**Was die Beta noch braucht.** Alles hier kann nur der Betreiber tun. Die
Reihenfolge ist ein Vorschlag.

1. **Impressum und Datenschutz** (Blocker 3): `/impressum` und
   `/datenschutz` antworten 404, alle sieben `LEGAL_*` fehlen.
   - Wer in Deutschland einen Dienst anbietet, braucht eine ladungsfähige
     Anschrift (§ 5 DDG). Wer personenbezogene Daten verarbeitet, muss einen
     Verantwortlichen nennen (DSGVO Art. 13).
   - Das muss kein Privatname sein: Eine juristische Person (UG, e. V.,
     Stiftung) kann Betreiber sein.
   - Danach `rechtstexte-setzen.yml` mit den sieben Angaben starten.
2. **Deepfake-Test** (`docs/DEEPFAKE_TEST.md`, Lage in Abschnitt 0a): 5 echte
   Aufnahmen und 3–4 Angriffe mit dem eigenen, schon registrierten Gesicht.
   Danach `bio-lebendigkeit-auswerten.yml` starten.
3. **Registrierung mit frischem Wallet** (Blocker 2): Beleg `total_humans` +1
   und `gallery_test` +1.
4. **Zwei-Personen-Test** nach `docs/DOPPELREGISTRIERUNG_TEST.md` (Blocker 4).
5. **20 echte Registrierungen** (Beta-Teilnehmer), damit WP 4 Schwellen setzen
   kann (`LEBENDIGKEIT_GEGEN_DEEPFAKES.md`).
6. **DSGVO-Entscheidung** (Blocker 5). Bis dahin bleibt der Vergleichsdienst
   im Testmodus (`real_data_unlocked=false`). Die Altersschätzung beobachtet
   nur (`modell_bereit=false`). Für den Echtbetrieb braucht der
   Vergleichsdienst einen **eigenen** `MATCHER_INDEX_KEY`. Heute wird er aus
   `TEMPLATE_ENCRYPTION_KEY` abgeleitet, und das lässt `enroll_index.py` nur
   im Testmodus zu.
7. **Zweiter Validator** (Launch, nicht Beta): Server und Betreiber kommen von
   dir (`docs/VALIDATOREN_HINZUFUEGEN.md`). Vorher den Lasttest aus der
   Schlussbemerkung von Issue #208 bestehen.

Erledigt seit dem 28.10.:

- Umgebung `produktion` mit Pflicht-Freigabe. Der Server-Zugang liegt nur noch
  im öffentlichen Repo.
- Secrets aufgeräumt.
- Überwachung von außen (UptimeRobot).
- Biometrie-Sicherung freigeschaltet.
- Zwei-Faktor-Anmeldung.

Ein zweiter Validator ist für die Beta nicht nötig, für den Launch schon
(Punkt 3.6). Bis dahin trägt C1 allein. Snapshot und Autoheal vertrauen C1,
und der Einzelbetrieb begrenzt Registrierungen auf 25 am Tag.

## 0a. Deepfake — Stand 01.11.2026

**Scharf ist heute:**

- Bildserie (mindestens 10 Bilder).
- Blinzeln.
- Kopfdreh-Aufgabe (`REQUIRE_CHALLENGE_LIVENESS`, Voreinstellung an).
- Das Standbild muss aus derselben Aufnahme stammen (`bindung.py`).

Blitzfolge, Puls, Parallaxe, Antispoof und IMU werden gerechnet und gehen in
den Lebendigkeits-Score L ein, entscheiden aber nichts.

**Was das heißt:**

- **Foto oder Video vor der Kamera** scheitert meist an Blinzeln und
  Kopfdrehung. Ein Video, das zur gewürfelten Richtung dreht, kann bestehen.
- **Ein Echtzeit-Face-Swap** dreht den Kopf mit und besteht die scharfen
  Prüfungen.
- **Eine virtuelle Kamera** (Injektion) umgeht die Kamera ganz. Die
  Blitzprüfung hält sie nicht sicher auf: Die App kennt die Farbfolge, und
  `flash_liveness.py` misst die Farbbalance des ganzen Bildes, nicht die
  3D-Spiegelung im Gesicht.

**Was den Schaden heute begrenzt:**

- Einzelbetrieb: höchstens 25 Registrierungen am Tag.
- Mengengrenzen je Adresse und je Netz.
- Duplikaterkennung: Ein Gesicht kommt nur einmal durch.
- Widerspruchsweg.

Die Staffel (200 sofort, 800 über 30 Tage) ist gebaut, schläft aber
(`stagedGrantActivationUnix` = 2100). Vor der Kalibrierung wäre jede
Registrierung gestaffelt (`LEBENDIGKEIT_KALIBRIERT`). Auch dann ist der Rest
spätestens an Tag 30 frei. Anhalten können ihn nur zwei Betreiber mit
Einspruch, und heute gibt es einen.

**Weg zu „launchfertig“:**

1. Deepfake-Test nach `docs/DEEPFAKE_TEST.md`.
2. 20 echte Aufnahmen.
3. `bio-lebendigkeit-auswerten.yml` zeigt Trennung und schlägt Schwellen vor.
4. Staffel aktivieren, dann `LEBENDIGKEIT_VERBINDLICH=true`. Reihenfolge in
   `LEBENDIGKEIT_GEGEN_DEEPFAKES.md`.

Gegen Injektion hilft am Ende nur, die Geräte-Attestierung (Play Integrity /
App Attest) ins Risiko R zu nehmen, sobald sie gemessen ist. Heute liegt sie
dort nur als Signal. Eine Blitzprüfung, die die Spiegelung im
Gesichtsausschnitt gegen den Hintergrund misst, wäre der nächste Schritt im
Vergleichsdienst. Das ist Forschung, kein schneller Fix.

## 1. Erledigt (gemergt)

| Befund | Schwere | PR |
|---|---|---|
| Checkpoints: die Sperren vor dem Stichtag gelöst; Köpfe im Snapshot; der Erzeuger schreibt den Wert in derselben DB-Transaktion wie den Block. Alles schlafend. | – | Aequitas #348–#352 |
| Validatorenliste konsensfest (Hash) und Runbook `VALIDATOREN_HINZUFUEGEN.md` | – | Aequitas #349 |
| Private Schlüssel (`RELAYER_PRIVATE_KEY`, `NODE_KEY`) standen beim ersten Start im Log. Jetzt gibt es `aequitasd schluessel`; Log-Ausgaben werden geschwärzt. | HOCH | Aequitas #353 |
| Ketten-Register (Selbstbedienung) bestimmte Vergleichsdienste und Coordinator-Schlüssel. Jetzt gelten nur die Listen des Betreibers. Der Deploy bricht ab, wenn der eigene Coordinator-Schlüssel fehlt. | BLOCKER | biometric #44 |
| Einwilligung wurde nur im Modus „real“ geprüft. Jetzt in jedem Modus. | BLOCKER | biometric #45 |
| `/challenge` füllte den Speicher ohne Grenze. Jetzt Grenze je Adresse (IPv6 je /64), Obergrenze 20 000, darüber 503. | HOCH | biometric #45 |
| Root-SSH-Workflows liefen bei Push auf einen Zweig an, ohne Umgebung und ohne Rechte-Block. Jetzt nur von Hand, in `produktion`, mit `contents: read`. | BLOCKER | biometric #46, proof-server #12 |
| `/prove`: das gemeinsame IP-Budget ließ sich mit unbescheinigten Anfragen leeren. Es zählt jetzt erst nach der Bescheinigung; höchstens 17 Signaturen. | MITTEL | proof-server #13 |
| Proof-Server: Node 20 (ohne Sicherheitsupdates) auf 22; `npm audit` meldet 0 offene Befunde. | MITTEL | proof-server #13 |

| App: Zeitgrenze für jede Anfrage (20/40/240 s), nur https, fatale Fehler werden nicht mehr verschluckt, Keystore-Passwörter nicht in der Prozessliste, keine Injection im Release-Workflow | MITTEL | App #31 |
| Ein nur lesender Knoten kann nie mehr Leiter werden; Systemaufträge (tägliche Verteilung) laufen nur beim Leiter mit Lease; kein Verteilungstag fällt aus | BLOCKER | Aequitas #354 |

| Gemerkte Peers über Neustarts, Leitungsmitglieder als Sync-Peers (höchstens 4 Plätze), ein Abgleich gibt seinen Platz nach Fehlschlägen frei | BLOCKER | Aequitas #355 |
| `/api/blocks/push`: Obergrenze 8 bzw. 2 je IP, jede Ablehnung zählt, Kopfprüfung vor dem Abruf | HOCH | Aequitas #356 |
| SSRF über URLs aus der Leitung (Weiterleitung gab Loopback-Antworten zurück) | MITTEL | Aequitas #356 |
| Verklemmung zwischen Datenbank-Pool und `cs.mu`: der Knoten stand bei 20 gleichzeitigen Aufträgen | HOCH | Aequitas #356 |
| Lesefrist auf dem libp2p-Stream; Validator-Abgleich gebündelt; Kopfgrenze im Snapshot 20 000 | MITTEL | Aequitas #356 |
| 183 Workflows nur noch mit `contents: read` | NIEDRIG | Aequitas #357 |
| Chain-ID-Wechsel 1926 → 19260930 gegen die Wiederholung alter Überweisungen, **schlafend** (Stichtag `chainIDWechselAbUnix`). Die Prüfung fand zwei Lücken, beide behoben: eine als RLP-String verpackte Transaktion bekam kein Zeitfenster, und im Bündel wurden Nonces vor der Chain-ID-Prüfung reserviert. | HOCH | Aequitas #360 |
| Replay-Mauer: drei abgewiesene Blöcke derselben Höhe lösten Selbstheilung samt `os.Exit` aus, auch Blöcke, die nur ein böswilliger Erzeuger führt. Jetzt zählt sie je Block und je Knoten, mit höchstens 64 Einträgen. Geheilt wird nur noch mit Beleg, dass das Netz den Block führt: Er kam vom Seed, oder ein anderer Erzeuger hat darauf gebaut. Missbrauch steht im Vier-Knoten-Test. | MITTEL | Aequitas #375 |
| Der Betriebsmodus („test“/„real“) steht in der Bescheinigung (Form v2); der Proof-Server zählt nur den erwarteten Modus, eine einzige Test-Aussage weist die Anfrage ab. | HOCH | proof-server #14, #18; biometric #55 |
| Chain-ID-Wechsel: App, Web (`explorer.js`, `dapp.js`) und Workflows lesen die ID vom Knoten und prüfen sie gegen die Uhr. Offen ist nur noch der Stichtag (Betreiber, Abschnitt 3 Punkt 9). | HOCH | Aequitas #370, App #32 |
| Deploy: volle CI als Pforte, Rücknahme auf das vorige Image | MITTEL | Aequitas #362 |
| GitHub Actions auf Commit-SHAs gepinnt, Dependabot hält sie aktuell | NIEDRIG | Aequitas #364, biometric #49, proof-server #15 |
| `pinningDialer`/`isAllowedPeerURL`: CGNAT (außer vom Betreiber genannt), NAT64 und Sonderbereiche werden nicht mehr gewählt | NIEDRIG | Aequitas #376 |
| Biometrie-Workflows: `inputs.*` über `env` statt direkt in `run:` | NIEDRIG | biometric #56 |
| Coordinator: alle Grenzen je IPv6-/64 (vorher je Einzeladresse: ein /64 umging `/register` ganz); offene Challenges je Netz (10) und je /48 (100), Obergrenze 100 000; X-Forwarded-For auch hinter Provider-NAT-Proxy. **Wirkt erst nach dem Coordinator-Deploy** (`deploy-coordinator-to-box.yml`, von Hand). | MITTEL | biometric #57 |
| Seed liefert nur nachgespielte Blöcke aus: Ein gepushter Block stand vor dem Nachspielen schon in `chain_blocks` und ging über `/api/blocks`, `/api/block`, `/api/blocks/by-hash` und RPC an Nachholende, die ihn dann als vom Seed geführt (`FromSync`) behandelten. | NIEDRIG | Aequitas #380 |
| Ahnen-Leerlauf: Netzfehler zählten als leere Runde, der Zähler galt prozessweit für alle Peers, und ein selbst eingetragener Peer konnte mit leeren Antworten Resync samt Neustart auslösen. Jetzt nur vollständige Antworten, je Peer und je Knoten; heilen nur, wenn ein eingetragener Seed die Historie nicht liefert. | MITTEL | Aequitas #380 |
| Push-Plätze: Wer einen der 8 Plätze belegt, muss mit mindestens 32 KiB/s senden (nach 5 s Anlauf), und kein Push hält einen Platz länger als 10 s; nach dem Rumpf liegt keine Frist mehr auf der Verbindung (sonst brach net/http den Kontext folgender Keep-Alive-Anfragen ab). Vorher hielt nur die ReadTimeout von 30 s einen tropfenden Push, und vier Adressen belegten alle Plätze. Der Abbruch zählt im Flutschutz je /64. | MITTEL | Aequitas #381 |
| App: Abfragen ruhen im Hintergrund und bei unsichtbarem Tab, laufen nie parallel, verlängern die Pause bei Fehlschlägen bis 2 min und zeigen einen Offline-Hinweis (vorher `setInterval` ohne Rücksicht auf Knoten und Akku). | NIEDRIG | Aequitas-App #33 |
| Biometrie- und Proof-Datenbanken: nächtlich auf C1 gesichert, auf der Box mit `age` an einen öffentlichen Schlüssel verschlüsselt, nur die `.age`-Datei verlässt die Box (Rückspielprobe, Host-Schlüssel nur ed25519, Image per Digest). Aktiv, sobald der age-Empfänger auf C1 hinterlegt ist (`sicherung-einrichten.yml`). | MITTEL | Aequitas #382 |
| StateRoot-Abweichungen je Produzent sichtbar (`/api/health/combined` → `stateroot_je_produzent`), alle Zähler auf 64 Produzenten begrenzt; volle Maps verdecken keinen neuen Abweichler. Konsens unverändert (Begründung im PR). | MITTEL | Aequitas #383 |
| `checkpointVorschau` sucht ohne `dag.mu`, mit Nachprüfung danach (fail-closed: kein Block in diesem Takt). Rest: `replayMu` bleibt bis 3 s gehalten. | MITTEL | Aequitas #384 |
| Vier-Knoten-Test um Snapshot-Resync, Snapshot-Fälschungen und Trusted Seeds erweitert. Gefunden und behoben: ein Elternblock wurde Spitze, obwohl schon ein Kind auf ihm stand (abweichende Spitzen, zusätzlicher tiefer Elternteil im nächsten Block). Snapshot-Import verlangt immer einen Unterzeichner. | HOCH | Aequitas #385 |
| Resync holt und prüft den Snapshot vor dem Tor (vorher war der Knoten über den ganzen Abruf, bis zu Minuten bei Drosselung, taub); nur der Austausch ist gesperrt, höchstens einer zugleich, wartet laufende Blockdurchgänge ab. Tote Zweige unter der Finalität werden nicht mehr als Spitzen gemeldet. Ein Block gilt erst als „bekannt“, wenn er nachgespielt ist. | MITTEL | Aequitas #386 |
| Biometrie-Coordinator mit #57/#58 auf C1 ausgerollt (16.10.2026); Sandbox vorher im Container als root geprüft. Schlüssel und Einzelbetrieb unverändert. | – | biometric deploy |
| Alte Actions-Logs geprüft: kein Lauf zeigt einen privaten Schlüssel im Klartext; der Ausgabeweg ist seit #353 geschlossen. Kein Schlüsseltausch nötig. | – | – |
| `zumLeiter`: POST-Rumpf höchstens 64 KiB mit eigener Lese-Frist (10 s), angekündigt zu Großes ohne Lesen abgewiesen, eine an der Server-Frist gescheiterte Verbindung wird geschlossen statt weiterverwendet. Dazu ist der WAL-Gruppen-Commit-Test unabhängig vom fsync-Tempo. | MITTEL | Aequitas #427 (löst #414 ab) |
| App: abgeschaltete Server (proof2, alte IPs) zählen in keiner Schreibweise, auch nicht aus Bauvariablen | HOCH | Aequitas-App #45 |
| go-ethereum v1.13 → v1.17.8 mit Konsens-Vergleichstest (Golden-Werte aus v1.13). Die Prüfung fand eine Spaltungslücke: Typ 3 im Sidecar-Format v1 lasen nur neue Knoten. Behoben: Typ 3 und 4 werden nie angenommen. Beleg, dass das geänderte SSTORE-Verhalten keinen Aufruf trifft: jeder zugelassene Selektor (`konsens_evm_knotenaufruf_test.go`, Golden-Werte aus v1.13 byte-gleich) und Aufrufdaten mit 1–3 Byte an V7, V8 und BioVerifier, die ohne Selektorprüfung in die EVM gelangen (`konsens_evm_kurzaufruf_test.go`). Ausgerollt mit den Deploys seit dem 15.10.2026; jeder neue Validator startet mit diesem Stand. | MITTEL | Aequitas #359 |
| Geldrechnung auf jeder CPU gleich: Go verschmolz auf arm64, riscv64, ppc64le und s390x `x*y+z` zu einer Operation mit einer Rundung (Umlauf, Grundeinkommen, Vermögensgrenze, Topfrest, Nachrechen-Toleranz). Ein Validator auf ARM hätte seit dem strengen Nachrechnen Blöcke abgelehnt. Jetzt `float64(...)` um jedes Produkt; auf amd64 bitgleich (Maschinencode verglichen). CI-Job `architektur` (`scripts/lint_fma.sh`). | HOCH | Aequitas #451 |
| Wiederherstellung geübt: `wiederherstellung-ueben.yml` spielt die nächtliche Ledger-Sicherung jeden Sonntag auf einer fremden Maschine zurück und lädt sie über denselben Weg wie `aequitasd` (Menschen da, Geldmenge geht auf, StateRoot). Erster Lauf 01.11.2026 grün: 5 Konten, 1 Mensch, 1.000,000000 AEQ. | MITTEL | Aequitas #451 |
| Blitzprüfung nach Abstand (Gesicht gegen Hintergrund), nur im Messstand; ein flacher Bildschirm, den die Ganzbild-Prüfung besteht, fällt beim Relief durch. | – | biometric #104 |

## 2. Im Code offen

| Befund | Schwere | Anmerkung |
|---|---|---|
| StateRoot-Abweichung wird nur angezeigt, der Block angenommen. | MITTEL | Abweisen ist auch im scheinbar eindeutigen Fall nicht sicher: der Root enthält die angenommenen, noch nicht verblockten Überweisungen des Produzenten. Lösbar nur per Konsensänderung (Root aus angewandten Blöcken, `KONSENS_UND_AUSFUEHRUNG_2026.md`). Sichtbar je Produzent seit #383. |
| FromSync-Ausnahmen (Sperre, Finalität) über Seed-Verbindungen ohne TLS | MITTEL | Stichtag gesetzt: ab Blockzeit 18.10.2026 00:00 UTC prüft jeder Knoten Seed-Blöcke wie gepushte (`fromsync_stichtag.go`, `docs/FROMSYNC_STICHTAG.md`). |
| Tests mit vier Knoten: libp2p nicht abgedeckt | NIEDRIG | `Start()` wählt sich bei öffentlichen Bootstrap-Knoten ein; ein geschlossenes libp2p-Netz bräuchte Bootstrap-Konfiguration im Produktionscode. Paketweite Zähler teilen sich die Instanzen im Prozess. |
| Snapshot und Autoheal vertrauen C1 | MITTEL | erst mit mehreren Unterzeichnern lösbar (zweiter Validator) |
| Deepfake-Schutz schwach | HOCH | Abschnitt 0a; Messweg `docs/DEEPFAKE_TEST.md` + `bio-lebendigkeit-auswerten.yml`; Blitz-Relief wird gemessen (biometric #104). Launch-Bericht mit Reihenfolge: Phasen und Tore |

Geklärt ohne Code: **App bio/salt** gehen nur an die beim Bau festgelegten
https-Adressen des Projekts (`API_BASE`, `API_FALLBACKS`) -- beides eigene
Knoten; „nur https“ verhindert den Abstieg.

## 3. Nur der Betreiber

Diese Punkte kann kein Code-Änderung erledigen. Sie stehen hier in der
Reihenfolge, in der sie gemacht werden sollten.

1. **Umgebung `produktion` scharf machen** (Blocker 17), in allen vier Repos. Der Proof-Server-Deploy vom 14.10. lief ohne Freigabe durch, dort sind also noch keine Prüfer eingetragen.
   - In Settings → Environments → `produktion` Prüfer eintragen.
   - Die SSH-Secrets (`BOX_SSH_KEY`, `CONTABO_SSH_KEY`, `MATCHING_SERVICE_SSH_KEY` …) dort als Environment-Secrets anlegen und die Repo-Secrets löschen.
   - Erst dann wirkt die Sperre aus biometric #46 und proof-server #12.
   - Bei einem privaten Repo im Free-Plan gibt es keine Schutzregeln.
   - Achtung: Der Proof-Server-Deploy nach einem Merge wartet dann auf eine Freigabe.
2. **Alte Logs:** geprüft am 17.10.2026 -- kein Actions-Lauf zeigt einen privaten Schlüssel im Klartext, kein Tausch nötig. Nicht geprüft: Logs vor dem 18.07.2026, Railway-Logs und `docker logs` auf den Boxen.
3. **Vor dem nächsten Vergleichsdienst-Deploy:** Der Workflow prüft jetzt selbst, ob der Coordinator-Schlüssel in `COORDINATOR_PUBLIC_KEYS` steht, und bricht sonst ab. Fehlt er, den Schlüssel in `vergleichsdienst-neuer-c1.yml` eintragen.
4. **Externe Überwachung:** Es gibt sie: `wache.yml` prüft von GitHub aus Höhe, Gleichstand, Proof-Server, Vergleichsdienst, Coordinator-Quorum und Backup-Alter und schickt bei Rot eine E-Mail; der `wachhund` auf der Box meldet alle 5 min über Telegram/ntfy. Lücke: GitHub führt den 10-min-Zeitplan nur etwa alle 4 h aus. Für Minuten-Alarm einen externen Uptime-Dienst auf `https://aequitas.digital/api/wache` setzen (antwortet bei Rot mit 503).
5. **Sicherung außerhalb der Box:** Die Biometrie- und Proof-Datenbanken liegen nur auf C1. Täglich verschlüsselt auf einen zweiten Ort sichern und das Zurückspielen einmal üben (DR-Runbook). Workflow und Skript sind gemergt (#382); offen sind der öffentliche age-Schlüssel (seit 24.10.2026 über `sicherung-einrichten.yml` fest auf C1, nicht mehr als Secret) und die Übung (`docs/BIOMETRIE_SICHERUNG.md`). Bis er hinterlegt ist, gibt es **keine** Sicherung der Biometrie außer Haus.
6a. **C1 im Validator-Register binden** (seit dem Stichtag 18.10.2026 12:00 UTC möglich, einmal): Die Bindung **beim Knoten** ist seit dem 21.10.2026 erledigt (App, `knoten-binden.yml`, Lauf 39659933383). Der Eintrag **auf der Kette** fehlt noch: Die App konnte ihn bis 1.12.9 nicht machen, nur die Browserseite `/node-binding`. Ab App 1.13.0 genügt `knoten-binden.yml` starten und in der App unter „Knoten“ einmal bestätigen; die Wallet fragt dann zweimal. Ohne Bindung schlösse der spätere Erzeugerschnitt C1 aus, und ein zweiter Validator kann sich nur neben einem gebundenen C1 sauber einreihen. Die Wache zeigt seit 20.10.2026, ob noch ein Erzeuger ohne Bindung ist (Hinweis „Erzeuger OHNE Bindung“, `erzeuger_ohne_bindung` in `/api/status`).
6. **Mehr Validatoren** (`docs/VALIDATOREN_HINZUFUEGEN.md`):
   - Server und Betreiber kommen von dir.
   - Erst ab drei Validatoren wählt die Leitung bei Ausfall selbst einen neuen Leiter.
   - Erst ab vier bestätigen Checkpoints etwas.
7. **Strenges Nachrechnen** (`nachrechnenStrengAbUnix`): Sobald `/api/wirtschaft/regeln` über längere Zeit null Abweichungen zeigt, den Stichtag per PR setzen, **bevor** ein zweiter unabhängiger Produzent zugelassen wird. Ohne ihn könnte ein fremder Produzent Geld erzeugen.
8. **FromSync-Stichtag** (`fromSyncStrengAbUnix`): gesetzt auf 18.10.2026 00:00 UTC (vorgezogen) (17.10.2026, auf deine Anweisung). Für dich bleibt: in der ersten Stunde nach `Ab` die Logs von C1 auf `[FINALITY] ✗` / `[SLASHING] ✗` ansehen, jeden neuen Validator vor dem Start mit diesem Code betreiben (spätestens 17.10.2026 23:58 UTC), und C1 keinen Seed eintragen, ohne vorher Finalität und StateRoot des Seeds zu vergleichen (sonst kann das Sync-Tor C1 nach einem Neustart anhalten, F4). Rücknahme nur über `fromSyncStrengBisUnix`: `docs/FROMSYNC_STICHTAG.md`.
9. **Checkpoint-Stichtag** (`checkpointTxAbUnix`): erst mit vier oder mehr Validatoren, nach dem Abschnitt „Einschalten“ in `CHECKPOINT_FAHRPLAN.md`.
10. **Chain-ID-Wechsel** (entschieden: neue Chain-ID 19260930):
   - ID in ethereum-lists/chains eintragen: Die Datei liegt fertig unter `deploy/ethereum-lists/eip155-19260930.json` (Name, RPC `https://aequitas.digital/rpc`, AEQ mit 18 Stellen). Als PR an `ethereum-lists/chains` unter `_data/chains/` einreichen; Schritte, Titel und Text: `docs/ETHEREUM_LISTS_PR.md`. Am 16.10.2026 war 19260930 frei; vorher erneut prüfen.
   - Stichtag gesetzt (17.10.2026): **18.10.2026, 00:00 UTC** (vorgezogen, ohne 7-Tage-Vorlauf), App 1.11.0 dazu veröffentlicht, Hinweis auf der Startseite. Für dich bleibt: den Wechsel zusätzlich in deinen Kanälen ankündigen (MetaMask-Nutzer legen das Netz neu an), nach dem Stichtag den ethereum-lists-Eintrag einreichen.
   - Den Ablauf beschreibt `docs/CHAIN_ID_WECHSEL.md`.
11. **Sybil über das Gerätegeheimnis** (`ALLOW_DEVICE_SECRET_REGISTER`): **im Code geschlossen, keine Entscheidung mehr nötig** (geprüft 20.10.2026). Eine Registrierung ohne Gesicht kommt nicht mehr auf die Kette, auch wenn eine App mit dem Schalter gebaut ist:
    - Der Knoten nimmt nur Beweise an, die aus einem `/api/prove` dieses Knotens für dieselbe Wallet stammen (`prove_provenance.go`, `REQUIRE_PROVE_PROVENANCE` ist ohne Angabe an).
    - Der Proof-Server verlangt im Betrieb eine Bescheinigung des Coordinators (`BIO_ATTESTATION_MODE=required`; ohne sie startet er nicht, `produktionsPruefung`). Der Gerätegeheimnis-Weg liefert keine und bekommt 403.
    - `wache.yml` (`.github/wache_pruefung.py`) wird rot, sobald der Proof-Server einen anderen Modus meldet.
    - Seit 20.10.2026 meldet der Knoten das Tor in `/api/health/combined` (`prove_herkunft.verlangt`), und die Wache wird rot, wenn es nicht `true` ist (vorher stand es nur in der Umgebung des Containers). Missbrauchsfälle in `scripts/lint_wache_pruefung.py`, im CI.
    - Für dich bleibt nur: `REQUIRE_PROVE_PROVENANCE=false` und einen anderen Modus als `required` nie setzen.
12. **Trusted Setup:** erledigt am 21.10.2026 (Zeremonie v4, `aequitas-proof-server/zeremonie/`). Phase 1 ist die öffentliche Perpetual Powers of Tau (80 Beiträge, kryptographisch geprüft), Phase 2 hat zwei Beiträge (flüchtiger Claude-Container, flüchtiger GitHub-Runner) und einen Beacon aus der vorher festgelegten drand-Runde 33260812. Wirksam mit dem Neustart bei null. Weitere Beiträge unabhängiger Menschen (`zeremonie/beitragen.sh`) vor einem späteren Schlüsselwechsel sind willkommen.
13. **Server:** Workflow `server-haerten.yml` (Skript `deploy/server-haerten.sh`, Wächter `scripts/lint_server_haerten.py`). Erst mit `modus=pruefen` (Voreinstellung, nur lesen) den Bericht ansehen, dann mit `modus=anwenden` freigeben.
    - Root-Passwort und SSH nur mit Schlüssel: `anwenden` setzt ein sshd-Drop-in (kein Passwort-, kein Tastatur-Login, root nur mit Schlüssel). sshd wird nur neu geladen, und erst wenn `authorized_keys` einen Schlüssel enthält und `sshd -t` besteht. Das root-Passwort wird erst gesperrt, wenn ein neuer Schlüssel-Login danach klappt und sshd nur noch `publickey` anbietet. Danach nimmt auch die Konsole des Anbieters kein root-Passwort mehr; Notzugang über dessen Rettungssystem.
    - **Erledigt am 17.10.2026 auf C1** (`anwenden`, Lauf 39032183542): SSH nur mit Schlüssel, root-Passwort gesperrt.
    - Log-Rotation für alle Container (Docker `max-size`): `anwenden` hat `/etc/docker/daemon.json` um `max-size 50m`, `max-file 5` ergänzt; Docker wurde **nicht** neu gestartet. Die Container rotieren deshalb über ihre eigenen Optionen:
      - `aequitas-node`, `aequitas-postgres`: schon über `deploy/validator/docker-compose.yml`.
      - `proof-server`: über `proof-deploy.sh` ab jedem Deploy (proof-server #20, ausgerollt).
      - `aequitas-caddy`: erledigt (25.10.2026, `neuer-server-caddy.yml`): rotiert seine Logs.
      - Danach `server-haerten.yml` (`pruefen`): Der Bericht darf keinen Container ohne `max-size` mehr nennen.
    - Port 8080 nur hinter dem Proxy öffentlich: **bleibt deine Entscheidung.** Der Workflow schließt ihn nicht, er berichtet nur. Peers sprechen den Knoten direkt über `http://IP:8080` an (`SELF_URL`, `PRIMARY_NODE_URLS`; `deploy/neuer-server.sh` öffnet 8080 in ufw). Ihn zu schließen ist ein Netzwechsel: erst alle Peers auf die Proxy-Adresse umstellen. Von Docker veröffentlichte Ports umgehen ufw.

## 4. Schnell

- Die Checkpoint-Prüfung läuft nur in Blöcken, die ein Zertifikat tragen. Ihre Suche ist durch Zählgrenzen und eine Frist von 3 s begrenzt.
- `/prove` und `/challenge` haben feste Grenzen. Die App wartet höchstens 20 s, Aufnahmen 120 s.
- Offen bleibt der Durchsatz unter echter Last mit mehreren Validatoren. Das lässt sich erst mit vier Knoten messen.
