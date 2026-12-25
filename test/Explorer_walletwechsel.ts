import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { readFileSync } from "node:fs";
import path from "node:path";
import vm from "node:vm";
import { fileURLToPath } from "node:url";

// Die Website (explorer.js, vom Knoten ausgeliefert) nach einem Wechsel der
// Wallet: Neben der neuen Adresse steht nichts von der vorigen, auch wenn das
// Lesen scheitert (503, 429) oder eine Antwort fuer die vorige erst danach
// kommt. Das Skript laeuft ganz, mit nachgebauter Seite und Antworten, die
// jeder Test selbst freigibt.

const here = path.dirname(fileURLToPath(import.meta.url));
const quelle = readFileSync(path.join(here, "..", "x", "humanity", "keeper", "assets", "explorer.js"), "utf8");

const A = "0x" + "aa".repeat(20); // Mensch mit Guthaben, Anteilen, Guardian, Treuhand
const B = "0x" + "bb".repeat(20); // kein Mensch
const G = "0x" + "99".repeat(20);

type Antwort = { status: number; body: any };
const ok = (body: any): Antwort => ({ status: 200, body });
const STAND: Record<string, Antwort> = {
  ["/api/balance?wallet=" + A]: ok({ balance: 1234, tusd_balance: 55, is_human: true, show_7_day_notice: true, demurrage_days_until_start: 5 }),
  ["/api/balance?wallet=" + B]: ok({ balance: 5, tusd_balance: 6, is_human: false }),
  ["/api/lp-position?wallet=" + A]: ok({ shares: 3, pool_share_pct: 1, withdrawable_aeq: 7, withdrawable_tusd: 8 }),
  ["/api/lp-position?wallet=" + B]: ok({ shares: 0 }),
  ["/api/guardian?wallet=" + A]: ok({ guardian: G }),
  ["/api/escrow?wallet=" + A]: ok({ amount: 9 }),
  ["/api/nonce?wallet=" + A]: ok({ nonce: 1 }),
  "/api/swap": ok({ success: true, amount_out: 1, new_aeq_balance: 199, new_tusd_balance: 299 }),
};

