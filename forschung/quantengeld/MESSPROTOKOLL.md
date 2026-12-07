# Messprotokoll: Leitung prüfen (Weg C, Schritt A5)

Stand 07.12.2026. Für ein Labor, das prüfen will, ob seine Leitung für Aequitas-Token
reicht: ein Sender mit abgeschwächtem, gepulstem Laser und ein Empfänger mit
Einzelphotonen-Detektoren. Das Werkzeug `leitung_pruefen.py` rechnet aus den Rohdaten
die Werte für das Register der Leitungen (θ, frei, γ) und ob die Kette Token über
diese Leitung annähme. Es braucht Python 3.12 oder neuer und keine weiteren Pakete.

**Ehrlich:** Das Ergebnis ist eine Rechnung aus den Daten des Labors. In das Register
kommt eine Leitung nur durch die Prüfer (zwei Drittel, mindestens 5; `WEG_C.md` C2a)
und erst nach dem Stichtag für Weg C (`UEBERGANG.md` 10, C4).

## Was gemessen wird

| Messung | ergibt | wofür |
|---|---|---|
| 1. Kalibrierung | μ, mittlere Photonenzahl je Puls | Anteil der Mehrphotonen-Pulse (frei) |
| 2. Tomographie der vier Senderzustände | θ, Verkippung der Basen | wie leicht es ein Fälscher hat (λ(θ)) |
| 3. Testläufe | e (Fehler), γ (Anteil gemessener Pulse), Erkennungsrate je Zustand | Toleranz, γ im Register, ein Seitenkanal |

### 1. Kalibrierung

- Die Quelle ist ein gepulster Laser mit zufälliger Phase (zum Beispiel gain-switched).
  Ohne zufällige Phase gilt die Poisson-Rechnung für Mehrphotonen-Pulse nicht.
- Gemessen wird die mittlere optische Leistung vor dem Abschwächer mit einem
  kalibrierten Leistungsmesser, dazu ihre relative Unsicherheit.
- Dazu kommen die Dämpfung vom Messpunkt bis zum Ausgang des Senders (in dB, mit
  Unsicherheit), die Wellenlänge und die Pulsrate.
- Das Werkzeug rechnet μ = P · λ / (h · c · f) · 10^(−A/10). Dabei nimmt es die Leistung
  am oberen und die Dämpfung am unteren Ende der Unsicherheit.

### 2. Tomographie der vier Senderzustände

- Gemessen wird am Ausgang des Senders, vor der Strecke. Was danach kommt, kann ein
  Angreifer beeinflussen.
- Der Sender läuft dabei mit denselben Einstellungen wie im Betrieb (gleiches μ,
  gleiche Modulation).
- Jeder der vier Zustände (Basis 0 oder 1, Wert 0 oder 1) wird für sich in drei Achsen
  (x, y, z) gemessen.
- Gezählt wird je Einstellung, wie oft „plus“ und wie oft „minus“ herauskommt. Beide
  Ausgänge misst derselbe Detektor, zum Beispiel über einen drehbaren Analysator.
  Sonst verfälschen unterschiedliche Effizienzen die Zählung.
- Richtwert: mindestens 10⁶ Zählungen je Einstellung. Die Statistik trägt dann etwa
  0,4 Grad zu θ bei.
- Das Werkzeug rechnet mit dem Modell der Kette: zwei Basen, in jeder zwei Zustände,
  die zueinander orthogonal sind, und beide Basen gleich weit verkippt. Es misst daraus
  nur den größten Überlapp zwischen Zuständen verschiedener Basen und verlangt in jeder
  Basis einen Spurabstand von mindestens 0,8. Ob die vier Zustände dem Modell
  entsprechen, belegt das Labor gesondert (siehe unten).

### 3. Testläufe

1. Vor jedem Lauf zieht das Labor eine Saat (32 Byte Zufall). Veröffentlicht wird
   zunächst nur ihre SHA-256-Prüfsumme.
2. Der Sender setzt die Folge aus der Saat um. Basis und Wert von Puls i stehen in
   Bit 255 − 2m und 254 − 2m von SHA-256(`aequitas-leitungstest-v1|folge|` ‖ Saat ‖ j)
   mit j = i div 128 und m = i mod 128 (j als 8 Byte, big-endian; `sender_wert`).
   So geben im Betrieb die Validatoren Basen und Werte vor (`ANALYSE.md` 5c).
