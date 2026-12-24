#!/usr/bin/env bash
# Umzug C1, ALTER Server: die Images aller laufenden Container (genau die
# Staende, die laufen) fuer den neuen Server. Haelt nichts an. Laeuft ueber
# .github/workflows/c1-umzug.yml (phase abbilder und umziehen).
#
#   MODUS=liste   je Container eine Zeile "name image-id" (oeffentlich, kein
#                 Geheimnis). Daran erkennt umziehen, ob die Images auf dem
#                 neuen Server noch die laufenden sind.
#   MODUS=einstellungen  docker inspect der laufenden Container, an EMPF
#                 verschluesselt (enthaelt deren Umgebung): der neue Server
#                 prueft damit VOR dem Anhalten, ob er sie nachbauen kann.
#   MODUS=packen  jedes Image als umzug/<name>:stand markieren und alle in
#                 einem Strom (docker save, gzip) an EMPF verschluesselt ausgeben.
#
# Warum die Images mitziehen: Ein Neubau oder "latest" aus der Registry waere
# ein anderer Stand als der laufende, und auf dem neuen Server gibt es zu den
# privaten Images keine Anmeldung.
set -euo pipefail
umask 077
liste() {
  docker ps --format '{{.Names}}' | sort | while read -r c; do
    echo "$c $(docker inspect "$c" --format '{{.Image}}')"
  done
}
age_bereit() {
  EMPF="${EMPF:-}"
  [[ "$EMPF" =~ ^age1[qpzry9x8gf2tvdw0s3jn54khce6mua7l]{58}$ ]] || { echo "EMPF ist kein age-Empfaenger (age1..., 62 Zeichen)" >&2; exit 1; }
  AGE=/usr/local/lib/aequitas-sicherung/age
  [ -x "$AGE" ] || AGE="$(command -v age || true)"
  [ -n "$AGE" ] || { echo "age fehlt auf dem alten Server" >&2; exit 1; }
}
case "${MODUS:-}" in
  liste) liste ;;
  einstellungen)
    age_bereit
    docker inspect $(docker ps -q) | "$AGE" -r "$EMPF"
    ;;
  packen)
    age_bereit
    TAGS=()
    while read -r c id; do
      docker tag "$id" "umzug/$c:stand"
      TAGS+=("umzug/$c:stand")
    done < <(liste)
    [ "${#TAGS[@]}" -gt 0 ] || { echo "kein laufender Container" >&2; exit 1; }
    echo "Images: ${TAGS[*]}" >&2
    docker save "${TAGS[@]}" | gzip -1 | "$AGE" -r "$EMPF"
    ;;
  *) echo "MODUS: liste|einstellungen|packen" >&2; exit 1 ;;
esac
