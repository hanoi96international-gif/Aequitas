#!/usr/bin/env bash
# gleichzeitig.sh BEFEHL...: fuehrt unabhaengige Pruefungen der CI
# nebeneinander aus, jede mit eigener Ausgabe und hoechstens 10 Minuten.
#
# Jedes Argument ist ein ganzer Befehl fuer bash. Alle laufen zu Ende, auch
# wenn einer rot ist; danach stehen die Ausgaben nacheinander im Log. Rot ist
# der Aufruf, sobald ein Befehl rot ist oder haengt.
# Nach der Frist beendet timeout den Befehl, 10 s spaeter mit Gewalt. Was ein
# Befehl im Hintergrund seiner Prozessgruppe zuruecklaesst, endet mit ihm. Endet
# das Skript, auch durch TERM, INT oder HUP, enden alle; nach kill -9 nicht.
# Nur fuer Befehle, die nichts gemeinsam haben (Dateien, Ports, Container).
set -euo pipefail
[ $# -ge 1 ] || { echo "Aufruf: $0 BEFEHL..." >&2; exit 2; }
frist=${GLEICHZEITIG_FRIST:-600}
# Bei timeout heisst 0: ohne Frist.
[[ "$frist" =~ ^[1-9][0-9]{0,3}$ ]] || { echo "GLEICHZEITIG_FRIST: 1 bis 9999 Sekunden, nicht $frist" >&2; exit 2; }
# Bis alle Befehle in nummer stehen, wird ein Signal nur gemerkt: Sonst bliebe
# einer uebrig, der schon laeuft.
signal=0
trap 'signal=143' TERM
trap 'signal=130' INT
trap 'signal=129' HUP
# Nicht w=$(mktemp -d): Dabei verwirft bash ein INT. mkdir scheitert, wenn es
# den Namen schon gibt, auch als Verweis: Der Ordner ist neu, leer und von hier.
# Strg+C trifft auch mkdir: Es laeuft trotzdem zu Ende, sonst bliebe der Ordner.
w=${TMPDIR:-/tmp}/gleichzeitig.$$.$RANDOM$RANDOM
(trap '' TERM INT HUP; exec mkdir -m 700 "$w") || exit "$((signal == 0 ? 1 : signal))"
declare -A nummer=()
ausgaben=()
# timeout fuehrt jeden Befehl in einer eigenen Prozessgruppe mit seiner Nummer.
beenden() { kill -KILL -- "-$1" 2>/dev/null || true; }
ende() {
  trap '' TERM INT HUP # auch nach einem Fehler des Skripts selbst (set -e)
  # Erst der Prozess selbst: Gleich nach dem Start hat er noch keine Gruppe.
  for p in "${!nummer[@]}"; do kill -KILL "$p" 2>/dev/null || true; beenden "$p"; done
  # Warten, bis sie wirklich weg sind: Einer legt sonst seine Ausgabe noch an.
  wait "${!nummer[@]}" 2>/dev/null || true
  # Nur die eigenen Dateien, einzeln: Sonst wird nichts geloescht.
  rm -f "${ausgaben[@]}"
  rmdir "$w"
}
trap ende EXIT
start=$SECONDS
i=0
for befehl in "$@"; do
  i=$((i + 1))
  ausgaben+=("$w/$i.aus")
  timeout -k 10 "$frist" bash -euo pipefail -c "$befehl" > "$w/$i.aus" 2>&1 < /dev/null &
  nummer[$!]=$i
done
# Ab dem ersten Signal zaehlt kein zweites mehr, nach dem letzten Befehl keines.
schluss() { trap '' TERM INT HUP; exit "$1"; }
trap 'schluss 143' TERM
trap 'schluss 130' INT
trap 'schluss 129' HUP
[ "$signal" = 0 ] || schluss "$signal"
ausgang=()
dauer=()
while [ "${#nummer[@]}" -gt 0 ]; do
  e=0
  wait -n -p fertig "${!nummer[@]}" || e=$?
  beenden "$fertig"
  i=${nummer[$fertig]}
  unset "nummer[$fertig]"
  ausgang[i]=$e
  dauer[i]=$((SECONDS - start))
done
rot=0
i=0
for befehl in "$@"; do
  i=$((i + 1))
  e=${ausgang[i]}
  echo "::group::$befehl (${dauer[i]} s)"
  cat "$w/$i.aus"
  echo "::endgroup::"
  if [ "$e" != 0 ]; then
    if [ "$e" = 124 ] || [ "$e" = 137 ] && [ "${dauer[i]}" -ge "$frist" ]; then e="nach $frist s abgebrochen"; fi
    echo "::error title=gleichzeitig::rot ($e): $befehl"
    rot=1
  fi
done
schluss "$rot"
