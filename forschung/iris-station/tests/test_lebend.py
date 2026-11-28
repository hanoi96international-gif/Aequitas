import unittest

from station import bild, lebend
from tests import synth


def _glanz(links, rechts):
    p = bild.pupille(synth.auge())
    return lebend.glanz_test(links, rechts, p.cx, p.cy, 300)


def _reihe(latenz=0.25, verengung=15.0, rauschen=0.0, fehlend=0, blitz=0.6, nur_vorher=False):
    import numpy as np
    rnd = np.random.default_rng(3)
    zeiten, d = [], []
    for i in range(100):
        t = i / 50
        x = 60.0
        if t >= blitz + latenz:
            x -= min(1.0, (t - blitz - latenz) / 0.4) * verengung
        if rauschen and (t < blitz or not nur_vorher):
            x += rnd.normal(0, rauschen)
        zeiten.append(t)
        d.append(None if i < fehlend else x)
    return zeiten, d


class GlanzTest(unittest.TestCase):
    def test_echtes_auge(self):
        e = _glanz(synth.auge(glanz=("links",)), synth.auge(glanz=("rechts",)))
        self.assertTrue(e.ok, e.gruende)

    def test_ausdruck_mit_aufgedruckten_glanzpunkten(self):
        d = synth.auge(druck_glanz=True)
        e = _glanz(d, d)
        self.assertFalse(e.ok)

    def test_ohne_glanz(self):
        e = _glanz(synth.auge(glanz=()), synth.auge(glanz=()))
        self.assertFalse(e.ok)

    def test_gleiche_spiegelung_in_beiden_bildern(self):
        # LED-Steuerung wirkungslos (z. B. Bildschleife): beide Bilder gleich
        b = synth.auge(glanz=("links",))
        self.assertFalse(_glanz(b, b).ok)

    def test_spiegelungen_zu_weit_auseinander(self):
        # flache Spiegelflaeche: Spiegelbilder weit auseinander
        e = _glanz(synth.auge(glanz=("links",), glanz_versatz=140),
                   synth.auge(glanz=("rechts",), glanz_versatz=140))
        self.assertFalse(e.ok)

    def test_vertauschte_bilder_bleiben_echt(self):
        e = _glanz(synth.auge(glanz=("rechts",)), synth.auge(glanz=("links",)))
        self.assertTrue(e.ok, e.gruende)


class ReflexTest(unittest.TestCase):
    def test_echter_reflex(self):
        e = lebend.reflex_test(*_reihe(), blitz_s=0.6)
        self.assertTrue(e.ok, e.gruende)
        self.assertGreater(e.werte["verengung"], 0.2)

    def test_kein_reflex(self):
        e = lebend.reflex_test(*_reihe(verengung=0), blitz_s=0.6)
        self.assertFalse(e.ok)

    def test_zu_schwacher_reflex(self):
        e = lebend.reflex_test(*_reihe(verengung=3), blitz_s=0.6)
        self.assertFalse(e.ok)

    def test_zu_schnell_ist_nicht_physiologisch(self):
        e = lebend.reflex_test(*_reihe(latenz=0.0), blitz_s=0.6)
        self.assertFalse(e.ok)
        self.assertTrue(any("Reaktionszeit" in g for g in e.gruende))

    def test_zu_spaet(self):
        e = lebend.reflex_test(*_reihe(latenz=0.9), blitz_s=0.6)
        self.assertFalse(e.ok)

    def test_unruhige_basis(self):
        e = lebend.reflex_test(*_reihe(rauschen=8.0), blitz_s=0.6)
        self.assertFalse(e.ok)

    def test_nur_basis_unruhig(self):
        e = lebend.reflex_test(*_reihe(rauschen=7.0, nur_vorher=True), blitz_s=0.6)
        self.assertFalse(e.ok)
        self.assertEqual(e.gruende, ["Pupille vor dem Blitz unruhig"])

    def test_zu_viele_fehlende_bilder(self):
        e = lebend.reflex_test(*_reihe(fehlend=30), blitz_s=0.6)
        self.assertFalse(e.ok)

    def test_leere_reihe(self):
        self.assertFalse(lebend.reflex_test([], [], 0.6).ok)

    def test_ungleiche_laengen(self):
        self.assertFalse(lebend.reflex_test([0.0, 0.1], [60.0], 0.6).ok)


if __name__ == "__main__":
    unittest.main()


class GlanzFremdTest(unittest.TestCase):
    def test_glanz_der_anderen_led_im_bild(self):
        # Abstand passt, aber im Bild der linken LED leuchtet auch die Stelle der rechten:
        # die Punkte haengen nicht von der LED ab (Ausdruck mit Glanzlack, Bildschleife).
        import numpy as np
        links = synth.auge(glanz=("links",))
        rechts = synth.auge(glanz=("rechts",))
        yy, xx = np.mgrid[0:960, 0:1280]
        links[((xx - 655) ** 2 + (yy - 475) ** 2) <= 9] = 235
        rechts[((xx - 625) ** 2 + (yy - 475) ** 2) <= 9] = 235
        e = _glanz(links, rechts)
        self.assertFalse(e.ok)
        self.assertTrue(any("haengt nicht von der LED ab" in g for g in e.gruende), e.gruende)
        self.assertEqual(len(e.gruende), 1, e.gruende)
