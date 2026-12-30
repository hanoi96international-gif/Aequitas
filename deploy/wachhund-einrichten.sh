#!/usr/bin/env bash
# Wachhund auf einer Box einrichten: /api/wache lokal und beim Partner sowie
# den Messdienst fuer Quantengeld alle 5 min, Meldung ueber Telegram und/oder ntfy. Laeuft ueber
# .github/workflows/wachhund-telegram-installieren.yml; TOKEN, CHAT,
# NTFY_KANAL, PARTNER, BOXNAME und TESTEN kommen als export-Zeilen vor dem
# Skript ueber stdin (nie auf der Befehlszeile, die ps zeigt).
#
# Kommt ein Kanal nicht mit, gilt der schon hinterlegte (/root/wachhund/env,
# zieht beim Umzug von C1 mit): ntfy und Telegram (Token und Chat-ID zusammen)
# je fuer sich, ein neuer Kanal loescht den anderen also nicht. Ist danach
# keiner da oder passt eine Form nicht: Abbruch, nichts geaendert. Namen und
# Token stehen nie im Log.
set -euo pipefail
NTFY_KANAL="${NTFY_KANAL:-}"; TOKEN="${TOKEN:-}"; CHAT="${CHAT:-}"
alt() { sed -n "s/^$1=//p" /root/wachhund/env 2>/dev/null | sed -n 1p; }
N_WOHER=angegebene; T_WOHER=angegebene
if [ -z "$NTFY_KANAL" ]; then
  N_WOHER=hinterlegte; NTFY_KANAL="$(alt NTFY_KANAL || true)"
fi
if [ -z "$TOKEN" ] || [ -z "$CHAT" ]; then
  T_WOHER=hinterlegte
  TOKEN="$(alt TELEGRAM_BOT_TOKEN || true)"
  CHAT="$(alt TELEGRAM_CHAT_ID || true)"
fi
# wachhund.sh liest die Datei als Shell: nur Zeichen, die dort nichts ausloesen.
[[ "$NTFY_KANAL" =~ ^([A-Za-z0-9_-]{16,64})?$ ]] || {
  echo "FEHLER: Der $N_WOHER ntfy-Kanal hat nicht die erwartete Form -- nichts geaendert"; exit 1; }
[[ "$TOKEN" =~ ^([0-9]{1,20}:[A-Za-z0-9_-]{1,100})?$ && "$CHAT" =~ ^(-?[0-9]{1,20}|@[A-Za-z0-9_]{1,64})?$ ]] || {
  echo "FEHLER: Der $T_WOHER Telegram-Kanal (Token, Chat-ID) hat nicht die erwartete Form -- nichts geaendert"; exit 1; }
if [ -z "$NTFY_KANAL" ] && { [ -z "$TOKEN" ] || [ -z "$CHAT" ]; }; then
  echo "FEHLER: kein Kanal angegeben und keiner hinterlegt -- nichts geaendert"; exit 1
