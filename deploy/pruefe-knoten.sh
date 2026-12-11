#!/usr/bin/env bash
# Antwortet der Knoten, und steigt seine Hoehe? (Aufruf: pruefe-knoten.sh URL [COMMIT])
# Gleiche Pruefung wie in den frueheren deploy-contabo*.yml.
# Mit COMMIT (40 Hexzeichen, nach einem Deploy) muss git_commit aus
# /api/status dessen Anfang sein (deploy-c1.sh stempelt sieben Zeichen, der
# Knoten meldet hoechstens acht). Ohne COMMIT prueft das Skript nur Antwort
# und Hoehe, so fuer die Aufrufer ohne Deploy und nach einer Ruecknahme.
set -uo pipefail
BASE="$1"
SOLL="${2:-}"
if [ -n "$SOLL" ] && ! [[ "$SOLL" =~ ^[0-9a-f]{40}$ ]]; then
  echo "FEHLER: erwarteter Commit ist kein voller Commit (40 Hexzeichen)"; exit 1
fi
up=""
for i in $(seq 1 30); do
  code=$(curl -s -m 10 -o /dev/null -w '%{http_code}' "$BASE/api/health/combined" || echo 000)
  [ "$code" = 200 ] && { up=yes; echo "antwortet (Versuch $i)"; break; }
  echo "warte auf Antwort ($i/30, zuletzt HTTP $code)"; sleep 10
done
[ -n "$up" ] || { echo "FEHLER: kein 200 von $BASE/api/health/combined in 5 Minuten"; exit 1; }
if [ -n "$SOLL" ]; then
  # Kurz nach dem Start nennt der Knoten unter Last noch kein git_commit.
  g=""
  for i in $(seq 1 10); do
    g=$(curl -s -m 25 "$BASE/api/status" | jq -r '.git_commit // empty' 2>/dev/null || true)
    [ -n "$g" ] && break
    sleep 10
  done
  if [[ "$g" =~ ^[0-9a-f]{7,8}$ ]] && [ "${SOLL:0:${#g}}" = "$g" ]; then
    echo "Stand $g passt zu ${SOLL:0:7}"
  else
    echo "FEHLER: der Knoten meldet den Stand $(printf '%s' "${g:-keinen}" | tr -cd '0-9A-Za-z._-' | cut -c1-40), erwartet ${SOLL:0:7}"; exit 1
  fi
fi
hoehe() { curl -s -m 25 "$BASE/api/status" | jq -r '.height // empty' 2>/dev/null; }
h0=""
for i in $(seq 1 21); do
  h=$(hoehe || true)
  case "$h" in ''|*[!0-9]*) echo "Probe $i: keine Hoehe";;
    *) if [ -z "$h0" ]; then h0=$h; echo "Probe $i: Ausgangshoehe $h0"
       elif [ "$h" -gt "$h0" ]; then echo "Probe $i: $h0 -> $h -- laeuft"; exit 0
       else echo "Probe $i: noch $h"; fi;;
  esac
  sleep 30
done
echo "FEHLER: Hoehe steigt nicht (Ausgang ${h0:-keine})"; exit 1