3. Der Empfänger misst jeden Puls in einer zufälligen Basis. Für jeden gemessenen Puls
   notiert er `[puls, basis, bit]`, aufsteigend nach Puls, wie in
   `aequitas-empfaenger-v1` (`WEG_C.md` C3).
4. Nach dem Lauf veröffentlicht das Labor zuerst die Prüfsumme der Empfängerdaten,
   danach die Saat.

Erlaubt sind bis zu 32 Läufe mit je höchstens 2²⁶ Pulsen und 10⁶ Messungen. Wirksam sind
oft kleinere Grenzen:

- Bei einem Anteil γ gemessener Pulse hat ein Lauf höchstens etwa 10⁶/γ Pulse, sonst hat
  er mehr als 10⁶ Messungen.
- Die Datei (siehe unten) fasst zusammen höchstens etwa 2,8 Mio. Messungen.

Richtwert: zusammen mindestens 10⁷ Pulse, verteilt auf verschiedene Zeiten, damit eine
Drift auffällt.

## Datei

Eine JSON-Datei, höchstens 32 MiB, mit genau diesen Feldern. Vor dem Parsen zählt das
Werkzeug `[`, `{` und `"` zusammen und weist mehr als 3 Mio. ab. Es liest die Datei
streng: keine fehlenden, zusätzlichen oder doppelten Felder, kein NaN, feste Grenzen
für jede Zahl und Liste. Für eine fremde Datei braucht es so höchstens etwa 650 MiB
Speicher und 35 s Rechenzeit (gemessen mit CPython 3.13).

```json
{
  "format": "aequitas-leitungstest-v1",
  "leitung": "leitung-beispiel-1",
  "rate_hz": 1000000,
  "kalibrierung": {"leistung_w": 1.17e-8, "leistung_unsicher": 0.03, "daempfung_db": 60.0,
                   "daempfung_unsicher_db": 0.3, "wellenlaenge_nm": 850.0},
  "tomographie": [
    {"basis": 0, "bit": 0, "x": [500210, 499790], "y": [499930, 500070], "z": [999000, 1000]},
    {"basis": 0, "bit": 1, "x": ["…"], "y": ["…"], "z": ["…"]},
    {"basis": 1, "bit": 0, "x": ["…"], "y": ["…"], "z": ["…"]},
    {"basis": 1, "bit": 1, "x": ["…"], "y": ["…"], "z": ["…"]}
  ],
  "laeufe": [
    {"saat": "<64 Hex-Zeichen, klein>", "n_puls": 4194304, "messungen": [[17, 0, 1], [40, 1, 1]]}
  ]
}
```

`leitung` ist der Name im Register: `leitung-` und 1 bis 48 Zeichen aus a–z, 0–9 und
`-`. Statt `"…"` stehen in einer echten Datei Zählungen.

## Aufruf

```
python3 -I forschung/quantengeld/leitung_pruefen.py MESSUNG.json
python3 -I forschung/quantengeld/leitung_pruefen.py MESSUNG.json --json
```

- Exit 0: angenommen (ein Sender, 1 von 1).
- Exit 1: abgelehnt, der Grund steht im Bericht.
- Exit 2: die Eingabe ist abgewiesen.
- Exit 3: Fehler im Werkzeug, nichts ist angenommen.

## Was das Werkzeug vorsichtig rechnet

| Größe | Schätzung | Vorsicht |
|---|---|---|
| θ | je Paar verschiedener Basen der Spurabstand D aus den Intervallen der Bloch-Komponenten; Überlapp ≤ √(1 − D²) (Fuchs und van de Graaf, auch für gemischte Zustände) | obere Schranke, alle 24 Intervalle zusammen mit 1 − 10⁻⁹ |
| μ | aus der Kalibrierung | Leistung oben, Dämpfung unten |
| e | Fehler bei gleicher Basis | obere Schranke (Chernoff, 10⁻⁹) |
| γ | gemessene Pulse durch alle Pulse | untere Schranke (Chernoff, 10⁻⁹); ins Register kommen davon 95 % |
| frei | Mehrphotonen-Pulse unter den gemeldeten, wie `s3_geraet.frei_anteil` | obere Schranke (Chernoff, je Token 5 · 10⁻¹⁰, für jede Pulszahl), mit γ des Registers und für den **kleinsten** Token, den die Kette über diese Leitung zuließe |
| k | `wiesner_kette.k_leitung` mit der kleinsten Toleranz, bei der eine echte Note höchstens mit 10⁻⁶ durchfällt | dieselbe Regel wie `s3_geraet.vorgabe` |

