#!/usr/bin/env bash
# Umzug C1, NEUER Server: holt einen Strom DIREKT vom alten Server und gibt ihn
# an umzug-auspacken.sh. Aufruf durch umzug-transport.sh (GitHub-Runner):
#
#   ssh -A neu "C1=... MODUS=abbilder|probe|ernst EMPF=age1... bash -s" < deploy/umzug-holen.sh
#
# Warum direkt: Ueber den Runner lief der Strom einmal um die halbe Welt; am
# 24.12.2026 kamen in 70 Minuten hoechstens 3 GB an.
#
# Die Anmeldung beim alten Server macht der weitergereichte ssh-Agent des
# Runners: Hier liegt kein Schluessel, und auf dem alten Server kommt keiner
# dazu. Dessen Host-Schluessel hat der Runner geprueft und schickt ihn mit
# (/root/.umzug/known_hosts).
set -euo pipefail
umask 077
[[ "${C1:-}" =~ ^[0-9.]+$ ]] || { echo "C1 ist keine IPv4-Adresse" >&2; exit 1; }
[[ "${EMPF:-}" =~ ^age1[a-z0-9]{58}$ ]] || { echo "EMPF ist kein age-Empfaenger" >&2; exit 1; }
case "${MODUS:-}" in abbilder) QUELLE=packen ;; probe|ernst) QUELLE="$MODUS" ;; *) echo "MODUS muss abbilder, probe oder ernst sein" >&2; exit 1 ;; esac
for f in known_hosts packen.sh auspacken.sh; do [ -s "/root/.umzug/$f" ] || { echo "/root/.umzug/$f fehlt" >&2; exit 1; }; done
# Bricht der Lauf auf dem Runner ab, kann eine Uebertragung hier noch laufen.
exec 8>/root/.umzug/holen
flock -n 8 || { echo "hier laeuft noch eine Uebertragung -- abwarten" >&2; exit 1; }
# dd aendert nichts am Strom, es nennt am Ende Menge und Tempo.
ssh -o UserKnownHostsFile=/root/.umzug/known_hosts -o StrictHostKeyChecking=yes -o BatchMode=yes -o ConnectTimeout=20 -o ServerAliveInterval=30 \
    "root@$C1" "MODUS=$QUELLE EMPF=$EMPF bash -s" < /root/.umzug/packen.sh \
  | dd bs=1M iflag=fullblock \
  | MODUS="$MODUS" bash /root/.umzug/auspacken.sh
