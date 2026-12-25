#!/usr/bin/env python3
"""Sammellauf (OFFEN Nr. 112, vor QK4): Was kostet EIN Auftrag beim
Quantenrechner, der die Stellen vieler Token auf einmal misst?

Forschung, kein Produkt (BAUVORGABE §8). Nur messen, nichts geht an die Kette.

Heute macht hardware_ibm.py je Abschnitt eines Tokens einen eigenen Auftrag,
und jeder Auftrag kostet Rechenzeit auch fuer das Drumherum. Hier gibt es einen
einzigen Schaltkreis ueber viele Qubits, uebersetzt einmal, und viele
PARAMETERSAETZE: Jeder Satz setzt fuer jedes Qubit neu, welcher BB84-Zustand
praepariert (Basis u, Wert t) und in welcher Basis y sofort gemessen wird. Ein
Satz ergibt so viele Stellen wie der Schaltkreis Qubits hat.

Je Qubit: RY(a) praepariert, Schranke, RY(b) dreht in die Messbasis, messen.
  a: (u, t) = (0,0) 0, (0,1) pi, (1,0) pi/2, (1,1) -pi/2;  b: y = 0: 0, y = 1: -pi/2.
Die Schranke trennt Praeparation und Messung: Der Uebersetzer darf beides
nicht zu einem Gatter zusammenfassen.

Gemessen wird je Groesse (Zahl der Saetze) ein Auftrag:
  - Rechenzeit, die IBM fuer den Auftrag berechnet (qpu_charge_time_seconds),
  - Fehlerrate bei passender Basis: erster Schuss und Mehrheit aus R Schuessen,
  - wie viele Token zu --stellen Stellen daraus wuerden und was sie kosten.
Danach steht fest, was ein Token im Sammellauf kostet, und wie viele in das
Kontingent eines Kontos passen.

Aufruf:
  sammellauf.py --selbsttest          (alles, braucht qiskit)
  sammellauf.py --selbsttest-rechnung (Winkel, Auswertung, Grenzen; ohne qiskit)
  sammellauf.py --rauschen FakeTorino --saetze 5,20
  sammellauf.py --ibm --saetze 10,100,1000     (Zugang wie hardware_ibm.py)
Weitere: --qubits M (Standard 100), --wiederholen R (ungerade, Standard 5),
--stellen N je Token (Standard 1104), --json DATEI.

Grenzen: hoechstens MAX_GROESSEN Auftraege, je MAX_SAETZE Saetze, MAX_QUBITS
Qubits; alle zusammen hoechstens MAX_AUSFUEHRUNGEN Ausfuehrungen und
MAX_SEKUNDEN Rechenzeit: Jeder Auftrag bekommt bei IBM als Obergrenze nur, was
davon noch uebrig ist (max_execution_time, IBM bricht ihn dann ab). Ist die
Rechenzeit eines Auftrags nicht lesbar, faellt der Rest weg. Wie genau IBM die
Obergrenze einhaelt, zeigt erst ein echter Lauf.
Nach jedem Auftrag steht der Bericht bis dahin in den Dateien: Endet der Lauf
vorzeitig, geht nichts verloren, was schon gemessen ist.
Bei 10 Saetzen kommen auf jedes Qubit nur etwa fuenf passende Stellen, und
1.000 Stellen sind noch kein ganzer Token: Fehlerrate je Qubit und Kosten je
Token sagen erst bei den groesseren Auftraegen etwas aus.
Der Zufall kommt aus dem Betriebssystem; die Werte selbst werden nicht
ausgegeben, nur Summen.
"""
from __future__ import annotations

import json
import math
import os
import random
import sys
import time
from types import SimpleNamespace

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import hardware_ibm as hi  # noqa: E402

