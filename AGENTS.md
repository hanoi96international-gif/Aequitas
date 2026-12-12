# Hardhat + viem project

## Project layout

```
contracts/        Solidity source files (*.sol) and unit tests (*.t.sol)
test/             TypeScript integration tests and Solidity unit tests (*.sol)
ignition/         Hardhat Ignition deployment modules
scripts/          Standalone scripts run with `hardhat run`
hardhat.config.ts
```

## Working in this project

When writing or modifying tests, configuring `hardhat.config.ts`, or interacting with the network from TypeScript, invoke the **`hardhat`** skill. It covers Solidity and TypeScript testing, how to choose between them, `forge-std` cheatcodes, the `network.create()` API, `networkHelpers`, and the compile-then-typecheck workflow. The skill itself points to the matching `hardhat-toolbox-*` skill for toolbox-specific guidance (clients, contract interaction, assertions).

## Docs

- Hardhat 3 — https://hardhat.org/llms.txt
- viem — https://viem.sh/llms.txt

## Uebergabe zwischen Sitzungen

Zu Beginn jeder Sitzung `docs/OFFEN.md` lesen und dort weitermachen. Das ist seit dem
12.12.2026 die **einzige** Liste offener Punkte fuer alle vier Repos: Auftraege des
Betreibers, Lage, Reihenfolge der Arbeit, was nur der Betreiber tun kann (jeder Punkt
mit Datum und Status), Umbau auf Quantengeld, Fehler im Code, Arbeitsweise. Die Datei
wird der Reihe nach abgearbeitet (Reihenfolge: Abschnitt 3, auf das Quantengeld
ausgelegt) und in jeder Sitzung aktualisiert, bis alles abgearbeitet ist: nach jedem
Merge und jedem groesseren Schritt aendern und committen/pushen, damit ein Abbruch am
Nutzungslimit nichts verliert (offene PRs, lokale Arbeit, naechste Schritte).

> Betreiber, 12.12.2026 abends: „Dieses dokument muss der Reihe nach abgearbeitet
> werden und immer aktuell bleiben“

Jeder offene Punkt steht dort genau einmal, mit einer festen Nummer. Was erledigt
ist, wandert nach `docs/archiv/`. Keine weiteren Listen offener Punkte anlegen.
Abschnitt 2 (Lage) haelt nur den aktuellen Stand, hoechstens etwa 40 Zeilen. Die
fruehere Grenze der Uebergabe (etwa 150 Zeilen) entfaellt, weil die eine Liste
alles Offene traegt.
`docs/SITZUNG_UEBERGABE.md` und `docs/BETREIBER_LISTE.md` verweisen nur noch dorthin.

## Pruefbarkeit — Feature-Stopp im Kern (seit 02.12.2026)

Grund: `docs/ANALYSE_UEBERBLICK_2026-12-02.md`. Der Code waechst schneller, als ihn
ein Mensch pruefen kann, und bisher haben ihn nur KI-Durchgaenge geprueft. Diese
Regeln gelten, bis eine **externe, menschliche Pruefung** des Konsens-Kerns
abgeschlossen ist. Aufheben oder eine Ausnahme machen kann nur der Betreiber, mit
ausdruecklichen Worten im Gespraech. Die Ausnahme steht dann woertlich im PR.

**Kern** heisst: `x/humanity/keeper`, `x/humanity/{mpc,wal,bereiche,secp}`,
`cmd/aequitasd`, `contracts/`, `genesis.json`.

1. **Keine neuen Funktionen im Kern:** keine neuen Stichtage, Transaktionsarten oder
   zustandsaendernden Endpunkte. Erlaubt sind Fehler- und Sicherheitskorrekturen,
   Tests, Doku, das Loeschen von totem Code und Vereinfachungen mit
   Gleichwertigkeitsnachweis. Forschung (Quantengeld, Iris, ...) bleibt in
   `forschung/` oder schlafend.
