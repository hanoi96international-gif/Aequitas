# Übergang: Quantengeld, solange es keinen Quantenspeicher gibt

Stand 06.12.2026. **Forschung und Plan, kein neuer Code im Kern.** Rechnung:
`uebergang.py` (Selbsttest in der CI). Was nur du tun kannst, steht in
`docs/BETREIBER_LISTE.md` (Abschnitt F).

Deine Frage vom 06.12.2026:

> „Das Problem ist ja weiterhin das ohne richten Quantenspeicher alles nur kurze Zeit
> nachgewiesen werden kann. Über den IBM erfolgt ja ein Nachweis. Kann das nicht als
> Template festhalten und als Beweis speichern um eine Übergangslösung zu bauen bis es
> mehr Hardware gibt“

## 1. Kurze Antwort

1. **Ja, und das läuft schon.** Genau das ist Variante S: Der IBM-Lauf misst sofort, das
   klassische Ergebnis x wird festgehalten, und x ist der Token. Einen Quantenspeicher
   braucht das nicht. Im Hauptnetz läuft es seit 17.11.2026.
2. **Was gespeichert ist, ist klassisch.** Vor dem Verdoppeln schützt dann nicht die Physik,
   sondern zweierlei: Die Kette löst jeden Token nur einmal ein, und die Inhaberin kennt die
   Präparation nicht. Wer den IBM-Auftrag absetzt, kennt sie, und der Anbieter auch.
3. **Als Beweis für andere gibt es R7** (seit 20.11.2026): Nach dem Ende eines Tokens legen
   die Validatoren die Präparation offen, und jeder rechnet sie gegen die Kette nach. R7
   beweist nicht, dass ein Quantenrechner gemessen hat, und er wird heute nur 90 Tage
   aufbewahrt. Dauerhaft speichern lässt er sich leicht (Abschnitt 5, P3).
4. **Physik statt Geheimnis gibt es ohne Speicher:** Die Inhaberin, oder eine Kasse für
   sie, misst selbst Photonen, deren Präparation sie nicht kennt (Weg C). Die Regeln der
   Kette dafür sind gebaut und schlafen. Es fehlen die Werkzeuge für die Annahme über eine
   Leitung (Teil 2, `WEG_C.md` C2b-2b-3c) und eine gemessene Leitung. Die Bauteile gibt es
   zu kaufen, Handsender als Prototypen in Laboren. Dazu braucht es einen Partner für das
   Gerät und dein Wort für den Stichtag (eine Ausnahme vom Feature-Stopp).
5. **Nur Bargeld von Hand zu Hand braucht Speicher** (Variante W). Darauf wartet erst
   Stufe 3.

## 2. Drei Lesarten von „als Vorlage festhalten“

| Lesart | Was gespeichert wird | Was gegen Verdoppeln schützt | Urteil |
|---|---|---|---|
| **V1 Zertifikat** (in der Rechnung: Zertifikat) | „Note N war echt, IBM-Auftrag J“, unterschrieben | Offline nichts: Eine Kopie ist bitgleich. Online die Kette, dann ist es eine Buchung | Kein Quantengeld. Nicht bauen |
| **V2 Messergebnis als Token** (in der Rechnung: Cloud; Variante S heute) | x der Inhaberin, Bindungen auf der Kette | Kette und Geheimnis der Präparation | Läuft. Der Übergang, ehrlich benannt (Abschnitt 6) |
| **V3 Präparation als Vorlage** für weitere Token | Basen und Werte eines Laufs | Nichts | Nie: Nach dem Ende legt R7 die Präparation offen. Eine wiederverwendete Vorlage gäbe den nächsten Token preis |

## 3. Die Rechnung (`python3 -I uebergang.py`)

Verglichen werden drei Wege: ein gespeichertes **Zertifikat**, ein S-Token aus einem
**Cloud**-Auftrag (heute) und ein S-Token über **Photonen** (Weg C). Frage: Wie oft kommt
der stärkste Angreifer eines Wegs mit **demselben** Token an einer
**zweiten** Annahmestelle durch? Gerechnet mit den Regeln der Kette (Toleranz 4 %,
Prüfgröße k aus `K_TABELLE`/`K_LEITUNG`, `MIN_TREFFER`, unentschieden darf er wiederholen).
Ziel der Kette: höchstens 2⁻⁴⁰.

