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
lauf 2 "ohne Befehl" "Aufruf"
# Die anderen laufen zu Ende, und die Ausgabe des roten steht im Log.
lauf 1 "der Rest laeuft zu Ende" "der Grund" 'echo der Grund; exit 1' "sleep 1; touch '$D/fertig'"
[ -f "$D/fertig" ] || { echo "FEHLER: ein Befehl wurde abgebrochen"; fehler=1; }
# Wirklich nebeneinander: Jeder wartet auf die Datei des anderen.
lauf 0 "nebeneinander" "beide" \
  "touch '$D/a'; until [ -e '$D/b' ]; do sleep 0.05; done; echo beide" \
  "touch '$D/b'; until [ -e '$D/a' ]; do sleep 0.05; done"
[ "$fehler" -eq 0 ] || exit 1
echo "test_gleichzeitig: alle Faelle wie erwartet"
