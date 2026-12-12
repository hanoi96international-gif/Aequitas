# Werkzeug für den Doku-PR „die eine Liste“ (nur im Sitzungszweig, nie auf `main`)

Dieser Commit sichert den Entwurf per Merge mit `-s ours` im Sitzungszweig
`claude/admiring-ptolemy-h4qphg` (Sitzung `session_011TNNxEtbwdQdwVc6fxGZVM`, 12.12.2026),
damit ein Abbruch nichts verliert. Die übrigen Dateien dieses Commits zeigen den Entwurf
am Stand von #805 (`585f8dfa`).

Neu bauen nach dem Merge von #805, im Wurzelverzeichnis eines Checkouts von `main`:

    cp docs/OFFEN.md docs/archiv/OFFEN_bis_2026-12-12.md
    cp docs/SITZUNG_UEBERGABE.md docs/archiv/SITZUNG_UEBERGABE_2026-12-12.md
    cp docs/BETREIBER_LISTE.md docs/archiv/BETREIBER_LISTE_bis_2026-12-12.md
    python3 -I W/bau_offen.py W/entwurf_offen.md docs/archiv/OFFEN_bis_2026-12-12.md docs/OFFEN.md HH:MM <Merge-SHA von #805>
    cp W/entwurf_uebergabe_stub.md docs/SITZUNG_UEBERGABE.md
    cp W/entwurf_betreiber_stub.md docs/BETREIBER_LISTE.md
    cp W/entwurf_agents.md AGENTS.md
    python3 -I W/hinweise.py

(`W` = dieser Ordner, aus dem Commit geholt.) Danach `OFFENE_PRS` in `docs/OFFEN.md` füllen,
Text des PRs: `pr_doku.md`.
