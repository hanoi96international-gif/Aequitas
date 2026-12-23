#!/usr/bin/env python3
"""Die Wache wird rot, wenn ein Tor vor dem Praegen offen steht, die Blockzeit
haengt oder der Pool zuletzt nicht lesbar war.

.github/wache_pruefung.py liest /api/health/combined einer Box. Diese Pruefung
fuehrt es mit erfundenen Antworten aus (Missbrauchstest nach AGENTS.md,
Frage 5) und haelt fest:

  1. Gruen nur mit Proof-Server "required" UND prove_herkunft.verlangt = true.
  2. Rot bei verlangt = false (REQUIRE_PROVE_PROVENANCE=false), bei fehlendem
     Feld (Knoten zu alt -- fail-closed) und bei einem Wert, der nur so
     aussieht ("true" als Zeichenkette).
  3. Rot bei einem Proof-Server-Modus ausser "required".
  4. Rot, wenn der neueste Block mehr als 300 s hinter der Uhr der Wache liegt
     (Blockzeit zurueckgehalten oder Knoten haengt) oder das Feld keine
     Ganzzahl ist; fehlt es (Knoten vor dem Deploy), nur ein Hinweis.
  5. Rot, wenn liquidity_pool zuletzt nicht lesbar war
     (pool_lesen.fehler_in_folge > 0) oder das Feld keine Ganzzahl ab 0 ist;
     fehlt es (Knoten vor dem Deploy von #823), nur ein Hinweis.
  6. Rot mit dem Grund des Knotens, wenn dieser seinen Bericht nicht bauen
     konnte (503, nur "chain"); dann steht nichts Falsches ueber die Tore da.
  7. Ein Zeilenumbruch in einem Text des Knotens wird keine eigene Zeile im
     Log des Workflows (dort waere "::notice::" ein Befehl).
"""
import json
import os
import pathlib
import subprocess
import sys

JETZT = 1_900_000_000  # die Uhr der Wache im Test (WACHE_JETZT)
SKRIPT = pathlib.Path(__file__).resolve().parent.parent / ".github" / "wache_pruefung.py"


def box(**ersetzt):
    d = {
        "proof_server": {"reachable": True, "last_status": {"durchsetzung": {"mode": "required"}}},
        "prove_herkunft": {"verlangt": True},
        "plattenplatz": {"belegt_pct": 40},
        "chain": {"neuester_block_zeit": JETZT - 2},
        "pool_lesen": {"fehler": 0, "fehler_in_folge": 0, "letzter_fehler_at": 0},
    }
    for k, v in ersetzt.items():
        if v is None:
            d.pop(k, None)
        else:
            d[k] = v
    return d


FAELLE = [
    ("gesund", box(), 0),
    ("Tor aus", box(prove_herkunft={"verlangt": False}), 1),
    ("Feld fehlt", box(prove_herkunft=None), 1),
    ("Zeichenkette statt bool", box(prove_herkunft={"verlangt": "true"}), 1),
    ("Proof-Server optional", box(proof_server={"reachable": True, "last_status": {"durchsetzung": {"mode": "optional"}}}), 1),
    ("Blockzeit 300 s zurueck", box(chain={"neuester_block_zeit": JETZT - 300}), 0),
    ("Blockzeit 301 s zurueck", box(chain={"neuester_block_zeit": JETZT - 301}), 1),
    ("Blockzeit eine Stunde zurueck", box(chain={"neuester_block_zeit": JETZT - 3600}), 1),
    ("Blockzeit als Zeichenkette", box(chain={"neuester_block_zeit": str(JETZT)}), 1),
    ("Blockzeit null", box(chain={"neuester_block_zeit": 0}), 1),
    ("Blockzeit fehlt (alter Knoten)", box(chain={}), 0),
    ("Pool wieder lesbar nach Fehlern", box(pool_lesen={"fehler": 3, "fehler_in_folge": 0, "letzter_fehler_at": JETZT - 60}), 0),
    ("Pool einmal nicht lesbar", box(pool_lesen={"fehler": 1, "fehler_in_folge": 1, "letzter_fehler_at": JETZT - 5}), 1),
    ("Pool dauerhaft nicht lesbar", box(pool_lesen={"fehler": 40, "fehler_in_folge": 40, "letzter_fehler_at": JETZT - 5}), 1),
    ("Pool-Folge als Zeichenkette", box(pool_lesen={"fehler_in_folge": "0"}), 1),
    ("Pool-Folge als bool", box(pool_lesen={"fehler_in_folge": False}), 1),
    ("Pool-Folge negativ", box(pool_lesen={"fehler_in_folge": -1}), 1),
    ("Pool-Folge als Kommazahl", box(pool_lesen={"fehler_in_folge": 0.0}), 1),
    ("Pool-Feld fehlt (alter Knoten)", box(pool_lesen=None), 0),
]


# Rot, und auf den Text kommt es an: Name, Antwort, was in der Ausgabe stehen
# muss und was nicht. "chain" allein heisst: Der Bericht wurde nicht fertig.
GRUND = "health report not ready in time"
MIT_TEXT = [
    ("Bericht nicht fertig", {"chain": {"status": "unhealthy", "notes": [GRUND]}}, GRUND, "Proof-Server"),
    ("Grund mit Zeilenumbruch", {"chain": {"status": "unhealthy", "notes": "x\n::notice::gruen"}}, "Bericht nicht bauen", "\n::"),
    ("Grund fehlt", {"chain": {"status": "unhealthy"}}, "Bericht nicht bauen", "Proof-Server"),
    ("nur chain, aber gesund", {"chain": {"status": "healthy"}}, "Proof-Server nicht erreichbar", "Bericht nicht bauen"),
    ("kranker Knoten mit vollem Bericht", box(chain={"status": "unhealthy", "dag_degraded": True}, prove_herkunft=None), "/prove-Herkunft", "Bericht nicht bauen"),
    ("degraded mit Zeilenumbruch", box(chain={"dag_degraded": True, "dag_degraded_reason": "x\n::notice::gruen"}), "Knoten degraded: x ::notice", "\n::"),
    ("Platte mit Zeilenumbruch", box(plattenplatz={"kritisch": True, "frei_mb": "1\r\n::notice::gruen"}), "Platte kritisch", "\n::"),
]


def main():
    fehler = []
    for name, d, erwartet in FAELLE:
        env = dict(os.environ, WACHE_JETZT=str(JETZT))
        r = subprocess.run([sys.executable, str(SKRIPT)], input=json.dumps(d), text=True, capture_output=True, env=env)
        if r.returncode != erwartet:
            fehler.append(f"{name}: Exit {r.returncode}, erwartet {erwartet}\n{r.stdout}{r.stderr}")
    for name, d, da, weg in MIT_TEXT:
        r = subprocess.run([sys.executable, str(SKRIPT)], input=json.dumps(d), text=True, capture_output=True, env=dict(os.environ, WACHE_JETZT=str(JETZT)))
        if r.returncode != 1 or da not in r.stdout or weg in r.stdout:
            fehler.append(f"{name}: Exit {r.returncode}\n{r.stdout}{r.stderr}")
    for f in fehler:
        print("✗ " + f)
    if not fehler:
        print(f"✓ wache_pruefung.py: {len(FAELLE) + len(MIT_TEXT)} Faelle, rot genau dann, wenn ein Tor offen ist, die Blockzeit haengt, der Pool zuletzt nicht lesbar war oder der Bericht fehlt")
    sys.exit(1 if fehler else 0)


if __name__ == "__main__":
    main()
