"""MPC-Abgleich: richtig wie im Klartext, ein Betreiber sieht nur Zufall, Grenzen halten."""
import unittest

import numpy as np

from station import abgleich, merkmal
from station.abgleich import Abgleich, Dealer, Zaehler
from tests import synth

KLEIN = (2, 4, 64, 2)     # kleine Form fuer schnelle Tests (gleiche Achsen wie open-iris)


def _additiv(z: np.ndarray) -> list[np.ndarray]:
    s0, s1 = abgleich._zufall(z.shape), abgleich._zufall(z.shape)
    return [s0, s1, (z.astype(np.int64).astype(np.uint32) - s0 - s1).astype(np.uint32)]


def _auf(x: list[np.ndarray]) -> np.ndarray:
    return x[0] ^ x[1] ^ x[2]


class KodierungTest(unittest.TestCase):
    def test_regel_gleich_hamming(self):
        """z = 4d - v > 0 entscheidet genau wie HD < 0,375 (auch nahe der Schwelle)."""
        for seed in range(40):
            a = synth.merkmal(seed=seed, form=KLEIN)
            for kippen in (0.0, 0.05, 0.3, 0.35, 0.37, 0.38, 0.4, 0.5):
                b = synth.merkmal(seed=seed, kippen=kippen, form=KLEIN)
                self.assertEqual(abgleich.klartext_treffer(a, b), merkmal.hamming(a, b) < 0.375,
                                 (seed, kippen))
            fremd = synth.merkmal(seed=seed + 500, form=KLEIN)
            self.assertEqual(abgleich.klartext_treffer(a, fremd), merkmal.hamming(a, fremd) < 0.375)

    def test_gedreht_wird_gefunden(self):
        a = synth.merkmal(seed=3, form=KLEIN)
        b = merkmal.Merkmal(np.roll(a.codes, 9, axis=2), np.roll(a.masken, 9, axis=2), a.version)
        self.assertTrue(abgleich.klartext_treffer(a, b))
        self.assertFalse(abgleich.klartext_treffer(a, b, drehungen=3))

    def test_wenig_gueltig_abgewiesen(self):
        with self.assertRaises(merkmal.MerkmalFehler):
            abgleich.gespeichert_vektor(synth.merkmal(verdeckt=0.7, form=KLEIN))


class RechnenTest(unittest.TestCase):
    def test_matmul_mod32_exakt(self):
        rnd = np.random.default_rng(1)
        a = rnd.integers(0, 2**32, (7, 300), dtype=np.uint64).astype(np.uint32)
        b = rnd.integers(0, 2**32, (300, 5), dtype=np.uint64).astype(np.uint32)
        erwartet = np.array([[sum(int(a[i, k]) * int(b[k, j]) for k in range(300)) % 2**32
                              for j in range(5)] for i in range(7)], dtype=np.uint32)
        self.assertTrue(np.array_equal(abgleich._matmul_mod32(a, b), erwartet))

    def test_zu_lang_abgewiesen(self):
        with self.assertRaises(ValueError):
            abgleich._matmul_mod32(np.zeros((1, 2**21 + 1), np.uint32), np.zeros((2**21 + 1, 1), np.uint32))

    def test_replizierte_anteile_ergeben_produkt(self):
        rnd = np.random.default_rng(2)
        v = rnd.integers(-4, 5, (6, 100)).astype(np.uint32)
        q = rnd.integers(-1, 2, (100, 3)).astype(np.uint32)
        db = [abgleich.teilen(z) for z in v]
        teile = []
        for i in range(3):
            a0 = np.stack([d[i][0] for d in db])
            a1 = np.stack([d[i][1] for d in db])
            teile.append((a0, a1))
        qa = abgleich.teilen(q)
        z = sum(abgleich.lokales_produkt(teile[i], qa[i], block=4).astype(np.uint64) for i in range(3))
        self.assertTrue(np.array_equal((z % 2**32).astype(np.uint32), (v @ q).astype(np.uint32)))

    def test_vergleich_randwerte(self):
        werte = np.array([-2**30, -81920, -2, -1, 0, 1, 2, 49152, 2**30], dtype=np.int64)
        for _ in range(3):   # mit frischen Masken
            bits = abgleich._vergleich_groesser_null(_additiv(werte[:, None]), Dealer(), Zaehler())
            self.assertTrue(np.array_equal(_auf(bits)[:, 0].astype(bool), werte > 0))

    def test_oder_baum(self):
        rnd = np.random.default_rng(3)
        for spalten in (1, 2, 5, 31):
            x = (rnd.random((20, spalten)) < 0.05).astype(np.uint8)
            x[0] = 0
            teile = abgleich._xor_teilen(x)
            erg = _auf(abgleich._oder_ueber_spalten(teile, Dealer(), Zaehler()))
            self.assertTrue(np.array_equal(erg.astype(bool), x.any(axis=1)), spalten)


