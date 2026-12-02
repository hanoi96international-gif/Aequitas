# Iris-Station (Eigenbau): Aufbauanleitung

**Stand 29.11.2026. Forschung, kein Teil der Kette.** Ein Prototyp, um zu messen, ob eine Iris-Station aus
Standardteilen für Aequitas taugt (Bildqualität, Lebendtest, Rechenzeit). Hintergrund:
`docs/ENTSCHEIDUNG_EINMALIGKEIT.md` und `forschung/einmaligkeit/BERICHT_2026-11-28.md`.

Bauform: eine **Handy-VR-Brille** als lichtdichtes Gehäuse, darin **zwei Infrarot-Kameras** (eine je Auge), **drei
Infrarot-LEDs** (links außen, Mitte, rechts außen), je Auge eine weiße LED (Pupillenreflex) und eine rote
Blickpunkt-LED, gesteuert von einem **Raspberry Pi 5**. Kein Löten, nur Steckbrett und Heißkleber. Zeitaufwand: ca. ein
Nachmittag. Das TPM (Signatur der Aufnahmen) kommt später dazu.

---

## 0. Zuerst: drei Regeln

1. **Augensicherheit.** Nur **Vishay TSHG6400** (oder eine andere IR-LED mit Datenblatt, nach Rücksprache) und
   **immer mit den Widerständen aus Schritt 3**. Vor dem ersten Blick in die Brille den Strom messen (Schritt 4). Die
   Schaltung ist so ausgelegt, dass sie **selbst im Dauerbetrieb** unter dem Grenzwert bleibt (Rechnung in Abschnitt
   9). Klemmt die Software und bleibt eine LED an, passiert also nichts, solange die Widerstände stimmen.
2. **Iris-Bilder sind Gesundheits-/Biometriedaten (DSGVO Art. 9).** Beim Testen nur die **eigenen Augen** oder
   Menschen mit **schriftlicher Einwilligung**. Bilder bleiben auf dem Pi, werden nach dem Test gelöscht und kommen
   **nie** in ein Repository, eine Cloud oder einen Chat.
3. **Kein Medizinprodukt, kein Produktivgerät.** Diese Station registriert niemanden auf der Kette. Sie misst nur.

---

## 1. Teileliste

Bestellt wird gemischt (Elektronik bei DigiKey über die Hersteller-Teilenummer, Kleinkram bei Amazon mit Prime,
IR-Filter bei eBay). Die Teilenummern sind eindeutig; bitte genau diese nehmen.

**Jetzt kaufen**

| ☐ | Anzahl | Teil | Teilenummer / Typ | Hinweis |
|---|---|---|---|---|
| ☐ | 1 | Raspberry Pi 5, 4 GB | **SC1431** | 2 GB (SC1110/SC1642) reicht auch |
| ☐ | 1 | 27-W-Netzteil USB-C, **EU-Stecker** | **SC1407** | **nicht** SC1153 (US-Stecker) |
| ☐ | 1 | Active Cooler | **SC1148** | |
| ☐ | **2** | **Camera Module 3 Wide NoIR** | **SC0875** | nur diese Nummer ist Wide **und** NoIR |
| ☐ | **2** | Kamerakabel Pi 5, 300 mm | **SC1129** | **Kamera**kabel, kein Display-Kabel |
| ☐ | **4** | IR-LED 850 nm, Vishay | **TSHG6400** | 3 + 1 Ersatz; keine No-Name-LED |
| ☐ | 5 | NPN-Transistor | **BC337-40** | 4 + 1 Ersatz; **nicht** BS170 |
| ☐ | 10 | Widerstand **100 Ω**, ¼ W | CF14JT100R | je 2 parallel pro IR-LED (6 nötig) |
| ☐ | 10 | Widerstand 220 Ω, ¼ W | CF14JT220R | weiße LEDs (2 nötig) |
| ☐ | 10 | Widerstand 1 kΩ, ¼ W | CF14JT1K00 | 4 × Basis, 2 × rote LED |
| ☐ | 3 | rote LED 5 mm diffus | WP7113ID | **nicht** WP7113ID5V |
| ☐ | 3 | weiße LED 5 mm | SSL-LX5093UWW | ist sie klar, ein Stück Tesafilm davor |
| ☐ | **2** | IR-Filter **720 nm, 34 mm** (Glas) | z. B. „Green Leaf IR720“ | beide beim selben Händler |
| ☐ | 1 | microSD 32 GB | SanDisk Ultra | jede Markenkarte, Class 10 / A1 |
| ☐ | 1 | Jumper-Kabel-Set (M-M, M-F, F-F), 20 cm | z. B. Elegoo 120 Stück | |
| ☐ | 1 | Mini-Steckbrett mit Klebefolie | z. B. Elegoo 6 Stück / BusBoard BB400 | wird an die Brille geklebt |
| ☐ | 1 | Handy-VR-Brille, Handyfach bis ca. 6,8″ | z. B. DESTEK V5 | Polster abnehmbar, Frontklappe |
| ☐ | 1 | **Multimeter** (einfach) | | Pflicht vor dem ersten Blick |
| ☐ | 1 | Gaffer-Tape schwarz matt, Schrumpfschlauch | | |

