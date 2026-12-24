#!/usr/bin/env bash
# Probe des ganzen C1-Umzugs mit echtem Docker: alter Server laeuft -> Images
# und Daten packen -> alles loeschen ("neuer Server") -> auspacken -> starten
# (deploy/umzug-abbilder.sh, -packen, -auspacken, -starten, -dienste, -zurueck).
# Braucht root und einen Docker-Daemon (im CI: sudo). Der Knoten ist eine
# Attrappe mit eigenem Image: /api/status mit steigender Hoehe, Commit fest
# im Image, Adresse aus der .env.
set -euo pipefail
cd "$(dirname "$0")/.."
Q="$PWD"; BB="${BB:-busybox:1.36}"
[ ! -e /root/Aequitas ] || { echo "/root/Aequitas gibt es hier schon -- Probe nicht moeglich"; exit 1; }
T="$(mktemp -d)"
ALT=93.184.216.34; NEU=45.33.32.156; ADR=0x00000000000000000000000000000000000000aa
KETTE="aequitas-node aequitas-postgres"; DIENSTE="aequitas-caddy proof-postgres proof-server"
fehl() { echo "FEHLER: $*"; [ -f "$T/log" ] && tail -20 "$T/log"; exit 1; }
schritt() { echo "== $(date +%T) $*"; }
server_leeren() {
  docker rm -f $KETTE $DIENSTE >/dev/null 2>&1 || true
  docker volume rm validator_pgdata validator_waldata utest_proof >/dev/null 2>&1 || true
  docker network rm aequitas-net >/dev/null 2>&1 || true
  docker images --format '{{.Repository}}:{{.Tag}}' | { grep -E '^(umzug/|bestand/|utest/|aequitas-node:)' || true; } | xargs -r docker rmi -f >/dev/null 2>&1 || true
  rm -rf /root/Aequitas /root/utest-caddy /root/proof-server.env /srv/aequitas-quanten
}
trap 'server_leeren; rm -rf /root/.umzug /root/umzug-probe "$T"' EXIT
rm -rf /root/.umzug

export GIT_CONFIG_GLOBAL=/dev/null GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@t.invalid GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@t.invalid
# curl fuer die Wege durch Caddy: 200, solange der Container laeuft. Alles
# andere (der Knoten auf 127.0.0.1:8080) geht an das echte curl.
mkdir "$T/bin"; ECHT="$(command -v curl)"
cat > "$T/bin/curl" <<SH
#!/usr/bin/env bash
case "\${@: -1}" in
  https://*) docker ps --format '{{.Names}}' | grep -qx aequitas-caddy && printf 200 || { printf 000; exit 7; } ;;
  *) exec "$ECHT" "\$@" ;;
esac
SH
printf '#!/bin/sh\nexec %s 0.2\n' "$(command -v sleep)" > "$T/bin/sleep"
ECHTSCHLAF="$(command -v sleep)"
chmod +x "$T/bin/"*; ALTPFAD="$PATH"; schnell() { PATH="$T/bin:$ALTPFAD" "$@"; }

# Ein Bau mit "FROM" legt das Image nicht unter seinem Namen ab: selbst holen.
docker image inspect "$BB" >/dev/null 2>&1 || docker pull -q "$BB" >/dev/null || fehl "$BB nicht zu holen"

schritt "Repo mit Attrappen"
git init -q --bare -b main "$T/origin.git"; git clone -q "$T/origin.git" "$T/bau" 2>/dev/null
mkdir -p "$T/bau/deploy/validator"
printf '#!/usr/bin/env bash\nmkdir -p /srv/aequitas-quanten\n' > "$T/bau/deploy/quanten-c1-messverzeichnis.sh"
echo '.env*' > "$T/bau/.gitignore"
cat > "$T/bau/deploy/validator/docker-compose.yml" <<'Y'
services:
  postgres:
    image: postgres:16-alpine
    container_name: aequitas-postgres
    restart: unless-stopped
    volumes: [ "pgdata:/daten" ]
    networks: [aequitas-net]
  node:
    build: { context: ../.. }
    image: aequitas-node:local
    container_name: aequitas-node
    restart: unless-stopped
    depends_on: [postgres]
    env_file: .env
    ports: ["8080:8080"]
    volumes: [ "waldata:/data/wal" ]
    networks: [aequitas-net]
