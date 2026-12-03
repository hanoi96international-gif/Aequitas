# Größe des Repos

Stand 03.12.2026. Gehört zu `docs/ANALYSE_UEBERBLICK_2026-12-02.md`, Befund
N1. Hier wird nur festgestellt. Die Historie wird **nicht** umgeschrieben: Das
würde jede Kopie, jeden offenen Zweig und jeden Verweis auf eine SHA brechen.

## Gemessen

- Gepackte Größe einer vollen Kopie: **2,1 GiB** (`git count-objects -vH`).
  GitHub nennt rund 1,1 GB.
- Fast alles davon sind gebaute Dateien, die früher eingecheckt waren:

| Pfad in der Historie | Versionen | Ungepackt zusammen |
|---|---|---|
| `aequitasd` (gebauter Knoten) | 120 | rund 5,2 GB |
| `downloads/aequitas-app.apk` | 7 | rund 370 MB |
| `aequitasd.exe` | 2 | rund 100 MB |

Die Analyse vom 02.12. nannte „31 Versionen der APK und ein Binary“. Gemessen
sind es die Zahlen oben.

- Im heutigen Stand ist keine dieser Dateien mehr eingecheckt, und keine
  eingecheckte Datei ist größer als 5 MB. `.gitignore` schließt `/aequitasd`,
  `*.exe`, `*.apk` und `downloads/*.apk` aus.

So nachmessen:

```sh
git rev-list --objects --all \
  | git cat-file --batch-check='%(objecttype) %(objectsize) %(rest)' \
  | awk '$1=="blob" {n[$3]++; s[$3]+=$2} END {for (p in n) if (s[p] > 20000000) print s[p], n[p], p}' \
  | sort -rn
```

## Was daraus folgt

- **Kein Fehler, nur Last:** Eine volle Kopie dauert länger und braucht Platz.
  Der Code selbst ist davon nicht betroffen.
- **Kleiner klonen, ohne die Historie zu ändern:**
  `git clone --filter=blob:limit=1m <url>` lädt große Dateien erst, wenn sie
  gebraucht werden. Für einen Blick auf den heutigen Stand reicht
  `git clone --depth 50 <url>`.
- **Neue große Dateien gehören nicht ins Repo.** Die APK liegt als
  Release-Datei oder auf dem Server (`set-apk-url.yml`), der Knoten wird im
  Image gebaut.
