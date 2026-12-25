#!/usr/bin/env bash
# scripts/gleichzeitig.sh: ein roter Befehl macht den Aufruf rot, egal an
# welcher Stelle er steht, und die anderen laufen trotzdem zu Ende.
set -euo pipefail
cd "$(dirname "$0")/.."
D=$(mktemp -d)
trap 'rm -rf "$D"' EXIT
fehler=0
lauf() { # ERWARTET BESCHREIBUNG MUSS_ENTHALTEN BEFEHL...
  local erw=$1 was=$2 muss=$3 e=0
  shift 3
  bash scripts/gleichzeitig.sh "$@" > "$D/aus" 2>&1 || e=$?
  if [ "$e" -ne "$erw" ] || ! grep -qF -- "$muss" "$D/aus"; then
    echo "FEHLER: $was: Ausgang $e, erwartet $erw mit \"$muss\""; sed 's/^/    /' "$D/aus"; fehler=1
  else
    echo "ok: $was"
  fi
}
lauf 0 "alle gruen" "zwei" 'echo eins' 'echo zwei'
lauf 1 "der erste rot" "rot (3): exit 3" 'exit 3' 'true'
lauf 1 "der letzte rot" "rot (4): exit 4" 'true' 'exit 4'
lauf 1 "nur die Mitte einer Leitung rot" "rot (1)" 'false | cat'
lauf 1 "ein Befehl, den es nicht gibt" "rot (127)" 'gibt_es_nicht_xyz' 'true'
lauf 1 "der Befehl beendet sich selbst mit einem Signal" "rot (" 'kill -9 $$'
GLEICHZEITIG_FRIST=1 lauf 1 "ein haengender Befehl" "nach 1 s abgebrochen" 'sleep 30' 'true'
lauf 1 "zwei rote zugleich" "rot (4): exit 4" 'exit 3' 'exit 4'
lauf 1 "ein Fehler mitten im Befehl" "rot (1)" 'false; echo weiter'
lauf 1 "eine Variable, die es nicht gibt" "rot (" 'echo "$gibt_es_nicht"; true'
lauf 1 "timeout selbst wird beendet" "rot (137)" 'kill -9 $PPID; sleep 1' 'true'
lauf 2 "ohne Befehl" "Aufruf"
for f in 0 00 -1 1.5 1h 10000 "1 2" x; do GLEICHZEITIG_FRIST=$f lauf 2 "die Frist $f" "1 bis 9999" 'echo ja'; done
# Ohne GLEICHZEITIG_FRIST sind es 10 Minuten, dann noch 10 s bis zum Kill.
mkdir "$D/bin"
printf '#!/bin/sh\necho "$1 $2 $3" >> "%s"\nshift 3; exec "$@"\n' "$D/fristen" > "$D/bin/timeout"
chmod +x "$D/bin/timeout"
PATH="$D/bin:$PATH" lauf 0 "die Frist" "ja" 'echo ja'
[ "$(cat "$D/fristen")" = "-k 10 600" ] || { echo "FEHLER: Frist: $(cat "$D/fristen")"; fehler=1; }
# Es bleibt nichts zurueck: weder ein Befehl, der das Beenden nicht beachtet,
# noch einer im Hintergrund, noch alles, wenn das Skript selbst beendet wird.
weg() { # BESCHREIBUNG KENNUNG
  local n
  for n in $(seq 50); do pgrep -f "$2" > /dev/null || { echo "ok: $1"; return; }; sleep 0.1; done
  echo "FEHLER: $1: laeuft noch"; fehler=1; pkill -9 -f "$2"
}
K=$(($$ + 5000000))
sed 's/timeout -k 10 /timeout -k 1 /' scripts/gleichzeitig.sh > "$D/kurz.sh"
e=0; GLEICHZEITIG_FRIST=1 timeout 20 bash "$D/kurz.sh" "trap '' TERM; while :; do sleep ${K}.1 || true; done" > "$D/aus" 2>&1 || e=$?
[ "$e" -eq 1 ] && grep -q "nach 1 s abgebrochen" "$D/aus" || { echo "FEHLER: ein Befehl, der TERM nicht beachtet: $e"; cat "$D/aus"; fehler=1; }
weg "ein Befehl, der das Beenden nicht beachtet" "sleep ${K}.1"
lauf 0 "ein Befehl mit Hintergrund" "da" "sleep ${K}.2 & echo da"
weg "was er im Hintergrund laesst" "sleep ${K}.2"
for signal in TERM INT HUP; do
  # python3 stellt INT wieder her: Im Hintergrund eines Skripts ist es abgeschaltet.
  python3 -c 'import signal,os,sys; signal.signal(signal.SIGINT, signal.SIG_DFL); os.execvp("bash", ["bash"] + sys.argv[1:])' \
    scripts/gleichzeitig.sh "sleep ${K}.3" "sleep ${K}.3" > "$D/aus" 2>&1 &
  p=$!
  until [ "$(pgrep -cf "^sleep ${K}.3")" = 2 ]; do sleep 0.05; done
  kill -"$signal" "$p"; e=0; wait "$p" || e=$?
  [ "$e" = "$((128 + $(kill -l $signal)))" ] || { echo "FEHLER: von aussen beendet ($signal): Ausgang $e"; fehler=1; }
  weg "das Skript wird mit $signal beendet" "sleep ${K}.3"
