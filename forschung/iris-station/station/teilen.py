"""Merkmal in Anteile fuer die MPC-Betreiber zerlegen und je Betreiber verschluesseln.

Aufteilen: additiv modulo 2^16 (wie bei Hamming-Abstand-MPC ueblich): n-1
Anteile sind gleichverteilter Zufall, der letzte ist Bits minus Summe. Erst
ALLE n Anteile zusammen ergeben das Merkmal; jede kleinere Menge ist reiner
Zufall. (n-aus-n: faellt ein Betreiber aus, ist das Merkmal verloren -- fuer
den Forschungsstand gewollt.)

Verschluesseln je Betreiber: X25519 (Einmal-Schluessel) + HKDF-SHA256 +
ChaCha20-Poly1305. Der Kontext (Sitzungs-Nonce, Betreiber, Index) ist als AAD
gebunden: ein Anteil laesst sich weder einer anderen Sitzung noch einem anderen
Betreiber unterschieben.
"""
from __future__ import annotations

import base64
import hashlib
import os
import re
import secrets

import numpy as np

from . import grenzen

INFO = b"aequitas-iris-anteil-v1"
_HEX64 = re.compile(r"[0-9a-f]{64}")


class TeilFehler(ValueError):
    pass


def aufteilen(bits: np.ndarray, n: int) -> list[np.ndarray]:
    if not grenzen.MIN_BETREIBER <= n <= grenzen.MAX_BETREIBER:
        raise TeilFehler(f"{n} Betreiber: erlaubt {grenzen.MIN_BETREIBER}-{grenzen.MAX_BETREIBER}")
    if bits.ndim != 1 or bits.size == 0 or bits.size > grenzen.MAX_MERKMAL_BITS:
        raise TeilFehler("Bits ungueltig")
    if not np.isin(bits, (0, 1)).all():
        raise TeilFehler("keine Bits")
    werte = bits.astype(np.uint16)
    anteile = []
    summe = np.zeros(bits.size, dtype=np.uint16)
    for _ in range(n - 1):
        z = np.frombuffer(secrets.token_bytes(2 * bits.size), dtype="<u2").astype(np.uint16)
        anteile.append(z)
        summe = summe + z               # uint16: rechnet modulo 2^16
    anteile.append((werte - summe).astype(np.uint16))
    return anteile


def zusammensetzen(anteile: list[np.ndarray]) -> np.ndarray:
    if not anteile or len({a.size for a in anteile}) != 1:
        raise TeilFehler("Anteile passen nicht zusammen")
    s = np.zeros(anteile[0].size, dtype=np.uint16)
    for a in anteile:
        s = s + a.astype(np.uint16)
    if not np.isin(s, (0, 1)).all():
        raise TeilFehler("Anteile ergeben keine Bits (falsch oder unvollstaendig)")
    return s.astype(np.uint8)


def oeffentlich_laden(text: str) -> bytes:
    """Betreiber-Schluessel: 64 Hex-Zeichen (X25519, roh). Streng, sonst Fehler."""
    t = text.strip().lower()
    if len(t) > 64 or not _HEX64.fullmatch(t):
        raise TeilFehler("Betreiber-Schluessel muss genau 64 Hex-Zeichen sein")
    return bytes.fromhex(t)


def _kontext(nonce: str, betreiber: str, index: int) -> bytes:
    return f"{nonce}|{betreiber}|{index}".encode()


def verschluesseln(anteil: np.ndarray, empfaenger: bytes, nonce: str, betreiber: str, index: int) -> dict:
    from cryptography.hazmat.primitives import hashes, serialization
    from cryptography.hazmat.primitives.asymmetric.x25519 import X25519PrivateKey, X25519PublicKey
    from cryptography.hazmat.primitives.ciphers.aead import ChaCha20Poly1305
    from cryptography.hazmat.primitives.kdf.hkdf import HKDF

    pub = X25519PublicKey.from_public_bytes(empfaenger)
    eph = X25519PrivateKey.generate()
    geteilt = eph.exchange(pub)
    eph_pub = eph.public_key().public_bytes(serialization.Encoding.Raw, serialization.PublicFormat.Raw)
    kontext = _kontext(nonce, betreiber, index)
    schluessel = HKDF(hashes.SHA256(), 32, salt=eph_pub + empfaenger, info=INFO + kontext).derive(geteilt)
    n = os.urandom(12)
    chiffre = ChaCha20Poly1305(schluessel).encrypt(n, anteil.astype("<u2").tobytes(), kontext)
    return {
        "betreiber": betreiber,
        "index": index,
        "empfaenger_sha256": hashlib.sha256(empfaenger).hexdigest(),
        "einmal_pub": base64.b64encode(eph_pub).decode(),
        "nonce": base64.b64encode(n).decode(),
        "chiffre": base64.b64encode(chiffre).decode(),
    }


def entschluesseln(eintrag: dict, geheim: bytes, nonce: str, max_bits: int = grenzen.MAX_MERKMAL_BITS) -> np.ndarray:
    """Fuer die Betreiber-Seite und die Tests."""
    from cryptography.hazmat.primitives import hashes, serialization
    from cryptography.hazmat.primitives.asymmetric.x25519 import X25519PrivateKey, X25519PublicKey
    from cryptography.hazmat.primitives.ciphers.aead import ChaCha20Poly1305
    from cryptography.hazmat.primitives.kdf.hkdf import HKDF

    priv = X25519PrivateKey.from_private_bytes(geheim)
    eigen = priv.public_key().public_bytes(serialization.Encoding.Raw, serialization.PublicFormat.Raw)
    if hashlib.sha256(eigen).hexdigest() != eintrag["empfaenger_sha256"]:
        raise TeilFehler("Anteil ist nicht fuer diesen Betreiber")
    eph_pub = base64.b64decode(eintrag["einmal_pub"], validate=True)
    chiffre = base64.b64decode(eintrag["chiffre"], validate=True)
    if len(eph_pub) != 32 or len(chiffre) > 2 * max_bits + 16:
        raise TeilFehler("Eintrag ungueltig")
    kontext = _kontext(nonce, eintrag["betreiber"], int(eintrag["index"]))
    geteilt = priv.exchange(X25519PublicKey.from_public_bytes(eph_pub))
    schluessel = HKDF(hashes.SHA256(), 32, salt=eph_pub + eigen, info=INFO + kontext).derive(geteilt)
    try:
        klar = ChaCha20Poly1305(schluessel).decrypt(base64.b64decode(eintrag["nonce"], validate=True), chiffre, kontext)
    except Exception as fehler:  # InvalidTag: falsche Sitzung, manipuliert, fremder Schluessel
        raise TeilFehler("Anteil laesst sich nicht entschluesseln") from fehler
    return np.frombuffer(klar, dtype="<u2").astype(np.uint16)