MAX_QUBITS = 156
MAX_SAETZE = 10_000
MAX_GROESSEN = 4
MAX_AUSFUEHRUNGEN = 100_000
MAX_SEKUNDEN = 120
# IBM rechnet die Zeit erst nach dem Lauf ab; so lange wird nachgefragt.
ABRECHNUNG_FRAGEN = 24
ABRECHNUNG_PAUSE_S = 5.0
STELLEN_JE_TOKEN = 1104
# Rechenzeit eines kostenlosen IBM-Kontos in 28 Tagen (UEBERGANG.md)
KONTINGENT_S = 600.0


def winkel(u: int, t: int, y: int) -> tuple[float, float]:
    """(a, b): Praeparation von t in Basis u und Drehung in die Messbasis y."""
    if any(v not in (0, 1) for v in (u, t, y)):
        raise ValueError("nur 0/1")
    a = (math.pi if t else 0.0) if u == 0 else (-math.pi / 2 if t else math.pi / 2)
    return a, (-math.pi / 2 if y else 0.0)


def schaltkreis(m: int):
    """Der eine Schaltkreis: m Qubits, 2m Parameter (erst alle a, dann alle b)."""
    from qiskit import QuantumCircuit
    from qiskit.circuit import ParameterVector

    if not 1 <= m <= MAX_QUBITS:
        raise ValueError("Zahl der Qubits")
    a, b = ParameterVector("a", m), ParameterVector("b", m)
    qc = QuantumCircuit(m, m, name=f"sammel m={m}")
    for i in range(m):
        qc.ry(a[i], i)
    qc.barrier()
    for i in range(m):
        qc.ry(b[i], i)
    qc.measure(range(m), range(m))
    return qc, list(a) + list(b)


def ziehen(saetze: int, m: int, rng: random.Random) -> tuple[list, list, list]:
    zug = lambda: [[rng.randrange(2) for _ in range(m)] for _ in range(saetze)]
    return zug(), zug(), zug()


def parameterwerte(u: list, t: list, y: list) -> list[list[float]]:
    out = []
    for us, ts, ys in zip(u, t, y, strict=True):
        w = [winkel(*z) for z in zip(us, ts, ys, strict=True)]
        out.append([a for a, _ in w] + [b for _, b in w])
    return out


def beste_qubits(backend, m: int) -> list[int]:
    """Die m Qubits mit dem kleinsten Auslesefehler laut Kalibrierung."""
    messen = backend.target["measure"]
    guete = sorted((float(e.error), q[0]) for q, e in messen.items() if e is not None and e.error is not None)
    if len(guete) < m:
        raise SystemExit(f"nur {len(guete)} kalibrierte Qubits, verlangt {m}")
    return [q for _, q in guete[:m]]


def uebersetzen(backend, qc, m: int):
    from qiskit.transpiler import generate_preset_pass_manager

    pm = generate_preset_pass_manager(optimization_level=1, backend=backend, initial_layout=beste_qubits(backend, m), seed_transpiler=1)
    return pm.run(qc)


def rechenzeit(job, warten=time.sleep) -> float | None:
    """Berechnete Rechenzeit in Sekunden. IBM setzt sie erst nach dem Lauf
    (vorher "pending"), darum mehrmals fragen. None: lokaler Simulator, oder
    nach der letzten Frage nicht genannt."""
    if not hasattr(job, "metrics"):
        return None
    for frage in range(ABRECHNUNG_FRAGEN):
        if frage:
            warten(ABRECHNUNG_PAUSE_S)
        try:
            nutzung = job.metrics()["usage"]
            if nutzung.get("status", "pending") == "pending":
                continue
            s = float(nutzung["qpu_charge_time_seconds"])
        except Exception:
            continue
        if math.isfinite(s) and s >= 0:
            return s
    return None


