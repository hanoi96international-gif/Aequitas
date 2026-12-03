# Kann ein Mensch das noch überblicken? – Analyse vom 02.12.2026

Anlass ist Punkt 5 der Kritik: „Alles hängt an dir. Über 700 PRs, großteils von
KI-Sitzungen geschrieben, und du musst freigeben. Kannst du das noch wirklich
überblicken? Code, den niemand ganz versteht, ist selbst ein Risiko.“

Geprüft wurden alle vier Repos auf dem Stand von `main` (Aequitas `5faa5a0`,
Aequitas-App `bb5b614`, aequitas-biometric-beta `c672472`, aequitas-proof-server
`2bbe6e2`) und die Verläufe auf GitHub. Am Code wurde nichts geändert. Das Repo ist
öffentlich: Der Bericht nennt Schwächen, aber keine Anleitung, sie auszunutzen.

**Vorweg, ehrlich:** Auch diese Analyse stammt von einer KI-Sitzung, also von
derselben Art Prüfer, die den Code geschrieben hat. Sie ist damit nicht unabhängig.
Was sie leisten kann: messen, zählen und die Stellen zeigen, an denen ein Mensch
hinschauen muss. Das Urteil eines unabhängigen Menschen ersetzt sie nicht.

## 1. Kurzantwort

**Nein. Allein und durch Lesen ist das nicht mehr zu überblicken, und die Zahlen
zeigen, dass es seit Wochen niemand mehr tut.** 1.002 PRs wurden gemergt. Keiner
davon hatte ein Review. Der Median zwischen Öffnen und Merge liegt bei 7 bis 16
Minuten, an einem Tag waren es bis zu 35 Merges. Der Kettenknoten hat 139.186
Zeilen Go ohne Tests. Davon kamen 29.377 allein seit dem 03.11. dazu, also seit
der Audit-Anfrage.

Die Freigabe ist damit zu einem Klick geworden, der Vertrauen ausdrückt, keine
Prüfung. Was tatsächlich prüft, sind Tests, CI und KI-Prüfdurchgänge, die
dieselbe Art KI schreibt wie den Code. Das fängt viele Fehler. Es fängt aber
keine Denkfehler, die Autor und Prüfer teilen. Abschnitt 3 zeigt einen solchen
Fall im Herzen der Kette.

Das Risiko ist real, aber behebbar. Die Abhilfe heißt: weniger Code, langsamer
mergen, ein zweiter Mensch und eine externe Prüfung des Kerns. Abschnitt 6 nennt
die Schritte in Reihenfolge.

## 2. Messwerte

### Umfang und Tempo

| Repo | PRs | gemergt | aus `claude/*`-Zweigen | mit Review | Median Öffnen → Merge |
|---|---:|---:|---:|---:|---:|
| Aequitas | 704 | 694 | 650 | **0** | 16 min |
| Aequitas-App | 158 | 156 | 151 | **0** | 9 min |
| aequitas-biometric-beta | 132 | 117 | 95 | **0** | 7 min |
| aequitas-proof-server | 36 | 35 | 32 | **0** | 10 min |
| **Summe** | **1.030** | **1.002** | **928** | **0** | |

- Commits mit KI-Kennung (Co-Author oder Sitzungslink): 2.704 von 3.847, also
  70 %. Das ist eine Untergrenze, weil frühe Sitzungen keine Kennung setzten.
- Spitzen: 35 Merges an einem Tag (15.11., Aequitas), 136 in einer Woche
  (KW 47, alle Repos).
- Im Haupt-Repo wurden 564 von 694 PRs innerhalb einer Stunde gemergt, 246 davon
  innerhalb von 10 Minuten.
- PR-Größe im Haupt-Repo: Median 220 geänderte Zeilen, Mittel 897. 104 PRs
  ändern über 1.000 Zeilen, 23 über 3.000.
- Gemergt hat jeden PR dasselbe Konto. GitHub lässt den Autor eines PRs seinen
  eigenen PR nicht freigeben. Weil die Sitzungen die PRs unter diesem Konto
  öffnen, ist ein formales Review technisch gar nicht möglich: **Der Merge ist
  die einzige Prüfstufe.**

### Code

