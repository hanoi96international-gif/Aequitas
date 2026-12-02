"""Ablauf einer Aufnahme. Jede Stufe schliesst ab: ein Fehler = keine Aufnahme.

1. Eingaben pruefen (Sitzungs-Nonce, Auge, Betreiber) -- bevor ein Licht angeht.
2. Standbilder mit beiden IR-LEDs, das schaerfste gueltige nehmen (Qualitaet).
3. Glanz-Test: je ein Bild nur mit linker und nur mit rechter IR-LED.
4. Reflex-Serie: weisser Blitz, Pupillendurchmesser je Bild (Bilder sofort verworfen).
5. Alle LEDs aus (auch bei Fehlern).
6. Merkmal (open-iris) aus dem Ausschnitt; Bilder im Speicher ueberschreiben.
7. Merkmal in Anteile je Betreiber zerlegen und verschluesseln.
8. Aufnahme (ohne Bild, ohne Merkmal im Klartext) mit dem TPM signieren.

Die Aufnahme enthaelt nur: Nonce, Auge, Zeit, Mess- und Pruefwerte, die
verschluesselten Anteile und die Signatur. Das Merkmal im Klartext verlaesst die
Station nie; ein Bild wird nie gespeichert.
"""
from __future__ import annotations

import base64
import json
import re
import time
from typing import Callable

import numpy as np

from . import VERSION, bild, grenzen, lebend, merkmal, qualitaet, teilen
from .konfig import Konfig

STANDBILDER = 5
REFLEX_DAUER_S = 2.0
BLITZ_S = 0.6
BLITZ_DAUER_S = 0.2
_NONCE = re.compile(grenzen.NONCE_MUSTER)


class Abbruch(RuntimeError):
    def __init__(self, stufe: str, gruende):
        self.stufe = stufe
        self.gruende = list(gruende) if not isinstance(gruende, str) else [gruende]
        super().__init__(f"{stufe}: " + "; ".join(self.gruende))


def kanonisch(inhalt: dict) -> bytes:
    return json.dumps(inhalt, sort_keys=True, separators=(",", ":"), ensure_ascii=True).encode("ascii")


def _loeschen(*bilder) -> None:
    """Bestmoeglich ueberschreiben (Python garantiert kein sicheres Loeschen)."""
    for b in bilder:
        if isinstance(b, np.ndarray) and b.flags.writeable:
            b.fill(0)


def erfassen(kamera, leuchten, merkmal_fn: Callable, konfig: Konfig, auge: str):
    """Schritte 2-6. Gibt (Merkmal, Messwerte) zurueck; alle LEDs sind danach aus."""
    if auge not in ("rechts", "links"):
        raise Abbruch("eingabe", "Auge muss 'rechts' oder 'links' sein")
    bester = links = rechts = ausschnitt = None
    try:
        with leuchten:
            leuchten.setzen(rot=True)
            # 2. Qualitaet
            leuchten.setzen(ir_links=True, ir_mitte=True)
            kandidaten = []
            letzte = None
            for _ in range(min(STANDBILDER, grenzen.MAX_STANDBILDER)):
                b = kamera.standbild()
                q = qualitaet.pruefen(b, konfig.iris_px, konfig.min_schaerfe)
                letzte = q
                if q.ok:
                    kandidaten.append((q.werte["schaerfe"], b, q))
                else:
                    _loeschen(b)
            if not kandidaten:
                raise Abbruch("qualitaet", letzte.gruende if letzte else ["kein Bild"])
            kandidaten.sort(key=lambda x: x[0], reverse=True)
            _, bester, q = kandidaten[0]
            _loeschen(*[k[1] for k in kandidaten[1:]])
            p = q.pupille

            # 3. Glanz-Test (linkes Auge: LED links aussen gegen LED Mitte; zwei Kameras folgen)
            leuchten.setzen(ir_links=True, ir_mitte=False)
            links = kamera.standbild()
            leuchten.setzen(ir_links=False, ir_mitte=True)
            rechts = kamera.standbild()
            glanz = lebend.glanz_test(links, rechts, p.cx, p.cy, konfig.iris_px)
            _loeschen(links, rechts)
            if not glanz.ok:
                raise Abbruch("lebend_glanz", glanz.gruende)

            # 4. Reflex-Serie
            leuchten.setzen(ir_links=True, ir_mitte=True)
            zeiten, durchmesser, blitz = [], [], {"t": None}

            def pro_bild(t: float, b: np.ndarray) -> None:
                if blitz["t"] is None and t >= BLITZ_S:
                    leuchten.setzen(weiss=True)
                    blitz["t"] = t
                elif blitz["t"] is not None and leuchten.ist_an("weiss") and t >= blitz["t"] + BLITZ_DAUER_S:
                    leuchten.setzen(weiss=False)
                pp = bild.pupille(b)
                zeiten.append(t)
                durchmesser.append(pp.durchmesser if pp is not None and not pp.beruehrt_rand else None)
                _loeschen(b)

            kamera.serie(REFLEX_DAUER_S, pro_bild)
            if blitz["t"] is None:
                raise Abbruch("lebend_reflex", "Serie zu kurz, kein Blitz")
            reflex = lebend.reflex_test(zeiten, durchmesser, blitz["t"])
            if not reflex.ok:
                raise Abbruch("lebend_reflex", reflex.gruende)
        # 5. hier sind alle LEDs aus (__exit__)

        # 6. Merkmal
        try:
            ausschnitt = merkmal.zuschnitt(bester, p.cx, p.cy, konfig.iris_px)
            m = merkmal_fn(ausschnitt, auge)
            m.pruefen()
            # Nutzbare Irisflaeche (ISO/IEC 29794-6): Anteil der gueltigen, unverdeckten Bits
            q.werte["nutzbare_iris"] = round(float(m.masken.mean()), 3)
        except merkmal.MerkmalFehler as fehler:
            raise Abbruch("merkmal", str(fehler)) from None
    finally:
        leuchten.alle_aus()
        _loeschen(bester, links, rechts, ausschnitt)
    werte = {"qualitaet": q.werte, "lebend": {"glanz": glanz.werte, "reflex": reflex.werte}}
    return m, werte


