#!/usr/bin/env python3
"""Die Schritte von c1-umzug.yml mit Attrappen: haelt jeder Waechter an?

Fuehrt die run-Bloecke des Workflows wirklich aus. ssh, curl, ssh-keyscan,
ssh-keygen, gh, sleep und date sind Attrappen, die feste Antworten geben und
jeden Aufruf aufschreiben. Geprueft wird vor allem, was NICHT geschieht: kein
Anhalten, kein Starten und kein Herunterfahren, wenn eine Bedingung fehlt.
Was die Skripte auf den Servern tun, prueft scripts/test_umzug_starten.sh.
"""
import json
import os
import pathlib
import re
import subprocess
import sys
import tempfile

import yaml

WURZEL = pathlib.Path(__file__).resolve().parent.parent
WF = yaml.safe_load((WURZEL / ".github/workflows/c1-umzug.yml").read_text())
SCHRITTE = {s["name"]: s for s in WF["jobs"]["umzug"]["steps"] if "name" in s}
NAMEN = list(SCHRITTE)
ALT, NEU = WF["jobs"]["umzug"]["env"]["C1"], "45.33.32.156"
FP = "SHA256:" + "A" * 43
EMPF = "age1" + "q" * 58
PIN = re.search(r"SHA256:[A-Za-z0-9+/]{43}", SCHRITTE["Schluessel und Host-Schluessel"]["run"]).group(0)
fehler = []

ATTRAPPE = r'''#!/usr/bin/env python3
import json, os, re, sys
name = os.path.basename(sys.argv[0]); ruf = name + " " + " ".join(sys.argv[1:])
d = os.environ["ATTRAPPEN"]
if name == "ssh":
    try: sys.stdin.buffer.read()
    except OSError: pass
with open(d + "/rufe", "a") as f: f.write(ruf.replace("\n", " ") + "\n")
regeln = json.load(open(d + "/regeln"))
for i, (muster, antworten) in enumerate(regeln):
    if re.search(muster, ruf, re.S):
        z = d + "/n%d" % i
        n = int(open(z).read()) if os.path.exists(z) else 0
        open(z, "w").write(str(n + 1))
        rc, text = antworten[min(n, len(antworten) - 1)]
        sys.stdout.write(text); sys.exit(rc)
sys.exit({"sleep": 0, "ssh-agent": 0, "ssh-add": 0}.get(name, 99))
'''


def lauf(schritt, regeln, **umgebung):
    """(rc, Aufrufe, geschriebene GITHUB_ENV, Ausgabe); regeln: [(Muster, [(rc, Text), ...])]"""
    with tempfile.TemporaryDirectory() as t:
        b = pathlib.Path(t, "bin")
        b.mkdir()
        pathlib.Path(t, ".ssh").mkdir()
        pathlib.Path(t, ".ssh/known_hosts").write_text(f"{ALT} ssh-ed25519 AAAA\n")
        for n in ("ssh", "ssh-agent", "ssh-add", "curl", "ssh-keyscan", "ssh-keygen", "gh", "sleep", "date"):
            (b / n).write_text(ATTRAPPE)
            (b / n).chmod(0o755)
        pathlib.Path(t, "regeln").write_text(json.dumps(regeln))
        pathlib.Path(t, "rufe").touch()
        pathlib.Path(t, "env").touch()
        skript = pathlib.Path(t, "schritt.sh")
        skript.write_text(SCHRITTE[schritt]["run"])
        env = {"PATH": f"{b}:{os.environ['PATH']}", "HOME": t, "ATTRAPPEN": t, "GITHUB_ENV": f"{t}/env",
               "GITHUB_REPOSITORY": "a/b", "GITHUB_RUN_ID": "7", "C1": ALT, "NEU": NEU, "NEU_FP": FP, **umgebung}
        r = subprocess.run(["bash", "-e", str(skript)], cwd=WURZEL, env=env, text=True, stdin=subprocess.DEVNULL, capture_output=True, timeout=20)
        return r.returncode, pathlib.Path(t, "rufe").read_text(), pathlib.Path(t, "env").read_text(), r.stdout + r.stderr