class AbgleichTest(unittest.TestCase):
    def setUp(self):
        self.db = [synth.merkmal(seed=s, form=KLEIN) for s in range(12)]
        self.abgleich = Abgleich()
        for m in self.db:
            self.abgleich.einfuegen(m)

    def test_wie_klartext(self):
        anfragen = [synth.merkmal(seed=4, kippen=0.1, form=KLEIN),      # gleiches Auge, verrauscht
                    synth.merkmal(seed=4, kippen=0.36, form=KLEIN),     # nahe der Schwelle
                    synth.merkmal(seed=4, kippen=0.4, form=KLEIN),
                    synth.merkmal(seed=999, form=KLEIN)]                # fremdes Auge
        g = self.db[7]
        anfragen.append(merkmal.Merkmal(np.roll(g.codes, -11, axis=2), np.roll(g.masken, -11, axis=2), g.version))
        for q in anfragen:
            treffer, _ = self.abgleich.identifizieren(q)
            erwartet = np.array([abgleich.klartext_treffer(m, q) for m in self.db])
            self.assertTrue(np.array_equal(treffer, erwartet))
        self.assertTrue(self.abgleich.identifizieren(anfragen[0])[0][4])
        self.assertFalse(self.abgleich.identifizieren(anfragen[3])[0].any())
        self.assertTrue(self.abgleich.identifizieren(anfragen[4])[0][7])

    def test_kommunikation_unabhaengig_von_merkmalslaenge(self):
        _, zz = self.abgleich.identifizieren(self.db[0])
        # 1 maskiertes Oeffnen + 31 Uebertrags-UND + 5 ODER-Stufen + 1 Aufdecken
        self.assertEqual(zz.runden, 1 + 31 + 5 + 1)
        gross = Abgleich()
        for s in range(12):
            gross.einfuegen(synth.merkmal(seed=s, form=(2, 8, 128, 2)))
        _, zz2 = gross.identifizieren(synth.merkmal(seed=0, form=(2, 8, 128, 2)))
        self.assertEqual(zz.bytes_gesendet, zz2.bytes_gesendet)

    def test_falsche_form_abgewiesen(self):
        with self.assertRaises(ValueError):
            self.abgleich.identifizieren(synth.merkmal(seed=1, form=(2, 4, 32, 2)))
        with self.assertRaises(ValueError):
            self.abgleich.identifizieren(self.db[0], drehungen=65)
        with self.assertRaises(ValueError):
            self.abgleich.betreiber[0].einfuegen_viele(np.zeros((1, 5), np.uint32), np.zeros((1, 5), np.int64))

    def test_leere_datenbank(self):
        treffer, _ = Abgleich().identifizieren(self.db[0])
        self.assertEqual(treffer.size, 0)


class GeheimnisTest(unittest.TestCase):
    """Was ein einzelner Betreiber sieht, haengt nicht vom Merkmal ab."""

    def test_anteile_eines_betreibers_gleichverteilt(self):
        null = np.zeros(4000, np.uint32)
        echt = abgleich.gespeichert_vektor(synth.merkmal(seed=8, form=KLEIN))[:4000]
        for v in (null, echt):
            for i in range(3):
                for s in abgleich.teilen(v)[i]:
                    bits = np.unpackbits(s.view(np.uint8))
                    self.assertAlmostEqual(bits.mean(), 0.5, delta=0.01)
                    self.assertLess(np.count_nonzero(s == v), 5)

    def test_neu_geteilt_ist_unverknuepfbar(self):
        """Zweimal dasselbe Merkmal geteilt: die Anteile eines Betreibers sind verschieden."""
        v = abgleich.gespeichert_vektor(synth.merkmal(seed=8, form=KLEIN))
        a, b = abgleich.teilen(v)[0], abgleich.teilen(v)[0]
        self.assertLess(np.count_nonzero(a[0] == b[0]), 5)

    def test_geoeffnete_werte_gleichverteilt(self):
        """Das maskierte Oeffnen verraet nichts ueber z: auch fuer z = 0 sieht c zufaellig aus."""
        zz = Zaehler(mitschnitt=[])
        abgleich._vergleich_groesser_null(_additiv(np.zeros((4000, 1), np.int64)), Dealer(), zz)
        c = zz.mitschnitt[0]
        self.assertAlmostEqual(np.unpackbits(c.view(np.uint8)).mean(), 0.5, delta=0.01)
        self.assertAlmostEqual(float(((c >> np.uint32(31)) & np.uint32(1)).mean()), 0.5, delta=0.03)

    def test_nur_ein_bit_je_eintrag_aufgedeckt(self):
        a = Abgleich()
        for s in range(5):
            a.einfuegen(synth.merkmal(seed=s, form=KLEIN))
        zz = Zaehler(mitschnitt=[])
        treffer, _ = a.identifizieren(synth.merkmal(seed=2, form=KLEIN), zz=zz)
        self.assertEqual(treffer.dtype, np.bool_)
        self.assertEqual(treffer.shape, (5,))
        self.assertEqual(len(zz.mitschnitt), 1)   # nur das maskierte c, kein z, kein Abstand

    def test_zwei_betreiber_zusammen_koennen_rekonstruieren(self):
        """Dokumentiert die Grenze des Modells (ehrliche Mehrheit): zwei Betreiber zusammen sehen alles."""
        v = abgleich.gespeichert_vektor(synth.merkmal(seed=8, form=KLEIN))
        b0, b1, _ = abgleich.teilen(v)
        s0, s1 = b0
        s2 = b1[1]
        self.assertTrue(np.array_equal((s0 + s1 + s2).astype(np.uint32), v))


if __name__ == "__main__":
    unittest.main()
