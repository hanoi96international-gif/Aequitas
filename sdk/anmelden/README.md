# Mit Aequitas anmelden (v1) – Bibliothek für Seiten

Eine Seite erfährt, dass hinter einem Konto **ein echter Mensch** steht, und zwar nur einmal. Dafür braucht es keinen
Ausweis, kein Gesicht und keine Telefonnummer. Entwurf und Sicherheit: `docs/ANMELDEN_MIT_AEQUITAS.md`.

**Ehrlich:** In v1 sieht die Seite die Adresse des Menschen. Guthaben und Überweisungen stehen auf der Kette
öffentlich. Die Seite vertraut dem Knoten, den sie nach `is_human` fragt (Standard: `https://aequitas.digital`).

## Ablauf

```ts
import { aufgabeErzeugen, pruefen } from "./anmelden.js";

const URSPRUNG = "https://forum.example";
const RUECKWEG = "/aequitas/anmelden";

// 1. Beim Klick auf „Mit Aequitas anmelden“: Aufgabe zur Browser-Sitzung merken, Link als QR-Code zeigen.
const { aufgabe, link } = aufgabeErzeugen({ ursprung: URSPRUNG, rueckweg: RUECKWEG });
offeneNonces.set(aufgabe.nonce, { sitzung: req.session.id, bis: aufgabe.bis });
// <img src="qr(link)">  und auf dem Handy: <a href="{link}">In der Aequitas-App öffnen</a>

// 2. POST RUECKWEG – hierhin schickt die App { nachricht, sig }.
const r = await pruefen(req.body, {
  ursprung: URSPRUNG,
  rueckweg: RUECKWEG,
  // genau einmal true für eine ausgegebene, unbenutzte, nicht abgelaufene Nonce – und dabei verbrauchen
  nonceVerbrauchen: (n) => {
    const e = offeneNonces.get(n);
    offeneNonces.delete(n);
    return !!e && e.bis > Date.now() / 1000;
  },
});
if (r.ok) {
  meldeSitzungAn(sitzungZurNonce(r.nonce), r.adresse); // Konto = Adresse
  res.json({ ok: true });
} else {
  res.status(409).json({ ok: false, fehler: r.grund });
}
// 3. Im Browser (Abfrage alle 2 s): angemeldet? Dann „Angemeldet als 0x12…ab“ zeigen.
```

## Was `pruefen` prüft (fail-closed)

1. Die Nachricht hat genau die Form, die die App baut (EIP-4361). Sie wird zerlegt und neu gebaut, nur bei
   Gleichheit gilt sie. Domain und URI gehören zu dieser Seite, die Chain-ID ist eine der Aequitas-IDs.
2. Zeit: nicht abgelaufen, höchstens 10 min alt, höchstens 60 s voraus.
3. Die Unterschrift (EIP-191) stammt von der Adresse in der Nachricht.
4. Die Nonce stammt von dieser Seite und war unbenutzt (`nonceVerbrauchen`). Das wird erst nach der Unterschrift
   geprüft, damit Fremde keine Nonce verbrauchen können.
5. `is_human` beim Knoten (`GET /api/balance`). Jeder Fehler heißt nein.

## Was die Seite selbst tun muss

- Nonces nur einmal gültig, mit Ablauf, wenige je Sitzung.
- `ursprung` und `rueckweg` fest im Code, nie aus der Anfrage.
- Nach der Anmeldung im Browser die Adresse zeigen. Bei QR-Anmeldungen kann eine fremde Seite den echten Code
  weiterreichen („QR-Weiterleitung“); die App zeigt deshalb groß den Namen dieser Seite.

Tests: `npx hardhat test nodejs --no-compile test/anmelden_sdk.ts`. Der Prüfvektor ist derselbe wie in der App
(`Aequitas-App lib/__tests__/anmelden.test.ts`).
