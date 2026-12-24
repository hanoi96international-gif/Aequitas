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
gesucht (`ssh-keygen -lf DATEI | ... grep -qx`), muss der Scan in DATEI auf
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

Vierte Regel (24.12.2026): Jede Datei, in die ssh-keyscan schreibt, wird danach
mit dem erwarteten Fingerabdruck verglichen, in genau einer dieser Formen
(WERT = "SHA256:..." oder eine Variable; hinter dem Befehl darf
`| awk '{print $2}'` stehen):
  [ "$(ssh-keygen -lf DATEI)" = WERT ] || { echo "..."; exit 1; }
  ssh-keygen -lf DATEI | grep -qx WERT || { echo "..."; exit 1; }
  V="$(ssh-keygen -lf DATEI)", in der naechsten Zeile
     [ "$V" = WERT ] || { echo "..."; exit 1; }   oder
     if [ "$V" != WERT ]; then / echo "..." / exit 1 / fi
Statt der Klammer geht auch nur `exit 1`. Zwischen Scan und Vergleich stehen
nur weitere Scans, Vergleiche, Zaehlungen und das Ende einer Schleife, die es
noch einmal versucht. Sonst waere die Datei schon benutzt, bevor sie geprueft
ist.

Fuenfte Regel (24.12.2026): Ein Scan steht nur in einer dieser Formen da:
  ssh-keyscan ... [| grep -v '^#'] > DATEI      am Anfang der Zeile
  [ -n "$(ssh-keyscan ... [| grep -v '^#'])" ]  nur: antwortet jemand?
  { ssh-keyscan ...; echo "..."; } [| ...] > /tmp/DATEI
     Gegenprobe mit einem zweiten Schluessel; danach kommt /tmp nur noch in
     `grep -c . /tmp/DATEI` vor
Jede andere Form ist ein Verstoss, auch wenn sie in Ordnung waere (tee,
Variable, <<<, Schleife, Gruppe ueber mehrere Zeilen, Text in echo): Dort
saehe der Waechter nicht, wohin der Schluessel geht. Er faengt Versehen ab;
einen neuen Workflow muss trotzdem jemand lesen.

