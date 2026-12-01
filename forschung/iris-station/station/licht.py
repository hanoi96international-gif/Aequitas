"""LED-Steuerung mit Notaus.

Die Hardware ist so ausgelegt, dass selbst Dauerlicht unter dem Grenzwert der
Augensicherheit bleibt (BAUANLEITUNG Abschnitt 9). Trotzdem gilt hier:
- jede LED geht nach hoechstens MAX_LICHT_AN_S von selbst aus (Zeitgeber),
- beim Verlassen des with-Blocks (auch bei Fehlern) gehen alle aus,
- unbekannte LED-Namen werden abgewiesen.
"""
from __future__ import annotations

import threading
from typing import Callable, Protocol

from . import grenzen

# Belegung laut BAUANLEITUNG Abschnitt 3 (2 Kameras, 3 IR-LEDs; alle ausserhalb der TPM-Pins 17-26)
PINS = {"ir_links": 17, "ir_mitte": 27, "ir_rechts": 22, "weiss": 5, "rot": 23}


class Ausgang(Protocol):
    def on(self) -> None: ...
    def off(self) -> None: ...


def gpio_ausgang(pin: int) -> Ausgang:
    from gpiozero import DigitalOutputDevice  # noqa: PLC0415  (nur auf dem Pi)
    return DigitalOutputDevice(pin, initial_value=False)


class Leuchten:
    def __init__(self, ausgang: Callable[[int], Ausgang] = gpio_ausgang, pins: dict | None = None,
                 max_an_s: float = grenzen.MAX_LICHT_AN_S):
        self._pins = dict(PINS if pins is None else pins)
        if not 0 < max_an_s <= grenzen.MAX_LICHT_AN_S:
            raise ValueError("max_an_s ausserhalb der Grenze")
        self._max = max_an_s
        self._aus = {name: ausgang(pin) for name, pin in self._pins.items()}
        self._an: dict[str, bool] = {name: False for name in self._pins}
        self._uhr: dict[str, threading.Timer] = {}
        self._sperre = threading.Lock()
        self.alle_aus()

    def __enter__(self) -> "Leuchten":
        return self

    def __exit__(self, *_exc) -> None:
        self.alle_aus()

    def ist_an(self, name: str) -> bool:
        with self._sperre:
            return self._an[name]

    def setzen(self, **zustand: bool) -> None:
        for name in zustand:
            if name not in self._aus:
                raise ValueError(f"unbekannte LED {name!r}")
        with self._sperre:
            for name, an in zustand.items():
                alt = self._uhr.pop(name, None)
                if alt is not None:
                    alt.cancel()
                if an:
                    self._aus[name].on()
                    self._an[name] = True
                    t = threading.Timer(self._max, self._notaus, args=(name,))
                    t.daemon = True
                    self._uhr[name] = t
                    t.start()
                else:
                    self._aus[name].off()
                    self._an[name] = False

    def _notaus(self, name: str) -> None:
        with self._sperre:
            self._aus[name].off()
            self._an[name] = False
            self._uhr.pop(name, None)

    def alle_aus(self) -> None:
        with self._sperre:
            for name, aus in self._aus.items():
                t = self._uhr.pop(name, None)
                if t is not None:
                    t.cancel()
                aus.off()
                self._an[name] = False
