#!/usr/bin/env python3
"""Test ohne Netz fuer quanten-s-archiv.yml (UEBERGANG.md 10, Bauplan A3).

Laesst beide Jobs aus der Workflow-Datei gegen eine nachgestellte GitHub-API
auf 127.0.0.1 laufen: die run-Schritte so, wie sie dort stehen, mit den
Werten aus env: (Ausdruecke ${{ ... }} nur aus einer festen Liste; ein
unbekannter Ausdruck ist ein Fehler des Tests). Statt aequitasd laeuft ein
Platzhalter, der den Nachweis vom Dienst des Skripts holt und einen Bericht
ausgibt; den Schritt mit go build laesst der Test aus. Ein zweiter Server
spielt den Speicher hinter den Weiterleitungen und die oeffentlichen
Adressen der Releases.

Geprueft werden der Gutfall, das Fortsetzen eines Entwurfs, jede
Abbruchstelle von Job 2 (auch Antworten wie 403 und 5xx), Abbrueche von
Job 1 (auch ein Fehlertext von aequitasd mit Steuerzeichen: im Log steht
davon nur eine Zeile ::error::) und dass der Token nie an den zweiten
Server geht. Dazu feste
Eigenschaften des Workflows: Rechte je Job, gepinnte Actions, keine
Ausdruecke in run:, Job 2 nur mit `ablegen` und nur auf main.

Braucht PyYAML (im CI-Job workflows installiert). Aufruf im Repo:
  python3 -I scripts/test_quanten_s_archiv.py
"""

import hashlib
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
import urllib.parse
import zipfile

import yaml

WURZEL_REPO = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
WORKFLOW = os.path.join(WURZEL_REPO, ".github", "workflows", "quanten-s-archiv.yml")
REPO = "eigner/Aequitas"
C1 = "0x3066639af1653325100c1074a9696612dbdc42dc"
K = "a5acd86829f9b42e88e1f53c537e20f364bdc498f9e62919fc7fdfd5b161ab0f"
W = "20aebc24f11eb6c595f733c149ea0e80a6085f5da03a889b8f85af63a933f77c"
P0 = "167c8af901ba1dd1d84a1319b436e29c49e21c5f988a76ce7aa2de76cddafe2c"
P1 = "132c68ba827d1f81cda9e4f18c702d69201aa070af6a37ef1d67009489a5b254"
LAUF = 44909811057
LAUF_ARCHIV = 50000000001
COMMIT = "c" * 40
HEAD = "b" * 40
TOKEN = "test-token-123"
TAG = "quanten-s-nachweis-" + K
NAME_N, NAME_B = f"nachweis-{K}-c1.json", f"bericht-{K}.json"
NACHWEIS = json.dumps({"dom": "aequitas-quanten-s-nachweis-v1", "k": K, "n": 1104, "validator": C1,
                       "werte": ["0"] * 3, "sig": "0x" + "1" * 130}).encode()
BERICHT = {"k": K, "n": 1104, "v": 1, "wurzel": W, "proben": [P0, P1], "wurzel_gegen": "kette",
           "stichprobe": [552, 552], "basen_bekannt": 1104, "treffer": 540, "fehler": 0, "stelle": 0,
           "treffer_stelle": 283, "fehler_stelle": 0}
USES_ERLAUBT = {
    "actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1",
    "actions/setup-go@d8cbb8045d7f43706b9177cceb36c1f91a6644d5",
    "actions/upload-artifact@cf430e030ddbb5b0abf93d22962f4752f3646cd9",
}
GO_BUILD = 'go build -o "$RUNNER_TEMP/aequitasd" ./cmd/aequitasd'
# Fehlertext eines feindlichen aequitasd: Wagenruecklauf, Zeilenumbruch und NEL vor
# Workflow-Befehlen. Im Log darf daraus nur die eine Zeile STEUER_ZEILE werden.
STEUER = b"x\r::warning::y\n::notice::z\xc2\x85::debug::w"
STEUER_ZEILE = "::error::aequitasd: Exit 1: x ::warning::y | ::notice::z ::debug::w"

FEHLER = []
ZAHL = [0]


def soll(ok, was):
    ZAHL[0] += 1
    if not ok:
        FEHLER.append(was)


def sha256(d):
    return hashlib.sha256(d).hexdigest()


def zip_aus(eintraege):
    puffer = io.BytesIO()
    with zipfile.ZipFile(puffer, "w", zipfile.ZIP_DEFLATED) as z:
        for name, inhalt in eintraege:
            z.writestr(name, inhalt)
    return puffer.getvalue()


# --- Nachgestellte API ------------------------------------------------------------

ROUTEN = (
    ("GET", r"/actions/runs/(\d+)", "lauf"),
    ("GET", r"/actions/runs/(\d+)/artifacts", "artefakte"),
    ("GET", r"/actions/artifacts/(\d+)/zip", "zip"),
    ("GET", r"/releases/tags/([^/]+)", "release_tag"),
    ("GET", r"/git/ref/tags/([^/]+)", "git_ref"),
    ("GET", r"/releases", "liste"),
    ("POST", r"/releases", "anlegen"),
    ("GET", r"/releases/latest", "latest"),
    ("GET", r"/releases/(\d+)/assets", "dateien"),
    ("POST", r"/releases/(\d+)/assets", "hochladen"),
    ("GET", r"/releases/assets/(\d+)", "datei"),
    ("PATCH", r"/releases/(\d+)", "aendern"),
)


