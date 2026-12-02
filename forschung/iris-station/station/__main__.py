"""Befehlszeile der Iris-Station. Aufruf im Ordner forschung/iris-station:

    python3 -m station licht-test
    python3 -m station kalibrieren-farbe  --konfig station.json     (weisses Blatt, KEIN Auge)
    python3 -m station kalibrieren-fokus  --konfig station.json     (Blatt mit Text, KEIN Auge)
    python3 -m station schluessel                                    (TPM-Schluessel einrichten/zeigen)
    python3 -m station aufnehmen --konfig station.json --nonce <hex> --auge rechts --aus aufnahme.json
    python3 -m station pruefen   --datei aufnahme.json [--station-pem station.pem]
    python3 -m station messen    --konfig station.json --ordner mess/ --pseudonym p01 --auge rechts --nr 0 \\
                                 --einwilligung-liegt-vor
    python3 -m station auswerten --ordner mess/
    python3 -m station installation-pruefen [--konfig station.json]
    python3 -m station betreiber-schluessel --geheim betreiber.geheim   (beim BETREIBER, nicht auf der Station)
    python3 -m station anteil-pruefen --datei aufnahme.json --geheim betreiber.geheim --station-pem station.pem
"""
from __future__ import annotations

import argparse
import json
import os
import signal
import sys
import time


def _beenden(*_):
    raise SystemExit(130)


def _leuchten():
    from .licht import Leuchten
    return Leuchten()