**Später** (nach dem ersten Aufbau): LetsTrust TPM / Joy-IT RB-TPM, Stacking Header 2×20 (nur zusammen mit dem TPM),
farbige Musterlinse ohne Stärke (Fälschungstest).

**Werkzeug und Haushalt:** Heißklebepistole mit Sticks, Cutter, Kabelbinder, schwarzer Karton (Filterring),
Desinfektionstücher, ein weißes Blatt und ein Blatt mit kleinem Text (Kalibrierung), Bücher oder Karton als Ständer,
Laptop mit SD-Kartenleser.
**Aufstellung:** Die Brille steht in Augenhöhe auf dem Tisch und die Person beugt sich hinein; Pi liegt daneben, das
Steckbrett klebt an der Brille. Das ist ruhiger und hygienischer als die Brille aufzusetzen.
**Nicht nötig:** Monitor, Tastatur, Micro-HDMI-Kabel, Bohrer, Lötkolben.

---

## 2. Pi vorbereiten

1. **Betriebssystem:** Mit dem *Raspberry Pi Imager* „Raspberry Pi OS (64-bit)“ auf die microSD schreiben
   (Bookworm oder das aktuelle Trixie, beides geht; `einrichten.sh` kümmert sich um das passende Python). Im Imager
   unter „Einstellungen“ Benutzer, **WLAN** und **SSH** einstellen. Dann braucht der Pi keinen Bildschirm.
2. **Kühler** auf den Pi 5 setzen (Klebepads auf die Chips, Federstifte einrasten, Lüfterkabel in die Buchse „FAN“).
3. **Kamerakabel:** schmales Ende in die Buchsen des Pi, breites Ende an die Kameras.
   - Kamera für das **linke Auge** an **CAM/DISP 0**, Kamera für das **rechte Auge** an **CAM/DISP 1**.
   - Beide Kabel mit einem Stück Klebeband beschriften („L“, „R“).
   - Verriegelung hochziehen, Kabel gerade einschieben, Verriegelung zudrücken. Die Kontaktseite steht in der
     offiziellen Kamera-Doku; verkehrt herum passiert nichts, die Kamera wird nur nicht erkannt.
4. (Später, mit TPM: Stacking Header auf die 40-Pin-Leiste, TPM auf Pin 17–26.)
5. Netzteil an, per SSH einloggen, dann:

```bash
sudo apt update && sudo apt full-upgrade -y && sudo apt install -y git
git clone https://github.com/hanoi96international-gif/Aequitas.git
cd Aequitas/forschung/iris-station && bash einrichten.sh
sudo reboot
```

6. `einrichten.sh` richtet open-iris ein (README) und trägt das TPM in `/boot/firmware/config.txt` ein (schadet nicht,
   solange noch kein TPM steckt). Nach dem Neustart: `python3 -m station installation-pruefen --konfig station.json`.
   Ohne TPM meldet „TPM“ einen Fehler; das ist bis zum TPM-Kauf erwartet.
7. **Kameras prüfen:** `rpicam-hello --list-cameras` muss **zwei** Einträge **imx708_wide_noir** zeigen (Nummer 0 und
   1). Die Liste der Sensormodi notieren, wir brauchen sie in Schritt 6.

---

## 3. Schaltung (Steckbrett)

Prinzip: Jede LED hängt an **5 V**, ihr Strom wird durch **feste Widerstände** begrenzt. Ein **BC337** schaltet sie
gegen Masse. Der Pi gibt nur ein schwaches Steuersignal (3,3 V über 1 kΩ) auf die Basis.

