#!/usr/bin/env bash
# Gut- und Missbrauchsfaelle fuer deploy/deploy-c1.sh: Es baut genau den
# Commit SOLL, nur wenn er auf main liegt und der laufende Stand nicht neuer
# ist; die Ausnahme beim Start von Hand gilt nur mit dem Kopf von main.
# Ohne Netz und ohne Docker: Attrappen fuer docker, curl und sleep, ein
# Arbeitsbaum mit eigenem origin. Das Skript laeuft wie in deploy-c1.yml ueber
# .github/neustart/fern.sh (ssh-Ersatz wie in scripts/test_neustart_fern.sh).
set -euo pipefail
cd "$(dirname "$0")/.."
QUELLE="$PWD"
T="$(mktemp -d)"; trap 'rm -rf "$T"' EXIT
export ZUSTAND="$T/zustand" AEQUITAS_WURZEL="$T/Aequitas"
mkdir -p "$T/bin" "$ZUSTAND"
# Unabhaengig von der git-Einstellung der Maschine (Signieren, push.negotiate).
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
export GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@t.invalid GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@t.invalid
unset SOLL OHNE_RUECKSCHRITT_SCHUTZ DEPLOY_LAUF

cat > "$T/bin/ssh" <<'SH'
#!/usr/bin/env bash
[ ! -f "$ZUSTAND/kein-ssh" ] || { echo "ssh: connect to host: Connection timed out" >&2; exit 255; }
eval "${@: -1}"
SH
# docker: der Container (Image, laeuft?) steht in $ZUSTAND, jeder Aufruf in
# $ZUSTAND/aufrufe, Bau und Start in $ZUSTAND/bau.
cat > "$T/bin/docker" <<'SH'
#!/usr/bin/env bash
echo "docker $*" >> "$ZUSTAND/aufrufe"
case "$*" in
  "inspect aequitas-node --format {{.Image}}")
    [ -f "$ZUSTAND/image" ] || exit 1; cat "$ZUSTAND/image";;
  "inspect aequitas-node --format {{.State.Running}}")
    [ -f "$ZUSTAND/image" ] || exit 1; cat "$ZUSTAND/laeuft";;
  "inspect aequitas-node --format "*Config.Env*) echo "ANNAHME_ROLLE=annehmend";;
  "compose build -q node") echo "BAU $GIT_COMMIT $(git -C "$AEQUITAS_WURZEL" rev-parse HEAD)" >> "$ZUSTAND/bau";;
  "compose up -d node") echo "START $GIT_COMMIT" >> "$ZUSTAND/bau";;
esac
exit 0
SH
# curl: /api/status aus $ZUSTAND/status (fehlt die Datei: keine Verbindung).
cat > "$T/bin/curl" <<'SH'
#!/usr/bin/env bash
for a in "$@"; do u="$a"; done
case "$u" in
  */api/status) [ -f "$ZUSTAND/status" ] || exit 7; cat "$ZUSTAND/status";;
  */api/health/combined) echo '{"nimmt_an": true}';;
  *) exit 7;;
esac
SH
printf '#!/usr/bin/env bash\nexit 0\n' > "$T/bin/sleep"
chmod +x "$T/bin/"*
export PATH="$T/bin:$PATH" SSH="$T/bin/ssh"

# origin mit main A-B-C und einem Zweig fremd (B-X), der nicht auf main liegt.
git init -q --bare -b main "$T/origin.git"
git clone -q "$T/origin.git" "$T/bau" 2>/dev/null
mkdir -p "$T/bau/deploy/validator"
printf '#!/usr/bin/env bash\nexit 0\n' > "$T/bau/deploy/quanten-c1-messverzeichnis.sh"
echo 'services: {}' > "$T/bau/deploy/validator/docker-compose.yml"
for n in A B C; do echo "$n" > "$T/bau/stand"; git -C "$T/bau" add -A; git -C "$T/bau" commit -qm "$n"; done
git -C "$T/bau" push -q origin main
A=$(git -C "$T/bau" rev-parse HEAD~2); B=$(git -C "$T/bau" rev-parse HEAD~1); C=$(git -C "$T/bau" rev-parse HEAD)
git -C "$T/bau" checkout -q -b fremd "$B"; echo X > "$T/bau/stand"; git -C "$T/bau" commit -qam X
git -C "$T/bau" push -q origin fremd; X=$(git -C "$T/bau" rev-parse HEAD)
git clone -q "$T/origin.git" "$AEQUITAS_WURZEL"
ENVF="$AEQUITAS_WURZEL/deploy/validator/.env"

