# `main` schützen – nur der Betreiber (etwa 3 Minuten)

> **Erledigt am 02.12.2026, 23:13 Uhr** für Aequitas (Regel `main-schutz`) und
> Aequitas-App (Regel `typecheck-lint-test`, der Name ist nur eine
> Beschriftung). Nachgeprüft über die API: Ziel ist jeweils der Standardzweig,
> die Prüfungen sind die unten genannten und an GitHub Actions gebunden. Es gibt
> keine Ausnahmen. Offen bleiben die beiden privaten Repos (siehe unten).
>
> Nachprüfen geht jederzeit, auch aus einer Sitzung (nur lesend):
> `gh api repos/hanoi96international-gif/Aequitas/rules/branches/main`

Warum: `docs/ANALYSE_UEBERBLICK_2026-12-02.md`, Befund H1. Bis zum 02.12.2026
war `main` in allen vier Repos ungeschützt. Gemergt werden konnte auch mit
roter oder unfertiger CI, und Force-Push und Löschen waren möglich.

Eine KI-Sitzung kann das nicht einstellen. Die Cloud-Umgebung lässt keine
Schreibzugriffe auf Repo-Einstellungen durch, egal welche Rechte die App hat.
**Der Claude-App deshalb keine Admin-Rechte geben.** Sie würden nichts
freischalten und nur die Angriffsfläche vergrößern. Auch kein Token mit
Admin-Rechten als Secret anlegen: Ein solcher Schlüssel wäre genau der eine
Angriffspunkt, den diese Regeln beseitigen sollen.

## Was die Regel tut

- Auf `main` kommt nur noch etwas über einen PR.
- Gemergt werden kann erst, wenn alle Prüfungen der CI grün **und fertig** sind.
- Force-Push und Löschen von `main` sind gesperrt.
- Gemergt wird nur mit „Squash and merge“ (`allowed_merge_methods`: nur
  `squash`). Die Sitzungszweige hängen Commits, die einen eigenen PR
  bekommen, per Merge mit `ours` nur in die Historie. Ein Merge-Commit oder
  ein Rebase brächte sie mit auf `main`. Live erst nach Betreiberliste A14.
- Freigaben braucht es keine (0). GitHub lässt dich deine eigenen PRs ohnehin
  nicht freigeben, und die Sitzungen öffnen sie unter deinem Konto.
- Es gibt keine Ausnahmeliste. Auch der Inhaber kommt nicht daran vorbei.
- Die Prüfungen sind an GitHub Actions gebunden (in den JSON-Dateien
  `integration_id` 15368). Ein Status gleichen Namens aus einer anderen Quelle
  erfüllt sie nicht.
- Der PR-Zweig muss vor dem Merge **nicht** auf dem Stand von `main` sein
  (`strict_required_status_checks_policy: false`). Zwei einzeln grüne PRs
  können zusammen ein rotes `main` ergeben. Für Sitzungen gilt deshalb: Ein PR
  wird nur gemergt, wenn sein Zweig den aktuellen `main` enthält. Sonst wird
  `main` zuerst hereingeholt und die CI abgewartet. Ob GitHub das erzwingen
  soll, entscheidest du (Betreiberliste A13).

Fällt die CI wegen einer Störung bei GitHub aus, wird gewartet. Abschalten
(„Disabled“) kommt nur in Frage, wenn alle Prüfungen nachweislich grün und
fertig gelaufen sind und GitHub das nur nicht anerkennt. Regel 2 aus AGENTS.md
gilt auch dann: kein Merge ohne grüne, fertige CI. Danach sofort wieder auf
„Active“ stellen und Aus und An mit Datum und Uhrzeit in der Betreiberliste bei
A1 eintragen, damit `main` nicht unbemerkt offen bleibt. Auch in dieser Zeit
kommt nur der fertige PR mit „Squash and merge“ auf `main`. Direkte Pushes,
Force-Push und Löschen bleiben verboten, auch wenn GitHub sie dann nicht sperrt.

## Einrichten

**Aequitas** (öffentlich, kostenlos):

1. Die Datei `docs/github/ruleset-main-aequitas.json` herunterladen. Auf GitHub
   öffnen → „Download raw file“.
2. github.com/hanoi96international-gif/Aequitas → **Settings** → **Rules** →
   **Rulesets** → **New ruleset** → **Import a ruleset** → die Datei wählen →
   **Create**.
3. Prüfen: Name `main-schutz`, Enforcement **Active**, Ziel „Default branch“.

Klappt der Import am Handy nicht, von Hand: **New branch ruleset**, Name
`main-schutz`, Enforcement **Active**. Dann **Target branches** → **Add
target** → **Include default branch**. Ohne Ziel zeigt GitHub gelb „This
ruleset does not target any resources“, und die Regel greift nicht. Dann
anhaken:

- **Restrict deletions**
- **Block force pushes**
- **Require a pull request before merging** (Required approvals: 0)
- **Require status checks to pass** → **Add checks**. Jeden Namen **einzeln**
  eintippen und den Vorschlag auswählen, bis acht Zeilen dastehen:
  1. `workflows`
  2. `test`
  3. `db-tests`
  4. `architektur`
  5. `schwachstellen`
  6. `race`
  7. `zk-forschung`
  8. `docker-image`

  **Nicht** alle Namen in eine Zeile schreiben. Dann wartet GitHub auf eine
  Prüfung, die genau so heißt. Die kommt nie, und kein PR lässt sich mehr
  mergen.

  Die Vorschlagsliste zeigt mehr Namen, als gebraucht werden. **Nicht**
  auswählen:
  - alles mit `ci / ` davor (etwa `ci / test`). Das sind dieselben Prüfungen,
    aber aus dem Deploy (`deploy-c1.yml` ruft `ci.yml` als `ci` auf). Sie
    laufen nie in einem PR, ein PR würde ewig auf sie warten.
  - `db-tests-teil (…)` und `quanten-neues-format (…)`. Das sind die Teile von
    `db-tests`; `db-tests` selbst ist nur grün, wenn alle es sind.
  - `tests` (mit s). Die kommt aus `iris-station.yml` und läuft nur, wenn
    sich `forschung/iris-station/` ändert. Jeder andere PR bliebe gesperrt.

Danach **Create**.

**Aequitas-App** (öffentlich, kostenlos): dasselbe mit
`docs/github/ruleset-main-aequitas-app.json`. Von Hand: Name `main-schutz`,
Ziel **Include default branch** (in der App heißt der Standardzweig
`aequitas-app`, nicht `main`), und als **einzige** Prüfung
`typecheck-lint-test`.

**aequitas-biometric-beta und aequitas-proof-server** (privat): Mit dem
kostenlosen Plan bietet GitHub dort keine Regeln an. Das geht nur mit einem
bezahlten Plan (Pro für ein persönliches Konto, Team für eine Organisation).
Bis dahin gilt dort die Regel aus AGENTS.md: mergen nur mit grüner, fertiger CI.

## Prüfen

Einen PR öffnen lassen und nachsehen, ob der Merge-Knopf grau bleibt, bis alle
Prüfungen grün sind.
