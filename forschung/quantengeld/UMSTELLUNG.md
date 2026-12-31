# Umstellung: Aequitas ist nur noch Quantengeld

Plan vom 11.12.2026. Auftrag und Wahl des Betreibers stehen wörtlich in
`docs/OFFEN.md`, Abschnitt 4 F (F12, F13; bis 12.12. in der Betreiberliste). Stand der
Schritte QA und QK und alles Offene: `docs/OFFEN.md`, Abschnitt 5. Daraus:

> „Aequitas ist nur noch Quantengeld“; „Für alles wo es heute noch keine Lösung gibt Umwege
> bauen“; „Die Lücken müssen alle geschlossen werden. Das muss alles Alltagstauglich sein“;
> „Senden muss auch möglich sein“; „Wieso nur 16 zeitgleich ? Es sollen ja 1000 für die
> Registrierung vergeben werden. Das muss optimiert werden und analysiert werden“ (11.12. abends)

Die Ausnahme vom Feature-Stopp im Kern gilt für den ganzen Umbau, auch für den Tresor für alle,
ohne „ein Kern-PR pro Tag“ und ohne Abkühlzeit (F12). Jeder Kern-PR des Umbaus zitiert das und
bleibt ein PR je Thema mit etwa 400 Zeilen, grüner, fertiger CI und getrennter Prüfung.

## 1. Zielbild

- **Eine Wallet, ein Kontostand, zwei Fächer.**
  - **Konto (Tresor):** die quantensichere Adresse (ML-DSA-65, `pq_ueberweisung.go`, auf der
    Kette seit dem 14.11.2026 aktiv). Von hier kommt die Deckung neuer Token. Hierher geht der
    Wert zurück, wenn eine Zahlung nicht klappt.
  - **Token:** die Quanten-Token, die man gerade hält.
- **Senden geht immer.** Die klassische Überweisung (secp256k1) fällt weg. Gesendet wird aus dem
  Konto, quantensicher unterschrieben. Ob Senden zuerst einen Token nimmt und was ohne frischen
  Token gilt, entscheidet der Betreiber (F13).
- **Bezahlen mit Token in Sekunden**, aus einem Vorrat, der sich im Hintergrund auffüllt.
- **Startguthaben als Token:** Jeder neue Mensch bekommt seine 1000 AEQ (`registrationGrant`) als
  Token.
- **Website:** Startseite, Explorer mit dem Lebenslauf jedes Tokens, dApp ohne klassische
  Überweisung.

**Was gesagt werden darf**, steht in `UEBERGANG.md`, Abschnitt 6, und gilt weiter. Heute werden
die Token auf echter Quanten-Hardware vorbereitet und gemessen. Vor doppeltem Ausgeben schützt
aber die Kette, nicht die Physik. App und Website sagen deshalb nicht „unkopierbar“, „durch
Physik geschützt“ oder „Quanten-Bargeld“, solange die Stufe das nicht trägt (Weg C, `WEG_C.md`).

## 2. Lücken und Umwege

| Lücke heute | Umweg |
|---|---|
| Schlüssel der Inhaberin zufällig, nur auf dem Gerät (`WHEN_UNLOCKED_THIS_DEVICE_ONLY`); Handy weg, Token weg | Schlüssel und Basen aus der Seed-Phrase ableiten; die verschlüsselten Abschnitte halten die Validatoren bis zum Ende des Tokens; nach dem Wiederherstellen findet die App ihre Token selbst |
| Token ohne Laufzeit; ein verlorener Token blockiert seinen Platz für immer | Laufzeit: nach Ablauf geht der Wert an die Ausgeber-Wallet zurück, der Platz wird frei |
| Eine App hält höchstens einen Token (`lib/quantenSInhaberin.ts`) | viele Token je App, ein Vorrat |
| Ausgabe dauert Minuten bis Stunden; Bezahlen wartet darauf | Bezahlen aus dem Vorrat; der Vorrat füllt sich im Hintergrund bis zu einer Grenze, die die Person einmal festlegt |
| Annahmestellen stehen bei der Ausgabe fest; für unbekannte Empfänger gibt es keinen Vorrat | Die Vorlage nennt den Empfänger und den Betrag, die Inhaberin unterschreibt sie; die Kette zahlt dorthin und den Rest als Wechselgeld ans eigene Konto. Wer die Vorlage kopiert, kann nur an denselben Empfänger zahlen |
| Höchstens 16 lebende Token im ganzen Netz | Abschnitt 3 |
| Rechenzeit: 10 Minuten je IBM-Konto in 28 Tagen | Sammelläufe, mehr Konten und Anbieter (Abschnitt 3) |
| WalletConnect-Wallets können keinen ML-DSA-Schlüssel halten | Umzug in die Wallet der App, in einem Schritt |
| Der Tresor braucht einmal die Seed-Phrase; ohne sie (verloren, Import per Schlüssel) gibt es keinen | beim Anlegen und beim Import gleich einrichten; ohne alte Phrase eine eigene Tresor-Phrase, einmal gezeigt (QA1d) |
| Bis das Menschsein umzieht, hält der Tresor höchstens 250 AEQ | Die Wallet zeigt den Umzug; bis dahin gehen Zahlungen an die alte Adresse |
| Grundeinkommen, Prüfer, Wächter usw. laufen über die klassische Adresse | Tresor für alle (PQ Stufe 1, F5): diese Wege gehen vom Tresor aus |