FEHLER=0
# zustand HEAD KNOTEN [STATUS]: Arbeitsbaum auf HEAD; KNOTEN laeuft|steht|keiner;
# STATUS ist die Antwort von /api/status (fehlt sie: keine Verbindung).
zustand() {
  git -C "$AEQUITAS_WURZEL" reset -q --hard "$1"
  rm -f "$ZUSTAND/image" "$ZUSTAND/laeuft" "$ZUSTAND/status"
  : > "$ZUSTAND/bau"; : > "$ZUSTAND/aufrufe"
  echo 'ANNAHME_ROLLE=annehmend' > "$ENVF"
  case "$2" in
    laeuft) echo sha256:lauf > "$ZUSTAND/image"; echo true > "$ZUSTAND/laeuft";;
    steht) echo sha256:lauf > "$ZUSTAND/image"; echo false > "$ZUSTAND/laeuft";;
  esac
  if [ $# -ge 3 ]; then printf '%s' "$3" > "$ZUSTAND/status"; fi
}
st() { printf '{"chain_id":"aequitas-1","git_commit":"%s","height":7}' "$1"; }
# fall NAME UMGEBUNG ERWARTET: ERWARTET ist "baut COMMIT" oder "abbruch TEXT".
fall() {
  local vorher; vorher=$(git -C "$AEQUITAS_WURZEL" rev-parse HEAD)
  if bash "$QUELLE/.github/neustart/fern.sh" host.invalid "$2" "$QUELLE/deploy/deploy-c1.sh" > "$T/aus" 2>&1; then rc=0; else rc=1; fi
  local art="${3%% *}" wert="${3#* }" ok=1
  if [ "$art" = baut ]; then
    [ "$rc" = 0 ] || ok=0
    grep -qx "BAU ${wert:0:7} $wert" "$ZUSTAND/bau" || ok=0
    grep -qx "START ${wert:0:7}" "$ZUSTAND/bau" || ok=0
    [ "$(git -C "$AEQUITAS_WURZEL" rev-parse HEAD)" = "$wert" ] || ok=0
  else
    [ "$rc" = 1 ] || ok=0
    [ ! -s "$ZUSTAND/bau" ] || ok=0
    [ "$(git -C "$AEQUITAS_WURZEL" rev-parse HEAD)" = "$vorher" ] || ok=0
    grep -qF "$wert" "$T/aus" || ok=0
  fi
  if [ "$ok" = 1 ]; then echo "ok   $1"; else echo "FEHL $1 (rc=$rc, erwartet $3)"; cat "$T/aus"; cat "$ZUSTAND/bau"; FEHLER=1; fi
}

# Gutfaelle
zustand "$B" laeuft "$(st "${B:0:7}")";  fall "neuerer Commit"               "SOLL=$C" "baut $C"
# Der Kern des Fehlers vom 07.12. und 11.12.: main ist weiter als SOLL.
zustand "$A" laeuft "$(st "${A:0:7}")";  fall "SOLL hinter dem Kopf von main" "SOLL=$B" "baut $B"
zustand "$C" laeuft "$(st "${C:0:7}")";  fall "derselbe Commit noch einmal"  "SOLL=$C OHNE_RUECKSCHRITT_SCHUTZ=nein" "baut $C"
zustand "$B" laeuft "$(st "${B:0:8}")";  fall "Knoten meldet acht Zeichen"   "SOLL=$C" "baut $C"
zustand "$B" laeuft "$(printf '{"git_commit": "%s"}' "${B:0:7}")"; fall "JSON mit Leerzeichen" "SOLL=$C" "baut $C"
zustand "$B" keiner;                     fall "kein Knoten: HEAD zaehlt"     "SOLL=$C" "baut $C"
zustand "$B" steht "$(st "${C:0:7}")";   fall "Knoten steht: HEAD zaehlt"    "SOLL=$C" "baut $C"
zustand "$B" laeuft "$(st unknown)";     fall "Ausnahme mit dem Kopf von main" "SOLL=$C OHNE_RUECKSCHRITT_SCHUTZ=ja" "baut $C"
grep -q "AUSNAHME (Start von Hand): ohne Schutz gegen Rueckschritt. Laufender Stand: unknown" "$T/aus" \
  || { echo "FEHL Ausnahme steht nicht mit dem laufenden Stand im Log"; FEHLER=1; }