volumes: { pgdata: , waldata: }
networks: { aequitas-net: { name: aequitas-net } }
Y
git -C "$T/bau" add -A; git -C "$T/bau" commit -qm A; git -C "$T/bau" push -q origin main
COMMIT="$(git -C "$T/bau" rev-parse --short=7 HEAD)"

bilder() {  # die Images des alten Servers: Knoten mit Commit, Postgres-Attrappe
  mkdir -p "$T/img"
  cat > "$T/img/start.sh" <<'N'
#!/bin/sh
mkdir -p /www/api
h=$(cat /data/wal/hoehe 2>/dev/null || echo 100)
trap 'exit 0' TERM
(cd /www && httpd -f -p 8080) &
while :; do
  [ -e /data/wal/steht ] || h=$((h+1)); echo $h > /data/wal/hoehe
  printf '{"git_commit":"%s","height":%s,"validator_address":"%s"}' "$(cat /stand)" $h "$ADRESSE" > /www/api/neu && mv /www/api/neu /www/api/status
  sleep 1 & wait $!
done
N
  printf 'FROM %s\nRUN echo %s > /stand\nCOPY start.sh /start.sh\nCMD ["sh","/start.sh"]\n' "$BB" "$COMMIT" > "$T/img/Dockerfile"
  docker build -q -t aequitas-node:local "$T/img" >/dev/null
  printf 'FROM %s\nLABEL utest=pg\nCMD ["sh","-c","trap \\"exit 0\\" TERM; echo da > /daten/x; sleep 100000 & wait"]\n' "$BB" | docker build -q -t utest/pg:1 - >/dev/null
  PG_ALT="$(docker image inspect postgres:16-alpine --format '{{.Id}}' 2>/dev/null || true)"
  docker tag utest/pg:1 postgres:16-alpine
}
schritt "Alter Server"
bilder
git clone -q "$T/origin.git" /root/Aequitas
printf 'ANNAHME_ROLLE=annehmend\nSELF_URL=http://%s:8080\nANDERE=1%s\nADRESSE=%s\nGOMEMLIMIT=8GiB\nGEHEIM=a b"c$d\n# privater Kommentar %s\n' "$ALT" "$ALT" "$ADR" "$ALT" > /root/Aequitas/deploy/validator/.env
(cd /root/Aequitas/deploy/validator && docker compose up -d --no-build --pull never node >/dev/null 2>&1) || fehl "alter Server startet nicht"
docker volume create utest_proof >/dev/null
WARTE='trap "exit 0" TERM; sleep 100000 & wait'
docker run -d --name proof-postgres --restart always --network aequitas-net -v utest_proof:/daten "$(docker image inspect "$BB" --format '{{.Id}}')" sh -c "echo wert > /daten/w; $WARTE" >/dev/null
docker run -d --name proof-server --restart unless-stopped --network aequitas-net --log-opt max-size=10m --network-alias beweise --cpus 1.5 -e "KETTE=http://$ALT:8080/x" -e 'G=x y"z$q=1' "$BB" sh -c "$WARTE" >/dev/null
mkdir -p /root/utest-caddy; echo routen > /root/utest-caddy/f; printf 'LISTE=1\nURL=http://%s:8080\n' "$ALT" > /root/proof-server.env; chmod 640 /root/proof-server.env
docker run -d --name aequitas-caddy --restart unless-stopped --network aequitas-net -p 8443:443 -v /root/utest-caddy/f:/f:ro --memory 64m "$BB" sh -c "$WARTE" >/dev/null
for _ in $(seq 1 20); do curl -fsS http://127.0.0.1:8080/api/status >/dev/null 2>&1 && break; sleep 1; done

