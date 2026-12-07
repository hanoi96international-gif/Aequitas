#!/usr/bin/env python3
"""Weg C als Software: eine Kasse von Anfang bis Ende (UEBERGANG.md 10, Schritt A4)

Forschung, kein Produkt. Keine Abhaengigkeiten. Was eine Kasse mit echten
Geraeten tut, laeuft hier im Rechner: dieselben Regeln der Kette
(s_kette.KetteS3) und eine Leitung mit der Physik aus
leitung_pruefen.simulieren (Poisson-Quelle, Verlust, Fehler, Verkippung).

  1. Leitung: Ein Labor misst sie (MESSPROTOKOLL.md). leitung_pruefen rechnet
     theta, frei, gamma und die Pulse je Token; so kommt sie ins Register.
  2. Ausgeber-Werkzeug (Ausgeber): Jeder Sender x (= Validator x)
     praepariert seinen Abschnitt der N Pulse mit eigenem Zufall und gibt nur
     die Blaetter heraus. Der Ausgeber prueft ihre Zahl, baut die Wurzel ueber
     alle N Pulse und merkt vor.
  3. Die Kasse misst jeden ankommenden Puls in einer zufaelligen Basis
     (aequitas-empfaenger-v1, WEG_C.md C3).
  4. Die Inhaberin meldet die gemessenen Pulse, die Kette zieht die Teilmenge.
  5. Ausgabe mit Stichprobe erst nach der Bindung (v2): Jeder Sender bindet je
     Annahmestelle einen gesalzenen Teil-Hash seiner Stellen. Bis zur Bindung
     kennt keine Annahmestelle und auch der Ausgeber keine Stelle einer
     Stichprobe; jeder Sender kennt nur die Stellen aus seinem Abschnitt, bei
     1 von 1 also alle (DEZENTRAL.md 16).
  6. Die Inhaberin bindet ihre Basen und waehlt die Stelle (d und c).
  7. Teil 2 (WEG_C.md C2b-2b-3c), Annahmestelle ueber Pfade: Die Stelle laedt
     nicht alle N Blaetter, sondern die n Blaetter des Tokens mit EINEM
     Mehrfach-Beweis gegen die Wurzel. Dazu bekommt sie von jedem Sender die
     Werte ihrer Stellen mit Salz. Sie prueft alles selbst (stelle_laden_pfade).
  8. Vorlage ohne Netz, dann Anmelden, Offenlegen in Teilen und Einloesen.

Der Selbsttest geht diesen Weg mit einem Sender (1 von 1, wie der erste
Versuch C3) und mit drei Sendern (2 von 3). Er zeigt ausserdem die Angriffe:
- Faelschungen an der Stelle: Beweis, Blatt, Wert, Stellen-Bit, Salz,
  zurueckgehaltene, doppelte oder fremde Stelle, Stelle im Abschnitt eines
  anderen Senders, Stelle oder Wert ausserhalb, Oeffnung vor der Bindung, zu
  kleine Stichprobe, Ladung eines eingeloesten oder toten Tokens.
- eine Doppelvorlage der Inhaberin im Bund mit der Kasse, die den Kanal
  beherrscht (Mehrphotonen-Pulse geteilt, Breidbart-Messung). Das zeigt die
  Mechanik an einem Lauf; die Schranke fuer jede Faelscherin kommt aus k
  (K_LEITUNG in wiesner_kette; hoechstens 2^-39,6 je Versuch, s3_versuch.py),
  nicht aus diesem Test;
- eine Kasse, die stoert;
- eine Kasse mit schwaecherer Leitung als gemessen.

Ehrlich: Die Simulation zeigt, dass die Teile zusammenpassen und woran die
Angriffe scheitern. Ein Geraet misst sie nicht, das tut C5 mit echten Daten.
Teil 2 im Knoten und in der App bleibt Arbeit fuer C4 (UEBERGANG.md 10).

Zufall: Alles zieht hier aus random.Random mit fester Saat, damit der
Selbsttest wiederholbar ist. Im Betrieb kommen Werte, Salze, Geheimnisse und
z aus einem kryptografischen Zufall (os.urandom, secrets).

Aufruf:  python3 -I kasse.py --selbsttest
"""
from __future__ import annotations

import bisect
import importlib.util
import json
import math
import os
import random
import sys
import traceback


def _laden(name: str):
    spec = importlib.util.spec_from_file_location(name, os.path.join(os.path.dirname(os.path.abspath(__file__)), name + ".py"))
    m = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(m)
    return m


wk = _laden("wiesner_kette")
sk = _laden("s_kette")
lp = _laden("leitung_pruefen")

Abgewiesen = sk.Abgewiesen
FORMAT_EMPFAENGER = "aequitas-empfaenger-v1"
MESSUNGEN_MAX = lp.MESSUNGEN_MAX    # 10^6 Messungen je Datei, wie aequitas-empfaenger-v1 (WEG_C.md C3)


# ---------------------------------------------------------------- Baum
class Baum:
    """Merkle-Baum wie wiesner_kette.merkle_wurzel, alle Ebenen einmal gebaut.
    Ein Pfad ist dann nur Nachschlagen; merkle_pfad baut je Aufruf den ganzen
    Baum neu, bei 2^19 Pulsen und tausenden Pfaden zu langsam."""

    def __init__(self, blaetter: list[bytes]):
        if not blaetter:
            raise Abgewiesen("Baum: keine Blaetter")
        self.n = len(blaetter)
        self.ebenen: list[list[bytes]] = []
        ebene = list(blaetter)
        while len(ebene) > 1:
            if len(ebene) % 2:
                ebene.append(ebene[-1])
            self.ebenen.append(ebene)
            ebene = [wk.h(b"\x01", ebene[j], ebene[j + 1]) for j in range(0, len(ebene), 2)]
        self.wurzel = ebene[0]

    def pfad(self, i: int) -> list[bytes]:
        if type(i) is not int or not 0 <= i < self.n:
            raise Abgewiesen(f"Baum: kein Blatt dieser Nummer (0..{self.n - 1})")
        aus = []
        for e in self.ebenen:
            aus.append(e[i ^ 1])
            i //= 2
        return aus


# ---------------------------------------------------------------- Sender
class Sender:
    """Sender x einer Leitung, zugleich Validator x der Ausgabe
    (s_kette.s3_abschnitt_pulse). Er praepariert die Pulse seines Abschnitts
    mit eigenem Zufall: je Puls i den Wert w = Basis + 2 Wert + 4 Salz
    (wiesner_kette.wert) und das Blatt pruefsumme(K, i, w). Hinaus gehen nur:
    die Blaetter an den Ausgeber, die Photonen an die Kasse, nach dem Ziehen
    die Teil-Hashes und die Anteile, nach der Bindung die Oeffnung fuer eine
    Annahmestelle."""

    def __init__(self, x: int, K: str, n_puls: int, v: int, t: int, rng: random.Random):
        if any(type(a) is not int for a in (x, n_puls, v, t)):
            raise Abgewiesen("Sender: x, n_puls, v und t ganze Zahlen")
        if not 1 <= t <= v:
            raise Abgewiesen("Sender: Schwelle")
        self.x, self.K, self.v, self.t, self._rng = x, K, v, t, rng
        self.von, self.bis = sk.s3_abschnitt_pulse(n_puls, v, x)
        self._w = [wk.wert(rng.getrandbits(1), rng.getrandbits(1), rng.getrandbits(wk.SALZ_BITS))
                   for _ in range(self.bis - self.von)]
        # Salz der Teil-Hashes: nur der Sender kann es ableiten (wie
        # s_kette.Praeparator._salz), hier aus einem eigenen Geheimnis statt
        # aus allen Werten, weil ein Abschnitt bis 2^26 Pulse hat.
        self._geheim = rng.randbytes(32)
        self._anteile: dict[int, list[int]] = {}

    def blaetter(self) -> list[bytes]:
        return [wk.pruefsumme(self.K, self.von + j, w) for j, w in enumerate(self._w)]

    def wert(self, i: int) -> int:
        if type(i) is not int or not self.von <= i < self.bis:
            raise Abgewiesen(f"Sender {self.x}: Puls nicht in seinem Abschnitt {self.von}..{self.bis - 1}")
        return self._w[i - self.von]

    def puls(self, i: int) -> tuple[int, int]:
        """Basis und Wert von Puls i, wie der Modulator sie setzt."""
        return wk.zerlegen(self.wert(i))

    def stellen(self, teil: list[int], b: int) -> list[int]:
        """Die Stellen j des Tokens, deren Puls teil[j] von ihm kommt und deren
        Wert das Stellen-Bit b hat (s_kette.stellen_bit)."""
        return [j for j, i in enumerate(teil) if self.von <= i < self.bis and sk.stellen_bit(self.wert(i)) == b]

    def _salz(self, b: int) -> bytes:
        return wk.h(sk.DOM_PROBE_SALZ, self.K.encode(), b"|", str(self.x).encode(), b"|", str(b).encode(), b"|",
                    self._geheim)

    def probe_teil(self, teil: list[int], b: int) -> bytes:
        """Fuer die Ausgabe: der Teil-Hash seiner Stellen fuer Annahmestelle b
        (s_kette.probe_teil_hash). Gesalzen, verraet also keine Stelle."""
        if type(b) is not int or b not in (0, 1):
            raise Abgewiesen("Teil-Hash: Stelle 0 oder 1")
        return sk.probe_teil_hash(self.K, b, self.x, self._salz(b), self.stellen(teil, b))

    def oeffnung_nach_bindung(self, b: int, kette) -> tuple[dict[int, int], bytes]:
        """Fuer Annahmestelle b, ERST wenn Bindung und Wahl auf der Kette
        stehen (Befund 5i in s_kette): die Werte ihrer Stellen aus seinem
        Abschnitt und das Salz seines Teil-Hashes. Sie geht nur an
        Annahmestelle b: Wer die Werte einer Stichprobe kennt, kann dort eine
        passende Vorlage bauen (DEZENTRAL.md 16)."""
        e = kette.token.get(self.K)
        if e is None or e.get("pulse") is None or e["d"] is None or e["c"] is None:
            raise Abgewiesen("Oeffnung: erst nach Bindung und Wahl auf der Kette")
        if type(b) is not int or b not in (0, 1):
            raise Abgewiesen("Oeffnung: Stelle 0 oder 1")
        teil = e["pulse"]
        return {j: self.wert(teil[j]) for j in self.stellen(teil, b)}, self._salz(b)

    def anteil(self, i: int, xv: int) -> int:
        """Anteil von Validator xv (1-basiert) am Wert von Puls i, Schwelle t
        von v (wiesner_kette.teilen). Einmal gezogen, danach fest. Puls und
        Validator prueft er bei jedem Aufruf, auch wenn der Anteil schon
        gezogen ist."""
        if type(xv) is not int or not 1 <= xv <= self.v:
            raise Abgewiesen(f"Sender {self.x}: Validator nicht in 1..{self.v}")
        w = self.wert(i)
        a = self._anteile.get(i)
        if a is None:
            a = self._anteile[i] = wk.teilen(w, self.t, self.v, self._rng)
        return a[xv - 1]