def auswerten(u: list, t: list, y: list, bits, wiederholen: int) -> dict:
    """bits[s][r][i]: Satz s, Schuss r, Stelle i. Fehler nur, wo die Basen passen."""
    if len(bits) != len(u):
        raise ValueError(f"Sammellauf: {len(bits)} statt {len(u)} Saetze")
    passend = fehler = fehler1 = 0
    je_qubit = [[0, 0] for _ in u[0]]
    for us, ts, ys, schuesse in zip(u, t, y, bits, strict=True):
        if len(schuesse) != wiederholen or any(len(z) != len(us) for z in schuesse):
            raise ValueError("Sammellauf: Form der Ergebnisse")
        x = hi.mehrheit(schuesse)
        for i, (ui, ti, yi) in enumerate(zip(us, ts, ys)):
            if ui != yi:
                continue
            passend += 1
            falsch = int(x[i] != ti)
            fehler += falsch
            fehler1 += int(schuesse[0][i] != ti)
            je_qubit[i][0] += 1
            je_qubit[i][1] += falsch
    raten = sorted(f / n for n, f in je_qubit if n > 0)
    return {"passend": passend, "fehler": fehler, "fehler_erster_schuss": fehler1,
            "rate": fehler / passend if passend else None, "rate_erster_schuss": fehler1 / passend if passend else None,
            "qubits_ueber_2_prozent": sum(r > 0.02 for r in raten), "schlechtestes_qubit": raten[-1] if raten else None}


def ein_lauf(sampler, isa, reihenfolge, saetze: int, m: int, wiederholen: int, rng: random.Random) -> dict:
    import numpy as np

    u, t, y = ziehen(saetze, m, rng)
    werte = np.array(parameterwerte(u, t, y))
    # Der uebersetzte Schaltkreis ordnet seine Parameter selbst: nach Namen zuordnen.
    platz = {p: i for i, p in enumerate(reihenfolge)}
    werte = werte[:, [platz[p] for p in isa.parameters]]
    job = sampler.run([(isa, werte)], shots=wiederholen)
    daten = job.result()[0].data.c
    # Achsen: Satz, Schuss, Bit; bei order="little" ist Bit i die Stelle i.
    bits = daten.to_bool_array(order="little").astype(int).tolist()
    aus = auswerten(u, t, y, bits, wiederholen)
    aus.update(saetze=saetze, stellen=saetze * m, sekunden=rechenzeit(job), job=job.job_id() if hasattr(job, "job_id") else "")
    return aus


def token_rechnung(e: dict, je_token: int) -> dict:
    token = e["stellen"] // je_token
    s = e["sekunden"]
    kosten = s / token if s is not None and token > 0 else None
    return {"token": token, "sekunden_je_token": kosten, "token_im_kontingent": int(KONTINGENT_S / kosten) if kosten else None}


def groessen_lesen(text: str, m: int, wiederholen: int) -> list[int]:
    try:
        g = [int(x) for x in text.split(",")]
    except ValueError:
        raise SystemExit("--saetze: ganze Zahlen, mit Komma getrennt")
    if not 1 <= len(g) <= MAX_GROESSEN or any(not 1 <= x <= MAX_SAETZE for x in g):
        raise SystemExit(f"--saetze: hoechstens {MAX_GROESSEN} Werte von 1 bis {MAX_SAETZE}")
    if sum(g) * wiederholen > MAX_AUSFUEHRUNGEN:
        raise SystemExit(f"zusammen mehr als {MAX_AUSFUEHRUNGEN} Ausfuehrungen")
    return g


def rest_sekunden(bisher: list[dict]) -> int:
    """Was von MAX_SEKUNDEN fuer den naechsten Auftrag bei IBM uebrig ist, in
    ganzen Sekunden; 0 = keiner mehr, auch wenn eine Rechenzeit unbekannt ist."""
    s = [e["sekunden"] for e in bisher]
    return 0 if None in s else max(0, math.floor(MAX_SEKUNDEN - sum(s)))


