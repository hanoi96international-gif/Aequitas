package keeper

import (
	"context"
	"errors"
	"net"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

// echterProxy: die echte Pruefung mit einem Resolver fuer den Test.
func echterProxy(t *testing.T, eintraege string, aufloesen func(context.Context, string) ([]net.IPAddr, error)) {
	t.Helper()
	altFn, altAuf := istEigenerProxy, proxyNamenAufloesen
	istEigenerProxy = istEigenerProxyAufgeloest
	proxyNamenAufloesen = aufloesen
	proxyCache.Store(nil)
	t.Setenv("VERTRAUTER_PROXY", eintraege)
	t.Cleanup(func() {
		istEigenerProxy, proxyNamenAufloesen = altFn, altAuf
		proxyCache.Store(nil)
	})
}

func anfrageVon(remote, xff string) string {
	r := httptest.NewRequest("GET", "/api/status", nil)
	r.RemoteAddr = remote
	if xff != "" {
		r.Header.Set("X-Forwarded-For", xff)
	}
	return clientIP(r)
}

// Missbrauch: ein anderer Container im selben Docker-Netz (10.0.0.6) setzt
// X-Forwarded-For, um sich eine fremde Absenderadresse zu geben. Nur der
// eigene Proxy (10.0.0.5, per Name aufgeloest) darf das.
func TestVertrauterProxy_AndererContainerSetztKopf(t *testing.T) {
	echterProxy(t, "aequitas-caddy", func(_ context.Context, name string) ([]net.IPAddr, error) {
		if name != "aequitas-caddy" {
			return nil, errors.New("unbekannt")
		}
		return []net.IPAddr{{IP: net.ParseIP("10.0.0.5")}}, nil
	})
	if got := anfrageVon("10.0.0.6:4711", "203.0.113.9"); got != "10.0.0.6" {
		t.Fatalf("fremder Container: clientIP = %q, erwartet 10.0.0.6", got)
	}
	if got := anfrageVon("10.0.0.5:4711", "203.0.113.9"); got != "203.0.113.9" {
		t.Fatalf("eigener Proxy: clientIP = %q, erwartet 203.0.113.9", got)
	}
	if got := anfrageVon("127.0.0.1:4711", "203.0.113.9"); got != "203.0.113.9" {
		t.Fatalf("Loopback: clientIP = %q, erwartet 203.0.113.9", got)
	}
}

// Ohne Variable gilt der Name aequitas-caddy.
func TestVertrauterProxy_StandardName(t *testing.T) {
	var gefragt atomic.Value
	echterProxy(t, "", func(_ context.Context, name string) ([]net.IPAddr, error) {
		gefragt.Store(name)
		return []net.IPAddr{{IP: net.ParseIP("10.0.0.5")}}, nil
	})
	anfrageVon("10.0.0.5:1", "203.0.113.9")
	if n, _ := gefragt.Load().(string); n != "aequitas-caddy" {
		t.Fatalf("aufgeloester Name = %q, erwartet aequitas-caddy", n)
	}
}

// Fehlerfall: der Name ist nicht aufloesbar. Dann gilt der Kopf nur noch von
// Loopback und von festen IPs in der Variable (fail-closed).
func TestVertrauterProxy_NichtAufloesbarSchliesst(t *testing.T) {
	echterProxy(t, "aequitas-caddy, 10.0.0.7", func(context.Context, string) ([]net.IPAddr, error) {
		return nil, errors.New("kein DNS")
	})
	if got := anfrageVon("10.0.0.5:1", "203.0.113.9"); got != "10.0.0.5" {
		t.Fatalf("nicht aufloesbar: clientIP = %q, erwartet 10.0.0.5", got)
	}
	if got := anfrageVon("10.0.0.7:1", "203.0.113.9"); got != "203.0.113.9" {
		t.Fatalf("feste IP: clientIP = %q, erwartet 203.0.113.9", got)
	}
	if got := anfrageVon("127.0.0.1:1", "203.0.113.9"); got != "203.0.113.9" {
		t.Fatalf("Loopback: clientIP = %q", got)
	}
}

// Auch der eigene Proxy zaehlt nicht, wenn er auf dem Gateway oder in CGNAT
// liegt: die alten Regeln bleiben.
func TestVertrauterProxy_GatewayUndCGNATBleibenZu(t *testing.T) {
	echterProxy(t, "172.18.0.1, 100.64.0.1", func(context.Context, string) ([]net.IPAddr, error) {
		return nil, errors.New("nicht gefragt")
	})
	gatewaysSetzen(t, testGateways)
	if got := anfrageVon("172.18.0.1:1", "203.0.113.9"); got != "172.18.0.1" {
		t.Fatalf("Gateway: clientIP = %q", got)
	}
	if got := anfrageVon("100.64.0.1:1", "203.0.113.9"); got != "100.64.0.1" {
		t.Fatalf("CGNAT: clientIP = %q", got)
	}
}

// Grenzen: hoechstens proxyNamenHoechstens Eintraege, hoechstens
// proxyAdressenHoechstens Adressen.
func TestVertrauterProxy_Grenzen(t *testing.T) {
	var fragen atomic.Int64
	viele := make([]net.IPAddr, 0, 200)
	for i := 0; i < 200; i++ {
		viele = append(viele, net.IPAddr{IP: net.IPv4(10, 1, byte(i/250), byte(i%250))})
	}
	echterProxy(t, "a,b,c,d,e,f,g,h,i,j,k", func(context.Context, string) ([]net.IPAddr, error) {
		fragen.Add(1)
		return viele, nil
	})
	st := eigenerProxyStand()
	if n := fragen.Load(); n != proxyNamenHoechstens {
		t.Fatalf("%d Namen aufgeloest, erwartet %d", n, proxyNamenHoechstens)
	}
	if len(st.adressen) > proxyAdressenHoechstens {
		t.Fatalf("%d Adressen, hoechstens %d", len(st.adressen), proxyAdressenHoechstens)
	}
	// Der Stand gilt: eine zweite Anfrage loest nicht neu auf.
	eigenerProxyStand()
	if n := fragen.Load(); n != proxyNamenHoechstens {
		t.Fatalf("Stand nicht wiederverwendet: %d Aufloesungen", n)
	}
}

// Ein Kopf vom Gateway wird mit der echten Pruefung gezaehlt, auch wenn das
// Gateway nicht in VERTRAUTER_PROXY steht (Pruefung von #721, niedrig 1).
// Ein fremder Container zaehlt nicht als Gateway, der eigene Proxy weiter
// als Proxy.
func TestVertrauterProxy_KopfVomGatewayWirdGezaehlt(t *testing.T) {
	echterProxy(t, "10.0.0.5", func(context.Context, string) ([]net.IPAddr, error) {
		t.Error("eine feste Adresse darf kein DNS ausloesen")
		return nil, errors.New("unerwartet")
	})
	gatewaysSetzen(t, testGateways)
	vorher := xffVomGatewayVerworfen.Load()
	if got := anfrageVon("172.18.0.1:4711", "203.0.113.9"); got != "172.18.0.1" {
		t.Fatalf("Gateway: clientIP = %q, erwartet 172.18.0.1", got)
	}
	if n := xffVomGatewayVerworfen.Load() - vorher; n != 1 {
		t.Fatalf("Kopf vom Gateway: %d gezaehlt, erwartet 1", n)
	}
	if got := anfrageVon("10.0.0.6:4711", "203.0.113.9"); got != "10.0.0.6" {
		t.Fatalf("fremder Container: clientIP = %q, erwartet 10.0.0.6", got)
	}
	if got := anfrageVon("10.0.0.5:4711", "203.0.113.9"); got != "203.0.113.9" {
		t.Fatalf("eigener Proxy: clientIP = %q, erwartet 203.0.113.9", got)
	}
	if n := xffVomGatewayVerworfen.Load() - vorher; n != 1 {
		t.Fatalf("nach fremdem Container und eigenem Proxy: %d gezaehlt, erwartet 1", n)
	}
}
