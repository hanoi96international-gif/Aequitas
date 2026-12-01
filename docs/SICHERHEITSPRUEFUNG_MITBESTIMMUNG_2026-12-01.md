# Sicherheitsprüfung: Mitbestimmung Stufe 1 (01.12.2026)

Eigene Prüfung des Diffs nach AGENTS.md (Konsens, Unterschriften, Netzwerk-Eingänge), getrennter Durchgang.
Gegenstand: `x/humanity/keeper/mitbestimmung.go` und seine Einbindung (`block.go`, `block_tauglich.go`,
`state.go`, `snapshot.go`, `checkpoint_tx.go`, `quanten_noten_tabelle.go`, `api.go`), Stand Commit `22eb3f8`
(Zweig `claude/handover-second-validator-8uibye`, kein PR). Behoben in `eb1ed83`. Die Funktion schläft weiter
(`mitbestimmungAbUnix` = MaxInt64); keine Wirkung auf laufende Knoten.

Sobald es einen PR gibt, gehört diese Prüfung als Kommentar dorthin.

## Befunde

| # | Schwere | Befund | Folge | Behoben |
|---|---|---|---|---|
| 1 | **hoch** (Konsens) | Der Leiter nahm Fragen, Unterstützungen und Stimmen mit `time.Now()` an und wandte sie sofort an; die anderen Knoten spielten sie mit der **Blockzeit** nach. `Gestellt`, `Beginn`/`Ende`, der Verfall nach 30 Tagen und das Aufräumen hingen an dieser Zeit. | (a) Jede angenommene Frage ergab beim Leiter ein anderes Register als bei allen anderen → StateRoot-Abweichung schon im Normalfall. (b) Eine Stimme in der letzten Sekunde: beim Leiter gültig, beim Nachspielen „beendet“ → der ganze Block wird abgelehnt (im strengen Modus Stillstand). Genau dieses Muster hatte früher die Grundeinkommens-Runde (Audit P0 #4). | Ja: Bezugszeit in `DistributionAt`, vom Leiter bei der Annahme gesetzt; **jede** zeitabhängige Entscheidung rechnet mit ihr. Die Blockzeit prüft nur das Fenster (Bezugszeit höchstens 5 min nach, 1 h vor dem Block; Unterschrift ebenso gegen die Bezugszeit), auch in `auftragsFenster`/`blockTauglich`. |
| 2 | mittel (Verfügbarkeit) | Lesegrenze des Registers: 20 × (400/7 + 1) = 1.160 Fragen. Erreichbar sind 20 × 59 = 1.180 (je offenem Platz 58 beendete Fragen à ≥ 7 Tage in 407 Tagen + eine neue). | Ein gültiger, voller Zustand wäre beim Start oder Snapshot-Import „unlesbar“ → Knoten hält an. Braucht ~400 Tage Dauerlast, aber jeder Mensch kann dazu beitragen. | Ja: Grenze 1.180 (`fragenRegisterHoechstens`) und **beim Einfügen erzwungen** – der Zustand kann die Lesegrenze nie überschreiten. Ebenso `gestelltHoechstens`. |
| 3 | niedrig (öffentlicher Eingang) | `GET /api/mitbestimmung?id=…&seite=N`: `N × 100` lief bei riesigem N über (negativ) → Panik beim Schneiden (vom HTTP-Server abgefangen). Die Fragenliste kam ungeteilt (bis ~1,4 MB), der Entwurf verlangt Seiten ≤ 100. | Abbruch einzelner Anfragen, unnötige Last. | Ja: Seitenzahl geklemmt; Liste seitenweise (≤ 100, laufende zuerst, `gesamt`). |

## Geprüft ohne Befund

- **Unterschriften:** Jede Art hat eine eigene Kopfzeile („Frage stellen“, „Frage unterstuetzen“, „Stimme (oeffentlich)“),
  enthält Adresse, Fragen-ID bzw. Text-Hash, Wahl und Zeit → keine Wiederverwendung zwischen Arten oder Fragen. Der
  Titel kann keine Zeilenumbrüche einschmuggeln (`normText` macht Steuerzeichen zu Leerzeichen, Gleichheit verlangt).
- **Wiederholung:** gleiche Frage = gleiche ID → „doppelt“; Unterstützung doppelt → abgelehnt; ältere oder gleich alte
  Stimme ersetzt keine neuere (`z <= alt.Z`); nach einer Stunde ist jede Unterschrift verbraucht.
- **Nur Menschen:** `IsHuman` beim Nachspielen; Unternehmen/freie Adressen abgelehnt (Test).
- **Grenzen:** 20 offene Fragen, 1 offene + 3 je Jahr je Mensch, 10 Unterstützungen, 10 Änderungen je Stimme,
  50.000 Stimmen/Unterstützungen, Körper ≤ 8 KiB, Burst je IP, Register ≤ 32 MiB beim Lesen.
- **Fail-closed:** jede Abweichung → Befund, nie angewandt; strenger Modus lehnt den Block ab. Unlesbares Register →
  Knoten hält an (bewusst, wie bei den anderen Registern).
- **Rückroll, Snapshot, Checkpoint, StateRoot:** Register in `blockRollbackSnapshot`, `registerSicherung`, Export/Import,
  Resync (leeren, wenn nicht im Snapshot), `pruefeSnapshotKonfig`; StateRoot nur, wenn nicht leer (bisherige Wurzeln
  byte-gleich, Test).
- **Kein Geld:** alle drei Arten `geldNurGutschrift` in `kein_entzug_test`.

## Bekannt und bewusst offen (Entwurf Abschnitt 7)

- Stimmen sind **öffentlich** (Stufe 1); Stimmenkauf ist nachprüfbar. Gegenmittel nur „änderbar bis zum Ende“.
  Geheime Wahl erst Stufe 2.
- **Keine Registrierungszeit** im Konsenszustand: wer kurz vor Schluss Mensch wird, darf abstimmen. So stark wie der
  Personennachweis.
- Ein **böswilliger Leiter** kann die Bezugszeit um bis zu eine Stunde zurückdatieren (z. B. eine Stimme knapp nach
  dem Ende noch annehmen). Das Fenster ist dasselbe wie bei allen Aufträgen mit Nachweis; mit einem einzigen Leiter
  ist das heute ohnehin Vertrauenssache.
- **Leistung:** Das Register wird je Auftrag ganz kopiert, kodiert und geschrieben (bis einige MB bei 50.000 Stimmen).
  Für Stufe 1 tragbar; darüber eigene Tabelle (wie Quantengeld W).
- `schwelle()` nutzt die Zahl der Menschen beim Nachspielen; das setzt – wie überall – voraus, dass Registrierungen
  in derselben Reihenfolge im Block stehen, in der sie angenommen wurden.

## Tests (Missbrauch)

`mitbestimmung_test.go`: `AnnahmeGleichNachspielen` (Leiter gegen Nachspieler, auch Stimme in der letzten Sekunde mit
Block nach dem Ende und Unterstützung kurz vor dem Verfall), `EndpunktSetztBezugszeit` (über den echten Endpunkt und
den Ausgang), `BezugszeitMissbrauch` (fehlend, zurück-/vorausdatiert, alte Unterschrift, vor dem Stichtag),
`RegistergrenzeBeimEinfuegen`, `ListeSeitenweise` (Überlauf). Mutationsprobe: 11 eingebaute Fehler, alle erkannt.
`go test ./x/humanity/...` und `go test -race` (Mitbestimmung, Annahme gegen Nachspielen, Blockzeit) grün.

## Vor dem Freischalten

Alle Knoten ausgerollt; Stichtag `mitbestimmungAbUnix` ≥ Ausrollen + Puffer (eigener PR, eigene Prüfung);
App-Seite (`app/mitbestimmung.tsx`, App-Zweig `claude/trusting-johnson-ixavz5`) im Release.