| | Zeilen |
|---|---:|
| Go ohne Tests (`x/`, `cmd/`) | 139.186 |
| davon ein einziges Paket `x/humanity/keeper` (326 Dateien) | 130.335 |
| Go-Tests | 128.944 |
| Python Biometrie (Coordinator + Vergleichsdienst, ohne Tests) | 28.658 |
| App TypeScript (ohne Tests) | 47.521 |
| Workflows | 78 Dateien, 9.605 Zeilen |
| Shell-Skripte im Haupt-Repo | 125 Dateien, 9.078 Zeilen |
| Doku in `docs/` | 73 Dateien, 18.223 Zeilen |

Wachstum von `x/humanity/keeper` (Go ohne Tests): 27.650 (01.07.) → 41.547
(01.08.) → 52.341 (01.09.) → 76.481 (01.10.) → 99.252 (01.11.) → 130.335 (heute).
Allein im November kamen 31.000 Zeilen dazu.

Der Knoten kennt **80 Transaktionsarten**, **185 HTTP-Endpunkte** und
**110 Umgebungsvariablen**.

### Die schwierigsten Stellen

| Funktion | Zeilen | Komplexität (gocyclo) | Wer erreicht sie |
|---|---:|---:|---|
| `replayTransactions` (`block.go:7296`) | 1.819 | 250 | jeder Block, auch von Peers |
| `AddPeerBlock` (`block.go:5113`) | 1.162 | 112 | Peers (P2P, Block-Push) |
| `ProduceBlock` (`block.go:2639`) | 1.137 | 99 | der Erzeuger |
| `blockTauglich` (`block_tauglich.go:359`) | 207 | 129 | jeder Block |

63 Funktionen liegen über Komplexität 30, 22 über 50, 4 über 100. Als Faustregel
gilt alles über 15 als schwer zu prüfen. Eine Funktion mit 250 unabhängigen Pfaden
kann kein Mensch beim Lesen vollständig im Kopf behalten, und sie ist die, die
über Kontostände entscheidet.

## 3. Befunde

Geordnet nach Schwere. **Hoch** heißt: Das betrifft Geld, Konsens oder den
Zugang zum System.

### H1 – Es gibt keine Prüfstufe, die ein Mensch erzwingt (hoch)

- **`main` ist in allen vier Repos ungeschützt** (`protected: false`, keine
  Rulesets). Kein PR ist Pflicht, und die CI muss vor dem Merge nicht grün sein.
  Force-Push und Löschen sind möglich.
- Das hat Folgen. Von den letzten 200 PRs im Haupt-Repo wurden **5 mit roter
  Prüfung** gemergt (#613, #540, #529: `db-tests`; #572: `workflows`; #528:
  `rauschen`). **7 wurden gemergt, bevor alle Prüfungen fertig waren**,
  darunter #708 vom 02.12., bei dem 8 von 16 Prüfungen noch liefen.
- Der Deploy auf C1 ist abgesichert: Er lässt die volle CI laufen und wartet auf
  die Freigabe in `produktion`. Der Merge selbst ist es nicht.
- Die Freigabe-Einstellungen der Umgebungen (`produktion`, `sicherung`,
  `quantenhardware`, `app-signatur`) sind von hier aus nicht lesbar. Laut
  `docs/SERVER_FREIGABE.md` sind sie richtig gesetzt. Geprüft ist das nicht.

### H2 – Die Sicherheitsprüfung ist nicht unabhängig, und sie fehlt bei 41 Kern-PRs (hoch)

AGENTS.md verlangt seit dem 29.09. für jede Änderung an Konsens, Signaturen,
Kontoständen und Contracts eine eigene Sicherheitsprüfung als PR-Kommentar.

- Von 279 PRs, die seitdem Kern-Code ändern (`x/humanity/keeper`, `mpc`, `wal`,
  `bereiche`, `secp`, `contracts`), haben **238 einen solchen Kommentar**, 237
  davon vor dem Merge. **41 haben keinen**, zum Beispiel #632 (Wächter Blockzeit,
  3 Kern-Dateien), #645, #676, #679, #696 und #698.
- Jeder dieser Kommentare stammt von einer KI-Sitzung, meist von derselben, die
  den Code geschrieben hat („getrennter Durchgang“). Das ist ein zweiter Blick mit
  denselben Augen. Abschnitt H3 zeigt, was dabei durchrutscht.