class Lage:
    """Zustand der nachgestellten API. stoerung[route] ist eine Liste von
    Antworten fuer die naechsten Aufrufe der Route (None: normal)."""

    def __init__(self):
        self.laeufe = {LAUF: {"id": LAUF, "path": ".github/workflows/quanten-s-nachweis.yml", "head_branch": "main",
                              "event": "workflow_dispatch", "status": "completed", "conclusion": "success",
                              "repository": {"full_name": REPO}, "head_repository": {"full_name": REPO},
                              "head_sha": HEAD}}
        self.artefakte = []
        self.releases = []
        self.tags = {}
        self.latest = "app-v1.3.3"
        self.stoerung = {}
        self.anfragen = []
        self.mock_fehler = []
        self.naechste = 1000
        self.tag_nach_veroeffentlichen = "commit"
        self.tag_verzoegert = 0
        self.tag_entsteht_bei_abfrage = None
        self.git_ref_abfragen = 0
        self.oeffentlich = None  # "laenger" oder "anders" (gleich lang): die oeffentliche Datei
        self.api = self.fremd = None

    def neue_id(self):
        self.naechste += 1
        return self.naechste

    def artefakt(self, lauf, name, zipdaten, **mehr):
        self.artefakte.append(dict({"id": self.neue_id(), "name": name, "run": lauf, "zip": zipdaten}, **mehr))

    def release(self, draft, target, dateien, state="uploaded"):
        r = {"id": self.neue_id(), "tag_name": TAG, "target_commitish": target, "draft": draft, "name": "x",
             "body": "x", "assets": [{"id": self.neue_id(), "name": n, "state": state, "daten": d}
                                     for n, d in dateien.items()]}
        self.releases.append(r)
        if not draft:
            self.tags[TAG] = {"typ": "commit", "sha": target, "verzoegert": 0}
        return r

    def schreibende(self):
        return [a for a in self.anfragen if a[1] in ("POST", "PATCH")]

    def veroeffentlicht(self):
        return [r for r in self.releases if not r["draft"] and r["tag_name"] == TAG]

    # JSON wie GitHub (nur die Felder, die das Skript liest, und ein paar mehr).
    def asset_json(self, r, a):
        return {"id": a["id"], "name": a["name"], "state": a["state"], "size": len(a["daten"]),
                "browser_download_url": f"{self.fremd}/{REPO}/releases/download/{r['tag_name']}/{a['name']}"}

    def rel_json(self, r):
        return {"id": r["id"], "tag_name": r["tag_name"], "target_commitish": r["target_commitish"],
                "draft": r["draft"], "prerelease": False, "name": r["name"], "body": r["body"],
                "upload_url": f"{self.api}/repos/{REPO}/releases/{r['id']}/assets{{?name,label}}",
                "assets": [self.asset_json(r, a) for a in r["assets"]]}

    def _release(self, rid):
        return next((r for r in self.releases if r["id"] == rid), None)

    def _asset(self, aid):
        for r in self.releases:
            for a in r["assets"]:
                if a["id"] == aid:
                    return r, a
        return None, None

    def api_route(self, h, methode, daten):
        t = urllib.parse.urlsplit(h.path)
        frage = urllib.parse.parse_qs(t.query)
        praefix = f"/repos/{REPO}"
        if not t.path.startswith(praefix):
            return h.json(404, {"message": "Not Found"})
        rest = t.path[len(praefix):]
        for m_route, muster, name in ROUTEN:
            m = re.fullmatch(muster, rest)
            if m and m_route == methode:
                liste = self.stoerung.get(name)
                if liste:
                    status = liste.pop(0)
                    if status is not None:
                        return h.json(status, {"message": "gestoert"})
                return getattr(self, "r_" + name)(h, m, frage, daten)
        return h.json(404, {"message": "Not Found"})

    def r_lauf(self, h, m, frage, daten):
        lauf = self.laeufe.get(int(m[1]))
        return h.json(200, lauf) if lauf else h.json(404, {"message": "Not Found"})

    def r_artefakte(self, h, m, frage, daten):
        name = frage.get("name", [None])[0]
        arts = [a for a in self.artefakte if a["run"] == int(m[1]) and (name is None or a["name"] == name)]
        return h.json(200, {"total_count": len(arts), "artifacts": [
            {"id": a["id"], "name": a["name"], "expired": a.get("expired", False),
             "size_in_bytes": len(a["zip"]), "workflow_run": {"id": a["run"]},
             "digest": a.get("digest", "sha256:" + sha256(a["zip"]))} for a in arts]})

    def r_zip(self, h, m, frage, daten):
        if not any(a["id"] == int(m[1]) for a in self.artefakte):
            return h.json(404, {"message": "Not Found"})
        return h.antwort(302, ort=f"{self.fremd}/blob/artefakt/{m[1]}")

    def r_release_tag(self, h, m, frage, daten):
        tag = urllib.parse.unquote(m[1])
        r = [x for x in self.releases if not x["draft"] and x["tag_name"] == tag]
        return h.json(200, self.rel_json(r[0])) if r else h.json(404, {"message": "Not Found"})

    def r_git_ref(self, h, m, frage, daten):
        tag = urllib.parse.unquote(m[1])
        self.git_ref_abfragen += 1
        if self.tag_entsteht_bei_abfrage == self.git_ref_abfragen:
            self.tags[tag] = {"typ": "commit", "sha": COMMIT, "verzoegert": 0}
        t = self.tags.get(tag)
        if t is None:
            return h.json(404, {"message": "Not Found"})
        if t["verzoegert"] > 0:
            t["verzoegert"] -= 1
            return h.json(404, {"message": "Not Found"})
        return h.json(200, {"ref": f"refs/tags/{tag}", "object": {"type": t["typ"], "sha": t["sha"]}})

    def r_liste(self, h, m, frage, daten):
        seite, je = int(frage["page"][0]), int(frage["per_page"][0])
        alle = list(reversed(self.releases))
        return h.json(200, [self.rel_json(r) for r in alle[(seite - 1) * je:seite * je]])

    def r_anlegen(self, h, m, frage, daten):
        b = json.loads(daten)
        r = {"id": self.neue_id(), "tag_name": b["tag_name"], "target_commitish": b["target_commitish"],
             "draft": b["draft"], "name": b["name"], "body": b["body"], "assets": [], "anlegen": b}
        self.releases.append(r)
        return h.json(201, self.rel_json(r))

    def r_latest(self, h, m, frage, daten):
        if self.latest is None:
            return h.json(404, {"message": "Not Found"})
        return h.json(200, {"tag_name": TAG if self.latest == "nachweis" else self.latest})

    def r_dateien(self, h, m, frage, daten):
        r = self._release(int(m[1]))
        return h.json(200, [self.asset_json(r, a) for a in r["assets"]]) if r else h.json(404, {})

    def r_hochladen(self, h, m, frage, daten):
        r = self._release(int(m[1]))
        name = frage["name"][0]
        if r is None or any(a["name"] == name for a in r["assets"]):
            return h.json(422, {"message": "already_exists"})
        a = {"id": self.neue_id(), "name": name, "state": "uploaded", "daten": daten}
        r["assets"].append(a)
        return h.json(201, self.asset_json(r, a))

    def r_datei(self, h, m, frage, daten):
        r, a = self._asset(int(m[1]))
        return h.antwort(302, ort=f"{self.fremd}/blob/asset/{m[1]}") if a else h.json(404, {})

    def r_aendern(self, h, m, frage, daten):
        r = self._release(int(m[1]))
        b = json.loads(daten)
        if r is None:
            return h.json(404, {})
        for feld in ("name", "body", "tag_name", "target_commitish"):
            if feld in b:
                r[feld] = b[feld]
        r["aendern"] = b
        if b.get("draft") is False and r["draft"]:
            r["draft"] = False
            if r["tag_name"] not in self.tags and self.tag_nach_veroeffentlichen != "nie":
                self.tags[r["tag_name"]] = {
                    "typ": "tag" if self.tag_nach_veroeffentlichen == "annotiert" else "commit",
                    "sha": "d" * 40 if self.tag_nach_veroeffentlichen == "anders" else r["target_commitish"],
                    "verzoegert": self.tag_verzoegert}
        return h.json(200, self.rel_json(r))

    def fremd_route(self, h, methode):
        if methode != "GET":
            return h.antwort(405)
        pfad = urllib.parse.urlsplit(h.path).path
        m = re.fullmatch(r"/blob/artefakt/(\d+)", pfad)
        if m:
            a = next((x for x in self.artefakte if x["id"] == int(m[1])), None)
            return h.antwort(200, a["zip"], "application/zip") if a else h.antwort(404)
        m = re.fullmatch(r"/blob/(asset|oeffentlich)/(\d+)", pfad)
        if m:
            r, a = self._asset(int(m[2]))
            if a is None:
                return h.antwort(404)
            inhalt = a["daten"]
            if m[1] == "oeffentlich" and self.oeffentlich == "laenger":
                inhalt += b" "
            elif m[1] == "oeffentlich" and self.oeffentlich == "anders":
                inhalt = inhalt[:-1] + (b"0" if inhalt[-1:] != b"0" else b"1")
            return h.antwort(200, inhalt, "application/octet-stream")
        m = re.fullmatch(rf"/{re.escape(REPO)}/releases/download/([^/]+)/([^/]+)", pfad)
        if m:
            for r in self.veroeffentlicht():
                if r["tag_name"] == urllib.parse.unquote(m[1]):
                    for a in r["assets"]:
                        if a["name"] == urllib.parse.unquote(m[2]):
                            return h.antwort(302, ort=f"/blob/oeffentlich/{a['id']}")
        return h.antwort(404)


