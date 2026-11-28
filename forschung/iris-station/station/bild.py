"""Bildverarbeitung nur mit numpy: Grauwert, Weichzeichnen, Schaerfe, Pupille, Glanzpunkte.

Alle Funktionen sind rein (kein Speichern, kein Netz). Eingaben werden auf Form
und Groesse geprueft; was nicht passt, wird abgewiesen.
"""
from __future__ import annotations

import math
from dataclasses import dataclass

import numpy as np

from . import grenzen


class BildFehler(ValueError):
    pass


def grau(bild: np.ndarray) -> np.ndarray:
    """Grauwertbild (float32, 0..255). Farbbilder: Mittel der Kanaele.

    Nach der Farbkalibrierung (ColourGains) sind die Kanaele im Infrarot gleich
    hell; das Mittel glaettet dann das Gittermuster des Farbsensors.
    """
    if not isinstance(bild, np.ndarray):
        raise BildFehler("kein Bild")
    if bild.ndim == 3 and bild.shape[2] in (3, 4):
        bild = bild[:, :, :3].astype(np.float32).mean(axis=2)
    elif bild.ndim != 2:
        raise BildFehler(f"unerwartete Form {bild.shape}")
    h, w = bild.shape
    if not (8 <= h <= grenzen.MAX_BILD_HOEHE and 8 <= w <= grenzen.MAX_BILD_BREITE):
        raise BildFehler(f"Bildgroesse {w}x{h} ausserhalb der Grenzen")
    return bild.astype(np.float32, copy=False)


def kasten(bild: np.ndarray, r: int) -> np.ndarray:
    """Kastenfilter (Mittel ueber (2r+1)^2) mit Integralbild, Rand gespiegelt."""
    if r <= 0:
        return bild.astype(np.float32, copy=True)
    p = np.pad(bild.astype(np.float64), r + 1, mode="reflect")
    s = p.cumsum(0).cumsum(1)
    k = 2 * r + 1
    h, w = bild.shape
    a = s[k:k + h, k:k + w] - s[0:h, k:k + w] - s[k:k + h, 0:w] + s[0:h, 0:w]
    return (a / (k * k)).astype(np.float32)


def verkleinern(bild: np.ndarray, k: int) -> np.ndarray:
    """Blockmittel k x k (schneidet den Rest ab)."""
    if k <= 1:
        return bild
    h, w = bild.shape
    h2, w2 = h // k, w // k
    return bild[:h2 * k, :w2 * k].reshape(h2, k, w2, k).mean(axis=(1, 3)).astype(np.float32)


def skalieren(bild: np.ndarray, breite: int, hoehe: int) -> np.ndarray:
    """Bilineare Skalierung auf breite x hoehe."""
    h, w = bild.shape
    ys = (np.arange(hoehe) + 0.5) * (h / hoehe) - 0.5
    xs = (np.arange(breite) + 0.5) * (w / breite) - 0.5
    ys = np.clip(ys, 0, h - 1)
    xs = np.clip(xs, 0, w - 1)
    y0 = np.floor(ys).astype(int)
    x0 = np.floor(xs).astype(int)
    y1 = np.minimum(y0 + 1, h - 1)
    x1 = np.minimum(x0 + 1, w - 1)
    fy = (ys - y0)[:, None]
    fx = (xs - x0)[None, :]
    b = bild.astype(np.float32)
    oben = b[y0][:, x0] * (1 - fx) + b[y0][:, x1] * fx
    unten = b[y1][:, x0] * (1 - fx) + b[y1][:, x1] * fx
    return (oben * (1 - fy) + unten * fy).astype(np.float32)


def schaerfe(bild: np.ndarray) -> float:
    """Varianz des Laplace-Bildes, durch die Helligkeit geteilt (belichtungsunabhaengiger)."""
    b = bild.astype(np.float32)
    lap = (-4 * b[1:-1, 1:-1] + b[:-2, 1:-1] + b[2:, 1:-1] + b[1:-1, :-2] + b[1:-1, 2:])
    m = float(b.mean())
    return float(lap.var() / ((m + 1.0) ** 2) * 1e4)


@dataclass(frozen=True)
class Pupille:
    cx: float            # Mittelpunkt (Pixel im Originalbild)
    cy: float
    breite: float        # waagerechte Ausdehnung (robust gegen Lider)
    durchmesser: float   # aus der Flaeche mit gefuellten Loechern (Glanzpunkte), fuer den Reflex
    beruehrt_rand: bool


