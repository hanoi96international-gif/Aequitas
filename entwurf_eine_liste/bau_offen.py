#!/usr/bin/env python3
"""Baut die neue docs/OFFEN.md (das eine Dokument) aus dem Entwurf der Sitzung
vom 12.12. (3f49b3d) und der Tabelle der alten docs/OFFEN.md (Stand main).

Aufruf: python3 bau_offen.py <entwurf_offen.md> <alte OFFEN.md> <ausgabe> <ZEITPUNKT> <SHA805>
"""
import sys

entwurf_pfad, alt_pfad, aus_pfad, zeitpunkt, sha805 = sys.argv[1:6]
E = open(entwurf_pfad, encoding="utf-8").read().split("\n")
ALT = open(alt_pfad, encoding="utf-8").read().split("\n")


def abschnitt(start, ende):
    """Zeilen des Entwurfs von der Überschrift start bis vor die Überschrift ende."""
    i = E.index(start)
    j = E.index(ende) if ende else len(E)
    return E[i:j]


def ersetze(text, alt, neu):
    assert text.count(alt) == 1, alt[:80]
    return text.replace(alt, neu)


# ---------------------------------------------------------------- Kopf, Regeln
KOPF = f"""# Offen – das eine Dokument

**Zuerst lesen.** Stand: 12.12.2026, {zeitpunkt} UTC.

Das ist die **einzige** Datei mit allem, was offen ist, für alle vier Repos (Aequitas,
Aequitas-App, aequitas-biometric-beta, aequitas-proof-server): die Aufträge des Betreibers, die
Lage, die Reihenfolge der Arbeit, was nur der Betreiber tun kann, der Umbau auf Quantengeld, die
Fehler im Code, Geparktes und die Arbeitsweise der Sitzungen. Sie ersetzt seit dem 12.12.2026
`docs/SITZUNG_UEBERGABE.md` und `docs/BETREIBER_LISTE.md` (beide verweisen nur noch hierher) und
alle älteren Listen (Abschnitt 10).

## Regeln für diese Datei

- **Jede Sitzung liest sie zuerst und hält sie aktuell,** bis alles abgearbeitet ist: nach jedem
  Merge, jedem größeren Schritt und vor dem Ende der Sitzung ändern, committen und pushen, damit
  ein Abbruch am Nutzungslimit nichts verliert. Die Zeile „Stand“ oben trägt Datum und Uhrzeit.
- **Jeder offene Punkt steht genau einmal hier** und nirgends sonst als Liste. Andere Dateien
  dürfen Einzelheiten tragen und auf die Nummer verweisen. Eine neue Liste offener Punkte legt
  niemand an, auch nicht in `forschung/` oder in den anderen Repos.
- **Jeder Punkt hat eine feste Nummer**, die sich nie ändert:
  - Betreiberpunkte A1 bis F14 (Abschnitt 4), neue weiter je Gruppe (A17, B3, C7, D7, E20, F15).
  - Schritte des Umbaus QA1 bis QA4 (App) und QK1 bis QK8 (Kern) (Abschnitt 5).
  - Fehler im Code (Abschnitt 6): die Zahl der Zeile, in der der Punkt in der alten
    `docs/OFFEN.md` stand. „Zeile 106“ in Code, PRs und Archiv heißt hier Nr. 106.
  - Weitere Punkte ab Nr. 109, fortlaufend (Abschnitt 7); der nächste freie ist Nr. 133.
- Jeder Fehler trägt in der Spalte **Bezug**, wie er zum Quantengeld steht (Abschnitt 3).
- Spalte **Wer**: wer gerade daran arbeitet (Sitzung, PR). Leer heißt: niemand.
- Erledigt: mit Datum und PR in die Zeile schreiben; beim nächsten Aufräumen ins Archiv
  (`docs/archiv/`). Der Punkt behält seine Nummer.
- Verweise im Code auf `OFFEN.md` mit Zeile, Punkt oder Abschnitt (etwa „Ratenbegrenzung“,
  „Code – danach“, „Punkt 9a“) meinen den Stand vom 12.12.2026, unverändert und mit gleichen
  Zeilennummern in `docs/archiv/OFFEN_bis_2026-12-12.md`. Was davon offen ist, steht hier unter
  derselben Nummer. Ebenso: alte Übergabe `docs/archiv/SITZUNG_UEBERGABE_2026-12-12.md`, alte
  Betreiberliste `docs/archiv/BETREIBER_LISTE_bis_2026-12-12.md`.
"""

# ------------------------------------------------------------- 1. Aufträge
A1 = "\n".join(abschnitt("## 1. Aufträge des Betreibers (Wortlaut)", "Was daraus folgt:"))
A1 += """> 12.12. abends: „Denk dran es soll nur noch ein Übergabe Dokument geben und nicht so viele wie
> jetzt“; „Die Fehlerbeseitigung muss komplett auf das Quantengeld ausgelegt werden“; „Also wenn
> Betreiber, offen, Übergabe zu einem Dokument zusammen gelegt werden muss wirklich alles up To Date
> sein und in jeder Sitzung aktualisiert werden bis alles abgearbeitet ist“; „Bitte mach das
> komplett gründlich“; „Welche Fehler sind noch vorhanden, was muss zum Quantengeld erledigt werden
> einfach alles was noch zu tun ist“

Was daraus folgt:

- **Ziel ist Quantengeld** (Abschnitt 5). **Die Fehlerbeseitigung ist darauf ausgelegt**
  (Abschnitt 3): Jeder Fehler ist danach eingeordnet, wie er zum Quantengeld steht, und danach
  gereiht. Alle Fehler werden behoben, auch die des klassischen Wegs (Auftrag vom 12.12.: „Bei 1
  alle Fehler beheben“); fällt der Weg mit QK8 und QA4 weg, ist ein dann noch offener Fehler mit
  dem Entfernen des Codes behoben.
- **Feature-Stopp im Kern** (AGENTS.md) bis zur externen, menschlichen Prüfung
  (`docs/ANALYSE_UEBERBLICK_2026-12-02.md`). **Ausnahme: der ganze Umbau auf Quantengeld**
  (F12), auch der Tresor für alle (F5), ohne „ein Kern-PR pro Tag“ und ohne Abkühlzeit. Jeder
  Kern-PR des Umbaus zitiert F12.
- **Die Sitzung mergt, was fertig ist** (D5): CI grün und fertig, Prüfkommentar einer anderen
  Sitzung, jeder Befund (auch ein Hinweis) im selben PR behoben und nachgeprüft, Squash mit voller
  SHA. Es bleiben: ein Kern-PR je Thema, etwa 400 Zeilen, Wortlaut der Ausnahme im PR.
- **App bauen:** `build-apk.yml` (`release`) von Hand. Das Signieren gibt der Betreiber frei
  (`app-signatur`), veröffentlicht wird nur auf sein ausdrückliches Wort. Ein neuer Lauf auf
  `aequitas-app` bricht einen laufenden oder wartenden ab (`concurrency` mit `cancel-in-progress`):
  keinen starten, solange einer auf die Freigabe wartet.
- **Dieses Dokument** ist in jeder Sitzung aktuell zu halten, bis alles abgearbeitet ist.
"""

