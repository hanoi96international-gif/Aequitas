# Archiv der Übergabe: 11.12.2026

Erledigtes aus `docs/SITZUNG_UEBERGABE.md`. Der aktuelle Stand steht dort.

## Gemergt

Am 11.12., mit „Squash and merge“ und der vollen SHA, der Baum danach gleich
dem des geprüften Kopfs.

| Repo | PR | Inhalt |
|---|---|---|
| Aequitas | #774 | Kern, Zeile 51 von `OFFEN.md` (K1b): Die Ansichten von Quanten-W (`GET /api/quanten-w/note` für Note und Token, `GET /api/quanten-w/stand`) setzten einen kalten Topf unter `cs.mu.RLock` in `cs.accounts` ein, mit dem Kontext der Anfrage und ohne Frist. Jetzt lesen sie ihn vor der Sperre (`kontostandVorLesen` aus #772: ohne `cs.mu`, über den Pool, höchstens `kontoAnsichtFrist` lang), für die Note-Ansicht nur bei Note und Token, und setzen ihn nicht ein. Unter der Sperre gilt `quantenWMikroAnsichtLocked`: der Speicher, sonst der vorgelesene Stand, sonst `errKontoNichtVorGelesen`. Ein Lesefehler gibt 503; der Zwischenspeicher des Stands bleibt dabei und nimmt nie `nil` auf. Neue Zeilen 57 und 58 in `OFFEN.md`. Geprüft von `session_013bRLzJSuz2y1u7yo3K4zVg`: Prüfung 7612185274 am Kopf `32236f1b` (N1 niedrig: zwei fail-closed-Regeln ohne Test; H1, H2), Nachtrag 7612185495 zum Merge von `main` (#775), Nachprüfung 7619225740 am Kopf `ff43fa68` („Mergen: ja“, nichts Neues). Gegenproben W1 bis W15, Q3, Q4, Q4b, Q8 und Q9: 20 von 20 rot. CI 16 von 16 grün. Squash `c4f46601` um 11:42 UTC, Baum gleich dem Kopf `ff43fa68`. |
| Aequitas | #778 | Kern, Zeile 55 von `OFFEN.md` (K2): `/api/wirtschaft/konto` zeigte ein kaltes abgefragtes Konto (Zeile in `chain_accounts`, nicht in `cs.accounts`) wie eines ohne Zeile: Guthaben, `lp_wert` und `abgabe_grundlage` 0, einen Menschen als „frei“. Jetzt liest `kontoVorLesen` vorher seine ganze Zeile (`kontoNurLesenCtx`: ohne `cs.mu`, über den Pool, höchstens `kontoAnsichtFrist` lang) und setzt sie nicht ein; unter `cs.mu.RLock` gilt `ansichtsKontoLocked` (Speicher, sonst die vorgelesene Zeile). Ein Lesefehler gibt 503. Test-Commit `dfbf4856`: Beide Vorleser geben bei einem Lesefehler ein leeres Ergebnis (gefunden mit den Gegenproben G19 und G20). Neue Zeilen 59 bis 61 in `OFFEN.md`. Geprüft von `session_013bRLzJSuz2y1u7yo3K4zVg`: Prüfung 7620725569 am Kopf `d98d68d5` (N1 niedrig: Zeile 61 nannte `gruenderStand` toten Code, aber `umlaufBetrag` und `umlaufBetragRoh` übergeben es als Methodenwert), behoben in `f47b3a64`; Merge von `main` mit #777 (`34cc8944`); Nachprüfung 7627602427 am Kopf `34cc8944` („Mergen: ja“, nichts Neues). Gegenproben G1 bis G20: 20 von 20 rot. CI 16 von 16 grün. Squash `f58eb851` um 16:51 UTC, Baum gleich dem Kopf `34cc8944`. |
| Aequitas | #786 | Kern, Zeilen 57 und 105 von `OFFEN.md` (K4): `quantenWPraegerTauglich` (Dienst der Validatoren) setzte ohne `cs.mu` kalte Konten ein (`ensureAccountLoadedCtx`) und las das Register über `dbExecCtx` ohne wirksame Frist. Jetzt liest `praegerKontoAnsicht` ein kaltes Konto vorher nur (`kontoVorLesen`, über den Pool, höchstens `kontoAnsichtFrist`), das Register `validatorZuSignieradresseVorLesen` nur über den Pool mit derselben Frist; den Speicher liest es unter `cs.mu.RLock`. Geprüft von `session_014qgGeJJSf2K5GXRECsQwRg`: Prüfung 7635279901 am Commit `6fe0776b` (B1 mittel: Test-Welten ersetzten nur `quantenWBetreiberVon`), behoben in `74a37f6d`; Nachprüfung 7635647714 am Kopf `fc16c72f` („Mergen: ja“, keine Befunde), Nachtrag 7635808628 (Größe). Gegenproben M1 bis M4: 4 von 4 rot. Squash `1e246169` um 21:39 UTC, Baum gleich dem Kopf `fc16c72f`. |
| Aequitas | #787 | Kern, Zeilen 52 und 58 von `OFFEN.md` (K5): `registerHumanConcurrent` (Schnellpfad der Registrierung) legte bei einer kalten Adresse mit Zeile ein neues Konto an (der UPSERT mit Version 0 überschrieb die Zeile) und wartete unter `cs.mu.RLock` ohne Frist auf eine Verbindung. Jetzt holt er die Verbindung höchstens `schnellpfadVerbindungFrist` (1 s) lang, liest die Zeile in seiner Transaktion (Zeile ohne Mensch: gesperrter Weg) und beansprucht eine neue Adresse mit `INSERT … ON CONFLICT DO NOTHING`. Prüfung `session_013bRLzHRoV7xw3K3i21GNLA` am `697bd612` (B1 niedrig, B2 und B3 Hinweise), Nachprüfung am `da93059` (N1 Hinweis) und am `6c442b5`, je „Mergen: ja“; 7 von 7 Gegenproben rot. Squash `3e330a36` (23:16 UTC), Baum gleich dem geprüften Kopf. |
| Aequitas | #789 | Kern, Zeile 106 von `OFFEN.md`, Teil 1: Ein Lesefehler bei `chain_config` galt als „Schlüssel fehlt“, und ein Zurückrollen danach löschte `last_ubi_at`. `configWertOderFehlt` trennt `sql.ErrNoRows` von jedem anderen Fehler; scheitert die Sicherung, beginnen `runAtomicWithOutbox` und `runAtomicDistributionWithOutbox` nicht, und das Nachspielen weist den Block ab. Prüfung `session_013bRLzHRoV7xw3K3i21GNLA` am `f574b73` („Mergen: ja“, H1 Hinweis), Nachprüfung am `ce97278` („Mergen: ja“); 6 von 6 Gegenproben rot. Squash `189e9af7` (12.12., 00:03 UTC), Baum gleich dem geprüften Kopf. |

