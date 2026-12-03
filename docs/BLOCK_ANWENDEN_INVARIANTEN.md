# Was beim Anwenden eines Blocks gilt

Stand 02.12.2026. Diese Seite ist der Prüfauftrag für die externe Prüfung
(Betreiberliste D1, `docs/AUDIT_ANFRAGE.md`). Sie beschreibt, was der Code
**tut**, nicht was er tun sollte. Wo beides auseinandergeht, steht es unter
„Offen“. Grundlage: `docs/ANALYSE_UEBERBLICK_2026-12-02.md`, Befund H3.

## 1. Zwei Wege in den Zustand

| Weg | Wer | Wo | Was geschieht |
|---|---|---|---|
| **Annehmen** | genau ein Knoten: der Leiter | `annahme_tor.go`, `leitung_verteilt.go` (`DarfAnnehmen`, `annahmeBeginnen`, `nimmtAnFuer`) | Eine Transaktion von außen (API, RPC) wird geprüft und sofort auf den eigenen Zustand angewandt: in einer Datenbank-Transaktion zusammen mit ihrer Zeile im Ausgang (`runAtomicWithOutbox`). Aus dem Ausgang baut der Knoten Blöcke. |
| **Nachspielen** | jeder andere Knoten, und der Erzeuger beim Nachholen | `block.go`: `AddPeerBlock`, dann `replayTransactions` | Ein fremder Block wird erst geprüft, dann Transaktion für Transaktion auf den eigenen Zustand angewandt, in **einer** Datenbank-Transaktion und unter `cs.mu`, das durchgehend gehalten wird. |

**Invariante A (heute erzwungen):** Es gibt nur einen annehmenden Knoten.
`DarfAnnehmen` ist nur für den Leiter wahr. Wer Konten belastet, fragt mit
diesen Konten. Die Registrierung fragt ohne Konto und geht deshalb über den
Leiter. So nimmt nie mehr als ein Knoten denselben Nullifier an.

## 2. Bevor ein fremder Block nachgespielt wird

`AddPeerBlock` weist den ganzen Block ab, wenn eine dieser Prüfungen scheitert.
Die Reihenfolge entspricht dem Code: erst billige Prüfungen, dann Kryptographie,
dann Nachschlagen.

1. Der Knoten ist nicht beschädigt (`degraded`), und kein Resync läuft.
2. Der Block liegt nicht zu weit vor der eigenen Spitze. Ein Erzeuger mit vielen
   nicht anhängenden Blöcken wird gedrosselt (Schutzschalter).
3. Kein Genesis von außen. Der Hash stimmt mit dem selbst gerechneten überein.
4. Die Unterschrift ist da, wohlgeformt und stammt vom genannten Erzeuger
   (secp256k1, ab dem Stichtag zusätzlich der PQ-Stempel, `pruefePQStempel`).
5. Der Erzeuger ist zugelassen (`AUTHORIZED_VALIDATORS`, heute nur C1) und
   nicht gesperrt (`IsValidatorSuspended`, ab dem FromSync-Stichtag auch für
   Blöcke aus dem Sync).
6. Es gibt Eltern, höchstens 256 und keine doppelten (`eltern_grenze.go`). Der
   Zeitstempel liegt nicht in der Zukunft (`zeitstempelZukunft`). Ein spät
   eingehängter Block mit Bindung oder Beweis wird abgewiesen
   (`spaet_eingehaengt.go`). Die Höhe passt zu den Eltern.
7. Jede Transaktionsart ist zur Blockzeit bekannt (`bekannteTxArt`,
   `block_tauglich.go`). Felder, die nur eine Art tragen darf, stehen nur dort.

## 3. Beim Nachspielen: überspringen oder ganz zurück

Innerhalb von `replayTransactions` gibt es für jede Transaktion drei Ausgänge:

| Ausgang | Folge |
|---|---|
| **angewandt** | Der Zustand ändert sich, der Block läuft weiter. |
| **übersprungen** (`continue`) | Die Transaktion wirkt nicht, der Rest des Blocks läuft weiter. |
| **hardFailure** | Der ganze Block wird zurückgerollt: SQL-Rollback und Wiederherstellung des Speichers aus dem Schnappschuss vor dem Block. Der Block gilt als abgewiesen. Scheitert derselbe Block immer wieder, löst die Replay-Mauer die Heilung aus (`replay_mauer.go`, Resync vom signierten Snapshot). |

**Übersprungen wird heute:**
- bei einer deterministischen Ablehnung aus dem eigenen Zustand
  (`ErrZustandLehntAb`, `zustand_ablehnung.go`): bei `transfer` (nicht gedeckt;
  mit Quantennote stattdessen hardFailure), `vorbehalt`,
  `vorbehalt_ausfuehrung`, `kappung`, `validator_bindung` und
  `checkpoint_zertifikat`. Übersprungene Überweisungen werden gezählt.
- wenn Pflichtfelder fehlen (`transfer`, Swaps, Liquidität, `faucet`; bei
  `register_human` Wallet oder Nullifier). Das ist für alle Knoten gleich.
