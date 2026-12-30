#!/usr/bin/env bash
# Messdienst fuer Quantengeld S auf C1 (docs/OFFEN.md, QA3d): Ein Timer misst,
# was die App beim Knoten vormerkt. Laeuft auf C1 als root, gestartet aus
# .github/workflows/quanten-messdienst.yml.
#
#   quanten-messdienst.sh stand        nur lesen: Timer, letzter Lauf, Zaehler
#   quanten-messdienst.sh einrichten   einrichten oder erneuern, auch mit einem
#                                      neuen IBM-Schluessel
#   quanten-messdienst.sh aus          Timer anhalten; Schluessel und Messungen
#                                      bleiben liegen
#
# einrichten braucht QS_QUELLE (Verzeichnis mit deploy/validator und
# forschung/quantengeld) und QS_CHIFFRAT: den IBM-Schluessel, mit age auf den
# SSH-Host-Schluessel von C1 verschluesselt. Nur C1 kann ihn oeffnen.
#
# Fail-closed: Der neue Schluessel gilt erst, wenn die Probe bestanden ist und
# IBM ihn annimmt (quanten-messen.sh --konto, kostet keine Rechenzeit). Bis
# dahin liegt er daneben, und der alte bleibt in Kraft. Das Messprogramm und
# seine Pakete sind dann schon die neuen: Scheitert Probe oder Kontoabfrage,
# laeuft ein bestehender Timer mit dem alten Schluessel und dem neuen Programm
# weiter. Der Schluessel steht nie auf einer Befehlszeile und nie im Log.
set -euo pipefail
MODUS="${1:-}"
QSD="${QS_VERZEICHNIS:-/srv/aequitas-quanten}"
QS_OPT="${QS_OPT:-/opt/aequitas-quanten}"
QS_SCHLUESSEL="${QS_SCHLUESSEL:-/etc/aequitas-quanten/ibm-token}"
QS_SPERRE="${QS_SPERRE:-/run/aequitas-quanten.lock}"
QS_JE_TAG="${QS_JE_TAG:-8}"
HOSTKEY="${HOSTKEY:-/etc/ssh/ssh_host_ed25519_key}"
AGE="${AGE:-/usr/local/lib/aequitas-sicherung/age}"
CONTAINER="${CONTAINER:-aequitas-node}"
DIENST=aequitas-quanten
NEU="$QS_SCHLUESSEL.neu"
PAUSE="$QS_OPT/home/messungen-je-tag.json.pause"
halt() { echo "ABBRUCH: $*" >&2; exit 1; }

