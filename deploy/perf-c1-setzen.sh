#!/usr/bin/env bash
# Leistungsschalter auf C1 (Primary) wie auf C2 setzen.
#
# Gelesen am 26.09.2026 mit deploy/leistung-lesen.sh: C1 hat WAL, aber
# keinen der Schalter, die C2 seit August traegt (Multi-Block-Tick, 7000 Tx
# je Block, komprimierte Bloecke, DB-Pool 100 statt 20, ...). C1 ist der
# annehmende Knoten -- genau dort zaehlen sie.
#
# Nur Zahlen und Schalter, keine Schluessel. Idempotent. Die Sicherung
# .env.bak.<zeit> ist der vollstaendige Rueckweg:
#   cp .env.bak.<zeit> .env && docker compose up -d --no-deps node
# Laeuft ueber .github/workflows/perf-c1.yml.
set -euo pipefail
cd /root/Aequitas/deploy/validator
ENVF=.env
grep -qx 'ANNAHME_ROLLE=annehmend' "$ENVF" || { echo "ABBRUCH: ANNAHME_ROLLE=annehmend fehlt in $ENVF"; exit 1; }
# Speichergrenze des Knotens (GOMEMLIMIT): hoechstens 60 % des Speichers dieses
# Servers (wie umzug-starten.sh) und nie mehr als 8 GiB. Daneben laufen
# Postgres, Proof-Server, Coordinator und Vergleichsdienst. Mit einer hoeheren
# Grenze beendet das System den Knoten unter Last wegen Speichermangel.
# Gesetzt wird immer dieser Wert, auch wenn in .env ein kleinerer stand
# (umzug-starten.sh senkt nur). Gelesen vor der ersten Aenderung.
MIB="$(awk '/^MemTotal/{print int($2/1024*6/10)}' "${MEMINFO:-/proc/meminfo}")"
[ "${MIB:-0}" -ge 1024 ] || { echo "ABBRUCH: Speicher dieses Servers nicht lesbar oder unter 1,7 GB"; exit 1; }
[ "$MIB" -le 8192 ] || MIB=8192
cp -a "$ENVF" "$ENVF.bak.$(date +%s)"

setze() {
  if grep -q "^$1=" "$ENVF"; then sed -i "s|^$1=.*|$1=$2|" "$ENVF"; else printf '%s=%s\n' "$1" "$2" >> "$ENVF"; fi
}
setze ENABLE_MULTI_BLOCK_TICK 1
setze AEQUITAS_MAX_TXS_PER_BLOCK 7000
setze AEQUITAS_COMPRESS_BLOCK_PAYLOAD 1
setze AEQUITAS_DB_MAX_CONNS 100
setze AEQUITAS_PRODUCE_WHEN_BACKLOG_SHRINKING 1
# Ratengrenze je IP wieder auf der Vorgabe des Knotens (200 je 10 s, evm_rpc.go).
# Bis zum 17.11.2026 stand hier 1000 -- ein Wert fuer Lastlaeufe, den der Knoten
# selbst beim Start als "intended for a load-test box only" meldet. C1 ist das
# Hauptnetz mit echten Nutzern; vor C1 liegt nur Caddy (kein CDN), der Knoten
# sieht also die echte Adresse jedes Nutzers. Schutzgrenzen werden fuer Messungen
# nicht gelockert (AGENTS.md). Leer gesetzt, damit ein erneuter Lauf einen alten
# Wert auch entfernt; leer heisst im Knoten: Vorgabe.
setze AEQUITAS_RPC_RATE_LIMIT_MAX ""
setze AEQUITAS_RPC_QUIET_TX 1
setze AEQUITAS_EIGENLAST_BREMSE 0
setze AEQUITAS_PEER_LAG_BODEN 1500
setze AEQUITAS_PEER_LAG_SLACK 5
setze GOMEMLIMIT "${MIB}MiB"
# Keine Ausnahme von der Ratenbegrenzung (rpc_frei.go). Bis zum 23.10.2026
# stand hier der Lastgenerator auf C2 (gemessen 26.09.: ohne die Ausnahme
# 99 % -32005 bei 1.051 Paaren). C2 ist seit dem 03.10.2026 abgeschaltet,
# seine IP neu vergeben -- eine Ausnahme fuer sie gaelte einem Fremden.
# Leer setzen, damit ein erneuter Lauf eine alte Ausnahme auch entfernt.
setze AEQUITAS_RPC_RATE_LIMIT_FREI ""
# Bloecke aus dem Speicher (speicherkorb.go) und aufgeteilter Flush
# (wal_flush_teile.go), freigegeben am 02.10.2026 nach Pruefstand und
# Sicherheitspruefung (PR #259, #260): Ketten-TPS auf dem C1-Pruefstand
# 7.719 -> 13.585. Rueckweg: AEQUITAS_BLOCK_AUS_SPEICHER=0 -- beim Neustart
# kommt alles Unverblockte genau einmal nach pending_txs (getestet).
setze AEQUITAS_BLOCK_AUS_SPEICHER 1
setze AEQUITAS_WAL_FLUSH_TEILE 4

