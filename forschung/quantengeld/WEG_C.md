# Weg C – Quantengeld, das die Physik selbst unkopierbar macht

Stand 26.11.2026. Auftrag des Betreibers: „Quantengeld, das die Physik selbst unkopierbar
macht – das soll endlich stimmen. Erste Priorität: einen Weg finden.“

## Warum es heute nicht stimmt

Die S-Token im Hauptnetz entstehen in **einem** Auftrag auf einem Cloud-Quantenrechner:
Präparieren und Messen laufen im selben Schaltkreis bei IBM. Die Inhaberin bekommt nur
klassische Messwerte x. Sie hält nie einen Quantenzustand, den sie kopieren könnte. Ihr fehlt
nur das Wissen über die Präparation, und das schützt die Schwelle t von v.
Das ist Geheimhaltung, nicht Physik (`HEUTE.md` 3.3b: „Unfälschbar wird es erst, wenn die
Nutzerin selbst misst“).

## Was es wahr macht

**Die Inhaberin misst selbst einzelne Photonen**, die die Präparatorinnen ihr über eine
Quantenleitung schicken (Kent, Lowndes, Pitalúa-García, Rarity, npj QI 8, 28 (2022)).
- Jedes Photon trägt einen BB84-Zustand. Basen und Werte legen die Präparatorinnen aus ihrem
  eigenen Zufall fest und binden sie mit Prüfsummen auf der Kette (wie heute).
- Die Inhaberin misst jedes Photon in einer Basis ihrer Wahl, genau einmal. Ein Photon lässt
  sich nicht kopieren (No-Cloning). Wer es misst, erfährt nur eine Basis.
- Um an **beiden** Annahmestellen zu bestehen, bräuchte sie die Werte in beiden Basen. Das
  verbietet die Physik: Der beste Fälscher irrt bei 14,64 % der Stellen (ideal). Mit den
  Prüfgrößen aus `wiesner_parameter.py` besteht er höchstens mit 2⁻⁴⁰.
- Das gilt **auch dann, wenn sie ihr Gerät selbst baut und manipuliert**: Die Grenze kommt
  aus der Quantenmechanik, nicht aus einem Geheimnis.

Dann stimmt der Satz für die Inhaberin: Sie kann ihren Token physikalisch nicht verdoppeln.
Ehrlich bleibt:
- Wer präpariert, kennt seinen Abschnitt. Gegen Präparatorinnen schützt weiter die Schwelle.
- Nach dem Messen ist der Token wieder Daten. Bargeld von Hand zu Hand bleibt es nicht; das
  braucht Quantenspeicher (Variante W).

## Was schon da ist

| Baustein | Stand |
|---|---|
| Schranke des Fälschers über eine echte Leitung, λ(θ, β), Kents Lemma 2/3, Satz 1 | `wiesner_parameter.py` (`kent_qt1`, Selbsttest rechnet Kents Abb. 5 nach) |
| Prüfgröße je Annahmestelle mit Verkippung θ und freien Mehrphotonen-Stellen | `wiesner_parameter.py` (`s3_stichprobe`), Tabelle in `ANALYSE.md` 5c |
| Meldung der gemessenen Pulse Λ, öffentliche Teilmenge mit Zufall **nach** der Meldung | `s_kette.py` (`s3_meldung`, `s3_teilmenge`), mit Missbrauchstests |
| Befund: Zufall gehört den Präparatorinnen (β = 0), dann ist Kents Handsender nach Satz 1 auf 10⁻⁹ unfälschbar | `ANALYSE.md` 5c |
| Stichprobe nach der Bindung, Pfand der Inhaberin, Nachweis, Los der Präparatorinnen | im Knoten, laufen bzw. ab 27.11.2026 |

## Was fehlt (Plan)