**BC337, flache Seite zu dir, Beine nach unten: links C (Kollektor), Mitte B (Basis), rechts E (Emitter).**
Laut Diotec-Datenblatt 1 = C, 2 = B, 3 = E. Bitte an deinem Bauteil gegenprüfen.

```
 5 V (Pin 2) ──┬────────────────┬────────────────┬──────────────────────┐
               │                │                │                      │
          100Ω ║ 100Ω      100Ω ║ 100Ω      100Ω ║ 100Ω          220Ω   220Ω
          (parallel)       (parallel)       (parallel)            │      │
               │                │                │              weiß L  weiß R
           IR links         IR Mitte         IR rechts            │      │
               │                │                │                └──┬───┘
               C                C                C                   C
  Pin 11 ─1kΩ─ B #1  Pin 13 ─1kΩ─ B #2  Pin 15 ─1kΩ─ B #3   Pin 29 ─1kΩ─ B #4
               E                E                E                   E
               │                │                │                   │
 GND (Pin 6) ──┴────────────────┴────────────────┴───────────────────┘

 Pin 16 ─┬─1kΩ─ rote LED L (+) ─ (−) ─┐
         └─1kΩ─ rote LED R (+) ─ (−) ─┴─ GND (Pin 14)
```

| Pi-Pin | GPIO | Aufgabe | Strom (ca.) |
|---|---|---|---|
| 2 | – | 5 V für die LED-Zweige | |
| 6, 14 | – | Masse (GND) | |
| 11 | GPIO17 | IR links außen | 65 mA |
| 13 | GPIO27 | IR Mitte (über dem Nasenrücken, für beide Augen) | 65 mA |
| 15 | GPIO22 | IR rechts außen | 65 mA |
| 29 | GPIO5 | beide weißen LEDs (Blitz für den Pupillenreflex) | 2 × 7 mA |
| 16 | GPIO23 | beide roten LEDs (Blickpunkt), direkt am Pin | 2 × 1,4 mA |

Alle Pins liegen außerhalb der Pins 17–26, die später das TPM belegt. Die GPIOs haben beim Start einen eingebauten
Pull-down: Beim Einschalten bleiben alle LEDs **aus**.

**Werte:** 100 Ω ‖ 100 Ω = 50 Ω. IR-Strom ≈ (5 V − 1,5 V LED − 0,2 V Transistor) / 50 Ω ≈ **65 mA** (TSHG6400 erlaubt
100 mA). Weiß ≈ (5 − 3,2 − 0,2) / 220 ≈ 7 mA. Rot ≈ (3,3 − 1,9) / 1000 ≈ 1,4 mA (absichtlich schwach).

LED-Polung: **langes Bein = Plus (Anode)**, flache Kante am Rand = Minus.

---

## 4. Strom messen (Pflicht, vor dem ersten Blick)

Noch **nicht** in die Brille einbauen, LEDs vom Auge weg zeigen lassen.

```bash
pinctrl set 17 op dh   # IR links an     (aus: dl)
pinctrl set 27 op dh   # IR Mitte an     (aus: dl)
pinctrl set 22 op dh   # IR rechts an    (aus: dl)
pinctrl set 5  op dh   # weiß an         (aus: dl)
pinctrl set 23 op dh   # rot an          (aus: dl)
```

1. IR links einschalten. Mit dem Multimeter (Gleichspannung, 20-V-Bereich) die Spannung **über dem Widerstandspaar**
   (100 Ω ‖ 100 Ω) messen.
2. **Soll: 2,8 bis 3,6 V** (= 55–72 mA). Strom = gemessene Spannung ÷ 50 Ω.
3. **Über 4 V: sofort ausschalten**, Widerstände prüfen (falscher Wert, nur einer statt zwei, Kurzschluss).
4. Unter 1 V: Transistor falsch herum oder Basis nicht verbunden.
5. Dasselbe für IR Mitte und IR rechts. Bei den weißen LEDs über ihrem 220-Ω-Widerstand: Soll ca. 1,3–1,8 V.
6. Ob eine IR-LED leuchtet, siehst du mit einer der NoIR-Kameras (`rpicam-hello`) oder der Frontkamera vieler Handys.

---

## 5. VR-Brille umbauen

