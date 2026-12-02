# Iris-Station: Software

**Forschung, kein Teil der Kette.** Hardware und Aufbau: [BAUANLEITUNG.md](BAUANLEITUNG.md).
Hintergrund: `docs/ENTSCHEIDUNG_EINMALIGKEIT.md`.

Die Station nimmt ein Auge auf, prüft Qualität und Lebendigkeit, berechnet das Iris-Merkmal, zerlegt es in
verschlüsselte Anteile für mindestens drei unabhängige Betreiber und signiert das Ergebnis mit dem TPM.
**Kein Bild und kein Merkmal im Klartext verlässt die Station.**

## Ablauf einer Aufnahme

| Stufe | Was | Abbruch, wenn |
|---|---|---|
| 1 Eingaben | Sitzungs-Nonce (32–128 Hex), Auge, ≥ 3 Betreiber, TPM bereit | etwas fehlt; **noch kein Licht an** |
| 2 Qualität | 5 Standbilder mit beiden IR-LEDs, das schärfste gültige | Helligkeit, Übersteuerung, keine Pupille, Auge nicht mittig, Pupille/Iris unnatürlich, unscharf |
| 3 Glanz-Test | je ein Bild nur mit linker und nur mit rechter LED | keine punktförmige Spiegelung, Abstand passt nicht zur Hornhaut, Glanz hängt nicht von der LED ab |
| 4 Reflex-Test | 2 s Serie, weißer Blitz bei 0,6 s; je Bild nur der Pupillendurchmesser | < 10 % Verengung, Reaktionszeit nicht 0,1–0,7 s, unruhige Pupille, zu viele Bilder ohne Pupille |
| 5 Licht aus | alle LEDs aus, auch bei jedem Fehler | – |
| 6 Merkmal | 640×480-Ausschnitt → open-iris → Iris-Code + Maske; Bilder überschrieben | open-iris meldet Fehler, < 50 % der Iris gültig |
| 7 Anteile | additiv mod 2¹⁶, je Betreiber X25519 + ChaCha20-Poly1305, an Nonce und Betreiber gebunden | – |
| 8 Signatur | ECDSA P-256 im TPM über die kanonische Aufnahme | TPM antwortet nicht |

Die Aufnahme (JSON) enthält: Nonce, Auge, Zeit, Mess- und Prüfwerte, Form des Merkmals, die verschlüsselten
Anteile, den öffentlichen Stationsschlüssel und die Signatur.

## Module

| Datei | Inhalt |
|---|---|
| `station/grenzen.py` | alle festen Obergrenzen |
| `station/bild.py` | Grauwert, Weichzeichnen, Schärfe, Pupille, Glanzpunkte (nur numpy) |
| `station/qualitaet.py` | Qualitätsprüfung eines Standbilds |
| `station/lebend.py` | Glanz-Test (3D) und Pupillenreflex, eigene Umsetzung |
| `station/merkmal.py` | Ausschnitt, open-iris-Mantel, Hamming-Abstand |
| `station/teilen.py` | Anteile und Verschlüsselung je Betreiber |
| `station/abgleich.py` | MPC-Abgleich gegen Doppel-Identitäten (3 Betreiber, nur Treffer-Bit aufgedeckt), siehe [ABGLEICH.md](ABGLEICH.md) |
| `station/signatur.py` | TPM über tpm2-tools, Prüfung der Signatur |
| `station/licht.py` | LEDs mit Notaus (höchstens 10 s an) |
| `station/kamera.py` | picamera2, feste Belichtung, Fokus, Farbgewinne |
| `station/konfig.py` | Kalibrierwerte und Betreiber, streng geprüft |
| `station/kalibrieren.py` | Farbgewinne und Fokus mit Papier-Ziel |
| `station/ablauf.py` | der Ablauf oben |
| `station/messung.py` | Messprotokoll: Fehlerraten mit Testpersonen |
| `station/einrichtung.py` | Installationsprüfung, Betreiber-Schlüssel |
| `station/__main__.py` | Befehlszeile |
| `merkmal_dienst.py` | open-iris als Hilfsprozess (Python 3.11) |
| `pruefe_open_iris.py` | Mantel gegen das echte open-iris (CI: `.github/workflows/iris-station.yml`) |
| `einrichten.sh` | Einrichtung auf dem Pi |
| `execstack_entfernen.py` | löscht das Flag „ausführbarer Stack“ aus onnxruntime 1.16.3 (x86_64; neue glibc lädt es sonst nicht) |
| `MESSPROTOKOLL.md`, `EINWILLIGUNG_TESTPERSON.md` | Messung mit Testpersonen |

## Einrichten auf dem Pi

