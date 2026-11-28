# Datenschutz-Folgenabschätzung (Entwurf) – Messung mit der Iris-Station

> **Entwurf, keine Rechtsberatung.** Gilt nur für die **Forschungsmessung** mit Testpersonen
> (`MESSPROTOKOLL.md`), nicht für einen späteren Echtbetrieb. Vor Beginn von einer fachkundigen Stelle prüfen lassen.
> Felder in [eckigen Klammern] ausfüllen. Stand 29.11.2026.

## 1. Warum eine DSFA

Iris-Merkmale sind biometrische Daten zur eindeutigen Identifizierung (Art. 9 Abs. 1 DSGVO). Ihre Verarbeitung ist
nach Art. 35 Abs. 1 und 3 lit. b DSGVO in der Regel DSFA-pflichtig, auch bei Einwilligung und auch bei kleiner Zahl.

## 2. Beschreibung der Verarbeitung

| | |
|---|---|
| Verantwortlich | [Name/Verein, Anschrift] |
| Zweck | Messen, ob eine selbst gebaute Iris-Station dasselbe Auge wiedererkennt, verschiedene Augen trennt und Fälschungen abweist (Fehlerraten, Lebendtest) |
| Betroffene | [bis zu 40] volljährige Testpersonen, die schriftlich eingewilligt haben |
| Daten | Iris-Merkmal (Bitmuster, kein Bild) je Aufnahme unter Pseudonym; Messwerte (Schärfe, Pupillenreaktion); Einwilligungsblatt (Name ↔ Pseudonym) getrennt, auf Papier |
| Nicht gespeichert | Augenbilder (nur Sekunden im Arbeitsspeicher, danach überschrieben); keine Gesichtsbilder |
| Ort | nur auf der Station bzw. einem verschlüsselten Datenträger der verantwortlichen Stelle; keine Cloud, keine Weitergabe |
| Dauer | bis zur Auswertung, höchstens [3 Monate] nach der letzten Aufnahme |
| Rechtsgrundlage | ausdrückliche Einwilligung, Art. 9 Abs. 2 lit. a i. V. m. Art. 6 Abs. 1 lit. a DSGVO |
| Empfänger | keine; veröffentlicht werden nur zusammengefasste Zahlen |

## 3. Notwendigkeit und Verhältnismäßigkeit

- Der Zweck (Fehlerraten der Station) lässt sich ohne biometrische Merkmale nicht messen.
- **Datensparsam:** keine Bilder, nur Merkmale; Pseudonym statt Name; kürzeste Frist; so wenig Personen wie für
  belastbare Zahlen nötig.
- **Freiwilligkeit:** Die Teilnahme ist ohne jeden Nachteil ablehnbar; niemand ist von der Verantwortlichen abhängig
  (keine Beschäftigten, keine Schüler, keine Leistungsbezieher in Abhängigkeit). Widerruf jederzeit, formlos.

## 4. Risiken für die Betroffenen

| Risiko | Eintritt | Schwere | Bemerkung |
|---|---|---|---|
| Merkmal gelangt an Dritte (Diebstahl, Verlust des Datenträgers) | gering | hoch | Iris ist lebenslang, nicht änderbar |
| Wiedererkennung einer Person in anderen Systemen mit ihrem Merkmal | gering | hoch | nur, wenn Merkmal **und** Zuordnung zum Namen bekannt werden |
| Zuordnung Pseudonym ↔ Name wird bekannt | gering | mittel | Papierblatt getrennt aufbewahren |
| Nutzung über den Zweck hinaus (z. B. später Registrierung) | gering | hoch | ausgeschlossen, Daten werden gelöscht |
| Gesundheitliche Schäden durch Licht | sehr gering | mittel | IR unter 1/5 des Grenzwerts für Dauerbelichtung (BAUANLEITUNG Abschnitt 9) |
| Druck zur Teilnahme | gering | mittel | nur Freiwillige ohne Abhängigkeit |

## 5. Maßnahmen

**Technisch**
- Bilder verlassen nie den Arbeitsspeicher (Software: `station/ablauf.py`); Messordner mit Rechten 700/600.
- Messdaten nur auf **verschlüsseltem Datenträger** (z. B. LUKS auf der SD-Karte oder verschlüsselter USB-Stick).
- Station ohne Netzzugang während der Messung (WLAN aus), kein Fernzugriff außer SSH mit Schlüssel.
- IR-Strom durch feste Widerstände begrenzt, vor dem ersten Einsatz gemessen; LED-Notaus in der Software.

**Organisatorisch**
- Einwilligung schriftlich (`EINWILLIGUNG_TESTPERSON.md`), eine Ausfertigung bei der Testperson.
- Zuordnungsblatt Name ↔ Pseudonym getrennt und verschlossen.
- Löschung mit Datum dokumentieren (`rm -rf` des Messordners, danach Datenträger überschreiben).
- Widerruf: Merkmale der Person sofort löschen (Dateien `<pseudonym>_*.npz`), Löschung bestätigen.
- Nur [Name der messenden Person] hat Zugriff.

## 6. KI-Verordnung (Hinweis)

Die KI-Verordnung gilt laut Art. 2 Abs. 6 nicht für KI-Systeme, die eigens für den alleinigen Zweck der
wissenschaftlichen Forschung und Entwicklung entwickelt und in Betrieb genommen werden. Die Messung fällt
**vermutlich** darunter. Ein späterer Echtbetrieb oder ein Test unter Realbedingungen mit Bezug zum Markt fällt nicht
mehr darunter (Art. 2 Abs. 8, Art. 60) – **rechtlich prüfen lassen**.

## 7. Ergebnis (vorläufig)

Mit den Maßnahmen oben ist das Restrisiko für eine kleine, freiwillige, befristete Forschungsmessung ohne gespeicherte
Bilder **gering**. Eine Konsultation der Aufsichtsbehörde (Art. 36) ist nach diesem Entwurf **nicht** erforderlich –
das bestätigt die fachkundige Prüfung.

Geprüft von: ______________________  Datum: ____________
