"""Messprotokoll: Fehlerraten der Station mit Testpersonen (nur mit Einwilligung).

Gespeichert werden Merkmale (keine Bilder) unter einem Pseudonym, lokal, in einem
Ordner, den die messende Person nach der Auswertung loescht. Auch Merkmale sind
biometrische Daten (DSGVO Art. 9).

Ehrliche Grenze: Mit n Fremd-Vergleichen ohne Fehltreffer ist die Falsch-
Treffer-Rate nur auf "kleiner als etwa 3/n" belegt (Dreier-Regel, 95 %).
Fuer 1 zu 1 Million braucht es also ueber 3 Millionen Fremd-Vergleiche.

Teil D (Referenzgeraet gegen Eigenbau): dieselben Personen werden mit beiden
Geraeten gemessen, je in einem eigenen Ordner. vergleichen() rechnet beide fuer
sich, geraeteuebergreifend (dasselbe Auge, verschiedene Geraete) und nach festen,
VORHER festgelegten Kriterien (GLEICHWERTIG). sollwerte() schlaegt aus den
Qualitaetswerten des Referenzgeraets Mindestwerte fuer den Eigenbau vor.
"""
from __future__ import annotations

import itertools
import json
import os
import re

import numpy as np

from .merkmal import Merkmal, hamming

_NAME = re.compile(r"[a-z0-9]{1,16}")
SCHWELLEN = (0.28, 0.30, 0.32, 0.34, 0.36, 0.38)
MAX_DATEIEN = 2000
MAX_WERTE_BYTES = 64 << 10

# Kriterien fuer "gleichwertig" (MESSPROTOKOLL Teil D) -- vor der Messung festgelegt,
# danach nur verschaerfen.
GLEICHWERTIG = {
    "echt_mittel_hoechstens_mehr": 0.05,   # Echt-Mittel des Eigenbaus <= Referenz + 0.05
    "fnmr_schwelle": 0.32,
    "fnmr_hoechstens_mehr": 0.10,          # FNMR bei 0.32 <= Referenz + 10 Prozentpunkte
    "fremd_kleinster_mindestens": 0.40,    # kleinster Fremd-Abstand des Eigenbaus
    "identitaeten_mindestens": 5,          # sonst keine Aussage
}
# Qualitaetswerte, bei denen hoeher besser ist (Sollwert = unteres Quantil der Referenz)
HOEHER_BESSER = ("graustufen_bits", "kontrast_iris_pupille", "kontrast_iris_sklera", "pupille_rundheit",
                 "randabstand", "nutzbare_iris")
SOLLWERT_QUANTIL = 0.05
SOLLWERT_MIN_N = 10


def speichern(ordner: str, pseudonym: str, auge: str, nr: int, m: Merkmal, werte: dict | None = None) -> str:
    """Merkmal (und auf Wunsch die Qualitaetswerte, keine Bilder) unter dem Pseudonym ablegen."""
    if not _NAME.fullmatch(pseudonym) or auge not in ("rechts", "links") or not 0 <= nr < 1000:
        raise ValueError("Pseudonym: 1-16 Zeichen a-z0-9; Auge rechts/links; Nr 0-999")
    m.pruefen()
    zusatz = {}
    if werte is not None:
        text = json.dumps(werte, sort_keys=True)
        if len(text.encode()) > MAX_WERTE_BYTES:
            raise ValueError("Messwerte zu gross")
        zusatz["werte"] = np.array(text)
    os.makedirs(ordner, mode=0o700, exist_ok=True)
    pfad = os.path.join(ordner, f"{pseudonym}_{auge}_{nr:03d}.npz")
    if os.path.exists(pfad):
        raise FileExistsError(pfad)
    np.savez(pfad, codes=m.codes, masken=m.masken, version=np.array(m.version), **zusatz)
    os.chmod(pfad, 0o600)
    return pfad


