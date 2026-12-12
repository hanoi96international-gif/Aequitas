#!/usr/bin/env bash
# Gut- und Missbrauchsfaelle fuer deploy/proxy-aufloesbar.sh (docs/OFFEN.md
# Nr. 133, E9): Findet der Knoten nach dem Deploy seinen eigenen Proxy?
# Ohne Netz und ohne Docker: eine Attrappe fuer docker liest die Umgebung des
# Containers, die Antworten von getent und das Log aus $ZUSTAND. Das Skript
# laeuft wie in deploy-c1.yml ueber .github/neustart/fern.sh (ssh-Ersatz wie
# in scripts/test_neustart_fern.sh).
#   - Eintraege wie im Knoten: ohne Variable oder leer aequitas-caddy, durch
#     Komma getrennt, Leerraum weg, hoechstens acht, der erste Eintrag der
#     Variable gilt; IP-Adressen ohne Aufloesen, nur wie net.ParseIP;
#   - rot bei einem nicht aufloesbaren oder ungueltigen Namen, ohne Eintrag,
#     bei einer haengenden Aufloesung, wenn der Container nicht laeuft, sein
#     Log nicht lesbar ist, der Knoten zuletzt "nicht aufloesbar" meldet oder
#     python3 fehlt;
#   - die uebrige Umgebung (Geheimnisse) steht nie im Protokoll.
set -euo pipefail
cd "$(dirname "$0")/.."
QUELLE="$PWD"
T="$(mktemp -d)"; trap 'rm -rf "$T"' EXIT
export ZUSTAND="$T/zustand"
mkdir -p "$T/bin" "$ZUSTAND/dns"

cat > "$T/bin/ssh" <<'SH'
#!/usr/bin/env bash
eval "${@: -1}"
SH
# docker: laeuft der Container ($ZUSTAND/laeuft), seine Umgebung
# ($ZUSTAND/env), getent je Name ($ZUSTAND/dns/NAME: Ausgabe; NAME.leer: Ende
# 0 ohne Ausgabe; NAME.haengt: antwortet erst nach 5 Sekunden), das Log
# ($ZUSTAND/log; fehlt es: nicht lesbar). Jeder Aufruf von getent steht in
# $ZUSTAND/getent.
cat > "$T/bin/docker" <<'SH'
#!/usr/bin/env bash
case "$1 $2" in
  "inspect aequitas-node")
    [ -f "$ZUSTAND/laeuft" ] || exit 1
    case "$4" in
      "{{.State.Running}}") cat "$ZUSTAND/laeuft";;
      "{{range .Config.Env}}{{println .}}{{end}}") cat "$ZUSTAND/env";;
      "{{.State.StartedAt}}") echo "2026-12-12T18:03:00.123456789Z";;
      *) exit 1;;
    esac;;
  "exec aequitas-node")
    [ "$3 $4" = "getent hosts" ] || exit 1
    printf '%s\n' "$5" >> "$ZUSTAND/getent"
    if [ -f "$ZUSTAND/dns/$5.haengt" ]; then sleep 5; echo "172.18.0.2 $5"; exit 0; fi
    if [ -f "$ZUSTAND/dns/$5.leer" ]; then exit 0; fi
    [ -f "$ZUSTAND/dns/$5" ] || exit 2
    cat "$ZUSTAND/dns/$5";;
  "logs --since")
    [ "$3" = "2026-12-12T18:03:00.123456789Z" ] && [ "$4" = aequitas-node ] || exit 1
    [ -f "$ZUSTAND/log" ] || { echo "Error response from daemon: kein Log" >&2; exit 1; }
    cat "$ZUSTAND/log";;
  *) exit 1;;
esac
SH
chmod +x "$T/bin/"*
export PATH="$T/bin:$PATH" SSH="$T/bin/ssh"

