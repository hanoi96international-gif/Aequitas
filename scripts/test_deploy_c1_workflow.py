#!/usr/bin/env python3
"""Die Workflows rufen deploy/deploy-c1.sh nur mit dem Commit ihres Laufs.

Geprueft an deploy-c1.yml und neustart-bei-null.yml (Plan in docs/OFFEN.md,
Deploy, 11.12.2026):
  - deploy-c1.sh und rueckrollen-c1.sh laufen nur ueber .github/neustart/fern.sh
    (nie als ssh ... bash -s < Skript), deploy-c1.sh immer mit
    SOLL=$GITHUB_SHA;
  - deploy-c1.yml gibt beiden dieselbe Nummer des Laufs mit (DEPLOY_LAUF):
    Zurueckgenommen wird nur auf ein Image, das sich dieser Lauf gemerkt hat;
  - der Job c1 laeuft nur auf main und endet, bevor die BREMSE des Waechters
    fuer "Wurzel je Eintrag" ablaeuft;
  - die Ausnahme ohne Schutz gegen Rueckschritt ist eine Eingabe nur fuer den
    Start von Hand (ja/nein, Vorgabe nein), kommt als Umgebung in den Schritt
    und steht im Namen des Laufs;
  - nach dem Deploy prueft pruefe-knoten.sh den Stand mit $GITHUB_SHA;
  - danach prueft proxy-aufloesbar.sh ueber fern.sh, dass der Knoten seinen
    Proxy findet (docs/OFFEN.md Nr. 133, E9), ohne Ruecknahme: der Schritt
    steht nach der Nachkontrolle und vor der Ruecknahme, laeuft nur nach
    Erfolg, macht den Lauf bei einem Fehler rot (kein continue-on-error, weder
    am Schritt noch am Job), und die Ruecknahme haengt nicht an ihm.
"""
import pathlib
import re
import sys

import yaml

WURZEL = pathlib.Path(__file__).resolve().parent.parent
WF = WURZEL / ".github" / "workflows"
fehler = []


def pruefe(bedingung, text):
    if not bedingung:
        fehler.append(text)


def laden(name):
    return yaml.safe_load((WF / name).read_text())


def schritte(wf):
    for job_name, job in (wf.get("jobs") or {}).items():
        for s in job.get("steps") or []:
            yield job_name, s


d = laden("deploy-c1.yml")
an = d.get("on", d.get(True)) or {}
c1 = d["jobs"]["c1"]
pruefe(c1.get("if") == "github.ref == 'refs/heads/main'", "deploy-c1.yml: Job c1 ohne if: github.ref == 'refs/heads/main'")
pruefe(c1.get("environment") == "produktion", "deploy-c1.yml: Job c1 nicht in der Umgebung produktion")
waechter = (WURZEL / ".github/neustart/quanten-w-je-eintrag-nicht-verpasst.sh").read_text()
bremse = int((re.findall(r"^BREMSE=(\d+)$", waechter, re.M) or ["0"])[0])
pruefe(0 < int(c1.get("timeout-minutes") or 0) * 60 < bremse,
       "deploy-c1.yml: der Job c1 darf laenger dauern als die BREMSE vor dem Stichtag Wurzel je Eintrag")
eingabe = ((an.get("workflow_dispatch") or {}).get("inputs") or {}).get("ohne_rueckschritt_schutz") or {}
pruefe(eingabe.get("type") == "choice" and eingabe.get("options") == ["nein", "ja"] and eingabe.get("default") == "nein",
       "deploy-c1.yml: Eingabe ohne_rueckschritt_schutz nicht choice [nein, ja] mit Vorgabe nein")
name = d.get("run-name") or ""
pruefe("inputs.ohne_rueckschritt_schutz == 'ja'" in name and "OHNE Schutz gegen Rueckschritt" in name,
       "deploy-c1.yml: run-name nennt die Ausnahme nicht")
st = {s.get("id"): s for _, s in schritte(d) if s.get("id")}
aus = st.get("ausrollen") or {}
pruefe('fern.sh "$C1" "SOLL=$GITHUB_SHA OHNE_RUECKSCHRITT_SCHUTZ=$A DEPLOY_LAUF=$GITHUB_RUN_ID-$GITHUB_RUN_ATTEMPT" deploy/deploy-c1.sh' in aus.get("run", ""),
       "deploy-c1.yml: ausrollen ruft deploy-c1.sh nicht mit SOLL, Ausnahme und Nummer des Laufs ueber fern.sh")
