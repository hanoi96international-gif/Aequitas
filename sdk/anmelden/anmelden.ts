// „Mit Aequitas anmelden“ v1 -- die Bibliothek fuer Seiten
// (docs/ANMELDEN_MIT_AEQUITAS.md, App: lib/anmelden.ts im Aequitas-App-Repo).
//
// Eine Seite will wissen: steht hinter diesem Konto ein echter Mensch, und
// zwar nur einmal? Ablauf:
//
//   1. aufgabeErzeugen({ ursprung, rueckweg })  -> { aufgabe, link }
//      Nonce zur Browser-Sitzung merken, `link` als QR-Code/Link zeigen.
//   2. Die App schickt { nachricht, sig } per POST an ursprung + rueckweg.
//   3. pruefen(eingang, { ursprung, rueckweg, nonceVerbrauchen })
//      -> { ok: true, adresse, nonce }: die Sitzung zur Nonce anmelden.
//
// Geprueft wird alles selbst, fail-closed: Form (genau der Text, den die App
// baut), Domain und URI dieser Seite, Aequitas-Chain-ID, Zeit, Unterschrift
// (EIP-191), Nonce nur einmal, und is_human beim Knoten. Ist der Knoten nicht
// erreichbar, gibt es keine Anmeldung.
//
// Ehrlich: v1 sieht die Adresse; Guthaben und Ueberweisungen sind auf der
// Kette oeffentlich. Die Seite vertraut dem Knoten, den sie fragt.
// QR-Weiterleitung (eine fremde Seite zeigt Ihren QR-Code) laesst sich bei
// QR-Anmeldungen nicht ganz verhindern: zeigen Sie nach der Anmeldung im
// Browser „Angemeldet als 0x12…ab“.

import { getAddress, recoverMessageAddress } from "viem";

export const AUSSAGE =
  "Mit Aequitas anmelden: ein Mensch, ein Konto. Die Seite sieht diese Adresse.";
/** Die beiden Aequitas-Chain-IDs (vor und nach dem Wechsel, docs/CHAIN_ID_WECHSEL.md). */
export const AEQUITAS_CHAIN_IDS: readonly number[] = [1926, 19260930];
export const KNOTEN = "https://aequitas.digital";
export const GUELTIG_STANDARD_S = 300;
export const GUELTIG_MAX_S = 600;
/** So weit darf die Uhr des Handys vorgehen. */
export const VORAUS_S = 60;
export const NACHRICHT_MAX = 2048;

export interface Aufgabe {
  ursprung: string;
  nonce: string;
  bis: number;
  rueckweg: string;
}

const URSPRUNG = /^https:\/\/([a-z0-9.-]{1,253})(?::([1-9][0-9]{0,4}))?$/;
const LABEL = /^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/;
const NONCE = /^[0-9a-f]{32}$/;
const RUECKWEG = /^\/[A-Za-z0-9._~\-/]{0,199}$/;
const SIG = /^0x[0-9a-fA-F]{130}$/;
const NICHT_OEFFENTLICH = [".localhost", ".local", ".internal", ".home.arpa", ".lan", ".intranet", ".corp", ".private"];

// Dieselben Regeln wie die App (lib/anmelden.ts): eine Seite, die die App
// ablehnen wuerde, bekommt hier schon keinen Link.
export function hostGueltig(h: string): boolean {
  if (h.length > 253 || h === "localhost" || NICHT_OEFFENTLICH.some((e) => h.endsWith(e))) return false;
  const teile = h.split(".");
  if (teile.length < 2 || !teile.every((t) => LABEL.test(t))) return false;
  return /[a-z]/.test(teile[teile.length - 1]);
}

export function ursprungGueltig(u: unknown): u is string {
  if (typeof u !== "string") return false;
  const m = URSPRUNG.exec(u);
  if (!m || !hostGueltig(m[1])) return false;
  if (m[2] !== undefined) {
    const port = Number(m[2]);
    if (port > 65535 || port === 443) return false;
  }
  return true;
}

export function rueckwegGueltig(r: unknown): r is string {
  if (typeof r !== "string" || !RUECKWEG.test(r) || r.includes("//")) return false;
  return r.split("/").every((s) => s !== "." && s !== "..");
}

export function isoZeit(s: number): string {
  return new Date(s * 1000).toISOString().replace(/\.000Z$/, "Z");
}

