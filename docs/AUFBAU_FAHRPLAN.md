# Fahrplan: Was auf Aequitas aufbaut

> **Seit dem 12.12.2026 steht alles Offene in `docs/OFFEN.md`** (die eine Liste für alle vier
> Repos). Diese Datei bleibt als Quelle (Themenpapier, die Punkte 2 bis 16 ruhen); was aus ihr
> offen ist, steht dort: Abschnitt 8 (geparkt).

Stand 29.11.2026. Auftrag des Betreibers: „Alles umsetzen“ (Ideenliste vom 29.11.). Reihenfolge nach Abhängigkeit,
Nutzen und Risiko. Jeder Punkt ist ein eigener PR; Änderungen an Konsens, Kontoständen, Unterschriften oder
Netzwerk-Eingängen bekommen vor dem Merge eine eigene Sicherheitsprüfung (AGENTS.md).

**Grundsätze, die für jeden Punkt gelten:**
- Kein Konto geht jemals ins Minus; durch nichts hier entsteht neues Geld (Betreiber, 29.11.2026).
- Geld von Menschen für Menschen; alles, was jemand zahlt, geht zu 100 % ins Grundeinkommen.
- Dezentral, ohne Staat oder Ausweis als Anker.
- Alles mit „ein Mensch = eine Stimme / ein Los / ein Konto“ ist nur so stark wie der Personennachweis
  (Pfeiler 1, Iris im Bau).

## Reihenfolge

| # | Was | Ort | Kette? | Voraussetzung | Stand |
|---|---|---|---|---|---|
| 1 | **Betrag anfordern auf dem Menschenkonto** (Kasse für den Pilotladen) | App | nein, nutzt die normale Überweisung | – | **erledigt** (App `2982592`) |
| 2 | **Mitbestimmung Stufe 1: Meinungsbild** – Abstimmung auf der Kette, eine Stimme je Mensch, noch nicht bindend | Kette + App | ja | – | **Kette gebaut und geprüft (3 Befunde behoben), App-Seite gebaut** – schlafend; offen: PR/Merge, Ausrollen, Stichtag, App-Release |
| 3 | **„Mit Aequitas anmelden“ v1** – Seite schickt Aufgabe, App unterschreibt, Seite prüft „ist Mensch“ (`api_credential.go`). v1 zeigt der Seite die Adresse (ehrlich benennen) | App + kleine Bibliothek für Seiten (`sdk/anmelden`) | nein | – | **gebaut** (01.12.): SIWE, App-Seite, Bibliothek mit Tests |
| 4 | „Mit Aequitas anmelden“ v2 – je Seite ein eigenes Pseudonym, nicht verknüpfbar (Nullifier wie Semaphore) | ZK-Schaltkreis | nein | 3 | offen |
| 5 | Mitbestimmung Stufe 2 – bindend für Zahlen in festen Spannen, Grundsätze nur mit großer Mehrheit | Kette | ja | 2, Iris | offen |
| 6 | Faire Verlosung – ein Los je Mensch; Zufall per Commit-Reveal mehrerer Validatoren (kein einzelner Erzeuger darf ihn steuern) | Kette + App | ja | 2 (gleiche Bausteine) | offen |
| 7 | Gemeinschaftstöpfe mit quadratischer Förderung | Kette | ja, **neue Kontoart** (Topf > 250 AEQ) – Grundsatzfrage Vermögensgrenze/Umlauf | 2, Abstimmung | offen |
| 8 | Nachweise (Mitgliedschaft, Abschluss, Ehrenamt), an einen Menschen gebunden, nicht übertragbar | Knoten-API + App | evtl. | 3 | offen |
| 9 | Digitale Vorsorge vervollständigen (Vormund, Lebenszeichen) | Kette + App | teilweise gebaut | – | prüfen, was fehlt |
| 10 | Offline-Bargeld Stufe 2 ff. | siehe `OFFLINE_BARGELD.md` | ja | eigener Plan | Stufe 1 schlafend |
| 11 | Zahlungsziel (Kredit Stufe 1) | Kette + App | ja | Pilotstadt, Kanzlei | Entwurf `KREDIT_STUFE1_ZAHLUNGSZIEL.md` |
| 12 | Darlehen zwischen Menschen (Kredit Stufe 2) | Kette | ja | Iris, Kanzlei | Konzept |
| 13 | Abgleich gegen Doppel-Identitäten für Behörden | `forschung/iris-station/abgleich.py` → Dienst | nein | Iris-Brille, 16 Bit/GPU, Netz | Prototyp |
| 14 | Treuhand für Kleinanzeigen | Kette | ja | **Kanzlei** (Zahlungsdienst?) | nur Idee |
| 15 | Spargemeinschaft (reihum) | Kette | ja | **Kanzlei** (Einlagen?) | nur Idee |
| 16 | Finanzierung: „Mensch-Nachweis“ als bezahlter Dienst für Plattformen, Erlös ins Grundeinkommen | Betrieb | – | 3/4, Nebentätigkeit klären | Idee |

## Bewusst nicht

- Gegenseitiger Kredit, Überziehung, jede Form von Minus-Guthaben.
- Pools, in die viele einzahlen und aus denen verliehen wird (Banklizenz, Versteck vor Haltegebühr).
- Handelbare Forderungen (Factoring).
- Abstimmung nach Guthaben.
