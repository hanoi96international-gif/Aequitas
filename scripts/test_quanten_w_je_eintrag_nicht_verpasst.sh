#!/usr/bin/env bash
# Missbrauchs- und Gutfaelle fuer
# .github/neustart/quanten-w-je-eintrag-nicht-verpasst.sh mit einem kleinen
# HTTP-Server, der einen laufenden Knoten spielt. Teil 1 nimmt den Stand im
# Repo, Teil 2 eine Kopie mit gesetztem und mit schlafendem Stichtag.
set -euo pipefail
cd "$(dirname "$0")/.."
WAECHTER="$PWD/.github/neustart/quanten-w-je-eintrag-nicht-verpasst.sh"
MAX=9223372036854775807
DATEI=x/humanity/keeper/quanten_w_wurzel.go
D=$(mktemp -d); trap 'kill ${PID:-} 2>/dev/null || true; rm -rf "$D"' EXIT
mkdir -p "$D/api" "$D/repo/x/humanity/keeper"
# Testserver auf einem freien Port (scripts/testserver.sh), setzt PORT und PID.
. scripts/testserver.sh
testserver_starten "$D"
lauf() { # verzeichnis status-inhalt jetzt erwartung
  printf '%s' "$2" > "$D/api/status"
  if (cd "$1" && bash "$WAECHTER" "http://127.0.0.1:$PORT" "$3" >"$D/aus" 2>&1); then e=ok; else e=halt; fi
  [ "$e" = "$4" ] || { echo "FEHLER: status=$2 jetzt=$3 -> $e, erwartet $4"; cat "$D/aus"; exit 1; }
  echo "ok: status=$2 jetzt=$3 -> $e"
}
status() { printf '{"quanten_w":{"ab":1794934800,"je_eintrag_ab":%s}}' "$1"; }

# Teil 1: der Stand im Repo. Der Name der Konstanten muss lesbar bleiben.
REPO=$(sed -n 's/^const quantenWJeEintragAbUnix int64 = \(.*\)$/\1/p' "$DATEI")
case "$REPO" in
  math.MaxInt64)
    J=1800000000
    lauf . '{"quanten_w":{"ab":1794934800}}' $J ok     # beide schlafen
    lauf . "$(status $((J + 1800)))" $J ok              # vorher noch schlafen legen
    lauf . "$(status $((J + 1799)))" $J halt            # zu knapp davor
    lauf . "$(status $((J - 60)))" $J halt              # schon umgestellt: kein Rueckweg
    ;;
  [1-9]*)
    lauf . '{"quanten_w":{}}' $((REPO - 21600)) ok
    lauf . '{"quanten_w":{}}' $((REPO - 21599)) halt
    lauf . "$(status "$REPO")" $((REPO + 999)) ok
    ;;
  *) echo "FEHLER: quantenWJeEintragAbUnix nicht lesbar"; exit 1 ;;
esac

# Teil 2: Kopie mit gesetztem Stichtag.
S=1900000000
printf 'const quantenWJeEintragAbUnix int64 = %s\n' "$S" > "$D/repo/$DATEI"
lauf "$D/repo" '{}' $((S - 21600)) ok                             # gerade noch sechs Stunden
lauf "$D/repo" '{}' $((S - 21599)) halt                           # eine Sekunde zu knapp
lauf "$D/repo" '{}' $((S + 60)) halt                              # verpasst
lauf "$D/repo" "$(status "$S")" $((S - 60)) ok                    # gleicher Stichtag, kurz davor
lauf "$D/repo" "$(status "$S")" $((S + 99999)) ok                 # gleicher Stichtag, danach
lauf "$D/repo" "$(status $((S - 86400)))" $((S - 90000)) ok       # verschoben, eine Stunde vor dem alten
lauf "$D/repo" "$(status $((S - 86400)))" $((S - 86400 - 1799)) halt   # zu knapp vor dem alten
lauf "$D/repo" "$(status $((S - 86400)))" $((S - 50000)) halt     # laufend schon umgestellt
lauf "$D/repo" "$(status $((S + 86400)))" $((S - 90000)) ok       # vorgezogen, weit genug
lauf "$D/repo" "$(status '"x"')" $((S - 90000)) halt              # unlesbar
lauf "$D/repo" "$(status 0)" $((S - 90000)) halt                  # null ist kein Stichtag
lauf "$D/repo" "$(status -5)" $((S - 90000)) halt
lauf "$D/repo" "$(status 99999999999999999999)" $((S - 90000)) halt    # riesig
lauf "$D/repo" "$(status '"0001900000000"')" $((S - 90000)) halt       # fuehrende Nullen
lauf "$D/repo" 'kein json' $((S - 90000)) halt
lauf "$D/repo" '[]' $((S - 90000)) halt
lauf "$D/repo" '' $((S - 90000)) halt                             # leere Antwort

# Nach dem Stichtag darf keine Fassung ohne ihn mehr heraus.
printf 'const quantenWJeEintragAbUnix int64 = math.MaxInt64\n' > "$D/repo/$DATEI"
lauf "$D/repo" "$(status "$S")" $((S + 1)) halt
lauf "$D/repo" "$(status "$S")" $((S - 1800)) ok
lauf "$D/repo" "$(status $MAX)" $S ok

for kaputt in 'kaputt' 'const quantenWJeEintragAbUnix int64 = ' 'const quantenWJeEintragAbUnix int64 = 0' \
  'const quantenWJeEintragAbUnix int64 = 19000000000000' '// const quantenWJeEintragAbUnix int64 = 1900000000' \
  $'const quantenWJeEintragAbUnix int64 = 1900000000\nconst quantenWJeEintragAbUnix int64 = 1900000001'; do
  printf '%s\n' "$kaputt" > "$D/repo/$DATEI"
  lauf "$D/repo" '{}' $((S - 90000)) halt                         # Repo unlesbar
done
printf 'const quantenWJeEintragAbUnix int64 = %s\n' "$S" > "$D/repo/$DATEI"
rm -f "$D/api/status"
if (cd "$D/repo" && bash "$WAECHTER" "http://127.0.0.1:$PORT" 0 >/dev/null 2>&1); then echo "FEHLER: ohne Antwort erlaubt"; exit 1; fi
echo "ok: ohne Antwort -> halt"
