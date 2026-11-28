"""MPC-Abgleich gegen Doppel-Identitaeten: drei Betreiber, keiner sieht ein ganzes Iris-Merkmal.

Forschungsprototyp (kein Teil der Kette). Aufgedeckt wird am Ende NUR je gespeichertem
Merkmal ein Bit "Treffer ja/nein" -- kein Abstand, kein Merkmal, kein Bild.

Sicherheitsmodell (ehrlich):
  - 3 Betreiber, **ehrliche Mehrheit**: Ein einzelner Betreiber lernt nichts; zwei, die
    zusammenarbeiten, koennen ein Merkmal rekonstruieren (wie bei Worldcoins MPC-Abgleich).
  - **semi-honest**: Betreiber halten sich ans Protokoll; aktives Betruegen wird nicht erkannt.
  - **Vorbereitung durch einen Dealer** (Zufallsmasken, Beaver-Tripel), der nicht mit einem
    Betreiber zusammenarbeitet. In einer Produktversion erzeugen die Betreiber das gemeinsam.

Rechnung (Idee wie Worldcoin/TACEO, arXiv 2405.04463, eigene Umsetzung):
  Kodierung je Bit: x = +1 (Code 0), -1 (Code 1), 0 (verdeckt); m = 1 gueltig, 0 verdeckt.
  Fuer gespeichertes Merkmal (x, m) und Anfrage (y, n):
     d = x . y  = (gleiche) - (verschiedene) gueltige Bits,   v = m . n = gueltige Bits
     HD = (v - d) / (2v);   HD < 3/8  <=>  z = 4d - v > 0.
  Gespeichert wird w = (4x, -m), die Anfrage ist q = (y, n): z = w . q  (EIN Skalarprodukt).
  Drehungen (Kopfneigung) = verschobene Anfrage; Treffer, wenn irgendeine Drehung z > 0 hat.

Protokoll:
  1. Teilen: v = s0 + s1 + s2 (mod 2^32, gleichverteilt); Betreiber i haelt (s_i, s_i+1).
  2. Skalarprodukt lokal (replizierte Anteile): z_i = a_i.b_i + a_i.b_i+1 + a_i+1.b_i,
     Summe z_0+z_1+z_2 = z. Keine Kommunikation, unabhaengig von der Merkmalslaenge.
  3. Vergleich z > 0: maskiert oeffnen c = z + r (r gleichverteilt, nur der Dealer kennt r),
     dann Vorzeichen von (c - 1) - r mit einem Subtraktions-Schaltkreis auf XOR-Anteilen der
     Bits von r (ein UND je Bit, Beaver-Tripel).
  4. ODER ueber alle Drehungen (Baum aus UND), dann wird nur dieses eine Bit aufgedeckt.
"""
from __future__ import annotations

import secrets
from dataclasses import dataclass

import numpy as np

from .merkmal import Merkmal

RING_BITS = 32
DREHUNGEN = 15            # Verschiebungen -15..+15 (31 Stellungen), wie merkmal.hamming
SCHWELLE = (3, 8)         # HD < 3/8 = 0,375
_MASKE = np.uint64(2**32 - 1)


def _zufall(form) -> np.ndarray:
    """Kryptografisch sicherer Zufall in Z_2^32."""
    n = int(np.prod(form))
    return np.frombuffer(secrets.token_bytes(4 * n), dtype="<u4").reshape(form).astype(np.uint32)


def _zufallsbits(form) -> np.ndarray:
    n = int(np.prod(form))
    return (np.frombuffer(secrets.token_bytes(n), dtype=np.uint8).reshape(form) & 1).astype(np.uint8)


# ---------------------------------------------------------------- Kodierung

def kodieren(m: Merkmal) -> tuple[np.ndarray, np.ndarray]:
    """(x, m) als int64-Vektoren: x in {-1,0,+1}, m in {0,1}."""
    m.pruefen()
    gueltig = m.masken.astype(np.int64)
    x = np.where(m.masken, 1 - 2 * m.codes.astype(np.int64), 0)
    return x, gueltig


def gespeichert_vektor(m: Merkmal) -> np.ndarray:
    x, g = kodieren(m)
    return np.concatenate([4 * x.ravel(), -g.ravel()]).astype(np.uint32)   # mod 2^32


