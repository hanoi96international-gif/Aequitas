#!/usr/bin/env python3
"""Variante S, Zahlung auf der Kette (QK3): Empfaenger, Betrag, Wechselgeld.

Spezifikation zu x/humanity/keeper/quanten_s_zahlung.go und
quanten_s_zahlung_buchen.go (schlafend). Keine Abhaengigkeiten.
Einordnung und Bauschritte: UMSTELLUNG.md, Abschnitt 3.4.

WOZU
  Bisher stehen zwei Annahmestellen schon bei der Ausgabe eines Tokens fest,
  und nur eine von ihnen kann ihn einloesen, immer im Ganzen. Einen Vorrat, mit
  dem man irgendwen bezahlt, gibt es so nicht. Hier nennt erst die Zahlung den
  Empfaenger und den Betrag; der Rest geht als Wechselgeld zurueck.

ABLAUF
  1. Ausgabe: wie bisher Deckung, Wurzel ueber alle Stellen, t von v
     Validatoren, Toleranz. KEINE Annahmestellen, keine geheimen Stichproben.
     Inhaberin ist, wer ausgibt. Sie hat ihre Basen y und die Ergebnisse x.
     K ist nicht frei gewaehlt, sondern der Hash ihrer Wallet und einer
     Zufallszahl, mit einer Kennung davor (token_k).
  2. Vorlage: Sie unterschreibt K, Empfaenger, Betrag, Adresse des Wechselgelds,
     Beginn und eine Bindung: den gesalzenen Hash ueber all das und ueber y und
     x. y und x selbst bleiben bei ihr. Einreichen darf die Vorlage jeder, denn
     eine Kopie zahlt nur dasselbe an denselben Empfaenger. Je Token gibt es genau
     eine Vorlage, fuer immer.
  3. Offenlegung: Ist die Vorlage endgueltig, geben die Validatoren ihre Anteile
     heraus und die Inhaberin y, x und das Salz. Wer t Anteile hat, setzt die
     gesalzenen Werte w zusammen und reicht alles in einer Transaktion ein. Die
     Kette rechnet daraus die Bindung und die Wurzel neu. Darum braucht sie keine
     Merkle-Pfade und keine Anteile.
  4. Urteil: Gezaehlt werden alle Stellen mit u_i == y_i (Treffer) und davon die
     mit x_i != t_i (Fehler). Bestanden: Der Betrag geht an den Empfaenger, der
     Rest an die Adresse des Wechselgelds, und der Token ist weg.
  5. Bestanden, aber erst nach der Frist: Der ganze Wert geht an die Inhaberin
     zurueck. Was gilt, sagt nur die Buchung der Kette, nicht die Uhr: Wer Bloecke
     erzeugt, kann die Zeit je Block um bis zu zwei Minuten zurueckstellen.
  6. Nicht bestanden oder nie offengelegt: Es geschieht nichts. Der Token bleibt
     verbraucht liegen, und sein Wert geht am Ende der Laufzeit an die Wallet, die
     der Mensch dann hat (Ablaufen, QK2, unveraendert).

WARUM KEINE STICHPROBE
  Der Plan sah eine Stichprobe aus einem Zufall vor, der erst nach der Vorlage
  feststeht. Er schuetzt davor, dass jemand die geprueften Stellen vorher kennt.
  Werden alle Stellen geprueft, gibt es nichts vorher zu kennen. Das spart den
  Zufall, das Warten auf ihn und die Pfade.

WARUM y UND x VERDECKT BLEIBEN, BIS DIE VORLAGE ENDGUELTIG IST
  Wer y und x sieht und den Schluessel der Inhaberin hat, unterschreibt damit eine
  Vorlage an sich selbst und besteht ohne eigene Messung. Stuenden sie in der
  Vorlage, genuegte es, sie in der Schlange abzulesen und sich vorzudraengeln.

WARUM DIE BINDUNG AUCH EMPFAENGER UND BETRAG NENNT
  Sonst kopierte der Dieb sie ungelesen in eine eigene Vorlage und wartete, bis
  die Inhaberin offenlegt. So oeffnet sie zu nichts als ihrer eigenen Zahlung.

WARUM NUR EINE VORLAGE JE TOKEN
  Eine Offenlegung kann bekannt werden, ohne dass sie gebucht wird: Sie wartet
  in der Schlange, waehrend die Frist ablaeuft. Dann kennt jeder u, t, y und x.
  Jede weitere Vorlage koennte sie benutzen.

WARUM EIN FEHLSCHLAG NICHTS SOFORT ZURUECKZAHLT
  Die Rueckgabe geht in die Wallet, und die oeffnet derselbe Schluessel. Kaeme sie
  sofort, legte der Dieb lauter Nullen vor, fiele absichtlich durch und haette den
  Wert als Guthaben. So bekommt nur sofort etwas heraus, wer gemessen hat. Der
  fremde Versuch steht auf der Kette: Die Inhaberin sieht ihn, zahlt ihre uebrigen
  Token an eine neue Wallet und zieht um, ehe die Laufzeit endet.

WARUM K AUS DER WALLET KOMMT
  K steht in den Bestaetigungen der Validatoren und in der Schlange, bevor der
  Token gebucht ist. Waere es frei, koennte ein anderer unter demselben K selbst
  etwas ausgeben oder bestellen, und die Inhaberin haette umsonst gemessen. Die
  Kennung haelt andere Arten fern und sagt der Kette, dass sie dieses K frueher
  vergessen darf.

WARUM DIE KETTE EIN BEENDETES K NACH GUT ZWEI STUNDEN VERGISST
  Je Mensch sind 32 Eintraege frei, und beendete zaehlen mit, solange die Kette
  sie sich merkt. Merken muss sie sich ein K, solange dieselbe Ausgabe noch
  gelten koennte. Bei bisherigen Token sind das gut acht Tage. Hier gilt eine
  Ausgabe nur eine Stunde (AUSGABE_GILT); darum genuegt BEHALTEN. Aus im Schnitt
  vier Zahlungen am Tag werden so 32 in gut zwei Stunden.
  Die Blockzeit misst das nicht sicher: Wer viele Bloecke hintereinander erzeugt,
  stellt sie zurueck. Darum merkt sich die Kette zusaetzlich die juengste
  Ausgabezeit, die sie vergessen hat; was nicht juenger ist, wird abgewiesen.

WARUM INHABERIN IST, WER AUSGIBT
  Der Wert geht nach einem Fehlschlag an den Menschen zurueck, der ausgegeben hat.
  Gehoerte der Token jemand anderem, genuegte ein einziger Validator, der falsche
  Ergebnisse liefert: Die Zahlung fiele durch, und das Geld waere beim Ausgeber.

WARUM KEIN PFAND DER INHABERIN
  Das Pfand (Deckung + 10 %) ersetzt der zweiten Annahmestelle den Schaden, wenn
  sie in gutem Glauben angenommen hat, bevor die Kette gebucht hat. Hier gibt es
  keine zweite Stelle, und bezahlt ist erst, wer die Buchung endgueltig auf der
  Kette sieht. Es gibt keinen Schaden, den ein Pfand ersetzen koennte.

WAS DIE PRUEFUNG LEISTET, UND WAS NICHT (ehrlich)
  - Sie belegt: Wer vorlegt, hat diesen Token gemessen oder y und x von der
    Inhaberin bekommen. Der Schluessel allein oeffnet keinen Token, auch nicht, wenn
    ein Quantenrechner ihre Unterschrift faelscht. Ohne Messung ist jede Stelle mit
    passender Basis geraten.
  - Sie schuetzt den Token, nicht die Wallet. Wer den Schluessel hat, hat auch, was
    in der Wallet liegt oder dort ankommt: Guthaben, Wechselgeld, eine verspaetete
    Rueckgabe und am Ende der Laufzeit den Wert, wenn die Inhaberin bis dahin nicht
    umgezogen ist. Der Umzug dauert mit Wiederherstellungscode einen Augenblick, ohne
    ihn 14 Tage, nach einem Widerruf 30 (umzug.go).
  - Wer den Schluessel hat, kann einen Token verbrauchen, ehe die Inhaberin ihn
    benutzt. Dann liegt der Wert bis zum Ende der Laufzeit fest, und der Token belegt
    einen Eintrag des Menschen. Dasselbe geschieht, wenn ein Validator falsche
    Ergebnisse liefert oder zu viele schweigen.
  - Wer den Schluessel hat und nur abwartet, faellt nicht auf. Darum soll am Ende
    der Laufzeit kein Token mehr liegen (UMSTELLUNG.md, 3.4).
  - Vor doppeltem Ausgeben schuetzt die KETTE (K genau einmal), nicht die Physik.
    Das ist bei jedem Token so, den die Kette bucht.
  - Die Pruefgroessen sind fuer den Kloner gerechnet, der zwei Stellen beliefert
    (K_TABELLE, 2^-40). Eine Kopie bringt hier nichts, weil K nur einmal gebucht
    wird. Uebrig bleibt, wer nicht gemessen hat: hoechstens 2^-206 (--tabelle).
  - Wer t oder mehr Validatoren hat, kennt u und t und braucht keine Messung.
  - Jeder Token hat nur einen Versuch. Wie oft eine ehrliche Zahlung durchfaellt,
    haengt am Fehler der Messung (--tabelle).
  - Nur mit Netz: Annehmen ohne Netz geht hiermit nicht; dafuer bleibt der
    bisherige Weg (s_kette.py).

Aufruf:  python3 -I s_zahlung.py [--selbsttest | --tabelle | --vektor]
"""
from __future__ import annotations