# SOLL fehlt oder ist falsch geformt
zustand "$B" laeuft "$(st "${B:0:7}")";  fall "SOLL fehlt"              ""                 "abbruch SOLL fehlt oder ist kein voller Commit"
zustand "$B" laeuft "$(st "${B:0:7}")";  fall "SOLL leer"               "SOLL="            "abbruch SOLL fehlt oder ist kein voller Commit"
zustand "$B" laeuft "$(st "${B:0:7}")";  fall "SOLL kurz"               "SOLL=${C:0:7}"    "abbruch SOLL fehlt oder ist kein voller Commit"
zustand "$B" laeuft "$(st "${B:0:7}")";  fall "SOLL gross"              "SOLL=${C^^}"      "abbruch SOLL fehlt oder ist kein voller Commit"
zustand "$B" laeuft "$(st "${B:0:7}")";  fall "SOLL 41 Zeichen"         "SOLL=${C}0"       "abbruch SOLL fehlt oder ist kein voller Commit"
zustand "$B" laeuft "$(st "${B:0:7}")";  fall "SOLL ist ein Name"       "SOLL=origin/main" "abbruch SOLL fehlt oder ist kein voller Commit"
zustand "$B" laeuft "$(st "${B:0:7}")";  fall "SOLL mit Zeilenumbruch"  "SOLL=\$'$C\n'"    "abbruch SOLL fehlt oder ist kein voller Commit"
# SOLL nicht auf main
zustand "$B" laeuft "$(st "${B:0:7}")";  fall "SOLL unbekannt"          "SOLL=$(printf '%040d' 7)" "abbruch ist auf C1 auch nach dem Holen von main unbekannt"
zustand "$B" laeuft "$(st "${B:0:7}")";  fall "SOLL auf anderem Zweig"  "SOLL=$X"          "abbruch liegt nicht auf main"
# Rueckschritt
zustand "$B" laeuft "$(st "${C:0:7}")";  fall "aelter als der laufende Stand" "SOLL=$B" "abbruch Rueckschritt: C1 laeuft mit ${C:0:7}"
zustand "$C" keiner;                     fall "aelter als HEAD ohne Knoten"   "SOLL=$A" "abbruch Rueckschritt: C1 laeuft mit ${C:0:7}"
# Die Ruecknahme merkt sich das laufende Image vor jeder Pruefung.
grep -q "^docker tag sha256:lauf aequitas-node:vorher" "$ZUSTAND/aufrufe" \
  && { echo "FEHL ohne Container trotzdem :vorher gesetzt"; FEHLER=1; }
zustand "$B" laeuft "$(st "${C:0:7}")";  fall "Rueckschritt, :vorher ist das laufende Image" "SOLL=$B" "abbruch Rueckschritt"
grep -q "^docker tag sha256:lauf aequitas-node:vorher$" "$ZUSTAND/aufrufe" \
  || { echo "FEHL :vorher nicht vor den Pruefungen auf das laufende Image gesetzt"; FEHLER=1; }
