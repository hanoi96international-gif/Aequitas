# Anleitung für den Betreiber: Schritt für Schritt

Stand 23.12.2026. Hier steht zu jedem Punkt, den nur du erledigen kannst, **wie** es geht.
**Ob** ein Punkt offen ist, steht nur in `docs/OFFEN.md`, Abschnitt 4, unter derselben Nummer.
Ist ein Punkt erledigt, fliegt sein Abschnitt hier raus.

Menüs bei GitHub, Google und anderen ändern sich. Findest du einen Knopf nicht, schick mir einen
Screenshot, auf dem **keine** Schlüssel und Passwörter zu sehen sind.

## Vorweg

**Das kommt nie in den Chat, in ein Issue oder in eine Datei im Repo:** Passwörter, private
Schlüssel, Wörterlisten, Tokens, Wiederherstellungscodes. Ich brauche sie für keinen Punkt.

**Wenn du etwas erledigt hast**, schreib mir nur die Nummer, zum Beispiel „A14 erledigt“. Ich
prüfe nach, was sich von hier aus prüfen lässt, und trage es mit Datum ein.

### So startest du einen Lauf

1. Den Link im jeweiligen Punkt öffnen, im Browser und angemeldet bei GitHub.
2. Rechts auf **Run workflow** tippen. Bei „Use workflow from“ bleibt `main` stehen.
3. Felder ausfüllen, falls welche da sind. Dann der grüne Knopf **Run workflow**.
4. Die Seite nach ein paar Sekunden neu laden. Oben steht der neue Lauf.

### So gibst du einen Lauf frei

Läufe, die auf den Server zugreifen, warten auf dich (gelbes Zeichen, „Waiting“).

1. Den Lauf antippen. Oben steht „… is waiting for your review“.
2. **Review deployments** antippen, das Kästchen vor `produktion` anhaken.
3. **Approve and deploy** antippen.
4. Warten, bis das Zeichen grün ist. Ist es rot, schick mir den Link zum Lauf.

Gib nur frei, was du selbst gestartet hast oder was ich dir mit Link angekündigt habe.

## Womit du anfängst

Ein Vorschlag, was sich für dich zuerst lohnt. Was offen ist und in welcher Reihe die Sitzungen
arbeiten, steht nur in `docs/OFFEN.md`.

| Reihe | Punkte | Dauer etwa | Warum jetzt |
|---|---|---|---|
| 1 | **E7**: neuen Termin nennen | 5 min | Der 23.12. geht nicht, der neue Server fehlt noch |
| 2 | **E28** freigeben, dann **A8, A9, A10, A16**: ein Lauf | 10 min | E28 wartet nur auf dich; der zweite Lauf prüft vier Punkte |
| 3 | **A14, A13, B3**: Schalter bei GitHub | 15 min | Kostenlos, schützt sofort |
| 4 | **B1, A4, A3, A7**: nachsehen | 15 min | Vermutlich schon ganz oder fast erledigt |
| 5 | **C1, C2**: Impressum und Datenschutz | 20 min | Die Website ist öffentlich, die Seiten fehlen |
| 6 | **A15, dann A11**: Sicherung | 60 min, am PC | Erst der neue Schlüssel, dann einmal zurückspielen |
| 7 | **E6** und **F1** | je 30 min | Kostenlos; an F1 hängen F2 (Weg C), F8 und F9 |
| 8 | **C3, C4, C6**: Kanzlei anschreiben; **D1, D2, D3**: Prüfung | je 30 min für die erste Mail | Antworten dauern Wochen |
| 9 | **E5, A5, A6** (nach A15), **E3, F13**; für **F2** Interessierte sammeln | nach und nach | |

**Noch nicht dran**, weil etwas anderes vorher kommt: A2 (nach A5), A12 (vor echten
Biometriedaten), B2 (baue zuerst ich), C5 und E1 (nach D1), E2 (nach der Antwort der Kanzlei),
E4 (Messdaten fehlen), E10 (vor E1), F2 mit Registrierung (nach der Antwort der Kanzlei), F5 (neue
Registrierung nötig), F8 und F9 (nach F1), F10 (wenn ich mich melde).
F3, F4 und F6 sind geparkt. Dort musst du nichts tun.

---

## A. Zugang und Schlüssel

### A2 – `main` in den privaten Repos schützen

**Wozu:** In `aequitas-biometric-beta` und `aequitas-proof-server` hält GitHub heute niemanden
davon ab, ungeprüften Code auf `main` zu bringen. Der Schutz dafür kostet bei privaten Repos Geld.

**Welcher Plan:** Mach zuerst A5. Dann nimmst du für die Organisation den Plan **Team** (etwa
4 US-Dollar je Person und Monat, bei zwei Inhabern also etwa 8; sieh dir den Preis vor dem Kauf an).
Bleibst du beim persönlichen Konto, ist es **Pro** (etwa 4 US-Dollar im Monat). Pro hilft einer
Organisation nicht.

1. Organisation: **Settings → Billing and licensing**, dort den Plan auf Team ändern. Persönlich:
   oben rechts dein Bild → **Settings → Billing and licensing** → Pro.
2. Schreib mir „A2 Plan ist da“. Ich lege für beide Repos eine Datei mit den Regeln an.
3. Je Repo: **Settings → Rules → Rulesets → New ruleset → Import a ruleset**, die Datei wählen,
   **Create**.

**Fertig, wenn** unter Rulesets in beiden Repos eine Regel mit „Active“ steht.

### A3 – Wer darf auf den Server: einmal nachsehen

**Wozu:** Nur Läufe, die du freigibst, sollen an die Server-Schlüssel kommen. Laut
`docs/BETA_BEREITSCHAFT.md` ist das seit dem 29.10. eingerichtet. Ansehen kannst es nur du.

