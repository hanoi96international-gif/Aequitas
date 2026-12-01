# „Mit Aequitas anmelden“ v1

Stand 01.12.2026: **gebaut** – App `lib/anmelden.ts` und `app/anmelden.tsx` (Aequitas-App), Bibliothek für Seiten
`sdk/anmelden/` mit Tests `test/anmelden_sdk.ts`. Die Kette ist unberührt. Fahrplan #3 (`docs/AUFBAU_FAHRPLAN.md`). v2 mit einem eigenen, nicht verknüpfbaren Pseudonym je
Seite ist Fahrplan #4.

## 0. Worum es geht

Eine fremde Seite, zum Beispiel ein Forum, ein Verein oder ein Laden, will wissen: **Steht hinter diesem Konto ein
echter Mensch, und zwar nur einmal?** Sie will das wissen, ohne Ausweis, ohne Gesicht und ohne Telefonnummer. Aequitas
hat diese Antwort schon: Jedes Menschenkonto gibt es je Mensch genau einmal. v1 macht sie für Seiten nutzbar.

**Ehrlich vorweg:** In v1 sieht die Seite die **Adresse**. Damit kann sie auf der öffentlichen Kette Guthaben und
Überweisungen dieser Adresse lesen. Zwei Seiten können ihre Nutzer über die Adresse miteinander verknüpfen. Die App
sagt das vor jeder Anmeldung. Wer das nicht will, wartet auf v2.

**Nur so stark wie der Personennachweis:** Solange die Registrierung die Gesichtsprüfung am Handy nutzt, ist „ein
Mensch“ so stark wie sie (`docs/ENTSCHEIDUNG_EINMALIGKEIT.md`).

## 1. Ablauf

| # | Wer | Was |
|---|---|---|
| 1 | Seite | Sie erzeugt eine Aufgabe: Nonce (128 Bit Zufall, nur einmal gültig), ihren Ursprung `https://forum.example`, „gültig bis“ (≤ 5 min) und einen Rückweg auf **demselben** Ursprung (z. B. `/aequitas/anmelden`). Die Seite merkt sich die Nonce zur Browser-Sitzung. |
| 2 | Seite | Sie zeigt einen QR-Code und auf dem Handy einen Link: `aequitasapp://anmelden?ursprung=…&nonce=…&bis=…&rueckweg=…` |
| 3 | App | Sie prüft alles **vor** jeder Anzeige (Abschnitt 4) und zeigt groß „Anmelden bei **forum.example**?“ und darunter „Die Seite sieht deine Adresse 0x12…ab und dass du ein bestätigter Mensch bist.“ Erst „Anmelden“ unterschreibt. |
| 4 | App | Sie unterschreibt die Nachricht (Abschnitt 2) mit der Wallet und schickt `{nachricht, sig}` per POST an `ursprung + rueckweg`. Es gibt nur HTTPS und keine Weiterleitungen. |
| 5 | Seite | Sie prüft (Abschnitt 3) und meldet die **Browser-Sitzung** an, zu der die Nonce gehört. Das Handy bekommt nur „ok“ oder einen Fehler. |

Kein neuer Code in der Kette: Die Seite fragt `GET /api/balance?address=…` → `is_human`. Diesen Endpunkt gibt es
schon, er ist begrenzt (`lesenBegrenzt`), und CORS ist offen.

## 2. Die Nachricht

**Empfehlung: EIP-4361 („Sign-In with Ethereum“, SIWE)**. Das ist ein verbreiteter Standard; Seiten haben fertige
Bibliotheken, die Unterschrift, Domain, Nonce und Ablauf prüfen. Aequitas ergänzt nur die Menschprüfung.

```
forum.example wants you to sign in with your Ethereum account:
0x12…ab

Mit Aequitas anmelden: ein Mensch, ein Konto. Die Seite sieht diese Adresse.

URI: https://forum.example/aequitas/anmelden
Version: 1
Chain ID: 1926
Nonce: 3f9c…(32 Hex)
Issued At: 2026-12-01T08:00:00Z
Expiration Time: 2026-12-01T08:05:00Z
```

Die App baut den Text selbst aus den geprüften Teilen; die Seite liefert nie fertigen Text. Domain, URI und Chain-ID
folgen fest aus Ursprung und Rückweg. Mit keiner anderen Aequitas-Unterschrift lässt er sich verwechseln: Die anderen
Nachrichten beginnen mit „Aequitas:“ oder „aequitas-…“, Überweisungen sind Transaktionen und keine
personal_sign-Nachrichten.

