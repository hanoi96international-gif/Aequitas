#!/usr/bin/env python3
"""Test ohne Netz fuer den Schritt "Tunnel und Last" in pruefstand-tps-extern.yml.

Laesst den run-Block des Schritts so laufen, wie er in der Workflow-Datei
steht, mit den Werten aus env: (Ausdruecke ${{ ... }} nur aus einer festen
Liste; ein unbekannter Ausdruck ist ein Fehler des Tests). Als Teil 2 von 2
und in den Faellen 17 und 18 als Teil 1, der dazu die Messung auf der Box
startet. Attrappen auf PATH:

- ssh beantwortet die Abfragen der Konten und der Container-Adresse, nimmt
  fuer die Messung das Skript auf stdin an und spielt den Tunnel: Fuer -L
  bindet sie den Port selbst. Geht das nicht, endet sie wie ssh mit
  ExitOnForwardFailure=yes mit 255; ohne die Option laeuft sie wie ssh ohne
  Tunnel weiter. Mit -M -S legt sie danach den Steuer-Socket an, mit -f
  kehrt sie erst dann zurueck, und der Tunnel laeuft wie bei ssh (daemon())
  in einer eigenen Sitzung weiter. "-O check" und "-O exit" gehen wie bei
  ssh ueber den Steuer-Socket; nach "-O exit" sind Port und Socket frei. Der
  Tunnel schreibt auf, ob er durch "-O exit" endet oder durch ein Signal
  (pkill). Hinter dem Port antwortet ein nachgestellter Pruefknoten. Jeder
  Aufruf schreibt auf, unter welcher Grenze von timeout er laeuft. Mit
  TUNNEL_SSH_HAENGT=n haengt der n-te Aufruf zur Box vor dem Austausch der
  Kennungen: Mit ConnectTimeout von 1 bis 30 s endet er wie ssh mit 255
  (hier ohne die Wartezeit), ohne die Option haengt er. Mit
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
   bindet nur 127.0.0.1. Nach der Last kommt "-O check", am Ende "-O exit";
   der Tunnel endet dadurch, nicht durch pkill, und danach sind Port und
   Steuer-Socket frei.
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
   enden nach ihrer Grenze, der Schritt endet mit Fehler, statt zu haengen,
   und pkill beendet den Tunnel mit einem Signal: Port und Steuer-Socket
   sind danach frei.
17. Teil 1: Die Messung auf der Box bekommt das Skript auf stdin, ihre
   Ausgabe steht nach der Last im Protokoll, ohne Warnung.
18. Teil 1: Die Messung haengt im Schluesseltausch: timeout beendet sie, der
   Schritt meldet eine Warnung mit Code 124 und endet sonst wie der Gutfall.
In jedem Fall laeuft jeder ssh-Aufruf des Schritts unter timeout mit genau
der Grenze aus GRENZEN, und nach dem Schritt ist das Verzeichnis des
Steuer-Sockets geloescht. Dazu: Jeder ssh-Aufruf zur Box in der
Workflow-Datei setzt ConnectTimeout von 1 bis 30 s, und die Suche findet
genau SSH_AUFRUFE solche Aufrufe; ein Selbsttest zeigt, was sie findet und
was nicht (ssh_ohne_grenze).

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
# Die Grenze von timeout je Art des ssh-Aufrufs im Schritt (Sekunden).
GRENZEN = {"konten": "60", "adresse": "30", "tunnel": "30", "check": "10", "exit": "10", "messen": "600"}
# So viele ssh-Aufrufe zur Box findet die Suche in der Workflow-Datei: Aufbau
# (Quellen, Pruefknoten), Last (Konten, Adresse, Tunnel, Messung), Abbau.
# Ein Aufruf, der verschwindet oder dazukommt, faellt so auf.
SSH_AUFRUFE = 7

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
import http.server, json, os, signal, socket, subprocess, sys, threading, time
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
    if "PHASE=messen" in argv[-1]:
        notiz("messung", "skript" if 'PHASE="${PHASE:-alles}"' in sys.stdin.read() else "ohne skript")
        print("Messung (Attrappe)")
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
if "-f" in argv:
    if os.fork() > 0:
        os._exit(0)
    os.setsid()
notiz("pids", str(os.getpid()))
if s is None:
    time.sleep(300)
    sys.exit(0)
notiz("tunnel_pid", str(os.getpid()))
def signal_ende(*_):
    notiz("beendet", "signal")
    os._exit(0)
signal.signal(signal.SIGTERM, signal_ende)
stumm = []
def steuern():
    while True:
        c, _ = st.accept()
        if modus == "steuer_stumm":
            stumm.append(c)  # angenommen, aber nie beantwortet
            continue
        if c.recv(64) == b"exit":
            notiz("beendet", "exit")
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

# Name eines Befehls, den die Suche prueft, auch mit einem Pfad davor
# (/usr/bin/ssh, ~/bin/ssh). Nicht ssh-keyscan, ssh-keygen, ~/.ssh oder openssh.
SSH_NAME = re.compile(r"(?:.*/)?(ssh|scp|sftp|rsync)")
# Ein Wort, das erst die Klammer- oder Mustererweiterung der Shell zu einem
# solchen Befehl machen kann (fundstellen()).
ERWEITERT = "erweitert"
# Ausserhalb von Anfuehrungszeichen trennen diese Zeichen Befehle oder Woerter.
OPERATOREN = "|&;<>()`"
# Leerraum, der fuer die Shell Woerter trennt. Andere Zeichen, die Python
# Leerraum nennt (etwa \xa0 oder \x0b), gehoeren fuer die Shell zum Wort.
LEER = " \t\n"
# Ein # am Anfang eines Worts: am Zeilenanfang oder nach Leerzeichen,
# Tabulator oder einem Operator. Ausserhalb von Anfuehrungszeichen beginnt
# dort ein Kommentar (befehlszeilen()).
KOMMENTAR = re.compile("(?:^|[" + re.escape(" \t" + OPERATOREN) + "])#")
# $IFS und ${IFS} ausserhalb von Anfuehrungszeichen: Die Shell trennt dort
# Woerter (mit dem Standardwert von IFS).
IFS = re.compile(r"\$IFS(?![A-Za-z0-9_])|\$\{IFS\}")
# Rueckstrich-Folgen in $'...' (bash): Eine unbekannte Folge behaelt den
# Rueckstrich.
ANSI_C = {"a": "\a", "b": "\b", "e": "\x1b", "E": "\x1b", "f": "\f", "n": "\n", "r": "\r", "t": "\t",
          "v": "\v", "\\": "\\", "'": "'", '"': '"', "?": "?"}
# Ein Name, dem die Shell einen Wert zuweist (NAME=wert).
ZUWEISUNG = re.compile(r"[A-Za-z_][A-Za-z0-9_]*=")
# Schalter von ssh mit Wert und ohne Wert (OpenSSH 9.6p1, ssh(1)).
SSH_MIT_WERT = set("BbcDEeFIiJLlmOoPpQRSWw")
SSH_OHNE_WERT = set("46AaCfGgKkMNnqsTtVvXxYy")
# Hoechstens so viele Woerter rechnet klammern() aus; mehr gilt als unbekannt.
KLAMMER_GRENZE = 64


def befehlszeilen(text):
    r"""Die Zeilen von text, wie die Shell sie zu Befehlen zusammensetzt.

    Endet eine Zeile auf einen Rueckstrich, den kein weiterer schuetzt,
    entfernt die Shell Rueckstrich und Zeilenumbruch und liest die naechste
    Zeile ohne Leerzeichen dazwischen weiter: ss\ und h in der naechsten
    Zeile sind ssh. Das gilt auch in "...". In '...' und $'...' bleibt das
    Paar stehen, bis die Shell den Text als Befehl ausfuehrt (trap, eval,
    bash -c), und wirkt dann ebenso. Die Funktion setzt darum jede solche
    Zeile fort, ausser eine, die mit # beginnt: Ein Kommentar endet am
    Zeilenende, auch mit einem Rueckstrich davor. Zeilen trennt nur der
    Zeilenumbruch.

    Steht in einer Zeile, die sie sonst fortsetzen wuerde, ein # am Anfang
    eines Worts (KOMMENTAR), kann dort ein Kommentar beginnen. Dann setzt
    die Shell nicht fort, und die naechste Zeile ist ein eigener Befehl. Ob
    das # in Anfuehrungszeichen steht, prueft die Funktion nicht: Sie setzt
    eine solche Zeile nicht fort und gibt sie zusaetzlich als zweifelhaft
    zurueck; ssh_ohne_grenze() wertet jede als Fund.

    Gibt (zeilen, zweifel) zurueck: die Zeilen und die zweifelhaften Zeilen.
    """
    zeilen, zweifel, offen = [], [], ""
    for zeile in text.split("\n"):
        zeile, offen = offen + zeile, ""
        striche = len(zeile) - len(zeile.rstrip("\\"))
        if not striche % 2 or zeile.lstrip(" \t").startswith("#"):
            zeilen.append(zeile)
        elif KOMMENTAR.search(zeile):
            zeilen.append(zeile)
            zweifel.append(zeile)
        else:
            offen = zeile[:-1]
    if offen:
        zeilen.append(offen)
    return zeilen, zweifel


def ansi_c(text):
    """Der Wert des Inhalts einer Zeichenkette $'...', wie bash ihn bildet."""
    def ersetze(m):
        f = m.group(1)
        if f[0] in "xuU":
            return chr(int(f[1:], 16)) if len(f) > 1 else m.group(0)
        if f[0] in "01234567":
            return chr(int(f, 8))
        if f[0] == "c":
            return chr(ord(f[1]) & 0x1F) if len(f) > 1 else m.group(0)
        return ANSI_C.get(f, m.group(0))
    return re.sub(r"\\(x[0-9A-Fa-f]{0,2}|u[0-9A-Fa-f]{0,4}|U[0-9A-Fa-f]{0,8}|[0-7]{1,3}|c.?|.)", ersetze, text,
                  flags=re.S)


def zitat(text, i):
    r"""Liest die Zeichenkette in Anfuehrungszeichen, die bei text[i] beginnt.

    Gibt (Inhalt, Wert, Ende) zurueck: Inhalt ist der Text zwischen den
    Zeichen, Wert das, was die Shell daraus macht, Ende die Stelle nach dem
    schliessenden Zeichen. Bei '...' gilt jeder Rueckstrich als Zeichen, bei
    "..." nimmt er nur vor $ ` " \ seine Wirkung, bei $'...' wirkt er wie in
    bash. Schliesst das Zeichen nicht, endet Ende bei len(text), und
    geschlossen ist False.
    """
    if text.startswith("$'", i):
        j = i + 2
        while j < len(text) and text[j] != "'":
            j += 2 if text[j] == "\\" else 1
        inhalt = text[i + 2:min(j, len(text))]
        return inhalt, ansi_c(inhalt), min(j + 1, len(text)), j < len(text)
    if text[i] == "'":
        j = text.find("'", i + 1)
        j = len(text) if j < 0 else j
        return text[i + 1:j], text[i + 1:j], min(j + 1, len(text)), j < len(text)
    wert, j = "", i + 1
    while j < len(text) and text[j] != '"':
        if text[j] == "\\" and j + 1 < len(text) and text[j + 1] in '$`"\\':
            j += 1
        wert, j = wert + text[j], j + 1
    return wert, wert, min(j + 1, len(text)), j < len(text)