fi
[ -z "$NTFY_KANAL" ] || echo "ntfy: der $N_WOHER Kanal gilt (Name wird nicht gezeigt)"
[ -z "$TOKEN" ] || [ -z "$CHAT" ] || echo "Telegram: der $T_WOHER Kanal gilt"
mkdir -p /root/wachhund
umask 077
printf 'TELEGRAM_BOT_TOKEN=%s\nTELEGRAM_CHAT_ID=%s\nNTFY_KANAL=%s\nPARTNER=%s\nBOXNAME=%s\n' "$TOKEN" "$CHAT" "$NTFY_KANAL" "$PARTNER" "$BOXNAME" > /root/wachhund/env
chmod 600 /root/wachhund/env
cat > /root/wachhund/wachhund.sh <<'SKRIPT'
#!/bin/bash
# Wachhund: /api/wache lokal + Partner, Messdienst -> Telegram und/oder ntfy bei Umschlag, alle 6 h bei Rot, einmal bei Gruen.
set -u
TELEGRAM_BOT_TOKEN=""; TELEGRAM_CHAT_ID=""; NTFY_KANAL=""
. /root/wachhund/env
STATE=/root/wachhund/state
LOG=/root/wachhund/wachhund.log
jetzt=$(date +%s)
rot=""
pruefe() { # name url
  local body code
  body=$(curl -s --max-time 20 -w '\n%{http_code}' "$2" 2>/dev/null || true)
  code=$(printf '%s' "$body" | tail -n1)
  body=$(printf '%s' "$body" | sed '$d')
  if [ "$code" = "200" ]; then return 0; fi
  if [ "$code" = "503" ]; then
    local befunde
    befunde=$(printf '%s' "$body" | python3 -c "import sys,json; d=json.load(sys.stdin); print(' | '.join(d.get('befunde') or []))" 2>/dev/null || echo "(unlesbar)")
    rot="${rot}${1}: ${befunde}"$'\n'
  else
    rot="${rot}${1}: keine Antwort (HTTP ${code:-0})"$'\n'
  fi
}
pruefe "$BOXNAME" "http://127.0.0.1:8080/api/wache"
# Ohne Partner (nur ein Knoten) gibt es nichts zu fragen.
if [ -n "${PARTNER:-}" ]; then pruefe "partner $PARTNER" "http://$PARTNER:8080/api/wache"; fi
senden() {
  if [ -n "$TELEGRAM_BOT_TOKEN" ] && [ -n "$TELEGRAM_CHAT_ID" ]; then
    curl -s --max-time 20 -X POST "https://api.telegram.org/bot${TELEGRAM_BOT_TOKEN}/sendMessage" \
      --data-urlencode "chat_id=${TELEGRAM_CHAT_ID}" --data-urlencode "text=$1" >/dev/null 2>&1 || true
  fi
  if [ -n "$NTFY_KANAL" ]; then
    curl -s --max-time 20 -H "Title: Aequitas" -H "Priority: high" \
      --data-binary "$1" "https://ntfy.sh/${NTFY_KANAL}" >/dev/null 2>&1 || true
  fi
}
# Meldet den Umschlag eines Zustands, bei Rot alle 6 h erneut. Jede Quelle hat
# ihre eigene Zustandsdatei: Sonst ginge ein Ausfall des Knotens unter, waehrend
# der Messdienst schon rot ist.
melden() { # zustandsdatei befund text-bei-gruen
  local vorher_status=gruen vorher_alarm=0
  if [ -f "$1" ]; then . "$1"; fi
  if [ -n "$2" ]; then
    if [ "$vorher_status" != "rot" ] || [ $((jetzt - vorher_alarm)) -ge 21600 ]; then
      senden "🔴 Aequitas ($BOXNAME): $2"
      vorher_alarm=$jetzt
      echo "$(date -Is) ROT gemeldet: $(printf '%s' "$2" | tr '\n' ' ')" >> "$LOG"
    fi
    printf 'vorher_status=rot\nvorher_alarm=%s\n' "$vorher_alarm" > "$1"
  else
    if [ "$vorher_status" = "rot" ]; then
      senden "🟢 Aequitas ($BOXNAME): $3"
      echo "$(date -Is) wieder GRUEN: $3" >> "$LOG"
    fi
    printf 'vorher_status=gruen\nvorher_alarm=%s\n' "$vorher_alarm" > "$1"
  fi
}
melden "$STATE" "${rot%$'\n'}" "wieder gruen -- beide Knoten antworten, Tor zu, Coordinatoren da."

