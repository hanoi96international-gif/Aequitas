# Übergabe für die nächste Sitzung

**Zuerst lesen.** Nur der aktuelle Stand, höchstens etwa 150 Zeilen (AGENTS.md); nach jedem Merge
und größeren Schritt aktualisieren und pushen. Erledigtes steht in `docs/archiv/`. Was nur der
Betreiber tun kann, steht nur in **`docs/BETREIBER_LISTE.md`**.

Stand: 12.12.2026, 15:50 UTC. Gemergt am 11.12.: #774, #778, #785, #786 und #787 (Kern), aus der
Quantengeld-Sitzung #775 bis #777 und #782; am 12.12.: #789 (`189e9af7`, Kern, Zeile 106, Teil 1)
und Übergaben bis #802. Einzelheiten: Archiv vom 11.12. Offen: Zeile 106, Teil 2 (#804, Kern,
übernimmt #803 und #791, unten). Nicht erreichbar: die Kern-Sitzung `session_013bRLzJ8iMA3n4m8ekjo8Gv`
und die Quantengeld-Sitzung `session_01Y8yGdstEGQkaEyPFoYvXZw` (Nutzungslimit, 12.12., 14:56 UTC).
Beider Arbeit führt `session_01LRJ6s6DHY3xpheQtsmKL3Y` fort (Zweig `claude/zen-curie-tpcen5` in
allen Repos; „Weitermachen“, 12.12.). Prüfer: im PR.

## Aufträge des Betreibers

> „Alle Fehler müssen behoben werden bevor wir weiter machen mit Quantengeld etc“ (02.12.)

> „Mergen und App bauen sobald fertig“ (03.12.); „Alles Kerne auf einmal nicht
> ein pro Tag“ (04.12.; seitdem gilt D5 unten)

> „Auch kleine und niedrige Befunde direkt lösen wenn sie auftreten nicht
> tolerieren“ (05.12.), dazu „1-9 erstmal fixen“ (05.12., Liste unten)

- **Zuerst Fehler beheben und aufräumen.** Neue Funktionen ruhen; im Kern gilt der **Feature-Stopp**
  aus AGENTS.md bis zur externen, menschlichen Prüfung (`docs/ANALYSE_UEBERBLICK_2026-12-02.md`).
  **Ausnahme seit 11.12. abends: der ganze Umbau auf Quantengeld** (unten, F12), auch PQ Stufe 1.
- **Die Sitzung mergt, was fertig ist** (D5): CI grün und fertig, Prüfkommentar einer anderen
  Sitzung, jeder Befund (auch Hinweis) im selben PR behoben und nachgeprüft, Squash mit voller SHA.
  Ausnahme von Regel 3 (04.12. abends): „Alle offenen Punkte fixen und du darfst bis wirklich alles
  sauber, korrekt und fehlerfrei ist mergen ohne abkühlpjase“. Es bleiben: ein Kern-PR je Thema,
  etwa 400 Zeilen, CI grün und fertig, Prüfung wie eben, Wortlaut im PR.
- **App bauen:** `build-apk.yml` (`release`) von Hand. Das Signieren gibt der
  Betreiber frei (`app-signatur`), veröffentlicht wird nur auf sein Wort.

> 12.12.: „Aufräumen und die Liste offen nach dem anpassen der Reihe nach abarbeiten mit dem
> Wissen das alles für Quantengeld gebaut wird“; „1-3 auch umsetzen“ (B1–B3 im Umbau, #791
> übernehmen); „Bei 1 alle Fehler beheben“ (auch die des klassischen Wegs); „Es muss eine List
> geben die immer aktuell ist und wo alle offenen Punkt und Fehler aufgelistet sind“; „Ja, alles in
> eine (Empf.)“; „Wirklich alle Listen zusammenfassen in eine“

## Live

- Kette ab Genesis 15.11.2026 16:00 UTC (`aequitas-1926-1794758400`), ein Validator (C1 mit `96e4f48`
  seit 12.12., 06:49 UTC, Go 1.27.5; Lauf 48909404983, E13), ein Vergleichsdienst, Coordinator allein.
  **App 1.35.7 (80)** seit 12.12., 14:50 UTC (`v1.35.7`, E17, E18); 1.35.5 wird nicht veröffentlicht.
