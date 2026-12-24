#!/usr/bin/env python3
"""Nichts im Repo spricht einen abgeschalteten Server an.

Der alte Contabo1 (173.249.37.118) ist seit dem 24.09.2026 abgeschaltet, die
IP vergibt der Anbieter neu. Am 02.10.2026 standen noch 127 Workflows mit
dieser Adresse im Repository -- ein manueller Lauf haette sich per SSH bei
einem Fremden angemeldet, ihm Befehle, Dateien oder Umgebungswerte geschickt
und seine Antworten als Messung genommen. Die Adresse ist dort durch einen
Namen ersetzt, der nie aufloest (.invalid, RFC 6761): ein solcher Lauf
scheitert, statt irgendwohin zu gehen.

C2 (194.163.188.71) ist seit dem 03.10.2026 abgeschaltet; am 21.10.2026
meldete die IP einen fremden Host-Schluessel, sie ist also neu vergeben. Am
23.10.2026 standen noch 259 ausfuehrbare Zeilen in 183 Workflows darauf,
83 ssh-action-Schritte ohne fingerprint. Der schwerste Fall: der
Push-Deploy deploy-c1.yml fragte bei schweigendem C1 die C2-IP nach
der Genesis -- ein Fremder mit den oeffentlichen Werten haette die Sperre
geoeffnet. Ersetzt durch alter-c2-abgeschaltet.invalid.

Railway (*.up.railway.app) ist seit dem 14.09.2026 weg ("Application not
found"). Solche Namen vergibt Railway an jeden neuen Dienst, der sie
beansprucht -- eine Abfrage dorthin bekaeme die Antwort eines Fremden.

Geprueft wird jede versionierte Textdatei: Workflows, Skripte, Knoten,
Explorer, Vorlagen und jede README ausserhalb von docs/ und forschung/.
Kommentare duerfen eine Adresse nennen (Geschichte), ausfuehrbare Zeilen
nicht. Ausgenommen sind Dokumente (alles unter docs/ und forschung/, andere
*.md), Go-Tests und die Werkzeuge, die mit den alten Adressen arbeiten. Eine IP zaehlt auch mit Strichen (188-172-229-121), wie im
Explorer und in Namen von sslip.io.
--selbsttest prueft den Waechter an einem erfundenen Repo.
"""
import argparse
import os
import subprocess
import sys
import tempfile

ABGESCHALTET = {
    "188.172.229.121": "C1 (netcup) bis zum Umzug am 24.12.2026, danach abgeschaltet",
    "173.249.37.118": "alter Contabo1, abgeschaltet seit 24.09.2026",
    "194.163.188.71": "Contabo2, abgeschaltet seit 03.10.2026, IP neu vergeben (fremder Host-Schluessel)",
    ".up.railway.app": "Railway, seit 14.09.2026 weg -- der Name kann neu vergeben sein",
}
AUSGENOMMEN_PRAEFIX = ("docs/", "forschung/")
AUSGENOMMEN_ENDUNG = (".md", "_test.go")
AUSGENOMMEN_DATEI = {
    "scripts/lint_alte_hosts.py",
    "scripts/lint_c1_ziel.py",
    "scripts/c1_ziel_wechseln.py",
    "scripts/test_c1_ziel_wechseln.py",
}
# Womit eine reine Kommentarzeile beginnt. In Sprachen mit // ist # keiner.
SCHRAEG = (".go", ".js", ".cjs", ".mjs", ".ts", ".tsx", ".sol", ".css", ".html")
MAX_DATEI = 8 << 20  # groessere Dateien sind keine Quelltexte


def kommentar(pfad, zeile):
    z = zeile.strip()
    if pfad.endswith(".md"):
        return False  # dort ist # eine Ueberschrift
    if not pfad.endswith(SCHRAEG):
        return z.startswith("#")
    if z.startswith("//"):
        return True
    for auf, zu in (("/*", "*/"), ("* ", "*/"), ("*\t", "*/"), ("<!--", "-->")):
        if z.startswith(auf):  # Code hinter dem Ende des Kommentars zaehlt
            return not z.partition(zu)[2].strip()
    return False


def formen(adresse):
    return (adresse, adresse.replace(".", "-")) if adresse[0].isdigit() else (adresse,)


