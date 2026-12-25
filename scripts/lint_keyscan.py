#!/usr/bin/env python3
"""Strenge Host-Pruefung: Kommentarzeilen von ssh-keyscan vor dem Zaehlen weg.

Warum (24.10.2026): Seit `ubuntu-latest` auf Ubuntu 26.04 zeigt, schreibt
ssh-keyscan (OpenSSH 10.2) zusaetzlich eine Kommentarzeile
"# host:22 SSH-2.0-..." auf stdout. Die Pruefung "genau eine ed25519-Zeile"
(Pruefung von #382, F1: sonst reicht ein gefaelschter Schluessel neben dem
echten) zaehlte sie mit -- jeder Workflow mit dieser Pruefung brach ab, auch
die naechtlichen Sicherungen. Auf 24.04 (OpenSSH 9.6) ging derselbe Schritt
durch.

Die Pruefung bleibt so streng wie vorher: gezaehlt werden die Schluessel-
zeilen, und es muss genau eine sein. Nur Kommentare zaehlen nicht. Dieser
Waechter haelt fest: jede Datei, in die ssh-keyscan schreibt und die danach
mit `grep -c .` auf genau eine Zeile geprueft wird, bekommt die Ausgabe ohne
Kommentarzeilen. `--selbsttest` prueft den Waechter an erfundenen Schritten.

Zweite Regel (28.10.2026, strenger seit 24.12.2026): Ein Fingerabdruck wird
nie nur unter den Zeilen gesucht (`ssh-keygen -lf DATEI | ... grep -qx`).
Sonst reicht EIN passender Schluessel, die anderen landen ungeprueft in
known_hosts, und ssh kann einen davon aushandeln. Verglichen wird immer die
ganze Ausgabe; zwei Schluessel sind dann ungleich.

Dritte Regel (24.12.2026): Nichts nimmt einen unbekannten Host-Schluessel an.
StrictHostKeyChecking steht nur mit dem Wert yes da (no, off, false,
accept-new, ask und Variablen sind Verstoesse), known_hosts nie nach
/dev/null, und KnownHostsCommand gibt es nicht. Die Runner sind jedes Mal frisch, "beim ersten Mal annehmen" heisst
dort: immer. Gefunden in bio-vergleichsdienst-neuer-c1.yml, der danach
Zugangsdaten auf den Server schreibt.

Vierte Regel (24.12.2026): Ein Schritt mit einem Scan legt den Schluessel ab,
scannt, vergleicht und tut bis dahin nichts anderes. Vor dem Scan stehen nur
Zeilen aus VORSPANN, danach hoechstens die Zaehlung und dann sofort der
Vergleich mit dem erwarteten Fingerabdruck, in einer dieser Formen (WERT =
"SHA256:..." oder eine Variable; hinter dem Befehl darf `| awk '{print $2}'`
stehen):
  [ "$(ssh-keygen -lf DATEI)" = WERT ] || { echo "..."; exit 1; }
  V="$(ssh-keygen -lf DATEI)", in der naechsten Zeile
     [ "$V" = WERT ] || { echo "..."; exit 1; }   oder
     if [ "$V" != WERT ]; then / echo "..." / exit 1 / fi
Statt der Klammer geht auch nur `exit 1`. WERT ist nicht V selbst. Nach dem
Vergleich darf alles kommen. So steht der Vergleich nie in einer Klammer,
Schleife, Funktion, Leitung oder zweiten Shell, in der `exit 1` nur diese
beendet, und kein trap und kein set +e steht davor. Wer vorher mehr tun will
(zweimal scannen, etwas pruefen), macht daraus einen eigenen Schritt.
DATEI hat einen festen Namen und ist nie known_hosts selbst: Dorthin kommt der
Schluessel nach dem Vergleich, sonst faende ihn dort ein spaeterer Schritt mit
`if: always()`. Ein solcher Schritt nennt auch DATEI nicht und kein Muster wie
~/.ssh/k*, auch wenn der Scan in einem aufgerufenen Skript steht.

In einem Workflow hat der Schritt nur name, id, if, env und run: Mit
continue-on-error oder einer eigenen shell haette der Abbruch keine Folge.
Dasselbe gilt fuer defaults und continue-on-error am Job und im Workflow und
fuer Variablen, die eine Shell beim Start auswertet (BASH_ENV, PATH, ...), auch
am Container und wenn ein frueherer Schritt sie nach $GITHUB_ENV schreibt, fuer
options am Container (dort geht auch -e NAME=WERT) und fuer einen frueheren
Schritt, der $GITHUB_PATH nennt. Ruft ein Schritt ein Skript mit einem Scan auf,
ist das sein ganzer Befehl: `run: bash PFAD`.

Fuenfte Regel (24.12.2026): Ein Scan steht nur in einer dieser Formen da:
  ssh-keyscan ... [| grep -v '^#'] > DATEI [|| true]   eine Zeile fuer sich
     (|| true: antwortet niemand, ist DATEI leer, und der Vergleich nennt den
     Grund; nach set -euo pipefail Pflicht, sonst endet der Schritt dort stumm)
  [ -n "$(ssh-keyscan ... [| grep -v '^#'])" ]  nur: antwortet jemand?
  { ssh-keyscan ...; echo "..."; } [| ...] > /tmp/DATEI
     Gegenprobe mit einem zweiten Schluessel; danach kommt /tmp nur noch in
     `grep -c . /tmp/DATEI` vor
Jede andere Form ist ein Verstoss, auch wenn sie in Ordnung waere: Dort saehe
der Waechter nicht, wohin der Schluessel geht. Er liest Zeilen, keine Shell,
und faengt Versehen ab, keine Absicht. Er erkennt zum Beispiel nicht, wenn der
Name ssh-keyscan oder der Pfad eines Skripts mit einem Scan erst beim Lauf
entsteht (ssh-$x, bash .github/*/x.sh). Einen neuen Workflow muss darum
trotzdem jemand lesen.

Eine Datei mit einem Scan enthaelt ausser Zeilenende und Tabulator keine
Steuerzeichen, auch nicht als \\f oder \\r in einem YAML-Text: Python saehe dort
eine neue Zeile, die Shell nicht.

Geprueft werden die Workflows und alles unter .github/, deploy/ und scripts/,
was eine Shell ausfuehrt.
"""
import glob
import hashlib
import os
import re
import sys
import tempfile

import yaml