# Messdienst fuer Quantengeld (quanten-einrichten.sh --automatisch), erst nach
# der Meldung ueber den Knoten: Haengt systemd, verzoegert es sie nicht.
# Scheitert er, wartet jemand vergeblich auf einen Token; scheitert die
# Kontopruefung, geht der IBM-Zugang zu Ende. Entwarnt wird erst, wenn der Dienst
# wirklich durchgelaufen ist, oder wenn sein Timer aus ist (nie eingerichtet oder
# abgeschaltet). Sonst bleibt der Zustand, wie er ist: systemd antwortet nicht, der
# Dienst laeuft gerade oder wartet auf den naechsten Versuch (activating), oder er
# lief seit dem Neustart des Servers noch nicht.
messdienst() { # dienst text
  local befund="" lauf
  case "$(timeout 5 systemctl is-active "$1.timer" 2>/dev/null)" in
    active)
      case "$(timeout 5 systemctl is-active "$1.service" 2>/dev/null)" in
        failed) befund="Quantengeld: $2 (journalctl -u $1)" ;;
        inactive)
          lauf="$(timeout 5 systemctl show "$1.service" -p Result -p ExecMainStatus -p ExecMainExitTimestampMonotonic 2>/dev/null)"
          grep -qx 'Result=success' <<<"$lauf" && grep -qx 'ExecMainStatus=0' <<<"$lauf" \
            && grep -qx 'ExecMainExitTimestampMonotonic=[1-9][0-9]*' <<<"$lauf" || return 0 ;;
        *) return 0 ;;
      esac ;;
    failed) befund="Quantengeld: Der Timer $1.timer ist gescheitert, es laeuft nichts mehr (journalctl -u $1.timer)" ;;
    inactive) ;;
    *) return 0 ;;
  esac
  melden "$STATE-$1" "$befund" "Quantengeld: $1 meldet keinen Fehler mehr (geglueckt, niemand wartet mehr, oder abgeschaltet)."
}
messdienst aequitas-quanten "Die letzte Messung ist gescheitert"
messdienst aequitas-quanten-konto "Das IBM-Konto traegt nicht mehr: Schluessel, Rechenzeit oder Zugang"
SKRIPT
chmod 700 /root/wachhund/wachhund.sh
# Cron-Eintrag (idempotent).
command -v crontab >/dev/null || { echo "FEHLER: kein cron auf dieser Box (apt-get install cron)"; exit 1; }
# Auf einer frischen Box gibt es noch keine Crontab: crontab -l und grep -v
# scheitern dann beide, und mit pipefail endete das Skript hier stumm
# (neuer C1, 26.09.2026). Das "|| true" gehoert zur Vorliste, nicht zum Eintrag.
{ crontab -l 2>/dev/null | grep -v '/root/wachhund/wachhund.sh' || true; echo '*/5 * * * * /root/wachhund/wachhund.sh >/dev/null 2>&1'; } | crontab -
echo "Cron: $(crontab -l | grep -c wachhund) Eintrag, Skript $(stat -c %a /root/wachhund/wachhund.sh), Env $(stat -c %a /root/wachhund/env)"
# Einmal jetzt laufen lassen (setzt den Zustand).
/root/wachhund/wachhund.sh
echo "Zustand: $(cat /root/wachhund/state | tr '\n' ' ')"
if [ "$TESTEN" = "true" ]; then
  TEXT="✅ Aequitas Wachhund auf ${BOXNAME} eingerichtet -- prueft alle 5 Minuten /api/wache hier und beim Partner."
  if [ -n "$TOKEN" ] && [ -n "$CHAT" ]; then
    curl -s --max-time 20 -X POST "https://api.telegram.org/bot${TOKEN}/sendMessage" \
      --data-urlencode "chat_id=${CHAT}" --data-urlencode "text=${TEXT}" \
      | grep -q '"ok":true' && echo "Telegram: Testnachricht angekommen" || { echo "FEHLER: Telegram hat die Testnachricht nicht angenommen (Token/Chat-ID pruefen)"; exit 1; }
  fi
  if [ -n "$NTFY_KANAL" ]; then
    # ntfy antwortet mit dem gespeicherten Ereignis, darin "id". Ohne
    # "id" ist nichts angekommen -- auch wenn curl selbst 0 liefert.
    curl -s --max-time 20 -H "Title: Aequitas" --data-binary "$TEXT" "https://ntfy.sh/${NTFY_KANAL}" \
      | grep -q '"id"' && echo "ntfy: Testnachricht angekommen" || { echo "FEHLER: ntfy.sh hat die Testnachricht nicht angenommen"; exit 1; }
  fi
fi
