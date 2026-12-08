#!/usr/bin/env python3
"""R7-Nachweise dauerhaft ablegen (forschung/quantengeld/UEBERGANG.md 10, A3;
Betreiberliste F7).

Nach dem Ende eines S-Tokens legt jeder Validator seinen Abschnitt offen
(DEZENTRAL.md 17, R7). quanten-s-nachweis.yml holt ihn von C1, rechnet ihn
nach und legt ihn als Artefakt `nachweis-K` ab, das nach 90 Tagen verfaellt.
Dieses Skript legt ihn dauerhaft ab, als Anhang eines Releases je Token
(Tag quanten-s-nachweis-K). Der Workflow quanten-s-archiv.yml ruft es auf:

  eingaben     Lauf, K, Wurzel und Proben aus der Umgebung streng pruefen.
  nachrechnen  Job 1 (nur lesend): den Lauf von quanten-s-nachweis.yml pruefen
               (auf main, von Hand gestartet, gruen), das Artefakt nachweis-K
               genau dieses Laufs laden und den Nachweis mit aequitasd aus dem
               Stand des Archiv-Laufs gegen Wurzel und Proben der Ausgabe
               nachrechnen. Ergebnis: der rohe Nachweis unveraendert und der
               neue Bericht, dazu ihre SHA-256.
  ablegen      Job 2 (contents: write): das Artefakt archiv-K aus Job 1 laden,
               gegen die SHA-256 aus Job 1 pruefen und als Release ablegen.
               Nie ueberschreiben, nie loeschen.
  pruefen      fuer jeden: eine abgelegte Datei mit aequitasd nachrechnen.

Dem Archiv muss niemand glauben: Wurzel und Proben legte die Ausgabe auf der
Kette fest, und jeder rechnet den Nachweis mit `pruefen` und aequitasd aus dem
Tag des Releases dagegen nach. Das zeigt, dass genau diese Praeparation bei
der Ausgabe festgelegt war, nicht, dass ein Quantenrechner gemessen hat.

Grenzen: Artefakt hoechstens 16 MiB, Nachweis hoechstens 8 MiB (wie
quantenSAbschnittAntwortMax im Knoten), Bericht hoechstens 64 KiB, Antwort
der API hoechstens 4 MiB, je Anfrage samt Weiterleitungen hoechstens 120 s
(auch wenn ein Server Kopf oder Koerper tropfenweise schickt), hoechstens
3 Weiterleitungen, der Dienst fuer aequitasd und aequitasd selbst hoechstens
15 Minuten. Der Token der API geht nur an die API (bei api.github.com auch an
uploads.github.com), nie an das Ziel einer Weiterleitung. Verbindungen gehen
ohne Proxy und nur per https; http nur zum eigenen Rechner, wenn auch die API
dort liegt (Test).

Jeder Fehler bricht ab: Exit 1, eine falsch geformte Eingabe Exit 2. Die
Meldung steht als eine Zeile ::error:: im Log; jedes nicht druckbare Zeichen
darin (auch Zeilenumbruch und Wagenruecklauf) wird ein Leerzeichen, damit kein
Text aus einer Antwort oder aus aequitasd einen Workflow-Befehl einschleust.

Aufruf:  python3 -I scripts/quanten_s_archiv.py eingaben
         python3 -I scripts/quanten_s_archiv.py nachrechnen --aequitasd PFAD --aus VERZEICHNIS
         python3 -I scripts/quanten_s_archiv.py ablegen
         python3 -I scripts/quanten_s_archiv.py pruefen --nachweis DATEI --aequitasd PFAD
                    --k K --wurzel W --proben H0,H1
         python3 -I scripts/quanten_s_archiv.py --selbsttest
"""

import argparse
import hashlib
import http.client
import http.server
import io
import json
import os
import re
import stat
import subprocess
import sys
import tempfile
import threading
import time
import urllib.error
import urllib.parse
import urllib.request
import warnings
import zipfile
import zlib

MIB = 1 << 20
ZIP_MAX = 16 * MIB
NACHWEIS_MAX = 8 * MIB
BERICHT_MAX = 64 * 1024
FEHLERTEXT_MAX = 64 * 1024
API_MAX = 4 * MIB
ZEIT_ANFRAGE = 30   # s Warten je Verbindungsaufbau und je Lesevorgang
ZEIT_GESAMT = 120   # s je Anfrage samt Weiterleitungen, bis der Koerper gelesen ist
WEITERLEITUNGEN_MAX = 3
DIENST_DAUER = 15 * 60
SEITEN_MAX = 10
SEITE = 100
TAG_VERSUCHE = 5
TAG_ABSTAND = 3.0
N_MAX = 16384  # quantenWNMax im Knoten

# Muss gleich C1_VALIDATOR in quanten-s-nachweis.yml sein (der Selbsttest
# vergleicht beide).
C1_VALIDATOR = "0x3066639af1653325100c1074a9696612dbdc42dc"
NACHWEIS_WORKFLOW = ".github/workflows/quanten-s-nachweis.yml"
TAG_PRAEFIX = "quanten-s-nachweis-"
DOM_NACHWEIS = "aequitas-quanten-s-nachweis-v1"
NACHWEIS_PFAD = "/api/quanten-w/validator/nachweis"
UPLOAD_VORLAGE = "{?name,label}"

LAUF_RE = re.compile(r"[1-9][0-9]{0,19}")
HEX64_RE = re.compile(r"[0-9a-f]{64}")
PROBEN_RE = re.compile(r"[0-9a-f]{64},[0-9a-f]{64}")
SHA40_RE = re.compile(r"[0-9a-f]{40}")
TYP_RE = re.compile(r"[a-z]{1,10}")
TAG_RE = re.compile(re.escape(TAG_PRAEFIX) + r"[0-9a-f]{64}")
DIGEST_RE = re.compile(r"sha256:[0-9a-f]{64}")
ADRESSE_RE = re.compile(r"0x[0-9a-f]{40}")
REPO_RE = re.compile(r"[A-Za-z0-9-]{1,39}/[A-Za-z0-9._-]{1,100}")

BERICHT_PFLICHT = ("k", "n", "v", "wurzel", "proben", "wurzel_gegen", "stichprobe",
                   "basen_bekannt", "treffer", "fehler", "treffer_stelle", "fehler_stelle")
BERICHT_KANN = ("stelle", "stellen_uneinheitlich")


class Abbruch(Exception):
    """Ein Fehler, der den Lauf abbricht (Exit 1)."""


class Abgewiesen(Abbruch):
    """Eine falsch geformte Eingabe (Exit 2)."""


def _einzeilig(text):
    """text als eine Zeile fuer das Log des Laufs: Jedes nicht druckbare Zeichen
    (Zeilenumbruch, Wagenruecklauf, andere Steuer-, Format- und Trennzeichen)
    wird ein Leerzeichen. Der Runner liest das Log zeilenweise und erkennt einen
    Workflow-Befehl (::name::) nur am Anfang einer Zeile; mitten in einer
    Meldung beginnt so keine neue."""
    return "".join(z if z.isprintable() else " " for z in text)


def sha256(daten):
    return hashlib.sha256(daten).hexdigest()


def ganz(x):
    """Eine ganze Zahl aus JSON, kein bool."""
    return type(x) is int


def dateinamen(k):
    return f"nachweis-{k}-c1.json", f"bericht-{k}.json"


def _ohne_doppelte(paare):
    d = {}
    for schluessel, wert in paare:
        if schluessel in d:
            raise ValueError("doppelter Schluessel")
        d[schluessel] = wert
    return d


def _keine_konstante(_):
    raise ValueError("NaN oder Infinity")


def json_lesen(daten, was):
    """Strenges JSON: UTF-8, keine doppelten Schluessel, kein NaN."""
    try:
        return json.loads(daten.decode("utf-8"), object_pairs_hook=_ohne_doppelte,
                          parse_constant=_keine_konstante)
    except (UnicodeDecodeError, ValueError, RecursionError):
        raise Abbruch(f"{was}: kein gueltiges JSON") from None


# --- Eingaben ---------------------------------------------------------------

def eingaben_pruefen(lauf, k, wurzel, proben):
    """fullmatch: kein Zeilenumbruch am Ende, keine Leerzeichen, nur kleine
    Hex-Zeichen und ASCII-Ziffern."""
    if not isinstance(lauf, str) or not LAUF_RE.fullmatch(lauf):
        raise Abgewiesen("Lauf: 1 bis 20 Ziffern ohne fuehrende Null")
    if not isinstance(k, str) or not HEX64_RE.fullmatch(k):
        raise Abgewiesen("K: genau 64 Hex-Zeichen, klein")
    if not isinstance(wurzel, str) or not HEX64_RE.fullmatch(wurzel):
        raise Abgewiesen("Wurzel: genau 64 Hex-Zeichen, klein")
    if not isinstance(proben, str) or not PROBEN_RE.fullmatch(proben):
        raise Abgewiesen("Proben: H0,H1, je genau 64 Hex-Zeichen, klein, mit Komma getrennt")


def eingaben_aus_umgebung():
    werte = [os.environ.get(n, "") for n in ("LAUF", "K", "WURZEL", "PROBEN")]
    eingaben_pruefen(*werte)
    return werte


def _umgebung(name, muster, was):
    wert = os.environ.get(name, "")
    if not muster.fullmatch(wert):
        raise Abbruch(f"{name}: {was}")
    return wert


# --- Netz ---------------------------------------------------------------------

def _herkunft(url):
    t = urllib.parse.urlsplit(url)
    return t.scheme, t.netloc.lower()


def _lokal(url):
    return (urllib.parse.urlsplit(url).hostname or "") in ("127.0.0.1", "localhost", "::1")


def basis_pruefen(roh, was):
    """Nur Schema, Host und Port; https, http nur zum eigenen Rechner."""
    try:
        t = urllib.parse.urlsplit(roh)
        t.port
    except ValueError:
        raise Abbruch(f"{was}: keine gueltige Adresse") from None
    if (t.username is not None or t.password is not None or t.query or t.fragment
            or t.path not in ("", "/") or not t.hostname):
        raise Abbruch(f"{was}: nur Schema, Host und Port")
    if t.scheme != "https" and not (t.scheme == "http" and _lokal(roh)):
        raise Abbruch(f"{was}: nur https (http nur zum eigenen Rechner)")
    return f"{t.scheme}://{t.netloc}"