- `docs/AUDIT_ANFRAGE.md` sagt es selbst: „Bisher haben nur KI-Durchgänge den
  Code geprüft. Eine unabhängige menschliche Prüfung fehlt.“ Seit diesem Satz
  (03.11.) ist der zu prüfende Go-Code um 27 % gewachsen, von 109.809 auf
  139.186 Zeilen. Die Anfrage nennt noch „ca. 110.000“.

### H3 – Der Konsens-Kern beruht auf einer bekannten, offenen Grundursache (hoch)

Das ist das deutlichste Beispiel für „Code, den niemand ganz versteht“.

1. **Die Grundursache ist bekannt und offen.** Ein Knoten wendet Überweisungen
   schon bei der Annahme an, bevor ein Block ihre Reihenfolge festlegt. Mit zwei
   annehmenden Knoten laufen Kontostände deshalb auseinander. Das ist seit dem
   15.09. reproduziert (`zwei_produzenten_realdb_test.go`). Behoben ist es nicht
   an der Wurzel, sondern durch eine Sperre: Nur ein Knoten nimmt überhaupt an
   (`annahme_tor.go`, Abschnitt „Warum nicht die Wurzel“). Der Test, der den
   Fehler zeigt, wird übersprungen, solange man ihn nicht ausdrücklich anfordert.
2. **Beim Nachspielen wird übersprungen statt abgewiesen.** Ist eine Überweisung
   im Block für den nachspielenden Knoten nicht gedeckt, überspringt er sie und
   läuft weiter (`zustand_ablehnung.go:49`, seit dem 05.09.).
3. **Eine abweichende StateRoot ist nur eine Warnung.** Der Block wird trotzdem
   angehängt (`block.go:8879`). `BETA_BEREITSCHAFT.md` nennt das als bekannte
   Grenze bei einem einzigen Erzeuger.
4. **Die Kommentare widersprechen dem Code.** Direkt an dieser Stelle begründet
   der Kommentar, warum die Warnung genügt: Überweisungen würden bei fehlender
   Deckung mit `hardFailure` abgewiesen (`block.go:8895`). Seit dem 05.09. stimmt
   das nicht mehr (Punkt 2). Wenige Zeilen davor steht „This used to be
   warn-only“ (`block.go:8852`), als wäre die Warnung abgeschafft. Ein Leser, der
   den Kommentaren glaubt, versteht die Sicherheit dieser Stelle falsch.

Bei **einem** Erzeuger ist das beherrscht: Es gibt niemanden, mit dem man
uneins sein könnte. Der wichtigste nächste Schritt laut allen Listen ist aber
**ein zweiter Server mit eigenem Betreiber**. Genau dann wird diese Stelle
scharf. Die Regel „jeder Knoten prüft selbst“ (AGENTS.md, Frage 4) gilt hier nur
für einzelne Transaktionen, nicht für den Zustand nach dem Block. Vor einem
zweiten Erzeuger gehört dieser Teil von einem Menschen geprüft, der Ketten-Konsens
kennt.

### H4 – Ein Konto, ein Mensch, ein Server (hoch)

- Alle vier Repos, alle Server-Secrets und jede Freigabe hängen an **einem
  privaten GitHub-Konto** (Typ `User`). Der Umzug in eine Organisation mit zwei
  Inhabern und Pflicht-2FA ist seit dem 03.11. beschrieben
  (`docs/GITHUB_ORGANISATION.md`), aber nicht gemacht.
- Es gibt einen Validator (C1), einen Vergleichsdienst und einen Coordinator im
  Einzelbetrieb (Quorum 1). Laut Wache vom 02.12. gab es bis 08:18 UTC **0
  Registrierungen** an diesem Tag.
- Der private Schlüssel der Biometrie-Sicherung liegt nur offline beim Betreiber.
- **Einen Notfall- oder Nachfolgeplan gibt es nicht.** In `docs/` steht nirgends,
  was passiert, wenn der Betreiber vier Wochen ausfällt: wer Zugang bekommt, wo
  die Schlüssel liegen, wie Nutzer informiert werden.

### M1 – Die „Wache alle 10 Minuten“ läuft etwa alle 7 Stunden (mittel)

`wache.yml` ist auf `*/10 * * * *` gestellt, also 144 Läufe am Tag. Tatsächlich
gab es seit dem 03.11. **98 Läufe, das sind 3,4 am Tag. Der Median-Abstand liegt
bei 7,1 Stunden, der längste bei 21,5 Stunden.** GitHub drosselt geplante Läufe.
Auch `nachrechnen-beobachter` (stündlich 12–18 Uhr) lief heute zuletzt um 11:18
UTC.

