#!/usr/bin/env bash
# Prueft deploy/umzug-transport.sh und umzug-holen.sh mit echtem sshd: drei
# Netze wie in echt (Runner - neuer Server - alter Server), der Runner hat
# keinen Weg zum alten. Packen und Auspacken sind hier kleine Attrappen, ihre
# echten Fassungen pruefen test_umzug_c1.sh und test_umzug_starten.sh.
# Nur als root und nur auf einer Maschine ohne /root/.umzug und ohne SSH-Schluessel (CI).
set -euo pipefail
[ "$(id -u)" = 0 ] || { echo "nur als root"; exit 1; }
for p in /root/.umzug /root/.ssh/id_ed25519 /root/.ssh/known_hosts; do [ ! -e "$p" ] || { echo "$p gibt es schon -- nicht hier"; exit 1; }; done
cd "$(dirname "$0")/.."
export HOME=/root
fehl() { echo "FEHLER: $*"; [ ! -s "$T/log" ] || tail -20 "$T/log"; exit 1; }
schritt() { echo "== $(date -u +%H:%M:%S) $*"; }
T="$(mktemp -d)"; chmod 755 "$T"
ALT=10.77.2.2; NEU=10.77.1.2
raus() {
  for f in "$T"/*.pid; do [ -s "$f" ] && kill "$(cat "$f")" 2>/dev/null; done
  ip netns del uz-neu 2>/dev/null; ip netns del uz-alt 2>/dev/null; ip link del uz-a 2>/dev/null
  rm -rf "$T" /root/.umzug /root/.ssh/id_ed25519 /root/.ssh/id_ed25519.pub /root/.ssh/known_hosts
}
trap 'raus || true' EXIT
[ -x /usr/sbin/sshd ] || { apt-get update -qq >/dev/null; DEBIAN_FRONTEND=noninteractive apt-get install -y -qq openssh-server >/dev/null; }

schritt "Netze und zwei Server"
ip netns add uz-neu; ip netns add uz-alt
ip link add uz-a type veth peer name uz-b netns uz-neu
ip -n uz-neu link add uz-c type veth peer name uz-d netns uz-alt
ip addr add 10.77.1.1/30 dev uz-a; ip link set uz-a up
ip -n uz-neu addr add "$NEU/30" dev uz-b; ip -n uz-neu link set uz-b up; ip -n uz-neu link set lo up
ip -n uz-neu addr add 10.77.2.1/30 dev uz-c; ip -n uz-neu link set uz-c up
ip -n uz-alt addr add "$ALT/30" dev uz-d; ip -n uz-alt link set uz-d up; ip -n uz-alt link set lo up
mkdir -p /run/sshd /root/.ssh; chmod 700 /root/.ssh
ssh-keygen -q -t ed25519 -N "" -f /root/.ssh/id_ed25519
cp /root/.ssh/id_ed25519.pub "$T/erlaubt"
for s in neu alt; do
  ssh-keygen -q -t ed25519 -N "" -f "$T/host-$s"
  printf '%s\n' "HostKey $T/host-$s" "PidFile $T/$s.pid" "AuthorizedKeysFile $T/erlaubt" "StrictModes no" "PasswordAuthentication no" \
    "PermitRootLogin prohibit-password" "UsePAM no" "SetEnv SERVER=$s" > "$T/sshd-$s"
  ip netns exec "uz-$s" /usr/sbin/sshd -f "$T/sshd-$s" -E "$T/sshd-$s.log"
done
echo "$ALT $(cut -d' ' -f1,2 "$T/host-alt.pub")" > /root/.ssh/known_hosts
echo "$NEU $(cut -d' ' -f1,2 "$T/host-neu.pub")" >> /root/.ssh/known_hosts
cp /root/.ssh/known_hosts "$T/kh"
timeout 3 bash -c "</dev/tcp/$ALT/22" 2>/dev/null && fehl "der Runner erreicht den alten Server, der Test beweist nichts"

# Die Bruchstelle steht in $T/bruch: packen, auspacken oder nichts.
mkdir -p "$T/repo/deploy"; cp deploy/umzug-transport.sh deploy/umzug-holen.sh "$T/repo/deploy/"
EMPF="age1$(printf 'q%.0s' $(seq 58))"
cat > "$T/repo/deploy/umzug-packen.sh" <<P
[ "\$SERVER" = alt ] || { echo "Packen laeuft nicht auf dem alten Server" >&2; exit 1; }
[ -z "\${SSH_AUTH_SOCK:-}" ] || { echo "Agent bis zum alten Server gereicht" >&2; exit 1; }
[ "\$EMPF" = "$EMPF" ] || exit 1
echo "DAS-PACKT \$MODUS"; head -c 3000000 /dev/zero
[ "\$(cat $T/bruch 2>/dev/null)" != packen ]
P
sed 's/DAS-PACKT/DAS-IMAGE/' "$T/repo/deploy/umzug-packen.sh" > "$T/repo/deploy/umzug-abbilder.sh"
cat > "$T/repo/deploy/umzug-auspacken.sh" <<P
[ "\$SERVER" = neu ] || { echo "Auspacken laeuft nicht auf dem neuen Server" >&2; exit 1; }
if [ "\$MODUS" = schluessel ]; then mkdir -p /root/.umzug; echo "$EMPF"; exit 0; fi
head -c 18 > $T/kopf; echo "\$MODUS" > $T/modus; wc -c > $T/rest
[ "\$(cat $T/bruch 2>/dev/null)" != auspacken ]
P
holen() { rm -f "$T/kopf" "$T/modus" "$T/rest"; (cd "$T/repo" && C1="$ALT" NEU="$NEU" MODUS="$1" timeout 30 bash deploy/umzug-transport.sh) >"$T/log" 2>&1; }

schritt "Direkt vom alten zum neuen"
for m in "probe DAS-PACKT probe" "ernst DAS-PACKT ernst" "abbilder DAS-IMAGE packen"; do
  read -r modus wort quelle <<<"$m"
  holen "$modus" || fehl "$modus scheitert"
  grep -aq "^$wort $quelle" "$T/kopf" || fehl "$modus: falscher Strom ($(head -c 18 "$T/kopf" | tr -d '\0'))"
  [ "$(cat "$T/modus")" = "$modus" ] || fehl "$modus: falsch ausgepackt"
  [ "$(cat "$T/rest")" -gt 2999990 ] || fehl "$modus: Strom unvollstaendig"
  grep -q "copied" "$T/log" || fehl "$modus: kein Tempo im Log"
done
ls -A /root/.umzug | grep -qiE "id_|key|agent" && fehl "Schluessel auf dem neuen Server"
[ -z "$(find /tmp -maxdepth 2 -name 'agent.*' -newer "$T/kh" 2>/dev/null)" ] || fehl "der Agent laeuft nach dem Schritt weiter"

schritt "Fehler halten an"
echo packen > "$T/bruch"; holen ernst && fehl "Packen scheitert, Schritt trotzdem gruen"
echo auspacken > "$T/bruch"; holen ernst && fehl "Auspacken scheitert, Schritt trotzdem gruen"
rm -f "$T/bruch"
(exec 8>/root/.umzug/holen; flock 8; holen probe) && fehl "zweite Uebertragung daneben angenommen"
[ ! -e "$T/kopf" ] || fehl "zweite Uebertragung hat trotzdem begonnen"
holen falsch && fehl "falscher MODUS angenommen"

schritt "Fremder alter Server"
ssh-keygen -q -t ed25519 -N "" -f "$T/fremd"
sed -i "s#^$ALT .*#$ALT $(cut -d' ' -f1,2 "$T/fremd.pub")#" /root/.ssh/known_hosts
holen ernst && fehl "falscher Host-Schluessel des alten Servers angenommen"
[ ! -s "$T/kopf" ] || fehl "Daten von einem fremden Server angenommen"
grep -v "^$ALT " "$T/kh" > /root/.ssh/known_hosts
holen ernst && fehl "ungeprueften alten Server angenommen"
cp "$T/kh" /root/.ssh/known_hosts
holen probe || fehl "danach geht es nicht mehr"
echo "ok: direkte Uebertragung geprobt (drei Netze, echter sshd, Fehler, fremder Server)"
