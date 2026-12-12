## Was

**Die eine Liste.** Alles, was offen ist, steht ab jetzt in **einer** Datei: `docs/OFFEN.md`. Sie ersetzt die Übergabe (`docs/SITZUNG_UEBERGABE.md`), die Betreiberliste (`docs/BETREIBER_LISTE.md`) und die alte `docs/OFFEN.md`, dazu das Offene aus allen älteren Listen. Nur Doku, kein Code.

Auftrag des Betreibers (12.12.2026 abends, wörtlich): „Denk dran es soll nur noch ein Übergabe Dokument geben und nicht so viele wie jetzt“; „Die Fehlerbeseitigung muss komplett auf das Quantengeld ausgelegt werden“; „Also wenn Betreiber, offen, Übergabe zu einem Dokument zusammen gelegt werden muss wirklich alles up To Date sein und in jeder Sitzung aktualisiert werden bis alles abgearbeitet ist“; „Bitte mach das komplett gründlich“. Davor am 12.12.: „Es muss eine List geben die immer aktuell ist und wo alle offenen Punkt und Fehler aufgelistet sind“; „Ja, alles in eine (Empf.)“; „Wirklich alle Listen zusammenfassen in eine“.

Aufbau der neuen `docs/OFFEN.md`:

- **Regeln für diese Datei:** jede Sitzung liest sie zuerst und hält sie aktuell, bis alles abgearbeitet ist; jeder offene Punkt genau einmal, mit fester Nummer; Verweise im Code auf „`OFFEN.md`, Zeile N“ heißen hier Nr. N (Archiv mit gleichen Zeilennummern).
- **1. Aufträge des Betreibers** (Wortlaut) und was daraus folgt.
- **2. Lage** (Kette, App, Schutz, Sitzung, offene PRs, Fälliges).
- **3. Reihenfolge der Arbeit, auf Quantengeld ausgelegt.** Jeder Fehler hat eine Spalte **Bezug**: *Quantengeld* (im Quantengeld selbst), *trägt* (Kern, auf dem es läuft und der bleibt), *klassisch* (nur secp256k1, EVM, WalletConnect; fällt mit QK8 und QA4 weg, wird bis dahin bei Sicherheit oder Verfügbarkeit behoben), *Umfeld* (Tests, CI, Lieferkette, Bau, Biometrie). Fixes in Code, den ein Schritt des Umbaus ohnehin neu baut, kommen in diesen Schritt (65 → QK1/QK2, 121 → QK1, 88 → QK7, 68 → QA4). Schritte 0 bis 8; jede offene Nummer ist genau einem Schritt zugeordnet (fett).
- **4. Nur der Betreiber:** die Betreiberliste mit gleichen Nummern (A2 bis F14), erledigte nur im Archiv. Neu: **A16** (Reste, die nur auf dem Server sichtbar sind, aus „Betrieb – bei dir“ und `OPEN_TASKS.md`), **E19** (Deploy nach #805 freigeben). Ergänzt: C3 (Testbetrieb, Reihenfolge des Wechsels auf echte Daten), E2 (Kalibrierung, `MPC_REQUIRED`), E9 (Deploys seit dem 11.12.), E11 (Lage seit F12, Vorschlag Weg A), F11 (am 12.12. nachgesehen: noch der alte Text), F14 (beantwortet, Lesart der Sitzung; zum Widersprechen). D6 erledigt (Patch `wurzel-wettlauf` nicht mehr nötig, #762).
- **5. Umbau auf Quantengeld:** QA1 bis QA4, QK1 bis QK8, Stand je Schritt; was gesagt werden darf.
- **6. Fehler im Code:** die offenen Zeilen der alten Tabelle, gleiche Nummern, mit Bezug und Wer.
- **7. Weitere offene Punkte** ab Nr. 109 (bis 132; neu aus Übergabe, `forschung/quantengeld/OFFEN.md`, `OPEN_TASKS.md`, Chain-ID-Wechsel, Checkpoint-Fahrplan, Pilot Weg B, biometric #73).
- **8. Angehalten und geparkt** (mit den Themenpapieren). **9. Arbeitsweise.** **10. Ältere Listen und wo ihr Offenes jetzt steht.**

Außerdem:

- **Archiv, byte-gleich aus `main` (nach #805):** `docs/archiv/OFFEN_bis_2026-12-12.md`, `docs/archiv/SITZUNG_UEBERGABE_2026-12-12.md`, `docs/archiv/BETREIBER_LISTE_bis_2026-12-12.md`.
- `docs/SITZUNG_UEBERGABE.md` und `docs/BETREIBER_LISTE.md` verweisen nur noch auf `docs/OFFEN.md` (alte Verweise wie „Betreiberliste E7“ gelten weiter, gleiche Nummern).
- **AGENTS.md:** `docs/OFFEN.md` ist die einzige Liste; sie wird in jeder Sitzung aktualisiert, bis alles abgearbeitet ist.
- **Hinweise oben** in den älteren Listen (`ERINNERUNG.md`, `WAS_DU_NOCH_TUN_MUSST.md`, `BETA_BEREITSCHAFT.md`, `LAUNCH_CHECKLISTE.md`, `OPEN_TASKS.md`, `AUFBAU_FAHRPLAN.md`, `STICHTAGE_VOR_GENESIS.md`, `forschung/quantengeld/OFFEN.md`) und Verweise in `UMSTELLUNG.md`, `UEBERGANG.md`, `PILOT_PRAEPARATORINNEN_GESUCHT.md`, `ZWEITER_KNOTEN_GESUCHT.md`, `UMZUG_C1_2026-12-23.md` zeigen auf `docs/OFFEN.md`.

Herkunft: Entwurf der Sitzung `session_01LRJ6s6DHY3xpheQtsmKL3Y` (Commits `3bf00e0`, `3f49b3d` auf `claude/zen-curie-tpcen5`), von dieser Sitzung neu gebaut aus dem Stand von `main` nach #805 und ergänzt (Bezug je Fehler, Abschnitt 3 neu, Abschnitte 4 bis 10 vervollständigt).

## Nachprüfbar

- Archivkopien: `git diff <main>:docs/OFFEN.md HEAD:docs/archiv/OFFEN_bis_2026-12-12.md` und die zwei anderen sind leer.
- Jede offene Nummer der alten Tabelle steht in Abschnitt 6 oder ist dort als „anderswo“ oder „erledigt“ begründet (101, 103, 76); jede offene Nummer ist in Abschnitt 3 genau einem Schritt fett zugeordnet.
- Jeder offene Punkt der alten Betreiberliste steht in Abschnitt 4 mit gleicher Nummer.

## Sicherheit

1. **Wer erreicht diesen Code?** Niemand: nur Markdown in `docs/`, `forschung/` und `AGENTS.md`. Kein Code, kein Workflow, keine Konfiguration.
2. **Was ist begrenzt?** Entfällt (kein Code).
3. **Was passiert im Fehlerfall?** Entfällt. Die Regeln für die Sitzungen (Prüfung, CI, Merge) bleiben unverändert; sie stehen jetzt in `docs/OFFEN.md`, Abschnitt 9, und in AGENTS.md.
4. **Bleibt jede Prüfung?** Ja; es ändert sich keine Prüfung.
5. **Missbrauchstest:** entfällt (keine neue Prüfung oder Grenze). Keine Geheimnisse, keine persönlichen Daten, keine Angriffsanleitung: Die offenen Sicherheitsbefunde stehen so knapp wie bisher (gleicher Wortlaut wie in der alten Tabelle).

Lokale CI-Schritte des Jobs `test` (gofmt, build, vet, `go test ./...`) grün.

## Prüfung

Getrennte Prüfsitzung `session_011TNNxCu5f1ZcP4Vt4eoKzq` (sie hat auch #805 geprüft; Antwort per `send_message`). Ihr Text folgt unverändert als Kommentar, mit Herkunft. Eine KI-Prüfung ersetzt die externe Prüfung nicht.

🤖 Generated with [Claude Code](https://claude.com/claude-code)

https://claude.ai/code/session_011TNNxEtbwdQdwVc6fxGZVM
