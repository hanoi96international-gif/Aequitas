# Notfallplan (Entwurf)

Stand 03.12.2026. Entwurf zu Befund H4 und Empfehlung 8 aus
`docs/ANALYSE_UEBERBLICK_2026-12-02.md`, Betreiberliste A6.

**Dieses Repo ist öffentlich.** Hier stehen deshalb keine Namen, Orte,
Schlüssel, Passwörter oder Wiederherstellungscodes. Jede Lücke „(festlegen)“
füllst du außerhalb des Repos: auf Papier oder in einem verschlüsselten
Dokument, das die Vertrauensperson bekommt.

## 1. Wann dieser Plan gilt

- Du bist länger als (festlegen) Tage nicht erreichbar.
- Ein Schlüssel oder ein Konto ist verloren oder in fremder Hand.
- Ein Server ist dauerhaft weg.

## 2. Stand heute (warum der Plan nötig ist)

- Alle vier Repos, alle Secrets und jede Freigabe hängen an **einem**
  GitHub-Konto. Die Organisation mit zwei Inhabern fehlt noch
  (Betreiberliste A5, `docs/GITHUB_ORGANISATION.md`).
- Es gibt einen Validator (C1), einen Vergleichsdienst und einen Coordinator
  im Einzelbetrieb. Fällt C1 aus, steht die Kette.
- Der private Schlüssel der Biometrie-Sicherung liegt nur offline bei dir
  (`docs/BIOMETRIE_SICHERUNG.md`). Ohne ihn lässt sich keine Sicherung
  zurückspielen.
- Der Wachhund auf C1 meldet per Telegram an dich. Fällt C1 ganz aus, meldet
  er nichts. Die Wache auf GitHub läuft nur wenige Male am Tag
  (Betreiberliste B1).

## 3. Was die Vertrauensperson braucht

Hier steht nur, **was** hinterlegt sein muss, nicht der Inhalt und nicht der
Ort.

| Zugang | Wofür | Hinterlegt |
|---|---|---|
| GitHub: Wiederherstellungscodes der Zwei-Faktor-Anmeldung, nach A5 ein zweiter Inhaber der Organisation | Repos, Secrets, Freigaben der Umgebung `produktion` | (festlegen) |
| Konto beim Server-Anbieter | Server neu starten, Rechnung, Kündigung | (festlegen) |
| SSH-Zugang zu C1 | Logs, Neustart, Sicherungen | (festlegen) |
| Konto für Domain und DNS (`aequitas.digital`) | Erreichbarkeit, Hinweis an Nutzer | (festlegen) |
| Privater Schlüssel der Biometrie-Sicherung | Zurückspielen der Sicherung | (festlegen), versiegelt |
| Signierschlüssel des Validators | Nur zum Weiterbetrieb der Kette, nie zum Anhalten nötig | (festlegen), versiegelt |
| E-Mail-Konto, an das GitHub und die Wache melden | Alarme sehen | (festlegen) |

## 4. Ablauf

1. **Feststellen, was ausgefallen ist:** du oder die Technik. Die Kette läuft
   ohne Eingriff weiter, solange C1 läuft. Nichts überstürzen.
2. **Nutzer informieren:** Wo und wie (festlegen). Der Hinweis sagt ehrlich,
   was geht und was nicht, zum Beispiel ob Registrierungen möglich sind.
3. **Entscheiden: weiterbetreiben oder geordnet anhalten.** Weiterbetreiben nur
   mit einer technisch fähigen Person, die die Regeln in `AGENTS.md` kennt.
   Anhalten heißt: keine neuen Registrierungen, die Kette lesbar lassen, so
   lange es geht, Sicherungen ziehen.
4. **Biometrische Daten:** Sie dürfen nur so verarbeitet werden, wie es die
   Einwilligung erlaubt. Wer im Notfall Zugriff bekommt, braucht eine
   rechtliche Grundlage (Betreiberliste C2, C5, C6). Im Zweifel nicht
   weitergeben, sondern nach der Löschregel löschen.
5. **Konten sichern:** Schlüssel, die in fremder Hand sein könnten, sofort
   tauschen (`docs/SERVER_FREIGABE.md`, Abschnitt „Root-Schlüssel tauschen“).

## 5. Was du jetzt tun musst

- Eine Vertrauensperson bestimmen und ihr diesen Plan geben (festlegen).
- Die Zugänge aus Abschnitt 3 versiegelt hinterlegen und den Ort der
  Vertrauensperson nennen, nicht hier.
- A5 umsetzen: Organisation mit zweitem Inhaber und Pflicht-2FA.
- Den Plan einmal im Jahr und nach jedem Schlüsseltausch prüfen. Das Datum der
  letzten Prüfung steht in der Betreiberliste bei A6.