def klammern(teile):
    """Die Woerter, die die Klammererweiterung der Shell aus einem Wort macht.

    teile ist das Wort als Liste von (Zeichen, maskiert); maskiert heisst,
    das Zeichen steht in Anfuehrungszeichen oder hinter einem Rueckstrich.
    Wie bash erweitert die Funktion von links die erste Klammer, die eine
    ist: ein unmaskiertes { ohne $ davor, das passende unmaskierte } und
    dazwischen auf ihrer Ebene ein unmaskiertes Komma. Jeder Teil zwischen
    den Kommas ergibt mit dem Text davor und danach neue Woerter, die sie
    wieder erweitert. Ohne Komma bleibt die Klammer Text, und gesucht wird
    in ihr weiter: {a{b,c}} ergibt {ab} und {ac}. Eine Klammer ohne Komma
    mit .. darin (eine Folge wie {a..z} oder {1..9}) und mehr als
    KLAMMER_GRENZE Woerter ergeben None: unbekannt.
    """
    for i, (z, m) in enumerate(teile):
        if z != "{" or m or (i and teile[i - 1] == ("$", False)):
            continue
        tiefe, kommas = 0, []
        for j in range(i, len(teile)):
            c, cm = teile[j]
            if cm:
                continue
            tiefe += (c == "{") - (c == "}")
            if tiefe == 0:
                break
            if c == "," and tiefe == 1:
                kommas.append(j)
        else:
            continue
        if not kommas:
            if ".." in "".join(c for c, _ in teile[i + 1:j]):
                return None
            continue
        ergebnis = []
        for a, b in zip([i] + kommas, kommas + [j]):
            neu = klammern(teile[:i] + teile[a + 1:b] + teile[j + 1:])
            if neu is None or len(ergebnis) + len(neu) > KLAMMER_GRENZE:
                return None
            ergebnis += neu
        return ergebnis
    return [teile]


