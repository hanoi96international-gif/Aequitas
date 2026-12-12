#!/usr/bin/env bash
# Findet der Knoten seinen eigenen Proxy? (docs/OFFEN.md Nr. 133 und E9)
# Laeuft ueber .github/neustart/fern.sh aus deploy-c1.yml auf C1 (als root),
# nach der Nachkontrolle des Deploys (deploy/pruefe-knoten.sh).
#
# Der Knoten glaubt X-Forwarded-For nur einer Verbindung von Loopback oder
# vom eigenen Proxy (x/humanity/keeper/vertrauter_proxy.go). Der eigene Proxy
# steht in VERTRAUTER_PROXY: durch Komma getrennt, Leerraum um die Eintraege
# und leere Eintraege weggelassen, hoechstens acht. Ist die Variable leer oder
# fehlt sie, gilt der Containername aequitas-caddy. IP-Adressen gelten ohne
# Aufloesen, Namen loest der DNS des Docker-Netzes auf. Laesst sich ein Name
# nicht aufloesen, zaehlen alle Nutzer hinter dem Proxy unter einer Adresse
# und laufen gemeinsam in die Grenzen je Absender.
#
# Dieses Skript nimmt die Eintraege genauso, aus der Umgebung des laufenden
# Containers aequitas-node. Es liest dort nur diese eine Variable; die
# uebrigen tragen Geheimnisse und werden nie ausgegeben. Geprueft wird:
#   1. Jeder Eintrag, der keine IP-Adresse ist, ist ein gueltiger Name und im
#      Container mit "getent hosts" aufloesbar, je Name in hoechstens
#      PROXY_FRIST Sekunden (Vorgabe 15).
#   2. Der Knoten selbst meldet in seinem Log seit dem Start zuletzt nicht
#      "eigener Proxy nicht aufloesbar". Es zaehlen nur Zeilen, die wie seine
#      Meldungen beginnen ("[GRENZE] ⚠ eigener Proxy nicht aufloesbar" bzw.
#      "[GRENZE] ✓ eigener Proxy wieder aufloesbar"), nicht derselbe Text
#      mitten in einer anderen Zeile. Er loest erst auf, wenn eine Anfrage
#      ueber den Proxy kommt; fehlt die Meldung, zaehlt nur Punkt 1.
# Rot (Ende 1) ist es auch, wenn der Container nicht laeuft, seine Umgebung
# oder sein Log nicht lesbar ist, kein Eintrag bleibt oder python3 fehlt.
# deploy-c1.yml nimmt in diesem Fall nichts zurueck: Ein fehlender Name
# haengt nicht an der Version, das vorige Image saehe ihn genauso wenig.
set -euo pipefail
KNOTEN=aequitas-node
STANDARD=aequitas-caddy
HOECHSTENS=8                  # proxyNamenHoechstens im Knoten
FRIST="${PROXY_FRIST:-15}"    # nur scripts/test_proxy_aufloesbar.sh setzt PROXY_FRIST
[[ "$FRIST" =~ ^[1-9][0-9]?$ ]] || FRIST=15