def pruefen(wurzel):
    fehler = []
    liste = subprocess.run(["git", "-C", wurzel, "ls-files", "-z"], check=True, capture_output=True).stdout
    dateien = [p for p in liste.decode("utf-8").split("\0") if p]
    if not dateien:
        return ["git ls-files nennt keine Datei -- nichts geprueft"]
    for rel in dateien:
        if rel.startswith(AUSGENOMMEN_PRAEFIX) or rel in AUSGENOMMEN_DATEI:
            continue
        if rel.endswith(AUSGENOMMEN_ENDUNG) and os.path.basename(rel) != "README.md":
            continue
        pfad = os.path.join(wurzel, rel)
        if os.path.islink(pfad) or not os.path.isfile(pfad) or os.path.getsize(pfad) > MAX_DATEI:
            continue
        with open(pfad, "rb") as f:
            roh = f.read()
        if b"\0" in roh[:8192]:
            continue
        for nr, zeile in enumerate(roh.decode("utf-8", "replace").splitlines(), 1):
            for adresse, grund in ABGESCHALTET.items():
                if any(f in zeile for f in formen(adresse)) and not kommentar(rel, zeile):
                    fehler.append(f"{rel}:{nr}: {adresse} -- {grund}")
    return fehler


def selbsttest():
    alt = "188.172.229.121"
    faelle = [
        (".github/workflows/a.yml", f"  C1: {alt}", 1),
        (".github/workflows/a.yml", f"  # frueher {alt}", 0),
        ("deploy/validator/neu/start.sh", f"curl http://{alt}:8080", 1),
        ("deploy/validator/.env.example", f"PRIMARY_NODE_URL=http://{alt}:8080", 1),
        ("x/humanity/keeper/assets/explorer.js", f"  'k':'/ip4/{alt}/tcp/4001',", 1),
        ("x/humanity/keeper/assets/explorer.js", f"  // frueher {alt}", 0),
        # In JavaScript ist # kein Kommentar.
        ("x/humanity/keeper/assets/explorer.js", f"#x = '{alt}'", 1),
        ("x/humanity/keeper/assets/explorer.js", f"/* x */ k = '{alt}'", 1),
        ("x/humanity/keeper/assets/explorer.js", f"/* {alt} */", 0),
        ("x/humanity/keeper/assets/explorer.js", " 'x-ip4-188-172-229-121':'C1',", 1),
        ("aequitas-dapp.html", f"<!-- x --><a href='http://{alt}'>", 1),
        ("aequitas-dapp.html", f"<!-- frueher {alt} -->", 0),
        ("README.md", f"| Bootstrap | `/ip4/{alt}/tcp/4001` |", 1),
        ("README.md", f"# {alt}", 1),
        ("AUDIT.md", f"C1 war {alt}", 0),
        ("x/humanity/keeper/seeds.go", f'\t"http://{alt}:8080",', 1),
        ("x/humanity/keeper/seeds_test.go", f'\t"http://{alt}:8080",', 0),
        ("docs/ALT.md", f"curl http://{alt}:8080", 0),
        ("scripts/x.py", 'U = "https://aequitas.up.railway.app"', 1),
        ("scripts/x.py", 'U = "https://aequitas.digital"', 0),
    ]
    ok = True
    for rel, zeile, soll in faelle:
        with tempfile.TemporaryDirectory() as d:
            os.makedirs(os.path.dirname(os.path.join(d, rel)), exist_ok=True)
            with open(os.path.join(d, rel), "w", encoding="utf-8") as f:
                f.write(zeile + "\n")
            for b in (["init", "-q"], ["add", "-A"]):
                subprocess.run(["git", "-C", d, *b], check=True)
            ist = len(pruefen(d))
            if ist != soll:
                ok = False
                print(f"SELBSTTEST FALSCH: {rel}: {zeile!r}: {ist} statt {soll}")
    with tempfile.TemporaryDirectory() as d:
        subprocess.run(["git", "-C", d, "init", "-q"], check=True)
        if not pruefen(d):
            ok = False
            print("SELBSTTEST FALSCH: leeres Repo gilt als geprueft")
    print("Selbsttest ok" if ok else "Selbsttest FEHLGESCHLAGEN")
    return 0 if ok else 1


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--selbsttest", action="store_true")
    ap.add_argument("--wurzel", default=os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
    a = ap.parse_args()
    if a.selbsttest:
        return selbsttest()
    fehler = pruefen(a.wurzel)
    if fehler:
        print("Das Repo spricht abgeschaltete Server an:")
        print("\n".join(fehler))
        return 1
    print("ok: nichts spricht einen abgeschalteten Server an")
    return 0


if __name__ == "__main__":
    sys.exit(main())
