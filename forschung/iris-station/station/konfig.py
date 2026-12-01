"""Stations-Konfiguration (Kalibrierwerte, Betreiber-Schluessel) als JSON, streng geprueft.

Unbekannte Felder, falsche Typen und Werte ausserhalb der Grenzen werden
abgewiesen; die Datei ist auf MAX_KONFIG_BYTES begrenzt.
"""
from __future__ import annotations

import json
from dataclasses import asdict, dataclass, field

from . import grenzen, teilen


class KonfigFehler(ValueError):
    pass


@dataclass
class Betreiber:
    name: str
    pub_hex: str


@dataclass
class Konfig:
    fokus_dioptrien: float = 12.5        # 1 / Abstand in m (8 cm)
    belichtung_us: int = 8000             # 8 ms (TSHG6400 bei ~65 mA, BAUANLEITUNG Abschnitt 9)
    verstaerkung: float = 4.0
    farb_gewinne: list = field(default_factory=lambda: [1.0, 1.0])   # (rot, blau)
    iris_px: float = 305.0               # Iris-Durchmesser im Standbild (gemessen, Abnahme)
    min_schaerfe: float = 5.0            # VORLAEUFIG, mit der Station messen
    still_groesse: list = field(default_factory=lambda: [4608, 2592])
    video_groesse: list = field(default_factory=lambda: [1536, 864])
    video_fps: float = 50.0
    betreiber: list = field(default_factory=list)
    merkmal_python: str = ""             # leer: open-iris im selben Prozess; sonst Python der 3.11-Umgebung


_BEREICHE = {
    "fokus_dioptrien": (0.0, 25.0),
    "belichtung_us": (100, 20000),
    "verstaerkung": (1.0, 16.0),
    "iris_px": (100.0, 800.0),
    "min_schaerfe": (0.0, 1e6),
    "video_fps": (10.0, 120.0),
}


def _zahl(name, wert, ganz=False):
    if isinstance(wert, bool) or not isinstance(wert, (int, float)) or (ganz and not isinstance(wert, int)):
        raise KonfigFehler(f"{name}: Zahl erwartet")
    lo, hi = _BEREICHE[name]
    if not lo <= wert <= hi:
        raise KonfigFehler(f"{name}={wert} ausserhalb {lo}-{hi}")
    return wert


def aus_dict(d: dict) -> Konfig:
    if not isinstance(d, dict):
        raise KonfigFehler("Objekt erwartet")
    bekannt = set(Konfig.__dataclass_fields__)
    fremd = set(d) - bekannt
    if fremd:
        raise KonfigFehler(f"unbekannte Felder: {sorted(fremd)}")
    k = Konfig()
    for name in ("fokus_dioptrien", "verstaerkung", "iris_px", "min_schaerfe", "video_fps"):
        if name in d:
            setattr(k, name, float(_zahl(name, d[name])))
    if "belichtung_us" in d:
        k.belichtung_us = _zahl("belichtung_us", d["belichtung_us"], ganz=True)
    if "farb_gewinne" in d:
        g = d["farb_gewinne"]
        if not (isinstance(g, list) and len(g) == 2 and all(isinstance(x, (int, float)) and not isinstance(x, bool)
                                                            and 0.1 <= x <= 8.0 for x in g)):
            raise KonfigFehler("farb_gewinne: zwei Zahlen 0,1-8")
        k.farb_gewinne = [float(x) for x in g]
    for name, (wmax, hmax) in (("still_groesse", (grenzen.MAX_BILD_BREITE, grenzen.MAX_BILD_HOEHE)),
                               ("video_groesse", (grenzen.MAX_BILD_BREITE, grenzen.MAX_BILD_HOEHE))):
        if name in d:
            g = d[name]
            if not (isinstance(g, list) and len(g) == 2 and all(isinstance(x, int) and not isinstance(x, bool) for x in g)
                    and 64 <= g[0] <= wmax and 64 <= g[1] <= hmax):
                raise KonfigFehler(f"{name}: [Breite, Hoehe] in Grenzen")
            setattr(k, name, list(g))
    if "merkmal_python" in d:
        mp = d["merkmal_python"]
        if not (isinstance(mp, str) and len(mp) <= 256 and mp.isprintable()
                and (mp == "" or mp.startswith("/"))):
            raise KonfigFehler("merkmal_python: leer oder absoluter Pfad")
        k.merkmal_python = mp
    if "betreiber" in d:
        bs = d["betreiber"]
        if not isinstance(bs, list) or len(bs) > grenzen.MAX_BETREIBER:
            raise KonfigFehler("betreiber: Liste, hoechstens MAX_BETREIBER")
        namen = set()
        for b in bs:
            if not (isinstance(b, dict) and set(b) == {"name", "pub_hex"} and isinstance(b["name"], str)
                    and isinstance(b["pub_hex"], str) and 1 <= len(b["name"]) <= 64 and b["name"].isprintable()
                    and "|" not in b["name"]):
                raise KonfigFehler("betreiber: {name, pub_hex}")
            teilen.oeffentlich_laden(b["pub_hex"])
            if b["name"] in namen:
                raise KonfigFehler("betreiber: Name doppelt")
            namen.add(b["name"])
        k.betreiber = [Betreiber(b["name"], b["pub_hex"].strip().lower()) for b in bs]
    return k


def laden(pfad: str) -> Konfig:
    with open(pfad, "rb") as f:
        roh = f.read(grenzen.MAX_KONFIG_BYTES + 1)
    if len(roh) > grenzen.MAX_KONFIG_BYTES:
        raise KonfigFehler("Konfigurationsdatei zu gross")
    try:
        return aus_dict(json.loads(roh.decode("utf-8")))
    except (UnicodeDecodeError, json.JSONDecodeError) as fehler:
        raise KonfigFehler("kein gueltiges JSON") from fehler


def speichern(k: Konfig, pfad: str) -> None:
    d = asdict(k)
    aus_dict(d)  # nur Gueltiges speichern
    with open(pfad, "w", encoding="utf-8") as f:
        json.dump(d, f, indent=2, ensure_ascii=False)
        f.write("\n")