Aus der Quantengeld-Sitzung gemergt: #775 (`2fa29f37`, Testskripte und Prüfstand, übernimmt
#773), #776 (`9f539c38`, Übergabe und `OFFEN.md` nach #775; Go 1.27.5 und `pion/dtls`
v3.1.14 für den Pflicht-Check `schwachstellen`) und #777 (`5cdb9b63`, Übergabe und
Betreiberliste: Deploy wartet seit 08.12., E12). Einzelheiten in ihren PRs.

## Quantengeld

- **Aus der Übergabe genommen** (#788, 11.12. abends), ersetzt durch die Aufträge vom 11.12.
  abends (Übergabe, Abschnitt Quantengeld; Betreiberliste, Abschnitt F): der Auftrag „Bitte Bau
  beim Quantengeld weiter und versuche umsetzbare Lösungen für die Hauptprobleme zu finden damit
  das Quantengeld auch bald gelauncht werden kann“ (06.12. abends; steht weiter in der
  Betreiberliste, Abschnitt F) und der Stand „Stand 11.12., 18:10 UTC:
  `session_01Y8yGdqgKbUgMwgSkJuK2xw`, Zweig `claude/determined-volta-m2t2pw` (übernahm von
  `session_01WHEW6Rz6LZr1fvJ2i8Wc9y`, am Limit abgebrochen). **Offen:** App #180 (übernimmt #179,
  Befund 09.12.; geprüft, Hinweis behoben). Danach App-PR Testbefund 11.12. (`95fa578`, gesichert)
  mit Version 1.35.2 (75), dann Bau; im Haupt-Repo der Deploy-Fix (lokal fertig; Plan in
  `OFFEN.md`, neu 11.12.). Gemergt: #775 bis #777, App #175, #177, #178. Plan: `UEBERGANG.md` 10.
  **F11 offen** (A3). Nur mit dem Betreiber: F1, F2, F8–F11, E10, E11.“ Danach gemergt: App #180
  (`256f819`) und App #181 (`d1f341d`); den Deploy-Fix übernimmt #788.
- **Aus dem Kopf der Aufträge genommen** (#788): „**Danach Quantengeld und Quantensicherheit,
  außerhalb des Kerns** (`forschung/`): „ja ist mir recht“ (04.12.). PQ Stufe 1 braucht weiter
  eine Ausnahme.“ Der Wortlaut vom 04.12. steht weiter in der Betreiberliste, Abschnitt F.
- **Ersetzt am 11.12. um 23:39 UTC** (Übergabe, Abschnitt Quantengeld): das Zitat „Aequitas ist nur
  noch Quantengeld“ … und der Text der Option „Ja, Ausnahme“ (beides wörtlich in der
  Betreiberliste, F), dazu der Stand von 23:05 UTC: „**Offen:** #788 (E13); Plan mit Analyse der
  Grenze von 16 Token (F13); App: Wallet mit zwei Fächern. App 1.35.2 (75): Lauf 48889235520,
  danach wartet `signieren` auf `app-signatur`.“ Seitdem: `signieren` lief (gebaut und signiert),
  der Plan steht in #788, die App-Arbeit auf dem App-Zweig der Sitzung.
- **#790 gemergt** (12.12., `96e4f487`; übernimmt #788 und damit #784) von
  `session_01LRJ6s9g1xGHWdysWtig7rq`; #784 und #788 geschlossen. Aus der Übergabe genommen: „Stand
  12.12., 00:00 UTC (…): **#790** übernimmt #788 (dieselben Commits, dazu die Befunde der vierten
  Nachprüfung), Prüfsitzung `session_01LRJ6s68kRbW9pLunA7ZTDJ`. Dann CI, Merge (D5), #784 und #788
  schließen; E13. App: E14.“ und „**QA1a** (`aa542cd`, Tresor-Senden) mit Fix für
  `importMeldung.test.tsx` auf dem App-Zweig der Sitzung, PR als Nächstes.“ Seitdem ist QA1a App #182.
