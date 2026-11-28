# MPC-Abgleich: Doppel-Identitäten finden, ohne dass jemand ein Merkmal sieht

**Forschungsprototyp, kein Teil der Kette.** Code: `station/abgleich.py`, Tests: `tests/test_abgleich.py`,
Messung: `bench_abgleich.py`. Stand 28.11.2026.

## Was es kann

Drei unabhängige Betreiber halten je **zwei von drei Zufallsanteilen** jedes gespeicherten Iris-Merkmals. Eine neue
Aufnahme wird gegen alle gespeicherten abgeglichen. Am Ende wird **nur ein Bit je Eintrag** aufgedeckt:
„dasselbe Auge ja/nein“. Kein Abstand, kein Merkmal, kein Bild.

Die Regel ist dieselbe wie im Klartext (`merkmal.hamming`): Treffer, wenn bei irgendeiner von 31 Drehungen
weniger als 37,5 % der gemeinsam gültigen Bits verschieden sind. Die Tests prüfen, dass MPC und Klartext immer
dasselbe Ergebnis liefern, auch knapp an der Schwelle (HD 0,349 → Treffer, 0,377 → kein Treffer).

## Wie es rechnet

| Schritt | Was | Netz |
|---|---|---|
| Kodierung | je Bit `x = +1/−1/0` (Code 0/1/verdeckt), `m = 1/0`; gespeichert `(4x, −m)`, Anfrage `(y, n)` | – |
| | Skalarprodukt `z = 4·(x·y) − (m·n)`; **z > 0 ⇔ HD < 3/8** | |
| Teilen | `v = s0 + s1 + s2 mod 2³²`, Betreiber i hält `(s_i, s_i+1)` (replizierte Anteile) | Station → Betreiber |
| Skalarprodukt | jeder Betreiber lokal, Ergebnis ist ein additiver Anteil von z | **keins** |
| Vergleich z > 0 | z mit Zufallszahl r maskiert öffnen (c = z + r ist reiner Zufall), dann Vorzeichen von (c − 1) − r über einen Subtraktions-Schaltkreis auf geteilten Bits von r | 32 Runden |
| ODER über Drehungen | Baum aus UND-Gattern | 5 Runden |
| Aufdecken | nur das Endbit je Eintrag | 1 Runde |

Eigene Umsetzung der Idee aus dem Worldcoin/TACEO-Paper (arXiv 2405.04463); kein fremder Code, keine neue
Abhängigkeit (nur numpy).

## Sicherheitsmodell – ehrlich

| | |
|---|---|
| **Ein Betreiber allein** | sieht nur gleichverteilten Zufall (Test: Anteile und geöffnete Werte gleichverteilt, auch für z = 0) |
| **Zwei Betreiber zusammen** | können ein Merkmal **rekonstruieren** (Test dokumentiert das). Es braucht eine ehrliche Mehrheit – wie bei Worldcoin. Die Betreiber müssen also wirklich unabhängig sein (verschiedene Träger, Länder, Rechenzentren). |
| **Betrug durch einen Betreiber** | wird **nicht erkannt** (Modell „semi-honest“). Er könnte ein falsches Ergebnis erzwingen, aber kein Merkmal lernen. Schutz dagegen ist ein eigener Schritt (unten). |
| **Vorbereitung** | Zufallsmasken und Beaver-Tripel kommen hier von einem „Dealer“, der mit keinem Betreiber zusammenarbeiten darf. In einer Produktversion erzeugen die drei Betreiber das gemeinsam ohne Dealer. |
| **Was trotzdem jeder lernt** | das Treffer-Bit (das ist der Zweck) und die Zahl der Einträge |

**Datenschutz:** Auch Anteile bleiben personenbezogene Daten (Einschätzung u. a. des BayLDA zu Worldcoin). MPC
senkt das Risiko stark, ersetzt aber weder Rechtsgrundlage noch DSFA. Löschen (Widerruf) ist einfach: alle drei
Betreiber löschen die Zeile – danach ist das Merkmal nirgends mehr vorhanden.

## Messung (dieser Rechner: 4 CPU-Kerne, ohne Grafikkarte)

Volle Merkmalsgröße wie open-iris (2×16×256×2 Bits → Vektor 32 768), 31 Drehungen:

| Einträge | Skalarprodukte je Betreiber | Vergleich + ODER (alle 3) | Netz je Abfrage (gesamt) |
|---|---|---|---|
| 1 000 | 1,3 s | 0,04 s | 2,2 MB |
| 5 000 | 9,1 s | 0,19 s | 11 MB |

- **Engpass sind die Skalarprodukte** (~1,3–1,8 ms je Eintrag und Betreiber auf 4 Kernen). Der Vergleich ist billig.
- Netz und Runden hängen **nicht** von der Merkmalslänge ab, nur von der Zahl der Einträge (~2,2 KB je Eintrag, 38 Runden).
- **Speicher:** 256 KiB je Eintrag und Betreiber (32-Bit-Anteile).

Hochgerechnet, linear, gleiche CPU:

| Einträge | Rechnen je Abfrage | Netz | Speicher je Betreiber |
|---|---|---|---|
| 100 000 (Uni, Jobcenter-Bezirk) | ~2–3 min | 0,2 GB | 26 GB |
| 1 000 000 | ~25–30 min | 2,2 GB | 262 GB |

Für Behörden-Größen (Millionen) braucht es die Schritte unten; mit dieser Fassung sind es **Tausende bis
Hunderttausende**.

## Nächste Schritte (in dieser Reihenfolge)

1. **16-Bit-Anteile:** Code- und Masken-Produkt getrennt in Z_2¹⁶ (passen dort hinein), erst für den Vergleich auf
   32 Bit heben. Halbiert den Speicher, rechnet etwa dreimal schneller (3 statt 10 Teilprodukte).
2. **Grafikkarte:** Die Skalarprodukte sind reine Matrixmultiplikation; so skaliert Worldcoin auf Millionen.
3. **Echtes Netz:** drei Prozesse/Rechner mit TLS, Grenzen für Nachrichtengröße und Wartezeit, fail-closed.
4. **Ohne Dealer:** Masken und Tripel gemeinsam erzeugen (z. B. replizierte Zufallsbits, Beaver-Tripel per
   OT/Replikation).
5. **Gegen Betrug (malicious):** Prüfsummen über die Anteile (z. B. SPDZ-artige MACs) oder Gegenrechnung.
6. **Station umstellen:** Die Station teilt heute Bits additiv mod 2¹⁶ (n-von-n). Für diesen Abgleich muss sie die
   kodierten Vektoren `(4x, −m)` replizierend teilen. Erst umstellen, wenn Betreiber-Software existiert.
7. **Schnittstelle für Behörden:** Einfügen/Identifizieren wie MOSIP ABIS (Warteschlange, JSON), damit es an
   bestehende Systeme passt.

## Ausführen

```
python3 -I -m unittest discover -s tests -t . -p 'test_abgleich.py'
python3 bench_abgleich.py --anzahl 1000
```
