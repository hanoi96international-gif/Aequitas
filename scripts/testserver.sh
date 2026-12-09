# Testserver fuer die Testskripte unter scripts/ (Job workflows in ci.yml).
# Wird eingelesen, nicht ausgefuehrt:
#
#   cd "$(dirname "$0")/.."
#   D=$(mktemp -d); trap 'kill ${PID:-} 2>/dev/null || true; rm -rf "$D"' EXIT
#   . scripts/testserver.sh
#   testserver_starten "$D"
#
# Bricht das Skript ab, bevor der Server laeuft (etwa wenn hier mktemp
# scheitert), ist PID nicht gesetzt. Mit ${PID:-} raeumt die Falle dann unter
# set -u trotzdem auf; `kill` ohne Argument scheitert still.
#
# testserver_starten VERZEICHNIS liefert VERZEICHNIS per HTTP aus wie
# `python3 -m http.server`: Dateien darunter mit 200, fehlende mit 404. Der
# Server lauscht nur auf 127.0.0.1 und bindet Port 0, das System gibt ihm also
# einen freien Port. Den schreibt er erst nach dem Binden in eine Datei, und
# die Funktion liest ihn von dort. Danach stehen PORT und PID (der Prozess des
# Servers) fest.
#
# Ein selbst gewaehlter Port kann einem fremden Server gehoeren. Eine Schleife,
# die nur prueft, ob unter dem Port etwas antwortet, haelt ihn dann fuer den
# eigenen, und die Faelle melden ein falsches Urteil der geprueften Wache.
#
# Gewartet wird hoechstens 15 s. Endet der Server vorher oder steht danach
# keine Zahl in der Datei, beendet die Funktion den Server und das Skript mit
# "FEHLER: Testserver startet nicht". Fehler beim Start (etwa ein fehlendes
# Verzeichnis) stehen auf stderr; sobald der Port steht, schweigt der Server.
testserver_starten() { # verzeichnis
  local verz=$1 tmp port='' _i
  tmp=$(mktemp -d) || { echo "FEHLER: Testserver startet nicht"; exit 1; }
  python3 -I -c '
import http.server, os, sys
os.chdir(sys.argv[1])
class H(http.server.SimpleHTTPRequestHandler):
    def log_message(self, *a): pass
s = http.server.ThreadingHTTPServer(("127.0.0.1", 0), H)
with open(sys.argv[2] + ".neu", "w") as f:
    f.write(str(s.server_address[1]))
os.replace(sys.argv[2] + ".neu", sys.argv[2])
sys.stderr = open(os.devnull, "w")
s.serve_forever()
' "$verz" "$tmp/port" >/dev/null & PID=$!
  for _i in $(seq 150); do
    [ -s "$tmp/port" ] && break
    kill -0 "$PID" 2>/dev/null || break
    sleep 0.1
  done
  port=$(cat "$tmp/port" 2>/dev/null || true)
  rm -rf "$tmp"
  case "$port" in
    ''|*[!0-9]*)
      kill "$PID" 2>/dev/null || true
      echo "FEHLER: Testserver startet nicht"
      exit 1 ;;
  esac
  PORT=$port
}
