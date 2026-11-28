"""Feste Obergrenzen. Werden nie fuer Messungen oder Bequemlichkeit gelockert."""

MAX_BILD_BREITE = 4608
MAX_BILD_HOEHE = 2592
MAX_STANDBILDER = 8            # Bilder je Aufnahme-Versuch
MAX_SERIE_S = 3.0              # Dauer der Reflex-Serie
MAX_SERIE_BILDER = 300         # Bilder je Reflex-Serie
MAX_LICHT_AN_S = 10.0          # Notaus: keine LED bleibt laenger an
MIN_BETREIBER = 3              # MPC: mindestens drei unabhaengige Betreiber
MAX_BETREIBER = 7
MAX_KONFIG_BYTES = 64 * 1024
MAX_MERKMAL_BITS = 65536
MAX_PROZESS_S = 30.0           # Frist fuer tpm2-tools-Aufrufe
MAX_MERKMAL_S = 180.0          # Frist fuer den open-iris-Hilfsprozess (Pi, erster Lauf)
NONCE_MUSTER = r"[0-9a-f]{32,128}"   # Sitzungs-Nonce (z. B. drand-Runde); nur mit re.fullmatch pruefen
