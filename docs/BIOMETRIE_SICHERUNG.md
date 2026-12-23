# Biometrie- und Proof-Sicherung (verschlüsselt)

Stand 16.10.2026. Erledigt `docs/BETA_BEREITSCHAFT.md`, Betreiber-Punkt 5, sobald
das Secret gesetzt und die Übung einmal gelaufen ist.

## Was gesichert wird

Workflow `.github/workflows/backup-biometrie-verschluesselt.yml`, täglich 02:43 UTC
und von Hand. Er führt `deploy/backup-biometrie.sh` auf C1 (188.172.229.121) aus.

| Datei im Archiv | Quelle auf C1 | Kopie | Prüfung |
|---|---|---|---|
| `kette-bio.dump` | Postgres des Knotens: `mpc_shares`, `bio_hashes`, `bio_registrations`, `bio_registrations_bio_hash_dedup_backup`, `registration_recovery` | `pg_dump -Fc` | Wiederherstellung in Wegwerf-Postgres |
| `proof.dump` | Container `proof-postgres` (Volume `proof_pgdata`), Datenbank `aequitas_proof` | `pg_dump -Fc` | Wiederherstellung in Wegwerf-Postgres |
| `coordinator/*.db` | `aequitas-coordinator`, `/root/coordinator-daten` (`widersprueche.db`, `einzelbetrieb.db`, `altersbuergschaften.db`) | SQLite-Online-Backup | `PRAGMA integrity_check` |
| `matching/poh_beta.db` | `aequitas-matching`, `/root/aequitas-matching-data` (Template-Galerie) | SQLite-Online-Backup | `PRAGMA integrity_check` |
| `INHALT.txt` | Zeilenzahlen beim Sichern | | |

Alles wird **auf C1** mit `age` an einen öffentlichen Schlüssel verschlüsselt.
Danach wird der Klartext gelöscht, auch bei einem Abbruch (trap). GitHub bekommt nur
`bio-c1.tar.age` (Artefakt, 30 Tage). Auf C1 bleiben die letzten 7 `.age`-Dateien in
`/root/bio-sicherung/archiv`.

Nicht im Archiv:

- Schlüssel aus den `.env`-Dateien, besonders `TEMPLATE_ENCRYPTION_KEY` des
  Vergleichsdienstes (`/root/.aequitas-matching.env`). Ohne ihn sind die Templates in
  `poh_beta.db` nicht lesbar. Verwahre ihn getrennt offline.

  **Seit 02.11.2026 gibt es dafür einen eigenen Weg:** `schluessel-sichern.yml` liest
  die Umgebung von Coordinator, Vergleichsdienst, Proof-Server und Knoten und
  verschlüsselt sie auf C1 an denselben age-Empfänger. Herauskommt nur die
  `.age`-Datei, als Artefakt für 3 Tage. Lade sie herunter und lege sie neben
  `bio-backup.key` ab. Das ist besonders wichtig für `FACE_SKETCH_SEED`: Mit einem
  anderen Seed passt kein gespeicherter Sketch mehr, und jeder Mensch könnte sich ein
  zweites Mal registrieren. Nach jedem Schlüsselwechsel erneut ausführen.
- Die Datenbanken werden je für sich konsistent kopiert, aber nicht im selben
  Augenblick. Zwischen den vier Kopien liegen Sekunden.

## Einmalig einrichten (Betreiber, etwa 5 Minuten)

Seit dem 24.10.2026 läuft die Sicherung in der Umgebung **`sicherung`** ohne
Freigabe-Halt, mit einem eigenen, beschränkten Schlüssel (siehe
`docs/SERVER_FREIGABE.md`, Abschnitt „Sicherung ohne Freigabe-Halt“). Der
öffentliche age-Schlüssel liegt **fest auf C1**, nicht in GitHub: Wer den
Sicherungsschlüssel stiehlt, kann sich die Daten nicht an einen eigenen
Schlüssel verschlüsseln lassen.

> **Ab 14.11.2026: quantensicherer Schlüssel** (`docs/QUANTENSICHERHEIT.md`,
> Stufe 0). Ein klassischer Schlüssel (`age1…`, X25519) wird weiter
> angenommen, aber ein Quantenrechner könnte die heute abgeholten Archive
> später öffnen. Für den Wechsel die Schritte 1–4 mit `-pq` wiederholen; ab
> dann gelten nur noch Archive, die mit dem neuen Schlüssel lesbar sind.

