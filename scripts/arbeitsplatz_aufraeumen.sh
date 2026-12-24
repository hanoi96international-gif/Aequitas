#!/usr/bin/env bash
# Haelt den Platz in der Cloud-Umgebung einer Sitzung frei. Geloescht wird nur,
# was sich neu bauen laesst: alte Eintraege im Bau-Cache von Go und alte
# Testprogramme direkt in ORDNER. Als Testprogramm gilt jede ELF-Datei namens
# *.test; ein anderes Programm darf dort nicht so heissen. Arbeitskopien,
# Datenbanken, Logs und alles andere bleiben. Nicht fuer Server oder eigene Rechner: Ohne
# CLAUDE_CODE_REMOTE=true bricht es ab.
#
#   arbeitsplatz_aufraeumen.sh einmal ORDNER   jetzt, wenn weniger als 20 GB frei sind
#   arbeitsplatz_aufraeumen.sh wache ORDNER    dasselbe alle 10 Minuten, bis die Umgebung endet
#
# ORDNER ist der Ablageordner der Sitzung. Go frischt die Zeit eines Eintrags
# beim Benutzen auf, sobald sie aelter als eine Stunde ist. Was zwei Stunden
# alt ist, braucht also kein laufender Bau. Laeuft schon eine Wache fuer ORDNER,
# endet eine zweite sofort.
set -euo pipefail
[ "${CLAUDE_CODE_REMOTE:-}" = true ] || { echo "nur in der Cloud-Umgebung einer Sitzung"; exit 1; }
[ "$#" -eq 2 ] && [ -d "$2" ] || { echo "Aufruf: $0 einmal|wache ORDNER"; exit 1; }
ORDNER="$(cd "$2" && pwd -P)"
# $(...) laesst Zeilenumbrueche am Ende weg: Das waere ein anderer Ordner.
[ "$ORDNER" -ef "$2" ] || { echo "ORDNER nicht eindeutig: $2"; exit 1; }
case "$ORDNER" in /tmp/?*) ;; *) echo "ORDNER muss unter /tmp liegen: $ORDNER"; exit 1 ;; esac
PATH="$PATH:/usr/local/go/bin"
SOLL_KB=$((20 * 1024 * 1024))

frei() {
  local kb
  kb="$(df -Pk "$ORDNER" | awk 'NR == 2 { print $4 }')"
  case "$kb" in ''|*[!0-9]*) echo "df nennt keinen freien Platz: \"$kb\"" >&2; return 1 ;; esac
  echo "$kb"
}

aufraeumen() {
  local vorher jetzt cache alter
  vorher="$(frei)"
  jetzt="$vorher"
  [ "$jetzt" -lt "$SOLL_KB" ] || return 0
  cache="$(go env GOCACHE)"
  # find folgt keinem Verweis und braucht den Pfad ohne "/" am Ende. Vor dem
  # ersten Bau gibt es den Ordner nicht.
  if [ -d "$cache" ]; then cache="$(cd "$cache" && pwd -P)"; else cache=""; fi
  for alter in 720 240 120; do
    find "$ORDNER" -maxdepth 1 -type f -name '*.test' -mmin "+$alter" \
      -exec sh -c '[ "$(head -c 4 "$1" | od -An -tx1)" = " 7f 45 4c 46" ]' _ {} \; -delete
    # Nur ein echter Cache von Go: README und Ordner mit zwei Hex-Zeichen.
    if [ -n "$cache" ] && grep -qs 'Go build system' "$cache/README"; then
      find "$cache" -mindepth 2 -maxdepth 2 -type f -path "$cache/[0-9a-f][0-9a-f]/*" -mmin "+$alter" -delete
    fi
    jetzt="$(frei)"
    [ "$jetzt" -lt "$SOLL_KB" ] || break
  done
  echo "$(date -u +%FT%TZ) aufgeraeumt: frei $((vorher / 1024)) MB -> $((jetzt / 1024)) MB"
}

case "$1" in
  einmal) aufraeumen ;;
  # Als eigener Aufruf: hinter "||" bricht bash in einer Funktion nicht mehr ab.
  # Die Sperre haelt nur die Wache selbst, nicht das sleep, das sie ueberlebt.
  wache)
    command -v flock > /dev/null || { echo "flock fehlt, keine Wache gestartet"; exit 1; }
    [ ! -L "$ORDNER/.aufraeumen.sperre" ] || { echo "die Sperrdatei ist ein Verweis"; exit 1; }
    exec 9>> "$ORDNER/.aufraeumen.sperre"
    flock -n 9 || { echo "eine Wache laeuft schon"; exit 0; }
    while :; do
      bash "$0" einmal "$ORDNER" 9>&- || echo "Aufraeumen gescheitert, naechster Versuch in 10 Minuten"
      sleep 600 9>&-
    done ;;
  *) echo "unbekannt: $1"; exit 1 ;;
esac
