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
  Pruefknoten. Jeder Aufruf schreibt auf, unter welcher Grenze von timeout
  er laeuft. Mit TUNNEL_SSH_HAENGT=n haengt der n-te Aufruf zur Box vor dem
  Austausch der Kennungen: Mit ConnectTimeout von 1 bis 30 s endet er wie
  ssh mit 255 (hier ohne die Wartezeit), ohne die Option haengt er. Mit
  TUNNEL_SSH_KEX_HAENGT=n haengt er danach, im Schluesseltausch: Wie bei
  ssh hilft ConnectTimeout dann nicht, nur timeout beendet ihn (mit
  OpenSSH 9.6p1 gemessen).
- timeout schreibt nichts um: Die Attrappe gibt die Grenze an den Befehl
  weiter (TUNNEL_TIMEOUT) und laesst den echten timeout mit TEST_SEKUNDEN
  statt der Grenze laufen, damit haengende Faelle schnell enden.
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
13. bis 15. Der erste, zweite oder dritte ssh-Aufruf zur Box haengt im
   Schluesseltausch: timeout beendet ihn, der Schritt bricht ab, und der
   Generator laeuft nicht.
16. Der Steuer-Socket des Tunnels antwortet nicht: "-O check" und "-O exit"
   enden nach ihrer Grenze, der Schritt endet mit Fehler, statt zu haengen.
In jedem Fall laeuft jeder ssh-Aufruf des Schritts unter timeout mit einer
Grenze von 1 bis 60 s, und nach dem Schritt ist das Verzeichnis des
Steuer-Sockets geloescht. Dazu: Jeder ssh-Aufruf zur Box in der
Workflow-Datei setzt ConnectTimeout von 1 bis 30 s; ein Selbsttest zeigt,
was diese Suche findet und was nicht (ssh_ohne_grenze).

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
FEHLER_BEENDET = "::error::Tunnel nach der Last nicht bestaetigt (beendet oder ohne Antwort), das Ergebnis gilt nicht"
# Statt der Grenze aus der Workflow-Datei wartet timeout im Test so lange.
TEST_SEKUNDEN = 4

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
# TUNNEL_TIMEOUT setzt die Attrappe fuer timeout: die Grenze dieses Aufrufs.
notiz("ssh_aufrufe", json.dumps({"argv": argv, "grenze": os.environ.get("TUNNEL_TIMEOUT")}))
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
    nummer = sum(1 for z in f if "-O" not in json.loads(z)["argv"])
if str(nummer) == os.environ["TUNNEL_SSH_HAENGT"]:
    grenze = [argv[i + 1].split("=", 1)[1] for i in range(len(argv) - 1)
              if argv[i] == "-o" and argv[i + 1].startswith("ConnectTimeout=")]
    if grenze and grenze[0].isdigit() and 1 <= int(grenze[0]) <= 30:
        print("Connection timed out during banner exchange", file=sys.stderr)
        sys.exit(255)
    time.sleep(3600)
if str(nummer) == os.environ["TUNNEL_SSH_KEX_HAENGT"]:
    # Die Kennungen sind ausgetauscht, der Schluesseltausch haengt:
    # ConnectTimeout greift hier nicht mehr.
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
stumm = []
def steuern():
    while True:
        c, _ = st.accept()
        if modus == "steuer_stumm":
            stumm.append(c)  # angenommen, aber nie beantwortet
            continue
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

# Die Attrappe fuer timeout nimmt nur "timeout SEKUNDEN BEFEHL ...". Sie gibt
# die Grenze in TUNNEL_TIMEOUT an den Befehl weiter und laesst den echten
# timeout mit TEST_SEKUNDEN laufen.
TIMEOUT = r'''#!@PY@ -I
import os, sys
argv = sys.argv[1:]
with open(os.path.join(os.environ["TUNNEL_PROTOKOLL"], "pids"), "a") as f:
    f.write(f"{os.getpid()}\n")
if len(argv) < 2 or argv[0].startswith("-"):
    print("Attrappe fuer timeout: nur 'timeout SEKUNDEN BEFEHL ...'", file=sys.stderr)
    sys.exit(125)
os.environ["TUNNEL_TIMEOUT"] = argv[0]
os.execv("@TIMEOUT@", ["timeout", "@SEKUNDEN@", *argv[1:]])
'''