def sender_von(sender: list[Sender], i: int) -> Sender:
    """Der Sender, aus dessen Abschnitt Puls i kommt."""
    j = bisect.bisect_right([s.von for s in sender], i) - 1
    if j < 0 or not sender[j].von <= i < sender[j].bis:
        raise Abgewiesen(f"kein Sender fuer Puls {i}")
    return sender[j]


# ---------------------------------------------------------------- Ausgeber
class Ausgeber:
    """Das Ausgeber-Werkzeug (WEG_C.md C2b-2b-3c). Er sammelt die Blaetter der
    v Sender, baut daraus die Wurzel ueber alle N Pulse und merkt vor. Nach dem
    Ziehen gibt er mit den Teil-Hashes der Sender aus (Stichprobe v2). Danach
    veroeffentlicht er die Blaetter des Tokens mit EINEM Mehrfach-Beweis und
    liefert die Pfade zum Offenlegen. Er kennt keinen Wert und keine
    Stichprobe. Alles, was er liefert, prueft der Empfaenger gegen die Wurzel
    auf der Kette."""

    def __init__(self, konto: str, K: str, n_puls: int, v: int):
        if type(n_puls) is not int or type(v) is not int:
            raise Abgewiesen("Ausgeber: n_puls und v ganze Zahlen")
        self.konto, self.K, self.n_puls, self.v = konto, K, n_puls, v
        self._blaetter: dict[int, list[bytes]] = {}
        self._alle: list[bytes] | None = None
        self._baum: Baum | None = None
        self._beweis: tuple[list[bytes], list[bytes]] | None = None

    def blaetter_nehmen(self, x: int, blaetter: list[bytes]):
        # Nur x in 1..v (s3_abschnitt_pulse), jeder Sender einmal. Nach der
        # Wurzel kommt nichts mehr dazu: Sie verlangt alle Sender 1..v, also
        # ist dann jeder schon da.
        if type(x) is not int:
            raise Abgewiesen("Ausgeber: Sender keine ganze Zahl")
        von, bis = sk.s3_abschnitt_pulse(self.n_puls, self.v, x)
        if x in self._blaetter:
            raise Abgewiesen(f"Ausgeber: Blaetter von Sender {x} schon da")
        if type(blaetter) is not list or len(blaetter) != bis - von \
                or any(type(b) is not bytes or len(b) != 32 for b in blaetter):
            raise Abgewiesen(f"Ausgeber: Blaetter von Sender {x} (Zahl oder Form)")
        self._blaetter[x] = list(blaetter)

    def wurzel(self) -> bytes:
        if self._baum is None:
            if sorted(self._blaetter) != list(range(1, self.v + 1)):
                raise Abgewiesen("Ausgeber: Blaetter eines Senders fehlen")
            self._alle = [b for x in range(1, self.v + 1) for b in self._blaetter[x]]
            self._baum = Baum(self._alle)
        return self._baum.wurzel

    def vormerken(self, kette, inhaber: str, leitung: str, deckung: int, zeit: int):
        kette.vormerken(self.K, self.konto, inhaber, leitung, self.n_puls, self.wurzel(), deckung, zeit, sender=self.v)

    def ausgeben(self, kette, sender: list[Sender], stellen: list[str], t: int, tol: int, zeit: int):
        """Ausgabe mit den Teil-Hashes der Sender 1..v. Jeder Sender gehoert zu
        diesem Token (K und v) und teilt mit genau der Schwelle t der Ausgabe.
        Mit kleinerer Schwelle setzten schon weniger als t Validatoren alle
        Werte zusammen, k rechnet aber damit, dass t - 1 im Bund nur ihre
        eigenen Abschnitte kennen. Mit groesserer reichen t Anteile beim
        Einloesen nicht."""
        e = kette.vorgemerkt.get(self.K)
        if e is None or e["teil"] is None:
            raise Abgewiesen("Ausgeber: Teilmenge nicht gezogen")
        if [s.x for s in sender] != list(range(1, self.v + 1)) \
                or any(s.K != self.K or s.v != self.v or s.t != t for s in sender):
            raise Abgewiesen("Ausgeber: Sender nicht 1..v dieses Tokens")
        proben = [sk.probe_hash_v2(self.K, b, [s.probe_teil(e["teil"], b) for s in sender]) for b in (0, 1)]
        kette.ausgeben_s3(self.K, proben, stellen, t, self.v, tol, zeit, probe_art=2)

    def token_beweis(self, kette) -> tuple[list[bytes], list[bytes]]:
        """Oeffentlich: die n Blaetter des Tokens (Stelle j = Puls teil[j]) und
        EIN Mehrfach-Beweis fuer sie (s_kette.s3_mehrfachbeweis). Gleich fuer
        beide Stellen, verraet also keine Stichprobe."""
        e = kette.token.get(self.K)
        if e is None or e.get("pulse") is None:
            raise Abgewiesen("Ausgeber: Token nicht ausgegeben")
        self.wurzel()
        teil = e["pulse"]
        if self._beweis is None:
            self._beweis = ([self._alle[i] for i in teil], sk.s3_mehrfachbeweis(self._alle, teil))
        return list(self._beweis[0]), list(self._beweis[1])

    def pfad(self, i: int) -> list[bytes]:
        self.wurzel()
        return self._baum.pfad(i)


# ---------------------------------------------------------------- Kasse
class Kasse:
    """Der feste Empfaenger der Kasse mit der Leitung davor, Physik wie
    leitung_pruefen.simulieren: je Puls kommen Poisson(mu * eta * T) Photonen
    an. Kommt mindestens eines an, misst die Kasse in einer zufaelligen Basis:
    bei gleicher Basis mit Fehler e den Wert des Senders, sonst Zufall. Die
    Messung geht als aequitas-empfaenger-v1 an die Inhaberin (WEG_C.md C3)."""

    def __init__(self, mu: float, eta: float, T: float, e: float, rng: random.Random):
        self.mu, self.eta, self.T, self.e, self.rng = mu, eta, T, e, rng

    def messen(self, K: str, n_puls: int, puls) -> dict:
        g = 1 - math.exp(-self.mu * self.eta * self.T)
        mess = []
        for i in sorted(self.rng.sample(range(n_puls), self.rng.binomialvariate(n_puls, g))):
            sb, su = puls(i)
            rb = self.rng.getrandbits(1)
            bit = (su ^ (self.rng.random() < self.e)) if rb == sb else self.rng.getrandbits(1)
            mess.append([i, rb, bit])
        return {"format": FORMAT_EMPFAENGER, "k": K, "n_puls": n_puls, "messungen": mess}


# ---------------------------------------------------------------- Inhaberin
def empfaenger_lesen(datei, K: str, n_puls: int, messungen_max: int = MESSUNGEN_MAX) -> dict[int, tuple[int, int]]:
    """Liest die Datei der Kasse streng wie die App (WEG_C.md C3): genau die
    Felder format, k, n_puls und messungen; K und N wie in der Vormerkung;
    hoechstens messungen_max Messungen [puls, basis, bit] aus ganzen Zahlen
    (kein Wahrheitswert), Pulse aufsteigend, verschieden und unter n_puls,
    basis und bit 0 oder 1. Sonst Abgewiesen. Rueckgabe: je Puls (basis, bit).
    Die Datei kommt hier schon als Objekt; die Groesse vor dem Parsen begrenzt
    die App (C3)."""
    if type(datei) is not dict or set(datei) != {"format", "k", "n_puls", "messungen"}:
        raise Abgewiesen("Inhaberin: Datei mit genau format, k, n_puls, messungen")
    if datei["format"] != FORMAT_EMPFAENGER or datei["k"] != K or type(datei["n_puls"]) is not int \
            or datei["n_puls"] != n_puls:
        raise Abgewiesen("Inhaberin: Datei passt nicht zur Vormerkung")
    mess = datei["messungen"]
    if type(mess) is not list:
        raise Abgewiesen("Inhaberin: messungen keine Liste")
    if len(mess) > messungen_max:
        raise Abgewiesen(f"Inhaberin: hoechstens {messungen_max} Messungen")
    aus: dict[int, tuple[int, int]] = {}
    vorher = -1
    for m in mess:
        if type(m) is not list or len(m) != 3 or any(type(w) is not int for w in m):
            raise Abgewiesen("Inhaberin: Messung [puls, basis, bit] aus ganzen Zahlen")
        p, b, u = m
        if not vorher < p < n_puls or b not in (0, 1) or u not in (0, 1):
            raise Abgewiesen("Inhaberin: Pulse streng aufsteigend und unter n_puls, basis und bit 0 oder 1")
        aus[p] = (b, u)
        vorher = p
    return aus


