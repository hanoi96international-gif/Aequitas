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


class BetreiberTest(unittest.TestCase):
    def test_schluessel_und_anteil(self):
        from station import einrichtung
        from station.konfig import Betreiber
        with tempfile.TemporaryDirectory() as d:
            geheim = [os.path.join(d, f"b{i}.geheim") for i in range(3)]
            with redirect_stdout(io.StringIO()) as out:
                for g in geheim:
                    self.assertEqual(main(["betreiber-schluessel", "--geheim", g]), 0)
            pubs = [z.split(": ")[1] for z in out.getvalue().splitlines() if z.startswith("Oeffentlicher")]
            self.assertEqual(os.stat(geheim[0]).st_mode & 0o777, 0o600)
            with self.assertRaises(FileExistsError):      # nie ueberschreiben
                einrichtung.betreiber_schluessel(geheim[0])
            a = Aufbau()
            a.konfig.betreiber = [Betreiber(f"b{i}", p) for i, p in enumerate(pubs)]
            p = os.path.join(d, "a.json")
            with open(p, "w") as f:
                json.dump(a.lauf(), f)
            pem = os.path.join(d, "station.pem")
            with open(pem, "w") as f:
                f.write(a.signierer.oeffentlich_pem())
            with redirect_stdout(io.StringIO()) as out:
                self.assertEqual(main(["anteil-pruefen", "--datei", p, "--geheim", geheim[1], "--station-pem", pem]), 0)
            self.assertIn("Anteil 1 fuer b1", out.getvalue())
            fremd = os.path.join(d, "fremd.geheim")
            with redirect_stdout(io.StringIO()):
                einrichtung.betreiber_schluessel(fremd)
                self.assertEqual(main(["anteil-pruefen", "--datei", p, "--geheim", fremd, "--station-pem", pem]), 1)
            # Missbrauch: Aufnahme einer FREMDEN Station (selbst signiert) mit Anteilen an echte Betreiber
            falsch = Aufbau()
            falsch.konfig.betreiber = a.konfig.betreiber
            pf = os.path.join(d, "falsch.json")
            with open(pf, "w") as f:
                json.dump(falsch.lauf(), f)
            with redirect_stdout(io.StringIO()) as out:
                self.assertEqual(main(["anteil-pruefen", "--datei", pf, "--geheim", geheim[1], "--station-pem", pem]), 1)
            self.assertIn("nicht von dieser Station", out.getvalue())
            with redirect_stdout(io.StringIO()) as out:
                self.assertEqual(main(["pruefen", "--datei", pf]), 0)
            self.assertIn("ACHTUNG", out.getvalue())


class InstallationTest(unittest.TestCase):
    def test_kaputte_pruefung_zaehlt_als_fehler(self):
        from station import einrichtung

        def kaputt():
            raise RuntimeError("x")
        aus = einrichtung.installation_pruefen(pruefungen={"gut": lambda: (True, "da"), "kaputt": kaputt})
        self.assertEqual([(n, ok) for n, ok, _ in aus], [("gut", True), ("kaputt", False)])

    def test_merkmal_python_fehlt(self):
        from station import einrichtung
        ok, text = einrichtung._merkmal("/gibt/es/nicht/python")
        self.assertFalse(ok)

    def test_merkmal_python_ohne_open_iris(self):
        import sys
        from station import einrichtung
        ok, _ = einrichtung._merkmal(sys.executable)   # dieses Python hat kein open-iris
        self.assertFalse(ok)