class _OhneWeiterleitung(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


def _lesen(antwort, grenze):
    teile, n = [], 0
    while True:
        b = antwort.read(min(65536, grenze + 1 - n))
        if not b:
            return b"".join(teile)
        teile.append(b)
        n += len(b)
        if n > grenze:
            raise Abbruch(f"Antwort groesser als {grenze} Byte")


class Netz:
    """HTTP ohne Proxy und ohne automatische Weiterleitung. Der Token geht nur
    an die Hosts in token_hosts und nur in der ersten Anfrage; einer
    Weiterleitung (nur bei GET) folgt die Anfrage ohne Token. Auf eine
    Anfrage samt Weiterleitungen wartet der Aufrufer hoechstens `gesamt`
    Sekunden."""

    def __init__(self, api, token, oeffentlich=None, gesamt=ZEIT_GESAMT):
        self.api = basis_pruefen(api, "GITHUB_API_URL")
        self.oeffentlich = basis_pruefen(oeffentlich, "GITHUB_SERVER_URL") if oeffentlich is not None else None
        if not token or any(c.isspace() for c in token):
            raise Abbruch("GH_TOKEN fehlt")
        self._token = token
        self.token_hosts = {_herkunft(self.api)}
        if _herkunft(self.api) == ("https", "api.github.com"):
            self.token_hosts.add(("https", "uploads.github.com"))
        self._http_lokal = _lokal(self.api)
        self._gesamt = gesamt
        self._oeffner = urllib.request.build_opener(urllib.request.ProxyHandler({}), _OhneWeiterleitung())

    def _ziel_pruefen(self, url):
        try:
            t = urllib.parse.urlsplit(url)
            t.port
        except ValueError:
            raise Abbruch("Ziel einer Anfrage: keine gueltige Adresse") from None
        if t.username is not None or t.password is not None or not t.hostname:
            raise Abbruch("Ziel einer Anfrage: keine gueltige Adresse")
        if t.scheme == "https" or (t.scheme == "http" and self._http_lokal and _lokal(url)):
            return
        raise Abbruch("Ziel einer Anfrage: nur https")

    def anfrage(self, methode, url, daten=None, typ=None, grenze=API_MAX,
                annehmen="application/vnd.github+json"):
        """Gibt (Status, Koerper) zurueck, den Koerper hoechstens `grenze` Byte.
        Die Anfrage laeuft in einem eigenen Faden; nach `gesamt` Sekunden
        bricht der Aufrufer ab, auch wenn ein Server Kopf oder Koerper
        tropfenweise schickt (ZEIT_ANFRAGE gilt nur je Lesevorgang). Der
        Faden endet spaetestens mit dem Prozess."""
        ergebnis = {}

        def lauf():
            try:
                ergebnis["wert"] = self._anfrage(methode, url, daten, typ, grenze, annehmen)
            except BaseException as e:  # wird im Aufrufer erneut geworfen
                ergebnis["fehler"] = e

        faden = threading.Thread(target=lauf, daemon=True)
        faden.start()
        faden.join(self._gesamt)
        if faden.is_alive():
            raise Abbruch(f"{methode} {self._kurz(url)}: nach {self._gesamt} s abgebrochen")
        if "fehler" in ergebnis:
            raise ergebnis["fehler"]
        return ergebnis["wert"]

    def _anfrage(self, methode, url, daten, typ, grenze, annehmen):
        mit_token = True
        for _ in range(WEITERLEITUNGEN_MAX + 1):
            self._ziel_pruefen(url)
            req = urllib.request.Request(url, data=daten, method=methode)
            req.add_header("User-Agent", "aequitas-quanten-s-archiv")
            req.add_header("Accept", annehmen)
            if typ is not None:
                req.add_header("Content-Type", typ)
            if mit_token and _herkunft(url) in self.token_hosts:
                req.add_header("Authorization", "Bearer " + self._token)
                req.add_header("X-GitHub-Api-Version", "2022-11-28")
            try:
                antwort = self._oeffner.open(req, timeout=ZEIT_ANFRAGE)
                status = antwort.status
            except urllib.error.HTTPError as e:
                antwort, status = e, e.code
            except (urllib.error.URLError, OSError, http.client.HTTPException) as e:
                raise Abbruch(f"{methode} {self._kurz(url)}: {type(e).__name__}") from None
            try:
                if status in (301, 302, 303, 307, 308):
                    ort = antwort.headers.get("Location", "")
                    if methode != "GET" or not ort:
                        raise Abbruch(f"{methode} {self._kurz(url)}: Weiterleitung nicht erlaubt")
                    url = urllib.parse.urljoin(url, ort)
                    mit_token = False
                    continue
                try:
                    return status, _lesen(antwort, grenze)
                except (OSError, http.client.HTTPException, AttributeError) as e:
                    raise Abbruch(f"{methode} {self._kurz(url)}: {type(e).__name__}") from None
            finally:
                antwort.close()
        raise Abbruch(f"{methode}: mehr als {WEITERLEITUNGEN_MAX} Weiterleitungen")

    @staticmethod
    def _kurz(url):
        t = urllib.parse.urlsplit(url)
        return f"{t.scheme}://{t.netloc}{t.path}"[:200]

    def api_json(self, methode, pfad, koerper=None):
        daten = None if koerper is None else json.dumps(koerper).encode()
        return self.anfrage(methode, self.api + pfad, daten, None if daten is None else "application/json")


def erwarte(status, roh, code, was):
    if status != code:
        raise Abbruch(f"{was}: HTTP {status}")
    return json_lesen(roh, was)


# --- Job 1: Lauf, Artefakt, Nachweis -------------------------------------------

def _repo_gleich(obj, repo):
    return isinstance(obj, dict) and isinstance(obj.get("full_name"), str) and obj["full_name"].lower() == repo.lower()


def lauf_pruefen(lauf_obj, repo, lauf):
    """Der Lauf ist von quanten-s-nachweis.yml in diesem Repo, von Hand auf
    main gestartet, fertig und gruen. Gibt seinen Commit zurueck."""
    if not isinstance(lauf_obj, dict):
        raise Abbruch(f"Lauf {lauf}: Antwort")
    regeln = (
        (ganz(lauf_obj.get("id")) and lauf_obj.get("id") == int(lauf), "Nummer passt nicht"),
        (lauf_obj.get("path") == NACHWEIS_WORKFLOW, "nicht von quanten-s-nachweis.yml"),
        (lauf_obj.get("head_branch") == "main", "nicht auf main"),
        (lauf_obj.get("event") == "workflow_dispatch", "nicht von Hand gestartet"),
        (lauf_obj.get("status") == "completed" and lauf_obj.get("conclusion") == "success", "nicht fertig und gruen"),
        (_repo_gleich(lauf_obj.get("repository"), repo) and _repo_gleich(lauf_obj.get("head_repository"), repo),
         "aus einem anderen Repo"),
        (isinstance(lauf_obj.get("head_sha"), str) and SHA40_RE.fullmatch(lauf_obj["head_sha"]), "Commit"),
    )
    for ok, grund in regeln:
        if not ok:
            raise Abbruch(f"Lauf {lauf}: {grund}")
    return lauf_obj["head_sha"]


def artefakt_waehlen(liste, name, lauf):
    """Genau ein Artefakt `name` aus diesem Lauf, nicht verfallen, hoechstens
    ZIP_MAX Byte, mit SHA-256. Gibt (Kennung, SHA-256) zurueck."""
    if (not isinstance(liste, dict) or not isinstance(liste.get("artifacts"), list)
            or not ganz(liste.get("total_count"))):
        raise Abbruch("Artefakte: Antwort")
    if liste["total_count"] != len(liste["artifacts"]):
        raise Abbruch("Artefakte: Liste unvollstaendig")
    passend = [a for a in liste["artifacts"] if isinstance(a, dict) and a.get("name") == name]
    if len(passend) != 1:
        raise Abbruch(f"Artefakt {name}: {len(passend)} statt genau einem")
    a = passend[0]
    von = a.get("workflow_run")
    if a.get("expired") is not False:
        raise Abbruch(f"Artefakt {name}: verfallen")
    if not ganz(a.get("id")) or a["id"] <= 0:
        raise Abbruch(f"Artefakt {name}: Kennung")
    if not ganz(a.get("size_in_bytes")) or not 0 < a["size_in_bytes"] <= ZIP_MAX:
        raise Abbruch(f"Artefakt {name}: leer oder groesser als {ZIP_MAX} Byte")
    if not isinstance(von, dict) or not ganz(von.get("id")) or von["id"] != int(lauf):
        raise Abbruch(f"Artefakt {name}: nicht aus Lauf {lauf}")
    if not isinstance(a.get("digest"), str) or not DIGEST_RE.fullmatch(a["digest"]):
        raise Abbruch(f"Artefakt {name}: ohne SHA-256")
    return a["id"], a["digest"][len("sha256:"):]


def artefakt_laden(netz, repo, lauf, name):
    status, roh = netz.api_json("GET", f"/repos/{repo}/actions/runs/{lauf}/artifacts?name={name}&per_page=100")
    aid, soll = artefakt_waehlen(erwarte(status, roh, 200, "Artefakte"), name, lauf)
    status, daten = netz.anfrage("GET", f"{netz.api}/repos/{repo}/actions/artifacts/{aid}/zip", grenze=ZIP_MAX)
    if status != 200:
        raise Abbruch(f"Artefakt {name} laden: HTTP {status}")
    if sha256(daten) != soll:
        raise Abbruch(f"Artefakt {name}: SHA-256 passt nicht zur Angabe der API")
    return daten


def zip_lesen(daten, erlaubt, lesen):
    """Nur Eintraege, deren Name genau in `erlaubt` steht (ohne Pfade), jeder
    hoechstens einmal; gelesen werden nur die in `lesen`, je hoechstens
    erlaubt[name] Byte, nur als Bytes, nichts auf die Platte."""
    try:
        zf = zipfile.ZipFile(io.BytesIO(daten))
        infos = zf.infolist()
    except (zipfile.BadZipFile, zipfile.LargeZipFile, ValueError, OSError, EOFError, NotImplementedError):
        raise Abbruch("Artefakt: kein gueltiges ZIP") from None
    namen = [i.filename for i in infos]
    if len(namen) != len(set(namen)):
        raise Abbruch("Artefakt: ein Name steht mehrmals im ZIP")
    for n in namen:
        if n not in erlaubt:
            raise Abbruch(f"Artefakt: unerwarteter Eintrag {n[:100]!r}")
    aus = {}
    for name in lesen:
        if name not in namen:
            raise Abbruch(f"Artefakt: {name} fehlt")
        info = zf.getinfo(name)
        grenze = erlaubt[name]
        if info.flag_bits & 0x1:
            raise Abbruch(f"{name}: verschluesselt")
        if info.file_size > grenze:
            raise Abbruch(f"{name}: groesser als {grenze} Byte")
        try:
            with zf.open(info) as f:
                inhalt = f.read(grenze + 1)
        except (zipfile.BadZipFile, RuntimeError, ValueError, OSError, EOFError, NotImplementedError, zlib.error):
            raise Abbruch(f"{name}: nicht lesbar") from None
        if len(inhalt) > grenze or len(inhalt) != info.file_size:
            raise Abbruch(f"{name}: Groesse passt nicht")
        aus[name] = inhalt
    return aus


def nachweis_pruefen(roh, k):
    """Der Nachweis ist ein JSON-Objekt von C1 fuer dieses K. Alles Weitere
    (Unterschrift, Abschnitt, Werte, Wurzel, Proben) prueft aequitasd."""
    n = json_lesen(roh, "Nachweis")
    if not isinstance(n, dict):
        raise Abbruch("Nachweis: kein JSON-Objekt")
    if n.get("dom") != DOM_NACHWEIS:
        raise Abbruch("Nachweis: falscher Bereich (dom)")
    if n.get("k") != k:
        raise Abbruch("Nachweis: fuer ein anderes K")
    if n.get("validator") != C1_VALIDATOR:
        raise Abbruch("Nachweis: nicht von C1")
    if not ganz(n.get("n")) or not 2 <= n["n"] <= N_MAX:
        raise Abbruch("Nachweis: n")
    return n


class _DienstAnfrage(http.server.BaseHTTPRequestHandler):
    timeout = ZEIT_ANFRAGE
    server_version = "quanten-s-archiv"
    sys_version = ""

    def do_GET(self):
        teile = urllib.parse.urlsplit(self.path)
        try:
            frage = urllib.parse.parse_qs(teile.query, keep_blank_values=True, strict_parsing=True)
        except ValueError:
            frage = None
        if teile.path != NACHWEIS_PFAD or frage != {"k": [self.server.k]}:
            self.send_error(404)
            return
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(self.server.roh)))
        self.end_headers()
        self.wfile.write(self.server.roh)

    def log_message(self, form, *args):
        sys.stderr.write("Dienst: " + _einzeilig((form % args)[:200]) + "\n")


