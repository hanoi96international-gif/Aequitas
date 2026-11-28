# Iris-Station (Eigenbau): Aufbauanleitung

**Stand 28.11.2026. Forschung, kein Teil der Kette.** Ein Prototyp, um zu messen, ob eine Iris-Station aus
Standardteilen für Aequitas taugt (Bildqualität, Lebendtest, Rechenzeit). Hintergrund:
`docs/ENTSCHEIDUNG_EINMALIGKEIT.md` und `forschung/einmaligkeit/BERICHT_2026-11-28.md`.

Bauform: eine **Handy-VR-Brille** als lichtdichtes Gehäuse, darin eine **Infrarot-Kamera** vor einem Auge, zwei
Infrarot-LEDs (links/rechts), eine weiße LED (Pupillenreflex) und eine rote Blickpunkt-LED, gesteuert von einem
**Raspberry Pi 5** mit **TPM**. Kein Löten, nur Steckbrett und Heißkleber. Zeitaufwand: ca. ein Nachmittag.

---

## 0. Zuerst: drei Regeln

1. **Augensicherheit.** Nur **Vishay TSHG6200** (oder eine andere IR-LED mit Datenblatt) und **immer mit den
   Widerständen aus Schritt 3**. Vor dem ersten Blick in die Brille den Strom messen (Schritt 4). Die Schaltung ist so
   ausgelegt, dass sie **selbst im Dauerbetrieb** unter dem Grenzwert bleibt (Rechnung in Abschnitt 9). Klemmt die
   Software und bleibt eine LED an, passiert also nichts, solange die Widerstände stimmen.
2. **Iris-Bilder sind Gesundheits-/Biometriedaten (DSGVO Art. 9).** Beim Testen nur die **eigenen Augen** oder
   Menschen mit **schriftlicher Einwilligung**. Bilder bleiben auf dem Pi, werden nach dem Test gelöscht und kommen
   **nie** in ein Repository, eine Cloud oder einen Chat.
3. **Kein Medizinprodukt, kein Produktivgerät.** Diese Station registriert niemanden auf der Kette. Sie misst nur.

---

## 1. Teileliste (endgültig)

| ☐ | Anzahl | Teil | Hinweis |
|---|---|---|---|
| ☐ | 1 | Raspberry Pi 5 (2 GB oder 4 GB) | Pi 4 geht als Notlösung, siehe Abschnitt 10 |
| ☐ | 1 | Offizielles 27-W-Netzteil (USB-C) | |
| ☐ | 1 | Offizieller Active Cooler (Pi 5) | |
| ☐ | 1 | Stacking Header 2×20 | damit TPM und Kabel neben dem Kühler Platz haben |
| ☐ | 1 | microSD 32 GB | |
| ☐ | 1 | **Camera Module 3 NoIR _Wide_** | nicht „Standard“: die Wide stellt ab 5 cm scharf |
| ☐ | 1 | Pi-5-Kamerakabel „Standard–Mini“, **300 mm** | Pi 5 hat die schmale 22-Pin-Buchse; 200 mm reicht nicht bis zum Pi neben der Brille |
| ☐ | 1 | LetsTrust TPM | sitzt auf den Pins 17–26. Andere TPM-Module (z. B. Joy-IT RB-TPM) können unsere LED-Pins verdecken |
| ☐ | 1 | Infrarot-Filter **720 nm, 25 mm** (Langpass) | sperrt sichtbares Licht |
| ☐ | 1 | **Handy-VR-Brille** („VR Box“) | Linsen herausnehmbar, Frontklappe, abwischbares Polster |
| ☐ | 3 | **Vishay TSHG6200** (850 nm, 5 mm) | Infrarot links/rechts + 1 Ersatz; keine No-Name-LED ohne Datenblatt |
| ☐ | 1 | weiße LED 5 mm, **diffus** | aus dem LED-Sortiment |
| ☐ | 1 | rote LED 3 oder 5 mm | aus dem LED-Sortiment |
| ☐ | 5 | **BC337-40** (NPN-Transistor) | 3 + 2 Ersatz; **nicht** BS170: schaltet mit 3,3 V nicht sicher |
| ☐ | 4 | Widerstand **220 Ω** | je 2 parallel pro IR-LED |
| ☐ | 1 | Widerstand 220 Ω | weiße LED |
| ☐ | 4 | Widerstand **1 kΩ** | 3 × Basis, 1 × rote LED |
| ☐ | 1 | Steckbrett 400 | |
| ☐ | 1 | Dupont-Kabel-Set (F-F, M-M, F-M), **30 cm** | von den LEDs in der Brille zum Steckbrett |
| ☐ | 1 | schwarzer Moosgummi oder schwarzer Fotokarton | Ring als Filterhalter, Abschirmung |
| ☐ | 1 | Alkohol-Reinigungstücher | Polster zwischen Personen abwischen |
| ☐ | 1 | **Multimeter** (einfach) | Strom prüfen, Pflicht vor dem ersten Blick |
| ☐ | 1 | farbige Musterlinse ohne Stärke | erst für den Fälschungstest |

