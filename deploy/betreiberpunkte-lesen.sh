#!/usr/bin/env bash
# Nur lesend: Punkte aus docs/OFFEN.md, die nur auf C1 zu sehen sind (A8 bis
# A10, A16). Laeuft in lage-c1.yml. Das Actions-Log ist oeffentlich: Ausgegeben
# werden Ports, Anzahlen, "gesetzt" oder "FEHLT" und zwei Schalter, nie der
# Wert eines Schluessels, eines Tokens oder einer Adresse.
set -uo pipefail

echo "--- A8: Wer nimmt auf 8080, 80 und 443 an? ---"
# docker-proxy auf [::] heisst: Anfragen ueber IPv6 kommen beim Container vom
# Gateway des Docker-Netzes an, nicht mit der Adresse des Absenders.
if lauscher=$(ss -Hltnp 'sport = :8080 or sport = :80 or sport = :443' 2>/dev/null) && [ -n "$lauscher" ]; then
  printf '%s\n' "$lauscher" | awk '{ print "  " $4 "  " (/"docker-proxy"/ ? "docker-proxy" : "anderer Dienst") }' | sort -u
else
  echo "  NICHT LESBAR"
fi

echo "--- A9: Schluessel kleiner Ordnung in den Registern ---"
# Zu einem solchen Schluessel gibt es Unterschriften, die ohne geheimen
# Schluessel gelten. Neue Eintragungen weist der Knoten ab; hier geht es um
# alte Zeilen. Verglichen wird ohne das Vorzeichenbit, auch mit den
# Schreibweisen y = p und y = p + 1.
if zeilen=$(docker exec aequitas-postgres psql -U postgres -d aequitas -v ON_ERROR_STOP=1 -t -A -F ' ' -c \
    "SELECT 'coordinator_keys', COALESCE(public_key, '') FROM coordinator_keys
     UNION ALL SELECT 'validator_keys', COALESCE(personhood_key, '') FROM validator_keys" 2>/dev/null); then
  printf '%s\n' "$zeilen" | python3 -c '
import re, sys
P = 2**255 - 19
ORD8 = ["26e8958fc2b227b045c3f489f2ef98f0d5dfac05d3c63339b13802886d53fc05",
        "c7176a703d4dd84fba3c0b760d10670f2a2053fa2c39ccc64ec7fd7792ac037a"]
KLEIN = {0, 1, P - 1, P, P + 1} | {int.from_bytes(bytes.fromhex(h), "little") for h in ORD8}
zahl = {t: [0, 0, 0, 0] for t in ("coordinator_keys", "validator_keys")}
for zeile in sys.stdin:
    teile = zeile.rstrip("\n").split(" ")
    if teile[0] not in zahl:
        continue
    z, key = zahl[teile[0]], " ".join(teile[1:])
    z[0] += 1
    if key == "":
        z[1] += 1
    elif not re.fullmatch("[0-9a-f]{64}", key):
        z[2] += 1
    elif int.from_bytes(bytes.fromhex(key), "little") % 2**255 in KLEIN:
        z[3] += 1
for t, (n, leer, form, klein) in zahl.items():
    print(f"  {t}: {n} Zeilen, {leer} ohne Schluessel, {form} mit falscher Form, {klein} KLEINER ORDNUNG")
' || echo "  NICHT AUSGEWERTET"
else
  echo "  NICHT LESBAR"
fi

echo "--- A10 und A16: Einstellungen (nur gesetzt oder FEHLT) ---"
zeige() { # Container, Namen
  local c=$1 env n; shift
  env=$(docker inspect "$c" --format '{{range .Config.Env}}{{println .}}{{end}}' 2>/dev/null) || { echo "  $c: nicht vorhanden"; return; }
  for n in "$@"; do
    if grep -qE "^$n=.+" <<< "$env"; then echo "  $c: $n gesetzt"; else echo "  $c: $n FEHLT"; fi
  done
}
zeige aequitas-coordinator COORDINATOR_BETREIBER_WALLET
zeige aequitas-matching VALIDATOR_BETREIBER_WALLET MPC_CLIENT_TOKEN
zeige aequitas-node PROOF_SERVER_URLS CHAIN_SERVICE_TOKEN MPC_CLIENT_TOKEN
for n in AEQUITAS_BEOBACHTER MPC_REQUIRED; do
  wert=$(docker inspect aequitas-node --format '{{range .Config.Env}}{{println .}}{{end}}' 2>/dev/null | sed -n "s/^$n=//p" | tail -1)
  case "$wert" in
    "") echo "  aequitas-node: $n nicht gesetzt" ;;
    0|1|true|false|an|aus|ja|nein) echo "  aequitas-node: $n=$wert" ;;
    *) echo "  aequitas-node: $n gesetzt, unerwarteter Wert (nicht gezeigt)" ;;
  esac
done