class Dienst:
    """Gibt den Nachweis auf 127.0.0.1 aus, nur unter NACHWEIS_PFAD mit genau
    k=K, und hoechstens `dauer` Sekunden lang (danach schliesst er sich)."""

    def __init__(self, roh, k, dauer=DIENST_DAUER):
        self._srv = http.server.HTTPServer(("127.0.0.1", 0), _DienstAnfrage)
        self._srv.roh, self._srv.k = roh, k
        self.port = self._srv.server_address[1]
        self._faden = threading.Thread(target=self._srv.serve_forever, kwargs={"poll_interval": 0.1}, daemon=True)
        self._uhr = threading.Timer(dauer, self._schliessen)
        self._uhr.daemon = True

    def _schliessen(self):
        self._srv.shutdown()
        self._srv.server_close()

    def __enter__(self):
        self._faden.start()
        self._uhr.start()
        return self

    def __exit__(self, *_):
        self._uhr.cancel()
        self._schliessen()
        self._faden.join(5)


def begrenzt_ausfuehren(args, umgebung, zeit, grenze_aus, grenze_fehler):
    """Startet args, liest stdout hoechstens grenze_aus Byte (mehr: Abbruch und
    der Prozess wird beendet), stderr gekuerzt auf grenze_fehler, wartet
    hoechstens `zeit` Sekunden. Gibt (Exit, stdout, stderr) zurueck."""
    try:
        p = subprocess.Popen(args, stdin=subprocess.DEVNULL, stdout=subprocess.PIPE,
                             stderr=subprocess.PIPE, env=umgebung, close_fds=True)
    except OSError as e:
        raise Abbruch(f"aequitasd nicht startbar: {type(e).__name__}") from None
    ergebnis = {}

    def lies(strom, grenze, name, beenden):
        teile, n, zuviel = [], 0, False
        while True:
            b = strom.read(65536)
            if not b:
                break
            if zuviel:
                continue
            if n + len(b) > grenze:
                zuviel = True
                teile.append(b[:grenze - n])
                if beenden:
                    p.kill()
                continue
            teile.append(b)
            n += len(b)
        ergebnis[name] = (b"".join(teile), zuviel)

    faeden = [threading.Thread(target=lies, args=(p.stdout, grenze_aus, "aus", True), daemon=True),
              threading.Thread(target=lies, args=(p.stderr, grenze_fehler, "fehler", False), daemon=True)]
    for f in faeden:
        f.start()
    try:
        p.wait(timeout=zeit)
    except subprocess.TimeoutExpired:
        p.kill()
        p.wait()
        raise Abbruch(f"aequitasd: nach {zeit} s abgebrochen") from None
    finally:
        for f in faeden:
            f.join(10)
    if any(f.is_alive() for f in faeden) or set(ergebnis) != {"aus", "fehler"}:
        raise Abbruch("aequitasd: Ausgabe nicht vollstaendig gelesen")
    aus, zuviel = ergebnis["aus"]
    if zuviel:
        raise Abbruch(f"aequitasd: Ausgabe groesser als {grenze_aus} Byte")
    return p.returncode, aus, ergebnis["fehler"][0]


def aequitasd_rechnen(aequitasd, roh, k, wurzel, proben, dauer=DIENST_DAUER):
    """`aequitasd quanten-s-nachweis` gegen den Dienst auf 127.0.0.1, ohne die
    Umgebung des Laufs (kein GH_TOKEN). Gibt die Ausgabe (den Bericht) roh und
    als JSON zurueck; ist sie kein JSON allein, bricht es ab."""
    with Dienst(roh, k, dauer) as dienst, tempfile.TemporaryDirectory() as heim:
        args = [aequitasd, "quanten-s-nachweis", "--k", k,
                "--validatoren", f"{C1_VALIDATOR}=http://127.0.0.1:{dienst.port}",
                "--wurzel", wurzel, "--proben", proben]
        umgebung = {"PATH": "/usr/local/bin:/usr/bin:/bin", "HOME": heim, "LANG": "C.UTF-8"}
        code, aus, fehler = begrenzt_ausfuehren(args, umgebung, dauer, BERICHT_MAX, FEHLERTEXT_MAX)
    if code != 0:
        text = fehler.decode("utf-8", "replace").strip().replace("\n", " | ")[:500]
        raise Abbruch(f"aequitasd: Exit {code}: {text}")
    return aus, json_lesen(aus, "Bericht")


def bericht_pruefen(b, k, wurzel, proben, n):
    """Der Bericht gehoert zu K, Wurzel und Proben der Ausgabe, ist gegen sie
    geprueft (wurzel_gegen "kette"), hat genau einen Validator, und seine
    Zaehlung ist stimmig."""
    if not isinstance(b, dict):
        raise Abbruch("Bericht: kein JSON-Objekt")
    if set(b) - set(BERICHT_PFLICHT) - set(BERICHT_KANN) or set(BERICHT_PFLICHT) - set(b):
        raise Abbruch("Bericht: Felder")
    zahlen = ("n", "v", "basen_bekannt", "treffer", "fehler", "treffer_stelle", "fehler_stelle")
    if not all(ganz(b[f]) and b[f] >= 0 for f in zahlen):
        raise Abbruch("Bericht: Zaehlung ist keine ganze Zahl >= 0")
    st = b["stichprobe"]
    if not (isinstance(st, list) and len(st) == 2 and all(ganz(x) and x >= 0 for x in st)):
        raise Abbruch("Bericht: Stichprobe")
    if b["k"] != k or b["wurzel"] != wurzel or b["proben"] != proben:
        raise Abbruch("Bericht: K, Wurzel oder Proben anders als angegeben")
    if b["wurzel_gegen"] != "kette":
        raise Abbruch("Bericht: nicht gegen Wurzel und Proben der Ausgabe geprueft")
    if b["v"] != 1 or b["n"] != n:
        raise Abbruch("Bericht: nicht genau ein Validator oder n passt nicht zum Nachweis")
    if "stellen_uneinheitlich" in b:
        raise Abbruch("Bericht: Stellen uneinheitlich bei einem Validator")
    if not (st[0] + st[1] == n and b["fehler"] <= b["treffer"] <= b["basen_bekannt"] <= n
            and b["fehler_stelle"] <= b["treffer_stelle"] <= b["treffer"]
            and b["fehler_stelle"] <= b["fehler"]):
        raise Abbruch("Bericht: Zaehlung nicht stimmig")
    if "stelle" in b:
        if not ganz(b["stelle"]) or b["stelle"] not in (0, 1) or b["treffer_stelle"] > st[b["stelle"]]:
            raise Abbruch("Bericht: Stelle")
    elif b["treffer_stelle"] or b["fehler_stelle"]:
        raise Abbruch("Bericht: Zaehlung an einer Stelle ohne Stelle")
    return b


def nachrechnen(netz, repo, lauf, k, wurzel, proben, aequitasd, aus_verz):
    """Job 1. Schreibt den rohen Nachweis und den neuen Bericht nach aus_verz
    (das es noch nicht geben darf) und gibt ihre SHA-256 und den Commit des
    Nachweis-Laufs zurueck."""
    status, roh = netz.api_json("GET", f"/repos/{repo}/actions/runs/{lauf}")
    head_sha = lauf_pruefen(erwarte(status, roh, 200, f"Lauf {lauf}"), repo, lauf)
    name_n, name_b = dateinamen(k)
    daten = artefakt_laden(netz, repo, lauf, f"nachweis-{k}")
    roh_n = zip_lesen(daten, {name_n: NACHWEIS_MAX, name_b: 0}, [name_n])[name_n]
    nachweis = nachweis_pruefen(roh_n, k)
    roh_b, bericht = aequitasd_rechnen(aequitasd, roh_n, k, wurzel, proben)
    bericht_pruefen(bericht, k, wurzel, proben.split(","), nachweis["n"])
    try:
        os.makedirs(aus_verz)
        for name, inhalt in ((name_n, roh_n), (name_b, roh_b)):
            with open(os.path.join(aus_verz, name), "xb") as f:
                f.write(inhalt)
    except OSError as e:
        raise Abbruch(f"Ergebnis schreiben: {type(e).__name__}") from None
    return {"sha_nachweis": sha256(roh_n), "sha_bericht": sha256(roh_b), "head_sha": head_sha}, bericht


# --- Job 2: Release je Token ----------------------------------------------------

def release_pruefen(rel, tag, commit, entwurf):
    """Ein Release mit diesem Tag, Entwurf oder veroeffentlicht wie verlangt;
    mit commit auch target_commitish gleich commit."""
    if not isinstance(rel, dict) or not ganz(rel.get("id")) or rel["id"] <= 0:
        raise Abbruch("Release: Antwort")
    if rel.get("tag_name") != tag:
        raise Abbruch("Release: anderes Tag")
    if rel.get("draft") is not entwurf:
        raise Abbruch("Release: " + ("kein Entwurf" if entwurf else "noch ein Entwurf"))
    if commit is not None and rel.get("target_commitish") != commit:
        raise Abbruch("Release: zeigt auf einen anderen Commit (ein Mensch loescht den Entwurf)")
    return rel