Der Wachhund auf C1 selbst meldet per Telegram, kann aber nicht melden, wenn C1
ganz ausfällt. Einen Partner zum Fragen hat er nicht. **Ein Totalausfall von C1
kann deshalb einen halben Tag unbemerkt bleiben.**

### M2 – Viel toter und schlafender Code im Konsens (mittel)

- **12 Stichtage liegen vor dem Genesis-Zeitpunkt der laufenden Kette**
  (Neustart bei null am 15.11.2026, 16:00 UTC): `wirtschaftAktivAbUnix`,
  `zeitstempelPruefungAbUnix`, `chainIDWechselAbUnix`, `registerLeserAbUnix`,
  `erzeugerSchnittAbUnix`, `lebensnachweisAbUnix`, `umzugAbUnix`,
  `umzugCodeRegelnAbUnix`, `umzugNurLetzterCodeAbUnix`, `pqUeberweisungAbUnix`,
  `pqZusageAbUnix`, `quantenGeldAbUnix`. Für diese Kette gilt jede davon seit
  Block 1. Der Zweig „vor dem Stichtag“ ist damit vermutlich toter Code. Er wird
  trotzdem weiter gelesen und geprüft, und Deploy-Wächter bewachen ihn. Ob jeder
  dieser Zweige wirklich unerreichbar ist, muss einzeln geprüft werden. Manche
  Prüfungen lesen Zeitstempel aus der Transaktion, nicht aus dem Block.
- **Mindestens 5 Funktionen schlafen** (`MaxInt64`): Mitbestimmung, Quanten-Note,
  Checkpoint-PQ, Offline-Bargeld, Quantenleitungen. Sie liegen im Binary und
  müssen mitverstanden werden.
- **45 Test-Schalter (`…Override`) in 38 Produktionsdateien.** Gesetzt werden sie
  nur in Tests (geprüft), aber jeder ist eine zweite Wirklichkeit, die ein Leser
  im Kopf behalten muss.
- staticcheck findet 30 nie benutzte Funktionen (U1000).

### M3 – 27 Deploy-Wächter, durch Kopieren entstanden (mittel)

Vor jedem Deploy laufen 27 Wächter-Skripte. Die meisten sind Stichtag-Wächter
(`…-nicht-verpasst.sh`), Kopien voneinander mit ausgetauschten Namen. Jeder davon
liest eine Konstante mit einem eigenen `sed`-Muster und ein Feld aus
`/api/status`. Bei Formatfehlern schließen sie richtig ab (fail-closed). Zwei davon haben aber keinen eigenen Missbrauchstest:
`genesis-passt.sh` und `quanten-leitung-nicht-verpasst.sh`. Inhaltlich passen
beide heute zum Code (geprüft). Jeder neue Stichtag fügt einen weiteren Wächter
hinzu.

### M4 – Kein Ort, an dem steht, was offen ist (mittel)

Offene Punkte stehen verteilt in `SITZUNG_UEBERGABE.md` (2.247 Zeilen),
`OFFEN.md`, `ERINNERUNG.md`, `WAS_DU_NOCH_TUN_MUSST.md`, `BETA_BEREITSCHAFT.md`
und `LAUNCH_CHECKLISTE.md`. Sie widersprechen sich teils:

- `OFFEN.md` sagt im Kopf „Stand 08.10.2026“ und führt #307–#312 noch als „in
  Arbeit“, enthält aber Abschnitte bis zum 23.11.
- `BETA_BEREITSCHAFT.md` hat den Stand 11.11. und nennt eine Kettenhöhe von rund
  1,83 Mio. Seit dem Neustart vom 15.11. liegt die Höhe bei rund 1,43 Mio.
- „Betrieb – bei dir“ in `OFFEN.md` ist eine Liste aus dem Oktober. Bei keinem
  Punkt steht, ob er erledigt ist. Betroffen sind: `docker-proxy` auf
  `[::]:8080`, Schlüssel kleiner Ordnung, `COORDINATOR_BETREIBER_WALLET` und
  `VALIDATOR_BETREIBER_WALLET` und der Staffel-Stichtag. Dazu kommt der
  Widerruf des Railway-Tokens (`SERVER_FREIGABE.md`, Abschnitt „Offen“).
