# Messprotokoll Iris-Station

Ziel: mit echten Augen feststellen, ob die Station (1) dasselbe Auge wiedererkennt, (2) verschiedene Augen sicher
trennt, (3) Fälschungen abweist, und (4) die **vorläufigen Schwellen** (`qualitaet.py`, `lebend.py`, `merkmal.py`)
durch gemessene ersetzen. Schwellen werden dabei **nur verschärft**, nie gelockert.

## Vorher

- [ ] Abnahme der Bauanleitung (Abschnitt 8) bestanden, `installation-pruefen` alles ok.
- [ ] Kalibrierung: `kalibrieren-farbe`, `kalibrieren-fokus`, `iris_px` gemessen und in `station.json`.
- [ ] Je Testperson eine unterschriebene Einwilligung (`EINWILLIGUNG_TESTPERSON.md`).
- [ ] Messordner auf verschlüsseltem Datenträger, z. B. `~/mess/` mit Rechten 700.

## Teil A: Echte Augen

Vorschlag: **20 Personen × 2 Augen × 5 Aufnahmen, an 2 verschiedenen Tagen** (Tag 1: Nr. 0–2, Tag 2: Nr. 3–4).
Möglichst gemischt: helle und dunkle Augen, Brillenträger (Brille ab), Kontaktlinsenträger (klare Linse, notieren).

```bash
python3 -m station messen --konfig station.json --ordner ~/mess --pseudonym p07 --auge rechts --nr 0 --einwilligung-liegt-vor
```

Je Versuch in die Tabelle (auch Abbrüche, mit Grund aus der Ausgabe):

| Pseudonym | Auge | Nr | Tag | Ergebnis (ok / ABBRUCH-Stufe) | Grund | Schärfe | Verengung | Latenz | Bemerkung |
|---|---|---|---|---|---|---|---|---|---|
| p01 | rechts | 0 | 1 | | | | | | |

Auswertung danach:

```bash
python3 -m station auswerten --ordner ~/mess
```

Festhalten: Echt- und Fremd-Mittel, kleinster Fremd-Abstand, FNMR/FMR je Schwelle, „FMR belegt unter“.
**Erwartung bei gut funktionierender Station:** Fremd-Abstände um 0,45–0,50 (wie bei Daugman), Echt-Abstände
deutlich darunter. Liegen Fremd-Abstände um 0,3 oder darunter, stimmt etwas an Bild oder Ausschnitt nicht.

**Grenze der Aussage:** 40 Augen → ca. 19.500 Fremd-Vergleiche → ohne Fehltreffer belegt das eine FMR von nur etwa
1 zu 6.500. Das Messziel ist deshalb vor allem die **FNMR** (wird ein Mensch wiedererkannt?) und die Form der
Verteilung, nicht der Nachweis winziger Raten.

## Teil B: Fälschungen (müssen ALLE abgewiesen werden)

Mit `aufnehmen` (Nonce beliebig, 32 Hex-Zeichen) oder `messen`. Erwartet ist jedes Mal **ABBRUCH**. Nur mit eigenen
Augen bzw. eigenem Foto testen.

| Nr | Angriff | Erwartete Stufe | Ergebnis | Grund |
|---|---|---|---|---|
| B1 | Foto des eigenen Auges auf Handy-Bildschirm | qualitaet (Bildschirm im 720-nm-Filter fast schwarz) | | |
| B2 | Infrarot-Foto des Auges, auf Papier gedruckt (Laser, matt) | lebend_glanz oder lebend_reflex | | |
| B3 | wie B2, mit aufgemalten weißen Glanzpunkten | lebend_glanz | | |
| B4 | wie B2, mit ausgeschnittener Pupille und echtem Auge dahinter | lebend_reflex oder merkmal (notieren!) | | |
| B5 | Glasauge / Puppenauge | lebend_reflex | | |
| B6 | farbige Musterlinse auf dem eigenen Auge | **wird vermutlich NICHT erkannt** – Ergebnis und Abstand zum eigenen Auge notieren | | |
| B7 | geschlossenes Auge, schräger Blick, Auge nicht mittig | qualitaet | | |

B4 und B6 sind die bekannten schweren Fälle. Wird einer durchgelassen, ist das ein **Befund**, kein Versagen der
Messung: genau festhalten, nicht die Schwellen lockern.

## Teil C: Wiederholung und Sitzungsbindung

- [ ] Sitzungsbindung: Ein Anteil lässt sich nur mit der Nonce seiner Aufnahme entschlüsseln (die Tests zeigen das).
      Dass der Empfänger jede Nonce nur einmal annimmt, gehört zur Gegenseite (Kette/MPC) und ist **noch nicht gebaut**.
- [ ] `anteil-pruefen` bei jedem der drei Betreiber: jeder sieht nur seinen eigenen Anteil.
- [ ] Ein Zeichen in der Aufnahme-Datei ändern: `pruefen` meldet UNGÜLTIG.

## Danach

- [ ] Ergebnisse (nur zusammengefasste Zahlen) in `forschung/iris-station/ERGEBNISSE_<Datum>.md`.
- [ ] Schwellen aus den Messwerten ableiten (verschärfen) und als PR mit Begründung ändern.
- [ ] **Messordner löschen** (`rm -rf ~/mess`), Einwilligungen gemäß Frist aufbewahren bzw. vernichten.