def server_fuer(lage, wo):
    class H(http.server.BaseHTTPRequestHandler):
        def log_message(self, *_):
            pass

        def antwort(self, status, koerper=b"", typ="application/json", ort=None):
            self.send_response(status)
            if ort:
                self.send_header("Location", ort)
            self.send_header("Content-Type", typ)
            self.send_header("Content-Length", str(len(koerper)))
            self.end_headers()
            self.wfile.write(koerper)

        def json(self, status, obj):
            self.antwort(status, json.dumps(obj).encode())

        def behandeln(self, methode):
            laenge = int(self.headers.get("Content-Length") or 0)
            daten = self.rfile.read(laenge) if laenge else b""
            lage.anfragen.append((wo, methode, self.path, self.headers.get("Authorization")))
            try:
                if wo == "api":
                    lage.api_route(self, methode, daten)
                else:
                    lage.fremd_route(self, methode)
            except Exception as e:  # ein Fehler der Nachstellung, nicht des Skripts
                lage.mock_fehler.append(repr(e))
                self.antwort(599)

        def do_GET(self):
            self.behandeln("GET")

        def do_POST(self):
            self.behandeln("POST")

        def do_PATCH(self):
            self.behandeln("PATCH")

    s = http.server.ThreadingHTTPServer(("127.0.0.1", 0), H)
    threading.Thread(target=s.serve_forever, daemon=True).start()
    return s


