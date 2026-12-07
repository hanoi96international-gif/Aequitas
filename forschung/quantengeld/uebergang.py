#!/usr/bin/env python3
"""Uebergang: Was traegt als Quantengeld, solange es keinen Quantenspeicher gibt?

Forschung, kein Produkt. Keine Abhaengigkeiten. Einordnung: UEBERGANG.md.

Frage des Betreibers (06.12.2026): Ein IBM-Lauf weist eine Note nach. Laesst
sich dieser Nachweis als Vorlage festhalten und als Beweis speichern, als
Uebergang, bis es mehr Hardware gibt?

Dieses Werkzeug vergleicht die Wege, einen Quantennachweis festzuhalten, an
EINER Frage: Wie oft kommt der staerkste Angreifer eines Wegs mit demselben
Token an einer ZWEITEN Annahmestelle durch (Doppelvorlage)? Gerechnet wird mit
den Regeln der Kette: Toleranz, Pruefgroesse k aus wiesner_kette (K_TABELLE,
K_LEITUNG), MIN_TREFFER, unentschieden darf der Faelscher wiederholen
(wiesner_parameter.bedingt).

DIE WEGE (Namen wie in der Tabelle; die Buchstaben A, B, C bleiben den Wegen
des Projekts vorbehalten)
  Zertifikat: "Note N war echt, IBM-Auftrag J" wird gespeichert und ist das
     Geld. Es prueft eine Unterschrift; Quantendaten prueft niemand mehr.
  Cloud: S-Token aus einem Cloud-Auftrag (Variante S heute, Wege A und B):
     Praeparation und Messung laufen im selben Auftrag beim Anbieter. Die
     Inhaberin bekommt nur Messwerte in ihren Basen y; einen Quantenzustand
     haelt sie nie.
  Photonen: S-Token ueber Photonen (Weg C): Die Inhaberin, oder eine Kasse
     fuer sie, misst selbst Einzelphotonen, deren Praeparation sie nicht kennt.

WAS DER ANGREIFER WEISS (Anteil f bekannter Stellen, Fehlerrate je Treffer c)
  Zertifikat: Eine Kopie ist bitgleich. Offline bestehen beide Kopien; nur ein
     Abgleich mit der Kette weist die zweite ab. Dann ist es eine Buchung.
  Cloud: Auf den Stellen eines ehrlichen Abschnitts hat die Inhaberin in der
     Gegenbasis nur Zufall: c = (1 - f) * 1/2. Wer einen Auftrag absetzt, und
     der Anbieter, der alle Auftraege sieht, kennen ihre Stellen ganz.
  Photonen: Die Inhaberin haelt die Photonen. Bestes Messen fuer zwei Stellen
     ist die Breidbart-Basis: c = (1 - f) * lambda(theta), ideal 14,64 %. Unter
     den Annahmen von Kent u. a. (gleiche Photonen, kein Seitenkanal, die Kasse
     ist kein Sender) hat eine Kasse oder ein manipulierter Empfaenger nichts
     als dieselben Photonen; im Bund mit der Inhaberin aendert sich c nicht.
     Wissen bringt nur ein Sender (seinen Abschnitt, f = m/v) oder ein
     Mehrphotonen-Puls (frei).

DIE SIMULATION PRUEFT DIE FORMELN UNABHAENGIG
  Sie rechnet Zustaende und Messungen nach der Born-Regel (|<b|psi>|^2, reelle
  2-Vektoren) und zaehlt die Pruefung nach der Regel der Kette. Die
  Fehlerraten 1/2 und 14,64 % sind dort nicht eingesetzt, sie entstehen.

GRENZEN (ehrlich)
  - "besteht" ist die Wahrscheinlichkeit, dass ein Faelscher EINE Pruefung
    besteht (Kriterium der Tabellen der Kette). Die strenge Schranke fuer
    "beide Vorlagen bestehen", auch gegen verschraenkte Angriffe, steht in
    kohaerent.py.
  - Fuer Photonen gilt die Schranke nur mit den Annahmen von Kent u. a. 2022 an das
    Geraet (ANALYSE.md 5c): Seitenkanaele der Sender sind gemessen und
    begrenzt.

Aufruf:  python3 -I uebergang.py              Tabelle
         python3 -I uebergang.py --selbsttest
"""
from __future__ import annotations