| Schritt | Was | Wer |
|---|---|---|
| **C1** ✅ | Prüfgröße mit θ und Anteil freier Stellen. **Gebaut 26.11.:** `wiesner_kette.py` `K_LEITUNG`/`k_leitung` (Stufen 0/2/5/10°, frei bis 25 %, immer aufgerundet, sonst 0). Der Selbsttest rechnet **jede** Zelle exakt nach, Zeile 0 ist die alte Tabelle (nachgerechnet). Missbrauch: Die Tabelle für ideale Qubits ließe über 5° einen Fälscher weit über 2⁻⁴⁰ durch. Knoten `quanten_s_leitung.go` (nur Rechnung, noch nicht im Konsens), Prüfvektor `quanten_s_leitung_vektor.json` in der CI. Mutationen: 8 in der Spezifikation, 5 im Knoten, alle rot. | ich |
| **C2a** ✅ | **Register der Leitungen** (Entscheidung des Betreibers 27.11.: ⅔ der Prüfer, mindestens 5). Gebaut: `quanten_leitung_register.go` über die vorhandene Freischaltung. Eine Freischaltung `leitung-…` trägt ohne Gruppenordnung θ (Zehntelgrad, 0–100) und frei (ppm, ≤ 25 %) ein. Die Stimmen unterschreiben eine eigene Domäne, eine Stimme für einen Satz gilt also nie für eine Leitung. Vorlauf 30 Tage. Die Einträge stehen in einer eigenen Liste im Register, nie als Satz. Leer bleibt alles byte-gleich. Schläft hinter `quantenLeitungAbUnix`, Wächter `quanten-leitung-nicht-verpasst.sh`. 6 Tests mit Missbrauch, 17 Mutationen rot. | ich |
| **C2b-1** ✅ | **Meldung und Teilmenge im Knoten** (nur Rechnung, wie C1). Gebaut 27.11.: `quanten_s3_meldung.go`. Auf der Kette höchstens 65.536 gemeldete Pulse (das Vierfache von N_MAX), als Lücken kodiert (LEB128, genau eine Form, Hex, höchstens 512 KiB, Größe vor dem Lesen). Teilmenge wie `s_kette.s3_teilmenge` mit Zufall eines Blocks **nach** der Meldung. Spezifikation `s3_kodieren`/`s3_dekodieren` mit Selbsttest; Prüfvektoren `quanten_s3_vektor.json` und `quanten_s3_meldung_vektor.json` in der CI. Missbrauch: zweite Form, Überlauf, Grenzen, Zufall vor oder im Block der Meldung. 17 Mutationen, 16 rot; die übrige (Gleichstand zweier SHA-256) tritt nicht ein. | ich |
| **C2b-2a** ✅ | **Ablauf über eine Leitung, spezifiziert** (27.11.): `s_kette.py` `KetteS3`. (1) **Vormerken** durch den Ausgeber: K, Inhaberin, Leitung, Zahl der Pulse N, Wurzel der Prüfsummen über alle N Pulse, Deckung. Die Deckung liegt ab hier im Topf: Wer vormerkt, zahlt, das begrenzt Müll. Ohne Ausgabe geht sie nach `S3_FRIST` = 1 h zurück, höchstens 64 offene Vormerkungen. (2) **Melden** durch die Inhaberin, **genau einmal** (sonst würfelte sie neu, sobald sie den Zufall kennt), mindestens γ_det·N der Leitung. (3) **Ziehen** mit Zufall aus einer Zeit **nach** der Meldung, genau einmal. Stelle i des Tokens ist Puls teil[i]. (4) **Ausgeben**: n = |teil|, Prüfgröße je Annahmestelle ≥ `k_leitung(tol, t, v, θ, frei)`, 2k ≤ n, Wurzel der Vormerkung, Deckung genau einmal. Danach weiter wie S. Selbsttest mit 29 Prüfungen, davon 20 Angriffe. 15 Mutationen, alle rot. **Folgt daraus für C2a:** Die Leitung braucht auch γ_det im Register. | ich |
| **C2b-2b-1** ✅ | **γ_det im Register der Leitungen** (27.11.). Eine Freischaltung `leitung-…` trägt jetzt auch `gamma` (ppm, 1..10⁶, nie 0). Die Prüfer unterschreiben es mit (`…|theta:|frei:|gamma:|…`), ein nachträglich gesenktes γ passt also zu keiner Stimme. Register, Stand und Laden prüfen es streng. Ab dem Stichtag gehört `gamma` wie θ und frei nur an eine Leitung, an Satz, Anmeldung und Einlösung ist es ein Form-Fehler. Davor wird es überlesen wie von älteren Knoten. Weiter schlafend hinter `quantenLeitungAbUnix`. 9 Mutationen rot. | ich |
| **C2b-2b-2** ✅ | **Vormerken, Melden, Ziehen, Frist im Knoten** (27.11., schlafend hinter `quantenS3AbUnix` und `quantenLeitungAktiv`). `quanten_s3_vormerkung.go`, vier Arten `quanten_w_s3_vormerken`, `…_melden`, `…_ziehen`, `…_frist`. Vormerken nur durch einen Menschen, die Deckung geht in den Pfandtopf, die Werte der Leitung (θ, frei, γ) stehen fest in der Vormerkung. Je Ausgeber eine, höchstens 16 zugleich (= Token im Register). Die Meldung (höchstens 128 KiB Hex, unter der Grenze des Endpunkts) steht nur als SHA-256 im Register, das Ziehen bringt sie wieder. Die Runde ist fest: die erste drand-Runde ab Meldung + 600 s, die Meldezeit höchstens 120 s zurückdatiert. Jeder Knoten prüft die BLS-Signatur und zieht selbst. Nach 1 h zahlt die Frist die Deckung zurück (an die Wallet des Nullifiers, wie P3); erst dann ist der Platz frei. Kein anderes Prägen, keine Ausgabe und keine Bestellung mit einem vorgemerkten K. Spezifikation angepasst (explizite Frist, je Ausgeber eine, Abstand, Länge). **Offen für C2b-2b-3:** Abbruch nach dem Ziehen kostet nichts (die Deckung kommt zurück). Ein Ausgeber mit Inhaberin im Bund kann neu vormerken, bis eine Teilmenge viele freie Pulse trägt (Wahrscheinlichkeit wächst mit der Zahl der Versuche, wie Abbruch und neu Bestellen in Weg B, B2c). Vor dem Stichtag braucht es ein Pfand, das beim Abbruch nach dem Ziehen verfällt, oder eine Prüfgröße, die mit den Versuchen rechnet. | ich |
| **C2b-2b-3a** ✅ | **Pfand gegen Abbruch** (27.11., schlafend). Vormerken legt neben der Deckung ein Pfand in den Pfandtopf (`quantenS3PfandFuer` = wie Weg B: max(1 AEQ, ⌈10 % D⌉), Spezifikation `s_kette.s3_pfand`). Frist **ohne** Meldung: Deckung und Pfand zurück. Frist **nach** der Meldung: Deckung zurück, Pfand ans Grundeinkommen — auch ohne Ziehen, denn mit der Meldung steht die Runde fest, und ihr Zufall wird öffentlich. Das Register liest das Pfand streng (genau `quantenS3PfandFuer(D)`). Rechnung `s3_versuch.py`: Auch mit der Schwankung der freien Pulse in der Teilmenge besteht ein Fälscher je Versuch höchstens mit **2⁻³⁹·⁶** (θ 0/2/5/10°, tol 2/4/6, frei bis 25 %, n = 2k und N_MAX); Wiederholen kostet so im Mittel über 2³⁹ AEQ Pfand. 13 Mutationen im Knoten rot. | ich |
| **C2b-2b-3b** ✅ | **Ausgabe über die gezogene Teilmenge** (27.11., schlafend, `quanten_s3_ausgabe.go`). `quanten_w_s_ausgeben` mit vorgemerktem K: erst nach dem Ziehen, nicht nach der Frist, nur Ausgeber, Inhaberin, Wurzel und Deckung der Vormerkung, n = Zahl der gezogenen Pulse. Prüfgröße k = `quantenSKLeitung(tol, t, v, θ, frei)` mit den festgehaltenen Werten; k = 0 oder 2k > n abgewiesen. Der Token merkt sich `pulse`, `n_puls`, `k_min` (fehlen bei bisherigen Token: StateRoot gleich). Stelle i ist Puls teil[i]: Einlösen und Nachweis (P4) prüfen Prüfsumme und Pfad zum Blatt teil[i] im Baum über **alle** Pulse (bis 26 Glieder; bisherige Token weiter 14). Jede Stichprobe beim Anmelden ≥ k_min. Deckung aus dem Pfandtopf genau einmal in den W-Topf, Pfand zurück. Spezifikation `ausgeben_s3` ohne erklärtes k (es wird erst beim Anmelden sichtbar), Selbsttest mit echter Prägung über 6.000 Pulse bis zum Einlösen. Knoten: voller Ablauf mit 20.000 Pulsen (15 Pfadglieder). | ich |
| **C2b-2b-4** ✅ | **Mehrere Sender** (27.11., Entscheidung des Betreibers: „Beides“ – Kette für mehrere Sender, erster Versuch darf mit einem Sender laufen, offen gekennzeichnet). Die Vormerkung nennt die Zahl der Sender v (1..64, ≤ N; Ausgeber unterschreibt sie mit). Sender x schickt die Pulse seines Abschnitts [(x−1)N/v, xN/v). **Angriff, den das schließt:** Die Inhaberin weiß, welcher Puls von welchem Sender kommt; im Bund mit einem Sender meldete sie bevorzugt dessen Pulse, und der Token bestünde fast nur aus Stellen, die die Fälscherseite kennt. Darum muss **jeder Abschnitt für sich** mindestens γ_det seiner Pulse melden, und die Teilmenge zieht aus **jedem Abschnitt gleich viele** (je = min(kleinster Abschnitt, N_MAX/v)). Stelle (x−1)·je … x·je−1 des Tokens liegt damit im Abschnitt von Sender x = Validator x (wie die Abschnitte von Weg A). Ausgabe nur mit genau v Validatoren. Mit v = 1 byte-gleich wie bisher (Prüfvektoren unverändert). Ansicht `sender` (1 = ein vertrauter Sender). Spezifikation `s3_abschnitt_pulse`, `s3_meldung_abschnitte`, `s3_teilmenge_abschnitte`, Prüfvektor `--vektor-s3-sender` in der CI. 17 Mutationen rot. | ich |
| **C2b-2b-3c** | Werkzeuge und App. **Teil 1 ✅ (27.11., App #151):** die App als Inhaberin – Vormerkung streng lesen, Meldung aus der Empfänger-Datei (je Abschnitt ≥ γ_det), Kodierung, Unterschrift, Ziehen mit der festen drand-Runde, Teilmenge wie die Kette. Prüfvektor App → Knoten (`quanten_s3_inhaberin_vektor.json`): der Knoten nimmt genau diese Körper an und zieht mit dem echten quicknet-Beacon dieselbe Teilmenge. **Teil 2: Annahmestelle über Pfade statt Blätter (Spezifikation ✅ 07.12., im Knoten und in der App offen).** Heute lädt die Annahmestelle alle n Blätter und rechnet die Wurzel selbst. Über eine Leitung ist die Wurzel die über alle N Pulse (realistisch 0,1–1,1 M → 3–35 MB Blätter, Grenze 2²⁶ → 2 GB): zu viel für ein Handy. **Spezifikation 07.12. (`kasse.py`, Schritt A4 in `UEBERGANG.md` 10):** Statt eines Pfads je Stelle lädt die Stelle die n Blätter des Tokens (Stelle j = Puls teil[j]) mit **einem** Mehrfach-Beweis gegen die Wurzel der Kette (`s_kette.s3_mehrfachbeweis`, im Knoten `quanten_s3_beweis.go`). Bei N = 509.772 Pulsen und n = 11.463 Stellen sind das 2,1 MB statt 16,3 MB. Von jedem Sender bekommt sie die Werte ihrer Stellen mit Salz und prüft selbst: Blatt, Stellen-Bit, die Bindung der Stichprobe (v2) und `k_min` (`stelle_laden_pfade`). Die Pulse liest sie aus der Ansicht des Tokens (`pulse`, `n_puls`, `sender`). Dazu das Ausgeber-Werkzeug (Blätter der Sender, Wurzel über alle N Pulse, Vormerken mit v Sendern, Ausgabe; `Ausgeber`). Offen: dasselbe im Knoten und in der App (C4), Offenlegen in kleineren Teilen (lange Pfade). Dann **Stichtag** `quantenS3AbUnix` mit Deploy-Wächter. Voraussetzung für den Stichtag: eine eingetragene Leitung (C2a) und Geräte (C4). | ich / Betreiber |
| **C2b-3** | Pulse statt Qubits: Die Präparatorinnen binden ihre Pulse mit Prüfsummen, der Ablauf S läuft auf der Teilmenge. | ich |
| **C3** ✅ | Format Empfänger ↔ App. **Gebaut 27.11.:** App `lib/quantenSEmpfaenger.ts`. Format `aequitas-empfaenger-v1` mit {format, k, n_puls, messungen: [[puls, basis, bit]]}, streng gelesen (Größe vor dem Parsen, genau diese Felder: kein Gerät bescheinigt sich selbst; K muss passen; Pulse aufsteigend und verschieden; Grenzen 2²⁶ Pulse, 10⁶ Messungen). Meldung Λ und Teilmenge rechnen gleich wie `s_kette.py` (Prüfvektor `--vektor-s3`, in der CI gegen die Spezifikation). Ein Nachbau des Empfängers dient nur Tests. 28 Tests, 7 Mutationen rot. Jedes Gerät, das dieses Format liefert, passt. | ich |
| **C3b** ✅ | **Preprint** (02.12.2026): `EPRINT_ENTWURF.md` §4.5 beschreibt Weg C (Sender und Abschnitte, Melden/Ziehen/Ausgeben, Pfand gegen Abbruch, Mehrfach-Beweis, Gerätevorgabe, ehrlicher Stand). Vorlage 4 in `ANSCHREIBEN.md` verweist darauf. Einreichen bei IACR ePrint und Verschicken: Betreiber. | ich / Betreiber |
| **C4** | Gerät und Partner: Sender bei den Präparatorinnen, Empfänger bei der Inhaberin. Kandidaten sind die Gruppen der Arbeit (Bristol: Handsender; Cambridge: Theorie); Vorlage `ANSCHREIBEN.md`. | Betreiber |
| **C5** | Messung am Gerät: Fehler E, Verkippung θ, Mehrphotonen-Anteil, Seitenkanäle (Kents Annahmen A und G). Erst mit diesen Werten gibt es eine Prüfgröße. **Werkzeug 06.12.:** `leitung_pruefen.py` mit `MESSPROTOKOLL.md`. θ aus der Tomographie, μ aus der Kalibrierung, e und γ aus Testläufen, je vorsichtig geschätzt; frei für den kleinsten Token der Leitung; abgelehnt bei einer Erkennungsrate, die vom Zustand abhängt. Die übrigen Seitenkanäle belegt das Labor gesondert. | Partner, ich |
| **C6** | Erster Token über eine echte Leitung im Hauptnetz, öffentlicher Nachweis, Gutachten. Dann darf die Website ohne „entwickelt“ sagen: unkopierbar durch Physik. | alle |

## Gerätevorgabe: welches Gerätepaar reicht (`s3_geraet.py`, 27.11.2026)

Gerechnet mit den Regeln der Kette (`k_leitung`, 2k ≤ 16.384, Meldung ≤ 65.536, Mehrphotonen-Pulse
alle als dem Fälscher bekannt). Annahmen, keine Messung: Detektor × Kopplung η = 0,5 (Si-SPAD bei
850 nm, laut Händler ~58 %), Durchlass T = 0,9, Fehler e = 2 %, Verkippung 2°, 1 MHz.

| mittlere Photonenzahl μ | t 1 von 1 | t 2 von 3 | t 3 von 5 | t 4 von 7 |
|---|---|---|---|---|
| 0,03 | k 1.536 (0,23 M Pulse) | k 4.640 (0,69 M) | k 7.320 (1,09 M) | k 7.320 (1,09 M) |
| 0,05 | k 1.848 (0,17 M) | k 4.640 (0,42 M) | k 7.320 (0,66 M) | k 7.320 (0,66 M) |
| 0,10 | k 2.288 (0,10 M) | k 7.320 (0,33 M) | nein | nein |
| 0,20 | nein | nein | nein | nein |

- **Ein Eigenbau reicht rechnerisch:** ein abgeschwächter Laser mit μ ≤ 0,05, Si-SPAD-Detektoren, eine kurze
  Strecke. Ein Token braucht unter einer Sekunde Pulse, eine echte Note fällt seltener als 10⁻⁶ durch.
- **Zu viel Licht oder zu viel Verlust geht nicht:** Ab μ ≈ 0,2 oder bei 5 % Gesamt-Wirkungsgrad sind über
  25 % der gemeldeten Stellen Mehrphotonen-Pulse; die Kette nimmt das nicht an (fail-closed).
- **Absprache kostet Licht:** Damit t − 1 Präparatorinnen im Bund nicht reichen, muss μ kleiner sein
  (0,05 statt 0,10). Das Gerät muss dafür nur länger senden.

**Designfrage, die aus der Schwelle folgt (offen, C4):** Wer den Sender bedient, kennt die Werte der
Pulse, die er sendet. Ein einziger Sender heißt also: Sein Betreiber ist **eine** Präparatorin, die
alles kennt (t = 1 von 1). Gegen die Inhaberin schützt dann die Physik, gegen den Senderbetreiber nur
Vertrauen. Für eine Schwelle t von v braucht es **v Sender**, die je ihren Abschnitt der Pulse schicken
(ein Sender ist billig: Laser, Abschwächer, Polarisationsmodulator; teuer sind die Detektoren beim
Empfänger). Erst mit mehreren Sendern ist Weg C zugleich physikalisch und dezentral.

## Hardware, ehrlich

- **Handys reichen nicht.** Ein Empfänger braucht Einzelphotonen-Detektoren in zwei Basen. Es
  gibt sie im Labor und als Prototyp-Handgeräte, nicht im Laden.
- **Erster Ort:** eine Annahme-Kasse oder ein Labor mit Empfänger, an dem Inhaberinnen ihren
  Token abholen. Das ist kein Alltag, aber der erste echte Beweis: Ein Token, den die Physik
  vor dem Verdoppeln schützt, auf einer öffentlichen Kette.
- **Laserpulse statt Einzelphotonen** gehen, wenn die mittlere Photonenzahl klein ist. Die
  Mehrphotonen-Pulse gelten dann als frei für den Fälscher, und die Stichprobe wird größer
  (`ANALYSE.md` 5c, Tabelle).

## Warum das die Revolution wäre

Physikalisch unfälschbare Token gibt es bisher nur im Labor, mit einer Bank, die alles weiß
(Kent u. a., Bozzio u. a.). Weg C verbindet drei Dinge zum ersten Mal:
- eine **öffentliche Kette**, die jeden Token nur einmal einlöst;
- **ausgeloste Präparatorinnen** statt einer Bank;
- den **Schutz durch die Physik** bei der Inhaberin.
