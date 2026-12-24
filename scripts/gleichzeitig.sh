#!/usr/bin/env bash
# gleichzeitig.sh BEFEHL...: fuehrt unabhaengige Pruefungen der CI
# nebeneinander aus, jede mit eigener Ausgabe und hoechstens 10 Minuten.
#
# Jedes Argument ist ein ganzer Befehl fuer bash. Alle laufen zu Ende, auch
# wenn einer rot ist; danach stehen die Ausgaben nacheinander im Log. Rot ist
# der Aufruf, sobald ein Befehl rot ist oder haengt.
# Nach der Frist beendet timeout den Befehl, 10 s spaeter mit Gewalt. Was ein
# Befehl im Hintergrund seiner Prozessgruppe zuruecklaesst, endet mit ihm. Endet
# das Skript, auch durch TERM oder INT, enden alle; nach kill -9 nicht.
# Nur fuer Befehle, die nichts gemeinsam haben (Dateien, Ports, Container).
set -euo pipefail
[ $# -ge 1 ] || { echo "Aufruf: $0 BEFEHL..." >&2; exit 2; }
frist=${GLEICHZEITIG_FRIST:-600}
# Bei timeout heisst 0: ohne Frist.
[[ "$frist" =~ ^[1-9][0-9]{0,3}$ ]] || { echo "GLEICHZEITIG_FRIST: 1 bis 9999 Sekunden, nicht $frist" >&2; exit 2; }
w=$(mktemp -d)
declare -A nummer=()
# timeout fuehrt jeden Befehl in einer eigenen Prozessgruppe mit seiner Nummer.
beenden() { kill -KILL -- "-$1" 2>/dev/null || true; }
ende() {
  # Erst der Prozess selbst: Gleich nach dem Start hat er noch keine Gruppe.
  for p in "${!nummer[@]}"; do kill -KILL "$p" 2>/dev/null || true; beenden "$p"; done
  rm -rf "$w"
}
trap ende EXIT
# Ein Signal beim Starten wird nur gemerkt: Sonst bliebe ein Befehl uebrig, der
# schon laeuft und noch nicht in nummer steht.
signal=0
trap 'signal=143' TERM
trap 'signal=130' INT
start=$SECONDS
i=0
for befehl in "$@"; do
  i=$((i + 1))
  timeout -k 10 "$frist" bash -euo pipefail -c "$befehl" > "$w/$i.aus" 2>&1 < /dev/null &
  nummer[$!]=$i
done
trap 'exit 143' TERM
trap 'exit 130' INT
[ "$signal" = 0 ] || exit "$signal"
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
exit "$rot"