# ssh, scp, sftp oder rsync als ganzes Wort, auch mit einem Pfad davor
# (/usr/bin/ssh, ~/bin/ssh); vor dem Wort steht der Zeilenanfang, Leerraum,
# ein Anfuehrungszeichen oder ` ( | & ; =. Nicht ssh-keyscan, ssh-keygen,
# ~/.ssh oder openssh.
SSH_WORT = re.compile(r"""(?<![^\s"'`(|&;=])([^\s"'`()|&;<>=]*/)?(ssh|scp|sftp|rsync)(?![^\s"'`()|&;<>])""")
# Schalter von ssh mit Wert und ohne Wert (OpenSSH 9.6p1, ssh(1)).
SSH_MIT_WERT = set("BbcDEeFIiJLlmOoPpQRSWw")
SSH_OHNE_WERT = set("46AaCfGgKkMNnqsTtVvXxYy")


def woerter(text):
    """Die Woerter des Befehls am Anfang von text, wie die Shell sie trennt.

    Liest bis zu einem Operator (| & ; < > ( ) `) ausserhalb von
    Anfuehrungszeichen. Einfache und doppelte Anfuehrungszeichen und der
    Rueckstrich wirken wie in der Shell; $... bleibt Text. None, wenn ein
    Anfuehrungszeichen in der Zeile nicht schliesst.
    """
    ergebnis, wort, im_wort, i = [], "", False, 0
    while i < len(text) and text[i] not in "|&;<>()`":
        z = text[i]
        if z.isspace():
            if im_wort:
                ergebnis.append(wort)
            wort, im_wort, i = "", False, i + 1
            continue
        im_wort = True
        if z == "'":
            schluss = text.find("'", i + 1)
            if schluss < 0:
                return None
            wort, i = wort + text[i + 1:schluss], schluss + 1
        elif z == '"':
            i += 1
            while i < len(text) and text[i] != '"':
                if text[i] == "\\" and i + 1 < len(text) and text[i + 1] in '$`"\\':
                    i += 1
                wort, i = wort + text[i], i + 1
            if i >= len(text):
                return None
            i += 1
        elif z == "\\" and i + 1 < len(text):
            wort, i = wort + text[i + 1], i + 2
        else:
            wort, i = wort + z, i + 1
    if im_wort:
        ergebnis.append(wort)
    return ergebnis


def ssh_schalter(w):
    """Zerlegt die Woerter nach ssh wie getopt bis zum Ziel.

    Gibt (schalter, ziel) zurueck: schalter als Liste von (Buchstabe, Wert
    oder None), ziel als das erste Wort, das kein Schalter und kein Wert
    ist, oder None. Was nach dem Ziel kommt, ist der Befehl auf der Box. None
    bei einem unbekannten Schalter oder einem Wert, der fehlt.
    """
    schalter, i = [], 0
    while i < len(w):
        a = w[i]
        if a == "--":
            return schalter, (w[i + 1] if i + 1 < len(w) else None)
        if not a.startswith("-") or a == "-":
            return schalter, a
        for j in range(1, len(a)):
            if a[j] in SSH_MIT_WERT:
                if j + 1 < len(a):
                    schalter.append((a[j], a[j + 1:]))
                elif i + 1 < len(w):
                    i += 1
                    schalter.append((a[j], w[i]))
                else:
                    return None
                break
            if a[j] not in SSH_OHNE_WERT:
                return None
            schalter.append((a[j], None))
        i += 1
    return schalter, None


