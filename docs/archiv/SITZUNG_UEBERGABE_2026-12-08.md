# Archiv der Übergabe: 08.12.2026

Erledigtes aus `docs/SITZUNG_UEBERGABE.md`. Der aktuelle Stand steht dort.

## Gemergt

Am 08.12., mit „Squash and merge“ und der vollen SHA, der Baum danach gleich
dem des geprüften Kopfs.

| Repo | PR | Inhalt |
|---|---|---|
| Aequitas | #759 | Quantengeld A3, außerhalb des Kerns. Übernimmt #758 und damit #757 und #756. Enthält `quanten-s-archiv.yml`, `scripts/quanten_s_archiv.py` (Selbsttest mit 228 Prüfungen), `scripts/test_quanten_s_archiv.py` (331 Prüfungen) und den Bauplan in `UEBERGANG.md` 10. Geprüft in #758 von `session_011TNNxD6v45dtswFAXpsCJK` (7493443539, 7493783014, 7495379727; ein Befund, niedrig). Danach von `session_014qgGeHtobkdNv83UJS6QU8`: 7496829779 in #758, dann 7497395504, 7497917197, 7498270658 und 7507337141 in #759. Die letzte Nachprüfung ergab keinen Befund und keinen Hinweis. Alles im PR behoben. Gegenproben 66 von 66 rot. CI 16 von 16 grün. Squash `f57dcb84` um 05:43 UTC, Baum gleich dem geprüften Kopf `85628c18`. |
| Aequitas | #760 | Nachtrag zu A3, außerhalb des Kerns. `release_text` schreibt den Satz zur Annahmestelle vollständig („an der gewählten Annahmestelle 0: 0 Fehler bei 283 Treffern“); der Selbsttest prüft ihn mit Annahmestelle 0 und 1 und ohne (231 Prüfungen). Dazu Übergabe, dieses Archiv, Betreiberliste (F7 erledigt, F11 neu) und `UEBERGANG.md`. Geprüft von `session_014qgGeHtobkdNv83UJS6QU8`: 7507724263 (kein Befund, fünf Hinweise, alle im PR behoben), Nachprüfung 7507899168 ohne Befund und ohne Hinweis. Gegenproben 5 von 5 rot. CI 16 von 16 grün. Squash `38829d9f` um 06:26 UTC, Baum gleich dem geprüften Kopf `a88812a1`. |
| Aequitas | #762 | Kern, `wurzel-wettlauf` (`OFFEN.md`, Zeilen 36, 42, 44 und 45): Jeder Schreiber von `cs.nullifiers` hält `nullifiersMu`, die StateRoot-Summen nehmen ihre Sperren nacheinander. `ExportSnapshot` liest die Nullifier aus der Tabelle (`snapshot_nullifier.go`: Stand unter `cs.mu` festgelegt, höchstens ein Export, Wartezeiten 30 s und unter der Sperre 5 s). Abfrage und Registrierung prüfen über `nullifierBenutzt`; `IsNullifierUsed` gelöscht. Geprüft von `session_01TjisVyzgQphKKA6LoxALpU`: Prüfung 7509175258 am Kopf `22ae1e9e` (kein Befund, Hinweise H1 bis H3), Nachprüfung 7518295259 am Kopf `e4482436` (Punkt 1, niedrig: Test hing vom Scheduler ab), zweite Nachprüfung 7519263809 am Kopf `ef3000fd` (nichts offen). Alles im PR behoben. Gegenproben 54 von 54 rot. Danach `main` (#761, nur Doku) eingemischt. CI am Kopf `6adc6305` fertig und grün. Squash `fe544cf1` um 14:23 UTC, Baum gleich dem Kopf `6adc6305`. |
| Aequitas | #764 | Kern, Schritt 5b (Prüfung von #712, Befund 1, Teil b): `transferConcurrent`, `registerHumanConcurrent` und `processTransferBatchConcurrent` committen über `commitOderNeustart` (Neustart unter den Sperren; nur `errNichtFestgeschrieben` nimmt zurück). `schnellpfadFenster` startet bei Panik oder Goexit vom `Begin` bis zum Abgleich neu. Der Abbruch der Registrierung nimmt einen neuen Nullifier zurück (Zeile 37, Hälfte Schnellpfad). Geprüft von `session_01TjisVyzgQphKKA6LoxALpU`: 7520934312 am Kopf `c55cdd3d` (Baum gleich `627fd7bb`), kein Befund, kein Hinweis. Gegenproben D1 bis D23 und S1 bis S8 31 von 31 rot, die der Prüfsitzung V1 bis V5 rot. CI 16 von 16 grün. Squash `f5a6f852` um 15:13 UTC, Baum gleich dem Kopf `627fd7bb`. |
| Aequitas | #765 | Kern, Schritt 5c (Prüfung von #712, Befund 1, Teil c): `ImportSnapshotFromURL` und `wendeResyncSnapshotAn` committen über `commitOderNeustart` (Neustart unter `cs.mu`; nur `errNichtFestgeschrieben` nimmt zurück). Untergrenze des WAL, Verwerfen der Vermerke und `wal_seq` stehen in der Transaktion des Ersatzes (`walKopfFuerBoden`, `walBodenSetzen`, `walVermerkeVerwerfenIn`), fail-closed; `OFFEN.md`, Zeile zur Untergrenze des WAL, erledigt. Geprüft von `session_01TjisVyzgQphKKA6LoxALpU`: 7522733798 am Kopf `077b9add`, kein Befund, kein Hinweis. Gegenproben C1 bis C13 und Z1 bis Z6 19 von 19 rot, die der Prüfsitzung U1 bis U5 rot. CI 16 von 16 grün. Squash `342523c5` um 16:10 UTC, Baum gleich dem Kopf `077b9add`. |
| Aequitas-App | #172 | Audit-Tor, außerhalb der App: drei neue `tar`-Meldungen (Denial of Service beim Entpacken, nur in `@expo/cli` beim Bauen) mit derselben Frist (01.03.2027) in `audit-ausnahmen.json`; `tar` 7.5.24 statt 7.5.22 behebt eine alte, seitdem 21 Kennungen. Geprüft von `session_014qgGeHQ3yDshszftFtJJuM`: 7529470214 am Kopf `4f0d6bd9` (kein Befund, zwei Hinweise, beide im PR behoben), Nachprüfung 7529711293 am Kopf `5f28dda6` (kein Befund; ein Hinweis außerhalb des PR, `minimatch`, steht in `OFFEN.md`). CI grün. Squash `415e0e6d` um 20:08 UTC, Baum gleich dem Kopf `5f28dda6`. |