- Geschützt: `main` (Aequitas) und `aequitas-app` (`docs/github/MAIN_SCHUTZ.md`);
  biometric und proof-server erst mit einem bezahlten Plan (A2).
- **Schon fällig** (E9; #723 läuft seit dem Deploy vom 07.12.): Der Knoten muss seinen Proxy per Name
  finden (`VERTRAUTER_PROXY`, sonst `aequitas-caddy`), sonst zählen alle Nutzer unter einer Adresse.
- **23.12.: Umzug von C1** (E7, `docs/UMZUG_C1_2026-12-23.md`). Der Ziel-PR ändert
  Kern-Dateien (`p2p.go`, `sync_blocks.go`) und wird am 23.12. gemergt: spätestens
  am 22.12. öffnen und prüfen lassen, am 23.12. keinen anderen Kern-PR mergen.

## Fehler beheben: nächste Schritte (Reihenfolge)

Erledigt aus „1-9 erstmal fixen“ und danach: #735 bis #787 (Archive). Je ein Kern-PR, in dieser
Reihenfolge („kalt“: Zeile in `chain_accounts`, nicht in `cs.accounts`; heute lädt der Knoten alle
Konten, kalt erst ab 5 Mio.):

- **Zeile 106** (Wirkung hoch): Ein Lesefehler bei `chain_config` galt als „Schlüssel fehlt“ oder
  als leerer Wert. Teil 1 gemergt (#789). Teil 2 (#804 offen, übernimmt #803 und #791 unverändert:
  `StateRoot`, `stateRootMitCheckpoint`, `StateRootComponentBreakdown`, Vergleich beim Nachspielen;
  dazu Tests zu B1 der Prüfung von #803); #791 „Mergen: ja“, #803 „Mergen: nein“ nur wegen B1. Teil 3,
  eigener Kern-PR: `GetLastUBIAt` (Lesefehler gleich 0) steuert die Sperre der Verteilung
  (`TryLockDistribution`), `LetzteVerteilungsrunde`, `VerteilungsSperreAb` und `DistributionHealth`.
- **Zeile 107** (aus der Prüfung von #787, B2): Die Transaktion des Schnellpfads der Registrierung
  wartet ohne Grenze auf Sperren, unter `cs.mu.RLock`. Fix `SET LOCAL lock_timeout`, nach 106.
- **K6** (59 und 60): Unternehmen, Staffelstand und Vorprüfung der Erneuerung lesen ein kaltes
  Konto vor der Sperre wie K2. Fix je: `OFFEN.md`. Danach 61 (übrige Leser), 104
  (Nonce-Reservierung der EVM unter der Shard-Sperre), 105 (übrige Aufrufer von `dbExecCtx` ohne
  `cs.mu`).
- Danach die vier Tests mit Lesern (`OFFEN.md` 49; im selben PR die Testkommentare, die `OFFEN.md`
  mit Zeilennummer nennen, und `snapshotForRollback` in eine Testdatei, 54), 46, 47 und 48, die
  übrigen Befunde vom 06. und 07.12., ein Test mit Datenbank zur Lücke aus #747, 5d, 3, 4, 6, 7, 8.

3. **Konten-Shards:** `Range`, `Len`, `CombinedXOR` mit `defer` (Prüfung von #734, N1); bei
   `LockAddrs`/`TryLockAddrs` prüft die Wache die Aufrufer.
4. **Die Wache prüft jede Sperre,** auch in `mpc` und `wal`. Die übrigen Stellen (`OFFEN.md`: 209 an
   74 Sperren in `keeper`, 15 an 8 in `mpc` und `wal`) kommen in `sperreOhneDefer`, danach
   dateiweise Umbau. Ihre Grenzen (eigenes Interface, anderer Name; #737) in ihren Kommentar.
5. **Commit gescheitert gemeldet, aber geschehen** (Prüfung von #712, Befund 1): Neustart unter
   der Sperre. a bis c erledigt (#753, #764, #765); offen d: V7-Upgrade.
6. **Registrierungs-Wiederholung:** INFO-7 (Rest); LOW-4 nur als Anleitung für den SQL-Weg.
7. **`pushSchlangen`:** Obergrenze, verwerfen statt Goroutine, Aufräumen.
8. **Website `aktiv_ab`:** nur gültige Daten.

**Bis zum Quantengeld** (05.12.): 2 bis 9, die neuen Befunde und neben dem Kern (`OFFEN.md`, je
ein PR): App: WalletConnect-Daten in SecureStore, iOS-Einträge ohne `THIS_DEVICE_ONLY` (Prüfung
von #163, Befund 2; Rest und Befund 09.12.: Abschnitt Quantengeld); biometric: pip und Pakete
mit Hash (`tests.yml`, `alter-modell-messen.yml`, `torch`; braucht `download.pytorch.org`). Alle
M-Punkte in `OFFEN.md` gelten vor E1, neu dazu der Nachweis für `PeerRegistry` und die Sperrprüfung
nach einem Ladefehler. Ohne Sicherheitsfehler und nicht vor dem Quantengeld nötig: Expo SDK heben
(App, vor dem 01.03.2027, dann laufen die Ausnahmen in `audit-ausnahmen.json` ab), Stichtage vor
der Genesis entfernen (`docs/STICHTAGE_VOR_GENESIS.md`, je Stichtag ein Kern-PR), `dbExec()`.

**Nicht in einer Sitzung lösbar:** Grundursache H3 (Annahmeweg neu, externe
Prüfung), Pflicht vor einem zweiten Erzeuger (`annahme_tor.go`).

## Quantengeld (seit 06.12.; bis 12.12. eine eigene, parallele Sitzung)

- **Ausnahme vom Feature-Stopp** für den ganzen Umbau auf Quantengeld, auch den Tresor für alle,
  ohne „ein Kern-PR pro Tag“ und Abkühlzeit (F12; Wortlaut: Betreiberliste F, jeder Kern-PR des
  Umbaus zitiert ihn). Plan: `forschung/quantengeld/UMSTELLUNG.md`; **F13** wartet (Plan, 3).
- Stand 12.12., 16:15 UTC (Nutzungslimit): `session_01LRJ6s6DHY3xpheQtsmKL3Y`. **#804:** Prüfsitzung
  `session_01LRJ6s7hBqtVJfHgSNCKCXn` sagt „Mergen: nein“ (Code und Tests ohne Befund), beide Prüftexte
  sind gepostet. In #804 beheben: **B1** in den Plan am Ende von `docs/OFFEN.md` wörtlich: QA1b/QA1c
  `03fec03` aus `claude/sharp-hamilton-u5hlfu` aufteilen, Fach „unlesbar“: kein Senden, Render-Test,
  Lint-Warnung; Reihenfolge App-PR (#796) → QA1b/QA1c → QA1d → Kern QK1; App #186: je Sprache Anrede,
  Wort für Wallet, pt/fr Name des Codes; App #182: Folger lehnt trotz Buchung des Leiters ab. **B2**
  E17/E18 in `BETREIBER_LISTE.md` wie E15 umschreiben (1.35.7 aus Bau 48983899344, `signieren`
  14:45:23–14:45:50 UTC, veröffentlicht 14:50 UTC mit Lauf 48987709812, SHA-256 `7713d62a…`; 1.35.5
  signiert, nicht veröffentlicht). **B3** PR-Text: M11a macht auch `…WurzelVergleichWeistAb_RealDB`
  rot. Dann Nachprüfung per `send_message` an dieselbe Prüfsitzung, CI abwarten, mergen, #803 und
  #791 schließen.
- **Die eine Liste:** Der Entwurf ist fertig, in den Commits `3bf00e0` und `3f49b3d`. Sie sind per
  `-s ours` im Sitzungszweig gesichert und ändern dort nichts. Inhalt: neue `docs/OFFEN.md`,
  Archivkopien, Verweise, AGENTS.md. Nach dem Merge von #804: die drei Archivkopien aus `main` neu
  kopieren (B1 und B2 ändern sie), `ZEITPUNKT` und `OFFENE_PRS` füllen, Doku-PR, Prüfung. Offen sind
  App #192, biometric #143 und proof-server #39 (AGENTS.md → `docs/OFFEN.md`). Sie werden erst nach
  dem Doku-PR gemergt, mit derselben Prüfung. Den Betreiber nach F14 fragen (Verzahnung).
- **Danach die eine Liste** (Doku-PR, Aufträge 12.12.; Plan am Ende von `docs/OFFEN.md`), dann
  AGENTS.md in allen vier Repos, dann der Reihe nach.

## Angehalten (nicht weiterbauen)

- **Stichtag Mitbestimmung (15.12.2026):** `9220d3ab` nur auf
  `origin/claude/trusting-johnson-ixavz5`; Feature-Stopp, auf `main` schlafend.
- Iris-Station: Betreiberliste F. Quantengeld und PQ Stufe 1 (Teil des Umbaus): Abschnitt oben.

## Arbeitsweise (vom Betreiber festgelegt)

- Antworten auf Deutsch, mit „du“. Bei allem, was eine Freigabe braucht, den
  Link schicken. Veröffentlicht wird nur auf ausdrückliches Wort des Betreibers.
- Nie Geheimnisse im Chat erfragen. Keine Impressum-Daten erfinden. Das Repo
  ist öffentlich: keine persönlichen Daten, keine Angriffsanleitungen.
- Push nur auf den Zweig der Sitzung, **nie Force-Push**, keine Zweige löschen,
  keine Historie umschreiben. Squash-Merge mit der vollen 40-stelligen SHA, danach
  prüfen, dass der Baum des Ergebnisses der des geprüften Kopfs ist. Der nächste
  PR geht über denselben Zweig: `git checkout -B <Zweig> origin/main`, `git merge
  -s ours --no-edit origin/<Zweig>`, dann die neuen Commits, normal pushen.
- Jeder PR hat den Abschnitt **Sicherheit** (5 Fragen aus AGENTS.md). Zu jeder
  neuen Prüfung ein Missbrauchstest. Gegenprobe durch Mutation: die Regel
  zurückdrehen, dann muss der Test rot werden. Die Mutation muss bauen.
- Jeder Befund einer Prüfung, auch niedrig oder Hinweis, wird im selben PR behoben und nachgeprüft
  (05.12.). Lokale Commits, die noch nicht in einen PR gehören, sichert ein Merge `-s ours` im
  Sitzungszweig (kein Diff). Sie kommen per `git cherry-pick` in den nächsten PR, nie per `git merge`
  oder `git rebase` (der spielt sie wieder ein); einen Zweig mit so einem Merge nur als Squash mergen.
- **Prüfsitzungen posten nicht selbst** (der Auftrag kommt nicht vom Betreiber).
  Ihr Auftrag verlangt den Kommentartext zwischen Markern in der Antwort; die
  schreibende Sitzung reicht ihn unverändert weiter, mit Herkunft (seit #728).
- **Vor jedem Push** die Schritte des CI-Jobs `test` lokal, auch bei Kommentaren. Wie, mit Datenbank
  und `-race`, und wie toter Code und Umbauten nachgewiesen werden: `docs/GO_TESTS.md`.
- GitHub nur über `gh api`; Einstellungen, Umgebungen, Secrets, Inhalte von Artefakten und
  `aequitas.digital` sind nicht erreichbar (Live-Werte: `wache.yml`, `pruefstand-live.yml`).
- **Nur ein PR zur Zeit** über den Sitzungszweig. Fehlt einem fremden PR `main` oder braucht er
  Fixes: unverändert per Cherry-Pick neu (gleiche `patch-id`), Fixes obendrauf, den alten mit
  Verweis schließen (#740 → #741). Arbeitet die fremde Sitzung noch, vorher den Betreiber fragen.
- **Nicht mit der parallelen Sitzung überschneiden** (11.12.: „Aber überschneid dich nicht mit der
  anderen Sitzung die parallel arbeitet“): nichts ändern, was ihr gehört oder ihre offenen PRs
  ändern; neue Zeilen in `OFFEN.md` ans Ende der Tabelle (keine Nummer verschiebt sich); vor dem
  Push von Doku ein Probe-Merge mit ihren offenen PRs (`git merge-tree --write-tree`).
- **Wochenlimit** (`get_session`, `rate_limit_info`; `allowed_warning` = nahe an der Grenze):
  eine Prüfsitzung für mehrere PRs (Kern und Quantengeld: im PR genannt; am Nutzungslimit per
  `send_message` fortsetzen, nicht erreichbar: eine neue), im Hintergrund warten. Nur ohne
  `send_message`: Prüf-Agent (D5). Prüftexte sofort posten: Sitzungen werden unerreichbar, und
  „not found“ heißt nicht sicher beendet (Archiv vom 07.12.).