def _sicher(wert, muster):
    """wert fuer eine Meldung, wenn er ganz auf muster passt, sonst "?". Meldungen gehen als
    ::error:: ins Log des Laufs; ein Wert aus einer Antwort darf dort nichts einschleusen."""
    return wert if isinstance(wert, str) and muster.fullmatch(wert) else "?"


def tag_pruefen(ref, tag, commit):
    """Das Tag ist ein leichtes Tag (object.type commit) auf commit. Die Meldung nennt den
    erwarteten Commit und Typ und SHA des Tags, jeden Wert nur, wenn er geprueft ist."""
    obj = ref.get("object") if isinstance(ref, dict) else None
    if (not isinstance(obj, dict) or ref.get("ref") != f"refs/tags/{tag}"
            or obj.get("type") != "commit" or obj.get("sha") != commit):
        o = obj if isinstance(obj, dict) else {}
        name = "" if isinstance(ref, dict) and ref.get("ref") == f"refs/tags/{tag}" else ", anderer Name"
        raise Abbruch(f"Tag {_sicher(tag, TAG_RE)} zeigt nicht auf den erwarteten Commit"
                      f" {_sicher(commit, SHA40_RE)} (gefunden: {_sicher(o.get('type'), TYP_RE)}"
                      f" {_sicher(o.get('sha'), SHA40_RE)}{name}; ein Mensch prueft es)")


def latest_pruefen(rel):
    tag = rel.get("tag_name") if isinstance(rel, dict) else None
    if not isinstance(tag, str) or tag.startswith(TAG_PRAEFIX):
        raise Abbruch("releases/latest ist ein Nachweis-Release")


def dateien_pruefen(assets, dateien, vollstaendig):
    """Die Dateien eines Releases: nur die erwarteten Namen, jede fertig
    hochgeladen; mit vollstaendig alle. Gibt {Name: Kennung} zurueck."""
    if not isinstance(assets, list):
        raise Abbruch("Dateien des Releases: Antwort")
    da = {}
    for a in assets:
        if not isinstance(a, dict) or not ganz(a.get("id")) or a.get("name") not in dateien or a["name"] in da:
            raise Abbruch("Release: fremde oder doppelte Datei")
        if a.get("state") != "uploaded":
            raise Abbruch(f"Release: {a['name']} nicht fertig hochgeladen (ein Mensch loescht den Entwurf)")
        da[a["name"]] = a["id"]
    if vollstaendig and set(da) != set(dateien):
        raise Abbruch("Release: Dateien fehlen")
    return da


def datei_vergleichen(netz, repo, aid, name, inhalt):
    status, roh = netz.anfrage("GET", f"{netz.api}/repos/{repo}/releases/assets/{aid}",
                               grenze=len(inhalt), annehmen="application/octet-stream")
    if status != 200:
        raise Abbruch(f"{name} laden: HTTP {status}")
    if sha256(roh) != sha256(inhalt):
        raise Abbruch(f"{name}: abgelegt ist eine andere Datei (nie ueberschreiben)")


def upload_url_pruefen(vorlage, netz, repo, rid):
    if not isinstance(vorlage, str) or not vorlage.endswith(UPLOAD_VORLAGE):
        raise Abbruch("Upload-Adresse: Antwort")
    url = vorlage[:-len(UPLOAD_VORLAGE)]
    t = urllib.parse.urlsplit(url)
    if _herkunft(url) not in netz.token_hosts or t.query or t.fragment:
        raise Abbruch("Upload-Adresse: fremder Host")
    if t.path.lower() != f"/repos/{repo}/releases/{rid}/assets".lower():
        raise Abbruch("Upload-Adresse: anderer Pfad")
    return url


def hochladen(netz, repo, rel, name, inhalt):
    url = upload_url_pruefen(rel.get("upload_url"), netz, repo, rel["id"])
    status, roh = netz.anfrage("POST", url + "?name=" + urllib.parse.quote(name, safe=""), inhalt, "application/json")
    a = erwarte(status, roh, 201, f"{name} hochladen")
    if not isinstance(a, dict) or a.get("name") != name or a.get("state") != "uploaded" or a.get("size") != len(inhalt):
        raise Abbruch(f"{name} hochladen: Antwort passt nicht")


def entwuerfe_suchen(netz, repo, tag):
    """Entwuerfe mit diesem Tag aus der Liste der Releases (nur sie zeigt
    Entwuerfe), hoechstens SEITEN_MAX Seiten zu SEITE."""
    gefunden = []
    for seite in range(1, SEITEN_MAX + 1):
        status, roh = netz.api_json("GET", f"/repos/{repo}/releases?per_page={SEITE}&page={seite}")
        liste = erwarte(status, roh, 200, "Liste der Releases")
        if not isinstance(liste, list) or not all(isinstance(r, dict) for r in liste):
            raise Abbruch("Liste der Releases: Antwort")
        gefunden += [r for r in liste if r.get("draft") is True and r.get("tag_name") == tag]
        if len(liste) < SEITE:
            return gefunden
    raise Abbruch(f"mehr als {SEITEN_MAX} Seiten Releases: ein Entwurf ist nicht sicher auffindbar")


def release_text(k, lauf, head_sha, commit, lauf_id, wurzel, proben, bericht, shas, server, repo):
    stelle = bericht.get("stelle")
    zaehlung = f"Über alle {bericht['n']} Stellen {bericht['fehler']} Fehler bei {bericht['treffer']} Treffern"
    if stelle is not None:
        zaehlung += (f", an der gewählten Annahmestelle {stelle}: {bericht['fehler_stelle']} Fehler bei"
                     f" {bericht['treffer_stelle']} Treffern")
    name_n, name_b = dateinamen(k)
    return "\n".join([
        f"Nachweis nach dem Ende (R7) für den S-Token `{k}`, offengelegt von Validator C1 (`{C1_VALIDATOR}`).",
        "",
        f"- Geholt im Lauf [{lauf}]({server}/{repo}/actions/runs/{lauf}) von `quanten-s-nachweis.yml`"
        f" (Commit `{head_sha}`).",
        f"- Nachgerechnet im Lauf [{lauf_id}]({server}/{repo}/actions/runs/{lauf_id}) von `quanten-s-archiv.yml`"
        f" mit `aequitasd` aus Commit `{commit}` (dieses Tag).",
        f"- Die offengelegte Präparation ergibt die Wurzel der Ausgabe `{wurzel}` und ihre Proben"
        f" `{proben[0]}` und `{proben[1]}` (`wurzel_gegen: kette`).",
        f"- {zaehlung}.",
        "",
        f"`{name_n}` ist der Nachweis, unverändert, wie C1 ihn ausgab (SHA-256 `{shas[0]}`). `{name_b}` ist"
        f" der Bericht von `aequitasd quanten-s-nachweis` (SHA-256 `{shas[1]}`).",
        "",
        "Selbst nachrechnen, ohne dem Archiv zu glauben: `aequitasd` aus diesem Tag bauen"
        " (`go build ./cmd/aequitasd`), dann:",
        "",
        "```",
        f"python3 -I scripts/quanten_s_archiv.py pruefen --nachweis {name_n} --aequitasd ./aequitasd"
        f" --k {k} --wurzel {wurzel} --proben {proben[0]},{proben[1]}",
        "```",
        "",
        "Wurzel und Proben legte die Ausgabe auf der Kette fest. Der Nachweis zeigt, dass genau diese"
        " Präparation bei der Ausgabe festgelegt war, nicht, dass ein Quantenrechner gemessen hat.",
    ])


def nachpruefen(netz, repo, tag, commit, namen, dateien, abstand):
    """Die Pruefungen nach dem Veroeffentlichen, auch fuer ein schon
    veroeffentlichtes Release: Das Tag zeigt auf commit (die API kennt es
    vielleicht kurz noch nicht), releases/latest ist kein Nachweis-Release,
    und jede Datei ist ueber die oeffentliche Adresse gleich abrufbar (ohne
    Token)."""
    for versuch in range(1, TAG_VERSUCHE + 1):
        status, roh = netz.api_json("GET", f"/repos/{repo}/git/ref/tags/{tag}")
        if status == 200:
            tag_pruefen(json_lesen(roh, "Tag"), tag, commit)
            break
        if status != 404 or versuch == TAG_VERSUCHE:
            raise Abbruch(f"Tag nach dem Veroeffentlichen: HTTP {status}")
        time.sleep(abstand)
    status, roh = netz.api_json("GET", f"/repos/{repo}/releases/latest")
    if status == 200:
        latest_pruefen(json_lesen(roh, "latest"))
    elif status != 404:
        raise Abbruch(f"releases/latest: HTTP {status}")
    for n in namen:
        url = f"{netz.oeffentlich}/{repo}/releases/download/{tag}/{n}"
        status, roh = netz.anfrage("GET", url, grenze=len(dateien[n]), annehmen="application/octet-stream")
        if status != 200 or sha256(roh) != sha256(dateien[n]):
            raise Abbruch(f"{n}: oeffentlich nicht gleich abrufbar (HTTP {status})")