def laden(ordner: str) -> dict[str, list[Merkmal]]:
    """{ 'pseudonym_auge': [Merkmal, ...] } -- ein Auge ist eine eigene Identitaet."""
    gruppen: dict[str, list[Merkmal]] = {}
    namen = sorted(n for n in os.listdir(ordner) if n.endswith(".npz"))[:MAX_DATEIEN]
    for n in namen:
        teile = n[:-4].split("_")
        if len(teile) != 3 or not _NAME.fullmatch(teile[0]) or teile[1] not in ("rechts", "links"):
            continue
        with np.load(os.path.join(ordner, n), allow_pickle=False) as z:
            m = Merkmal(z["codes"].astype(bool), z["masken"].astype(bool), str(z["version"]))
        m.pruefen()
        gruppen.setdefault(f"{teile[0]}_{teile[1]}", []).append(m)
    return gruppen


def auswerten(gruppen: dict[str, list[Merkmal]], verschiebung: int = 15) -> dict:
    echt, fremd = [], []
    for ms in gruppen.values():
        for a, c in itertools.combinations(ms, 2):
            echt.append(hamming(a, c, verschiebung))
    schluessel = sorted(gruppen)
    for i, j in itertools.combinations(range(len(schluessel)), 2):
        for a in gruppen[schluessel[i]]:
            for c in gruppen[schluessel[j]]:
                fremd.append(hamming(a, c, verschiebung))
    zeilen = []
    for s in SCHWELLEN:
        fnmr = sum(d > s for d in echt) / len(echt) if echt else None
        fmr = sum(d <= s for d in fremd) / len(fremd) if fremd else None
        zeilen.append({"schwelle": s, "fnmr": fnmr, "fmr": fmr})
    return {
        "identitaeten": len(gruppen),
        "echt_vergleiche": len(echt),
        "fremd_vergleiche": len(fremd),
        "echt_mittel": float(np.mean(echt)) if echt else None,
        "fremd_mittel": float(np.mean(fremd)) if fremd else None,
        "fremd_kleinster": float(min(fremd)) if fremd else None,
        "fmr_belegt_unter": (3.0 / len(fremd)) if fremd else None,
        "schwellen": zeilen,
    }


def laden_werte(ordner: str) -> list[dict]:
    """Die gespeicherten Qualitaetswerte (nur Dateien, die welche haben)."""
    aus = []
    namen = sorted(n for n in os.listdir(ordner) if n.endswith(".npz"))[:MAX_DATEIEN]
    for n in namen:
        with np.load(os.path.join(ordner, n), allow_pickle=False) as z:
            if "werte" not in z.files:
                continue
            text = str(z["werte"])
        if len(text.encode()) > MAX_WERTE_BYTES:
            continue
        try:
            w = json.loads(text)
        except ValueError:
            continue
        if isinstance(w, dict):
            aus.append(w)
    return aus


def _qualitaetswert(w: dict, name: str):
    q = w.get("qualitaet") if isinstance(w, dict) else None
    if not isinstance(q, dict):
        return None
    x = q.get(name)
    if x is None and isinstance(q.get("iso_29794_6"), dict):
        x = q["iso_29794_6"].get(name)
    return float(x) if isinstance(x, (int, float)) and not isinstance(x, bool) and np.isfinite(x) else None


def sollwerte(referenz: list[dict], eigenbau: list[dict] | None = None) -> dict:
    """Vorschlag: Mindestwert = unteres Quantil (5 %) der Referenzwerte, nur mit
    mindestens SOLLWERT_MIN_N Werten. Dazu, welcher Anteil des Eigenbaus ihn erreicht."""
    aus = {}
    for name in HOEHER_BESSER:
        ref = [x for x in (_qualitaetswert(w, name) for w in referenz) if x is not None]
        eintrag = {"n_referenz": len(ref)}
        if len(ref) >= SOLLWERT_MIN_N:
            mindest = float(np.quantile(ref, SOLLWERT_QUANTIL))
            eintrag.update(mindestens=round(mindest, 3), median_referenz=round(float(np.median(ref)), 3))
            if eigenbau is not None:
                eig = [x for x in (_qualitaetswert(w, name) for w in eigenbau) if x is not None]
                eintrag["n_eigenbau"] = len(eig)
                if eig:
                    eintrag["eigenbau_erreicht"] = round(sum(x >= mindest for x in eig) / len(eig), 3)
                    eintrag["median_eigenbau"] = round(float(np.median(eig)), 3)
        else:
            eintrag["mindestens"] = None   # zu wenige Werte: kein Vorschlag
        aus[name] = eintrag
    return aus


