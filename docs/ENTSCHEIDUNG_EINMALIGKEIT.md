# Einmaligkeit: Entscheidungsdokument (eine Seite)

**Stand 28.11.2026.** Fester Bezugspunkt, damit wir nicht wieder von vorn anfangen. Herleitung und Quellen:
`forschung/einmaligkeit/BERICHT_2026-11-28.md`. Zahlen: `forschung/einmaligkeit/simulation.py`.

## Grundsatz (Betreiber, unverrückbar)

**Geld von einem Menschen für Menschen.** Einmaligkeit ist **dezentral** und **ohne Staat** zu lösen. Ausweis, Pass
oder EU-Wallet sind kein Anker.

## Was entschieden und gelöst ist

| Teilproblem | Lösung | Zahl (Simulation, Gruppe 6, 4 Treffen im Jahr) |
|---|---|---|
| **Zwei Registrierungen gleichzeitig**, oder ein vermietetes Konto ohne den Menschen | jährlicher Lebensnachweis als **Treffen zur selben Stunde**, Gruppen per **drand** gelost, verschiedene Orte | übersteht ein Jahr nur, wenn jede Gruppe lügt: bei 10 % Unehrlichen 1 zu 10²⁰, bei 30 % 1 zu 3·10¹⁰ |
| **Anonymität auf der Kette** | Semaphore v4: Jahresgruppe, Tages-Nullifier fürs Grundeinkommen | Stand der Technik, MIT, geprüft |
| **Ehrliche werden nicht ausgeschlossen** | aufsuchende Variante: Eine geloste Gruppe kommt zu dem, der nicht kommen kann | Bei 10 % Verhinderten und 10 % nicht Erreichbaren fallen 1 % ins Prüfverfahren, nicht raus |

## Was ehrlich offen bleibt

**Neuanfang nach Austritt.** Ohne gespeicherte Biometrie verhindern ihn nur das **Gedächtnis** (Bürgen, die dich kennen,
und Menschen, die dich in Treffen gesehen haben) und die **Kosten** (Pfand der Bürgen, Zeit). Eine Staffel des
Startbetrags verlangsamt ihn nur.

Simulation: Anteil der Versuche, die einen Neuanfang nach einem Jahr unentdeckt geschafft haben.
- Bürgen sind schwer zu finden (10 % unehrlich, 10 % Fremde lassen sich täuschen): **0,4 %** im Los-Pool von 100,
  **1,8 %** bei 300, **3,5 %** bei 10.000.
- Bürgen sind leicht zu finden (30 % / 30 %), Pool 300: **13,5 %** nach 4 Treffen, **1,6 %** nach 16 Treffen.

Folgerung: Kleine Los-Pools (Ortsgruppen ~100–300) und **strenge Bürgen** (Pfand, begrenzte Zahl, Verlust bei Betrug)
sind die wirksamsten Hebel. Gewinn eines gelungenen Neuanfangs: höchstens ein weiterer Startbetrag.

**Gekaufte Konten**: Die Pflicht, jährlich selbst zu erscheinen, und die Rückholbarkeit (der echte Mensch holt sein
Konto auf einen neuen Schlüssel zurück) machen Sammelkäufe teuer. Freiwilliges Weitergeben des eigenen Einkommens
verhindert kein System.

## Entscheidungen des Betreibers (offen)

| # | Frage | Empfehlung |
|---|---|---|
| E1 | Fundament **Treffen + Bürgen + Pfand + Semaphore** bauen und mit den ersten 12–21 Menschen pilotieren? | **Ja.** Es ist für jeden späteren Weg nötig. |
| E2 | Heutige **Gesichtsprüfung**? | Vorerst als freiwilliger Zusatz, mit Injektionsschutz. Die Marke nach Widerruf rechtlich klären lassen; hält sie nicht, entfällt sie. |
| E3 | **Iris** (NIR-Gerät beim Treffen, MPC bei ≥ 3 Betreibern)? | Erst nach dem Pilot und bei Rechtsklarheit (VG Ansbach, AI Act ab 02.12.2027). |
| E4 | **Restrisiko Neuanfang** (wenige Prozent je Versuch, höchstens ein Startbetrag) akzeptieren? | Ja, mit Ortsgruppen und strengen Bürgen. |

**Stand 28.11.2026 (später):** Der Betreiber lehnt **E1, E2 und E4** ab („Bin kein Fan von e1, e2 und e4“). Richtung
ist **E3, Iris**, mit einer **Eigenbau-Station** (Raspberry Pi 5, Camera Module 3 NoIR Wide, 850-nm-LEDs, TPM, in einer
umgebauten Handy-VR-Brille). Bauanleitung: `forschung/iris-station/BAUANLEITUNG.md`. Erst messen (Bildqualität,
Lebendtest, Fehlerraten), dann über Kettenregeln reden. Offen: Iris-Marke nach Austritt unbefristet oder befristet;
Registrierungen bis dahin pausieren oder Gesichtsprüfung weiterlaufen lassen.

## Plan, nur nach E1 (überholt, siehe oben)

1. Entwurf der Kettenregeln (Gruppen per drand, Treffen-Bestätigungen, Bürgen-Pfand, Anfechtung durch gleichzeitiges
   Erscheinen), alles **schlafend** hinter einem Stichtag, mit Missbrauchstests und eigener Sicherheitsprüfung.
2. App: Treffen-Ansicht, gegenseitige Bestätigung per QR mit dem drand-Code der Stunde, Bürgschaft mit Pfand.
3. Pilot mit 12–21 Menschen. Gemessen werden Erscheinen, Dauer, Wiedererkennen und Fehlalarme.
4. Erst danach E2 und E3 neu bewerten.

**Nicht wieder aufmachen:** Grundsatz, die drei Teilprobleme, die Erkenntnis, dass eine Staffel den Neuanfang nicht
verhindert, und dass Funk (Bluetooth/UWB) keine Nähe beweist.