```
   Blick von der Person in die Brille (Handyfach hinten):

        [IR links]   ( Filter L )  [IR Mitte]  ( Filter R )   [IR rechts]
                      ○ Kamera L       │        ○ Kamera R
          weiß L über dem Filter L     │     weiß R über dem Filter R
          rot L am oberen Filterrand   │     rot R am oberen Filterrand
         |<-- 3 cm -->|<--- 3,15 cm -->|<-- 3,15 cm -->|<-- 3 cm -->|
                      |<--------- 6,3 cm -------->|
```

1. **Abstand messen:** vom Gesichtspolster (dort, wo das Auge sitzt) bis zur Ebene des Handyfachs. Sollwert **7–9 cm**.
   Notieren, wir brauchen ihn für den Fokus.
2. **Linsen herausnehmen.** Ist die Linsenplatte verstellbar, die Halterung lassen und nur die Linsen entfernen.
3. **Innen schwärzen:** alle hellen oder glänzenden Flächen mit mattem Schwarz oder Gaffer abdecken. Spiegelungen sind
   der häufigste Grund für schlechte Bilder.
4. **Filter an die Kameras:** je einen 720-nm-Filter mittig vor die Kameralinse, **2–3 mm Abstand**, die Linse darf ihn
   nicht berühren. Mit einem Ring aus schwarzem Karton rundum lichtdicht verkleben (Heißkleber nur am Rand, nie auf
   Glas oder Linse). Das Gewinde des Filters spielt keine Rolle.
5. **Kameras ins Handyfach:** beide nebeneinander, **6,3 cm** von Linsenmitte zu Linsenmitte (mittlerer Augenabstand),
   jede vor ihrem Auge, links an CAM/DISP 0, rechts an CAM/DISP 1. Mit Heißkleber an den Rändern der Platinen
   fixieren. Sie dürfen sich nicht bewegen.
6. **LEDs** (innen, Blickrichtung Auge):
   - **IR links außen:** ca. **3 cm** links neben der linken Kamera. **IR rechts außen:** ca. 3 cm rechts neben der
     rechten Kamera. **IR Mitte:** genau zwischen den beiden Filtern, über dem Nasenrücken; sie dient beiden Augen.
     Alle drei leicht zur Augenmitte geneigt. Um jede IR-LED ein **2 cm langes schwarzes Röhrchen**
     (Schrumpfschlauch): Ihr Licht darf **nur** aufs Auge fallen, nie direkt in eine Kamera.
   - **Weiß L / weiß R:** je ca. **2 cm über** der Kameralinse, also knapp **außerhalb** des Filters, aufs Auge
     gerichtet. Hinter dem Filter würde das Glas ihr Licht schlucken.
   - **Rot L / rot R:** am **oberen Rand des Filterrings**, auf der Seite zum Auge (vor dem Filter). Auf diesen Punkt
     schaut die Person. Er liegt ca. 13° über der Kameraachse; meldet die Software zu viel Blickabweichung, rückt die
     rote LED näher an die Linse (kleiner Filter) – Befund notieren.
7. **Steckbrett** außen seitlich an die Brille kleben (Klebefolie). Dann reichen 20-cm-Kabel zu den LEDs.
   Kamerakabel und die 7 LED-Paare durch den Spalt des Handyfachs nach außen, mit Klebeband zugentlasten.
8. **Licht dicht?** LEDs aus, Raum hell: In beiden Kamerabildern (`rpicam-hello --camera 0 -t 0`, dann `--camera 1`)
   muss es fast schwarz sein. Helle Stellen = Lichtspalt, abkleben.
9. **Hygiene:** Polster zwischen Personen mit Desinfektionstuch abwischen.

---

## 6. Fokus und erstes Bild

Der Abstand ist fest, also stellen wir den Fokus **einmal fest** ein, für jede Kamera. Die Linsenposition wird in
Dioptrien angegeben: **1 ÷ Abstand in Metern**. Bei 8 cm also 1 ÷ 0,08 = **12,5**.

1. **Erst ohne Auge:** ein Blatt mit kleinem Text genau dorthin halten, wo sonst die Augen sind.
   ```bash
   for k in 0 1; do for p in 10 11 12 12.5 13 14 15; do
     pinctrl set 17 op dh; pinctrl set 27 op dh; pinctrl set 22 op dh
     rpicam-still --camera $k -n -t 500 --autofocus-mode manual --lens-position $p -o fokus_k${k}_$p.jpg
     pinctrl set 17 op dl; pinctrl set 27 op dl; pinctrl set 22 op dl
   done; done
   ```
   Bilder auf den Laptop holen (`scp`), je Kamera das schärfste suchen, die Werte notieren (**FOKUS0**, **FOKUS1**).