def connect_timeout(schalter):
    """Der Wert von ConnectTimeout aus dem ersten -o, das ihn setzt, oder None.

    ssh nimmt fuer jede Option den ersten Wert. Gross- und Kleinschreibung
    des Namens zaehlen nicht; Name und Wert trennt = oder Leerraum.
    """
    for b, wert in schalter:
        m = re.fullmatch(r"\s*([A-Za-z]+)\s*(?:=|\s)\s*(.*?)\s*", wert) if b == "o" else None
        if m and m.group(1).lower() == "connecttimeout":
            return m.group(2)
    return None


def ssh_ohne_grenze(wf):
    """Aufrufe von ssh zur Box in den run-Bloecken ohne ConnectTimeout von 1 bis 30 s.

    Gibt die Funde und die Zahl der geprueften Aufrufe zurueck. Gesucht wird
    jedes Wort aus SSH_WORT in jeder Zeile, die nicht mit # beginnt, auch in
    Anfuehrungszeichen. Fortgesetzte Zeilen (\\ am Ende) gelten als eine
    Zeile. Bei ssh zerlegt woerter() den Aufruf ab dem Wort bis zum naechsten
    Operator der Shell und ssh_schalter() die Schalter bis zum Ziel; was
    danach kommt, gehoert zum Befehl auf der Box und zaehlt nicht. Ein Aufruf
    in Anfuehrungszeichen (trap '...') laesst sich nur zerlegen, wenn er vor
    dem schliessenden Zeichen an einem Operator endet.
    Ein -O vor dem Ziel ist ein Steuerbefehl an den lokalen Socket und wird
    uebersprungen. Sonst muss der erste ConnectTimeout aus -o vor dem Ziel
    eine ganze Zahl von 1 bis 30 sein.

    Ein Fund ist auch (fail-closed): scp, sftp und rsync, deren Schalter die
    Suche nicht zerlegt; ein unbekannter Schalter, ein fehlender Wert oder
    ein fehlendes Ziel; ein Anfuehrungszeichen, das in der Zeile nicht
    schliesst. Deshalb schlagen auch an: das Wort ssh als Argument (which
    ssh), in einem Kommentar am Zeilenende, in einem Heredoc oder in einer
    Zeichenkette ueber mehrere Zeilen. Nicht gefunden werden Aufrufe ueber
    eine Variable ($SSH) und Befehle, die erst zur Laufzeit entstehen (eval
    mit zusammengesetztem Text).
    """
    funde, geprueft = [], 0
    for name, job in wf["jobs"].items():
        for s in job.get("steps", []):
            text = re.sub(r"\\\n\s*", " ", s.get("run", ""))
            for zeile in text.splitlines():
                if zeile.strip().startswith("#"):
                    continue
                for m in SSH_WORT.finditer(zeile):
                    ort = f"{name}/{s.get('name')}: {zeile[m.start():].strip()[:90]}"
                    w = woerter(zeile[m.end():]) if m.group(2) == "ssh" else None
                    z = ssh_schalter(w) if w is not None else None
                    if z is not None and any(b == "O" for b, _ in z[0]):
                        continue
                    geprueft += 1
                    if m.group(2) != "ssh":
                        funde.append(f"{ort} ({m.group(2)} prueft die Suche nicht)")
                    elif z is None:
                        funde.append(f"{ort} (nicht zerlegbar)")
                    elif z[1] is None:
                        funde.append(f"{ort} (ohne Ziel)")
                    else:
                        ct = connect_timeout(z[0])
                        if not (ct and re.fullmatch(r"[0-9]{1,2}", ct) and 1 <= int(ct) <= 30):
                            funde.append(ort)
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


def lauf(wf, step, modus, belegen=None, haengt=0, kex_haengt=0, zeitgrenze=120):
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
            os.path.join(binv, "timeout"): TIMEOUT.replace("@PY@", sys.executable)
            .replace("@TIMEOUT@", shutil.which("timeout")).replace("@SEKUNDEN@", str(TEST_SEKUNDEN)),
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
        env.pop("TUNNEL_TIMEOUT", None)
        env.update(TUNNEL_MODUS=modus, TUNNEL_PROTOKOLL=prot, TUNNEL_FREMD=fremd_pfad,
                   TUNNEL_SSH_HAENGT=str(haengt), TUNNEL_SSH_KEX_HAENGT=str(kex_haengt), TMPDIR=tmp)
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
        eintraege = [json.loads(z) for z in lesen(os.path.join(prot, "ssh_aufrufe"))]
        aufrufe = [a["argv"] for a in eintraege]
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
            "steuer_dir_da": any(os.path.exists(os.path.dirname(p)) for p in steuer),
            "grenzen": [a["grenze"] for a in eintraege],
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