done
# Das Signal kommt, waehrend das Skript noch startet: der erste Befehl laeuft
# schon und steht noch nicht in der Liste.
sed 's/^  nummer\[\$!\]=\$i$/  [ $i = 2 ] || { sleep 0.3; kill -"$SIGNAL" $$; }\n&/' scripts/gleichzeitig.sh > "$D/frueh.sh"
[ "$(diff scripts/gleichzeitig.sh "$D/frueh.sh" | grep -c '^>')" = 1 ] || { echo "FEHLER: die Stelle fuer das fruehe Signal fehlt"; fehler=1; }
for signal in TERM:143 INT:130 HUP:129; do
  e=0; SIGNAL=${signal%:*} timeout 20 bash "$D/frueh.sh" "sleep ${K}.4" "sleep ${K}.4" > "$D/aus" 2>&1 || e=$?
  [ "$e" = "${signal#*:}" ] || { echo "FEHLER: ${signal%:*} beim Starten: Ausgang $e"; cat "$D/aus"; fehler=1; }
  weg "das Skript wird beim Starten mit ${signal%:*} beendet" "sleep ${K}.4"
done
# Noch frueher: Das Signal kommt, waehrend das Skript seinen Ordner anlegt, vor
# oder nach mkdir. Es bleibt weder ein Befehl noch der Ordner.
rm "$D/bin/timeout"; mkdir "$D/tmp"
# Beim dritten Mal trifft es wie Strg+C auch mkdir selbst.
for wann in 'kill -"$SIGNAL" "$PPID"; PATH=/usr/bin:/bin mkdir "$@"' 'PATH=/usr/bin:/bin mkdir "$@"; kill -"$SIGNAL" "$PPID"' \
  'PATH=/usr/bin:/bin mkdir "$@"; kill -"$SIGNAL" "$PPID" $$'; do
  printf '#!/bin/sh\n%s\nsleep 0.2\n' "$wann" > "$D/bin/mkdir"
  chmod +x "$D/bin/mkdir"
  for signal in TERM:143 INT:130 HUP:129; do
    e=0; SIGNAL=${signal%:*} TMPDIR="$D/tmp" PATH="$D/bin:$PATH" timeout 20 bash scripts/gleichzeitig.sh "sleep ${K}.5" > "$D/aus" 2>&1 || e=$?
    [ "$e" = "${signal#*:}" ] || { echo "FEHLER: ${signal%:*} waehrend mkdir: Ausgang $e"; cat "$D/aus"; fehler=1; }
    [ -z "$(ls -A "$D/tmp")" ] || { echo "FEHLER: ${signal%:*} waehrend mkdir: der Ordner bleibt"; rm -r "$D/tmp"; mkdir "$D/tmp"; fehler=1; }
    weg "das Skript wird waehrend mkdir mit ${signal%:*} beendet" "sleep ${K}.5"
  done
