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

Vierte Regel (24.12.2026): Jede Datei, in die ssh-keyscan schreibt, wird danach
mit dem erwarteten Fingerabdruck verglichen, in genau einer dieser Formen
(WERT = "SHA256:..." oder eine Variable; hinter dem Befehl darf
`| awk '{print $2}'` stehen):
  [ "$(ssh-keygen -lf DATEI)" = WERT ] || { echo "..."; exit 1; }
  V="$(ssh-keygen -lf DATEI)", in der naechsten Zeile
     [ "$V" = WERT ] || { echo "..."; exit 1; }   oder
     if [ "$V" != WERT ]; then / echo "..." / exit 1 / fi
Statt der Klammer geht auch nur `exit 1`. WERT ist nicht V selbst. Zwischen
Scan und Vergleich stehen nur weitere Scans, Vergleiche, Zaehlungen und das
Ende einer Schleife, die es noch einmal versucht. Sonst waere die Datei schon
benutzt, bevor sie geprueft ist. Nach `[ ! -s DATEI ] || break` steht der
Vergleich erst hinter `done`; davor spraenge break an ihm vorbei. DATEI ist
nie known_hosts selbst: Dorthin kommt der Schluessel nach dem Vergleich, sonst
faende ihn dort ein spaeterer Schritt mit `if: always()`.

Der Scan steht direkt im `run: |` oder im Skript, hoechstens in einer Schleife
`for V in ...; do` oder einem `if [ ... ]; then`. In einer Klammer, einer Gruppe,
einer Funktion oder einer Leitung bricht `exit 1` nur diese ab. Aus demselben
Grund gibt es in einer Datei mit einem Scan kein `continue-on-error: true`, kein
`run: >` (YAML macht daraus eine Zeile), keine Klammer, Schleife oder Gruppe,
deren Ende mit `|`, `&` oder `;` weitergeht (ausser in ein ssh), und keine
zweite Shell hier (`bash -c`, `bash <<`).

Fuenfte Regel (24.12.2026): Ein Scan steht nur in einer dieser Formen da:
  ssh-keyscan ... [| grep -v '^#'] > DATEI [|| true]   am Anfang der Zeile
     (|| true: antwortet niemand, ist DATEI leer, und der Vergleich nennt den Grund)
  [ -n "$(ssh-keyscan ... [| grep -v '^#'])" ]  nur: antwortet jemand?
  { ssh-keyscan ...; echo "..."; } [| ...] > /tmp/DATEI
     Gegenprobe mit einem zweiten Schluessel; danach kommt /tmp nur noch in
     `grep -c . /tmp/DATEI` vor
Jede andere Form ist ein Verstoss, auch wenn sie in Ordnung waere (tee,
Variable, <<<, Schleife, Gruppe ueber mehrere Zeilen, Text in echo): Dort
saehe der Waechter nicht, wohin der Schluessel geht. Er liest Zeilen und
Einrueckungen, keine Shell, und faengt Versehen ab, keine Absicht; einen neuen
Workflow muss trotzdem jemand lesen.