FILTER = "grep -v '^#'"
STRENG = re.compile(r"StrictHostKeyChecking[\s=]+[\"']?([^\s\"';,\\]*)", re.I)
OHNE_LISTE = re.compile(r"UserKnownHostsFile[\s=]+[\"']?/dev/null|KnownHostsCommand", re.I)
NUR_ANTWORT = re.compile(r"\[ -[nz] \"\$\(ssh-keyscan [^|;&<>()`{}]+(?:2>/dev/null)?(?: \| grep -v '\^#')?\)\" \]")
BEFEHL = r"ssh-keyscan [^|;&<>()`{}]+(?:2>/dev/null)?"
SIEB = r"(?: \| (?:grep -v '\^#'|\{ grep -v '\^#' \|\| true; \}))?"
ZIEL = r"(?<!\d) ?(?<!\d)> ?[\"']?([^\s\"';)|&<>]+)[\"']?"
SCAN = re.compile(BEFEHL + SIEB + ZIEL + r"(?: 2>&1)?(?: \|\| true)?")
GEGENPROBE = re.compile(r"\{ " + BEFEHL + r"; echo \"[^\"$`\\]*\"; \}" + SIEB + r" > (/tmp/[\w.-]+)")
PFAD = r"[\"']?([^\s\"')|]+)[\"']?"
WERT = r"[\"'](?:SHA256:[\w+/]+|\$(\w+)|\$\{(\w+)\})[\"']"
# Eine Meldung: Text und einfache Variablen. Ein Befehl darin liefe bei
# Ungleichheit, und ein \ am Ende zoege das exit 1 in den Text.
TEXT = r"\"(?:[^\"`$\\]|\$\w+|\$\{\w+\})*\""
ENDE = r" \|\| (?:exit 1|\{ echo (?:" + TEXT + r"|'[^']*')(?: >&2)?; exit 1; \})"
LISTE = r"ssh-keygen -lf " + PFAD + r"(?: \| awk '\{print \$2\}')?"
ZAEHLUNG = re.compile(r"\[ \"\$\(grep -c \. " + PFAD + r"\)\" = 1 \]" + ENDE)
GLEICH = re.compile(r"\[ \"\$\(" + LISTE + r"\)\" = " + WERT + r" \]" + ENDE)
GEMERKT = re.compile(r"(\w+)=\"\$\(" + LISTE + r"\)\"")
VORSPANN = re.compile("|".join((
    r"set -eu(?:o pipefail)?",
    r"mkdir -p ~/\.ssh && chmod 700 ~/\.ssh",
    r"ssh -V 2>&1",
    # Den eigenen Schluessel ablegen (lint_ssh_schluessel.py prueft wie) und lesen.
    r"printf '%s' \"\$\w+\" \| perl -0777 -pe '[^']*' > ~/\.ssh/(?!known_hosts|config\b|authorized_keys)(\w+) && chmod 600 ~/\.ssh/\1",
    r"ssh-keygen -y -f ~/\.ssh/(\w+) >/dev/null 2>&1 \|\| \{ echo \"[^\"$`\\]*\"; rm -f ~/\.ssh/\2; exit 1; \}",
    r"bash deploy/sicherung/schluessel-lesen\.sh ~/\.ssh/\w+ deploy/sicherung/\w+\.pub")))
# Der Schritt in c1-umzug.yml scannt zwei Server, den alten bis zu dreimal, weil
# er beim Starten schon weg sein durfte. Er ist gelesen; hier steht seine
# Pruefsumme. Mit dem Workflow faellt auch diese Ausnahme weg.
STEUERZEICHEN = re.compile("[^\\S \\t\\n]|[\x00-\x08\x0e-\x1f\x7f]")
# Was eine Shell beim Start auswertet: ein Name in env:, und einer, den ein Schritt nach $GITHUB_ENV schreibt.
START = re.compile(r"BASH|SHELLOPTS|LD_|(?:ENV|PATH)$")
GESCHRIEBEN = re.compile(r"(?<![\w$])(?:BASH[^\s=<\"']*|SHELLOPTS|LD_\w+|ENV|PATH)(?=[\"']?(?:=|<<))")
SPAETER = re.compile(r"github(?:[_.]|\[')(env|path)", re.I)  # $GITHUB_ENV, ${{ github.env }}, ${{ github['env'] }}
UMZUG = (".github/workflows/c1-umzug.yml", "319035700c903bf43aac8e876f29e212e8c72454843f0c3194903e422074f453")


def befunde(name, text, skripte={}):
    """Verstoesse in einer Datei; skripte: Pfad -> gescannte Dateien fuer jedes Skript mit einem Scan."""
    steuer = [f"{name}: ein Scan und ein Steuerzeichen in einer Datei"]
    fehler = steuer[:] if "ssh-keyscan" in text and STEUERZEICHEN.search(text) else []
    fehler += [f"{name}:{nr}: nimmt einen unbekannten Host-Schluessel an -- pinnen und StrictHostKeyChecking=yes"
              for nr, z in enumerate(text.splitlines(), 1) if not z.lstrip().startswith("#")
              and (OHNE_LISTE.search(z) or any(w.lower() != "yes" for w in STRENG.findall(z)))]
    if not name.endswith((".yml", ".yaml")):
        fehler += [f"{name}: ruft {p} auf, darin steht ein Scan -- das tut nur ein Schritt mit run: bash PFAD"
                   for p in aufrufe(text, skripte) if p != name]
        return fehler + scans(name, text)
    try:
        inhalt = yaml.safe_load(text)
    except yaml.YAMLError as e:
        return fehler + [f"{name}: kein YAML: {str(e)[:80]}"]
    werte = list(texte(inhalt))  # so, wie die Shell sie bekommt: aus \x2d ist ein - geworden
    if steuer[0] not in fehler and any("ssh-keyscan" in w for w in werte) and any(STEUERZEICHEN.search(w) for w in werte):
        fehler += steuer
    alle = list(schritte(inhalt))
    for wo, schritt, aussen in alle:
        befehl = schritt["run"]
        scannt = any(SCAN.fullmatch(z) for z in zeilen(befehl))
        ruft = aufrufe(befehl, skripte)
        if not scannt or (name, hashlib.sha256(befehl.encode()).hexdigest()) != UMZUG:
            fehler += scans(f"{name}: {wo}", befehl)
        if ruft and befehl.strip() != "bash " + ruft[0]:
            fehler.append(f"{name}: {wo}: {ruft[0]} enthaelt einen Scan und steht nicht allein in run: bash PFAD")
        if scannt or ruft:
            fehler += [f"{name}: {wo}: mit {k} haette ein Abbruch womoeglich keine Folge"
                       for k in sorted(map(str, set(schritt) - {"name", "id", "if", "env", "run"} | aussen))]
    fehler += [f"{name}: {wo}" for wo in trotzdem(inhalt, skripte)]
    # Was nicht in run: steht, liest scans() nicht. Per Anker (*x) steht
    # derselbe Schritt mehrmals in der Liste.
    for _, schritt, _ in alle:
        schritt.pop("run", None)
    for wert in texte(inhalt):
        if re.search(r"ssh-keyscan(?![\w.-])", wert):
            fehler.append(f"{name}: ssh-keyscan ausserhalb von run: {wert.strip()[:80]}")
    return fehler


def aufrufe(befehl, skripte):
    return sorted(p for p in skripte if any(os.path.basename(p) in z for z in zeilen(befehl)))


def jobs(inhalt):
    if not isinstance(inhalt, dict):
        return {}
    return dict(inhalt.get("jobs") or {}, **({"runs": inhalt["runs"]} if "runs" in inhalt else {}))


def schritte(inhalt):
    """(Name, Schritt, was am Schritt, am Job und im Workflow einen Abbruch aufheben kann) fuer jeden Schritt mit run."""
    for job, j in jobs(inhalt).items():
        gemerkt = set()
        for nr, s in enumerate(j.get("steps") or [], 1):
            if "run" in s:
                yield (f"{job}, {s.get('name') or f'Schritt {nr}'}", s, {"defaults"} & set(inhalt) | {"defaults", "continue-on-error"} & set(j)
                       | umgebung(inhalt) | umgebung(j) | umgebung(j.get("container")) | umgebung(s) | gemerkt)
                werte = s.get("env") or {}  # Ziel und Inhalt koennen auch in einer Variablen stehen
                gelesen = "\n".join([s["run"], *map(str, werte.values() if isinstance(werte, dict) else [werte])])
                wohin = {w.lower() for w in SPAETER.findall(gelesen)}
                if "env" in wohin:
                    gemerkt = gemerkt | {f"GITHUB_ENV {k}" for k in GESCHRIEBEN.findall(gelesen)}
                if "path" in wohin:
                    gemerkt = gemerkt | {"GITHUB_PATH"}