def ablegen(netz, repo, lauf, k, wurzel, proben, commit, lauf_id, head_sha, sha_n, sha_b, abstand=TAG_ABSTAND):
    """Job 2. Gibt "gleich" (schon abgelegt, gleiche Dateien, die Pruefungen
    nach dem Veroeffentlichen bestanden) oder "abgelegt" zurueck. Die
    Reihenfolge der Abfragen steht in UEBERGANG.md 10 (Bauplan A3)."""
    tag = TAG_PRAEFIX + k
    name_n, name_b = dateinamen(k)
    daten = artefakt_laden(netz, repo, lauf_id, f"archiv-{k}")
    dateien = zip_lesen(daten, {name_n: NACHWEIS_MAX, name_b: BERICHT_MAX}, [name_n, name_b])
    if sha256(dateien[name_n]) != sha_n or sha256(dateien[name_b]) != sha_b:
        raise Abbruch("archiv-K: SHA-256 passt nicht zu Job 1")
    nachweis = nachweis_pruefen(dateien[name_n], k)
    bericht = bericht_pruefen(json_lesen(dateien[name_b], "Bericht"), k, wurzel, proben.split(","), nachweis["n"])

    # 1. Schon veroeffentlicht (vielleicht von einem frueheren Lauf auf einem
    #    aelteren Commit)? Dann nie ueberschreiben: beide Dateien vergleichen
    #    und die Pruefungen nach dem Veroeffentlichen (7. bis 9.) nachholen,
    #    mit dem Commit, auf den das Release zeigt.
    status, roh = netz.api_json("GET", f"/repos/{repo}/releases/tags/{tag}")
    if status == 200:
        rel = release_pruefen(json_lesen(roh, "Release"), tag, None, entwurf=False)
        for name, aid in dateien_pruefen(rel.get("assets"), dateien, vollstaendig=True).items():
            datei_vergleichen(netz, repo, aid, name, dateien[name])
        frueher = rel.get("target_commitish")
        if not isinstance(frueher, str) or not SHA40_RE.fullmatch(frueher):
            raise Abbruch("Release: target_commitish ist kein Commit (ein Mensch prueft es)")
        nachpruefen(netz, repo, tag, frueher, (name_n, name_b), dateien, abstand)
        return "gleich"
    if status != 404:
        raise Abbruch(f"releases/tags: HTTP {status}")
    # 2. Ein Tag ohne veroeffentlichtes Release: GitHub naehme es beim
    #    Veroeffentlichen, target_commitish gaelte nicht.
    status, _ = netz.api_json("GET", f"/repos/{repo}/git/ref/tags/{tag}")
    if status != 404:
        raise Abbruch(f"Tag {tag} ohne veroeffentlichtes Release (HTTP {status}): ein Mensch prueft es")
    # 3. Ein Entwurf eines abgebrochenen Laufs, sonst ein neuer.
    entwuerfe = entwuerfe_suchen(netz, repo, tag)
    if len(entwuerfe) > 1:
        raise Abbruch(f"{len(entwuerfe)} Entwuerfe mit diesem Tag: ein Mensch raeumt auf")
    name = f"Quantengeld S: Nachweis {k[:8]}…{k[-4:]}"
    text = release_text(k, lauf, head_sha, commit, lauf_id, wurzel, proben.split(","), bericht, (sha_n, sha_b),
                        netz.oeffentlich, repo)
    if entwuerfe:
        rel = release_pruefen(entwuerfe[0], tag, commit, entwurf=True)
    else:
        status, roh = netz.api_json("POST", f"/repos/{repo}/releases", {
            "tag_name": tag, "target_commitish": commit, "name": name, "body": text,
            "draft": True, "prerelease": False, "make_latest": "false"})
        rel = release_pruefen(erwarte(status, roh, 201, "Entwurf anlegen"), tag, commit, entwurf=True)
    rid = rel["id"]
    # 4. Dateien: vorhandene vergleichen, fehlende hochladen.
    status, roh = netz.api_json("GET", f"/repos/{repo}/releases/{rid}/assets?per_page=100")
    da = dateien_pruefen(erwarte(status, roh, 200, "Dateien des Entwurfs"), dateien, vollstaendig=False)
    for n in (name_n, name_b):
        if n in da:
            datei_vergleichen(netz, repo, da[n], n, dateien[n])
        else:
            hochladen(netz, repo, rel, n, dateien[n])
    # 5. Direkt vor dem Veroeffentlichen: noch immer kein Tag.
    status, _ = netz.api_json("GET", f"/repos/{repo}/git/ref/tags/{tag}")
    if status != 404:
        raise Abbruch(f"Tag {tag} entstand vor dem Veroeffentlichen (HTTP {status}): ein Mensch prueft es")
    # 6. Veroeffentlichen, nie als latest.
    status, roh = netz.api_json("PATCH", f"/repos/{repo}/releases/{rid}", {
        "tag_name": tag, "target_commitish": commit, "name": name, "body": text,
        "draft": False, "make_latest": "false"})
    if release_pruefen(erwarte(status, roh, 200, "Veroeffentlichen"), tag, commit, entwurf=False)["id"] != rid:
        raise Abbruch("Veroeffentlichen: anderes Release")
    # 7. Das Tag zeigt auf diesen Commit, 8. latest ist kein Nachweis-Release,
    # 9. ueber die oeffentliche Adresse gleich abrufbar.
    nachpruefen(netz, repo, tag, commit, (name_n, name_b), dateien, abstand)
    return "abgelegt"


# --- Aufrufe ----------------------------------------------------------------------

def _ausgabe(werte):
    pfad = os.environ.get("GITHUB_OUTPUT")
    if pfad:
        with open(pfad, "a", encoding="utf-8") as f:
            for name, wert in werte.items():
                f.write(f"{name}={wert}\n")


def _zusammenfassung(zeilen):
    pfad = os.environ.get("GITHUB_STEP_SUMMARY")
    if pfad:
        with open(pfad, "a", encoding="utf-8") as f:
            f.write("\n".join(zeilen) + "\n")


def _netz_aus_umgebung():
    return Netz(os.environ.get("GITHUB_API_URL", ""), os.environ.get("GH_TOKEN", ""),
                os.environ.get("GITHUB_SERVER_URL", ""))


def _ausfuehren(argv):
    teiler = argparse.ArgumentParser(prog="quanten_s_archiv.py")
    befehle = teiler.add_subparsers(dest="befehl", required=True)
    befehle.add_parser("eingaben")
    b = befehle.add_parser("nachrechnen")
    b.add_argument("--aequitasd", required=True)
    b.add_argument("--aus", required=True)
    befehle.add_parser("ablegen")
    b = befehle.add_parser("pruefen")
    for name in ("--nachweis", "--aequitasd", "--k", "--wurzel", "--proben"):
        b.add_argument(name, required=True)
    a = teiler.parse_args(argv)

    if a.befehl == "pruefen":
        eingaben_pruefen("1", a.k, a.wurzel, a.proben)
        with open(a.nachweis, "rb") as f:
            roh = f.read(NACHWEIS_MAX + 1)
        if len(roh) > NACHWEIS_MAX:
            raise Abbruch(f"Nachweis groesser als {NACHWEIS_MAX} Byte")
        n = nachweis_pruefen(roh, a.k)
        aus, bericht = aequitasd_rechnen(os.path.abspath(a.aequitasd), roh, a.k, a.wurzel, a.proben)
        bericht_pruefen(bericht, a.k, a.wurzel, a.proben.split(","), n["n"])
        sys.stdout.write(aus.decode("utf-8"))
        print("Bestaetigt: Die Praeparation ergibt Wurzel und Proben der Ausgabe.", file=sys.stderr)
        return 0

    lauf, k, wurzel, proben = eingaben_aus_umgebung()
    if a.befehl == "eingaben":
        print("Eingaben in Ordnung.")
        return 0
    repo = _umgebung("GITHUB_REPOSITORY", REPO_RE, "owner/repo")
    if a.befehl == "nachrechnen":
        werte, bericht = nachrechnen(_netz_aus_umgebung(), repo, lauf, k, wurzel, proben,
                                     os.path.abspath(a.aequitasd), a.aus)
        _ausgabe(werte)
        _zusammenfassung([
            "## Quantengeld S: Nachweis nachgerechnet",
            "",
            f"Token `{k}`, Lauf {lauf} von `quanten-s-nachweis.yml` (Commit `{werte['head_sha']}`).",
            f"Bestätigt gegen Wurzel und Proben der Ausgabe: {bericht['fehler']} Fehler bei"
            f" {bericht['treffer']} Treffern über {bericht['n']} Stellen.",
            f"SHA-256: Nachweis `{werte['sha_nachweis']}`, Bericht `{werte['sha_bericht']}`.",
        ])
        print(f"Nachgerechnet: {bericht['fehler']} Fehler bei {bericht['treffer']} Treffern.")
        return 0
    # ablegen
    if os.environ.get("GITHUB_REF") != "refs/heads/main":
        raise Abbruch("ablegen nur auf main")
    commit = _umgebung("GITHUB_SHA", SHA40_RE, "Commit")
    lauf_id = _umgebung("GITHUB_RUN_ID", LAUF_RE, "Lauf")
    head_sha = _umgebung("HEAD_SHA", SHA40_RE, "Commit des Nachweis-Laufs aus Job 1")
    sha_n = _umgebung("SHA_NACHWEIS", HEX64_RE, "SHA-256 aus Job 1")
    sha_b = _umgebung("SHA_BERICHT", HEX64_RE, "SHA-256 aus Job 1")
    ergebnis = ablegen(_netz_aus_umgebung(), repo, lauf, k, wurzel, proben, commit, lauf_id, head_sha, sha_n, sha_b)
    tag = TAG_PRAEFIX + k
    satz = "war schon abgelegt, mit gleichen Dateien" if ergebnis == "gleich" else "ist abgelegt"
    _zusammenfassung([f"## Quantengeld S: Nachweis {satz}", "", f"Release mit dem Tag `{tag}`."])
    print(f"Release {tag}: {satz}.")
    return 0


def main(argv):
    if argv == ["--selbsttest"]:
        return selbsttest()
    try:
        return _ausfuehren(argv)
    except Abbruch as e:
        print(f"::error::{_einzeilig(str(e))}")
        return 2 if isinstance(e, Abgewiesen) else 1


# --- Selbsttest ---------------------------------------------------------------------