function seite(antworten: Record<string, Antwort> = {}) {
  const el = new Map<string, any>();
  const leer = (id: string): any => ({
    id, style: {}, dataset: {}, textContent: "", innerHTML: "", value: "", disabled: false, children: [], options: [],
    classList: { add() {}, remove() {}, toggle() {}, contains: () => false },
    addEventListener() {}, appendChild() {}, removeChild() {}, insertBefore() {}, prepend() {}, remove() {}, click() {}, setAttribute() {}, removeAttribute() {},
    getAttribute: () => null, querySelector: () => null, querySelectorAll: () => [], getContext: () => null, getBoundingClientRect: () => ({ width: 0, height: 0 }),
  });
  const get = (id: string) => el.get(id) ?? el.set(id, leer(id)).get(id);
  for (const id of ["demurrage-notice", "lp-position-box", "guardian-panel", "escrow-warning"]) get(id).style.display = "none";
  const angehalten: { url: string; weiter: () => void }[] = [];
  const halten = new Set<string>(); // Adressen und Methoden der Wallet, deren Antwort wartet
  const warten = async (url: string) => {
    if (halten.has(url)) await new Promise<void>((f) => angehalten.push({ url, weiter: f }));
  };
  // Der Knopf traegt data-i18n: setLang schreibt seinen Text neu.
  const knopf = get("btn-reg");
  knopf.getAttribute = (n: string) => (n === "data-i18n" ? "btn-reg" : null);
  Object.defineProperty(knopf, "innerHTML", { get: () => knopf.textContent, set: (t: string) => { knopf.textContent = t; } });
  const speicher = new Map<string, string>();
  const ctx: any = {
    console: { log() {}, warn() {}, error() {}, info() {} }, URL, URLSearchParams, TextEncoder, TextDecoder, AbortController, crypto: globalThis.crypto,
    setTimeout: () => 0, clearTimeout() {}, setInterval: () => 0, clearInterval() {}, requestAnimationFrame: () => 0,
    addEventListener() {}, matchMedia: () => ({ matches: false, addEventListener() {} }), scrollTo() {},
    navigator: { userAgent: "test", language: "en", languages: ["en"] },
    location: { host: "test.example", hostname: "test.example", pathname: "/", search: "", hash: "", origin: "https://test.example", href: "https://test.example/" },
    history: { pushState() {}, replaceState() {} },
    localStorage: { getItem: (k: string) => speicher.get(k) ?? null, setItem: (k: string, v: string) => speicher.set(k, v), removeItem: (k: string) => speicher.delete(k) },
    document: {
      ...leer("document"), querySelectorAll: (q: string) => (q === "[data-i18n]" ? [knopf] : []), getElementById: get, createElement: leer, createTextNode: leer, readyState: "complete", cookie: "", hidden: false,
      documentElement: leer("html"), body: leer("body"), head: leer("head"),
    },
    ethereum: {
      on() {}, isMetaMask: true,
      request: async ({ method, params }: any) => {
        await warten(method);
        if (method === "personal_sign") return ctx.unterschrieben.push(params), "0x" + "00".repeat(65);
        return method === "eth_requestAccounts" ? [ctx.konto] : method === "eth_accounts" ? [] : null;
      },
    },
    konto: A, unterschrieben: [] as string[][],
    gesendet: [] as any[],
    fetch: async (url: string, init?: any) => {
      if (init?.body) ctx.gesendet.push(JSON.parse(init.body));
      await warten(url);
      const a = antworten[url] ?? STAND[url] ?? { status: 404, body: {} };
      return { ok: a.status >= 200 && a.status < 300, status: a.status, json: async () => a.body, text: async () => JSON.stringify(a.body) };
    },
  };
  ctx.window = ctx.self = ctx.globalThis = ctx;
  vm.createContext(ctx);
  vm.runInContext(quelle, ctx);
  const ruhe = async () => { for (let i = 0; i < 20; i++) await new Promise((f) => setImmediate(f)); };
  return {
    antworten, halten, ruhe, el: get,
    js: (code: string) => vm.runInContext(code, ctx),
    async wechsel(a: string) { vm.runInContext(`handleAccountsChanged(${JSON.stringify(a ? [a] : [])})`, ctx); await ruhe(); },
    async frei(url: string) {
      halten.delete(url);
      const wartend = angehalten.filter((a) => a.url === url);
      assert.ok(wartend.length > 0, url + " wurde nicht gefragt");
      for (const a of wartend) a.weiter();
      await ruhe();
    },
    stand() {
      return {
        aeq: get("swap-bal-aeq").textContent, tusd: get("swap-bal-tusd").textContent, von: get("swap-from-bal").textContent, nach: get("swap-to-bal").textContent,
        hinweis: get("demurrage-notice").style.display, anteile: get("lp-position-box").style.display,
        guardian: get("guardian-panel").style.display, vormund: get("guardian-addr-display").textContent, treuhand: get("escrow-warning").style.display,
        knopf: get("btn-reg").textContent, gesperrt: get("btn-reg").disabled, werte: this.js("[myAEQBalance, myTUSDBalance, myLPShares, myFullWithdrawableAEQ, myFullWithdrawableTUSD].join()"),
      };
    },
  };
}

const KNOPF = "🔐 REGISTER ON-CHAIN";
const VON_A = {
  aeq: "1,234 AEQ", tusd: "55 tUSD", von: "1,234 AEQ", nach: "55 tUSD", hinweis: "block", anteile: "block", guardian: "block", vormund: G, treuhand: "block",
  knopf: "ALREADY REGISTERED", gesperrt: true, werte: "1234,55,3,7,8",
};
const LEER = { aeq: "—", tusd: "—", von: "—", nach: "—", hinweis: "none", anteile: "none", guardian: "none", vormund: "—", treuhand: "none", knopf: KNOPF, gesperrt: true, werte: "0,0,0,0,0" };
const VON_B = { ...LEER, aeq: "5 AEQ", tusd: "6 tUSD", von: "5 AEQ", nach: "6 tUSD", werte: "5,6,0,0,0" };

