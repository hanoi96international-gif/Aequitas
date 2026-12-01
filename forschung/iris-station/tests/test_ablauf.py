import base64
import copy
import json
import unittest

import numpy as np

from station import ablauf, merkmal, teilen
from station.ablauf import Abbruch
from station.konfig import Betreiber, Konfig
from station.licht import Leuchten
from tests import synth

NONCE = "0123456789abcdef" * 2


class Aufbau:
    def __init__(self, art="echt", reflex=True, latenz=0.25, betreiber=3, signierer=None, merkmal_fn=None):
        self.log = []
        self.led = Leuchten(ausgang=lambda pin: synth.FakeAusgang(pin, self.log))
        self.kamera = synth.FakeKamera(self.led, art=art, reflex=reflex, latenz=latenz)
        self.schluessel = synth.betreiber_schluessel(betreiber)
        self.konfig = Konfig(iris_px=300.0, min_schaerfe=5.0,
                             betreiber=[Betreiber(n, p) for n, _, p in self.schluessel])
        self.signierer = signierer or synth.SoftwareSignierer()
        self.erwartet = synth.merkmal(seed=42)
        self.eingaben = []

        def fn(bild640, auge):
            self.eingaben.append((bild640.shape, bild640.dtype, auge))
            return merkmal.Merkmal(self.erwartet.codes.copy(), self.erwartet.masken.copy(), "v2.1")
        self.merkmal_fn = merkmal_fn or fn

    def lauf(self, nonce=NONCE, auge="rechts"):
        return ablauf.aufnehmen(self.kamera, self.led, self.merkmal_fn, self.signierer, self.konfig,
                                nonce, auge, jetzt=lambda: 1_800_000_000)

    def alles_aus(self):
        return not any(self.led.ist_an(n) for n in ("ir_links", "ir_mitte", "ir_rechts", "weiss", "rot"))


class AblaufGutfall(unittest.TestCase):
    def test_aufnahme_vollstaendig(self):
        a = Aufbau()
        auf = a.lauf()
        self.assertTrue(a.alles_aus())
        self.assertTrue(ablauf.aufnahme_pruefen(auf))
        self.assertTrue(ablauf.aufnahme_pruefen(auf, a.signierer.oeffentlich_pem()))
        self.assertEqual(a.eingaben, [((480, 640), np.uint8, "rechts")])
        inhalt = auf["inhalt"]
        self.assertEqual(inhalt["nonce"], NONCE)
        self.assertEqual(len(inhalt["anteile"]), 3)
        self.assertTrue(inhalt["lebend"]["reflex"]["verengung"] >= 0.10)
        # Die Betreiber setzen zusammen das Merkmal wieder zusammen
        anteile = [teilen.entschluesseln(e, a.schluessel[i][1], NONCE) for i, e in enumerate(inhalt["anteile"])]
        bits = teilen.zusammensetzen(anteile)
        m = merkmal.Merkmal.aus_bits(bits, tuple(inhalt["merkmal"]["form"]), inhalt["merkmal"]["version"])
        self.assertTrue(np.array_equal(m.codes, a.erwartet.codes))
        self.assertTrue(np.array_equal(m.masken, a.erwartet.masken))

    def test_kein_klartext_merkmal_in_der_aufnahme(self):
        a = Aufbau()
        text = json.dumps(a.lauf())
        roh = base64.b64encode(np.packbits(a.erwartet.codes.ravel()).tobytes()).decode()
        self.assertNotIn(roh[:40], text)
        for schluessel in ("codes", "masken", "bild"):
            self.assertNotIn(f'"{schluessel}"', text)