def main(argv=None) -> int:
    ap = argparse.ArgumentParser(prog="station", description="Aequitas Iris-Station (Forschung)")
    sub = ap.add_subparsers(dest="befehl", required=True)
    sub.add_parser("licht-test", help="jede LED 5 s an, zum Nachmessen mit dem Multimeter")
    for name in ("kalibrieren-farbe", "kalibrieren-fokus"):
        s = sub.add_parser(name)
        s.add_argument("--konfig", required=True)
    sub.add_parser("schluessel", help="TPM-Schluessel einrichten und oeffentlichen Teil zeigen")
    s = sub.add_parser("aufnehmen")
    s.add_argument("--konfig", required=True)
    s.add_argument("--nonce", required=True)
    s.add_argument("--auge", choices=("rechts", "links"), required=True)
    s.add_argument("--aus", required=True)
    s = sub.add_parser("pruefen")
    s.add_argument("--datei", required=True)
    s.add_argument("--station-pem")
    s = sub.add_parser("messen")
    s.add_argument("--konfig", required=True)
    s.add_argument("--ordner", required=True)
    s.add_argument("--pseudonym", required=True)
    s.add_argument("--auge", choices=("rechts", "links"), required=True)
    s.add_argument("--nr", type=int, required=True)
    s.add_argument("--einwilligung-liegt-vor", action="store_true")
    s = sub.add_parser("auswerten")
    s.add_argument("--ordner", required=True)
    s = sub.add_parser("einlesen", help="Bild eines Referenzgeraets (RAW/PGM 640x480) als Messung ablegen")
    s.add_argument("--ordner", required=True, help="eigener Ordner fuer das Referenzgeraet")
    s.add_argument("--pseudonym", required=True)
    s.add_argument("--auge", choices=("rechts", "links"), required=True)
    s.add_argument("--nr", type=int, required=True)
    s.add_argument("--bild", required=True)
    s.add_argument("--iris-px", type=float, required=True, help="Iris-Durchmesser im Referenzbild (einmal gemessen)")
    s.add_argument("--konfig", help="station.json (fuer merkmal_python); sonst open-iris im selben Python")
    s.add_argument("--einwilligung-liegt-vor", action="store_true")
    s = sub.add_parser("vergleichen", help="Eigenbau gegen Referenzgeraet (MESSPROTOKOLL Teil D)")
    s.add_argument("--eigenbau", required=True)
    s.add_argument("--referenz", required=True)
    s = sub.add_parser("installation-pruefen", help="liest nur: was laeuft, was fehlt")
    s.add_argument("--konfig")
    s = sub.add_parser("betreiber-schluessel", help="Schluesselpaar fuer einen Betreiber erzeugen")
    s.add_argument("--geheim", required=True)
    s = sub.add_parser("anteil-pruefen", help="Betreiber: eigenen Anteil einer Aufnahme pruefen")
    s.add_argument("--datei", required=True)
    s.add_argument("--geheim", required=True)
    s.add_argument("--station-pem", required=True, help="oeffentlicher Schluessel der Station (Vertrauensanker)")
    a = ap.parse_args(argv)
    signal.signal(signal.SIGTERM, _beenden)   # with-Bloecke schalten die LEDs dann aus

    if a.befehl == "licht-test":
        with _leuchten() as led:
            for name in ("ir_links", "ir_mitte", "ir_rechts", "weiss", "rot"):
                print(f"{name}: 5 s an -- Spannung ueber dem Widerstand messen, NICHT hineinschauen")
                led.setzen(**{name: True})
                time.sleep(5)
                led.setzen(**{name: False})
        return 0

    if a.befehl == "installation-pruefen":
        from . import einrichtung
        from . import konfig as kf
        mp = kf.laden(a.konfig).merkmal_python if a.konfig else ""
        ergebnis = einrichtung.installation_pruefen(mp)
        for name, ok, text in ergebnis:
            print(f"  {'ok    ' if ok else 'FEHLER'}  {name}: {text}")
        return 0 if all(ok for _, ok, _ in ergebnis) else 1

    if a.befehl == "betreiber-schluessel":
        from . import einrichtung
        pub = einrichtung.betreiber_schluessel(a.geheim)
        print(f"Geheimer Teil: {a.geheim} (bleibt bei dir, nie weitergeben, nie auf die Station)")
        print(f"Oeffentlicher Teil fuer station.json: {pub}")
        return 0

    if a.befehl == "anteil-pruefen":
        from . import einrichtung, teilen
        from .ablauf import aufnahme_pruefen
        with open(a.datei, "rb") as f:
            aufnahme = json.loads(f.read(4 * 1024 * 1024))
        with open(a.station_pem, encoding="ascii") as f:
            station_pem = f.read(4096)
        if not aufnahme_pruefen(aufnahme, station_pem):
            print("Signatur UNGUELTIG oder nicht von dieser Station")
            return 1
        geheim = einrichtung.geheim_laden(a.geheim)
        inhalt = aufnahme["inhalt"]
        for e in inhalt["anteile"]:
            try:
                anteil = teilen.entschluesseln(e, geheim, inhalt["nonce"])
            except teilen.TeilFehler:
                continue
            print(f"Anteil {e['index']} fuer {e['betreiber']}: entschluesselt, {anteil.size} Werte")
            anteil.fill(0)
            return 0
        print("Kein Anteil fuer diesen Schluessel in der Aufnahme")
        return 1

    if a.befehl == "schluessel":
        from .signatur import TpmSignierer
        s = TpmSignierer()
        s.einrichten()
        print(s.oeffentlich_pem(), end="")
        return 0

    if a.befehl == "pruefen":
        from .ablauf import aufnahme_pruefen
        with open(a.datei, "rb") as f:
            aufnahme = json.loads(f.read(4 * 1024 * 1024))
        pem = None
        if a.station_pem:
            with open(a.station_pem, encoding="ascii") as f:
                pem = f.read(4096)
        ok = aufnahme_pruefen(aufnahme, pem)
        if ok and pem is None:
            print("Signatur gueltig -- ACHTUNG: ohne --station-pem nur in sich stimmig, nicht von einer bekannten Station")
        else:
            print("Signatur gueltig" if ok else "Signatur UNGUELTIG")
        return 0 if ok else 1

    if a.befehl == "auswerten":
        from . import messung
        print(json.dumps(messung.auswerten(messung.laden(a.ordner)), indent=2))
        return 0

    if a.befehl == "vergleichen":
        from . import messung
        aus = messung.vergleichen(messung.laden(a.eigenbau), messung.laden(a.referenz))
        aus["sollwerte"] = messung.sollwerte(messung.laden_werte(a.referenz), messung.laden_werte(a.eigenbau))
        print(json.dumps(aus, indent=2))
        return 0

    if a.befehl == "einlesen":
        if not a.einwilligung_liegt_vor:
            print("Nur mit schriftlicher Einwilligung der Testperson (--einwilligung-liegt-vor).", file=sys.stderr)
            return 2
        from . import konfig as kf
        from . import messung
        from .einlesen import BildFehler, bild_lesen
        from .merkmal import MerkmalFehler, OpenIris, OpenIrisProzess
        try:
            bild = bild_lesen(a.bild)
        except BildFehler as fehler:
            print(f"Bild: {fehler}", file=sys.stderr)
            return 1
        try:
            python = kf.laden(a.konfig).merkmal_python if a.konfig else None
            merkmal_fn = OpenIrisProzess(python) if python else OpenIris()
            pfad, werte = messung.referenz_einlesen(a.ordner, a.pseudonym, a.auge, a.nr, bild, a.iris_px, merkmal_fn)
        except (MerkmalFehler, ValueError, FileExistsError) as fehler:
            print(f"ABBRUCH: {fehler}", file=sys.stderr)
            return 1
        finally:
            bild[...] = 0   # Bild nicht laenger im Speicher als noetig
        print(json.dumps(werte, indent=2))
        print(f"Merkmal gespeichert: {pfad}  (nach der Auswertung loeschen)")
        return 0

    from . import konfig as kf
    from .kamera import PiKamera
    k = kf.laden(a.konfig)
    kamera = PiKamera(k)
    try:
        if a.befehl == "kalibrieren-farbe":
            from .kalibrieren import farb_gewinne_neu
            with _leuchten() as led:
                led.setzen(ir_links=True, ir_mitte=True, ir_rechts=True)
                for _ in range(3):   # zweimal nachregeln
                    k.farb_gewinne = list(farb_gewinne_neu(kamera.standbild(), tuple(k.farb_gewinne)))
                    kamera.farb_gewinne_setzen(*k.farb_gewinne)
            kf.speichern(k, a.konfig)
            print(f"Farbgewinne (rot, blau) = {k.farb_gewinne}")
            return 0

        if a.befehl == "kalibrieren-fokus":
            from .kalibrieren import bester_fokus, schaerfe_mitte
            messungen = []
            with _leuchten() as led:
                led.setzen(ir_links=True, ir_mitte=True, ir_rechts=True)
                pos = 8.0
                while pos <= 20.0:
                    kamera.fokus_setzen(pos)
                    messungen.append((pos, schaerfe_mitte(kamera.standbild())))
                    print(f"  {pos:5.1f} dpt: Schaerfe {messungen[-1][1]:.1f}")
                    led.setzen(ir_links=True, ir_mitte=True, ir_rechts=True)   # Notaus-Zeitgeber erneuern
                    pos += 0.5
            best, rand = bester_fokus(messungen)
            k.fokus_dioptrien = best
            kf.speichern(k, a.konfig)
            print(f"Fokus = {best} dpt" + ("  (am Rand der Suche: Abstand pruefen!)" if rand else ""))
            return 0

        from .ablauf import Abbruch, aufnehmen, erfassen
        from .merkmal import OpenIris, OpenIrisProzess
        merkmal_fn = OpenIrisProzess(k.merkmal_python) if k.merkmal_python else OpenIris()

        if a.befehl == "aufnehmen":
            from .signatur import TpmSignierer
            try:
                aufnahme = aufnehmen(kamera, _leuchten(), merkmal_fn, TpmSignierer(), k, a.nonce, a.auge)
            except Abbruch as fehler:
                print(f"ABBRUCH ({fehler.stufe}): " + "; ".join(fehler.gruende), file=sys.stderr)
                return 1
            fd = os.open(a.aus, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
            with os.fdopen(fd, "w", encoding="utf-8") as f:
                json.dump(aufnahme, f, indent=2)
            print(f"Aufnahme gespeichert: {a.aus}")
            return 0

        if a.befehl == "messen":
            if not a.einwilligung_liegt_vor:
                print("Nur mit schriftlicher Einwilligung der Testperson (--einwilligung-liegt-vor).", file=sys.stderr)
                return 2
            from . import messung
            try:
                m, werte = erfassen(kamera, _leuchten(), merkmal_fn, k, a.auge)
            except Abbruch as fehler:
                print(f"ABBRUCH ({fehler.stufe}): " + "; ".join(fehler.gruende), file=sys.stderr)
                return 1
            pfad = messung.speichern(a.ordner, a.pseudonym, a.auge, a.nr, m, dict(werte, geraet="eigenbau"))
            print(json.dumps(werte, indent=2))
            print(f"Merkmal gespeichert: {pfad}  (nach der Auswertung loeschen)")
            return 0
    finally:
        kamera.schliessen()
    return 2


if __name__ == "__main__":
    sys.exit(main())
