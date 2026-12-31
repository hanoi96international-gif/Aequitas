#!/usr/bin/env bash
# Aequitas-Validator einrichten -- ein Befehl, zwei Fragen.
#
#   cd Aequitas/deploy/validator && bash einrichten.sh [0xDEINE-WALLET]
#
# Die App zeigt den Befehl unter "Knoten" schon mit deiner Wallet am Ende --
# dann fragt das Skript nur noch, ob die IP stimmt.
#
# Was das Skript tut (docs/VALIDATOR_EINRICHTEN.md):
#   1. prueft Docker, Compose, git und die Mindestausstattung (4 Kerne,
#      8 GB, 40 GB frei, dedizierte Kerne) -- ein zu schwacher Server wird abgelehnt,
#   2. fragt nach deiner Wallet-Adresse (die in der App registrierte) und
#      ermittelt die oeffentliche IP dieses Servers,
#   3. schreibt .env (nur fuer root lesbar) mit einem zufaelligen
#      Datenbank-Passwort,
#   4. baut und startet den Knoten; der Knoten erzeugt beim ersten Start
#      seinen EIGENEN Signier- und P2P-Schluessel, das Skript traegt beide
#      dauerhaft in .env ein und startet neu,
#   5. misst die Leistung,
#   6. meldet dem Netz "dieser Server moechte sich mit Wallet 0x... verbinden";
#      in der App erscheint die Anfrage, ein Tipp auf Bestaetigen -- fertig.
#
# Deine Wallet und ihr privater Schluessel bleiben bei dir, auf dem Server
# liegt nur ihre ADRESSE. Wer den Server knackt, bekommt nicht dein Geld.
#
# Erneut aufrufen ist sicher: eine vorhandene .env wird nicht ueberschrieben.
set -euo pipefail
cd "$(dirname "$0")"

rot() { printf '\n\033[31m%s\033[0m\n' "$*" >&2; }
gruen() { printf '\033[32m%s\033[0m\n' "$*"; }
schritt() { printf '\n\033[1m== %s\033[0m\n' "$*"; }
# Werte in .env lesen und setzen. Bis zum 07.11.2026 rief das Skript beide auf,
# ohne sie zu definieren (sie lagen nur in schluessel-eintragen.sh, einem
# eigenen Prozess): "fehlt" endete mit "command not found", "if ! fehlt"
# galt damit als "schon gebunden", und Schritt 6 wurde still uebersprungen --
# ein neuer Knoten wurde nie an seinen Menschen gebunden.
# scripts/test_einrichten_funktionen.py prueft, dass jede aufgerufene Funktion
# definiert ist.
fehlt() { ! grep -qE "^$1=.+" .env; }
setze() {
  local neu
  neu="$(mktemp .env.XXXXXX)"
  { grep -vE "^$1=" .env || true; printf '%s=%s\n' "$1" "$2"; } > "$neu"
  install -m 600 "$neu" .env
  rm -f "$neu"
}

schritt "1/6 Voraussetzungen"
command -v docker >/dev/null || { rot "Docker fehlt. Installieren: curl -fsSL https://get.docker.com | sh"; exit 1; }
docker compose version >/dev/null 2>&1 || { rot "Das Compose-Plugin fehlt (docker compose). Mit get.docker.com ist es dabei."; exit 1; }
command -v git >/dev/null || { rot "git fehlt: apt-get install -y git"; exit 1; }
command -v openssl >/dev/null || { rot "openssl fehlt: apt-get install -y openssl"; exit 1; }
command -v python3 >/dev/null || { rot "python3 fehlt: apt-get install -y python3"; exit 1; }
gruen "Docker, Compose, git: vorhanden"

