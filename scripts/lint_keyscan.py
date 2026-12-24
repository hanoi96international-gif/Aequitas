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

Zweite Regel (28.10.2026): Wird ein Fingerabdruck nur unter den Zeilen
gesucht (`ssh-keygen -lf DATEI | ... grep -q`), muss der Scan in DATEI auf
`-t ed25519` beschraenkt sein. Sonst reicht EIN passender Schluessel unter
allen Typen, die anderen landen ungeprueft in known_hosts, und ssh kann
einen davon aushandeln (gefunden in zwei aus privaten Repos uebernommenen
Workflows).

Dritte Regel (24.12.2026): Nichts nimmt einen unbekannten Host-Schluessel an.
StrictHostKeyChecking steht nur mit dem Wert yes da (no, off, false,
accept-new, ask und Variablen sind Verstoesse), known_hosts nie nach
/dev/null. Die Runner sind jedes Mal frisch, "beim ersten Mal annehmen" heisst
dort: immer. Gefunden in bio-vergleichsdienst-neuer-c1.yml, der danach
Zugangsdaten auf den Server schreibt.

Vierte Regel (24.12.2026): Jede Datei, in die ssh-keyscan schreibt, wird
danach mit ssh-keygen -lf gelesen, also ihr Fingerabdruck verglichen (als
ganze Datei oder Zeile fuer Zeile in einer Schleife). Sonst steht ein
ungepruefter Schluessel in known_hosts.

