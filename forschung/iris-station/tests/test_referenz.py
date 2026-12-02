"""Referenzgeraet gegen Eigenbau (MESSPROTOKOLL Teil D): Bilder einlesen, Messgroessen
nach ISO/IEC 29794-6, Vergleich und Sollwerte. Mit Missbrauchsfaellen: falsche oder
manipulierte Bilddateien, falsche Kalibrierung, zu wenige Daten, kaputte Messwerte."""
import io
import json
import os
import tempfile
import unittest
from contextlib import redirect_stderr, redirect_stdout

import numpy as np

from station import messung, qualitaet
from station.__main__ import main
from station.einlesen import BildFehler, bild_lesen
from tests import synth


def _schreiben(d, name, daten):
    p = os.path.join(d, name)
    with open(p, "wb") as f:
        f.write(daten)
    return p


def _pgm(breite=640, hoehe=480, hoechst=255, pixel=None, kopf=None):
    k = kopf if kopf is not None else f"P5\n# Referenz\n{breite} {hoehe}\n{hoechst}\n".encode()
    return k + (pixel if pixel is not None else bytes(range(256)) * (breite * hoehe // 256))


def _referenzbild():
    return synth.auge(breite=640, hoehe=480, iris=220, pupille=90, glanz_versatz=8)[:, :, 0].copy()


class BildLesenTest(unittest.TestCase):
    def test_raw_und_pgm(self):
        with tempfile.TemporaryDirectory() as d:
            b = bild_lesen(_schreiben(d, "a.raw", bytes(640 * 480)))
            self.assertEqual((b.shape, b.dtype), ((480, 640), np.uint8))
            b = bild_lesen(_schreiben(d, "a.pgm", _pgm()))
            self.assertEqual(int(b[0, 1]), 1)

    def test_missbrauch_falsche_dateien(self):
        with tempfile.TemporaryDirectory() as d:
            faelle = {
                "kurz.raw": bytes(640 * 480 - 1),
                "lang.raw": bytes(640 * 480 + 1),
                "klein.pgm": _pgm(breite=320, hoehe=240, pixel=bytes(320 * 240)),
                "16bit.pgm": _pgm(hoechst=65535),
                "ascii.pgm": b"P2\n640 480\n255\n" + b"0 " * 10,
                "abgeschnitten.pgm": _pgm(pixel=bytes(640 * 480 - 1)),
                "angehaengt.pgm": _pgm(pixel=bytes(640 * 480 + 5)),
                "bild.bmp": b"BM" + bytes(640 * 480),
                "riesig.raw": bytes((1 << 20) + 1),
            }
            for name, daten in faelle.items():
                with self.assertRaises(BildFehler, msg=name):
                    bild_lesen(_schreiben(d, name, daten))
            with self.assertRaises(BildFehler):
                bild_lesen(os.path.join(d, "gibt-es-nicht.raw"))


class IsoQualitaetTest(unittest.TestCase):
    def test_messgroessen_bei_jeder_aufnahme(self):
        q = qualitaet.pruefen(synth.auge(), 300, 5.0)
        self.assertTrue(q.ok)
        iso = q.werte["iso_29794_6"]
        self.assertEqual(set(iso), {"graustufen_bits", "kontrast_iris_pupille", "kontrast_iris_sklera",
                                    "pupille_rundheit", "randabstand", "pupille_zu_iris"})
        self.assertGreater(iso["kontrast_iris_pupille"], 0.5)    # Iris deutlich heller als Pupille
        self.assertGreater(iso["kontrast_iris_sklera"], 0.0)     # Haut/Sklera heller als der Irisrand
        self.assertGreater(iso["pupille_rundheit"], 0.9)
        self.assertGreater(iso["randabstand"], 1.0)

    def test_messgroessen_reagieren(self):
        gut = qualitaet.pruefen(synth.auge(), 300, 5.0).werte["iso_29794_6"]
        unscharf = qualitaet.pruefen(synth.auge(unschaerfe=7), 300, 5.0).werte["iso_29794_6"]
        rand = qualitaet.pruefen(synth.auge(mitte=(200, 480)), 300, 5.0).werte["iso_29794_6"]
        self.assertLess(unscharf["graustufen_bits"], gut["graustufen_bits"] - 1.0)
        self.assertLess(rand["randabstand"], gut["randabstand"])

    def test_glanzpunkte_verfaelschen_kontrast_nicht(self):
        # Glanzpunkte der LEDs liegen in der Pupille; sie duerfen Kontrast und Graustufen nicht heben
        mit = qualitaet.pruefen(synth.auge(), 300, 5.0).werte["iso_29794_6"]
        ohne = qualitaet.pruefen(synth.auge(glanz=()), 300, 5.0)
        ohne_iso = qualitaet.iso_werte(qualitaet.b.grau(synth.auge(glanz=())), ohne.pupille, 300)
        self.assertAlmostEqual(mit["kontrast_iris_pupille"], ohne_iso["kontrast_iris_pupille"], delta=0.005)

    def test_missbrauch_kalibrierung_zu_klein(self):
        # iris_px falsch klein eingetragen: die Station haette zu wenig Aufloesung -> Sperre
        q = qualitaet.pruefen(synth.auge(), 199, 5.0)
        self.assertFalse(q.ok)
        self.assertTrue(any("Sollwert" in g for g in q.gruende))
        self.assertTrue(qualitaet.pruefen(synth.auge(), 200, 5.0).ok)

    def test_ohne_pupille_keine_messgroessen(self):
        q = qualitaet.pruefen(np.full((960, 1280), 100, np.uint8), 300, 5.0)
        self.assertFalse(q.ok)
        self.assertNotIn("iso_29794_6", q.werte)


def _gruppen(n, kippen, verdeckt=0.05, je=3, versatz=0):
    """n Augen (seed = Identitaet), je Auge `je` Aufnahmen; jede Aufnahme kippt eigene,
    zufaellige Bits mit Wahrscheinlichkeit `kippen` (wie Rauschen je Aufnahme)."""
    from station.merkmal import Merkmal
    aus = {}
    for i in range(n):
        auge = synth.merkmal(seed=100 + i, verdeckt=verdeckt)
        ms = []
        for k in range(versatz, versatz + je):
            rnd = np.random.default_rng((i, k, int(kippen * 1000)))
            ms.append(Merkmal(auge.codes ^ (rnd.random(auge.codes.shape) < kippen), auge.masken.copy(), auge.version))
        aus[f"p{i}_rechts"] = ms
    return aus


class VergleichTest(unittest.TestCase):
    def test_gleichwertig(self):
        aus = messung.vergleichen(_gruppen(5, 0.08), _gruppen(5, 0.06, versatz=1))
        self.assertIs(aus["gleichwertig"], True)
        self.assertEqual(aus["geraeteuebergreifend"]["gemeinsame_augen"], 5)
        self.assertLess(aus["geraeteuebergreifend"]["echt_mittel"], 0.2)
        self.assertGreater(aus["geraeteuebergreifend"]["fremd_kleinster"], 0.4)

    def test_schlechter_eigenbau_nicht_gleichwertig(self):
        aus = messung.vergleichen(_gruppen(5, 0.30), _gruppen(5, 0.06))
        self.assertIs(aus["gleichwertig"], False)
        self.assertFalse(aus["erfuellt"]["echt_mittel"])

    def test_missbrauch_eigenbau_verwechselt_augen(self):
        # Echt-Werte gut, aber zwei verschiedene Augen sehen fast gleich aus -> nicht gleichwertig
        eig = _gruppen(5, 0.06)
        eig["p1_rechts"] = [m for m in _gruppen(1, 0.10)["p0_rechts"]]
        aus = messung.vergleichen(eig, _gruppen(5, 0.06))
        self.assertTrue(aus["erfuellt"]["echt_mittel"])
        self.assertFalse(aus["erfuellt"]["fremd_kleinster"])
        self.assertIs(aus["gleichwertig"], False)

    def test_missbrauch_zu_wenige_daten_kein_urteil(self):
        # Nie "gleichwertig" aus Mangel an Daten
        self.assertIsNone(messung.vergleichen(_gruppen(4, 0.0), _gruppen(5, 0.0))["gleichwertig"])
        self.assertIsNone(messung.vergleichen(_gruppen(5, 0.0, je=1), _gruppen(5, 0.0))["gleichwertig"])
        self.assertIsNone(messung.vergleichen({}, {})["gleichwertig"])


def _werte(name, x):
    return {"qualitaet": {"iso_29794_6": {name: x}}} if name != "nutzbare_iris" else {"qualitaet": {name: x}}


class SollwerteTest(unittest.TestCase):
    def test_vorschlag_aus_der_referenz(self):
        ref = [_werte("graustufen_bits", 6.0 + i / 10) for i in range(20)]
        eig = [_werte("graustufen_bits", x) for x in (5.0, 6.5, 7.0, 7.5)]
        s = messung.sollwerte(ref, eig)["graustufen_bits"]
        self.assertAlmostEqual(s["mindestens"], float(np.quantile([6.0 + i / 10 for i in range(20)], 0.05)), places=3)
        self.assertEqual(s["eigenbau_erreicht"], 0.75)
        s = messung.sollwerte([_werte("nutzbare_iris", 0.8)] * 12)["nutzbare_iris"]
        self.assertEqual(s["mindestens"], 0.8)

    def test_missbrauch_zu_wenige_und_unsinnige_werte(self):
        self.assertIsNone(messung.sollwerte([_werte("graustufen_bits", 7.0)] * 9)["graustufen_bits"]["mindestens"])
        unsinn = [_werte("graustufen_bits", x) for x in (float("nan"), float("inf"), True, "7", None, [7])] * 3
        s = messung.sollwerte(unsinn)["graustufen_bits"]
        self.assertEqual((s["n_referenz"], s["mindestens"]), (0, None))
        self.assertEqual(messung.sollwerte([{"qualitaet": 5}, "kein dict", {}])["randabstand"]["n_referenz"], 0)


class SpeichernTest(unittest.TestCase):
    def test_werte_mit_ablegen_und_lesen(self):
        with tempfile.TemporaryDirectory() as d:
            messung.speichern(d, "p1", "rechts", 0, synth.merkmal(seed=1), {"qualitaet": {"nutzbare_iris": 0.9}})
            messung.speichern(d, "p1", "rechts", 1, synth.merkmal(seed=1))   # ohne Werte wie bisher
            self.assertEqual(len(messung.laden(d)["p1_rechts"]), 2)
            self.assertEqual(messung.laden_werte(d), [{"qualitaet": {"nutzbare_iris": 0.9}}])

    def test_missbrauch_riesige_werte_und_kaputte_datei(self):
        with tempfile.TemporaryDirectory() as d:
            with self.assertRaises(ValueError):
                messung.speichern(d, "p1", "rechts", 0, synth.merkmal(), {"x": "a" * (messung.MAX_WERTE_BYTES + 1)})
            m = synth.merkmal()
            np.savez(os.path.join(d, "p2_rechts_000.npz"), codes=m.codes, masken=m.masken,
                     version=np.array(m.version), werte=np.array("{kein json"))
            self.assertEqual(messung.laden_werte(d), [])


class ReferenzEinlesenTest(unittest.TestCase):
    def test_einlesen_legt_merkmal_und_werte_ab(self):
        with tempfile.TemporaryDirectory() as d:
            pfad, werte = messung.referenz_einlesen(d, "p1", "links", 0, _referenzbild(), 220.0,
                                                    lambda bild, auge: synth.merkmal(seed=7))
            self.assertTrue(os.path.exists(pfad))
            self.assertEqual(werte["geraet"], "referenz")
            self.assertIn("iso_29794_6", werte["qualitaet"])
            self.assertAlmostEqual(werte["qualitaet"]["nutzbare_iris"], 0.95, delta=0.05)
            self.assertEqual(messung.laden_werte(d)[0]["geraet"], "referenz")

    def test_missbrauch_falsches_bild_oder_kalibrierung(self):
        fn = lambda bild, auge: synth.merkmal()   # noqa: E731
        with tempfile.TemporaryDirectory() as d:
            for bild in (np.zeros((960, 1280), np.uint8), np.zeros((480, 640), np.uint16),
                         np.zeros((480, 640, 3), np.uint8), [[0]]):
                with self.assertRaises(ValueError):
                    messung.referenz_einlesen(d, "p1", "links", 0, bild, 220.0, fn)
            for iris in (50.0, 1000.0, float("nan")):
                with self.assertRaises(ValueError):
                    messung.referenz_einlesen(d, "p1", "links", 0, _referenzbild(), iris, fn)
            self.assertEqual(os.listdir(d), [])


class BefehleTest(unittest.TestCase):
    def test_einlesen_nur_mit_einwilligung_und_gueltigem_bild(self):
        with tempfile.TemporaryDirectory() as d:
            raw = _schreiben(d, "a.raw", bytes(10))
            basis = ["einlesen", "--ordner", os.path.join(d, "ref"), "--pseudonym", "p1", "--auge", "links",
                     "--nr", "0", "--bild", raw, "--iris-px", "220"]
            with redirect_stderr(io.StringIO()):
                self.assertEqual(main(basis), 2)
                self.assertEqual(main(basis + ["--einwilligung-liegt-vor"]), 1)   # Bild falsch: nichts abgelegt
            self.assertFalse(os.path.exists(os.path.join(d, "ref")))

    def test_vergleichen(self):
        with tempfile.TemporaryDirectory() as d:
            eig, ref = os.path.join(d, "eig"), os.path.join(d, "ref")
            for ordner, kippen in ((eig, 0.08), (ref, 0.06)):
                for schluessel, ms in _gruppen(5, kippen).items():
                    p, auge = schluessel.split("_")
                    for k, m in enumerate(ms):
                        messung.speichern(ordner, p, auge, k, m, {"qualitaet": {"nutzbare_iris": 0.9 + k / 100}})
            out = io.StringIO()
            with redirect_stdout(out):
                self.assertEqual(main(["vergleichen", "--eigenbau", eig, "--referenz", ref]), 0)
            aus = json.loads(out.getvalue())
            self.assertIs(aus["gleichwertig"], True)
            self.assertEqual(aus["sollwerte"]["nutzbare_iris"]["n_referenz"], 15)
            self.assertEqual(aus["sollwerte"]["nutzbare_iris"]["eigenbau_erreicht"], 1.0)



class AblaufTest(unittest.TestCase):
    def test_signierte_aufnahme_traegt_messgroessen(self):
        from tests.test_ablauf import Aufbau
        q = Aufbau().lauf()["inhalt"]["qualitaet"]
        self.assertIn("iso_29794_6", q)
        self.assertAlmostEqual(q["nutzbare_iris"], 0.95, delta=0.05)
        self.assertGreaterEqual(q["iris_px"], qualitaet.IRIS_MIN_PX)


if __name__ == "__main__":
    unittest.main()