## 3. Kapazität: warum 16, und wie es mehr werden

### 3.1 Die Grenzen heute (Code auf `main`, `3e330a3`; die Quanten-Dateien seit `68ca8fe` unverändert)

| Grenze | Wert | Ort |
|---|---|---|
| lebende S-Token im ganzen Netz | 16 | `quantenWTokenHoechstens`, `quanten_w_s_kette.go` |
| je Token: Bindung, Anmeldung | bis ~4 KB, bis ~100 KB | Kommentar dort |
| Stellen je Token | bis 16.384 | `quantenWNMax`, `quanten_w.go` |
| offene Bestellungen | 32, eine je Ausgeber, 2 Tage gültig | `quantenSBestellHoechstens`, `quanten_s_bestellung.go` |
| Messen beim Validator | Standard 8 Abschnitte am Tag (höchstens 64) | `QS_JE_TAG`, `deploy/validator/quanten-einrichten.sh` |
| Token je App | 1 | `neuMit` (aus `neu` und `neuWegB`) in `lib/quantenSInhaberin.ts` (App) |
| Rechenzeit | 10 Minuten je IBM-Konto in 28 Tagen, gemessen 25.12.2026: ein Auftrag mindestens 3 s, 90 Token im Sammellauf 5 s | `UEBERGANG.md`, OFFEN Nr. 112 |

### 3.2 Warum gerade 16

Das Register (Noten, Token, Tote, Bestellungen, Präparatoren, Lose, Pfänder) ist **ein**
Zustand. Bei jeder Änderung kodiert der Knoten es **ganz** neu als JSON und hasht es
(`quantenWSetzenLocked` kodiert, `neuerQuantenWStand` hasht; der Hash ist der Teil `|quantenw:`
der StateRoot). Beim Start, aus einem Snapshot und beim Resync prüft `quantenWRegisterLesen` es
ganz. Seit dem 16.11. stehen die Einträge zwar je Zeile in der Datenbank
(`quanten_w_tabelle.go`). Das spart aber nur das Schreiben, nicht das Kodieren und Hashen.

Die Kosten jeder Token-Transaktion wachsen also mit der Größe des ganzen Registers. 16 Token zu
je bis ~104 KB sind bis ~1,7 MB je Transaktion, dazu die Noten. 1000 Token wären bis ~100 MB je
Transaktion. Das kann kein Block tragen. Die 16 sind eine Schutzgrenze dieses Aufbaus, keine
Grenze der Physik.

### 3.3 Was es für 1000 und mehr braucht

1. **Wurzel je Eintrag** (Kern, mit Stichtag): Jeder Eintrag wird für sich kodiert und gehasht.
   Der Teil der StateRoot wird ein Hash über die sortierte Liste der Paare (K, Hash des
   Eintrags) oder ein Merkle-Baum darüber. Eine Transaktion kodiert nur den geänderten Eintrag
   neu. Bei 10.000 Token sind das je Transaktion ~640 KB Hash-Eingabe (Liste, 64 Byte je Paar:
   K und Hash je 32 Byte), mit Merkle-Baum nur log₂(10.000) ≈ 14 Hashes. Bis zum Stichtag gilt
   die alte Wurzel, ab ihm die neue, auf allen Knoten bei derselben Transaktion.
   **Gebaut, schlafend** (`quanten_w_wurzel.go`): 256 Fächer nach dem ersten Byte von K, je Fach
   ein Hash über die Hashes seiner Einträge, darüber die Wurzel. Bei 10.000 Token hasht eine
   Transaktion rund 40 Einträge zu 32 Byte und die 256 Fächer, zusammen ~10 KB. Ein Baum mit
   mehr Ebenen spart dagegen nichts Messbares. Die Umstellung macht die erste Transaktion ab dem
   Stichtag; das Register merkt sie sich.
2. **Kleine Einträge** (Kern): Auf der Kette bleibt nur, was später gebraucht wird: K, Inhaberin,
   Stellen, Wert, Stand, Merkle-Wurzeln der Abschnitte. Die offengelegten Stellen einer Anmeldung
   prüft der Knoten, wenn sie kommen. Danach behält er nur das Ergebnis. Ziel: höchstens ~1 KB
   je lebendem Token.
3. **Weniger Stellen je Token:** n aus der Sicherheitsrechnung (`DEZENTRAL.md`, Tabelle der
   Fälschungswahrscheinlichkeit), nicht 16.384. **Nachgerechnet 23.12.2026: n ≤ 1024 geht nicht.**
   Die Tabelle der Kette (`quantenWKTabelle`, Fälscher ≤ 2⁻⁴⁰) verlangt bei 2 % Toleranz je
   Stelle mindestens k = 552 Stellen, bei der größten Absprache-Grenze 1.760. Ein Token hat zwei
   Stellen, also n ≥ 2k: 1.104 bis 3.520. **Gebaut, schlafend** (`quanten_s_kompakt.go`): ab dem Stichtag aus 1. höchstens
   4.096 Stellen je neuem Token, außer über eine Leitung (Weg C). Bei mehr als 2 % Toleranz reicht
   das nicht für jede Zahl von Validatoren (3 % und vier von sieben: 4.288). Der Dienst weist mehr
   Stellen ab, bevor er misst, vormerkt oder bestätigt (QK1c); die App nimmt 2 %.
