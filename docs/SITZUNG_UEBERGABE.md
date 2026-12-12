# Übergabe für die nächste Sitzung

**Zuerst lesen.** Nur der aktuelle Stand, höchstens etwa 150 Zeilen (AGENTS.md); nach jedem Merge
und größeren Schritt aktualisieren und pushen. Erledigtes steht in `docs/archiv/`. Was nur der
Betreiber tun kann, steht nur in **`docs/BETREIBER_LISTE.md`**.

Stand: 12.12.2026, 17:10 UTC. Zuletzt gemergt: #789 (`189e9af7`, Kern, Zeile 106, Teil 1) und
Übergaben bis #802; davor: Archiv vom 11.12. Offen: #805 (Kern, unten). Nicht erreichbar
(Nutzungslimit am 12.12.): die Kern-Sitzung `session_013bRLzJ8iMA3n4m8ekjo8Gv`, die
Quantengeld-Sitzung `session_01Y8yGdstEGQkaEyPFoYvXZw` und `session_01LRJ6s6DHY3xpheQtsmKL3Y` (Zweig
`claude/zen-curie-tpcen5`), die beide fortführte. Seit 12.12., 16:38 UTC arbeitet allein
`session_011TNNxEtbwdQdwVc6fxGZVM` (Zweig `claude/admiring-ptolemy-h4qphg`, alle Repos). Prüfer: PR.

## Aufträge des Betreibers

> „Alle Fehler müssen behoben werden bevor wir weiter machen mit Quantengeld etc“ (02.12.);
> „Mergen und App bauen sobald fertig“ (03.12.); „Alles Kerne auf einmal nicht ein pro Tag“
> (04.12.; seitdem gilt D5 unten); „Auch kleine und niedrige Befunde direkt lösen wenn sie
> auftreten nicht tolerieren“ (05.12.), dazu „1-9 erstmal fixen“ (05.12., Liste unten)

- **Zuerst Fehler beheben und aufräumen.** Neue Funktionen ruhen; im Kern gilt der **Feature-Stopp**
  aus AGENTS.md bis zur externen, menschlichen Prüfung (`docs/ANALYSE_UEBERBLICK_2026-12-02.md`).
  **Ausnahme seit 11.12. abends: der ganze Umbau auf Quantengeld** (unten, F12), auch PQ Stufe 1.
- **Die Sitzung mergt, was fertig ist** (D5): CI grün und fertig, Prüfkommentar einer anderen
  Sitzung, jeder Befund (auch Hinweis) im selben PR behoben und nachgeprüft, Squash mit voller SHA.
  Ausnahme von Regel 3 (04.12. abends): „Alle offenen Punkte fixen und du darfst bis wirklich alles
  sauber, korrekt und fehlerfrei ist mergen ohne abkühlpjase“. Es bleiben: ein Kern-PR je Thema,
  etwa 400 Zeilen, CI grün und fertig, Prüfung wie eben, Wortlaut im PR.
- **App bauen:** `build-apk.yml` (`release`) von Hand. Das Signieren gibt der Betreiber frei
  (`app-signatur`), veröffentlicht wird nur auf sein Wort. Ein neuer Lauf auf `aequitas-app` bricht
  einen laufenden oder wartenden ab (`concurrency` mit `cancel-in-progress`): keinen starten,
  solange einer auf die Freigabe wartet.

> 12.12. abends: „Denk dran es soll nur noch ein Übergabe Dokument geben und nicht so viele wie
> jetzt“; „Die Fehlerbeseitigung muss komplett auf das Quantengeld ausgelegt werden“; „Also wenn
> Betreiber, offen, Übergabe zu einem Dokument zusammen gelegt werden muss wirklich alles up To Date
> sein und in jeder Sitzung aktualisiert werden bis alles abgearbeitet ist“; „Bitte mach das
> komplett gründlich“

