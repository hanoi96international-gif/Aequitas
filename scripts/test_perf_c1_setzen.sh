#!/usr/bin/env bash
# deploy/perf-c1-setzen.sh: Die Speichergrenze des Knotens richtet sich nach dem
# Speicher des Servers. Ohne lesbaren Speicher aendert das Skript nichts. Steht
# die Ratengrenze je IP im Container nicht auf der Vorgabe, scheitert der Lauf.
# docker und curl sind durch Attrappen ersetzt.
set -euo pipefail
cd "$(dirname "$0")/.."
D="$(mktemp -d)"; trap 'rm -rf "$D"' EXIT
fehl() { echo "FEHLER: $*"; cat "$D/aus" 2>/dev/null || true; exit 1; }
mkdir -p "$D/bin" "$D/val"
sed "s|^cd /root/Aequitas/deploy/validator$|cd $D/val|" deploy/perf-c1-setzen.sh > "$D/skript.sh"
grep -qx "cd $D/val" "$D/skript.sh" || fehl "Pfad nicht ersetzt"
cat > "$D/bin/docker" <<STUB
#!/bin/sh
echo "docker \$*" >> "$D/rufe"
case "\$*" in
  inspect*) sed "\$(cat "$D/anders")" "$D/val/.env" && echo AEQUITAS_WAL_ENABLED=1 && echo IS_PRIMARY_NODE=true ;;
esac
STUB
cat > "$D/bin/curl" <<'STUB'
#!/bin/sh
echo '{"nimmt_an": true, "speicherkorb": {"an": true}, "db_pool": {"max_open": 100}}'
STUB
chmod +x "$D/bin/docker" "$D/bin/curl"

# lauf MEMINFO-Inhalt [sed-Befehl: was im Container anders steht als in .env]
lauf() {
  printf 'ANNAHME_ROLLE=annehmend\nGOMEMLIMIT=4764MiB\n' > "$D/val/.env"
  : > "$D/rufe"
  printf '%s\n' "${2-}" > "$D/anders"
  printf '%s\n' "$1" > "$D/mem"
  PATH="$D/bin:$PATH" MEMINFO="$D/mem" bash "$D/skript.sh" > "$D/aus" 2>&1
}
grenze() { sed -n 's/^GOMEMLIMIT=//p' "$D/val/.env"; }

lauf "MemTotal:        8131072 kB" || fehl "Server mit 7,8 GB"
[ "$(grenze)" = 4764MiB ] || fehl "7,8 GB: $(grenze)"
lauf "MemTotal:       32768000 kB" || fehl "Server mit 31 GB"
[ "$(grenze)" = 8192MiB ] || fehl "31 GB: $(grenze)"

grep -qx "Ratengrenze je IP: Vorgabe." "$D/aus" || fehl "Vorgabe nicht gemeldet"

# Missbrauch: Der Container laeuft mit einer angehobenen Ratengrenze, oder sie
# ist nicht zu sehen. Dann scheitert der Lauf, auch wenn die Zahl der Schalter
# stimmt.
for anders in "s/^AEQUITAS_RPC_RATE_LIMIT_MAX=.*/&2000/" "s/^AEQUITAS_RPC_RATE_LIMIT_MAX=.*/X_&\nAEQUITAS_RPC_RATE_LIMIT_MAXI=/;s/^ANNAHME_ROLLE=.*/&\n&/" \
  "s/^AEQUITAS_RPC_RATE_LIMIT_MAX=.*/AEQUITAS_RPC_RATE_LIMIT_MAX=1000\nX_&/"; do
  lauf "MemTotal: 8131072 kB" "$anders" && fehl "Ratengrenze angenommen: $anders"
  grep -q "Ratengrenze je IP nach dem Neustart nicht auf der Vorgabe" "$D/aus" || fehl "Grund fehlt: $anders"
done

# Ein Schalter fehlt im Container: 16 von 17 reichen nicht.
lauf "MemTotal: 8131072 kB" "/^AEQUITAS_BLOCK_AUS_SPEICHER=/d" && fehl "16 von 17 Schaltern angenommen"
grep -q "nur 16 von 17 Schaltern" "$D/aus" || fehl "Grund fehlt: Schalter"

for kaputt in "" "MemTotal: viel kB" "MemTotal: 900000 kB"; do
  lauf "$kaputt" && fehl "Speicher \"$kaputt\" angenommen"
  [ "$(cat "$D/val/.env")" = "$(printf 'ANNAHME_ROLLE=annehmend\nGOMEMLIMIT=4764MiB')" ] || fehl "\"$kaputt\": .env geaendert"
  [ ! -s "$D/rufe" ] || fehl "\"$kaputt\": docker gerufen"
done
echo "ok: Speichergrenze passt zum Server, ohne lesbaren Speicher keine Aenderung"