2. **Dann mit Augen:** in die Brille schauen, auf die roten Punkte.
   ```bash
   pinctrl set 23 op dh                                         # Blickpunkte an
   pinctrl set 17 op dh; pinctrl set 27 op dh; pinctrl set 22 op dh   # IR an
   rpicam-still --camera 0 -n -t 1000 --autofocus-mode manual --lens-position FOKUS0 --shutter 8000 --gain 4 -o auge_L.jpg
   rpicam-still --camera 1 -n -t 1000 --autofocus-mode manual --lens-position FOKUS1 --shutter 8000 --gain 4 -o auge_R.jpg
   pinctrl set 17 op dl; pinctrl set 27 op dl; pinctrl set 22 op dl; pinctrl set 23 op dl
   ```
   (`FOKUS0`/`FOKUS1` durch deine Werte ersetzen. `--shutter 8000` = 8 ms Belichtung.)
3. **Prüfen in beiden Bildern:**
   - Iris-Durchmesser in Pixeln (in einem Bildprogramm messen): **Soll mindestens 200 px**, erwartet ca. 300 px.
   - Die Iris-Struktur ist scharf zu sehen, nicht nur ein grauer Ring.
   - Je Auge zwei kleine helle Glanzpunkte (äußere LED und Mitte), möglichst **in der Pupille**.
   - Kein Umgebungslicht, keine hellen Flecken von innen.
   - Ein feines **Gittermuster** ist bei dieser Kamera erwartet (Farbfilter des Sensors im Infrarot). Das kalibriert
     später die Software, kein Baufehler.
4. **Zu dunkel:** `--gain 8` oder `--shutter 12000`. **Zu verwackelt:** kürzere Belichtung, höhere Verstärkung.
5. Testbilder danach löschen: `rm -f auge*.jpg fokus*.jpg` (siehe Regel 2).

---

## 7. Lebendtest ausprobieren

**Pupillenreflex:** Video aufnehmen, nach 1 s blitzen die weißen LEDs kurz. Die Pupillen müssen sich nach ca.
0,2–0,3 s sichtbar zusammenziehen und danach langsam wieder öffnen. Der 720-nm-Filter sperrt den Blitz selbst.

```bash
pinctrl set 23 op dh; pinctrl set 17 op dh; pinctrl set 27 op dh; pinctrl set 22 op dh
( sleep 1; pinctrl set 5 op dh; sleep 0.2; pinctrl set 5 op dl ) &
rpicam-vid --camera 0 -n -t 3000 --autofocus-mode manual --lens-position FOKUS0 --framerate 50 -o reflex_L.h264
pinctrl set 17 op dl; pinctrl set 27 op dl; pinctrl set 22 op dl; pinctrl set 23 op dl
```

Läuft der gewählte Modus nicht mit 50 Bildern je Sekunde, `--width`/`--height` auf einen kleineren Modus aus der
Liste von Schritt 2.7 setzen.

**Glanz-Test (3D) mit drei LEDs:** drei Bilder nacheinander, jeweils **nur eine** IR-LED an: links, Mitte, rechts.
Das linke Auge vergleicht „links“ mit „Mitte“, das rechte Auge „Mitte“ mit „rechts“. Bei einem echten Auge wandert
der Glanzpunkt zwischen den beiden Bildern; bei einem flachen Ausdruck nicht. Das wertet die Software aus.

---

## 8. Abnahme (alles muss stimmen)

| ☐ | Prüfung | Soll |
|---|---|---|
| ☐ | `python3 -m station installation-pruefen --konfig station.json` | alles ok (außer TPM, bis es gekauft ist) |
| ☐ | zwei Kameras als `imx708_wide_noir` erkannt (0 und 1) | ja |
| ☐ | Spannung über 50 Ω je IR-LED (links, Mitte, rechts) | 2,8–3,6 V |
| ☐ | Brille dicht (beide Bilder bei LEDs aus fast schwarz) | ja |
| ☐ | Iris-Durchmesser in beiden Bildern | ≥ 200 px |
| ☐ | Iris-Struktur scharf, Glanzpunkte in der Pupille | ja |
| ☐ | Pupillen ziehen sich nach dem weißen Blitz zusammen | ja |
| ☐ | Testbilder gelöscht | ja |

### Sollwerte nach Norm (Stand 02.12.2026)