**Werkzeug:** Heißklebepistole mit Sticks, Cutter, Kabelbinder, kleiner Kreuzschraubendreher, schwarzer matter Lack oder schwarzes
Gewebeband (Gaffer), Schrumpfschlauch oder schwarzes Isolierband, Laptop mit SD-Kartenleser (sonst USB-Kartenleser).
**Aus dem Haushalt:** weißes Blatt und ein Blatt mit kleinem Text (Kalibrierung), Bücher oder Karton als Ständer.
**Aufstellung:** Die Brille steht in Augenhöhe auf dem Tisch (Bücher, Karton) und die Person beugt sich hinein; Pi und
Steckbrett liegen daneben. Das ist ruhiger und hygienischer als die Brille aufzusetzen.
**Nicht nötig:** Monitor, Tastatur, Micro-HDMI-Kabel, Bohrer, Lötkolben.

---

## 2. Pi vorbereiten

1. **Betriebssystem:** Mit dem *Raspberry Pi Imager* „Raspberry Pi OS (64-bit)“ auf die microSD schreiben
   (Bookworm oder das aktuelle Trixie, beides geht; `einrichten.sh` kümmert sich um das passende Python). Im Imager
   unter „Einstellungen“ Benutzer, **WLAN** und **SSH** einstellen. Dann braucht der Pi keinen Bildschirm.
2. **Kühler** auf den Pi 5 setzen (Klebepads auf die Chips, Federstifte einrasten, Lüfterkabel in die Buchse „FAN“).
3. **Stacking Header** auf die 40-Pin-Leiste stecken.
4. **TPM** auf den Stacking Header: die 2×5-Buchse der Platine auf **Pin 17–26** (die Platine zeigt zur Pi-Mitte).
   Vor dem Aufstecken mit dem LetsTrust-Datenblatt abgleichen.
5. **Kamerakabel:** schmales Ende in **CAM/DISP 0** am Pi, breites Ende an die Kamera. Verriegelung jeweils
   hochziehen, Kabel gerade einschieben, Verriegelung zudrücken. Die Kontaktseite richtet sich nach der offiziellen
   Kamera-Doku (Bild dort); verkehrt herum passiert nichts, die Kamera wird nur nicht erkannt.
6. Netzteil an, per SSH einloggen, dann:

```bash
sudo apt update && sudo apt full-upgrade -y && sudo apt install -y git
git clone https://github.com/hanoi96international-gif/Aequitas.git
cd Aequitas/forschung/iris-station && bash einrichten.sh
sudo reboot
```

7. `einrichten.sh` trägt das **TPM** in `/boot/firmware/config.txt` ein (`dtparam=spi=on`, `dtoverlay=tpm-slb9670`,
   laut pi3g-Doku; Sicherung als `config.txt.vor-iris`) und richtet open-iris ein (README). Nach dem Neustart:
   `cd Aequitas/forschung/iris-station && python3 -m station installation-pruefen --konfig station.json`
   muss bei TPM und Kamera „ok“ zeigen.
8. **Kamera prüfen:** `rpicam-hello --list-cameras` muss eine **imx708_wide_noir** zeigen. Die Liste der
   Sensormodi (Auflösung, Bilder je Sekunde) bitte notieren, wir brauchen sie in Schritt 6.

