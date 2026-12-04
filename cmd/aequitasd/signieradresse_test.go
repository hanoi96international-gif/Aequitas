package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// statusServer antwortet auf /api/status mit dem Rumpf aus schreibe.
func statusServer(t *testing.T, schreibe func(w http.ResponseWriter)) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/status" {
			http.NotFound(w, r)
			return
		}
		schreibe(w)
	}))
	t.Cleanup(srv.Close)
	return srv
}

// Missbrauch: der eingetragene Peer schickt eine gueltige, aber zu grosse
// Antwort oder bricht sie nach einem gueltigen Anfang ab. Beides ergibt ""
// wie eine unlesbare Antwort; nur die vollstaendige, kleine Antwort liefert
// die Adresse.
func TestSignieradresseVomPeer_Antwortgrenze(t *testing.T) {
	adresse := "0x" + strings.Repeat("ab", 20)
	t.Setenv("PRIMARY_NODE_URLS", "")

	klein := statusServer(t, func(w http.ResponseWriter) {
		io.WriteString(w, `{"proposer":"`+adresse+`"}`)
	})
	t.Setenv("PRIMARY_NODE_URL", klein.URL)
	if got := signieradresseVomPeer(); got != adresse {
		t.Fatalf("Gutfall: %q", got)
	}

	gross := statusServer(t, func(w http.ResponseWriter) {
		io.WriteString(w, `{"proposer":"`+adresse+`","x":"`)
		io.WriteString(w, strings.Repeat("a", signieradresseAntwortGrenze))
		io.WriteString(w, `"}`)
	})
	t.Setenv("PRIMARY_NODE_URL", gross.URL)
	if got := signieradresseVomPeer(); got != "" {
		t.Fatalf("uebergrosse Antwort angenommen: %q", got)
	}

	abgebrochen := statusServer(t, func(w http.ResponseWriter) {
		hj, ok := w.(http.Hijacker)
		if !ok {
			t.Error("kein Hijacker")
			return
		}
		conn, buf, err := hj.Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		defer conn.Close()
		buf.WriteString("HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: 1000\r\n\r\n")
		buf.WriteString(`{"proposer":"` + adresse + `"}`)
		buf.Flush()
	})
	t.Setenv("PRIMARY_NODE_URL", abgebrochen.URL)
	if got := signieradresseVomPeer(); got != "" {
		t.Fatalf("abgebrochene Antwort angenommen: %q", got)
	}
}
