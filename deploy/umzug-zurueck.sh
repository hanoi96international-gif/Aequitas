#!/usr/bin/env bash
# Rueckweg des C1-Umzugs, ALTER Server: startet wieder, was vor dem Umzug
# lief, mit der bisherigen Neustart-Regel (/root/.umzug/gestoppt, geschrieben
# von umzug-packen.sh MODUS=ernst). Laeuft ueber c1-umzug.yml phase=zurueck --
# ERST nachdem dort der neue Server angehalten und stumm ist.
set -euo pipefail
L=/root/.umzug/gestoppt
[ -s "$L" ] || { echo "keine Liste $L -- nichts zu starten" >&2; exit 1; }
# Ein abgebrochenes Packen kann hier kurz weiterlaufen und noch anhalten.
exec 9>/root/.umzug/sperre
flock -w "${SPERRE_S:-300}" 9 || { echo "hier laeuft noch ein anderer Umzugsschritt -- nichts gestartet" >&2; exit 1; }
# Datenbank zuerst, Knoten zuletzt (er braucht sie beim Start).
sortiert="$(grep -E '^[A-Za-z0-9_.-]+ [a-z-]*$' "$L" | awk '{o=2} /postgres/{o=1} /^aequitas-node /{o=3} {print o, $0}' | sort -n | cut -d' ' -f2-)"
[ -n "$sortiert" ] || { echo "$L hat keine gueltige Zeile" >&2; exit 1; }
# Sperre aus umzug-packen.sh aufheben (nur, wenn dort keine neue .env liegt).
systemctl start cron >/dev/null 2>&1 || true
V=/root/Aequitas/deploy/validator
if [ -e "$V/.env.umgezogen" ] && [ ! -e "$V/.env" ]; then mv "$V/.env.umgezogen" "$V/.env"; echo "Sperre aufgehoben (.env)"; fi
printf '%s\n' "$sortiert" | while read -r c regel; do
  case "$regel" in no|always|unless-stopped|on-failure) ;; *) regel=unless-stopped ;; esac
  docker update --restart="$regel" "$c" >/dev/null
  docker start "$c" >/dev/null
  echo "gestartet: $c (Neustart: $regel)"
done
