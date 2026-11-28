"""Attrappe fuer die Segmentierung von open-iris (nur pruefe_open_iris.py).

Das echte Modell kommt von Hugging Face. Damit der Mantel station/merkmal.py
auch ohne Netz gegen das ECHTE open-iris geprueft werden kann, ersetzt diese
Klasse nur den ersten Knoten: Sie findet Pupille und Iris im kuenstlichen Auge
(bekannte Geometrie) und liefert die vier Wahrscheinlichkeitskarten. Alles
danach (Konturen, Normalisierung, Filter, Iris-Code) ist der echte Code.
"""
import numpy as np
import iris
from iris.io.dataclasses import IRImage, SegmentationMap

from station import bild


class AttrappenSegmentierung(iris.Algorithm):
    class Parameters(iris.Algorithm.Parameters):
        iris_radius: float

    __parameters_type__ = Parameters

    def __init__(self, iris_radius: float = 110.0):
        super().__init__(iris_radius=iris_radius)

    def run(self, image: IRImage) -> SegmentationMap:
        g = image.img_data.astype(np.float32)
        h, w = g.shape
        p = bild.pupille(g)
        karten = np.zeros((h, w, 4), np.float32)
        if p is not None:
            yy, xx = np.mgrid[0:h, 0:w]
            r2 = (xx - p.cx) ** 2 + (yy - p.cy) ** 2
            karten[..., 0] = (((xx - p.cx) / (2.6 * self.params.iris_radius)) ** 2
                              + ((yy - p.cy) / (1.4 * self.params.iris_radius)) ** 2) <= 1
            karten[..., 1] = r2 <= self.params.iris_radius ** 2
            karten[..., 2] = r2 <= (p.breite / 2) ** 2
        return SegmentationMap(predictions=karten, index2class={0: "eyeball", 1: "iris", 2: "pupil", 3: "eyelashes"})
