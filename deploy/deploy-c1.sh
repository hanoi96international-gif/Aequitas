#!/usr/bin/env bash
# C1 (Primary) auf den Commit SOLL bringen: genau den Commit, dessen
# CI der aufrufende Lauf geprueft hat, nicht den Stand von main zur Zeit der
# Freigabe. Laeuft ueber .github/neustart/fern.sh aus deploy-c1.yml und
# neustart-bei-null.yml, mit der Umgebung SOLL=<Commit des Laufs>.
#
# Vor dem Bau bricht das Skript ab, ohne den Knoten anzufassen, wenn
#   - SOLL fehlt oder kein voller Commit ist (40 Hexzeichen, klein),
#   - SOLL nach dem Holen von main nicht auf main liegt,
#   - der laufende Stand nicht SOLL oder ein Vorfahre davon ist (Schutz gegen
#     Rueckschritt, etwa beim neuen Versuch eines alten Laufs). Laufender
#     Stand: git_commit aus /api/status; laeuft kein Knoten, der HEAD des
#     Arbeitsbaums. Ist er unbekannt oder nicht genau einem Commit auf main
#     zuzuordnen, gilt das wie ein Rueckschritt. Eine bewusste Ruecknahme
#     bleibt deploy/rueckrollen-c1.sh.
# OHNE_RUECKSCHRITT_SCHUTZ=ja (nur beim Start von Hand in deploy-c1.yml)
# laesst allein den Schutz gegen Rueckschritt aus. SOLL muss dann der Kopf
# von main sein, und das Log nennt die Ausnahme mit dem laufenden Stand.
#
# Die Rolle steht in deploy/validator/.env (ANNAHME_ROLLE=annehmend,
# IS_PRIMARY_NODE=true, PROOF_SERVER_URLS) und ist von git nicht erfasst --
# ein reset aendert sie nicht. Geprueft wird sie trotzdem, vorher und nachher.
set -euo pipefail
# Arbeitsbaum auf C1. Nur scripts/test_deploy_c1.sh setzt AEQUITAS_WURZEL.
WURZEL="${AEQUITAS_WURZEL:-/root/Aequitas}"
ENVF="$WURZEL/deploy/validator/.env"
grep -qx 'ANNAHME_ROLLE=annehmend' "$ENVF" || { echo "ABBRUCH: ANNAHME_ROLLE=annehmend fehlt in $ENVF"; exit 1; }

# Ruecknahme (deploy/rueckrollen-c1.sh): das Image, das JETZT laeuft, als
# aequitas-node:vorher merken -- vom laufenden Container, nicht vom Tag
# :local (der kann nach einem gescheiterten Lauf schon neuer sein). Laeuft
# kein Knoten, gibt es nichts zurueckzunehmen, und ein altes :vorher wird
# entfernt, damit nie ein noch aelteres Image zurueckkommt.
# Das geschieht vor jeder Pruefung unten: Bricht eine ab, startet die
# Ruecknahme in deploy-c1.yml dasselbe Image, das schon laeuft, und kein
# aelteres aus einem frueheren Lauf.
# Daneben steht, aus welchem Lauf :vorher stammt (DEPLOY_LAUF, "Lauf-Versuch").
# Kommt dieses Skript gar nicht erst an (die SSH-Verbindung scheitert), zeigt
# :vorher noch auf das Image von vor einem frueheren Deploy; die Ruecknahme
# erkennt das an der Nummer und laesst den Knoten, wie er ist. Ohne DEPLOY_LAUF
# (neustart-bei-null.yml) steht keine Nummer da.
MARKE="$WURZEL-vorher-lauf"
rm -f "$MARKE"
if LAUFEND=$(docker inspect aequitas-node --format '{{.Image}}' 2>/dev/null) && [ -n "$LAUFEND" ]; then
  docker tag "$LAUFEND" aequitas-node:vorher
  if [[ "${DEPLOY_LAUF:-}" =~ ^[0-9]{1,20}-[0-9]{1,5}$ ]]; then
    printf '%s\n' "$DEPLOY_LAUF" > "$MARKE"
    echo "Ruecknahme moeglich auf: $LAUFEND (Lauf $DEPLOY_LAUF)"
  else
    echo "Ohne Nummer des Laufs -- keine Ruecknahme moeglich"
  fi
else
  docker image rm aequitas-node:vorher >/dev/null 2>&1 || true
  echo "Kein laufender Knoten -- keine Ruecknahme moeglich"
fi

abbruch() { echo "ABBRUCH vor dem Bau, der Knoten bleibt, wie er ist: $*"; exit 1; }
[[ "${SOLL:-}" =~ ^[0-9a-f]{40}$ ]] || abbruch "SOLL fehlt oder ist kein voller Commit (40 Hexzeichen)"
cd "$WURZEL"