# Kein Neubau: dasselbe Image, nur neue Umgebung.
docker compose up -d --no-deps node

LISTE='^(ENABLE_MULTI_BLOCK_TICK|AEQUITAS_MAX_TXS_PER_BLOCK|AEQUITAS_COMPRESS_BLOCK_PAYLOAD|AEQUITAS_DB_MAX_CONNS|AEQUITAS_PRODUCE_WHEN_BACKLOG_SHRINKING|AEQUITAS_RPC_RATE_LIMIT_MAX|AEQUITAS_RPC_QUIET_TX|AEQUITAS_EIGENLAST_BREMSE|AEQUITAS_PEER_LAG_BODEN|AEQUITAS_PEER_LAG_SLACK|GOMEMLIMIT|AEQUITAS_RPC_RATE_LIMIT_FREI|AEQUITAS_WAL_ENABLED|AEQUITAS_BLOCK_AUS_SPEICHER|AEQUITAS_WAL_FLUSH_TEILE|ANNAHME_ROLLE|IS_PRIMARY_NODE)='
echo "--- im Container ---"
docker inspect aequitas-node --format '{{range .Config.Env}}{{println .}}{{end}}' | grep -E "$LISTE" | sort
n=$(docker inspect aequitas-node --format '{{range .Config.Env}}{{println .}}{{end}}' | grep -cE "$LISTE")
[ "$n" -ge 17 ] || { echo "FEHLER: nur $n von 17 Schaltern im Container"; exit 1; }

for i in $(seq 1 72); do
  S=$(curl -s -m 5 http://127.0.0.1:8080/api/health/combined || true)
  echo "$S" | grep -q '"nimmt_an"' && break
  sleep 5
done
echo "$S" | grep -qE '"nimmt_an": ?true' || { echo "FEHLER: C1 nimmt nach dem Neustart nicht an"; exit 1; }
echo "C1 nimmt an."
# Die Ratengrenze muss nach dem Neustart auf der Vorgabe stehen: der Knoten
# meldet jede Anhebung beim Start mit "rate limit raised". Gesucht wird in
# den ersten zehn Minuten seit dem Start des Containers (ohne neue Werte
# startet compose ihn nicht neu), erst gelesen, dann durchsucht: In einer Pipe
# hoerte grep -q beim ersten Treffer auf, docker braeche ab, und wegen
# pipefail gaelte die Meldung als nicht gefunden.
# Rueckgabe: 0 = Vorgabe, 1 = angehoben, 2 = Log nicht lesbar.
ratengrenze_vorgabe() {
  local seit bis log
  seit="$(docker inspect --format '{{.State.StartedAt}}' aequitas-node)" && [ -n "$seit" ] || return 2
  bis="$(date -u -d "$seit + 10 minutes" +%Y-%m-%dT%H:%M:%SZ)" || return 2
  log="$(docker logs --since "$seit" --until "$bis" aequitas-node 2>&1)" && [ -n "$log" ] || return 2
  if grep -qF 'Per-IP RPC rate limit raised' <<< "$log"; then return 1; fi
}
rc=0; ratengrenze_vorgabe || rc=$?
case "$rc" in
  0) echo "Ratengrenze je IP: Vorgabe." ;;
  1) echo "FEHLER: Ratengrenze je IP nach dem Neustart noch angehoben"; exit 1 ;;
  *) echo "FEHLER: Log des Knotens nicht lesbar, Ratengrenze ungeprueft"; exit 1 ;;
esac
# Der Speicherkorb muss nach dem Neustart wirklich an sein -- sonst laeuft der
# Knoten still auf dem alten Weg weiter, waehrend die .env etwas anderes sagt.
echo "$S" | python3 -c "
import sys,json; d=json.load(sys.stdin); k=d.get('speicherkorb') or {}
print('speicherkorb', json.dumps({x:k.get(x) for x in ('an','bis','wartend','bereit','flush_teile')}))
sys.exit(0 if k.get('an') is True else 1)" || { echo "FEHLER: Speicherkorb nach dem Neustart nicht an"; exit 1; }
echo "$S" | python3 -c "
import sys,json; d=json.load(sys.stdin)
print('db_pool max_open', (d.get('db_pool') or {}).get('max_open'))" 2>/dev/null || true