- Seit Wochen wiederholt offen und nur vom Betreiber lösbar: **Impressum und
  Datenschutz** (am 11.11. antworteten `/impressum` und `/datenschutz` mit 404;
  von hier aus nicht prüfbar), **DSGVO-Entscheidung**, DSFA nur als Entwurf,
  Zwei-Personen-Test, Deepfake-Aufnahmen und Gesichtsvergleich ohne Kalibrierung
  bei Biometrie im Echtbetrieb.

### N1 – Kleinere Funde (niedrig)

- **App:** `npm audit --omit=dev` meldet 4 hohe, 9 mittlere und 2 niedrige
  Funde. Darunter ist dieselbe `ws`-Lücke (GHSA-37g9-w4hg-h9qr), die in Aequitas
  am 02.12. behoben wurde (#708). Die meisten Funde betreffen Bauwerkzeuge, nicht
  die APK. Die CI der App schlägt aber erst bei „kritisch“ an, „hoch“ bleibt
  liegen.
- **Biometrie:** Der Arbeitsprozess für die Videozerlegung gibt als root seine
  Rechte an UID 61000+ ab. In der CI laufen die Tests nicht als root, dieser
  Produktionspfad wird dort also vermutlich nicht geprüft. Lokal als root
  scheiterten deshalb 3 von 884 Tests. Ursache war die Testumgebung, nicht der
  Code.
- **Repo-Größe:** 31 Versionen von `downloads/aequitas-app.apk` und ein Binary
  `aequitasd` stecken in der Historie. Das Repo ist laut GitHub rund 1,1 GB groß.
- **Kommentare mit Zeilennummern** wie „line ~1739“ in einer Datei mit 10.863
  Zeilen veralten bei jeder Änderung.

## 4. Was gut ist

Sehr kritisch heißt nicht ungerecht. Vieles ist besser als in typischen jungen
Projekten:

- **Tests:** Alle Go-Tests laufen mit `-race` grün (8 Pakete; der Kern braucht
  425 s). `go vet` ist sauber. staticcheck meldet 498 Punkte, fast alle Stil. Die
  20 Meldungen mit Fehlerverdacht habe ich einzeln angesehen, keine ist ein
  echter Fehler. In der App laufen 1.765 von 1.765 Tests grün, `tsc` ist sauber.
  Im Biometrie-Coordinator laufen 881 Tests grün, und `pip-audit` findet keine
  bekannten Lücken in Coordinator und Vergleichsdienst.
- **Server-Zugang:** Jeder Workflow mit Secrets läuft in einer Umgebung (59 von
  59). Der Root-Schlüssel ist aus den privaten Repos entfernt (29.10.). Images
  werden nur von `main` gebaut und per Commit-SHA ausgerollt. Der Deploy lässt
  die volle CI laufen.
- **Keine Schlüssel im öffentlichen Repo** (Mustersuche nach PEM-Schlüsseln und
  64-stelligen privaten Hex-Schlüsseln, auch in der Historie).
- **Fehler werden ehrlich dokumentiert,** etwa die Divergenz in
  `zwei_produzenten_realdb_test.go`. Die Wächter schließen bei Fehlern ab, und zu
  den meisten Grenzen gibt es Missbrauchstests.

Das Problem ist also nicht schlampiger Code. Das Problem ist, dass **Menge und
Tempo jede menschliche Prüfung überholt haben** und die automatischen Prüfungen
von derselben Quelle stammen wie der Code.

## 5. Was das für die Frage bedeutet

„Code, den niemand ganz versteht, ist selbst ein Risiko.“ Das trifft zu. Messbar
heißt es:

1. **Niemand prüft vor dem Merge.** Die Zahlen lassen keine andere Deutung zu:
   0 Reviews, Merge nach Minuten, bis zu 35 am Tag.
2. **Die KI-Prüfung ist nicht unabhängig.** Sie fängt Tippfehler, Grenzen und
   Rennen, wie die Tests zeigen. Teilt sie aber einen Denkfehler mit dem Autor,
   fängt sie ihn nicht. Ein Beispiel dafür ist H3: Der Kommentar im Kern
   begründet die Sicherheit mit einem Verhalten, das es seit drei Monaten nicht
   mehr gibt. Trotz rund 240 Prüfkommentaren steht dieser Widerspruch bis heute
   an der Stelle, die über die Sicherheit des Konsenses entscheidet.
3. **Der Code wächst schneller, als man ihn prüfen kann.** 31.000 Zeilen im
   November allein im Kern. Jede Woche ohne Bremse macht eine externe Prüfung
   teurer und unwahrscheinlicher.
4. **Das größte Einzelrisiko ist nicht der Code, sondern der eine Mensch.**
   Konto, Freigaben, Schlüssel und Server hängen an einer Person, und es gibt
   keinen Plan für ihren Ausfall.

## 6. Empfehlungen, in Reihenfolge

Die ersten drei kosten nichts und gehen sofort.

1. **`main` schützen** (GitHub → Settings → Rules → Rulesets, in den öffentlichen
   Repos Aequitas und Aequitas-App kostenlos): PR Pflicht, Status-Checks der CI
   Pflicht, kein Force-Push, kein Löschen. Damit kann nichts Rotes oder
   Halbfertiges mehr gemergt werden. In den privaten Repos geht das nur mit einem
   bezahlten Plan.
2. **Abkühlzeit für Kern-PRs:** Ein PR, der `x/humanity/keeper` oder
   `contracts/` ändert, wird frühestens am nächsten Tag gemergt und nie
   zusammen mit anderen. Nicht mehr als ein Kern-PR pro Tag.
3. **Feature-Stopp im Kern bis zur externen Prüfung:** keine neuen Stichtage und
   keine neuen Transaktionsarten mehr. Erlaubt sind nur Korrekturen, Löschen und
   Vereinfachen. Forschung wie Quantengeld, Iris und Mitbestimmung bleibt in
   `forschung/` oder schläft, bis der Kern geprüft ist. Das betrifft auch den
   begonnenen Stichtag der Mitbestimmung (siehe Übergabe).
4. **Kern verkleinern, bevor jemand ihn prüft:** die 12 Stichtage vor der Genesis
   samt ihrer alten Zweige entfernen. Das geht nur mit einem Nachweis, dass ein
   Nachspielen der echten Kette von Block 1 dieselbe StateRoot ergibt; der
   `nachrechnen-beobachter` kann ihn liefern. Dazu die schlafenden Funktionen,
   die in den nächsten drei Monaten nicht kommen, und die 30 unbenutzten
   Funktionen. Jeder Schritt ist ein kleiner eigener PR.
5. **Die Kommentare in `replayTransactions` an den Code angleichen** und auf
   einer Seite festhalten, was beim Anwenden eines Blocks gilt (Invarianten,
   „übersprungen“ gegen „abgewiesen“). Das ist der Prüfauftrag für den externen
   Prüfer.
6. **Externe Prüfung mit kleinerem Umfang:** nicht alle 139.000 Zeilen, sondern
   den Konsens-Kern, also das Anwenden und Annehmen von Blöcken, Kontostände,
   Signaturen und den Snapshot-Import. Die Anfrage in `AUDIT_ANFRAGE.md`
   aktualisieren und verschicken. Vor einem zweiten Erzeuger ist sie Pflicht
   (H3).
7. **Zweiter Mensch:** Organisation mit zwei Inhabern und 2FA
   (`GITHUB_ORGANISATION.md`). Für Kern-PRs ein zweiter, technisch fähiger
   Mensch, der vor dem Merge liest, zum Beispiel eine bezahlte Go-Entwicklerin
   für ein paar Stunden pro Woche.
8. **Notfallplan** (eine Seite): Wer bekommt Zugang, wenn der Betreiber ausfällt?
   Wo liegen Schlüssel und Wiederherstellungscodes, versiegelt? Wie werden Nutzer
   informiert? Was passiert mit der Kette?
9. **Echte Überwachung:** ein externer Dienst, der `/api/wache` alle paar Minuten
   abfragt und unabhängig von GitHub alarmiert. Das ist ein neuer Dienst und eine
   Entscheidung des Betreibers.
10. **Eine Liste statt sechs:** Die offenen Betreiber-Punkte kommen mit Datum und
    Status in eine Datei, die anderen verweisen darauf. Die Übergabe wird auf den
    aktuellen Stand gekürzt, der Verlauf ins Archiv verschoben.
11. **App-CI** bei „hoch“ rot machen und die `ws`-Lücke wie in Aequitas
    schließen.

## 7. Grenzen dieser Analyse

- Sie stammt von einer KI und ist damit nicht unabhängig (siehe oben).
- Der laufende Knoten war von hier nicht erreichbar. Der Live-Stand stammt aus dem
  Protokoll der Wache vom 02.12., 08:18 UTC.
- Die Einstellungen der GitHub-Umgebungen und die Secrets sind über die
  Schnittstelle nicht lesbar.
- `govulncheck` lief nicht lokal (Server gesperrt). Der CI-Job `schwachstellen`
  war beim letzten PR grün.
- Die Solidity-Tests liefen nicht (Compiler-Download gesperrt), die Tests des
  Proof-Servers auch nicht.
- 139.000 Zeilen wurden nicht Zeile für Zeile gelesen. Gelesen wurden die Stellen,
  auf die die Messungen zeigten.
- Den CI-Stand beim Merge habe ich nur für die letzten 200 PRs des Haupt-Repos
  geprüft.

## 8. Nachtrag vom 02.12.2026, abends

Beim Beheben sind zwei Lücken in diesem Bericht aufgefallen.

1. **Stichtage vor der Genesis: 23, nicht 12** (M2). Die Liste oben war
   unvollständig. Alle 23 sind einzeln geprüft, siehe
   `docs/STICHTAGE_VOR_GENESIS.md`. Ergebnis: Keiner lässt sich über einen
   Zeitstempel aus einer Transaktion herabstufen. Die Sorge „manche Prüfungen
   lesen Zeitstempel aus der Transaktion“ ist damit erledigt. Die alten Zweige
   sind tot und können in kleinen Schritten entfernt werden, mit dem
   Nachrechnen-Nachweis auf dem Server.
2. **staticcheck meldet mehr als die 30 unbenutzten Funktionen.** Neben 430
   Stilhinweisen (Großschreibung in Fehlermeldungen, Zahl statt
   `http.Status…`) gibt es 33 Funde der Fehlerklasse (SA). Alle sind
   nachgeprüft. **Keiner ist ein Fehler im Produktionscode:**
   - `contract_deploy.go` (5×, „Funktion ist nie nil“): `restoreOnFailure`
     wird direkt davor immer gesetzt. Die Prüfung ist immer wahr, nur der
     `else`-Zweig ist tot. Das Verhalten stimmt.
   - Drei Tests vergleichen einen Ausdruck mit sich selbst. Das ist Absicht:
     Sie rufen dieselbe Funktion zweimal auf, um zu zeigen, dass sie stabil
     ist.
   - `transfer_wal.go` (2×): eine Zeitmessung wird nicht verwendet. Das betrifft
     nur die Statistik.
   - Veraltete Schnittstellen (SA1019): im schlafenden Offline-Bargeld und in
     Tests.
   - Leere Sperrabschnitte, ungenutzte Werte und `nil` als Context: in Tests.

Auf `main` behoben: `main` ist in Aequitas und Aequitas-App geschützt (H1).

Geschrieben, aber **noch nicht auf `main`** (sechs Kern-Commits, die einzeln als
Kern-PR kommen, höchstens einer pro Tag; Reihenfolge und Stand in
`docs/SITZUNG_UEBERGABE.md`): die Kommentare an der StateRoot-Stelle (H3,
Punkt 4), Tests für beide Wächter ohne Test (M3), 29 der 30 unbenutzten
Funktionen (M2; `dbExec` bleibt, Begründung im Commit). Beim Entfernen fiel eine
Testlücke auf: Der Bündel-Test der RPC-Schnittstelle hätte vertauschte Antworten
nicht bemerkt. Auch der Test dafür liegt in diesen Commits. Bis sie gemergt
sind, gilt auf `main` der Stand des Berichts.

## 9. Nachtrag vom 03.12.2026

- **N1 nachgemessen:** In der Historie liegen 120 Versionen des gebauten
  Knotens `aequitasd` (zusammen rund 5,2 GB ungepackt), 7 Versionen der APK und
  2 einer `.exe`, nicht „31 Versionen der APK und ein Binary“. Heute ist keine
  davon mehr eingecheckt. Einzelheiten: `docs/REPO_GROESSE.md`.
- **M1:** Name und Kopfkommentar von `wache.yml` versprachen „alle 10
  Minuten“. Beide sagen jetzt, wie oft sie wirklich läuft.
- **H4:** Ein Entwurf für den Notfallplan steht in `docs/NOTFALLPLAN.md`, ohne
  Namen und Orte (Betreiberliste A6).
