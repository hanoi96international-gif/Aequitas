#!/usr/bin/env bash
# Missbrauchs- und Gutfaelle fuer .github/neustart/k1-stichtag-nicht-verpasst.sh
# mit einem kleinen HTTP-Server, der einen laufenden Knoten spielt.
set -euo pipefail
cd "$(dirname "$0")/.."
REPO=$(jq -r '.bescheinigung.ab_unix' genesis.json)
D=$(mktemp -d); trap 'kill ${PID:-} 2>/dev/null || true; rm -rf "$D"' EXIT
mkdir -p "$D/api"
# Testserver auf einem freien Port (scripts/testserver.sh), setzt PORT und PID.
. scripts/testserver.sh
testserver_starten "$D"
lauf() { # live jetzt erwartung
  printf '{"bescheinigung_konsens":{"ab_unix":%s}}' "$1" > "$D/api/status"
  if bash .github/neustart/k1-stichtag-nicht-verpasst.sh "http://127.0.0.1:$PORT" "$2" >/dev/null 2>&1; then e=ok; else e=halt; fi
  [ "$e" = "$3" ] || { echo "FEHLER: live=$1 jetzt=$2 -> $e, erwartet $3"; exit 1; }
  echo "ok: live=$1 jetzt=$2 -> $e"
}
lauf "$REPO" $((REPO + 999999)) ok                 # gleicher Stichtag: immer erlaubt
lauf 4102444800 $((REPO - 7200)) ok                # neu, zwei Stunden voraus
lauf 0 $((REPO - 7200)) ok                         # laufender Knoten ohne K1
lauf 4102444800 $((REPO - 600)) halt               # neu, nur zehn Minuten voraus
lauf 4102444800 $((REPO + 60)) halt                # neu, schon vorbei
lauf 1700000000 $((REPO - 7200)) halt              # laufender Knoten prueft K1 schon
rm -f "$D/api/status"
if bash .github/neustart/k1-stichtag-nicht-verpasst.sh "http://127.0.0.1:$PORT" 0 >/dev/null 2>&1; then echo "FEHLER: ohne Antwort erlaubt"; exit 1; fi
echo "ok: ohne Antwort -> halt"