# --- Workflow ausfuehren --------------------------------------------------------------

def ausdruecke_ersetzen(text, werte):
    def ersetzen(m):
        if m[1] not in werte:
            raise AssertionError(f"unbekannter Ausdruck im Workflow: {m[0]}")
        return werte[m[1]]
    return re.sub(r"\$\{\{\s*(.*?)\s*\}\}", ersetzen, text)


def job_ausfuehren(wf, job, werte, basis_env, auslassen=()):
    """Fuehrt die run-Schritte eines Jobs aus. Gibt (Exit, Ausgabe) zurueck."""
    ausgabe = []
    umgebung = dict(basis_env)
    for name, wert in (wf.get("env") or {}).items():
        umgebung[name] = ausdruecke_ersetzen(str(wert), werte)
    for schritt in wf["jobs"][job]["steps"]:
        if "uses" in schritt:
            continue
        if schritt["run"] in auslassen:
            continue
        env = dict(umgebung)
        for name, wert in (schritt.get("env") or {}).items():
            env[name] = ausdruecke_ersetzen(str(wert), werte)
        p = subprocess.run(["bash", "--noprofile", "--norc", "-eo", "pipefail", "-c", schritt["run"]],
                           cwd=WURZEL_REPO, env=env, capture_output=True, timeout=120)
        ausgabe.append((p.stdout + p.stderr).decode("utf-8", "replace"))
        if p.returncode != 0:
            return p.returncode, "\n".join(ausgabe)
    return 0, "\n".join(ausgabe)


class Umgebung:
    """Zwei Server (API und Speicher/oeffentlich) und ein Arbeitsverzeichnis."""

    def __init__(self, lage):
        self.lage = lage
        self.api = server_fuer(lage, "api")
        self.fremd = server_fuer(lage, "fremd")
        lage.api = f"http://127.0.0.1:{self.api.server_address[1]}"
        lage.fremd = f"http://127.0.0.1:{self.fremd.server_address[1]}"
        self.tmp = tempfile.TemporaryDirectory()
        self.temp = self.tmp.name
        self.ausgabe = os.path.join(self.temp, "github_output")
        open(self.ausgabe, "w").close()

    def env(self, ref="refs/heads/main"):
        return {"PATH": os.environ.get("PATH", "/usr/bin:/bin"), "HOME": self.temp, "LANG": "C.UTF-8",
                "RUNNER_TEMP": self.temp, "GITHUB_API_URL": self.lage.api, "GITHUB_SERVER_URL": self.lage.fremd,
                "GITHUB_REPOSITORY": REPO, "GITHUB_SHA": COMMIT, "GITHUB_RUN_ID": str(LAUF_ARCHIV),
                "GITHUB_REF": ref, "GITHUB_OUTPUT": self.ausgabe,
                "GITHUB_STEP_SUMMARY": os.path.join(self.temp, "summary")}

    def schliessen(self):
        for s in (self.api, self.fremd):
            s.shutdown()
            s.server_close()
        self.tmp.cleanup()


def platzhalter(pfad, verhalten="gut"):
    """aequitasd: holt den Nachweis vom Dienst des Skripts, prueft ihn und gibt
    BERICHT aus; "befund" meldet einen Befund wie aequitasd (Exit 1, nichts auf
    stdout), "steuer" ebenso mit STEUER als Fehlertext, "nicht_kette" gibt einen
    Bericht aus, der nicht gegen Wurzel und Proben der Ausgabe geprueft ist."""
    with open(pfad, "w", encoding="utf-8") as f:
        f.write(f"""#!{sys.executable}
import json, sys, urllib.request
a = sys.argv[1:]
api = a[a.index("--validatoren") + 1].split("=", 1)[1]
roh = urllib.request.build_opener(urllib.request.ProxyHandler({{}})).open(
    api + "/api/quanten-w/validator/nachweis?k=" + a[a.index("--k") + 1], timeout=5).read()
if roh == {NACHWEIS!r} and {verhalten!r} == "steuer":
    sys.stderr.buffer.write({STEUER!r})
    sys.exit(1)
if roh != {NACHWEIS!r} or {verhalten!r} == "befund":
    print("FEHLER: BEFUND", file=sys.stderr)
    sys.exit(1)
bericht = {BERICHT!r}
if {verhalten!r} == "nicht_kette":
    bericht["wurzel_gegen"] = "eingabe"
print(json.dumps(bericht, indent=2))
""")
    os.chmod(pfad, stat.S_IRWXU)