import contextlib
import hashlib
import hmac
import importlib.util
import io
import math
import os
import random
import sys


def _laden(name: str):
    spec = importlib.util.spec_from_file_location(name, os.path.join(os.path.dirname(os.path.abspath(__file__)), name + ".py"))
    m = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(m)
    return m


wk = _laden("wiesner_kette")
wp = _laden("wiesner_parameter")
gr = _laden("s3_geraet")

ZIEL = wp.ZIEL_FAELSCHER          # 2^-40: so selten darf ein Faelscher eine Pruefung bestehen
ZUFALL = 0.5                      # Gegenbasis ohne Zustand: reiner Zufall


# ---------------------------------------------------------------- Zertifikat
def zertifikat(schluessel: bytes, note: str, auftrag: str) -> bytes:
    """Ein gespeicherter Nachweis: Unterschrift der Ausgabestelle ueber
    "Note war echt, IBM-Auftrag". Nichts daran ist ein Quantenzustand."""
    return note.encode() + b"|" + auftrag.encode() + b"|" + hmac.new(schluessel, f"{note}|{auftrag}".encode(), hashlib.sha256).digest()


def zertifikat_annehmen(schluessel: bytes, z: bytes, gesehen: set) -> bool:
    """Annahmestelle: prueft die Unterschrift und ob sie das Zertifikat schon
    gesehen hat. Offline kennt jede Stelle nur ihre eigene Menge gesehen;
    mit der Kette teilen alle Stellen eine Menge."""
    teile = z.split(b"|", 2)
    if len(teile) != 3:
        return False
    note, auftrag, sig = teile
    soll = hmac.new(schluessel, note + b"|" + auftrag, hashlib.sha256).digest()
    if not hmac.compare_digest(sig, soll) or z in gesehen:
        return False
    gesehen.add(z)
    return True


def doppelvorlage_zertifikat(online: bool) -> float:
    """1.0 oder 0.0: besteht die bitgleiche Kopie an der zweiten Stelle?"""
    s = b"ausgabestelle"
    z = zertifikat(s, "N1", "job-1")
    kopie = bytes(z)
    if online:
        kette: set = set()
        a, b = zertifikat_annehmen(s, z, kette), zertifikat_annehmen(s, kopie, kette)
    else:
        a, b = zertifikat_annehmen(s, z, set()), zertifikat_annehmen(s, kopie, set())
    return 1.0 if a and b else 0.0


# ---------------------------------------------------------------- Cloud und Photonen
def fehler_cloud(f: float) -> float:
    """Fehlerrate je Treffer an der zweiten Stelle, Cloud: bekannte Stellen
    richtig, sonst Zufall der Gegenbasis."""
    return (1 - f) * ZUFALL


def fehler_photon(f: float, theta_grad: float = 0.0) -> float:
    """Photonen (Weg C): bekannte Stellen richtig, sonst das beste Messen fuer
    zwei Stellen (Breidbart/Kloner), ueber eine echte Leitung lambda(theta)."""
    return (1 - f) * wp.faelscher_schranke(theta_grad)


def besteht(k: int, c: float, tol: int) -> float:
    """Ein Faelscher mit Fehlerrate c je Treffer besteht eine Pruefung mit k
    Stellen (Regel der Kette; unentschieden wiederholt er)."""
    return wp.bedingt(k, c, tol, wk.MIN_TREFFER)