def pruefe(text, gut, r=None):
    if not gut:
        fehler.append(text + (f"\n    rc={r[0]}\n    {r[3].strip()[-400:]}\n    Rufe: {r[1].strip()[-400:]}" if r else ""))


# --- Eingaben -------------------------------------------------------------
S = "Eingaben pruefen"
WORT = {"umziehen": "C1 UMZIEHEN", "komplett": "C1 UMZIEHEN", "starten": "C1 STARTEN", "alt-aus": "ALT AUS", "zurueck": "ZURUECK"}
eingaben = lambda phase, ok="", ip=NEU, fp=FP: lauf(S, [], PHASE=phase, IP=ip, FP=fp, OK=ok)
alle = WF.get("on", WF.get(True))["workflow_dispatch"]["inputs"]["phase"]["options"]
for p in alle:
    r = eingaben(p, WORT.get(p, ""))
    pruefe(f"Eingaben: {p} abgelehnt", r[0] == 0 and f"PHASE={p}\n" in r[2], r)
    pruefe(f"Eingaben: {p} erlaubt den fehlenden alten Server", "ALT_DARF_FEHLEN=nein\n" in r[2], r)
    if p in WORT:
        for falsch in ("", "ja", WORT[p].lower(), *(w for w in WORT.values() if w != WORT[p])):
            r = eingaben(p, falsch)
            pruefe(f"Eingaben: {p} mit {falsch!r} angenommen", r[0] != 0 and not r[2], r)
r = eingaben("starten", "C1 STARTEN ALT WEG")
pruefe("Eingaben: ALT WEG nicht erkannt", r[0] == 0 and "ALT_DARF_FEHLEN=ja\n" in r[2], r)
for ip, fp in ((ALT, FP), ("10.0.0.1", FP), ("x", FP), (NEU, "SHA256:kurz"), (NEU, FP + "\nALT_WEG=ja")):
    r = eingaben("umziehen", "C1 UMZIEHEN", ip, fp)
    pruefe(f"Eingaben: {ip} {fp[:12]!r} angenommen", r[0] != 0 and not r[2], r)
r = eingaben("inventar", "", "1.1.1.1\nALT_WEG=ja", "x\nPHASE=umziehen")
pruefe("Eingaben: inventar schreibt Ungeprueftes in die Umgebung", r[0] == 0 and "ALT_WEG" not in r[2] and "umziehen" not in r[2], r)

# --- Host-Schluessel ------------------------------------------------------
S = "Schluessel und Host-Schluessel"
scan = lambda alt, neu=(0, "n ssh-ed25519 N\n"): [(f"^ssh-keyscan .*{re.escape(ALT)}", alt), (f"^ssh-keyscan .*{re.escape(NEU)}", [neu]),
                                                  ("^ssh-keygen .*kh1", [(0, f"256 {PIN} a (ED25519)\n")]), ("^ssh-keygen .*kh2", [(0, f"256 {FP} n (ED25519)\n")])]