def selbsttest():
    """Missbrauchstests ohne Netz (nur 127.0.0.1). Der Ablauf beider Jobs aus
    dem Workflow steht in scripts/test_quanten_s_archiv.py."""
    zahl, fehler = [0], []

    def soll(ok, was):
        zahl[0] += 1
        if not ok:
            fehler.append(was)

    def wirft(f, art=Abbruch):
        try:
            f()
        except art:
            return True
        except Exception:
            return False
        return False

    # Die oeffentlichen Werte des ersten Tokens im Hauptnetz (HEUTE.md 3.3k).
    K = "a5acd86829f9b42e88e1f53c537e20f364bdc498f9e62919fc7fdfd5b161ab0f"
    W = "20aebc24f11eb6c595f733c149ea0e80a6085f5da03a889b8f85af63a933f77c"
    P0 = "167c8af901ba1dd1d84a1319b436e29c49e21c5f988a76ce7aa2de76cddafe2c"
    P1 = "132c68ba827d1f81cda9e4f18c702d69201aa070af6a37ef1d67009489a5b254"
    P = f"{P0},{P1}"

    # Eingaben (Missbrauch: Form, Zeilenumbruch, Leerzeichen, Gross, Unicode-Ziffern).
    soll(not wirft(lambda: eingaben_pruefen("44909811057", K, W, P)), "Eingaben gut")
    for lauf in ("0", "012", "1" * 21, "12a", " 12", "12\n", "١٢", "", "-1", "1e3"):
        soll(wirft(lambda: eingaben_pruefen(lauf, K, W, P), Abgewiesen), f"Lauf {lauf!r}")
    for k in (K.upper(), K[:63], K + "0", K + "\n", " " + K[1:], "0x" + K[2:], K[:63] + "g"):
        soll(wirft(lambda: eingaben_pruefen("1", k, W, P), Abgewiesen), f"K {k!r}")
        soll(wirft(lambda: eingaben_pruefen("1", K, k, P), Abgewiesen), f"Wurzel {k!r}")
    for p in (P0, f"{P0},{P1},{P0}", P.upper(), f"{P0}, {P1}", f"{P0},{P1}\n", f"{P0},{P1},", f"{P0};{P1}",
              f"{P0}\n,{P1}", f",{P0},{P1}"):
        soll(wirft(lambda: eingaben_pruefen("1", K, W, p), Abgewiesen), f"Proben {p!r}")

    # Der Lauf von quanten-s-nachweis.yml.
    repo = "eigner/Aequitas"
    gut = {"id": 44909811057, "path": NACHWEIS_WORKFLOW, "head_branch": "main", "event": "workflow_dispatch",
           "status": "completed", "conclusion": "success", "repository": {"full_name": repo},
           "head_repository": {"full_name": repo}, "head_sha": "b" * 40}
    soll(lauf_pruefen(gut, "eigner/aequitas", "44909811057") == "b" * 40, "Lauf gut")
    for feld, wert in (("id", 1), ("id", True), ("path", ".github/workflows/quanten-s-nachweis.yml@main"),
                       ("path", ".github/workflows/anderer.yml"), ("head_branch", "x"), ("event", "push"),
                       ("status", "in_progress"), ("conclusion", "failure"), ("repository", {"full_name": "fremd/x"}),
                       ("head_repository", {"full_name": "fremd/Aequitas"}), ("head_sha", "B" * 40),
                       ("head_sha", None)):
        schlecht = dict(gut, **{feld: wert})
        soll(wirft(lambda: lauf_pruefen(schlecht, repo, "44909811057")), f"Lauf {feld}={wert!r}")

    # Das Artefakt: genau eins, aus diesem Lauf, nicht verfallen, begrenzt, mit SHA-256.
    a = {"id": 7, "name": f"nachweis-{K}", "expired": False, "size_in_bytes": 22333,
         "workflow_run": {"id": 5}, "digest": "sha256:" + "c" * 64}
    soll(artefakt_waehlen({"total_count": 1, "artifacts": [a]}, f"nachweis-{K}", "5") == (7, "c" * 64),
         "Artefakt gut")
    for feld, wert in (("expired", True), ("expired", None), ("size_in_bytes", 0), ("size_in_bytes", ZIP_MAX + 1),
                       ("workflow_run", {"id": 6}), ("workflow_run", None), ("digest", None),
                       ("digest", "sha1:" + "c" * 40), ("digest", "sha256:" + "C" * 64), ("id", "7")):
        liste = {"total_count": 1, "artifacts": [dict(a, **{feld: wert})]}
        soll(wirft(lambda: artefakt_waehlen(liste, f"nachweis-{K}", "5")), f"Artefakt {feld}={wert!r}")
    soll(wirft(lambda: artefakt_waehlen({"total_count": 2, "artifacts": [a, a]}, f"nachweis-{K}", "5")),
         "zwei Artefakte")
    soll(wirft(lambda: artefakt_waehlen({"total_count": 0, "artifacts": []}, f"nachweis-{K}", "5")),
         "kein Artefakt")
    soll(wirft(lambda: artefakt_waehlen({"total_count": 2, "artifacts": [a]}, f"nachweis-{K}", "5")),
         "Liste unvollstaendig")

    # Das ZIP: nur die zwei Namen, ohne Pfade, je einmal, begrenzt.
    name_n, name_b = dateinamen(K)
    nachweis = json.dumps({"dom": DOM_NACHWEIS, "k": K, "n": 1104, "validator": C1_VALIDATOR}).encode()

    def zip_aus(eintraege, verschluesselt=False):
        puffer = io.BytesIO()
        with warnings.catch_warnings():
            warnings.simplefilter("ignore")  # doppelte Namen sind hier gewollt
            with zipfile.ZipFile(puffer, "w", zipfile.ZIP_DEFLATED) as z:
                for n, inhalt in eintraege:
                    z.writestr(n, inhalt)
        roh = bytearray(puffer.getvalue())
        if verschluesselt:
            # Bit 0 der Flags: im lokalen Kopf (Versatz 6) und im Verzeichnis (Versatz 8).
            for marke, versatz in ((b"PK\x03\x04", 6), (b"PK\x01\x02", 8)):
                i = bytes(roh).find(marke)
                roh[i + versatz] |= 0x1
        return bytes(roh)

    erlaubt = {name_n: NACHWEIS_MAX, name_b: 0}
    soll(zip_lesen(zip_aus([(name_n, nachweis), (name_b, b"x")]), erlaubt, [name_n]) == {name_n: nachweis},
         "ZIP gut")
    soll(zip_lesen(zip_aus([(name_n, nachweis)]), erlaubt, [name_n]) == {name_n: nachweis}, "ZIP ohne Bericht")
    for was, eintraege in (("fremder Eintrag", [(name_n, nachweis), ("x.json", b"{}")]),
                           ("Pfad", [("nachweis/" + name_n, nachweis)]),
                           ("Pfad zurueck", [("../" + name_n, nachweis)]),
                           ("doppelt", [(name_n, nachweis), (name_n, b"{}")]),
                           ("Nachweis fehlt", [(name_b, b"{}")]),
                           ("zu gross", [(name_n, b" " * (NACHWEIS_MAX + 1))])):
        soll(wirft(lambda: zip_lesen(zip_aus(eintraege), erlaubt, [name_n])), f"ZIP {was}")
    soll(wirft(lambda: zip_lesen(zip_aus([(name_n, nachweis)], verschluesselt=True), erlaubt, [name_n])),
         "ZIP verschluesselt")
    soll(wirft(lambda: zip_lesen(b"kein zip", erlaubt, [name_n])), "kein ZIP")
    kaputt = bytearray(zip_aus([(name_n, nachweis)]))
    stelle = bytes(kaputt).find(name_n.encode()) + len(name_n)
    kaputt[stelle] ^= 0xFF
    soll(wirft(lambda: zip_lesen(bytes(kaputt), erlaubt, [name_n])), "ZIP mit kaputtem Inhalt")

    # Der Nachweis: von C1, fuer dieses K.
    soll(nachweis_pruefen(nachweis, K)["n"] == 1104, "Nachweis gut")
    basis = json.loads(nachweis)
    for feld, wert in (("dom", "x"), ("k", "b" * 64), ("validator", "0x" + "1" * 40), ("n", 1), ("n", True),
                       ("n", N_MAX + 1)):
        soll(wirft(lambda: nachweis_pruefen(json.dumps(dict(basis, **{feld: wert})).encode(), K)),
             f"Nachweis {feld}={wert!r}")
    for roh in (b"[]", b"{", b'{"k": "%s", "k": "%s"}' % (K.encode(), K.encode()), b'{"n": NaN}',
                b"\xff\xfe", "\ufeff{}".encode()):
        soll(wirft(lambda: nachweis_pruefen(roh, K)), f"Nachweis roh {roh[:20]!r}")

    # Der Bericht: stimmig und gegen die Kette geprueft.
    b = {"k": K, "n": 1104, "v": 1, "wurzel": W, "proben": [P0, P1], "wurzel_gegen": "kette",
         "stichprobe": [552, 552], "basen_bekannt": 1104, "treffer": 540, "fehler": 0, "stelle": 0,
         "treffer_stelle": 283, "fehler_stelle": 0}
    soll(bericht_pruefen(dict(b), K, W, [P0, P1], 1104) is not None, "Bericht gut")
    ohne_stelle = {f: v for f, v in b.items() if f != "stelle"}
    soll(not wirft(lambda: bericht_pruefen(dict(ohne_stelle, treffer_stelle=0, fehler_stelle=0), K, W,
                                           [P0, P1], 1104)), "Bericht ohne Stelle")
    for feld, wert in (("k", "b" * 64), ("wurzel", "0" * 64), ("proben", [P1, P0]), ("proben", [P0]),
                       ("wurzel_gegen", ""), ("wurzel_gegen", "angegeben"), ("v", 2), ("n", 1103),
                       ("stichprobe", [552, 551]), ("stichprobe", [552]), ("basen_bekannt", 1105),
                       ("treffer", 1105), ("fehler", 541), ("treffer_stelle", 541), ("fehler_stelle", 1),
                       ("stelle", 2), ("stelle", True), ("stellen_uneinheitlich", True), ("unbekannt", 1),
                       ("treffer", True), ("fehler", -1), ("treffer", 540.0)):
        soll(wirft(lambda: bericht_pruefen(dict(b, **{feld: wert}), K, W, [P0, P1], 1104)),
             f"Bericht {feld}={wert!r}")
    soll(wirft(lambda: bericht_pruefen(dict(b, stichprobe=[1000, 104], treffer_stelle=540, stelle=1), K, W,
                                       [P0, P1], 1104)), "Treffer an der Stelle groesser als ihre Stichprobe")
    soll(wirft(lambda: bericht_pruefen(dict(ohne_stelle, treffer_stelle=3), K, W, [P0, P1], 1104)),
         "Zaehlung an der Stelle ohne Stelle")
    soll(wirft(lambda: bericht_pruefen({f: v for f, v in b.items() if f != "fehler"}, K, W, [P0, P1], 1104)),
         "Bericht ohne Feld")

    # Der Text des Releases nennt die Zaehlung in ganzen Saetzen, mit Annahmestelle 0 oder 1
    # und ohne gewaehlte Annahmestelle. Auch die 0 erscheint, obwohl sie als Wahrheitswert
    # falsch ist. Verschiedene Zahlen zeigen, dass kein Feld vertauscht ist.
    def zaehlzeile(bericht):
        t = release_text(K, "1", "a" * 40, "c" * 40, "2", W, [P0, P1], bericht, ("d" * 64, "e" * 64),
                         "https://github.com", "o/r")
        return [z for z in t.splitlines() if z.startswith("- Über alle")]
    for st in (0, 1):
        z = zaehlzeile(dict(b, fehler=7, stelle=st, fehler_stelle=2))
        soll(z == [f"- Über alle 1104 Stellen 7 Fehler bei 540 Treffern, an der gewählten Annahmestelle {st}:"
                   " 2 Fehler bei 283 Treffern."], f"Release-Text mit Annahmestelle {st}: {z}")
    z = zaehlzeile(dict(ohne_stelle, fehler=7, treffer_stelle=0, fehler_stelle=0))
    soll(z == ["- Über alle 1104 Stellen 7 Fehler bei 540 Treffern."], f"Release-Text ohne Annahmestelle: {z}")

    # Der Dienst auf 127.0.0.1: nur der Pfad mit genau k=K, begrenzt in der Zeit.
    def holen(port, pfad, methode="GET"):
        verbindung = http.client.HTTPConnection("127.0.0.1", port, timeout=5)
        try:
            verbindung.request(methode, pfad)
            antwort = verbindung.getresponse()
            return antwort.status, antwort.read()
        finally:
            verbindung.close()

    with Dienst(nachweis, K, 30) as d:
        soll(holen(d.port, f"{NACHWEIS_PFAD}?k={K}") == (200, nachweis), "Dienst gut")
        for pfad in (f"{NACHWEIS_PFAD}?k={K.upper()}", f"{NACHWEIS_PFAD}?k={K}&k={K}", f"{NACHWEIS_PFAD}?k={K}&x=1",
                     NACHWEIS_PFAD, f"{NACHWEIS_PFAD}/?k={K}", f"/api/quanten-w/validator?k={K}", "/"):
            soll(holen(d.port, pfad)[0] == 404, f"Dienst {pfad[:60]}")
        soll(holen(d.port, f"{NACHWEIS_PFAD}?k={K}", "POST")[0] in (404, 405, 501), "Dienst POST")
    with Dienst(nachweis, K, 0.3) as d:
        time.sleep(1.0)
        soll(wirft(lambda: holen(d.port, f"{NACHWEIS_PFAD}?k={K}"), OSError), "Dienst nach seiner Zeit zu")

    # Eine Zeile im Log: Der Runner teilt an \r und \n; die uebrigen Steuer-, Format- und
    # Trennzeichen werden zur Sicherheit auch Leerzeichen. Druckbares bleibt.
    soll(_einzeilig("Prüfung „gut“ – 5 € … ok") == "Prüfung „gut“ – 5 € … ok", "einzeilig: Druckbares bleibt")
    for z in ("\n", "\r", "\r\n", "\x0b", "\x0c", "\x1c", "\x85", "\u2028", "\u2029", "\x00", "\x1b", "\t",
              "\x7f", "\u202e", "\u00a0"):
        e = _einzeilig(f"x{z}::warning::y")
        soll(e == "x" + " " * len(z) + "::warning::y" and len(e.splitlines()) == 1, f"einzeilig {z!r}: {e!r}")
    # Das Protokoll des Dienstes geht nach stderr, also auch ins Log.
    puffer, alt_fehler = io.StringIO(), sys.stderr
    sys.stderr = puffer
    try:
        object.__new__(_DienstAnfrage).log_message('"%s" %s %s', "GET /x\r::warning::y\u2028::notice::z HTTP/1.1",
                                                   "404", "-")
    finally:
        sys.stderr = alt_fehler
    soll(puffer.getvalue() == 'Dienst: "GET /x ::warning::y ::notice::z HTTP/1.1" 404 -\n',
         f"Protokoll des Dienstes: {puffer.getvalue()!r}")

    # aequitasd: ein Platzhalter holt den Nachweis vom Dienst und gibt einen Bericht aus.
    with tempfile.TemporaryDirectory() as tmp:
        def platzhalter(name, verhalten):
            pfad = os.path.join(tmp, name)
            with open(pfad, "w", encoding="utf-8") as f:
                f.write(f"#!{sys.executable}\n" + _PLATZHALTER.replace("VERHALTEN", repr(verhalten))
                        .replace("ERWARTET", repr(nachweis.decode())).replace("BERICHT", repr(json.dumps(b))))
            os.chmod(pfad, stat.S_IRWXU)
            return pfad

        alt = os.environ.get("GH_TOKEN")
        os.environ["GH_TOKEN"] = "geheim-im-test"
        try:
            aus, bericht = aequitasd_rechnen(platzhalter("gut", "gut"), nachweis, K, W, P)
            soll(bericht == b and json.loads(aus) == b, "aequitasd gut (Dienst, Argumente, ohne GH_TOKEN)")
            for verhalten in ("exit1", "zu_viel", "falsche_ausgabe"):
                soll(wirft(lambda: aequitasd_rechnen(platzhalter(verhalten, verhalten), nachweis, K, W, P)),
                     f"aequitasd {verhalten}")
            soll(wirft(lambda: aequitasd_rechnen(platzhalter("haengt", "haengt"), nachweis, K, W, P, dauer=1)),
                 "aequitasd haengt")
            soll(wirft(lambda: aequitasd_rechnen(os.path.join(tmp, "fehlt"), nachweis, K, W, P)), "aequitasd fehlt")

            # Der Fehlertext von aequitasd kommt ueber main als genau eine Zeile ::error:: ins
            # Log; Wagenruecklauf, Zeilenumbruch und NEL darin beginnen keinen eigenen Befehl.
            # Eine abgewiesene Eingabe endet ebenso, mit Exit 2.
            pfad_n = os.path.join(tmp, "nachweis.json")
            with open(pfad_n, "wb") as f:
                f.write(nachweis)

            def main_ausgabe(argv):
                puffer, alt_aus = io.StringIO(), sys.stdout
                sys.stdout = puffer
                try:
                    return main(argv), puffer.getvalue()
                finally:
                    sys.stdout = alt_aus
            code, aus = main_ausgabe(["pruefen", "--nachweis", pfad_n, "--aequitasd",
                                      platzhalter("steuer", "exit1_steuer"), "--k", K, "--wurzel", W, "--proben", P])
            soll(code == 1 and aus == "::error::aequitasd: Exit 1: x ::warning::y | ::notice::z ::debug::w\n",
                 f"Meldung aus aequitasd mit Steuerzeichen: {code} {aus!r}")
            code, aus = main_ausgabe(["pruefen", "--nachweis", pfad_n, "--aequitasd", platzhalter("gut", "gut"),
                                      "--k", K.upper(), "--wurzel", W, "--proben", P])
            soll(code == 2 and aus == "::error::K: genau 64 Hex-Zeichen, klein\n", f"abgewiesen: {code} {aus!r}")
        finally:
            if alt is None:
                del os.environ["GH_TOKEN"]
            else:
                os.environ["GH_TOKEN"] = alt

    # Netz: https, http nur lokal; der Token nie an das Ziel einer Weiterleitung.
    for basis in ("http://api.github.com", "https://u:p@api.github.com", "https://api.github.com/x",
                  "https://api.github.com?x", "ftp://api.github.com", "https://", "http://127.0.0.2"):
        soll(wirft(lambda: Netz(basis, "t")), f"API-Basis {basis}")
    soll(wirft(lambda: Netz("https://api.github.com", "")), "ohne Token")
    soll(wirft(lambda: Netz("https://api.github.com", "t t")), "Token mit Leerzeichen")
    soll(Netz("https://api.github.com", "t").token_hosts == {("https", "api.github.com"),
                                                             ("https", "uploads.github.com")}, "Token-Hosts")
    soll(wirft(lambda: Netz("https://api.github.com", "t")._ziel_pruefen("http://127.0.0.1:1/x")),
         "http lokal nur bei lokaler API")
    gesehen = []

    class _Ziel(http.server.BaseHTTPRequestHandler):
        def do_GET(self):
            gesehen.append((self.server.server_address[1], self.path, self.headers.get("Authorization")))
            ziel = None
            if self.path == "/weiter/fremd":
                ziel = self.server.andere
            elif self.path == "/weiter/http":
                ziel = "http://example.com/"
            elif self.path.startswith("/kette/") and self.path != "/kette/0":
                ziel = f"/kette/{int(self.path[len('/kette/'):]) - 1}"
            if ziel is not None:
                self.send_response(302)
                self.send_header("Location", ziel)
                self.send_header("Content-Length", "0")
                self.end_headers()
                return
            inhalt = b"x" * (100 if self.path == "/gross" else 3)
            self.send_response(200)
            self.send_header("Content-Length", str(len(inhalt)))
            self.end_headers()
            self.wfile.write(inhalt)

        do_POST = do_GET

        def log_message(self, *_):
            pass

    server = [http.server.HTTPServer(("127.0.0.1", 0), _Ziel) for _ in range(2)]
    for s, o in ((server[0], server[1]), (server[1], server[0])):
        s.andere = f"http://127.0.0.1:{o.server_address[1]}/ende"
        threading.Thread(target=s.serve_forever, daemon=True).start()
    try:
        api = f"http://127.0.0.1:{server[0].server_address[1]}"
        netz = Netz(api, "geheim")
        soll(netz.anfrage("GET", api + "/weiter/fremd") == (200, b"xxx"), "Weiterleitung gefolgt")
        soll([g[2] for g in gesehen] == ["Bearer geheim", None], "Token nur an die API, nie ans Ziel")
        gesehen.clear()
        soll(netz.anfrage("GET", api + "/kette/3") == (200, b"xxx"), "3 Weiterleitungen")
        soll([g[2] for g in gesehen] == ["Bearer geheim", None, None, None],
             "auch an die API selbst nach einer Weiterleitung ohne Token")
        soll(wirft(lambda: netz.anfrage("GET", api + "/kette/4")), "mehr als 3 Weiterleitungen")
        gesehen.clear()
        soll(wirft(lambda: netz.anfrage("GET", api + "/weiter/http")), "Weiterleitung nach http")
        soll(len(gesehen) == 1, "nach http nicht verbunden")
        soll(wirft(lambda: netz.anfrage("POST", api + "/weiter/fremd", b"{}", "application/json")),
             "Weiterleitung bei POST")
        soll(wirft(lambda: netz.anfrage("GET", api + "/gross", grenze=99)), "Antwort zu gross")
        soll(netz.anfrage("GET", api + "/gross", grenze=100)[0] == 200, "Antwort genau an der Grenze")
    finally:
        for s in server:
            s.shutdown()
            s.server_close()

    # Gesamtfrist je Anfrage: Ein Server schickt den Kopf oder den Koerper
    # tropfenweise (jeder einzelne Lesevorgang waere schnell).
    class _Tropfen(http.server.BaseHTTPRequestHandler):
        def do_GET(self):
            try:
                if self.path == "/kopf":
                    self.wfile.write(b"HTTP/1.1 200 OK\r\n")
                    for _ in range(30):
                        self.wfile.write(b"X-Tropfen: 1\r\n")
                        self.wfile.flush()
                        time.sleep(0.1)
                    self.wfile.write(b"Content-Length: 0\r\n\r\n")
                    return
                self.send_response(200)
                self.send_header("Content-Length", "30")
                self.end_headers()
                for _ in range(30):
                    self.wfile.write(b"x")
                    self.wfile.flush()
                    time.sleep(0.1)
            except OSError:
                pass

        def log_message(self, *_):
            pass

    tropfen = http.server.ThreadingHTTPServer(("127.0.0.1", 0), _Tropfen)
    threading.Thread(target=tropfen.serve_forever, daemon=True).start()
    try:
        api = f"http://127.0.0.1:{tropfen.server_address[1]}"
        for pfad in ("/kopf", "/koerper"):
            beginn = time.monotonic()
            soll(wirft(lambda: Netz(api, "geheim", gesamt=1).anfrage("GET", api + pfad)),
                 f"tropfend {pfad}: Abbruch")
            soll(time.monotonic() - beginn < 1.8, f"tropfend {pfad}: Abbruch mit der Frist")
        soll(Netz(api, "geheim", gesamt=10).anfrage("GET", api + "/koerper") == (200, b"x" * 30),
             "tropfend innerhalb der Frist")
    finally:
        tropfen.shutdown()
        tropfen.server_close()

    # Upload-Adresse: nur API-Host oder uploads.github.com, genau dieser Pfad.
    netz = Netz("https://api.github.com", "t")
    gut_url = "https://uploads.github.com/repos/eigner/Aequitas/releases/9/assets{?name,label}"
    soll(upload_url_pruefen(gut_url, netz, "eigner/aequitas", 9).endswith("/releases/9/assets"), "Upload gut")
    for url in ("https://uploads.github.com/repos/eigner/Aequitas/releases/9/assets",
                "https://uploads.example.com/repos/eigner/Aequitas/releases/9/assets{?name,label}",
                "http://uploads.github.com/repos/eigner/Aequitas/releases/9/assets{?name,label}",
                "https://uploads.github.com/repos/fremd/Aequitas/releases/9/assets{?name,label}",
                "https://uploads.github.com/repos/eigner/Aequitas/releases/8/assets{?name,label}",
                "https://uploads.github.com/repos/eigner/Aequitas/releases/9/assets?x=1{?name,label}", None):
        soll(wirft(lambda: upload_url_pruefen(url, netz, "eigner/aequitas", 9)), f"Upload {url}")

    # Release, Tag, latest, Dateien (Job 2): Entwurf auf einem anderen Commit,
    # Tag auf einem anderen Commit, annotiertes Tag.
    tag, c = TAG_PRAEFIX + K, "c" * 40
    rel = {"id": 3, "tag_name": tag, "draft": True, "target_commitish": c}
    soll(release_pruefen(rel, tag, c, True) is rel, "Entwurf gut")
    for feld, wert in (("target_commitish", "d" * 40), ("target_commitish", "main"), ("draft", False),
                       ("tag_name", tag + "x"), ("id", "3"), ("id", 0)):
        soll(wirft(lambda: release_pruefen(dict(rel, **{feld: wert}), tag, c, True)), f"Entwurf {feld}={wert!r}")
    soll(not wirft(lambda: release_pruefen(dict(rel, draft=False, target_commitish="alt"), tag, None, False)),
         "veroeffentlicht auf einem aelteren Commit: nur Dateivergleich")
    ref = {"ref": f"refs/tags/{tag}", "object": {"type": "commit", "sha": c}}
    soll(not wirft(lambda: tag_pruefen(ref, tag, c)), "Tag gut")
    for schlecht in (dict(ref, object={"type": "commit", "sha": "d" * 40}), dict(ref, object={"type": "tag", "sha": c}),
                     dict(ref, ref=f"refs/tags/{tag}x"), dict(ref, object=None), []):
        soll(wirft(lambda: tag_pruefen(schlecht, tag, c)), f"Tag {str(schlecht)[:60]}")

    # Die Meldung nennt den erwarteten Commit und Typ und SHA des Tags. Sie geht als ::error::
    # ins Log; ein Wert ohne gepruefte Form (Zeilenumbruch, Wagenruecklauf, Grossbuchstaben,
    # Leerzeichen, Umlaut, zu lang, kein Text) erscheint als "?". Die kurzen Typen pruefen die
    # Zeichenklasse von TYP_RE, die langen die Laenge.
    def meldung(f):
        try:
            f()
        except Abbruch as e:
            return str(e)
        return ""
    m = meldung(lambda: tag_pruefen(dict(ref, object={"type": "commit", "sha": "d" * 40}), tag, c))
    soll(m == f"Tag {tag} zeigt nicht auf den erwarteten Commit {c} (gefunden: commit {'d' * 40};"
              " ein Mensch prueft es)", f"Tag-Meldung: {m}")
    m = meldung(lambda: tag_pruefen(dict(ref, object={"type": "tag", "sha": c}), tag, c))
    soll(f"(gefunden: tag {c};" in m, f"Tag-Meldung annotiert: {m}")
    m = meldung(lambda: tag_pruefen(dict(ref, ref=f"refs/tags/{tag}x"), tag, c))
    soll(f"(gefunden: commit {c}, anderer Name;" in m, f"Tag-Meldung anderer Name: {m}")
    for typ, sha, gefunden in (("tag\n::warning::x", c, f"? {c}"), ("commit", "D" * 40, "commit ?"),
                               ("a" * 11, c + "\n", "? ?"), (None, 5, "? ?"), ("\n::x", c, f"? {c}"),
                               ("\r::x", c, f"? {c}"), ("Commit", c, f"? {c}"), ("co mmit", c, f"? {c}"),
                               ("cömmit", c, f"? {c}")):
        m = meldung(lambda: tag_pruefen(dict(ref, object={"type": typ, "sha": sha}), tag, c))
        soll(f"(gefunden: {gefunden};" in m and "\n" not in m and "\r" not in m and "::" not in m,
             f"Tag-Meldung {typ!r} {sha!r}: {m!r}")
    m = meldung(lambda: tag_pruefen(ref, tag + "\n::x", "C" * 40))
    soll(m.startswith(f"Tag ? zeigt nicht auf den erwarteten Commit ? (gefunden: commit {c}, anderer Name;")
         and "\n" not in m, f"Tag-Meldung mit fremdem Tag und Commit: {m!r}")
    soll(not wirft(lambda: latest_pruefen({"tag_name": "app-v1.3.3"})), "latest gut")
    for schlecht in ({"tag_name": tag}, {"tag_name": TAG_PRAEFIX + "x"}, {"tag_name": None}, {}):
        soll(wirft(lambda: latest_pruefen(schlecht)), f"latest {schlecht}")
    d = {name_n: b"", name_b: b""}
    soll(dateien_pruefen([{"id": 1, "name": name_n, "state": "uploaded"}], d, False) == {name_n: 1}, "Dateien gut")
    for assets, voll in (([{"id": 1, "name": "x", "state": "uploaded"}], False),
                         ([{"id": 1, "name": name_n, "state": "open"}], False),
                         ([{"id": 1, "name": name_n, "state": "uploaded"}] * 2, False),
                         ([{"id": 1, "name": name_n, "state": "uploaded"}], True), (None, False)):
        soll(wirft(lambda: dateien_pruefen(assets, d, voll)), f"Dateien {str(assets)[:60]} {voll}")

    # C1 wie in quanten-s-nachweis.yml.
    wurzel_repo = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
    with open(os.path.join(wurzel_repo, NACHWEIS_WORKFLOW), encoding="utf-8") as f:
        soll(f'C1_VALIDATOR: "{C1_VALIDATOR}"' in f.read(), "C1 wie in quanten-s-nachweis.yml")

    # Quelltextwache: Skript, Test ohne Netz und Workflow enthalten kein unsichtbares
    # Zeichen. Steuer-, Format- und Trennzeichen (etwa eines, das die Anzeige umdreht)
    # stehen nur als Escape; erlaubt sind nur Zeilenumbruch und Tab. Gelesen wird ohne
    # Umwandlung der Zeilenenden (newline=""), sonst wuerde jedes CR vorher zum
    # Zeilenumbruch. Ein einzelnes CR beendet fuer Python die Zeile, und manche Anzeige
    # schreibt den Code dahinter ueber einen Kommentar.
    def unsichtbar(pfad):
        with open(pfad, encoding="utf-8", newline="") as f:
            return [hex(ord(z)) for z in f.read() if not z.isprintable() and z not in "\n\t"]

    with tempfile.TemporaryDirectory() as tmp:
        probe = os.path.join(tmp, "probe.py")
        for name, inhalt, erwartet in (("gut", "a = 1  # cömmit\n\tb = 2\n", []),
                                       ("CR", "a = 1  # x\rb = 2\n", ["0xd"]),
                                       ("CRLF", "a = 1\r\nb = 2\n", ["0xd"]),
                                       ("U+202E", "# " + chr(0x202E) + "x\n", ["0x202e"]),
                                       ("U+FEFF", chr(0xFEFF) + "a = 1\n", ["0xfeff"])):
            with open(probe, "w", encoding="utf-8", newline="") as f:
                f.write(inhalt)
            soll(unsichtbar(probe) == erwartet, f"Quelltextwache {name}: {unsichtbar(probe)}")
    for datei in (os.path.abspath(__file__), os.path.join(wurzel_repo, "scripts", "test_quanten_s_archiv.py"),
                  os.path.join(wurzel_repo, ".github", "workflows", "quanten-s-archiv.yml")):
        roh = unsichtbar(datei)
        soll(not roh, f"{os.path.basename(datei)}: unsichtbare Zeichen {roh[:5]}")

    for f in fehler:
        print("FEHLER:", f)
    print(f"Selbsttest: {zahl[0]} Pruefungen, {len(fehler)} Fehler")
    return 1 if fehler else 0


