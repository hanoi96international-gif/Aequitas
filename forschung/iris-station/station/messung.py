"""Messprotokoll: Fehlerraten der Station mit Testpersonen (nur mit Einwilligung).

Gespeichert werden Merkmale (keine Bilder) unter einem Pseudonym, lokal, in einem
Ordner, den die messende Person nach der Auswertung loescht. Auch Merkmale sind
biometrische Daten (DSGVO Art. 9).

Ehrliche Grenze: Mit n Fremd-Vergleichen ohne Fehltreffer ist die Falsch-
Treffer-Rate nur auf "kleiner als etwa 3/n" belegt (Dreier-Regel, 95 %).
Fuer 1 zu 1 Million braucht es also ueber 3 Millionen Fremd-Vergleiche.
"""
from __future__ import annotations

import itertools
import os
import re

import numpy as np

from .merkmal import Merkmal, hamming

_NAME = re.compile(r"[a-z0-9]{1,16}")
SCHWELLEN = (0.28, 0.30, 0.32, 0.34, 0.36, 0.38)
MAX_DATEIEN = 2000


def speichern(ordner: str, pseudonym: str, auge: str, nr: int, m: Merkmal) -> str:
    if not _NAME.fullmatch(pseudonym) or auge not in ("rechts", "links") or not 0 <= nr < 1000:
        raise ValueError("Pseudonym: 1-16 Zeichen a-z0-9; Auge rechts/links; Nr 0-999")
    m.pruefen()
    os.makedirs(ordner, mode=0o700, exist_ok=True)
    pfad = os.path.join(ordner, f"{pseudonym}_{auge}_{nr:03d}.npz")
    if os.path.exists(pfad):
        raise FileExistsError(pfad)
    np.savez(pfad, codes=m.codes, masken=m.masken, version=np.array(m.version))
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