---

## 3. Schaltung (Steckbrett)

Prinzip: Jede LED hängt an **5 V**, ihr Strom wird durch einen **festen Widerstand** begrenzt. Ein **BC337** schaltet
sie gegen Masse. Der Pi gibt nur ein schwaches Steuersignal (3,3 V über 1 kΩ) auf die Basis.

**BC337, flache Seite zu dir, Beine nach unten: links C (Kollektor), Mitte B (Basis), rechts E (Emitter).**
Bitte am Datenblatt deines Bauteils gegenprüfen.

```
 5 V (Pin 2) ──┬────────────────┬────────────────┐
               │                │                │
          220Ω ║ 220Ω      220Ω ║ 220Ω         220Ω
          (parallel)       (parallel)            │
               │                │                │
            IR links         IR rechts         weiß
          (+ langes Bein) (+ langes Bein)  (+ langes Bein)
               │                │                │
               C                C                C
  Pin 11 ─1kΩ─ B  #1  Pin 13 ─1kΩ─ B #2  Pin 15 ─1kΩ─ B #3
               E                E                E
               │                │                │
 GND (Pin 6) ──┴────────────────┴────────────────┘

 Pin 16 ─1kΩ─ rote LED (+) ─ (−) ─ GND (Pin 14)
```

| Pi-Pin | GPIO | Aufgabe | Strom (ca.) |
|---|---|---|---|
| 2 | – | 5 V für die LED-Zweige | |
| 6, 14 | – | Masse (GND) | |
| 11 | GPIO17 | IR links | 30 mA |
| 13 | GPIO27 | IR rechts | 30 mA |
| 15 | GPIO22 | weiße LED (Blitz für den Pupillenreflex) | 8 mA |
| 16 | GPIO23 | rote LED (Blickpunkt), direkt am Pin | 1,3 mA |

Die Pins 11, 13, 15 und 16 liegen außerhalb der TPM-Platine. GPIO17/22/23/27 haben beim Start einen eingebauten
Pull-down: Beim Einschalten bleiben alle LEDs **aus**.

**Werte:** 220 Ω ‖ 220 Ω = 110 Ω. IR-Strom ≈ (5 V − 1,5 V LED − 0,2 V Transistor) / 110 Ω ≈ 30 mA.
Weiß ≈ (5 − 3,1 − 0,2) / 220 ≈ 8 mA. Rot ≈ (3,3 − 2,0) / 1000 ≈ 1,3 mA (absichtlich schwach).

LED-Polung: **langes Bein = Plus (Anode)**, flache Kante am Rand = Minus.

---

## 4. Strom messen (Pflicht, vor dem ersten Blick)

Noch **nicht** in die Brille einbauen, LEDs vom Auge weg zeigen lassen.

```bash
pinctrl set 17 op dh   # IR links an
pinctrl set 17 op dl   # IR links aus
pinctrl set 27 op dh   # IR rechts an  (aus: dl)
pinctrl set 22 op dh   # weiß an       (aus: dl)
pinctrl set 23 op dh   # rot an        (aus: dl)
```

1. IR links einschalten. Mit dem Multimeter (Gleichspannung, 20-V-Bereich) die Spannung **über dem Widerstandspaar**
   messen.
2. **Soll: 2,8 bis 3,6 V** (= 25–33 mA). Strom = gemessene Spannung ÷ 110 Ω.
3. **Über 4 V: sofort ausschalten**, Widerstände prüfen (falscher Wert, nur einer statt zwei, Kurzschluss).
4. Unter 1 V: Transistor falsch herum oder Basis nicht verbunden.
5. Dasselbe für IR rechts. Bei der weißen LED über ihrem 220-Ω-Widerstand: Soll ca. 1,5–2 V.
6. Ob die IR-LED leuchtet, siehst du mit der NoIR-Kamera (`rpicam-hello`) oder der Frontkamera vieler Handys.

---

## 5. VR-Brille umbauen

