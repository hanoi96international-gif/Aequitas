package keeper

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"strings"
	"testing"
)

// INFO-8 (Pruefung von #330): RetryRegistrationRecoveries erkannte "schon
// registriert" frueher am Teilstring "already registered". Derselbe Text
// steht auch in Fehlern, bei denen das Merkmal einer ANDEREN Wallet gehoert,
// etwa "nullifier already registered to ..." (SaveNullifier ohne
// Datenbank). Eine solche Zeile haette als erledigt gegolten, ohne dass die
// Wallet Mensch ist. Jetzt zaehlt nur errSchonRegistriert (recoveryErledigt).

func TestRecoveryErledigt_NurSchonMensch(t *testing.T) {
	if !recoveryErledigt(errSchonRegistriert) {
		t.Fatal("errSchonRegistriert nicht erkannt")
	}
	if !recoveryErledigt(fmt.Errorf("aussen: %w", errSchonRegistriert)) {
		t.Fatal("eingewickeltes errSchonRegistriert nicht erkannt")
	}
	// Missbrauch: ein aehnlicher Text aus einer anderen Quelle darf die
	// Zeile nie schliessen, vor allem nicht "das Merkmal gehoert einer
	// anderen Wallet".
	andere := "0x00000000000000000000000000000000000000f2"
	for _, e := range []error{
		nil,
		errors.New("already registered"),
		fmt.Errorf("nullifier already registered to %s", andere),
		errors.New("nullifier already used by a different wallet"),
		fmt.Errorf("biometric already registered to %s", andere),
		fmt.Errorf("identity already registered: nullifier used by %s (nullifiers table)", andere),
		fmt.Errorf("could not persist nullifier: %w", errors.New("already registered")),
	} {
		if recoveryErledigt(e) {
			t.Fatalf("Fehler %v wuerde die Zeile als erledigt schliessen", e)
		}
	}
}

// Der Text bleibt gleich: /api/register gibt den Fehler an die Antwort
// weiter, und Apps oder Betreiber koennen ihn dort lesen.
func TestErrSchonRegistriert_TextUnveraendert(t *testing.T) {
	if errSchonRegistriert.Error() != "already registered" {
		t.Fatalf("Text geaendert: %q", errSchonRegistriert.Error())
	}
}

// Struktur: RetryRegistrationRecoveries erkennt keinen Fehler an seinem Text
// (kein strings.Contains auf einem Error()), und registerHumanConcurrent
// baut "schon registriert" nie selbst als neuen Fehler, sondern gibt
// errSchonRegistriert zurueck. Die dritte Stelle dort (das Konto wird
// zwischen Vorpruefung und Shard-Sperre Mensch) laesst sich nicht gezielt
// ausloesen; diese Pruefung haelt sie fest.
func TestINFO8_KeineErkennungAmFehlertext(t *testing.T) {
	fset := token.NewFileSet()
	funktion := func(datei, name string) *ast.FuncDecl {
		t.Helper()
		f, err := parser.ParseFile(fset, datei, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok && fd.Name.Name == name {
				return fd
			}
		}
		t.Fatalf("%s nicht in %s gefunden", name, datei)
		return nil
	}

	wiederholung := funktion("evm_storage.go", "RetryRegistrationRecoveries")
	erledigtGerufen := false
	ast.Inspect(wiederholung.Body, func(n ast.Node) bool {
		c, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		if id, ok := c.Fun.(*ast.Ident); ok && id.Name == "recoveryErledigt" {
			erledigtGerufen = true
		}
		sel, ok := c.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "Contains" || len(c.Args) == 0 {
			return true
		}
		if inner, ok := c.Args[0].(*ast.CallExpr); ok {
			if s, ok := inner.Fun.(*ast.SelectorExpr); ok && s.Sel.Name == "Error" && len(inner.Args) == 0 {
				t.Errorf("RetryRegistrationRecoveries: Fehler am Text erkannt (%s)", fset.Position(c.Pos()))
			}
		}
		return true
	})
	if !erledigtGerufen {
		t.Error("RetryRegistrationRecoveries ruft recoveryErledigt nicht auf")
	}

	nebenlaeufig := funktion("register_concurrent.go", "registerHumanConcurrent")
	schonMensch := 0
	ast.Inspect(nebenlaeufig.Body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.ReturnStmt:
			for _, r := range x.Results {
				if id, ok := r.(*ast.Ident); ok && id.Name == "errSchonRegistriert" {
					schonMensch++
				}
			}
		case *ast.CallExpr:
			for _, a := range x.Args {
				lit, ok := a.(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					continue
				}
				if s, err := strconv.Unquote(lit.Value); err == nil && strings.Contains(s, "already registered") {
					t.Errorf("registerHumanConcurrent baut %q selbst (%s), statt errSchonRegistriert zurueckzugeben", s, fset.Position(lit.Pos()))
				}
			}
		}
		return true
	})
	if schonMensch != 3 {
		t.Errorf("registerHumanConcurrent gibt errSchonRegistriert an %d Stellen zurueck, erwartet 3 (warm, kalt, unter der Shard-Sperre)", schonMensch)
	}
}

