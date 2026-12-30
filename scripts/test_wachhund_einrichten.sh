#!/usr/bin/env bash
# Test fuer deploy/wachhund-einrichten.sh: Ohne Angabe gilt der hinterlegte
# Kanal; fehlt er oder ist er manipuliert, bricht das Skript ab und aendert
# nichts. crontab und curl sind Attrappen, /root/wachhund ist ein
# Testverzeichnis.
set -euo pipefail
cd "$(dirname "$0")/.."
T="$(mktemp -d)"
trap 'rm -rf "${T:?}"' EXIT
fehl() { echo "FEHLER: $*" >&2; exit 1; }
W="$T/wachhund"
mkdir -p "$T/bin" "$W"
sed "s#/root/wachhund#$W#g" deploy/wachhund-einrichten.sh > "$T/skript"

cat > "$T/bin/crontab" <<'ATTRAPPE'
#!/bin/bash
if [ "$1" = -l ]; then cat "$ATTRAPPE_T/cron" 2>/dev/null; else cat > "$ATTRAPPE_T/cron"; fi
ATTRAPPE
cat > "$T/bin/curl" <<'ATTRAPPE'
#!/bin/bash
printf '%s\n' "$*" >> "$ATTRAPPE_T/curl"
case "$*" in
  *ntfy.sh/*) echo '{"id":"x"}' ;;
  *telegram*) echo '{"ok":true}' ;;
  *api/wache*) if [ -n "${ATTRAPPE_KNOTEN_ROT:-}" ]; then printf '{"befunde":["Knoten steht"]}\n503'; else printf '{}\n200'; fi ;;
esac
ATTRAPPE
# Stand der Dienste: ATTRAPPE_FAILED und ATTRAPPE_ACTIVATING, sonst inactive.
# Die Timer laufen, ausser mit ATTRAPPE_TIMER_AUS=inactive oder failed.
# ATTRAPPE_HAENGT: Keine Antwort; ATTRAPPE_STUMM: nur zu den Timern eine.
# ATTRAPPE_LAUF: letzter Lauf aus Sicht von systemd, sonst geglueckt.
cat > "$T/bin/systemctl" <<'ATTRAPPE'
#!/bin/bash
[ -z "${ATTRAPPE_HAENGT:-}" ] || exec sleep 60
if [ "$1" = show ]; then
  lauf=(${ATTRAPPE_LAUF:-success 0 81234567})
  printf 'Result=%s\nExecMainStatus=%s\nExecMainExitTimestampMonotonic=%s\n' "${lauf[@]}"
  exit 0
fi
[ "$1" = is-active ] || exit 1
case "$2" in
  *.timer) echo "${ATTRAPPE_TIMER_AUS:-active}" ;;
  *) [ -z "${ATTRAPPE_STUMM:-}" ] || exit 1 ;;&
  "${ATTRAPPE_FAILED:-}") echo failed ;;
  "${ATTRAPPE_ACTIVATING:-}") echo activating ;;
  *) echo inactive ;;
esac
exit 3
ATTRAPPE
chmod +x "$T/bin/crontab" "$T/bin/curl" "$T/bin/systemctl"

lauf() {
  rm -f "$T/cron" "$T/curl"
  env -i PATH="$T/bin:$PATH" ATTRAPPE_T="$T" PARTNER= BOXNAME=c1 TESTEN=true "$@" \
    bash "$T/skript" > "$T/aus" 2>&1
}
hinterlegen() {  # Token Chat Kanal
  printf 'TELEGRAM_BOT_TOKEN=%s\nTELEGRAM_CHAT_ID=%s\nNTFY_KANAL=%s\nPARTNER=\nBOXNAME=c1\n' "$1" "$2" "$3" > "$W/env"
}
LEER=(TOKEN= CHAT= NTFY_KANAL=)
K=hinterlegt-0123456789abcdef

hinterlegen "" "" "$K"
lauf "${LEER[@]}" || { cat "$T/aus"; fehl "hinterlegter Kanal nicht uebernommen"; }
grep -qx "NTFY_KANAL=$K" "$W/env" || fehl "Kanal nicht behalten"
grep -q "ntfy.sh/$K" "$T/curl" || fehl "Testnachricht ging nicht an den hinterlegten Kanal"
[ "$(grep -c wachhund.sh "$T/cron")" = 1 ] || fehl "Cron-Eintrag fehlt"
if grep -q "$K" "$T/aus"; then fehl "Kanalname steht im Log"; fi

lauf TOKEN= CHAT= NTFY_KANAL=neuer-kanal-0123456789 || fehl "neuer Kanal nicht angenommen"
grep -qx "NTFY_KANAL=neuer-kanal-0123456789" "$W/env" || fehl "neuer Kanal nicht eingetragen"

hinterlegen "123:abc_DEF-9" "-100200" ""
lauf "${LEER[@]}" || fehl "hinterlegtes Telegram nicht uebernommen"
grep -qx "TELEGRAM_BOT_TOKEN=123:abc_DEF-9" "$W/env" && grep -qx "TELEGRAM_CHAT_ID=-100200" "$W/env" || fehl "Telegram nicht behalten"
if grep -q "abc_DEF" "$T/aus"; then fehl "Token steht im Log"; fi

# Nur Telegram angegeben: Der hinterlegte ntfy-Kanal bleibt daneben bestehen.
hinterlegen "" "" "$K"
lauf TOKEN=9:neu CHAT=77 NTFY_KANAL= || fehl "Telegram neben hinterlegtem ntfy nicht angenommen"
grep -qx "NTFY_KANAL=$K" "$W/env" && grep -qx "TELEGRAM_BOT_TOKEN=9:neu" "$W/env" || fehl "ntfy-Kanal durch Telegram ersetzt"

# Umgekehrt: Ein neuer ntfy-Kanal laesst hinterlegtes Telegram bestehen.
hinterlegen "123:abc_DEF-9" "@kanal_name" ""
lauf TOKEN= CHAT= NTFY_KANAL="$K" || fehl "ntfy neben hinterlegtem Telegram nicht angenommen"
grep -qx "NTFY_KANAL=$K" "$W/env" && grep -qx "TELEGRAM_BOT_TOKEN=123:abc_DEF-9" "$W/env" && grep -qx "TELEGRAM_CHAT_ID=@kanal_name" "$W/env" || fehl "Telegram durch ntfy ersetzt"
# Halb angegeben zaehlt nicht: Token ohne Chat-ID laesst das hinterlegte Paar.
lauf TOKEN=9:neu CHAT= NTFY_KANAL= || fehl "halbes Telegram bricht ab"
grep -qx "TELEGRAM_BOT_TOKEN=123:abc_DEF-9" "$W/env" || fehl "Token und Chat-ID gemischt"

# Angriffe und Luecken: Abbruch, Datei unveraendert, kein Cron, nichts
# gesendet, nichts ausgefuehrt.
abgewiesen() {  # Name, dann Angaben (Standard: keine)
  local a=("${@:2}"); [ ${#a[@]} -gt 0 ] || a=("${LEER[@]}")
  cp "$W/env" "$T/vorher"
  if lauf "${a[@]}"; then fehl "angenommen: $1"; fi
  cmp -s "$W/env" "$T/vorher" || fehl "Datei geaendert: $1"
  for f in cron curl ausgefuehrt; do [ ! -e "$T/$f" ] || fehl "Nebenwirkung ($f): $1"; done
}
hinterlegen "" "" "\$(touch $T/ausgefuehrt)";        abgewiesen "Befehl im Kanal"
grep -q "Der hinterlegte ntfy-Kanal" "$T/aus" || fehl "Meldung nennt nicht den hinterlegten ntfy-Kanal"
hinterlegen "" "" "abcdefghijklmnop;touch $T/ausgefuehrt"; abgewiesen "Semikolon im Kanal"
hinterlegen "" "" "zu-kurz";                          abgewiesen "zu kurzer Kanal"
hinterlegen "" "" "$(printf 'x%.0s' $(seq 65))";      abgewiesen "zu langer Kanal"
hinterlegen "" "" "";                                 abgewiesen "leere Datei"
hinterlegen "1:a\$(touch $T/ausgefuehrt)" "1" "";     abgewiesen "Befehl im Token"
grep -q "Der hinterlegte Telegram-Kanal" "$T/aus" || fehl "Meldung nennt nicht das hinterlegte Telegram"
hinterlegen "1:abc" "1;touch $T/ausgefuehrt" "";      abgewiesen "Befehl in der Chat-ID"

# Dasselbe fuer angegebene Werte, und die Meldung nennt die richtige Stelle.
hinterlegen "" "" "$K"
abgewiesen "Befehl im angegebenen Kanal" TOKEN= CHAT= NTFY_KANAL="abcdefghijklmnop;touch $T/ausgefuehrt"
grep -q "Der angegebene ntfy-Kanal" "$T/aus" || fehl "Meldung nennt nicht den angegebenen ntfy-Kanal"
abgewiesen "Befehl in angegebener Chat-ID" TOKEN=9:neu CHAT="@x;touch $T/ausgefuehrt" NTFY_KANAL=
grep -q "Der angegebene Telegram-Kanal" "$T/aus" || fehl "Meldung nennt nicht das angegebene Telegram"

# Messdienst: gescheitert heisst rot, jeder der beiden Dienste mit eigenem Grund;
# danach wieder gruen. Ohne Fehlschlag bleibt alles still.
M=aequitas-quanten.service; MK=aequitas-quanten-konto.service
runde() { lauf "${LEER[@]}" TESTEN=false "$@" || { cat "$T/aus"; fehl "Lauf mit $*"; }; }
kam() { grep "ntfy.sh" "$T/curl" | grep -q "$1" || fehl "$2"; }
still() { if grep "ntfy.sh" "$T/curl" | grep -q "$1"; then fehl "$2"; fi; }
vergessen() { rm -f "$W"/state*; }
hinterlegen "" "" "$K"
vergessen
runde; still . "ohne Befund gemeldet"
runde ATTRAPPE_FAILED=$M
kam "Die letzte Messung ist gescheitert" "gescheiterte Messung nicht gemeldet"
still "IBM-Konto" "Konto ohne Grund gemeldet"
runde ATTRAPPE_FAILED=$M; still . "dieselbe Stoerung nach fuenf Minuten noch einmal gemeldet"
sed -i 's/^vorher_alarm=.*/vorher_alarm=1/' "$W/state-aequitas-quanten"
runde ATTRAPPE_FAILED=$M; kam "gescheitert" "nach sechs Stunden nicht erinnert"
# Der naechste Versuch laeuft: weder "kein Fehler mehr" noch ein neuer Zustand.
runde ATTRAPPE_ACTIVATING=$M; still . "Meldung, obwohl der Versuch noch laeuft"
grep -q "vorher_status=rot" "$W/state-aequitas-quanten" || fehl "Zustand waehrend des Versuchs nicht mehr rot"
# Waehrenddessen scheitert die Kontopruefung: Sie wird eigens gemeldet.
runde ATTRAPPE_ACTIVATING=$M ATTRAPPE_FAILED=$MK
kam "Das IBM-Konto traegt nicht mehr" "Ende des Kontos nicht gemeldet"
# systemd antwortet gar nicht oder nur zu den Timern: kein "kein Fehler mehr".
# Der Knoten wird trotzdem gemeldet, und der Lauf endet.
SECONDS=0
runde ATTRAPPE_HAENGT=1 ATTRAPPE_KNOTEN_ROT=1
kam "Knoten steht" "Knoten nicht gemeldet, weil systemd haengt"
still "Quantengeld" "Meldung, obwohl systemd nicht antwortet"
[ "$SECONDS" -lt 20 ] || fehl "der Wachhund wartet zu lange auf systemd ($SECONDS s)"
runde ATTRAPPE_STUMM=1; still "Quantengeld" "Meldung, obwohl systemd zum Dienst nichts sagt"
# Nach einem Neustart des Servers (nie gelaufen) oder reset-failed (Status 1)
# ist nichts bewiesen: keine Entwarnung.
for l in "success 0 0" "success 1 81234567" "exit-code 0 81234567"; do
  runde ATTRAPPE_LAUF="$l"; still "Quantengeld" "Entwarnung ohne geglueckten Lauf ($l)"