DA, WEG = (0, "a ssh-ed25519 A\n"), (1, "")
hs = lambda phase, darf, regeln: lauf(S, regeln, KEY="x", PHASE=phase, ALT_DARF_FEHLEN=darf)
r = hs("starten", "nein", scan([WEG]))
pruefe("Host-Schluessel: alter Server stumm, trotzdem weiter ohne ALT WEG", r[0] != 0 and "ALT_WEG" not in r[2], r)
r = hs("starten", "ja", scan([WEG]))
pruefe("Host-Schluessel: ALT WEG geht nicht", r[0] == 0 and "ALT_WEG=ja" in r[2], r)
r = hs("starten", "ja", scan([WEG, WEG, DA]))
pruefe("Host-Schluessel: ein kurzer Aussetzer gilt als weg", r[0] == 0 and "ALT_WEG" not in r[2], r)
r = hs("umziehen", "ja", scan([WEG]))
pruefe("Host-Schluessel: umziehen ohne alten Server", r[0] != 0 and "ALT_WEG" not in r[2], r)
regeln = scan([DA])
regeln[2] = ("^ssh-keygen .*kh1", [(0, "256 SHA256:falsch a\n")])
r = hs("starten", "ja", regeln)
pruefe("Host-Schluessel: fremder Schluessel auf der alten Adresse", r[0] != 0 and "ALT_WEG" not in r[2], r)
regeln = scan([DA])
regeln[3] = ("^ssh-keygen .*kh2", [(0, "256 SHA256:falsch n\n")])
r = hs("umziehen", "nein", regeln)
pruefe("Host-Schluessel: fremder Schluessel auf dem neuen Server", r[0] != 0, r)

# --- Ruhige Zeit, kein anderer Lauf ----------------------------------------
S = "Ruhige Zeit, kein anderer Lauf an den Servern"
uhr = lambda z: ("^date", [(0, z + "\n")])
for z, gut in (("0159", True), ("0200", False), ("0317", False), ("0414", False), ("0415", True), ("0908", True), ("1745", False), ("1900", False), ("1959", False), ("2000", True), ("2359", True)):
    r = lauf(S, [uhr(z), ("^gh ", [(0, "")])])
    pruefe(f"Zeit {z}: {'abgelehnt' if gut else 'angenommen'}", (r[0] == 0) == gut, r)
# Nachts nur, wenn beide Sicherungen ausgeschaltet sind.
AN, AUS_ = (0, "active\n"), (0, "disabled_manually\n")
for z, zust, gut in (("0200", [AUS_, AUS_], True), ("0317", [AUS_, AUS_], True), ("0414", [AUS_, AUS_], True), ("0317", [AUS_, AN], False), ("0317", [AN, AUS_], False),
                     ("0317", [AUS_, (0, "disabled_inactivity\n")], False), ("0317", [(1, "")], False), ("1900", [AUS_, AUS_], False)):
    r = lauf(S, [uhr(z), ("actions/workflows/", zust), ("^gh ", [(0, "")])])
    pruefe(f"Zeit {z}, Sicherungen {zust}: {'abgelehnt' if gut else 'angenommen'}", (r[0] == 0) == gut, r)
    pruefe(f"Zeit {z}: fragt nicht beide Sicherungen ab", not gut or ("backup-ledger.yml" in r[1] and "backup-biometrie-verschluesselt.yml" in r[1]), r)
r = lauf(S, [uhr("0317"), ("actions/workflows/", [AUS_]), ("status=waiting&", [(0, "8 .github/workflows/deploy-c1.yml\n")]), ("^gh ", [(0, "")])])
pruefe("nachts: wartender Deploy uebergangen", r[0] != 0, r)
D = ".github/workflows/"
for zustand in ("queued", "in_progress", "waiting", "pending", "requested"):
    for zeile, gut in ((f"8 {D}deploy-c1.yml", False), (f"8 {D}backup-ledger.yml@refs/heads/main", False), (f"8 {D}gibtsnicht.yml", False),
                       (f"7 {D}c1-umzug.yml", True), (f"8 {D}ci.yml", True), ("8 dynamic/dependabot/dependabot-updates", True), (f"8 {D}ci.yml\n9 {D}deploy-c1.yml", False)):
        if zustand != "waiting" and "deploy-c1" not in zeile:
            continue
        r = lauf(S, [uhr("1000"), (f"status={zustand}&", [(0, zeile + "\n")]), ("^gh ", [(0, "")])])
        pruefe(f"Lauf {zeile!r} im Zustand {zustand}: {'abgelehnt' if gut else 'uebergangen'}", (r[0] == 0) == gut, r)