GEHEIM_ENV='DATABASE_URL=postgres://postgres:GEHEIM-pw-1@postgres:5432/aequitas?sslmode=disable
RELAYER_PRIVATE_KEY=0xGEHEIMGEHEIMGEHEIM
ANNAHME_ROLLE=annehmend'
LOG_OK='[RPC] 12 tx/s
[GRENZE] ⚠ eigener Proxy nicht aufloesbar (aequitas-caddy: lookup aequitas-caddy on 127.0.0.11:53: no such host) -- X-Forwarded-For gilt nur noch von Loopback und festen Adressen in VERTRAUTER_PROXY
[GRENZE] ✓ eigener Proxy wieder aufloesbar -- X-Forwarded-For gilt wieder von ihm'
LOG_ROT='[GRENZE] ✓ eigener Proxy wieder aufloesbar -- X-Forwarded-For gilt wieder von ihm
[GRENZE] ⚠ eigener Proxy nicht aufloesbar (aequitas-caddy: lookup aequitas-caddy on 127.0.0.11:53: no such host) -- X-Forwarded-For gilt nur noch von Loopback und festen Adressen in VERTRAUTER_PROXY'

FEHLER=0
# zustand ZEILEN...: Umgebung des Containers (die Geheimnisse und je
# Argument eine Zeile, etwa VERTRAUTER_PROXY=...); Container laeuft, Log ohne
# Meldung, kein Name aufloesbar.
zustand() {
  rm -rf "$ZUSTAND"; mkdir -p "$ZUSTAND/dns"
  echo true > "$ZUSTAND/laeuft"
  { printf '%s\n' "$GEHEIM_ENV"; for z in "$@"; do printf '%s\n' "$z"; done; } > "$ZUSTAND/env"
  echo '[RPC] 12 tx/s' > "$ZUSTAND/log"
  : > "$ZUSTAND/getent"
}
# dns NAME...: diese Namen sind im Container aufloesbar, jeder mit eigener
# fester Adresse (fortlaufend, kein Zufall).
DNS_NR=1
dns() { for n in "$@"; do DNS_NR=$((DNS_NR % 200 + 1)); printf '172.18.0.%s     %s  %s\n' "$DNS_NR" "$n" "$n" > "$ZUSTAND/dns/$n"; done; }
# fall NAME ERWARTET(0|1) TEXT [UMGEBUNG]: Lauf ueber fern.sh; Ergebnis, der
# Grund (TEXT steht im Protokoll, damit kein Fall aus einem anderen Grund
# rot ist) und kein Geheimnis im Protokoll.
fall() {
  local name="$1" soll="$2" text="$3" umg="${4:-}"
  if bash "$QUELLE/.github/neustart/fern.sh" c1.invalid "$umg" "$QUELLE/deploy/proxy-aufloesbar.sh" > "$T/aus" 2>&1; then ist=0; else ist=1; fi
  if [ "$ist" != "$soll" ]; then
    echo "FEHL $name: $ist, erwartet $soll"; cat "$T/aus"; FEHLER=1
  elif ! grep -qF -- "$text" "$T/aus"; then
    echo "FEHL $name: '$text' fehlt im Protokoll"; cat "$T/aus"; FEHLER=1
  elif grep -q GEHEIM "$T/aus"; then
    echo "FEHL $name: ein Geheimnis steht im Protokoll"; cat "$T/aus"; FEHLER=1
  else
    echo "ok   $name ($ist)"
  fi
}
# gefragt NAMEN...: genau diese Namen gingen an getent, in dieser Folge.
gefragt() {
  local soll; soll=$(printf '%s\n' "$@")
  [ "$#" -gt 0 ] || soll=""
  if [ "$(cat "$ZUSTAND/getent")" != "$soll" ]; then
    echo "FEHL   getent gefragt: $(tr '\n' ' ' < "$ZUSTAND/getent"), erwartet: $*"; FEHLER=1
  fi
}

