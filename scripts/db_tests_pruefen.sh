#!/usr/bin/env bash
# Pruefungen des CI-Jobs db-tests (.github/workflows/ci.yml). Sie stehen in
# einem eigenen Skript, damit scripts/test_db_tests_pruefen.sh sie im Job
# workflows mit festen Ausgaben pruefen kann.
#
#   db_tests_pruefen.sh muster NAME MUSTER [AUSSER]
#     Rot, wenn MUSTER oder AUSSER ein "/" enthaelt. go test teilt -run und
#     -skip an jedem "/" in Ebenen (Teiltests). Mit -run 'TestX/a' steht
#     "=== RUN TestX" in der Ausgabe, obwohl TestX/b nie lief; die Pruefung
#     "abschluss" sieht nur die oberste Ebene und zaehlte TestX als gelaufen.
#
#   db_tests_pruefen.sh abschluss ALLE_TESTS ERLAUBT AUSGABE...
#     ALLE_TESTS: die Namen aus go test -list, einer je Zeile.
#     ERLAUBT: die Tests, die sich ueberspringen duerfen
#       (.github/db-tests-uebersprungen.txt): ein Name je Zeile, nach "#" der
#       Grund; leere Zeilen und reine Kommentarzeilen zaehlen nicht.
#     AUSGABE: die Ausgaben von go test -v der Gruppen.
#     Rot, wenn
#       - ein Test aus ALLE_TESTS in keiner AUSGABE eine Zeile "=== RUN" auf
#         oberster Ebene hat: Keine Gruppe nimmt ihn;
#       - sich ein Test oder Teiltest ueberspringt ("--- SKIP"), der nicht in
#         ERLAUBT steht. go test schreibt "=== RUN" auch fuer einen Test, der
#         t.Skip ruft; die erste Regel allein zeigt also nicht, dass er lief.
#         Fehlte etwa AEQUITAS_DB_B, uebersprangen sich die Tests mit zwei
#         Knoten still, und der Job bliebe sonst gruen;
#       - ein Eintrag in ERLAUBT sich in keiner AUSGABE uebersprang. Dann ist
#         er veraltet, und die Liste nennt nicht mehr genau die Tests, die
#         nicht laufen.
#     Eine fehlende oder leere Datei ist rot, nie gruen.
set -euo pipefail
export LC_ALL=C

aufruf() {
  echo "Aufruf: $0 muster NAME MUSTER [AUSSER]" >&2
  echo "        $0 abschluss ALLE_TESTS ERLAUBT AUSGABE..." >&2
  exit 2
}

case "${1:-}" in
  muster)
    [ $# -eq 3 ] || [ $# -eq 4 ] || aufruf
    case "$3${4:-}" in
      */*)
        echo "::error title=db-tests $2::MUSTER und AUSSER duerfen kein \"/\" enthalten (go test trennt dort Teiltests ab, die Pruefung am Ende sieht nur die oberste Ebene)"
        exit 1
        ;;
    esac
    ;;
  abschluss)
    [ $# -ge 4 ] || aufruf
    alle=$2
    erlaubt_datei=$3
    shift 3
    rot=0
    fehler() {
      echo "::error title=db-tests::$1"
      rot=1
    }
    for f in "$alle" "$erlaubt_datei" "$@"; do
      [ -f "$f" ] && [ -r "$f" ] || { fehler "Datei fehlt: $f"; }
    done
    [ "$rot" -eq 0 ] || exit 1
    [ -s "$alle" ] || { fehler "Die Liste aller Tests ist leer: $alle"; exit 1; }

    w=$(mktemp -d)
    trap 'rm -rf "$w"' EXIT
    sort -u "$alle" > "$w/alle"
    # ERLAUBT: Kommentar ab "#" weg, Leerraum weg; jede Zeile, die dann nicht
    # leer ist, muss genau ein Name sein.
    sed -E 's/#.*$//; s/^[[:space:]]+//; s/[[:space:]]+$//' "$erlaubt_datei" > "$w/erlaubt_sed"
    # grep: 1 heisst "keine Zeile" (leere Liste), 2 ein Fehler.
    grep -v '^$' "$w/erlaubt_sed" > "$w/erlaubt_roh" || [ $? -eq 1 ]
    while IFS= read -r zeile; do
      case "$zeile" in
        *[[:space:]]*) fehler "Zeile in $erlaubt_datei ist kein einzelner Testname: $zeile" ;;
      esac
    done < "$w/erlaubt_roh"
    [ "$rot" -eq 0 ] || exit 1
    sort -u "$w/erlaubt_roh" > "$w/erlaubt"
    # Oberste Ebene: "=== RUN" ohne "/" im Namen (Teiltests stehen dort mit
    # ihrem ganzen Pfad, etwa TestX/teil). Uebersprungen: jede Ebene; ein
    # Teiltest steht eingerueckt mit seinem ganzen Pfad.
    sed -nE 's/^=== RUN +([^[:space:]/]+)$/\1/p' "$@" | sort -u > "$w/gelaufen"
    sed -nE 's/^[[:space:]]*--- SKIP: ([^[:space:]]+) \(.*$/\1/p' "$@" | sort -u > "$w/uebersprungen"

    # Erst in Dateien, damit set -e einen Fehler von comm sieht (in einer
    # Prozessersetzung bliebe er unbemerkt, und die Schleife laese nichts).
    comm -23 "$w/alle" "$w/gelaufen" > "$w/fehlt"
    comm -23 "$w/uebersprungen" "$w/erlaubt" > "$w/nicht_erlaubt"
    comm -23 "$w/erlaubt" "$w/uebersprungen" > "$w/veraltet"
    while IFS= read -r t; do
      fehler "$t lief in keiner Gruppe"
    done < "$w/fehlt"
    while IFS= read -r t; do
      fehler "$t uebersprang sich (t.Skip), steht aber nicht in $erlaubt_datei"
    done < "$w/nicht_erlaubt"
    while IFS= read -r t; do
      fehler "$t steht in $erlaubt_datei, uebersprang sich aber nicht (Eintrag veraltet)"
    done < "$w/veraltet"
    [ "$rot" -eq 0 ] || exit 1
    echo "Alle $(wc -l < "$w/alle") Tests liefen in einer Gruppe; $(wc -l < "$w/uebersprungen") uebersprangen sich, alle erlaubt ($erlaubt_datei)."
    ;;
  *)
    aufruf
    ;;
esac
