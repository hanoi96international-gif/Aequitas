#!/usr/bin/env python3
"""Test ohne Netz fuer den Schritt "Tunnel und Last" in pruefstand-tps-extern.yml.

Laesst den run-Block des Schritts so laufen, wie er in der Workflow-Datei
steht, mit den Werten aus env: (Ausdruecke ${{ ... }} nur aus einer festen
Liste; ein unbekannter Ausdruck ist ein Fehler des Tests). Teil 2 von 2,
damit die Messung auf der Box (nur Teil 1) nicht startet. Attrappen auf PATH:

- ssh beantwortet die Abfragen der Konten und der Container-Adresse und
  spielt den Tunnel: Fuer -L bindet sie den Port selbst. Geht das nicht,
  endet sie wie ssh mit ExitOnForwardFailure=yes mit 255; ohne die Option
  laeuft sie wie ssh ohne Tunnel weiter. Mit -f kehrt sie erst nach dem
  Binden zurueck. Hinter dem Port antwortet ein nachgestellter Pruefknoten.
- sleep wartet nur 0,02 s, damit die 20 Versuche schnell durchlaufen.
- Der Generator (tools/contabo-loadtest/loadtest) schreibt seine Argumente auf.

Faelle:
1. Gutfall: Der Generator laeuft mit dem Port des Tunnels, und der Tunnel
   bindet nur 127.0.0.1.
2. 127.0.0.1:18080, der fruehere feste Port, ist belegt: Der Schritt nimmt
   einen anderen freien Port und laeuft.
3. Ein anderer Prozess belegt den gewaehlten Port, bevor ssh ihn bindet, und
   antwortet dort mit einem gueltigen Status: Der Schritt bricht ab, der
   Generator laeuft nicht, der fremde Prozess bekommt keine Anfrage.
4. Hinter dem Tunnel antwortet etwas ohne Status (HTML): Abbruch nach genau
   20 Versuchen, der Generator laeuft nicht.
5. Hinter dem Tunnel antwortet niemand (die Verbindung schliesst sofort):
   ebenso.
6. Der Status hat keine gueltige Blockhoehe (Text, negativ, true, Komma,
   null, fehlt, kein Objekt): ebenso.

Braucht PyYAML und curl. Aufruf im Repo:
  python3 -I scripts/test_pruefstand_tunnel.py
"""

import json
import os
import re
import shutil
import signal
import socket
import subprocess
import sys
import tempfile
import time

import yaml

WURZEL_REPO = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
WORKFLOW = os.path.join(WURZEL_REPO, ".github", "workflows", "pruefstand-tps-extern.yml")
ZIEL = "172.18.0.5"
AUSDRUECKE = {
    "${{ matrix.teil }}": "2",
    "${{ inputs.generatoren }}": "2",
    "${{ needs.aufbau.outputs.start }}": str(int(time.time()) + 3600),
    "${{ inputs.dauer }}": "40s",
    "${{ inputs.buendel }}": "20",
}
FEHLER_TUNNEL = "::error::Tunnel nicht aufgebaut"
FEHLER_BEREIT = "::error::Pruefknoten antwortet ueber den Tunnel nach 20 Versuchen nicht mit seinem Status"

# Ein Server, der wie ein Pruefknoten antwortet (gueltiger Status). Er
# schreibt jede Anfrage auf und meldet sich bereit, sobald er lauscht.
FREMD = r'''
import http.server, os, sys
adresse, port, prot = sys.argv[1], int(sys.argv[2]), sys.argv[3]
class H(http.server.BaseHTTPRequestHandler):
    def log_message(self, *a):
        pass
    def do_GET(self):
        with open(os.path.join(prot, "fremd_anfragen"), "a") as f:
            f.write(self.path + "\n")
        body = b'{"height": 1}'
        self.send_response(200)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)
    do_POST = do_GET
s = http.server.HTTPServer((adresse, port), H)
with open(os.path.join(prot, "fremd_bereit"), "w") as f:
    f.write("ja")
s.serve_forever()
'''

