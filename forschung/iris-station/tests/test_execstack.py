import importlib.util
import os
import struct
import tempfile
import unittest

_p = os.path.join(os.path.dirname(os.path.dirname(os.path.abspath(__file__))), "execstack_entfernen.py")
_spec = importlib.util.spec_from_file_location("execstack_entfernen", _p)
ex = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(ex)


def elf(stack_flags, weitere=0x5, kaputt=False):
    kopf = bytearray(64)
    kopf[:4] = b"\x7fELF"
    kopf[4], kopf[5] = 2, 1
    struct.pack_into("<Q", kopf, 0x20, 64 if not kaputt else 10_000)
    struct.pack_into("<HH", kopf, 0x36, 56, 2)
    ph = bytearray(112)
    struct.pack_into("<II", ph, 0, 1, weitere)                 # PT_LOAD R+X
    struct.pack_into("<II", ph, 56, ex.PT_GNU_STACK, stack_flags)
    return bytes(kopf + ph)


def flags(daten):
    return struct.unpack_from("<II", daten, 64), struct.unpack_from("<II", daten, 120)


class ExecstackTest(unittest.TestCase):
    def _datei(self, inhalt):
        d = tempfile.mkdtemp()
        p = os.path.join(d, "lib.so")
        with open(p, "wb") as f:
            f.write(inhalt)
        return p

    def test_rwe_wird_rw_und_sonst_nichts(self):
        p = self._datei(elf(0x7))
        self.assertTrue(ex.entfernen(p))
        with open(p, "rb") as f:
            load, stack = flags(f.read())
        self.assertEqual(stack, (ex.PT_GNU_STACK, 0x6))
        self.assertEqual(load, (1, 0x5))           # PT_LOAD bleibt ausfuehrbar
        self.assertFalse(ex.entfernen(p))         # zweiter Lauf aendert nichts

    def test_rw_bleibt(self):
        p = self._datei(elf(0x6))
        self.assertFalse(ex.entfernen(p))

    def test_kein_elf_wird_nicht_angefasst(self):
        p = self._datei(b"#!/bin/sh\necho hallo\n" + b"\x00" * 64)
        self.assertFalse(ex.entfernen(p))

    def test_kaputter_kopf(self):
        with self.assertRaises(ValueError):
            ex.entfernen(self._datei(elf(0x7, kaputt=True)))


if __name__ == "__main__":
    unittest.main()