1. **Abstand messen:** vom Gesichtspolster (dort, wo das Auge sitzt) bis zur Ebene des Handyfachs. Sollwert **7–9 cm**.
   Notieren, wir brauchen ihn für den Fokus.
2. **Linsen herausnehmen.** Ist die Linsenplatte verstellbar (Augenabstand), die Halterung lassen und nur die Linsen
   entfernen.
3. **Innen schwärzen:** alle hellen oder glänzenden Flächen mit mattem Schwarz oder Gaffer abdecken. Spiegelungen sind
   der häufigste Grund für schlechte Bilder.
4. **Filter an die Kamera:** den 720-nm-Filter mittig vor die Kameralinse setzen, **2–3 mm Abstand**, die Linse darf
   ihn nicht berühren. Mit einem Ring aus schwarzem Karton oder Moosgummi rundum lichtdicht verkleben (Heißkleber nur
   am Rand, nie auf Glas oder Linse).
5. **Kamera ins Handyfach:** mittig vor **ein** Auge (wir nehmen immer das **rechte**), Linse genau auf die Mitte der
   ehemaligen Linsenöffnung. Mit Heißkleber an den Rändern der Platine fixieren. Sie darf sich nicht bewegen.
6. **LEDs um die Kamera** (innen, Blickrichtung Auge):
   - **IR links / IR rechts:** je ca. **3 cm** waagerecht neben der Kameralinse, leicht zur Augenmitte geneigt
     (ca. 20°). Um jede IR-LED ein **2 cm langes schwarzes Röhrchen** (Schrumpfschlauch oder gerolltes Isolierband):
     Ihr Licht darf **nur** aufs Auge fallen, nie direkt in die Kamera.
   - **Weiß:** ca. 1,5 cm **über** der Linse, aufs Auge gerichtet.
   - **Rot:** direkt **neben** der Linse (unter 1 cm). Auf diesen Punkt schaut die Person, dann liegt das Auge mittig.
7. **Kabel** (Kamerakabel und 4 LED-Paare mit Dupont-Kabeln verlängert) durch den Spalt des Handyfachs nach außen,
   mit Klebeband zugentlastet. Frontklappe schließen.
8. **Licht dicht?** Brille aufsetzen, LEDs aus, Raum hell: Im Kamerabild (`rpicam-hello -t 0`) muss es fast schwarz
   sein. Helle Stellen = Lichtspalt, abkleben.
9. **Hygiene:** Polster zwischen Personen mit Alkoholtuch abwischen. Schaumstoff-Polster, die das nicht vertragen,
   durch Kunstleder ersetzen.

---

## 6. Fokus und erstes Bild

Der Abstand ist fest, also stellen wir den Fokus **einmal fest** ein. Die Linsenposition wird in Dioptrien angegeben:
**1 ÷ Abstand in Metern**. Bei 8 cm also 1 ÷ 0,08 = **12,5**.

1. **Erst ohne Auge:** ein Blatt mit kleinem Text oder Lineal genau dorthin halten, wo sonst das Auge ist.
   ```bash
   for p in 10 11 12 12.5 13 14 15; do
     pinctrl set 17 op dh; pinctrl set 27 op dh
     rpicam-still -n -t 500 --autofocus-mode manual --lens-position $p -o fokus_$p.jpg
     pinctrl set 17 op dl; pinctrl set 27 op dl
   done
   ```
   Bilder auf den Laptop holen (`scp`), das schärfste suchen, seinen Wert notieren (**FOKUS**).
2. **Dann mit Auge:** Brille aufsetzen, auf den roten Punkt schauen.
   ```bash
   pinctrl set 23 op dh                       # Blickpunkt an
   pinctrl set 17 op dh; pinctrl set 27 op dh # IR an
   rpicam-still -n -t 1000 --autofocus-mode manual --lens-position FOKUS --shutter 5000 --gain 4 -o auge.jpg
   pinctrl set 17 op dl; pinctrl set 27 op dl; pinctrl set 23 op dl
   ```
   (`FOKUS` durch deinen Wert ersetzen. `--shutter 5000` = 5 ms Belichtung.)
