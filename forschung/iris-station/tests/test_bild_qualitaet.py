import unittest

import numpy as np

from station import bild, qualitaet
from station.bild import BildFehler
from tests import synth


class BildTest(unittest.TestCase):
    def test_pupille_gefunden(self):
        p = bild.pupille(synth.auge())
        self.assertIsNotNone(p)
        self.assertAlmostEqual(p.cx, 640, delta=4)
        self.assertAlmostEqual(p.cy, 480, delta=4)
        self.assertAlmostEqual(p.durchmesser, 120, delta=6)
        self.assertFalse(p.beruehrt_rand)

    def test_durchmesser_folgt_der_pupille(self):
        gross = bild.pupille(synth.auge(breite=640, hoehe=480, iris=150, pupille=60, glanz_versatz=8))
        klein = bild.pupille(synth.auge(breite=640, hoehe=480, iris=150, pupille=48, glanz_versatz=8))
        self.assertGreater(gross.durchmesser - klein.durchmesser, 8)

    def test_kein_auge_keine_pupille(self):
        self.assertIsNone(bild.pupille(np.full((480, 640), 120, np.uint8)))

    def test_zu_grosses_bild_abgewiesen(self):
        with self.assertRaises(BildFehler):
            bild.grau(np.zeros((3000, 5000), np.uint8))

    def test_falsche_form_abgewiesen(self):
        with self.assertRaises(BildFehler):
            bild.grau(np.zeros((10, 10, 3, 2), np.uint8))

    def test_skalieren_form(self):
        self.assertEqual(bild.skalieren(np.ones((100, 50), np.float32), 640, 480).shape, (480, 640))


class QualitaetTest(unittest.TestCase):
    def test_gutes_bild(self):
        q = qualitaet.pruefen(synth.auge(), 300, 5.0)
        self.assertTrue(q.ok, q.gruende)

    def test_unscharf_faellt(self):
        q = qualitaet.pruefen(synth.auge(unschaerfe=7), 300, 5.0)
        self.assertFalse(q.ok)
        self.assertTrue(any("unscharf" in g for g in q.gruende))

    def test_uebersteuert_faellt(self):
        q = qualitaet.pruefen(synth.auge(hell=3.0), 300, 5.0)
        self.assertFalse(q.ok)

    def test_zu_dunkel_faellt(self):
        q = qualitaet.pruefen(synth.auge(hell=0.1), 300, 5.0)
        self.assertFalse(q.ok)

    def test_auge_am_rand_faellt(self):
        # Iris ragt links aus dem Bild (Mitte 150 px vom Rand, Radius 150 px)
        q = qualitaet.pruefen(synth.auge(mitte=(150, 480)), 300, 5.0)
        self.assertFalse(q.ok)
        self.assertTrue(any("nicht ganz im Bild" in g or "Pupille" in g for g in q.gruende), q.gruende)

    def test_auge_knapp_im_bild_ok(self):
        q = qualitaet.pruefen(synth.auge(mitte=(200, 480)), 300, 5.0)
        self.assertTrue(q.ok, q.gruende)

    def test_unnatuerliches_verhaeltnis_faellt(self):
        # Pupille fast so gross wie die Iris: z. B. Attrappe oder falsche Kalibrierung
        q = qualitaet.pruefen(synth.auge(pupille=260), 300, 5.0)
        self.assertFalse(q.ok)

    def test_leeres_bild_faellt(self):
        q = qualitaet.pruefen(np.full((960, 1280), 100, np.uint8), 300, 5.0)
        self.assertFalse(q.ok)
        self.assertIn("keine Pupille gefunden", q.gruende)


if __name__ == "__main__":
    unittest.main()