schritt "Images und Probe"
EMPF="$(MODUS=schluessel bash deploy/umzug-auspacken.sh)"
LISTE="$(MODUS=liste bash deploy/umzug-abbilder.sh)"
[ "$(wc -l <<<"$LISTE")" = 5 ] || fehl "Liste der Images: $LISTE"
MODUS=packen EMPF=age1kurz bash deploy/umzug-abbilder.sh >/dev/null 2>&1 && fehl "ungueltiger Empfaenger angenommen"
MODUS=packen EMPF="$EMPF" bash deploy/umzug-abbilder.sh > "$T/bilder.age" 2>/dev/null || fehl "Images packen"
MODUS=einstellungen EMPF="$EMPF" bash deploy/umzug-abbilder.sh > "$T/einst.age" || fehl "Einstellungen packen"
grep -qa 'KETTE=' "$T/einst.age" && fehl "Einstellungen im Klartext"
docker run -d --name proof-fremd --network aequitas-net --hostname eigen "$BB" sh -c "$WARTE" >/dev/null
docker tag "$BB" umzug/proof-fremd:stand
MODUS=einstellungen EMPF="$EMPF" bash deploy/umzug-abbilder.sh > "$T/einst2.age"; docker rm -f proof-fremd >/dev/null
[[ "$(MODUS=messen EMPF="$EMPF" bash deploy/umzug-packen.sh 2>/dev/null)" =~ ^[1-9][0-9]*$ ]] || fehl "Messen"
[ ! -e /root/.umzug/gestoppt ] && [ "$(docker ps -q | wc -l)" -ge 5 ] || fehl "Messen aendert etwas"
MODUS=probe EMPF="$EMPF" bash deploy/umzug-packen.sh 2>"$T/log1" | MODUS=probe bash deploy/umzug-auspacken.sh 2>"$T/log" || { cat "$T/log1"; fehl "Probe neben laufendem Knoten"; }