3. **Prüfen im Bild:**
   - Iris-Durchmesser in Pixeln (in einem Bildprogramm messen): **Soll mindestens 200 px**, erwartet ca. 300 px.
   - Die Iris-Struktur ist scharf zu sehen, nicht nur ein grauer Ring.
   - Zwei kleine helle Glanzpunkte (Spiegelung der IR-LEDs), möglichst **in der Pupille**, nicht auf der Iris.
   - Kein Umgebungslicht, keine hellen Flecken von innen.
   - Ein feines **Gittermuster** ist bei dieser Kamera erwartet (Farbfilter des Sensors im Infrarot). Das kalibriert
     später die Software, kein Baufehler.
4. **Zu dunkel:** `--gain 8` oder `--shutter 8000`. **Zu verwackelt:** kürzere Belichtung, höhere Verstärkung.
5. Testbilder danach löschen: `rm -f auge*.jpg` (siehe Regel 2).

---

## 7. Lebendtest ausprobieren

**Pupillenreflex:** Video aufnehmen, nach 1 s blitzt die weiße LED kurz. Die Pupille muss sich nach ca. 0,2–0,3 s
sichtbar zusammenziehen und danach langsam wieder öffnen. Der 720-nm-Filter sperrt den Blitz selbst, das Bild wird
also nicht überstrahlt.

```bash
pinctrl set 23 op dh; pinctrl set 17 op dh; pinctrl set 27 op dh
( sleep 1; pinctrl set 22 op dh; sleep 0.2; pinctrl set 22 op dl ) &
rpicam-vid -n -t 3000 --autofocus-mode manual --lens-position FOKUS --framerate 50 -o reflex.h264
pinctrl set 17 op dl; pinctrl set 27 op dl; pinctrl set 23 op dl
```

Läuft der gewählte Modus nicht mit 50 Bildern je Sekunde, `--width`/`--height` auf einen kleineren Modus aus der
Liste von Schritt 2.8 setzen.

**Links/rechts (3D-Test):** je ein Bild nur mit IR links und nur mit IR rechts. Bei einem echten Auge wandern
Glanzpunkt und Schatten an Lid und Iris-Rand zwischen den beiden Bildern. Bei einem flachen Ausdruck tun sie das kaum.
Das wertet später die Software aus.

---

## 8. Abnahme (alles muss stimmen)

| ☐ | Prüfung | Soll |
|---|---|---|
| ☐ | `python3 -m station installation-pruefen --konfig station.json` | alles ok |
| ☐ | Kamera als `imx708_wide_noir` erkannt | ja |
| ☐ | Spannung über 110 Ω je IR-LED | 2,8–3,6 V |
| ☐ | Brille dicht (Bild bei LEDs aus fast schwarz) | ja |
| ☐ | Iris-Durchmesser im Bild | ≥ 200 px |
| ☐ | Iris-Struktur scharf, Glanzpunkte in der Pupille | ja |
| ☐ | Pupille zieht sich nach dem weißen Blitz zusammen | ja |
| ☐ | Testbilder gelöscht | ja |

---

## 9. Warum die Werte sicher und ausreichend sind (Rechnung)

**Augensicherheit (IEC 62471, freie Gruppe):** Grenzwert Infrarot an Hornhaut/Linse **100 W/m²** bei Dauerbelichtung
(über 1000 s). TSHG6200 laut Datenblatt typisch **180 mW/sr bei 100 mA**, bei 30 mA ca. 55 mW/sr. In 8 cm Abstand:
0,055 W/sr ÷ (0,08 m)² ≈ **8,6 W/m² je LED, ca. 17 W/m² mit beiden**. Das ist rund **6-fache Reserve, auch im
Dauerbetrieb**. Bei 7 cm wären es ca. 22 W/m², immer noch rund 4,5-fach. Eine Aufnahme dauert 1–3 s.

**Auflösung:** Camera Module 3 Wide: Brennweite 2,75 mm, Pixel 1,4 µm, 4608 × 2592. Iris 12 mm in 8 cm Abstand:
12 mm × 2,75 ÷ (80 − 2,75) ≈ 0,43 mm auf dem Sensor ≈ **305 px** (7 cm: ca. 350 px, 9 cm: ca. 270 px). Empfehlung
der Norm (ISO/IEC 29794-6): mindestens ca. 200 px.

