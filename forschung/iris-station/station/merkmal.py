"""Iris-Merkmal (Iris-Code + Maske) mit open-iris (MIT, Worldcoin/Tools for Humanity).

open-iris 1.11.2 erwartet ein 640x480-Graubild (uint8) im Infrarot und liefert
ein IrisTemplate mit Listen von bool-Arrays (iris_codes, mask_codes). Aufruf
(nachgeprueft am Paket 1.11.2):
    pipeline = iris.IRISPipeline()
    aus = pipeline(iris.IRImage(img_data=bild, image_id="...", eye_side="right"))
    aus["error"] is None, aus["iris_template"].iris_codes / .mask_codes
Das Segmentierungsmodell laedt open-iris beim ersten Lauf von Hugging Face.
"""
from __future__ import annotations

from dataclasses import dataclass

import numpy as np

from . import bild as b
from . import grenzen

ZIEL_GROESSE = (640, 480)
ZIEL_IRIS_PX = 220.0   # VORLAEUFIG: Iris-Durchmesser im 640x480-Bild (Messprotokoll)
MIN_MASKE = 0.5        # mindestens die Haelfte der Bits muss gueltig (unverdeckt) sein


class MerkmalFehler(RuntimeError):
    pass


@dataclass
class Merkmal:
    codes: np.ndarray    # bool
    masken: np.ndarray   # bool, gleiche Form
    version: str

    def pruefen(self) -> None:
        if self.codes.dtype != np.bool_ or self.masken.dtype != np.bool_:
            raise MerkmalFehler("Merkmal nicht binaer")
        if self.codes.shape != self.masken.shape:
            raise MerkmalFehler("Code und Maske verschieden gross")
        if self.codes.size == 0 or self.codes.size * 2 > grenzen.MAX_MERKMAL_BITS:
            raise MerkmalFehler("Merkmal zu gross oder leer")
        anteil = float(self.masken.mean())
        if anteil < MIN_MASKE:
            raise MerkmalFehler(f"nur {anteil:.0%} der Iris gueltig (verdeckt?)")

    def bits(self) -> np.ndarray:
        """Code und Maske hintereinander, flach (fuer das Aufteilen)."""
        return np.concatenate([self.codes.ravel(), self.masken.ravel()])

    @staticmethod
    def aus_bits(bits: np.ndarray, form: tuple, version: str) -> "Merkmal":
        n = int(np.prod(form))
        if bits.size != 2 * n:
            raise MerkmalFehler("falsche Bitzahl")
        return Merkmal(bits[:n].reshape(form).astype(bool), bits[n:].reshape(form).astype(bool), version)


def zuschnitt(bild: np.ndarray, cx: float, cy: float, iris_px: float,
              ziel_iris_px: float = ZIEL_IRIS_PX) -> np.ndarray:
    """640x480-Ausschnitt um die Pupille, so skaliert, dass die Iris ziel_iris_px gross ist.

    Liegt das Fenster nicht ganz im Bild, wird abgebrochen (kein Auffuellen,
    das wuerde falsche Struktur erfinden).
    """
    g = b.grau(bild)
    h, w = g.shape
    f = ziel_iris_px / iris_px
    bw, bh = ZIEL_GROESSE[0] / f, ZIEL_GROESSE[1] / f
    x0, y0 = cx - bw / 2, cy - bh / 2
    if x0 < 0 or y0 < 0 or x0 + bw > w or y0 + bh > h:
        raise MerkmalFehler("Auge zu nah am Bildrand fuer den Ausschnitt")
    teil = g[int(y0):int(np.ceil(y0 + bh)), int(x0):int(np.ceil(x0 + bw))]
    aus = b.skalieren(teil, *ZIEL_GROESSE)
    return np.clip(np.rint(aus), 0, 255).astype(np.uint8)


class OpenIris:
    """Duenner Mantel um open-iris. Import erst beim ersten Aufruf (auf dem Pi)."""

    def __init__(self, config: dict | None = None):
        """config: None = Standard-Pipeline von open-iris (Segmentierungsmodell von Hugging Face).
        Ein eigenes dict nur fuer Pruefungen (pruefe_open_iris.py ersetzt die Segmentierung)."""
        import iris  # noqa: PLC0415  (nur auf der Station installiert)
        self._iris = iris
        self._pipeline = iris.IRISPipeline() if config is None else iris.IRISPipeline(config=config)

    def __call__(self, bild640: np.ndarray, auge: str) -> Merkmal:
        if bild640.dtype != np.uint8 or bild640.shape != (ZIEL_GROESSE[1], ZIEL_GROESSE[0]):
            raise MerkmalFehler("Eingabe muss 640x480 uint8 sein")
        seite = {"rechts": "right", "links": "left"}[auge]
        aus = self._pipeline(self._iris.IRImage(img_data=bild640, image_id="station", eye_side=seite))
        fehler = aus.get("error")
        if fehler is not None:
            art = fehler.get("error_type", "Fehler") if isinstance(fehler, dict) else type(fehler).__name__
            raise MerkmalFehler(f"open-iris: {art}")
        t = aus.get("iris_template")
        if t is None:
            raise MerkmalFehler("open-iris lieferte kein Merkmal")
        m = Merkmal(np.stack(t.iris_codes).astype(bool), np.stack(t.mask_codes).astype(bool),
                    str(t.iris_code_version))
        m.pruefen()
        return m