*Alternative:* ein eigenes Format „Aequitas: Anmelden …“ wie bei den übrigen Nachrichten. Vorteil: Keine Wallet
deutet es als Ethereum-Anmeldung. **Nachteil:** Seiten brauchen dann zwingend unsere Bibliothek. *Haken bei SIWE:*
Eine Wallet über WalletConnect (z. B. MetaMask) vergleicht die Domain mit der App, die die Unterschrift anfragt, und
warnt dann womöglich „Domain passt nicht“. Für die eigene Wallet der App gilt das nicht. → **Entscheidung A.**

## 3. Was die Seite prüft (Bibliothek `aequitas-anmelden`, klein, ohne Abhängigkeiten außer secp256k1/keccak)

1. Die Nachricht hat die erwartete Form. Domain und URI sind **genau** die eigenen, die Chain-ID ist 1926.
2. Die Nonce stammt von dieser Seite, ist **unverbraucht** und gehört zur Browser-Sitzung. Sie wird **vor** der
   Antwort verbraucht.
3. Es ist jetzt ≤ „Expiration Time“ und „Issued At“ liegt höchstens 5 min zurück.
4. Die Unterschrift (EIP-191) führt auf die Adresse in der Nachricht.
5. `is_human` für diese Adresse ist wahr. **v1:** Abfrage bei einem Knoten über HTTPS. Die Seite vertraut damit diesem
   Knoten. **Später:** die Bescheinigung eines Validators (`/api/humanity/credential` trägt schon eine
   Validator-Unterschrift) gegen das öffentliche Validator-Register prüfen. Dann vertraut die Seite keinem einzelnen
   Knoten mehr. → **Entscheidung B.**

Die Seite merkt sich danach die Adresse als Konto. „Ein Mensch, ein Konto“ gilt **je Seite**: Dieselbe Adresse
meldet sich immer als dasselbe Konto an. Zieht ein Mensch um (`umzug.go`), bekommt er eine neue Adresse. Die Seite
sieht dann ein neues Konto; das alte ist dann kein Mensch mehr (`is_human` falsch). Das ist ehrlich zu benennen; ein
Pseudonym, das bleibt, kommt mit v2.

## 4. Was die App prüft, bevor sie etwas zeigt (fail-closed)

- Link höchstens 1.024 Zeichen, genau diese vier Felder, keins doppelt.
- `ursprung`: `https://` + Hostname, optional Port; kein Pfad, keine Abfrage, kein Fragment, keine Zugangsdaten.
  **Keine IP-Adressen, nicht `localhost`, nicht `.local`/`.internal`/`.home.arpa`/`.lan`.** Nur ASCII; Unicode-
  Hostnamen nur als Punycode `xn--…` (gegen Verwechslung wie „аpple“ mit kyrillischem а).