pruefe((aus.get("env") or {}).get("AUSNAHME") == "${{ inputs.ohne_rueckschritt_schutz }}" and "${{" not in aus.get("run", ""),
       "deploy-c1.yml: die Ausnahme kommt nicht als Umgebung in den Schritt (oder ein Ausdruck steht im Skript)")
pruefe('if [ "$AUSNAHME" = ja ]; then A=ja; else A=nein; fi' in aus.get("run", ""),
       "deploy-c1.yml: die Ausnahme wird nicht auf ja oder nein abgebildet")
pruefe((st.get("hoehe") or {}).get("run", "").strip() == 'bash deploy/pruefe-knoten.sh http://$C1:8080 "$GITHUB_SHA"',
       "deploy-c1.yml: die Nachkontrolle prueft den Stand nicht mit $GITHUB_SHA")
pruefe((st.get("zurueck") or {}).get("run", "").strip()
       == 'bash .github/neustart/fern.sh "$C1" "DEPLOY_LAUF=$GITHUB_RUN_ID-$GITHUB_RUN_ATTEMPT" deploy/rueckrollen-c1.sh',
       "deploy-c1.yml: Ruecknahme nicht ueber fern.sh mit der Nummer dieses Laufs")
proxy = st.get("proxy") or {}
pruefe(proxy.get("run", "").strip() == 'bash .github/neustart/fern.sh "$C1" "" deploy/proxy-aufloesbar.sh',
       "deploy-c1.yml: kein Schritt proxy, der deploy/proxy-aufloesbar.sh ueber fern.sh ausfuehrt")
pruefe("if" not in proxy, "deploy-c1.yml: der Schritt proxy laeuft nicht nur nach Erfolg (eigene Bedingung)")
pruefe("continue-on-error" not in proxy and "continue-on-error" not in c1,
       "deploy-c1.yml: ein Fehler im Schritt proxy macht den Lauf nicht rot (continue-on-error)")
pruefe("proxy" not in str((st.get("zurueck") or {}).get("if", "")),
       "deploy-c1.yml: die Ruecknahme haengt am Schritt proxy (ein fehlender Name haengt nicht an der Version)")
ids = [s.get("id") for s in c1.get("steps") or []]
pruefe(all(i in ids for i in ("hoehe", "proxy", "zurueck")) and ids.index("hoehe") < ids.index("proxy") < ids.index("zurueck"),
       "deploy-c1.yml: der Schritt proxy steht nicht zwischen Nachkontrolle (hoehe) und Ruecknahme (zurueck)")

n = laden("neustart-bei-null.yml")
start = [s.get("run", "") for s in n["jobs"]["starten-c1"]["steps"]]
i_deploy = next((i for i, r in enumerate(start) if "deploy/deploy-c1.sh" in r), -1)
i_starten = next((i for i, r in enumerate(start) if "starten.sh" in r), -1)
i_pruefen = next((i for i, r in enumerate(start) if "pruefe-knoten.sh" in r), -1)
pruefe(i_deploy >= 0 and 'fern.sh 84.247.160.213 "SOLL=$GITHUB_SHA" deploy/deploy-c1.sh' in start[i_deploy],
       "neustart-bei-null.yml: deploy-c1.sh nicht mit SOLL=$GITHUB_SHA ueber fern.sh")
pruefe(i_pruefen > i_starten >= 0 and start[i_pruefen].strip().endswith('"$GITHUB_SHA"'),
       "neustart-bei-null.yml: keine Nachkontrolle mit $GITHUB_SHA nach starten.sh")

# Kein Workflow ruft die drei Skripte anders auf.
for p in sorted(WF.glob("*.yml")):
    for job, s in schritte(yaml.safe_load(p.read_text()) or {}):
        for z in s.get("run", "").splitlines():
            for skript in ("deploy/deploy-c1.sh", "deploy/rueckrollen-c1.sh", "deploy/proxy-aufloesbar.sh"):
                if skript in z and "fern.sh" not in z:
                    fehler.append(f"{p.name} ({job}): {skript} nicht ueber fern.sh: {z.strip()}")
            if "deploy/deploy-c1.sh" in z and "fern.sh" in z and '"SOLL=$GITHUB_SHA' not in z:
                fehler.append(f"{p.name} ({job}): deploy-c1.sh ohne SOLL=$GITHUB_SHA: {z.strip()}")

for f in fehler:
    print("FEHLER:", f)
if not fehler:
    print("Deploy-Workflows: SOLL des Laufs, nur main, Ausnahme nur von Hand, Nachkontrolle mit dem Commit, Proxy ohne Ruecknahme")
sys.exit(1 if fehler else 0)
