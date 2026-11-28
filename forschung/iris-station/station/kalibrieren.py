"""Kalibrierung mit einem Papier-Ziel (KEIN Auge): Farbgewinne und Fokus.

Farbgewinne: Der Farbsensor sieht 850 nm in den drei Kanaelen verschieden hell
(Gittermuster). Mit einem gleichmaessig beleuchteten weissen Blatt werden die
Gewinne fuer Rot und Blau so gesetzt, dass alle Kanaele gleich hell sind.
Fokus: Schaerfe des Blattes (Text/Lineal) ueber mehrere Linsenstellungen; die beste gewinnt.
"""
from __future__ import annotations

import numpy as np

from . import bild


def farb_gewinne_neu(bgr: np.ndarray, alt: tuple[float, float]) -> tuple[float, float]:
    """Neue (rot, blau)-Gewinne aus einem Bild [B, G, R] des weissen Blattes."""
    if bgr.ndim != 3 or bgr.shape[2] < 3:
        raise ValueError("Farbbild [B, G, R] erwartet")
    h, w = bgr.shape[:2]
    mitte = bgr[h // 4:3 * h // 4, w // 4:3 * w // 4, :3].astype(np.float64)
    bl, gr, ro = (float(mitte[:, :, i].mean()) for i in range(3))
    if min(bl, gr, ro) < 10 or max(bl, gr, ro) > 245:
        raise ValueError("Blatt zu dunkel oder uebersteuert: Belichtung anpassen")
    rot = min(8.0, max(0.1, alt[0] * gr / ro))
    blau = min(8.0, max(0.1, alt[1] * gr / bl))
    return round(rot, 3), round(blau, 3)


def bester_fokus(messungen: list[tuple[float, float]]) -> tuple[float, bool]:
    """(Linsenstellung, Schaerfe)-Paare -> (beste Stellung, am Rand der Suche?)."""
    if len(messungen) < 3:
        raise ValueError("mindestens drei Stellungen messen")
    m = sorted(messungen)
    i = int(np.argmax([s for _, s in m]))
    return m[i][0], i in (0, len(m) - 1)


def schaerfe_mitte(b: np.ndarray) -> float:
    g = bild.grau(b)
    h, w = g.shape
    return bild.schaerfe(g[h // 4:3 * h // 4, w // 4:3 * w // 4])
