"""Bildqualitaet eines Standbilds. Nur wer alle Pruefungen besteht, geht weiter (fail-closed).

Schwellen sind VORLAEUFIG und werden mit der echten Station gemessen
(README, Abschnitt Messprotokoll). Sie werden nur verschaerft, wenn die Messung es zeigt,
nicht gelockert, damit ein Bild "durchkommt".

Messgroessen nach ISO/IEC 29794-6 (iso_werte): Graustufen-Ausnutzung, Kontrast
Iris-Pupille und Iris-Sklera, Rundheit der Pupille, Randabstand, Pupille/Iris. Sie
werden bei JEDER Aufnahme berechnet und protokolliert, sperren aber (noch) nicht: der
Normtext mit seinen Empfehlungen lag beim Bau nicht vor, und Schwellen ohne Messung
koennten echte Augen grundlos abweisen. Die Sollwerte kommen aus dem Vergleich mit
einem Referenzgeraet (messung.vergleichen, MESSPROTOKOLL Teil D). Gesperrt wird neu
nur, was schon begruendet ist: Iris-Durchmesser >= IRIS_MIN_PX (Bauanleitung, Abnahme).
Die Messgroessen folgen den Begriffen der Norm; die Formeln hier sind unsere eigenen
und nicht normgerecht kalibriert.
"""
from __future__ import annotations

from dataclasses import dataclass, field

import math

import numpy as np

from . import bild as b

HELL_MIN, HELL_MAX = 30.0, 200.0      # mittlere Helligkeit (8 Bit)
UEBERSTEUERT_MAX = 0.02               # Anteil Pixel >= 250 (Glanzpunkte sind klein)
PUPILLE_ZU_IRIS = (0.15, 0.75)        # natuerlicher Bereich des Verhaeltnisses
IRIS_MIN_PX = 200.0                   # Sollwert der Bauanleitung (Abnahme, Machbarkeitstest)
GLANZ_AB = 250                        # Glanzpunkte zaehlen fuer Kontrast und Graustufen nicht


@dataclass
class Ergebnis:
    ok: bool
    werte: dict = field(default_factory=dict)
    gruende: list = field(default_factory=list)
    pupille: b.Pupille | None = None


def pruefen(bild: np.ndarray, iris_px: float, min_schaerfe: float) -> Ergebnis:
    g = b.grau(bild)
    h, w = g.shape
    e = Ergebnis(ok=False)
    e.werte["iris_px"] = round(float(iris_px), 1)
    if not iris_px >= IRIS_MIN_PX:
        e.gruende.append(f"Iris {iris_px:.0f} px kleiner als {IRIS_MIN_PX:.0f} px (Sollwert)")
    hell = float(g.mean())
    ueber = float((g >= 250).mean())
    e.werte.update(hell=round(hell, 1), uebersteuert=round(ueber, 4))
    if not HELL_MIN <= hell <= HELL_MAX:
        e.gruende.append(f"Helligkeit {hell:.0f} ausserhalb {HELL_MIN:.0f}-{HELL_MAX:.0f}")
    if ueber > UEBERSTEUERT_MAX:
        e.gruende.append(f"{ueber:.1%} uebersteuert")
    p = b.pupille(g)
    e.pupille = p
    if p is None:
        e.gruende.append("keine Pupille gefunden")
        return e
    e.werte.update(pupille_px=round(p.breite, 1), mitte=[round(p.cx), round(p.cy)])
    if p.beruehrt_rand:
        e.gruende.append("Pupille beruehrt den Bildrand")
    rand = iris_px * 0.55
    if p.cx < rand or p.cy < rand or p.cx > w - rand or p.cy > h - rand:
        e.gruende.append("Iris nicht ganz im Bild (Auge nicht mittig)")
    verh = p.breite / iris_px
    e.werte["pupille_zu_iris"] = round(verh, 3)
    if not PUPILLE_ZU_IRIS[0] <= verh <= PUPILLE_ZU_IRIS[1]:
        e.gruende.append(f"Pupille/Iris {verh:.2f} unnatuerlich")
    # Schaerfe auf dem Iris-Ausschnitt in voller Aufloesung
    r = int(iris_px * 0.6)
    y0, y1 = max(0, int(p.cy) - r), min(h, int(p.cy) + r)
    x0, x1 = max(0, int(p.cx) - r), min(w, int(p.cx) + r)
    s = b.schaerfe(g[y0:y1, x0:x1]) if (y1 - y0 > 8 and x1 - x0 > 8) else 0.0
    e.werte["schaerfe"] = round(s, 2)
    if s < min_schaerfe:
        e.gruende.append(f"unscharf ({s:.1f} < {min_schaerfe:.1f})")
    e.werte["iso_29794_6"] = iso_werte(g, p, iris_px)
    e.ok = not e.gruende
    return e