def muster_zeichen(teile):
    """Die Stellen der unmaskierten * ? [ im Wort."""
    return [k for k, (z, m) in enumerate(teile) if not m and z in "*?["]


def erweiterbar(teile):
    """Ob Klammer- oder Mustererweiterung der Shell das Wort aendern kann.

    Ja, wenn klammern() etwas anderes als das Wort selbst ergibt oder ein
    Musterzeichen darin steht (muster_zeichen()).
    """
    return klammern(teile) != [teile] or bool(muster_zeichen(teile))


def koennte_ssh(teile):
    """Ob ein Muster im Wort ssh, scp, sftp oder rsync ergeben kann.

    Die Shell setzt fuer ein Muster Dateinamen ein, nie ueber einen /
    hinweg: Der Name nach dem letzten / kommt aus dem Teil des Wortes nach
    dem letzten /. Dort steht * fuer beliebig viele Zeichen und ? fuer
    eines; ab einem [ mit einem ] dahinter gilt der Rest als beliebig. Ein
    [ ohne ] dahinter ist ein Zeichen.
    """
    teil = teile[max((k for k, (z, _) in enumerate(teile) if z == "/"), default=-1) + 1:]
    stellen, ausdruck = set(muster_zeichen(teil)), ""
    for k, (z, m) in enumerate(teil):
        if k in stellen and z == "[" and any(c == "]" and not cm for c, cm in teil[k + 1:]):
            ausdruck += ".*"
            break
        ausdruck += {"*": ".*", "?": "."}.get(z, re.escape(z)) if k in stellen else re.escape(z)
    return any(re.fullmatch(ausdruck, n) for n in ("ssh", "scp", "sftp", "rsync"))


def aufruf(teile, muster):
    """Was ein Wort aufrufen kann: ssh, scp, sftp, rsync, ERWEITERT oder None.

    Das Wort ruft den Befehl auf, wenn sein Wert SSH_NAME ist, oder bei
    NAME=wert und --x=wert der Teil nach dem ersten =. Kann erst die
    Klammererweiterung so ein Wort ergeben, ist es ERWEITERT, ebenso wenn
    klammern() None gibt. Mit muster liest die Funktion ein Wort mit
    Musterzeichen nicht als Text: Es zaehlt nur, wenn koennte_ssh() ja sagt,
    und ist dann ERWEITERT.
    """
    woerter_ = klammern(teile)
    if woerter_ is None:
        return ERWEITERT
    for w in woerter_:
        wert = "".join(z for z, _ in w)
        for t in [w, w[wert.index("=") + 1:]] if "=" in wert and (
                ZUWEISUNG.match(wert) or wert.startswith("-")) else [w]:
            if muster and muster_zeichen(t):
                if koennte_ssh(t):
                    return ERWEITERT
                continue
            m = SSH_NAME.fullmatch("".join(z for z, _ in t))
            if m:
                return m.group(1) if woerter_ == [teile] else ERWEITERT
    return None


def woerter(text):
    """Die Woerter des Befehls am Anfang von text, wie die Shell sie trennt.

    Liest bis zu einem Operator (| & ; < > ( ) `) ausserhalb von
    Anfuehrungszeichen. Leerzeichen, Tabulator und $IFS oder ${IFS} trennen
    Woerter. Einfache und doppelte Anfuehrungszeichen, $'...' und der
    Rueckstrich wirken wie in der Shell; sonst bleibt $... Text. Gibt fuer
    jedes Wort (Wert, erweiterbar) zurueck (erweiterbar()). None, wenn ein
    Anfuehrungszeichen in der Zeile nicht schliesst.
    """
    ergebnis, teile, im_wort, i = [], [], False, 0
    while i < len(text) and text[i] not in OPERATOREN:
        z, ifs = text[i], IFS.match(text, i)
        if z in LEER or ifs:
            if im_wort:
                ergebnis.append(teile)
            teile, im_wort, i = [], False, ifs.end() if ifs else i + 1
            continue
        im_wort = True
        if z in "'\"" or text.startswith("$'", i):
            _, wert, i, geschlossen = zitat(text, i)
            if not geschlossen:
                return None
            teile = teile + [(c, True) for c in wert]
        elif z == "\\" and i + 1 < len(text):
            teile, i = teile + [(text[i + 1], True)], i + 2
        else:
            teile, i = teile + [(z, False)], i + 1
    if im_wort:
        ergebnis.append(teile)
    return [("".join(c for c, _ in t), erweiterbar(t)) for t in ergebnis]