# ------------------------------------------------------------------ 2. Lage
A2 = f"""## 2. Lage

- **Kette** ab Genesis 15.11.2026 16:00 UTC (`aequitas-1926-1794758400`), ein Validator (C1 mit
  `96e4f48` seit 12.12., 06:49 UTC, Go 1.27.5; Lauf 48909404983), ein Vergleichsdienst,
  Coordinator allein. Quantengeld W und S seit 17.11.2026 im Hauptnetz freigeschaltet, das Konto
  im Tresor (ML-DSA-65, `pq_ueberweisung.go`) seit 14.11.2026.
- **App 1.35.7 (80)** veröffentlicht am 12.12., 14:50 UTC (`v1.35.7`, Lauf 48987709812); 1.35.5
  wird nicht veröffentlicht.
- **Geschützt:** `main` (Aequitas) und `aequitas-app` (`docs/github/MAIN_SCHUTZ.md`); biometric
  und proof-server erst mit einem bezahlten Plan (A2).
- **Sitzung:** `session_011TNNxEtbwdQdwVc6fxGZVM`, Zweig `claude/admiring-ptolemy-h4qphg` in allen
  Repos, seit 12.12., 16:38 UTC („Weiter geht's“). Sie führt die Arbeit von
  `session_01LRJ6s6DHY3xpheQtsmKL3Y` (Zweig `claude/zen-curie-tpcen5`) fort, die ihrerseits die
  Kern-Sitzung (`session_013bRLzJ8iMA3n4m8ekjo8Gv`) und die Quantengeld-Sitzung
  (`session_01Y8yGdstEGQkaEyPFoYvXZw`) fortführte; alle drei sind am Nutzungslimit stehen
  geblieben und nicht mehr erreichbar. Prüfsitzung: im PR genannt.
- **Offene PRs:** OFFENE_PRS
- **Fällig:** E19 (Deploy nach #805 freigeben), E9 (der Knoten muss seinen Proxy per Name finden,
  vor dem nächsten Deploy, also jetzt) und E7 (Umzug von C1 am 23.12.; der Ziel-PR ändert
  Kern-Dateien, spätestens am 22.12. öffnen und prüfen lassen, am 23.12. keinen anderen Kern-PR
  mergen; `docs/UMZUG_C1_2026-12-23.md`).
"""