Gebaut wird **nach der Norm, nicht nach einem Produkt**: Was gute Iris-Scanner liefern, steht in öffentlichen
Normen; die Konstruktion eines bestimmten Geräts nachzubauen, brächte dessen Patente, aber nicht dessen Optik und
Firmware.

| Größe | Sollwert | Woher | Wird geprüft |
|---|---|---|---|
| Bildformat | 8 Bit Graustufen, nahes Infrarot | ISO/IEC 19794-6 (Austauschformat) | Kamera ohne IR-Filter, Graustufen |
| Iris-Durchmesser | **≥ 200 px** | unser Sollwert (Abschnitt 9) | **sperrt** (`qualitaet.py`) |
| Graustufen-Ausnutzung der Iris | Norm: mindestens 6 Bit nutzbare Information | ISO/IEC 29794-6 | gemessen, sperrt noch nicht |
| Kontrast Iris–Pupille, Iris–Sklera | aus der Referenzmessung | ISO/IEC 29794-6 (Messgröße) | gemessen, sperrt noch nicht |
| Rundheit der Pupille (Lid, Blickrichtung) | aus der Referenzmessung | ISO/IEC 29794-6 (Messgröße) | gemessen, sperrt noch nicht |
| Randabstand der Iris | aus der Referenzmessung | ISO/IEC 29794-6 (Messgröße) | gemessen; „ganz im Bild“ sperrt schon |
| Nutzbare Irisfläche (unverdeckt) | aus der Referenzmessung; heute ≥ 50 % | ISO/IEC 29794-6 (Messgröße) | open-iris-Maske; 50 % sperrt schon |
| Pupille/Iris | 0,15–0,75 | natürlicher Bereich | **sperrt** |

**Warum noch nicht alles sperrt:** Der Normtext mit seinen Empfehlungswerten ist nicht frei verfügbar, und eine
geratene Grenze könnte echte Augen grundlos abweisen (das künstliche Testauge hat z. B. 5,7 Bit). Die Formeln in
`qualitaet.py` folgen den Begriffen der Norm, sind aber unsere eigenen. Die Grenzen kommen deshalb aus der
**Messung mit einem Referenzgerät** (`MESSPROTOKOLL.md` Teil D): Mindestwert = unteres 5-%-Quantil dessen, was ein
gekaufter, normgerechter Scanner (z. B. IriShield, 640 × 480, RAW) bei denselben Augen erreicht. Danach werden sie
als PR eingetragen und gelten fest.

---

## 9. Warum die Werte sicher und ausreichend sind (Rechnung)

**Augensicherheit (IEC 62471, freie Gruppe):** Grenzwert Infrarot an Hornhaut/Linse **100 W/m²** bei Dauerbelichtung
(über 1000 s). TSHG6400 laut DigiKey-Daten **mindestens 45 mW/sr bei 100 mA** (Abstrahlwinkel ±22°). Bei 65 mA sind
das mindestens ca. 30 mW/sr; zur Sicherheit rechnen wir zusätzlich mit dem **Doppelten** (60 mW/sr), falls das
Exemplar stärker ist. In 8 cm Abstand: 0,030–0,060 W/sr ÷ (0,08 m)² ≈ **4,7–9,4 W/m² je LED**. Jedes Auge bekommt Licht
von **zwei** LEDs (außen und Mitte; die mittlere ist etwas weiter weg und schräg, also eher weniger):
**ca. 9–19 W/m²**. Das ist **mindestens 5-fache Reserve, auch im Dauerbetrieb**. Bei 7 cm wären es höchstens ca.
25 W/m², immer noch 4-fach. Eine Aufnahme dauert wenige Sekunden.

**Auflösung:** Camera Module 3 Wide: Brennweite 2,75 mm, Pixel 1,4 µm, 4608 × 2592. Iris 12 mm in 8 cm Abstand:
12 mm × 2,75 ÷ (80 − 2,75) ≈ 0,43 mm auf dem Sensor ≈ **305 px** (7 cm: ca. 350 px, 9 cm: ca. 270 px). Unser
Sollwert: mindestens **200 px** (Abnahme; die Software sperrt darunter). Die Norm ISO/IEC 29794-6 misst die
Iris-Größe als Qualitätsmerkmal; ihren genauen Empfehlungswert haben wir nicht nachgelesen (der Normtext ist nicht
frei), deshalb nennen wir ihn hier nicht. Weicht der Augenabstand einer Person von 6,3 cm ab (typisch
5,4–7,4 cm), liegt die Iris bis ca. 5 mm neben der Bildmitte; das Weitwinkel-Bild deckt das ab.