class AblaufMissbrauch(unittest.TestCase):
    def _abbruch(self, a, stufe, **kw):
        with self.assertRaises(Abbruch) as ctx:
            a.lauf(**kw)
        self.assertEqual(ctx.exception.stufe, stufe, ctx.exception.gruende)
        self.assertTrue(a.alles_aus(), "LEDs nach Abbruch nicht aus")
        return ctx.exception

    def test_ausdruck(self):
        self._abbruch(Aufbau(art="druck"), "lebend_glanz")

    def test_attrappe_ohne_reflex(self):
        self._abbruch(Aufbau(reflex=False), "lebend_reflex")

    def test_reflex_zu_schnell(self):
        self._abbruch(Aufbau(latenz=0.0), "lebend_reflex")

    def test_unscharf(self):
        self._abbruch(Aufbau(art="unscharf"), "qualitaet")

    def test_kamera_liefert_nichts(self):
        self._abbruch(Aufbau(art="stumm"), "qualitaet")

    def test_nonce_ungueltig_vor_jedem_licht(self):
        for n in ("", "kurz", "XY" * 16, "ab" * 65, NONCE + "\n", None):
            a = Aufbau()
            self._abbruch(a, "eingabe", nonce=n)
            self.assertEqual(a.kamera.standbilder, 0)
            self.assertFalse(any(an for _, an in a.log), "Licht vor der Eingabepruefung")

    def test_falsches_auge(self):
        self._abbruch(Aufbau(), "eingabe", auge="beide")

    def test_zu_wenige_betreiber(self):
        a = Aufbau(betreiber=2)
        self._abbruch(a, "eingabe")
        self.assertEqual(a.kamera.standbilder, 0)

    def test_tpm_kaputt_vor_der_aufnahme(self):
        class Tot(synth.SoftwareSignierer):
            def oeffentlich_pem(self):
                raise RuntimeError("kein TPM")
        a = Aufbau(signierer=Tot())
        self._abbruch(a, "signatur")
        self.assertEqual(a.kamera.standbilder, 0)

    def test_tpm_faellt_beim_signieren(self):
        self._abbruch(Aufbau(signierer=synth.SoftwareSignierer(kaputt=True)), "signatur")

    def test_merkmal_fehler(self):
        def fn(*_):
            raise merkmal.MerkmalFehler("open-iris: Segmentierung")
        self._abbruch(Aufbau(merkmal_fn=fn), "merkmal")

    def test_merkmal_zu_stark_verdeckt(self):
        self._abbruch(Aufbau(merkmal_fn=lambda *_: synth.merkmal(verdeckt=0.7)), "merkmal")

    def test_absturz_mitten_drin_schaltet_licht_aus(self):
        a = Aufbau()

        def kaputt(*_):
            raise OSError("Kamera weg")
        a.kamera.serie = kaputt
        with self.assertRaises(OSError):
            a.lauf()
        self.assertTrue(a.alles_aus())

    def test_veraenderte_aufnahme_faellt_durch(self):
        a = Aufbau()
        auf = a.lauf()
        for pfad, wert in ((("inhalt", "nonce"), "ff" * 16), (("inhalt", "auge"), "links"),
                           (("inhalt", "zeit_unix"), 1), (("inhalt", "lebend"), {})):
            k = copy.deepcopy(auf)
            k[pfad[0]][pfad[1]] = wert
            self.assertFalse(ablauf.aufnahme_pruefen(k), pfad)
        fremd = synth.SoftwareSignierer()
        k = copy.deepcopy(auf)
        k["station_pub_pem"] = fremd.oeffentlich_pem()
        self.assertFalse(ablauf.aufnahme_pruefen(k))
        self.assertFalse(ablauf.aufnahme_pruefen(auf, fremd.oeffentlich_pem()))
        self.assertFalse(ablauf.aufnahme_pruefen({"inhalt": {}}))

    def test_anteile_sind_an_die_sitzung_gebunden(self):
        a = Aufbau()
        auf = a.lauf()
        with self.assertRaises(teilen.TeilFehler):
            teilen.entschluesseln(auf["inhalt"]["anteile"][0], a.schluessel[0][1], "ee" * 16)


if __name__ == "__main__":
    unittest.main()