# Selbsttest der Suche: Zeile, erwartete Zahl der Funde, erwartete Zahl der
# geprueften Aufrufe.
SUCHE_PROBEN = [
    ("ssh -o BatchMode=yes root@$C1 'eins'", 1, 1),
    ("x=$(ssh -o BatchMode=yes -o ConnectTimeout=10 root@$C1 zwei)", 0, 1),
    ("git archive | ssh -o ConnectTimeout=0 root@$C1 drei", 1, 1),
    ("ssh -f -o BatchMode=yes \\\n  -o ConnectTimeout=10 -N root@$C1", 0, 1),
    ('ssh -S "$S" -O check root@$C1', 0, 0),
    ("  # ssh root@$C1 im Kommentar", 0, 0),
    ("mkdir -p ~/.ssh && ssh-keyscan -t ed25519 $C1 > ~/.ssh/kh && ssh-keygen -lf ~/.ssh/kh", 0, 0),
    ("ssh -o ConnectTimeout=10 root@$C1 a && ssh root@$C1 vier", 1, 2),
    # -O und ConnectTimeout zaehlen nur vor dem Ziel, nicht im Befehl auf der Box.
    ('ssh -o BatchMode=yes root@$C1 "wget -O - fuenf"', 1, 1),
    ('ssh -o ConnectTimeout=10 root@$C1 "wget -O - fuenf"', 0, 1),
    ('ssh root@$C1 "x -o ConnectTimeout=10 sechs"', 1, 1),
    ("ssh root@$C1 x -o ConnectTimeout=10", 1, 1),
    # Pfad vor ssh; scp, sftp und rsync prueft die Suche nicht (Fund).
    ("/usr/bin/ssh root@$C1 sieben", 1, 1),
    ("/usr/bin/ssh -o ConnectTimeout=10 root@$C1 sieben", 0, 1),
    ("~/bin/ssh -o ConnectTimeout=10 root@$C1 sieben", 0, 1),
    ("scp -o ConnectTimeout=10 a root@$C1:/b", 1, 1),
    ("sftp -o ConnectTimeout=10 root@$C1", 1, 1),
    # rsync prueft die Suche nicht; das ssh in seinen Anfuehrungszeichen endet
    # nicht vor dem schliessenden Zeichen an einem Operator: nicht zerlegbar.
    ('rsync -e "ssh -o ConnectTimeout=10" a root@$C1:/b', 2, 2),
    # Schreibweisen von -o; ssh nimmt den ersten Wert.
    ("ssh -oConnectTimeout=10 root@$C1 acht", 0, 1),
    ('ssh -o "ConnectTimeout 10" root@$C1 acht', 0, 1),
    ("ssh -o connecttimeout=10 root@$C1 acht", 0, 1),
    ("ssh -o ConnectTimeout=10 -o ConnectTimeout=0 root@$C1 acht", 0, 1),
    ("ssh -o ConnectTimeout=0 -o ConnectTimeout=10 root@$C1 neun", 1, 1),
    ("ssh -o ConnectTimeout=1m root@$C1 neun", 1, 1),
    ("ssh -o ConnectTimeout=31 root@$C1 neun", 1, 1),
    ("ssh -fNo ConnectTimeout=10 root@$C1", 0, 1),
    # Nicht zerlegbar oder ohne Ziel: Fund.
    ("ssh -Z -o ConnectTimeout=10 root@$C1 zehn", 1, 1),
    ('ssh -o ConnectTimeout=10 root@$C1 "zehn', 1, 1),
    ("ssh -o ConnectTimeout=10", 1, 1),
    ("command -v ssh", 1, 1),
    # So wie in der Workflow-Datei.
    ("trap 'timeout 10 ssh -S \"$S\" -O exit root@$C1 >/dev/null 2>&1 || true; rm -rf \"$D\"' EXIT", 0, 0),
    ("Z=\"$(timeout 30 ssh -o BatchMode=yes -o ConnectTimeout=10 root@$C1 \"docker inspect -f '{{.X}}' n\")\"", 0, 1),
    ("( ssh -o BatchMode=yes -o ConnectTimeout=10 root@$C1 \"P=1 bash -s\" < a.sh ) > m.txt 2>&1 &", 0, 1),
    ("printf '%s' \"$K\" | perl -0777 -pe 's/openssh-key-v1/x/' > ~/.ssh/id", 0, 0),
]


