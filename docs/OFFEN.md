# Offen – das eine Dokument

**Zuerst lesen.** Stand: 12.12.2026, 19:08 UTC.

Das ist die **einzige** Datei mit allem, was offen ist, für alle vier Repos (Aequitas,
Aequitas-App, aequitas-biometric-beta, aequitas-proof-server): die Aufträge des Betreibers, die
Lage, die Reihenfolge der Arbeit, was nur der Betreiber tun kann, der Umbau auf Quantengeld, die
Fehler im Code, Geparktes und die Arbeitsweise der Sitzungen. Sie ersetzt seit dem 12.12.2026
`docs/SITZUNG_UEBERGABE.md` und `docs/BETREIBER_LISTE.md` (beide verweisen nur noch hierher) und
alle älteren Listen (Abschnitt 10).

## Regeln für diese Datei

- **Jede Sitzung liest sie zuerst, arbeitet sie der Reihe nach ab und hält sie aktuell,** bis
  alles abgearbeitet ist (Betreiber, 12.12. abends: „Dieses dokument muss der Reihe nach
  abgearbeitet werden und immer aktuell bleiben“). Die Reihe steht in Abschnitt 3. Nach jedem
  Merge, jedem größeren Schritt und vor dem Ende der Sitzung ändern, committen und pushen, damit
  ein Abbruch am Nutzungslimit nichts verliert. Die Zeile „Stand“ oben trägt Datum und Uhrzeit.
- **Kurz halten:** Abschnitt 2 (Lage) hält nur den aktuellen Stand, höchstens etwa 40 Zeilen.
  Erledigtes steht nur bis zum nächsten Aufräumen in seiner Zeile und wandert dann ins Archiv. Die
  frühere Grenze der Übergabe (etwa 150 Zeilen) gilt nicht mehr: Übergabe, Betreiberliste und alte
  `OFFEN.md` gehen hier auf, und die Länge dieser Datei folgt aus dem, was offen ist.
- **Jeder offene Punkt steht genau einmal hier** und nirgends sonst als Liste. Andere Dateien
  dürfen Einzelheiten tragen und auf die Nummer verweisen. Eine neue Liste offener Punkte legt
  niemand an, auch nicht in `forschung/` oder in den anderen Repos.
- **Jeder Punkt hat eine feste Nummer**, die sich nie ändert:
  - Betreiberpunkte A1 bis F14 (Abschnitt 4), neue weiter je Gruppe (A17, B3, C7, D7, E21, F15).
  - Schritte des Umbaus QA1 bis QA4 (App) und QK1 bis QK8 (Kern) (Abschnitt 5).
  - Fehler im Code (Abschnitt 6): die Zahl der Zeile, in der der Punkt in der alten
    `docs/OFFEN.md` stand. „Zeile 106“ in Code, PRs und Archiv heißt hier Nr. 106.
  - Weitere Punkte ab Nr. 109, fortlaufend (Abschnitt 7); der nächste freie ist Nr. 134.
- Jeder Fehler trägt in der Spalte **Bezug**, wie er zum Quantengeld steht (Abschnitt 3).
- Spalte **Wer**: wer gerade daran arbeitet (Sitzung, PR). Leer heißt: niemand.
- Erledigt: mit Datum und PR in die Zeile schreiben; beim nächsten Aufräumen ins Archiv
  (`docs/archiv/`). Der Punkt behält seine Nummer.
- Verweise im Code auf `OFFEN.md` mit Zeile, Punkt oder Abschnitt (etwa „Ratenbegrenzung“,
  „Code – danach“, „Punkt 9a“) meinen den Stand vom 12.12.2026, unverändert und mit gleichen
  Zeilennummern in `docs/archiv/OFFEN_bis_2026-12-12.md`. Was davon offen ist, steht hier unter
  derselben Nummer. Ebenso: alte Übergabe `docs/archiv/SITZUNG_UEBERGABE_2026-12-12.md`, alte
  Betreiberliste `docs/archiv/BETREIBER_LISTE_bis_2026-12-12.md`.

## 1. Aufträge des Betreibers (Wortlaut)

> „Alle Fehler müssen behoben werden bevor wir weiter machen mit Quantengeld etc“ (02.12.)

> „Mergen und App bauen sobald fertig“ (03.12.); „Alles Kerne auf einmal nicht ein pro Tag“
> (04.12.; seitdem gilt D5 in Abschnitt 4)

> „Alle offenen Punkte fixen und du darfst bis wirklich alles sauber, korrekt und fehlerfrei ist
> mergen ohne abkühlpjase“ (04.12. abends, Ausnahme von Regel 3 in AGENTS.md)

> „Auch kleine und niedrige Befunde direkt lösen wenn sie auftreten nicht tolerieren“ (05.12.),
> dazu „1-9 erstmal fixen“ (05.12.)

> „Bitte Bau beim Quantengeld weiter und versuche umsetzbare Lösungen für die Hauptprobleme zu
> finden damit das Quantengeld auch bald gelauncht werden kann“ (06.12.); „Hab kein Kapital für
> hohe Investitionen“

Am 11.12. abends (Wortlaut aus der Betreiberliste, Abschnitt F, an den Betreiber gerichtet):

> Am 11.12.2026 abends hast du die Umstellung beschlossen: „Es soll komplett auf
> Quantengeld umgestellt werden. Also gar keine andere Auswahl mehr“, „Das muss
> alles vollständig auf Website und App implementiert werden“, „Es soll richtig
> Quantengeld sein. Für alles wo es heute noch keine Lösung gibt Umwege bauen.
> Aequitas ist nur noch Quantengeld“, „Die Lücken müssen alle geschlossen werden.
> Das muss alles Alltagstauglich sein“ und zur Wallet mit zwei Fächern (Konto im
> Tresor, Token) „Das soll auch implementiert werden“ und „Senden muss auch möglich
> sein“. Gewählt hast du drei Optionen, deren Text die Sitzung geschrieben hat:
> „Alles im Tresor“ („Jede Wallet ist nur noch quantensicher (ML-DSA), keine
> klassische Wallet mehr zur Wahl. Senden, Grundeinkommen, Prüfer, Wächter,
> Treuhand, Unternehmen gehen vom Tresor aus. Machbar, braucht aber neue
> Transaktionsarten im Kern.“), „Ja, Ausnahme“ („Ausnahme vom Feature-Stopp im Kern
> für die Umstellung auf Quantengeld (Website und Kette). Kern-PRs der Umstellung
> einzeln nach Regel 3, abgestimmt mit der Kern-Sitzung, nie in Dateien ihrer
> offenen Arbeit.“) und „Sofort nur Quantengeld“ („Die klassische Überweisung
> verschwindet sofort aus App und Website. Ist kein Token frei oder die Rechenzeit
> aufgebraucht, wartet die Zahlung oder scheitert.“). Die Sitzung liest „Senden muss
> auch möglich sein“ so: Senden bleibt, aus dem Tresor (quantensicher); nur die
> klassische Überweisung fällt weg. Für die Umstellung gilt eine Ausnahme vom
> Feature-Stopp im Kern, sonst gilt er weiter. Jeder Kern-PR der Umstellung zitiert
> den Text der Option „Ja, Ausnahme“ (F12).
>
> Danach am 11.12.2026 abends: „1 Kern Änderungen pro Tag vorerst aufheben bis der
> Umbau erledigt ist“. Gewählt hast du „Auch aufheben“ („Ein Kern-PR des Umbaus darf
> am selben Tag gemergt werden, sobald die CI grün und fertig ist und die getrennte
> Prüfung ohne offenen Befund vorliegt. Je Thema bleibt es ein PR mit etwa 400
> Zeilen.“) und „Ja, ganzer Umbau“ („Kern-PRs für Token, Website und den Tresor für
> alle, bis der Umbau erledigt ist.“). Auf die Frage, was gilt, wenn beim Senden kein
> Token frei ist, kamen zwei Gegenfragen: „Wieso freier Token? Es sind doch immer
> welche im Umlauf ?“ und „Wieso nur 16 zeitgleich ? Es sollen ja 1000 für die
> Registrierung vergeben werden. Das muss optimiert werden und analysiert werden“
> (F13).

> 12.12.: „Aufräumen und die Liste offen nach dem anpassen der Reihe nach abarbeiten mit dem
> Wissen das alles für Quantengeld gebaut wird“; „1-3 auch umsetzen“; „Bei 1 alle Fehler
> beheben“ (auch die des klassischen Wegs); „Es muss eine List geben die immer aktuell ist und wo
> alle offenen Punkt und Fehler aufgelistet sind“; „Ja, alles in eine (Empf.)“; „Wirklich alle
> Listen zusammenfassen in eine“; „Ja mergen und. Baue bitte weiter daran das jetzt aus mehreren
> Übergabe Dokumenten ein einziges aktuelles wird“, „Wir bauen Quantengeld“, „Es muss alles was
> offen ist zusammengetragen werden in ein Dokument“, „Nicht Übergabe, offen, Betreiber etc“

> 12.12. abends: „Denk dran es soll nur noch ein Übergabe Dokument geben und nicht so viele wie
> jetzt“; „Die Fehlerbeseitigung muss komplett auf das Quantengeld ausgelegt werden“; „Also wenn
> Betreiber, offen, Übergabe zu einem Dokument zusammen gelegt werden muss wirklich alles up To Date
> sein und in jeder Sitzung aktualisiert werden bis alles abgearbeitet ist“; „Bitte mach das
> komplett gründlich“; „Welche Fehler sind noch vorhanden, was muss zum Quantengeld erledigt werden
> einfach alles was noch zu tun ist“; „Dieses dokument muss der Reihe nach abgearbeitet werden und
> immer aktuell bleiben“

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
- **Dieses Dokument** wird der Reihe nach abgearbeitet (Abschnitt 3) und ist in jeder Sitzung
  aktuell zu halten, bis alles abgearbeitet ist.

## 2. Lage

- **Kette** ab Genesis 15.11.2026 16:00 UTC (`aequitas-1926-1794758400`), ein Validator (C1 mit
  `7b6c8fc` seit 12.12., 18:03 UTC, Go 1.27.5; #805, Lauf 49004446703), ein Vergleichsdienst,
  Coordinator allein. Quantengeld W und S seit 17.11.2026 im Hauptnetz freigeschaltet, das Konto
  im Tresor (ML-DSA-65, `pq_ueberweisung.go`) seit 14.11.2026.
- **App 1.35.7 (80)** veröffentlicht am 12.12., 14:50 UTC (`v1.35.7`, Lauf 48987709812); 1.35.5
  wird nicht veröffentlicht.
- **Geschützt:** `main` (Aequitas) und `aequitas-app` (`docs/github/MAIN_SCHUTZ.md`); biometric
  und proof-server erst mit einem bezahlten Plan (A2).
- **Sitzung:** `session_01TjisVz2t86yrc1RBBoKeAR`, Zweig `claude/intelligent-babbage-v1352s` in
  allen Repos, seit 12.12., 18:10 UTC („Weiter mit offen“, „Alles der Reihe nach abarbeiten“). Sie
  hat die Arbeit von `session_011TNNxEtbwdQdwVc6fxGZVM` (Zweig `claude/admiring-ptolemy-h4qphg`)
  übernommen; der Betreiber hat die Übernahme bestätigt (gewählt „Ja, übernehmen (Empfohlen)“).
  Davor: `session_01LRJ6s6DHY3xpheQtsmKL3Y` (Zweig `claude/zen-curie-tpcen5`), die Kern-Sitzung
  (`session_013bRLzJ8iMA3n4m8ekjo8Gv`) und die Quantengeld-Sitzung
  (`session_01Y8yGdstEGQkaEyPFoYvXZw`), alle nicht mehr erreichbar. Prüfsitzung: im PR genannt.
- **Zuletzt gemergt** (12.12.): #807 (`506fc614`, dieses Dokument; #806 mit Verweis geschlossen),
  dann Nr. 119: App #193, biometric #144, proof-server #40 (#192, #143 und #39 mit Verweis
  geschlossen). Davor #805 (`7b6c8fc3`, Kern, Nr. 106 Teil 2).
- **Offene PRs:** #808 (Nr. 133, E9 im Deploy, kein Kern). Sein Merge startet einen Deploy-Lauf,
  der auf deine Freigabe wartet (E20).
- **Fällig:** E9 (der Knoten muss seinen Proxy per Name finden; mit #808 prüft das jeder Deploy
  selbst, zum ersten Mal der Lauf nach seinem Merge, E20), F11 (Release-Text berichtigen; Sitzungen
  dürfen Releases nicht ändern, also du von Hand oder eine Sitzung über deinen PC) und E7 (Umzug von
  C1 am 23.12.; der Ziel-PR ändert Kern-Dateien, spätestens am 22.12. öffnen und prüfen lassen, am
  23.12. keinen anderen Kern-PR mergen; `docs/UMZUG_C1_2026-12-23.md`).
