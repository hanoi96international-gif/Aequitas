#!/usr/bin/env bash
# Missbrauchstest fuer deploy/betreiberpunkte-lesen.sh: Es findet jeden
# Schluessel kleiner Ordnung (auch in nicht-kanonischer Schreibweise), meldet
# "NICHT LESBAR", statt eine gescheiterte Abfrage wie einen guten Zustand
# aussehen zu lassen, und gibt nie einen Wert aus -- das Log von lage-c1.yml
# ist oeffentlich. docker und ss sind Attrappen: Die Abfrage laeuft wirklich,
# in einer SQLite-Datei, die nur zum Lesen offen ist; ss filtert nach den
# Ports aus dem Aufruf. Unbekannte Aufrufe scheitern.
set -uo pipefail
cd "$(dirname "$0")/.."
T="$(mktemp -d)"; trap 'rm -rf "$T"' EXIT
fehler=0
cat > "$T/docker" <<'X'
#!/usr/bin/env python3
import os, sqlite3, sys
T, a = os.environ["T"], sys.argv[1:]
def datei(name):
    try:
        return open(f"{T}/{name}").read()
    except OSError:
        sys.exit(1)
PSQL = ["exec", "-e", "PGOPTIONS=-c default_transaction_read_only=on", "aequitas-postgres",
        "psql", "-U", "postgres", "-d", "aequitas", "-t", "-A", "-F", "|", "-c"]
MODUL = {"aequitas-coordinator": "bio_attestation", "aequitas-matching": "attest_sign"}
if a[:-1] == PSQL and "DB_KAPUTT" not in os.environ:
    for z in sqlite3.connect(f"file:{T}/register.db?mode=ro", uri=True).execute(a[-1]):
        print("|".join(z))
elif a[0] == "exec" and a[1] in MODUL and a[2:] == ["python", "-c",
        f"from app import {MODUL[a[1]]} as m; print(m.public_key_hex() or '')"]:
    print(datei("key-" + a[1]))
elif a[0] == "inspect" and a[2:] == ["--format", "{{range .Config.Env}}{{println .}}{{end}}"]:
    print(datei("env-" + a[1]))
else:
    sys.exit(1)
X
cat > "$T/ss" <<'X'
#!/usr/bin/env bash
[ -z "${SS_KAPUTT:-}" ] && [ "$1" = -Hltnp ] || exit 1
while read -r zeile; do
  port=${zeile%% *}
  case " $2 " in *"sport = :$port "*) printf '%s\n' "LISTEN 0 4096 ${zeile#* }" ;; esac
done <<'Z'
8080 0.0.0.0:8080 0.0.0.0:* users:(("docker-proxy",pid=11,fd=7))
8080 [::]:8080 [::]:* users:(("docker-proxy",pid=12,fd=7))
8080 203.0.113.7:8080 0.0.0.0:* users:(("docker-proxy",pid=14,fd=7))
80 *:80 *:* users:(("caddy",pid=13,fd=6))
443 [::]:443 [::]:* users:(("caddy",pid=13,fd=7))
443 [2001:db8::7]:443 [::]:* users:(("caddy",pid=13,fd=8))
443 127.0.0.1:443 0.0.0.0:* users:(("caddy",pid=13,fd=9))
22 0.0.0.0:22 0.0.0.0:* users:(("sshd",pid=15,fd=3))
Z
X
chmod +x "$T/docker" "$T/ss"
export T
lauf() { env "$@" PATH="$T:$PATH" bash deploy/betreiberpunkte-lesen.sh 2>&1; }
melde() { echo "FEHLER: $*"; fehler=1; }
hat() { grep -qxF -- "$2" <<< "$3" || melde "$1: es fehlt '$2'"; }
hat_nicht() { ! grep -qiF -- "$2" <<< "$3" || melde "$1: '$2' steht da"; }
# Fuellt die Register: je Argument "c|v Schluessel Wallet"; "-" heisst NULL.
register() {
  rm -f "$T/register.db"
  printf '%s\n' "$@" | python3 -c '
import os, sqlite3, sys
db = sqlite3.connect(os.environ["T"] + "/register.db")
db.execute("CREATE TABLE coordinator_keys (public_key TEXT, human_wallet TEXT, url TEXT, human_signature TEXT, key_signature TEXT)")
db.execute("CREATE TABLE validator_keys (signing_address TEXT, human_wallet TEXT, personhood_key TEXT)")
for t, key, wallet in (z.split() for z in sys.stdin):
    key = None if key == "-" else key
    if t == "c":
        db.execute("INSERT INTO coordinator_keys (public_key, human_wallet) VALUES (?, ?)", (key, wallet))
    else:
        db.execute("INSERT INTO validator_keys VALUES (?, ?, ?)", ("0xsigning", wallet, key))
db.commit()'
}
f30=$(printf 'f%.0s' {1..60})
gut1=$(printf 'a1%.0s' {1..32}); gut2=$(printf '5e%.0s' {1..32}); gut3=$(printf '7c%.0s' {1..32})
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
betreiber=0xAbCd000000000000000000000000000000000001; fremd=0x00000000000000000000000000000000000000ff
grund() { # setzt Umgebungen und heutige Schluessel auf den Gutfall
  printf 'COORDINATOR_BETREIBER_WALLET=%s\nTOKEN=%s\n' "$betreiber" "$geheim" > "$T/env-aequitas-coordinator"
  printf 'MPC_CLIENT_TOKEN=%s\nVALIDATOR_BETREIBER_WALLET=%s\n' "$geheim" "$betreiber" > "$T/env-aequitas-matching"
  printf 'PROOF_SERVER_URLS=%s\nCHAIN_SERVICE_TOKEN=%s\nMPC_CLIENT_TOKEN=%s\n' "$geheim" "$geheim" "$geheim" > "$T/env-aequitas-node"
  echo "$gut1" > "$T/key-aequitas-coordinator"; echo "$gut2" > "$T/key-aequitas-matching"
  register "c $gut1 $betreiber" "v $gut2 ${betreiber,,}" "v - $fremd" "v ${gut2^^} $fremd"
}
C="  coordinator_keys: heutiger Schluessel des Dienstes:"; V="  validator_keys: heutiger Schluessel des Dienstes:"