# Laufender Stand unbekannt
zustand "$B" laeuft "$(st unknown)";     fall "Stand unknown"           "SOLL=$C" "abbruch laufender Stand unknown (git_commit aus /api/status)"
zustand "$B" laeuft '{"height":7,"stand_veraltet":true}'; fall "Stand fehlt (Knoten beschaeftigt)" "SOLL=$C" "abbruch laufender Stand unbekannt"
zustand "$B" laeuft;                     fall "Knoten antwortet nicht"  "SOLL=$C" "abbruch laufender Stand unbekannt"
zustand "$B" laeuft "$(printf '{"a":{"git_commit":"%s"},"git_commit":"%s"}' "${A:0:7}" "${B:0:7}")"
fall "zwei git_commit"                   "SOLL=$C" "abbruch laufender Stand unbekannt"
zustand "$B" laeuft "$(st HEAD)";        fall "Stand ist ein Name (HEAD)"        "SOLL=$C" "abbruch laufender Stand HEAD"
zustand "$B" laeuft "$(st origin/main)"; fall "Stand ist ein Name (origin/main)" "SOLL=$C" "abbruch laufender Stand originmain"
zustand "$B" laeuft "$(st "${B:0:6}")";  fall "Stand mit sechs Zeichen"          "SOLL=$C" "abbruch laufender Stand ${B:0:6}"
zustand "$B" laeuft "$(st "${X:0:7}")";  fall "Stand nicht auf main"             "SOLL=$C" "abbruch laufender Stand ${X:0:7}"
zustand "$B" laeuft "$(st '::error::x')"; fall "Stand mit Steuertext"            "SOLL=$C" "abbruch laufender Stand errorx"
git -C "$AEQUITAS_WURZEL" checkout -q --detach "$X"; rm -f "$ZUSTAND/image" "$ZUSTAND/laeuft" "$ZUSTAND/status"; : > "$ZUSTAND/bau"
fall "kein Knoten, HEAD nicht auf main"  "SOLL=$C" "abbruch laufender Stand ${X:0:40}"
git -C "$AEQUITAS_WURZEL" checkout -q main
# Ausnahme nur mit dem Kopf von main und nur mit genau "ja"
zustand "$B" laeuft "$(st unknown)";     fall "Ausnahme, SOLL nicht der Kopf" "SOLL=$B OHNE_RUECKSCHRITT_SCHUTZ=ja" "abbruch nur mit dem Kopf von main"
zustand "$B" laeuft "$(st "${C:0:7}")";  fall "Ausnahme fuer einen Rueckschritt" "SOLL=$B OHNE_RUECKSCHRITT_SCHUTZ=ja" "abbruch nur mit dem Kopf von main"
for w in JA 1 true " ja"; do
  zustand "$B" laeuft "$(st unknown)";   fall "Ausnahme '$w' gilt nicht"   "SOLL=$C OHNE_RUECKSCHRITT_SCHUTZ='$w'" "abbruch laufender Stand unknown"
done
# Rolle fehlt (schon vorher)
zustand "$B" laeuft "$(st "${B:0:7}")"; echo 'ANNAHME_ROLLE=folgend' > "$ENVF"
fall "Rolle fehlt"                        "SOLL=$C" "abbruch ANNAHME_ROLLE=annehmend fehlt"

