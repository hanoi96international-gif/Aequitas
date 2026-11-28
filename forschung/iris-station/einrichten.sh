#!/usr/bin/env bash
# Einrichtung der Iris-Station auf dem Raspberry Pi (Raspberry Pi OS 64-bit,
# Bookworm oder Trixie). Wiederholbar: was schon da ist, wird uebersprungen.
#
#   cd Aequitas/forschung/iris-station && bash einrichten.sh
#
# Macht:
#   1. Systempakete (Kamera, GPIO, TPM-Werkzeuge, numpy, cryptography)
#   2. TPM in /boot/firmware/config.txt eintragen (vorher Sicherung), Benutzer in Gruppe tss
#   3. Python 3.11 fuer open-iris: System-Python, wenn es 3.11 ist (Bookworm), sonst
#      ueber uv (Trixie hat 3.13; open-iris pinnt Pakete, die es nur bis 3.11 gibt)
#   4. eigene Umgebung ~/iris-venv mit open-iris, Modell einmal laden (Netz noetig)
#   5. station.json aus dem Beispiel anlegen (wenn noch nicht da)
#   6. Tests ohne Hardware, open-iris-Pruefung, Installationspruefung
# Kein Schritt laedt ein Skript aus dem Netz und fuehrt es aus.
set -euo pipefail
cd "$(dirname "$0")"

UV_VERSION="0.11.32"
VENV="${IRIS_VENV:-$HOME/iris-venv}"
CFG=/boot/firmware/config.txt

[ "$(uname -m)" = aarch64 ] || { echo "Nur auf dem Raspberry Pi mit 64-bit-System."; exit 1; }
[ "$(id -u)" -ne 0 ] || { echo "Bitte als normaler Benutzer starten (sudo fragt bei Bedarf)."; exit 1; }
[ -f "$CFG" ] || { echo "$CFG fehlt -- ist das Raspberry Pi OS?"; exit 1; }

echo "== 1/6 Systempakete"
sudo apt-get update
sudo apt-get install -y python3-picamera2 python3-gpiozero python3-lgpio python3-numpy \
  python3-cryptography python3-venv tpm2-tools pipx

echo "== 2/6 TPM"
NEUSTART=0
for zeile in "dtparam=spi=on" "dtoverlay=tpm-slb9670"; do
  if ! grep -qxF "$zeile" "$CFG"; then
    [ -f "$CFG.vor-iris" ] || sudo cp "$CFG" "$CFG.vor-iris"
    echo "$zeile" | sudo tee -a "$CFG" >/dev/null
    NEUSTART=1
  fi
done
if ! id -nG "$USER" | tr ' ' '\n' | grep -qx tss; then
  sudo usermod -aG tss "$USER"
  NEUSTART=1
fi

echo "== 3/6 Python 3.11 fuer open-iris"
if command -v python3.11 >/dev/null 2>&1; then
  PY311="$(command -v python3.11)"
else
  if ! command -v uv >/dev/null 2>&1 && [ ! -x "$HOME/.local/bin/uv" ]; then
    pipx install "uv==$UV_VERSION"
  fi
  UV="$(command -v uv 2>/dev/null || echo "$HOME/.local/bin/uv")"
  "$UV" python install 3.11
  PY311="$("$UV" python find 3.11)"
fi
echo "   $PY311"

echo "== 4/6 Umgebung $VENV mit open-iris"
[ -x "$VENV/bin/python" ] || "$PY311" -m venv "$VENV"
"$VENV/bin/python" -m pip install --upgrade pip
"$VENV/bin/python" -m pip install -r requirements-open-iris.txt
# onnxruntime mit ausfuehrbarem Stack laedt mit neuer glibc nicht; Flag loeschen (aarch64 ist meist schon sauber)
ORT_DIR="$("$VENV/bin/python" -c 'import importlib.util, os; print(os.path.dirname(importlib.util.find_spec("onnxruntime").origin))')"
python3 execstack_entfernen.py "$ORT_DIR"
echo "   Segmentierungsmodell laden (einmalig, Netz noetig) ..."
"$VENV/bin/python" -I -c "import iris; iris.IRISPipeline()"

echo "== 5/6 station.json"
if [ ! -f station.json ]; then
  python3 - "$VENV/bin/python" <<'PY'
import json, sys
d = json.load(open("station.beispiel.json"))
d["merkmal_python"] = sys.argv[1]
with open("station.json", "x") as f:
    json.dump(d, f, indent=2)
    f.write("\n")
PY
  echo "   angelegt -- Betreiber-Schluessel und Kalibrierwerte fehlen noch (README)"
else
  echo "   schon da, unveraendert"
fi

echo "== 6/6 Pruefungen"
python3 -m unittest discover -s tests -t .
"$VENV/bin/python" pruefe_open_iris.py --modell
echo
python3 -m station installation-pruefen --konfig station.json || true
echo
if [ "$NEUSTART" = 1 ]; then
  echo "NEUSTART NOETIG (TPM/Gruppe): sudo reboot -- danach: python3 -m station installation-pruefen --konfig station.json"
else
  echo "Fertig. Naechster Schritt: Bauanleitung Schritt 4 (python3 -m station licht-test)."
fi
