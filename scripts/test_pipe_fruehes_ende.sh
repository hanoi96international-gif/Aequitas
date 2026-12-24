#!/usr/bin/env bash
# "ausgabe | grep -q muster" unter pipefail ist ein Wettlauf: grep -q hoert
# beim ersten Treffer auf, der Schreiber davor bricht ab, und die ganze Pipe
# gilt als gescheitert -- also als "nicht gefunden". Geprueft mit
# nachgebautem docker und dockerd an den Stellen, an denen das eine
# Schutzpruefung still uebergaenge: Treffer vorn, danach viel Ausgabe.
#
#   perf-c1-setzen.sh   angehobene Ratengrenze im Log des Knotens
#   aufraeumen-c1.sh    benutztes Volume, benutztes Image
#   server-haerten.sh   Log-Schalter in der docker-Einheit, dockerd --validate
set -euo pipefail
WURZEL=$(cd "$(dirname "$0")/.." && pwd)
T=$(mktemp -d); trap 'rm -rf "$T"' EXIT
mkdir "$T/bin"
export PROBE="$T" PATH="$T/bin:$PATH"
fehler=0
fehl() { echo "FEHLER: $*"; fehler=1; }

cat > "$T/bin/docker" <<'E2'
#!/bin/bash
viel() { sleep 0.1; seq -f 'zeile %08.0f mit etwas Text dahinter' 1 100000; }
hex() { printf '%064x\n' "$1"; }
case "$*" in
  "inspect --format {{.State.StartedAt}} aequitas-node") [ "$FALL" = weg ] && exit 1; echo 2026-12-23T12:00:00.123456789Z ;;
  "logs --since 2026-12-23T12:00:00.123456789Z --until 2026-12-23T12:10:00Z aequitas-node")
    case "$FALL" in
      angehoben) echo '[RPC] Per-IP RPC rate limit raised to 1000'; viel ;;
      vorgabe) viel ;;
      kaputt) echo 'Error response from daemon' >&2; exit 1 ;;
    esac ;;
  "ps -aq") echo c1 ;;
  inspect*Mounts*) hex 1; seq -f '%064.0f' 1000 9999 ;;      # Volume 1 vorn, viele danach
  inspect*Image*) echo "sha256:$(hex 1)"; seq -f 'sha256:%064.0f' 1000 9999 ;;
  "volume ls -q") hex 1; hex 2 ;;
  "volume inspect"*) echo "$PROBE" ;;
  images*) echo "sha256:$(hex 1) benutzt:1"; echo "sha256:$(hex 2) frei:1" ;;
  "system df"*) : ;;
  *) echo "unerwartet: docker $*" >&2; exit 9 ;;
esac
E2
cat > "$T/bin/systemctl" <<'E2'
#!/bin/bash
[ "$FALL" = ohne ] || echo 'ExecStart=/usr/bin/dockerd --log-driver=journald'
sleep 0.1; seq -f '# zeile %08.0f' 1 100000
E2
cat > "$T/bin/dockerd" <<'E2'
#!/bin/bash
if [ "$1" = --help ]; then echo '      --validate   Validate daemon configuration'; sleep 0.1; seq -f '      --schalter-%08.0f' 1 100000
else echo x >> "$PROBE/validiert"; exit 1; fi
E2
chmod +x "$T"/bin/*

funktion() { # datei name: die Funktion aus dem Skript, nicht leer
  sed -n "/^$2() {/,/^}/p" "$WURZEL/deploy/$1" > "$T/f.sh"
  [ -s "$T/f.sh" ] || { echo "FEHLER: $2 fehlt in $1"; exit 1; }
}

# --- Ratengrenze
funktion perf-c1-setzen.sh ratengrenze_vorgabe
for f in "angehoben 1" "vorgabe 0" "kaputt 2" "weg 2"; do
  rc=0; FALL=${f% *} bash -c 'set -euo pipefail; . "$PROBE/f.sh"; rc=0; ratengrenze_vorgabe || rc=$?; exit $rc' || rc=$?
  [ "$rc" = "${f#* }" ] || fehl "Ratengrenze, Fall ${f% *}: $rc, erwartet ${f#* }"
done

# --- Aufraeumen: Volume 1 und Image 1 sind benutzt, 2 ist frei.
aus="$(FALL=x MODUS=pruefen bash "$WURZEL/deploy/aufraeumen-c1.sh" 2>&1)" || fehl "aufraeumen scheitert: $aus"
grep -q '^=== Volumes: 1 anonyme' <<< "$aus" || fehl "aufraeumen: benutztes Volume gilt als frei: $aus"
grep -q '^=== Images: 1 unbenutzte' <<< "$aus" || fehl "aufraeumen: benutztes Image gilt als frei: $aus"

# --- Haerten: mit Log-Schaltern in der Einheit bleibt daemon.json unberuehrt;
# ohne sie prueft dockerd --validate die neue Datei und lehnt sie hier ab.
funktion server-haerten.sh docker_anwenden
haerten() {
  rm -rf "$T/arbeit" "$T/etc" "$T/validiert"; mkdir "$T/arbeit"
  FALL=$1 ARBEIT="$T/arbeit" DJSON="$T/etc/daemon.json" T=10 bash -c 'set -euo pipefail; . "$PROBE/f.sh"; docker_anwenden' > "$T/aus" 2>&1
}
haerten mit && fehl "haerten: Log-Schalter der Einheit uebersehen"
grep -q 'setzt --log-driver' "$T/aus" || fehl "haerten: andere Meldung: $(cat "$T/aus")"
haerten ohne && fehl "haerten: dockerd --validate uebergangen"
[ -s "$T/validiert" ] || fehl "haerten: dockerd --validate lief nicht: $(cat "$T/aus")"
[ -e "$T/etc/daemon.json" ] && fehl "haerten: abgelehnte daemon.json geschrieben"

# Gegenprobe: Die alte Form uebersieht den Treffer. Sonst zeigte dieser Test
# den Fehler nicht.
FALL=angehoben bash -c 'set -o pipefail; docker logs --since 2026-12-23T12:00:00.123456789Z --until 2026-12-23T12:10:00Z aequitas-node 2>/dev/null | grep -q "rate limit raised"' 2>/dev/null &&
  fehl "Gegenprobe: die alte Form findet den Treffer, der Test erzwingt den Wettlauf nicht"

[ "$fehler" = 0 ] && echo "test_pipe_fruehes_ende: bestanden" || exit 1