class Inhaberin:
    """Haelt nach der Messung an der Kasse nur Klartext: je gemessenem Puls
    Basis und Bit. Sie liest die Datei der Kasse streng (empfaenger_lesen),
    meldet, bindet, waehlt und unterschreibt ihre Vorlage. Keiner dieser
    Schritte braucht einen Quantenspeicher."""

    def __init__(self, konto: str, schluessel: bytes, datei: dict, K: str, n_puls: int, rng: random.Random):
        self.mess = empfaenger_lesen(datei, K, n_puls)
        self.konto, self._schluessel, self.K, self._rng = konto, schluessel, K, rng
        self.x: list[int] | None = None

    def meldung(self) -> str:
        return sk.s3_kodieren(sorted(self.mess))

    def festlegen(self, kette, b: int):
        """Bindung d = y XOR z und Wahl c = b XOR z (z geheim, s_kette): Stelle b
        prueft damit genau die Basen, in denen die Kasse gemessen hat. Sie
        prueft vorher alles, was sie selbst prueft (Token ausgegeben, b 0 oder 1,
        jeder Puls des Tokens gemessen), damit keine Bindung ohne Wahl bleibt."""
        e = kette.token.get(self.K)
        if e is None or e.get("pulse") is None:
            raise Abgewiesen("Inhaberin: Token nicht ausgegeben")
        if type(b) is not int or b not in (0, 1):
            raise Abgewiesen("Inhaberin: Annahmestelle 0 oder 1")
        teil = e["pulse"]
        if any(i not in self.mess for i in teil):
            raise Abgewiesen("Inhaberin: ein Puls des Tokens nicht gemessen")
        y = [self.mess[i][0] for i in teil]
        x = [self.mess[i][1] for i in teil]
        z = self._rng.getrandbits(1)
        kette.binden(self.K, self.konto, [yj ^ z for yj in y])
        kette.waehlen(self.K, self.konto, b ^ z)
        self.x = x

    def vorlage(self, b: int, x: list[int] | None = None) -> tuple[list[int], str]:
        """Ihre unterschriebene Vorlage fuer Stelle b, erst nach festlegen."""
        if self.x is None:
            raise Abgewiesen("Inhaberin: Vorlage erst nach Bindung und Wahl")
        if type(b) is not int or b not in (0, 1):
            raise Abgewiesen("Inhaberin: Annahmestelle 0 oder 1")
        x = list(self.x if x is None else x)
        return x, sk.sig(self._schluessel, sk.vorlage_text(self.K, b, x))


# ---------------------------------------------------------------- Teil 2: Annahmestelle ueber Pfade
class StellePfade(sk.Annahmestelle):
    """Annahmestelle eines Tokens ueber eine Leitung. Sie urteilt mit der
    Toleranz des Tokens auf der Kette und mit wiesner_kette.MIN_TREFFER, also
    nach derselben Regel wie das Offenlegen (KetteS.offenlegen). Eine andere
    Toleranz nimmt pruefen nicht an. Jeden Token nimmt sie hoechstens einmal
    an (gesehen, wie s_kette.Annahmestelle); hier haelt das nur der Speicher.
    Im Betrieb muss gesehen einen Neustart ueberdauern und fuer alle Geraete
    der Stelle gelten: stelle_laden_pfade sieht nur den Stand der Kette beim
    Laden (eingeloest oder tot), danach nimmt die Stelle ohne Netz an."""

    def __init__(self, nummer: int, K: str, probe: list[int], u, t, tol: int):
        super().__init__(nummer, K, probe, u, t)
        self.tol = tol

    def pruefen(self, K: str, x: list[int]) -> bool | None:
        return super().pruefen(K, x, tol=self.tol, min_treffer=wk.MIN_TREFFER)


def stelle_laden_pfade(nummer: int, kette, K: str, blaetter: list[bytes], beweis: list[bytes],
                       oeffnungen: list[tuple[dict[int, int], bytes]]) -> StellePfade:
    """TEIL 2 (WEG_C.md C2b-2b-3c): Die Stelle laedt ueber Pfade statt aller N
    Blaetter. Aus der Kette liest sie Wurzel, n_puls, die Pulse des Tokens,
    k_min, die Zahl der Sender und die Bindung ihrer Stichprobe. Einen
    eingeloesten oder toten Token laedt sie nicht. Dann prueft sie selbst:
      - Der Mehrfach-Beweis stellt die n Blaetter an genau die Pulse teil[j]
        unter die Wurzel ueber alle N Pulse.
      - Die Oeffnung von Sender x enthaelt nur Stellen aus seinem Abschnitt
        (s_kette.abschnitte, dieselbe Teilung wie die Bindung). Die
        Abschnitte sind disjunkt, also kommt keine Stelle zweimal vor.
      - Jeder geoeffnete Wert passt zu seinem Blatt und hat das Stellen-Bit b.
      - Die geoeffneten Stellen ergeben mit den Salzen die Bindung ihrer
        Stichprobe (probe_v2_pruefen). Kein Sender hat also eine Stelle
        zurueckgehalten oder eine fremde untergeschoben.
      - Es sind mindestens k_min Stellen.
    oeffnungen: je Sender 1..v der Reihe nach, was oeffnung_nach_bindung
    liefert. Passt etwas nicht, laedt die Stelle nicht (fail-closed), und
    jede Abweichung hat ihre eigene Meldung. Eine Zahl ausserhalb ihres
    Bereichs steht nicht in der Meldung (sie kann beliebig lang sein). Die
    Stelle glaubt keinem Sender und keinem Ausgeber. Begrenzt: genau n
    Blaetter, hoechstens BEWEIS_MAX Hashes (vor jeder Schleife darueber
    geprueft), je Sender eine Oeffnung; jede Stelle hoechstens einmal, also
    hoechstens n + 1 Werte bis zur Abweisung."""
    e = kette.token.get(K)
    if e is None or e.get("pulse") is None or e["probe_art"] != 2:
        raise Abgewiesen("Ladung: kein Token ueber eine Leitung mit Stichprobe v2")
    if e["eingeloest"] or e["tot"]:
        raise Abgewiesen("Ladung: Token eingeloest oder tot")
    if e["d"] is None or e["c"] is None:
        raise Abgewiesen("Ladung: erst nach Bindung und Wahl")
    teil, n = e["pulse"], e["n"]
    if type(nummer) is not int or nummer not in (0, 1):
        raise Abgewiesen("Ladung: Annahmestelle 0 oder 1")
    form = "Ladung: Form der Blaetter, des Beweises oder der Oeffnungen"
    if type(blaetter) is not list or type(beweis) is not list or type(oeffnungen) is not list:
        raise Abgewiesen(form)
    if len(blaetter) != n:
        raise Abgewiesen(f"Ladung: {len(blaetter)} Blaetter, verlangt {n}")
    if len(oeffnungen) != e["n_val"]:
        raise Abgewiesen(f"Ladung: {len(oeffnungen)} Oeffnungen, verlangt {e['n_val']}")
    if len(beweis) > sk.BEWEIS_MAX:
        raise Abgewiesen("Ladung: Beweis zu lang")
    if any(type(h_) is not bytes or len(h_) != 32 for h_ in blaetter + beweis) or any(
            type(o) is not tuple or len(o) != 2 or type(o[0]) is not dict or type(o[1]) is not bytes or len(o[1]) != 32
            for o in oeffnungen):
        raise Abgewiesen(form)
    if not sk.s3_mehrfach_pruefen(e["wurzel"], e["n_puls"], teil, blaetter, beweis):
        raise Abgewiesen("Ladung: Mehrfach-Beweis passt nicht zur Wurzel")
    werte: dict[int, int] = {}
    abschnitt = sk.abschnitte(n, e["n_val"])
    for x, (werte_x, _) in enumerate(oeffnungen, 1):
        lo, hi = abschnitt[x - 1][0], abschnitt[x - 1][-1]
        for j, w in werte_x.items():
            if type(j) is not int or type(w) is not int:
                raise Abgewiesen(form)
            if not 0 <= j < n:
                raise Abgewiesen("Ladung: Stelle ausserhalb des Tokens")
            if not lo <= j <= hi:
                raise Abgewiesen(f"Ladung: Stelle {j} nicht im Abschnitt von Sender {x}")
            if not 0 <= w < (1 << (wk.SALZ_BITS + 2)):
                raise Abgewiesen(f"Ladung: Wert von Stelle {j} ausserhalb")
            if wk.pruefsumme(K, teil[j], w) != blaetter[j]:
                raise Abgewiesen(f"Ladung: Stelle {j} passt nicht zu ihrem Blatt")
            if sk.stellen_bit(w) != nummer:
                raise Abgewiesen(f"Ladung: Stelle {j} gehoert zur anderen Annahmestelle")
            werte[j] = w
    probe = sorted(werte)
    if sk.probe_v2_pruefen(K, nummer, n, e["n_val"], probe, [s for _, s in oeffnungen]) != e["proben"][nummer]:
        raise Abgewiesen("Ladung: Stichprobe passt nicht zu ihrer Bindung")
    if len(probe) < e["k_min"]:
        raise Abgewiesen(f"Ladung: {len(probe)} Stellen, verlangt k_min {e['k_min']}")
    u = {j: wk.zerlegen(w)[0] for j, w in werte.items()}
    t = {j: wk.zerlegen(w)[1] for j, w in werte.items()}
    stelle = StellePfade(nummer, K, probe, u, t, e["tol"])
    stelle.abgleichen(kette)
    return stelle