done
rm "$D/bin/mkdir"
# Ein zweites Signal beim Aufraeumen: Es laeuft trotzdem zu Ende.
printf '#!/bin/sh\nkill -"$SIGNAL" "$PPID"; sleep 0.1; PATH=/usr/bin:/bin exec rm "$@"\n' > "$D/bin/rm"
chmod +x "$D/bin/rm"
for signal in TERM:143 INT:130 HUP:129; do
  e=0; SIGNAL=${signal%:*} TMPDIR="$D/tmp" PATH="$D/bin:$PATH" timeout 20 bash "$D/frueh.sh" "sleep ${K}.6" "sleep ${K}.6" > "$D/aus" 2>&1 || e=$?
  [ "$e" = "${signal#*:}" ] || { echo "FEHLER: zweimal ${signal%:*}: Ausgang $e"; cat "$D/aus"; fehler=1; }
  [ -z "$(ls -A "$D/tmp")" ] || { echo "FEHLER: zweimal ${signal%:*}: der Ordner bleibt"; rm -r "$D/tmp"; mkdir "$D/tmp"; fehler=1; }
  weg "das Skript wird zweimal mit ${signal%:*} beendet" "sleep ${K}.6"
  # Das erste Signal erst beim Aufraeumen, nachdem das Skript selbst an cat
  # gescheitert ist.
  printf '#!/bin/sh\nexit 7\n' > "$D/bin/cat"; chmod +x "$D/bin/cat"
  e=0; SIGNAL=${signal%:*} TMPDIR="$D/tmp" PATH="$D/bin:$PATH" timeout 20 bash scripts/gleichzeitig.sh 'echo ja' > "$D/aus" 2>&1 || e=$?
  rm "$D/bin/cat"
  [ "$e" = 7 ] && [ -z "$(ls -A "$D/tmp")" ] || { echo "FEHLER: ${signal%:*} nach einem eigenen Fehler: Ausgang $e"; cat "$D/aus"; rm -r "$D/tmp"; mkdir "$D/tmp"; fehler=1; }
done
rm "$D/bin/rm"
# Ein einzelnes Signal nach dem letzten Befehl, bevor das Aufraeumen anfaengt.
sed 's/^ende() {$/&\n  kill -"$SIGNAL" $$/' scripts/gleichzeitig.sh > "$D/schluss.sh"
for signal in TERM INT HUP; do
  e=0; SIGNAL=$signal TMPDIR="$D/tmp" timeout 20 bash "$D/schluss.sh" 'echo ja' > "$D/aus" 2>&1 || e=$?
  [ "$e" = 0 ] && [ -z "$(ls -A "$D/tmp")" ] || { echo "FEHLER: $signal nach dem letzten Befehl: Ausgang $e"; cat "$D/aus"; rm -r "$D/tmp"; mkdir "$D/tmp"; fehler=1; }
done
# Das zweite kommt schon, bevor das Aufraeumen anfaengt; das erste beim Starten
# oder danach.
sed 's/^ausgang=()$/kill -"$SIGNAL" $$\n&/' scripts/gleichzeitig.sh > "$D/spaet.sh"
for wann in frueh spaet; do
  sed 's/^ende() {$/&\n  kill -"$SIGNAL" $$/' "$D/$wann.sh" > "$D/doppelt.sh"
  [ "$(diff scripts/gleichzeitig.sh "$D/doppelt.sh" | grep -c '^>')" = 2 ] || { echo "FEHLER: die Stelle fuer das zweite Signal fehlt"; fehler=1; }
  for signal in TERM:143 INT:130 HUP:129; do
    e=0; SIGNAL=${signal%:*} TMPDIR="$D/tmp" timeout 20 bash "$D/doppelt.sh" "sleep ${K}.8" "sleep ${K}.8" > "$D/aus" 2>&1 || e=$?
    [ "$e" = "${signal#*:}" ] && [ -z "$(ls -A "$D/tmp")" ] || { echo "FEHLER: ${signal%:*} vor dem Aufraeumen ($wann): Ausgang $e"; cat "$D/aus"; rm -r "$D/tmp"; mkdir "$D/tmp"; fehler=1; }
    weg "das zweite ${signal%:*} kommt vor dem Aufraeumen ($wann)" "sleep ${K}.8"
  done
