"""Lebendtest: Hornhaut-Spiegelung (3D) und Pupillenreflex. Eigene Umsetzung.

Glanz-Test (Idee wie OSPAD-3D, Code eigen): Je eine IR-LED links bzw. rechts.
Die gewoelbte Hornhaut (Radius ~7,8 mm) spiegelt jede LED als kleinen Punkt
nahe der Pupillenmitte; die beiden Punkte liegen einige Prozent des
Iris-Durchmessers waagerecht auseinander, und im Bild der linken LED ist an der
Stelle der rechten nichts. Ein Ausdruck mit aufgedruckten Glanzpunkten zeigt
beide Punkte in beiden Bildern; eine flache, glaenzende Flaeche spiegelt weit
ausserhalb der Iris oder flaechig.

Reflex-Test: Nach einem kurzen weissen Blitz zieht sich die Pupille nach
~0,2-0,5 s um mehr als 10 % zusammen. Ausdruck, Attrappe und Glasauge tun das nicht.

Alle Schwellen sind VORLAEUFIG (Messprotokoll). Die gemusterte Kontaktlinse
erkennt dieser Test NICHT; dafuer braucht es ein trainiertes Modell.
"""
from __future__ import annotations

from dataclasses import dataclass, field

import numpy as np

from . import bild as b

# Glanz-Test
GLANZ_MIN_HELL = 180.0           # Spiegelung ist fast weiss
GLANZ_ABSTAND = (0.04, 0.35)     # waagerechter Abstand / Iris-Durchmesser
GLANZ_FREMD_MAX = 0.5            # Helligkeit an der Stelle der anderen LED / eigene Spitze
# Reflex-Test
REFLEX_MIN = 0.10                # mindestens 10 % Verengung
LATENZ_S = (0.10, 0.70)          # physiologisch: ~0,2-0,5 s
BASIS_SCHWANKUNG_MAX = 0.08      # ruhige Pupille vor dem Blitz
MIN_BASIS_BILDER = 5
FEHLEND_MAX = 0.20               # hoechstens 20 % Bilder ohne Pupille


@dataclass
class Ergebnis:
    ok: bool
    werte: dict = field(default_factory=dict)
    gruende: list = field(default_factory=list)


def glanz_test(bild_links: np.ndarray, bild_rechts: np.ndarray, cx: float, cy: float,
               iris_px: float) -> Ergebnis:
    e = Ergebnis(ok=False)
    r = iris_px / 2
    gl = b.glanzpunkt(bild_links, cx, cy, r)
    gr = b.glanzpunkt(bild_rechts, cx, cy, r)
    if gl is None or gr is None:
        e.gruende.append("keine punktfoermige Spiegelung gefunden")
        return e
    e.werte.update(hell_links=round(gl.hell), hell_rechts=round(gr.hell))
    if gl.hell < GLANZ_MIN_HELL or gr.hell < GLANZ_MIN_HELL:
        e.gruende.append("Spiegelung zu schwach (keine glaenzende Hornhaut)")
    dx, dy = gl.x - gr.x, gl.y - gr.y
    abstand = abs(dx) / iris_px
    e.werte.update(abstand=round(abstand, 3), dy_px=round(dy, 1))
    if not GLANZ_ABSTAND[0] <= abstand <= GLANZ_ABSTAND[1]:
        e.gruende.append(f"Abstand der Spiegelungen {abstand:.3f} passt nicht zu einer Hornhaut")
    if abs(dy) > 0.5 * abs(dx) + 0.02 * iris_px:
        e.gruende.append("Spiegelungen nicht waagerecht versetzt")
    # In jedem Bild darf an der Stelle der ANDEREN LED kein Glanz sein
    fremd_l = b.helligkeit_bei(bild_links, gr.x, gr.y) / max(gl.hell, 1.0)
    fremd_r = b.helligkeit_bei(bild_rechts, gl.x, gl.y) / max(gr.hell, 1.0)
    e.werte.update(fremd_links=round(fremd_l, 3), fremd_rechts=round(fremd_r, 3))
    if fremd_l > GLANZ_FREMD_MAX or fremd_r > GLANZ_FREMD_MAX:
        e.gruende.append("Glanzpunkt haengt nicht von der LED ab (aufgedruckt?)")
    e.ok = not e.gruende
    return e


def reflex_test(zeiten_s: list[float], durchmesser: list[float | None], blitz_s: float) -> Ergebnis:
    e = Ergebnis(ok=False)
    if len(zeiten_s) != len(durchmesser) or not zeiten_s:
        e.gruende.append("keine Reflex-Serie")
        return e
    fehlend = sum(d is None for d in durchmesser) / len(durchmesser)
    e.werte["fehlend"] = round(fehlend, 3)
    if fehlend > FEHLEND_MAX:
        e.gruende.append(f"Pupille in {fehlend:.0%} der Bilder nicht gefunden")
        return e
    paare = [(t, d) for t, d in zip(zeiten_s, durchmesser) if d is not None]
    basis = [d for t, d in paare if t < blitz_s]
    if len(basis) < MIN_BASIS_BILDER:
        e.gruende.append("zu wenige Bilder vor dem Blitz")
        return e
    m = float(np.median(basis))
    schw = float(np.std(basis) / m) if m > 0 else 1.0
    e.werte.update(basis_px=round(m, 1), schwankung=round(schw, 3))
    if schw > BASIS_SCHWANKUNG_MAX:
        e.gruende.append("Pupille vor dem Blitz unruhig")
    nach = [(t, d) for t, d in paare if blitz_s + LATENZ_S[0] <= t <= blitz_s + 1.2]
    if not nach:
        e.gruende.append("keine Bilder nach dem Blitz")
        return e
    kleinst = min(d for _, d in nach)
    verengung = 1.0 - kleinst / m
    e.werte["verengung"] = round(verengung, 3)
    if verengung < REFLEX_MIN:
        e.gruende.append(f"kein Pupillenreflex ({verengung:.0%} < {REFLEX_MIN:.0%})")
    # Latenz: erstes Bild, das 3 % unter der Basis liegt (auch zu frueh zaehlt)
    erst = next((t for t, d in paare if t >= blitz_s and d < m * 0.97), None)
    if erst is not None:
        lat = erst - blitz_s
        e.werte["latenz_s"] = round(lat, 3)
        if not LATENZ_S[0] <= lat <= LATENZ_S[1]:
            e.gruende.append(f"Reaktionszeit {lat:.2f} s nicht physiologisch")
    elif verengung >= REFLEX_MIN:
        e.gruende.append("Reaktionszeit nicht bestimmbar")
    e.ok = not e.gruende
    return e