SSH = r'''#!@PY@ -I
import http.server, json, os, socket, subprocess, sys, time
argv = sys.argv[1:]
prot, modus = os.environ["TUNNEL_PROTOKOLL"], os.environ["TUNNEL_MODUS"]
def notiz(name, text):
    with open(os.path.join(prot, name), "a") as f:
        f.write(text + "\n")
notiz("ssh_aufrufe", json.dumps(argv))
if "-L" not in argv:
    if "konten.csv" in argv[-1]:
        print("adresse,schluessel\n0x01,0x02")
        sys.exit(0)
    if "docker inspect" in argv[-1]:
        print("@ZIEL@")
        sys.exit(0)
    sys.exit(2)
spec = argv[argv.index("-L") + 1]
teile = spec.split(":")
adresse, port = (teile[0], int(teile[1])) if len(teile) == 4 else ("127.0.0.1", int(teile[0]))
notiz("tunnel", spec)
if modus == "weggeschnappt":
    p = subprocess.Popen([sys.executable, "-I", os.environ["TUNNEL_FREMD"], adresse, str(port), prot],
                         start_new_session=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    notiz("pids", str(p.pid))
    for _ in range(500):
        if os.path.exists(os.path.join(prot, "fremd_bereit")):
            break
        time.sleep(0.01)
s = socket.socket()
s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
try:
    s.bind((adresse, port))
    s.listen(16)
except OSError:
    print(f"bind [{adresse}]:{port}: Address already in use", file=sys.stderr)
    if "ExitOnForwardFailure=yes" in argv:
        print("Could not request local forwarding.", file=sys.stderr)
        sys.exit(255)
    s = None
if "-f" in argv and os.fork() > 0:
    os._exit(0)
notiz("pids", str(os.getpid()))
if s is None:
    time.sleep(300)
    sys.exit(0)
if modus == "stumm":
    while True:
        c, _ = s.accept()
        notiz("anfragen", "verbindung")
        c.close()
FALSCH = [b'{"height": "7"}', b'{"height": -1}', b'{"height": true}', b'{"height": 7.0}',
          b'{"height": null}', b'{"hoehe": 7}', b'[7]', b'null']
class H(http.server.BaseHTTPRequestHandler):
    def log_message(self, *a):
        pass
    def do_GET(self):
        notiz("anfragen", self.path)
        if modus == "html":
            body = b"<html>fremd</html>"
        elif modus == "falsch":
            with open(os.path.join(prot, "anfragen")) as f:
                body = FALSCH[(len(f.readlines()) - 1) % len(FALSCH)]
        else:
            body = b'{"height": 7}' if self.path == "/api/status" else b"{}"
        self.send_response(200)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)
    do_POST = do_GET
server = http.server.HTTPServer((adresse, port), H, bind_and_activate=False)
server.socket = s
server.serve_forever()
'''

LOADTEST = """#!/bin/sh
printf '%s\\n' "$@" > "$TUNNEL_PROTOKOLL/loadtest"
[ -s accounts.csv ] && echo da > "$TUNNEL_PROTOKOLL/loadtest_konten"
echo "lauf ok"
"""


def schritt():
    with open(WORKFLOW, encoding="utf-8") as f:
        wf = yaml.safe_load(f)
    for job in wf["jobs"].values():
        for s in job.get("steps", []):
            if s.get("name") == "Tunnel und Last":
                return wf, s
    raise SystemExit("FEHLER: Schritt 'Tunnel und Last' nicht gefunden")


def lesen(pfad):
    try:
        with open(pfad, encoding="utf-8") as f:
            return f.read().splitlines()
    except FileNotFoundError:
        return []


def wert(argumente, name):
    """Der Wert nach dem Schalter name, oder None."""
    i = argumente.index(name) + 1 if name in argumente else len(argumente)
    return argumente[i] if i < len(argumente) else None


def beenden(pids):
    for pid in pids:
        try:
            os.kill(int(pid), signal.SIGTERM)
        except (ProcessLookupError, ValueError):
            pass


