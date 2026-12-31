#!/usr/bin/env bash
# Missbrauchs- und Gutfaelle fuer deploy/validator/stichtag-pruefen.sh mit einem
# kleinen HTTP-Server, der einen Knoten des Netzes spielt. Der Stichtag des
# Ordners wird in einer Kopie gesetzt, das Repo bleibt unberuehrt.
set -euo pipefail
cd "$(dirname "$0")/.."
D=$(mktemp -d); trap 'kill ${PID:-} 2>/dev/null || true; rm -rf "$D"' EXIT
mkdir -p "$D/netz/api" "$D/repo/deploy/validator" "$D/repo/x/humanity/keeper"
cp deploy/validator/stichtag-pruefen.sh "$D/repo/deploy/validator/"
WURZEL="$D/repo/x/humanity/keeper/quanten_w_wurzel.go"
. scripts/testserver.sh
testserver_starten "$D/netz"
J=1800000000          # jetzt
T=$((J + 86400))      # ein Stichtag morgen
hier() { # wert der Konstante im Ordner
  sed "s/^const quantenWJeEintragAbUnix int64 = .*/const quantenWJeEintragAbUnix int64 = $1/" x/humanity/keeper/quanten_w_wurzel.go > "$WURZEL"
  grep -q "^const quantenWJeEintragAbUnix int64 = $1\$" "$WURZEL" || { echo "FEHLER: Stichtag im Ordner nicht gesetzt"; exit 1; }
}
lauf() { # status-inhalt erwartung [text in der meldung]
  local e
  printf '%s' "$1" > "$D/netz/api/status"
  if (cd "$D" && bash repo/deploy/validator/stichtag-pruefen.sh "http://127.0.0.1:$PORT" "$J") >/dev/null 2>"$D/meldung"; then e=ok; else e=halt; fi
  [ "$e" = "$2" ] || { echo "FEHLER: $1 -> $e, erwartet $2"; cat "$D/meldung"; exit 1; }
  [ -z "${3:-}" ] || grep -q "$3" "$D/meldung" || { echo "FEHLER: $1: Meldung ohne '$3'"; cat "$D/meldung"; exit 1; }
  echo "ok: ${1:0:70} -> $e"
}
netz() { printf '{"quanten_w":{"ab":1794934800,"je_eintrag_ab":%s}}' "$1"; }
SCHLAFEND='{"quanten_w":{"ab":1794934800}}'

echo "== Ordner schlafend (alter Stand)"
hier math.MaxInt64
lauf "$SCHLAFEND" ok
lauf "$(netz "$T")" halt "git pull"                       # alter Ordner, Stichtag morgen
lauf "$(netz $((J + 864000)))" halt "git pull"            # auch zehn Tage vorher
lauf "$(netz $((J - 60)))" halt "git pull"                # schon umgestellt
echo "== Ordner mit Stichtag"
hier "$T"
lauf "$(netz "$T")" ok
lauf "$(netz $((T + 1)))" halt "git pull"                 # verschoben
lauf "$(netz $((T + 1)))" halt "neuer als das Netz"      # hilft git pull nicht: warten
lauf "$SCHLAFEND" ok                                      # Netz rollt noch aus
hier $((J + 21600)); lauf "$SCHLAFEND" ok                 # genau der Vorlauf
hier $((J + 21599)); lauf "$SCHLAFEND" halt "noch nicht"  # eine Sekunde zu wenig
hier $((J - 60)); lauf "$SCHLAFEND" halt "noch nicht"     # vorbei, Netz ohne ihn
lauf "$(netz $((J - 60)))" ok                             # beide umgestellt
echo "== unlesbar, haelt an"
hier "$T"
for w in null true false 0 -5 1.5 "\"$T\"" "[$T]" 1000000000000 99999999999999999999; do lauf "$(netz "$w")" halt "nicht lesbar"; done
hier math.MaxInt64
lauf '{}' halt "nicht lesbar"                             # Notantwort: nie als schlafend gelesen
lauf '{"quanten_w":{}}' halt "nicht lesbar"
lauf '{"quanten_w":{"ab":true}}' halt "nicht lesbar"
lauf '{"quanten_w":{"ab":"1794934800"}}' halt "nicht lesbar"
lauf '[]' halt "nicht lesbar"
lauf 'kein json' halt "nicht lesbar"
lauf '' halt "nicht lesbar"
rm "$D/netz/api/status"
if bash "$D/repo/deploy/validator/stichtag-pruefen.sh" "http://127.0.0.1:$PORT" "$J" 2>"$D/meldung"; then echo "FEHLER: ohne Antwort erlaubt"; exit 1; fi
grep -q "antwortet nicht" "$D/meldung"; echo "ok: keine Antwort -> halt"
head -c 2000000 /dev/zero | tr '\0' ' ' > "$D/netz/api/status"; printf '%s' "$SCHLAFEND" >> "$D/netz/api/status"
if bash "$D/repo/deploy/validator/stichtag-pruefen.sh" "http://127.0.0.1:$PORT" "$J" 2>/dev/null; then echo "FEHLER: 2 MB erlaubt"; exit 1; fi
echo "ok: Antwort ueber 1 MB -> halt"
printf '%s' "$SCHLAFEND" > "$D/netz/api/status"
for z in '' 'const quantenWJeEintragAbUnix int64 = 0' 'const quantenWJeEintragAbUnix int64 = 17e9' "// const quantenWJeEintragAbUnix int64 = $T" "const quantenWJeEintragAbUnix int64 = $T
const quantenWJeEintragAbUnix int64 = $T"; do
  printf '%s\n' "$z" > "$WURZEL"; lauf "$SCHLAFEND" halt "in diesem Ordner"
