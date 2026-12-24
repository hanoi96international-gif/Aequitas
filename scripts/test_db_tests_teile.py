#!/usr/bin/env python3
"""Die Aufteilung der Datenbank-Tests in der CI (ci.yml, Jobs db-tests-teil und
db-tests): laesst die echten Schritte mit Attrappen fuer go und psql laufen und
prueft, dass jeder Test des Pakets auf genau einem Rechner laeuft und dass der
Job db-tests rot wird, wenn ein Teil fehlt, rot ist oder uebersprungen wurde.
Was die Attrappen nicht zeigen, steht als Vergleich mit ci.yml da: Kein Schritt
und kein Job darf die Pruefung abschalten koennen.

  python3 scripts/test_db_tests_teile.py
"""
import collections
import fnmatch
import glob
import os
import re
import shutil
import subprocess
import sys
import tempfile

import yaml

WURZEL = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
CI = os.path.join(WURZEL, ".github/workflows/ci.yml")
PAKET = os.path.join(WURZEL, "x/humanity/keeper")
ERLAUBT = os.path.join(WURZEL, ".github/db-tests-uebersprungen.txt")

# Attrappe fuer go: kennt "test -list" und "test -run M [-skip A]" und waehlt
# die Tests aus der Liste wie go test (Suche im Namen).
GO = r'''#!/usr/bin/env python3
import os, re, sys
a = sys.argv[1:]
namen = open(os.environ["NAMEN"]).read().split()
if "-list" in a:
    print("\n".join(namen)); print("ok  \tpaket\t0.1s"); sys.exit()
muster = a[a.index("-run") + 1]
ausser = a[a.index("-skip") + 1] if "-skip" in a else None
# Genau dieser Aufruf: -short etwa liesse Tests weg.
assert a == ["test", "./x/humanity/keeper/", "-run", muster] + (["-skip", ausser] if ausser else []) + ["-count=1", "-v", "-timeout", "10m"], a
assert os.environ["AEQUITAS_TPS_BENCH"] == "1"
datenbank, zweite = os.environ["DATABASE_URL"], os.environ["AEQUITAS_DB_B"]
assert datenbank != zweite and "aeq_ci_" in datenbank and "aeq_ci_" in zweite
skip = set(os.environ["SKIP"].split())
for n in namen:
    if re.search(muster, n) and not (ausser and re.search(ausser, n)):
        print("=== RUN   " + n)
        print(("--- SKIP: " if n in skip else "--- PASS: ") + n + " (0.00s)")
if re.search(muster, os.environ.get("ROT", "\n")):
    print("FAIL"); sys.exit(1)
print("ok  \tpaket\t0.1s")
'''


def fehler(text):
    print("FEHLER: " + text)
    sys.exit(1)


def schritt(job, name):
    treffer = [s for s in job["steps"] if s.get("name") == name]
    if len(treffer) != 1:
        fehler(f"Schritt {name!r} steht {len(treffer)}-mal im Job")
    return treffer[0]


def hochgeladen(teil_job, wo, teil):
    """Name und Dateien des Artefakts, wie upload-artifact sie nimmt."""
    s = [s for s in teil_job["steps"] if s.get("uses", "").startswith("actions/upload-artifact@")]
    if len(s) != 1 or s[0]["with"].get("if-no-files-found") != "error":
        fehler("ein Teil laedt seine Ausgaben nicht genau einmal hoch")
    dateien = [d for muster in s[0]["with"]["path"].split() for d in glob.glob(os.path.join(wo, muster))]
    return s[0]["with"]["name"].replace("${{ matrix.teil }}", teil), dateien