Geprueft werden die Workflows und alles unter .github/, deploy/ und scripts/,
was eine Shell ausfuehrt.
"""
import glob
import os
import re
import sys
import tempfile

FILTER = "grep -v '^#'"
STRENG = re.compile(r"StrictHostKeyChecking[\s=]+[\"']?([^\s\"';,\\]*)", re.I)
OHNE_LISTE = re.compile(r"UserKnownHostsFile[\s=]+[\"']?/dev/null|KnownHostsCommand", re.I)
OHNE_FOLGE = re.compile(r"(?:- )?[\"']?continue-on-error[\"']? *: *(?!false\b)\S.*|(?:- )?[\"']?run[\"']? *: *>.*|"
                        r"(?:(?:if|!|sudo|timeout \d+) )*(?:ba|da|)sh(?: -\w+)* (?:-\w*c\b|<<).*|.*\(\) *\(.*")
# Das Ende eines Blocks, das weitergeht; Umlenkungen und Texte zaehlen nicht.
BLOCKENDE = re.compile(r"(?:[)}]|(?:done|fi|esac)\b)(?!.*\| *(?:timeout \d+ )?(?:ssh |\$SSH )[^|]*$).*[|&;].*")
UMLENKUNG = re.compile(r"\d?>&\d|&>+|\"[^\"]*\"|'[^']*'")
HUELLE = re.compile(r"(?:- )?run: \|-?|for \w+ in [\w .]+; do|if \[ [^|&;()]+ \]; then")
NUR_ANTWORT = re.compile(r"\[ -[nz] \"\$\(ssh-keyscan [^|;&<>()`{}]+(?:2>/dev/null)?(?: \| grep -v '\^#')?\)\" \]")
BEFEHL = r"ssh-keyscan [^|;&<>()`{}]+(?:2>/dev/null)?"
SIEB = r"(?: \| (?:grep -v '\^#'|\{ grep -v '\^#' \|\| true; \}))?"
ZIEL = r"(?<!\d) ?(?<!\d)> ?[\"']?([^\s\"';)|&<>]+)[\"']?"
SCAN = re.compile(r"((?:- )?run: )?" + BEFEHL + SIEB + ZIEL + r"(?: 2>&1)?(?: \|\| true)?")
GEGENPROBE = re.compile(r"\{ " + BEFEHL + r"; echo \"[^\"$`]*\"; \}" + SIEB + r" > (/tmp/[\w.-]+)")
PFAD = r"[\"']?([^\s\"')|]+)[\"']?"
WERT = r"[\"'](?:SHA256:[\w+/]+|\$(\w+)|\$\{(\w+)\})[\"']"
ENDE = r" \|\| (?:exit 1|\{ echo (?:\"[^\"`]*\"|'[^']*')(?: >&2)?; exit 1; \})"
LISTE = r"ssh-keygen -lf " + PFAD + r"(?: \| awk '\{print \$2\}')?"
ZAEHLUNG = re.compile(r"\[ \"\$\(grep -c \. " + PFAD + r"\)\" = 1 \]" + ENDE)
GLEICH = re.compile(r"\[ \"\$\(" + LISTE + r"\)\" = " + WERT + r" \]" + ENDE)
# c1-umzug.yml: Der alte Server durfte beim Starten schon weg sein. Dann bleibt
# known_hosts leer; sonst folgt der Vergleich.
UMZUG = ('if [ "$PHASE" = starten ] && [ "$ALT_DARF_FEHLEN" = ja ] && [ ! -s ~/.ssh/kh1 ]; then',
         'echo "ALT_WEG=ja" >> "$GITHUB_ENV"; : > ~/.ssh/known_hosts', "else")
NOCHMAL = re.compile(r"(\[ ! -s " + PFAD + r" \] \|\| break)|sleep \d+|done")
GEMERKT = re.compile(r"(\w+)=\"\$\(" + LISTE + r"\)\"")


def befunde(name, text):
    fehler = []
    zeilen = ["" if z.lstrip().startswith("#") else z for z in text.splitlines()]
    for nr, zeile in enumerate(zeilen, 1):
        if OHNE_LISTE.search(zeile) or any(w.lower() != "yes" for w in STRENG.findall(zeile)):
            fehler.append(f"{name}:{nr}: nimmt einen unbekannten Host-Schluessel an -- pinnen und StrictHostKeyChecking=yes")
    # Fortgesetzte Zeilen zusammen; Kommentare sind schon weg, denn ein "\" an
    # ihrem Ende setzt nichts fort.
    roh = [z.rstrip() for z in re.sub(r"\\\n\s*", " ", "\n".join(zeilen)).split("\n") if z.strip()]
    zeilen = [z.strip() for z in roh]
    ziele = set()
    if any(SCAN.fullmatch(z) for z in zeilen):
        fehler += [f"{name}: ein Abbruch haette hier keine Folge: {z[:80]}" for z in zeilen if ohne_folge(z)]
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
        elif scan.group(2) != "/dev/null":
            ziele.add(scan.group(2))
            grund = huelle(roh, i) or ungeprueft(zeilen[i + 1:], scan.group(2), z, UMZUG if name.endswith("/c1-umzug.yml") else ())
            if scan.group(1):
                grund = "steht in der Zeile von run:, YAML haengt die naechste an"
            elif os.path.basename(scan.group(2)).startswith("known_hosts"):
                grund = "erst vergleichen, dann nach known_hosts"
            if grund:
                fehler.append(f"{name}: ssh-keyscan nach {scan.group(2)}: {grund}")
    for z in zeilen:
        m = ZAEHLUNG.match(z)
        if m and m.group(1) not in ziele:
            fehler.append(f"{name}: {m.group(1)} wird gezaehlt, aber kein ssh-keyscan schreibt hinein")
    return fehler


def ohne_folge(z):
    return OHNE_FOLGE.fullmatch(z) or BLOCKENDE.fullmatch(z) and re.search(r"[|&;]", UMLENKUNG.sub("", z))


def huelle(roh, i):
    """Worin die Zeile steht, nach der Einrueckung; leer, wenn ein Abbruch dort den ganzen Schritt beendet."""
    tiefe = len(roh[i]) - len(roh[i].lstrip())
    for z in reversed(roh[:i]):
        if len(z) - len(z.lstrip()) < tiefe:
            tiefe = len(z) - len(z.lstrip())
            if not HUELLE.fullmatch(z.strip()):
                return f"steht in einem Block, dort bricht exit 1 womoeglich nur diesen ab: {z.strip()[:80]}"
            if "run:" in z:
                break
    return ""


def ungeprueft(danach, datei, scan, ausnahme):
    """Warum die Datei nicht als verglichen gilt; leer, wenn sie es ist."""
    in_schleife = False  # hinter "|| break" und vor "done"
    for i, z in enumerate(danach):
        zaehlung = ZAEHLUNG.fullmatch(z)
        if zaehlung and zaehlung.group(1) == datei and FILTER not in scan:
            return f"ohne {FILTER} -- OpenSSH 10 schreibt eine Kommentarzeile, die Zaehlung bricht ab"
        gleich, gemerkt, nochmal = GLEICH.fullmatch(z), GEMERKT.fullmatch(z), NOCHMAL.fullmatch(z)
        if gleich and gleich.group(1) == datei or \
                gemerkt and gemerkt.group(2) == datei and bricht_ab(danach[i + 1:], gemerkt.group(1)):
            return "der Vergleich steht vor dem Ende der Schleife, break springt an ihm vorbei" if in_schleife else ""
        if nochmal:
            in_schleife = bool(nochmal.group(1)) or in_schleife and z != "done"
        elif not (zaehlung or gleich or SCAN.fullmatch(z) or z in ausnahme):
            return f"vor dem Vergleich des Fingerabdrucks steht: {z[:80]}"
    return "der Fingerabdruck wird danach nicht verglichen"


def bricht_ab(danach, name):
    """Die naechsten Zeilen vergleichen die Variable und brechen bei Ungleichheit ab."""
    var = r"\[ \"\$(?:" + name + r"|\{" + name + r"\})\" "
    m = danach and re.fullmatch(var + "= " + WERT + r" \]" + ENDE, danach[0])
    if not m and len(danach) > 3 and re.fullmatch(r"echo \"[^\"`]*\"", danach[1]) and danach[2:4] == ["exit 1", "fi"]:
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
        # Zwei Scans in dieselbe Datei, einer ohne Filter.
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
        # Die Schleife: break springt an einem Vergleich vor done vorbei.
        (f"[ ! -s ~/.ssh/kh ] || break\n{gleich} || exit 1\ndone\n", 1),
        (f"[ ! -s ~/.ssh/kh ] || break\nsleep 5\n{merk}[ \"$F\" = \"$FP\" ] || exit 1\ndone\n", 1),
        (f"[ ! -s ~/.ssh/kh ] || break\nsleep 5\ndone\n{gleich} || exit 1\n", 0),
        (f"sleep 5; cp ~/.ssh/kh ~/.ssh/known_hosts\n{gleich} || exit 1\n", 1),
        # Die Ausnahme von c1-umzug.yml gilt nur dort (Dateiname unten).
        (f"else\n{gleich} || exit 1\n", 1),
        # Ein Abbruch ohne Folge.
        (f"{gleich} || exit 1\n) || true\n", 1),
        (f"{gleich} || exit 1\ncontinue-on-error: true\n", 1),
        (f"{gleich} || exit 1\ncontinue-on-error: false\n", 0),
        # Ohne die Kommentarzeilen zaehlt nur, was selbst gezaehlt wird.
        ("ssh-keyscan -t ed25519 \"$B\" | grep -v '^#' > ~/.ssh/kb\n[ \"$(grep -c . ~/.ssh/kb)\" = 1 ] || exit 1\n"
         f"{gleich} || exit 1\n{gleich.replace('/kh', '/kb')} || exit 1\n", 0),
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
        # In der Zeile von run: haengt YAML den Vergleich an den Scan an.
        ("- run: " + scan + f"    {gleich} || exit 1\n", 1),
        ("- run: ssh-keyscan \"$H\" > /dev/null\n", 0),
        # Die Meldung in einfachen Anfuehrungszeichen oder auf stderr.
        (scan + f"{gleich} || {{ echo 'passt nicht' >&2; exit 1; }}\n", 0),
        (scan + f"{gleich} || {{ echo \"passt nicht\" >&2; exit 1; }}\n", 0),
        (scan + f"{gleich} || {{ echo 'passt nicht'; }}\n", 1),
        ("- run: >\n  " + scan + f"  {gleich} || exit 1\n", 2),
        ("- run: |\n  " + scan + f"  {gleich} || exit 1\n", 0),
        # Ein nackter Scan schreibt dorthin, wo exec die Ausgabe hinlenkt.
        ("exec > ~/.ssh/known_hosts\nssh-keyscan -t ed25519 \"$H\" 2>/dev/null\n", 1),
        ("ssh-keyscan -t ed25519 \"$H\" 2> /dev/null\n", 1),
        ("printf 'KnownHostsCommand /bin/x\\n' >> ~/.ssh/config\n", 1),
    ]
    # Ein Block, in dem der Abbruch nicht den Schritt beendet: eingerueckt sieht
    # der Waechter es an der Huelle, sonst am Anfang oder Ende des Blocks.
    innen = scan + f"{gleich} || exit 1\n"
    tief = "".join("  " + z + "\n" for z in innen.splitlines())
    for anfang, schluss in (("{", "} 2>&1 | tee log"), ("(", ") &"), ("(", ")"), ("if (", "); then echo ok; fi"), ("(", "); true"),
                            ("echo a | while read -r z; do", "done || true"), ("while read -r z; do", "done | tee log"), ("while true; do", "done"),
                            ("bash <<'X' || true", "X"), ("bash -c '", "' || true"), ("sudo bash -ec '", "'"),
                            ("f() (", ")"), ("f() {", "}"), ("if ! f; then", "fi"), ("case $x in", "esac"), ("K=$(", ")")):
        faelle.append((f"run: |\n  {anfang}\n" + "".join("  " + z + "\n" for z in tief.splitlines()) + f"  {schluss}\n",
                       lambda n: n >= 1))
    for anfang, schluss in (("{", "} 2>&1 | tee log"), ("(", ") &"), ("(", "); true"), ("x | while read -r z; do", "done || true"),
                            ("bash <<'X' || true", "X"), ("sh -c '", "' || true"), ("f() (", ")"), ("if true; then", "fi || true")):
        faelle.append((f"{anfang}\n{innen}{schluss}\n", 1))
    for anfang, schluss in (("for _ in 1 2 3; do", "done"), ('if [ "$PHASE" != inventar ]; then', "fi")):
        faelle.append((f"- run: |\n  {anfang}\n" + "".join("  " + z + "\n" for z in tief.splitlines()) + f"  {schluss}\n", 0))
    faelle += [
        # Die Klammer steht weiter aussen.
        ("run: |\n  (\n    for _ in 1 2; do\n" + "".join("    " + z + "\n" for z in tief.splitlines()) + "    done\n  )\n", 1),
        # Was danach kommt und nichts mit dem Scan zu tun hat.
        (innen + "{ echo a; cat x; } | timeout 1500 $SSH 'bash -s'\n{\n  echo a\n} | ssh -o BatchMode=yes root@$H 'bash -s'\n", 0),
        (innen + "{\n  echo \"a; b\"\n} >> \"$GITHUB_OUTPUT\" 2>&1\ndocker exec x sh -c 'a || b'\n", 0),
        (innen + "{\n  echo a\n} | tee x | ssh root@$H 'bash -s' || true\n", 1),
        # YAML kennt dieselben Schluessel mit Anfuehrungszeichen und Leerzeichen.
        (innen + "\"continue-on-error\": true\n", 1),
        (innen + "'continue-on-error' : ${{ inputs.x }}\n", 1),
        ("run : >\n" + innen, 1),
        ("- \"run\": >-\n" + innen, 1),
    ]
    falsch = 0
    for i, (text, n) in enumerate(faelle):
        b = befunde("test.yml", text)
        if not (n(len(b)) if callable(n) else len(b) == n):
            falsch += 1
            print(f"Selbsttest {i}: erwartet {'mindestens 1' if callable(n) else n} Befund(e), bekommen {b}\n{text}")
    umzug = scan + "\n".join(UMZUG) + f"\n{gleich} || exit 1\n"
    for name, n in ((".github/workflows/c1-umzug.yml", 0), (".github/workflows/x-c1-umzug.yml", 1), ("test.yml", 1)):
        if len(befunde(name, umzug)) != n:
            falsch += 1
            print(f"Selbsttest: {name}: die Ausnahme fuer c1-umzug.yml gilt an der falschen Stelle")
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
        finally:
            os.chdir(hier)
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
