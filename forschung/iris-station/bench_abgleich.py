"""Geschwindigkeit des MPC-Abgleichs in voller Merkmalsgroesse (open-iris, 2x16x256x2 Bits).

    python3 bench_abgleich.py --anzahl 1000

Misst einen kompletten Abgleich (3 Betreiber in einem Prozess, nacheinander) und
rechnet hoch. Kuenstliche Merkmale, keine Biometriedaten.
"""
from __future__ import annotations

import argparse
import os
import time

import numpy as np

from station import abgleich
from station.abgleich import Abgleich, Zaehler
from station.merkmal import Merkmal

FORM = (2, 16, 256, 2)


def _merkmal(rnd, basis=None, kippen=0.0):
    codes = rnd.random(FORM) < 0.5 if basis is None else basis.codes ^ (rnd.random(FORM) < kippen)
    masken = rnd.random(FORM) >= 0.1 if basis is None else basis.masken
    return Merkmal(codes, masken, "synth")


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--anzahl", type=int, default=1000)
    ap.add_argument("--wiederholungen", type=int, default=2)
    args = ap.parse_args()
    if not 1 <= args.anzahl <= 20000:
        raise SystemExit("--anzahl 1-20000 (Speicher)")
    rnd = np.random.default_rng(7)
    a = Abgleich()
    t = time.perf_counter()
    gespeichert = [_merkmal(rnd) for _ in range(args.anzahl)]
    for m in gespeichert:
        a.einfuegen(m)
    t_einf = time.perf_counter() - t

    ziel = args.anzahl // 2
    anfrage = _merkmal(rnd, gespeichert[ziel], kippen=0.15)
    lange = abgleich.anfrage_matrix(anfrage).shape[0]
    zeiten = []
    for _ in range(args.wiederholungen):
        t0 = time.perf_counter()
        q = abgleich.teilen(abgleich.anfrage_matrix(anfrage))
        z = [abgleich.lokales_produkt(a.betreiber[i].matrizen(), q[i]) for i in range(3)]
        t1 = time.perf_counter()
        zz = Zaehler()
        bits = abgleich._vergleich_groesser_null(z, a.dealer, zz)
        oder = abgleich._oder_ueber_spalten(bits, a.dealer, zz)
        t2 = time.perf_counter()
        zeiten.append((t1 - t0, t2 - t1))
    treffer = (oder[0] ^ oder[1] ^ oder[2]).astype(bool)
    assert treffer[ziel] and treffer.sum() == 1, "falsches Ergebnis"

    produkt = min(z_[0] for z_ in zeiten) / 3        # je Betreiber (laufen parallel auf 3 Rechnern)
    vergleich = min(z_[1] for z_ in zeiten)          # hier fuer alle 3 zusammen gerechnet
    n = args.anzahl
    speicher = 2 * lange * 4                          # Bytes je Eintrag und Betreiber
    print(f"CPU-Kerne: {os.cpu_count()}, Eintraege: {n}, Merkmalslaenge: {lange}, Drehungen: 31")
    print(f"Einfuegen (teilen, alle 3): {t_einf:.2f} s")
    print(f"Skalarprodukte je Betreiber: {produkt:.3f} s  -> {produkt / n * 1e6:.0f} us je Eintrag")
    print(f"Vergleich + ODER (alle 3, ohne Netz): {vergleich:.3f} s")
    print(f"Netz je Abfrage (alle Betreiber zusammen): {zz.bytes_gesendet / 1e6:.2f} MB in {zz.runden + 1} Runden")
    print(f"Speicher je Betreiber: {speicher / 1024:.0f} KiB je Eintrag")
    for ziel_n in (100_000, 1_000_000):
        f = ziel_n / n
        print(f"Hochgerechnet {ziel_n:>9,}: Produkt {produkt * f:8.1f} s/Betreiber (CPU wie hier), "
              f"Netz {zz.bytes_gesendet * f / 1e9:6.2f} GB, Speicher {speicher * ziel_n / 1e9:6.1f} GB/Betreiber")


if __name__ == "__main__":
    main()
