#!/usr/bin/env bash
# Gut- und Missbrauchsfaelle fuer scripts/db_tests_pruefen.sh, die Pruefungen
# des CI-Jobs db-tests, mit festen Ausgaben von go test -v. Anlass: die
# Pruefung von #714 (niedrig 1: ein uebersprungener Test zaehlte als gelaufen;
# Hinweis 1: "kein / in MUSTER und AUSSER" stand nur im Kommentar).
set -euo pipefail
cd "$(dirname "$0")/.."
P="$PWD/scripts/db_tests_pruefen.sh"
LISTE="$PWD/.github/db-tests-uebersprungen.txt"
CI="$PWD/.github/workflows/ci.yml"
for f in "$P" "$LISTE" "$CI"; do
  [ -f "$f" ] || { echo "FEHLER: $f fehlt"; exit 1; }
done
D=$(mktemp -d)
trap 'rm -rf "$D"' EXIT
fehler=0

# lauf ERWARTUNG BESCHREIBUNG MUSS_ENTHALTEN BEFEHL...: ERWARTUNG ist gruen
# oder rot; MUSS_ENTHALTEN (leer: egal) muss in der Ausgabe stehen, damit die
# Meldung den Schuldigen nennt.
lauf() {
  local erw=$1 was=$2 muss=$3 e
  shift 3
  if "$@" > "$D/aus.txt" 2>&1; then e=gruen; else e=rot; fi
  if [ "$e" != "$erw" ]; then
    echo "FEHLER: $was: erwartet $erw, war $e"
    sed 's/^/    /' "$D/aus.txt"
    fehler=1
  elif [ -n "$muss" ] && ! grep -qF -- "$muss" "$D/aus.txt"; then
    echo "FEHLER: $was: Ausgabe nennt \"$muss\" nicht"
    sed 's/^/    /' "$D/aus.txt"
    fehler=1
  else
    echo "ok: $was ($e)"
  fi
}

# --- muster ---------------------------------------------------------------
lauf gruen "MUSTER ohne /" "" bash "$P" muster realdb '_RealDB$|RealDB$'
lauf gruen "MUSTER und AUSSER ohne /" "" bash "$P" muster realdb '_RealDB$|RealDB$' '^TestVierKnotenQuanten.*_RealDB$'
lauf gruen "rest: MUSTER . mit langem AUSSER" "" bash "$P" muster rest '.' '_RealDB$|RealDB$|TestWAL|TestTransferWAL'
lauf rot "MUSTER mit /" "db-tests teil" bash "$P" muster teil 'TestX/a'
lauf rot "AUSSER mit /" "db-tests teil" bash "$P" muster teil 'TestX' 'TestX/a|TestY'
lauf rot "nur / im AUSSER am Ende" "" bash "$P" muster teil '.' 'TestY|TestX/'
lauf rot "muster ohne MUSTER" "" bash "$P" muster teil

# --- abschluss: feste Ausgaben ---------------------------------------------
printf '%s\n' TestA TestB TestC FuzzF TestÄnderung TestErlaubt > "$D/alle.txt"
cat > "$D/out_eins.txt" <<'AUS'
=== RUN   TestA
--- PASS: TestA (0.00s)
=== RUN   TestB
=== RUN   TestB/teil
--- PASS: TestB (0.00s)
    --- PASS: TestB/teil (0.00s)
PASS
ok  	beispiel/keeper	0.1s
AUS
cat > "$D/out_zwei.txt" <<'AUS'
=== RUN   TestC
--- PASS: TestC (0.01s)
=== RUN   FuzzF
=== RUN   FuzzF/seed#0
--- PASS: FuzzF (0.00s)
    --- PASS: FuzzF/seed#0 (0.00s)
=== RUN   TestÄnderung
--- PASS: TestÄnderung (0.00s)
=== RUN   TestErlaubt
    erlaubt_test.go:9: opt-in: BEISPIEL_BENCH=1
--- SKIP: TestErlaubt (0.00s)
PASS
ok  	beispiel/keeper	0.2s
AUS
cat > "$D/erlaubt.txt" <<'AUS'
# Kopf
TestErlaubt     # BEISPIEL_BENCH=1

