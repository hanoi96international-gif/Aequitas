#!/usr/bin/env bash
# Rueckweg des C1-Umzugs, ALTER Server: startet wieder, was vor dem Umzug
# lief, mit der bisherigen Neustart-Regel (/root/.umzug/gestoppt, geschrieben
# von umzug-packen.sh MODUS=ernst). Laeuft ueber c1-umzug.yml phase=zurueck --
# ERST nachdem dort der neue Server angehalten und stumm ist.
set -euo pipefail
L=/root/.umzug/gestoppt
[ -s "$L" ] || { echo "keine Liste $L -- nichts zu starten" >&2; exit 1; }
# Ein abgebrochenes Packen kann hier weiterlaufen und noch anhalten. Der
# Rueckweg wartet nicht (die Kette steht): Er beendet den haengenden Schritt
# und nimmt die Sperre. Kinder (age, tar, docker) erben die offene Sperrdatei
# und werden so mit gefunden. Gleich in umzug-starten.sh.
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
sperre_holen /root/.umzug/sperre || { echo "ein anderer Umzugsschritt laesst sich nicht beenden -- nichts gestartet" >&2; exit 1; }
rm -rf /root/.umzug/paket.*
# Datenbank zuerst, Knoten zuletzt (er braucht sie beim Start).
sortiert="$(grep -E '^[A-Za-z0-9_.-]+ [a-z-]*$' "$L" | awk '{o=2} /postgres/{o=1} /^aequitas-node /{o=3} {print o, $0}' | sort -n | cut -d' ' -f2-)"
[ -n "$sortiert" ] || { echo "$L hat keine gueltige Zeile" >&2; exit 1; }
# Sperre aus umzug-packen.sh aufheben (nur, wenn dort keine neue .env liegt).
systemctl start cron >/dev/null 2>&1 || true
V=/root/Aequitas/deploy/validator
if [ -e "$V/.env.umgezogen" ] && [ ! -e "$V/.env" ]; then mv "$V/.env.umgezogen" "$V/.env"; echo "Sperre aufgehoben (.env)"; fi
if [ "$BEENDET" = 1 ]; then
  # Der Docker-Dienst fuehrt einen begonnenen Auftrag zum Anhalten zu Ende,
  # sonst fiele ein eben gestarteter Container wieder aus.
  for c in $(cut -d' ' -f1 <<<"$sortiert"); do docker stop -t 60 "$c" >/dev/null || true; done
fi
printf '%s\n' "$sortiert" | while read -r c regel; do
  case "$regel" in no|always|unless-stopped|on-failure) ;; *) regel=unless-stopped ;; esac
  docker update --restart="$regel" "$c" >/dev/null
  docker start "$c" >/dev/null
  echo "gestartet: $c (Neustart: $regel)"
done
sleep 3
for c in $(cut -d' ' -f1 <<<"$sortiert"); do
  [ "$(docker inspect "$c" --format '{{.State.Running}}')" = true ] || { echo "$c laeuft nicht" >&2; exit 1; }
done