func recoveryIDFuer(t *testing.T, cs *ChainState, wallet string) int64 {
	t.Helper()
	var id int64
	if err := cs.db.QueryRow(`SELECT id FROM registration_recovery WHERE wallet=$1`, wallet).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// Gutfall: die Wallet ist im Go-Zustand schon Mensch (etwa durch das
// Nachspielen eines Blocks). Die Zeile gilt als erledigt, auf jedem Weg, der
// "schon registriert" meldet: nebenlaeufig mit warmem Konto, nebenlaeufig
// mit kaltem Konto (nur in der Datenbank), gesperrt (gestaffelte Klasse) und
// ohne Nullifier (RegisterHuman). Kein zweiter Zuschuss, nichts Neues im
// Ausgang, keine weitere Zaehlung.
func TestRecovery_SchonMenschGiltAlsErledigt_RealDB(t *testing.T) {
	for i, fall := range []struct {
		name          string
		kalt          bool
		klasse        string
		ohneNullifier bool
	}{
		{name: "nebenlaeufig_warm"},
		{name: "nebenlaeufig_kalt", kalt: true},
		{name: "gesperrt_gestaffelt", klasse: grantKlasseGestaffelt},
		{name: "ohne_nullifier", ohneNullifier: true},
	} {
		t.Run(fall.name, func(t *testing.T) {
			cs := recoveryTestKnoten(t, "unused-recovery-schon-mensch-test.json")
			h := fmt.Sprintf("%02x", 0xd1+i)
			w := "0x" + strings.Repeat("00", 19) + h
			n := "0x" + strings.Repeat(h, 32)
			if err := cs.RegisterHumanAtomic(w, Transaction{Type: "register_human", Wallet: w, Nullifier: n}); err != nil {
				t.Fatal(err)
			}
			if fall.kalt {
				cs.accounts.Delete(w)
			}
			zeilenNullifier := n
			if fall.ohneNullifier {
				zeilenNullifier = ""
			}
			if err := cs.SaveRegistrationRecovery(w, "0x"+strings.Repeat(h, 32), zeilenNullifier,
				Transaction{Type: "register_human", Wallet: w, Nullifier: zeilenNullifier, GrantClass: fall.klasse}); err != nil {
				t.Fatal(err)
			}
			id := recoveryIDFuer(t, cs, w)
			ausgang, menschen := pendingTxAnzahl(cs), menschenZaehler(cs)

			if got := cs.RetryRegistrationRecoveries(); got != 1 {
				t.Fatalf("nachgeholt: %d, erwartet 1", got)
			}
			zu, le := recoveryZeile(t, cs, id)
			if !zu || !strings.Contains(le, "treated as recovered") {
				t.Fatalf("geschlossen=%v last_error=%q", zu, le)
			}
			if pendingTxAnzahl(cs) != ausgang || menschenZaehler(cs) != menschen {
				t.Fatalf("zweite Registrierung: Ausgang %d statt %d, Menschen %d statt %d",
					pendingTxAnzahl(cs), ausgang, menschenZaehler(cs), menschen)
			}
			if !cs.IsHuman(w) {
				t.Fatal("Wallet ist kein Mensch mehr")
			}
		})
	}
}

// Missbrauch (INFO-8): der Nullifier der Zeile gehoert schon einer anderen
// Wallet. Das Nachholen scheitert, die Zeile bleibt offen und nennt den
// Grund. Die Wallet wird nicht Mensch, nichts kommt in den Ausgang, die
// Zaehlung bleibt. Auf dem nebenlaeufigen und dem gesperrten Weg.
func TestRecovery_FremderNullifierBleibtOffen_RealDB(t *testing.T) {
	for i, klasse := range []string{"", grantKlasseGestaffelt} {
		t.Run(map[string]string{"": "nebenlaeufig", grantKlasseGestaffelt: "gesperrt_gestaffelt"}[klasse], func(t *testing.T) {
			cs := recoveryTestKnoten(t, "unused-recovery-fremder-nullifier-test.json")
			h := fmt.Sprintf("%02x", 0xe1+2*i)
			v := "0x" + strings.Repeat("00", 19) + h
			w := "0x" + strings.Repeat("00", 19) + fmt.Sprintf("%02x", 0xe2+2*i)
			n := "0x" + strings.Repeat(h, 32)
			if err := cs.RegisterHumanAtomic(v, Transaction{Type: "register_human", Wallet: v, Nullifier: n}); err != nil {
				t.Fatal(err)
			}
			if err := cs.SaveRegistrationRecovery(w, "0x"+strings.Repeat(h, 32), n,
				Transaction{Type: "register_human", Wallet: w, Nullifier: n, GrantClass: klasse}); err != nil {
				t.Fatal(err)
			}
			id := recoveryIDFuer(t, cs, w)
			ausgang, menschen := pendingTxAnzahl(cs), menschenZaehler(cs)

			if got := cs.RetryRegistrationRecoveries(); got != 0 {
				t.Fatalf("nachgeholt: %d, erwartet 0", got)
			}
			zu, le := recoveryZeile(t, cs, id)
			if zu || !strings.Contains(le, "different wallet") {
				t.Fatalf("geschlossen=%v last_error=%q", zu, le)
			}
			if cs.IsHuman(w) || pendingTxAnzahl(cs) != ausgang || menschenZaehler(cs) != menschen {
				t.Fatalf("Mensch=%v, Ausgang %d statt %d, Menschen %d statt %d",
					cs.IsHuman(w), pendingTxAnzahl(cs), ausgang, menschenZaehler(cs), menschen)
			}
			if offen := cs.CountUnrecoveredRegistrations(); offen != 1 {
				t.Fatalf("offene Zeilen: %d, erwartet 1", offen)
			}
		})
	}
}