def aufnehmen(kamera, leuchten, merkmal_fn: Callable, signierer, konfig: Konfig, nonce: str, auge: str,
              jetzt: Callable[[], float] = time.time) -> dict:
    # 1. Eingaben -- bevor ein Licht angeht
    if not isinstance(nonce, str) or not _NONCE.fullmatch(nonce):
        raise Abbruch("eingabe", "Sitzungs-Nonce ungueltig (32-128 Hex-Zeichen, klein)")
    if auge not in ("rechts", "links"):
        raise Abbruch("eingabe", "Auge muss 'rechts' oder 'links' sein")
    if not grenzen.MIN_BETREIBER <= len(konfig.betreiber) <= grenzen.MAX_BETREIBER:
        raise Abbruch("eingabe", f"{len(konfig.betreiber)} Betreiber konfiguriert, mindestens {grenzen.MIN_BETREIBER}")
    empfaenger = [(b.name, teilen.oeffentlich_laden(b.pub_hex)) for b in konfig.betreiber]
    try:
        pem = signierer.oeffentlich_pem()   # TPM bereit? Sonst gar nicht erst aufnehmen.
    except Exception as fehler:
        raise Abbruch("signatur", str(fehler)) from None

    m, werte = erfassen(kamera, leuchten, merkmal_fn, konfig, auge)

    # 7. Anteile
    bits = m.bits()
    try:
        anteile = teilen.aufteilen(bits, len(empfaenger))
        eintraege = [teilen.verschluesseln(a, pub, nonce, name, i)
                     for i, ((name, pub), a) in enumerate(zip(empfaenger, anteile))]
    finally:
        _loeschen(bits, m.codes, m.masken, *locals().get("anteile", []))

    # 8. Signatur
    inhalt = {
        "art": "aequitas-iris-aufnahme",
        "version": 1,
        "station_software": VERSION,
        "nonce": nonce,
        "auge": auge,
        "zeit_unix": int(jetzt()),
        **werte,
        "merkmal": {"form": list(m.codes.shape), "version": m.version, "aufteilung": "additiv-mod-2^16"},
        "anteile": eintraege,
    }
    try:
        sig = signierer.signieren(kanonisch(inhalt))
    except Exception as fehler:  # ohne Signatur keine Aufnahme
        raise Abbruch("signatur", str(fehler)) from None
    return {"inhalt": inhalt, "station_pub_pem": pem, "signatur_b64": base64.b64encode(sig).decode()}


def aufnahme_pruefen(aufnahme: dict, erwartete_pem: str | None = None) -> bool:
    """Signatur pruefen; optional, dass sie von einer bekannten Station stammt."""
    from . import signatur
    try:
        pem = aufnahme["station_pub_pem"]
        if erwartete_pem is not None and pem.strip() != erwartete_pem.strip():
            return False
        sig = base64.b64decode(aufnahme["signatur_b64"], validate=True)
        return signatur.pruefen(pem, kanonisch(aufnahme["inhalt"]), sig)
    except (KeyError, TypeError, ValueError):
        return False
