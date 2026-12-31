package keeper

import (
	"fmt"
	"hash/crc32"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const dappSeite = "../../../aequitas-dapp.html"

// seitenDesKnotens: alles, was der Knoten als Seite oder Skript ausliefert, auch
// die Go-Dateien mit HTML. Nicht dabei sind die mitgelieferten Bibliotheken
// (assets/vendor): Sie kennen die Methoden; benutzen darf sie keine Seite.
func seitenDesKnotens(t *testing.T) map[string]string {
	t.Helper()
	inhalt := map[string]string{}
	lesen := func(d string, nurMitHTML bool) {
		roh, err := os.ReadFile(d)
		if err != nil {
			t.Fatal(err)
		}
		if s := string(roh); !nurMitHTML || strings.Contains(s, "<script") || strings.Contains(s, "<!DOCTYPE") {
			inhalt[d] = s
		}
	}
	lesen(dappSeite, false)
	err := filepath.WalkDir("assets", func(d string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if e.IsDir() && d == filepath.Join("assets", "vendor") {
			return filepath.SkipDir
		}
		if n := e.Name(); strings.HasSuffix(n, ".js") || strings.HasSuffix(n, ".html") {
			lesen(d, false)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	quellen, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range quellen {
		if !strings.HasSuffix(d, "_test.go") {
			lesen(d, true)
		}
	}
	for _, d := range []string{dappSeite, "assets/dapp.js", "assets/explorer.js", "assets/explorer.html", "assets/landing.js", "landing.go", "api.go", "knoten_binden_seite.go", "grundpfeiler_seite.go"} {
		if inhalt[d] == "" {
			t.Fatalf("%s fehlt unter den %d Seiten", d, len(inhalt))
		}
	}
	return inhalt
}

// QA3c: Bezahlt wird mit Quantengeld in der App. Keine Seite des Knotens laesst
// eine Wallet im Browser noch eine klassische Ueberweisung unterschreiben. Erlaubt
// sind nur die Methoden, die die Seiten heute brauchen; jede andere faellt auf.
//
// Grenzen eines Textvergleichs: Ein zusammengesetzter Name ('eth_' + 'send…')
// und der Inhalt dessen, was personal_sign oder eth_signTypedData_v4
// unterschreiben laesst, bleiben hier unbemerkt.
func TestSeiten_KeinKlassischesSenden(t *testing.T) {
	erlaubt := map[string]bool{
		"eth_accounts": true, "eth_requestAccounts": true, "eth_chainId": true,
		"eth_getBalance": true, "eth_getTransactionReceipt": true, // nur lesen, heute nur in Kommentaren
		"wallet_addEthereumChain": true, "wallet_switchEthereumChain": true, "wallet_watchAsset": true,
		"personal_sign":        true, // Tausch, Faucet, Bindungen, Waechter: lesbarer Text
		"eth_signTypedData_v4": true, // Registrierung (V8)
	}
	methode := regexp.MustCompile(`\b(?:(?:eth|personal)_[A-Za-z]\w*|wallet_[a-z]+[A-Z]\w*)`)
	senden := regexp.MustCompile(`(?i)send(?:Raw|Unchecked)?Transaction|signTransaction|sendAsync|app\.link/send|\bethereum:(?:pay-)?0x|\bethereum:\$|['"` + "`" + `]ethereum:`)
	gefunden := map[string]bool{}
	for d, text := range seitenDesKnotens(t) {
		for _, m := range methode.FindAllString(text, -1) {
			if gefunden[m] = true; !erlaubt[m] {
				t.Errorf("%s ruft eine Wallet mit %s auf", d, m)
			}
		}
		if m := senden.FindAllString(text, 3); m != nil {
			t.Errorf("%s laesst eine Wallet senden: %q", d, m)
		}
	}
	for m := range erlaubt {
		if !gefunden[m] {
			t.Errorf("%s ist erlaubt, aber keine Seite benutzt es", m)
		}
	}
}

// Die Wallet-Seite sagt, wo es jetzt geht. Ihr Skript sucht nur Elemente, die es
// gibt (zusammengesetzte Namen wie 'tab-' + id ausgenommen), und seine Adresse
// nennt den Inhalt: Sonst liefe nach einem Deploy bis zu eine Stunde lang das alte
// Skript aus dem Cache auf der neuen Seite.
func TestDappSeite_SkriptUndHinweis(t *testing.T) {
	seiten := seitenDesKnotens(t)
	seite, skript := seiten[dappSeite], seiten["assets/dapp.js"]
	if !strings.Contains(seite, `id="pay-in-app" style="margin-bottom:0">Payments are made with quantum money in the Aequitas app, from a wallet that lives in the app. A wallet from another app, such as MetaMask, cannot do this. Both people must be registered. This page no longer sends classic transfers. Your balance stays at your address.</div>`) {
		t.Error("aequitas-dapp.html: der Hinweis auf die App fehlt oder ist unvollstaendig")
	}
	if soll := fmt.Sprintf(`<script src="/dapp.js?v=%08x"></script>`, crc32.ChecksumIEEE([]byte(skript))); !strings.Contains(seite, soll) || strings.Count(seite, "/dapp.js") != 1 {
		t.Errorf("aequitas-dapp.html muss ihr Skript so laden: %s", soll)
	}
	ids := map[string]bool{}
	for _, m := range regexp.MustCompile(`(?:getElementById|setStatus)\('([^']+)'\s*[,)]`).FindAllStringSubmatch(skript, -1) {
		ids[m[1]] = true
	}
	if len(ids) < 20 || !ids["swap-status"] || !ids["swap-btn"] {
		t.Fatalf("nur %d Elemente in dapp.js gefunden", len(ids))
	}
	for id := range ids {
		if strings.Count(seite, `id="`+id+`"`) != 1 {
			t.Errorf("dapp.js: #%s gibt es auf der Seite nicht genau einmal", id)
		}
	}
}

// Die Texte versprechen kein klassisches Senden und kein Bezahlen in Sekunden: Ein
// Token vorzubereiten dauert heute Minuten bis Stunden (UMSTELLUNG.md, 2).
func TestSeiten_VersprechenKeinSenden(t *testing.T) {
	seiten := seitenDesKnotens(t)
	texte := func(datei, schluessel string, zahl int) []string {
		t.Helper()
		var out []string
		for _, m := range regexp.MustCompile(`["']`+schluessel+`["']\s*:\s*(?:"((?:[^"\\]|\\.)*)"|'((?:[^'\\]|\\.)*)')`).FindAllStringSubmatch(seiten[datei], -1) {
			out = append(out, m[1]+m[2])
		}
		if len(out) != zahl {
			t.Errorf("%s: %d Fassungen von %s, erwartet %d", datei, len(out), schluessel, zahl)
		}
		return out
	}
	// Je Sprache das Wort fuer Sekunde (und "sofort") und fuer senden.
	sekunden := regexp.MustCompile(`(?i)second|sekund|segundo|секунд|秒|detik|saniye|ثوان|ثاني|सेकंड|instant|sofort`)
	senden := regexp.MustCompile(`(?i)\bsend|transaction|\bsenden|Transaktion|enviar|отправ|транзакц|发送|交易|kirim|transaksi|inviare|transazion|gönder|işlem|envoyer|إرسال|معامل|भेज|लेनदेन`)
	keine := func(datei, schluessel string, zahl int, verboten *regexp.Regexp) {
		t.Helper()
		for _, s := range texte(datei, schluessel, zahl) {
			if m := verboten.FindString(s); m != "" {
				t.Errorf("%s, %s verspricht %q: %s", datei, schluessel, m, s)
			}
		}
	}
	keine("assets/explorer.js", "x-add-aequitas-chain-to-metamask", 12, senden)
	for schluessel, zahl := range map[string]int{"biz-b4-h": 12, "biz-b4-p": 12, "shop-1-p": 12, "fn-1-p": 24} {
		keine("assets/landing.js", schluessel, zahl, sekunden)
	}
	// Ohne Skript steht der englische Text im HTML: derselbe wie im Skript.
	for datei, fall := range map[string]struct {
		html       string
		schluessel []string
	}{
		"assets/explorer.js": {"assets/explorer.html", []string{"x-add-aequitas-chain-to-metamask"}},
		"assets/landing.js":  {"landing.go", []string{"biz-b4-h", "biz-b4-p", "shop-1-p", "fn-1-p"}},
	} {
		for _, k := range fall.schluessel {
			zahl := 12
			if k == "fn-1-p" {
				zahl = 24
			}
			en := texte(datei, k, zahl)[0]
			stellen := strings.Count(seiten[fall.html], `data-i18n="`+k+`"`)
			if stellen == 0 || strings.Count(seiten[fall.html], `data-i18n="`+k+`">`+en+`<`) != stellen {
				t.Errorf("%s: %s hat im HTML einen anderen Text", fall.html, k)
			}
		}
	}
}