r = lauf(S, [uhr("1000"), ("^gh ", [(1, "")])])
pruefe("GitHub antwortet nicht: trotzdem weiter", r[0] != 0, r)

# --- Neuer Server: Anmeldung, nichts laeuft ----------------------------------
S = "Neuer Server -- Anmeldung geht, dort laeuft noch nichts"
for text, regeln, gut in (("leer", [("^ssh ", [(0, "")])], True), ("Anmeldung scheitert", [("^ssh ", [(255, "")])], False),
                          ("Container laufen", [("docker ps", [(0, "abc\n")]), ("^ssh ", [(0, "")])], False), ("docker antwortet nicht", [("docker ps", [(1, "")]), ("^ssh ", [(0, "")])], False)):
    r = lauf(S, regeln)
    pruefe(f"Neuer Server ({text}): falsch entschieden", (r[0] == 0) == gut, r)

# --- Vor dem Anhalten ----------------------------------------------------------
S = "Vor dem Anhalten -- liegt auf dem neuen Server alles bereit?"
SIEBEN = "".join(f"{c} running\n" for c in ("aequitas-caddy", "aequitas-coordinator", "aequitas-matching", "aequitas-node", "aequitas-postgres", "proof-postgres", "proof-server"))
STATUS = json.dumps({"git_commit": "34ceda18", "height": 5, "validator_address": "0x" + "a" * 40})
def vorher(da=SIEBEN, status=STATUS, liste="aequitas-node sha256:ab\nproof-server sha256:cd\n", empf=EMPF, groesse="4294967296\n", bereit=0, nachbaubar=0):
    return lauf(S, [("^curl ", [(0, status)]), ("docker ps -a", [(0, da)]), ("MODUS=liste", [(0, liste)]), ("MODUS=schluessel", [(0, empf + "\n")]), ("MODUS=messen", [(0, groesse)]),
                    ("MODUS=bereit", [(bereit, "")]), ("MODUS=nachbaubar", [(nachbaubar, "")]), ("^ssh ", [(0, "")])])
r = vorher()
pruefe("bereit: gut", r[0] == 0 and "PLATZ_GB=13 " in r[1] and "COMMIT=34ceda18 " in r[1], r)
for text, kw in (("Dienst steht still", {"da": SIEBEN.replace("matching running", "matching exited")}), ("achter Container steht still", {"da": SIEBEN + "zusatzdienst exited\n"}), ("Dienst fehlt", {"da": SIEBEN.replace("proof-server running\n", "")}),
                 ("Status leer", {"status": "{}"}), ("Commit unlesbar", {"status": STATUS.replace("34ceda18", "x;id")}), ("Liste unlesbar", {"liste": "a'; id; '\n"}),
                 ("kein Empfaenger", {"empf": "age1x"}), ("Groesse leer", {"groesse": "\n"}), ("neuer Server nicht bereit", {"bereit": 1}), ("nicht nachbaubar", {"nachbaubar": 1})):
    r = vorher(**kw)
    pruefe(f"bereit ({text}): trotzdem weiter", r[0] != 0, r)