import copy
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
JE_STELLE = 32 + 2              # Zeichen: der Wert w (16 Byte hex) und je ein Bit y und x
RUMPF_MAX = 64 * 1024           # so viel nimmt die Weiterleitung an den Leiter
RUMPF_SONST = 1024              # Platz fuer alles andere

VORAUS = 300                    # so weit darf der Beginn in der Zukunft liegen (quantenWVoraus)
VORLAGE_GILT = 3600             # Sekunden ab dem Beginn, in denen die Kette die Vorlage annimmt
FRIST_OFFEN = 1800              # Sekunden von der Vorlage bis zur Offenlegung
LAUFZEIT = 90 * 86400           # quantenWLaufzeit
AUSGABE_GILT = 3600             # so alt darf die unterschriebene Zeit der Ausgabe sein (quantenSZahlungAlt)
BUCHSPIEL = 120                 # so weit darf eine Buchzeit vor dem Block liegen (quantenSBestellBuchSpiel)
BEHALTEN = AUSGABE_GILT + VORAUS + BUCHSPIEL + 3600  # so lange bleibt ein beendetes K gemerkt (quantenSZahlungBehalten)
K_VORN = "7a61686c"             # Kennung in K ("zahl")

ZIEL = 2.0 ** -40               # hoechstens so oft besteht, wer nicht gemessen hat
GRUNDEINKOMMEN = "grundeinkommen"
SYSTEM = frozenset({GRUNDEINKOMMEN, "topf"})


def token_k(wallet: str, zufall: str) -> str:
    """K eines Tokens fuer Zahlungen: Kennung und 28 Bytes des Hashs."""
    return K_VORN + wk.h(f"aequitas-quanten-s-zahlung-k-v1|{wallet}|{zufall}".encode()).hex()[:56]


def bindung(K: str, an: str, betrag: int, wechsel: str, beginn: int, y: list[int], x: list[int], salz: str) -> str:
    """Legt y und x fest, ohne sie zu nennen, und nur fuer genau diese Zahlung."""
    felder = f"{DOM}-bindung|chain:{CHAIN_ID}|{K}|{an}|{betrag}|{wechsel}|{beginn}|{salz}"
    return wk.h(f"{felder}|{''.join(map(str, y))}|{''.join(map(str, x))}".encode()).hex()


def vorlage_text(K: str, an: str, betrag: int, wechsel: str, beginn: int, bind: str) -> str:
    """Was die Inhaberin unterschreibt. Der Beginn begrenzt, wie lange eine nie
    eingereichte Vorlage spaeter noch zahlt."""
    return f"{DOM}|chain:{CHAIN_ID}|{K}|{an}|{betrag}|{wechsel}|{beginn}|{bind}"