done
runde
kam "aequitas-quanten meldet keinen Fehler mehr" "Ende der Stoerung nicht gemeldet"
kam "aequitas-quanten-konto meldet keinen Fehler mehr" "Ende der Stoerung beim Konto nicht gemeldet"

# Messdienst und Knoten verdecken einander nicht (M1 der Pruefung von #897).
vergessen
runde ATTRAPPE_FAILED=$M
runde ATTRAPPE_FAILED=$M ATTRAPPE_KNOTEN_ROT=1
kam "Knoten steht" "Ausfall des Knotens verschluckt, weil der Messdienst schon rot war"
still "Quantengeld" "Messdienst noch einmal gemeldet"
runde ATTRAPPE_KNOTEN_ROT=1
kam "keinen Fehler mehr" "Ende der Stoerung des Messdienstes nicht gemeldet"
still "beide Knoten antworten" "Knoten als gruen gemeldet, obwohl er steht"
runde ATTRAPPE_ACTIVATING=$M; kam "beide Knoten antworten" "Knoten wieder da, aber nicht gemeldet: Messung laeuft"
runde ATTRAPPE_ACTIVATING=$M ATTRAPPE_KNOTEN_ROT=1; kam "Knoten steht" "zweiter Ausfall des Knotens verschluckt"

# Abgeschaltet: Ein alter Fehlschlag meldet nichts mehr.
vergessen
runde ATTRAPPE_FAILED=$M ATTRAPPE_TIMER_AUS=inactive; still . "abgeschalteter Messdienst gemeldet"
# Abgeschaltet nach einer Meldung: Entwarnung. Ein gescheiterter Timer ist keine.
runde ATTRAPPE_FAILED=$M
runde ATTRAPPE_TIMER_AUS=failed; still "keinen Fehler mehr" "gescheiterter Timer als Entwarnung gemeldet"
runde ATTRAPPE_FAILED=$M ATTRAPPE_TIMER_AUS=inactive; kam "keinen Fehler mehr" "Abschalten nicht gemeldet"
runde ATTRAPPE_TIMER_AUS=failed; kam "aequitas-quanten.timer ist gescheitert" "gescheiterter Timer nicht gemeldet"
vergessen

rm -f "$W/env"
if lauf "${LEER[@]}"; then fehl "ohne hinterlegte Datei angenommen"; fi
[ ! -e "$W/env" ] || fehl "Datei angelegt, obwohl kein Kanal da ist"
echo "ok: Wachhund behaelt den hinterlegten Kanal, weist kaputte ab, meldet den Messdienst"