done
# Das Skript endet erst, wenn seine Befehle wirklich weg sind: Hier sterben sie
# 0,5 s nach dem kill.
sed 's/^set -euo pipefail$/&\nkill() { [ "$2" != -- ] || { sleep 0.5; command kill "$@"; } \& }/' "$D/frueh.sh" > "$D/traege.sh"
[ "$(diff "$D/frueh.sh" "$D/traege.sh" | grep -c '^>')" = 1 ] || { echo "FEHLER: die Stelle fuer das traege Ende fehlt"; fehler=1; }
sed -i 's/kill -"$SIGNAL" \$\$/command &/' "$D/traege.sh"
t=${EPOCHREALTIME/[.,]/}
e=0; SIGNAL=TERM timeout 20 bash "$D/traege.sh" "sleep ${K}.7" "sleep ${K}.7" > "$D/aus" 2>&1 || e=$?
[ "$e" = 143 ] && [ $((${EPOCHREALTIME/[.,]/} - t)) -ge 800000 ] || { echo "FEHLER: das Skript endet vor seinen Befehlen: Ausgang $e"; cat "$D/aus"; fehler=1; }
weg "das Skript wartet auf seine Befehle" "sleep ${K}.7"
# Laesst sich der Ordner nicht anlegen, laeuft nichts.
e=0; TMPDIR="$D/gibt/es/nicht" bash scripts/gleichzeitig.sh "touch '$D/nie'" > "$D/aus" 2>&1 || e=$?
[ "$e" = 1 ] && [ ! -e "$D/nie" ] || { echo "FEHLER: ohne Ordner: Ausgang $e"; fehler=1; }
# Der eigene Ordner ist am Ende weg. Gibt es seinen Namen schon, laeuft nichts,
# und dort bleibt alles stehen.
TMPDIR="$D/tmp" bash scripts/gleichzeitig.sh 'echo ja' 'exit 1' > /dev/null || true
[ -z "$(ls -A "$D/tmp")" ] || { echo "FEHLER: der eigene Ordner bleibt liegen"; fehler=1; }
mkdir "$D/fremd"; touch "$D/fremd/1.aus" "$D/fremd/brief"; ln -s "$D/fremd" "$D/tmp/da"
sed 's/^w=.*/w=$TMPDIR\/da/' scripts/gleichzeitig.sh > "$D/fremd.sh"
for ziel in "$D/tmp" "$D/tmp2"; do
  [ -e "$ziel" ] || { mkdir "$ziel"; mv "$D/fremd" "$ziel/da"; ln -s "$ziel/da" "$D/fremd"; }
  e=0; TMPDIR="$ziel" bash "$D/fremd.sh" "touch '$D/nie'" > "$D/aus" 2>&1 || e=$?
  [ "$e" = 1 ] && [ ! -e "$D/nie" ] && [ -e "$D/fremd/1.aus" ] && [ -e "$D/fremd/brief" ] || { echo "FEHLER: ein fremder Ordner: Ausgang $e"; fehler=1; }
done
# Die anderen laufen zu Ende, und die Ausgabe des roten steht im Log.
lauf 1 "der Rest laeuft zu Ende" "der Grund" 'echo der Grund; exit 1' "sleep 1; touch '$D/fertig'"
[ -f "$D/fertig" ] || { echo "FEHLER: ein Befehl wurde abgebrochen"; fehler=1; }
# Wirklich nebeneinander: Jeder wartet auf die Datei des anderen.
lauf 0 "nebeneinander" "beide" \
  "touch '$D/a'; until [ -e '$D/b' ]; do sleep 0.05; done; echo beide" \
  "touch '$D/b'; until [ -e '$D/a' ]; do sleep 0.05; done"
[ "$fehler" -eq 0 ] || exit 1
echo "test_gleichzeitig: alle Faelle wie erwartet"