/** Die Nachricht nach EIP-4361, Byte fuer Byte wie die App. */
export function nachricht(a: Aufgabe, adresse: string, chainId: number, ausgestellt: number): string {
  if (!AEQUITAS_CHAIN_IDS.includes(chainId)) throw new Error("Chain-ID nicht im Aequitas-Netz");
  return (
    `${a.ursprung.slice("https://".length)} wants you to sign in with your Ethereum account:\n` +
    `${getAddress(adresse)}\n\n` +
    `${AUSSAGE}\n\n` +
    `URI: ${a.ursprung}${a.rueckweg}\n` +
    `Version: 1\n` +
    `Chain ID: ${chainId}\n` +
    `Nonce: ${a.nonce}\n` +
    `Issued At: ${isoZeit(ausgestellt)}\n` +
    `Expiration Time: ${isoZeit(a.bis)}`
  );
}

export function link(a: Aufgabe): string {
  const q = (k: string, v: string) => `${k}=${encodeURIComponent(v)}`;
  return (
    "aequitasapp://anmelden?" +
    [q("ursprung", a.ursprung), q("nonce", a.nonce), q("bis", String(a.bis)), q("rueckweg", a.rueckweg)].join("&")
  );
}

/** Eine neue Aufgabe. Die Nonce merkt sich die Seite zur Browser-Sitzung. */
export function aufgabeErzeugen(o: {
  ursprung: string;
  rueckweg: string;
  gueltigSek?: number;
  jetzt?: number;
  zufall?: (n: number) => Uint8Array;
}): { aufgabe: Aufgabe; link: string } {
  const jetzt = o.jetzt ?? Math.floor(Date.now() / 1000);
  const gueltig = o.gueltigSek ?? GUELTIG_STANDARD_S;
  if (!ursprungGueltig(o.ursprung)) throw new Error("ursprung: https://host[:port], ohne Pfad, kein Heimnetz, keine IP");
  if (!rueckwegGueltig(o.rueckweg)) throw new Error("rueckweg: Pfad ab '/', nur A-Z a-z 0-9 . _ ~ - /");
  if (!Number.isSafeInteger(gueltig) || gueltig < 30 || gueltig > GUELTIG_MAX_S) throw new Error("gueltigSek: 30 bis 600");
  const zufall = o.zufall ?? ((n: number) => globalThis.crypto.getRandomValues(new Uint8Array(n)));
  const b = zufall(16);
  if (!(b instanceof Uint8Array) || b.length !== 16) throw new Error("kein Zufall");
  const nonce = Array.from(b, (x) => x.toString(16).padStart(2, "0")).join("");
  const aufgabe = { ursprung: o.ursprung, nonce, bis: jetzt + gueltig, rueckweg: o.rueckweg };
  return { aufgabe, link: link(aufgabe) };
}

export interface Gelesen {
  adresse: string;
  chainId: number;
  nonce: string;
  ausgestellt: number;
  bis: number;
}

const ISO = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z$/;
function isoLesen(s: string): number | null {
  if (!ISO.test(s)) return null;
  const ms = Date.parse(s);
  if (!Number.isFinite(ms) || ms % 1000 !== 0) return null;
  const t = ms / 1000;
  return isoZeit(t) === s ? t : null;
}

/**
 * Die Nachricht lesen -- nur in genau der Form, die die App baut: die Teile
 * werden herausgelesen und die Nachricht daraus neu gebaut; nur bei
 * Gleichheit gilt sie. So gibt es keine zweite Lesart.
 */
export function nachrichtLesen(text: unknown, ursprung: string, rueckweg: string): Gelesen | null {
  if (typeof text !== "string" || text.length > NACHRICHT_MAX) return null;
  const z = text.split("\n");
  if (z.length !== 11) return null;
  const adresse = z[1];
  // z: 0 Kopf, 1 Adresse, 2 leer, 3 Aussage, 4 leer, 5 URI, 6 Version, 7 Chain ID,
  // 8 Nonce, 9 Issued At, 10 Expiration Time. Der Rest wird durch den Neubau geprueft.
  const chain = /^Chain ID: ([1-9][0-9]{0,9})$/.exec(z[7]);
  const nonce = /^Nonce: ([0-9a-f]{32})$/.exec(z[8]);
  const aus = /^Issued At: (\S+)$/.exec(z[9]);
  const bis = /^Expiration Time: (\S+)$/.exec(z[10]);
  if (!/^0x[0-9a-fA-F]{40}$/.test(adresse) || !chain || !nonce || !aus || !bis) return null;
  const chainId = Number(chain[1]);
  const ausgestellt = isoLesen(aus[1]);
  const ende = isoLesen(bis[1]);
  if (!AEQUITAS_CHAIN_IDS.includes(chainId) || ausgestellt === null || ende === null) return null;
  let pruefAdresse: string;
  try {
    pruefAdresse = getAddress(adresse);
  } catch {
    return null;
  }
  if (pruefAdresse !== adresse) return null; // nur EIP-55-Schreibweise
  const a: Aufgabe = { ursprung, nonce: nonce[1], bis: ende, rueckweg };
  if (nachricht(a, adresse, chainId, ausgestellt) !== text) return null;
  return { adresse, chainId, nonce: nonce[1], ausgestellt, bis: ende };
}