def fundstellen(text, muster=True):
    r"""Die Woerter in text, die ssh, scp, sftp oder rsync aufrufen koennen.

    Trennt Woerter wie die Shell: Leerzeichen, Tabulator, die Operatoren
    | & ; < > ( ) ` und $IFS oder ${IFS} trennen, ausser in
    Anfuehrungszeichen. Anfuehrungszeichen, $'...' und der Rueckstrich
    wirken wie in woerter(): \ssh, ss''h, s"s"h, 'ssh' und $'\x73sh' sind
    ssh. Was ein Wort aufruft, sagt aufruf(): ssh auch bei RSYNC_RSH=ssh und
    --rsh=ssh, ERWEITERT bei {ssh,} und s{s,}h und, mit muster, bei
    /usr/bin/ss[h] und ss?.

    Den Inhalt jeder Zeichenkette in Anfuehrungszeichen liest die Suche
    zusaetzlich als eigenen Befehl, dort ohne muster, ausser das ganze Wort
    wurde schon gezaehlt; so findet sie ssh in trap '...', in "$(...)" und
    in rsync -e "...". Verschachtelte Anfuehrungszeichen in "$(...)" liest
    sie nicht verschachtelt: Der Inhalt endet am naechsten ", danach liest
    sie wieder als Befehl. Schliesst ein Anfuehrungszeichen nicht, ist der
    Rest von text sein Inhalt.

    Gibt (name, ort, ende) zurueck: name ist der Wert von aufruf(), ort der
    Text, in dem das Wort steht (text oder der Inhalt einer Zeichenkette),
    ende die Stelle in ort nach dem Wort; dort beginnen seine Argumente.
    """
    funde, teile, im_wort, innen, i = [], [], False, [], 0

    def wort_ende(stelle):
        name = aufruf(teile, muster) if im_wort else None
        if name:
            funde.append((name, text, stelle))
        else:
            funde.extend(innen)

    while i < len(text):
        z, ifs = text[i], IFS.match(text, i)
        if z in LEER or z in OPERATOREN or ifs:
            wort_ende(i)
            teile, im_wort, innen, i = [], False, [], ifs.end() if ifs else i + 1
            continue
        im_wort = True
        if z in "'\"" or text.startswith("$'", i):
            inhalt, wert, i, _ = zitat(text, i)
            innen.extend(fundstellen(inhalt if z == "'" else wert, muster=False))
            teile = teile + [(c, True) for c in wert]
        elif z == "\\" and i + 1 < len(text):
            teile, i = teile + [(text[i + 1], True)], i + 2
        else:
            teile, i = teile + [(z, False)], i + 1
    wort_ende(len(text))
    return funde


def ssh_schalter(w):
    """Zerlegt die Woerter nach ssh, wie ssh selbst sie liest.

    w ist die Liste von woerter(). Gibt (schalter, ziel) zurueck: schalter
    als Liste von (Buchstabe, Wert oder None), ziel als das erste Wort, das
    kein Schalter und kein Wert ist, oder None. Wie ssh (OpenSSH 9.6p1,
    getopt ohne Umordnen) liest die Funktion nach dem Ziel weiter Schalter,
    bis zum ersten Wort, das keiner ist; dort beginnt der Befehl auf der
    Box, und was danach kommt, zaehlt nicht. Ein -- beendet die Schalter:
    vor dem Ziel ist das naechste Wort das Ziel, und nach ihm kommen keine
    Schalter mehr; nach dem Ziel beginnt dahinter der Befehl. None bei
    einem unbekannten Schalter, einem fehlenden Wert oder einem Wort bis
    einschliesslich des ersten Wortes des Befehls, das die Shell erweitern
    kann: Es koennte weitere Schalter ergeben.
    """
    schalter, ziel, nur_ziel, i = [], None, False, 0
    while i < len(w):
        a, erw = w[i]
        if erw:
            return None
        if a == "--" and not nur_ziel:
            if ziel is not None:
                break
            nur_ziel = True
        elif nur_ziel or not a.startswith("-") or a == "-":
            if ziel is not None:
                break
            ziel = a
        else:
            for j in range(1, len(a)):
                if a[j] in SSH_MIT_WERT:
                    if j + 1 < len(a):
                        schalter.append((a[j], a[j + 1:]))
                    elif i + 1 < len(w):
                        i += 1
                        if w[i][1]:
                            return None
                        schalter.append((a[j], w[i][0]))
                    else:
                        return None
                    break
                if a[j] not in SSH_OHNE_WERT:
                    return None
                schalter.append((a[j], None))
        i += 1
    return schalter, ziel


def ssh_option(schalter, name):
    """Der Wert der Option name aus dem ersten -o, das sie setzt, oder None.

    ssh nimmt fuer jede Option den ersten Wert. Gross- und Kleinschreibung
    des Namens zaehlen nicht; Name und Wert trennt = oder Leerraum.
    """
    for b, wert in schalter:
        m = re.fullmatch(r"\s*([A-Za-z]+)\s*(?:=|\s)\s*(.*?)\s*", wert) if b == "o" else None
        if m and m.group(1).lower() == name.lower():
            return m.group(2)
    return None


