# Kredit Stufe 1: Zahlungsziel (Entwurf, noch kein Code)

Stand 29.11.2026. Grundlage: `docs/GRUNDPFEILER.md` Pfeiler 6, `docs/WIRTSCHAFT_REIFEPRUEFUNG.md` Abschnitt 4.
Rechtliche Aussagen sind Hinweise, keine Rechtsauskunft.

## 0. Grundsatz des Betreibers (29.11.2026, gilt ohne Ausnahme)

> **Kein Konto hat jemals ein Minus-Guthaben. Durch Kredit entsteht niemals neues Geld.**

Folgen:
- **Stufe 3 (gegenseitiger Kredit wie WIR/Sardex) ist gestrichen.** Sie hätte Konten ins Minus gehen lassen.
- Jeder Kredit bei Aequitas ist **vorhandenes AEQ**, das jemand einem anderen überlässt, oder eine **Forderung**, die
  erst mit vorhandenem AEQ beglichen wird. Die Summe aller Guthaben ändert sich durch Kredit nie.
- Eine Zahlung, die das Guthaben nicht deckt, findet **nicht** statt (wie heute bei jeder Überweisung). Eine Schuld
  bleibt dann offen, sie wird nie gegen das Konto verbucht.

## 1. Was Stufe 1 ist

Ein Unternehmen liefert jetzt, ein anderes zahlt später. Auf der Kette steht eine **Rechnung mit Frist**, die beide
unterschrieben haben. Es fließt kein Geld, bis der Schuldner zahlt. Kein Zins, keine Gebühr, keine Strafe.

Nutzen: Läden müssen nicht vorher Geld ansammeln, um Ware zu bekommen. Und es entsteht eine **Zahlungsgeschichte**
(pünktlich, verspätet, offen), auf der später die Grenzen für Stufe 2 aufbauen.

## 2. Ablauf

| Schritt | Transaktion | Unterschreibt | Wirkung |
|---|---|---|---|
| 1 | `rechnung_stellen` | Lieferant | Rechnung „gestellt“: Schuldner, Betrag, Fälligkeit, Referenz-Hash. **Bindet noch niemanden.** |
| 2a | `rechnung_annehmen` | Schuldner | Rechnung „offen“ (Zahlungsziel vereinbart) |
| 2b | `rechnung_ablehnen` | Schuldner | Rechnung „abgelehnt“, erledigt |
| – | (Zeit) | – | Nicht angenommen nach 14 Tagen → „verfallen“ |
| 3 | `rechnung_zahlen` | Schuldner | normale Überweisung an den Lieferanten mit Bezug auf die Rechnung; **Teilzahlung erlaubt**, nie mehr als der offene Rest; bei vollem Betrag „bezahlt“ |
| 4 | `rechnung_storno` | Lieferant | senkt den offenen Rest oder erlässt ihn ganz (Gutschrift); der Schuldner kann eine angenommene Rechnung nicht stornieren |
| – | (Fälligkeit verstrichen) | – | Status „überfällig“, nur sichtbar, keine Folge auf dem Konto |

**Keine automatische Abbuchung in Stufe 1.** Der Schuldner zahlt selbst; die App erinnert. Eine automatische Zahlung
wäre eine Überweisung, die niemand im Moment unterschreibt. Das ist eine eigene Sicherheitsfrage (Zuständigkeit im
verteilten Term) und kommt frühestens mit Stufe 2.

`rechnung_zahlen` ist eine gewöhnliche Überweisung. Es gelten alle bestehenden Regeln: Deckung, Gebühren
(Unternehmen → Unternehmen 0,1 %), Vermögensgrenze und Freigrenze des Empfängers, Buchführung für Umsatz und
Liegegeld (Zahlungen zwischen Firmen nach 4.3 im Unternehmenskonzept). Reicht das Guthaben nicht, wird die Zahlung
abgelehnt, und die Rechnung bleibt offen.

## 3. Wer darf

| Rolle | Stufe 1 | Warum |
|---|---|---|
| Lieferant | offenes Unternehmen **oder Mensch** (der Pilotladen arbeitet auf einem Menschenkonto) | Zu entscheiden, siehe 9. |
| Schuldner | nur **offenes Unternehmen** | Kauf auf Rechnung für Verbraucher berührt Verbraucherrecht; erst nach Rechtsprüfung |
| Freie Adressen, Verträge, Protokoll-Töpfe | weder noch | keine Menschen dahinter |
| Lieferant = Schuldner oder gemeinsame Verantwortliche | erlaubt, **zählt aber nicht** für die Zahlungsgeschichte | eigene Firmen sollen sich keinen Ruf erzeugen |

## 4. Grenzen (alles fest begrenzt)