Geprueft werden die Workflows und alles unter .github/, deploy/ und scripts/,
was eine Shell ausfuehrt.
"""
import glob
import os
import re
import sys

FILTER = "grep -v '^#'"
STRENG = re.compile(r"StrictHostKeyChecking[\s=]+[\"']?([^\s\"';,\\]*)", re.I)
OHNE_LISTE = re.compile(r"UserKnownHostsFile[\s=]+[\"']?/dev/null", re.I)
NUR_ANTWORT = re.compile(r"\[ -[nz] \"\$\(ssh-keyscan [^|;&<>()`{}]+(?:2>/dev/null)?(?: \| grep -v '\^#')?\)\" \]")
BEFEHL = r"ssh-keyscan [^|;&<>()`{}]+(?:2>/dev/null)?"
SIEB = r"(?: \| (?:grep -v '\^#'|\{ grep -v '\^#' \|\| true; \}))?"
ZIEL = r" ?> ?[\"']?([^\s\"';)|&<>]+)[\"']?"
SCAN = re.compile(r"(?:- )?(?:run: )?" + BEFEHL + SIEB + ZIEL + r"(?: 2>&1)?")
GEGENPROBE = re.compile(r"\{ " + BEFEHL + r"; echo \"[^\"$`]*\"; \}" + SIEB + r" > (/tmp/[\w.-]+)")
PFAD = r"[\"']?([^\s\"')|]+)[\"']?"
WERT = r"[\"'](?:SHA256:[\w+/]+|\$\w+|\$\{\w+\})[\"']"
ENDE = r" \|\| (?:exit 1|\{ echo \"[^\"`]*\"; exit 1; \})"
LISTE = r"ssh-keygen -lf " + PFAD + r"(?: \| awk '\{print \$2\}')?"
ZAEHLUNG = re.compile(r"\[ \"\$\(grep -c \. " + PFAD + r"\)\" = 1 \]" + ENDE)
GLEICH = re.compile(r"\[ \"\$\(" + LISTE + r"\)\" = " + WERT + r" \]" + ENDE)
GESUCHT = re.compile(LISTE + r" \| grep -qx " + WERT + ENDE)
# c1-umzug.yml: Der alte Server durfte beim Starten schon weg sein. Dann bleibt
# known_hosts leer; sonst folgt der Vergleich.
UMZUG = ('if [ "$PHASE" = starten ] && [ "$ALT_DARF_FEHLEN" = ja ] && [ ! -s ~/.ssh/kh1 ]; then',
         'echo "ALT_WEG=ja" >> "$GITHUB_ENV"; : > ~/.ssh/known_hosts', "else")
NOCHMAL = re.compile(r"\[ ! -s " + PFAD + r" \] \|\| break|sleep \d+|done")
GEMERKT = re.compile(r"(\w+)=\"\$\(" + LISTE + r"\)\"")


def befunde(name, text):
    fehler = []
    zeilen = ["" if z.lstrip().startswith("#") else z for z in text.splitlines()]
    for nr, zeile in enumerate(zeilen, 1):
        if OHNE_LISTE.search(zeile) or any(w.lower() != "yes" for w in STRENG.findall(zeile)):
            fehler.append(f"{name}:{nr}: nimmt einen unbekannten Host-Schluessel an -- pinnen und StrictHostKeyChecking=yes")
    # Fortgesetzte Zeilen zusammen; Kommentare sind schon weg, denn ein "\" an
    # ihrem Ende setzt nichts fort.
    zeilen = [z.strip() for z in re.sub(r"\\\n\s*", " ", "\n".join(zeilen)).split("\n")]
    zeilen = [z for z in zeilen if z]
    ziele = set()
    for i, z in enumerate(zeilen):
        if not re.search(r"ssh-keyscan(?![\w.-])", NUR_ANTWORT.sub("", z)):
            continue
        probe = GEGENPROBE.fullmatch(z)
        if probe:
            rest = "\n".join(zeilen[i + 1:]).replace(f"grep -c . {probe.group(1)})", "")
            if "/tmp" in rest:
                fehler.append(f"{name}: die Gegenprobe {probe.group(1)} wird nicht nur gezaehlt")
            continue
        scan = SCAN.fullmatch(z)
        if not scan:
            fehler.append(f"{name}: ssh-keyscan in unbekannter Form -- in eine Datei schreiben und den Fingerabdruck vergleichen: {z[:80]}")
        elif scan.group(1) != "/dev/null":
            ziele.add(scan.group(1))
            grund = ungeprueft(zeilen[i + 1:], scan.group(1), z)
            if grund:
                fehler.append(f"{name}: ssh-keyscan nach {scan.group(1)}: {grund}")
    for z in zeilen:
        m = ZAEHLUNG.match(z)
        if m and m.group(1) not in ziele:
            fehler.append(f"{name}: {m.group(1)} wird gezaehlt, aber kein ssh-keyscan schreibt hinein")
    return fehler


def ungeprueft(danach, datei, scan):
    """Warum die Datei nicht als verglichen gilt; leer, wenn sie es ist."""
    for i, z in enumerate(danach):
        zaehlung = ZAEHLUNG.fullmatch(z)
        if zaehlung and zaehlung.group(1) == datei and FILTER not in scan:
            return f"ohne {FILTER} -- OpenSSH 10 schreibt eine Kommentarzeile, die Zaehlung bricht ab"
        gesucht, gleich, gemerkt = GESUCHT.fullmatch(z), GLEICH.fullmatch(z), GEMERKT.fullmatch(z)
        if gesucht and gesucht.group(1) == datei:
            return "" if "-t ed25519 " in scan else (
                "Fingerabdruck wird unter allen Schluesseltypen gesucht -- "
                "ssh-keyscan -t ed25519 verwenden, sonst landen ungepruefte Typen in known_hosts")
        if gleich and gleich.group(1) == datei:
            return ""
        if gemerkt and gemerkt.group(2) == datei and bricht_ab(danach[i + 1:], gemerkt.group(1)):
            return ""
        if not (zaehlung or gesucht or gleich or SCAN.fullmatch(z) or NOCHMAL.fullmatch(z) or z in UMZUG):
            return f"vor dem Vergleich des Fingerabdrucks steht: {z[:80]}"
    return "der Fingerabdruck wird danach nicht verglichen"


def bricht_ab(danach, name):
    """Die naechsten Zeilen vergleichen die Variable und brechen bei Ungleichheit ab."""
    var = r"\[ \"\$(?:" + name + r"|\{" + name + r"\})\" "
    if danach and re.fullmatch(var + "= " + WERT + r" \]" + ENDE, danach[0]):
        return True
    return bool(len(danach) > 3 and re.fullmatch("if " + var + "!= " + WERT + r" \]; then", danach[0])
                and re.fullmatch(r"echo \"[^\"`]*\"", danach[1]) and danach[2:4] == ["exit 1", "fi"])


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
        # Zwei Scans in dieselbe Datei, einer ohne Filter.
        ("ssh-keyscan a 2>/dev/null | grep -v '^#' > ~/.ssh/kh1\nssh-keyscan b > ~/.ssh/kh1\n" + zaehlen, 1),
        # Angriff: alle Typen gescannt, ein passender reicht -- ein fremder
        # RSA-Schluessel neben dem echten ed25519 kaeme durch.
        ("ssh-keyscan \"$H\" 2>/dev/null > ~/.ssh/kh\n"
         "ssh-keygen -lf ~/.ssh/kh | awk '{print $2}' | grep -qx \"$FP\" || exit 1\n", 1),
        ("ssh-keyscan \"$H\" 2>/dev/null > ~/.ssh/known_hosts\n"
         "ssh-keygen -lf ~/.ssh/known_hosts | awk '{print $2}' | grep -qx \"$FP\" || exit 1\n", 1),
        # Auf ed25519 beschraenkt: in Ordnung.
        ("ssh-keyscan -t ed25519 \"$H\" 2>/dev/null > ~/.ssh/kh\n"
         "ssh-keygen -lf ~/.ssh/kh | awk '{print $2}' | grep -qx \"$FP\" || { echo \"falsch\"; exit 1; }\n", 0),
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
        (f"{lf} | grep -qx 'SHA256:abc+/1' || exit 1\n", 0),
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