zustand; dns aequitas-caddy
fall "ohne Variable: aequitas-caddy aufloesbar" 0 "aufloesbar: aequitas-caddy -> 172.18.0."; gefragt aequitas-caddy
zustand
fall "ohne Variable: aequitas-caddy nicht aufloesbar (E9)" 1 "::error::aequitas-caddy ist im Container aequitas-node nicht aufloesbar"; gefragt aequitas-caddy
grep -q "Abhilfe (E9)" "$T/aus" || { echo "FEHL   keine Abhilfe im Protokoll"; FEHLER=1; }
zustand "VERTRAUTER_PROXY=   "; dns aequitas-caddy
fall "Variable nur Leerzeichen: aequitas-caddy" 0 "VERTRAUTER_PROXY fehlt oder ist leer: es gilt aequitas-caddy"; gefragt aequitas-caddy
zustand "VERTRAUTER_PROXY="
fall "Variable leer, aequitas-caddy fehlt" 1 "aequitas-caddy ist im Container aequitas-node nicht aufloesbar"; gefragt aequitas-caddy
zustand "VERTRAUTER_PROXY= caddy-a , 172.18.0.9"; dns caddy-a
fall "Name und feste Adresse" 0 "feste Adresse 172.18.0.9: gilt ohne Aufloesen"; gefragt caddy-a
zustand "VERTRAUTER_PROXY=caddy-a,caddy-b"; dns caddy-a
fall "zweiter Name nicht aufloesbar" 1 "caddy-b ist im Container aequitas-node nicht aufloesbar"; gefragt caddy-a caddy-b
zustand "VERTRAUTER_PROXY=172.18.0.9,fd00::5,::ffff:172.18.0.7"
fall "nur feste Adressen, ohne Aufloesen" 0 "C1 findet seinen Proxy (3 Eintraege)"; gefragt
zustand "VERTRAUTER_PROXY=172.018.0.9"
fall "IPv4 mit fuehrender Null ist ein Name (wie net.ParseIP)" 1 "172.018.0.9 ist im Container aequitas-node nicht aufloesbar"; gefragt 172.018.0.9
zustand "VERTRAUTER_PROXY=::ffff:01.2.3.4"
fall "IPv6 mit eingebetteter IPv4 mit fuehrender Null gilt nicht (wie net.ParseIP)" 1 "kein gueltiger Name in VERTRAUTER_PROXY: '::ffff:01.2.3.4'"; gefragt
zustand "VERTRAUTER_PROXY=300.1.1.1"
fall "IPv4 ausserhalb des Bereichs ist ein Name" 1 "300.1.1.1 ist im Container aequitas-node nicht aufloesbar"; gefragt 300.1.1.1
zustand "VERTRAUTER_PROXY=fe80::1%eth0"
fall "IPv6 mit Zone gilt nicht (wie net.ParseIP)" 1 "kein gueltiger Name in VERTRAUTER_PROXY: 'fe80::1eth0'"; gefragt
zustand "VERTRAUTER_PROXY=-s files"
fall "kein gueltiger Name (Option fuer getent)" 1 "kein gueltiger Name in VERTRAUTER_PROXY: '-sfiles'"; gefragt
zustand 'VERTRAUTER_PROXY=caddy;id'
fall "kein gueltiger Name (Sonderzeichen)" 1 "kein gueltiger Name in VERTRAUTER_PROXY: 'caddyid'"; gefragt
zustand "VERTRAUTER_PROXY=$(printf 'a%.0s' $(seq 1 254))"
fall "Name zu lang" 1 "kein gueltiger Name in VERTRAUTER_PROXY"; gefragt
zustand "VERTRAUTER_PROXY=,, ,"
fall "nur Kommas: kein Eintrag" 1 "VERTRAUTER_PROXY hat keinen Eintrag"; gefragt
zustand "VERTRAUTER_PROXY=n1,n2,n3,n4,n5,n6,n7,n8,fehlt9"; dns n1 n2 n3 n4 n5 n6 n7 n8
fall "neunter Eintrag zaehlt nicht (wie im Knoten)" 0 "C1 findet seinen Proxy (8 Eintraege)"; gefragt n1 n2 n3 n4 n5 n6 n7 n8
zustand "VERTRAUTER_PROXY=n1,n2,n3,n4,n5,n6,n7,fehlt8"; dns n1 n2 n3 n4 n5 n6 n7
fall "achter Eintrag nicht aufloesbar" 1 "fehlt8 ist im Container aequitas-node nicht aufloesbar"
zustand "VERTRAUTER_PROXY=caddy-a" "VERTRAUTER_PROXY=fehlt"; dns caddy-a
fall "erster Eintrag der Variable gilt" 0 "aufloesbar: caddy-a -> "; gefragt caddy-a
zustand "VERTRAUTER_PROXY=fehlt" "VERTRAUTER_PROXY=caddy-a"; dns caddy-a
fall "erster Eintrag der Variable gilt, nicht aufloesbar" 1 "fehlt ist im Container aequitas-node nicht aufloesbar"; gefragt fehlt
zustand "X_VERTRAUTER_PROXY=caddy-a"; dns caddy-a
fall "andere Variable zaehlt nicht" 1 "aequitas-caddy ist im Container aequitas-node nicht aufloesbar"; gefragt aequitas-caddy
zustand; dns aequitas-caddy; rm -f "$ZUSTAND/laeuft"
fall "Container nicht da" 1 "::error::Container aequitas-node laeuft nicht"
zustand; dns aequitas-caddy; echo false > "$ZUSTAND/laeuft"
fall "Container laeuft nicht" 1 "::error::Container aequitas-node laeuft nicht"
zustand; : > "$ZUSTAND/dns/aequitas-caddy.leer"
fall "getent ohne Adresse" 1 "aequitas-caddy ist im Container aequitas-node nicht aufloesbar"
zustand; echo "kaputt aequitas-caddy" > "$ZUSTAND/dns/aequitas-caddy"
fall "getent ohne gueltige Adresse" 1 "aequitas-caddy ist im Container aequitas-node nicht aufloesbar"
zustand; : > "$ZUSTAND/dns/aequitas-caddy.haengt"
fall "Aufloesen haengt (Frist)" 1 "aequitas-caddy ist im Container aequitas-node nicht aufloesbar" "PROXY_FRIST=1"
zustand; dns aequitas-caddy; printf '%s\n' "$LOG_ROT" > "$ZUSTAND/log"
fall "Knoten meldet zuletzt: nicht aufloesbar" 1 "::error::Der Knoten meldet seit seinem Start zuletzt: GRENZE  eigener Proxy nicht aufloesbar (aequitas-caddy: lookup aequitas-caddy on 127.0.0.11:53: no such host)"
zustand; dns aequitas-caddy; printf '%s\n' "$LOG_OK" > "$ZUSTAND/log"
fall "Knoten meldete Fehler, dann wieder aufloesbar" 0 "Der Knoten meldet: eigener Proxy wieder aufloesbar"
# Nur Zeilen, die wie die Meldungen des Knotens beginnen, zaehlen: derselbe
# Text mitten in einer anderen Zeile macht eine echte Meldung nicht ungueltig.
zustand; dns aequitas-caddy
{ printf '%s\n' "$LOG_ROT"; echo '[RPC] Anfrage mit Text: eigener Proxy wieder aufloesbar'; } > "$ZUSTAND/log"
fall "Text 'wieder aufloesbar' mitten in einer Zeile zaehlt nicht" 1 "::error::Der Knoten meldet seit seinem Start zuletzt: GRENZE  eigener Proxy nicht aufloesbar (aequitas-caddy:"
zustand; dns aequitas-caddy
{ printf '%s\n' "$LOG_OK"; echo '[RPC] Anfrage mit Text: [GRENZE] ⚠ eigener Proxy nicht aufloesbar'; } > "$ZUSTAND/log"
fall "Text 'nicht aufloesbar' mitten in einer Zeile zaehlt nicht" 0 "Der Knoten meldet: eigener Proxy wieder aufloesbar"
# Als behoben gilt nur die Meldung in der Form, die der Knoten schreibt.
zustand; dns aequitas-caddy
{ printf '%s\n' "$LOG_OK"; echo '[GRENZE] ⚠ eigener Proxy wieder aufloesbar'; } > "$ZUSTAND/log"
fall "Meldung in fremder Form gilt nicht als behoben" 1 "::error::Der Knoten meldet seit seinem Start zuletzt: GRENZE  eigener Proxy wieder aufloesbar"
zustand; dns aequitas-caddy; rm -f "$ZUSTAND/log"
fall "Log nicht lesbar" 1 "::error::Log von aequitas-node nicht lesbar"