def ssh_ohne_grenze(wf):
    """Aufrufe von ssh zur Box in den run-Bloecken ohne ConnectTimeout von 1 bis 30 s.

    Gibt die Funde und die Zahl der geprueften Aufrufe zurueck. Gesucht wird
    mit fundstellen() in jeder Zeile aus befehlszeilen(), die nicht mit #
    beginnt. Bei ssh zerlegt woerter() den Aufruf ab dem Wort bis zum
    naechsten Operator der Shell und ssh_schalter() die Schalter wie ssh:
    vor dem Ziel und danach bis zum ersten Wort des Befehls auf der Box.
    Ein -O ist ein Steuerbefehl an den lokalen Socket; der Aufruf wird
    uebersprungen. Sonst muss der erste ConnectTimeout aus -o eine ganze
    Zahl von 1 bis 30 sein.

    Ein Fund ist auch (fail-closed):
    - scp, sftp und rsync, deren Schalter die Suche nicht zerlegt;
    - ein Wort, das erst durch Klammer- oder Mustererweiterung ssh, scp,
      sftp oder rsync werden kann (ERWEITERT);
    - ein unbekannter Schalter, ein fehlender Wert, ein fehlendes Ziel und
      ein Wort, das die Shell erweitern kann, bis zum ersten Wort des
      Befehls (ssh_schalter());
    - ein Sprung, ein Proxy oder eine Konfigurationsdatei (-J, -o ProxyJump,
      -o ProxyCommand, -F) und ConnectionAttempts ausser 1, weil die Suche
      nicht prueft, was ConnectTimeout dann begrenzt (bei
      ConnectionAttempts gilt es je Versuch);
    - ein Anfuehrungszeichen, das in der Zeile nicht schliesst;
    - eine Zeile, die auf einen Rueckstrich endet und in der ein Kommentar
      beginnen kann (befehlszeilen()), auch wenn das # in
      Anfuehrungszeichen steht.
    Deshalb schlagen auch an: das Wort ssh als Argument (which ssh), in
    einem Kommentar am Zeilenende, in einem Heredoc, in einer Zeichenkette
    ueber mehrere Zeilen und im Befehl auf der Box.

    Nicht gefunden werden:
    - Aufrufe ueber eine Variable ($SSH, ${S:-ssh}), ueber einen Alias oder
      eine Funktion unter anderem Namen, die ausserhalb der Datei entstehen,
      und Befehle, die erst zur Laufzeit entstehen (eval mit
      zusammengesetztem Text, $(echo ssh));
    - Schalter aus dem Wert einer Variable ohne Anfuehrungszeichen: Die
      Suche liest $OPTS oder root@$C1 als ein Wort, die Shell trennt den
      Wert an Leerraum;
    - Muster (* ? [...]) in einer Zeichenkette, die die Shell spaeter als
      Befehl ausfuehrt (trap '...', "$(...)"): Dort liest die Suche sie als
      Text, weil in Zeichenketten oft Muster fuer andere Programme stehen
      (perl, grep);
    - was eine Konfigurationsdatei setzt, die ssh ohne -F liest
      (~/.ssh/config, /etc/ssh/ssh_config), etwa einen Proxy.
    """
    funde, geprueft = [], 0
    for name, job in wf["jobs"].items():
        for s in job.get("steps", []):
            zeilen, zweifel = befehlszeilen(s.get("run", ""))
            for zeile in zweifel:
                funde.append(f"{name}/{s.get('name')}: {zeile.strip()[:80]} (Kommentar vor einer Zeilenfortsetzung)")
            for zeile in zeilen:
                if zeile.lstrip(" \t").startswith("#"):
                    continue
                for befehl, ort_text, ende in fundstellen(zeile):
                    ort = f"{name}/{s.get('name')}: {befehl} {ort_text[ende:].strip()[:80]}"
                    w = woerter(ort_text[ende:]) if befehl == "ssh" else None
                    z = ssh_schalter(w) if w is not None else None
                    if z is not None and any(b == "O" for b, _ in z[0]):
                        continue
                    geprueft += 1
                    if befehl == ERWEITERT:
                        funde.append(f"{ort} (Klammer- oder Mustererweiterung kann ssh ergeben)")
                    elif befehl != "ssh":
                        funde.append(f"{ort} ({befehl} prueft die Suche nicht)")
                    elif z is None:
                        funde.append(f"{ort} (nicht zerlegbar)")
                    elif z[1] is None:
                        funde.append(f"{ort} (ohne Ziel)")
                    elif any(b in ("J", "F") for b, _ in z[0]) or any(
                            ssh_option(z[0], o) is not None for o in ("ProxyJump", "ProxyCommand")):
                        funde.append(f"{ort} (Sprung, Proxy oder Konfigurationsdatei)")
                    elif ssh_option(z[0], "ConnectionAttempts") not in (None, "1"):
                        funde.append(f"{ort} (ConnectionAttempts ausser 1)")
                    else:
                        ct = ssh_option(z[0], "ConnectTimeout")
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


def frei_bald(port, sekunden=2.0):
    """True, wenn auf 127.0.0.1:port binnen sekunden niemand mehr lauscht.

    pkill wartet nicht, bis der Prozess weg ist; den Port gibt er erst frei,
    wenn er beendet ist.
    """
    ende = time.monotonic() + sekunden
    while not frei(port):
        if time.monotonic() > ende:
            return False
        time.sleep(0.05)
    return True


def art(argv):
    """Die Art eines ssh-Aufrufs im Schritt (Schluessel in GRENZEN) oder None."""
    if "-O" in argv:
        return wert(argv, "-O")
    if "-L" in argv:
        return "tunnel"
    befehl = argv[-1] if argv else ""
    for teil, name in (("konten.csv", "konten"), ("docker inspect", "adresse"), ("PHASE=messen", "messen")):
        if teil in befehl:
            return name
    return None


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


