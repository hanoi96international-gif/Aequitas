# Iris-Brille (tragbar, nur USB)

**Forschung, Entwurf 1 – nichts davon ist gedruckt oder anprobiert.** Ziel: ein kleines Gerät, das man vor die Augen
hält und per USB an einen Laptop steckt (später ans Handy). Es ersetzt die Station mit Raspberry Pi für Tests mit
Freiwilligen. Software (Merkmal, Lebendtest, MPC-Abgleich): `../iris-station/`.

![außen](druck/vorschau_aussen.png)
![Gesichtsseite](druck/vorschau_gesicht.png)

## Kennzahlen (auf dem Papier)

| | |
|---|---|
| Größe | 150 × 64 × 72 mm (an den Schläfen 85 mm tief, folgt der Gesichtsrundung) |
| Gewicht Gehäuse | ca. 120 g (PA12, 117 cm³) + Elektronik ca. 40 g |
| Abstand Hornhaut – Objektiv | 45 mm (Augenmuschel/Polster hält ihn fest) |
| Iris im Bild | ca. **260 px** Durchmesser (Objektiv der Kamera, ~2,8 mm / 70°; Bildfeld ca. 59 × 37 mm) |
| Kameras | 1 je Auge, Global Shutter, Infrarot (Stufe 1: nur eine) |
| Licht je Auge | 2 IR-LEDs 850 nm (links/rechts, für den Glanz-Test), 1 rote Blickpunkt-LED, 1 weiße LED (Pupillenreflex) |
| Anschluss | USB: je Kamera ein Kabel + eins für die LED-Steuerung → kleiner USB-Verteiler |

Rechnung Iris-Größe: Brennweite f = 1,92 mm / tan 35° ≈ 2,74 mm; Bildfeldbreite = 3,84 mm · (45 − 2,74) / 2,74 ≈ 59 mm;
1280 px / 59 mm ≈ 21,6 px/mm; Iris 12 mm → ca. 260 px (Norm-Empfehlung grob ab 150–200 px).

## Teileliste Stufe 1 (eine Kamera, zum Testen)

Preise aus Suchergebnissen vom 29.11.2026, **vor der Bestellung im Shop prüfen**.

