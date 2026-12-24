#!/usr/bin/env bash
# deploy/perf-c1-setzen.sh: Die Speichergrenze des Knotens richtet sich nach dem
# Speicher des Servers. Ohne lesbaren Speicher aendert das Skript nichts.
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
  *State.StartedAt*) echo 2026-12-23T12:00:00.123456789Z ;;
  inspect*) cat "$D/val/.env" && echo AEQUITAS_WAL_ENABLED=1 && echo IS_PRIMARY_NODE=true ;;
  logs*) cat "$D/log" ;;
esac
STUB
cat > "$D/bin/curl" <<'STUB'
#!/bin/sh
echo '{"nimmt_an": true, "speicherkorb": {"an": true}, "db_pool": {"max_open": 100}}'
STUB
chmod +x "$D/bin/docker" "$D/bin/curl"

# lauf MEMINFO-Inhalt
lauf() {
  printf 'ANNAHME_ROLLE=annehmend\nGOMEMLIMIT=4764MiB\n' > "$D/val/.env"
  : > "$D/rufe"
  printf '%s\n' "${2-gestartet}" > "$D/log"
  printf '%s\n' "$1" > "$D/mem"
  PATH="$D/bin:$PATH" MEMINFO="$D/mem" bash "$D/skript.sh" > "$D/aus" 2>&1
}
grenze() { sed -n 's/^GOMEMLIMIT=//p' "$D/val/.env"; }

lauf "MemTotal:        8131072 kB" || fehl "Server mit 7,8 GB"
[ "$(grenze)" = 4764MiB ] || fehl "7,8 GB: $(grenze)"
lauf "MemTotal:       32768000 kB" || fehl "Server mit 31 GB"
[ "$(grenze)" = 8192MiB ] || fehl "31 GB: $(grenze)"

# Eine angehobene Ratengrenze beim Start laesst den Lauf scheitern.
lauf "MemTotal: 8131072 kB" "Per-IP RPC rate limit raised to 2000" && fehl "angehobene Ratengrenze angenommen"
grep -q "Ratengrenze je IP nach dem Neustart noch angehoben" "$D/aus" || fehl "Grund fehlt"

for kaputt in "" "MemTotal: viel kB" "MemTotal: 900000 kB"; do
  lauf "$kaputt" && fehl "Speicher \"$kaputt\" angenommen"
  [ "$(cat "$D/val/.env")" = "$(printf 'ANNAHME_ROLLE=annehmend\nGOMEMLIMIT=4764MiB')" ] || fehl "\"$kaputt\": .env geaendert"
  [ ! -s "$D/rufe" ] || fehl "\"$kaputt\": docker gerufen"
done
echo "ok: Speichergrenze passt zum Server, ohne lesbaren Speicher keine Aenderung"