AUS
A="$D/alle.txt"
E="$D/erlaubt.txt"
lauf gruen "Gutfall" "Alle 6 Tests liefen in einer Gruppe; 1 uebersprangen sich" \
  bash "$P" abschluss "$A" "$E" "$D/out_eins.txt" "$D/out_zwei.txt"

# Ein Test, den keine Gruppe nimmt.
printf '%s\n' TestA TestB TestC FuzzF TestÄnderung TestErlaubt TestNirgends > "$D/alle_mehr.txt"
lauf rot "Test in keiner Gruppe" "TestNirgends lief in keiner Gruppe" \
  bash "$P" abschluss "$D/alle_mehr.txt" "$E" "$D/out_eins.txt" "$D/out_zwei.txt"

# Nur ein Teiltest von TestC lief (etwa mit -run 'TestC/x'), TestC/y nicht.
# go test schreibt dann auch "=== RUN   TestC", und abschluss zaehlt TestC als
# gelaufen: Welche Teiltests es gibt, weiss abschluss nicht, denn go test
# -list nennt nur die oberste Ebene. Davor schuetzt allein "muster" (kein "/"
# in MUSTER oder AUSSER, Faelle oben). Der Fall haelt fest, dass abschluss
# hier gruen ist, damit niemand eine zweite Sicherung annimmt (Pruefung von
# #717, niedrig 1: der fruehere Fall nahm eine Ausgabe ohne die Elternzeile
# an, die go test nie schreibt).
awk '{ print }
     /^=== RUN   TestC$/ { print "=== RUN   TestC/x" }
     /^--- PASS: TestC \(0\.01s\)$/ { print "    --- PASS: TestC/x (0.00s)" }' \
  "$D/out_zwei.txt" > "$D/out_zwei_teil.txt"
grep -q '^=== RUN   TestC$' "$D/out_zwei_teil.txt"
grep -q '^=== RUN   TestC/x$' "$D/out_zwei_teil.txt"
grep -q '^    --- PASS: TestC/x ' "$D/out_zwei_teil.txt"
lauf gruen "nur ein Teiltest lief (abschluss sieht es nicht, nur muster schuetzt)" \
  "Alle 6 Tests liefen in einer Gruppe" \
  bash "$P" abschluss "$A" "$E" "$D/out_eins.txt" "$D/out_zwei_teil.txt"

# Der Fall aus der Pruefung von #714: TestC ueberspringt sich (etwa ohne
# AEQUITAS_DB_B), andere Tests der Gruppe bestehen.
sed 's/^--- PASS: TestC (0.01s)$/--- SKIP: TestC (0.00s)/' "$D/out_zwei.txt" > "$D/out_zwei_skip.txt"
grep -q '^--- SKIP: TestC ' "$D/out_zwei_skip.txt"
lauf rot "unerlaubter Uebersprung" "TestC uebersprang sich" \
  bash "$P" abschluss "$A" "$E" "$D/out_eins.txt" "$D/out_zwei_skip.txt"

# Ein Teiltest ueberspringt sich.
sed 's/^    --- PASS: TestB\/teil (0.00s)$/    --- SKIP: TestB\/teil (0.00s)/' "$D/out_eins.txt" > "$D/out_eins_teilskip.txt"
grep -q -- '--- SKIP: TestB/teil ' "$D/out_eins_teilskip.txt"
lauf rot "unerlaubter Uebersprung eines Teiltests" "TestB/teil uebersprang sich" \
  bash "$P" abschluss "$A" "$E" "$D/out_eins_teilskip.txt" "$D/out_zwei.txt"

# Ein Test mit Zeichen ausserhalb von ASCII ueberspringt sich.
sed 's/^--- PASS: TestÄnderung (0.00s)$/--- SKIP: TestÄnderung (0.00s)/' "$D/out_zwei.txt" > "$D/out_zwei_umlaut.txt"
grep -q '^--- SKIP: TestÄnderung ' "$D/out_zwei_umlaut.txt"
lauf rot "unerlaubter Uebersprung (Name ausserhalb von ASCII)" "TestÄnderung uebersprang sich" \
  bash "$P" abschluss "$A" "$E" "$D/out_eins.txt" "$D/out_zwei_umlaut.txt"