# ------------------------------------------------------- 3. Reihenfolge
A3 = """## 3. Reihenfolge der Arbeit (auf Quantengeld ausgelegt)

**Grundsatz** (Betreiber, 12.12. abends): „Die Fehlerbeseitigung muss komplett auf das Quantengeld
ausgelegt werden“. Die Sitzung setzt das so um (F14):

- **Bezug** jedes Fehlers (Spalte in Abschnitt 6 und 7):
  - **Quantengeld**: im Quantengeld selbst (Register von W und S, Token, Tresor, Quanten-Teil der
    App).
  - **trägt**: Kern, auf dem das Quantengeld läuft und der bleibt (Blöcke, StateRoot, Datenbank,
    Nachspielen, Sperren, Registrierung, Grundeinkommen, Netz).
  - **klassisch**: nur der klassische Weg (Überweisung mit secp256k1, EVM-RPC, WalletConnect),
    der mit QK8 und QA4 wegfällt. Bis dahin ist er live. Auch seine Fehler werden alle behoben
    („Bei 1 alle Fehler beheben“): geht es um Sicherheit oder Verfügbarkeit, mit dem tragenden
    Kern (Schritt 3), sonst in Schritt 4. Fällt der Weg vorher weg, ist der Fehler mit dem
    Entfernen des Codes behoben.
  - **Umfeld**: Tests, CI, Lieferkette, Bau der App, Biometrie.
- **Ein Fix in Code, den ein Schritt des Umbaus ohnehin neu baut, kommt in diesen Schritt**,
  nicht vorher als eigener PR: 65 in QK1 und QK2, 121 in QK1, 88 in QK7, 68 in QA4.
- **Zuerst, was das Quantengeld heute angreifbar macht oder dem Umbau den Boden nimmt** (Schritt
  1), dann der Umbau (Schritt 2) im Wechsel mit dem tragenden Kern (Schritt 3): je ein PR aus 2,
  dann einer aus 3. Immer nur ein PR zur Zeit über den Sitzungszweig.

Jede offene Nummer ist genau einem Schritt zugeordnet (dort **fett**); andere Schritte nennen sie
nur.

0. **Dieses Dokument** (Doku-PR nach #805) und AGENTS.md in App, biometric und proof-server
   (**119**: App #192, biometric #143, proof-server #39).
1. **Quantengeld heute angreifbar, oder Boden für den Umbau** (je ein PR, in dieser Reihenfolge):
   - **106, Teil 2** (#805, in Prüfung): ohne lesbare Schlüssel keine StateRoot.
   - **65 mit E11:** Ein Mensch mit 16 AEQ belegt alle 16 Plätze lebender Token (mit 32 AEQ für W
     und S) und sperrt damit jede weitere Ausgabe, auf dem Hauptnetz, heute. Weil Aequitas nur noch
     Quantengeld ist, sperrt das das Geld selbst. Vorschlag der Sitzung (E11): sofort Weg A (der
     Dienst von C1 zählt je Ausgeber auch die lebenden Token; Kern, Teil des Umbaus, F12), ganz
     behoben mit QK1 (Grenze je Mensch) und QK2 (Laufzeit).
   - **111 (App):** Nach einem Wechsel der Biometrie sind Schlüssel in `expo-secure-store` nicht
     mehr lesbar; das trifft den Tresor und die Token. Vor QA1b.
   - **106, Teil 3:** `GetLastUBIAt` (Lesefehler gleich 0) steuert die Sperre der Verteilung des
     Grundeinkommens, das mit QK6 aus dem Tresor kommt.
   - **107:** Schnellpfad der Registrierung wartet ohne Grenze auf Sperren (`SET LOCAL
     lock_timeout`); die Registrierung gibt mit QK5 das Startguthaben als Token.
   - **108:** Eigene Datenbankfehler beim Nachspielen zählen nicht in die Replay-Mauer.
   - **71 (App):** `deleteWallet` sieht unter iOS nicht nach, ob der Schlüssel weg ist; dasselbe
     gilt für den Tresor (QA1d).
2. **Umbau auf Quantengeld** (Abschnitt 5, Plan vom 11.12.): QA1b/QA1c, QA1d, Kern QK1 (mit
   **121**; behebt 65 ganz), dann QK2 und QK3 mit QA2 und QA3, dann QK4 (braucht die Messung 112)
   und QK5, dann QK6 und QK7 (mit **88**), dann QA4 (mit **68**), zuletzt QK8.
3. **Tragender Kern** (Bezug „trägt“), je ein Kern-PR, im Wechsel mit Schritt 2, in dieser
   Reihenfolge („kalt“: Zeile in `chain_accounts`, nicht in `cs.accounts`; heute lädt der Knoten
   alle Konten, kalt erst ab 5 Mio.):
   - **104** (Bezug klassisch, aber öffentlich und Verfügbarkeit: EVM-Nonce unter der
     Shard-Sperre ohne Frist), **105** (übrige Aufrufer von `dbExecCtx` ohne `cs.mu`).
   - **K6: 59 und 60,** danach **61** (übrige Leser von `cs.accounts`).
   - **49** (vier Tests mit Lesern; im selben PR die Testkommentare, die `OFFEN.md` mit
     Zeilennummer nennen, und `snapshotForRollback` in eine Testdatei, **54**), dann **46, 47, 48**
     (Summen, Grenze der Nullifier, Snapshot aus einem Stand), **34, 35** (Import und Resync, WAL),
     **40, 41** (Commit gescheitert gemeldet, aber geschehen), **115** (Test zur Lücke aus #747).
   - **109** (Konten-Shards), **27** mit **25** (die Wache prüft jede Sperre, auch in `mpc` und
     `wal`), **66** (`pushSchlangen`), **117** (`dbExec()`), **116** (Stichtage vor der Genesis
     entfernen, je Stichtag ein PR).
4. **Klassischer Weg** (Bezug „klassisch“, bis QK8 live): **31 Teil d** und **33** (Upgrade eines
   Contracts, nur V7: erst prüfen, ob der Weg auf der V8-Kette tot ist, dann entfernen statt
   reparieren), **90** (EVM-Speicher, Betreiberweg), **130** (Reste des Chain-ID-Wechsels). 104
   steht wegen der Verfügbarkeit in Schritt 3, 68 kommt mit QA4.
5. **Umfeld,** je ein PR neben dem Kern: **87** (biometric: pip, `torch` und Messlauf mit Hash;
   braucht `download.pytorch.org` in der Umgebung), **62** (Ports der Testskripte), **113** (App:
   Anrede und Begriffe je Sprache), **67** (Expo SDK heben, vor dem 01.03.2027, dann laufen die
   Ausnahmen in `audit-ausnahmen.json` ab).
6. **Vor einem zweiten Erzeuger (E1)** (Gruppe M; wirkt erst mit mehreren Validatoren oder
   Coordinatoren, gehört in den Prüfauftrag): **63, 64** (Buchzeit und Fristen von W und S,
   Abhilfe entworfen, braucht E10), **120** (Zurückhalten von Anteilen bei W), **122**
   (Blockzeit über eigene Blöcke zurückführen?), **123** (Liveness der 120-s-Aufträge), **26, 85,
   91 bis 96, 114**, **131** (Checkpoints, Weg (a)), **132** (Betreiberzugang zur Box); dazu die
   Grundursache 110 (Schritt 7).
7. **Nicht in einer Sitzung lösbar:** **110** (H3, externe Prüfung, D1), **112** (Messung der
   Sammelläufe, braucht ein IBM-Konto), **124** (Pilot auf echten Geräten), **125** (Gerät für
   S3), **127** (Server im echten Netz), **129** (biometric #73, Zwillingsweg; braucht echte
   Aufnahmen, C3).
8. **Hingenommen (R):** **74, 75, 97 bis 100, 128.** Bleiben stehen, bis die externe Prüfung sie
   bestätigt oder ein Fix sie überflüssig macht. **Optional:** **126** (W2e).
"""

