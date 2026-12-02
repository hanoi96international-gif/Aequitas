"""Bilder eines Referenzgeraets einlesen (MESSPROTOKOLL Teil D).

Ein gekaufter Iris-Scanner (z. B. IriShield, SDK-Ausgabe RAW) liefert Bilder nach
ISO/IEC 19794-6: 640 x 480, 8 Bit Graustufen, Auge mittig. Angenommen werden nur
genau diese beiden Formen, streng und mit fester Groesse:

- ``.raw``: genau 640 * 480 Byte, Zeile fuer Zeile;
- ``.pgm``: P5 (binaer), 640 x 480, Hoechstwert 255.

Andere Formate (BMP, PNG, JPEG2000) vorher umwandeln, z. B. ``convert bild.bmp bild.pgm``.
Die Datei kommt von der messenden Person selbst; geprueft wird trotzdem alles
(fail-closed), damit ein falsches Format nie still ein falsches Merkmal ergibt.
"""
from __future__ import annotations

import os
import re

import numpy as np

BREITE, HOEHE = 640, 480
MAX_BYTES = 1 << 20
_PGM_KOPF = re.compile(rb"\AP5(?:\s|#[^\n]*\n)+(\d+)(?:\s|#[^\n]*\n)+(\d+)(?:\s|#[^\n]*\n)+(\d+)\s")


class BildFehler(ValueError):
    pass


def bild_lesen(pfad: str) -> np.ndarray:
    """Graustufenbild (HOEHE, BREITE), uint8 -- oder BildFehler."""
    try:
        groesse = os.path.getsize(pfad)
    except OSError as fehler:
        raise BildFehler(f"Datei nicht lesbar: {fehler}") from None
    if groesse > MAX_BYTES:
        raise BildFehler(f"Datei zu gross ({groesse} Byte)")
    with open(pfad, "rb") as f:
        daten = f.read(MAX_BYTES + 1)
    endung = os.path.splitext(pfad)[1].lower()
    if endung == ".raw":
        if len(daten) != BREITE * HOEHE:
            raise BildFehler(f"RAW: genau {BREITE} x {HOEHE} Byte (8 Bit) erwartet, nicht {len(daten)}")
        return np.frombuffer(daten, np.uint8).reshape(HOEHE, BREITE).copy()
    if endung == ".pgm":
        m = _PGM_KOPF.match(daten)
        if not m:
            raise BildFehler("PGM: nur P5 (binaer) mit Breite, Hoehe, Hoechstwert")
        breite, hoehe, hoechst = (int(x) for x in m.groups())
        if (breite, hoehe) != (BREITE, HOEHE) or hoechst != 255:
            raise BildFehler(f"PGM: {BREITE} x {HOEHE}, Hoechstwert 255 erwartet, nicht {breite} x {hoehe}, {hoechst}")
        pixel = daten[m.end():]
        if len(pixel) != BREITE * HOEHE:
            raise BildFehler(f"PGM: {BREITE * HOEHE} Bildbyte erwartet, nicht {len(pixel)}")
        return np.frombuffer(pixel, np.uint8).reshape(HOEHE, BREITE).copy()
    raise BildFehler("nur .raw (640 x 480, 8 Bit) oder .pgm (P5) -- andere Formate vorher umwandeln")
