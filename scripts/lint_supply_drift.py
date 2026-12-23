#!/usr/bin/env python3
"""Die Wache der Geldmenge nimmt nur eine Messung von jetzt an.

.github/scripts/check_supply_drift.py liest /api/status eines Knotens. Diese
Pruefung fuehrt es mit erfundenen Antworten aus (Missbrauchstest nach AGENTS.md,
Frage 5) und haelt fest:

  0 = Differenz unveraendert, 1 = gewachsen, geschrumpft oder nicht zu
  beurteilen, 2 = keine Messung von jetzt (der Workflow fragt noch einmal, beim
  dritten Mal ist er rot). Ein alter Stand (stand_veraltet) mit passender
  Differenz ist nie 0.
"""
import json
import pathlib
import subprocess
import sys

SKRIPT = pathlib.Path(__file__).resolve().parent.parent / ".github" / "scripts" / "check_supply_drift.py"
GUT = "+0.000000 AEQ"

FAELLE = [
    ("unveraendert", {"supply_difference": GUT}, 0),
    ("ausdruecklich aktuell", {"supply_difference": GUT, "stand_veraltet": False}, 0),
    ("gewachsen", {"supply_difference": "+0.000002 AEQ"}, 1),
    ("geschrumpft", {"supply_difference": "-0.000002 AEQ"}, 1),
    ("alter Stand mit passender Differenz", {"supply_difference": GUT, "stand_veraltet": True, "stand_alter_sekunden": 90}, 2),
    ("alter Stand mit gewachsener Differenz", {"supply_difference": "+5 AEQ", "stand_veraltet": True}, 2),
    ("Kennzeichen als Zeichenkette", {"supply_difference": GUT, "stand_veraltet": "true"}, 2),
    ("Kennzeichen null", {"supply_difference": GUT, "stand_veraltet": None}, 2),
    ("Notantwort nach dem Start", {"height": 1, "stand_veraltet": True}, 2),
    ("Summe nicht rechtzeitig", {"supply_difference": None, "supply_measured_error": "context deadline exceeded"}, 2),
    ("Feld fehlt", {"height": 1}, 1),
    ("keine Zahl", {"supply_difference": "AEQ"}, 1),
    ("Liste statt Objekt", [], 1),
    ("kein JSON", None, 1),
]


def main():
    fehler = []
    for name, d, erwartet in FAELLE:
        r = subprocess.run([sys.executable, str(SKRIPT), "0"], input="<html>" if d is None else json.dumps(d), text=True, capture_output=True)
        if r.returncode != erwartet or r.stderr:
            fehler.append(f"{name}: Exit {r.returncode}, erwartet {erwartet}\n{r.stdout}{r.stderr}")
    for f in fehler:
        print("✗ " + f)
    if not fehler:
        print(f"✓ check_supply_drift.py: {len(FAELLE)} Faelle, gruen nur mit einer Messung von jetzt ohne Abweichung")
    sys.exit(1 if fehler else 0)


if __name__ == "__main__":
    main()
