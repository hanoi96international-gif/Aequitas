package keeper

import (
	"fmt"
	"runtime"
	"testing"
	"time"
)

// frischeSchlangen: eine leere Karte und ein kurzer Leerlauf fuer den Test.
func frischeSchlangen(t *testing.T, leerlauf time.Duration) {
	t.Helper()
	pushSchlangenMu.Lock()
	alt := pushSchlangen
	pushSchlangen = map[string]chan func(){}
	pushSchlangenMu.Unlock()
	pushLeerlaufTest.Store(int64(leerlauf))
	t.Cleanup(func() {
		pushSchlangenMu.Lock()
		pushSchlangen = alt
		pushSchlangenMu.Unlock()
		pushLeerlaufTest.Store(0)
	})
}

func schlangenZahl() int {
	pushSchlangenMu.Lock()
	defer pushSchlangenMu.Unlock()
	return len(pushSchlangen)
}

// Missbrauch: Pushes an immer neue Partner. Mehr als pushSchlangenHoechstens
// Schlangen entstehen nie; der Rest wird verworfen und gezaehlt.
func TestPushSchlangen_HoechstensSoVielePartner(t *testing.T) {
	frischeSchlangen(t, time.Minute)
	vorher := pushZuVielePartner.Load()
	for i := 0; i < pushSchlangenHoechstens+10; i++ {
		pushGeordnet(fmt.Sprintf("test://partner-%d", i), func() {})
	}
	if n := schlangenZahl(); n != pushSchlangenHoechstens {
		t.Fatalf("%d Schlangen, erwartet hoechstens %d", n, pushSchlangenHoechstens)
	}
	if d := pushZuVielePartner.Load() - vorher; d != 10 {
		t.Fatalf("%d verworfen, erwartet 10", d)
	}
}

// Eine Schlange ohne Arbeit verschwindet nach dem Leerlauf; ein spaeterer Push
// an denselben Partner legt sie neu an und laeuft.
func TestPushSchlangen_LeerlaufRaeumtAuf(t *testing.T) {
	frischeSchlangen(t, 30*time.Millisecond)
	fertig := make(chan struct{}, 2)
	pushGeordnet("test://leerlauf", func() { fertig <- struct{}{} })
	<-fertig
	frist := time.Now().Add(5 * time.Second)
	for schlangenZahl() != 0 {
		if time.Now().After(frist) {
			t.Fatal("Schlange nach dem Leerlauf nicht entfernt")
		}
		time.Sleep(5 * time.Millisecond)
	}
	pushGeordnet("test://leerlauf", func() { fertig <- struct{}{} })
	select {
	case <-fertig:
	case <-time.After(5 * time.Second):
		t.Fatal("Push nach dem Aufraeumen lief nicht")
	}
}

// Missbrauch: ein haengender Partner. Ueberlaufende Pushes starten keine
// eigenen Goroutinen mehr (frueher eine je Push, mit der Nutzlast).
func TestPushSchlangen_UeberlaufOhneGoroutine(t *testing.T) {
	frischeSchlangen(t, time.Minute)
	halt := make(chan struct{})
	defer close(halt)
	fassung := pushSchlangeTiefe + pushFenster + 1
	for i := 0; i < fassung; i++ {
		pushGeordnet("test://haengt", func() { <-halt })
	}
	time.Sleep(50 * time.Millisecond)
	vorher := runtime.NumGoroutine()
	ueber := pushUeberlauf.Load()
	for i := 0; i < 200; i++ {
		pushGeordnet("test://haengt", func() { <-halt })
	}
	if d := pushUeberlauf.Load() - ueber; d < 190 {
		t.Fatalf("nur %d Pushes verworfen", d)
	}
	if n := runtime.NumGoroutine() - vorher; n > 5 {
		t.Fatalf("%d neue Goroutinen fuer verworfene Pushes", n)
	}
}