def zeilen(tol: int = 4, t: int = 3, v: int = 5) -> list[tuple[str, str, float]]:
    """Die Vergleichstabelle: (Weg, Angreifer, besteht). Pruefgroessen aus den
    Tabellen der Kette; Photonen einmal ideal, einmal ueber eine Leitung wie in
    s3_geraet (mu 0,05, eta 0,5, T 0,9, e 2 %, theta 2 Grad)."""
    k_heute = wk.k_note(tol, 1, 1)
    k = wk.k_note(tol, t, v)
    z = [
        ("Zertifikat, offline", "Kopie", doppelvorlage_zertifikat(False)),
        ("Zertifikat, Kette prüft online", "Kopie (die Kette weist ab; das ist eine Buchung)", doppelvorlage_zertifikat(True)),
        (f"Cloud, heute (1 von 1, k {k_heute})", "Inhaberin allein", besteht(k_heute, fehler_cloud(0.0), tol)),
        (f"Cloud, heute (1 von 1, k {k_heute})", "mit dem einzigen Präparator (C1) oder dem Anbieter", besteht(k_heute, fehler_cloud(1.0), tol)),
        (f"Cloud, Abschnitte ({t} von {v}, k {k})", f"mit {t - 1} von {v} Präparatorinnen", besteht(k, fehler_cloud((t - 1) / v), tol)),
        (f"Cloud, Abschnitte ({t} von {v}, k {k})", "mit dem Anbieter (sieht alle Aufträge)", besteht(k, fehler_cloud(1.0), tol)),
        (f"Photonen, ideal ({t} von {v}, k {k})", "Inhaberin allein, eigenes Gerät", besteht(k, fehler_photon(0.0), tol)),
        (f"Photonen, ideal ({t} von {v}, k {k})", "Inhaberin mit der Kasse im Bund", besteht(k, fehler_photon(0.0), tol)),
        (f"Photonen, ideal ({t} von {v}, k {k})", f"mit {t - 1} von {v} Sendern", besteht(k, fehler_photon((t - 1) / v), tol)),
        (f"Photonen, ideal ({t} von {v}, k {k})", f"mit {t} von {v} Sendern", besteht(k, fehler_photon(t / v), tol)),
    ]
    r = gr.vorgabe(0.05, 0.50, 0.90, 0.020, 2.0, 1e6, t=t, v=v)
    if r["ok"]:
        kl, tl, fr = r["k"], r["tol"], r["frei"]
        name = f"Photonen über Leitung (θ 2°, frei {fr:.1%}, tol {tl}, k {kl})"
        z += [
            (name, "Inhaberin allein (Mehrphotonen-Pulse frei)", besteht(kl, fehler_photon(fr, 2.0), tl)),
            (name, f"mit {t - 1} von {v} Sendern", besteht(kl, fehler_photon(fr + (t - 1) / v, 2.0), tl)),
            (name, f"mit {t} von {v} Sendern", besteht(kl, fehler_photon(fr + t / v, 2.0), tl)),
        ]
    return z


# ---------------------------------------------------------------- Simulation (Born-Regel)
# Reelle Zustaende der Ebene von BB84: Basis 0 = Z (|0>, |1>), Basis 1 = X (|+>, |->).
_W = 1 / math.sqrt(2)
ZUSTAND = {(0, 0): (1.0, 0.0), (0, 1): (0.0, 1.0), (1, 0): (_W, _W), (1, 1): (_W, -_W)}
BREIDBART_WINKEL = math.pi / 8    # zwischen Z und X


def messen(psi: tuple[float, float], winkel: float, rng: random.Random) -> int:
    """Projektive Messung in der Basis {(cos w, sin w), (-sin w, cos w)}:
    Ergebnis 0 mit |<b0|psi>|^2 (Born-Regel)."""
    p0 = (math.cos(winkel) * psi[0] + math.sin(winkel) * psi[1]) ** 2
    return 0 if rng.random() < p0 else 1


