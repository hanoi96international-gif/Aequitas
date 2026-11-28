"""Installationspruefung auf der Station und Betreiber-Schluessel.

installation_pruefen() sagt in einer Liste, was laeuft und was fehlt -- nur
LESEND, ohne Licht und ohne Aufnahme. Jede Pruefung ist einzeln austauschbar
(Tests).
"""
from __future__ import annotations

import os
import shutil
import subprocess
import sys

from . import grenzen


def _import(name: str) -> tuple[bool, str]:
    try:
        __import__(name)
        return True, "da"
    except Exception as fehler:  # ImportError, aber auch kaputte Bindungen
        return False, f"fehlt ({type(fehler).__name__})"


def _tpm() -> tuple[bool, str]:
    if not os.path.exists("/dev/tpmrm0"):
        return False, "/dev/tpmrm0 fehlt (config.txt: dtparam=spi=on, dtoverlay=tpm-slb9670; Neustart)"
    if shutil.which("tpm2_getrandom") is None:
        return False, "tpm2-tools fehlen (sudo apt install tpm2-tools)"
    try:
        r = subprocess.run(["tpm2_getrandom", "--hex", "8"], capture_output=True, timeout=grenzen.MAX_PROZESS_S)
    except (OSError, subprocess.TimeoutExpired) as fehler:
        return False, f"TPM antwortet nicht ({type(fehler).__name__})"
    return (r.returncode == 0 and len(r.stdout.strip()) == 16), "antwortet" if r.returncode == 0 else "Fehler"


def _kamera() -> tuple[bool, str]:
    try:
        from picamera2 import Picamera2  # noqa: PLC0415
        info = Picamera2.global_camera_info()
    except Exception as fehler:
        return False, f"picamera2 nicht nutzbar ({type(fehler).__name__})"
    modelle = [str(c.get("Model", "")) for c in info]
    if any("imx708" in m and "noir" in m and "wide" in m for m in modelle):
        return True, ", ".join(modelle)
    return False, f"keine Camera Module 3 NoIR Wide gefunden ({', '.join(modelle) or 'keine Kamera'})"


def _merkmal(merkmal_python: str) -> tuple[bool, str]:
    if not merkmal_python:
        ok, text = _import("iris")
        return ok, "open-iris im selben Python " + text
    if not os.path.isfile(merkmal_python) or not os.access(merkmal_python, os.X_OK):
        return False, f"{merkmal_python} fehlt (einrichten.sh ausfuehren)"
    try:
        r = subprocess.run([merkmal_python, "-I", "-c", "import iris, sys; print(iris.__version__, sys.version_info[:2])"],
                           capture_output=True, timeout=120)
    except (OSError, subprocess.TimeoutExpired) as fehler:
        return False, f"Umgebung startet nicht ({type(fehler).__name__})"
    if r.returncode != 0:
        return False, "open-iris in der Umgebung nicht importierbar"
    return True, "open-iris " + r.stdout.decode(errors="replace").strip()[:60]


def installation_pruefen(merkmal_python: str = "", pruefungen: dict | None = None) -> list[tuple[str, bool, str]]:
    p = pruefungen or {
        "Python": lambda: (sys.version_info >= (3, 9), sys.version.split()[0]),
        "numpy": lambda: _import("numpy"),
        "cryptography": lambda: _import("cryptography"),
        "gpiozero": lambda: _import("gpiozero"),
        "Kamera": _kamera,
        "TPM": _tpm,
        "open-iris": lambda: _merkmal(merkmal_python),
    }
    aus = []
    for name, f in p.items():
        try:
            ok, text = f()
        except Exception as fehler:  # eine kaputte Pruefung zaehlt als Fehler, nie als ok
            ok, text = False, f"Pruefung fehlgeschlagen ({type(fehler).__name__})"
        aus.append((name, bool(ok), str(text)))
    return aus


def betreiber_schluessel(geheim_pfad: str) -> str:
    """X25519-Paar fuer einen Betreiber. Geheimer Teil nur in eine NEUE Datei (0600),
    nie ueberschreiben. Rueckgabe: oeffentlicher Teil (64 Hex) fuer station.json."""
    from cryptography.hazmat.primitives import serialization  # noqa: PLC0415
    from cryptography.hazmat.primitives.asymmetric.x25519 import X25519PrivateKey  # noqa: PLC0415

    k = X25519PrivateKey.generate()
    roh = k.private_bytes(serialization.Encoding.Raw, serialization.PrivateFormat.Raw, serialization.NoEncryption())
    fd = os.open(geheim_pfad, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
    with os.fdopen(fd, "w", encoding="ascii") as f:
        f.write(roh.hex() + "\n")
    return k.public_key().public_bytes(serialization.Encoding.Raw, serialization.PublicFormat.Raw).hex()


def geheim_laden(pfad: str) -> bytes:
    with open(pfad, "rb") as f:
        roh = f.read(200)
    from .teilen import oeffentlich_laden  # gleiche strenge 64-Hex-Pruefung
    return oeffentlich_laden(roh.decode("ascii", errors="replace"))
