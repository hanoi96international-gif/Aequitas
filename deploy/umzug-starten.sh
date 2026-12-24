#!/usr/bin/env bash
# Umzug C1, NEUER Server: starten, was auf dem alten lief. Laeuft ueber
# .github/workflows/c1-umzug.yml (phase umziehen und starten), nachdem dort
# geprueft ist, dass der alte Server schweigt.
#
#   MODUS=bereit   VOR dem Anhalten des alten: ist hier alles da? Aendert
#                  nichts. Umgebung: ABBILDER (Ausgabe von umzug-abbilder.sh
#                  MODUS=liste, jetzt gelesen), COMMIT, PLATZ_GB.
#   MODUS=starten  Umgebung: ALT_IP, NEU_IP. Wiederholbar: Laeuft der Knoten
#                  hier schon mit demselben Image, bleibt er unberuehrt, nur
#                  die uebrigen Dienste werden neu angelegt und alles geprueft.
#   MODUS=anhalten  Rueckweg, ERSTER Schritt (bevor der alte Server startet):
#                  alles anhalten und das Ausgepackte ungueltig machen, damit
#                  ein spaeteres starten hier nichts mehr startet.
#
# Warum nicht deploy-c1.yml: Seine Waechter fragen den laufenden Knoten nach
# Genesis und Stichtagen. Nach dem Anhalten laeuft keiner, jeder Waechter
# hielte den Deploy an, und die Kette stuende. Hier startet genau der Stand,
# der auf dem alten Server lief (gleiches Image, gleicher Commit): Es aendert
# sich keine Regel, also gibt es nichts zu bewachen. Der naechste Deploy
# trifft wieder einen laufenden Knoten, und die Waechter gelten wie immer.
#
# Stand des alten Knotens: /root/.umzug/alt-stand, eine Zeile
# "commit hoehe adresse", kurz vor dem Anhalten gelesen (c1-umzug.yml).
# Das Log ist oeffentlich: nur Namen, Hoehen und die Signieradresse.
set -euo pipefail
WURZEL="${AEQUITAS_WURZEL:-/root/Aequitas}"
U="${UMZUG_VERZEICHNIS:-/root/.umzug}"
VAL="$WURZEL/deploy/validator"
halt() { echo "ABBRUCH: $*" >&2; exit 1; }
[ "${MODUS:-}" = anhalten ] || [ -d "$WURZEL/.git" ] || halt "$WURZEL fehlt (erst phase vorbereiten)"
commit_da() {  # voller Commit zu $1, nur wenn er auf main liegt
  [[ "$1" =~ ^[0-9a-f]{7,40}$ ]] || return 1
  git -C "$WURZEL" fetch -q origin main </dev/null || return 1
  local voll
  voll="$(git -C "$WURZEL" rev-parse -q --verify "$1^{commit}")" || return 1
  git -C "$WURZEL" merge-base --is-ancestor "$voll" origin/main || return 1
  echo "$voll"
}
# Immer nur ein Umzugsschritt auf diesem Server: Bricht die Verbindung des
# Runners ab, laeuft ein Skript hier weiter; der naechste Schritt wartet.
sperre() { exec 9>"$U/sperre"; flock -w "${SPERRE_S:-300}" 9 || halt "hier laeuft noch ein anderer Umzugsschritt"; }
# Der Rueckweg wartet nicht (die Kette steht): Er beendet den haengenden
# Schritt und nimmt die Sperre. Kinder (age, tar, docker) erben die offene
# Sperrdatei und werden so mit gefunden. Gleich in umzug-zurueck.sh.
BEENDET=0
sperre_holen() {
  local i pids zeichen=TERM
  for i in $(seq 1 40); do
    pids="$(find /proc/[0-9]*/fd -maxdepth 1 -lname "$1" 2>/dev/null | cut -d/ -f3 | sort -u | tr '\n' ' ' || true)"
    [ -n "${pids// /}" ] || break
    if [ "$i" = 1 ]; then BEENDET=1; echo "Beende einen haengenden Umzugsschritt."; fi
    if [ "$i" = 20 ]; then zeichen=KILL; fi
    if [ "$i" = 1 ] || [ "$i" -ge 20 ]; then kill -"$zeichen" $pids 2>/dev/null || true; fi
    sleep 0.5
  done
  exec 9>"$1"
  flock -w 10 9
}
laeuft() { docker ps --format '{{.Names}}' | grep -qx "$1"; }

