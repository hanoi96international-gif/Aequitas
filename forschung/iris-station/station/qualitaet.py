"""Bildqualitaet eines Standbilds. Nur wer alle Pruefungen besteht, geht weiter (fail-closed).

Schwellen sind VORLAEUFIG und werden mit der echten Station gemessen
(README, Abschnitt Messprotokoll). Sie werden nur verschaerft, wenn die Messung es zeigt,
nicht gelockert, damit ein Bild "durchkommt".
"""
from __future__ import annotations

from dataclasses import dataclass, field

import numpy as np

from . import bild as b

HELL_MIN, HELL_MAX = 30.0, 200.0      # mittlere Helligkeit (8 Bit)
UEBERSTEUERT_MAX = 0.02               # Anteil Pixel >= 250 (Glanzpunkte sind klein)
PUPILLE_ZU_IRIS = (0.15, 0.75)        # natuerlicher Bereich des Verhaeltnisses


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
    e.ok = not e.gruende
    return e
