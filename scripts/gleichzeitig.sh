#!/usr/bin/env bash
# gleichzeitig.sh BEFEHL...: fuehrt unabhaengige Pruefungen der CI
# nebeneinander aus, jede mit eigener Ausgabe und hoechstens 10 Minuten.
#
# Jedes Argument ist ein ganzer Befehl fuer bash. Alle laufen zu Ende, auch
# wenn einer rot ist; danach stehen die Ausgaben nacheinander im Log. Rot ist
# der Aufruf, sobald ein Befehl rot ist, haengt oder kein Ergebnis hinterlaesst.
# Nur fuer Befehle, die nichts gemeinsam haben (Dateien, Ports, Container).
set -euo pipefail
[ $# -ge 1 ] || { echo "Aufruf: $0 BEFEHL..." >&2; exit 2; }
frist=${GLEICHZEITIG_FRIST:-600}
w=$(mktemp -d)
trap 'rm -rf "$w"' EXIT
start=$SECONDS
i=0
for befehl in "$@"; do
  i=$((i + 1))
  (
    e=0
    timeout "$frist" bash -euo pipefail -c "$befehl" > "$w/$i.aus" 2>&1 < /dev/null || e=$?
    echo "$e $((SECONDS - start))" > "$w/$i.ergebnis"
  ) &
done
wait
rot=0
i=0
for befehl in "$@"; do
  i=$((i + 1))
  read -r e dauer < "$w/$i.ergebnis" 2>/dev/null || { e="ohne Ergebnis"; dauer="?"; }
  echo "::group::$befehl ($dauer s)"
  cat "$w/$i.aus" 2>/dev/null || true
  echo "::endgroup::"
  if [ "$e" != 0 ]; then
    [ "$e" != 124 ] || e="nach $frist s abgebrochen"
    echo "::error title=gleichzeitig::rot ($e): $befehl"
    rot=1
  fi
done
exit "$rot"
