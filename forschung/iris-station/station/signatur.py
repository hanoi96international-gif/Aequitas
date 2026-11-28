"""Signatur der Aufnahme mit dem TPM (LetsTrust, TPM 2.0) ueber tpm2-tools.

Der Schluessel (ECC P-256) entsteht IM TPM und verlaesst es nie; er liegt
dauerhaft unter einem Handle. Signiert wird der SHA-256-Wert der Aufnahme
(tpm2_sign -d), Ausgabe im OpenSSL-Format (DER). Jeder Fehler eines Aufrufs
bricht ab: ohne Signatur keine Aufnahme.
"""
from __future__ import annotations

import hashlib
import os
import re
import subprocess
import tempfile
from typing import Callable

from . import grenzen

HANDLE = "0x81010001"
_HANDLE_MUSTER = re.compile(r"0x81[0-9a-f]{6}")


class SignaturFehler(RuntimeError):
    pass


def _ausfuehren(befehl: list[str]) -> subprocess.CompletedProcess:
    return subprocess.run(befehl, capture_output=True, timeout=grenzen.MAX_PROZESS_S, check=False)


class TpmSignierer:
    def __init__(self, handle: str = HANDLE, ausfuehren: Callable[[list[str]], subprocess.CompletedProcess] = _ausfuehren):
        if not isinstance(handle, str) or not _HANDLE_MUSTER.fullmatch(handle):
            raise SignaturFehler("ungueltiges Handle")
        self.handle = handle
        self._aus = ausfuehren

    def _lauf(self, befehl: list[str]) -> subprocess.CompletedProcess:
        try:
            r = self._aus(befehl)
        except (OSError, subprocess.TimeoutExpired) as fehler:
            raise SignaturFehler(f"{befehl[0]} nicht ausfuehrbar") from fehler
        if r.returncode != 0:
            # Fehlertext von tpm2-tools enthaelt keine Geheimnisse; gekuerzt weitergeben
            raise SignaturFehler(f"{befehl[0]} fehlgeschlagen: {r.stderr[:200]!r}")
        return r

    def vorhanden(self) -> bool:
        try:
            self._lauf(["tpm2_readpublic", "-c", self.handle])
            return True
        except SignaturFehler:
            return False

    def einrichten(self) -> None:
        """Einmalig: Schluessel im TPM erzeugen und dauerhaft ablegen."""
        if self.vorhanden():
            return
        with tempfile.TemporaryDirectory() as d:
            p = lambda n: os.path.join(d, n)  # noqa: E731
            self._lauf(["tpm2_createprimary", "-C", "o", "-c", p("primary.ctx")])
            self._lauf(["tpm2_create", "-C", p("primary.ctx"), "-G", "ecc256:ecdsa-sha256",
                        "-u", p("key.pub"), "-r", p("key.priv")])
            self._lauf(["tpm2_load", "-C", p("primary.ctx"), "-u", p("key.pub"), "-r", p("key.priv"),
                        "-c", p("key.ctx")])
            self._lauf(["tpm2_evictcontrol", "-C", "o", "-c", p("key.ctx"), self.handle])

    def oeffentlich_pem(self) -> str:
        with tempfile.TemporaryDirectory() as d:
            ziel = os.path.join(d, "pub.pem")
            self._lauf(["tpm2_readpublic", "-c", self.handle, "-f", "pem", "-o", ziel])
            with open(ziel, encoding="ascii") as f:
                pem = f.read(4096)
        if "BEGIN PUBLIC KEY" not in pem:
            raise SignaturFehler("oeffentlicher Schluessel unlesbar")
        return pem

    def signieren(self, daten: bytes) -> bytes:
        with tempfile.TemporaryDirectory() as d:
            dg, sig = os.path.join(d, "digest.bin"), os.path.join(d, "sig.der")
            with open(dg, "wb") as f:
                f.write(hashlib.sha256(daten).digest())
            self._lauf(["tpm2_sign", "-c", self.handle, "-g", "sha256", "-s", "ecdsa",
                        "-d", "-f", "plain", "-o", sig, dg])
            with open(sig, "rb") as f:
                s = f.read(256)
        if not s:
            raise SignaturFehler("leere Signatur")
        return s


def pruefen(pem: str, daten: bytes, signatur: bytes) -> bool:
    """ECDSA-P256/SHA-256 pruefen. Gibt nur True/False, wirft nie bei falscher Signatur."""
    from cryptography.exceptions import InvalidSignature
    from cryptography.hazmat.primitives import hashes, serialization
    from cryptography.hazmat.primitives.asymmetric import ec

    try:
        pub = serialization.load_pem_public_key(pem.encode("ascii"))
    except (ValueError, UnicodeEncodeError):
        return False
    if not isinstance(pub, ec.EllipticCurvePublicKey) or pub.curve.name != "secp256r1":
        return False
    try:
        pub.verify(signatur, daten, ec.ECDSA(hashes.SHA256()))
        return True
    except (InvalidSignature, ValueError):
        return False