# Gutfall: keine Funde, leerer Eintrag und falsche Form getrennt gezaehlt.
grund; aus=$(lauf X=1)
hat Gutfall "  coordinator_keys: 1 Zeilen, 0 ohne Schluessel, 0 mit falscher Form, 0 KLEINER ORDNUNG" "$aus"
hat Gutfall "  validator_keys: 3 Zeilen, 1 ohne Schluessel, 1 mit falscher Form, 0 KLEINER ORDNUNG" "$aus"
hat Gutfall "$C eingetragen unter der Betreiber-Wallet" "$aus"
hat Gutfall "$V eingetragen unter der Betreiber-Wallet" "$aus"
ports=$(sed -n '/^--- A8/,/^--- A9/p' <<< "$aus" | grep '^  ')
soll='  *:80  anderer Dienst
  0.0.0.0:8080  docker-proxy
  127.0.0.1:443  anderer Dienst
  [::]:443  anderer Dienst
  [::]:8080  docker-proxy
  feste IPv4-Adresse:8080  docker-proxy
  feste IPv6-Adresse:443  anderer Dienst'
[ "$(LC_ALL=C sort <<< "$ports")" = "$(LC_ALL=C sort <<< "$soll")" ] || melde "Ports: $ports"
for z in "coordinator: COORDINATOR_BETREIBER_WALLET" "matching: VALIDATOR_BETREIBER_WALLET" "matching: MPC_CLIENT_TOKEN" \
    "node: PROOF_SERVER_URLS" "node: CHAIN_SERVICE_TOKEN" "node: MPC_CLIENT_TOKEN"; do
  hat Einstellung "  aequitas-$z gesetzt" "$aus"
done
hat Schalter "  aequitas-node: AEQUITAS_BEOBACHTER nicht gesetzt" "$aus"
hat Schalter "  aequitas-node: MPC_REQUIRED nicht gesetzt" "$aus"
hat_nicht Gutfall "NICHT LESBAR" "$aus"; hat_nicht Gutfall FEHLT "$(grep -v '^---' <<< "$aus")"
kein_wert() { for w in "$geheim" "$gut1" "$gut2" "$gut3" "$betreiber" "$fremd" 203.0.113.7 2001:db8; do hat_nicht "Wert im Log" "$w" "$1"; done; }
kein_wert "$aus"

# Leer oder nicht da gilt als fehlend; Schalter werden gemeldet, wie sie sind.
echo 'X=1' > "$T/env-aequitas-coordinator"; echo 'VALIDATOR_BETREIBER_WALLET=' > "$T/env-aequitas-matching"
printf 'AEQUITAS_BEOBACHTER=1\nMPC_REQUIRED=%s\n' "$geheim" > "$T/env-aequitas-node"
aus=$(lauf X=1)
for z in "coordinator: COORDINATOR_BETREIBER_WALLET" "matching: VALIDATOR_BETREIBER_WALLET" "matching: MPC_CLIENT_TOKEN" \
    "node: PROOF_SERVER_URLS" "node: CHAIN_SERVICE_TOKEN" "node: MPC_CLIENT_TOKEN"; do
  hat Einstellung "  aequitas-$z FEHLT" "$aus"
