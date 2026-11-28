#!/usr/bin/env python3
"""Entfernt das Flag "ausfuehrbarer Stack" aus den onnxruntime-Bibliotheken.

onnxruntime 1.16.3 (von open-iris 1.11.2 fest gepinnt) ist mit GNU_STACK = RWE
gebaut. Neue glibc (ab 2.41: Raspberry Pi OS Trixie, aktuelle Ubuntu-Runner)
laedt solche Bibliotheken nicht mehr ("cannot enable executable stack").
onnxruntime braucht den ausfuehrbaren Stack nicht; das Flag ist ein Bau-Artefakt.
Statt die Sperre der glibc zu lockern (GLIBC_TUNABLES=glibc.rtld.execstack=2),
wird hier das Flag in der Datei geloescht -- das ist die SICHERERE Richtung.

Nur ELF64 little-endian (x86_64, aarch64). Aendert nur das PF_X-Bit des
PT_GNU_STACK-Eintrags, sonst nichts.

    python3 execstack_entfernen.py <site-packages>/onnxruntime     # Ordner oder Dateien
"""
import os
import struct
import sys

PT_GNU_STACK = 0x6474E551
PF_X = 0x1


def entfernen(pfad: str) -> bool:
    """True, wenn das Flag gesetzt war und geloescht wurde."""
    with open(pfad, "r+b") as f:
        kopf = f.read(64)
        if len(kopf) < 64 or kopf[:4] != b"\x7fELF" or kopf[4] != 2 or kopf[5] != 1:
            return False
        e_phoff = struct.unpack_from("<Q", kopf, 0x20)[0]
        e_phentsize, e_phnum = struct.unpack_from("<HH", kopf, 0x36)
        groesse = os.fstat(f.fileno()).st_size
        if e_phentsize < 56 or e_phnum > 4096 or e_phoff + e_phentsize * e_phnum > groesse:
            raise ValueError(f"{pfad}: Programmkopf ausserhalb der Datei")
        for i in range(e_phnum):
            stelle = e_phoff + i * e_phentsize
            f.seek(stelle)
            p_type, p_flags = struct.unpack("<II", f.read(8))
            if p_type == PT_GNU_STACK:
                if not p_flags & PF_X:
                    return False
                f.seek(stelle + 4)
                f.write(struct.pack("<I", p_flags & ~PF_X))
                return True
    return False


def main(argv) -> int:
    if not argv:
        print(__doc__)
        return 2
    dateien = []
    for p in argv:
        if os.path.isdir(p):
            for wurzel, _, namen in os.walk(p):
                dateien += [os.path.join(wurzel, n) for n in namen if ".so" in n]
        else:
            dateien.append(p)
    geaendert = [d for d in sorted(dateien) if entfernen(d)]
    for d in geaendert:
        print(f"ausfuehrbarer Stack entfernt: {d}")
    print(f"{len(geaendert)} von {len(dateien)} Bibliotheken geaendert")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