def offenlegung(sender: list[Sender], ausgeber: Ausgeber, kette, K: str, probe: list[int], wer: list[int]) -> list:
    """Was die Validatoren `wer` (t von v) zum Einloesen offenlegen: je Stelle
    j der Probe ihre Anteile am Wert von Puls teil[j] und den Pfad zu diesem
    Blatt im Baum ueber alle N Pulse. Vor der Ausgabe oder mit einer Stelle
    ausserhalb des Tokens: Abgewiesen."""
    e = kette.token.get(K)
    if e is None or e.get("pulse") is None:
        raise Abgewiesen("Offenlegung: Token nicht ausgegeben")
    teil = e["pulse"]
    aus = []
    for j in probe:
        if type(j) is not int or not 0 <= j < len(teil):
            raise Abgewiesen("Offenlegung: Stelle ausserhalb des Tokens")
        i = teil[j]
        s = sender_von(sender, i)
        aus.append(([(xv, s.anteil(i, xv)) for xv in wer], ausgeber.pfad(i)))
    return aus


def einloesen(kette, K: str, b: int, stelle_konto: str, x: list[int], sig_: str, stelle: StellePfade,
              salze: list[bytes], offen: list, zeit: int):
    """Die Stelle meldet an, die Validatoren legen in Teilen offen. Rueckgabe
    wie KetteS.offenlegen fuer den letzten Teil (True = eingeloest)."""
    probe = sorted(stelle.daten)
    kette.anmelden(K, b, stelle_konto, x, sig_, probe, zeit, salze)
    r = None
    for ab in range(0, len(probe), wk.OFFEN_TEIL):
        r = kette.offenlegen(K, ab, offen[ab:ab + wk.OFFEN_TEIL], zeit)
    return r


# ---------------------------------------------------------------- ein Ablauf
class Ablauf:
    """Schritte 2 bis 5 fuer einen Token: Sender, Ausgeber, Vormerkung, Messung
    der Kasse (oder eine eigene Meldung), Melden, Ziehen und, wenn ausgeben,
    die Ausgabe. Bindung und Wahl folgen danach (Inhaberin.festlegen)."""

    def __init__(self, kette, K: str, leitung: str, n_puls: int, v: int, t: int, tol: int, rng: random.Random,
                 kasse: Kasse | None = None, meldung: str | None = None, zeit: int = 10, ausgeben: bool = True):
        self.kette, self.K, self.t, self.tol, self.zeit = kette, K, t, tol, zeit
        self.sender = [Sender(x, K, n_puls, v, t, random.Random(rng.getrandbits(64))) for x in range(1, v + 1)]
        self.ausgeber = Ausgeber("aus", K, n_puls, v)
        for s in self.sender:
            self.ausgeber.blaetter_nehmen(s.x, s.blaetter())
        self.ausgeber.vormerken(kette, "anna", leitung, 1000, zeit)
        self.inhaberin = None
        self.datei = None
        if kasse is not None:
            self.datei = kasse.messen(K, n_puls, lambda i: sender_von(self.sender, i).puls(i))
            self.inhaberin = Inhaberin("anna", kette.konto_schluessel["anna"], self.datei, K, n_puls, rng)
            meldung = self.inhaberin.meldung()
        self.meldung = meldung
        kette.melden(K, "anna", meldung, zeit + 10)
        kette.ziehen(K, meldung, rng.randbytes(32), zeit + 10 + sk.S3_ZIEH_ABSTAND)
        if ausgeben:
            self.ausgeben()

    def ausgeben(self, sender: list[Sender] | None = None):
        self.ausgeber.ausgeben(self.kette, self.sender if sender is None else sender, ["s0", "s1"], self.t, self.tol,
                               self.zeit + 10 + sk.S3_ZIEH_ABSTAND + 1)

    def oeffnungen(self, b: int) -> list[tuple[dict[int, int], bytes]]:
        return [s.oeffnung_nach_bindung(b, self.kette) for s in self.sender]

    def laden(self, b: int) -> StellePfade:
        bl, bw = self.ausgeber.token_beweis(self.kette)
        return stelle_laden_pfade(b, self.kette, self.K, bl, bw, self.oeffnungen(b))


def neue_kette() -> "sk.KetteS3":
    k = sk.KetteS3()
    for name in ("aus", "anna", "s0", "s1"):
        k.konto(name, 10_000_000, name.encode())
    return k


# ---------------------------------------------------------------- Selbsttest
class _Bytes(bytes):
    """Fuer den Selbsttest: eine Unterklasse von bytes. Die Pruefungen nehmen
    nur bytes selbst an."""


class _Liste(list):
    """Fuer den Selbsttest: eine Unterklasse von list. Die Pruefungen nehmen
    nur list selbst an."""


class _Pruefer:
    def __init__(self, fehler: list[str]):
        self.fehler = fehler

    def soll(self, b: bool, text: str):
        if not b:
            self.fehler.append(text)

    def abgewiesen(self, f, text: str, grund: str | None = None) -> str:
        """f() muss mit Abgewiesen enden, mit grund auch aus genau diesem Grund.
        Ein anderer Fehler ist ebenfalls ein Fehler des Selbsttests; der
        Abschnitt laeuft dann weiter. Rueckgabe: der Grund (leer, wenn f()
        durchging oder abstuerzte)."""
        try:
            f()
        except Abgewiesen as g:
            if grund is not None and str(g) != grund:
                self.fehler.append(f"{text}: abgewiesen mit {str(g)!r}, erwartet {grund!r}")
            return str(g)
        except Exception as x:
            self.fehler.append(f"{text}: Absturz statt Abweisung, {type(x).__name__}: {x}")
            return ""
        self.fehler.append(f"angenommen: {text}")
        return ""


def _nahe(n: int, zahl: int, p: float) -> bool:
    """zahl liegt hoechstens 5 sigma von n * p (Binomial)."""
    return abs(zahl - n * p) <= 5 * math.sqrt(n * p * (1 - p))


