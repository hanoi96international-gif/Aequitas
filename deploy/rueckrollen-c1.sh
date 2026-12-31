#!/usr/bin/env bash
# C1 zurueck auf das Image, das vor dem letzten Deploy lief
# (aequitas-node:vorher, gesetzt von deploy/deploy-c1.sh).
# Laeuft ueber .github/workflows/deploy-c1.yml, wenn das Ausrollen
# scheitert, die Hoehe danach nicht steigt oder der Knoten einen anderen
# Stand als den Commit des Laufs meldet. Nach "ABBRUCH vor dem Bau" in
# deploy-c1.sh ist :vorher das Image, das schon lief; lief kein Knoten,
# fehlt :vorher, und dieses Skript bricht ab.
#
# Zurueck geht es nur auf ein :vorher aus DIESEM Lauf: DEPLOY_LAUF muss die
# Nummer sein, die deploy-c1.sh daneben geschrieben hat. Kam deploy-c1.sh gar
# nicht an (etwa weil die SSH-Verbindung scheiterte), ist :vorher das Image von
# vor einem frueheren Deploy. Es zu starten, waere ein Rueckschritt, und einem
# Stand ohne den Stichtag "Wurzel je Eintrag" fehlt danach der Weg zurueck
# (.github/neustart/quanten-w-je-eintrag-nicht-verpasst.sh). Der Knoten bleibt
# in dem Fall, wie er ist: In der Regel laeuft er noch; steht er, von Hand
# starten (docker start aequitas-node auf C1).
# Von Hand nur bewusst: DEPLOY_LAUF="$(cat /root/Aequitas-vorher-lauf)", und
# nach einem Stichtag nur, wenn das Image ihn schon kennt.
#
# Daten bleiben, wie sie sind: Postgres und WAL liegen in Volumes, und das
# vorige Image startet auf dem Schema, das das neue angelegt hat. Das traegt,
# solange eine Aenderung das Schema nur erweitert (CREATE/ADD ... IF NOT
# EXISTS, Indizes). Ein PR, der Spalten umbenennt, Typen aendert oder
# Konsensregeln umstellt, muss das unter "Sicherheit" nennen; vor seinem
# Merge auf C1 `docker image rm aequitas-node:vorher` -- dann bricht dieses
# Skript ab, statt ein unvertraegliches Image zu starten.
set -euo pipefail
# Arbeitsbaum auf C1. Nur scripts/test_deploy_c1.sh setzt AEQUITAS_WURZEL.
WURZEL="${AEQUITAS_WURZEL:-/root/Aequitas}"
ENVF="$WURZEL/deploy/validator/.env"
MARKE="$WURZEL-vorher-lauf"
grep -qx 'ANNAHME_ROLLE=annehmend' "$ENVF" || { echo "ABBRUCH: ANNAHME_ROLLE=annehmend fehlt in $ENVF"; exit 1; }
docker image inspect aequitas-node:vorher >/dev/null 2>&1 || { echo "ABBRUCH: kein aequitas-node:vorher -- nichts zurueckzunehmen"; exit 1; }
[[ "${DEPLOY_LAUF:-}" =~ ^[0-9]{1,20}-[0-9]{1,5}$ ]] || { echo "ABBRUCH: DEPLOY_LAUF fehlt oder ist keine Nummer eines Laufs -- der Knoten bleibt, wie er ist"; exit 1; }
[ "$(cat "$MARKE" 2>/dev/null)" = "$DEPLOY_LAUF" ] || { echo "ABBRUCH: aequitas-node:vorher stammt nicht aus dem Lauf $DEPLOY_LAUF (deploy-c1.sh kam nicht an) -- der Knoten bleibt, wie er ist"; exit 1; }

echo "Zurueck auf: $(docker image inspect aequitas-node:vorher --format '{{.Id}}')"
docker tag aequitas-node:vorher aequitas-node:local
cd "$WURZEL/deploy/validator"
docker compose up -d --no-build node

for i in $(seq 1 60); do
  S=$(curl -s -m 5 http://127.0.0.1:8080/api/health/combined || true)
  echo "$S" | grep -q '"nimmt_an"' && break
  sleep 5
done
echo "$S" | grep -qE '"nimmt_an": ?true' || { echo "FEHLER: C1 nimmt auch nach der Ruecknahme nicht an"; exit 1; }
echo "C1 nimmt wieder an (voriges Image)."