Nach Schritt 2 der Bauanleitung (Raspberry Pi OS 64-bit, Bookworm oder Trixie, Kamera und TPM gesteckt):

```bash
git clone https://github.com/hanoi96international-gif/Aequitas.git
cd Aequitas/forschung/iris-station
bash einrichten.sh
```

`einrichten.sh` ist wiederholbar und macht: Systempakete, TPM-Eintrag in `config.txt` (mit Sicherung), Gruppe `tss`,
**Python 3.11 nur für open-iris** (Bookworm hat es; auf Trixie über `uv`), eine eigene Umgebung `~/iris-venv` mit
open-iris 1.11.2, einmaliges Laden des Segmentierungsmodells (Netz nötig), `station.json` aus dem Beispiel, dann
Tests, open-iris-Prüfung und Installationsprüfung. Danach meist **ein Neustart** (TPM, Gruppe).

**Warum zwei Pythons?** open-iris pinnt alte Pakete (numpy 1.24.4, onnxruntime 1.16.3 ...), die es nur bis Python 3.11
gibt. Kamera (picamera2) und GPIO kommen aber als Systempakete für das System-Python (Trixie: 3.13). Deshalb läuft die
Station mit dem System-Python und ruft open-iris als **Hilfsprozess** (`merkmal_dienst.py`) in `~/iris-venv` auf. Das
Bild geht über eine Pipe, nie über die Platte. Für aarch64 gibt es alle Pakete fertig (nachgeprüft 28.11.2026).

```bash
python3 -m station installation-pruefen --konfig station.json   # nur lesend: was läuft, was fehlt
python3 -m station licht-test                                   # Schritt 4 der Bauanleitung, mit Multimeter
python3 -m station kalibrieren-farbe --konfig station.json      # weißes Blatt in die Brille, KEIN Auge
python3 -m station kalibrieren-fokus --konfig station.json      # Blatt mit Text, KEIN Auge
python3 -m station schluessel > station.pem                     # TPM-Schlüssel einrichten
```

Danach `iris_px` in `station.json` auf den gemessenen Iris-Durchmesser setzen (Abnahme in der Bauanleitung).

**Betreiber (mindestens 3, möglichst verschiedene Menschen):** Jeder erzeugt bei sich

```bash
python3 -m station betreiber-schluessel --geheim ~/aequitas-betreiber.geheim
```