def ist_hex32(s) -> bool:
    return isinstance(s, str) and len(s) == 64 and all(c in "0123456789abcdef" for c in s)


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
    Umlaufabgabe (umlaufabgabe()). Eine abgewiesene Transaktion aendert nichts."""

    def __init__(self):
        self.token: dict[str, dict] = {}
        self.tote: dict[str, str] = {}
        self.tote_zeit: dict[str, tuple[int, int]] = {}     # Ausgabe, Ende
        self.vergessen = 0                                  # juengste Ausgabezeit, die vergessen ist
        self.konto: dict[str, int] = {GRUNDEINKOMMEN: 0}
        self.schluessel: dict[str, bytes] = {}
        self.wallet: dict[str, str | None] = {} # wer umgezogen ist: die neue Wallet; None = gerade keine

    def summe(self) -> int:
        return sum(self.konto.values()) + sum(e["wert"] for e in self.token.values())

    def aufraeumen(self, zeit: int):
        """Vor jeder Ausgabe: Beendete vergessen, die lange genug her sind."""
        for K, (ausgabe, ende) in list(self.tote_zeit.items()):
            if max(ausgabe, ende) < zeit - BEHALTEN:
                del self.tote[K], self.tote_zeit[K]
                self.vergessen = max(self.vergessen, ausgabe)

    def ausgeben(self, zufall: str, n: int, wurzel: bytes, deckung: int, von: str, zeit: int, t: int = 1, v: int = 1, tol: int = TOL,
                 K: str | None = None, jetzt: int | None = None):
        """von: die Wallet, die ausgibt, die Deckung zahlt und die Vorlage
        unterschreibt. Wird nichts daraus, geht der Wert an ihren Menschen zurueck.
        zeit: von ihr unterschrieben. jetzt: die Buchzeit im Block."""
        jetzt = zeit if jetzt is None else jetzt
        if not ist_hex32(zufall) or K not in (None, token_k(von, zufall)):
            raise Abgewiesen("Ausgabe: K kommt nicht aus dieser Wallet")
        K = token_k(von, zufall)
        if zeit <= self.vergessen:
            raise Abgewiesen("Ausgabe: Zeit ist schon vergessen")
        if zeit > jetzt + VORAUS or jetzt > zeit + AUSGABE_GILT:
            raise Abgewiesen("Ausgabe: Zeit")
        self.aufraeumen(jetzt)
        if K in self.token or K in self.tote:
            raise Abgewiesen("K schon da")
        if not 1 <= t <= v:
            raise Abgewiesen("Ausgabe: Schwelle")
        k = wk.k_note(tol, t, v)
        if k == 0 or not k <= n <= N_MAX:
            raise Abgewiesen("Ausgabe: Zahl der Stellen oder Toleranz")
        if deckung <= 0 or self.konto.get(von, 0) < deckung or von not in self.schluessel:
            raise Abgewiesen("Ausgabe: Deckung oder Mensch")
        self.konto[von] -= deckung
        self.token[K] = {"n": n, "wurzel": wurzel, "wert": deckung, "von": von, "zeit": zeit, "tol": tol, "vorlage": None}

    def _hole(self, K: str) -> dict:
        if K not in self.token:
            raise Abgewiesen("Token ist nicht (mehr) da")
        return self.token[K]

    def vorlegen(self, K: str, an: str, betrag: int, wechsel: str, beginn: int, bind: str, unterschrift: str, zeit: int):
        """Einreichen darf jeder; es zaehlt nur die Unterschrift der Inhaberin."""
        e = self._hole(K)
        if e["vorlage"] is not None:
            raise Abgewiesen("Vorlage: der Token hat schon eine")
        if zeit > e["zeit"] + LAUFZEIT:
            raise Abgewiesen("Vorlage: Laufzeit vorbei")
        if beginn > zeit + VORAUS or zeit > beginn + VORLAGE_GILT:
            raise Abgewiesen("Vorlage: Beginn")
        if not ist_hex32(bind):
            raise Abgewiesen("Vorlage: Form der Bindung")
        if any(not a or a in SYSTEM or a not in self.konto for a in (an, wechsel)):
            raise Abgewiesen("Vorlage: Empfaenger oder Adresse des Wechselgelds")
        if not 1 <= betrag <= e["wert"]:
            raise Abgewiesen("Vorlage: Betrag")
        text = vorlage_text(K, an, betrag, wechsel, beginn, bind)
        if not hmac.compare_digest(sk.sig(self.schluessel[e["von"]], text), unterschrift):
            raise Abgewiesen("Vorlage: nicht von der Inhaberin unterschrieben")
        e["vorlage"] = {"an": an, "betrag": betrag, "wechsel": wechsel, "beginn": beginn, "bind": bind, "zeit": zeit, "endgueltig": False}

    def offenlegen(self, K: str, werte: list[int], y: list[int], x: list[int], salz: str, zeit: int) -> bool:
        """Alles in einer Transaktion; einreichen darf sie jeder. True: bezahlt.
        False: zu spaet, der ganze Wert ging zurueck. Passt etwas nicht oder besteht
        die Messung nicht, ist nichts geschehen."""
        e = self._hole(K)
        vo = e["vorlage"]
        if vo is None:
            raise Abgewiesen("Offenlegung: keine Vorlage")
        if any(len(liste) != e["n"] or any(b not in (0, 1) for b in liste) for liste in (y, x)) or not ist_hex32(salz):
            raise Abgewiesen("Offenlegung: Form von y, x oder Salz")
        if bindung(K, vo["an"], vo["betrag"], vo["wechsel"], vo["beginn"], y, x, salz) != vo["bind"]:
            raise Abgewiesen("Offenlegung: Bindung passt nicht")
        # Beides begrenzt nur die Arbeit; binden tut die Wurzel (jedes Blatt nennt
        # seine Stelle und den ganzen Wert).
        if len(werte) != e["n"] or any(not 0 <= w < 1 << (wk.SALZ_BITS + 2) for w in werte):
            raise Abgewiesen("Offenlegung: Zahl oder Groesse der Werte")
        if wk.merkle_wurzel([wk.pruefsumme(K, i, w) for i, w in enumerate(werte)]) != e["wurzel"]:
            raise Abgewiesen("Offenlegung: Wurzel passt nicht")
        u, t = zip(*(wk.zerlegen(w) for w in werte))
        if not besteht(*zaehlen(y, x, list(u), list(t)), e["tol"]):
            raise Abgewiesen("Offenlegung: nicht bestanden")
        if zeit > vo["zeit"] + FRIST_OFFEN:
            self._zurueck(K, "zurueck", zeit)
            return False
        # Die Umlaufabgabe kann den Wert seit der Vorlage gesenkt haben: Dann
        # bekommt der Empfaenger alles, was noch da ist.
        an_empfaenger = min(vo["betrag"], e["wert"])
        self.konto[vo["an"]] += an_empfaenger
        self.konto[vo["wechsel"]] += e["wert"] - an_empfaenger
        self._ende(K, "eingeloest", zeit)
        return True

    def ablaufen(self, K: str, zeit: int):
        """Nach dem Ende der Laufzeit, von jedem auszuloesen (QK2). Eine Zahlung,
        die vorher begonnen hat, behaelt ihre Frist."""
        e = self._hole(K)
        if zeit <= e["zeit"] + LAUFZEIT or (e["vorlage"] is not None and zeit <= e["vorlage"]["zeit"] + FRIST_OFFEN):
            raise Abgewiesen("Ablaufen: zu frueh")
        self._zurueck(K, "abgelaufen", zeit)

    def _zurueck(self, K: str, urteil: str, zeit: int):
        """An die Wallet, die der Mensch jetzt hat. Hat er gerade keine, wartet der
        Token auf ihn (wie QK2)."""
        e = self.token[K]
        an = self.wallet.get(e["von"], e["von"])
        if an is None:
            raise Abgewiesen("Rueckgabe: der Mensch hat gerade keine Wallet")
        self.konto[an] += e["wert"]
        self._ende(K, urteil, zeit)

    def _ende(self, K: str, urteil: str, zeit: int):
        self.tote_zeit[K] = (self.token.pop(K)["zeit"], zeit)
        self.tote[K] = urteil

    def umlaufabgabe(self, promille: int):
        for e in self.token.values():
            ab = e["wert"] * promille // 1000
            e["wert"] -= ab
            self.konto[GRUNDEINKOMMEN] += ab


def freigeben(kette: KetteZ, K: str, praegung) -> list[int]:
    """Der Dienst der Validatoren: Anteile gibt er nur zu einer Vorlage heraus,
    die endgueltig auf der Kette steht. Erst dann gibt auch die Inhaberin y und x
    heraus. Fiele die Vorlage danach wieder heraus, waere eine zweite moeglich."""
    e = kette.token.get(K)
    if e is None or e["vorlage"] is None or not e["vorlage"]["endgueltig"]:
        raise Abgewiesen("Freigabe: keine endgueltige Vorlage")
    return werte_aus(praegung)


def werte_aus(praegung) -> list[int]:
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


def ehrlich_faellt_durch(n: int, e: float, tol: int) -> float:
    """Wie oft faellt eine ehrliche Zahlung durch, wenn je Stelle mit passender
    Basis das Ergebnis mit Wahrscheinlichkeit e falsch gemessen ist?"""
    def binom(m: int, k: int, p: float) -> float:
        return math.exp(math.lgamma(m + 1) - math.lgamma(k + 1) - math.lgamma(m - k + 1) + k * math.log(p) + (m - k) * math.log(1 - p))
    gut = 0.0
    for h in range(wk.MIN_TREFFER, n + 1):
        ph = binom(n, h, 0.5)
        if ph > 1e-18:
            gut += ph * math.fsum(binom(h, f, e) for f in range(tol * h // 100 + 1))
    return max(0.0, 1 - gut)


def rumpf(n: int) -> int:
    return n * JE_STELLE + RUMPF_SONST


def tabelle():
    print("Toleranz 2 %; f = Anteil der Stellen, den eine Absprache unter der Schwelle kennt")
    print("  f     n   ohne Messung   Rumpf   bisher: Stellen, Teile   (kleinstes n)   ehrlich durchgefallen bei 0,18 / 1,2 / 1,8 % Fehler")
    for f16, n in enumerate(wk.K_TABELLE[TOL]):
        p = ohne_messung(n, bekannte_stellen(n, f16), TOL)
        durch = " / ".join(f"{ehrlich_faellt_durch(n, e, TOL):.1e}" for e in (0.0018, 0.012, 0.018))
        print(f"{f16:2d}/16 {n:5d}   2^{math.log2(p):7.1f}   {rumpf(n) / 1024:4.1f} KiB   {2 * n:5d}, {-(-n // wk.OFFEN_TEIL):3d}"
              f"               {kleinstes_n(f16, TOL):4d}            {durch}")


# ------------------------------------------------------------ Selbsttest

T0, WERT = 1_800_000_000, 100_000_000
ANNA, SALZ = b"schluessel von anna", "5a" * 32


def welt(rng: random.Random, n: int = 552, t: int = 1, v: int = 1, e: float = 0.002, tol: int = TOL):
    """Kette mit einem Token: anna gibt aus und haelt, laden und kiosk empfangen."""
    kette = KetteZ()
    for name, geld in (("anna", 2 * WERT), ("anna-neu", 0), ("anna-konto", 0), ("laden", 0), ("kiosk", 0), ("dieb", 0)):
        kette.konto[name] = geld
    kette.schluessel["anna"] = ANNA
    zufall = rng.randbytes(32).hex()
    K = token_k("anna", zufall)
    praegung = sk.AusgabeAbschnitte(K, n, t, v, [random.Random(rng.random()) for _ in range(v)])
    y = [rng.randrange(2) for _ in range(n)]
    x = praegung.messen(y, e, rng)
    kette.ausgeben(zufall, n, praegung.wurzel, WERT, "anna", T0, t, v, tol, K)
    kette.zufall = zufall               # nur fuer den Selbsttest
    return kette, K, praegung, y, x


def vorlegen(kette, K, y, x, zeit, an="laden", betrag=WERT // 4, wechsel="anna-konto", beginn=None, schluessel=ANNA, bind=None, endgueltig=True):
    beginn = zeit if beginn is None else beginn
    bind = bindung(K, an, betrag, wechsel, beginn, y, x, SALZ) if bind is None else bind
    kette.vorlegen(K, an, betrag, wechsel, beginn, bind, sk.sig(schluessel, vorlage_text(K, an, betrag, wechsel, beginn, bind)), zeit)
    if endgueltig:
        kette.token[K]["vorlage"]["endgueltig"] = True


def selbsttest() -> bool:
    fehler: list[str] = []

    def soll(bed, text):
        if not bed:
            fehler.append(text)

    def abgewiesen(f, text, grund=""):
        try:
            f()
            fehler.append(f"nicht abgewiesen: {text}")
        except Abgewiesen as g:
            if grund not in str(g):
                fehler.append(f"{text}: abgewiesen wegen {g}")

    def nichts_verloren(kette, text, wo="anna-neu", urteil="abgelaufen"):
        """Der ganze Wert liegt bei anna, und unter dem alten Schluessel nur, was
        schon vorher in der Wallet lag."""
        soll(kette.konto["dieb"] == 0 and kette.konto[wo] - (WERT if wo == "anna" else 0) == WERT and kette.konto["anna"] >= WERT
             and K not in kette.token and kette.tote[K] == urteil, f"{text}: {kette.konto}, {kette.tote}")

    def umziehen_und_warten(kette, text):
        """anna bemerkt die fremde Vorlage, zieht um und wartet auf das Ende."""
        soll(kette.konto["anna"] == WERT, f"{text}: der alte Schluessel hat schon vor dem Ende etwas bekommen: {kette.konto}")
        kette.wallet["anna"] = "anna-neu"
        abgewiesen(lambda: kette.ablaufen(K, T0 + LAUFZEIT), f"{text}: Ablaufen vor dem Ende", "zu frueh")
        kette.ablaufen(K, T0 + LAUFZEIT + 1)
        nichts_verloren(kette, text)

    rng = random.Random(311226)

    # 1. Gutfall: Betrag und Wechselgeld, Geld erhalten, K danach verbraucht.
    kette, K, pr, y, x = welt(rng)
    s0 = kette.summe()
    vorlegen(kette, K, y, x, T0 + 10)
    w = freigeben(kette, K, pr)
    soll(kette.offenlegen(K, w, y, x, SALZ, T0 + 20), "ehrliche Zahlung besteht nicht")
    soll((kette.konto["laden"], kette.konto["anna-konto"], kette.konto["anna"]) == (WERT // 4, WERT - WERT // 4, WERT),
         f"Betrag oder Wechselgeld: {kette.konto}")
    soll(kette.summe() == s0 and kette.tote[K] == "eingeloest", "Geld nicht erhalten oder Urteil")
    abgewiesen(lambda: kette.offenlegen(K, w, y, x, SALZ, T0 + 21), "zweite Offenlegung", "nicht (mehr) da")
    abgewiesen(lambda: vorlegen(kette, K, y, x, T0 + 22, an="kiosk"), "Vorlage zu einem verbrauchten Token", "nicht (mehr) da")
    abgewiesen(lambda: kette.ablaufen(K, T0 + 2 * LAUFZEIT), "Ablaufen eines verbrauchten Tokens", "nicht (mehr) da")
    abgewiesen(lambda: kette.ausgeben(kette.zufall, 552, pr.wurzel, WERT, "anna", T0 + 30), "K zweimal ausgegeben", "K schon da")
    # Der ganze Wert, und drei von fuenf Validatoren.
    kette, K, pr, y, x = welt(rng, n=wk.k_note(TOL, 3, 5), t=3, v=5)
    vorlegen(kette, K, y, x, T0 + 10, betrag=WERT)
    soll(kette.offenlegen(K, freigeben(kette, K, pr), y, x, SALZ, T0 + 20) and kette.konto["laden"] == WERT and kette.konto["anna-konto"] == 0,
         "ganzer Wert mit drei von fuenf")

    # 2. Kopie: Wer die Vorlage sieht, kann nichts an ihr aendern.
    kette, K, pr, y, x = welt(rng)
    gut = ("laden", WERT // 4, "anna-konto", T0 + 5, bindung(K, "laden", WERT // 4, "anna-konto", T0 + 5, y, x, SALZ))
    unterschrift = sk.sig(ANNA, vorlage_text(K, *gut))
    for was, wert in enumerate(("dieb", WERT // 4 + 1, "dieb", T0 + 6, "ab" * 32)):
        falsch = list(gut)
        falsch[was] = wert
        abgewiesen(lambda: kette.vorlegen(K, *falsch, unterschrift, T0 + 10), f"Kopie mit anderem Feld {was}", "nicht von der Inhaberin")
    soll(kette.token[K]["vorlage"] is None, "abgewiesene Kopie hat etwas veraendert")
    abgewiesen(lambda: vorlegen(kette, K, y, x, T0 + 10, schluessel=b"dieb"), "fremder Schluessel", "nicht von der Inhaberin")
    # Die Unterschrift gilt fuer keinen anderen Token derselben Inhaberin und auf keiner anderen Kette.
    kette.ausgeben("ab" * 32, 552, pr.wurzel, WERT, "anna", T0)
    abgewiesen(lambda: kette.vorlegen(token_k("anna", "ab" * 32), *gut, unterschrift, T0 + 12), "Unterschrift eines anderen Tokens", "nicht von der Inhaberin")
    abgewiesen(lambda: kette.vorlegen(K, *gut, sk.sig(ANNA, vorlage_text(K, *gut).replace("chain:1926", "chain:1")), T0 + 12), "andere Kette", "nicht von der Inhaberin")
    kette.vorlegen(K, *gut, unterschrift, T0 + 10)      # unveraendert darf sie jeder einreichen
    # Zwei Zahlungen aus einem Token: Nur die erste gilt, auch nach der Frist.
    for zeit in (T0 + 11, T0 + 11 + FRIST_OFFEN):
        abgewiesen(lambda: vorlegen(kette, K, y, x, zeit, an="kiosk"), "zweite Vorlage", "schon eine")

    # 3. Der Schluessel allein reicht nicht, auch wenn die Inhaberin gerade zahlt.
    # a) Vordraengeln mit ihrer Bindung: Sie oeffnet nur ihre eigene Zahlung. Jedes
    # Feld einzeln: Schon eins, das die Bindung nicht nennt, genuegte dem Dieb.
    ihre = {"an": "laden", "betrag": WERT // 4, "wechsel": "anna-konto", "beginn": T0 + 10}
    for feld, wert in (("an", "dieb"), ("betrag", WERT), ("wechsel", "dieb"), ("beginn", T0 + 9)):
        kette, K, pr, y, x = welt(rng)
        bind = bindung(K, *ihre.values(), y, x, SALZ)
        soll("".join(map(str, y)) not in vorlage_text(K, *ihre.values(), bind), "die Vorlage nennt y")
        vorlegen(kette, K, y, x, T0 + 10, bind=bind, **(ihre | {feld: wert}))
        abgewiesen(lambda: vorlegen(kette, K, y, x, T0 + 11), "die Vorlage der Inhaberin nach der des Diebs", "schon eine")
        w = freigeben(kette, K, pr)
        abgewiesen(lambda: kette.offenlegen(K, w, y, x, SALZ, T0 + 20), f"kopierte Bindung, anderes Feld {feld}", "Bindung passt nicht")
        umziehen_und_warten(kette, f"Vordraengeln ({feld})")
    offen = globals()["bindung"]    # Gegenprobe: eine Bindung nur ueber y und x
    globals()["bindung"] = lambda K, an, betrag, wechsel, beginn, y, x, salz: offen(K, "", 0, "", 0, y, x, salz)
    kette, K, pr, y, x = welt(rng)
    vorlegen(kette, K, y, x, T0 + 10, an="dieb", betrag=WERT, wechsel="dieb", bind=bindung(K, *ihre.values(), y, x, SALZ))
    soll(kette.offenlegen(K, freigeben(kette, K, pr), y, x, SALZ, T0 + 20) and kette.konto["dieb"] == WERT,
         "Gegenprobe: ohne die Felder muesste das Vordraengeln gelingen")
    globals()["bindung"] = offen
    # b) Die Offenlegung ist bekannt, aber nicht gebucht, und die Frist ist vorbei:
    # Sie zahlt nur noch an anna, und mit den abgelesenen Werten beginnt nichts Neues.
    for regel in (True, False):
        kette, K, pr, y, x = welt(rng)
        s0 = kette.summe()
        vorlegen(kette, K, y, x, T0 + 10)
        w = freigeben(kette, K, pr)
        spaet = T0 + 11 + FRIST_OFFEN
        if regel:
            abgewiesen(lambda: vorlegen(kette, K, y, x, spaet, an="dieb", betrag=WERT), "abgelesene Werte nach der Frist", "schon eine")
            soll(not kette.offenlegen(K, w, y, x, SALZ, spaet) and kette.konto["laden"] == 0 and kette.konto["anna-konto"] == 0 and kette.summe() == s0,
                 f"verspaetete Offenlegung: {kette.konto}")
            nichts_verloren(kette, "verspaetet", "anna", "zurueck")
        else:
            kette.token[K]["vorlage"] = None
            vorlegen(kette, K, y, x, spaet, an="dieb", betrag=WERT)
            soll(kette.offenlegen(K, freigeben(kette, K, pr), y, x, SALZ, spaet + 1), "Gegenprobe: mit einer zweiten Vorlage muesste der Angriff gelingen")
    # c) Die Vorlage faellt wieder heraus. Vor der Endgueltigkeit gibt niemand etwas frei.
    kette, K, pr, y, x = welt(rng)
    abgewiesen(lambda: freigeben(kette, K, pr), "Anteile vor der Vorlage", "keine endgueltige")
    vorher = copy.deepcopy(kette)
    vorlegen(kette, K, [0] * 552, [0] * 552, T0 + 10, an="dieb", betrag=WERT, endgueltig=False)
    abgewiesen(lambda: freigeben(kette, K, pr), "Anteile vor der Endgueltigkeit", "keine endgueltige")
    u, t = zip(*(wk.zerlegen(v) for v in werte_aus(pr)))    # Gegenprobe: jemand gab sie doch heraus
    vorlegen(vorher, K, list(u), list(t), T0 + 12, an="dieb", betrag=WERT)
    soll(vorher.offenlegen(K, freigeben(vorher, K, pr), list(u), list(t), SALZ, T0 + 13), "Gegenprobe: zu frueh freigegeben muesste der Angriff gelingen")

    # 4. Ohne Messung, nur mit dem Schluessel: Der Dieb bekommt nichts, auch nicht
    # auf dem Weg ueber einen absichtlichen Fehlschlag und annas Wallet.
    for lauf in range(40):
        kette, K, pr, y, x = welt(rng)
        s0 = kette.summe()
        yb, xb = ([0] * 552, [0] * 552) if lauf == 0 else ([rng.randrange(2) for _ in y], [rng.randrange(2) for _ in x])
        vorlegen(kette, K, yb, xb, T0 + 10, an="dieb", betrag=WERT, wechsel="dieb")
        w = freigeben(kette, K, pr)
        # Was die Offenlegung zeigt, passt nicht mehr zur Bindung.
        u, t = (list(s) for s in zip(*(wk.zerlegen(v) for v in w)))
        for y2, x2, salz in ((u, t, SALZ), (u, xb, SALZ), (yb, t, SALZ), (yb, xb, "5b" * 32)):
            abgewiesen(lambda: kette.offenlegen(K, w, y2, x2, salz, T0 + 20), "andere Werte als in der Bindung", "Bindung passt nicht")
        for zeit in (T0 + 20, T0 + 11 + FRIST_OFFEN):
            abgewiesen(lambda: kette.offenlegen(K, w, yb, xb, SALZ, zeit), f"geraten ({lauf})", "nicht bestanden")
        umziehen_und_warten(kette, "geraten")
        soll(kette.summe() == s0, "Fehlschlag: Geld nicht erhalten")
    # Gegenprobe: Zahlte der Fehlschlag sofort zurueck, laege der Wert unter dem
    # gestohlenen Schluessel.
    kette, K, pr, y, x = welt(rng)
    vorlegen(kette, K, [0] * 552, [0] * 552, T0 + 10, an="dieb")
    kette._zurueck(K, "nicht bestanden", T0 + 20)
    soll(kette.konto["anna"] == 2 * WERT, "Gegenprobe: eine sofortige Rueckgabe muesste in die Wallet des Diebs gehen")

    # 5. Falsche Offenlegung: nichts geschieht, die Vorlage bleibt offen.
    kette, K, pr, y, x = welt(rng)
    abgewiesen(lambda: kette.offenlegen(K, [0] * 552, y, x, SALZ, T0 + 5), "Offenlegung ohne Vorlage", "keine Vorlage")
    vorlegen(kette, K, y, x, T0 + 10)
    w = freigeben(kette, K, pr)
    for was, falsch, grund in (("ein Bit gedreht", [w[0] ^ 2] + w[1:], "Wurzel"), ("vertauscht", [w[1], w[0]] + w[2:], "Wurzel"),
                               ("zu wenige", w[:-1], "Zahl"), ("zu viele", w + [w[-1]], "Zahl"), ("negativ", [-1] + w[1:], "Zahl"),
                               ("zu gross", [w[0] + (1 << 126)] + w[1:], "Zahl"), ("viel zu gross", [1 << 130] + w[1:], "Zahl")):
        abgewiesen(lambda: kette.offenlegen(K, falsch, y, x, SALZ, T0 + 20), f"Offenlegung {was}", grund)
    for was, y2, x2, salz in (("y zu kurz", y[:-1], x, SALZ), ("x kein Bit", y, x[:-1] + [2], SALZ), ("Salz zu kurz", y, x, SALZ[2:]),
                              ("Salz gross geschrieben", y, x, SALZ.upper()), ("ein Bit von y nach x", y + [x[0]], x[1:], SALZ)):
        abgewiesen(lambda: kette.offenlegen(K, w, y2, x2, salz, T0 + 20), f"Offenlegung: {was}", "Form")
    soll(kette.token[K]["vorlage"] is not None and kette.offenlegen(K, w, y, x, SALZ, T0 + 10 + FRIST_OFFEN), "richtige Offenlegung nach falschen")

    # 6. Form der Vorlage.
    kette, K, pr, y, x = welt(rng)
    for was, kw, grund in (("Betrag 0", {"betrag": 0}, "Betrag"), ("Betrag negativ", {"betrag": -1}, "Betrag"), ("Betrag ueber dem Wert", {"betrag": WERT + 1}, "Betrag"),
                           ("Empfaenger Grundeinkommen", {"an": GRUNDEINKOMMEN}, "Empfaenger"), ("Empfaenger leer", {"an": ""}, "Empfaenger"),
                           ("Empfaenger unbekannt", {"an": "niemand"}, "Empfaenger"), ("Wechselgeld unbekannt", {"wechsel": "niemand"}, "Empfaenger"),
                           ("Wechselgeld an den Topf", {"wechsel": "topf"}, "Empfaenger"), ("Wechselgeld ohne Adresse", {"wechsel": ""}, "Empfaenger"),
                           ("Beginn zu weit voraus", {"beginn": T0 + 10 + VORAUS + 1}, "Beginn"), ("zu alt", {"beginn": T0 + 9 - VORLAGE_GILT}, "Beginn"),
                           ("Bindung zu kurz", {"bind": "ab"}, "Form"), ("Bindung kein Hex", {"bind": "zz" * 32}, "Form")):
        abgewiesen(lambda: vorlegen(kette, K, y, x, T0 + 10, **kw), was, grund)
    for beginn in (T0 + 10 + VORAUS, T0 + 10 - VORLAGE_GILT):
        kette, K, pr, y, x = welt(rng)
        vorlegen(kette, K, y, x, T0 + 10, beginn=beginn)
        soll(kette.offenlegen(K, freigeben(kette, K, pr), y, x, SALZ, T0 + 20), f"Beginn an der Grenze ({beginn - T0})")

    # 7. Es gilt die Toleranz des Tokens, nicht eine feste.
    for tol, e, besteht_ in ((4, 0.03, True), (2, 0.03, False)):
        n = max(wk.k_note(4, 1, 1), wk.k_note(2, 1, 1))
        kette, K, pr, y, x = welt(rng, n=n, tol=tol, e=0.0)
        u, t = zip(*(wk.zerlegen(v) for v in werte_aus(pr)))
        treffer = [i for i in range(n) if u[i] == y[i]]
        for i in treffer[:round(e * len(treffer))]:
            x[i] ^= 1
        vorlegen(kette, K, y, x, T0 + 10)
        w = freigeben(kette, K, pr)
        if besteht_:
            soll(kette.offenlegen(K, w, y, x, SALZ, T0 + 20), f"3 % Fehler bei Toleranz {tol} % bestehen nicht")
        else:
            abgewiesen(lambda: kette.offenlegen(K, w, y, x, SALZ, T0 + 20), f"3 % Fehler bei Toleranz {tol} %", "nicht bestanden")

    # 8. Umlaufabgabe zwischen Vorlage und Buchung: nie mehr, als da ist.
    kette, K, pr, y, x = welt(rng)
    s0 = kette.summe()
    vorlegen(kette, K, y, x, T0 + 10, betrag=WERT)
    kette.umlaufabgabe(1)
    soll(kette.offenlegen(K, freigeben(kette, K, pr), y, x, SALZ, T0 + 20) and kette.konto["laden"] == WERT - WERT // 1000
         and kette.konto["anna-konto"] == 0 and kette.summe() == s0, "Umlaufabgabe waehrend der Zahlung")

    # 9. Laufzeit: Danach beginnt nichts Neues; was begonnen hat, laeuft zu Ende.
    ende = T0 + LAUFZEIT
    for fall in ("bezahlt", "verspaetet", "nicht offengelegt", "nie vorgelegt", "gerade ohne Wallet"):
        kette, K, pr, y, x = welt(rng)
        s0 = kette.summe()
        abgewiesen(lambda: kette.ablaufen(K, ende), "Ablaufen zu frueh", "zu frueh")
        if fall == "nie vorgelegt":
            abgewiesen(lambda: vorlegen(kette, K, y, x, ende + 1), "Vorlage nach der Laufzeit", "Laufzeit vorbei")
            kette.ablaufen(K, ende + 1)
        else:
            vorlegen(kette, K, y, x, ende)
            abgewiesen(lambda: kette.ablaufen(K, ende + FRIST_OFFEN), "Ablaufen in der Frist", "zu frueh")
            if fall == "bezahlt":
                soll(kette.offenlegen(K, freigeben(kette, K, pr), y, x, SALZ, ende + FRIST_OFFEN) and kette.konto["laden"] == WERT // 4, "begonnene Zahlung am Ende")
            elif fall == "verspaetet":
                soll(not kette.offenlegen(K, freigeben(kette, K, pr), y, x, SALZ, ende + 1 + FRIST_OFFEN), "verspaetet am Ende")
            else:
                if fall == "gerade ohne Wallet":
                    kette.wallet["anna"] = None
                    w = freigeben(kette, K, pr)
                    abgewiesen(lambda: kette.ablaufen(K, ende + 1 + FRIST_OFFEN), "Ablaufen ohne Wallet", "keine Wallet")
                    abgewiesen(lambda: kette.offenlegen(K, w, y, x, SALZ, ende + 1 + FRIST_OFFEN), "verspaetet ohne Wallet", "keine Wallet")
                    soll(K in kette.token, "Token weg, obwohl niemand den Wert bekam")
                    kette.wallet["anna"] = "anna-neu"
                kette.ablaufen(K, ende + 1 + FRIST_OFFEN)
        if fall != "bezahlt":
            nichts_verloren(kette, fall, "anna-neu" if fall == "gerade ohne Wallet" else "anna", "zurueck" if fall == "verspaetet" else "abgelaufen")
        soll(kette.summe() == s0, f"Geld nicht erhalten ({fall})")

    # 10. Ausgabe: Zahl der Stellen, Schwelle, Deckung.
    kette, K, pr, y, x = welt(rng)
    for was, kw in (("zu wenige Stellen", {"n": 551}), ("zu viele", {"n": N_MAX + 1}), ("zu wenige fuer 3 von 5", {"n": wk.k_note(TOL, 3, 5) - 1, "t": 3, "v": 5}),
                    ("Schwelle 0", {"t": 0}), ("kein Validator", {"t": 0, "v": 0}), ("Schwelle ueber v", {"t": 2}), ("unbekannte Toleranz", {"tol": 7}),
                    ("keine Deckung", {"deckung": WERT + 1}), ("Deckung 0", {"deckung": 0}), ("ohne Schluessel", {"von": "laden"})):
        kette.konto["laden"] = WERT
        a = {"n": 552, "von": "anna", "deckung": WERT, "t": 1, "v": 1, "tol": TOL} | kw
        abgewiesen(lambda: kette.ausgeben("cd" * 32, a["n"], pr.wurzel, a["deckung"], a["von"], T0, a["t"], a["v"], a["tol"]), was, "Ausgabe")

    # K gehoert der Wallet: Niemand gibt unter dem K eines anderen aus.
    kette, K, pr, y, x = welt(rng)
    kette.konto["dieb"], kette.schluessel["dieb"] = WERT, b"dieb"
    for was, von, zufall, k in (("fremdes K", "dieb", kette.zufall, K), ("freies K", "anna", "cd" * 32, "ab" * 32),
                                ("andere Zufallszahl", "anna", "cd" * 32, K), ("ohne Zufallszahl", "anna", "", None)):
        abgewiesen(lambda: kette.ausgeben(zufall, 552, pr.wurzel, WERT, von, T0, K=k), was, "nicht aus dieser Wallet")
    kette.ausgeben(kette.zufall, 552, pr.wurzel, WERT, "dieb", T0)     # sein eigenes K stoert niemanden
    soll(token_k("dieb", kette.zufall) != K and ist_hex32(K) and K.startswith(K_VORN), "K nicht an die Wallet gebunden")

    # Vergessen: dieselbe Ausgabe gilt nie ein zweites Mal, auch nicht, wenn jemand
    # die Blockzeit zurueckstellt. Neue sind davon nicht betroffen.
    for regel in (True, False):
        kette, K, pr, y, x = welt(rng)
        noch_einmal = lambda jetzt: kette.ausgeben(kette.zufall, 552, pr.wurzel, WERT, "anna", T0, jetzt=jetzt)
        vorlegen(kette, K, y, x, T0 + 10)
        kette.offenlegen(K, freigeben(kette, K, pr), y, x, SALZ, T0 + 20)
        kette.aufraeumen(T0 + 20 + BEHALTEN)
        abgewiesen(lambda: noch_einmal(T0 + 21), "noch gemerkt", "K schon da")
        kette.aufraeumen(T0 + 21 + BEHALTEN)
        soll(not kette.tote and kette.vergessen == T0, "nicht vergessen")
        if regel:
            for jetzt in (T0 + 21, T0 + AUSGABE_GILT, T0 + 21 + BEHALTEN):
                abgewiesen(lambda: noch_einmal(jetzt), "vergessene Ausgabe noch einmal", "schon vergessen")
            spaet = T0 + 21 + BEHALTEN
            kette.ausgeben("ab" * 32, 552, pr.wurzel, WERT, "anna", spaet - AUSGABE_GILT, jetzt=spaet)
        else:
            kette.vergessen = 0
            abgewiesen(lambda: noch_einmal(T0 + 21 + BEHALTEN), "zu alt", "Zeit")
            noch_einmal(T0 + 21)
            soll(K in kette.token, "Gegenprobe: mit zurueckgestellter Zeit muesste es gelingen")

    # 11. Zahlen: Ohne Messung besteht bei jedem Eintrag der Tabelle, der in eine
    # Transaktion passt, hoechstens 2^-40, auch bei einer anderen Toleranz.
    for tol, zeile in wk.K_TABELLE.items():
        for f16, n in enumerate(zeile):
            if 0 < n <= N_MAX:
                p = ohne_messung(n, bekannte_stellen(n, f16), tol)
                soll(p <= ZIEL, f"tol = {tol}, f = {f16}/16, n = {n}: 2^{math.log2(p):.1f}")
    soll(N_MAX == max(wk.K_TABELLE[TOL]) and rumpf(N_MAX) <= RUMPF_MAX, "der groesste Token passt nicht in eine Transaktion")
    soll(all(rumpf(max(wk.K_TABELLE[tol])) > RUMPF_MAX for tol in (3, 4)), "auch 3 % oder 4 % passen: die Grenze 1.760 ist dann falsch begruendet")
    # Die Rechnung stimmt mit dem Zaehlen ueberein (kleiner Fall), und eine
    # Absprache, die alles kennt, besteht immer (Grenze, oben genannt).
    laeufe, durch = 20000, 0
    for _ in range(laeufe):
        u, t = [rng.randrange(2) for _ in range(12)], [rng.randrange(2) for _ in range(12)]
        durch += besteht(*zaehlen(u[:4] + [0] * 8, t[:4] + [0] * 8, u, t), 20)
    soll(abs(durch / laeufe - ohne_messung(12, 4, 20)) < 0.015, f"Rechnung {ohne_messung(12, 4, 20):.4f}, gezaehlt {durch / laeufe:.4f}")
    soll(ohne_messung(552, 552, TOL) == 1.0, "alles bekannt muss immer bestehen")
    soll([bekannte_stellen(n, f) for n, f in ((552, 0), (1408, 8), (100, 1), (96, 1))] == [0, 704, 7, 6], "bekannte Stellen: aufrunden")
    # Ehrliche Zahlungen: die Rechnung, und sie stimmt mit dem Zaehlen ueberein.
    for e, von, bis in ((0.0018, 1.2e-5, 1.7e-5), (0.012, 0.10, 0.14), (0.018, 0.35, 0.41)):
        soll(von < ehrlich_faellt_durch(552, e, TOL) < bis, f"ehrlich durchgefallen bei {e}: {ehrlich_faellt_durch(552, e, TOL):.2e}")
    durch = 0
    for _ in range(4000):
        h = sum(rng.random() < 0.5 for _ in range(120))
        durch += not besteht(h, sum(rng.random() < 0.02 for _ in range(h)), TOL)
    soll(abs(durch / 4000 - ehrlich_faellt_durch(120, 0.02, TOL)) < 0.03, f"ehrlich: gerechnet {ehrlich_faellt_durch(120, 0.02, TOL):.4f}, gezaehlt {durch / 4000:.4f}")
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
        w = freigeben(kette, K, pr)
        abgewiesen(lambda: kette.offenlegen(K, w, yb, xb, SALZ, T0 + 20), f"Absprache von zwei bei Schwelle drei ({lauf})", "nicht bestanden")

    for f in fehler:
        print("FEHLER:", f)
    print("Selbsttest Zahlung:", "gut" if not fehler else f"{len(fehler)} Fehler")
    return not fehler


def vektor() -> dict:
    """Pruefvektor fuer Knoten und App (testdata/quanten_s_zahlung_vektor.json):
    zwei Zahlungen mit je 64 Stellen, alle Werte aus SHA-256. In der zweiten sind so
    viele Ergebnisse falsch, dass sie nicht besteht."""
    def bits(name: str, n: int) -> list[int]:
        return [wk.h(f"{name}-{i}".encode())[0] & 1 for i in range(n)]

    n, faelle = 64, []
    for j, jede_falsch in enumerate((0, 8)):
        wallet, zufall = "0x" + wk.h(f"wallet-{j}".encode())[:20].hex(), wk.h(f"zahlung-vektor-{j}".encode()).hex()
        K = token_k(wallet, zufall)
        werte = [int.from_bytes(wk.h(f"wert-{j}-{i}".encode())[:16], "big") >> (128 - wk.SALZ_BITS - 2) for i in range(n)]
        u, t = (list(s) for s in zip(*(wk.zerlegen(w) for w in werte)))
        y, x = bits(f"basis-{j}", n), bits(f"zufall-{j}", n)
        for i in range(n):
            if y[i] == u[i]:
                x[i] = t[i] ^ int(jede_falsch > 0 and i % jede_falsch == 0)
        an, wechsel = ("0x" + wk.h(f"{name}-{j}".encode())[:20].hex() for name in ("an", "wechsel"))
        betrag, beginn, salz = 2_500_000 + j, 1_900_000_000 + j, wk.h(f"salz-{j}".encode()).hex()
        bind = bindung(K, an, betrag, wechsel, beginn, y, x, salz)
        treffer, fehler = zaehlen(y, x, u, t)
        faelle.append({
            "wallet": wallet, "zufall": zufall, "K": K, "n": n, "wurzel": wk.merkle_wurzel([wk.pruefsumme(K, i, w) for i, w in enumerate(werte)]).hex(),
            "an": an, "betrag": betrag, "wechsel": wechsel, "beginn": beginn, "salz": salz, "bindung": bind,
            "nachricht": vorlage_text(K, an, betrag, wechsel, beginn, bind),
            "werte": "".join(f"{w:032x}" for w in werte), "y": "".join(map(str, y)), "x": "".join(map(str, x)),
            "treffer": treffer, "fehler": fehler, "besteht": besteht(treffer, fehler, TOL)})
    return {"tol": TOL, "faelle": faelle}


if __name__ == "__main__":
    if "--vektor" in sys.argv:
        import json
        print(json.dumps(vektor(), indent=1))
        sys.exit(0)
    if "--selbsttest" in sys.argv:
        sys.exit(0 if selbsttest() else 1)
    if "--tabelle" in sys.argv:
        tabelle()
    else:
        print(__doc__)
