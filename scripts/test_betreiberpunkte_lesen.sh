#!/usr/bin/env bash
# Missbrauchstest fuer deploy/betreiberpunkte-lesen.sh: Es findet jeden
# Schluessel kleiner Ordnung (auch in nicht-kanonischer Schreibweise), meldet
# eine gescheiterte Abfrage statt "0" und gibt nie einen Wert aus -- das Log
# von lage-c1.yml ist oeffentlich. docker und ss sind Attrappen.
set -uo pipefail
cd "$(dirname "$0")/.."
T="$(mktemp -d)"; trap 'rm -rf "$T"' EXIT
fehler=0
cat > "$T/docker" <<'X'
#!/usr/bin/env bash
case "$1" in
  exec) [ -z "${DB_KAPUTT:-}" ] || exit 1; cat "$T/zeilen" ;;
  inspect) [ -f "$T/env-$2" ] || exit 1; cat "$T/env-$2" ;;
  *) exit 1 ;;
esac
X
cat > "$T/ss" <<'X'
#!/usr/bin/env bash
[ -z "${SS_KAPUTT:-}" ] || exit 1
echo 'LISTEN 0 4096 0.0.0.0:8080 0.0.0.0:* users:(("docker-proxy",pid=11,fd=7))'
echo 'LISTEN 0 4096 [::]:8080 [::]:* users:(("docker-proxy",pid=12,fd=7))'
echo 'LISTEN 0 4096 [::]:443 [::]:* users:(("caddy",pid=13,fd=7))'
X
chmod +x "$T/docker" "$T/ss"
export T
lauf() { env "$@" PATH="$T:$PATH" bash deploy/betreiberpunkte-lesen.sh 2>&1; }
hat() { grep -qxF -- "$2" <<< "$3" || { echo "FEHLER: $1: es fehlt '$2'"; fehler=1; }; }
f30=$(printf 'f%.0s' {1..60})
gut1=$(printf 'a1%.0s' {1..32}); gut2=$(printf '5e%.0s' {1..32})
klein=(
  "01$(printf '0%.0s' {1..62})" "01$(printf '0%.0s' {1..60})80"
  "$(printf '0%.0s' {1..64})" "$(printf '0%.0s' {1..62})80"
  "ec${f30}7f" "ec${f30}ff" "ed${f30}7f" "ed${f30}ff" "ee${f30}7f" "ee${f30}ff"
  26e8958fc2b227b045c3f489f2ef98f0d5dfac05d3c63339b13802886d53fc05
  26e8958fc2b227b045c3f489f2ef98f0d5dfac05d3c63339b13802886d53fc85
  c7176a703d4dd84fba3c0b760d10670f2a2053fa2c39ccc64ec7fd7792ac037a
  c7176a703d4dd84fba3c0b760d10670f2a2053fa2c39ccc64ec7fd7792ac03fa
)
geheim=GEHEIM_7c1f
printf 'COORDINATOR_BETREIBER_WALLET=0x%s\nTOKEN=%s\n' "$geheim" "$geheim" > "$T/env-aequitas-coordinator"
printf 'MPC_CLIENT_TOKEN=%s\nVALIDATOR_BETREIBER_WALLET=\n' "$geheim" > "$T/env-aequitas-matching"
printf 'CHAIN_SERVICE_TOKEN=%s\nMPC_REQUIRED=false\nAEQUITAS_BEOBACHTER=%s\n' "$geheim" "$geheim" > "$T/env-aequitas-node"

# Gutfall: keine Funde, leerer Eintrag und falsche Form getrennt gezaehlt.
printf 'coordinator_keys %s\nvalidator_keys %s\nvalidator_keys \nvalidator_keys %s\n' "$gut1" "$gut2" "${gut2^^}" > "$T/zeilen"
aus=$(lauf X=1)
hat Gutfall "  coordinator_keys: 1 Zeilen, 0 ohne Schluessel, 0 mit falscher Form, 0 KLEINER ORDNUNG" "$aus"
hat Gutfall "  validator_keys: 3 Zeilen, 1 ohne Schluessel, 1 mit falscher Form, 0 KLEINER ORDNUNG" "$aus"
hat Ports "  [::]:8080  docker-proxy" "$aus"
hat Ports "  [::]:443  anderer Dienst" "$aus"
hat Einstellung "  aequitas-coordinator: COORDINATOR_BETREIBER_WALLET gesetzt" "$aus"
hat "leer gilt als fehlend" "  aequitas-matching: VALIDATOR_BETREIBER_WALLET FEHLT" "$aus"
hat Einstellung "  aequitas-node: PROOF_SERVER_URLS FEHLT" "$aus"
hat Schalter "  aequitas-node: MPC_REQUIRED=false" "$aus"
hat Schalter "  aequitas-node: AEQUITAS_BEOBACHTER gesetzt, unerwarteter Wert (nicht gezeigt)" "$aus"
for w in "$geheim" "$gut1" "$gut2"; do
  ! grep -qiF -- "$w" <<< "$aus" || { echo "FEHLER: ein Wert steht im Log"; fehler=1; }
done

# Jeder Schluessel kleiner Ordnung einzeln, in jedem der beiden Register.
for k in "${klein[@]}"; do
  printf 'coordinator_keys %s\nvalidator_keys %s\n' "$k" "$k" > "$T/zeilen"
  aus=$(lauf X=1)
  hat "$k" "  coordinator_keys: 1 Zeilen, 0 ohne Schluessel, 0 mit falscher Form, 1 KLEINER ORDNUNG" "$aus"
  hat "$k" "  validator_keys: 1 Zeilen, 0 ohne Schluessel, 0 mit falscher Form, 1 KLEINER ORDNUNG" "$aus"
done

# Gescheiterte Abfragen melden sich, statt wie "nichts gefunden" auszusehen.
aus=$(lauf DB_KAPUTT=1 SS_KAPUTT=1)
[ "$(grep -cxF '  NICHT LESBAR' <<< "$aus")" = 2 ] || { echo "FEHLER: gescheiterte Abfrage nicht gemeldet"; fehler=1; }
! grep -q 'KLEINER ORDNUNG' <<< "$aus" || { echo "FEHLER: Zahlen trotz gescheiterter Abfrage"; fehler=1; }
rm "$T/env-aequitas-coordinator"
hat "ohne Container" "  aequitas-coordinator: nicht vorhanden" "$(lauf X=1)"

[ "$fehler" = 0 ] && echo "test_betreiberpunkte_lesen: in Ordnung (${#klein[@]} Schluessel kleiner Ordnung)"
exit "$fehler"