- **App #182 und #792 übernommen** (12.12.) von `session_01WHEW6NqJA5Q78apvmVxCB6`: App #182 als
  App #183 (dieselben Commits, gleiche `patch-id`, dazu der Fix der Lücke „späte Bestätigung“), #792
  per Cherry-Pick (gleiche `patch-id`) im PR dieser Übergabe; beide geschlossen. Aus der Übergabe
  genommen: „Stand 12.12., 00:57 UTC (`session_01LRJ6s9g1xGHWdysWtig7rq` endet): **#790** gemergt
  (`96e4f487`; #784, #788 zu); E13, E14. **Zuerst App #182** (QA1a, `3a44b67`): behebt die Prüfung
  7639880227, nicht aber „Offen vor der Nachprüfung“ im PR-Text (späte Bestätigung löscht den Merker
  der Nonce; Plan dort). Dann Gegenproben (Skript im PR-Text), Nachprüfung, CI, Merge.“
- **#793 gemergt** (12.12., 02:16 UTC, `edd4345f`; übernimmt #792) von
  `session_01WHEW6NqJA5Q78apvmVxCB6`. Prüfung 7641764091 (`session_01WHEW6RRW27mNRDCNFmcj39`):
  Hinweis 1 (E13 nennt drei Skripte), behoben in `4444e683`, danach „Mergen: ja“ ohne Nachprüfung;
  Baum gleich dem Kopf `4444e683`. Aus der Übergabe genommen: „Stand 12.12., 01:36 UTC:
  `session_01WHEW6NqJA5Q78apvmVxCB6` (Zweig `claude/elegant-mccarthy-eqp3ab`, seit 00:57 UTC;
  übernimmt App #182 und #792). **App #183** (QA1a): die Commits von #182 und der Fix der Lücke
  „späte Bestätigung“ (den Merker löscht nur `erledigt()`, wenn die Person das Ergebnis sieht).
  Offen: Prüfung, CI, Merge (D5). E13, E14.“
- **App #183 gemergt** (12.12., 02:23 UTC, `9b95781e`; übernimmt #182) von
  `session_01WHEW6NqJA5Q78apvmVxCB6`. Prüfung 7641763865 (`session_01WHEW6RRW27mNRDCNFmcj39`) am
  Kopf `ed8cff1`: N1 (ein unlesbarer Merker wurde gelöscht, das nächste Senden zahlte ohne Schutz),
  N2 (ein Text des Knotens konnte als Meldung der App gelten), zwei Hinweise; behoben in `bc7fad7`.
  Nachprüfung 7642250212 am Kopf `bc7fad7`: „Mergen: ja“, kein neuer Befund. 55 Gegenproben rot,
  CI grün, Baum gleich dem Kopf `bc7fad7`. In der Übergabe ist jetzt QA1a2 dran.
- **#794 gemergt** (12.12., 07:14 UTC, `872a701a`) von `session_01WHEW6NqJA5Q78apvmVxCB6`: Übergabe
  nach #793 und App #183, E14 erledigt, E15 neu. Prüfung 7646851299
  (`session_01WHEW6RRW27mNRDCNFmcj39`) am Kopf `62eb41c3`: „Mergen: ja“, kein Befund. CI 16 von 16
  grün, Baum gleich dem Kopf.
- **App #184 gemergt** (12.12., 07:33 UTC, `5be73bd1`; übernimmt `0b821af`) von
  `session_01WHEW6NqJA5Q78apvmVxCB6`. Prüfung 7646851517 (`session_01WHEW6RRW27mNRDCNFmcj39`) am Kopf
  `f987397`: zwei Hinweise (Umzug und Aufnahme brauchten den Unterzeichner genau des Tresors ihrer
  Wallet; das Einrichten nach `kein_tresor` galt nicht je Wallet), behoben in `941a1b7`. Dabei gefunden
  und behoben: Der Wiederherstellungscode einer Wallet ließ sich seit App #129 nicht hinterlegen.
  Nachprüfung 7647331212 am Kopf `941a1b7`: „Mergen: ja“, kein neuer Befund. 31 Gegenproben rot, CI
  grün, Baum gleich dem Kopf `941a1b7`. Bau: Lauf 48947579335 (E15). QA1a3 liegt seitdem gepusht auf
  dem App-Zweig der Sitzung (`75757e9`). Aus der Übergabe genommen: „Stand 12.12., 06:55 UTC:
  `session_01WHEW6NqJA5Q78apvmVxCB6`; gemergt #793, **App #183** (QA1a). **App #184** (QA1a2: nur aus
  dem angezeigten Tresor senden und unterschreiben; Version 1.35.3 (76)): Prüfung, CI, Merge (D5). Dann
  („App bauen“, Betreiber 12.12.) `build-apk.yml` (release) auf `aequitas-app`; `signieren` wartet auf
  `app-signatur` (E15), danach Übergabe. E13; E14 erledigt.“ und bei QA1a3 „(nur lokal: …)“.
- **E13 erledigt** (12.12., Lauf 48909404983, Job `c1` von 06:47 bis 06:49 UTC): C1 läuft mit
  `96e4f48`. Aus der Übergabe (Live) genommen: „C1 mit `189e9af` seit 12.12., 00:41 UTC, Go 1.27.5;
  Lauf 48902932416, E13“ und „**App 1.35.1 (74)** seit 04.12. (#165 bis #171: nur Tests und
  Kommentare)“; seit dem 11.12., 23:52 UTC gilt 1.35.2 (75), E14.
- **App #185 geöffnet** (12.12., 08:24 UTC) von `session_01Y8yGdsAsbo21qTn8A6r8c6`: QA1a3 aus
  `75757e9` (Cherry-Pick, Baum gleich) und dazu der Merker der Biometrie-Pflicht (expo-secure-store
  wertet `requireAuthentication` beim Lesen nicht aus). Aus Live: „1.35.3 (76) im Bau (E15)“. Aus dem
  Abschnitt Quantengeld: „Stand 12.12., 07:50
  UTC: `session_01WHEW6NqJA5Q78apvmVxCB6`; gemergt #794, **App #184** (`5be73bd1`, QA1a2; 1.35.3
  (76)). Bau: Lauf 48947579335; danach wartet `signieren` auf `app-signatur` (E15).“ und „Dann
  **QA1a3**, App-Zweig `claude/elegant-mccarthy-eqp3ab` bis `75757e9` (gepusht, ohne PR):
  Gerätesperre vor dem Seed auch ohne Biometrie; Wallet entfernen löscht Seed und Tresor-Adresse.
  Offen: Jest, Lint, Gegenproben, PR (Grenzen: Trennen von WalletConnect lässt den Tresor, iOS meldet
  Löschfehler nicht), Prüfung.“
