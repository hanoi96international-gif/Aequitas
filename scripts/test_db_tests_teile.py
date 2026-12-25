#!/usr/bin/env python3
"""Die Aufteilung der Datenbank-Tests in der CI (ci.yml, Jobs db-tests-teil und
db-tests): laesst die echten Schritte mit Attrappen fuer go und psql laufen und
prueft, dass jeder Test des Pakets auf genau einem Rechner laeuft und dass der
Job db-tests rot wird, wenn ein Teil fehlt, rot ist oder uebersprungen wurde.
Ebenso, dass die Tests zum Quantengeld im neuen Format der Wurzel laufen
(quanten-neues-format) und db-tests ohne diesen Job rot ist.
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
neu = os.environ.get("AEQUITAS_TEST_WURZEL_JE_EINTRAG") == "1"
assert a == ["test", "./x/humanity/keeper/", "-run", muster] + (["-skip", ausser] if ausser else []) + ["-count=1", "-v", "-timeout", "20m" if neu else "10m"], a
assert os.environ["AEQUITAS_TPS_BENCH"] == "1"
datenbank, zweite = os.environ["DATABASE_URL"], os.environ["AEQUITAS_DB_B"]
name = "aequitas_ci" if neu else "aeq_ci_"
assert datenbank != zweite and name in datenbank and name in zweite
skip, teil_skip = set(os.environ["SKIP"].split()), os.environ.get("TEIL_SKIP")
for n in namen:
    if re.search(muster, n) and not (ausser and re.search(ausser, n)):
        print("=== RUN   " + n)
        print(("--- SKIP: " if n in skip else "--- PASS: ") + n + " (0.00s)")
        if n == teil_skip:
            print("    --- SKIP: " + n + "/teil (0.00s)")
rot = os.environ.get("ROT", "")
if rot in namen and re.search(muster, rot) and not (ausser and re.search(ausser, rot)):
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


def gleich(was, ist, soll):
    if ist != soll:
        fehler(f"{was}: {ist}\nerwartet: {soll}")


def kurz(s):
    """Ein Schritt: Name und env, oder Action ohne Version und with. Mehr steht nicht da."""
    erlaubt = ({"name", "run"}, "env") if "run" in s else ({"uses"}, "with")
    if set(s) - {erlaubt[1]} != erlaubt[0]:
        fehler(f"unerwartet im Schritt {s.get('name') or s.get('uses')}: {sorted(set(s) - {erlaubt[1]} ^ erlaubt[0])}")
    return s.get("name") or s["uses"].split("@")[0], s.get(erlaubt[1])


def hochgeladen(teil_job, wo, teil):
    """Name und Dateien des Artefakts, wie upload-artifact sie nimmt."""
    s = [s for s in teil_job["steps"] if s.get("uses", "").startswith("actions/upload-artifact@")]
    if len(s) != 1:
        fehler("ein Teil laedt seine Ausgaben nicht genau einmal hoch")
    dateien = [d for muster in s[0]["with"]["path"].split() for d in glob.glob(os.path.join(wo, muster))]
    return s[0]["with"]["name"].replace("${{ matrix.teil }}", teil), dateien


def gleichnamige(dateien):
    """(Datei, Kennung) jedes Jobs, der wie die Pflichtpruefung db-tests heisst oder
    heissen kann, ausser ihr selbst. Einen Ausdruck rechnet GitHub erst beim Lauf
    aus: Vom ersten bis zum letzten zaehlt der Name als jeder Text. Auch eine
    genaue Kopie ist einer zu viel."""
    for datei, jobs in dateien.items():
        for kennung, job in jobs.items():
            name = "".join(".*" if t.startswith("${{") else re.escape(t) for t in re.split(r"(\$\{\{.*\}\})", str(job.get("name", kennung)), flags=re.S))
            if (kennung == "db-tests" or re.fullmatch(name, "db-tests", re.S)) and (datei, kennung) != (CI, "db-tests"):
                yield datei, kennung


def main():
    ganz = yaml.safe_load(open(CI, encoding="utf-8"))
    ci = ganz["jobs"]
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

        # MISSBRAUCH: go test ist in einer Gruppe rot, die Ausgabe sieht aber
        # vollstaendig aus. In jeder Gruppe einmal, mit einem Test, den nur sie hat.
        gruppen = sorted({g for gs in wo_gelaufen.values() for g in gs})
        for gruppe in gruppen:
            teil = gruppe.split("/")[0]
            test = next((n for n, gs in sorted(wo_gelaufen.items()) if gs == [gruppe]), None)
            if test is None:
                fehler(f"die Gruppe {gruppe} hat keinen Test fuer sich")
            r = laufen(schritt(teil_job, "Run the Postgres-backed tests")["run"], os.path.join(ordner, teil), TEIL=teil, ROT=test)
            if r.returncode == 0 or f"===== {gruppe.split('/')[1]}: fehlgeschlagene Tests" not in r.stdout:
                fehler(f"Teil {teil} ist gruen, obwohl go test in {gruppe} rot ist")
        print(f"ok: ein roter Lauf macht seinen Teil rot, in jeder der {len(gruppen)} Gruppen")

        # Das neue Format der Wurzel: Jeder Test, der Quanten, KontoAnsicht oder
        # KeinEntzug im Namen hat oder in einer Datei *quanten*_test.go steht,
        # laeuft dort genau einmal.
        soll = {n for n in namen if re.search("^Test.*(Quanten|KontoAnsicht|KeinEntzug)", n)}
        for datei in glob.glob(PAKET + "/*quanten*_test.go"):
            soll |= set(re.findall(r"^func (Test\w*)\(", open(datei, encoding="utf-8").read(), re.M))
        neu, lief = ci["quanten-neues-format"], collections.Counter()
        fest = {k: v for k, v in neu["env"].items() if "${{" not in v}
        lauf = schritt(neu, "Tests im neuen Format")["run"]
        for m in neu["strategy"]["matrix"]["include"]:
            wahl = dict(fest, MUSTER=m["muster"], AUSSER=m["ausser"], SKIP="")
            wo = os.path.join(ordner, "neu-" + m["teil"])
            os.mkdir(wo)
            r = laufen(lauf, wo, **wahl)
            if r.returncode:
                fehler(f"neues Format, {m['teil']}: Ausgang {r.returncode}\n{r.stdout[-2000:]}")
            hier = re.findall(r"^=== RUN +(\S+)$", open(wo + "/aus.txt").read(), re.M)
            lief.update(hier)
            # MISSBRAUCH: ein roter, ein uebersprungener oder gar kein Test.
            for was, mehr in (("rot", {"ROT": hier[0]}), ("uebersprungen", {"SKIP": hier[0]}),
                              ("in einem Teiltest uebersprungen", {"TEIL_SKIP": hier[0]}), ("leer", {"MUSTER": "^GibtEsNicht$"})):
                if laufen(lauf, wo, **dict(wahl, **mehr)).returncode == 0:
                    fehler(f"neues Format, {m['teil']}: gruen, obwohl ein Test {was} ist")
        if soll - set(lief) or max(lief.values()) > 1:
            fehler(f"neues Format: es fehlen {sorted(soll - set(lief))[:5]}, doppelt {[n for n, z in lief.items() if z > 1][:5]}")
        print(f"ok: {len(lief)} Tests im neuen Format der Wurzel, rot bei Fehler, Ueberspringen und leerer Auswahl")

        # MISSBRAUCH: GitHub wertet einen uebersprungenen Job als bestanden.
        if ende.get("if") != "always()" or ende.get("needs") != ["db-tests-teil", "quanten-neues-format"]:
            fehler("db-tests muss mit always() nach db-tests-teil und quanten-neues-format laufen")
        erster = ende["steps"][0]
        # MISSBRAUCH: ein Schritt oder Job, der nicht laeuft, rot sein darf, in
        # einer anderen Shell laeuft oder anderen Code prueft. Deshalb steht
        # hier, was da sein darf, nicht, was fehlen muss.
        gleich("der Job db-tests-teil", set(teil_job), {"runs-on", "timeout-minutes", "strategy", "services", "env", "steps"})
        gleich("der Job db-tests", set(ende), {"needs", "if", "runs-on", "timeout-minutes", "steps"})
        gleich("der Job quanten-neues-format", set(neu), {"runs-on", "timeout-minutes", "strategy", "services", "env", "steps"})
        gleich("runs-on", {j["runs-on"] for j in (teil_job, neu, ende)}, {"ubuntu-latest"})
        gleich("services im neuen Format", neu["services"], teil_job["services"])
        gleich("strategy im neuen Format", (set(neu["strategy"]), neu["strategy"]["fail-fast"], set(neu["strategy"]["matrix"])),
               ({"fail-fast", "matrix"}, False, {"include"}))
        gleich("env am Job quanten-neues-format", neu["env"], {
            "DATABASE_URL": "postgres://postgres:postgres@localhost:5432/aequitas_ci?sslmode=disable",
            "AEQUITAS_DB_B": "postgres://postgres:postgres@localhost:5432/aequitas_ci_b?sslmode=disable",
            "AEQUITAS_TPS_BENCH": "1", "AEQUITAS_TEST_WURZEL_JE_EINTRAG": "1",
            "MUSTER": "${{ matrix.muster }}", "AUSSER": "${{ matrix.ausser }}"})
        gleich("die Schritte von quanten-neues-format", [kurz(s) for s in neu["steps"]], [
            ("actions/checkout", None), ("actions/setup-go", {"go-version-file": "go.mod"}), ("Tests im neuen Format", None)])
        gleich("services", teil_job["services"], {"postgres": {
            "image": "postgres:16-alpine", "env": {"POSTGRES_PASSWORD": "postgres", "POSTGRES_DB": "aequitas_ci"}, "ports": ["5432:5432"],
            "options": '--health-cmd "pg_isready -U postgres" --health-interval 5s --health-timeout 5s --health-retries 10'}})
        gleich("strategy", teil_job["strategy"], {"fail-fast": False, "matrix": {"teil": teile}})
        gleich("env am Job db-tests-teil", teil_job["env"], {
            "DATABASE_URL": "postgres://postgres:postgres@localhost:5432/aequitas_ci?sslmode=disable",
            "AEQUITAS_TPS_BENCH": "1", "TEIL": "${{ matrix.teil }}"})
        if {"defaults", "env"} & set(ganz):
            fehler("defaults oder env gelten fuer die ganze Datei, auch fuer db-tests")
        gleich("die Schritte von db-tests-teil", [kurz(s) for s in teil_job["steps"]], [
            ("actions/checkout", None), ("actions/setup-go", {"go-version-file": "go.mod"}),
            ("Run the Postgres-backed tests", {"ADMIN_URL": "postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable"}),
            ("actions/upload-artifact", {"name": "db-tests-${{ matrix.teil }}", "path": "alle_*.txt\nout_*.txt\n",
                                         "if-no-files-found": "error", "overwrite": True, "retention-days": 30})])
        gleich("die Schritte von db-tests", [kurz(s) for s in ende["steps"]], [
            ("Alle Teile sind gruen", {"ERGEBNIS": "${{ needs.db-tests-teil.result }}", "NEUES_FORMAT": "${{ needs.quanten-neues-format.result }}"}), ("actions/checkout", None),
            ("actions/download-artifact", {"pattern": "db-tests-*", "path": "teile", "merge-multiple": True}),
            ("Jeder Test lief", None)])
        # Jede Action steht mit derselben Fassung da wie in den anderen Jobs.
        fassungen = collections.defaultdict(set)
        for s in (s for job in ci.values() for s in job.get("steps", []) if "uses" in s):
            fassungen[s["uses"].split("@")[0]].add(s["uses"])
        gleich("Actions in mehreren Fassungen", {a: sorted(f) for a, f in fassungen.items() if len(f) > 1}, {})
        # MISSBRAUCH: ein zweiter Job mit dem Namen der Pflichtpruefung.
        for kennung, job, soll in (
                ("db-tests", ende, 1), ("a", dict(ende, name="db-tests"), 1), ("db-tests", {"name": "b"}, 1), ("db-tests", {"uses": "./b.yml"}, 1),
                ("a", {"name": "db-${{ matrix.x }}"}, 1), ("a", {"name": "${{ format('}}{0}', 1) }}"}, 1), ("a", {"name": "d${{ 1 }}-${{ 2 }}s"}, 1),
                ("db-tests-teil", teil_job, 0), ("a", {"name": "db-tests ${{ matrix.x }}"}, 0), ("a", {}, 0)):
            gleich(f"zweiter Job {kennung}: {job.get('name')}", list(gleichnamige({CI: ci, "x.yml": {kennung: job}})), [("x.yml", kennung)] * soll)
        alle = {d: yaml.safe_load(open(d, encoding="utf-8"))["jobs"] for d in glob.glob(os.path.join(WURZEL, ".github/workflows/*.y*ml"))}
        gleich("noch ein Job heisst db-tests", list(gleichnamige(alle)), [])
        for ergebnis, soll in (("success", 0), ("failure", 1), ("cancelled", 1), ("skipped", 1), ("", 1)):
            for alt, form in ((ergebnis, "success"), ("success", ergebnis)):
                if laufen(erster["run"], ordner, ERGEBNIS=alt, NEUES_FORMAT=form).returncode != soll:
                    fehler(f"Teile {alt!r}, neues Format {form!r}: erwartet {soll}")
        print("ok: nur gruene Teile machen db-tests gruen")
    finally:
        shutil.rmtree(ordner)


if __name__ == "__main__":
    main()