# Ruecknahme (deploy/rueckrollen-c1.sh): nur auf ein :vorher aus diesem Lauf.
# zurueck NAME UMGEBUNG ERWARTET: ERWARTET ist "startet" oder "abbruch TEXT".
MARKE="$AEQUITAS_WURZEL-vorher-lauf"
zurueck() {
  : > "$ZUSTAND/aufrufe"
  if bash "$QUELLE/.github/neustart/fern.sh" host.invalid "$2" "$QUELLE/deploy/rueckrollen-c1.sh" > "$T/aus" 2>&1; then rc=0; else rc=1; fi
  local ok=1
  if [ "$3" = startet ]; then
    [ "$rc" = 0 ] || ok=0
    grep -qx "docker tag aequitas-node:vorher aequitas-node:local" "$ZUSTAND/aufrufe" || ok=0
    grep -qx "docker compose up -d --no-build node" "$ZUSTAND/aufrufe" || ok=0
  else
    [ "$rc" = 1 ] || ok=0
    ! grep -qE "docker (tag|compose)" "$ZUSTAND/aufrufe" || ok=0
    grep -qF "${3#* }" "$T/aus" || ok=0
  fi
  if [ "$ok" = 1 ]; then echo "ok   $1"; else echo "FEHL $1 (rc=$rc, erwartet $3)"; cat "$T/aus" "$ZUSTAND/aufrufe"; FEHLER=1; fi
}
L="SOLL=$C DEPLOY_LAUF"
zustand "$B" laeuft "$(st "${B:0:7}")";  fall "Deploy mit Nummer des Laufs"  "$L=100-1" "baut $C"
zurueck "Ruecknahme im selben Lauf"      "DEPLOY_LAUF=100-1" startet
zurueck "Ruecknahme ohne Nummer"         ""                  "abbruch DEPLOY_LAUF fehlt"
zurueck "Ruecknahme mit leerer Nummer"   "DEPLOY_LAUF="      "abbruch DEPLOY_LAUF fehlt"
zurueck "Ruecknahme mit falscher Form"   "DEPLOY_LAUF=100"   "abbruch DEPLOY_LAUF fehlt"
zurueck "Ruecknahme, anderer Versuch"    "DEPLOY_LAUF=100-2" "abbruch stammt nicht aus dem Lauf 100-2"
# Der naechste Lauf erreicht C1 nicht: :vorher ist noch das Image von vor dem
# Lauf 100. Es darf nicht starten.
zustand "$C" laeuft "$(st "${C:0:7}")"; touch "$ZUSTAND/kein-ssh"
fall "Verbindung scheitert"              "$L=200-1" "abbruch host.invalid endete mit 255"
rm "$ZUSTAND/kein-ssh"
zurueck "Ruecknahme nach gescheiterter Verbindung" "DEPLOY_LAUF=200-1" "abbruch stammt nicht aus dem Lauf 200-1"
# Bricht deploy-c1.sh vor dem Bau ab, ist :vorher das laufende Image.
zustand "$B" laeuft "$(st "${C:0:7}")";  fall "Abbruch vor dem Bau, mit Nummer" "SOLL=$B DEPLOY_LAUF=300-1" "abbruch Rueckschritt"
grep -qx "docker tag sha256:lauf aequitas-node:vorher" "$ZUSTAND/aufrufe" || { echo "FEHL :vorher ist nicht das laufende Image"; FEHLER=1; }
zurueck "Ruecknahme nach Abbruch vor dem Bau" "DEPLOY_LAUF=300-1" startet
# Ohne Nummer, mit falscher Nummer oder ohne Container bleibt keine alte stehen.
for w in "" " DEPLOY_LAUF=x" " DEPLOY_LAUF=\$'300-1\n'"; do
  zustand "$B" laeuft "$(st "${B:0:7}")"; echo 300-1 > "$MARKE"
  fall "Deploy ohne gueltige Nummer ($w)" "SOLL=$C$w" "baut $C"
  zurueck "danach keine Ruecknahme ($w)" "DEPLOY_LAUF=300-1" "abbruch stammt nicht aus dem Lauf 300-1"
done
zustand "$B" keiner; echo 300-1 > "$MARKE"; fall "kein Knoten, mit Nummer" "$L=300-1" "baut $C"
[ ! -e "$MARKE" ] || { echo "FEHL ohne laufenden Knoten steht eine Nummer da"; FEHLER=1; }

# server-starten.sh setzt nur einen neuen Server auf: Laeuft dort schon ein
# Knoten, baut und startet es nichts.
zustand "$B" laeuft; : > "$ZUSTAND/aufrufe"
if bash deploy/server-starten.sh 0x01 > "$T/aus" 2>&1; then echo "FEHL server-starten.sh laeuft auf einem Server mit Knoten"; FEHLER=1; fi
grep -q "ABBRUCH: Auf diesem Server gibt es schon einen Knoten" "$T/aus" && ! grep -q "compose" "$ZUSTAND/aufrufe" && [ ! -s "$ZUSTAND/bau" ] \
  && echo "ok   server-starten.sh laesst einen vorhandenen Knoten in Ruhe" || { echo "FEHL server-starten.sh"; cat "$T/aus"; FEHLER=1; }

# .github/neustart/erkunden.sh zaehlt diese Zeilen im Skript auf C1.
[ "$(grep -cE 'git (fetch|reset|pull)' deploy/deploy-c1.sh)" = 2 ] || { echo "FEHL git fetch/reset nicht mehr je einmal"; FEHLER=1; }
grep -qE 'docker (compose )?build|docker build' deploy/deploy-c1.sh || { echo "FEHL kein docker build"; FEHLER=1; }
exit "$FEHLER"
