import base64
import json
import subprocess
import sys
import unittest

import numpy as np

from station.merkmal import MerkmalFehler, OpenIrisProzess
from tests import synth

BILD = np.full((480, 640), 100, np.uint8)


def antwort(d, code=0, roh=None):
    aus = roh if roh is not None else (json.dumps(d) + "\n").encode()
    return lambda befehl, eingabe, frist: subprocess.CompletedProcess(befehl, code, aus, b"")


def gut(m=None, **aendern):
    m = m or synth.merkmal()
    d = {"ok": True, "form": list(m.codes.shape), "version": m.version,
         "codes": base64.b64encode(np.packbits(m.codes.ravel())).decode(),
         "masken": base64.b64encode(np.packbits(m.masken.ravel())).decode()}
    d.update(aendern)
    return d


class DienstTest(unittest.TestCase):
    def test_gutfall_und_eingabe(self):
        m = synth.merkmal()
        gesehen = {}

        def starten(befehl, eingabe, frist):
            gesehen.update(befehl=befehl, eingabe=eingabe, frist=frist)
            return antwort(gut(m))(befehl, eingabe, frist)
        aus = OpenIrisProzess("/opt/venv/bin/python", starten=starten)(BILD, "links")
        self.assertTrue(np.array_equal(aus.codes, m.codes) and np.array_equal(aus.masken, m.masken))
        self.assertEqual(gesehen["befehl"][:2], ["/opt/venv/bin/python", "-I"])
        self.assertTrue(gesehen["befehl"][2].endswith("merkmal_dienst.py"))
        self.assertEqual(gesehen["eingabe"][:5], b"AQI1\x01")
        self.assertEqual(len(gesehen["eingabe"]), 5 + 640 * 480)
        self.assertLessEqual(gesehen["frist"], 180)

    def test_fehler_des_dienstes(self):
        with self.assertRaises(MerkmalFehler) as ctx:
            OpenIrisProzess("/p", starten=antwort({"ok": False, "fehler": "open-iris: VectorizationError"}))(BILD, "rechts")
        self.assertIn("VectorizationError", str(ctx.exception))

    def test_missbrauch_antworten(self):
        faelle = {
            "kein JSON": antwort(None, roh=b"Traceback ...\n"),
            "leer": antwort(None, code=1, roh=b""),
            "zu gross": antwort(None, roh=b"x" * (300 * 1024)),
            "ok fehlt": antwort({"form": [1]}),
            "ok als Text": antwort(gut(ok="true")),
            "Form zu gross": antwort(gut(form=[2, 16, 256, 64])),
            "Form null": antwort(gut(form=[2, 0, 256, 2])),
            "Codes zu kurz": antwort(gut(codes=base64.b64encode(b"\x00" * 10).decode())),
            "Masken zu lang": antwort(gut(masken=base64.b64encode(b"\xff" * 5000).decode())),
            "kein base64": antwort(gut(codes="%%%")),
            "Version lang": antwort(gut(version="v" * 100)),
            "Version Zahl": antwort(gut(version=1)),
            "verdeckt": antwort(gut(synth.merkmal(verdeckt=0.7))),
        }
        for name, starten in faelle.items():
            with self.subTest(name), self.assertRaises(MerkmalFehler):
                OpenIrisProzess("/p", starten=starten)(BILD, "rechts")

    def test_zeitueberschreitung(self):
        def haengt(befehl, eingabe, frist):
            raise subprocess.TimeoutExpired(befehl, frist)
        with self.assertRaises(MerkmalFehler):
            OpenIrisProzess("/p", starten=haengt)(BILD, "rechts")

    def test_eingaben_streng(self):
        for falsch in ("python3", "relativ/python", "/a\nb", None):
            with self.assertRaises(MerkmalFehler):
                OpenIrisProzess(falsch)
        d = OpenIrisProzess("/p", starten=antwort(gut()))
        with self.assertRaises(MerkmalFehler):
            d(np.zeros((480, 640), np.float32), "rechts")
        with self.assertRaises(MerkmalFehler):
            d(BILD, "beide")

    def test_echter_prozess_mit_attrappen_dienst(self):
        # Echter Unterprozess (dieses Python), Dienst gibt ein festes Merkmal zurueck.
        import os
        import tempfile
        m = synth.merkmal()
        with tempfile.TemporaryDirectory() as d:
            p = os.path.join(d, "dienst.py")
            with open(p, "w") as f:
                f.write("import sys\nroh=sys.stdin.buffer.read()\nassert roh[:4]==b'AQI1' and len(roh)==5+640*480\n"
                        f"print({json.dumps(json.dumps(gut(m)))})\n")
            aus = OpenIrisProzess(sys.executable, dienst=p)(BILD, "rechts")
        self.assertTrue(np.array_equal(aus.codes, m.codes))


class DienstSkriptTest(unittest.TestCase):
    def test_ungueltige_eingabe_wird_abgewiesen(self):
        import os
        dienst = os.path.join(os.path.dirname(os.path.dirname(os.path.abspath(__file__))), "merkmal_dienst.py")
        for eingabe in (b"", b"AQI1\x00" + b"\x00" * 10, b"XXXX\x00" + b"\x00" * 640 * 480,
                        b"AQI1\x07" + b"\x00" * 640 * 480, b"AQI1\x00" + b"\x00" * (640 * 480 + 1)):
            r = subprocess.run([sys.executable, "-I", dienst], input=eingabe, capture_output=True, timeout=60)
            self.assertNotEqual(r.returncode, 0)
            self.assertEqual(json.loads(r.stdout)["ok"], False)


if __name__ == "__main__":
    unittest.main()
