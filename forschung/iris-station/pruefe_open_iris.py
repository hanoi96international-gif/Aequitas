#!/usr/bin/env python3
"""Prueft station/merkmal.py gegen das ECHTE open-iris (1.11.2, Python 3.11).

Nur die Segmentierung ist ersetzt (tests/open_iris_attrappe.py), weil ihr Modell
aus dem Netz kommt. Geprueft wird: Aufruf und Ausgabeformat stimmen, das
Merkmal hat die erwartete Form, dasselbe Auge ergibt Abstand ~0, ein anderes
Auge einen grossen Abstand, und ein Fehler von open-iris wird zu MerkmalFehler
(Abbruch), nie zu einem Merkmal.

Aufruf (im Ordner forschung/iris-station, Umgebung mit open-iris):
    python3 pruefe_open_iris.py            # mit Attrappen-Segmentierung, ohne Netz
    python3 pruefe_open_iris.py --modell   # zusaetzlich: echtes Modell (laedt von Hugging Face)
                                           # ueber den Hilfsprozess merkmal_dienst.py
"""
import os
import sys
import time

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

import numpy as np  # noqa: E402
import yaml  # noqa: E402  (kommt mit open-iris)
import iris  # noqa: E402

from station import bild, merkmal  # noqa: E402
from tests import synth  # noqa: E402


def pipeline_config():
    with open(iris.IRISPipeline.DEFAULT_PIPELINE_CFG_PATH) as f:
        cfg = yaml.safe_load(f)
    knoten = cfg["pipeline"][0]
    assert knoten["name"] == "segmentation", knoten["name"]
    knoten["algorithm"] = {"class_name": "tests.open_iris_attrappe.AttrappenSegmentierung",
                           "params": {"iris_radius": merkmal.ZIEL_IRIS_PX / 2}}
    return cfg


def ausschnitt(seed, verschiebung=(0, 0)):
    a = synth._auge(breite=1280, hoehe=960, iris=300, pupille=120, glanz=(), seed=seed, zufallsstruktur=True,
                    mitte=(640 + verschiebung[0], 480 + verschiebung[1]))
    p = bild.pupille(a)
    return merkmal.zuschnitt(a, p.cx, p.cy, 300)


def main():
    oi = merkmal.OpenIris(config=pipeline_config())
    a1 = oi(ausschnitt(3), "rechts")
    a2 = oi(ausschnitt(3, (7, -4)), "rechts")      # gleiches Auge, etwas verschoben
    b = oi(ausschnitt(11), "rechts")               # anderes Auge
    print("Form", a1.codes.shape, "Version", a1.version, "gueltig", round(float(a1.masken.mean()), 3))
    assert a1.codes.dtype == bool and a1.codes.shape == a1.masken.shape
    assert a1.codes.ndim == 4 and a1.codes.shape[-1] == 2, a1.codes.shape
    assert a1.codes.size * 2 <= 65536
    gleich, fremd = merkmal.hamming(a1, a2), merkmal.hamming(a1, b)
    print(f"Abstand gleiches Auge {gleich:.3f}, anderes Auge {fremd:.3f}")
    assert gleich < 0.2, gleich
    assert fremd > 0.35, fremd
    # Kein Auge im Bild: open-iris selbst meldet einen Fehler -> muss Abbruch werden, kein Merkmal
    try:
        oi(np.full((480, 640), 120, np.uint8), "links")
    except merkmal.MerkmalFehler as fehler:
        assert str(fehler).startswith("open-iris:"), fehler
        print("Fehlerfall ok:", fehler)
    else:
        raise AssertionError("open-iris-Fehler wurde nicht zum Abbruch")
    t = time.time()
    for _ in range(3):
        oi(ausschnitt(3), "rechts")
    print(f"Laufzeit je Merkmal (ohne Segmentierung) {(time.time() - t) / 3:.2f} s auf diesem Rechner")
    if "--modell" in sys.argv:
        # Echtes Segmentierungsmodell ueber den Hilfsprozess. Ein kuenstliches Auge
        # muss das Modell nicht erkennen; verlangt wird nur: Modell laedt, Antwort ist
        # ein gueltiges Merkmal ODER ein sauberer open-iris-Fehler.
        dienst = merkmal.OpenIrisProzess(sys.executable)
        try:
            m = dienst(ausschnitt(3), "rechts")
            print("echtes Modell: Merkmal", m.codes.shape, "gueltig", round(float(m.masken.mean()), 3))
        except merkmal.MerkmalFehler as fehler:
            assert "nicht bereit" not in str(fehler), f"Modell nicht geladen: {fehler}"
            print("echtes Modell: sauberer Abbruch:", fehler)
    print("open-iris-Pruefung ok")


if __name__ == "__main__":
    main()