- wenn eine Runde der Ausschüttung schon angewandt ist (Schutz gegen doppelte
  Auszahlung).
- bei `register_human`, wenn Wallet oder Nullifier schon registriert sind.
  Bis zur Korrektur in Offen 1 auch bei **jedem anderen** Fehler aus
  `registerHumanMitZeitenLocked`.

**hardFailure** ist der Ausgang für alles andere: ungültiger Groth16-Beweis
oder ungültige Felder bei `register_human`, jeder Fehler bei Swaps,
Liquidität und `faucet`, nicht nachrechenbare Werte des Erzeugers
(`nachrechnenTxLocked`, `pruefeErhaltungLocked`), Datenbankfehler bei den
Arten mit Überspringen und unbekannte Arten.

## 4. Die StateRoot meldet nur

Nach der letzten Transaktion rechnet der Knoten die StateRoot selbst und
vergleicht sie mit der des Blocks. **Bei einer Abweichung wird der Block
trotzdem angenommen.** Die Abweichung wird gezählt und in
`/api/health/combined` gemeldet. Geschwisterblöcke zählen dabei gesondert
(`stateRootGeschwister`), die Selbstheilung (`autoheal.go`) zählt nur echte
Abweichungen (`stateRootEcht`). Begründung im Code: Zwei Erzeuger auf derselben
Höhe ergeben für einen dritten Knoten immer verschiedene Wurzeln.

**Folge:** Durchgesetzt werden nur die Prüfungen aus Abschnitt 2 und die je
Transaktion aus Abschnitt 3. Zwei Knoten, die verschieden überspringen, bleiben
verschieden. Sichtbar macht das nur der Vergleich der StateRoot, und behoben
wird es nur durch einen Resync.

## 5. Warum das heute hält, und wann nicht mehr (H3)

Mit einem einzigen annehmenden Knoten (Invariante A) und einem einzigen
Erzeuger überspringen alle Knoten dieselben Transaktionen. Der Erzeuger hat
jede Transaktion beim Annehmen geprüft. Die Grundursache für Abweichungen ist
nicht behoben, sondern abgesperrt: Annehmen und Nachspielen können dieselbe
Transaktion in verschiedener Reihenfolge gegen verschiedene Stände prüfen
(`zwei_produzenten_realdb_test.go`). **Vor einem zweiten Erzeuger** muss das
behoben sein: Ausführung in kanonischer Reihenfolge, und eine abweichende
StateRoot weist ab, statt nur zu melden.

## 6. Offen (für die Prüfung)

1. **`register_human` überspringt bei jedem Fehler.** Beim Nachspielen führt
   ein Fehler aus `registerHumanMitZeitenLocked` zum Überspringen, auch wenn er
   aus der Datenbank kommt (Konto speichern, Vermögensgrenze). Die Funktion hat
   das Konto im Speicher dann schon geändert (Mensch, Startbetrag). Der
   Nullifier wird freigegeben, der Block läuft weiter. Andere Arten setzen
   bei Datenbankfehlern hardFailure. **Korrektur liegt vor** (Kern-Commit
   `626ec7f6` auf dem Zweig `claude/weiter-2ttz7w`, eigener PR): nur „schon
   registriert“ wird übersprungen, alles andere setzt hardFailure. Bis zum
   Merge gilt der alte Stand.
2. **Scheitert das Zurückrollen, läuft der Knoten weiter.** Nach einem
   hardFailure schreibt `restoreFromRollbackLocked` den alten Stand zurück.
   Scheitert das, steht nur `CRITICAL` im Log, beim Nachspielen wie beim
   Annehmen (`runAtomicWithOutbox`). Speicher und Datenbank können dann
   abweichen. Neu gestartet wird nur nach einer Panik
   (`atomic_abschluss.go`). Der Kommentar an `restoreFromRollback` nennt das
   selbst als offene Aufgabe. **Korrektur liegt vor** (Kern-Commit
   `9b2ecdbb`, eigener PR): Alle sieben Fehlerpfade gehen über
   `zurueckrollenOderNeustart`. Scheitert das Zurückrollen, startet der
   Knoten unter der gehaltenen Sperre neu, und der Zustand kommt aus der
   Datenbank. Bis zum Merge gilt der alte Stand.
3. **41 Sperren ohne `defer`**, darunter in `replayTransactions` und
   `AddPeerBlock` (`sperre_mit_defer_test.go`). Eine Panik dazwischen lässt die
   Sperre liegen.
4. **Prüfungen, die nur für einen Erzeuger gelten:** GHOSTDAG-Werte stehen
   nicht im Blockhash, und es gibt keine Grenze „ein Block je Slot und
   Erzeuger“ (`docs/OFFEN.md`, Code 10). Snapshot und Selbstheilung vertrauen
   C1.

Bekannte Fehler und ihre Einordnung stehen in `docs/OFFEN.md` (Sichtung
02.12.2026). Was davon zuerst behoben wird, sagt die Übergabe.