> 12.12.: „Aufräumen und die Liste offen nach dem anpassen der Reihe nach abarbeiten mit dem
> Wissen das alles für Quantengeld gebaut wird“; „1-3 auch umsetzen“ (B1–B3 im Umbau, #791
> übernehmen); „Bei 1 alle Fehler beheben“ (auch die des klassischen Wegs); „Es muss eine List
> geben die immer aktuell ist und wo alle offenen Punkt und Fehler aufgelistet sind“; „Ja, alles in
> eine (Empf.)“; „Wirklich alle Listen zusammenfassen in eine“

## Live

- Kette ab Genesis 15.11.2026 16:00 UTC (`aequitas-1926-1794758400`), ein Validator (C1 mit `96e4f48`
  seit 12.12., 06:49 UTC, Go 1.27.5; Lauf 48909404983, E13), ein Vergleichsdienst, Coordinator allein.
  **App 1.35.7 (80)** seit 12.12., 14:50 UTC (`v1.35.7`, E17, E18); 1.35.5 wird nicht veröffentlicht.
- Geschützt: `main` und `aequitas-app` (`docs/github/MAIN_SCHUTZ.md`); die anderen erst ab bezahltem Plan (A2).
- **Schon fällig** (E9; #723 läuft seit dem Deploy vom 07.12.): Der Knoten muss seinen Proxy per Name
  finden (`VERTRAUTER_PROXY`, sonst `aequitas-caddy`), sonst zählen alle Nutzer unter einer Adresse.
- **23.12.: Umzug von C1** (E7, `docs/UMZUG_C1_2026-12-23.md`). Der Ziel-PR ändert Kern-Dateien
  (`p2p.go`, `sync_blocks.go`) und wird am 23.12. gemergt: spätestens am 22.12. öffnen und prüfen
  lassen, am 23.12. keinen anderen Kern-PR mergen.

## Fehler beheben: nächste Schritte (Reihenfolge)

Erledigt aus „1-9 erstmal fixen“ und danach: #735 bis #789 (Archive). Je ein Kern-PR, in dieser
Reihenfolge („kalt“: Zeile in `chain_accounts`, nicht in `cs.accounts`; heute lädt der Knoten alle
Konten, kalt erst ab 5 Mio.):

- **Zeile 106** (Wirkung hoch): Ein Lesefehler bei `chain_config` galt als „Schlüssel fehlt“ oder
  als leerer Wert. Teil 1 gemergt (#789). Teil 2 #805 (offen; `StateRoot`, `stateRootMitCheckpoint`,
  `StateRootComponentBreakdown`, Vergleich beim Nachspielen; Tests zu B1 der Prüfung von #803).
  Teil 3, eigener Kern-PR: `GetLastUBIAt` (Lesefehler gleich 0) steuert die Sperre der Verteilung
  (`TryLockDistribution`), `LetzteVerteilungsrunde`, `VerteilungsSperreAb`, `DistributionHealth`.
- **Zeile 107** (aus der Prüfung von #787, B2): Die Transaktion des Schnellpfads der Registrierung
  wartet ohne Grenze auf Sperren, unter `cs.mu.RLock`. Fix `SET LOCAL lock_timeout`, nach 106.
- **K6** (59 und 60): Unternehmen, Staffelstand und Vorprüfung der Erneuerung lesen ein kaltes Konto
  vor der Sperre wie K2. Danach 61 (übrige Leser), 104 (Nonce-Reservierung der EVM unter der
  Shard-Sperre), 105 (übrige Aufrufer von `dbExecCtx` ohne `cs.mu`).
- Danach die vier Tests mit Lesern (`OFFEN.md` 49; im selben PR die Testkommentare, die `OFFEN.md`
  mit Zeilennummer nennen, und `snapshotForRollback` in eine Testdatei, 54), 46, 47 und 48, die
  übrigen Befunde vom 06. und 07.12., ein Test mit Datenbank zur Lücke aus #747, 5d, 3, 4, 6, 7, 8.

Aus „1-9“ weiter offen: **3** Konten-Shards (`Range`, `Len`, `CombinedXOR` mit `defer`; bei
`LockAddrs`/`TryLockAddrs` prüft die Wache die Aufrufer); **4** die Wache prüft jede Sperre, auch
in `mpc` und `wal` (erst in `sperreOhneDefer`, dann dateiweise; ihre Grenzen, #737, in ihren
Kommentar); **5d** V7-Upgrade; **6** INFO-7 (Rest), LOW-4 nur als Anleitung für den SQL-Weg; **7**
`pushSchlangen` (Obergrenze, verwerfen statt Goroutine); **8** Website `aktiv_ab`. Daneben, je ein
PR: App WalletConnect-Daten in SecureStore, 71 (`deleteWallet`, iOS); biometric pip mit Hash (braucht
`download.pytorch.org`); alle M-Punkte vor E1. Nicht vor dem Quantengeld nötig: Expo SDK heben
(vor dem 01.03.2027, `audit-ausnahmen.json`), Stichtage vor der Genesis
(`docs/STICHTAGE_VOR_GENESIS.md`), `dbExec()`. Nicht in einer Sitzung lösbar: Grundursache H3,
Pflicht vor einem zweiten Erzeuger (`annahme_tor.go`). Einzelheiten zu allem: `OFFEN.md`.

## Quantengeld (seit 06.12.; bis 12.12. eine eigene, parallele Sitzung)

- **Ausnahme vom Feature-Stopp** für den ganzen Umbau auf Quantengeld, auch den Tresor für alle,
  ohne „ein Kern-PR pro Tag“ und Abkühlzeit (F12; Wortlaut: Betreiberliste F, jeder Kern-PR des
  Umbaus zitiert ihn). Plan: `forschung/quantengeld/UMSTELLUNG.md`; **F13** wartet (Plan, 3).
- **#805** übernimmt #804 unverändert (Baum gleich `396c0b60`), behebt B1 bis B3 (Prüfung von #804)
  und N1 bis N7 (Prüfungen von #805); nach dem Merge #804, #803 und #791 mit Verweis schließen.
- **Die eine Liste:** Erster Entwurf `3bf00e0`, `3f49b3d` (nur auf `claude/zen-curie-tpcen5`, Kopf
  `396c0b60`, und `refs/pull/804/head`; Zweig nicht löschen); angepasst am 12.12. in `7b949de2` und
  `0fbd7d55` (F14, Bezug, Abschnitt 3, `cancel-in-progress`), per `-s ours` im Sitzungszweig
  gesichert, mit Werkzeug (`entwurf_eine_liste/`, nicht für `main`). Nach dem Merge von #805 daraus
  neu bauen (Archiv aus `main`), Doku-PR, Prüfung; dann App #193, biometric #144, proof-server #40.
- **F14** (Verzahnung von Fehlerbehebung und Umbau): Die Sitzung liest die Worte vom 12.12. abends
  als Antwort: jeder Fehler nach seinem Bezug zum Quantengeld eingeordnet; zuerst, was es angreifbar
  macht oder dem Umbau den Boden nimmt, dann der Umbau im Wechsel mit dem tragenden Kern. Behoben
  werden alle Fehler, auch die des klassischen Wegs („Bei 1 alle Fehler beheben“): bei Sicherheit
  oder Verfügbarkeit mit dem tragenden Kern, sonst danach; fällt der Weg vorher weg, mit dem
  Entfernen des Codes. So steht F14 im Entwurf `0fbd7d55`; sagt der Betreiber etwas anderes, ändert
  die Sitzung die Reihenfolge.

## Angehalten (nicht weiterbauen)

- **Stichtag Mitbestimmung (15.12.2026):** `9220d3ab` nur auf
  `origin/claude/trusting-johnson-ixavz5`; Feature-Stopp, auf `main` schlafend.
- Iris-Station: Betreiberliste F. Quantengeld und PQ Stufe 1 (Teil des Umbaus): Abschnitt oben.

## Arbeitsweise (vom Betreiber festgelegt)

- Antworten auf Deutsch, mit „du“. Bei allem, was eine Freigabe braucht, den Link schicken.
  Veröffentlicht wird nur auf ausdrückliches Wort des Betreibers. Nie Geheimnisse im Chat
  erfragen. Keine Impressum-Daten erfinden. Das Repo ist öffentlich: keine persönlichen Daten,
  keine Angriffsanleitungen.
- Push nur auf den Zweig der Sitzung, **nie Force-Push**, keine Zweige löschen, keine Historie
  umschreiben. Squash-Merge mit der vollen 40-stelligen SHA, danach prüfen, dass der Baum des
  Ergebnisses der des geprüften Kopfs ist. Der nächste PR geht über denselben Zweig: `git checkout
  -B <Zweig> origin/main`, `git merge -s ours --no-edit origin/<Zweig>`, neue Commits, pushen.
- Jeder PR hat den Abschnitt **Sicherheit** (5 Fragen aus AGENTS.md). Zu jeder neuen Prüfung ein
  Missbrauchstest. Gegenprobe durch Mutation: die Regel zurückdrehen, dann muss der Test rot
  werden. Die Mutation muss bauen.
- Jeder Befund einer Prüfung, auch niedrig oder Hinweis, wird im selben PR behoben und nachgeprüft
  (05.12.). Lokale Commits, die noch nicht in einen PR gehören, sichert ein Merge `-s ours` im
  Sitzungszweig (kein Diff). Sie kommen per `git cherry-pick` in den nächsten PR, nie per `git
  merge` oder `git rebase` (der spielt sie wieder ein); so einen Zweig nur als Squash mergen.
- **Prüfsitzungen posten nicht selbst** (der Auftrag kommt nicht vom Betreiber). Ihr Auftrag
  verlangt den Kommentartext zwischen Markern in der Antwort; die schreibende Sitzung reicht ihn
  unverändert weiter, mit Herkunft (seit #728).
- **Vor jedem Push** die Schritte des CI-Jobs `test` lokal, auch bei Kommentaren. Wie, mit Datenbank
  und `-race`, und wie toter Code und Umbauten nachgewiesen werden: `docs/GO_TESTS.md`.
- GitHub nur über `gh api`; Einstellungen, Umgebungen, Secrets, Inhalte von Artefakten und
  `aequitas.digital` sind nicht erreichbar (Live-Werte: `wache.yml`, `pruefstand-live.yml`).
- **Nur ein PR zur Zeit** über den Sitzungszweig. Fehlt einem fremden PR `main` oder braucht er
  Fixes: unverändert per Cherry-Pick neu (gleiche `patch-id`), Fixes obendrauf, den alten mit
  Verweis schließen (#740 → #741). Arbeitet die fremde Sitzung noch, vorher den Betreiber fragen.
- **Nicht mit einer parallelen Sitzung überschneiden** (11.12.: „Aber überschneid dich nicht mit
  der anderen Sitzung die parallel arbeitet“): nichts ändern, was ihr gehört oder ihre offenen PRs
  ändern; neue Zeilen in `OFFEN.md` ans Ende der Tabelle (keine Nummer verschiebt sich); vor dem
  Push von Doku ein Probe-Merge mit ihren offenen PRs (`git merge-tree --write-tree`).
- **Wochenlimit** (`get_session`, `rate_limit_info`; `allowed_warning` = nahe an der Grenze): eine
  Prüfsitzung für mehrere PRs (Kern und Quantengeld: im PR genannt; am Nutzungslimit per
  `send_message` fortsetzen, nicht erreichbar: eine neue), im Hintergrund warten. Nur ohne
  `send_message`: Prüf-Agent (D5). Prüftexte sofort posten: Sitzungen werden unerreichbar, und
  „not found“ heißt nicht sicher beendet (Archiv vom 07.12.).
