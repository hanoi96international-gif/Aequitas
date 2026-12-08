# Archiv der Übergabe: 07.12.2026

Erledigtes aus `docs/SITZUNG_UEBERGABE.md`. Der aktuelle Stand steht dort.

## Gemergt

Am 07.12., mit „Squash and merge“ und der vollen SHA, der Baum danach gleich
dem des geprüften Kopfs. Kern-PRs auf das Wort des Betreibers vom 04.12.
abends ohne Abkühlzeit (Ausnahme von Regel 3, Wortlaut in D5 und in jedem PR).
#747 steht im Archiv vom 06.12., die PRs der Quantengeld-Sitzung unten im
Abschnitt Quantengeld.

| Repo | PR | Inhalt |
|---|---|---|
| Aequitas | #751 | Kern, Schritt 9 der Übergabe (Prüfung von #727, Hinweis 1): `runtime.Goexit` unter `cs.mu` startet auch in `zustandAendern` und im `defer` von `replayTransactions` neu. Ein Merker `regulaer` zeigt den regulären Ausgang; in `replayTransactions` steht er direkt vor jedem `return` nach `dag.state.mu.Lock()`, und jedes solche `return` gibt nur Bezeichner oder Literale zurück (Quelltextwache). `panikNeustart` meldet einen Goexit nicht mehr als Panik (`panikGrund`). Dazu `OFFEN.md` (Zeile 7b erledigt; zwei neue Zeilen, beide schon vorher vorhanden: Commit-Fehler in `ProduceBlock` und in `flushWALBatch`, obwohl der Commit geschah), Übergabe, Archiv vom 06.12., Betreiberliste D6. Geprüft von `session_01TjisVyzgQphKKA6LoxALpU` (Kommentar `7476397251`: Punkt 1 niedrig, Hinweise H2 bis H5), alles im PR behoben; Nachprüfung am Kopf `e3678fb7` ohne offenen Punkt (`7482167492`). CI 16 von 16 grün. Squash `dc673d76`. |
| Aequitas | #753 | Kern, Schritt 5a der Übergabe (Prüfung von #712, Befund 1, Teil a): `runAtomicWithOutbox`, `runAtomicDistributionWithOutbox` und `replayTransactions` committen über `commitOderNeustart`. Meldet der Commit einen Fehler, startet der Knoten unter der gehaltenen Sperre neu, ohne zurückzurollen. Nur bei `pq.ErrInFailedTransaction` (sicher nichts festgeschrieben) rollen sie zurück wie vor dem Commit (`errNichtFestgeschrieben`), beim Nachspielen mit Freigabe der Nullifier und der Replay-Mauer. Quelltextwache und Tests mit Datenbank (`commit_neustart_test.go`, `commit_nichts_festgeschrieben_test.go`). Dazu `OFFEN.md` (Teil a erledigt; Zeile 42 mittel mit den Schreibern ohne `nullifiersMu`; neue Zeilen 43 bis 47, alle schon vorher vorhanden), `docs/BLOCK_ANWENDEN_INVARIANTEN.md`, Übergabe, Archiv, Betreiberliste D6. Geprüft von `session_01TjisVyzgQphKKA6LoxALpU` (`7482685189`: H1 bis H4), Nachprüfung (`7491854147`: H5, H6), alles im PR behoben; zweite Nachprüfung am Kopf `563e94f8` ohne offenen Punkt (`7492445493`). CI 16 von 16 grün. Squash `ddf5b328`, gemergt 18:49 UTC. |

## Nachgetragen

- **#746** (gemergt am 06.12.): Prüfung nach dem Merge (`7476397591`) und
  Nachprüfung (`7482167856`) von `session_01TjisVyzgQphKKA6LoxALpU`: kein
  Befund. H1 ist in der Beschreibung von #746 behoben, H2 mit #751. Nichts ist
  offen.

## Quantengeld

- **Gemergt am 07.12.:** #750 (`f147e040`, Kern, A2 der Quantengeld-Sitzung), #752 (`08a9ebf7`,
  Quantengeld A5), #755 (`405964d6`, Quantengeld A4, `kasse.py`; Baum gleich dem geprüften Kopf
  `c671f47`).