def fremd_starten(skript, prot, port):
    """Startet FREMD auf 127.0.0.1:port; None, wenn der Port schon belegt ist."""
    p = subprocess.Popen([sys.executable, "-I", skript, "127.0.0.1", str(port), prot],
                         stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    for _ in range(500):
        if os.path.exists(os.path.join(prot, "fremd_bereit")):
            return p
        if p.poll() is not None:
            return None
        time.sleep(0.01)
    p.kill()
    raise SystemExit("FEHLER: fremder Server startet nicht")


def lauf(wf, step, modus, belegen=None):
    tmp = tempfile.mkdtemp(prefix="tunnel-")
    try:
        prot, binv = os.path.join(tmp, "prot"), os.path.join(tmp, "bin")
        arbeit = os.path.join(tmp, "repo", "tools", "contabo-loadtest")
        for d in (prot, binv, arbeit):
            os.makedirs(d)
        fremd_pfad = os.path.join(tmp, "fremd.py")
        with open(fremd_pfad, "w", encoding="utf-8") as f:
            f.write(FREMD)
        dateien = {
            os.path.join(binv, "ssh"): SSH.replace("@PY@", sys.executable).replace("@ZIEL@", ZIEL),
            os.path.join(binv, "sleep"): "#!/bin/sh\nexec %s 0.02\n" % shutil.which("sleep"),
            os.path.join(arbeit, "loadtest"): LOADTEST,
        }
        for pfad, text in dateien.items():
            with open(pfad, "w", encoding="utf-8") as f:
                f.write(text)
            os.chmod(pfad, 0o755)
        fremd = None
        if belegen is not None:
            os.makedirs(os.path.join(tmp, "belegt"))
            fremd = fremd_starten(fremd_pfad, os.path.join(tmp, "belegt"), belegen)
            if fremd is None:
                with socket.create_connection(("127.0.0.1", belegen), timeout=2):
                    pass  # belegt von einem anderen Prozess: Voraussetzung erfuellt
        env = {k: v for k, v in os.environ.items() if not k.lower().endswith("_proxy")}
        env["PATH"] = binv + os.pathsep + env["PATH"]
        env.update(TUNNEL_MODUS=modus, TUNNEL_PROTOKOLL=prot, TUNNEL_FREMD=fremd_pfad)
        for k, v in wf.get("env", {}).items():
            if "${{" in str(v):
                raise SystemExit(f"FEHLER: Ausdruck im env des Workflows: {k}")
            env[k] = str(v)
        for k, v in step.get("env", {}).items():
            if v not in AUSDRUECKE:
                raise SystemExit(f"FEHLER: unbekannter Ausdruck im env des Schritts: {k}: {v}")
            env[k] = AUSDRUECKE[v]
        skript = os.path.join(tmp, "schritt.sh")
        with open(skript, "w", encoding="utf-8") as f:
            f.write(step["run"])
        # Ausgabe in eine Datei: ssh -f behaelt sie offen wie auf dem Runner.
        with open(os.path.join(tmp, "ausgabe"), "w") as aus:
            try:
                r = subprocess.run(["bash", "-e", skript], cwd=os.path.join(tmp, "repo"), env=env,
                                   stdout=aus, stderr=subprocess.STDOUT, timeout=120)
                code = r.returncode
            except subprocess.TimeoutExpired:
                code = "Zeitgrenze"
        beenden(lesen(os.path.join(prot, "pids")))
        if fremd is not None:
            fremd.kill()
            fremd.wait()
        ssh_l = [json.loads(z) for z in lesen(os.path.join(prot, "ssh_aufrufe")) if "-L" in json.loads(z)]
        return {
            "code": code,
            "ausgabe": "\n".join(lesen(os.path.join(tmp, "ausgabe"))),
            "tunnel": lesen(os.path.join(prot, "tunnel")),
            "ssh_l": ssh_l,
            "loadtest": lesen(os.path.join(prot, "loadtest")),
            "konten": os.path.exists(os.path.join(prot, "loadtest_konten")),
            "anfragen": lesen(os.path.join(prot, "anfragen")),
            "fremd_anfragen": lesen(os.path.join(prot, "fremd_anfragen"))
            + lesen(os.path.join(tmp, "belegt", "fremd_anfragen")),
            "konten_liegen": os.path.exists(os.path.join(arbeit, "accounts.csv")),
        }
    finally:
        shutil.rmtree(tmp, ignore_errors=True)


def main():
    wf, step = schritt()
    if "${{" in step["run"]:
        raise SystemExit("FEHLER: Ausdruck im run-Block des Schritts")
    fehler = []

    def pruefe(fall, bedingung, text, e):
        if not bedingung:
            fehler.append(f"{fall}: {text}\n--- Ausgabe ---\n{e['ausgabe'][-1500:]}\n---")

    def port_des_tunnels(e):
        if len(e["tunnel"]) != 1:
            return None
        m = re.fullmatch(r"127\.0\.0\.1:(\d+):" + re.escape(ZIEL) + r":8080", e["tunnel"][0])
        return int(m.group(1)) if m else None

    def generator_am_tunnel(fall, e):
        p = port_des_tunnels(e)
        pruefe(fall, e["code"] == 0, f"Schritt endet mit {e['code']}", e)
        pruefe(fall, p is not None, f"Tunnel nicht genau einmal an 127.0.0.1 nach {ZIEL}:8080: {e['tunnel']}", e)
        pruefe(fall, len(e["ssh_l"]) == 1 and "-f" in e["ssh_l"][0] and "ExitOnForwardFailure=yes" in e["ssh_l"][0],
               f"ssh fuer den Tunnel ohne -f oder ExitOnForwardFailure=yes: {e['ssh_l']}", e)
        a = e["loadtest"]
        pruefe(fall, (wert(a, "-rpc"), wert(a, "-status")) == (f"http://127.0.0.1:{p}/rpc", f"http://127.0.0.1:{p}/api/status"),
               f"Generator nicht am Port des Tunnels ({p}): {a}", e)
        pruefe(fall, e["konten"] and not e["konten_liegen"], "Konten fehlten beim Generator oder blieben liegen", e)
        pruefe(fall, "Laufzeit zum Pruefknoten" in e["ausgabe"], "keine Laufzeit gemeldet", e)
        return p

    # 1. Gutfall.
    e = lauf(wf, step, "gut")
    generator_am_tunnel("1 Gutfall", e)

    # 2. 18080 belegt.
    e = lauf(wf, step, "gut", belegen=18080)
    p = generator_am_tunnel("2 18080 belegt", e)
    pruefe("2 18080 belegt", p != 18080, "Tunnel auf dem belegten Port 18080", e)
    pruefe("2 18080 belegt", not e["fremd_anfragen"], f"Anfragen an den fremden Server: {e['fremd_anfragen']}", e)

    # 3. Port zwischen Wahl und Binden weggeschnappt.
    e = lauf(wf, step, "weggeschnappt")
    pruefe("3 weggeschnappt", e["code"] not in (0, "Zeitgrenze"), f"Schritt endet mit {e['code']}", e)
    pruefe("3 weggeschnappt", FEHLER_TUNNEL in e["ausgabe"], "keine Meldung zum Tunnel", e)
    pruefe("3 weggeschnappt", not e["loadtest"], "Generator lief", e)
    pruefe("3 weggeschnappt", not e["fremd_anfragen"], f"Anfragen an den fremden Server: {e['fremd_anfragen']}", e)

    # 4.-6. Hinter dem Tunnel kein gueltiger Status.
    for fall, modus in (("4 HTML", "html"), ("5 stumm", "stumm"), ("6 falsche Hoehe", "falsch")):
        e = lauf(wf, step, modus)
        pruefe(fall, e["code"] not in (0, "Zeitgrenze"), f"Schritt endet mit {e['code']}", e)
        pruefe(fall, FEHLER_BEREIT in e["ausgabe"], "keine Meldung nach 20 Versuchen", e)
        pruefe(fall, not e["loadtest"], "Generator lief", e)
        pruefe(fall, len(e["anfragen"]) == 20, f"{len(e['anfragen'])} Versuche statt 20", e)

    if fehler:
        print("\n".join("FEHLER " + f for f in fehler))
        sys.exit(1)
    print("ok: Tunnel und Last (Gutfall, 18080 belegt, Port weggeschnappt, HTML, stumm, falsche Hoehe)")


if __name__ == "__main__":
    main()