export type Abruf = (url: string, init?: RequestInit) => Promise<Response>;

/** is_human beim Knoten (GET /api/balance). Jeder Fehler heisst nein. */
export async function istMensch(
  adresse: string,
  o: { knoten?: string; abruf?: Abruf; zeitlimitMs?: number } = {},
): Promise<boolean> {
  const knoten = o.knoten ?? KNOTEN;
  if (!/^https:\/\/[a-z0-9.-]+(?::[0-9]{1,5})?$/.test(knoten)) return false;
  const abruf = o.abruf ?? ((url: string, init?: RequestInit) => fetch(url, init));
  const ab = new AbortController();
  const uhr = setTimeout(() => ab.abort(), o.zeitlimitMs ?? 10_000);
  try {
    const res = await abruf(`${knoten}/api/balance?address=${adresse.toLowerCase()}`, {
      redirect: "error",
      signal: ab.signal,
    });
    if (!res.ok) return false;
    const text = await res.text();
    if (text.length > 64 * 1024) return false;
    const d = JSON.parse(text);
    return d !== null && typeof d === "object" && d.is_human === true;
  } catch {
    return false;
  } finally {
    clearTimeout(uhr);
  }
}

export type Pruefung =
  | { ok: true; adresse: string; nonce: string }
  | {
      ok: false;
      grund: "form" | "zeit" | "unterschrift" | "nonce" | "kein_mensch";
    };

/**
 * Eine Anmeldung pruefen. `nonceVerbrauchen(nonce)` muss genau einmal true
 * liefern -- fuer eine Nonce, die diese Seite ausgegeben hat und die noch
 * nicht benutzt ist -- und sie dabei als benutzt markieren.
 */
export async function pruefen(
  eingang: unknown,
  o: {
    ursprung: string;
    rueckweg: string;
    nonceVerbrauchen: (nonce: string) => boolean | Promise<boolean>;
    jetzt?: number;
    istMensch?: (adresse: string) => Promise<boolean>;
  },
): Promise<Pruefung> {
  if (!ursprungGueltig(o.ursprung) || !rueckwegGueltig(o.rueckweg)) throw new Error("ursprung/rueckweg ungueltig");
  const e = eingang as { nachricht?: unknown; sig?: unknown } | null;
  if (!e || typeof e !== "object" || typeof e.sig !== "string" || !SIG.test(e.sig)) return { ok: false, grund: "form" };
  const g = nachrichtLesen(e.nachricht, o.ursprung, o.rueckweg);
  if (!g) return { ok: false, grund: "form" };
  const jetzt = o.jetzt ?? Math.floor(Date.now() / 1000);
  if (
    jetzt >= g.bis ||
    g.ausgestellt > jetzt + VORAUS_S ||
    jetzt - g.ausgestellt > GUELTIG_MAX_S ||
    g.bis - g.ausgestellt > GUELTIG_MAX_S + VORAUS_S
  ) {
    return { ok: false, grund: "zeit" };
  }
  let von: string;
  try {
    von = await recoverMessageAddress({ message: e.nachricht as string, signature: e.sig as `0x${string}` });
  } catch {
    return { ok: false, grund: "unterschrift" };
  }
  if (von !== g.adresse) return { ok: false, grund: "unterschrift" };
  // Erst nach der Unterschrift: Fremde koennen keine Nonce verbrauchen.
  if ((await o.nonceVerbrauchen(g.nonce)) !== true) return { ok: false, grund: "nonce" };
  const mensch = await (o.istMensch ?? ((a: string) => istMensch(a)))(g.adresse);
  if (mensch !== true) return { ok: false, grund: "kein_mensch" };
  return { ok: true, adresse: g.adresse, nonce: g.nonce };
}