[ "$(id -u)" = 0 ] || halt "als root starten"
[ $# -eq 1 ] || halt "genau ein Modus: stand, einrichten oder aus"

# Nur feste Zeilen des Messwerkzeugs: Das Protokoll des Workflows ist
# oeffentlich, und ein fremder Fehlertext koennte mehr nennen.
# quanten-messen.sh faerbt seine Abbrueche; die Farbe faellt vor dem Vergleich weg.
protokoll() {
  journalctl -u "$DIENST.service" -u "$DIENST-konto.service" -n 400 -o cat --no-pager 2>/dev/null \
    | sed 's/\x1b\[[0-9;]*m//g' \
    | { grep -E '^(Vormerkung ([0-9a-f]{16}\.\.\.|\(fremder Name\)):|Tagesgrenze [0-9]+ |Zaehler |Konto: |Messung gescheitert \([A-Za-z]+\)|Pause |ABBRUCH: )' || true; } \
    | tail -n 12 | cut -c1-300
}

stand() {
  echo "Timer: $(systemctl is-active "$DIENST.timer" 2>/dev/null || true), beim Start: $(systemctl is-enabled "$DIENST.timer" 2>/dev/null || true)"
  echo "Letzter Lauf: $(systemctl show "$DIENST.service" -p Result --value 2>/dev/null || true), beendet: $(systemctl show "$DIENST.service" -p ExecMainExitTimestamp --value 2>/dev/null || true)"
  echo "Kontopruefung (einmal am Tag): $(systemctl show "$DIENST-konto.service" -p Result --value 2>/dev/null || true), beendet: $(systemctl show "$DIENST-konto.service" -p ExecMainExitTimestamp --value 2>/dev/null || true)"
  if [ -s "$QS_SCHLUESSEL" ]; then echo "IBM-Schluessel: liegt seit $(date -u -r "$QS_SCHLUESSEL" +%F)"; else echo "IBM-Schluessel: fehlt"; fi
  if [ -d "$QSD" ] && [ ! -L "$QSD" ]; then
    echo "Messverzeichnis: $(stat -c '%u %a' "$QSD") (erwartet 10001 700)"
    # vorgemerkt/ legt der Knoten erst mit der ersten Vormerkung an.
    echo "Vorgemerkt, noch nicht gemessen: $(find "$QSD" -mindepth 2 -maxdepth 2 -path "$QSD/vorgemerkt/*" -name '*.basen' ! -name '.*' | wc -l)"
    echo "Gemessen, noch nicht verwendet: $(find "$QSD" -maxdepth 1 -name '*.json' ! -name '.*' | wc -l)"
  else
    echo "Messverzeichnis: fehlt"
  fi
  # Der Knotenbenutzer schreibt beide Dateien: nur die erwartete Form zeigen, und
  # hoechstens 5 s darauf warten (eine FIFO an ihrer Stelle hielte sonst auf).
  echo "Zaehler: $(timeout 5 head -c 200 "$QS_OPT/home/messungen-je-tag.json" 2>/dev/null | grep -oE '^\{"tag": "[0-9-]{10}", "messungen": [0-9]{1,3}\}$' || echo "noch keiner")"
  echo "Pause nach Fehlversuchen: $(timeout 5 head -c 200 "$PAUSE" 2>/dev/null | grep -oE '^\{"fehler": [0-9]{1,6}, "bis": [0-9]{1,12}\}$' || echo keine)"
  if knoten_liest_messungen; then echo "Knoten: liest das Messverzeichnis"; else echo "Knoten: liest KEIN Messverzeichnis"; fi
  echo "Protokoll (letzte Meldungen):"
  protokoll | sed 's/^/  /'
}

knoten_liest_messungen() {
  # grep -c liest bis zum Ende; grep -q braeche die Leitung ab (pipefail).
  [ "$(docker inspect "$CONTAINER" --format '{{range .Config.Env}}{{println .}}{{end}}' 2>/dev/null \
    | grep -cx 'AEQUITAS_QS_MESSQUELLE=/data/quanten')" = 1 ]
}

einrichten() {
  local val="${QS_QUELLE:-}/deploy/validator" t
  [ -n "${QS_QUELLE:-}" ] && [ -f "$val/quanten-einrichten.sh" ] && [ -f "$val/quanten-messen.sh" ] \
    && [ -f "$QS_QUELLE/forschung/quantengeld/hardware_ibm.py" ] || halt "QS_QUELLE ist unvollstaendig"
  [ -s "${QS_CHIFFRAT:-}" ] && [ "$(stat -c %s "$QS_CHIFFRAT")" -le 4096 ] || halt "kein verschluesselter IBM-Schluessel (QS_CHIFFRAT)"
  [ -x "$AGE" ] || halt "age fehlt auf C1 (sicherung-einrichten.yml)"
  [[ "$QS_JE_TAG" =~ ^[0-9]{1,2}$ ]] && [ "$QS_JE_TAG" -ge 1 ] && [ "$QS_JE_TAG" -le 64 ] || halt "QS_JE_TAG 1 bis 64"
  # Ohne Messquelle im Knoten kaeme nie eine Vormerkung an.
  knoten_liest_messungen || halt "der Knoten liest kein Messverzeichnis (deploy-c1.yml legt es an)"

  # Kein Lauf des Timers, waehrend Programm und Schluessel wechseln. Er sieht
  # die Sperre und tut nichts; laeuft gerade eine Messung, wird gewartet.
  exec 8>"$QS_SPERRE"
  flock -w "${QS_WARTEN:-900}" 8 || halt "eine Messung laeuft noch -- spaeter noch einmal starten"

  install -d -m 0700 -o root -g root "$(dirname "$QS_SCHLUESSEL")"
  rm -f -- "$NEU"
  trap 'rm -f -- "$NEU"' EXIT
  t="$("$AGE" -d -i "$HOSTKEY" "$QS_CHIFFRAT" 2>/dev/null)" || halt "der IBM-Schluessel laesst sich nicht oeffnen (nicht fuer C1 verschluesselt?)"
  [[ "$t" =~ ^[A-Za-z0-9_-]{20,200}$ ]] || halt "der IBM-Schluessel hat nicht die erwartete Form"
  ( umask 077; printf '%s' "$t" > "$NEU" )
  unset t

  # Erst ohne Timer und mit dem neuen Schluessel daneben. </dev/null: Das
  # Skript soll nie nach etwas fragen.
  QS_VERZEICHNIS="$QSD" QS_OPT="$QS_OPT" QS_SCHLUESSEL="$NEU" bash "$val/quanten-einrichten.sh" </dev/null
  QS_VERZEICHNIS="$QSD" QS_OPT="$QS_OPT" QS_SCHLUESSEL="$NEU" bash "$val/quanten-messen.sh" --konto </dev/null \
    || halt "IBM nimmt den Schluessel nicht an oder nennt keine freie Rechenzeit -- Schluessel und Timer bleiben, wie sie waren"
  mv -f -- "$NEU" "$QS_SCHLUESSEL"
  # IBM nimmt den Schluessel an: Eine Pause aus der Zeit davor gilt nicht mehr.
  rm -f -- "$PAUSE"
  QS_VERZEICHNIS="$QSD" QS_OPT="$QS_OPT" QS_SCHLUESSEL="$QS_SCHLUESSEL" QS_JE_TAG="$QS_JE_TAG" \
    bash "$val/quanten-einrichten.sh" --automatisch </dev/null
  flock -u 8
  systemctl is-active -q "$DIENST.timer" || halt "der Timer laeuft nach dem Einrichten nicht"
  echo "Messdienst eingerichtet (hoechstens $QS_JE_TAG Messungen am Tag)."
}

case "$MODUS" in
  stand) stand ;;
  einrichten) einrichten; stand ;;
  aus)
    # Ohne eingerichteten Timer schlaegt disable fehl. Es zaehlt, dass systemd
    # danach beide ausdruecklich als angehalten nennt und keiner mit dem Server
    # startet; antwortet systemd nicht, ist nichts bewiesen.
    for t in "$DIENST.timer" "$DIENST-konto.timer"; do
      systemctl disable --now "$t" 2>/dev/null || true
      laeuft="$(systemctl is-active "$t" 2>/dev/null || true)"
      if [[ ! "$laeuft" =~ ^(inactive|failed)$ ]] || systemctl is-enabled -q "$t" 2>/dev/null; then
        halt "$t laesst sich nicht anhalten"
      fi
    done
    # Die Kontopruefung wartet nach einem Fehlschlag auf ihren naechsten Versuch;
    # den gaebe es sonst noch. Eine Messung laeuft zu Ende: Sie ist bezahlt.
    systemctl stop "$DIENST-konto.service" 2>/dev/null || true
    systemctl reset-failed "$DIENST.service" "$DIENST-konto.service" 2>/dev/null || true
    echo "Messdienst angehalten. Eine laufende Messung geht noch zu Ende."
    stand ;;
  *) halt "unbekannter Modus (stand, einrichten oder aus)" ;;
esac
