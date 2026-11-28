import io
import json
import os
import tempfile
import unittest
from contextlib import redirect_stderr, redirect_stdout

from station.__main__ import main
from tests import synth
from tests.test_ablauf import Aufbau


class BefehlszeileTest(unittest.TestCase):
    def test_pruefen(self):
        a = Aufbau()
        auf = a.lauf()
        with tempfile.TemporaryDirectory() as d:
            p = os.path.join(d, "a.json")
            with open(p, "w") as f:
                json.dump(auf, f)
            pem = os.path.join(d, "s.pem")
            with open(pem, "w") as f:
                f.write(a.signierer.oeffentlich_pem())
            with redirect_stdout(io.StringIO()):
                self.assertEqual(main(["pruefen", "--datei", p, "--station-pem", pem]), 0)
            auf["inhalt"]["auge"] = "links"
            with open(p, "w") as f:
                json.dump(auf, f)
            with redirect_stdout(io.StringIO()):
                self.assertEqual(main(["pruefen", "--datei", p]), 1)

    def test_auswerten(self):
        from station import messung
        with tempfile.TemporaryDirectory() as d:
            for i in range(2):
                messung.speichern(d, f"p{i}", "rechts", 0, synth.merkmal(seed=i))
                messung.speichern(d, f"p{i}", "rechts", 1, synth.merkmal(seed=i, kippen=0.05))
            out = io.StringIO()
            with redirect_stdout(out):
                self.assertEqual(main(["auswerten", "--ordner", d]), 0)
            self.assertEqual(json.loads(out.getvalue())["identitaeten"], 2)

    def test_unbekannter_befehl(self):
        with redirect_stderr(io.StringIO()), self.assertRaises(SystemExit):
            main(["loeschen"])


if __name__ == "__main__":
    unittest.main()