4. **Neue, feste Grenzen:** etwa 100.000 lebende Token, eine Grenze je Mensch (E11), Bestellungen
   je Tag. Jede mit Missbrauchstest.
   **Gebaut, schlafend** (`quanten_w_grenzen.go`, `quanten_w_mensch.go`), ab dem Stichtag aus 1.:
   - **2.048 Plätze** für Token bis 4.096 Stellen. Ein Platz ist belegt, solange der Token lebt, und
     danach, solange ein Nachweis zu ihm möglich ist (gut 8 Tage; bei Token für Zahlungen gibt es
     keinen, siehe 3.4). Offene Bestellungen halten ihren
     Platz frei. Dazu 32 Plätze für Token über eine Leitung; W-Noten bleiben bei 16.
   - **Je Mensch 32 Einträge,** lebend oder in den letzten gut 8 Tagen beendet (Token für Zahlungen:
     gut zwei Stunden, 3.4), davon höchstens
     4 W-Noten und Token über eine Leitung. Gemerkt wird der Mensch hinter dem Ausgeber (sein
     Nullifier; er bleibt beim Umzug auf eine neue Wallet gleich), auch wenn er über die
     Signieradresse seines Validators ausgibt. Eine offene Bestellung zählt nicht mit, hält aber
     bis zu zwei Tage einen Platz, je Wallet eine. Nach zwei Umzügen (mehr gehen im Jahr nicht)
     hält ein Mensch so höchstens 35 Plätze. Um alle zu belegen, braucht es mindestens 59 Menschen
     mit gebundener Deckung.
   - **4.096 beendete Einträge** im Fenster, **512 offene Bestellungen.** Ist das Fenster voll,
     nimmt auch eine Bestellung oder Vormerkung kein Pfand mehr. Wer schon bestellt oder
     vorgemerkt hat, bekommt seinen Token trotzdem.
   - **Der Dienst jedes Validators** (`quanten_w_dienst_grenzen.go`, QK1c, ab demselben Stichtag)
     fasst alle Token, die die Kette fasst: 2.608 Einträge, davon 512 noch nicht ausgegebene. Je Mensch
     32 über alle seine Adressen, davon höchstens 4 noch nicht ausgegebene und 4 große. Im Speicher bleibt je
     Eintrag etwa 1 KB, auf der Platte braucht ein voller Tresor 0,7 bis 3 GB. Nachweise zu
     beendeten Token hält er im Speicher: mindestens 64, mehr bis zusammen 524.288 Werte (bei 1.104
     Stellen und drei Validatoren gut 1.400). Enden mehr kurz nacheinander, fallen die ältesten
     heraus.

   Warum 2.048 und nicht 100.000: Das Register reist als ein Wert im Snapshot, und ein Knoten
   nimmt höchstens 50 MB an. Ein volles Register braucht im schlimmsten Fall 37 MB
   (`TestQuantenWGrenzen_SnapshotPasst`). Nicht darin sind große Token und Nachweise von vor dem
   Stichtag; ihre Zahl wird vor dem Setzen des Stichtags geprüft (QK1d). Die Rechenzeit begrenzt
   nicht mehr: Eine Ausgabe kostete bei 2.000 belegten Plätzen 0,42 ms, im leeren Register 0,39 ms
   (Token mit 64 Stellen, ohne Datenbank gemessen). Für 1000 Registrierungen mit je einem Token
   (unten) reicht das. Mehr als 2.048 Token zugleich brauchen einen Snapshot in Teilen; das ist ein
   eigener Schritt.
5. **Laufzeit** (Abschnitt 2, QK2, `quanten_w_laufzeit.go`): Verlorene Token geben ihren Platz frei.
   - **90 Tage** ab der Ausgabe, für Noten und Token, ab demselben Stichtag wie Punkt 1. Älteres
     kennt den Menschen hinter dem Ausgeber nicht und läuft nicht ab. Über den Stichtag hinweg
     zurückdatieren lässt sich eine Ausgabe nur in den ersten Minuten danach
     (`quanten_s_pfaender_grenze.go`, GRENZE).
   - Danach beginnt nichts Neues mehr: keine Bindung, Wahl, Anmeldung oder Anfrage. Eine
     Einlösung, die vorher begonnen hat, läuft zu Ende. Grenze: Wer Blöcke erzeugt, kann eine
     Anmeldung kurz vor dem Ende zurückdatieren und so um den Wert bringen (OFFEN Nr. 64, E10).
   - Dann löst jeder das Ablaufen aus, der Dienst jedes Validators von selbst (ein Schritt je
     Takt, höchstens das halbe Sendefenster; zuerst, was er noch nie versucht hat). Der Wert geht an die Wallet, die der Mensch hinter
     dem Ausgeber dann hat, auch nach einem Umzug. Hat er keine, wartet der Eintrag.
   - Wer einen Token annimmt, muss ihn vorher einlösen; die Ansicht nennt das Ende (`laeuft_ab`).
     Die App löst beim Empfang sofort ein und soll Token kurz vor dem Ende nicht mehr annehmen.
   - Die Zahl steht in `quantenWLaufzeit` und lässt sich bis zum Stichtag ändern.
