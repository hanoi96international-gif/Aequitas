package keeper

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
)

// Gleich in hardware_ibm.py (selbsttest): Name des Eintrags zu y = "0110".
const qsmvNameVektor = "a5c3dd48facf21ed5f916d0ae979091fead570e6aea6c1d8038d1f68b26fa51f.json"

func qsmvAblegen(t *testing.T, dir string, d quantenSMessDatensatz) string {
	t.Helper()
	roh, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, quantenSMessName(d.Y))
	if err := os.WriteFile(p, roh, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func qsmvDa(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

func TestQuantenSMessVerzeichnis_Name(t *testing.T) {
	if got := quantenSMessName("0110"); got != qsmvNameVektor {
		t.Fatalf("Name %s, erwartet %s (wie hardware_ibm.py)", got, qsmvNameVektor)
	}
}

func TestQuantenSMessVerzeichnis_GenauEinmal(t *testing.T) {
	dir := t.TempDir()
	p := qsmvAblegen(t, dir, quantenSMessDatensatz{U: "0101", T: "0011", Y: "0110", X: "0010", Wo: "fake", Job: "j1"})
	andere := qsmvAblegen(t, dir, quantenSMessDatensatz{U: "1111", T: "0000", Y: "0000", X: "1010", Wo: "fake", Job: "j2"})
	m := &quantenSMessVerzeichnis{dir: dir}
	u, tt, x, wo, err := m.abschnitt([]int{0, 1, 1, 0})
	if err != nil || qsBitsText(u) != "0101" || qsBitsText(tt) != "0011" || qsBitsText(x) != "0010" || wo != "fake j1" {
		t.Fatalf("Gutfall: %v", err)
	}
	if qsmvDa(p) {
		t.Fatal("verwendeter Eintrag liegt noch da")
	}
	if _, _, _, _, err := m.abschnitt([]int{0, 1, 1, 0}); err == nil || !strings.Contains(err.Error(), "keine Messung") {
		t.Fatalf("Abschnitt zweimal verwendet: %v", err)
	}
	if !qsmvDa(andere) {
		t.Fatal("der andere Eintrag ist weg")
	}
	if _, _, _, _, err := m.abschnitt([]int{0, 0, 0, 0}); err != nil {
		t.Fatalf("zweiter Abschnitt: %v", err)
	}
	if _, _, _, _, err := m.abschnitt(nil); err == nil {
		t.Fatal("leere Basen angenommen")
	}
}

// Missbrauch: jede Abweichung -- nichts verwendet, die Datei bleibt liegen.
func TestQuantenSMessVerzeichnis_Streng(t *testing.T) {
	y := []int{0, 1, 1, 0}
	gut := `{"u":"0101","t":"0011","y":"0110","x":"0010","wo":"fake","job":"j"}`
	for name, f := range map[string]func(t *testing.T, dir, p string){
		"fremde Basen unter dem Namen": func(t *testing.T, dir, p string) {
			os.WriteFile(p, []byte(`{"u":"0101","t":"0011","y":"1001","x":"0010"}`), 0o600)
		},
		"unbekanntes Feld": func(t *testing.T, dir, p string) {
			os.WriteFile(p, []byte(`{"u":"0101","t":"0011","y":"0110","x":"0010","mehr":1}`), 0o600)
		},
		"Text nach dem Datensatz": func(t *testing.T, dir, p string) {
			os.WriteFile(p, []byte(gut+` {"u":"1"}`), 0o600)
		},
		"geschweifte Klammer nach dem Datensatz": func(t *testing.T, dir, p string) {
			os.WriteFile(p, []byte(gut+`}`), 0o600)
		},
		"eckige Klammer nach dem Datensatz": func(t *testing.T, dir, p string) {
			os.WriteFile(p, []byte(gut+`]`), 0o600)
		},
		"Klammer und Text nach dem Datensatz": func(t *testing.T, dir, p string) {
			os.WriteFile(p, []byte(gut+` }irgendwas`), 0o600)
		},
		"kaputte Bits": func(t *testing.T, dir, p string) {
			os.WriteFile(p, []byte(`{"u":"01a1","t":"0011","y":"0110","x":"0010"}`), 0o600)
		},
		"zu kurz": func(t *testing.T, dir, p string) {
			os.WriteFile(p, []byte(`{"u":"010","t":"0011","y":"0110","x":"0010"}`), 0o600)
		},
		"kein JSON": func(t *testing.T, dir, p string) {
			os.WriteFile(p, []byte(`{`), 0o600)
		},
		"zu gross": func(t *testing.T, dir, p string) {
			os.WriteFile(p, []byte(gut+strings.Repeat(" ", quantenSMessEintragMax)), 0o600)
		},
		"Verweis auf einen gueltigen Eintrag": func(t *testing.T, dir, p string) {
			ziel := filepath.Join(t.TempDir(), "echt.json")
			os.WriteFile(ziel, []byte(gut), 0o600)
			if err := os.Symlink(ziel, p); err != nil {
				t.Skip("kein Symlink moeglich")
			}
		},
		"Verzeichnis statt Datei": func(t *testing.T, dir, p string) {
			os.Mkdir(p, 0o700)
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			p := filepath.Join(dir, quantenSMessName("0110"))
			f(t, dir, p)
			m := &quantenSMessVerzeichnis{dir: dir}
			if _, _, _, _, err := m.abschnitt(y); err == nil {
				t.Fatal("angenommen")
			}
			if !qsmvDa(p) {
				t.Fatal("abgewiesener Eintrag wurde entfernt")
			}
		})
	}
}

// Nur Leerraum hinter dem Datensatz: angenommen und verwendet.
func TestQuantenSMessVerzeichnis_Leerraum(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, quantenSMessName("0110"))
	gut := `{"u":"0101","t":"0011","y":"0110","x":"0010","wo":"fake","job":"j"}`
	if err := os.WriteFile(p, []byte(gut+" \n\t\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := &quantenSMessVerzeichnis{dir: dir}
	if _, _, _, _, err := m.abschnitt([]int{0, 1, 1, 0}); err != nil || qsmvDa(p) {
		t.Fatalf("Leerraum hinter dem Datensatz: %v, Eintrag noch da: %v", err, qsmvDa(p))
	}
}

// Verdrahtung im Verzeichnis: Was zwischen Lstat und Lesen am Pfad passiert,
// liest der Dienst nicht (quantenSMessLesen mit der Lstat-Info und
// quantenSMessEintragMax). Ein Verweis, eine andere Datei oder eine FIFO an
// derselben Stelle: "ausgetauscht". Waechst der Eintrag ueber die Grenze:
// "zu gross". Jedes Mal wird nichts verwendet, was dort liegt, bleibt
// liegen, und der Dienst kehrt sofort zurueck.
func TestQuantenSMessVerzeichnis_NachLstat(t *testing.T) {
	gut := `{"u":"0101","t":"0011","y":"0110","x":"0010","wo":"fake","job":"j"}`
	// tausch laeuft im Haken, also in der Goroutine von qsmBinnen30s und
	// nicht in der des Tests. Darum gibt sie Fehler zurueck, statt t.Fatal
	// zu rufen. anderswo ist ein zweites Verzeichnis fuer das Ziel des
	// Verweises.
	for _, f := range []struct {
		name, soll string
		tausch     func(dir, anderswo, p string) error
	}{
		{"Verweis auf einen gueltigen Eintrag", "ausgetauscht", func(dir, anderswo, p string) error {
			ziel := filepath.Join(anderswo, "echt.json")
			if err := os.WriteFile(ziel, []byte(gut), 0o600); err != nil {
				return err
			}
			if err := os.Remove(p); err != nil {
				return err
			}
			return os.Symlink(ziel, p)
		}},
		{"andere gueltige Datei", "ausgetauscht", func(dir, anderswo, p string) error {
			neu := filepath.Join(dir, "neu.tmp")
			if err := os.WriteFile(neu, []byte(gut), 0o600); err != nil {
				return err
			}
			return os.Rename(neu, p)
		}},
		{"FIFO", "ausgetauscht", func(dir, anderswo, p string) error {
			if err := os.Remove(p); err != nil {
				return err
			}
			return syscall.Mkfifo(p, 0o600)
		}},
		{"waechst ueber die Grenze", "zu gross", func(dir, anderswo, p string) error {
			a, err := os.OpenFile(p, os.O_APPEND|os.O_WRONLY, 0)
			if err != nil {
				return err
			}
			if _, err := a.WriteString(strings.Repeat(" ", quantenSMessEintragMax)); err != nil {
				a.Close()
				return err
			}
			return a.Close()
		}},
	} {
		t.Run(f.name, func(t *testing.T) {
			dir, anderswo := t.TempDir(), t.TempDir()
			p := filepath.Join(dir, quantenSMessName("0110"))
			if err := os.WriteFile(p, []byte(gut), 0o600); err != nil {
				t.Fatal(err)
			}
			var aufrufe atomic.Int32
			m := &quantenSMessVerzeichnis{dir: dir, nachLstat: func(pfad string) {
				aufrufe.Add(1)
				if pfad != p {
					t.Errorf("nachLstat mit %s, erwartet %s", pfad, p)
				}
				if err := f.tausch(dir, anderswo, pfad); err != nil {
					t.Errorf("Austausch: %v", err)
				}
			}}
			err := qsmBinnen30s(t, f.name, func() error {
				_, _, _, _, err := m.abschnitt([]int{0, 1, 1, 0})
				return err
			}, p)
			if err == nil || !strings.Contains(err.Error(), f.soll) {
				t.Fatalf("%v, erwartet %q", err, f.soll)
			}
			if aufrufe.Load() != 1 || !qsmvDa(p) {
				t.Fatalf("nachLstat %d Mal, Eintrag noch da: %v", aufrufe.Load(), qsmvDa(p))
			}
		})
	}
}

// Zwei Prozesse (hier: zwei Messquellen ohne gemeinsame Sperre) greifen nach
// derselben Messung: genau einer bekommt sie.
func TestQuantenSMessVerzeichnis_Wettlauf(t *testing.T) {
	for runde := 0; runde < 20; runde++ {
		dir := t.TempDir()
		qsmvAblegen(t, dir, quantenSMessDatensatz{U: "0101", T: "0011", Y: "0110", X: "0010"})
		quellen := []*quantenSMessVerzeichnis{{dir: dir}, {dir: dir}}
		var treffer atomic.Int32
		var wg sync.WaitGroup
		for i := 0; i < 16; i++ {
			wg.Add(1)
			go func(m *quantenSMessVerzeichnis) {
				defer wg.Done()
				if _, _, _, _, err := m.abschnitt([]int{0, 1, 1, 0}); err == nil {
					treffer.Add(1)
				}
			}(quellen[i%2])
		}
		wg.Wait()
		if treffer.Load() != 1 {
			t.Fatalf("Runde %d: %d Mal verwendet", runde, treffer.Load())
		}
	}
}

// Messen waehrend der Dienst verbraucht: was einmal verwendet wurde, kommt
// nie zurueck, und jede neue Messung wird genau einmal verwendet.
func TestQuantenSMessVerzeichnis_MessenWaehrendVerbrauch(t *testing.T) {
	dir := t.TempDir()
	m := &quantenSMessVerzeichnis{dir: dir}
	const n = 64
	basen := make([][]int, n)
	for i := range basen {
		basen[i] = []int{i >> 5 & 1, i >> 4 & 1, i >> 3 & 1, i >> 2 & 1, i >> 1 & 1, i & 1}
	}
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for _, y := range basen {
			yt := qsBitsText(y)
			roh, _ := json.Marshal(quantenSMessDatensatz{U: yt, T: yt, Y: yt, X: yt})
			tmp := filepath.Join(dir, ".neu-"+yt)
			os.WriteFile(tmp, roh, 0o600)
			os.Link(tmp, filepath.Join(dir, quantenSMessName(yt)))
			os.Remove(tmp)
		}
	}()
	verwendet := map[string]int{}
	for runde := 0; runde < 200 && len(verwendet) < n; runde++ {
		for _, y := range basen {
			if _, _, _, _, err := m.abschnitt(y); err == nil {
				verwendet[qsBitsText(y)]++
			}
		}
	}
	wg.Wait()
	for _, y := range basen {
		if _, _, _, _, err := m.abschnitt(y); err == nil {
			verwendet[qsBitsText(y)]++
		}
	}
	if len(verwendet) != n {
		t.Fatalf("%d von %d Messungen verwendet", len(verwendet), n)
	}
	for y, k := range verwendet {
		if k != 1 {
			t.Fatalf("Messung %s %d Mal verwendet", y, k)
		}
	}
}

func TestQuantenSMessquelleAusUmgebung(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AEQUITAS_QS_MESSQUELLE", dir)
	if _, ok := quantenSMessquelleAusUmgebung().(*quantenSMessVerzeichnis); !ok {
		t.Fatal("Verzeichnis nicht als Verzeichnis erkannt")
	}
	t.Setenv("AEQUITAS_QS_MESSQUELLE", filepath.Join(dir, "mess.json"))
	if _, ok := quantenSMessquelleAusUmgebung().(*quantenSMessDatei); !ok {
		t.Fatal("Datei nicht als Datei erkannt")
	}
	t.Setenv("AEQUITAS_QS_MESSQUELLE", " ")
	if quantenSMessquelleAusUmgebung() != nil {
		t.Fatal("ohne Angabe eine Messquelle")
	}
}
