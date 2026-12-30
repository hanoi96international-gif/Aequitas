#!/usr/bin/env bash
# Missbrauchs- und Gutfaelle fuer deploy/quanten-messdienst.sh mit
# gefaelschtem id, docker, systemctl, journalctl und age (kein root, kein IBM,
# kein C1). Geprueft wird, was das Skript selbst entscheidet: Ein neuer
# IBM-Schluessel gilt erst nach Probe und Kontoabfrage, sonst bleibt der alte;
# der Schluessel erscheint nie in der Ausgabe; stand aendert nichts.
set -euo pipefail
cd "$(dirname "$0")/.."
D=$(mktemp -d); trap 'rm -rf "$D"' EXIT
mkdir -p "$D/bin" "$D/q/deploy/validator" "$D/q/forschung/quantengeld" "$D/mq/vorgemerkt" "$D/opt/home" "$D/etc"
faelschen() { cat > "$1"; chmod +x "$1"; }
faelschen "$D/bin/id" <<'EOF'
#!/usr/bin/env bash
echo "${UID_FAKE:-0}"
EOF
faelschen "$D/bin/docker" <<'EOF'
#!/usr/bin/env bash
echo "NODE_KEY=nie-zeigen"; echo "AEQUITAS_QS_MESSQUELLE=${MQ_FAKE-/data/quanten}"
EOF
faelschen "$D/bin/systemctl" <<'EOF'
#!/usr/bin/env bash
[ -z "${SYSTEMD_TOT:-}" ] || { echo "Failed to connect to bus" >&2; exit 1; }
e="${*: -1}"  # der Timer, um den es geht
T="${TIMER:-active}"; [ ! -e "$PROT.aus.$e" ] || T=inactive
A="${TIMER_AN:-enabled}"; [ ! -e "$PROT.aus.$e" ] || A=disabled
case "$1" in
  is-active) [ "${2:-}" = -q ] || echo "$T"; [ "$T" = active ] ;;
  is-enabled) [ "${2:-}" = -q ] || echo "$A"; [ "$A" = enabled ] ;;
  show) echo success ;;
  disable) echo "systemctl $*" >> "$PROT"; [[ "$e" != *${DISABLE_KAPUTT:-nie}* ]] || { echo "Failed to disable unit" >&2; exit 1; }; : > "$PROT.aus.$e" ;;
  *) echo "systemctl $*" >> "$PROT" ;;
esac
EOF
faelschen "$D/bin/journalctl" <<'EOF'
#!/usr/bin/env bash
echo "Vormerkung 0123456789abcdef...: gemessen, 1104 Qubits"
echo "Traceback: crn:v1:konto-nie-zeigen"
printf '\033[31m%s\033[0m\n' "ABBRUCH: kein IBM-Schluessel (/etc/x)" "Fehler: crn:v1:rot-nie-zeigen"
echo "Vormerkung crn:v1:auch-nie-zeigen"
echo "Messung gescheitert (RuntimeError), Fehlversuch 2 in Folge -- Pause bis 2026-12-29 20:15 UTC"
echo "Konto: IBM nimmt den Schluessel an, Rechner ibm_x bereit, noch 594 s Rechenzeit frei"
EOF
# install: ohne root kein Besitzerwechsel, nur das Verzeichnis.
faelschen "$D/bin/install" <<'EOF'
#!/usr/bin/env bash
mkdir -p "${@: -1}"
EOF
# age: oeffnet nur mit dem richtigen Host-Schluessel.
faelschen "$D/age" <<'EOF'
#!/usr/bin/env bash
[ "$1 $2" = "-d -i" ] && [ "$(cat "$3")" = host-c1 ] || { echo "age: geheim-falsch" >&2; exit 1; }
cat "$4"
EOF
faelschen "$D/q/deploy/validator/quanten-einrichten.sh" <<'EOF'
#!/usr/bin/env bash
if read -r x; then echo "FRAGT NACH EINGABE" >> "$PROT"; fi
echo "einrichten ${QS_SCHLUESSEL##*/} $(cat "$QS_SCHLUESSEL") tag=${QS_JE_TAG:-} $*" >> "$PROT"
[ "${EINRICHTEN_KAPUTT:-}" != 1 ]
EOF
faelschen "$D/q/deploy/validator/quanten-messen.sh" <<'EOF'
#!/usr/bin/env bash
echo "messen ${QS_SCHLUESSEL##*/} $(cat "$QS_SCHLUESSEL") $*" >> "$PROT"
[ "${KONTO_KAPUTT:-}" != 1 ]
EOF
: > "$D/q/forschung/quantengeld/hardware_ibm.py"
: > "$D/mq/vorgemerkt/aa.basen"; : > "$D/mq/bb.json"
echo host-c1 > "$D/hostkey"; echo host-anders > "$D/hostkey-anders"
ALT=alter-schluessel-0123456789; NEU=neuer-schluessel-0123456789
printf '%s' "$NEU" > "$D/chiffrat"
export PATH="$D/bin:$PATH" PROT="$D/prot" QS_VERZEICHNIS="$D/mq" QS_OPT="$D/opt" QS_SCHLUESSEL="$D/etc/ibm-token" \
  QS_SPERRE="$D/sperre" HOSTKEY="$D/hostkey" AGE="$D/age" QS_QUELLE="$D/q" QS_CHIFFRAT="$D/chiffrat" QS_WARTEN=1