def main():
    wf, step = schritt()
    if "${{" in step["run"]:
        raise SystemExit("FEHLER: Ausdruck im run-Block des Schritts")
    fehler = []

    def pruefe(fall, bedingung, text, e):
        if not bedingung:
            fehler.append(f"{fall}: {text}\n--- Ausgabe ---\n{e['ausgabe'][-1500:]}\n---")

    # Selbsttest der Suche nach ssh ohne ConnectTimeout, dann die Workflow-Datei.
    for zeile, n_funde, n_geprueft in SUCHE_PROBEN:
        funde, geprueft = ssh_ohne_grenze({"jobs": {"j": {"steps": [{"name": "s", "run": zeile}]}}})
        if (len(funde), geprueft) != (n_funde, n_geprueft):
            fehler.append(f"Selbsttest der ssh-Suche: {zeile!r}: {geprueft} geprueft, Funde {funde}, "
                          f"erwartet {n_geprueft} geprueft und {n_funde} Funde")
    funde, geprueft = ssh_ohne_grenze(wf)
    if funde or geprueft == 0:
        fehler.append(f"ssh ohne ConnectTimeout von 1 bis 30 s ({geprueft} geprueft): {funde}")

    def lauf_fall(fall, modus, **kw):
        """Ein Lauf des Schritts. Jeder ssh-Aufruf darin muss unter timeout
        mit einer Grenze von 1 bis 60 s laufen, und das Verzeichnis des
        Steuer-Sockets ist danach geloescht."""
        e = lauf(wf, step, modus, **kw)
        ohne = [g for g in e["grenzen"] if not (g and re.fullmatch(r"[0-9]{1,2}", g) and 1 <= int(g) <= 60)]
        pruefe(fall, e["grenzen"] and not ohne, f"ssh-Aufrufe ohne timeout von 1 bis 60 s: {e['grenzen']}", e)
        pruefe(fall, not e["steuer_dir_da"], "Verzeichnis des Steuer-Sockets nach dem Schritt nicht geloescht", e)
        return e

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
    e = lauf_fall("1 Gutfall", "gut")
    generator_am_tunnel("1 Gutfall", e)

    # 2. 18080 belegt.
    e = lauf_fall("2 18080 belegt", "gut", belegen=18080)
    p = generator_am_tunnel("2 18080 belegt", e)
    pruefe("2 18080 belegt", p != 18080, "Tunnel auf dem belegten Port 18080", e)
    pruefe("2 18080 belegt", not e["fremd_anfragen"], f"Anfragen an den fremden Server: {e['fremd_anfragen']}", e)

    # 3. Port zwischen Wahl und Binden weggeschnappt.
    e = lauf_fall("3 weggeschnappt", "weggeschnappt")
    pruefe("3 weggeschnappt", e["code"] not in (0, "Zeitgrenze"), f"Schritt endet mit {e['code']}", e)
    pruefe("3 weggeschnappt", FEHLER_TUNNEL in e["ausgabe"], "keine Meldung zum Tunnel", e)
    pruefe("3 weggeschnappt", not e["loadtest"], "Generator lief", e)
    pruefe("3 weggeschnappt", not e["fremd_anfragen"], f"Anfragen an den fremden Server: {e['fremd_anfragen']}", e)

    # 4.-6. Hinter dem Tunnel kein gueltiger Status.
    for fall, modus in (("4 HTML", "html"), ("5 stumm", "stumm"), ("6 falsche Hoehe", "falsch")):
        e = lauf_fall(fall, modus)
        pruefe(fall, e["code"] not in (0, "Zeitgrenze"), f"Schritt endet mit {e['code']}", e)
        pruefe(fall, FEHLER_BEREIT in e["ausgabe"], "keine Meldung nach 20 Versuchen", e)
        pruefe(fall, not e["loadtest"], "Generator lief", e)
        pruefe(fall, len(e["anfragen"]) == 20, f"{len(e['anfragen'])} Versuche statt 20", e)
        tunnel_beendet(fall, e, ["exit"])

    # 7. Anfragen ohne Antwort: jede Abfrage hoechstens 3 s.
    e = lauf_fall("7 Antwort haengt", "haengt", zeitgrenze=40)
    generator_am_tunnel("7 Antwort haengt", e)
    pruefe("7 Antwort haengt", len(e["anfragen"]) == 3, f"{len(e['anfragen'])} Anfragen statt 3", e)

    # 8. Blockhoehe 0.
    e = lauf_fall("8 Hoehe 0", "null")
    generator_am_tunnel("8 Hoehe 0", e)

    # 9.-11. Verbindungsaufbau zur Box haengt vor der Kennung (ConnectTimeout).
    # 13.-15. Der Schluesseltausch haengt (nur timeout hilft).
    for erster, art in ((9, "haengt"), (13, "kex_haengt")):
        for n in (1, 2, 3):
            fall = f"{erster - 1 + n} ssh-Aufruf {n} haengt" + (" im Schluesseltausch" if art == "kex_haengt" else "")
            e = lauf_fall(fall, "gut", zeitgrenze=20, **{art: n})
            pruefe(fall, e["code"] not in (0, "Zeitgrenze"), f"Schritt endet mit {e['code']}", e)
            pruefe(fall, len(e["netz"]) == n, f"{len(e['netz'])} Aufrufe zur Box statt {n}", e)
            pruefe(fall, not e["loadtest"], "Generator lief", e)
            if n == 3:
                pruefe(fall, FEHLER_TUNNEL in e["ausgabe"], "keine Meldung zum Tunnel", e)

    # 12. Der Tunnel endet waehrend der Last, ein fremder Prozess bindet den Port.
    e = lauf_fall("12 Tunnel endet", "stirbt")
    pruefe("12 Tunnel endet", e["code"] not in (0, "Zeitgrenze"), f"Schritt endet mit {e['code']}", e)
    pruefe("12 Tunnel endet", FEHLER_BEENDET in e["ausgabe"], "keine Meldung zum beendeten Tunnel", e)
    pruefe("12 Tunnel endet", len(e["loadtest"]) > 0, "Generator lief nicht", e)

    # 16. Der Steuer-Socket antwortet nicht: check und exit enden nach ihrer Grenze.
    e = lauf_fall("16 Steuer-Socket stumm", "steuer_stumm", zeitgrenze=30)
    pruefe("16 Steuer-Socket stumm", e["code"] not in (0, "Zeitgrenze"), f"Schritt endet mit {e['code']}", e)
    pruefe("16 Steuer-Socket stumm", FEHLER_BEENDET in e["ausgabe"], "keine Meldung zum Tunnel nach der Last", e)
    pruefe("16 Steuer-Socket stumm", len(e["loadtest"]) > 0, "Generator lief nicht", e)
    pruefe("16 Steuer-Socket stumm", e["befehle"] == ["check", "exit"], f"Steuerbefehle {e['befehle']}", e)

    if fehler:
        print("\n".join("FEHLER " + f for f in fehler))
        sys.exit(1)
    print(f"ok: Tunnel und Last (16 Faelle); {geprueft} ssh-Aufrufe zur Box mit ConnectTimeout, "
          f"Selbsttest der Suche mit {len(SUCHE_PROBEN)} Zeilen")


if __name__ == "__main__":
    main()
