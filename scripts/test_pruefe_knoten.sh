#!/usr/bin/env bash
# Gut- und Missbrauchsfaelle fuer deploy/pruefe-knoten.sh, ohne Netz: eine
# Attrappe fuer curl antwortet aus Dateien, sleep wartet nicht.
#   - ohne zweites Argument wie bisher: Antwort 200 und steigende Hoehe,
#     git_commit zaehlt nicht (Aufrufer ohne Deploy, nach einer Ruecknahme);
#   - mit dem erwarteten Commit (nach einem Deploy) muss git_commit dessen
#     Anfang sein; ein anderer, unbekannter oder fehlender Stand ist rot,
#     ebenso ein erwarteter Commit, der kein voller Commit ist.
set -euo pipefail
cd "$(dirname "$0")/.."
QUELLE="$PWD/deploy/pruefe-knoten.sh"
T="$(mktemp -d)"; trap 'rm -rf "$T"' EXIT
mkdir -p "$T/bin"
export ZUSTAND="$T"
# curl: Gesundheit mit dem Code aus $T/code; /api/status mit git_commit aus
# $T/commit (fehlt die Datei: kein Feld) und einer Hoehe, die je Abruf um
# $T/schritt steigt.
cat > "$T/bin/curl" <<'SH'
#!/usr/bin/env bash
for a in "$@"; do u="$a"; done
case "$u" in
  */api/health/combined) cat "$ZUSTAND/code";;
  */api/status)
    h=$(( $(cat "$ZUSTAND/hoehe") + $(cat "$ZUSTAND/schritt") )); echo "$h" > "$ZUSTAND/hoehe"
    if [ -f "$ZUSTAND/commit" ]; then printf '{"git_commit":"%s","height":%s}' "$(cat "$ZUSTAND/commit")" "$h"
    else printf '{"height":%s,"stand_veraltet":true}' "$h"; fi;;
  *) exit 7;;
esac
SH
printf '#!/usr/bin/env bash\nexit 0\n' > "$T/bin/sleep"
chmod +x "$T/bin/"*
export PATH="$T/bin:$PATH"
SOLL=0123456789abcdef0123456789abcdef01234567
FEHLER=0
# fall NAME ERWARTET(0|1) CODE SCHRITT COMMIT|- ARG...
fall() {
  local name="$1" soll="$2"; echo "$3" > "$T/code"; echo 100 > "$T/hoehe"; echo "$4" > "$T/schritt"
  if [ "$5" = - ]; then rm -f "$T/commit"; else printf '%s' "$5" > "$T/commit"; fi
  shift 5
  if bash "$QUELLE" "$@" > "$T/aus" 2>&1; then ist=0; else ist=1; fi
  if [ "$ist" = "$soll" ]; then echo "ok   $name ($ist)"; else echo "FEHL $name: $ist, erwartet $soll"; cat "$T/aus"; FEHLER=1; fi
}
U=http://knoten.invalid:8080
fall "ohne Commit: wie bisher"            0 200 1 unknown    "$U"
fall "ohne Commit: kein git_commit"       0 200 1 -          "$U"
fall "ohne Commit: Hoehe steht"           1 200 0 unknown    "$U"
fall "ohne Commit: keine 200"             1 503 1 unknown    "$U"
fall "Commit passt (7 Zeichen)"           0 200 1 "${SOLL:0:7}" "$U" "$SOLL"
fall "Commit passt (8 Zeichen)"           0 200 1 "${SOLL:0:8}" "$U" "$SOLL"
fall "Commit passt, Hoehe steht"          1 200 0 "${SOLL:0:7}" "$U" "$SOLL"
fall "anderer Commit"                     1 200 1 abcdef0    "$U" "$SOLL"
fall "Anfang stimmt nicht ganz"           1 200 1 "${SOLL:0:6}9" "$U" "$SOLL"
fall "zu kurz (6 Zeichen)"                1 200 1 "${SOLL:0:6}" "$U" "$SOLL"
fall "ganzer Commit (40 Zeichen)"         1 200 1 "$SOLL"    "$U" "$SOLL"
fall "unknown"                            1 200 1 unknown    "$U" "$SOLL"
fall "leer"                               1 200 1 ""         "$U" "$SOLL"
fall "kein git_commit"                    1 200 1 -          "$U" "$SOLL"
fall "Commit mit -dirty"                  1 200 1 "${SOLL:0:7}-dirty" "$U" "$SOLL"
fall "erwarteter Commit kurz"             1 200 1 "${SOLL:0:7}" "$U" "${SOLL:0:7}"
fall "erwarteter Commit gross"            1 200 1 "${SOLL:0:7}" "$U" "${SOLL^^}"
fall "erwarteter Commit ist ein Name"     1 200 1 "${SOLL:0:7}" "$U" "origin/main"
exit "$FEHLER"