# ------------------------------------------------------ 4. Betreiber
A4 = "\n".join(abschnitt("## 4. Nur der Betreiber", "## 5. Umbau auf Quantengeld"))
A4 = ersetze(A4, """an dem der Punkt zuerst aufgeschrieben wurde. Erledigte Punkte bis zum 12.12.2026 (A1, D4, E8, E12
bis E18, F7) stehen nur im Archiv der Betreiberliste. D5 (die Sitzung mergt) und F12 (Ausnahme vom
Feature-Stopp für den Umbau) sind erledigt, bleiben aber hier, weil sie bis heute gelten.""",
"""an dem der Punkt zuerst aufgeschrieben wurde. Erledigte Punkte bis zum 12.12.2026 (A1, D4, E8, E12
bis E18, F7) stehen nur im Archiv der Betreiberliste. Ebenso **D6, erledigt 12.12.2026:** Offen war
dort nur noch der Patch `wurzel-wettlauf`; die Arbeit ist mit #762 gemergt, der Patch wird nicht
mehr gebraucht (die übrigen Patches vom 06.12. kannst du löschen). D5 (die Sitzung mergt) und F12
(Ausnahme vom Feature-Stopp für den Umbau) sind erledigt, bleiben aber hier, weil sie bis heute
gelten.""")
# D6 aus der Tabelle nehmen
A4 = "\n".join(l for l in A4.split("\n") if not l.startswith("| D6 |"))
# A16: Reste aus „Betrieb – bei dir“ und OPEN_TASKS.md
A4 = ersetze(A4, "\n\n### B. Überwachung", """
| A16 | Reste prüfen, die nur auf dem Server sichtbar sind (aus „Betrieb – bei dir“ der alten `OFFEN.md` und aus `OPEN_TASKS.md`, dort nicht abgehakt): (1) Nach dem Deploy von biometric #38 die Coordinator- und Personhood-Schlüssel von proof1 auf der Kette unter deiner Betreiber-Wallet eingetragen oder rotiert (sonst gelten alte Nachweise ohne Datum weiter); (2) `PROOF_SERVER_URLS` und `CHAIN_SERVICE_TOKEN` auf dem Server gesetzt; (3) kein Beobachter (`AEQUITAS_BEOBACHTER=1`) in einem Leitungs-Satz; (4) `MPC_CLIENT_TOKEN` beim Vergleichsdienst eingetragen, `MPC_REQUIRED` bewusst aus (erst nach E2). `BIO_ATTESTATION_MODE` prüft die Wache selbst (rot, wenn nicht `required`). | 12.12.2026 | prüfen | Archiv der alten `OFFEN.md`, Abschnitt „Betrieb – bei dir“; `docs/OPEN_TASKS.md`, Punkte 1 und 5. Ergebnis je Punkt hier eintragen. |

### B. Überwachung""")
# C3: Reihenfolge des Wechsels auf echte Daten (proof-server)
A4 = ersetze(A4, "| C3 | DSGVO-Entscheidung (Phase 2) vor echten Biometriedaten | 29.08.2026 | offen | `ALLOW_REAL_BIOMETRIC_DATA` und `LEGAL_SIGNOFF_DATE`. Unterlagen in `aequitas-biometric-beta/docs/dsgvo/`. |",
"| C3 | DSGVO-Entscheidung (Phase 2) vor echten Biometriedaten | 29.08.2026 | offen | `ALLOW_REAL_BIOMETRIC_DATA` und `LEGAL_SIGNOFF_DATE`. Unterlagen in `aequitas-biometric-beta/docs/dsgvo/`, offene Rechtsfragen dort in `DATENSCHUTZ_PHASE2.md`, Abschnitt 6 (Art. 17 Abs. 3 und die Einmaligkeits-Marke, Rolle eines zweiten Betreibers, DSFA, Einwilligung, Aufbewahrungsdauer). Heute laufen Biometrie und Proof-Server im Testbetrieb (`SERVICE_MODE=test`, `ERWARTETER_BIO_MODUS=test`); das trägt nur, solange Registrierungen keine echten Werte schaffen. Der Wechsel auf echte Daten geht in der Reihenfolge aus `aequitas-proof-server/docs/BIO_MODUS_UMSTELLUNG.md` (Vergleichsdienste, Coordinator, dann `ERWARTETER_BIO_MODUS: real` in `proof-server-ausrollen.yml`). Mit QK5 (Startguthaben als Token) schafft jede Registrierung Wert. |")
# E2: MPC_REQUIRED
A4 = ersetze(A4, "| E2 | Zwei-Personen-Test: dieselbe Person auf zweitem Gerät wird abgewiesen, eine andere kommt durch. Damit die Schwelle kalibrieren | 01.09.2026 | offen | `docs/DOPPELREGISTRIERUNG_TEST.md` |",
"| E2 | Zwei-Personen-Test: dieselbe Person auf zweitem Gerät wird abgewiesen, eine andere kommt durch. Damit die Schwelle kalibrieren | 01.09.2026 | offen | `docs/DOPPELREGISTRIERUNG_TEST.md`. Die Schwelle des Vergleichs ist nie an echten Aufnahmen kalibriert (`MinPairsForCalibration` = 1000 Paare, `x/humanity/mpc/calibrate.go`); erst danach `MPC_REQUIRED=true` (`docs/OPEN_TASKS.md`, Punkt 2). |")
# E19: Deploy nach #805
A4 = ersetze(A4, "\n\n### F. Quantengeld und Geparktes", f"""
| E19 | Entscheiden: den Deploy-Lauf von `deploy-c1.yml` nach dem Merge von #805 freigeben | 12.12.2026 | offen | #805 ändert Kern-Code im Image (`block.go`, `state.go`, `api.go`, `checkpoint_tx.go`, `divergenz_waechter.go`), der Merge startet also einen Lauf, der auf deine Freigabe der Umgebung `produktion` wartet. Freigeben, wenn seine CI grün ist, er auf `main` steht und kein neuerer dahinter wartet (wie E13). Im Log des Jobs `c1` muss „Stand: …“ seinen Commit zeigen und die Nachkontrolle passen. Vorher oder dabei E9 prüfen. Bricht der Lauf ab, bleibt C1 unverändert; schick der Sitzung die Zeile „ABBRUCH …“. |

### F. Quantengeld und Geparktes""")
# E11: Lage seit dem Umbau
A4 = ersetze(A4, "Mit Konsensänderung (Ausnahme vom Feature-Stopp): eine Grenze je Mensch auf der Kette oder eine Laufzeit. Fertig heißt: Du wählst einen Weg oder nimmst das Restrisiko hin. |",
"Mit Konsensänderung (Ausnahme vom Feature-Stopp): eine Grenze je Mensch auf der Kette oder eine Laufzeit. Fertig heißt: Du wählst einen Weg oder nimmst das Restrisiko hin. **Seit dem 11.12.** gilt die Ausnahme für den ganzen Umbau (F12), und der Plan hat eine Grenze je Mensch in QK1 und eine Laufzeit in QK2. Weil Aequitas nur noch Quantengeld ist, sperrt der Befund dann das Geld selbst. Vorschlag der Sitzung: Weg A sofort (ein Kern-PR des Umbaus), Grenze je Mensch mit QK1, Laufzeit mit QK2. |")
# F14: Frage ohne die Schrittnummern des ersten Entwurfs (Abschnitt 3 ist neu gezählt)
A4 = ersetze(A4, "| F14 | Entscheiden: Wie werden die Behebung der Fehler (Abschnitt 3, Schritte 2 und 3) und der Umbau auf Quantengeld (Schritt 4) verzahnt? Vorschlag der Sitzung: erst",
"| F14 | Entscheiden: Wie werden die Behebung der Fehler und der Umbau auf Quantengeld verzahnt? Vorschlag der Sitzung vor deiner Antwort: erst")
# E9: Deploys seit dem 11.12. (gh api, 12.12.)
A4 = ersetze(A4, "Am 11.12. liefen vier Deploys (`5cdb9b6`, `f58eb85` und zweimal `68ca8fe`; E12, E13); steht hier kein Ergebnis, ist die Prüfung weiter fällig. |",
"Seitdem liefen weitere Deploys, zuletzt `96e4f48` am 12.12. (Lauf 48909404983, auf C1 seit 06:49 UTC); steht hier kein Ergebnis, ist die Prüfung weiter fällig. |")
# F11: am 12.12. nachgesehen
A4 = ersetze(A4, "am 09.12.2026 um 21:10 UTC stand dort noch der alte Text, Erinnerung im Gespräch am selben Abend |",
"am 12.12.2026 gegen 17:00 UTC stand dort noch der alte Text (nachgesehen von der Sitzung) |")
# F14: Antwort
A4 = ersetze(A4, "| 12.12.2026 | offen; bis zur Antwort gilt der Vorschlag |",
"| 12.12.2026 | beantwortet 12.12.2026, Lesart der Sitzung. Deine Worte: „Die Fehlerbeseitigung muss komplett auf das Quantengeld ausgelegt werden“. Die Sitzung liest das so: Jeder Fehler wird danach eingeordnet, wie er zum Quantengeld steht (Spalte Bezug), zuerst kommt, was das Quantengeld heute angreifbar macht oder dem Umbau den Boden nimmt, dann der Umbau im Wechsel mit dem tragenden Kern. Behoben werden alle Fehler, auch die des klassischen Wegs (dein Auftrag vom 12.12.: „Bei 1 alle Fehler beheben“): geht es um Sicherheit oder Verfügbarkeit, mit dem tragenden Kern, sonst danach; fällt der Weg vorher weg, mit dem Entfernen des Codes (Abschnitt 3). Meinst du es anders, sag es; dann ändert die Sitzung Abschnitt 3. |")

