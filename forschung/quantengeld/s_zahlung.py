#!/usr/bin/env python3
"""Variante S, Zahlung auf der Kette (QK3): Empfaenger, Betrag, Wechselgeld.

Forschung und Spezifikation, noch nicht im Knoten. Keine Abhaengigkeiten.
Einordnung und Bauschritte: UMSTELLUNG.md, Abschnitt 3.4.

WOZU
  Bisher stehen zwei Annahmestellen schon bei der Ausgabe eines Tokens fest,
  und nur eine von ihnen kann ihn einloesen, immer im Ganzen. Einen Vorrat, mit
  dem man irgendwen bezahlt, gibt es so nicht. Hier nennt erst die Zahlung den
  Empfaenger und den Betrag; der Rest geht als Wechselgeld zurueck.

ABLAUF
  1. Ausgabe: wie bisher Deckung, Wurzel ueber alle Stellen, t von v
     Validatoren, Toleranz, Inhaberin. KEINE Annahmestellen, keine geheimen
     Stichproben. Die Inhaberin hat ihre Basen y und die Ergebnisse x.
  2. Vorlage: Sie unterschreibt K, Nummer, Empfaenger, Betrag, Adresse des
     Wechselgelds, Ende der Gueltigkeit und die Hashes von y und x. Einreichen
     darf sie jeder, denn eine Kopie zahlt nur dasselbe an denselben Empfaenger.
     Die Kette nimmt je Token eine Vorlage zur Zeit an und legt mit der ersten
     (y, x) fuer immer fest.
  3. Offenlegung: Ist die Vorlage endgueltig, geben die Validatoren ihre Anteile
     heraus. Wer t davon hat, setzt die gesalzenen Werte w zusammen und reicht
     ALLE in einer Transaktion ein. Die Kette rechnet aus ihnen die Wurzel neu.
     Darum braucht sie keine Merkle-Pfade und keine Anteile.
  4. Urteil: Gezaehlt werden alle Stellen mit u_i == y_i (Treffer) und davon die
     mit x_i != t_i (Fehler). Bestanden: Der Betrag geht an den Empfaenger, der
     Rest an die Adresse des Wechselgelds. Nicht bestanden: Der Wert geht an den
     Menschen zurueck, der ausgegeben hat, wie nach dem Ende der Laufzeit. Der
     Token ist in beiden Faellen weg.
  5. Legt niemand in der Frist offen, endet die Vorlage ohne Urteil. Die naechste
     braucht die naechste Nummer und dieselben (y, x).

WARUM KEINE STICHPROBE
  Der Plan sah eine Stichprobe aus einem Zufall vor, der erst nach der Vorlage
  feststeht. Er schuetzt davor, dass jemand die geprueften Stellen vorher kennt.
  Werden alle Stellen geprueft, gibt es nichts vorher zu kennen. Das spart den
  Zufall, das Warten auf ihn und die Pfade.

WARUM (y, x) MIT DER ERSTEN VORLAGE FESTLIEGT
  Eine Offenlegung kann bekannt werden, ohne dass sie gebucht wird: Sie wartet
  in der Schlange, waehrend die Frist ablaeuft. Dann kennt jeder u und t. Duerfte
  die naechste Vorlage andere (y, x) nennen, bestuende sie auch ohne Messung.

WARUM KEIN PFAND DER INHABERIN
  Das Pfand (Deckung + 10 %) ersetzt der zweiten Annahmestelle den Schaden, wenn
  sie in gutem Glauben angenommen hat, bevor die Kette gebucht hat. Hier gibt es
  keine zweite Stelle, und bezahlt ist erst, wer die Buchung sieht. Eine zweite
  Vorlage desselben Tokens weist die Kette ab. Es gibt keinen Schaden, den ein
  Pfand ersetzen koennte.

WARUM DER WERT NACH EINEM FEHLSCHLAG ZURUECKGEHT
  Wer den Schluessel der Inhaberin stiehlt, aber nicht gemessen hat, kann einen
  Token vorlegen und verbrennen. Ginge der Wert ans Grundeinkommen, waere das ein
  Schaden fuer die Inhaberin. So bekommt der Dieb nichts, und sie verliert nichts.
  Ein Gewinn ist es fuer niemanden: Der Wert war vorher ihrer.

WAS DIE PRUEFUNG LEISTET, UND WAS NICHT (ehrlich)
  - Sie belegt: Wer vorlegt, hat diesen Token gemessen. Der Schluessel allein
    reicht nicht. Ohne Messung ist jede Stelle mit passender Basis geraten.
  - Vor doppeltem Ausgeben schuetzt die KETTE (K genau einmal), nicht die Physik.
    Das ist bei jedem Token so, den die Kette bucht.
  - Die Pruefgroessen sind fuer den Kloner gerechnet, der zwei Stellen beliefert
    (K_TABELLE, 2^-40). Eine Kopie bringt hier nichts, weil K nur einmal gebucht
    wird. Uebrig bleibt, wer nicht gemessen hat: hoechstens 2^-206 (--tabelle).
  - Wer t oder mehr Validatoren hat, kennt u und t und braucht keine Messung.
  - Nur mit Netz: Bezahlt ist erst, was die Kette gebucht hat. Annehmen ohne Netz
    geht hiermit nicht; dafuer bleibt der bisherige Weg (s_kette.py).

Aufruf:  python3 -I s_zahlung.py [--selbsttest | --tabelle]
"""
from __future__ import annotations

