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
#    15 s, und beendet den Prozess des Servers. Eine Attrappe fuer curl
#    antwortet dabei unter jedem Port wie ein fremder Server: Ein Start, der
#    einer Antwort statt der Portdatei glaubt, gilt dann als gelungen, und der
#    Fall wird rot.
# 4. Kein Skript unter scripts/ waehlt wieder selbst einen Port.
# 5. Scheitert schon mktemp im Testserver, bricht jedes Skript, das ihn
#    startet, mit der Meldung ab, und seine Falle raeumt sein Verzeichnis auf,
#    obwohl PID noch nicht gesetzt ist (set -u). Jede Falle unter scripts/,
#    die PID beendet, schreibt dafuer ${PID:-}.
set -euo pipefail
cd "$(dirname "$0")/.."
T=$(mktemp -d)
FREMD=''
trap 'kill ${PID:-} $FREMD 2>/dev/null || true; rm -rf "$T"' EXIT
. scripts/testserver.sh
mkdir -p "$T/eigen/api" "$T/fremd" "$T/bin" "$T/curl-bin" "$T/mktemp-bin"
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
#    pruefen laesst, dass der Abbruch sie beendet. Die Attrappe fuer curl steht
#    in allen drei Faellen vorn im PATH und meldet immer Erfolg, mit Code 200,
#    wenn danach gefragt ist. timeout 60 macht aus einer Schleife ohne Grenze
#    einen roten Fall statt eines haengenden Jobs.
cat > "$T/curl-bin/curl" <<'SH'
#!/bin/sh
for a; do
  case $a in *'%{http_code}'*) printf 200 ;; esac
done
exit 0
SH
chmod +x "$T/curl-bin/curl"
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
  out=$(FALL=$3 ATTRAPPE_PID="$T/attrappe.pid" PATH="$T/curl-bin:$vorsatz$PATH" timeout 60 \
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

# 4. Kein Skript waehlt selbst einen Port (Zufallsport per RANDOM oder shuf,
#    python3 -m http.server). Geprueft wird Code vor einem #, Kommentare
#    duerfen alles nennen; dieses Skript rechnet den alten Port in Fall 1
#    absichtlich aus.
if grep -n -E '^[^#]*(RANDOM *%|\bshuf\b|-m *http\.server)' scripts/*.sh | grep -v '^scripts/test_testserver\.sh:'; then
  echo "FEHLER: Skript oben waehlt selbst einen Port; scripts/testserver.sh benutzen"; exit 1
fi
echo "ok: kein Skript waehlt selbst einen Port"

# 5. mktemp scheitert im Testserver. Die Attrappe legt beim ersten Aufruf das
#    Verzeichnis des Skripts mit dem echten mktemp an, merkt es sich und
#    scheitert bei jedem weiteren Aufruf. Danach muss das Skript mit der
#    Meldung enden, ohne Ausgabe auf stderr, und das Verzeichnis muss weg sein.
cat > "$T/mktemp-bin/mktemp" <<'SH'
#!/bin/sh
[ -e "$MKTEMP_ERSTES" ] && exit 1
d=$("$ECHT_MKTEMP" "$@") || exit 1
echo "$d" > "$MKTEMP_ERSTES"
echo "$d"
SH
chmod +x "$T/mktemp-bin/mktemp"
echt_mktemp=$(command -v mktemp)
n=0
for s in $(grep -l '^testserver_starten "' scripts/*.sh | grep -v '^scripts/test_testserver\.sh$'); do
  rm -f "$T/erstes" "$T/stderr"
  rc=0
  out=$(MKTEMP_ERSTES="$T/erstes" ECHT_MKTEMP="$echt_mktemp" PATH="$T/mktemp-bin:$PATH" \
    timeout 60 bash "$s" 2>"$T/stderr") || rc=$?
  d=$(cat "$T/erstes" 2>/dev/null || true)
  rest=''
  if [ -z "$d" ]; then
    rest='kein Verzeichnis per mktemp angelegt'
  elif [ -e "$d" ]; then
    rest='Verzeichnis bleibt liegen'
    rm -rf "$d"
  fi
  if [ "$rc" != 1 ] || [ "$out" != "FEHLER: Testserver startet nicht" ] || [ -s "$T/stderr" ] || [ -n "$rest" ]; then
    echo "FEHLER: $s bei gescheitertem mktemp -> rc=$rc, Ausgabe: $out, stderr: $(head -c 200 "$T/stderr"), ${rest:-aufgeraeumt}"; exit 1
  fi
  n=$((n + 1))
done
[ "$n" -ge 24 ] || { echo "FEHLER: nur $n Skripte starten den Testserver, erwartet mindestens 24"; exit 1; }
# Auch Skripte mit eigenem Server: Bis PID gesetzt ist, kann etwas scheitern.
if grep -n -E '^[^#]*trap .*[$]PID\b' scripts/*.sh; then
  echo "FEHLER: Falle oben beendet \$PID ohne Vorgabe; \${PID:-} schreiben"; exit 1
fi
echo "ok: $n Skripte enden bei gescheitertem mktemp mit der Meldung und raeumen auf; jede Falle schreibt \${PID:-}"