async function mitA(antworten?: Record<string, Antwort>) {
  const s = seite(antworten);
  await s.wechsel(A);
  assert.deepEqual(s.stand(), VON_A);
  return s;
}

describe("Website: Wechsel der Wallet", () => {
  it("zeigt die neue Wallet, nichts von der vorigen", async () => {
    const s = await mitA();
    await s.wechsel(B);
    assert.deepEqual(s.stand(), VON_B);
    await s.wechsel(A);
    assert.deepEqual(s.stand(), VON_A);
  });

  it("503 und 429: Striche statt des alten Guthabens, dann der richtige Stand", async () => {
    for (const status of [503, 429]) {
      const weg = { status, body: { error: "x" } };
      const s = await mitA({ ["/api/balance?wallet=" + B]: weg, ["/api/lp-position?wallet=" + B]: weg });
      await s.wechsel(B);
      assert.deepEqual(s.stand(), LEER);
      s.js("setSwapDirection('tusd_to_aeq'); setSwapDirection('aeq_to_tusd')");
      assert.deepEqual(s.stand(), LEER);
      s.antworten["/api/balance?wallet=" + B] = STAND["/api/balance?wallet=" + B];
      await s.js("refreshSwapBalances()");
      assert.deepEqual(s.stand(), VON_B);
    }
  });

  it("scheitert das Lesen fuer dieselbe Wallet, bleiben ihre Werte stehen", async () => {
    const s = await mitA();
    for (const w of ["balance", "lp-position"]) s.antworten[`/api/${w}?wallet=${A}`] = { status: 429, body: { error: "x" } };
    await s.wechsel(A);
    await s.js("Promise.all([refreshSwapBalances(), loadLPPosition()])");
    assert.deepEqual(s.stand(), VON_A);
  });

  it("trennen: nichts bleibt stehen", async () => {
    const s = await mitA();
    s.js("disconnectWallet()");
    assert.deepEqual(s.stand(), LEER);
  });

  it("eine spaete Antwort fuer die vorige zaehlt nicht", async () => {
    for (const w of ["balance", "lp-position", "guardian", "escrow"]) {
      const s = seite(), url = `/api/${w}?wallet=${A}`;
      s.halten.add(url);
      await s.wechsel(A);
      await s.wechsel(B);
      await s.frei(url);
      assert.deepEqual(s.stand(), VON_B, w);
    }
  });

  it("ein Tausch der vorigen, der erst nach dem Wechsel fertig wird, aendert die Anzeige nicht", async () => {
    const s = await mitA();
    s.js("currentPoolAEQ = currentPoolTUSD = 1000");
    s.el("swap-amount").value = "1";
    s.halten.add("/api/swap");
    s.js("doSwap()");
    await s.ruhe();
    await s.wechsel(B);
    await s.frei("/api/swap");
    assert.deepEqual(s.stand(), VON_B);
    // Ohne Wechsel gilt der Stand aus der Antwort, auch fuer die Rechnung.
    await s.wechsel(A);
    await s.js("doSwap()");
    assert.deepEqual(s.stand(), { ...VON_A, aeq: "199 AEQ", tusd: "299 tUSD", von: "199 AEQ", nach: "299 tUSD", werte: "199,299,3,7,8" });
  });

  it("wechselt die Wallet mitten im Auftrag, gelten Nonce, Unterschrift und Anfrage fuer dieselbe", async () => {
    for (const [auftrag, feld] of [["doSwap()", "swap-amount"], ["doAddLiquidity()", "addliq-aeq"], ["doRemoveLiquidity()", ""], ["claimFaucet()", ""]]) {
      const s = await mitA();
      s.js("currentPoolAEQ = 1000; currentPoolTUSD = 4000");
      const anzeige = s.js("estimateSwapOutput(1, true).amountOut");
      if (feld) s.el(feld).value = "1";
      s.el("addliq-tusd").value = "1";
      const wartet = auftrag === "claimFaucet()" ? "personal_sign" : "/api/nonce?wallet=" + A;
      s.halten.add(wartet);
      s.js(auftrag);
      await s.ruhe();
      await s.wechsel(B);
      s.js("setSwapDirection('tusd_to_aeq')");
      await s.frei(wartet);
      const [unterschrieben, gesendet] = [s.js("unterschrieben"), s.js("gesendet")];
      assert.equal(unterschrieben.length, 1, auftrag);
      assert.equal(gesendet.length, 1, auftrag);
      const [text, wallet] = unterschrieben[0];
      assert.equal(wallet, A, auftrag);
      assert.equal(gesendet[0].wallet, A, auftrag);
      assert.ok(text.includes(A) && !text.includes(B), text);
      if (auftrag === "doSwap()") {
        assert.equal(gesendet[0].direction, "aeq_to_tusd");
        // 1 % unter der Anzeige: 1 AEQ gibt knapp 4 tUSD, die Gegenrichtung knapp 0,25 AEQ.
        assert.ok(anzeige > 3.9 && anzeige < 4, String(anzeige));
        assert.ok(Math.abs(gesendet[0].min_amount_out / anzeige - 0.99) < 1e-6, String(gesendet[0].min_amount_out));
        assert.ok(text.includes("aeq_to_tusd") && !text.includes("tusd_to_aeq"), text);
      }
    }
  });

  it("ohne Nonce (503, 429) wird nichts unterschrieben und nichts gesendet", async () => {
    for (const status of [503, 429]) {
      for (const [auftrag, knopf] of [["doSwap()", "swap-btn-go"], ["doAddLiquidity()", "swap-btn-addliq"], ["doRemoveLiquidity()", "swap-btn-removeliq"]]) {
        const s = await mitA({ ["/api/nonce?wallet=" + A]: { status, body: { error: "x" } } });
        s.js("currentPoolAEQ = currentPoolTUSD = 1000");
        for (const feld of ["swap-amount", "addliq-aeq", "addliq-tusd"]) s.el(feld).value = "1";
        await s.js(auftrag);
        assert.deepEqual([s.js("unterschrieben").length, s.js("gesendet").length, s.el(knopf).disabled], [0, 0, false], `${auftrag} ${status}`);
      }
    }
  });

  it("mit Beweis: der Knopf ist nur fuer eine Wallet frei, die kein Mensch ist", async () => {
    const s = await mitA();
    s.js("proofData = { pubSignals: [] }");
    await s.wechsel(B);
    assert.deepEqual([s.stand().knopf, s.stand().gesperrt], ["PROOF READY — CLICK TO REGISTER", false]);
    await s.wechsel(A);
    assert.deepEqual([s.stand().knopf, s.stand().gesperrt], ["ALREADY REGISTERED", true]);
    await s.wechsel("");
    assert.deepEqual([s.stand().knopf, s.stand().gesperrt], [KNOPF, true]);
  });

  // Verbinden mit der Wallet konto, ueber jeden Weg.
  const WEGE = ["connectWallet()", "connectSwapWallet()", "connectWalletConnect()", "applyRestoredWallet(konto)", "handleAccountsChanged([konto])"];
  const verbinden = (s: ReturnType<typeof seite>, weg: string, konto: string) =>
    s.js(`konto = "${konto}"; addToMetaMask = async () => {}; getWalletConnectProvider = async () => ({ enable: async () => [konto] }); ${weg}`);

  it("jeder Weg, eine Wallet zu verbinden, vergisst die vorige", async () => {
    for (const weg of WEGE) {
      const s = await mitA();
      s.halten.add("/api/balance?wallet=" + B);
      verbinden(s, weg, B);
      await s.ruhe();
      assert.deepEqual(s.stand(), LEER, weg);
      await s.frei("/api/balance?wallet=" + B);
      assert.deepEqual(s.stand(), VON_B, weg);
    }
  });

  it("jeder Weg: antwortet der Knoten erst nach dem Wechsel, zaehlt es nicht", async () => {
    for (const weg of WEGE) {
      for (const status of [200, 503]) {
        const url = "/api/balance?wallet=" + A;
        const s = seite(status === 200 ? {} : { [url]: { status, body: {} } });
        s.js("proofData = { pubSignals: [] }");
        verbinden(s, weg, A);
        await s.ruhe();
        // Guthaben sind da; jetzt haengt die Frage nach der Registrierung.
        s.halten.add(url);
        verbinden(s, weg, A);
        await s.ruhe();
        await s.wechsel(B);
        await s.frei(url);
        assert.deepEqual(s.stand(), { ...VON_B, knopf: "PROOF READY — CLICK TO REGISTER", gesperrt: false }, `${weg} ${status}`);
      }
    }
  });

  it("kommt der Beweis nach der Wallet, ist der Knopf auch bei 503 frei, fuer einen Menschen nicht", async () => {
    for (const weg of WEGE.filter((w) => !/Swap|Restored/.test(w))) {
      for (const [konto, frei] of [[B, true], [A, false]] as const) {
        const s = seite();
        await s.wechsel(konto);
        assert.equal(s.stand().gesperrt, true);
        s.js("proofData = { pubSignals: [] }");
        s.antworten["/api/balance?wallet=" + konto] = { status: 503, body: {} };
        verbinden(s, weg, konto);
        await s.ruhe();
        assert.deepEqual([s.stand().knopf, s.stand().gesperrt], frei ? ["PROOF READY — CLICK TO REGISTER", false] : ["ALREADY REGISTERED", true], weg);
      }
    }
  });

  it("ein Beweis aus der Adresse gibt den Knopf gleich frei, wenn eine Wallet da ist", async () => {
    for (const [suche, antwort] of [["?proof=" + encodeURIComponent('{"pubSignals":[]}'), {}], ["?proofId=abc", { "/api/prove/get/abc": ok({ pubSignals: [] }) }]] as const) {
      for (const [konto, frei] of [[B, true], [A, false]] as const) {
        const s = seite(antwort);
        await s.wechsel(konto);
        s.js(`location.search = ${JSON.stringify(suche)}; document.querySelectorAll = () => [{ click() {} }]; checkProofParams()`);
        await s.ruhe();
        assert.deepEqual([s.stand().knopf, s.stand().gesperrt], frei ? ["PROOF READY — CLICK TO REGISTER", false] : ["ALREADY REGISTERED", true], suche);
      }
    }
  });

  it("ohne Beweis vom Knoten (404, 429, 503) bleibt der Knopf gesperrt, und die Seite sagt es", async () => {
    for (const status of [404, 429, 503]) {
      const s = seite({ "/api/prove/get/abc": { status, body: { error: "x" } } });
      await s.wechsel(B);
      s.js(`location.search = "?proofId=abc"; checkProofParams()`);
      await s.ruhe();
      assert.deepEqual([s.js("proofData"), s.stand().gesperrt], [null, true], String(status));
      assert.match(s.el("pval").textContent, status === 404 ? /not found or expired/ : /could not be loaded, please reload/);
    }
  });

  it("ein Wechsel der Sprache laesst den Stand des Knopfs stehen", async () => {
    const s = await mitA();
    s.js("setLang('de')");
    assert.deepEqual([s.stand().knopf, s.stand().gesperrt], ["ALREADY REGISTERED", true]);
    await s.wechsel(B);
    assert.deepEqual([s.stand().knopf, s.stand().gesperrt], ["🔐 ON-CHAIN REGISTRIEREN", true]);
    s.js("proofData = { pubSignals: [] }; showRegistration(null); setLang('en')");
    assert.deepEqual([s.stand().knopf, s.stand().gesperrt], ["PROOF READY — CLICK TO REGISTER", false]);
  });
});
