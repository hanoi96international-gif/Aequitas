#!/usr/bin/env bash
# Missbrauchs- und Gutfaelle fuer .github/neustart/genesis-passt.sh (die
# genesis.json im Repo muss zur LAUFENDEN Kette passen) mit einem kleinen
# HTTP-Server, der eine oder zwei Boxen spielt, und einem Schein-Repo je
# genesis.json. Bis zum 02.12.2026 hatte diese Deploy-Sperre keinen Test
# (docs/ANALYSE_UEBERBLICK_2026-12-02.md, M3).
set -euo pipefail
cd "$(dirname "$0")/.."
WACHE="$PWD/.github/neustart/genesis-passt.sh"
[ -f "$WACHE" ] || { echo "FEHLER: $WACHE fehlt"; exit 1; }
D=$(mktemp -d); trap 'kill $PID 2>/dev/null || true; rm -rf "$D"' EXIT
mkdir -p "$D/a/api" "$D/b/api" "$D/repo"
# Testserver starten und warten, bis er antwortet; ein belegter Port nimmt
# einen anderen (wie scripts/test_pruefer_pq_nicht_verpasst.sh).
for _versuch in 1 2 3 4 5; do
  PORT=$((20000 + RANDOM % 20000))
  (cd "$D" && exec python3 -m http.server "$PORT" --bind 127.0.0.1 >/dev/null 2>&1) & PID=$!
  for _i in $(seq 1 150); do
    curl -s -o /dev/null "http://127.0.0.1:$PORT/" && break 2
    kill -0 "$PID" 2>/dev/null || break
    sleep 0.1
  done
  kill "$PID" 2>/dev/null || true
done
curl -s -o /dev/null "http://127.0.0.1:$PORT/" || { echo "FEHLER: Testserver startet nicht"; exit 1; }
A="http://127.0.0.1:$PORT/a"; B="http://127.0.0.1:$PORT/b"
T=1794758400   # 2026-11-15T16:00:00Z
genesis() { # version-oder-leer zeit
  if [ -n "$1" ]; then
    printf '{"genesis_time":"%s","register_vertrag":{"version":"%s"}}' "$2" "$1" > "$D/repo/genesis.json"
  else
    printf '{"genesis_time":"%s"}' "$2" > "$D/repo/genesis.json"
  fi
}
box() { # a|b inhalt-oder-LOESCHEN
  if [ "$2" = LOESCHEN ]; then rm -f "$D/$1/api/status"; else printf '%s' "$2" > "$D/$1/api/status"; fi
}
lauf() { # erwartung beschreibung url...
  local erw=$1 was=$2; shift 2
  if (cd "$D/repo" && bash "$WACHE" "$@" >/dev/null 2>&1); then e=ok; else e=halt; fi
  [ "$e" = "$erw" ] || { echo "FEHLER: $was -> $e, erwartet $erw"; exit 1; }
  echo "ok: $was -> $e"
}
genesis v8 2026-11-15T16:00:00Z
box a "{\"register_vertrag\":\"v8\",\"netz_kennung\":\"aequitas-1-$T\"}"
lauf ok   "Version und Genesis-Zeit gleich" "$A"
box a "{\"register_vertrag\":\"v7\",\"netz_kennung\":\"aequitas-1-$T\"}"
lauf halt "andere Vertragsversion" "$A"
box a "{\"register_vertrag\":\"v8\",\"netz_kennung\":\"aequitas-1-$((T + 1))\"}"
lauf halt "Genesis-Zeit eine Sekunde anders" "$A"
box a "{\"register_vertrag\":\"v8\",\"netz_kennung\":\"aequitas-1-x$T\"}"
lauf halt "Kennung mit Muell vor der Zeit" "$A"
box a "{\"register_vertrag\":\"v8\"}"
lauf halt "Kennung fehlt (Genesis nicht pruefbar)" "$A"
box a "{\"netz_kennung\":\"aequitas-1-$T\"}"
lauf halt "Vertragsversion fehlt" "$A"
box a 'kein json'
lauf halt "kaputte Antwort" "$A"
box a LOESCHEN
lauf halt "Box antwortet nicht (404)" "$A"
lauf halt "Box gar nicht erreichbar" "http://127.0.0.1:1"
box b "{\"register_vertrag\":\"v8\",\"netz_kennung\":\"aequitas-1-$T\"}"
lauf ok   "erste Box stumm, zweite passt" "$A" "$B"
box a "{\"register_vertrag\":\"v8\"}"
lauf ok   "erste Box ohne Kennung zaehlt nicht, zweite passt" "$A" "$B"
box a "{\"register_vertrag\":\"v7\",\"netz_kennung\":\"aequitas-1-$T\"}"
lauf halt "erste Box antwortet und passt nicht (zweite zaehlt nicht mehr)" "$A" "$B"
genesis "" 2026-11-15T16:00:00Z
box a "{\"register_vertrag\":\"v7\",\"netz_kennung\":\"aequitas-1-$T\"}"
lauf ok   "ohne Version in genesis.json gilt v7" "$A"
box a "{\"register_vertrag\":\"v8\",\"netz_kennung\":\"aequitas-1-$T\"}"
lauf halt "ohne Version in genesis.json gilt v7, Kette hat v8" "$A"
echo "genesis.json im Repo: $(jq -c '{genesis_time, v: (.register_vertrag.version // "v7")}' genesis.json)"