fehler() { echo "FEHLER: $*"; cat "$D/aus"; exit 1; }
lauf() { # erwartung beschreibung modus... [-- env...]
  local soll=$1 was=$2 args=() e; shift 2
  while [ $# -gt 0 ] && [ "$1" != "--" ]; do args+=("$1"); shift; done
  [ $# -eq 0 ] || shift
  : > "$PROT"; printf '%s' "$ALT" > "$QS_SCHLUESSEL"; rm -f "$QS_SCHLUESSEL.neu" "$PROT".aus.*
  if env "$@" bash deploy/quanten-messdienst.sh "${args[@]}" >"$D/aus" 2>&1; then e=ok; else e=halt; fi
  [ "$e" = "$soll" ] || fehler "$was -> $e, erwartet $soll"
  [ ! -e "$QS_SCHLUESSEL.neu" ] || fehler "$was: neuer Schluessel liegt noch daneben"
  ! grep -qE "$ALT|$NEU|nie-zeigen|geheim-falsch" "$D/aus" || fehler "$was: Geheimes in der Ausgabe"
  if [ "$soll" = halt ]; then
    [ "$(cat "$QS_SCHLUESSEL")" = "$ALT" ] || fehler "$was: alter Schluessel ersetzt"
    ! grep -q -- --automatisch "$PROT" || fehler "$was: Timer trotzdem eingerichtet"
  fi
  echo "ok: $was -> $e"
}

lauf ok "stand" stand
[ ! -s "$PROT" ] || fehler "stand hat etwas geaendert: $(cat "$PROT")"
grep -qx "Vorgemerkt, noch nicht gemessen: 1" "$D/aus" && grep -qx "Gemessen, noch nicht verwendet: 1" "$D/aus" || fehler "stand: Zahlen"
grep -qx "  ABBRUCH: kein IBM-Schluessel (/etc/x)" "$D/aus" || fehler "stand: Abbruch von quanten-messen.sh fehlt"
grep -q "Vormerkung 0123456789abcdef" "$D/aus" && grep -q "noch 594 s" "$D/aus" || fehler "stand: Protokoll fehlt"
grep -qx "Zaehler: noch keiner" "$D/aus" && grep -qx "Pause nach Fehlversuchen: keine" "$D/aus" || fehler "stand: Zaehler"
grep -q "Fehlversuch 2 in Folge" "$D/aus" || fehler "stand: Fehlversuch fehlt"
mkdir -m 700 "$D/mq-neu"
lauf ok "stand, noch nie etwas vorgemerkt" stand -- QS_VERZEICHNIS="$D/mq-neu"
grep -qx "Vorgemerkt, noch nicht gemessen: 0" "$D/aus" || fehler "stand: Zahlen ohne Vormerkung"
lauf ok "stand, nichts eingerichtet" stand -- QS_VERZEICHNIS="$D/fehlt" QS_OPT="$D/fehlt" MQ_FAKE=
grep -qx "Messverzeichnis: fehlt" "$D/aus" && grep -qx "Knoten: liest KEIN Messverzeichnis" "$D/aus" || fehler "stand: nichts eingerichtet"
echo '{"tag": "2026-12-29", "messungen": 3}' > "$D/opt/home/messungen-je-tag.json"
lauf ok "stand mit Zaehler" stand
grep -qF 'Zaehler: {"tag": "2026-12-29", "messungen": 3}' "$D/aus" || fehler "Zaehler nicht gezeigt"
echo '{"tag": "::error::nie-zeigen", "messungen": 3}' > "$D/opt/home/messungen-je-tag.json"
echo '{"fehler": 1, "bis": "nie-zeigen"}' > "$D/opt/home/messungen-je-tag.json.pause"
lauf ok "stand, Zaehler mit fremdem Inhalt" stand
mkfifo "$D/opt/home/fifo"; mv "$D/opt/home/fifo" "$D/opt/home/messungen-je-tag.json"
SECONDS=0; lauf ok "stand, FIFO statt Zaehler" stand
[ "$SECONDS" -lt 20 ] && grep -qx "Zaehler: noch keiner" "$D/aus" || fehler "stand: FIFO haelt auf"
mv "$D/opt/home/messungen-je-tag.json" "$D/opt/home/messungen-je-tag.json.pause"
SECONDS=0; lauf ok "stand, FIFO statt Pause" stand
[ "$SECONDS" -lt 20 ] && grep -qx "Pause nach Fehlversuchen: keine" "$D/aus" || fehler "stand: FIFO statt Pause haelt auf"
rm -f "$D/opt/home/messungen-je-tag.json" "$D/opt/home/messungen-je-tag.json.pause"

echo '{"fehler": 2, "bis": 1798575300}' > "$D/opt/home/messungen-je-tag.json.pause"
lauf ok "stand mit Pause" stand
grep -qF 'Pause nach Fehlversuchen: {"fehler": 2, "bis": 1798575300}' "$D/aus" || fehler "Pause nicht gezeigt"
lauf halt "IBM lehnt ab, die Pause bleibt" einrichten -- KONTO_KAPUTT=1
[ -e "$D/opt/home/messungen-je-tag.json.pause" ] || fehler "Pause trotz Ablehnung aufgehoben"
lauf ok "einrichten" einrichten -- QS_JE_TAG=5
[ ! -e "$D/opt/home/messungen-je-tag.json.pause" ] || fehler "Pause gilt nach dem Einrichten weiter"
[ "$(cat "$PROT")" = "einrichten ibm-token.neu $NEU tag=5 
messen ibm-token.neu $NEU --konto
einrichten ibm-token $NEU tag=5 --automatisch" ] || fehler "Reihenfolge: $(cat "$PROT")"
[ "$(cat "$QS_SCHLUESSEL")" = "$NEU" ] && [ "$(stat -c %a "$QS_SCHLUESSEL")" = 600 ] || fehler "neuer Schluessel nicht abgelegt"

lauf halt "IBM nimmt den Schluessel nicht an" einrichten -- KONTO_KAPUTT=1
lauf halt "Einrichten scheitert" einrichten -- EINRICHTEN_KAPUTT=1
lauf halt "fuer einen anderen Rechner verschluesselt" einrichten -- HOSTKEY="$D/hostkey-anders"
for t in "zu-kurz" "mit leerzeichen 0123456789" "0123456789012345678901\$(id)" "$(printf 'a%.0s' $(seq 1 201))" $'0123456789012345678901\nzweite-zeile'; do
  printf '%s' "$t" > "$D/falsch"
  lauf halt "Form '${t:0:12}'" einrichten -- QS_CHIFFRAT="$D/falsch"
done
: > "$D/leer"; lauf halt "leeres Chiffrat" einrichten -- QS_CHIFFRAT="$D/leer"
head -c 5000 /dev/zero > "$D/gross"; lauf halt "Chiffrat zu gross" einrichten -- QS_CHIFFRAT="$D/gross"
grep -q "kein verschluesselter IBM-Schluessel" "$D/aus" || fehler "zu grosses Chiffrat wurde geoeffnet"
lauf halt "kein Chiffrat" einrichten -- QS_CHIFFRAT="$D/fehlt"
lauf halt "keine Quelle" einrichten -- QS_QUELLE="$D/fehlt"
lauf halt "age fehlt" einrichten -- AGE="$D/fehlt"
grep -q "age fehlt auf C1" "$D/aus" || fehler "age fehlt: falscher Grund"
lauf halt "Knoten ohne Messverzeichnis" einrichten -- MQ_FAKE=
for j in 0 65 abc "8;id" " 8"; do lauf halt "QS_JE_TAG '$j'" einrichten -- QS_JE_TAG="$j"; done
lauf halt "nicht root" einrichten -- UID_FAKE=1000
lauf halt "unbekannter Modus" loeschen
lauf halt "kein Modus"
lauf halt "zwei Modi" stand aus
# Eine Messung laeuft (Sperre gehalten): nichts wechselt unter ihr.
flock "$D/sperre" sleep 30 & halter=$!
for _ in 1 2 3 4 5 6 7 8 9 10; do flock -n "$D/sperre" true 2>/dev/null || break; sleep 0.1; done
lauf halt "Messung laeuft" einrichten
[ ! -s "$PROT" ] || fehler "trotz laufender Messung eingerichtet"
pkill -P "$halter" 2>/dev/null || true; kill "$halter" 2>/dev/null || true; wait "$halter" 2>/dev/null || true

lauf ok "aus" aus
[ "$(cat "$PROT")" = "systemctl disable --now aequitas-quanten.timer
systemctl disable --now aequitas-quanten-konto.timer
systemctl stop aequitas-quanten-konto.service
systemctl reset-failed aequitas-quanten.service aequitas-quanten-konto.service" ] || fehler "aus: $(cat "$PROT")"
[ "$(cat "$QS_SCHLUESSEL")" = "$ALT" ] || fehler "aus: Schluessel weg"
lauf ok "aus, noch kein Timer eingerichtet" aus -- DISABLE_KAPUTT=timer TIMER=inactive TIMER_AN=not-found
grep -q "Messdienst angehalten" "$D/aus" && grep -q "^Timer: inactive" "$D/aus" || fehler "aus ohne Timer: stand fehlt"
for t in aequitas-quanten.timer konto.timer; do
  lauf halt "aus, $t laeuft weiter" aus -- DISABLE_KAPUTT=$t TIMER_AN=disabled
  lauf halt "aus, $t startete wieder mit dem Server" aus -- DISABLE_KAPUTT=$t TIMER=inactive
done
lauf halt "aus, systemd antwortet nicht" aus -- SYSTEMD_TOT=1
! grep -q "Messdienst angehalten" "$D/aus" || fehler "ohne Antwort von systemd: angehalten gemeldet"
# Laeuft der Timer danach nicht, meldet das Einrichten keinen Erfolg.
rm -f "$PROT".aus.*; : > "$PROT"; if TIMER=inactive bash deploy/quanten-messdienst.sh einrichten >"$D/aus" 2>&1; then fehler "Timer aus, trotzdem Erfolg"; fi
echo "ok: Timer laeuft nicht -> halt"

# quanten-einrichten.sh, Abschnitt Timer: alte Fehlschlaege vergessen (zaehlt auch
# die Startversuche neu), dann Timer an, dann das Konto gleich einmal pruefen.
sed -n '/^# 5\. Timer/,/^fi$/p' deploy/validator/quanten-einrichten.sh > "$D/timer.sh"
mkdir -p "$D/systemd"; : > "$PROT"
( gruen() { :; }; AUTOMATISCH=1 QS_JE_TAG=8 QS_SYSTEMD="$D/systemd"; set -e; . "$D/timer.sh" ) || fehler "Timer einrichten"
[ "$(cat "$PROT")" = "systemctl daemon-reload
systemctl reset-failed aequitas-quanten.service aequitas-quanten-konto.service
systemctl enable --now aequitas-quanten.timer aequitas-quanten-konto.timer
systemctl start --no-block aequitas-quanten-konto.service" ] || fehler "Timer einrichten: $(cat "$PROT")"
[ "$(ls "$D/systemd" | wc -l)" = 4 ] || fehler "Dienste und Timer: $(ls "$D/systemd")"
echo "ok: Timer einrichten"
echo "alle Faelle ok"