def zweite_stelle_simulieren(weg: str, k: int, tol: int, f: float, rng: random.Random, versuche: int) -> tuple[float, float, int]:
    """Die zweite Annahmestelle prueft k Stellen ihrer Stichprobe in der
    Gegenbasis der Messung der Inhaberin (weg "cloud") bzw. in einer Basis, die
    sie nicht kennt (weg "photon"). Liefert (Anteil bestanden unter den entschiedenen
    Pruefungen, Fehler je Treffer, Zahl der entschiedenen Pruefungen). Mit
    weniger als MIN_TREFFER Treffern ist eine Pruefung unentschieden und zaehlt
    nicht (der Faelscher wiederholt)."""
    bestanden = entschieden = treffer_sum = fehler_sum = 0
    for _ in range(versuche):
        treffer = fehler = 0
        for _ in range(k):
            u, t = rng.randrange(2), rng.randrange(2)          # Praeparation der Stelle
            pruef = rng.randrange(2)                           # Basis, in der die Stelle prueft
            if u != pruef:
                continue                                       # kein Treffer
            treffer += 1
            if rng.random() < f:
                x = t                                          # Stelle bekannt (Absprache, Mehrphotonen)
            elif weg == "cloud":
                # Die Inhaberin hat in ihrer Basis y gemessen; geprueft wird die
                # Gegenbasis: der Zustand ist dort Eigenzustand von u, gemessen in y != u.
                y = 1 - u
                x = messen(ZUSTAND[(u, t)], 0.0 if y == 0 else math.pi / 4, rng)
            elif weg == "photon":
                b = messen(ZUSTAND[(u, t)], BREIDBART_WINKEL, rng)
                x = b                                          # dieselbe Antwort fuer beide Basen
            else:
                raise ValueError(weg)
            fehler += x != t
        if treffer < wk.MIN_TREFFER:
            continue                                           # unentschieden: wiederholt
        entschieden += 1
        treffer_sum += treffer
        fehler_sum += fehler
        if fehler * 100 <= tol * treffer:
            bestanden += 1
    return bestanden / max(entschieden, 1), fehler_sum / max(treffer_sum, 1), entschieden


# ---------------------------------------------------------------- Ausgabe
def _fmt(p: float) -> str:
    if p >= 0.999999:
        return "1 (immer)"
    if p <= 0:
        return "0"
    return f"2^{math.log2(p):.0f}" if p < 1e-3 else f"{p:.3f}"


MARKE = "  ← bricht"


def tabelle_zeilen() -> list[str]:
    """Die Zeilen der Tabelle, wie tabelle() sie druckt (UEBERGANG.md 3 ist daraus
    abgeschrieben). Eine Zeile, die oefter als ZIEL besteht, traegt die MARKE."""
    tab = zeilen()
    breite = max(len(w) for w, _, _ in tab)
    return [f"{weg:<{breite}} | {wer:<52} | {_fmt(p)}{MARKE if p > ZIEL else ''}" for weg, wer, p in tab]


def tabelle():
    print("Doppelvorlage: Wie oft besteht der stärkste Angreifer an der zweiten Annahmestelle?")
    print(f"Regel der Kette: Toleranz 4 %, MIN_TREFFER {wk.MIN_TREFFER}; Ziel ≤ 2^-40.\n")
    for z in tabelle_zeilen():
        print(z)
    print("\nLesart: Das Zertifikat ist eine Buchung, kein Quantengeld. Die Cloud schützt durch ein Geheimnis:")
    print("gegen die Inhaberin allein sehr stark, gegen den, der einen Auftrag absetzt, oder den Anbieter gar")
    print("nicht. Photonen schützen durch Physik: Auch ihr eigenes Gerät oder eine Kasse helfen ihr nicht;")
    print("brechen können nur t Sender.")


# ---------------------------------------------------------------- Selbsttest
def _innerhalb(emp: float, soll: float, n: int, sigma: float = 4.5) -> bool:
    s = math.sqrt(max(soll * (1 - soll), 1e-12) / max(n, 1))
    return abs(emp - soll) <= sigma * s + 1e-9