# --- Transport -------------------------------------------------------------------
PROBE, ERNST = "Transport-Probe (C1 laeuft weiter)", "Umziehen -- alt anhalten und packen, neu auspacken"
packen = lambda s, *extra: lauf(s, [*extra, ("MODUS=schluessel", [(0, EMPF + "\n")]), ("^ssh ", [(0, "")])])
# Was auf den Servern geschieht, prueft test_umzug_transport.sh mit echtem sshd.
IMAGES = "Images der laufenden Container uebertragen"
modi = lambda r: re.findall(rf" -A root@{re.escape(NEU)} C1={re.escape(ALT)} MODUS=(\w+) ", r[1])
for s, soll in ((PROBE, ["probe"]), (ERNST, ["ernst"]), (IMAGES, ["abbilder"])):
    r = packen(s)
    pruefe(f"{s}: {modi(r)}", r[0] == 0 and modi(r) == soll, r)
    pruefe(f"{s}: Agent bleibt an", r[1].count("ssh-agent -k") == 1, r)
    for text, regel in (("Uebertragung", rf" -A root@{re.escape(NEU)} "), ("Agent", "^ssh-agent -s"), ("Schluessel", "^ssh-add ")):
        r = packen(s, (regel, [(1, "")]))
        pruefe(f"{s}: {text} scheitert, Schritt trotzdem gruen", r[0] != 0, r)
        pruefe(f"{s}: {text} scheitert, Images trotzdem als uebertragen vermerkt", "cat > /root/.umzug/abbilder" not in r[1], r)
    r = lauf(s, [("MODUS=schluessel", [(0, "age1" + "q" * 50 + "$(id);x")]), ("^ssh ", [(0, "")])])
    pruefe(f"{s}: ungueltiger Empfaenger", r[0] != 0 and not modi(r), r)

for s, grenze in ((PROBE, 20), (IMAGES, 45)):
    pruefe(f"{s}: Zeitgrenze fehlt", 0 < SCHRITTE[s].get("timeout-minutes", 0) <= grenze)
pruefe("Ernst: darf nicht an einer Zeitgrenze mitten im Packen enden", "timeout-minutes" not in SCHRITTE[ERNST])

# --- Alter Knoten schweigt --------------------------------------------------
S = "Alter Knoten schweigt (vor dem Starten)"
STUMM = ("^curl ", [(7, "")])
for text, regeln, gut in (("still", [("^ssh ", [(0, "")]), STUMM], True), ("Container laeuft", [("^ssh ", [(0, "abc123\n")]), STUMM], False),
                          ("nicht gesperrt", [("^ssh ", [(0, "ungesperrt\n")]), STUMM], False), ("ssh scheitert", [("^ssh ", [(255, "")]), STUMM], False),
                          ("Knoten antwortet", [("^ssh ", [(0, "")]), ("^curl ", [(0, "{}")])], False)):
    r = lauf(S, regeln)
    pruefe(f"schweigt ({text}): falsch entschieden", (r[0] == 0) == gut, r)
    pruefe("schweigt: fragt Sperre und Container nicht ab", "/deploy/validator/.env ]" in r[1] and "docker ps -q" in r[1], r)
r = lauf(S, [("^curl ", [(0, "{}")])], ALT_WEG="ja")
pruefe("schweigt: ALT WEG, aber der Knoten antwortet", r[0] != 0, r)
r = lauf(S, [STUMM], ALT_WEG="ja")
pruefe("schweigt: ALT WEG", r[0] == 0 and "ssh" not in r[1], r)

# --- Alten Server herunterfahren ---------------------------------------------
S = "Alten Server herunterfahren"
hoehe = lambda *h: ("^curl ", [(0, json.dumps({"height": x})) if x else (7, "") for x in h])
FERTIG = ("umzug/fertig", [(0, "")])
KEINE, AUS = ("docker ps", [(0, "")]), ("shutdown", [(0, "")])
for text, regeln in (("Starten nicht zu Ende", [("umzug/fertig", [(1, "")]), hoehe(5, 9), KEINE, AUS]), ("Hoehe steht", [hoehe(5, 5), KEINE, AUS]), ("neuer Knoten stumm", [hoehe(0), KEINE, AUS]), ("neuer Knoten faellt aus", [hoehe(5, 0), KEINE, AUS]),
                     ("Container auf dem alten", [hoehe(5, 9), ("docker ps", [(0, "abc\n")]), AUS]), ("docker scheitert", [hoehe(5, 9), ("docker ps", [(1, "")]), AUS])):
    r = lauf(S, [*regeln, FERTIG])
    pruefe(f"alt-aus ({text}): trotzdem heruntergefahren", r[0] != 0 and "shutdown" not in r[1], r)