case "${MODUS:-}" in
  bereit)
    docker compose version >/dev/null || halt "docker compose fehlt (erst phase vorbereiten)"
    command -v python3 >/dev/null || halt "python3 fehlt"
    [ -e "$U/ausgepackt" ] && halt "hier wurde schon ein Umzug ausgepackt"
    L="$(docker ps -q)" || halt "docker antwortet nicht"
    [ -z "$L" ] || halt "hier laufen schon Container"
    # Fremde Reste nur nach einem Rueckweg: umzug-auspacken.sh raeumt sie dann weg.
    [ -e "$U/zurueckgegeben" ] || [ -z "$(docker ps -aq)$(docker volume ls -q)" ] || halt "hier liegen schon Container oder Volumes"
    [ -n "${ABBILDER:-}" ] || halt "keine Liste der laufenden Images"
    [ -s "$U/abbilder" ] || halt "Images fehlen (erst phase abbilder)"
    [ "$(cat "$U/abbilder")" = "$ABBILDER" ] || halt "die Images hier sind nicht die, die auf dem alten Server laufen (phase abbilder wiederholen)"
    while read -r c _; do
      docker image inspect "umzug/$c:stand" >/dev/null 2>&1 || halt "Image umzug/$c:stand fehlt (phase abbilder wiederholen)"
    done <<<"$ABBILDER"
    commit_da "${COMMIT:-}" >/dev/null || halt "Commit ${COMMIT:-?} des laufenden Knotens liegt nicht auf main"
    # Beim Auspacken liegen die Daten kurz doppelt (Zwischenstand und Ziel).
    [ "$(df -Pk / | awk 'NR==2{print $4}')" -ge "$((${PLATZ_GB:-15} * 1048576))" ] || halt "weniger als ${PLATZ_GB:-15} GB frei"
    for p in ${PORTS:-80 443 8080 4001}; do
      W="$(ss -Hltnp "sport = :$p")"
      [ -z "$W" ] || halt "Port $p ist belegt ($(grep -oE '\(\("[^"]+"' <<<"$W" | tr -d '("' | sort -u | tr '\n' ' '))"
    done
    echo "bereit: $(wc -l <<<"$ABBILDER") Images wie auf dem alten Server, Commit $COMMIT da, Ports frei"
    ;;

  starten)
    sperre
    [[ "${ALT_IP:-}" =~ ^[0-9]{1,3}(\.[0-9]{1,3}){3}$ && "${NEU_IP:-}" =~ ^[0-9]{1,3}(\.[0-9]{1,3}){3}$ && "$ALT_IP" != "$NEU_IP" ]] || halt "ALT_IP/NEU_IP"
    [ -s "$U/ausgepackt" ] || halt "hier ist noch nichts ausgepackt (erst phase umziehen)"
    read -r COMMIT HOEHE ADRESSE < "$U/alt-stand" || halt "$U/alt-stand fehlt"
    [[ "$HOEHE" =~ ^[1-9][0-9]*$ && "$ADRESSE" =~ ^0x[0-9a-f]{40}$ ]] || halt "$U/alt-stand unlesbar"
    VOLL="$(commit_da "$COMMIT")" || halt "Commit $COMMIT liegt nicht auf main"
    # Die alte IP, nur als ganze Adresse (nicht als Teil einer laengeren Zahl).
    M="(^|[^0-9.])${ALT_IP//./\\.}([^0-9]|\$)"
    rm -f "$U/fertig"
    if laeuft aequitas-node; then
      [ "$(docker inspect aequitas-node --format '{{.Image}}')" = "$(docker image inspect umzug/aequitas-node:stand --format '{{.Id}}')" ] || halt "hier laeuft schon ein Knoten mit anderem Stand"
      echo "Der Knoten laeuft hier schon und bleibt unberuehrt."
    else
      git -C "$WURZEL" checkout -q -f main && git -C "$WURZEL" reset -q --hard "$VOLL"
      echo "Stand: ${VOLL:0:7} (wie auf dem alten Server)"

      cd "$VAL"
      [ -s .env ] || halt "$VAL/.env fehlt -- nicht mitgekommen"
      grep -qx 'ANNAHME_ROLLE=annehmend' .env || halt "ANNAHME_ROLLE=annehmend fehlt in .env"
      # Eigene Adresse (SELF_URL u. a.): alte IP gegen neue.
      if grep -qE "$M" .env; then cp .env .env.vor-umzug; chmod 600 .env.vor-umzug; fi
      # -s: eine Zeile ohne "=" (Kommentar) erscheint nicht im Log.
      echo "neue IP in .env: $(grep -E "$M" .env | cut -s -d= -f1 | tr '\n' ' ')"
      sed -E -i ":a;s/$M/\\1$NEU_IP\\2/;ta" .env
      grep -qE "$M" .env && halt "alte IP steht noch in .env"
      # Speichergrenze des Knotens: hoechstens 60 % dieses Servers. Der alte hatte
      # mehr Speicher; mit seiner Grenze koennte das System den Knoten beenden.
      MIB="$(awk '/^MemTotal/{print int($2/1024*6/10)}' "${MEMINFO:-/proc/meminfo}")"
      # Ohne Eintrag gilt die Vorgabe aus docker-compose.yml: 5 GiB.
      grep -q '^GOMEMLIMIT=' .env || printf '\nGOMEMLIMIT=5GiB\n' >> .env
      G="$(sed -nE 's/^GOMEMLIMIT=([0-9]+)GiB$/\1/p' .env | tail -1)"
      if [ -n "$G" ] && [ "$((G * 1024))" -gt "$MIB" ]; then
        sed -E -i "s/^GOMEMLIMIT=.*/GOMEMLIMIT=${MIB}MiB/" .env
        echo "GOMEMLIMIT: ${G}GiB -> ${MIB}MiB (60 % des Speichers hier)"
      fi
      chmod 600 .env

      bash "$WURZEL/deploy/quanten-c1-messverzeichnis.sh" </dev/null
      docker tag umzug/aequitas-node:stand aequitas-node:local
      docker tag umzug/aequitas-postgres:stand postgres:16-alpine
      docker compose config -q </dev/null
      docker compose up -d --no-build --pull never node </dev/null
    fi

    # Der alte Knoten erzeugte nach dem Lesen von HOEHE noch einige Bloecke.
    # Darum muss die Hoehe hier selbst steigen, nicht nur ueber HOEHE liegen.
    S=""; H0=""; gut=0
    for _ in $(seq 1 120); do
      S="$(curl -s -m 5 http://127.0.0.1:8080/api/status || true)"
      H="$(jq -r '.height // empty' <<<"$S" 2>/dev/null || true)"
      if [[ "$H" =~ ^[0-9]+$ ]]; then
        H0="${H0:-$H}"
        if [ "$H" -gt "$HOEHE" ] && [ "$H" -ge $((H0 + 3)) ]; then gut=1; break; fi
      fi
      sleep 5
    done
    [ "$gut" = 1 ] || halt "der Knoten erzeugt keine Bloecke (Hoehe ${H:-keine}, alter Knoten $HOEHE; Rueckweg: phase zurueck)"
    [ "$(jq -r '.validator_address // "" | ascii_downcase' <<<"$S")" = "$ADRESSE" ] || halt "der Knoten hat eine andere Signieradresse (Rueckweg: phase zurueck)"
    G="$(jq -r '.git_commit // ""' <<<"$S")"
    [ -n "$G" ] && [ "${VOLL:0:${#G}}" = "$G" ] || halt "der Knoten meldet einen anderen Stand"
    echo "Knoten laeuft: Hoehe $HOEHE -> $H und steigt, Adresse und Stand wie vorher"

    # Dieselbe IP in den Dateien, aus denen spaetere Workflows die Dienste neu
    # anlegen. Im Log stehen nur die Namen der Dateien.
    for f in /root/*.env /root/.*.env /root/caddy/Caddyfile; do
      if [ -f "$f" ] && grep -qE "$M" "$f"; then
        sed -E -i ":a;s/$M/\\1$NEU_IP\\2/;ta" "$f"; echo "neue IP in $f"
      fi
    done
    REST="$(grep -rlE "$M" /root/*.env /root/.*.env /root/caddy /root/wachhund /etc/aequitas-sicherung 2>/dev/null | tr '\n' ' ' || true)"
    [ -z "$REST" ] || echo "alte IP steht noch in: $REST"

    python3 "$U/dienste.py" "$U/meta/container.json" "$U/meta/gestoppt" "$ALT_IP" "$NEU_IP"

    # Alle Wege durch Caddy pruefen, noch ohne DNS (--resolve auf diesen Server).
    fehlt=0
    for url in https://aequitas.digital/api/status https://proof1.aequitas.digital/health \
               https://proof1.aequitas.digital/matching/health https://proof1.aequitas.digital/coordinator/health; do
      host="$(cut -d/ -f3 <<<"$url")"; c=000
      for _ in $(seq 1 36); do
        c="$(curl -s -o /dev/null -w '%{http_code}' -m 10 --resolve "$host:443:127.0.0.1" "$url" || true)"
        [ "$c" = 200 ] && break; sleep 5
      done
      echo "  $url -> $c"
      [ "$c" = 200 ] || fehlt=1
    done
    docker ps --format '  {{.Names}}  {{.Status}}'
    [ "$fehlt" = 0 ] || halt "die Kette laeuft, aber nicht jeder Dienst antwortet (siehe oben; phase starten wiederholen)"
    date -u +%Y-%m-%dT%H:%M:%SZ > "$U/fertig"  # verlangt c1-umzug.yml phase alt-aus
    echo "Alles laeuft auf dem neuen Server."
    ;;

  anhalten)
    mkdir -p "$U"
    sperre_holen "$(readlink -f "$U")/sperre" || halt "ein anderer Umzugsschritt laesst sich nicht beenden -- den alten Server NICHT starten"
    # Mehrmals: Ein eben beendetes starten kann beim Docker-Dienst noch einen
    # Container in Auftrag gegeben haben.
    for _ in 1 2 3; do
      A="$(docker ps -a --format '{{.Names}}')" || halt "docker antwortet nicht"
      for c in $A; do docker update --restart=no "$c" >/dev/null || true; done
      for c in $(docker ps --format '{{.Names}}'); do docker stop -t 60 "$c" >/dev/null || true; done
      sleep 3
    done
    L="$(docker ps -q)" || halt "docker antwortet nicht"
    [ -z "$L" ] || halt "hier laufen noch Container -- den alten Server NICHT starten"
    # Erst die Marke, dann ungueltig machen: danach verweigert starten.
    date -u +%Y-%m-%dT%H:%M:%SZ > "$U/zurueckgegeben"
    rm -f "$U/ausgepackt" "$U/fertig"
    rm -rf "$U/eingang"  # Klartext eines abgebrochenen Auspackens
    if [ -e "$VAL/.env" ]; then mv "$VAL/.env" "$VAL/.env.zurueckgegeben"; fi
    curl -fsS -m 3 http://127.0.0.1:8080/api/status >/dev/null 2>&1 && halt "der Knoten hier antwortet noch"
    echo "Hier laeuft nichts mehr, und starten ist gesperrt."
    ;;
  *) halt "MODUS: bereit|starten|anhalten" ;;
esac
