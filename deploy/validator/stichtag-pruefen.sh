#!/usr/bin/env bash
# Vergleicht vor dem Bauen den Stichtag "Wurzel je Eintrag" dieses Ordners
# (quantenWJeEintragAbUnix, x/humanity/keeper/quanten_w_wurzel.go) mit dem des
# Netzes. Ein Knoten mit einem anderen oder ohne diesen Stichtag rechnet ab dem
# Umstellen eine andere StateRoot und bleibt stehen; einen Rueckweg gibt es
# danach nicht. Der haeufigste Grund ist ein alter Ordner, in dem jemand
# einrichten.sh noch einmal startet. Verglichen wird nur dieser eine Stichtag:
# Schlafen beide, geht auch ein alter Ordner durch.
#
# Erlaubt ist:
#   - derselbe Stichtag wie im Netz (oder beide schlafen noch);
#   - ein Stichtag hier, der im Netz noch fehlt, wenn er mindestens PUFFER
#     Sekunden in der Zukunft liegt. Dann ist dieser Ordner neuer als der
#     laufende Knoten des Netzes, und der hat noch Zeit zum Aktualisieren
#     (.github/neustart/quanten-w-je-eintrag-nicht-verpasst.sh verlangt bei ihm
#     denselben Vorlauf).
# Alles andere haelt an, auch keine oder eine unlesbare Antwort des Netzes.
# Aufruf: stichtag-pruefen.sh [URL [JETZT_UNIX]]
set -euo pipefail
PUFFER=21600
halt() { printf '\n\033[31m%s\033[0m\n' "$*" >&2; exit 1; }
QUELLE="$(dirname "$0")/../../x/humanity/keeper/quanten_w_wurzel.go"
HIER="$(sed -n 's/^const quantenWJeEintragAbUnix int64 = \([0-9]\{1,\}\|math\.MaxInt64\)$/\1/p' "$QUELLE" 2>/dev/null || true)"
[ "$HIER" = math.MaxInt64 ] && HIER=schlafend
[[ "$HIER" =~ ^[1-9][0-9]{0,11}$ || "$HIER" = schlafend ]] \
  || halt "Der Stichtag in diesem Ordner ist nicht lesbar. / The switch date in this folder is not readable."
VON="${1:-https://aequitas.digital}"
JETZT="${2:-$(date -u +%s)}"
# head begrenzt auf 1 MB: curl vor 8.4 beachtet --max-filesize nur, wenn die
# Antwort ihre Laenge nennt.
STATUS="$(curl -fsS -m 15 "$VON/api/status" 2>/dev/null | head -c 1048576)" \
  || halt "Das Netz ($VON) antwortet nicht. Spaeter noch einmal starten. / The network does not answer. Run again later."
# Ohne quanten_w.ab ist es nicht der volle Stand, sondern etwa die Notantwort
# kurz nach dem Start. Nennt der volle Stand kein je_eintrag_ab, schlaeft der
# Stichtag im Netz. true und false sind in Python Zahlen und zaehlen hier nicht.
NETZ="$(printf '%s' "$STATUS" | python3 -I -c '
import json, sys
q = json.load(sys.stdin)["quanten_w"]
if type(q["ab"]) is not int:
    sys.exit(1)
if "je_eintrag_ab" not in q:
    print("schlafend")
elif type(q["je_eintrag_ab"]) is int and 0 < q["je_eintrag_ab"] < 10**12:
    print(q["je_eintrag_ab"])
else:
    sys.exit(1)' 2>/dev/null)" \
  || halt "Die Antwort des Netzes ($VON) ist nicht lesbar. Spaeter noch einmal starten. / The answer of the network is not readable. Run again later."
[ "$HIER" = "$NETZ" ] && exit 0
if [ "$NETZ" = schlafend ]; then
  [ "$HIER" -ge $((JETZT + PUFFER)) ] && exit 0
  halt "Das Netz kennt den Stichtag $HIER aus diesem Ordner noch nicht. Spaeter noch einmal starten.
The network does not know the switch date of this folder yet. Run again later."
fi
halt "Dieser Ordner passt nicht zum Netz (Stichtag hier: $HIER, im Netz: $NETZ).
Der Knoten bliebe am Stichtag stehen. Erst aktualisieren, dann noch einmal starten:
    cd ~/Aequitas && git pull
Aendert das nichts, ist der Ordner neuer als das Netz: spaeter noch einmal starten.
This folder does not match the network. The node would stop at the switch date.
Update first (git pull), then run again. If that changes nothing, this folder is
newer than the network: run again later."
