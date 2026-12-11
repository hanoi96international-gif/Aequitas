# Archiv der Übergabe: 11.12.2026

Erledigtes aus `docs/SITZUNG_UEBERGABE.md`. Der aktuelle Stand steht dort.

## Gemergt

Am 11.12., mit „Squash and merge“ und der vollen SHA, der Baum danach gleich
dem des geprüften Kopfs.

| Repo | PR | Inhalt |
|---|---|---|
| Aequitas | #774 | Kern, Zeile 51 von `OFFEN.md` (K1b): Die Ansichten von Quanten-W (`GET /api/quanten-w/note` für Note und Token, `GET /api/quanten-w/stand`) setzten einen kalten Topf unter `cs.mu.RLock` in `cs.accounts` ein, mit dem Kontext der Anfrage und ohne Frist. Jetzt lesen sie ihn vor der Sperre (`kontostandVorLesen` aus #772: ohne `cs.mu`, über den Pool, höchstens `kontoAnsichtFrist` lang), für die Note-Ansicht nur bei Note und Token, und setzen ihn nicht ein. Unter der Sperre gilt `quantenWMikroAnsichtLocked`: der Speicher, sonst der vorgelesene Stand, sonst `errKontoNichtVorGelesen`. Ein Lesefehler gibt 503; der Zwischenspeicher des Stands bleibt dabei und nimmt nie `nil` auf. Neue Zeilen 57 und 58 in `OFFEN.md`. Geprüft von `session_013bRLzJSuz2y1u7yo3K4zVg`: Prüfung 7612185274 am Kopf `32236f1b` (N1 niedrig: zwei fail-closed-Regeln ohne Test; H1, H2), Nachtrag 7612185495 zum Merge von `main` (#775), Nachprüfung 7619225740 am Kopf `ff43fa68` („Mergen: ja“, nichts Neues). Gegenproben W1 bis W15, Q3, Q4, Q4b, Q8 und Q9: 20 von 20 rot. CI 16 von 16 grün. Squash `c4f46601` um 11:42 UTC, Baum gleich dem Kopf `ff43fa68`. |

Aus der Quantengeld-Sitzung gemergt: #775 (`2fa29f37`, Testskripte und Prüfstand, übernimmt
#773) und #776 (`9f539c38`, Übergabe und `OFFEN.md` nach #775; Go 1.27.5 und `pion/dtls`
v3.1.14 für den Pflicht-Check `schwachstellen`). Einzelheiten in ihren PRs.

## Kern

- **Befunde von #774:** N1, H1 und H2 behoben in `def009d8`. Die Teile unter der Sperre sind
  eigene Funktionen (`quantenWNoteAnsichtLocked`, `quantenWStandMitVorab`) und ohne Datenbank
  getestet; der Test mit kaltem Topf hat einen S3-Eintrag. Danach `main` mit #776 in den Zweig
  gemergt (`ff26f294`), die Übergabe nachgezogen (`ff43fa68`).
- **Schwachstellen:** Den Fix (Go 1.27.5, `pion/dtls` v3.1.14) hatte diese Sitzung lokal fertig
  (`eef36b9`). Gemergt hat ihn die Quantengeld-Sitzung als #776, bytegleich; `eef36b9` wird nicht
  gebraucht.
- **Nutzungslimit:** Um 07:31 UTC erreichten Kern- und Prüfsitzung das Nutzungslimit, bis 11:00
  UTC. Der Auftrag zur Nachprüfung ging dabei verloren und wurde danach per `send_message` neu
  geschickt. Der Container startete neu (Postgres danach neu starten:
  `pg_ctlcluster 16 main start`).
- **Weiterleitung maskiert:** Wie am 10.12. maskierte die Weiterleitung der Nachprüfung `<` und
  `>`. Gepostet ist der Text aus dem Aufruf von `send_message`, ohne Maskierung; er ist bis auf die
  Maskierung gleich der Weiterleitung.
