# Go-Tests lokal und der CI-Job `db-tests`

Aus `docs/SITZUNG_UEBERGABE.md` (Arbeitsweise) hierher verschoben am 06.12.2026, damit die
Übergabe kurz bleibt (AGENTS.md: höchstens etwa 150 Zeilen). Der Inhalt ist unverändert.

- Platz in der Cloud-Umgebung: zu Beginn einer Sitzung und nach einer Pause der Umgebung
  `nohup scripts/arbeitsplatz_aufraeumen.sh wache ABLAGEORDNER > ABLAGEORDNER/aufraeumen.log 2>&1 &`
  starten. Unter 20 GB frei löscht es alte Einträge im Bau-Cache von Go und
  alte Programme namens `*.test` (ELF), sonst nichts. Ein anderes Programm dort nicht so nennen.
- Lokale Go-Tests: bei vollem Platz `go clean -cache`; nach
  einem Neustart `pg_ctlcluster 16 main start`. Datenbank-Tests nur mit
  `AEQUITAS_TPS_BENCH=1`, `DATABASE_URL=postgres://postgres:postgres@localhost:5432/<Wegwerf-DB>?sslmode=disable`
  und für zwei Knoten `AEQUITAS_DB_B` (zweite Wegwerf-DB), sonst übersprungen;
  zwei Gruppen der Vier-Knoten-Tests zugleich brauchen je ein eigenes `AEQUITAS_VIER_DB_PRAEFIX`
  (sonst löschen sie einander die Datenbanken); den vollen Lauf nicht neben Gegenproben starten
  (25.12.: Speicher voll, vom Kernel beendet);
  `go test -race` wie in der CI ohne diese drei Variablen (sonst rot). WAL-Tests
  vor dem Abgleich oder mit Absturz ohne ihn: `walArbeiterAngehalten` (#741).
- CI `db-tests`: Die Tests laufen auf drei Rechnern (`db-tests-teil`: realdb, quanten,
  rest); das erste Wort nach `run_group` nennt den Rechner. Der Job `db-tests` danach ist die
  Pflichtprüfung: grün nur, wenn alle Teile grün sind und zusammen jeden Test ausgeführt haben
  (`scripts/test_db_tests_teile.py` prüft die Aufteilung). Jede Gruppe hat zwei eigene Datenbanken und läuft mit
  `-count=1` (ein Ergebnis aus dem Go-Cache macht den Job rot). `rest` am Ende
  nimmt jeden keeper-Test, der in keinem MUSTER davor steht; was ein AUSSER
  herausnimmt, muss eine andere Gruppe nehmen; neue Gruppen vor `rest`.
  Ein Test, der sich dort überspringt, braucht einen Eintrag mit Grund in
  `.github/db-tests-uebersprungen.txt`, und jeder Eintrag muss sich überspringen;
  MUSTER und AUSSER ohne „/“ (am Ende prüft `scripts/db_tests_pruefen.sh` alles).
  Der eigene Job `quanten-neues-format` prüft die Tests zum Quantengeld noch einmal im neuen Format
  der Wurzel (Nr. 227; lokal mit `AEQUITAS_TEST_WURZEL_JE_EINTRAG=1`). Ohne ihn ist `db-tests` rot.
  Für ihn gilt die Liste nicht: Jeder übersprungene Test oder Teiltest macht ihn rot.
- Vor jedem Push (aus der Übergabe hierher verschoben am 12.12.2026, unverändert): die
  Schritte des CI-Jobs `test` lokal (`go build ./cmd/aequitasd`, `go vet ./...`,
  `go test ./...`), auch bei Kommentaren (Tests lesen `block.go`).
- Toten Code und Umbauten nachweisen (ebenso verschoben): Syntaxbaum ohne Kommentare
  vergleichen (`go/parser` mit Modus 0, `go/printer`), staticcheck mit
  `GOTOOLCHAIN=go1.27.5`.