def lauf(wf, step, modus, belegen=None, haengt=0, kex_haengt=0, zeitgrenze=120, teil="2"):
    tmp = tempfile.mkdtemp(prefix="tunnel-")
    prot, binv = os.path.join(tmp, "prot"), os.path.join(tmp, "bin")
    fremd = lauf_p = None
    try:
        arbeit = os.path.join(tmp, "repo", "tools", "contabo-loadtest")
        pruefstand = os.path.join(tmp, "repo", ".github", "pruefstand")
        for d in (prot, binv, arbeit, pruefstand):
            os.makedirs(d)
        # Das Skript, das Teil 1 der Messung auf stdin mitgibt.
        shutil.copy(os.path.join(WURZEL_REPO, ".github", "pruefstand", "tps-pruefstand.sh"), pruefstand)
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
        ausdruecke = dict(AUSDRUECKE, **{"${{ matrix.teil }}": teil})
        for k, v in step.get("env", {}).items():
            if v not in ausdruecke:
                raise SystemExit(f"FEHLER: unbekannter Ausdruck im env des Schritts: {k}: {v}")
            env[k] = ausdruecke[v]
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
            "port_frei": len(tunnel) == 1 and port_aus(tunnel[0]) is not None and frei_bald(port_aus(tunnel[0])),
            "socket_da": any(os.path.exists(p) for p in steuer),
            "steuer_dir_da": any(os.path.exists(os.path.dirname(p)) for p in steuer),
            "grenzen": [(art(a["argv"]), a["grenze"]) for a in eintraege],
            "messung": lesen(os.path.join(prot, "messung")),
            "beendet": lesen(os.path.join(prot, "beendet")),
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
    # -O und ConnectTimeout zaehlen wie bei ssh vor dem Ziel und in den
    # Schaltern direkt danach, nicht im Befehl auf der Box. Ein -- beendet
    # die Schalter.
    ('ssh -o BatchMode=yes root@$C1 "wget -O - fuenf"', 1, 1),
    ('ssh -o ConnectTimeout=10 root@$C1 "wget -O - fuenf"', 0, 1),
    ('ssh root@$C1 "x -o ConnectTimeout=10 sechs"', 1, 1),
    ("ssh root@$C1 x -o ConnectTimeout=10", 1, 1),
    ("ssh root@$C1 -o ConnectTimeout=10 sechs", 0, 1),
    ("ssh -o ConnectTimeout=10 root@$C1 -o ConnectTimeout=0 sechs", 0, 1),
    ("ssh root@$C1 -o ConnectTimeout=0 -o ConnectTimeout=10 sechs", 1, 1),
    ("ssh root@$C1 -- -o ConnectTimeout=10 sechs", 1, 1),
    ("ssh -- root@$C1 -o ConnectTimeout=10 sechs", 1, 1),
    ("ssh -S s root@$C1 -O exit", 0, 0),
    # Pfad vor ssh; scp, sftp und rsync prueft die Suche nicht (Fund).
    ("/usr/bin/ssh root@$C1 sieben", 1, 1),
    ("/usr/bin/ssh -o ConnectTimeout=10 root@$C1 sieben", 0, 1),
    ("~/bin/ssh -o ConnectTimeout=10 root@$C1 sieben", 0, 1),
    ("scp -o ConnectTimeout=10 a root@$C1:/b", 1, 1),
    ("sftp -o ConnectTimeout=10 root@$C1", 1, 1),
    # rsync prueft die Suche nicht; das ssh in seinen Anfuehrungszeichen hat
    # dort kein Ziel.
    ('rsync -e "ssh -o ConnectTimeout=10" a root@$C1:/b', 2, 2),
    ("RSYNC_RSH=ssh rsync a root@$C1:/b", 2, 2),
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
    ("ssh -o ConnectTimeout=10 root@$C1 -Z zehn", 1, 1),
    ("ssh -o ConnectTimeout=10 root@$C1 -o", 1, 1),
    # Vor ssh ein Wort der Shell: Fund ohne ConnectTimeout.
    ("command ssh root@$C1 zwoelf", 1, 1),
    ("env ssh root@$C1 zwoelf", 1, 1),
    ("{ ssh root@$C1 zwoelf; }", 1, 1),
    ("x=1 ssh root@$C1 zwoelf", 1, 1),
    ("time ssh root@$C1 zwoelf", 1, 1),
    ("time ssh -o ConnectTimeout=10 root@$C1 zwoelf", 0, 1),
    # Sprung, Proxy, Konfigurationsdatei oder ConnectionAttempts ausser 1:
    # Fund, auch mit ConnectTimeout, auch nach dem Ziel.
    ("ssh -J sprung -o ConnectTimeout=10 root@$C1 dreizehn", 1, 1),
    ("ssh -o ProxyJump=sprung -o ConnectTimeout=10 root@$C1 dreizehn", 1, 1),
    ('ssh -o "proxycommand nc %h %p" -o ConnectTimeout=10 root@$C1 dreizehn', 1, 1),
    ("ssh -o ConnectTimeout=10 root@$C1 -o ProxyCommand=x dreizehn", 1, 1),
    ("ssh -o ConnectTimeout=10 root@$C1 -J sprung dreizehn", 1, 1),
    ("ssh -F cfg -o ConnectTimeout=10 root@$C1 dreizehn", 1, 1),
    ("ssh -o ConnectTimeout=10 root@$C1 -F cfg dreizehn", 1, 1),
    ("ssh -o ConnectTimeout=10 -o ConnectionAttempts=3 root@$C1 dreizehn", 1, 1),
    ("ssh -o ConnectTimeout=10 -o ConnectionAttempts=1 root@$C1 dreizehn", 0, 1),
    # Nach dem ersten Wort des Befehls und nach -- zaehlt kein Schalter.
    ("ssh -o ConnectTimeout=10 root@$C1 x -o ProxyCommand=y", 0, 1),
    ("ssh -o ConnectTimeout=10 root@$C1 -- -o ProxyCommand=y", 0, 1),
    ("ssh -o ConnectTimeout=10 -- root@$C1 -o ProxyCommand=y", 0, 1),
    # So wie in der Workflow-Datei.
    ("trap 'timeout 10 ssh -S \"$S\" -O exit root@$C1 >/dev/null 2>&1 || pkill -f -- \"$S\" || true; rm -rf \"$D\"' EXIT",
     0, 0),
    ("Z=\"$(timeout 30 ssh -o BatchMode=yes -o ConnectTimeout=10 root@$C1 \"docker inspect -f '{{.X}}' n\")\"", 0, 1),
    ("( timeout 600 ssh -o BatchMode=yes -o ConnectTimeout=10 root@$C1 \"P=1 bash -s\" < a.sh ) > m.txt 2>&1 &", 0, 1),
    ("printf '%s' \"$K\" | perl -0777 -pe 's/openssh-key-v1/x/' > ~/.ssh/id", 0, 0),
    # Das Befehlswort maskiert, wie die Shell es liest: Fund ohne
    # ConnectTimeout, keiner mit.
    ("\\ssh root@$C1 elf", 1, 1),
    ("\\ssh -o ConnectTimeout=10 root@$C1 elf", 0, 1),
    ("ss''h root@$C1 elf", 1, 1),
    ('s"s"h -o ConnectTimeout=10 root@$C1 elf', 0, 1),
    ("'ssh' root@$C1 elf", 1, 1),
    ('"/usr/bin/ssh" root@$C1 elf', 1, 1),
    ("$'\\x73sh' root@$C1 elf", 1, 1),
    ("$'s\\163h' -o ConnectTimeout=10 root@$C1 elf", 0, 1),
    ("ssh${IFS}root@$C1 elf", 1, 1),
    ("ssh$IFS-o${IFS}ConnectTimeout=10${IFS}root@$C1 elf", 0, 1),
    ("x=$(\\ssh root@$C1 elf)", 1, 1),
    ('x="$(ss\'\'h root@$C1 elf)"', 1, 1),
    ("trap '\\ssh root@$C1 elf' EXIT", 1, 1),
    # Unbekannte Folge in $'...': Der Rueckstrich bleibt, der Wert \s\sh ist
    # kein Befehlsname. Als eigener Befehl gelesen ist er ssh, ohne Ziel: Fund,
    # auch mit ConnectTimeout. Fiele der Rueckstrich weg, waere der Wert ssh
    # mit Grenze und kein Fund.
    ("$'\\s\\sh' root@$C1 elf", 1, 1),
    ("$'\\s\\sh' -o ConnectTimeout=10 root@$C1 elf", 1, 1),
    # Kein Aufruf: der Name als Teil eines Worts.
    ("echo sshx xssh ssh.conf", 0, 0),
    # Nach dem ersten = von --x=wert.
    ("rsync --rsh=ssh a root@$C1:/b", 2, 2),
    # Zeilenfortsetzung wie in der Shell: ohne Leerzeichen, nicht nach einem
    # geschuetzten Rueckstrich, nicht in einer Kommentarzeile.
    ("ss\\\nh root@$C1 vierzehn", 1, 1),
    ("ss\\\nh -o ConnectTimeout=10 root@$C1 vierzehn", 0, 1),
    ("ssh -o Connect\\\nTimeout=0 -o ConnectTimeout=10 root@$C1 vierzehn", 1, 1),
    ("echo a\\\\\nssh root@$C1 vierzehn", 1, 1),
    ("# k \\\nssh root@$C1 vierzehn", 1, 1),
    ("\\\n# k \\\nssh root@$C1 vierzehn", 1, 1),
    # Nur Leerzeichen und Tabulator trennen Woerter, nicht etwa \xa0.
    ("\xa0# k; ssh root@$C1 fuenfzehn", 1, 1),
    ("ssh -o ConnectTimeout=10 root@$C1\xa0x -o ProxyCommand=y fuenfzehn", 1, 1),
    # Klammererweiterung: Fund, wenn ein Wort daraus ssh sein kann, auch mit
    # ConnectTimeout und in Anfuehrungszeichen (deren Inhalt die Suche auch
    # als Befehl liest). Eine Folge oder mehr als KLAMMER_GRENZE Woerter:
    # Fund.
    ("{ssh,} root@$C1 sechzehn", 1, 1),
    ("s{s,}h -o ConnectTimeout=10 root@$C1 sechzehn", 1, 1),
    ("{/usr/bin/,}ssh root@$C1 sechzehn", 1, 1),
    ("{x,{ssh,y}} root@$C1 sechzehn", 1, 1),
    ("trap '{ssh,} root@$C1' EXIT", 1, 1),
    ("{r..t}{r..t}h root@$C1 sechzehn", 1, 1),
    ("{a,b}{a,b}{a,b}{a,b}{a,b}{a,b}{a,b} sechzehn", 1, 1),
    ("echo {a}{s,x}sh {a{b,c}} ${S,}sh \\{ssh,} {ssh\\,}", 0, 0),
    # Mustererweiterung ausserhalb von Anfuehrungszeichen: Fund, wenn der
    # Name nach dem letzten / ssh sein kann; grob nach oben geschaetzt ([ab]).
    # In einer Zeichenkette liest die Suche Muster als Text (Grenze).
    ("/usr/bin/ss[h] root@$C1 siebzehn", 1, 1),
    ("/usr/bin/ss? -o ConnectTimeout=10 root@$C1 siebzehn", 1, 1),
    ("ss* root@$C1 siebzehn", 1, 1),
    ("/usr/*/ssh -o ConnectTimeout=10 root@$C1 siebzehn", 1, 1),
    ("\\ss? root@$C1 siebzehn", 1, 1),
    ("echo [ab] x[0]", 1, 1),
    ("ls *.txt x[ ss[ && echo $?", 0, 0),
    ("[ -f x ] && [[ a =~ ^[a-z]{1,3}$ ]]", 0, 0),
    ("'ss?' \"ss*\" root@$C1", 0, 0),
    ("trap '/usr/bin/ss[h] root@$C1' EXIT", 0, 0),
    # Ein Wort, das die Shell erweitern kann, bis zum ersten Wort des
    # Befehls: nicht zerlegbar. Danach und in Anfuehrungszeichen zaehlt es
    # nicht.
    ("ssh -o ConnectTimeout=10 root@$C1 {-o,ProxyCommand=x} achtzehn", 1, 1),
    ("ssh -o ConnectTimeout=10 root@$C1 -[o] ProxyCommand=x achtzehn", 1, 1),
    ("ssh -o Connect{Timeout,X}=10 root@$C1 achtzehn", 1, 1),
    ("ssh -o ConnectTimeout=10 root@$C1 x {a,b}", 0, 1),
    ("ssh -o ConnectTimeout=10 root@$C1 ${X,} achtzehn", 0, 1),
    ("ssh -o ConnectTimeout=10 root@$C1 \"{-o,x}\" '-[o]' achtzehn", 0, 1),
    # Grenze: Den Wert einer Variable liest die Suche als ein Wort.
    ("ssh -o ConnectTimeout=10 root@$C1 $OPTS neunzehn", 0, 1),
    # Ein # am Anfang eines Worts in einer Zeile, die auf einen Rueckstrich
    # endet: Dort kann ein Kommentar beginnen, und dann setzt die Shell die
    # Zeile nicht fort. Fund, auch in Anfuehrungszeichen; die naechste Zeile
    # liest die Suche fuer sich. Ein # mitten im Wort beginnt keinen
    # Kommentar.
    ("true # k\\\nssh root@$C1 zwanzig", 2, 1),
    ("true #\\\nssh root@$C1 zwanzig", 2, 1),
    ("true # k\\\nssh -o ConnectTimeout=10 root@$C1 zwanzig", 1, 1),
    ("true;# k\\\nssh -o ConnectTimeout=10 root@$C1 zwanzig", 1, 1),
    ('echo "a # k" \\\nssh -o ConnectTimeout=10 root@$C1 zwanzig', 1, 1),
    ("echo $# a#b \\\nssh -o ConnectTimeout=10 root@$C1 zwanzig", 0, 1),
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
    if funde or geprueft != SSH_AUFRUFE:
        fehler.append(f"ssh ohne ConnectTimeout von 1 bis 30 s ({geprueft} geprueft, erwartet {SSH_AUFRUFE}): {funde}")

    def lauf_fall(fall, modus, **kw):
        """Ein Lauf des Schritts. Jeder ssh-Aufruf darin muss unter timeout
        mit genau der Grenze aus GRENZEN laufen, und das Verzeichnis des
        Steuer-Sockets ist danach geloescht."""
        e = lauf(wf, step, modus, **kw)
        falsch = [(a, g) for a, g in e["grenzen"] if a not in GRENZEN or g != GRENZEN[a]]
        pruefe(fall, e["grenzen"] and not falsch,
               f"ssh-Aufrufe ohne die Grenze von timeout aus GRENZEN: {falsch} (alle: {e['grenzen']})", e)
        pruefe(fall, not e["steuer_dir_da"], "Verzeichnis des Steuer-Sockets nach dem Schritt nicht geloescht", e)
        return e

    def port_des_tunnels(e):
        if len(e["tunnel"]) != 1:
            return None
        m = re.fullmatch(r"127\.0\.0\.1:(\d+):" + re.escape(ZIEL) + r":8080", e["tunnel"][0])
        return int(m.group(1)) if m else None

    def tunnel_beendet(fall, e, befehle, wie="exit"):
        """Der Tunnel bekam genau diese Steuerbefehle an seinem Socket, endete
        durch "-O exit" (wie="exit") oder durch das Signal von pkill
        (wie="signal"), und Port und Socket sind danach frei."""
        pruefe(fall, e["befehle"] == befehle and e["befehle_am_socket"],
               f"Steuerbefehle {e['befehle']} statt {befehle} am Socket des Tunnels", e)
        pruefe(fall, e["beendet"] == [wie], f"Tunnel endete durch {e['beendet']} statt {wie}", e)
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
    # Nach dem gescheiterten "-O exit" beendet pkill den Tunnel.
    tunnel_beendet("16 Steuer-Socket stumm", e, ["check", "exit"], wie="signal")

    # 17. Teil 1: Die Messung auf der Box laeuft mit, unter ihrer Grenze.
    e = lauf_fall("17 Teil 1", "gut", teil="1")
    generator_am_tunnel("17 Teil 1", e)
    pruefe("17 Teil 1", e["messung"] == ["skript"], f"Messung ohne das Skript auf stdin: {e['messung']}", e)
    pruefe("17 Teil 1", "Messung auf der Box ################\nMessung (Attrappe)" in e["ausgabe"],
           "Ausgabe der Messung fehlt im Protokoll", e)
    pruefe("17 Teil 1", "::warning::" not in e["ausgabe"], "Warnung im Gutfall", e)

    # 18. Teil 1: Die Messung (vierter Aufruf zur Box) haengt im Schluesseltausch.
    e = lauf_fall("18 Teil 1, Messung haengt", "gut", teil="1", kex_haengt=4, zeitgrenze=40)
    generator_am_tunnel("18 Teil 1, Messung haengt", e)
    pruefe("18 Teil 1, Messung haengt", ("messen", GRENZEN["messen"]) in e["grenzen"] and not e["messung"],
           f"Messung nicht als haengender Aufruf unter timeout: {e['grenzen']}", e)
    pruefe("18 Teil 1, Messung haengt", "::warning::Messung auf der Box mit Code 124 beendet" in e["ausgabe"],
           "keine Warnung zur Messung an der Zeitgrenze", e)

    if fehler:
        print("\n".join("FEHLER " + f for f in fehler))
        sys.exit(1)
    print(f"ok: Tunnel und Last (18 Faelle); {geprueft} ssh-Aufrufe zur Box mit ConnectTimeout, "
          f"Selbsttest der Suche mit {len(SUCHE_PROBEN)} Zeilen")


if __name__ == "__main__":
    main()