# Ein erlaubter Uebersprung, der nicht mehr geschieht (veraltet).
printf 'TestErlaubt\nTestA   # laeuft laengst\n' > "$D/erlaubt_veraltet.txt"
lauf rot "veralteter Eintrag" "TestA steht in" \
  bash "$P" abschluss "$A" "$D/erlaubt_veraltet.txt" "$D/out_eins.txt" "$D/out_zwei.txt"
printf 'TestErlaubt\nTestGibtEsNicht\n' > "$D/erlaubt_weg.txt"
lauf rot "Eintrag ohne Test" "TestGibtEsNicht steht in" \
  bash "$P" abschluss "$A" "$D/erlaubt_weg.txt" "$D/out_eins.txt" "$D/out_zwei.txt"

# Leere Liste: der Uebersprung von TestErlaubt ist dann nicht erlaubt.
printf '# nur Kommentar\n\n' > "$D/erlaubt_leer.txt"
lauf rot "leere Liste erlaubter Uebersprunge" "TestErlaubt uebersprang sich" \
  bash "$P" abschluss "$A" "$D/erlaubt_leer.txt" "$D/out_eins.txt" "$D/out_zwei.txt"

# Kaputte Zeile in der Liste.
printf 'TestErlaubt TestA\n' > "$D/erlaubt_kaputt.txt"
lauf rot "zwei Namen in einer Zeile" "kein einzelner Testname" \
  bash "$P" abschluss "$A" "$D/erlaubt_kaputt.txt" "$D/out_eins.txt" "$D/out_zwei.txt"

# Fehlende und leere Dateien sind rot, nie gruen.
: > "$D/alle_leer.txt"
lauf rot "leere Liste aller Tests" "ist leer" \
  bash "$P" abschluss "$D/alle_leer.txt" "$E" "$D/out_eins.txt" "$D/out_zwei.txt"
lauf rot "Liste aller Tests fehlt" "Datei fehlt" \
  bash "$P" abschluss "$D/fehlt.txt" "$E" "$D/out_eins.txt" "$D/out_zwei.txt"
lauf rot "Liste erlaubter Uebersprunge fehlt" "Datei fehlt" \
  bash "$P" abschluss "$A" "$D/fehlt.txt" "$D/out_eins.txt" "$D/out_zwei.txt"
lauf rot "keine Ausgabe (Muster ohne Treffer)" "Datei fehlt" \
  bash "$P" abschluss "$A" "$E" "$D/out_*.nichts"
lauf rot "ohne Ausgabe-Datei" "" bash "$P" abschluss "$A" "$E"
lauf rot "unbekannter Befehl" "" bash "$P" pruefen

# --- die echte Liste und der echte Job --------------------------------------
# Jeder Eintrag der echten Liste ist ein Test im Paket (ein veralteter faellt
# sonst erst im Job db-tests auf).
sed -E 's/#.*$//; s/^[[:space:]]+//; s/[[:space:]]+$//' "$LISTE" > "$D/liste_sed"
grep -v '^$' "$D/liste_sed" > "$D/liste" || [ $? -eq 1 ]
while IFS= read -r t; do
  if grep -qE "^func ${t}\(" x/humanity/keeper/*_test.go; then
    echo "ok: $t steht im Paket"
  else
    echo "FEHLER: $t aus $LISTE ist kein Test in x/humanity/keeper"
    fehler=1
  fi
done < "$D/liste"
# ci.yml ruft beide Pruefungen auf.
for muss in 'bash scripts/db_tests_pruefen.sh muster "$name" "$1" "${2:-}"' \
            'bash scripts/db_tests_pruefen.sh abschluss teile/alle_realdb.txt .github/db-tests-uebersprungen.txt teile/out_*.txt'; do
  if grep -qF -- "$muss" "$CI"; then
    echo "ok: ci.yml ruft: $muss"
  else
    echo "FEHLER: ci.yml ruft nicht: $muss"
    fehler=1
  fi
done

[ "$fehler" -eq 0 ] || { echo "test_db_tests_pruefen: FEHLER"; exit 1; }
echo "test_db_tests_pruefen: alle Faelle wie erwartet"
