#!/usr/bin/env bash
# Haelt den Platz in der Cloud-Umgebung einer Sitzung frei. Geloescht wird nur,
# was sich neu bauen laesst: alte Eintraege im Bau-Cache von Go und alte
# Testprogramme (*.test) direkt in ORDNER. Arbeitskopien, Datenbanken, Logs und
# alles andere bleiben. Nicht fuer Server oder eigene Rechner: Ohne
# CLAUDE_CODE_REMOTE=true bricht es ab.
#
#   arbeitsplatz_aufraeumen.sh einmal ORDNER   jetzt, wenn weniger als 20 GB frei sind
#   arbeitsplatz_aufraeumen.sh wache ORDNER    dasselbe alle 10 Minuten, bis die Umgebung endet
#
# ORDNER ist der Ablageordner der Sitzung. Go frischt die Zeit eines Eintrags
# beim Benutzen auf, sobald sie aelter als eine Stunde ist. Was zwei Stunden
# alt ist, braucht also kein laufender Bau.
set -euo pipefail
[ "${CLAUDE_CODE_REMOTE:-}" = true ] || { echo "nur in der Cloud-Umgebung einer Sitzung"; exit 1; }
[ "$#" -eq 2 ] && [ -d "$2" ] || { echo "Aufruf: $0 einmal|wache ORDNER"; exit 1; }
ORDNER="$(cd "$2" && pwd -P)"
case "$ORDNER" in /tmp/?*) ;; *) echo "ORDNER muss unter /tmp liegen: $ORDNER"; exit 1 ;; esac
PATH="$PATH:/usr/local/go/bin"
SOLL_KB=$((20 * 1024 * 1024))

frei() { df -Pk "$ORDNER" | awk 'NR == 2 { print $4 }'; }

aufraeumen() {
  local vorher cache alter
  vorher="$(frei)"
  [ "$vorher" -lt "$SOLL_KB" ] || return 0
  cache="$(go env GOCACHE)"
  for alter in 720 240 120; do
    find "$ORDNER" -maxdepth 1 -type f -name '*.test' -mmin "+$alter" -delete
    # Nur ein echter Cache von Go: README und Ordner mit zwei Hex-Zeichen.
    if grep -qs 'Go build system' "$cache/README"; then
      find "$cache" -mindepth 2 -maxdepth 2 -type f -path "$cache/[0-9a-f][0-9a-f]/*" -mmin "+$alter" -delete
    fi
    [ "$(frei)" -lt "$SOLL_KB" ] || break
  done
  echo "$(date -u +%FT%TZ) aufgeraeumt: frei $((vorher / 1024)) MB -> $(($(frei) / 1024)) MB"
}

case "$1" in
  einmal) aufraeumen ;;
  # Als eigener Aufruf: hinter "||" bricht bash in einer Funktion nicht mehr ab.
  wache) while :; do bash "$0" einmal "$ORDNER" || echo "Aufraeumen gescheitert, naechster Versuch in 10 Minuten"; sleep 600; done ;;
  *) echo "unbekannt: $1"; exit 1 ;;
esac