1. [Aequitas → Settings → Environments](https://github.com/hanoi96international-gif/Aequitas/settings/environments)
   → **produktion**:
   - „Required reviewers“ ist angehakt, und du stehst darin.
   - „Prevent self-review“ ist **nicht** angehakt.
   - „Deployment branches and tags“ zeigt nur `main`.
   - Unter „Environment secrets“ stehen `CONTABO_SSH_KEY`, `SERVICE_AUTH_TOKEN`,
     `TELEGRAM_BOT_TOKEN` und `TELEGRAM_CHAT_ID`.
2. Umgebung **sicherung**: keine Prüfer, nur `main`, ein Secret `SICHERUNG_SSH_KEY`.
3. [Settings → Secrets and variables → Actions](https://github.com/hanoi96international-gif/Aequitas/settings/secrets/actions),
   Abschnitt **Repository secrets**: Dort darf **keiner** der Namen von oben stehen, auch nicht
   `CONTABO2_SSH_KEY` und nicht `Railway`. Steht einer da: Prüf zuerst, dass er in der Umgebung
   vorhanden ist, dann lösche ihn hier mit dem Papierkorb.
4. In [Aequitas-App → Settings → Environments](https://github.com/hanoi96international-gif/Aequitas-App/settings/environments)
   → **app-signatur**: du als „Required reviewer“, nur der Zweig `aequitas-app`. Dort liegen auch
   die vier Secrets, die mit `ANDROID_KEY` beginnen.
5. In den beiden privaten Repos unter „Secrets and variables → Actions“: kein `CONTABO_SSH_KEY`.

**Sag mir:** „A3 passt“ oder welcher Name wo zu viel ist (nur der Name).

### A4 – Alten Railway-Zugang schließen

Das Secret `Railway` ist laut `docs/BETA_BEREITSCHAFT.md` gelöscht, und kein Workflow benutzt es
mehr. Übrig ist der Token bei Railway selbst.

1. Bei [railway.com](https://railway.com) anmelden.
2. Dein Bild → **Account Settings → Tokens**. Jeden Token löschen.
3. In jedem alten Projekt: **Settings → Tokens**, auch dort alles löschen.
4. Läuft dort nichts mehr, kannst du die Projekte oder das ganze Konto löschen. **Vorher** nachsehen,
   ob noch eine Datenbank mit Gesichtsdaten daran hängt. Die muss mit weg.

**Fertig, wenn** die Token-Listen leer sind.

### A5 – Organisation mit zwei Inhabern

**Wozu:** Heute hängt alles an deinem einen Konto. Ist es weg oder gestohlen, ist alles weg.

**Jetzt gefahrlos möglich:**

1. [github.com/organizations/plan](https://github.com/organizations/plan) → **Free**. Als Namen den
   der künftigen Rechtsform, zum Beispiel `aequitas-digital`.
2. In der Organisation: **Settings → Authentication security** → „Require two-factor
   authentication“ anhaken. Du selbst hast Passkey und Authenticator-App schon.
3. **People → Invite member**: eine Person, der du die ganze Kette anvertraust. Rolle **Owner**.
   Sie richtet vorher ihre Zwei-Faktor-Anmeldung ein, mit App oder Passkey, nicht mit SMS.

**Die Repos noch nicht übertragen.** Das unterbricht Deploys und Images. Nenn mir einen Tag, an dem
kein Umzug und kein Deploy ansteht; wir machen es dann zusammen nach
`docs/GITHUB_ORGANISATION.md`, Schritte 4 und 5.

**Sag mir:** den Namen der Organisation und den Tag. Nicht den Namen der zweiten Person.

### A6 – Notfallplan ausfüllen

**Wozu:** Damit jemand weiterweiß, wenn du ausfällst. Nichts davon kommt ins Repo. Mach zuerst A15,
denn von dort kommen zwei Teile des Umschlags.

1. `docs/NOTFALLPLAN.md` öffnen und ausdrucken.
2. Von Hand eintragen, wo „(festlegen)“ steht: nach wie vielen Tagen der Plan gilt (Vorschlag: 7),
   wer die Vertrauensperson ist und wo die Umschläge liegen.
3. In einen verschlossenen Umschlag kommen:
   - die Wiederherstellungscodes von GitHub (**Settings → Password and authentication → Recovery
     codes**),
   - Anmeldung bei netcup und beim Anbieter der Domain,
   - Zugang zum E-Mail-Konto, an das die Warnungen gehen,
   - ein USB-Stick mit drei Dateien: dem neuen privaten Schlüssel der Biometrie-Sicherung (A15,
     Schritt 2), dem Archiv mit den Schlüsseln der Dienste (A15, Schritt 6; darin ist auch der
     Schlüssel, mit dem der Knoten Blöcke unterschreibt) und dem privaten SSH-Schlüssel, mit dem du
     auf den Server C1 kommst.
4. **Wer diesen Stick hat, kann alles.** Den Umschlag deshalb versiegeln und an einen sicheren Ort
   legen, zum Beispiel ein Bankschließfach. Der Vertrauensperson nur den Ort und den ausgedruckten
   Plan geben.
5. Nach jedem Schlüsseltausch und nach dem Umzug (E7) den Stick erneuern.

**Sag mir:** „A6 erledigt“ und das Datum. Sonst nichts.

### A7 – Ist der Schlüssel des Knotens deine persönliche Wallet?

**Wozu:** Wird der Server geknackt, soll dein eigenes Geld nicht mit weg sein.

1. <https://aequitas.digital/api/status> öffnen und `validator_address` suchen
   (`0x3066…42dc`).
2. In der App die Adresse deiner Wallet ansehen.
3. Vergleichen.

**Sag mir:** „A7 verschieden“, dann ist der Punkt erledigt. Oder „A7 gleich“. Dann bereite ich den
Wechsel als Lauf vor, den du nur freigibst. Er kommt nicht in dieselbe Woche wie E7, denn er
ändert, wer die Blöcke unterschreibt. Bis dahin liegt auf dieser Wallet besser nicht viel.

### A8, A9, A10, A16 – Vier Prüfpunkte mit einem Lauf

**Was geprüft wird:** wie IPv6 am Server ankommt (A8), ob alte unsichere Schlüssel in den Registern
stehen (A9), ob zwei Einstellungen gesetzt sind (A10) und die Reste aus A16: ob die heutigen
Schlüssel der Dienste unter deiner Betreiber-Wallet eingetragen sind und welche Schalter gesetzt sind.
Der Lauf ändert nichts. Das Protokoll ist öffentlich, zeigt aber keine Schlüssel und keine Adressen
aus diesen Prüfungen.

1. [Lage C1](https://github.com/hanoi96international-gif/Aequitas/actions/workflows/lage-c1.yml)
   → **Run workflow** → freigeben (siehe oben).
2. Warten, bis er grün ist (etwa eine Minute).

**Sag mir:** „Lage C1 gelaufen“. Ich lese das Protokoll und trage je Punkt das Ergebnis ein. Steht irgendwo
„NICHT LESBAR“ oder fehlt eine Eintragung, bleibt der Punkt offen, und ich sage dir, was zu tun ist. Zu
A8 zeigt schon ein Lauf vom 01.11., dass die Ports auch über IPv6 offen waren. Die Abhilfe baue ich.

### A11 – Zurückspielen der Biometrie-Sicherung üben

Mach zuerst A15, dann übst du gleich mit dem neuen Schlüssel.

**Du brauchst:** einen PC mit [Docker Desktop](https://www.docker.com/products/docker-desktop/), das
Programm `age` (kommt bei A15), deinen privaten Schlüssel. Nicht auf dem Server machen. Die Befehle
sind für **Windows PowerShell**; für Mac und Linux stehen sie in `docs/BIOMETRIE_SICHERUNG.md`.

1. [Biometrie-Sicherung](https://github.com/hanoi96international-gif/Aequitas/actions/workflows/backup-biometrie-verschluesselt.yml)
   öffnen, den obersten grünen Lauf antippen. Unten bei **Artifacts** `biometrie-c1-…`
   herunterladen und entpacken. In der Zusammenfassung steht `age_sha256`.
2. PowerShell in dem Ordner öffnen, in dem `bio-c1.tar.age` liegt. Prüfsumme vergleichen, sie muss
   gleich der im Lauf sein. PowerShell zeigt sie in Großbuchstaben, der Lauf in kleinen; das macht
   keinen Unterschied:
   ```powershell
   Get-FileHash bio-c1.tar.age -Algorithm SHA256
   ```
3. Entschlüsseln. Setz den Pfad zu deinem Schlüssel ein:
   ```powershell
   mkdir uebung
   age -d -i "D:\mein-schluessel.key" -o bio.tar bio-c1.tar.age
   tar -xf bio.tar -C uebung
   Get-Content uebung\INHALT.txt
   ```
4. Datenbanken in einen Wegwerf-Container einspielen:
   ```powershell
   docker run -d --name bio-uebung -e POSTGRES_HOST_AUTH_METHOD=trust -v "${PWD}\uebung:/in" postgres:16-alpine
   Start-Sleep 10
   docker exec bio-uebung createdb -U postgres kette_bio
   docker exec bio-uebung createdb -U postgres proof
   docker exec bio-uebung pg_restore -U postgres --no-owner --no-acl --exit-on-error -d kette_bio /in/kette-bio.dump
   docker exec bio-uebung pg_restore -U postgres --no-owner --no-acl --exit-on-error -d proof /in/proof.dump
   ```
   Keine Meldung heißt: gut.
5. Zählen und mit `INHALT.txt` vergleichen:
   ```powershell
   docker exec bio-uebung psql -U postgres -d kette_bio -tAc "SELECT count(*) FROM bio_hashes"
   docker exec bio-uebung psql -U postgres -d kette_bio -tAc "SELECT count(*) FROM mpc_shares"
   docker exec bio-uebung psql -U postgres -d proof -tAc "SELECT count(*) FROM bio_hashes"
   ```
6. Die kleinen Datenbanken prüfen. Es müssen **vier** Zeilen kommen, und hinter jeder Datei muss `ok`
   stehen. Kommt keine Zeile, wurde nichts gefunden, und die Prüfung gilt nicht:
   ```powershell
   docker run --rm -v "${PWD}\uebung:/in" python:3.12-alpine python -c "import sqlite3,glob;[print(f, sqlite3.connect(f).execute('PRAGMA integrity_check').fetchone()[0]) for f in sorted(glob.glob('/in/*/*.db'))]"
   ```
7. Alles wieder löschen, auch wenn ein Schritt davor gescheitert ist. Der entschlüsselte Inhalt darf
   nicht liegen bleiben. Das `-v` ist wichtig: Ohne es behält Docker eine Kopie der Datenbanken.
   ```powershell
   docker rm -f -v bio-uebung
   Remove-Item -Recurse -Force uebung, bio.tar
   ```

**Sag mir:** „A11 geübt am …, Zahlen stimmen“ oder die Fehlermeldung. Keine Dateien schicken.
Danach alle drei Monate wiederholen.

### A12 – Festplatte des Servers verschlüsseln

**Wozu:** Wer an die Platte kommt, etwa beim Anbieter, soll die Gesichtsmerkmale nicht lesen können.
Nötig, bevor echte Biometriedaten verarbeitet werden (C3). Am einfachsten geht es bei einem neuen
Server, also zusammen mit E7.

**Der Haken:** Nach jedem Neustart des Servers muss ein Mensch das Passwort in der Konsole
eingeben. Bis dahin steht die Kette.

**Sag mir:** „A12 mit E7“ oder „A12 später“. Bei „mit E7“ schreibe ich dir vor dem Bestellen die
Schritte für die verschlüsselte Installation auf.

### A13 – Muss ein PR auf dem neuesten Stand sein?

**Empfehlung: einschalten.** Zwei Änderungen, die einzeln grün sind, können zusammen rot sein. Mehr
Arbeit hast du dadurch nicht, die Sitzungen warten einfach auf eine neue Prüfung.

1. [Aequitas → Settings → Rules → Rulesets](https://github.com/hanoi96international-gif/Aequitas/settings/rules)
   → **main-schutz**.
2. Bei „Require status checks to pass“ die weiteren Einstellungen aufklappen und **Require branches
   to be up to date before merging** anhaken.
3. Unten **Save changes**.
4. Dasselbe in [Aequitas-App](https://github.com/hanoi96international-gif/Aequitas-App/settings/rules),
   Regel **typecheck-lint-test**.

**Sag mir:** „A13 an“ oder „A13 bleibt aus“.

### A14 – Nur „Squash and merge“ erlauben

**Wozu:** Die anderen beiden Arten könnten ungeprüfte Zwischenstände auf `main` bringen. Am 22.12.
waren in allen vier Repos noch alle drei erlaubt.

1. In jedem Repo **Settings → General**, zum Abschnitt **Pull Requests** scrollen:
   [Aequitas](https://github.com/hanoi96international-gif/Aequitas/settings),
   [Aequitas-App](https://github.com/hanoi96international-gif/Aequitas-App/settings),
   [aequitas-biometric-beta](https://github.com/hanoi96international-gif/aequitas-biometric-beta/settings),
   [aequitas-proof-server](https://github.com/hanoi96international-gif/aequitas-proof-server/settings).
2. **Allow squash merging** an lassen.
3. **Allow merge commits** und **Allow rebase merging** ausschalten. Es speichert von selbst.
4. In Aequitas und Aequitas-App zusätzlich in der Regel aus A13: „Require a pull request before
   merging“ aufklappen, bei **Allowed merge methods** nur **Squash** lassen, **Save changes**.

**Sag mir:** „A14 erledigt“. Das prüfe ich selbst nach.

### A15 – Sicherung der Biometrie quantensicher machen

**Wozu:** Die Sicherungen sind heute mit einem Schlüssel verschlüsselt, den ein späterer
Quantenrechner brechen könnte. Der Lauf, der einen neuen Schlüssel einträgt, lief zuletzt am
05.11., also bevor quantensichere Schlüssel angenommen wurden (14.11.). Der Punkt ist damit
sicher noch offen.

**Du brauchst:** einen eigenen PC, einen Passwortmanager, einen USB-Stick. Nicht auf dem Server.

1. PowerShell öffnen und `age` installieren (Mac: `brew install age`):
   ```powershell
   winget install --id FiloSottile.age
   ```
   PowerShell schließen und neu öffnen. `age --version` muss 1.3 oder höher zeigen.
2. Neuen Schlüssel erzeugen:
   ```powershell
   age-keygen -pq -o aequitas-bio-backup-pq.key
   ```
   **Diese Datei ist geheim.** In den Passwortmanager legen und auf den USB-Stick kopieren.
3. Den **öffentlichen** Teil in die Zwischenablage kopieren (Mac: `| pbcopy` statt
   `| Set-Clipboard`):
   ```powershell
   age-keygen -y aequitas-bio-backup-pq.key | Set-Clipboard
   ```
   Er beginnt mit `age1pq1` und ist eine sehr lange Zeile (1.959 Zeichen). Beginnt das, was du
   einfügen willst, mit `AGE-SECRET-KEY`, hast du den geheimen Teil erwischt: **nicht einfügen.**
4. [Sicherungsschlüssel einrichten](https://github.com/hanoi96international-gif/Aequitas/actions/workflows/sicherung-einrichten.yml)
   → **Run workflow**, bei `bio_empfaenger` einfügen, starten, freigeben.
5. Wenn er grün ist: [Biometrie-Sicherung](https://github.com/hanoi96international-gif/Aequitas/actions/workflows/backup-biometrie-verschluesselt.yml)
   von Hand starten. Sie braucht keine Freigabe und muss grün werden.
6. [Schlüssel sichern](https://github.com/hanoi96international-gif/Aequitas/actions/workflows/schluessel-sichern.yml)
   starten: bei `bestaetigung` genau `SCHLUESSEL SICHERN` eintragen (ohne das bricht der Lauf ab),
   dann freigeben. Das Ergebnis unter **Artifacts** innerhalb von 3 Tagen herunterladen und
   zum neuen Schlüssel legen. Es enthält verschlüsselt die Schlüssel der Dienste. Ohne sie ist die
   Sicherung nicht vollständig nutzbar.
7. Den **alten** Schlüssel noch mindestens 30 Tage behalten. Ältere Sicherungen lassen sich nur mit
   ihm öffnen.

**Sag mir:** „A15 erledigt“.

---

## B. Überwachung

### B1 – Warnung von außen: nachsehen, ob sie richtig eingestellt ist

`docs/BETA_BEREITSCHAFT.md` nennt UptimeRobot seit Anfang November als eingerichtet. Offen ist nur,
ob die richtige Adresse überwacht wird.

1. Bei [uptimerobot.com](https://uptimerobot.com) anmelden.
2. Den Monitor öffnen. Es muss sein:
   - Typ **HTTP(s)**,
   - Adresse genau `https://aequitas.digital/api/wache` (nicht nur die Startseite: diese Seite
     meldet auch Fehler im Inneren, mit dem Code 503),
   - Abstand 5 Minuten,
   - bei den Benachrichtigungen deine E-Mail oder die App auf dem Handy.
3. Eine Testnachricht schicken lassen und nachsehen, ob sie ankommt.
4. Gibt es noch keinen Monitor: **New monitor** mit genau diesen Angaben. Lies kurz die Bedingungen
   des kostenlosen Plans: Er ist eventuell nur für nichtkommerzielle Nutzung gedacht.

**Sag mir:** „B1 steht auf /api/wache, Test kam an“.

### B2 – Alarm bei wiederholten Neustarts

Zuerst bin ich dran: Der Wachhund auf C1 bekommt eine Prüfung, die mehrere Neustarts hintereinander
meldet. Danach startest du einmal
[Wachhund einrichten](https://github.com/hanoi96international-gif/Aequitas/actions/workflows/wachhund-telegram-installieren.yml),
gibst frei und bekommst eine Testnachricht aufs Handy. Ich melde mich, wenn es so weit ist.

### B3 – Warnungen vor bekannten Lücken einschalten

1. In jedem der vier Repos: **Settings → Advanced Security** (links unter „Security“):
   [Aequitas](https://github.com/hanoi96international-gif/Aequitas/settings/security_analysis),
   [Aequitas-App](https://github.com/hanoi96international-gif/Aequitas-App/settings/security_analysis),
   [aequitas-biometric-beta](https://github.com/hanoi96international-gif/aequitas-biometric-beta/settings/security_analysis),
   [aequitas-proof-server](https://github.com/hanoi96international-gif/aequitas-proof-server/settings/security_analysis).
2. Bei **Dependabot alerts** auf **Enable**.
3. Bei **Dependabot security updates** auch **Enable**.

**Sag mir:** „B3 erledigt“. Das prüfe ich selbst nach.

---

## C. Recht und Datenschutz

Das hier ist keine Rechtsberatung. Die Anleitung sagt, wie du die Punkte in Gang bringst.

### C1 und C2 – Impressum, Datenschutzerklärung, Verantwortlicher

**Wozu:** Beide Seiten sind fertig geschrieben, zeigen aber „404“, weil deine Angaben fehlen. Wer
unter `LEGAL_NAME` steht, ist auch der Verantwortliche für den Datenschutz (C2).

**Vorher festlegen:**

- **Wer** ist der Betreiber: du als Person oder eine Firma, falls es sie schon gibt?
- **Welche Anschrift:** Es muss eine sein, unter der dir Post förmlich zugestellt werden kann. Ein
  Postfach reicht nicht. Willst du deine Wohnadresse nicht zeigen, frag die Kanzlei (C6) nach einer
  zulässigen Anschrift, bevor du startest.
- **Welche Behörde:** die Datenschutzbehörde des Bundeslands, in dem du sitzt. Eine Liste hat der
  [BfDI](https://www.bfdi.bund.de); such dort nach „Aufsichtsbehörden der Länder“.

**Deine Angaben werden öffentlich**, auf der Website und auch im Protokoll des Laufs. Schau vor dem
Start genau hin.

1. [Impressum und Datenschutz freischalten](https://github.com/hanoi96international-gif/Aequitas/actions/workflows/rechtstexte-setzen.yml)
   → **Run workflow**.
2. Die Felder ausfüllen:

   | Feld | Was hinein muss |
   |---|---|
   | `LEGAL_NAME` | Vor- und Nachname oder die Firma mit Rechtsform |
   | `LEGAL_STRASSE` | Straße und Hausnummer |
   | `LEGAL_ORT` | Postleitzahl und Ort |
   | `LEGAL_LAND` | Land |
   | `LEGAL_EMAIL` | eine Adresse, die du wirklich liest, auch für Datenschutzanfragen |
   | `LEGAL_VERANTWORTLICH` | die Person, die für den Inhalt der Website steht |
   | `LEGAL_AUFSICHTSBEHOERDE` | der volle Name der Behörde |
   | `LEGAL_OPTIONAL` | leer lassen oder zum Beispiel `LEGAL_TELEFON=+49 30 1234;LEGAL_USTID=DE123456789` |

   Erlaubt sind Buchstaben, Ziffern, Leerzeichen und `. , - / @ + & ( ) : _`. Keine
   Anführungszeichen. Bei einem verbotenen Zeichen bricht der Lauf ab, ohne etwas zu ändern.
3. Starten und freigeben. Der Knoten startet dabei kurz neu.
4. <https://aequitas.digital/impressum> und <https://aequitas.digital/datenschutz> öffnen und beide
   Seiten **selbst ganz lesen**. Ein Tippfehler? Den Lauf mit den richtigen Angaben wiederholen.

**Sag mir:** „C1 online“. Dann ergänze ich den Verantwortlichen in der Einwilligung der App.

### C3, C4, C6 – Kanzlei

**Wozu:** Gesichtsdaten sind besonders geschützt (DSGVO Art. 9). Bevor echte Daten verarbeitet
werden oder Aequitas mit echtem Geld zu tun hat, muss eine Kanzlei zustimmen. Bis dahin bleibt der
Riegel zu, und das ist richtig so.

1. **Suchen:** eine Fachanwältin oder einen Fachanwalt für IT-Recht mit Schwerpunkt Datenschutz und
   Biometrie. Für C6 dazu Erfahrung mit Kryptowerten (MiCA) und Steuern, das können zwei Kanzleien
   sein. Frag bei dreien an.
2. **Mail schicken** (Vorlage, `<…>` ausfüllen):

   > Betreff: Anfrage Datenschutz-Folgenabschätzung, biometrische Prüfung in einer App
   >
   > Guten Tag,
   >
   > ich betreibe das Projekt Aequitas (https://aequitas.digital), eine App mit Blockchain, bei der
   > jeder Mensch genau ein Konto haben soll. Dafür vergleicht ein Dienst Gesichtsmerkmale (Art. 9
   > DSGVO). Heute läuft das nur im Testbetrieb. Vor echten Daten möchte ich es prüfen lassen.
   >
   > Fertig vorbereitet sind: Verzeichnis der Verarbeitung, Entwurf der
   > Datenschutz-Folgenabschätzung, technische Maßnahmen, Betroffenenrechte, Datenschutzerklärung,
   > Einwilligungstext und eine Liste offener Rechtsfragen.
   >
   > Bitte nennen Sie mir: Ihre Erfahrung mit biometrischen Daten, einen Festpreis oder Rahmen für
   > die Prüfung der Folgenabschätzung und die Antworten auf die offenen Fragen, und wann Sie
   > beginnen könnten.
   >
   > Mit freundlichen Grüßen
   > `<Name>`

3. **Nach der Zusage** diese Dateien schicken (privates Repo, also herunterladen und anhängen; keine
   Zugänge vergeben): aus `aequitas-biometric-beta` den ganzen Ordner `docs/dsgvo/` und
   `docs/DATENSCHUTZ_PHASE2.md`, für C6 aus `Aequitas` die Datei `docs/RECHTSFRAGEN_UNTERNEHMEN.md`.
4. **Diese Antworten schriftlich geben lassen:**
   - Ist die Folgenabschätzung (`02_DSFA.md`) ausreichend, auch mit Blick auf den Bescheid des
     BayLDA zu Worldcoin und die Leitlinien 02/2025 des EDPB?
   - Muss die Aufsichtsbehörde vorher gefragt werden (Art. 36)?
   - Darf nach einem Widerruf die Marke bleiben, die eine zweite Registrierung verhindert (Art. 17
     Abs. 3)? Das ist die wichtigste Frage.
   - Reicht der Einwilligungstext? Wie lange darf gespeichert werden?
   - Braucht es eine Datenschutzbeauftragte oder einen Datenschutzbeauftragten (Art. 37)?
5. **Danach entscheidest du** (C3). Bei Ja schreibst du mir: „C3: Freigabe für echte Biometriedaten,
   Prüfung vom `<Datum>`“. Die Umstellung mache ich dann in der festgelegten Reihenfolge, und du
   gibst jeden Lauf frei. Vorher müssen auch A12, E2 und E3 erledigt sein.

### C5 – Vereinbarung mit dem zweiten Betreiber

Erst dran, wenn es jemanden für E1 gibt. Dann soll dieselbe Kanzlei einen Vertrag nach Art. 26 DSGVO
schreiben: wer Anfragen beantwortet, wer löscht, wer eine Panne meldet. Unterschrieben wird, **bevor**
der zweite Vergleichsdienst startet.

---

## D. Prüfung durch Menschen

### D1 – Externe Prüfung des Kerns

**Wozu:** Bisher haben nur KI-Durchgänge den Code geprüft. Erst eine menschliche Prüfung hebt den
Feature-Stopp auf und macht einen zweiten Betreiber möglich.

Solange die Organisation, die Aequitas betreiben soll, nicht gegründet ist, ist das eine
**Voranfrage** nach Aufwand und Preis; ein verbindliches Angebot braucht einen Auftraggeber
(`docs/AUDIT_ANFRAGE.md`, „Absender“). Der Satz dazu steht unten in der Mail. Gibt es sie schon, lass
ihn weg.

1. Drei bis vier Firmen anschreiben. Namen als Anhaltspunkt stehen in `docs/AUDIT_ANFRAGE.md`; die
   meisten haben auf ihrer Website ein Formular „Request an audit“.
2. Mail (Englisch, `<…>` ausfüllen):

   > Subject: Audit request – Go blockchain node, consensus core
   >
   > Hello,
   >
   > I run Aequitas, an open-source blockchain written in Go. So far only AI-assisted reviews have
   > been done; I am looking for an independent human audit of the consensus core before a second
   > operator joins.
   >
   > Scope, questions and known issues (German, I can provide a translation):
   > https://github.com/hanoi96international-gif/Aequitas/blob/main/docs/AUDIT_ANFRAGE.md
   >
   > Please send me: effort in person-days per part, earliest start, price, whether a re-check of
   > fixes is included, and whether a partial audit (priority 1 only) is possible. The legal entity
   > behind the project is still being set up, so this is a preliminary enquiry.
   >
   > Kind regards, `<Name>`

3. Angebote vergleichen: Haben sie schon Ketten in Go geprüft? Ist die Nachprüfung enthalten? Darf der
   Bericht veröffentlicht werden?
4. Zu teuer? Frag nach dem kleinsten Teil: nur `docs/BLOCK_ANWENDEN_INVARIANTEN.md`, also das Anwenden
   von Blöcken.

**Sag mir:** „D1 englisch“, wenn ich die Anfrage übersetzen soll. Und später, wer wann beginnt.

### D2 – Ein Mensch, der Kern-Änderungen mitliest

1. Anzeige, zum Beispiel in einem Go-Forum, auf einer Freelancer-Seite oder an einer Hochschule:

   > Gesucht: Person mit Go-Erfahrung für Code-Review, 3 bis 5 Stunden pro Woche, bezahlt, remote.
   > Offenes Projekt (Blockchain-Knoten, github.com/hanoi96international-gif/Aequitas). Aufgabe:
   > Änderungen am Konsens-Kern vor dem Merge lesen und Fragen stellen. Nötig: Go, Nebenläufigkeit,
   > PostgreSQL. Gut: Erfahrung mit verteilten Systemen. Bitte mit Stundensatz und einem Beispiel für
   > eine Code-Review melden.

2. Eine bezahlte Probe geben: den letzten gemergten Kern-PR lesen und drei Punkte nennen.
3. Passt es: **niemanden einladen.** Aequitas und Aequitas-App sind öffentlich; dort kann jede
   Person mit einem GitHub-Konto lesen und PRs kommentieren. Unter **Settings → Collaborators** gibt
   es bei einem persönlichen Konto nur Zugang **mit Schreibrecht**: Damit könnte die Person pushen,
   Läufe starten und grüne PRs mergen.
4. Soll sie später auch die privaten Repos lesen: erst nach dem Übertragen in die Organisation (A5).
   Dort gibt es die Rolle **Read**; nur für die Repos vergeben, die sie wirklich braucht.

**Sag mir:** den GitHub-Namen. Dann warte ich vor jedem Kern-Merge auf den Kommentar dieser Person.

### D3 – Eine Ökonomin oder ein Ökonom liest mit

1. Anschreiben: Lehrstühle für Geldpolitik oder Finanzwissenschaft, das Netzwerk Grundeinkommen, das
   Freiburg Institute for Basic Income Studies.
2. Mail:

   > Guten Tag `<Name>`,
   >
   > ich entwickle Aequitas, ein offenes digitales Geld mit täglichem Grundeinkommen, Vermögensgrenze
   > und Umlaufabgabe. Die Regeln und die Rechnungen dazu sind öffentlich, aber noch von keiner
   > Ökonomin und keinem Ökonomen gegengelesen. Hätten Sie Interesse, auf etwa 20 Seiten die größten
   > Denkfehler zu markieren, gern auch als Thema für eine Abschlussarbeit?
   >
   > Regeln: https://github.com/hanoi96international-gif/Aequitas/blob/main/docs/GRUNDPFEILER.md
   > Zahlen: https://github.com/hanoi96international-gif/Aequitas/blob/main/docs/WIRTSCHAFT_ZAHLENPRUEFUNG.md
   >
   > Mit freundlichen Grüßen, `<Name>`

**Sag mir:** die Rückmeldung in Stichworten. Änderungen an den Regeln entscheidest du.

---

## E. Betrieb und Netz

### E7 – Umzug auf einen kleineren Server

**Stand:** Der 23.12. ist nicht zu halten, weil der neue Server noch nicht bestellt ist. Es eilt
technisch nicht, C1 läuft. Du zahlst nur länger für den größeren Server.

**Schritt 1, heute: einen Tag nennen.** Mindestens 4 Tage nach der Bestellung und nicht der Tag vor
einem Feiertag. Am Umzugstag brauchst du etwa zwei Stunden am Stück.

**Schritt 2: bestellen.** Das reicht nach der Messung vom 22.11. (Verbrauch: 1,8 GB
Arbeitsspeicher, kaum Prozessorlast; nach dem Aufräumen 14 GB auf der Platte):

| | Mindestens | Wichtig |
|---|---|---|
| Prozessor | 4 **dedizierte** Kerne | nicht „vCPU geteilt“; bei netcup heißen die passenden „Root-Server“ |
| Arbeitsspeicher | 8 GB | |
| Platte | 80 GB SSD oder NVMe | |
| Standort | EU, am besten Deutschland | |
| System | Ubuntu 24.04 | |

Die Messung lief fast ohne Nutzer. Erwartest du bald viele, nimm 16 GB. Achte auf Kündigungsfrist und
Laufzeit, auch beim alten Server.

**Schritt 3: SSH-Schlüssel hinterlegen.** Bevor du Ubuntu installierst: im Server Control Panel (SCP)
von netcup unter **SSH Keys** den Schlüssel „Aequitas“ eintragen, denselben wie bei C1, und bei der
Installation auswählen. Es ist der **öffentliche** Teil, eine Zeile mit `ssh-ed25519` am Anfang. Er
steht in `deploy/c1-root/c1_root_ed25519.pub`.

**Schritt 4: Fingerabdruck ablesen.** Daran erkennen wir, dass wirklich dein Server antwortet.

1. Im SCP den neuen Server öffnen und die **Konsole** (VNC) starten.
2. Mit `root` und dem Passwort aus der Mail anmelden.
3. Eintippen:
   ```
   ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub
   ```
4. Den Teil ab `SHA256:` genau abschreiben (43 Zeichen danach, groß und klein beachten).

**Sag mir:** Tag, IPv4-Adresse und den Fingerabdruck `SHA256:…`. Beides ist nicht geheim. Das
Passwort nicht.

**Schritt 5: prüfen und proben.** Ich schicke dir die Links in der richtigen Reihenfolge, du startest
und gibst frei: Server prüfen, Inventar, Vorbereiten, Probe. Nichts davon ändert etwas am alten C1.

**Schritt 6: einen Tag vorher.**

1. Beim Anbieter der Domain bei `aequitas.digital` und `proof1.aequitas.digital` den Wert **TTL** auf
   300 stellen.
2. Drei frische Sicherungen, falls beim Umzug beide Server ausfallen. Alle drei müssen grün sein:
   [Ledger](https://github.com/hanoi96international-gif/Aequitas/actions/workflows/backup-ledger.yml)
   (bei `box` den Wert `c1` wählen),
   [Biometrie](https://github.com/hanoi96international-gif/Aequitas/actions/workflows/backup-biometrie-verschluesselt.yml)
   und [Schlüssel](https://github.com/hanoi96international-gif/Aequitas/actions/workflows/schluessel-sichern.yml)
   (wie A15, Schritt 6; herunterladen).

**Am Tag selbst** gehen wir zusammen die Tabelle in `docs/UMZUG_C1_2026-12-23.md` durch. Du startest
und gibst frei, ich lese mit. **Eine Regel gilt immer:** Alter und neuer Server laufen nie
gleichzeitig. Starte auf dem alten also nichts von Hand.

**Danach: den alten Server 7 Tage behalten**, angehalten, als Rückweg. Erst dann beim Anbieter **neu
installieren lassen**, damit die Platte überschrieben wird (darauf lagen alle Schlüssel), und zum
Schluss kündigen. Nicht vorher kündigen, auch wenn eine Frist drängt; sag mir dann Bescheid.

### E1 – Zweiter Knotenbetreiber

Erst nach D1. Du kannst aber schon Menschen fragen, die Einladung steht fertig in
`docs/ZWEITER_KNOTEN_GESUCHT.md`, Teil 1. Wichtig: ein anderer Mensch mit eigenem Server und eigenen
Schlüsseln. Sagt jemand zu, gehst du Teil 2 derselben Datei durch. **Noch niemanden in der App
aufnehmen**, bevor D1, C5 und E10 erledigt sind: Ab dem zweiten Prüfer braucht jede
Registrierung zwei Unterschriften.

### E2 – Test mit zwei Personen

**Wozu:** Zeigen, dass ein Mensch kein zweites Konto bekommt und ein anderer Mensch schon.

**Wann:** nach der Antwort der Kanzlei (C3), denn eine zweite Person gibt dabei ihr Gesicht. Sie muss
vorher schriftlich zustimmen.

**Du brauchst:** zwei erwachsene Personen, zwei Android-Handys, 30 Minuten.

1. Vorher <https://aequitas.digital/api/status> öffnen und `total_humans` notieren.
2. Person A registriert sich auf Handy 1. **Erwartet:** klappt, `total_humans` steigt um 1. Bist du
   selbst Person A und schon registriert, fang mit Schritt 3 an.
3. Person A versucht es auf Handy 2 mit einer neuen Wallet. **Erwartet:** abgewiesen. Handy 2 darf
   dafür noch keine Aequitas-Wallet haben. Entferne keine, die jemand benutzt.
4. Person A versucht es noch einmal mit Brille oder anderem Licht. **Erwartet:** abgewiesen.
5. Entfernt auf Handy 2 die Test-Wallet aus Schritt 3. Person B legt dort **selbst** eine neue an und
   zeigt die Wörter niemandem, sonst kommt Person A an das Konto von Person B. Dann registriert sich
   Person B. **Erwartet:** klappt, `total_humans` steigt um 1.

Geht ein Schritt anders aus, **sofort aufhören** und mir Uhrzeit und Schritt nennen. Keine
Screenshots mit Gesichtern. Alle Schritte stehen in `docs/DOPPELREGISTRIERUNG_TEST.md`. Den Schritt
dort, in dem die App gelöscht wird, **nie auf deinem eigentlichen Handy** machen: Die Wörter holen zwar
das Konto zurück, nicht aber die Schlüssel von Quanten-Token.

### E3 – Täuschungsversuche mit deinem eigenen Gesicht

**Wozu:** Messen, ob die App ein Foto oder Video vor der Kamera erkennt. Das geht jetzt schon, denn
du benutzt nur dein eigenes, schon registriertes Gesicht.

**Du brauchst:** ein **zweites Handy** ohne Aequitas-Wallet, dein eigentliches Handy oder einen Laptop
als Bildschirm für die Angriffe, 30 Minuten, keinen Deploy am selben Tag. Du musst schon registriert
sein.

**Nicht auf deinem eigentlichen Handy testen.** Die App hält nur eine Wallet. Für eine neue müsstest
du deine erst entfernen, und das löscht auch den Schlüssel des Tresors. Ohne aufgeschriebene Wörter
sind Konto und Guthaben dann für immer weg; Schlüssel von Quanten-Token holen auch die Wörter nicht
zurück. Hast du kein zweites Handy, lass E3 liegen und sag es mir.

1. Auf dem zweiten Handy die App installieren und eine **neue** Wallet anlegen.
2. Fünfmal echt aufnehmen: dreimal bei gutem Licht, einmal bei schwachem, einmal mit Brille. Es kommt
   jedes Mal „schon registriert“, das ist richtig.
3. Drei Angriffe: ein Foto von dir auf dem zweiten Bildschirm; ein Video, in dem du blinzelst und den
   Kopf drehst; dasselbe Video, passend zur verlangten Richtung vorgespult.
4. Zählen, wie viele Angriffe wirklich abgeschickt wurden.
5. Gleich danach [Lebendigkeit auswerten](https://github.com/hanoi96international-gif/Aequitas/actions/workflows/bio-lebendigkeit-auswerten.yml)
   starten, bei `angriffe` die Zahl eintragen. Keine Freigabe nötig.

**Sag mir:** „E3 gelaufen“. Wird ein Versuch doch registriert, notier die Uhrzeit und schreib es mir
sofort. Einzelheiten: `docs/DEEPFAKE_TEST.md`.

### E4 – Altersschätzung freigeben

**Heute nichts tun.** Das Modell zählt nur mit und entscheidet nicht, und so soll es bleiben. Es hat
die Freigabe am 03.10. nicht bestanden, und mit dem vorhandenen Datensatz lässt sie sich nicht
belegen. Nötig wäre ein lizenzierter Datensatz mit mindestens 380 Bildern von 13- bis 17-Jährigen je
Gruppe. Sammle solche Bilder **nicht selbst**, das sind Gesichtsdaten von Kindern.

Frag die Kanzlei (C4) mit, ob Selbstangabe plus Bürgschaft reicht. Wenn ja, sagst du mir „E4: ohne
Modell“, und der Punkt ist entschieden.

### E5 – Play Store

**Du brauchst:** Ausweis, 25 US-Dollar einmalig, 12 Menschen mit Android-Handy. Vorher C1, denn
Google prüft die Datenschutzseite.

1. [play.google.com/console](https://play.google.com/console) → privates Konto anlegen, zahlen,
   Ausweis und Telefonnummer bestätigen. Das dauert oft ein paar Tage.
2. **App erstellen:** Name „Aequitas“, Sprache Deutsch, App, kostenlos.
3. **App-Signatur:** „vorhandenen Schlüssel verwenden“ wählen und dem Werkzeug von Google (PEPK)
   folgen. Den Schlüssel gibst nur du ein, auf deinem PC. Damit bleiben die App von der Website und
   die aus dem Store dieselbe App. Diese Wahl gilt dauerhaft, also hier nichts anderes anklicken.
4. **Datei für den Store bauen:**
   [Android APK bauen](https://github.com/hanoi96international-gif/Aequitas-App/actions/workflows/build-apk.yml)
   → **Run workflow**, Zweig `aequitas-app`, bei `variant` **bundle**. Die Umgebung `app-signatur`
   freigeben. Unter **Artifacts** `aequitas-release-aab` herunterladen und entpacken.
5. **Texte und Bilder:** liegen fertig in `store/play/` im App-Repo, in 12 Sprachen. Dazu mindestens
   zwei Bildschirmfotos von deinem Handy (Wallet und Tresor, ohne echte Beträge und Adressen).
6. **Fragebögen:** Die Antworten zu Datensicherheit, Zielgruppe und Finanzfunktionen stehen in
   `store/PLAY_STORE.md`, Abschnitte 3 bis 5. Genau so übernehmen.
7. **Geschlossener Test:** 15 bis 18 Personen per E-Mail-Liste einladen, damit am Ende mindestens
   12 übrig sind. Sie müssen über deinen Link beitreten und **14 Tage am Stück** dabeibleiben.
   Einladungstext: `store/PLAY_STORE.md`, Abschnitt 7. Schreib dazu, dass sie die **Gesichtsprüfung
   auslassen** sollen, bis die Kanzlei geantwortet hat (C3). Für den Test reicht es, die App zu
   öffnen und eine Wallet anzulegen.
8. Nach 14 Tagen in der Console „Zugriff auf die Produktion beantragen“.

**Sag mir:** wenn Schritt 1 durch ist. Dann gehe ich die Texte vor dem Hochladen noch einmal durch.

### E6 – Chain-ID eintragen lassen

**Wozu:** Damit Wallets wie MetaMask das Netz unter seiner Nummer kennen.

1. Nachsehen, ob es den Eintrag schon gibt:
   <https://github.com/ethereum-lists/chains/blob/master/_data/chains/eip155-19260930.json>. Kommt eine
   Seite mit „Aequitas“, schreib mir „E6 ist drin“, fertig. Kommt „404“, weiter:
2. <https://github.com/ethereum-lists/chains> → **Fork** → **Create fork**.
3. In deinem Fork in den Ordner `_data/chains`, dann **Add file → Create new file**.
4. Name `eip155-19260930.json`, Inhalt aus `docs/ETHEREUM_LISTS_PR.md` kopieren.
5. **Commit changes**, danach **Contribute → Open pull request**. Titel und Text stehen in derselben
   Datei.

**Sag mir:** den Link zum Pull Request. Kommen Rückfragen, schreibe ich dir die Antworten vor.

### E28 – Deploy der letzten Kern-Änderungen freigeben

Den ersten Lauf (#834) hast du am 23.12. freigegeben, er ist auf C1.

1. [Lauf 51432570846](https://github.com/hanoi96international-gif/Aequitas/actions/runs/51432570846)
   öffnen und freigeben (siehe „So gibst du einen Lauf frei“). Er prüft zuerst rund 30 Minuten; vorher
   gibt es nichts freizugeben.
2. Warten, bis er grün ist (wenige Minuten). Der Knoten startet dabei kurz neu.
3. Dahinter wartet der Lauf der nächsten Kern-Änderung
   ([51449402930](https://github.com/hanoi96international-gif/Aequitas/actions/runs/51449402930) oder ein neuerer,
   [alle Läufe](https://github.com/hanoi96international-gif/Aequitas/actions/workflows/deploy-c1.yml)).
   Er prüft und fragt dich genauso. Ein neuerer Lauf enthält alles davor.

**Sag mir** nichts, ich sehe das Ergebnis selbst. Ist er rot, schick mir den Link.

### E10 – Ausnahme für eine Konsensänderung

Erst nötig, bevor ein zweiter Betreiber Blöcke erzeugt (E1). Es geht darum, dass ein einzelner Block
dann keine Frist des Quantengelds unfair kurz machen kann. **Empfehlung: Ja.**

**Sag mir** in eigenen Worten, zum Beispiel: „E10: Ja, Ausnahme vom Feature-Stopp für die Fristen von
W und S.“ Oder: „E10: Nein.“ Dann schreibe ich zuerst die Beschreibung und danach den Code.

---

## F. Quantengeld

### F1 – Den Aufsatz bei IACR ePrint einreichen

**Wozu:** Der Aufsatz macht die Arbeit zitierbar. Unis, Partner und Gutachter wollen ihn vorher
sehen. Er kostet nichts.

1. Den Text lesen: `forschung/quantengeld/EPRINT_ENTWURF.md`. Du stehst mit deinem Namen dafür ein. Was
   du nicht verstehst oder anders siehst, sag mir, ich ändere oder erkläre es.
2. Entscheiden, welcher Name und welche Zugehörigkeit darauf stehen, zum Beispiel „Aequitas,
   independent researcher“. Schreib den Namen **nicht** ins Repo.
3. Schreib mir „F1 PDF bauen“. Du bekommst ein PDF mit einem Platzhalter für den Namen und die Stelle,
   an der du ihn einsetzt.
4. <https://eprint.iacr.org/submit> öffnen. Zuerst die dort verlinkten Regeln zur Annahme und zur
   Lizenz lesen. Autorin oder Autor bist nur du. Dass eine KI mitgearbeitet hat, gehört ehrlich in
   den Text; den Satz dazu schreibe ich dir ins PDF.
5. Das Formular ausfüllen: Titel und Zusammenfassung aus dem Entwurf, dein Name, deine E-Mail,
   Stichwörter (`quantum money`, `unclonable tokens`, `distributed ledger`), PDF hochladen.
6. **Lizenz:** Empfehlung „CC BY“. Sie lässt sich später nicht mehr ändern.
7. Absenden. **Alle Fassungen bleiben für immer öffentlich**, auch wenn du sie zurückziehst.
   Die Zusage oder Absage kommt per E-Mail.

**Sag mir:** die Nummer, zum Beispiel `2027/0123`. Ich trage den Link in alle Anschreiben ein.

### F2, F8, F9 – Menschen für das Quantengeld finden

Alle Texte liegen fertig bereit. Verschickt wird nur von dir, die Anschreiben erst nach F1.

**Weg B hat zwei Teile.** Menschen fragen und eine Liste der Interessierten führen (nur bei dir, nicht
im Repo) geht jetzt. **Mitmachen heißt aber: in der App registriert sein, also das Gesicht prüfen
lassen.** Das kommt erst nach der Antwort der Kanzlei (C3). Schreib das in die Nachricht dazu.

| Punkt | Wen | Text | Wie |
|---|---|---|---|
| F2, Weg B | mindestens 12, besser 21 Menschen mit Android-Handy | `docs/PILOT_PRAEPARATORINNEN_GESUCHT.md`, Teil 1 | Jetzt: Interessierte sammeln (Freundeskreis, Foren, Physik-Fachschaften) und das eigene, kostenlose IBM-Quantum-Konto anlegen lassen. Nach C3: in der App registrieren und melden. Dieselben Menschen können bei E5 testen |
| F2, Weg C | Unis mit Labor für Einzelphotonen | `forschung/quantengeld/ANSCHREIBEN.md`, Vorlagen 4 und 5 | Nach F1. Suche nach „Quantenoptik Arbeitsgruppe“ und der Stadt, Mail an die Leitung, das PDF anhängen |
| F8 | Forschungsverbund zu Quanten-Token | Vorlage 2 | Nach F1. Vorher den dort genannten Artikel lesen |
| F9 | eine Person mit Doktorgrad in Quantenkryptografie | `docs/QUANTENGELD_PRUEFAUFTRAG.md` anhängen, Text wie Vorlage 1 | Nach F1. Frag auch die, die auf Vorlage 4 oder 5 antworten |

Je Mail: `<Name>` ausfüllen, einen eigenen Satz dazuschreiben, nichts versprechen (kein Geld, keine
Stelle, keinen Termin). Kommt nach zwei Wochen nichts, einmal freundlich nachfragen.

**Sag mir:** wie viele sich gemeldet haben und, bei Unis, welche. Keine Namen und Adressen in den Chat.

### F5 – Quantensichere Unterschriften einschalten (PQ Stufe 1)

Dafür brauche ich einen Beleg aus dem echten Betrieb: Eine Registrierung muss gültige quantensichere
Unterschriften tragen. Sobald sich das nächste Mal jemand registriert (zum Beispiel bei E2), schreib
mir „neue Registrierung am …“. Ich prüfe sie und schlage dir einen Stichtag vor, den du bestätigst.

### F10 – Testkonto bei IQM

Erst, wenn ich dir sage, dass Schritt B2 dran ist. Dann:

1. Auf der Seite von IQM Resonance ein kostenloses Konto anlegen (Tarif „Starter“).
2. Dort einen API-Schlüssel erzeugen und kopieren.
3. [Aequitas → Settings → Environments](https://github.com/hanoi96international-gif/Aequitas/settings/environments)
   → **quantenhardware** → **Add environment secret** → Name `IQM_TOKEN`, Schlüssel einfügen.

**Sag mir:** „F10 eingetragen“. Den Schlüssel selbst nie in den Chat.

### F13 – Was passiert, wenn gerade kein Token frei ist?

**Worum es geht:** Bezahlt wird künftig mit Quanten-Token. Neue zu machen dauert Minuten bis Stunden.
Was soll die App tun, wenn jemand senden will und keiner bereitliegt?

| Wahl | Für die Person am Handy | Nachteil |
|---|---|---|
| **1. Vorrat, sonst Tresor** (Empfehlung) | Senden geht immer sofort. Das Netz hält Token auf Vorrat. Ist er leer, geht die Zahlung quantensicher aus dem Tresor | Einzelne Zahlungen laufen dann ohne Token |
| **2. Warten** | Jede Zahlung ist ein Token. Ist keiner da, heißt es „bitte warten“ | Bezahlen an der Kasse kann scheitern |

**Sag mir:** „F13: 1“ oder „F13: 2“. Die Grenze von 16 Token rechne ich vorher durch, wie du es
verlangt hast.