- `nonce`: 32 Hex. `bis`: ganze Zahl in (jetzt, jetzt + 10 min].
- `rueckweg`: beginnt mit genau einem `/`, enthält kein `//`, `\`, `@`, Steuerzeichen oder `..`, höchstens 200
  Zeichen. Das Ziel ist immer `ursprung + rueckweg`, also derselbe Ursprung, der angezeigt wird.
- POST mit `redirect: 'error'`, 15 s Zeitlimit, Antwort höchstens 4 KiB gelesen. Kein Cookie und keine Wallet-Daten
  außer `{nachricht, sig}`.
- Ohne bestätigtes Menschsein gibt es keine Anmeldung. Die App sagt dann, warum.

## 5. Missbrauch und Antwort (je ein Test)

| Angriff | Antwort |
|---|---|
| **QR-Weiterleitung** („QRLjacking“): Seite A zeigt den echten QR-Code von Seite B. Wer scannt, meldet den Browser des Angreifers bei B an | Die App zeigt groß **B** als Ziel, nicht A; die Anmeldung gilt höchstens 5 min. Die Bibliothek empfiehlt der Seite, nach der Anmeldung im Browser „Angemeldet als 0x12…ab“ zu zeigen. **Ganz verhindern lässt sich das bei QR-Anmeldungen nicht** (dasselbe gilt für WhatsApp Web); ehrlich benennen. |
| Unterschrift wiederverwenden (bei derselben oder einer anderen Seite) | Nonce nur einmal; Domain und URI in der Nachricht; Ablauf ≤ 5 min |
| Link schickt die Unterschrift woandershin | Ziel = angezeigter Ursprung + Pfad; keine Weiterleitungen; nur HTTPS |
| Link zielt ins Heimnetz (Router, 192.168.…) | keine IP-Adressen, kein `localhost`/`.local` |
| Verwechselbarer Hostname | Anzeige als Punycode, wenn nicht ASCII |
| Riesige oder kaputte Links und Antworten | feste Längen, Felder genau einmal, Antwort ≤ 4 KiB |
| Nicht-Mensch meldet sich an | Die Seite prüft `is_human`; die App bietet es gar nicht an |
| Knoten lügt über `is_human` | v1: Die Seite vertraut dem Knoten, den sie fragt (ehrlich benannt). Später Validator-Bescheinigung (Entscheidung B) |
| Gestohlenes Handy | wie bei jeder Unterschrift: Gerätesperre der App (`ensureDeviceAuthentication`) vor dem Unterschreiben |

## 6. Sicherheit (die fünf Fragen aus AGENTS.md)

1. **Wer erreicht den Code?** In der App: jeder, der einen QR-Code oder Link zeigt (feindlich). Auf der Seite: jeder,
   der ihren Rückweg aufruft (feindlich). Die Kette: nur der vorhandene, begrenzte GET.
2. **Was ist begrenzt?** Linklänge, Felder, Zeitfenster (5 bzw. 10 min), ein POST je Bestätigung, Zeitlimit,
   Antwortgröße. Auf der Seite: Nonces mit Ablauf, höchstens N offene je Sitzung (in der Bibliothek).
3. **Fehlerfall?** Jede Prüfung schließt ab. Ist der Knoten nicht erreichbar, gibt es keine Anmeldung, statt sie ohne
   `is_human` zuzulassen.
4. **Prüft jeder selbst?** Die Seite prüft Unterschrift, Nonce, Zeit und Menschsein selbst. Die App prüft den Link
   selbst. Die Kette bleibt unberührt.
5. **Missbrauchstests:** jede Zeile in Abschnitt 5, in der App (`lib/anmelden.ts`) und in der Bibliothek.

## 7. Bauplan (nach den Entscheidungen)

- **App:** `lib/anmelden.ts` (Link prüfen, Nachricht bauen, senden), Seite `app/anmelden.tsx`, Deep Link
  `aequitasapp://anmelden`, QR-Scan aus dem vorhandenen Scanner. 12 Sprachen. Tests.
- **Bibliothek für Seiten:** `sdk/anmelden/` im Aequitas-Repo (TypeScript, für Node und Browser). Funktionen:
  `aufgabeErzeugen()`, `pruefen({nachricht, sig}, sitzung)`, `istMensch(adresse)`. Dazu eine Beispielseite. Tests
  gegen die Prüfvektoren der App.
- **Kette:** nichts. Erst mit Entscheidung B (Validator-Bescheinigung) prüfen, ob `/api/humanity/credential` ohne den
  teuren Block-Scan auskommt.

## 8. Entscheidungen des Betreibers

Am 01.12.2026 sagte der Betreiber „Mergen und weitermachen“. Gebaut wurde nach den Empfehlungen: A = SIWE,
B = v1 mit einem Knoten, C = „Mit Aequitas anmelden“ (Name aus dem Fahrplan), D = v1 jetzt. Jede davon lässt sich noch
ändern, solange nichts veröffentlicht ist.

Umsetzung abweichend vom Entwurf: Die App zeigt einen Hostnamen nicht als Punycode an, sondern nimmt **nur ASCII** an
(IDN muss als `xn--…` kommen). Damit ist die Anzeige immer das, was auch im Link steht. Die Chain-ID der Nachricht
ist die, die der Knoten gerade meldet (1926 oder nach dem Wechsel 19260930); die Bibliothek nimmt beide an.

- **A – Format:** SIWE (EIP-4361, empfohlen) oder ein eigenes Aequitas-Format?
- **B – Vertrauen der Seite:** v1 mit einem Knoten (einfach, ehrlich benannt) und Validator-Bescheinigung als
  nächster Schritt (empfohlen)? Oder gleich die Bescheinigung?
- **C – Name:** „Mit Aequitas anmelden“ oder lieber „Als Mensch anmelden“?
- **D – Reihenfolge:** v1 jetzt bauen oder gleich v2 (Pseudonym je Seite, ZK)? Empfehlung: v1 jetzt. Es ist klein,
  zeigt den Nutzen, und v2 baut auf demselben Ablauf auf.
