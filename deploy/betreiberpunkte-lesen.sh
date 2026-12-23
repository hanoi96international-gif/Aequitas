#!/usr/bin/env bash
# Nur lesend: Punkte aus docs/OFFEN.md, die nur auf C1 zu sehen sind (A8 bis
# A10, A16). Laeuft in lage-c1.yml. Das Actions-Log ist oeffentlich: Ausgegeben
# werden Ports, Anzahlen, "gesetzt" oder "FEHLT", zwei Schalter und ob ein
# Schluessel eingetragen ist, nie der Wert eines Schluessels, eines Tokens
# oder einer Adresse. Was sich nicht lesen laesst, heisst "NICHT LESBAR" und
# nie "0", "FEHLT" oder "nicht gesetzt".
set -uo pipefail

echo "--- A8: Wer nimmt auf 8080, 80 und 443 an? ---"
# docker-proxy auf [::] heisst: Anfragen ueber IPv6 kommen beim Container vom
# Gateway des Docker-Netzes an, nicht mit der Adresse des Absenders. Lauscht
# ein Dienst auf einer bestimmten Adresse, steht nur "feste Adresse" da.
if lauscher=$(ss -Hltnp 'sport = :8080 or sport = :80 or sport = :443' 2>/dev/null) && [ -n "$lauscher" ]; then
  printf '%s\n' "$lauscher" | awk '{
    port = $4; sub(/.*:/, "", port)
    wo = substr($4, 1, length($4) - length(port) - 1)
    if (wo != "0.0.0.0" && wo != "[::]" && wo != "*" && wo != "127.0.0.1" && wo != "[::1]")
      wo = (wo ~ /^\[/) ? "feste IPv6-Adresse" : "feste IPv4-Adresse"
    print "  " wo ":" port "  " (/"docker-proxy"/ ? "docker-proxy" : "anderer Dienst")
  }' | sort -u
else
  echo "  NICHT LESBAR"
fi

# Umgebung eines Containers; scheitert, wenn sie nicht lesbar oder leer ist.
umgebung() {
  local env
  env=$(docker inspect "$1" --format '{{range .Config.Env}}{{println .}}{{end}}' 2>/dev/null) && [ -n "$env" ] && printf '%s\n' "$env"
}
wert() { sed -n "s/^$2=//p" <<< "$1" | tail -1; } # Umgebung, Name
# Oeffentlicher Schluessel, mit dem ein Dienst heute unterschreibt, vom Dienst
# selbst aus seinem geheimen abgeleitet.
schluessel_von() { docker exec "$1" python -c "from app import $2 as m; print(m.public_key_hex() or '')" 2>/dev/null; }

env_coordinator=$(umgebung aequitas-coordinator)
env_matching=$(umgebung aequitas-matching)
env_node=$(umgebung aequitas-node)