import hmac
import importlib.util
import math
import os
import random
import sys


def _laden(name: str):
    spec = importlib.util.spec_from_file_location(name, os.path.join(os.path.dirname(os.path.abspath(__file__)), name + ".py"))
    m = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(m)
    return m


sk = _laden("s_kette")
wk = sk.wk
Abgewiesen = sk.Abgewiesen

DOM = "aequitas-quanten-s-zahlung-v1"
CHAIN_ID = 1926

TOL = 2                         # Prozent, wie die App
N_MAX = 1760                    # Stellen je Token: groesster Eintrag der Tabelle bei 2 %
W_HEX = 32                      # Zeichen je Wert w (16 Byte)
RUMPF_MAX = 64 * 1024           # Grenze der Routen im Knoten
RUMPF_SONST = 1024              # Platz fuer alles ausser den Werten

FRIST_OFFEN = 1800              # Sekunden von der Vorlage bis zur Offenlegung
VORLAGE_HOECHSTENS = 3600       # so weit darf "bis" hoechstens in der Zukunft liegen
LAUFZEIT = 90 * 86400           # quantenWLaufzeit

ZIEL = 2.0 ** -40               # hoechstens so oft besteht, wer nicht gemessen hat
GRUNDEINKOMMEN = "grundeinkommen"
SYSTEM = frozenset({GRUNDEINKOMMEN, "topf"})


def bits_hash(bits: list[int]) -> str:
    return wk.h(bytes(bits)).hex()


def vorlage_text(K: str, nr: int, an: str, betrag: int, wechsel: str, bis: int, y: list[int], x: list[int]) -> str:
    """Was die Inhaberin unterschreibt. Die Nummer verhindert, dass eine alte
    Vorlage wieder gilt; "bis" verhindert, dass eine nie eingereichte spaeter
    noch zahlt."""
    return f"{DOM}|chain:{CHAIN_ID}|{K}|{nr}|{an}|{betrag}|{wechsel}|{bis}|{bits_hash(y)}|{bits_hash(x)}"


def zaehlen(y: list[int], x: list[int], u: list[int], t: list[int]) -> tuple[int, int]:
    """Treffer und Fehler ueber alle Stellen."""
    treffer = [i for i in range(len(y)) if y[i] == u[i]]
    return len(treffer), sum(x[i] != t[i] for i in treffer)


def besteht(treffer: int, fehler: int, tol: int) -> bool:
    """Das Urteil der Kette (quantenWUrteil): ganze Zahlen, kein Gleitkomma.
    Zu wenige Treffer bestehen nicht."""
    return treffer >= wk.MIN_TREFFER and fehler * 100 <= tol * treffer