def umgebung(wo):
    """Namen in env, mit denen bash beim Start etwas ausfuehrt, umdefiniert oder woanders sucht; options eines Containers."""
    if not isinstance(wo, dict):
        return set()
    env, options = wo.get("env") or {}, {"options"} & set(wo)
    if not isinstance(env, dict):
        return options | {"env als Ausdruck"}  # die Namen stehen erst beim Lauf fest
    return options | {f"env {k}" for k in env if START.match(str(k))}


def nur_nach_erfolg(wann):
    """Laeuft der Schritt sicher nur, wenn alle davor gruen sind? Im Zweifel nein."""
    wann = wann.lower()  # GitHub unterscheidet nicht nach Gross und klein
    if re.search(r"always|failure|cancelled", wann):
        return False
    wann = re.sub(r"'[^']*'|\s", "", wann)
    # Steht success() nicht da, ergaenzt GitHub es. Sonst gilt es nur als ganzes
    # Glied einer Kette aus &&: || , ! und ein Vergleich heben es auf.
    if "success(" not in wann:
        return True
    wann = re.sub(r"^\$\{\{(.*)\}\}$", r"\1", wann)
    glieder = wann.split("&&")
    return "success()" in glieder and not re.search(r"\|\||\$\{\{", wann) and all(g.count(a) == g.count(z) for g in glieder for a, z in ("()", "[]"))


def gescannt(befehl):
    return {os.path.basename(m.group(1)) for z in zeilen(befehl) if (m := SCAN.fullmatch(z)) and m.group(1) != "/dev/null"}


def trotzdem(inhalt, skripte):
    """Schritte, die auch nach einem roten Vergleich laufen und die gescannte Datei nennen."""
    for job, j in jobs(inhalt).items():
        namen = set()
        for nr, s in enumerate(j.get("steps") or [], 1):
            if not nur_nach_erfolg(str(s.get("if", ""))):
                for n in sorted(namen):
                    if re.search(r"(?<![\w.-])" + re.escape(n) + r"(?![\w-])|\.ssh/[\w.-]*[*?\[]", str(s)):
                        yield f"{job}, {s.get('name') or f'Schritt {nr}'}: laeuft auch, wenn der Vergleich rot ist, und nennt {n}"
            namen |= gescannt(s.get("run", "")).union(*(skripte[p] for p in aufrufe(s.get("run", ""), skripte)))


def texte(wert):
    if isinstance(wert, dict):
        for k, v in wert.items():
            if k not in ("name", "description"):
                yield from texte(v)
    elif isinstance(wert, list):
        for v in wert:
            yield from texte(v)
    elif isinstance(wert, str):
        yield wert


def zeilen(skript):
    """Zeilen ohne Kommentare und Einrueckung, fortgesetzte zusammen. Kommentare
    zuerst weg, denn ein "\\" an ihrem Ende setzt nichts fort."""
    ohne = "\n".join("" if z.lstrip().startswith("#") else z for z in skript.splitlines())
    return [z.strip() for z in re.sub(r"\\\n\s*", " ", ohne).split("\n") if z.strip()]


def scans(name, skript):
    fehler, ziele, alle = [], set(), zeilen(skript)
    for i, z in enumerate(alle):
        if not re.search(r"ssh-keyscan(?![\w.-])", NUR_ANTWORT.sub("", z)):
            continue
        probe, scan = GEGENPROBE.fullmatch(z), SCAN.fullmatch(z)
        if probe:
            if "/tmp" in "\n".join(alle[i + 1:]).replace(f"grep -c . {probe.group(1)})", ""):
                fehler.append(f"{name}: die Gegenprobe {probe.group(1)} wird nicht nur gezaehlt")
        elif not scan:
            fehler.append(f"{name}: ssh-keyscan in unbekannter Form -- in eine Datei schreiben und den Fingerabdruck vergleichen: {z[:80]}")
        elif scan.group(1) != "/dev/null":
            datei = scan.group(1)
            ziele.add(datei)
            fremd = [v for v in alle[:i] if not VORSPANN.fullmatch(v)]
            if "known_hosts" in datei:
                grund = "erst vergleichen, dann nach known_hosts"
            elif not re.fullmatch(r"[\w.-]+", os.path.basename(datei)):
                grund = "die Datei braucht einen festen Namen"
            elif fremd:
                grund = f"davor steht: {fremd[0][:80]} -- in einen eigenen Schritt"
            elif "set -euo pipefail" in alle[:i] and not z.endswith("|| true"):
                grund = "ohne || true -- antwortet niemand, endet der Schritt ohne Meldung"
            else:
                grund = ungeprueft(alle[i + 1:], datei, z)
            if grund:
                fehler.append(f"{name}: ssh-keyscan nach {datei}: {grund}")
    for z in alle:
        m = ZAEHLUNG.match(z)
        if m and m.group(1) not in ziele:
            fehler.append(f"{name}: {m.group(1)} wird gezaehlt, aber kein ssh-keyscan schreibt hinein")
    return fehler


def ungeprueft(danach, datei, scan):
    """Warum die Datei nicht als verglichen gilt; leer, wenn sie es ist."""
    # Dass hier diese Datei gezaehlt wird, prueft scans().
    if danach and ZAEHLUNG.fullmatch(danach[0]):
        if FILTER not in scan:
            return f"ohne {FILTER} -- OpenSSH 10 schreibt eine Kommentarzeile, die Zaehlung bricht ab"
        danach = danach[1:]
    if not danach:
        return "der Fingerabdruck wird danach nicht verglichen"
    gleich, gemerkt = GLEICH.fullmatch(danach[0]), GEMERKT.fullmatch(danach[0])
    if gleich and gleich.group(1) == datei or \
            gemerkt and gemerkt.group(2) == datei and bricht_ab(danach[1:], gemerkt.group(1)):
        return ""
    return f"statt des Vergleichs mit dem Fingerabdruck steht danach: {danach[0][:80]}"


def bricht_ab(danach, name):
    """Die naechsten Zeilen vergleichen die Variable und brechen bei Ungleichheit ab."""
    var = r"\[ \"\$(?:" + name + r"|\{" + name + r"\})\" "
    m = danach and re.fullmatch(var + "= " + WERT + r" \]" + ENDE, danach[0])
    if not m and len(danach) > 3 and re.fullmatch("echo " + TEXT, danach[1]) and danach[2:4] == ["exit 1", "fi"]:
        m = re.fullmatch("if " + var + "!= " + WERT + r" \]; then", danach[0])
    return bool(m) and name not in m.groups()


def dateien():
    pfade = set(glob.glob(".github/**/*.yml", recursive=True) + glob.glob(".github/**/*.yaml", recursive=True))
    for muster in (".github/**/*", "deploy/**/*", "scripts/**/*"):
        for p in glob.glob(muster, recursive=True, include_hidden=True):
            if not os.path.isfile(p) or os.path.basename(p).startswith(("test_", "lint_")):
                continue
            with open(p, "rb") as f:
                kopf = f.read(64)
            if p.endswith((".sh", ".bash")) or kopf.startswith(b"#!") and b"sh" in kopf.split(b"\n")[0]:
                pfade.add(p)
    return sorted(pfade)