# ------------------------------------------------------ 5. Umbau
A5 = "\n".join(abschnitt("## 5. Umbau auf Quantengeld", "## 6. Fehler im Code"))
A5 = ersetze(A5, """`forschung/quantengeld/OFFEN.md` (ihre offenen Punkte kommen mit Nr. 118 hierher).""",
"""`forschung/quantengeld/OFFEN.md` (ihre offenen Punkte stehen seit dem 12.12. hier: Nr. 120 bis
127, dazu E10, E11, F1 bis F13).

**Was gesagt werden darf** (gilt für App, Website, Store-Texte und PRs): Heute werden die Token
auf echter Quanten-Hardware vorbereitet und gemessen; vor doppeltem Ausgeben schützt aber die
Kette, nicht die Physik. Also nie „unkopierbar“, „durch Physik geschützt“, „Quanten-Bargeld“ oder
„Quantenwährung“, solange die Stufe das nicht trägt (Weg C, `WEG_C.md`). Quantensichere
Unterschriften heißen „quantensicher“ (`UEBERGANG.md` 6, `ANALYSE.md` 5d).""")
A5 = ersetze(A5, "Nr. 111. | |", "Nr. 111 und 71. Einzelheiten zu QA1b/QA1c: `03fec03` liegt auf `claude/sharp-hamilton-u5hlfu` und nennt die Schritte noch A1b und A1c. | |")
A5 = ersetze(A5, "neue Grenzen (`UMSTELLUNG.md` 3.3, Punkte 1 bis 4; dazu E11). Zuerst im Kern: Ohne Platz für viele Token trägt nichts Weiteres. | offen | |",
"neue Grenzen (`UMSTELLUNG.md` 3.3, Punkte 1 bis 4; dazu E11). Zuerst im Kern: Ohne Platz für viele Token trägt nichts Weiteres. Behebt mit: 65 (Grenze je Mensch), 121 (Register je Zeile). | offen | |")
A5 = ersetze(A5, "| QK7 | Website: Startseite, Explorer mit dem Lebenslauf jedes Tokens, dApp ohne klassische Überweisung. | offen | |",
"| QK7 | Website: Startseite, Explorer mit dem Lebenslauf jedes Tokens, dApp ohne klassische Überweisung. Behebt mit: 88. | offen | |")
A5 = ersetze(A5, "| QA4 | Umzug von WalletConnect in die Wallet der App. | offen | |",
"| QA4 | Umzug von WalletConnect in die Wallet der App. Behebt mit: 68. | offen | |")
A5 = ersetze(A5, "| QA3 | Bezahlen und Empfangen mit Token (braucht QK3). | offen | |",
"| QA3 | Bezahlen und Empfangen mit Token (braucht QK3). Dabei auch Nr. 124 (Benachrichtigung, Hintergrund). | offen | |")
A5 = ersetze(A5, """Reihenfolge (Plan vom 11.12.): QA1 sofort; QK1 zuerst im Kern; dann QK2 und QK3 mit QA2 und
QA3; dann QK4 und QK5; dann QK6 und QK7; zuletzt QK8. Offen beim Betreiber: F13 (was gilt, wenn
beim Senden kein frischer Token da ist), F14, E10, E11, F1, F2, F8 bis F11.""",
"""Reihenfolge (Plan vom 11.12.): QA1 sofort; QK1 zuerst im Kern; dann QK2 und QK3 mit QA2 und
QA3; dann QK4 und QK5; dann QK6 und QK7; zuletzt QK8. Vor QA1b: Nr. 111 (App-PR zur Lese-Lücke
nach einem Wechsel der Biometrie, #796). Offen beim Betreiber: F13 (was gilt, wenn beim Senden
kein frischer Token da ist; bis dahin baut QA1 das Senden aus dem Tresor, das immer geht), E10,
E11, F1, F2, F5, F8 bis F11, QK8 (Datum).""")

# --------------------------------------------------- 6. Fehler im Code
BEZUG = {
    25: "trägt", 26: "trägt", 27: "trägt", 31: "klassisch", 33: "klassisch", 34: "trägt",
    35: "trägt", 40: "trägt", 41: "trägt", 46: "trägt", 47: "trägt", 48: "trägt",
    49: "Umfeld", 54: "Umfeld", 59: "trägt", 60: "trägt", 61: "trägt", 62: "Umfeld",
    63: "Quantengeld", 64: "Quantengeld", 65: "Quantengeld", 66: "trägt", 67: "Umfeld",
    68: "klassisch", 71: "Quantengeld", 74: "Umfeld", 75: "Umfeld", 85: "trägt", 87: "Umfeld",
    88: "trägt", 90: "klassisch", 91: "trägt", 92: "trägt", 93: "trägt", 94: "trägt",
    95: "trägt", 96: "trägt", 97: "trägt", 98: "trägt", 99: "Umfeld", 100: "trägt",
    104: "klassisch", 105: "trägt", 106: "trägt", 107: "trägt", 108: "trägt",
}
# Nr. 31: nur Teil d ist offen (Upgrade eines Contracts, V7), deshalb klassisch.
# Nr. 88: Website, wird mit QK7 neu gebaut.
OFFEN_NR = sorted(BEZUG)
A6 = "\n".join(abschnitt("## 6. Fehler im Code", "| Nr. | Eintrag | Gruppe | Warum, Fix, Stand | Wer |"))
A6 = ersetze(A6, """Nicht übernommen, weil anderswo hier: Nr. 101 (Betrieb, steht als A8 in Abschnitt 4) und Nr. 103
(PQ Stufe 3.6, Teil des Umbaus, F5).""",
"""Nicht übernommen, weil anderswo hier: Nr. 101 (Betrieb, steht als A8 in Abschnitt 4) und Nr. 103
(PQ Stufe 3.6, Teil des Umbaus, F5). Erledigt und deshalb nur im Archiv: Nr. 76 (App #169 und
#170; in der alten Tabelle stand die Gruppe noch auf H, der Text sagt „Erledigt“). „Übergabe,
Schritt N“ in den Zeilen meint die Übergabe im Archiv vom 12.12.: Schritt 3 = Nr. 109, Schritt
4 = Nr. 27, Schritt 5 = Nr. 31, Schritt 6 = Nr. 90, Schritt 7 = Nr. 66, Schritt 8 = Nr. 88, K6 =
Nr. 59 und 60; die übrigen Schritte (2, 2a, 2b, 9) früherer Übergaben sind erledigt.""")
zeilen = ["", "| Nr. | Eintrag | Gruppe | Bezug | Warum, Fix, Stand | Wer |", "|---|---|---|---|---|---|"]
for nr in OFFEN_NR:
    z = ALT[nr - 1]
    spalten = z.strip().strip("|").split(" | ")
    assert len(spalten) == 3, (nr, len(spalten))
    eintrag, gruppe, warum = (s.strip() for s in spalten)
    wer = ""
    if nr == 106:
        wer = "#805 (Teil 2)"
    zeilen.append(f"| {nr} | {eintrag} | {gruppe} | {BEZUG[nr]} | {warum} | {wer} |")