- **Quantengeld-Sitzungen:** bis 07.12. nachmittags `session_01Y8yGds4mEXFsMfvMt1ZZSP` (am
  Nutzungslimit), dann `session_011TNNxDJckmRRYt6Fi2kVpX` (Zweig
  `claude/uebergabe-quantengeld-0z97q9`, bei 90 % ihres Limits). Sie übernahm #754 als #755
  (Cherry-Pick, gleiche `patch-id`) und schloss #754 mit Verweis.
- **Am 07.12. unerreichbar:** `session_01Y8yGds4mEXFsMfvMt1ZZSP` und die Prüfsitzung von #754,
  `session_01Y8yGduBWr1xyDyBM35txLk` (deren Rohtext fehlt; darum Prüftexte sofort posten).
  Gegen 16:15 UTC auch `session_011TNNxDJckmRRYt6Fi2kVpX` und ihre Prüfsitzung
  `session_011TNNxCY3s2mPsvnaQgXWVe` (Prüfung von #755 und #756). Weiter macht
  `session_014qgGeFo5kYJJWpSuHqT5Zy`; sie übernahm #756 als #757 (Cherry-Pick, gleiche
  `patch-id`), schloss #756 mit Verweis und ließ die Nachprüfung von der neuen Prüfsitzung
  `session_014qgGeHtobkdNv83UJS6QU8` machen.
- **#757 übernommen:** `session_014qgGeFo5kYJJWpSuHqT5Zy` und `session_014qgGeHtobkdNv83UJS6QU8`
  waren gegen 18:50 UTC nicht mehr erreichbar. #757 wurde zuletzt um 17:52 UTC geändert (Kopf
  `2945c239`, CI grün, Nachprüfung dieses Commits ausstehend) und kollidierte seit #753 mit `main`.
  Weiter macht `session_011TNNxDUGS77JFhH9JFd9Cy` (Zweig `claude/quantengeld-uebergabe-b6lpdp`). Sie
  übernahm #757 als #758 per Merge, die Commits unverändert, und schloss #757 mit Verweis.
- **#758 übernommen:** `session_011TNNxDUGS77JFhH9JFd9Cy` und ihre Prüfsitzung
  `session_011TNNxD6v45dtswFAXpsCJK` fand `get_session` gegen 21:20 UTC nicht mehr. #758 war zuletzt
  um 20:41 UTC geändert (Kopf `4c1af9ed`, CI 16 von 16 grün, Nachprüfung von Befund 1 angefragt).
  Weiter macht `session_014qgGeHKkFLhM32FrvC1158` (Zweig `claude/quantengeld-05oxix`). Die
  Nachprüfung am Kopf `4c1af9ed` machte `session_014qgGeHtobkdNv83UJS6QU8`, die Prüfsitzung von
  #756 und #757 (Kommentar `7496829779` in #758: Befund 1 behoben, drei Hinweise). Die Sitzung
  übernahm #758 als #759: Ihr Zweig zeigt auf den Kopf von #758 (dieselben Commits, ohne
  Cherry-Pick), die Hinweise sind dort behoben, #758 ist mit Verweis geschlossen.
- **„Not found“ heißt nicht sicher beendet:** `session_014qgGeHtobkdNv83UJS6QU8` stand ab etwa
  18 Uhr am Nutzungslimit und ist seit 21:10 UTC wieder erreichbar. `session_011TNNxDUGS77JFhH9JFd9Cy`
  meldete sie um 18:50 UTC als „not found“. Umgekehrt findet `get_session` aus den Sitzungen
  `session_014…` die Sitzungen `session_011…` nicht.
- **CI am 07.12.:** Die Läufe 47900284417 und 47900364066 (Kopf `cd6afdb1`, 19:22 UTC) blieben
  ohne Job auf „queued“. Abbrechen lehnt GitHub ab, auch `force-cancel` (409, „not queued yet“).
  Sie blockieren nichts; die Prüfungen gelten je Commit. „Supply drift watch“: Die geplanten Läufe
  #112 (19:22 UTC) und #113 (21:31 UTC) endeten mit `startup_failure`. #112 wurde um 21:27 UTC neu
  gestartet und steht seitdem auf „queued“; die API zeigt das nur an `run_started_at` (21:27:24 UTC),
  `run_attempt` bleibt 1. Von Hand gestartet lief sie um 21:49 UTC grün (#114, Differenz 0). Geplante
  Läufe kommen bei GitHub oft Stunden zu spät (`wache.yml`).