| Grenze | Wert (Vorschlag) |
|---|---|
| Betrag | > 0 und ≤ 25.000 AEQ je Rechnung (Vielfaches des fairen Anteils, wie alle Grenzen) |
| Fälligkeit | 1 bis 90 Tage nach Annahme |
| Annahmefrist | 14 Tage, danach „verfallen“ |
| Gestellte, nicht angenommene Rechnungen | höchstens 20 je Schuldner, 100 je Lieferant (gegen Zuschütten) |
| Offene (angenommene) Rechnungen | höchstens 100 je Schuldner, 500 je Lieferant |
| Referenz | genau 32 Byte (Hash der Rechnungsnummer). **Kein Klartext**, keine Namen, keine Positionen auf der Kette |
| Aufbewahrung | Erledigte Rechnungen werden nach 400 Tagen gelöscht; die Zahlungsgeschichte bleibt als Zähler. Offene und überfällige erlöschen auf der Kette nach 3 Jahren (die Forderung außerhalb der Kette bleibt davon unberührt, Rechtsfrage 23) |
| Transaktionen | laufen durch die bestehende Annahme mit ihren Ratengrenzen; keine eigene Warteschlange |

## 5. Zahlungsgeschichte (Grundlage für später)

Je Unternehmen als Schuldner, öffentlich:
- Zahl und Summe der Rechnungen: **pünktlich bezahlt**, **verspätet bezahlt**, **überfällig offen**.
- Zahl der **verschiedenen** Lieferanten, mit denen das geschah.
- Es zählen nur Rechnungen über mindestens 10 AEQ, nur von Lieferanten ohne gemeinsame Verantwortliche und je Lieferant
  höchstens 12 im Jahr. So kann man sich mit vielen Kleinstrechnungen oder einem befreundeten Lieferanten keinen Ruf
  kaufen.

Diese Zahlen sind **nur Anzeige**. In Stufe 1 hängt an ihnen keine Grenze und kein Vorteil.

## 6. Missbrauch und Antwort

| Angriff | Antwort | Test |
|---|---|---|
| Rechnung an eine fremde Firma, um sie als Schuldner hinzustellen | Ohne Annahme durch den Schuldner gilt nichts; nicht angenommene Rechnungen fließen nicht in die Zahlungsgeschichte | Rechnung ohne Annahme → kein Zähler |
| Zuschütten mit Rechnungen | Grenzen je Schuldner und Lieferant, Verfall nach 14 Tagen | 21. gestellte Rechnung an denselben Schuldner abgelehnt |
| Fremde Unterschrift / Annahme durch Dritte | Annahme nur mit Unterschrift der Schuldneradresse; Prüfung auf jedem Knoten | Annahme mit fremdem Schlüssel abgelehnt |
| Wiederholung einer alten Annahme oder Zahlung | Rechnungs-ID = Hash(Lieferant, Schuldner, Nonce des Lieferanten); jede Statusänderung nur aus dem passenden Vorzustand; Transaktions-Nonce wie überall | zweite Annahme, Zahlung auf bezahlte Rechnung abgelehnt |
| Überzahlung, um Geld „durchzuschleusen“ | Zahlung höchstens offener Rest | Zahlung > Rest abgelehnt |
| Zahlung ohne Deckung | normale Überweisungsprüfung, kein Minus | Zahlung mit zu wenig Guthaben abgelehnt, Rechnung bleibt offen, Guthaben unverändert |
| Ruf erzeugen mit eigenen Firmen | gemeinsame Verantwortliche zählen nicht; je Lieferant Deckel; verschiedene Lieferanten werden gezählt | Rechnung zwischen Firmen mit gemeinsamem Menschen → kein Zähler |
| Rechnung als handelbares Papier (Factoring) | Rechnungen sind **nicht übertragbar**; nur der ursprüngliche Lieferant erhält die Zahlung | keine Transaktion zum Abtreten vorhanden; Zahlung an anderen Empfänger mit Bezug abgelehnt |
| Lieferant storniert, um Geld zurückzubekommen | Storno ändert nur die Forderung, bewegt kein Geld; Erstattung ist eine normale Überweisung | Storno nach Teilzahlung senkt nur den Rest |
| Geld verstecken (vor Liegegeld/Vermögensgrenze) | Eine Forderung ist kein Guthaben, es liegt nirgends AEQ; nichts ändert sich an Liegegeld oder Grenzen | Summe aller Guthaben vor/nach Stellen, Annehmen, Storno gleich |
| Unterschiedlicher Stand auf Knoten | Rechnungen sind Teil des Zustands (StateRoot); jeder Knoten prüft Unterschrift, Status, Fristen und Grenzen selbst; Zeit = Blockzeit, nicht Uhr des Knotens | Nachspielen ergibt denselben StateRoot |

