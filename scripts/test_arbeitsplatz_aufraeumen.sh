#!/usr/bin/env bash
# scripts/arbeitsplatz_aufraeumen.sh: Es loescht nur bei wenig Platz und nur
# alte Eintraege im Bau-Cache von Go und alte Testprogramme. df, go und sleep
# sind durch Attrappen ersetzt.
set -euo pipefail
SKRIPT="$(cd "$(dirname "$0")" && pwd)/arbeitsplatz_aufraeumen.sh"
D="$(mktemp -d /tmp/aufraeumen.XXXXXX)"; trap 'rm -rf "$D"' EXIT
fehl() { echo "FEHLER: $*"; cat "$D/aus" 2>/dev/null || true; exit 1; }
mkdir "$D/bin"
# df nennt die Zeilen aus $D/frei der Reihe nach (KB), die letzte bleibt.
cat > "$D/bin/df" <<STUB
#!/bin/sh
echo "Dateisystem 1024-Bloecke Benutzt Verfuegbar"; echo "x 0 0 \$(head -n 1 "$D/frei")"
[ "\$(wc -l < "$D/frei")" -le 1 ] || sed -i 1d "$D/frei"
STUB
printf '#!/bin/sh\n[ "$*" = "env GOCACHE" ] && echo "%s"\n' "$D/cache" > "$D/bin/go"
printf '#!/bin/sh\necho x >> "%s"; [ "$(wc -l < "%s")" -lt 3 ] || kill "$PPID"\n' "$D/runden" "$D/runden" > "$D/bin/sleep"
chmod +x "$D"/bin/*

GB=$((1024 * 1024)); ELF='\177ELF\002'
datei() { mkdir -p "$(dirname "$D/$2")"; printf '%b' "${3-inhalt}" > "$D/$2"; touch -d "$1 minutes ago" "$D/$2"; }
aufbauen() {
  rm -rf "$D/cache" "$D/ablage" "$D/fremd"; mkdir -p "$D/cache" "$D/ablage" "$D/fremd"
  echo "This directory holds cached build artifacts from the Go build system." > "$D/cache/README"
  touch -d "9 days ago" "$D/cache/README"
  datei 9999 cache/trim.txt; datei 9999 cache/fuzz/x/y; datei 9999 cache/ab/tief/er; datei 9999 cache/laden/x; datei 9999 cache/abc/x; datei 9999 fremd/wichtig
  datei 800 cache/ab/sehralt-d; datei 300 cache/0f/alt-a; datei 130 cache/0f/zweistunden-a; datei 100 cache/0f/neu-a
  datei 800 ablage/alt.test "$ELF"; datei 100 ablage/neu.test "$ELF"; datei 9999 ablage/notiz.test; datei 9999 ablage/fast.test 'xELF\002'; datei 9999 ablage/lauf.log; datei 9999 ablage/kopie/arbeit.go
  datei 9999 ablage/kopie/arbeit.test "$ELF"; datei 9999 fremd/wichtig "$ELF"; ln -s "$D/fremd" "$D/cache/cd"; mkdir -p "$D/cache/0f"; ln -sfn "$D/fremd/wichtig" "$D/cache/0f/link-a"; touch -h -d "9 days ago" "$D/cache/0f/link-a"; ln -s "$D/fremd/wichtig" "$D/ablage/link.test"; touch -h -d "9 days ago" "$D/ablage/link.test"
}
lauf() { printf '%s\n' "$1" | tr ' ' '\n' > "$D/frei"; CLAUDE_CODE_REMOTE="${WO-true}" PATH="$D/bin:$PATH" bash "$SKRIPT" "${2:-einmal}" "${3:-$D/ablage}" > "$D/aus" 2>&1; }
da() { local f; for f in "$@"; do [ -e "$D/$f" ] || fehl "geloescht: $f"; done; }
weg() { local f; for f in "$@"; do [ ! -e "$D/$f" ] || fehl "noch da: $f"; done; }
IMMER="cache/README cache/laden/x cache/abc/x cache/0f/link-a cache/trim.txt cache/fuzz/x/y cache/ab/tief/er cache/0f/neu-a ablage/neu.test ablage/lauf.log ablage/notiz.test ablage/fast.test ablage/kopie/arbeit.go ablage/kopie/arbeit.test ablage/link.test fremd/wichtig"

aufbauen; lauf $((20 * GB)) || fehl "genug Platz"
da $IMMER cache/ab/sehralt-d cache/0f/alt-a ablage/alt.test
[ ! -s "$D/aus" ] || fehl "genug Platz: Ausgabe"

# Nach der ersten Stufe reicht es: Juengeres bleibt.
aufbauen; lauf "$GB $((30 * GB))" || fehl "erste Stufe"
da $IMMER cache/0f/alt-a cache/0f/zweistunden-a; weg cache/ab/sehralt-d ablage/alt.test

# Es bleibt knapp: bis zwei Stunden, nie juenger.
aufbauen; lauf $((20 * GB - 1)) || fehl "alle Stufen"
da $IMMER; weg cache/ab/sehralt-d cache/0f/alt-a cache/0f/zweistunden-a ablage/alt.test

# Der Cache ist ein Verweis, oder sein Pfad endet auf "/".
for pfad in cachelink cache/; do
  aufbauen; ln -sfn "$D/cache" "$D/cachelink"; sed -i "s|echo \".*\"|echo \"$D/$pfad\"|" "$D/bin/go"
  lauf 1 || fehl "Cache als $pfad"
  da $IMMER; weg cache/ab/sehralt-d cache/0f/alt-a cache/0f/zweistunden-a
done

# Vor dem ersten Bau gibt es den Cache nicht: Testprogramme gehen trotzdem.
aufbauen; sed -i "s|echo \".*\"|echo \"$D/nochkeiner\"|" "$D/bin/go"
lauf 1 || fehl "ohne Cache"
da $IMMER cache/ab/sehralt-d; weg ablage/alt.test
sed -i "s|echo \".*\"|echo \"$D/cache\"|" "$D/bin/go"

# Kein Cache von Go: nichts darin anfassen.
for readme in "etwas anderes" ""; do
  aufbauen; echo "$readme" > "$D/cache/README"; [ -n "$readme" ] || rm "$D/cache/README"
  lauf 1 || fehl "fremder Ordner"
  da cache/ab/sehralt-d cache/0f/alt-a fremd/wichtig; weg ablage/alt.test
done

# Auf einem Server oder eigenen Rechner, mit falschem Ordner oder Aufruf: nichts.
aufbauen
for wo in "" false 1; do WO="$wo" lauf 1 && fehl "laeuft mit CLAUDE_CODE_REMOTE=$wo"; done
lauf 1 einmal /tmp && fehl "/tmp selbst angenommen"
lauf 1 einmal "$HOME" && fehl "Ordner ausserhalb von /tmp angenommen"
ln -sfn "$HOME" "$D/heim"; lauf 1 einmal "$D/heim" && fehl "Verweis aus /tmp hinaus angenommen"
lauf 1 einmal "$D/gibtsnicht" && fehl "fehlender Ordner angenommen"
lauf 1 alles && fehl "unbekannter Aufruf angenommen"
CLAUDE_CODE_REMOTE=true PATH="$D/bin:$PATH" bash "$SKRIPT" einmal "$D/ablage" "$D/fremd" > "$D/aus" 2>&1 && fehl "zwei Ordner angenommen"
# Der Name endet auf einen Zeilenumbruch: nicht im Ordner daneben aufraeumen.
mkdir -p "$D/ablage"$'\n'; lauf 1 einmal "$D/ablage"$'\n' && fehl "Ordner mit Zeilenumbruch am Ende angenommen"
# df nennt keine Zahl: nichts loeschen, und der Lauf scheitert.
for kb in "" - 12x; do
  lauf "$kb" && fehl "df nennt \"$kb\" und gilt als Erfolg"
  grep -q "keinen freien Platz" "$D/aus" || fehl "df \"$kb\": Grund fehlt"
done
da $IMMER cache/ab/sehralt-d cache/0f/alt-a ablage/alt.test

# Die Wache macht weiter, auch wenn ein Durchgang scheitert.
aufbauen; : > "$D/runden"; mv "$D/bin/go" "$D/bin/go.weg"; printf '#!/bin/sh\nexit 1\n' > "$D/bin/go"; chmod +x "$D/bin/go"
lauf 1 wache || true
[ "$(wc -l < "$D/runden")" = 3 ] || fehl "Wache: $(wc -l < "$D/runden") Durchgaenge"
grep -q "Aufraeumen gescheitert" "$D/aus" || fehl "Wache nennt den Fehler nicht"
da $IMMER cache/ab/sehralt-d

# Eine zweite Wache endet sofort; ist die erste weg, startet die naechste, auch
# wenn deren sleep noch laeuft.
exec 8> "$D/ablage/.aufraeumen.sperre"; flock 8; : > "$D/runden"
lauf 1 wache || fehl "zweite Wache"
grep -q "laeuft schon" "$D/aus" && [ ! -s "$D/runden" ] || fehl "zwei Wachen zugleich"
exec 8>&-
printf '#!/bin/sh\nkill "$PPID"; exec /bin/sleep 5\n' > "$D/bin/sleep"
lauf 1 wache || true
printf '#!/bin/sh\necho x >> "%s"; kill "$PPID"\n' "$D/runden" > "$D/bin/sleep"
lauf 1 wache || true
[ -s "$D/runden" ] || fehl "das sleep einer beendeten Wache haelt die Sperre"
# Die Sperrdatei ist ein Verweis: Dessen Ziel bleibt, wie es ist.
: > "$D/runden"; echo wichtig > "$D/ziel"; ln -sfn "$D/ziel" "$D/ablage/.aufraeumen.sperre"
lauf 1 wache && fehl "Sperrdatei als Verweis angenommen"
[ "$(cat "$D/ziel")" = wichtig ] && [ ! -s "$D/runden" ] || fehl "Ziel des Verweises geaendert"
rm "$D/ablage/.aufraeumen.sperre"
# Ohne flock gibt es keine Wache, und das ist kein Erfolg.
mkdir "$D/ohne"; for b in bash awk df dirname go head sleep; do ln -s "$(PATH="$D/bin:$PATH" command -v "$b")" "$D/ohne/$b"; done
echo 1 > "$D/frei"
CLAUDE_CODE_REMOTE=true PATH="$D/ohne" bash "$SKRIPT" wache "$D/ablage" > "$D/aus" 2>&1 && fehl "ohne flock"
grep -q "flock fehlt" "$D/aus" && [ ! -s "$D/runden" ] || fehl "ohne flock: Grund fehlt"
echo "ok: Arbeitsplatz aufraeumen, 3 Stufen, 19 Fehlerfaelle, Wache"
