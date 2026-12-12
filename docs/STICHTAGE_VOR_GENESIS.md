# Stichtage vor der Genesis – erreichbar oder tot?

> **Seit dem 12.12.2026 steht alles Offene in `docs/OFFEN.md`** (die eine Liste für alle vier
> Repos). Diese Datei bleibt als Quelle (Befund und Einzelheiten); was aus ihr offen ist, steht
> dort: Nr. 116.

Stand 02.12.2026. Gehört zu `docs/ANALYSE_UEBERBLICK_2026-12-02.md`, Befund M2.

Die laufende Kette beginnt am **15.11.2026, 16:00 UTC** (`genesis.json`,
1794758400). Jede Regel, deren Stichtag davor liegt, gilt für diese Kette seit
Block 1. Der Zweig „vor dem Stichtag“ ist dann toter Code. Es sei denn, ein
Zeitstempel aus einer Transaktion kann ihn noch auslösen. Das wäre eine
**Herabstufung von außen**: alte, schwächere Regeln für einen neuen Block.

Die Analyse nannte 12 solche Stichtage. Gezählt mit
`grep -E "[a-zA-Z]+AbUnix\s+(int64\s+)?=\s*[0-9]{10}"` sind es **23**.

## Ergebnis

**Keiner der 23 lässt sich herabstufen.** Jede Zeit, mit der eine dieser Regeln
gefragt wird, ist eine von vier Arten:

| Art | Warum sicher |
|---|---|
| **Blockzeit** | Jeder Block liegt nach der Genesis. Die Zeitstempelprüfung gilt seit dem 30.09.2026. |
| **Annahmezeit** (`nowUnix()` beim Annehmen) | Die eigene Uhr des Knotens, nicht von außen wählbar. |
| **Abweisen davor** | Liegt die Zeit vor dem Stichtag, wird abgewiesen, nicht die alte Regel angewandt. |
| **An die Blockzeit gebunden** | Buchungszeit höchstens 7 Tage vor und 60 s nach dem Block, sonst gilt die Blockzeit (`buchZeitBeimNachspielen`). Rundenzeiten höchstens ±10 min neben dem Block (strenger Modus seit 01.11.2026). Registrierungszeit höchstens 1 Tag davor. |

## Einzeln

Datum = Stichtag (UTC). Zeitquelle = womit die Regel beim Nachspielen gefragt wird.

| Konstante | Datum | Zeitquelle beim Nachspielen | Art |
|---|---|---|---|
| `wirtschaftAktivAbUnix` | 26.09. 15:00 | Buchungszeit (geklemmt), Rundenzeit, Blockzeit | gebunden |
| `signierteUeberweisungenAbUnix` | 26.09. 20:00 | Blockzeit; Annahmezeit | Blockzeit |
| `zeitstempelPruefungAbUnix` | 30.09. 00:00 | Blockzeit (`syncGeschichte`) | Blockzeit |
| `unternehmenVerzeichnisAbUnix` | 03.10. 12:00 | Anwendungszeit; davor Fehler | abweisen |
| `rundenZeitStrengAbUnix` | 07.10. 00:00 | Blockzeit | Blockzeit |
| `swapMikroAbUnix` | 07.10. 00:00 | Buchungszeit (geklemmt) | gebunden |
| `umlaufMitLPAbUnix` | 07.10. 00:00 | Rundenzeit = Zeit der Rundenmarke | gebunden |
| `chainIDWechselAbUnix` | 18.10. 00:00 | Blockzeit | Blockzeit |
| `fromSyncStrengAbUnix` | 18.10. 00:00 | Blockzeit; Annahmezeit | Blockzeit |
| `validatorRegisterAbUnix` | 18.10. 12:00 | Blockzeit (`bekannteTxArt`) | Blockzeit |
| `erzeugerSchnittAbUnix` | 28.10. 10:00 | Checkpoint-Zeit: davor Fehler; Validator-Runde: ±10 min, davor Abweichung | abweisen / gebunden |
| `registerLeserAbUnix` | 28.10. 10:00 | Blockzeit; `issuedAt` davor Fehler; Beweiszeit nur innerhalb der Frist W | abweisen / gebunden |
| `lebensnachweisAbUnix` | 01.11. 00:00 | Blockzeit, Rundenzeit, Registrierungszeit | gebunden |
| `nachrechnenStrengAbUnix` | 01.11. 00:00 | Blockzeit | Blockzeit |
| `verifierRegisterAbUnix` | 07.11. 17:00 | Blockzeit | Blockzeit |
| `gleichgewichtAktivAbUnix` | 07.11. 18:00 | Buchungszeit (geklemmt, höchstens 7 Tage vor einem Block nach dem 15.11.), Rundenzeit | gebunden |
| `bescheinigungRegisterAbUnix` | 08.11. 18:00 | Blockzeit | Blockzeit |
| `umzugAbUnix` | 08.11. 18:00 | Blockzeit (`bekannteTxArt`), Rundenzeit | Blockzeit / gebunden |
| `umzugCodeRegelnAbUnix` | 09.11. 18:00 | Zeit der Transaktion: vor dem Stichtag datiert und danach im Block = abgewiesen | abweisen |
| `umzugNurLetzterCodeAbUnix` | 12.11. 18:00 | wie darüber | abweisen |
| `pqUeberweisungAbUnix` | 14.11. 22:00 | Blockzeit | Blockzeit |
| `pqZusageAbUnix` | 14.11. 22:00 | Zeit der Zusage: davor nie gültig | abweisen |
| `quantenGeldAbUnix` | 15.11. 13:15 | Blockzeit; Annahmezeit | Blockzeit |

Die Fundstellen stehen in den Dateien der jeweiligen Konstante und in
`block_tauglich.go` (Zeitfenster je Transaktionsart).

## Was daraus folgt

- **Kein Sicherheitsfehler.** Die alten Zweige sind für diese Kette nicht
  erreichbar.
- **Entfernen lohnt trotzdem** (weniger Code für jede Prüfung), aber nur in
  kleinen Schritten, je Stichtag ein PR. Zu jedem Schritt gehören:
  1. der alte Zweig und die Konstante samt `…Override`,
  2. der Deploy-Wächter `.github/neustart/…-nicht-verpasst.sh`, sein Test in
     `scripts/` und seine Zeile in `ci.yml`. Bleibt der Wächter stehen, liest er
     eine Konstante, die es nicht mehr gibt, und hält jeden Deploy an,
  3. das Feld in `/api/status`, wenn die App es liest (zum Beispiel
     `umzug.aktiv_ab`), und Tests, die das alte Verhalten prüfen.
- **Nachweis vor dem Merge:** Die echte Kette ab Block 1 mit dem neuen Code
  nachspielen und dieselbe StateRoot erhalten (`nachrechnen-beobachter`). Das
  geht nur auf dem Server, nicht aus einer Sitzung heraus.
- Regel 1 der AGENTS.md (keine neuen Stichtage) gilt auch hier: Entfernen ja,
  ersetzen durch einen neuen Stichtag nein.