## Quantengeld A3: Nachweis abgelegt

- **Lauf ohne Ablegen** 47996538976 auf `f57dcb84`: Job 1 grün („Nachgerechnet: 0 Fehler bei 540
  Treffern.“), Job 2 übersprungen.
- **Lauf mit Ablegen** 47996852816 auf `f57dcb84`: beide Jobs grün. Das Release
  [`quanten-s-nachweis-a5acd868…`](https://github.com/hanoi96international-gif/Aequitas/releases/tag/quanten-s-nachweis-a5acd86829f9b42e88e1f53c537e20f364bdc498f9e62919fc7fdfd5b161ab0f)
  ist um 05:46:49 UTC veröffentlicht, das Tag zeigt auf `f57dcb84`. `latest` bleibt `app-v1.3.3`.
  Es enthält zwei Dateien:
  - den Nachweis von C1, unverändert: 41394 Byte, SHA-256 `dd9c3c17…75f0`;
  - den neuen Bericht: 530 Byte, SHA-256 `2dd318a8…79b3`.
- **Von der Sitzung nachgeprüft:**
  - Beide Dateien sind über die API geladen, und ihre SHA-256 stimmen.
  - Mit `aequitasd` aus `f57dcb84` hat `scripts/quanten_s_archiv.py pruefen` den Nachweis bestätigt.
  - Der neu gerechnete Bericht ist gleich dem abgelegten.
- **Nicht unveränderlich:** Die API zeigt für das Release `immutable: false`. Text und Dateien
  ließen sich mit Schreibrecht ändern. Der Schutz ist das Nachrechnen mit `pruefen` gegen Wurzel
  und Proben auf der Kette.
- **Text des Releases:** Bei der Annahmestelle fehlen die Wörter „Fehler“ und „Treffern“. Dort
  steht „an der gewählten Stelle 0 0 bei 283“, gemeint ist „0 Fehler bei 283 Treffern“. Die Zahlen
  stimmen. Das Skript ist in #760 berichtigt. Der Betreiber sagte ja („Ja, mit Vermerk“) und
  berichtigt den Text von Hand (Betreiberliste F11), denn eine Sitzung darf Releases nicht ändern
  (unten, „Releases ändern“).
- **Betreiberliste F7:** erledigt. Die Frist 19.02.2027 (Verfall der Artefakte) ist gegenstandslos.

## Sitzungen

- Die schreibende Sitzung `session_014qgGeHKkFLhM32FrvC1158` lief von etwa 22:45 UTC (07.12.) bis
  05:42 UTC (08.12.) nicht weiter. Die Antwort der Prüfsitzung (22:44 UTC) und das Ende der CI kamen
  erst um 05:42 UTC an. Eine Nachricht weckt eine ruhende Sitzung also nicht sicher sofort.
- **Kommentare unverändert einstellen:** Endet die Datei nach der Fußzeile mit einem Zeilenumbruch,
  steht in der gespeicherten Kopie vor der Fußzeile eine Leerzeile mehr (7507899168, gleich danach
  berichtigt). Ohne den letzten Umbruch ist sie gleich der Datei.
- **Releases ändern:** Diese Art Sitzung darf Releases nicht anlegen, ändern oder löschen. Der
  PATCH auf den Text des Releases bekam um 06:30 UTC 403 („Creating, editing, or deleting releases
  is not permitted for this session type“). Danach geprüft: Text, Tag, Dateien und Digests
  unverändert. Den neuen Text erzeugt das berichtigte `release_text` aus denselben Eingaben; er
  weicht nur im Satz zur Annahmestelle ab. Einen Workflow oder Token, der die Sperre umgeht, baut
  die Sitzung nicht.
- **Kern-Sitzung:** Auf das Wort des Betreibers („Neue Kern-Sitzung (Empfohlen)“) um 06:31 UTC
  gestartet: `session_014qgGeLLeAJXQvbftnGKNPz` („Weiter mit Übergabe (Kern)“).
- **Erinnerung an F11:** „Nimm es in die wichtige to do auf mit Erinnerung“, Zeit „Heute 18 Uhr“:
  `send_later` in `session_014qgGeHKkFLhM32FrvC1158` für 17:00 UTC. Sie sieht zuerst nach, ob der
  Text schon berichtigt ist.

## Kern

- **#762 und #763:** Um 06:31 UTC startete die Quantengeld-Sitzung auf das Wort des Betreibers eine
  zweite Kern-Sitzung (`session_014qgGeLLeAJXQvbftnGKNPz`), weil die Kern-Sitzung von #753 nicht
  erreichbar schien. Beide Sitzungen öffneten um 06:46 UTC je einen PR zu denselben Zeilen 36, 42, 44
  und 45 von `OFFEN.md`: #762 (`session_01TjisVz594BShpXhZ1wT9xe`) und #763
  (`claude/kern-nach-uebergabe-q8dz`). Bei #763 blieb N1 (mittel) offen; der PR war ab 07:21 UTC
  still. #762 ist fertig geprüft und gemergt. #763 ist seit 14:42 UTC geschlossen, mit Verweis auf
  #762 (Kommentar dort); seine Commits bleiben auf seinem Zweig.
- **#766 übernommen:** Die Kern-Sitzung `session_01TjisVz594BShpXhZ1wT9xe` öffnete #766 um 18:06 UTC
  (CI grün, Prüfung bei `session_01TjisVyzgQphKKA6LoxALpU` angefragt, kein Prüfkommentar). Aus der
  neuen Kern-Sitzung `session_011TNNxAyT2iAxMCKMc2yzTZ` (19:11 UTC) meldet `get_session` beide als
  „not found“. Auf ihre Frage, ob die Sitzung von #766 noch läuft, wählte der Betreiber „Beendet:
  übernimm #766“. Die drei Commits kamen unverändert per Cherry-Pick auf
  `claude/fehlerbehebung-fortsetzen-r18bu6` (`6b692f20` → `80309cea`, `041a932b` → `950017da`,
  `17096964` → `6836ce9e`; gleiche `patch-id`, Baum gleich dem Kopf von #766). #766 wurde um
  19:27 UTC mit Verweis geschlossen; sein Zweig bleibt stehen.