# Laufender Stand, bevor sich etwas aendert. Ein Knoten, der kurz nach dem
# Start noch keinen vollen Stand hat, nennt kein git_commit; dann bis zu
# zwoelfmal im Abstand von fuenf Sekunden fragen. Genau ein git_commit zaehlt,
# sonst gilt der Stand als unbekannt.
if [ "$(docker inspect aequitas-node --format '{{.State.Running}}' 2>/dev/null || true)" = true ]; then
  QUELLE="git_commit aus /api/status"
  LAUF=""
  for i in $(seq 1 12); do
    LAUF=$(curl -s -m 10 http://127.0.0.1:8080/api/status | grep -oE '"git_commit": ?"[^"]*"' || true)
    [ -n "$LAUF" ] && break
    sleep 5
  done
  if [ "$(printf '%s\n' "$LAUF" | grep -c .)" = 1 ]; then
    LAUF=$(printf '%s' "$LAUF" | sed -E 's/^"git_commit": ?"//; s/"$//')
  else
    LAUF=""
  fi
else
  QUELLE="HEAD des Arbeitsbaums, kein Knoten laeuft"
  LAUF=$(git rev-parse -q --verify 'HEAD^{commit}' 2>/dev/null || true)
fi
# Fuers Log nur harmlose Zeichen (der Wert kommt vom Knoten).
LAUF_LOG=$(printf '%s' "${LAUF:-unbekannt}" | tr -cd '0-9A-Za-z._-' | cut -c1-40)

git fetch -q origin main
git cat-file -e "${SOLL}^{commit}" 2>/dev/null || abbruch "Commit $SOLL ist auf C1 auch nach dem Holen von main unbekannt"
git merge-base --is-ancestor "$SOLL" origin/main || abbruch "$SOLL liegt nicht auf main"

# Den laufenden Stand nur als Hexzeichen nehmen (ein Name wie HEAD oder
# origin/main loeste sich sonst zu etwas Gueltigem auf) und nur, wenn er
# genau einen Commit in der Geschichte von main bezeichnet.
LAUF_VOLL=""
if [[ "$LAUF" =~ ^[0-9a-f]{7,40}$ ]]; then
  TREFFER=$(git rev-list origin/main | grep "^$LAUF" || true)
  if [ "$(printf '%s\n' "$TREFFER" | grep -c .)" = 1 ]; then LAUF_VOLL=$TREFFER; fi
fi
if [ "${OHNE_RUECKSCHRITT_SCHUTZ:-nein}" = ja ]; then
  KOPF=$(git rev-parse origin/main)
  [ "$SOLL" = "$KOPF" ] || abbruch "ohne Schutz gegen Rueckschritt nur mit dem Kopf von main (${KOPF:0:7}), nicht mit ${SOLL:0:7}"
  echo "AUSNAHME (Start von Hand): ohne Schutz gegen Rueckschritt. Laufender Stand: $LAUF_LOG ($QUELLE)"
elif [ -z "$LAUF_VOLL" ]; then
  abbruch "laufender Stand $LAUF_LOG ($QUELLE) ist keinem Commit auf main eindeutig zuzuordnen. Ausweg: deploy-c1.yml von Hand mit ohne_rueckschritt_schutz=ja starten (baut dann den Kopf von main)"
elif ! git merge-base --is-ancestor "$LAUF_VOLL" "$SOLL"; then
  abbruch "Rueckschritt: C1 laeuft mit ${LAUF_VOLL:0:7} ($QUELLE), weder ${SOLL:0:7} noch ein Vorfahre davon"
else
  echo "Laufender Stand ${LAUF_VOLL:0:7} ($QUELLE) ist ${SOLL:0:7} oder ein Vorfahre davon"
fi

# Ab hier aendert sich C1.
git reset -q --hard "$SOLL"
echo "Stand: $(git rev-parse --short=7 HEAD)"
df -h / | tail -1
cd deploy/validator
# Quantengeld S, Abschnitts-Weg (DEZENTRAL.md 16 Schritt 7): Messverzeichnis
# und docker-compose.override.yml -- vor dem Bauen, damit ein Abbruch den
# laufenden Knoten unberuehrt laesst. Die override-Datei liest jedes docker
# compose hier (auch Ruecknahme und Neustarts); config -q prueft, dass alles
# zusammen gueltig ist.
bash "$WURZEL/deploy/quanten-c1-messverzeichnis.sh"
docker compose config -q
# Erst bauen, waehrend der alte Knoten weiterlaeuft; der Neustart danach
# dauert nur Sekunden.
GIT_COMMIT="$(git -C "$WURZEL" rev-parse --short=7 HEAD)" docker compose build -q node
GIT_COMMIT="$(git -C "$WURZEL" rev-parse --short=7 HEAD)" docker compose up -d node
docker image prune -f >/dev/null 2>&1 || true
docker builder prune -af --max-used-space 10GB >/dev/null 2>&1 || true

docker inspect aequitas-node --format '{{range .Config.Env}}{{println .}}{{end}}' \
  | grep -E '^(ANNAHME_ROLLE|IS_PRIMARY_NODE|PROOF_SERVER_URLS|PRIMARY_NODE_URLS|AEQUITAS_QS_MESSQUELLE)=' | sort
for i in $(seq 1 60); do
  S=$(curl -s -m 5 http://127.0.0.1:8080/api/health/combined || true)
  echo "$S" | grep -q '"nimmt_an"' && break
  sleep 5
done
echo "$S" | grep -qE '"nimmt_an": ?true' || { echo "FEHLER: C1 nimmt nach dem Deploy nicht an"; exit 1; }
echo "C1 nimmt an."