# LEISTUNG (Beta-Stufe seit 22.11.2026, vorher 8 Kerne / 16 GB / 60 GB /
# 50.000 Signaturen): 4 dedizierte Kerne, 8 GB, 40 GB, 20.000 Signaturen je
# Sekunde -- dieselben Werte wie im Knoten (leistungsVorgabe, geprueft in
# leistungsnachweis_einrichten_test.go). Erhoeht wird nur nach Messung und mit
# drei Monaten Vorlauf. Ein zu schwacher Validator bremst alle -- er wird
# abgewiesen. Hier die Teile, die das Netz nicht messen kann (Kerne,
# Arbeitsspeicher, Platz); die Rechenleistung misst danach der Knoten selbst
# und zuletzt das Netz (Leistungsprobe bei der Anmeldung).
MIN_KERNE=4; MIN_RAM_MB=7500; MIN_PLATZ_GB=40
KERNE="$(nproc 2>/dev/null || echo 0)"
RAM_MB="$(awk '/MemTotal/ {print int($2/1024)}' /proc/meminfo 2>/dev/null || echo 0)"
PLATZ_GB="$(df -Pk . 2>/dev/null | awk 'NR==2 {print int($4/1048576)}' || echo 0)"
echo "  Server: $KERNE Kerne/cores, $((RAM_MB/1024)) GB RAM, $PLATZ_GB GB frei/free"
if { [ "$KERNE" -lt "$MIN_KERNE" ] || [ "$RAM_MB" -lt "$MIN_RAM_MB" ] || [ "$PLATZ_GB" -lt "$MIN_PLATZ_GB" ]; }; then
  rot "Dieser Server ist zu schwach fuer einen Validator -- abgelehnt.
This server is too weak for a validator -- rejected.
  Mindestens / at least: $MIN_KERNE Kerne/cores, 8 GB RAM, $MIN_PLATZ_GB GB freie SSD/free SSD.
  Hier / here:           $KERNE Kerne/cores, $((RAM_MB/1024)) GB RAM, $PLATZ_GB GB.
Einen groesseren Server nehmen und neu starten. / Use a bigger server and run again."
  exit 1
fi

# GETEILTE KERNE: Bei ueberbuchten VPS nimmt der Anbieter dem Server einen Teil
# der Rechenzeit fuer andere Kunden ("steal"). Dann faellt der Knoten unter
# Last zurueck und bremst alle. 30 s messen; ueber 5 % wird abgelehnt.
CPU1="$(head -1 /proc/stat)"
sleep 30
CPU2="$(head -1 /proc/stat)"
# Felder der cpu-Zeile: user nice system idle iowait irq softirq steal ($2..$9).
STEAL_PROMILLE="$(printf '%s\n%s\n' "$CPU1" "$CPU2" | awk 'NR==1 {for (i = 2; i <= 9; i++) a[i] = $i} NR==2 {g = 0; for (i = 2; i <= 9; i++) g += $i - a[i]; print (g > 0) ? int(1000 * ($9 - a[9]) / g) : 0}')"
echo "  Steal (geteilte Kerne): $((STEAL_PROMILLE / 10)).$((STEAL_PROMILLE % 10)) %"
if [ "$STEAL_PROMILLE" -gt 50 ]; then
  rot "Die Kerne dieses Servers sind stark geteilt (Steal ueber 5 %) -- abgelehnt.