## 7. Sicherheit (die fünf Fragen aus AGENTS.md)

1. **Wer erreicht den Code?** Jeder über das öffentliche RPC (Transaktionen) und jeder Peer (Blöcke mit diesen
   Transaktionen). Alles wird als feindlich behandelt, bis Unterschrift, Status und Grenzen geprüft sind.
2. **Was ist begrenzt?** Betrag, Fristen, Zahl gestellter und offener Rechnungen je Partei, Referenz 32 Byte,
   Aufbewahrung 400 Tage / 3 Jahre. Keine neue Warteschlange, keine Goroutinen; Abfrage-API mit Seitengröße ≤ 100.
3. **Was passiert im Fehlerfall?** Fail-closed: ungültiger Status, fehlende Unterschrift, fehlende Deckung → Transaktion
   abgelehnt, kein Teilzustand. Ein Fehler im Rechnungsteil einer Zahlung lässt die ganze Zahlung scheitern.
4. **Bleibt jede Prüfung bei jedem Knoten?** Ja. Rechnungsstand und Zähler liegen im Zustand und gehen in den StateRoot;
   Fälligkeit und Verfall werden aus der Blockzeit berechnet, nicht aus der Uhr des Knotens.
5. **Missbrauchstests:** jede Zeile in Abschnitt 6 bekommt einen Test, der den Angriff zeigt.

Vor dem Merge: eigene Sicherheitsprüfung des Diffs (Kontostände sind betroffen), Ergebnis als PR-Kommentar.
Einführung wie üblich **schlafend bis zu einem Stichtag**, damit alle Knoten gleichzeitig umschalten.

## 8. Recht (Hinweise)

- Ein Zahlungsziel zwischen Unternehmen ist ein gewöhnlicher Lieferantenkredit; das Protokoll gibt kein Geld und
  vermittelt keinen Kredit. **Trotzdem in die Kanzlei-Fragen aufnehmen** (Teil F).
- **Kein Factoring:** Rechnungen sind nicht übertragbar, niemand kauft Forderungen an (Factoring ist eine
  erlaubnispflichtige Finanzdienstleistung).
- **Verbraucher als Schuldner** erst nach Rechtsprüfung (Verbraucherkredit, Zahlungsaufschub).
- Auf einer öffentlichen Kette sind Parteien, Betrag und Frist **für alle sichtbar**, wie schon heute jede Überweisung
  und die Monatssummen der Unternehmen. Das muss jede Firma vorher wissen (App-Hinweis). Datenschutz: nur Hashes, keine
  Namen oder Positionen.

## 9. Offene Entscheidungen

1. **Darf ein Mensch Lieferant sein?** (Pilotladen auf Menschenkonto.) Vorschlag: ja.
2. **Grenzen in Abschnitt 4** so übernehmen? Vorschlag: ja, im Pilot nachjustieren.
3. **Bauen jetzt oder mit dem Pilot?** Am 02.10.2026 wurde entschieden: kein neuer Code für Unternehmen vor dem Pilot.
   Vorschlag: Entwurf jetzt fertig und rechtlich vorprüfen lassen, Code, sobald die Pilotstadt feststeht.

## 10. Bauplan (für später)

- Transaktionen `rechnung_stellen`, `rechnung_annehmen`, `rechnung_ablehnen`, `rechnung_zahlen`, `rechnung_storno`
  in der Annahme (`annahme_typ.go`) und beim Nachspielen (`block.go`), schlafend bis Stichtag.
- Eigene Tabelle `rechnungen` (ID, Lieferant, Schuldner, Betrag, bezahlt, Fälligkeit, Status, Referenz, Zeiten) und
  `zahlungsgeschichte` (Zähler je Schuldner); beides im StateRoot und im Snapshot.
- Zuständigkeit im verteilten Term: Rechnungszustand gehört zum **Schuldnerkonto** (dessen Zuständiger ändert ihn);
  `rechnung_zahlen` belastet ohnehin das Schuldnerkonto.
- API `GET /api/rechnungen?adresse=…` (seitenweise), App: Rechnungen stellen, annehmen, bezahlen, Erinnerung.

## 11. Ausblick Stufe 2 unter dem Grundsatz

Darlehen zwischen Menschen bleiben möglich: Der Verleiher überweist **vorhandenes** AEQ, die Rückzahlung kommt aus
künftigen Eingängen (höchstens 20 % je Eingang, nie aus dem Grundeinkommen). Reicht nichts ein, bleibt die Schuld offen.
Ein Minus entsteht nie. Voraussetzung: verlässliche Einmaligkeit (Iris) und Rechtsprüfung.