def selbsttest() -> bool:
    fehler: list[str] = []

    def soll(b: bool, text: str):
        if not b:
            fehler.append(text)

    rng = random.Random(20261206)

    # 1. Born-Regel: die Fehlerraten entstehen, sie sind nicht eingesetzt.
    n = 40_000
    _, c_p, _ = zweite_stelle_simulieren("photon", n, 100, 0.0, rng, 1)
    _, c_c, _ = zweite_stelle_simulieren("cloud", n, 100, 0.0, rng, 1)
    soll(_innerhalb(c_p, wp.KLON_FEHLER, n // 2), f"Breidbart: simuliert {c_p:.4f}, Kloner {wp.KLON_FEHLER:.4f}")
    soll(_innerhalb(c_c, ZUFALL, n // 2), f"Gegenbasis ohne Zustand: simuliert {c_c:.4f}, Modell {ZUFALL:.4f}")
    soll(abs(fehler_photon(0.0) - wp.KLON_FEHLER) < 1e-12, "fehler_photon(0) ist der Kloner")
    soll(abs(fehler_cloud(0.0) - 0.5) < 1e-12, "fehler_cloud(0) ist Zufall")

    # 2. Formel gegen Simulation bei kleiner Pruefung (Wahrscheinlichkeiten messbar).
    #    Bei k = 6 ist mehr als die Haelfte der Pruefungen unentschieden (weniger
    #    als MIN_TREFFER Treffer): Dieser Fall prueft die Regel mit.
    for weg, k, tol, f in (("photon", 64, 15, 0.0), ("photon", 32, 10, 0.25), ("cloud", 12, 25, 0.0), ("cloud", 24, 15, 0.6),
                           ("cloud", 6, 0, 0.0)):
        versuche = 3000
        emp, _, entschieden = zweite_stelle_simulieren(weg, k, tol, f, rng, versuche)
        c = fehler_photon(f) if weg == "photon" else fehler_cloud(f)
        exakt = besteht(k, c, tol)
        soll(_innerhalb(emp, exakt, entschieden), f"{weg} k={k} tol={tol} f={f}: simuliert {emp:.3f}, exakt {exakt:.3f}")

    # 3. Zertifikat: offline bestehen beide Kopien, mit der Kette nur eine.
    soll(doppelvorlage_zertifikat(False) == 1.0, "Zertifikat offline: beide Kopien bestehen")
    soll(doppelvorlage_zertifikat(True) == 0.0, "Zertifikat online: die Kette weist die Kopie ab")
    s = b"ausgabestelle"
    soll(not zertifikat_annehmen(s, zertifikat(b"fremd", "N1", "job-1"), set()), "Zertifikat: fremde Unterschrift abgewiesen")
    soll(not zertifikat_annehmen(s, zertifikat(s, "N1", "job-1")[:-1], set()), "Zertifikat: verkuerzte Unterschrift abgewiesen")

    # 4. Die Tabelle der Kette: Photonen halten 2^-40 bis zur Schwelle, darueber nicht.
    for tol, t, v in ((4, 1, 1), (4, 3, 4), (4, 4, 7), (6, 2, 3)):
        k = wk.k_note(tol, t, v)
        soll(k > 0, f"k_note({tol},{t},{v}) vorhanden")
        p_allein = besteht(k, fehler_photon(0.0), tol)
        p_unter = besteht(k, fehler_photon((t - 1) / v), tol)
        p_schwelle = besteht(k, fehler_photon(t / v), tol)
        soll(p_allein <= ZIEL, f"Photonen allein ({tol},{t},{v}) <= 2^-40")
        soll(p_unter <= ZIEL, f"Photonen mit t-1 Sendern ({tol},{t},{v}) <= 2^-40")
        soll(p_schwelle > ZIEL, f"Photonen mit t Sendern ({tol},{t},{v}) bricht (die Schwelle ist noetig)")
        # Die Cloud ist gegen die Inhaberin allein mindestens so stark wie Photonen ...
        soll(besteht(k, fehler_cloud(0.0), tol) <= p_allein, f"Cloud allein <= Photonen allein ({tol},{t},{v})")
        # ... aber wer den Auftrag absetzt oder der Anbieter kennt alles.
        soll(besteht(k, fehler_cloud(1.0), tol) > 1 - 1e-9, f"Cloud mit dem Anbieter besteht immer ({tol},{t},{v})")

    # 5. Die Kasse: Unter den Annahmen von Kent u. a. (gleiche Photonen, kein
    #    Seitenkanal, die Kasse ist kein Sender) hat sie nichts als dieselben
    #    Photonen. Die Tabelle setzt darum dieselbe Zeile wie fuer die Inhaberin
    #    allein. Geprueft wird hier nur diese Verdrahtung, nicht die Annahme.
    z = {(w, a): p for w, a, p in zeilen()}
    kasse = [p for (w, a), p in z.items() if "Kasse" in a]
    allein = [p for (w, a), p in z.items() if a == "Inhaberin allein, eigenes Gerät"]
    soll(len(kasse) == 1 and len(allein) == 1 and kasse[0] == allein[0], "Tabelle: Kasse im Bund in derselben Zeile wie die Inhaberin allein")

    # 6. Ueber eine Leitung (s3_geraet): k_leitung haelt bis t-1 Sender, nicht bei t.
    r = gr.vorgabe(0.05, 0.50, 0.90, 0.020, 2.0, 1e6, t=3, v=5)
    soll(r["ok"], "Leitung wie s3_geraet traegt (3 von 5)")
    if r["ok"]:
        kl, tl, fr = r["k"], r["tol"], r["frei"]
        soll(kl == wk.k_leitung(tl, 3, 5, 20, math.ceil(fr * 1e6)), "k aus K_LEITUNG")
        soll(besteht(kl, fehler_photon(fr + 2 / 5, 2.0), tl) <= ZIEL, "Leitung mit 2 von 5 Sendern <= 2^-40")
        soll(besteht(kl, fehler_photon(fr + 3 / 5, 2.0), tl) > ZIEL, "Leitung mit 3 von 5 Sendern bricht")
        # Wer die Mehrphotonen-Pulse vergisst, unterschaetzt den Faelscher:
        soll(besteht(kl, fehler_photon(fr + 2 / 5, 2.0), tl) > besteht(kl, fehler_photon(2 / 5, 2.0), tl),
             "Mehrphotonen-Pulse helfen dem Faelscher")
        # 7. Die Tabelle rechnet die Leitung mit ihren Mehrphotonen-Pulsen und theta.
        zl = [p for w, _, p in zeilen() if w.startswith("Photonen über Leitung")]
        erwartet = [besteht(kl, fehler_photon(fr + m / 5, 2.0), tl) for m in (0, 2, 3)]
        soll(zl == erwartet, "Zeilen der Leitung mit frei und theta gerechnet")

    # 8. Jede Zeile der Tabelle (UEBERGANG.md 3), unabhaengig von zeilen()
    #    hingeschrieben: Name, Angreifer, Pruefgroesse, Fehlerrate je Treffer,
    #    Urteil (bricht: besteht oefter als ZIEL) und die ganze gedruckte Zeile
    #    mit den Spaltenbreiten 54 und 52 und der Marke „← bricht“, so wie
    #    UEBERGANG.md 3 sie zeigt. 0.001 und 2^-10 legen die Schwelle der
    #    Schreibweise (1e-3) von beiden Seiten fest.
    soll([_fmt(x) for x in (1.0, 0.0, 2.0 ** -282, 0.099, 0.005, 0.001, 2.0 ** -10)]
         == ["1 (immer)", "0", "2^-282", "0.099", "0.005", "0.001", "2^-10"], "Schreibweise der Werte")
    soll((wk.k_note(4, 1, 1), wk.k_note(4, 3, 5)) == (840, 3472), "Pruefgroessen 840 (1 von 1) und 3472 (3 von 5)")
    if r["ok"]:
        soll((r["k"], r["tol"], f"{r['frei']:.1%}") == (7320, 4, "7.0%"), "Leitung: k 7320, tol 4, frei 7.0%")
        kl, tl, fr = r["k"], r["tol"], r["frei"]
        kn, lam = wp.KLON_FEHLER, wp.faelscher_schranke(2.0)
        heute, abschn, ideal = "Cloud, heute (1 von 1, k 840)", "Cloud, Abschnitte (3 von 5, k 3472)", "Photonen, ideal (3 von 5, k 3472)"
        leit = f"Photonen über Leitung (θ 2°, frei {fr:.1%}, tol {tl}, k {kl})"
        # (Name, Angreifer, k und Toleranz oder None fuer einen festen Wert,
        #  Fehlerrate je Treffer oder fester Wert, bricht, gedruckt)
        m = "  ← bricht"
        b = "1 (immer)" + m
        erwartet = [
            ("Zertifikat, offline", "Kopie", None, 1.0, True, b),
            ("Zertifikat, Kette prüft online", "Kopie (die Kette weist ab; das ist eine Buchung)", None, 0.0, False, "0"),
            (heute, "Inhaberin allein", (840, 4), 0.5, False, "2^-282"),
            (heute, "mit dem einzigen Präparator (C1) oder dem Anbieter", (840, 4), 0.0, True, b),
            (abschn, "mit 2 von 5 Präparatorinnen", (3472, 4), 0.5 * 3 / 5, False, "2^-532"),
            (abschn, "mit dem Anbieter (sieht alle Aufträge)", (3472, 4), 0.0, True, b),
            (ideal, "Inhaberin allein, eigenes Gerät", (3472, 4), kn, False, "2^-155"),
            (ideal, "Inhaberin mit der Kasse im Bund", (3472, 4), kn, False, "2^-155"),
            (ideal, "mit 2 von 5 Sendern", (3472, 4), kn * 3 / 5, False, "2^-48"),
            (ideal, "mit 3 von 5 Sendern", (3472, 4), kn * 2 / 5, True, "2^-12" + m),
            (leit, "Inhaberin allein (Mehrphotonen-Pulse frei)", (kl, tl), lam * (1 - fr), False, "2^-232"),
            (leit, "mit 2 von 5 Sendern", (kl, tl), lam * (1 - fr - 2 / 5), False, "2^-50"),
            (leit, "mit 3 von 5 Sendern", (kl, tl), lam * (1 - fr - 3 / 5), True, "0.099" + m),
        ]
        tab, gedruckt = zeilen(), tabelle_zeilen()
        soll(len(tab) == len(gedruckt) == len(erwartet), f"Tabelle: {len(tab)} Zeilen, erwartet {len(erwartet)}")
        for (weg, wer, p), z, (weg_s, wer_s, kt, c_s, bricht_s, text_s) in zip(tab, gedruckt, erwartet):
            wert = c_s if kt is None else besteht(kt[0], c_s, kt[1])
            soll((weg, wer) == (weg_s, wer_s), f"Tabelle: Zeile {weg} / {wer}, erwartet {weg_s} / {wer_s}")
            soll(math.isclose(p, wert, rel_tol=1e-9, abs_tol=0.0), f"Tabelle: {weg} / {wer}: {_fmt(p)}, erwartet {_fmt(wert)}")
            soll((p > ZIEL) == bricht_s, f"Tabelle: {weg} / {wer}: Urteil {'bricht' if p > ZIEL else 'haelt'}, erwartet das andere")
            soll(z == f"{weg_s:<54} | {wer_s:<52} | {text_s}" and (m in z) == bricht_s,
                 f"Tabelle gedruckt: {z!r}, erwartet Wert {text_s!r} in Spalten der Breite 54 und 52")
        # tabelle() druckt nach drei Kopfzeilen genau diese Zeilen.
        aus = io.StringIO()
        with contextlib.redirect_stdout(aus):
            tabelle()
        soll(aus.getvalue().splitlines()[3:3 + len(gedruckt)] == gedruckt, "tabelle() druckt die Zeilen von tabelle_zeilen()")

    for f_ in fehler:
        print("FEHLER:", f_)
    print("uebergang: Selbsttest", "bestanden" if not fehler else "NICHT bestanden")
    return not fehler


if __name__ == "__main__":
    if "--selbsttest" in sys.argv:
        sys.exit(0 if selbsttest() else 1)
    tabelle()
