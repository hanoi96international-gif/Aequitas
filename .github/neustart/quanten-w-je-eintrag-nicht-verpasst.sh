#!/usr/bin/env bash
# Haelt den Deploy an, wenn der Stichtag "Wurzel je Eintrag" (QK1,
# quantenWJeEintragAbUnix, x/humanity/keeper/quanten_w_wurzel.go) im Repo ein
# anderer ist als der des laufenden Knotens und nicht mehr mindestens PUFFER
# Sekunden in der Zukunft liegt.
#
# DIESER STICHTAG HAT KEINEN RUECKWEG: Hat das Register einmal umgestellt, liest
# eine Fassung ohne ihn die Tabelle nicht mehr, und der Knoten haelt beim Start
# an. Das Zuruecknehmen eines Deploys (deploy/rueckrollen-c1.sh) startet den
# Stand, der vor demselben Lauf lief, nie einen aelteren. Darum
#   - ist PUFFER hier sechs Stunden statt einer halben: Der Deploy, der den
#     Stichtag bringt, ist samt Pruefungen und Zuruecknehmen vorbei, bevor
#     umgestellt wird;
#   - geht nach dem Stichtag nur ein Repo mit genau diesem Stichtag durch. Der
#     laufende Stand kennt ihn dann auch, also auch der zum Zuruecknehmen.
# Verschieben oder schlafen legen geht bis zwei Stunden (BREMSE) vor dem
# Stichtag des laufenden Knotens: So laesst sich noch anhalten, wenn vorher ein
# Fehler auffaellt, und der Deploy (hoechstens eine Stunde, timeout-minutes)
# ist vorbei, bevor der alte Knoten umstellt.
#
# Nennt der Knoten quanten_w.ab, aber kein quanten_w.je_eintrag_ab, schlaeft der
# Stichtag bei ihm (oder er kennt ihn noch nicht). Fehlt quanten_w.ab, ist es
# nicht der volle Stand, sondern etwa die Notantwort kurz nach dem Start
# (statusNotstand): anhalten. Ebenso, wenn er nicht oder unlesbar antwortet.
# Aufruf: quanten-w-je-eintrag-nicht-verpasst.sh URL [JETZT_UNIX]
set -euo pipefail
PUFFER=21600
BREMSE=7200
MAX=9223372036854775807
BASE=$1
JETZT=${2:-$(date -u +%s)}
ROH=$(sed -n 's/^const quantenWJeEintragAbUnix int64 = \([0-9]\{1,\}\|math\.MaxInt64\)$/\1/p' x/humanity/keeper/quanten_w_wurzel.go)
[ "$ROH" = math.MaxInt64 ] && ROH=$MAX
[[ "$ROH" =~ ^[1-9][0-9]{0,11}$ || "$ROH" = "$MAX" ]] || { echo "::error::quantenWJeEintragAbUnix im Repo nicht lesbar"; exit 1; }
REPO=$ROH
STATUS=$(curl -sf -m 15 "$BASE/api/status") || { echo "::error::laufender Knoten antwortet nicht -- Deploy angehalten"; exit 1; }
# "schlafend" nur bei fehlendem Feld im vollen Stand; null, false und Text sind
# unlesbar.
LIVE=$(printf '%s' "$STATUS" | jq -er '.quanten_w | if (.ab | type) != "number" then error("kein voller Stand") elif has("je_eintrag_ab") then (.je_eintrag_ab | tojson) else "schlafend" end' 2>/dev/null) || { echo "::error::Antwort des laufenden Knotens ist nicht der volle Stand (quanten_w.ab fehlt) -- Deploy angehalten"; exit 1; }
[ "$LIVE" = schlafend ] && LIVE=$MAX
[[ "$LIVE" =~ ^[1-9][0-9]{0,11}$ || "$LIVE" = "$MAX" ]] || { echo "::error::Stichtag Wurzel je Eintrag im laufenden Knoten unlesbar: $LIVE"; exit 1; }
echo "Stichtag Wurzel je Eintrag: Repo $REPO, laufend $LIVE, jetzt $JETZT"
if [ "$REPO" = "$LIVE" ]; then
  echo "unveraendert"
  exit 0
fi
if [ "$LIVE" -lt $((JETZT + BREMSE)) ]; then
  echo "::error::Der laufende Knoten stellt um oder hat umgestellt ($LIVE); ein Stand mit anderem oder ohne Stichtag koennte das Register danach nicht mehr lesen."
  exit 1
fi
if [ "$REPO" -lt $((JETZT + PUFFER)) ]; then
  echo "::error::Neuer Stichtag $REPO liegt nicht mindestens $PUFFER s in der Zukunft (jetzt $JETZT). Neuen Stichtag waehlen."
  exit 1
fi
echo "neuer Stichtag liegt weit genug in der Zukunft -- ausrollen erlaubt"