6. **Sammelläufe:** Ein IBM-Lauf mit vielen Parametersätzen (je Abschnitt einer, je ein Schuss)
   misst viele Token zugleich. Rechnung: 133 Qubits × 10.000 Parametersätze sind 1,33 Mio.
   Stellen, bei n = 1.104 also etwa 1.200 Token je Lauf. **Gemessen 25.12.2026** auf
   `ibm_kingston` (`sammellauf.py`, OFFEN Nr. 112): 100 Qubits × 1.000 Sätze, 5 Schüsse je Satz,
   sind 90 Token in 5 s Rechenzeit, Fehlerrate mit Mehrheit 0,18 %; ein kleiner Auftrag kostet
   mindestens 3 s. Der Lauf mit 10.000 Sätzen ist nicht gemessen.
7. **Mehr Konten und Anbieter:** Präparatorinnen mit eigenem Konto (Weg B, F2), IQM (F10), AQT.

**Was 1000 Registrierungen brauchen:** je Registrierung ein Token mit 1000 AEQ. Mit 1. bis 4.
passt das in die Kette. Gemessen sind 90 Token je Lauf in 5 s, also zwölf Läufe und rund eine Minute
Rechenzeit für 1000 Registrierungen; nach der Rechnung in 6. reicht auch ein einziger, größerer Lauf.

### 3.4 Zahlung an irgendwen, mit Wechselgeld (QK3)

Entwurf vom 31.12.2026. Regeln, Begründung, Selbsttest mit Angriffen und die Rechnung stehen in
`s_zahlung.py`. Im Knoten stehen davon die Ausgabe (QK3b, `quanten_s_zahlung.go`), die Zahlung
selbst (QK3c, `quanten_s_zahlung_buchen.go`) und der Dienst der Validatoren (QK3d: messen und bestätigen
in `quanten_s_abschnitt_dienst.go`, zahlen in `quanten_s_zahlung_dienst.go`), alles schlafend. Es fehlt die
App.

**Neue Art Token** neben der bisherigen: ohne Annahmestellen und ohne geheime Stichproben. Darum
passt sie in einen Vorrat, und mit ihr lässt sich jeder bezahlen. Inhaberin ist immer, wer ausgibt.

1. **Vorlage.** Die Inhaberin unterschreibt K, Empfänger, Betrag, Adresse des Wechselgelds, Beginn
   (die Kette nimmt sie von fünf Minuten davor bis eine Stunde danach an) und eine **Bindung**: den
   gesalzenen Hash über all das und über ihre Basen y und Ergebnisse x. y und x selbst nennt sie nicht.
   Einreichen darf die Vorlage jeder: Eine Kopie zahlt nur dasselbe an denselben Empfänger. Je Token
   gibt es genau eine Vorlage, für immer.
2. **Offenlegung.** Ist die Vorlage endgültig, geben die Validatoren ihre Anteile heraus und die
   Inhaberin y, x und das Salz. Alles geht in einer Transaktion ein, und die Kette rechnet daraus die
   Bindung und die Wurzel der Ausgabe neu.
3. **Urteil.** Bestanden: Betrag an den Empfänger, Rest als Wechselgeld.
4. **Frist.** Kommt die Offenlegung später als 30 Minuten nach der Vorlage und besteht sie, geht der
   ganze Wert an die Inhaberin zurück. Dass nichts mehr kommt, ist erst sicher, wenn der Token auf der
   Kette beendet ist, nicht schon, wenn die Frist auf der Uhr vorbei ist (siehe „Buchzeit“ unten).
5. **Nicht bestanden oder nie offengelegt:** Es geschieht nichts. Der Token ist verbraucht, und sein Wert
   geht am Ende der Laufzeit an die Wallet, die der Mensch dann hat (Ablaufen, QK2, unverändert).

**Der Schlüssel allein öffnet keinen Token.** Wer ihn stiehlt oder die Unterschrift mit einem
Quantenrechner fälscht, kennt y und x nicht und fällt durch. Auch während einer ehrlichen Zahlung hilft
er nicht: y und x werden erst bekannt, wenn die eine Vorlage des Tokens endgültig feststeht, und eine
kopierte Bindung öffnet nur die Zahlung, für die sie gemacht ist. Ein absichtlicher Fehlschlag hilft
auch nicht: Er zahlt nichts zurück. Sonst käme der Wert in die Wallet, und die öffnet derselbe Schlüssel.

**Die Messung schützt den Token, nicht die Wallet.** Wer den Schlüssel hat, hat auch, was in der Wallet
liegt oder dort ankommt: Guthaben, Wechselgeld, eine verspätete Rückgabe und am Ende der Laufzeit den
Wert eines liegen gebliebenen Tokens. Dagegen hilft der **Umzug** auf eine neue Wallet: mit
Wiederherstellungscode sofort, nur mit dem Gesicht nach 14 Tagen, nach einem Widerruf nach 30. Danach
gehen alle Rückgaben an die neue Wallet. Endet die Laufzeit, bevor der Umzug fertig ist, bekommt der
Dieb den Wert (OFFEN Nr. 248). Wer keinen Nullifier hat, kann nicht umziehen; heute gibt es niemanden
ohne. Legt der Dieb etwas vor, sieht die App es auf der Kette. Wartet er nur ab, fällt er nicht auf; darum
lässt die App keinen Token bis zum Ende liegen.

**Der Preis:** Fällt eine Zahlung durch, liegt der Wert bis zum Ende der Laufzeit fest, höchstens 90
Tage. Der Token belegt so lange und gut zwei Stunden danach einen der 32 Einträge des Menschen; genug
davon sperren neue Ausgaben. Das kann ein Dieb mit dem Schlüssel auslösen, ein Validator mit falschen
Ergebnissen, oder es schweigen so viele, dass die Schwelle fehlt. Von selbst geschieht es etwa einmal in
70.000 Zahlungen (siehe unten).

