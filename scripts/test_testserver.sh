#!/usr/bin/env bash
# Missbrauchs- und Gutfaelle fuer scripts/testserver.sh.
#
# 1. Ein fremder Server lauscht auf dem Port, den die alte Schleife der
#    Testskripte als ersten gewaehlt haette: Sie zog
#    PORT=$((20000 + RANDOM % 20000)) und nahm jeden Server, der dort
#    antwortete. Mit festem Startwert fuer RANDOM laesst sich dieser Port
#    vorher ausrechnen und belegen. Der Testserver muss trotzdem sein eigenes
#    Verzeichnis ausliefern.
# 2. Er liefert aus wie python3 -m http.server (Dateien darunter, 404 fuer
#    fehlende) und nur auf 127.0.0.1: Unter 127.0.0.2 ist er nicht zu
#    erreichen.
# 3. Startet er nicht, haengt er ohne Port oder steht keine Zahl in der
#    Datei, bricht er mit eigener Meldung ab, innerhalb seiner Grenze von
#    15 s, und beendet den Prozess des Servers.
# 4. Kein Skript unter scripts/ waehlt wieder selbst einen Port.
set -euo pipefail
cd "$(dirname "$0")/.."
T=$(mktemp -d)
FREMD=''
trap 'kill ${PID:-} $FREMD 2>/dev/null || true; rm -rf "$T"' EXIT
. scripts/testserver.sh
mkdir -p "$T/eigen/api" "$T/fremd" "$T/bin"
printf 'eigen' > "$T/eigen/marke"
printf '{"ok":true}' > "$T/eigen/api/status"
printf 'fremd' > "$T/fremd/marke"
hole() { curl --noproxy '*' -s -m 5 "$@"; }

# 1. Fremder Server auf dem Port, den die alte Schleife gewaehlt haette. Ist
#    der Port belegt, kommt der naechste Startwert, hoechstens 20.
for saat in $(seq 20); do
  RANDOM=$saat; P=$((20000 + RANDOM % 20000))
  rm -f "$T/fremd.bereit"
  python3 -I -c '
import http.server, os, sys
os.chdir(sys.argv[1])
class H(http.server.SimpleHTTPRequestHandler):
    def log_message(self, *a): pass
s = http.server.ThreadingHTTPServer(("127.0.0.1", int(sys.argv[2])), H)
with open(sys.argv[3], "w") as f:
    f.write("ja")
sys.stderr = open(os.devnull, "w")
s.serve_forever()
' "$T/fremd" "$P" "$T/fremd.bereit" >/dev/null 2>&1 & FREMD=$!
  for _i in $(seq 100); do
    [ -s "$T/fremd.bereit" ] && break
    kill -0 "$FREMD" 2>/dev/null || break
    sleep 0.1
  done
  [ -s "$T/fremd.bereit" ] && break
  kill "$FREMD" 2>/dev/null || true
  FREMD=''
done
[ -n "$FREMD" ] || { echo "FEHLER: kein freier Port fuer den fremden Server"; exit 1; }
[ "$(hole "http://127.0.0.1:$P/marke")" = fremd ] || { echo "FEHLER: fremder Server antwortet nicht auf $P"; exit 1; }
RANDOM=$saat
testserver_starten "$T/eigen"
m=$(hole "http://127.0.0.1:$PORT/marke" || true)
[ "$m" = eigen ] || { echo "FEHLER: Port $PORT liefert \"$m\" statt des eigenen Verzeichnisses (fremder Server auf $P)"; exit 1; }
echo "ok: fremder Server auf $P, eigener Testserver auf $PORT"

# 2. Wie python3 -m http.server, nur auf 127.0.0.1.
[ "$(hole "http://127.0.0.1:$PORT/api/status")" = '{"ok":true}' ] || { echo "FEHLER: /api/status nicht ausgeliefert"; exit 1; }
c=$(hole -o /dev/null -w '%{http_code}' "http://127.0.0.1:$PORT/fehlt" || true)
[ "$c" = 404 ] || { echo "FEHLER: /fehlt -> $c, erwartet 404"; exit 1; }
if hole -o /dev/null "http://127.0.0.2:$PORT/marke"; then
  echo "FEHLER: Testserver auch unter 127.0.0.2 erreichbar"; exit 1
fi
echo "ok: Dateien, 404 fuer fehlende, nur unter 127.0.0.1"

# 3. Startfehler. Die Attrappe fuer python3 meldet nie einen Port (leer) oder
#    keine Zahl (kaputt) und schlaeft danach; sie schreibt ihre PID, damit sich
#    pruefen laesst, dass der Abbruch sie beendet. timeout 60 macht aus einer
#    Schleife ohne Grenze einen roten Fall statt eines haengenden Jobs.
cat > "$T/bin/python3" <<'SH'
#!/bin/sh
echo $$ > "$ATTRAPPE_PID"
if [ "$FALL" = kaputt ]; then
  for a; do ziel=$a; done
  printf '12a4' > "$ziel"
fi
exec sleep 60
SH
chmod +x "$T/bin/python3"
abbruch() { # name verzeichnis fall(echt|leer|kaputt)
  local rc=0 out vorsatz='' ap
  [ "$3" = echt ] || vorsatz="$T/bin:"
  rm -f "$T/attrappe.pid"
  out=$(FALL=$3 ATTRAPPE_PID="$T/attrappe.pid" PATH="$vorsatz$PATH" timeout 60 \
    bash -c '. scripts/testserver.sh; testserver_starten "$1"; echo "PORT=$PORT"' _ "$2" 2>/dev/null) || rc=$?
  if [ "$rc" != 1 ] || [ "$out" != "FEHLER: Testserver startet nicht" ]; then
    echo "FEHLER: $1 -> rc=$rc, Ausgabe: $out"; exit 1
  fi
  if [ "$3" != echt ]; then
    ap=$(cat "$T/attrappe.pid")
    for _i in $(seq 50); do
      kill -0 "$ap" 2>/dev/null || break
      sleep 0.1
    done
    if kill -0 "$ap" 2>/dev/null; then
      kill "$ap" 2>/dev/null || true
      echo "FEHLER: $1: Prozess des Servers laeuft nach dem Abbruch weiter"; exit 1
    fi
  fi
  echo "ok: $1 -> Abbruch mit eigener Meldung"
}
abbruch "Verzeichnis fehlt" "$T/fehlt" echt
abbruch "Server meldet keinen Port" "$T/eigen" leer
abbruch "keine Zahl als Port" "$T/eigen" kaputt

# 4. Kein Skript waehlt selbst einen Port (Zufallsport oder python3 -m http.server).
#    Geprueft wird Code vor einem #, Kommentare duerfen beides nennen; dieses
#    Skript rechnet den alten Port in Fall 1 absichtlich aus.
if grep -n -E '^[^#]*(RANDOM *%|-m +http\.server)' scripts/*.sh | grep -v '^scripts/test_testserver\.sh:'; then
  echo "FEHLER: Skript oben waehlt selbst einen Port; scripts/testserver.sh benutzen"; exit 1
fi
echo "ok: kein Skript waehlt selbst einen Port"