done
hat Schalter "  aequitas-node: AEQUITAS_BEOBACHTER=1" "$aus"
hat Schalter "  aequitas-node: MPC_REQUIRED gesetzt, unerwarteter Wert (nicht gezeigt)" "$aus"
hat "ohne Wallet" "$C eingetragen, Betreiber-Wallet am Dienst nicht lesbar oder leer" "$aus"
hat "ohne Wallet" "$V eingetragen, Betreiber-Wallet am Dienst nicht lesbar oder leer" "$aus"
kein_wert "$aus"

# Der heutige Schluessel: unter fremder Wallet, gar nicht, im falschen Register.
grund; register "c $gut1 $fremd" "v $gut2 $fremd"; aus=$(lauf X=1)
hat "fremde Wallet" "$C eingetragen unter einer ANDEREN Wallet" "$aus"
hat "fremde Wallet" "$V eingetragen unter einer ANDEREN Wallet" "$aus"
# Zweimal eingetragen: validator_keys laesst denselben personhood_key mehrfach zu.
register "c $gut1 $betreiber" "c $gut1 $betreiber" "v $gut2 $betreiber" "v $gut2 $fremd"; aus=$(lauf X=1)
hat doppelt "$C eingetragen unter der Betreiber-Wallet" "$aus"
hat doppelt "$V eingetragen unter der Betreiber-Wallet und unter einer ANDEREN Wallet" "$aus"
register "v $gut2 $fremd" "v $gut2 $betreiber"; aus=$(lauf X=1)
hat doppelt "$V eingetragen unter der Betreiber-Wallet und unter einer ANDEREN Wallet" "$aus"
register "c $gut2 $betreiber" "v $gut1 $betreiber" "c $gut3 $betreiber"; aus=$(lauf X=1)
hat "falsches Register" "$C NICHT EINGETRAGEN" "$aus"
hat "falsches Register" "$V NICHT EINGETRAGEN" "$aus"
register "c $gut1 $betreiber" "v - $betreiber"; rm "$T/key-aequitas-coordinator"; echo > "$T/key-aequitas-matching"; aus=$(lauf X=1)
hat "ohne Schluessel" "$C NICHT LESBAR" "$aus"
hat "ohne Schluessel" "$V NICHT LESBAR" "$aus"

# Jeder Schluessel kleiner Ordnung einzeln, in jedem der beiden Register.
for k in "${klein[@]}"; do
  register "c $k $fremd" "v $k $fremd"; aus=$(lauf X=1)
  hat "$k" "  coordinator_keys: 1 Zeilen, 0 ohne Schluessel, 0 mit falscher Form, 1 KLEINER ORDNUNG" "$aus"
  hat "$k" "  validator_keys: 1 Zeilen, 0 ohne Schluessel, 0 mit falscher Form, 1 KLEINER ORDNUNG" "$aus"
done

# Nichts lesbar: Jeder Abschnitt sagt es, keiner nennt eine Zahl oder einen Schalter.
grund; rm "$T"/env-*; aus=$(lauf DB_KAPUTT=1 SS_KAPUTT=1)
[ "$(grep -v '^---' <<< "$aus")" = '  NICHT LESBAR
  NICHT LESBAR
  aequitas-coordinator: NICHT LESBAR
  aequitas-matching: NICHT LESBAR
  aequitas-node: NICHT LESBAR' ] || melde "gescheiterte Abfragen: $aus"
# Die Auswertung selbst scheitert; ihre Fehlermeldung mit allen Werten bleibt weg.
grund; printf '#!/bin/sh\n{ env; cat; } >&2\nexit 1\n' > "$T/python3"; chmod +x "$T/python3"
sed -i "1s|.*|#!$(command -v python3)|" "$T/docker"
aus=$(lauf X=1); hat Auswertung "  NICHT AUSGEWERTET" "$aus"; hat_nicht Auswertung "KLEINER ORDNUNG" "$aus"; kein_wert "$aus"

[ "$fehler" = 0 ] && echo "test_betreiberpunkte_lesen: in Ordnung (${#klein[@]} Schluessel kleiner Ordnung)"
exit "$fehler"