| Teil | Anz. | Wo | ca. |
|---|---|---|---|
| Arducam **B0332** USB-Kamera, OV9281 Global Shutter, M12-Objektiv **ohne IR-Filter** | 1 | [Welectron](https://www.welectron.com/Arducam-B0332-120fps-Global-Shutter-USB-Camera-Board_1) (laut Shop versandkostenfrei, Lieferzeit ~5 Wochen) oder [Antratek](https://www.antratek.de/arducam-100fps-global-shutter-usb-camera-board-1mp-ov9281-with-m12-lens) (2–3 Wochen) | 56,90 € / 59,49 € |
| **Waveshare RP2040-Zero** (LED-Steuerung, 23,5 × 18 mm) | 1 | [Welectron](https://www.welectron.com/Waveshare-20187-RP2040-Zero_1) oder [BerryBase mit Stiftleiste](https://www.berrybase.de/en/waveshare-rp2040-zero-dual-core-133mhz-2mb-flash-usb-c-gpio-pins-mcu-board-with-header) | 4,90 € / 5,90 € |
| IR-LED **Vishay TSHG6400** (850 nm, 5 mm) | 4 + 1 Ersatz | [DigiKey 751-1213-ND](https://www.digikey.de/en/products/detail/vishay-semiconductor-opto-division/TSHG6400/1681348) – **Lagerbestand prüfen**, Herstellerlieferzeit lang | je ~1,40 € |
| Transistor BC337-40, Widerstände 100 Ω (8), 1 kΩ (6), 560 Ω (2), 100 Ω (2), rote LED 3 mm (2), weiße LED 5 mm (2), Litze | – | aus dem bisherigen DigiKey-Warenkorb (Station) übernehmen | ~5 € |
| Schrauben M2 × 6 selbstschneidend (Kamera), M3 × 10 Senkkopf selbstschneidend (Deckel) | 8 / 4 | Baumarkt | ~4 € |
| Moosgummi/EVA-Schaum selbstklebend 3–5 mm (Gesichtspolster), doppelseitiges Klebeband | – | Baumarkt | ~5 € |
| USB-Verteiler (USB 2.0 reicht) | 1 | vorhandenen nehmen | – |
| **3D-Druck** Körper + Deckel, SLS/MJF PA12 schwarz | 1 | Datei hochladen, Angebot holen, z. B. [JLC3DP](https://jlc3dp.com) oder [Craftcloud](https://craftcloud3d.com) (vergleicht Anbieter) | **Angebot nötig** |

Stufe 2 (beide Augen): zweite B0332 + 4 Schrauben M2. Aus dem Stations-Warenkorb **nicht** nötig: Raspberry Pi 5,
Camera Module 3, IR-Filter, TPM, Netzteil, SD-Karte.

**Tipp:** Zuerst einen billigen Probedruck in PLA (Freund mit 3D-Drucker), Kamera und Gesicht anpassen, erst dann
den schönen Druck in PA12 bestellen.

## Schaltung (RP2040-Zero)

Alle LEDs über je einen BC337-40 (Basis 1 kΩ an den GPIO), Versorgung 5 V vom USB (Pin „5V“ des RP2040-Zero).

| GPIO | LED | Vorwiderstand an 5 V | Strom |
|---|---|---|---|
| GP0 / GP1 | IR links außen / links innen | je 2 × 100 Ω parallel | ~65 mA |
| GP2 / GP3 | IR rechts innen / rechts außen | je 2 × 100 Ω parallel | ~65 mA |
| GP4 | beide roten Blickpunkt-LEDs | je 560 Ω | ~5 mA |
| GP5 | beide weißen LEDs (Blitz 0,2 s) | je 100 Ω | ~18 mA |

Die Steuersoftware des RP2040-Zero schaltet jede LED nach spätestens 10 s von selbst aus (wie `station/licht.py`),
auch wenn der Laptop abstürzt oder das Kabel abgeht.

## Augensicherheit

Je Auge 2 IR-LEDs bei ~65 mA in ca. 55 mm Abstand zur Hornhaut. Strahlstärke laut Händlerangaben 45 mW/sr (Minimum
bei 100 mA) bis 105 mW/sr (höchste gefundene Angabe) → bei 65 mA 29–68 mW/sr je LED.
Bestrahlungsstärke an der Hornhaut: **ca. 19–45 W/m² je Auge**. Grenzwert für Dauerbelichtung (IEC 62471, Hornhaut,
über 1000 s): 100 W/m². Die LEDs sind höchstens 10 s an; für so kurze Zeiten liegt der Grenzwert weit höher.
Die Trennwand verhindert, dass Licht eines Auges ins andere fällt. **Vor dem ersten Einsatz den Strom messen** (wie
BAUANLEITUNG der Station, Abschnitt 9).

## Gehäuse

`gehaeuse.scad` (OpenSCAD, alle Maße als Parameter oben in der Datei), fertige Druckdateien in `druck/`.

**Vor dem Druck anpassen:**
- `LINSEN_HOEHE` an der gelieferten Kamera messen (Objektivfront über der Platine).
- `AUGENABSTAND` (63 mm Standard). Wer deutlich abweicht, sieht das Auge nicht mittig – bei ±10 mm noch im Bild.
- Die Platinenmaße (38 × 38 mm, Lochbild 34 × 34 mm) stammen aus dem Datenblatt; Lochpositionen nachmessen.

```
openscad -D 'teil="koerper"' -o druck/koerper.stl gehaeuse.scad
openscad -D 'teil="deckel"'  -o druck/deckel.stl  gehaeuse.scad
```

Aufbau von innen: Kameras sitzen auf Distanzen hinter einer Trennwand („Schott“), das Objektiv schaut durch ein Loch
nach vorn. LED-Halter sind auf die Hornhaut ausgerichtet, Beinchen gehen durch das Schott nach hinten. Der
RP2040-Zero klebt im Rahmen auf der Deckel-Innenseite zwischen den Kameras; alle Kabel gehen unten in der Mitte raus.

## Ehrlich offen

- Nichts gedruckt, nichts anprobiert; Brennweite des Objektivs aus dem Bildwinkel errechnet, nicht gemessen.
- Testsoftware für Laptop (USB-Kamera statt Pi-Kamera) und Steuersoftware für den RP2040-Zero fehlen noch.
- Am Handy fehlen Signatur-Chip in der Brille und Merkmalsberechnung in der App (siehe Gespräch 29.11.).
- Brillenträger: Brille abnehmen; Kontaktlinsen-Erkennung fehlt weiter.
