"""Weg C: Leitung pruefen (UEBERGANG.md 10, Schritt A5; WEG_C.md C5)

Rechnet aus den Rohdaten eines Labors die Werte, die das Register der
Leitungen braucht (theta, frei, gamma), und ob die Kette Token ueber diese
Leitung annaehme. Jede Groesse ist vorsichtig geschaetzt: Was einem
Faelscher hilft, wird nach oben geschaetzt; was eine echte Note durchkommen
laesst, nach unten.

  theta  Verkippung, obere Schranke, aus der Tomographie der vier
         Senderzustaende. Je Paar verschiedener Basen eine untere Schranke
         des Spurabstands D; der Ueberlapp ist dann hoechstens sqrt(1 - D^2)
         (Fuchs und van de Graaf, gilt auch fuer gemischte Zustaende), und
         O(theta) = cos(45 Grad - theta) wie wiesner_parameter.ueberlapp.
  mu     mittlere Photonenzahl je Puls am Ausgang des Senders, obere
         Schranke, aus der Kalibrierung (Leistung, Daempfung, Wellenlaenge,
         Pulsrate, je mit Unsicherheit).
  gamma  Anteil der gemessenen Pulse, untere Schranke aus den Testlaeufen.
         Ins Register kommen davon 95 % (wie ANALYSE.md 5c: gamma_det =
         0,95 P_det), damit eine echte Meldung genug Pulse hat.
  e      Fehlerrate bei gleicher Basis, obere Schranke aus den Testlaeufen.
         Sie waehlt die Toleranz: Eine echte Note faellt hoechstens mit
         10^-6 durch.
  frei   Anteil der Mehrphotonen-Pulse unter den gemeldeten, wie
         s3_geraet.frei_anteil (Chernoff, gilt fuer jede Pulszahl), mit
         gamma des Registers und bei der Pulszahl, bei der dieser Anteil
         am groessten ist (entscheiden).
  k      Pruefgroesse der Kette, wk.k_leitung(tol, t, v, theta, frei).

Die Schaetzungen aus den Daten (theta, e, gamma) halten zusammen mit
mindestens 1 - 3 * 10^-9. frei haelt fuer jeden einzelnen Token mit
mindestens 1 - 5 * 10^-10; der Anteil schwankt von Token zu Token.

Die Testlaeufe nutzen eine Folge aus einer Saat (sender_wert): Basis und
Wert jedes Pulses folgen aus SHA-256, so wie im Betrieb die Validatoren
Basen und Werte vorgeben und das Geraet sie nur umsetzt (ANALYSE.md 5c).
Die Messungen haben die Form von aequitas-empfaenger-v1 (WEG_C.md C3).

Abgelehnt (fail-closed) wird eine Leitung auch, wenn ein Test anschlaegt,
etwa eine Erkennungsrate, die vom gesendeten Zustand abhaengt (Seitenkanal
ueber die Intensitaet, Test mit 4,5 sigma), oder eine Kalibrierung, nach der
weniger Photonen ankaemen, als gemessen wurden. Alle Gruende stehen in
MESSPROTOKOLL.md.

Ehrlich: Das Werkzeug prueft nur, was aus diesen Daten folgt. Kents
Annahmen an das Geraet (keine Seitenkanaele ueber Wellenlaenge, Zeitpunkt
und Phase, ANALYSE.md 5c), eine Poisson-Quelle mit zufaelliger Phase,
unabhaengige Messungen, die Lage der vier Zustaende wie im Modell der Kette
und keinen Unterschied der Erkennungsrate unter der Schwelle des Tests
belegt das Labor gesondert (MESSPROTOKOLL.md).

Grenzen fuer eine fremde Datei: hoechstens 32 MiB, vor dem Parsen hoechstens
3 Mio. Klammern und Anfuehrungszeichen zusammen. Gemessen mit CPython 3.13:
Speicher hoechstens etwa 650 MiB (die groesste gueltige Datei braucht etwa
450 MiB), Rechenzeit linear in den Pulsen, hoechstens etwa 35 s (32 Laeufe
mit je 2^26 Pulsen).

Aufruf:  python3 -I leitung_pruefen.py MESSUNG.json         Bericht
         python3 -I leitung_pruefen.py MESSUNG.json --json  dasselbe als JSON
         Exit 0 = angenommen (1 von 1), 1 = abgelehnt, 2 = Eingabe abgewiesen,
         3 = Fehler im Werkzeug (nichts angenommen)
         python3 -I leitung_pruefen.py --selbsttest
"""
from __future__ import annotations

import contextlib
import copy
import hashlib
import importlib.util
import io
import json
import math
import os
import random
import re
import stat
import sys
import tempfile
import threading


def _laden(name: str):
    spec = importlib.util.spec_from_file_location(name, os.path.join(os.path.dirname(os.path.abspath(__file__)), name + ".py"))
    m = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(m)
    return m


wk = _laden("wiesner_kette")
wp = _laden("wiesner_parameter")
s3g = _laden("s3_geraet")

FORMAT = "aequitas-leitungstest-v1"
DOM_FOLGE = b"aequitas-leitungstest-v1|folge|"
DATEI_MAX = 32 << 20            # Bytes, vor dem Parsen geprueft
STRUKTUR_MAX = 3_000_000        # [, { und " zusammen, vor dem Parsen gezaehlt (Speicher)
LAEUFE_MAX = 32
N_PULS_MAX = 1 << 26            # wie s_kette.N_PULS_MAX
MESSUNGEN_MAX = 1_000_000       # je Lauf, wie aequitas-empfaenger-v1
ZAEHLER_MAX = 10 ** 12          # je Einstellung der Tomographie
EPS_THETA = 1e-9                # so selten liegt theta ueber der Schranke
EPS_MESS = 1e-9                 # ebenso fuer e und gamma
D_EHRLICH = 0.05                # Register: gamma = 95 % der unteren Schranke
SIGMA_SEITE = 4.5               # Seitenkanal-Test je Paar von Zustaenden
BASEN_ABSTAND_MIN = 0.8         # Spurabstand in einer Basis: Fehler hoechstens 10 %
ZIEL_EHRLICH = s3g.ZIEL_EHRLICH
H_PLANCK = 6.62607015e-34
C_LICHT = 299_792_458.0
LEITUNG_NAME = re.compile(r"leitung-[a-z0-9-]{1,48}")
SAAT = re.compile(r"[0-9a-f]{64}")


class Abgewiesen(ValueError):
    """Die Eingabe hat nicht die erwartete Form."""


# ---------------------------------------------------------------- Folge aus der Saat
def _block(saat: bytes, j: int) -> int:
    return int.from_bytes(hashlib.sha256(DOM_FOLGE + saat + j.to_bytes(8, "big")).digest(), "big")


def sender_wert(saat: bytes, i: int, cache: dict | None = None) -> tuple[int, int]:
    """Basis und Wert von Puls i: Bit 255 - 2m und Bit 254 - 2m des Blocks
    i // 128, m = i % 128 (Block j = SHA-256(DOM_FOLGE | saat | j))."""
    j, m = divmod(i, 128)
    x = None if cache is None else cache.get(j)
    if x is None:
        x = _block(saat, j)
        if cache is not None:
            cache[j] = x
    return (x >> (255 - 2 * m)) & 1, (x >> (254 - 2 * m)) & 1


_BASEN = int("10" * 128, 2)     # Bit 255, 253, ...: die Basis jedes Pulses


