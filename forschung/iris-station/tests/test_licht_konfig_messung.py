import json
import os
import tempfile
import threading
import time
import unittest

from station import konfig, messung
from station.licht import Leuchten
from tests import synth


def _leuchten(max_an_s=10.0):
    log = []
    return Leuchten(ausgang=lambda pin: synth.FakeAusgang(pin, log), max_an_s=max_an_s), log


class LichtTest(unittest.TestCase):
    def test_start_alles_aus(self):
        led, log = _leuchten()
        self.assertTrue(all(not an for _, an in log))
        self.assertFalse(any(led.ist_an(n) for n in ("ir_links", "ir_rechts", "weiss", "rot")))

    def test_notaus_nach_frist(self):
        led, _ = _leuchten(max_an_s=0.05)
        led.setzen(ir_links=True)
        self.assertTrue(led.ist_an("ir_links"))
        time.sleep(0.2)
        self.assertFalse(led.ist_an("ir_links"))

    def test_fehler_im_block_schaltet_aus(self):
        led, _ = _leuchten()
        with self.assertRaises(RuntimeError):
            with led:
                led.setzen(ir_links=True, ir_rechts=True, weiss=True)
                raise RuntimeError("Absturz")
        self.assertFalse(any(led.ist_an(n) for n in ("ir_links", "ir_rechts", "weiss")))

    def test_unbekannte_led(self):
        led, _ = _leuchten()
        with self.assertRaises(ValueError):
            led.setzen(laser=True)
        self.assertFalse(led.ist_an("ir_links"))

    def test_frist_nicht_ueber_grenze(self):
        with self.assertRaises(ValueError):
            _leuchten(max_an_s=60.0)

    def test_nebenlaeufig(self):
        led, _ = _leuchten(max_an_s=0.01)

        def schalten():
            for _ in range(200):
                led.setzen(ir_links=True)
                led.setzen(ir_links=False)
        ts = [threading.Thread(target=schalten) for _ in range(4)]
        for t in ts:
            t.start()
        for t in ts:
            t.join()
        led.alle_aus()
        self.assertFalse(led.ist_an("ir_links"))


class KonfigTest(unittest.TestCase):
    def test_standard_gueltig(self):
        self.assertIsInstance(konfig.aus_dict({}), konfig.Konfig)

    def test_unbekanntes_feld(self):
        with self.assertRaises(konfig.KonfigFehler):
            konfig.aus_dict({"belichtung": 5000})

    def test_grenzen(self):
        for d in ({"belichtung_us": 1_000_000}, {"belichtung_us": 5000.5}, {"verstaerkung": True},
                  {"fokus_dioptrien": -1}, {"farb_gewinne": [1.0]}, {"farb_gewinne": [1.0, 99]},
                  {"still_groesse": [10000, 100]}, {"iris_px": "300"}):
            with self.assertRaises(konfig.KonfigFehler, msg=d):
                konfig.aus_dict(d)

    def test_betreiber(self):
        b = synth.betreiber_schluessel(3)
        k = konfig.aus_dict({"betreiber": [{"name": n, "pub_hex": p} for n, _, p in b]})
        self.assertEqual(len(k.betreiber), 3)
        for falsch in ([{"name": "a", "pub_hex": "00"}],
                       [{"name": "a|b", "pub_hex": b[0][2]}],
                       [{"name": "a", "pub_hex": b[0][2]}, {"name": "a", "pub_hex": b[1][2]}],
                       [{"name": "a", "pub_hex": b[0][2], "rolle": "x"}],
                       [{"name": f"b{i}", "pub_hex": b[0][2]} for i in range(8)]):
            with self.assertRaises(Exception, msg=falsch):
                konfig.aus_dict({"betreiber": falsch})

    def test_merkmal_python(self):
        self.assertEqual(konfig.aus_dict({"merkmal_python": "/home/a/iris-venv/bin/python"}).merkmal_python,
                         "/home/a/iris-venv/bin/python")
        self.assertEqual(konfig.aus_dict({"merkmal_python": ""}).merkmal_python, "")
        for falsch in ("python3", "~/venv/bin/python", "/a\nb", 3, "/" + "a" * 300):
            with self.assertRaises(konfig.KonfigFehler, msg=falsch):
                konfig.aus_dict({"merkmal_python": falsch})

    def test_beispiel_datei_gueltig(self):
        import pathlib
        p = pathlib.Path(__file__).resolve().parent.parent / "station.beispiel.json"
        self.assertTrue(konfig.laden(str(p)).merkmal_python.startswith("/"))

    def test_datei_zu_gross(self):
        with tempfile.TemporaryDirectory() as d:
            p = os.path.join(d, "k.json")
            with open(p, "w") as f:
                f.write(json.dumps({"min_schaerfe": 1.0}) + " " * 70000)
            with self.assertRaises(konfig.KonfigFehler):
                konfig.laden(p)

    def test_speichern_laden(self):
        with tempfile.TemporaryDirectory() as d:
            p = os.path.join(d, "k.json")
            k = konfig.Konfig(fokus_dioptrien=13.0)
            konfig.speichern(k, p)
            self.assertEqual(konfig.laden(p).fokus_dioptrien, 13.0)


class MessungTest(unittest.TestCase):
    def test_auswertung(self):
        gruppen = {}
        for person in range(4):
            gruppen[f"p{person}_rechts"] = [synth.merkmal(seed=person * 10, kippen=0.0),
                                            synth.merkmal(seed=person * 10, kippen=0.08)]
        r = messung.auswerten(gruppen, verschiebung=2)
        self.assertEqual(r["echt_vergleiche"], 4)
        self.assertEqual(r["fremd_vergleiche"], 6 * 4)
        self.assertLess(r["echt_mittel"], 0.15)
        self.assertGreater(r["fremd_mittel"], 0.4)
        z = {x["schwelle"]: x for x in r["schwellen"]}
        self.assertEqual(z[0.32]["fnmr"], 0.0)
        self.assertEqual(z[0.32]["fmr"], 0.0)
        self.assertAlmostEqual(r["fmr_belegt_unter"], 3 / 24)

    def test_speichern_streng(self):
        with tempfile.TemporaryDirectory() as d:
            m = synth.merkmal()
            pfad = messung.speichern(d, "p01", "rechts", 0, m)
            self.assertEqual(os.stat(pfad).st_mode & 0o777, 0o600)
            with self.assertRaises(FileExistsError):
                messung.speichern(d, "p01", "rechts", 0, m)
            for name in ("../x", "Max Mustermann", "", "a" * 17):
                with self.assertRaises(ValueError):
                    messung.speichern(d, name, "rechts", 1, m)
            g = messung.laden(d)
            self.assertEqual(list(g), ["p01_rechts"])


if __name__ == "__main__":
    unittest.main()
