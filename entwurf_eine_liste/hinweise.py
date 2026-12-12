#!/usr/bin/env python3
"""Stellt im Doku-PR "die eine Liste" die Verweise der aelteren Listen auf docs/OFFEN.md um.
Aufruf im Wurzelverzeichnis von Aequitas: python3 hinweise.py
Jede Ersetzung muss genau einmal passen, sonst bricht das Skript ab."""
import sys
import textwrap


def ersetze(pfad, alt, neu):
    t = open(pfad, encoding="utf-8").read()
    n = t.count(alt)
    if n != 1:
        sys.exit(f"{pfad}: {n} Treffer fuer {alt[:60]!r}")
    open(pfad, "w", encoding="utf-8").write(t.replace(alt, neu))


ALT_ARCHIV = """> **Archiv seit dem 02.12.2026.** Diese Liste wird nicht mehr gepflegt und passt
> teils nicht mehr zum heutigen Stand. Was nur der Betreiber tun kann, steht in
> `docs/BETREIBER_LISTE.md`, der aktuelle Stand der Arbeit in
> `docs/SITZUNG_UEBERGABE.md`."""
NEU_ARCHIV = """> **Archiv seit dem 02.12.2026.** Diese Liste wird nicht mehr gepflegt und passt
> teils nicht mehr zum heutigen Stand. Alles, was offen ist, auch was nur der
> Betreiber tun kann, steht seit dem 12.12.2026 in **`docs/OFFEN.md`** (Abschnitt 10
> dort sagt, wo das Offene aus dieser Datei steht)."""
for f in ("docs/ERINNERUNG.md", "docs/WAS_DU_NOCH_TUN_MUSST.md",
          "docs/BETA_BEREITSCHAFT.md", "docs/LAUNCH_CHECKLISTE.md"):
    ersetze(f, ALT_ARCHIV, NEU_ARCHIV)

HINWEIS = """> **Seit dem 12.12.2026 steht alles Offene in `docs/OFFEN.md`** (die eine Liste für alle
> vier Repos). Diese Datei bleibt als Quelle ({art}); was aus ihr offen ist, steht dort: {wo}.

"""


def kopf(pfad, art, wo):
    """Fuegt den Hinweis nach der ersten Ueberschrift (Zeile 1 und Leerzeile) ein."""
    t = open(pfad, encoding="utf-8").read()
    zeilen = t.split("\n")
    if not zeilen[0].startswith("# ") or zeilen[1] != "":
        sys.exit(f"{pfad}: Kopf unerwartet")
    satz = " ".join(l[2:] for l in HINWEIS.format(art=art, wo=wo).strip().split("\n"))
    block = "\n".join(textwrap.wrap(satz, width=98, initial_indent="> ", subsequent_indent="> ",
                                     break_long_words=False, break_on_hyphens=False))
    neu = zeilen[0] + "\n\n" + block + "\n\n" + "\n".join(zeilen[2:])
    open(pfad, "w", encoding="utf-8").write(neu)


kopf("docs/OPEN_TASKS.md", "Geschichte, Stand 20.08.2026, vor dem Neustart der Kette",
     "A16, E2, E1, C5, Nr. 128 und Abschnitt 8 (Zuordnung je Punkt: Abschnitt 10)")
kopf("docs/AUFBAU_FAHRPLAN.md", "Themenpapier, die Punkte 2 bis 16 ruhen",
     "Abschnitt 8 (geparkt)")
kopf("docs/STICHTAGE_VOR_GENESIS.md", "Befund und Einzelheiten", "Nr. 116")
kopf("forschung/quantengeld/OFFEN.md", "Einzelheiten der Forschung",
     "Nr. 120 bis 127, E10, E11, F1, F2, F5, F8 bis F10 und A15")

ersetze("forschung/quantengeld/OFFEN.md",
        "Steht seit 06.12.2026 nur noch in `docs/BETREIBER_LISTE.md` (AGENTS.md: eine Liste):",
        "Steht seit 06.12.2026 nur noch in der Betreiberliste, seit 12.12.2026 in `docs/OFFEN.md`,\n"
        "Abschnitt 4 (AGENTS.md: eine Liste):")

ersetze("forschung/quantengeld/UMSTELLUNG.md",
        "Plan vom 11.12.2026. Auftrag und Wahl des Betreibers stehen wörtlich in\n"
        "`docs/BETREIBER_LISTE.md`, Abschnitt F (F12, F13). Daraus:",
        "Plan vom 11.12.2026. Auftrag und Wahl des Betreibers stehen wörtlich in\n"
        "`docs/OFFEN.md`, Abschnitt 4 F (F12, F13; bis 12.12. in der Betreiberliste). Stand der\n"
        "Schritte QA und QK und alles Offene: `docs/OFFEN.md`, Abschnitt 5. Daraus:")
ersetze("forschung/quantengeld/UMSTELLUNG.md",
        "## 5. Offen\n\n",
        "## 5. Offen\n\nSeit dem 12.12.2026 in `docs/OFFEN.md`: F13 (Abschnitt 4) und Nr. 112 (Abschnitt 7).\n\n")

ersetze("forschung/quantengeld/UEBERGANG.md",
        "`uebergang.py` (Selbsttest in der CI). Was nur du tun kannst, steht in\n"
        "`docs/BETREIBER_LISTE.md` (Abschnitt F).",
        "`uebergang.py` (Selbsttest in der CI). Was nur du tun kannst, steht in\n"
        "`docs/OFFEN.md` (Abschnitt 4 F).")
ersetze("forschung/quantengeld/UEBERGANG.md",
        "Diese Punkte stehen in `docs/BETREIBER_LISTE.md`, Abschnitt F, mit Datum und Status.",
        "Diese Punkte stehen in `docs/OFFEN.md`, Abschnitt 4 F, mit Datum und Status.")

ersetze("docs/PILOT_PRAEPARATORINNEN_GESUCHT.md",
        "6. **Danach festhalten** (`docs/SITZUNG_UEBERGABE.md`):",
        "6. **Danach festhalten** (`docs/OFFEN.md`, Nr. 124):")
ersetze("docs/ZWEITER_KNOTEN_GESUCHT.md",
        "7. **Diese Übergabe nachziehen** (`docs/SITZUNG_UEBERGABE.md`):",
        "7. **Die eine Liste nachziehen** (`docs/OFFEN.md`, Abschnitt 2 und E1):")
ersetze("docs/UMZUG_C1_2026-12-23.md",
        "- Übergabe (`docs/SITZUNG_UEBERGABE.md`) und `docs/BETREIBER_LISTE.md`\n  auf den neuen Server.",
        "- `docs/OFFEN.md` (Abschnitt 2 und E7) auf den neuen Server.")
print("ok")