This server's cores are heavily shared (steal above 5 %) -- rejected.
Einen Server mit dedizierten Kernen nehmen (z. B. \"VDS\", \"Root-Server\", \"dedicated vCPU\"). / Use dedicated cores."
  exit 1
fi

if [ -f .env ]; then
  gruen ".env gibt es schon -- sie bleibt, wie sie ist."
else
  schritt "2/6 Zwei Angaben"
  WALLET="${1:-}"
  [ -z "$WALLET" ] || [[ "$WALLET" =~ ^0x[0-9a-fA-F]{40}$ ]] || { echo "  Das ist keine Wallet-Adresse: $WALLET"; WALLET=""; }
  while ! [[ "$WALLET" =~ ^0x[0-9a-fA-F]{40}$ ]]; do
    read -r -p "Deine Wallet-Adresse aus der App / Your wallet address from the app (0x..., 42): " WALLET
    [[ "$WALLET" =~ ^0x[0-9a-fA-F]{40}$ ]] || echo "  Keine Adresse / Not an address: 0x + 40 Zeichen/characters (0-9, a-f)."
  done
  # deploy/knoten/einrichten.sh hat die IP schon bestaetigen lassen und gibt
  # sie mit (AEQUITAS_IP) -- nur eine gueltige IPv4 wird uebernommen.
  IP="${AEQUITAS_IP:-}"
  if [[ "$IP" =~ ^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
    echo "  IP (bestaetigt / confirmed): $IP"
  else
    IP="$(curl -4 -fsS -m 10 https://api.ipify.org 2>/dev/null || true)"
    if ! [[ "$IP" =~ ^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
      read -r -p "Oeffentliche IPv4 dieses Servers / Public IPv4 of this server: " IP
    fi
    read -r -p "Oeffentliche IP / Public IP: $IP -- stimmt das? / correct? [J/n, Y/n] " OK
    case "${OK:-j}" in n|N) read -r -p "Richtige IPv4 / Correct IPv4: " IP ;; esac
  fi
  [[ "$IP" =~ ^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$ ]] || { rot "Keine gueltige IPv4: $IP"; exit 1; }

  schritt "3/6 Konfiguration schreiben"
  umask 077
  sed -e "s|^POSTGRES_PASSWORD=.*|POSTGRES_PASSWORD=$(openssl rand -hex 24)|" \
      -e "s|^SELF_URL=.*|SELF_URL=http://$IP:8080|" \
      -e "s|^NODE_OPERATOR_WALLET=.*|NODE_OPERATOR_WALLET=$WALLET|" \
      .env.example > .env
  chmod 600 .env
  gruen ".env geschrieben (nur fuer root lesbar)"
fi

# Produzentenliste (Pflicht seit dem Audit 2026-10-21, H1): ohne sie startet
# der Knoten nicht. Ist sie leer, von PRIMARY_NODE_URL abschreiben und zur
# Bestaetigung anzeigen -- der Abruf laeuft ueber http, also die Liste mit
# einer zweiten Quelle (Webseite, Betreiber) vergleichen.
if ! grep -qE '^AUTHORIZED_VALIDATORS=0x' .env; then
  QUELLE="$(grep -E '^PRIMARY_NODE_URL=' .env | cut -d= -f2-)"
  STATUS="$(curl -fsS -m 15 "$QUELLE/api/status" 2>/dev/null || true)"
  LISTE="$(printf '%s' "$STATUS" | python3 -c 'import json,sys; d=json.load(sys.stdin); print(",".join(d.get("produzenten") or []))' 2>/dev/null || true)"
  HASH="$(printf '%s' "$STATUS" | python3 -c 'import json,sys; print(json.load(sys.stdin).get("validator_liste_hash") or "")' 2>/dev/null || true)"
  if [ -z "$LISTE" ] || [ -z "$HASH" ]; then
    rot "Produzentenliste von $QUELLE nicht lesbar. AUTHORIZED_VALIDATORS und AUTHORIZED_VALIDATORS_HASH von Hand in .env eintragen."
    exit 1
  fi
  echo "  Produzenten laut $QUELLE: $LISTE"
  echo "  Hash: $HASH"
  read -r -p "Stimmt das mit der Angabe des Netzes ueberein? / Does this match the network's published list? [j/N, y/N] " OK
  case "${OK:-n}" in j|J|y|Y) ;; *) rot "Abgebrochen -- Liste von Hand pruefen und eintragen."; exit 1 ;; esac
  sed -i -e "s|^AUTHORIZED_VALIDATORS=.*|AUTHORIZED_VALIDATORS=$LISTE|" \
         -e "s|^AUTHORIZED_VALIDATORS_HASH=.*|AUTHORIZED_VALIDATORS_HASH=$HASH|" .env
  gruen "Produzentenliste eingetragen"
fi

schritt "4/6 Bauen und starten (dauert beim ersten Mal etwa 10 Minuten)"
# Ein alter Ordner baut einen alten Knoten; der bliebe am naechsten Stichtag
# des Quantengelds stehen (Einzelheiten: stichtag-pruefen.sh).
bash ./stichtag-pruefen.sh "${AEQUITAS_NETZ:-https://aequitas.digital}"
GIT_COMMIT="$(git rev-parse --short=7 HEAD 2>/dev/null || echo unknown)" docker compose build

# Eigene Schluessel des Knotens dauerhaft machen, VOR dem ersten Start: ohne
# sie bekaeme der Knoten bei jedem Neustart eine neue Identitaet. Erzeugt
# werden sie von `aequitasd schluessel` direkt in die .env -- nie ins Log.
bash ./schluessel-eintragen.sh .env
GIT_COMMIT="$(git rev-parse --short=7 HEAD 2>/dev/null || echo unknown)" docker compose up -d

schritt "5/6 Pruefen"
ADDR=""
for i in $(seq 1 60); do
  S="$(curl -fsS -m 5 http://127.0.0.1:8080/api/status 2>/dev/null || true)"
  ADDR="$(printf '%s' "$S" | grep -oE '"validator_address": ?"0x[0-9a-fA-F]{40}"' | grep -oE '0x[0-9a-fA-F]{40}' || true)"
  [ -n "$ADDR" ] && break
  sleep 5
done
[ -n "$ADDR" ] || { rot "Der Knoten antwortet nicht. Log ansehen: docker compose logs -f node"; exit 1; }
ADDR="$(printf '%s' "$ADDR" | tr 'A-F' 'a-f')"
gruen "Der Knoten laeuft. Signieradresse / signing address: $ADDR"

# Eigene Messung des Knotens (leistungsnachweis.go): Signaturen je Sekunde und
# Datenbank-Commit. Faellt sie durch, braucht die App gar nicht erst zu
# unterschreiben -- das Netz wuerde die Anmeldung ohnehin abweisen.
# Gemessen wird beim Start und, solange es nicht reicht, alle zehn Minuten
# erneut (der Bestwert zaehlt) -- ein Knoten, der gerade aufholt, bekommt so
# eine zweite Gelegenheit. Hoechstens 12 Minuten warten.
leistung() { curl -fsS -m 10 http://127.0.0.1:8080/api/health/combined 2>/dev/null | python3 -c '
import json,sys
l=json.load(sys.stdin).get("leistungsnachweis") or {}
b=l.get("bester") or {}
print("ja" if l.get("leiterfaehig") else "nein", int(b.get("signaturen_pro_sek") or 0), l.get("grund",""))' 2>/dev/null || echo "nein 0 keine Antwort"; }
ERG="$(leistung)"
for i in $(seq 1 72); do
  case "$ERG" in ja*) break ;; esac
  [ "$i" = 1 ] && echo "  Leistung wird gemessen ... / measuring performance ..."
  sleep 10
  ERG="$(leistung)"
done
SIGS="$(printf '%s' "$ERG" | cut -d' ' -f2)"; GRUND="$(printf '%s' "$ERG" | cut -d' ' -f3-)"
if [ "${ERG%% *}" != "ja" ]; then
  docker compose stop node >/dev/null 2>&1 || true
  rot "Leistung nicht ausreichend -- als Validator abgelehnt. Der Knoten wurde angehalten.
Performance not sufficient -- rejected as a validator. The node was stopped.
  Messung / measured: $SIGS Signaturen/s -- $GRUND
  Gebraucht / required: mindestens 20000 Signaturen/s, Datenbank-Commit hoechstens 5 ms, 4 Kerne.
Einen schnelleren Server nehmen (aktuelle CPU-Generation, NVMe-SSD). / Use a faster server (current CPU generation, NVMe SSD)."
  exit 1
fi
gruen "Leistung / performance: $SIGS Signaturen/s -- ausreichend / sufficient"

schritt "6/6 Mit deiner Wallet verbinden / Bind to your wallet"
# Ohne diese Bindung nimmt das Netz den Knoten nicht an (handlePeerRegister):
# die Wallet des Menschen muss diese Signieradresse ermaechtigen. Die Wallet
# liegt in der App, nicht hier -- also meldet das Skript eine Anfrage beim
# Netz an, die App zeigt sie von selbst, unterschreibt auf einen Tipp und
# reicht die Bindung bei $NETZ ein, und das Skript holt sie dort ab
# (GET /api/validator-binding). Nichts davon ist geheim.
NETZ="${AEQUITAS_NETZ:-https://aequitas.digital}"
WALLET_ENV="$(grep -E '^NODE_OPERATOR_WALLET=' .env | cut -d= -f2- | tr 'A-F' 'a-f')"
if ! fehlt NODE_OPERATOR_BINDING_SIGNATURE; then
  gruen "Bindung ist schon eingetragen / already bound."
else
  # Anfrage ans Netz: die App mit dieser Wallet zeigt sie von selbst an
  # (keeper/bindungsanfrage.go). Kein QR-Code, kein Link. Mit dem Nachweis
  # fuer das Validator-Register auf der Kette (bindung_zeit,
  # bindung_signatur_knoten): mit derselben Bestaetigung traegt die App den
  # Knoten auch dort ein. Der Nachweis gilt nur Minuten -- er wird bei jedem
  # Melden frisch vom Knoten geholt, und die Warteschleife unten meldet alle
  # 3 Minuten neu.
  anfragen() {
    local p j
    p="$(curl -fsS -m 10 "http://127.0.0.1:8080/api/validator-selfproof?wallet=$WALLET_ENV" 2>/dev/null || true)"
    j="$(printf '%s' "$p" | python3 -c '
import json, re, sys
adr, wallet = sys.argv[1], sys.argv[2]
try:
    p = json.load(sys.stdin)
except Exception:
    sys.exit(1)
beweis = str(p.get("signing_key_signature") or "")
if str(p.get("signing_address") or "").lower() != adr or not re.fullmatch(r"0x[0-9a-f]{130}", beweis):
    sys.exit(1)
out = {"signing_address": adr, "wallet": wallet, "beweis": beweis}
z, s = p.get("bindung_zeit"), str(p.get("bindung_signatur_knoten") or "")
if isinstance(z, int) and z > 0 and re.fullmatch(r"0x[0-9a-f]{130}", s):
    out["bindung_zeit"], out["bindung_signatur_knoten"] = z, s
print(json.dumps(out))
' "$ADDR" "$WALLET_ENV")" || return 1
    curl -fsS -m 10 -H 'Content-Type: application/json' -d "$j" "$NETZ/api/bindungsanfrage" >/dev/null 2>&1
  }
  P="$(curl -fsS -m 10 "http://127.0.0.1:8080/api/validator-selfproof?wallet=$WALLET_ENV" 2>/dev/null || true)"
  printf '%s' "$P" | grep -qE '"signing_key_signature": ?"0x[0-9a-f]{130}"' \
    || { rot "Der Knoten liefert keinen Schluesselnachweis. Log: docker compose logs node"; exit 1; }
  GEMELDET=""
  for i in $(seq 1 12); do anfragen && { GEMELDET=1; break; }; sleep 5; done
  [ -n "$GEMELDET" ] || { rot "Das Netz ($NETZ) nimmt die Anfrage nicht an. Ist die Wallet $WALLET_ENV in der App registriert?
The network does not accept the request. Is wallet $WALLET_ENV registered in the app?"; exit 1; }
  # Kontrollzahl wie beim Bluetooth-Koppeln: dieselbe Rechnung wie in der
  # App (lib/knotenBindung.ts, kontrollzahl): SHA-256 der Signieradresse,
  # erste 4 Byte, modulo 1.000.000, sechsstellig.
  ZAHL="$(python3 -c "import hashlib,sys;n=int.from_bytes(hashlib.sha256(sys.argv[1].encode()).digest()[:4],'big')%1000000;s='%06d'%n;print(s[:3]+' '+s[3:])" "$ADDR")"
  cat <<TEXT

  Jetzt die Aequitas-App oeffnen -> "Knoten".
  Dort erscheint: "Dein Server moechte sich mit dir verbinden"
  mit dieser Kontrollzahl:

        $ZAHL

  Nur wenn die Zahl in der App GENAU so lautet, auf "Bestaetigen" tippen.
  Kostet nichts, bewegt kein Geld.

  Now open the Aequitas app -> "Node". A request appears with the number
  above. Only if it matches exactly, tap "Confirm". Free, moves no money.

TEXT
  echo "  Warte auf die Bestaetigung in der App (hoechstens 15 Minuten) ..."
  echo "  Waiting for the confirmation in the app (at most 15 minutes) ..."
  SIG=""
  for i in $(seq 1 180); do
    B="$(curl -fsS -m 10 "$NETZ/api/validator-binding?signing_address=$ADDR" 2>/dev/null || true)"
    W="$(printf '%s' "$B" | grep -oE '"human_wallet": ?"0x[0-9a-f]{40}"' | grep -oE '0x[0-9a-f]{40}' || true)"
    SIG="$(printf '%s' "$B" | grep -oE '"human_signature": ?"0x[0-9a-fA-F]{130}"' | grep -oE '0x[0-9a-fA-F]{130}' || true)"
    if [ -n "$SIG" ] && [ "$W" = "$WALLET_ENV" ]; then break; fi
    SIG=""
    # Alle 3 Minuten mit frischem Kettennachweis neu melden (die Annahme
    # nimmt die Kettenbindung nur bis 10 Minuten nach dessen Zeitpunkt).
    if [ $((i % 36)) = 0 ]; then anfragen || true; fi
    sleep 5
  done
  if [ -z "$SIG" ]; then
    rot "Keine Bestaetigung aus der App angekommen. Einfach noch einmal starten: bash einrichten.sh $WALLET_ENV
No confirmation from the app yet. Just run it again: bash einrichten.sh"
    exit 1
  fi
  setze NODE_OPERATOR_BINDING_SIGNATURE "$SIG"
  unset SIG B
  gruen "Verbunden / bound. Neustart mit Bindung ..."
  docker compose up -d node
fi

# Letzte Pruefung, und die einzige, die der Knoten nicht beeinflussen kann:
# das Netz misst ihn selbst (Leistungsprobe bei der Anmeldung,
# kandidatenprobe.go). Nicht bestanden = abgewiesen.
echo "  Das Netz misst jetzt die Leistung dieses Servers ... / The network is now measuring this server ..."
PROBE=""; STATUS=""
for i in $(seq 1 150); do
  PROBE="$(curl -fsS -m 10 "$NETZ/api/kandidatenprobe?signing_address=$ADDR" 2>/dev/null || true)"
  STATUS="$(printf '%s' "$PROBE" | grep -oE '"status": ?"[a-z_]+"' | head -1 | cut -d'"' -f4 || true)"
  case "$STATUS" in bestanden|nicht_bestanden) break ;; esac
  sleep 10
done
PGRUND="$(printf '%s' "$PROBE" | grep -oE '"grund": ?"[^"]*"' | head -1 | cut -d'"' -f4 || true)"
case "$STATUS" in
  bestanden) gruen "Leistungsprobe des Netzes bestanden / network performance probe passed ($PGRUND)" ;;
  nicht_bestanden)
    docker compose stop node >/dev/null 2>&1 || true
    rot "Leistungsprobe des Netzes NICHT bestanden -- als Validator abgelehnt. Der Knoten wurde angehalten.
Network performance probe FAILED -- rejected as a validator. The node was stopped.
  Grund / reason: $PGRUND
Einen schnelleren Server nehmen, oder Port 8080 beim Anbieter oeffnen, falls \"nicht erreichbar\".
Use a faster server, or open port 8080 at your provider if it says \"nicht erreichbar\"."
    exit 1 ;;
  *) rot "Noch kein Ergebnis der Leistungsprobe / no probe result yet ($STATUS). Spaeter pruefen / check later:
    curl -s \"$NETZ/api/kandidatenprobe?signing_address=$ADDR\"" ;;
esac

gruen "Fertig. Der Knoten holt jetzt das Netz ein / Done. The node is catching up."
cat <<TEXT

Deine Signieradresse / Your signing address (oeffentlich / public):

    $ADDR

Letzter Schritt: AUFNAHME als Blockproduzent.
Solange das Netz nicht jeden Wert eines Blocks selbst nachrechnet, nimmt der
Betreiber neue Blockproduzenten von Hand auf. Schick ihm die Signieradresse
(Telegram-Gruppe auf aequitas.digital). Bis dahin laeuft dein Knoten als
vollwertiger Beobachter mit und prueft jeden Block selbst nach.

Last step: ADMISSION as a block producer. Send the signing address to the
operator (Telegram group on aequitas.digital). Until then your node runs as
a full observer and checks every block itself.

Nuetzlich / Useful:
    docker compose logs -f node      Log (Strg/Ctrl+C beendet nur die Anzeige)
    curl -s localhost:8080/api/wache Selbstpruefung / self-check (200 = ok)
TEXT