abhilfe() {
  echo "Abhilfe (E9): den Namen des Proxy-Containers mit 'docker ps' suchen. Er muss im Netz"
  echo "aequitas-net haengen ('docker network connect aequitas-net NAME'). Sonst in"
  echo "deploy/validator/.env VERTRAUTER_PROXY auf diesen Namen oder seine feste Adresse"
  echo "setzen. Danach den Deploy wiederholen; erst dann gilt die neue Umgebung im Knoten."
}
rot() { echo "::error::$*"; abhilfe; exit 1; }
# Werte fuers Log: nur harmlose Zeichen, begrenzte Laenge.
zeigen() { printf '%s' "$1" | tr -cd '0-9A-Za-z._:-' | cut -c1-64; }
# Leerraum am Anfang und Ende entfernen (wie strings.TrimSpace fuer ASCII).
trimmen() {
  local s="$1"
  s="${s#"${s%%[![:space:]]*}"}"
  s="${s%"${s##*[![:space:]]}"}"
  printf '%s' "$s"
}

command -v python3 >/dev/null 2>&1 || rot "python3 fehlt auf C1, die Eintraege in VERTRAUTER_PROXY sind nicht pruefbar"
# ist_ip WERT: wie net.ParseIP im Knoten, also IPv4 ohne fuehrende Nullen
# (auch am Ende einer IPv6-Adresse) oder IPv6 ohne Zone. Fuehrende Nullen
# lehnt die Funktion selbst ab: ipaddress nimmt sie vor Python 3.9.5 an, und
# dann gaelte hier als feste Adresse, was der Knoten als Namen aufloesen will.
ist_ip() {
  python3 -I -c '
import ipaddress, sys
s = sys.argv[1]
v4 = s.rsplit(":", 1)[-1]
if "." in v4 and any(len(t) > 1 and t.startswith("0") for t in v4.split(".")):
    sys.exit(1)
try:
    ipaddress.ip_address(s)
except ValueError:
    sys.exit(1)
sys.exit(1 if "%" in s else 0)
' "$1" </dev/null
}

[ "$(docker inspect "$KNOTEN" --format '{{.State.Running}}' 2>/dev/null </dev/null || true)" = true ] \
  || rot "Container $KNOTEN laeuft nicht"
ENV_ROH=$(docker inspect "$KNOTEN" --format '{{range .Config.Env}}{{println .}}{{end}}' 2>/dev/null </dev/null) \
  || rot "Umgebung von $KNOTEN nicht lesbar"
# Wie os.Getenv im Knoten: Der erste Eintrag der Variable gilt.
ROH=$(awk 'index($0, "VERTRAUTER_PROXY=") == 1 { print substr($0, 18); exit }' <<<"$ENV_ROH")
unset ENV_ROH
if [ -z "$(trimmen "$ROH")" ]; then
  ROH=$STANDARD
  echo "VERTRAUTER_PROXY fehlt oder ist leer: es gilt $STANDARD"
fi

IFS=',' read -r -a TEILE <<<"$ROH"
N=0
FEHLT=0
for t in "${TEILE[@]}"; do
  e=$(trimmen "$t")
  [ -n "$e" ] || continue
  if [ "$N" -ge "$HOECHSTENS" ]; then
    echo "Hinweis: Eintraege nach dem achten nimmt der Knoten nicht (ab $(zeigen "$e"))"
    break
  fi
  N=$((N + 1))
  if ist_ip "$e"; then
    echo "feste Adresse $e: gilt ohne Aufloesen"
    continue
  fi
  if ! [[ "$e" =~ ^[A-Za-z0-9_][A-Za-z0-9_.-]*$ ]] || [ "${#e}" -gt 253 ]; then
    echo "::error::kein gueltiger Name in VERTRAUTER_PROXY: '$(zeigen "$e")'"
    FEHLT=1
    continue
  fi
  adr=""
  if aus=$(timeout "$FRIST" docker exec "$KNOTEN" getent hosts "$e" 2>/dev/null </dev/null); then
    adr=$(awk 'NR == 1 { print $1 }' <<<"$aus")
  fi
  if [ -n "$adr" ] && ist_ip "$adr"; then
    echo "aufloesbar: $e -> $adr"
  else
    echo "::error::$e ist im Container $KNOTEN nicht aufloesbar (getent hosts)"
    FEHLT=1
  fi
done
[ "$N" -gt 0 ] || rot "VERTRAUTER_PROXY hat keinen Eintrag: der Knoten glaubt keinem Proxy"

# Der Blick des Knotens selbst: seine letzte Meldung zum eigenen Proxy seit
# dem Start dieses Containers.
START=$(docker inspect "$KNOTEN" --format '{{.State.StartedAt}}' 2>/dev/null </dev/null) \
  || rot "Startzeit von $KNOTEN nicht lesbar"
LOG=$(mktemp)
trap 'rm -f "$LOG"' EXIT
timeout 60 docker logs --since "$START" "$KNOTEN" >"$LOG" 2>&1 </dev/null \
  || rot "Log von $KNOTEN nicht lesbar"
LETZTE=$(grep -aE '^\[GRENZE\] (⚠|✓) eigener Proxy (nicht|wieder) aufloesbar' "$LOG" | tail -n 1 || true)
case "$LETZTE" in
  "") echo "Der Knoten meldet seit seinem Start keinen Fehler beim Aufloesen seines Proxys";;
  "[GRENZE] ✓ eigener Proxy wieder aufloesbar"*) echo "Der Knoten meldet: eigener Proxy wieder aufloesbar";;
  *)
    echo "::error::Der Knoten meldet seit seinem Start zuletzt: $(printf '%s' "$LETZTE" | tr -cd '0-9A-Za-z ._:()/,-' | cut -c1-300)"
    FEHLT=1;;
esac

if [ "$FEHLT" != 0 ]; then
  abhilfe
  exit 1
fi
echo "C1 findet seinen Proxy ($N Eintraege)."