A6 = A6.rstrip("\n") + "\n" + "\n".join(zeilen) + "\n"

# -------------------------------------------- 7. Weitere offene Punkte
A7 = """## 7. Weitere offene Punkte (ab Nr. 109)

| Nr. | Punkt | Bezug | Woher | Wer |
|---|---|---|---|---|
| 109 | **Konten-Shards:** `Range`, `Len`, `CombinedXOR` mit `defer` (Prüfung von #734, N1); bei `LockAddrs`/`TryLockAddrs` prüft die Wache die Aufrufer. In `sperreOhneDefer` steht nur noch `TryLockAddrs (Try)` (Nr. 25). | trägt | Übergabe, Schritt 3 | |
| 110 | **Grundursache H3:** Annahmeweg neu, mit externer Prüfung; Pflicht vor einem zweiten Erzeuger (`annahme_tor.go`). Nicht in einer Sitzung lösbar. Gehört zu Nr. 95 und D1. | trägt | Übergabe | |
| 111 | **App:** Nach einem Wechsel der Biometrie sind Schlüssel in `expo-secure-store` nicht mehr lesbar (Lese-Lücke, #796). Das trifft Wallet, Tresor und Token. Ein App-PR vor QA1b. | Quantengeld | Übergabe, Quantengeld | |
| 112 | **Messung der Sammelläufe:** was ein IBM-Lauf mit vielen Parametersätzen an Rechenzeit kostet (`UMSTELLUNG.md` 3.3, Punkt 6). Braucht ein IBM-Konto (eine Präparatorin oder der Betreiber); der Schlüssel kommt nur als Secret in die Umgebung, nie in den Chat. Vor QK4. | Quantengeld | `UMSTELLUNG.md` 5 | |
| 113 | **App #186:** je Sprache die Anrede, das Wort für Wallet, auf pt und fr der Name des Codes. | Umfeld | Übergabe, Quantengeld | |
| 114 | **Kern, aus der Prüfung von App #182:** Scheitert in `leiteWeiterMit` die Weiterleitung an den Leiter, behandelt `zumLeiter` die Anfrage selbst. Hat der Leiter sie schon gebucht, kann der Folger mit 4xx antworten, und die App zeigt „abgelehnt“, obwohl gebucht ist. Wirkt erst, wenn mehr als ein Knoten annimmt (Leitung aktiv). | trägt (M) | Übergabe, Quantengeld | |
| 115 | **Test mit Datenbank zur Lücke aus #747.** | trägt | Übergabe, Fehler | |
| 116 | **Stichtage vor der Genesis entfernen** (`docs/STICHTAGE_VOR_GENESIS.md`: 23 Stichtage, keiner lässt sich herabstufen), je Stichtag ein Kern-PR mit Deploy-Wächter, Test und Feld in `/api/status`; Nachweis durch Nachspielen der echten Kette ab Block 1 auf dem Server. Ohne Sicherheitsfehler. | trägt | Übergabe | |
| 117 | **`dbExec()`** (Übergabe: „ohne Sicherheitsfehler und nicht vor dem Quantengeld nötig“). Die Übergabe sagt nicht mehr dazu; vor der Arbeit klären, was gemeint ist (Aufrufer von `dbExec` ohne Kontext, siehe auch Nr. 105). | trägt | Übergabe | |
| 118 | **Das eine Dokument, Schritt 2:** die offenen Punkte der übrigen Listen hierher holen, jede Quelle bekommt einen Verweis. **Erledigt 12.12.2026** mit dem Doku-PR nach #805: Abschnitte 4 bis 8 und 10. | – | Aufträge 12.12. | |
| 119 | **AGENTS.md in App, biometric und proof-server:** Verweis auf diese Datei statt auf Übergabe und Betreiberliste (App #192, biometric #143, proof-server #39, von `session_01LRJ6s6DHY3xpheQtsmKL3Y`). Nach dem Doku-PR prüfen lassen und mergen. | – | Aufträge 12.12. | |
| 120 | **Quantengeld W, Zurückhalten:** v − t + 1 Validatoren können die Anteile einer Prüfung zurückhalten. Bei S verzögert das nur, der Token bleibt. Bei W kann es die **letzte** Einlösung einer Note zunichtemachen: Die Stellen sind gemessen, die Note ist danach erschöpft, ihr Wert geht an das Grundeinkommen. Falsche Anteile unterbringen kann kein Validator. Ein Ausweg ohne Fälschungsweg ist offen, etwa ein Pfand der Validatoren. **M**: heute prüft nur C1. | Quantengeld (M) | `forschung/quantengeld/OFFEN.md` D4 (Prüfauftrag W8) | |
| 121 | **Quantengeld, Register je Zeile:** Eine Zeile in der Tabelle des Registers ohne Gegenstück im Speicher fiele erst nach einem Neustart als Abweichung der StateRoot auf (Prüfauftrag W7). Kommt mit QK1 (Wurzel je Eintrag), dort mit Test. | Quantengeld | `forschung/quantengeld/OFFEN.md` D4 | |
| 122 | **Blockzeit zurückführen?** `zeitstempelRueckdatiert` vergleicht nur mit dem jüngsten Elternblock. Ob ein Erzeuger mit einer Kette eigener Blöcke die Blockzeit Schritt für Schritt zurückführen kann, ist ungeprüft. Wenn ja, hilft kein Buchspiel (E10), und jede Zeitregel der Kette wäre betroffen. Vor E1 mit einem Test klären; mögliche Abhilfe: die Blockzeit eines Erzeugers liegt nie vor seinem vorigen Block. | trägt (M) | `forschung/quantengeld/OFFEN.md` F | |
| 123 | **Liveness der Aufträge mit 120 s Buchspiel** (Bestellung, S3, Nachweis; mit E10 auch alle Fristen von W und S): Ein Auftrag muss binnen 120 s in einen Block. Nach einem Absturz wählt der Erzeuger eine frühere Blockzeit (`block_tauglich.go`); mit einem zweiten Erzeuger passt ein Auftrag, der länger liegen bleibt, in keinen Block mehr. Vor E1 klären. | Quantengeld (M) | `forschung/quantengeld/OFFEN.md` F | |
| 124 | **Pilot Weg B, ehrlich offen:** nur ein Knoten (alle vertrauen C1), noch nie auf echten Geräten gelaufen (Dateiablage, SecureStore, IBM-Warteschlange, Dauer einer Runde), keine Benachrichtigung und nichts im Hintergrund (die Automatik läuft nur bei offener Seite). Der erste Durchlauf ist auch eine Messung. Braucht Präparatorinnen (F2). | Quantengeld | `docs/PILOT_WEG_B.md`, „Ehrlich offen“ | |
| 125 | **S3 über eine echte Leitung:** Die Tabelle im Knoten braucht θ (Verkippung) und den Anteil freier Stellen als Eingang; Meldung Λ und öffentliche Teilmenge sind spezifiziert (`s_kette.s3_meldung`, `s3_teilmenge`). Einbindung erst mit einem Gerät (Weg C, F2). | Quantengeld | `forschung/quantengeld/OFFEN.md` C1 | |
| 126 | **W2e, mehrstufige Prüfung:** spart im Mittel 16 bis 31 % Stellen bei gleicher Garantie. Optimierung, keine Sicherheitsfrage; erst bauen, wenn die Stellen je Note der Engpass sind (`wiesner_mehrstufig.py`). | Quantengeld | `forschung/quantengeld/OFFEN.md` B5 | |
| 127 | **Pilot W6 im echten Netz:** Validatoren auf Servern statt Knoten in einem Job; dazu das Gutachten (F9). | Quantengeld | `forschung/quantengeld/OFFEN.md` D4 | |
| 128 | **Vertrauenswürdiger Händler beim MPC (R):** Das Opfern (`x/humanity/mpc/sacrifice.go`) erkennt gefälschte Tripel; ganz ohne Händler kostete es etwa 1 GB je Registrierung. Bewusst hingenommen, bekannter Preis. | Umfeld | `docs/OPEN_TASKS.md`, Punkt 8 | |
| 129 | **biometric #73: Zwillingsweg härten, bevor `ZWILLINGE_AKTIV` eingeschaltet wird** (heute aus). Offen: NIEDRIG-2 (etwa 1 GB Speicher je Commit; Bilder verkleinern, neu kalibrieren; bis dahin `MAX_GLEICHZEITIG=2`), Moiré-Prüfung je Gesichtsausschnitt, Schwellen an echten gemeinsamen Aufnahmen kalibrieren, Feldtest auf Geräten (2 bis 4 Personen), MiniFASNet-Gewichte auf allen Vergleichsdiensten. Erst mit echten Daten (C3). | Umfeld | biometric #73 | |
| 130 | **Chain-ID-Reste:** `tools/coordinator-signieren.html` bleibt bei `chain:1926`; die Betriebshandbücher aus `build/generate_*_guides.py` und `build/patch_pdf_langs.py` nennen „Chain ID 1926“ (vor einer Ankündigung neu erzeugen); 1926 aus der App-Liste, AppKit-`defaultNetwork` und den Web-Listen streichen, sobald alle Wallets umgestellt sind. | klassisch | `docs/CHAIN_ID_WECHSEL.md`, „Offen“ | |
| 131 | **Checkpoints, Weg (a):** konsensfeste Liste der Validatoren für den offenen Betrieb (heute Weg (b), `validator_liste.go`); dazu die übrigen „noch offen“-Punkte vor der Konsensregel. Vor dem offenen Betrieb. | trägt (M) | `docs/CHECKPOINT_FAHRPLAN.md` 4 und 5 | |
| 132 | **Betreiberzugang zur Box (Grundsatz 1b):** Wer Shell- oder Datenbankzugriff auf C1 hat, kann den Stand direkt ändern; eine abweichende StateRoot wird nur gewarnt, Auto-Heal übernimmt den Snapshot von C1. Erst mit Knoten, die selbst nachrechnen und streng ablehnen, und Snapshots von mehr als einem Betreiber. Gehört zu Nr. 95 und 110. | trägt (M) | `docs/VERIFIER_PRINZIPIEN.md` 1b | |
"""