def zustaende_zaehlen(saat: bytes, n_puls: int) -> list[int]:
    """Wie oft jeder Zustand gesendet wurde, Index 2 * Basis + Wert."""
    z = [0, 0, 0, 0]
    for j in range((n_puls + 127) // 128):
        rest = min(128, n_puls - 128 * j)
        maske = _BASEN & (((1 << (2 * rest)) - 1) << (256 - 2 * rest))
        x = _block(saat, j)
        b, u = x & maske, (x << 1) & maske
        b1, u1, bu = b.bit_count(), u.bit_count(), (b & u).bit_count()
        z[0] += rest - b1 - u1 + bu
        z[1] += u1 - bu
        z[2] += b1 - bu
        z[3] += bu
    return z


# ---------------------------------------------------------------- Schranken
def _kl(p: float, q: float) -> float:
    """Kullback-Leibler-Abstand zweier Bernoulli-Verteilungen."""
    if (q <= 0 and p > 0) or (q >= 1 and p < 1):
        return math.inf
    t = 0.0
    if p > 0:
        t += p * math.log(p / q)
    if p < 1:
        t += (1 - p) * math.log((1 - p) / (1 - q))
    return t


def obere_grenze(k: int, n: int, eps: float) -> float:
    """Obere Schranke fuer p aus k Treffern in n Versuchen. Liegt p darueber,
    kommen so wenige Treffer hoechstens mit eps vor (Chernoff:
    P(X <= k) <= exp(-n KL(k/n, p)) fuer p > k/n). Bei k = 0 genau
    Clopper-Pearson."""
    p = k / n
    if p >= 1:
        return 1.0
    ziel = math.log(1 / eps) / n
    lo, hi = p, 1.0
    for _ in range(200):
        mid = (lo + hi) / 2
        if mid <= lo or mid >= hi:
            break
        if _kl(p, mid) > ziel:
            hi = mid
        else:
            lo = mid
    return hi


def untere_grenze(k: int, n: int, eps: float) -> float:
    return 1.0 - obere_grenze(n - k, n, eps)


def bloch_intervalle(tomo: list[dict], eps: float = EPS_THETA) -> dict:
    """Je Zustand (Basis, Wert) und Achse ein Intervall der Bloch-Komponente.
    Alle 24 einseitigen Schranken (je eps / 24) halten zusammen mit 1 - eps."""
    e1 = eps / 24
    iv = {}
    for z in tomo:
        achsen = []
        for a in ("x", "y", "z"):
            plus, minus = z[a]
            n = plus + minus
            achsen.append((2 * untere_grenze(plus, n, e1) - 1, 2 * obere_grenze(plus, n, e1) - 1))
        iv[(z["basis"], z["bit"])] = achsen
    return iv


def _abstand_min(a: list, b: list) -> float:
    """Untere Schranke des Spurabstands D = |r_a - r_b| / 2 zweier Zustaende:
    je Achse der kleinste Abstand ihrer Intervalle."""
    d2 = sum(max(0.0, al - bh, bl - ah) ** 2 for (al, ah), (bl, bh) in zip(a, b))
    return min(1.0, math.sqrt(d2) / 2)


def theta_aus_tomographie(tomo: list[dict], eps: float = EPS_THETA) -> float:
    """Obere Schranke der Verkippung in Grad. Je Paar verschiedener Basen ist
    der Ueberlapp hoechstens sqrt(1 - D^2) (Fuchs und van de Graaf, auch fuer
    gemischte Zustaende); theta = 45 Grad - arccos(groesster Ueberlapp).
    Die Kette rechnet lambda(theta) fuer zwei Basen mit je zwei orthogonalen
    Zustaenden, symmetrisch verkippt. Dass vier Zustaende, die davon
    abweichen, einem Faelscher nicht mehr helfen, zeigt diese Schranke nicht
    (MESSPROTOKOLL.md, Was das Labor gesondert belegt)."""
    iv = bloch_intervalle(tomo, eps)
    o_max = max(math.sqrt(1 - _abstand_min(iv[(0, u)], iv[(1, w)]) ** 2) for u in (0, 1) for w in (0, 1))
    return max(0.0, 45.0 - math.degrees(math.acos(min(1.0, o_max))))


def basen_abstand(tomo: list[dict], eps: float = EPS_THETA) -> float:
    """Kleinster Spurabstand (untere Schranke) der beiden Zustaende einer
    Basis. Ist er klein, sind die Zustaende falsch beschriftet oder eine
    echte Note haette mehr Fehler, als eine Toleranz der Kette zulaesst;
    theta waere dann nicht verlaesslich."""
    iv = bloch_intervalle(tomo, eps)
    return min(_abstand_min(iv[(b, 0)], iv[(b, 1)]) for b in (0, 1))


def mu_aus_kalibrierung(k: dict, rate_hz: float) -> float:
    """Obere Schranke von mu: Leistung vor dem Abschwaecher nach oben,
    Daempfung bis zum Ausgang des Senders nach unten."""
    leistung = k["leistung_w"] * (1 + k["leistung_unsicher"])
    daempfung = k["daempfung_db"] - k["daempfung_unsicher_db"]
    photonen = leistung * k["wellenlaenge_nm"] * 1e-9 / (H_PLANCK * C_LICHT) / rate_hz
    return photonen * 10 ** (-daempfung / 10)


# ---------------------------------------------------------------- Lesen
def _paare(paare: list) -> dict:
    d = {}
    for k, v in paare:
        if k in d:
            raise Abgewiesen("Schluessel doppelt")
        d[k] = v
    return d


def _konstante(_name: str):
    raise Abgewiesen("NaN und Infinity sind nicht erlaubt")


def _felder(d, namen: set, was: str) -> dict:
    if type(d) is not dict or set(d) != namen:
        raise Abgewiesen(f"{was}: genau die Felder {', '.join(sorted(namen))}")
    return d


def _ganz(x, lo: int, hi: int, was: str) -> int:
    if type(x) is not int or not lo <= x <= hi:
        raise Abgewiesen(f"{was}: ganze Zahl von {lo} bis {hi}")
    return x


def _zahl(x, lo: float, hi: float, was: str) -> float:
    """Eine Zahl im Bereich, als float. Eine ganze Zahl, die als float
    ueberliefe (mehr als etwa 308 Stellen), ist ebenfalls abgewiesen."""
    if type(x) not in (int, float):
        raise Abgewiesen(f"{was}: Zahl von {lo} bis {hi}")
    try:
        f = float(x)
    except OverflowError:
        raise Abgewiesen(f"{was}: Zahl von {lo} bis {hi}") from None
    if not math.isfinite(f) or not lo <= f <= hi:
        raise Abgewiesen(f"{was}: Zahl von {lo} bis {hi}")
    return f


def lesen(roh: bytes, datei_max: int = DATEI_MAX, messungen_max: int = MESSUNGEN_MAX,
          struktur_max: int = STRUKTUR_MAX) -> dict:
    """Liest eine Messung streng: Groesse vor dem Parsen, genau diese Felder,
    keine doppelten Schluessel, kein NaN, Grenzen fuer jede Zahl und Liste.

    Vor dem Parsen zaehlt es die Zeichen [, { und ", denn jede Liste, jedes
    Objekt und jede Zeichenkette kostet als Python-Objekt ein Vielfaches ihrer
    Bytes. Eine gueltige Datei bleibt unter STRUKTUR_MAX: Am meisten Messungen
    passen hinein, wenn jeder der 32 Laeufe die Pulse 0, 1, 2, ... misst; das
    sind knapp 2,83 Mio. (Selbsttest)."""
    if len(roh) > datei_max:
        raise Abgewiesen("Datei zu gross")
    if roh.count(b"[") + roh.count(b"{") + roh.count(b'"') > struktur_max:
        raise Abgewiesen("zu viele Listen, Objekte und Zeichenketten")
    try:
        d = json.loads(roh.decode("utf-8"), object_pairs_hook=_paare, parse_constant=_konstante)
    except Abgewiesen:
        raise
    except (UnicodeDecodeError, ValueError, RecursionError):
        raise Abgewiesen("kein JSON in UTF-8") from None
    _felder(d, {"format", "leitung", "rate_hz", "kalibrierung", "tomographie", "laeufe"}, "Messung")
    if d["format"] != FORMAT:
        raise Abgewiesen(f"format: erwartet {FORMAT}")
    if type(d["leitung"]) is not str or not LEITUNG_NAME.fullmatch(d["leitung"]):
        raise Abgewiesen("leitung: leitung- und 1 bis 48 Zeichen aus a-z, 0-9, -")
    _zahl(d["rate_hz"], 1e3, 1e10, "rate_hz")
    k = _felder(d["kalibrierung"], {"leistung_w", "leistung_unsicher", "daempfung_db", "daempfung_unsicher_db",
                                    "wellenlaenge_nm"}, "kalibrierung")
    _zahl(k["leistung_w"], 1e-15, 1.0, "leistung_w")
    _zahl(k["leistung_unsicher"], 0.0, 0.5, "leistung_unsicher")
    _zahl(k["daempfung_db"], 0.0, 200.0, "daempfung_db")
    _zahl(k["daempfung_unsicher_db"], 0.0, 10.0, "daempfung_unsicher_db")
    _zahl(k["wellenlaenge_nm"], 200.0, 2000.0, "wellenlaenge_nm")
    tomo = d["tomographie"]
    if type(tomo) is not list or len(tomo) != 4:
        raise Abgewiesen("tomographie: genau vier Zustaende")
    gesehen = set()
    for z in tomo:
        _felder(z, {"basis", "bit", "x", "y", "z"}, "tomographie")
        s = (_ganz(z["basis"], 0, 1, "basis"), _ganz(z["bit"], 0, 1, "bit"))
        if s in gesehen:
            raise Abgewiesen("tomographie: Zustand doppelt")
        gesehen.add(s)
        for a in ("x", "y", "z"):
            w = z[a]
            if type(w) is not list or len(w) != 2:
                raise Abgewiesen(f"tomographie {a}: [plus, minus]")
            if _ganz(w[0], 0, ZAEHLER_MAX, "Zaehlung") + _ganz(w[1], 0, ZAEHLER_MAX, "Zaehlung") == 0:
                raise Abgewiesen("tomographie: Einstellung ohne Zaehlung")
    laeufe = d["laeufe"]
    if type(laeufe) is not list or not 1 <= len(laeufe) <= LAEUFE_MAX:
        raise Abgewiesen(f"laeufe: 1 bis {LAEUFE_MAX}")
    saaten = set()
    for lauf in laeufe:
        _felder(lauf, {"saat", "n_puls", "messungen"}, "lauf")
        if type(lauf["saat"]) is not str or not SAAT.fullmatch(lauf["saat"]):
            raise Abgewiesen("saat: 64 Hex-Zeichen, klein")
        if lauf["saat"] in saaten:
            raise Abgewiesen("saat doppelt")
        saaten.add(lauf["saat"])
        n = _ganz(lauf["n_puls"], 1, N_PULS_MAX, "n_puls")
        mess = lauf["messungen"]
        if type(mess) is not list or len(mess) > messungen_max:
            raise Abgewiesen(f"messungen: hoechstens {messungen_max} je Lauf")
        vorher = -1
        for e in mess:
            if type(e) is not list or len(e) != 3:
                raise Abgewiesen("messung: [puls, basis, bit]")
            p, b, u = e
            if type(p) is not int or not vorher < p < n:
                raise Abgewiesen("messung: Pulse aufsteigend, verschieden, unter n_puls")
            if type(b) is not int or type(u) is not int or b not in (0, 1) or u not in (0, 1):
                raise Abgewiesen("messung: basis und bit 0 oder 1")
            vorher = p
    return d


def datei_lesen(pfad: str) -> bytes:
    """Nur eine gewoehnliche Datei, hoechstens DATEI_MAX + 1 Bytes (lesen()
    weist mehr ab). O_NONBLOCK: Eine FIFO am Pfad laesst das Oeffnen nicht
    warten; sie wird dann als keine gewoehnliche Datei abgewiesen."""
    try:
        fd = os.open(pfad, os.O_RDONLY | getattr(os, "O_NONBLOCK", 0))
    except OSError:
        raise Abgewiesen("Datei nicht lesbar") from None
    try:
        if not stat.S_ISREG(os.fstat(fd).st_mode):
            raise Abgewiesen("keine gewoehnliche Datei")
        with os.fdopen(fd, "rb") as f:
            fd = -1                     # f schliesst die Datei
            return f.read(DATEI_MAX + 1)
    except OSError:
        raise Abgewiesen("Datei nicht lesbar") from None
    finally:
        if fd >= 0:
            os.close(fd)


# ---------------------------------------------------------------- Rechnen
def k_min_stufe(theta_zehntel: int) -> int:
    """Kleinste Pruefgroesse, die die Kette bei dieser Verkippung verlangt
    (jede Toleranz, jeder Anteil): Jeder Token ueber die Leitung hat
    mindestens zweimal so viele gemeldete Pulse."""
    st = wk.theta_stufe(theta_zehntel)
    return min(x for zeile in wk.K_LEITUNG[st].values() for x in zeile if x > 0)


def waehle(e: float, theta_zehntel: int, frei_ppm: int, t: int, v: int):
    """Die kleinste Toleranz ueber e, fuer die die Kette eine Pruefgroesse
    hat, 2k <= N_MAX und eine echte Note hoechstens mit ZIEL_EHRLICH
    durchfaellt (dieselbe Regel wie s3_geraet.vorgabe). None, wenn keine."""
    for tol in wk.TOLERANZEN:
        if tol <= e * 100:
            continue
        k = wk.k_leitung(tol, t, v, theta_zehntel, frei_ppm)
        if k == 0 or 2 * k > wk.N_MAX:
            continue
        f = s3g.ehrlich_faellt(k, e, tol)
        if f <= ZIEL_EHRLICH:
            return k, tol, f
    return None


def entscheiden(e_max: float, theta: float, g_min: float, mu_max: float, rate_hz: float, t: int = 1, v: int = 1) -> dict:
    """Werte fuer das Register und ob die Kette Token ueber die Leitung annaehme."""
    theta_z = math.ceil(theta * 10)
    if theta_z > wk.THETA_ZEHNTEL_MAX:
        return {"ok": False, "grund": f"Verkippung {theta:.2f} Grad, erlaubt bis 10"}
    gamma_ppm = math.floor(g_min * (1 - D_EHRLICH) * 1e6)
    if gamma_ppm < 1:
        return {"ok": False, "grund": "zu wenige Pulse kommen an"}
    g_reg = gamma_ppm / 1e6
    # Die Kette verlangt, dass ein Token mindestens gamma_ppm seiner n Pulse
    # meldet und mindestens 2 k_min. Der Anteil der Mehrphotonen-Pulse unter
    # den gemeldeten ist bei n_klein = 2 k_min / gamma am groessten: Bei
    # weniger Pulsen sind trotzdem 2 k_min gemeldet, und die Schranke fuer die
    # Zahl der Mehrphotonen-Pulse (nu n) waechst mit n; bei mehr Pulsen faellt
    # ihr Anteil nu (wp.anteil_oben).
    n_klein = 2 * k_min_stufe(theta_z) / g_reg
    frei = s3g.frei_anteil(mu_max, g_reg, n_klein)
    frei_ppm = math.ceil(frei * 1e6)
    aus = {"theta_zehntel": theta_z, "gamma_ppm": gamma_ppm, "frei": frei, "frei_ppm": frei_ppm}
    if frei_ppm > wk.FREI_PPM_MAX:
        return {**aus, "ok": False, "grund": f"Mehrphotonen-Anteil {frei:.1%} ueber 25 %"}
    w = waehle(e_max, theta_z, frei_ppm, t, v)
    if w is None:
        return {**aus, "ok": False, "grund": "keine Toleranz mit sicherer Pruefgroesse und 2k <= 16.384"}
    k, tol, faellt = w
    # Pulse je Token: 2k gemeldete Pulse bei gamma des Registers, und so
    # viele, dass jeder der v Abschnitte einer echten Meldung hoechstens mit
    # ZIEL_EHRLICH unter gamma des Registers faellt (Chernoff, gamma >= g_min).
    n_ehrlich = math.ceil(2 * v * math.log(v / ZIEL_EHRLICH) / (D_EHRLICH ** 2 * g_min))
    n_puls = max(math.ceil(2 * k / g_reg), n_ehrlich)
    if n_puls > N_PULS_MAX or math.ceil(g_reg * n_puls) + v > s3g.MELDUNG_MAX:
        return {**aus, "ok": False, "grund": "zu viele Pulse je Token"}
    return {**aus, "ok": True, "tol": tol, "k": k, "ehrlich_faellt": faellt, "n_puls": n_puls,
            "sekunden": n_puls / rate_hz}


def auswerten(d: dict) -> dict:
    """Schaetzt alle Groessen aus einer mit lesen() geprueften Messung und
    entscheidet fuer einen Sender und fuer die Absprachen aus s3_geraet."""
    je_n, je_d = [0] * 4, [0] * 4
    gleich = fehler = 0
    for lauf in d["laeufe"]:
        saat = bytes.fromhex(lauf["saat"])
        for s, z in enumerate(zustaende_zaehlen(saat, lauf["n_puls"])):
            je_n[s] += z
        cache: dict = {}
        for p, b, u in lauf["messungen"]:
            sb, su = sender_wert(saat, p, cache)
            je_d[2 * sb + su] += 1
            if b == sb:
                gleich += 1
                fehler += u != su
    n_ges, erkannt = sum(je_n), sum(je_d)
    r = {"leitung": d["leitung"], "pulse": n_ges, "erkannt": erkannt, "gleiche_basis": gleich, "fehler": fehler}
    if gleich == 0:
        return {**r, "ok": False, "grund": "keine Messung mit gleicher Basis"}
    g = erkannt / n_ges
    for a in range(4):
        for b in range(a + 1, 4):
            if je_n[a] == 0 or je_n[b] == 0:
                return {**r, "ok": False, "grund": "ein Zustand wurde nie gesendet"}
            abstand = abs(je_d[a] / je_n[a] - je_d[b] / je_n[b])
            if abstand > SIGMA_SEITE * math.sqrt(g * (1 - g) * (1 / je_n[a] + 1 / je_n[b])):
                return {**r, "ok": False, "grund": "Erkennungsrate haengt vom gesendeten Zustand ab (Seitenkanal)"}
    if basen_abstand(d["tomographie"]) < BASEN_ABSTAND_MIN:
        return {**r, "ok": False, "grund": "Tomographie: die Zustaende einer Basis sind kaum unterscheidbar "
                                           "(falsch beschriftet oder Fehler ueber 10 %)"}
    e_max = obere_grenze(fehler, gleich, EPS_MESS)
    g_min = untere_grenze(erkannt, n_ges, EPS_MESS)
    theta = theta_aus_tomographie(d["tomographie"])
    mu_max = mu_aus_kalibrierung(d["kalibrierung"], d["rate_hz"])
    r.update(e=fehler / gleich, e_max=e_max, gamma=g, gamma_min=g_min, theta=theta, mu_max=mu_max)
    if g_min > 1 - math.exp(-mu_max):
        return {**r, "ok": False, "grund": "Kalibrierung passt nicht: mehr Pulse gemessen, als mit diesem mu ankommen koennen"}
    r["absprache"] = {f"{t} von {v}": entscheiden(e_max, theta, g_min, mu_max, d["rate_hz"], t, v) for t, v in s3g.ABSPRACHE}
    return {**r, **r["absprache"]["1 von 1"]}


def bericht(r: dict) -> str:
    z = [f"Leitung {r['leitung']}: {r['pulse']:,} Pulse in den Testläufen, {r['erkannt']:,} gemessen, "
         f"{r['gleiche_basis']:,} mit gleicher Basis, davon {r['fehler']:,} falsch."]
    if "e_max" in r:
        z.append(f"Fehler {r['e']:.3%} (höchstens {r['e_max']:.3%}), gemessen {r['gamma']:.4%} der Pulse "
                 f"(mindestens {r['gamma_min']:.4%}), Verkippung höchstens {r['theta']:.2f}°, mu höchstens {r['mu_max']:.4f}.")
    if "gamma_ppm" in r:
        z.append(f"Register: theta {r['theta_zehntel']} Zehntelgrad, frei {r['frei_ppm']} ppm ({r['frei']:.1%}), "
                 f"gamma {r['gamma_ppm']} ppm.")
    if r["ok"]:
        z.append(f"ANGENOMMEN (rechnerisch, 1 von 1): Toleranz {r['tol']} %, k {r['k']}, {r['n_puls']:,} Pulse je Token "
                 f"({r['sekunden']:.2f} s), eine echte Note fällt höchstens mit {r['ehrlich_faellt']:.1e} durch.")
        z.append("Mehrere Sender: " + ", ".join(f"{name}: k {a['k']}" if a["ok"] else f"{name}: nein"
                                                 for name, a in r["absprache"].items()) + ".")
        z.append("Kents Annahmen an das Gerät (Seitenkanäle) belegt das Labor gesondert (MESSPROTOKOLL.md).")
    else:
        z.append(f"ABGELEHNT: {r['grund']}.")
    return "\n".join(z)


def main(argv: list[str]) -> int:
    if "--selbsttest" in argv:
        return 0 if selbsttest() else 1
    pfade = [a for a in argv[1:] if a != "--json"]
    if len(pfade) != 1 or pfade[0].startswith("--"):
        print("Aufruf: python3 -I leitung_pruefen.py MESSUNG.json [--json] | --selbsttest", file=sys.stderr)
        return 2
    try:
        r = auswerten(lesen(datei_lesen(pfade[0])))
        text = json.dumps(r, ensure_ascii=False, sort_keys=True) if "--json" in argv else bericht(r)
    except Abgewiesen as f:
        print(f"Eingabe abgewiesen: {f}", file=sys.stderr)
        return 2
    except Exception as f:          # noqa: BLE001 -- Rueckhalt: ein Fehler ergibt nie Exit 0
        print(f"Fehler im Werkzeug ({type(f).__name__}), nichts angenommen.", file=sys.stderr)
        return 3
    print(text)
    return 0 if r["ok"] else 1


# ---------------------------------------------------------------- Selbsttest
def simulieren(rng: random.Random, mu: float = 0.05, eta: float = 0.5, T: float = 0.9, e: float = 0.02,
               kipp: float = 0.5, reinheit: float = 0.998, laeufe: int = 3, n_puls: int = 1 << 22,
               tomo_n: int = 4_000_000, mu_basis1: float | None = None) -> dict:
    """Ein Labor im Rechner: Poisson-Quelle, Verlust eta * T, Fehler e bei
    gleicher Basis. Basis 0 ist +-z, Basis 1 ist +-x, um kipp Grad (auf der
    Bloch-Kugel) zur z-Achse gekippt; die wahre Verkippung ist kipp / 2.
    mu_basis1: anderes mu fuer Basis 1 (Seitenkanal)."""
    rate, lam_nm, daempfung = 1e6, 850.0, 60.0
    leistung = mu * rate * H_PLANCK * C_LICHT / (lam_nm * 1e-9) * 10 ** (daempfung / 10)
    kal = {"leistung_w": leistung, "leistung_unsicher": 0.03, "daempfung_db": daempfung,
           "daempfung_unsicher_db": 0.3, "wellenlaenge_nm": lam_nm}
    kr = math.radians(kipp)
    bloch = {(0, 0): (0.0, 0.0, 1.0), (0, 1): (0.0, 0.0, -1.0),
             (1, 0): (math.cos(kr), 0.0, math.sin(kr)), (1, 1): (-math.cos(kr), 0.0, -math.sin(kr))}
    tomo = []
    for (b, u), vek in bloch.items():
        eintrag = {"basis": b, "bit": u}
        for a, c in zip(("x", "y", "z"), vek):
            plus = rng.binomialvariate(tomo_n, (1 + reinheit * c) / 2)
            eintrag[a] = [plus, tomo_n - plus]
        tomo.append(eintrag)
    g0 = 1 - math.exp(-mu * eta * T)
    g1 = g0 if mu_basis1 is None else 1 - math.exp(-mu_basis1 * eta * T)
    gmax = max(g0, g1)
    liste = []
    for _ in range(laeufe):
        saat = rng.randbytes(32)
        cache: dict = {}
        mess = []
        for p in sorted(rng.sample(range(n_puls), rng.binomialvariate(n_puls, gmax))):
            sb, su = sender_wert(saat, p, cache)
            if rng.random() * gmax >= (g1 if sb else g0):
                continue
            rb = rng.getrandbits(1)
            mess.append([p, rb, (su ^ (rng.random() < e)) if rb == sb else rng.getrandbits(1)])
        liste.append({"saat": saat.hex(), "n_puls": n_puls, "messungen": mess})
    return {"format": FORMAT, "leitung": "leitung-labor-test", "rate_hz": rate, "kalibrierung": kal,
            "tomographie": tomo, "laeufe": liste}


def _tomo_exakt(kipp: float, reinheit: float, n: int) -> list[dict]:
    kr = math.radians(kipp)
    bloch = {(0, 0): (0.0, 0.0, 1.0), (0, 1): (0.0, 0.0, -1.0),
             (1, 0): (math.cos(kr), 0.0, math.sin(kr)), (1, 1): (-math.cos(kr), 0.0, -math.sin(kr))}
    aus = []
    for (b, u), vek in bloch.items():
        eintrag = {"basis": b, "bit": u}
        for a, c in zip(("x", "y", "z"), vek):
            plus = round(n * (1 + reinheit * c) / 2)
            eintrag[a] = [plus, n - plus]
        aus.append(eintrag)
    return aus


def selbsttest() -> bool:
    """Fuehrt alle Pruefungen aus. Bricht eine mit einer Ausnahme ab, stehen
    die Fehler davor trotzdem in der Ausgabe; die Ausnahme geht weiter
    (Exit ungleich 0)."""
    fehler: list[str] = []
    try:
        _pruefungen(fehler)
    finally:
        for f_ in fehler:
            print("FEHLER:", f_)
    print("leitung_pruefen: Selbsttest", "bestanden" if not fehler else "NICHT bestanden")
    return not fehler


def _pruefungen(fehler: list[str]) -> None:
    def soll(b: bool, text: str):
        if not b:
            fehler.append(text)

    def sicher(f) -> dict:
        """f() oder, wenn f eine Ausnahme wirft, eine Ablehnung mit dem Absturz
        als Grund: Der Test ist dann rot und laeuft weiter."""
        try:
            return f()
        except Exception as f_:     # noqa: BLE001 -- jeder Absturz wird zum Grund
            return {"ok": False, "grund": f"Absturz: {type(f_).__name__}: {f_}"}

    rng = random.Random(20261206)

    # 1. Folge aus der Saat: Zaehlung je Block gleich der Zaehlung je Puls,
    #    auch im angebrochenen letzten Block; ausgeglichen.
    saat = bytes(range(32))
    for n in (1, 2, 127, 128, 129, 1000):
        z = [0] * 4
        for i in range(n):
            b, u = sender_wert(saat, i)
            z[2 * b + u] += 1
        soll(zustaende_zaehlen(saat, n) == z, f"Zaehlung je Block bei {n} Pulsen")
    z = zustaende_zaehlen(saat, 1 << 20)
    soll(all(abs(x - (1 << 18)) <= 4.5 * math.sqrt((1 << 20) * 3 / 16) for x in z), f"Folge ausgeglichen: {z}")
    zwischen: dict = {}
    soll(all(sender_wert(saat, i) == sender_wert(saat, i, zwischen) for i in range(300)), "mit und ohne Zwischenspeicher gleich")

    # 2. Schranken: bei 0 und n Treffern genau Clopper-Pearson; sie decken p.
    for n in (10, 1000, 10 ** 6):
        soll(math.isclose(obere_grenze(0, n, 1e-9), 1 - 1e-9 ** (1 / n), rel_tol=1e-9), f"obere Schranke bei 0 von {n}")
        soll(math.isclose(untere_grenze(n, n, 1e-9), 1e-9 ** (1 / n), rel_tol=1e-9), f"untere Schranke bei {n} von {n}")
    soll(untere_grenze(300, 1000, 1e-9) < 0.3 < obere_grenze(300, 1000, 1e-9), "Schranken um k/n")
    daneben = sum(1 for _ in range(2000)
                  if not untere_grenze(x := rng.binomialvariate(1000, 0.3), 1000, 0.01) <= 0.3 <= obere_grenze(x, 1000, 0.01))
    soll(daneben <= 40, f"Schranken decken p: {daneben} von 2000 daneben")

    # 3. theta: reine Zustaende und genaue Zaehlung ergeben kipp / 2; gemischte
    #    Zustaende und wenige Zaehlungen ergeben mehr, nie weniger.
    t_rein = theta_aus_tomographie(_tomo_exakt(4.0, 1.0, 10 ** 12))
    soll(abs(t_rein - 2.0) < 0.01, f"theta reiner Zustaende {t_rein:.4f}, erwartet 2")
    soll(abs(wp.ueberlapp(t_rein) - math.cos(math.radians(43))) < 2e-4, "theta passt zu O(theta) der Kette")
    soll(abs(theta_aus_tomographie(_tomo_exakt(0.0, 1.0, 10 ** 12))) < 0.01, "ideale Zustaende: theta 0")
    soll(theta_aus_tomographie(_tomo_exakt(4.0, 0.98, 10 ** 12)) > t_rein + 0.1, "gemischte Zustaende: vorsichtiger")
    soll(theta_aus_tomographie(_tomo_exakt(4.0, 1.0, 10 ** 5)) > t_rein + 0.5, "wenige Zaehlungen: vorsichtiger")
    t_mio = theta_aus_tomographie(_tomo_exakt(4.0, 1.0, 10 ** 6))
    soll(abs(t_mio - 2.397) < 1e-3, f"Festwert: theta bei 10^6 Zaehlungen {t_mio:.4f}, erwartet 2,397")
    soll(theta_aus_tomographie(_tomo_exakt(-4.0, 1.0, 10 ** 12)) > 1.99, "Kippung zur anderen Seite zaehlt auch")
    soll(basen_abstand(_tomo_exakt(4.0, 1.0, 10 ** 12)) > 0.999, "Zustaende einer Basis gegenueber")
    soll(basen_abstand(_tomo_exakt(4.0, 0.7, 10 ** 12)) < BASEN_ABSTAND_MIN, "stark gemischt: kaum unterscheidbar")
    for b in (0, 1):            # je Basis: beide Zustaende gleich, die andere Basis gut
        x_ = _tomo_exakt(4.0, 1.0, 10 ** 12)
        x_[2 * b + 1] = {**x_[2 * b], "bit": 1}
        soll(basen_abstand(x_) < BASEN_ABSTAND_MIN, f"Basis {b} mit zwei gleichen Zustaenden: kaum unterscheidbar")

    # 4. mu: ohne Unsicherheit genau, mit Unsicherheit groesser.
    kal = {"leistung_w": 0.05 * 1e6 * H_PLANCK * C_LICHT / 850e-9 * 1e6, "leistung_unsicher": 0.0,
           "daempfung_db": 60.0, "daempfung_unsicher_db": 0.0, "wellenlaenge_nm": 850.0}
    soll(math.isclose(mu_aus_kalibrierung(kal, 1e6), 0.05, rel_tol=1e-9), "mu aus der Kalibrierung")
    soll(mu_aus_kalibrierung({**kal, "leistung_unsicher": 0.03, "daempfung_unsicher_db": 0.3}, 1e6) > 0.05 * 1.03 * 1.07,
         "mu mit Unsicherheit nach oben")

    # 5. Dieselbe Regel wie s3_geraet.vorgabe.
    for args in ((0.10, 0.50, 0.90, 0.020, 2.0), (0.05, 0.50, 0.90, 0.020, 2.0), (0.10, 0.40, 0.80, 0.040, 5.0)):
        g = s3g.vorgabe(*args, 1e6)
        w = waehle(g["e"], math.ceil(g["theta"] * 10 - 1e-9), math.ceil(g["frei"] * 1e6), 1, 1) if g["ok"] else None
        soll(g["ok"] and w is not None and w[:2] == (g["k"], g["tol"]), f"Regel wie s3_geraet.vorgabe bei {args}")

    # 5b. Festwerte: kleinste Pruefgroesse je Stufe und Entscheidungen mit allen
    #     Feldern, mit Werten, die zusammenpassen (gamma <= 1 - e^-mu). Von Hand:
    #     theta 0,41 Grad gibt 5 Zehntel (aufgerundet; Stufe mit k_min 624),
    #     gamma 0,95 * 0,05 = 47.500 ppm. frei bei mu 0,1: p2 = 1 - 1,1 e^-0,1,
    #     n = 2 * 624 / 0,0475, p2 n = 122,9, delta = sqrt(3 L / 122,9) = 0,723
    #     (L = ln(2 / 10^-9)), frei = p2 (1 + delta) / 0,0475 = 169.714 ppm
    #     (aufgerundet). Bei mu 0,006 und gamma 0,005 ist p2 n nur 4,2, delta
    #     ueber 1,8 (wp.anteil_oben, zweite Form). n_puls = 2 v ln(v / 10^-6) /
    #     (0,05^2 gamma): 221.049 bei gamma 0,05 und v = 1; 2.210.482 und
    #     12.339.959 bei gamma 0,005 und v = 1, 5. Dazu die Grenzen fuer die
    #     Pulse je Token (Meldung hoechstens MELDUNG_MAX) und fuer gamma.
    soll([k_min_stufe(z) for z in (0, 6, 20, 21, 100)] == [552, 624, 624, 768, 1184], "kleinste Pruefgroesse je Stufe")
    felder = ("ok", "theta_zehntel", "gamma_ppm", "frei_ppm", "tol", "k", "n_puls")
    for args, werte in (((0.01, 0.41, 0.05, 0.1, 1e6, 1, 1), (True, 5, 47500, 169714, 4, 1600, 221049)),
                        ((0.01, 0.0, 0.005, 0.006, 1e6, 1, 1), (True, 0, 4750, 21338, 4, 960, 2210482)),
                        ((0.01, 0.0, 0.005, 0.006, 1e6, 3, 5), (True, 0, 4750, 21338, 3, 2144, 12339959))):
        ent = sicher(lambda: entscheiden(*args))
        soll(tuple(ent.get(f_) for f_ in felder) == werte, f"Festwert: Entscheidung {args}: {ent}")
    soll(sicher(lambda: entscheiden(0.01, 0.41, 0.05, 0.1, 1e6, 3, 5)).get("grund")
         == "keine Toleranz mit sicherer Pruefgroesse und 2k <= 16.384", "3 von 5 bei frei 17 %: keine Toleranz")
    soll(sicher(lambda: entscheiden(0.01, 0.41, 0.05, 0.1, 1e6, 1, 7)).get("grund") == "zu viele Pulse je Token",
         "Pulse je Token begrenzt")
    soll(sicher(lambda: entscheiden(0.01, 0.41, 1e-6, 0.01, 1e6)).get("grund") == "zu wenige Pulse kommen an",
         "gamma unter 1 ppm")

    # 5c. frei haelt gegen den exakten Binomialschwanz, auch wo p2 n klein ist
    #     (delta > 1). Die Form exp(-delta^2 mu / 3) allein laege dort zu tief.
    for e_, th_, g_, mu_ in ((0.01, 0.41, 0.05, 0.1), (0.01, 0.0, 0.005, 0.006), (0.01, 2.0, 0.002, 0.003),
                             (0.02, 0.0, 0.0015, 0.0016)):
        ent = sicher(lambda: entscheiden(e_, th_, g_, mu_, 1e6))
        if "frei" not in ent:
            soll(False, f"frei bei mu {mu_}: {ent}")
            continue
        g_reg = ent["gamma_ppm"] / 1e6
        n_k = 2 * k_min_stufe(ent["theta_zehntel"]) / g_reg
        p2 = wp.p_mehrphoton(mu_)
        soll(wp.binom_schwanz(math.ceil(n_k), p2, math.ceil(ent["frei"] * g_reg * n_k)) <= s3g.ZIEL_MARGE / 2,
             f"frei haelt nicht gegen den exakten Schwanz bei mu {mu_}, gamma {g_}")
    # Gegenprobe mit festen Werten, denen der letzten Runde: mu 0,0016, gamma
    # 0,0015 (im Register 0,95 * 0,0015 = 1425 ppm), Stufe 0 mit k_min 552.
    # Dort ist p2 n = 0,99. Die Form exp(-delta^2 mu / 3) allein gaebe m = 9,
    # und P(X >= 9) liegt ueber ziel / 2; frei_anteil haelt an derselben Stelle.
    p2_g, g_g = wp.p_mehrphoton(0.0016), 1425e-6
    n_g = 2 * 552 / g_g
    alt = p2_g * (1 + math.sqrt(3 * math.log(2.000001 / s3g.ZIEL_MARGE) / (p2_g * n_g)))
    soll(wp.binom_schwanz(math.ceil(n_g), p2_g, math.ceil(alt * n_g)) > s3g.ZIEL_MARGE / 2,
         "Gegenprobe: die Form exp(-delta^2 mu / 3) allein waere hier zu tief")
    soll(wp.binom_schwanz(math.ceil(n_g), p2_g, math.ceil(s3g.frei_anteil(0.0016, g_g, n_g) * g_g * n_g))
         <= s3g.ZIEL_MARGE / 2, "Gegenprobe: frei_anteil haelt an derselben Stelle")

    # 6. Eine gute Leitung im Rechner: angenommen, jede Groesse vorsichtig.
    d = simulieren(rng)
    roh = json.dumps(d).encode()
    r = sicher(lambda: auswerten(lesen(roh)))
    g_wahr = 1 - math.exp(-0.05 * 0.5 * 0.9)
    soll(r["ok"], f"gute Leitung angenommen ({r.get('grund')})")
    if r["ok"]:
        soll(r["e_max"] >= 0.02 and r["gamma_min"] <= g_wahr and r["theta"] >= 0.25 and r["mu_max"] >= 0.05,
             "Schaetzungen vorsichtig gegen die Wahrheit")
        soll(r["gamma_ppm"] <= 0.95 * g_wahr * 1e6, "gamma im Register unter 95 % der Wahrheit")
        soll(r["e_max"] >= r["e"] + 3 * math.sqrt(r["e"] * (1 - r["e"]) / r["gleiche_basis"]),
             "e_max mehr als 3 sigma ueber dem Messwert")
        soll(r["gamma_min"] <= r["gamma"] - 3 * math.sqrt(r["gamma"] * (1 - r["gamma"]) / r["pulse"]),
             "gamma_min mehr als 3 sigma unter dem Messwert")
        soll(r["theta_zehntel"] >= r["theta"] * 10, "theta im Register nicht kleiner als die Schranke")
        g_reg = r["gamma_ppm"] / 1e6
        soll(r["frei_ppm"] == math.ceil(s3g.frei_anteil(r["mu_max"], g_reg, 2 * k_min_stufe(r["theta_zehntel"]) / g_reg) * 1e6),
             "frei mit gamma des Registers und der kleinsten Pulszahl")
        soll(r["frei"] >= s3g.frei_anteil(0.05, g_wahr, 2 * r["k"] / g_wahr), "frei vorsichtiger als mit den wahren Werten")
        soll(r["k"] == wk.k_leitung(r["tol"], 1, 1, r["theta_zehntel"], r["frei_ppm"]), "k aus der Tabelle der Kette")
        soll(r["n_puls"] * g_reg >= 2 * r["k"] and r["ehrlich_faellt"] <= ZIEL_EHRLICH, "genug Pulse, echte Note faellt selten")
        try:
            _laden("s_kette").KetteS3().leitung(r["leitung"], r["theta_zehntel"], r["frei_ppm"], r["gamma_ppm"])
        except Exception as f_:   # noqa: BLE001 -- jede Abweisung ist hier ein Fehler
            soll(False, f"Register nimmt die Werte nicht an: {f_}")
        mehr = r["absprache"]["3 von 5"]
        soll(not mehr["ok"] or mehr["k"] >= r["k"], "Absprache senkt k nicht")
    soll(r["ok"] and bericht(r).count("ANGENOMMEN") == 1, "Bericht nennt das Ergebnis")

    # 7. Angriffe und schlechte Leitungen, je mit ihrem Grund.
    def mit(aendern) -> dict:
        x = copy.deepcopy(d)
        aendern(x)
        return sicher(lambda: auswerten(lesen(json.dumps(x).encode())))

    def grund(x: dict) -> str:
        return "" if x["ok"] else x["grund"]

    soll("Verkippung" in grund(mit(lambda x: x.update(tomographie=_tomo_exakt(22.0, 1.0, 10 ** 9)))), "Verkippung 11 Grad")
    def vertauscht(x: dict):      # (0, 1) und (1, 0) vertauscht beschriftet: theta saehe kleiner aus
        x["tomographie"] = _tomo_exakt(12.0, 1.0, 10 ** 9)
        for z in x["tomographie"]:
            if (z["basis"], z["bit"]) in ((0, 1), (1, 0)):
                z["basis"], z["bit"] = z["bit"], z["basis"]

    falsch = copy.deepcopy(d)
    vertauscht(falsch)
    soll(theta_aus_tomographie(falsch["tomographie"]) < 6.0 - 1, "vertauschte Beschriftung saehe weniger verkippt aus")
    soll("kaum unterscheidbar" in grund(mit(vertauscht)), "vertauschte Beschriftung abgewiesen")
    soll("Mehrphotonen" in grund(mit(lambda x: x["kalibrierung"].update(leistung_w=x["kalibrierung"]["leistung_w"] * 10))),
         "zu viel Licht: frei ueber 25 %")
    soll("Kalibrierung" in grund(mit(lambda x: x["kalibrierung"].update(leistung_w=x["kalibrierung"]["leistung_w"] / 10))),
         "mu zu klein angegeben")

    def kippen(x: dict):          # jede zehnte Messung bei gleicher Basis falsch
        for lauf in x["laeufe"]:
            s = bytes.fromhex(lauf["saat"])
            for i, m in enumerate(lauf["messungen"]):
                if i % 10 == 0 and m[1] == sender_wert(s, m[0])[0]:
                    m[2] ^= 1

    soll("keine Toleranz" in grund(mit(kippen)), "Fehler 12 %: keine sichere Toleranz")
    soll("keine Toleranz" in grund(mit(lambda x: [lauf.update(saat=rng.randbytes(32).hex()) for lauf in x["laeufe"]])),
         "fremde Folge gemessen")
    seite = sicher(lambda: auswerten(lesen(json.dumps(simulieren(rng, laeufe=1, mu_basis1=0.0575)).encode())))
    soll("Seitenkanal" in grund(seite), "Basis 1 mit 15 % mehr Licht: Seitenkanal")
    soll("Seitenkanal" not in grund(r), "gute Leitung ohne Seitenkanal-Verdacht")
    soll(grund(mit(lambda x: [lauf.update(messungen=[]) for lauf in x["laeufe"]])) == "keine Messung mit gleicher Basis",
         "nichts gemessen")
    b0, u0 = sender_wert(bytes.fromhex("ab" * 32), 0)
    soll(grund(mit(lambda x: x.update(laeufe=[{"saat": "ab" * 32, "n_puls": 1, "messungen": [[0, b0, u0]]}])))
         == "ein Zustand wurde nie gesendet", "ein Puls: drei Zustaende nie gesendet")

    # 8. Missbrauch der Eingabe: alles abgewiesen, nichts gerechnet.
    klein = {"format": FORMAT, "leitung": "leitung-a", "rate_hz": 1e6, "kalibrierung": d["kalibrierung"],
             "tomographie": d["tomographie"], "laeufe": [{"saat": "ab" * 32, "n_puls": 10, "messungen": [[1, 0, 1], [3, 1, 0]]}]}
    gut = json.dumps(klein).encode()
    soll(sicher(lambda: lesen(gut)) == klein, "kleine Messung gelesen")

    def ab(roh_: bytes, **kw) -> str:
        """Der Grund der Abweisung, leer, wenn lesen() die Eingabe annimmt.
        Jede andere Ausnahme ist ein Fehler: Der Test ist dann rot und laeuft
        weiter."""
        try:
            lesen(roh_, **kw)
        except Abgewiesen as f_:
            return str(f_) or "?"
        except Exception as f_:     # noqa: BLE001 -- lesen() darf nur abweisen
            soll(False, f"lesen() stuerzt ab statt abzuweisen: {type(f_).__name__}: {f_}")
            return f"Absturz: {type(f_).__name__}"
        return ""

    def ab_d(aendern) -> str:
        x = copy.deepcopy(klein)
        aendern(x)
        return ab(json.dumps(x).encode())

    soll(ab(gut, datei_max=len(gut) - 1) == "Datei zu gross", "Datei zu gross")
    soll(not ab(gut, datei_max=len(gut)), "Datei genau an der Grenze")
    struktur = gut.count(b"[") + gut.count(b"{") + gut.count(b'"')
    soll(not ab(gut, struktur_max=struktur), "Klammern und Anfuehrungszeichen genau an der Grenze")
    soll(ab(gut, struktur_max=struktur - 1) == "zu viele Listen, Objekte und Zeichenketten", "eins zu viel")
    soll(ab(b"[" + b"[]," * STRUKTUR_MAX + b"[]]") == "zu viele Listen, Objekte und Zeichenketten",
         "Datei voller leerer Listen: vor dem Parsen abgewiesen")
    soll(ab(b"[" + b'"",' * (STRUKTUR_MAX // 2) + b'""]') == "zu viele Listen, Objekte und Zeichenketten",
         "Datei voller Zeichenketten: vor dem Parsen abgewiesen")
    # Keine gueltige Datei erreicht STRUKTUR_MAX: Am meisten Messungen passen in
    # DATEI_MAX, wenn jeder Lauf die Pulse 0, 1, 2, ... misst ("[p,b,u]," sind
    # 7 Bytes und die Stellen von p). Dazu je Lauf zwei Klammern, die vier
    # Zustaende der Tomographie mit 16, der Rest mit 4 und hoechstens 322
    # Anfuehrungszeichen (6 + 2 Schluessel und Werte oben, 5 in der
    # Kalibrierung, 4 * 5 in der Tomographie, 4 je Lauf).
    je_lauf, m_lauf = 0, 0
    while LAEUFE_MAX * (je_lauf + 7 + len(str(m_lauf))) <= DATEI_MAX:
        je_lauf += 7 + len(str(m_lauf))
        m_lauf += 1
    soll(2_800_000 < LAEUFE_MAX * m_lauf < 2_830_000, f"hoechstens {LAEUFE_MAX * m_lauf} Messungen in einer Datei")
    soll(LAEUFE_MAX * (m_lauf + 2) + 16 + 4 + 2 * (8 + 5 + 4 * 5 + 4 * LAEUFE_MAX) < STRUKTUR_MAX,
         "eine gueltige Datei bleibt unter STRUKTUR_MAX")
    soll(ab(b"\xff" + gut), "kein UTF-8")
    soll(ab(gut[:-1]), "abgeschnitten")
    soll(ab(b"[" * 100_000 + b"]" * 100_000), "zu tief verschachtelt")
    soll("NaN" in ab(gut.replace(b'"rate_hz": 1000000.0', b'"rate_hz": NaN')), "NaN")
    soll("Infinity" in ab(gut.replace(b'"rate_hz": 1000000.0', b'"rate_hz": -Infinity')), "-Infinity")
    soll(ab(gut.replace(b'"rate_hz": 1000000.0', b'"rate_hz": 1e400')), "Zahl unendlich")
    soll(ab(gut.replace(b'"leitung": "leitung-a"', b'"leitung": "leitung-a", "leitung": "leitung-b"')), "Schluessel doppelt")
    soll(ab(gut.replace(b'"n_puls": 10', b'"n_puls": ' + b"9" * 5000)), "Zahl mit 5000 Stellen")
    soll(ab(gut.replace(b'"rate_hz": 1000000.0', b'"rate_hz": 1' + b"0" * 400)) == "rate_hz: Zahl von 1000.0 bis 10000000000.0",
         "ganze Zahl mit 401 Stellen: abgewiesen, kein Absturz")
    soll(ab_d(lambda x: x["kalibrierung"].update(leistung_w=10 ** 400)) == "leistung_w: Zahl von 1e-15 bis 1.0",
         "ganze Zahl 10^400 in der Kalibrierung")
    soll(not ab_d(lambda x: x.update(rate_hz=1000)) and not ab_d(lambda x: x.update(rate_hz=10 ** 10)),
         "rate_hz an beiden Enden des Bereichs")
    soll(ab_d(lambda x: x.update(format="aequitas-leitungstest-v2")), "fremdes Format")
    soll(ab_d(lambda x: x.update(extra=1)), "Feld zu viel")
    soll(ab_d(lambda x: x.pop("kalibrierung")), "Feld fehlt")
    soll(ab_d(lambda x: x.update(leitung="satz-a")), "Name ohne leitung-")
    soll(ab_d(lambda x: x.update(leitung="leitung-A\n")), "Name mit Grossbuchstabe und Zeilenende")
    soll(ab_d(lambda x: x.update(leitung="leitung-a\n")), "Name mit Zeilenende")
    soll(ab_d(lambda x: x.update(rate_hz=True)), "Wahrheitswert statt Zahl")
    soll(ab_d(lambda x: x["kalibrierung"].update(daempfung_db=True)), "Wahrheitswert, wo 1 im Bereich laege")
    soll(ab_d(lambda x: x["kalibrierung"].update(leistung_unsicher=-0.1)), "negative Unsicherheit")
    soll(ab_d(lambda x: x["kalibrierung"].update(daempfung_unsicher_db=11)), "Unsicherheit zu gross")
    soll(ab_d(lambda x: x["tomographie"].pop()), "drei Zustaende")
    soll(ab_d(lambda x: x["tomographie"][1].update(basis=0, bit=0)), "Zustand doppelt")
    soll(ab_d(lambda x: x["tomographie"][0].update(basis=2)), "Tomographie mit Basis 2")
    soll(ab_d(lambda x: x["tomographie"][0].update(x=[0, 0])), "Einstellung ohne Zaehlung")
    soll(ab_d(lambda x: x["tomographie"][0].update(x=[1.5, 2])), "Zaehlung keine ganze Zahl")
    soll(ab_d(lambda x: x["tomographie"][0].update(x=[True, 2])), "Zaehlung als Wahrheitswert")
    soll(ab_d(lambda x: x["tomographie"][0].update(x=[ZAEHLER_MAX + 1, 0])), "Zaehlung zu gross")
    soll(not ab_d(lambda x: x["tomographie"][0].update(x=[ZAEHLER_MAX, ZAEHLER_MAX])), "Zaehlung genau an der Grenze")
    soll(ab_d(lambda x: x.update(laeufe=[])), "kein Lauf")
    soll(ab_d(lambda x: x.update(laeufe=x["laeufe"] * 2)), "Saat doppelt")

    def viele(n: int):
        return lambda x: x.update(laeufe=[{**x["laeufe"][0], "saat": f"{i:064x}"} for i in range(n)])

    soll(not ab_d(viele(LAEUFE_MAX)), f"{LAEUFE_MAX} Laeufe erlaubt")
    soll(ab_d(viele(LAEUFE_MAX + 1)), "zu viele Laeufe")
    soll(ab_d(lambda x: x["laeufe"][0].update(saat="AB" * 32)), "Saat gross geschrieben")
    soll(ab_d(lambda x: x["laeufe"][0].update(saat="ab" * 31)), "Saat zu kurz")
    soll(ab_d(lambda x: x["laeufe"][0].update(saat="ab" * 32 + "c")), "Saat zu lang")
    soll(ab_d(lambda x: x["laeufe"][0].update(n_puls=N_PULS_MAX + 1)), "zu viele Pulse")
    soll(not ab_d(lambda x: x["laeufe"][0].update(n_puls=N_PULS_MAX)), "Pulse genau an der Grenze")
    soll(ab_d(lambda x: x["laeufe"][0].update(n_puls=0)), "keine Pulse")
    soll(ab_d(lambda x: x["laeufe"][0].update(messungen=[[3, 0, 1], [1, 1, 0]])), "Pulse absteigend")
    soll(ab_d(lambda x: x["laeufe"][0].update(messungen=[[1, 0, 1], [1, 1, 0]])), "Puls doppelt")
    soll(ab_d(lambda x: x["laeufe"][0].update(messungen=[[10, 0, 1]])), "Puls nicht unter n_puls")
    soll(ab_d(lambda x: x["laeufe"][0].update(messungen=[[-1, 0, 1]])), "Puls negativ")
    soll(ab_d(lambda x: x["laeufe"][0].update(messungen=[[1, 2, 1]])), "Basis 2")
    soll(ab_d(lambda x: x["laeufe"][0].update(messungen=[[1, 0, True]])), "Bit als Wahrheitswert")
    soll(ab_d(lambda x: x["laeufe"][0].update(messungen=[[1, 0]])), "Messung mit zwei Werten")
    soll(ab(json.dumps({**klein, "laeufe": [{**klein["laeufe"][0], "messungen": [[1, 0, 1], [2, 0, 1], [3, 0, 1]]}]}).encode(),
            messungen_max=2) == "messungen: hoechstens 2 je Lauf", "zu viele Messungen")
    soll(not ab(gut, messungen_max=2), "Messungen genau an der Grenze")

    # 9. Aufruf: Exit 0 angenommen, 1 abgelehnt, 2 abgewiesen, 3 Fehler im Werkzeug.
    with tempfile.TemporaryDirectory() as ordner:
        def lauf(inhalt: bytes | None, *zusatz: str) -> int:
            pfad = os.path.join(ordner, "m.json")
            if inhalt is not None:
                with open(pfad, "wb") as f:
                    f.write(inhalt)
            with contextlib.redirect_stdout(io.StringIO()), contextlib.redirect_stderr(io.StringIO()):
                try:
                    return main(["leitung_pruefen.py", pfad if inhalt is not None else ordner, *zusatz])
                except Exception as f_:     # noqa: BLE001 -- main gibt immer einen Exit-Code
                    soll(False, f"main wirft {type(f_).__name__} statt eines Exit-Codes")
                    return -1

        soll(lauf(roh) == 0, "Aufruf: gute Leitung, Exit 0")
        soll(lauf(roh, "--json") == 0, "Aufruf mit --json, Exit 0")
        abgelehnt = copy.deepcopy(d)
        abgelehnt["kalibrierung"]["leistung_w"] *= 10
        soll(lauf(json.dumps(abgelehnt).encode()) == 1, "Aufruf: abgelehnt, Exit 1")
        soll(lauf(b"{") == 2, "Aufruf: kein JSON, Exit 2")
        soll(lauf(roh.replace(b'"rate_hz": 1000000.0', b'"rate_hz": 1' + b"0" * 400)) == 2,
             "Aufruf: ganze Zahl mit 401 Stellen, Exit 2")
        echt = auswerten

        def kaputt(_d):
            raise RuntimeError("Probe")

        globals()["auswerten"] = kaputt
        try:
            soll(lauf(roh) == 3, "Aufruf: Fehler im Werkzeug, Exit 3 (nie 0)")
        finally:
            globals()["auswerten"] = echt
        soll(lauf(None) == 2, "Aufruf: Verzeichnis, Exit 2")

        def grund_datei(pfad: str) -> str:
            try:
                datei_lesen(pfad)
            except Abgewiesen as f_:
                return str(f_)
            return ""

        soll(grund_datei(ordner) == "keine gewoehnliche Datei", "Verzeichnis: keine gewoehnliche Datei")
        soll(grund_datei(os.path.join(ordner, "fehlt.json")) == "Datei nicht lesbar", "fehlende Datei")
        if hasattr(os, "mkfifo"):
            fifo = os.path.join(ordner, "fifo")
            os.mkfifo(fifo)
            ergebnis: list = []
            th = threading.Thread(target=lambda: ergebnis.append(grund_datei(fifo)), daemon=True)
            th.start()
            th.join(5)
            gewartet = th.is_alive()
            if gewartet:                # haengt im Oeffnen: die Schreibseite oeffnen, damit es weitergeht
                os.close(os.open(fifo, os.O_WRONLY | os.O_NONBLOCK))
                th.join(5)
            soll(not gewartet and ergebnis == ["keine gewoehnliche Datei"], f"FIFO: ohne Warten abgewiesen ({ergebnis})")
        gross = os.path.join(ordner, "gross.json")
        with open(gross, "wb") as f:
            f.truncate(DATEI_MAX + 10)
        soll(len(datei_lesen(gross)) == DATEI_MAX + 1, "hoechstens DATEI_MAX + 1 Bytes gelesen")
        gut_pfad = os.path.join(ordner, "gut.json")
        with open(gut_pfad, "wb") as f:
            f.write(roh)
        with contextlib.redirect_stdout(io.StringIO()), contextlib.redirect_stderr(io.StringIO()):
            soll(main(["leitung_pruefen.py"]) == 2 and main(["leitung_pruefen.py", gut_pfad, gut_pfad]) == 2
                 and main(["leitung_pruefen.py", "--x"]) == 2, "Aufruf ohne genau eine Datei: Exit 2")


if __name__ == "__main__":
    sys.exit(main(sys.argv))