done
rm "$WURZEL"; lauf "$SCHLAFEND" halt "in diesem Ordner"

echo "== ohne URL fragt es das echte Netz"
printf '#!/bin/sh\necho "$@" > "%s"\nexit 7\n' "$D/curl-aufruf" > "$D/curl"; chmod +x "$D/curl"
hier math.MaxInt64
if PATH="$D:$PATH" bash "$D/repo/deploy/validator/stichtag-pruefen.sh" 2>"$D/meldung"; then echo "FEHLER: ohne Antwort erlaubt"; exit 1; fi
grep -q ' https://aequitas.digital/api/status$' "$D/curl-aufruf" || { echo "FEHLER: ohne URL nicht das Netz gefragt: $(cat "$D/curl-aufruf")"; exit 1; }
echo "ok: voreingestellt ist https://aequitas.digital"

echo "== einrichten.sh prueft vor dem Bauen"
P=$(grep -n '^bash ./stichtag-pruefen.sh "${AEQUITAS_NETZ:-https://aequitas.digital}"$' deploy/validator/einrichten.sh | cut -d: -f1 || true)
B=$(grep -n 'docker compose build$' deploy/validator/einrichten.sh | head -1 | cut -d: -f1 || true)
[ -n "$P" ] && [ -n "$B" ] && [ "$P" -lt "$B" ] || { echo "FEHLER: einrichten.sh baut, ohne vorher zu pruefen"; exit 1; }
grep -q '^set -euo pipefail$' deploy/validator/einrichten.sh || { echo "FEHLER: einrichten.sh liefe nach einem Halt weiter"; exit 1; }
echo "ok: Pruefung in Zeile $P, Bauen in Zeile $B"
# Jeder Befehl der Anleitungen und der Skripte, mit dem jemand einen weiteren
# Validator baut, prueft vorher.
P=$(grep -n '^bash ./stichtag-pruefen.sh$' deploy/neuer-server.sh | cut -d: -f1 || true)
B=$(grep -n 'docker compose build$' deploy/neuer-server.sh | cut -d: -f1 || true)
[ -n "$P" ] && [ -n "$B" ] && [ "$P" -lt "$B" ] && grep -q '^set -euo pipefail$' deploy/neuer-server.sh || { echo "FEHLER: neuer-server.sh baut, ohne vorher zu pruefen"; exit 1; }
BAUT=$(grep -rlE 'docker compose .*up -d --build' deploy build/node_guide.py docs/VALIDATOR_EINRICHTEN.md | sort | while read -r f; do
  # Endet eine Zeile mit &&, gehoert die naechste dazu.
  sed -e ':a' -e '/&&$/{N;s/\n/ /;ba' -e '}' "$f" | grep -E 'docker compose .*up -d --build' | sed "s|^|$f: |"
done)
[ "$(wc -l <<<"$BAUT")" -ge 7 ] || { echo "FEHLER: Befehle zum Bauen nicht gefunden: $BAUT"; exit 1; }
OHNE=$(grep -v 'bash stichtag-pruefen.sh && docker compose' <<<"$BAUT" || true)
[ -z "$OHNE" ] || { echo "FEHLER: baut ohne Pruefung: $OHNE"; exit 1; }
echo "ok: alle $(wc -l <<<"$BAUT") Befehle zum Bauen pruefen vorher"
echo "ALLE FAELLE OK"
