#!/usr/bin/env python3
"""Simulation: Einmaligkeit ohne Staat ("Treffen + Buergen + Pfand").

Rechnet die Angriffe aus forschung/einmaligkeit/BERICHT_2026-11-28.md durch, mit
festem Zufall (reproduzierbar). Nur Analyse, kein Teil der Kette.

Modell (bewusst einfach, jede Annahme steht als Parameter):
  - Alle aktiven Registrierungen einer Region treffen sich C-mal im Jahr zur
    selben Stunde. drand lost sie in Gruppen zu G Menschen an verschiedenen Orten.
  - Ein Anteil F der Teilnehmenden ist unehrlich (bestaetigt auch Abwesende).
    Eine Gruppe bestaetigt einen Abwesenden nur, wenn ALLE anderen unehrlich sind.
  - Neuanfang: Wer als A aufhoert und als B neu anfaengt, braucht 2 Buergen und
    trifft bei jedem Treffen G-1 zufaellige Menschen aus seinem Los-Pool (Groesse
    POOL). Wer A frueher begegnet ist, erkennt B mit Wahrscheinlichkeit R.
    Ehrliche Buergen, die A kannten, verraten ihn sofort; deshalb braucht ein
    Neuanfang unehrliche Buergen (je mit Wahrscheinlichkeit F zu finden, sonst
    muss er Fremde ueberzeugen: Wahrscheinlichkeit FREMD je Buerge).
  - Anfechtung durch gleichzeitiges Erscheinen: ein ehrlicher Mensch faellt nur,
    wenn er nicht erscheinen kann (Wahrscheinlichkeit AUSFALL) und die
    aufsuchende Variante ihn nicht erreicht (AUFSUCHEN_FEHLT).

Aufruf:  python3 -I forschung/einmaligkeit/simulation.py [--selbsttest]
"""
import random
import sys

G = 6            # Gruppengroesse
C = 4            # Treffen im Jahr
LAUFE = 20000    # Monte-Carlo-Laeufe je Zeile


def gleichzeitig(f, jahre, rnd):
    """Anteil der Laeufe, in denen eine ZWEITE gleichzeitige Registrierung
    (oder ein vermietetes Konto ohne den Menschen) alle Treffen ueberlebt."""
    ueberlebt = 0
    for _ in range(LAUFE):
        ok = True
        for _ in range(C * jahre):
            # Gruppe des abwesenden Kontos: G-1 andere, jeder unehrlich mit f
            if not all(rnd.random() < f for _ in range(G - 1)):
                ok = False
                break
        ueberlebt += ok
    return ueberlebt / LAUFE


def gleichzeitig_exakt(f, jahre):
    return (f ** (G - 1)) ** (C * jahre)


def neuanfang(pool, f, r, fremd, a_treffen, b_treffen, rnd):
    """Anteil der Neuanfaenge, die nach b_treffen Treffen noch NICHT entdeckt sind."""
    durch = 0
    for _ in range(LAUFE):
        # Buergen: unehrlich (f) oder ein Fremder, der sich taeuschen laesst (fremd)
        if not all(rnd.random() < f + (1 - f) * fremd for _ in range(2)):
            continue
        # A ist frueher m verschiedenen Menschen aus dem Pool begegnet
        m = min(pool - 1, a_treffen * (G - 1))
        entdeckt = False
        for _ in range(b_treffen):
            for _ in range(G - 1):
                if rnd.random() < m / (pool - 1) and rnd.random() < r:
                    entdeckt = True
                    break
            if entdeckt:
                break
        durch += not entdeckt
    return durch / LAUFE


def ehrlich_faellt(ausfall, aufsuchen_fehlt):
    return ausfall * aufsuchen_fehlt


def tabelle():
    rnd = random.Random(1926)
    zeilen = []
    zeilen.append("A1 Zweite gleichzeitige Registrierung / vermietetes Konto ohne den Menschen")
    zeilen.append("   (ueberlebt alle Treffen eines Jahres, Gruppe 6, 4 Treffen)")
    for f in (0.05, 0.10, 0.20, 0.30):
        zeilen.append(f"   unehrlich {f:4.0%}: exakt {gleichzeitig_exakt(f, 1):.1e}"
                      f"   je Treffen {f ** (G - 1):.1e}")
    zeilen.append("")
    zeilen.append("A2 Neuanfang nach Austritt: Anteil, der nach 1 Jahr (4 Treffen) unentdeckt ist")
    zeilen.append("   (A war 4x dabei, Wiedererkennen R; Buergen: unehrlich F oder Fremde 10 %)")
    for pool in (100, 300, 1000, 10000):
        werte = []
        for r in (0.5, 0.8):
            werte.append(f"R={r}: {neuanfang(pool, 0.10, r, 0.10, 4, 4, rnd):6.1%}")
        zeilen.append(f"   Los-Pool {pool:>6}: " + "   ".join(werte))
    zeilen.append("")
    zeilen.append("A3 Neuanfang, wenn Buergen leicht zu finden sind (F=0,3, Fremde 30 %), Pool 300, R=0,5")
    for b in (4, 8, 16):
        zeilen.append(f"   nach {b:>2} Treffen unentdeckt: {neuanfang(300, 0.30, 0.5, 0.30, 4, b, rnd):6.1%}")
    zeilen.append("")
    zeilen.append("A4 Ehrlicher Mensch faellt bei einer Anfechtung durch gleichzeitiges Erscheinen")
    for ausfall in (0.02, 0.05, 0.10):
        for fehlt in (0.0, 0.1, 1.0):
            zeilen.append(f"   kann nicht kommen {ausfall:4.0%}, aufsuchend nicht erreichbar {fehlt:4.0%}:"
                          f" {ehrlich_faellt(ausfall, fehlt):6.2%}")
    return zeilen


def selbsttest():
    rnd = random.Random(7)
    # Monte Carlo trifft die exakte Formel fuer gleichzeitige Doppelung (grosses f)
    mc = gleichzeitig(0.6, 1, rnd)
    ex = gleichzeitig_exakt(0.6, 1)
    assert abs(mc - ex) < 0.01, (mc, ex)
    # Ehrliche Gruppe (f=0): Doppelung faellt immer
    assert gleichzeitig(0.0, 1, rnd) == 0.0
    # Ohne Buergen-Chance kein Neuanfang
    assert neuanfang(300, 0.0, 0.5, 0.0, 4, 4, rnd) == 0.0
    # Kleiner Pool entdeckt mehr als grosser
    klein = neuanfang(100, 0.5, 0.5, 0.5, 4, 4, rnd)
    gross = neuanfang(10000, 0.5, 0.5, 0.5, 4, 4, rnd)
    assert klein < gross, (klein, gross)
    # Mehr Treffen entdecken mehr
    assert neuanfang(300, 0.5, 0.5, 0.5, 4, 16, rnd) < neuanfang(300, 0.5, 0.5, 0.5, 4, 2, rnd)
    # Aufsuchende Variante: ohne Luecke faellt kein Ehrlicher
    assert ehrlich_faellt(0.1, 0.0) == 0.0
    print("Selbsttest ok")


if __name__ == "__main__":
    if "--selbsttest" in sys.argv:
        selbsttest()
    else:
        print("\n".join(tabelle()))
