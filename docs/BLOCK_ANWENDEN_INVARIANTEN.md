# Was beim Anwenden eines Blocks gilt

Stand 02.12.2026, Abschnitte 3 und 6 nachgeführt am 07.12.2026. Diese Seite
ist der Prüfauftrag für die externe Prüfung (Betreiberliste D1,
`docs/AUDIT_ANFRAGE.md`). Sie beschreibt, was der Code **tut**, nicht was er
tun sollte. Wo beides auseinandergeht, steht es unter „Offen“. Grundlage:
`docs/ANALYSE_UEBERBLICK_2026-12-02.md`, Befund H3.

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
| **hardFailure** | Der ganze Block wird zurückgerollt: SQL-Rollback und Wiederherstellung des Speichers aus dem Schnappschuss vor dem Block. Scheitert die Wiederherstellung, startet der Knoten unter `cs.mu` neu (`zurueckrollenOderNeustart`). Der Block gilt als abgewiesen. Scheitert derselbe Block immer wieder, löst die Replay-Mauer die Heilung aus (`replay_mauer.go`, Resync vom signierten Snapshot). |

Am Ende des Blocks schreibt ein Commit alles fest. Meldet er einen Fehler,
startet der Knoten unter `cs.mu` neu, ohne Speicher, Nullifier oder Datenbank
zurückzurollen (`commitOderNeustart`): Der Ausgang eines solchen Commits ist
unbekannt, der Zustand kommt nach dem Start aus der Datenbank. Nur wenn lib/pq
meldet, dass die Transaktion schon gescheitert war (`pq.ErrInFailedTransaction`,
etwa weil `kopfAlsNachgespieltMarkieren` scheiterte und nur eine Warnung schrieb), ist
sicher nichts festgeschrieben. Dann rollt der Knoten zurück und weist den Block
ab wie nach einem hardFailure, mit der Replay-Mauer (`errNichtFestgeschrieben`).
Ebenso startet der Knoten neu, wenn eine Panik oder ein `runtime.Goexit` die
Ausführung unter `cs.mu` verlässt.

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
- bei `register_human`, wenn Wallet oder Nullifier schon registriert sind
  (seit #711 nur dann, Offen 1).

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

1. **Erledigt mit #711:** `register_human` überspringt beim Nachspielen nur
   noch, wenn Wallet oder Nullifier schon registriert sind; jeder andere Fehler
   aus `registerHumanMitZeitenLocked` setzt hardFailure. Befund vom 02.12.:
   Jeder Fehler führte zum Überspringen, auch einer aus der Datenbank, obwohl
   das Konto im Speicher schon geändert war.
2. **Erledigt mit #712 und #753:** Scheitert das Zurückrollen nach einem
   hardFailure, startet der Knoten unter der gehaltenen Sperre neu
   (`zurueckrollenOderNeustart`, #712), beim Nachspielen wie beim Annehmen
   (`runAtomicWithOutbox`). Meldet der Commit einen Fehler, rollt der Knoten
   nicht mehr zurück, sondern startet ebenso neu (`commitOderNeustart`,
   #753); sonst schrieb das Zurückrollen nach einem Commit, der trotz Fehler
   geschah, den alten Stand über den festgeschriebenen. Zurück rollt er nur,
   wenn sicher nichts festgeschrieben ist (Abschnitt 3). Befund vom 02.12.:
   Scheiterte das Zurückrollen, stand nur `CRITICAL` im Log. Die Schnellpfade
   (`transferConcurrent`, `registerHumanConcurrent`,
   `processTransferBatchConcurrent`) folgen (`docs/OFFEN.md`).
3. **Sperren ohne `defer`:** Am 02.12. 41 Stellen (`sperre_mit_defer_test.go`).
   Eine Panik dazwischen lässt die Sperre liegen. Stand und Rest:
   `docs/OFFEN.md`, Code 7b.
4. **Prüfungen, die nur für einen Erzeuger gelten:** GHOSTDAG-Werte stehen
   nicht im Blockhash, und es gibt keine Grenze „ein Block je Slot und
   Erzeuger“ (`docs/OFFEN.md`, Code 10). Snapshot und Selbstheilung vertrauen
   C1.

Bekannte Fehler und ihre Einordnung stehen in `docs/OFFEN.md` (Sichtung
02.12.2026). Was davon zuerst behoben wird, sagt die Übergabe.