class OpenIrisProzess:
    """open-iris im Hilfsprozess (merkmal_dienst.py) mit eigener Python-3.11-Umgebung.

    Das Bild geht ueber eine Pipe, nie ueber die Platte. Antwort ist begrenzt
    (Groesse, Frist); alles, was nicht passt, ist ein MerkmalFehler (Abbruch).
    """

    MAX_ANTWORT = 256 * 1024

    def __init__(self, python: str, dienst: str | None = None, frist_s: float = grenzen.MAX_MERKMAL_S,
                 starten=None):
        import os
        import subprocess
        if not isinstance(python, str) or not os.path.isabs(python) or "\n" in python:
            raise MerkmalFehler("merkmal_python muss ein absoluter Pfad sein")
        self._befehl = [python, "-I", dienst or os.path.join(os.path.dirname(os.path.dirname(
            os.path.abspath(__file__))), "merkmal_dienst.py")]
        self._frist = frist_s
        self._starten = starten or (lambda befehl, eingabe, frist: subprocess.run(
            befehl, input=eingabe, capture_output=True, timeout=frist, check=False))

    def __call__(self, bild640: np.ndarray, auge: str) -> Merkmal:
        import base64
        import json
        import subprocess
        if bild640.dtype != np.uint8 or bild640.shape != (ZIEL_GROESSE[1], ZIEL_GROESSE[0]):
            raise MerkmalFehler("Eingabe muss 640x480 uint8 sein")
        if auge not in ("rechts", "links"):
            raise MerkmalFehler("Auge ungueltig")
        eingabe = bytearray(b"AQI1" + bytes([0 if auge == "rechts" else 1]) + bild640.tobytes())
        try:
            r = self._starten(self._befehl, bytes(eingabe), self._frist)
        except (OSError, subprocess.TimeoutExpired) as fehler:
            raise MerkmalFehler(f"Merkmal-Dienst nicht erreichbar: {type(fehler).__name__}") from None
        finally:
            eingabe[:] = bytes(len(eingabe))
        aus = r.stdout or b""
        if len(aus) > self.MAX_ANTWORT:
            raise MerkmalFehler("Antwort des Merkmal-Dienstes zu gross")
        try:
            d = json.loads(aus.decode("ascii").strip().splitlines()[-1])
        except (UnicodeDecodeError, json.JSONDecodeError, IndexError):
            raise MerkmalFehler(f"Merkmal-Dienst: keine gueltige Antwort (Code {r.returncode})") from None
        if not isinstance(d, dict) or d.get("ok") is not True:
            text = d.get("fehler") if isinstance(d, dict) else None
            raise MerkmalFehler(str(text)[:200] if isinstance(text, str) else "Merkmal-Dienst meldet Fehler")
        try:
            form = tuple(int(x) for x in d["form"])
            n = int(np.prod(form))
            if not form or any(x <= 0 for x in form) or 2 * n > grenzen.MAX_MERKMAL_BITS:
                raise ValueError("Form")
            codes = np.unpackbits(np.frombuffer(base64.b64decode(d["codes"], validate=True), np.uint8))
            masken = np.unpackbits(np.frombuffer(base64.b64decode(d["masken"], validate=True), np.uint8))
            if codes.size < n or masken.size < n or codes.size > n + 7 or masken.size > n + 7:
                raise ValueError("Laenge")
            version = d["version"]
            if not isinstance(version, str) or len(version) > 32:
                raise ValueError("Version")
        except (KeyError, TypeError, ValueError) as fehler:
            raise MerkmalFehler(f"Merkmal-Dienst: Antwort unvollstaendig ({fehler})") from None
        m = Merkmal(codes[:n].reshape(form).astype(bool), masken[:n].reshape(form).astype(bool), version)
        m.pruefen()
        return m


def hamming(a: Merkmal, c: Merkmal, verschiebung: int = 15) -> float:
    """Anteil verschiedener gueltiger Bits, Minimum ueber Drehungen (Achse 2 = Winkel).

    Formen wie open-iris: (Filter, Radius, Winkel, 2). Entspricht dem einfachen
    Hamming-Abstand ohne Normierung; fuer offizielle Zahlen auf der Station
    iris.HammingDistanceMatcher verwenden.
    """
    if a.codes.shape != c.codes.shape:
        raise MerkmalFehler("verschiedene Formen")
    achse = 2 if a.codes.ndim >= 3 else a.codes.ndim - 1
    best = 1.0
    for s in range(-verschiebung, verschiebung + 1):
        cc = np.roll(c.codes, s, axis=achse)
        cm = np.roll(c.masken, s, axis=achse)
        gueltig = a.masken & cm
        n = int(gueltig.sum())
        if n == 0:
            continue
        best = min(best, float(((a.codes ^ cc) & gueltig).sum()) / n)
    return best