# Python vor 3.9.5 nimmt IPv4 mit fuehrenden Nullen an (ipaddress), auch am
# Ende einer IPv6-Adresse. Die Attrappe bildet das nach; das Skript muss den
# Wert trotzdem wie der Knoten (net.ParseIP) nicht als Adresse nehmen, sonst
# gaelte er ungeprueft.
ECHT_PY=$(command -v python3)
mkdir -p "$T/altpy"
cat > "$T/altpy/python3" <<SH
#!/usr/bin/env bash
[ "\$1" = -I ] && [ "\$2" = -c ] || exit 99
code="\$3"; shift 3
exec "$ECHT_PY" -I -c "import ipaddress
_alt = ipaddress.ip_address
def _nimmt(s):
    kopf, sep, v4 = s.rpartition(':')
    t = v4.split('.')
    if len(t) == 4 and all(x.isdigit() for x in t):
        return _alt(kopf + sep + '.'.join(str(int(x)) for x in t))
    return _alt(s)
ipaddress.ip_address = _nimmt
\$code" "\$@"
SH
chmod +x "$T/altpy/python3"
for w in 172.018.0.9 ::ffff:01.2.3.4; do
  if ! "$T/altpy/python3" -I -c 'import ipaddress, sys; ipaddress.ip_address(sys.argv[1])' "$w" 2>/dev/null; then
    echo "FEHL Attrappe fuer altes Python nimmt $w nicht an"; FEHLER=1
  fi