def main():
    ci = yaml.safe_load(open(CI, encoding="utf-8"))["jobs"]
    teil_job, ende = ci["db-tests-teil"], ci["db-tests"]
    teile = teil_job["strategy"]["matrix"]["teil"]

    namen = set()
    for datei in glob.glob(PAKET + "/*_test.go"):
        namen |= set(re.findall(r"^func ((?:Test|Fuzz)\w*)\(", open(datei, encoding="utf-8").read(), re.M))
    namen.discard("TestMain")
    if len(namen) < 3000:
        fehler(f"nur {len(namen)} Tests im Paket gefunden")
    erlaubt = [z.split("#")[0].strip() for z in open(ERLAUBT, encoding="utf-8")]
    erlaubt = [z for z in erlaubt if z]

    ordner = tempfile.mkdtemp()
    try:
        werkzeug = os.path.join(ordner, "bin")
        os.mkdir(werkzeug)
        for name, inhalt in (("go", GO), ("psql", "#!/bin/sh\nexit 0\n")):
            pfad = os.path.join(werkzeug, name)
            open(pfad, "w").write(inhalt)
            os.chmod(pfad, 0o755)
        liste = os.path.join(ordner, "namen")
        open(liste, "w").write("\n".join(sorted(namen)) + "\n")
        umgebung = dict(os.environ, **{k: v for k, v in teil_job["env"].items() if "${{" not in v})
        umgebung.update(PATH=werkzeug + ":" + os.environ["PATH"], NAMEN=liste, SKIP=" ".join(erlaubt),
                        ADMIN_URL="postgres://attrappe", LC_ALL="C.UTF-8")

        def laufen(skript, wo, **mehr):
            return subprocess.run(["bash", "-e", "-c", skript], cwd=wo, env=dict(umgebung, **mehr),
                                  stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True)

        # Jeder Teil auf seinem eigenen Rechner: ein eigener Ordner. Danach
        # legt download-artifact alle Artefakte in einen gemeinsamen.
        herunter = [s["with"] for s in ende["steps"] if s.get("uses", "").startswith("actions/download-artifact@")]
        if len(herunter) != 1 or herunter[0].get("merge-multiple") is not True:
            fehler("db-tests legt die Ausgaben der Teile nicht zusammen")
        sammlung = os.path.join(ordner, "ende", herunter[0]["path"])
        os.makedirs(sammlung)
        artefakte = set()
        for d in ("scripts", ".github"):
            os.symlink(os.path.join(WURZEL, d), os.path.join(ordner, "ende", d))
        wo_gelaufen = collections.defaultdict(list)
        for teil in teile:
            wo = os.path.join(ordner, teil)
            os.mkdir(wo)
            os.symlink(os.path.join(WURZEL, "scripts"), os.path.join(wo, "scripts"))
            r = laufen(schritt(teil_job, "Run the Postgres-backed tests")["run"], wo, TEIL=teil)
            if r.returncode:
                fehler(f"Teil {teil}: Ausgang {r.returncode}\n{r.stdout[-2000:]}")
            artefakt, dateien = hochgeladen(teil_job, wo, teil)
            if artefakt in artefakte or not fnmatch.fnmatch(artefakt, herunter[0]["pattern"]):
                fehler(f"das Artefakt {artefakt} ueberschreibt ein anderes oder wird nicht geholt")
            artefakte.add(artefakt)
            for datei in dateien:
                ziel = os.path.join(sammlung, os.path.basename(datei))
                if os.path.exists(ziel):
                    fehler(f"{os.path.basename(datei)} kommt aus zwei Teilen")
                shutil.copy(datei, ziel)
            for datei in glob.glob(wo + "/out_*.txt"):
                for n in re.findall(r"^=== RUN +(\S+)$", open(datei).read(), re.M):
                    wo_gelaufen[n].append(teil + "/" + os.path.basename(datei)[4:-4])
        doppelt = {n: g for n, g in wo_gelaufen.items() if len(g) > 1}
        if doppelt:
            # Zwei Gruppen duerfen denselben Test nehmen, das kostet nur Zeit.
            print(f"Hinweis: {len(doppelt)} Tests laufen zweimal, etwa {next(iter(doppelt.items()))}")
        fehlt = namen - set(wo_gelaufen)
        if fehlt:
            fehler(f"{len(fehlt)} Tests laufen nirgends, etwa {sorted(fehlt)[:5]}")

        pruefen = schritt(ende, "Jeder Test lief")["run"]
        r = laufen(pruefen, os.path.join(ordner, "ende"))
        if r.returncode:
            fehler(f"db-tests mit allen Teilen: rot\n{r.stdout[-2000:]}")
        print(f"ok: {len(namen)} Tests auf {len(teile)} Rechnern, " +
              ", ".join(f"{t} {sum(any(g.startswith(t + '/') for g in gs) for gs in wo_gelaufen.values())}" for t in teile))

        # MISSBRAUCH: Fehlt irgendeine Datei eines Teils, ist db-tests rot.
        for datei in sorted(os.listdir(sammlung)):
            pfad = os.path.join(sammlung, datei)
            os.rename(pfad, pfad + ".weg")
            if laufen(pruefen, os.path.join(ordner, "ende")).returncode == 0:
                fehler(f"db-tests ist gruen, obwohl {datei} fehlt")
            os.rename(pfad + ".weg", pfad)
        print("ok: jede fehlende Ausgabe macht db-tests rot")

        # MISSBRAUCH: go test ist rot, die Ausgabe sieht aber vollstaendig aus.
        for teil, test in zip(teile, ("TestAnnahmeEinzeln_RealDB", "TestTransferWAL_x", "TestTxRoot_x")):
            if laufen(schritt(teil_job, "Run the Postgres-backed tests")["run"], os.path.join(ordner, teil), TEIL=teil, ROT=test).returncode == 0:
                fehler(f"Teil {teil} ist gruen, obwohl go test rot ist")
        print("ok: ein roter Lauf macht seinen Teil rot")

        # MISSBRAUCH: GitHub wertet einen uebersprungenen Job als bestanden.
        if ende.get("if") != "always()" or ende.get("needs") != "db-tests-teil":
            fehler("db-tests muss mit always() nach db-tests-teil laufen")
        if ende["steps"][0].get("name") != "Alle Teile sind gruen":
            fehler("db-tests prueft nicht zuerst den Ausgang der Teile")
        erster = ende["steps"][0]
        if erster["env"] != {"ERGEBNIS": "${{ needs.db-tests-teil.result }}"}:
            fehler("der erste Schritt liest nicht den Ausgang der Teile")
        # MISSBRAUCH: ein Schritt oder Job, der nicht laeuft oder rot sein darf,
        # oder eine Shell, die Fehler uebergeht.
        for wo, erlaubt_da in [(ende, {"if"}), (teil_job, set())] + [(s, set()) for s in ende["steps"] + teil_job["steps"]]:
            fremd = {"if", "continue-on-error", "shell", "defaults"} & set(wo) - erlaubt_da
            if fremd:
                fehler(f"{sorted(fremd)} in {wo.get('name') or wo.get('uses') or wo.get('needs') or 'db-tests-teil'}")
        if teil_job["strategy"].get("fail-fast") is not False:
            fehler("ein roter Teil bricht die anderen ab")
        for ergebnis, soll in (("success", 0), ("failure", 1), ("cancelled", 1), ("skipped", 1), ("", 1)):
            if laufen(erster["run"], ordner, ERGEBNIS=ergebnis).returncode != soll:
                fehler(f"Teile {ergebnis!r}: erwartet {soll}")
        print("ok: nur gruene Teile machen db-tests gruen")
    finally:
        shutil.rmtree(ordner)


if __name__ == "__main__":
    main()