def anfrage_matrix(m: Merkmal, drehungen: int = DREHUNGEN) -> np.ndarray:
    """Spalten = Anfrage in allen Drehungen (Winkelachse 2), Form (L, 2*drehungen+1)."""
    x, g = kodieren(m)
    achse = 2 if x.ndim >= 3 else x.ndim - 1
    spalten = [np.concatenate([np.roll(x, s, axis=achse).ravel(), np.roll(g, s, axis=achse).ravel()])
               for s in range(-drehungen, drehungen + 1)]
    return np.stack(spalten, axis=1).astype(np.uint32)


# ---------------------------------------------------------------- Teilen (Station)

def teilen(v: np.ndarray) -> list[tuple[np.ndarray, np.ndarray]]:
    """Replizierte Anteile fuer 3 Betreiber: Betreiber i bekommt (s_i, s_{i+1})."""
    s0, s1 = _zufall(v.shape), _zufall(v.shape)
    s2 = (v.astype(np.uint32) - s0 - s1).astype(np.uint32)
    s = [s0, s1, s2]
    return [(s[i], s[(i + 1) % 3]) for i in range(3)]


# ---------------------------------------------------------------- Skalarprodukt (lokal)

def _matmul_mod32(a: np.ndarray, b: np.ndarray) -> np.ndarray:
    """Exakt a @ b mod 2^32 ueber 8-Bit-Stuecke in float64 (BLAS, ~3x schneller als uint32)."""
    if a.shape[1] > 2**21:
        raise ValueError("Vektor zu lang fuer exakte float64-Rechnung")
    al = [((a >> np.uint32(8 * k)) & np.uint32(255)).astype(np.float64) for k in range(4)]
    bl = [((b >> np.uint32(8 * k)) & np.uint32(255)).astype(np.float64) for k in range(4)]
    acc = np.zeros((a.shape[0], b.shape[1]), dtype=np.uint64)
    for i in range(4):
        for j in range(4 - i):
            acc += (al[i] @ bl[j]).astype(np.uint64) << np.uint64(8 * (i + j))
    return (acc & _MASKE).astype(np.uint32)


def lokales_produkt(db: tuple[np.ndarray, np.ndarray], q: tuple[np.ndarray, np.ndarray],
                    block: int = 256) -> np.ndarray:
    """Additiver Anteil von DB @ Anfrage fuer EINEN Betreiber (keine Kommunikation)."""
    a0, a1 = db
    b0, b1 = q
    b01 = (b0 + b1).astype(np.uint32)
    teile = []
    for s in range(0, a0.shape[0], block):
        teile.append((_matmul_mod32(a0[s:s + block], b01) + _matmul_mod32(a1[s:s + block], b0)).astype(np.uint32))
    return np.concatenate(teile, axis=0) if teile else np.zeros((0, b0.shape[1]), np.uint32)


# ---------------------------------------------------------------- Dealer und Boolesche Rechnung

@dataclass
class Zaehler:
    """Was ueber das Netz ginge (je Betreiber gesendet, Summe ueber alle) und wie viele Runden."""
    bytes_gesendet: int = 0
    runden: int = 0
    tripel: int = 0
    mitschnitt: list | None = None   # nur fuer Tests: alle geoeffneten Werte (sie muessen zufaellig aussehen)


def _xor_teilen(bits: np.ndarray) -> list[np.ndarray]:
    b0, b1 = _zufallsbits(bits.shape), _zufallsbits(bits.shape)
    return [b0, b1, (bits ^ b0 ^ b1).astype(np.uint8)]


class Dealer:
    """Vorbereitung: Masken r (additiv + bitweise XOR geteilt) und Beaver-Tripel (XOR geteilt)."""

    def maske(self, form):
        r = _zufall(form)
        add = [_zufall(form), _zufall(form)]
        add.append((r - add[0] - add[1]).astype(np.uint32))
        bits = [_xor_teilen(((r >> np.uint32(k)) & np.uint32(1)).astype(np.uint8)) for k in range(RING_BITS)]
        return add, bits      # bits[k][partei]

    def tripel(self, form):
        a, b = _zufallsbits(form), _zufallsbits(form)
        return _xor_teilen(a), _xor_teilen(b), _xor_teilen((a & b).astype(np.uint8))