1. Auf einem eigenen Rechner, nicht auf C1 und nicht in GitHub:
   ```
   age-keygen -pq -o bio-backup-pq.key
   ```
   Braucht **age 1.3 oder neuer** (`age --version`; z. B. `brew install age`,
   oder das Release von https://github.com/FiloSottile/age/releases). Ältere
   Versionen kennen `-pq` nicht. Ohne `-pq` entsteht ein klassischer Schlüssel.
2. `bio-backup.key` enthält den **privaten** Schlüssel (`AGE-SECRET-KEY-1…`). Seit dem
   02.11.2026 heißt die Datei beim Betreiber `aequitas-bio-backup-2026-11-02.key`
   (neues Schlüsselpaar; der Schlüssel vom 28.10. ist ersetzt, ältere Archive sind damit
   nicht mehr lesbar). Lege ihn
   in den Passwortmanager und zusätzlich offline ab, z. B. auf einem USB-Stick im Safe.
   Er darf nie auf einen Server, in ein Repo oder in ein Secret.
3. Der **öffentliche** Schlüssel: `age-keygen -y bio-backup-pq.key` gibt ihn aus
   (`age1pq1…`, 1.959 Zeichen in einer Zeile; beim klassischen Schlüssel `age1…`,
   62 Zeichen). Actions → „Sicherungsschluessel auf C1 einrichten“ → Run workflow →
   bei `bio_empfaenger` genau diesen Wert eintragen, dann freigeben. Der Workflow
   lehnt alles ab, was kein öffentlicher age-Schlüssel ist, und hinterlegt auf C1
   age v1.3.1 (Release von GitHub, SHA-256 doppelt geprüft).
4. Actions → „Biometrie- und Proof-Datenbanken sichern (verschlüsselt)“ → Run workflow.
   Der Lauf muss grün sein; danach läuft er jede Nacht ohne Klick.

Ist auf C1 kein gültiger Empfänger hinterlegt, bricht der Lauf rot ab, bevor
etwas gesichert wird. Hochgeladen wird dann nichts.

## Zurückspielen üben (einmal jetzt, danach vierteljährlich)

Auf einem eigenen Rechner mit Docker, nicht auf C1:

1. Artefakt holen: Actions → letzter grüner Lauf → Artifacts → `biometrie-c1-<id>`.
   Oder: `gh run download <run-id> -n biometrie-c1-<run-id>`.
2. Prüfsumme gegen die Zusammenfassung des Laufs (`age_sha256`):
   ```
   sha256sum bio-c1.tar.age
   ```
3. Entschlüsseln in ein leeres Verzeichnis:
   ```
   mkdir -m 700 uebung && age -d -i bio-backup-pq.key bio-c1.tar.age | tar -C uebung -xf -
   cat uebung/INHALT.txt
   ```
4. Postgres-Teile in eine Testinstanz:
   ```
   docker run -d --name bio-uebung -e POSTGRES_HOST_AUTH_METHOD=trust \
     -v "$PWD/uebung:/in:ro" postgres:16-alpine
   sleep 5
   docker exec bio-uebung createdb -U postgres kette_bio
   docker exec bio-uebung createdb -U postgres proof
   docker exec bio-uebung pg_restore -U postgres --no-owner --no-acl --exit-on-error -d kette_bio /in/kette-bio.dump
   docker exec bio-uebung pg_restore -U postgres --no-owner --no-acl --exit-on-error -d proof /in/proof.dump
   ```
5. Zählen und mit `INHALT.txt` vergleichen:
   ```
   docker exec bio-uebung psql -U postgres -d kette_bio -tAc "SELECT count(*) FROM bio_hashes"
   docker exec bio-uebung psql -U postgres -d kette_bio -tAc "SELECT count(*) FROM mpc_shares"
   docker exec bio-uebung psql -U postgres -d proof -tAc "SELECT count(*) FROM bio_hashes"
   ```
6. SQLite-Teile:
   ```
   for f in uebung/coordinator/*.db uebung/matching/*.db; do
     echo "$f: $(sqlite3 "$f" 'PRAGMA integrity_check')"
   done
   ```
7. Aufräumen. Der Klartext darf nicht liegen bleiben. Ohne `-v` bliebe das Volume mit
   den Datenbanken stehen:
   ```
   docker rm -f -v bio-uebung && rm -rf uebung
   ```
8. Datum und Zählungen der Übung in `docs/BETA_BEREITSCHAFT.md` bei Punkt 5 eintragen.

Für den Ernstfall auf C1 gilt dieselbe Reihenfolge: Dienst stoppen, Datenbank bzw.
Datei zurückspielen, Dienst starten. Die Ketten-Tabellen kommen mit
`pg_restore --data-only` in die laufende Datenbank des Knotens, nachdem
`backup-ledger.yml` den übrigen Zustand wiederhergestellt hat.

## Schlüssel verloren oder kompromittiert

- **Privater Schlüssel verloren:** Die alten Archive sind nicht mehr lesbar. Neues
  Paar erzeugen, Secret ersetzen, sofort einen Lauf starten.
- **Privater Schlüssel kompromittiert:** genauso, zusätzlich alle Artefakte der
  letzten 30 Tage und `/root/bio-sicherung/archiv/*` auf C1 löschen.