r = lauf(S, [FERTIG, hoehe(5, 9), KEINE, AUS, ("^ssh-keyscan", [DA, WEG, DA, WEG])])
pruefe("alt-aus: gut", r[0] == 0 and "shutdown" in r[1] and r[1].count("ssh-keyscan") == 6, r)
pruefe("alt-aus: faehrt den falschen Server herunter", not re.search(re.escape(NEU) + r"[^\n]*shutdown", r[1]), r)
r = lauf(S, [FERTIG, hoehe(5, 9), KEINE, AUS, ("^ssh-keyscan", [DA])])
pruefe("alt-aus: Server antwortet weiter, Schritt gruen", r[0] != 0, r)

# --- Zurueck -------------------------------------------------------------------
S = "Zurueck (neu anhalten, alt starten)"
altstart = lambda r: f"root@{ALT}" in r[1]
r = lauf(S, [("MODUS=anhalten", [(1, "")]), ("^ssh ", [(0, "")]), STUMM])
pruefe("zurueck: neuer Server steht nicht, alter trotzdem gestartet", r[0] != 0 and not altstart(r), r)
r = lauf(S, [("^ssh ", [(0, "")]), (f"^curl .*{re.escape(NEU)}", [(0, "{}")])])
pruefe("zurueck: neuer Knoten antwortet, alter trotzdem gestartet", r[0] != 0 and not altstart(r), r)
r = lauf(S, [("^ssh ", [(0, "")]), (f"^curl .*{re.escape(NEU)}", [(7, "")]), (f"^curl .*{re.escape(ALT)}", [(7, ""), (0, "{}")])])
pruefe("zurueck: gut", r[0] == 0 and r[1].index("MODUS=anhalten") < r[1].index(f"root@{ALT}"), r)

# --- Welche Phase laeuft durch welche Schritte, in welcher Reihenfolge ------------
LEER, VOR, BILD = ["Neuer Server -- Anmeldung geht, dort laeuft noch nichts"], ["Neuen Server vorbereiten (startet nichts)"], ["Images der laufenden Container uebertragen"]
WACHE = ["Ruhige Zeit, kein anderer Lauf an den Servern", "Vor dem Anhalten -- liegt auf dem neuen Server alles bereit?"]
ENDE = [ERNST, "Alter Knoten schweigt (vor dem Starten)", "Auf dem neuen Server starten"]
soll = {"inventar": ["Inventar (nur lesend)"], "bereitstellen": LEER + VOR + BILD + [PROBE], "vorbereiten": LEER + VOR, "abbilder": LEER + BILD, "probe": [PROBE], "umziehen": [PROBE] + WACHE + ENDE,
        "komplett": LEER + VOR + BILD + [PROBE] + WACHE + ENDE, "starten": ENDE[1:], "alt-aus": ["Alten Server herunterfahren"], "zurueck": ["Zurueck (neu anhalten, alt starten)"],
        "aufraeumen": ["Aufraeumen (neuer Server)"]}
pruefe(f"Phasen im Workflow: {alle}", sorted(alle) == sorted(soll))
IMMER = NAMEN[:2]
for n in NAMEN:
    bed = SCHRITTE[n].get("if")
    pruefe(f"Schritt {n!r}: Bedingung {bed!r}", (bed is None) == (n in IMMER) and re.fullmatch(r"env\.PHASE == '[a-z-]+'( \|\| env\.PHASE == '[a-z-]+')*", bed or "env.PHASE == 'x'"))
    pruefe(f"Schritt {n!r}: continue-on-error", "continue-on-error" not in SCHRITTE[n])
for p, liste in soll.items():
    ist = [n for n in NAMEN if f"'{p}'" in (SCHRITTE[n].get("if") or "")]
    pruefe(f"Schritte bei {p}: {ist}", ist == liste)

if fehler:
    print("\n".join("FEHLER: " + f for f in fehler))
    sys.exit(1)
print(f"ok: c1-umzug.yml, {len(NAMEN)} Schritte mit Attrappen geprueft")