def _t_baum(z: dict, p: _Pruefer):
    for n_b in (1, 2, 3, 5, 8, 33):
        bl = [wk.h(bytes([i % 256, i // 256])) for i in range(n_b)]
        b_ = Baum(bl)
        p.soll(b_.wurzel == wk.merkle_wurzel(bl), f"Baum: Wurzel bei {n_b} Blaettern")
        p.soll(all(b_.pfad(i) == wk.merkle_pfad(bl, i) for i in range(n_b)), f"Baum: Pfade bei {n_b} Blaettern")
        # Eine Zahl mit 5001 Ziffern steht nicht in der Meldung; True und 0.0
        # liegen im Bereich und scheitern nur am Typ.
        for name, i in (("-1", -1), ("n", n_b), ("10^5000", 10 ** 5000), ("True", True), ("0.0", 0.0)):
            p.abgewiesen(lambda: b_.pfad(i), f"Baum: Pfad zu Blatt {name} bei {n_b} Blaettern",
                         f"Baum: kein Blatt dieser Nummer (0..{n_b - 1})")


def _t_leitung(z: dict, p: _Pruefer):
    """Schritt 1: das Labor misst (A5), leitung_pruefen rechnet, die Pruefer tragen ein."""
    z["phys"] = phys = {"mu": 0.05, "eta": 0.5, "T": 0.9, "e": 0.02}
    z["kipp"] = 0.5     # Grad auf der Bloch-Kugel; die wahre Verkippung ist kipp / 2 (simulieren)
    labor = lp.simulieren(z["rng"], **phys, kipp=z["kipp"], n_puls=1 << 20, laeufe=2, tomo_n=1_000_000)
    z["r"] = r = lp.auswerten(lp.lesen(json.dumps(labor).encode()))
    p.soll(r["ok"] and r["tol"] == 5 and r["k"] == 2288, f"Leitung angenommen mit tol 5 und k 2288: {r.get('grund')}, {r.get('k')}")
    z["kette"] = kette = neue_kette()
    kette.leitung(r["leitung"], r["theta_zehntel"], r["frei_ppm"], r["gamma_ppm"])
    z["N"] = r["n_puls"]


def _t_ein_sender(z: dict, p: _Pruefer):
    """Schritte 2 bis 7 mit einem Sender (1 von 1, wie der erste Versuch C3)."""
    rng, kette, r, N, phys = z["rng"], z["kette"], z["r"], z["N"], z["phys"]
    K1 = z["K1"] = "c1" * 32
    a1 = z["a1"] = Ablauf(kette, K1, r["leitung"], N, 1, 1, r["tol"], rng, kasse=Kasse(**phys, rng=rng))
    e1 = kette.token[K1]
    mess = a1.datei["messungen"]
    gleich = [(m, a1.sender[0].puls(m[0])) for m in mess if m[1] == a1.sender[0].puls(m[0])[0]]
    p.soll(_nahe(N, len(mess), 1 - math.exp(-phys["mu"] * phys["eta"] * phys["T"])),
           f"Kasse: {len(mess)} von {N} Pulsen gemessen, Poisson mit mu * eta * T")
    p.soll(_nahe(len(gleich), sum(1 for m, (_, wert) in gleich if m[2] != wert), phys["e"]),
           "Kasse: Fehler bei gleicher Basis wie e")
    p.soll(e1["n_puls"] == N and e1["k_min"] == r["k"] and e1["tol"] == r["tol"] and e1["n"] == len(e1["pulse"]),
           "Token: Pulse, Pruefgroesse und Toleranz aus dem Register")
    p.soll(len(mess) * 10 ** 6 >= r["gamma_ppm"] * N and 2 * r["k"] <= e1["n"] <= wk.N_MAX,
           f"ehrliche Meldung: {len(mess)} Pulse, Token mit {e1['n']} Stellen")
    bl1, bw1 = z["bl1"], z["bw1"] = a1.ausgeber.token_beweis(kette)
    p.soll(len(bl1) + len(bw1) < N // 4, f"Stelle laedt {len(bl1)} Blaetter und {len(bw1)} Hashes statt {N} Blaetter")
    # Vor der Bindung gibt kein Sender eine Oeffnung heraus, und keine Stelle laedt.
    p.abgewiesen(lambda: a1.sender[0].oeffnung_nach_bindung(0, kette), "Oeffnung vor der Bindung",
                 "Oeffnung: erst nach Bindung und Wahl auf der Kette")
    p.abgewiesen(lambda: stelle_laden_pfade(0, kette, K1, bl1, bw1, [({}, bytes(32))]), "Ladung vor der Bindung",
                 "Ladung: erst nach Bindung und Wahl")
    # Die Inhaberin prueft vor der Bindung selbst; abgewiesen bindet sie nichts.
    inh = a1.inhaberin
    p.abgewiesen(lambda: inh.vorlage(0), "Vorlage vor Bindung und Wahl", "Inhaberin: Vorlage erst nach Bindung und Wahl")
    for nr in (2, -1, True):
        p.abgewiesen(lambda: inh.festlegen(kette, nr), f"Festlegen fuer Annahmestelle {nr!r}",
                     "Inhaberin: Annahmestelle 0 oder 1")
    luecke = Inhaberin("anna", kette.konto_schluessel["anna"],
                       {**a1.datei, "messungen": [m for m in mess if m[0] != e1["pulse"][0]]}, K1, N, rng)
    p.abgewiesen(lambda: luecke.festlegen(kette, 0), "Festlegen mit einem ungemessenen Puls",
                 "Inhaberin: ein Puls des Tokens nicht gemessen")
    p.soll(e1["d"] is None and e1["c"] is None, "nach abgewiesenem Festlegen weder Bindung noch Wahl")
    b1 = z["b1"] = rng.getrandbits(1)
    a1.inhaberin.festlegen(kette, b1)
    p.abgewiesen(lambda: inh.vorlage(2), "Vorlage fuer Annahmestelle 2", "Inhaberin: Annahmestelle 0 oder 1")
    # Scheitert die Bindung auf der Kette, unterschreibt sie keine Vorlage.
    zweite = Inhaberin("anna", kette.konto_schluessel["anna"], a1.datei, K1, N, random.Random(7))
    p.abgewiesen(lambda: zweite.festlegen(kette, b1), "zweites Festlegen", "Bindung: fremd oder schon gebunden")
    p.abgewiesen(lambda: zweite.vorlage(b1), "Vorlage nach abgewiesener Bindung",
                 "Inhaberin: Vorlage erst nach Bindung und Wahl")
    y1 = [a1.inhaberin.mess[i][0] for i in e1["pulse"]]
    p.soll(all((d ^ b1 ^ e1["c"]) == y for d, y in zip(e1["d"], y1)), "Bindung: Stelle b prueft die Basen der Kasse")
    st1 = z["st1"] = a1.laden(b1)
    p.soll(len(st1.daten) >= r["k"] and st1.tol == e1["tol"],
           f"Stelle {b1}: {len(st1.daten)} Stellen (k_min {r['k']}), Toleranz {st1.tol} (Kette {e1['tol']})")


def _t_teil2(z: dict, p: _Pruefer):
    """Teil 2: was die Stelle nicht laedt."""
    kette, K1, a1, b1, bl1, bw1, st1 = (z[k] for k in ("kette", "K1", "a1", "b1", "bl1", "bw1", "st1"))
    e1 = kette.token[K1]
    oe1 = a1.oeffnungen(b1)
    w1, salz1 = oe1[0]
    j0 = min(w1)

    def laden(*a, b: int = b1):
        return lambda: stelle_laden_pfade(b, kette, K1, *a)

    beweis, bindung = "Ladung: Mehrfach-Beweis passt nicht zur Wurzel", "Ladung: Stichprobe passt nicht zu ihrer Bindung"
    form, aussen = "Ladung: Form der Blaetter, des Beweises oder der Oeffnungen", "Ladung: Stelle ausserhalb des Tokens"
    for nr in (2, -1, True):
        p.abgewiesen(laden(bl1, bw1, oe1, b=nr), f"Annahmestelle {nr!r}", "Ladung: Annahmestelle 0 oder 1")
    p.abgewiesen(laden(bl1, bw1[:-1], oe1), "Beweis ohne letzten Hash", beweis)
    p.abgewiesen(laden(bl1, [bytes(32)] + bw1[1:], oe1), "Beweis: ein Hash vertauscht", beweis)
    p.abgewiesen(laden([bytes(32)] + bl1[1:], bw1, oe1), "Blatt getauscht", beweis)
    p.abgewiesen(laden(bl1[:-1], bw1, oe1), "Blatt fehlt", f"Ladung: {e1['n'] - 1} Blaetter, verlangt {e1['n']}")
    p.abgewiesen(laden(bl1, bw1, oe1 + oe1), "Oeffnung eines zweiten Senders", "Ladung: 2 Oeffnungen, verlangt 1")
    p.abgewiesen(laden(bl1, bw1 + ["x" * 32], oe1), "Beweis mit fremdem Typ", form)
    p.abgewiesen(laden(bl1, [bytes(32)] * (sk.BEWEIS_MAX + 1), oe1), "Beweis ueber BEWEIS_MAX", "Ladung: Beweis zu lang")
    p.abgewiesen(laden(bl1, bw1, [[w1, salz1]]), "Oeffnung als Liste", form)
    p.abgewiesen(laden(bl1, tuple(bw1), oe1), "Beweis als Tupel", form)
    p.abgewiesen(laden(bl1, bw1, [(w1, salz1[:31])]), "Salz mit 31 Bytes", form)
    p.abgewiesen(laden(bl1, bw1, [({**w1, j0: w1[j0] ^ 2}, salz1)]), "Wert gekippt",
                 f"Ladung: Stelle {j0} passt nicht zu ihrem Blatt")
    # Werte ausserhalb 0 .. 2^(SALZ_BITS + 2) - 1; der groesste Wert darin
    # kommt an der Bereichspruefung vorbei und scheitert erst am Blatt.
    oben = 1 << (wk.SALZ_BITS + 2)
    for name, w_ in (("-1", -1), ("2^(SALZ_BITS + 2)", oben), ("2^200", 1 << 200)):
        p.abgewiesen(laden(bl1, bw1, [({**w1, j0: w_}, salz1)]), f"Wert {name}", f"Ladung: Wert von Stelle {j0} ausserhalb")
    p.abgewiesen(laden(bl1, bw1, [({**w1, j0: oben - 1}, salz1)]), "groesster Wert im Bereich",
                 f"Ladung: Stelle {j0} passt nicht zu ihrem Blatt")
    # Stellen ausserhalb 0 .. n - 1; eine Zahl mit 5001 Ziffern steht nicht in
    # der Meldung (str() einer so langen Zahl wirft ValueError).
    for name, j_ in (("-1", -1), ("n", e1["n"]), ("10^5000", 10 ** 5000)):
        p.abgewiesen(laden(bl1, bw1, [({**w1, j_: w1[j0]}, salz1)]), f"Stelle {name}", aussen)
    p.abgewiesen(laden(bl1, bw1, [({**w1, str(j0): w1[j0]}, salz1)]), "Stelle als Text", form)
    p.abgewiesen(laden(bl1, bw1, [({**w1, j0: str(w1[j0])}, salz1)]), "Wert als Text", form)
    p.abgewiesen(laden(bl1, bw1, [({j: w for j, w in w1.items() if j != j0}, salz1)]), "Stelle zurueckgehalten", bindung)
    p.abgewiesen(laden(bl1, bw1, [(w1, bytes(32))]), "Salz falsch", bindung)
    p.abgewiesen(laden(bl1, bw1, oe1, b=1 - b1), "Werte der Stelle b fuer die andere",
                 f"Ladung: Stelle {j0} gehoert zur anderen Annahmestelle")
    # Eine Stelle der ANDEREN Annahmestelle untergeschoben: Blatt und Wert passen, das Bit nicht.
    w_fremd, _ = a1.sender[0].oeffnung_nach_bindung(1 - b1, kette)
    j_f = min(w_fremd)
    p.abgewiesen(laden(bl1, bw1, [({**w1, j_f: w_fremd[j_f]}, salz1)]), "fremde Stelle untergeschoben",
                 f"Ladung: Stelle {j_f} gehoert zur anderen Annahmestelle")
    # Zu kleine Stichprobe: eine Kette, die mehr verlangt, als die Stelle hat.
    k_min = e1["k_min"]
    e1["k_min"] = len(st1.daten) + 1
    try:
        p.abgewiesen(lambda: a1.laden(b1), "Stichprobe unter k_min",
                     f"Ladung: {len(st1.daten)} Stellen, verlangt k_min {len(st1.daten) + 1}")
    finally:
        e1["k_min"] = k_min
    e1["probe_art"] = 1
    try:
        p.abgewiesen(lambda: a1.laden(b1), "Token mit Stichprobe v1", "Ladung: kein Token ueber eine Leitung mit Stichprobe v2")
    finally:
        e1["probe_art"] = 2
    e1["tot"] = True
    try:
        p.abgewiesen(laden(bl1, bw1, oe1), "Ladung eines toten Tokens", "Ladung: Token eingeloest oder tot")
    finally:
        e1["tot"] = False
    for nr in (2, True, 1.0):
        p.abgewiesen(lambda: a1.sender[0].oeffnung_nach_bindung(nr, kette), f"Oeffnung fuer Annahmestelle {nr!r}",
                     "Oeffnung: Stelle 0 oder 1")


def _t_einloesen(z: dict, p: _Pruefer):
    """Schritt 8: Vorlage ohne Netz, dann Einloesen auf der Kette."""
    rng, kette, K1, a1, b1, st1, bl1, bw1 = (z[k] for k in ("rng", "kette", "K1", "a1", "b1", "st1", "bl1", "bw1"))
    e1 = kette.token[K1]
    oe1 = a1.oeffnungen(b1)
    x1, sig1 = a1.inhaberin.vorlage(b1)
    p.soll(st1.pruefen(K1, x1) is True, "ehrliche Vorlage an der gewaehlten Stelle")
    # Eine Kasse, die stoert, kippt 10 % der Bits: Die Stelle (frisch geladen)
    # lehnt ab, und die Kette urteilt beim Offenlegen genauso (ein Fehlversuch).
    st1b = a1.laden(b1)
    gestoert = [xj ^ (rng.random() < 0.1) for xj in x1]
    p.soll(st1b.pruefen(K1, gestoert) is False, "Kasse, die stoert: die Stelle lehnt ab")
    salze1 = [s for _, s in oe1]
    p.abgewiesen(lambda: offenlegung(a1.sender, a1.ausgeber, neue_kette(), K1, [0], [1]), "Offenlegung vor der Ausgabe",
                 "Offenlegung: Token nicht ausgegeben")
    for name, j_ in (("-1", -1), ("n", e1["n"]), ("als Text", "0")):
        p.abgewiesen(lambda: offenlegung(a1.sender, a1.ausgeber, kette, K1, [j_], [1]), f"Offenlegung: Stelle {name}",
                     "Offenlegung: Stelle ausserhalb des Tokens")
    _, sig_g = a1.inhaberin.vorlage(b1, gestoert)
    off_g = offenlegung(a1.sender, a1.ausgeber, kette, K1, sorted(st1b.daten), [1])
    p.soll(einloesen(kette, K1, b1, f"s{b1}", gestoert, sig_g, st1b, salze1, off_g, 1900) is False and e1["fehl"] == 1
           and not e1["eingeloest"], "Kasse, die stoert: die Kette lehnt ab wie die Stelle")
    vorher = kette.konten[f"s{b1}"]
    off1 = offenlegung(a1.sender, a1.ausgeber, kette, K1, sorted(st1.daten), [1])
    p.soll(einloesen(kette, K1, b1, f"s{b1}", x1, sig1, st1, salze1, off1, 2000) is True and e1["eingeloest"]
           and kette.konten[f"s{b1}"] == vorher + 1000, "Einloesen ueber die Pulse der Leitung")
    # Ein zweites Geraet der Stelle (oder dieselbe nach einem Neustart, ohne
    # ihr gesehen) laedt den eingeloesten Token nicht mehr.
    p.abgewiesen(lambda: stelle_laden_pfade(b1, kette, K1, bl1, bw1, oe1), "Ladung nach dem Einloesen",
                 "Ladung: Token eingeloest oder tot")


def _t_doppelvorlage(z: dict, p: _Pruefer):
    """Doppelvorlage: die Inhaberin im Bund mit der Kasse, die den Kanal
    beherrscht. Sie sieht die Photonenzahl jedes Pulses. Aus Mehrphotonen-
    Pulsen behaelt sie zwei Photonen und misst je eines in jeder Basis, kennt
    also den Wert in beiden. Einzelphotonen misst sie in der Breidbart-Basis
    (in beiden Basen mit (1 + cos(45 Grad - theta)) / 2 richtig, theta die
    wahre Verkippung der Leitung) oder in einer
    zufaelligen Basis. Sie meldet alle Mehrphotonen-Pulse und fuellt je
    Abschnitt mit Einzelphotonen bis gamma des Registers auf: der groesste
    Anteil freier Stellen, den sie erreichen kann.
    Der Test zeigt die Mechanik an einem Lauf, keine Schranke. Die Schranke
    kommt aus der Pruefgroesse k = k_leitung (K_LEITUNG in wiesner_kette,
    exakt gerechnet mit wiesner_parameter.bedingt): Mit dem festen Anteil
    frei der Leitung besteht jede Faelscherin hoechstens mit 2^-40 an beiden
    Stellen. Die Zahl freier Stellen in der gezogenen Teilmenge schwankt aber;
    damit sind es hoechstens 2^-39,6 je Versuch (s3_versuch.py), und jeder
    Versuch kostet das Pfand (s_kette.s3_pfand)."""
    rng, kette, r, N, phys = z["rng"], z["kette"], z["r"], z["N"], z["phys"]
    K2 = "c2" * 32
    p0 = math.exp(-phys["mu"])
    p1 = phys["mu"] * p0
    photonen = {}
    for i in range(N):
        u = rng.random()
        if u >= p0:
            photonen[i] = 1 if u < p0 + p1 else 2
    multi = sorted(i for i, n_ in photonen.items() if n_ >= 2)
    einzel = [i for i, n_ in photonen.items() if n_ == 1]
    soll_zahl = -(-r["gamma_ppm"] * N // 10 ** 6)
    meldung = sorted(multi + rng.sample(einzel, soll_zahl - len(multi)))
    a2 = Ablauf(kette, K2, r["leitung"], N, 1, 1, r["tol"], rng, meldung=sk.s3_kodieren(meldung), zeit=5000)
    e2 = kette.token[K2]
    teil = e2["pulse"]
    z["frei2"] = frei2 = sum(1 for i in teil if photonen[i] >= 2) / len(teil)
    p.soll(_nahe(N, len(multi), 1 - p0 - p1) and frei2 <= r["frei_ppm"] / 1e6,
           f"freie Stellen im Token {frei2:.1%}, Register {r['frei_ppm'] / 1e6:.1%}")
    p_breidbart = (1 + math.cos(math.radians(45 - z["kipp"] / 2))) / 2
    wahr = [sender_von(a2.sender, i).puls(i) for i in teil]
    y = [rng.getrandbits(1) for _ in teil]
    zm = rng.getrandbits(1)
    bb = rng.getrandbits(1)
    kette.binden(K2, "anna", [yj ^ zm for yj in y])
    kette.waehlen(K2, "anna", bb ^ zm)
    st2 = [a2.laden(b) for b in (0, 1)]

    def vorlage(b: int, art: str) -> list[int]:
        """Ihre beste Antwort an Stelle b; geprueft wird dort Basis d ^ b ^ c."""
        x = []
        for j, i in enumerate(teil):
            basis, wert = wahr[j]
            geprueft = y[j] ^ b ^ bb
            if photonen[i] >= 2:
                x.append(wert if basis == geprueft else rng.getrandbits(1))
            elif art == "breidbart":
                x.append(wert ^ (rng.random() >= p_breidbart))
            else:
                x.append(wert if basis == y[j] else rng.getrandbits(1))
        return x

    for art in ("gezielt", "breidbart"):
        stellen = [StellePfade(b, K2, sorted(st2[b].daten), {j: u for j, (u, _) in st2[b].daten.items()},
                               {j: t for j, (_, t) in st2[b].daten.items()}, e2["tol"]) for b in (0, 1)]
        for s in stellen:
            s.abgleichen(kette)
        erg = [stellen[b].pruefen(K2, vorlage(b, art)) for b in (0, 1)]
        p.soll(not (erg[0] and erg[1]), f"Doppelvorlage ({art}): an beiden Stellen angenommen")
        if art == "gezielt":
            p.soll(erg[bb] is True and erg[1 - bb] is False, f"gezielt: nur die gewaehlte Stelle nimmt an ({erg})")
        else:
            p.soll(erg == [False, False], f"Breidbart: keine Stelle nimmt an ({erg})")


def _t_schwache_leitung(z: dict, p: _Pruefer):
    """Eine Kasse mit schwaecherer Leitung als gemessen: die Meldung reicht nicht."""
    rng, kette, r, N, phys = z["rng"], z["kette"], z["r"], z["N"], z["phys"]
    K3 = "c3" * 32
    kette.vormerken(K3, "aus", "anna", r["leitung"], N, bytes(32), 1000, 9000)
    try:
        schwach = Kasse(phys["mu"], 0.3, phys["T"], phys["e"], rng).messen(K3, N, lambda i: (i & 1, (i >> 1) & 1))
        i3 = Inhaberin("anna", kette.konto_schluessel["anna"], schwach, K3, N, rng)
        p.abgewiesen(lambda: i3.festlegen(kette, 0), "Festlegen vor der Ausgabe", "Inhaberin: Token nicht ausgegeben")
        p.soll(p.abgewiesen(lambda: kette.melden(K3, "anna", i3.meldung(), 9010), "Meldung unter gamma")
               .startswith(f"S3-Meldung: {len(schwach['messungen'])} Pulse, verlangt {r['gamma_ppm']} ppm"),
               "schwache Leitung: Meldung unter gamma")
        p.abgewiesen(lambda: Inhaberin("anna", b"", {**schwach, "k": "c1" * 32}, K3, N, rng), "Datei eines anderen Tokens",
                     "Inhaberin: Datei passt nicht zur Vormerkung")
        p.abgewiesen(lambda: Inhaberin("anna", b"", {**schwach, "n_puls": N + 1}, K3, N, rng), "Datei mit anderem N",
                     "Inhaberin: Datei passt nicht zur Vormerkung")
        p.abgewiesen(lambda: Inhaberin("anna", b"", {**schwach, "format": "aequitas-empfaenger-v2"}, K3, N, rng),
                     "Datei mit anderem Format", "Inhaberin: Datei passt nicht zur Vormerkung")
        p.abgewiesen(lambda: Inhaberin("anna", b"", {**schwach, "n_puls": float(N)}, K3, N, rng),
                     "n_puls als Gleitkommazahl", "Inhaberin: Datei passt nicht zur Vormerkung")
        p.soll(empfaenger_lesen(schwach, K3, N) == {q: (b, u) for q, b, u in schwach["messungen"]}, "Datei: ehrlich gelesen")
        felder = "Inhaberin: Datei mit genau format, k, n_puls, messungen"
        p.abgewiesen(lambda: empfaenger_lesen({**schwach, "geraet": "x"}, K3, N), "Datei mit zusaetzlichem Feld", felder)
        p.abgewiesen(lambda: empfaenger_lesen({q: w for q, w in schwach.items() if q != "format"}, K3, N),
                     "Datei ohne format", felder)
        p.abgewiesen(lambda: empfaenger_lesen([schwach], K3, N), "Datei als Liste", felder)
        form, folge = "Inhaberin: Messung [puls, basis, bit] aus ganzen Zahlen", \
            "Inhaberin: Pulse streng aufsteigend und unter n_puls, basis und bit 0 oder 1"
        for name, mess, grund in (("Messung mit zwei Werten", [[1, 0]], form), ("Bit als Wahrheitswert", [[1, 0, True]], form),
                                  ("Messung als Tupel", [(1, 0, 1)], form), ("Puls als Text", [["1", 0, 1]], form),
                                  ("Pulse absteigend", [[3, 0, 1], [1, 1, 0]], folge),
                                  ("Puls doppelt", [[1, 0, 1], [1, 1, 0]], folge), ("Puls negativ", [[-1, 0, 1]], folge),
                                  ("Puls nicht unter n_puls", [[N, 0, 1]], folge), ("Basis 2", [[1, 2, 1]], folge),
                                  ("Bit 2", [[1, 0, 2]], folge), ("Messungen keine Liste", "[]", "Inhaberin: messungen keine Liste"),
                                  ("Messungen als Unterklasse von list", _Liste([[1, 0, 1]]),
                                   "Inhaberin: messungen keine Liste")):
            p.abgewiesen(lambda: empfaenger_lesen({**schwach, "messungen": mess}, K3, N), f"Datei: {name}", grund)
        drei = {**schwach, "messungen": [[1, 0, 1], [2, 1, 0], [3, 0, 1]]}
        p.abgewiesen(lambda: empfaenger_lesen(drei, K3, N, messungen_max=2), "Datei mit zu vielen Messungen",
                     "Inhaberin: hoechstens 2 Messungen")
        p.soll(len(empfaenger_lesen(drei, K3, N, messungen_max=3)) == 3, "Datei: Messungen genau an der Grenze")
    finally:
        kette.frist(K3, 9000 + sk.S3_FRIST + 1)


def _t_ausgeber(z: dict, p: _Pruefer):
    """Das Ausgeber-Werkzeug: was er nicht annimmt."""
    rng = z["rng"]
    K = "c4" * 32
    au = Ausgeber("aus", K, 1001, 2)
    s1, s2 = (Sender(x, K, 1001, 2, 1, rng) for x in (1, 2))
    p.abgewiesen(lambda: au.wurzel(), "Wurzel ohne Blaetter", "Ausgeber: Blaetter eines Senders fehlen")
    for x_ in (True, 1.0):
        p.abgewiesen(lambda: au.blaetter_nehmen(x_, s1.blaetter()), f"Blaetter von Sender {x_!r}",
                     "Ausgeber: Sender keine ganze Zahl")
    for name, a_ in (("n_puls 1001.0", (1001.0, 2)), ("v True", (1001, True))):
        p.abgewiesen(lambda: Ausgeber("aus", K, *a_), f"Ausgeber mit {name}", "Ausgeber: n_puls und v ganze Zahlen")
    # Eigener Zufall: abgewiesen wird vor dem ersten Zug.
    for name, a_ in (("x True", (True, K, 1001, 2, 1)), ("n_puls 1001.0", (1, K, 1001.0, 2, 1)),
                     ("v 2.0", (1, K, 1001, 2.0, 1)), ("t True", (1, K, 1001, 2, True))):
        p.abgewiesen(lambda: Sender(*a_, random.Random(35)), f"Sender mit {name}", "Sender: x, n_puls, v und t ganze Zahlen")
    for b_ in (2, True, 1.0):
        p.abgewiesen(lambda: s1.probe_teil([], b_), f"Teil-Hash fuer Annahmestelle {b_!r}", "Teil-Hash: Stelle 0 oder 1")
    for x in (0, 3):
        p.abgewiesen(lambda: au.blaetter_nehmen(x, s1.blaetter()), f"Sender {x} bei v 2", "S3-Abschnitt: Form")
    p.abgewiesen(lambda: au.blaetter_nehmen(1, s1.blaetter()[:-1]), "ein Blatt zu wenig",
                 "Ausgeber: Blaetter von Sender 1 (Zahl oder Form)")
    p.abgewiesen(lambda: au.blaetter_nehmen(1, s2.blaetter()), "Blaetter des anderen Abschnitts (501 statt 500)",
                 "Ausgeber: Blaetter von Sender 1 (Zahl oder Form)")
    p.abgewiesen(lambda: au.blaetter_nehmen(1, s1.blaetter()[:-1] + ["x" * 32]), "Blatt mit fremdem Typ",
                 "Ausgeber: Blaetter von Sender 1 (Zahl oder Form)")
    p.abgewiesen(lambda: au.blaetter_nehmen(1, s1.blaetter()[:-1] + [_Bytes(32)]), "Blatt als Unterklasse von bytes",
                 "Ausgeber: Blaetter von Sender 1 (Zahl oder Form)")
    p.abgewiesen(lambda: au.blaetter_nehmen(1, tuple(s1.blaetter())), "Blaetter als Tupel",
                 "Ausgeber: Blaetter von Sender 1 (Zahl oder Form)")
    au.blaetter_nehmen(1, s1.blaetter())
    p.abgewiesen(lambda: au.blaetter_nehmen(1, s1.blaetter()), "Sender 1 zweimal", "Ausgeber: Blaetter von Sender 1 schon da")
    p.abgewiesen(lambda: au.wurzel(), "Wurzel ohne Sender 2", "Ausgeber: Blaetter eines Senders fehlen")
    au.blaetter_nehmen(2, s2.blaetter())
    p.soll(au.wurzel() == wk.merkle_wurzel(s1.blaetter() + s2.blaetter()), "Wurzel ueber beide Abschnitte der Reihe nach")
    p.abgewiesen(lambda: au.blaetter_nehmen(2, s2.blaetter()), "Blaetter nach der Wurzel", "Ausgeber: Blaetter von Sender 2 schon da")
    p.abgewiesen(lambda: au.blaetter_nehmen(3, s2.blaetter()), "Sender 3 nach der Wurzel", "S3-Abschnitt: Form")
    p.abgewiesen(lambda: au.token_beweis(neue_kette()), "Beweis vor der Ausgabe", "Ausgeber: Token nicht ausgegeben")
    # Eine Zahl mit 5001 Ziffern steht nicht in der Meldung; True und 0.0
    # liegen im Bereich und scheitern nur am Typ.
    for name, i_ in (("fremden Puls", s2.von), ("Puls 10^5000", 10 ** 5000), ("Puls True", True), ("Puls 0.0", 0.0)):
        p.abgewiesen(lambda: s1.wert(i_), f"Sender kennt {name} nicht", f"Sender 1: Puls nicht in seinem Abschnitt 0..{s1.bis - 1}")
    for name, xv in (("0", 0), ("3", 3), ("10^5000", 10 ** 5000), ("True", True), ("1.0", 1.0)):
        p.abgewiesen(lambda: s1.anteil(s1.von, xv), f"Anteil von Validator {name} bei v 2", "Sender 1: Validator nicht in 1..2")
    # Ein gezogener Anteil gilt nur fuer seinen Puls: True und 1.0 sind als
    # Schluessel gleich 1, scheitern aber am Typ. Eigener Zufall.
    s9 = Sender(1, K, 1001, 2, 1, random.Random(35))
    p.soll(s9.anteil(1, 1) == s9.anteil(1, 1), "Anteil einmal gezogen, danach fest")
    for i_ in (True, 1.0):
        p.abgewiesen(lambda: s9.anteil(i_, 1), f"Anteil fuer Puls {i_!r} nach Puls 1",
                     f"Sender 1: Puls nicht in seinem Abschnitt 0..{s9.bis - 1}")
    p.abgewiesen(lambda: Sender(1, K, 1001, 2, 3, rng), "Schwelle groesser als v", "Sender: Schwelle")
    p.abgewiesen(lambda: au.ausgeben(neue_kette(), [s1, s2], ["s0", "s1"], 1, 2, 10), "Ausgabe ohne Vormerkung",
                 "Ausgeber: Teilmenge nicht gezogen")


def _t_drei_sender(z: dict, p: _Pruefer):
    """Drei Sender, 2 von 3. Mechanik mit einer idealen Leitung (theta 0,
    frei 0, gamma 20 %), damit N klein bleibt: Abschnitte, Teil-Hashes je
    Sender, Anteile von zwei der drei Validatoren, ein luegender Sender."""
    rng, kette = z["rng"], z["kette"]
    kette.leitung("leitung-ideal", 0, 0, 200_000)
    K4 = "c5" * 32
    a4 = Ablauf(kette, K4, "leitung-ideal", 12_000, 3, 2, 2, rng, kasse=Kasse(0.2877, 1.0, 1.0, 0.0, rng), zeit=13_000,
                ausgeben=False)
    p.abgewiesen(lambda: a4.ausgeben(list(reversed(a4.sender))), "Ausgabe mit Sendern in falscher Reihenfolge",
                 "Ausgeber: Sender nicht 1..v dieses Tokens")
    p.abgewiesen(lambda: a4.ausgeben(a4.sender[:2]), "Ausgabe ohne Sender 3", "Ausgeber: Sender nicht 1..v dieses Tokens")
    fremd = Sender(3, "c6" * 32, 12_000, 3, 2, rng)
    p.abgewiesen(lambda: a4.ausgeben(a4.sender[:2] + [fremd]), "Sender eines anderen Tokens",
                 "Ausgeber: Sender nicht 1..v dieses Tokens")
    for name, s_ in (("Schwelle 1", Sender(3, K4, 12_000, 3, 1, random.Random(31))),
                     ("Schwelle 3", Sender(3, K4, 12_000, 3, 3, random.Random(33))),
                     ("v 4", Sender(3, K4, 12_000, 4, 2, random.Random(34)))):
        p.abgewiesen(lambda: a4.ausgeben(a4.sender[:2] + [s_]), f"Sender 3 mit {name}",
                     "Ausgeber: Sender nicht 1..v dieses Tokens")
    a4.ausgeben()
    e4 = kette.token[K4]
    p.soll(e4["n_val"] == 3 and e4["k_min"] == wk.k_leitung(2, 2, 3, 0, 0) and e4["n"] % 3 == 0 and e4["probe_art"] == 2,
           "drei Sender: n_val, k_min, gleich viele Stellen je Abschnitt, Stichprobe v2")
    b4 = rng.getrandbits(1)
    a4.inhaberin.festlegen(kette, b4)
    oe4 = a4.oeffnungen(b4)
    je = e4["n"] // 3
    p.soll(all(sorted(w) == a4.sender[x].stellen(e4["pulse"], b4) and all(x * je <= j < (x + 1) * je for j in w)
               for x, (w, _) in enumerate(oe4)), "jeder Sender oeffnet genau seine Stellen, in seinem Teil des Tokens")
    bl4, bw4 = a4.ausgeber.token_beweis(kette)
    w4, s4 = oe4[1]
    j4 = min(w4)
    p.abgewiesen(lambda: stelle_laden_pfade(b4, kette, K4, bl4, bw4, [oe4[0], ({**w4, j4: w4[j4] ^ 2}, s4), oe4[2]]),
                 "Sender 2 oeffnet einen falschen Wert", f"Ladung: Stelle {j4} passt nicht zu ihrem Blatt")
    p.abgewiesen(lambda: stelle_laden_pfade(b4, kette, K4, bl4, bw4, [oe4[0], oe4[2], oe4[1]]),
                 "Oeffnungen in falscher Reihenfolge der Sender",
                 f"Ladung: Stelle {min(oe4[2][0])} nicht im Abschnitt von Sender 2")
    p.abgewiesen(lambda: stelle_laden_pfade(b4, kette, K4, bl4, bw4, oe4[:2]), "ein Sender fehlt",
                 "Ladung: 2 Oeffnungen, verlangt 3")
    w0, s0 = oe4[0]
    p.abgewiesen(lambda: stelle_laden_pfade(b4, kette, K4, bl4, bw4, [({**w0, j4: w4[j4]}, s0), oe4[1], oe4[2]]),
                 "Stelle von zwei Sendern geoeffnet", f"Ladung: Stelle {j4} nicht im Abschnitt von Sender 1")
    # Verschoben statt doppelt: Die Vereinigung und damit die Bindung bleiben
    # gleich; abgewiesen wird die Zuordnung.
    ohne_j4 = {j: w for j, w in w4.items() if j != j4}
    p.abgewiesen(lambda: stelle_laden_pfade(b4, kette, K4, bl4, bw4, [({**w0, j4: w4[j4]}, s0), (ohne_j4, s4), oe4[2]]),
                 "Stelle von Sender 2 in die Oeffnung von Sender 1 verschoben",
                 f"Ladung: Stelle {j4} nicht im Abschnitt von Sender 1")
    p.abgewiesen(lambda: stelle_laden_pfade(b4, kette, K4, bl4, bw4, [(w0, s4), (w4, s0), oe4[2]]),
                 "Salze zweier Sender vertauscht", "Ladung: Stichprobe passt nicht zu ihrer Bindung")
    st4 = a4.laden(b4)
    x4, sig4 = a4.inhaberin.vorlage(b4)
    p.soll(st4.pruefen(K4, x4) is True, "drei Sender: ehrliche Vorlage")
    off4 = offenlegung(a4.sender, a4.ausgeber, kette, K4, sorted(st4.daten), [1, 3])
    p.soll(einloesen(kette, K4, b4, f"s{b4}", x4, sig4, st4, [s for _, s in oe4], off4, 15_000) is True,
           "drei Sender: Einloesen mit Anteilen von Validator 1 und 3")


def _t_regel(z: dict, p: _Pruefer):
    """Die Stelle urteilt nach der Regel des Offenlegens: mindestens
    wiesner_kette.MIN_TREFFER Treffer, Fehler hoechstens tol Prozent."""
    def urteil(treffer: int, falsch: int, tol: int):
        n = treffer
        s = StellePfade(0, "ab" * 32, list(range(n)), [0] * n, [0] * n, tol)
        s.stand["ab" * 32] = ([0] * n, 0)
        return s.pruefen("ab" * 32, [1] * falsch + [0] * (n - falsch))
    m = wk.MIN_TREFFER
    p.soll(urteil(m - 1, 0, 5) is None and urteil(m, 0, 5) is True, "Stelle: weniger als MIN_TREFFER Treffer")
    p.soll(urteil(20, 1, 5) is True and urteil(20, 2, 5) is False and urteil(20, 2, 10) is True,
           "Stelle: Fehler hoechstens tol Prozent der Treffer")


ABSCHNITTE = [("Baum", _t_baum), ("Leitung", _t_leitung), ("ein Sender", _t_ein_sender), ("Teil 2", _t_teil2),
              ("Einloesen", _t_einloesen), ("Doppelvorlage", _t_doppelvorlage), ("schwache Leitung", _t_schwache_leitung),
              ("Ausgeber", _t_ausgeber), ("drei Sender", _t_drei_sender), ("Regel der Stelle", _t_regel)]


def selbsttest() -> bool:
    """Fuehrt alle Abschnitte aus. Wirft ein Abschnitt eine Ausnahme, wird sie
    zur FEHLER-Zeile (Typ, Text, Ort), und die naechsten Abschnitte laufen
    weiter; einer, der auf ihm aufbaut, scheitert dann selbst. Jede FEHLER-
    Zeile macht den Test rot (Exit 1)."""
    fehler: list[str] = []
    p = _Pruefer(fehler)
    z: dict = {"rng": random.Random(20261207)}
    for name, abschnitt in ABSCHNITTE:
        try:
            abschnitt(z, p)
        except Exception as g:      # noqa: BLE001 -- jeder Absturz wird zur FEHLER-Zeile
            ort = traceback.extract_tb(g.__traceback__)[-1]
            fehler.append(f"{name}: Absturz {type(g).__name__}: {g} ({os.path.basename(ort.filename)}, {ort.name})")
    for f_ in fehler:
        print("FEHLER:", f_)
    if not fehler:
        r, N, e1 = z["r"], z["N"], z["kette"].token[z["K1"]]
        print(f"kasse: Leitung theta {r['theta_zehntel'] / 10:.1f} Grad, frei {r['frei_ppm'] / 1e4:.1f} %, "
              f"gamma {r['gamma_ppm'] / 1e4:.2f} %. Token ueber {N:,} Pulse, {len(z['a1'].datei['messungen']):,} gemeldet, "
              f"{e1['n']:,} Stellen, k {r['k']}. Die Stelle laedt {len(z['bl1']):,} Blaetter und {len(z['bw1']):,} Hashes "
              f"({(len(z['bl1']) + len(z['bw1'])) * 32 / 1e6:.1f} MB) statt {N:,} Blaetter ({N * 32 / 1e6:.1f} MB). "
              f"Faelscherin mit {z['frei2']:.1%} freien Stellen: an der zweiten Stelle abgelehnt.")
    print("kasse: Selbsttest", "bestanden" if not fehler else "NICHT bestanden")
    return not fehler


if __name__ == "__main__":
    if "--selbsttest" in sys.argv:
        sys.exit(0 if selbsttest() else 1)
    print(__doc__)
    sys.exit(2)
