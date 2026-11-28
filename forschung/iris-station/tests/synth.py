"""Kuenstliche Augen und Attrappen fuer die Tests (keine echten Biometriedaten)."""
from __future__ import annotations

import numpy as np

from station import bild
from station.merkmal import Merkmal


def auge(**kw):
    """Wie _auge, aber zwischengespeichert; liefert immer eine Kopie (der Ablauf ueberschreibt Bilder)."""
    schluessel = tuple(sorted(kw.items()))
    if schluessel not in _CACHE:
        _CACHE[schluessel] = _auge(**kw)
    return _CACHE[schluessel].copy()


_CACHE: dict = {}


def _auge(breite=1280, hoehe=960, iris=300.0, pupille=120.0, glanz=("links", "rechts"), glanz_versatz=15.0,
         unschaerfe=1, seed=1, mitte=None, hell=1.0, druck_glanz=False, zufallsstruktur=False):
    """Infrarot-Auge: Haut hell, Iris mittelgrau mit Struktur, Pupille fast schwarz, Glanzpunkte weiss."""
    rnd = np.random.default_rng(seed)
    cx, cy = mitte if mitte else (breite / 2, hoehe / 2)
    yy, xx = np.mgrid[0:hoehe, 0:breite].astype(np.float32)
    r2 = (xx - cx) ** 2 + (yy - cy) ** 2
    b = np.full((hoehe, breite), 150.0, np.float32) + rnd.normal(0, 3, (hoehe, breite)).astype(np.float32)
    struktur = 100 + 25 * np.sin(np.arctan2(yy - cy, xx - cx) * 37) * np.cos(np.sqrt(r2) / 6.0)
    struktur += rnd.normal(0, 10, (hoehe, breite)).astype(np.float32)
    if zufallsstruktur:   # je seed eigene Muster (Frequenzen, Phasen), wie echte Iris verschieden
        f1, f2, f3 = rnd.uniform(25, 45), rnd.uniform(4, 8), rnd.uniform(10, 20)
        q1, q2, q3 = rnd.uniform(0, 2 * np.pi, 3)
        w = np.arctan2(yy - cy, xx - cx)
        rr = np.sqrt(r2)
        struktur = (100 + 18 * np.sin(w * f1 + q1) * np.cos(rr / f2 + q2)
                    + 12 * np.sin(w * f3 + rr / 9.0 + q3)
                    + rnd.normal(0, 10, (hoehe, breite))).astype(np.float32)
    b = np.where(r2 <= (iris / 2) ** 2, struktur, b)
    b = np.where(r2 <= (pupille / 2) ** 2, 15.0, b)
    punkte = []
    if druck_glanz:                      # aufgedruckt: immer beide, flach, nicht ganz weiss
        punkte = [(cx - glanz_versatz, cy - 5, 230.0), (cx + glanz_versatz, cy - 5, 230.0)]
    else:
        if "links" in glanz:
            punkte.append((cx - glanz_versatz, cy - 5, 255.0))
        if "rechts" in glanz:
            punkte.append((cx + glanz_versatz, cy - 5, 255.0))
    for gx, gy, w in punkte:
        b = np.where((xx - gx) ** 2 + (yy - gy) ** 2 <= 9, w, b)
    b = bild.kasten(b, unschaerfe)
    b = np.clip(b * hell, 0, 255)
    farbe = np.repeat(b[:, :, None], 3, axis=2)
    return farbe.astype(np.uint8)


def merkmal(seed=5, kippen=0.0, verdeckt=0.05, form=(2, 16, 256, 2)) -> Merkmal:
    rnd = np.random.default_rng(seed)
    codes = rnd.random(form) < 0.5
    masken = rnd.random(form) >= verdeckt
    if kippen:
        k = np.random.default_rng(seed + 1000).random(form) < kippen
        codes = codes ^ k
    return Merkmal(codes, masken, "v2.1")


class FakeAusgang:
    def __init__(self, pin, log):
        self.pin, self.log, self.an = pin, log, False

    def on(self):
        self.an = True
        self.log.append((self.pin, True))

    def off(self):
        self.an = False
        self.log.append((self.pin, False))


class FakeKamera:
    """Liefert Bilder passend zum Zustand der LEDs. art: echt | druck | unscharf | stumm."""

    def __init__(self, leuchten, art="echt", reflex=True, latenz=0.25, fps=50.0):
        self.led, self.art, self.reflex, self.latenz, self.fps = leuchten, art, reflex, latenz, fps
        self.standbilder = 0

    def standbild(self):
        self.standbilder += 1
        if self.art == "stumm":
            return np.full((960, 1280, 3), 5, np.uint8)
        glanz = tuple(n for n, l in (("links", "ir_links"), ("rechts", "ir_rechts")) if self.led.ist_an(l))
        hell = 1.0 if glanz else 0.05
        return auge(glanz=glanz, unschaerfe=7 if self.art == "unscharf" else 1,
                    druck_glanz=self.art == "druck", hell=hell)

    def serie(self, dauer_s, pro_bild):
        blitz = None
        n = 0
        t = 0.0
        while t <= dauer_s:
            if blitz is None and self.led.ist_an("weiss"):
                blitz = t
            d = 60.0
            if self.reflex and self.art == "echt" and blitz is not None and t >= blitz + self.latenz:
                d = 60.0 - min(1.0, (t - blitz - self.latenz) / 0.4) * 15.0
            pro_bild(t, auge(breite=640, hoehe=480, iris=150, pupille=round(d, 1), glanz_versatz=8,
                             druck_glanz=self.art == "druck", seed=2))
            n += 1
            t = n / self.fps
        return n

    def schliessen(self):
        pass


class SoftwareSignierer:
    """NUR fuer Tests: ECDSA P-256 in Software (auf der Station signiert das TPM)."""

    def __init__(self, kaputt=False):
        from cryptography.hazmat.primitives.asymmetric import ec
        self._k = ec.generate_private_key(ec.SECP256R1())
        self.kaputt = kaputt

    def oeffentlich_pem(self):
        from cryptography.hazmat.primitives import serialization
        return self._k.public_key().public_bytes(serialization.Encoding.PEM,
                                                 serialization.PublicFormat.SubjectPublicKeyInfo).decode()

    def signieren(self, daten):
        from cryptography.hazmat.primitives import hashes
        from cryptography.hazmat.primitives.asymmetric import ec
        if self.kaputt:
            raise RuntimeError("TPM antwortet nicht")
        return self._k.sign(daten, ec.ECDSA(hashes.SHA256()))


def betreiber_schluessel(n=3):
    """[(name, geheim_roh, pub_hex)]"""
    from cryptography.hazmat.primitives import serialization
    from cryptography.hazmat.primitives.asymmetric.x25519 import X25519PrivateKey
    aus = []
    for i in range(n):
        k = X25519PrivateKey.generate()
        geheim = k.private_bytes(serialization.Encoding.Raw, serialization.PrivateFormat.Raw,
                                 serialization.NoEncryption())
        pub = k.public_key().public_bytes(serialization.Encoding.Raw, serialization.PublicFormat.Raw)
        aus.append((f"betreiber{i + 1}", geheim, pub.hex()))
    return aus