# ------------------------------------------------------- 8. Geparkt
A8 = """## 8. Angehalten und geparkt (nicht weiterbauen)

Neue Funktionen außerhalb des Umbaus ruhen bis nach dem Umbau und der externen Prüfung (D1). Ihre
offenen Entscheidungen bleiben in den Themenpapieren und kommen erst dann wieder hierher.

- **Stichtag Mitbestimmung (15.12.2026):** `9220d3ab` nur auf `origin/claude/trusting-johnson-ixavz5`;
  Feature-Stopp, auf `main` schlafend (F4, `docs/MITBESTIMMUNG_STUFE1.md`).
- **Iris-Station:** F3, `forschung/iris-station/`. Einmaligkeit: Der Betreiber hat am 28.11. die
  Entscheidungen E1, E2 und E4 aus `docs/ENTSCHEIDUNG_EINMALIGKEIT.md` abgelehnt, Richtung ist Iris
  (E3); offen dort: Iris-Marke nach Austritt befristet oder nicht, Registrierungen bis dahin
  pausieren oder Gesichtsprüfung weiterlaufen lassen.
- **Fahrplan „Was auf Aequitas aufbaut“** (`docs/AUFBAU_FAHRPLAN.md`, 29.11.): Punkte 2 bis 16
  (Mitbestimmung, „Mit Aequitas anmelden“ v1 und v2, Verlosung, Gemeinschaftstöpfe, Nachweise,
  Vorsorge, Offline-Bargeld, Zahlungsziel, Darlehen, Abgleich, Treuhand, Spargemeinschaft,
  Finanzierung). Punkt 1 ist erledigt.
- **Offline-Bargeld:** Stufe 1 im Code, schlafend (`offlineAbUnix` = nie; `docs/OFFLINE_BARGELD.md`).
- **Kredit Stufe 1 (Zahlungsziel):** drei offene Entscheidungen, `docs/KREDIT_STUFE1_ZAHLUNGSZIEL.md` 9.
- **Unternehmen:** offene Entscheidungen und Reihenfolge, `docs/UNTERNEHMEN_KONZEPT.md` 12 und 13
  (Kanzlei: C6).
- **Skalierung Stufe 2 und 3:** offene Entscheidungen E1 bis E5, `docs/SKALIERUNG_DEZENTRAL.md`;
  verteilte Annahme ausgeschaltet (`verteilteAnnahmeAbUnix`), erst ab 3 unabhängigen Validatoren.
- **Leistung:** 10.000 TPS braucht mehr gemessene Absender oder weniger Arbeit je Überweisung;
  30.000 bis 40.000 TPS sind auf sechs Kernen rechnerisch nicht erreichbar (`docs/OPEN_TASKS.md` 6,
  `docs/KONSENS_UND_AUSFUEHRUNG_2026.md`).
"""