class KetteZ:
    """Was die Kette je Token weiss, und die Regeln. Der Wert eines Tokens ist
    hier eine Zahl; im Knoten haengt er an den Anteilen im Topf und sinkt mit der
    Umlaufabgabe (umlaufabgabe())."""

    def __init__(self):
        self.token: dict[str, dict] = {}
        self.tote: dict[str, str] = {}
        self.konto: dict[str, int] = {GRUNDEINKOMMEN: 0}
        self.schluessel: dict[str, bytes] = {}

    def summe(self) -> int:
        return sum(self.konto.values()) + sum(e["wert"] for e in self.token.values())

    def ausgeben(self, K: str, n: int, inhaberin: str, wurzel: bytes, deckung: int, von: str, zeit: int,
                 t: int = 1, v: int = 1, tol: int = TOL):
        """von: der Mensch, der ausgibt. Er zahlt die Deckung, und an ihn geht
        der Wert zurueck, wenn nichts daraus wird."""
        if K in self.token or K in self.tote:
            raise Abgewiesen("K schon da")
        if not 1 <= t <= v:
            raise Abgewiesen("Ausgabe: Schwelle")
        k = wk.k_note(tol, t, v)
        if k == 0 or not k <= n <= N_MAX:
            raise Abgewiesen("Ausgabe: Zahl der Stellen oder Toleranz")
        if deckung <= 0 or self.konto.get(von, 0) < deckung or inhaberin not in self.schluessel:
            raise Abgewiesen("Ausgabe: Deckung oder Inhaberin")
        self.konto[von] -= deckung
        self.token[K] = {"n": n, "inhaberin": inhaberin, "wurzel": wurzel, "wert": deckung, "von": von, "zeit": zeit,
                         "tol": tol, "nr": 0, "fest": None, "vorlage": None}

    def vorlegen(self, K: str, an: str, betrag: int, wechsel: str, bis: int, nr: int, y: list[int], x: list[int],
                 unterschrift: str, zeit: int):
        """Einreichen darf jeder; es zaehlt nur die Unterschrift der Inhaberin."""
        e = self.token.get(K)
        if e is None:
            raise Abgewiesen("Vorlage: Token ist nicht (mehr) da")
        self._frist(e, zeit)
        if zeit > e["zeit"] + LAUFZEIT:
            raise Abgewiesen("Vorlage: Laufzeit vorbei")
        if e["vorlage"] is not None:
            raise Abgewiesen("Vorlage: schon eine offen")
        if nr != e["nr"]:
            raise Abgewiesen("Vorlage: Nummer")
        if not zeit <= bis <= zeit + VORLAGE_HOECHSTENS:
            raise Abgewiesen("Vorlage: abgelaufen oder zu lange gueltig")
        for liste in (y, x):
            if len(liste) != e["n"] or any(b not in (0, 1) for b in liste):
                raise Abgewiesen("Vorlage: Form von y oder x")
        if any(not a or a in SYSTEM or a not in self.konto for a in (an, wechsel)):
            raise Abgewiesen("Vorlage: Empfaenger oder Adresse des Wechselgelds")
        if not 1 <= betrag <= e["wert"]:
            raise Abgewiesen("Vorlage: Betrag")
        text = vorlage_text(K, nr, an, betrag, wechsel, bis, y, x)
        if not hmac.compare_digest(sk.sig(self.schluessel[e["inhaberin"]], text), unterschrift):
            raise Abgewiesen("Vorlage: nicht von der Inhaberin unterschrieben")
        fest = bits_hash(y + x)
        if e["fest"] is not None and e["fest"] != fest:
            raise Abgewiesen("Vorlage: andere Basen oder Ergebnisse als in der ersten")
        e["fest"] = fest
        e["nr"] += 1
        e["vorlage"] = {"an": an, "betrag": betrag, "wechsel": wechsel, "y": list(y), "x": list(x), "zeit": zeit}

    def offenlegen(self, K: str, werte: list[int], zeit: int) -> bool:
        """Alle Werte w in einer Transaktion; einreichen darf sie jeder. Ein
        falscher Wert aendert die Wurzel: Dann ist nichts geschehen, und die
        Vorlage bleibt offen."""
        e = self.token.get(K)
        if e is None:
            raise Abgewiesen("Offenlegung: Token ist nicht (mehr) da")
        self._frist(e, zeit)
        vo = e["vorlage"]
        if vo is None:
            raise Abgewiesen("Offenlegung: keine Vorlage")
        # Beides begrenzt nur die Arbeit; binden tut die Wurzel (jedes Blatt nennt
        # seine Stelle und den ganzen Wert).
        if len(werte) != e["n"] or any(not 0 <= w < 1 << (wk.SALZ_BITS + 2) for w in werte):
            raise Abgewiesen("Offenlegung: Zahl oder Groesse der Werte")
        if wk.merkle_wurzel([wk.pruefsumme(K, i, w) for i, w in enumerate(werte)]) != e["wurzel"]:
            raise Abgewiesen("Offenlegung: Wurzel passt nicht")
        u, t = zip(*(wk.zerlegen(w) for w in werte))
        gut = besteht(*zaehlen(vo["y"], vo["x"], list(u), list(t)), e["tol"])
        if gut:
            # Die Umlaufabgabe kann den Wert seit der Vorlage gesenkt haben:
            # Dann bekommt der Empfaenger alles, was noch da ist.
            an_empfaenger = min(vo["betrag"], e["wert"])
            self.konto[vo["an"]] += an_empfaenger
            self.konto[vo["wechsel"]] += e["wert"] - an_empfaenger
        else:
            self.konto[e["von"]] += e["wert"]
        self._ende(K, "eingeloest" if gut else "nicht bestanden")
        return gut

    def _frist(self, e: dict, zeit: int):
        vo = e["vorlage"]
        if vo is not None and zeit > vo["zeit"] + FRIST_OFFEN:
            e["vorlage"] = None

    def ablaufen(self, K: str, zeit: int):
        """Nach der Laufzeit, von jedem auszuloesen (QK2)."""
        e = self.token.get(K)
        if e is None:
            raise Abgewiesen("Ablaufen: Token ist nicht (mehr) da")
        self._frist(e, zeit)
        if zeit <= e["zeit"] + LAUFZEIT or e["vorlage"] is not None:
            raise Abgewiesen("Ablaufen: zu frueh, oder eine Vorlage ist offen")
        self.konto[e["von"]] += e["wert"]
        self._ende(K, "abgelaufen")

    def _ende(self, K: str, urteil: str):
        del self.token[K]
        self.tote[K] = urteil

    def umlaufabgabe(self, promille: int):
        for e in self.token.values():
            ab = e["wert"] * promille // 1000
            e["wert"] -= ab
            self.konto[GRUNDEINKOMMEN] += ab