def bericht(wo: str, m: int, wiederholen: int, je_token: int, laeufe: list[dict], weggefallen: list[int]) -> str:
    f = lambda v, form: format(v, form) if v is not None else "-"
    z = [f"## Sammellauf auf {wo}", "",
         f"Ein Schaltkreis mit {m} Qubits, je Satz {wiederholen} Schuesse mit Mehrheit, je Auftrag alle Saetze. Token zu {je_token} Stellen.", "",
         "| Saetze | Stellen | Rechenzeit (s) | Fehler, Mehrheit | Fehler, ein Schuss | Qubits ueber 2 % | Token | s je Token | Token je Konto in 28 Tagen |",
         "|---|---|---|---|---|---|---|---|---|"]
    for e in laeufe:
        r = token_rechnung(e, je_token)
        z.append(f"| {e['saetze']} | {e['stellen']} | {f(e['sekunden'], '.1f')} | {f(e['rate'], '.4f')} | {f(e['rate_erster_schuss'], '.4f')} "
                 f"| {e['qubits_ueber_2_prozent']} | {r['token']} | {f(r['sekunden_je_token'], '.3f')} | {f(r['token_im_kontingent'], 'd')} |")
    if weggefallen:
        z += ["", f"Weggefallen (Grenze von {MAX_SEKUNDEN} s erreicht, Rechenzeit nicht lesbar, Auftrag gescheitert oder Lauf vorher beendet): {', '.join(map(str, weggefallen))} Saetze."]
    return "\n".join(z)


def auftraege(groessen: list[int], ibm: bool, sampler, einer, schreiben) -> str:
    """Je Groesse ein Auftrag, einer(g); nach jedem schreiben(gemessen, weggefallen).
    Was noch nicht dran war, zaehlt so lange als weggefallen. Gibt die Art des
    Fehlers zurueck, an dem ein Auftrag gescheitert ist, sonst ""."""
    laeufe: list[dict] = []
    for i, g in enumerate(groessen):
        rest = rest_sekunden(laeufe) if ibm else 1
        if rest < 1:
            break
        if ibm:
            sampler.options.max_execution_time = rest
        try:
            laeufe.append(einer(g))
        except Exception as e:
            # Was schon gemessen (und bezahlt) ist, wird trotzdem berichtet.
            schreiben(laeufe, groessen[i:])
            return type(e).__name__
        schreiben(laeufe, groessen[i + 1:])
    return ""


def lauf() -> None:
    m = hi.zahl("--qubits", 100, MAX_QUBITS)
    wiederholen = hi.s_wiederholungen()
    je_token = hi.zahl("--stellen", STELLEN_JE_TOKEN, 16384)
    if "--saetze" not in sys.argv:
        raise SystemExit("--saetze fehlt")
    groessen = groessen_lesen(sys.argv[sys.argv.index("--saetze") + 1], m, wiederholen)
    ibm = "--ibm" in sys.argv
    if "--rauschen" in sys.argv and "--dynamisch" not in sys.argv:
        # Matrix-Produkt-Methode von Aer: Hier ist nichts verschraenkt, so
        # rechnet sie auch 100 Qubits; ein voller Zustandsvektor passt nicht.
        sys.argv.append("--dynamisch")
    backend, sampler, wo = hi.backend_und_sampler()
    qc, reihenfolge = schaltkreis(m)
    isa = uebersetzen(backend, qc, m) if backend is not None else qc
    rng = random.SystemRandom()

    def schreiben(laeufe: list[dict], weg: list[int]) -> None:
        text = bericht(wo, m, wiederholen, je_token, laeufe, weg)
        print(text, flush=True)
        if os.environ.get("GITHUB_STEP_SUMMARY"):  # gehoert allein diesem Schritt: immer der ganze Bericht
            ersetzen(os.environ["GITHUB_STEP_SUMMARY"], text + "\n")
        if "--json" in sys.argv:
            ersetzen(sys.argv[sys.argv.index("--json") + 1], json.dumps(
                {"wo": wo, "qubits": m, "wiederholen": wiederholen, "stellen_je_token": je_token,
                 "laeufe": [e | token_rechnung(e, je_token) for e in laeufe], "weggefallen": weg}, indent=1))

    gescheitert = auftraege(groessen, ibm, sampler, lambda g: ein_lauf(sampler, isa, reihenfolge, g, m, wiederholen, rng), schreiben)
    if gescheitert:
        raise SystemExit(f"Ein Auftrag ist gescheitert: {gescheitert}")