Geprueft werden die Workflows und alles unter .github/, deploy/ und scripts/,
was eine Shell ausfuehrt.
"""
import glob
import os
import re
import sys

ZAEHLEN = re.compile(r'grep -c \. (~/\.ssh/[\w.-]+)\)" = 1')
SCAN = re.compile(r"ssh-keyscan [^\n]*?>\s*(~/\.ssh/[\w.-]+)")
FILTER = "grep -v '^#'"
STRENG = re.compile(r"StrictHostKeyChecking[\s=]+[\"']?([^\s\"';,\\]*)", re.I)
OHNE_LISTE = re.compile(r"UserKnownHostsFile[\s=]+[\"']?/dev/null", re.I)
JEDER_SCAN = re.compile(r"ssh-keyscan [^\n]*?(?<!2)>{1,2}\s*[\"']?((?:~|/|\$)[^\s\"';)]+)")
IRGENDEINER = re.compile(r"ssh-keygen -lf (~/\.ssh/[\w.-]+)[^\n]*\|\s*grep -q")


def befunde(name, text):
    fehler = []
    for datei in set(ZAEHLEN.findall(text)):
        scans = [m for m in SCAN.finditer(text) if m.group(1) == datei]
        if not scans:
            fehler.append(f"{name}: {datei} wird gezaehlt, aber kein ssh-keyscan schreibt hinein")
        for m in scans:
            if FILTER not in m.group(0):
                fehler.append(f"{name}: ssh-keyscan nach {datei} ohne {FILTER} -- "
                              "OpenSSH 10 schreibt eine Kommentarzeile, die Zaehlung bricht ab")
    for datei in set(IRGENDEINER.findall(text)):
        for m in SCAN.finditer(text):
            if m.group(1) == datei and "-t ed25519" not in m.group(0):
                fehler.append(f"{name}: Fingerabdruck wird unter allen Schluesseltypen in {datei} gesucht -- "
                              "ssh-keyscan -t ed25519 verwenden, sonst landen ungepruefte Typen in known_hosts")
    for nr, zeile in enumerate(text.splitlines(), 1):
        if zeile.lstrip().startswith("#"):
            continue
        if OHNE_LISTE.search(zeile) or any(w.lower() != "yes" for w in STRENG.findall(zeile)):
            fehler.append(f"{name}:{nr}: nimmt einen unbekannten Host-Schluessel an -- pinnen und StrictHostKeyChecking=yes")
    for m in JEDER_SCAN.finditer(text):
        datei = m.group(1)
        if datei == "/dev/null" or text[text.rfind("\n", 0, m.start()) + 1:m.start()].lstrip().startswith("#"):
            continue
        rest = text[m.end():]
        d = re.escape(datei) + r"(?![\w.-])"
        # Eine reine Gegenprobe in /tmp: danach nur noch gezaehlt, nie benutzt.
        if datei.startswith("/tmp/") and not re.search(d, re.sub(r"grep -c \. " + d, "", rest)):
            continue
        schleife = re.search(r"done\s*<\s*[\"']?" + d, rest)
        if not re.search(r"ssh-keygen -lf [\"']?" + d, rest) and \
                not (schleife and "ssh-keygen -lf" in rest[:schleife.start()]):
            fehler.append(f"{name}: ssh-keyscan nach {datei}, aber der Fingerabdruck wird danach nicht verglichen")
    return fehler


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
    zaehlen = '[ "$(grep -c . ~/.ssh/kh1)" = 1 ] || exit 1\nssh-keygen -lf ~/.ssh/kh1\n'
    faelle = [
        ("ssh-keyscan -t ed25519 \"$H\" 2>/dev/null > ~/.ssh/kh1\n" + zaehlen, 1),
        ("ssh-keyscan -t ed25519 \"$H\" 2>/dev/null | { grep -v '^#' || true; } > ~/.ssh/kh1\n" + zaehlen, 0),
        ("ssh-keyscan -t ed25519 \"$H\" 2>/dev/null | grep -v '^#' > ~/.ssh/kh1\n" + zaehlen, 0),
        # Ohne strenge Zaehlung (nur Fingerabdruck) ist der Filter nicht noetig.
        ("ssh-keyscan -t ed25519 \"$H\" 2>/dev/null > ~/.ssh/kh1\nssh-keygen -lf ~/.ssh/kh1\n", 0),
        # Gezaehlt wird eine Datei, in die nichts geschrieben wird.
        (zaehlen, 1),
        # Zwei Scans in dieselbe Datei, einer ohne Filter.
        ("ssh-keyscan a 2>/dev/null | grep -v '^#' > ~/.ssh/kh1\nssh-keyscan b > ~/.ssh/kh1\n" + zaehlen, 1),
        # Angriff: alle Typen gescannt, ein passender reicht -- ein fremder
        # RSA-Schluessel neben dem echten ed25519 kaeme durch.
        ("ssh-keyscan \"$H\" 2>/dev/null > ~/.ssh/kh\n"
         "ssh-keygen -lf ~/.ssh/kh | awk '{print $2}' | grep -qx \"$FP\"\n", 1),
        ("ssh-keyscan \"$H\" 2>/dev/null > ~/.ssh/known_hosts\n"
         "ssh-keygen -lf ~/.ssh/known_hosts | awk '{print $2}' | grep -qx \"$FP\" || exit 1\n", 1),
        # Auf ed25519 beschraenkt: in Ordnung.
        ("ssh-keyscan -t ed25519 \"$H\" 2>/dev/null > ~/.ssh/kh\n"
         "ssh-keygen -lf ~/.ssh/kh | awk '{print $2}' | grep -qx \"$FP\"\n", 0),
        # Alle Typen, aber nur die passende Zeile behalten (Vergleich mit =): in Ordnung.
        ("ssh-keyscan \"$H\" 2>/dev/null > ~/.ssh/alle\n"
         "while read -r z; do f=\"$(printf '%s\\n' \"$z\" | ssh-keygen -lf - | awk '{print $2}')\"; done < ~/.ssh/alle\n", 0),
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
        ("ssh-keyscan -t ed25519 \"$H\" 2>/dev/null > \"$RUNNER_TEMP/kh\"\nssh-keygen -lf \"$RUNNER_TEMP/kh\"\n", 0),
        ("ssh-keyscan \"$H\" 2>/dev/null > ~/.ssh/alle\nwhile read -r z; do ssh-keygen -lf - <<<\"$z\"; done < ~/.ssh/alle\n", 0),
        ("# ssh-keyscan $H > ~/.ssh/known_hosts\n", 0),
        ("ssh-keyscan \"$H\" 2>/dev/null > ~/.ssh/alle\nwhile read -r z; do echo \"$z\"; done < ~/.ssh/alle\n", 1),
        ("ssh-keyscan -t ed25519 \"$H\" > /tmp/kh\n[ \"$(grep -c . /tmp/kh)\" = 1 ]\n", 0),
        ("ssh-keyscan -t ed25519 \"$H\" > /tmp/kh\n[ \"$(grep -c . /tmp/kh)\" = 1 ]\ncp /tmp/kh ~/.ssh/known_hosts\n", 1),
    ]
    falsch = 0
    for i, (text, n) in enumerate(faelle):
        b = befunde("test.yml", text)
        if len(b) != n:
            falsch += 1
            print(f"Selbsttest {i}: erwartet {n} Befund(e), bekommen {b}")
    print("Selbsttest bestanden." if not falsch else f"Selbsttest: {falsch} Fehler.")
    return 1 if falsch else 0


def main():
    if sys.argv[1:] == ["--selbsttest"]:
        return selbsttest()
    fehler = []
    pfade = dateien()
    for pfad in pfade:
        fehler += befunde(pfad, open(pfad).read())
    for f in fehler:
        print(f"::error::{f}")
    print(f"keyscan-Pruefung: {len(fehler)} Verstoesse in {len(pfade)} Workflows und Skripten")
    return 1 if fehler else 0


if __name__ == "__main__":
    sys.exit(main())
