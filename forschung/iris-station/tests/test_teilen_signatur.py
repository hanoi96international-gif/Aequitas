import base64
import subprocess
import unittest

import numpy as np

from station import merkmal, signatur, teilen
from station.signatur import SignaturFehler, TpmSignierer
from station.teilen import TeilFehler
from tests import synth


class TeilenTest(unittest.TestCase):
    def test_zusammensetzen_ergibt_bits(self):
        bits = synth.merkmal().bits().astype(np.uint8)
        for n in (3, 5, 7):
            self.assertTrue(np.array_equal(teilen.zusammensetzen(teilen.aufteilen(bits, n)), bits))

    def test_unvollstaendig_ergibt_nichts(self):
        bits = synth.merkmal().bits().astype(np.uint8)
        a = teilen.aufteilen(bits, 3)
        with self.assertRaises(TeilFehler):
            teilen.zusammensetzen(a[:2])

    def test_einzelner_anteil_verraet_nichts(self):
        # Ein Anteil sieht fuer lauter 0 und lauter 1 gleich aus (gleichverteilt).
        n = 20000
        for wert in (0, 1):
            a = teilen.aufteilen(np.full(n, wert, np.uint8), 3)
            for anteil in a:
                self.assertAlmostEqual(float(anteil.mean()) / 65535, 0.5, delta=0.02)
                self.assertGreater(len(np.unique(anteil)), n // 2)

    def test_zu_wenige_betreiber(self):
        with self.assertRaises(TeilFehler):
            teilen.aufteilen(np.zeros(16, np.uint8), 2)

    def test_zu_viele_betreiber(self):
        with self.assertRaises(TeilFehler):
            teilen.aufteilen(np.zeros(16, np.uint8), 8)

    def test_keine_bits_abgewiesen(self):
        with self.assertRaises(TeilFehler):
            teilen.aufteilen(np.array([0, 1, 2], np.uint8), 3)

    def test_zu_gross_abgewiesen(self):
        with self.assertRaises(TeilFehler):
            teilen.aufteilen(np.zeros(70000, np.uint8), 3)

    def test_schluessel_streng(self):
        for falsch in ("", "zz" * 32, "ab" * 31, "ab" * 33, "ab" * 32 + "\nab"):
            with self.assertRaises(TeilFehler):
                teilen.oeffentlich_laden(falsch)
        self.assertEqual(len(teilen.oeffentlich_laden("AB" * 32)), 32)


class VerschluesselnTest(unittest.TestCase):
    def setUp(self):
        self.b = synth.betreiber_schluessel(2)
        self.anteil = np.arange(100, dtype=np.uint16)
        self.nonce = "ab" * 16

    def _ein(self):
        name, _, pub = self.b[0]
        return teilen.verschluesseln(self.anteil, bytes.fromhex(pub), self.nonce, name, 0)

    def test_hin_und_zurueck(self):
        aus = teilen.entschluesseln(self._ein(), self.b[0][1], self.nonce)
        self.assertTrue(np.array_equal(aus, self.anteil))

    def test_fremder_betreiber(self):
        with self.assertRaises(TeilFehler):
            teilen.entschluesseln(self._ein(), self.b[1][1], self.nonce)

    def test_andere_sitzung_wiederholung(self):
        with self.assertRaises(TeilFehler):
            teilen.entschluesseln(self._ein(), self.b[0][1], "cd" * 16)

    def test_umbenannter_betreiber(self):
        e = self._ein()
        e["betreiber"] = "betreiber9"
        with self.assertRaises(TeilFehler):
            teilen.entschluesseln(e, self.b[0][1], self.nonce)

    def test_manipuliert(self):
        e = self._ein()
        c = bytearray(base64.b64decode(e["chiffre"]))
        c[3] ^= 1
        e["chiffre"] = base64.b64encode(bytes(c)).decode()
        with self.assertRaises(TeilFehler):
            teilen.entschluesseln(e, self.b[0][1], self.nonce)


class _Lauf:
    def __init__(self, code=0):
        self.befehle, self.code = [], code

    def __call__(self, befehl):
        self.befehle.append(befehl)
        if befehl[0] == "tpm2_sign":
            with open(befehl[befehl.index("-o") + 1], "wb") as f:
                f.write(b"\x30\x06sig")
        return subprocess.CompletedProcess(befehl, self.code, b"", b"Fehler")


class SignaturTest(unittest.TestCase):
    def test_tpm_signiert_den_hash(self):
        lauf = _Lauf()
        s = TpmSignierer(ausfuehren=lauf).signieren(b"daten")
        self.assertEqual(s, b"\x30\x06sig")
        b = lauf.befehle[-1]
        self.assertEqual(b[0], "tpm2_sign")
        self.assertIn("-d", b)
        self.assertEqual(b[b.index("-f") + 1], "plain")

    def test_tpm_fehler_bricht_ab(self):
        with self.assertRaises(SignaturFehler):
            TpmSignierer(ausfuehren=_Lauf(code=1)).signieren(b"daten")

    def test_tpm_fehlt_bricht_ab(self):
        def fehlt(_):
            raise FileNotFoundError("tpm2_sign")
        with self.assertRaises(SignaturFehler):
            TpmSignierer(ausfuehren=fehlt).signieren(b"daten")

    def test_tpm_zeitueberschreitung_bricht_ab(self):
        def haengt(b):
            raise subprocess.TimeoutExpired(b, 30)
        with self.assertRaises(SignaturFehler):
            TpmSignierer(ausfuehren=haengt).signieren(b"daten")

    def test_ungueltiges_handle(self):
        for h in ("0x80000001", "1; rm -rf /", "0x81010001 "):
            with self.assertRaises(SignaturFehler):
                TpmSignierer(handle=h)

    def test_pruefen(self):
        s = synth.SoftwareSignierer()
        sig = s.signieren(b"inhalt")
        self.assertTrue(signatur.pruefen(s.oeffentlich_pem(), b"inhalt", sig))
        self.assertFalse(signatur.pruefen(s.oeffentlich_pem(), b"inhalT", sig))
        self.assertFalse(signatur.pruefen(synth.SoftwareSignierer().oeffentlich_pem(), b"inhalt", sig))
        self.assertFalse(signatur.pruefen("kein pem", b"inhalt", sig))
        self.assertFalse(signatur.pruefen(s.oeffentlich_pem(), b"inhalt", b"\x00" * 70))


class MerkmalTest(unittest.TestCase):
    def test_hamming(self):
        a = synth.merkmal(seed=1)
        self.assertEqual(merkmal.hamming(a, a), 0.0)
        nah = synth.merkmal(seed=1, kippen=0.1)
        self.assertAlmostEqual(merkmal.hamming(a, nah), 0.1, delta=0.02)
        self.assertGreater(merkmal.hamming(a, synth.merkmal(seed=2)), 0.4)

    def test_hamming_findet_drehung(self):
        a = synth.merkmal(seed=1)
        gedreht = merkmal.Merkmal(np.roll(a.codes, 7, axis=2), np.roll(a.masken, 7, axis=2), a.version)
        self.assertEqual(merkmal.hamming(a, gedreht), 0.0)

    def test_zu_stark_verdeckt(self):
        with self.assertRaises(merkmal.MerkmalFehler):
            synth.merkmal(verdeckt=0.6).pruefen()

    def test_bits_hin_und_zurueck(self):
        a = synth.merkmal()
        b = merkmal.Merkmal.aus_bits(a.bits(), a.codes.shape, a.version)
        self.assertTrue(np.array_equal(a.codes, b.codes) and np.array_equal(a.masken, b.masken))

    def test_zuschnitt(self):
        aus = merkmal.zuschnitt(synth.auge(), 640, 480, 300)
        self.assertEqual((aus.shape, aus.dtype), ((480, 640), np.uint8))

    def test_zuschnitt_am_rand_bricht_ab(self):
        with self.assertRaises(merkmal.MerkmalFehler):
            merkmal.zuschnitt(synth.auge(), 200, 480, 300)


if __name__ == "__main__":
    unittest.main()


class ZeilenumbruchTest(unittest.TestCase):
    """Missbrauch: ein angehaengtes \\n darf keine Pruefung passieren (re.match mit $ liesse es durch)."""

    def test_handle(self):
        with self.assertRaises(SignaturFehler):
            TpmSignierer(handle="0x81010001\n")

    def test_messung_pseudonym(self):
        import tempfile
        from station import messung
        with tempfile.TemporaryDirectory() as d, self.assertRaises(ValueError):
            messung.speichern(d, "p01\n", "rechts", 0, synth.merkmal())
