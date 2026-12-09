#!/usr/bin/env python3
"""Test ohne Netz fuer den Schritt "Tunnel und Last" in pruefstand-tps-extern.yml.

Laesst den run-Block des Schritts so laufen, wie er in der Workflow-Datei
steht, mit den Werten aus env: (Ausdruecke ${{ ... }} nur aus einer festen
Liste; ein unbekannter Ausdruck ist ein Fehler des Tests). Teil 2 von 2,
damit die Messung auf der Box (nur Teil 1) nicht startet. Attrappen auf PATH:

- ssh beantwortet die Abfragen der Konten und der Container-Adresse und
  spielt den Tunnel: Fuer -L bindet sie den Port selbst. Geht das nicht,
  endet sie wie ssh mit ExitOnForwardFailure=yes mit 255; ohne die Option
  laeuft sie wie ssh ohne Tunnel weiter. Mit -M -S legt sie danach den
  Steuer-Socket an, mit -f kehrt sie erst dann zurueck. "-O check" und
  "-O exit" gehen wie bei ssh ueber den Steuer-Socket; nach "-O exit" sind
  Port und Socket frei. Hinter dem Port antwortet ein nachgestellter
  Pruefknoten. Mit TUNNEL_SSH_HAENGT=n haengt der n-te Aufruf zur Box beim
  Verbindungsaufbau: Mit ConnectTimeout von 1 bis 30 s endet er wie ssh mit
  255 (hier ohne die Wartezeit), ohne die Option haengt er.
- sleep wartet nur 0,02 s, damit die 20 Versuche schnell durchlaufen.
- Der Generator (tools/contabo-loadtest/loadtest) schreibt seine Argumente auf.

Faelle:
1. Gutfall: Der Generator laeuft mit dem Port des Tunnels, und der Tunnel
   bindet nur 127.0.0.1. Nach der Last kommt "-O check", am Ende "-O exit",
   und danach sind Port und Steuer-Socket frei.
2. 127.0.0.1:18080, der fruehere feste Port, ist belegt: Der Schritt nimmt
   einen anderen freien Port und laeuft.
3. Ein anderer Prozess belegt den gewaehlten Port, bevor ssh ihn bindet, und
   antwortet dort mit einem gueltigen Status: Der Schritt bricht ab, der
   Generator laeuft nicht, der fremde Prozess bekommt keine Anfrage.
4. Hinter dem Tunnel antwortet etwas ohne Status (HTML): Abbruch nach genau
   20 Versuchen, der Generator laeuft nicht, der Tunnel ist danach beendet.
5. Hinter dem Tunnel antwortet niemand (die Verbindung schliesst sofort):
   ebenso.
6. Der Status hat keine gueltige Blockhoehe (Text, negativ, true, Komma,
   null, fehlt, kein Objekt): ebenso.
7. Die erste und die dritte Anfrage an den Status bleiben ohne Antwort: Jede
   wartet hoechstens 3 s, der Schritt laeuft durch.
8. Blockhoehe 0: wie der Gutfall.
9. bis 11. Der erste, zweite oder dritte ssh-Aufruf zur Box haengt beim
   Verbindungsaufbau: Der Schritt bricht ab, statt zu haengen, und der
   Generator laeuft nicht.
12. Der Tunnel endet waehrend der Last, und ein anderer Prozess bindet seinen
   Port: Der Schritt endet mit Fehler.
Dazu: Jeder ssh-Aufruf zur Box in der Workflow-Datei setzt ConnectTimeout
von 1 bis 30 s; ein Selbsttest zeigt, was diese Suche findet.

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
FEHLER_BEENDET = "::error::Tunnel waehrend der Last beendet, das Ergebnis gilt nicht"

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
import http.server, json, os, socket, subprocess, sys, threading, time
argv = sys.argv[1:]
prot, modus = os.environ["TUNNEL_PROTOKOLL"], os.environ["TUNNEL_MODUS"]
def notiz(name, text):
    with open(os.path.join(prot, name), "a") as f:
        f.write(text + "\n")
def wert(schalter):
    return argv[argv.index(schalter) + 1] if schalter in argv else None
notiz("pids", str(os.getpid()))
notiz("ssh_aufrufe", json.dumps(argv))
steuer = wert("-S")
if "-O" in argv:
    befehl = wert("-O")
    c = socket.socket(socket.AF_UNIX)
    try:
        c.connect(steuer)
        c.sendall(befehl.encode())
        antwort = c.recv(64).decode()
    except OSError as e:
        print(f"Control socket connect({steuer}): {e.strerror}", file=sys.stderr)
        sys.exit(255)
    print(f"Master running (pid={antwort})" if befehl == "check" else "Exit request sent.", file=sys.stderr)
    sys.exit(0)
with open(os.path.join(prot, "ssh_aufrufe")) as f:
    nummer = sum(1 for z in f if "-O" not in json.loads(z))
if str(nummer) == os.environ["TUNNEL_SSH_HAENGT"]:
    grenze = [argv[i + 1].split("=", 1)[1] for i in range(len(argv) - 1)
              if argv[i] == "-o" and argv[i + 1].startswith("ConnectTimeout=")]
    if grenze and grenze[0].isdigit() and 1 <= int(grenze[0]) <= 30:
        print("Connection timed out during banner exchange", file=sys.stderr)
        sys.exit(255)
    time.sleep(3600)
if "-L" not in argv:
    if "konten.csv" in argv[-1]:
        print("adresse,schluessel\n0x01,0x02")
        sys.exit(0)
    if "docker inspect" in argv[-1]:
        print("@ZIEL@")
        sys.exit(0)
    sys.exit(2)
spec = wert("-L")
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
st = None
if s is not None and "-M" in argv and steuer:
    st = socket.socket(socket.AF_UNIX)
    st.bind(steuer)
    st.listen(4)
if "-f" in argv and os.fork() > 0:
    os._exit(0)
notiz("pids", str(os.getpid()))
if s is None:
    time.sleep(300)
    sys.exit(0)
notiz("tunnel_pid", str(os.getpid()))
def steuern():
    while True:
        c, _ = st.accept()
        if c.recv(64) == b"exit":
            s.close()
            os.unlink(steuer)
            c.sendall(b"ok")
            os._exit(0)
        c.sendall(str(os.getpid()).encode())
        c.close()
if st is not None:
    threading.Thread(target=steuern, daemon=True).start()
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
        with open(os.path.join(prot, "anfragen")) as f:
            n = len(f.readlines())
        if modus == "haengt" and n % 2 == 1:
            time.sleep(3600)
            return
        if modus == "html":
            body = b"<html>fremd</html>"
        elif modus == "falsch":
            body = FALSCH[(n - 1) % len(FALSCH)]
        elif self.path != "/api/status":
            body = b"{}"
        else:
            body = b'{"height": 0}' if modus == "null" else b'{"height": 7}'
        self.send_response(200)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)
    do_POST = do_GET
server = http.server.ThreadingHTTPServer((adresse, port), H, bind_and_activate=False)
server.socket = s
server.serve_forever()
'''

# Im Modus "stirbt" beendet der Generator den Tunnel hart (wie ein Abbruch
# der Verbindung) und laesst einen fremden Server dessen Port binden.
LOADTEST = r'''#!@PY@ -I
import os, signal, socket, subprocess, sys, time
argv = sys.argv[1:]
prot = os.environ["TUNNEL_PROTOKOLL"]
with open(os.path.join(prot, "loadtest"), "w") as f:
    f.write("".join(a + "\n" for a in argv))
if os.path.isfile("accounts.csv") and os.path.getsize("accounts.csv") > 0:
    with open(os.path.join(prot, "loadtest_konten"), "w") as f:
        f.write("da\n")
if os.environ["TUNNEL_MODUS"] == "stirbt":
    with open(os.path.join(prot, "tunnel_pid")) as f:
        os.kill(int(f.read()), signal.SIGKILL)
    port = int(argv[argv.index("-rpc") + 1].split(":")[2].split("/")[0])
    for _ in range(500):
        probe = socket.socket()
        probe.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        try:
            probe.bind(("127.0.0.1", port))
            break
        except OSError:
            time.sleep(0.01)
        finally:
            probe.close()
    p = subprocess.Popen([sys.executable, "-I", os.environ["TUNNEL_FREMD"], "127.0.0.1", str(port), prot],
                         start_new_session=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    with open(os.path.join(prot, "pids"), "a") as f:
        f.write(f"{p.pid}\n")
    for _ in range(500):
        if os.path.exists(os.path.join(prot, "fremd_bereit")):
            break
        time.sleep(0.01)
print("lauf ok")
'''

# Ein Aufruf von ssh als Befehl; nicht ssh-keyscan, ssh-keygen oder ~/.ssh.
SSH_AUFRUF = re.compile(r"(?<![\w./-])ssh(?=\s)")


def ssh_ohne_grenze(wf):
    """Aufrufe von ssh zur Box in den run-Bloecken ohne ConnectTimeout von 1 bis 30 s.

    Gibt die Funde und die Zahl der geprueften Aufrufe zurueck. Steuerbefehle
    (-O) gehen an den lokalen Steuer-Socket, nicht zur Box; Kommentarzeilen
    zaehlen nicht. Fortgesetzte Zeilen (\\ am Ende) gelten als eine Zeile.
    """
    funde, geprueft = [], 0
    for name, job in wf["jobs"].items():
        for s in job.get("steps", []):
            text = re.sub(r"\\\n\s*", " ", s.get("run", ""))
            for zeile in text.splitlines():
                if zeile.strip().startswith("#"):
                    continue
                stellen = [m.start() for m in SSH_AUFRUF.finditer(zeile)] + [len(zeile)]
                for a, b in zip(stellen, stellen[1:]):
                    teil = zeile[a:b]
                    if re.search(r"\s-O\s", teil):
                        continue
                    geprueft += 1
                    m = re.search(r"\s-o ConnectTimeout=(\d+)\s", teil + " ")
                    if not (m and 1 <= int(m.group(1)) <= 30):
                        funde.append(f"{name}/{s.get('name')}: {teil.strip()[:90]}")
    return funde, geprueft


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


def port_aus(spec):
    """Der lokale Port aus dem Wert von -L (mit oder ohne Bindeadresse), oder None."""
    teile = spec.split(":")
    try:
        return int(teile[1] if len(teile) == 4 else teile[0])
    except (IndexError, ValueError):
        return None


def frei(port):
    """True, wenn auf 127.0.0.1:port niemand lauscht."""
    s = socket.socket()
    s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
    try:
        s.bind(("127.0.0.1", port))
        return True
    except OSError:
        return False
    finally:
        s.close()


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


def lauf(wf, step, modus, belegen=None, haengt=0, zeitgrenze=120):
    tmp = tempfile.mkdtemp(prefix="tunnel-")
    prot, binv = os.path.join(tmp, "prot"), os.path.join(tmp, "bin")
    fremd = lauf_p = None
    try:
        arbeit = os.path.join(tmp, "repo", "tools", "contabo-loadtest")
        for d in (prot, binv, arbeit):
            os.makedirs(d)
        fremd_pfad = os.path.join(tmp, "fremd.py")
        with open(fremd_pfad, "w", encoding="utf-8") as f:
            f.write(FREMD)
        dateien = {
            os.path.join(binv, "ssh"): SSH.replace("@PY@", sys.executable).replace("@ZIEL@", ZIEL),
            os.path.join(binv, "sleep"): "#!/bin/sh\nexec %s 0.02\n" % shutil.which("sleep"),
            os.path.join(arbeit, "loadtest"): LOADTEST.replace("@PY@", sys.executable),
        }
        for pfad, text in dateien.items():
            with open(pfad, "w", encoding="utf-8") as f:
                f.write(text)
            os.chmod(pfad, 0o755)
        if belegen is not None:
            os.makedirs(os.path.join(tmp, "belegt"))
            fremd = fremd_starten(fremd_pfad, os.path.join(tmp, "belegt"), belegen)
            if fremd is None:
                with socket.create_connection(("127.0.0.1", belegen), timeout=2):
                    pass  # belegt von einem anderen Prozess: Voraussetzung erfuellt
        env = {k: v for k, v in os.environ.items() if not k.lower().endswith("_proxy")}
        env["PATH"] = binv + os.pathsep + env["PATH"]
        env.update(TUNNEL_MODUS=modus, TUNNEL_PROTOKOLL=prot, TUNNEL_FREMD=fremd_pfad,
                   TUNNEL_SSH_HAENGT=str(haengt), TMPDIR=tmp)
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
        # Eigene Prozessgruppe, damit am Ende nichts aus dem Lauf uebrig bleibt.
        with open(os.path.join(tmp, "ausgabe"), "w") as aus:
            lauf_p = subprocess.Popen(["bash", "-e", skript], cwd=os.path.join(tmp, "repo"), env=env,
                                      stdout=aus, stderr=subprocess.STDOUT, start_new_session=True)
            try:
                code = lauf_p.wait(timeout=zeitgrenze)
            except subprocess.TimeoutExpired:
                code = "Zeitgrenze"
        aufrufe = [json.loads(z) for z in lesen(os.path.join(prot, "ssh_aufrufe"))]
        ssh_l = [a for a in aufrufe if "-L" in a]
        tunnel = lesen(os.path.join(prot, "tunnel"))
        steuer = [wert(a, "-S") for a in ssh_l if wert(a, "-S")]
        ergebnis = {
            "code": code,
            "ausgabe": "\n".join(lesen(os.path.join(tmp, "ausgabe"))),
            "tunnel": tunnel,
            "ssh_l": ssh_l,
            "netz": [a for a in aufrufe if "-O" not in a],
            "befehle": [wert(a, "-O") for a in aufrufe if "-O" in a],
            "befehle_am_socket": all(wert(a, "-S") in steuer for a in aufrufe if "-O" in a),
            # Nach dem Schritt, bevor der Test aufraeumt:
            "port_frei": len(tunnel) == 1 and port_aus(tunnel[0]) is not None and frei(port_aus(tunnel[0])),
            "socket_da": any(os.path.exists(p) for p in steuer),
            "loadtest": lesen(os.path.join(prot, "loadtest")),
            "konten": os.path.exists(os.path.join(prot, "loadtest_konten")),
            "anfragen": lesen(os.path.join(prot, "anfragen")),
            "fremd_anfragen": lesen(os.path.join(prot, "fremd_anfragen"))
            + lesen(os.path.join(tmp, "belegt", "fremd_anfragen")),
            "konten_liegen": os.path.exists(os.path.join(arbeit, "accounts.csv")),
        }
        return ergebnis
    finally:
        # Auch nach einem Fehler des Tests: keine Prozesse der Attrappen
        # zuruecklassen, sie hielten sonst Ports fuer die naechsten Faelle.
        if lauf_p is not None:
            try:
                os.killpg(lauf_p.pid, signal.SIGKILL)
            except ProcessLookupError:
                pass
            lauf_p.wait()
        beenden(lesen(os.path.join(prot, "pids")))
        if fremd is not None:
            fremd.kill()
            fremd.wait()
        shutil.rmtree(tmp, ignore_errors=True)


def main():
    wf, step = schritt()
    if "${{" in step["run"]:
        raise SystemExit("FEHLER: Ausdruck im run-Block des Schritts")
    fehler = []

    def pruefe(fall, bedingung, text, e):
        if not bedingung:
            fehler.append(f"{fall}: {text}\n--- Ausgabe ---\n{e['ausgabe'][-1500:]}\n---")

    # Selbsttest der Suche nach ssh ohne ConnectTimeout, dann die Workflow-Datei.
    probe = {"jobs": {"j": {"steps": [{"name": "s", "run": "\n".join([
        "ssh -o BatchMode=yes root@$C1 'eins'",
        "x=$(ssh -o BatchMode=yes -o ConnectTimeout=10 root@$C1 zwei)",
        "git archive | ssh -o ConnectTimeout=0 root@$C1 drei",
        "ssh -f -o BatchMode=yes \\\n  -o ConnectTimeout=10 -N root@$C1",
        "ssh -S \"$S\" -O check root@$C1",
        "  # ssh root@$C1 im Kommentar",
        "mkdir -p ~/.ssh && ssh-keyscan -t ed25519 $C1",
        "ssh -o ConnectTimeout=10 root@$C1 a && ssh root@$C1 vier",
    ])}]}}}
    funde, geprueft = ssh_ohne_grenze(probe)
    erwartet = ["'eins'", "drei", "vier"]
    if geprueft != 6 or len(funde) != 3 or not all(w in f for w, f in zip(erwartet, funde)):
        fehler.append(f"Selbsttest der ssh-Suche: {geprueft} geprueft, Funde {funde}")
    funde, geprueft = ssh_ohne_grenze(wf)
    if funde or geprueft == 0:
        fehler.append(f"ssh ohne ConnectTimeout von 1 bis 30 s ({geprueft} geprueft): {funde}")

    def port_des_tunnels(e):
        if len(e["tunnel"]) != 1:
            return None
        m = re.fullmatch(r"127\.0\.0\.1:(\d+):" + re.escape(ZIEL) + r":8080", e["tunnel"][0])
        return int(m.group(1)) if m else None

    def tunnel_beendet(fall, e, befehle):
        pruefe(fall, e["befehle"] == befehle and e["befehle_am_socket"],
               f"Steuerbefehle {e['befehle']} statt {befehle} am Socket des Tunnels", e)
        pruefe(fall, e["port_frei"] and not e["socket_da"], "Tunnel nach dem Schritt nicht beendet", e)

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
        tunnel_beendet(fall, e, ["check", "exit"])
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
        tunnel_beendet(fall, e, ["exit"])

    # 7. Anfragen ohne Antwort: jede Abfrage hoechstens 3 s.
    e = lauf(wf, step, "haengt", zeitgrenze=40)
    generator_am_tunnel("7 Antwort haengt", e)
    pruefe("7 Antwort haengt", len(e["anfragen"]) == 3, f"{len(e['anfragen'])} Anfragen statt 3", e)

    # 8. Blockhoehe 0.
    e = lauf(wf, step, "null")
    generator_am_tunnel("8 Hoehe 0", e)

    # 9.-11. Verbindungsaufbau zur Box haengt.
    for n in (1, 2, 3):
        fall = f"{8 + n} ssh-Aufruf {n} haengt"
        e = lauf(wf, step, "gut", haengt=n, zeitgrenze=20)
        pruefe(fall, e["code"] not in (0, "Zeitgrenze"), f"Schritt endet mit {e['code']}", e)
        pruefe(fall, len(e["netz"]) == n, f"{len(e['netz'])} Aufrufe zur Box statt {n}", e)
        pruefe(fall, not e["loadtest"], "Generator lief", e)
        if n == 3:
            pruefe(fall, FEHLER_TUNNEL in e["ausgabe"], "keine Meldung zum Tunnel", e)

    # 12. Der Tunnel endet waehrend der Last, ein fremder Prozess bindet den Port.
    e = lauf(wf, step, "stirbt")
    pruefe("12 Tunnel endet", e["code"] not in (0, "Zeitgrenze"), f"Schritt endet mit {e['code']}", e)
    pruefe("12 Tunnel endet", FEHLER_BEENDET in e["ausgabe"], "keine Meldung zum beendeten Tunnel", e)
    pruefe("12 Tunnel endet", len(e["loadtest"]) > 0, "Generator lief nicht", e)

    if fehler:
        print("\n".join("FEHLER " + f for f in fehler))
        sys.exit(1)
    print(f"ok: Tunnel und Last (12 Faelle); {geprueft} ssh-Aufrufe zur Box mit ConnectTimeout")


if __name__ == "__main__":
    main()