| Weg | Angreifer | besteht |
|---|---|---|
| Zertifikat, offline | Kopie | **1 (immer)** |
| Zertifikat, Kette prüft online | Kopie | 0 (eine Buchung) |
| Cloud heute, 1 von 1, k 840 | Inhaberin allein | 2⁻²⁸² |
| Cloud heute, 1 von 1, k 840 | mit dem einzigen Präparator (C1) oder dem Anbieter | **1 (immer)** |
| Cloud, Abschnitte 3 von 5, k 3.472 | mit 2 von 5 Präparatorinnen | 2⁻⁵³² |
| Cloud, Abschnitte 3 von 5, k 3.472 | mit dem Anbieter (sieht alle Aufträge) | **1 (immer)** |
| Photonen ideal, 3 von 5, k 3.472 | Inhaberin allein, eigenes Gerät | 2⁻¹⁵⁵ |
| Photonen ideal, 3 von 5, k 3.472 | Inhaberin mit der Kasse im Bund | 2⁻¹⁵⁵ |
| Photonen ideal, 3 von 5, k 3.472 | mit 2 von 5 Sendern | 2⁻⁴⁸ |
| Photonen ideal, 3 von 5, k 3.472 | mit 3 von 5 Sendern | **2⁻¹²** (Schwelle erreicht) |
| Photonen über Leitung (θ 2°, 7 % Mehrphotonen-Pulse, Toleranz 4, k 7.320) | Inhaberin allein | 2⁻²³² |
| Photonen über Leitung (wie oben) | mit 2 von 5 Sendern | 2⁻⁵⁰ |
| Photonen über Leitung (wie oben) | mit 3 von 5 Sendern | **0,099** (Schwelle erreicht) |

Die Leitung ist die aus `s3_geraet.py` (μ 0,05, η 0,5, Durchlass 0,9, Fehler 2 %,
θ 2°, 1 MHz): angenommen, nicht gemessen.

**Lesart:**
- Das **Zertifikat** ist eine Buchung, kein Quantengeld.
- Die **Cloud** schützt durch ein Geheimnis. Gegen die Inhaberin allein ist das sehr stark,
  gegen den, der einen Auftrag absetzt, oder den Anbieter gar nicht.
- **Photonen** schützen durch Physik. Weder ihr eigenes, manipuliertes Gerät noch eine Kasse
  im Bund helfen der Inhaberin. Brechen können nur t Sender zusammen.