def ersetzen(pfad: str, text: str) -> None:
    """Der alte Inhalt bleibt, bis der neue ganz geschrieben ist."""
    with open(pfad + ".neu", "w") as fh:
        fh.write(text)
    os.replace(pfad + ".neu", pfad)


def muss_abbrechen(f, was: str) -> None:
    try:
        f()
    except (SystemExit, ValueError):
        return
    raise AssertionError(f"nicht abgewiesen: {was}")


class ProbeAuftrag:
    """Ein Auftrag, der auf jede Frage nach der Abrechnung die naechste Antwort gibt."""

    def __init__(self, *antworten):
        self.antworten = list(antworten)

    def metrics(self):
        a = self.antworten.pop(0)
        if isinstance(a, Exception):
            raise a
        return a


def selbsttest_rechnung() -> None:
    """Ohne qiskit: Winkel, Auswertung, Abrechnung und Grenzen."""
    # Winkel: passende Basis zeigt sicher t, unpassende eine faire Muenze.
    for u in (0, 1):
        for t in (0, 1):
            for y in (0, 1):
                a, b = winkel(u, t, y)
                p1 = math.sin((a + b) / 2) ** 2
                soll = float(t) if u == y else 0.5
                assert abs(p1 - soll) < 1e-12, (u, t, y, p1)
    # Auswertung: nur passende Stellen zaehlen, die Mehrheit entscheidet.
    e = auswerten([[0, 1, 0]], [[1, 0, 1]], [[0, 1, 1]], [[[1, 1, 0], [1, 0, 0], [0, 0, 0]]], 3)
    assert (e["passend"], e["fehler"], e["fehler_erster_schuss"]) == (2, 0, 1), e
    e = auswerten([[0]], [[1]], [[0]], [[[0], [0], [1]]], 3)
    assert (e["passend"], e["fehler"], e["qubits_ueber_2_prozent"]) == (1, 1, 1), e
    muss_abbrechen(lambda: auswerten([[0]], [[1]], [[0]], [], 1), "fehlender Satz")
    muss_abbrechen(lambda: auswerten([[0]], [[1]], [[0]], [[[0], [1]]], 1), "ein Schuss zu viel")
    muss_abbrechen(lambda: auswerten([[0, 1]], [[1, 1]], [[0, 0]], [[[0]]], 1), "Stelle fehlt")
    # Rechnung: 10.000 Stellen sind 9 Token zu 1104.
    r = token_rechnung({"stellen": 10_000, "sekunden": 4.5}, 1104)
    assert r == {"token": 9, "sekunden_je_token": 0.5, "token_im_kontingent": 1200}, r
    assert token_rechnung({"stellen": 1000, "sekunden": 4.5}, 1104)["sekunden_je_token"] is None
    assert token_rechnung({"stellen": 10_000, "sekunden": None}, 1104)["token_im_kontingent"] is None
    # Mehrere Auftraege: Was gemessen ist, steht nach jedem Auftrag im Bericht,
    # auch wenn der naechste scheitert oder seine Antwort die falsche Form hat.
    def reihe(ibm: bool, *antworten):
        sampler, uebrig, stand = SimpleNamespace(options=SimpleNamespace(max_execution_time=None)), list(antworten), []

        def einer(g: int) -> dict:
            grenzen.append(sampler.options.max_execution_time)
            a = uebrig.pop(0)
            if a == "form":
                auswerten([[0]], [[1]], [[0]], [], 1)
            if isinstance(a, Exception):
                raise a
            return {"saetze": g, "sekunden": a}

        grenzen: list = []
        fehler = auftraege([1, 2, 3], ibm, sampler, einer, lambda l, w: stand.append(([e["saetze"] for e in l], list(w))))
        return fehler, stand, grenzen

    assert reihe(True, 3.2, 50.5, 60.0) == ("", [([1], [2, 3]), ([1, 2], [3]), ([1, 2, 3], [])], [120, 116, 66])
    assert reihe(True, 3.2, "form") == ("ValueError", [([1], [2, 3]), ([1], [2, 3])], [120, 116])
    assert reihe(True, OSError()) == ("OSError", [([], [1, 2, 3])], [120])
    assert reihe(True, None) == ("", [([1], [2, 3])], [120]), "Rechenzeit unbekannt"
    assert reihe(True, 119.5) == ("", [([1], [2, 3])], [120]), "nichts mehr uebrig"
    assert reihe(False, None, None, None) == ("", [([1], [2, 3]), ([1, 2], [3]), ([1, 2, 3], [])], [None] * 3)
    # Grenzen.
    assert groessen_lesen("10,100", 100, 5) == [10, 100]
    for schlecht in ("", "0", "-1", "10001", "1,2,3,4,5", "1e3", "10000,10000,10000"):
        muss_abbrechen(lambda s=schlecht: groessen_lesen(s, 100, 5), f"--saetze {schlecht!r}")
    assert rest_sekunden([]) == MAX_SEKUNDEN and rest_sekunden([{"sekunden": 5.5}]) == MAX_SEKUNDEN - 6
    assert rest_sekunden([{"sekunden": 5.0}, {"sekunden": MAX_SEKUNDEN}]) == 0
    assert rest_sekunden([{"sekunden": None}]) == 0, "Rechenzeit unbekannt: nicht weiter"
    # Abrechnung: erst "pending", dann der Wert; nie ein vorlaeufiger Wert und nie eine 0 statt "unbekannt".
    offen = {"usage": {"status": "pending", "qpu_charge_time_seconds": 1}}
    fertig = {"usage": {"status": "charged", "qpu_charge_time_seconds": 7}}
    pausen: list[float] = []
    assert rechenzeit(ProbeAuftrag(offen, OSError(), {}, fertig), pausen.append) == 7.0 and len(pausen) == 3
    assert rechenzeit(ProbeAuftrag(*[offen] * ABRECHNUNG_FRAGEN), pausen.append) is None
    for schlecht in (None, -1, "x", float("nan")):
        a = {"usage": {"status": "charged", "qpu_charge_time_seconds": schlecht}}
        assert rechenzeit(ProbeAuftrag(*[a] * ABRECHNUNG_FRAGEN), pausen.append) is None, schlecht
    assert rechenzeit(object(), pausen.append) is None