Die Schätzungen aus den Daten (θ, e, γ) halten zusammen mit mindestens 1 − 3 · 10⁻⁹.
frei hält für jeden einzelnen Token mit mindestens 1 − 5 · 10⁻¹⁰; der Anteil schwankt
von Token zu Token.

**Zu frei:** `s3_geraet.py` rechnet frei für die gewählte Prüfgröße. Auf derselben
Leitung kann ein Token aber eine kleinere Prüfgröße haben (eine kleinere Toleranz). Dort
schwankt der Anteil stärker, und es trägt nur die Rundung auf Sechzehntel in der Tabelle
der Kette. Darum rechnet dieses Werkzeug frei für die kleinste Prüfgröße k_min der
θ-Stufe, bei n = 2 k_min / γ Pulsen. Dort ist der Anteil am größten: Mit weniger Pulsen
hat die Meldung trotzdem 2 k_min Pulse, mit mehr schwankt er weniger. Bei so wenigen
Pulsen gibt es oft nur wenige Mehrphotonen-Pulse, und die einfache Form der
Chernoff-Schranke, exp(−δ²μ/3), gilt nur bis δ ≈ 1,8. Darüber nimmt
`wiesner_parameter.anteil_oben` die allgemeine Form exp(−μ h(δ)).

## Wann das Werkzeug ablehnt

Abgelehnt (Exit 1) wird, wenn:

1. keine Messung in der gleichen Basis wie gesendet vorliegt;
2. ein Zustand in den Testläufen nie gesendet wurde;
3. die Erkennungsrate vom gesendeten Zustand abhängt, ein Seitenkanal über die
   Intensität. Der Test vergleicht jedes Paar von Zuständen mit 4,5 σ: Die Schwelle ist
   4,5 · √(γ (1 − γ) (1/n_a + 1/n_b)) bei n_a und n_b gesendeten Pulsen, bei 10⁷ Pulsen
   und γ = 5 % etwa 1,8 % der Rate;
4. die beiden Zustände einer Basis kaum unterscheidbar sind (Spurabstand unter 0,8:
   falsch beschriftet oder ein Fehler über 10 %);
5. mehr Pulse gemessen wurden, als mit dem angegebenen μ überhaupt ankommen können
   (μ zu klein angegeben);
6. die Verkippung θ über 10 Grad liegt;
7. zu wenige Pulse ankommen (γ des Registers unter 1 ppm);
8. der Anteil frei über 25 % liegt;
9. keine Toleranz eine sichere Prüfgröße mit 2k ≤ 16.384 hat, bei der eine echte Note
   höchstens mit 10⁻⁶ durchfällt;
10. ein Token mehr Pulse bräuchte, als die Kette erlaubt (2²⁶ Pulse, 65.536 gemeldete).

## Was das Labor gesondert belegt

Das Werkzeug kann diese Punkte nicht aus den Daten prüfen:

- **Seitenkanäle** über Wellenlänge, Zeitpunkt, Phase und räumliche Mode je Zustand
  (Kent u. a. 2022, Tabelle VI, Annahmen A und G; `ANALYSE.md` 5c). Das Werkzeug prüft
  nur die Intensität.
- **Kleine Unterschiede der Erkennungsrate:** Ein Unterschied unter der Schwelle des
  Tests (Grund 3 oben) bleibt unentdeckt und geht nicht in k ein. Eine Mindestzahl von
  Pulsen verlangt das Werkzeug nicht.
- **Lage der vier Zustände:** Sie entsprechen dem Modell der Kette (Abschnitt 2), in
  jeder Basis orthogonal und beide Basen gleich weit verkippt. Dass vier beliebige
  Zustände mit demselben größten Überlapp einem Fälscher nicht mehr helfen, ist nicht
  bewiesen.
- **Zufällige Phase** der Quelle.
- **Gleiche Bedingungen:** Tomographie und Testläufe mit den Einstellungen des
  Betriebs, ohne Drift zwischen den Läufen.
- **Reihenfolge:** Die Saat war vor dem Lauf nicht bekannt. Das Werkzeug prüft die
  Prüfsummen nicht: Die Prüfer vergleichen SHA-256 der Saat und der Empfängerdaten mit
  den vorher veröffentlichten Werten (Abschnitt 3).

Die Rohdaten und die Belege gehören zum Antrag an die Prüfer. Jeder kann das Ergebnis
mit derselben Datei nachrechnen.