**Wie die Zahlen geprüft sind:** Eine eigene Simulation rechnet Zustände und Messungen nach
der Born-Regel. Die Fehlerraten 50 % (Cloud) und 14,64 % (Photonen, Breidbart) setzt sie
nicht ein, sie entstehen dort. Formel und Simulation stimmen bei kleinen Prüfungen
überein, auch bei k = 6, wo mehr als die Hälfte der Prüfungen unentschieden bleibt. Der
Selbsttest hält jede Zeile der Tabelle fest: Name, Prüfgröße, Fehlerrate, Urteil und die
ganze gedruckte Zeile. 28 Mutationen machen ihn rot (die Liste steht in der Beschreibung
von PR #749), darunter: Breidbart-Winkel falsch, `<` statt `<=`, Anteil der Absprache
vergessen, Kasse mit Wissen, Unterschrift ungeprüft, Mehrphotonen-Pulse oder Verkippung
vergessen, falsche Prüfgröße, Anbieter ohne volles Wissen, Mindestzahl der Treffer
vergessen, Marke „← bricht“, Exponent, Schwelle der Schreibweise oder Spaltenbreite falsch
gedruckt.

**Grenzen:** „besteht“ ist die Wahrscheinlichkeit, **eine** Prüfung zu bestehen, wie in den
Tabellen der Kette. Die strenge Schranke für „beide Vorlagen bestehen“, auch gegen
verschränkte Angriffe, steht in `kohaerent.py`. Für Photonen gelten Kents Annahmen an das Gerät
(Seitenkanäle gemessen und begrenzt, `ANALYSE.md` 5c).

## 4. Warum die Cloud nie zur Physik wird

Ein Cloud-Auftrag enthält Präparation **und** Messung. Wer ihn absetzt, schreibt die
Präparation in den Schaltkreis, und der Anbieter führt ihn aus. Entsteht der Zufall der
Präparation im Schaltkreis selbst, bekommt der Absender trotzdem alle Ergebnisse zurück.
Daran ändert keine Kohärenzzeit etwas und kein besserer Chip, auch keine Ionenfalle.

Gegen die Inhaberin allein schützt nur, dass sie die Präparation nicht kennt. Ein
klassischer Zufallsgenerator mit demselben Geheimnis schützte genauso gut. Der IBM-Lauf
zeigt, dass der Ablauf auf echter Hardware läuft. Unkopierbar macht er den Token nicht.

Physik schützt erst, wenn der Quantenzustand selbst bei der Inhaberin ankommt: heute als
Photonen über eine kurze Leitung (Weg C), später in ihren eigenen Speicher (Variante W).

## 5. Die Hauptprobleme und was dagegen hilft

| # | Problem | Lösung | Stand | Nächster Schritt | Wer |
|---|---|---|---|---|---|
| P1 | Kein Speicher: Ein Zustand lebt Mikrosekunden | Kein Bargeld von Hand zu Hand. Der Token wird an genau einer Annahmestelle eingelöst; weitergegeben wird über die Kette (normale Überweisung) | S läuft seit 17.11. | nichts zu bauen. Maßstab für künftige Hardware: Kohärenzzeit ≥ 2,5 bis 10 × Lagerzeit (`rauschen.py`) | – |
| P2 | Geheimnis statt Physik | Weg C: Photonen, die Inhaberin oder eine Kasse misst selbst; Sender bei den Präparatorinnen | Regeln der Kette gebaut, schlafen (`quantenS3AbUnix`); App liest die Messdatei des Empfängers (C3) | Partner für Sender und Empfänger (C4), Messung am Gerät (C5), C2b-2b-3c Teil 2 (Annahmestelle über Pfade). Die Pfade liefern die Validatoren; das ist voraussichtlich Arbeit im Kern und braucht deine Ausnahme vom Feature-Stopp | du (C4), ich (Teil 2) |
| P3 | Beweis für andere | R7 nach dem Ende, dazu ein **dauerhaftes Archiv** | R7 läuft; nur im Speicher (≤ 64) und 90 Tage als Artefakt | Workflow, der jeden R7-Nachweis nach dem Nachrechnen dauerhaft ablegt (außerhalb des Kerns). Dem Archiv muss niemand glauben: Jeder Nachweis lässt sich gegen Wurzel und Proben auf der Kette nachrechnen | ich, auf dein Wort |
| P4 | Ein Präparator und ein Anbieter kennen alles | Weg B: ausgeloste Präparatorinnen mit eigenem IBM-Konto, Pfand, Schwelle t von v | aktiv seit 26.11.; es fehlen Menschen: mindestens 12 (3 von 4) bzw. 21 (4 von 7) | Präparatorinnen gewinnen (`docs/PILOT_PRAEPARATORINNEN_GESUCHT.md`). Solange alle IBM nutzen, sieht IBM alle Abschnitte; ein zweiter Anbieter wäre neue App-Funktion, also erst nach den Fehlern | du |
| P5 | Nur KI-geprüft | Preprint, Gutachten, externe Prüfung | Entwurf fertig (`EPRINT_ENTWURF.md`) | einreichen bei IACR ePrint (F1), dann Vorlage 4 an die Gruppe um Kent und Rarity | du |
| P6 | Offene Befunde | B1 bis B3 (Fristen, Plätze je Mensch), N1 bis N3 und H1 bis H6 aus der Prüfung von #748 | N1 bis H6 behoben (A2, #750); Entwurf für B1 und B2 in `OFFEN.md` F | B1 und B2 brauchen deine Ausnahme (E10), B3 deine Wahl (E11) | du |
| P7 | Feature-Stopp im Kern | Stichtag von Weg C ist ein neuer Stichtag | gilt bis zur externen Prüfung | Ausnahme mit ausdrücklichen Worten, wenn Gerät und Partner da sind | du |

## 6. Stufen und was jede sagen darf

| Stufe | Was läuft | Darf gesagt werden | Darf **nicht** gesagt werden |
|---|---|---|---|
| **0 heute** | S über die Cloud, Präparation bei C1 oder bei Validatoren, R7 | „Token, auf echter Quantenhardware präpariert und gemessen; nach dem Ende öffentlich nachrechenbar“ | „unkopierbar“, „durch Physik geschützt“, „Quanten-Bargeld“ |
| **1 Übergang** | Weg B mit genug Präparatorinnen (≥ 12), Pfand der Inhaberin und Betrugsnachweis (seit 27.11.), R7 im dauerhaften Archiv | zusätzlich: „verteilt präpariert, keine einzelne Präparatorin kennt den Token“ (mit dem Hinweis: der Anbieter sieht die Aufträge) | wie Stufe 0 |
| **2 Physik** | Weg C an einer Kasse oder im Labor, mehrere Sender, Gerät gemessen (C5), erster Token im Hauptnetz mit Nachweis (C6), Gutachten | „Die Inhaberin kann ihren Token physikalisch nicht verdoppeln; gegen die Sender schützt die Schwelle“ | „Bargeld“, „offline weitergeben“ |
| **3 Bargeld** | Variante W mit Speicher in der Hand | „Quanten-Bargeld“ | – |

## 7. Weg C praktisch: die Kasse

**Die Idee:** Ein Handy kann keine Einzelphotonen messen. Darum steht der Empfänger an einer
**Kasse** (ein fester Ort wie ein Labor oder ein Laden, später ein Automat). Die Inhaberin
kommt hin, die Kasse
misst für sie, die Sender stehen bei den Präparatorinnen. Lowndes u. a. (Bristol, 2021)
beschreiben feste Empfänger, zu denen Nutzer ihre Handsender bringen, und nennen sie
Quanten-Geldautomaten. Für den Token heißt das: Die Sender der Präparatorinnen schicken an
den festen Empfänger der Kasse.

**Wem die Kasse was schuldet:**
- **Fälschen kann sie nicht.** Unter den Annahmen von Kent u. a. (gleiche Photonen, kein
  Seitenkanal, die Kasse ist kein Sender) hat sie im Bund mit der Inhaberin nichts als
  dieselben Photonen, und jedes lässt sich nur einmal messen. Die Tabelle oben setzt darum
  für die Kasse im Bund dieselbe Zeile wie für die Inhaberin allein: 2⁻¹⁵⁵.
- **Stehlen kann sie nicht.** Binden, Wählen und die Vorlage unterschreibt nur die Inhaberin
  mit ihrem Schlüssel (`quanten_s_rollen.go`). Die Kasse kennt x, aber sie kann den Token
  nicht vorlegen.
- **Stören kann sie.** Meldet sie falsche Messwerte, fällt der Token durch. Dafür vertraut
  die Inhaberin der Kasse wie einem Geldautomaten. Das ist eine Frage der Richtigkeit, nicht
  der Sicherheit des Geldes.
- **Die Sender müssen versiegelt sein:** Ein Sender, der mehr verrät als sein Photon
  (Seitenkanäle: Zeitpunkt, Spektrum, Mehrphotonen-Pulse), schwächt die Schranke. Das misst
  C5.

**Geräte, die es gibt (Recherche 06.12.2026, Preise vor einer Bestellung als Angebot
einholen):**

| Teil | Beispiel | Werte | Quelle |
|---|---|---|---|
| Handsender BB84 | LMU München | 100 MHz, Fehler 2,4 %, Kurzstrecke im Freiraum | Vest u. a., Phys. Rev. Applied 18, 024067 (2022) |
| Handsender, billig | Bristol | 65 g, 3,15 W, 80 MHz, fester Empfänger als „Quanten-Geldautomat“ | Lowndes u. a., EPJ Quantum Technology 8 (2021) |
| Detektor beim Empfänger | Si-SPAD, Excelitas SPCM-AQRH | ab etwa 2.700 € je Stück (Klasse -10), etwa 9.400 € (Klasse -16), Lieferzeit etwa 23 Wochen | DigiKey, Stand 06.12.2026 |
| Lehraufbau | Lissabon, abgeschwächter Laser, Zeitmultiplex spart Detektoren | **nur drei Zustände**: für Token braucht es vier, also nur als Bauvorbild | arXiv 2403.02309 |

**Schätzung, keine Zusage:** Ein Empfänger braucht zwei Detektoren (aktive Basiswahl) oder
vier (passive), dazu Optik und Zeitmessung. Allein die Detektoren kosten damit nach der
Tabelle etwa 5.400 bis 10.800 € (Klasse -10) oder 18.800 bis 37.600 € (Klasse -16). Ein
Sender ist billig (Laser, Abschwächer, Modulator). Der teure Teil ist nicht die Hardware,
sondern **C5**: Fehler, Verkippung, Mehrphotonen-Anteil und Seitenkanäle messen.
Darum ist ein Partner mit Labor besser als ein Eigenbau. Naheliegend sind Kent (Cambridge)
und die Gruppe in Bristol (Rarity, Lowndes): Sie haben das Verfahren veröffentlicht, es im
Labor getestet und den Handsender gebaut (Vorlage 4 in `ANSCHREIBEN.md`).

**Wie viele Sender:** Mit einem Sender kennt sein Betreiber alles (t = 1 von 1). Gegen die
Inhaberin schützt dann die Physik, gegen den Betreiber des Senders nur Vertrauen. Der erste
Versuch darf so laufen, offen gekennzeichnet (deine Entscheidung vom 27.11.). Für 3 von 5
braucht es fünf Sender.

## 8. Beweis für andere: was geht, was nicht

| Weg | Beweist | Beweist nicht | Stand |
|---|---|---|---|
| R7 nach dem Ende | Die Präparation war bei der Ausgabe festgelegt; Treffer und Fehler je Stelle | dass ein Quantenrechner gemessen hat | läuft |
| Dauerhaftes Archiv der R7-Nachweise | dasselbe, auch nach 90 Tagen; jeder rechnet gegen die Kette nach | dasselbe | Vorschlag (P3) |
| IBM-Auftragskennung auf der Kette | Es gab einen Auftrag | prüfbar nur mit Zugang zu dem IBM-Konto | läuft |
| zkTLS (z. B. TLSNotary) | „IBM hat zu Auftrag J dieses Ergebnis geliefert“, ohne IBM zu fragen | dass Präparation und Messung ehrlich waren; TLSNotary kann heute nur TLS 1.2, TLS 1.3 ist in Arbeit | Forschungsoption, nicht jetzt |
| Weg C mit gemessenem Gerät (C5, C6) | Die Inhaberin konnte nicht verdoppeln | – | Plan |

**Ehrlich:** Kein gespeicherter Cloud-Nachweis macht aus einem Geheimnis Physik. Er macht
nachprüfbar, dass sich niemand nachträglich etwas ausgedacht hat. Das ist für den Übergang
viel wert, aber es ist etwas anderes.

## 9. Was du entscheiden oder besorgen musst

Diese Punkte stehen in `docs/BETREIBER_LISTE.md`, Abschnitt F, mit Datum und Status.
Kurz:

1. **Preprint einreichen** (F1): IACR ePrint, dann Vorlage 4 verschicken. Davon hängen
   Partner, Gerät und Gutachten ab.
2. **Partner und Gerät für Weg C** (F2): kostenlos über eine Uni (Vorlage 5) oder Kent und
   Bristol (Vorlage 4); Messung C5. Der Plan dazu steht in Abschnitt 10.
3. **Präparatorinnen für Weg B** (F2): mindestens 12.
4. **Dauerhaftes Archiv der R7-Nachweise** (F7): Ja am 07.12.2026. Es liegt als Anhang
   eines Releases im Repo, gebaut außerhalb des Kerns (Bauplan A3 in Abschnitt 10). Gebaut
   07.12.: `quanten-s-archiv.yml` mit `scripts/quanten_s_archiv.py`, auf Wahl des Betreibers
   im selben PR wie der Bauplan (#758, gemergt als #759), weil dessen CI bei GitHub hing.
   **Erledigt am 08.12.2026:** Release `quanten-s-nachweis-a5acd868…`.
5. Später: die Ausnahme vom Feature-Stopp für den Stichtag von Weg C (P7), E10 und E11.

## 10. Umsetzung ohne Kapital (Plan vom 06.12.2026)

Deine Vorgabe: „Hab kein Kapital für hohe Investitionen. Wir müssen mit den Gegebenheiten
arbeiten die wir haben und kostenlosen Zugriff haben“.

**Grundsatz:** Wir kaufen nichts. Die Software baue ich, Hardware leihen wir über eine
Kooperation, Rechenzeit kommt aus freien Kontingenten.

**Was kostenlos da ist** (Bedingungen der Anbieter, Stand 06.12.2026, können sich ändern):

| Mittel | Umfang | Wofür |
|---|---|---|
| IBM Quantum, Open Plan | 10 Minuten je 28 Tage, je Konto | Weg A und B heute; jede Präparatorin hat ihr eigenes Konto |
| IQM Resonance, Starter | bis 30 Credits im Monat | zweiter Anbieter für Weg B |
| AQT IBEX Q1 über Open Quantum | 50 $ je 90 Tage | dritter Anbieter; Ionenfalle für Variante W |
| drand | öffentlicher Zufall | Los und Ziehen (läuft) |
| GitHub, öffentliches Repo | CI und Releases | Selbsttests, dauerhaftes Archiv der R7-Nachweise |
| IACR ePrint | Veröffentlichung | Preprint (F1) |
| Unis mit Einzelphotonen-Aufbau | Abschlussarbeit oder Praktikum | die erste Kasse (Weg C) |

**Reicht das freie Kontingent?** Bei geschätzt 10 s je Abschnitt (`DEZENTRAL.md`, Weg B)
schafft ein freies IBM-Konto etwa 60 Abschnitte je 28 Tage. 12 Präparatorinnen mit je vier
Abschnitten je Token: etwa 180 Token je 28 Tage, wenn alle 12 Konten ihr Kontingent ganz für
Abschnitte nutzen. Die 10 s misst der erste Lauf.

**Welche Laboraufbauten taugen:**
- ein BB84-Sender mit abgeschwächtem Laser (μ ≤ 0,05) und Si-SPADs (`s3_geraet.py`);
- im Prinzip auch eine Verschränkungsquelle: Wer das eine Photon misst, präpariert das
  andere. Das prüft A5 mit;
- **nicht:** Lehr-Kits mit hellem Laserlicht statt Einzelphotonen. Dort lässt sich jeder
  Puls anzapfen.

**Die Schritte:**

| Schritt | Was | Wer | Kosten | Voraussetzung |
|---|---|---|---|---|
| A1 | PR „Übergang“ prüfen lassen und mergen. Gemergt 07.12. (#749, `7b5fda66`) | ich | 0 € | dein Ja zum PR |
| A2 | Fehler N1 bis N3, H1 bis H6 aus der Prüfung von #748 (Kern, Fehlerkorrektur). Erledigt 07.12.: N1 bis N3, H1 bis H4 und H6 mit #750 (`f147e040`); H5 (Länge der Übergabe) mit dem Archiv, die Übergabe hält seitdem höchstens etwa 150 Zeilen | ich | 0 € | A1 |
| A3 | R7-Nachweise dauerhaft ablegen (Release-Anhänge, außerhalb des Kerns); Bauplan unten. Gebaut 07.12. (`quanten-s-archiv.yml`, `scripts/quanten_s_archiv.py`), gemergt (#759) und abgelegt 08.12.: Release `quanten-s-nachweis-a5acd868…` | ich | 0 € | F7: Ja am 07.12. |
| A4 | Software-Kasse: Weg C von Anfang bis Ende mit simuliertem Empfänger, dazu Teil 2 (Prüfung über Merkle-Pfade) und Ausgeber-Werkzeug als Spezifikation in `forschung/`. Gebaut 07.12.: `kasse.py` | ich | 0 € | – |
| A5 | Messprotokoll und Werkzeug „Leitung prüfen“: aus den Rohdaten eines Labors θ, freier Anteil, γ und k, und ob die Kette die Leitung annimmt. Gebaut 06.12.: `MESSPROTOKOLL.md`, `leitung_pruefen.py` | ich | 0 € | – |
| B1 | Präparatorinnen gewinnen, mindestens 12 | du | 0 € | – |
| B2 | IQM und AQT als weitere Anbieter in der App, damit kein Anbieter alle Abschnitte sieht | ich | 0 € | Fehler behoben oder dein Wort; Testkonto (F10) |
| B3 | Stufe 1 starten: Weg B, Archiv, Aussage nach Abschnitt 6 | du | 0 € | B1, A3 |
| C1 | Preprint einreichen | du | 0 € | – |
| C2 | Vorlage 5 an Unis mit Einzelphotonen-Aufbau, Vorlage 4 an Kent und Bristol (`ANSCHREIBEN.md`) | du | 0 € | C1 |
| C3 | Erster Versuch im Labor: ein Sender (1 von 1, offen gekennzeichnet), Messung nach A5 | Partner, ich | 0 € | C2, A4, A5 |
| C4 | Teil 2 im Knoten (die Validatoren liefern die Merkle-Pfade), Leitung ins Register, Stichtag Weg C, erster Token im Hauptnetz mit Nachweis | du, ich | 0 € | C3; deine Ausnahme vom Feature-Stopp |
| C5 | Gutachten durch die betreuende Gruppe | Partner | 0 € | C3 |

**Bauplan A3** (Ja des Betreibers am 07.12.2026: „Ja Erlaubnis erteil für a3“). **Abgelegt am
08.12.2026** als Release `quanten-s-nachweis-a5acd868…` (Lauf 47996852816). Damit ist die Frist
19.02.2027 gegenstandslos: Dann verfallen die Artefakte der Läufe 44908263239 und 44909811057 von
`quanten-s-nachweis.yml` mit dem bisher einzigen Nachweis aus dem Hauptnetz (Token
`a5acd868…ab0f`; Wurzel und Proben der Ausgabe voll ausgeschrieben in
`docs/archiv/SITZUNG_UEBERGABE_bis_2026-12-02.md`, beim Lauf 44904131085).
- Workflow `quanten-s-archiv.yml`, nur `workflow_dispatch`, eine `concurrency:`-Gruppe für alle
  Läufe (`cancel-in-progress: false`). Eingaben: Lauf, K, Wurzel, Proben und `ablegen` (Vorgabe
  false). Wurzel und Proben sind Pflicht, denn A3 verlangt `wurzel_gegen == "kette"`. Streng
  geprüft: Lauf 1 bis 20 Ziffern ohne führende Null (`^[1-9][0-9]{0,19}$`); K und Wurzel genau
  64 Hex-Zeichen, klein; Proben genau zwei mal 64 Hex-Zeichen, klein, mit Komma getrennt
  (`^[0-9a-f]{64},[0-9a-f]{64}$`, wie in `quanten-s-nachweis.yml`). Nur über `env:` in die
  Shell, nie `${{ inputs.* }}` direkt in `run:`. Actions per SHA gepinnt,
  `persist-credentials: false` beim Checkout.
- Job 1 (`actions: read`, `contents: read`): Lauf per REST prüfen (Workflow
  `quanten-s-nachweis.yml` auf `main`, grün). Artefakt `nachweis-K` genau dieses Laufs laden
  (nicht verfallen, höchstens 16 MiB). Aus dem ZIP nur die Namen `nachweis-K-c1.json` und
  `bericht-K.json` annehmen, ohne Pfade, nur als Bytes lesen, nichts auf die Platte entpacken.
  Gebraucht wird nur der Nachweis, höchstens 8 MiB wie die Grenze im Kern; den alten Bericht
  liest der Lauf nicht. Der Nachweis muss von C1 und für dieses K sein. Dann `aequitasd` aus
  diesem Stand bauen und nachrechnen: Ein kleiner Dienst des Skripts gibt den Nachweis auf
  127.0.0.1 aus, nur unter `/api/quanten-w/validator/nachweis` mit genau `k=K` und höchstens
  15 Minuten lang. Dann `aequitasd quanten-s-nachweis --k K --validatoren
  <C1>=http://127.0.0.1:<Port> --wurzel … --proben …`. Verlangt `.k == K`, Wurzel und Proben
  gleich den Eingaben, `wurzel_gegen == "kette"` (im Kern getestet:
  `TestQuantenSNachweis_AbwartenUndBefehl`), genau einen Validator und eine stimmige Zählung.
  Ergebnis sind zwei Dateien: der rohe Nachweis unverändert und der neue Bericht aus Job 1.
  Sie gehen als Artefakt `archiv-K` an Job 2, ihre SHA-256 als Ausgabe des Jobs.
- Job 2 (`needs:` Job 1, nur mit `ablegen` und nur auf `main`; `contents: write`,
  `actions: read`): lädt `archiv-K` und prüft beide SHA-256 aus Job 1. Den Token bekommt nur
  die API, nie das Ziel einer Weiterleitung. Abgelegt werden genau diese zwei Dateien. Jeder
  Token bekommt ein eigenes Release mit Tag `quanten-s-nachweis-K`. Das Tag entsteht beim
  Veröffentlichen auf dem Commit des Archiv-Laufs (`github.sha`), aus dem auch `aequitasd`
  gebaut ist: Job 2 setzt beim Anlegen `target_commitish` ausdrücklich auf `github.sha` und
  prüft es in jeder Antwort der API zu seinem Entwurf und nach dem Veröffentlichen. Der Text
  des Releases nennt dazu den Commit des Nachweis-Laufs (`head_sha`).
  Job 2 legt das Release selbst an: zuerst als Entwurf, dann beide Dateien hochladen (nie
  überschreiben), erst danach veröffentlichen, mit `make_latest` false beim Anlegen und beim
  Veröffentlichen. Danach prüft er, dass `releases/latest` kein Nachweis-Release ist. Ein
  gemeinsames Release für alle Token nähme keine Dateien mehr an, wenn unveränderliche
  Releases eingeschaltet sind. Die Einstellung kann eine Sitzung nicht lesen (REST antwortet
  403), wohl aber das Feld `immutable` eines Releases. Das Release vom 08.12.2026 hat
  `immutable: false`: Text und Dateien ließen sich mit Schreibrecht ändern. Der Schutz ist das
  Nachrechnen mit `pruefen` gegen Wurzel und Proben auf der Kette.
  - Gibt es das Release schon (auch von einem früheren Lauf auf einem älteren Commit), wird
    nie überschrieben oder gelöscht: Sind beide Dateien gleich (SHA-256), überspringt der Lauf
    das Ablegen, sonst bricht er ab. Er holt aber die Prüfungen nach dem Veröffentlichen nach
    (unten): Das Tag zeigt auf `target_commitish` des Releases (ein 40-stelliger SHA, sonst
    Abbruch für einen Menschen), `releases/latest` ist kein Nachweis-Release, und der
    öffentliche Abruf ist gleich. So verdeckt eine Wiederholung keinen früheren Abbruch.
  - Ein schon vorhandenes Tag nutzt GitHub beim Veröffentlichen, und `target_commitish` gilt
    dann nicht. Die Reihenfolge der Abfragen ist darum fest: zuerst das Release per Tag
    (`releases/tags/quanten-s-nachweis-K`: 200 führt zum Dateivergleich und zu den Prüfungen
    nach dem Veröffentlichen, beides oben; die Abfrage nach einem Tag ohne Release und die
    Suche nach einem Entwurf entfallen dann; 404 geht weiter), dann
    `git/ref/tags/quanten-s-nachweis-K` (nur 404 geht weiter; gibt es das Tag ohne veröffentlichtes Release, bricht er mit Meldung
    ab), dann die Suche nach einem Entwurf. Direkt vor dem Veröffentlichen fragt Job 2
    `git/ref/tags/…` noch einmal ab; wieder geht nur 404 weiter. Nach dem Veröffentlichen muss
    das Tag auf `github.sha` zeigen (`object.type` gleich `commit`, `object.sha` gleich
    `github.sha`); ein Tag, das in der kurzen Zeit dazwischen entsteht, fällt so auf.
  - Ein Entwurf hat noch kein Tag; nur die Liste der Releases zeigt ihn (höchstens 10 Seiten
    zu 100, sonst Abbruch). Liegt von einem abgebrochenen Lauf genau ein Entwurf mit diesem
    Tag da, macht der Lauf dort weiter: vorhandene Dateien über die API laden und vergleichen,
    gleiche überspringen, fehlende hochladen, dann veröffentlichen. Weicht eine ab, ist sie
    nicht fertig hochgeladen oder zeigt der Entwurf auf einen anderen Commit
    (`target_commitish` ungleich `github.sha`, etwa weil `main` inzwischen weiter ist), bricht
    er mit klarer Meldung ab; dann löscht ein Mensch den Entwurf. Mehr als ein Entwurf mit
    diesem Tag: Abbruch.
  - Bei jeder Abfrage sind nur die hier genannten Antworten geregelt; jede andere (etwa 403
    oder 5xx) bricht mit Meldung ab. Für `releases/latest` heißt das: 200 wird geprüft, 404
    heißt, es gibt kein latest. Die Abfrage des Tags nach dem Veröffentlichen stellt Job 2 bei
    404 höchstens fünfmal, im Abstand von 3 s, falls die API das neue Tag noch nicht kennt;
    bleibt es bei 404, bricht er mit Meldung ab.
  - Zum Schluss lädt er beide Dateien über die öffentliche Adresse neu und vergleicht sie.
  - Ein Release je Token reicht für die Nachweise von Stufe 0 und den Anfang von Stufe 1. Für
    viele Token braucht das Archiv eine gebündelte Form; das gehört zu Schritt B3 (Tabelle
    oben).
- Prüflogik als Skript `scripts/quanten_s_archiv.py` mit `--selbsttest` (Missbrauchstests; bei
  den Proben auch eine einzelne Probe, drei Proben, Großbuchstaben, Leerzeichen und
  Zeilenumbruch; beim Fortsetzen auch ein Entwurf auf einem anderen Commit; nach dem
  Veröffentlichen ein Tag auf einem anderen Commit), Schritt in `ci.yml`. Dazu ein Test ohne
  Netz, der den Ablauf von Job 2 aus dem Workflow gegen eine nachgestellte API laufen lässt:
  Gutfall, Fortsetzen, jede Abbruchstelle, auch Antworten wie 403 und 5xx und fünfmal 404 bei
  der Abfrage des Tags nach dem Veröffentlichen. Nach dem Merge zuerst ein Lauf ohne Ablegen,
  dann ablegen.

A und C1, C2 laufen sofort und nebeneinander. Danach hängt Stufe 1 nur an Menschen (B1),
Stufe 2 an einem Partner (C2) und an deinem Wort (C4), das auch Teil 2 im Knoten deckt.

**Was ohne Geld nicht geht:** eine eigene Kasse (allein die Detektoren kosten etwa 5.400
bis 10.800 €, Klasse -10), Quantenspeicher (Stufe 3) und die externe Prüfung des Kerns
(D1). Die eigene Kasse ersetzt das geliehene Labor. Für Teil 2 im Knoten und den Stichtag
reicht deine Ausnahme vom Feature-Stopp mit ausdrücklichen Worten (AGENTS.md).

## 11. Quellen

- A. Kent, D. Lowndes, D. Pitalúa-García, J. Rarity, „Practical quantum tokens without
  quantum memories and experimental tests“, npj Quantum Information 8, 28 (2022)
- G. Vest u. a., „Quantum Key Distribution with a Hand-held Sender Unit“, Phys. Rev.
  Applied 18, 024067 (2022): https://arxiv.org/abs/2207.12424
- D. Lowndes u. a., „A low cost, short range quantum key distribution system“, EPJ Quantum
  Technology 8 (2021): https://doi.org/10.1140/epjqt/s40507-021-00101-2
- P. N. Mendes, P. André, E. Zambrini Cruzeiro, „Simple portable quantum key distribution
  for science outreach“: https://arxiv.org/abs/2403.02309
- Excelitas SPCM-AQRH bei DigiKey (Preise und Lieferzeit Stand 06.12.2026)
- TLSNotary, Fragen und Antworten: https://docs.tlsnotary.org/faq.html; Stand des
  Projekts: https://pse.dev/mastermap/tlsnotary
- Kostenlose Kontingente: IBM Open Plan (https://www.ibm.com/quantum/blog/open-plan-updates),
  IQM Resonance (https://iqm.tech/iqm-resonance/), AQT über Open Quantum (`ANALYSE.md`, Quellen)
- Lehr-Kit mit hellem Laserlicht, anfällig fürs Anzapfen: University of Waterloo, IQC
  (https://uwaterloo.ca/institute-for-quantum-computing/sites/default/files/uploads/documents/qkd_manual_assemblyinstructions_v5.pdf)
- Im Repo: `DEZENTRAL.md` (R7, Weg B), `WEG_C.md`, `ANALYSE.md` 5b und 5c, `HEUTE.md` 3.3b,
  `s3_geraet.py`, `rauschen.py`, `kohaerent.py`