def selbsttest_schaltkreis() -> None:
    """Der Schaltkreis im idealen Simulator (qiskit)."""
    # Bei passender Basis nie ein Fehler, auch wenn der Schaltkreis seine
    # Parameter in einer anderen Reihenfolge nennt.
    from qiskit.primitives import StatevectorSampler

    m = 12
    qc, reihenfolge = schaltkreis(m)
    e = ein_lauf(StatevectorSampler(), qc, reihenfolge, 8, m, 3, random.Random(1))
    assert e["fehler"] == 0 and e["fehler_erster_schuss"] == 0 and 20 < e["passend"] < 76, e
    # Gegenprobe: falsche Zuordnung der Parameter faellt auf.
    e = ein_lauf(StatevectorSampler(), qc, reihenfolge[::-1], 8, m, 3, random.Random(1))
    assert e["fehler"] > 0, e


if __name__ == "__main__":
    # Nur als einziger Schalter: Steht er im Feld fuer --saetze, ist das kein Selbsttest.
    if sys.argv[1:] in (["--selbsttest"], ["--selbsttest-rechnung"]):
        ganz = sys.argv[1] == "--selbsttest"
        selbsttest_rechnung()
        if ganz:
            selbsttest_schaltkreis()
        print("SELBSTTEST BESTANDEN: Winkel, Auswertung, Abrechnung, Grenzen" + (", Schaltkreis" if ganz else ""))
    else:
        lauf()