und gibt nur die ausgegebene **öffentliche** Zeile (64 Hex) weiter; sie kommt als `{"name": ..., "pub_hex": ...}` in
`betreiber` von `station.json`. Die geheime Datei bleibt beim Betreiber und gehört nie auf die Station. Mit
`anteil-pruefen --datei aufnahme.json --geheim ... --station-pem station.pem` prüft ein Betreiber, dass die Aufnahme
von **dieser** Station signiert ist und er seinen Anteil lesen kann. Der Stationsschlüssel ist Pflicht: Sonst könnte
jeder eine selbst signierte Aufnahme mit Anteilen an echte Betreiber bauen (Befund der Sicherheitsprüfung in PR #704).

## Aufnehmen und prüfen

```bash
python3 -m station aufnehmen --konfig station.json --nonce <hex der Sitzung> --auge rechts --aus a.json
python3 -m station pruefen --datei a.json --station-pem station.pem
```

Die **Nonce** kommt von außen (z. B. die drand-Runde des Treffens). Sie bindet die Aufnahme und die Anteile an
diese eine Sitzung: Eine alte Aufnahme lässt sich nicht noch einmal einreichen.

**Betreiber-Schlüssel:** Jeder Betreiber erzeugt bei sich ein X25519-Schlüsselpaar und gibt nur den öffentlichen
Teil (64 Hex-Zeichen) weiter. Der geheime Teil bleibt beim Betreiber und gehört nie auf die Station.

## Messprotokoll (Fehlerraten)

Ablauf und Tabellen: [MESSPROTOKOLL.md](MESSPROTOKOLL.md). Nur mit **schriftlicher Einwilligung** jeder Testperson
([Vorlage](EINWILLIGUNG_TESTPERSON.md)). Gespeichert werden Merkmale (keine Bilder) unter einem
Pseudonym, Dateirechte 600, im angegebenen Ordner.

```bash
python3 -m station messen --konfig station.json --ordner mess/ --pseudonym p01 --auge rechts --nr 0 --einwilligung-liegt-vor
python3 -m station auswerten --ordner mess/
rm -rf mess/          # nach der Auswertung löschen
```

**Referenzgerät gegen Eigenbau** (MESSPROTOKOLL Teil D): Bilder eines gekauften Scanners (RAW 640 × 480 oder PGM P5)
einlesen und vergleichen; die Kriterien stehen vorher fest (`messung.GLEICHWERTIG`):

```bash
python3 -m station einlesen --ordner mess-referenz/ --pseudonym p01 --auge rechts --nr 0 --bild a.raw --iris-px 220 --einwilligung-liegt-vor
python3 -m station vergleichen --eigenbau mess/ --referenz mess-referenz/
```

Vorschlag: 20 Personen × 2 Augen × 5 Aufnahmen an 2 Tagen. Die Auswertung nennt Echt- und Fremd-Abstände,
FNMR/FMR je Schwelle und ehrlich, bis wohin die FMR belegt ist (Dreier-Regel: ohne Fehltreffer nur < 3/n).
Mit 40 Augen sind das ca. 19.500 Fremd-Vergleiche, also eine belegte FMR von etwa 1 zu 6.500, nicht mehr.
Die sehr kleinen Raten der Literatur (1 zu Millionen) lassen sich mit einer Station allein nicht nachweisen;
messbar sind hier vor allem **FNMR** (wird ein Mensch wiedererkannt?) und ob die Abstände so verteilt sind wie
bei Daugman (fremd um 0,45–0,5).

## Vorläufige Schwellen

Alle Schwellen in `qualitaet.py`, `lebend.py` und `merkmal.py` (`ZIEL_IRIS_PX`) sind **vorläufig**. Sie werden mit
der echten Station gemessen und dann **nur verschärft**, nie gelockert, damit Bilder „durchkommen“.

Seit 02.12.2026 sperrt `qualitaet.py` zusätzlich bei einem Iris-Durchmesser unter 200 px und berechnet bei jeder
Aufnahme Messgrößen nach ISO/IEC 29794-6 (Graustufen-Bit, Kontrast Iris–Pupille und Iris–Sklera als Median-Kontrast
ohne Glanzpunkte, Rundheit der Pupille, Randabstand; dazu die nutzbare Irisfläche aus open-iris). Sie stehen in der
signierten Aufnahme unter `qualitaet`, sperren aber erst, wenn die Referenzmessung (Teil D) die Sollwerte liefert.

## Ehrliche Grenzen

- **Gemusterte Kontaktlinsen** erkennt der Lebendtest nicht. Dafür braucht es ein trainiertes Modell; die freien
  Modelle (CVRL, D-NetPAD) haben keine Lizenz und werden nicht übernommen.
- **Manipulierte Station:** Wer Root auf dem Pi hat, kann Bilder einschleusen. TPM und Secure Boot erschweren das,
  verhindern es nicht. Schutz kommt von Zeugen beim Treffen und mehreren Betreibern.
- **Löschen im Speicher** ist in Python nur bestmöglich (Arrays werden überschrieben, Kopien im Kamera-Treiber
  oder in open-iris lassen sich nicht garantiert löschen).
- **Anteile n-aus-n:** Fällt ein Betreiber aus, ist ein Merkmal verloren. Für die Forschung gewollt; für den Betrieb
  wäre ein Schwellen-Verfahren (z. B. 2 aus 3) zu prüfen.
- Die Kamera ist ein **Farbsensor**; das Gittermuster im Infrarot wird über Farbgewinne ausgeglichen. Hält das in der
  Messung nicht, ist eine Schwarzweiß-Kamera mit Global Shutter Plan B.

## Tests (ohne Hardware)

```bash
pip install -r requirements-test.txt
python3 -I -m unittest discover -s tests -t .
# gegen das echte open-iris (Python 3.11):
pip install -r requirements-open-iris.txt && python3 pruefe_open_iris.py [--modell]
```

`pruefe_open_iris.py` ersetzt nur die Segmentierung (deren Modell aus dem Netz kommt) und prüft den Rest gegen das
echte open-iris: Form (2, 16, 256, 2), gleiches Auge Abstand ≈ 0, anderes Auge ≈ 0,48, Fehler von open-iris werden
zum Abbruch. Mit `--modell` zusätzlich das echte Modell über den Hilfsprozess.

Kamera, LEDs, TPM und open-iris sind in den Tests durch Attrappen ersetzt (`tests/synth.py`: künstliche Augen,
Ausdruck mit aufgedruckten Glanzpunkten, Attrappe ohne Reflex). Neben den Gutfällen prüfen die Tests die Angriffe:
Ausdruck, fehlender oder zu schneller Reflex, Bildschleife, ungültige oder wiederholte Nonce, fremder oder
umbenannter Betreiber, manipulierte Anteile und Aufnahmen, fremder Stationsschlüssel, TPM-Ausfall, Absturz mitten in
der Aufnahme (Licht muss aus sein), zu wenige Betreiber, angehängte Zeilenumbrüche.