schritt "Ernst: Sperre, Rueckweg, Wiederholung"
STAND="$(curl -fsS http://127.0.0.1:8080/api/status | jq -r '"\(.git_commit) \(.height) \(.validator_address)"')"
V=/root/Aequitas/deploy/validator
# tar scheitert mitten im Ernst: Der Strom ist lesbar und vollzaehlig, hat aber
# keine Endmarke. Der neue Server uebernimmt nichts, der alte bleibt gesperrt.
printf '#!/usr/bin/env bash\n%s "$@"; r=$?; case " $* " in *" -T "*) exit 2 ;; esac; exit $r\n' "$(command -v tar)" > "$T/bin/tar"; chmod +x "$T/bin/tar"
schnell env MODUS=ernst EMPF="$EMPF" bash deploy/umzug-packen.sh > "$T/halb.age" 2>"$T/log" && fehl "Packen trotz tar-Fehler gelungen"
rm "$T/bin/tar"
MODUS=ernst bash deploy/umzug-auspacken.sh < "$T/halb.age" >"$T/log" 2>&1 && fehl "Strom ohne Endmarke uebernommen"
grep -q 'Endmarke fehlt' "$T/log" || fehl "falsche Meldung (Endmarke)"
[ ! -e /root/.umzug/ausgepackt ] || fehl "Strom ohne Endmarke als ausgepackt markiert"
[ ! -e $V/.env ] && [ -s $V/.env.umgezogen ] && [ -z "$(docker ps -q)" ] || fehl "nach gescheitertem Packen nicht gesperrt"
bash deploy/umzug-zurueck.sh >/dev/null || fehl "Rueckweg nach gescheitertem Packen"
[ -s $V/.env ] || fehl "Sperre nicht aufgehoben"
# Packen haengt (Verbindung des Runners abgerissen): Der Rueckweg beendet es
# samt Kindern und startet alles, statt zu warten.
frei() { flock -n /root/.umzug/sperre true; }
haelt() { for _ in $(seq 100); do frei || return 0; sleep 0.1; done; return 1; }
printf '#!/usr/bin/env bash\ncase " $* " in *" -T "*) touch "%s"; exec %s 300 ;; esac; exec %s "$@"\n' "$T/haengt" "$ECHTSCHLAF" "$(command -v tar)" > "$T/bin/tar"; chmod +x "$T/bin/tar"
schnell env MODUS=ernst EMPF="$EMPF" bash deploy/umzug-packen.sh > "$T/halb.age" 2>"$T/log" & PACKT=$!
for _ in $(seq 300); do [ -e "$T/haengt" ] && break; sleep 0.1; done
[ -e "$T/haengt" ] && ! frei && [ -z "$(docker ps -q)" ] || fehl "Testaufbau: Packen haengt nicht"
SPERRE_S=1 timeout 60 bash deploy/umzug-zurueck.sh >"$T/log" 2>&1 || fehl "Rueckweg neben haengendem Packen"
grep -q 'Beende einen haengenden' "$T/log" || fehl "falsche Meldung (haengendes Packen)"
wait $PACKT && fehl "haengendes Packen endete als Erfolg"
frei || fehl "das haengende Packen haelt die Sperre noch"
ls -d /root/.umzug/paket.* >/dev/null 2>&1 && fehl "Rest des Packens (Klartext) liegt noch da"
[ -s $V/.env ] && [ "$(docker ps -q | wc -l)" -ge 5 ] || fehl "Rueckweg neben haengendem Packen: nicht wie vorher"
rm "$T/bin/tar"
schnell env MODUS=ernst EMPF="$EMPF" bash deploy/umzug-packen.sh > "$T/e.age" 2>"$T/log" || fehl "Packen"
[ ! -e $V/.env ] && [ -s $V/.env.umgezogen ] || fehl "alter Server nicht gesperrt"
(cd $V && docker compose up -d --no-build --pull never node >/dev/null 2>&1) && fehl "Knoten liess sich trotz Sperre auf dem alten Server starten"
cp /root/.umzug/gestoppt "$T/g"
# Ein Schritt laeuft noch: Packen wartet und gibt dann auf.
flock /root/.umzug/sperre sleep 100 & HALTER=$!; sleep 0.5
SPERRE_S=1 MODUS=ernst EMPF="$EMPF" bash deploy/umzug-packen.sh >/dev/null 2>"$T/log" && fehl "Packen neben laufendem Schritt"
grep -q 'anderer Umzugsschritt' "$T/log" || fehl "falsche Meldung (Sperre beim Packen)"
pkill -P $HALTER || true; wait $HALTER 2>/dev/null || true
schnell env MODUS=ernst EMPF="$EMPF" bash deploy/umzug-packen.sh >/dev/null 2>&1 && fehl "zweites Packen ohne laufende Container angenommen"
cmp -s /root/.umzug/gestoppt "$T/g" || fehl "Liste fuer den Rueckweg ueberschrieben"
bash deploy/umzug-zurueck.sh >/dev/null || fehl "Rueckweg"
[ -s $V/.env ] && [ "$(docker ps -q | wc -l)" -ge 5 ] || fehl "Rueckweg: nicht wie vorher"
[ "$(docker inspect proof-postgres --format '{{.HostConfig.RestartPolicy.Name}}')" = always ] || fehl "Rueckweg: Neustart-Regel"
schnell env MODUS=ernst EMPF="$EMPF" bash deploy/umzug-packen.sh > "$T/e.age" 2>"$T/log" || fehl "Packen nach dem Rueckweg"