- **#796 gemergt** (12.12., 09:14 UTC, `3a80a9ed`) von `session_01Y8yGdsAsbo21qTn8A6r8c6`: Übergabe
  und E15. Prüfsitzung `session_01Y8yGdsWnAh7xwPSKpHXfVS`: erste Prüfung am Kopf `0b919134` „Mergen:
  nein“ (niedrig: ersetzter Text aus Live fehlte im Archiv; drei Hinweise), alles im PR behoben;
  Nachprüfung am Kopf `5e498407` „Mergen: ja“. CI 16 von 16 grün, Baum gleich dem geprüften Kopf.
- **App #185 gemergt** (12.12., 09:15 UTC, `09ec91bc`; QA1a3, übernimmt `75757e9`) von
  `session_01Y8yGdsAsbo21qTn8A6r8c6`. Prüfsitzung `session_01Y8yGdrhLeFkmPeFqhgVDwa`: erste Prüfung
  am Kopf `54801b3` „Mergen: nein“ (mittel: Reihenfolge „Merker erst nach dem Seed“ ohne
  Missbrauchstest; vier niedrig, vier Hinweise). Befunde 1 bis 8 im PR behoben (`94868a1`, `3d6c6de`:
  Einrichten löscht den alten Seed vorher, Nachlesen nach jedem Löschen), Hinweis 9 als App #186;
  Nachprüfung am Kopf `3d6c6de` „Mergen: ja“. CI grün, Baum gleich dem geprüften Kopf. Aus Live:
  „1.35.3 (76) gebaut (E15)“. Aus dem Abschnitt Quantengeld: „Stand 12.12., 09:00 UTC:
  `session_01Y8yGdsAsbo21qTn8A6r8c6`. **App #185** offen (QA1a3, übernimmt `75757e9`; Prüfung
  `session_01Y8yGdrhLeFkmPeFqhgVDwa`), dann CI und Merge (D5). E15.“, aus dem Punkt danach
  „Wallet-Schlüssel (`unlockWallet`, mit Umzug)“ und „; Begriff der Phrase je Sprache“, aus dem Satz
  zu `OFFEN.md` „Folger lehnt ab, obwohl der Leiter gebucht hat (App #182, Hinweis 1)“.
- **App #186 gemergt** (12.12., 09:32 UTC, `5263d2fb`) von `session_01Y8yGdsAsbo21qTn8A6r8c6`: Die
  Phrase der Wallet heißt in jeder Sprache überall wie beim Anlegen (Hinweis 9 aus #185); Version
  1.35.4 (77). Prüfsitzung `session_01Y8yGdrhLeFkmPeFqhgVDwa` am Kopf `6d6427b` „Mergen: ja“, kein
  Befund (Anmerkung: in pt und fr heißen Phrase und Wiederherstellungscode beide „de recuperação“
  bzw. „de récupération“). CI 2 von 2 grün, Baum gleich dem geprüften Kopf. Bau 1.35.4 (77): Lauf
  48958277097. 1.35.3 (76), Lauf 48947579335: um 08:31 UTC vom Betreiber freigegeben und signiert,
  nicht veröffentlicht (E15).
- **biometric #141 gemergt** (12.12., 09:39 UTC, `7336e86e`) von `session_01Y8yGdsAsbo21qTn8A6r8c6`
  (Auftrag „Alles mergen“, 12.12.): Dependabot, `fastapi` 0.165.2. Prüfsitzung
  `session_014qgGeJJSf2K5GXRECsQwRg` am Kopf `8c77f1d6` „Mergen: ja“ (11.12.); Dependabot setzte den PR
  danach auf `main` (Kopf `0213dd97`), die geänderten Zeilen sind dieselben, CI am neuen Kopf grün.
  #139 und #140 hatte die frühere Kern-Sitzung am 11.12. gemergt. #142 wartet auf den Neuaufbau (E16):
  Den Befehl `@dependabot rebase` dieser Sitzung (Kommentar 7649299605) hat ein Sicherheitsfilter
  entschärft.
- **Übergabe für die nächste Sitzung** (Auftrag „Übergabe aktualisieren für die nächste Session“,
  12.12.): Abschnitt Quantengeld nur mit Offenem; der Entwurf zum Wallet-Schlüssel liegt als `7d420a6`
  auf `claude/determined-bell-xm2hp7` (App; tsc, Lint und Jest 2233 von 2233 grün). Ersetzt aus dem
  Punkt „Danach je ein App-PR“: „(expo-secure-store wertet `requireAuthentication` beim Lesen nicht
  aus)“ und „nach einer Änderung der Biometrie unlesbare Schlüssel“.
- **#797 gemergt** (12.12., 10:07 UTC, `e667fc13`): Übergabe nach #796, App #185, App #186 und
  biometric #141; E15 (Bau 1.35.4 (77)) und E16 (Neuaufbau von biometric #142). Geschrieben von
  `session_01Y8yGdsAsbo21qTn8A6r8c6`, übernommen und gemergt von `session_01LRJ6s7DsnPd9WUVU9QBAA7`
  (Auftrag „Weiter Mit dem Quantengeld“, 12.12.), denn die frühere Sitzung ist nicht mehr erreichbar.
  Prüfsitzung `session_01Y8yGdsWnAh7xwPSKpHXfVS` an den Köpfen `3fb5b994` und `77bb4bb8` „Mergen: nein“
  (zwei niedrig in E15: Begründung der Empfehlung, Bedingung der Freigabe; ein Hinweis: Ort des
  Entwurfs), behoben in `a8c21df6`. Nachprüfung durch `session_01LRJ6s6Gqbq5GyyLG1uoq4Z` am Kopf
  `a8c21df6` „Mergen: ja“ (Kommentar 7649531479) mit zwei Hinweisen: E15 und Live nachziehen, sobald
  der Bau fertig ist (erledigt im Übergabe-PR danach); der Befehl im PR-Text war verstümmelt (dort
  durch einen Verweis auf E16 ersetzt). CI 16 von 16 grün, Baum gleich dem geprüften Kopf.
- **Übergabe nach #797** (12.12.): Ersetzt aus Live „1.35.4 (77) im Bau (E15)“ und aus dem Abschnitt
  Quantengeld der Punkt „Stand 12.12., 09:50 UTC: `session_01Y8yGdsAsbo21qTn8A6r8c6`. **Offen:** Bau
  1.35.4 (77) (E15); biometric #142 (Neuaufbau E16, dann wie im PR); Wallet-Schlüssel: Entwurf im Repo
  `Aequitas-App` auf `claude/determined-bell-xm2hp7` (Commit `7d420a6`), noch kein PR; Offenes im
  Commit-Text.“
- **biometric #142 gemergt** (12.12., 10:23 UTC, `78ef127d`) von `session_01LRJ6s7DsnPd9WUVU9QBAA7` (E16,
  Auftrag „Mach du e16“, 12.12.): Dependabot, `cryptography` 51.0.1. Prüfsitzung
  `session_014qgGeJJSf2K5GXRECsQwRg` am Kopf `466ef1d4` „Mergen: ja“ nach dem Neuaufbau (11.12.). Neuaufbau
  ohne Bot-Befehl über „Update branch“ (Kopf `fe9be76c`, Merge mit `main` `7336e86e`); Version und
  Hash-Menge gleich dem geprüften Kopf (Kommentar 7649851508). CI 3 von 3 grün, Baum gleich dem Kopf.
- **1.35.4 (77) veröffentlicht** (12.12., 11:22 UTC, E15): Release v1.35.4, Lauf 48968206374 von
  `release-apk.yml` aus dem Bau 48958277097 (`5263d2f`, App #186); „Lauf pruefen“ grün. 1.35.3 (76) bleibt
  unveröffentlicht.
- **App #187 übernommen als App #188** (12.12.) von `session_011TNNxDBk2FMDY7yvnNHc9X` (Auftrag „Weiter mit
  Übergabe Quantengeld“): `session_01LRJ6s7DsnPd9WUVU9QBAA7` nicht mehr erreichbar; ihre Korrekturen zur
  Prüfung (Kommentar 7649898149) standen im Zweig, PR-Text und Nachprüfung fehlten. Sechs Commits als
  Cherry-Pick mit gleicher `patch-id`, Baum gleich `61eeff5`; neuer PR-Text mit 15 Gegenproben am neuen Kopf.
  App #187 mit Verweis geschlossen (Kommentar 7651119500).
- **App #188 gemergt** (12.12., 12:44 UTC, `c47856d8`) von `session_011TNNxDBk2FMDY7yvnNHc9X`: Schlüssel
  der Wallet nur nach Biometrie oder Gerätesperre (Lese-Lücke, #796), zweiter Name mit Umzug, Löschen
  mit Nachlesen, Entsperren, Anlegen und Entfernen nacheinander; Version 1.35.5 (78). Prüfsitzung
  `session_011TNNxBR5eSjV3nQPSYyZYU`: am Kopf `9e23720` „Mergen: nein“ (niedrig: zwei Tests fehlten;
  behoben in `c798110`, dazu eine zweite Sicherung in `deleteWallet`), am Kopf `c798110` „Mergen: nein“
  (Hinweis zum PR-Text, dort behoben), dann „Mergen: ja“ (Kommentare 7651441632, 7651748184,
  7651797017). CI grün, Baum gleich dem geprüften Kopf. Bau: Lauf 48975755349 (E17).
- **#799 gemergt** (12.12., 12:45 UTC, `b499b4e2`): Übergabe nach der Veröffentlichung von 1.35.4 und der
  Übernahme von App #187; übernimmt #798 (sechs Commits mit gleicher `patch-id`, Baum gleich `104f498c`).
  Prüfsitzung `session_011TNNxBR5eSjV3nQPSYyZYU`: am Kopf `147bfa89` „Mergen: nein“ (Hinweis: Zeit des
  Stands, behoben in `12255d8`), am Kopf `12255d89` „Mergen: nein“ (Hinweis zum PR-Text, dort behoben),
  dann „Mergen: ja“ (Kommentare 7651446780, 7651748351, 7651797196). CI 16 von 16 grün, Baum gleich dem
  geprüften Kopf.
- **Übergabe nach App #188 und #799** (12.12.): Ersetzt aus dem Abschnitt Quantengeld der Punkt „Stand
  12.12., 12:25 UTC: `session_011TNNxDBk2FMDY7yvnNHc9X`, Zweig `claude/friendly-cerf-x3d40q` in allen
  Repos. **Offen:** **App #188** (Wallet-Schlüssel, 1.35.5 (78)): Befund der Nachprüfung behoben
  (`c798110`); Nachprüfung, CI, Merge, Bau. Im App-Zweig gesichert: `a141a57` (Quanten-Token, nächster
  PR).“ und aus „Danach je ein App-PR“ das Wort „Quanten-Token,“ (jetzt App #189).
- **#800 übernommen** (12.12.) von `session_01Y8yGdstEGQkaEyPFoYvXZw` (Auftrag „Weiter mit Quantengeld“):
  `session_011TNNxDBk2FMDY7yvnNHc9X` nicht mehr erreichbar (`get_session`: nicht gefunden; letzte Änderung
  an #800 um 12:56 UTC). Ihre zwei Commits als Cherry-Pick mit gleicher `patch-id`, Baum gleich `fbd58d19`;
  die Nachprüfung von `fbd58d1` (Hinweis zu E15) fehlte noch. App #189 bleibt auf ihrem Zweig; die
  Prüfung macht `session_01Y8yGdqohMCMuuV31Bo8eTF`.
- **Übergabe nach der Übernahme** (12.12.): Ersetzt aus dem Abschnitt Quantengeld der Punkt „Stand
  12.12., 12:48 UTC: `session_011TNNxDBk2FMDY7yvnNHc9X`, Zweig `claude/friendly-cerf-x3d40q` in allen
  Repos. **Offen:** Bau und Signieren von 1.35.5 (78) (App #188, E17). **App #189** (Quanten-Token, 1.35.6
  (79)): Prüfung, CI, Merge, Bau. Im App-Zweig gesichert: `61ae960` (`identity.ts`, nächster PR).“
- **App #189 übernommen** (12.12.): Die Prüfung von `fb6fbadb` ergab „Mergen: nein“ (zwei niedrige
  Befunde an Kommentaren, ein Hinweis zum PR-Text). `session_01Y8yGdstEGQkaEyPFoYvXZw` hat die drei
  Commits als Cherry-Pick mit gleicher `patch-id` übernommen, die Befunde in `496b917` behoben und App #190
  geöffnet; App #189 ist mit Verweis darauf geschlossen. `61ae960` (`identity.ts`) liegt jetzt als
  `fd925a8` vor, dazu `560ad06` (Aufrufe nacheinander), beide in `011e815` auf dem Zweig der App gesichert.
- **Übergabe danach** (12.12.): Ersetzt aus dem Abschnitt Quantengeld der Punkt „Stand 12.12., 13:15
  UTC: `session_01Y8yGdstEGQkaEyPFoYvXZw`, Zweig `claude/affectionate-keller-2fhyc0` in allen Repos.
  **Offen:** Bau und Signieren von 1.35.5 (78) (E17). **App #189** (Quanten-Token): Prüfung, Merge, Bau
  1.35.6 (79). Nächster PR: `identity.ts` (`61ae960` auf `claude/friendly-cerf-x3d40q`).“ Die Zeit
  13:15 UTC lag nach dem Commit `566987ee` (13:11 UTC); Hinweis der Prüfung von #801.
- **App #190 gemergt** (12.12., 13:51 UTC, als `607a8dc`, Baum gleich dem Kopf `011e815`): Nachprüfung
  „Mergen: ja“ (Kommentar 7652744156), CI grün. 1.35.6 (79) ist nicht gebaut: Ein neuer Lauf von
  `build-apk.yml` bräche den Lauf von 1.35.5 ab, der auf die Freigabe von `app-signatur` wartet (E17).
- **#801 gemergt** (12.12., 13:57 UTC, als `90dcc91d`, Baum gleich dem Kopf `ab5d099f`): Nachprüfung
  „Mergen: ja“ (Kommentar 7652751858), CI grün. Damit ist #800 ganz übernommen.
- **Übergabe danach** (12.12.): Ersetzt aus dem Abschnitt Quantengeld der Punkt „Stand 12.12., 13:37
  UTC: `session_01Y8yGdstEGQkaEyPFoYvXZw`, Zweig `claude/affectionate-keller-2fhyc0` in allen Repos.
  **Offen:** Signieren von 1.35.5 (78) (E17). **App #190** (Quanten-Token, übernimmt App #189):
  Nachprüfung, Merge, Bau 1.35.6 (79). Nächster PR: `identity.ts` (`fd925a8`, `560ad06`).“ und aus
  „Danach je ein App-PR“ das Wort „`identity.ts`;“ (jetzt App #191).
- **App #191 gemergt** (12.12., 14:01 UTC, als `df0a4ab`, Baum gleich dem Kopf `649520a`): Prüfung
  „Mergen: ja“ (Kommentar 7652885434), CI grün. Gerätegeheimnis in `identity.ts`, Version 1.35.7 (80).

## Kern

- **Befunde von #774:** N1, H1 und H2 behoben in `def009d8`. Die Teile unter der Sperre sind
  eigene Funktionen (`quantenWNoteAnsichtLocked`, `quantenWStandMitVorab`) und ohne Datenbank
  getestet; der Test mit kaltem Topf hat einen S3-Eintrag. Danach `main` mit #776 in den Zweig
  gemergt (`ff26f294`), die Übergabe nachgezogen (`ff43fa68`).
- **Schwachstellen:** Den Fix (Go 1.27.5, `pion/dtls` v3.1.14) hatte diese Sitzung lokal fertig
  (`eef36b9`). Gemergt hat ihn die Quantengeld-Sitzung als #776, bytegleich; `eef36b9` wird nicht
  gebraucht.
- **Nutzungslimit:** Um 07:31 UTC erreichten Kern- und Prüfsitzung das Nutzungslimit, bis 11:00
  UTC. Der Auftrag zur Nachprüfung ging dabei verloren und wurde danach per `send_message` neu
  geschickt. Der Container startete neu (Postgres danach neu starten:
  `pg_ctlcluster 16 main start`).
- **Weiterleitung maskiert:** Wie am 10.12. maskierte die Weiterleitung der Nachprüfung `<` und
  `>`. Gepostet ist der Text aus dem Aufruf von `send_message`, ohne Maskierung; er ist bis auf die
  Maskierung gleich der Weiterleitung.
- **#778:** Die Prüfsitzung lief um 12:41 UTC mitten in der Nachprüfung ins Nutzungslimit (bis
  16:20 UTC). Danach ging der Auftrag per `send_message` neu raus, am neuen Kopf `34cc8944` (Merge
  von `main` mit #777, nur Doku). Der Container startete um 16:26 UTC neu; Postgres danach neu
  starten.
- **Parallel zur Quantengeld-Sitzung (#780):** Die neue Zeile aus K3 (Nonce-Reservierung) steht
  am Ende der Tabelle von `OFFEN.md` (104), damit sich keine Zeilennummer verschiebt, die die
  andere Sitzung nennt oder ändert (Deploy-Eintrag, Zeile 80). Ihre Abschnitte der Übergabe und
  die Betreiberliste ändert K3 nicht; ein Probe-Merge mit #780 lief ohne Konflikt.
- **Aus der Übergabe genommen** (17:12 UTC, für die Regel der parallelen Sitzung in der
  Arbeitsweise; sie bleibt bei 150 Zeilen): „Erledigt aus „1-9 erstmal fixen“: 1, Methodenwerte
  aus 9, Testbefunde vom 06.12., 2a, 2b, `ProduceBlock`, 9, 5a, `wurzel-wettlauf`, 5b und 5c (#735
  bis #765), Zeile 37 (#767), Zeile 43 (#769, #771), Zeilen 50 und 51 (K1: #772, #774), Zeile 55
  (K2: #778)“; der Auftrag „Ja, gilt auch für die 400 Zeilen, alles in einem PR“ (04.12., in der
  Prüfsitzung von #715; galt nur für #716).
- **Neue Kern-Sitzung** (17:33 UTC): Der Betreiber beauftragte `session_01LRJ6s8V1PHcDm1oRcGZcXm`
  („Fehlerbeseitigung fortfahren. Um Quantengeld kümmern sich eine andere Sitzung“). Die Sitzung
  von #781 und ihre Prüfsitzung sind von dort aus „not found“; #781 hatte noch keinen
  Prüfkommentar. Die neue Sitzung übernimmt #781 unverändert als #783 (Merge `-s ours` des Zweigs
  von #781, `59f556c2`, dann die drei Commits per `git cherry-pick -x`, gleiche `patch-id`) und
  lässt ihn von einer neuen Prüfsitzung prüfen. Aus dem Kopf der Übergabe genommen: „davor
  `session_011TNNxAyT2iAxMCKMc2yzTZ` (ihr Zweig `claude/fehlerbehebung-fortsetzen-r18bu6` hält K1
  und K2, Merge `-s ours` `b47af6a6`). Prüfsitzung ab #772: `session_013bRLzJSuz2y1u7yo3K4zVg`“.
- **Neue Kern-Sitzung** (19:43 UTC): Der Betreiber startete `session_014qgGeKy77cUMaUEicfPoNN`
  („Weiter mit Fehlerbehebung“). Die Sitzung von #783 war zuletzt um 19:04 UTC aktiv (Nachprüfung
  gepostet, N1 offen) und ist von hier aus „not found“. Auf die Frage, ob sie noch arbeite,
  antwortete der Betreiber „Nein, übernimm #783 (Empfohlen)“. Übernahme als #785: Merge `-s ours`
  des Zweigs von #783 (`8ad0a677`), dann die sechs Commits per `git cherry-pick -x`, gleiche
  `patch-id`; der Baum weicht vom Kopf von #783 nur um #782 ab (Doku). Auf die Frage nach der Größe
  (Kern 775 Zeilen, mit dem Nachtrag zur Nachprüfung etwa 950) wählte er „Ausnahme, ein PR
  (Empfohlen)“; der Wortlaut steht in #785. Der Container der Sitzung startete einmal neu, der
  lokale Stand blieb. Aus dem Kopf der Übergabe genommen: „davor `session_013bRLzGxXeYjsErFMSNS8oQ`
  (Zweig `claude/wizardly-faraday-qlju7h`, hier per Merge `-s ours` `59f556c2`; frühere: Archiv vom
  11.12.)“.
- **#785 gemergt** (21:04 UTC, `5109d4e3`, Kern, OFFEN Zeilen 53 und 56). Prüfsitzung
  `session_014qgGeJJSf2K5GXRECsQwRg`: Prüfung am Kopf `33121a4c` „Mergen: ja“ mit B1 (niedrig, ein
  Test auf derselben Datenbank nicht wiederholbar) und B2 (Hinweis, Wartezeit des Vorlaufs in
  Zeile 104), beide im PR behoben; Nachprüfung am Kopf `ba4e6d36` „Mergen: ja“, ohne Befunde. Der
  Betreiber schrieb „Mergen“; gemergt nach grüner, fertiger CI (16 von 16), Baum gleich dem
  geprüften Kopf. Aus der Übergabe genommen: „**K3** (#785, übernimmt #783 und #781; 53 und 56):
  `quantenWAnnehmen` las vor der Sperre über `dbExecCtx` das Feld `cs.activeTx` ohne `cs.mu`;
  `kontoNurLesen` wartete ohne Frist. Fix mit `nullifierInhaberVorLesen` (nur Pool, mit Frist)“
  und „hier per Merge `-s ours` `8ad0a677`“.
- **K4 vor dem PR geprüft** (20:55 UTC): Solange #785 offen war, durfte kein zweiter PR über den
  Sitzungszweig auf. Die Prüfsitzung prüfte deshalb den Commit `6fe0776b` (gesichert per Merge
  `-s ours` `ba4e6d36`). B1 (mittel): Die Test-Welten ersetzten nur `quantenWBetreiberVon`, 44
  Zeilen `--- FAIL`; behoben in `41b01e4f`. Beide kamen per Cherry-Pick in #786 (gleiche `patch-id`).
- **#786 gemergt** (21:39 UTC, `1e246169`) von `session_014qgGeKy77cUMaUEicfPoNN`; die Übergabe
  zog erst die nächste Kern-Sitzung `session_013bRLzJ8iMA3n4m8ekjo8Gv` nach (mit K5). Aus der
  Übergabe genommen: „**K4** (#786; 57, dazu 105 neu): `quantenWPraegerTauglich` setzte ohne
  `cs.mu` kalte Konten ein und las das Register über `dbExecCtx` ohne wirksame Frist. Geprüft am
  Commit; B1 (Test-Welten) im PR behoben, Nachprüfung des PR-Kopfs offen.“
- **#787 gemergt** (23:16 UTC, `3e330a36`) von `session_013bRLzJ8iMA3n4m8ekjo8Gv`. Aus der
  Übergabe genommen: „**K5** (#787 offen; 52 und 58): Prüfung `session_013bRLzHRoV7xw3K3i21GNLA`
  sagt „Mergen: ja“; B1 bis B3 im PR behoben, Nachprüfung offen.“ Zeile 107 (aus B2) steht
  weiter in der Übergabe.
- **#789 gemergt** (12.12., 00:03 UTC, `189e9af7`) von `session_013bRLzJ8iMA3n4m8ekjo8Gv`. Aus der
  Übergabe genommen: „Teil 1 (#789 offen: Sicherungen vor einem Vorgang,
  `speicherKorbMarkeLesen`; Cherry-Pick von `adc7f4e`), Prüfung durch eine andere Sitzung offen.“
  Teil 2 (#791) und Teil 3 stehen weiter in der Übergabe.
