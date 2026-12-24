#!/usr/bin/env bash
# Umzug C1, auf dem GitHub-Runner: Daten vom alten auf den neuen Server, ein
# verschluesselter Strom (umzug-packen.sh | umzug-auspacken.sh). Laeuft ueber
# .github/workflows/c1-umzug.yml. MODUS=probe|ernst, C1, NEU aus der Umgebung;
# die Host-Schluessel sind dort schon geprueft. dd aendert nichts am Strom, es
# nennt am Ende Menge und Tempo.
set -euo pipefail
case "${MODUS:-}" in probe|ernst) ;; *) echo "::error::MODUS muss probe oder ernst sein"; exit 1 ;; esac
S="ssh -o StrictHostKeyChecking=yes -o BatchMode=yes -o ServerAliveInterval=30"
EMPF="$($S "root@$NEU" "MODUS=schluessel bash -s" < deploy/umzug-auspacken.sh | tail -1)"
[[ "$EMPF" =~ ^age1[a-z0-9]{58}$ ]] || { echo "::error::neuer Server lieferte keinen age-Schluessel"; exit 1; }
echo "Empfaenger (oeffentlich): ${EMPF:0:12}..."
# Das Skript wird zuerst auf die Box kopiert, weil stdin den Datenstrom traegt.
$S "root@$NEU" 'mkdir -p /root/.umzug && cat > /root/.umzug/auspacken.sh' < deploy/umzug-auspacken.sh
$S "root@$C1" "MODUS=$MODUS EMPF=$EMPF bash -s" < deploy/umzug-packen.sh \
  | dd bs=1M iflag=fullblock \
  | $S "root@$NEU" "MODUS=$MODUS bash /root/.umzug/auspacken.sh"
