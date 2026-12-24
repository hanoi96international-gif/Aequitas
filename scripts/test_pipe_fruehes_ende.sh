#!/usr/bin/env bash
# "ausgabe | grep -q muster" unter pipefail ist ein Wettlauf: grep -q hoert
# beim ersten Treffer auf, der Schreiber davor bricht ab, und die ganze Pipe
# gilt als gescheitert -- also als "nicht gefunden". Geprueft mit
# nachgebautem docker und dockerd an den Stellen, an denen das eine
# Schutzpruefung still uebergaenge: Treffer vorn, danach viel Ausgabe. Beim
# Aufraeumen steht dazu je ein benutztes Volume und Image mitten in der Liste.
#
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
hex() { printf '%064x\n' "$1"; }
case "$*" in
  "ps -aq") echo c1 ;;
  inspect*Mounts*) hex 1; seq -f '%064.0f' 1000 9999 ;;      # Volume 1 vorn, 5000 in der Mitte
  inspect*Image*) echo "sha256:$(hex 1)"; seq -f 'sha256:%064.0f' 1000 9999 ;;
  "volume ls -q") hex 1; hex 2; seq -f '%064.0f' 5000 5000 ;;
  "volume inspect"*) echo "$PROBE" ;;
  images*) echo "sha256:$(hex 1) benutzt:1"; echo "sha256:$(hex 2) frei:1"; seq -f 'sha256:%064.0f benutzt:2' 5000 5000 ;;
  "system df"*) : ;;
  *) echo "unerwartet: docker $*" >&2; exit 9 ;;
esac
E2
cat > "$T/bin/systemctl" <<'E2'
#!/bin/bash
[ "$FALL" = stumm ] && exit 0
[ "$FALL" = kaputt ] && { echo 'ExecStart=/usr/bin/dockerd'; exit 1; }
[ "$FALL" = mit ] && echo 'ExecStart=/usr/bin/dockerd --log-driver=journald'
[ "$FALL" = opt ] && echo 'ExecStart=/usr/bin/dockerd --log-opt max-size=5m'
sleep 0.1; seq -f '# zeile %08.0f' 1 100000
E2
cat > "$T/bin/dockerd" <<'E2'
#!/bin/bash
if [ "$1" = --help ]; then [ "$FALL" = hilfe ] && exit 1; echo '      --validate   Validate daemon configuration'; sleep 0.1; seq -f '      --schalter-%08.0f' 1 100000
else echo x >> "$PROBE/validiert"; exit 1; fi
E2
chmod +x "$T"/bin/*

funktion() { # datei name: die Funktion aus dem Skript, nicht leer
  sed -n "/^$2() {/,/^}/p" "$WURZEL/deploy/$1" > "$T/f.sh"
  [ -s "$T/f.sh" ] || { echo "FEHLER: $2 fehlt in $1"; exit 1; }
}

# --- Aufraeumen: Volume und Image 1 und 5000 sind benutzt, 2 ist frei.
aus="$(FALL=x MODUS=pruefen bash "$WURZEL/deploy/aufraeumen-c1.sh" 2>&1)" || fehl "aufraeumen scheitert: $aus"
grep -q '^=== Volumes: 1 anonyme' <<< "$aus" || fehl "aufraeumen: benutztes Volume gilt als frei: $aus"
grep -q '^=== Images: 1 unbenutzte' <<< "$aus" || fehl "aufraeumen: benutztes Image gilt als frei: $aus"
# Auf einer vollen Platte kann bash fuer "<<<" keine Datei anlegen; die Suche
# ginge dann leer aus. Beide Skripte benutzen es deshalb nicht.
grep -nE '^[^#]*<<<' "$WURZEL/deploy/aufraeumen-c1.sh" "$WURZEL/deploy/perf-c1-setzen.sh" && fehl "<<< in einer Schutzpruefung"

# --- Haerten: mit Log-Schaltern in der Einheit bleibt daemon.json unberuehrt;
# ohne sie prueft dockerd --validate die neue Datei und lehnt sie hier ab.
funktion server-haerten.sh docker_anwenden
haerten() {
  rm -rf "$T/arbeit" "$T/etc" "$T/validiert"; mkdir "$T/arbeit"
  FALL=$1 ARBEIT="$T/arbeit" DJSON="$T/etc/daemon.json" T=10 bash -c 'set -euo pipefail; . "$PROBE/f.sh"; docker_anwenden' > "$T/aus" 2>&1
}
for f in mit opt; do
  haerten $f && fehl "haerten: Log-Schalter der Einheit uebersehen, Fall $f"
  grep -q 'setzt --log-driver' "$T/aus" || fehl "haerten: Fall $f, andere Meldung: $(cat "$T/aus")"
done
haerten ohne && fehl "haerten: dockerd --validate uebergangen"
[ -s "$T/validiert" ] || fehl "haerten: dockerd --validate lief nicht: $(cat "$T/aus")"
[ -e "$T/etc/daemon.json" ] && fehl "haerten: abgelehnte daemon.json geschrieben"
# Nicht lesbar heisst nicht geprueft: nichts schreiben.
for f in kaputt stumm hilfe; do
  haerten $f && fehl "haerten: Fall $f laeuft durch"
  grep -qE 'nicht lesbar|--help scheitert' "$T/aus" || fehl "haerten: Fall $f, andere Meldung: $(cat "$T/aus")"
  [ -e "$T/etc/daemon.json" ] && fehl "haerten: Fall $f, daemon.json geschrieben"
done

# Gegenprobe: Die alte Form uebersieht den Treffer. Sonst zeigte dieser Test
# den Fehler nicht.
FALL=mit bash -c 'set -o pipefail; systemctl cat docker 2>/dev/null | grep -q -- --log-driver' 2>/dev/null &&
  fehl "Gegenprobe: die alte Form findet den Treffer, der Test erzwingt den Wettlauf nicht"

[ "$fehler" = 0 ] && echo "test_pipe_fruehes_ende: bestanden" || exit 1