def selbsttest():
    zaehlen = '[ "$(grep -c . ~/.ssh/kh1)" = 1 ] || exit 1\n[ "$(ssh-keygen -lf ~/.ssh/kh1)" = "$FP" ] || exit 1\n'
    faelle = [
        ("ssh-keyscan -t ed25519 \"$H\" 2>/dev/null > ~/.ssh/kh1\n" + zaehlen, 1),
        ("ssh-keyscan -t ed25519 \"$H\" 2>/dev/null | { grep -v '^#' || true; } > ~/.ssh/kh1\n" + zaehlen, 0),
        ("ssh-keyscan -t ed25519 \"$H\" 2>/dev/null | grep -v '^#' > ~/.ssh/kh1\n" + zaehlen, 0),
        # Ohne strenge Zaehlung (nur Fingerabdruck) ist der Filter nicht noetig.
        ("ssh-keyscan -t ed25519 \"$H\" 2>/dev/null > ~/.ssh/kh1\n[ \"$(ssh-keygen -lf ~/.ssh/kh1)\" = \"$FP\" ] || exit 1\n", 0),
        # Gezaehlt wird eine Datei, in die nichts geschrieben wird.
        (zaehlen, 1),
        # Zwei Scans in dieselbe Datei.
        ("ssh-keyscan a 2>/dev/null | grep -v '^#' > ~/.ssh/kh1\nssh-keyscan b > ~/.ssh/kh1\n" + zaehlen, 1),
        # Angriff: alle Typen gescannt, ein passender reicht -- ein fremder
        # RSA-Schluessel neben dem echten ed25519 kaeme durch.
        ("ssh-keyscan \"$H\" 2>/dev/null > ~/.ssh/kh\n"
         "ssh-keygen -lf ~/.ssh/kh | awk '{print $2}' | grep -qx \"$FP\" || exit 1\n", 1),
        ("ssh-keyscan \"$H\" 2>/dev/null > ~/.ssh/known_hosts\n"
         "ssh-keygen -lf ~/.ssh/known_hosts | awk '{print $2}' | grep -qx \"$FP\" || exit 1\n", 1),
        # Auch auf ed25519 beschraenkt: Zwei Schluessel in der Antwort, einer
        # davon richtig, kaemen durch.
        ("ssh-keyscan -t ed25519 \"$H\" 2>/dev/null > ~/.ssh/kh\n"
         "ssh-keygen -lf ~/.ssh/kh | awk '{print $2}' | grep -qx \"$FP\" || { echo \"falsch\"; exit 1; }\n", 1),
        # Eine Schleife ueber alle Typen ist keine der Formen.
        ("ssh-keyscan \"$H\" 2>/dev/null > ~/.ssh/alle\n"
         "while read -r z; do f=\"$(printf '%s\\n' \"$z\" | ssh-keygen -lf - | awk '{print $2}')\"\n[ \"$f\" = \"$FP\" ] || exit 1; done < ~/.ssh/alle\n", 1),
    ]
    faelle += [
        ("ssh -o StrictHostKeyChecking=accept-new root@$H true\n", 1),
        ("ssh -o StrictHostKeyChecking=no root@$H true\n", 1),
        ("ssh -o 'stricthostkeychecking off' root@$H true\n", 1),
        ("ssh -o UserKnownHostsFile=/dev/null root@$H true\n", 1),
        ("printf 'StrictHostKeyChecking accept-new\\n' >> ~/.ssh/config\n", 1),
        ("ssh -o StrictHostKeyChecking=yes root@$H true\n", 0),
        ("# frueher StrictHostKeyChecking=no\n", 0),
        ("ssh -o StrictHostKeyChecking=false root@$H true\n", 1),
        ("ssh -o StrictHostKeyChecking=ask root@$H true\n", 1),
        ("ssh -o StrictHostKeyChecking=$WERT root@$H true\n", 1),
        ("printf 'StrictHostKeyChecking\tno\\n' >> ~/.ssh/config\n", 1),
        ("printf 'StrictHostKeyChecking yes\\n' >> ~/.ssh/config\n", 0),
        ("ssh -o UserKnownHostsFile\t/dev/null root@$H true\n", 1),
        # Vierte Regel: Scan ohne Vergleich.
        ("ssh-keyscan -t ed25519 \"$H\" >> ~/.ssh/known_hosts\n", 1),
        ("ssh-keyscan -t ed25519 \"$H\" 2>/dev/null > ~/.ssh/kh\nssh-keygen -lf ~/.ssh/kh2\n", 1),
        ("ssh-keygen -lf ~/.ssh/kh\nssh-keyscan -t ed25519 \"$H\" 2>/dev/null > ~/.ssh/kh\n", 1),
        ("ssh-keyscan -t ed25519 \"$H\" 2>/dev/null > \"$RUNNER_TEMP/kh\"\n[ \"$(ssh-keygen -lf \"$RUNNER_TEMP/kh\" | awk '{print $2}')\" = \"$FP\" ] || exit 1\n", 0),
        ("ssh-keyscan \"$H\" 2>/dev/null > ~/.ssh/alle\nwhile read -r z; do ssh-keygen -lf - <<<\"$z\" | grep -qx \"$FP\"; done < ~/.ssh/alle\n", 1),
        ("# ssh-keyscan $H > ~/.ssh/known_hosts\n", 0),
        ("ssh-keyscan -t ed25519 \"$H\" | tee ~/.ssh/known_hosts\n", 1),
        ("ssh-keyscan -t ed25519 \"$H\" | tee -a ~/.ssh/known_hosts >/dev/null\n", 1),
        ("ssh-keyscan -t ed25519 \"$H\" | sudo tee /root/.ssh/known_hosts\n", 1),
        ("K=\"$(ssh-keyscan -t ed25519 \"$H\" 2>/dev/null)\"\nprintf '%s' \"$K\" > ~/.ssh/known_hosts\n", 1),
        ("local k=`ssh-keyscan -t ed25519 $H`\n", 1),
        ("if [ -n \"$(ssh-keyscan -t ed25519 \"$H\" 2>/dev/null)\" ]; then echo an; fi\n", 0),
        ("ssh-keyscan -t ed25519 \\\n  \"$H\" \\\n  > ~/.ssh/known_hosts\n", 1),
        ("ssh-keyscan -t ed25519 \"$H\" > .ssh/known_hosts\n", 1),
        ("ssh-keyscan -t ed25519 \"$H\" >/dev/null 2>&1\n", 0),
        # Fuenfte Regel: Formen, in denen der Waechter das Ziel nicht saehe.
        ("ssh-keyscan -t ed25519 \"$H\" | sudo -n tee /root/.ssh/known_hosts\n", 1),
        ("ssh-keyscan -t ed25519 \"$H\" | /usr/bin/tee ~/.ssh/known_hosts\n", 1),
        ("{\n  ssh-keyscan -t ed25519 \"$H\"\n} > ~/.ssh/known_hosts\n", 1),
        ("read -r K <<< \"$(ssh-keyscan -t ed25519 \"$H\")\"\n", 1),
        ("mapfile -t K < <(ssh-keyscan -t ed25519 \"$H\")\n", 1),
        ("K=\"$(\n  ssh-keyscan -t ed25519 \"$H\")\"\n", 1),
        ("K+=\"$(ssh-keyscan -t ed25519 \"$H\")\"\n", 1),
        ("K=($(ssh-keyscan -t ed25519 \"$H\"))\n", 1),
        ("K=\"$(echo $(date); ssh-keyscan -t ed25519 \"$H\")\"\n", 1),
        ("cat <(ssh-keyscan -t ed25519 \"$H\") > ~/.ssh/kh\n[ \"$(ssh-keygen -lf ~/.ssh/kh)\" = \"$FP\" ]\n", 1),
        ("timeout 9 ssh-keyscan \"$H\" | cat - ~/.ssh/kh\n", 1),
        ("if [ -z \"$(ssh-keyscan \"$H\" 2>/dev/null)\" ]; then ssh-keyscan \"$H\" | tee ~/.ssh/known_hosts; fi\n", 1),
        ("{ ssh-keyscan -t ed25519 \"$H\" 2>/dev/null; echo \"h ssh-ed25519 AAAA\"; } | { grep -v '^#' || true; } > /tmp/kh\n[ \"$(grep -c . /tmp/kh)\" = 2 ]\n", 0),
        ("ssh-keyscan -t ed25519 \"$H\" > ~/.ssh/kh && ssh-keyscan \"$B\" | tee ~/.ssh/known_hosts\n[ \"$(ssh-keygen -lf ~/.ssh/kh)\" = \"$FP\" ]\n", 1),
        # Verglichen, aber ohne Folge.
        ("ssh-keyscan -t ed25519 \"$H\" > ~/.ssh/kh\n[ \"$(ssh-keygen -lf ~/.ssh/kh)\" = \"$FP\" ] || true\n", 1),
        ("ssh-keyscan -t ed25519 \"$H\" > ~/.ssh/kh\nF=\"$(ssh-keygen -lf ~/.ssh/kh)\"\n[ \"$F\" = \"$FP\" ] || true\n", 1),
        # Gelesen, aber nicht verglichen.
        ("ssh-keyscan -t ed25519 \"$H\" > ~/.ssh/kh\nssh-keygen -lf ~/.ssh/kh\n", 1),
        ("ssh-keyscan -t ed25519 \"$H\" > ~/.ssh/kh\nF=\"$(ssh-keygen -lf ~/.ssh/kh | awk '{print $2}')\"\necho \"$F\"\n", 1),
        ("ssh-keyscan -t ed25519 \"$H\" > ~/.ssh/kh\nF=\"$(ssh-keygen -lf ~/.ssh/kh | awk '{print $2}')\"\n[ \"$F\" = \"$FP\" ] || exit 1\n", 0),
        ("ssh-keyscan \"$H\" 2>/dev/null > ~/.ssh/alle\nwhile read -r z; do echo \"$z\"; done < ~/.ssh/alle\n", 1),
        ("ssh-keyscan -t ed25519 \"$H\" > /tmp/kh\n[ \"$(grep -c . /tmp/kh)\" = 1 ]\n", 1),
        ("ssh-keyscan -t ed25519 \"$H\" > /tmp/kh\n[ \"$(grep -c . /tmp/kh)\" = 1 ]\ncp /tmp/kh ~/.ssh/known_hosts\n", 1),
    ]
    # Die Formen selbst, und was knapp daneben liegt.
    scan = "ssh-keyscan -t ed25519 \"$H\" 2>/dev/null > ~/.ssh/kh\n"
    lf = "ssh-keygen -lf ~/.ssh/kh | awk '{print $2}'"
    gleich, merk = f'[ "$({lf})" = "$FP" ]', f'F="$({lf})"\n'
    probe = "{ ssh-keyscan -t ed25519 \"$H\"; echo \"h ssh-ed25519 AAAA\"; } > /tmp/kh\n"
    faelle += [(scan + t, n) for t, n in [
        (f"{gleich} || {{ echo \"::error::passt nicht\"; exit 1; }}\n", 0),
        (f"{gleich.replace('$FP', 'SHA256:abc+/1')} || exit 1\n", 0),
        (merk + '[ "${F}" = "SHA256:abc" ] || exit 1\n', 0),
        (merk + 'if [ "$F" != "$FP" ]; then\n  echo "$F"\n  exit 1\nfi\n', 0),
        # Der Vergleich hat keine Folge.
        *[(gleich + e, 1) for e in ("\n", " || true;\n", " || true # x\n", " || echo falsch\n", "; true\n", " || exit 0\n",
                                    " || { echo \"$(exit 1)\"; }\n",
                                    " || { echo \"falsch\"; }\n", " || { echo \"falsch\"; exit 0; }\n", " && exit 1\n", " || exit 1 || true\n")],
        (f"if {gleich}; then echo ok; fi\n", 1),
        (f"{lf} | grep -qx \"$FP\" || echo falsch\n", 1),
        (f"{lf} | grep -q \"$FP\" || exit 1\n", 1),
        (merk + 'if [ "$F" != "$FP" ]; then\n  echo "$F"\nfi\n', 1),
        (merk + 'if [ "$F" != "$FP" ]; then\n  echo "$F"\n  exit 0\nfi\n', 1),
        (merk + 'if [ "$F" = "$FP" ]; then\n  echo "$F"\n  exit 1\nfi\n', 1),
        (merk + 'F="$FP"\n[ "$F" = "$FP" ] || exit 1\n', 1),
        # Verglichen mit nichts, mit sich selbst oder in einer anderen Datei.
        (merk + '[ "$F" != "" ] || exit 1\n', 1),
        (merk + '[ "$F" = "" ] || exit 1\n', 1),
        (f'[ "$({lf})" = "$({lf})" ] || exit 1\n', 1),
        (gleich.replace("/kh", "/kh2") + " || exit 1\n", 1),
        (lf.replace("/kh", "/kh2") + " | grep -qx \"$FP\" || exit 1\n", 1),
        # Vor dem Vergleich benutzt.
        (f"cp ~/.ssh/kh ~/.ssh/known_hosts\n{gleich} || exit 1\n", 1),
        (f"cp ~/.ssh/k* ~/.ssh/known_hosts\n{gleich} || exit 1\n", 1),
        (f"cd ~/.ssh && cp kh known_hosts\n{gleich} || exit 1\n", 1),
        # Mit sich selbst verglichen.
        (merk + '[ "$F" = "$F" ] || exit 1\n', 1),
        (merk + '[ "${F}" = "${F}" ] || exit 1\n', 1),
        (merk + 'if [ "$F" != "$F" ]; then\n  echo "$F"\n  exit 1\nfi\n', 1),
        # Eine andere Datei gemerkt; der Block ohne fi; fi nach dem Scan.
        (merk.replace("/kh", "/kh2") + '[ "$F" = "$FP" ] || exit 1\n', 1),
        (merk + 'if [ "$F" != "$FP" ]; then\n  echo "$F"\n  exit 1\nelse\n', 1),
        (f"fi\n{gleich} || exit 1\n", 1),
        # Zwischen Scan und Vergleich steht nur die Zaehlung.
        (f"sleep 5\n{gleich} || exit 1\n", 1),
        (f"[ ! -s ~/.ssh/kh ] || break\n{gleich} || exit 1\ndone\n", 1),
        (f"sleep 5; cp ~/.ssh/kh ~/.ssh/known_hosts\n{gleich} || exit 1\n", 1),
        (f"else\n{gleich} || exit 1\n", 1),
        (f"[ \"$(grep -c . ~/.ssh/kh2)\" = 1 ] || exit 1\n{gleich} || exit 1\n", 1),
        # Ein zweiter Scan in demselben Schritt.
        ("ssh-keyscan -t ed25519 \"$B\" | grep -v '^#' > ~/.ssh/kb\n[ \"$(grep -c . ~/.ssh/kb)\" = 1 ] || exit 1\n"
         f"{gleich} || exit 1\n{gleich.replace('/kh', '/kb')} || exit 1\n", 1),
        (f"{gleich} || exit 1\n[ \"$(grep -c . ~/.ssh/nie)\" = 1 ] || exit 1\n", 1),
        # Ein Kommentar mit \\ am Ende setzt nichts fort.
        (f"# Vergleich \\\n{gleich} || exit 1\n", 0),
    ]]
    faelle += [
        ("# Kommentar \\\nssh-keyscan -t ed25519 \"$H\" > ~/.ssh/known_hosts\n", 1),
        ("ssh-keyscan \"$H\" 2>/dev/null > \"$RUNNER_TEMP/kh\"\nssh-keygen -lf \"$RUNNER_TEMP/kh\" | grep -qx \"$FP\" || exit 1\n", 1),
        ("[ -n \"$(ssh-keyscan -t ed25519 \"$H\" 2>/dev/null | tee ~/.ssh/known_hosts)\" ]\n", 1),
        ("[ -n \"$(ssh-keyscan -t ed25519 \"$H\" > ~/.ssh/known_hosts)\" ]\n", 1),
        ("if [ -n \"$(ssh-keyscan -T 5 -t ed25519 \"$H\" 2>/dev/null | grep -v '^#')\" ]; then echo an; fi\n", 0),
        (probe + "echo \"$(grep -c . /tmp/kh)\"\n", 0),
        (probe + "cp /tmp/k* ~/.ssh/known_hosts\n", 1),
        (probe + "cd /tmp && cp kh ~/.ssh/known_hosts\n", 1),
        (probe.replace("/tmp/kh", "~/.ssh/kh"), 1),
        # Antwortet niemand, ist die Datei leer, und der Vergleich nennt den Grund.
        (scan.strip() + f" || true\n{gleich} || exit 1\n", 0),
        (scan.strip() + " || true\n", 1),
        # Nie direkt nach known_hosts, auch wenn danach verglichen wird.
        (scan.replace("/kh", "/known_hosts") + gleich.replace("/kh", "/known_hosts") + " || exit 1\n", 1),
        (scan + f"{gleich} || exit 1\ncp ~/.ssh/kh ~/.ssh/known_hosts\n", 0),
        *[(scan.replace("~/.ssh/kh", z) + gleich.replace("~/.ssh/kh", z) + " || exit 1\n", n) for z, n in (
            ("/etc/ssh/ssh_known_hosts", 1), ("$ZIEL", 1), ("~/.ssh/$ZIEL", 1), ("~/.ssh/k*", 1), ("$RUNNER_TEMP/kh", 0))],
        # Ein Befehl in der Meldung liefe gerade dann, wenn der Vergleich rot ist.
        (scan + f"{gleich} || {{ echo \"$(cp ~/.ssh/kh ~/.ssh/known_hosts)\"; exit 1; }}\n", 1),
        (scan + merk + 'if [ "$F" != "$FP" ]; then\n  echo "$(cp ~/.ssh/kh ~/.ssh/known_hosts)"\n  exit 1\nfi\n', 1),
        (scan + f"{gleich} || {{ echo \"$F statt ${{FP}}\"; exit 1; }}\n", 0),
        # \ macht aus dem Ende der Meldung Text: exit 1 stuende mit darin.
        (scan + f"{gleich} || {{ echo \"passt nicht\\\"; exit 1; }}\necho \" \"\n", 1),
        *[(scan + f"{gleich} || {{ echo \"{t}\"; exit 1; }}\n", 1) for t in ("${M@P}", "$[M]", "`id`", "${M:=x}")],
        (probe.replace("AAAA\"", "AAAA\\\""), 1),
        # Fuer Python eine neue Zeile, fuer die Shell noch der Kommentar.
        *[(scan + f"# Vergleich{z}{gleich} || exit 1\n", 1) for z in ("\f", "\v", "\r", "\x1c", "\x85", "\u2028")],
        ("# Text\u2028\n", 0), (scan + f"{gleich} || exit 1\necho a\tb\n", 0),
        # Die Meldung in einfachen Anfuehrungszeichen oder auf stderr.
        (scan + f"{gleich} || {{ echo 'passt nicht' >&2; exit 1; }}\n", 0),
        (scan + f"{gleich} || {{ echo \"passt nicht\" >&2; exit 1; }}\n", 0),
        (scan + f"{gleich} || {{ echo 'passt nicht'; }}\n", 1),
        # Ein nackter Scan schreibt dorthin, wo exec die Ausgabe hinlenkt.
        ("exec > ~/.ssh/known_hosts\nssh-keyscan -t ed25519 \"$H\" 2>/dev/null\n", 1),
        ("ssh-keyscan -t ed25519 \"$H\" 2> /dev/null\n", 1),
        ("printf 'KnownHostsCommand /bin/x\\n' >> ~/.ssh/config\n", 1),
    ]
    # Was vor dem Scan stehen darf, und was nicht: In allem anderen kann der
    # Abbruch nur einen Teil beenden oder ohne Folge bleiben.
    innen = scan + f"{gleich} || exit 1\n"
    ablegen = "printf '%s' \"$KEY\" | perl -0777 -pe 's/\\r//g' > ~/.ssh/k && chmod 600 ~/.ssh/k\n"
    lesbar = "ssh-keygen -y -f ~/.ssh/k >/dev/null 2>&1 || { echo \"unlesbar\"; rm -f ~/.ssh/k; exit 1; }\n"
    faelle += [(vor + innen, 0) for vor in (
        "", "set -eu\n", "#!/usr/bin/env bash\n# Text\nset -eu\nmkdir -p ~/.ssh && chmod 700 ~/.ssh\n" + ablegen + lesbar,
        "ssh -V 2>&1\n", "bash deploy/sicherung/schluessel-lesen.sh ~/.ssh/id_ed25519 deploy/sicherung/sicherung_ed25519.pub\n")]
    faelle += [(vor + "\n" + innen, 1) for vor in (
        "{", "(", "if (", "echo a | while read -r z; do", "while true; do", "for _ in 1 2 3; do", "if [ \"$P\" != x ]; then", "case $x in",
        "K=$(", "export K=$(", "! (", "f() {", "f() (", "function f {", "f()\n{", "bash <<'X' || true", "bash -euo pipefail <<'X'", "/bin/bash <<X",
        "timeout 5m bash <<'X'", "bash -s -- h <<'X'", "cat <<'X' | bash", "cat <<'X' > ~/s.sh", "sudo bash -ec '", "sh -c '", "ssh root@$H 'bash -s' <<'X'",
        "trap 'exit 0' EXIT", "set +e", "set -u", "exit() { :; }", "alias exit=true", "exec > ~/.ssh/known_hosts", "eval \"",
        ablegen + "cp ~/.ssh/k ~/x", ablegen.replace("k && chmod", "k; chmod"), ablegen.replace("600 ~/.ssh/k", "600 ~/.ssh/k2"),
        *[ablegen.replace("~/.ssh/k", "~/.ssh/" + z) for z in ("known_hosts", "known_hosts2", "config", "authorized_keys")],
        lesbar.replace("exit 1", "exit 0"), lesbar.replace("unlesbar", "unlesbar\\"), lesbar.replace("exit 1; }", "exit 1; } || true"), "bash deploy/anderes.sh ~/.ssh/k deploy/sicherung/sicherung_ed25519.pub", "false && \\")]
    faelle += [
        ("set -euo pipefail\n" + innen, 1),
        ("set -euo pipefail\n" + innen.replace("/kh\n", "/kh || true\n", 1), 0),
        # Nach dem Vergleich ist alles erlaubt.
        (innen + "{\n  echo a\n} | tee x | ssh root@$H 'bash -s' || true\n", 0),
        (innen + "for i in \"$A\" \"$B\"; do echo \"$i\"; done | sort\nif [ -n \"$A\" ] && [ -n \"$B\" ]; then exit 2; else echo a >&2; fi\n", 0),
        ("ssh-keyscan \"$H\" > /dev/null\nx=1\n", 0),
    ]
    falsch = 0

    def pruefen(name, text, n, **mehr):
        nonlocal falsch
        b = befunde(name, text, **mehr)
        if bool(b) != bool(n):
            falsch += 1
            print(f"Selbsttest: {name}: erwartet {'einen Verstoss' if n else 'keinen'}, bekommen {b}\n{text}")

    for text, n in faelle:
        pruefen("test.sh", text, n)

    def ablauf(befehl, schritt="", job="", oben="", art="run: |"):
        """Ein Workflow mit einem Schritt; die Zusaetze stehen am Schritt, am Job und ganz oben."""
        rein = "".join("          " + z + "\n" for z in befehl.splitlines())
        return (f"on: workflow_dispatch\n{oben}jobs:\n  a:\n    runs-on: ubuntu-latest\n{job}    steps:\n"
                f"      - name: Host-Pruefung\n{schritt}        {art}\n{rein}")

    mit_scan = {".github/x.sh": {"kh"}}
    for befehl in (innen, "bash .github/x.sh\n"):
        for zusatz, n in (
                ({}, 0), ({"schritt": "        id: a\n        if: inputs.x\n        env: {H: h}\n"}, 0), ({"art": "run: |+"}, 0), ({"art": "\"run\" : |"}, 0),
                ({"schritt": "        continue-on-error: true\n"}, 1), ({"schritt": "        'continue-on-error' : ${{ inputs.x }}\n"}, 1),
                ({"schritt": "        shell: bash {0}\n"}, 1), ({"schritt": "        working-directory: x\n"}, 1),
                ({"job": "    continue-on-error: true\n"}, 1), ({"job": "    defaults: {run: {shell: sh}}\n"}, 1),
                ({"job": "    timeout-minutes: 5\n    env: {A: b}\n"}, 0),
                ({"oben": "defaults: {run: {shell: sh}}\n"}, 1), ({"oben": "env: {A: b}\n"}, 0),
                ({"schritt": "        env: {BASH_ENV: x}\n"}, 1), ({"schritt": "        env: {BASH_FUNC_ssh-keygen%%: \"() { :; }\"}\n"}, 1),
                ({"job": "    env: {BASH_FUNC_ssh-keygen%%: x}\n"}, 1), ({"schritt": "        env: {LD_: x}\n"}, 1), ({"job": "    env: {BASH_FUNC_exit%%: \"() { :; }\"}\n"}, 1),
                ({"oben": "env: {PATH: x}\n"}, 1), ({"schritt": "        env: {SHELLOPTS: noexec}\n"}, 1), ({"job": "    env: {LD_PRELOAD: x}\n"}, 1),
                ({"schritt": "        env: ${{ fromJSON(inputs.x) }}\n"}, 1), ({"schritt": "        env: {FP_ENV: x, PATHS: y}\n"}, 0),
                ({"job": "    container: {image: a, env: {BASH_ENV: x}}\n"}, 1), ({"job": "    container: {image: a, env: {A: x}}\n"}, 0),
                ({"job": "    container: {image: a, options: -e BASH_ENV=x}\n"}, 1), ({"job": "    container: a\n"}, 0)):
            pruefen(".github/workflows/x.yml", ablauf(befehl, **zusatz), n, skripte=mit_scan)
        # Was ein frueherer Schritt nach GITHUB_ENV oder GITHUB_PATH schreibt, gilt hier.
        for vorher, n in (("echo \"$PWD/x\" >> $GITHUB_PATH", 1), ("echo x >> ${{ github.path }}", 1), ("echo BASH_ENV=x >> ${{ github.env }}", 1),
                          ("echo BASH_ENV=x >> ${{ github['env'] }}", 1), ("echo 'BASH_FUNC_exit%%=() { :; }' >> $GITHUB_ENV", 1), ("echo A=x >> ${{ github.env }}", 0),
                          ("echo BASH_ENV=x >> $Z\n        env: {Z: '${{ github.env }}'}", 1), ("echo x >> $Z\n        env: {Z: '${{ github.path }}'}", 1),
                          ("echo BASH_ENV=x >> $name\n        env: {name: '${{ github.env }}'}", 1), ("echo $Z >> $GITHUB_ENV\n        env: {Z: BASH_ENV=x}", 1),
                          ("echo $Z >> $GITHUB_ENV\n        env: {Z: A=x}", 0), ("echo x\n        env: ${{ fromJSON(inputs.x) }}", 0),
                          ("echo BASH_ENV=x >> $GITHUB_ENV", 1), ("printf 'LD_PRELOAD<<E\\nx\\nE\\n' >> $GITHUB_ENV", 1), ("echo ALT_PATH=$PATH >> $GITHUB_ENV", 0),
                          ("PATH=x make", 0)):
            pruefen(".github/workflows/x.yml", ablauf(befehl).replace("    steps:\n", f"    steps:\n      - run: {vorher}\n"), n, skripte=mit_scan)
    harmlos = ablauf("echo a\n", schritt="        continue-on-error: true\n        shell: sh\n", oben="defaults: {run: {shell: sh}}\n")
    kurz = "on: x\njobs: {a: {steps: [{name: a, continue-on-error: true, run: \"%s\"}]}}\n"
    for text, n in (
            # Python liest aus \f und \u2028 eine neue Zeile, die Shell nicht.
            *[(ablauf("", art="run: \"" + (scan + "# Vergleich@" + gleich + " || exit 1\n").replace("\\", "\\\\").replace('"', '\\"').replace("\n", "\\n").replace("@", z).replace("h-k", strich) + "\""), n)
              for strich in ("h-k", "h\\x2dk") for z, n in (("\\f", 1), ("\\r", 1), ("\\u2028", 1), ("\\n", 0))],
            (harmlos, 0), (kurz % "echo a", 0), (kurz % "bash .github/x.sh", 1), (kurz.replace("continue-on-error: true, ", "") % "bash .github/x.sh", 0),
            # YAML macht aus > und aus fortgesetzten Zeilen eine einzige.
            (ablauf(innen, art="run: >"), 1), (ablauf(innen, art="run: >-"), 1), (ablauf(innen, art="run: ssh-keyscan $H > ~/.ssh/kh"), 1),
            (ablauf("(\n  " + innen.replace("\n[", "\n  [") + ") || true\n"), 1), (ablauf("ssh-keyscan \"$H\" > ~/.ssh/known_hosts\n"), 1),
            # Ein Skript mit einem Scan steht allein.
            *[(ablauf(b), 1) for b in ("bash .github/x.sh || true\n", "set -eu\nbash .github/x.sh\n", "cd .github && bash x.sh\n", "KEY=a bash .github/x.sh\n")],
            (ablauf("# wie .github/x.sh\necho a\n"), 0),
            # Ein Scan ausserhalb von run:.
            ("on: x\njobs: {a: {steps: [{uses: b/c@d, with: {script: \"ssh-keyscan $H >> ~/.ssh/known_hosts\"}}]}}\n", 1),
            ("on: x\njobs: {a: {steps: [{name: mit ssh-keyscan, uses: b/c@d}]}}\n", 0),
            ("runs: {using: composite, steps: [{shell: bash, run: bash .github/x.sh}]}\n", 1),
            ("on: x\njobs: {a: {uses: b/c@d}}\n", 0), ("a: [\n", 1), ("", 0)):
        pruefen(".github/workflows/x.yml", text, n, skripte=mit_scan)
    # Derselbe Schritt per Anker in zwei Jobs: Beide werden geprueft.
    anker = ablauf(innen).replace("- name: Host-Pruefung", "- &s\n        name: Host-Pruefung")
    zweiter = "  b:\n    runs-on: ubuntu-latest\n%s    steps:\n      - *s\n"
    pruefen(".github/workflows/x.yml", anker + zweiter % "", 0)
    pruefen(".github/workflows/x.yml", anker + zweiter % "    continue-on-error: true\n", 1)
    # Ein Schritt, der auch nach einem roten Vergleich laeuft.
    for text, n in (("if: always()\n        run: cp ~/.ssh/kh ~/.ssh/known_hosts", 1), ("if: ${{ !cancelled() }}\n        run: cat ~/.ssh/kh >> x", 1),
                    ("if: failure()\n        uses: b/c@d\n        with: {path: ~/.ssh/kh}", 1), ("if: always()\n        run: rm -f ~/.ssh/k ~/.ssh/kh2", 0),
                    ("if: inputs.x\n        run: cp ~/.ssh/kh ~/.ssh/known_hosts", 0),
                    *[(f"if: {wann}\n        run: cp ~/.ssh/kh ~/.ssh/known_hosts", n) for wann, n in (
                        ("ALWAYS()", 1), ("success() || true", 1), ("inputs.x || success()", 1), ("${{ !success() }}", 1),
                        ("success() == false", 1), ("success() != true", 1), ("contains(inputs.x, success())", 1), ("${{ !(inputs.x && success() && inputs.y) }}", 1), ("inputs[a && success() && b] == ''", 1),
                        ("(inputs.x && success()) == false", 1), ("inputs.x == 'a && success() && b' && success ( ) != true", 1), ("${{ success() }} && x", 1), ("success() && ${{ inputs.x }}", 1),
                        ("inputs.x || inputs.y && success()", 1), ("${{ inputs.x && Success () }}", 0), ("steps.a.outcome == 'success' || inputs.x", 0),
                        ("success()", 0), ("success() && inputs.x != ''", 0), ("success() && hashFiles('a/b') != ''", 0))],
                    ("if: always()\n        run: cp ~/.ssh/k* ~/.ssh/known_hosts", 1), ("if: always()\n        run: ls build/*", 0)):
        for befehl in (innen, "bash .github/x.sh\n"):
            pruefen(".github/workflows/x.yml", ablauf(befehl) + f"      - name: danach\n        {text}\n", n, skripte=mit_scan)
    pruefen("deploy/y.sh", "bash .github/x.sh\n", 1, skripte=mit_scan)
    pruefen(".github/x.sh", "echo \"Aufruf: x.sh\"\n" + innen, 1, skripte=mit_scan)
    pruefen(".github/x.sh", innen + "echo \"Aufruf: x.sh\"\n", 0, skripte=mit_scan)
    # Die Ausnahme fuer c1-umzug.yml: nur dort, nur dieser Wortlaut.
    if os.path.exists(UMZUG[0]):
        with open(UMZUG[0], encoding="utf-8") as f:
            umzug = f.read()
        pruefen(UMZUG[0], umzug, 0)
        pruefen(".github/workflows/x-c1-umzug.yml", umzug, 1)
        pruefen(UMZUG[0], umzug.replace("for _ in 1 2 3; do", "for _ in 1 2; do"), 1)
        # Ausgenommen ist der Befehl, nicht was am Schritt, am Job und oben steht.
        umzug_schritt = "Schluessel und Host-Schluessel"
        kopf, rest = umzug.split("\njobs:\n", 1)
        job, danach = rest.split("    steps:\n", 1)
        vor, scan_schritt = danach.split("      - name: " + umzug_schritt + "\n", 1)
        for oben, am_job, am_schritt in (("defaults: {run: {shell: sh}}\n", "", ""), ("", "    continue-on-error: true\n", ""),
                                         ("", "", "        continue-on-error: true\n"), ("", "", "        shell: bash {0}\n")):
            pruefen(UMZUG[0], f"{kopf}\n{oben}jobs:\n{job}{am_job}    steps:\n{vor}      - name: {umzug_schritt}\n{am_schritt}{scan_schritt}", 1)
    # Welche Dateien der Waechter liest.
    hier = os.getcwd()
    with tempfile.TemporaryDirectory() as ordner:
        try:
            os.chdir(ordner)
            inhalt = {".github/workflows/a.yml": "", ".github/b.yaml": "", ".github/neustart/c.sh": "", "deploy/d.sh": "",
                      "deploy/x/e.bash": "", "scripts/f": "#!/usr/bin/env bash\n", "scripts/.g.sh": "",
                      "scripts/test_h.sh": None, "scripts/i.py": None, "scripts/j": None, "docs/k.sh": None}
            for pfad, text in inhalt.items():
                os.makedirs(os.path.dirname(pfad), exist_ok=True)
                with open(pfad, "w") as f:
                    f.write(text or "")
            soll = sorted(pfad for pfad, text in inhalt.items() if text is not None)
            if dateien() != soll:
                falsch += 1
                print(f"Selbsttest: gelesen werden {dateien()}, erwartet {soll}")
            # Ein einzelnes \r kommt so an, wie es in der Datei steht.
            for z, n in (("\r", 1), ("\n", 0)):
                with open("deploy/d.sh", "w", encoding="utf-8", newline="") as f:
                    f.write(scan + "# Vergleich" + z + gleich + " || exit 1\n")
                if len(alles()[0]) != n:
                    falsch += 1
                    print(f"Selbsttest: {z!r} in einer Datei: {alles()[0]}")
        finally:
            os.chdir(hier)
    print("Selbsttest bestanden." if not falsch else f"Selbsttest: {falsch} Fehler.")
    return 1 if falsch else 0


def alles():
    """(Verstoesse, gelesene Dateien) im ganzen Repo."""
    fehler = []
    pfade = dateien()
    # newline="": Sonst macht Python aus einem \r eine neue Zeile.
    texte = {pfad: open(pfad, encoding="utf-8", newline="").read() for pfad in pfade}
    skripte = {p: gescannt(t) for p, t in texte.items() if not p.endswith((".yml", ".yaml")) and any(SCAN.fullmatch(z) for z in zeilen(t))}
    for pfad in pfade:
        fehler += befunde(pfad, texte[pfad], skripte)
    return fehler, pfade


def main():
    if sys.argv[1:] == ["--selbsttest"]:
        return selbsttest()
    fehler, pfade = alles()
    for f in fehler:
        print(f"::error::{f}")
    print(f"keyscan-Pruefung: {len(fehler)} Verstoesse in {len(pfade)} Workflows und Skripten")
    return 1 if fehler else 0


if __name__ == "__main__":
    sys.exit(main())
