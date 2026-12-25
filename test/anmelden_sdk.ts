// sdk/anmelden: „Mit Aequitas anmelden“ v1 (docs/ANMELDEN_MIT_AEQUITAS.md).
// Pruefvektor gleich dem der App (Aequitas-App lib/__tests__/anmelden.test.ts),
// Standardtreue (viem/siwe liest die Nachricht), und jeder Missbrauchsfall
// aus Abschnitt 5 des Entwurfs, der die Seite betrifft.
import assert from "node:assert/strict";
import { describe, it } from "node:test";

import { privateKeyToAccount } from "viem/accounts";
import { parseSiweMessage, validateSiweMessage } from "viem/siwe";

import {
  aufgabeErzeugen,
  istMensch,
  link,
  nachricht,
  nachrichtLesen,
  pruefen,
  rueckwegGueltig,
  ursprungGueltig,
  type Aufgabe,
} from "../sdk/anmelden/anmelden.js";

const KONTO = privateKeyToAccount(`0x${"11".repeat(32)}`);
const JETZT = 1_800_000_000;
const AUFGABE: Aufgabe = {
  ursprung: "https://forum.example",
  nonce: "0123456789abcdef0123456789abcdef",
  bis: JETZT + 300,
  rueckweg: "/aequitas/anmelden",
};

// Pruefvektor (identisch in der App).
const VEKTOR_NACHRICHT =
  "forum.example wants you to sign in with your Ethereum account:\n" +
  "0x19E7E376E7C213B7E7e7e46cc70A5dD086DAff2A\n\n" +
  "Mit Aequitas anmelden: ein Mensch, ein Konto. Die Seite sieht diese Adresse.\n\n" +
  "URI: https://forum.example/aequitas/anmelden\n" +
  "Version: 1\n" +
  "Chain ID: 1926\n" +
  "Nonce: 0123456789abcdef0123456789abcdef\n" +
  "Issued At: 2027-01-15T08:00:00Z\n" +
  "Expiration Time: 2027-01-15T08:05:00Z";
const VEKTOR_SIG =
  "0x13d7064ac7712a6f57477aacced3db42b3b209e6dfe7235fc6195ccd62b2b61f51eb23c18774cfc4434101e2567c24f6d35d810576377af943c58808d1f7248e1c";

async function eingang(text = nachricht(AUFGABE, KONTO.address, 1926, JETZT), konto = KONTO) {
  return { nachricht: text, sig: await konto.signMessage({ message: text }) };
}

function einmal() {
  const offen = new Set([AUFGABE.nonce]);
  return (n: string) => offen.delete(n);
}

const OPT = (extra: object = {}) => ({
  ursprung: AUFGABE.ursprung,
  rueckweg: AUFGABE.rueckweg,
  nonceVerbrauchen: einmal(),
  jetzt: JETZT,
  istMensch: async () => true,
  ...extra,
});