def _und(x: list[np.ndarray], y: list[np.ndarray], dealer: Dealer, z: Zaehler) -> list[np.ndarray]:
    """UND auf XOR-Anteilen (3 Parteien) mit einem Beaver-Tripel; eine Runde."""
    ta, tb, tc = dealer.tripel(x[0].shape)
    d = [(x[i] ^ ta[i]) for i in range(3)]
    e = [(y[i] ^ tb[i]) for i in range(3)]
    d_off = d[0] ^ d[1] ^ d[2]           # jede Partei sendet d_i, e_i an die beiden anderen
    e_off = e[0] ^ e[1] ^ e[2]
    z.bytes_gesendet += 3 * 2 * 2 * int(np.ceil(x[0].size / 8))
    z.runden += 1
    z.tripel += x[0].size
    out = []
    for i in range(3):
        s = tc[i] ^ (d_off & tb[i]) ^ (e_off & ta[i])
        if i == 0:
            s = s ^ (d_off & e_off)
        out.append(s.astype(np.uint8))
    return out


def _vergleich_groesser_null(z_anteile: list[np.ndarray], dealer: Dealer, zz: Zaehler) -> list[np.ndarray]:
    """XOR-Anteile des Bits [z > 0] (z als Zweierkomplement in Z_2^32, |z| < 2^31)."""
    form = z_anteile[0].shape
    r_add, r_bits = dealer.maske(form)
    # maskiert oeffnen: c = z + r ist gleichverteilt, verraet nichts ueber z
    u = [(z_anteile[i] + r_add[i]).astype(np.uint32) for i in range(3)]
    c = (u[0] + u[1] + u[2]).astype(np.uint32)
    if zz.mitschnitt is not None:
        zz.mitschnitt.append(c.copy())
    zz.bytes_gesendet += 3 * 2 * 4 * z_anteile[0].size
    zz.runden += 1
    w = (c - np.uint32(1)).astype(np.uint32)          # z > 0  <=>  (z - 1) >= 0  <=>  MSB(w - r) = 0
    # w - r = w + (~r) + 1, Uebertragskette; y_k = ~r_k (Partei 0 kippt ihren Anteil)
    carry = [np.ones(form, np.uint8), np.zeros(form, np.uint8), np.zeros(form, np.uint8)]
    for k in range(RING_BITS - 1):
        wk = ((w >> np.uint32(k)) & np.uint32(1)).astype(np.uint8)
        y = [r_bits[k][i] ^ (1 if i == 0 else 0) for i in range(3)]
        yc = _und(y, carry, dealer, zz)
        # w_k = 1: carry' = y OR c = y ^ c ^ (y&c);  w_k = 0: carry' = y & c
        carry = [np.where(wk == 1, y[i] ^ carry[i] ^ yc[i], yc[i]).astype(np.uint8) for i in range(3)]
    w31 = ((w >> np.uint32(31)) & np.uint32(1)).astype(np.uint8)
    y31 = [r_bits[31][i] ^ (1 if i == 0 else 0) for i in range(3)]
    msb = [(y31[i] ^ carry[i] ^ (w31 if i == 0 else 0)).astype(np.uint8) for i in range(3)]
    return [(msb[i] ^ (1 if i == 0 else 0)).astype(np.uint8) for i in range(3)]   # Treffer = NICHT msb


def _oder_ueber_spalten(b: list[np.ndarray], dealer: Dealer, zz: Zaehler) -> list[np.ndarray]:
    """ODER ueber die Drehungen (Spalten), Baum mit log2 Runden."""
    while b[0].shape[1] > 1:
        n = b[0].shape[1]
        if n % 2:
            b = [np.concatenate([x, np.zeros((x.shape[0], 1), np.uint8)], axis=1) for x in b]
        links = [x[:, 0::2] for x in b]
        rechts = [x[:, 1::2] for x in b]
        lr = _und(links, rechts, dealer, zz)
        b = [(links[i] ^ rechts[i] ^ lr[i]).astype(np.uint8) for i in range(3)]
    return [x[:, 0] for x in b]


# ---------------------------------------------------------------- Betreiber und Gesamtablauf

