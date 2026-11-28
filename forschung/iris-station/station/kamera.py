"""Kamera ueber picamera2 (Camera Module 3 NoIR Wide). Bilder bleiben im Arbeitsspeicher.

Zwei Betriebsarten:
- Standbild in voller Aufloesung (4608x2592, ~14 Bilder/s) fuer Qualitaet und Merkmal,
- Serie mit kleinerer Aufloesung und hoher Bildrate fuer den Pupillenreflex.
  Jedes Serienbild wird sofort ausgewertet (nur der Pupillendurchmesser bleibt).

Belichtung, Verstaerkung, Fokus und Farbgewinne sind fest (aus der Kalibrierung);
keine Automatik, damit die Bilder vergleichbar sind.
"""
from __future__ import annotations

import time
from typing import Callable, Protocol

import numpy as np

from . import grenzen

VERWERFEN = 3   # Bilder nach jedem Lichtwechsel verwerfen (Rolling Shutter, Steuerlatenz)


class Kamera(Protocol):
    def standbild(self) -> np.ndarray: ...
    def serie(self, dauer_s: float, pro_bild: Callable[[float, np.ndarray], None]) -> int: ...
    def schliessen(self) -> None: ...


class PiKamera:
    def __init__(self, konfig):
        from libcamera import controls  # noqa: PLC0415  (nur auf dem Pi)
        from picamera2 import Picamera2  # noqa: PLC0415

        self._k = konfig
        self._cam = Picamera2()
        # picamera2: Format "RGB888" liefert Pixel in der Reihenfolge [B, G, R].
        self._still = self._cam.create_still_configuration(
            main={"size": tuple(konfig.still_groesse), "format": "RGB888"}, buffer_count=2)
        self._video = self._cam.create_video_configuration(
            main={"size": tuple(konfig.video_groesse), "format": "RGB888"},
            controls={"FrameRate": konfig.video_fps}, buffer_count=4)
        self._steuerung = {
            "AfMode": controls.AfModeEnum.Manual,
            "LensPosition": konfig.fokus_dioptrien,
            "AeEnable": False,
            "ExposureTime": konfig.belichtung_us,
            "AnalogueGain": konfig.verstaerkung,
            "AwbEnable": False,
            "ColourGains": tuple(konfig.farb_gewinne),
        }
        self._art = None

    def _modus(self, art: str) -> None:
        if self._art == art:
            return
        self._cam.stop()
        self._cam.configure(self._still if art == "still" else self._video)
        self._cam.set_controls(self._steuerung)
        self._cam.start()
        self._art = art

    def fokus_setzen(self, dioptrien: float) -> None:
        if not 0.0 <= dioptrien <= 25.0:
            raise ValueError("Fokus ausserhalb 0-25 Dioptrien")
        self._steuerung["LensPosition"] = float(dioptrien)
        if self._art is not None:
            self._cam.set_controls({"LensPosition": float(dioptrien)})

    def farb_gewinne_setzen(self, rot: float, blau: float) -> None:
        self._steuerung["ColourGains"] = (float(rot), float(blau))
        if self._art is not None:
            self._cam.set_controls({"ColourGains": (float(rot), float(blau))})

    def standbild(self) -> np.ndarray:
        self._modus("still")
        for _ in range(VERWERFEN):
            self._cam.capture_array("main")
        return self._cam.capture_array("main")

    def serie(self, dauer_s: float, pro_bild: Callable[[float, np.ndarray], None]) -> int:
        dauer_s = min(float(dauer_s), grenzen.MAX_SERIE_S)
        self._modus("video")
        for _ in range(VERWERFEN):
            self._cam.capture_array("main")
        start = time.monotonic()
        n = 0
        while n < grenzen.MAX_SERIE_BILDER:
            bild = self._cam.capture_array("main")
            t = time.monotonic() - start
            if t > dauer_s:
                break
            pro_bild(t, bild)
            n += 1
        return n

    def schliessen(self) -> None:
        try:
            self._cam.stop()
        finally:
            self._cam.close()
