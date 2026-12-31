package keeper

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// QA3c: Bezahlt wird mit Quantengeld in der App. Keine Seite des Knotens laesst
// eine Wallet im Browser noch eine klassische Ueberweisung unterschreiben. Die
// mitgelieferten Bibliotheken (assets/vendor) kennen die Methoden; benutzen darf
// sie keine Seite.
func TestSeiten_KeinKlassischesSenden(t *testing.T) {
	const dapp = "../../../aequitas-dapp.html"
	dateien := []string{dapp}
	eintraege, err := os.ReadDir("assets")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range eintraege {
		if n := e.Name(); strings.HasSuffix(n, ".js") || strings.HasSuffix(n, ".html") {
			dateien = append(dateien, "assets/"+n)
		}
	}
	if len(dateien) < 9 {
		t.Fatalf("nur %d Seiten gefunden: %v", len(dateien), dateien)
	}
	inhalt := map[string]string{}
	senden := regexp.MustCompile(`(?i)eth_send|eth_sign(Transaction)?['"]|wallet_sendCalls|sendTransaction|sendRawTransaction|signTransaction|sendAsync`)
	for _, d := range dateien {
		roh, err := os.ReadFile(d)
		if err != nil {
			t.Fatal(err)
		}
		inhalt[d] = string(roh)
		if m := senden.FindAllString(inhalt[d], 3); m != nil {
			t.Errorf("%s ruft eine Wallet zum Senden auf: %q", d, m)
		}
	}
	// Die Wallet-Seite sagt, wo es jetzt geht, und ihr Skript sucht nur Elemente, die es gibt.
	if !strings.Contains(inhalt[dapp], `id="pay-in-app">Payments are made with quantum money in the Aequitas app. Both people must be registered there.`) {
		t.Error("aequitas-dapp.html: der Hinweis auf die App fehlt")
	}
	ids := regexp.MustCompile(`getElementById\('([^']+)'\)\.`).FindAllStringSubmatch(inhalt["assets/dapp.js"], -1)
	if len(ids) < 20 {
		t.Fatalf("nur %d Stellen in dapp.js gefunden", len(ids))
	}
	for _, m := range ids {
		if !strings.Contains(inhalt[dapp], `id="`+m[1]+`"`) {
			t.Errorf("dapp.js: #%s gibt es auf der Seite nicht", m[1])
		}
	}
}