**Licht:** Mit ca. 9–19 W/m² am Auge, f/2.2 und 8 ms Belichtung kommen nach Überschlag einige hundert Elektronen je
Pixel an. Feinabstimmung über `--shutter` und `--gain` (die Software nimmt die Werte aus `station.json`).

---

## 10. Notlösung Raspberry Pi 4

Falls kein Pi 5 lieferbar ist: Pi 4 (2 oder 4 GB) geht, aber **nur mit einer Kamera** (der Pi 4 hat nur einen
Kamera-Anschluss). Dann **kein** Pi-5-Kabel (das Kabel aus der Kamera-Packung passt), **kein** Active Cooler
(stattdessen Kühlkörper oder Lüftergehäuse für den Pi 4). Die Auswertung ist etwa 2–3-mal langsamer (geschätzt, nicht
gemessen).

---

## 11. Fehlersuche

| Problem | Ursache / Abhilfe |
|---|---|
| Kamera nicht erkannt | Kabel verdreht oder nicht ganz drin, Verriegelung offen; Kabel L/R vertauscht |
| Nur eine Kamera erkannt | zweites Kabel prüfen; `rpicam-hello --list-cameras` nach dem Neustecken neu starten |
| LED leuchtet nie | Polung (langes Bein an den Widerstand), Transistor verdreht, falscher Pin |
| LED leuchtet immer | Kollektor und Emitter vertauscht, oder Kurzschluss C–E: **sofort Strom messen** |
| Bild unscharf | Fokuswert neu bestimmen (Schritt 6.1); Filter berührt die Linse; Kamera wackelt |
| Helle Flecken im Bild | Lichtspalt oder glänzende Innenfläche: schwärzen; IR-LED ohne Röhrchen |
| Glanzpunkte auf der Iris statt in der Pupille | IR-LEDs etwas weiter nach außen oder flacher neigen |
| Bild zu dunkel | `--shutter`/`--gain` erhöhen; prüfen, ob alle drei IR-LEDs leuchten |
| Weißer Blitz zeigt keine Wirkung | weiße LED sitzt hinter dem Filterglas: nach außen versetzen |

---

## 12. Software

Die **Stations-Software** liegt in diesem Ordner, Bedienung in [README.md](README.md). Die Pin-Belegung oben ist in
`station/licht.py` eingetragen (`ir_links`, `ir_mitte`, `ir_rechts`, `weiss`, `rot`). **Offen:** Der Aufnahme-Ablauf
arbeitet heute noch mit **einer** Kamera (linke Seite, LEDs links und Mitte); die Erweiterung auf zwei Kameras mit den
drei Glanz-Bildern aus Abschnitt 7 folgt, bevor die Teile eintreffen.

**Ehrliche Grenzen dieses Prototyps:**
- Wer die Station selbst manipuliert, kann Bilder einschleusen. TPM und Secure Boot erschweren das, verhindern es
  nicht. Der Schutz kommt von Zeugen beim Treffen und mehreren unabhängigen Betreibern.
- Gemusterte Kontaktlinsen erkennt erst ein trainiertes Modell. Die freien Modelle (CVRL, D-NetPAD) haben keine
  Lizenz und werden nicht übernommen.
- Hält das Gittermuster der Farbkamera die Messung nicht aus, ist Plan B eine Schwarzweiß-Kamera mit Global Shutter
  (z. B. OV9281 mit M12-Objektiv). Erst kaufen, wenn die Messung es zeigt.

## Quellen

- Raspberry Pi: Camera Module 3 (Produktbrief, Doku), Focus range Wide 5 cm–∞, Brennweite 2,75 mm, f/2.2, Pixel 1,4 µm.
- Vishay TSHG6400 (DigiKey-Daten: 850 nm, 45 mW/sr bei 100 mA, 44°, 100 mA max.); Vishay „Eye Safety“ (Dok. 81935).
- Diotec BC337-40 Datenblatt (Pinbelegung 1 = C, 2 = B, 3 = E).
- pi3g LetsTrust TPM Datenblatt HW 2.0 und Doku (Pins 17–26, SPI0 CE1, Overlay `tpm-slb9670`).
- IEC 62471 (photobiologische Sicherheit), ISO/IEC 29794-6 (Iris-Bildqualität).
