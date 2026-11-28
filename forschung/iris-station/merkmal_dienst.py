#!/usr/bin/env python3
"""Hilfsprozess: open-iris in eigener Python-3.11-Umgebung (open-iris pinnt alte Pakete).

Die Station (System-Python, Kamera, LEDs) startet diesen Prozess je Merkmal und
reicht das Bild ueber stdin durch -- nie ueber die Platte:
  stdin : b"AQI1" + 1 Byte Auge (0 = rechts, 1 = links) + 640*480 Byte Graubild
  stdout: eine JSON-Zeile {"ok": true, "form": [...], "version": "...",
          "codes": <base64 packbits>, "masken": <base64 packbits>}
          oder {"ok": false, "fehler": "..."}
Aufruf nur durch station/merkmal.py (OpenIrisProzess).
"""
import base64
import json
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

KOPF = b"AQI1"
GROESSE = 640 * 480


def main() -> int:
    roh = sys.stdin.buffer.read(len(KOPF) + 1 + GROESSE + 1)
    if len(roh) != len(KOPF) + 1 + GROESSE or roh[:4] != KOPF or roh[4] not in (0, 1):
        print(json.dumps({"ok": False, "fehler": "Eingabe ungueltig"}))
        return 1
    import numpy as np
    from station import merkmal
    bild = np.frombuffer(roh[5:], dtype=np.uint8).reshape(480, 640).copy()
    try:
        m = merkmal.OpenIris()(bild, "rechts" if roh[4] == 0 else "links")
    except merkmal.MerkmalFehler as fehler:
        print(json.dumps({"ok": False, "fehler": str(fehler)[:200]}))
        return 1
    except Exception as fehler:  # z. B. Modell nicht ladbar: nur die Art melden, keine Details/Pfade
        print(json.dumps({"ok": False, "fehler": f"open-iris nicht bereit: {type(fehler).__name__}"}))
        return 1
    finally:
        bild.fill(0)
    print(json.dumps({
        "ok": True,
        "form": list(m.codes.shape),
        "version": m.version,
        "codes": base64.b64encode(np.packbits(m.codes.ravel())).decode(),
        "masken": base64.b64encode(np.packbits(m.masken.ravel())).decode(),
    }))
    return 0


if __name__ == "__main__":
    sys.exit(main())
