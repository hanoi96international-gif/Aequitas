# Mitbestimmung Stufe 1: Meinungsbild

Stand 01.12.2026: **Kette gebaut und geprüft, schlafend** (`x/humanity/keeper/mitbestimmung.go`, Stichtag `mitbestimmungAbUnix` = nie;
Sicherheitsprüfung `docs/SICHERHEITSPRUEFUNG_MITBESTIMMUNG_2026-12-01.md`). **App-Seite gebaut** (`app/mitbestimmung.tsx`, App-Zweig
`claude/trusting-johnson-ixavz5`, noch in keinem Release). Fahrplan #2 (`docs/AUFBAU_FAHRPLAN.md`), Grundsatz aus `docs/GRUNDPFEILER.md` Pfeiler 8:
> Regeln ändern die Menschen, die das Geld nutzen, mit einer Stimme je Mensch, innerhalb fester Grenzen, die nur
> eine große Mehrheit verschieben kann.

**Stufe 1 bindet noch nichts.** Sie baut die Bausteine (Frage stellen, unterstützen, abstimmen, zählen) und zeigt
ehrlich, was die Menschen wollen. Das Team ändert Zahlen weiter nur innerhalb der Spannen und begründet es öffentlich.
Bindend wird erst Stufe 2 (Fahrplan #5), mit geheimer Wahl und verlässlichem Personennachweis.

## 1. Ablauf

| Schritt | Transaktion | Wer | Wirkung |
|---|---|---|---|
| 1 | `frage_stellen` | jeder verifizierte Mensch | Frage „vorgeschlagen“: Titel ≤ 120 Zeichen, Text ≤ 1.000 Zeichen, Art (Ja/Nein **oder** Zahl in einer Spanne), Dauer 7–30 Tage. Text danach unveränderlich (Hash im Eintrag). |
| 2 | `frage_unterstuetzen` | verifizierte Menschen | Ab **max(10, 2 % aller Menschen)** Unterstützern wird die Frage zur Abstimmung, Beginn mit dem nächsten Block. Nicht erreicht nach 30 Tagen → verfallen. |
| 3 | `stimme` | verifizierte Menschen (siehe Abschnitt 7, Nr. 4) | Ja / Nein / Enthaltung, bzw. eine Zahl in der Spanne. **Bis zum Ende änderbar**, es zählt die letzte. |
| 4 | (Ende, Bezugszeit) | jeder Knoten | Ergebnis: Ja/Nein/Enthaltung mit Anteilen und Beteiligung; bei Zahlen der **Median** (ein Ausreißer kann ihn nicht verschieben). |

Fragen des Teams laufen genauso (kein Vorrecht, kein Abkürzen der Unterstützung). Sie sind nur als „vom Team“
gekennzeichnet.

## 2. Was öffentlich ist – ehrlich

Auf einer öffentlichen Kette ist in Stufe 1 **jede Stimme mit ihrer Adresse sichtbar**. Das macht Stimmenkauf und Druck
möglich, denn wer kauft, kann nachprüfen. Für ein Meinungsbild ist das vertretbar, für bindende Abstimmungen nicht.
Gegenmittel in Stufe 1: Die Stimme ist bis zum Ende änderbar, deshalb ist eine gekaufte Stimme nicht sicher. Die App
sagt vor jeder Stimme deutlich: „Deine Stimme ist öffentlich.“

**Stufe 2 braucht die geheime Wahl:** Stimmen werden verschlüsselt an drei unabhängige Zähler geteilt, und nur die
Summe wird geöffnet. Das ist dieselbe Idee wie beim Iris-Abgleich (`forschung/iris-station/ABGLEICH.md`). Alternativ
MACI (Stimmen per Schlüsselwechsel nachträglich entwertbar). Entscheidung mit Stufe 2.

## 3. Grenzen (alles fest begrenzt)

| Grenze | Wert |
|---|---|
| Vorgeschlagene + laufende Fragen insgesamt | höchstens 20 (danach `frage_stellen` abgelehnt) |
| Je Mensch | höchstens 1 eigene Frage, die vorgeschlagen ist oder läuft; höchstens 3 neue Fragen in 365 Tagen |
| Unterstützungen je Mensch | höchstens 10 laufende |
| Stimmänderungen | höchstens 10 je Mensch und Frage |
| Titel / Text | 120 / 1.000 Zeichen, Steuerzeichen entfernt (wie `normText`) |
| Zahlenfragen | ganze Zahlen, Spanne höchstens 0 bis 1.000.000, Schrittweite fest |
| Aufbewahrung | Frage samt Stimmen 400 Tage nach Ende, dann aus dem Zustand entfernt (Ergebnis bleibt in den Blöcken nachlesbar) |
| Fragen im Register | höchstens 1.180 (= 20 × 59, das Erreichbare), beim Einfügen erzwungen |
| Register gesamt | höchstens 50.000 Stimmen und 50.000 Unterstützungen (ein Wert in chain_config, je Änderung ganz geschrieben); darüber eigene Tabelle wie bei Quantengeld W |
| API | `GET /api/mitbestimmung?seite=n` und `?id=…&seite=n`, je ≤ 100 Einträge |

## 4. Missbrauch und Antwort (je ein Test)

| Angriff | Antwort |
|---|---|
| Zweimal abstimmen | eine Stimme je Mensch und Frage; jede neue ersetzt die alte |
| Nicht-Mensch stimmt (Unternehmen, freie Adresse, Topf) | nur Adressen, die beim Nachspielen Mensch sind und vor Beginn registriert waren |
| Viele Konten kurz vor Schluss registrieren | Nur so stark wie der Personennachweis: jeder Mensch hat genau ein Konto. Die Registrierungszeit steht nicht im Zustand der Kette; für Stufe 2 nötig (Abschnitt 7, Nr. 4) |
| Unterschrift für Frage A bei Frage B verwenden | die unterschriebene Nachricht enthält Fragen-ID, Wahl und Zeit; Zeit höchstens eine Stunde alt (wie `auftrag_nachweis.go`) |
| Alte Stimme nachträglich einspielen, um eine neuere zu überschreiben | unterschriebene Zeit muss neuer sein als die gespeicherte Stimme dieses Menschen |
| Stimme nach dem Ende | Ende nach der Bezugszeit (Abschnitt 5a); spätere Stimmen abgelehnt, bei jedem Knoten gleich |
| Frage zuschütten | Höchstzahlen in Abschnitt 3, Verfall nach 30 Tagen ohne genug Unterstützung |
| Text nach Beginn ändern | Text-Hash fest im Eintrag, keine Änderungstransaktion |
| Zahl außerhalb der Spanne | abgelehnt, nicht gekappt |
| Knoten zählen verschieden | Fragen, Stimmen und Ergebnis liegen im Zustand und gehen in den StateRoot; jede Zeitentscheidung aus der Bezugszeit in der Transaktion |
| Team bevorzugt sich | keine Sonderrechte, nur Kennzeichnung |

## 5. Sicherheit (die fünf Fragen aus AGENTS.md)

1. **Wer erreicht den Code?** Jeder über RPC und jeder Peer (Blöcke). Alles feindlich, bis Unterschrift (Nachweis),
   Menschsein, Zeit und Grenzen geprüft sind.
2. **Was ist begrenzt?** Abschnitt 3; keine neue Warteschlange, keine Goroutinen.
3. **Fehlerfall?** Fail-closed: jede fehlgeschlagene Prüfung lehnt die Transaktion ab; ein Block mit ungültiger
   Abstimmungstransaktion wird wie bei den Unternehmensarten ganz abgelehnt.
4. **Prüft jeder Knoten selbst?** Ja: Unterschrift, Menschsein zum Beginn, Fristen aus der Blockzeit, Zählung.
5. **Missbrauchstests:** jede Zeile in Abschnitt 4.

### 5a. Bezugszeit (Sicherheitsprüfung 01.12.2026)

Der Leiter nimmt einen Auftrag mit seiner Uhr an und wendet ihn sofort an; die anderen Knoten spielen ihn später mit
der Blockzeit nach. Damit beide zum selben Zustand kommen, trägt jede Mitbestimmungs-Transaktion ihre **Bezugszeit**
(`distribution_at`, vom Leiter bei der Annahme gesetzt). Gestellt, Beginn, Ende, Verfall und Aufräumen rechnen nur mit
ihr. Die Blockzeit prüft lediglich, dass die Bezugszeit höchstens 5 min nach und eine Stunde vor dem Block liegt, und
die Unterschrift ebenso nah an der Bezugszeit. Ein böswilliger Leiter könnte damit bis zu eine Stunde zurückdatieren
(wie bei allen Aufträgen mit Nachweis).

Einführung **schlafend bis Stichtag** (wie `unternehmenVerzeichnisAbUnix`); vor dem Stichtag müssen alle Knoten
ausgerollt sein. Vor dem Merge eigene Sicherheitsprüfung des Diffs (Konsens, Unterschriften).

## 6. Bauplan

- `x/humanity/keeper/mitbestimmung.go`: Arten `frage_stellen`, `frage_unterstuetzen`, `stimme` mit Nachweis
  (Muster: `unternehmen_verzeichnis.go`), Whitelist in `block.go`, Annahme in `annahme_typ.go`.
- Tabellen `fragen`, `stimmen` (eine Zeile je Mensch und Frage), Zähler; im StateRoot und im Snapshot.
- API `GET /api/fragen`, `GET /api/frage`.
- App: Seite „Mitbestimmen“ (Fragen, Unterstützen, Abstimmen, Hinweis „öffentlich“), 12 Sprachen.

## 7. Entscheidungen

Vom Betreiber am 29./30.11.2026 mit „Weiter“ angenommen:
1. **Öffentliche Stimmen in Stufe 1**, mit deutlichem Hinweis (die unterschriebene Nachricht sagt „oeffentlich“).
2. **Jeder Mensch darf Fragen stellen**; Schwelle max(10, 2 %), bei weniger als 10 Menschen alle.
3. **Im StateRoot**, nur wenn das Register nicht leer ist (sonst bleibt jede Wurzel byte-gleich).
4. **Ohne „vor Beginn registriert“**: der Knoten führt keine Registrierungszeit im Zustand. Für die bindende Stufe 2
   muss sie in den Konsenszustand (eigener Schritt).

Vor dem Freischalten: alle Knoten ausgerollt, eigene Sicherheitsprüfung des Diffs, App-Seite.