schritt "Neuer Server: bereit?"
server_leeren
rm -f /root/.umzug/gestoppt
git clone -q "$T/origin.git" /root/Aequitas
# Nur die Ports, die der Test selbst braucht: Auf manchen CI-Rechnern hoert
# schon etwas auf 443.
bereit() { MODUS=bereit PORTS="8080 4001" COMMIT="${2:-$COMMIT}" ABBILDER="$1" bash deploy/umzug-starten.sh >"$T/log" 2>&1; }
bereit "$LISTE" && fehl "bereit ohne Images"
MODUS=abbilder bash deploy/umzug-auspacken.sh < "$T/bilder.age" 2>/dev/null || fehl "Images laden"
echo "$LISTE" > /root/.umzug/abbilder
bereit "$LISTE" || fehl "nicht bereit, obwohl alles da ist"
bereit "${LISTE/sha256:?/sha256:x}" && fehl "bereit mit anderem Image auf dem alten Server"
bereit "$LISTE" 0123456 && fehl "bereit mit Commit, der nicht auf main liegt"
docker run -d --name proof-server "umzug/proof-server:stand" sh -c "$WARTE" >/dev/null
[ "$(docker ps -q | wc -l)" = 1 ] || fehl "Testaufbau: der Container laeuft nicht"
bereit "$LISTE" && fehl "bereit neben laufendem Container"
grep -q 'laufen schon Container' "$T/log" || fehl "falsche Meldung (laufender Container)"
docker rm -f proof-server >/dev/null

cp deploy/umzug-dienste.py /root/.umzug/dienste.py
VORHER="$(docker ps -aq | wc -l)"
MODUS=nachbaubar bash deploy/umzug-auspacken.sh < "$T/einst.age" >"$T/log" 2>&1 || fehl "nachbaubar"
grep -qx 'nachbaubar: proof-postgres proof-server aequitas-caddy' "$T/log" || fehl "falsche Liste der Dienste"
docker tag "$BB" umzug/proof-fremd:stand
MODUS=nachbaubar bash deploy/umzug-auspacken.sh < "$T/einst2.age" >"$T/log" 2>&1 && fehl "eigener Hostname uebergangen"
grep -q 'proof-fremd: nicht nachgebaute Einstellungen: Hostname' "$T/log" || fehl "falsche Meldung (Hostname)"
docker rmi umzug/proof-fremd:stand >/dev/null
[ "$(docker ps -aq | wc -l)" = "$VORHER" ] || fehl "die Pruefung hat Container angelegt"
PLATZ_GB=9999999 bereit "$LISTE" && fehl "bereit ohne Platz"
grep -q 'GB frei' "$T/log" || fehl "falsche Meldung (Platz)"
python3 -c 'import socket,time; s=socket.socket(); s.setsockopt(1,2,1); s.bind(("0.0.0.0",4001)); s.listen(); time.sleep(60)' & HOERER=$!
for _ in 1 2 3 4 5 6 7 8 9 10; do ss -Hltn 'sport = :4001' | grep -q . && break; sleep 0.3; done
bereit "$LISTE" && fehl "bereit mit belegtem Port"
grep -q 'Port 4001 ist belegt (python3' "$T/log" || fehl "falsche Meldung (Port)"
kill $HOERER; wait $HOERER 2>/dev/null || true
bereit "$LISTE" || fehl "nicht bereit, nachdem der Port frei ist"

schritt "Starten: Sperren"
echo "$STAND" > /root/.umzug/alt-stand
starten() { MODUS=starten ALT_IP=$ALT NEU_IP=$NEU schnell bash deploy/umzug-starten.sh >"$T/log" 2>&1; }
starten && fehl "gestartet, ohne dass etwas ausgepackt ist"
MODUS=ernst bash deploy/umzug-auspacken.sh < "$T/e.age" 2>"$T/log" || fehl "Auspacken"
bereit "$LISTE" && fehl "bereit nach dem Auspacken"
rm /root/.umzug/ausgepackt; bereit "$LISTE" && fehl "bereit neben fremden Volumes"
grep -q 'liegen schon Container oder Volumes' "$T/log" || fehl "falsche Meldung (Volumes)"
echo x > /root/.umzug/ausgepackt
[ "$(head -1 /root/proof-server.env)" = LISTE=1 ] || fehl "proof-server.env nicht mitgezogen"
# Eine Einstellung, die umzug-dienste.py nicht nachbaut: kein Container entsteht.
cp /root/.umzug/meta/container.json "$T/c.json"
for x in 'HostConfig.CapAdd=["NET_ADMIN"]=CapAdd' 'HostConfig.Runtime="runsc"=Runtime' 'Config.StopSignal="SIGINT"=StopSignal' 'Config.Domainname="x"=Domainname' \
         'HostConfig.RestartPolicy.MaximumRetryCount=3=Hoechstzahl der Neustarts'; do
  jq "(.[]|select(.Name==\"/proof-server\").${x%%=*})=$(cut -d= -f2 <<<"$x")" "$T/c.json" > /root/.umzug/meta/container.json
  python3 deploy/umzug-dienste.py /root/.umzug/meta/container.json /root/.umzug/meta/gestoppt $ALT $NEU >"$T/log" 2>&1 && fehl "uebergangen: $x"
  grep -q "proof-server: nicht nachgebaute Einstellungen: ${x##*=}" "$T/log" || fehl "falsche Meldung: $x"