**Licht:** Bei ca. 17 W/m² am Auge, f/2.2 und 5 ms Belichtung kommen nach Überschlag einige hundert Elektronen je
Pixel an. Das reicht für ein brauchbares Bild, Feinabstimmung über `--gain`.

---

## 10. Notlösung Raspberry Pi 4

Falls kein Pi 5 lieferbar ist: Pi 4 (2 oder 4 GB) geht. Dann **kein** Pi-5-Kabel (das Kabel aus der Kamera-Packung
passt), **kein** Active Cooler (stattdessen Kühlkörper oder Lüftergehäuse für den Pi 4). Das 27-W-Netzteil geht auch.
Die Auswertung ist etwa 2–3-mal langsamer (geschätzt, nicht gemessen). `pinctrl` gibt es auf aktuellem Raspberry Pi OS
auch für den Pi 4.

---

## 11. Fehlersuche

| Problem | Ursache / Abhilfe |
|---|---|
| Kamera nicht erkannt | Kabel verdreht oder nicht ganz drin, Verriegelung offen; anderer Anschluss (CAM/DISP 1) |
| `/dev/tpmrm0` fehlt | Zeilen in `config.txt` falsch/fehlen; TPM nicht auf Pin 17–26 |
| LED leuchtet nie | Polung (langes Bein an den Widerstand), Transistor verdreht, falscher Pin |
| LED leuchtet immer | Kollektor und Emitter vertauscht, oder Kurzschluss C–E: **sofort Strom messen** |
| Bild unscharf | Fokuswert neu bestimmen (Schritt 6.1); Filter berührt die Linse; Kamera wackelt |
| Helle Flecken im Bild | Lichtspalt oder glänzende Innenfläche: schwärzen; IR-LED ohne Röhrchen |
| Glanzpunkte auf der Iris statt in der Pupille | IR-LEDs etwas weiter nach außen oder flacher neigen |
| Bild zu dunkel | `--gain` erhöhen; prüfen, ob beide IR-LEDs leuchten |

---

## 12. Software

Die **Stations-Software** liegt in diesem Ordner, Bedienung in [README.md](README.md): Aufnahme mehrerer Bilder und Auswahl des schärfsten, Kalibrierung des
Sensor-Gittermusters, Qualitätsmaße (Schärfe, Iris-Durchmesser, Verdeckung), Lebendtest (Links/rechts-Vergleich,
Pupillenreflex) als eigene Umsetzung, Iris-Merkmal mit `open-iris` (MIT), Signatur mit dem TPM, Löschen des Bildes,
Aufteilen des Merkmals für die MPC-Betreiber, und ein Messprotokoll (Fehlerraten mit Testpersonen).

**Ehrliche Grenzen dieses Prototyps:**
- Wer die Station selbst manipuliert, kann Bilder einschleusen. TPM und Secure Boot erschweren das, verhindern es
  nicht. Der Schutz kommt von Zeugen beim Treffen und mehreren unabhängigen Betreibern.
- Gemusterte Kontaktlinsen erkennt erst ein trainiertes Modell. Die freien Modelle (CVRL, D-NetPAD) haben keine
  Lizenz und werden nicht übernommen.
- Hält das Gittermuster der Farbkamera die Messung nicht aus, ist Plan B eine Schwarzweiß-Kamera mit Global Shutter
  (z. B. OV9281 mit M12-Objektiv). Erst kaufen, wenn die Messung es zeigt.

## Quellen

- Raspberry Pi: Camera Module 3 (Produktbrief, Doku), Focus range Wide 5 cm–∞, Brennweite 2,75 mm, f/2.2, Pixel 1,4 µm.
- Vishay TSHG6200 Datenblatt (Dok. 81078); Vishay „Eye Safety“ (Dok. 81935).
- pi3g LetsTrust TPM Datenblatt HW 2.0 und Doku (Pins 17–26, SPI0 CE1, Overlay `tpm-slb9670`).
- IEC 62471 (photobiologische Sicherheit), ISO/IEC 29794-6 (Iris-Bildqualität).