def werte_job1(k=K):
    return {"inputs.lauf": str(LAUF), "inputs.k": k, "inputs.wurzel": W, "inputs.proben": f"{P0},{P1}",
            "github.token": TOKEN}


def job1(wf, aendern=None, verhalten="gut", k=K):
    """Job 1 gegen eine frische Lage; aendern(lage) stellt den Fall her.
    Gibt (Exit, Ausgabe, Lage, Ausgaben des Jobs, Archiv-Verzeichnis) zurueck."""
    lage = Lage()
    lage.artefakt(LAUF, f"nachweis-{K}", zip_aus([(NAME_N, NACHWEIS), (NAME_B, b"{}")]))
    if aendern:
        aendern(lage)
    u = Umgebung(lage)
    try:
        platzhalter(os.path.join(u.temp, "aequitasd"), verhalten)
        code, aus = job_ausfuehren(wf, "nachrechnen", werte_job1(k), u.env(), auslassen=(GO_BUILD,))
        with open(u.ausgabe, encoding="utf-8") as f:
            werte = dict(z.split("=", 1) for z in f.read().splitlines() if "=" in z)
        archiv = {}
        verz = os.path.join(u.temp, "archiv")
        if os.path.isdir(verz):
            for n in sorted(os.listdir(verz)):
                with open(os.path.join(verz, n), "rb") as f:
                    archiv[n] = f.read()
        return code, aus, lage, werte, archiv
    finally:
        u.schliessen()


def job2(wf, archiv, werte1, aendern=None, ref="refs/heads/main"):
    """Job 2 gegen eine frische Lage mit dem Artefakt archiv-K aus Job 1."""
    lage = Lage()
    lage.artefakt(LAUF_ARCHIV, f"archiv-{K}", zip_aus(sorted(archiv.items())))
    if aendern:
        aendern(lage)
    u = Umgebung(lage)
    werte = dict(werte_job1(), **{f"needs.nachrechnen.outputs.{n}": v for n, v in werte1.items()})
    try:
        code, aus = job_ausfuehren(wf, "ablegen", werte, u.env(ref))
        return code, aus, lage
    finally:
        u.schliessen()


def ohne_token_beim_speicher(lage, was):
    soll(all(a[3] is None for a in lage.anfragen if a[0] == "fremd"), f"{was}: Token beim Speicher")
    soll(all(a[3] == f"Bearer {TOKEN}" for a in lage.anfragen if a[0] == "api"), f"{was}: API ohne Token")
    soll(not lage.mock_fehler, f"{was}: Fehler der Nachstellung {lage.mock_fehler}")


# --- Feste Eigenschaften des Workflows ----------------------------------------------------

def workflow_pruefen(wf, roh):
    an = wf.get(True) or wf.get("on")  # YAML 1.1 liest "on" als True
    soll(list(an) == ["workflow_dispatch"], "nur workflow_dispatch")
    ein = an["workflow_dispatch"]["inputs"]
    soll(ein["ablegen"] == {"description": ein["ablegen"]["description"], "type": "boolean", "default": False},
         "ablegen: boolean, Vorgabe false")
    soll(all(ein[n].get("required") is True for n in ("lauf", "k", "wurzel", "proben")), "Pflichteingaben")
    soll(wf.get("permissions") == {}, "oben keine Rechte")
    soll(wf.get("concurrency") == {"group": "quanten-s-archiv", "cancel-in-progress": False}, "concurrency")
    j1, j2 = wf["jobs"]["nachrechnen"], wf["jobs"]["ablegen"]
    soll(set(wf["jobs"]) == {"nachrechnen", "ablegen"}, "genau zwei Jobs")
    soll(j1.get("permissions") == {"actions": "read", "contents": "read"}, "Rechte Job 1")
    soll(j2.get("permissions") == {"actions": "read", "contents": "write"}, "Rechte Job 2")
    soll(j2.get("needs") == "nachrechnen", "Job 2 braucht Job 1")
    soll(j2.get("if") == "${{ inputs.ablegen && github.ref == 'refs/heads/main' }}", "Job 2 nur mit ablegen auf main")
    for name, job in wf["jobs"].items():
        soll(isinstance(job.get("timeout-minutes"), int), f"{name}: timeout-minutes")
        for s in job["steps"]:
            if "uses" in s:
                soll(s["uses"] in USES_ERLAUBT, f"{name}: Action nicht gepinnt oder fremd: {s['uses']}")
                if s["uses"].startswith("actions/checkout@"):
                    soll((s.get("with") or {}).get("persist-credentials") is False, f"{name}: persist-credentials")
            else:
                soll("${{" not in s["run"], f"{name}: Ausdruck in run: {s['run'][:60]}")
    soll(sum(s.get("run") == GO_BUILD for s in j1["steps"]) == 1, "Job 1 baut aequitasd genau so")
    hoch = [s for s in j1["steps"] if s.get("uses", "").startswith("actions/upload-artifact@")]
    soll(len(hoch) == 1 and hoch[0]["with"]["name"] == "archiv-${{ env.K }}"
         and hoch[0]["with"]["path"] == "${{ runner.temp }}/archiv/"
         and hoch[0]["with"]["if-no-files-found"] == "error", "Job 1 legt archiv-K aus $RUNNER_TEMP/archiv ab")
    soll("secrets." not in roh, "keine Secrets")