**Abweichungen vom Plan:**

- **Alle Stellen statt einer Stichprobe.** Der Plan sah eine Stichprobe aus einem Zufall vor, der erst
  nach der Vorlage feststeht. Sie sollte verhindern, dass jemand die geprüften Stellen vorher kennt.
  Werden alle geprüft, gibt es nichts vorher zu kennen. Das spart den Zufall und das Warten darauf. Der
  Preis: Jeder Token hat nur einen Versuch.
- **Kein Pfand der Inhaberin.** Es entschädigt eine zweite Annahmestelle, die in gutem Glauben
  angenommen hat. Hier gibt es keine, und bezahlt ist erst, wer die Buchung endgültig auf der Kette
  sieht. Das beantwortet die Pfandfrage von QK5.

**Zahlen** (2 % Toleranz, `s_zahlung.py --tabelle`):

| | bisher | QK3 |
|---|---|---|
| Stellen je Token | 1.104 bis 3.520 | 552 bis 1.760 |
| Transaktionen für die Offenlegung | 9 bis 28 | 1 (19 bis 59 KiB) |

Die Weiterleitung an den Leiter nimmt 64 KiB. Dafür sind 1.760 Stellen die Grenze: der größte Eintrag
der Tabelle bei 2 % Toleranz. Bei 3 % reicht die Tabelle bis 2.880 Stellen, bei 4 % bis 5.200. Mit
einem einzigen Validator passen auch sie (672 und 840), mit fünf und der Schwelle drei nicht mehr (2.144
und 3.472). Dort geht es nur bei 2 % (ab 1.408 Stellen).

**Wie oft eine ehrliche Zahlung durchfällt**, hängt am Fehler der Messung. Bei 552 Stellen und 0,18 %
Fehlern (gemessen als Mehrheit aus fünf Schüssen, Nr. 112 in `docs/OFFEN.md`) ist es etwa eine von
70.000. Mit einem einzigen Schuss (1,2 bis 1,8 %) wären es 12 bis 38 %. Die Mehrheit aus fünf Schüssen
ist darum Bedingung.

Es bleibt bei den Prüfgrößen der Kette (`quantenWKTabelle`). Sie sind für einen anderen Angriff
gerechnet: Jemand kopiert einen Token und will damit zwei Stellen beliefern; das gelingt höchstens mit
2⁻⁴⁰. Hier bucht die Kette jeden Token nur einmal, eine Kopie bringt also nichts. Es bleibt, wer gar
nicht gemessen hat: Er besteht höchstens mit 2⁻²⁰⁶. Dafür reichten rechnerisch viel weniger Stellen (104
bis 264 für 2⁻⁴⁰); das wird nicht genutzt, solange niemand die Rechnung von außen geprüft hat. Mit einer
Transaktion je Token schafft ein Validator an der heutigen Grenze (20 je Minute) 20 Token je Minute
statt etwa zwei (OFFEN Nr. 233).

**Was das nicht leistet:** Vor doppeltem Ausgeben schützt die Kette, nicht die Physik. Bezahlen geht nur
mit Netz. Wer genug Validatoren für die Schwelle hat, kennt die Werte und braucht keine Messung. Die
bisherige Art Token bleibt daneben bestehen.

**Festlegungen für den Bau:**