# Platzhalter fuer aequitasd im Selbsttest: prueft die Argumente, holt den
# Nachweis vom Dienst und gibt den Bericht aus (oder verhaelt sich falsch).
_PLATZHALTER = r'''
import os, sys, time, urllib.request
verhalten = VERHALTEN
a = sys.argv[1:]
if "GH_TOKEN" in os.environ or a[0] != "quanten-s-nachweis" or len(a) != 9:
    sys.exit(3)
api = a[a.index("--validatoren") + 1].split("=", 1)[1]
k = a[a.index("--k") + 1]
roh = urllib.request.build_opener(urllib.request.ProxyHandler({})).open(
    api + "/api/quanten-w/validator/nachweis?k=" + k, timeout=5).read()
if roh.decode() != ERWARTET:
    sys.exit(4)
if verhalten == "exit1":
    print("FEHLER: BEFUND", file=sys.stderr)
    sys.exit(1)
if verhalten == "exit1_steuer":
    sys.stderr.buffer.write(b"x\r::warning::y\n::notice::z\xc2\x85::debug::w")
    sys.exit(1)
if verhalten == "zu_viel":
    sys.stdout.write("x" * (70 * 1024))
    sys.exit(0)
if verhalten == "haengt":
    time.sleep(30)
if verhalten == "falsche_ausgabe":
    print("[RPC] Warnung vor dem JSON")
print(BERICHT)
'''


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