def _ring(g: np.ndarray, cx: float, cy: float, r_innen: float, r_aussen: float) -> np.ndarray:
    """Grauwerte im Kreisring um (cx, cy), ohne Glanzpunkte. Nur der Ausschnitt um den
    Ring wird betrachtet (begrenzt den Aufwand auf das Auge)."""
    h, w = g.shape
    r = max(1.0, r_aussen)
    y0, y1 = max(0, int(cy - r)), min(h, int(cy + r) + 1)
    x0, x1 = max(0, int(cx - r)), min(w, int(cx + r) + 1)
    if y1 <= y0 or x1 <= x0:
        return np.empty(0, np.uint8)
    teil = g[y0:y1, x0:x1]
    yy, xx = np.mgrid[y0:y1, x0:x1]
    d2 = (xx - cx) ** 2 + (yy - cy) ** 2
    maske = (d2 >= r_innen ** 2) & (d2 <= r_aussen ** 2) & (teil < GLANZ_AB)
    return teil[maske]


def _michelson(hell: np.ndarray, dunkel: np.ndarray) -> float | None:
    """Kontrast aus den MEDIANEN: der weiche Rand eines Glanzpunkts (unter GLANZ_AB) hebt
    einen Mittelwert, den Median nicht."""
    if hell.size == 0 or dunkel.size == 0:
        return None
    a, c = float(np.median(hell)), float(np.median(dunkel))
    return round((a - c) / (a + c), 3) if a + c > 0 else None


def _bits(werte: np.ndarray) -> float | None:
    """Shannon-Entropie des Histogramms in Bit (8-Bit-Bild: hoechstens 8)."""
    if werte.size == 0:
        return None
    zahl = np.bincount(werte.ravel().astype(np.int64), minlength=256).astype(np.float64)
    p = zahl[zahl > 0] / werte.size
    return round(float(-(p * np.log2(p)).sum()), 3)


def iso_werte(g: np.ndarray, p: b.Pupille, iris_px: float) -> dict:
    """Messgroessen nach ISO/IEC 29794-6, aus Pupille und dem kalibrierten Iris-Durchmesser
    (Mitte = Pupillenmitte). None, wo ein Bereich leer ist (z. B. Auge am Bildrand).
    Hoeher ist besser bei allen ausser pupille_zu_iris (dort zaehlt der Bereich)."""
    h, w = g.shape
    r_p = max(1.0, p.breite / 2)
    r_i = max(r_p + 2, iris_px / 2)
    iris = _ring(g, p.cx, p.cy, 1.2 * r_p, 0.9 * r_i)
    pupille = _ring(g, p.cx, p.cy, 0.0, 0.8 * r_p)
    iris_aussen = _ring(g, p.cx, p.cy, 0.75 * r_i, 0.95 * r_i)
    sklera = _ring(g, p.cx, p.cy, 1.1 * r_i, 1.3 * r_i)
    rand = min(p.cx, p.cy, w - p.cx, h - p.cy) - r_i
    return {
        # Graustufen-Ausnutzung der Iris (Bit; die Norm nennt mindestens 6 Bit nutzbare Information)
        "graustufen_bits": _bits(iris),
        # Iris heller als die Pupille (Michelson, -1..1)
        "kontrast_iris_pupille": _michelson(iris, pupille),
        # Sklera/Haut heller als der Irisrand (Michelson, -1..1)
        "kontrast_iris_sklera": _michelson(sklera, iris_aussen),
        # Flaeche gegen Breite: 1 = rund; Lid oder schraeger Blick machen sie kleiner
        "pupille_rundheit": round(min(1.0, p.durchmesser / p.breite), 3) if p.breite > 0 else None,
        # Abstand des Irisrands zum Bildrand, in Iris-Radien (negativ = Iris ragt hinaus)
        "randabstand": round(rand / r_i, 3) if math.isfinite(rand) else None,
        "pupille_zu_iris": round(p.breite / iris_px, 3) if iris_px > 0 else None,
    }