def _fnmr(zusammenfassung: dict, schwelle: float):
    for z in zusammenfassung["schwellen"]:
        if abs(z["schwelle"] - schwelle) < 1e-9:
            return z["fnmr"]
    return None


def vergleichen(eigenbau: dict[str, list[Merkmal]], referenz: dict[str, list[Merkmal]],
                verschiebung: int = 15) -> dict:
    """Eigenbau gegen Referenzgeraet mit denselben Personen (Schluessel pseudonym_auge)."""
    a = auswerten(eigenbau, verschiebung)
    r = auswerten(referenz, verschiebung)
    gemeinsam = sorted(set(eigenbau) & set(referenz))
    kreuz_echt = [hamming(x, y, verschiebung) for k in gemeinsam for x in eigenbau[k] for y in referenz[k]]
    kreuz_fremd = [hamming(x, y, verschiebung) for k1 in gemeinsam for k2 in gemeinsam if k1 != k2
                   for x in eigenbau[k1] for y in referenz[k2]]
    g = GLEICHWERTIG
    genug = (a["identitaeten"] >= g["identitaeten_mindestens"] and r["identitaeten"] >= g["identitaeten_mindestens"]
             and a["echt_vergleiche"] > 0 and r["echt_vergleiche"] > 0 and a["fremd_vergleiche"] > 0)
    kriterien = None
    urteil = None
    if genug:
        fa, fr = _fnmr(a, g["fnmr_schwelle"]), _fnmr(r, g["fnmr_schwelle"])
        kriterien = {
            "echt_mittel": a["echt_mittel"] <= r["echt_mittel"] + g["echt_mittel_hoechstens_mehr"],
            "fnmr": fa <= fr + g["fnmr_hoechstens_mehr"],
            "fremd_kleinster": a["fremd_kleinster"] >= g["fremd_kleinster_mindestens"],
        }
        urteil = all(kriterien.values())
    return {
        "eigenbau": a,
        "referenz": r,
        "geraeteuebergreifend": {
            "gemeinsame_augen": len(gemeinsam),
            "echt_vergleiche": len(kreuz_echt),
            "echt_mittel": float(np.mean(kreuz_echt)) if kreuz_echt else None,
            "echt_groesster": float(max(kreuz_echt)) if kreuz_echt else None,
            "fremd_vergleiche": len(kreuz_fremd),
            "fremd_kleinster": float(min(kreuz_fremd)) if kreuz_fremd else None,
        },
        "kriterien": GLEICHWERTIG,
        "erfuellt": kriterien,
        # None = zu wenige Daten fuer eine Aussage (nie "gleichwertig" aus Mangel)
        "gleichwertig": urteil,
    }


def referenz_einlesen(ordner: str, pseudonym: str, auge: str, nr: int, bild: np.ndarray, iris_px: float,
                      merkmal_fn) -> tuple[str, dict]:
    """Ein Bild des Referenzgeraets (640 x 480, 8 Bit, einlesen.bild_lesen) wie eine
    Messung ablegen: Merkmal ueber dasselbe open-iris und die Qualitaetswerte. Die
    Schwellen der Station sperren hier nicht (anderes Geraet); die Gruende werden
    mit protokolliert."""
    from . import qualitaet
    from .einlesen import BREITE, HOEHE
    if not isinstance(bild, np.ndarray) or bild.dtype != np.uint8 or bild.shape != (HOEHE, BREITE):
        raise ValueError(f"Bild: {BREITE} x {HOEHE}, 8 Bit Graustufen erwartet")
    if not 100.0 <= iris_px <= 600.0:
        raise ValueError("iris_px: 100-600 (am Referenzbild gemessen)")
    q = qualitaet.pruefen(bild, iris_px, 0.0)
    werte = {"geraet": "referenz", "qualitaet": dict(q.werte, gruende=list(q.gruende))}
    m = merkmal_fn(bild, auge)
    m.pruefen()
    werte["qualitaet"]["nutzbare_iris"] = round(float(m.masken.mean()), 3)
    return speichern(ordner, pseudonym, auge, nr, m, werte), werte