def _region(maske: np.ndarray, sy: int, sx: int, max_pixel: int) -> list[tuple[int, int]] | None:
    """4-Nachbarschaft ab (sy, sx). None, wenn die Region die Grenze sprengt."""
    h, w = maske.shape
    if not maske[sy, sx]:
        return []
    gesehen = np.zeros_like(maske, dtype=bool)
    gesehen[sy, sx] = True
    stapel = [(sy, sx)]
    punkte = []
    while stapel:
        y, x = stapel.pop()
        punkte.append((y, x))
        if len(punkte) > max_pixel:
            return None
        for ny, nx in ((y - 1, x), (y + 1, x), (y, x - 1), (y, x + 1)):
            if 0 <= ny < h and 0 <= nx < w and maske[ny, nx] and not gesehen[ny, nx]:
                gesehen[ny, nx] = True
                stapel.append((ny, nx))
    return punkte


def pupille(bild: np.ndarray, ziel_breite: int = 480) -> Pupille | None:
    """Findet die Pupille als dunkelste zusammenhaengende Flaeche nahe der Bildmitte.

    Im Infrarot ist die Pupille fast schwarz. Start ist das Minimum des
    weichgezeichneten Bildes im mittleren Bereich; von dort waechst die Region
    bis zu einer Schwelle zwischen Pupille und Median.
    """
    g = grau(bild)
    h, w = g.shape
    k = max(1, math.ceil(w / ziel_breite))
    kl = verkleinern(g, k)
    hk, wk = kl.shape
    weich = kasten(kl, 2)
    ry, rx = hk // 6, wk // 6
    mitte = weich[ry:hk - ry, rx:wk - rx]
    iy, ix = np.unravel_index(int(np.argmin(mitte)), mitte.shape)
    sy, sx = iy + ry, ix + rx
    tief = float(weich[sy, sx])
    median = float(np.median(kl))
    if median - tief < 25:          # kein deutlicher dunkler Fleck
        return None
    schwelle = tief + 0.35 * (median - tief)
    maske = weich < schwelle
    punkte = _region(maske, sy, sx, max_pixel=(hk * wk) // 4)
    if not punkte or len(punkte) < 12:
        return None
    ys = np.array([p[0] for p in punkte])
    xs = np.array([p[1] for p in punkte])
    rand = bool(ys.min() == 0 or xs.min() == 0 or ys.max() == hk - 1 or xs.max() == wk - 1)
    # Loecher (Glanzpunkte) fuellen: je Zeile von links bis rechts zaehlen
    flaeche = 0
    for y in np.unique(ys):
        zx = xs[ys == y]
        flaeche += int(zx.max() - zx.min() + 1)
    breite = float(xs.max() - xs.min() + 1) * k
    durchmesser = 2.0 * math.sqrt(flaeche / math.pi) * k
    return Pupille(cx=(float(xs.mean()) + 0.5) * k, cy=(float(ys.mean()) + 0.5) * k,
                   breite=breite, durchmesser=durchmesser, beruehrt_rand=rand)


@dataclass(frozen=True)
class Glanz:
    x: float
    y: float
    hell: float


def glanzpunkt(bild: np.ndarray, cx: float, cy: float, radius: float) -> Glanz | None:
    """Hellster kleiner Fleck im Kreis (cx, cy, radius): Spiegelung einer LED auf der Hornhaut."""
    g = grau(bild)
    h, w = g.shape
    x0, x1 = max(0, int(cx - radius)), min(w, int(cx + radius) + 1)
    y0, y1 = max(0, int(cy - radius)), min(h, int(cy + radius) + 1)
    if x1 - x0 < 3 or y1 - y0 < 3:
        return None
    aus = kasten(g[y0:y1, x0:x1], 1)
    yy, xx = np.mgrid[y0:y1, x0:x1]
    aus = np.where((yy - cy) ** 2 + (xx - cx) ** 2 <= radius ** 2, aus, -1.0)
    iy, ix = np.unravel_index(int(np.argmax(aus)), aus.shape)
    spitze = float(aus[iy, ix])
    if spitze <= 0:
        return None
    maske = aus >= 0.8 * spitze
    punkte = _region(maske, iy, ix, max_pixel=max(64, int(radius * radius * 0.05)))
    if not punkte:
        return None   # zu grosse helle Flaeche: keine punktfoermige Spiegelung
    ys = np.array([p[0] for p in punkte]) + y0
    xs = np.array([p[1] for p in punkte]) + x0
    return Glanz(x=float(xs.mean()), y=float(ys.mean()), hell=spitze)


def helligkeit_bei(bild: np.ndarray, x: float, y: float, r: int = 2) -> float:
    g = grau(bild)
    h, w = g.shape
    xi, yi = int(round(x)), int(round(y))
    return float(g[max(0, yi - r):min(h, yi + r + 1), max(0, xi - r):min(w, xi + r + 1)].mean())