2. **Merge nur mit gruener, fertiger CI.** Nie mergen, solange eine Pruefung laeuft
   oder rot ist. `main` bekommt Aenderungen nur ueber PRs (`docs/github/MAIN_SCHUTZ.md`).
3. **Kern-PRs einzeln und mit Abkuehlzeit:** hoechstens ein Kern-PR pro Tag,
   gemergt fruehestens am Kalendertag nach dem Oeffnen, nie mit anderen gebuendelt.
   Richtwert: hoechstens etwa 400 geaenderte Zeilen im Kern; Groesseres in Schritte
   teilen.
4. **Die Sicherheitspruefung macht eine andere Sitzung** als die, die den Code
   geschrieben hat (frischer Kontext, nur Diff und betroffene Dateien). Der
   Kommentar nennt das. Eine KI-Pruefung ist trotzdem nicht unabhaengig; sie
   ersetzt die externe Pruefung nicht.
5. **Kommentare beschreiben, was der Code tut.** Wer Verhalten aendert, passt die
   Kommentare an derselben Stelle im selben PR an. Keine Verweise auf
   Zeilennummern in Kommentaren.

## Sicherheit — Launch-Massstab (gilt fuer jede Aenderung)

Die Beta laeuft unter Launch-Bedingungen: echte Nutzer, echte Werte. Sicherheit
wird beim Bauen beruecksichtigt, nicht hinterher geprueft. Vor dem ersten
Code-Zeichen einer Aenderung werden diese Fragen beantwortet, und die Antworten
stehen im PR unter **Sicherheit**:

1. **Wer erreicht diesen Code?** Oeffentliches RPC/HTTP, Peer (P2P, Block-Push),
   nur ein berechtigter Validator, nur der Betreiber? Alles, was von aussen
   kommt, ist feindlich, bis es geprueft ist — auch Bloecke von Peers.
2. **Was ist begrenzt?** Jede Schlange, Map, Goroutine-Zahl, Nutzlast und jede
   Wartezeit hat eine feste Obergrenze. Kein Eingang darf Speicher, CPU,
   Verbindungen oder Sperren ohne Grenze binden.
3. **Was passiert im Fehlerfall?** Sicherheitspruefungen schliessen ab
   (fail-closed). Ein Fehler darf nie dazu fuehren, dass eine Signatur-,
   Nonce-, Deckungs- oder Berechtigungspruefung uebersprungen wird.
4. **Bleibt jede Pruefung bei jedem Knoten?** Signaturen, Nonces, Deckung,
   StateRoot prueft jeder Knoten selbst. Optimierungen duerfen Pruefungen
   verschieben oder parallelisieren, nie weglassen oder einem Peer glauben.
5. **Missbrauchstest:** zu jeder neuen Pruefung oder Grenze ein Test, der den
   Angriff zeigt (Faelschung, Wiederholung, Ueberlauf, fremder Absender) —
   nicht nur der Gutfall.

Feste Regeln:

- Schutzgrenzen (Rate-Limits, Inflight-/Rueckstau-Grenzen, Groessenlimits,
  SSRF-Schutz) werden nie fuer Messungen oder Bequemlichkeit gelockert.
- Kein Test wird uebersprungen, abgeschaltet oder abgeschwaecht, um gruen zu
  werden. Nebenlaeufiger Code muss unter `go test -race` gruen sein.
- Keine Geheimnisse (Schluessel, Tokens, Passwoerter) in Code, Logs,
  Workflows oder Fehlermeldungen. Workflows bekommen nur die Rechte, die sie
  brauchen.
- Neue Abhaengigkeiten nur mit Begruendung; `govulncheck` im CI muss gruen sein.
- Aenderungen an Konsens, Signaturen, Kontostaenden, Contracts oder
  Netzwerk-Eingaengen bekommen vor dem Merge eine eigene Sicherheitspruefung
  des Diffs (getrennter Durchgang, Ergebnis als PR-Kommentar).