done
[ -z "$(docker ps -aq --filter name=proof- --filter name=caddy)" ] || fehl "trotz Abbruch Container angelegt"
cp "$T/c.json" /root/.umzug/meta/container.json
# Falsche Adresse und stehende Kette gelten nicht als gestartet.
echo "${STAND% *} 0x00000000000000000000000000000000000000bb" > /root/.umzug/alt-stand
starten && fehl "andere Signieradresse angenommen"
grep -q 'andere Signieradresse' "$T/log" || fehl "falsche Meldung (Adresse)"
docker rm -f aequitas-node >/dev/null; docker run -d --name aequitas-node "$BB" sh -c "$WARTE" >/dev/null
starten && fehl "neben einem Knoten mit anderem Stand gestartet"
grep -q 'Knoten mit anderem Stand' "$T/log" || fehl "falsche Meldung (anderer Stand)"
docker rm -f aequitas-node >/dev/null; echo "$STAND" > /root/.umzug/alt-stand
W="$(docker volume inspect validator_waldata --format '{{.Mountpoint}}')"; touch "$W/steht"
starten && fehl "stehende Hoehe als gestartet gewertet"
grep -q 'erzeugt keine Bloecke' "$T/log" || fehl "falsche Meldung (Hoehe)"
rm "$W/steht"; docker stop -t 5 aequitas-node >/dev/null

schritt "Starten"
# Ein Server mit 8 GB: die Speichergrenze des alten (8 GiB) waere zu hoch.
cp $V/.env.vor-umzug $V/.env; echo 'MemTotal:        8000000 kB' > "$T/mem"
MEMINFO="$T/mem" starten || fehl "Starten"
grep -qx 'GOMEMLIMIT=4687MiB' $V/.env || fehl "Speichergrenze: $(grep GOMEMLIMIT $V/.env)"
[ -s /root/.umzug/fertig ] || fehl "Marke fertig fehlt"
grep -q 'Alles laeuft auf dem neuen Server' "$T/log" || fehl "keine Schlussmeldung"
grep -qE 'a b"c|x y"z|Kommentar' "$T/log" && fehl "Umgebungswert oder Kommentar im Log"
[ "$(stat -c %a $V/.env.vor-umzug)" = 600 ] || fehl "Rechte von .env.vor-umzug"
grep -qx "URL=http://$NEU:8080" /root/proof-server.env && [ "$(stat -c %a /root/proof-server.env)" = 640 ] || fehl "alte IP in proof-server.env oder Rechte veraendert"
[ "$(docker ps --format '{{.Names}}' | sort | tr '\n' ' ')" = "aequitas-caddy aequitas-node aequitas-postgres proof-postgres proof-server " ] || fehl "nicht alle Dienste laufen"
[ "$(docker inspect proof-postgres proof-server aequitas-node --format '{{.HostConfig.RestartPolicy.Name}}' | tr '\n' ' ')" = "always unless-stopped unless-stopped " ] || fehl "Neustart-Regeln"
grep -qx "SELF_URL=http://$NEU:8080" $V/.env && grep -qx "ANDERE=1$ALT" $V/.env && grep -qxF 'GEHEIM=a b"c$d' $V/.env || fehl ".env: IP falsch ersetzt"
[ "$(docker exec proof-server sh -c 'echo "$KETTE|$G"')" = "http://$NEU:8080/x|x y\"z\$q=1" ] || fehl "Umgebung des Dienstes"
AL="$(docker inspect proof-server --format '{{json (index .NetworkSettings.Networks "aequitas-net").Aliases}}')"
grep -q '"beweise"' <<<"$AL" || fehl "Netz-Alias verloren: $AL"
docker exec aequitas-caddy ping -c1 -W3 beweise >/dev/null 2>&1 || fehl "Netz-Alias $AL im Netz nicht erreichbar"
[ "$(docker inspect proof-server --format '{{.HostConfig.NanoCpus}}')" = 1500000000 ] || fehl "Kern-Grenze"
[ "$(docker exec proof-postgres cat /daten/w)$(docker exec aequitas-caddy cat /f)" = wertrouten ] || fehl "Daten der Dienste"
docker exec aequitas-caddy sh -c 'echo x > /f' 2>/dev/null && fehl "Nur-lesen-Einhaengung verloren"
[ "$(docker inspect aequitas-caddy --format '{{.HostConfig.Memory}} {{(index (index .HostConfig.PortBindings "443/tcp") 0).HostPort}}')" = "67108864 8443" ] || fehl "Grenzen/Ports"
# Der naechste Deploy (docker compose up -d node) uebernimmt den Knoten.
ID="$(docker inspect aequitas-node --format '{{.Id}}')"
(cd $V && docker compose up -d --no-build --pull never node >/dev/null 2>&1) || fehl "compose kennt den Knoten nicht"
[ "$(docker inspect aequitas-node --format '{{.Id}}')" = "$ID" ] || fehl "compose legte den Knoten neu an"