echo "--- A9 und A16: Register ---"
# A9: Zu einem Schluessel kleiner Ordnung gibt es Unterschriften, die ohne
# geheimen Schluessel gelten. Neue Eintragungen weist der Knoten ab; hier geht
# es um alte Zeilen. Verglichen wird ohne das Vorzeichenbit, auch mit den
# Schreibweisen y = p und y = p + 1.
# A16: Steht der heutige Schluessel jedes Dienstes im Register, und zwar unter
# der Betreiber-Wallet, die am Dienst eingestellt ist?
if zeilen=$(docker exec -e PGOPTIONS='-c default_transaction_read_only=on' aequitas-postgres \
    psql -U postgres -d aequitas -t -A -F '|' -c \
    "SELECT 'coordinator_keys', COALESCE(public_key, ''), COALESCE(human_wallet, '') FROM coordinator_keys
     UNION ALL SELECT 'validator_keys', COALESCE(personhood_key, ''), COALESCE(human_wallet, '') FROM validator_keys" 2>/dev/null); then
  printf '%s\n' "$zeilen" |
    C_KEY=$(schluessel_von aequitas-coordinator bio_attestation) V_KEY=$(schluessel_von aequitas-matching attest_sign) \
    C_WALLET=$(wert "$env_coordinator" COORDINATOR_BETREIBER_WALLET) V_WALLET=$(wert "$env_matching" VALIDATOR_BETREIBER_WALLET) \
    python3 -c '
import os, re, sys
P = 2**255 - 19
ORD8 = ["26e8958fc2b227b045c3f489f2ef98f0d5dfac05d3c63339b13802886d53fc05",
        "c7176a703d4dd84fba3c0b760d10670f2a2053fa2c39ccc64ec7fd7792ac037a"]
KLEIN = {0, 1, P - 1, P, P + 1} | {int.from_bytes(bytes.fromhex(h), "little") for h in ORD8}
HEX = re.compile("[0-9a-f]{64}")
register = {"coordinator_keys": [], "validator_keys": []}
for zeile in sys.stdin:
    t, _, rest = zeile.rstrip("\n").partition("|")
    if t in register:
        key, _, wallet = rest.rpartition("|")
        register[t].append((key, wallet.lower()))
for t, eintraege in register.items():
    leer = form = klein = 0
    for key, _ in eintraege:
        if key == "":
            leer += 1
        elif not HEX.fullmatch(key):
            form += 1
        elif int.from_bytes(bytes.fromhex(key), "little") % 2**255 in KLEIN:
            klein += 1
    print(f"  {t}: {len(eintraege)} Zeilen, {leer} ohne Schluessel, {form} mit falscher Form, {klein} KLEINER ORDNUNG")
for t, kurz in (("coordinator_keys", "C"), ("validator_keys", "V")):
    key, betreiber = os.environ[kurz + "_KEY"].strip(), os.environ[kurz + "_WALLET"].strip().lower()
    wallets = [w for k, w in register[t] if k == key]
    if not HEX.fullmatch(key):
        lage = "NICHT LESBAR"
    elif not wallets:
        lage = "NICHT EINGETRAGEN"
    elif not betreiber:
        lage = "eingetragen, Betreiber-Wallet am Dienst nicht lesbar oder leer"
    elif set(wallets) == {betreiber}:
        lage = "eingetragen unter der Betreiber-Wallet"
    elif betreiber in wallets:
        lage = "eingetragen unter der Betreiber-Wallet und unter einer ANDEREN Wallet"
    else:
        lage = "eingetragen unter einer ANDEREN Wallet"
    print(f"  {t}: heutiger Schluessel des Dienstes: {lage}")
' 2>/dev/null || echo "  NICHT AUSGEWERTET"
else
  echo "  NICHT LESBAR"
fi

echo "--- A10 und A16: Einstellungen (nur gesetzt oder FEHLT) ---"
zeige() { # Container, Umgebung, Namen
  local c=$1 env=$2 n; shift 2
  [ -n "$env" ] || { echo "  $c: NICHT LESBAR"; return; }
  for n in "$@"; do
    if [ -n "$(wert "$env" "$n")" ]; then echo "  $c: $n gesetzt"; else echo "  $c: $n FEHLT"; fi
  done
}
zeige aequitas-coordinator "$env_coordinator" COORDINATOR_BETREIBER_WALLET
zeige aequitas-matching "$env_matching" VALIDATOR_BETREIBER_WALLET MPC_CLIENT_TOKEN
zeige aequitas-node "$env_node" PROOF_SERVER_URLS CHAIN_SERVICE_TOKEN MPC_CLIENT_TOKEN
[ -z "$env_node" ] || for n in AEQUITAS_BEOBACHTER MPC_REQUIRED; do
  wert=$(wert "$env_node" "$n")
  case "$wert" in
    "") echo "  aequitas-node: $n nicht gesetzt" ;;
    0|1|true|false|an|aus|ja|nein) echo "  aequitas-node: $n=$wert" ;;
    *) echo "  aequitas-node: $n gesetzt, unerwarteter Wert (nicht gezeigt)" ;;
  esac
done
exit 0