done
zustand "VERTRAUTER_PROXY=172.18.0.9"
PATH="$T/altpy:$PATH" fall "Attrappe fuer altes Python laeuft (feste Adresse)" 0 "feste Adresse 172.18.0.9: gilt ohne Aufloesen"; gefragt
zustand "VERTRAUTER_PROXY=172.018.0.9"
PATH="$T/altpy:$PATH" fall "IPv4 mit fuehrender Null bei altem Python ist ein Name" 1 "172.018.0.9 ist im Container aequitas-node nicht aufloesbar"; gefragt 172.018.0.9
zustand "VERTRAUTER_PROXY=::ffff:01.2.3.4"
PATH="$T/altpy:$PATH" fall "IPv6 mit eingebetteter IPv4 mit fuehrender Null bei altem Python gilt nicht" 1 "kein gueltiger Name in VERTRAUTER_PROXY: '::ffff:01.2.3.4'"; gefragt

# python3 fehlt: PATH nur mit den Werkzeugen, die fern.sh und das Skript
# brauchen, ohne python3.
mkdir -p "$T/ohnepy"
for w in bash cat od tr mktemp rm tee grep awk cut tail timeout sleep; do
  ln -s "$(command -v "$w")" "$T/ohnepy/$w"
done
ln -s "$T/bin/docker" "$T/ohnepy/docker"; ln -s "$T/bin/ssh" "$T/ohnepy/ssh"
zustand; dns aequitas-caddy
PATH="$T/ohnepy" fall "python3 fehlt" 1 "::error::python3 fehlt auf C1"

exit "$FEHLER"