# ------------------------------------------------------- 9. Arbeitsweise
A9 = "\n".join(abschnitt("## 9. Arbeitsweise (vom Betreiber festgelegt)", None)).rstrip("\n")
A9 = ersetze(A9, """  vor dem Push von Doku ein Probe-Merge mit ihren offenen PRs (`git merge-tree --write-tree`). Seit
  dem 12.12. arbeitet nur eine Sitzung.""",
"""  vor dem Push von Doku ein Probe-Merge mit ihren offenen PRs (`git merge-tree --write-tree`). Seit
  dem 12.12. arbeitet nur eine Sitzung; eine neue übernimmt deren Arbeit erst, wenn sie nicht mehr
  erreichbar ist (`get_session`), und nennt das in Abschnitt 2.""")

# ------------------------------------------------------- 10. Quellen
A10 = """
## 10. Ältere Listen und wo ihr Offenes jetzt steht

Diese Dateien bleiben als Geschichte. Jede trägt oben einen Hinweis auf diese Datei. Was in ihnen
offen war, steht hier unter der genannten Nummer oder ist erledigt.

| Datei | Stand | Offenes jetzt |
|---|---|---|
| `docs/SITZUNG_UEBERGABE.md` | Verweis | Archiv `docs/archiv/SITZUNG_UEBERGABE_2026-12-12.md`; alles in Abschnitt 1 bis 3, 5 und 9 |
| `docs/BETREIBER_LISTE.md` | Verweis | Archiv `docs/archiv/BETREIBER_LISTE_bis_2026-12-12.md`; Abschnitt 4, gleiche Nummern |
| alte `docs/OFFEN.md` | Archiv `docs/archiv/OFFEN_bis_2026-12-12.md` | Tabelle: Abschnitt 6 (gleiche Nummern); „Code – danach“, „Audit 14.11.2026“, „Ratenbegrenzung“: Nr. 89 bis 100; „Betrieb – bei dir“: A8 bis A10, A16, E9; Plan der einen Liste: dieses Dokument |
| `forschung/quantengeld/OFFEN.md` | 18.11., Einzelheiten | Nr. 120 bis 127, E10 (Abschnitt F dort), E11, F1, F2, F8 bis F10, A15, F5 |
| `forschung/quantengeld/UMSTELLUNG.md` | Plan 11.12. | Abschnitt 5 (QA, QK); „Offen“ dort: F13 und Nr. 112 |
| `docs/OPEN_TASKS.md` | 20.08., vor dem Neustart der Kette | 1: A16; 2: E2; 3: E1, C5; 4: erledigt (seit 24.08. nur Sketch, `storage.py`); 5: A16 (die Wache prüft `BIO_ATTESTATION_MODE`); 6: Abschnitt 8; 7: alte Kette, gegenstandslos seit der Genesis vom 15.11.; 8: Nr. 128 |
| `docs/ERINNERUNG.md`, `docs/WAS_DU_NOCH_TUN_MUSST.md`, `docs/BETA_BEREITSCHAFT.md`, `docs/LAUNCH_CHECKLISTE.md` | Archiv seit 02.12. | am 02.12. in Betreiberliste und alte `OFFEN.md` übernommen: Abschnitt 4, Nr. 95, 96, 100 |
| `docs/AUFBAU_FAHRPLAN.md` | 29.11. | Abschnitt 8 (geparkt) |
| `docs/STICHTAGE_VOR_GENESIS.md` | 02.12. | Nr. 116 |
| `docs/CHAIN_ID_WECHSEL.md` | 17.10. | Nr. 130 |
| `docs/CHECKPOINT_FAHRPLAN.md`, `docs/VERIFIER_PRINZIPIEN.md` | 13.10., 18.10. | Nr. 131, 132 |
| `docs/PILOT_WEG_B.md` | 26.11. | Nr. 124, F2 |
| `docs/ENTSCHEIDUNG_EINMALIGKEIT.md`, `docs/KREDIT_STUFE1_ZAHLUNGSZIEL.md`, `docs/UNTERNEHMEN_KONZEPT.md`, `docs/SKALIERUNG_DEZENTRAL.md`, `docs/KONSENS_UND_AUSFUEHRUNG_2026.md`, `docs/MITBESTIMMUNG_STUFE1.md`, `docs/OFFLINE_BARGELD.md` | Themenpapiere | Abschnitt 8 (geparkt) |
| biometric: Issue #73, `docs/DATENSCHUTZ_PHASE2.md` 6 | | Nr. 129, C3 |
| proof-server: `docs/BIO_MODUS_UMSTELLUNG.md` | 15.10. | C3 |
| Offene Issues | 12.12. | nur biometric #73 (Nr. 129); Aequitas, App und proof-server haben keine |
"""

TEXT = "\n".join([KOPF, A1, A2, A3, A4.rstrip("\n") + "\n", A5.rstrip("\n") + "\n", A6, A7, A8, A9 + "\n", A10])

# Nach dem Merge von #805 (sha805 ist die Merge-SHA): Teil 2 von 106 ist erledigt.
if sha805 != "SHA805":
    TEXT = ersetze(TEXT, "   - **106, Teil 2** (#805, in Prüfung): ohne lesbare Schlüssel keine StateRoot.\n", "")
    TEXT = ersetze(TEXT, " | #805 (Teil 2) |\n", " |  |\n")
    TEXT = ersetze(TEXT, "- **Offene PRs:** OFFENE_PRS",
        f"- **Zuletzt gemergt:** #805 (`{sha805[:8]}`, Kern, Nr. 106 Teil 2: ohne lesbare Schlüssel keine\n"
        "  StateRoot; übernimmt #804, #803 und #791, die mit Verweis geschlossen sind).\n"
        "- **Offene PRs:** OFFENE_PRS")
open(aus_pfad, "w", encoding="utf-8").write(TEXT.replace("\n\n\n", "\n\n"))
print("ok", len(TEXT.split("\n")), "Zeilen")