class Betreiber:
    """Ein Betreiber haelt nur seine zwei Anteile je gespeichertem Merkmal (zusammenhaengend im Speicher)."""

    def __init__(self, nummer: int, laenge: int | None = None):
        self.nummer = nummer
        self.anzahl = 0
        self._a0 = self._a1 = None
        if laenge is not None:
            self._platz(0, laenge)

    def _platz(self, mehr: int, laenge: int) -> None:
        if self._a0 is None:
            self._a0 = np.empty((max(mehr, 16), laenge), np.uint32)
            self._a1 = np.empty_like(self._a0)
        elif self._a0.shape[1] != laenge:
            raise ValueError("Anteil hat falsche Laenge")
        elif self.anzahl + mehr > self._a0.shape[0]:
            neu = max(self.anzahl + mehr, 2 * self._a0.shape[0])
            for name in ("_a0", "_a1"):
                alt = getattr(self, name)
                z = np.empty((neu, laenge), np.uint32)
                z[:self.anzahl] = alt[:self.anzahl]
                setattr(self, name, z)

    def einfuegen(self, anteil: tuple[np.ndarray, np.ndarray]) -> None:
        self.einfuegen_viele(anteil[0][None, :], anteil[1][None, :])

    def einfuegen_viele(self, a0: np.ndarray, a1: np.ndarray) -> None:
        if a0.shape != a1.shape or a0.ndim != 2 or a0.dtype != np.uint32 or a1.dtype != np.uint32:
            raise ValueError("Anteile: zwei gleich grosse uint32-Matrizen")
        self._platz(a0.shape[0], a0.shape[1])
        self._a0[self.anzahl:self.anzahl + a0.shape[0]] = a0
        self._a1[self.anzahl:self.anzahl + a0.shape[0]] = a1
        self.anzahl += a0.shape[0]

    def matrizen(self):
        return self._a0[:self.anzahl], self._a1[:self.anzahl]


class Abgleich:
    """Simulation von 3 Betreibern und Dealer in einem Prozess, mit Zaehlung der Kommunikation."""

    def __init__(self):
        self.betreiber = [Betreiber(i) for i in range(3)]
        self.dealer = Dealer()
        self.anzahl = 0

    def einfuegen(self, m: Merkmal) -> None:
        for i, anteil in enumerate(teilen(gespeichert_vektor(m))):
            self.betreiber[i].einfuegen(anteil)
        self.anzahl += 1

    def identifizieren(self, m: Merkmal, drehungen: int = DREHUNGEN,
                       zz: Zaehler | None = None) -> tuple[np.ndarray, Zaehler]:
        """Treffer-Bits je gespeichertem Merkmal; sonst wird nichts aufgedeckt."""
        zz = Zaehler() if zz is None else zz
        if not 0 <= drehungen <= 64:
            raise ValueError("drehungen ausserhalb 0-64")
        if self.anzahl == 0:
            return np.zeros(0, bool), zz
        q = anfrage_matrix(m, drehungen)
        if q.shape[0] != self.betreiber[0].matrizen()[0].shape[1]:
            raise ValueError("Anfrage hat andere Merkmalsform als die gespeicherten")
        q_anteile = teilen(q)
        z = [lokales_produkt(self.betreiber[i].matrizen(), q_anteile[i]) for i in range(3)]
        treffer = _vergleich_groesser_null(z, self.dealer, zz)
        oder = _oder_ueber_spalten(treffer, self.dealer, zz)
        zz.bytes_gesendet += 3 * 2 * int(np.ceil(oder[0].size / 8))   # Aufdecken des Endbits
        zz.runden += 1
        return (oder[0] ^ oder[1] ^ oder[2]).astype(bool), zz


def klartext_treffer(gespeichert: Merkmal, anfrage: Merkmal, drehungen: int = DREHUNGEN) -> bool:
    """Gegenprobe ohne MPC: gleiche Regel z = 4d - v > 0 fuer irgendeine Drehung."""
    w = gespeichert_vektor(gespeichert).astype(np.int64)
    w = np.where(w >= 2**31, w - 2**32, w)
    q = anfrage_matrix(anfrage, drehungen).astype(np.int64)
    q = np.where(q >= 2**31, q - 2**32, q)
    return bool(((w @ q) > 0).any())