- **Art des Tokens:** Der Ausgeber und jeder Validator unterschreiben sie mit (`|probe:3`). Eine
  Bestätigung für einen bisherigen Token gilt nicht für diesen, und umgekehrt. Die Bestätigung nennt
  auch den Ausgeber: Sonst gäbe jemand, der die Ausgabe vor dem Block sieht, dasselbe K zuerst selbst
  aus, und die Messung wäre verloren (H1 der Prüfung von #907; bei den bisherigen Token Nr. 249).
- **Zählung vor der Ausgabe:** Jeder Validator nennt dem Ausgeber, an wie vielen Stellen seines Abschnitts
  die Basis passt und wie viele Ergebnisse davon falsch sind, und unterschreibt es. Die App zählt vor der
  Ausgabe zusammen. Bestünde die Messung nicht, gibt sie den Token nicht aus: Bis dahin ist kein
  Guthaben gebunden, danach läge der Wert bis zum Ende der Laufzeit fest. Der Auftrag belegt aber bei
  jedem Validator einen von vier offenen Plätzen dieses Menschen, bis die Kette dieselbe Ausgabe nicht
  mehr annähme (gut zwei Stunden). Mehr als diese zwei Zahlen erfährt die App über die Werte nicht. Gegen
  einen Validator, der lügt, hilft das nicht.
- **Inhaberin:** Die Kette nimmt die Ausgabe nur an, wenn die Inhaberin die Wallet des Ausgebers ist.
  Sonst genügte ein Validator mit falschen Ergebnissen, und das Geld einer Beschenkten wäre wieder beim
  Ausgeber.
- **Unterschrift der Vorlage:** dieselbe wie bei jeder Transaktion der Wallet (`quantenWUnterschrift`:
  EIP-191, bei einer PQ-Adresse ML-DSA). Den Token schützt nicht sie, sondern die Messung.
- **Wer offenlegt:** Die App schickt y, x und das Salz an die Dienste der Validatoren, sobald die Vorlage
  endgültig ist. Ab da sind sie kein Geheimnis mehr, denn die Bindung legt alles fest. Ein Dienst, der
  genug Anteile hat, reicht alles in einer Transaktion ein; einer genügt.
- **Die App braucht dafür noch einen Moment nach der Vorlage.** Sie merkt sich y, x und das Salz im
  Gerät, bis die Kette gebucht hat, macht im Hintergrund und beim nächsten Öffnen weiter und sagt, solange
  noch nicht offengelegt ist, dass man sie offen lassen soll. Kommt sie erst nach der Frist wieder, legt
  sie trotzdem offen: Dann ist die Zahlung hinfällig, und der Wert kommt sofort zurück.
- **Rückgabe:** an die Wallet, die der Mensch hinter dem Ausgeber gerade hat. Hat er keine, weist die
  Kette die Buchung ab, und der Token wartet, wie beim Ablaufen (QK2).
- **Ablaufen:** wie bei QK2, nie vor dem Ende der Laufzeit. Eine Zahlung, die kurz vorher begonnen hat,
  behält ihre 30 Minuten. Eine abgewiesene Transaktion ändert nichts.
- **Fremde Vorlage:** Steht zu einem eigenen Token eine Vorlage auf der Kette, die nicht von dieser App
  kommt, warnt die App vor einem gestohlenen Schlüssel. Die übrigen Token zahlt sie sofort an eine neue
  Wallet mit eigenem Schlüssel. Das kann nur, wer gemessen hat, und es geht schneller als der Umzug, zu
  dem sie danach führt. Bis zum Umzug steht hinter der neuen Wallet kein Mensch: Sie hält das Guthaben,
  kann aber noch keine Token ausgeben. Das sagt die Warnung dazu.
- **Ende der Laufzeit:** Die App verbraucht die ältesten Token zuerst und erneuert, was vor dem Ende
  übrig ist. Am Ende fiele der Wert sonst in die Wallet, und die schützt nur der Schlüssel. Beim
  Erneuern (an die eigene Wallet zahlen, neu ausgeben) liegt er dort kurz auch; die App hält den Abstand
  klein.
- **Buchzeit:** Bei Vorlage und Offenlegung darf sie nur zwei Minuten vor dem Block liegen (sonst gut
  sieben Tage). Sonst könnte, wer den Block erzeugt, jede verspätete Offenlegung in die Frist legen.
  Ganz verhindert es die Regel nicht: Je Block geht es bis zu zwei Minuten vor den jüngsten Elternblock
  zurück, mit mehreren eigenen Blöcken hintereinander also auch weiter, und die Buchzeit darf bis eine
  Minute nach dem Block liegen. So kann er eine Zahlung nach der Frist noch als pünktlich buchen und eine
  in der letzten Minute als verspätet. Mehr als den unterschriebenen Betrag bekommt niemand. App und
  Dienst richten sich darum nach dem Urteil der Kette und legen früh offen. Noch einmal zahlt nur, wer
  sieht, dass der Token beendet ist („zurueck“ oder „abgelaufen“), oder wessen vollständige Offenlegung
  nicht besteht: Bindung und Wurzel legen sie fest, was einmal durchfällt, fällt immer durch. Diese
  Abweisung (`quanten_s_nicht_bestanden`) steht in keinem Block; App und Dienst rechnen sie selbst nach.
- **K gehört der Inhaberin:** K ist die Kennung `7a61686c` und die ersten 28 Bytes des Hashs über ihre
  Wallet und eine Zufallszahl (`k_zufall`, 32 Bytes; `s_zahlung.py`, `token_k`). Die Ausgabe nennt die
  Zufallszahl, und die Kette rechnet nach. Wer K vor dem Block sieht, kann es darum weder selbst ausgeben
  noch bestellen, vormerken oder für eine andere Art nehmen (OFFEN Nr. 250). Auch die Dienste der
  Validatoren nehmen unter so einem K nichts anderes an. Ab dem Stichtag gilt das für jede unterschriebene
  Zeit, und die Ausgabe selbst darf nicht vor ihm unterschrieben sein. Über ihn hinweg zurückdatieren
  lässt sich nichts (`quanten_s_pfaender_grenze.go`, mit der GRENZE dort für die ersten Minuten).
- **K genau einmal:** Eine Ausgabe gilt nur eine Stunde ab ihrer unterschriebenen Zeit, und ihre Buchzeit
  liegt höchstens zwei Minuten vor dem Block. Darum genügt es, einen beendeten Token gut zwei Stunden zu
  behalten (`quantenSZahlungBehalten`) statt gut acht Tage wie die bisherigen. So passen 32 Zahlungen in
  gut zwei Stunden statt im Schnitt vier am Tag (OFFEN Nr. 247). Ein Validator löscht Anteile, zu denen
  er keine Ausgabe sieht, ebenso früh, aber nach der Zeit des neuesten Blocks, den sein Knoten hat: Nach
  einem Ausfall fehlt ihm vielleicht nur der Block mit der Ausgabe.
- **Auch mit zurückgestellter Zeit nicht zweimal:** Die Blockzeit allein trägt das nicht, denn wer viele
  Blöcke hintereinander erzeugt, stellt sie zurück (siehe „Buchzeit“). Das Register merkt sich deshalb die
  jüngste Ausgabezeit, die es vergessen hat, und weist ab, was nicht jünger ist
  (`quanten_w_vergessen.go`; für die bisherigen Arten ebenso, mit eigenem Wert). Einer ehrlichen Ausgabe
  steht das nie im Weg.
- **Folge für die App:** Das Ende eines Tokens steht nur gut zwei Stunden in der Ansicht der Kette. Danach
  sagt sie „nicht (mehr) da“. Die App merkt sich das Urteil, sobald sie es sieht, und schlägt sonst die
  Transaktion nach. Das Urteil steht im neuesten Block und kann noch zurückfallen: y, x und das Salz
  behält sie, bis es einige Zeit steht.
- **Form der Offenlegung:** die Werte als ein Text, 32 Hex-Zeichen je Stelle ohne Trennzeichen; y und x
  als „0101…“; das Salz mit 64 Zeichen. Als JSON-Liste wäre der größte Token zu lang.
- **Endgültigkeit:** Validatoren und App geben erst etwas heraus, wenn die Vorlage endgültig ist (der
  Dienst hat dafür `reif`). Die App prüft vorher, dass es ihre eigene Vorlage ist.
- **Umlaufabgabe:** Sinkt der Wert zwischen Vorlage und Buchung unter den Betrag, bekommt der Empfänger
  etwas weniger. Die App lässt darum eine kleine Reserve (wie bei Nr. 221).

**So zahlt die App über die Dienste (QK3d):** Eine Adresse, `/api/quanten-w/validator/zahlung`.

1. Vorlage einreichen (`quanten_w_s_vorlegen`), dann bei den Validatoren nachfragen (GET, `?k=`), bis
   t (die Schwelle des Tokens) `endgueltig` melden und `vorlage` die eigene Bindung ist. Weniger als t
   lügende Validatoren bewirken so nichts; t zusammen kennen die Werte ohnehin. Antworten weniger als t,
   käme auch die Zahlung nicht zustande.
2. K, y, x und das Salz an **alle** erreichbaren Validatoren schicken (POST). Sie wechseln sich in fester
   Reihenfolge ab: Hat nur ein späterer die Offenlegung, wartet er, bis er an der Reihe ist. Haben sie
   alle, reicht der erste gleich ein.
3. Weiter nachfragen, bis die Kette gebucht hat. Meldet ein Dienst `offengelegt: false`, wurde er neu
   gestartet. Dann zählt er auch die Endgültigkeit von vorn: warten, bis er wieder `endgueltig` meldet,
   und noch einmal schicken. `durchgefallen` von einem einzelnen Dienst ist nur ein Hinweis, er kann
   lügen; die App schickt und fragt dann weiter. Erst wenn es so viele melden wie in Schritt 1, zeigt sie
   an, dass die Messung nicht bestanden hat und der Wert am Ende der Laufzeit zurückkommt. Vorher mit
   einem anderen Token noch einmal zu zahlen, hieße womöglich doppelt zu zahlen.

**Dauer.** Endgültig ist auf der echten Kette erst, was 300 Blöcke tief liegt: bei einem Block je Sekunde
nach etwa **fünf Minuten** (gemessen am 31.12.). So lange muss die App warten, bevor sie y, x und das Salz
herausgibt (OFFEN Nr. 253). Im Testnetz mit vier Knoten und 1.760 Stellen entstehen Blöcke schneller; dort
war eine Vorlage nach 6 Sekunden endgültig und die Zahlung nach weiteren 15 bis 35 Sekunden gebucht, auch
wenn ein Validator ausfiel (Messwerte, keine Obergrenze).

**Grenze je Mensch:** 32 Einträge, lebende und beendete der letzten gut zwei Stunden zusammen. Ein
Vorrat und die Zahlungen daraus teilen sie sich also. Eine Zahlung, die nicht besteht, belegt ihren
Eintrag bis zum Ende der Laufzeit; das bleibt so, denn sonst ließe sich die Grenze mit absichtlichen
Fehlschlägen umgehen.

**Bauschritte im Kern, alle schlafend:** **QK3b** die neue Art im Register und ihre Ausgabe (Weg A,
`probe_art` 3), frühestens mit dem Stichtag von QK1d, denn erst ab dort kennt ein Token den Menschen
hinter dem Ausgeber. Sie hat einen eigenen Stichtag (`quantenSZahlungAbUnix`). Er wird erst nach
QK3d gesetzt und braucht dann einen eigenen Wächter beim Deploy wie der von QK1d; **QK3c** Vorlage,
Offenlegung und Auszahlung; **QK3d** der Dienst der Validatoren mit dem Rest von OFFEN Nr. 233;
**QK3e** K aus der Wallet und kürzer gemerkt (OFFEN Nr. 247 und 250).
Danach die App. Weg B (Präparatorin) folgt später.

## 4. Schritte

Die Schritte heißen QA (App) und QK (Kern), damit sie nicht mit A1 bis A3 der Betreiberliste,
den Schritten von Weg C oder K2 bis K6 der Kern-Sitzung verwechselt werden. Die App-Commits vom
11.12. (`aa542cd`, `03fec03`) nennen QA1a bis QA1c noch A1a bis A1c.

**App** (`Aequitas-App`, nicht Kern):

- **QA1:** Wallet mit zwei Fächern. Senden aus dem Tresor, Empfangen an den Tresor, das
  klassische Senden fällt weg (Wallet in der App). WalletConnect behält es vorerst, mit dem
  Hinweis zum Umzug. In Schritten: **QA1a** Senden aus dem Tresor sicher (Frist, „unklar“ statt
  „nicht gesendet“, Prüfung vor dem Senden); **QA1b** Fach Konto im Wallet-Tab; **QA1c** Fach Token
  und ein Kontostand; **QA1d** Tresor für jede Wallet der App, danach kein klassisches Senden mehr.
- **QA2:** viele Token je App; Schlüssel und Basen aus der Seed-Phrase; Wiederherstellen.
  **Wiederfinden nach dem Verlust des Geräts:** y, x und Salz liegen nur im Gerät. Ein verlorener
  Token kann nicht mehr bezahlen, sein Wert kommt am Ende der Laufzeit von allein zurück. Damit die
  Person das sieht und ihre Pfänder holen kann, sagt der Knoten je Wallet, welche Einträge auf ihren
  Menschen zählen und welche Pfänder ihm zustehen (`GET /api/quanten-w/meine`, nur Lesen,
  `quanten_w_meine.go`). Das gilt auch nach einem Umzug in eine andere Wallet. Wem Einträge aus der
  Zeit vor dem Stichtag „Wurzel je Eintrag“ gehören, ist nicht gemerkt; sie fehlen dort.
- **QA3:** Bezahlen und Empfangen mit Token (braucht QK3).
- **QA4:** Umzug von WalletConnect in die Wallet der App.

**Kern** (Ausnahme F12):

- **QK1:** Wurzel je Eintrag und kleine Einträge (Stichtag), neue Grenzen (3.3, Punkte 1 bis 4).
  In Schritten, alle schlafend bis zum letzten: **QK1a** Wurzel je Eintrag, Tabelle passt zur
  Wurzel (OFFEN Nr. 121); **QK1b** kleine Einträge, Ausgeber im Token, n ≤ 4.096, neue Grenzen,
  Grenze je Mensch (E11, OFFEN Nr. 65); **QK1c** die Grenzen der Dienste auf C1; **QK1d** der
  Stichtag mit Wächter beim Deploy. **Danach gibt es keinen Rückweg:** Hat das Register umgestellt,
  liest eine Fassung ohne den Stichtag die Tabelle nicht mehr, der Knoten hält beim Start an. Vor
  dem Stichtag muss darum jede Fassung, auf die ein Deploy zurückfallen kann, den Stichtag schon
  kennen; der Wächter prüft das. Vor dem Stichtag vergleicht er außerdem das Register mit einer
  zweiten Quelle (die StateRoot eines anderen Knotens oder ein Nachspielen der Blöcke): Fehlt im alten Format
  eine Zeile, lädt der Start still, was da ist, und Tabelle und Speicher sind dann beide falsch.
  Außerdem dreimal ansehen, ob noch eine Note oder ein Token lebt (`/api/quanten-w/stand`: `noten_w`
  und `token_s`), denn was vor dem Stichtag entstand, kennt keinen Menschen, läuft nie ab und
  belegt seinen Platz, bis es eingelöst ist:
  - **Vor dem Setzen:** Beide sind 0, sonst wird kein Datum gesetzt.
  - **24 Stunden vor dem Stichtag:** Lebt etwas, einlösen lassen oder den Stichtag mit einer neuen
    Fassung verschieben. Später nicht mehr: Bau, Freigabe und die sechs Stunden Vorlauf des Wächters
    brauchen die Zeit.
  - **Eine Stunde nach dem Stichtag:** Was jetzt lebt, ohne dass seine Ansicht `laeuft_ab` nennt,
    bleibt so. Es ist gültig und einlösbar wie zuvor. Es sind höchstens 16 Noten und 16 Token, denn
    bis zum Umstellen gelten die alten Grenzen. Ihre Zahl kommt in `docs/OFFEN.md`.
- **QK2:** Laufzeit von 90 Tagen; nach Ablauf geht der Wert an die Ausgeber-Wallet (3.3, Punkt 5).
  Gleicher Stichtag wie QK1d.
- **QK3:** Die Vorlage nennt Empfänger und Betrag, mit Wechselgeld. Jeder darf sie einreichen. Geprüft
  werden alle Stellen statt einer Stichprobe (3.4). In Schritten: **QK3a** Entwurf und Spezifikation,
  **QK3b** bis **QK3d** im Kern.
- **QK4:** Sammelläufe: Werkzeug der Validatoren und Kette (ein Lauf für viele Bestellungen).
- **QK5:** Startguthaben als Token, ohne Pfand (3.4).
- **QK6:** Tresor für alle (F5): Grundeinkommen, Prüfer, Wächter, Treuhand, Unternehmen.
- **QK7:** Website.
- **QK8:** Stichtag: Zwischen Menschen geht nur noch Quantengeld. Das Datum setzt der Betreiber.

Reihenfolge: QA1 sofort. QK1 zuerst im Kern, denn ohne Platz für viele Token trägt nichts
Weiteres. Dann QK2 und QK3 mit QA2 und QA3, dann QK4 und QK5, dann QK6 und QK7, zuletzt QK8.

## 5. Offen

Seit dem 12.12.2026 in `docs/OFFEN.md`: F13 (Abschnitt 4) und Nr. 112 (Abschnitt 7).

- **F13:** was gilt, wenn beim Senden kein frischer Token da ist (Betreiber).
- **Messung der Sammelläufe:** braucht ein IBM-Konto (eine Präparatorin oder der Betreiber).
  Der Schlüssel kommt nur als Secret in die Umgebung, nie in den Chat.