# --- Faelle -----------------------------------------------------------------------------

def main():
    with open(WORKFLOW, encoding="utf-8") as f:
        roh = f.read()
    wf = yaml.safe_load(roh)
    workflow_pruefen(wf, roh)

    # Job 1: Gutfall.
    code, aus, lage, werte1, archiv = job1(wf)
    soll(code == 0, f"Job 1 gut: Exit {code}\n{aus}")
    soll(archiv.get(NAME_N) == NACHWEIS, "Job 1: Nachweis unveraendert")
    soll(json.loads(archiv.get(NAME_B, b"null")) == BERICHT, "Job 1: neuer Bericht")
    soll(werte1 == {"sha_nachweis": sha256(NACHWEIS), "sha_bericht": sha256(archiv.get(NAME_B, b"")),
                    "head_sha": HEAD}, f"Job 1: Ausgaben {werte1}")
    ohne_token_beim_speicher(lage, "Job 1 gut")

    # Job 1: Abbrueche.
    def lauf(**feld):
        return lambda lage: lage.laeufe[LAUF].update(feld)

    def artefakt(**feld):
        return lambda lage: lage.artefakte[0].update(feld)

    def stoerung(route, *status):
        return lambda lage: lage.stoerung.__setitem__(route, list(status))

    for was, aendern, verhalten, k, erwartet in (
            ("K gross", None, "gut", K.upper(), 2),
            ("anderer Workflow", lauf(path=".github/workflows/anderer.yml"), "gut", K, 1),
            ("Lauf rot", lauf(conclusion="failure"), "gut", K, 1),
            ("Lauf nicht auf main", lauf(head_branch="x"), "gut", K, 1),
            ("Artefakt verfallen", artefakt(expired=True), "gut", K, 1),
            ("Digest falsch", artefakt(digest="sha256:" + "0" * 64), "gut", K, 1),
            ("ZIP mit Pfad", artefakt(zip=zip_aus([("x/" + NAME_N, NACHWEIS)])), "gut", K, 1),
            ("ZIP mit fremdem Eintrag", artefakt(zip=zip_aus([(NAME_N, NACHWEIS), ("y", b"")])), "gut", K, 1),
            ("Nachweis eines anderen Validators",
             artefakt(zip=zip_aus([(NAME_N, NACHWEIS.replace(C1.encode(), b"0x" + b"1" * 40))])), "gut", K, 1),
            ("aequitasd meldet einen Befund", None, "befund", K, 1),
            ("aequitasd mit Steuerzeichen im Fehlertext", None, "steuer", K, 1),
            ("Bericht nicht gegen die Kette", None, "nicht_kette", K, 1),
            ("403 beim Lauf", stoerung("lauf", 403), "gut", K, 1),
            ("500 bei den Artefakten", stoerung("artefakte", 500), "gut", K, 1),
            ("502 beim ZIP", stoerung("zip", 502), "gut", K, 1)):
        code, aus, lage, werte, archiv_x = job1(wf, aendern, verhalten, k)
        soll(code == erwartet, f"Job 1 {was}: Exit {code} statt {erwartet}\n{aus[-600:]}")
        soll(not archiv_x and not werte, f"Job 1 {was}: Ergebnis trotz Abbruch")
        ohne_token_beim_speicher(lage, f"Job 1 {was}")
        if verhalten == "steuer":
            # Der Runner erkennt einen Befehl am Zeilenanfang, nach Leerzeichen; splitlines
            # teilt an mehr Zeichen als er.
            befehle = [z for z in aus.splitlines() if z.lstrip().startswith("::")]
            soll(befehle == [STEUER_ZEILE], f"Job 1 {was}: Befehle im Log {befehle!r}")

    if not archiv:  # ohne Ergebnis von Job 1 laesst sich Job 2 nicht pruefen
        return ende()

    # Job 2: Gutfall.
    code, aus, lage = job2(wf, archiv, werte1)
    soll(code == 0, f"Job 2 gut: Exit {code}\n{aus}")
    rel = lage.veroeffentlicht()
    soll(len(rel) == 1 and {a["name"]: a["daten"] for a in rel[0]["assets"]} == archiv, "Job 2: Dateien abgelegt")
    soll(len(rel) == 1 and rel[0]["target_commitish"] == COMMIT and lage.tags[TAG]["sha"] == COMMIT,
         "Job 2: Tag auf dem Commit des Laufs")
    soll(len(rel) == 1 and rel[0]["anlegen"]["draft"] is True and rel[0]["anlegen"]["make_latest"] == "false"
         and rel[0]["aendern"]["make_latest"] == "false" and rel[0]["aendern"]["draft"] is False,
         "Job 2: erst Entwurf, nie latest")
    soll(len(rel) == 1 and f"/actions/runs/{LAUF}" in rel[0]["body"] and HEAD in rel[0]["body"]
         and COMMIT in rel[0]["body"] and "nicht, dass ein Quantenrechner gemessen hat" in rel[0]["body"],
         "Job 2: Text des Releases")
    ohne_token_beim_speicher(lage, "Job 2 gut")

    # Job 2: weitere Faelle. pruefen(lage) -> bool prueft die Wirkung.
    def veroeffentlicht(lage):
        r = lage.veroeffentlicht()
        return len(r) == 1 and {a["name"]: a["daten"] for a in r[0]["assets"]} == archiv

    def nichts_geschrieben(lage):
        return not lage.schreibende()

    def nicht_veroeffentlicht(lage):
        return not any(a[1] == "PATCH" for a in lage.anfragen) and not lage.veroeffentlicht()

    anders = dict(archiv, **{NAME_B: archiv[NAME_B] + b" "})
    nur_n = {NAME_N: archiv[NAME_N]}

    def andere_releases(zahl, entwurf_bei=None):
        def f(lage):
            for i in range(zahl):
                lage.releases.append({"id": lage.neue_id(), "tag_name": f"app-v0.{i}", "target_commitish": "main",
                                      "draft": False, "name": "x", "body": "", "assets": []})
                if i == entwurf_bei:
                    lage.release(True, COMMIT, nur_n)
        return f

    def mehrere(*fs):
        def f(lage):
            for g in fs:
                g(lage)
        return f

    def setze(**feld):
        return lambda lage: lage.__dict__.update(feld)

    def frueher_abgelegt(**tag):
        """Ein frueherer Lauf (Commit e...e) hat veroeffentlicht; tag aendert sein Tag."""
        def f(lage):
            lage.release(False, "e" * 40, archiv)
            lage.tags[TAG].update(tag)
        return f

    def nachgeprueft(lage):
        """Nichts geschrieben, aber Tag, latest und beide oeffentlichen Dateien abgefragt."""
        oeffentlich = {a[2] for a in lage.anfragen if a[0] == "fremd" and "/releases/download/" in a[2]}
        return (nichts_geschrieben(lage) and lage.git_ref_abfragen == 1 and len(oeffentlich) == 2
                and any(a[0] == "api" and a[2].endswith("/releases/latest") for a in lage.anfragen))

    faelle = (
        ("schon abgelegt, gleich", lambda l: l.release(False, "e" * 40, archiv), 0, nachgeprueft),
        # Schon veroeffentlicht: die Pruefungen nach dem Veroeffentlichen gelten auch hier,
        # mit dem Commit, auf den das Release zeigt.
        ("schon abgelegt, Tag auf anderem Commit", frueher_abgelegt(sha="d" * 40), 1, nichts_geschrieben),
        ("schon abgelegt, Tag annotiert", frueher_abgelegt(typ="tag"), 1, nichts_geschrieben),
        ("schon abgelegt, ohne Tag", lambda l: (l.release(False, "e" * 40, archiv), l.tags.clear()), 1,
         lambda l: nichts_geschrieben(l) and l.git_ref_abfragen == 5),
        ("schon abgelegt, Release zeigt auf einen Zweig", lambda l: l.release(False, "main", archiv), 1,
         lambda l: nichts_geschrieben(l) and l.git_ref_abfragen == 0),
        ("schon abgelegt, latest ist ein Nachweis", mehrere(frueher_abgelegt(), setze(latest="nachweis")), 1,
         nichts_geschrieben),
        ("schon abgelegt, 403 bei latest", mehrere(frueher_abgelegt(), stoerung("latest", 403)), 1,
         nichts_geschrieben),
        ("schon abgelegt, oeffentlich anders", mehrere(frueher_abgelegt(), setze(oeffentlich="anders")), 1,
         nichts_geschrieben),
        ("schon abgelegt, anders", lambda l: l.release(False, COMMIT, anders), 1, nichts_geschrieben),
        ("schon abgelegt, unvollstaendig", lambda l: l.release(False, COMMIT, nur_n), 1, nichts_geschrieben),
        ("Tag ohne Release", lambda l: l.tags.__setitem__(TAG, {"typ": "commit", "sha": COMMIT, "verzoegert": 0}),
         1, nichts_geschrieben),
        ("Entwurf fortsetzen", lambda l: l.release(True, COMMIT, nur_n), 0,
         lambda l: veroeffentlicht(l) and sum(a[1] == "POST" for a in l.anfragen) == 1),
        ("Entwurf mit anderer Datei", lambda l: l.release(True, COMMIT, {NAME_N: b"{}"}), 1, nicht_veroeffentlicht),
        ("Entwurf mit unfertiger Datei", lambda l: l.release(True, COMMIT, nur_n, state="open"), 1,
         nicht_veroeffentlicht),
        ("Entwurf auf anderem Commit", lambda l: l.release(True, "d" * 40, nur_n), 1, nicht_veroeffentlicht),
        ("zwei Entwuerfe", mehrere(lambda l: l.release(True, COMMIT, {}), lambda l: l.release(True, COMMIT, {})), 1,
         nichts_geschrieben),
        ("Entwurf mit fremder Datei", lambda l: l.release(True, COMMIT, dict(nur_n, fremd=b"x")), 1,
         nicht_veroeffentlicht),
        ("mehr als 10 Seiten", andere_releases(1000), 1, nichts_geschrieben),
        ("Entwurf auf Seite 3", andere_releases(260, entwurf_bei=10), 0, veroeffentlicht),
        ("403 bei releases/tags", stoerung("release_tag", 403), 1, nichts_geschrieben),
        ("500 beim Tag", stoerung("git_ref", 500), 1, nichts_geschrieben),
        ("502 bei der Liste", stoerung("liste", 502), 1, nichts_geschrieben),
        ("503 beim Anlegen", stoerung("anlegen", 503), 1, nicht_veroeffentlicht),
        ("500 beim Hochladen", stoerung("hochladen", 500), 1, nicht_veroeffentlicht),
        ("500 bei den Dateien des Entwurfs", stoerung("dateien", 500), 1, nicht_veroeffentlicht),
        ("500 beim Laden einer Datei des Entwurfs", mehrere(lambda l: l.release(True, COMMIT, nur_n),
                                                         stoerung("datei", 500)), 1, nicht_veroeffentlicht),
        ("403 beim Veroeffentlichen", stoerung("aendern", 403), 1, lambda l: not l.veroeffentlicht()),
        ("500 beim Tag vor dem Veroeffentlichen", stoerung("git_ref", None, 500), 1, nicht_veroeffentlicht),
        ("500 beim Tag danach, nach einer 404", mehrere(setze(tag_verzoegert=1),
                                                     stoerung("git_ref", None, None, None, 500)), 1, veroeffentlicht),
        ("Tag entsteht dazwischen", setze(tag_entsteht_bei_abfrage=2), 1, nicht_veroeffentlicht),
        ("Tag auf anderem Commit", setze(tag_nach_veroeffentlichen="anders"), 1, veroeffentlicht),
        ("Tag annotiert", setze(tag_nach_veroeffentlichen="annotiert"), 1, veroeffentlicht),
        ("Tag kommt spaet", setze(tag_verzoegert=2), 0, veroeffentlicht),
        # Bleibt es nach dem Veroeffentlichen bei 404, bricht Job 2 nach genau fuenf Abfragen ab
        # (zwei davor: vor der Suche und direkt vor dem Veroeffentlichen).
        ("Tag nach dem Veroeffentlichen fuenfmal 404", setze(tag_nach_veroeffentlichen="nie"), 1,
         lambda l: veroeffentlicht(l) and l.git_ref_abfragen == 2 + 5),
        ("latest ist ein Nachweis", setze(latest="nachweis"), 1, veroeffentlicht),
        ("kein latest", setze(latest=None), 0, veroeffentlicht),
        ("403 bei latest", stoerung("latest", 403), 1, veroeffentlicht),
        ("oeffentlich laenger", setze(oeffentlich="laenger"), 1, veroeffentlicht),
        ("oeffentlich anders, gleich lang", setze(oeffentlich="anders"), 1, veroeffentlicht),
        ("archiv-K mit fremdem Eintrag",
         lambda l: l.artefakte[0].update(zip=zip_aus(sorted(dict(archiv, x=b"").items()))), 1, nichts_geschrieben),
        ("archiv-K verfallen", lambda l: l.artefakte[0].update(expired=True), 1, nichts_geschrieben),
        ("500 bei archiv-K", stoerung("artefakte", 500), 1, nichts_geschrieben),
    )
    for was, aendern, erwartet, wirkung in faelle:
        code, aus, lage = job2(wf, archiv, werte1, aendern)
        soll(code == erwartet, f"Job 2 {was}: Exit {code} statt {erwartet}\n{aus[-800:]}")
        soll(wirkung(lage), f"Job 2 {was}: Wirkung")
        ohne_token_beim_speicher(lage, f"Job 2 {was}")

    # Die Meldung zum Tag nennt den erwarteten Commit, bei einer Wiederholung den des Releases
    # (e...e) und nicht den dieses Laufs, dazu Typ und SHA des Tags.
    for was, aendern, erwartet in (
            ("schon abgelegt, Tag auf anderem Commit", frueher_abgelegt(sha="d" * 40),
             f"{'e' * 40} (gefunden: commit {'d' * 40};"),
            ("schon abgelegt, Tag annotiert", frueher_abgelegt(typ="tag"), f"{'e' * 40} (gefunden: tag {'e' * 40};"),
            ("Tag auf anderem Commit", setze(tag_nach_veroeffentlichen="anders"),
             f"{COMMIT} (gefunden: commit {'d' * 40};")):
        code, aus, lage = job2(wf, archiv, werte1, aendern)
        soll(code == 1 and f"::error::Tag {TAG} zeigt nicht auf den erwarteten Commit {erwartet}" in aus,
             f"Job 2 {was}: Meldung\n{aus[-800:]}")

    # Job 2 mit einer SHA-256, die nicht zu Job 1 passt, und nicht auf main.
    code, aus, lage = job2(wf, archiv, dict(werte1, sha_bericht="0" * 64))
    soll(code == 1 and nichts_geschrieben(lage), f"Job 2 SHA-256 anders als Job 1: Exit {code}")
    code, aus, lage = job2(wf, archiv, werte1, ref="refs/heads/x")
    soll(code == 1 and not lage.anfragen, f"Job 2 nicht auf main: Exit {code}")
    return ende()


def ende():
    for f in FEHLER:
        print("FEHLER:", f)
    print(f"Test quanten-s-archiv.yml: {ZAHL[0]} Pruefungen, {len(FEHLER)} Fehler")
    return 1 if FEHLER else 0


if __name__ == "__main__":
    sys.exit(main())
