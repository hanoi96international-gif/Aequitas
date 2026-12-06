# Archiv der Übergabe: 05.12.2026

Erledigtes aus `docs/SITZUNG_UEBERGABE.md`. Der aktuelle Stand steht dort.

## Gemergt

Am 05.12., jeweils mit „Squash and merge“ und der vollen SHA, der Baum danach
gleich dem des geprüften Kopfs. Alle Kern-PRs auf das Wort des Betreibers
vom 04.12. abends ohne Abkühlzeit (Ausnahme von Regel 3, Wortlaut in D5 und in
jedem PR):

| Repo | PR | Inhalt |
|---|---|---|
| Aequitas | #727 | Kern: Schreibsperren, Teil 2. Zehn der zwölf Schreibstellen aus `sperreOhneDefer`: Neustart unter der Sperre, wo nach einer Panik ein halber Zustand bleiben kann (`zustandAendern`; neu `neustartSperre` für Import und Resync mit Datenbank; `replayTransactions` mit `recover` und `panikNeustart`), sonst `defer` mit Nachweis. Prüfung ohne hohen oder mittleren Befund (ein niedriger: Die Wache sah ein `cs.mu.Unlock()` neben `beiPanik` nicht, Nachzug #730; drei Hinweise, `OFFEN.md`), CI grün (`1247cd37`) |
| Aequitas | #728 | Kern: Eine Antwort des Seeds ohne gültiges JSON ist keine Anmeldung; Adressen daraus nur mit `isAllowedPeerURL`, höchstens 64 je Antwort; `PeerRegistry` höchstens 256 Einträge, Aufräumen nach 1 h, Vorrang für Anmeldungen mit Signieradresse. Die erste Prüfung (Kopf `8be7c6d`) fand, dass ein Schlüssel mit wechselnden URLs viele Plätze belegt; behoben im PR (je Signieradresse eine URL). Die zweite Prüfung ohne hohen oder mittleren Befund (ein niedriger, N1: Nachzug #729; drei Hinweise, `OFFEN.md`), CI grün (`ca97f227`) |
| Aequitas | #729 | Kern: Wechselt eine Signieradresse die URL, fällt nur ein Eintrag weg, den sie selbst angelegt hat (`angelegtMit`); ein fremder, nur beanspruchter Eintrag verliert nur die Adresse (Prüfung von #728, N1). Prüfung ohne hohen oder mittleren Befund (ein niedriger, N1a, und ein Hinweis, H4: Nachzug, Übergabe Schritt 1), CI grün (`582c056e`) |
| Aequitas | #730 | Test: Neben `defer X.beiPanik()` gibt nur `X.entsperren()` `cs.mu` frei (Prüfung von #727, niedrig 1). Prüfung ohne hohen oder mittleren Befund (ein niedriger: `defer cs.mu.Unlock()` nach `defer X.beiPanik()` bleibt unerkannt, Übergabe Schritt 2; ein Hinweis), CI grün (`3e224d9b`) |
| Aequitas | #731 | Doku nach #727 bis #730: Übergabe, `OFFEN.md`, dieses Archiv. Prüfung ohne Befund (drei Hinweise, `a05870b0`) |
| Aequitas | #732 | Kern: `angelegtMit` fällt weg, sobald sich eine URL ohne Adresse oder mit einer anderen meldet; fester Test für den Herzschlag (Prüfung von #729, N1a und H4). Prüfung ohne Befund (ein Hinweis, `OFFEN.md`), CI grün (`0b09ed69`) |
| Aequitas | #733 | Kern: Schreibsperren, Teil 3. `AddPeerBlock` mit `dagSperre`: Panik beim Prüfen gibt `dag.mu` frei, Panik beim Einhängen startet unter `dag.mu` und `replayMu` neu; die Wache meldet ein freigebendes `defer` nach `beiPanik` (Prüfung von #730, niedrig 1). Missbrauchstests mit echten Paniken, 15 Gegenproben. Prüfung ohne hohen oder mittleren Befund (ein niedriger, N1, und vier Hinweise; N1 und H1 bis H3 erledigt mit #735, H4 braucht keine Arbeit), CI grün (`4fe471c6`) |
| Aequitas | #734 | Doku nach #732 und #733: Übergabe, `OFFEN.md`, dieses Archiv. Prüfung ohne hohen oder mittleren Befund (ein niedriger, N1: `TryLockAddrs` und `shardedAccounts.Range` fehlten unter „Bis zum Quantengeld“, und drei Hinweise; erledigt im nächsten Doku-PR), CI grün (`39a27706`) |
| Aequitas | #735 | Kern: Nachzug zur Prüfung von #733 (N1, H1 bis H3). Die Wache meldet ein freigebendes `defer` auch vor `beiPanik` (N1); Kommentar zum Fehlalarm (H1); `penaltyMu` mit `defer`, von der Wache erfasst (H3). Missbrauchstest mit einem Datenbanktreiber, der eine Panik auslöst, 15 Gegenproben. Prüfung ohne hohen oder mittleren Befund; den niedrigen (N1, Prüffall für die Wegverfolgung) und die Hinweise H1 (Form über eine Funktionsgrenze; behoben mit `beiPanik` nur direkt nach dem `Lock`) und H3 (Aufräumen im Test) behebt ein zweiter Commit, H2 (Zustand nach einer Panik beim Laden) die berichtigte Beschreibung. Die Nachprüfung fand einen niedrigen Befund (N1, geprüfte Sperre vor `beiPanik` nicht festgehalten) und einen Hinweis (H1, `defer` mit Marke oder geklammert); beide behebt ein dritter Commit, dazu Klammern an allen Stellen der Wache. Die zweite Nachprüfung fand einen niedrigen Befund (N1, `Lock` außerhalb einer Anweisungsliste) und drei Hinweise (H1, `entsperren` ohne `beiPanik`; H2, zwei Angaben der Beschreibung; H3, ein Kommentar); alle behebt ein vierter Commit. Die dritte Nachprüfung fand einen niedrigen Befund (N1, jedes `defer X.Lock()` ging durch) und drei Hinweise (H1, Ausnahme nur am Namen; H2, Grenzen der `entsperren`-Regel; H3, ein Kommentar); alle behebt ein fünfter Commit. Die vierte Nachprüfung fand einen niedrigen Befund (N1, `X.Unlock(); defer X.Lock()` in einer Schleife) und einen Hinweis (H1, `entsperren` als Methodenwert); beide behebt ein sechster Commit. Ein siebter Commit meldet Sperrmethoden als Methodenwert (Prüfung von #733, H2; Punkt 9 der Liste vom 05.12.). Die fünfte Nachprüfung fand keinen Befund und zwei Hinweise (H1: `RLocker` und `NewCond` umgehen die Wache; H2: die Kommentare sollen sagen, dass die Regel nur den Namen vergleicht). Auf das Wort des Betreibers („Mergen“) am geprüften Kopf gemergt, bevor die Hinweise behoben waren; sie kommen als eigener Kern-PR. CI grün (`7c096660`) |
| Aequitas | dieser PR | Doku nach #734 und #735: Übergabe, `OFFEN.md`, dieses Archiv; N1 und Hinweise 1–3 der Prüfung von #734. Prüfung ohne hohen oder mittleren Befund (ein niedriger, N1: die Zahl der Sperren ohne `defer` galt nur für `keeper`; sechs Hinweise); alle behebt ein zweiter Commit. Die Nachprüfung fand keinen Befund und drei Hinweise (H1: `d.mu` fehlte in der Aufzählung von `gepruefteSperre`; H2: die Klammer bei den M-Punkten las sich wie eine vollständige Liste; H3: H1 von #735 nannte die Behebung, nicht den Befund); alle behebt ein dritter Commit |

## Prüfkommentare weitergereicht

Die Prüfsitzungen von #728 posteten ihr Ergebnis nicht selbst: Der Auftrag kam
von der schreibenden Sitzung, nicht vom Betreiber, und ein Kommentar erscheint
unter seinem Namen. Der Text der ersten Prüfung von #728 blieb deshalb
ungepostet; ihr Befund ist im PR behoben und in seiner Beschreibung genannt.
Seit der zweiten Prüfung reicht die schreibende Sitzung den Text unverändert
weiter, mit Herkunftsangabe und Link auf das Transkript der Prüfsitzung. Seit
#729 verlangt der Prüfauftrag den Text zwischen Markern in der Antwort.