- **Als Nächstes** (der Reihe nach, Abschnitt 3): Schritt 0 ist erledigt. Schritt 1: Nr. 133
  (#808) fertig machen, dann Nr. 65 mit Weg A (E11, entschieden am 12.12.), dann 111.
- **Wartet:** QK4 auf die Messung Nr. 112.

## 3. Reihenfolge der Arbeit (auf Quantengeld ausgelegt)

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
nur. **Abgearbeitet wird der Reihe nach:** Schritt für Schritt, innerhalb eines Schritts in der
genannten Folge (Schritt 2 und 3 im Wechsel, Schritt 5 neben dem Kern). Wartet ein Punkt auf den
Betreiber, eine Messung oder ein Gerät, nimmt die Sitzung den nächsten und schreibt in Abschnitt 2
unter „Wartet“, worauf er wartet; sobald das da ist, kommt er vor allem Späteren dran.

0. **Dieses Dokument** (Doku-PR #807, übernimmt #806) und AGENTS.md in App, biometric und
   proof-server (**119**: App #193, biometric #144, proof-server #40; sie übernehmen #192, #143
   und #39). **Erledigt 12.12.2026.**
1. **Quantengeld heute angreifbar, oder Boden für den Umbau** (je ein PR, in dieser Reihenfolge):
   - **133 (E9 im Deploy, fällig):** Ein eigener Schritt von `deploy-c1.yml` prüft nach jedem
     Deploy, dass der Knoten seinen Proxy findet (Abschnitt 7). Kein Kern, PR #808.
   - **65 mit E11:** Ein Mensch mit 16 AEQ belegt alle 16 Plätze lebender Token (mit 32 AEQ für W
     und S) und sperrt damit jede weitere Ausgabe, auf dem Hauptnetz, heute. Weil Aequitas nur noch
     Quantengeld ist, sperrt das das Geld selbst. Entschieden (E11, 12.12.): sofort Weg A (der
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

## 4. Nur der Betreiber

Status: **offen** (noch zu tun), **teilweise** (der Rest steht in der Zeile), **prüfen** (von
einer Sitzung aus nicht sichtbar: Server, Einstellungen, Secrets; der Betreiber sieht nach und
trägt das Ergebnis ein), **geparkt** oder **ruht**, **erledigt** mit Datum. „Seit“ ist das Datum,
an dem der Punkt zuerst aufgeschrieben wurde. Erledigte Punkte bis zum 12.12.2026 (A1, D4, E8, E12
bis E18, F7) stehen nur im Archiv der Betreiberliste. Ebenso **D6, erledigt 12.12.2026:** Offen war
dort nur noch der Patch `wurzel-wettlauf`; die Arbeit ist mit #762 gemergt, der Patch wird nicht
mehr gebraucht (die übrigen Patches vom 06.12. kannst du löschen). D5 (die Sitzung mergt) und F12
(Ausnahme vom Feature-Stopp für den Umbau) sind erledigt, bleiben aber hier, weil sie bis heute
gelten.

### A. Zugang und Schlüssel (zuerst)

| # | Punkt | Seit | Status | Fertig heißt, Anleitung |
|---|---|---|---|---|
| A2 | `main` schützen in den privaten Repos (biometric, proof-server) | 02.12.2026 | offen | Braucht einen bezahlten Plan (Pro oder Team). Bis dahin: mergen nur mit grüner, fertiger CI. |
| A3 | Umgebung `produktion` in allen vier Repos: dich als Prüfer eintragen, nur `main` zulassen, SSH-Schlüssel nur als Umgebungs-Secrets, Repo-Secrets und `CONTABO2_SSH_KEY` löschen | 14.10.2026 | teilweise | In Aequitas warten Deploys auf deine Freigabe. Für App, proof-server und biometric war die Prüferregel am 27.11. noch offen. Ob die Secrets umgezogen sind, kann eine Sitzung nicht sehen. `docs/SERVER_FREIGABE.md` |
| A4 | Railway-Token in Railway widerrufen und das Secret löschen | 14.09.2026 | prüfen | Railway ist seit dem 14.09. abgeschaltet. `docs/SERVER_FREIGABE.md`, Abschnitt „Offen“ |
| A5 | GitHub-Organisation mit zwei Inhabern und Pflicht-2FA | 03.11.2026 | offen | Alles hängt heute an einem Konto (Befund H4). `docs/GITHUB_ORGANISATION.md` |
| A6 | Notfallplan ausfüllen: Vertrauensperson, Ort der versiegelten Schlüssel und Codes | 02.12.2026 | offen | Entwurf: `docs/NOTFALLPLAN.md`, seit #710 auf `main`. Die Lücken füllst nur du, nicht im Repo. |
| A7 | Signierschlüssel des Validators von deiner persönlichen Wallet trennen (`RELAYER_PRIVATE_KEY`) | 01.09.2026 | prüfen | Am 24.10. war es derselbe Schlüssel. Seit dem Neustart vom 15.11. nicht neu geprüft. Wechsel ändert die Identität des Erzeugers, also nicht kurz vor einem Start. |
| A8 | IPv6 und docker-proxy auf C1: `ss -ltnp 'sport = :8080'`. Steht dort `docker-proxy` auf `[::]:8080`, Port 8080 nur auf IPv4 veröffentlichen. Für 80/443 gilt dasselbe: Nimmt docker-proxy IPv6 an, zählen alle IPv6-Nutzer unter einer Adresse und bremsen einander aus. Abhilfe: IPv6 im Docker-Netz einschalten oder `"userland-proxy": false` in `/etc/docker/daemon.json` | 08.10.2026 | prüfen | `docs/archiv/OFFEN_bis_2026-12-12.md`, Abschnitte „Ratenbegrenzung“ (MEDIUM-5) und „Betrieb – bei dir“ |
| A9 | `coordinator_keys` und `validator_keys` auf C1 auf Schlüssel kleiner Ordnung prüfen | 08.10.2026 | prüfen | wie A8 |
| A10 | `COORDINATOR_BETREIBER_WALLET` und `VALIDATOR_BETREIBER_WALLET` auf C1 gesetzt | 08.10.2026 | prüfen | Ohne sie stellt der Dienst keinen Besitznachweis aus (gewollt). |
| A11 | Sicherung der Biometrie: Zurückspielen einmal üben | 16.10.2026 | prüfen | Laut Analyse vom 02.12. liegt der private Schlüssel nur offline bei dir. Ob die Übung lief, ist nirgends belegt. `docs/BIOMETRIE_SICHERUNG.md` |
| A12 | Festplattenverschlüsselung auf den Servern, die Merkmale halten | 03.10.2026 | offen | Vor dem Öffnen des Biometrie-Riegels. |
| A13 | Entscheiden: Muss ein PR-Zweig vor dem Merge auf dem Stand von `main` sein? (Regel für den Hauptzweig, in Aequitas `main-schutz`, in Aequitas-App `typecheck-lint-test` → „Require branches to be up to date before merging“) | 03.12.2026 | offen | Heute aus. Empfehlung: einschalten in Aequitas und Aequitas-App; ein offener PR braucht dann nach jedem Merge „Update branch“ und eine neue CI. Bis dahin halten die Sitzungen die Regel selbst ein (`docs/github/MAIN_SCHUTZ.md`). |
| A14 | Nur „Squash and merge“ erlauben, in allen vier Repos | 03.12.2026 | offen | Je Repo: Settings → General → Abschnitt „Pull Requests“: nur „Allow squash merging“ anlassen, „Allow merge commits“ und „Allow rebase merging“ ausschalten. In Aequitas und Aequitas-App zusätzlich in der Regel für den Hauptzweig (Aequitas: `main-schutz`, Aequitas-App: `typecheck-lint-test`) unter „Require a pull request before merging“ → „Allowed merge methods“ nur „Squash“ (die Vorlagen in `docs/github/` haben das schon). Grund: Die Sitzungszweige hängen Kern- und App-Commits per Merge mit `ours` nur in die Historie, ohne Inhalt. Ein Merge-Commit würde sie auf `main` als schon gemergt markieren. Ein Rebase brächte sie ungeprüft auf `main` (Prüfung von #710, Befund N1). Bis dahin bei jedem PR nur „Squash and merge“ klicken. |
| A15 | Sicherung der Biometrie quantensicher: Schlüssel `age1pq1…` offline erzeugen und mit `sicherung-einrichten.yml` eintragen (Quantensicherheit Stufe 0) | 14.11.2026 | prüfen | Der Code nimmt den Schlüssel seit 14.11. an; ob er eingetragen ist, ist aus der Sitzung nicht sichtbar. Bis dahin wären heute abgeholte Archive später mit einem Quantenrechner lesbar. `docs/BIOMETRIE_SICHERUNG.md`, `docs/QUANTENSICHERHEIT.md` (Stufe 0). Aus `forschung/quantengeld/OFFEN.md` E übernommen (06.12.2026). |
| A16 | Reste prüfen, die nur auf dem Server sichtbar sind (aus „Betrieb – bei dir“ der alten `OFFEN.md` und aus `OPEN_TASKS.md`, dort nicht abgehakt): (1) Nach dem Deploy von biometric #38 die Coordinator- und Personhood-Schlüssel von proof1 auf der Kette unter deiner Betreiber-Wallet eingetragen oder rotiert (sonst gelten alte Nachweise ohne Datum weiter); (2) `PROOF_SERVER_URLS` und `CHAIN_SERVICE_TOKEN` auf dem Server gesetzt; (3) kein Beobachter (`AEQUITAS_BEOBACHTER=1`) in einem Leitungs-Satz; (4) `MPC_CLIENT_TOKEN` beim Vergleichsdienst eingetragen, `MPC_REQUIRED` bewusst aus (erst nach E2). `BIO_ATTESTATION_MODE` prüft die Wache selbst (rot, wenn nicht `required`). | 12.12.2026 | prüfen | Archiv der alten `OFFEN.md`, Abschnitt „Betrieb – bei dir“; `docs/OPEN_TASKS.md`, Punkte 1 und 5. Ergebnis je Punkt hier eintragen. |

### B. Überwachung

| # | Punkt | Seit | Status | Fertig heißt, Anleitung |
|---|---|---|---|---|
| B1 | Externer Dienst fragt `https://aequitas.digital/api/wache` alle 5 Minuten ab und alarmiert dich unabhängig von GitHub | 14.10.2026 | offen | Die Wache auf GitHub läuft im Mittel nur 3,4-mal am Tag (Befund M1). Ein Totalausfall von C1 kann sonst einen halben Tag unbemerkt bleiben. Die Seite antwortet bei Rot mit 503. |
| B2 | Den Knoten auf wiederholte Neustarts mit `[ROLLBACK] ✗` im Log überwachen | 04.12.2026 | offen | Gilt nach einem Deploy mit Kern 2 (#712), also seit dem Deploy vom 07.12. (`ddf5b32`, E12): Scheitert nach einem Fehler das Zurückrollen, startet der Knoten unter der Sperre neu. Unter Datenbankdruck kann schon ein gewöhnlicher Fehlerfall so einen Neustart auslösen (Prüfung von #712, Befund 2). Vorher hieß der Log-Text `[ATOMIC] CRITICAL` oder `[REPLAY] CRITICAL`; eine Überwachung auf die alten Texte muss angepasst werden (Hinweis 4). Fertig heißt: Mehrere Neustarts hintereinander lösen einen Alarm aus. |

### C. Recht und Datenschutz

| # | Punkt | Seit | Status | Fertig heißt, Anleitung |
|---|---|---|---|---|
| C1 | Impressum und Datenschutzerklärung veröffentlichen | 29.08.2026 | prüfen | Am 11.11. antworteten `/impressum` und `/datenschutz` mit 404. Ein Lauf von `rechtstexte-setzen.yml` mit deinen echten Angaben. Eine Sitzung erfindet sie nie. `docs/RECHTSTEXTE_FREISCHALTEN.md` |
| C2 | Verantwortlichen für den Datenschutz benennen | 03.10.2026 | offen | Fehlt in Einwilligung, Datenschutzerklärung und Impressum. |
| C3 | DSGVO-Entscheidung (Phase 2) vor echten Biometriedaten | 29.08.2026 | offen | `ALLOW_REAL_BIOMETRIC_DATA` und `LEGAL_SIGNOFF_DATE`. Unterlagen in `aequitas-biometric-beta/docs/dsgvo/`, offene Rechtsfragen dort in `DATENSCHUTZ_PHASE2.md`, Abschnitt 6 (Art. 17 Abs. 3 und die Einmaligkeits-Marke, Rolle eines zweiten Betreibers, DSFA, Einwilligung, Aufbewahrungsdauer). Heute laufen Biometrie und Proof-Server im Testbetrieb (`SERVICE_MODE=test`, `ERWARTETER_BIO_MODUS=test`); das trägt nur, solange Registrierungen keine echten Werte schaffen. Der Wechsel auf echte Daten geht in der Reihenfolge aus `aequitas-proof-server/docs/BIO_MODUS_UMSTELLUNG.md` (Vergleichsdienste, Coordinator, dann `ERWARTETER_BIO_MODUS: real` in `proof-server-ausrollen.yml`). Mit QK5 (Startguthaben als Token) schafft jede Registrierung Wert. |
| C4 | DSFA prüfen lassen: BayLDA-Bescheid zu Worldcoin, EDPB-Leitlinien 02/2025, Konsultation der Aufsicht (Art. 36) | 03.10.2026 | offen | Vor dem Öffnen des Biometrie-Riegels. |
| C5 | Vereinbarung über gemeinsame Verantwortung (Art. 26 DSGVO) | 03.10.2026 | offen | Vor dem zweiten Validator. |
| C6 | Kanzlei für die Fragen in `RECHTSFRAGEN_UNTERNEHMEN.md` | 02.10.2026 | offen | Am 02.10. bewusst zurückgestellt. Vor echtem Wert (Euro, Pilotladen, Kredit). |

### D. Prüfung und zweiter Mensch

| # | Punkt | Seit | Status | Fertig heißt, Anleitung |
|---|---|---|---|---|
| D1 | Externe Prüfung des Konsens-Kerns beauftragen | 03.11.2026 | offen | Pflicht vor einem zweiten Erzeuger (Befund H3). Anfrage: `docs/AUDIT_ANFRAGE.md`, Prüfauftrag: `docs/BLOCK_ANWENDEN_INVARIANTEN.md`. Hebt den Feature-Stopp auf. |
| D2 | Ein zweiter, technisch fähiger Mensch liest Kern-PRs vor dem Merge | 02.12.2026 | offen | Zum Beispiel eine bezahlte Go-Entwicklerin für ein paar Stunden pro Woche. |
| D3 | Eine Ökonomin oder ein Ökonom liest die Wirtschaftsregeln gegen | 03.10.2026 | offen | `WIRTSCHAFT_ZAHLENPRUEFUNG.md`, `GRUNDPFEILER.md` |
| D5 | Fertige PRs mergen oder der Sitzung das Mergen erlauben | 03.12.2026 | erledigt 03.12.2026 | Deine Antwort: „Mergen und App bauen sobald fertig“. Seitdem mergt die Sitzung selbst, **immer mit „Squash and merge“** und der vollen SHA (A14), nur bei grüner, fertiger CI und mit einem Prüfkommentar einer anderen Sitzung ohne hohen oder mittleren Befund. Bei Kern-PRs gilt zusätzlich Regel 3 aus `AGENTS.md`: höchstens einer pro Tag, frühestens am Kalendertag nach dem Öffnen, nie zwei zusammen. **Ausnahme vom 04.12.:** „Alles Kerne auf einmal nicht ein pro Tag“. Für Kern 2 bis 9 galt Regel 3 nicht, auch nicht ihr Richtwert von etwa 400 Zeilen („Ja, gilt auch für die 400 Zeilen, alles in einem PR“, 04.12. in der Prüfsitzung von #715): #712 ging am Tag des Öffnens, Kern 3 bis 9 kamen als ein PR ohne Abkühlzeit (#716, ein Commit je Kern, geprüft Commit für Commit). Für spätere Kern-PRs gilt Regel 3 wieder, außer du sagst es anders. **Ausnahme vom 04.12. abends** (nach #718): „Alle offenen Punkte fixen und du darfst bis wirklich alles sauber, korrekt und fehlerfrei ist mergen ohne abkühlpjase“, davor für #718: „Ich erlaube dir zu mergen“. Damit entfällt die Abkühlzeit für die Kern-PRs der Fehlerbehebung, bis die Liste der Übergabe abgearbeitet ist. Es bleiben: ein Kern-PR je Thema, etwa 400 Zeilen, CI grün und fertig, Prüfkommentar einer anderen Sitzung ohne hohen oder mittleren Befund; jeder PR zitiert den Wortlaut. **Seit 05.12.:** „Auch kleine und niedrige Befunde direkt lösen wenn sie auftreten nicht tolerieren“. Jeder Befund der Prüfung, auch niedrig oder Hinweis, wird im selben PR behoben und von einer anderen Sitzung nachgeprüft, bevor gemergt wird. Für #735 sagtest du am 05.12. abends „Mergen“, bevor die zwei Hinweise der fünften Nachprüfung behoben waren; sie kommen als eigener Kern-PR. Veröffentlicht wird weiter nur auf dein ausdrückliches Wort. **06.12. nachmittags** (eine Sitzung ohne Werkzeuge für eine eigene Prüfsitzung und ohne Go 1.27.4): Auf ihre Frage „Wer soll #742 und danach 2a/2b prüfen? In dieser Sitzung fehlen die Werkzeuge, um eine eigene Prüfsitzung zu erreichen.“ hast du „Prüf-Agent hier (Empfohlen)“ gewählt: Ein getrennter Agent mit frischem Kontext prüft, sieht nur Diff und Dateien und committet nichts; die Sitzung postet seinen Text mit Herkunft. Auf „Hier lässt sich Go 1.27.4 nicht laden, also gibt es keine lokalen Tests und Gegenproben. Wo sollen 2a und 2b laufen?“ hast du „Hier, CI als Maßstab (Empfohlen)“ gewählt. |

### E. Betrieb und Netz

| # | Punkt | Seit | Status | Fertig heißt, Anleitung |
|---|---|---|---|---|
| E1 | Zweiter, unabhängiger Knotenbetreiber | 03.10.2026 | offen | **Erst nach D1** (H3). `docs/ZWEITER_KNOTEN_GESUCHT.md` |
| E2 | Zwei-Personen-Test: dieselbe Person auf zweitem Gerät wird abgewiesen, eine andere kommt durch. Damit die Schwelle kalibrieren | 01.09.2026 | offen | `docs/DOPPELREGISTRIERUNG_TEST.md`. Die Schwelle des Vergleichs ist nie an echten Aufnahmen kalibriert (`MinPairsForCalibration` = 1000 Paare, `x/humanity/mpc/calibrate.go`); erst danach `MPC_REQUIRED=true` (`docs/OPEN_TASKS.md`, Punkt 2). |
| E3 | Aufnahmen für die Lebendigkeit (Deepfake), Schwellen nach mindestens 20 echten Registrierungen | 14.09.2026 | offen | `docs/BETA_BEREITSCHAFT.md`, Abschnitt 0a |
| E4 | Altersmodell messen und freigeben, erst dann `ALTERSPRUEFUNG=erzwingen` | 03.10.2026 | offen | `aequitas-biometric-beta/docs/ALTERSMODELL.md`: am 03.10. nicht freigegeben. |
| E5 | Play Store: Konto, 12 Tester über 14 Tage, Bildschirmfotos | 13.09.2026 | offen | Texte und Anleitung liegen in der App: `store/PLAY_STORE.md`, `store/play/`. |
| E6 | Eintrag der Chain-ID 19260930 bei ethereum-lists einreichen | 17.10.2026 | prüfen | `docs/ETHEREUM_LISTS_PR.md` |
| E7 | **Umzug von C1 auf einen kleineren Server am 23.12.2026** | 22.11.2026 | offen | Ablauf, Abnahme und Rückweg: `docs/UMZUG_C1_2026-12-23.md`. Bis 22.12.: messen, bestellen, prüfen, proben, DNS-TTL senken, Sicherungen. Der Ziel-PR ändert auch Kern-Dateien (`p2p.go`, `sync_blocks.go`). Deshalb gilt Regel 3 aus AGENTS.md: spätestens am 22.12. öffnen, eigene Sicherheitsprüfung, am 23.12. kein anderer Kern-PR. |
| E9 | Vor dem nächsten Deploy des Knotens prüfen, dass er seinen Proxy per Name findet | 04.12.2026 | offen; mit #808 (Nr. 133) prüft das jeder Deploy, zum ersten Mal der Lauf nach dem Merge von #808 (E20) | Deine Freigabe am 12.12. abends („E9 und e11“): Eine Prüfung auf C1 geht nur über die Umgebung `produktion`, die deine Freigabe braucht (A3, gewollt; eine Sitzung umgeht das nicht). Deshalb prüft mit Nr. 133 jeder Deploy, den du ohnehin freigibst, selbst. Seit #723 glaubt der Knoten `X-Forwarded-For` nur noch vom eigenen Proxy: Einträge in `VERTRAUTER_PROXY`, ohne Variable der Containername `aequitas-caddy`. Vor dem Deploy, spätestens beim Umzug (E7): `docker exec aequitas-node getent hosts aequitas-caddy` muss eine Adresse zeigen. Sonst `VERTRAUTER_PROXY` auf den Namen oder die feste Adresse des Proxys setzen. Ohne das zählen alle Nutzer hinter Caddy unter einer Adresse und laufen gemeinsam in die Grenzen je Absender (Log `[GRENZE] ⚠ eigener Proxy nicht aufloesbar`). Seit dem Deploy vom 07.12. (`ddf5b32`, E12) läuft #723 auf C1; die Prüfung ist also schon jetzt fällig. Seitdem liefen weitere Deploys, zuletzt `7b6c8fc` am 12.12. (#805, Lauf 49004446703, auf C1 seit 18:03 UTC); steht hier kein Ergebnis, ist die Prüfung weiter fällig. |
| E10 | Vor E1 entscheiden: Ausnahme vom Feature-Stopp für eine Konsensänderung des Quantengelds mit Stichtag (Befunde B1 und B2, Nr. 63 und 64) | 06.12.2026 | offen | Heute ohne Wirkung, solange nur C1 Blöcke erzeugt; mit einem zweiten Erzeuger kann ein einzelner Block die Frist eines Nachweises (P4) schließen und kurze Fristen von W und S sofort ablaufen lassen. Vorschlag der Sitzung „Quantengeld“: ein kurzes Buchspiel (120 s, wie bei der Bestellung) für alle Arten von W und S, deren Buchzeit eine Frist beginnt oder beendet, ab einem Stichtag mit Deploy-Wächter. Fertig heißt: Du gibst die Ausnahme mit ausdrücklichen Worten (sie steht dann wörtlich im PR) oder lehnst ab; die Spezifikation kommt vorher nach `forschung/`. Der Test, der B1 zeigt, liegt als Patch bei dir (`b1_nachweis_ende_test.patch`, Chat der Sitzung „Quantengeld“ am 06.12.); er gehört in den PR der Abhilfe. |
| E11 | Entscheiden: Grenze für lebende W-Noten und S-Token je Mensch (Befund B3, Nr. 65) | 06.12.2026 | entschieden 12.12.2026: Weg A | Deine Antworten am 12.12. abends: „Ich gebe dir hier meine Freigabe“, „E9 und e11“, „Finde einen Weg ohne mich !!!“, „Ich meine für e11“: Die Sitzung wählt den Weg selbst. Gewählt hattest du „E11: Weg A (Empfohlen)“ (Text der Option, von der Sitzung: „Sofort: Der Dienst auf C1 zählt je Ausgeber auch die lebenden Token (Kern-PR des Umbaus, F12). Mit QK1 kommt die Grenze je Mensch, mit QK2 die Laufzeit. Damit kann Nr. 65 als Nächstes in Schritt 1 starten.“). Umsetzung: Nr. 65 in Schritt 1. Der Punkt lautete: Heute kann ein Mensch mit 16 AEQ alle 16 Plätze einer Art belegen und weitere Ausgaben sperren. Möglich ohne Konsensänderung: Der Dienst von C1 zählt je Ausgeber auch die lebenden Noten und Token (Weg A; Weg B bleibt offen). Mit Konsensänderung (Ausnahme vom Feature-Stopp): eine Grenze je Mensch auf der Kette oder eine Laufzeit. Fertig heißt: Du wählst einen Weg oder nimmst das Restrisiko hin. **Seit dem 11.12.** gilt die Ausnahme für den ganzen Umbau (F12), und der Plan hat eine Grenze je Mensch in QK1 und eine Laufzeit in QK2. Weil Aequitas nur noch Quantengeld ist, sperrt der Befund dann das Geld selbst. Vorschlag der Sitzung: Weg A sofort (ein Kern-PR des Umbaus), Grenze je Mensch mit QK1, Laufzeit mit QK2. |
| E19 | Entscheiden: den Deploy-Lauf von `deploy-c1.yml` nach dem Merge von #805 freigeben | 12.12.2026 | erledigt 12.12.2026 | Von dir freigegeben. Lauf 49004446703 grün: im Log des Jobs `c1` „Stand: 7b6c8fc“, Nachkontrolle passt (Höhe 2333940 → 2333971); C1 läuft seit 18:03 UTC mit #805. Der Punkt lautete: #805 ändert Kern-Code im Image (`block.go`, `state.go`, `api.go`, `checkpoint_tx.go`, `divergenz_waechter.go`), der Merge startet also einen Lauf, der auf deine Freigabe der Umgebung `produktion` wartet. Freigeben, wenn seine CI grün ist, er auf `main` steht und kein neuerer dahinter wartet (wie E13, Archiv der Betreiberliste). Im Log des Jobs `c1` muss „Stand: …“ seinen Commit zeigen und die Nachkontrolle passen. Vorher oder dabei E9 prüfen. Bricht der Lauf ab, bleibt C1 unverändert; schick der Sitzung die Zeile „ABBRUCH …“. |
| E20 | Entscheiden: den Deploy-Lauf von `deploy-c1.yml` nach dem Merge von #808 (Nr. 133) freigeben | 12.12.2026 | offen, sobald #808 gemergt ist | #808 ändert `deploy/proxy-aufloesbar.sh`, das in der Pfadliste des Deploys steht. Sein Merge startet also einen Lauf, der auf deine Freigabe der Umgebung `produktion` wartet. Er baut denselben Kern-Code wie heute, nur mit neuem Commit, und startet C1 kurz neu. Danach prüft er zum ersten Mal E9 (Schritt „C1 findet seinen Proxy“). Freigeben, wenn seine CI grün ist, er auf `main` steht und kein neuerer Lauf dahinter wartet (wie E19). Im Log des Jobs `c1` muss „Stand: …“ seinen Commit zeigen und die Nachkontrolle passen. Endet der Schritt „C1 findet seinen Proxy“ rot, läuft der neue Stand weiter (keine Rücknahme). Die Abhilfe steht im Log unter den Zeilen mit `::error::`; schick diese Zeilen der Sitzung. |

### F. Quantengeld und Geparktes

| # | Punkt | Seit | Status |
|---|---|---|---|
| F1 | Preprint zum Quantengeld bei IACR ePrint einreichen, danach Vorlage 4 (`forschung/quantengeld/ANSCHREIBEN.md`) verschicken. Davon hängen Partner, Gerät und Gutachten ab | 02.12.2026 | offen (wieder seit 06.12.2026) |
| F2 | Präparatorinnen für Weg B, mindestens 12 (`docs/PILOT_PRAEPARATORINNEN_GESUCHT.md`); Partner mit Einzelphotonen-Aufbau für Weg C, kostenlos über eine Abschlussarbeit oder ein Praktikum an einer Uni (`forschung/quantengeld/ANSCHREIBEN.md`, Vorlage 5) oder über Kent und Bristol (Vorlage 4), beides nach F1; später ein Konto für eine Ionenfalle (kostenlos: AQT über Open Quantum, 50 $ je 90 Tage). Plan ohne Kapital: `forschung/quantengeld/UEBERGANG.md`, Abschnitt 10 | 17.11.2026 | offen (wieder seit 06.12.2026) |
| F3 | Iris: Referenzscanner kaufen, vorher drei Fragen an den Hersteller (`forschung/iris-station/`) | 02.12.2026 | geparkt |
| F4 | Mitbestimmung: Stichtag angehalten, Wahl Fahrplan #4 oder #6 | 02.12.2026 | geparkt. Ein neuer Stichtag fällt unter den Feature-Stopp. |
| F5 | PQ Stufe 1: `pq_ab_unix` setzen, nachdem eine echte Registrierung gültige PQ-Unterschriften gezeigt hat | 28.11.2026 | offen, Teil des Umbaus seit 11.12.2026 („Ja, ganzer Umbau“, F12). Vorher geparkt, weil eine Aktivierung im Kern unter den Feature-Stopp fiel. |
| F6 | Förderung | 27.11.2026 | ruht (deine Entscheidung vom 27.11.) |
| F8 | Anschreiben an den BMFTR-Verbund verschicken (`forschung/quantengeld/ANSCHREIBEN.md`, Vorlage 2): Speicher für Variante W | 18.11.2026 | offen, nach F1; gehört zu Stufe 3 (`UEBERGANG.md` Abschnitt 6) |
| F9 | Gutachten zum Quantengeld: eine Gutachterin oder einen Gutachter für `docs/QUANTENGELD_PRUEFAUFTRAG.md` finden | 18.11.2026 | offen. Vor Stufe 2; der Preprint (F1) ist der Weg dahin |
| F10 | Kostenloses Testkonto bei IQM Resonance (Starter) für den zweiten Anbieter in Weg B (Schritt B2 in `UEBERGANG.md` 10). Den Schlüssel nur als Secret der Umgebung eintragen, nie in den Chat | 06.12.2026 | offen, wenn B2 dran ist |
| F11 | **Wichtig:** Den Text des Releases `quanten-s-nachweis-a5acd868…` von Hand berichtigen, etwa eine Minute. Dein Ja vom 08.12.2026: „Ja, mit Vermerk“. Eine Sitzung darf Releases nicht ändern (GitHub antwortet 403, „not permitted for this session type“). So geht es: [Formular „Edit release“](https://github.com/hanoi96international-gif/Aequitas/releases/edit/quanten-s-nachweis-a5acd86829f9b42e88e1f53c537e20f364bdc498f9e62919fc7fdfd5b161ab0f) öffnen; „an der gewählten Stelle 0 0 bei 283.“ durch „an der gewählten Annahmestelle 0: 0 Fehler bei 283 Treffern.“ ersetzen; am Ende nach einer Leerzeile „Text berichtigt am TT.MM.JJJJ; Tag und Dateien unverändert.“ mit dem Datum des Tages anfügen; sonst nichts ändern, kein Haken bei „latest“ oder „pre-release“; „Update release“. Danach prüft eine Sitzung Text, Tag, Dateien, dass das Release keine Vorabversion ist und dass `latest` weiter `app-v1.3.3` ist. Die Zahlen im Release stimmen; das Skript ist seit #760 berichtigt. Das Release ist nicht unveränderlich (`immutable: false`). Dem Archiv muss trotzdem niemand glauben, `pruefen` rechnet gegen Wurzel und Proben auf der Kette nach | 08.12.2026 | **offen**, du; am 12.12.2026 um 18:05 UTC stand dort noch der alte Text (nachgesehen von der Sitzung). Deine Freigabe vom 12.12. abends (gewählt „F11: Release-Text“): Die Sitzung hat es gegen 18:06 UTC versucht, GitHub verweigert Sitzungen das Ändern von Releases („not permitted for this session type“, 403). Es geht nur von Hand oder durch eine Sitzung über einen freigegebenen Ordner deines PCs mit angemeldetem `gh` |
| F12 | Bestätigen, mit eigenen Worten: die Ausnahme vom Feature-Stopp im Kern für die Umstellung auf Quantengeld (Text der Option „Ja, Ausnahme“ in Abschnitt 1). Die Prüfung von #788 hielt eine eigene Bestätigung für eindeutiger als eine gewählte Option. Dazu: Gilt sie auch für den Tresor-Teil („Alles im Tresor“, damit auch PQ Stufe 1, F5)? | 11.12.2026 | erledigt 11.12.2026. Deine Worte: „1 Kern Änderungen pro Tag vorerst aufheben bis der Umbau erledigt ist“. Gewählt: „Ja, ganzer Umbau“ (auch der Tresor für alle, F5) und „Auch aufheben“ (keine Abkühlzeit). Jeder Kern-PR des Umbaus zitiert das, je Thema einer, etwa 400 Zeilen, CI grün und fertig, getrennte Prüfung. |
| F13 | Entscheiden: Was gilt, wenn beim Senden kein frischer Token da ist? Vorschlag der Sitzung: Token bleiben im Umlauf (wer mit einem Token bezahlt wird, bekommt wieder einen; das Netz hält einen Vorrat, den Sammelläufe auf dem Quantenrechner auffüllen). Ist der Vorrat leer, geht die Zahlung quantensicher aus dem Tresor, damit Senden immer geht. Vorher analysiert die Sitzung die Grenze von 16 lebenden Token, wie du es verlangt hast (Plan `forschung/quantengeld/UMSTELLUNG.md`). | 11.12.2026 | offen |
| F14 | Entscheiden: Wie werden die Behebung der Fehler und der Umbau auf Quantengeld verzahnt? Vorschlag der Sitzung vor deiner Antwort: erst 106 Teil 3 bis 108 (Wirkung hoch oder aus offenen Prüfungen), dann abwechselnd je ein PR aus den Fehlern und aus dem Umbau. Andere Wege: erst alle Fehler, dann der Umbau; oder der Umbau zuerst und die Fehler danach (auch dann werden alle behoben, auch die des klassischen Wegs, Auftrag vom 12.12.). | 12.12.2026 | bestätigt 12.12.2026: gewählt „F14: Lesart passt“ (Text der Option: „Alle Fehler werden behoben, auch die des klassischen Wegs, eingeordnet nach Bezug zum Quantengeld; zuerst, was das Quantengeld heute angreifbar macht, dann der Umbau im Wechsel mit dem tragenden Kern.“). Zuvor: beantwortet 12.12.2026, Lesart der Sitzung. Deine Worte: „Die Fehlerbeseitigung muss komplett auf das Quantengeld ausgelegt werden“. Die Sitzung liest das so: Jeder Fehler wird danach eingeordnet, wie er zum Quantengeld steht (Spalte Bezug), zuerst kommt, was das Quantengeld heute angreifbar macht oder dem Umbau den Boden nimmt, dann der Umbau im Wechsel mit dem tragenden Kern. Behoben werden alle Fehler, auch die des klassischen Wegs (dein Auftrag vom 12.12.: „Bei 1 alle Fehler beheben“): geht es um Sicherheit oder Verfügbarkeit, mit dem tragenden Kern, sonst danach; fällt der Weg vorher weg, mit dem Entfernen des Codes (Abschnitt 3). Meinst du es anders, sag es; dann ändert die Sitzung Abschnitt 3. |

## 5. Umbau auf Quantengeld

Plan und Begründung: `forschung/quantengeld/UMSTELLUNG.md` (Zielbild, Lücken und Umwege,
Kapazität: warum 16 Token und wie es 1000 und mehr werden). Was gesagt werden darf:
`forschung/quantengeld/UEBERGANG.md`, Abschnitt 6. Einzelheiten der Forschung:
`forschung/quantengeld/OFFEN.md` (ihre offenen Punkte stehen seit dem 12.12. hier: Nr. 120 bis
127, dazu E10, E11, F1 bis F13).

**Was gesagt werden darf** (gilt für App, Website, Store-Texte und PRs): Heute werden die Token
auf echter Quanten-Hardware vorbereitet und gemessen; vor doppeltem Ausgeben schützt aber die
Kette, nicht die Physik. Also nie „unkopierbar“, „durch Physik geschützt“, „Quanten-Bargeld“ oder
„Quantenwährung“, solange die Stufe das nicht trägt (Weg C, `WEG_C.md`). Quantensichere
Unterschriften heißen „quantensicher“ (`UEBERGANG.md` 6, `ANALYSE.md` 5d).

| Nr. | Schritt | Stand | Wer |
|---|---|---|---|
| QA1 | Wallet mit zwei Fächern (App): Senden aus dem Tresor, Empfangen an den Tresor, das klassische Senden fällt in der Wallet der App weg; WalletConnect behält es vorerst, mit Hinweis zum Umzug. | **QA1a erledigt** (Senden aus dem Tresor sicher: App #183, #184, #185). Offen: **QA1b** Fach Konto im Wallet-Tab und **QA1c** Fach Token und ein Kontostand (`03fec03` aus `claude/sharp-hamilton-u5hlfu` aufteilen; Fach „unlesbar“: kein Senden; Render-Test, Lint-Warnung); **QA1d** Tresor für jede Wallet der App, ohne alte Phrase eine eigene Tresor-Phrase, danach kein klassisches Senden mehr. Vorher Nr. 111 und 71. Einzelheiten zu QA1b/QA1c: `03fec03` liegt auf `claude/sharp-hamilton-u5hlfu` und nennt die Schritte noch A1b und A1c. | |
| QA2 | Viele Token je App; Schlüssel und Basen aus der Seed-Phrase; Wiederherstellen. | offen | |
| QA3 | Bezahlen und Empfangen mit Token (braucht QK3). Dabei auch Nr. 124 (Benachrichtigung, Hintergrund). | offen | |
| QA4 | Umzug von WalletConnect in die Wallet der App. Behebt mit: 68. | offen | |
| QK1 | Kern: Wurzel je Eintrag und kleine Einträge (Stichtag), neue Grenzen (`UMSTELLUNG.md` 3.3, Punkte 1 bis 4; dazu E11). Zuerst im Kern: Ohne Platz für viele Token trägt nichts Weiteres. Behebt mit: 65 (Grenze je Mensch), 121 (Register je Zeile). | offen | |
| QK2 | Laufzeit der Token; nach Ablauf geht der Wert an die Ausgeber-Wallet (zu Nr. 65 und E11). | offen | |
| QK3 | Die Vorlage nennt Empfänger und Betrag, mit Wechselgeld; jeder darf sie einreichen; die Stichprobe kommt aus einem Zufall, der erst nach der Vorlage feststeht. | offen | |
| QK4 | Sammelläufe: Werkzeug der Validatoren und Kette (ein Lauf für viele Bestellungen). Vorher messen, was ein Lauf kostet (Nr. 112). | offen | |
| QK5 | Startguthaben (1000 AEQ) als Token. | offen | |
| QK6 | Tresor für alle (F5): Grundeinkommen, Prüfer, Wächter, Treuhand, Unternehmen gehen vom Tresor aus. | offen | |
| QK7 | Website: Startseite, Explorer mit dem Lebenslauf jedes Tokens, dApp ohne klassische Überweisung. Behebt mit: 88. | offen | |
| QK8 | Stichtag: Zwischen Menschen geht nur noch Quantengeld. Das Datum setzt der Betreiber. | offen | |

Reihenfolge (Plan vom 11.12.): QA1 sofort; QK1 zuerst im Kern; dann QK2 und QK3 mit QA2 und
QA3; dann QK4 und QK5; dann QK6 und QK7; zuletzt QK8. Vor QA1b: Nr. 111 (App-PR zur Lese-Lücke
nach einem Wechsel der Biometrie, #796). Offen beim Betreiber: F13 (was gilt, wenn beim Senden
kein frischer Token da ist; bis dahin baut QA1 das Senden aus dem Tresor, das immer geht), E10,
F1, F2, F5, F8 bis F11, QK8 (Datum). E11 ist entschieden (Weg A, 12.12.).

## 6. Fehler im Code

Die Zeilen der Sichtung vom 02.12.2026 und alle späteren, mit Nr. = alte Zeile. Erledigte (E)
stehen nur im Archiv. Gruppen:

- **H**: wirkt heute im Einzelbetrieb. Zuerst beheben.
- **M**: wirkt erst mit mehreren Validatoren oder Coordinatoren. Vor E1 beheben und in den
  Prüfauftrag aufnehmen.
- **R**: bewusst hingenommenes Restrisiko, Begründung beim Eintrag.

Nicht übernommen, weil anderswo hier: Nr. 101 (Betrieb, steht als A8 in Abschnitt 4) und Nr. 103
(PQ Stufe 3.6, Teil des Umbaus, F5). Erledigt und deshalb nur im Archiv: Nr. 76 (App #169 und
#170; in der alten Tabelle stand die Gruppe noch auf H, der Text sagt „Erledigt“). „Übergabe,
Schritt N“ in den Zeilen meint die Übergabe im Archiv vom 12.12.: Schritt 3 = Nr. 109, Schritt
4 = Nr. 27, Schritt 5 = Nr. 31, Schritt 6 = Nr. 90, Schritt 7 = Nr. 66, Schritt 8 = Nr. 88, K6 =
Nr. 59 und 60; die übrigen Schritte (2, 2a, 2b, 9) früherer Übergaben sind erledigt. Einzelheiten zu 89 bis 100 (Code 1 bis 10, Audit,
Ratenbegrenzung, `BETA_BEREITSCHAFT.md`, `ERINNERUNG.md`) stehen im Archiv der alten `OFFEN.md`
in den Abschnitten „Code – danach“, „Audit 14.11.2026 – Stand“ und „Ratenbegrenzung – bekannte
Lücken“.

| Nr. | Eintrag | Gruppe | Bezug | Warum, Fix, Stand | Wer |
|---|---|---|---|---|---|
| 25 | Code 7b: Sperren ohne `defer` (`sperreOhneDefer`). Am 02.12. 41 Stellen in 29 Funktionen. Die 24 Lesestellen haben seit #716 (Kern 3) ein `defer`. Offen waren danach 17 Schreibstellen in 15 Funktionen; fünf davon haben seit #718 (Schreibsperren, Teil 1, `4e993238`) ein `defer`; es bleiben 12 in 10 Funktionen. Dazu, gefunden am 04.12. beim Gegenlesen des Kern-PR „Schreibsperren, Teil 1“ und schon vorher da: `shardedAccounts.Range` ruft den Rückruf unter der Sperre eines Shards und gibt sie ohne `defer` frei, und die Sperrprüfung (`gepruefteSperre`) erfasst die Shard-Sperren nicht. Bricht der Rückruf ab (in `ExportSnapshot` nur bei einem Konto `nil`), bleibt die Sperre des Shards liegen, auch nach #718 (Prüfung von #718, Hinweis 1; Übergabe, Schritt 3). | **H** | trägt | Eine Panik zwischen `Lock` und `Unlock` lässt die Sperre liegen. Der einzige Validator steht dann. Der Wachhund meldet das, heilt es aber nicht. Schreibstellen nicht mit bloßem `defer`, sondern je Stelle geprüft (Plan in der Übergabe). **Erledigt mit #716 (Kern 7):** Die Prüfung erfasst `TryLock`/`TryRLock`; `NeuesteBlockZeit` und die Sperre der Leistungsprobe geben mit `defer` frei. **Teil 2 erledigt mit #727 (`1247cd37`):** zehn der zwölf Schreibstellen. Wo nach einer Panik ein halber Zustand bleiben kann, startet der Knoten unter der Sperre neu (`zustandAendern`; neu `neustartSperre` für Import und Resync mit Datenbank; in `replayTransactions` ein `defer` mit `recover` und `panikNeustart`). Sonst gibt ein `defer` frei, mit Nachweis im PR (`pruneOldDAGBlocks`, `queueOrphan`, `repairUnreplayedBlocks`, `ausduennenEinmal`). Seit #730 (`3e224d9b`, Prüfung von #727, niedrig 1) meldet die Wache auch ein direktes `cs.mu.Unlock()` neben `defer X.beiPanik()`. **Teil 3 erledigt mit #733 (`4fe471c6`):** `AddPeerBlock` mit `dagSperre` (Gegenstück zu `neustartSperre` für `dag.mu`); Panik beim Prüfen gibt frei (Nachweis im PR), Panik beim Einhängen startet unter `dag.mu` und `replayMu` neu. In `sperreOhneDefer` bleibt nur `TryLockAddrs (Try)` (Übergabe, Schritt 3). Die Wache meldet seitdem auch ein freigebendes `defer` nach `defer X.beiPanik()` (Prüfung von #730, niedrig 1). **Nachzug erledigt mit #735 (`7c096660`, Prüfung von #733, N1, H1 bis H3):** Die Wache meldet auch ein freigebendes `defer` *vor* `beiPanik`, außer jeder Weg durch dieses `defer` verlässt die Funktion vorher (Weg ohne Datenbank in `runAtomicWithOutbox`). Seit dem zweiten und dritten Commit von #735 (erste Prüfung von #735, Hinweis 1; Nachprüfung, N1 und H1) steht ein `defer X.beiPanik()` nur direkt nach dem `Lock` einer geprüften Sperre; jedes andere, auch mit Marke oder geklammert, ist ein Fund. Geklammerte Aufrufe zählen wie ungeklammerte. Seit dem vierten Commit (zweite Nachprüfung, N1 und H1) meldet die Wache auch ein `Lock` außerhalb einer Anweisungsliste und ein `X.entsperren()` ohne vorangehendes `defer X.beiPanik()` mit demselben `X`. Seit dem fünften Commit (dritte Nachprüfung, N1 und H1–H3) gilt ein `defer X.Lock()` nur direkt nach `X.Unlock()` mit demselben `X`; die `entsperren`-Regel nimmt nur die drei `beiPanik`-Methoden mit vollem Namen aus, und ihre Grenzen (Stelle im Quelltext, keine Wege) stehen im Kommentar. Seit dem sechsten Commit (vierte Nachprüfung, N1 und H1) gilt die Ausnahme `X.Unlock(); defer X.Lock()` nicht in einer Schleife und nicht in einer Funktion mit `goto`, und jedes `entsperren`, das nicht selbst ohne Argument aufgerufen wird, ist ein Fund. Seit dem siebten Commit (Prüfung von #733, H2) ist jede Sperrmethode (`Lock`, `Unlock`, `RLock`, `RUnlock`, `TryLock`, `TryRLock`), die nicht ohne Argument aufgerufen wird, ein Fund „(Methodenwert)“. Der Fehlalarm bei `…entsperren(); dag.mu.Lock(); defer dag.mu.Unlock()` bleibt bewusst und steht im Kommentar. `IsValidatorSuspended` gibt `cs.penaltyMu` mit `defer` frei, die Wache erfasst `cs.penaltyMu`. **Nachzug erledigt mit #737 (`e3eec2fa`, fünfte Nachprüfung von #735, H1 und H2):** Die Wache meldet `RLocker`, `NewCond`, `sync.Locker` und `sync.Cond`, auch in Signaturen und auf Paketebene, dazu einen Punkt-Import von `sync`; die Kommentare sagen, dass die Regeln nur den Namen vergleichen. Ein eigenes Interface und ein anderer Name (etwa `m := &cs.mu; m.Lock()`) bleiben als Grenze; sie stehen in der Beschreibung von #737 („Nicht hier“), in den Kommentar der Wache kommen sie mit Schritt 4 der Übergabe. Offen als Hinweise: `repairUnreplayedBlocks` hält `dag.replayMu` ohne `defer` um `replayTransactions`, und die Prüfung erfasst `replayMu` nicht (schon vorher so; seit #727 startet eine Panik im Nachspielen den Knoten vorher neu). Ebenso hielte eine Panik in `replayInCanonicalOrder` außerhalb von `replayTransactions` (`AddPeerBlock`) `replayMu` fest (#733, „Nicht hier“; Übergabe, Schritt 2). **Beides erledigt mit #746 (Übergabe, Schritt 2b):** `AddPeerBlock` und `repairUnreplayedBlocks` nehmen `replayMu` mit `nachspielSperre`; verlässt eine Panik oder `runtime.Goexit` die Sperre, startet der Knoten unter ihr neu. Die Wache erfasst `replayMu`. `runtime.Goexit` unter der Sperre behandeln die Stellen verschieden: `neustartSperre`, `dagSperre` mit Neustart und seit #746 `nachspielSperre` starten neu, `zustandAendern` und der `defer` in `replayTransactions` geben frei (Prüfung von #727, Hinweis 1; im Produktivcode ruft niemand unter diesen Sperren `Goexit`; Übergabe, Schritt 9). **Erledigt mit #751 (Übergabe, Schritt 9):** Beide starten jetzt auch bei `runtime.Goexit` unter der Sperre neu. Ein Merker `regulaer` steht nach `fn()` beziehungsweise direkt vor jedem regulären `return` unter `cs.mu`; Tests: `goexit_neustart_test.go`. |  |
| 26 | **Neu 05.12. (#735, „Nicht hier“): Sperrprüfung offen nach einem Ladefehler.** `loadPenaltyCacheLockedCtx` setzt `penaltyCacheLoaded` vor der Abfrage. Nach einem Abfragefehler (seit #735 auch nach einer Panik beim Laden) ist der Zwischenspeicher leer oder teilweise gefüllt (`rows.Err()` wird nicht geprüft), und bis zum nächsten `invalidatePenaltyCache` oder Neustart gilt ein fehlender Validator nicht als gesperrt (erste Prüfung von #735, H2). | **M** | trägt | Bewusst so gebaut („fail open, like the old per-call path did“), damit ein Datenbankfehler nicht jeden Peer-Block aufhält. Im Einzelbetrieb kommt kein Block von einem gesperrten Erzeuger. Vor E1 entscheiden, ob die Prüfung abschließen soll (Folgen für den Takt). |  |
| 27 | **Neu 05.12. (beim Vorbereiten des Rests von 7b): Weitere Sperren ohne `defer`.** Die Wache liest nur das Paket `x/humanity/keeper` und erfasst dort nur die Sperren in `gepruefteSperre` (`cs.mu`, `dag.mu`, `state.mu`, `cs.penaltyMu`, seit #745 `replayedMu` und seit #746 `replayMu` nach der Endung; `d.mu`, `w.mu` und `offeneVorbehalteMu` nach dem ganzen Namen). Ein Durchlauf mit `go/parser` über die Go-Pakete des Kerns (ohne Tests) fand in `x/humanity/keeper` 221 Stellen an 76 weiteren Sperren, etwa `dag.replayedMu` (10, darunter `collectUnreplayedAncestors` um eine rekursive Suche), `dag.syncPeerMu` (19), `dag.orphansMu` (10), `dag.softRetryMu` (8). Dazu kommen 5 Stellen an 3 Sperren in `x/humanity/mpc` und 10 an 5 in `x/humanity/wal` (darunter `w.mu` in `wal.go`, eine andere Sperre als `w.mu` in `keeper`); diese Pakete liest die Wache nicht. `cmd/aequitasd`, `bereiche` und `secp` haben keine. Gezählt ist jedes `X.Lock()` und `X.RLock()`, das als eigene Anweisung in einer Anweisungsliste steht und nach dem nicht direkt ein `defer` folgt; in `keeper` ohne die Sperren aus `gepruefteSperre`. Seit #745 (Übergabe, Schritt 2a) gibt `replayedMu` jede Stelle mit `defer` frei, und die Wache erfasst sie; in `keeper` bleiben 211 Stellen an 75 Sperren (gleiche Zählung, 06.12.). Seit #746 (Schritt 2b) erfasst die Wache auch `replayMu` (`ProduceBlock` mit `defer`, `AddPeerBlock` und die Reparatur mit `nachspielSperre`); in `keeper` bleiben 209 Stellen an 74 Sperren. | **H** | trägt | Wie 7b: Löst etwas zwischen `Lock` und `Unlock` eine Panik aus, bleibt die Sperre liegen. Viele Stellen setzen nur Felder, dort gibt es keine Panik. Sichten je Sperre: Ruft der Abschnitt Code, der eine Panik auslösen kann, und ist er von außen erreichbar? Dann `defer` oder Neustart unter der Sperre, und die Sperre in die Wache; die Wache liest dann auch `mpc` und `wal`. Übergabe, Schritt 4. |  |
| 31 | **Neu 04.12. (Prüfung von #712, Befund 1, schon vorher vorhanden):** Nach einem Commit, der als gescheitert gemeldet wurde, aber geschah, schreibt das Zurückrollen Löschungen in `chain_accounts` (neue Konten) und Werte in `chain_config` ohne Versionsprüfung zurück. Kontozeilen haben eine. | **H** (niedrig, selten) | klassisch | Die Datenbank kann einen Mischstand tragen, den der Neustart lädt. Fix: Meldet der Commit einen Fehler, startet der Knoten sofort neu, unter der Sperre und ohne Speicher, Nullifier oder Datenbank anzufassen (`commitOderNeustart`, `atomic_abschluss.go`); der Zustand kommt dann aus der Datenbank. Je ein Kern-PR (Übergabe, Schritt 5): a die Wege unter `cs.mu`, b die Schnellpfade, c Import und Resync, d das Upgrade eines Contracts (Zeile unten). **Teil a erledigt mit #753:** `runAtomicWithOutbox`, `runAtomicDistributionWithOutbox` und `replayTransactions` committen über `commitOderNeustart`. Meldet lib/pq `ErrInFailedTransaction` (eine Anweisung davor war gescheitert und wurde übergangen, etwa in `MarkBlockReplayed`), ist sicher nichts festgeschrieben: Dann rollen die drei zurück und weisen ab wie vor dem Commit, ohne Neustart (`errNichtFestgeschrieben`; Prüfung von #753, H1). Tests: `commit_neustart_test.go`, `commit_nichts_festgeschrieben_test.go`. **Teil b erledigt mit #764:** `transferConcurrent`, `registerHumanConcurrent` und `processTransferBatchConcurrent` committen über `commitOderNeustart`, mit dem Zweig `errNichtFestgeschrieben` wie in a. `schnellpfadFenster` hält das Fenster vom Beginn der Transaktion, bis der Speicher wieder zur Datenbank passt; eine Panik oder `runtime.Goexit` darin startet unter den Sperren neu. Tests: `commit_schnellpfade_test.go`. **Teil c erledigt mit #765:** `ImportSnapshotFromURL` und `wendeResyncSnapshotAn` committen über `commitOderNeustart` (Neustart unter `cs.mu`; nur `errNichtFestgeschrieben` nimmt zurück). Tests: `commit_schnappschuss_test.go`. Offen bleibt d (Zeile unten). |  |
| 33 | **Neu 06.12. (beim Lesen für Schritt 5 der Übergabe, schon vorher da):** Upgrade eines Contracts (`contract_deploy.go`): Scheitert die Sicherung der Speicherplätze (`LoadAllStorageSlots`), läuft das Upgrade mit einer Warnung weiter und löscht den Speicher. Scheitert danach ein Schritt, hat `restoreOnFailure` nichts zum Zurückschreiben. Fehler beim Zurückschreiben (`SaveContract`, `SaveStorageSlot`) übergeht es, der Knoten läuft weiter. | **H** (niedrig, nur V7) | klassisch | Läuft nur beim Start einer V7-Kette mit neuem Contract-Code, also nur durch den Betreiber. Die Live-Kette ist V8 (`genesis.json`), dort läuft dieser Weg nicht. Fix (Übergabe, Schritt 5, Teil d): ohne Sicherung kein Upgrade (fail-closed); ein Fehler beim Zurückschreiben oder ein gescheiterter Commit startet neu. Eigener Kern-PR. |  |
| 34 | **Neu 06.12. (beim Lesen für Schritt 5 der Übergabe, schon vorher da):** Scheitert ein Import oder Resync (`snapshot.go`) vor dem Commit, nehmen `revertInMemory` und `restoreInMemory` nicht alles zurück, was der Weg vorher im Speicher geändert hat, etwa `unternehmen` und `umlaufRunde`. Beim Import bleiben auch die Blattwerte der neuen Konten in `accountSetXOR` (aus `saveAccountToDBCtx`). | **H** (niedrig, selten) | trägt | Der Speicher trägt dann Teile des Snapshots bis zum Neustart, die Wurzel ist bis dahin falsch. Fix: alles zurücknehmen oder nach dem Fehler neu starten. Eigener Kern-PR nach Schritt 5 der Übergabe. |  |
| 35 | **Neu 06.12. (Verdacht, beim Lesen für Schritt 5 der Übergabe):** Der Flush-Arbeiter schreibt WAL-Sätze verzögert nach Postgres. Der Import setzt die Untergrenze auf den Kopf des WAL, ohne vorher zu leeren. Ob nach einem Absturz kurz danach Sätze verloren gehen können, ist offen. | **H** (zu prüfen) | trägt | Nur mit `AEQUITAS_WAL_ENABLED`. Prüfen, dann Fix mit Missbrauchstest oder Begründung hier. |  |
| 40 | **Neu 06.12. (beim Schreiben von Schritt 5a, schon vorher vorhanden):** Meldet in `ProduceBlock` der Commit von `SaveBlockWithPendingTxsAtomic` oder `SaveBlockMitKorb` einen Fehler, obwohl er geschah, steht der Block in der Datenbank, und seine Zeilen in `pending_txs` sind gelöscht. Im Speicher-DAG steht er nicht, und verbreitet wird er nicht (`return nil`). Mit Speicherkorb (`AEQUITAS_BLOCK_AUS_SPEICHER`; auf C1 setzt `deploy/perf-c1-setzen.sh` ihn an) legt die Freigabe danach (`zurueckLegen`) seine Überweisungen in den Korb zurück, und der nächste Block nimmt sie ein zweites Mal. Ohne Korb stehen sie nur in diesem Block. | **H** (niedrig, selten) | trägt | Zweimal angewandt wird nichts (Prüfung von #751, Punkt 1): Der Erzeuger spielt seine eigenen Blöcke nicht nach, und jeder andere Knoten lehnt beim Nachspielen einen Block mit einer verbrauchten Nonce ganz ab (`naechsteNoncenFuerBlockLocked`, Pflicht seit `signierteUeberweisungenAbUnix`, also vor der Genesis). Die Folge ist ein Erzeuger, der vom Netz abweicht. Nach seinem nächsten Neustart steht der Block in seinem DAG (`LoadBlocksFromDB`). Holt ein anderer Knoten ihn dann, lehnt er ihn mit Korb ab, weil er die Überweisungen schon aus dem nächsten Block kennt. Ohne Korb fehlen dem Netz die Überweisungen bis dahin, der Erzeuger hat sie angewandt. Den Ablauf nach dem Neustart hat niemand im Einzelnen nachgeprüft. Selten, weil der Commit gelingen und trotzdem einen Fehler melden muss. Fix wie in Schritt 5: Meldet der Commit beim Speichern einen Fehler, startet der Knoten unter `dag.mu` und `replayMu` neu, ohne freizugeben. Eigener Kern-PR. |  |
| 41 | **Neu 07.12. (beim Schreiben von Schritt 5b, schon vorher vorhanden):** Meldet in `flushWALBatch` der Commit einen Fehler, obwohl er geschah, legt `flushWALBatchUndAbschliessen` den Stapel zurück in die Schlange. Der nächste Versuch schreibt seine Zeilen in `pending_txs` ein zweites Mal: `pending_txs` hat keine Eindeutigkeit über `wal_seq` (nur den Index `idx_pending_txs_offen_seq`), und der Vermerk in `wal_ausgang_vermerk` (`ON CONFLICT DO NOTHING`) hält die Zeile nicht auf. Die Salden schreibt der Versuch wegen der `wal_seq`-Prüfung nicht doppelt. Nur ohne Speicherkorb: Mit Korb schreibt der Flush keine Zeilen (`ohneOutbox`). | **H** (niedrig, selten) | trägt | Weder `LoadPendingTxs` noch `ProduceBlock` fangen eine doppelte `TxHash` ab (gesucht am 07.12.); die Überweisung kommt ein zweites Mal in einen Block. Zweimal angewandt wird sie nicht (Prüfung von #751, Punkt 1): Die anderen Knoten lehnen den Block wegen der verbrauchten Nonce ab (`naechsteNoncenFuerBlockLocked`, im selben Block über den laufenden Stand, in einem späteren über `NaechsteNonce`). Der Erzeuger hat ihn gespeichert, spielt ihn nicht nach und weicht ab. Selten, weil der Commit gelingen und trotzdem einen Fehler melden muss. Fix: Meldet der Commit einen Fehler, startet der Knoten neu (`commitOderNeustart`). Der Wiederanlauf schreibt fehlende Zeilen anhand des Vermerks nach, ohne Doppel. Eigener Kern-PR. |  |
| 46 | **Neu 07.12. (beim Bau zu Zeile 42, schon vorher vorhanden):** `rebuildStateAccumulators` (`state.go`) rechnet `accountSetXOR`, die Zahl der Menschen und `nullifierSetXOR` aus dem Speicher, wenn mit Datenbank die Abfrage der Tabelle scheitert, ohne Meldung. Zeilen, die sich nicht lesen lassen, überspringt es, und `rows.Err()` prüft es nicht. Mit Datenbank ist der Speicher nur ein Ausschnitt (Konten bis `maxInMemAccounts`, Nullifier siehe die Zeile zu `ExportSnapshot`). | **H** (niedrig) | trägt | Die Summen und damit die StateRoot stimmen dann nicht. Das zeigt erst der nächste Block, und der Knoten weicht ab. Läuft beim Start, nach Import und nach Resync; ein Lesefehler direkt danach ist selten. Fix: mit Datenbank nur aus der Tabelle; scheitert das Lesen, fail-closed statt mit einer falschen Summe weiterzulaufen. Eigener Kern-PR. |  |
| 47 | **Neu 07.12. (beim Bau zu Zeile 42, schon vorher vorhanden):** Der Zwischenspeicher `cs.nullifiers` hat die Grenze `maxInMemNullifiers` (500.000) nur beim einzelnen Eintragen (`tryClaimNullifierLocked`, `SaveNullifier`). `loadFromDB` beim Start, der Snapshot-Import und der Resync legen alle Nullifier hinein. | **H** (niedrig) | trägt | Der Speicher wächst mit der Zahl der Nullifier ohne Grenze; heute sind es wenige Tausend. Mit Datenbank ist der Zwischenspeicher nur eine Abkürzung (`nullifierBenutzt` und `GetWalletByNullifier` fragen sonst die Tabelle). Fix: mit Datenbank überall dieselbe Grenze; ohne Datenbank ist die Map die Quelle und bleibt vollständig. Erst nach dem Fix zum Export (Zeile zu `ExportSnapshot`), der sonst Einträge verlöre. |  |
| 48 | **Neu 08.12. (beim Bau zu Zeile 44, schon vorher vorhanden):** `ExportSnapshot` (`snapshot.go`) kopiert Konten, Pool und Noten unter `cs.mu`. Treuhand (`escrow_accounts`), Validator-Register und -Verlauf, die Unternehmen und die Werte aus `chain_config` (`last_ubi_at` und weitere) liest es erst nach dem Freigeben der Sperre, im dann letzten Stand. Die Höhe des Snapshots kommt aus `a.blockchain.Height` (von `handleSnapshot` mitgegeben, gerufen direkt vor der Sperre), ohne dass `dag.mu` über den Export gehalten wird. Läuft dazwischen ein Block, trägt der unterschriebene Snapshot Teile verschiedener Blöcke, etwa die Konten vor und die Treuhand nach dem Block, oder die Höhe N mit dem Zustand nach N+1. | **H** (niedrig, selten) | trägt | Ein Knoten, der daraus aufsetzt, überspringt beim Nachspielen alles bis zur Höhe des Snapshots (`snapshot_import_height`). Passt der Zustand nicht zu ihr, wendet er einen Block doppelt oder gar nicht an und weicht ab; eine abweichende Wurzel wird heute nur gemeldet (`BETA_BEREITSCHAFT.md` 2). Das Fenster ist kurz: zwischen Höhe und Sperre ein Aufruf, die Lesevorgänge direkt nach der Sperre. #762 vergrößert es nicht (die Höhe kommt nach dem Warten auf Platz und Verbindung, die Nullifier werden zuletzt gelesen). Fix: die Tabellen im festgelegten Stand der Transaktion des Exports lesen (`nullifierStand`), die Unternehmen unter der Sperre kopieren, die Höhe passend zum Zustand unter der Sperre bestimmen (Weg offen). Eigener Kern-PR. |  |
| 49 | **Neu 08.12. (beim Beheben der Prüfung von #767, Punkt 2; schon vorher vorhanden):** Vier Tests mit Lesern prüfen erst nach dem Anhalten der Leser, ob jeder Leser lief: `TestNullifierSchreiber_NebenNullifierBenutzt_OhneDB` und `…_RealDB` (`nullifier_schreiber_test.go`), `TestWurzel_SummenUnterIhrerSperre_OhneDB` und `TestWurzel_ParallelZuSchnellpfaden_RealDB` (`rlock_leser_test.go`). Ob die Leser vor dem Ende der Schreiber überhaupt liefen, hängt vom Scheduler ab. Liefen sie nicht, wird der Test falsch rot, und Lesen und Schreiben überlappten womöglich gar nicht. In `TestNullifier_ZurueckrollenNebenNullifierBenutzt_RealDB` behebt #767 dasselbe (`leserLaufen`). | **H** | Umfeld | Nur Tests: ein falsches Rot in der CI oder ein Lauf, der den Wettlauf nicht zeigt. Fix wie in #767: vor den Schreibern warten, bis jeder Leser eine Runde hinter sich hat. Eigener PR nach #767. |  |
| 54 | **Neu 09.12. (beim Bau zu Zeile 50, schon vorher vorhanden):** `snapshotForRollback` (`state.go`) hält nur `cs.mu.RLock` und ruft `snapshotForRollbackLocked`. Das lädt mit `ladeKontenCtx` kalte Konten und setzt sie in `cs.accounts` ein, was nur unter `cs.mu.Lock()` sein darf (Zeile 50). Im Produktivcode ruft `snapshotForRollback` niemand; die Wege dort halten `cs.mu.Lock()` und rufen `snapshotForRollbackLocked`. Nur Tests rufen es. | **H** (niedrig, nur Tests) | Umfeld | Kein Weg im Knoten erreicht es. Ein künftiger Aufrufer bekäme dieselbe Lücke wie in Zeile 50. Fix: in eine Testdatei verschieben (toter Code im Kern), im PR zu Zeile 49 (Übergabe). |  |
| 59 | **Neu 11.12. (beim Bau von K2, schon vorher vorhanden):** Weitere Ansichten zeigen ein kaltes Konto mit Zeile wie eines ohne Zeile, weil sie nur `cs.accounts` lesen. `handleUnternehmenListe` (`/api/unternehmen`, öffentlich) zeigt für ein kaltes Unternehmen `guthaben` 0. `StaffelStandVon` gibt für ein kaltes Konto nichts zurück: In `/api/balance` fehlt dann `staffel` (die übrigen Felder dort liest `readAccount` aus der Zeile), in der Antwort von `/api/staffel/einspruch` steht `null`. | **H** (niedrig, erst ab 5 Mio. Konten) | trägt | Nur die Antwort ist falsch. Fix wie in Zeile 55: vor der Sperre mit Frist lesen, ohne einzusetzen; für die Liste alle kalten Unternehmen in einer Abfrage, mit fester Grenze. Mit Missbrauchstest. Eigener Kern-PR, nach K2 (Übergabe, K6). |  |
| 60 | **Neu 11.12. (beim Bau von K2, schon vorher vorhanden):** `handleLivenessRenewal` (`/api/liveness-renewal`, öffentlich, hinter `erneuerungsGrenze` und `zumLeiter`) prüft vor der Annahme unter `cs.mu.RLock`, ob das Konto ein Mensch mit offenem Staffelrest ist und ab wann es erneuern darf. Das Konto liest es dabei nur aus `cs.accounts`. Für einen kalten Menschen mit offenem Rest antwortet es deshalb 409 („no staged grant on this wallet“), obwohl der atomare Teil danach das Konto unter `cs.mu.Lock()` laden würde. | **H** (niedrig, erst ab 5 Mio. Konten) | trägt | Fail-closed: Angenommen wird nichts, die Prüfung ab Tag 7 bleibt. Aber ein kalter Mensch kann seine Lebendigkeit nicht erneuern, und sein Staffelrest bleibt gesperrt, bis ein anderer Weg das Konto lädt, etwa eine Überweisung. Fix: das Konto vor der Sperre mit Frist lesen wie in Zeile 55 (`kontoVorLesen`, `ansichtsKontoLocked`). Mit Missbrauchstest. Eigener Kern-PR, nach K2 (Übergabe, K6). |  |
| 61 | **Neu 11.12. (beim Bau von K2):** Außerhalb der Tests lesen 152 Funktionen in `x/humanity/keeper` `cs.accounts` direkt (`Get` oder `Range`). Gefunden sind bisher die Zeilen 50 bis 53 und 55 bis 60: Ein kaltes Konto wird dort wie eines ohne Zeile behandelt, ohne `cs.mu.Lock()` eingesetzt, oder eine Abfrage hat keine Frist. Eine vollständige Durchsicht fehlt. | **H** | trägt | Summen für den Konsens, etwa die Zahl der Menschen für das Grundeinkommen, zählen mit Datenbank in der Datenbank (`countHumanAccountsLocked`), nicht im Speicher. Fix: jede der Funktionen einordnen (Konto vorher unter `cs.mu.Lock()` geladen, oder Ansicht oder Vorprüfung?) und dabei auf Abfragen ohne Frist auf öffentlichen Wegen achten (wie Zeile 56, etwa `briefMensch`). Jeder Befund kommt in eine eigene Zeile. Als Aufruf zählt auch ein Methodenwert, etwa `cs.gruenderStand`, das `umlaufBetrag` und `umlaufBetragRoh` an `umlaufBetragMit` und `umlaufBetragRohMit` übergeben. |  |
| 62 | **Neu 06.12. (Nachprüfung auf #743, H12):** 24 Testskripte unter `scripts/` (Job `workflows`) starten `python3 -m http.server` auf einem Zufallsport zwischen 20000 und 39999 und warten, bis unter dem Port etwas antwortet (fünf Versuche). Lauscht dort zufällig ein fremder Prozess, kann der eigene Server nicht binden, die Schleife hält den fremden für den eigenen, und die Fälle melden ein falsches Urteil. Ein bloß belegter Port lauscht nicht und fällt nicht darunter. | **H** (niedrig, selten) | Umfeld | Nur die CI, kein Code der Kette. Fix: wie `test_offline_nicht_verpasst.sh` seit #743 Port 0 binden und den Port aus einer Datei lesen, mit Gegenprobe „fremder Server lauscht auf dem Port“. Eigener PR. |  |
| 63 | **Neu 06.12. (Prüfung des Quantengelds, B1): Das Ende eines S-Tokens lässt sich zurückdatieren.** Ab dem Ende laufen die Frist des Nachweises (P4, `quantenSNachweisFrist`, 7 Tage) und die Sperre des Pfands der Inhaberin (P3). Das Ende ist die Buchzeit der letzten Offenlegung (`quanten_w_s_offenlegen`, `quantenSIPfandEnde`, `quantenSNachweisAnlegen`), und diese Buchzeit darf `quantenWBuchSpiel` (7 Tage + 60 s) vor dem Block liegen (`quantenWBuchZeit`). Ein Erzeuger kann das Fenster des Nachweises damit schließen, bevor die andere Stelle es nutzen kann, und das Pfand der Inhaberin wird sofort frei. P4 hat das nur für die Anmeldung des Nachweises bedacht (kurzes Buchspiel, `forschung/quantengeld/DEZENTRAL.md`, P4), nicht für den Beginn der Frist. Ebenso beginnt die Haltezeit des Pfands je Präparatorin (P2, 30 Tage, schlafend) bei der Buchzeit der Abmeldung. Ein Test zeigt es; er ist heute rot und liegt darum als Patch beim Betreiber (`b1_nachweis_ende_test.patch`, 06.12., Betreiberliste E10). | **M** | Quantengeld | Heute erzeugt nur C1 Blöcke und könnte die Anmeldung ebenso weglassen. Mit einem zweiten Erzeuger (E1) reicht ein einziger Block. Die Abhilfe ändert den Konsens und braucht einen Stichtag, also eine Ausnahme vom Feature-Stopp (Betreiberliste E10): ein kurzes Buchspiel (120 s wie bei der Bestellung) für alle Arten von W und S, deren Buchzeit eine Frist beginnt oder beendet, oder Fristen ab Ende + 7 Tage + Buchspiel. Ein Stichtag zusammen mit B2. |  |
| 64 | **Neu 06.12. (Prüfung des Quantengelds, B2): Die kurzen Fristen von W und S beginnen bei einer Buchzeit, die sich zurückdatieren lässt.** Die Antwortfrist einer W-Anfrage (`quantenWFristAntwort`, 600 s) beginnt beim Zufall (`Gezogen`), die Frist der Offenlegung (`quantenWFristOffen`, 30 min) bei der Antwort oder bei der Anmeldung eines S-Tokens. Diese Buchzeiten dürfen ebenfalls 7 Tage + 60 s vor dem Block liegen; `zufall` (`quanten_w_register.go`) prüft nicht einmal, dass der Zufall nach der Anfrage liegt, `antworten` nicht, dass die Antwort nach dem Zufall liegt. Ein Erzeuger kann eine Frist so ablaufen lassen, bevor der Halter oder die Validatoren handeln konnten. Bei W zählt eine verpasste Antwort als Fehlversuch (`durchgefallen`): Das Pfand der Anfrage geht an das Grundeinkommen, nach `quantenWFehlMax` Fehlversuchen ist die Note für Prüfungen gesperrt (Einlösen geht noch). Verpasst die Offenlegung ihre Frist, kommt das Pfand zurück. In beiden Fällen sind die gezogenen Stellen verbraucht; reichen die freien Stellen danach nicht mehr für eine Einlösung, stirbt die Note, und ihr Wert geht an das Grundeinkommen (`erschoepft`). Trifft es die letzte mögliche Einlösung, geschieht das sofort. Bei S endet eine abgelaufene Anmeldung ohne Fehlversuch; der Token bleibt, die Einlösung verzögert sich. Der Erzeuger gewinnt nichts; der Halter verliert Pfand und Stellen, bei W unter Umständen den Wert. | **M** | Quantengeld | Wie B1: Heute kann nur C1 das, und C1 könnte auch einfach zensieren. Dieselbe Abhilfe und derselbe Stichtag wie B1 (Betreiberliste E10). |  |
| 65 | **Neu 06.12. (Prüfung des Quantengelds, B3): Die Plätze für lebende W-Noten und S-Token laufen nie ab.** Das Register nimmt höchstens 16 Noten und 16 Token (`quantenWNotenHoechstens`, `quantenWTokenHoechstens`). Eine Note oder ein Token lebt, bis er eingelöst wird oder stirbt. Der Dienst von C1 bestätigt jedem Menschen mit 1 AEQ Guthaben eine Ausgabe nach Weg A (`praegerTauglich`), höchstens 4 noch nicht geprägte zugleich; geprägte zählen nicht mehr. Ein Mensch mit 16 AEQ Deckung kann so alle Plätze einer Art belegen und jede weitere Ausgabe sperren, solange er will. Sein Geld bleibt seins, er kann einlösen. Über Weg B geht es langsamer (eine Bestellung je Mensch zugleich, Pfand). | **H** (mittel) | Quantengeld | Wirkt heute im Hauptnetz und braucht keinen zweiten Erzeuger, anders als B1 und B2: Mit 16 AEQ, für beide Arten mit 32 AEQ, sperrt ein einzelner Mensch die Ausgabe von W und S für alle, ohne Frist und ohne Kosten außer gebundenem Geld. Kein Wert geht verloren. Nach der Prüfung von #748 (N3) von niedrig auf mittel. Ohne Konsensänderung: Der Dienst zählt je Ausgeber auch die lebenden Noten und Token (dann braucht es mehrere Menschen; Weg B bleibt offen). Mit Konsensänderung (Stichtag, Ausnahme vom Feature-Stopp): eine Grenze je Mensch auf der Kette oder eine Laufzeit. Entscheidung: Betreiberliste E11. |  |
| 66 | **Neu 03.12. (Nachprüfung von #221 und #222):** `pushSchlangen` (`push_reihenfolge.go`) hat keine Obergrenze und wird nie aufgeräumt. Jede Partner-Adresse, an die je gepusht wurde, behält eine Goroutine und eine Schlange mit 64 Plätzen. Ist die Schlange voll, startet jeder weitere Push eine eigene Goroutine (`push-ueberlauf`). Sie lebt bis zu zwei Fristen (höchstens rund 30 s) und hält die Nutzlast des Blocks. | **H** (niedrig) | trägt | Partner kommen nur mit `PEER_SECRET` oder Validator-Schlüssel hinzu, gleichzeitig höchstens `maxSyncPeers` = 20. Ein hängender Partner bindet trotzdem Speicher für die Blöcke der letzten rund 30 s. Fix: die Schlange schließen, wenn der Partner aus `activeSyncPeers` fällt; bei vollem Puffer den Push verwerfen, denn der Partner holt den Block per Sync. |  |
| 67 | **Neu 03.12. (App):** `npm audit --omit=dev` meldet noch `tar` (19 Meldungen, über `@expo/cli`) und `image-size` (2, über `metro`) als hoch. Beide laufen nur beim Bauen, nicht in der App. | R (bis 01.03.2027) | Umfeld | Befristete Ausnahme in `audit-ausnahmen.json` der App, geprüft von `scripts/audit_pruefen.sh` (Aequitas-App #159). Behebbar erst mit einem neueren Expo SDK. Bis zum Datum das SDK heben oder die Ausnahme neu begründen. **Stand 08.12.:** Drei neue `tar`-Meldungen (Denial of Service beim Entpacken) kamen mit derselben Frist in die Ausnahme; `tar` 7.5.24 behebt eine der alten. Seitdem 21 Kennungen unter `tar` (Aequitas-App #172, `415e0e6d`). Hinweis der Nachprüfung von #172: Neu meldet `npm audit` `minimatch` über `@expo/fingerprint` als niedrig (GHSA-3924-r96c-gp9w, nicht aus #172; das Tor prüft nur hoch und kritisch). Prüfen, ob eine neuere `minimatch` 11 im Override von `package.json` sie behebt, sonst mit dem Heben des SDK. |  |
| 68 | **Neu 03.12. (App, Hinweis aus der Prüfung von #159):** Die Sitzungsdaten von WalletConnect (`lib/walletconnect.ts`, darunter die Sitzungsschlüssel des SDK) liegen in `AsyncStorage`, nicht in `expo-secure-store`. `android.allowBackup` ist nicht gesetzt und damit an (Expo-Standard). Die Android-Sicherung nimmt alle App-Daten außer SecureStore mit, also auch diese. | **H** (niedrig, erst prüfen) | klassisch | Seed und Wallet-Schlüssel liegen in SecureStore (Stichprobe der Prüfung). Mit den Sitzungsschlüsseln lassen sich Nachrichten dieser WalletConnect-Sitzung lesen und fälschen. Unterschreiben kann man damit nichts. Prüfen, was sonst in `AsyncStorage` liegt. Dann `allowBackup` aus oder Sicherungsregeln ohne diese Daten, und die WalletConnect-Daten in SecureStore. Eigener App-PR. **Stand 04.12.:** Sicherung und Geräteübertragung sind seit #163 aus. Richtigstellung (Prüfung von #163, Befund 1): Die AsyncStorage-Datenbank `RKStorage` lag schon vorher nicht in der Sicherung, denn die Sicherungsregeln von expo-secure-store nahmen nur sharedprefs auf. Offen bleibt: WalletConnect-Daten in SecureStore. |  |
| 71 | **Neu 09.12. (App, Prüfung von Aequitas-App #174, Hinweis 1; schon vorher vorhanden):** `deleteWallet` (`lib/wallet.ts`) sieht auf iOS nicht nach, ob der Schlüssel gelöscht ist; expo-secure-store wertet dort den Status von `SecItemDelete` nicht aus. Scheitert das Löschen still, verschwindet die Wallet aus der App, der Schlüssel bleibt im Schlüsselbund: nur auf diesem Gerät und, wenn das Gerät beim Anlegen Biometrie konnte, hinter ihr. | **H** (niedrig) | Quantengeld | Nachsehen ginge nur mit einem Lesen mit `requireAuthentication`, das bei einem verbliebenen Schlüssel nach der Biometrie fragt. Entscheiden, ob das die Abfrage wert ist. Der Kommentar an `deleteWallet` sagt es seit #175 (übernimmt #174). Eigener App-PR. |  |
| 74 | **Neu 04.12. (App, Prüfung von #163, Hinweis 3):** Der Test liest das gepackte Manifest nicht namensraumbewusst. | **R** | Umfeld | Hinweis, kein Fehler heute. Genauer wäre, das Manifest mit aapt2 zu lesen. |  |
| 75 | **Neu 04.12. (App, Prüfung von #164, Hinweis 3):** Die Tests am Gradle-Task (Frist des Downloads) sind Textproben. | **R** | Umfeld | Ob die Frist wirkt, zeigt der Prüfstand in #164. |  |
| 85 | **Neu 05.12. (Hinweise der Prüfung von #728):** `/api/peers/register` (`api.go`) prüft nicht, wem eine URL gehört; die Leistungsprobe besteht auch ein fremder, echter Knoten. Ein gebundener Schlüssel kann deshalb die Signieradresse einer fremden URL überschreiben (schon vorher so). Mit dem `PEER_SECRET`-Bypass (nur mit `ALLOW_PEER_SECRET_BYPASS=true`) belegt keine Probe die Signieradresse. Seit der Grenze aus #728 kann ein übernommener Seed `PeerRegistry` mit Adressen ohne Nachweis voll halten (64 je Antwort; vorher wuchs die Liste ohne Grenze). `api.go` schreibt „Registered“ ins Log und ruft `startSyncForPeer`, auch wenn `PeerRegistry` die URL abweist, und URLs werden nicht klein geschrieben, `HTTPS://X` und `https://x` sind zwei Einträge (beides schon vorher so). | **M** (niedrig) | trägt | Überschreiben: Der Validator dahinter ist bis zu seiner nächsten Anmeldung (alle 30 s) kein MPC-Kandidat dieses Knotens. Verlässt der Schlüssel die URL wieder, steht der Eintrag ohne Adresse da und kann bei voller Liste verdrängt werden. Bypass: Wer das Geheimnis und die Bindungssignatur eines Validators hat, meldet sich mit dessen Adresse an. Seit #728 fällt dann dessen eigener Eintrag weg (vorher wurde seine URL überschrieben), bis er sich neu anmeldet. Volle Liste: Neue Peers ohne Signieradresse kommen nicht hinein, auch ehrliche Seeds nicht; das trifft die Verbraucher von `ActivePeers` (Weitergabe in der Antwort auf `/api/peers/register`, Quellen in `snapshot.go` und `coordinator_selfservice.go`). Validatoren mit Signieradresse kommen weiter hinein. Fix fürs Überschreiben: ein Nachweis, dass die URL zum Schlüssel gehört (eine Probe an die URL, die der Schlüssel unterschreibt); das ändert den Anmeldeweg, eigener Kern-PR. Log nur bei Erfolg; Schema und Host klein schreiben. |  |
| 87 | **Neu 03.12. (biometric, Hinweise aus der Prüfung von #134):** `tests.yml` hebt pip ohne Version und Hash (`pip install --upgrade pip`). `alter-modell-messen.yml` installiert seine Pakete ohne Hash, meist ohne Version. `torch` kommt in `tests.yml` und im Dockerfile des Vergleichsdienstes zwar mit fester Version, aber ohne Hash aus dem CPU-Index von PyTorch. | **H** (niedrig) | Umfeld | Lieferkette. In der CI liefe ein manipuliertes Paket ohne Geheimnisse und nur mit Leserechten, `torch` aber auch im Image des Vergleichsdienstes. Fix: pip und `torch` mit Hash (eigene Datei je Paketquelle, `--require-hashes`), die Pakete des Messlaufs ebenso. Eigener PR in biometric. Die Testwerkzeuge (pytest, httpx) tragen seit #134 Hashes. Im selben PR ein Hinweis aus der Nachprüfung von #134. Befund: `scripts/pytest_bericht_pruefen.py` liest die Datei nach `getsize` ohne feste Grenze. Fix: `f.read(GROESSTE + 1)` und die Länge prüfen, dann gilt die Grenze für jeden Dateityp. Im Job ist der Pfad fest. **Teil erledigt 04.12.:** `pytest_bericht_pruefen.py` liest höchstens `GROESSTE + 1` Bytes, für jede Art von Datei (biometric #137, `53c8ca08`). Der Nachzug zu dessen Prüfung testet auch `main()` und nimmt als Mindestzahl nur ASCII-Ziffern (#138, `784c8462`). Offen bleiben pip, `torch` und der Messlauf: Dafür muss die Sitzung `download.pytorch.org` erreichen, und das ist gesperrt. |  |
| 88 | **Neu 03.12. (Website, Nachprüfung von #698):** `ladeGleichgewicht` (`x/humanity/keeper/assets/landing.js`) prüft `aktiv_ab` nur auf größer als null. Ein Wert jenseits des Datumsbereichs von JavaScript ergibt „Invalid Date“ im Text, und der Ausweichweg in `texteFuer` (`toISOString`) würfe dann. | R (niedrig) | trägt | Die Zahl kommt von `/api/wirtschaft/regeln` des eigenen Knotens. Kein XSS: Die Texte gehen über `textContent`. Fix bei Gelegenheit: nur gültige Daten annehmen. Die Datei liegt unter `x/humanity/keeper`, also Kern-PR. |  |
| 90 | Code 7: Betreiberweg für „EVM-Speicher belegt, Go nicht“ fehlt (LOW-4), Hinweis nur bei leerem Feld (INFO-7) | **H** (niedrig) | klassisch | Heute nur per SQL lösbar. Robustheit, keine Lücke. INFO-8 (Fehler über Teilstrings erkannt) **erledigt mit #716** (Kern 9). |  |
| 91 | Code 2: Zulassung von Coordinatoren ohne Preis (#310 H1) | M | trägt | Schläft bis zur Staffel. |  |
| 92 | Code 3: Anwesenheit nicht aus dem Kegel | M | trägt | Das Fenster endet 15 min vor der Runde (`anwesenheitRand`). Bei einem Erzeuger sehen alle dieselben Blöcke. |  |
| 93 | Code 5, 6, 10; Strafbeweis aus Code 7; Folger hält Registrierungen | M | trägt | Betreffen mehrere Validatoren (Leiterwechsel, GHOSTDAG, Doppelsignatur). |  |
| 94 | Ratenbegrenzung: Freiliste, eigene Netze, Weiterleitungen im Klartext, Absender der Weiterleitungen, Validatoren außerhalb des Satzes | M | trägt | Betreffen nur Satzmitglieder und Weiterleitungen zwischen Validatoren. |  |
| 95 | `BETA_BEREITSCHAFT.md` 2: StateRoot nur gemeldet; Snapshot und Selbstheilung vertrauen C1 | M | trägt | Sicher nur mit einem annehmenden Knoten (`annahme_tor.go`). Grundursache H3, Pflicht vor einem zweiten Erzeuger. |  |
| 96 | `ERINNERUNG.md`: strenges Nachrechnen aller Systembuchungen, zweiter Vergleichsdienst | M | trägt | Voraussetzung für weitere Validatoren. |  |
| 97 | Ratenbegrenzung: Aufräumen nicht unter einer Sperre, gleichzeitig offene Prüfungen, Freiliste 60 s, volle Karten, zwei Proxys hintereinander | R | trägt | Beim Eintrag begründet. Volle Karten sperren neue Absender (fail-closed). Heute steht nur ein Proxy davor. |  |
| 98 | Ratenbegrenzung: Proof-Server zählt den Knoten als einen Absender | R | trägt | Entschärft seit dem 14.10. (P5): Der gemeinsame Zähler zählt erst nach der Bescheinigung des Coordinators. Ohne Gesichtsprüfung leert niemand das Budget. |  |
| 99 | Audit B12: `npm audit` der Entwicklungswerkzeuge | R | Umfeld | Laufzeit 0 Meldungen, im CI geprüft. Das WalletConnect-Bündel vor dem nächsten Neubau prüfen. |  |
| 100 | `BETA_BEREITSCHAFT.md` 2: libp2p im Vier-Knoten-Test nicht abgedeckt | R | trägt | Testlücke, niedrig. |  |
| 104 | **Neu 11.12. (beim Bau von K3, schon vorher vorhanden):** `reserveNoncePerItem` (`evm_rpc.go`) und `reserveOneSenderRun` (`nonce_batch_reserve.go`), erreichbar über `eth_sendRawTransaction` (öffentlich), halten die Sperre des Nonce-Shards des Absenders (einer von 2048) über Abfragen der Datenbank: beim ersten Kontakt nach dem Start `gespeicherteNonce` (`LoadNonce` und `naechsteNonceVonGelesen`), danach `ReserveNonce` mit `nonceNachtragJetzt` (nicht auf dem Weg ohne Umlauf für einfache Überweisungen). `LoadNonce` fragt ohne Kontext und ohne Frist (`cs.db.QueryRow`) und übergeht einen Lesefehler (Nonce 0); `ReserveNonce` und der Nachtrag fragen ebenfalls ohne Frist. Ist der Pool voll, warten diese Anfragen und mit ihnen jeder Absender im selben Shard. `eth_getTransactionCount` liest `LoadNonce` ohne Sperre, aber auch ohne Frist. | **H** (niedrig) | klassisch | Eine Wiederholung lässt das nicht durch: Die Kette prüft die Nonce unter der Sperre (`pruefeNonceLocked`), und der Compare-and-swap in `evm_nonces` hebt nur an. Ein Lesefehler in `LoadNonce` kann die Vorprüfung mit einem zu kleinen Wert rechnen lassen; eine solche Überweisung weist die Kette ab. `naechsteNonceVonGelesen` liest ein kaltes Konto seit #785 (übernimmt #783 und #781) mit Frist (`readAccountGemeldet`). Ist die Kette nicht zu lesen, legen `gespeicherteNonce` und `eth_getTransactionCount` seit #785 (Prüfung von #783, N1) keinen Wert in die Shard und antworten wiederholbar (`nonceUnbekannt`); vorher blieb dort der Wert aus `evm_nonces` allein, nach einem verlorenen Nachtrag zu klein („nonce too high“ für die richtige Nonce, bis sich der Wert angleicht). Dafür liest jede solche Anfrage neu, je bis zu 5 s unter der Shard-Sperre. Ein Bündel liest die Untergrenze eines Absenders seit #785 (Nachprüfung von #783, H1) einmal, im Vorlauf; scheitert das, antworten dessen Posten ohne neues Lesen (`untergrenzeUnbekannt`). Ohne das läse jeder Posten neu, bei 100 Posten eines Absenders bis zu etwa 500 s. Der Vorlauf liest die Absender aber nacheinander, jeden unter seiner eigenen Shard-Sperre: Ist die Kette nicht zu lesen, wartet ein Bündel je Absender mit mindestens zwei Posten bis zu 5 s, bei 100 Posten von 50 Absendern bis zu etwa 250 s (Prüfung von #785, B2). Die übrigen Abfragen binden je Anfrage eine Goroutine und einen Shard ohne zeitliche Grenze (AGENTS.md, Sicherheit 2). Fix: mit Frist lesen, nicht unter der Shard-Sperre warten (auch nicht im Vorlauf eines Bündels, oder dort eine Frist für den ganzen Vorlauf) und einen Lesefehler in `LoadNonce` melden statt 0, wie seit #783 bei der Kette. Mit Missbrauchstest (voller Pool). Eigener Kern-PR. |  |
| 105 | **Neu 11.12. (beim Bau von K4, schon vorher vorhanden):** `quantenWPraegerTauglich` (Zeile 57) las das Validator-Register über `quantenWBetreiberVon`, also `validatorZuSignieradresseCtx` mit `cs.dbExecCtx(ctx).Query(…)`, ohne `cs.mu`. `dbExecCtx` liest dabei das Feld `cs.activeTx` ohne `cs.mu`, wie in Zeile 53. Und `sqlExecutor` kennt nur `Query` ohne Kontext: Die Frist von 5 s, die der Kommentar nannte, griff nicht, und bei vollem Pool wartete die Anfrage ohne Grenze auf eine Verbindung. Außerhalb der Tests rufen in `x/humanity/keeper` 132 Stellen `dbExecCtx` oder `dbExec`; welche davon ohne `cs.mu` laufen, ist nicht durchgesehen. | **H** | trägt | Folgen wie in Zeile 53 (im Fenster von `setActiveTx` bekommt ein fremder Aufrufer die Transaktion des Blocks) und wie in Zeile 56 (keine zeitliche Grenze). Fix: ohne `cs.mu` nur über den Pool und mit Frist lesen; die übrigen Aufrufer einordnen, zusammen mit der Durchsicht aus Zeile 61. Mit Missbrauchstest. **Erledigt für `quantenWPraegerTauglich` 11.12. (#786, Kern):** `validatorZuSignieradresseVorLesen` liest nur über `cs.db` (`QueryContext`), höchstens `kontoAnsichtFrist` lang; die Kette liest das Register weiter über `dbExecCtx` (unter `cs.mu`, in der Transaktion des Blocks). Tests: `praeger_tauglich_test.go` (voller Pool, Fenster von `setActiveTx`, neben Blöcken unter `-race`). Offen: die übrigen Aufrufer. |  |
| 106 | **Neu 11.12. (beim Bau von K5, schon vorher vorhanden):** `getConfigValueExistsCtx` und `getConfigValueExistsDB` (`state.go`) werten jeden Lesefehler als „Schlüssel fehlt“ (`"", false`). So sichern `runAtomicWithOutbox`, `runAtomicDistributionWithOutbox`, das Nachspielen (`block.go`) und `snapshotForRollback` vor einem Vorgang die Schlüssel, die in die StateRoot eingehen (`last_ubi_at`, `letzterCheckpointSchluessel`). Scheitert das Lesen an einem Datenbankfehler und rollt der Vorgang danach zurück (jeder Fehler in `fn`, ein abgewiesener Block), löscht `restoreFromRollbackLockedCtx` den Schlüssel aus `chain_config` (über den Pool, festgeschrieben), obwohl es ihn gab. Ebenso liest `StateRoot` die beiden Schlüssel mit `getConfigValueDB`, das einen Lesefehler als leeren Wert nimmt (`GetLastUBIAt` dann 0, „nie gelaufen“), und `speicherKorbMarkeLesen` meldet nach einem Lesefehler „keine Marke“ ohne Fehler. | **H** (selten, Wirkung hoch) | trägt | Braucht einen Lesefehler der eigenen Datenbank, nicht nur einen vollen Pool (der wartet), etwa beim Neustart von Postgres oder bei einer abgelehnten neuen Verbindung. Dann fehlt `last_ubi_at` in der Datenbank, oder die StateRoot trägt einen falschen Wert: Der Knoten weicht ab. Fix: `sql.ErrNoRows` von anderen Fehlern trennen; bei einem anderen Fehler bricht der Vorgang ab, bevor er etwas ändert (fail-closed), und `StateRoot` rechnet nicht mit einem geratenen Wert. Mit Missbrauchstest (Lesefehler, danach ein Vorgang, der zurückrollt). Eigener Kern-PR. **Teil 1 erledigt 11.12. (#789, Kern):** `configWertOderFehlt` trennt `sql.ErrNoRows` von jedem anderen Fehler. Scheitert die Sicherung, beginnen `runAtomicWithOutbox` und `runAtomicDistributionWithOutbox` nicht, das Nachspielen weist den Block ab (wie bei einem gescheiterten Begin), und `snapshotForRollback` und `speicherKorbMarkeLesen` melden den Fehler. Test: `config_lesefehler_test.go` (ein Vorgang, der nach dem Lesefehler zurückrollt, löscht `last_ubi_at` nicht mehr). **Teil 2 erledigt 12.12. (#805, Kern, übernimmt #804, #803 und #791):** `StateRoot` und `stateRootMitCheckpoint` geben bei einem Lesefehler `""` zurück, und `ProduceBlock` baut dann keinen Block (`stateroot_unlesbar`). Das Nachspielen weist den Block bei einem Lesefehler im Vergleich der Wurzel ab, ohne eine Abweichung zu zählen. `StateRootComponentBreakdown` gibt den Fehler zurück: Der Divergenz-Wächter vergleicht nicht, `/api/debug/stateroot-components` antwortet 503. Test: `stateroot_lesefehler_test.go`, auch für die Freigabe der Nullifier, wenn der Rücklauf nach einem Abbruch beim Nachspielen gelingt (Prüfung von #803, B1). **Offen (Teil 3):** `GetLastUBIAt` liest mit `getConfigValueDB` (Lesefehler gleich 0, „nie gelaufen“) und steuert `TryLockDistribution` (dann fällt die Sperre über Knoten hinweg weg), `LetzteVerteilungsrunde`, `VerteilungsSperreAb` und `DistributionHealth`; `TimeUntilNextUBI` hat keinen Aufrufer. |  |
| 107 | **Neu 11.12. (Prüfung von #787, B2, schon vorher vorhanden):** Der Schnellpfad der Registrierung (`registerHumanConcurrent`) hält `cs.mu.RLock` während seiner ganzen Transaktion, und die hat bewusst keine Frist: Nach Ablauf einer Frist über die ganze Transaktion meldete `tx.Commit` einen Fehler, ohne COMMIT zu senden, und `commitOderNeustart` startete den Knoten neu. Eine fremde Zeilen- oder Indexsperre (Adresse, Nullifier) oder eine hängende Verbindung zur Datenbank hält den Weg auf, und so lange wartet ein Block vor `cs.mu.Lock()`. Begrenzt ist seit #787 nur das Holen der Verbindung (`schnellpfadVerbindungFrist`). | **H** (selten, Wirkung mittel) | trägt | Eine Sperre wartet heute ohne Grenze, solange die fremde Transaktion offen ist; eine hängende Verbindung hält den Knoten ohnehin auf. Fix: eine Grenze in Postgres für das Warten auf Sperren in dieser Transaktion (`SET LOCAL lock_timeout`). Ein Fehler danach, vor dem Commit, nimmt alles zurück (`abortWithRollback`); beim COMMIT selbst wartet die Transaktion auf keine Zeilensperre mehr. Mit Test (fremde Transaktion hält die Zeile länger als die Grenze). Eigener Kern-PR. |  |
| 108 | **Neu 12.12. (Prüfung von #791, H1, schon vorher vorhanden):** Beim Nachspielen zählt ein Fehler der eigenen Datenbank wie eine Abweisung des Blocks. Scheitert das Schreiben der gesammelten Konten (`sammlerSchreiben`) oder, seit #805, das Lesen der Schlüssel der Wurzel, ruft `replayTransactions` `replayMauer.merkeBlockAbweisung` auf. Nach genug Abweisungen desselben Blocks seit dem letzten erfolgreichen Nachspielen löst `loeseHeilungAus` eine Heilung aus, wenn das Netz den Block belegt führt (`mauerBelegt`), obwohl der Block nicht falsch war. | **H** (niedrig, selten) | trägt | Braucht wiederholte Fehler der eigenen Datenbank beim selben Block. Meist startet der Knoten vorher neu, weil auch der Rücklauf in die Datenbank schreibt (`zurueckrollenOderNeustart`, Code 9). Fix: Eigene Fehler beim Nachspielen zählen nicht in die Mauer, für beide Stellen zusammen. Mit Test (derselbe Block scheitert mehrmals an einem lokalen Fehler, keine Heilung). Eigener Kern-PR. |  |

## 7. Weitere offene Punkte (ab Nr. 109)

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
| 118 | **Das eine Dokument, Schritt 2:** die offenen Punkte der übrigen Listen hierher holen, jede Quelle bekommt einen Verweis. **Erledigt 12.12.2026** mit dem Doku-PR #807 (übernimmt #806): Abschnitte 4 bis 8 und 10. | – | Aufträge 12.12. | |
| 119 | **AGENTS.md in App, biometric und proof-server:** Verweis auf diese Datei statt auf Übergabe und Betreiberliste, dazu der Auftrag, sie in jeder Sitzung zu aktualisieren: App #193, biometric #144, proof-server #40. Sie übernehmen #192, #143 und #39 (von `session_01LRJ6s6DHY3xpheQtsmKL3Y`) unverändert und ergänzen den Auftrag. Nach dem Doku-PR prüfen lassen und mergen; die alten mit Verweis schließen. **Erledigt 12.12.2026:** nach #807 gemergt (App `91c04824`, biometric `8a91b091`, proof-server `eeffb906`); #192, #143 und #39 mit Verweis geschlossen. | – | Aufträge 12.12. | |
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
| 133 | **E9 im Deploy:** Nach der Nachkontrolle prüft ein eigener Schritt von `deploy-c1.yml` auf C1, dass jeder Name in `VERTRAUTER_PROXY` (ohne Variable `aequitas-caddy`) im Container des Knotens auflösbar ist (`getent hosts`). Sonst endet der Lauf rot, ohne Rücknahme (ein fehlender Name hängt nicht an der Version), mit der Abhilfe aus E9. Dazu darf der Knoten in seinem Log seit dem Start zuletzt nicht „eigener Proxy nicht aufloesbar“ melden. So prüft jeder Deploy E9 selbst. PR #808 (`deploy/proxy-aufloesbar.sh`, Workflow und Tests, kein Kern); sein Merge startet einen Deploy-Lauf, der E9 zum ersten Mal prüft (E20). | trägt | E9; Freigabe des Betreibers 12.12. abends („E9 und e11“) | `session_01TjisVz2t86yrc1RBBoKeAR` |

## 8. Angehalten und geparkt (nicht weiterbauen)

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

## 9. Arbeitsweise (vom Betreiber festgelegt)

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
- **Nicht mit einer parallelen Sitzung überschneiden** (11.12.: „Aber überschneid dich nicht mit der
  anderen Sitzung die parallel arbeitet“): nichts ändern, was ihr gehört oder ihre offenen PRs
  ändern; neue Punkte in dieser Datei bekommen die nächste freie Nummer (keine Nummer ändert sich);
  vor dem Push von Doku ein Probe-Merge mit ihren offenen PRs (`git merge-tree --write-tree`). Seit
  dem 12.12. arbeitet nur eine Sitzung; eine neue übernimmt deren Arbeit erst, wenn sie nicht mehr
  erreichbar ist (`get_session`), und nennt das in Abschnitt 2.
- **Wochenlimit** (`get_session`, `rate_limit_info`; `allowed_warning` = nahe an der Grenze):
  eine Prüfsitzung für mehrere PRs (Kern und Quantengeld: im PR genannt; am Nutzungslimit per
  `send_message` fortsetzen, nicht erreichbar: eine neue), im Hintergrund warten. Nur ohne
  `send_message`: Prüf-Agent (D5). Prüftexte sofort posten: Sitzungen werden unerreichbar, und
  „not found“ heißt nicht sicher beendet (Archiv vom 07.12.).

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
