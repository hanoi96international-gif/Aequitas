package keeper

import (
	"context"
	"fmt"
	"net"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// X-FORWARDED-FOR NUR VOM EIGENEN PROXY.
//
// clientIP glaubt X-Forwarded-For nur einer Verbindung von Loopback oder von
// einer Adresse des eigenen Proxys. Vorher galt jede private Adresse ausser
// dem Gateway: Ein anderer Container im selben Docker-Netz (Vergleichsdienst,
// Coordinator, Proof-Server) haette sich per Kopf jede Absenderadresse
// aussuchen und so die Grenzen je Absender und den Block-Push-Schutz umgehen
// koennen.
//
// Der eigene Proxy steht in VERTRAUTER_PROXY: durch Komma getrennte
// Containernamen, Rechnernamen oder IP-Adressen. Ohne die Variable gilt
// "aequitas-caddy", der Name des Caddy-Containers in deploy/. Namen loest der
// eingebaute DNS des Docker-Netzes auf. Der aufgeloeste Stand gilt
// proxyStandGueltig lang; danach loest genau eine Anfrage neu auf, die anderen
// nehmen so lange den alten Stand.
//
// Fehlerfall (fail-closed): Laesst sich kein Name aufloesen, gilt der Kopf nur
// noch von Loopback und von den Eintraegen, die schon IP-Adressen sind. Dann
// zaehlen alle Nutzer hinter dem Proxy unter seiner Adresse; jeder Wechsel
// zwischen lesbar und nicht lesbar wird gemeldet. Vor dem ersten Aufloesen
// gilt ebenfalls nur das.
const (
	proxyStandGueltig       = 30 * time.Second
	proxyAufloesenFrist     = 2 * time.Second
	proxyNamenHoechstens    = 8
	proxyAdressenHoechstens = 64
	vertrauterProxyStandard = "aequitas-caddy"
)

// proxyNamenAufloesen: Variable fuer Tests.
var proxyNamenAufloesen = func(ctx context.Context, name string) ([]net.IPAddr, error) {
	return net.DefaultResolver.LookupIPAddr(ctx, name)
}

type proxyStand struct {
	gelesen  time.Time
	adressen map[string]bool
	fehler   error
}

var (
	proxyCache     atomic.Pointer[proxyStand]
	proxyLesen     sync.Mutex
	proxyGemeldet  atomic.Bool
	proxyMeldungen atomic.Int64
)

// vertrauteProxyEintraege: die Eintraege aus VERTRAUTER_PROXY, hoechstens
// proxyNamenHoechstens, leere weggelassen.
func vertrauteProxyEintraege() []string {
	roh := os.Getenv("VERTRAUTER_PROXY")
	if strings.TrimSpace(roh) == "" {
		roh = vertrauterProxyStandard
	}
	var out []string
	for _, e := range strings.Split(roh, ",") {
		e = strings.TrimSpace(e)
		if e == "" {
			continue
		}
		if len(out) == proxyNamenHoechstens {
			break
		}
		out = append(out, e)
	}
	return out
}

// proxyStandLesen loest alle Eintraege auf. IP-Adressen gelten ohne
// Aufloesen. Ein Fehler bei einem Namen macht den Stand fehlerhaft; die
// uebrigen Adressen gelten trotzdem.
func proxyStandLesen() *proxyStand {
	st := &proxyStand{gelesen: time.Now(), adressen: map[string]bool{}}
	for _, e := range vertrauteProxyEintraege() {
		if ip := net.ParseIP(e); ip != nil {
			st.adressen[ip.String()] = true
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), proxyAufloesenFrist)
		addrs, err := proxyNamenAufloesen(ctx, e)
		cancel()
		if err != nil {
			st.fehler = fmt.Errorf("%s: %w", e, err)
			continue
		}
		for _, a := range addrs {
			if len(st.adressen) >= proxyAdressenHoechstens {
				break
			}
			st.adressen[a.IP.String()] = true
		}
	}
	return st
}

// eigenerProxyStand: der gueltige Stand. Ist er abgelaufen oder fehlt er,
// loest die Anfrage, die die Sperre bekommt, neu auf; jede andere nimmt den
// alten Stand (oder, vor dem ersten Aufloesen, keinen: dann gilt nur
// Loopback).
func eigenerProxyStand() *proxyStand {
	st := proxyCache.Load()
	if st != nil && time.Since(st.gelesen) < proxyStandGueltig {
		return st
	}
	if !proxyLesen.TryLock() {
		return st
	}
	defer proxyLesen.Unlock()
	if neu := proxyCache.Load(); neu != st {
		return neu // inzwischen von einer anderen Anfrage gelesen
	}
	neu := proxyStandLesen()
	proxyCache.Store(neu)
	if neu.fehler != nil && proxyGemeldet.CompareAndSwap(false, true) {
		proxyMeldungen.Add(1)
		fmt.Printf("[GRENZE] ⚠ eigener Proxy nicht aufloesbar (%v) -- X-Forwarded-For gilt nur noch von Loopback und festen Adressen in VERTRAUTER_PROXY\n", neu.fehler)
	} else if neu.fehler == nil && proxyGemeldet.CompareAndSwap(true, false) {
		proxyMeldungen.Add(1)
		fmt.Println("[GRENZE] ✓ eigener Proxy wieder aufloesbar -- X-Forwarded-For gilt wieder von ihm")
	}
	return neu
}

// istEigenerProxyAufgeloest: kommt die Verbindung von einer Adresse des
// eigenen Proxys?
func istEigenerProxyAufgeloest(ip net.IP) bool {
	st := eigenerProxyStand()
	return st != nil && st.adressen[ip.String()]
}

// istEigenerProxy: Variable fuer Tests.
var istEigenerProxy = istEigenerProxyAufgeloest