describe("Mit Aequitas anmelden (sdk/anmelden)", () => {
  it("Pruefvektor: Nachricht Byte fuer Byte wie die App", () => {
    assert.equal(KONTO.address, "0x19E7E376E7C213B7E7e7e46cc70A5dD086DAff2A");
    assert.equal(nachricht(AUFGABE, KONTO.address.toLowerCase(), 1926, JETZT), VEKTOR_NACHRICHT);
    assert.equal(
      link(AUFGABE),
      "aequitasapp://anmelden?ursprung=https%3A%2F%2Fforum.example&nonce=0123456789abcdef0123456789abcdef&bis=1800000300&rueckweg=%2Faequitas%2Fanmelden",
    );
  });

  it("Pruefvektor: die Unterschrift der App wird angenommen", async () => {
    assert.equal(await KONTO.signMessage({ message: VEKTOR_NACHRICHT }), VEKTOR_SIG);
    assert.deepEqual(await pruefen({ nachricht: VEKTOR_NACHRICHT, sig: VEKTOR_SIG }, OPT()), {
      ok: true,
      adresse: KONTO.address,
      nonce: AUFGABE.nonce,
    });
  });

  it("ist EIP-4361: viem/siwe liest und bestaetigt die Nachricht", () => {
    const m = parseSiweMessage(VEKTOR_NACHRICHT);
    assert.equal(m.domain, "forum.example");
    assert.equal(m.chainId, 1926);
    assert.equal(m.nonce, AUFGABE.nonce);
    assert.equal(
      validateSiweMessage({ message: m, domain: "forum.example", nonce: AUFGABE.nonce, time: new Date((JETZT + 10) * 1000) }),
      true,
    );
  });

  it("Gutfall: Adresse und Nonce zurueck", async () => {
    const r = await pruefen(await eingang(), OPT());
    assert.deepEqual(r, { ok: true, adresse: KONTO.address, nonce: AUFGABE.nonce });
  });

  it("Missbrauch: Nonce nur einmal (Wiederholung)", async () => {
    const o = OPT();
    const e = await eingang();
    assert.equal((await pruefen(e, o)).ok, true);
    assert.deepEqual(await pruefen(e, o), { ok: false, grund: "nonce" });
  });

  it("Missbrauch: Unterschrift fuer eine andere Seite", async () => {
    const fremd: Aufgabe = { ...AUFGABE, ursprung: "https://boese.example" };
    const e = await eingang(nachricht(fremd, KONTO.address, 1926, JETZT));
    assert.deepEqual(await pruefen(e, OPT()), { ok: false, grund: "form" });
    // anderer Rueckweg derselben Seite
    const anders: Aufgabe = { ...AUFGABE, rueckweg: "/anders" };
    assert.deepEqual(await pruefen(await eingang(nachricht(anders, KONTO.address, 1926, JETZT)), OPT()), {
      ok: false,
      grund: "form",
    });
  });

  it("Missbrauch: fremde Unterschrift, falsche Adresse, kaputte Signatur", async () => {
    const dieb = privateKeyToAccount(`0x${"22".repeat(32)}`);
    // Nachricht nennt KONTO, unterschrieben hat dieb
    assert.deepEqual(await pruefen(await eingang(undefined, dieb), OPT()), { ok: false, grund: "unterschrift" });
    const e = await eingang();
    assert.deepEqual(await pruefen({ ...e, sig: "0x" + "00".repeat(65) }, OPT()), { ok: false, grund: "unterschrift" });
    assert.deepEqual(await pruefen({ ...e, sig: "0x1234" }, OPT()), { ok: false, grund: "form" });
    // Eine abgelehnte Unterschrift verbraucht keine Nonce.
    const o = OPT();
    await pruefen(await eingang(undefined, dieb), o);
    assert.equal((await pruefen(e, o)).ok, true);
  });

  it("Missbrauch: Zeit (abgelaufen, zu alt, aus der Zukunft)", async () => {
    const e = await eingang();
    assert.deepEqual(await pruefen(e, OPT({ jetzt: AUFGABE.bis })), { ok: false, grund: "zeit" });
    const zukunft = await eingang(nachricht({ ...AUFGABE, bis: JETZT + 500 }, KONTO.address, 1926, JETZT + 120));
    assert.deepEqual(await pruefen(zukunft, OPT()), { ok: false, grund: "zeit" });
    const lang = await eingang(nachricht({ ...AUFGABE, bis: JETZT + 3600 }, KONTO.address, 1926, JETZT));
    assert.deepEqual(await pruefen(lang, OPT()), { ok: false, grund: "zeit" });
  });

  it("Missbrauch: veraenderter Text, zweite Lesart, fremde Kette", async () => {
    const gut = nachricht(AUFGABE, KONTO.address, 1926, JETZT);
    for (const text of [
      gut.replace("Die Seite sieht diese Adresse.", "Nichts wird geteilt."),
      gut + "\nResources:\n- https://boese.example",
      gut.replace(KONTO.address, KONTO.address.toLowerCase()),
      gut.replace("2027-01-15T08:00:00Z", "2027-01-15T08:00:00.000Z"),
      gut.replace("\n", "\r\n"),
      gut.replace("Chain ID: 1926", "Chain ID: 1"),
      "x".repeat(5000),
    ]) {
      assert.equal(nachrichtLesen(text, AUFGABE.ursprung, AUFGABE.rueckweg), null);
      assert.deepEqual(await pruefen(await eingang(text), OPT()), { ok: false, grund: "form" });
    }
    // nach dem Wechsel der Chain-ID gilt auch die neue
    assert.equal((await pruefen(await eingang(nachricht(AUFGABE, KONTO.address, 19260930, JETZT)), OPT())).ok, true);
    assert.throws(() => nachricht(AUFGABE, KONTO.address, 1, JETZT));
  });

  it("kein Mensch oder Knoten nicht erreichbar: keine Anmeldung", async () => {
    assert.deepEqual(await pruefen(await eingang(), OPT({ istMensch: async () => false })), { ok: false, grund: "kein_mensch" });
    const kaputt: typeof fetch = async () => { throw new Error("weg"); };
    assert.equal(await istMensch(KONTO.address, { abruf: kaputt }), false);
    const antwort = (body: string, status = 200): typeof fetch => async () => new Response(body, { status });
    assert.equal(await istMensch(KONTO.address, { abruf: antwort('{"is_human":true}') }), true);
    for (const [body, status] of [['{"is_human":"true"}', 200], ['{"is_human":1}', 200], ["kein json", 200], ['{"is_human":true}', 500], ["null", 200]] as const) {
      assert.equal(await istMensch(KONTO.address, { abruf: antwort(body, status) }), false);
    }
    assert.equal(await istMensch(KONTO.address, { knoten: "http://aequitas.digital", abruf: antwort('{"is_human":true}') }), false);
  });

  it("istMensch fragt den Knoten so, wie er es verlangt", async () => {
    // Wie handleBalance (x/humanity/keeper/api.go): Ohne den Parameter wallet
    // kommt 400, nicht "kein Mensch".
    const gefragt: string[] = [];
    const knoten: typeof fetch = async (url) => {
      const u = new URL(String(url));
      gefragt.push(u.origin + u.pathname);
      const wallet = u.searchParams.get("wallet");
      if (!wallet) return new Response('{"error":"wallet parameter required"}', { status: 400 });
      return new Response(JSON.stringify({ is_human: wallet === KONTO.address.toLowerCase() }));
    };
    assert.equal(await istMensch(KONTO.address, { abruf: knoten }), true);
    assert.equal(await istMensch("0x" + "12".repeat(20), { abruf: knoten }), false);
    assert.equal(await istMensch(KONTO.address, { knoten: "https://knoten.example:8443", abruf: knoten }), true);
    assert.deepEqual(gefragt, ["https://aequitas.digital/api/balance", "https://aequitas.digital/api/balance", "https://knoten.example:8443/api/balance"]);
  });

  it("Aufgabe: Zufall, Grenzen, nur oeffentliche HTTPS-Seiten", () => {
    const { aufgabe, link: l } = aufgabeErzeugen({ ursprung: "https://forum.example", rueckweg: "/a", jetzt: JETZT });
    assert.match(aufgabe.nonce, /^[0-9a-f]{32}$/);
    assert.equal(aufgabe.bis, JETZT + 300);
    assert.ok(l.startsWith("aequitasapp://anmelden?"));
    assert.notEqual(aufgabeErzeugen({ ursprung: "https://forum.example", rueckweg: "/a" }).aufgabe.nonce, aufgabe.nonce);
    assert.throws(() => aufgabeErzeugen({ ursprung: "https://forum.example", rueckweg: "/a", gueltigSek: 3600 }));
    assert.throws(() => aufgabeErzeugen({ ursprung: "https://forum.example", rueckweg: "/a", zufall: () => new Uint8Array(3) }));
    for (const u of [
      "http://forum.example", "https://forum.example/", "https://forum.example/pfad", "https://Forum.example",
      "https://192.168.1.1", "https://10.0.0.1:8443", "https://localhost", "https://router.local", "https://nas.home.arpa",
      "https://forum.example:443", "https://forum.example:99999", "https://user@forum.example", "https://forum",
      "https://-a.example", "https://[::1]", "https://fórum.example",
    ]) {
      assert.equal(ursprungGueltig(u), false, u);
    }
    assert.equal(ursprungGueltig("https://xn--frum-qqa.example:8443"), true);
    for (const r of ["a", "//boese.example", "/a//b", "/a/../b", "/./a", "/a?x=1", "/a#f", "/a\\b", "/a@b", "/" + "a".repeat(200)]) {
      assert.equal(rueckwegGueltig(r), false, r);
    }
    assert.equal(rueckwegGueltig("/aequitas/anmelden"), true);
  });
});