def freigeben(kette: KetteZ, K: str, praegung) -> list[int]:
    """Der Dienst der Validatoren: Anteile gibt er nur zu einer Vorlage heraus,
    die auf der Kette steht (im Knoten: endgueltig). Dann ist (y, x) schon fest."""
    e = kette.token.get(K)
    if e is None or e["fest"] is None:
        raise Abgewiesen("Freigabe: noch keine Vorlage")
    wer = list(range(1, praegung.t + 1))
    return [wk.zusammensetzen([(xv, praegung.tresor[xv][i]) for xv in wer]) for i in range(praegung.n)]


# ------------------------------------------------------------ Rechnung

def ohne_messung(n: int, bekannt: int, tol: int) -> float:
    """Wie wahrscheinlich besteht, wer NICHT gemessen hat und `bekannt` Stellen
    aus einer Absprache kennt? Exakt, mit ganzen Zahlen.

    Auf den bekannten Stellen waehlt er die richtige Basis und das richtige
    Ergebnis: lauter Treffer ohne Fehler. Auf den anderen m Stellen sind Basis und
    Ergebnis fuer ihn gleichverteilt. Was er auch nennt, jede ist mit 1/2 ein
    Treffer und dann mit 1/2 ein Fehler."""
    m = n - bekannt
    summe = 0
    for h in range(m + 1):
        treffer = bekannt + h
        if treffer < wk.MIN_TREFFER:
            continue
        gut, c = 0, 1                       # c = C(h, f)
        for f in range(min(h, tol * treffer // 100) + 1):
            gut += c
            c = c * (h - f) // (f + 1)
        summe += math.comb(m, h) * gut << (m - h)
    return math.ldexp(1.0, -1074) if summe == 0 else 2.0 ** (math.log2(summe) - 2 * m)


def bekannte_stellen(n: int, f16: int) -> int:
    return -(-f16 * n // 16)


def kleinstes_n(f16: int, tol: int) -> int:
    """Wie klein ein Token fuer dieselben 2^-40 sein duerfte (Vielfaches von 8)."""
    return next((n for n in range(8, N_MAX + 1, 8) if ohne_messung(n, bekannte_stellen(n, f16), tol) <= ZIEL), 0)


def rumpf(n: int) -> int:
    return n * W_HEX + RUMPF_SONST


def tabelle():
    print("Toleranz 2 %; f = Anteil der Stellen, den eine Absprache unter der Schwelle kennt")
    print("  f     n   ohne Messung   Rumpf   bisher: Stellen, Teile   (kleinstes n)")
    for f16, n in enumerate(wk.K_TABELLE[TOL]):
        p = ohne_messung(n, bekannte_stellen(n, f16), TOL)
        print(f"{f16:2d}/16 {n:5d}   2^{math.log2(p):7.1f}   {rumpf(n) / 1024:4.1f} KiB   {2 * n:5d}, {-(-n // wk.OFFEN_TEIL):3d}"
              f"               {kleinstes_n(f16, TOL):4d}")


# ------------------------------------------------------------ Selbsttest

T0, WERT = 1_800_000_000, 100_000_000


def welt(rng: random.Random, n: int = 552, t: int = 1, v: int = 1, e: float = 0.002):
    """Kette mit einem Token: anna gibt aus und haelt, laden und kiosk empfangen."""
    kette = KetteZ()
    for name, geld in (("anna", 2 * WERT), ("anna-konto", 0), ("laden", 0), ("kiosk", 0), ("dieb", 0)):
        kette.konto[name] = geld
    kette.schluessel["anna-token"] = b"schluessel der inhaberin"
    K = rng.randbytes(32).hex()
    praegung = sk.AusgabeAbschnitte(K, n, t, v, [random.Random(rng.random()) for _ in range(v)])
    y = [rng.randrange(2) for _ in range(n)]
    x = praegung.messen(y, e, rng)
    kette.ausgeben(K, n, "anna-token", praegung.wurzel, WERT, "anna", T0, t, v)
    return kette, K, praegung, y, x


def vorlegen(kette, K, y, x, zeit, an="laden", betrag=WERT // 4, wechsel="anna-konto", nr=None, bis=None,
             schluessel=b"schluessel der inhaberin"):
    nr = kette.token[K]["nr"] if nr is None else nr
    bis = zeit + 600 if bis is None else bis
    kette.vorlegen(K, an, betrag, wechsel, bis, nr, y, x, sk.sig(schluessel, vorlage_text(K, nr, an, betrag, wechsel, bis, y, x)), zeit)


def selbsttest() -> bool:
    fehler: list[str] = []

    def soll(bed, text):
        if not bed:
            fehler.append(text)

    def abgewiesen(f, text):
        try:
            f()
            fehler.append(f"nicht abgewiesen: {text}")
        except Abgewiesen:
            pass

    rng = random.Random(311226)

    # 1. Gutfall: Betrag und Wechselgeld, Geld erhalten, K danach verbraucht.
    kette, K, pr, y, x = welt(rng)
    s0 = kette.summe()
    vorlegen(kette, K, y, x, T0 + 10)
    w = freigeben(kette, K, pr)
    soll(kette.offenlegen(K, w, T0 + 20), "ehrliche Zahlung besteht nicht")
    soll((kette.konto["laden"], kette.konto["anna-konto"], kette.konto["anna"]) == (WERT // 4, WERT - WERT // 4, WERT),
         f"Betrag oder Wechselgeld: {kette.konto}")
    soll(kette.summe() == s0 and kette.tote[K] == "eingeloest", "Geld nicht erhalten oder Urteil")
    abgewiesen(lambda: kette.offenlegen(K, w, T0 + 21), "zweite Offenlegung")
    abgewiesen(lambda: kette.vorlegen(K, "kiosk", 1, "anna-konto", T0 + 600, 1, y, x, "", T0 + 22), "Vorlage zu einem verbrauchten Token")
    abgewiesen(lambda: kette.ausgeben(K, 552, "anna-token", pr.wurzel, WERT, "anna", T0 + 30), "K zweimal ausgegeben")
    # Der ganze Wert, und drei von fuenf Validatoren.
    kette, K, pr, y, x = welt(rng, n=wk.k_note(TOL, 3, 5), t=3, v=5)
    vorlegen(kette, K, y, x, T0 + 10, betrag=WERT)
    soll(kette.offenlegen(K, freigeben(kette, K, pr), T0 + 20) and kette.konto["laden"] == WERT and kette.konto["anna-konto"] == 0,
         "ganzer Wert mit drei von fuenf")

    # 2. Kopie: Wer die Vorlage sieht, kann nichts an ihr aendern.
    kette, K, pr, y, x = welt(rng)
    bis = T0 + 600
    gut = ("laden", WERT // 4, "anna-konto", bis, 0, y, x)
    unterschrift = sk.sig(kette.schluessel["anna-token"], vorlage_text(K, 0, "laden", WERT // 4, "anna-konto", bis, y, x))
    y1, x1 = [1 - y[0]] + y[1:], [1 - x[0]] + x[1:]
    for was, wert in ((0, "dieb"), (1, WERT // 4 + 1), (2, "dieb"), (3, bis + 1), (5, y1), (6, x1)):
        falsch = list(gut)
        falsch[was] = wert
        abgewiesen(lambda: kette.vorlegen(K, *falsch, unterschrift, T0 + 10), f"Kopie mit anderem Feld {was}")
    soll(kette.token[K]["fest"] is None and kette.token[K]["nr"] == 0, "abgewiesene Kopie hat etwas veraendert")
    abgewiesen(lambda: vorlegen(kette, K, y, x, T0 + 10, schluessel=b"dieb"), "fremder Schluessel")
    kette.vorlegen(K, *gut, unterschrift, T0 + 10)      # unveraendert darf sie jeder einreichen
    # Zwei Zahlungen aus einem Token: Nur eine kommt durch.
    abgewiesen(lambda: vorlegen(kette, K, y, x, T0 + 11, an="kiosk"), "zweite Vorlage neben der offenen")

    # Die Unterschrift zu einem Token gilt fuer keinen anderen derselben Inhaberin.
    kette.ausgeben("ab" * 32, 552, "anna-token", pr.wurzel, WERT, "anna", T0)
    abgewiesen(lambda: kette.vorlegen("ab" * 32, *gut, unterschrift, T0 + 12), "Unterschrift eines anderen Tokens")

    # 3. Wiederholung nach der Frist: Die alte Vorlage gilt nicht wieder.
    abgewiesen(lambda: kette.offenlegen(K, freigeben(kette, K, pr), T0 + 10 + FRIST_OFFEN + 1), "Offenlegung nach der Frist")
    spaet = T0 + 10 + FRIST_OFFEN + 2
    abgewiesen(lambda: kette.vorlegen(K, *gut, unterschrift, spaet), "alte Vorlage nach der Frist")
    abgewiesen(lambda: vorlegen(kette, K, y, x, spaet, nr=0), "Nummer noch einmal")
    abgewiesen(lambda: vorlegen(kette, K, y, x, spaet, nr=2), "Nummer uebersprungen")
    vorlegen(kette, K, y, x, spaet, an="kiosk")
    soll(kette.offenlegen(K, freigeben(kette, K, pr), spaet + FRIST_OFFEN) and kette.konto["kiosk"] == WERT // 4,
         "zweiter Versuch mit denselben Ergebnissen, in der letzten Sekunde der Frist")
    # Auch nicht unter der neuen Nummer, solange "bis" noch gilt.
    kette, K, pr, y, x = welt(rng)
    bis = T0 + 10 + VORLAGE_HOECHSTENS
    unterschrift = sk.sig(kette.schluessel["anna-token"], vorlage_text(K, 0, "laden", WERT // 4, "anna-konto", bis, y, x))
    kette.vorlegen(K, "laden", WERT // 4, "anna-konto", bis, 0, y, x, unterschrift, T0 + 10)
    spaet = T0 + 11 + FRIST_OFFEN
    abgewiesen(lambda: kette.vorlegen(K, "laden", WERT // 4, "anna-konto", bis, 1, y, x, unterschrift, spaet), "alte Unterschrift unter der neuen Nummer")

    # 4. Ohne Messung, nur mit dem Schluessel: Niemand bekommt etwas, die
    # Inhaberin verliert nichts.
    for lauf in range(40):
        kette, K, pr, y, x = welt(rng)
        s0 = kette.summe()
        vorlegen(kette, K, [rng.randrange(2) for _ in y], [rng.randrange(2) for _ in x], T0 + 10, an="dieb", betrag=WERT, wechsel="dieb")
        soll(not kette.offenlegen(K, freigeben(kette, K, pr), T0 + 20), f"geraten und bestanden ({lauf})")
        soll(kette.konto["dieb"] == 0 and kette.konto["anna"] == 2 * WERT and kette.summe() == s0, "Fehlschlag: Wert nicht zurueck")

    # 5. Eine Offenlegung ist bekannt, aber nicht gebucht. Ohne die Regel "(y, x)
    # fest" zahlte der Dieb danach mit den abgelesenen Werten.
    for regel in (True, False):
        kette, K, pr, y, x = welt(rng)
        vorlegen(kette, K, [0] * 552, [0] * 552, T0 + 10, an="dieb", betrag=WERT)
        u, t = zip(*(wk.zerlegen(v) for v in freigeben(kette, K, pr)))
        spaet = T0 + 11 + FRIST_OFFEN
        if regel:
            abgewiesen(lambda: vorlegen(kette, K, list(u), list(t), spaet, an="dieb", betrag=WERT), "abgelesene Werte nach der Frist")
            abgewiesen(lambda: vorlegen(kette, K, list(u), [0] * 552, spaet, an="dieb", betrag=WERT), "nur die Basen abgelesen")
            abgewiesen(lambda: vorlegen(kette, K, [0] * 552, list(t), spaet, an="dieb", betrag=WERT), "nur die Ergebnisse abgelesen")
            vorlegen(kette, K, [0] * 552, [0] * 552, spaet, an="dieb", betrag=WERT)
            soll(not kette.offenlegen(K, freigeben(kette, K, pr), spaet + 1), "dieselben geratenen Werte bestehen beim zweiten Mal")
        else:
            kette.token[K]["fest"] = None
            vorlegen(kette, K, list(u), list(t), spaet, an="dieb", betrag=WERT)
            soll(kette.offenlegen(K, freigeben(kette, K, pr), spaet + 1), "Gegenprobe: ohne die Regel muesste der Angriff gelingen")
    kette, K, pr, y, x = welt(rng)
    abgewiesen(lambda: freigeben(kette, K, pr), "Anteile vor der Vorlage")

    # 6. Falsche Offenlegung: nichts geschieht, die Vorlage bleibt offen.
    kette, K, pr, y, x = welt(rng)
    abgewiesen(lambda: kette.offenlegen(K, [0] * 552, T0 + 5), "Offenlegung ohne Vorlage")
    vorlegen(kette, K, y, x, T0 + 10)
    w = freigeben(kette, K, pr)
    for was, falsch in (("ein Bit gedreht", [w[0] ^ 2] + w[1:]), ("vertauscht", [w[1], w[0]] + w[2:]), ("zu wenige", w[:-1]),
                        ("zu viele", w + [w[-1]]), ("negativ", [-1] + w[1:]), ("zu gross", [w[0] + (1 << 126)] + w[1:]),
                        ("viel zu gross", [1 << 130] + w[1:])):
        abgewiesen(lambda: kette.offenlegen(K, falsch, T0 + 20), f"Offenlegung {was}")
    soll(kette.token[K]["vorlage"] is not None and kette.offenlegen(K, w, T0 + 10 + FRIST_OFFEN), "richtige Offenlegung nach falschen")

    # 7. Form der Vorlage.
    kette, K, pr, y, x = welt(rng)
    for was, kw in (("Betrag 0", {"betrag": 0}), ("Betrag negativ", {"betrag": -1}), ("Betrag ueber dem Wert", {"betrag": WERT + 1}),
                    ("Empfaenger Grundeinkommen", {"an": GRUNDEINKOMMEN}), ("Empfaenger leer", {"an": ""}),
                    ("Wechselgeld an den Topf", {"wechsel": "topf"}), ("Wechselgeld ohne Adresse", {"wechsel": ""}),
                    ("abgelaufen", {"bis": T0 + 9}), ("zu lange gueltig", {"bis": T0 + 11 + VORLAGE_HOECHSTENS})):
        abgewiesen(lambda: vorlegen(kette, K, y, x, T0 + 10, **kw), was)
    abgewiesen(lambda: vorlegen(kette, K, y[:-1], x, T0 + 10), "y zu kurz")
    abgewiesen(lambda: vorlegen(kette, K, y, x[:-1] + [2], T0 + 10), "x kein Bit")
    vorlegen(kette, K, y, x, T0 + 10, bis=T0 + 10 + VORLAGE_HOECHSTENS)

    # 8. Umlaufabgabe zwischen Vorlage und Buchung: nie mehr, als da ist.
    kette, K, pr, y, x = welt(rng)
    s0 = kette.summe()
    vorlegen(kette, K, y, x, T0 + 10, betrag=WERT)
    kette.umlaufabgabe(1)
    soll(kette.offenlegen(K, freigeben(kette, K, pr), T0 + 20) and kette.konto["laden"] == WERT - WERT // 1000
         and kette.konto["anna-konto"] == 0 and kette.summe() == s0, "Umlaufabgabe waehrend der Zahlung")

    # 9. Laufzeit: Danach beginnt nichts Neues; was begonnen hat, laeuft zu Ende.
    ende = T0 + LAUFZEIT
    for fall in ("bezahlt", "abgelaufen", "abgelaufen, vorher neu versucht"):
        kette, K, pr, y, x = welt(rng)
        s0 = kette.summe()
        abgewiesen(lambda: kette.ablaufen(K, ende), "Ablaufen zu frueh")
        vorlegen(kette, K, y, x, ende)
        abgewiesen(lambda: kette.ablaufen(K, ende + 1), "Ablaufen neben einer offenen Vorlage")
        if fall == "bezahlt":
            soll(kette.offenlegen(K, freigeben(kette, K, pr), ende + 5) and kette.konto["laden"] == WERT // 4, "begonnene Zahlung am Ende")
        else:
            if fall != "abgelaufen":
                abgewiesen(lambda: vorlegen(kette, K, y, x, ende + 1 + FRIST_OFFEN), "neue Vorlage nach der Laufzeit")
            kette.ablaufen(K, ende + 1 + FRIST_OFFEN)
            soll(kette.konto["anna"] == 2 * WERT, "Ablaufen: Wert nicht zurueck")
        soll(kette.summe() == s0, "Geld nicht erhalten (Laufzeit)")

    # 10. Ausgabe: Zahl der Stellen, Schwelle, Deckung.
    kette, K, pr, y, x = welt(rng)
    for was, kw in (("zu wenige Stellen", {"n": 551}), ("zu viele", {"n": N_MAX + 1}), ("zu wenige fuer 3 von 5", {"n": wk.k_note(TOL, 3, 5) - 1, "t": 3, "v": 5}),
                    ("Schwelle 0", {"t": 0}), ("kein Validator", {"t": 0, "v": 0}), ("Schwelle ueber v", {"t": 2}), ("unbekannte Toleranz", {"tol": 7}),
                    ("keine Deckung", {"deckung": WERT + 1}), ("Deckung 0", {"deckung": 0})):
        a = {"n": 552, "deckung": WERT, "t": 1, "v": 1, "tol": TOL} | kw
        abgewiesen(lambda: kette.ausgeben("neu", a["n"], "anna-token", pr.wurzel, a["deckung"], "anna", T0, a["t"], a["v"], a["tol"]), was)

    # 11. Zahlen: Ohne Messung besteht bei jedem Eintrag der Tabelle, der in eine
    # Transaktion passt, hoechstens 2^-40, auch bei einer anderen Toleranz.
    for tol, zeile in wk.K_TABELLE.items():
        for f16, n in enumerate(zeile):
            if 0 < n <= N_MAX:
                p = ohne_messung(n, bekannte_stellen(n, f16), tol)
                soll(p <= ZIEL, f"tol = {tol}, f = {f16}/16, n = {n}: 2^{math.log2(p):.1f}")
    soll(N_MAX == max(wk.K_TABELLE[TOL]) and rumpf(N_MAX) <= RUMPF_MAX, "der groesste Token passt nicht in eine Transaktion")
    # Die Rechnung stimmt mit dem Zaehlen ueberein (kleiner Fall), und eine
    # Absprache, die alles kennt, besteht immer (Grenze, oben genannt).
    laeufe, durch = 20000, 0
    for _ in range(laeufe):
        u, t = [rng.randrange(2) for _ in range(12)], [rng.randrange(2) for _ in range(12)]
        durch += besteht(*zaehlen(u[:4] + [0] * 8, t[:4] + [0] * 8, u, t), 20)
    soll(abs(durch / laeufe - ohne_messung(12, 4, 20)) < 0.015, f"Rechnung {ohne_messung(12, 4, 20):.4f}, gezaehlt {durch / laeufe:.4f}")
    soll(ohne_messung(552, 552, TOL) == 1.0, "alles bekannt muss immer bestehen")
    soll(ohne_messung(3, 3, TOL) < 1e-300 and not besteht(wk.MIN_TREFFER - 1, 0, TOL), "zu wenige Treffer bestehen")
    soll(besteht(100, 2, 2) and not besteht(100, 3, 2) and not besteht(149, 3, 2) and besteht(150, 3, 2), "Grenze des Urteils")

    # 12. Absprache unter der Schwelle: Sie kennt ihre Abschnitte und raet den Rest.
    n = wk.k_note(TOL, 3, 5)
    for lauf in range(10):
        kette, K, pr, y, x = welt(rng, n=n, t=3, v=5)
        wissen = pr.wissen({1, 2})
        soll(len(wissen) <= bekannte_stellen(n, wk.f16_von(3, 5)), "die Absprache kennt mehr als gerechnet")
        yb = [wissen[i][0] if i in wissen else rng.randrange(2) for i in range(n)]
        xb = [wissen[i][1] if i in wissen else rng.randrange(2) for i in range(n)]
        vorlegen(kette, K, yb, xb, T0 + 10, an="dieb", betrag=WERT)
        soll(not kette.offenlegen(K, freigeben(kette, K, pr), T0 + 20), f"Absprache von zwei bei Schwelle drei ({lauf})")

    for f in fehler:
        print("FEHLER:", f)
    print("Selbsttest Zahlung:", "gut" if not fehler else f"{len(fehler)} Fehler")
    return not fehler


if __name__ == "__main__":
    if "--selbsttest" in sys.argv:
        sys.exit(0 if selbsttest() else 1)
    if "--tabelle" in sys.argv:
        tabelle()
    else:
        print(__doc__)