schritt "Zweiter Versuch"
docker rm -f aequitas-caddy >/dev/null
mv /root/.umzug/dienste.py "$T/d"; starten && fehl "gestartet ohne die Dienste"
[ ! -e /root/.umzug/fertig ] || fehl "Marke fertig trotz gescheitertem Starten"
mv "$T/d" /root/.umzug/dienste.py
starten || fehl "zweiter Versuch neben laufendem Knoten"
[ "$(docker inspect aequitas-node --format '{{.Id}}')" = "$ID" ] || fehl "zweiter Versuch ersetzte den laufenden Knoten"
docker ps --format '{{.Names}}' | grep -qx aequitas-caddy || fehl "zweiter Versuch: Caddy fehlt"
docker stop -t 5 aequitas-node >/dev/null; starten || fehl "zweiter Versuch mit angehaltenem Knoten"

schritt "Rueckgabe und noch ein Umzug"
flock /root/.umzug/sperre sleep 100 & HALTER=$!; sleep 0.5
SPERRE_S=1 starten && fehl "starten neben laufendem Schritt"
grep -q 'anderer Umzugsschritt' "$T/log" || fehl "falsche Meldung (Sperre bei starten)"
SPERRE_S=1 MODUS=ernst bash deploy/umzug-auspacken.sh < "$T/e.age" >"$T/log" 2>&1 && fehl "Auspacken neben laufendem Schritt"
grep -q 'anderer Umzugsschritt' "$T/log" || fehl "falsche Meldung (Sperre beim Auspacken)"
[ "$(docker ps -q | wc -l)" -ge 5 ] || fehl "trotz Sperre angehalten"
pkill -P $HALTER || true; wait $HALTER 2>/dev/null || true
# starten wartet noch auf Bloecke (Lauf abgebrochen): anhalten beendet es.
touch "$W/steht"
MODUS=starten ALT_IP=$ALT NEU_IP=$NEU bash deploy/umzug-starten.sh >"$T/log2" 2>&1 & WARTET=$!
haelt && sleep 2 && grep -q 'bleibt unberuehrt' "$T/log2" && kill -0 $WARTET || fehl "Testaufbau: starten wartet nicht"
anhalten() { SPERRE_S=1 MODUS=anhalten schnell timeout 90 bash deploy/umzug-starten.sh >"$T/log" 2>&1; }
anhalten || fehl "Anhalten neben wartendem starten"
grep -q 'Beende einen haengenden' "$T/log" || fehl "falsche Meldung (wartendes starten)"
wait $WARTET && fehl "wartendes starten endete als Erfolg"
frei || fehl "das wartende starten haelt die Sperre noch"
rm "$W/steht"
[ -z "$(docker ps -q)" ] || fehl "nach dem Anhalten laeuft noch etwas"
[ -z "$(docker inspect $KETTE $DIENSTE --format '{{.HostConfig.RestartPolicy.Name}}' | grep -v '^no$')" ] || fehl "nach dem Anhalten startet noch etwas neu"
starten && fehl "nach der Rueckgabe gestartet"
grep -q 'nichts ausgepackt' "$T/log" || fehl "falsche Meldung (Rueckgabe)"
[ ! -e /root/.umzug/fertig ] || fehl "Marke fertig nach der Rueckgabe"
[ ! -e $V/.env ] || fehl "nach der Rueckgabe liegt noch eine .env da"
touch "$W/rest" /root/utest-caddy/f.neu
bereit "$LISTE" || fehl "nach der Rueckgabe nicht wieder bereit"
# Auspacken wartet auf Daten, die nie kommen: anhalten beendet auch das.
mkfifo "$T/stumm"; exec 7<>"$T/stumm"; head -c 3000 "$T/e.age" >&7
MODUS=ernst bash deploy/umzug-auspacken.sh < "$T/stumm" 7>&- >"$T/log2" 2>&1 & WARTET=$!
haelt && sleep 1 && [ -d /root/.umzug/eingang ] && kill -0 $WARTET || fehl "Testaufbau: Auspacken wartet nicht"
anhalten || fehl "Anhalten neben wartendem Auspacken"
wait $WARTET && fehl "wartendes Auspacken endete als Erfolg"
exec 7>&-; frei || fehl "das wartende Auspacken haelt die Sperre noch"
[ ! -e /root/.umzug/eingang ] && [ ! -e /root/.umzug/ausgepackt ] && [ -e /root/.umzug/zurueckgegeben ] || fehl "Rest des wartenden Auspackens"
MODUS=ernst bash deploy/umzug-auspacken.sh < "$T/e.age" 2>"$T/log" || fehl "zweiter Umzug"
[ ! -e "$W/rest" ] || fehl "Rest des ersten Versuchs im Volume"
sed -i '/^GOMEMLIMIT=/d' $V/.env
MEMINFO="$T/mem" starten || fehl "Starten nach dem zweiten Umzug"
grep -qx 'GOMEMLIMIT=4687MiB' $V/.env || fehl "Speichergrenze ohne Eintrag: $(grep GOMEMLIMIT $V/.env)"
[ "$(docker inspect proof-postgres aequitas-node --format '{{.HostConfig.RestartPolicy.Name}}' | tr '\n' ' ')" = "always unless-stopped " ] || fehl "Neustart-Regeln nach dem zweiten Umzug"

schritt "Aufraeumen"
MODUS=aufraeumen bash deploy/umzug-auspacken.sh 2>/dev/null || fehl "Aufraeumen"
[ -e /root/.umzug/meta ] && fehl "container.json nach dem Aufraeumen noch da"
docker images --format '{{.Repository}}' | grep -q '^umzug/' && fehl "Marken umzug/* noch da"
[ "$(docker inspect proof-postgres --format '{{.Config.Image}}')" = bestand/proof-postgres:umzug ] && docker image inspect bestand/proof-postgres:umzug >/dev/null || fehl "Image des Dienstes hat nach dem Aufraeumen keinen Namen"
[ "$(docker ps -q | wc -l)" -ge 5 ] || fehl "Aufraeumen hielt Dienste an"
[ -z "$PG_ALT" ] || docker tag "$PG_ALT" postgres:16-alpine
echo "ok: ganzer Umzug geprobt (Images, Daten, Sperren, Starten, zweiter Versuch, Aufraeumen)"
