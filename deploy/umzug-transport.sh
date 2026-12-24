#!/usr/bin/env bash
# Umzug C1, auf dem GitHub-Runner: laesst den neuen Server einen
# verschluesselten Strom direkt vom alten holen (deploy/umzug-holen.sh).
# Laeuft ueber .github/workflows/c1-umzug.yml. Aus der Umgebung: C1, NEU und
#   MODUS=abbilder     die Images (umzug-abbilder.sh)
#   MODUS=probe|ernst  die Daten (umzug-packen.sh)
# Die Host-Schluessel sind dort schon geprueft.
set -euo pipefail
case "${MODUS:-}" in
  abbilder) PACKEN=deploy/umzug-abbilder.sh ;;
  probe|ernst) PACKEN=deploy/umzug-packen.sh ;;
  *) echo "::error::MODUS muss abbilder, probe oder ernst sein"; exit 1 ;;
esac
S="ssh -o StrictHostKeyChecking=yes -o BatchMode=yes -o ServerAliveInterval=30"
EMPF="$($S "root@$NEU" "MODUS=schluessel bash -s" < deploy/umzug-auspacken.sh | tail -1)"
[[ "$EMPF" =~ ^age1[a-z0-9]{58}$ ]] || { echo "::error::neuer Server lieferte keinen age-Schluessel"; exit 1; }
echo "Empfaenger (oeffentlich): ${EMPF:0:12}..."
$S "root@$NEU" 'cat > /root/.umzug/auspacken.sh' < deploy/umzug-auspacken.sh
$S "root@$NEU" 'cat > /root/.umzug/packen.sh' < "$PACKEN"
awk -v h="$C1" '$1 == h' ~/.ssh/known_hosts | $S "root@$NEU" 'cat > /root/.umzug/known_hosts'
# Der Agent haelt den Schluessel nur fuer diese eine Verbindung.
AGENT="$(ssh-agent -s)"
eval "$AGENT" >/dev/null
trap 'ssh-agent -k >/dev/null 2>&1 || true' EXIT
ssh-add -q ~/.ssh/id_ed25519
$S -A "root@$NEU" "C1=$C1 MODUS=$MODUS EMPF=$EMPF bash -s" < deploy/umzug-holen.sh
